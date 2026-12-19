package build

// 文件职责：对已经接通的带图重采样直段，保留每一个真实塔口和分拣器采样节点。

import (
	"context"
	"math"
	"slices"
)

// compactPeriodicTracks 沿用原直线的几何，逐段试算可用带距和碰撞后才提交删除。
func (b *builder) compactPeriodicTracks(ctx context.Context) {
	protected := map[*placed]bool{}
	incoming := map[*placed]int{}
	isBelt := func(p *placed) bool { return p != nil && surfaceIsBelt(p.record.ItemID) }
	for _, p := range b.all {
		if !isBelt(p) {
			protected[p.input], protected[p.output] = true, true
			continue
		}
		incoming[p.output]++
		if p.input != nil || len(p.record.Parameters) > 0 || !isBelt(p.output) {
			protected[p] = true
		}
	}
	for _, link := range b.stationLinks {
		protected[link.head] = true
		for _, p := range link.path {
			protected[p] = true
		}
	}
	for _, route := range b.transportRoutes {
		protected[route.start], protected[route.end] = true, true
	}
	for _, p := range b.all {
		if isBelt(p) && incoming[p] != 1 {
			protected[p] = true
		}
	}
	var runs [][]*placed
	for _, head := range b.all {
		if !isBelt(head) || incoming[head] != 0 {
			continue
		}
		for first := head; isBelt(first.output); {
			run := []*placed{first, first.output}
			direction := periodicBeltUnit(first.a, first.output.a)
			last := first.output
			for !protected[last] && isBelt(last.output) && periodicSameDirection(direction, periodicBeltUnit(last.a, last.output.a)) {
				last = last.output
				run = append(run, last)
			}
			if len(run) >= 4 {
				runs = append(runs, run)
			}
			first = last
		}
	}
	longitude := max(1, denseLongBeltLongitudeFactor(b.generationCtx))
	if !finitePositive(longitude) {
		return
	}
	for _, run := range runs {
		if ctx.Err() != nil {
			return
		}
		first, last := run[0].a, run[len(run)-1].a
		dx, dy, dz := last.x-first.x, last.y-first.y, last.z-first.z
		radiusFactor := 1 + (max(first.z, last.z)+1)*1.3333333/200
		length := math.Hypot(math.Hypot(dx*longitude, dy)*planarGridLength*radiusFactor, dz*1.3333333)
		count := max(1, int(math.Ceil(length/(denseRouteMaximumSpan-.02))))
		if count >= len(run)-1 {
			continue
		}
		b.commitPeriodicTrackSamples(ctx, run, count)
	}
}

func periodicBeltUnit(a, c vector) vector {
	length := math.Hypot(math.Hypot(c.x-a.x, c.y-a.y), c.z-a.z)
	return vector{(c.x - a.x) / length, (c.y - a.y) / length, (c.z - a.z) / length}
}

func periodicSameDirection(a, c vector) bool {
	return math.Abs(a.x-c.x)+math.Abs(a.y-c.y)+math.Abs(a.z-c.z) < 1e-5
}

func (b *builder) commitPeriodicTrackSamples(ctx context.Context, run []*placed, count int) {
	first, last := run[0], run[len(run)-1]
	type state struct {
		a, b vector
		next *placed
	}
	old := make([]state, count)
	removed := make(map[*placed]bool, len(run)-1-count)
	for _, p := range run[count : len(run)-1] {
		removed[p] = true
	}
	for i, p := range run[:count] {
		old[i] = state{p.a, p.b, p.output}
		if i > 0 {
			f := float64(i) / float64(count)
			p.a = vector{first.a.x + (last.a.x-first.a.x)*f, first.a.y + (last.a.y-first.a.y)*f, first.a.z + (last.a.z-first.a.z)*f}
			p.b = p.a
		}
	}
	connect(run[count-1], last)
	all := b.all
	b.all = withoutDenseRouteCorners(b.all, removed)
	records, _, _, err := b.records()
	if err == nil {
		err = checkPeriodicPlanar(ctx, records)
	}
	if err != nil {
		b.all = all
		for i, p := range run[:count] {
			p.a, p.b, p.output = old[i].a, old[i].b, old[i].next
		}
		return
	}
	for _, route := range b.transportRoutes {
		if slices.ContainsFunc(route.path, func(p *placed) bool { return removed[p] }) {
			route.path = withoutDenseRouteCorners(route.path, removed)
		}
	}
	for _, line := range b.machineLines {
		for i, row := range line.inputs {
			line.inputs[i] = withoutDenseRouteCorners(row, removed)
		}
		for i, row := range line.outputs {
			line.outputs[i] = withoutDenseRouteCorners(row, removed)
		}
		line.output = withoutDenseRouteCorners(line.output, removed)
		line.all = withoutDenseRouteCorners(line.all, removed)
	}
}
