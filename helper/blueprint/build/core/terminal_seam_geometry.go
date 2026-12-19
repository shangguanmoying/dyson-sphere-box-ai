package build

// 文件职责：移除独占机轨后搜索真实机槽和紧凑刚体位置。
// 使用：末端直递试装；边界：只在局部物理规则通过后更新实物与规范路线。

import (
	"context"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/utils/exact"
)

// terminalSeamPose 职责：定位平面搜索的实际机器；使用：原型槽匹配；边界：保持整数相位。
func terminalSeamPose(machine *placed) (machineDirectPose, bool) {
	a := machine.a
	x, y := math.Round(a.x), math.Round(a.y)
	return machineDirectPose{x: int(x), y: int(y), yaw: (int(math.Round(float64(machine.record.Yaw)/90)) + 4) % 4, placed: true},
		math.Abs(a.x-x)+math.Abs(a.y-y)+math.Abs(a.z) < 1e-6
}

// terminalSeamSlots 职责：复查仍被其它物料臂使用的槽位；使用：直递槽匹配；边界：现存插臂优先保留。
func terminalSeamSlots(entities []*placed, machine *placed) uint16 {
	var mask uint16
	for _, arm := range entities {
		if arm.record.ItemID < 2011 || arm.record.ItemID > 2014 {
			continue
		}
		if arm.input == machine && arm.record.InputFromSlot >= 0 {
			mask |= 1 << arm.record.InputFromSlot
		}
		if arm.output == machine && arm.record.OutputToSlot >= 0 {
			mask |= 1 << arm.record.OutputToSlot
		}
	}
	return mask
}

