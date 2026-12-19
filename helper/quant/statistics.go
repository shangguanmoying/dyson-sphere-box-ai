package quant

// 文件职责：以精确有理数将可信量化结果投影为独立统计契约；使用：Solve 及蓝图统计重建；边界：不信任客户端 Statistics，零中间浮点累积，最后统一投影 DTO，不丢弃微小正过剩。

import (
	"DysonSphereBox/helper/factory/statistics"
	"DysonSphereBox/helper/factory/statistics/facts"
	"DysonSphereBox/utils/exact"
	"fmt"
	"math/big"
	"sort"
)

// exactStatPower 职责：在统计汇总过程中用精确有理数累加功率，避免浮点叠加漂移；使用：BuildStatistics；边界：仅在构建单次报告时存活。
type exactStatPower struct {
	// idleMW 职责：累计待机功率精确值；使用：汇总；边界：非负。
	idleMW *big.Rat
	// baseWorkMW 职责：累计未喷涂满载工作功率精确值；使用：汇总；边界：非负。
	baseWorkMW *big.Rat
	// configuredWorkMW 职责：累计含喷涂满载工作功率精确值；使用：汇总；边界：非负。
	configuredWorkMW *big.Rat
	// knownExpectedMW 职责：累计已知期望平均功率精确值；使用：汇总；边界：非负。
	knownExpectedMW *big.Rat
	// unknownCount 职责：累计未知负载设备数；使用：决定 ExpectedMW 是否可预测；边界：非负。
	unknownCount int
	// missingCount 职责：累计缺功率事实的设备数；使用：决定 ExpectedMW 是否可预测；边界：非负。
	missingCount int
}

// newExactStatPower 职责：创建零值精确功率累加器；使用：BuildStatistics；边界：所有有理数已初始化为 0。
func newExactStatPower() exactStatPower {
	return exactStatPower{idleMW: ratZero(), baseWorkMW: ratZero(), configuredWorkMW: ratZero(), knownExpectedMW: ratZero()}
}

// add 职责：把另一组精确功率累加到当前功率汇总器；使用：建筑分组和全厂汇总；边界：不修改入参。
func (p *exactStatPower) add(other exactStatPower) {
	p.idleMW = ratAdd(p.idleMW, other.idleMW)
	p.baseWorkMW = ratAdd(p.baseWorkMW, other.baseWorkMW)
	p.configuredWorkMW = ratAdd(p.configuredWorkMW, other.configuredWorkMW)
	p.knownExpectedMW = ratAdd(p.knownExpectedMW, other.knownExpectedMW)
	p.unknownCount += other.unknownCount
	p.missingCount += other.missingCount
}

// toDTO 职责：把精确功率汇总投影为同时携带无损 Rational 与兼容浮点的 statistics.Power DTO；使用：BuildStatistics 收尾；边界：存在缺失或未知设备时 ExpectedMW 与 ExpectedMWExact 均置 nil。
func (p exactStatPower) toDTO() statistics.Power {
	out := statistics.Power{
		IdleMW:                ratFloat64(p.idleMW),
		IdleMWExact:           exact.FromRat(p.idleMW),
		BaseWorkMW:            ratFloat64(p.baseWorkMW),
		BaseWorkMWExact:       exact.FromRat(p.baseWorkMW),
		ConfiguredWorkMW:      ratFloat64(p.configuredWorkMW),
		ConfiguredWorkMWExact: exact.FromRat(p.configuredWorkMW),
		KnownExpectedMW:       ratFloat64(p.knownExpectedMW),
		KnownExpectedMWExact:  exact.FromRat(p.knownExpectedMW),
		UnknownCount:          p.unknownCount,
		MissingCount:          p.missingCount,
	}
	if p.unknownCount == 0 && p.missingCount == 0 {
		out.ExpectedMW = statistics.Number(ratFloat64(p.knownExpectedMW))
		out.ExpectedMWExact = exact.FromRat(p.knownExpectedMW)
	}
	return out
}

