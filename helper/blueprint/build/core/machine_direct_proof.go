package build

// 文件职责：由最终真实机器、分拣器、带路和可信规范边重建单机直递候选的能力证据。

import (
	"context"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

func (route *transportRoute) isMachineDirect() bool {
	return route.machineEnds[0] != nil && route.machineEnds[0] == route.machineEnds[1]
}

func (b *builder) hasMachineDirectLines() bool {
	return slices.ContainsFunc(b.machineLines, func(l *line) bool { return l != nil && l.machineDirect })
}

// checkMachineDirectRoutes 检查每根实际臂只领一份流量、两侧实际机器和可信边一致、逐机器物料总额上下闭合。
func (b *builder) checkMachineDirectRoutes(productions []productionLine) (map[*transportRoute]materialRate, error) {
	capacities := map[*transportRoute]materialRate{}
	if b.policy != nil && (b.policy.logistics.periodicStation || b.policy.logistics.mallCells) {
		return capacities, b.checkPeriodicStationMaterial(productions)
	}
	if !b.hasMachineDirectLines() {
		return capacities, nil
	}
	alive, known := map[*placed]bool{}, map[*placed]bool{}
	stock, beltItems := map[*placed]bool{}, map[*placed]int{}
	outArms, armLoads := map[*placed]*transportRow{}, map[*placed]materialRate{}
	heads := map[*placed]materialRate{}
	type rawPort struct {
		belt  *placed
		owner int
		item  int
	}
	rawPorts := map[rawPort]bool{}
	claimedSlots := map[*placed]uint16{}
	edges := map[string]quant.FlowEdge{}
	nodes := map[string]quant.FlowNode{}
	for _, entity := range b.all {
		alive[entity] = true
	}
	for _, edge := range b.flowGraph.Edges {
		edges[edge.ID] = edge
	}
	for _, node := range b.flowGraph.Nodes {
		nodes[node.ID] = node
	}
	type port struct {
		owner, item int
		out         bool
	}
	totals := map[port]materialRate{}
	ports := map[port]bool{}
	for _, route := range b.transportRoutes {
		fail := func(why string) error {
			return transportAllocationError(route.edge, route.rate, "单机物料端口："+why)
		}
		if !exact.IsPositive(route.rate) || !quant.EqualFlowEdge(edges[route.edge.ID], route.edge) || route.inputRole != recipeInputRole ||
			len(route.filters) != 0 || route.priorityInput != nil || route.routingEntry != nil {
			return nil, fail("缺少可信规范边或有未适配的替代端口")
		}
		direct, collection := route.isMachineDirect(), route.isMachineCollection()
		capacity := b.logistics.beltCapacity
		if collection {
			store := route.boundary
			arm := route.machineEnds[0]
			if route.edge.FlowKind != "target-output" || bufferFluid(route.edge.ItemID) || !alive[store] || stock[store] ||
				arm.output != store || arm.record.OutputToSlot < 0 || arm.record.OutputToSlot > 15 ||
				len(store.record.Parameters) != 110 || store.record.Parameters[0] != 0 ||
				len(route.path)+len(route.sharedPath) != 0 || route.start != nil || route.end != nil {
				return nil, fail("目标没有唯一真实可用的储物箱和直接投料臂")
			}
			stock[store] = true
		}
		if direct || collection {
			capacity = nil
		}
		if direct {
			if route.edge.FlowKind != "internal" || route.boundary != nil || len(route.path)+len(route.sharedPath) != 0 ||
				route.start != nil || route.end != nil || route.from == nil || route.to == nil || route.from == route.to {
				return nil, fail("直递份额存在非法带路、边界或机器端点")
			}
		} else if !collection {
			if len(route.path) == 0 || route.from == nil && (route.boundary != route.path[0] || route.boundary != route.start) {
				return nil, fail("规范路线没有从声称的真实入口开始")
			}
			seenBelts := map[*placed]bool{}
			for _, paths := range [][]*placed{route.path, route.sharedPath} {
				for _, belt := range paths {
					if !alive[belt] || belt.record.ItemID != int16(2000+b.setting.BeltLv) || seenBelts[belt] ||
						beltItems[belt] != 0 && beltItems[belt] != route.edge.ItemID {
						return nil, fail("带路引用重复、缺失、不同等级或混料实体")
					}
					seenBelts[belt], beltItems[belt] = true, route.edge.ItemID
				}
			}
			for i := 1; i < len(route.path); i++ {
				if route.path[i-1].output != route.path[i] {
					return nil, fail("真实带连接中断")
				}
			}
			if route.from == nil && route.to != nil && route.to.owner >= 0 && route.to.owner < len(productions) {
				key := rawPort{route.boundary, route.to.owner, route.edge.ItemID}
				if !rawPorts[key] {
					capacity := productions[key.owner].Capacity
					if capacity == nil {
						return nil, fail("共享外供缺少可信配置毛容量")
					}
					heads[key.belt] = exact.Add(heads[key.belt], productions[key.owner].facts.ConfiguredGrossInputs[key.item])
					rawPorts[key] = true
					if exact.Cmp(heads[key.belt], b.logistics.beltCapacity) > 0 {
						return nil, fail("外供带头累计配置毛需求超过带能力")
					}
				}
			}
		}
		for end, row := range []*transportRow{route.from, route.to} {
			arm := route.machineEnds[end]
			if row == nil {
				if arm != nil || route.boundary == nil || !alive[route.boundary] || !surfaceIsBelt(route.boundary.record.ItemID) && !collection {
					return nil, fail("外部份额没有唯一真实边界带")
				}
				continue
			}
			if row.line == nil || !row.line.machineDirect || row.count != 1 || len(row.line.machines) != 1 ||
				row.owner < 0 || row.owner >= len(productions) || !alive[arm] || arm == nil {
				return nil, fail("缺少存活的单机行或分拣器")
			}
			node, machine, product := nodes[route.edge.SourceNodeID], row.line.machines[0], productions[row.owner]
			if end == 1 {
				node = nodes[route.edge.TargetNodeID]
			}
			if node.Kind != "production" || node.ProductionIndex != row.owner || !alive[machine] || machine.owner != row.owner ||
				product.MachineID != int(machine.record.ItemID) || product.RecipeID != int(machine.record.RecipeID) {
				return nil, fail("实际机器与原规范份额、配方或归属不匹配")
			}
			sharedOut := end == 0 && !direct && !collection && outArms[arm] == row
			if arm.record.ItemID != int16(2010+b.setting.InserterLv) || int(arm.record.FilterID) != route.edge.ItemID ||
				len(arm.record.Parameters) != 1 || arm.record.Parameters[0] < 1 || arm.record.Parameters[0] > 3 ||
				known[arm] && (!direct || end == 0) && !sharedOut {
				return nil, fail("分拣器重复登记或物品、等级、跨度不符")
			}
			known[arm] = true
			if end == 0 && !direct && !collection {
				outArms[arm] = row
			}
			armCapacity := inserterCapacityPerMinute(b.setting.InserterLv, int(arm.record.Parameters[0]))
			if end == 0 || !direct {
				armLoads[arm] = exact.Add(armLoads[arm], route.rate)
			}
			if exact.Cmp(armLoads[arm], armCapacity) > 0 {
				return nil, fail("实际共享分拣器累计负载超过能力")
			}
			capacity = exact.MinCap(capacity, armCapacity)
			slot, endpoint := arm.record.InputFromSlot, arm.input
			net := product.netOutputs
			if end == 1 {
				slot, endpoint = arm.record.OutputToSlot, arm.output
				net = product.netInputs
			}
			if endpoint != machine || slot < 0 || slot > 15 || claimedSlots[machine]&(1<<slot) != 0 && !sharedOut {
				return nil, fail("分拣器使用错误方向、错误机器或已占用的槽位")
			}
			claimedSlots[machine] |= 1 << slot
			key := port{row.owner, route.edge.ItemID, end == 0}
			totals[key] = exact.Add(totals[key], route.rate)
			ports[key] = true
			if exact.Cmp(totals[key], net[key.item]) > 0 {
				return nil, fail("机器同物料份额超过原规范总额")
			}
			if !direct && !collection {
				if len(route.path) == 0 || route.start == nil || !alive[route.start] ||
					end == 0 && (arm.output != route.path[0] || route.start != route.path[0] && (len(route.path) < 2 || route.path[1] != route.start)) ||
					end == 1 && (route.end == nil || route.path[len(route.path)-1] != route.end ||
						arm.input == nil || route.end != arm.input && route.end.output != arm.input) {
					return nil, fail("带路未连到真实投取臂")
				}
				sample := arm.output
				if end == 1 {
					sample = arm.input
					if route.end == sample && len(route.sharedPath) != 0 ||
						route.end != sample && (len(route.sharedPath) != 1 || route.sharedPath[0] != sample) {
						return nil, fail("消费者机器带未加入实体带容量账")
					}
				}
				if !alive[sample] || !surfaceIsBelt(sample.record.ItemID) {
					return nil, fail("带端分拣器没有实际采样带")
				}
			}
		}
		if !exact.IsPositive(capacity) || exact.Cmp(route.rate, capacity) > 0 {
			return nil, fail("实际臂或带能力不足")
		}
		capacities[route] = capacity
	}
	for owner, p := range productions {
		if p.Capacity == nil {
			return nil, &blueprint.Error{Code: "GEN_E_PLAN_STALE", Message: "单机证明缺少可信生产能力"}
		}
		for _, side := range []struct {
			items, gross map[int]materialRate
			out          bool
		}{{p.netInputs, p.facts.ConfiguredGrossInputs, false}, {p.netOutputs, p.facts.ConfiguredGrossOutputs, true}} {
			for item, amount := range side.items {
				key := port{owner, item, side.out}
				if !ports[key] || !exact.Equal(totals[key], amount) ||
					exact.Cmp(totals[key], side.gross[key.item]) > 0 {
					return nil, &blueprint.Error{Code: "GEN_E_PORT_CAPACITY", Message: "单机计划份额未闭合或超出配置毛流"}
				}
			}
		}
	}
	for _, entity := range b.all {
		if entity.record.ItemID >= 2011 && entity.record.ItemID <= 2014 && !known[entity] {
			return nil, &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "单机候选有未进入规范物流账的分拣器"}
		}
		if surfaceIsBelt(entity.record.ItemID) && (beltItems[entity] == 0 ||
			entity.output != nil && beltItems[entity.output] != beltItems[entity]) {
			return nil, &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "单机候选有未记账或跨物品相连的传送带"}
		}
	}
	return capacities, nil
}

