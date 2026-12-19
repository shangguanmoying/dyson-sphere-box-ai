package build

import (
	"context"
	"math"
)

// periodicSeamPortalPath 复用普通分数坐标/升降接驳，从实体带端进入整数寻路层。
func periodicSeamPortalPath(ctx context.Context, env *transportEnvironment, from, to *placed) []vector {
	dx, dy := to.a.x-from.a.x, to.a.y-from.a.y
	direction := vector{math.Copysign(1, dx), 0, 0}
	if math.Abs(dx) < math.Abs(dy) {
		direction = vector{0, math.Copysign(1, dy), 0}
	}
	direction = env.densePorts.outward(from, direction, true)
	route := &transportRoute{start: from, end: to}
	path, _, _, _, _ := env.findDenseTransportPathPrimary(ctx, route, nil, nil, direction)
	if len(path) == 0 {
		return nil
	}
	return append([]vector{from.a}, path...)
}

// simplifyPeriodicSeamPath 尝试用更少的连续节点跨越自由带段，实际净空及货物端点保持不变。
func simplifyPeriodicSeamPath(ctx context.Context, env *transportEnvironment, path []vector, from, to *placed) []vector {
	if len(path) < 4 {
		return path
	}
	maxSpan := denseRouteMaximumSpan - .025
	estimate := func(a, c vector) float64 {
		height := 1 + max(a.z, c.z)*1.3333333/200
		return math.Hypot(math.Hypot(c.x-a.x, c.y-a.y)*planarGridLength*height, (c.z-a.z)*1.3333333)
	}
	mode, _ := ctx.Value(periodicSeamModeKey{}).(periodicSeamMode)
	guard := 0
	window := 9
	if mode.keepTangents {
		guard = 1
		window = 7
		maxSpan = denseRouteMaximumSpan - .035
	}
	for first := guard; first+2+guard < len(path); first++ {
		for last := min(first+window, len(path)-1-guard); last >= first+2; last-- {
			a, c := path[first], path[last]
			count := max(1, int(math.Ceil(estimate(a, c)/maxSpan)))
			if count >= last-first {
				continue
			}
			replacement := append([]vector(nil), path[:first+1]...)
			for i := 1; i < count; i++ {
				f := float64(i) / float64(count)
				replacement = append(replacement, vector{a.x + f*(c.x-a.x), a.y + f*(c.y-a.y), a.z + f*(c.z-a.z)})
			}
			replacement = append(replacement, path[last:]...)
			if env.densePathClear(replacement, from, to) {
				path = replacement
				break
			}
		}
	}
	return path
}
