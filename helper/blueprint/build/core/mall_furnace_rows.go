package build

// 文件职责：把同料炉组当作已有方向的实体轨段接入多工序工厂。每台炉保留独立的实际机器、抓取点、
// 配方投入和产出份额；全局布线只需连接进出料轨段的两端。

import (
	"context"
	"slices"

	"DysonSphereBox/helper/quant"
)

func (b *builder) mallFurnaceRows(ctx context.Context, input *PreparedInput, plan periodicPlan, limit int, pair bool, ratios []mallRatioCell) ([]mallTile, [][]int, error) {
	byOwner := make(map[int][]int)
	for i, row := range plan.facts.rows {
		byOwner[row.owner] = append(byOwner[row.owner], i)
	}
	installed := make([]bool, len(plan.facts.rows))
	reserved := make(map[int]bool, 4*len(ratios))
	for _, ratio := range ratios {
		for _, id := range ratio.ids {
			reserved[id] = true
		}
	}
	var tiles []mallTile
	if refineryMallMode(ctx) {
		var err error
		tiles, err = b.refineryMallFanIns(ctx, plan, installed)
		if err != nil {
			return nil, nil, err
		}
	}
	if pair && len(ratios) == 0 {
		var err error
		var paired []mallTile
		paired, err = b.mallPairedRows(ctx, input, plan, installed)
		tiles = append(tiles, paired...)
		if err != nil {
			return nil, nil, err
		}
	}
	minimum := 4
	if refineryMallMode(ctx) {
		minimum = 2
	}
	for _, owner := range b.flowGraph.ProductionOrder {
		ids := slices.DeleteFunc(byOwner[owner], func(i int) bool { return installed[i] || reserved[i] })
		production := input.request.productions[owner]
		if production.MachineType != 1 || len(ids) < minimum {
			continue
		}
		recipe := plan.facts.rows[ids[0]].recipe
		if len(recipe.Items) != 1 || len(recipe.Results) != 1 {
			continue
		}
		geometry, ok := planStandardSharedTracks(production, recipe, b.setting)
		if !ok {
			continue
		}
		counts, err := lineCountsWithinRows(production, recipe, b.setting, false, 2*b.setting.productionRowLimit(production.MachineType))
		if err != nil {
			return nil, nil, err
		}
		maximum := slices.Max(counts)
		counts, err = splitCapacityGroups([]int{len(ids)}, func(int) (int, error) { return maximum, nil }, false)
		if err != nil {
			return nil, nil, err
		}
		start := 0
		for _, count := range counts {
			part := ids[start : start+count]
			start += count
			if count < minimum {
				continue
			}
			tile, err := b.buildMallFurnaceRow(ctx, plan, part, production, recipe, geometry)
			if err != nil {
				return nil, nil, err
			}
			tiles = append(tiles, tile)
			for _, i := range part {
				installed[i] = true
			}
		}
	}
	if len(tiles) == 0 {
		return nil, nil, mallUnsupported("没有可按单带毛流共轨的炉组")
	}
	if len(ratios) > 0 {
		return tiles, mallRatioPartition(plan, limit, installed, ratios), nil
	}
	residual := plan
	residual.wires = slices.DeleteFunc(slices.Clone(plan.wires), func(w machineDirectWire) bool { return installed[w.from] || installed[w.to] })
	groups := mallPartition(residual, limit)
	groups = slices.DeleteFunc(groups, func(g []int) bool { return installed[g[0]] })
	return tiles, groups, nil
}

// buildMallFurnaceRow 以共同机排算法装配真实槽位，并分别登记每台炉的臂和该料完整有向带的出口、入口。
func (b *builder) buildMallFurnaceRow(ctx context.Context, plan periodicPlan, ids []int, p productionLine, r quant.Recipe, geometry standardTrackPlan) (mallTile, error) {
	work := *b
	policy := *b.policy
	policy.groundRowGeometry = true
	work.policy, work.all, work.machineLines, work.generationCtx = &policy, nil, nil, ctx
	work.owner = plan.facts.rows[ids[0]].owner
	facts, err := loadAssemblyFacts()
	if err != nil {
		return mallTile{}, err
	}
	l, err := work.buildStandardSharedTracks(p, r, len(ids), facts.geometry[p.MachineType], geometry)
	if err != nil {
		return mallTile{}, err
	}
	input, output := l.inputs[0], l.output
	reverse(output)
	local, originals := mallLocalPlan(plan, ids)
	tile := periodicTile{entities: work.all, routes: local.routes, ends: make([][2]int, len(local.routes))}
	type furnacePorts struct {
		row  *transportRow
		ends [2]int
	}
	byMachine := make(map[*placed]*furnacePorts, len(ids))
	byRow := make(map[*transportRow]*furnacePorts, len(ids))
	for position, machine := range l.machines {
		original := local.facts.rows[position]
		row := *original
		row.outputs = nil
		row.line = &line{info: row.info, recipe: r, machines: []*placed{machine}, machineDirect: true}
		machine.layoutFootprint = local.facts.prototypes[position].footprint
		if refineryMallMode(ctx) {
			machine.densityPattern = "single-row"
			if position < len(ids)/2*2 {
				machine.densityPattern = "paired-rows"
			}
		}
		tile.lines = append(tile.lines, row.line)
		ports := &furnacePorts{row: &row}
		byMachine[machine], byRow[original] = ports, ports
	}
	for _, arm := range tile.entities {
		if arm.record.ItemID < 2011 || arm.record.ItemID > 2014 {
			continue
		}
		side, item := 0, r.Results[0]
		ports := byMachine[arm.input]
		tap := machineDirectPort{arm: arm, sample: output[len(output)-1], tip: output[0]}
		if ports == nil {
			side, item, ports = 1, r.Items[0], byMachine[arm.output]
			tap.sample, tap.tip = input[len(input)-1], input[0]
		}
		if ports == nil || ports.ends[side] != 0 {
			return mallTile{}, mallUnsupported("共带炉排的取放端缺失或重复")
		}
		arm.record.FilterID = int16(item)
		tile.taps = append(tile.taps, tap)
		ports.ends[side] = len(tile.taps)
	}
	for i, route := range tile.routes {
		for side, row := range []*transportRow{route.from, route.to} {
			if row == nil {
				continue
			}
			ports := byRow[row]
			if ports == nil || ports.ends[side] == 0 {
				return mallTile{}, mallUnsupported("共带炉排缺少规范份额对应的实体臂")
			}
			tile.ends[i][side] = ports.ends[side]
			if side == 0 {
				route.from = ports.row
				ports.row.outputs = append(ports.row.outputs, route)
			} else {
				route.to = ports.row
			}
		}
	}
	return mallTile{periodicTile: tile, original: originals}, nil
}
