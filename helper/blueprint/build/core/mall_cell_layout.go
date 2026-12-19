package build

// 文件职责：装配独立小组、保留真实端口，使用实体轮廓放置与实际单物品路线连接。

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/utils/exact"
)

type mallTile struct {
	periodicTile
	original []*transportRoute
}

// mallLocalPlan 将跨组边投影成当前组真实存在的一端。完整规范身份在全场合成时复原。
func mallLocalPlan(plan periodicPlan, rows []int) (periodicPlan, []*transportRoute) {
	local := periodicPlan{facts: machineDirectFacts{names: map[*transportRow]int{}}}
	for _, i := range rows {
		r := plan.facts.rows[i]
		local.facts.names[r] = len(local.facts.rows)
		local.facts.rows = append(local.facts.rows, r)
		local.facts.prototypes = append(local.facts.prototypes, plan.facts.prototypes[i])
	}
	var originals []*transportRoute
	for _, route := range plan.routes {
		from, hasFrom := local.facts.names[route.from]
		to, hasTo := local.facts.names[route.to]
		if !hasFrom && !hasTo {
			continue
		}
		copy := *route
		if !hasFrom {
			copy.from = nil
		}
		if !hasTo {
			copy.to = nil
		}
		r := &copy
		local.routes = append(local.routes, r)
		originals = append(originals, route)
		if hasFrom && hasTo && r.mallPortBand == [2]uint8{} {
			local.wires = append(local.wires, machineDirectWire{from, to, r})
		}
	}
	return local, originals
}

// buildMallTile 仅在单个几何小组中匹配实际机槽；跨组流永远通过后续实体网络。
func (b *builder) buildMallTile(ctx context.Context, plan periodicPlan, ids []int, profile int, ratio mallRatioCell) (mallTile, error) {
	local, originals := mallLocalPlan(plan, ids)
	var layouts []machineDirectLayout
	wires := mallStarterMatchWires(local.wires)
	if len(ids) == 1 {
		layout := machineDirectLayout{}
		layout.poses[0].placed = true
		layouts = append(layouts, layout)
	} else {
		layouts = searchMachineDirectLayouts(ctx, local.facts.prototypes, wires, b.setting)
	}
	bestScore := math.Inf(1)
	var best periodicTile
	consider := func(layout machineDirectLayout, local periodicPlan) {
		if !b.mallRatioLayoutFits(layout, local, originals, ratio) {
			return
		}
		for _, rail := range []bool{true, false} {
			tile, err := b.buildPeriodicTile(ctx, local, layout, profile%2 == 1, rail)
			if err != nil {
				continue
			}
			for i, line := range tile.lines {
				line.machines[0].layoutFootprint = local.facts.prototypes[i].footprint
			}
			score := periodicEnvelope(tile.entities) + 2*float64(len(tile.entities)) - 12*float64(layout.direct)
			if score < bestScore {
				bestScore, best = score, tile
			}
		}
	}
	for _, layout := range layouts[:min(len(layouts), 8)] {
		consider(layout, local)
	}
	if len(wires) > 0 && (exact.IsPositive(wires[0].route.mallGrossRate[0]) || exact.IsPositive(wires[0].route.mallGrossRate[1])) {
		for _, phase := range mallStarterPhases(ctx, layouts, local.facts.prototypes, wires, b.setting) {
			variant := local
			variant.facts.prototypes = phase.prototypes
			variant.mallPhases = phase.phase
			consider(phase.layout, variant)
		}
	}
	if best.entities == nil && len(ids) > 1 {
		// 当密邻机器找不到余下机口时，保留同一局部分组，尝试有真实走带间隙的整数行架。
		for _, pitch := range []int{6, 8} {
			layout := machineDirectLayout{}
			for i := range ids {
				layout.poses[i] = machineDirectPose{x: (i % 2) * pitch, y: (i / 2) * pitch, placed: true}
			}
			machineDirectMatch(&layout, local.facts.prototypes, wires, b.setting)
			consider(layout, local)
		}
	}
	if best.entities == nil {
		if err := ctx.Err(); err != nil {
			return mallTile{}, err
		}
		return mallTile{}, mallUnsupported("局部分组的备用真实端口不能建成")
	}
	return mallTile{best, originals}, nil
}

