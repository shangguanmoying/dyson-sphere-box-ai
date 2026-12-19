package statistics

// 文件职责：用最终实体以精确有理数补足设施数、电耗及热力图定位；使用：蓝图获选后一次调用；边界：零中间浮点叠加，不遍历搜索候选、不把分拣器忙碌程度从制造负载强行推断。

import (
	"context"
	"fmt"
	"math/big"
	"sort"

	"DysonSphereBox/helper/factory/statistics/facts"
	"DysonSphereBox/utils/exact"
)

// Entity 职责：承载统计所需的最小实体投影；使用：生成器适配；边界：生产关联必须来自真实机器绑定，其余为 -1；坐标属于几何定位保持 float64。
type Entity struct {
	// Index 职责：保存最终建筑数组下标；使用：热力图定位与重复校验；边界：唯一非负。
	Index int
	// ItemID 职责：保存建筑物品原型编号；使用：功耗目录查找与设施分组；边界：有效物品 ID。
	ItemID int
	// ProductionIndex 职责：关联量化产线下标；使用：制造负载均摊；边界：非制造设备为 -1。
	ProductionIndex int
	// AreaIndex 职责：保存最终蓝图区域编号；使用：热力图局部坐标解释；边界：几何字段。
	AreaIndex int
	// X 职责：蓝图局部横坐标；使用：热力图定位；边界：几何字段。
	X float64
	// Y 职责：蓝图局部纵坐标；使用：热力图定位；边界：几何字段。
	Y float64
	// Z 职责：蓝图局部高度坐标；使用：热力图定位；边界：几何字段。
	Z float64
}

