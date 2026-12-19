package build

// 文件职责：为街道的自由带生成有明确折角的横纵走线。
// 使用：在原端点间试排可净空的直角路线；边界：只生成候选，最终提交仍需通过原有米制带距、净空和占位检查。

import "math"

// usesOrthogonalStationRoutes 职责：为超密度物流塔厂启用横纵主路。
// 使用：早期直连与终段重接共享此条件；边界：两类物流塔通用，普通和非塔产线沿用各自走线策略。
func (policy *assemblyPolicy) usesOrthogonalStationRoutes() bool {
	return policy != nil && policy.station != nil && policy.density == densityDense
}

// hubOrthogonalWays 职责：按两个轴向生成直达、单折角及双折角路线。
// 使用：跨机排的自由带试排；边界：起终点固定，走廊超出允许范围时交由采样器拒绝。
func (env *transportEnvironment) hubOrthogonalWays(a, c vector) [][]vector {
	ways := make([][]vector, 0, 20)
	ways = append(ways, []vector{a, {x: c.x, y: a.y}, c}, []vector{a, {x: a.x, y: c.y}, c})
	pivots := func(first, last, low, high float64) []float64 {
		near, far := min(first, last), max(first, last)
		return []float64{(first + last) / 2, first + (last-first)*.25, first + (last-first)*.75,
			near - 2, far + 2, near - 5, far + 5, low + 1, high - 1}
	}
	for _, x := range pivots(a.x, c.x, env.minimum.x, env.maximum.x) {
		ways = append(ways, []vector{a, {x: x, y: a.y}, {x: x, y: c.y}, c})
	}
	for _, y := range pivots(a.y, c.y, env.minimum.y, env.maximum.y) {
		ways = append(ways, []vector{a, {x: a.x, y: y}, {x: c.x, y: y}, c})
	}
	return ways
}

// hubOrthogonalElevation 职责：在首尾轴向腿上抬升、降落并保持中间折角的高度。
// 使用：将平面折线转换为实际带采样的控制点；边界：保留完整端点坐标，坡道水平长度不足时拒绝该高度。
func hubOrthogonalElevation(way []vector, level float64) []vector {
	flat := []vector{way[0]}
	for _, p := range way[1:] {
		last := flat[len(flat)-1]
		if p.x != last.x || p.y != last.y {
			flat = append(flat, p)
		}
	}
	if len(flat) < 2 {
		return nil
	}
	a, c := way[0], way[len(way)-1]
	at := func(from, towards vector) (vector, float64) {
		dx, dy := towards.x-from.x, towards.y-from.y
		length := math.Hypot(dx, dy)
		rise := (level - from.z) * 1.15
		return vector{from.x + dx*rise/length, from.y + dy*rise/length, level}, rise / length
	}
	up, first := at(a, flat[1])
	down, last := at(c, flat[len(flat)-2])
	if first > 1 || last > 1 || len(flat) == 2 && first+last > 1 {
		return nil
	}
	shape := []vector{a, up}
	for _, p := range flat[1 : len(flat)-1] {
		shape = append(shape, vector{p.x, p.y, level})
	}
	return append(shape, down, c)
}

// hubOrthogonalAlternatives 职责：选择固定锚点之间净空合法且能缩短的横纵路线。
// 使用：超密度街道的后置自由带改接；边界：保留首尾接入方向，失败则保留原路径。
func (env *transportEnvironment) hubOrthogonalAlternatives(head, tail, previous, next *placed, oldNodes int, oldLength float64) ([]vector, float64) {
	a, c := head.a, tail.a
	var best []vector
	bestLength := oldLength
	for _, way := range env.hubOrthogonalWays(a, c) {
		for _, rise := range []float64{0, 1, 2, 3, 4, 6} {
			level := max(a.z, c.z) + rise
			if level > env.maximum.z {
				break
			}
			shape := hubOrthogonalElevation(way, level)
			if shape == nil {
				continue
			}
			points, length := env.sampleNeighborhoodChord([]vector{a}, shape[1:], nil)
			if len(points) < 2 || len(points) >= oldNodes || length > oldLength-.2 ||
				len(best) > 0 && (len(best) < len(points) || len(best) == len(points) && bestLength <= length) ||
				!transportShortcutForward(previous.a, a, points[1]) ||
				!transportShortcutForward(points[len(points)-2], c, next.a) ||
				!env.denseLongBeltCandidateClear(points, head, tail) {
				continue
			}
			best, bestLength = points, length
		}
	}
	return best, bestLength
}
