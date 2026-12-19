package build

// 文件职责：在普通直连候选中组装容量配平的相邻产供行，共用一条地面带。
// 逻辑流：1. 按规范物理份额筛独占行对 => 2. 计算整机满载、臂槽和排相位 => 3. 装配刚体单元及外侧原有接口。

import (
	"context"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

// standardCofeedSide 保存原型几何、实际槽位及行内横向平移。
type standardCofeedSide struct {
	conf  geometry
	ports machineInserterPlan
	pitch int
	shift int
}

// standardCofeedPlan 保存已配平的两个行及共享带的首末实体位置。
type standardCofeedPlan struct {
	from, to    standardCofeedSide
	input       int
	first, last int
}

// standardCofeedRates 按整数实际机器数核对两端满载能力和完整计划份额。
func standardCofeedRates(route *transportRoute, input int, capacity materialRate) (materialRate, materialRate, bool) {
	from, to := route.from, route.to
	if input < 0 || from.count < 2 || to.count < 2 {
		return exact.Zero(), exact.Zero(), false
	}
	for _, row := range []*transportRow{from, to} {
		p := row.info
		if p.Capacity == nil || p.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad || p.MachineCount < row.count {
			return exact.Zero(), exact.Zero(), false
		}
	}
	item := route.edge.ItemID
	feed := exact.MustQuo(from.info.facts.ConfiguredGrossOutputs[item], exact.Int(int64(from.info.MachineCount)))
	take := exact.MustQuo(to.info.facts.ConfiguredGrossInputs[item], exact.Int(int64(to.info.MachineCount)))
	supply, demand := exact.Mul(feed, exact.Int(int64(from.count))), exact.Mul(take, exact.Int(int64(to.count)))
	netSupply := exact.MustQuo(exact.Mul(from.info.netOutputs[item], exact.Int(int64(from.count))), exact.Int(int64(from.info.MachineCount)))
	netDemand := exact.MustQuo(exact.Mul(to.info.netInputs[item], exact.Int(int64(to.count))), exact.Int(int64(to.info.MachineCount)))
	if !exact.IsPositive(feed) || !exact.IsPositive(take) || !exact.IsPositive(route.rate) || exact.Cmp(supply, capacity) > 0 ||
		exact.Cmp(route.rate, supply) > 0 || !exact.Equal(supply, demand) ||
		!exact.Equal(route.rate, netSupply) || !exact.Equal(route.rate, netDemand) {
		return exact.Zero(), exact.Zero(), false
	}
	return feed, take, true
}

// standardCofeedEndpoints 筛查唯一纯物料出路及唯一消费者配方供给，保持回流、喷涂、单机和多产物的原布局。
func standardCofeedEndpoints(route *transportRoute) (int, bool) {
	from, to := route.from, route.to
	if from == nil || to == nil || from == to || from.owner == to.owner ||
		route.edge.FlowKind != "internal" || route.inputRole != recipeInputRole {
		return -1, false
	}
	for _, row := range []*transportRow{from, to} {
		p, r := row.info, row.recipe
		if (p.MachineType != 1 && p.MachineType != 2) || p.IncreasePoints != 0 ||
			len(r.Items) < 1 || len(r.Items) > 3 || len(r.Results) != 1 || recipeHasMachineRecycle(r) {
			return -1, false
		}
	}
	if from.recipe.Results[0] != route.edge.ItemID || len(from.outputs) != 1 || from.outputs[0] != route {
		return -1, false
	}
	input := slices.Index(to.recipe.Items, route.edge.ItemID)
	return input, input >= 0
}

// planStandardCofeed 使用独立机距、接点与带方向求最小可行错位，长行伸出超过一个相邻机距时退回原布局。
func planStandardCofeed(route *transportRoute, setting Setting, facts map[int]geometry) (standardCofeedPlan, bool) {
	input, ok := standardCofeedEndpoints(route)
	if !ok {
		return standardCofeedPlan{}, false
	}
	capacity, err := transport.BeltCapacityRat(setting.BeltLv)
	if err != nil {
		return standardCofeedPlan{}, false
	}
	feed, take, ok := standardCofeedRates(route, input, capacity)
	if !ok {
		return standardCofeedPlan{}, false
	}
	plan := standardCofeedPlan{input: input}
	for _, side := range []struct {
		row      *transportRow
		geo      *standardCofeedSide
		shared   int
		producer bool
	}{{route.from, &plan.from, len(route.from.recipe.Items), true}, {route.to, &plan.to, input, false}} {
		row, geo := side.row, side.geo
		// 共供两侧是两个不同工序，各自只排一行。已按同工序双排分配的较大容量组沿原双排装配。
		if limit := setting.productionRowLimit(row.info.MachineType); limit > 0 && row.count > limit {
			return standardCofeedPlan{}, false
		}
		geo.conf = facts[row.info.MachineType]
		geo.pitch = int(machineSpacing(row.info.MachineType, geo.conf, setting.extraSpace(row.info.MachineType)))
		if geo.pitch < 3 {
			return standardCofeedPlan{}, false
		}
		ins, outs, err := machineInserterRates(row.info, row.recipe)
		if err != nil {
			return standardCofeedPlan{}, false
		}
		rates := append(ins, outs...)
		ports := make([]machineInserterPort, len(rates))
		ports[side.shared] = machineInserterPort{top: side.producer, reach: 1, slots: []int{1}}
		outer := make([]int, 0, len(rates)-1)
		for i := range rates {
			if i != side.shared {
				outer = append(outer, i)
			}
		}
		sort.SliceStable(outer, func(i, j int) bool { return exact.Cmp(rates[outer[i]], rates[outer[j]]) > 0 })
		for reach, i := range outer {
			ports[i] = machineInserterPort{top: !side.producer, reach: reach + 1, slots: []int{reach}}
		}
		geo.ports = machineInserterPlan{layers: 1, inputs: ports[:len(ins)], outputs: ports[len(ins):]}
		if exact.Cmp(rates[side.shared], inserterCapacityPerMinute(setting.InserterLv, 1)) > 0 ||
			!allocateMachineInserterSlots(&geo.ports, rates, setting.InserterLv) {
			return standardCofeedPlan{}, false
		}
		for _, rate := range rates {
			if exact.Cmp(exact.Mul(rate, exact.Int(int64(row.count))), capacity) > 0 {
				return standardCofeedPlan{}, false
			}
		}
	}
	if placed, ok := phaseStandardCofeed(plan, route, feed, take); ok {
		return placed, true
	}
	// 只在较长一侧已有的主体长度内放宽短排一格机距，减少窄带悬出。
	producerSpan := (route.from.count - 1) * plan.from.pitch
	consumerSpan := (route.to.count - 1) * plan.to.pitch
	if producerSpan+route.from.count-1 <= consumerSpan {
		plan.from.pitch++
	} else if consumerSpan+route.to.count-1 <= producerSpan {
		plan.to.pitch++
	} else {
		return standardCofeedPlan{}, false
	}
	return phaseStandardCofeed(plan, route, feed, take)
}

// phaseStandardCofeed 保证每次取料发生前已有配置毛供给，限制两端相差至多一个机距和一格投取错位。
func phaseStandardCofeed(plan standardCofeedPlan, route *transportRoute, feed, take materialRate) (standardCofeedPlan, bool) {
	feedFirst, takeFirst := int(plan.from.conf.Start)+1, int(plan.to.conf.Start)+1
	feedLast := feedFirst + (route.from.count-1)*plan.from.pitch
	offset := math.MinInt
	credited := 0
	for i := range route.to.count {
		for credited < route.from.count && exact.Cmp(exact.Mul(exact.Int(int64(credited)), feed), exact.Mul(exact.Int(int64(i+1)), take)) < 0 {
			credited++
		}
		// 要求所需的最后一个投料锚在取料前方，避免单格内依赖同刻投取。
		need := feedFirst + (credited-1)*plan.from.pitch + 1
		offset = max(offset, need-takeFirst-i*plan.to.pitch)
	}
	if takeFirst+offset == feedLast {
		// 两行的额定带标注分别落在首收料、末出料的真实节点。
		offset++
	}
	plan.from.shift, plan.to.shift = max(0, -offset), max(0, offset)
	feedFirst, feedLast = feedFirst+plan.from.shift, feedLast+plan.from.shift
	takeFirst += plan.to.shift
	takeLast := takeFirst + (route.to.count-1)*plan.to.pitch
	if max(takeFirst-feedFirst, takeLast-feedLast) > max(plan.from.pitch, plan.to.pitch)+1 {
		return standardCofeedPlan{}, false
	}
	plan.first, plan.last = feedFirst, takeLast
	return plan, true
}

// prepareStandardCofeed 将已分配物理行以稳定顺序配对，每行至多参与一个刚体单元。
func (b *builder) prepareStandardCofeed(ctx context.Context, exclude map[*transportRow]bool) ([]denseSpatialUnit, map[*transportRow]bool, error) {
	if b.policy == nil || !b.policy.neighborPacking || b.policy.density != densityStandard ||
		b.policy.separateBelts || !b.denseSpatial || !b.connectedGlobalPower || b.denseStreetCandidate ||
		b.setting.EnableIntermediateBuffer || b.setting.EnableFlowMonitor {
		return nil, nil, nil
	}
	facts, err := loadAssemblyFacts()
	if err != nil {
		return nil, nil, err
	}
	incoming := map[*transportRow]map[int]int{}
	for _, route := range b.transportRoutes {
		if route.to != nil && route.inputRole == recipeInputRole {
			if incoming[route.to] == nil {
				incoming[route.to] = map[int]int{}
			}
			incoming[route.to][route.edge.ItemID]++
		}
	}
	var units []denseSpatialUnit
	handled := map[*transportRow]bool{}
	for _, route := range b.transportRoutes {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if exclude[route.from] || exclude[route.to] || handled[route.from] || handled[route.to] || incoming[route.to][route.edge.ItemID] != 1 {
			continue
		}
		if network := b.denseMaterialNetworks; network != nil && len(network.members[route]) != 0 {
			continue
		}
		plan, ok := planStandardCofeed(route, b.setting, facts.geometry)
		if !ok {
			continue
		}
		unit, err := b.buildStandardCofeed(route, plan)
		if err != nil {
			return nil, nil, err
		}
		units = append(units, unit)
		handled[route.from], handled[route.to] = true, true
	}
	return units, handled, nil
}

// buildStandardCofeed 创建唯一中间物料带，外围配方端口继续使用普通接驳。
func (b *builder) buildStandardCofeed(route *transportRoute, plan standardCofeedPlan) (denseSpatialUnit, error) {
	begin := len(b.all)
	b.owner = -1
	shared := b.straight(float64(plan.first), 0, plan.last-plan.first+1, 2)
	route.localCofeed = true
	route.start, route.end, route.path = shared[0], shared[len(shared)-1], shared
	// 复用普通端口的整数锚索引，首臂之前的索引槽不生成带实体。
	anchors := append(make([]*placed, plan.first, plan.last+1), shared...)
	if err := b.buildStandardCofeedSide(route.from, plan.from, len(route.from.recipe.Items), anchors, true); err != nil {
		return denseSpatialUnit{}, err
	}
	if err := b.buildStandardCofeedSide(route.to, plan.to, plan.input, anchors, false); err != nil {
		return denseSpatialUnit{}, err
	}
	unit := denseSpatialUnit{entities: b.all[begin:], rows: []*transportRow{route.from, route.to}}
	for group, row := range unit.rows {
		for index, item := range row.recipe.Items {
			stub := row.inputStubs[item]
			if len(stub) != 0 {
				unit.ports = append(unit.ports, denseStreetPort{group: group, item: item, input: true, head: stub[0], inner: row.line.inputs[index][0]})
			}
		}
		for _, wire := range row.outputs {
			if wire != route && wire.start != nil && wire.to != nil {
				unit.ports = append(unit.ports, denseStreetPort{group: group, item: wire.edge.ItemID, head: wire.start, inner: wire.start.input})
				// 输出带的实体链以 output 指向西端。普通单出路没有反向 input 指针。
				port := &unit.ports[len(unit.ports)-1]
				if port.inner == nil {
					band := row.line.outputForItem(wire.edge.ItemID)
					if len(band) > 1 && band[0] == wire.start {
						port.inner = band[1]
					} else {
						unit.ports = unit.ports[:len(unit.ports)-1]
					}
				}
			}
		}
	}
	return unit, nil
}

// buildStandardCofeedSide 使用已有普通槽位几何和实际阶级装配臂，只为独立外侧带创建接驳。
func (b *builder) buildStandardCofeedSide(row *transportRow, side standardCofeedSide, shared int, anchors []*placed, producer bool) error {
	b.owner = row.owner
	begin := len(b.all)
	conf, p, r := side.conf, row.info, row.recipe
	baseX := math.Floor(conf.Left+conf.Start) + float64(side.shift)
	baseY := conf.Bottom + 1
	if producer {
		baseY = -conf.Top - 1
	}
	ports := append(append([]machineInserterPort{}, side.ports.inputs...), side.ports.outputs...)
	tracks := make([][]*placed, len(ports))
	for index, port := range ports {
		if index == shared {
			tracks[index] = anchors
			continue
		}
		y := baseY - conf.Bottom - float64(port.reach)
		if port.top {
			y = baseY + conf.Top + float64(port.reach)
		}
		last := (row.count-1)*side.pitch + int(conf.Start) + side.shift + slices.Max(port.slots)
		tracks[index] = b.straight(0, y, last+1, 2)
	}
	line := &line{info: p, recipe: r, machines: make([]*placed, 0, row.count)}
	for index := range row.count {
		if err := b.checkGeneration("普通相邻产供行"); err != nil {
			return err
		}
		machine := b.make(p.MachineID, baseX+float64(index*side.pitch), baseY, 0)
		machine.record.RecipeID, machine.record.Yaw, machine.record.Yaw2 = int16(p.RecipeID), conf.Yaw, conf.Yaw
		machine.record.InputToSlot = 0
		machine.record.Parameters = []int32{int32(max(0, p.ProductionMode))}
		line.machines = append(line.machines, machine)
		for portIndex, port := range ports {
			if err := b.buildMachineInserterPort(machine, tracks[portIndex], port, conf, index, float64(side.pitch), float64(side.shift), portIndex >= len(r.Items), 0); err != nil {
				return err
			}
		}
	}
	tracks[shared] = anchors[slices.IndexFunc(anchors, func(node *placed) bool { return node != nil }):]
	line.inputs, line.outputs = tracks[:len(r.Items)], tracks[len(r.Items):]
	line.output = line.outputs[0]
	if !producer {
		reverse(line.output)
	}
	var err error
	row.line, err = b.finishLocalLine(line, conf, p, 1, 0, true, begin)
	if err != nil {
		return err
	}
	for index, item := range r.Items {
		if index != shared {
			stub := b.prepareConnectedInputStub(row, item, recipeInputRole, line.inputs[index][0])
			row.inputs[item], row.inputStubs[item] = stub[0], stub
		}
	}
	if !producer {
		return b.attachFilteredOutputs(row)
	}
	return nil
}
