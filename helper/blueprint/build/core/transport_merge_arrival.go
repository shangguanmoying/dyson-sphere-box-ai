package build

import "context"

// sameMergeSide 判断新支路是否沿既有入段折回，导致两个取样主路径在合流点前重合。
// 普通侧接和位于不同高度的进线仍由公共带实体规则验算。
func (env *transportEnvironment) sameMergeSide(previous, approach, joint vector) bool {
	a := env.densePorts.world(previous).Sub(env.densePorts.world(joint))
	b := env.densePorts.world(approach).Sub(env.densePorts.world(joint))
	projection := a.Dot(b)
	return projection > 0 && projection*projection > .998*a.Dot(a)*b.Dot(b)
}

// shortenOverlappingMerge 沿现有尾链向上游找到第一个可正交或斜接的实物带节。
// 既有尾段保持方向和身份，只有尚未创建的入带前缀可以省掉；每次试接重走原净空和米制距离检查。
func (env *transportEnvironment) shortenOverlappingMerge(ctx context.Context, source *placed, points []vector, tail []*placed, at int, incoming map[*placed]int) ([]vector, int, bool) {
	if at < 1 || at >= len(tail) || len(points) == 0 || tail[at-1].output != tail[at] {
		return points, at, true
	}
	approach := source.a
	if len(points) > 1 {
		approach = points[len(points)-2]
	}
	if !env.sameMergeSide(tail[at-1].a, approach, tail[at].a) {
		return points, at, true
	}
	maxSkip := min(5, len(points)-1)
	for skip := maxSkip; skip >= 0; skip-- {
		prefix := points[:len(points)-1-skip]
		last := source.a
		if len(prefix) > 0 {
			last = prefix[len(prefix)-1]
		}
		for j := at - 1; j >= max(0, at-6); j-- {
			if ctx.Err() != nil {
				return nil, -1, false
			}
			node := tail[j]
			if node == source || incoming[node] >= 3 || last == node.a {
				continue
			}
			if j > 0 && env.sameMergeSide(tail[j-1].a, last, node.a) || node.output != nil && env.sameMergeSide(node.output.a, last, node.a) {
				continue
			}
			link := env.densePorts.world(last).Sub(env.densePorts.world(node.a))
			if link.Dot(link) > denseRouteMaximumSpan*denseRouteMaximumSpan {
				continue
			}
			full := make([]vector, len(prefix)+2)
			full[0] = source.a
			copy(full[1:], prefix)
			full[len(full)-1] = node.a
			if env.densePathClear(full, source, node) {
				return full[1:], j, true
			}
		}
	}
	return nil, -1, false
}
