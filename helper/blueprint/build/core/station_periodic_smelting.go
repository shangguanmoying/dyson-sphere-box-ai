package build

// 文件职责：用普通容量排的短塔口几何拼装可接合的单进单出熔炼组件。

import (
	"context"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

type periodicSmelterBanks struct {
	owner           int
	itemIn, itemOut int
	banks           [][]stationBankRow
}

func (b *builder) periodicSmelterLayouts(input *PreparedInput, scope periodicJoinScope) ([]periodicSmelterBanks, error) {
	var groups []periodicSmelterBanks
	nodeIDs := map[int]string{}
	for _, node := range b.flowGraph.Nodes {
		if node.Kind == "production" {
			nodeIDs[node.ProductionIndex] = node.ID
		}
	}
	capacity := b.logistics.beltCapacity
	for _, owner := range b.flowGraph.ProductionOrder {
		p := input.request.productions[owner]
		if scope.owners[owner] || p.MachineType != 1 {
			continue
		}
		recipe, err := datasetRecipeForProduction(input.dataset, p)
		if err != nil {
			return nil, err
		}
		if len(recipe.Items) != 1 || len(recipe.Results) != 1 || !densePairRecipe(p, recipe) || !densePairPortsSupported(p, recipe, b.setting) || p.MachineCount < 2 {
			continue
		}
		itemIn, itemOut := recipe.Items[0], recipe.Results[0]
		fullIn := p.facts.ConfiguredGrossInputs[itemIn]
		fullOut := p.facts.ConfiguredGrossOutputs[itemOut]
		if !exact.IsPositive(fullIn) || !exact.IsPositive(fullOut) {
			continue
		}
		limit := min(p.MachineCount, b.setting.MaxMachineInALine, rateFloorCount(exact.MustQuo(exact.Mul(capacity, exact.Int(int64(p.MachineCount))), exact.Max(fullIn, fullOut))))
		if limit < 1 {
			continue
		}
		count := max(2, (p.MachineCount+limit-1)/limit)
		if count > 4 {
			continue
		}
		var inEdge, outEdge quant.FlowEdge
		for _, edge := range b.flowGraph.Edges {
			if edge.TargetNodeID == nodeIDs[owner] && edge.ItemID == itemIn {
				inEdge = edge
			}
			if edge.SourceNodeID == nodeIDs[owner] && edge.ItemID == itemOut {
				outEdge = edge
			}
		}
		if inEdge.ID == "" || outEdge.ID == "" {
			continue
		}
		banks := []stationBankRow{}
		for i := range count {
			n := p.MachineCount / count
			if i < p.MachineCount%count {
				n++
			}
			fraction := exact.Frac(int64(n), int64(p.MachineCount))
			row := &transportRow{owner: owner, count: n, info: p, recipe: recipe, inputs: map[int]*placed{}}
			banks = append(banks, stationBankRow{
				row:     row,
				input:   &transportRoute{edge: inEdge, rate: exact.Mul(p.netInputs[itemIn], fraction), to: row},
				output:  &transportRoute{edge: outEdge, rate: exact.Mul(p.netOutputs[itemOut], fraction), from: row},
				maximum: exact.Mul(fullOut, fraction),
			})
		}
		groups = append(groups, periodicSmelterBanks{owner, itemIn, itemOut, pairStationBanks(banks, capacity)})
	}
	return groups, nil
}

func (b *builder) buildJoinedSmelterUnits(ctx context.Context, input *PreparedInput, config contract.StationConfig, scope periodicJoinScope) ([]denseSpatialUnit, map[int]bool, error) {
	groups, err := b.periodicSmelterLayouts(input, scope)
	if err != nil {
		return nil, nil, err
	}
	var units []denseSpatialUnit
	built := map[int]bool{}
	for begin := 0; begin < len(groups); {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		last := begin
		var selected *builder
		var chosen int
		for last < len(groups) {
			last++
			module, err := b.buildJoinedSmelterUnit(ctx, config, groups[begin:last])
			if err != nil {
				break
			}
			selected, chosen = module, last
		}
		if selected == nil {
			begin++
			continue
		}
		for _, g := range groups[begin:chosen] {
			built[g.owner] = true
		}
		b.all = append(b.all, selected.all...)
		b.machineLines = append(b.machineLines, selected.machineLines...)
		b.stationLinks = append(b.stationLinks, selected.stationLinks...)
		units = append(units, denseSpatialUnit{entities: selected.all})
		begin = chosen
	}
	return units, built, nil
}

func (b *builder) buildJoinedSmelterUnit(ctx context.Context, config contract.StationConfig, groups []periodicSmelterBanks) (*builder, error) {
	var items []stationItem
	roles := map[int]bool{}
	var banks [][]stationBankRow
	for _, g := range groups {
		for _, item := range []stationItem{{id: g.itemIn}, {id: g.itemOut, provide: true}} {
			if previous, ok := roles[item.id]; ok {
				if previous != item.provide {
					return nil, periodicUnsupported("同熔炼塔库存不能既供给又需求")
				}
				continue
			}
			roles[item.id] = item.provide
			items = append(items, item)
		}
		banks = append(banks, g.banks...)
	}
	ports := 0
	for _, bank := range banks {
		ports += len(bank) + 1
	}
	inventory := stationInventory{config.ItemSlots, b.warperStock}
	if len(banks) > 4 || ports > 12 || !inventory.fits(items) {
		return nil, periodicUnsupported("熔炼组件超出实际库存和径向端口")
	}
	facts, err := loadAssemblyFacts()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(banks, func(i, j int) bool { return banks[i][0].row.count > banks[j][0].row.count })
	var best *builder
	bestScore := math.Inf(1)
	sides := [][]int{{0, 2, 1, 3}, {0, 1, 2, 3}, {0, 1, 3, 2}}
	for _, order := range sides {
		module, err := b.newCandidateBuilder()
		if err != nil {
			return nil, err
		}
		module.generationCtx, module.warperStock = ctx, b.warperStock
		module.owner = -1
		tower := module.createStation(vector{}, items, config)
		for i := range 12 {
			tower.record.Parameters[192+4*i], tower.record.Parameters[193+4*i] = 0, 0
		}
		valid := true
		for i, bank := range banks {
			begin := len(module.stationLinks)
			if err = module.buildStationBank(bank, tower, facts.geometry[bank[0].row.info.MachineType], order[i], false); err != nil {
				valid = false
				break
			}
			for j, group := range bank {
				route := group.input
				link := &module.stationLinks[begin+j]
				lead := slices.Clone(route.path[:len(route.path)-1])
				slices.Reverse(lead)
				link.head, link.path = route.end, append(lead, link.path...)
			}
		}
		if !valid {
			continue
		}
		records, _, _, err := module.records()
		if err != nil || checkPeriodicPlanar(ctx, records) != nil {
			continue
		}
		lo, hi := bounds(module.all)
		length := max(hi.x-lo.x, hi.y-lo.y) + 1
		score := periodicEnvelope(module.all) + 3*length*length + float64(len(module.all))
		if score < bestScore {
			best, bestScore = module, score
		}
	}
	if best == nil {
		return nil, periodicUnsupported("熔炉短塔口没有合法径向布置")
	}
	return best, nil
}
