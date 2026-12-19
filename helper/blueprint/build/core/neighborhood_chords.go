package build

import (
	"cmp"
	"context"
	"math"
	"slices"
)

type hubFreeBeltShortcutsKey struct{}

type neighborhoodChord struct {
	points []vector
	meters float64
}

// tightenNeighborhoodRoute 使用当前真实接头间的直线与高架弦缩短已找到的带路。
// 保留源侧、合流侧和普通三维净空。原路线在更短接线通过前保持有效。
func (env *transportEnvironment) tightenNeighborhoodRoute(ctx context.Context, points []vector, source, target *placed) ([]vector, float64) {
	if env.densePorts == nil || !env.densePorts.strictBelts || env.densePorts.polarFrame != nil ||
		len(points) < 11 || points[len(points)-1] != target.a {
		return points, 0
	}
	path := append([]vector{source.a}, points...)
	meters := terminalFeedLength(env.densePorts, source.a, points)
	choices := make([]neighborhoodChord, 0, 192)
	for _, guard := range []int{2, 3, 5} {
		if len(path) <= 2*guard+2 {
			break
		}
		last := len(path) - guard - 1
		a, z := path[guard], path[last]
		dx, dy := z.x-a.x, z.y-a.y
		horizontal := math.Hypot(dx, dy)
		if horizontal < 4 {
			continue
		}
		external := terminalFeedLength(env.densePorts, source.a, path[1:guard+1]) +
			terminalFeedLength(env.densePorts, z, path[last+1:])
		add := func(shape ...vector) {
			sampled, length := env.sampleNeighborhoodChord(path[:guard+1], shape, path[last+1:])
			if len(sampled) > 0 && len(sampled) < len(path) && external+length < meters-.2 {
				choices = append(choices, neighborhoodChord{sampled, external + length})
			}
		}
		add(z)
		for _, rise := range []float64{0, 1.4, 2.8, 4.5, 6.3, 8.4, 11} {
			level := max(a.z, z.z) + rise
			if level > min(21, env.maximum.z) {
				break
			}
			for _, scale := range []float64{1.05, 1.65, 2.4} {
				firstRise := max(1.2, (level-a.z)*scale)
				lastRise := max(1.2, (level-z.z)*scale)
				if firstRise+lastRise >= horizontal*.93 {
					continue
				}
				start := vector{a.x + dx*firstRise/horizontal, a.y + dy*firstRise/horizontal, level}
				end := vector{z.x - dx*lastRise/horizontal, z.y - dy*lastRise/horizontal, level}
				for _, lateral := range []float64{0, 1.6, -1.6, 3.2, -3.2} {
					p, q := start, end
					p.x -= lateral * dy / horizontal
					q.x -= lateral * dy / horizontal
					p.y += lateral * dx / horizontal
					q.y += lateral * dx / horizontal
					add(p, q, z)
				}
			}
		}
	}
	slices.SortStableFunc(choices, func(a, z neighborhoodChord) int {
		return cmp.Or(cmp.Compare(len(a.points), len(z.points)), cmp.Compare(a.meters, z.meters))
	})
	for _, trial := range choices[:min(64, len(choices))] {
		if ctx.Err() != nil {
			break
		}
		if env.denseLongBeltCandidateClear(trial.points, source, target) {
			return trial.points[1:], meters - trial.meters
		}
	}
	return points, 0
}

// sampleNeighborhoodChord 等分各直段，实际米制带距留出球面投影余量。
func (env *transportEnvironment) sampleNeighborhoodChord(prefix, middle, suffix []vector) ([]vector, float64) {
	points := slices.Clone(prefix)
	distance := 0.
	for _, endpoint := range middle {
		start := points[len(points)-1]
		if endpoint == start {
			continue
		}
		horizontal := math.Hypot(endpoint.x-start.x, endpoint.y-start.y)
		if horizontal < math.Abs(endpoint.z-start.z) ||
			endpoint.x < env.minimum.x || endpoint.x > env.maximum.x ||
			endpoint.y < env.minimum.y || endpoint.y > env.maximum.y {
			return nil, 0
		}
		span := transportShortcutLength(transportShortcutCenter(env.densePorts, start), transportShortcutCenter(env.densePorts, endpoint))
		distance += span
		maxSpan := (denseRouteMaximumSpan - .035) / (1 + max(start.z, endpoint.z)/150)
		points = neighborhoodSubdivide(points, start, endpoint, max(1, int(math.Ceil(span/maxSpan))))
	}
	points = append(points, suffix...)
	if !hubStreetRailTurns(points) {
		return nil, 0
	}
	return points, distance
}

func neighborhoodSubdivide(points []vector, a, z vector, count int) []vector {
	for i := 1; i < count; i++ {
		f := float64(i) / float64(count)
		points = append(points, vector{a.x + f*(z.x-a.x), a.y + f*(z.y-a.y), a.z + f*(z.z-a.z)})
	}
	return append(points, z)
}
