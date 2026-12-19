package build

// 文件职责：按已落位的真实带首尾接线，在公共布线前缩短连续轨的访问顺序。

import (
	"math"
	"slices"

	"DysonSphereBox/utils/exact"
)

// casimirTrackOrder 精确比较小范围的带端访问顺序，保留已分配给塔的首端及未延伸的尾端。
func casimirTrackOrder(tips [][2]vector) []int {
	n := len(tips)
	if n < 4 || n > 14 {
		return nil
	}
	stops := n - 2
	masks := 1 << stops
	type state struct {
		cost  float64
		prior int
	}
	best := make([]state, masks*stops)
	for i := range best {
		best[i].cost = math.Inf(1)
	}
	cost := func(from, to int) float64 {
		a, c := tips[from][1], tips[to][0]
		return math.Hypot(c.x-a.x, c.y-a.y) + 2*math.Abs(c.z-a.z)
	}
	original := 0.
	for i := 0; i+1 < n; i++ {
		original += cost(i, i+1)
	}
	for i := range stops {
		best[(1<<i)*stops+i] = state{cost(0, i+1), -1}
	}
	for mask := 1; mask < masks; mask++ {
		for previous := range stops {
			current := best[mask*stops+previous]
			if math.IsInf(current.cost, 1) {
				continue
			}
			for next := range stops {
				if mask&(1<<next) != 0 {
					continue
				}
				nm := mask | 1<<next
				if v := current.cost + cost(previous+1, next+1); v < best[nm*stops+next].cost-1e-6 {
					best[nm*stops+next] = state{v, previous}
				}
			}
		}
	}
	mask := masks - 1
	last := -1
	winner := original
	for i := range stops {
		if v := best[mask*stops+i].cost + cost(i+1, n-1); v < winner-1e-6 {
			winner, last = v, i
		}
	}
	if last < 0 {
		return nil
	}
	order := make([]int, n)
	order[n-1] = n - 1
	for i := n - 2; i > 0; i-- {
		order[i] = last + 1
		old := last
		last = best[mask*stops+old].prior
		mask ^= 1 << old
	}
	return order
}

func casimirReorder[T any](values []T, order []int) []T {
	reordered := make([]T, len(values))
	for i, j := range order {
		reordered[i] = values[j]
	}
	return reordered
}

func (b *builder) reorderCasimirTrackConnections() {
	if plan := b.denseMaterialNetworks; plan != nil {
		for _, group := range plan.groups {
			if !group.coatedSerial || slices.ContainsFunc(group.joins, func(route *transportRoute) bool { return route.placedJoin }) {
				continue
			}
			tips := make([][2]vector, len(group.rows))
			for i := range tips {
				tips[i] = [2]vector{group.entries[i].a, group.exits[i].a}
			}
			order := casimirTrackOrder(tips)
			if order == nil {
				continue
			}
			positions := make([]int, len(order))
			for i, j := range order {
				positions[j] = i
			}
			group.rows = casimirReorder(group.rows, order)
			group.planned = casimirReorder(group.planned, order)
			group.configured = casimirReorder(group.configured, order)
			group.entries = casimirReorder(group.entries, order)
			group.exits = casimirReorder(group.exits, order)
			group.predecessors = casimirReorder(group.predecessors, order)
			for route, binding := range plan.bindings {
				if binding.group == group {
					binding.target = positions[binding.target]
					plan.bindings[route] = binding
				}
			}
			remaining := exact.Zero()
			for _, rate := range group.planned {
				remaining = exact.Add(remaining, rate)
			}
			for i, join := range group.joins {
				remaining = exact.Sub(remaining, group.planned[i])
				join.rate, join.from, join.to = remaining, group.rows[i], group.rows[i+1]
				join.start, join.end = group.exits[i], group.entries[i+1]
				join.path = []*placed{join.start}
			}
		}
	}
	if plan := b.denseStationSprayNetwork; plan != nil {
		from := map[*placed]*transportRoute{}
		for _, route := range b.denseStreetRoutes {
			if route.edge.FlowKind == "station-spray-chain" {
				from[route.start] = route
			}
		}
		for _, group := range plan.groups {
			tips := make([][2]vector, len(group.members))
			valid := true
			for i, member := range group.members {
				tips[i][0] = member.entry.a
				if i+1 < len(tips) {
					route := from[member.exit]
					if route == nil || route.placedJoin {
						valid = false
						break
					}
					tips[i][1] = member.exit.a
				}
			}
			if !valid {
				continue
			}
			order := casimirTrackOrder(tips)
			if order == nil {
				continue
			}
			group.members = casimirReorder(group.members, order)
			remaining := group.maximum
			for i, member := range group.members[:len(group.members)-1] {
				remaining = exact.Sub(remaining, member.maximum)
				next := group.members[i+1]
				route := from[member.exit]
				route.rate, route.to, route.end = remaining, next.route.to, next.entry
			}
		}
	}
}
