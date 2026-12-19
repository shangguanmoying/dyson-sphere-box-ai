package build

// 文件职责：尝试连接生产街道的真实物料端口。
// 使用：常规寻路前试排独占轨；边界：所有试排仍使用真实带长、端口与占位约束。

import "math"

// tryHubStreetRail 职责：沿实物带口切向尝试独占轨和低架跨越。
// 使用：街道的早期直连试排；边界：超密度塔的跨排轨使用横纵腿，近端短接允许斜向，试排失败交回常规寻路。
func (env *transportEnvironment) tryHubStreetRail(route *transportRoute, orthogonal bool) []vector {
	source, target := route.transportSource(), route.end
	if env.densePorts == nil || source == nil || target == nil || source.output != nil ||
		source.a.z != 0 || target.a.z != 0 {
		return nil
	}
	start, end := source.a, target.a
	reach := math.Hypot(end.x-start.x, end.y-start.y)
	if reach > 42 {
		return nil
	}
	preferred := denseExternalStep(route)
	if route.from != nil {
		preferred = denseRotateVector(vector{x: -1}, route.from.quarterTurns)
	}
	from := env.densePorts.outward(source, preferred, true)
	targetTurns := 0
	if route.to != nil {
		targetTurns = route.to.quarterTurns
	}
	into := env.densePorts.outward(target, denseRotateVector(vector{x: -1}, targetTurns), false)
	// The endpoint must remain on the side of its attached track. The normal
	// route planner owns uncommon directions and topology.
	faces := func(direction, delta vector) bool { return direction.x*delta.x+direction.y*delta.y > .01 }
	var best []vector
	bestLength := math.Inf(1)
	for _, stem := range []float64{1, 1.5, 2.5, 4} {
		a := vector{x: start.x + from.x*stem, y: start.y + from.y*stem}
		c := vector{x: end.x + into.x*stem, y: end.y + into.y*stem}
		dx, dy := c.x-a.x, c.y-a.y
		var ways [][]vector
		if orthogonal && reach > 3 {
			ways = env.hubOrthogonalWays(a, c)
		}
		for _, height := range []float64{0, 1, 2, 3} {
			var middle [][]vector
			switch {
			case len(ways) > 0:
				for _, way := range ways {
					if shape := hubOrthogonalElevation(way, height); len(shape) > 0 {
						middle = append(middle, shape)
					}
				}
			case height > 0:
				length := math.Hypot(dx, dy)
				if length < 2.5*height {
					continue
				}
				fraction := 1.15 * height / length
				near, far := vector{a.x + dx*fraction, a.y + dy*fraction, height}, vector{c.x - dx*fraction, c.y - dy*fraction, height}
				middle = [][]vector{{near, far}}
			default:
				middle = [][]vector{{a, c}, {a, {a.x, c.y, 0}, c}, {a, {c.x, a.y, 0}, c}}
			}
			for _, way := range middle {
				points := []vector{start}
				length := 0.
				valid := true
				joints := append([]vector{start, a}, way...)
				joints = append(joints, c, end)
				for i := 1; i < len(joints); i++ {
					u := points[len(points)-1]
					v := joints[i]
					if u == v {
						continue
					}
					if v.x < env.minimum.x || v.x > env.maximum.x || v.y < env.minimum.y ||
						v.y > env.maximum.y || v.z > env.maximum.z {
						valid = false
						break
					}
					distance := transportShortcutLength(transportShortcutCenter(env.densePorts, u), transportShortcutCenter(env.densePorts, v))
					count := max(1, int(math.Ceil(distance/(denseRouteMaximumSpan-.045))))
					length += distance
					for j := 1; j <= count; j++ {
						f := float64(j) / float64(count)
						points = append(points, vector{u.x + f*(v.x-u.x), u.y + f*(v.y-u.y), u.z + f*(v.z-u.z)})
					}
					points[len(points)-1] = v
				}
				if !valid || len(points) < 2 || len(best) > 0 && (len(points)-1 > len(best) ||
					len(points)-1 == len(best) && length >= bestLength) ||
					!faces(from, vector{x: points[1].x - start.x, y: points[1].y - start.y}) ||
					!faces(into, vector{x: points[len(points)-2].x - end.x, y: points[len(points)-2].y - end.y}) ||
					!hubStreetRailTurns(points) || !env.denseLongBeltCandidateClear(points, source, target) {
					continue
				}
				best, bestLength = points[1:], length
			}
		}
	}
	return best
}

func hubStreetRailTurns(path []vector) bool {
	for i := 1; i < len(path)-1; i++ {
		if !transportShortcutForward(path[i-1], path[i], path[i+1]) {
			return false
		}
	}
	return true
}
