package build

import (
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

type exactSupplyPartition struct {
	item, group int
}

// partitionForItem 保留同一物理行的上下两条独立物料边。
func (row *transportRow) partitionForItem(item int) exactSupplyPartition {
	if row.supplyPartition.item == item {
		return row.supplyPartition
	}
	if row.ribbonPartition.item == item {
		return row.ribbonPartition
	}
	return exactSupplyPartition{}
}

// partitionExactSupply 将整区满载且独供的物料按两端整数机数同比分段，
// 使每条实际供料主干的全部生产行和全部消费行等量。原配方、机数和规范流量不变。
func (b *builder) partitionExactSupply(rows []*transportRow, regions int) ([]*transportRow, bool) {
	if regions < 2 || !b.denseSpatial || !b.policy.usesGroundRows() || !b.policy.sharedSupply || b.setting.EnableIntermediateBuffer {
		return rows, false
	}
	type port struct {
		node string
		item int
	}
	nodes := map[string]quant.FlowNode{}
	for _, n := range b.flowGraph.Nodes {
		nodes[n.ID] = n
	}
	in, out := map[port]int{}, map[port]int{}
	for _, edge := range b.flowGraph.Edges {
		in[port{edge.TargetNodeID, edge.ItemID}]++
		out[port{edge.SourceNodeID, edge.ItemID}]++
	}
	byOwner := map[int][]*transportRow{}
	for _, row := range rows {
		byOwner[row.owner] = append(byOwner[row.owner], row)
	}
	replace := map[int][]*transportRow{}
	partitionID := 0
	for _, edge := range b.flowGraph.Edges {
		from, to := nodes[edge.SourceNodeID], nodes[edge.TargetNodeID]
		if edge.FlowKind != "internal" || from.Kind != "production" || to.Kind != "production" || from.ID == to.ID ||
			in[port{to.ID, edge.ItemID}] != 1 || out[port{from.ID, edge.ItemID}] != 1 {
			continue
		}
		a, c := byOwner[from.ProductionIndex], byOwner[to.ProductionIndex]
		if len(a) == 0 || len(c) == 0 || replace[from.ProductionIndex] != nil || replace[to.ProductionIndex] != nil {
			continue
		}
		s, d := a[0], c[0]
		if len(s.recipe.Results) != 1 || recipeHasMachineRecycle(s.recipe) || recipeHasMachineRecycle(d.recipe) ||
			productionSprayItem(s.info) == edge.ItemID || productionSprayItem(d.info) == edge.ItemID ||
			s.info.Capacity == nil || d.info.Capacity == nil ||
			s.info.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad || d.info.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad ||
			!exact.Equal(s.info.facts.ConfiguredGrossOutputs[edge.ItemID], edgeAmount(edge)) ||
			!exact.Equal(d.info.facts.ConfiguredGrossInputs[edge.ItemID], edgeAmount(edge)) ||
			s.info.MachineCount%regions != 0 || d.info.MachineCount%regions != 0 {
			continue
		}
		perSource, perTarget := s.info.MachineCount/regions, d.info.MachineCount/regions
		units := supplyMachineGCD(perSource, perTarget)
		if units < 2 {
			continue
		}
		unitRate := exact.MustQuo(edgeAmount(edge), exact.Int(int64(regions*units)))
		maxUnits := rateFloorCount(exact.MustQuo(b.logistics.beltCapacity, unitRate))
		if maxUnits < 1 || maxUnits >= units {
			continue
		}
		groupCount := (units + maxUnits - 1) / maxUnits
		maxSource, maxTarget := maxSupplyRowCount(a), maxSupplyRowCount(c)
		largest := (units + groupCount - 1) / groupCount
		if largest*(perTarget/units) > 4*maxTarget || units/groupCount*(perTarget/units) <= maxTarget {
			continue
		}
		for range regions {
			for index := range groupCount {
				count := units / groupCount
				if index < units%groupCount {
					count++
				}
				partitionID++
				part := exactSupplyPartition{edge.ItemID, partitionID}
				replace[s.owner] = appendExactSupplyRows(replace[s.owner], s, part, count*(perSource/units), maxSource)
				replace[d.owner] = appendExactSupplyRows(replace[d.owner], d, part, count*(perTarget/units), maxTarget)
			}
		}
	}
	if len(replace) == 0 {
		return rows, false
	}
	result := make([]*transportRow, 0, len(rows))
	for _, row := range rows {
		changed, ok := replace[row.owner]
		if !ok {
			result = append(result, row)
			continue
		}
		result = append(result, changed...)
		replace[row.owner] = nil
	}
	return result, true
}

func supplyMachineGCD(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func maxSupplyRowCount(rows []*transportRow) int {
	limit := 0
	for _, row := range rows {
		limit = max(limit, row.count)
	}
	return limit
}

func appendExactSupplyRows(rows []*transportRow, base *transportRow, part exactSupplyPartition, count, limit int) []*transportRow {
	width := (count + limit - 1) / limit
	for i := range width {
		row := *base
		row.count = count / width
		if i < count%width {
			row.count++
		}
		row.inputs, row.inputStubs = map[int]*placed{}, map[int][]*placed{}
		row.supplyPartition = part
		rows = append(rows, &row)
	}
	return rows
}

// verifyExactSupplyPartitions 核对份额与实际聚合网络，避免某一行重新拆成竞争侧取。
func verifyExactSupplyPartitions(plan *denseMaterialNetworkPlan, routes []*transportRoute) error {
	groups := map[exactSupplyPartition]*denseMaterialNetwork{}
	outputs := map[*transportRow]*transportRoute{}
	for _, route := range routes {
		if route.from == nil {
			continue
		}
		part := route.from.partitionForItem(route.edge.ItemID)
		if part.group == 0 {
			continue
		}
		fail := func() error {
			return transportAllocationError(route.edge, route.rate, "满载整数供料区未保留独立等量物理主干")
		}
		if route.to == nil || route.to.partitionForItem(route.edge.ItemID) != part || plan == nil {
			return fail()
		}
		binding := plan.bindings[route]
		if binding.group == nil || binding.source == nil || binding.group.item != part.item {
			return fail()
		}
		if previous := groups[part]; previous != nil && previous != binding.group {
			return fail()
		}
		if previous := outputs[route.from]; previous != nil && previous != binding.source {
			return fail()
		}
		groups[part], outputs[route.from] = binding.group, binding.source
	}
	return nil
}
