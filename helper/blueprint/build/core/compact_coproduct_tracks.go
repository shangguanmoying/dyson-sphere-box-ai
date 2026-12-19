package build

import (
	"fmt"

	"DysonSphereBox/utils/exact"
)

// compactPreferDrainOutput 让正在消耗联产品的机排先登记实际出带路径。
// 只调整同源工序、同物料和同一实际消费端口的几条路线。
func (b *builder) compactPreferDrainOutput(routes []*transportRoute) map[*placed]*transportRoute {
	drains := map[*transportRow]bool{}
	for _, input := range b.byproductInputs {
		for _, route := range input.routes {
			if coupledProductionSource(route) {
				drains[input.row] = true
				break
			}
		}
	}
	if len(drains) == 0 {
		return nil
	}
	type intake struct {
		owner, item int
		end         *placed
	}
	first := map[intake]int{}
	peers := map[intake]int{}
	for i, route := range routes {
		if route.from == nil || route.end == nil || route.to == nil || route.edge.FlowKind != "internal" ||
			route.inputRole != recipeInputRole || route.priorityInput != nil || route.placedJoin {
			continue
		}
		k := intake{route.from.owner, route.edge.ItemID, route.end}
		peers[k]++
		j, found := first[k]
		if !found {
			first[k] = i
			continue
		}
		if drains[route.from] && !drains[routes[j].from] {
			routes[i], routes[j] = routes[j], routes[i]
			b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "compact-drain-output-first", Status: "passed",
				Message: fmt.Sprintf("物品%d 工序%d共用消费口先接实际联产取用行的出货，保留其余份额", route.edge.ItemID, route.from.owner)})
		}
	}
	protected := map[*placed]*transportRoute{}
	for _, route := range routes {
		if route.from == nil || route.end == nil {
			continue
		}
		k := intake{route.from.owner, route.edge.ItemID, route.end}
		if peers[k] >= 2 && drains[routes[first[k]].from] {
			protected[k.end] = routes[first[k]]
		}
	}
	return protected
}

// compactPreferDrainAndSpillOutput 从实体余料接收轨反推其独占供者，
// 让最大的生产行占据贯通主轨，其余进料仍接到相同的端口。
func (b *builder) compactPreferDrainAndSpillOutput(routes []*transportRoute) map[*placed]*transportRoute {
	protected := b.compactPreferDrainOutput(routes)
	if len(protected) == 0 {
		return nil
	}
	entityOrder := map[*placed]int{}
	for i, p := range b.all {
		entityOrder[p] = i
	}
	for _, spill := range routes {
		if spill.edge.FlowKind != coproductOverflowKind || spill.from == nil {
			continue
		}
		row := spill.to
		var slots []int
		best := -1
		for i, r := range routes {
			if r.to != row || r.edge.ItemID != spill.edge.ItemID || r.from == nil ||
				r.end == nil || r.placedJoin || r.priorityInput != nil || r.edge.FlowKind != "internal" {
				continue
			}
			slots = append(slots, i)
			if len(r.from.outputs) != 1 || len(r.filters) != 0 || r.start == nil {
				continue
			}
			if best < 0 || exact.Cmp(r.rate, routes[best].rate) > 0 ||
				exact.Equal(r.rate, routes[best].rate) && entityOrder[r.start] < entityOrder[routes[best].start] {
				best = i
			}
		}
		if best < 0 || len(slots) < 2 {
			continue
		}
		route := routes[best]
		if protected[route.end] != nil {
			continue
		}
		protected[route.end] = route
		routes[slots[0]], routes[best] = routes[best], routes[slots[0]]
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "compact-spill-feed-main", Status: "passed",
			Message: fmt.Sprintf("物品%d 工序%d→%d 接上有余料回供的取料行，先形成 %.6f/min 实物主货路",
				route.edge.ItemID, route.from.owner, route.to.owner, exact.Float64(route.rate))})
		return protected
	}
	return nil
}

// compactDrainAnchors 只开放已接通主路上的真直线锚点。其前后方向连续，
// 原版不会把后来从侧面进入的同物料路径判成主货路。
func compactDrainAnchors(path []*placed) map[*placed]bool {
	anchors := map[*placed]bool{}
	for i := 1; i < len(path); i++ {
		p, at := path[i-1], path[i]
		next := at.output
		if p.output != at || next == nil || !surfaceIsBelt(next.record.ItemID) {
			continue
		}
		before, ok := consumptionHeading(p.a, at.a)
		after, valid := consumptionHeading(at.a, next.a)
		if ok && valid && before == after {
			anchors[at] = true
		}
	}
	return anchors
}

