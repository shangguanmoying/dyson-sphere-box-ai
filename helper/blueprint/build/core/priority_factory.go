package build

// 文件职责：把混合来源的物料分配到等价的真实消费行，在唯一交界保留实际优先门。
// 使用：普通塔公共候选，分行和规范份额建立之前；边界：计划保留原有生产者、进口边及全部逐端毛流。

import (
	"context"
	"math"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// priorityFactoryKind 标识独立验证的联产与进口就地候选。
const priorityFactoryKind = "priority-factory"

// priorityFactoryKey 绑定单候选严格分行范围和实际供给顺序。
type priorityFactoryKey struct{}

// priorityFactoryPlacementKey 保存已选区域装箱余量，与来源配额独立。
type priorityFactoryPlacementKey struct{}

// priorityFactoryTightKey 只为已独立派发的紧凑候选启用实轮廓位移。
type priorityFactoryTightKey struct{}

// casimirCompactDoseKey 只在供剂顺序按落位重排的密铺候选中启用。
type casimirCompactDoseKey struct{}

// prioritySharedSupplyEligible 只对数道真实喷涂工序使用同一供剂时安排一条集中的对外供剂拓扑。
func prioritySharedSupplyEligible(input *PreparedInput) bool {
	seen := map[int]bool{}
	for _, p := range input.request.productions {
		item := productionSprayItem(p)
		if item == 0 {
			continue
		}
		if seen[item] {
			return true
		}
		seen[item] = true
	}
	return false
}

// limitPriorityRoutingEnvelope 将紧凑候选的搜索留在实际已装配端点周围；原碰撞、带长和端口校验仍决定是否有路。
func (b *builder) limitPriorityRoutingEnvelope(env *transportEnvironment) {
	lo := vector{x: math.Inf(1), y: math.Inf(1)}
	hi := vector{x: math.Inf(-1), y: math.Inf(-1)}
	for _, entity := range b.all {
		for _, p := range []vector{entity.a, entity.b} {
			lo.x, lo.y = math.Min(lo.x, p.x), math.Min(lo.y, p.y)
			hi.x, hi.y = math.Max(hi.x, p.x), math.Max(hi.y, p.y)
		}
	}
	outer := 1.
	if b.generationCtx != nil {
		if fitted, _ := b.generationCtx.Value(casimirCompactDoseKey{}).(bool); fitted {
			outer = 0
		}
	}
	env.minimum.x = math.Max(env.minimum.x, math.Floor(lo.x)-outer)
	env.minimum.y = math.Max(env.minimum.y, math.Floor(lo.y)-outer)
	env.maximum.x = math.Min(env.maximum.x, math.Ceil(hi.x)+outer)
	env.maximum.y = math.Min(env.maximum.y, math.Ceil(hi.y)+outer)
}

// compactPriorityFactory 只采用通过原真实轮廓、塔距与外伸规则的更小包络。
func (b *builder) compactPriorityFactory(ctx context.Context, units []denseSpatialUnit, limit float64) error {
	original := b.rememberNeighborPlacement(units)
	area, wire := b.predictedWiring()
	if err := b.compactDenseSpatialUnits(ctx, units, limit); err != nil {
		return err
	}
	a, w := b.predictedWiring()
	if a >= area || w > wire+1e-6 || checkLayoutOutline(len(b.all), func(i int) [2]float64 {
		return [2]float64{b.all[i].a.x, b.all[i].a.y}
	}) != nil {
		original.restore(b)
	}
	return nil
}

// priorityAllocation 保存两个真实来源边和消费行的机器分界；边号仍为规范图原位置。
type priorityAllocation struct {
	owner, item, localEdge, importEdge int
	full, mixed                        int
	perMachine                         materialRate
}

// dockPriorityFactoryGates 只短接门后的独占实体出口；两类源线路仍分别进入现有优先门。
func (b *builder) dockPriorityFactoryGates(ctx context.Context, units []denseSpatialUnit) ([]denseSpatialUnit, error) {
	owners := make(map[*placed]int, len(b.all))
	byRow := make(map[*transportRow]int)
	for i, u := range units {
		if u.row != nil && len(u.rows) == 0 {
			byRow[u.row] = i
		}
		for _, e := range u.entities {
			owners[e] = i
		}
	}
	removed := make([]bool, len(units))
	for _, group := range b.byproductInputs {
		source, sok := owners[group.gate]
		sink, tok := byRow[group.row]
		if !sok || !tok || source == sink || removed[source] || removed[sink] || len(group.outlet) < 2 {
			continue
		}
		previous := group.outlet[len(group.outlet)-2]
		merged, ok, err := b.tryConsumptionJoin(ctx, units[source], units[sink], group.feed, previous)
		if err != nil {
			return nil, err
		}
		if ok {
			merged.row, merged.rows = group.row, nil
			units[source], removed[sink] = merged, true
		}
	}
	out := make([]denseSpatialUnit, 0, len(units))
	for i, u := range units {
		if !removed[i] {
			out = append(out, u)
		}
	}
	return out, nil
}

// priorityFactoryPlan 只认一个真实联产源与一个进口源。消费端已配置毛流须与等价机器的规范额一致。
func priorityFactoryPlan(input *PreparedInput) []priorityAllocation {
	req := input.request
	if !stationGroundModuleZone(input) || req.Setting.UseMixed || req.Setting.EnableIntermediateBuffer || req.Setting.EnableFlowMonitor {
		return nil
	}
	nodes := map[string]quant.FlowNode{}
	for _, n := range input.graph.Nodes {
		nodes[n.ID] = n
	}
	var plans []priorityAllocation
	used := map[int]bool{}
	for i, local := range input.graph.Edges {
		from, to := nodes[local.SourceNodeID], nodes[local.TargetNodeID]
		if local.FlowKind != "internal" || from.Kind != "production" || to.Kind != "production" || used[to.ProductionIndex] {
			continue
		}
		source, target := req.productions[from.ProductionIndex], req.productions[to.ProductionIndex]
		r, err := datasetRecipeForProduction(input.dataset, source)
		if err != nil || len(r.Results) < 2 || !exact.IsPositive(edgeAmount(local)) {
			continue
		}
		consumer, err := datasetRecipeForProduction(input.dataset, target)
		if err != nil || recipeHasMachineRecycle(consumer) || !hasRecipeInput(consumer, local.ItemID) ||
			productionSprayItem(target) == local.ItemID || target.MachineCount <= 0 || target.Capacity == nil ||
			target.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad {
			continue
		}
		want := target.facts.ConfiguredGrossInputs[local.ItemID]
		if !exact.IsPositive(want) || !exact.Equal(want, target.netInputs[local.ItemID]) {
			continue
		}
		importIndex, valid := -1, true
		for j, e := range input.graph.Edges {
			if j == i || e.ItemID != local.ItemID || e.TargetNodeID != local.TargetNodeID {
				continue
			}
			if importIndex >= 0 || e.FlowKind != "external-input" || nodes[e.SourceNodeID].Kind != "external-source" {
				valid = false
				break
			}
			importIndex = j
		}
		if !valid || importIndex < 0 ||
			!exact.Equal(exact.Add(edgeAmount(local), edgeAmount(input.graph.Edges[importIndex])), want) {
			continue
		}
		per := exact.MustQuo(want, exact.Int(int64(target.MachineCount)))
		full := rateFloorCount(exact.MustQuo(edgeAmount(local), per))
		mixed := 0
		if exact.IsPositive(exact.Sub(edgeAmount(local), exact.Mul(exact.Int(int64(full)), per))) {
			mixed = 1
		}
		if full+mixed >= target.MachineCount || full+mixed == 0 {
			continue
		}
		used[to.ProductionIndex] = true
		plans = append(plans, priorityAllocation{to.ProductionIndex, local.ItemID, i, importIndex, full, mixed, per})
	}
	return plans
}

// splitPriorityFactoryRows 仅在原分行内切割，完整自产、唯一临界行和完整进口保持独立实物端口。
func splitPriorityFactoryRows(rows []*transportRow, plans []priorityAllocation) []*transportRow {
	if len(plans) == 0 {
		return rows
	}
	byOwner := map[int]priorityAllocation{}
	for _, plan := range plans {
		byOwner[plan.owner] = plan
	}
	seen := map[int]int{}
	result := make([]*transportRow, 0, len(rows)+len(plans)*2)
	for _, row := range rows {
		plan, ok := byOwner[row.owner]
		if !ok {
			result = append(result, row)
			continue
		}
		begin, end := seen[row.owner], seen[row.owner]+row.count
		seen[row.owner] = end
		start := begin
		for _, cut := range []int{plan.full, plan.full + plan.mixed} {
			if start >= cut || cut >= end {
				continue
			}
			copy := *row
			copy.count, copy.inputs = cut-start, map[int]*placed{}
			result = append(result, &copy)
			start = cut
		}
		if start == begin {
			result = append(result, row)
		} else {
			copy := *row
			copy.count, copy.inputs = end-start, map[int]*placed{}
			result = append(result, &copy)
		}
	}
	return result
}

// priorityFactoryEdgeOrder 先分配已证明的本地份额，余下边保持规范相对顺序，边本身不改写。
func priorityFactoryEdgeOrder(graph *quant.FlowGraph, plans []priorityAllocation) []int {
	if len(plans) == 0 {
		return nil
	}
	first := make(map[int]bool, len(plans))
	result := make([]int, 0, len(graph.Edges))
	for _, plan := range plans {
		first[plan.localEdge] = true
		result = append(result, plan.localEdge)
	}
	for i := range graph.Edges {
		if !first[i] {
			result = append(result, i)
		}
	}
	return result
}

// verifyPriorityFactoryAllocation 逐行检查实际分配的来源份额和配置毛需求，拒绝把同一混合来源平均分摊。
func verifyPriorityFactoryAllocation(graph *quant.FlowGraph, rows []*transportRow, parts []transportRowAllocation, plans []priorityAllocation) error {
	for _, plan := range plans {
		local, imports := map[int]materialRate{}, map[int]materialRate{}
		for _, part := range parts {
			switch part.edge {
			case plan.localEdge:
				local[part.to] = exact.Add(local[part.to], part.rate)
			case plan.importEdge:
				imports[part.to] = exact.Add(imports[part.to], part.rate)
			}
		}
		remain := edgeAmount(graph.Edges[plan.localEdge])
		hybrid, machines := 0, 0
		for i, row := range rows {
			if row.owner != plan.owner {
				continue
			}
			demand := exact.Mul(plan.perMachine, exact.Int(int64(row.count)))
			want := exact.Min(demand, remain)
			remain = exact.Max(exact.Zero(), exact.Sub(remain, want))
			if !exact.Equal(local[i], want) || !exact.Equal(imports[i], exact.Sub(demand, want)) {
				return &blueprint.Error{Code: "GEN_E_FLOW", Message: "联产优先分配与真实机器行的来源或配置毛供不一致"}
			}
			if exact.IsPositive(local[i]) && exact.IsPositive(imports[i]) {
				hybrid++
			} else if exact.IsPositive(local[i]) {
				machines += row.count
			}
		}
		if exact.IsPositive(remain) || hybrid != plan.mixed || machines != plan.full {
			return &blueprint.Error{Code: "GEN_E_FLOW", Message: "联产纯消费行或唯一临界优先行未得到完整实物分配"}
		}
	}
	return nil
}
