package build

// 文件职责：把守恒边分配到具体机器行、物料端口与可实现的单带分组。
// 使用：mode 1 几何装配前执行；边界：不改量化机器数、配方或流量，无法表示的端口明确失败。

import (
	"context"
	"fmt"
	"math"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

// transportRow 职责：保存一组机器与其明确物料端口；使用：流量分配和装配；边界：同一量化产线可以拆行但不复制机器。
type transportRow struct {
	terminalShare *terminalShareFactory
	terminalTrunk *transportRoute
	nativeRatio   bool
	// processCell 为整机分配后的工序单元编号，零表示不指定本地物流分配。
	processCell     int
	supplyPartition exactSupplyPartition
	ribbonPartition exactSupplyPartition
	// priorityPartitionItem 冻结明确整机分段候选的物料声明；零保留每行实际来源校验。
	priorityPartitionItem int
	// quarterTurns 职责：记录局部端口随全场排布的四分之一转；使用：路由入口方向；边界：普通布局为零。
	quarterTurns int
	owner, count int
	info         productionLine
	recipe       quant.Recipe
	line         *line
	inputs       map[int]*placed
	outputs      []*transportRoute
	// inputStubs 职责：保留原料入口至机器带的真实链；使用：回流接入时保留上游预充口；边界：不能用零净流催化剂伪造外供边。
	inputStubs map[int][]*placed
	// sprayInput/sprayStub 职责：保留供剂用途的独立真实入口；使用：同item同时为配方原料和喷涂剂；边界：不能覆盖inputs中的机器原料头。
	sprayInput *placed
	// sharedDoseInput 指向其它单元保留的真实剂口，未参与本行轮廓。
	sharedDoseInput *placed
	sprayStub       []*placed
	// recycles 职责：登记本行独立物品的优先回流结构；使用：毛流容量、路由与机器出口追踪；边界：不属于规范净流边。
	recycles []*machineRecycle
	// buffers 职责：登记逐净产物的实际中转设施；使用：输出源及全链核验；边界：回流先于缓存，不缓存机器催化剂毛流。
	buffers map[int]*productionBuffer
	// selfSpray 职责：保存同一机器行的自产喷涂剂回流；使用：直连模式最终追踪和毛流核算；边界：不作为规范净流边或外供入口。
	selfSpray *connectedSelfSpray
}

// transportRoute 职责：在重排期间保留规范 lane 与真实指针；使用：装配、路由和最终编号；边界：不以建筑位置反推物品。
type transportRoute struct {
	// cascade 保存规范份额跨越真实门的上游分段，末段仍由模式边界适配器拥有。
	cascade *cascadeTransportBinding
	// mallPortBand 和 mallGrossRate 来自局部逐机端口规划。最终载荷由真实路线和可信配方独立重算。
	mallPortBand  [2]uint8
	mallGrossRate [2]materialRate
	// residualFeedCapacity 保存多条直递链共用的补量炉原料臂单机毛流。规范边只登记实际计划份额。
	residualFeedCapacity materialRate
	// stationStackInput 在专用塔口与实际取料端接通时登记，件数和货包数由最终实体复算。
	stationStackInput bool
	// localCofeed 的生产和消费机器直接接到同一条同料轨，负载按沿带真实投取顺序计算。
	localCofeed bool
	// placedJoin 表示共享消费轨已在同一刚体内直接接好，仍参与真实链、货物流量与编码校验。
	placedJoin bool
	// directArms 仅登记内部机对机边，顺序对应生产行中逐列的一对实体。
	directArms []*placed
	// terminalSeam 保存需独立比较源宿额定能力的单机直递声明。
	terminalSeam bool
	// machineEnds 引用本路线两侧真实机器臂；机对机用同一实体，外部边在相应侧为空。
	machineEnds [2]*placed
	// placementWeight 职责：设置位置搜索的软关联权重；使用：缓存优先靠近原生产端；边界：零表示一，不改变物料流量或实际线路代价。
	placementWeight float64
	// entryDirection 职责：记录外供入口朝向工厂的第一步；使用：密铺四侧边界；边界：零值兼容原西侧入口。
	entryDirection vector
	// inputRole 职责：标识消费者实际用途；使用：同物品两路净流分配与最终连通证明；边界：不改变规范edge ID或总额。
	inputRole productionInputRole
	// trunkContinuation 使用逐侧取之后的主带余流，终检须重建源轨、所有侧取及末路的真实连接。
	trunkContinuation bool
	// foundryOverflow 从主生产排全部取料点之后的真实带尾开始接余量。
	foundryOverflow bool
	// foundryTap 保存共料轨和消费后余量的规范成对归属。
	foundryTap bool
	edge       quant.FlowEdge
	rate       materialRate
	paired     bool
	from, to   *transportRow
	filters    []*placed
	path       []*placed
	// sharedPath 职责：记录同一产物各份额在分支前共用的干线；使用：聚合共享带容量；边界：不同产物不共用机器输出带，也不作为单条lane的端到端路径。
	sharedPath []*placed
	start, end *placed
	// routingEntry 职责：在边界固定前缀末端开始全局搜索；使用：原料直入短带；边界：start 和 boundary 仍保留唯一真实外供头，不改规范容量身份。
	routingEntry *placed
	// priorityInput 职责：指定联产优先门的实际入口；使用：与外部补料分开接线；边界：不改变原消费者或规范份额。
	priorityInput *placed
	boundary      *placed
}

// transportSource 职责：取得真实全局接线起点；使用：几何寻路及提交；边界：没有固定前缀时保持原来的 start，容量和外部接口仍读取 start/boundary。
func (route *transportRoute) transportSource() *placed {
	if route.routingEntry != nil {
		return route.routingEntry
	}
	return route.start
}

// newLogisticsSummary 职责：创建所有模式共用的诊断口径；使用：规范流图建立后；边界：带等级来自归一化设置而非旧 BeltSpeed。
func newLogisticsSummary(graph quant.FlowGraph, setting Setting) *LogisticsSummary {
	capacity, _ := transport.BeltCapacityRat(setting.BeltLv)
	return &LogisticsSummary{FlowGraphDigest: graph.Digest, BeltLevel: setting.BeltLv, beltCapacity: capacity, Lanes: []TransportLane{}, ExternalPorts: []BoundaryPort{}, Checks: []LogisticsCheck{{RuleID: "flow-conservation", Status: "passed", Message: "按可信量化字段重建期望净供需边，逐物品守恒已通过"}, {RuleID: "machine-rounding", Status: "passed", Message: "保留全部整数机器；规范流边表示期望净流量，设备满负荷能力另列，不把取整余量重复加入守恒边，也未对设备写入降速"}, {RuleID: "game-runtime", Status: "unverified", Message: "离线数值与协议检查不等价于 Unity Physics、地形或游戏内连续运行验收"}}}
}

// planTransportRows 职责：按统一容量拆机器行并把每条供需边分配给实际行；使用：mode 1；边界：保留所有边、循环和副产物，不静默补供或减量。
func (b *builder) planTransportRows(ctx context.Context, req Request, dataset *quant.Dataset) ([]*transportRow, error) {
	rows := []*transportRow{}
	wide, wideband := ctx.Value(widebandRailsKey{}).(widebandRailsPlan)
	if plan, ok := ctx.Value(casimirTracksKey{}).(casimirTracksPlan); ok {
		wide, wideband = widebandRailsPlan{regions: plan.regions, rowLimit: b.setting.MaxMachineInALine}, true
	}
	verified := b.verifiedRowSource(ctx, req, dataset)
	for _, owner := range b.flowGraph.ProductionOrder {
		if ctx.Err() != nil {
			return nil, &blueprint.Error{Code: "GEN_E_TIMEOUT", Message: "物料端口规划已取消或超时"}
		}
		p := req.productions[owner]
		if verified == nil {
			if err := validateProductionCapacity(p, dataset); err != nil {
				return nil, err
			}
		}
		ri, exists := dataset.RecipeByID[p.RecipeID]
		if !exists || p.MachineCount <= 0 || p.MachineCount > 10000 || p.IncreaseLv < 0 || p.IncreaseLv > 3 {
			return nil, &blueprint.Error{Code: "GEN_E_PLAN_STALE", Message: fmt.Sprintf("产线 %d 的配方、机器数或喷涂等级无效", owner)}
		}
		r := dataset.Recipes[ri]
		effective, recipeErr := effectiveProductionRecipe(p, r)
		if recipeErr != nil {
			return nil, recipeErr
		}
		r = effective
		validFactory := false
		for _, id := range r.Factories {
			validFactory = validFactory || id == p.MachineID
		}
		if !validFactory {
			return nil, &blueprint.Error{Code: "GEN_E_PLAN_STALE", Message: fmt.Sprintf("产线 %d 设施与配方不匹配", owner)}
		}
		// 取整机器只能提供不低于精确需求的能力；若旧量化快照出现下取整或不一致，生成必须关闭而不能擅改产量。
		if exact.Cmp(p.facts.ExactMachineCount, exact.Int(int64(p.MachineCount))) > 0 {
			return nil, &blueprint.Error{Code: "GEN_E_PLAN_ROUNDING", Message: fmt.Sprintf("产线 %d 的取整机器数 %d 小于精确需求 %.6f，拒绝生成以避免隐形欠产", owner, p.MachineCount, exact.Float64(p.facts.ExactMachineCount))}
		}
		if b.setting.UseMixed || len(r.Items)+len(r.Results) > 6 && !labSevenPorts(p, r) || len(r.Results) == 0 {
			return nil, &blueprint.Error{Code: "GEN_E_PORT_UNVERIFIED", Message: fmt.Sprintf("配方 %d 需要独立物料带且原料与产物合计至多六种；循环混带端口尚无已验证逐物品过滤拓扑，请取消混带输入或更换模式", r.ID)}
		}
		if _, err := productionMaterialFlows(p, r); err != nil {
			return nil, err
		}
		capacityFill := b.denseCapacityFill && b.denseSpatial && req.Mode == 1 && req.Density == densityDense && b.policy != nil && b.policy.mode == 1
		rowDensity := req.Density
		if b.policy != nil && b.policy.groundRowGeometry {
			rowDensity = densityStandard
		}
		if plan, _ := ctx.Value(quadrantPlanKey{}).(*quadrantPlan); plan != nil {
			for _, count := range plan.flatCounts(owner) {
				rows = append(rows, &transportRow{owner: owner, count: count, info: p, recipe: r, inputs: map[int]*placed{}, inputStubs: map[int][]*placed{}})
			}
			continue
		}
		counts, err := b.connectedCapacityGroups(p, r, rowDensity, capacityFill)
		if err != nil {
			return nil, err
		}
		if wideband {
			counts, err = b.widebandRowCounts(p, r, wide)
			if err != nil {
				return nil, err
			}
		} else if b.denseSpatial && b.denseMaxSpan > 0 {
			counts, err = b.layoutSpatialRows(p, r, counts, b.denseMaxSpan)
			if err != nil {
				return nil, err
			}
		}
		if capacityFill {
			b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "dense-capacity-fill-grouping", Status: "passed", Message: fmt.Sprintf("配方%d保留%d台机器及原带/臂/层数设置，按真实单带毛能力优先填满并接受本候选跨度约束，实际分组%v；仍须完整路线、货物采样和最终规则核验", p.RecipeID, p.MachineCount, counts)})
		}
		// 分拣器在机器行内按真实空槽并联和堆叠高度规划，不能在实体方案形成前按旧单臂布局拒绝。
		for _, count := range counts {
			row := &transportRow{owner: owner, count: count, info: p, recipe: r, inputs: map[int]*placed{}, inputStubs: map[int][]*placed{}}
			rows = append(rows, row)
		}
	}
	if layout, ok := ctx.Value(casimirLayoutKey{}).(casimirLayout); ok && layout.kind == casimirDirect {
		count, _ := ctx.Value(refineryCellsKey{}).(int)
		var err error
		rows, err = b.casimirDirectRows(rows, layout, count)
		if err != nil {
			return nil, err
		}
	}
	if cellCount, _ := ctx.Value(refineryCellsKey{}).(int); cellCount > 1 {
		rows = refineryCellRows(rows, cellCount)
	}
	if tight, _ := ctx.Value(refineryCellsTightKey{}).(bool); tight && !wideband {
		count, _ := ctx.Value(refineryCellsKey{}).(int)
		rows = b.balancedRefineryCellPairRows(rows, count)
	}
	rows = b.alignRefineryPairRows(rows)
	if tracks, ok := ctx.Value(casimirTracksKey{}).(casimirTracksPlan); ok && tracks.regions > 1 {
		regions := tracks.regions
		ribbon, active := ribbonPlan(ctx)
		active = active && b.denseSpatial
		if active {
			var err error
			rows, err = b.ribbonMiddleRows(rows, ribbon, regions)
			if err != nil {
				return nil, err
			}
		}
		var partitioned bool
		rows, partitioned = b.partitionExactSupply(rows, regions)
		if active {
			if !partitioned {
				return nil, refineryPairError("连续工序轨未形成公共整数供料分区")
			}
			var err error
			rows, err = b.ribbonTerminalRows(rows, ribbon)
			if err != nil {
				return nil, err
			}
			b.recordRibbonStockFloor(b.flowGraph, rows)
		}
		if layout, ok := ctx.Value(casimirLayoutKey{}).(casimirLayout); partitioned && ok && layout.kind == casimirDirect {
			var err error
			rows, err = b.casimirDirectRows(rows, layout, regions)
			if err != nil {
				return nil, err
			}
		}
	}
	supply := currentCoproductSupply(ctx)
	rows = supply.splitRows(rows)
	priority, _ := ctx.Value(priorityFactoryKey{}).([]priorityAllocation)
	rows = splitPriorityFactoryRows(rows, priority)
	if usesStationProcessCells(ctx) {
		cellRows, err := b.planStationProcessRows(rows)
		if err != nil {
			return nil, err
		}
		rows = cellRows
	}
	allocations, err := b.allocateTransportRows(ctx, req, dataset, rows)
	if err != nil {
		return nil, err
	}
	if usesStationProcessCells(ctx) {
		b.recordStationProcessAllocation(rows, allocations)
	}
	if req.Mode >= 3 && !usesStationProcessCells(ctx) && !wideband && len(priority) == 0 && ctx.Value(quadrantPlanKey{}) == nil {
		if aligned := splitSharedOutputRows(rows, allocations, req, b.flowGraph); aligned != nil {
			rows = aligned
			allocations, err = b.allocateTransportRows(ctx, req, dataset, rows)
			if err != nil {
				return nil, err
			}
		}
	}
	allocations = supply.prioritizeIntakes(rows, allocations, b.flowGraph)
	if err := verifyPriorityFactoryAllocation(b.flowGraph, rows, allocations, priority); err != nil {
		return nil, err
	}
	for _, plan := range priority {
		for _, row := range rows {
			if row.owner == plan.owner {
				row.priorityPartitionItem = plan.item
			}
		}
	}
	for _, part := range allocations {
		route := &transportRoute{edge: b.flowGraph.Edges[part.edge], rate: part.rate, inputRole: part.role}
		if part.from >= 0 {
			route.from = rows[part.from]
			route.from.outputs = append(route.from.outputs, route)
		}
		if part.to >= 0 {
			route.to = rows[part.to]
		}
		b.transportRoutes = append(b.transportRoutes, route)
	}
	if hasCascadeOutputs(b.flowGraph) {
		return rows, b.planCascadeTransport(ctx, rows)
	}
	if ratio, _ := ctx.Value(nativeOutputRatioKey{}).(bool); ratio {
		if err := b.planNativeRatioRoutes(rows); err != nil {
			return nil, err
		}
	}
	canonical := b.transportRoutes
	if err := b.planDenseMaterialNetworks(ctx, rows); err != nil {
		return nil, err
	}
	if err := verifyExactSupplyPartitions(b.denseMaterialNetworks, canonical); err != nil {
		return nil, err
	}
	return rows, nil
}

