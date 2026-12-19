package build

// 文件职责：构造原版两级自动集装头和可重放的真实塔口接驳。

import (
	"context"
	"math"
)

func (b *builder) buildSharedColliderHeader(y float64, tight, beltMerges bool) ([4]*placed, *placed, error) {
	var inputs [4]*placed
	profile, err := loadSplitterPortProfile(38)
	if err != nil {
		return inputs, nil, err
	}
	advance, spacing := (&builder{policy: &assemblyPolicy{density: densityStandard}}).splitterGateSpacing()
	last := func(path []*placed) *placed { return path[len(path)-1] }
	piler := func(x, y float64, in *placed) *placed {
		p := b.make(packedPiler, x, y, 0)
		p.record.ModelIndex, p.record.Yaw, p.record.Yaw2 = 257, 90, 90
		p.record.InputToSlot = 1
		in.output, in.record.OutputToSlot = p, 1
		return p
	}
	gate := func(center vector, sources [2]*placed) *placed {
		if beltMerges {
			return b.lowerColliderBeltMerge(center, sources)
		}
		g := b.make(2020, center.x, center.y, 0)
		g.record.ModelIndex, g.record.Yaw, g.record.Yaw2 = 38, 0, 0
		g.record.Parameters = make([]int32, 6)
		lead := func(slot int8, inp bool) []*placed {
			pts := splitterGatePortOffsets(profile, slot, 0, inp, advance, spacing+.12)
			for i := range pts {
				pts[i].x += center.x
				pts[i].y += center.y
			}
			return b.byPath(pts)
		}
		for i, p := range sources {
			slot := int8(2 - 2*i)
			in := lead(slot, true)
			last(in).output, last(in).record.OutputToSlot = g, slot
			out := b.make(2003, p.a.x+1.5, p.a.y, 0)
			out.input, out.record.InputFromSlot = p, 0
			b.joinCompactColliderBelts(out, in[0], vector{center.x, p.a.y, 0})
		}
		out := lead(1, false)
		out[0].input, out[0].record.InputFromSlot = g, 1
		return last(out)
	}
	firstX, gateX, secondX := -18., -13., -9.
	if tight {
		firstX, gateX, secondX = -17.1, -12.1, -8.3
	}
	rowSpacing, secondHalfGap, finalX := 4., 4., -4.
	if beltMerges {
		gateX, rowSpacing, secondHalfGap, finalX = -13.15, 3.3, 3., -5.
	}
	var first [4]*placed
	for i := range first {
		rowY := y + (float64(i)-1.5)*rowSpacing
		entry := b.make(2003, firstX-1.5, rowY, 0)
		start := entry
		if !tight {
			start = b.make(2003, -22, rowY, 0)
			b.joinCompactColliderBelts(start, entry)
		}
		inputs[i], first[i] = start, piler(firstX, rowY, entry)
	}
	var second [2]*placed
	for i := range second {
		rowY := y + float64(2*i-1)*secondHalfGap
		mid := gate(vector{gateX, rowY, 0}, [2]*placed{first[2*i], first[2*i+1]})
		in := b.make(2003, secondX-1.5, rowY, 0)
		b.joinCompactColliderBelts(mid, in)
		second[i] = piler(secondX, rowY, in)
	}
	return inputs, gate(vector{finalX, y, 0}, second), nil
}

func (b *builder) routeSharedColliderHead(ctx context.Context, from, to *placed, preferred vector) error {
	index, err := b.newDenseRoutePortIndex(ctx)
	if err != nil {
		return err
	}
	blocked := map[vector]bool{}
	for _, entity := range b.all {
		if surfaceIsBelt(entity.record.ItemID) {
			index.blockNode(blocked, entity.a)
		}
	}
	env := &transportEnvironment{
		densePorts: index, blocked: blocked, cache: map[transportPathCacheKey][]vector{}, compactSteps: periodicBeltSteps(),
		minimum: vector{-36, -9, 0}, maximum: vector{math.Max(3, max(from.a.x, to.a.x)+2), max(33, max(from.a.y, to.a.y)+3), 6},
	}
	if path := periodicNearDirectPath(ctx, env, from, to); len(path) > 1 {
		b.commitSharedColliderPath(path, from, to)
		return nil
	}
	dir := &transportRoute{start: from, end: to, to: &transportRow{}}
	points, _, _, _, _ := env.findDenseTransportPath(ctx, dir, nil, nil, preferred)
	if len(points) == 0 {
		return packedColliderError("无实物塔口接驳")
	}
	b.commitSharedColliderPath(append([]vector{from.a}, points...), from, to)
	return nil
}

func (b *builder) commitSharedColliderPath(path []vector, from, to *placed) {
	tail := from
	for _, p := range path[1 : len(path)-1] {
		belt := b.make(2003, p.x, p.y, p.z)
		connect(tail, belt)
		tail = belt
	}
	connect(tail, to)
}
