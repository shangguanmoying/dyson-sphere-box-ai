package build

// 文件职责：从冻存后的机器、分拣器和共享实带重算每段配置毛负载。
// 逻辑流：1. 确认规范身份和实带独占 => 2. 重查两行臂容量与接点 => 3. 沿带顺序重放收支。

import (
	"slices"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// standardCofeedProof 返回局部物料带的逐节点保守毛负载，供原有共享容量规则消费。
func (b *builder) standardCofeedProof(indices map[*placed]int) (map[*placed]materialRate, error) {
	rates := map[*placed]materialRate{}
	bands := map[*placed]*transportRoute{}
	for _, route := range b.transportRoutes {
		if !route.localCofeed || route.foundryTap {
			continue
		}
		for _, belt := range route.path {
			if _, exists := indices[belt]; !exists || bands[belt] != nil {
				return nil, transportAllocationError(route.edge, route.rate, "相邻产供带重复或未在蓝图中")
			}
			bands[belt] = route
		}
	}
	if len(bands) == 0 && !slices.ContainsFunc(b.transportRoutes, func(route *transportRoute) bool { return route.localCofeed }) {
		return rates, nil
	}
	refs := map[*placed][]*placed{}
	for _, entity := range b.all {
		if bands[entity.input] != nil {
			refs[entity.input] = append(refs[entity.input], entity)
		}
		if bands[entity.output] != nil {
			refs[entity.output] = append(refs[entity.output], entity)
		}
	}
	nodes := map[string]quant.FlowNode{}
	for _, node := range b.flowGraph.Nodes {
		nodes[node.ID] = node
	}
	edges := map[string]quant.FlowEdge{}
	for _, edge := range b.flowGraph.Edges {
		edges[edge.ID] = edge
	}
	for _, route := range b.transportRoutes {
		for _, list := range [][]*placed{route.path, route.filters, route.sharedPath} {
			for _, entity := range list {
				if owner := bands[entity]; owner != nil && owner != route {
					return nil, transportAllocationError(route.edge, route.rate, "其他路线引用了独占相邻产供带")
				}
			}
		}
		if !route.localCofeed || route.foundryTap {
			continue
		}
		source, target := nodes[route.edge.SourceNodeID], nodes[route.edge.TargetNodeID]
		if route.from == nil || route.to == nil || source.Kind != "production" || target.Kind != "production" ||
			source.ProductionIndex != route.from.owner || target.ProductionIndex != route.to.owner ||
			!quant.EqualFlowEdge(edges[route.edge.ID], route.edge) {
			return nil, transportAllocationError(route.edge, route.rate, "相邻产供端点不属于原规范生产边")
		}
		if err := b.proveStandardCofeedRoute(route, indices, refs, rates); err != nil {
			return nil, err
		}
	}
	return rates, nil
}

// proveStandardCofeedRoute 逐臂计数并累加实际投取顺序，要求每个下游接点前有足够供给。
func (b *builder) proveStandardCofeedRoute(route *transportRoute, indices map[*placed]int, refs map[*placed][]*placed, rates map[*placed]materialRate) error {
	fail := func(reason string) error {
		return transportAllocationError(route.edge, route.rate, "相邻产供带："+reason)
	}
	input, ok := standardCofeedEndpoints(route)
	path := route.path
	if !ok || len(path) < 2 || path[0] != route.start || path[len(path)-1] != route.end ||
		len(route.filters)+len(route.sharedPath) != 0 || route.boundary != nil || route.priorityInput != nil ||
		route.routingEntry != nil {
		return fail("缺少独占的原料直供带和真实端点")
	}
	from, to := route.from, route.to
	source, target := from.line, to.line
	if source == nil || target == nil || len(target.inputs) <= input ||
		!slices.Equal(source.outputForItem(route.edge.ItemID), path) || !slices.Equal(target.inputs[input], path) {
		return fail("两行的原配方端口未引用同一实体带")
	}
	capacity := b.logistics.beltCapacity
	feed, take, ok := standardCofeedRates(route, input, capacity)
	if !ok {
		return fail("计划净流与两端配置毛流无法配平")
	}
	want, contacts := map[*placed]materialRate{}, map[*placed]int{}
	for _, side := range []struct {
		row  *transportRow
		rate materialRate
	}{{from, feed}, {to, exact.Neg(take)}} {
		row := side.row
		if len(row.line.machines) != row.count {
			return fail("机器数量与行配额不一致")
		}
		if err := validateLineMachineInserters(row.line, b.setting); err != nil {
			return err
		}
		for _, machine := range row.line.machines {
			if _, valid := indices[machine]; !valid || exact.Sign(want[machine]) != 0 || machine.owner != row.owner ||
				int(machine.record.ItemID) != row.info.MachineID || int(machine.record.RecipeID) != row.recipe.ID {
				return fail("机器实体、配方或所属产线不匹配")
			}
			want[machine] = side.rate
		}
	}
	load := exact.Zero()
	for i, belt := range path {
		if belt.record.ItemID != int16(2000+b.setting.BeltLv) || belt.input != nil ||
			i == len(path)-1 && belt.output != nil ||
			i < len(path)-1 && belt.output != path[i+1] {
			return fail("实体带级、连接或封闭尾端不匹配")
		}
		offer, demand := exact.Zero(), exact.Zero()
		for _, entity := range refs[belt] {
			if i > 0 && entity == path[i-1] {
				continue
			}
			if entity.record.ItemID != int16(2010+b.setting.InserterLv) || len(entity.record.Parameters) != 1 ||
				entity.record.Parameters[0] != 1 || entity.record.FilterID != 0 && int(entity.record.FilterID) != route.edge.ItemID {
				return fail("存在独占带外部连接或错误等级、跨度和物品的臂")
			}
			switch {
			case entity.output == belt && exact.IsPositive(want[entity.input]):
				offer = exact.Add(offer, want[entity.input])
				contacts[entity.input]++
			case entity.input == belt && exact.Sign(want[entity.output]) < 0:
				demand = exact.Sub(demand, want[entity.output])
				contacts[entity.output]++
			default:
				return fail("存在其他产线或方向错误的臂")
			}
		}
		rates[belt] = exact.Add(load, offer)
		if exact.Cmp(demand, load) > 0 || exact.Cmp(rates[belt], capacity) > 0 ||
			(i == 0 || i == len(path)-1) && exact.Sign(exact.Add(offer, demand)) <= 0 {
			return fail("逐段满载欠供、超载或存在空接点的伸出带尾")
		}
		load = exact.Add(load, exact.Sub(offer, demand))
	}
	if exact.IsPositive(exact.Abs(load)) || len(want) != len(contacts) {
		return fail("末端满载流量未清零或漏接机器")
	}
	for _, count := range contacts {
		if count != 1 {
			return fail("共享带对一台机器重复计入投取流量")
		}
	}
	return nil
}
