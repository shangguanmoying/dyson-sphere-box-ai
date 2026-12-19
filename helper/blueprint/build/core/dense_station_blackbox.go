package build

// 文件职责：构造内部直连、仅对外边界使用最少共享塔的真实黑盒候选。
// 使用：普通与超密度塔模式；边界：复用可信机器、分流、供剂、回流及最终逐边证明，几何规则由请求密度决定。

import (
	"context"
	"fmt"
	"math"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// assembleStationBlackbox 职责：按一个具名规格装配真实直连核心与对外物流塔；使用：普通和密铺共用单次求解；边界：不新建候选、不枚举、不终检或编码。
func (candidate *builder) assembleStationBlackbox(ctx context.Context, req Request, dataset *quant.Dataset, config contract.StationConfig, spec StationCandidateSpec) error {
	if spec.ProductionPacking.ProcessCells {
		if spec.Kind != "blackbox" || spec.Quadrants || spec.Street || spec.CasimirTracks || spec.WidebandRails ||
			spec.BranchChains || !processCellGraph(candidate.flowGraph) {
			return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "工序单元需要无专用回流或分区的通用塔黑盒"}
		}
		options := spec.ProductionPacking
		if req.Density == densityDense {
			// 密铺的多个工序单元可交错利用实体空隙，仍由真实物流端点引导整体落位。
			options.GroupConnectedUnits = true
			if plan, ok := stationBulkProcess(candidate.flowGraph, candidate.logistics.beltCapacity); ok {
				ctx = context.WithValue(ctx, stationBulkProcessKey{}, plan)
				ctx = context.WithValue(ctx, stationInputAssignmentKey{}, true)
				options.PairedRows = true
			}
		} else {
			// 普通候选先按实际主体摆两侧工序列，保留共用塔与外接带口的周边空间。
			options.ClusterRows, options.CompactPorts = true, true
			if options.StandardPairedRows {
				shape := compactStationProcessShapeFor(candidate.flowGraph, candidate.logistics.beltCapacity)
				ctx = context.WithValue(ctx, compactStationProcessKey{}, shape)
				options.GroupConnectedUnits = true
			}
		}
		ctx = options.apply(ctx)
		ctx = context.WithValue(ctx, stationProcessCellsKey{}, true)
		ctx = context.WithValue(ctx, denseMaterialNetworksKey{}, true)
		ctx = context.WithValue(ctx, denseStationSharedInputsKey{}, true)
		ctx = context.WithValue(ctx, denseStationSharedOutputsKey{}, true)
		ctx = context.WithValue(ctx, independentStationPlacementKey{}, true)
	}
	// 装配能力只在本步骤内按值复制，避免修改只读输入策略。
	if spec.CompactProcess {
		if !spec.TerminalSupplyShares {
			return terminalShareError("相向工序模块需要实际终端三路分流")
		}
		ctx = context.WithValue(ctx, compactProcessKey{}, true)
		ctx = context.WithValue(ctx, casimirSectionFitKey{}, true)
	}
	if spec.ShortenFreeBelts {
		ctx = context.WithValue(ctx, hubFreeBeltShortcutsKey{}, true)
	}
	short := shortProductionBelts(ctx) && spec.Kind == "blackbox" && !spec.Street && !spec.Quadrants
	if short {
		ctx = shortLogisticsContext(ctx)
		if req.Density == densityDense {
			ctx = WithNativeStationBackfill(ctx)
			if !spec.SharedOutputs && !spec.HubModules {
				ctx = context.WithValue(ctx, denseSpatialCompactKey{}, true)
				ctx = context.WithValue(ctx, denseShortPairedOutputsKey{}, true)
			}
		}
	}
	policy := *candidate.policy
	policy.lineAssembly = lineAssemblyCapabilities{reverseOutputRows: true, writeInputParameters: true, useLocalLinePower: true}
	policy.connectedRows = connectedRowsCapabilities{prepareConnectedSelfSpray: true}
	policy.logistics = logisticsFinalization{validateConnectedRoutes: true, validateSelfSprays: true, validateEdgeConservation: true}
	policy.records = recordStationBlackbox
	if spec.NativeOutputRatios || req.Density == densityDense && (spec.Kind == refineryFactoryKind || spec.Kind == refineryCellsKind || spec.Kind == priorityFactoryKind || spec.HubModules || spec.SprayStreets) {
		policy.groundRowGeometry = true
		if spec.HubModules || spec.SprayStreets {
			policy.sharedSupply = true
		}
		ctx = context.WithValue(ctx, denseGroundTracksKey{}, true)
		candidate.generationCtx = ctx
	}
	policy.sprayStreets = spec.SprayStreets || spec.HubProductionStreet
	policy.foldProductionRows = spec.FoldProductionRows || spec.CasimirLayout == casimirDirect
	if spec.SprayStreets {
		policy.neighborPacking = true
	}
	policy.branchChains = spec.BranchChains
	policy.contourPacking = spec.ContourPacking
	policy.halfOffsetRack = spec.HalfOffsetRack
	if spec.HubModules {
		policy.neighborPacking = true
		policy.logistics.reportSharedPath = true
	}
	if spec.ContourPacking {
		policy.neighborPacking = true
		policy.groundRowGeometry, policy.sharedSupply = true, true
	}
	if spec.BranchChains {
		policy.logistics.reportSharedPath = true
		policy.neighborPacking = true
	}
	if spec.WidebandRails {
		// 公开独立带分支仍用原策略。只有此规格允许同一非回流物料串供；
		// 回油和双源油继续受原独立轨和优先门约束。
		policy.separateBelts, policy.sharedSupply, policy.neighborPacking = false, true, true
		policy.logistics.reportSharedPath = true
	}
	if spec.CasimirTracks {
		policy.separateBelts, policy.sharedSupply, policy.neighborPacking = false, true, true
		policy.sprayStreets, policy.logistics.reportSharedPath = true, true
		candidate.setting.ChemicalOtherSpace = max(1, candidate.setting.ChemicalOtherSpace)
		candidate.directBoundaryAttach = candidate.attachDenseStationSprayExits
		candidate.directBoundaryCommit = candidate.commitDenseStationSprayNetwork
	}
	policy.connectedSurfaceAnchor = true
	candidate.policy = &policy
	candidate.denseSpatial, candidate.connectedCompactBelts, candidate.connectedGlobalPower = true, true, true
	candidate.denseSpatialOrder, candidate.denseMaxSpan, candidate.denseRefine = spec.Order, spec.MaxSpan, spec.Refine
	if short && req.Density == densityDense && !spec.HubModules && !spec.SharedOutputs {
		candidate.denseMaxSpan = shortLogisticsRowSpan(req.Plan.MachineCount, candidate.denseMaxSpan)
	}
	if spec.CompactProcess {
		candidate.denseSpatialOrder = 2
	}
	candidate.denseStreetCandidate, candidate.denseStreetRotation, candidate.denseStreetGroupLimit = spec.Street, spec.Rotation, spec.Groups
	candidate.denseLatitudeSpan = spec.LatitudeSpan
	policy.foundryCompactCore = usesFoundryCore(ctx)
	if spec.Quadrants {
		policy.groundRowGeometry = true
		ctx = context.WithValue(ctx, denseGroundTracksKey{}, true)
		candidate.generationCtx = ctx
		policy.sprayStreets = true
		policy.sharedSupply = false
		policy.neighborPacking = false
		ctx = context.WithValue(ctx, denseMaterialNetworksKey{}, false)
		candidate.directBoundaryAttach = candidate.attachDenseStationSprayExits
		candidate.directBoundaryCommit = candidate.commitDenseStationSprayNetwork
	}
	if spec.MaterialOrder {
		candidate.denseUnitOrder = func(ctx context.Context, units []denseSpatialUnit) ([]denseSpatialUnit, error) {
			return candidate.denseStationMaterialUnitOrder(ctx, units, spec.ConsumerFirst)
		}
		candidate.directBoundaryAttach = candidate.attachDenseStationSprayExits
		candidate.directBoundaryCommit = candidate.commitDenseStationSprayNetwork
	}
	if short && !spec.HubModules && !compactProductionLayout(ctx) && !compactProductionPorts(ctx) {
		attach := candidate.directBoundaryAttach
		candidate.directBoundaryAttach = func(units []denseSpatialUnit) ([]denseSpatialUnit, error) {
			var err error
			if attach != nil {
				units, err = attach(units)
				if err != nil {
					return nil, err
				}
			}
			return candidate.dockLogisticsBoundaries(ctx, units)
		}
	}

	candidate.directBoundaryUnits = func(ctx context.Context, rows []*transportRow) ([]denseSpatialUnit, error) {
		if plan, _ := ctx.Value(quadrantPlanKey{}).(*quadrantPlan); plan != nil {
			if active, reverse := foundationTracks(ctx); active {
				candidate.orderFoundationDose(plan, rows, reverse)
			} else if compactFoundryDose(ctx) {
				candidate.orderFoundryDose(plan, rows)
			} else {
				candidate.orderQuadrantSupply(plan, rows)
			}
			ctx = context.WithValue(ctx, quadrantOutputPairsKey{}, plan.quadrantRows(rows))
		}
		if plan, ok := ctx.Value(casimirTracksKey{}).(casimirTracksPlan); ok {
			regions, valid := casimirSupplyRegions(rows, plan.regions)
			if !valid {
				return nil, refineryPairError("供剂串接没有实际区域归属")
			}
			ctx = context.WithValue(ctx, casimirRowRegionsKey{}, regions)
			ctx = context.WithValue(ctx, denseStationSharedOutputsKey{}, true)
		}
		if spec.MaterialNetworks || spec.Quadrants || spec.CasimirTracks {
			if err := candidate.prepareDenseStationSprayNetwork(ctx); err != nil {
				return nil, err
			}
		}
		return candidate.buildDenseStationBoundaries(ctx, config, spec.LinearTowers)
	}
	limits, err := candidate.stationLayoutHeightCandidates(ctx, req, dataset, spec)
	if err != nil {
		return err
	}
	if len(limits) == 0 {
		return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "塔候选缺少真实占位高度"}
	}
	limit := limits[0]
	if len(limits) > spec.HeightChoice {
		limit = limits[spec.HeightChoice]
	}
	err = candidate.prepareConnectedRows(ctx, req, dataset, limit, true)
	if err == nil && spec.SmallStationFit {
		err = candidate.compactSmallStationTowers(ctx, spec.SmallStationFitRank)
	}
	if err == nil {
		err = candidate.rejectOrdinaryStationEnvelope(ctx, req)
	}
	if err == nil && (short || spec.SmallStationFit) {
		err = candidate.shortenStationRadialEnds(ctx)
	}
	if err == nil {
		err = candidate.completePreparedConnected(ctx, req)
	}
	if err == nil && (req.SurfaceLayout == nil || req.SurfaceLayout.Mode == "planar") {
		// 平面黑盒不经过球面补电入口，必须在已裁剪的真实塔出料带上单独完成外供监测。
		err = candidate.completeBoundaryFlowMonitors(ctx, req.Mode)
	}
	if err == nil && candidate.denseLatitudeSpan > 0 {
		low, high := bounds(candidate.all)
		if math.Ceil(high.y-low.y)+1 > candidate.denseLatitudeSpan+1e-6 {
			err = &blueprint.Error{Code: "GEN_E_DENSITY_LAYOUT", Message: fmt.Sprintf("大厂候选实际工作格纬向%.3f超过声明预算%.3f，不将加高包装成窄纬布局", math.Ceil(high.y-low.y)+1, candidate.denseLatitudeSpan)}
		}
	}
	return err
}

