package build

// 文件职责：装配单机器行的小型普通厂，保留规范路线及机器间和带端的真实实体证据。
// 逻辑流：1. 复用物理份额分配 => 2. 搜索有槽位的局部布局 => 3. 装配臂、带口和现有路由 => 4. 交给公共终检。

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// machineDirectEligible 限定每条生产行只有一台原版熔炉或制造台，且没有需特别布置的附件。
func machineDirectEligible(req Request) bool {
	if req.Mode != 1 || req.SurfaceLayout != nil && req.SurfaceLayout.polarRoot || len(req.productions) < 2 ||
		len(req.productions) > machineDirectMaxRows || req.Setting.EnableIntermediateBuffer ||
		req.Setting.EnableFlowMonitor || req.Setting.UseMixed || len(req.Plan.Leftovers) > 0 || len(req.Plan.Targets) != 1 {
		return false
	}
	for _, p := range req.productions {
		if p.MachineCount != 1 || p.IncreasePoints != 0 || (p.MachineType != 1 && p.MachineType != 2) ||
			p.Capacity == nil || p.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad {
			return false
		}
	}
	return true
}

type machineDirectTerminal struct {
	route *transportRoute
	row   int
	out   bool
	rate  materialRate
}

type machineDirectPort struct {
	arm, sample, tip *placed
}

func machineDirectYaw(dx, dy float64) float32 {
	return float32(math.Mod(math.Atan2(dx, dy)*180/math.Pi+360, 360))
}

func (b *builder) makeMachineDirectArm(input, output *placed, first, second vector, yaw, yaw2 float32, inputSlot, outputSlot, reach, item int) *placed {
	arm := b.make(2010+b.setting.InserterLv, first.x, first.y, first.z)
	arm.b = second
	arm.input, arm.output = input, output
	arm.record.InputFromSlot, arm.record.OutputToSlot = int8(inputSlot), int8(outputSlot)
	arm.record.Yaw, arm.record.Yaw2 = yaw, yaw2
	arm.record.FilterID = int16(item)
	arm.record.Parameters = []int32{int32(reach)}
	return arm
}

type machineDirectFacts struct {
	rows       []*transportRow
	names      map[*transportRow]int
	prototypes []machineDirectPrototype
	storage    machineDirectPrototype
}

// prepareMachineDirectFacts 复用同一份规范分行，并给枚举和所有装配提供相同的原型槽目录。
func (b *builder) prepareMachineDirectFacts(ctx context.Context, req Request, dataset *quant.Dataset) (machineDirectFacts, error) {
	if !machineDirectEligible(req) {
		return machineDirectFacts{}, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "单机直递候选的机器或附件超出当前适配范围"}
	}
	// 先要求规范行和未聚合份额。剩余实际带仍交给共同三维路由。
	b.denseSpatial = false
	rows, err := b.planTransportRows(ctx, req, dataset)
	if err != nil {
		return machineDirectFacts{}, err
	}
	if len(rows) != len(req.productions) {
		return machineDirectFacts{}, fmt.Errorf("单机直递候选缺少一对一生产行")
	}
	names := map[*transportRow]int{}
	for i, row := range rows {
		if len(row.recipe.Results) != 1 || recipeHasMachineRecycle(row.recipe) {
			return machineDirectFacts{}, fmt.Errorf("单机直递只接受独立单产物配方")
		}
		names[row] = i
	}
	items := make([]int, 0, len(rows)+1)
	for _, row := range rows {
		items = append(items, row.info.MachineID)
	}
	prototypes, err := b.machineDirectPrototypes(append(items, 2101))
	if err != nil {
		return machineDirectFacts{}, err
	}
	return machineDirectFacts{rows, names, prototypes[:len(rows)], prototypes[len(rows)]}, nil
}