// exactStatMaterial 职责：在统计阶段以精确有理数汇总单物品全部边界与毛流；使用：BuildStatistics；边界：最终一次性投影为 statistics.Material。
type exactStatMaterial struct {
	// itemID 职责：保存物品编号；使用：排序与主键；边界：有效物品 ID。
	itemID int
	// name 职责：保存物品名；使用：展示；边界：非空。
	name string
	// jointProduct 职责：标记是否属于多产物联产物品；使用：前端筛选；边界：无。
	jointProduct bool
	// heatValueMJ 职责：保存物品热值（MJ）；使用：热值通量换算；边界：nil 表示未知。
	heatValueMJ *big.Rat
	// imported 职责：累计外供速率；使用：守恒残差与热值；边界：非负。
	imported *big.Rat
	// produced 职责：累计本地净产出；使用：守恒残差；边界：非负。
	produced *big.Rat
	// consumed 职责：累计本地净消耗；使用：守恒残差；边界：非负。
	consumed *big.Rat
	// target 职责：累计交付目标速率；使用：守恒残差；边界：非负。
	target *big.Rat
	// surplus 职责：累计持续剩余速率；使用：HasSurplus 判定与守恒残差；边界：精确 > 0 即标记过剩。
	surplus *big.Rat
	// grossInput 职责：累计期望毛输入；使用：毛流分析；边界：非负。
	grossInput *big.Rat
	// grossOutput 职责：累计期望毛输出；使用：毛流分析；边界：非负。
	grossOutput *big.Rat
	// localRecycle 职责：累计同产线回流；使用：循环分析；边界：非负。
	localRecycle *big.Rat
}