// aggregateMachineDirectRawPorts 只合并报告中的同一实体原料口，规范 lane 仍逐边保留。
func (b *builder) aggregateMachineDirectRawPorts(summary *LogisticsSummary) {
	if !b.hasMachineDirectLines() {
		return
	}
	type rawKey struct{ item, building int }
	existing := map[rawKey]int{}
	ports := summary.ExternalPorts[:0]
	for _, port := range summary.ExternalPorts {
		if port.Kind == "external-input" {
			key := rawKey{port.ItemID, port.BuildingIndex}
			if index, ok := existing[key]; ok {
				ports[index].rate = exact.Add(ports[index].rate, port.rate)
				continue
			}
			existing[key] = len(ports)
		}
		ports = append(ports, port)
	}
	summary.ExternalPorts = ports
}

// verifyMachineDirectSpans 使用最终坐标上的真实端点重算所有候选分拣器跨度，拒绝能力因球面落位下降。
func (b *builder) verifyMachineDirectSpans(ctx context.Context, surface *surfaceEncoding, records []blueprint.Building) error {
	if !b.hasMachineDirectLines() {
		return nil
	}
	if surface == nil {
		surface = newPlanarRuleEncoding()
	}
	spans := map[int32]int32{}
	if _, err := surface.surfaceInserterBoxesMeasured(ctx, records, spans); err != nil {
		return err
	}
	if len(b.all) != len(records) {
		return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "单机候选最终记录和实体数量不一致"}
	}
	indices := map[*placed]int32{}
	for index, entity := range b.all {
		indices[entity] = records[index].Index
	}
	var periodicArms map[*placed]bool
	if b.policy != nil && b.policy.logistics.periodicJoined {
		periodicArms = map[*placed]bool{}
		for _, route := range b.transportRoutes {
			for _, arm := range route.machineEnds {
				periodicArms[arm] = true
			}
		}
	}
	for index, entity := range b.all {
		if periodicArms != nil && !periodicArms[entity] {
			continue
		}
		if entity.record.ItemID < 2011 || entity.record.ItemID > 2014 {
			continue
		}
		record := records[index]
		if record.ItemID != entity.record.ItemID || entity.input == nil || entity.output == nil ||
			record.InputObjIdx != indices[entity.input] || record.OutputObjIdx != indices[entity.output] ||
			record.InputFromSlot != entity.record.InputFromSlot || record.OutputToSlot != entity.record.OutputToSlot ||
			record.FilterID != entity.record.FilterID ||
			len(record.Parameters) != 1 || len(entity.record.Parameters) != 1 ||
			record.Parameters[0] != entity.record.Parameters[0] || spans[record.Index] != record.Parameters[0] {
			return &blueprint.Error{Code: "GEN_E_INSERTER_CAPACITY", Message: "最终坐标测得的单机分拣器跨度与配置不一致"}
		}
	}
	return nil
}
