package build

// 文件职责：从最终实体检查联产与补料首次合流的位置，并核对候选声明的消费行。
// 使用：RuleByproductPriority；边界：不穿越生产设备或物流塔库存猜测物料，不在本规则重新分配计划。

import (
	"fmt"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

const (
	priorityLocal uint8 = 1 << iota
	priorityFresh
)

type priorityReachKey struct{ owner, item int }

type priorityReachRow struct {
	row          *transportRow
	local, fresh materialRate
	gross, net   materialRate
	group        *byproductPriorityInput
}

func priorityReachError(key priorityReachKey, reason string) error {
	return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: fmt.Sprintf("最终联产来源核验，产线%d物品%d：%s", key.owner, key.item, reason)}
}

// priorityReachWalk 使用实际有向物料边，分别保存允许经门和门前的可达性。
func priorityReachWalk(graph map[*placed][]finalMaterialEdge, seeds []*placed, item int, stop map[*placed]bool) map[*placed]bool {
	seen := make(map[*placed]bool)
	queue := append([]*placed(nil), seeds...)
	for i := 0; i < len(queue); i++ {
		n := queue[i]
		if seen[n] {
			continue
		}
		seen[n] = true
		if stop[n] {
			continue
		}
		for _, edge := range graph[n] {
			if !seen[edge.target] && (edge.item == 0 || edge.item == item) {
				queue = append(queue, edge.target)
			}
		}
	}
	return seen
}

// priorityReachMask 把两个来源的独立追踪合并成只读分类。
func priorityReachMask(n *placed, a, c map[*placed]bool) uint8 {
	var mask uint8
	if a[n] {
		mask |= priorityLocal
	}
	if c[n] {
		mask |= priorityFresh
	}
	return mask
}

// validateFinalPriorityReach 只覆盖有真实优先设施或显式分段承诺的项目；普通行按其自己的真实份额验收。
func (b *builder) validateFinalPriorityReach() error {
	scopes := map[priorityReachKey]bool{}
	for _, group := range b.byproductInputs {
		if group != nil && group.row != nil {
			key := priorityReachKey{group.row.owner, group.item}
			if _, ok := scopes[key]; !ok {
				scopes[key] = false
			}
		}
	}
	for _, route := range b.transportRoutes {
		if route.to != nil && route.to.priorityPartitionItem > 0 {
			scopes[priorityReachKey{route.to.owner, route.to.priorityPartitionItem}] = true
		}
	}
	if len(scopes) == 0 {
		return nil
	}
	if b.flowGraph == nil {
		return &blueprint.Error{Code: "GEN_E_FLOW", Message: "最终联产来源缺少可信规范图"}
	}
	alive := make(map[*placed]bool, len(b.all))
	outputArms := map[*placed][]*placed{}
	inputArms := map[*placed][]*placed{}
	for _, p := range b.all {
		alive[p] = true
		if p.record.ItemID >= 2011 && p.record.ItemID <= 2014 && p.input != nil && p.output != nil {
			inputArms[p.output] = append(inputArms[p.output], p)
			outputArms[p.input] = append(outputArms[p.input], p)
		}
	}
	graph := finalMachineMaterialGraph(b.all)
	nodes := make(map[string]quant.FlowNode, len(b.flowGraph.Nodes))
	normative := make(map[string]quant.FlowEdge, len(b.flowGraph.Edges))
	for _, node := range b.flowGraph.Nodes {
		nodes[node.ID] = node
	}
	for _, edge := range b.flowGraph.Edges {
		normative[edge.ID] = edge
	}
	keys := make([]priorityReachKey, 0, len(scopes))
	for key := range scopes {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, c priorityReachKey) int {
		if a.owner != c.owner {
			return a.owner - c.owner
		}
		return a.item - c.item
	})
	for _, key := range keys {
		if err := b.checkGeneration("最终联产来源与实物门"); err != nil {
			return err
		}
		if err := b.checkPriorityReachScope(key, scopes[key], nodes, normative, alive, graph, inputArms, outputArms); err != nil {
			return err
		}
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "final-byproduct-source-reach", Status: "passed",
		Message: fmt.Sprintf("%d个联产消费范围通过规范份额、真实来源及首次合流核验；显式分段候选另按配置逐机复算", len(keys))})
	return nil
}

