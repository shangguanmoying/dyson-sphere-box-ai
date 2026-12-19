package build

import (
	"context"
	"slices"

	"DysonSphereBox/utils/exact"
)

type coproductSupplyKey struct{}
type coproductPort struct{ owner, item int }

// coproductSupply 在有进口补料的联产工厂中，为相互依赖的行保留出货轨。
// 取料顺序和整机切点来自量化边，带、喷涂和优先门由公共装配与终检核验。
type coproductSupply struct {
	terminalConsumers map[coproductPort][3]int
	intakes           map[coproductPort]bool
	separate          map[int]bool
	cuts              map[int][]int
	overflow          bool
	spills            []coproductOverflowPlan
}

func currentCoproductSupply(ctx context.Context) *coproductSupply {
	if ctx == nil {
		return nil
	}
	p, _ := ctx.Value(coproductSupplyKey{}).(*coproductSupply)
	return p
}

// planCoproductSupply 找到向同一消费工序交付两种物料、其中一路还要接纳进口的联产源。
// 同物品的多个消费工序若争用满载生产行，则按累计规范份额划出整机和跨界尾数。
func planCoproductSupply(input *PreparedInput) *coproductSupply {
	owners := map[string]int{}
	for _, n := range input.graph.Nodes {
		if n.Kind == "production" {
			owners[n.ID] = n.ProductionIndex
		}
	}
	imports := map[coproductPort]bool{}
	type delivery struct {
		target int
		rate   materialRate
	}
	type connection struct{ source, target int }
	out := map[coproductPort][]delivery{}
	itemsByConnection := map[connection][]int{}
	for _, e := range input.graph.Edges {
		to, ok := owners[e.TargetNodeID]
		if !ok {
			continue
		}
		switch e.FlowKind {
		case "external-input":
			imports[coproductPort{to, e.ItemID}] = true
		case "internal":
			if src, ok := owners[e.SourceNodeID]; ok {
				from := coproductPort{src, e.ItemID}
				out[from] = append(out[from], delivery{to, edgeAmount(e)})
				if len(input.request.productions[src].Outputs) > 1 {
					pair := connection{src, to}
					itemsByConnection[pair] = append(itemsByConnection[pair], e.ItemID)
				}
			}
		}
	}
	plan := &coproductSupply{intakes: map[coproductPort]bool{}, separate: map[int]bool{}, cuts: map[int][]int{}}
	companion := map[coproductPort]map[int]bool{}
	for pair, items := range itemsByConnection {
		if len(items) < 2 {
			continue
		}
		for _, item := range items {
			intake := coproductPort{pair.target, item}
			if !imports[intake] {
				continue
			}
			for _, other := range items {
				if other == item {
					continue
				}
				plan.intakes[intake] = true
				key := coproductPort{pair.source, other}
				if companion[key] == nil {
					companion[key] = map[int]bool{}
				}
				companion[key][pair.target] = true
			}
		}
	}
	if len(plan.intakes) == 0 {
		return nil
	}
	for owner, p := range input.request.productions {
		if p.Capacity == nil || p.MachineCount < 3 {
			continue
		}
		for _, v := range p.Outputs {
			full := p.facts.ConfiguredGrossOutputs[v.ItemID]
			saturated := exact.IsPositive(full) && exact.Equal(full, itemAmount(v))
			if saturated || len(p.Outputs) > 1 {
				plan.separate[v.ItemID] = true
			}
			key := coproductPort{owner, v.ItemID}
			edges := out[key]
			if len(edges) < 2 || len(companion[key]) == 0 && !(saturated && len(edges) >= 3) {
				continue
			}
			slices.SortStableFunc(edges, func(a, b delivery) int {
				if companion[key][a.target] == companion[key][b.target] {
					return 0
				}
				if companion[key][a.target] {
					return -1
				}
				return 1
			})
			total := exact.Zero()
			for _, e := range edges {
				total = exact.Add(total, e.rate)
			}
			if !exact.IsPositive(total) || !exact.Equal(total, itemAmount(v)) {
				continue
			}
			prefix := exact.Zero()
			for _, e := range edges[:len(edges)-1] {
				prefix = exact.Add(prefix, e.rate)
				at := exact.MustQuo(exact.Mul(prefix, exact.Int(int64(p.MachineCount))), total)
				for _, cut := range []int{rateFloorCount(at), rateCeilCount(at)} {
					if cut > 0 && cut < p.MachineCount {
						plan.cuts[owner] = append(plan.cuts[owner], cut)
					}
				}
			}
		}
	}
	for owner, cuts := range plan.cuts {
		slices.Sort(cuts)
		plan.cuts[owner] = slices.Compact(cuts)
	}
	return plan
}

