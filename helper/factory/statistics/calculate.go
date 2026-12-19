package statistics

// 文件职责：以精确有理数从已守恒量化数据汇总物料、建筑和能量；使用：量化适配器与统计测试；边界：零中间浮点累计，不求解配方、不反写原方案、不假设燃料全部燃烧。

import (
	"math/big"
	"sort"

	"DysonSphereBox/helper/factory/statistics/facts"
	"DysonSphereBox/utils/exact"
)

// wattPerTickToMW 职责：表示戴森球每 tick 瓦数到 MW 的精确有理数换算系数（60 tick/s ÷ 1,000,000 W/MW = 3/50000）；使用：待机/工作/发电/燃料功率精确换算；边界：只读，使用时通过 exact.Mul 生成新值。
var wattPerTickToMW = exact.Frac(3, 50000)

// Number 职责：为可知浮点投影建立独立指针；使用：区分零与未知；边界：调用方不共享可变缓存。
func Number(v float64) *float64 { return &v }

// NewRate 职责：由精确有理数构造同时携带无损 Rational 与兼容浮点的 Rate；使用：统计产线、建筑与物料汇总；边界：仅在最终投影处调用 exact.Float64。
func NewRate(id int, name string, r *big.Rat) Rate {
	v := exact.Clone(r)
	return Rate{
		ItemID:        id,
		Name:          name,
		RatePerMinute: exact.Float64(v),
		Exact:         exact.FromRat(v),
	}
}

// rateRat 职责：读取 Rate 的权威精确有理数（优先 Exact，无损缺省时从有限浮点恢复）；使用：统计聚合与增强；边界：解析失败时回退 0，保证只读聚合不崩溃。
func rateRat(r Rate) *big.Rat {
	if v, err := exact.ParseRationalInput(r.Exact, r.RatePerMinute); err == nil {
		return v
	}
	return exact.Zero()
}

// optRat 职责：读取带精确伴随字段的标量有理数；使用：EnrichBlueprint 与 AddPower；边界：优先无损 Rational，旧报告回退有限浮点。
func optRat(e *exact.Rational, fallback float64) *big.Rat {
	if v, err := exact.ParseRationalInput(e, fallback); err == nil {
		return v
	}
	return exact.Zero()
}

// exactPowerAcc 职责：在功率汇总期间以纯 *big.Rat 累加各口径功率，彻底消除大规模建筑叠加浮点漂移；使用：AddPower、Sum 与 EnrichBlueprint；边界：仅包内累加，最终一次性投影为 Power DTO。
type exactPowerAcc struct {
	// idleMW 职责：累计待机功率精确值；使用：汇总；边界：单位 MW。
	idleMW *big.Rat
	// baseWorkMW 职责：累计未喷涂额定工作功率精确值；使用：汇总；边界：单位 MW。
	baseWorkMW *big.Rat
	// configuredWorkMW 职责：累计配置额定工作功率精确值；使用：汇总；边界：单位 MW。
	configuredWorkMW *big.Rat
	// knownExpectedMW 职责：累计可估算平均预测功率精确值；使用：汇总；边界：单位 MW。
	knownExpectedMW *big.Rat
	// unknownCount 职责：累计负载未知设备数；使用：决定 ExpectedMW 是否可预测；边界：非负。
	unknownCount int
	// missingCount 职责：累计原型功耗缺失设备数；使用：决定 ExpectedMW 是否可预测；边界：非负。
	missingCount int
}

// newExactPowerAcc 职责：构造全零精确功率累加器；使用：单线、建筑分组与全厂汇总初始化；边界：独立对象。
func newExactPowerAcc() exactPowerAcc {
	return exactPowerAcc{
		idleMW:           exact.Zero(),
		baseWorkMW:       exact.Zero(),
		configuredWorkMW: exact.Zero(),
		knownExpectedMW:  exact.Zero(),
	}
}