func (f machineDirectFacts) wires(routes []*transportRoute, topology MachineDirectTopology) []machineDirectWire {
	wires := []machineDirectWire{}
	for _, route := range routes {
		if route.from != nil && route.to != nil && route.edge.FlowKind == "internal" && route.inputRole == recipeInputRole &&
			route.from != route.to && route.from.recipe.Results[0] == route.edge.ItemID &&
			slices.Contains(route.to.recipe.Items, route.edge.ItemID) &&
			(topology != machineDirectBeltFanout || len(route.from.outputs) < 3) {
			wires = append(wires, machineDirectWire{f.names[route.from], f.names[route.to], route})
		}
	}
	return wires
}

// enumerateMachineDirect 每种实际运输拓扑只计算一次有界几何种子，偏好分支按值复用其中位置。
func (b *builder) enumerateMachineDirect(ctx context.Context, req Request, dataset *quant.Dataset) []MachineDirectSpec {
	ctx = withNativeInserterSurfaceCache(ctx, newPlanarRuleEncoding())
	f, err := b.prepareMachineDirectFacts(ctx, req, dataset)
	if err != nil {
		return nil
	}
	const positionsPerPreference = 6
	var specs []MachineDirectSpec
	all := f.wires(b.transportRoutes, machineDirectAllLinks)
	for _, topology := range []MachineDirectTopology{machineDirectAllLinks, machineDirectBeltFanout} {
		wires := f.wires(b.transportRoutes, topology)
		if len(wires) == 0 || topology == machineDirectBeltFanout && len(wires) == len(all) {
			continue
		}
		packed := b.machineDirectPackedSeeds(ctx, f, topology, wires)
		specs = append(specs, packed...)
		seen := map[MachineDirectSpec]bool{}
		for _, seed := range packed {
			if seed.Preference != machineDirectShortLinks || seed.PositionIndex >= 4 {
				continue
			}
			for _, neighbor := range b.refineMachineDirectSeams(ctx, f, wires, seed) {
				key := neighbor
				key.PositionIndex = 0
				if !seen[key] {
					specs = append(specs, neighbor)
					seen[key] = true
				}
			}
		}
		layouts := searchMachineDirectLayouts(ctx, f.prototypes, wires, b.setting)
		// 静态盒只能筛机器位置；先淘汰同一种子内本就相撞的直递臂，避免每个端口候选重复失败。
		layouts = slices.DeleteFunc(layouts, func(layout machineDirectLayout) bool {
			work := &builder{setting: b.setting, models: b.models}
			work.installMachineDirectCore(f, wires, layout, false)
			records, _, _, err := work.records()
			return err != nil || machineDirectPlane(ctx).validateInserterGeometry(ctx, records) != nil
		})
		for _, pref := range []MachineDirectPreference{machineDirectShortLinks, machineDirectSmallBody} {
			var ordered []machineDirectLayout
			for _, layout := range layouts {
				if layout.direct > 0 {
					ordered = append(ordered, layout)
				}
			}
			sortMachineDirectLayouts(ordered, pref)
			for position, layout := range ordered[:min(positionsPerPreference, len(ordered))] {
				if layout.direct == 0 {
					continue
				}
				spec := MachineDirectSpec{Topology: topology, Preference: pref, PositionIndex: position}
				for i, pose := range layout.poses[:len(f.rows)] {
					spec.Positions[i] = [3]int{pose.x, pose.y, pose.yaw}
				}
				specs = append(specs, spec)
			}
		}
	}
	return specs
}

