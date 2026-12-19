package build

// 文件职责：搜索一份局部机槽几何并克隆，最后装配真实塔和逐物料带路。

import (
	"context"
	"fmt"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/utils/exact"
)

type periodicTapKey struct {
	row, item int
	output    bool
	band      uint8
}

type periodicShortReachKey struct{}

// periodicRawRailGroups 收集跨机器的同物品塔侧原料口供局部轨线求解。
func periodicRawRailGroups(terminals []machineDirectTerminal) []machineDirectRailGroup {
	groups := []machineDirectRailGroup{}
	type materialRole struct {
		item int
		kind string
	}
	items := map[materialRole]int{}
	for _, term := range terminals {
		if term.route.from != nil {
			continue
		}
		item := term.route.edge.ItemID
		key := materialRole{item, term.route.edge.FlowKind}
		i, ok := items[key]
		if !ok {
			i = len(groups)
			items[key] = i
			groups = append(groups, machineDirectRailGroup{})
		}
		groups[i].terminals = append(groups[i].terminals, term)
	}
	return slices.DeleteFunc(groups, func(group machineDirectRailGroup) bool { return len(group.terminals) < 2 })
}

type periodicTile struct {
	entities []*placed
	lines    []*line
	routes   []*transportRoute
	taps     []machineDirectPort
	ends     [][2]int // 零值为塔边界，正值为带端
}

func (b *builder) buildPeriodicTile(ctx context.Context, plan periodicPlan, layout machineDirectLayout, reverseOrder, preferRail bool) (periodicTile, error) {
	work := *b
	work.all, work.machineLines = nil, nil
	if plan.mallPhases != (machineDirectSeamOffsets{}) {
		work.generationCtx = context.WithValue(ctx, machineDirectPackingKey{}, machineDirectPacking{seams: plan.mallPhases})
	}
	facts := plan.facts
	facts.rows = make([]*transportRow, len(plan.facts.rows))
	for i, row := range plan.facts.rows {
		copy := *row
		copy.outputs = nil
		facts.rows[i] = &copy
	}
	routes := make([]*transportRoute, len(plan.routes))
	byRoute := make(map[*transportRoute]*transportRoute, len(routes))
	for i, route := range plan.routes {
		copy := *route
		if route.from != nil {
			copy.from = facts.rows[facts.names[route.from]]
		}
		if route.to != nil {
			copy.to = facts.rows[facts.names[route.to]]
		}
		routes[i] = &copy
		byRoute[route] = &copy
	}
	wires := slices.Clone(plan.wires)
	for i := range wires {
		wires[i].route = byRoute[wires[i].route]
	}
	work.installMachineDirectCore(facts, wires, layout, true)
	if layout.direct == 0 && plan.copies != 0 {
		return periodicTile{}, periodicUnsupported("局部无实际直递")
	}
	keys := map[periodicTapKey]int{}
	ends := make([][2]int, len(routes))
	var terminals []machineDirectTerminal
	for i, route := range routes {
		if route.isMachineDirect() {
			continue
		}
		for side, row := range []*transportRow{plan.routes[i].from, plan.routes[i].to} {
			if row == nil {
				continue
			}
			index, item := facts.names[row], route.edge.ItemID
			key := periodicTapKey{index, item, side == 0, route.mallPortBand[side]}
			tap, exists := keys[key]
			if !exists {
				tap = len(terminals)
				keys[key] = tap
				terminals = append(terminals, machineDirectTerminal{route: route, row: index, out: side == 0})
			}
			terminals[tap].rate = exact.Add(terminals[tap].rate, exact.Max(route.rate, route.mallGrossRate[side]))
			ends[i][side] = tap + 1
		}
	}
	if reverseOrder {
		slices.Reverse(terminals)
		for i := range ends {
			for side, tap := range ends[i] {
				if tap != 0 {
					ends[i][side] = len(terminals) + 1 - tap
				}
			}
		}
	}
	ports := make([]machineDirectPort, len(terminals))
	if preferRail && !work.buildPeriodicRawRail(ctx, facts, &layout, terminals, ports) {
		return periodicTile{}, periodicUnsupported("局部没有物料共轨")
	}
	var remaining []machineDirectTerminal
	var positions []int
	for i, port := range ports {
		if port.arm == nil {
			positions = append(positions, i)
			remaining = append(remaining, terminals[i])
		}
	}
	budget := 300
	found := make([]machineDirectPort, len(remaining))
	if !work.machineDirectBeltPorts(ctx, facts.rows, facts.prototypes, facts.storage, &layout, remaining, found, 0, &budget, true) {
		return periodicTile{}, periodicUnsupported("局部剩余端口无净空或运力不足")
	}
	for i, p := range found {
		ports[positions[i]] = p
	}
	return periodicTile{work.all, work.machineLines, routes, ports, ends}, nil
}

