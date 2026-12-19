package build

// 文件职责：从最终实体复算规范边、每台机器的满负荷物料、独占槽和实际带路。

import (
	"fmt"
	"slices"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

type periodicMachineMaterial struct {
	machine *placed
	item    int
	output  bool
}

func (b *builder) checkPeriodicStationMaterial(productions []productionLine) error {
	joined := b.policy.logistics.periodicJoined
	owners := periodicProductionOwners(b.machineLines)
	ordinary := map[*placed]bool{}
	if joined {
		for _, l := range b.machineLines {
			if l.machineDirect {
				continue
			}
			for _, p := range l.all {
				ordinary[p] = true
			}
			for _, side := range [][][]*placed{l.inputs, l.outputRows()} {
				for _, track := range side {
					for _, p := range track {
						ordinary[p] = true
					}
				}
			}
		}
		for _, link := range b.stationLinks {
			if owners[link.owner] {
				continue
			}
			ordinary[link.head] = true
			for _, p := range link.path {
				ordinary[p] = true
			}
		}
	}
	alive := make(map[*placed]bool, len(b.all))
	arms := map[*placed]materialRate{}
	belts := map[*placed]int{}
	totals := map[periodicMachineMaterial]materialRate{}
	slots := map[*placed]map[int8]*placed{}
	gates := map[*placed]*stationTransportLink{}
	gateRates := map[*stationTransportLink]materialRate{}
	nodes := map[string]quant.FlowNode{}
	edges := map[string]quant.FlowEdge{}
	edgesRates := map[string]materialRate{}
	ground := b.policy != nil && b.policy.logistics.mallCells && !b.policy.logistics.periodicStation
	roles := map[*placed]periodicNetworkKey{}
	headRates := map[*placed]materialRate{}
	for _, p := range b.all {
		alive[p] = true
	}
	for _, edge := range b.flowGraph.Edges {
		edges[edge.ID] = edge
	}
	for _, node := range b.flowGraph.Nodes {
		nodes[node.ID] = node
	}
	for i := range b.stationLinks {
		link := &b.stationLinks[i]
		if gates[link.head] != nil || !alive[link.head] || !alive[link.tower] || !alive[link.belt] {
			return periodicUnsupported("塔头重复或已丢失")
		}
		gates[link.head] = link
	}
	for _, route := range b.transportRoutes {
		fail := func(why string) error {
			return transportAllocationError(route.edge, route.rate, "重复制造单元："+why)
		}
		if !quant.EqualFlowEdge(edges[route.edge.ID], route.edge) || !exact.IsPositive(route.rate) || route.inputRole != recipeInputRole ||
			len(route.filters)+len(route.directArms) != 0 || route.priorityInput != nil || route.routingEntry != nil {
			return fail("规范边或运输类型无效")
		}
		edgesRates[route.edge.ID] = exact.Add(edgesRates[route.edge.ID], route.rate)
		direct, item := route.isMachineDirect(), route.edge.ItemID
		for side, row := range []*transportRow{route.from, route.to} {
			arm := route.machineEnds[side]
			node := nodes[route.edge.SourceNodeID]
			if side == 1 {
				node = nodes[route.edge.TargetNodeID]
			}
			if row == nil {
				if arm != nil || node.Kind == "production" && (!joined || owners[node.ProductionIndex]) {
					return fail("规范生产端缺少实际机器")
				}
				continue
			}
			if node.Kind != "production" || row.owner != node.ProductionIndex || row.owner < 0 || row.owner >= len(productions) ||
				row.count != 1 || row.line == nil || !row.line.machineDirect || len(row.line.machines) != 1 ||
				arm == nil || !alive[arm] || arm.record.ItemID != int16(2010+b.setting.InserterLv) || arm.record.FilterID != int16(item) {
				return fail("实际机器归属、臂级或物品过滤不符")
			}
			machine := row.line.machines[0]
			endpoint, slot := arm.input, arm.record.InputFromSlot
			if side == 1 {
				endpoint, slot = arm.output, arm.record.OutputToSlot
			}
			if machine != endpoint || !alive[machine] || machine.owner != row.owner || slot < 0 || slot > 15 {
				return fail("真实臂使用错误机器、方向或槽位")
			}
			if slots[machine] == nil {
				slots[machine] = map[int8]*placed{}
			}
			if other := slots[machine][slot]; other != nil && other != arm {
				return fail("同一机器槽位被重复使用")
			}
			slots[machine][slot] = arm
			totals[periodicMachineMaterial{machine, item, side == 0}] = exact.Add(totals[periodicMachineMaterial{machine, item, side == 0}], route.rate)
			if !direct || side == 0 {
				amount := route.rate
				if side == 1 && exact.IsPositive(route.residualFeedCapacity) && exact.IsPositive(route.mallGrossRate[1]) {
					amount = exact.Max(amount, route.mallGrossRate[1])
				}
				arms[arm] = exact.Add(arms[arm], amount)
				actual, err := flyEntityInserterCapacity(arm)
				if err != nil || exact.Cmp(arms[arm], actual) > 0 {
					return fail("实际分拣器运力不足")
				}
			}
		}
		if direct {
			if route.edge.FlowKind != "internal" || route.from == nil || route.to == nil || route.start != nil ||
				route.end != nil || route.boundary != nil || len(route.path)+len(route.sharedPath) != 0 {
				return fail("直递份额混入塔、带或缺失端点")
			}
			continue
		}
		if len(route.path) == 0 || route.path[0] != route.start || route.path[len(route.path)-1] != route.end ||
			route.from != nil && route.start != route.machineEnds[0].output ||
			route.to != nil && route.end != route.machineEnds[1].input {
			return fail("带路没有接到实际取放臂")
		}
		if ground && (route.from == nil || route.to == nil) {
			if err := b.checkMallGroundBoundary(route, roles); err != nil {
				return err
			}
			headRates[route.boundary] = exact.Add(headRates[route.boundary], route.rate)
		} else if route.from == nil || route.to == nil {
			head, output := route.start, route.to == nil
			if output {
				head = route.end
			}
			gate := gates[head]
			if gate == nil || route.boundary != gate.tower || item != gate.item || output != gate.output || !slices.Equal(route.sharedPath, gate.path) {
				return fail("外部份额缺少对应的实际塔口短接")
			}
			gateRates[gate] = exact.Add(gateRates[gate], route.rate)
		} else if route.boundary != nil || len(route.sharedPath) != 0 {
			return fail("内部带路引用外部塔接口")
		}
		seen := map[*placed]bool{}
		for _, parts := range [][]*placed{route.path, route.sharedPath} {
			for _, belt := range parts {
				if !alive[belt] || seen[belt] || belt.record.ItemID != int16(2000+b.setting.BeltLv) || belts[belt] != 0 && belts[belt] != item {
					return fail("带路重复、混料或引用不存在的带")
				}
				seen[belt], belts[belt] = true, item
			}
		}
		for i := 1; i < len(route.path); i++ {
			if route.path[i-1].output != route.path[i] {
				return fail("实体带方向中断")
			}
		}
	}
	for _, edge := range b.flowGraph.Edges {
		if joined {
			from, to := nodes[edge.SourceNodeID], nodes[edge.TargetNodeID]
			if !(from.Kind == "production" && owners[from.ProductionIndex]) && !(to.Kind == "production" && owners[to.ProductionIndex]) {
				continue
			}
		}
		if !exact.Equal(edgesRates[edge.ID], edgeAmount(edge)) {
			return transportAllocationError(edge, edgesRates[edge.ID], "重复单元规范边不守恒")
		}
	}
	if b.policy.logistics.mallStarterPorts {
		if err := b.checkMallStarterGross(productions, totals); err != nil {
			return err
		}
	}
	for _, p := range b.all {
		if ordinary[p] {
			continue
		}
		if p.record.RecipeID > 0 {
			if p.owner < 0 || p.owner >= len(productions) {
				return periodicUnsupported("机器缺少可信配方归属")
			}
			product := productions[p.owner]
			if product.Capacity == nil || product.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad ||
				int(p.record.ItemID) != product.MachineID || int(p.record.RecipeID) != product.RecipeID ||
				len(p.record.Parameters) != 1 || p.record.Parameters[0] != int32(max(0, product.ProductionMode)) {
				return periodicUnsupported("实际机器与配置满载能力不一致")
			}
			load := exact.One()
			if b.policy != nil && b.policy.logistics.mallCells {
				var err error
				load, err = mallMachineLoad(product, p, totals)
				if err != nil {
					return err
				}
			}
			rates := []map[int]materialRate{product.facts.ConfiguredGrossInputs, product.facts.ConfiguredGrossOutputs}
			if b.policy.logistics.periodicSeamed {
				rates = []map[int]materialRate{product.netInputs, product.netOutputs}
			}
			for side, group := range rates {
				for item, amount := range group {
					key := periodicMachineMaterial{p, item, side == 1}
					full := exact.MustQuo(amount, exact.Int(int64(product.MachineCount)))
					if !exact.Equal(totals[key], exact.Mul(full, load)) {
						return periodicUnsupported(fmt.Sprintf("逐机物品%d份额 %.6f/min 未覆盖配置满载 %.6f/min", item, exact.Float64(totals[key]), exact.Float64(full)))
					}
					delete(totals, key)
				}
			}
		}
		if p.record.ItemID >= 2011 && p.record.ItemID <= 2014 && exact.Sign(arms[p]) <= 0 {
			return periodicUnsupported("实际分拣器没有规范份额")
		}
		if surfaceIsBelt(p.record.ItemID) && (belts[p] == 0 || p.output != nil && surfaceIsBelt(p.output.record.ItemID) && belts[p.output] != belts[p]) {
			return periodicUnsupported("存在未核销的传送带或跨物品连带")
		}
	}
	for head, rate := range headRates {
		if exact.Cmp(rate, b.logistics.beltCapacity) > 0 || head.record.Parameters[1] != beltRateLabel(rate) {
			return mallUnsupported("实带边界的累计份额或速率标记不符")
		}
	}
	if ground {
		for entity := range alive {
			if surfaceIsBelt(entity.record.ItemID) && roles[entity.output].boundary < 0 {
				return mallUnsupported("外部供料口已被内部带占用，缺少真实开放入口")
			}
		}
	}
	if len(totals) != 0 {
		return periodicUnsupported("路线存在配方外物料")
	}
	for i := range b.stationLinks {
		link := &b.stationLinks[i]
		if joined && !owners[link.owner] {
			continue
		}
		rate := gateRates[link]
		if !exact.IsPositive(rate) || !exact.Equal(rate, link.rate) || exact.Cmp(rate, b.logistics.beltCapacity) > 0 {
			return periodicUnsupported("真实塔口满载份额未核销")
		}
	}
	if b.policy.logistics.periodicSeamed {
		return b.validatePeriodicSeamGross(productions)
	}
	return nil
}

// reportPeriodicStationPorts 汇总同一规范边在同一实际塔带节点的份额。
func (b *builder) reportPeriodicStationPorts(summary *LogisticsSummary, indices map[*placed]int) error {
	links := make(map[*placed]*stationTransportLink, len(b.stationLinks))
	for i := range b.stationLinks {
		link := &b.stationLinks[i]
		links[link.head] = link
	}
	type portIdentity struct {
		edge     string
		building int
	}
	reported := map[portIdentity]int{}
	inputs := map[int]bool{}
	for _, route := range b.transportRoutes {
		if route.edge.FlowKind == "internal" || route.from != nil && route.to != nil {
			continue
		}
		head := route.start
		if route.to == nil {
			head = route.end
		}
		link := links[head]
		if link == nil || link.tower != route.boundary || link.item != route.edge.ItemID || link.output != (route.to == nil) {
			return transportAllocationError(route.edge, route.rate, "外部报告缺少真实塔带节点")
		}
		index, exists := indices[link.belt]
		if !exists {
			return transportAllocationError(route.edge, route.rate, "报告引用蓝图外塔带节点")
		}
		if route.from == nil {
			inputs[index] = true
		}
		key := portIdentity{route.edge.ID, index}
		if i, ok := reported[key]; ok {
			summary.ExternalPorts[i].rate = exact.Add(summary.ExternalPorts[i].rate, route.rate)
			continue
		}
		reported[key] = len(summary.ExternalPorts)
		point := link.belt.a
		summary.ExternalPorts = append(summary.ExternalPorts, BoundaryPort{
			EdgeID: route.edge.ID, ItemID: route.edge.ItemID, Kind: route.edge.FlowKind,
			rate: route.rate, BuildingIndex: index, X: point.x, Y: point.y, Z: point.z,
		})
	}
	summary.Metrics.ExternalInputCount = len(inputs)
	return nil
}
