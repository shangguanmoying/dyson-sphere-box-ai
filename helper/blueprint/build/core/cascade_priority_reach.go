package build

// 文件职责：从规范净边及最终实物证明下料优先与末级出货。
// 使用：必需的副产物优先规则；边界：机器加工与库存不充当主带，不以候选的级联登记判定是否应验收。

import (
	"fmt"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// cascadePriorityScope 职责：关联同物品的规范优先次序、真实净来源与消费锚点；使用：从最终关系重建；边界：合流后按同料供给复核。
type cascadePriorityScope struct {
	item    int
	edges   []quant.FlowEdge
	tiers   map[int]int
	sources map[*transportRow]*placed
	sinks   map[*placed]int
}

// cascadePrioritySpan 职责：记录从一个实体实际可达的消费顺位范围；使用：反向遍历；边界：count用于拒绝缺少中间顺位的并行支路。
type cascadePrioritySpan struct {
	first, last, count int
}

// cascadePriorityError 职责：定位失效的物料和连接；使用：优先规则；边界：不把缺少证明降级为提示。
func cascadePriorityError(item int, reason string) error {
	return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: fmt.Sprintf("物品%d输出级联：%s", item, reason)}
}

// validateCascadePriorityRecords 职责：核对实物图采用的槽位、参数和实体引用与最终文档一致；
// 使用：级联有向证明之前；边界：带间接收槽的独占编号由粘贴连接规则复核。
func (b *builder) validateCascadePriorityRecords(records []blueprint.Building) error {
	fail := func() error {
		return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "输出级联证明引用的建筑、槽位或方向与最终文档不一致"}
	}
	if len(records) != len(b.all) {
		return fail()
	}
	ids := make(map[*placed]int32, len(records))
	for i, entity := range b.all {
		ids[entity] = records[i].Index
	}
	byID := func(entity *placed) int32 {
		if id, ok := ids[entity]; ok {
			return id
		}
		return -1
	}
	for i, entity := range b.all {
		record, actual := records[i], entity.record
		if record.ItemID != actual.ItemID || record.RecipeID != actual.RecipeID {
			return fail()
		}
		switch {
		case record.ItemID == 2020:
			if record.ModelIndex != actual.ModelIndex || record.FilterID != actual.FilterID ||
				record.Yaw != actual.Yaw || record.Yaw2 != actual.Yaw2 ||
				!cascadeHeightMatches(record.LocalOffset.Z, entity.a.z) ||
				!slices.Equal(record.Parameters, actual.Parameters) || record.InputObjIdx != byID(entity.input) || record.OutputObjIdx != byID(entity.output) {
				return fail()
			}
		case surfaceIsBelt(record.ItemID):
			if record.InputObjIdx != byID(entity.input) || record.OutputObjIdx != byID(entity.output) ||
				entity.splitterPortLink != nil && !cascadeHeightMatches(record.LocalOffset.Z, entity.a.z) ||
				entity.input != nil && entity.input.record.ItemID == 2020 && record.InputFromSlot != actual.InputFromSlot ||
				entity.output != nil && entity.output.record.ItemID == 2020 && record.OutputToSlot != actual.OutputToSlot {
				return fail()
			}
		case record.ItemID >= 2011 && record.ItemID <= 2014:
			if record.FilterID != actual.FilterID || record.InputObjIdx != byID(entity.input) || record.OutputObjIdx != byID(entity.output) {
				return fail()
			}
		}
	}
	return nil
}

// cascadeHeightMatches 职责：比较原生带高和最终记录；使用：冻结文档槽位校验；边界：只放行float32投影误差。
func cascadeHeightMatches(written float32, original float64) bool {
	return math.Abs(float64(written)-original) <= 1e-5
}

