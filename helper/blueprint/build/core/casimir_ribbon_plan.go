package build

// 职责：从规范流和满载机数导出连续工序的两道整数分区。
// 使用：普通塔的整数工序轨候选；边界：最终仍执行公共物料、碰撞、槽位及喷涂核验。

import (
	"context"
	"fmt"
	"math"
	"math/big"
	"slices"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

type casimirRibbonKey struct{}

type casimirRibbonPlan struct {
	casimirLayout
	upstreamItem, upstreamOwner int
}

// planCasimirRibbon 从实际优先消费工序反查满载整数支链，并保留原配比和单层塔口。
func planCasimirRibbon(input *PreparedInput, tracks casimirTracksPlan) (casimirRibbonPlan, bool) {
	if input.request.Density != densityStandard || tracks.regions < 2 || !stationGroundModuleZone(input) ||
		input.request.Setting.EnableIntermediateBuffer || input.request.Setting.StationInputPilerLevel > 1 {
		return casimirRibbonPlan{}, false
	}
	downstream, ok := casimirLayoutPlan(input, tracks, casimirDirect)
	if !ok {
		return casimirRibbonPlan{}, false
	}
	if _, ok := casimirLayoutPlan(input, tracks, casimirPaired); !ok {
		return casimirRibbonPlan{}, false
	}
	nodes := make(map[string]quant.FlowNode, len(input.graph.Nodes))
	for _, node := range input.graph.Nodes {
		nodes[node.ID] = node
	}
	for _, edge := range input.graph.Edges {
		source, target := nodes[edge.SourceNodeID], nodes[edge.TargetNodeID]
		if edge.FlowKind != "internal" || source.Kind != "production" || target.Kind != "production" ||
			target.ProductionIndex != downstream.producer || source.ProductionIndex == downstream.consumer {
			continue
		}
		return casimirRibbonPlan{casimirLayout: downstream, upstreamItem: edge.ItemID, upstreamOwner: source.ProductionIndex}, true
	}
	return casimirRibbonPlan{}, false
}

func ribbonPlan(ctx context.Context) (casimirRibbonPlan, bool) {
	if ctx == nil {
		return casimirRibbonPlan{}, false
	}
	plan, ok := ctx.Value(casimirRibbonKey{}).(casimirRibbonPlan)
	return plan, ok
}

// ribbonMiddleRows 让最短的单带整数份额仍可经两个短行消耗，再交给公共分区核销。
func (b *builder) ribbonMiddleRows(rows []*transportRow, plan casimirRibbonPlan, regions int) ([]*transportRow, error) {
	var source, target *transportRow
	targetLimit := 0
	for _, row := range rows {
		switch row.owner {
		case plan.upstreamOwner:
			source = row
		case plan.producer:
			target = row
			targetLimit = max(targetLimit, row.count)
		}
	}
	if source == nil || target == nil || source.info.Capacity == nil || regions < 2 {
		return nil, refineryPairError("连续工序轨缺少上游配置份额")
	}
	s, t := source.info.MachineCount/regions, target.info.MachineCount/regions
	units := supplyMachineGCD(s, t)
	if units < 2 {
		return nil, refineryPairError("连续工序轨无法形成多个整数份额")
	}
	rate := exact.MustQuo(source.info.facts.ConfiguredGrossOutputs[plan.upstreamItem], exact.Int(int64(regions*units)))
	if !exact.IsPositive(rate) {
		return nil, refineryPairError("连续工序轨缺少上游单份额实际产量")
	}
	maxUnits := rateFloorCount(exact.MustQuo(b.logistics.beltCapacity, rate))
	if maxUnits < 1 || maxUnits >= units {
		return nil, refineryPairError("连续工序轨不需要多条单件主带或单份额超带宽")
	}
	bands := (units + maxUnits - 1) / maxUnits
	smallest := (units / bands) * (t / units)
	largest := ((units + bands - 1) / bands) * (t / units)
	limit := min(targetLimit, smallest-1, (largest+1)/2)
	if limit < 4 || largest > 4*limit {
		return nil, refineryPairError("连续工序轨无法在已有机器槽位下形成短行")
	}
	result := make([]*transportRow, 0, len(rows))
	replaced := false
	for _, row := range rows {
		if row.owner != target.owner {
			result = append(result, row)
		} else if !replaced {
			replaced = true
			for range regions {
				result = appendExactSupplyRows(result, target, exactSupplyPartition{}, t, limit)
			}
		}
	}
	return result, nil
}

// ribbonTerminalRows 将下游整数份额分至同一实际物料分区，氢轨各自受原单件带宽约束。
func (b *builder) ribbonTerminalRows(rows []*transportRow, plan casimirRibbonPlan) ([]*transportRow, error) {
	var parts []exactSupplyPartition
	counts := map[exactSupplyPartition]int{}
	targetLimit := 0
	var base *transportRow
	for _, row := range rows {
		if row.owner == plan.consumer {
			targetLimit = max(targetLimit, row.count)
			base = row
		}
		if row.owner != plan.producer {
			continue
		}
		if row.supplyPartition.item != plan.upstreamItem || row.supplyPartition.group == 0 {
			return nil, refineryPairError("三级工序共享轨需要首级真实整数分区")
		}
		group := exactSupplyPartition{item: plan.item, group: row.supplyPartition.group}
		if counts[group] == 0 {
			parts = append(parts, group)
		}
		counts[group] += row.count * plan.ratio
		row.ribbonPartition = group
	}
	if base == nil || targetLimit < 4 || len(parts) < 2 {
		return nil, refineryPairError("三级工序没有可重复的实际消费行")
	}
	var targets []*transportRow
	total := 0
	for _, group := range parts {
		count := counts[group]
		rate := exact.MustQuo(exact.Mul(exact.Int(int64(count)), base.info.facts.ConfiguredGrossInputs[plan.item]), exact.Int(int64(base.info.MachineCount)))
		if count <= targetLimit || !exact.IsPositive(rate) || exact.Cmp(rate, b.logistics.beltCapacity) > 0 {
			return nil, refineryPairError("三级共享轨须容纳多行且不超过一条单件带")
		}
		start := len(targets)
		targets = appendExactSupplyRows(targets, base, exactSupplyPartition{}, count, targetLimit)
		for _, row := range targets[start:] {
			row.ribbonPartition = group
		}
		total += count
	}
	if total != base.info.MachineCount {
		return nil, refineryPairError("三级工序整数配比未覆盖全部生产设备")
	}
	result := make([]*transportRow, 0, len(rows))
	added := false
	for _, row := range rows {
		if row.owner != plan.consumer {
			result = append(result, row)
		} else if !added {
			result, added = append(result, targets...), true
		}
	}
	return result, nil
}

// ribbonIntakeAlreadySized 复用喷涂前的真实直带头，合流保持在取料点及喷涂之前。
func ribbonIntakeAlreadySized(group *denseMaterialNetwork, sources []*transportRoute) bool {
	if len(group.rows) == 0 || len(sources) != 2 {
		return false
	}
	row := group.rows[0]
	part := row.partitionForItem(group.item)
	if part.item != group.item || part.group == 0 {
		return false
	}
	for _, source := range sources {
		from := source.from
		if from == nil || from.partitionForItem(group.item) != part {
			return false
		}
	}
	stub := row.inputStubs[group.item]
	if len(stub) < 3 || stub[0] != group.supplyHead || stub[0] == nil || stub[0].output == nil || row.line == nil {
		return false
	}
	coater, ok := stationRowCoaterOnTrack(row, group.item)
	if !ok {
		return false
	}
	dir, ok := consumptionHeading(stub[0].a, stub[0].output.a)
	if !ok || math.Hypot(stub[0].a.x-coater.a.x, stub[0].a.y-coater.a.y) < 4 {
		return false
	}
	for i, node := range stub {
		if node == nil || !surfaceIsBelt(node.record.ItemID) || node.a.z != coater.a.z || node.output == nil || node.record.OutputToSlot != 1 {
			return false
		}
		if i+1 < len(stub) && node.output != stub[i+1] {
			return false
		}
		nextDir, straight := consumptionHeading(node.a, node.output.a)
		if !straight || nextDir != dir {
			return false
		}
	}
	input := denseMaterialInputIndex(row, group.item)
	return input >= 0 && input < len(row.line.inputs) && len(row.line.inputs[input]) != 0 && stub[len(stub)-1].output == row.line.inputs[input][0]
}

func (b *builder) recordRibbonStockFloor(graph *quant.FlowGraph, rows []*transportRow) {
	ports := new(big.Int)
	for _, edge := range graph.Edges {
		if edge.FlowKind == "external-input" && exact.IsPositive(edgeAmount(edge)) {
			ports.Add(ports, exact.CeilInt(exact.MustQuo(edgeAmount(edge), b.logistics.beltCapacity)))
		}
	}
	machines, arms := 0, 0
	for _, row := range rows {
		machines += row.count
		arms += row.count * (len(row.recipe.Items) + len(row.recipe.Results))
	}
	appendUniqueRuleChecks(b, LogisticsCheck{RuleID: "casimir-ribbon-floor", Status: "passed", Message: fmt.Sprintf(
		"%d台设备，独立逐机取放轨至少%d根机器臂；逐规范进口边取整需%s条单件供料带", machines, arms, ports)})
}

func sameRibbonPartition(group *denseMaterialNetwork) (exactSupplyPartition, bool) {
	if len(group.rows) < 2 || group.tapped || group.splitInput != nil {
		return exactSupplyPartition{}, false
	}
	part := group.rows[0].partitionForItem(group.item)
	return part, part.item == group.item && part.group != 0 && !slices.ContainsFunc(group.rows, func(row *transportRow) bool {
		return row.partitionForItem(group.item) != part
	})
}

func (b *builder) ribbonSerialContinuation(row *transportRow, item int) bool {
	if b.denseMaterialNetworks == nil {
		return false
	}
	for _, group := range b.denseMaterialNetworks.groups {
		if group.item == item && group.coatedSerial && !group.tapped && group.splitInput == nil &&
			slices.Contains(group.rows[1:], row) {
			return true
		}
	}
	return false
}

func ribbonRailEligible(route *transportRoute) bool {
	return route.from != nil && route.to != nil && route.edge.FlowKind == "internal" &&
		route.inputRole == recipeInputRole && route.priorityInput == nil && route.routingEntry == nil &&
		route.from.partitionForItem(route.edge.ItemID).group != 0
}
