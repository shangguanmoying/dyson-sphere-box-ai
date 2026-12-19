package build

import "sort"

type quadrantOutputPairsKey struct{}

// quadrantDeliverySlots 将两组出货映射到各自方向的塔口，由公共装配产生真实径向带。
func quadrantDeliverySlots(slots []int, routeIDs []int, routes []*transportRoute, cells map[*transportRow]int) []int {
	for index, id := range routeIDs {
		route := routes[id]
		cell, ok := cells[route.from]
		if !ok || route.to != nil {
			continue
		}
		wanted := [2]int{7, 1}[cell/2]
		for i, slot := range slots {
			if slot == wanted {
				slots[index], slots[i] = slots[i], slots[index]
				break
			}
		}
	}
	return slots
}

// quadrantRows 按实际生产行拆分顺序恢复各单元归属。
func (plan *quadrantPlan) quadrantRows(rows []*transportRow) map[*transportRow]int {
	ordinal := map[int]int{}
	result := make(map[*transportRow]int, len(rows))
	for _, row := range rows {
		index := ordinal[row.owner]
		ordinal[row.owner]++
		for cell, counts := range plan.counts[row.owner] {
			if index < len(counts) {
				result[row] = cell
				break
			}
			index -= len(counts)
		}
	}
	return result
}

// orderQuadrantSupply 保留一个供剂口并优先串接单元内部喷涂机，逐行的真实供剂证明仍走公共规则。
func (b *builder) orderQuadrantSupply(plan *quadrantPlan, rows []*transportRow) {
	cell := plan.quadrantRows(rows)
	stage := map[int]int{}
	for i, owner := range plan.order {
		stage[owner] = i
	}
	sort.SliceStable(b.transportRoutes, func(i, j int) bool {
		a, c := b.transportRoutes[i], b.transportRoutes[j]
		as, cs := a.inputRole == sprayInputRole, c.inputRole == sprayInputRole
		if as != cs {
			return !as
		}
		if !as {
			return false
		}
		// 供剂按南西、北西、北东、南东顺序绕塔。
		walk := [quadrantCount]int{0, 3, 1, 2}
		ac, cc := walk[cell[a.to]], walk[cell[c.to]]
		if ac != cc {
			return ac < cc
		}
		return stage[a.to.owner] < stage[c.to.owner]
	})
}