// validateCascadePriorityReach 职责：强制核验规范图有消费竞争的物品；使用：原输入优先证明之后；
// 边界：纯旧图不发诊断，所有竞争物品通过才写一次报告。
// 逻辑流：1. 提取规范等级与顺位 => 2. 从行及边界绑定净来源和去向 => 3. 重建并遍历最终带网 => 4. 复核每处分流。
func (b *builder) validateCascadePriorityReach(graph *quant.FlowGraph, records []blueprint.Building) error {
	if !hasCascadeOutputs(graph) {
		return nil
	}
	if records != nil {
		if err := b.validateCascadePriorityRecords(records); err != nil {
			return err
		}
	}
	var scopes []*cascadePriorityScope
	byItem := map[int]*cascadePriorityScope{}
	nodes := map[string]quant.FlowNode{}
	for _, node := range graph.Nodes {
		nodes[node.ID] = node
	}
	for _, edge := range graph.Edges {
		if edge.ConsumptionTier == 0 {
			continue
		}
		item := edge.ItemID
		scope := byItem[item]
		if scope == nil {
			scope = &cascadePriorityScope{item: item, tiers: map[int]int{}, sources: map[*transportRow]*placed{}, sinks: map[*placed]int{}}
			scopes = append(scopes, scope)
			byItem[item] = scope
		}
		if edge.ConsumptionTier < 1 || edge.ConsumptionTier > 3 || edge.ConsumptionOrder < 1 ||
			(edge.ConsumptionTier == 3) == (nodes[edge.TargetNodeID].Kind == "production") {
			return cascadePriorityError(item, "规范边的消费等级、顺位或边界角色无效")
		}
		scope.edges = append(scope.edges, edge)
	}
	alive := make(map[*placed]bool, len(b.all))
	heights := make(map[*placed]float32, len(b.all))
	for i, entity := range b.all {
		alive[entity] = true
		heights[entity] = float32(entity.a.z)
		if records != nil {
			heights[entity] = records[i].LocalOffset.Z
		}
	}
	actual := finalMachineMaterialGraph(b.all)
	for _, scope := range scopes {
		if err := b.checkGeneration("输出级联终检"); err != nil {
			return err
		}
		if err := b.bindCascadePriorityScope(scope, nodes, alive, actual); err != nil {
			return err
		}
		if err := b.checkCascadePriorityScope(scope, alive, actual, heights); err != nil {
			return err
		}
	}
	appendUniqueRuleChecks(b, LogisticsCheck{RuleID: "cascade-output-priority", Status: "passed",
		Message: fmt.Sprintf("%d种物品的净出货按规范消费顺位通过实际优先下料门，末级溢流接到出货边界", len(scopes))})
	return nil
}

// bindCascadePriorityScope 职责：用规范边约束真实行口和外部末端；使用：有向图验收前；边界：路线只提供行及端点身份，声明的共享路径不作为优先证明。
func (b *builder) bindCascadePriorityScope(scope *cascadePriorityScope, nodes map[string]quant.FlowNode, alive map[*placed]bool, actual map[*placed][]finalMaterialEdge) error {
	fail := func(reason string) error { return cascadePriorityError(scope.item, reason) }
	normative := map[string]quant.FlowEdge{}
	totals := map[string]materialRate{}
	for _, edge := range scope.edges {
		normative[edge.ID] = edge
	}
	for _, route := range b.transportRoutes {
		edge, ok := normative[route.edge.ID]
		if !ok {
			continue
		}
		source, target := nodes[edge.SourceNodeID], nodes[edge.TargetNodeID]
		if !quant.EqualFlowEdge(edge, route.edge) || !exact.IsPositive(route.rate) ||
			(source.Kind == "production") != (route.from != nil) || (target.Kind == "production") != (route.to != nil) ||
			route.from != nil && route.from.owner != source.ProductionIndex || route.to != nil && route.to.owner != target.ProductionIndex {
			return fail("实际份额与规范净边的来源、去向或数量不符")
		}
		totals[edge.ID] = exact.Add(totals[edge.ID], route.rate)
		if route.from == nil {
			continue // 外部补料由输入侧规则验收，不能充当级联净来源。
		}
		if scope.sources[route.from] == nil {
			head, err := cascadeNetSource(route.from, scope.item, alive, actual)
			if err != nil {
				return err
			}
			scope.sources[route.from] = head
		}
		sink := route.end
		if route.to != nil {
			entry := route.to.inputEndpoint(scope.item, route.inputRole)
			if !alive[entry] || !finalMaterialReaches(actual, sink, entry, scope.item) {
				return fail("实际下料带未连接规范消费行入口")
			}
		} else {
			sink = b.cascadeBoundaryBelt(route, alive)
		}
		if !alive[sink] || !surfaceIsBelt(sink.record.ItemID) {
			return fail("规范消费端或末级出口缺少真实接带")
		}
		order := edge.ConsumptionOrder
		if previous := scope.sinks[sink]; previous != 0 && previous != order {
			return fail("不同优先顺位共用了同一个下料口")
		}
		scope.sinks[sink] = order
		scope.tiers[order] = edge.ConsumptionTier
	}
	for _, edge := range scope.edges {
		if !exact.Equal(totals[edge.ID], edgeAmount(edge)) {
			return fail("实际路线遗漏了规范净边的精确份额")
		}
		if scope.tiers[edge.ConsumptionOrder] != edge.ConsumptionTier {
			return fail("消费顺位缺少厂内净供应或末级出口")
		}
	}
	return nil
}

