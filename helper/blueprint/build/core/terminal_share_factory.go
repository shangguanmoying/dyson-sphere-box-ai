package build

// 文件职责：在共享原料竞争的终端工厂内，用实体分流门履行相互关联的三项用量。
// 输入来自完成配平的机器行，公共装配、供电、喷涂与最终物料核验继续处理这三条规范边。

import (
	"context"
	"fmt"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

type terminalShareFactory struct {
	unit   *terminalShareGate
	feed   *transportRoute
	leaves [3]*transportRoute
}

type terminalShareTarget struct {
	owner int
	rate  materialRate
}

// terminalShareConsumers 从规范图识别两种最终成品和其中一种成品的前置设备共同消耗的零件。
// 只有三份净流恰好匹配实体门的额定比例才参与公开试排。
func terminalShareConsumers(graph *quant.FlowGraph) map[coproductPort][3]int {
	if graph == nil {
		return nil
	}
	owners := map[string]int{}
	for _, n := range graph.Nodes {
		if n.Kind == "production" {
			owners[n.ID] = n.ProductionIndex
		}
	}
	final := map[int]bool{}
	feeds := map[[2]int]bool{}
	ports := map[coproductPort][]terminalShareTarget{}
	for _, e := range graph.Edges {
		src, ok := owners[e.SourceNodeID]
		if !ok {
			continue
		}
		if e.FlowKind == "target-output" {
			final[src] = true
		}
		to, exists := owners[e.TargetNodeID]
		if e.FlowKind == "internal" && exists {
			feeds[[2]int{src, to}] = true
			key := coproductPort{src, e.ItemID}
			ports[key] = append(ports[key], terminalShareTarget{to, edgeAmount(e)})
		}
	}
	for e := range feeds {
		delete(final, e[0])
	}
	if len(final) < 2 {
		return nil
	}
	candidates := map[coproductPort][3]int{}
	for port, parts := range ports {
		if len(parts) != 3 {
			continue
		}
		var finalCount, other int
		sum := exact.Zero()
		for _, p := range parts {
			if final[p.owner] {
				finalCount++
			} else {
				other = p.owner
			}
			sum = exact.Add(sum, p.rate)
		}
		if finalCount != 2 || !exact.IsPositive(sum) {
			continue
		}
		slices.SortFunc(parts, func(a, c terminalShareTarget) int {
			if exact.Cmp(a.rate, c.rate) < 0 {
				return -1
			}
			if exact.Cmp(a.rate, c.rate) > 0 {
				return 1
			}
			return 0
		})
		var ordered [3]int
		valid := true
		depends := false
		for i, w := range [...]int{3, 5, 6} {
			p := parts[i]
			ordered[i] = p.owner
			valid = valid && exact.Equal(exact.MustQuo(exact.Mul(exact.Int(14), p.rate), sum), exact.Int(int64(w)))
			depends = depends || final[p.owner] && feeds[[2]int{other, p.owner}]
		}
		if valid && depends && ordered[0] != ordered[1] && ordered[1] != ordered[2] && ordered[0] != ordered[2] {
			candidates[port] = ordered
		}
	}
	return candidates
}

func terminalShareError(message string) error {
	return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "终端共用原料：" + message}
}

func standaloneTerminalShareNetwork(p *denseMaterialNetworkPlan) bool {
	if len(p.bindings) != 0 || len(p.members) != 0 || len(p.joins) == 0 || len(p.physical) != len(p.canonical) {
		return false
	}
	physical := make(map[*transportRoute]bool, len(p.physical))
	for _, r := range p.physical {
		if physical[r] || r == nil {
			return false
		}
		physical[r] = true
	}
	saw := false
	for _, r := range p.canonical {
		if !physical[r] {
			return false
		}
		delete(physical, r)
		if r.from != nil && r.from.terminalShare != nil {
			g := r.from.terminalShare
			if g.unit == nil || !slices.Contains(g.leaves[:], r) || !slices.Contains(p.joins, g.feed) {
				return false
			}
			saw = true
		}
	}
	return saw
}