// EnrichBlueprint 职责：以精确有理数替换制造预估数量为最终实体数量并汇总功耗与热值；使用：正式蓝图出口；边界：只修改本次新报告，不修改量化快照，保留未知功耗与几何坐标。
// 逻辑流：1. 预解析每条产线精确负载与单台均摊功率/热值 => 2. 核验实体编号与机器绑定 => 3. 按原型以 *big.Rat 精确累加设施功率与热值 => 4. 一次性投影为完整设施清单与热力图。
func EnrichBlueprint(ctx context.Context, r *Report, entities []Entity, space Space) error {
	c, err := facts.Load()
	if err != nil {
		return err
	}
	planned := map[int]BuildingGroup{}
	for _, g := range r.Buildings {
		planned[g.ItemID] = g
	}

	// 预先将每条产线的负载、满载功率与热值通量解析为只读精确有理数，避免逐台实体重复解析或浮点均摊漂移。
	type lineExactBasis struct {
		util             *big.Rat
		perMachineConfig *big.Rat
		perMachineInMW   *big.Rat
		perMachineOutMW  *big.Rat
	}
	lineBasis := make([]lineExactBasis, len(r.Lines))
	for i, line := range r.Lines {
		if line.Count <= 0 {
			return fmt.Errorf("产线%d机器数无效", i)
		}
		countRat := exact.Int(int64(line.Count))
		util := optRat(line.UtilizationExact, line.Utilization)
		cfg := optRat(line.Power.ConfiguredWorkMWExact, line.Power.ConfiguredWorkMW)
		inMW := optRat(line.Thermal.InputPotentialMWExact, line.Thermal.InputPotentialMW)
		outMW := optRat(line.Thermal.OutputPotentialMWExact, line.Thermal.OutputPotentialMW)
		lineBasis[i] = lineExactBasis{
			util:             util,
			perMachineConfig: exact.MustQuo(cfg, countRat),
			perMachineInMW:   exact.MustQuo(inMW, countRat),
			perMachineOutMW:  exact.MustQuo(outMW, countRat),
		}
	}

	type groupAcc struct {
		dto     BuildingGroup
		power   exactPowerAcc
		thermal exactThermalAcc
	}
	groups := map[int]*groupAcc{}
	machineCounts := make([]int, len(r.Lines))
	seen := map[int]bool{}
	totalPower := newExactPowerAcc()
	// 保留全厂外部物料热值边界（InputPotentialMW/OutputPotentialMW），仅按真实实体重算发电与燃料额定值。
	totalThermal := exactThermalAcc{
		inputPotentialMW:  optRat(r.Thermal.InputPotentialMWExact, r.Thermal.InputPotentialMW),
		outputPotentialMW: optRat(r.Thermal.OutputPotentialMWExact, r.Thermal.OutputPotentialMW),
		ratedGenerationMW: exact.Zero(),
		ratedFuelUseMW:    exact.Zero(),
	}
	r.Buildings = []BuildingGroup{}
	r.Heatmap = []HeatmapEntry{}

	for _, e := range entities {
		if err := ctx.Err(); err != nil {
			return err
		}
		if seen[e.Index] {
			return fmt.Errorf("统计建筑编号%d重复", e.Index)
		}
		seen[e.Index] = true
		f, known := c.Lookup(e.ItemID)
		known = known && f.PowerKnown
		g := groups[e.ItemID]
		if g == nil {
			dto := BuildingGroup{
				ItemID: e.ItemID, Name: f.Name, Category: Category(e.ItemID),
				Inputs: []Rate{}, Outputs: []Rate{}, ConfiguredInputs: []Rate{}, ConfiguredOutputs: []Rate{},
			}
			if p, ok := planned[e.ItemID]; ok {
				dto.Name = p.Name
				dto.Inputs = p.Inputs
				dto.Outputs = p.Outputs
				dto.ConfiguredInputs = p.ConfiguredInputs
				dto.ConfiguredOutputs = p.ConfiguredOutputs
				dto.Utilization = p.Utilization
				dto.UtilizationExact = exact.CloneRational(p.UtilizationExact)
			}
			if dto.Name == "" {
				dto.Name = fmt.Sprintf("物品 %d", e.ItemID)
			}
			g = &groupAcc{dto: dto, power: newExactPowerAcc(), thermal: newExactThermalAcc()}
			groups[e.ItemID] = g
		}
		g.dto.Count++

		power := newExactPowerAcc()
		heat := newExactThermalAcc()
		var load *float64
		var loadExact *exact.Rational
		if !known {
			power.missingCount = 1
		} else if f.Power != nil {
			if f.Power.Consumer {
				power.idleMW = exact.Mul(exact.Int(f.Power.Idle), wattPerTickToMW)
				power.baseWorkMW = exact.Mul(exact.Int(f.Power.Work), wattPerTickToMW)
				power.configuredWorkMW = exact.Clone(power.baseWorkMW)
				if exact.IsPositive(power.baseWorkMW) || exact.IsPositive(power.idleMW) {
					power.unknownCount = 1
				}
			}
			heat.ratedGenerationMW = exact.Mul(exact.Int(f.Power.Generation), wattPerTickToMW)
			heat.ratedFuelUseMW = exact.Mul(exact.Int(f.Power.FuelUse), wattPerTickToMW)
		}

		if e.ProductionIndex >= 0 {
			if e.ProductionIndex >= len(r.Lines) {
				return fmt.Errorf("统计产线下标越界")
			}
			line := r.Lines[e.ProductionIndex]
			if line.MachineID != e.ItemID {
				return fmt.Errorf("统计制造设备绑定与产线不符")
			}
			machineCounts[e.ProductionIndex]++
			basis := lineBasis[e.ProductionIndex]
			power = linePowerAcc(c, e.ItemID, 1, basis.util, basis.perMachineConfig)
			load = Number(exact.Float64(basis.util))
			loadExact = exact.FromRat(basis.util)
			heat.inputPotentialMW = exact.Clone(basis.perMachineInMW)
			heat.outputPotentialMW = exact.Clone(basis.perMachineOutMW)
		} else if g.dto.Utilization != nil || g.dto.UtilizationExact != nil {
			g.dto.Utilization = nil
			g.dto.UtilizationExact = nil
		}

		g.power.add(power)
		totalPower.add(power)
		g.thermal.add(heat)

		if e.ProductionIndex >= 0 || !known || exact.IsPositive(power.configuredWorkMW) || exact.IsPositive(power.idleMW) || exact.IsPositive(heat.ratedGenerationMW) {
			pDTO := power.toDTO()
			r.Heatmap = append(r.Heatmap, HeatmapEntry{
				BuildingIndex:         e.Index,
				ItemID:                e.ItemID,
				ProductionIndex:       e.ProductionIndex,
				AreaIndex:             e.AreaIndex,
				X:                     e.X,
				Y:                     e.Y,
				Z:                     e.Z,
				Utilization:           load,
				UtilizationExact:      loadExact,
				ExpectedMW:            pDTO.ExpectedMW,
				ExpectedMWExact:       pDTO.ExpectedMWExact,
				ConfiguredWorkMW:      pDTO.ConfiguredWorkMW,
				ConfiguredWorkMWExact: pDTO.ConfiguredWorkMWExact,
				Thermal:               heat.toDTO(),
			})
		}
	}

	for i, count := range machineCounts {
		if count != r.Lines[i].Count {
			return fmt.Errorf("产线%d统计机器数%d与量化%d不符", i, count, r.Lines[i].Count)
		}
	}
	for _, g := range groups {
		g.dto.Power = g.power.toDTO()
		g.dto.Thermal = g.thermal.toDTO()
		r.Buildings = append(r.Buildings, g.dto)
		totalThermal.ratedGenerationMW = exact.Add(totalThermal.ratedGenerationMW, g.thermal.ratedGenerationMW)
		totalThermal.ratedFuelUseMW = exact.Add(totalThermal.ratedFuelUseMW, g.thermal.ratedFuelUseMW)
	}
	r.Power = totalPower.toDTO()
	r.Thermal = totalThermal.toDTO()

	sort.Slice(r.Buildings, func(i, j int) bool { return r.Buildings[i].ItemID < r.Buildings[j].ItemID })
	sort.Slice(r.Heatmap, func(i, j int) bool { return r.Heatmap[i].BuildingIndex < r.Heatmap[j].BuildingIndex })
	r.BuildingCount = len(entities)
	r.Space = &space
	r.Scope = "generated-blueprint"
	r.Notes = append(r.Notes,
		"实体清单按实际生成原型计数，包括自动升级后的传送带和分拣器；不把产线产出的建筑物品算作已建设施。",
		"分拣器实际忙碌率、物流塔及配送器充电和运送功耗依赖运行状态/科技；提供原型额定值，未知运行负载的预测为null，KnownExpectedMW只含可估算部分。",
		"占地为最终Area局部格网的保守投影并集，不是碰撞体积或地表平方米；建筑占地排除带和分拣器，叠层只算一次。",
		"热力图制造负载按同产线各台均匀分配；其余用电设施负载未知。无耗电传送带不生成无意义热力图点。",
	)
	return nil
}
