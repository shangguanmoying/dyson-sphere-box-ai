package build

// 文件职责：在已落位的实体供剂端口之间缩短同种剂的串供顺序。
// 边界：源口、末端、每个喷涂机入口/出口、规范份额和整组配置毛需求原样保留。

import (
	"context"
	"fmt"
	"math"
	"slices"

	"DysonSphereBox/utils/exact"
)

type hubSprayOrderKey struct{}

// orderHubSprayLinks 只重排现有外供单品串供。提交后原有实物串供、取料窗及整组毛流终检照常执行。
func (b *builder) orderHubSprayLinks(ctx context.Context) error {
	plan := b.denseStationSprayNetwork
	if plan == nil || plan.committed {
		return nil
	}
	changed := 0
	saved := 0.
	for _, group := range plan.groups {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(group.members) < 4 {
			continue
		}
		items := group.members
		links := make(map[*placed]*transportRoute, len(items)-1)
		for i, member := range items[:len(items)-1] {
			for _, route := range b.denseStreetRoutes {
				if route.start == member.exit && route.end == items[i+1].entry && route.edge.FlowKind == "station-spray-chain" &&
					route.inputRole == sprayInputRole && route.routingEntry == nil && len(route.path) == 1 && route.path[0] == member.exit {
					if links[member.exit] != nil {
						return fmt.Errorf("供剂串供出口重复：%d", i)
					}
					links[member.exit] = route
				}
			}
		}
		if len(links) != len(items)-1 {
			continue
		}
		predecessors := b.stationSharedDosePrecedence(items)
		order, gain := hubSprayOrderWithPrecedence(items, predecessors)
		if street, _ := ctx.Value(hubStreetKey{}).(*hubStreetPlan); len(predecessors) == 0 && street != nil && street.interleave && b.policy.density == densityStandard {
			order, gain = b.hubInterleaveSprayOrder(items, order, gain)
		}
		if gain <= 1 {
			continue
		}
		// 不移动任何端点。按新下游顺序重算每一段的配置毛需求。
		remaining := group.maximum
		for i, member := range order[:len(order)-1] {
			remaining = exact.Sub(remaining, member.maximum)
			route := links[member.exit]
			route.to, route.end, route.rate = order[i+1].route.to, order[i+1].entry, remaining
		}
		group.members = order
		changed++
		saved += gain
	}
	if changed > 0 {
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "hub-spray-anchor-order", Status: "passed",
			Message: fmt.Sprintf("%d组外供剂沿保留全部原口的顺序接线，端点距离估计少%.1f工作格；仍由实际串供链重证每行与毛流", changed, saved)})
	}
	return nil
}

// hubSprayOrder 使用固定首尾的稳定邻近顺序和有限反转交换。
func hubSprayOrder(original []*denseStationSprayMember) ([]*denseStationSprayMember, float64) {
	return hubSprayOrderWithPrecedence(original, nil)
}

func hubSprayOrderWithPrecedence(original []*denseStationSprayMember, predecessors map[*denseStationSprayMember][]*denseStationSprayMember) ([]*denseStationSprayMember, float64) {
	allowed := func(order []*denseStationSprayMember) bool {
		if len(predecessors) == 0 {
			return true
		}
		visited := make(map[*denseStationSprayMember]bool, len(order))
		for _, next := range order {
			for _, prior := range predecessors[next] {
				if !visited[prior] {
					return false
				}
			}
			visited[next] = true
		}
		return true
	}
	distance := func(a, c *denseStationSprayMember) float64 {
		u, v := a.exit.a, c.entry.a
		return math.Abs(u.x-v.x) + math.Abs(u.y-v.y) + 1.5*math.Abs(u.z-v.z)
	}
	cost := func(order []*denseStationSprayMember) float64 {
		length := 0.
		for i := 1; i < len(order); i++ {
			length += distance(order[i-1], order[i])
		}
		return length
	}
	first, last := original[0], original[len(original)-1]
	remaining := slices.Clone(original[1 : len(original)-1])
	order := []*denseStationSprayMember{first}
	for len(remaining) > 0 {
		previous := order[len(order)-1]
		best, score := -1, math.Inf(1)
		for i, next := range remaining {
			if !allowed(append(order, next)) {
				continue
			}
			value := distance(previous, next)
			if value < score {
				best, score = i, value
			}
		}
		if best < 0 {
			order = slices.Clone(original[:len(original)-1])
			break
		}
		order = append(order, remaining[best])
		remaining = slices.Delete(remaining, best, best+1)
	}
	order = append(order, last)
	before := cost(original)
	if cost(order) > before || !allowed(order) {
		order = slices.Clone(original)
	}
	current := cost(order)
	for range 3 {
		changed := false
		for i := 1; i < len(order)-2; i++ {
			for j := i + 1; j < len(order)-1; j++ {
				slices.Reverse(order[i : j+1])
				next := cost(order)
				if next+1e-7 < current && allowed(order) {
					current = next
					changed = true
				} else {
					slices.Reverse(order[i : j+1])
				}
			}
		}
		if !changed {
			break
		}
	}
	return order, before - current
}
