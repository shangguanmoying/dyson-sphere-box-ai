package build

// 文件职责：以已摆定的实物带口试验有限接线排序；
// 使用：交错摆位后的普通实物路由；边界：同一合流口保持原供给顺序。

import (
	"math"
	"sort"
)

// orderHubInterleaveRoutes 职责：先保住独占接缝和相邻短接口的净空；使用：普通街道路由；边界：同一真实合流口的供给次序稳定。
func orderHubInterleaveRoutes(plan *hubStreetPlan, routes []*transportRoute) {
	ord := make(map[*placed]float64, len(routes))
	for _, r := range routes {
		a, c := r.transportSource(), r.end
		if a == nil || c == nil {
			continue
		}
		score := -math.Hypot(a.a.x-c.a.x, a.a.y-c.a.y)
		if plan.local[r] && plan.direct[r] {
			score += 1000
		}
		if prior, exists := ord[c]; !exists || score > prior {
			ord[c] = score
		}
	}
	sort.SliceStable(routes, func(i, j int) bool { return ord[routes[i].end] > ord[routes[j].end] })
}
