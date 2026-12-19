package build

// 文件职责：为同组铁钢炉布置相邻实际喷料道，并把喷点各自的供剂槽接入同一根直带。

import (
	"context"
	"fmt"
	"math"
	"slices"

	"DysonSphereBox/utils/exact"
)

const foundryPairedDoseTracks = 28

func (b *builder) pairedFoundryIronPorts(flip bool) (machineInserterPlan, bool) {
	if !usesFoundryPairedDose(b.generationCtx) {
		return machineInserterPlan{}, false
	}
	plan, _ := b.generationCtx.Value(quadrantPlanKey{}).(*quadrantPlan)
	if plan == nil || b.owner != plan.order[0] {
		return machineInserterPlan{}, false
	}
	bottom := 0
	if flip {
		bottom = 2
	}
	return machineInserterPlan{
		bottom: bottom, layers: 1,
		inputs:  []machineInserterPort{{top: !flip, reach: 2, slots: []int{2}}},
		outputs: []machineInserterPort{{top: !flip, reach: 1, slots: []int{1}}},
	}, true
}

// joinFoundryPairedDose coalesces the two overlapping endcaps of consecutive
// coater modules. Both real dose hosts and both normative shares survive.
func (b *builder) joinFoundryPairedDose(ctx context.Context, plan *quadrantPlan, rows []*transportRow, units []denseSpatialUnit) error {
	if b.denseStationSprayNetwork == nil {
		return quadrantError("紧邻喷点缺少真实塔剂轨")
	}
	cells := plan.quadrantRows(rows)
	dropped := map[*placed]bool{}
	linked := 0
	for _, group := range b.denseStationSprayNetwork.groups {
		for i := 0; i+1 < len(group.members); i++ {
			first := group.members[i]
			if err := ctx.Err(); err != nil {
				return err
			}
			second := group.members[i+1]
			left, right := first.route.to, second.route.to
			a, leftOK := cells[left]
			c, rightOK := cells[right]
			if !leftOK || !rightOK || a != c ||
				!(left.owner == plan.order[0] && right.owner == plan.order[1] ||
					left.owner == plan.order[1] && right.owner == plan.order[0]) {
				continue
			}
			direction := second.tail.a.y - first.tail.a.y
			if math.Abs(math.Abs(direction)-1) > 1e-6 ||
				math.Abs(first.tail.a.x-second.tail.a.x) > 1e-6 ||
				first.tail.a.z != 1 || second.tail.a.z != 1 ||
				first.exit == nil || len(first.aliases)+len(second.aliases) != 0 ||
				first.entry.output != first.tail || first.tail.output != first.exit ||
				second.entry.output != second.tail {
				return quadrantError(fmt.Sprintf("第%d组实际喷点宿主不相邻 %v→%v", cells[left]+1, first.tail.a, second.tail.a))
			}

			var between *transportRoute
			for _, route := range b.denseStreetRoutes {
				if route.edge.FlowKind == "station-spray-chain" && route.start == first.exit && route.end == second.entry {
					between = route
					break
				}
			}
			if between == nil || right.sprayInput != second.entry || right.line.coaterInput != second.entry ||
				right.sharedDoseInput != nil {
				return quadrantError("紧邻供剂接头缺少两个原始份额的实体端点")
			}
			orientFoundryDose(first, direction)
			orientFoundryDose(second, direction)
			if !flySamePoint(first.exit.a, second.tail.a) || !flySamePoint(second.entry.a, first.tail.a) {
				return quadrantError("紧邻剂轨重复端点不在同一实际带位")
			}
			formerOut, formerIn := first.exit, second.entry
			dropped[formerOut], dropped[formerIn] = true, true
			connect(first.tail, second.tail)
			first.exit, second.entry = first.tail, second.tail
			right.line.coaterInput, right.sprayInput = second.tail, second.tail
			// A physical host is also the route's dock after endcap fusion.
			right.sprayStub = []*placed{second.tail}
			item := second.route.edge.ItemID
			if right.inputs[item] == formerIn {
				right.inputs[item] = second.tail
			}
			right.inputStubs[item] = right.sprayStub
			for i, entry := range b.coaterLinks[item] {
				if entry == formerIn {
					b.coaterLinks[item][i] = second.tail
				}
			}
			second.route.end = second.tail
			delete(b.denseStationSprayNetwork.pending, first.tail)
			b.denseStreetRoutes = slices.DeleteFunc(b.denseStreetRoutes, func(r *transportRoute) bool { return r == between })
			for _, line := range []*line{left.line, right.line} {
				line.all = keepBranchEntities(line.all, dropped)
			}
			linked++
		}
	}
	if linked != quadrantCount {
		return quadrantError(fmt.Sprintf("仅接成%d个铁钢邻接剂轨", linked))
	}
	b.all = keepBranchEntities(b.all, dropped)
	for i := range units {
		units[i].entities = keepBranchEntities(units[i].entities, dropped)
		units[i].ports = slices.DeleteFunc(units[i].ports, func(p denseStreetPort) bool {
			return dropped[p.head] || dropped[p.inner]
		})
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{
		RuleID: "foundry-paired-dose-tracks", Status: "passed",
		Message: fmt.Sprintf("%d组相邻喷点使用连续实物供剂，共用接驳并保留两个实际供剂宿主和规范份额", linked),
	})
	return nil
}