func (c *finalizationCloner) cloneTerminalShareFactory(v terminalShareFactory) terminalShareFactory {
	v.unit = copyFinalizationPointer(c, v.unit, c.cloneTerminalShareGate)
	v.feed = copyFinalizationPointer(c, v.feed, c.buildTransportRoute)
	for i, r := range v.leaves {
		v.leaves[i] = copyFinalizationPointer(c, r, c.buildTransportRoute)
	}
	return v
}

// markTerminalShares 只在两种终端成品及其独占上游共用同种零件时匹配真实三口比例。
func (b *builder) markTerminalShares(ctx context.Context, rows []*transportRow) error {
	s := currentCoproductSupply(ctx)
	if s == nil || len(s.terminalConsumers) == 0 {
		return nil
	}
	feeds := map[[2]int]bool{}
	for _, r := range b.transportRoutes {
		if r.from == nil {
			continue
		}
		if r.to != nil && r.edge.FlowKind == "internal" {
			feeds[[2]int{r.from.owner, r.to.owner}] = true
		}
	}
	n := 0
	for _, row := range rows {
		if len(row.outputs) != 3 || row.info.MachineCount != row.count || len(row.recipe.Results) != 1 || recipeHasMachineRecycle(row.recipe) || row.info.Capacity == nil {
			continue
		}
		consumers, ok := s.terminalConsumers[coproductPort{row.owner, row.recipe.Results[0]}]
		if !ok {
			continue
		}
		var leaf [3]*transportRoute
		for _, r := range row.outputs {
			if r.from != row || r.to == nil || r.edge.FlowKind != "internal" || r.inputRole != recipeInputRole || r.edge.ItemID != row.recipe.Results[0] || r.to.count != r.to.info.MachineCount || !exact.IsPositive(r.rate) {
				continue
			}
			for i, owner := range consumers {
				if r.to.owner == owner {
					leaf[i] = r
				}
			}
		}
		if leaf[0] == nil || leaf[1] == nil || leaf[2] == nil {
			continue
		}
		full := row.info.facts.ConfiguredGrossOutputs[row.recipe.Results[0]]
		if !exact.IsPositive(full) || exact.Cmp(exact.MustQuo(exact.Mul(full, exact.Int(9)), exact.Int(7)), b.logistics.beltCapacity) > 0 {
			continue
		}
		row.terminalShare = &terminalShareFactory{leaves: leaf}
		n++
		// 上游制造组的主要出货接在侧取之后；占多数的同物品份额免去带间搬运。
		for _, source := range rows {
			if len(source.outputs) < 2 || len(source.recipe.Results) != 1 || source.info.MachineType != 2 || source.count != source.info.MachineCount || recipeHasMachineRecycle(source.recipe) {
				continue
			}
			item := source.recipe.Results[0]
			sum := exact.Zero()
			var largest *transportRoute
			owners := map[int]bool{}
			for _, r := range source.outputs {
				if r.to == nil || r.edge.FlowKind != "internal" || r.edge.ItemID != item || r.inputRole != recipeInputRole {
					sum = exact.Zero()
					break
				}
				owners[r.to.owner] = true
				sum = exact.Add(sum, r.rate)
				if largest == nil || exact.Cmp(r.rate, largest.rate) > 0 {
					largest = r
				}
			}
			if len(owners) >= 2 && exact.IsPositive(sum) && exact.Cmp(largest.rate, exact.MustQuo(exact.Mul(sum, exact.Int(2)), exact.Int(3))) > 0 && exact.Cmp(largest.rate, exact.Mul(b.logistics.beltCapacity, exact.Frac(2, 5))) >= 0 && feeds[[2]int{largest.to.owner, row.owner}] {
				source.terminalTrunk = largest
			}
		}
	}
	if n == 0 {
		return terminalShareError("没有满足实际三路比例的终端共用原料")
	}
	return nil
}