func (b *builder) buildPeriodicRawRail(ctx context.Context, facts machineDirectFacts, layout *machineDirectLayout, terminals []machineDirectTerminal, ports []machineDirectPort) bool {
	groups := periodicRawRailGroups(terminals)
	low, high := bounds(b.all)
	fit := machineDirectPacking{envelope: [4]int{int(math.Floor(low.x)) - 2, int(math.Floor(low.y)) - 2, int(math.Ceil(high.x)) + 2, int(math.Ceil(high.y)) + 2}}
	for _, group := range groups {
		for _, choice := range b.machineDirectRailChoices(ctx, facts, *layout, group, fit) {
			begin := len(b.all)
			rail, ok := b.buildMachineDirectRail(ctx, facts, *layout, group, choice)
			if !ok {
				b.all = b.all[:begin]
				continue
			}
			for i, term := range group.terminals {
				index := slices.Index(terminals, term)
				ports[index] = machineDirectPort{rail.arms[i], rail.belts[len(rail.belts)-1], rail.belts[0]}
				layout.used[term.row] |= 1 << choice.taps[i].slot
			}
			return true
		}
	}
	return false
}

func (tile periodicTile) clone() periodicTile {
	c := newFinalizationCloner()
	c.seedPlacedGraph(tile.entities)
	copy := periodicTile{
		entities: clonePlacedSlice(c, tile.entities),
		lines:    copyFinalizationSlice(c, tile.lines, func(l *line) *line { return copyFinalizationPointer(c, l, c.buildLine) }),
		routes:   copyFinalizationSlice(c, tile.routes, func(r *transportRoute) *transportRoute { return copyFinalizationPointer(c, r, c.buildTransportRoute) }),
		taps:     make([]machineDirectPort, len(tile.taps)),
		ends:     tile.ends,
	}
	for i, tap := range tile.taps {
		nodes := clonePlacedSlice(c, []*placed{tap.arm, tap.sample, tap.tip})
		copy.taps[i] = machineDirectPort{nodes[0], nodes[1], nodes[2]}
	}
	return copy
}

type periodicPacking struct {
	columns, gap, rotation, towerSide int
	radius, tangent                   int
	bankSize                          int
	splitMask                         uint16
	order                             int
}

