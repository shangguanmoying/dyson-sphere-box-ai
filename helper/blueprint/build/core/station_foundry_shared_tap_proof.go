package build

// 文件职责：从冻结实体复核同一带上的炉投料、装配取料与主排消费后的真实余份。
import (
	"slices"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

func (b *builder) proveFoundrySharedTaps(indices map[*placed]int) (map[*placed]materialRate, error) {
	rates := map[*placed]materialRate{}
	refs := map[*placed][]*placed{}
	if b.flowGraph == nil {
		return nil, quadrantError("共料轨缺少冻结规范图")
	}
	edges := make(map[string]quant.FlowEdge, len(b.flowGraph.Edges))
	owners := make(map[string]int, len(b.flowGraph.Nodes))
	for _, edge := range b.flowGraph.Edges {
		edges[edge.ID] = edge
	}
	for _, node := range b.flowGraph.Nodes {
		if node.Kind == "production" {
			owners[node.ID] = node.ProductionIndex
		}
	}
	proved := map[*transportRoute]bool{}
	for _, p := range b.all {
		if p.input != nil {
			refs[p.input] = append(refs[p.input], p)
		}
		if p.output != nil {
			refs[p.output] = append(refs[p.output], p)
		}
	}
	for _, main := range b.transportRoutes {
		if !main.foundryTap || !main.localCofeed {
			continue
		}
		fail := func(reason string) (map[*placed]materialRate, error) {
			return nil, transportAllocationError(main.edge, main.rate, "地面共料轨："+reason)
		}
		sourceOwner, sourceOK := owners[main.edge.SourceNodeID]
		targetOwner, targetOK := owners[main.edge.TargetNodeID]
		if main.to == nil || main.from == nil || !quant.EqualFlowEdge(edges[main.edge.ID], main.edge) ||
			!sourceOK || !targetOK || sourceOwner != main.from.owner || targetOwner != main.to.owner {
			return fail("没有完整规范投取边")
		}
		primary, overflow := foundryConsumptionOverflow(main.from, main.to.owner)
		if primary != main || !overflow.foundryTap || !overflow.foundryOverflow {
			return fail("失去匹配的配置满配主排和净余量份额")
		}
		band, err := b.traceFoundrySharedTap(main, overflow, indices, refs)
		if err != nil {
			return nil, err
		}
		proved[main], proved[overflow] = true, true
		for node, rate := range band {
			if _, exists := rates[node]; exists {
				return fail("两条不同规范实体带占用同一投取锚点")
			}
			rates[node] = rate
		}
		for _, other := range b.transportRoutes {
			if other == main || other == overflow {
				continue
			}
			for _, nodes := range [][]*placed{other.path, other.sharedPath, other.filters} {
				for _, node := range nodes {
					if _, exists := band[node]; exists {
						return fail("另一条路线接到独占投取带")
					}
				}
			}
		}
	}
	for _, r := range b.transportRoutes {
		if !r.foundryTap {
			continue
		}
		if !proved[r] {
			return nil, transportAllocationError(r.edge, r.rate, "共料轨份额没有对应的冻结实体证明")
		}
	}
	return rates, nil
}

func (b *builder) traceFoundrySharedTap(main, overflow *transportRoute, indices map[*placed]int, refs map[*placed][]*placed) (map[*placed]materialRate, error) {
	fail := func(reason string) (map[*placed]materialRate, error) {
		return nil, transportAllocationError(main.edge, main.rate, "地面共料轨："+reason)
	}
	path := main.path
	if len(path) < 2 || main.start != path[0] || main.end != path[len(path)-1] ||
		main.boundary != nil || main.routingEntry != nil || overflow.boundary != nil || overflow.start != main.start ||
		overflow.routingEntry != main.end || overflow.localCofeed ||
		len(main.filters)+len(main.sharedPath)+len(overflow.filters)+len(overflow.sharedPath) != 0 ||
		len(overflow.path) <= len(path) || !slices.Equal(path, overflow.path[:len(path)]) ||
		main.end.output != overflow.path[len(path)] || overflow.path[len(overflow.path)-1] != overflow.end {
		return fail("无独占真实带、余量从中段分出或末端未接续")
	}
	from, to := main.from.line, main.to.line
	input := slices.Index(main.to.recipe.Items, main.edge.ItemID)
	if from == nil || to == nil || input < 0 || input >= len(to.inputs) || !slices.Equal(to.inputs[input], path) {
		return fail("主装配料端不是同一根带")
	}
	output := slices.Clone(from.outputForItem(main.edge.ItemID))
	slices.Reverse(output)
	if !slices.Equal(path, output) {
		return fail("炉列出货没有经过同一根带")
	}
	feed := exact.MustQuo(exact.Add(main.rate, overflow.rate), exact.Int(int64(main.from.count)))
	want, contacts := map[*placed]materialRate{}, map[*placed]int{}
	for _, side := range []struct {
		row  *transportRow
		rate materialRate
	}{{main.from, feed}, {main.to, exact.MustQuo(exact.Neg(main.rate), exact.Int(int64(main.to.count)))}} {
		if len(side.row.line.machines) != side.row.count {
			return fail("真实设备数与计划不符")
		}
		if err := validateLineMachineInserters(side.row.line, b.setting); err != nil {
			return nil, err
		}
		for _, m := range side.row.line.machines {
			if _, ok := indices[m]; !ok || exact.Sign(want[m]) != 0 || m.owner != side.row.owner ||
				int(m.record.ItemID) != side.row.info.MachineID || int(m.record.RecipeID) != side.row.recipe.ID {
				return fail("信号未落在规范生产行的真实设备上")
			}
			want[m] = side.rate
		}
	}
	load, taken := exact.Zero(), exact.Zero()
	puts := 0
	rates := make(map[*placed]materialRate, len(path))
	for i, node := range path {
		next := overflow.path[len(path)]
		if i+1 < len(path) {
			next = path[i+1]
		}
		if _, ok := indices[node]; !ok || node.record.ItemID != int16(2000+b.setting.BeltLv) || node.a.z != 0 ||
			node.input != nil || node.output != next {
			return fail("实物带链断开、被反向、被升高或有多余入口")
		}
		if _, exists := rates[node]; exists {
			return fail("真实路径有回路")
		}
		offer, take := exact.Zero(), exact.Zero()
		newPuts := 0
		for _, ref := range refs[node] {
			if i > 0 && ref == path[i-1] {
				continue
			}
			if ref.record.ItemID != int16(2010+b.setting.InserterLv) || ref.record.FilterID != 0 && int(ref.record.FilterID) != main.edge.ItemID {
				return fail("存在未声明入口、出口或错误物品分拣臂")
			}
			switch {
			case ref.output == node && exact.IsPositive(want[ref.input]):
				offer = exact.Add(offer, want[ref.input])
				newPuts++
				contacts[ref.input]++
			case ref.input == node && exact.Sign(want[ref.output]) < 0:
				take = exact.Sub(take, want[ref.output])
				contacts[ref.output]++
			default:
				return fail("非规范生产行或方向错误的分拣臂")
			}
		}
		rates[node] = exact.Add(load, offer)
		if exact.Cmp(take, load) > 0 || exact.Cmp(exact.Add(load, offer), b.logistics.beltCapacity) > 0 {
			return fail("逐段满载欠供或超真实带速")
		}
		taken = exact.Add(taken, take)
		if exact.IsPositive(take) && puts < sharedFoundryRequiredPuts(main.from.count, taken, feed) {
			return fail("取料点之前没有保留已实测的投料余量")
		}
		load = exact.Add(load, exact.Sub(offer, take))
		puts += newPuts
	}
	if !exact.Equal(load, overflow.rate) || len(contacts) != len(want) {
		return fail("主排消费与尾端余量不守恒")
	}
	for _, n := range contacts {
		if n != 1 {
			return fail("机器被重复计入沿带份额")
		}
	}
	return rates, nil
}