func compactDrainMergeCounts(path, tail []*placed, counts map[*placed]int) map[*placed]int {
	anchors := compactDrainAnchors(path)
	capacity := make(map[*placed]int, len(counts))
	for key, value := range counts {
		capacity[key] = value
	}
	for _, p := range tail {
		if !anchors[p] {
			capacity[p] = 3
		}
	}
	return capacity
}

// compactDenseSideMergeCounts 留出可从货路明确区分的一条水平直行主段及一条侧入线。
// 带有旧侧支或径向折弯的节点不用作新的合入口。
func compactDenseSideMergeCounts(tail []*placed, incoming map[*placed]int) map[*placed]int {
	counts := compactDrainMergeCounts(tail, tail, incoming)
	for _, node := range tail {
		if counts[node] >= 2 {
			counts[node] = 3
		}
	}
	return counts
}

// compactSpillPairFits 核对共享接收口的供者并集及配置需求。可选的余流允许
// 在真实带满时排队，只有超出的满载供给小于接收轨的配置余量才接受。
func (b *builder) compactSpillPairFits(a, c coproductOverflowPlan) bool {
	if a.item != c.item || a.supplier != c.supplier || a.receiver != c.receiver || a.donor == c.donor {
		return false
	}
	donor, receiver, _ := b.coproductOverflowRows(a)
	if donor == nil {
		return false
	}
	if donor, _, _ := b.coproductOverflowRows(c); donor == nil {
		return false
	}
	seen := map[*transportRow]bool{}
	var maximum materialRate
	for _, route := range b.denseMaterialNetworks.canonical {
		if route.edge.ItemID != a.item || route.from == nil || route.to == nil || seen[route.from] {
			continue
		}
		switch route.to.owner {
		case a.receiver, a.donor, c.donor:
			full := route.from.info.facts.ConfiguredGrossOutputs[a.item]
			maximum = exact.Add(maximum, exact.MustQuo(exact.Mul(full, exact.Int(int64(route.from.count))), exact.Int(int64(route.from.info.MachineCount))))
			seen[route.from] = true
		}
	}
	belt := b.logistics.beltCapacity
	if !exact.IsPositive(maximum) {
		return false
	}
	if exact.Cmp(maximum, belt) <= 0 {
		return true
	}
	demand, err := configuredRoleInputRate(receiver.info, receiver.recipe, a.item, recipeInputRole)
	if err != nil || !exact.IsPositive(demand) || exact.Cmp(exact.Sub(maximum, belt), exact.Sub(belt, demand)) >= 0 {
		return false
	}
	demand = exact.Zero()
	for _, route := range b.denseMaterialNetworks.canonical {
		if route.to == receiver && route.edge.ItemID == a.item && route.inputRole == recipeInputRole {
			demand = exact.Add(demand, route.rate)
		}
	}
	return exact.IsPositive(demand) && exact.Cmp(demand, belt) <= 0
}

// verifyCompactDrainTracks 重新检查缩带后的主带及所有实际侧接。主带保有
// 合入点前后的直行方向，其他来料各从不同的真实前驱节点汇入。
func verifyCompactDrainTracks(routes []*transportRoute, trunks map[*placed]*transportRoute) error {
	if len(trunks) == 0 {
		return nil
	}
	for end, primary := range trunks {
		anchors := compactDrainAnchors(primary.path)
		main := make(map[*placed]*placed, len(primary.path))
		for i, p := range primary.path {
			main[p] = nil
			if i > 0 {
				main[p] = primary.path[i-1]
			}
		}
		for _, route := range routes {
			if route.end != end || route == primary {
				continue
			}
			merged := false
			for i, p := range route.path {
				previous, shared := main[p]
				if !shared {
					continue
				}
				merged = i > 0 && anchors[p] && route.path[i-1] != previous && route.path[i-1].output == p
				break
			}
			if !merged {
				return transportAllocationError(route.edge, route.rate, "精简后余料或联产接带失去真实主侧关系")
			}
		}
	}
	return nil
}
