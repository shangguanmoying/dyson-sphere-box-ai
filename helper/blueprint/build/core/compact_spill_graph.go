package build

import (
	"slices"

	"DysonSphereBox/helper/quant"
)

// compactProcessSpillPair 延伸原联产余料方案。第二个末端必须由同一生产者
// 供给相同物料，且和联产取用工序供给同一后续工序。
func compactProcessSpillPair(graph *quant.FlowGraph, supply *coproductSupply, spills []coproductOverflowPlan) ([2]coproductOverflowPlan, bool) {
	if graph == nil || supply == nil || len(spills) == 0 {
		return [2]coproductOverflowPlan{}, false
	}
	owners := make(map[string]int, len(graph.Nodes))
	for _, node := range graph.Nodes {
		if node.Kind == "production" {
			owners[node.ID] = node.ProductionIndex
		}
	}
	next := map[int]map[int]bool{}
	consumers := map[coproductPort][]int{}
	for _, edge := range graph.Edges {
		from, source := owners[edge.SourceNodeID]
		to, sink := owners[edge.TargetNodeID]
		if edge.FlowKind != "internal" || !source || !sink {
			continue
		}
		if next[from] == nil {
			next[from] = map[int]bool{}
		}
		next[from][to] = true
		port := coproductPort{from, edge.ItemID}
		consumers[port] = append(consumers[port], to)
	}
	for _, plan := range spills {
		peers := consumers[coproductPort{plan.supplier, plan.item}]
		slices.Sort(peers)
		for _, peer := range peers {
			if peer == plan.donor || peer == plan.receiver {
				continue
			}
			for drain := range supply.intakes {
				if !next[plan.receiver][drain.owner] {
					continue
				}
				for receiver := range next[drain.owner] {
					if next[peer][receiver] {
						sibling := coproductOverflowPlan{item: plan.item, supplier: plan.supplier, donor: peer, receiver: plan.receiver}
						return [2]coproductOverflowPlan{sibling, plan}, true
					}
				}
			}
		}
	}
	return [2]coproductOverflowPlan{}, false
}