// periodicPlace 克隆实际实体和槽引用，再按已生成的模板边界求重复间距。
func (b *builder) periodicPlace(tile periodicTile, count int, packing periodicPacking) (vector, []*periodicNetwork) {
	// 奇偶行绕各自中心掉头时，行高和列宽保持模板的整数格。
	rotatePlacedQuarter(tile.entities, packing.rotation)
	low, high := bounds(tile.entities)
	spanX, spanY := math.Ceil(high.x)-math.Floor(low.x)+1, math.Ceil(high.y)-math.Floor(low.y)+1
	rows := (count + packing.columns - 1) / packing.columns
	tower := vector{}
	var nets []*periodicNetwork
	byKey := map[periodicNetworkKey]*periodicNetwork{}
	itemIndex := map[int]int{}
	for i := range count {
		copy := tile.clone()
		col, row := i%packing.columns, i/packing.columns
		turns := 0
		if packing.towerSide == 0 && row > 0 {
			turns = 2
		}
		rotatePlacedQuarter(copy.entities, turns)
		minimum, _ := bounds(copy.entities)
		x, y := float64(col)*(spanX+float64(packing.gap)), float64(row)*(spanY+float64(packing.gap))
		if packing.towerSide == 0 && col > 0 {
			x += 3
		}
		if packing.towerSide == 0 && row > 0 {
			y += 3
		}
		shift(copy.entities, x-math.Floor(minimum.x), y-math.Floor(minimum.y), 0)
		if packing.radius > 0 {
			shift(copy.entities, -x-math.Floor(spanX/2)+float64(packing.tangent), -y-spanY+1-float64(packing.radius), 0)
			rotatePlacedQuarter(copy.entities, i)
		}
		b.all = append(b.all, copy.entities...)
		b.machineLines = append(b.machineLines, copy.lines...)
		b.transportRoutes = append(b.transportRoutes, copy.routes...)
		for j, route := range copy.routes {
			if route.isMachineDirect() {
				continue
			}
			cell, boundary := i, 0
			if route.from == nil {
				cell, boundary = -1, -1
			}
			if route.to == nil {
				cell, boundary = -1, 1
			}
			if boundary != 0 {
				key, exists := itemIndex[route.edge.ItemID]
				if !exists {
					key = len(itemIndex)
					itemIndex[route.edge.ItemID] = key
				}
				if packing.bankSize > 0 && packing.splitMask&(1<<key) != 0 {
					cell = i / packing.bankSize
				}
			}
			key := periodicNetworkKey{cell, route.edge.ItemID, boundary}
			net := byKey[key]
			if net == nil {
				net = &periodicNetwork{key: key}
				byKey[key] = net
				nets = append(nets, net)
			}
			net.routes = append(net.routes, route)
			for side, end := range copy.ends[j] {
				if end == 0 {
					continue
				}
				port := copy.taps[end-1]
				route.machineEnds[side] = port.arm
				if !slices.ContainsFunc(net.taps[side], func(other machineDirectPort) bool { return other.tip == port.tip && other.sample == port.sample }) {
					net.taps[side] = append(net.taps[side], port)
				}
			}
		}
	}
	_, maximum := bounds(b.all)
	if packing.radius > 0 {
		return vector{}, nets
	}
	switch packing.towerSide {
	case 0:
		if packing.columns < 2 || rows < 2 {
			return vector{-4, math.Round(maximum.y / 2), 0}, nets
		}
		tower.x, tower.y = spanX+1, spanY+1
	case 1:
		tower.x, tower.y = -4, math.Round(maximum.y/2)
	case 2:
		tower.x, tower.y = math.Round(maximum.x/2), -4
	default:
		tower.x, tower.y = math.Round(maximum.x/2), maximum.y+4
	}
	return tower, nets
}

// buildPeriodicStation 只接收实际装成的候选，调用者继续执行公共落位和终检。
func (b *builder) buildPeriodicStation(ctx context.Context, input *PreparedInput, config contract.StationConfig) error {
	plan, err := b.planPeriodicStation(ctx, input)
	if err != nil {
		return err
	}
	if err = b.assemblePeriodicPlan(ctx, config, plan); err != nil {
		return err
	}
	b.zones = planZones(input.request.Plan)
	b.denseSpatial, b.connectedGlobalPower = true, true
	return b.placeStationCellOnSurface(ctx, input, []denseSpatialUnit{{entities: b.all}})
}