// assembleMachineDirect 消费枚举阶段的只读种子，重建真实指针关系并执行常规终检。
func (b *builder) assembleMachineDirect(ctx context.Context, req Request, dataset *quant.Dataset, spec MachineDirectSpec) error {
	ctx = withNativeInserterSurfaceCache(ctx, newPlanarRuleEncoding())
	if spec.Topology != machineDirectAllLinks && spec.Topology != machineDirectBeltFanout ||
		spec.Preference != machineDirectShortLinks && spec.Preference != machineDirectSmallBody ||
		spec.PositionIndex < 0 {
		return fmt.Errorf("单机直递规格的拓扑、偏好或位置索引无效")
	}
	f, err := b.prepareMachineDirectFacts(ctx, req, dataset)
	if err != nil {
		return err
	}
	rows, prototypes, storage := f.rows, f.prototypes, f.storage
	if !spec.validSeams(len(rows)) {
		return fmt.Errorf("单机直递缩缝相位无效")
	}
	for i := range prototypes {
		prototypes[i] = offsetMachineDirectPrototype(prototypes[i], spec.Seams[i])
	}
	if spec.PackedCollection {
		storage = offsetMachineDirectPrototype(storage, spec.Seams[len(rows)])
		f.storage = storage
	}
	if spec.PackedCollection {
		box := spec.Collection
		if absInt(box[0]) > 64 || absInt(box[1]) > 64 || box[2] < 0 || box[2] >= len(storage.slots) {
			return fmt.Errorf("单机候选成品箱位置种子无效")
		}
		fit := spec.Envelope
		if fit[0] > fit[2] || fit[1] > fit[3] || absInt(fit[0]) > 64 || absInt(fit[1]) > 64 || absInt(fit[2]) > 64 || absInt(fit[3]) > 64 {
			return fmt.Errorf("单机候选包络种子无效")
		}
		ctx = context.WithValue(ctx, machineDirectPackingKey{}, machineDirectPacking{collection: box, envelope: fit, seams: spec.Seams})
		b.generationCtx = ctx
	}
	wires := f.wires(b.transportRoutes, spec.Topology)
	layout := machineDirectLayout{}
	for i, point := range spec.Positions[:len(rows)] {
		if absInt(point[0]) > 64 || absInt(point[1]) > 64 || point[2] < 0 || point[2] > 3 {
			return fmt.Errorf("单机直递规格的位置种子超出局部范围")
		}
		pose := machineDirectPose{point[0], point[1], point[2], true}
		if machineDirectClash(prototypes, layout.poses, i, pose) {
			return fmt.Errorf("单机直递规格的位置种子机器相撞")
		}
		layout.poses[i] = pose
	}
	machineDirectMatch(&layout, prototypes, wires, b.setting)
	if layout.direct == 0 {
		return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "单机直递布局没有合法的直递槽对"}
	}
	b.installMachineDirectCore(f, wires, layout, true)
	beltGroups, followers := machineDirectBeltGroups(rows)
	var terminals []machineDirectTerminal
	for _, route := range b.transportRoutes {
		if route.isMachineDirect() {
			continue
		}
		if route.from != nil && !followers[route] {
			rate := route.rate
			if group := beltGroups[route]; len(group) > 1 {
				rate = route.from.info.facts.ConfiguredGrossOutputs[route.edge.ItemID]
			}
			terminals = append(terminals, machineDirectTerminal{route, f.names[route.from], true, rate})
		}
		if route.to != nil {
			terminals = append(terminals, machineDirectTerminal{route, f.names[route.to], false, route.rate})
		}
		if route.from == nil && route.to == nil {
			return fmt.Errorf("单机直递候选没有处理绕过生产机器的外供交付")
		}
	}
	if spec.Preference == machineDirectSmallBody {
		slices.Reverse(terminals)
	}
	var ports []machineDirectPort
	var local map[*transportRoute]bool
	if fit, ok := ctx.Value(machineDirectPackingKey{}).(machineDirectPacking); ok {
		fit.collectionStaticChecked, err = b.checkPackedMachineDirectStore(ctx, req, f, fit)
		if err != nil {
			return err
		}
		ctx = context.WithValue(ctx, machineDirectPackingKey{}, fit)
		local, terminals, ports, err = b.fitMachineDirectRails(ctx, f, &layout, terminals, beltGroups, fit)
		if err != nil {
			return err
		}
	} else {
		ports = make([]machineDirectPort, len(terminals))
		budget := 850
		if !b.machineDirectPorts(ctx, rows, prototypes, storage, &layout, terminals, ports, 0, &budget) {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "单机直递布局的剩余物流端口无净空或超出局部搜索预算"}
		}
	}
	for i, terminal := range terminals {
		port, route := ports[i], terminal.route
		if terminal.out {
			route.machineEnds[0] = port.arm
			if port.sample == nil {
				route.boundary = port.tip
			} else {
				route.start, route.path = port.tip, []*placed{port.sample, port.tip}
			}
		} else {
			route.machineEnds[1], route.end = port.arm, port.tip
			route.sharedPath = []*placed{port.sample}
			if route.from == nil {
				route.start, route.boundary = port.tip, port.tip
				route.path = []*placed{port.tip}
			}
		}
		if route.boundary != nil && surfaceIsBelt(route.boundary.record.ItemID) {
			route.boundary.record.Parameters = []int32{int32(route.edge.ItemID), beltRateLabel(route.rate)}
		}
	}
	b.zones = planZones(req.Plan)
	b.denseSpatial, b.connectedGlobalPower = true, true
	var pending []*transportRoute
	for _, route := range b.transportRoutes {
		if !local[route] && !route.isMachineDirect() && route.from != nil && route.to != nil && !followers[route] {
			pending = append(pending, route)
		}
	}
	shares, rawWires := b.planMachineDirectRawSharing(spec.Preference, local)
	pending = append(pending, rawWires...)
	for _, route := range b.transportRoutes {
		group := beltGroups[route]
		if local[route] || len(group) <= 1 {
			continue
		}
		for i := 1; i < len(group); i++ {
			previous, next := group[i-1], group[i]
			tail := previous.machineEnds[1].input
			wire := &transportRoute{
				edge: quant.FlowEdge{ID: "machine-direct-branch:" + next.edge.ID, ItemID: next.edge.ItemID, FlowKind: "machine-direct-branch"},
				rate: next.rate, from: previous.to, to: next.to, start: tail, end: next.end, path: []*placed{tail},
			}
			next.machineEnds[0] = route.machineEnds[0]
			shares = append(shares, machineDirectRawShare{previous, next, wire})
			pending = append(pending, wire)
		}
	}
	if err := b.rejectMachineDirectPartial(ctx, req); err != nil {
		return err
	}
	if err := b.routeTransportRoutes(ctx, nil, true, pending); err != nil {
		return err
	}
	if err := commitMachineDirectRawSharing(shares, b.transportRoutes); err != nil {
		return err
	}
	if _, err := b.checkMachineDirectRoutes(req.productions); err != nil {
		return err
	}
	b.previewCheckpoint("routing")
	if req.SurfaceLayout == nil || req.SurfaceLayout.Mode == "planar" {
		if err := b.completeConnectedPower(ctx); err != nil {
			return err
		}
		if spec.PackedCollection {
			return b.finishMachineDirectPacking(ctx, req)
		}
		return nil
	}
	if err := b.completeConnectedSurfacePower(ctx, req); err != nil {
		return err
	}
	if spec.PackedCollection {
		return b.finishMachineDirectPacking(ctx, req)
	}
	return nil
}

