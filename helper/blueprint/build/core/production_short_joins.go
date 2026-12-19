package build

// 文件职责：用同层直带短接独占级联端口。
// 使用：短带候选在全场刚体装箱前尝试紧邻接驳。
// 边界：入口有多路合流或原型净空不足时保留常规接线，级联顺位、流量和边界不变。

import (
	"context"
	"fmt"
	"slices"
)

// dockProductionCascadePorts 职责：把级联门的独占下料就地接入下一单元。
// 使用：回流、优先门和级联设施都已装配之后；边界：每个刚体只参加一次拼接，并保留其余端口供全厂布线。
// 逻辑流：统计实物端口的输入数 => 找有完整切线的同层接头 => 复用净空试摆 => 提交合并单元和原辅助段。
func (b *builder) dockProductionCascadePorts(ctx context.Context, units []denseSpatialUnit) ([]denseSpatialUnit, error) {
	routes := b.cascadePhysicalRoutes()
	root, _ := ctx.Value(densityPolarRootKey{}).(bool)
	if len(routes) == 0 || root {
		return units, nil
	}
	owners := make(map[*placed]int, len(b.all))
	for i, unit := range units {
		for _, node := range unit.entities {
			owners[node] = i
		}
	}
	incoming := make(map[*placed]int)
	for _, route := range b.transportRoutingRoutes() {
		incoming[route.end]++
	}
	taken := make([]bool, len(units))
	removed := make([]bool, len(units))
	count := 0
	for _, route := range routes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		source := route.transportSource()
		from, sourceKnown := owners[source]
		to, endKnown := owners[route.end]
		if !sourceKnown || !endKnown || from == to || taken[from] || taken[to] ||
			incoming[route.end] != 1 || len(route.path) == 0 || route.path[len(route.path)-1] != source ||
			source.a.z != route.end.a.z {
			continue
		}
		var previous *placed
		if len(route.path) >= 2 {
			previous = route.path[len(route.path)-2]
		} else if route.from != nil && route.from.line != nil {
			track := route.from.line.outputForItem(route.edge.ItemID)
			if len(track) >= 2 && track[0] == source {
				previous = track[1]
			}
		}
		if previous == nil || previous.output != source {
			continue
		}
		moved := &transportRow{}
		local := *route
		local.start, local.path, local.to = source, []*placed{source}, moved
		combined, joined, err := b.tryConsumptionJoinWithPhase(ctx, units[from], units[to], &local, previous, true)
		if err != nil {
			return nil, err
		}
		if !joined {
			continue
		}
		route.path = append(route.path, local.path[1:]...)
		route.placedJoin = true
		rows := units[to].transportRows()
		for _, row := range rows {
			row.quarterTurns = (row.quarterTurns + moved.quarterTurns) % 4
		}
		combined.rows = slices.Concat(units[from].transportRows(), rows)
		units[from] = combined
		taken[from], taken[to], removed[to] = true, true, true
		count++
	}
	out := make([]denseSpatialUnit, 0, len(units))
	for i, unit := range units {
		if !removed[i] {
			out = append(out, unit)
		}
	}
	if count > 0 && b.logistics != nil {
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "production-short-cascade-dock", Status: "passed",
			Message: fmt.Sprintf("%d条独占级联辅助线通过同层直带接入实际机排或下一级门", count)})
	}
	return out, nil
}
