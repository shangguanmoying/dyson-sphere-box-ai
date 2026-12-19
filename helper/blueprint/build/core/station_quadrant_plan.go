package build

import (
	"context"
	"fmt"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

const quadrantCount = 4

type quadrantPlanKey struct{}

type quadrantPlan struct {
	order         []int
	counts        map[int][quadrantCount][]int
	sink          int
	target        materialRate
	terminalRates [quadrantCount][]materialRate
}

func quadrantError(reason string) error {
	return &blueprint.Error{Code: "GEN_E_PORT_UNVERIFIED", Message: "四单元塔布局：" + reason}
}

// planStationQuadrants 推导两条单产物支链和一个双输入末端。每对相邻单元内部结清余量。
func planStationQuadrants(input *PreparedInput) (*quadrantPlan, error) {
	req := input.request
	if req.Mode != 4 || !stationGroundModuleZone(input) ||
		input.policy.separateBelts || req.Setting.UseMixed || req.Setting.EnableIntermediateBuffer ||
		req.Setting.EnableFlowMonitor || !req.Setting.NeedCoaterNet || len(req.Plan.Leftovers) != 0 ||
		len(req.productions) != 4 {
		return nil, quadrantError("请求须为兼容的普通星际塔喷涂工厂")
	}
	base, err := transport.BeltCapacityRat(req.Setting.BeltLv)
	if err != nil {
		return nil, err
	}
	graph := input.graph
	owners := make(map[string]int)
	for _, node := range graph.Nodes {
		if node.Kind == "production" {
			owners[node.ID] = node.ProductionIndex
		}
	}
	in, out := map[int][]int{}, map[int][]int{}
	rawEdges := map[int][]int{}
	var target materialRate
	sink := -1
	for _, edge := range graph.Edges {
		from, hasFrom := owners[edge.SourceNodeID]
		to, hasTo := owners[edge.TargetNodeID]
		switch edge.FlowKind {
		case "internal":
			if !hasFrom || !hasTo || from == to {
				return nil, quadrantError("内部边必须严格连接两道工序")
			}
			in[to], out[from] = append(in[to], from), append(out[from], to)
		case "external-input":
			if hasFrom || !hasTo {
				return nil, quadrantError("外供边必须来自真实外部库存")
			}
			rawEdges[to] = append(rawEdges[to], edge.ItemID)
		case "target-output":
			if !hasFrom || hasTo || sink != -1 {
				return nil, quadrantError("需要一个终端交付口径")
			}
			sink, target = from, edgeAmount(edge)
		default:
			return nil, quadrantError("不支持副产、回流或其它边界")
		}
	}
	if sink < 0 || !exact.IsPositive(target) || len(in[sink]) != 2 || len(out[sink]) != 0 {
		return nil, quadrantError("末端须接收两条内部支链")
	}
	var chained, simple = -1, -1
	for _, from := range in[sink] {
		if len(out[from]) != 1 {
			return nil, quadrantError("上游产物有额外去向")
		}
		switch len(in[from]) {
		case 0:
			simple = from
		case 1:
			chained = from
		}
	}
	if chained < 0 || simple < 0 {
		return nil, quadrantError("需要一条两步支链和一条单步支链")
	}
	root := in[chained][0]
	if root == simple || root == sink || len(in[root]) != 0 || len(out[root]) != 1 {
		return nil, quadrantError("链首须为独立的外供生产者")
	}
	order := []int{root, chained, simple, sink}
	plan := &quadrantPlan{order: order, sink: sink, target: target, counts: make(map[int][quadrantCount][]int)}
	sprayItem := 0
	sprayMaximum := exact.Zero()
	rawItems := map[int]bool{}
	for _, owner := range order {
		p := req.productions[owner]
		r, err := datasetRecipeForProduction(input.dataset, p)
		if err != nil || p.Capacity == nil || p.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad ||
			len(r.Results) != 1 || recipeHasMachineRecycle(r) || (p.MachineType != 1 && p.MachineType != 2) {
			return nil, quadrantError("需要真实量化毛流与单产物炉或制造台")
		}
		limit := req.Setting.productionRowLimit(p.MachineType)
		for _, item := range r.Items {
			full, err := configuredRoleInputRate(p, r, item, recipeInputRole)
			if err != nil || !exact.IsPositive(full) {
				return nil, quadrantError("缺少可信原料速率")
			}
			limit = min(limit, rateFloorCount(exact.MustQuo(exact.Mul(base, exact.Int(int64(p.MachineCount))), full)))
		}
		fullOut := p.facts.ConfiguredGrossOutputs[r.Results[0]]
		if !exact.IsPositive(fullOut) {
			return nil, quadrantError("缺少可信产出速率")
		}
		limit = min(limit, rateFloorCount(exact.MustQuo(exact.Mul(base, exact.Int(int64(p.MachineCount))), fullOut)))
		if limit < 1 {
			return nil, quadrantError("单机配置毛流超过一条真实带")
		}
		var counts [quadrantCount][]int
		if owner != sink {
			dose := productionSprayItem(p)
			if len(r.Items) != 1 || dose == 0 || dose == r.Items[0] || p.MachineCount%quadrantCount != 0 ||
				p.MachineCount < quadrantCount || p.MachineCount/quadrantCount > limit {
				return nil, quadrantError("前置工序必须可按单带毛流整分到四个现场喷涂单元")
			}
			if sprayItem != 0 && sprayItem != dose {
				return nil, quadrantError("同一供剂轨要求三道前置工序使用同种增产剂")
			}
			sprayItem = dose
			want := 2
			if owner == chained {
				want = 1
			}
			if len(rawEdges[owner]) != want {
				return nil, quadrantError("前置工序的外供原料或供剂端点不完整")
			}
			fullDose, err := configuredRoleInputRate(p, r, dose, sprayInputRole)
			if err != nil || !exact.IsPositive(fullDose) || exact.Cmp(exact.Add(sprayMaximum, fullDose), base) > 0 {
				return nil, quadrantError("现场供剂的配置毛流超过唯一供剂带能力")
			}
			sprayMaximum = exact.Add(sprayMaximum, fullDose)
			hasDose := false
			for _, item := range rawEdges[owner] {
				if item == dose {
					hasDose = true
					continue
				}
				if owner == chained || item != r.Items[0] || rawItems[item] {
					return nil, quadrantError("两条外供支链各自需要一种独立原料")
				}
				rawItems[item] = true
			}
			if !hasDose {
				return nil, quadrantError("前置工序没有真实的外供剂规范边")
			}
			for i := range counts {
				counts[i] = []int{p.MachineCount / quadrantCount}
			}
		} else {
			if len(r.Items) != 2 || productionSprayItem(p) != 0 || len(rawEdges[owner]) != 0 ||
				p.MachineCount < quadrantCount || p.MachineCount%2 != 0 {
				return nil, quadrantError("末端需要四组可成对均分的无喷涂设备")
			}
			perMachine := exact.MustQuo(fullOut, exact.Int(int64(p.MachineCount)))
			for first := 0; first < quadrantCount; first += 2 {
				small, large := p.MachineCount/4, p.MachineCount/2-p.MachineCount/4
				firstRate := exact.Min(exact.MustQuo(target, exact.Int(4)), exact.Mul(exact.Int(int64(small)), perMachine))
				for j, group := range []struct {
					machines int
					rate     materialRate
				}{{small, firstRate}, {large, exact.Sub(exact.MustQuo(target, exact.Int(2)), firstRate)}} {
					cell := first + j
					if exact.Cmp(group.rate, exact.Mul(exact.Int(int64(group.machines)), perMachine)) > 0 ||
						exact.Cmp(exact.Mul(exact.Int(int64(small+large)), perMachine), base) > 0 || group.machines > limit+1 {
						return nil, quadrantError("末端单元的带、设备或成对交付口容量不足")
					}
					// 多出的机器走独立的次轨。若长排不足以承担整个单元，先用满长排；
					// 否则按机数分配，保证每条真实机器轨都有规范份额。
					left := group.machines
					if left > limit {
						firstRow := limit
						firstShare := exact.Mul(exact.Int(int64(firstRow)), perMachine)
						if exact.Cmp(group.rate, firstShare) <= 0 {
							firstShare = exact.MustQuo(exact.Mul(group.rate, exact.Int(int64(firstRow))), exact.Int(int64(left)))
						}
						if exact.Sign(firstShare) <= 0 {
							return nil, quadrantError("拆开的末端行缺少独立吞吐")
						}
						counts[cell] = append(counts[cell], firstRow)
						plan.terminalRates[cell] = append(plan.terminalRates[cell], firstShare)
						left -= firstRow
						group.rate = exact.Sub(group.rate, firstShare)
					}
					counts[cell] = append(counts[cell], left)
					plan.terminalRates[cell] = append(plan.terminalRates[cell], group.rate)
				}
			}
		}
		plan.counts[owner] = counts
	}
	return plan, nil
}

func (plan *quadrantPlan) flatCounts(owner int) []int {
	var result []int
	for _, counts := range plan.counts[owner] {
		result = append(result, counts...)
	}
	return result
}

// allocate 对每条规范边先核销就地流，再让同一对的余量流向不足的单元。
// 原始规范边、配方用途和逐行容量仍交给公共核验。
func (plan *quadrantPlan) allocate(ctx context.Context, graph *quant.FlowGraph, rows []*transportRow, capacity materialRate) ([]transportRowAllocation, error) {
	indices := map[int][quadrantCount][]int{}
	for i, row := range rows {
		group := indices[row.owner]
		found := false
		for cell, counts := range plan.counts[row.owner] {
			if len(group[cell]) < len(counts) {
				if row.count != counts[len(group[cell])] {
					return nil, quadrantError("实际生产行与配比计划不一致")
				}
				group[cell] = append(group[cell], i)
				found = true
				break
			}
		}
		if !found {
			return nil, quadrantError("出现未规划的生产行")
		}
		indices[row.owner] = group
	}
	ownerByNode := map[string]int{}
	for _, node := range graph.Nodes {
		if node.Kind == "production" {
			ownerByNode[node.ID] = node.ProductionIndex
		}
	}
	var result []transportRowAllocation
	for ei, edge := range graph.Edges {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		from, hasFrom := ownerByNode[edge.SourceNodeID]
		to, hasTo := ownerByNode[edge.TargetNodeID]
		rateFor := func(owner, cell, ordinal int) materialRate {
			if owner == plan.sink {
				return exact.MustQuo(exact.Mul(edgeAmount(edge), plan.terminalRates[cell][ordinal]), plan.target)
			}
			return exact.MustQuo(edgeAmount(edge), exact.Int(4))
		}
		var source, dest [quadrantCount][]rowFlow
		role := recipeInputRole
		for cell := range source {
			if hasFrom {
				for j, index := range indices[from][cell] {
					source[cell] = append(source[cell], rowFlow{row: index, remaining: rateFor(from, cell, j)})
				}
			} else {
				source[cell] = []rowFlow{{row: -1, remaining: exact.MustQuo(edgeAmount(edge), exact.Int(4))}}
			}
			if hasTo {
				for j, index := range indices[to][cell] {
					row := rows[index]
					if edge.ItemID == productionSprayItem(row.info) {
						role = sprayInputRole
						for _, item := range row.recipe.Items {
							if item == edge.ItemID {
								return nil, quadrantError("配方原料与供剂不能共用规范份额")
							}
						}
					}
					dest[cell] = append(dest[cell], rowFlow{row: index, remaining: rateFor(to, cell, j)})
				}
			} else {
				dest[cell] = []rowFlow{{row: -1, remaining: exact.MustQuo(edgeAmount(edge), exact.Int(2))}}
			}
		}
		appendParts := func(s, d []rowFlow) {
			for i := range s {
				for j := range d {
					rate := exact.Min(s[i].remaining, d[j].remaining)
					if exact.IsPositive(rate) {
						result = append(result, transportRowAllocation{edge: ei, from: s[i].row, to: d[j].row, rate: rate, role: role})
						s[i].remaining = exact.Sub(s[i].remaining, rate)
						d[j].remaining = exact.Sub(d[j].remaining, rate)
					}
				}
			}
		}
		start := len(result)
		for cell := range source {
			appendParts(source[cell], dest[cell])
		}
		if hasTo && hasFrom {
			for cell := range source {
				appendParts(source[cell], dest[cell^1])
			}
		}
		allocated := exact.Zero()
		for _, part := range result[start:] {
			allocated = exact.Add(allocated, part.rate)
		}
		if !exact.Equal(allocated, edgeAmount(edge)) {
			return nil, transportAllocationError(edge, exact.Sub(edgeAmount(edge), allocated), fmt.Sprintf("四单元不能成对结清，独立带能力 %.3f/min", exact.Float64(capacity)))
		}
	}
	return result, verifyTransportAllocationCapacity(graph, rows, result, capacity)
}