// installMachineDirectCore 用同一实体构造预检和正式装配，预检只写临时装配器。
func (b *builder) installMachineDirectCore(f machineDirectFacts, wires []machineDirectWire, layout machineDirectLayout, bind bool) {
	machines := make([]*placed, len(f.rows))
	for i, row := range f.rows {
		b.owner = row.owner
		pose := layout.poses[i]
		point := vector{x: float64(pose.x), y: float64(pose.y)}
		if b.generationCtx != nil {
			if packing, ok := b.generationCtx.Value(machineDirectPackingKey{}).(machineDirectPacking); ok {
				delta := packing.seams[i].point()
				point.x += delta.x
				point.y += delta.y
			}
		}
		machine := b.make(row.info.MachineID, point.x, point.y, 0)
		machine.densityPattern = "direct-machine-cluster"
		machine.record.RecipeID = int16(row.info.RecipeID)
		machine.record.Yaw, machine.record.Yaw2 = float32(pose.yaw*90), float32(pose.yaw*90)
		machine.record.InputToSlot = 0
		machine.record.Parameters = []int32{int32(max(0, row.info.ProductionMode))}
		if b.generationCtx != nil {
			if _, packed := b.generationCtx.Value(machineDirectPackingKey{}).(machineDirectPacking); packed {
				machine.layoutFootprint = f.prototypes[i].footprint
			}
		}
		machines[i] = machine
		if bind {
			row.line = &line{info: row.info, recipe: row.recipe, machines: []*placed{machine}, machineDirect: true}
			b.machineLines = append(b.machineLines, row.line)
		}
	}
	for index, wire := range wires {
		link := layout.links[index]
		if link.reach == 0 {
			continue
		}
		first, second := layout.poses[wire.from], layout.poses[wire.to]
		a := f.prototypes[wire.from].slots[first.yaw][link.fromSlot]
		c := f.prototypes[wire.to].slots[second.yaw][link.toSlot]
		b.owner = -1
		arm := b.makeMachineDirectArm(machines[wire.from], machines[wire.to], first.port(a), second.port(c),
			machineDirectYaw(a.dx, a.dy), machineDirectYaw(-c.dx, -c.dy), link.fromSlot, link.toSlot, link.reach, wire.route.edge.ItemID)
		if bind {
			wire.route.machineEnds = [2]*placed{arm, arm}
		}
	}
}

