package build

// 文件职责：核对真实机对机直递份额并提供逐机端口证据。使用：共同机器和路线终检。
// 边界：只接受逐列一根实体臂，不允许带路、虚构跨距或跨列挪用份额。

import (
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// productionDirectPorts 关联已逐边验证的实体与配方端口，供普通机器容量规则继续核验。
type productionDirectPorts struct {
	inputs, outputs map[*placed]int
}

// has 区分已经证明的直递槽与无故缺少传送带的配方槽。
func (ports productionDirectPorts) has(input bool, slot int) bool {
	entries := ports.outputs
	if input {
		entries = ports.inputs
	}
	for _, index := range entries {
		if index == slot {
			return true
		}
	}
	return false
}

// checkProductionDirectTransfer 返回一条规范直递边的真实臂总能力，保持原边与原生产归属不变。
func (b *builder) checkProductionDirectTransfer(route *transportRoute, alive func(*placed) bool) (materialRate, error) {
	fail := func(reason string) (materialRate, error) {
		return exact.Zero(), transportAllocationError(route.edge, route.rate, "机对机直递："+reason)
	}
	from, to := route.from, route.to
	if route.edge.FlowKind != "internal" || route.inputRole != recipeInputRole || from == nil || to == nil || from == to || to.info.IncreasePoints != 0 || route.localCofeed ||
		route.start != nil || route.end != nil || route.boundary != nil || route.priorityInput != nil || route.routingEntry != nil || route.trunkContinuation || route.machineEnds != [2]*placed{} ||
		len(route.path)+len(route.sharedPath)+len(route.filters) != 0 || !exact.IsPositive(route.rate) {
		return fail("出现不属于内部直递的端点或份额")
	}
	item := route.edge.ItemID
	_, refineryPair := b.strictRefineryPairEdge(route)
	straightChain := len(from.outputs) == 1 && from.outputs[0] == route &&
		len(from.recipe.Results) == 1 && from.recipe.Results[0] == item
	if from.count <= 0 || from.count != to.count || len(route.directArms) != from.count || from.line == nil || to.line == nil ||
		len(from.line.machines) != from.count || len(to.line.machines) != to.count || !straightChain && !refineryPair || !slices.Contains(to.recipe.Items, item) {
		return fail("实际机器行、配方或臂份额不对应")
	}
	matchedSource, matchedTarget := false, false
	for _, node := range b.flowGraph.Nodes {
		if node.Kind == "production" {
			matchedSource = matchedSource || node.ID == route.edge.SourceNodeID && node.ProductionIndex == from.owner
			matchedTarget = matchedTarget || node.ID == route.edge.TargetNodeID && node.ProductionIndex == to.owner
		}
	}
	if !matchedSource || !matchedTarget || from.info.Capacity == nil || to.info.Capacity == nil {
		return fail("缺少规范生产者、消费者或配置能力")
	}
	output := exact.MustQuo(exact.Mul(from.info.facts.ConfiguredGrossOutputs[item], exact.Int(int64(from.count))), exact.Int(int64(from.info.MachineCount)))
	input := exact.MustQuo(exact.Mul(to.info.facts.ConfiguredGrossInputs[item], exact.Int(int64(to.count))), exact.Int(int64(to.info.MachineCount)))
	matchedRates := exact.Equal(output, input)
	if route.terminalSeam {
		_, _, matchedRates = terminalSeamFull(route)
		exactEdge, unique := false, true
		for _, edge := range b.flowGraph.Edges {
			exactEdge = exactEdge || quant.EqualFlowEdge(edge, route.edge)
			if edge.TargetNodeID == route.edge.TargetNodeID && edge.ItemID == item && edge.ID != route.edge.ID {
				unique = false
			}
		}
		matchedRates = matchedRates && exactEdge && unique
	}
	if !exact.IsPositive(output) || !exact.IsPositive(input) || !matchedRates || exact.Cmp(route.rate, exact.Min(input, output)) > 0 {
		return fail("配置满负荷供需或规范份额不一致")
	}
	perMachine := exact.MustQuo(exact.Max(output, input), exact.Int(int64(from.count)))
	capacity := exact.Zero()
	seen := map[*placed]bool{}
	for i, arm := range route.directArms {
		if arm == nil || !alive(arm) || seen[arm] || arm.input == nil || arm.output == nil || !alive(arm.input) || !alive(arm.output) ||
			arm.input != from.line.machines[i] || arm.output != to.line.machines[i] || arm.input.owner != from.owner || arm.output.owner != to.owner ||
			arm.input.record.RecipeID != int16(from.info.RecipeID) || arm.output.record.RecipeID != int16(to.info.RecipeID) ||
			arm.record.ItemID != int16(2010+b.setting.InserterLv) || int(arm.record.FilterID) != item ||
			arm.record.InputFromSlot < 0 || arm.record.OutputToSlot < 0 || len(arm.record.Parameters) != 1 {
			return fail("直递臂重复、断开、错列、错槽或错误过滤")
		}
		seen[arm] = true
		actual, err := flyEntityInserterCapacity(arm)
		if err != nil || exact.Cmp(actual, perMachine) < 0 {
			return fail("逐列实体臂运力不足")
		}
		capacity = exact.Add(capacity, actual)
	}
	return capacity, nil
}

// productionDirectLinePorts 单次反查候选全部真实直递臂，并把已确认的各端交给共同逐机规则。
func (b *builder) productionDirectLinePorts(alive map[*placed]bool) (map[*line]productionDirectPorts, error) {
	var result map[*line]productionDirectPorts
	for _, route := range b.transportRoutes {
		if len(route.directArms) == 0 {
			continue
		}
		if _, err := b.checkProductionDirectTransfer(route, func(p *placed) bool { return alive[p] }); err != nil {
			return nil, err
		}
		if result == nil {
			result = map[*line]productionDirectPorts{}
		}
		from, to := route.from.line, route.to.line
		source, sink := result[from], result[to]
		if source.outputs == nil {
			source.outputs = map[*placed]int{}
		}
		if sink.inputs == nil {
			sink.inputs = map[*placed]int{}
		}
		port := slices.Index(to.recipe.Items, route.edge.ItemID)
		output := slices.Index(from.recipe.Results, route.edge.ItemID)
		for _, arm := range route.directArms {
			source.outputs[arm], sink.inputs[arm] = output, port
		}
		result[from], result[to] = source, sink
	}
	if result != nil {
		for entity := range alive {
			if entity.record.ItemID < 2011 || entity.record.ItemID > 2014 || entity.input == nil || entity.output == nil ||
				entity.input.record.RecipeID <= 0 || entity.output.record.RecipeID <= 0 {
				continue
			}
			found := false
			for _, ports := range result {
				if _, found = ports.outputs[entity]; found {
					break
				}
			}
			if !found {
				return nil, &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "实际机对机分拣器未计入任何规范边"}
			}
		}
	}
	return result, nil
}