// buildDenseStationBoundaries 职责：创建真实塔与每条独立边界的短带口，再一起交给全场轮廓装箱；使用：机器行完成后的公共hook；边界：塔间固定相对距离是必要设施约束，空隙不作为独占矩形。
func (b *builder) buildDenseStationBoundaries(ctx context.Context, config contract.StationConfig, linearTowers bool) ([]denseSpatialUnit, error) {
	boundaryRoutes, err := b.planDenseStationSharedOutputs(ctx)
	if err != nil {
		return nil, err
	}
	plan, err := planDenseStationBoundaries(ctx, boundaryRoutes, stationInventory{config.ItemSlots, b.warperStock}, b.logistics.beltCapacity)
	if err != nil {
		return nil, err
	}
	if bulk, active := stationBulkProcessPlanFrom(ctx); active {
		reassignBulkProcessTowerPorts(plan, bulk, stationInventory{config.ItemSlots, b.warperStock})
	} else if usesCompactStationProcessCells(ctx) {
		reassignStationProcessPorts(plan, stationInventory{config.ItemSlots, b.warperStock})
	}
	if _, active := ribbonPlan(ctx); active {
		tracks, _ := ctx.Value(casimirTracksKey{}).(casimirTracksPlan)
		regions, _ := ctx.Value(casimirRowRegionsKey{}).(map[*transportRow]int)
		if !b.assignRibbonStationRegions(plan, stationInventory{config.ItemSlots, b.warperStock}, regions, tracks.regions) {
			return nil, refineryPairError("相邻区域与公共物流塔无法共同容纳全部实物边界")
		}
	}
	pitch := math.Ceil(math.Sqrt(float64(surfaceStationDistanceLimit(int16(config.StationID), int16(config.StationID))))/planarGridLength) + 1
	columns := max(1, int(math.Ceil(math.Sqrt(float64(len(plan.towers))))))
	if linearTowers {
		columns = len(plan.towers)
	}
	if height := denseLatitudeHeightLimit(ctx, math.Inf(1)); !math.IsInf(height, 1) {
		maximumRows := max(1, int(math.Floor((height-10)/pitch))+1)
		if maximumRows < len(plan.towers) {
			columns = max(columns, (len(plan.towers)+maximumRows-1)/maximumRows)
		}
	}
	begin := len(b.all)
	b.owner = -1
	ports := []denseStreetPort{}
	units := []denseSpatialUnit{}
	for i := range plan.towers {
		unitBegin, portBegin := len(b.all), len(ports)
		stock := &plan.towers[i]
		stock.tower = b.createStation(vector{float64(i%columns)*pitch + 5, float64(i/columns)*pitch + 5, 0}, stock.items, config)
		if usesCasimirSectionFit(ctx) {
			stock.tower.record.Parameters[328] = 1
		}
		for slot := 0; slot < 12; slot++ {
			stock.tower.record.Parameters[192+slot*4] = 0
			stock.tower.record.Parameters[193+slot*4] = 0
		}
		// 均匀保留实际使用的塔口。邻接候选只改变带口与生产行的配对。
		slots := []int{10, 1, 7, 4, 9, 0, 6, 3, 11, 2, 8, 5}
		if b.policy.contourPacking {
			// 独立塔可整体转向机组，少量接口先占同一面，给另外三面留出可用机位。
			slots = []int{10, 9, 11, 1, 2, 0, 7, 6, 8, 4, 3, 5}
		}
		_, bulk := stationBulkProcessPlanFrom(ctx)
		if usesStationProcessCells(ctx) && (b.policy.density == densityStandard || bulk) {
			slots = processCellTowerSlots(stock.routes, plan.routes)
		}
		zone, _ := ctx.Value(densityLatitudeKey{}).(string)
		if selection, ok := densityLatitudeSelectionFor(zone); ok && selection.tier == 5 {
			slots = []int{10, 4, 9, 5, 11, 3, 1, 7, 0, 6, 2, 8}
		}
		refine, _ := ctx.Value(stationInputAssignmentKey{}).(bool)
		if (b.policy.density == densityStandard || compactProcessActive(ctx)) && b.policy.neighborPacking && refine {
			slots = affinityStationBoundarySlots(slots, stock.routes, plan.routes)
		}
		if cells, _ := ctx.Value(quadrantOutputPairsKey{}).(map[*transportRow]int); cells != nil {
			slots = quadrantDeliverySlots(slots, stock.routes, plan.routes, cells)
		}
		for port, index := range stock.routes {
			route := plan.routes[index]
			output := route.to == nil
			slot := slots[port]
			points := append([]vector{denseStationOuter(stock.tower.a, slot)}, denseStationInner(stock.tower.a, slot)...)
			belts := b.byPath(points)
			head, last := belts[0], belts[len(belts)-1]
			head.record.Parameters = []int32{int32(route.edge.ItemID), beltRateLabel(route.rate)}
			last.record.Parameters = []int32{int32(route.edge.ItemID), 0}
			base := 192 + slot*4
			owner := 0
			if output {
				last.output = stock.tower
				last.record.OutputToSlot = int8(slot)
				stock.tower.record.Parameters[base] = 2
				route.end, route.boundary = head, stock.tower
				b.bindDenseStationSharedOutputs(route, head, stock.tower)
				owner = route.from.owner
			} else {
				reverse(belts)
				last.input = stock.tower
				last.record.InputFromSlot = int8(slot)
				stock.tower.record.Parameters[base] = 1
				for itemSlot, item := range stock.items {
					if item.id == route.edge.ItemID {
						stock.tower.record.Parameters[base+1] = int32(itemSlot + 1)
						break
					}
				}
				route.start, route.boundary = head, stock.tower
				route.path = []*placed{head}
				owner = route.to.owner
			}
			b.stationLinks = append(b.stationLinks, stationTransportLink{item: route.edge.ItemID, output: output, tower: stock.tower, belt: last, slot: slot, head: head, path: append([]*placed(nil), belts[1:]...), owner: owner, rate: route.rate})
			ports = append(ports, denseStreetPort{item: route.edge.ItemID, input: output, head: head, inner: belts[1]})
		}
		units = append(units, denseSpatialUnit{entities: append([]*placed(nil), b.all[unitBegin:]...), ports: append([]denseStreetPort(nil), ports[portBegin:]...)})
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "dense-station-facility-bound", Status: "passed", Message: fmt.Sprintf("仅对外%d类供需库存；按所选带速聚合的物料下界%d塔/至少%d带口，当前%d条独立边界lane下界%d塔，实际%d塔；库存槽%d、每塔12口；当前lane分配最少塔搜索证明=%t。内部中间流不占塔槽，未假设运输站堆叠科技", plan.roleCount, plan.materialLowerBound, plan.minimumPorts, len(plan.routes), plan.laneLowerBound, len(plan.towers), config.ItemSlots, plan.proven)})
	if polar, _ := ctx.Value(densityPolarRootKey{}).(bool); polar {
		return units, nil
	}
	if independent, _ := ctx.Value(independentStationPlacementKey{}).(bool); independent {
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "independent-station-placement", Status: "passed", Message: "物流塔按各自真实轮廓与供需端口独立落位；仅塔中心之间保留必要间距，机器可填入塔间空间"})
		return units, nil
	}
	return []denseSpatialUnit{{entities: append([]*placed(nil), b.all[begin:]...), ports: ports}}, nil
}