// machineDirectBeltGroups 为全走带且由同一台源机器出料的多个真消费端保留一个实际出货臂。
func machineDirectBeltGroups(rows []*transportRow) (map[*transportRoute][]*transportRoute, map[*transportRoute]bool) {
	groups := map[*transportRoute][]*transportRoute{}
	followers := map[*transportRoute]bool{}
	for _, row := range rows {
		if len(row.outputs) < 2 || slices.ContainsFunc(row.outputs, func(r *transportRoute) bool {
			return r.to == nil || r.isMachineDirect() || r.edge.ItemID != row.recipe.Results[0]
		}) {
			continue
		}
		groups[row.outputs[0]] = row.outputs
		for _, r := range row.outputs[1:] {
			followers[r] = true
		}
	}
	return groups, followers
}

type machineDirectRawShare struct {
	previous, next, wire *transportRoute
}

// planMachineDirectRawSharing 后续消费者串接在同物料真实输入带尾；全部机器配置毛流须能通过同一等级。
func (b *builder) planMachineDirectRawSharing(preference MachineDirectPreference, local map[*transportRoute]bool) ([]machineDirectRawShare, []*transportRoute) {
	type stem struct {
		last *transportRoute
		full materialRate
	}
	roots := map[int]stem{}
	var shares []machineDirectRawShare
	var wires []*transportRoute
	routes := slices.Clone(b.transportRoutes)
	if preference == machineDirectSmallBody {
		slices.Reverse(routes)
	}
	for _, route := range routes {
		if local[route] || route.from != nil || route.to == nil || route.machineEnds[1] == nil {
			continue
		}
		item := route.edge.ItemID
		full := route.to.info.facts.ConfiguredGrossInputs[item]
		root := roots[item]
		if root.last == nil || route.to == root.last.to || !exact.IsPositive(full) || exact.Cmp(exact.Add(root.full, full), b.logistics.beltCapacity) > 0 {
			roots[item] = stem{last: route, full: full}
			continue
		}
		tail := root.last.machineEnds[1].input
		if tail == nil || tail.output != nil {
			continue
		}
		wire := &transportRoute{
			edge: quant.FlowEdge{ID: "machine-direct-raw:" + route.edge.ID, ItemID: item, FlowKind: "machine-direct-raw"},
			rate: route.rate, from: root.last.to, to: route.to, start: tail, end: route.end, path: []*placed{tail},
		}
		wires = append(wires, wire)
		shares = append(shares, machineDirectRawShare{root.last, route, wire})
		roots[item] = stem{last: route, full: exact.Add(root.full, full)}
	}
	return shares, wires
}