// assemblePeriodicPlan 仅装配一个有自己真实塔口的重复机组，整厂接合时可复用其实体模板。
func (b *builder) assemblePeriodicPlan(ctx context.Context, config contract.StationConfig, plan periodicPlan) error {
	// 较近的机槽先按实际最短臂长度筛选，再由公共实际盒和球面跨度复检。
	layouts := searchMachineDirectLayouts(context.WithValue(ctx, periodicShortReachKey{}, .76), plan.facts.prototypes, plan.wires, b.setting)
	var raw []machineDirectTerminal
	for _, route := range plan.routes {
		if route.from == nil {
			raw = append(raw, machineDirectTerminal{route: route, row: plan.facts.names[route.to], rate: route.rate})
		}
	}
	groups := periodicRawRailGroups(raw)
	type tileSeed struct {
		layout machineDirectLayout
		rail   bool
	}
	var seeds []tileSeed
	if len(groups) > 0 {
		compactCtx := context.WithValue(ctx, machineDirectCompactSearchKey{}, machineDirectCompactSearch{span: 12, groups: groups})
		compact := searchMachineDirectLayouts(compactCtx, plan.facts.prototypes, plan.wires, b.setting)
		for _, layout := range compact[:min(4, len(compact))] {
			seeds = append(seeds, tileSeed{layout, true})
		}
	}
	for _, layout := range layouts[:min(8, len(layouts))] {
		seeds = append(seeds, tileSeed{layout, false})
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	bestScore := math.Inf(1)
	var best *builder
	var bestTile periodicTile
	var bestPacking periodicPacking
	var last error
	var choices []periodicRankedPacking
	var ranked, routed int
	for _, seed := range seeds {
		for _, reverseOrder := range []bool{false, true} {
			tile, err := b.buildPeriodicTile(ctx, plan, seed.layout, reverseOrder, seed.rail)
			if err != nil {
				last = err
				continue
			}
			slotsByShape := map[periodicPacking]uint16{}
			packings := periodicPackings(plan.copies)
			if periodicSeamMergeLocal(ctx) {
				packings = periodicSeamLocalPackings(plan, b.logistics.beltCapacity, packings)
			}
			for _, packing := range packings {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				work := *b
				tower, nets := work.periodicPlace(tile.clone(), plan.copies, packing)
				ranked++
				if _, ok := b.rankPeriodicPacking(&work, tower, nets, config, 4095); !ok {
					continue
				}
				shape := packing
				shape.bankSize, shape.splitMask = 0, 0
				mask, known := slotsByShape[shape]
				if !known {
					mask, err = work.periodicGroundPorts(ctx, tower, config)
					slotsByShape[shape] = mask
				}
				if mask == 0 {
					if err != nil {
						last = err
					}
					continue
				}
				if estimate, ok := b.rankPeriodicPacking(&work, tower, nets, config, mask); ok {
					choices = append(choices, periodicRankedPacking{tile: tile, packing: packing, estimate: estimate, mask: mask})
				}
			}
		}
	}
	sortPeriodicRankedPackings(choices)
	const primaryRoutingBudget = 48
	for i, choice := range choices {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if i >= primaryRoutingBudget && (best != nil || i >= 2*primaryRoutingBudget) {
			break
		}
		work := *b
		tower, nets := work.periodicPlace(choice.tile.clone(), plan.copies, choice.packing)
		if periodicEnvelope(work.all)+float64(len(work.all)) >= bestScore {
			continue
		}
		routed++
		if err := work.connectPeriodicStation(ctx, config, tower, nets, choice.packing.order, choice.mask); err != nil {
			last = err
			continue
		}
		score := periodicEnvelope(work.all) + float64(len(work.all))
		if score >= bestScore {
			continue
		}
		records, _, _, err := work.records()
		if err == nil {
			err = checkPeriodicPlanar(ctx, records)
		}
		if err != nil {
			last = err
			continue
		}
		best, bestScore = &work, score
		bestTile, bestPacking = choice.tile, choice.packing
	}
	if best == nil {
		return periodicUnsupported(fmt.Sprintf("局部槽或共享塔带路无解（%v）", last))
	}
	areaBefore := periodicEnvelope(best.all)
	splitStart := bestPacking
	// 对已成形的紧凑几何仅更换塔口分组，避免重复计算机槽和局部轨。
	if plan.copies > 2 && !periodicSeamMergeLocal(ctx) {
		choices = choices[:0]
		itemSet := map[int]bool{}
		work := *b
		tower, _ := work.periodicPlace(bestTile.clone(), plan.copies, bestPacking)
		portMask, err := work.periodicGroundPorts(ctx, tower, config)
		if err != nil {
			return err
		}
		for _, route := range plan.routes {
			if route.from == nil || route.to == nil {
				itemSet[route.edge.ItemID] = true
			}
		}
		for mask := uint16(0); mask < uint16(1<<min(len(itemSet), 5)); mask++ {
			for _, bank := range []int{(plan.copies + 1) / 2, 1} {
				if mask == 0 && bank == 1 {
					continue
				}
				packing := splitStart
				packing.bankSize, packing.splitMask = bank, mask
				work := *b
				tower, nets := work.periodicPlace(bestTile.clone(), plan.copies, packing)
				ranked++
				if estimate, ok := b.rankPeriodicPacking(&work, tower, nets, config, portMask); ok {
					choices = append(choices, periodicRankedPacking{tile: bestTile, packing: packing, estimate: estimate, mask: portMask})
				}
			}
		}
		sortPeriodicRankedPackings(choices)
		for _, choice := range choices[:min(12, len(choices))] {
			for order := range 3 {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				work := *b
				tower, nets := work.periodicPlace(choice.tile.clone(), plan.copies, choice.packing)
				routed++
				if err := work.connectPeriodicStation(ctx, config, tower, nets, order, choice.mask); err != nil {
					continue
				}
				area := periodicEnvelope(work.all)
				if area > areaBefore || len(work.all) >= len(best.all) {
					continue
				}
				records, _, _, err := work.records()
				if err != nil || checkPeriodicPlanar(ctx, records) != nil {
					continue
				}
				best = &work
			}
		}
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{
		RuleID: "periodic-routing-budget", Status: "passed",
		Message: fmt.Sprintf("%d 个周期几何与分组预估，%d 次完整接线尝试", ranked, routed),
	})
	b.all, b.machineLines, b.transportRoutes, b.stationLinks = best.all, best.machineLines, best.transportRoutes, best.stationLinks
	b.compactPeriodicTracks(ctx)
	return ctx.Err()
}

func periodicEnvelope(entities []*placed) float64 {
	low, high := bounds(entities)
	return (math.Ceil(high.x) - math.Floor(low.x) + 1) * (math.Ceil(high.y) - math.Floor(low.y) + 1)
}

func periodicPackings(copies int) []periodicPacking {
	root := int(math.Ceil(math.Sqrt(float64(copies))))
	var result []periodicPacking
	if copies <= 4 {
		for rotation := range 4 {
			for radius := 1; radius <= 4; radius++ {
				for tangent := 2; tangent <= 6; tangent += 2 {
					result = append(result, periodicPacking{columns: copies, rotation: rotation, towerSide: 1, radius: radius, tangent: tangent})
				}
			}
		}
	}
	for _, columns := range []int{root, copies} {
		for rotation := range 2 {
			for side := range 4 {
				result = append(result, periodicPacking{columns: columns, gap: 1, rotation: rotation, towerSide: side})
			}
		}
	}
	if copies > 2 {
		for _, original := range slices.Clone(result) {
			if original.radius == 0 && original.towerSide != 0 {
				continue
			}
			original.bankSize = (copies + 1) / 2
			original.splitMask = ^uint16(0)
			result = append(result, original)
		}
	}
	return result
}

func checkPeriodicPlanar(ctx context.Context, records []blueprint.Building) error {
	plane := newPlanarRuleEncoding()
	for _, kind := range []RuleKind{RuleBeltDistance, RuleStaticColliders, RuleBeltCrossings, RuleBeltBuildingOccupancy, RuleInserterGeometry, RuleStationPorts} {
		if _, err := executePlanetRule(ctx, kind, Request{}, plane, records); err != nil {
			return err
		}
	}
	return nil
}