// validateProductionCapacity 职责：拒绝量化取整后机器总能力不足的陈旧方案；使用：mode1 端口规划前；边界：不修改量化机器数，精确快照逐分数复核。
func validateProductionCapacity(p productionLine, dataset *quant.Dataset) error {
	if err := quant.VerifyProductionCapacity(dataset, p.Production); err != nil {
		return &blueprint.Error{Code: "GEN_E_PLAN_STALE", Message: err.Error()}
	}
	_, err := validateProductionPorts(p, dataset)
	return err
}

// validateProductionPorts 职责：核对整数台数和有效物料端点；使用：能力重算通过后的同版本生产事实；边界：直接调用者须先独立核对原型配置。
func validateProductionPorts(p productionLine, dataset *quant.Dataset) (quant.Recipe, error) {
	if _, ok := dataset.RecipeByID[p.RecipeID]; !ok || p.MachineCount <= 0 {
		return quant.Recipe{}, &blueprint.Error{Code: "GEN_E_PLAN_STALE", Message: fmt.Sprintf("产线配方 %d 或机器数量无效", p.RecipeID)}
	}
	if exact.Cmp(exact.Int(int64(p.MachineCount)), p.facts.ExactMachineCount) < 0 {
		return quant.Recipe{}, &blueprint.Error{Code: "GEN_E_MACHINE_CAPACITY", Message: fmt.Sprintf("配方 %d 取整机器 %d 少于精确需求 %.6f，拒绝欠能力蓝图", p.RecipeID, p.MachineCount, exact.Float64(p.facts.ExactMachineCount))}
	}
	r, err := datasetRecipeForProduction(dataset, p)
	if err != nil {
		return quant.Recipe{}, err
	}
	inputIDs, outputIDs := map[int]bool{}, map[int]bool{}
	for _, id := range r.Items {
		inputIDs[id] = true
	}
	if spray := productionSprayItem(p); spray > 0 {
		// 量化净输入包含喷涂剂，实体由喷涂机附加供剂带接收，不占机器配方槽。
		inputIDs[spray] = true
	}
	for _, id := range r.Results {
		outputIDs[id] = true
	}
	for _, flow := range p.Inputs {
		if !inputIDs[flow.ItemID] || !exact.IsPositive(itemAmount(flow)) {
			return quant.Recipe{}, &blueprint.Error{Code: "GEN_E_PLAN_STALE", Message: fmt.Sprintf("配方 %d 的原料流 %d 不在配方或速率无效", p.RecipeID, flow.ItemID)}
		}
	}
	for _, flow := range p.Outputs {
		if !outputIDs[flow.ItemID] || !exact.IsPositive(itemAmount(flow)) {
			return quant.Recipe{}, &blueprint.Error{Code: "GEN_E_PLAN_STALE", Message: fmt.Sprintf("配方 %d 的产物流 %d 不在配方或速率无效", p.RecipeID, flow.ItemID)}
		}
	}
	return r, nil
}

// finitePositive 职责：检查量化流量为有限正数；使用：生成前快照校验；边界：不改变量化值或补造流量。
func finitePositive(v float64) bool { return v > 0 && !math.IsNaN(v) && !math.IsInf(v, 0) }

// transportAllocationError 职责：为端口分配失败补充物料和边信息；使用：流量规划失败；边界：不得返回已装配的局部结果。
func transportAllocationError(edge quant.FlowEdge, rate materialRate, reason string) error {
	return &blueprint.Error{Code: "GEN_E_PORT_CAPACITY", Message: fmt.Sprintf("物品 %d、边 %s、%s/min：%s", edge.ItemID, edge.ID, exact.CanonicalKey(rate), reason)}
}

// inserterCapacityPerMinute 职责：提供已核对普通分拣器的单臂保守吞吐；使用：端口与过滤分支；边界：按已验证等级、跨度和原版 tick 核算，未知档位容量为零。
func inserterCapacityPerMinute(level, reach int) materialRate {
	capacity, err := transport.InserterCapacityRat(level, reach)
	if err != nil {
		return exact.Zero()
	}
	return capacity
}