// commitMachineDirectRawSharing 展开串供份额的实际从头到尾带路，最终汇总按实体累计每个下游负载。
func commitMachineDirectRawSharing(shares []machineDirectRawShare, routes []*transportRoute) error {
	for _, share := range shares {
		a, b, wire := share.previous, share.next, share.wire
		if len(wire.path) < 2 || len(a.path) == 0 || a.end.output != wire.path[0] || wire.path[len(wire.path)-1] != b.end {
			return transportAllocationError(b.edge, b.rate, "单机共用原料口未通过实际串供带接通")
		}
		b.path = append(slices.Clone(a.path), wire.path...)
		b.start, b.boundary = a.start, a.boundary
		// 只有保留为边界的第一个带头写入汇总标记。
		b.end.record.Parameters = nil
	}
	totals := map[*placed]materialRate{}
	for _, route := range routes {
		if route.from == nil {
			totals[route.boundary] = exact.Add(totals[route.boundary], route.rate)
		}
	}
	for head, rate := range totals {
		head.record.Parameters[1] = beltRateLabel(rate)
	}
	return nil
}

// machineDirectPorts 给剩余份额选两个连续真实带节点。局部预检失败时回滚这一臂和两节带。
func (b *builder) machineDirectPorts(ctx context.Context, rows []*transportRow, prototypes []machineDirectPrototype, storage machineDirectPrototype, layout *machineDirectLayout, pending []machineDirectTerminal, ports []machineDirectPort, index int, budget *int) bool {
	if index == 0 && len(pending) > 0 {
		ctx = b.machineDirectTerminalPrefix(ctx)
	}
	return b.machineDirectBeltPorts(ctx, rows, prototypes, storage, layout, pending, ports, index, budget, false)
}

