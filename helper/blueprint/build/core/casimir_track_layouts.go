package build

// 文件职责：比较整数区间的一对一产物供料与成对卡晶排共轨。

import (
	"sort"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

type casimirLayoutKey struct{}

const (
	casimirDirect = "direct"
	casimirPaired = "paired"
)

type casimirLayout struct {
	kind                            string
	item, producer, consumer, ratio int
}

// casimirLayoutPlan 只接受真实图上一对整数配平的单产物支链。
// 其产物仍须经过下游的实际喷涂机，故供料使用带接缝。
func casimirLayoutPlan(input *PreparedInput, regions casimirTracksPlan, kind string) (casimirLayout, bool) {
	if kind == casimirPaired {
		target := input.request.productions[regions.supply.owner]
		recipe, err := datasetRecipeForProduction(input.dataset, target)
		if err != nil || target.MachineType != 2 || len(recipe.Items) != 3 || len(recipe.Results) != 1 {
			return casimirLayout{}, false
		}
		return casimirLayout{kind: kind, consumer: regions.supply.owner}, true
	}
	if kind != casimirDirect {
		return casimirLayout{}, false
	}
	target := input.request.productions[regions.supply.owner]
	nodes := map[string]quant.FlowNode{}
	for _, node := range input.graph.Nodes {
		nodes[node.ID] = node
	}
	for _, edge := range input.graph.Edges {
		a, c := nodes[edge.SourceNodeID], nodes[edge.TargetNodeID]
		if edge.FlowKind != "internal" || a.Kind != "production" || c.Kind != "production" ||
			c.ProductionIndex != regions.supply.owner || edge.ItemID == regions.supply.item {
			continue
		}
		producer := input.request.productions[a.ProductionIndex]
		if producer.MachineCount <= 0 || target.MachineCount%producer.MachineCount != 0 || producer.MachineCount%regions.regions != 0 {
			continue
		}
		ratio := target.MachineCount / producer.MachineCount
		if ratio < 2 || ratio > 4 {
			continue
		}
		source, sErr := datasetRecipeForProduction(input.dataset, producer)
		if sErr != nil || len(source.Results) != 1 || source.Results[0] != edge.ItemID {
			continue
		}
		if !exact.Equal(producer.facts.ConfiguredGrossOutputs[edge.ItemID], edgeAmount(edge)) ||
			!exact.Equal(target.facts.ConfiguredGrossInputs[edge.ItemID], edgeAmount(edge)) {
			continue
		}
		alone := true
		for _, other := range input.graph.Edges {
			if other.ID != edge.ID && other.ItemID == edge.ItemID &&
				(other.SourceNodeID == edge.SourceNodeID || other.TargetNodeID == edge.TargetNodeID) {
				alone = false
				break
			}
		}
		if alone {
			return casimirLayout{kind, edge.ItemID, a.ProductionIndex, c.ProductionIndex, ratio}, true
		}
	}
	return casimirLayout{}, false
}

// casimirDirectRows 依实际生产行划定独供消费组。每组的所有消费子行等分，
// 保留相同的制造总数，不将同一后续行同时分给两个上游料轨。
func (b *builder) casimirDirectRows(rows []*transportRow, plan casimirLayout, regions int) ([]*transportRow, error) {
	if plan.kind != casimirDirect {
		return rows, nil
	}
	var consumer *transportRow
	var producers []*transportRow
	for _, row := range rows {
		switch row.owner {
		case plan.producer:
			producers = append(producers, row)
		case plan.consumer:
			consumer = row
		}
	}
	if consumer == nil || consumer.info.Capacity == nil || len(producers) == 0 || regions < 1 {
		return nil, refineryPairError("直供行无法按真实单件带容量配平")
	}
	limit := b.setting.productionRowLimit(consumer.info.MachineType)
	for _, side := range []map[int]materialRate{consumer.info.facts.SingleMachineGrossInputs, consumer.info.facts.SingleMachineGrossOutputs} {
		for _, item := range side {
			if !exact.IsPositive(item) {
				return nil, refineryPairError("直供需可信配置毛流")
			}
			limit = min(limit, rateFloorCount(exact.MustQuo(b.logistics.beltCapacity, item)))
		}
	}
	if limit < 1 {
		return nil, refineryPairError("单件带无法覆盖直供消费者")
	}
	var result []*transportRow
	done := false
	for _, row := range rows {
		if row.owner != plan.consumer {
			result = append(result, row)
			continue
		}
		if done {
			continue
		}
		done = true
		perRegion := row.info.MachineCount / regions
		regional, closed := 0, 0
		for _, producer := range producers {
			units := producer.count * plan.ratio
			regional += units
			if units <= 0 || regional > perRegion {
				return nil, refineryPairError("直供生产行跨过独立区域交界")
			}
			if regional == perRegion {
				regional = 0
				closed++
			}
			n := (units + limit - 1) / limit
			for i := range n {
				count := units / n
				if i < units%n {
					count++
				}
				copy := *row
				copy.count = count
				copy.inputs, copy.inputStubs = map[int]*placed{}, map[int][]*placed{}
				result = append(result, &copy)
			}
		}
		if regional != 0 || closed != regions {
			return nil, refineryPairError("区内直供应有完整生产与消费份额")
		}
	}
	return result, nil
}

// casimirAllowsDirectDock only admits a real single-producer serial track.
// The ordinary same-level and empty-end guards still validate the join.
func casimirAllowsDirectDock(layout casimirLayout, route *transportRoute, network *denseMaterialNetworkPlan) bool {
	if layout.kind != casimirDirect || route.from == nil || route.to == nil || route.edge.ItemID != layout.item ||
		route.from.owner != layout.producer || route.to.owner != layout.consumer {
		return false
	}
	originals := network.members[route]
	if len(originals) == 0 {
		return false
	}
	group := network.bindings[originals[0]].group
	return group != nil && group.coatedSerial && len(group.intake) == 0 && len(group.rows) == len(originals) &&
		group.supplyHead == route.end && group.rows[0] == route.to
}

// casimirPairedAssembler 在实际三轨中把最大配置毛流放在中轨，成品从两外侧的实际 U 带收集。
func (b *builder) casimirPairedAssembler(p productionLine, r quant.Recipe) (shortRackPlan, bool) {
	plan := shortRackPlan{outerInput: -1}
	if p.MachineType != 2 || len(r.Items) != 3 || len(r.Results) != 1 || recipeHasMachineRecycle(r) {
		return plan, false
	}
	load := shortRackPrototypes[p.MachineID]
	if load == nil {
		return plan, false
	}
	g, err := load()
	if err != nil || g == nil || g.fourRail == nil {
		return plan, false
	}
	in, out, err := machineInserterRates(p, r)
	if err != nil || exact.Cmp(out[0], inserterCapacityPerMinute(b.setting.InserterLv, 1)) > 0 {
		return plan, false
	}
	rails := []int{0, 1, 2}
	sort.SliceStable(rails, func(i, j int) bool { return exact.Cmp(in[rails[i]], in[rails[j]]) > 0 })
	rails[0], rails[1] = rails[1], rails[0]
	for rank, item := range rails {
		if exact.Cmp(in[item], inserterCapacityPerMinute(b.setting.InserterLv, max(rank+1, 3-rank))) > 0 {
			return plan, false
		}
	}
	g = g.fourRail
	plan.geometry, plan.paired, plan.outerOutput, plan.rails = g, true, true, rails
	plan.pitch = max(4, g.pitch) + b.setting.extraSpace(p.MachineType)
	return plan, true
}
