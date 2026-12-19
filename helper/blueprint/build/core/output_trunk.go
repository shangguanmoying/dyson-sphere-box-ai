package build

import "DysonSphereBox/utils/exact"

// 文件职责：验证普通产线同物料多去向时的主带出口。前置侧取保留独立运力，末路直接由主带送达。

// canContinueOutputTrunk 限定逐一侧取的独立净出货轨。回流优先口、自产供剂和混带各有专用拓扑。
func (b *builder) canContinueOutputTrunk(row *transportRow, item int) bool {
	if row == nil || b.policy == nil || b.policy.separateBelts || b.policy.mode < 1 || b.policy.mode > 4 ||
		recipeHasMachineRecycle(row.recipe) || productionSprayItem(row.info) == item {
		return false
	}
	// 两个消费者竞争单台满载跨界炉时，各自保留独立取料端，使剩余份额可排出。
	supply := currentCoproductSupply(b.generationCtx)
	if row.count == 1 && len(row.outputs) == 2 && len(row.recipe.Results) == 1 && supply != nil && len(supply.terminalConsumers) > 0 && len(supply.cuts[row.owner]) > 0 {
		return false
	}
	if r := row.terminalTrunk; r != nil && r.edge.ItemID == item {
		return true
	}
	if plan := b.denseMaterialNetworks; plan != nil {
		for _, output := range row.outputs {
			if output.edge.ItemID == item && len(plan.members[output]) > 0 {
				return false
			}
		}
	}
	if b.policy.density == densityDense && b.generationCtx != nil {
		// 大型密铺的物料网络还会重分真实出口；优先保留这些工厂已验证的专用拓扑。
		if source, _ := b.generationCtx.Value(transportRowSourceKey{}).(*PreparedInput); source != nil && source.request.search != nil &&
			source.request.Plan.MachineCount >= source.request.search.LargeLayoutThreshold {
			return false
		}
		network, _ := b.generationCtx.Value(denseMaterialNetworksKey{}).(bool)
		splitters, _ := b.generationCtx.Value(denseProducerSplittersKey{}).(bool)
		return !network && !splitters && !b.denseStreetCandidate
	}
	return b.policy.density == densityStandard
}