// mallCombine 恢复跨组规范边的两个实际机器并跨同一对端物品共享物理带路。
func (b *builder) mallCombine(plan periodicPlan, tiles []mallTile, transit bool) ([]denseSpatialUnit, []*periodicNetwork, error) {
	routeIndex := map[*transportRoute]int{}
	for i, r := range plan.routes {
		routeIndex[r] = i
	}
	taps := make([][2]machineDirectPort, len(plan.routes))
	var units []denseSpatialUnit
	for _, tile := range tiles {
		b.all = append(b.all, tile.entities...)
		b.machineLines = append(b.machineLines, tile.lines...)
		unit := denseSpatialUnit{entities: tile.entities}
		seen := map[*placed]bool{}
		previous := map[*placed]*placed{}
		if transit {
			for _, belt := range tile.entities {
				if surfaceIsBelt(belt.record.ItemID) && belt.output != nil && surfaceIsBelt(belt.output.record.ItemID) {
					previous[belt.output] = belt
				}
			}
		}
		for i, r := range tile.routes {
			original := tile.original[i]
			if r.from != nil {
				original.from = r.from
			}
			if r.to != nil {
				original.to = r.to
			}
			if r.isMachineDirect() {
				original.machineEnds = r.machineEnds
				continue
			}
			for j, tap := range tile.ends[i] {
				if tap == 0 {
					continue
				}
				p := tile.taps[tap-1]
				original.machineEnds[j] = p.arm
				taps[routeIndex[original]][j] = p
				if j == 0 {
					original.start = p.tip
				} else {
					original.end = p.tip
				}
				if !seen[p.tip] {
					inner := p.sample
					if transit {
						inner = previous[p.tip]
						if j == 1 {
							inner = p.tip.output
						}
					}
					if inner == nil {
						inner = p.sample
					}
					unit.ports = append(unit.ports, denseStreetPort{item: r.edge.ItemID, input: j == 1, head: p.tip, inner: inner})
					seen[p.tip] = true
				}
				if transit && !seen[p.sample] {
					// 多个独立取料组串接时，货物从另一端继续流动。按相邻真实带节给接线留出方向。
					inner := p.sample.output
					if j == 1 {
						inner = previous[p.sample]
					}
					if inner != nil {
						unit.ports = append(unit.ports, denseStreetPort{item: r.edge.ItemID, input: j == 0, head: p.sample, inner: inner})
						seen[p.sample] = true
					}
				}
			}
		}
		units = append(units, unit)
	}
	var nets []*periodicNetwork
	byKey := map[periodicNetworkKey]*periodicNetwork{}
	byArm := map[*placed]periodicNetworkKey{}
	tapByArm := map[*placed]machineDirectPort{}
	for i, r := range plan.routes {
		if r.isMachineDirect() {
			continue
		}
		role := 0
		if r.from == nil {
			role = -1
		}
		if r.to == nil {
			role = 1
		}
		key := periodicNetworkKey{cell: 0, item: r.edge.ItemID, boundary: role}
		net := byKey[key]
		if net == nil {
			net = &periodicNetwork{key: key}
			byKey[key] = net
			nets = append(nets, net)
		}
		net.routes = append(net.routes, r)
		for side, p := range taps[i] {
			if p.arm == nil {
				if side == 0 && r.from != nil || side == 1 && r.to != nil {
					return nil, nil, mallUnsupported("漏接跨组的实际逐机端口")
				}
				continue
			}
			if other, ok := byArm[p.arm]; ok && other != key {
				return nil, nil, mallUnsupported("一个真实端口不能横跨两个物料网络用途")
			}
			byArm[p.arm] = key
			tapByArm[p.arm] = p
			if !slices.ContainsFunc(net.taps[side], func(other machineDirectPort) bool { return p.tip == other.tip && p.sample == other.sample }) {
				net.taps[side] = append(net.taps[side], p)
			}
		}
	}
	var physical []*periodicNetwork
	var ordered []*periodicNetwork
	for _, net := range nets {
		if net.key.boundary == 0 && len(plan.facts.rows) > 24 {
			ordered = append(ordered, splitMallInternalComponents(net, tapByArm)...)
		} else {
			ordered = append(ordered, net)
		}
	}
	for _, net := range ordered {
		flow := exact.Zero()
		for _, r := range net.routes {
			flow = exact.Add(flow, r.rate)
		}
		if exact.Cmp(flow, b.logistics.beltCapacity) <= 0 {
			physical = append(physical, net)
			continue
		}
		if net.key.boundary == 0 {
			return nil, nil, mallUnsupported(fmt.Sprintf("物料 %d 的独立料轨上界超过单带能力", net.key.item))
		}
		lanes, err := splitMallBoundaryNetwork(net, tapByArm, b.logistics.beltCapacity)
		if err != nil {
			return nil, nil, err
		}
		physical = append(physical, lanes...)
	}
	b.transportRoutes = plan.routes
	return units, physical, nil
}

