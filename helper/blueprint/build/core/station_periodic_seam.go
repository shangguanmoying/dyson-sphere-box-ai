package build

// 文件职责：用已有周期制造、容量熔炼和真实塔口生成只经实体传送带接合的整厂候选。

import (
	"context"
	"fmt"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

const stationPeriodicSeamKind = "station-periodic-seam"

type periodicSeamTap struct {
	row         *transportRow
	arm, sample *placed
	rate, gross materialRate
}

type periodicSeamRail struct {
	item   int
	output bool
	belts  []*placed
	taps   []periodicSeamTap
}

type periodicSeamModule struct {
	entities []*placed
	lines    []*line
	routes   []*transportRoute
	rails    []periodicSeamRail
}

type periodicSeamModeKey struct{}

type periodicSeamMode struct {
	mergeLocal, routing, tileBlock, legacyPack, trim bool
	keepTangents, alternateRails, tight              bool
}

func periodicSeamMergeLocal(ctx context.Context) bool {
	mode, _ := ctx.Value(periodicSeamModeKey{}).(periodicSeamMode)
	return mode.mergeLocal
}

func periodicSeamRouting(ctx context.Context) bool {
	mode, _ := ctx.Value(periodicSeamModeKey{}).(periodicSeamMode)
	return mode.routing
}

func periodicSeamPadding(ctx context.Context) float64 {
	mode, _ := ctx.Value(periodicSeamModeKey{}).(periodicSeamMode)
	if mode.tight {
		return -1
	}
	return 2
}

type periodicSeamPackingKey struct{}
type periodicSeamPacking struct{ accept func() bool }

// periodicSeamGroundInput 只在无需原生跨纬落位的请求中共用同一地面单元。最终政策仍保留请求密度。
func periodicSeamGroundInput(input *PreparedInput) (*PreparedInput, bool) {
	if input.policy.separateBelts || input.RequiresNativeSurface() {
		return nil, false
	}
	if input.request.Density != densityDense {
		return input, true
	}
	clone := *input
	clone.request.Density = densityStandard
	policy := *input.policy
	policy.density = densityStandard
	clone.policy = &policy
	return &clone, true
}

func selectPeriodicSeamScope(input *PreparedInput, config contract.StationConfig) (periodicJoinScope, bool) {
	ground, ok := periodicSeamGroundInput(input)
	if !ok {
		return periodicJoinScope{}, false
	}
	return selectPeriodicJoinScopeWithCutInventory(ground, config, false)
}

func (b *builder) assemblePeriodicSeam(ctx context.Context, input *PreparedInput, config contract.StationConfig) error {
	ground, ok := periodicSeamGroundInput(input)
	if !ok {
		return periodicUnsupported("接缝地面单元超出共同纬带或带道约束")
	}
	scope, ok := selectPeriodicJoinScopeWithCutInventory(ground, config, false)
	if !ok {
		return periodicUnsupported("没有可统一接带的制造闭包")
	}
	if compact, ok := selectPeriodicJoinScope(ground, config); ok && compact.size < scope.size {
		if b.tryPeriodicNearPorts(ctx, ground, config, scope) {
			return nil
		}
	}
	var last error
	modes := []periodicSeamMode{
		{mergeLocal: true, tileBlock: true, trim: true},
		{mergeLocal: true, routing: true, legacyPack: true},
		{routing: true, legacyPack: true},
	}
	for _, raw := range ground.request.Plan.RawInputs {
		if exact.Cmp(itemAmount(raw), b.logistics.beltCapacity) > 0 {
			modes = append([]periodicSeamMode{
				{routing: true, legacyPack: true, trim: true, keepTangents: true, alternateRails: true, tight: true},
				{routing: true, legacyPack: true, trim: true, keepTangents: true, alternateRails: true},
				{routing: true, legacyPack: true, keepTangents: true},
			}, modes...)
			break
		}
	}
	for _, mode := range modes {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		work, err := b.newCandidateBuilder()
		if err != nil {
			return err
		}
		geometryPolicy := *b.policy
		geometryPolicy.density = densityStandard
		work.policy = &geometryPolicy
		work.flowGraph, work.logistics, work.generationCtx, work.warperStock = b.flowGraph, newLogisticsSummary(*b.flowGraph, b.setting), ctx, b.warperStock
		local := context.WithValue(ctx, periodicSeamModeKey{}, mode)
		selected := scope
		if !mode.tileBlock {
			var ok bool
			selected, ok = selectPeriodicJoinScope(ground, config)
			if !ok {
				continue
			}
		}
		if err = work.buildPeriodicSeam(local, ground, config, selected); err != nil {
			last = err
			continue
		}
		b.all, b.machineLines, b.transportRoutes, b.stationLinks = work.all, work.machineLines, work.transportRoutes, work.stationLinks
		b.zones, b.denseSpatial, b.connectedGlobalPower, b.surfaceBlocks = work.zones, work.denseSpatial, work.connectedGlobalPower, work.surfaceBlocks
		b.logistics.Checks = append(b.logistics.Checks, work.logistics.Checks...)
		return nil
	}
	return last
}

func (b *builder) buildPeriodicSeam(ctx context.Context, input *PreparedInput, config contract.StationConfig, scope periodicJoinScope) error {
	modules, err := b.preparePeriodicSeamModules(ctx, input, config, scope)
	if err != nil {
		return err
	}
	mode, _ := ctx.Value(periodicSeamModeKey{}).(periodicSeamMode)
	if mode.trim {
		for i := range modules {
			modules[i].trimPortStems()
		}
	}
	for _, module := range modules {
		b.all = append(b.all, module.entities...)
		b.machineLines = append(b.machineLines, module.lines...)
		b.transportRoutes = append(b.transportRoutes, module.routes...)
	}
	items, err := b.periodicSeamStationItems(config)
	if err != nil {
		return err
	}
	b.owner = -1
	tower := b.createStation(vector{}, items, config)
	units := make([]denseSpatialUnit, 0, len(modules)+1)
	sumArea := 0.
	for _, module := range modules {
		units = append(units, denseSpatialUnit{entities: module.entities})
		sumArea += periodicEnvelope(module.entities)
	}
	units = append(units, denseSpatialUnit{entities: []*placed{tower}})
	var rails []periodicSeamRail
	for _, module := range modules {
		rails = append(rails, module.rails...)
	}
	var solution *builder
	var last error
	attempts, successes := 0, 0
	bestScore := math.Inf(1)
	routeMode := mode
	routeMode.routing = true
	routeCtx := context.WithValue(ctx, periodicSeamModeKey{}, routeMode)
	try := func() bool {
		if attempts >= 8 || ctx.Err() != nil {
			return false
		}
		attempts++
		work, err := b.connectPeriodicSeamAt(routeCtx, config, rails, tower.a, attempts%3)
		if err != nil {
			last = err
			return false
		}
		if err = work.checkPeriodicStationMaterial(input.request.productions); err != nil {
			last = err
			return false
		}
		records, _, _, err := work.records()
		if err == nil {
			err = checkPeriodicPlanar(ctx, records)
		}
		if err != nil {
			last = err
			return false
		}
		successes++
		weight := 4.
		if mode.keepTangents {
			weight = 1
		}
		score := periodicEnvelope(work.all) + weight*float64(len(work.all))
		if score < bestScore {
			solution, bestScore = work, score
		}
		return successes >= 3
	}
	packCtx := context.WithValue(ctx, periodicSeamPackingKey{}, periodicSeamPacking{accept: try})
	if mode.legacyPack {
		packCtx = ctx
	}
	if mode, ok := periodicNearMode(ctx); ok {
		err = b.packPeriodicNearPorts(packCtx, modules, tower, items, math.Ceil(math.Sqrt(sumArea+45)*1.12), mode, try)
	} else {
		err = b.packJoinedPeriodicUnits(packCtx, units, math.Ceil(math.Sqrt(sumArea+45)*1.12))
	}
	if err != nil {
		return err
	}
	if mode.legacyPack {
		for i := 0; i < 3; i++ {
			try()
		}
	} else if solution == nil {
		try()
	}
	if solution == nil {
		if last != nil {
			return last
		}
		return periodicUnsupported("矩形候选内的实体接缝未连通")
	}
	b.all, b.transportRoutes, b.machineLines, b.stationLinks = solution.all, solution.transportRoutes, solution.machineLines, solution.stationLinks
	b.compactPeriodicTracks(ctx)
	if _, near := periodicNearMode(ctx); near {
		b.compactPeriodicNearTurns(ctx)
	}
	b.zones = planZones(input.request.Plan)
	b.denseSpatial, b.connectedGlobalPower = true, true
	b.surfaceBlocks = []surfaceBlockRange{{begin: 0, end: len(b.all)}}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "periodic-belt-seams", Status: "passed",
		Message: fmt.Sprintf("%d 个实体子厂使用共用塔，厂内各切面由同料实际传送带接合", len(modules))})
	return nil
}