// checkPriorityReachScope 校验一个生产者所有真实消费行的来源，拒绝在任何优先口之前重新混源。
func (b *builder) checkPriorityReachScope(key priorityReachKey, segmented bool,
	nodes map[string]quant.FlowNode, normative map[string]quant.FlowEdge, alive map[*placed]bool,
	graph map[*placed][]finalMaterialEdge, inputArms, outputArms map[*placed][]*placed) error {
	fail := func(reason string) error { return priorityReachError(key, reason) }
	rows := map[*transportRow]*priorityReachRow{}
	var ordered []*priorityReachRow
	gates := map[*placed]bool{}
	localSeeds, freshSeeds := []*placed{}, []*placed{}
	seeded := map[*transportRow]bool{}
	edgeTotals := map[string]materialRate{}
	heads := map[*placed]*stationTransportLink{}
	for i := range b.stationLinks {
		link := &b.stationLinks[i]
		if !link.output && link.item == key.item {
			heads[link.head] = link
		}
	}
	for _, route := range b.transportRoutes {
		if route.to == nil || route.to.owner != key.owner || route.edge.ItemID != key.item || route.inputRole != recipeInputRole {
			continue
		}
		edge, ok := normative[route.edge.ID]
		source, sink := nodes[edge.SourceNodeID], nodes[edge.TargetNodeID]
		if !ok || edge.ItemID != key.item || edge.SourceNodeID != route.edge.SourceNodeID || edge.TargetNodeID != route.edge.TargetNodeID ||
			sink.Kind != "production" || sink.ProductionIndex != key.owner || !exact.IsPositive(route.rate) ||
			route.from == nil && (source.Kind != "external-source" || edge.FlowKind != "external-input") ||
			route.from != nil && (source.Kind != "production" || source.ProductionIndex != route.from.owner || edge.FlowKind != "internal") {
			return fail("实际路线未绑定原规范入边及其来源")
		}
		edgeTotals[edge.ID] = exact.Add(edgeTotals[edge.ID], route.rate)
		entry := rows[route.to]
		if entry == nil {
			entry = &priorityReachRow{row: route.to}
			rows[route.to] = entry
			ordered = append(ordered, entry)
		}
		isLocal := coupledProductionSource(route)
		if isLocal {
			entry.local = exact.Add(entry.local, route.rate)
		} else {
			entry.fresh = exact.Add(entry.fresh, route.rate)
		}
		if route.from == nil {
			seed := route.start
			if surfaceIsStationItem(route.boundary) {
				link := heads[route.start]
				if link == nil || link.tower != route.boundary || !validPriorityImportPort(link, key.item, alive) {
					return fail("进口必须来自实际库存的已连接供给口")
				}
				seed = link.belt
			}
			if !alive[seed] || !surfaceIsBelt(seed.record.ItemID) {
				return fail("进口缺少实际进料带")
			}
			freshSeeds = append(freshSeeds, seed)
			continue
		}
		if seeded[route.from] {
			continue
		}
		seeded[route.from] = true
		producer := route.from.line
		if producer == nil || len(producer.machines) != route.from.count {
			return fail("生产来源缺少完整实体行")
		}
		track := map[*placed]bool{}
		for _, p := range producer.outputForItem(key.item) {
			track[p] = true
		}
		layers, err := producer.machinePortLayers(alive)
		if err != nil {
			return fail(err.Error())
		}
		for _, machine := range producer.machines {
			if layers[machine] == 0 {
				continue
			}
			found := false
			for _, arm := range outputArms[machine] {
				if !alive[arm.output] || !surfaceIsBelt(arm.output.record.ItemID) || !track[arm.output] {
					continue
				}
				filter := int(arm.record.FilterID)
				if filter != key.item && (filter != 0 || len(route.from.recipe.Results) != 1) {
					return fail("生产源的实际分拣器过滤与物料不符")
				}
				found = true
				if isLocal {
					localSeeds = append(localSeeds, arm.output)
				} else {
					freshSeeds = append(freshSeeds, arm.output)
				}
			}
			if !found {
				return fail("生产底座缺少对应物料轨的出货臂")
			}
		}
	}
	for _, edge := range normative {
		sink := nodes[edge.TargetNodeID]
		if edge.ItemID == key.item && sink.Kind == "production" && sink.ProductionIndex == key.owner &&
			!exact.Equal(edgeTotals[edge.ID], edgeAmount(edge)) {
			return fail("同一消费范围的各来源规范份额不守恒")
		}
	}
	for _, group := range b.byproductInputs {
		if group.item != key.item || group.row.owner != key.owner {
			continue
		}
		entry := rows[group.row]
		if entry == nil || entry.group != nil || gates[group.gate] || !alive[group.gate] {
			return fail("优先门不是其唯一已声明实物消费口")
		}
		entry.group, gates[group.gate] = group, true
	}
	// 同一物料可合法供给其它产线；只核验能实际通向本消费范围的支路。
	reverse := make(map[*placed][]finalMaterialEdge, len(graph))
	for from, arcs := range graph {
		for _, arc := range arcs {
			if arc.item == 0 || arc.item == key.item {
				reverse[arc.target] = append(reverse[arc.target], finalMaterialEdge{target: from})
			}
		}
	}
	targets := []*placed{}
	for _, info := range ordered {
		i := slices.Index(info.row.recipe.Items, key.item)
		if info.row.line != nil && i >= 0 && i < len(info.row.line.inputs) {
			targets = append(targets, info.row.line.inputs[i]...)
		}
	}
	relevant := priorityReachWalk(reverse, targets, key.item, nil)
	local, fresh := priorityReachWalk(graph, localSeeds, key.item, nil), priorityReachWalk(graph, freshSeeds, key.item, nil)
	preLocal, preFresh := priorityReachWalk(graph, localSeeds, key.item, gates), priorityReachWalk(graph, freshSeeds, key.item, gates)
	for n := range local {
		if relevant[n] && fresh[n] && !gates[n] && (preLocal[n] || preFresh[n]) {
			return fail("两类来源在真实优先门之前或绕过门发生共轨")
		}
	}
	gateFeeds := map[*placed]*placed{}
	for gate := range gates {
		for n := range priorityReachWalk(graph, []*placed{gate}, key.item, nil) {
			if !relevant[n] {
				continue
			}
			if previous := gateFeeds[n]; previous != nil && previous != gate {
				return fail("不同已声明优先门的下游又合流")
			}
			gateFeeds[n] = gate
		}
	}
	inlets := map[*placed]map[*placed]bool{}
	for from, arcs := range graph {
		for _, arc := range arcs {
			if gates[arc.target] && (arc.item == 0 || arc.item == key.item) {
				if inlets[arc.target] == nil {
					inlets[arc.target] = map[*placed]bool{}
				}
				inlets[arc.target][from] = true
			}
		}
	}
	claimed := map[*placed]bool{}
	for _, info := range ordered {
		row := info.row
		if row.count <= 0 || row.info.MachineCount <= 0 || row.line == nil || len(row.line.machines) != row.count {
			return fail("消费行没有实际机器或可信配置")
		}
		share := exact.Frac(int64(row.count), int64(row.info.MachineCount))
		net, err := productionRoleInputRate(row.info, row.recipe, key.item, recipeInputRole)
		if err != nil {
			return err
		}
		gross, err := configuredRoleInputRate(row.info, row.recipe, key.item, recipeInputRole)
		if err != nil {
			return err
		}
		info.net, info.gross = exact.Mul(net, share), exact.Mul(gross, share)
		if !exact.Equal(exact.Add(info.local, info.fresh), info.net) || exact.Cmp(info.net, info.gross) > 0 {
			return fail("实物消费行的总份额与规范需求或配置毛流不一致")
		}
		var want uint8
		if exact.IsPositive(info.local) {
			want |= priorityLocal
		}
		if exact.IsPositive(info.fresh) {
			want |= priorityFresh
		}
		if want == priorityLocal|priorityFresh {
			g := info.group
			if g == nil || len(g.local) == 0 || len(g.fresh) == 0 || !local[g.gate] || !fresh[g.gate] ||
				len(inlets[g.gate]) != 2 || !inlets[g.gate][g.local[len(g.local)-1]] || !inlets[g.gate][g.fresh[len(g.fresh)-1]] ||
				g.gate.record.ItemID != 2020 || int(g.gate.record.FilterID) != key.item ||
				!slices.Equal(g.gate.record.Parameters, []int32{0, 0, 0, 1, 8, int32(key.item)}) ||
				g.local[len(g.local)-1].record.OutputToSlot != 3 || g.fresh[len(g.fresh)-1].record.OutputToSlot != 2 ||
				priorityReachMask(g.local[len(g.local)-1], preLocal, preFresh) != priorityLocal ||
				priorityReachMask(g.fresh[len(g.fresh)-1], preLocal, preFresh) != priorityFresh {
				return fail("同一实际优先门的两侧来料方向未被物理链证明")
			}
		} else if want == 0 || info.group != nil {
			return fail("纯供消费行与已登记门或来源不一致")
		}
		i := slices.Index(row.recipe.Items, key.item)
		if i < 0 || i >= len(row.line.inputs) {
			return fail("实际消费行缺少该物料的轨道")
		}
		track := map[*placed]bool{}
		for _, belt := range row.line.inputs[i] {
			track[belt] = true
		}
		layers, err := row.line.machinePortLayers(alive)
		if err != nil {
			return fail(err.Error())
		}
		for _, machine := range row.line.machines {
			if claimed[machine] {
				return fail("同一消费机器被多行重复声明")
			}
			claimed[machine] = true
			if layers[machine] == 0 {
				continue
			}
			found := false
			for _, arm := range inputArms[machine] {
				if !track[arm.input] {
					continue
				}
				if int(arm.record.FilterID) != 0 && int(arm.record.FilterID) != key.item ||
					priorityReachMask(arm.input, local, fresh) != want ||
					(want == priorityLocal|priorityFresh && (priorityReachMask(arm.input, preLocal, preFresh) != 0 ||
						gateFeeds[arm.input] != info.group.gate)) {
					return fail("最终逐机可达来源与本候选的真实消费行声明不符")
				}
				found = true
			}
			if !found {
				return fail("消费底座缺少对应来源的真实进料臂")
			}
		}
	}
	if len(ordered) == 0 || len(claimed) != ordered[0].row.info.MachineCount {
		return fail("已核验来源的消费机器数与规范计划不符")
	}
	if segmented && !verifyPriorityMachinePartition(ordered) {
		return fail("明确承诺分段的候选没有兑现整机纯供与唯一临界份额")
	}
	return nil
}