// splitMallInternalComponents 将没有同一真实取放端的独立供需区拆成两条物理路线，免去无用长干线。
func splitMallInternalComponents(net *periodicNetwork, tapByArm map[*placed]machineDirectPort) []*periodicNetwork {
	parents := make([]int, len(net.routes))
	for i := range parents {
		parents[i] = i
	}
	root := func(i int) int {
		for parents[i] != i {
			i = parents[i]
		}
		return i
	}
	seen := map[[2]*placed]int{}
	for i, r := range net.routes {
		for _, arm := range r.machineEnds {
			tap := tapByArm[arm]
			key := [2]*placed{tap.tip, tap.sample}
			if previous, ok := seen[key]; ok {
				parents[root(i)] = root(previous)
			} else {
				seen[key] = i
			}
		}
	}
	var result []*periodicNetwork
	groups := map[int]*periodicNetwork{}
	heads := map[*periodicNetwork][2]map[[2]*placed]bool{}
	for i, route := range net.routes {
		j := root(i)
		group := groups[j]
		if group == nil {
			key := net.key
			key.cell = len(result)
			group = &periodicNetwork{key: key}
			groups[j] = group
			heads[group] = [2]map[[2]*placed]bool{{}, {}}
			result = append(result, group)
		}
		group.routes = append(group.routes, route)
		for side, arm := range route.machineEnds {
			tap := tapByArm[arm]
			key := [2]*placed{tap.tip, tap.sample}
			if !heads[group][side][key] {
				group.taps[side] = append(group.taps[side], tap)
				heads[group][side][key] = true
			}
		}
	}
	return result
}

// splitMallBoundaryNetwork 在真实端口组之间拆分带宽。已经共用同一带头和尾的机器不能被拆到两根供给线上。
func splitMallBoundaryNetwork(net *periodicNetwork, tapByArm map[*placed]machineDirectPort, capacity materialRate) ([]*periodicNetwork, error) {
	side := 1
	if net.key.boundary > 0 {
		side = 0
	}
	type atomicTap struct {
		port   machineDirectPort
		routes []*transportRoute
		rate   materialRate
	}
	var groups []*atomicTap
	index := map[[2]*placed]*atomicTap{}
	for _, r := range net.routes {
		port := tapByArm[r.machineEnds[side]]
		if port.tip == nil || port.sample == nil {
			return nil, mallUnsupported("拆分边界缺少同一实际取放轨的端点")
		}
		key := [2]*placed{port.tip, port.sample}
		g := index[key]
		if g == nil {
			g = &atomicTap{port: port}
			index[key] = g
			groups = append(groups, g)
		}
		g.routes = append(g.routes, r)
		g.rate = exact.Add(g.rate, r.rate)
	}
	var lanes []*periodicNetwork
	var loads []materialRate
	for _, g := range groups {
		if exact.Cmp(g.rate, capacity) > 0 {
			return nil, mallUnsupported("一个不可分的真实机口轨已超过单带容量")
		}
		i := -1
		for j, rate := range loads {
			if exact.Cmp(exact.Add(rate, g.rate), capacity) <= 0 {
				i = j
				break
			}
		}
		if i < 0 {
			i = len(lanes)
			key := net.key
			key.cell = i
			lanes = append(lanes, &periodicNetwork{key: key})
			loads = append(loads, exact.Zero())
		}
		loads[i] = exact.Add(loads[i], g.rate)
		lanes[i].taps[side] = append(lanes[i].taps[side], g.port)
		lanes[i].routes = append(lanes[i].routes, g.routes...)
	}
	return lanes, nil
}

