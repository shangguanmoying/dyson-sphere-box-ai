package build

import (
	"slices"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// prioritizeIntakes 把需要同时消化两种联产品的取料口排在共用料轨前端。
// 例如机器同时需要氢和石墨烯时，先拿到石墨烯的机排优先接自产氢，可以解除上游满氢停机。
// 只交换同一工序、同机数、同需求的整组来料，保留每条规范边及实际物流塔补料量。
func (supply *coproductSupply) prioritizeIntakes(rows []*transportRow, parts []transportRowAllocation, graph *quant.FlowGraph) []transportRowAllocation {
	if supply == nil {
		return parts
	}
	type intake struct {
		demand, local materialRate
	}
	type group struct {
		routes []int
		rows   map[int]*intake
	}
	groups := make(map[coproductPort]*group)
	for i, p := range parts {
		if p.to < 0 || p.role != recipeInputRole {
			continue
		}
		e := graph.Edges[p.edge]
		key := coproductPort{rows[p.to].owner, e.ItemID}
		if !supply.intakes[key] {
			continue
		}
		g := groups[key]
		if g == nil {
			g = &group{rows: make(map[int]*intake)}
			groups[key] = g
		}
		g.routes = append(g.routes, i)
		entry := g.rows[p.to]
		if entry == nil {
			entry = &intake{}
			g.rows[p.to] = entry
		}
		entry.demand = exact.Add(entry.demand, p.rate)
		if p.from >= 0 && len(rows[p.from].recipe.Results) > 1 {
			entry.local = exact.Add(entry.local, p.rate)
		}
	}
	var updated []transportRowAllocation
	for _, g := range groups {
		if len(g.rows) < 2 {
			continue
		}
		order := make([]int, 0, len(g.rows))
		for row := range g.rows {
			order = append(order, row)
		}
		slices.Sort(order)
		sources := slices.Clone(order)
		moves := make(map[int]int)
		for i, target := range order {
			best := i
			for j := i + 1; j < len(sources); j++ {
				r := sources[j]
				if rows[r].count == rows[target].count && exact.Equal(g.rows[r].demand, g.rows[target].demand) && exact.Cmp(g.rows[r].local, g.rows[sources[best]].local) > 0 {
					best = j
				}
			}
			sources[i], sources[best] = sources[best], sources[i]
			if sources[i] != target {
				moves[sources[i]] = target
			}
		}
		if len(moves) == 0 {
			continue
		}
		// 分行分配可来自同一任务的共享缓存。只在确有交换时复制，避免污染其它候选。
		if updated == nil {
			updated = slices.Clone(parts)
		}
		for _, i := range g.routes {
			if target, ok := moves[parts[i].to]; ok {
				updated[i].to = target
			}
		}
	}
	if updated == nil {
		return parts
	}
	return updated
}
