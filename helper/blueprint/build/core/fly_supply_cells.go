package build

// 文件职责：在局部坐标系内形成单料箱与消费机排的刚性供货单元。
// 使用：Mode2独立供给候选，箱臂、过滤及真实机器端点已经形成。
// 边界：单元之间仍由规范路线接驳，不能就地接上的份额保留真实端点并进入原路由器。

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/utils/exact"
)

// pairFlySupplyFaces 职责：按共享的真实消费带端配对同料箱的两个库存面。
// 使用：容量份额已分箱后；边界：只调换箱面落在哪座箱，保持份额、箱面带宽、库存角色与总箱数。
func pairFlySupplyFaces(groups []*denseFlyBoundaryGroup) {
	for first := 0; first < len(groups); {
		last := first + 1
		for last < len(groups) && groups[last].item == groups[first].item && groups[last].input == groups[first].input {
			last++
		}
		if groups[first].input {
			for i := first; i+1 < last; i += 2 {
				ends := make(map[*placed]materialRate)
				for _, route := range groups[i].routes {
					ends[route.end] = exact.Add(ends[route.end], route.rate)
				}
				mate, best := i+1, exact.Zero()
				for j := i + 1; j < last; j++ {
					shared := exact.Zero()
					for _, route := range groups[j].routes {
						shared = exact.Add(shared, exact.Min(ends[route.end], route.rate))
					}
					if exact.Cmp(shared, best) > 0 {
						mate, best = j, shared
					}
				}
				paired := groups[mate]
				copy(groups[i+2:mate+1], groups[i+1:mate])
				groups[i+1] = paired
			}
		}
		first = last
	}
}

// measureLocalFlySupplyArms 职责：以已通过整块预检的原生球面记录测量箱臂与分支臂真实跨格。
// 使用：普通密度的配送单元在供电与导出前固定锚点时；边界：只登记已实际测得且符合原配置的跨度，不修改任一端点、带或运力。
func (b *builder) measureLocalFlySupplyArms(ctx context.Context, encoding *surfaceEncoding, records []blueprint.Building) error {
	if len(records) != len(b.all) {
		return &blueprint.Error{Code: "GEN_E_SURFACE_UNVERIFIED", Message: "局部配送箱臂缺少原生实体记录"}
	}
	indices := make(map[*placed]int, len(b.all))
	for i, entity := range b.all {
		indices[entity] = i
	}
	wanted := make(map[*placed]bool)
	for _, facility := range b.denseFlyBlackbox.facilities {
		for _, arm := range facility.endpoint.arms {
			wanted[arm] = true
		}
		if facility.endpoint.input && len(facility.routes) > 1 {
			for _, route := range facility.routes {
				for _, arm := range route.filters {
					wanted[arm] = true
				}
			}
		}
	}
	arms := make([]*placed, 0, len(wanted))
	owned := make(map[*placed]bool)
	subset := make([]blueprint.Building, 0, len(wanted)*3)
	for _, entity := range b.all {
		if !wanted[entity] {
			continue
		}
		arms = append(arms, entity)
		for _, host := range []*placed{entity, entity.input, entity.output} {
			i, ok := indices[host]
			if !ok {
				return &blueprint.Error{Code: "GEN_E_SURFACE_UNVERIFIED", Message: "局部配送箱臂引用原生记录之外的建筑"}
			}
			if !owned[host] {
				subset = append(subset, records[i])
				owned[host] = true
			}
		}
	}
	if len(arms) != len(wanted) {
		return &blueprint.Error{Code: "GEN_E_SURFACE_UNVERIFIED", Message: "局部配送计划缺少原生箱臂或过滤臂"}
	}
	spans := make(map[int32]int32, len(arms))
	if _, err := encoding.surfaceInserterBoxesMeasured(ctx, subset, spans); err != nil {
		return err
	}
	for _, arm := range arms {
		if span := spans[records[indices[arm]].Index]; span <= 0 || len(arm.record.Parameters) == 0 || span != arm.record.Parameters[0] {
			return &blueprint.Error{Code: "GEN_E_PORT_CAPACITY", Message: "局部配送箱臂的球面实测跨度与已配置能力不符"}
		}
	}
	for _, arm := range arms {
		arm.nativeInserterSpan = spans[records[indices[arm]].Index]
	}
	return nil
}

