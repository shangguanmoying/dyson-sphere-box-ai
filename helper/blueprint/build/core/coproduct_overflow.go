package build

import (
	"context"
	"fmt"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// 文件职责：给竞争联产品的机排增加余料直通，把带尾接到有相同来料的另一工序。
// 两端均须保有独立取料和相同喷涂条件，辅助连接不增加规范净需求。
const coproductOverflowKind = "coproduct-material-overflow"

type coproductOverflowPlan struct{ item, supplier, donor, receiver int }

// coproductOverflowPlans 寻找联产物竞争者与联产消费行上游共用的有限物料。
func coproductOverflowPlans(graph *quant.FlowGraph, supply *coproductSupply) []coproductOverflowPlan {
	if supply == nil {
		return nil
	}
	owners := map[string]int{}
	for _, n := range graph.Nodes {
		if n.Kind == "production" {
			owners[n.ID] = n.ProductionIndex
		}
	}
	sources := map[coproductPort][]int{}
	destinations := map[coproductPort][]int{}
	feeds := map[[2]int]bool{}
	for _, edge := range graph.Edges {
		to, ok := owners[edge.TargetNodeID]
		if !ok {
			continue
		}
		from, internal := owners[edge.SourceNodeID]
		if !internal {
			from = -1
		}
		port := coproductPort{to, edge.ItemID}
		sources[port] = append(sources[port], from)
		if edge.FlowKind == "internal" && internal {
			feeds[[2]int{from, to}] = true
			out := coproductPort{from, edge.ItemID}
			destinations[out] = append(destinations[out], to)
		}
	}
	var plans []coproductOverflowPlan
	for drain := range supply.intakes {
		for _, source := range sources[drain] {
			if source < 0 {
				continue
			}
			for out, consumers := range destinations {
				if out.owner != source || out.item == drain.item || !slices.Contains(consumers, drain.owner) {
					continue
				}
				for _, donor := range consumers {
					if donor == drain.owner || feeds[[2]int{donor, drain.owner}] {
						continue
					}
					for intake, from := range sources {
						if intake.owner != donor || intake.item == out.item || intake.item == drain.item || len(from) != 1 || len(supply.cuts[from[0]]) == 0 {
							continue
						}
						for _, receiver := range destinations[coproductPort{from[0], intake.item}] {
							if receiver != donor && feeds[[2]int{receiver, drain.owner}] && len(sources[coproductPort{receiver, intake.item}]) == 1 {
								plans = append(plans, coproductOverflowPlan{intake.item, from[0], donor, receiver})
							}
						}
					}
				}
			}
		}
	}
	slices.SortFunc(plans, func(a, b coproductOverflowPlan) int {
		if a.item != b.item {
			return a.item - b.item
		}
		if a.donor != b.donor {
			return a.donor - b.donor
		}
		if a.receiver != b.receiver {
			return a.receiver - b.receiver
		}
		return a.supplier - b.supplier
	})
	return slices.Compact(plans)
}

// coproductOverflowRows 从原规范边核算两端的全部独立生产行，参与两路的同一行只计一次。
func (b *builder) coproductOverflowRows(p coproductOverflowPlan) (donor, receiver *transportRow, maximum materialRate) {
	network := b.denseMaterialNetworks
	if network == nil {
		return nil, nil, exact.Zero()
	}
	sources := map[*transportRow]bool{}
	for _, r := range network.canonical {
		if r.to == nil || r.edge.ItemID != p.item || r.to.owner != p.donor && r.to.owner != p.receiver {
			continue
		}
		_, shared := network.bindings[r]
		if shared || r.inputRole != recipeInputRole || r.priorityInput != nil || r.from == nil || r.from.owner != p.supplier || r.to.count != r.to.info.MachineCount {
			return nil, nil, exact.Zero()
		}
		if r.from.info.Capacity == nil || len(r.from.recipe.Results) != 1 || r.from.recipe.Results[0] != p.item || r.from.info.MachineCount <= 0 {
			return nil, nil, exact.Zero()
		}
		if !sources[r.from] {
			full := r.from.info.facts.ConfiguredGrossOutputs[p.item]
			maximum = exact.Add(maximum, exact.MustQuo(exact.Mul(full, exact.Int(int64(r.from.count))), exact.Int(int64(r.from.info.MachineCount))))
			sources[r.from] = true
		}
		if r.to.owner == p.donor {
			donor = r.to
		} else {
			receiver = r.to
		}
	}
	if donor == nil || receiver == nil || donor.line == nil || receiver.line == nil || donor.info.IncreasePoints != receiver.info.IncreasePoints || productionSprayItem(donor.info) != productionSprayItem(receiver.info) || !exact.IsPositive(maximum) || exact.Cmp(maximum, b.logistics.beltCapacity) > 0 {
		return nil, nil, exact.Zero()
	}
	return donor, receiver, maximum
}

func coproductSpillEndpoints(donor, receiver *transportRow, item int) (tail, entry *placed, err error) {
	i := denseMaterialInputIndex(donor, item)
	if i < 0 || i >= len(donor.line.inputs) {
		return nil, nil, nil
	}
	track, err := denseOrderedMaterialTrack(donor.line.inputs[i])
	if err != nil || len(track) < 2 {
		return nil, nil, err
	}
	return track[len(track)-1], receiver.inputEndpoint(item, recipeInputRole), nil
}

// prepareCoproductOverflow 只占用最后一个真实取料点之后尚未使用的出口，新增带随全厂共同寻路。
func (b *builder) prepareCoproductOverflow(ctx context.Context, routes []*transportRoute) ([]*transportRoute, error) {
	supply := currentCoproductSupply(ctx)
	if supply == nil || !supply.overflow {
		return routes, nil
	}
	required := 1
	if compactProcessActive(ctx) {
		if len(supply.spills) != 2 || !b.compactSpillPairFits(supply.spills[0], supply.spills[1]) {
			return nil, terminalShareError("余料带尾与接收轨配置不能形成两路真实回供")
		}
		required = 2
	}
	for _, p := range supply.spills {
		donor, receiver, maximum := b.coproductOverflowRows(p)
		if donor == nil {
			continue
		}
		tail, entry, err := coproductSpillEndpoints(donor, receiver, p.item)
		if err != nil {
			return nil, err
		}
		if tail == nil || entry == nil || tail == entry || tail.output != nil || slices.ContainsFunc(routes, func(r *transportRoute) bool { return r.transportSource() == tail }) {
			continue
		}
		r := &transportRoute{edge: quant.FlowEdge{ID: fmt.Sprintf("coproduct-spill:%d:%d:%d", p.item, p.donor, p.receiver), ItemID: p.item, FlowKind: coproductOverflowKind},
			from: donor, to: receiver, start: tail, end: entry, path: []*placed{tail}, rate: maximum, inputRole: recipeInputRole}
		b.denseMaterialNetworks.joins = append(b.denseMaterialNetworks.joins, r)
		routes = append(routes, r)
		required--
		if required == 0 {
			return routes, nil
		}
	}
	return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "联产余料缺少独占带尾或有余量的同源接收口"}
}

