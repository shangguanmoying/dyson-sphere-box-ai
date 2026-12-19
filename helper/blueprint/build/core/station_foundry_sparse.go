package build

// 文件职责：在真实取放、分流与喷涂锚点之间，用较少同级带节点生成同一段直轨。

import (
	"context"
	"fmt"
	"math"
	"slices"
)

const foundrySparseTracks = 31

func usesFoundryPairedDose(ctx context.Context) bool {
	profile := foundryTrackProfile(ctx)
	return profile == foundryPairedDoseTracks || profile == foundrySparseTracks || profile == foundrySharedTaps
}

type foundryStraightRun struct {
	first, last *placed
	inner       []*placed
	segments    int
}

// compactFoundryStraightRuns processes physical chains once. It preserves real
// entity contacts and leaves corners, slopes and facility approaches fixed.
func (b *builder) compactFoundryStraightRuns(ctx context.Context) error {
	index, err := b.newDenseRoutePortIndex(ctx)
	if err != nil {
		return err
	}
	var refs []*[]*placed
	refs = append(refs, b.transportPathEvidence()...)
	protected := map[*placed]bool{}
	seenRows := map[*transportRow]bool{}
	for _, route := range append(slices.Clone(b.transportRoutes), b.denseStreetRoutes...) {
		protected[route.start], protected[route.end] = true, true
		protected[route.routingEntry], protected[route.priorityInput] = true, true
		refs = append(refs, &route.path, &route.sharedPath)
		for _, row := range []*transportRow{route.from, route.to} {
			if row == nil || seenRows[row] {
				continue
			}
			seenRows[row] = true
			for _, endpoint := range row.allInputEndpoints() {
				protected[endpoint] = true
			}
			for _, path := range row.inputStubs {
				for _, node := range path {
					protected[node] = true
				}
			}
		}
	}
	if plan := b.denseStationSprayNetwork; plan != nil {
		for _, group := range plan.groups {
			refs = append(refs, &group.chain)
			refs = append(refs, &group.physical.path)
			for _, member := range group.members {
				protected[member.entry], protected[member.tail], protected[member.exit] = true, true, true
			}
		}
	}
	for _, link := range b.stationLinks {
		protected[link.head], protected[link.belt] = true, true
		for _, node := range link.path {
			protected[node] = true
		}
	}
	for _, l := range b.machineLines {
		protected[l.coaterInput] = true
		for i := range l.inputs {
			refs = append(refs, &l.inputs[i])
		}
		for i := range l.outputs {
			refs = append(refs, &l.outputs[i])
		}
		refs = append(refs, &l.output)
	}
	for _, ref := range refs {
		if len(*ref) != 0 {
			protected[(*ref)[0]], protected[(*ref)[len(*ref)-1]] = true, true
		}
	}
	// The original addon runway is retained on both the product and dose
	// sides, including near another row's coater.
	protectHubCoaterBelts(b.all, protected)
	if err := preserveFlowMonitorHosts(b.all, protected); err != nil {
		return err
	}
	preserveDenseCargoNeighborhoods(b.all, protected)

	belt := func(p *placed) bool { return p != nil && surfaceIsBelt(p.record.ItemID) }
	for _, p := range b.all {
		if !belt(p) {
			protected[p.input], protected[p.output] = true, true
			continue
		}
		previous := index.previous[p]
		if p.input != nil || len(previous) != 1 || !belt(p.output) ||
			len(p.record.Parameters) > 0 || p.splitterPortLink != nil || p.productionRate != nil ||
			!sameFoundryStraight(previous[0], p, p.output) {
			protected[p] = true
		}
	}
	var runs []foundryStraightRun
	for _, first := range b.all {
		if !belt(first) || !protected[first] || !belt(first.output) || protected[first.output] {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		var middle []*placed
		last := first.output
		for belt(last) && !protected[last] {
			middle = append(middle, last)
			last = last.output
		}
		if !belt(last) || len(middle) == 0 {
			continue
		}
		a, c := transportShortcutCenter(index, first.a), transportShortcutCenter(index, last.a)
		// Leave margin for the final world-space latitude projection.
		segments := max(1, int(math.Ceil(transportShortcutLength(a, c)/2.08)))
		if segments < len(middle)+1 && segments <= len(middle) {
			runs = append(runs, foundryStraightRun{first, last, middle, segments})
		}
	}
	if len(runs) == 0 {
		return quadrantError("实体直轨无可减少的带节")
	}

	dropped := map[*placed]bool{}
	accepted := 0
	for _, run := range runs {
		if err := ctx.Err(); err != nil {
			return err
		}
		a, c := run.first.a, run.last.a
		samples := make([]vector, run.segments-1)
		for i := range samples {
			part := float64(i+1) / float64(run.segments)
			samples[i] = vector{a.x + (c.x-a.x)*part, a.y + (c.y-a.y)*part, a.z}
		}
		if !foundryStraightSamplesClear(b.all, index, run, samples, dropped) {
			continue
		}
		accepted++
		prev := run.first
		for i, belt := range run.inner[:run.segments-1] {
			belt.a, belt.b = samples[i], samples[i]
			connect(prev, belt)
			prev = belt
		}
		connect(prev, run.last)
		for _, belt := range run.inner[run.segments-1:] {
			dropped[belt] = true
		}
	}
	if accepted == 0 {
		return quadrantError("候选直轨的余弦采样均占已用实体格")
	}
	b.all = keepBranchEntities(b.all, dropped)
	for _, ref := range refs {
		*ref = keepBranchEntities(*ref, dropped)
	}
	for _, l := range b.machineLines {
		l.all = keepBranchEntities(l.all, dropped)
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{
		RuleID: "foundry-physical-straight-skeleton", Status: "passed",
		Message: fmt.Sprintf("在%d段真实取放锚点之间重采样直轨，减少%d个内部带节点", accepted, len(dropped)),
	})
	return nil
}

// Check exact new node centers against the current world positions. This
// rejects a new anchor on a legal dense crossing before it becomes a merge.
func foundryStraightSamplesClear(all []*placed, index *denseRoutePortIndex, run foundryStraightRun, samples []vector, dropped map[*placed]bool) bool {
	const epsilon = 1e-6
	interior := make(map[*placed]bool, len(run.inner))
	for _, node := range run.inner {
		interior[node] = true
	}
	a, c := run.first.a, run.last.a
	for _, node := range all {
		if !surfaceIsBelt(node.record.ItemID) || dropped[node] || interior[node] ||
			node.a.x < min(a.x, c.x)-.8 || node.a.x > max(a.x, c.x)+.8 ||
			node.a.y < min(a.y, c.y)-.8 || node.a.y > max(a.y, c.y)+.8 ||
			math.Abs(node.a.z-a.z) > .8 {
			continue
		}
		world := index.world(node.a)
		for _, point := range samples {
			delta := world.Sub(index.world(point))
			if delta.Dot(delta) < denseRouteNodeClearance*denseRouteNodeClearance-epsilon {
				return false
			}
		}
	}
	return true
}

func sameFoundryStraight(a, p, c *placed) bool {
	if a.record.ItemID != p.record.ItemID || p.record.ItemID != c.record.ItemID ||
		a.a.z != p.a.z || p.a.z != c.a.z {
		return false
	}
	dx, dy := p.a.x-a.a.x, p.a.y-a.a.y
	ex, ey := c.a.x-p.a.x, c.a.y-p.a.y
	return dx*ex+dy*ey > 1e-9 && math.Abs(dx*ey-dy*ex) < 1e-7
}
