package build

// 文件职责：按规范满载份额优先构造可重复的双原料直递单元。

import (
	"context"
	"math"
	"slices"

	"DysonSphereBox/utils/exact"
)

type refineryMallKey struct{}

func refineryMallMode(ctx context.Context) bool {
	v, _ := ctx.Value(refineryMallKey{}).(bool)
	return v
}

// refineryMallEligible 检查多目标图中是否有两种独立的制造件汇入同一满载制造组。
func refineryMallEligible(input *PreparedInput) bool {
	r := input.request
	if r.Mode != 3 || len(r.Plan.Targets) != 2 || r.Plan.MachineCount < 25 || !mallCellsEligible(input) {
		return false
	}
	nodes := map[string]int{}
	for _, n := range input.graph.Nodes {
		if n.Kind == "production" {
			nodes[n.ID] = n.ProductionIndex
		}
	}
	incoming := map[int]map[int]bool{}
	for _, edge := range input.graph.Edges {
		a, knownA := nodes[edge.SourceNodeID]
		c, knownC := nodes[edge.TargetNodeID]
		if !knownA || !knownC || edge.FlowKind != "internal" {
			continue
		}
		from, to := r.productions[a], r.productions[c]
		if from.MachineType != 2 || to.MachineType != 2 || from.MachineCount != to.MachineCount || to.MachineCount < 2 {
			continue
		}
		if incoming[c] == nil {
			incoming[c] = map[int]bool{}
		}
		incoming[c][edge.ItemID] = true
		if len(incoming[c]) == 2 {
			return true
		}
	}
	return false
}
func (b *builder) refineryMallFanIns(ctx context.Context, plan periodicPlan, used []bool) ([]mallTile, error) {
	incoming := map[int][]machineDirectWire{}
	for _, w := range plan.wires {
		incoming[w.to] = append(incoming[w.to], w)
	}
	var result []mallTile
	for sink, consumer := range plan.facts.rows {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		wires := incoming[sink]
		if used[sink] || consumer.info.MachineType != 2 || len(consumer.recipe.Items) != 2 || len(wires) != 2 {
			continue
		}
		ids := []int{sink}
		seen := map[int]bool{}
		for _, w := range wires {
			route := w.route
			source := route.from
			gross := consumer.info.facts.ConfiguredGrossInputs[route.edge.ItemID]
			// 毛流来自原规范生产组，需要折算到一台机器。
			if owner := consumer.owner; owner >= 0 {
				count := 0
				for _, row := range plan.facts.rows {
					if row.owner == owner {
						count++
					}
				}
				gross = exact.MustQuo(gross, exact.Int(int64(count)))
			}
			if used[w.from] || source.info.MachineType != 2 || len(source.outputs) != 1 ||
				seen[route.edge.ItemID] || !exact.Equal(route.rate, gross) {
				break
			}
			seen[route.edge.ItemID] = true
			ids = append(ids, w.from)
		}
		if len(ids) != 3 || ids[1] == ids[2] {
			continue
		}
		var upstream []int
		if refineryMallMode(ctx) {
			for _, row := range ids[1:] {
				for _, w := range incoming[row] {
					if !used[w.from] && w.route.from.info.MachineType == 1 && len(w.route.from.outputs) == 1 {
						upstream = append(upstream, w.from)
					}
				}
				if len(upstream) > 0 {
					break
				}
			}
		}
		var tile mallTile
		var err error
		for count := min(2, len(upstream)); count >= 0; count-- {
			trial := append(slices.Clone(ids), upstream[:count]...)
			tile, err = b.buildRefineryFanIn(ctx, plan, trial)
			if err == nil {
				ids = trial
				break
			}
		}
		if err != nil {
			continue
		}
		for _, i := range ids {
			used[i] = true
		}
		result = append(result, tile)
	}
	return result, nil
}

