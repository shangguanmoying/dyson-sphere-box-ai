package build

// 文件职责：把同物料消费者组织为真实共享供给，分别登记规范净流与物理供给。
// 使用：密铺外供容量切片及独立内部串供候选；边界：外供按每个入口毛负载切片、串供按整组毛负载核验，保留原喷涂及回流，禁止普通带T分支。

import (
	"context"
	"fmt"
	"slices"
	"sort"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/utils/exact"
)

// denseMaterialNetworksKey 职责：显式启用独立共享消费轨候选；使用：候选context；边界：不修改普通模式或未启用的密铺拓扑。
type denseMaterialNetworksKey struct{}

// denseMaterialNetworkPlan 职责：保留规范份额、聚合后的真实供给及分流/串供连接；使用：装配和终检交接；边界：规范边可以拆份但总额和消费者不变，物理聚合路线不得代替最终规范边账。
type denseMaterialNetworkPlan struct {
	canonical, physical []*transportRoute
	groups              []*denseMaterialNetwork
	bindings            map[*transportRoute]denseMaterialNetworkBinding
	members             map[*transportRoute][]*transportRoute
	originalOutputs     map[*transportRow][]*transportRoute
	physicalOutputs     map[*transportRow][]*transportRoute
	joins               []*transportRoute
	committed           bool
}

// denseMaterialNetwork 职责：表示同物料的一组真实共享供给；使用：输入轨串接、外供四向分流和保守毛流上界；边界：每台机器仍属于原产线，消费者只在本行轨上取料。
type denseMaterialNetwork struct {
	sharedCoater                 *placed
	id, item                     int
	rows                         []*transportRow
	planned, configured          []materialRate
	entries, exits, predecessors []*placed
	tracks                       [][]*placed
	joins                        []*transportRoute
	// intake 职责：把多来源汇流留在无机器臂的上游段；使用：保护cargo曲线邻域；边界：节点及接线均进入实际占位、负载和路径核验。
	intake      []*placed
	intakeRoute *transportRoute
	supplyHead  *placed
	// tapped 职责：为需要保留各行喷涂的消费者使用共享原料主干及真实末端过滤；使用：不改供剂角色的共享候选；边界：不会把更多物料直接穿过首个消费者的喷涂机。
	tapped bool
	// coatedSerial 保留每行喷涂，整组借用同一物理供剂轨。
	coatedSerial bool
	taps         []*denseMaterialTap
	// splitInput 职责：保留外供共入口的真实四向分流树；使用：超密度直连带原料；边界：不串过消费者，不替代所选带宽核验。
	splitInput *denseInputSplitNetwork
}

// denseMaterialTap 职责：保留原料主干到一个消费者的真实过滤组；使用：喷涂兼容共享；边界：所有并联臂均使用所选等级，并按消费者配置满负荷需求规划。
type denseMaterialTap struct {
	route      *transportRoute
	filters    []*placed
	mainPrefix []*placed
}

// denseMaterialNetworkBinding 职责：将一个规范份额对应到实际聚合供给及消费者位置；使用：真实接线后的路径展开；边界：不改变原edge、rate或to归属。
type denseMaterialNetworkBinding struct {
	group  *denseMaterialNetwork
	source *transportRoute
	target int
	// splitBranch 职责：定位容量切片中的真实供给支路；使用：同一消费者跨多个入口时；边界：只在splitInput网络中解释。
	splitBranch int
}

// denseMaterialInputKey 职责：唯一标识一个消费者原料轨；使用：按物品收集全部真实供给；边界：供剂用途不能混入配方原料。
type denseMaterialInputKey struct {
	row  *transportRow
	item int
}

