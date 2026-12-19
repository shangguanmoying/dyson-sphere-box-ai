package build

// 文件职责：按工序支区重排已规划的实际物流塔库存和带口。
// 使用：普通双面工序候选在造塔之前尝试；边界：只在原塔数量和真实库存上限内完整分配。

import (
	"context"
	"sort"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// compactStationProcessKey 职责：传递普通工序候选的实际塔侧构形；使用：同一候选的分行与摆位；边界：缺省不改变原候选。
type compactStationProcessKey struct{}

// compactStationProcessShape 职责：保存估算供料带口所需支区及塔的共享关系；使用：小型普通工序；边界：不是库存或可行性证明。
type compactStationProcessShape struct {
	cells    int
	dominant bool
}

// compactStationProcessShapeFor 职责：从规范边与带速判断用一组、对向两组，还是留出第三组承接混合工序。
// 使用：启用普通双面工序候选之前；边界：实际容量行及库存仍由正式规则验证。
func compactStationProcessShapeFor(graph *quant.FlowGraph, capacity materialRate) compactStationProcessShape {
	total, largestInput := 0, 0
	for _, edge := range graph.Edges {
		switch edge.FlowKind {
		case "external-input":
			lanes := rateCeilCount(exact.MustQuo(edgeAmount(edge), capacity))
			largestInput = max(largestInput, lanes)
			total += lanes
		case "target-output", "leftover":
			total += rateCeilCount(exact.MustQuo(edgeAmount(edge), capacity))
		}
	}
	towers := max(1, (total+11)/12)
	shape := compactStationProcessShape{cells: towers, dominant: largestInput > total-largestInput}
	if towers > 1 && !shape.dominant {
		shape.cells++
	}
	shape.cells = min(shape.cells, maxStationProcessCells)
	return shape
}

// compactStationProcessShapeFrom 职责：读取与已知塔带口需求绑定的几何策略；使用：行模板、局部摆位；边界：只读候选局部值。
func compactStationProcessShapeFrom(ctx context.Context) (compactStationProcessShape, bool) {
	if ctx == nil {
		return compactStationProcessShape{}, false
	}
	shape, ok := ctx.Value(compactStationProcessKey{}).(compactStationProcessShape)
	return shape, ok
}

// stationProcessRouteCell 职责：取得实际厂界路线的生产侧支区；使用：对外端口匹配；边界：未分区继续使用零。
func stationProcessRouteCell(route *transportRoute) int {
	if route.to != nil {
		return route.to.processCell
	}
	return route.from.processCell
}

// reassignStationProcessPorts 职责：优先将同区进出料交给同座塔；使用：最少塔计划已完成之后。
// 边界：同物料相反角色不可同塔，余额只在实际可用塔口中分配，任一带无法重分则复用原计划。
func reassignStationProcessPorts(plan *denseStationBoundaryPlan, inventory stationInventory) {
	if len(plan.towers) < 2 {
		return
	}
	stocks := make([]denseStationTower, len(plan.towers))
	type region struct {
		cell   int
		routes []int
	}
	indices := map[int]int{}
	var groups []region
	for i, route := range plan.routes {
		cell := stationProcessRouteCell(route)
		index, known := indices[cell]
		if !known {
			index = len(groups)
			groups = append(groups, region{cell: cell})
			indices[cell] = index
		}
		groups[index].routes = append(groups[index].routes, i)
	}
	sort.SliceStable(groups, func(a, c int) bool {
		if len(groups[a].routes) != len(groups[c].routes) {
			return len(groups[a].routes) > len(groups[c].routes)
		}
		return groups[a].cell < groups[c].cell
	})
	for group, cell := range groups {
		for _, index := range cell.routes {
			preferred := group % len(stocks)
			placed := false
			for offset := range stocks {
				tower := (preferred + offset) % len(stocks)
				if addStationProcessPort(&stocks[tower], plan.routes[index], index, inventory) {
					placed = true
					break
				}
			}
			if !placed {
				return
			}
		}
	}
	for _, stock := range stocks {
		if len(stock.routes) == 0 {
			return
		}
	}
	plan.towers = stocks
}

// addStationProcessPort 职责：在实际库存角色和十二带口上限内试入一个厂界带口。
// 使用：大宗或普通支区重排；边界：无可用角色或端口时不修改塔库存。
func addStationProcessPort(stock *denseStationTower, route *transportRoute, index int, inventory stationInventory) bool {
	if len(stock.routes) == 12 {
		return false
	}
	role := stationItem{id: route.edge.ItemID, provide: route.to == nil}
	same, warpers := false, role.id == spaceWarperID
	for _, existing := range stock.items {
		warpers = warpers || existing.id == spaceWarperID
		if existing.id == role.id {
			if existing.provide != role.provide {
				return false
			}
			same = true
		}
	}
	if !same {
		if len(stock.items) >= inventory.businessSlots(warpers) {
			return false
		}
		stock.items = append(stock.items, role)
	}
	stock.routes = append(stock.routes, index)
	return true
}