// validateOutputTrunkContinuation 职责：重建同料主带、前置侧取及其实体运力；使用：已登记末路的物流规则；
// 边界：复用每行实体和规范路线，存活性由公共路线索引核验，额定预算不证明逐帧限流。
func (b *builder) validateOutputTrunkContinuation(route *transportRoute) error {
	fail := func(reason string) error {
		return transportAllocationError(route.edge, route.rate, "产物主带续接无效："+reason)
	}
	row, item := route.from, route.edge.ItemID
	if !route.trunkContinuation || !exact.IsPositive(route.rate) || row == nil || row.line == nil || recipeHasMachineRecycle(row.recipe) || productionSprayItem(row.info) == item {
		return fail("缺少独立净出货源")
	}
	belts := row.line.outputForItem(item)
	if len(belts) == 0 || len(route.path) == 0 || route.path[0] != route.start || len(route.filters) != 0 {
		return fail("缺少独立出货带或实际起点")
	}
	beltID := int16(2000 + b.setting.BeltLv)
	isTrunkBelt := func(node *placed) bool { return node != nil && node.record.ItemID == beltID }
	if !isTrunkBelt(route.start) {
		return fail("出口不是指定等级的传送带")
	}

	// 机器出货轨按摆放次序保存，净产物沿反向链到达第零个节点。
	upstream := make(map[*placed]bool, len(belts))
	for i, belt := range belts {
		if !isTrunkBelt(belt) || upstream[belt] || i > 0 && belt.output != belts[i-1] {
			return fail("机器出货带内部断开、重复或等级不符")
		}
		upstream[belt] = true
	}
	machines := make(map[*placed]bool, len(row.line.machines))
	for _, machine := range row.line.machines {
		machines[machine] = true
	}
	hasFeeder := false
	for _, arm := range row.line.all {
		if arm == nil || arm.record.ItemID < 2011 || arm.record.ItemID > 2014 || !machines[arm.input] || !upstream[arm.output] {
			continue
		}
		if int(arm.record.FilterID) != item && (arm.record.FilterID != 0 || len(row.recipe.Results) > 1) {
			return fail("机器出货臂过滤物品不符")
		}
		hasFeeder = true
	}
	if !hasFeeder {
		return fail("没有接入产物轨的真实机器出货臂")
	}

	source := belts[0]
	if buffer := row.buffers[item]; buffer != nil {
		if buffer.row != row || buffer.item != item || len(buffer.outlet) == 0 || len(buffer.main) == 0 || buffer.feed == nil || len(buffer.feed.path) == 0 {
			return fail("缓存主带缺少真实入口或出口")
		}
		source = buffer.outlet[len(buffer.outlet)-1]
		feed, main := buffer.feed.path, buffer.main
		if buffer.source != belts[0] || feed[0] != belts[0] || feed[len(feed)-1] != main[0] || main[len(main)-1] != source || !isTrunkBelt(source) {
			return fail("缓存主带没有连接机器出货口和真实出口")
		}
		gates := make(map[*placed]bool, len(buffer.gates))
		for _, gate := range buffer.gates {
			gates[gate] = gate != nil && gate.record.ItemID == 2020
		}
		// 固体缓存全程走带，流体缓存只接受已经登记的主路分流门。
		for _, path := range [][]*placed{feed, main} {
			for i, node := range path {
				if !isTrunkBelt(node) && !gates[node] {
					return fail("缓存主带经过非传送带或未登记的分流门")
				}
				if i > 0 {
					previous := path[i-1]
					if previous.output != node && !(gates[previous] && node.input == previous) {
						return fail("缓存主带实体链断开")
					}
				}
				upstream[node] = true
			}
		}
	}

	// 只遍历本物料的主带。路线自己的共享登记允许携带由其它规则处理的后缀。
	trunkLength := 0
	distance := map[*placed]int{}
	for node := source; node != route.start; node = node.output {
		if !isTrunkBelt(node) || distance[node] != 0 || node != source && upstream[node] {
			return fail("源轨到出口的实体链中断或循环")
		}
		trunkLength++
		distance[node] = trunkLength
	}
	if trunkLength == 0 || upstream[route.start] {
		return fail("末路未位于独立主带的侧取之后")
	}
	checkLoad := func(member *transportRoute, through int) error {
		accounted := make(map[*placed]bool, len(member.sharedPath))
		for _, node := range member.sharedPath {
			position := distance[node]
			if !upstream[node] && (position == 0 || position > through) {
				continue
			}
			if accounted[node] {
				return fail("同一路线重复登记主带容量")
			}
			accounted[node] = true
		}
		// source 同时属于 upstream 和 trunk，其它 trunk 节点与 upstream 不相交。
		if len(accounted) != len(upstream)+through-1 {
			return fail("真实源轨或侧取前缀缺少容量登记")
		}
		return nil
	}
	if err := checkLoad(route, trunkLength); err != nil {
		return err
	}

	claimedArms := map[*placed]bool{}
	claimedLegs := map[*placed]bool{}
	found, lastGrab := false, 0
	for _, other := range row.outputs {
		if other == nil {
			return fail("来源行含空路线")
		}
		if other.edge.ItemID != item {
			continue
		}
		if found {
			return fail("只有全部侧取之后的末路可以直接续接")
		}
		if other == route {
			found = true
			continue
		}
		if other.from != row || other.trunkContinuation || !exact.IsPositive(other.rate) || len(other.filters) == 0 {
			return fail("只有全部侧取之后的末路可以直接续接")
		}
		landings := map[*placed]bool{}
		reached := false
		for i, node := range other.path {
			if !isTrunkBelt(node) || node == route.start || upstream[node] || distance[node] != 0 || claimedLegs[node] || i > 0 && other.path[i-1].output != node {
				return fail("侧取支带未独立接到本路出口")
			}
			claimedLegs[node] = true
			if node == other.start {
				reached = true
				break
			}
			landings[node] = true
		}
		if !reached {
			return fail("侧取支带未独立接到本路出口")
		}
		remaining := other.rate
		for _, arm := range other.filters {
			if arm == nil || int(arm.record.FilterID) != item {
				return fail("侧取分拣器未从共同主带独立送出指定物料")
			}
			if claimedArms[arm] {
				return fail("同一侧取分拣器被重复登记")
			}
			position := distance[arm.input]
			if position <= lastGrab || !landings[arm.output] {
				return fail("侧取分拣器未从共同主带独立送出指定物料到本路支带")
			}
			if err := flyInserterSpanMatchesGeometry(arm); err != nil {
				return fail("侧取分拣器实际跨度无效：" + err.Error())
			}
			capacity, err := flyEntityInserterCapacity(arm)
			if err != nil || !exact.IsPositive(capacity) {
				return fail("侧取分拣器实际运力无效")
			}
			// 按独立抓取点的实体额定能力分摊；主带仍按本路全额保守登记至最后一臂。
			remaining = exact.Sub(remaining, exact.Min(remaining, capacity))
			claimedArms[arm] = true
			lastGrab = position
			delete(landings, arm.output)
		}
		if exact.IsPositive(remaining) {
			return fail("侧取分拣器实际运力不足")
		}
		if err := checkLoad(other, lastGrab); err != nil {
			return err
		}
	}
	if !found || lastGrab == 0 {
		return fail("没有对应的侧取及末路份额")
	}
	return nil
}
