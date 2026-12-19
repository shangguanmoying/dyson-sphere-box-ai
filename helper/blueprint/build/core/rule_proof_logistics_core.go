package build

// 文件职责：拆分真实路线、共享容量、守恒与纯指标实现。
// 使用：逐项规则入口和原有内部组合；边界：每个辅助只拥有一个职责，不在指标阶段补跑规则。

import (
	"fmt"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// checkLogisticsRoutes 职责：核对真实路线并输出实体负载与边份额；使用：路线规则；边界：不执行缓存、回流、总量守恒或指标度量。
func checkLogisticsRoutes(b *builder, policy logisticsFinalization, proof stationStackProof) (map[*placed]materialRate, map[string]materialRate, error) {
	summary := b.logistics
	indices := make(map[*placed]int, len(b.all))
	for i, p := range b.all {
		indices[p] = i
	}
	edgeTotals := map[string]materialRate{}
	// 同一实体带可能承载多个规范边（例如合流或过滤干线）；按建筑链累计，防止每条 lane 单独合格而共享带超载。
	sharedBeltRates, err := b.standardCofeedProof(indices)
	if err != nil {
		return nil, nil, err
	}
	var tapRates map[*placed]materialRate
	for _, route := range b.transportRoutes {
		if route.foundryTap {
			tapRates, err = b.proveFoundrySharedTaps(indices)
			if err != nil {
				return nil, nil, err
			}
			for node, rate := range tapRates {
				sharedBeltRates[node] = rate
			}
			break
		}
	}
	if len(tapRates) != 0 {
		summary.Checks = append(summary.Checks, LogisticsCheck{RuleID: "foundry-shared-terminal-tracks", Status: "passed",
			Message: "沿真实地面带核算每台炉与组装设备的逐段毛流，余量只在主排全部取料后继续出货"})
	}
	externalInputs := map[*placed]bool{}
	// mode3/4 在塔端核验阶段已经按具体 stationLink 写入 lanes/边界；
	// finish 这里只补空间与索引指标，不能把已核验的实体 lane 清空。
	if !policy.preserveStationLanes {
		summary.Lanes, summary.ExternalPorts = []TransportLane{}, []BoundaryPort{}
	}
	for _, route := range b.transportRoutes {
		if len(route.directArms) > 0 {
			capacity, err := b.checkProductionDirectTransfer(route, func(p *placed) bool { _, exists := indices[p]; return exists })
			if err != nil {
				return nil, nil, err
			}
			lane := TransportLane{EdgeID: route.edge.ID, ItemID: route.edge.ItemID, SourceNodeID: route.edge.SourceNodeID, TargetNodeID: route.edge.TargetNodeID,
				FlowKind: route.edge.FlowKind, rate: route.rate, capacity: capacity, utilization: exact.MustQuo(route.rate, capacity),
				InternalConnected: true, BuildingIndices: make([]int, 0, 3*len(route.directArms))}
			for _, arm := range route.directArms {
				lane.BuildingIndices = append(lane.BuildingIndices, indices[arm.input], indices[arm], indices[arm.output])
			}
			summary.Lanes = append(summary.Lanes, lane)
			edgeTotals[route.edge.ID] = exact.Add(edgeTotals[route.edge.ID], route.rate)
			continue
		}
		stacked, dedicated := proof.routes[route]
		capacity := summary.beltCapacity
		if dedicated {
			capacity = stacked.capacity
		}
		if exact.Sign(route.rate) <= 0 || exact.Cmp(route.rate, capacity) > 0 {
			return nil, nil, transportAllocationError(route.edge, route.rate, "lane 运力不足或分配流量无效")
		}
		lane := TransportLane{EdgeID: route.edge.ID, ItemID: route.edge.ItemID, SourceNodeID: route.edge.SourceNodeID, TargetNodeID: route.edge.TargetNodeID, FlowKind: route.edge.FlowKind, rate: route.rate, capacity: capacity, utilization: exact.MustQuo(route.rate, capacity), BuildingIndices: []int{}}
		if route.machineEnds != [2]*placed{} {
			if route.isMachineDirect() || route.isMachineCollection() {
				lane.capacity = nil
			}
			for i, arm := range route.machineEnds {
				if arm == nil || i == 1 && arm == route.machineEnds[0] {
					continue
				}
				index, alive := indices[arm]
				if !alive || len(arm.record.Parameters) != 1 ||
					arm.record.ItemID != int16(2010+b.setting.InserterLv) || int(arm.record.FilterID) != route.edge.ItemID {
					return nil, nil, transportAllocationError(route.edge, route.rate, "单机路线缺少最终实际臂")
				}
				lane.capacity = exact.MinCap(lane.capacity, inserterCapacityPerMinute(b.setting.InserterLv, int(arm.record.Parameters[0])))
				lane.BuildingIndices = append(lane.BuildingIndices, index)
			}
			if !exact.IsPositive(lane.capacity) || exact.Cmp(route.rate, lane.capacity) > 0 {
				return nil, nil, transportAllocationError(route.edge, route.rate, "单机路线超实际臂能力")
			}
			lane.utilization = exact.MustQuo(route.rate, lane.capacity)
			if route.isMachineCollection() {
				if index, alive := indices[route.boundary]; alive {
					lane.BuildingIndices = append(lane.BuildingIndices, index)
				}
			}
			if route.isMachineDirect() {
				arm := route.machineEnds[0]
				for _, machine := range []*placed{arm.input, arm.output} {
					index, alive := indices[machine]
					if !alive || machine.record.RecipeID <= 0 {
						return nil, nil, transportAllocationError(route.edge, route.rate, "直递臂缺少实际生产机器")
					}
					lane.BuildingIndices = append(lane.BuildingIndices, index)
				}
				lane.InternalConnected = true
				summary.Lanes = append(summary.Lanes, lane)
				edgeTotals[route.edge.ID] = exact.Add(edgeTotals[route.edge.ID], route.rate)
				continue
			}
		}
		if route.from != nil && route.from.terminalShare != nil {
			if err := b.checkTerminalShareRoute(route, indices); err != nil {
				return nil, nil, err
			}
			g := route.from.terminalShare
			for _, p := range g.feed.path {
				lane.BuildingIndices = append(lane.BuildingIndices, indices[p])
				sharedBeltRates[p] = exact.Add(sharedBeltRates[p], route.rate)
			}
			pos := slices.Index(g.leaves[:], route)
			for _, p := range route.from.line.outputForItem(route.edge.ItemID)[1:] {
				lane.BuildingIndices = append(lane.BuildingIndices, indices[p])
				sharedBeltRates[p] = exact.Add(sharedBeltRates[p], route.rate)
			}
			seen := map[int]bool{}
			for _, id := range lane.BuildingIndices {
				seen[id] = true
			}
			for _, p := range terminalShareLaneEvidence(g.unit, pos) {
				if id := indices[p]; !seen[id] {
					lane.BuildingIndices = append(lane.BuildingIndices, id)
					seen[id] = true
				}
			}
			part := [...]int{3, 5, 6}
			lane.capacity = exact.MustQuo(exact.Mul(exact.Min(exact.MustQuo(exact.Mul(b.logistics.beltCapacity, exact.Int(7)), exact.Int(9)), route.from.info.facts.ConfiguredGrossOutputs[route.edge.ItemID]), exact.Int(int64(part[pos]))), exact.Int(14))
			lane.utilization = exact.MustQuo(route.rate, lane.capacity)
		}
		for _, p := range append(append([]*placed{}, route.filters...), route.path...) {
			index, exists := indices[p]
			if !exists {
				return nil, nil, transportAllocationError(route.edge, route.rate, "路线引用了蓝图外建筑")
			}
			lane.BuildingIndices = append(lane.BuildingIndices, index)
			_, onTap := tapRates[p]
			if !dedicated && !route.localCofeed && !(route.foundryTap && onTap) && surfaceIsBelt(p.record.ItemID) {
				sharedBeltRates[p] = exact.Add(sharedBeltRates[p], route.rate)
			}
		}
		for _, p := range route.sharedPath {
			if _, exists := indices[p]; !exists {
				return nil, nil, transportAllocationError(route.edge, route.rate, "共享干线引用了蓝图外建筑")
			}
			if !dedicated && surfaceIsBelt(p.record.ItemID) {
				sharedBeltRates[p] = exact.Add(sharedBeltRates[p], route.rate)
			}
		}
		if dedicated {
			lane.BuildingIndices = lane.BuildingIndices[:0]
			for _, belt := range stacked.belts {
				sharedBeltRates[belt.entity] = exact.Add(sharedBeltRates[belt.entity], belt.planned)
				lane.BuildingIndices = append(lane.BuildingIndices, belt.index)
			}
		}
		if route.machineEnds != [2]*placed{} || policy.reportSharedPath || b.denseProducerLeafFor(route) != nil || route.priorityInput != nil || route.from != nil && route.from.buffers[route.edge.ItemID] != nil {
			seen := map[int]bool{}
			for _, index := range lane.BuildingIndices {
				seen[index] = true
			}
			for _, p := range route.sharedPath {
				index := indices[p]
				if !seen[index] {
					lane.BuildingIndices = append(lane.BuildingIndices, index)
					seen[index] = true
				}
			}
		}
		if policy.validateConnectedRoutes && !route.isMachineCollection() {
			if len(route.path) == 0 {
				return nil, nil, transportAllocationError(route.edge, route.rate, "没有完整实体路线")
			}
			for i := 1; i < len(route.path); i++ {
				if route.path[i-1].output != route.path[i] {
					return nil, nil, transportAllocationError(route.edge, route.rate, "逐带输出链中断")
				}
				if route.edge.FlowKind == "internal" {
					a, c := route.path[i-1].a, route.path[i].a
					summary.Metrics.InternalBeltLength += math.Sqrt((a.x-c.x)*(a.x-c.x) + (a.y-c.y)*(a.y-c.y) + (a.z-c.z)*(a.z-c.z))
				}
			}
			if route.from != nil {
				if !route.localCofeed && !route.foundryTap && len(route.filters) == 0 && route.machineEnds[0] == nil {
					if err := b.validateDirectOutput(route); err != nil {
						return nil, nil, err
					}
				}
				for _, arm := range route.filters {
					if arm.input == nil || arm.output == nil || int(arm.record.FilterID) != route.edge.ItemID {
						return nil, nil, transportAllocationError(route.edge, route.rate, "过滤器物品或输入/输出端点不匹配")
					}
				}
			}
			if route.to != nil && route.path[len(route.path)-1] != route.end {
				return nil, nil, transportAllocationError(route.edge, route.rate, "路线没有抵达指定消费者端口")
			}
			if route.to != nil && route.inputRole == sprayInputRole {
				if route.to.line == nil || route.to.line.coaterInput == nil || !flyBeltReaches(route.end, route.to.line.coaterInput) {
					return nil, nil, transportAllocationError(route.edge, route.rate, "供剂用途路线未真实抵达本行喷涂入口")
				}
			}
			lane.InternalConnected = route.edge.FlowKind == "internal"
		}
		summary.Lanes = append(summary.Lanes, lane)
		edgeTotals[route.edge.ID] = exact.Add(edgeTotals[route.edge.ID], route.rate)
		if route.boundary != nil && !policy.periodicStation {
			index, exists := indices[route.boundary]
			if !exists {
				return nil, nil, transportAllocationError(route.edge, route.rate, "外部接口引用了蓝图外建筑")
			}
			point := route.boundary.a
			summary.ExternalPorts = append(summary.ExternalPorts, BoundaryPort{EdgeID: route.edge.ID, ItemID: route.edge.ItemID, Kind: route.edge.FlowKind, rate: route.rate, BuildingIndex: index, X: point.x, Y: point.y, Z: point.z})
			if route.from == nil && !externalInputs[route.boundary] {
				summary.Metrics.ExternalInputCount++
				externalInputs[route.boundary] = true
			}
		}
	}
	b.aggregateMode1DeliveryPorts(summary)
	if policy.periodicStation {
		if err := b.reportPeriodicStationPorts(summary, indices); err != nil {
			return nil, nil, err
		}
	} else {
		b.aggregateMachineDirectRawPorts(summary)
		b.aggregateMallGroundPorts(summary)
	}
	if policy.periodicJoined {
		if err := b.joinPeriodicStationLanes(indices, sharedBeltRates, edgeTotals); err != nil {
			return nil, nil, err
		}
	}
	if plan := b.mode1Deliveries; plan != nil {
		summary.Checks = append(summary.Checks, LogisticsCheck{RuleID: "left-boundary-shared-deliveries", Status: "passed", Message: fmt.Sprintf("%d条对外规范份额按物品及所选带实际毛容量合并为%d根独立西向交付带；已核对真实来源、共享尾链、原料隔离及聚合净产量标注", len(plan.identities), len(plan.groups))})
	}
	return sharedBeltRates, edgeTotals, nil
}

// checkLogisticsSharedCapacity 职责：检查已聚合真实带负载；使用：共享容量规则；边界：不重新生成路线或更改等级。
func checkLogisticsSharedCapacity(b *builder, rates map[*placed]materialRate, proof stationStackProof) error {
	summary := b.logistics
	sharedBeltRates := rates
	indices := map[*placed]int{}
	for i, p := range b.all {
		indices[p] = i
	}
	for belt, expected := range proof.beltRate {
		if !exact.Equal(sharedBeltRates[belt], expected) {
			return &blueprint.Error{Code: "GEN_E_PORT_CAPACITY", Message: fmt.Sprintf("专用塔进料带 %d 的逐实体份额不符，不能混入其它路线", indices[belt])}
		}
	}
	maxShared := exact.Zero()
	for belt, rate := range sharedBeltRates {
		if _, dedicated := proof.beltRate[belt]; dedicated {
			continue // 仅跳过已按同一最终实体重新复核的专用货包。
		}
		if exact.Cmp(rate, maxShared) > 0 {
			maxShared = rate
		}
		if exact.Cmp(rate, summary.beltCapacity) > 0 {
			index := indices[belt]
			return &blueprint.Error{Code: "GEN_E_PORT_CAPACITY", Message: fmt.Sprintf("共享传送带 %d 承载 %.6f/min，超过等级 %d 单带容量 %.6f/min", index, exact.Float64(rate), summary.BeltLevel, exact.Float64(summary.beltCapacity))}
		}
	}
	summary.Checks = append(summary.Checks, LogisticsCheck{RuleID: "shared-belt-capacity", Status: "passed", Message: fmt.Sprintf("逐实体传送带聚合合流与过滤支路流量；最大共享负载 %.3f/min，不超过等级 %d 容量 %.3f/min", exact.Float64(maxShared), summary.BeltLevel, exact.Float64(summary.beltCapacity))})
	if len(proof.routes) > 0 {
		summary.Checks = append(summary.Checks, LogisticsCheck{RuleID: "station-dedicated-input-stacks", Status: "passed", Message: fmt.Sprintf("%d个专用塔出带口和%d条实体带按逐段满负荷货包及计划件数复核，机器出货和未认证带仍用单层额定", len(proof.routes), len(proof.beltRate))})
	}
	return nil
}

// checkLogisticsConservation 职责：比较规范净流并复核内部总线；使用：守恒规则；边界：不修改量化账或用吞吐估算代替实体链。
func checkLogisticsConservation(b *builder, policy logisticsFinalization, edgeTotals map[string]materialRate) error {
	summary := b.logistics
	if policy.validateEdgeConservation {
		for _, edge := range b.flowGraph.Edges {
			if !exact.Equal(edgeTotals[edge.ID], edgeAmount(edge)) {
				return transportAllocationError(edge, exact.Sub(edgeAmount(edge), edgeTotals[edge.ID]), "路线流量总和不守恒")
			}
		}
	}
	if policy.validateBusTransport {
		// finish 前的预检不持有最终编号；在 Area/records 归一后重建 mode6 lane 和外部端口。
		checks := summary.Checks[:0]
		for _, check := range summary.Checks {
			if check.RuleID != "shared-belt-capacity" {
				checks = append(checks, check)
			}
		}
		summary.Checks = checks
		if err := b.validateBusTransport(); err != nil {
			return err
		}
	}
	return checkReportedLogisticsConservation(b)
}

// checkReportedLogisticsConservation 职责：所有拓扑从实际保留lane统一复核规范边份额和存活实体；使用：独立守恒规则；边界：不能因沿用塔场lane策略而允许空报告通过，不代替专属拓扑或真实带链证明。
func checkReportedLogisticsConservation(b *builder) error {
	if b.flowGraph == nil || b.logistics == nil {
		return &blueprint.Error{Code: "GEN_E_FLOW", Message: "规范流或实际物流报告缺失"}
	}
	if b.logistics.FlowGraphDigest != b.flowGraph.Digest {
		return ruleProofError("物流摘要与规范流图指纹不匹配")
	}
	if b.logistics.beltCapacity == nil || b.logistics.BeltCapacityPerMinuteExact != nil || b.logistics.BeltCapacityPerMinute != 0 {
		if err := transferLogistics(b.logistics, true); err != nil {
			return ruleProofError(err.Error())
		}
	}
	edges := make(map[string]quant.FlowEdge, len(b.flowGraph.Edges))
	for _, edge := range b.flowGraph.Edges {
		edges[edge.ID] = edge
	}
	totals := map[string]materialRate{}
	for _, lane := range b.logistics.Lanes {
		edge, known := edges[lane.EdgeID]
		if !known || lane.ItemID != edge.ItemID || lane.SourceNodeID != edge.SourceNodeID || lane.TargetNodeID != edge.TargetNodeID || lane.FlowKind != edge.FlowKind {
			return &blueprint.Error{Code: "GEN_E_FLOW", Message: "实际lane没有匹配的规范物料边身份"}
		}
		if !exact.IsPositive(lane.rate) || !exact.IsPositive(lane.capacity) || exact.Cmp(lane.rate, lane.capacity) > 0 {
			return transportAllocationError(edge, lane.rate, "实际lane报告流量无效或超过真实容量")
		}
		if len(lane.BuildingIndices) == 0 {
			return transportAllocationError(edge, lane.rate, "实际lane缺少任何存活实体路线证据")
		}
		for _, index := range lane.BuildingIndices {
			if index < 0 || index >= len(b.all) {
				return transportAllocationError(edge, lane.rate, "实际lane引用蓝图外实体")
			}
		}
		totals[edge.ID] = exact.Add(totals[edge.ID], lane.rate)
	}
	for _, edge := range b.flowGraph.Edges {
		want, err := quant.FlowEdgeExactRate(edge)
		if err != nil {
			return err
		}
		if !exact.Equal(totals[edge.ID], want) {
			return transportAllocationError(edge, exact.Sub(edgeAmount(edge), totals[edge.ID]), "实际lane报告流量总和不守恒")
		}
	}
	return verifyBoundaryRates(b.logistics.ExternalPorts, edges, len(b.all))
}

// measureLogisticsLayout 职责：只度量最终Area、足迹、带连接和已有lane；使用：独立指标步骤；边界：不执行任何机器、物料、容量或供电规则。
func measureLogisticsLayout(b *builder, records []blueprint.Building, areas []blueprint.Area) error {
	summary := b.logistics
	summary.Metrics.entityCount = len(records)
	summary.Metrics.EnvelopeArea = documentEnvelopeArea(areas)
	updateLayoutShapeMetrics(summary, areas)
	if b.policy != nil && b.policy.density == densityDense {
		summary.Metrics.ShapeObjective = layoutShapeObjective(summary.Metrics)
	}
	summary.Metrics.FootprintArea = finalRecordFootprintArea(records)
	if summary.Metrics.EnvelopeArea > 0 {
		summary.Metrics.BlankRatio = math.Max(0, 1-summary.Metrics.FootprintArea/summary.Metrics.EnvelopeArea)
	}
	summary.Metrics.LaneCount = len(summary.Lanes)
	if err := updateBeltConnectionMetrics(&summary.Metrics, records); err != nil {
		return err
	}
	if b.policy.usesOrthogonalStationRoutes() {
		summary.Metrics.stationDiagonalRuns = stationDiagonalRuns(records)
	}
	return nil
}

// verifyBoundaryRates 职责：核对实际外部接口和规范边界净流。使用：所有物流报告的最终守恒检查。边界：一个物理接口可汇总多条同物品同方向的规范边。
func verifyBoundaryRates(ports []BoundaryPort, edges map[string]quant.FlowEdge, buildings int) error {
	type boundary struct {
		item int
		kind string
	}
	remaining := make(map[boundary]materialRate)
	for _, edge := range edges {
		if edge.FlowKind == "internal" {
			continue
		}
		key := boundary{edge.ItemID, edge.FlowKind}
		remaining[key] = exact.Add(remaining[key], edgeAmount(edge))
	}
	for _, port := range ports {
		edge, known := edges[port.EdgeID]
		if !known || edge.ItemID != port.ItemID || edge.FlowKind != port.Kind || port.Kind == "internal" || port.BuildingIndex < 0 || port.BuildingIndex >= buildings || !exact.IsPositive(port.rate) {
			return ruleProofError("外部接口缺少规范边、正流量或存活实体")
		}
		key := boundary{port.ItemID, port.Kind}
		remaining[key] = exact.Sub(remaining[key], port.rate)
	}
	for key, v := range remaining {
		if exact.Sign(v) != 0 {
			return ruleProofError(fmt.Sprintf("物品 %d 的 %s 边界接口有 %s/min 未结清", key.item, key.kind, v.RatString()))
		}
	}
	return nil
}