// assembleMallCells 和既有候选以相同物理规则竞争，保留两种实际塔侧及一类近邻普通工组。
func (b *builder) assembleMallCells(ctx context.Context, input *PreparedInput, config contract.StationConfig, spec MallCellSpec) error {
	limit, profile := spec.MachinesPerCell, spec.Profile
	if spec.FanInTower {
		if !refineryMallEligible(input) || !spec.SharedFurnaceRows || profile != 1 {
			return mallUnsupported("双目标直递共塔规格无有效规范图")
		}
		ctx = context.WithValue(ctx, refineryMallKey{}, true)
		policy := *b.policy
		policy.density = densityStandard
		b.policy = &policy
	}
	if profile < 0 || profile > 2 {
		return mallUnsupported("未声明的端口方向偏好")
	}
	if spec.RatioCells && (input.request.Mode != 1 || limit != 4 || profile > 1 || !spec.SharedFurnaceRows) {
		return mallUnsupported("整数比例组需要独立的四机地面候选")
	}
	paired := spec.SharedFurnaceRows && profile > 0
	plan, groups, err := b.planMallRows(ctx, input, limit, paired)
	if err != nil {
		return err
	}
	var ratios []mallRatioCell
	ratioByFirst := map[int]mallRatioCell{}
	if spec.RatioCells {
		ratios = b.mallRatioCells(input, plan)
		if len(ratios) == 0 {
			return mallUnsupported("不存在可信的 1:2:1 逐机份额")
		}
		for _, ratio := range ratios {
			ratioByFirst[ratio.ids[0]] = ratio
		}
	}
	starter := mallStarterRequired(input)
	if starter {
		if spec.SharedFurnaceRows {
			return mallUnsupported("一级臂并联需要逐机槽组")
		}
		if err := splitMallStarterPorts(&plan, input.request.productions, b.setting.InserterLv); err != nil {
			return err
		}
	}
	var tiles []mallTile
	if spec.SharedFurnaceRows {
		var err error
		tiles, groups, err = b.mallFurnaceRows(ctx, input, plan, limit, paired, ratios)
		if err != nil {
			return err
		}
	}
	if refineryMallMode(ctx) {
		pairedTiles, reduced, err := b.refineryMallSpecialTiles(ctx, plan, groups)
		if err != nil {
			return err
		}
		tiles = append(tiles, pairedTiles...)
		groups = reduced
	}
	for _, g := range groups {
		tile, err := b.buildMallTile(ctx, plan, g, profile, ratioByFirst[g[0]])
		if err != nil {
			return err
		}
		tiles = append(tiles, tile)
	}
	policy := *b.policy
	policy.nodePacking = spec.SharedFurnaceRows && profile == 1
	policy.connectedSurfaceAnchor = true
	policy.logistics = logisticsFinalization{validateConnectedRoutes: true, validateEdgeConservation: true, reportSharedPath: true, mallCells: true, mallStarterPorts: starter}
	if input.request.Mode == 3 {
		policy.records = recordStationBlackbox
		policy.logistics.periodicStation = true
	}
	b.policy = &policy
	b.denseSpatial, b.connectedGlobalPower = true, true
	b.denseSpatialOrder = profile % 3
	units, nets, err := b.mallCombine(plan, tiles, paired)
	if err != nil {
		return err
	}
	area := 0.
	for _, t := range tiles {
		area += periodicEnvelope(t.entities)
	}
	height := math.Ceil(math.Sqrt(area)) + 2 + float64(profile%3)
	if spec.SharedFurnaceRows && profile == 1 {
		if !refineryMallMode(ctx) {
			if err := b.placeMallMaterialGroups(ctx, units, nets, height); err != nil {
				return err
			}
		}
	} else if len(plan.facts.rows) > 24 && profile == 2 {
		mallPlaceServiceAisles(units)
	} else {
		if err = b.placeDenseSpatialUnits(ctx, units, height); err != nil {
			return err
		}
	}
	low, high := bounds(b.all)
	if refineryMallMode(ctx) && input.request.Mode == 3 {
		err = b.packAndConnectRefineryMall(ctx, input.request, config, units, nets, height)
	} else if input.request.Mode == 3 {
		err = b.connectMallStations(ctx, config, low, high, nets, profile%3, spec.TowerInfill)
	} else {
		err = b.connectMallGround(ctx, nets, profile, spec.RatioCells && profile == 1)
	}
	if err != nil {
		return err
	}
	if spec.SharedFurnaceRows {
		b.trimMallUnusedEnds()
	}
	b.compactPeriodicTracks(ctx)
	if refineryMallMode(ctx) {
		if err := b.shortenResidualFurnaceInlets(); err != nil {
			return err
		}
	}
	b.zones = planZones(input.request.Plan)
	b.surfaceBlocks = nil
	req := input.request
	if refineryMallMode(ctx) {
		policy := *b.policy
		policy.density = req.Density
		b.policy = &policy
	}
	b.mallOrientSurface(req.SurfaceLayout)
	if req.SurfaceLayout == nil || req.SurfaceLayout.Mode == "planar" {
		if err := b.completeConnectedPower(ctx); err != nil {
			return err
		}
	} else if err := b.completeConnectedSurfacePower(ctx, req); err != nil {
		return err
	}
	if err := b.finishMachineDirectPacking(ctx, req); err != nil {
		return err
	}
	if len(ratios) > 0 {
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "mall-ratio-cells", Status: "passed",
			Message: fmt.Sprintf("%d 个 1:2:1 局部机器组，按各自满载配置安装 %d 根真实直递臂", len(ratios), len(ratios)*4)})
	}
	if starter {
		if err := b.checkPeriodicStationMaterial(req.productions); err != nil {
			return err
		}
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "mall-starter-configured-capacity", Status: "passed",
			Message: "计划工况守恒。逐机独立配置满载由真实分配臂、实际跨距、同料共享带和已有塔口通过复算"})
	}
	if refineryMallMode(ctx) {
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "mall-two-input-cells", Status: "passed",
			Message: "双原料直递、实际共轨、分段余流及两个独立成品塔库存采用同一规范图"})
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "mall-machine-cells", Status: "passed",
		Message: fmt.Sprintf("按规范份额装成 %d 个实际局部组、%d 台机器，独立目标按真实边界取货", len(groups), len(plan.facts.rows))})
	return nil
}