// BuildStatistics 职责：从已验证量化字段以精确有理数重算全厂分析报告；使用：Solve 收尾及统计接口；边界：缺少能力时按原版精确事实恢复，零中间浮点运算，失败不返回伪造的零统计。
// 逻辑流：1. 加载数据集与事实目录 => 2. 逐条产线按精确有理数核算毛流、净流、负载率与工作/待机功率 => 3. 按精确有理数汇总物料守恒残差、热值通量与建筑分组 => 4. 一次性投影为 statistics.Report。
func BuildStatistics(plan Result) (*statistics.Report, error) {
	d, err := LoadDataset(plan.Dataset)
	if err != nil {
		return nil, err
	}
	c, err := facts.Load()
	if err != nil {
		return nil, err
	}
	report := statistics.Report{
		SchemaVersion:       "factory-statistics/v1",
		Scope:               "planned-manufacturing",
		FactsVersion:        c.Version,
		PlanID:              plan.PlanID,
		DataVersion:         plan.DataVersion,
		GameVersion:         plan.GameVersion,
		Lines:               make([]statistics.Line, 0, len(plan.Productions)),
		Buildings:           []statistics.BuildingGroup{},
		Materials:           []statistics.Material{},
		Heatmap:             []statistics.HeatmapEntry{},
		ProductionLineCount: len(plan.Productions),
		Notes: []string{
			"所有速率单位为件/min，功率为MW；能力与能量均为静态预测。",
			"量化范围只包含制造设备；完整物流、缓存、监测和供电设施在生成后统计。",
			"制造设备按产线平均负载运行，平均功率=增产后工作功率×负载率+待机功率×(1-负载率)。",
			"逐线满载能力不代表全厂可同时满载；增产剂已计入毛输入，不能重复加成。",
			"热值通量以未喷涂物品热值换算，表示能量载体的进出，不表示已经燃烧或建筑散热；散热数据为空。",
		},
	}

	materials := map[int]*exactStatMaterial{}
	getMat := func(id int, name string) *exactStatMaterial {
		if m := materials[id]; m != nil {
			if m.name == "" && name != "" {
				m.name = name
			}
			return m
		}
		if name == "" {
			name = d.ByID[id].Name
		}
		m := &exactStatMaterial{
			itemID:       id,
			name:         name,
			imported:     ratZero(),
			produced:     ratZero(),
			consumed:     ratZero(),
			target:       ratZero(),
			surplus:      ratZero(),
			grossInput:   ratZero(),
			grossOutput:  ratZero(),
			localRecycle: ratZero(),
		}
		if f, ok := c.Lookup(id); ok {
			m.heatValueMJ = ratQuo(ratInt(f.HeatValue), ratInt(1000000))
		}
		materials[id] = m
		return m
	}

	strictExact := resultHasAnyExact(plan)
	itemRatOf := func(r ItemRate) (*big.Rat, error) {
		if strictExact {
			if r.Exact == nil {
				return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("物品 %d 缺少精确流量字段", r.ItemID))
			}
			return ratFromExactWithFloat(r.Exact, r.RatePerMinute)
		}
		return parseExactNumberInput(r.Exact, r.RatePerMinute)
	}
	for _, r := range plan.RawInputs {
		v, rErr := itemRatOf(r)
		if rErr != nil {
			return nil, rErr
		}
		m := getMat(r.ItemID, r.Name)
		m.imported = ratAdd(m.imported, v)
	}
	for _, t := range plan.Targets {
		v, tErr := parseTargetExactRate(t, strictExact)
		if tErr != nil {
			return nil, tErr
		}
		m := getMat(t.ItemID, d.ByID[t.ItemID].Name)
		m.target = ratAdd(m.target, v)
	}
	for _, r := range plan.Leftovers {
		v, rErr := itemRatOf(r)
		if rErr != nil {
			return nil, rErr
		}
		m := getMat(r.ItemID, r.Name)
		m.surplus = ratAdd(m.surplus, v)
	}

	type exactBuildingGroup struct {
		itemID        int
		name          string
		count         int
		utilWeighted  *big.Rat
		power         exactStatPower
		thermalIn     *big.Rat
		thermalOut    *big.Rat
		inputs        map[int]*big.Rat
		outputs       map[int]*big.Rat
		configInputs  map[int]*big.Rat
		configOutputs map[int]*big.Rat
	}
	groups := map[int]*exactBuildingGroup{}
	totalPower := newExactStatPower()
	totalThermalIn, totalThermalOut := ratZero(), ratZero()

	toStatRates := func(m map[int]*big.Rat) []statistics.Rate {
		ids := make([]int, 0, len(m))
		for id, v := range m {
			if v.Sign() > 0 {
				ids = append(ids, id)
			}
		}
		sort.Ints(ids)
		out := make([]statistics.Rate, 0, len(ids))
		for _, id := range ids {
			out = append(out, statistics.NewRate(id, d.ByID[id].Name, m[id]))
		}
		return out
	}

	for index, p := range plan.Productions {
		capacity, vErr := ValidatedProductionCapacity(d, p)
		if vErr != nil {
			return nil, vErr
		}
		outputRat, oErr := parseExactNumberInput(p.OutputExact, p.OutputCount)
		if oErr != nil || outputRat.Sign() <= 0 || p.MachineCount <= 0 {
			return nil, fmt.Errorf("产线%d缺少统计能力", index)
		}
		capOutRat, cErr := parseExactNumberInput(capacity.OutputPerMinuteExact, capacity.OutputPerMinute)
		if cErr != nil || capOutRat.Sign() <= 0 {
			return nil, fmt.Errorf("产线%d缺少统计能力", index)
		}
		loadRat := ratQuo(outputRat, capOutRat)
		if loadRat.Sign() < 0 || loadRat.Cmp(ratOne()) > 0 {
			return nil, fmt.Errorf("产线%d统计能力包含无效负载率", index)
		}
		capPowerRat, cpErr := parseExactNumberInput(capacity.PowerMWExact, capacity.PowerMW)
		if cpErr != nil || capPowerRat.Sign() < 0 {
			return nil, fmt.Errorf("产线%d统计能力包含无效功耗", index)
		}
		exactCountRat, ecErr := parseExactNumberInput(p.ExactMachineCountExact, p.ExactMachineCount)
		if ecErr != nil || exactCountRat.Sign() <= 0 {
			return nil, fmt.Errorf("产线%d缺少精确台数", index)
		}

		// 精确计算单线工作/待机混合功率。
		linePower := newExactStatPower()
		linePower.configuredWorkMW = ratClone(capPowerRat)
		powerMultRat := ratOne()
		if f, ok := c.Lookup(p.MachineID); !ok || !f.PowerKnown || f.Power == nil {
			linePower.missingCount = p.MachineCount
		} else {
			countRat := ratInt(int64(p.MachineCount))
			linePower.idleMW = ratMul(ratMul(ratInt(f.Power.Idle), big.NewRat(3, 50000)), countRat)
			linePower.baseWorkMW = ratMul(ratMul(ratInt(f.Power.Work), big.NewRat(3, 50000)), countRat)
			idlePart := ratMul(linePower.idleMW, ratSub(ratOne(), loadRat))
			linePower.knownExpectedMW = ratAdd(ratMul(capPowerRat, loadRat), idlePart)
			if linePower.baseWorkMW.Sign() > 0 {
				powerMultRat = ratQuo(capPowerRat, linePower.baseWorkMW)
			}
		}

		// 精确计算单线期望毛输入/毛输出、净输入/净输出及热值通量。
		lineGrossIn := map[int]*big.Rat{}
		lineGrossOut := map[int]*big.Rat{}
		lineConfigIn := map[int]*big.Rat{}
		lineConfigOut := map[int]*big.Rat{}
		lineNetIn := map[int]*big.Rat{}
		lineNetOut := map[int]*big.Rat{}
		lineThermalIn, lineThermalOut := ratZero(), ratZero()

		for _, r := range p.Inputs {
			v, rErr := itemRatOf(r)
			if rErr != nil {
				return nil, rErr
			}
			lineNetIn[r.ItemID] = ratAdd(lineNetIn[r.ItemID], v)
			m := getMat(r.ItemID, r.Name)
			m.consumed = ratAdd(m.consumed, v)
		}
		for _, r := range p.Outputs {
			v, rErr := itemRatOf(r)
			if rErr != nil {
				return nil, rErr
			}
			lineNetOut[r.ItemID] = ratAdd(lineNetOut[r.ItemID], v)
			m := getMat(r.ItemID, r.Name)
			m.produced = ratAdd(m.produced, v)
		}
		for _, r := range capacity.GrossInputs {
			v, rErr := itemRatOf(r)
			if rErr != nil {
				return nil, rErr
			}
			expectedV := ratMul(v, loadRat)
			lineConfigIn[r.ItemID] = ratAdd(lineConfigIn[r.ItemID], v)
			lineGrossIn[r.ItemID] = ratAdd(lineGrossIn[r.ItemID], expectedV)
			m := getMat(r.ItemID, r.Name)
			m.grossInput = ratAdd(m.grossInput, expectedV)
			if m.heatValueMJ != nil {
				lineThermalIn = ratAdd(lineThermalIn, ratQuo(ratMul(expectedV, m.heatValueMJ), ratInt(60)))
			}
		}
		for _, r := range capacity.GrossOutputs {
			v, rErr := itemRatOf(r)
			if rErr != nil {
				return nil, rErr
			}
			expectedV := ratMul(v, loadRat)
			lineConfigOut[r.ItemID] = ratAdd(lineConfigOut[r.ItemID], v)
			lineGrossOut[r.ItemID] = ratAdd(lineGrossOut[r.ItemID], expectedV)
			m := getMat(r.ItemID, r.Name)
			m.grossOutput = ratAdd(m.grossOutput, expectedV)
			if inV := lineGrossIn[r.ItemID]; inV != nil && inV.Sign() > 0 {
				m.localRecycle = ratAdd(m.localRecycle, ratMin(inV, expectedV))
			}
			if m.heatValueMJ != nil {
				lineThermalOut = ratAdd(lineThermalOut, ratQuo(ratMul(expectedV, m.heatValueMJ), ratInt(60)))
			}
		}

		jointProducts := []int{}
		if ri, ok := d.RecipeByID[p.RecipeID]; ok && len(d.Recipes[ri].Results) > 1 {
			jointProducts = append(jointProducts, d.Recipes[ri].Results...)
			for _, id := range jointProducts {
				getMat(id, d.ByID[id].Name).jointProduct = true
			}
		}

		item := d.ByID[p.MachineID]
		report.Lines = append(report.Lines, statistics.Line{
			ProductionIndex:      index,
			RecipeID:             p.RecipeID,
			MachineID:            p.MachineID,
			MachineName:          item.Name,
			Count:                p.MachineCount,
			ExactCount:           ratFloat64(exactCountRat),
			ExactCountExact:      exact.FromRat(exactCountRat),
			Utilization:          ratFloat64(loadRat),
			UtilizationExact:     exact.FromRat(loadRat),
			ProliferatorMode:     p.ProliferatorMode,
			Points:               p.IncreasePoints,
			PowerMultiplier:      ratFloat64(powerMultRat),
			PowerMultiplierExact: exact.FromRat(powerMultRat),
			Power:                linePower.toDTO(),
			Inputs:               toStatRates(lineGrossIn),
			Outputs:              toStatRates(lineGrossOut),
			NetInputs:            toStatRates(lineNetIn),
			NetOutputs:           toStatRates(lineNetOut),
			ConfiguredInputs:     toStatRates(lineConfigIn),
			ConfiguredOutputs:    toStatRates(lineConfigOut),
			Thermal: statistics.Thermal{
				InputPotentialMW:       ratFloat64(lineThermalIn),
				InputPotentialMWExact:  exact.FromRat(lineThermalIn),
				OutputPotentialMW:      ratFloat64(lineThermalOut),
				OutputPotentialMWExact: exact.FromRat(lineThermalOut),
				RatedGenerationMWExact: exact.FromRat(ratZero()),
				RatedFuelUseMWExact:    exact.FromRat(ratZero()),
			},
			JointProducts: jointProducts,
		})

		g := groups[p.MachineID]
		if g == nil {
			g = &exactBuildingGroup{
				itemID:        p.MachineID,
				name:          item.Name,
				utilWeighted:  ratZero(),
				power:         newExactStatPower(),
				thermalIn:     ratZero(),
				thermalOut:    ratZero(),
				inputs:        map[int]*big.Rat{},
				outputs:       map[int]*big.Rat{},
				configInputs:  map[int]*big.Rat{},
				configOutputs: map[int]*big.Rat{},
			}
			groups[p.MachineID] = g
		}
		g.count += p.MachineCount
		g.utilWeighted = ratAdd(g.utilWeighted, ratMul(loadRat, ratInt(int64(p.MachineCount))))
		g.power.add(linePower)
		g.thermalIn = ratAdd(g.thermalIn, lineThermalIn)
		g.thermalOut = ratAdd(g.thermalOut, lineThermalOut)
		for id, v := range lineGrossIn {
			g.inputs[id] = ratAdd(g.inputs[id], v)
		}
		for id, v := range lineGrossOut {
			g.outputs[id] = ratAdd(g.outputs[id], v)
		}
		for id, v := range lineConfigIn {
			g.configInputs[id] = ratAdd(g.configInputs[id], v)
		}
		for id, v := range lineConfigOut {
			g.configOutputs[id] = ratAdd(g.configOutputs[id], v)
		}
		totalPower.add(linePower)
		report.ProductionMachineCount += p.MachineCount
	}

	report.BuildingCount = report.ProductionMachineCount
	report.Power = totalPower.toDTO()

	matIDs := make([]int, 0, len(materials))
	for id := range materials {
		matIDs = append(matIDs, id)
	}
	sort.Ints(matIDs)
	for _, id := range matIDs {
		m := materials[id]
		residual := ratSub(ratAdd(m.imported, m.produced), ratAdd(ratAdd(m.consumed, m.target), m.surplus))
		hasSurplus := m.surplus.Sign() > 0
		if hasSurplus {
			report.HasSurplus = true
			report.SurplusItemCount++
		}
		importMW, exportMW := ratZero(), ratZero()
		var heatPtr *float64
		var heatExact *exact.Rational
		if m.heatValueMJ != nil {
			heatPtr = statistics.Number(ratFloat64(m.heatValueMJ))
			heatExact = exact.FromRat(m.heatValueMJ)
			importMW = ratQuo(ratMul(m.imported, m.heatValueMJ), ratInt(60))
			exportMW = ratQuo(ratMul(ratAdd(m.target, m.surplus), m.heatValueMJ), ratInt(60))
		}
		totalThermalIn = ratAdd(totalThermalIn, importMW)
		totalThermalOut = ratAdd(totalThermalOut, exportMW)
		report.Materials = append(report.Materials, statistics.Material{
			ItemID:                 m.itemID,
			Name:                   m.name,
			Imported:               ratFloat64(m.imported),
			ImportedExact:          exact.FromRat(m.imported),
			Produced:               ratFloat64(m.produced),
			ProducedExact:          exact.FromRat(m.produced),
			Consumed:               ratFloat64(m.consumed),
			ConsumedExact:          exact.FromRat(m.consumed),
			Target:                 ratFloat64(m.target),
			TargetExact:            exact.FromRat(m.target),
			Surplus:                ratFloat64(m.surplus),
			SurplusExact:           exact.FromRat(m.surplus),
			GrossInput:             ratFloat64(m.grossInput),
			GrossInputExact:        exact.FromRat(m.grossInput),
			GrossOutput:            ratFloat64(m.grossOutput),
			GrossOutputExact:       exact.FromRat(m.grossOutput),
			LocalRecycle:           ratFloat64(m.localRecycle),
			LocalRecycleExact:      exact.FromRat(m.localRecycle),
			BalanceResidual:        ratFloat64(residual),
			BalanceResidualExact:   exact.FromRat(residual),
			HeatValueMJ:            heatPtr,
			HeatValueMJExact:       heatExact,
			ImportPotentialMW:      ratFloat64(importMW),
			ImportPotentialMWExact: exact.FromRat(importMW),
			ExportPotentialMW:      ratFloat64(exportMW),
			ExportPotentialMWExact: exact.FromRat(exportMW),
			JointProduct:           m.jointProduct,
			HasSurplus:             hasSurplus,
		})
	}
	report.Thermal = statistics.Thermal{
		InputPotentialMW:       ratFloat64(totalThermalIn),
		InputPotentialMWExact:  exact.FromRat(totalThermalIn),
		OutputPotentialMW:      ratFloat64(totalThermalOut),
		OutputPotentialMWExact: exact.FromRat(totalThermalOut),
		RatedGenerationMWExact: exact.FromRat(ratZero()),
		RatedFuelUseMWExact:    exact.FromRat(ratZero()),
	}

	groupIDs := make([]int, 0, len(groups))
	for id := range groups {
		groupIDs = append(groupIDs, id)
	}
	sort.Ints(groupIDs)
	for _, id := range groupIDs {
		g := groups[id]
		avgUtil := ratQuo(g.utilWeighted, ratInt(int64(g.count)))
		report.Buildings = append(report.Buildings, statistics.BuildingGroup{
			ItemID:            g.itemID,
			Name:              g.name,
			Category:          statistics.Category(g.itemID),
			Count:             g.count,
			Utilization:       statistics.Number(ratFloat64(avgUtil)),
			UtilizationExact:  exact.FromRat(avgUtil),
			Power:             g.power.toDTO(),
			Inputs:            toStatRates(g.inputs),
			Outputs:           toStatRates(g.outputs),
			ConfiguredInputs:  toStatRates(g.configInputs),
			ConfiguredOutputs: toStatRates(g.configOutputs),
			Thermal: statistics.Thermal{
				InputPotentialMW:       ratFloat64(g.thermalIn),
				InputPotentialMWExact:  exact.FromRat(g.thermalIn),
				OutputPotentialMW:      ratFloat64(g.thermalOut),
				OutputPotentialMWExact: exact.FromRat(g.thermalOut),
				RatedGenerationMWExact: exact.FromRat(ratZero()),
				RatedFuelUseMWExact:    exact.FromRat(ratZero()),
			},
		})
	}
	return &report, nil
}
