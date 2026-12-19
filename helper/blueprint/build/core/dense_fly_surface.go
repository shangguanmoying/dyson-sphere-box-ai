package build

// 文件职责：组织配送极区窗口与接线顺序，预检固定设施的单带容量。
// 使用：原生窗口枚举或配送设施落位后。边界：正式编码仍校验完整实体和所有连接。

import (
	"context"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/helper/blueprint"
)

// prioritizeFlyPolarEdgeWindow 职责：用机器、缓存及配送边界估计朝极点一侧的窗口行数。
// 使用：密铺配送小厂的非扩带枚举。边界：只前移能覆盖估算的最短已配置窗口，保留其它窗口及原朝向。
func prioritizeFlyPolarEdgeWindow(input *PreparedInput, selection densityLatitudeSelection, extents []int) {
	req := input.request
	poleward := selection.hemisphere < 0 && selection.position == "south" ||
		selection.hemisphere > 0 && selection.position == "north"
	if req.Mode != 2 || req.Density != densityDense || selection.tier != 5 || !poleward || input.graph == nil || len(extents) < 2 {
		return
	}
	inbound, outbound := map[int]struct{}{}, map[int]struct{}{}
	for _, edge := range input.graph.Edges {
		switch edge.FlowKind {
		case "external-input":
			inbound[edge.ItemID] = struct{}{}
		case "target-output", "leftover":
			outbound[edge.ItemID] = struct{}{}
		}
	}
	// 每种物品按供需方向各估一个占地模块。真实箱数仍由带宽、箱臂和批次决定。
	workload := max(req.Plan.MachineCount, input.nativeWorkload) + len(inbound) + len(outbound)
	ideal := denseAdjacentIdealRows(workload)
	preferred := -1
	for i, rows := range extents {
		if rows >= ideal && (preferred < 0 || rows < extents[preferred]) {
			preferred = i
		}
	}
	if preferred > 0 {
		rows := extents[preferred]
		copy(extents[1:preferred+1], extents[:preferred])
		extents[0] = rows
	}
}

// routeFlyBlackbox 职责：在密铺原生极区优先连接短接驳；使用：边界和机器端点均已落位的配送黑盒。
// 边界：顺序取自实际球面距离，仍由同一寻路器提交全部规范份额，并执行完整终检。
func (b *builder) routeFlyBlackbox(ctx context.Context, req Request) error {
	compactFly := productionPackingOptions(ctx).CompactFlyCells
	if compactFly && req.Density == densityStandard {
		// 普通厂先保留已经成功的合流和入口顺序，短带只替换后加独占路段。
		return b.routeTransport(ctx)
	}
	if b.denseFlyBlackbox != nil && b.denseFlyBlackbox.placedSupplyCells {
		// 本地阶段已经使用当前器件朝向完成匹配，不能再按无方向距离改派剩余箱口。
		declared := productionPackingOptions(ctx)
		declared.MatchInputs = false
		ctx = declared.apply(ctx)
		if declared.GridWidth > 0 && declared.GridHeight > 0 {
			low, _ := bounds(b.all)
			x, y := int(math.Floor(low.x)), int(math.Floor(low.y))
			ctx = context.WithValue(ctx, machineDirectPackingKey{}, machineDirectPacking{
				envelope: [4]int{x, y, x + declared.GridWidth - 1, y + declared.GridHeight - 1},
			})
		}
	}
	if b.denseFlyBlackbox != nil && b.denseFlyBlackbox.localSupplyCells && req.Density == densityStandard {
		// 局部单元已接通独占外供，其余真实物流采用原路由的距离策略。
		return b.routeTransportWithStrategy(ctx, nil, false)
	}
	routes := b.transportRoutingRoutes()
	if compactFly {
		// 已近接的缓存进带仍由公共收尾核验，不再次占用路由器。
		routes = slices.DeleteFunc(routes, func(r *transportRoute) bool { return r.placedJoin })
	}
	zone := ""
	if req.SurfaceLayout != nil {
		zone = req.SurfaceLayout.LatitudeZone
	}
	selection, _ := densityLatitudeSelectionFor(zone)
	if req.Density != densityDense || b.polarFrame == nil || selection.tier != 5 {
		return b.routeTransportRoutes(ctx, nil, !compactFly && b.busFabric == nil, routes)
	}
	reportProgress(ctx, "routing-inputs", "正在准备全图物流边界入口", 0, len(routes))
	lengths := make(map[*transportRoute]float64, len(routes))
	for _, route := range routes {
		source := route.transportSource()
		if source != nil && route.end != nil {
			delta := b.polarFrame.world(source.a, 0).Sub(b.polarFrame.world(route.end.a, 0))
			lengths[route] = delta.Dot(delta)
		}
	}
	sort.SliceStable(routes, func(i, j int) bool { return lengths[routes[i]] < lengths[routes[j]] })
	return b.routeTransportRoutes(ctx, nil, !compactFly && b.busFabric == nil, routes)
}

// preflightFlySingleBand 职责：及早拒绝固定设施已超出所选极区的候选；使用：密铺单带装配完成而全场尚未接线时。
// 边界：忽略可能删减的带尾和臂端点，逐个允许的整图高度计算最小宽度；原生窗口另有自己的占位和终检。
func (b *builder) preflightFlySingleBand(req Request) error {
	layout := req.SurfaceLayout
	if req.Density != densityDense || layout == nil || layout.polarRoot {
		return nil
	}
	selection, ok := densityLatitudeSelectionFor(layout.LatitudeZone)
	if !ok || selection.tier != 5 {
		return nil
	}
	band, label, err := densityLayoutBand(layout)
	if err != nil {
		return err
	}
	lowX, lowY, highX, highY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, entity := range b.all {
		item := entity.record.ItemID
		if item == 2101 || item == 2107 || entity.record.RecipeID > 0 {
			lowX, lowY = math.Min(lowX, entity.a.x), math.Min(lowY, entity.a.y)
			highX, highY = math.Max(highX, entity.a.x), math.Max(highY, entity.a.y)
		}
	}
	if math.IsInf(lowX, 1) {
		return nil
	}
	for height := int(math.Ceil(highY-lowY)) + 1; height <= band.high-band.low+1; height++ {
		anchors := surfaceLayoutAnchorCandidates(layout, 1, height)
		if len(anchors) == 0 {
			continue
		}
		first := anchors[0]
		pole := math.Max(math.Abs(float64(first)), math.Abs(float64(first+height-1)))
		scale := float64(longitudeSegmentCount(first, layout.GridSegment)) / 200 / math.Cos(pole*math.Pi/500)
		span := (highX - lowX) * scale
		if span >= float64(layout.GridSegment)*5 {
			continue
		}
		// 舍入保守向下；即使完整图接线后恰好贴整数边界也保留候选。
		width := int(math.Floor(span)) + 1
		if len(surfaceLayoutAnchorCandidates(layout, width, height)) > 0 {
			return nil
		}
	}
	return &blueprint.Error{Code: "GEN_E_SURFACE_CAPACITY", Message: label + "无法容纳接线前已固定的配送设施与制造设备"}
}
