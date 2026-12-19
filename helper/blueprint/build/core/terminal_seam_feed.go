package build

// 文件职责：为末端小流量配方及同料串供优先试装真实短带。
// 使用：塔口已确定、公共路由提交前；边界：优先门、不同来源和固定分拣器仍由原图核销。

import (
	"context"
	"fmt"
	"math"

	"DysonSphereBox/utils/exact"
)

// terminalShortFeed 职责：按已落位的实体带口筛选末端接线；使用：决定是否优先地面短接；边界：调用方仍走常规合流和完整检查。
func (b *builder) terminalShortFeed(ctx context.Context, route *transportRoute, depth map[int]int) bool {
	if len(depth) == 0 || route == nil || route.from == nil || route.from == route.to ||
		route.start == nil || route.end == nil || route.priorityInput != nil || route.routingEntry != nil ||
		route.inputRole != recipeInputRole || route.placedJoin || route.localCofeed || len(route.directArms) > 0 ||
		route.start.a.z != 0 || route.end.a.z != 0 || exact.Cmp(route.rate, exact.MustQuo(b.logistics.beltCapacity, exact.Int(4))) > 0 {
		return false
	}
	if route.to == nil {
		if route.edge.FlowKind != "target-output" || route.boundary == nil || !surfaceIsStation(route.boundary.record.ItemID) {
			return false
		}
	} else {
		d, near := depth[route.to.owner]
		if route.edge.FlowKind != "internal" || !near || d > 4 || route.to.count < 1 || route.to.count > 3 {
			return false
		}
	}
	dx, dy := route.start.a.x-route.end.a.x, route.start.a.y-route.end.a.y
	limit := 26.
	if terminalSeamsCompare(ctx) {
		limit = 42
	}
	return math.Hypot(dx, dy) <= limit
}

// terminalFeedLength 职责：量度两条实际候选带的当前球面弦长；使用：接线提交前；边界：净空由共用端口索引判断。
func terminalFeedLength(index *denseRoutePortIndex, start vector, points []vector) float64 {
	total := 0.
	for _, p := range points {
		total += transportShortcutLength(transportShortcutCenter(index, start), transportShortcutCenter(index, p))
		start = p
	}
	return total
}

// terminalSeamShortProof 职责：复盘本次实际短接的活动带段；使用：公共路由收尾；边界：原全图继续逐边验证份额和运力。
func (b *builder) terminalSeamShortProof(routes []*transportRoute, local map[*transportRoute]bool) error {
	if len(local) == 0 {
		return nil
	}
	alive := map[*placed]bool{}
	for _, p := range b.all {
		alive[p] = true
	}
	count, segments := 0, 0
	var detail []string
	for _, r := range routes {
		if !local[r] {
			continue
		}
		steps, reached := 0, false
		for node := r.start; alive[node] && surfaceIsBelt(node.record.ItemID) && steps < len(b.all); node = node.output {
			if node == r.end {
				reached = true
				break
			}
			steps++
		}
		if !reached {
			return transportAllocationError(r.edge, r.rate, "末端短带未到真实输入口")
		}
		count++
		segments += steps
		detail = append(detail, fmt.Sprintf("%d/%d", r.edge.ItemID, steps))
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "terminal-seam-short-feed", Status: "passed",
		Message: fmt.Sprintf("末端原料、同料续供和交付%d条实体短带共%d节实际有向连接，物品/节数 %v，真实臂和配置带宽沿用正式核验", count, segments, detail)})
	return nil
}