// orientFoundryDose chooses the direction of a supply stem. It leaves each
// actual coater and its host on the original attachment point.
func orientFoundryDose(member *denseStationSprayMember, direction float64) {
	if (member.tail.a.y-member.entry.a.y)*direction > 0 {
		return
	}
	shift([]*placed{member.entry}, 0, 2*(member.tail.a.y-member.entry.a.y), 0)
	if member.exit != nil {
		shift([]*placed{member.exit}, 0, 2*(member.tail.a.y-member.exit.a.y), 0)
	}
}

// orderPairedFoundryDose keeps each connected couple as one physical stop
// when ordering the remaining coil-to-coil links.
func (b *builder) orderPairedFoundryDose(ctx context.Context) error {
	for _, group := range b.denseStationSprayNetwork.groups {
		if err := ctx.Err(); err != nil {
			return err
		}
		blocks := map[*denseStationSprayMember][]*denseStationSprayMember{}
		var stops []*denseStationSprayMember
		for i := 0; i < len(group.members); i++ {
			first := group.members[i]
			last := first
			if i+1 < len(group.members) && first.exit == first.tail && first.tail.output == group.members[i+1].entry {
				i++
				last = group.members[i]
			}
			stop := &denseStationSprayMember{entry: first.entry, exit: last.exit}
			stops = append(stops, stop)
			blocks[stop] = []*denseStationSprayMember{first}
			if last != first {
				blocks[stop] = append(blocks[stop], last)
			}
		}
		if len(stops) < 3 {
			continue
		}
		order, gain := hubSprayOrder(stops)
		if gain <= 1 {
			continue
		}
		outgoing := map[*placed]*transportRoute{}
		for _, route := range b.denseStreetRoutes {
			if route.edge.FlowKind == "station-spray-chain" {
				outgoing[route.start] = route
			}
		}
		remaining := group.maximum
		reordered := make([]*denseStationSprayMember, 0, len(group.members))
		for i, stop := range order {
			members := blocks[stop]
			reordered = append(reordered, members...)
			for _, member := range members {
				remaining = exact.Sub(remaining, member.maximum)
			}
			if i+1 == len(order) {
				continue
			}
			link := outgoing[stop.exit]
			if link == nil || link.start != stop.exit || len(link.path) != 1 || link.path[0] != stop.exit {
				return quadrantError("联合剂轨的跨组接头已被其它物料使用")
			}
			next := blocks[order[i+1]][0]
			link.to, link.end, link.rate = next.route.to, next.entry, remaining
		}
		group.members = reordered
	}
	return nil
}
