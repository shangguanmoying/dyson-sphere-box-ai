package build

import (
	"context"
	"math"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/helper/blueprint/build/shared/stationlayout"
)

// productionStationsKind 是按配方分配就地供需塔的布局候选，每个单元先独立接线，再以刚体落到许可纬带。
const productionStationsKind = "production-stations"

// assembleProductionStations 按塔的十二个真实带口切分同配方的容量行。沿用共用库存、路由和端口验证，
// 各单元之间只通过同一星球的实际供需塔交换物料，完整流图在编码前重新核对。
func (b *builder) assembleProductionStations(ctx context.Context, input *PreparedInput, config contract.StationConfig, spec StationCandidateSpec) error {
	req := input.request
	if b.setting.EnableIntermediateBuffer || len(req.Plan.Leftovers) > 0 || len(req.productions) < 2 ||
		req.SurfaceLayout != nil && req.SurfaceLayout.polarRoot || needsByproductPriority(req.Plan, b.flowGraph, input.dataset) {
		return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "独立工序塔需要可独立落位的生产模块"}
	}
	recycle, err := denseBlackboxHasMachineRecycle(req.productions, input.dataset)
	if err != nil {
		return err
	}
	if recycle {
		return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "工序塔未覆盖本地回流优先网络"}
	}
	prepared, err := prepareStationLayoutInput(ctx, req, input.dataset, b.setting, b.flowGraph)
	if err != nil {
		return err
	}
	if stackFieldsEnabled(ctx) && !prepareStackFieldRows(ctx, &prepared, req.productions, req.Setting) {
		return stackFieldError("在成品单层带限制下没有可压缩的进料分行")
	}
	plan, err := stationlayout.PlanField(ctx, prepared, config)
	if err != nil {
		return err
	}
	if err := stationlayout.Validate(ctx, prepared, plan, config); err != nil {
		return err
	}
	b.denseSpatial = true
	rows, routes, err := b.assembleDenseStationRows(ctx, prepared, req.productions, plan, config, spec.MaxSpan, false)
	if err != nil {
		return err
	}
	if b.policy.colliderBanks {
		formed := 0
		for _, row := range rows {
			if row.line.info.MachineID != 2310 {
				continue
			}
			if !row.line.shortAxisRack || len(row.line.inputs) != 3 || len(row.line.outputs) != 1 {
				return colliderBankError("分行未取得四条独立轨")
			}
			formed += len(row.line.machines)
		}
		if formed == 0 {
			return colliderBankError("没有实体对撞机容量行")
		}
	}
	units := make([]denseSpatialUnit, 0, len(rows))
	// 产线记录已完整登记在 machineLines，存活实体按模块重新排列，全部引用继续指向原对象。
	b.all, b.machineLines = nil, nil
	b.coaterLinks = make(map[int][]*placed)
	type moduleKey struct {
		owner  int
		counts [12]int
	}
	var lastKey moduleKey
	var lastModule *finalizationEvidence
	area, short := 0., 0.
	for begin := 0; begin < len(rows); {
		if err := ctx.Err(); err != nil {
			return err
		}
		last := begin + 1
		ports := len(rows[begin].routes)
		owner := rows[begin].line.machines[0].owner
		for last < len(rows) && rows[last].line.machines[0].owner == owner && ports+len(rows[last].routes) <= 12 {
			ports += len(rows[last].routes)
			last++
		}
		key := moduleKey{owner: owner}
		for i, row := range rows[begin:last] {
			key.counts[i] = len(row.line.machines)
		}
		var module *builder
		if lastModule != nil && key == lastKey {
			// 同一配方、容量组及策略下的局部端口和带路相同。每个实例重新绑定整张实体关系图。
			module = lastModule.validationView(newFinalizationCloner())
		} else {
			module, err = b.buildProductionStationBlock(ctx, rows[begin:last], routes, config)
			if err != nil {
				return err
			}
			lastKey = key
			lastModule = captureFinalizationEvidence(&builder{all: module.all, machineLines: module.machineLines, stationLinks: module.stationLinks, stationLeftovers: module.stationLeftovers}, newFinalizationCloner())
		}
		b.machineLines = append(b.machineLines, module.machineLines...)
		b.stationLinks = append(b.stationLinks, module.stationLinks...)
		b.stationLeftovers = append(b.stationLeftovers, module.stationLeftovers...)
		for _, l := range module.machineLines {
			if l.coaterInput != nil {
				item := productionSprayItem(l.info)
				b.coaterLinks[item] = append(b.coaterLinks[item], l.coaterInput)
			}
		}
		block := denseSpatialUnit{entities: module.all}
		lo, hi := bounds(block.entities)
		width, height := math.Ceil(hi.x)-math.Floor(lo.x)+1, math.Ceil(hi.y)-math.Floor(lo.y)+1
		area += (width + 2) * (height + 2)
		short = math.Max(short, math.Min(width, height))
		units = append(units, block)
		b.all = append(b.all, block.entities...)
		begin = last
	}
	if stackFieldsEnabled(ctx) && !hasStackFieldLink(b.stationLinks) {
		return stackFieldError("局部跨距限制后没有减掉进料层级的真实塔口")
	}
	if len(units) == 0 {
		return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "工序塔缺少可放置的真实产线"}
	}
	height := math.Max(short+2, math.Ceil(math.Sqrt(area)*1.15))
	if stackFieldColumns(ctx) || colliderBankSide(ctx) || colliderCorridorStyle(ctx) == 3 {
		// 同侧纵列使用现有纬带允许的更多高度，减少把相同宽模块铺成长条。
		height = math.Max(height, math.Ceil(math.Sqrt(area)*1.55))
	}
	if err := b.packProductionStations(ctx, units, height); err != nil {
		return err
	}
	b.zones = make([]Zone, 0, len(plan.Zones))
	for _, zone := range plan.Zones {
		b.zones = append(b.zones, zoneFromLayout(zone.Zone))
	}
	if req.SurfaceLayout != nil {
		return b.completeConnectedSurfacePower(ctx, req)
	}
	if err := b.completeBoundaryFlowMonitors(ctx, req.Mode); err != nil {
		return err
	}
	return b.completeConnectedPower(ctx)
}