// cascadeNetSource 职责：定位真实行的独立净出货带；使用：停在本地回收的溢流槽之后；边界：同物品毛回流行不能用投料轨替代净来源。
func cascadeNetSource(row *transportRow, item int, alive map[*placed]bool, actual map[*placed][]finalMaterialEdge) (*placed, error) {
	fail := func(reason string) (*placed, error) { return nil, cascadePriorityError(item, reason) }
	if row.line == nil || row.count <= 0 || len(row.line.machines) != row.count {
		return fail("净来源缺少完整的实际生产行")
	}
	for _, machine := range row.line.machines {
		if !alive[machine] || machine.owner != row.owner || int(machine.record.RecipeID) != row.recipe.ID {
			return fail("净来源没有匹配的实际配方机器")
		}
	}
	track := row.line.outputForItem(item)
	if !slices.Contains(row.recipe.Results, item) || len(track) == 0 || !alive[track[0]] || !surfaceIsBelt(track[0].record.ItemID) {
		return fail("生产行缺少独立产物带")
	}
	if !slices.Contains(row.recipe.Items, item) {
		return track[0], nil
	}
	for _, recycle := range row.recycles {
		if recycle.item != item {
			continue
		}
		gate := recycle.outputGate
		if !alive[gate] || gate.record.ItemID != 2020 || len(recycle.surplus) == 0 || !alive[recycle.surplus[0]] ||
			!exact.IsPositive(recycle.netOutput) || recycle.surplus[0].input != gate || recycle.surplus[0].record.InputFromSlot == recycle.outputSlot ||
			recycle.outputSlot < 0 || recycle.outputSlot > 3 || gate.record.FilterID != 0 ||
			recycle.route == nil || !alive[recycle.route.start] || recycle.route.start.input != gate ||
			recycle.route.start.record.InputFromSlot != recycle.outputSlot ||
			!finalMaterialReaches(actual, track[0], gate, item) {
			return fail("净来源没有从本地回流门的真实溢流槽引出")
		}
		parameters := splitterGateParameters(true, recycle.outputSlot)
		if !slices.Equal(gate.record.Parameters, parameters[:]) {
			return fail("净出货前的本地回流门未保留无过滤优先回收")
		}
		return recycle.surplus[0], nil
	}
	return fail("同物品毛输入及产出缺少本地优先回流门")
}

// cascadeBoundaryBelt 职责：定位末级供货的最终实物接点；使用：直带、配送箱或物流塔边界；边界：遇库存止步，不把库存作为连接。
func (b *builder) cascadeBoundaryBelt(route *transportRoute, alive map[*placed]bool) *placed {
	boundary := route.boundary
	if !alive[boundary] {
		return nil
	}
	if surfaceIsBelt(boundary.record.ItemID) {
		if boundary.output == nil {
			return boundary
		}
		return nil
	}
	for _, link := range b.stationLinks {
		if link.tower == boundary && link.item == route.edge.ItemID && link.output &&
			link.head == route.end && alive[link.belt] && link.belt.output == boundary {
			return link.belt
		}
	}
	if b.denseFlyBlackbox != nil {
		for _, facility := range b.denseFlyBlackbox.facilities {
			endpoint := facility.endpoint
			if endpoint == nil || endpoint.input || endpoint.item != route.edge.ItemID || endpoint.delivery != boundary ||
				endpoint.link != route.end || !alive[endpoint.box] || boundary.input != endpoint.box {
				continue
			}
			for _, arm := range endpoint.arms {
				if alive[arm] && alive[arm.input] && arm.output == endpoint.box &&
					flyBeltReaches(endpoint.link, arm.input) {
					return arm.input
				}
			}
		}
	}
	return nil
}

