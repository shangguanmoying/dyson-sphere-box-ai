package build

import (
	"context"
	"math"
)

// assignEqualStationPorts 在位置确定后重新配对同一种物料、同一方向的独立物理塔口。
// 角色、库存槽、带级和用口数均相同；只改规范份额接到哪一座已有塔及对应的真实头。
func (b *builder) assignEqualStationPorts(ctx context.Context) error {
	if b.policy == nil || !b.policy.neighborPacking || b.directBoundaryUnits == nil || b.policy.station == nil {
		return nil
	}
	refine, _ := ctx.Value(stationInputAssignmentKey{}).(bool)
	independent, _ := ctx.Value(independentStationPlacementKey{}).(bool)
	if !refine && !independent {
		return nil
	}
	type role struct {
		item   int
		output bool
	}
	byHead := map[*placed][]*transportRoute{}
	for _, r := range b.transportRoutes {
		if r.from == nil && r.to != nil {
			byHead[r.start] = append(byHead[r.start], r)
		}
		if r.to == nil && r.from != nil {
			byHead[r.end] = append(byHead[r.end], r)
		}
	}
	type entry struct {
		link        int
		route       *transportRoute
		destination vector
	}
	order := []role{}
	groups := map[role][]entry{}
	for i := range b.stationLinks {
		link := &b.stationLinks[i]
		rs := byHead[link.head]
		if len(rs) != 1 || link.sprayRecycle != nil || len(link.path) != 2 {
			continue
		}
		r := rs[0]
		if r.boundary != link.tower || r.edge.ItemID != link.item || r.routingEntry != nil || r.inputRole != recipeInputRole {
			continue
		}
		var dest *placed
		if link.output {
			if b.denseStationOutputs != nil || r.from == nil || r.to != nil {
				continue
			}
			dest = r.transportSource()
		} else {
			if r.from != nil || r.to == nil || len(r.path) != 1 || r.path[0] != link.head {
				continue
			}
			dest = r.end
		}
		if dest == nil {
			continue
		}
		k := role{link.item, link.output}
		if len(groups[k]) == 0 {
			order = append(order, k)
		}
		groups[k] = append(groups[k], entry{i, r, dest.a})
	}
	for _, k := range order {
		group := groups[k]
		if len(group) < 2 {
			continue
		}
		ids := make([]int, len(group))
		for i := range ids {
			ids[i] = i
		}
		distance := func(r, p int) float64 {
			a, c := group[r].destination, b.stationLinks[group[p].link].head.a
			return math.Abs(a.x-c.x) + math.Abs(a.y-c.y) + math.Abs(a.z-c.z)
		}
		// 大组采用有界的二交换。每次都严格缩短实际端点间的估算总路程。
		for pass := 0; pass < 4; pass++ {
			changed := false
			for i := 0; i < len(ids); i++ {
				if err := ctx.Err(); err != nil {
					return err
				}
				for j := i + 1; j < min(len(ids), i+128); j++ {
					if distance(i, ids[j])+distance(j, ids[i])+1e-8 < distance(i, ids[i])+distance(j, ids[j]) {
						ids[i], ids[j] = ids[j], ids[i]
						changed = true
					}
				}
			}
			if !changed {
				break
			}
		}
		for i, id := range ids {
			r, link := group[i].route, &b.stationLinks[group[id].link]
			r.boundary = link.tower
			link.rate = r.rate
			link.head.record.Parameters = []int32{int32(k.item), beltRateLabel(r.rate)}
			if k.output {
				r.end, link.owner = link.head, r.from.owner
			} else {
				r.start, link.owner = link.head, r.to.owner
				r.path = []*placed{link.head}
			}
		}
	}
	return nil
}