func surfaceIsStationItem(p *placed) bool { return p != nil && surfaceIsStation(p.record.ItemID) }

// validPriorityImportPort 从最终实际短带连接和塔库存字段核对进口角色。
func validPriorityImportPort(link *stationTransportLink, item int, alive map[*placed]bool) bool {
	if !alive[link.tower] || !alive[link.belt] || link.belt.input != link.tower || link.slot < 0 || link.slot >= 12 ||
		int(link.belt.record.InputFromSlot) != link.slot {
		return false
	}
	p := link.tower.record.Parameters
	base := 192 + link.slot*4
	if len(p) <= base+1 || p[base] != 1 || p[base+1] <= 0 || p[base+1] > 5 {
		return false
	}
	offset := int(p[base+1]-1) * 6
	return p[offset] == int32(item) && p[offset+1] == 2 && (link.tower.record.ItemID != 2104 || p[offset+2] == 2)
}

// verifyPriorityMachinePartition 独立重算严格模式的整机份额和余数；一般优先工厂不采用此策略。
func verifyPriorityMachinePartition(rows []*priorityReachRow) bool {
	if len(rows) == 0 {
		return false
	}
	per := exact.MustQuo(rows[0].gross, exact.Int(int64(rows[0].row.count)))
	if !exact.IsPositive(per) {
		return false
	}
	totalLocal, remLocal, remFresh := exact.Zero(), exact.Zero(), exact.Zero()
	pure, mixed, all := 0, 0, 0
	for _, r := range rows {
		if !exact.Equal(r.gross, exact.Mul(per, exact.Int(int64(r.row.count)))) || !exact.Equal(r.gross, r.net) {
			return false
		}
		totalLocal = exact.Add(totalLocal, r.local)
		all += r.row.count
		if exact.IsPositive(r.local) && exact.IsPositive(r.fresh) {
			mixed += r.row.count
			remLocal, remFresh = exact.Add(remLocal, r.local), exact.Add(remFresh, r.fresh)
		} else if exact.IsPositive(r.local) {
			pure += r.row.count
		}
	}
	full := rateFloorCount(exact.MustQuo(totalLocal, per))
	optional := 0
	rem := exact.Sub(totalLocal, exact.Mul(exact.Int(int64(full)), per))
	if exact.IsPositive(rem) {
		optional = 1
	}
	return pure == full && mixed == optional && all == rows[0].row.info.MachineCount &&
		exact.Equal(remLocal, rem) && exact.Equal(remFresh, exact.Sub(exact.Mul(exact.Int(int64(optional)), per), rem))
}