// machineDirectBeltPorts 复用机器带端的槽位搜索。塔模式的成品仍采用实际带端。
func (b *builder) machineDirectBeltPorts(ctx context.Context, rows []*transportRow, prototypes []machineDirectPrototype, storage machineDirectPrototype, layout *machineDirectLayout, pending []machineDirectTerminal, ports []machineDirectPort, index int, budget *int, station bool) bool {
	if index == len(pending) {
		return true
	}
	if *budget <= 0 || ctx.Err() != nil {
		return false
	}
	terminal := pending[index]
	if terminal.out && terminal.route.to == nil && !station {
		if terminal.route.edge.FlowKind != "target-output" || bufferFluid(terminal.route.edge.ItemID) {
			return false
		}
		return b.placeMachineDirectCollection(ctx, rows, prototypes, storage, layout, pending, ports, index, budget)
	}
	row, pose := rows[terminal.row], layout.poses[terminal.row]
	machine := row.line.machines[0]
	item := terminal.route.edge.ItemID
	slots := prototypes[terminal.row].slots[pose.yaw]
	order := make([]int, len(slots))
	for i := range order {
		order[i] = i
	}
	prefer := vector{}
	usePreference, alreadyPlaced := false, false
	if terminal.route.from == nil {
		for i, other := range pending {
			if i == index || other.route.from != nil || other.row == terminal.row || other.route.edge.ItemID != item {
				continue
			}
			if i < index && ports[i].sample != nil {
				prefer = ports[i].sample.a
				usePreference, alreadyPlaced = true, true
				break
			}
			p := layout.poses[other.row]
			prefer, usePreference = vector{x: float64(p.x), y: float64(p.y)}, true
		}
	}
	if station && terminal.route.from != nil && terminal.route.to != nil {
		for i, other := range pending {
			if other.out != terminal.out && other.route.edge.ItemID == item {
				p := layout.poses[other.row]
				prefer, usePreference = vector{x: float64(p.x), y: float64(p.y)}, true
				if i < index && ports[i].sample != nil {
					prefer, alreadyPlaced = ports[i].sample.a, true
				}
				break
			}
		}
	}
	if usePreference {
		sort.SliceStable(order, func(i, j int) bool {
			distance := func(n int) float64 {
				p := pose.port(slots[n])
				return math.Hypot(prefer.x-p.x-slots[n].dx, prefer.y-p.y-slots[n].dy)
			}
			return distance(order[i]) < distance(order[j])
		})
	}
	// 保留原需求；同一原料走多个物理入口时，每根臂按自身份额核验，最终还要累加机器同物料总额。
	var trial machineDirectTerminalTrial
	for _, slotIndex := range order {
		slot := slots[slotIndex]
		mask := uint16(1) << slotIndex
		dx, dy := math.Round(slot.dx), math.Round(slot.dy)
		if layout.used[terminal.row]&mask != 0 || math.Abs(dx)+math.Abs(dy) != 1 {
			continue
		}
		machinePoint := pose.port(slot)
		for reach := 1; reach <= 3; reach++ {
			if exact.Cmp(inserterCapacityPerMinute(b.setting.InserterLv, reach), terminal.rate) < 0 {
				continue
			}
			samplePoint := vector{x: math.Round(machinePoint.x) + dx*float64(reach), y: math.Round(machinePoint.y) + dy*float64(reach)}
			signs := [2]float64{-1, 1}
			if usePreference {
				near := (prefer.x-samplePoint.x)*(-dy)+(prefer.y-samplePoint.y)*dx > 0
				if near == alreadyPlaced {
					signs[0], signs[1] = 1, -1
				}
			}
			for _, sign := range signs {
				tipPoint := vector{x: samplePoint.x - dy*sign, y: samplePoint.y + dx*sign}
				if fit, ok := ctx.Value(machineDirectPackingKey{}).(machineDirectPacking); ok && (!fit.contains(samplePoint) || !fit.contains(tipPoint)) {
					continue
				}
				if !b.machineDirectFreeBelt(prototypes, layout, samplePoint, tipPoint) {
					continue
				}
				*budget--
				if *budget < 0 || ctx.Err() != nil {
					return false
				}
				begin := len(b.all)
				b.owner = row.owner
				points := []vector{tipPoint, samplePoint}
				if terminal.out {
					points[0], points[1] = points[1], points[0]
				}
				belts := b.byPath(points)
				sample, tip := belts[1], belts[0]
				yaw := machineDirectYaw(-slot.dx, -slot.dy)
				armPoint := vector{x: machinePoint.x + dx*float64(reach), y: machinePoint.y + dy*float64(reach)}
				var arm *placed
				if terminal.out {
					sample, tip = tip, sample
					yaw = machineDirectYaw(slot.dx, slot.dy)
					arm = b.makeMachineDirectArm(machine, sample, machinePoint, armPoint, yaw, yaw, slotIndex, -1, reach, item)
				} else {
					arm = b.makeMachineDirectArm(sample, machine, armPoint, machinePoint, yaw, yaw, -1, slotIndex, reach, item)
				}
				if mark, valid := trial.accept(ctx, b, begin, station, false); valid {
					layout.used[terminal.row] |= mask
					ports[index] = machineDirectPort{arm, sample, tip}
					placed := b.machineDirectBeltPorts(ctx, rows, prototypes, storage, layout, pending, ports, index+1, budget, station)
					mark.restore()
					if placed {
						return true
					}
					layout.used[terminal.row] &^= mask
				}
				b.all = b.all[:begin]
			}
		}
	}
	return false
}

func (b *builder) machineDirectFreeBelt(prototypes []machineDirectPrototype, layout *machineDirectLayout, sample, tip vector) bool {
	for _, p := range b.all {
		if surfaceIsBelt(p.record.ItemID) && (p.a == sample || p.a == tip) {
			return false
		}
	}
	for i, pose := range layout.poses[:len(prototypes)] {
		for _, shape := range prototypes[i].boxes[pose.yaw] {
			box := pose.box(shape)
			from := denseRouteWorld(sample)
			to := denseRouteWorld(tip)
			if collisionSegmentWithinRadius(box, from, to, .2*.2) {
				return false
			}
		}
	}
	return true
}