// exactPowerFromDTO 职责：从 Power DTO 还原精确功率累加器；使用：AddPower 精确累加；边界：优先读 *Exact 字段。
func exactPowerFromDTO(p Power) exactPowerAcc {
	return exactPowerAcc{
		idleMW:           optRat(p.IdleMWExact, p.IdleMW),
		baseWorkMW:       optRat(p.BaseWorkMWExact, p.BaseWorkMW),
		configuredWorkMW: optRat(p.ConfiguredWorkMWExact, p.ConfiguredWorkMW),
		knownExpectedMW:  optRat(p.KnownExpectedMWExact, p.KnownExpectedMW),
		unknownCount:     p.UnknownCount,
		missingCount:     p.MissingCount,
	}
}

// add 职责：精确累加另一组功率；使用：分组与全厂汇总；边界：不修改入参。
func (a *exactPowerAcc) add(other exactPowerAcc) {
	a.idleMW = exact.Add(a.idleMW, other.idleMW)
	a.baseWorkMW = exact.Add(a.baseWorkMW, other.baseWorkMW)
	a.configuredWorkMW = exact.Add(a.configuredWorkMW, other.configuredWorkMW)
	a.knownExpectedMW = exact.Add(a.knownExpectedMW, other.knownExpectedMW)
	a.unknownCount += other.unknownCount
	a.missingCount += other.missingCount
}

// toDTO 职责：一次性将精确功率累加结果投影为 Power DTO（无损 Rational + 兼容浮点）；使用：所有统计功率出口；边界：存在未知或缺失设备时 ExpectedMW 与 ExpectedMWExact 均为 nil。
func (a exactPowerAcc) toDTO() Power {
	out := Power{
		IdleMW:                exact.Float64(a.idleMW),
		IdleMWExact:           exact.FromRat(a.idleMW),
		BaseWorkMW:            exact.Float64(a.baseWorkMW),
		BaseWorkMWExact:       exact.FromRat(a.baseWorkMW),
		ConfiguredWorkMW:      exact.Float64(a.configuredWorkMW),
		ConfiguredWorkMWExact: exact.FromRat(a.configuredWorkMW),
		KnownExpectedMW:       exact.Float64(a.knownExpectedMW),
		KnownExpectedMWExact:  exact.FromRat(a.knownExpectedMW),
		UnknownCount:          a.unknownCount,
		MissingCount:          a.missingCount,
	}
	if a.unknownCount == 0 && a.missingCount == 0 {
		out.ExpectedMW = Number(exact.Float64(a.knownExpectedMW))
		out.ExpectedMWExact = exact.FromRat(a.knownExpectedMW)
	}
	return out
}

// exactThermalAcc 职责：以纯 *big.Rat 累加物料热值通量与发电/燃料额定功率；使用：Sum 与 EnrichBlueprint；边界：仅包内累加。
type exactThermalAcc struct {
	// inputPotentialMW 职责：输入物料热值通量精确值；使用：汇总；边界：单位 MW。
	inputPotentialMW *big.Rat
	// outputPotentialMW 职责：输出物料热值通量精确值；使用：汇总；边界：单位 MW。
	outputPotentialMW *big.Rat
	// ratedGenerationMW 职责：额定发电功率精确值；使用：汇总；边界：单位 MW。
	ratedGenerationMW *big.Rat
	// ratedFuelUseMW 职责：额定燃料热消耗精确值；使用：汇总；边界：单位 MW。
	ratedFuelUseMW *big.Rat
}

// newExactThermalAcc 职责：构造全零精确热值累加器；使用：单线、建筑分组与全厂汇总；边界：独立对象。
func newExactThermalAcc() exactThermalAcc {
	return exactThermalAcc{
		inputPotentialMW:  exact.Zero(),
		outputPotentialMW: exact.Zero(),
		ratedGenerationMW: exact.Zero(),
		ratedFuelUseMW:    exact.Zero(),
	}
}