// checkCascadePriorityScope 职责：沿最终实际带图复核并行供给、下料与溢流；使用：消费锚点绑定后；
// 边界：到达消费或出货的第一接点即结束，外部补料不能倒灌净供给干线。
func (b *builder) checkCascadePriorityScope(scope *cascadePriorityScope, alive map[*placed]bool, actual map[*placed][]finalMaterialEdge, heights map[*placed]float32) error {
	fail := func(reason string) error { return cascadePriorityError(scope.item, reason) }
	if len(scope.sources) == 0 || len(scope.tiers) < 2 {
		return fail("缺少真实净来源或竞争顺位")
	}
	grouped := map[int][]*placed{}
	stops := map[*placed]bool{}
	for sink, order := range scope.sinks {
		grouped[order] = append(grouped[order], sink)
		stops[sink] = true
	}
	back := map[*placed][]finalMaterialEdge{}
	for from, edges := range actual {
		if stops[from] {
			continue
		}
		for _, edge := range edges {
			if edge.item == 0 || edge.item == scope.item {
				back[edge.target] = append(back[edge.target], finalMaterialEdge{target: from})
			}
		}
	}
	orders := make([]int, 0, len(grouped))
	for order := range grouped {
		orders = append(orders, order)
	}
	slices.Sort(orders)
	ranges := map[*placed]cascadePrioritySpan{}
	for i, order := range orders {
		if err := b.checkGeneration("输出级联消费顺位"); err != nil {
			return err
		}
		if i > 0 && scope.tiers[order] < scope.tiers[orders[i-1]] {
			return fail("规范消费等级与顺序不一致")
		}
		for node := range priorityReachWalk(back, grouped[order], scope.item, nil) {
			span := ranges[node]
			if span.count == 0 {
				span.first = order
			}
			span.last, span.count = order, span.count+1
			ranges[node] = span
		}
	}
	var seeds []*placed
	roots := map[*placed]bool{}
	for row, seed := range scope.sources {
		if ranges[seed].count != len(orders) || roots[seed] {
			return fail("净出货源重复，或绕开了完整的厂内消费及末级序列")
		}
		track := row.line.outputForItem(scope.item)
		for _, previous := range back[seed] {
			if seed == track[0] && slices.Contains(track, previous.target) ||
				seed != track[0] && previous.target == seed.input {
				continue
			}
			return fail("净出货首带混入无规范净来源的带路")
		}
		roots[seed] = true
		seeds = append(seeds, seed)
	}
	// 旁路罐只在独立缓冲规则中跨库存复核，级联干线沿旁路主带继续。
	bufferReturns := map[*placed]bool{}
	bufferBranches := map[[2]*placed]bool{}
	for _, buffer := range b.productionBuffers {
		if bufferFluid(scope.item) && buffer.item == scope.item && scope.sources[buffer.row] != nil &&
			len(buffer.storeOutlet) > 0 && len(buffer.storeIntake) > 0 &&
			len(buffer.gates) == 2 && buffer.storeOutlet[0].input == buffer.store &&
			buffer.storeIntake[len(buffer.storeIntake)-1].output == buffer.store && alive[buffer.store] {
			bufferReturns[buffer.storeOutlet[len(buffer.storeOutlet)-1]] = true
			bufferBranches[[2]*placed{buffer.gates[0], buffer.storeIntake[0]}] = true
		}
	}
	for pair := range bufferBranches {
		if ranges[pair[1]].count != 0 {
			return fail("旁路储罐的入口带绕接消费或对外出货")
		}
		filtered := slices.DeleteFunc(slices.Clone(actual[pair[0]]), func(edge finalMaterialEdge) bool {
			return edge.target == pair[1]
		})
		actual[pair[0]] = filtered
	}
	active := priorityReachWalk(actual, seeds, scope.item, stops)
	for sink, order := range scope.sinks {
		if !active[sink] {
			return fail("出现无厂内净来源的下料口或出口")
		}
		if visitFinalMaterial(actual, sink, scope.item, func(node *placed) bool {
			span := ranges[node]
			return node != sink && active[node] && (span.count > 1 || span.first != order)
		}) {
			return fail("消费支路绕回级联干线或跨接其它消费顺位")
		}
	}
	incoming := map[*placed]int{}
	var pending []*placed
	var stages []*splitterGateAssembly
	for node := range active {
		for _, edge := range back[node] {
			if active[edge.target] {
				incoming[node]++
			} else if !roots[node] && !bufferReturns[edge.target] {
				return fail("级联混入无规范净来源的带路")
			}
		}
		if incoming[node] == 0 {
			pending = append(pending, node)
		}
	}
	for i := 0; i < len(pending); i++ {
		node := pending[i]
		if stops[node] {
			continue
		}
		next := make([]*placed, 0, len(actual[node]))
		for _, edge := range actual[node] {
			if edge.item != 0 && edge.item != scope.item {
				continue
			}
			next = append(next, edge.target)
			incoming[edge.target]--
			if incoming[edge.target] == 0 {
				pending = append(pending, edge.target)
			}
		}
		if len(next) == 0 || ranges[node].count == 0 {
			return fail("级联净供给出现未接到消费或出货的支路")
		}
		if err := b.checkCascadePrioritySplit(scope, node, next, back[node], ranges, alive); err != nil {
			return err
		}
		if module := node.splitterGate; module != nil && module.priorityOutput {
			stages = append(stages, module)
		}
	}
	if len(pending) != len(active) {
		return fail("净供给带图存在绕回级联主带的环路")
	}
	return b.checkCascadeSpineHeight(scope.item, stages, actual, back, stops, heights)
}

