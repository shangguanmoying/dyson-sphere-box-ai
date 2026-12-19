package build

// 文件职责：在完整规范图中找可重复制造子图，将余下生产通过真实本地供需塔接合。

import (
	"context"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/helper/blueprint/build/shared/stationlayout"
)

const stationPeriodicJoinedKind = "station-periodic-joined"
const periodicModuleCopies = 4

type periodicJoinScope struct {
	owners       map[int]bool
	copies, size int
}

// selectPeriodicJoinScope 从同类型制造节点的上游闭包推比例。塔库存会限制闭包的终点。
func selectPeriodicJoinScope(input *PreparedInput, config contract.StationConfig) (periodicJoinScope, bool) {
	return selectPeriodicJoinScopeWithCutInventory(input, config, true)
}

func selectPeriodicJoinScopeWithCutInventory(input *PreparedInput, config contract.StationConfig, requireInventory bool) (periodicJoinScope, bool) {
	if input.request.Density != densityStandard || input.RequiresNativeSurface() || !periodicStationRequest(input) || stationPeriodicEligible(input) {
		return periodicJoinScope{}, false
	}
	p := input.request.productions
	graph := input.graph
	if graph == nil {
		return periodicJoinScope{}, false
	}
	owners := map[string]int{}
	for _, node := range graph.Nodes {
		if node.Kind == "production" {
			owners[node.ID] = node.ProductionIndex
		}
	}
	parents := map[int][]int{}
	external := map[int]bool{}
	for _, edge := range graph.Edges {
		from, source := owners[edge.SourceNodeID]
		to, target := owners[edge.TargetNodeID]
		if source && target && edge.FlowKind == "internal" {
			parents[to] = append(parents[to], from)
		}
		if edge.FlowKind != "internal" {
			external[edge.ItemID] = true
		}
	}
	best := periodicJoinScope{}
	bestMachines := 0
	for _, terminal := range graph.ProductionOrder {
		if !periodicStationProduction(p[terminal]) {
			continue
		}
		chosen := map[int]bool{terminal: true}
		queue := []int{terminal}
		for i := 0; i < len(queue); i++ {
			for _, parent := range parents[queue[i]] {
				if chosen[parent] || p[parent].MachineType != p[terminal].MachineType || !periodicStationProduction(p[parent]) {
					continue
				}
				chosen[parent] = true
				queue = append(queue, parent)
			}
		}
		if len(chosen) < 2 || len(chosen) == len(p) {
			continue
		}
		var productions []productionLine
		for _, id := range queue {
			productions = append(productions, p[id])
		}
		copies, size := periodicRepeatCount(productions)
		if copies < 2 || copies > periodicMaxCopies || size > machineDirectMaxRows || copies*size <= bestMachines {
			continue
		}
		inputs, outputs := map[int]bool{}, map[int]bool{}
		hasCut := false
		mixedStock := false
		for _, edge := range graph.Edges {
			from, source := owners[edge.SourceNodeID]
			to, target := owners[edge.TargetNodeID]
			insideFrom, insideTo := source && chosen[from], target && chosen[to]
			if source && target && !(insideFrom && insideTo) && external[edge.ItemID] {
				mixedStock = true
				break
			}
			if insideFrom == insideTo {
				continue
			}
			hasCut = hasCut || source && target
			if insideFrom {
				outputs[edge.ItemID] = true
			} else {
				inputs[edge.ItemID] = true
			}
		}
		if mixedStock {
			continue
		}
		// 供货与需求分库存。相反方向的同料或多种出口留给其他候选。
		separated := true
		for item := range outputs {
			if inputs[item] {
				separated = false
			}
		}
		for item := range outputs {
			inputs[item] = true
		}
		warpers := 0
		if input.request.Setting.RequestStationWarpers {
			warpers = 1
		}
		if !hasCut || !separated || len(outputs) != 1 || requireInventory && !stationCapacityAllows(config, len(inputs), warpers, inputs) {
			continue
		}
		best = periodicJoinScope{chosen, copies, size}
		bestMachines = copies * size
	}
	return best, bestMachines > 0
}