// buildProductionStationBlock 仅在本模块的真实占位上搜索短带，保留每行的机型、配方、容量和全厂生产归属。
func (b *builder) buildProductionStationBlock(ctx context.Context, group []*denseStationRow, allRoutes []denseStationRoute, config contract.StationConfig) (*builder, error) {
	local, err := b.newCandidateBuilder()
	if err != nil {
		return nil, err
	}
	local.generationCtx, local.flowGraph = ctx, b.flowGraph
	local.denseSpatial, local.warperStock = true, b.warperStock
	local.logistics = newLogisticsSummary(*b.flowGraph, b.setting)
	rows := make([]*denseStationRow, 0, len(group))
	var routes []denseStationRoute
	for _, original := range group {
		row := *original
		row.routes = make([]int, 0, len(original.routes))
		for _, id := range original.routes {
			route := allRoutes[id]
			route.row = &row
			row.routes = append(row.routes, len(routes))
			routes = append(routes, route)
		}
		rows = append(rows, &row)
		local.all = append(local.all, row.entities...)
		local.machineLines = append(local.machineLines, row.line)
	}
	towers, err := planDenseStationTowers(ctx, rows, routes, stationInventory{config.ItemSlots, b.warperStock})
	if err != nil {
		return nil, err
	}
	if len(towers) == 1 {
		if err := local.placeProductionStationRows(ctx, rows, towers, config); err != nil {
			return nil, err
		}
	} else if err := local.placeDenseStationField(ctx, rows, routes, towers, config, StationFieldPacking{}); err != nil {
		return nil, err
	}
	if colliderCorridorStyle(ctx) != 0 {
		for _, tower := range towers {
			tower.tower.record.Parameters[328] = 1 // 本候选显式锁定单件，科技进度也不增加包内数量。
		}
	}
	if err := local.connectDenseStationField(ctx, rows, routes, towers, config); err != nil {
		return nil, err
	}
	return local, nil
}

// placeProductionStationRows 把单塔的同配方产线排在塔两侧，原料和出货头都朝向塔。
// 行间留出实际带路，逐组核对塔体、机器、分拣器和端口净空，无需在大厂全图扫描落点。
func (b *builder) placeProductionStationRows(ctx context.Context, rows []*denseStationRow, towers []denseStationTower, config contract.StationConfig) error {
	type bankRow struct {
		lo, hi vector
		height float64
		side   int
	}
	frames := make([]bankRow, len(rows))
	heights := [2]float64{}
	for i, row := range rows {
		side := 0
		if !stackFieldColumns(ctx) && !colliderBankSide(ctx) && heights[1] < heights[0] {
			side = 1
		}
		if side == 1 {
			rotatePlacedQuarter(row.entities, 2)
			row.turns = 2
		}
		lo, hi := bounds(row.entities)
		h := math.Ceil(hi.y) - math.Floor(lo.y) + 1
		frames[i] = bankRow{lo, hi, h, side}
		heights[side] += h + 2
	}
	b.owner = -1
	tower := b.createStation(vector{}, towers[0].items, config)
	towers[0].tower = tower
	for slot := 0; slot < 12; slot++ {
		tower.record.Parameters[192+slot*4], tower.record.Parameters[193+slot*4] = 0, 0
	}
	packing := &packingIndex{dense: b.policy.density == densityDense, cells: map[[3]int][]int{}}
	guard, err := b.denseStationTowerContour(ctx, tower)
	if err != nil {
		return err
	}
	packing.register(guard, 0, 0)
	next := [2]float64{-math.Floor((heights[0] - 2) / 2), -math.Floor((heights[1] - 2) / 2)}
	for i, row := range rows {
		f := frames[i]
		contour, err := b.denseSpatialContour(ctx, denseSpatialUnit{entities: row.entities}, row.turns)
		if err != nil {
			return err
		}
		y := next[f.side] - math.Floor(f.lo.y)
		next[f.side] += f.height + 2
		placedRow := false
		minimumSetback := 6.
		if stackFieldColumns(ctx) {
			minimumSetback = 4
		}
		for setback := minimumSetback; setback <= 14; setback++ {
			x := setback - math.Floor(f.lo.x)
			if f.side == 1 {
				x = -setback - math.Ceil(f.hi.x)
			}
			if !packing.fits(ctx, contour, x, y) {
				continue
			}
			shift(row.entities, x, y, 0)
			packing.register(contour, x, y)
			placedRow = true
			break
		}
		if !placedRow {
			return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "独立工序塔两侧没有满足净空的产线位置"}
		}
	}
	// 现有塔路由以非负本地格建立网格预算，平移整个已装配单元保留端口和实体引用。
	lo, _ := bounds(b.all)
	shift(b.all, -math.Floor(lo.x), -math.Floor(lo.y), 0)
	return nil
}
