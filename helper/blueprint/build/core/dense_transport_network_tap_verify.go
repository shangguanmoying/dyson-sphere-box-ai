package build

// 文件职责：逐段核验喷涂兼容共享主干与真实末端过滤支路。
// 使用：最终物流出口；边界：分别检查上游聚合与下游过滤能力，不把串联两组臂的能力相加，不改变原喷涂/供剂角色。

import (
	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/utils/exact"
)

// validateDenseMaterialTapNetwork 职责：核验真实主干、配置毛需求、独立过滤支口及逐份额账；使用：含喷涂的共享原料组；边界：原喷涂机及每个供剂链仍由共同最终逐机检查证明。
func (b *builder) validateDenseMaterialTapNetwork(group *denseMaterialNetwork, alive map[*placed]bool, incoming map[*placed][]*placed, sources map[*transportRoute][]*transportRoute, graph map[*placed][]finalMaterialEdge) (materialRate, error) {
	fail := func(reason string) (materialRate, error) {
		return exact.Zero(), &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "共享原料主干不完整：" + reason}
	}
	plan := b.denseMaterialNetworks
	if len(group.rows) < 2 || len(group.taps) != len(group.rows) || len(group.tracks) != len(group.rows) || len(group.intake) < 4 {
		return fail("缺少真实主干或消费者取料模块")
	}
	main, err := denseMaterialDirectedPath(group.supplyHead, group.intake[len(group.intake)-1], alive)
	if err != nil || !sameDenseMaterialNodes(main, group.intake) {
		return fail("共享主干已断开")
	}
	mainNodes, allowed := map[*placed]bool{}, map[*placed]bool{}
	for _, node := range main {
		mainNodes[node], allowed[node] = true, true
	}
	configured := exact.Zero()
	for i, row := range group.rows {
		if recipeHasMachineRecycle(row.recipe) {
			return fail("不能以普通原料取料模块替代回流")
		}
		full, err := configuredRoleInputRate(row.info, row.recipe, group.item, recipeInputRole)
		if err != nil {
			return exact.Zero(), err
		}
		full = exact.Mul(full, exact.Frac(int64(row.count), int64(row.info.MachineCount)))
		if !exact.IsPositive(full) || !exact.Equal(full, group.configured[i]) {
			return fail("配置毛输入与实际消费者不符")
		}
		configured = exact.Add(configured, full)
		track, err := denseMaterialDirectedPath(group.entries[i], group.exits[i], alive)
		if err != nil || !sameDenseMaterialNodes(track, group.tracks[i]) {
			return fail("原机器输入轨或喷涂前入口已改变")
		}
		tap := group.taps[i]
		if tap == nil || tap.route == nil || len(tap.route.path) == 0 {
			return fail("缺少真实过滤支路")
		}
		path, err := denseMaterialDirectedPath(tap.route.path[0], group.entries[i], alive)
		if err != nil || !sameDenseMaterialNodes(path, tap.route.path) {
			return fail("过滤支路未实际到达原消费者入口")
		}
		armCapacity := exact.Zero()
		seenArms := map[*placed]bool{}
		for _, arm := range tap.filters {
			if !alive[arm] || seenArms[arm] || !mainNodes[arm.input] || arm.output == nil || !surfaceIsBelt(arm.output.record.ItemID) || int(arm.record.ItemID) != 2010+b.setting.InserterLv || int(arm.record.FilterID) != group.item || arm.record.InputFromSlot != -1 || arm.record.OutputToSlot != -1 || !flyBeltReaches(arm.output, tap.route.start) {
				return fail("分流臂的物料、等级、端点或有向支路错误")
			}
			seenArms[arm] = true
			if err := flyInserterSpanMatchesGeometry(arm); err != nil {
				return fail(err.Error())
			}
			capacity, err := flyEntityInserterCapacity(arm)
			if err != nil {
				return exact.Zero(), err
			}
			armCapacity = exact.Add(armCapacity, capacity)
		}
		if exact.Cmp(armCapacity, full) < 0 {
			return exact.Zero(), &blueprint.Error{Code: "GEN_E_INSERTER_CAPACITY", Message: "共享原料取料臂不能覆盖本行配置满负荷毛需求"}
		}
	}
	if exact.Cmp(configured, b.logistics.beltCapacity) > 0 {
		return exact.Zero(), &blueprint.Error{Code: "GEN_E_PORT_CAPACITY", Message: "共享原料主干的整组配置毛需求超过所选单带"}
	}
	for source, members := range sources {
		if source == nil || len(source.path) == 0 {
			return fail("缺少聚合供给的真实来源")
		}
		var producer []*placed
		if source.from == nil {
			prefix, err := b.externalHubTrunkSource(source, alive)
			if err != nil {
				return exact.Zero(), err
			}
			for _, node := range prefix {
				allowed[node] = true
			}
		} else {
			if source.from.line == nil {
				return fail("缺少聚合供给的真实机器来源")
			}
			producer = source.from.line.outputForItem(group.item)
			if len(producer) == 0 || !finalMaterialReaches(graph, producer[0], source.start, group.item) {
				return fail("聚合来源没有接到实际独立机器出货带")
			}
		}
		path, err := denseMaterialDirectedPath(source.path[0], group.supplyHead, alive)
		if err != nil || !sameDenseMaterialNodes(path, source.path) {
			return fail("来源没有通过真实带接入共享主干")
		}
		for _, node := range source.path {
			allowed[node] = true
		}
		total, capacity := exact.Zero(), exact.Zero()
		for _, arm := range source.filters {
			if len(producer) == 0 || !alive[arm] || int(arm.record.ItemID) != 2010+b.setting.InserterLv || int(arm.record.FilterID) != group.item || !flyBeltReaches(producer[0], arm.input) || !flyBeltReaches(arm.output, source.start) {
				return fail("上游独立过滤分支失去真实来源或物料身份")
			}
			if err := flyInserterSpanMatchesGeometry(arm); err != nil {
				return fail(err.Error())
			}
			value, err := flyEntityInserterCapacity(arm)
			if err != nil {
				return exact.Zero(), err
			}
			capacity = exact.Add(capacity, value)
		}
		if len(source.filters) > 0 && exact.Cmp(capacity, source.rate) < 0 {
			return exact.Zero(), &blueprint.Error{Code: "GEN_E_INSERTER_CAPACITY", Message: "上游聚合过滤能力不足，不能与下游取料臂相加"}
		}
		for _, route := range members {
			binding := plan.bindings[route]
			if binding.group != group || binding.target < 0 || binding.target >= len(group.rows) || route.from != source.from || route.to != group.rows[binding.target] || route.edge.ItemID != group.item || route.inputRole != recipeInputRole || !exact.IsPositive(route.rate) {
				return fail("原规范份额的来源、消费者或用途被改写")
			}
			tap := group.taps[binding.target]
			filters := append(append([]*placed{}, source.filters...), tap.filters...)
			if route.start != tap.route.start || route.end != group.entries[binding.target] || !sameDenseMaterialNodes(route.path, tap.route.path) || !sameDenseMaterialNodes(route.filters, filters) || !sameDenseMaterialNodes(route.sharedPath, denseMaterialTapSharedPath(source, group, binding.target)) {
				return fail("规范份额遗漏来源/共享前缀或本行实际消费轨")
			}
			total = exact.Add(total, route.rate)
		}
		if !exact.Equal(total, source.rate) || exact.Cmp(total, b.logistics.beltCapacity) > 0 {
			return fail("聚合物理流与规范份额不守恒或超带宽")
		}
	}
	for node := range mainNodes {
		for _, entity := range incoming[node] {
			if surfaceIsBelt(entity.record.ItemID) && !allowed[entity] {
				return fail("共享主干被未登记的物料带汇入")
			}
		}
	}
	return configured, nil
}