// checkCascadeSpineHeight 职责：沿真实溢流检查相邻优先门间的最终带高；使用：槽及顺位已验收后；
// 边界：模型38没有上层约束，最后一级离开主带接边界可以降高。
func (b *builder) checkCascadeSpineHeight(item int, stages []*splitterGateAssembly, actual, back map[*placed][]finalMaterialEdge, stops map[*placed]bool, heights map[*placed]float32) error {
	stageByGate := make(map[*placed]*splitterGateAssembly, len(stages))
	for _, stage := range stages {
		stageByGate[stage.gate] = stage
		stops[stage.gate] = true
	}
	for _, stage := range stages {
		if stage.model == 38 {
			continue
		}
		if err := b.checkGeneration("立体级联门间带高"); err != nil {
			return err
		}
		start := stage.outputs[stage.outputSlots[1]][0]
		reachable := priorityReachWalk(actual, []*placed{start}, item, stops)
		for gate := range reachable {
			next := stageByGate[gate]
			if next == nil {
				continue
			}
			entry := next.input[len(next.input)-1]
			floor := max(heights[start], heights[entry])
			for belt := range priorityReachWalk(back, []*placed{entry}, item, stops) {
				if reachable[belt] && surfaceIsBelt(belt.record.ItemID) && !(heights[belt]+1e-5 >= floor) {
					return cascadePriorityError(item, "立体优先门之间的溢流带低于真实上层槽")
				}
			}
		}
	}
	return nil
}

// checkCascadePrioritySplit 职责：检查真实分叉的优先槽与消费顺次；使用：每个净供给实体；
// 边界：普通分叉仅可并行承载同序列，或分配已越过全部内耗的末级出货。
func (b *builder) checkCascadePrioritySplit(scope *cascadePriorityScope, node *placed, next []*placed, before []finalMaterialEdge, ranks map[*placed]cascadePrioritySpan, alive map[*placed]bool) error {
	fail := func(reason string) error { return cascadePriorityError(scope.item, reason) }
	module := node.splitterGate
	if module != nil && module.priorityOutput {
		if err := b.validateSplitterGateAssembly(module, alive); err != nil {
			return err
		}
		spec, err := cascadeSplitterGateSpec(node.record.ModelIndex)
		if err != nil || len(module.outputSlots) != 2 || module.inputSlot != spec.input ||
			!slices.Equal(module.outputSlots, spec.outputs) || len(next) != 2 || len(before) != 1 ||
			before[0].target != module.input[len(module.input)-1] {
			return fail("优先门没有使用原型的真实输入、下料及溢流槽")
		}
		priority := module.outputs[spec.outputs[0]][0]
		overflow := module.outputs[spec.outputs[1]][0]
		if !slices.Contains(next, priority) || !slices.Contains(next, overflow) {
			return fail("实际接线绕开优先门槽位")
		}
		low, high := ranks[priority], ranks[overflow]
		if low.count != 1 || low.first != ranks[node].first || scope.tiers[low.first] == 3 || high.count == 0 || high.first < low.first {
			return fail("优先下料接到错误消费顺位，或末级出口绕过内部消费")
		}
		return nil
	}
	if len(next) <= 1 {
		return nil
	}
	from := ranks[node]
	for _, out := range next {
		if ranks[out].count == 0 || ranks[out] != from && scope.tiers[from.first] != 3 {
			return fail(fmt.Sprintf("建筑%d的分叉未保持优先顺序（物品带序%d至%d，支路%d至%d）",
				node.record.ItemID, from.first, from.last, ranks[out].first, ranks[out].last))
		}
	}
	if module != nil {
		return b.validateSplitterGateAssembly(module, alive)
	}
	if node.record.ItemID == 2020 {
		return fail("并行分流缺少真实槽位和无过滤接头证明")
	}
	return nil
}
