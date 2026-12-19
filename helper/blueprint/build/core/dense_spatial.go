package build

// 文件职责：在同一占位场中搜索密铺位置，使用实际实体轮廓交错填充，取消产线矩形独占区和固定行列间隔。
// 使用：局部连接装配后、全局运输布线前；边界：只保留功能实体的刚性关系，最终仍执行球面、连通、节点合并与容量核验。

import (
	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
	"context"
	"fmt"
	"math"
	"sort"
)

// denseSpatialUnit 职责：保存有局部连接约束的实体集合；使用：全场位置搜索；边界：集合外包矩形不是独占区，内部空隙可以容纳其它集合。
type denseSpatialUnit struct {
	// buffer 职责：标记独立缓存单元以保护真实接驳出口；使用：布局净空；边界：不作为制造行，也不重复旋转生产端口元数据。
	buffer *productionBuffer
	// bent 职责：标记同生产者短run形成的凹形复合单元；使用：分别维护各run累计朝向与端口；边界：不冻结凹角矩形，也不代表已经全局接线。
	bent bool
	// entities 职责：保留实际机器、带和臂；使用：整体姿态变换；边界：不包括尚未创建的全局路线。
	entities []*placed
	// row 职责：保留逐物料端口及份额；使用：邻近关联产线与旋转出口；边界：闭合设施集合可以为空。
	row *transportRow
	// rows/ports 职责：保存连续街道的多个容量组与真实朝向；使用：复合集合整体落位；边界：每组保留独立物流身份，集合内部不重新拆块。
	rows  []*transportRow
	ports []denseStreetPort
}

// denseSpatialWire 职责：保存当前集合对已落位对象的一条真实连接；使用：候选位置的距离代价；边界：端点指针随集合旋转更新，不冻结旧坐标。
type denseSpatialWire struct {
	moving, fixed *placed
	weight        float64
}

// transportRows 职责：统一取得单行或复合街道的容量组；使用：位置代价与累积旋转；边界：不复制transportRow实体。
func (unit denseSpatialUnit) transportRows() []*transportRow {
	if len(unit.rows) > 0 {
		return unit.rows
	}
	if unit.row != nil {
		return []*transportRow{unit.row}
	}
	return nil
}

// denseSpatialUnitWires 职责：一次筛出当前集合与已放置对象的真实连接；使用：四向位置搜索前；边界：只缓存身份，保留原遍历顺序和重复权重，不计未落位对象或集合内部路线。
func (b *builder) denseSpatialUnitWires(unit denseSpatialUnit, placedEntities map[*placed]bool) []denseSpatialWire {
	members := make(map[*placed]bool, len(unit.entities))
	for _, entity := range unit.entities {
		members[entity] = true
	}
	wires := []denseSpatialWire{}
	for _, routes := range [][]*transportRoute{b.transportRoutes, b.denseStreetRoutes, b.denseMaterialNetworkRoutes(), b.denseProducerSplitRoutes(), b.productionBufferRoutes(), b.byproductPriorityRoutes(), b.cascadeRoutingRoutes()} {
		for _, route := range routes {
			source := route.start
			if route.foundryOverflow && route.to != nil && usesFoundryPairedDose(b.generationCtx) {
				main, _ := foundryConsumptionOverflow(route.from, route.to.owner)
				if main != nil {
					if path, ok := foundryOverflowPrefix(main); ok {
						source = path[len(path)-1]
					}
				}
			}
			if source == nil || route.end == nil {
				continue
			}
			if members[source] && placedEntities[route.end] {
				wires = append(wires, denseSpatialWire{moving: source, fixed: route.end, weight: route.placementWeight})
			}
			if members[route.end] && placedEntities[source] {
				wires = append(wires, denseSpatialWire{moving: route.end, fixed: source, weight: route.placementWeight})
			}
		}
	}
	return wires
}

// denseSpatialWireCost 职责：按当前姿态汇总已筛出的真实连接距离；使用：整数落位和四分之一格微调；边界：不替代实际布线，不缓存旋转前坐标。
func denseSpatialWireCost(wires []denseSpatialWire, dx, dy float64) float64 {
	cost := 0.
	for _, wire := range wires {
		weight := wire.weight
		if weight <= 0 {
			weight = 1
		}
		cost += weight * (math.Abs(wire.moving.a.x+dx-wire.fixed.a.x) + math.Abs(wire.moving.a.y+dy-wire.fixed.a.y))
	}
	return cost
}