// trimPortStems 保留真实首末抓取点及邻接切线，清除已不存在的本地塔引线。
func (module *periodicSeamModule) trimPortStems() {
	remove := map[*placed]bool{}
	protected := map[*placed]bool{}
	for _, r := range module.routes {
		for _, p := range r.path {
			protected[p] = true
		}
		for _, p := range r.sharedPath {
			protected[p] = true
		}
	}
	for i := range module.rails {
		rail := &module.rails[i]
		if len(rail.taps) == 0 {
			continue
		}
		if rail.output {
			end := min(len(rail.belts), slices.Index(rail.belts, rail.taps[len(rail.taps)-1].sample)+2)
			removed := rail.belts[end:]
			if slices.ContainsFunc(removed, func(p *placed) bool { return protected[p] }) {
				continue
			}
			for _, p := range removed {
				remove[p] = true
			}
			rail.belts = rail.belts[:end]
			rail.belts[end-1].output = nil
		} else {
			start := max(0, slices.Index(rail.belts, rail.taps[0].sample)-1)
			removed := rail.belts[:start]
			if slices.ContainsFunc(removed, func(p *placed) bool { return protected[p] }) {
				continue
			}
			for _, p := range removed {
				remove[p] = true
			}
			rail.belts = rail.belts[start:]
		}
	}
	module.entities = slices.DeleteFunc(module.entities, func(p *placed) bool { return remove[p] })
}