// arrangeTerminalTrunk 固定选中份额为末路，保证还原规范路线后也能逐一核验前置侧取锚点。
func (b *builder) arrangeTerminalTrunk(row *transportRow) error {
	if row.terminalTrunk == nil {
		return nil
	}
	i := slices.Index(row.outputs, row.terminalTrunk)
	if i < 0 {
		return terminalShareError("主干份额被其它物料网络合并")
	}
	ordered := slices.Clone(row.outputs)
	copy(ordered[i:], ordered[i+1:])
	ordered[len(ordered)-1] = row.terminalTrunk
	row.outputs = ordered
	if plan := b.denseMaterialNetworks; plan != nil {
		plan.originalOutputs[row] = slices.Clone(ordered)
		plan.physicalOutputs[row] = slices.Clone(ordered)
	}
	return nil
}

func (b *builder) prepareTerminalShareFactories(ctx context.Context, rows []*transportRow, units []denseSpatialUnit) ([]denseSpatialUnit, error) {
	for _, row := range rows {
		g := row.terminalShare
		if g == nil {
			continue
		}
		if b.denseMaterialNetworks == nil {
			return nil, terminalShareError("三路终端供料缺少独立接线环境")
		}
		owner := b.owner
		b.owner = -1
		unit, err := b.buildTerminalShareGate(ctx)
		b.owner = owner
		if err != nil {
			return nil, err
		}
		item := row.recipe.Results[0]
		rail := row.line.outputForItem(item)
		if len(rail) == 0 || len(unit.inlet) < 2 {
			return nil, terminalShareError("三路终端供料缺少真实净出货或分流入口")
		}
		g.unit = unit
		ports := []denseStreetPort{{item: item, input: true, head: unit.inlet[0], inner: unit.inlet[1]}}
		var total materialRate
		for i, r := range g.leaves {
			out := unit.outlets[i]
			if len(out) < 2 || r.from != row || r.to == nil || len(r.directArms) > 0 || r.priorityInput != nil {
				return nil, terminalShareError("终端纯料支路发生端口冲突")
			}
			tail := out[len(out)-1]
			r.start = tail
			r.path = []*placed{tail}
			r.end = r.to.inputEndpoint(item, recipeInputRole)
			ports = append(ports, denseStreetPort{item: item, head: tail, inner: out[len(out)-2]})
			total = exact.Add(total, r.rate)
		}
		proxy := &transportRow{owner: -1, inputs: map[int]*placed{item: unit.inlet[0]}}
		g.feed = &transportRoute{edge: quant.FlowEdge{ID: fmt.Sprintf("terminal-share:%d:%d", row.owner, item), ItemID: item, FlowKind: "internal"}, from: row, to: proxy, start: rail[0], end: unit.inlet[0], path: []*placed{rail[0]}, inputRole: recipeInputRole, rate: total}
		b.denseMaterialNetworks.joins = append(b.denseMaterialNetworks.joins, g.feed)
		units = append(units, denseSpatialUnit{entities: unit.entities, ports: ports})
	}
	return units, nil
}

func (b *builder) checkTerminalShareRoute(r *transportRoute, indices map[*placed]int) error {
	row := r.from
	g := row.terminalShare
	pos := slices.Index(g.leaves[:], r)
	fail := func(reason string) error { return transportAllocationError(r.edge, r.rate, reason) }
	if pos < 0 || g.unit == nil || g.feed == nil || r.to == nil || r.end != r.to.inputEndpoint(r.edge.ItemID, recipeInputRole) || len(r.filters) > 0 {
		return fail("终端比例、实物取料口或纯物品用途失配")
	}
	if row.info.Capacity == nil || row.line == nil || r.edge.FlowKind != "internal" || r.inputRole != recipeInputRole || len(row.recipe.Results) != 1 || row.recipe.Results[0] != r.edge.ItemID {
		return fail("实际源排、净流边或用途已改变")
	}
	full := row.info.facts.ConfiguredGrossOutputs[r.edge.ItemID]
	if !exact.IsPositive(full) || len(g.unit.inlet) < 2 {
		return fail("缺少配置毛流或纯带入口")
	}
	rail := row.line.outputForItem(r.edge.ItemID)
	f := g.feed
	if len(rail) == 0 || f.from != row || f.start != rail[0] || f.end != g.unit.inlet[0] || len(f.path) < 2 || f.path[0] != f.start || f.path[len(f.path)-1] != f.end {
		return fail("真实共用出货带未到达比例门")
	}
	parts := [3]int{3, 5, 6}
	for i, l := range g.leaves {
		if l == nil || l.from != row || l.edge.ItemID != r.edge.ItemID || !exact.Equal(exact.MustQuo(exact.Mul(exact.Int(14), l.rate), exact.Int(int64(parts[i]))), f.rate) {
			return fail("终端规范份额不匹配")
		}
	}
	out := g.unit.outlets[pos]
	if len(out) < 2 || r.start != out[len(out)-1] || len(r.path) < 2 || r.path[0] != r.start || r.path[len(r.path)-1] != r.end {
		return fail("终端出货没有接到对应消费行")
	}
	if indices != nil {
		alive := make(map[*placed]bool, len(indices))
		for p := range indices {
			alive[p] = true
		}
		if err := b.validateTerminalShareGate(g.unit, alive, full); err != nil {
			return err
		}
		if err := validateBusFabricChain(f.path, indices); err != nil {
			return err
		}
		if err := validateBusFabricChain(r.path, indices); err != nil {
			return err
		}
		if err := b.checkTerminalShareFeed(row, f, rail); err != nil {
			return err
		}
	}
	return nil
}

