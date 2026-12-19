package build

// 文件职责：紧凑共轨用连续货物采样重绑低流量臂，保留首尾锚点和实体喷涂点。

import "math"

func (b *builder) buildSharedSparseFeedTrack(anchors []bool, y float64, subdivisions int, exactTail float64) ([]*placed, []*placed) {
	first, last := 0, 0
	for i := 4*subdivisions + 1; i < len(anchors); i++ {
		if !anchors[i] {
			continue
		}
		if first == 0 {
			first = i
		}
		last = i
	}
	points := []vector{{0, y, 0}, {1, y, 0}, {2, y, 0}, {3, y, 0}, {4, y, 0}}
	previous := 4.
	for i, stop := range []int{first, last} {
		at := float64(stop) / float64(subdivisions)
		if i == 1 && exactTail > 0 {
			at = exactTail
		}
		if at <= previous {
			continue
		}
		step := compactColliderBeltStep
		if exactTail > 0 {
			step = 1.815
		}
		pieces := max(1, int(math.Ceil((at-previous)/step)))
		for i := 1; i <= pieces; i++ {
			x := previous + (at-previous)*float64(i)/float64(pieces)
			points = append(points, vector{x, y, 0})
		}
		previous = at
	}
	track := b.byPath(points)
	lookup := make([]*placed, len(anchors))
	nearest := 0
	for i, hasTap := range anchors {
		if !hasTap {
			continue
		}
		x := float64(i) / float64(subdivisions)
		for nearest+1 < len(track) && math.Abs(track[nearest+1].a.x-x) < math.Abs(track[nearest].a.x-x) {
			nearest++
		}
		lookup[i] = track[nearest]
	}
	return track, lookup
}