func (b *builder) connectPeriodicSeamAt(ctx context.Context, config contract.StationConfig, rails []periodicSeamRail, position vector, strategy int) (*builder, error) {
	c := newFinalizationCloner()
	c.seedPlacedGraph(b.all[:len(b.all)-1])
	work := *b
	work.all = clonePlacedSlice(c, b.all[:len(b.all)-1])
	work.machineLines = copyFinalizationSlice(c, b.machineLines, func(l *line) *line { return copyFinalizationPointer(c, l, c.buildLine) })
	work.transportRoutes = copyFinalizationSlice(c, b.transportRoutes, func(r *transportRoute) *transportRoute { return copyFinalizationPointer(c, r, c.buildTransportRoute) })
	detached := make([]periodicSeamRail, len(rails))
	for i, rail := range rails {
		detached[i] = periodicSeamRail{item: rail.item, output: rail.output, belts: clonePlacedSlice(c, rail.belts)}
		for _, tap := range rail.taps {
			nodes := clonePlacedSlice(c, []*placed{tap.arm, tap.sample})
			row := copyFinalizationPointer(c, tap.row, c.buildTransportRow)
			detached[i].taps = append(detached[i].taps, periodicSeamTap{row, nodes[0], nodes[1], tap.rate, tap.gross})
		}
	}
	networks, err := work.planPeriodicSeamNetworks(ctx, detached)
	if err != nil {
		return nil, err
	}
	slotMask, err := work.periodicGroundPorts(ctx, position, config)
	if err != nil {
		return nil, err
	}
	for _, net := range networks {
		work.transportRoutes = append(work.transportRoutes, net.routes...)
	}
	if err = work.connectPeriodicStation(ctx, config, position, networks, strategy, slotMask); err != nil {
		return nil, err
	}
	work.prunePeriodicSeamFreeTails()
	return &work, nil
}

// periodicSeamLocalPackings 只有超过单带毛流的切面才在子厂内拆口，避免每个单元都装独立长引线。
func periodicSeamLocalPackings(plan periodicPlan, capacity materialRate, original []periodicPacking) []periodicPacking {
	indices := map[int]int{}
	rates := map[int]materialRate{}
	for _, route := range plan.routes {
		if route.from != nil && route.to != nil {
			continue
		}
		item := route.edge.ItemID
		if _, ok := indices[item]; !ok {
			indices[item] = len(indices)
		}
		rates[item] = exact.Add(rates[item], exact.Mul(route.rate, exact.Int(int64(plan.copies))))
	}
	mask := uint16(0)
	for item, rate := range rates {
		if exact.Cmp(rate, capacity) > 0 {
			mask |= 1 << indices[item]
		}
	}
	seen := map[periodicPacking]bool{}
	var result []periodicPacking
	for _, p := range original {
		p.bankSize, p.splitMask = 0, mask
		if mask != 0 {
			p.bankSize = max(1, (plan.copies+1)/2)
		}
		if !seen[p] {
			seen[p] = true
			result = append(result, p)
		}
	}
	return result
}