// add 职责：精确累加另一组热值指标；使用：分组与全厂汇总；边界：不修改入参。
func (t *exactThermalAcc) add(other exactThermalAcc) {
	t.inputPotentialMW = exact.Add(t.inputPotentialMW, other.inputPotentialMW)
	t.outputPotentialMW = exact.Add(t.outputPotentialMW, other.outputPotentialMW)
	t.ratedGenerationMW = exact.Add(t.ratedGenerationMW, other.ratedGenerationMW)
	t.ratedFuelUseMW = exact.Add(t.ratedFuelUseMW, other.ratedFuelUseMW)
}

// toDTO 职责：一次性投影为 Thermal DTO（无损 Rational + 兼容浮点）；使用：所有热值统计出口；边界：DissipationMW 保持 nil。
func (t exactThermalAcc) toDTO() Thermal {
	return Thermal{
		InputPotentialMW:       exact.Float64(t.inputPotentialMW),
		InputPotentialMWExact:  exact.FromRat(t.inputPotentialMW),
		OutputPotentialMW:      exact.Float64(t.outputPotentialMW),
		OutputPotentialMWExact: exact.FromRat(t.outputPotentialMW),
		RatedGenerationMW:      exact.Float64(t.ratedGenerationMW),
		RatedGenerationMWExact: exact.FromRat(t.ratedGenerationMW),
		RatedFuelUseMW:         exact.Float64(t.ratedFuelUseMW),
		RatedFuelUseMWExact:    exact.FromRat(t.ratedFuelUseMW),
	}
}

// AddPower 职责：以精确有理数累加同口径功率并维护覆盖；使用：分类和全厂汇总；边界：任一负载或原型未知则不提供总预测。
func AddPower(total *Power, value Power) {
	acc := exactPowerFromDTO(*total)
	acc.add(exactPowerFromDTO(value))
	*total = acc.toDTO()
}

// Category 职责：按原版原型划分设施种类；使用：分类图表；边界：未知保留 other，不能误算成制造设施。
func Category(id int) string {
	switch {
	case id >= 2001 && id <= 2003:
		return "belt"
	case id >= 2011 && id <= 2014:
		return "inserter"
	case id == 2020:
		return "splitter"
	case id == 2030:
		return "monitor"
	case id == 2040:
		return "piler"
	case id == 2313:
		return "spray-coater"
	case id == 2101 || id == 2102 || id == 2106:
		return "storage"
	case id == 2103 || id == 2104 || id == 2105 || id == 2107:
		return "logistics"
	case id >= 2201 && id <= 2213:
		return "power"
	case id == 2901 || id == 2902:
		return "lab"
	case id >= 2302 && id <= 2319:
		return "manufacturing"
	default:
		return "other"
	}
}

// linePowerAcc 职责：以精确有理数计算制造产线按平均负载的工作/待机混合功率；使用：LinePowerRat 与 EnrichBlueprint；边界：configured 已包含增产倍率，不再重复加成。
func linePowerAcc(c *facts.Catalog, id, count int, utilization, configured *big.Rat) exactPowerAcc {
	acc := newExactPowerAcc()
	acc.configuredWorkMW = exact.Clone(configured)
	f, ok := c.Lookup(id)
	if !ok || !f.PowerKnown || f.Power == nil {
		acc.missingCount = count
		return acc
	}
	countRat := exact.Int(int64(count))
	acc.idleMW = exact.Mul(exact.Mul(exact.Int(f.Power.Idle), wattPerTickToMW), countRat)
	acc.baseWorkMW = exact.Mul(exact.Mul(exact.Int(f.Power.Work), wattPerTickToMW), countRat)
	idleWeight := exact.Sub(exact.One(), utilization)
	acc.knownExpectedMW = exact.Add(exact.Mul(acc.configuredWorkMW, utilization), exact.Mul(acc.idleMW, idleWeight))
	return acc
}