// mallOrientSurface 在固定厂体两个正交朝向间选择真实可放下的一向。新朝向仍重走球面实体规则。
func (b *builder) mallOrientSurface(layout *SurfaceLayout) {
	if layout == nil || layout.Mode == "planar" || len(b.machineLines) <= 24 {
		return
	}
	layout = b.denseLatitudeAssemblyLayout(layout)
	lo, hi := bounds(b.all)
	width, height := int(math.Ceil(hi.x-lo.x))+1, int(math.Ceil(hi.y-lo.y))+1
	if len(surfaceLayoutAnchorCandidates(layout, width, height)) == 0 &&
		len(surfaceLayoutAnchorCandidates(layout, height, width)) > 0 {
		rotatePlacedQuarter(b.all, 1)
	}
}

// mallPlaceServiceAisles 为规模更大的备选提供整数走廊；每个完整实体组作为刚体放置。
func mallPlaceServiceAisles(units []denseSpatialUnit) {
	columns := max(1, int(math.Ceil(math.Sqrt(float64(len(units))))))
	x, y, rowHeight := 0., 0., 0.
	for i, u := range units {
		if i > 0 && i%columns == 0 {
			x, y, rowHeight = 0, y+rowHeight+4, 0
		}
		low, high := bounds(u.entities)
		width, height := math.Ceil(high.x)-math.Floor(low.x)+1, math.Ceil(high.y)-math.Floor(low.y)+1
		shift(u.entities, x-math.Floor(low.x), y-math.Floor(low.y), 0)
		x += width + 4
		rowHeight = max(rowHeight, height)
	}
}