// prunePeriodicSeamFreeTails 删除拆组后的空带尾，保留所有路线采样节点和实塔径向带。
func (b *builder) prunePeriodicSeamFreeTails() {
	used := map[*placed]bool{}
	for _, r := range b.transportRoutes {
		for _, p := range r.path {
			used[p] = true
		}
		for _, p := range r.sharedPath {
			used[p] = true
		}
	}
	for _, link := range b.stationLinks {
		used[link.head] = true
		for _, p := range link.path {
			used[p] = true
		}
	}
	for _, p := range b.all {
		if p.record.ItemID >= 2011 && p.record.ItemID <= 2014 {
			used[p.input], used[p.output] = true, true
		}
	}
	discard := func(p *placed) bool { return p != nil && surfaceIsBelt(p.record.ItemID) && !used[p] }
	for _, p := range b.all {
		if !discard(p) && surfaceIsBelt(p.record.ItemID) && discard(p.output) {
			p.output = nil
		}
	}
	b.all = slices.DeleteFunc(b.all, discard)
}

func (b *builder) periodicSeamStationItems(config contract.StationConfig) ([]stationItem, error) {
	var items []stationItem
	roles := map[int]bool{}
	seen := map[int]bool{}
	for _, edge := range b.flowGraph.Edges {
		if edge.FlowKind == "internal" {
			continue
		}
		if edge.FlowKind != "external-input" && edge.FlowKind != "target-output" {
			return nil, periodicUnsupported("接缝候选不接受副产或混料库存")
		}
		provide := edge.FlowKind == "target-output"
		if seen[edge.ItemID] {
			if roles[edge.ItemID] != provide {
				return nil, periodicUnsupported("同一外部物品配置相反塔角色")
			}
			continue
		}
		seen[edge.ItemID], roles[edge.ItemID] = true, provide
		items = append(items, stationItem{id: edge.ItemID, provide: provide})
	}
	if !(stationInventory{config.ItemSlots, b.warperStock}).fits(items) {
		return nil, periodicUnsupported("共同塔库存槽不足")
	}
	return items, nil
}

