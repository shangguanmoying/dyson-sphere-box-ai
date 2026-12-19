package build

// 文件职责：让同一行或同工序的黑盒边界带口在既定塔面上靠近。
// 使用：普通塔的库存、带宽和真实端口集合选定后；边界：只调整路线与端口的对应关系。

import "math"

// affinityStationBoundarySlots 职责：以同行和同工序的径向短带距离为代价调整端口；使用：普通黑盒单座塔；边界：固定原用口集合、槽数及库存，仅接受严格下降。
func affinityStationBoundarySlots(slots []int, routeIDs []int, routes []*transportRoute) []int {
	n := len(routeIDs)
	if n < 2 || n > len(slots) || n > 12 {
		return slots
	}
	var rows [12]*transportRow
	for i, id := range routeIDs {
		route := routes[id]
		rows[i] = route.to
		if rows[i] == nil {
			rows[i] = route.from
		}
	}
	var weights [12][12]float64
	related := false
	for i := 0; i < n; i++ {
		if rows[i] == nil || rows[i].owner < 0 {
			continue
		}
		for j := i + 1; j < n; j++ {
			if rows[j] == nil || rows[i].owner != rows[j].owner {
				continue
			}
			weight := 1.
			if rows[i] == rows[j] {
				weight = 4
			}
			weights[i][j], weights[j][i] = weight, weight
			related = true
		}
	}
	if !related {
		return slots
	}
	var distance [12][12]float64
	for i, slot := range slots[:n] {
		a := denseStationOuter(vector{}, slot)
		for j, other := range slots[:n] {
			b := denseStationOuter(vector{}, other)
			distance[i][j] = math.Abs(a.x-b.x) + math.Abs(a.y-b.y)
		}
	}
	var assigned [12]int
	for i := 0; i < n; i++ {
		assigned[i] = i
	}
	changed := false
	// 端口对互换只影响连向第三端口的项；两者之间的距离相同。
	for range 4 {
		best, left, right := 0., -1, -1
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				delta := 0.
				for k := 0; k < n; k++ {
					if k != i && k != j {
						di := distance[assigned[j]][assigned[k]] - distance[assigned[i]][assigned[k]]
						delta += di * (weights[i][k] - weights[j][k])
					}
				}
				if delta < best {
					best, left, right = delta, i, j
				}
			}
		}
		if left < 0 {
			break
		}
		assigned[left], assigned[right] = assigned[right], assigned[left]
		changed = true
	}
	if !changed {
		return slots
	}
	result := append([]int(nil), slots...)
	for i := range slots[:n] {
		result[i] = slots[assigned[i]]
	}
	return result
}
