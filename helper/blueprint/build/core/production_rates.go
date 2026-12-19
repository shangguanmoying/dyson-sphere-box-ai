package build

// 文件职责：解释蓝图期望物流与整数设备配置能力的不同口径。
// 使用：所有模式在最终出口登记速率诊断；边界：不改规范流边，不把条件满负荷能力当作实测或整线物流保证。

import (
	"fmt"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

// annotateLineProductionRates 职责：把机器行的配置毛流绑定到不可裁除的真实分拣器接点；使用：基础机器行装配收尾；边界：旧快照无能力时不伪造速率，不改期望供需或机器数。
func (b *builder) annotateLineProductionRates(l *line) error {
	return b.annotateLineProductionRatesForDirect(l, productionDirectPorts{})
}

// annotateLineProductionRatesForDirect 只对仍有实际机器带的物料生成带标注，直接臂由规范 lane 报告。
func (b *builder) annotateLineProductionRatesForDirect(l *line, direct productionDirectPorts) error {
	p := l.info
	if p.Capacity == nil || p.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad {
		return nil
	}
	capacity, err := transport.BeltCapacityRat(b.setting.BeltLv)
	if err != nil {
		return err
	}
	machines := len(l.machines)
	for _, side := range []struct {
		output bool
		items  []int
		rows   [][]*placed
	}{{false, l.recipe.Items, l.inputs}, {true, l.recipe.Results, l.outputs}} {
		for index, item := range side.items {
			if len(side.rows[index]) == 0 && direct.has(!side.output, index) {
				continue
			}
			f := p.facts
			configured := f.RowConfiguredGrossOutput(item, machines)
			plannedGross := f.RowExpectedGrossOutput(item, machines)
			plannedNet := p.rowNetRate(item, machines, false)
			if !side.output {
				configured = f.RowConfiguredRecipeInput(item, machines)
				plannedGross = f.RowExpectedRecipeInput(item, machines)
				role, err := productionRoleInputRate(p, l.recipe, item, recipeInputRole)
				if err != nil {
					return err
				}
				share, err := f.ScaleShare(machines)
				if err != nil {
					return err
				}
				plannedNet = exact.Mul(role, share)
			}
			limit := capacity
			if !side.output && l.packedInput == item && b.policy != nil && b.policy.packedCollider {
				// 这里只准装配已限定的重氢双件候选，冻结后从实物重新校验。
				limit = exact.Mul(exact.Int(2), capacity)
				if len(l.machines) == sharedColliderCount {
					limit = exact.Mul(exact.Int(4), capacity)
				}
			} else if !side.output && stackFieldsEnabled(b.generationCtx) && item != productionSprayItem(p) {
				// 临时额度只用于独立行原料。在塔实际接线和最终记录上重新证明。
				limit = exact.Mul(limit, exact.Int(int64(b.setting.StationInputPilerLevel)))
			}
			if !exact.IsPositive(configured) || exact.Cmp(configured, limit) > 0 || exact.Cmp(configured, exact.Int(2147483647)) > 0 {
				return &blueprint.Error{Code: "GEN_E_PORT_CAPACITY", Message: fmt.Sprintf("配方 %d 物品 %d 机器带配置满负荷 %.6f/min 超过等级 %d 单带能力 %.6f/min，不能仅缩小标注", p.RecipeID, item, exact.Float64(configured), b.setting.BeltLv, exact.Float64(capacity))}
			}
			anchor := productionRateAnchor(l, side.rows[index], side.output)
			if l.colliderCorridor && side.output {
				anchor = side.rows[index][0]
			}
			if anchor == nil || anchor.productionRate != nil {
				return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: fmt.Sprintf("配方 %d 物品 %d 缺少独立真实机器接带格", p.RecipeID, item)}
			}
			direction := "input"
			if side.output {
				direction = "output"
			}
			anchor.productionRate = &ProductionRateAnnotation{
				ProductionIndex: l.machines[0].owner, RecipeID: p.RecipeID, ItemID: item, Direction: direction,
				MachineCount: len(l.machines), BuildingIndex: -1,
				plannedRate: plannedGross, plannedNet: plannedNet,
				configuredRate: configured, DisplayedRatePerMinute: int(beltRateLabel(configured)), Basis: quant.ProductionCapacityBasisConfiguredFullLoad,
			}
		}
	}
	return nil
}