func (b *builder) preparePeriodicSeamModules(ctx context.Context, input *PreparedInput, config contract.StationConfig, scope periodicJoinScope) ([]periodicSeamModule, error) {
	for _, p := range input.request.productions {
		if p.Capacity == nil || p.IncreasePoints != 0 {
			return nil, periodicUnsupported("接缝要求已知无喷涂毛容量")
		}
	}
	plan, err := b.planPeriodicStationScope(ctx, input, scope.owners, scope.copies, scope.size)
	if err != nil {
		return nil, err
	}
	var modules []periodicSeamModule
	mode, _ := ctx.Value(periodicSeamModeKey{}).(periodicSeamMode)
	byCopies := map[int]*finalizationEvidence{}
	for remaining := scope.copies; remaining > 0; {
		chunks := (remaining + periodicModuleCopies - 1) / periodicModuleCopies
		count := (remaining + chunks - 1) / chunks
		remaining -= count
		var work *builder
		if stored := byCopies[count]; stored != nil {
			work = stored.validationView(newFinalizationCloner())
		} else {
			work, err = b.newCandidateBuilder()
			if err != nil {
				return nil, err
			}
			work.generationCtx, work.flowGraph, work.warperStock = ctx, b.flowGraph, b.warperStock
			work.logistics = newLogisticsSummary(*b.flowGraph, b.setting)
			part := plan
			part.copies = count
			if mode.tileBlock {
				if near, ok := periodicNearMode(ctx); ok {
					err = work.buildPeriodicNearTileBlock(ctx, part, near)
				} else {
					err = work.buildPeriodicSeamTileBlock(ctx, part)
				}
			} else {
				err = work.assemblePeriodicPlan(ctx, config, part)
			}
			if err != nil {
				return nil, err
			}
			byCopies[count] = captureFinalizationEvidence(work, newFinalizationCloner())
		}
		module, err := detachPeriodicSeamModule(work.all, work.machineLines, work.transportRoutes, work.stationLinks)
		if err != nil {
			return nil, err
		}
		modules = append(modules, module)
	}
	built := map[int]bool{}
	for owner := range scope.owners {
		built[owner] = true
	}
	smelters, err := b.periodicSmelterLayouts(input, scope)
	if err != nil {
		return nil, err
	}
	for _, group := range smelters {
		groups := [][]periodicSmelterBanks{{group}}
		if near, ok := periodicNearMode(ctx); ok && near.splitBanks {
			groups = splitPeriodicNearBanks(group)
		}
		var builtUnits []periodicSeamModule
		for _, one := range groups {
			work, err := b.buildJoinedSmelterUnit(ctx, config, one)
			if err != nil {
				break
			}
			module, err := detachPeriodicSeamModule(work.all, work.machineLines, nil, work.stationLinks)
			if err != nil {
				return nil, err
			}
			builtUnits = append(builtUnits, module)
		}
		if len(builtUnits) != len(groups) {
			continue
		}
		built[group.owner] = true
		modules = append(modules, builtUnits...)
	}
	ordinary, err := b.newCandidateBuilder()
	if err != nil {
		return nil, err
	}
	ordinary.flowGraph, ordinary.generationCtx, ordinary.warperStock = b.flowGraph, ctx, b.warperStock
	ordinary.logistics = newLogisticsSummary(*b.flowGraph, b.setting)
	units, err := ordinary.assemblePeriodicOrdinaryUnits(ctx, input, config, built)
	if err != nil {
		return nil, err
	}
	for _, unit := range units {
		all := map[*placed]bool{}
		for _, p := range unit.entities {
			all[p] = true
		}
		var lines []*line
		var links []stationTransportLink
		for _, line := range ordinary.machineLines {
			if all[line.machines[0]] {
				lines = append(lines, line)
			}
		}
		for _, link := range ordinary.stationLinks {
			if all[link.tower] {
				links = append(links, link)
			}
		}
		module, err := detachPeriodicSeamModule(unit.entities, lines, nil, links)
		if err != nil {
			return nil, err
		}
		modules = append(modules, module)
	}
	return modules, nil
}