// validateCoproductOverflow 在冻结的几何及物料关系上复查全部实体和两口的配置带宽。
func (b *builder) validateCoproductOverflow(indices map[*placed]int) error {
	if b.denseMaterialNetworks == nil {
		return nil
	}
	var spills []coproductOverflowPlan
	for _, r := range b.denseMaterialNetworks.joins {
		if r.edge.FlowKind != coproductOverflowKind {
			continue
		}
		fail := func(reason string) error { return transportAllocationError(r.edge, r.rate, reason) }
		if r.from == nil || r.to == nil || r.from.owner == r.to.owner {
			return fail("余料带缺少独立的供需行")
		}
		owner := -1
		for _, part := range b.denseMaterialNetworks.canonical {
			if part.to == r.from && part.edge.ItemID == r.edge.ItemID && part.from != nil {
				owner = part.from.owner
				break
			}
		}
		plan := coproductOverflowPlan{r.edge.ItemID, owner, r.from.owner, r.to.owner}
		spills = append(spills, plan)
		donor, receiver, maximum := b.coproductOverflowRows(plan)
		if donor != r.from || receiver != r.to || !exact.Equal(maximum, r.rate) {
			return fail("余料带的上游身份或配置满负荷不一致")
		}
		tail, entry, err := coproductSpillEndpoints(donor, receiver, r.edge.ItemID)
		if err != nil {
			return err
		}
		if r.start != tail || r.end != entry || len(r.path) < 2 || r.path[0] != tail || r.path[len(r.path)-1] != entry {
			return fail("余料带没有由最后取料端接到接收行原料入口")
		}
		if err = validateBusFabricChain(r.path, indices); err != nil {
			return err
		}
		for _, p := range r.path {
			if int(p.record.ItemID) != 2000+b.setting.BeltLv {
				return fail("余料带改变了物料带等级")
			}
		}
	}
	if len(spills) > 1 && (len(spills) != 2 || !b.compactSpillPairFits(spills[0], spills[1])) {
		return terminalShareError("余料接收轨的实际源并集与配置余量不一致")
	}
	return nil
}
