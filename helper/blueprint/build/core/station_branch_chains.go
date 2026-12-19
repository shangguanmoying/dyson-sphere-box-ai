package build

// 文件职责：普通塔内将可逐列直递的两个相邻工序作为刚体落位，其余边继续走公共料带网络。
// 边界：保留喷涂及外部设施，不转写规范路线或设备能力；局部试排失败可继续使用已装好的真实传送带。

import (
	"context"
	"math"
	"sort"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// stationBranchChainsEligible 只为真正存在不同生产者汇入同一工序的普通塔请求枚举候选。
func stationBranchChainsEligible(input *PreparedInput) bool {
	req := input.request
	if req.Density != densityStandard || input.policy.separateBelts || input.RequiresNativeSurface() || req.Setting.UseMixed ||
		req.Setting.EnableIntermediateBuffer || req.Setting.EnableFlowMonitor || len(req.productions) < 3 || len(req.Plan.Leftovers) != 0 {
		return false
	}
	inputs := map[string]string{}
	for _, edge := range input.graph.Edges {
		if edge.FlowKind != "internal" {
			continue
		}
		if prior := inputs[edge.TargetNodeID]; prior != "" && prior != edge.SourceNodeID {
			return true
		}
		inputs[edge.TargetNodeID] = edge.SourceNodeID
	}
	return false
}

// branchDirectCandidates 只挑需要一个实际源端、一个实际宿端且满载匹配的物料边。
// 末级仍须喷涂的输入保留实体料带。公共串供已接管的份额也保留既有拓扑。
func (b *builder) branchDirectCandidates() ([]*transportRoute, map[*transportRow]bool) {
	if b.policy == nil || !b.policy.branchChains {
		return nil, nil
	}
	incoming := map[denseMaterialInputKey]int{}
	for _, route := range b.transportRoutes {
		if route.to != nil && route.inputRole == recipeInputRole {
			incoming[denseMaterialInputKey{route.to, route.edge.ItemID}]++
		}
	}
	var routes []*transportRoute
	rows := map[*transportRow]bool{}
	for _, route := range b.transportRoutes {
		from, to, item := route.from, route.to, route.edge.ItemID
		if from == nil || to == nil || from == to || rows[from] || rows[to] || route.edge.FlowKind != "internal" ||
			route.inputRole != recipeInputRole || !exact.IsPositive(route.rate) || incoming[denseMaterialInputKey{to, item}] != 1 ||
			len(from.outputs) != 1 || len(from.recipe.Results) != 1 || from.recipe.Results[0] != item ||
			from.count <= 0 || from.count != to.count || to.info.IncreasePoints != 0 || recipeHasMachineRecycle(from.recipe) || recipeHasMachineRecycle(to.recipe) ||
			from.info.MachineType < 1 || from.info.MachineType > 2 || to.info.MachineType < 1 || to.info.MachineType > 2 ||
			from.info.Capacity == nil || to.info.Capacity == nil || from.info.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad ||
			to.info.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad ||
			b.denseMaterialNetworks != nil && len(b.denseMaterialNetworks.members[route]) != 0 {
			continue
		}
		if from.count > b.setting.productionRowLimit(from.info.MachineType) || to.count > b.setting.productionRowLimit(to.info.MachineType) {
			continue
		}
		full := exact.MustQuo(from.info.facts.ConfiguredGrossOutputs[item], exact.Int(int64(from.info.MachineCount)))
		need := exact.MustQuo(to.info.facts.ConfiguredGrossInputs[item], exact.Int(int64(to.info.MachineCount)))
		if !exact.IsPositive(full) || !exact.IsPositive(need) || !exact.Equal(full, need) || exact.Cmp(route.rate, exact.Mul(full, exact.Int(int64(from.count)))) > 0 {
			continue
		}
		rows[from], rows[to] = true, true
		routes = append(routes, route)
	}
	return routes, rows
}

// buildBranchAssemblyLine 仅把可能转为机间直递的行置于可平移的单排几何，复用其它物料及喷涂装配。
func (b *builder) buildBranchAssemblyLine(row *transportRow, single bool) (*line, error) {
	if !single {
		return b.buildLine(row.info, row.recipe, row.count, 1, 0, true)
	}
	previous := b.policy
	local := *previous
	local.lineAssembly.branchSingleRow = true
	b.policy = &local
	defer func() { b.policy = previous }()
	return b.buildLine(row.info, row.recipe, row.count, 1, 0, true)
}

// joinBranchDirectRows 用真实局部检查提交直递。其余实体一次压缩，避免逐路线扫描全厂。
func (b *builder) joinBranchDirectRows(ctx context.Context, units []denseSpatialUnit, routes []*transportRoute) ([]denseSpatialUnit, error) {
	if len(routes) == 0 {
		return units, nil
	}
	byRow := map[*transportRow]int{}
	for i, unit := range units {
		if unit.row != nil && len(unit.rows) == 0 {
			byRow[unit.row] = i
		}
	}
	removed := map[int]bool{}
	dropped := map[*placed]bool{}
	for _, route := range routes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		a, aOK := byRow[route.from]
		c, cOK := byRow[route.to]
		if !aOK || !cOK {
			continue
		}
		merged, drop, err := b.tryBranchDirectPair(ctx, units[a], units[c], route)
		if err != nil {
			return nil, err
		}
		if len(drop) > 0 {
			units[a], removed[c] = merged, true
			for node := range drop {
				dropped[node] = true
			}
		}
	}
	if len(dropped) == 0 {
		return units, nil
	}
	b.all = keepBranchEntities(b.all, dropped)
	kept := make([]denseSpatialUnit, 0, len(units)-len(removed))
	for i, unit := range units {
		if !removed[i] {
			kept = append(kept, unit)
		}
	}
	return kept, nil
}

