package build

import (
	"context"
	"math"
)

// compactPeriodicNearTurns 试着缩短无取放点的连续弯带。每次变更由共同几何规则复核后提交。
func (b *builder) compactPeriodicNearTurns(ctx context.Context) {
	enabled := map[*placed]bool{}
	incoming := map[*placed]int{}
	isBelt := func(p *placed) bool { return p != nil && surfaceIsBelt(p.record.ItemID) }
	for _, p := range b.all {
		if isBelt(p) {
			incoming[p.output]++
			enabled[p] = len(p.record.Parameters) == 0 && p.input == nil && isBelt(p.output)
		}
	}
	for _, p := range b.all {
		if !isBelt(p) {
			enabled[p.input], enabled[p.output] = false, false
		}
		if incoming[p] != 1 {
			enabled[p] = false
		}
	}
	for _, link := range b.stationLinks {
		enabled[link.head] = false
		for _, p := range link.path {
			enabled[p] = false
		}
	}
	for _, r := range b.transportRoutes {
		enabled[r.start], enabled[r.end] = false, false
		for _, p := range r.sharedPath {
			enabled[p] = false
		}
	}
	longitude := max(1, denseLongBeltLongitudeFactor(b.generationCtx))
	if !finitePositive(longitude) {
		return
	}
	window, span := 8, denseRouteMaximumSpan-.03
	if refineryMallMode(ctx) {
		window = 18
		span = math.Sqrt(5.3) - .035
	}
	for _, head := range b.all {
		if !isBelt(head) || incoming[head] != 0 {
			continue
		}
		for first := head; isBelt(first.output); first = first.output {
			if ctx.Err() != nil {
				return
			}
			candidates := []*placed{first, first.output}
			last := first.output
			for len(candidates) < window && enabled[last] && isBelt(last.output) {
				last = last.output
				candidates = append(candidates, last)
			}
			for length := len(candidates); length >= 3; length-- {
				a, c := first.a, candidates[length-1].a
				dx, dy, dz := c.x-a.x, c.y-a.y, c.z-a.z
				height := 1 + (max(a.z, c.z)+1)*1.3333333/200
				distance := math.Hypot(math.Hypot(dx*longitude, dy)*planarGridLength*height, dz*1.3333333)
				count := max(1, int(math.Ceil(distance/span)))
				if count >= length-1 {
					continue
				}
				oldCount := len(b.all)
				b.commitPeriodicTrackSamples(ctx, candidates[:length], count)
				if len(b.all) < oldCount {
					break
				}
			}
		}
	}
}