// checkTerminalShareFeed 从机器出货臂重建独占来料，拒绝回带之前的额外汇入或侧取。
func (b *builder) checkTerminalShareFeed(row *transportRow, feed *transportRoute, rail []*placed) error {
	nodes := slices.Clone(rail)
	slices.Reverse(nodes)
	nodes = append(nodes, feed.path[1:len(feed.path)-1]...)
	previous := make(map[*placed]*placed, len(nodes))
	output := make(map[*placed]bool, len(rail))
	for _, node := range rail {
		output[node] = true
	}
	for i, node := range nodes {
		if node == nil || node.record.ItemID != int16(2000+b.setting.BeltLv) {
			return terminalShareError("根带等级不符")
		}
		if _, repeat := previous[node]; repeat {
			return terminalShareError("出货轨到分流入口途中形成回路")
		}
		if i == 0 {
			previous[node] = nil
			continue
		}
		if nodes[i-1].output != node {
			return terminalShareError("源排到实体入口之前的带链断开")
		}
		previous[node] = nodes[i-1]
	}
	machines := map[*placed]bool{}
	seen := map[*placed]bool{}
	for _, m := range row.line.machines {
		machines[m] = true
	}
	for _, p := range b.all {
		allowed, enters := previous[p.output]
		if enters && p != allowed {
			if !output[p.output] || !machines[p.input] || p.record.ItemID != int16(2010+b.setting.InserterLv) || p.record.FilterID != 0 && int(p.record.FilterID) != feed.edge.ItemID {
				return terminalShareError("共用出货带接入其它原料或无关机器")
			}
			seen[p.input] = true
		}
		if _, takes := previous[p.input]; takes && p.record.ItemID >= 2011 && p.record.ItemID <= 2014 {
			return terminalShareError("计划分流之前有其它取料臂")
		}
	}
	if len(seen) != len(machines) {
		return terminalShareError("有生产机器未接入独占供料带")
	}
	return nil
}

// terminalShareLaneEvidence 记录该份额能经过的物理门和带，回程向三份额共同回供。
func terminalShareLaneEvidence(g *terminalShareGate, index int) []*placed {
	root, half, third := g.gates[0], g.gates[1], g.gates[2]
	paths := [][]*placed{g.inlet, {root.gate, third.gate}, root.outputs[shareSouth], g.branches[1], third.input, third.outputs[shareSouth], third.outputs[shareWest], g.branches[3], g.branches[4], g.branches[5], g.outlets[index]}
	if index == 0 || index == 1 {
		paths = append(paths, root.outputs[shareEast], g.branches[0], half.input, []*placed{half.gate})
	}
	if index == 1 {
		paths = append(paths, third.outputs[shareEast], g.branches[2])
	}
	var result []*placed
	seen := map[*placed]bool{}
	for _, path := range paths {
		for _, p := range path {
			if !seen[p] {
				result = append(result, p)
				seen[p] = true
			}
		}
	}
	return result
}