// splitRows 将切点落入现有机排，沿用原排长、机型和生产归属，重新创建各段的带口集合。
func (p *coproductSupply) splitRows(rows []*transportRow) []*transportRow {
	if p == nil || len(p.cuts) == 0 {
		return rows
	}
	seen := map[int]int{}
	result := make([]*transportRow, 0, len(rows))
	for _, row := range rows {
		start := seen[row.owner]
		end := start + row.count
		seen[row.owner] = end
		add := func(n int) {
			part := *row
			part.count = n
			part.inputs = map[int]*placed{}
			part.inputStubs = map[int][]*placed{}
			result = append(result, &part)
		}
		first := start
		for _, cut := range p.cuts[row.owner] {
			if cut > start && cut < end {
				add(cut - start)
				start = cut
			}
		}
		if start == first {
			result = append(result, row)
		} else {
			add(end - start)
		}
	}
	return result
}

// orderOutputs 将更依赖本行供料的取料口放在前方。其它物品以及同一物品的等价端口保留顺序。
// 先改实物出口序列，再交给侧取、裁尾和规范路线展开，避免局部摆位与后续核验使用不同顺序。
func (p *coproductSupply) orderOutputs(row *transportRow, networks *denseMaterialNetworkPlan) {
	if p == nil || len(row.outputs) < 2 {
		return
	}
	changed := false
	for _, item := range row.recipe.Results {
		if !p.separate[item] {
			continue
		}
		var slots []int
		var routes []*transportRoute
		for i, r := range row.outputs {
			if r.edge.ItemID == item {
				slots = append(slots, i)
				routes = append(routes, r)
			}
		}
		if len(routes) < 2 {
			continue
		}
		dependence := func(r *transportRoute) materialRate {
			// 物料网络的实物路线有时代表多行。分母取整组规范需求，避免把聚合份额误算成单行的用量。
			if networks != nil {
				if members := networks.members[r]; len(members) > 0 {
					if group := networks.bindings[members[0]].group; group != nil {
						var demand materialRate
						for _, rate := range group.planned {
							demand = exact.Add(demand, rate)
						}
						if exact.IsPositive(demand) {
							return exact.MustQuo(r.rate, demand)
						}
					}
				}
			}
			if r.to == nil || r.to.info.MachineCount < 1 {
				return exact.Zero()
			}
			need := exact.MustQuo(exact.Mul(r.to.info.netInputs[item], exact.Int(int64(r.to.count))), exact.Int(int64(r.to.info.MachineCount)))
			if !exact.IsPositive(need) {
				return exact.Zero()
			}
			return exact.MustQuo(r.rate, need)
		}
		slices.SortStableFunc(routes, func(a, b *transportRoute) int {
			if order := exact.Cmp(dependence(b), dependence(a)); order != 0 {
				return order
			}
			return exact.Cmp(a.rate, b.rate)
		})
		for i, slot := range slots {
			changed = changed || row.outputs[slot] != routes[i]
			row.outputs[slot] = routes[i]
		}
	}
	if changed && networks != nil {
		networks.physicalOutputs[row] = slices.Clone(row.outputs)
	}
}