// planDenseMaterialNetworks 职责：按真实配置毛需求组合有限共享组，并合并同来源同组的物理出货；使用：机器行几何创建之前；边界：直连原料通过真实四向分流共享入口并保留规范份额，机器回流保持原拓扑，喷涂组仅共享喷涂前的原料供给。
func (b *builder) planDenseMaterialNetworks(ctx context.Context, rows []*transportRow) error {
	if b.setting.EnableIntermediateBuffer {
		return nil
	}
	enabled, _ := ctx.Value(denseMaterialNetworksKey{}).(bool)
	serialSupply := b.policy.usesGroundRows() && b.policy.sharedSupply
	priorityItems := map[int]bool{}
	for _, g := range byproductPriorityGroups(b.transportRoutes) {
		if !serialSupply {
			return nil
		}
		// 联产与外供竞争的原料继续使用真实优先门；不同物料仍可独立串供。
		priorityItems[g.item] = true
	}
	enabled = enabled || serialSupply
	if !b.denseSpatial || b.policy == nil || b.policy.mode < 1 || b.policy.mode > 4 || !enabled && b.policy.mode != 1 {
		return nil
	}
	if err := b.markTerminalShares(ctx, rows); err != nil {
		return err
	}
	wide, wideband := ctx.Value(widebandRailsKey{}).(widebandRailsPlan)
	rowRegion := map[*transportRow]int{}
	if wideband {
		regions, ok := refineryCellRowIndex(rows, wide.regions)
		if !ok {
			return refineryPairError("无法核验连续轨的分区归属")
		}
		for i, row := range rows {
			rowRegion[row] = regions[i]
		}
	}
	if casimir, ok := ctx.Value(casimirTracksKey{}).(casimirTracksPlan); ok {
		var valid bool
		rowRegion, valid = casimirSupplyRegions(rows, casimir.regions)
		if !valid {
			return refineryPairError("共轨不能跨没有核销的整数区域")
		}
	}
	layout, _ := ctx.Value(casimirLayoutKey{}).(casimirLayout)
	soleProducer := map[denseMaterialInputKey]*transportRow{}
	sharedStationInputs := b.sharesDenseStationInputs(ctx)
	type demand struct {
		row              *transportRow
		planned, maximum materialRate
		order            int
		external         bool
		street           bool
	}
	// 保留可能逐机直递的独占输入，其余配方轨仍参加真实共轨分组。
	directRoutes, _ := b.branchDirectCandidates()
	directRoutes = append(directRoutes, b.terminalSeamRoutes(ctx)...)
	var reserved map[*transportRoute]bool
	if len(directRoutes) > 0 {
		reserved = make(map[*transportRoute]bool, len(directRoutes))
		for _, route := range directRoutes {
			reserved[route] = true
		}
	}
	incoming := map[denseMaterialInputKey][]*transportRoute{}
	for _, route := range b.transportRoutes {
		if route.from != nil && (route.from.terminalShare != nil || route.from.terminalTrunk != nil) {
			continue
		}
		if !reserved[route] && route.to != nil && (route.from == nil || !route.from.nativeRatio) && route.inputRole == recipeInputRole {
			key := denseMaterialInputKey{route.to, route.edge.ItemID}
			incoming[key] = append(incoming[key], route)
		}
	}
	street, _ := ctx.Value(hubStreetKey{}).(*hubStreetPlan)
	byItem := map[int][]demand{}
	capacity := b.logistics.beltCapacity
	for order, row := range rows {
		recycles := recipeHasMachineRecycle(row.recipe)
		if !wideband && recycles {
			continue
		}
		for _, item := range row.recipe.Items {
			if priorityItems[item] || wideband && slices.Contains(row.recipe.Results, item) {
				continue
			}
			flows := incoming[denseMaterialInputKey{row, item}]
			valid, planned := len(flows) > 0, exact.Zero()
			external := len(flows) > 0 && flows[0].from == nil
			if wideband && recycles && !external {
				continue
			}
			if external && b.policy.mode == 1 && (!serialSupply || productionSprayItem(row.info) != 0) {
				continue
			}
			if !enabled && !external {
				continue
			}
			for _, route := range flows {
				if external {
					if b.policy.mode != 1 && !sharedStationInputs || route.from != nil || route.edge.FlowKind != "external-input" || b.policy.mode != 1 && productionSprayItem(row.info) != 0 && !stationHubCoated(ctx) {
						valid = false
						break
					}
				} else if route.from == nil || route.edge.FlowKind != "internal" || recipeHasMachineRecycle(route.from.recipe) || productionSprayItem(route.from.info) == item {
					valid = false
					break
				}
				planned = exact.Add(planned, route.rate)
			}
			if !valid {
				continue
			}
			full, err := configuredRoleInputRate(row.info, row.recipe, item, recipeInputRole)
			if err != nil {
				return err
			}
			maximum := exact.MustQuo(exact.Mul(full, exact.Int(int64(row.count))), exact.Int(int64(row.info.MachineCount)))
			if !exact.IsPositive(maximum) || exact.Cmp(maximum, planned) < 0 || exact.Cmp(maximum, capacity) > 0 {
				continue
			}
			local := street != nil
			if local {
				for _, r := range flows {
					local = local && street.singleEdge(r)
				}
			}
			if layout.kind == casimirDirect && item == layout.item && row.owner == layout.consumer {
				if len(flows) != 1 || flows[0].from == nil || flows[0].from.owner != layout.producer || !exact.Equal(planned, maximum) {
					return refineryPairError("真实直供子行缺少唯一配置满载的生产份额")
				}
				soleProducer[denseMaterialInputKey{row, item}] = flows[0].from
			}
			byItem[item] = append(byItem[item], demand{row, planned, maximum, order, external, local})
		}
	}
	plan := &denseMaterialNetworkPlan{canonical: append([]*transportRoute{}, b.transportRoutes...), bindings: map[*transportRoute]denseMaterialNetworkBinding{}, members: map[*transportRoute][]*transportRoute{}, originalOutputs: map[*transportRow][]*transportRoute{}, physicalOutputs: map[*transportRow][]*transportRoute{}}
	if b.policy.mode == 1 && !serialSupply {
		if err := b.planDenseInputSlices(plan, rows, incoming); err != nil {
			return err
		}
	}
	items := make([]int, 0, len(byItem))
	for item := range byItem {
		items = append(items, item)
	}
	sort.Ints(items)
	coating, _ := ctx.Value(stationSharedCoatersKey{}).(stationSharedCoaterOptions)
	coproducts := currentCoproductSupply(ctx)
	targets := map[denseMaterialInputKey]denseMaterialNetworkBinding{}
	for _, item := range items {
		pending := byItem[item]
		sort.SliceStable(pending, func(i, j int) bool {
			if !exact.Equal(pending[i].maximum, pending[j].maximum) {
				return exact.Cmp(pending[i].maximum, pending[j].maximum) > 0
			}
			return pending[i].order < pending[j].order
		})
		for len(pending) > 0 {
			chosen := []demand{pending[0]}
			pending = pending[1:]
			load := chosen[0].maximum
			maximumGroup := 4
			if _, casimir := ctx.Value(casimirTracksKey{}).(casimirTracksPlan); casimir {
				maximumGroup = 8
			}
			if chosen[0].external {
				maximumGroup = 32
			}
			fillSpan, _ := ctx.Value(denseSpatialHolesKey{}).(float64)
			shortConsumer := fillSpan > 0 && !chosen[0].external && !referenceLowRecipe(chosen[0].row.info, chosen[0].row.recipe)
			if shortConsumer {
				// 同一生产者拆短后仍在原单带毛容量内串供；四行只是搜索分组上限，不能把细分行数变成额外上游出货口。
				maximumGroup = 12
			}
			for len(chosen) < maximumGroup {
				best := -1
				for i, candidate := range pending {
					if candidate.row.processCell != chosen[0].row.processCell {
						continue
					}
					if layout.kind == casimirDirect && item == layout.item &&
						soleProducer[denseMaterialInputKey{candidate.row, item}] != soleProducer[denseMaterialInputKey{chosen[0].row, item}] {
						continue
					}
					if coproducts != nil && coproducts.separate[item] && !candidate.external && candidate.row.owner != chosen[0].row.owner {
						continue
					}
					first, next := chosen[0].row.partitionForItem(item), candidate.row.partitionForItem(item)
					if first != next {
						continue
					}
					if shortConsumer && candidate.row.owner != chosen[0].row.owner {
						continue
					}
					if coating.matchProfiles && sharedStationCoatProfile(candidate.row) != sharedStationCoatProfile(chosen[0].row) {
						continue
					}
					if candidate.external != chosen[0].external || candidate.street != chosen[0].street || len(rowRegion) != 0 && rowRegion[candidate.row] != rowRegion[chosen[0].row] || exact.Cmp(exact.Add(load, candidate.maximum), capacity) > 0 {
						continue
					}
					if best < 0 || pending[best].row.recipe.ID == chosen[0].row.recipe.ID && candidate.row.recipe.ID != chosen[0].row.recipe.ID {
						best = i
					}
				}
				if best < 0 {
					break
				}
				chosen = append(chosen, pending[best])
				load = exact.Add(load, pending[best].maximum)
				pending = append(pending[:best], pending[best+1:]...)
			}
			if len(chosen) < 2 {
				continue
			}
			group := &denseMaterialNetwork{id: len(plan.groups), item: item}
			for _, consumer := range chosen {
				group.tapped = group.tapped || productionSprayItem(consumer.row.info) != 0
				targets[denseMaterialInputKey{consumer.row, item}] = denseMaterialNetworkBinding{group: group, target: len(group.rows)}
				group.rows = append(group.rows, consumer.row)
				group.planned = append(group.planned, consumer.planned)
				group.configured = append(group.configured, consumer.maximum)
			}
			if _, casimir := ctx.Value(casimirTracksKey{}).(casimirTracksPlan); casimir && group.tapped {
				sameOwner := true
				for _, row := range group.rows[1:] {
					sameOwner = sameOwner && row.owner == group.rows[0].owner
				}
				if sameOwner {
					group.tapped, group.coatedSerial = false, true
				}
			}
			plan.groups = append(plan.groups, group)
		}
	}
	if len(plan.groups) == 0 && !slices.ContainsFunc(rows, func(r *transportRow) bool { return r.terminalShare != nil }) {
		return nil
	}
	type supplyKey struct {
		row   *transportRow
		group *denseMaterialNetwork
	}
	aggregates := map[supplyKey]*transportRoute{}
	for _, route := range plan.canonical {
		if _, sliced := plan.bindings[route]; sliced {
			continue
		}
		binding, grouped := targets[denseMaterialInputKey{route.to, route.edge.ItemID}]
		if !grouped || route.inputRole != recipeInputRole || route.from != nil && route.from.nativeRatio {
			plan.physical = append(plan.physical, route)
			continue
		}
		key := supplyKey{route.from, binding.group}
		source := aggregates[key]
		if source == nil {
			copy := *route
			copy.edge.ID = fmt.Sprintf("material-network:%d:%d", binding.group.id, len(plan.physical))
			copy.edge.TargetNodeID = fmt.Sprintf("material-network:%d", binding.group.id)
			copy.rate, copy.to = exact.Zero(), binding.group.rows[0]
			source = &copy
			aggregates[key] = source
			plan.physical = append(plan.physical, source)
		}
		source.rate = exact.Add(source.rate, route.rate)
		binding.source = source
		plan.bindings[route] = binding
		plan.members[source] = append(plan.members[source], route)
	}
	for _, row := range rows {
		plan.originalOutputs[row] = append([]*transportRoute{}, row.outputs...)
		row.outputs = nil
	}
	for _, route := range plan.physical {
		if exact.Cmp(route.rate, capacity) > 0 {
			return &blueprint.Error{Code: "GEN_E_PORT_CAPACITY", Message: "共享消费轨聚合供给超过所选带宽"}
		}
		if route.from != nil {
			route.from.outputs = append(route.from.outputs, route)
		}
	}
	for _, row := range rows {
		plan.physicalOutputs[row] = append([]*transportRoute{}, row.outputs...)
	}
	b.denseMaterialNetworks, b.transportRoutes = plan, plan.physical
	return nil
}

// denseMaterialNetworkRoutes 职责：返回未写入规范净流账的真实串供连接；使用：占位距离、路由和裁尾保留；边界：普通候选返回空。
func (b *builder) denseMaterialNetworkRoutes() []*transportRoute {
	if b.denseMaterialNetworks == nil {
		return nil
	}
	return b.denseMaterialNetworks.joins
}
