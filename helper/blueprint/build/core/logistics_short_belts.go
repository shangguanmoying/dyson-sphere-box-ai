package build

// 文件职责：复用既有自由带短接的候选上下文。
// 使用：配送与物流塔的独立短带装配；边界：不改通用路由器和原布局的参数。

import (
	"context"
	"math"
	"slices"
)

// shortLogisticsContext 职责：启用真实占用上的自由带短接；使用：厂界候选；边界：保留路由器现有的端点、碰撞和作用域限制。
func shortLogisticsContext(ctx context.Context) context.Context {
	ctx = context.WithValue(ctx, hubFreeBeltShortcutsKey{}, true)
	return context.WithValue(ctx, hubRerouteKey{}, true)
}

// shortLogisticsRowSpan 职责：适度增加大型工厂同条生产轨容纳的设备。
// 使用：配送与塔的独立短带候选；边界：容量拆行和用户行上限照常生效，长街道及专用机组保留自身预算。
func shortLogisticsRowSpan(machines int, span float64) float64 {
	if machines < 128 {
		return span
	}
	return math.Max(span, math.Min(48, math.Floor(math.Sqrt(float64(machines))*2)))
}

// dockLogisticsBoundaries 职责：把独占箱带或塔口贴合机器接头，构成可整体旋转的厂界单元。
// 使用：设施短带与机器轨都已装好、全场落位前；边界：每块限一次，保留已经接线或合流的端口及独立库存。
func (b *builder) dockLogisticsBoundaries(ctx context.Context, units []denseSpatialUnit) ([]denseSpatialUnit, error) {
	root, _ := ctx.Value(densityPolarRootKey{}).(bool)
	if root {
		// 球面装箱会单独重采样刚性单元，长接线改在实际球面坐标上尝试。
		return units, nil
	}
	unitOf := make(map[*placed]int, len(b.all))
	for i, unit := range units {
		for _, entity := range unit.entities {
			unitOf[entity] = i
		}
	}
	previous := make(map[*placed]*placed)
	incoming := make(map[*placed]int)
	for _, entity := range b.all {
		if surfaceIsBelt(entity.record.ItemID) && entity.output != nil {
			previous[entity.output] = entity
			incoming[entity.output]++
		}
	}
	routes := b.transportRoutingRoutes()
	for _, route := range routes {
		incoming[route.end]++
	}
	taken, removed := make([]bool, len(units)), make([]bool, len(units))
	for _, route := range routes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if route.boundary == nil || (route.from == nil) == (route.to == nil) || route.priorityInput != nil ||
			route.inputRole != recipeInputRole || route.routingEntry != nil {
			continue
		}
		start, end := route.start, route.end
		from, sourceKnown := unitOf[start]
		to, endKnown := unitOf[end]
		if !sourceKnown || !endKnown || from == to || taken[from] || taken[to] ||
			incoming[start] != 1 || incoming[end] != 1 || start.a.z != 0 || end.a.z != 0 {
			continue
		}
		moved := &transportRow{}
		join := *route
		join.to = moved
		combined, joined, err := b.tryConsumptionJoin(ctx, units[from], units[to], &join, previous[start])
		if err != nil {
			return nil, err
		}
		if !joined {
			continue
		}
		route.path, route.placedJoin = join.path, true
		for _, row := range units[to].transportRows() {
			row.quarterTurns = (row.quarterTurns + moved.quarterTurns) % 4
		}
		combined.rows = slices.Concat(units[from].transportRows(), units[to].transportRows())
		units[from] = combined
		taken[from], taken[to], removed[to] = true, true, true
	}
	result := make([]denseSpatialUnit, 0, len(units))
	for i, unit := range units {
		if !removed[i] {
			result = append(result, unit)
		}
	}
	return result, nil
}