func (b *builder) buildRefineryFanIn(ctx context.Context, plan periodicPlan, ids []int) (mallTile, error) {
	local, original := mallLocalPlan(plan, ids)
	short := context.WithValue(ctx, periodicShortReachKey{}, .76)
	layouts := searchMachineDirectLayouts(short, local.facts.prototypes, local.wires, b.setting)
	var best periodicTile
	score := math.Inf(1)
	for _, pose := range layouts[:min(18, len(layouts))] {
		for _, proposal := range b.refineryFanInSeams(local, pose) {
			work := *b
			work.generationCtx = context.WithValue(ctx, machineDirectPackingKey{}, machineDirectPacking{
				seams: proposal.offsets, envelope: [4]int{-32, -32, 32, 32},
			})
			for _, reverse := range []bool{false, true} {
				tile, err := work.buildPeriodicTile(ctx, proposal.plan, proposal.layout, reverse, false)
				if err != nil {
					continue
				}
				value := periodicEnvelope(tile.entities) + 2*float64(len(tile.entities))
				if value < score {
					best, score = tile, value
				}
			}
		}
	}
	if best.entities == nil {
		return mallTile{}, mallUnsupported("双原料末级没有真实直递槽")
	}
	return mallTile{best, original}, nil
}

type refineryFanInPose struct {
	plan    periodicPlan
	layout  machineDirectLayout
	offsets machineDirectSeamOffsets
}

