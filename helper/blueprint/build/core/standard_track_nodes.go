package build

import "math"

// standardTrackStep 按本次纬圈最宽处计算安全的直带节距；跨多种极区网格时采用一格，由最终球面弦长再次校验。
func (b *builder) standardTrackStep() float64 {
	const target = 1.5
	if b.generationCtx == nil {
		return target
	}
	zone, _ := b.generationCtx.Value(densityLatitudeKey{}).(string)
	if zone == "" {
		return target
	}
	band, _, err := densityContextBand(b.generationCtx, zone, defaultSurfaceGridSegment)
	if err != nil || band.segments <= 0 {
		return 1
	}
	nearest := max(0, max(band.low, -band.high))
	east := planarGridLength * float64(defaultSurfaceGridSegment) / float64(band.segments) * math.Cos(float64(nearest)*math.Pi/500)
	return min(target, denseRouteMaximumSpan/math.Max(east, planarGridLength))
}

// standardTrackNodes 保留实际抓取格及端点切线，在相邻锚点间均布最少带节。lookup 供机器槽按原整数格定位。
func (b *builder) standardTrackNodes(anchors []bool, y, maxStep float64) (path, lookup []*placed) {
	return b.groundTrackNodes(anchors, y, maxStep, 1)
}

// groundTrackNodes 用同一物理格距采样整数与分数格目标，只保留实际稀疏锚点及端部切向。
func (b *builder) groundTrackNodes(anchors []bool, y, maxStep float64, subdivisions int) (path, lookup []*placed) {
	end := len(anchors) - 1
	anchors[0], anchors[subdivisions], anchors[end-subdivisions], anchors[end] = true, true, true, true
	positions := []vector{{0, y, 0}}
	indices := make([]int, len(anchors))
	previous := 0
	for x := 1; x <= end; x++ {
		if !anchors[x] {
			continue
		}
		distance := float64(x-previous) / float64(subdivisions)
		segments := int(math.Ceil(distance / maxStep))
		for k := 1; k <= segments; k++ {
			positions = append(positions, vector{float64(previous)/float64(subdivisions) + distance*float64(k)/float64(segments), y, 0})
		}
		indices[x] = len(positions) - 1
		previous = x
	}
	path = b.byPath(positions)
	lookup = make([]*placed, len(anchors))
	for x, used := range anchors {
		if used {
			lookup[x] = path[indices[x]]
		}
	}
	return path, lookup
}