// keepBranchEntities 保留局部其它物料实体及公共全厂库存顺序。
func keepBranchEntities(entities []*placed, drop map[*placed]bool) []*placed {
	result := make([]*placed, 0, len(entities))
	for _, p := range entities {
		if !drop[p] {
			result = append(result, p)
		}
	}
	return result
}

// branchMachinePoses 读取本行单排的实际坐标，采用已装配的槽位而非估计另一侧空闲程度。
func branchMachinePoses(line *line) ([]*placed, bool) {
	machines := append([]*placed(nil), line.machines...)
	if len(machines) == 0 {
		return nil, false
	}
	sort.SliceStable(machines, func(i, j int) bool { return machines[i].a.x < machines[j].a.x })
	first := machines[0]
	for _, machine := range machines {
		if machine.a.y != first.a.y || machine.a.z != 0 || machine.record.Yaw != first.record.Yaw ||
			math.Abs(math.Round(machine.a.x)-machine.a.x) > 1e-6 || math.Abs(math.Round(machine.a.y)-machine.a.y) > 1e-6 {
			return nil, false
		}
	}
	return machines, true
}

// tryBranchDirectPair 仅撤除原内部物料的机器轨和接驳桩。实体槽匹配和动态几何均复用已有规则。
func (b *builder) tryBranchDirectPair(ctx context.Context, a, c denseSpatialUnit, route *transportRoute) (denseSpatialUnit, map[*placed]bool, error) {
	from, to := route.from, route.to
	item := route.edge.ItemID
	inputIndex := denseMaterialInputIndex(to, item)
	if from.line == nil || to.line == nil || inputIndex < 0 || route.localCofeed || len(route.filters) > 0 || route.priorityInput != nil || route.trunkContinuation {
		return a, nil, nil
	}
	output, input := from.line.outputForItem(item), to.line.inputs[inputIndex]
	firstMachines, fromOK := branchMachinePoses(from.line)
	lastMachines, toOK := branchMachinePoses(to.line)
	if len(output) == 0 || len(input) == 0 || !fromOK || !toOK || len(firstMachines) != from.count || len(lastMachines) != to.count || route.start != output[0] {
		return a, nil, nil
	}
	drop := map[*placed]bool{}
	outNodes, inNodes := map[*placed]bool{}, map[*placed]bool{}
	for _, p := range output {
		outNodes[p], drop[p] = true, true
	}
	for _, p := range input {
		inNodes[p], drop[p] = true, true
	}
	for _, p := range to.inputStubs[item] {
		drop[p] = true
	}
	fromSlots, toSlots := map[*placed]int{}, map[*placed]int{}
	for _, arm := range a.entities {
		if arm.record.ItemID >= 2011 && arm.record.ItemID <= 2014 && outNodes[arm.output] {
			if _, exists := fromSlots[arm.input]; exists {
				return a, nil, nil
			}
			fromSlots[arm.input], drop[arm] = int(arm.record.InputFromSlot), true
		}
	}
	for _, arm := range c.entities {
		if arm.record.ItemID >= 2011 && arm.record.ItemID <= 2014 && inNodes[arm.input] {
			if _, exists := toSlots[arm.output]; exists {
				return a, nil, nil
			}
			toSlots[arm.output], drop[arm] = int(arm.record.OutputToSlot), true
		}
	}
	if len(fromSlots) != len(firstMachines) || len(toSlots) != len(lastMachines) {
		return a, nil, nil
	}
	keptA, keptC := keepBranchEntities(a.entities, drop), keepBranchEntities(c.entities, drop)
	for _, entities := range [][]*placed{keptA, keptC} {
		for _, p := range entities {
			if drop[p.input] || drop[p.output] {
				return a, nil, nil
			}
		}
	}
	aSide, cSide := output[0].a.y-firstMachines[0].a.y, input[0].a.y-lastMachines[0].a.y
	if math.Abs(aSide) < 1 || math.Abs(cSide) < 1 {
		return a, nil, nil
	}
	probe := &builder{all: keptC}
	undo := probe.rememberNeighborPlacement([]denseSpatialUnit{c})
	turn := 0
	if aSide*cSide > 0 {
		turn = 2
		rotatePlacedQuarter(keptC, turn)
		lastMachines, _ = branchMachinePoses(to.line)
	}
	normal := probe.rememberNeighborPlacement([]denseSpatialUnit{c})
	for j, machine := range firstMachines {
		if math.Abs((machine.a.x-firstMachines[0].a.x)-(lastMachines[j].a.x-lastMachines[0].a.x)) > 1e-6 {
			undo.restore(probe)
			return a, nil, nil
		}
	}
	prototypes, err := b.machineDirectPrototypes([]int{from.info.MachineID, to.info.MachineID})
	if err != nil {
		undo.restore(probe)
		return a, nil, err
	}
	// 以下使用 Ohm 的端口/角度/跨度匹配，只开放拆除的两个真实机器槽。
	var slotIndices [2]int
	var poses [2]machineDirectPose
	for i, machine := range []*placed{firstMachines[0], lastMachines[0]} {
		pose := machineDirectPose{x: int(math.Round(machine.a.x)), y: int(math.Round(machine.a.y)), yaw: (int(math.Round(float64(machine.record.Yaw)/90)) + 4) % 4, placed: true}
		slot := fromSlots[machine]
		if i == 1 {
			slot = toSlots[machine]
		}
		if slot < 0 || slot >= len(prototypes[i].slots[pose.yaw]) {
			undo.restore(probe)
			return a, nil, nil
		}
		slotIndices[i], poses[i] = slot, pose
		prototypes[i].slots[pose.yaw] = []machineDirectSlot{prototypes[i].slots[pose.yaw][slot]}
	}
	for _, p := range firstMachines {
		if slot, ok := fromSlots[p]; !ok || slot != slotIndices[0] {
			undo.restore(probe)
			return a, nil, nil
		}
	}
	for _, p := range lastMachines {
		if slot, ok := toSlots[p]; !ok || slot != slotIndices[1] {
			undo.restore(probe)
			return a, nil, nil
		}
	}
	wire := *route
	wire.rate = exact.MustQuo(from.info.facts.ConfiguredGrossOutputs[item], exact.Int(int64(from.info.MachineCount)))
	for gap := 3; gap <= 6; gap++ {
		if err := ctx.Err(); err != nil {
			undo.restore(probe)
			return a, nil, err
		}
		layout := machineDirectLayout{}
		layout.poses[0], layout.poses[1] = poses[0], poses[1]
		layout.poses[1].x, layout.poses[1].y = poses[0].x, poses[0].y+int(math.Copysign(float64(gap), aSide))
		machineDirectMatch(&layout, prototypes, []machineDirectWire{{from: 0, to: 1, route: &wire}}, b.setting)
		link := layout.links[0]
		if link.reach == 0 || machineDirectClash(prototypes, layout.poses, 1, layout.poses[1]) {
			continue
		}
		shift(keptC, float64(layout.poses[1].x-poses[1].x), float64(layout.poses[1].y-poses[1].y), 0)
		begin, originalOwner := len(b.all), b.owner
		b.owner = -1
		left := prototypes[0].slots[poses[0].yaw][0]
		right := prototypes[1].slots[poses[1].yaw][0]
		start, end := layout.poses[0].port(left), layout.poses[1].port(right)
		for i, machine := range firstMachines {
			dx := machine.a.x - firstMachines[0].a.x
			b.makeMachineDirectArm(machine, lastMachines[i], vector{x: start.x + dx, y: start.y}, vector{x: end.x + dx, y: end.y},
				machineDirectYaw(left.dx, left.dy), machineDirectYaw(-right.dx, -right.dy), slotIndices[0], slotIndices[1], link.reach, item)
		}
		b.owner = originalOwner
		arms := append([]*placed(nil), b.all[begin:]...)
		entities := append(append(append([]*placed(nil), keptA...), keptC...), arms...)
		local := &builder{all: entities, models: b.models, setting: b.setting}
		if ok := validateBranchPairGeometry(ctx, local); !ok {
			b.all = b.all[:begin]
			normal.restore(probe)
			continue
		}
		from.line.outputs[0], from.line.output, to.line.inputs[inputIndex] = nil, nil, nil
		from.line.machines, to.line.machines = firstMachines, lastMachines
		from.line.all = append(keepBranchEntities(from.line.all, drop), arms...)
		to.line.all = append(keepBranchEntities(to.line.all, drop), arms...)
		delete(to.inputs, item)
		delete(to.inputStubs, item)
		to.quarterTurns = (to.quarterTurns + turn) % 4
		route.start, route.end, route.path, route.sharedPath = nil, nil, nil, nil
		route.directArms = arms
		ports := make([]denseStreetPort, 0, len(a.ports)+len(c.ports))
		for _, collection := range [][]denseStreetPort{a.ports, c.ports} {
			for _, port := range collection {
				if !drop[port.head] && !drop[port.inner] {
					ports = append(ports, port)
				}
			}
		}
		return denseSpatialUnit{entities: entities, rows: []*transportRow{from, to}, ports: ports}, drop, nil
	}
	undo.restore(probe)
	return a, nil, nil
}

// validateBranchPairGeometry 复用真实碰撞和跨度原语，局部通过后仍执行全部球面和材料规则。
func validateBranchPairGeometry(ctx context.Context, b *builder) bool {
	records, _, _, err := b.records()
	if err != nil {
		return false
	}
	plane := newPlanarRuleEncoding()
	return plane.validateStaticColliders(ctx, records) == nil && plane.validateInserterGeometry(ctx, records) == nil &&
		plane.validateBeltBuildingOccupancy(ctx, records) == nil && plane.validateBeltCrossings(ctx, records) == nil
}