// tryTerminalSeam 职责：以终端为锚搜索剩余两个真实槽及净空；
// 使用：上游逐块接入已有下游刚体；边界：所有未成功试探恢复原轨和原姿态。
func (b *builder) tryTerminalSeam(ctx context.Context, a, c denseSpatialUnit, route *transportRoute) (denseSpatialUnit, map[*placed]bool, error) {
	from, to, item := route.from, route.to, route.edge.ItemID
	offer, need, valid := terminalSeamFull(route)
	if !valid || from.line == nil || to.line == nil || len(from.line.machines) != 1 || len(to.line.machines) != 1 ||
		route.localCofeed || route.priorityInput != nil || route.routingEntry != nil || len(route.filters) != 0 ||
		b.denseMaterialNetworks != nil && (len(b.denseMaterialNetworks.members[route]) != 0 || b.denseMaterialNetworks.bindings[route].group != nil) {
		return c, nil, nil
	}
	out := from.line.outputForItem(item)
	in := slices.Index(to.recipe.Items, item)
	if in < 0 || len(out) == 0 || route.start != out[0] || len(to.line.inputs[in]) == 0 {
		return c, nil, nil
	}
	drop, output, input := map[*placed]bool{}, map[*placed]bool{}, map[*placed]bool{}
	for _, p := range out {
		output[p], drop[p] = true, true
	}
	for _, p := range to.line.inputs[in] {
		input[p], drop[p] = true, true
	}
	for _, p := range to.inputStubs[item] {
		drop[p] = true
	}
	for _, p := range route.path {
		if p == nil || !surfaceIsBelt(p.record.ItemID) {
			return c, nil, nil
		}
		drop[p] = true
	}
	source, sink := from.line.machines[0], to.line.machines[0]
	for _, p := range a.entities {
		if p.record.ItemID >= 2011 && p.record.ItemID <= 2014 && p.input == source && output[p.output] {
			drop[p] = true
		}
	}
	for _, p := range c.entities {
		if p.record.ItemID >= 2011 && p.record.ItemID <= 2014 && p.output == sink && input[p.input] {
			drop[p] = true
		}
	}
	for _, other := range b.transportRoutes {
		if other == route {
			continue
		}
		if drop[other.start] || drop[other.end] || drop[other.routingEntry] || drop[other.boundary] ||
			other.to == to && other.edge.ItemID == item {
			return c, nil, nil
		}
		for _, list := range [][]*placed{other.path, other.sharedPath, other.filters} {
			for _, p := range list {
				if drop[p] {
					return c, nil, nil
				}
			}
		}
	}
	keptA, keptC := keepBranchEntities(a.entities, drop), keepBranchEntities(c.entities, drop)

	moves := map[*placed]bool{}
	for _, p := range keptA {
		moves[p] = true
	}
	var fixed []*placed
	var pack *packingIndex
	var limitLow, limitHigh vector
	{
		limitLow, limitHigh = bounds(b.all)
		for _, p := range b.all {
			if !moves[p] && !drop[p] {
				if moves[p.input] || moves[p.output] || drop[p.input] || drop[p.output] {
					return c, nil, nil
				}
				fixed = append(fixed, p)
			}
		}
		shape, err := b.denseSpatialContour(ctx, denseSpatialUnit{entities: fixed}, 0)
		if err != nil {
			return c, nil, err
		}
		pack = &packingIndex{dense: b.policy.density == densityDense || b.policy.nodePacking}
		pack.register(shape, 0, 0)
		for _, p := range keptA {
			if p.input != nil && !moves[p.input] || p.output != nil && !moves[p.output] {
				return c, nil, nil
			}
		}
	}
	for _, set := range [][]*placed{keptA, keptC} {
		for _, node := range set {
			if drop[node.input] || drop[node.output] {
				return c, nil, nil
			}
		}
	}
	prototypes, err := b.machineDirectPrototypes([]int{from.info.MachineID, to.info.MachineID})
	if err != nil {
		return c, nil, err
	}
	target, targetOK := terminalSeamPose(sink)
	if !targetOK {
		return c, nil, nil
	}
	usedA, usedC := terminalSeamSlots(keptA, source), terminalSeamSlots(keptC, sink)
	probe := &builder{all: keptA}
	initial := probe.rememberNeighborPlacement([]denseSpatialUnit{a})
	defer func() {
		if len(route.directArms) == 0 {
			initial.restore(probe)
		}
	}()
	type proposal struct {
		dx, dy   float64
		from, to vector
		facing   [2]float32
		link     machineDirectLink
		cost     float64
		turn     int
	}
	var proposals []proposal
	cl, ch := bounds(keptC)
	for turn := range 4 {
		initial.restore(probe)
		rotatePlacedQuarter(keptA, turn)
		start, ok := terminalSeamPose(source)
		if !ok {
			continue
		}
		lo, hi := bounds(keptA)
		for y := target.y - 7; y <= target.y+7; y++ {
			for x := target.x - 7; x <= target.x+7; x++ {
				if absInt(x-target.x)+absInt(y-target.y) > 10 {
					continue
				}
				p := machineDirectPose{x: x, y: y, yaw: start.yaw, placed: true}
				pA, pC := p, target
				poses := [machineDirectMaxRows]machineDirectPose{pA, pC}
				if machineDirectClash(prototypes, poses, 0, pA) {
					continue
				}
				links := machineDirectSlotsForPair(pA, pC, prototypes[0].slots[pA.yaw], prototypes[1].slots[pC.yaw], b.setting.InserterLv, exact.Max(offer, need), machineDirectMinSlotGap)
				dx, dy := float64(x-start.x), float64(y-start.y)
				if lo.x+dx < limitLow.x || lo.y+dy < limitLow.y || hi.x+dx > limitHigh.x || hi.y+dy > limitHigh.y {
					continue
				}
				w := max(ch.x, hi.x+dx) - min(cl.x, lo.x+dx) + 1
				h := max(ch.y, hi.y+dy) - min(cl.y, lo.y+dy) + 1
				for _, choice := range links {
					l := choice.link
					if usedA&(1<<l.fromSlot) != 0 || usedC&(1<<l.toSlot) != 0 {
						continue
					}
					f, t := prototypes[0].slots[pA.yaw][l.fromSlot], prototypes[1].slots[pC.yaw][l.toSlot]
					proposals = append(proposals, proposal{dx, dy, pA.port(f), pC.port(t), [2]float32{machineDirectYaw(f.dx, f.dy), machineDirectYaw(-t.dx, -t.dy)}, l, w*h + 3*choice.cost, turn})
				}
			}
		}
	}
	sort.SliceStable(proposals, func(i, j int) bool { return proposals[i].cost < proposals[j].cost })
	keep := append(append([]*placed(nil), keptC...), keptA...)
	for _, p := range proposals[:min(len(proposals), 140)] {
		if err := ctx.Err(); err != nil {
			return c, nil, err
		}
		initial.restore(probe)
		rotatePlacedQuarter(keptA, p.turn)
		shift(keptA, p.dx, p.dy, 0)
		work := &builder{all: keep[:len(keep):len(keep)], setting: b.setting, models: b.models, owner: -1}
		arm := work.makeMachineDirectArm(source, sink, p.from, p.to, p.facing[0], p.facing[1], p.link.fromSlot, p.link.toSlot, p.link.reach, item)
		if !validateBranchPairGeometry(ctx, work) {
			continue
		}
		{
			shape, err := b.denseSpatialContour(ctx, denseSpatialUnit{entities: keptA}, 0)
			if err != nil {
				return c, nil, err
			}
			if !pack.fits(ctx, paddedHubContour(shape), 0, 0) {
				continue
			}
			probe := *b
			probe.all = append(append([]*placed(nil), fixed...), keptA...)
			probe.all = append(probe.all, arm)
			if records, _, _, err := probe.records(); err != nil || newPlanarRuleEncoding().validateInserterGeometry(ctx, records) != nil {
				continue
			}
		}
		b.all = append(b.all, arm)
		from.line.outputs[0], from.line.output, to.line.inputs[in] = nil, nil, nil
		from.line.all = append(keepBranchEntities(from.line.all, drop), arm)
		to.line.all = append(keepBranchEntities(to.line.all, drop), arm)
		delete(to.inputs, item)
		delete(to.inputStubs, item)
		route.start, route.end, route.path, route.sharedPath = nil, nil, nil, nil
		route.directArms = []*placed{arm}
		route.terminalSeam = true
		route.placedJoin = false
		for _, row := range a.transportRows() {
			row.quarterTurns = (row.quarterTurns + p.turn) % 4
		}
		var ports []denseStreetPort
		for _, port := range append(slices.Clone(c.ports), a.ports...) {
			if !drop[port.head] && !drop[port.inner] {
				ports = append(ports, port)
			}
		}
		rows := append(slices.Clone(c.transportRows()), a.transportRows()...)
		return denseSpatialUnit{entities: work.all, rows: rows, ports: ports, bent: true}, drop, nil
	}
	return c, nil, nil
}