// buildFlySupplyCells 职责：依真实份额把独占输入接入箱体两侧短轨；使用：全厂落位之前。
// 边界：不增加箱臂、跨物料共享或连接多个来源的消费端；已有链接和每行成品轨均随同一刚体移动。
// 逻辑流：1. 索引实物所属单元及端点使用数 => 2. 按已配置原料份额试接 => 3. 提交整块单元并更新端点归属。
func (b *builder) buildFlySupplyCells(ctx context.Context, units []denseSpatialUnit) ([]denseSpatialUnit, error) {
	if err := b.trimConnectedTails(); err != nil {
		return nil, err
	}
	alive := make(map[*placed]bool, len(b.all))
	for _, entity := range b.all {
		alive[entity] = true
	}
	members := make(map[*placed]int, len(b.all))
	for i, unit := range units {
		units[i].entities = make([]*placed, 0, len(unit.entities))
		for _, entity := range unit.entities {
			if alive[entity] {
				members[entity] = i
				units[i].entities = append(units[i].entities, entity)
			}
		}
	}
	predecessor := make(map[*placed]*placed)
	incoming, outgoing := make(map[*placed]int), make(map[*placed]int)
	feeds := make(map[*placed][]*transportRoute)
	for _, entity := range b.all {
		if surfaceIsBelt(entity.record.ItemID) && entity.output != nil {
			predecessor[entity.output] = entity
			incoming[entity.output]++
		}
	}
	for _, route := range b.transportRoutingRoutes() {
		incoming[route.end]++
		outgoing[route.transportSource()]++
		feeds[route.end] = append(feeds[route.end], route)
	}

	routes := make([]*transportRoute, 0, len(b.transportRoutes))
	for _, facility := range b.denseFlyBlackbox.facilities {
		if facility.endpoint.input {
			routes = append(routes, facility.routes...)
		}
	}
	sort.SliceStable(routes, func(i, j int) bool { return exact.Cmp(routes[i].rate, routes[j].rate) > 0 })
	removed := make([]bool, len(units))
	linked := make(map[*placed][]*placed)
	total := exact.Zero()
	joins := 0
	for _, route := range routes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if route.priorityInput != nil || route.placedJoin || route.routingEntry != nil ||
			route.cascade != nil || route.inputRole != recipeInputRole || route.to == nil {
			continue
		}
		source, end := route.start, route.end
		from, sourceOK := members[source]
		to, endOK := members[end]
		if !sourceOK || !endOK || from == to || len(linked[end]) > 0 || incoming[source] != 1 || outgoing[source] != 1 ||
			len(units[from].transportRows())+len(units[to].transportRows()) > 2 {
			continue
		}
		if incoming[end] != len(feeds[end]) || !flyCellExternalFeeds(route, feeds[end], b.logistics.beltCapacity) {
			continue
		}
		join := *route
		moved := &transportRow{}
		join.to = moved
		combined, ok, err := b.tryConsumptionJoinWithPhase(ctx, units[from], units[to], &join, predecessor[source], true)
		if err == nil && !ok {
			combined, ok, err = b.tryFlyCellFeed(ctx, units[from], units[to], &join, predecessor[source], []int{0, 1, 3})
		}
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		linked[end] = join.path[len(route.path):]
		route.path, route.placedJoin = join.path, true
		for _, row := range units[to].transportRows() {
			row.quarterTurns = (row.quarterTurns + moved.quarterTurns) % 4
		}
		combined.rows = slices.Concat(units[from].transportRows(), units[to].transportRows())
		for _, entity := range combined.entities {
			members[entity] = from
		}
		units[from], removed[to] = combined, true
		joins++
		total = exact.Add(total, route.rate)
	}
	for _, route := range routes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		tail := linked[route.end]
		if route.placedJoin || len(tail) == 0 || members[route.start] != members[route.end] {
			continue
		}
		index, ok := members[route.start]
		if !ok {
			continue
		}
		joined, err := b.mergeFlySupplyCellFeed(ctx, &units[index], route, tail)
		if err != nil {
			return nil, err
		}
		if joined {
			total = exact.Add(total, route.rate)
			joins++
		}
	}
	if joins == 0 {
		return units, nil
	}
	result := make([]denseSpatialUnit, 0, len(units))
	for i, unit := range units {
		if !removed[i] {
			result = append(result, unit)
		}
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "fly-local-supply-cells", Status: "passed",
		Message: fmt.Sprintf("%d条真实外供份额（合计%.3f件/分钟）在各自箱体附近完成局部接线", joins, exact.Float64(total))})
	return result, nil
}

// flyCellExternalFeeds 职责：核对消费轨待接份额均来自同一外供规范边；使用：固定首条短接。
// 边界：两个实体箱带可以同物料汇入，但裸带上不混合其它用途或超容量。
func flyCellExternalFeeds(route *transportRoute, feeds []*transportRoute, capacity materialRate) bool {
	if len(feeds) == 1 {
		return true
	}
	total := exact.Zero()
	for _, feed := range feeds {
		if feed.edge.ID != route.edge.ID || feed.edge.ItemID != route.edge.ItemID || feed.inputRole != route.inputRole ||
			feed.from != nil || feed.boundary == nil || feed.boundary.record.ItemID != 2107 {
			return false
		}
		total = exact.Add(total, feed.rate)
	}
	return exact.Cmp(total, capacity) <= 0
}