// productionRateAnchor 职责：选择实际机器臂所连的整行带流入口或汇集端；使用：双速率标注；边界：不选可裁除空尾，不把中间局部流量误作整行接口。
func productionRateAnchor(l *line, row []*placed, output bool) *placed {
	if len(row) == 0 {
		return nil
	}
	machines := make(map[*placed]bool, len(l.machines))
	for _, machine := range l.machines {
		machines[machine] = true
	}
	connected := map[*placed]bool{}
	for _, entity := range l.all {
		if entity.record.ItemID < 2011 || entity.record.ItemID > 2014 {
			continue
		}
		if output && machines[entity.input] {
			connected[entity.output] = true
		} else if !output && machines[entity.output] {
			connected[entity.input] = true
		}
	}
	ascending := len(row) < 2 || row[0].output == row[1]
	var anchor *placed
	for _, belt := range row {
		if !connected[belt] {
			continue
		}
		anchor = belt
		if !output || !ascending {
			break
		}
	}
	return anchor
}

// finalizeProductionRateAnnotations 职责：在最终重排编号后写入真实带图标数字并导出双速率；使用：finish 编码前；边界：只改标记参数，规范 lane/外供/目标流量保持不变。
func (b *builder) finalizeProductionRateAnnotations(records []blueprint.Building) error {
	if b.logistics == nil || len(records) != len(b.all) {
		return &blueprint.Error{Code: "GEN_E_FLOW", Message: "机器速率标注缺少最终物流摘要或编号表"}
	}
	b.logistics.RateAnnotations = []ProductionRateAnnotation{}
	for index, entity := range b.all {
		annotation := entity.productionRate
		if annotation == nil {
			continue
		}
		if !surfaceIsBelt(entity.record.ItemID) || !exact.IsPositive(annotation.configuredRate) {
			return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "机器速率标注没有关联有效真实传送带"}
		}
		value := *annotation
		value.BuildingIndex = index
		entity.record.Parameters = []int32{int32(value.ItemID), int32(value.DisplayedRatePerMinute)}
		records[index].Parameters = append([]int32(nil), entity.record.Parameters...)
		b.logistics.RateAnnotations = append(b.logistics.RateAnnotations, value)
	}
	if len(b.logistics.RateAnnotations) > 0 {
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "machine-rate-annotations", Status: "passed", Message: fmt.Sprintf("%d 个真实机器带接点按本行整数设备配置满负荷毛流标注，向上取整仅用于游戏数字显示；期望毛流与净流另列，外部边界仍按分配流量标注，不宣称全厂同时满负荷或实测产量", len(b.logistics.RateAnnotations))})
	}
	return nil
}

// recordProductionRateBasis 职责：在生成结果中保留双速率及未降速边界；使用：finish；边界：旧快照缺少能力时明确要求重新量化，不从期望值伪造满负荷数据。
func (b *builder) recordProductionRateBasis(lines []productionLine) {
	if b.logistics == nil || len(lines) == 0 {
		return
	}
	checks := b.logistics.Checks[:0]
	for _, check := range b.logistics.Checks {
		if check.RuleID != "machine-throttle" && check.RuleID != "configured-full-load" {
			checks = append(checks, check)
		}
	}
	b.logistics.Checks = checks
	missing := 0
	for _, production := range lines {
		capacity := production.Capacity
		if capacity == nil || capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad {
			missing++
			continue
		}
		if exact.Cmp(production.facts.Utilization, exact.One()) < 0 {
			b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{
				RuleID: "machine-throttle", Status: "unverified",
				Message: fmt.Sprintf("配方 %d 主产物期望净速率 %.3f/min，%d 台设备的配置满负荷净能力 %.3f/min；设备未写入降速，实际产量取决于供料、电力和出货，不能由期望值或满负荷值代替游戏测产", production.RecipeID, exact.Float64(production.facts.OutputPerMinute), production.MachineCount, exact.Float64(production.facts.FullOutputPerMinute)),
			})
		}
	}
	message := "机器行按单机满负荷毛流拆分带宽、核验分拣器并标注机器带配置速率；跨行与跨节点线路及外部边界按期望净流量守恒规划，未证明所有节点可同时满负荷，也未提供实测产量"
	if missing > 0 {
		message += fmt.Sprintf("；%d 条旧产线缺少配置能力字段，需重新量化后查看双速率", missing)
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "configured-full-load", Status: "unverified", Message: message})
}