// denseSpatialConflict 职责：按单次密铺规则检查实际占位；使用：全场空间索引；边界：带段相交不直接禁止，但节点保留0.35米间距，机器及分拣器规则不缩小。
func denseSpatialConflict(a, c *packingShape) bool {
	if a.kind == "storage-roof" || c.kind == "storage-roof" {
		return storageRoofConflict(a, c)
	}
	if a.kind == "dense-monitor" || c.kind == "dense-monitor" {
		monitor, arm := a, c
		if monitor.kind != "dense-monitor" {
			monitor, arm = c, a
		}
		return arm.kind == "dense-monitor-arm" && monitor.box.SegmentDistanceSquared(arm.span.ends[0], arm.span.ends[1]) < .55*.55
	}
	if a.kind == "dense-monitor-arm" || c.kind == "dense-monitor-arm" {
		return false
	}
	if a.kind == "dense-node" || c.kind == "dense-node" {
		if a.kind != "dense-node" || c.kind != "dense-node" {
			return false
		}
		delta := a.span.ends[0].Sub(c.span.ends[0])
		return delta.Dot(delta) < .35*.35
	}
	if a.kind == "belt" && c.kind == "belt" {
		return false
	}
	return packingShapesConflict(a, c)
}

// denseSpatialContour 职责：提取当前姿态的真实轮廓并仅预留端口接线柱；使用：四向候选；边界：不为整条产线保留走廊或独占外包矩形。
func (b *builder) denseSpatialContour(ctx context.Context, unit denseSpatialUnit, turns int) (packingContour, error) {
	contour, err := b.connectedBlockShape(ctx, &transportRow{}, unit.entities)
	if err != nil {
		return contour, err
	}
	ordinarySpacing := b.policy != nil && (b.policy.density == densityStandard || compactProcessActive(ctx)) && !b.policy.nodePacking
	roofs, err := b.storageRoofContours(unit.entities)
	if err != nil {
		return contour, err
	}
	contour.shapes = append(contour.shapes, roofs...)
	world := func(p vector) placement.Vector {
		return placement.Vector{p.x * planarGridLength, p.z*1.3333333 + .4, p.y * planarGridLength}
	}
	if !ordinarySpacing {
		for _, entity := range unit.entities {
			if !surfaceIsBelt(entity.record.ItemID) {
				continue
			}
			point := world(entity.a)
			contour.shapes = append(contour.shapes, packingShape{kind: "dense-node", span: surfaceBeltSpan{ends: [2]placement.Vector{point, point}}, low: point.Sub(placement.Vector{.35, .35, .35}), high: point.Add(placement.Vector{.35, .35, .35})})
		}
	}
	if !ordinarySpacing && b.setting.EnableFlowMonitor {
		catalog, err := placement.LoadCatalog()
		if err != nil {
			return contour, err
		}
		encoding := newPlanarRuleEncoding()
		for _, entity := range unit.entities {
			if entity.record.ItemID == 2030 {
				shapes, err := catalog.Shapes(entity.record.ItemID, entity.record.ModelIndex)
				if err != nil {
					return contour, err
				}
				origin := world(entity.a)
				origin[1] -= .2
				for _, shape := range shapes {
					box, err := encoding.colliderBox(vector{origin[0], origin[1], origin[2]}, entity.record.Yaw, shape)
					if err != nil {
						return contour, err
					}
					contour.shapes = append(contour.shapes, boxPackingShape("dense-monitor", box))
				}
			} else if entity.record.ItemID >= 2011 && entity.record.ItemID <= 2014 {
				first, second := world(entity.a), world(entity.b)
				first[1] -= .2
				second[1] -= .2
				shape := beltPackingShape(first, second)
				shape.kind = "dense-monitor-arm"
				shape.low = shape.low.Sub(placement.Vector{.32, .32, .32})
				shape.high = shape.high.Add(placement.Vector{.32, .32, .32})
				contour.shapes = append(contour.shapes, shape)
			}
		}
	}
	if unit.row != nil {
		ports := unit.row.allInputEndpoints()
		for _, route := range unit.row.outputs {
			if unit.row.nativeRatio && route.start == nil {
				// 分流门在机器轨合排之后装配，叶出口由门的真实轮廓登记。
				continue
			}
			if buffer := unit.row.buffers[route.edge.ItemID]; buffer != nil && buffer.detached {
				ports = append(ports, buffer.source)
				continue
			}
			if route.to != nil || unit.row.buffers[route.edge.ItemID] != nil {
				ports = append(ports, route.start)
			}
		}
		for _, recycle := range unit.row.recycles {
			ports = append(ports, recycle.route.start, recycle.route.end)
		}
		offset := denseRotateVector(vector{x: -1}, turns)
		for _, port := range ports {
			point := world(vector{port.a.x + offset.x, port.a.y + offset.y, 0})
			box := placement.Box{Center: point.Add(placement.Vector{0, transportMaxHeight * 1.3333333 / 2, 0}), HalfSize: placement.Vector{.31, transportMaxHeight*1.3333333/2 + .3, .31}, Axes: [3]placement.Vector{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}}
			shape := boxPackingShape("port", box)
			shape.gridPort = true
			contour.shapes = append(contour.shapes, shape)
		}
	}
	if unit.bent {
		ports, err := b.denseBentPortShapes(ctx, unit, turns)
		if err != nil {
			return contour, err
		}
		contour.shapes = append(contour.shapes, ports...)
	}
	for _, port := range unit.ports {
		direction := port.outward()
		// 仅保留真实向外半格，跨高度路径由portal及普通带段避碰共同判定。
		a := world(port.head.a)
		c := world(vector{port.head.a.x + direction.x*.5, port.head.a.y + direction.y*.5, port.head.a.z})
		contour.shapes = append(contour.shapes, beltPackingShape(a, c))
		if unit.buffer != nil || b.policy != nil && b.policy.logistics.mallCells && len(b.machineLines) > 24 {
			// 缓存紧邻主带但仍需一个真实出口升降柱，避免填洞把其唯一出路封在其他箱罐之间。
			point := world(vector{port.head.a.x + direction.x, port.head.a.y + direction.y, 0})
			box := placement.Box{Center: point.Add(placement.Vector{0, transportMaxHeight * 1.3333333 / 2, 0}), HalfSize: placement.Vector{.31, transportMaxHeight*1.3333333/2 + .3, .31}, Axes: [3]placement.Vector{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}}
			shape := boxPackingShape("port", box)
			shape.gridPort = true
			contour.shapes = append(contour.shapes, shape)
		}
	}
	if field, ok := largeDistributorAssembly(ctx); ok && !field.Compact {
		contour = largeDistributorContour(contour, b.policy.density == densityStandard)
	}
	priority := func(kind string) int {
		switch kind {
		case "static":
			return 0
		case "inserter":
			return 1
		case "port":
			return 2
		case "dense-node":
			return 3
		default:
			return 4
		}
	}
	sort.SliceStable(contour.shapes, func(i, j int) bool { return priority(contour.shapes[i].kind) < priority(contour.shapes[j].kind) })
	return contour, nil
}