// finalizeDenseStationBlackbox 职责：证明每条对外lane独占合法真实塔口，而全规范内部路线随后由公共direct终检证明；使用：仅本候选的私有适配器；边界：不以库存配置代替真实带链。
func finalizeDenseStationBlackbox(ctx context.Context, b *builder, records []blueprint.Building) error {
	if err := b.validateDenseStationSprayNetwork(ctx); err != nil {
		return err
	}
	if err := validateStationPorts(ctx, records, b.warperStock); err != nil {
		return err
	}
	indices := map[*placed]int{}
	for i, p := range b.all {
		indices[p] = i
	}
	stacked, err := b.proveStationStackInputs(records)
	if err != nil {
		return err
	}
	byHead := map[*placed]*stationTransportLink{}
	usedSlots := map[[2]int]bool{}
	for i := range b.stationLinks {
		link := &b.stationLinks[i]
		if ctx.Err() != nil {
			return &blueprint.Error{Code: "GEN_E_TIMEOUT", Message: "黑盒塔边界核验已取消"}
		}
		if link.sprayRecycle != nil || !exact.IsPositive(link.rate) || exact.Cmp(link.rate, exact.Max(b.logistics.beltCapacity, stacked.headCapacity[link.head])) > 0 {
			return &blueprint.Error{Code: "GEN_E_PORT_CAPACITY", Message: "黑盒边界不是有效独立净流带"}
		}
		for _, p := range append(append([]*placed{}, link.path...), link.head, link.tower, link.belt) {
			if _, ok := indices[p]; !ok {
				return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "黑盒塔引用了最终库存外的带口"}
			}
		}
		key := [2]int{indices[link.tower], link.slot}
		if usedSlots[key] || byHead[link.head] != nil {
			return &blueprint.Error{Code: "GEN_E_STATION_PORT", Message: "黑盒独立lane重复使用同一塔口"}
		}
		usedSlots[key] = true
		byHead[link.head] = link
		if err := validateStationLink(link, indices, records); err != nil {
			return err
		}
		// 黑盒对外角色同时约束星际塔的本地/星际字段；只核对本地角色会放过反向远程供需。
		if b.policy.station.Config.DualRoleFields {
			want := int32(2)
			if link.output {
				want = 1
			}
			parameters := records[indices[link.tower]].Parameters
			found := false
			for slot := 0; slot < b.policy.station.Config.ItemSlots; slot++ {
				if parameters[slot*6] == int32(link.item) {
					found = parameters[slot*6+2] == want
					break
				}
			}
			if !found {
				return &blueprint.Error{Code: "GEN_E_STATION_PORT", Message: "黑盒星际库存的远程供需角色与实际对外物料不一致"}
			}
		}
	}
	used := map[*stationTransportLink]materialRate{}
	sharedOutputs := map[*stationTransportLink]*denseStationOutputGroup{}
	shared := map[*stationTransportLink]*denseStationSprayGroup{}
	sharedMaterials := map[*stationTransportLink]*transportRoute{}
	matchedOwner := map[*stationTransportLink]bool{}
	internal := 0
	for _, route := range b.transportRoutes {
		if route.from != nil && route.to != nil {
			internal++
			continue
		}
		output := route.to == nil
		head := route.start
		// 过滤主干的规范路线从机器支路开始。塔口仍以物理供给及完整滤臂支路证明。
		if !output && b.denseMaterialNetworks != nil {
			if binding, ok := b.denseMaterialNetworks.bindings[route]; ok && binding.group != nil && binding.group.tapped && binding.source != nil {
				head = binding.source.start
			}
		}
		if output {
			head = route.end
		}
		link := byHead[head]
		if link == nil || route.boundary != link.tower || link.item != route.edge.ItemID || link.output != output {
			return transportAllocationError(route.edge, route.rate, "黑盒对外份额缺少唯一且方向正确的真实塔口")
		}
		owner := route.to
		if output {
			owner = route.from
		}
		if owner == nil {
			return transportAllocationError(route.edge, route.rate, "黑盒外部端口归属与实际机器行不符")
		}
		if b.policy.logistics.periodicStation {
			used[link] = exact.Add(used[link], route.rate)
			matchedOwner[link] = matchedOwner[link] || owner.owner == link.owner
			continue
		}
		var group *denseStationSprayGroup
		if b.denseStationSprayNetwork != nil {
			group = b.denseStationSprayNetwork.byRoute[route]
		}
		materialSource, err := b.denseStationSharedInputSource(route, link)
		if err != nil {
			return err
		}
		outputGroup, err := b.denseStationSharedOutputGroup(route, link)
		if err != nil {
			return err
		}
		if outputGroup != nil {
			if group != nil || materialSource != nil || shared[link] != nil || sharedMaterials[link] != nil || exact.IsPositive(used[link]) && sharedOutputs[link] != outputGroup {
				return transportAllocationError(route.edge, route.rate, "共享出口被不同的物理来源或角色重复使用")
			}
			if sharedOutputs[link] == nil {
				if err := b.validateDenseStationOutputGroup(ctx, outputGroup, link); err != nil {
					return err
				}
			}
			sharedOutputs[link] = outputGroup
		} else if group == nil && materialSource != nil {
			if shared[link] != nil || exact.IsPositive(used[link]) && sharedMaterials[link] != materialSource {
				return transportAllocationError(route.edge, route.rate, "原料塔口被不同的物理供给或供剂角色重复使用")
			}
			sharedMaterials[link] = materialSource
		} else if group == nil {
			if exact.IsPositive(used[link]) || owner.owner != link.owner || !exact.Equal(link.rate, route.rate) {
				return transportAllocationError(route.edge, route.rate, "独立塔带口被重复分配或改变份额")
			}
		} else {
			if materialSource != nil || sharedMaterials[link] != nil || group.physical.start != head || group.physical.boundary != link.tower || exact.IsPositive(used[link]) && shared[link] != group || !exact.Equal(group.physical.rate, link.rate) {
				return transportAllocationError(route.edge, route.rate, "共享供剂份额未绑定到已验证的同一真实串供口")
			}
			shared[link] = group
		}
		used[link] = exact.Add(used[link], route.rate)
		matchedOwner[link] = matchedOwner[link] || owner.owner == link.owner
	}
	if len(used) != len(b.stationLinks) {
		return &blueprint.Error{Code: "GEN_E_PORT_UNVERIFIED", Message: "黑盒存在未计入规范图的塔端口"}
	}
	for link, rate := range used {
		if !matchedOwner[link] || !exact.Equal(rate, link.rate) {
			return &blueprint.Error{Code: "GEN_E_FLOW", Message: "黑盒实际塔口聚合份额或来源归属不守恒"}
		}
	}
	if len(sharedMaterials) > 0 {
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "dense-station-shared-inputs", Status: "passed", Message: fmt.Sprintf("%d个真实原料塔口共享给同物料消费轨，规范份额完整映射到同一物理供给；真实串供链和配置满负荷带宽由公共物流终检逐组复算", len(sharedMaterials))})
	}
	b.recordDenseStationOutputSharing()
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "dense-station-blackbox", Status: "passed", Message: fmt.Sprintf("%d条内部lane使用通过核验的直递臂或传送带，%d条外部lane逐一连接真实库存/带口；全部规范边随后统一验证方向、共享带能力和流量守恒", internal, len(used))})
	return nil
}
