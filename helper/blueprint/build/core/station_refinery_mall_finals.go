package build

import (
	"context"
	"slices"

	"DysonSphereBox/utils/exact"
)

// buildRefineryMallFinalPair 保留独立成品臂，两个目标的同料输入各绑定一根真实共轨。
func (b *builder) buildRefineryMallFinalPair(ctx context.Context, plan periodicPlan, ids []int) (mallTile, error) {
	local, originals := mallLocalPlan(plan, ids)
	if len(local.wires) != 0 {
		return mallTile{}, mallUnsupported("目标同料组含有工序间生产")
	}
	ends := make([][2]int, len(local.routes))
	var shared []machineDirectRailGroup
	groupByItem := map[int]int{}
	var individual []machineDirectTerminal
	for _, r := range local.routes {
		if r.from == nil && r.to != nil {
			index, found := groupByItem[r.edge.ItemID]
			if !found {
				index = len(shared)
				groupByItem[r.edge.ItemID] = index
				shared = append(shared, machineDirectRailGroup{})
			}
			row := local.facts.names[r.to]
			gross := r.to.info.facts.ConfiguredGrossInputs[r.edge.ItemID]
			members := shared[index].terminals
			if i := slices.IndexFunc(members, func(t machineDirectTerminal) bool { return t.row == row }); i < 0 {
				shared[index].terminals = append(members, machineDirectTerminal{route: r, row: row, rate: gross})
			}
		} else if r.from != nil && r.to == nil && r.edge.FlowKind == "target-output" {
			individual = append(individual, machineDirectTerminal{route: r, row: local.facts.names[r.from], out: true, rate: r.rate})
		} else {
			return mallTile{}, mallUnsupported("双目标实体口未匹配输入或交付")
		}
	}
	if len(shared) < 2 || len(shared) > 5 || len(individual) != 2 {
		return mallTile{}, mallUnsupported("超出两目标共轨几何范围")
	}
	slices.SortStableFunc(shared, func(a, c machineDirectRailGroup) int {
		largest := func(g machineDirectRailGroup) materialRate {
			maximum := exact.Zero()
			for _, t := range g.terminals {
				maximum = exact.Max(maximum, t.rate)
			}
			return maximum
		}
		return exact.Cmp(largest(c), largest(a))
	})
	for pitch := 3; pitch <= 5; pitch++ {
		work := *b
		work.all, work.machineLines = nil, nil
		facts := local.facts
		facts.rows = make([]*transportRow, len(local.facts.rows))
		for i, row := range local.facts.rows {
			v := *row
			v.outputs = nil
			facts.rows[i] = &v
		}
		layout := machineDirectLayout{}
		layout.poses[0].placed = true
		layout.poses[1] = machineDirectPose{x: pitch, placed: true}
		if machineDirectClash(facts.prototypes, layout.poses, 1, layout.poses[1]) {
			continue
		}
		work.installMachineDirectCore(facts, nil, layout, true)
		ports := []machineDirectPort{}
		bindings := map[periodicTapKey]int{}
		fit := machineDirectPacking{envelope: [4]int{-4, -5, pitch + 4, 5}}
		budget := 1000
		var visit func(int) bool
		visit = func(index int) bool {
			if budget <= 0 || ctx.Err() != nil {
				return false
			}
			if index == len(shared) {
				out := make([]machineDirectPort, len(individual))
				probes := 150
				if !work.machineDirectBeltPorts(ctx, facts.rows, facts.prototypes, machineDirectPrototype{}, &layout, individual, out, 0, &probes, true) {
					return false
				}
				for i, t := range individual {
					ports = append(ports, out[i])
					bindings[periodicTapKey{row: t.row, item: t.route.edge.ItemID, output: true}] = len(ports)
				}
				return true
			}
			group := shared[index]
			choices := work.machineDirectRailChoices(ctx, facts, layout, group, fit)
			for _, choice := range choices[:min(18, len(choices))] {
				budget--
				if budget <= 0 {
					return false
				}
				begin, previous := len(work.all), len(ports)
				rail, ok := work.buildMachineDirectRail(ctx, facts, layout, group, choice)
				if !ok {
					work.all = work.all[:begin]
					continue
				}
				for i, t := range group.terminals {
					layout.used[t.row] |= 1 << choice.taps[i].slot
					ports = append(ports, machineDirectPort{arm: rail.arms[i], sample: rail.belts[len(rail.belts)-1], tip: rail.belts[0]})
					bindings[periodicTapKey{row: t.row, item: t.route.edge.ItemID}] = len(ports)
				}
				if visit(index + 1) {
					return true
				}
				for i, t := range group.terminals {
					layout.used[t.row] &^= 1 << choice.taps[i].slot
				}
				work.all, ports = work.all[:begin], ports[:previous]
			}
			return false
		}
		if !visit(0) {
			continue
		}
		for i, r := range local.routes {
			if r.from != nil {
				index := local.facts.names[r.from]
				r.from, ends[i][0] = facts.rows[index], bindings[periodicTapKey{row: index, item: r.edge.ItemID, output: true}]
				r.from.outputs = append(r.from.outputs, r)
			}
			if r.to != nil {
				index := local.facts.names[r.to]
				r.to, ends[i][1] = facts.rows[index], bindings[periodicTapKey{row: index, item: r.edge.ItemID}]
			}
		}
		return mallTile{periodicTile{work.all, work.machineLines, local.routes, ports, ends}, originals}, nil
	}
	return mallTile{}, mallUnsupported("双目标无法使用实际同料共轨")
}