func (b *builder) assembleJoinedPeriodicStation(ctx context.Context, input *PreparedInput, config contract.StationConfig) error {
	scope, ok := selectPeriodicJoinScope(input, config)
	if !ok {
		return periodicUnsupported("可信图中没有可接合的重复子图")
	}
	for _, p := range input.request.productions {
		if p.IncreasePoints != 0 || p.Capacity == nil {
			return periodicUnsupported("接合组件需要独立的无喷涂带口")
		}
	}
	recycle, err := denseBlackboxHasMachineRecycle(input.request.productions, input.dataset)
	if err != nil {
		return err
	}
	if recycle {
		return periodicUnsupported("接合组件含有本地回流")
	}
	plan, err := b.planPeriodicStationScope(ctx, input, scope.owners, scope.copies, scope.size)
	if err != nil {
		return err
	}
	var units []denseSpatialUnit
	templateByCopies := map[int]*finalizationEvidence{}
	for remaining := scope.copies; remaining > 0; {
		// 按均分子组复制已接好的实体，避免给最后一个单元单独建塔。
		modules := (remaining + periodicModuleCopies - 1) / periodicModuleCopies
		count := (remaining + modules - 1) / modules
		remaining -= count
		template := templateByCopies[count]
		var module *builder
		if template != nil {
			module = template.validationView(newFinalizationCloner())
		} else {
			module, err = b.newCandidateBuilder()
			if err != nil {
				return err
			}
			module.generationCtx, module.flowGraph, module.warperStock = ctx, b.flowGraph, b.warperStock
			module.logistics = newLogisticsSummary(*b.flowGraph, b.setting)
			part := plan
			part.copies = count
			if err = module.assemblePeriodicPlan(ctx, config, part); err != nil {
				return err
			}
			templateByCopies[count] = captureFinalizationEvidence(module, newFinalizationCloner())
			b.logistics.Checks = append(b.logistics.Checks, module.logistics.Checks...)
		}
		b.all = append(b.all, module.all...)
		b.machineLines = append(b.machineLines, module.machineLines...)
		b.transportRoutes = append(b.transportRoutes, module.transportRoutes...)
		b.stationLinks = append(b.stationLinks, module.stationLinks...)
		units = append(units, denseSpatialUnit{entities: module.all})
	}
	smelting, built, err := b.buildJoinedSmelterUnits(ctx, input, config, scope)
	if err != nil {
		return err
	}
	units = append(units, smelting...)
	for owner := range scope.owners {
		built[owner] = true
	}
	ordinary, err := b.assemblePeriodicOrdinaryUnits(ctx, input, config, built)
	if err != nil {
		return err
	}
	units = append(units, ordinary...)
	b.restrictJoinedStationStock(config)
	sumArea, short := 0., 0.
	for _, unit := range units {
		minimum, maximum := bounds(unit.entities)
		w, h := math.Ceil(maximum.x)-math.Floor(minimum.x)+1, math.Ceil(maximum.y)-math.Floor(minimum.y)+1
		sumArea += (w + 2) * (h + 2)
		short = max(short, min(w, h))
	}
	height := max(short+2, math.Ceil(math.Sqrt(sumArea)*1.15))
	if err = b.packJoinedPeriodicUnits(ctx, units, height); err != nil {
		return err
	}
	b.compactPeriodicTracks(ctx)
	b.zones = planZones(input.request.Plan)
	b.denseSpatial, b.connectedGlobalPower = true, true
	return nil
}