// connectMallStations 按真实库存槽划分各自的输入和交付口，再在同一图内完成物料接线。
func (b *builder) connectMallStations(ctx context.Context, config contract.StationConfig, low, high vector, nets []*periodicNetwork, profile int, infill bool) error {
	middleX, middleY := math.Round((low.x+high.x)/2), math.Round((low.y+high.y)/2)
	positions := []vector{{x: math.Floor(low.x) - 4, y: middleY}, {x: middleX, y: math.Floor(low.y) - 4},
		{x: math.Ceil(high.x) + 4, y: middleY}, {x: middleX, y: math.Ceil(high.y) + 4}}
	var external []*periodicNetwork
	for _, net := range nets {
		if net.key.boundary != 0 {
			external = append(external, net)
		}
	}
	if config.ItemSlots <= 0 || len(external) == 0 {
		return mallUnsupported("塔库存或实际边界物料不足")
	}
	groups := [][]*periodicNetwork{}
	items := []map[int]bool{}
	for _, net := range external {
		placed := false
		for i, group := range groups {
			if len(group) < 12 && (items[i][net.key.item] || len(items[i]) < config.ItemSlots) {
				groups[i] = append(group, net)
				items[i][net.key.item] = true
				placed = true
				break
			}
		}
		if !placed {
			groups = append(groups, []*periodicNetwork{net})
			items = append(items, map[int]bool{net.key.item: true})
		}
	}
	if len(groups) == 1 {
		if infill {
			return b.connectInfillMallTower(ctx, config, low, high, positions[profile], nets, external, profile)
		}
		slots, err := b.mallStationSlots(ctx, positions[profile])
		if err != nil {
			return err
		}
		return b.connectPeriodicStation(ctx, config, positions[profile], nets, profile, slots)
	}
	if infill {
		return mallUnsupported("塔位填隙只适用于单塔库存可承载的输入")
	}
	stationCount := len(groups)
	if stationCount > len(positions) {
		return mallUnsupported("边界库存超过分组塔布局范围")
	}
	if stationCount == 2 {
		positions = []vector{positions[profile], positions[(profile+2)%len(positions)]}
	}
	for index, group := range groups {
		slots, err := b.mallStationSlots(ctx, positions[index])
		if err != nil {
			return err
		}
		if err := b.preparePeriodicStationPorts(ctx, config, positions[index], group, profile, slots); err != nil {
			return err
		}
	}
	return b.routePeriodicNetworks(ctx, nets, profile)
}

// mallStationSlots 用已放置实体索引标记本塔实际可接出的径向短口。
func (b *builder) mallStationSlots(ctx context.Context, position vector) (uint16, error) {
	index, err := b.newDenseRoutePortIndex(ctx)
	if err != nil {
		return 0, err
	}
	var slots uint16
	for slot := range 12 {
		outer := denseStationOuter(position, slot)
		inner := denseStationInner(position, slot)
		if index.nodeClear(outer, nil) && index.spanClear(outer, inner[0]) && index.spanClear(inner[0], inner[1]) {
			slots |= 1 << slot
		}
	}
	return slots, nil
}

