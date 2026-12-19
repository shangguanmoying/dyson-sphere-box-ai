package build

import (
	"slices"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// needsWholeRowSupply 识别有持续余产、且整条满载中间料边通往多排机器的工厂。
// 这类输入先用物料就近塔口和整机分段实际装配，失败后仍可尝试其余塔场。
func needsWholeRowSupply(req Request, graph *quant.FlowGraph) bool {
	if graph == nil || len(req.Plan.Leftovers) == 0 || req.Setting.UseMixed || req.Setting.EnableIntermediateBuffer || req.Setting.EnableFlowMonitor {
		return false
	}
	owners := make(map[string]int, len(graph.Nodes))
	for _, n := range graph.Nodes {
		if n.Kind == "production" {
			owners[n.ID] = n.ProductionIndex
		}
	}
	for _, edge := range graph.Edges {
		a, from := owners[edge.SourceNodeID]
		c, to := owners[edge.TargetNodeID]
		if edge.FlowKind != "internal" || !from || !to || a == c {
			continue
		}
		src, dst := req.productions[a], req.productions[c]
		if dst.MachineCount <= req.Setting.productionRowLimit(dst.MachineType) || src.MachineCount < 3 || src.Capacity == nil || src.IncreasePoints != 0 || len(src.Outputs) != 1 {
			continue
		}
		if exact.Equal(edgeAmount(edge), src.facts.ConfiguredGrossOutputs[edge.ItemID]) {
			return true
		}
	}
	return false
}

// splitSharedOutputRows 让可整机供给同一消费行的高流量份额直接出带，仅将跨行尾数留到独立小组。
func splitSharedOutputRows(rows []*transportRow, allocations []transportRowAllocation, req Request, graph *quant.FlowGraph) []*transportRow {
	grouped := make([][]transportRowAllocation, len(rows))
	for _, a := range allocations {
		if a.from >= 0 {
			grouped[a.from] = append(grouped[a.from], a)
		}
	}
	var result []*transportRow
	for i, row := range rows {
		parts := grouped[i]
		if len(parts) < 2 || row.count < 3 || len(row.recipe.Results) != 1 || recipeHasMachineRecycle(row.recipe) || row.info.IncreasePoints != 0 {
			result = append(result, row)
			continue
		}
		item := row.recipe.Results[0]
		p := req.productions[row.owner]
		if p.Capacity == nil || p.MachineCount < 1 {
			result = append(result, row)
			continue
		}
		full := p.facts.ConfiguredGrossOutputs[item]
		if !exact.Equal(full, p.netOutputs[item]) || exact.Sign(full) <= 0 {
			result = append(result, row)
			continue
		}
		load := exact.MustQuo(full, exact.Int(int64(p.MachineCount)))
		positions := []int{0, row.count}
		ok := true
		var cumulative, largest materialRate
		for _, part := range parts {
			if part.to < 0 || part.edge != parts[0].edge || graph.Edges[part.edge].FlowKind != "internal" || part.role != recipeInputRole {
				ok = false
				break
			}
			largest = exact.Max(largest, part.rate)
			cumulative = exact.Add(cumulative, exact.MustQuo(part.rate, load))
			lower, upper := rateFloorCount(cumulative), rateCeilCount(cumulative)
			if lower > 0 && lower < row.count {
				positions = append(positions, lower)
			}
			if upper > 0 && upper < row.count {
				positions = append(positions, upper)
			}
		}
		if !ok || exact.Cmp(largest, exact.Mul(exact.Int(3), load)) < 0 || !exact.Equal(cumulative, exact.Int(int64(row.count))) {
			result = append(result, row)
			continue
		}
		slices.Sort(positions)
		positions = slices.Compact(positions)
		if len(positions) < 3 {
			result = append(result, row)
			continue
		}
		for j := 1; j < len(positions); j++ {
			piece := *row
			piece.count = positions[j] - positions[j-1]
			piece.inputs, piece.inputStubs = map[int]*placed{}, map[int][]*placed{}
			result = append(result, &piece)
		}
	}
	if len(result) == len(rows) {
		return nil
	}
	return result
}