// assemblePeriodicOrdinaryUnits 使用正规塔行及普通逐机证据，保留完整工况的上游和切面外产线。
func (b *builder) assemblePeriodicOrdinaryUnits(ctx context.Context, input *PreparedInput, config contract.StationConfig, built map[int]bool) ([]denseSpatialUnit, error) {
	if len(built) == len(input.request.productions) {
		return nil, nil
	}
	work, err := b.newCandidateBuilder()
	if err != nil {
		return nil, err
	}
	work.generationCtx, work.flowGraph, work.warperStock = ctx, b.flowGraph, b.warperStock
	work.logistics = newLogisticsSummary(*b.flowGraph, b.setting)
	work.denseSpatial = true
	prepared, err := prepareStationLayoutInput(ctx, input.request, input.dataset, b.setting, b.flowGraph)
	if err != nil {
		return nil, err
	}
	field, err := stationlayout.PlanField(ctx, prepared, config)
	if err != nil {
		return nil, err
	}
	if err = stationlayout.Validate(ctx, prepared, field, config); err != nil {
		return nil, err
	}
	// 规范产能按完整工况创建，只跳过周期子图已实体化的生产组。
	for i := range field.Zones {
		zone := &field.Zones[i]
		zone.Productions = slices.DeleteFunc(zone.Productions, func(p contract.StationProductionPlan) bool { return built[p.Index] })
	}
	rows, routes, err := work.assembleDenseStationRows(ctx, prepared, input.request.productions, field, config, 40, false)
	if err != nil {
		return nil, err
	}
	var units []denseSpatialUnit
	for begin := 0; begin < len(rows); {
		last := begin + 1
		ports := len(rows[begin].routes)
		owner := rows[begin].line.machines[0].owner
		roles := map[int]bool{}
		for _, id := range rows[begin].routes {
			r := routes[id]
			roles[r.item] = r.output
		}
		for last < len(rows) && ports+len(rows[last].routes) <= 12 {
			next := rows[last].line.machines[0].owner
			// 同类单进单出熔炼共享一塔，其余产线各自保留角色和辅助路径。
			a, c := input.request.productions[owner], input.request.productions[next]
			if next != owner && (a.MachineType != 1 || c.MachineType != 1 || len(rows[last].routes) != 2) {
				break
			}
			union := make(map[int]bool, len(roles))
			for item, role := range roles {
				union[item] = role
			}
			conflict := false
			for _, id := range rows[last].routes {
				r := routes[id]
				if role, ok := union[r.item]; ok && role != r.output {
					conflict = true
					break
				}
				union[r.item] = r.output
			}
			if conflict || len(union) > config.ItemSlots {
				break
			}
			roles = union
			ports += len(rows[last].routes)
			last++
		}
		module, err := work.buildProductionStationBlock(ctx, rows[begin:last], routes, config)
		if err != nil {
			return nil, err
		}
		b.all = append(b.all, module.all...)
		b.machineLines = append(b.machineLines, module.machineLines...)
		b.stationLinks = append(b.stationLinks, module.stationLinks...)
		units = append(units, denseSpatialUnit{entities: module.all})
		begin = last
	}
	if len(units) == 0 {
		return nil, periodicUnsupported("切面另一侧没有实体站点")
	}
	return units, nil
}

// restrictJoinedStationStock 的厂内中间物只走本地物流。原料和成品保留真实的外部供需角色。
func (b *builder) restrictJoinedStationStock(config contract.StationConfig) {
	if !config.DualRoleFields {
		return
	}
	external := map[int]bool{}
	for _, edge := range b.flowGraph.Edges {
		if edge.FlowKind != "internal" {
			external[edge.ItemID] = true
		}
	}
	for _, p := range b.all {
		if !surfaceIsStation(p.record.ItemID) {
			continue
		}
		remote := false
		warper := -1
		for slot := range config.ItemSlots {
			item := int(p.record.Parameters[6*slot])
			if item > 0 && item != spaceWarperID && !external[item] {
				p.record.Parameters[6*slot+2] = 0
			}
			if item == spaceWarperID && p.record.Parameters[6*slot+1] == 0 {
				warper = slot
			}
			remote = remote || item != spaceWarperID && p.record.Parameters[6*slot+2] != 0
		}
		if !remote && warper >= 0 {
			clear(p.record.Parameters[warper*6 : warper*6+6])
		}
	}
}
