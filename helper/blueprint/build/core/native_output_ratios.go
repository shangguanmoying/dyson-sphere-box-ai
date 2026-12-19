package build

import (
	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

type nativeOutputRatioKey struct{}

func nativeRatioEligible(req Request, graph *quant.FlowGraph) bool {
	if graph == nil || (req.Mode != 3 && req.Mode != 4) || len(req.Plan.Targets) < 2 || req.Setting.EnableIntermediateBuffer ||
		req.Setting.EnableFlowMonitor || req.Setting.UseMixed || len(req.Plan.Leftovers) != 0 {
		return false
	}
	target := map[string]map[int]bool{}
	for _, edge := range graph.Edges {
		if edge.FlowKind == "target-output" {
			if target[edge.SourceNodeID] == nil {
				target[edge.SourceNodeID] = map[int]bool{}
			}
			target[edge.SourceNodeID][edge.ItemID] = true
		}
	}
	for _, edge := range graph.Edges {
		if edge.FlowKind == "internal" && target[edge.SourceNodeID][edge.ItemID] {
			return true
		}
	}
	return false
}

// nativeRatioParts 识别由二、三等分树可表达的最小整数出货比。
func nativeRatioParts(rates []materialRate) []int {
	total := exact.Zero()
	for _, rate := range rates {
		if !exact.IsPositive(rate) {
			return nil
		}
		total = exact.Add(total, rate)
	}
	if len(rates) < 2 {
		return nil
	}
	for _, outlets := range []int{2, 3, 4, 6, 8, 9} {
		parts := make([]int, len(rates))
		sum, matched := 0, 0
		for i, rate := range rates {
			value := exact.Mul(exact.MustQuo(rate, total), exact.Int(int64(outlets)))
			if !value.IsInt() {
				break
			}
			n := rateFloorCount(value)
			if n <= 0 || !exact.Equal(value, exact.Int(int64(n))) {
				break
			}
			parts[i] = n
			sum += n
			matched++
		}
		if matched == len(rates) && sum == outlets {
			return parts
		}
	}
	return nil
}

// planNativeRatioRoutes 保留规范边身份，将一份流量拆成多个真实等分出口。
func (b *builder) planNativeRatioRoutes(rows []*transportRow) error {
	expanded := map[*transportRoute][]*transportRoute{}
	for _, row := range rows {
		target, internal := false, false
		rates := make([]materialRate, len(row.outputs))
		for i, r := range row.outputs {
			target = target || r.edge.FlowKind == "target-output"
			internal = internal || r.edge.FlowKind == "internal"
			rates[i] = r.rate
		}
		if !target || !internal {
			continue
		}
		parts := nativeRatioParts(rates)
		if len(parts) == 0 || len(row.recipe.Results) != 1 || recipeHasMachineRecycle(row.recipe) || productionSprayItem(row.info) == row.recipe.Results[0] {
			return transportAllocationError(row.outputs[0].edge, rates[0], "实体比例分流树不能表示该行的全部出货份额")
		}
		source := row.outputs
		row.outputs = nil
		row.nativeRatio = true
		for i, r := range source {
			if r.edge.ItemID != row.recipe.Results[0] || r.edge.FlowKind != "target-output" && r.edge.FlowKind != "internal" {
				return transportAllocationError(r.edge, r.rate, "比例门只接收该行同一实物产物的正常出货")
			}
			for range parts[i] {
				copy := *r
				copy.rate = exact.MustQuo(r.rate, exact.Int(int64(parts[i])))
				expanded[r] = append(expanded[r], &copy)
				row.outputs = append(row.outputs, &copy)
			}
		}
	}
	if len(expanded) == 0 {
		return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "没有需要等分门的同源出货行"}
	}
	var routes []*transportRoute
	for _, r := range b.transportRoutes {
		if split := expanded[r]; len(split) > 0 {
			routes = append(routes, split...)
		} else {
			routes = append(routes, r)
		}
	}
	b.transportRoutes = routes
	return nil
}

func nativeRatioTreeSizes(leaves int) []int {
	count := 2
	if leaves%3 == 0 {
		count = 3
	}
	sizes := make([]int, count)
	for i := range sizes {
		sizes[i] = leaves / count
	}
	return sizes
}