// placeFlySupplyCellShelves 职责：用带路相邻次序放置大型普通配送的成品单元；使用：已形成真实供应局部链之后。
// 边界：各架使用完整端口和原型外包，整厂仍执行原球面、跨单元路线和设备验证。
func (b *builder) placeFlySupplyCellShelves(ctx context.Context, units []denseSpatialUnit, limit float64) ([]denseSpatialUnit, error) {
	ordered, err := b.denseUnitOrder(ctx, units)
	if err != nil {
		return nil, err
	}
	type footprint struct {
		lowX, lowY, width, height float64
	}
	footprints := make([]footprint, len(ordered))
	area, widest := 0., 0.
	for i, unit := range ordered {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(unit.entities) == 0 {
			continue
		}
		lo, hi := bounds(unit.entities)
		if hi.y-lo.y > hi.x-lo.x {
			rotatePlacedQuarter(unit.entities, 1)
			for _, row := range unit.transportRows() {
				row.quarterTurns = (row.quarterTurns + 1) % 4
			}
			lo, hi = bounds(unit.entities)
		}
		contour, err := b.denseSpatialContour(ctx, unit, 0)
		if err != nil {
			return nil, err
		}
		for _, shape := range contour.shapes {
			lo.x, lo.y = math.Min(lo.x, shape.low[0]/planarGridLength), math.Min(lo.y, shape.low[2]/planarGridLength)
			hi.x, hi.y = math.Max(hi.x, shape.high[0]/planarGridLength), math.Max(hi.y, shape.high[2]/planarGridLength)
		}
		x, y := math.Floor(lo.x), math.Floor(lo.y)
		w, h := math.Ceil(hi.x)-x+2, math.Ceil(hi.y)-y+2
		footprints[i] = footprint{x, y, w, h}
		area += w * h
		widest = math.Max(widest, w)
	}
	availableHeight := denseLatitudeHeightLimit(ctx, limit)
	if b.denseLatitudeSpan > 0 {
		availableHeight = math.Min(availableHeight, b.denseLatitudeSpan)
	}
	xOffsets, yOffsets := make([]float64, len(ordered)), make([]float64, len(ordered))
	byHeight := make([]int, len(ordered))
	for i := range byHeight {
		byHeight[i] = i
	}
	sort.SliceStable(byHeight, func(i, j int) bool { return footprints[byHeight[i]].height > footprints[byHeight[j]].height })
	width := math.Ceil(max(widest+2, math.Sqrt(area), area/math.Max(1, availableHeight)))
	root, _ := ctx.Value(densityPolarRootKey{}).(bool)
	zone, _ := ctx.Value(densityLatitudeKey{}).(string)
	selection, selected := densityLatitudeSelectionFor(zone)
	if root && width > availableHeight*b.policy.shape.MaxAspect {
		// 外包矩形不足以形成近方形时，用实体轮廓的凹角和现有端口之间空隙摆放。
		return ordered, b.placeDenseSpatialUnits(ctx, ordered, availableHeight)
	}
	for trial := 0; trial < 6; trial++ {
		// 狭窗无法容纳正常局部矩形时及早让独立候选换用已有宽窗。
		if selected && selection.tier < 5 && width >= 500 {
			break
		}
		type shelf struct {
			x, y, height float64
		}
		shelves := []shelf{}
		top := 1.
		for _, i := range byHeight {
			f := footprints[i]
			pick, remaining := -1, math.Inf(1)
			for j, shelf := range shelves {
				free := width - shelf.x - f.width
				if free >= 0 && free < remaining && f.height <= shelf.height {
					pick, remaining = j, free
				}
			}
			if pick < 0 {
				pick = len(shelves)
				shelves = append(shelves, shelf{1, top, f.height})
				top += f.height
			}
			bay := &shelves[pick]
			xOffsets[i], yOffsets[i] = bay.x-f.lowX, bay.y-f.lowY
			bay.x += f.width
		}
		if top <= availableHeight {
			for i, unit := range ordered {
				shift(unit.entities, xOffsets[i], yOffsets[i], 0)
			}
			return ordered, nil
		}
		width = math.Ceil(width * 1.15)
	}
	return nil, &blueprint.Error{Code: "GEN_E_DENSITY_LAYOUT", Message: fmt.Sprintf("大型配送供给单元无法放进%.0f格纬向预算（单元占地%.0f格）", availableHeight, area)}
}
