package build

// 文件职责：核销切面两侧的真实料带和本地物流库存，并按原规范边输出一次份额。

import (
	"context"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

func periodicProductionOwners(lines []*line) map[int]bool {
	owners := map[int]bool{}
	for _, l := range lines {
		if l.machineDirect && len(l.machines) > 0 {
			owners[l.machines[0].owner] = true
		}
	}
	return owners
}

// validateJoinedPeriodicStations 复算实塔槽、真实链和普通产线独立带的毛容量。
func (b *builder) validateJoinedPeriodicStations(ctx context.Context, req Request, records []blueprint.Building) error {
	if err := validateStationPorts(ctx, records, b.warperStock); err != nil {
		return err
	}
	owners := periodicProductionOwners(b.machineLines)
	indices := make(map[*placed]int, len(b.all))
	for i, p := range b.all {
		indices[p] = i
	}
	tracks := map[*placed][]*line{}
	for _, l := range b.machineLines {
		if l.machineDirect {
			continue
		}
		for _, side := range [][][]*placed{l.inputs, l.outputRows()} {
			for _, track := range side {
				for _, p := range track {
					tracks[p] = append(tracks[p], l)
				}
			}
		}
	}
	external := map[int]bool{}
	for _, edge := range b.flowGraph.Edges {
		if edge.FlowKind != "internal" {
			external[edge.ItemID] = true
		}
	}
	usedSlots := map[[2]int]bool{}
	heads := map[*placed]bool{}
	for i := range b.stationLinks {
		if err := ctx.Err(); err != nil {
			return err
		}
		link := &b.stationLinks[i]
		if heads[link.head] || len(link.path) == 0 || link.slot < 0 || link.slot >= 12 || !exact.IsPositive(link.rate) || exact.Cmp(link.rate, b.logistics.beltCapacity) > 0 {
			return periodicUnsupported("接合塔重复带头或份额越过单带容量")
		}
		for _, p := range append(append([]*placed(nil), link.path...), link.head, link.tower, link.belt) {
			if _, exists := indices[p]; !exists {
				return periodicUnsupported("真实塔接合包含已丢失实体")
			}
		}
		key := [2]int{indices[link.tower], link.slot}
		if usedSlots[key] {
			return periodicUnsupported("接合塔使用重复物理口")
		}
		heads[link.head], usedSlots[key] = true, true
		if err := validateStationLink(link, indices, records); err != nil {
			return err
		}
		for _, p := range append(slices.Clone(link.path), link.head) {
			if p.record.ItemID != int16(2000+b.setting.BeltLv) {
				return periodicUnsupported("接合路由的真实带级与容量不符")
			}
		}
		local, remote := int32(2), int32(0)
		if link.output {
			local = 1
		}
		if b.policy.station.Config.DualRoleFields && external[link.item] {
			remote = local
		}
		parameters := records[indices[link.tower]].Parameters
		found := false
		for slot := range b.policy.station.Config.ItemSlots {
			if parameters[slot*6] == int32(link.item) {
				found = parameters[slot*6+1] == local && parameters[slot*6+2] == remote
				break
			}
		}
		if !found {
			return periodicUnsupported("接合库存的本地或远程供需角色与内外物料不符")
		}
		if owners[link.owner] {
			continue
		}
		lines := tracks[link.head]
		if len(lines) == 0 || link.owner < 0 || link.owner >= len(req.productions) {
			return periodicUnsupported("普通塔口没有真实机器行和物料轨")
		}
		production := req.productions[link.owner]
		if production.Capacity == nil || production.MachineCount <= 0 {
			return periodicUnsupported("普通产线缺少可信毛容量")
		}
		planned, gross := production.netInputs, production.facts.ConfiguredGrossInputs
		if link.output {
			planned, gross = production.netOutputs, production.facts.ConfiguredGrossOutputs
		}
		count := 0
		seen := map[*line]bool{}
		for _, l := range lines {
			if seen[l] {
				continue
			}
			seen[l] = true
			if len(l.machines) == 0 || l.machines[0].owner != link.owner {
				return periodicUnsupported("普通塔口跨产线共用同一物理轨")
			}
			rack, items := l.inputs, l.recipe.Items
			if link.output {
				rack, items = l.outputRows(), l.recipe.Results
			}
			port := slices.Index(items, link.item)
			if port < 0 || port >= len(rack) || !slices.Contains(rack[port], link.head) {
				return periodicUnsupported("普通塔口没有匹配方向的配方物料带")
			}
			for _, belt := range rack[port] {
				if belt.record.ItemID != int16(2000+b.setting.BeltLv) {
					return periodicUnsupported("普通产线存在低于声明带级的实体")
				}
			}
			count += len(l.machines)
		}
		fraction := exact.Frac(int64(count), int64(production.MachineCount))
		operating, full := exact.Mul(planned[link.item], fraction), exact.Mul(gross[link.item], fraction)
		if !exact.Equal(operating, link.rate) || exact.Cmp(full, operating) < 0 || exact.Cmp(full, b.logistics.beltCapacity) > 0 {
			return periodicUnsupported("普通产线塔带未覆盖配置毛流或计划净流")
		}
	}
	appendUniqueRuleChecks(b, LogisticsCheck{RuleID: "periodic-joined-stations", Status: "passed",
		Message: "原内部边分别核对上游供货、下游需求的真实本地库存、带口及毛流"},
		LogisticsCheck{RuleID: "station-fleet", Status: "unverified", Message: "离线蓝图未模拟本地物流机队和持续供料"})
	return nil
}

type periodicJoinedLaneEnd struct {
	rate, capacity materialRate
	tower, belt    *placed
	indices        []int
}

// joinPeriodicStationLanes 让周期侧实体路径与普通侧实际塔路径按同一规范 ID 配对。
func (b *builder) joinPeriodicStationLanes(indices map[*placed]int, beltRates map[*placed]materialRate, totals map[string]materialRate) error {
	summary := b.logistics
	if len(summary.Lanes) != len(b.transportRoutes) {
		return periodicUnsupported("周期物料路与证据条数不同")
	}
	periodic := periodicProductionOwners(b.machineLines)
	nodes := map[string]quant.FlowNode{}
	ownerNodes := map[int]string{}
	for _, node := range b.flowGraph.Nodes {
		nodes[node.ID] = node
		if node.Kind == "production" {
			ownerNodes[node.ProductionIndex] = node.ID
		}
	}
	linkAt := map[*placed]*stationTransportLink{}
	regular := map[string][]*stationTransportLink{}
	remaining := map[*stationTransportLink]materialRate{}
	for i := range b.stationLinks {
		link := &b.stationLinks[i]
		linkAt[link.head] = link
		if !periodic[link.owner] {
			node := ownerNodes[link.owner]
			regular[node] = append(regular[node], link)
			remaining[link] = link.rate
		}
	}
	covered := map[string]bool{}
	take, give := map[string][]periodicJoinedLaneEnd{}, map[string][]periodicJoinedLaneEnd{}
	current := slices.Clone(summary.Lanes)
	summary.Lanes = summary.Lanes[:0]
	for i, route := range b.transportRoutes {
		lane := current[i]
		if route.edge.FlowKind != "internal" || route.from != nil && route.to != nil {
			covered[lane.EdgeID] = true
			summary.Lanes = append(summary.Lanes, lane)
			continue
		}
		head := route.start
		ends := take
		if route.to == nil {
			head, ends = route.end, give
		}
		link := linkAt[head]
		if link == nil || link.tower != route.boundary || link.output != (route.to == nil) || link.item != route.edge.ItemID {
			return transportAllocationError(route.edge, route.rate, "周期切面的本地塔口失配")
		}
		ends[lane.EdgeID] = append(ends[lane.EdgeID], periodicJoinedLaneEnd{lane.rate, lane.capacity, link.tower, link.belt, lane.BuildingIndices})
	}
	for _, edge := range b.flowGraph.Edges {
		if covered[edge.ID] {
			continue
		}
		ends := [2][]periodicJoinedLaneEnd{give[edge.ID], take[edge.ID]}
		for side, nodeID := range []string{edge.SourceNodeID, edge.TargetNodeID} {
			node := nodes[nodeID]
			if node.Kind != "production" {
				ends[side] = []periodicJoinedLaneEnd{{rate: edgeAmount(edge), capacity: nil}}
				continue
			}
			if periodic[node.ProductionIndex] {
				continue
			}
			used, err := consumeStationLinks(edge, findStationLinks(edge, regular, side == 0), remaining)
			if err != nil {
				return transportAllocationError(edge, edgeAmount(edge), "普通侧塔口计划净流不闭合")
			}
			for _, use := range used {
				link := use.link
				chain := append(slices.Clone(link.path), link.head)
				seen := map[*placed]bool{}
				for _, p := range chain {
					if !seen[p] {
						beltRates[p] = exact.Add(beltRates[p], use.rate)
						seen[p] = true
					}
				}
				ends[side] = append(ends[side], periodicJoinedLaneEnd{use.rate, summary.beltCapacity, link.tower, link.belt, stationLinkBuildingIndices([]*stationTransportLink{link}, indices)})
			}
		}
		if err := appendPeriodicJoinedEdge(summary, indices, edge, ends); err != nil {
			return err
		}
		totals[edge.ID] = edgeAmount(edge)
	}
	for _, left := range remaining {
		if exact.IsPositive(exact.Abs(left)) {
			return periodicUnsupported("普通塔口存在未核销的规范份额")
		}
	}
	inputs := map[int]bool{}
	for _, port := range summary.ExternalPorts {
		if port.Kind == "external-input" {
			inputs[port.BuildingIndex] = true
		}
	}
	summary.Metrics.ExternalInputCount = len(inputs)
	return nil
}

func appendPeriodicJoinedEdge(summary *LogisticsSummary, indices map[*placed]int, edge quant.FlowEdge, ends [2][]periodicJoinedLaneEnd) error {
	for _, side := range ends {
		total := exact.Zero()
		for _, use := range side {
			total = exact.Add(total, use.rate)
		}
		if !exact.Equal(total, edgeAmount(edge)) {
			return transportAllocationError(edge, total, "切面两侧规范速率不同")
		}
	}
	give, take := ends[0], ends[1]
	i, j := 0, 0
	for i < len(give) && j < len(take) {
		a, c := &give[i], &take[j]
		part := exact.Min(a.rate, c.rate)
		capacity := exact.MinCap(a.capacity, c.capacity)
		if !exact.IsPositive(part) || !exact.IsPositive(capacity) || exact.Cmp(part, capacity) > 0 ||
			edge.FlowKind == "internal" && (a.tower == nil || c.tower == nil || a.tower == c.tower || len(a.indices) == 0 || len(c.indices) == 0) {
			return transportAllocationError(edge, part, "接合份额缺少不同的真实供货和需求塔，或超过运力")
		}
		buildings := append(slices.Clone(a.indices), c.indices...)
		summary.Lanes = append(summary.Lanes, TransportLane{EdgeID: edge.ID, ItemID: edge.ItemID, SourceNodeID: edge.SourceNodeID, TargetNodeID: edge.TargetNodeID,
			FlowKind: edge.FlowKind, rate: part, capacity: capacity, utilization: exact.MustQuo(part, capacity), BuildingIndices: buildings})
		if edge.FlowKind != "internal" {
			boundary := a.belt
			if edge.FlowKind == "external-input" {
				boundary = c.belt
			}
			index, ok := indices[boundary]
			if !ok {
				return transportAllocationError(edge, part, "外部份额缺少可定位的实塔带")
			}
			summary.ExternalPorts = append(summary.ExternalPorts, BoundaryPort{EdgeID: edge.ID, ItemID: edge.ItemID, Kind: edge.FlowKind,
				rate: part, BuildingIndex: index, X: boundary.a.x, Y: boundary.a.y, Z: boundary.a.z})
		}
		a.rate = exact.Sub(a.rate, part)
		c.rate = exact.Sub(c.rate, part)
		if exact.Sign(a.rate) <= 0 {
			i++
		}
		if exact.Sign(c.rate) <= 0 {
			j++
		}
	}
	return nil
}
