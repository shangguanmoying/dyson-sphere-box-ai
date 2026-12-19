package build

// 文件职责：用已经真实落位的相邻端口拼装短接。所有接头经过普通带段和碰撞规则。

import (
	"math"
	"sort"
)

// orderFoundryLocalRoutes 优先给必须近接的工序带保留真实空间。规范账的顺序不变。
func orderFoundryLocalRoutes(routes []*transportRoute) {
	cost := func(r *transportRoute) float64 {
		if r.from == nil || r.to == nil || r.transportSource() == nil || r.end == nil {
			return math.Inf(1)
		}
		a, c := r.transportSource().a, r.end.a
		return math.Abs(a.x-c.x) + math.Abs(a.y-c.y)
	}
	sort.SliceStable(routes, func(i, j int) bool { return cost(routes[i]) < cost(routes[j]) })
}

// tryFoundryLocal 在无先前合流时尝试保留切向的 U、L 型、对角短接。
func (env *transportEnvironment) tryFoundryLocal(r *transportRoute) []vector {
	source, target := r.transportSource(), r.end
	if env.densePorts == nil || r.from == nil || r.to == nil || source == nil || target == nil || r.routingEntry != nil ||
		r.priorityInput != nil || math.Abs(source.a.x-target.a.x)+math.Abs(source.a.y-target.a.y) > 18 {
		return nil
	}
	start, end := source.a, target.a
	first := env.densePorts.outward(source, denseRotateVector(vector{x: -1}, r.from.quarterTurns), true)
	last := env.densePorts.outward(target, denseRotateVector(vector{x: -1}, r.to.quarterTurns), false)
	var winner []vector
	best := math.Inf(1)
	for _, a := range []float64{1, 1.5, 2, 3, 4} {
		for _, c := range []float64{1, 1.5, 2, 3, 4} {
			near := vector{start.x + first.x*a, start.y + first.y*a, start.z}
			far := vector{end.x + last.x*c, end.y + last.y*c, end.z}
			ways := [][]vector{{start, near, far, end}}
			if near.z == far.z {
				ways = append(ways, []vector{start, near, {x: near.x, y: far.y, z: near.z}, far, end},
					[]vector{start, near, {x: far.x, y: near.y, z: near.z}, far, end})
			}
			for _, way := range ways {
				points := []vector{start}
				distance := 0.
				valid := true
				for i := 1; i < len(way); i++ {
					u, v := way[i-1], way[i]
					horizontal := math.Hypot(u.x-v.x, u.y-v.y)
					if horizontal < .01 && math.Abs(u.z-v.z) < .01 {
						continue
					}
					if horizontal+.01 < math.Abs(u.z-v.z) {
						valid = false
						break
					}
					length := transportShortcutLength(transportShortcutCenter(env.densePorts, u), transportShortcutCenter(env.densePorts, v))
					distance += length
					n := max(1, int(math.Ceil(length/(denseRouteMaximumSpan-.03))))
					for j := 1; j <= n; j++ {
						f := float64(j) / float64(n)
						p := vector{u.x + f*(v.x-u.x), u.y + f*(v.y-u.y), u.z + f*(v.z-u.z)}
						if j == n {
							p = v
						}
						points = append(points, p)
					}
				}
				if !valid || len(points) < 2 || distance >= best || !env.denseLongBeltCandidateClear(points, source, target) {
					continue
				}
				winner, best = points[1:], distance
			}
		}
	}
	return winner
}