func detachPeriodicSeamModule(entities []*placed, lines []*line, routes []*transportRoute, links []stationTransportLink) (periodicSeamModule, error) {
	remove := map[*placed]bool{}
	for _, p := range entities {
		if surfaceIsStation(p.record.ItemID) {
			remove[p] = true
		}
	}
	for _, link := range links {
		for _, p := range link.path {
			remove[p] = true
		}
		if link.output {
			link.head.output = nil
		}
	}
	module := periodicSeamModule{entities: slices.DeleteFunc(slices.Clone(entities), func(p *placed) bool { return remove[p] })}
	into := map[*placed]*placed{}
	for _, p := range module.entities {
		if surfaceIsBelt(p.record.ItemID) && p.output != nil && surfaceIsBelt(p.output.record.ItemID) {
			into[p.output] = p
		}
	}
	rails := map[*placed]int{}
	addRail := func(item int, output bool, start *placed, tap periodicSeamTap) error {
		if start == nil || tap.sample == nil {
			return periodicUnsupported("子厂缺少真实物料带取放点")
		}
		if output {
			for steps := 0; into[start] != nil; steps++ {
				if steps > len(module.entities) {
					return periodicUnsupported("子厂出货轨存在环路")
				}
				start = into[start]
			}
		}
		index, exists := rails[start]
		if !exists {
			rail := periodicSeamRail{item: item, output: output}
			for p := start; p != nil && surfaceIsBelt(p.record.ItemID); p = p.output {
				if len(rail.belts) > len(module.entities) {
					return periodicUnsupported("子厂接缝轨存在环路")
				}
				rail.belts = append(rail.belts, p)
			}
			index = len(module.rails)
			rails[start] = index
			module.rails = append(module.rails, rail)
		}
		rail := &module.rails[index]
		if rail.item != item || rail.output != output || !slices.Contains(rail.belts, tap.sample) {
			return periodicUnsupported("子厂管线未对应独立同料带")
		}
		for i, existing := range rail.taps {
			if existing.arm == tap.arm {
				rail.taps[i].rate = exact.Add(rail.taps[i].rate, tap.rate)
				rail.taps[i].gross = exact.Add(rail.taps[i].gross, tap.gross)
				return nil
			}
		}
		rail.taps = append(rail.taps, tap)
		return nil
	}
	for _, route := range routes {
		if route.from != nil && route.to != nil {
			module.routes = append(module.routes, route)
			continue
		}
		output := route.to == nil
		row, arm, start := route.to, route.machineEnds[1], route.start
		if output {
			row, arm, start = route.from, route.machineEnds[0], route.end
		}
		if row == nil || arm == nil {
			return periodicSeamModule{}, periodicUnsupported("周期单元丢失切面端点")
		}
		sample := arm.input
		if output {
			sample = arm.output
		}
		if err := addRail(route.edge.ItemID, output, start, periodicSeamTap{row, arm, sample, route.rate, route.rate}); err != nil {
			return periodicSeamModule{}, err
		}
	}
	for _, line := range lines {
		if line.machineDirect {
			module.lines = append(module.lines, line)
			continue
		}
		p, r := line.info, line.recipe
		stampPeriodicLinePattern(line)
		for _, machine := range line.machines {
			single := periodicSeamLine(line, machine)
			row := &transportRow{owner: machine.owner, count: 1, info: p, recipe: r, line: single}
			module.lines = append(module.lines, single)
			for side, tracks := range [][][]*placed{line.inputs, line.outputRows()} {
				items := r.Items
				net, gross := p.netInputs, p.facts.ConfiguredGrossInputs
				if side == 1 {
					items, net, gross = r.Results, p.netOutputs, p.facts.ConfiguredGrossOutputs
				}
				for i, track := range tracks {
					if i >= len(items) || len(track) == 0 {
						return periodicSeamModule{}, periodicUnsupported("普通产线缺少配方短轨")
					}
					item := items[i]
					var arm, sample *placed
					for _, candidate := range line.all {
						end, other := candidate.output, candidate.input
						if side == 1 {
							end, other = candidate.input, candidate.output
						}
						if end == machine && candidate.record.ItemID >= 2011 && candidate.record.ItemID <= 2014 && slices.Contains(track, other) {
							if arm != nil {
								return periodicSeamModule{}, periodicUnsupported("当前接缝需要单臂物料端")
							}
							arm, sample = candidate, other
						}
					}
					if arm == nil {
						return periodicSeamModule{}, periodicUnsupported("普通产线没有独立实体取放臂")
					}
					arm.record.FilterID = int16(item)
					start := sample
					for into[start] != nil && slices.Contains(track, into[start]) {
						start = into[start]
					}
					n := exact.Int(int64(p.MachineCount))
					tap := periodicSeamTap{row, arm, sample, exact.MustQuo(net[item], n), exact.MustQuo(gross[item], n)}
					if err := addRail(item, side == 1, start, tap); err != nil {
						return periodicSeamModule{}, err
					}
				}
			}
		}
	}
	for i := range module.rails {
		rail := &module.rails[i]
		slices.SortStableFunc(rail.taps, func(a, c periodicSeamTap) int {
			return slices.Index(rail.belts, a.sample) - slices.Index(rail.belts, c.sample)
		})
	}
	return module, nil
}

// stampPeriodicLinePattern 标注共用地面布局的真实列型，供密度报告读取。
func stampPeriodicLinePattern(l *line) {
	if len(l.machines) == 0 {
		return
	}
	a := l.machines[0].a
	sameX, sameY := true, true
	for _, p := range l.machines {
		sameX = sameX && math.Abs(p.a.x-a.x) < 1e-6 && math.Abs(p.a.z-a.z) < 1e-6
		sameY = sameY && math.Abs(p.a.y-a.y) < 1e-6 && math.Abs(p.a.z-a.z) < 1e-6
	}
	pattern := ""
	if len(l.machines) == 1 {
		pattern = "single-machine"
	} else if sameX || sameY {
		pattern = "single-row"
	}
	for _, p := range l.machines {
		if p.densityPattern == "" {
			p.densityPattern = pattern
		}
	}
}

func periodicSeamLine(source *line, machine *placed) *line {
	return &line{info: source.info, recipe: source.recipe, machines: []*placed{machine}, machineDirect: true}
}

func periodicSeamOwnerNodes(graph *quant.FlowGraph) map[int]string {
	result := map[int]string{}
	for _, node := range graph.Nodes {
		if node.Kind == "production" {
			result[node.ProductionIndex] = node.ID
		}
	}
	return result
}