// placeDenseSpatialUnits 职责：全场搜索实体交错位置和四向姿态；使用：普通与密铺模式共同空间装配；边界：候选的密度规则独立于搜索范围，最终几何仍须通过完整校验。
func (b *builder) placeDenseSpatialUnits(ctx context.Context, units []denseSpatialUnit, heightLimit float64) error {
	restore := preserveIndependentStationPacking(ctx, units)
	stationBlocked, err := b.packDenseSpatialUnits(ctx, units, heightLimit, false)
	if err != nil {
		if restore == nil {
			return err
		}
		restore()
		if !stationBlocked {
			return err
		}
		if _, retryErr := b.packDenseSpatialUnits(ctx, units, heightLimit, true); retryErr != nil {
			restore()
			return retryErr
		}
	}
	if b.logistics != nil {
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "dense-global-occupancy", Status: "passed", Message: "使用全场实体轮廓与四向姿态搜索，取消产线矩形独占和固定行列间隔；局部空隙可交错利用，全部跨线运输仍需统一布线与最终检查"})
	}
	return nil
}

// packDenseSpatialUnits 职责：执行一轮全场几何落位；使用：默认装箱及独立塔经向净距重试；边界：仅后续独立塔无可用落点时请求重试。
func (b *builder) packDenseSpatialUnits(ctx context.Context, units []denseSpatialUnit, heightLimit float64, extendStationLongitude bool) (stationBlocked bool, err error) {
	if len(units) == 0 {
		return false, nil
	}
	heightLimit = denseLatitudeHeightLimit(ctx, heightLimit)
	if math.IsInf(heightLimit, 1) {
		// 普通平面请求以无限高表示不分栏；轮廓搜索必须先转换为有限格数，否则转int会把可搜索行压成零。
		area := 0.
		for _, unit := range units {
			low, high := bounds(unit.entities)
			area += (math.Ceil(high.x-low.x) + 1) * (math.Ceil(high.y-low.y) + 1)
		}
		heightLimit = math.Max(16, math.Ceil(math.Sqrt(area)*1.25))
	}
	widthLimit := heightLimit
	strictHeight := b.denseLatitudeSpan > 0
	zone, _ := ctx.Value(densityLatitudeKey{}).(string)
	selection, selected := densityLatitudeSelectionFor(zone)
	polarRoot, _ := ctx.Value(densityPolarRootKey{}).(bool)
	// 原生球面只固定纬向预算，经向另按实体占地估算；不能把较宽纬带误限成等宽正方形。
	strictHeight = strictHeight || polarRoot || selected
	// 显式选区只限制纬向容量，经向预算按实体总占地估算；这个几何事实与普通/密铺无关。
	if selected && selection.tier >= 3 && (b.policy == nil || b.policy.density == densityDense) {
		strictHeight = true
		// 直连原料入口和配送边界需要更多纬向接线余量；避免较宽核心挤掉内部直连而退回逐物料配送。
		if b.policy != nil && b.policy.mode <= 2 && !polarRoot {
			heightLimit = math.Min(heightLimit, 17)
		}
	}
	if strictHeight {
		if b.denseLatitudeSpan > 0 {
			heightLimit = math.Min(heightLimit, b.denseLatitudeSpan)
		}
		area, maximumWidth := 0., 0.
		for _, unit := range units {
			low, high := bounds(unit.entities)
			w, h := math.Ceil(high.x)-math.Floor(low.x)+1, math.Ceil(high.y)-math.Floor(low.y)+1
			area += w * h
			maximumWidth = math.Max(maximumWidth, math.Max(w, h))
		}
		// 经向只给搜索预算，实际候选仍按真实包络和线路评分；不能让纬向预算同时封死合法长矩形。
		widthLimit = math.Max(widthLimit, math.Max(maximumWidth, math.Ceil(area/math.Max(1, heightLimit)*1.25)))
	}
	options := productionPackingOptions(ctx)
	netOrder := options.GroupConnectedUnits
	ordered := append([]denseSpatialUnit(nil), units...)
	var production *productionPlacement
	if compactProductionLayout(ctx) {
		var err error
		production, err = b.prepareProductionPlacement(ctx, ordered)
		if err != nil {
			return false, err
		}
	}
	if production == nil && b.denseSpatialOrder%2 == 0 {
		sort.SliceStable(ordered, func(i, j int) bool {
			a, c := bounds(ordered[i].entities)
			d, e := bounds(ordered[j].entities)
			return (c.x-a.x)*(c.y-a.y) > (e.x-d.x)*(e.y-d.y)
		})
	}
	packing := &packingIndex{dense: b.policy == nil || b.policy.density == densityDense && !compactProcessActive(ctx) || b.policy.nodePacking, cells: map[[3]int][]int{}}
	// 生产主体作为坐标起点。后续真实接头可从西侧接入，整体落定后再恢复非负平面坐标。
	west, south := 0., 0.
	placedEntities := map[*placed]bool{}
	placedStations := []*placed{}
	scorePacking := b.policy.shape.packingCost
	if extendStationLongitude {
		// 重试以少占地为先，接线距离仍用于同面积裁决，物理比例由原终检确认。
		scorePacking = func(area, _, _ float64) float64 { return area }
	}
	for number, unit := range ordered {
		stationClearance := 0
		if extendStationLongitude {
			stationClearance = stationPackingLongitudeExtra(unit, placedStations)
		}
		var wires []denseSpatialWire
		if production != nil {
			wires = production.placedWires(number, placedEntities)
		} else {
			wires = b.denseSpatialUnitWires(unit, placedEntities)
		}
		bestArea, bestWire, bestAspect := math.Inf(1), math.Inf(1), math.Inf(1)
		bestScore := math.Inf(1)
		bestX, bestY, bestTurns := 0., 0., -1
		bestWest, bestSouth := west, south
		bestHigh := vector{}
		var bestContour packingContour
		for turns := 0; turns < 4; turns++ {
			var body productionPlacementBounds
			if production != nil {
				body = production.bodyBounds(unit)
			}
			contour, err := b.denseSpatialContour(ctx, unit, turns)
			if err != nil {
				rotatePlacedQuarter(unit.entities, 4-turns)
				return false, err
			}
			low, high := bounds(unit.entities)
			width, height := math.Ceil(high.x)-math.Floor(low.x)+1, math.Ceil(high.y)-math.Floor(low.y)+1
			// 极区单元沿纬线展开，避免纵向长列的统一格距补偿把赤道侧长臂拉出实际范围。
			if polarRoot && height > width {
				rotatePlacedQuarter(unit.entities, 1)
				continue
			}
			if strictHeight && height > heightLimit+1e-6 {
				rotatePlacedQuarter(unit.entities, 1)
				continue
			}
			maxX, maxY := int(math.Ceil(packing.high.x)+1), max(0, int(math.Max(heightLimit, height)-height))
			minX, minY := 0, 0
			if production != nil {
				minX = int(math.Floor(west - width))
			}
			if netOrder {
				// 从生产网络的中心向四侧铺开。只枚举合并后仍处于同一纬向预算内的原点。
				minY = int(math.Ceil(max(south-height, packing.high.y-heightLimit)))
				maxY = int(math.Floor(min(packing.high.y+1, south+heightLimit-height)))
			}
			maxWidth := math.Max(widthLimit, math.Max(packing.high.x-west, width))
			if stationClearance > 0 {
				maxX += stationClearance
				maxWidth = math.Max(maxWidth, float64(maxX)+width-west)
			}
			if !packing.ready {
				minX, maxX, minY, maxY = 0, 0, 0, 0
			}
			if minY > maxY {
				rotatePlacedQuarter(unit.entities, 1)
				continue
			}
			attempts := 0
			budget := b.policy.search.PackingAttempts
			totalColumns := maxX - minX + 1
			columns := totalColumns
			rows := maxY - minY + 1
			forbidden := packing.forbiddenPackingOrigins(ctx, contour, low, minX, maxX, minY, maxY)
			if columns > budget/rows {
				// 大厂仍保留同一搜索预算，但覆盖完整纬向范围；不能把预算全部耗在前几行。
				columns = max(2, budget/rows)
			}
			for y := minY; y <= maxY && attempts < budget; y++ {
				for column := 0; column < columns && attempts < budget; column++ {
					x := minX + column
					if columns < totalColumns {
						x = minX + column*(maxX-minX)/(columns-1)
					}
					attempts++
					if err := b.checkGeneration("全场实体密铺位置搜索"); err != nil {
						rotatePlacedQuarter(unit.entities, 4-turns)
						return false, err
					}
					if forbidden.blocks(x, y) {
						continue
					}
					dx, dy := float64(x)-math.Floor(low.x), float64(y)-math.Floor(low.y)
					xHigh, yHigh := math.Max(packing.high.x, float64(x)+width), math.Max(packing.high.y, float64(y)+height)
					xLow := math.Min(west, float64(x))
					layoutWidth := xHigh - xLow
					if layoutWidth > maxWidth {
						continue
					}
					yLow := min(south, float64(y))
					layoutHeight := yHigh - yLow
					area := layoutWidth * layoutHeight
					wire := denseSpatialWireCost(wires, dx, dy)
					aspect := math.Max(layoutWidth, layoutHeight) / math.Max(1, math.Min(layoutWidth, layoutHeight))
					weightedWire := 0.
					if b.denseSpatialOrder >= 2 {
						weightedWire = wire
					}
					score := scorePacking(area, aspect, weightedWire)
					if production != nil {
						score = production.score(number, body, dx, dy, xLow, area, aspect, wire, b.policy.shape)
					}
					if score > bestScore || score == bestScore && (area > bestArea || area == bestArea && (wire > bestWire || wire == bestWire && aspect >= bestAspect)) {
						continue
					}
					if !stationPlacementClear(unit.entities, placedStations, vector{x: dx, y: dy}) || !packing.fits(ctx, contour, dx, dy) {
						continue
					}
					bestArea, bestWire, bestAspect = area, wire, aspect
					bestScore = score
					bestX, bestY, bestTurns = dx, dy, turns
					bestWest, bestSouth = xLow, yLow
					bestHigh, bestContour = vector{xHigh, yHigh, 0}, contour
				}
			}
			rotatePlacedQuarter(unit.entities, 1)
		}
		if bestTurns < 0 {
			low, high := bounds(unit.entities)
			stationBlocked := !extendStationLongitude && stationPackingLongitudeExtra(unit, placedStations) > 0
			return stationBlocked, &blueprint.Error{Code: "GEN_E_DENSITY_LAYOUT", Message: fmt.Sprintf("全场密铺在本次空间预算内未找到可接线的实体位置（单元%d/%d，实体%d，宽高%.2f/%.2f，预算%.2f/%.2f）", number+1, len(ordered), len(unit.entities), high.x-low.x+1, high.y-low.y+1, widthLimit, heightLimit)}
		}
		if b.denseRefine && packing.ready {
			rotatePlacedQuarter(unit.entities, bestTurns)
			var body productionPlacementBounds
			if production != nil {
				body = production.bodyBounds(unit)
			}
			low, high := bounds(unit.entities)
			baseX, baseY := bestX, bestY
			for iy := -4; iy <= 4; iy++ {
				for ix := -4; ix <= 4; ix++ {
					if err := b.checkGeneration("密铺四分之一格微调"); err != nil {
						return false, err
					}
					dx, dy := baseX+float64(ix)/4, baseY+float64(iy)/4
					if !netOrder && low.y+dy < 0 || (production == nil && low.x+dx < 0) {
						continue
					}
					xHigh, yHigh := math.Max(packing.high.x, math.Ceil(high.x)+dx+1), math.Max(packing.high.y, math.Ceil(high.y)+dy+1)
					xLow := west
					if production != nil {
						xLow = math.Min(west, math.Floor(low.x)+dx)
					}
					layoutWidth := xHigh - xLow
					yLow := south
					if netOrder {
						yLow = min(south, math.Floor(low.y)+dy)
					}
					layoutHeight := yHigh - yLow
					if layoutHeight > math.Max(heightLimit, packing.high.y-south) || layoutWidth > math.Max(widthLimit, packing.high.x-west) {
						continue
					}
					area := layoutWidth * layoutHeight
					aspect := math.Max(layoutWidth, layoutHeight) / math.Max(1, math.Min(layoutWidth, layoutHeight))
					wire := denseSpatialWireCost(wires, dx, dy)
					weightedWire := 0.
					if b.denseSpatialOrder >= 2 {
						weightedWire = wire
					}
					score := scorePacking(area, aspect, weightedWire)
					if production != nil {
						score = production.score(number, body, dx, dy, xLow, area, aspect, wire, b.policy.shape)
					}
					if score > bestScore || score == bestScore && (area > bestArea || area == bestArea && wire >= bestWire) {
						continue
					}
					if !stationPlacementClear(unit.entities, placedStations, vector{x: dx, y: dy}) || !packing.fits(ctx, bestContour, dx, dy) {
						continue
					}
					bestArea, bestWire, bestAspect, bestScore = area, wire, aspect, score
					bestWest, bestSouth = xLow, yLow
					bestX, bestY, bestHigh = dx, dy, vector{xHigh, yHigh, 0}
				}
			}
			rotatePlacedQuarter(unit.entities, 4-bestTurns)
		}
		rotatePlacedQuarter(unit.entities, bestTurns)
		shift(unit.entities, bestX, bestY, 0)
		if production != nil {
			production.body = production.body.union(production.bodyBounds(unit), 0, 0)
		}
		for _, entity := range unit.entities {
			placedEntities[entity] = true
			if surfaceIsStation(entity.record.ItemID) {
				placedStations = append(placedStations, entity)
			}
		}
		for _, row := range unit.transportRows() {
			row.quarterTurns = (row.quarterTurns + bestTurns) % 4
		}
		packing.register(bestContour, bestX, bestY)
		packing.high, packing.ready = bestHigh, true
		west, south = bestWest, bestSouth
		reportProgress(ctx, "dense-placement", "正在按真实占位交错排布生产设备", number+1, len(ordered))
	}
	if production != nil && (west < 0 || south < 0) {
		dx, dy := -math.Floor(west), -math.Floor(south)
		for _, entity := range b.all {
			if placedEntities[entity] {
				shift([]*placed{entity}, dx, dy, 0)
			}
		}
	}
	if enabled, _ := ctx.Value(denseSpatialCompactKey{}).(bool); enabled {
		if err := b.compactDenseSpatialUnits(ctx, ordered, heightLimit); err != nil {
			return false, err
		}
	}
	return false, nil
}
