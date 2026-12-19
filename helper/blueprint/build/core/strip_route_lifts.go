package build

import (
	"context"
	"math"
	"slices"
)

// escapeStripLink 分开验证两端能使用的小数带头，再在同层连接两个真实升降端。
func (b *builder) escapeStripLink(ctx context.Context, obstacles *stripRouteObstacles, w stripWire) []vector {
	if len(b.all) > 2500 {
		return nil
	}
	for _, height := range []float64{2.5, 4.5, 7, 10.5, 15} {
		if ctx.Err() != nil {
			return nil
		}
		a := b.stripLifts(ctx, obstacles, w.from, height)
		if len(a) == 0 {
			continue
		}
		z := b.stripLifts(ctx, obstacles, w.to, height)
		if len(z) == 0 {
			continue
		}
		for _, from := range a {
			for _, to := range z {
				p, q := from[len(from)-1], to[len(to)-1]
				for _, cross := range [][]vector{nil, {{p.x, q.y, height}}, {{q.x, p.y, height}}} {
					nodes := slices.Clone(from)
					for _, pt := range cross {
						if stripCurveDistance(nodes[len(nodes)-1], pt) > .05 {
							nodes = append(nodes, pt)
						}
					}
					for k := len(to) - 1; k >= 0; k-- {
						if stripCurveDistance(nodes[len(nodes)-1], to[k]) > .05 {
							nodes = append(nodes, to[k])
						}
					}
					if !hubStreetRailTurns(nodes) {
						continue
					}
					line := stripCurveParts(nodes)
					if b.exactStripTrial(ctx, obstacles, w, line) {
						return line
					}
				}
			}
		}
	}
	return nil
}

func (b *builder) stripLifts(ctx context.Context, obstacles *stripRouteObstacles, port stripPort, height float64) [][]vector {
	p, u := port.tip.a, stripPortExit(port)
	if height <= p.z+.1 {
		return nil
	}
	var paths [][]vector
	used := map[[2]int]bool{}
	leads := []float64{.8, 1.35, 2.1, 3.1, 4.4}
	if _, weave := ctx.Value(stripFieldWindowKey{}).(stripFieldWindow); weave {
		leads = []float64{.55, .65, .8, 1, 1.35, 2.1, 3.1, 4.4}
	}
	for _, d := range leads {
		for _, angle := range []float64{0, -.48, .48, -.88, .88, -1.28, 1.28} {
			v := vector{u.x*math.Cos(angle) - u.y*math.Sin(angle), u.x*math.Sin(angle) + u.y*math.Cos(angle), 0}
			for _, rise := range []float64{0, .7, 1.3} {
				if ctx.Err() != nil {
					return paths
				}
				mid := stripForward(p, v, d, min(height, p.z+rise))
				for _, advance := range []float64{0, 1.4, 2.8} {
					top := stripForward(mid, v, advance, height)
					identity := [2]int{int(math.Round(2 * top.x)), int(math.Round(2 * top.y))}
					if used[identity] {
						continue
					}
					nodes := []vector{p, mid, top}
					points := stripCurveParts(nodes)
					if obstacles.conflicts(points, port.tip, nil) || !b.stripOpenLift(ctx, obstacles, port, points) {
						continue
					}
					paths = append(paths, nodes)
					used[identity] = true
					if len(paths) == 5 {
						return paths
					}
				}
			}
		}
	}
	return paths
}

func (b *builder) stripOpenLift(ctx context.Context, obstacles *stripRouteObstacles, port stripPort, points []vector) bool {
	if ctx.Err() != nil || !stripFieldPathFits(ctx, points) {
		return false
	}
	if obstacles != nil && obstacles.trial != nil {
		forward := points
		source, target := port.tip, (*placed)(nil)
		if port.input {
			forward = slices.Clone(points)
			slices.Reverse(forward)
			source, target = nil, port.tip
		}
		if valid, known := obstacles.trial.classify(forward, source, target); known {
			return valid
		}
	}
	first, owner := len(b.all), b.owner
	old, slot := port.tip.output, port.tip.record.OutputToSlot
	defer func() {
		port.tip.output, port.tip.record.OutputToSlot = old, slot
		clear(b.all[first:])
		b.all = b.all[:first]
		b.owner = owner
	}()
	b.owner = -1
	extension := points[1:]
	if port.input {
		extension = slices.Clone(extension)
		slices.Reverse(extension)
		rail := b.byPath(extension)
		connect(rail[len(rail)-1], port.tip)
	} else {
		rail := b.byPath(extension)
		connect(port.tip, rail[0])
	}
	return b.checkStripNewBelts(ctx) == nil
}