// refineryFanInSeams 复用四分之一格缩缝与原型盒，满足 Mk.I 高流口必须一跨度的几何。
func (b *builder) refineryFanInSeams(plan periodicPlan, geometry machineDirectLayout) []refineryFanInPose {
	var slots [machineDirectMaxRows][3]int
	for i, p := range geometry.poses {
		slots[i] = [3]int{p.x, p.y, p.yaw}
	}
	var result []refineryFanInPose
	for _, x := range machineDirectSeamAxis(slots, len(plan.facts.rows), 0) {
		for _, y := range machineDirectSeamAxis(slots, len(plan.facts.rows), 1) {
			proposal := refineryFanInPose{plan: plan, layout: geometry}
			proposal.plan.facts.prototypes = slices.Clone(plan.facts.prototypes)
			ok := true
			for i, p := range geometry.poses[:len(plan.facts.rows)] {
				dx, dy := int(math.Round(float64(x[i])/4)), int(math.Round(float64(y[i])/4))
				proposal.offsets[i] = machineDirectOffset{x[i] - int8(dx*4), y[i] - int8(dy*4)}
				proposal.layout.poses[i].x, proposal.layout.poses[i].y = p.x+dx, p.y+dy
				proposal.plan.facts.prototypes[i] = offsetMachineDirectPrototype(plan.facts.prototypes[i], proposal.offsets[i])
			}
			for i, p := range proposal.layout.poses[:len(plan.facts.rows)] {
				if machineDirectClash(proposal.plan.facts.prototypes, proposal.layout.poses, i, p) {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			machineDirectMatchWithMinimum(&proposal.layout, proposal.plan.facts.prototypes, plan.wires, b.setting, .76)
			if proposal.layout.direct == len(plan.wires) {
				result = append(result, proposal)
			}
		}
	}
	return result
}

// refineryMallReserveFurnaceShares 将可等量交付的上游炉一对一领给同一规范消费边，剩余全部重分到实体带。
func refineryMallReserveFurnaceShares(plan periodicPlan) periodicPlan {
	type pair struct {
		from, to int
		id       string
	}
	type order struct {
		example *transportRoute
		routes  []*transportRoute
	}
	edges := map[pair]*order{}
	residualFeeders := map[*transportRow]bool{}
	var keys []pair
	for _, r := range plan.routes {
		if r.from == nil || r.to == nil || r.from.info.MachineType != 1 || r.to.info.MachineType != 2 || len(r.to.recipe.Items) != 1 {
			continue
		}
		k := pair{r.from.owner, r.to.owner, r.edge.ID}
		if edges[k] == nil {
			edges[k] = &order{example: r}
			keys = append(keys, k)
		}
		edges[k].routes = append(edges[k].routes, r)
	}
	for _, key := range keys {
		group := edges[key]
		supply, demand := []*transportRow{}, []*transportRow{}
		for _, row := range plan.facts.rows {
			if row.owner == key.from {
				supply = append(supply, row)
			}
			if row.owner == key.to {
				demand = append(demand, row)
			}
		}
		if len(demand) < 2 || len(supply) < 2*len(demand) || len(supply) > 3*len(demand) {
			continue
		}
		item := group.example.edge.ItemID
		available, needed := map[*transportRow]materialRate{}, map[*transportRow]materialRate{}
		for _, r := range group.routes {
			available[r.from] = exact.Add(available[r.from], r.rate)
			needed[r.to] = exact.Add(needed[r.to], r.rate)
		}
		sortable := slices.Clone(supply)
		slices.SortStableFunc(sortable, func(a, c *transportRow) int {
			if exact.Cmp(available[a], available[c]) > 0 {
				return -1
			}
			if exact.Cmp(available[a], available[c]) < 0 {
				return 1
			}
			return 0
		})
		var replacement []*transportRoute
		appendPart := func(a, c *transportRow, rate materialRate) {
			replacement = append(replacement, &transportRoute{edge: group.example.edge, inputRole: recipeInputRole, from: a, to: c, rate: rate})
			available[a] = exact.Sub(available[a], rate)
			needed[c] = exact.Sub(needed[c], rate)
		}
		valid := true
		paired := min(2, (len(sortable)-1)/len(demand))
		for i, c := range demand {
			for _, a := range sortable[i*paired : i*paired+paired] {
				amount := available[a]
				if exact.Sign(amount) <= 0 || exact.Cmp(amount, needed[c]) > 0 || !exact.Equal(amount, a.info.netOutputs[item]) {
					valid = false
					break
				}
				appendPart(a, c, amount)
			}
		}
		if !valid {
			continue
		}
		for _, c := range demand {
			for _, a := range sortable {
				rate := exact.Min(available[a], needed[c])
				if exact.IsPositive(rate) {
					appendPart(a, c, rate)
				}
			}
			if exact.IsPositive(needed[c]) {
				valid = false
				break
			}
		}
		if !valid {
			continue
		}
		plan.routes = slices.DeleteFunc(plan.routes, func(r *transportRoute) bool { return slices.Contains(group.routes, r) })
		plan.routes = append(plan.routes, replacement...)
		// 同一补量炉同时供应多条直递链时，下游取料次序会让它短时按额定运行。
		// 其原料机口需承受整机毛流，规范边仍登记原计划份额。
		branches := map[*transportRow]int{}
		for _, r := range replacement {
			branches[r.from]++
		}
		for row, n := range branches {
			if n > 1 {
				residualFeeders[row] = true
			}
		}
	}
	plan.wires = nil
	for _, row := range plan.facts.rows {
		row.outputs = nil
	}
	for _, r := range plan.routes {
		if r.from == nil && residualFeeders[r.to] && r.edge.FlowKind == "external-input" {
			row := r.to
			planned := row.info.netInputs[r.edge.ItemID]
			owners := 0
			for _, peer := range plan.facts.rows {
				if peer.owner == row.owner {
					owners++
				}
			}
			if exact.IsPositive(planned) && owners > 0 && row.info.Capacity != nil {
				full := exact.MustQuo(row.info.facts.ConfiguredGrossInputs[r.edge.ItemID], exact.Int(int64(owners)))
				r.residualFeedCapacity = exact.MustQuo(exact.Mul(r.rate, full), planned)
			}
		}
		if r.from != nil {
			r.from.outputs = append(r.from.outputs, r)
		}
		if r.from != nil && r.to != nil {
			plan.wires = append(plan.wires, machineDirectWire{plan.facts.names[r.from], plan.facts.names[r.to], r})
		}
	}
	return plan
}

func (b *builder) refineryMallSpecialTiles(ctx context.Context, plan periodicPlan, groups [][]int) ([]mallTile, [][]int, error) {
	var finals []int
	for _, g := range groups {
		for _, i := range g {
			row := plan.facts.rows[i]
			if slices.ContainsFunc(row.outputs, func(r *transportRoute) bool { return r.edge.FlowKind == "target-output" }) {
				finals = append(finals, i)
			}
		}
	}
	if len(finals) != 2 {
		return nil, groups, nil
	}
	tile, err := b.buildRefineryMallFinalPair(ctx, plan, finals)
	if err != nil {
		return nil, groups, nil
	}
	var reduced [][]int
	for _, g := range groups {
		remaining := slices.DeleteFunc(slices.Clone(g), func(i int) bool { return slices.Contains(finals, i) })
		if len(remaining) > 0 {
			reduced = append(reduced, remaining)
		}
	}
	return []mallTile{tile}, reduced, nil
}