// LinePowerRat 职责：以精确有理数计算按平均制造负载的工作/待机混合功率并投影为 Power DTO；使用：精确统计与蓝图单台增强；边界：满载功率已包含增产，不再重复加成。
func LinePowerRat(c *facts.Catalog, id, count int, utilization, configured *big.Rat) Power {
	return linePowerAcc(c, id, count, utilization, configured).toDTO()
}

// LinePower 职责：兼容浮点入参的制造功率计算入口（内部经精确有理数运算）；使用：兼容调用方；边界：内部精确路径请使用 LinePowerRat。
func LinePower(c *facts.Catalog, id, count int, utilization, configured float64) Power {
	u, err := exact.FromFloat(utilization)
	if err != nil {
		u = exact.Zero()
	}
	cfg, err := exact.FromFloat(configured)
	if err != nil {
		cfg = exact.Zero()
	}
	return LinePowerRat(c, id, count, u, cfg)
}

// Sum 职责：按物品稳定并以精确有理数汇总已求解数据；使用：统计计算与实体统计前；边界：零容差识别过剩，只计算已有口径，不把配置满产当期望外供。
// 逻辑流：1. 精确汇总净边界 => 2. 精确累加毛流、同线回流与产线热值 => 3. 精确计算守恒残差、热值通量与余量标记 => 4. 按建筑原型精确归并制造设备。
func Sum(c *facts.Catalog, lines []Line, imports, targets, surplus []Rate) Report {
	r := Report{
		SchemaVersion: "factory-statistics/v1", Scope: "planned-manufacturing", FactsVersion: c.Version,
		Lines: append([]Line{}, lines...), Buildings: []BuildingGroup{}, Materials: []Material{}, Heatmap: []HeatmapEntry{},
		ProductionLineCount: len(lines),
		Notes: []string{
			"所有速率单位为件/min，功率为MW；能力与能量均为静态预测。",
			"量化范围只包含制造设备；完整物流、缓存、监测和供电设施在生成后统计。",
			"制造设备按产线平均负载运行，平均功率=增产后工作功率×负载率+待机功率×(1-负载率)。",
			"逐线满载能力不代表全厂可同时满载；增产剂已计入毛输入，不能重复加成。",
			"热值通量以未喷涂物品热值换算，表示能量载体的进出，不表示已经燃烧或建筑散热；散热数据为空。",
		},
	}
	type matAcc struct {
		itemID       int
		name         string
		jointProduct bool
		heatValueMJ  *big.Rat
		imported     *big.Rat
		produced     *big.Rat
		consumed     *big.Rat
		target       *big.Rat
		surplus      *big.Rat
		grossInput   *big.Rat
		grossOutput  *big.Rat
		localRecycle *big.Rat
	}
	materials := map[int]*matAcc{}
	get := func(id int, name string) *matAcc {
		if m := materials[id]; m != nil {
			if m.name == "" && name != "" {
				m.name = name
			}
			return m
		}
		m := &matAcc{
			itemID: id, name: name,
			imported: exact.Zero(), produced: exact.Zero(), consumed: exact.Zero(),
			target: exact.Zero(), surplus: exact.Zero(),
			grossInput: exact.Zero(), grossOutput: exact.Zero(), localRecycle: exact.Zero(),
		}
		if f, ok := c.Lookup(id); ok {
			m.heatValueMJ = exact.Frac(f.HeatValue, 1000000)
		}
		materials[id] = m
		return m
	}
	for _, v := range imports {
		m := get(v.ItemID, v.Name)
		m.imported = exact.Add(m.imported, rateRat(v))
	}
	for _, v := range targets {
		m := get(v.ItemID, v.Name)
		m.target = exact.Add(m.target, rateRat(v))
	}
	for _, v := range surplus {
		m := get(v.ItemID, v.Name)
		m.surplus = exact.Add(m.surplus, rateRat(v))
	}

	type groupAcc struct {
		itemID        int
		name          string
		count         int
		utilWeighted  *big.Rat
		power         exactPowerAcc
		thermal       exactThermalAcc
		inputs        []Rate
		outputs       []Rate
		configInputs  []Rate
		configOutputs []Rate
	}
	groups := map[int]*groupAcc{}
	totalPower := newExactPowerAcc()
	sixty := exact.Int(60)

	for i := range r.Lines {
		line := &r.Lines[i]
		lineThermal := newExactThermalAcc()
		inputs := map[int]*big.Rat{}
		for _, v := range line.NetInputs {
			m := get(v.ItemID, v.Name)
			m.consumed = exact.Add(m.consumed, rateRat(v))
		}
		for _, v := range line.NetOutputs {
			m := get(v.ItemID, v.Name)
			m.produced = exact.Add(m.produced, rateRat(v))
		}
		for _, v := range line.Inputs {
			val := rateRat(v)
			m := get(v.ItemID, v.Name)
			m.grossInput = exact.Add(m.grossInput, val)
			inputs[v.ItemID] = exact.Add(inputs[v.ItemID], val)
			if m.heatValueMJ != nil {
				lineThermal.inputPotentialMW = exact.Add(lineThermal.inputPotentialMW, exact.MustQuo(exact.Mul(val, m.heatValueMJ), sixty))
			}
		}
		for _, v := range line.Outputs {
			val := rateRat(v)
			m := get(v.ItemID, v.Name)
			m.grossOutput = exact.Add(m.grossOutput, val)
			if inVal := inputs[v.ItemID]; exact.IsPositive(inVal) {
				m.localRecycle = exact.Add(m.localRecycle, exact.Min(inVal, val))
			}
			if m.heatValueMJ != nil {
				lineThermal.outputPotentialMW = exact.Add(lineThermal.outputPotentialMW, exact.MustQuo(exact.Mul(val, m.heatValueMJ), sixty))
			}
		}
		line.Thermal = lineThermal.toDTO()
		for _, id := range line.JointProducts {
			get(id, "").jointProduct = true
		}
		g := groups[line.MachineID]
		if g == nil {
			g = &groupAcc{
				itemID:       line.MachineID,
				name:         line.MachineName,
				utilWeighted: exact.Zero(),
				power:        newExactPowerAcc(),
				thermal:      newExactThermalAcc(),
			}
			groups[line.MachineID] = g
		}
		g.count += line.Count
		g.inputs = append(g.inputs, line.Inputs...)
		g.outputs = append(g.outputs, line.Outputs...)
		g.configInputs = append(g.configInputs, line.ConfiguredInputs...)
		g.configOutputs = append(g.configOutputs, line.ConfiguredOutputs...)
		lineUtil := optRat(line.UtilizationExact, line.Utilization)
		g.utilWeighted = exact.Add(g.utilWeighted, exact.Mul(lineUtil, exact.Int(int64(line.Count))))
		lp := exactPowerFromDTO(line.Power)
		g.power.add(lp)
		totalPower.add(lp)
		g.thermal.add(lineThermal)
		r.ProductionMachineCount += line.Count
	}
	r.BuildingCount = r.ProductionMachineCount
	r.Power = totalPower.toDTO()

	totalThermal := newExactThermalAcc()
	for _, m := range materials {
		residual := exact.Sub(exact.Add(m.imported, m.produced), exact.Sum(m.consumed, m.target, m.surplus))
		hasSurplus := exact.IsPositive(m.surplus)
		if hasSurplus {
			r.HasSurplus = true
			r.SurplusItemCount++
		}
		importMW, exportMW := exact.Zero(), exact.Zero()
		var heatPtr *float64
		var heatExact *exact.Rational
		if m.heatValueMJ != nil {
			heatPtr = Number(exact.Float64(m.heatValueMJ))
			heatExact = exact.FromRat(m.heatValueMJ)
			importMW = exact.MustQuo(exact.Mul(m.imported, m.heatValueMJ), sixty)
			exportMW = exact.MustQuo(exact.Mul(exact.Add(m.target, m.surplus), m.heatValueMJ), sixty)
		}
		totalThermal.inputPotentialMW = exact.Add(totalThermal.inputPotentialMW, importMW)
		totalThermal.outputPotentialMW = exact.Add(totalThermal.outputPotentialMW, exportMW)
		r.Materials = append(r.Materials, Material{
			ItemID:                 m.itemID,
			Name:                   m.name,
			Imported:               exact.Float64(m.imported),
			ImportedExact:          exact.FromRat(m.imported),
			Produced:               exact.Float64(m.produced),
			ProducedExact:          exact.FromRat(m.produced),
			Consumed:               exact.Float64(m.consumed),
			ConsumedExact:          exact.FromRat(m.consumed),
			Target:                 exact.Float64(m.target),
			TargetExact:            exact.FromRat(m.target),
			Surplus:                exact.Float64(m.surplus),
			SurplusExact:           exact.FromRat(m.surplus),
			GrossInput:             exact.Float64(m.grossInput),
			GrossInputExact:        exact.FromRat(m.grossInput),
			GrossOutput:            exact.Float64(m.grossOutput),
			GrossOutputExact:       exact.FromRat(m.grossOutput),
			LocalRecycle:           exact.Float64(m.localRecycle),
			LocalRecycleExact:      exact.FromRat(m.localRecycle),
			BalanceResidual:        exact.Float64(residual),
			BalanceResidualExact:   exact.FromRat(residual),
			JointProduct:           m.jointProduct,
			HasSurplus:             hasSurplus,
			HeatValueMJ:            heatPtr,
			HeatValueMJExact:       heatExact,
			ImportPotentialMW:      exact.Float64(importMW),
			ImportPotentialMWExact: exact.FromRat(importMW),
			ExportPotentialMW:      exact.Float64(exportMW),
			ExportPotentialMWExact: exact.FromRat(exportMW),
		})
	}
	r.Thermal = totalThermal.toDTO()

	for _, g := range groups {
		var utilPtr *float64
		var utilExact *exact.Rational
		if g.count > 0 {
			avg := exact.MustQuo(g.utilWeighted, exact.Int(int64(g.count)))
			utilPtr = Number(exact.Float64(avg))
			utilExact = exact.FromRat(avg)
		}
		r.Buildings = append(r.Buildings, BuildingGroup{
			ItemID:            g.itemID,
			Name:              g.name,
			Category:          Category(g.itemID),
			Count:             g.count,
			Inputs:            MergeRates(g.inputs),
			Outputs:           MergeRates(g.outputs),
			ConfiguredInputs:  MergeRates(g.configInputs),
			ConfiguredOutputs: MergeRates(g.configOutputs),
			Power:             g.power.toDTO(),
			Thermal:           g.thermal.toDTO(),
			Utilization:       utilPtr,
			UtilizationExact:  utilExact,
		})
	}
	sort.Slice(r.Buildings, func(i, j int) bool { return r.Buildings[i].ItemID < r.Buildings[j].ItemID })
	sort.Slice(r.Materials, func(i, j int) bool { return r.Materials[i].ItemID < r.Materials[j].ItemID })
	return r
}

// MergeRates 职责：按 ID 稳定并以精确有理数合并多条产线毛流；使用：建筑类型产能汇总；边界：不抵消同名输入和输出。
func MergeRates(input []Rate) []Rate {
	type acc struct {
		name string
		rate *big.Rat
	}
	values := map[int]*acc{}
	for _, v := range input {
		current := values[v.ItemID]
		if current == nil {
			current = &acc{name: v.Name, rate: exact.Zero()}
			values[v.ItemID] = current
		}
		if current.name == "" && v.Name != "" {
			current.name = v.Name
		}
		current.rate = exact.Add(current.rate, rateRat(v))
	}
	ids := make([]int, 0, len(values))
	for id := range values {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	out := make([]Rate, 0, len(ids))
	for _, id := range ids {
		out = append(out, NewRate(id, values[id].name, values[id].rate))
	}
	return out
}
