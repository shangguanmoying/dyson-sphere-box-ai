package build

// 文件职责：四单元配比中以末端实体取料顺序分配同种产物。
// 主排先取配方满负荷需求，独立补量排接到本轨尾端。

import (
	"slices"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// foundrySingleFurnaceRow 为额定满带的炉芯采用单排收货，避免双排短间距投料在原版货路互相阻塞。
func (b *builder) foundrySingleFurnaceRow(p productionLine, recipe quant.Recipe, count int) bool {
	if !usesFoundryCore(b.generationCtx) || p.MachineType != 1 || len(recipe.Items) != 1 ||
		len(recipe.Results) != 1 || p.Capacity == nil || p.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad ||
		b.logistics == nil || p.MachineCount < count || count < 4 {
		return false
	}
	input := p.facts.ConfiguredGrossInputs[recipe.Items[0]]
	output := p.facts.ConfiguredGrossOutputs[recipe.Results[0]]
	full := exact.MustQuo(exact.Mul(exact.Max(input, output), exact.Int(int64(count))), exact.Int(int64(p.MachineCount)))
	return exact.Cmp(full, b.logistics.beltCapacity) >= 0
}

// foundryConsumptionOverflow 筛选同源同品的两份规范流。主排满配消耗主份额。
func foundryConsumptionOverflow(row *transportRow, sink int) (main, overflow *transportRoute) {
	if row == nil || len(row.outputs) != 2 || len(row.recipe.Results) != 1 || row.info.Capacity == nil ||
		row.info.MachineCount < row.count || row.count < 1 || recipeHasMachineRecycle(row.recipe) || len(row.recycles) > 0 || row.selfSpray != nil {
		return nil, nil
	}
	a, c := row.outputs[0], row.outputs[1]
	if a == nil || c == nil || a.to == nil || c.to == nil || a.to == c.to || !quant.EqualFlowEdge(a.edge, c.edge) {
		return nil, nil
	}
	if exact.Cmp(c.rate, a.rate) > 0 {
		a, c = c, a
	}
	item := row.recipe.Results[0]
	for _, r := range []*transportRoute{a, c} {
		if r.from != row || productionSprayItem(row.info) == item || r.to.owner != sink || r.to.info.MachineType != 2 || r.to.info.Capacity == nil ||
			r.to.count < 1 || r.to.count > r.to.info.MachineCount || r.edge.ItemID != item ||
			r.edge.FlowKind != "internal" || r.inputRole != recipeInputRole || !exact.IsPositive(r.rate) ||
			len(r.to.recipe.Items) != 2 || !slices.Contains(r.to.recipe.Items, item) ||
			productionSprayItem(r.to.info) != 0 || recipeHasMachineRecycle(r.to.recipe) ||
			r.priorityInput != nil || r.boundary != nil || len(r.directArms) != 0 {
			return nil, nil
		}
	}
	if row.info.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad ||
		a.to.info.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad ||
		c.to.info.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad {
		return nil, nil
	}
	full := exact.MustQuo(exact.Mul(row.info.facts.ConfiguredGrossOutputs[item], exact.Int(int64(row.count))), exact.Int(int64(row.info.MachineCount)))
	primary := exact.MustQuo(exact.Mul(a.to.info.facts.ConfiguredGrossInputs[item], exact.Int(int64(a.to.count))), exact.Int(int64(a.to.info.MachineCount)))
	secondary := exact.MustQuo(exact.Mul(c.to.info.facts.ConfiguredGrossInputs[item], exact.Int(int64(c.to.count))), exact.Int(int64(c.to.info.MachineCount)))
	if !exact.Equal(exact.Sub(full, a.rate), c.rate) || !exact.Equal(primary, a.rate) || exact.Cmp(c.rate, secondary) > 0 {
		return nil, nil
	}
	return a, c
}

// prepareFoundryConsumptionOverflow 保留两条规范路线的同一实物产物起点。
// 公共寻路接好主排后才接余量，主排之前不存在并联取料。
func (b *builder) prepareFoundryConsumptionOverflow(row *transportRow) bool {
	if !usesFoundryCore(b.generationCtx) {
		return false
	}
	plan, _ := b.generationCtx.Value(quadrantPlanKey{}).(*quadrantPlan)
	if plan == nil || b.policy == nil || b.policy.separateBelts || !b.canConnectOutputBelt() || b.setting.EnableIntermediateBuffer {
		return false
	}
	main, overflow := foundryConsumptionOverflow(row, plan.sink)
	if overflow == nil || exact.Cmp(exact.Add(main.rate, overflow.rate), b.logistics.beltCapacity) > 0 {
		return false
	}
	inputCount := 0
	for _, r := range b.transportRoutes {
		if r.to == main.to && r.edge.ItemID == main.edge.ItemID && r.inputRole == recipeInputRole {
			inputCount++
		}
	}
	if inputCount != 1 {
		return false
	}
	belts := row.line.outputForItem(main.edge.ItemID)
	if len(belts) == 0 {
		return false
	}
	for _, r := range []*transportRoute{main, overflow} {
		r.start = belts[0]
		r.path = []*placed{r.start}
		r.sharedPath = slices.Clone(belts[1:])
	}
	overflow.foundryOverflow = true
	return true
}

// foundryOverflowPrefix 重建主排料头至最后一个实际机器取料带节点。
func foundryOverflowPrefix(main *transportRoute) ([]*placed, bool) {
	row := main.to
	item := main.edge.ItemID
	if row.line == nil || !isFoundryOverflowBelt(main.end) || main.end != row.inputEndpoint(item, recipeInputRole) {
		return nil, false
	}
	index := slices.Index(row.recipe.Items, item)
	if index < 0 || index >= len(row.line.inputs) {
		return nil, false
	}
	path := slices.Clone(row.inputStubs[item])
	path = append(path, row.line.inputs[index]...)
	if len(path) < 2 || path[0] != main.end {
		return nil, false
	}
	for i, node := range path[1:] {
		if !isFoundryOverflowBelt(node) || path[i].output != node {
			return nil, false
		}
	}
	return path, true
}

func isFoundryOverflowBelt(node *placed) bool {
	return node != nil && surfaceIsBelt(node.record.ItemID)
}

func prepareFoundryOverflowRoute(route *transportRoute) error {
	main, overflow := foundryConsumptionOverflow(route.from, route.to.owner)
	if overflow != route {
		return transportAllocationError(route.edge, route.rate, "补量路失去对应的满配主排")
	}
	if route.foundryTap {
		if !main.foundryTap || !main.localCofeed || main.end == nil || main.end.output != nil ||
			len(main.path) < 2 || main.path[len(main.path)-1] != main.end || route.routingEntry != main.end {
			return transportAllocationError(route.edge, route.rate, "余量未接在共料轨的实际消费尾端")
		}
		route.path = slices.Clone(main.path)
		return nil
	}
	input, ok := foundryOverflowPrefix(main)
	if !ok || len(main.path) < 2 || main.path[len(main.path)-1] != input[0] || input[len(input)-1].output != nil {
		return transportAllocationError(route.edge, route.rate, "补量路没有已接通且独占的实际取料带尾")
	}
	route.path = append(slices.Clone(main.path), input[1:]...)
	route.routingEntry = input[len(input)-1]
	return nil
}

// proveFoundryConsumptionOverflow 检查冻结产物带、主排全段及余量起点。
// 共有前缀仍按两条规范路线累计，实际槽位和机器取料由共同规则复查。
func (b *builder) proveFoundryConsumptionOverflow(route *transportRoute) (bool, error) {
	fail := func(reason string) (bool, error) {
		return true, transportAllocationError(route.edge, route.rate, "末端同品余量："+reason)
	}
	if route.from == nil {
		if route.foundryOverflow {
			return fail("补量路缺少对应炉排")
		}
		return false, nil
	}
	if !route.foundryOverflow && !slices.ContainsFunc(route.from.outputs, func(r *transportRoute) bool { return r != nil && r.foundryOverflow }) {
		return false, nil
	}
	if route.to == nil || route.from.line == nil {
		return fail("缺少实际炉排或末端")
	}
	main, overflow := foundryConsumptionOverflow(route.from, route.to.owner)
	if overflow == nil || !overflow.foundryOverflow || main.foundryOverflow || (route != main && route != overflow) ||
		len(main.path) < 2 || len(overflow.path) <= len(main.path) || !slices.Equal(main.path, overflow.path[:len(main.path)]) ||
		len(main.filters)+len(overflow.filters) != 0 || main.routingEntry != nil {
		return fail("正常取料优先的实线路径不符")
	}
	track := route.from.line.outputForItem(route.edge.ItemID)
	if len(track) < 2 || track[0] != main.start || main.start != overflow.start || main.path[0] != main.start ||
		!slices.Equal(main.sharedPath, track[1:]) || !slices.Equal(overflow.sharedPath, track[1:]) {
		return fail("共同产物轨或实际份额缺失")
	}
	for i, node := range track {
		if !isFoundryOverflowBelt(node) || i > 0 && node.output != track[i-1] {
			return fail("产物轨断链")
		}
	}
	input, ok := foundryOverflowPrefix(main)
	if !ok || len(overflow.path) < len(main.path)+len(input) ||
		!slices.Equal(input[1:], overflow.path[len(main.path):len(main.path)+len(input)-1]) ||
		overflow.routingEntry != input[len(input)-1] {
		return fail("补量路绕过主排取料点")
	}
	// 全部前缀独占。炉排产物轨只接受本行同物料出货臂，主排无其它来料和额外侧取。
	prefix := overflow.path[:len(main.path)+len(input)-1]
	wanted := make(map[*placed]*placed, len(prefix)+len(track)-1)
	for i, node := range track {
		if i+1 < len(track) {
			wanted[node] = track[i+1]
		} else {
			wanted[node] = nil
		}
	}
	for i, node := range prefix[1:] {
		if _, exists := wanted[node]; exists || !isFoundryOverflowBelt(node) || prefix[i].output != node {
			return fail("主排有断链或重复节点")
		}
		wanted[node] = prefix[i]
	}
	outputTrack := make(map[*placed]bool, len(track))
	for _, gate := range track {
		outputTrack[gate] = true
	}
	for _, entity := range b.all {
		if previous, exists := wanted[entity.output]; exists && entity != previous &&
			!(outputTrack[entity.output] && entity.record.ItemID >= 2011 && entity.record.ItemID <= 2014 &&
				slices.Contains(route.from.line.machines, entity.input) &&
				(entity.record.FilterID == 0 || int(entity.record.FilterID) == route.edge.ItemID)) {
			return fail("产物轨或主排出现额外来料")
		}
		if entity.record.ItemID >= 2011 && entity.record.ItemID <= 2014 {
			if _, onTrack := wanted[entity.input]; onTrack &&
				(entity.output == nil || !slices.Contains(main.to.line.machines, entity.output) ||
					outputTrack[entity.input] || !slices.Contains(input, entity.input)) {
				return fail("主排之前存在额外取料臂")
			}
		}
	}
	return true, nil
}