// mallPinnedTapOrder 保持实际开放带头在串供首端或集货末端，并优化其余端的真实位置访问顺序。
func mallPinnedTapOrder(taps []machineDirectPort, head *placed, output bool) []machineDirectPort {
	i := slices.IndexFunc(taps, func(p machineDirectPort) bool { return p.tip == head })
	if i < 0 {
		return periodicTapOrder(taps, head.a, output)
	}
	chosen := taps[i]
	remaining := slices.Delete(slices.Clone(taps), i, i+1)
	order := periodicTapOrder(remaining, chosen.sample.a, output)
	if output {
		return append(order, chosen)
	}
	return append([]machineDirectPort{chosen}, order...)
}

// connectMallGround 复用已生成的真带头作为各自原料/成品开口；多目标不共用同一个实体。
func (b *builder) connectMallGround(ctx context.Context, nets []*periodicNetwork, profile int, nearPorts bool) error {
	for _, net := range nets {
		if net.key.boundary == 0 {
			continue
		}
		side := 1
		if net.key.boundary > 0 {
			side = 0
		}
		taps := net.taps[side]
		if len(taps) == 0 {
			return mallUnsupported("边界物料没有实际取放端口")
		}
		head := taps[0].tip
		// 选择最短实体访问链的实际头，入口/交付都保持各自物品标记。
		best := math.Inf(1)
		for _, tap := range taps {
			order := periodicTapOrder(taps, tap.tip.a, net.key.boundary > 0)
			score := 0.
			for i := 1; i < len(order); i++ {
				if side == 1 {
					score += periodicDistance(order[i-1].sample.a, order[i].tip.a)
				} else {
					score += periodicDistance(order[i-1].tip.a, order[i].sample.a)
				}
			}
			if score < best {
				best, head = score, tap.tip
			}
		}
		net.head, net.tower = head, head
		rate := exact.Zero()
		for _, route := range net.routes {
			rate = exact.Add(rate, route.rate)
		}
		head.record.Parameters = []int32{int32(net.key.item), beltRateLabel(rate)}
	}
	if nearPorts {
		ctx = context.WithValue(ctx, periodicNearKey{}, periodicNearPlan{})
		ctx = context.WithValue(ctx, periodicSeamModeKey{}, periodicSeamMode{routing: true})
	}
	b.orientMallTracks(nets)
	blocked, err := denseTransportObstacles(ctx, b.all)
	if err != nil {
		return err
	}
	index, err := b.newDenseRoutePortIndex(ctx)
	if err != nil {
		return err
	}
	low, high := bounds(b.all)
	env := &transportEnvironment{blocked: blocked, densePorts: index, compactSteps: periodicBeltSteps(),
		minimum: vector{math.Floor(low.x) - 2, math.Floor(low.y) - 2, 0},
		maximum: vector{math.Ceil(high.x) + 2, math.Ceil(high.y) + 2, 3}}
	if len(b.machineLines) > 24 {
		env.minimum.x -= 2
		env.minimum.y -= 2
		env.maximum.x += 2
		env.maximum.y += 2
		env.maximum.z = 8
	}
	for _, p := range b.all {
		if surfaceIsBelt(p.record.ItemID) {
			blockDenseBeltNode(env.blocked, p.a)
			index.addNode(p)
		}
	}
	order := slices.Clone(nets)
	sort.SliceStable(order, func(i, j int) bool {
		a, c := order[i], order[j]
		if (a.key.boundary == 0) != (c.key.boundary == 0) {
			return a.key.boundary == 0
		}
		if profile%2 == 0 {
			return len(a.routes) > len(c.routes)
		}
		return len(a.routes) < len(c.routes)
	})
	if nearPorts {
		reservePeriodicNearPorts(env, order)
	}
	for _, net := range order {
		if err := b.connectPeriodicNetwork(ctx, env, net); err != nil {
			return err
		}
	}
	return nil
}
