package build

// 文件职责：从逐机规范份额中提取反复出现的独占生产者与消费者。每一列保留一条真实直递臂，
// 原料及其他成品在两排外侧各自共轨，单带、单臂和整机满载能力先于位置选择。

import (
	"context"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/utils/exact"
)

type mallPairPort struct {
	item   int
	output bool
	rate   materialRate
}

func (b *builder) mallPairedRows(ctx context.Context, input *PreparedInput, plan periodicPlan, used []bool) ([]mallTile, error) {
	incoming := make(map[denseMaterialInputKey]int)
	for _, route := range plan.routes {
		if route.to != nil {
			incoming[denseMaterialInputKey{route.to, route.edge.ItemID}]++
		}
	}
	type groupKey struct{ from, to, item int }
	index := make(map[groupKey]int)
	var groups [][]machineDirectWire
	for _, w := range plan.wires {
		if refineryMallMode(ctx) && (used[w.from] || used[w.to]) {
			continue
		}
		route := w.route
		from, to, item := route.from, route.to, route.edge.ItemID
		if len(from.outputs) != 1 || incoming[denseMaterialInputKey{to, item}] != 1 {
			continue
		}
		source, sink := input.request.productions[from.owner], input.request.productions[to.owner]
		offer := exact.MustQuo(source.facts.ConfiguredGrossOutputs[item], exact.Int(int64(source.MachineCount)))
		need := exact.MustQuo(sink.facts.ConfiguredGrossInputs[item], exact.Int(int64(sink.MachineCount)))
		if !exact.IsPositive(need) || !exact.Equal(offer, need) || exact.Cmp(route.rate, need) > 0 {
			continue
		}
		key := groupKey{from.owner, to.owner, item}
		where, ok := index[key]
		if !ok {
			where = len(groups)
			index[key] = where
			groups = append(groups, nil)
		}
		groups[where] = append(groups[where], w)
	}
	sort.SliceStable(groups, func(i, j int) bool { return len(groups[i]) > len(groups[j]) })
	var tiles []mallTile
	for _, group := range groups {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		group = slices.DeleteFunc(group, func(w machineDirectWire) bool { return used[w.from] || used[w.to] })
		if len(group) < 2 {
			continue
		}
		route := group[0].route
		owners := [2]productionLine{input.request.productions[route.from.owner], input.request.productions[route.to.owner]}
		ports, maximum, ok := b.mallPairOuterPorts(owners, route)
		if !ok || maximum < 2 {
			continue
		}
		counts, err := splitCapacityGroups([]int{len(group)}, func(int) (int, error) { return maximum, nil }, false)
		if err != nil {
			return nil, err
		}
		for _, count := range counts {
			part := group[:count]
			group = group[count:]
			if count < 2 {
				continue
			}
			step := 1.
			if refineryMallMode(ctx) {
				step = .25
			}
			for gap := 3.; gap <= 5; gap += step {
				tile, ok, err := b.makeMallPairedRow(ctx, plan, part, owners, ports, gap)
				if err != nil {
					return nil, err
				}
				if ok {
					tiles = append(tiles, tile)
					for _, w := range part {
						used[w.from], used[w.to] = true, true
					}
					break
				}
			}
		}
	}
	return tiles, nil
}

// mallPairOuterPorts 依单机额定毛流分配外侧的一至三格臂，公共规范边从中心机器臂交接。
func (b *builder) mallPairOuterPorts(p [2]productionLine, route *transportRoute) (ports [2][]mallPairPort, maximum int, ok bool) {
	maximum = min(b.setting.productionRowLimit(p[0].MachineType), b.setting.productionRowLimit(p[1].MachineType))
	for side, row := range []*transportRow{route.from, route.to} {
		raw, out, err := machineInserterRates(p[side], row.recipe)
		if err != nil {
			return ports, 0, false
		}
		for i, item := range row.recipe.Items {
			if side == 1 && item == route.edge.ItemID {
				continue
			}
			ports[side] = append(ports[side], mallPairPort{item: item, rate: raw[i]})
		}
		if side == 1 {
			for i, item := range row.recipe.Results {
				ports[side] = append(ports[side], mallPairPort{item: item, output: true, rate: out[i]})
			}
		}
		rails := ports[side]
		if len(rails) == 0 || len(rails) > 3 {
			return ports, 0, false
		}
		sort.SliceStable(rails, func(i, j int) bool { return exact.Cmp(rails[i].rate, rails[j].rate) > 0 })
		for i, rail := range rails {
			if !exact.IsPositive(rail.rate) || exact.Cmp(rail.rate, inserterCapacityPerMinute(b.setting.InserterLv, i+1)) > 0 {
				return ports, 0, false
			}
			maximum = min(maximum, rateFloorCount(exact.MustQuo(b.logistics.beltCapacity, rail.rate)))
		}
	}
	return ports, maximum, true
}

func (b *builder) makeMallPairedRow(ctx context.Context, plan periodicPlan, group []machineDirectWire, p [2]productionLine, ports [2][]mallPairPort, gap float64) (mallTile, bool, error) {
	work := *b
	work.all, work.machineLines = nil, nil
	a, c := plan.facts.prototypes[group[0].from], plan.facts.prototypes[group[0].to]
	offer := p[0].facts.SingleMachineGrossOutputs[group[0].route.edge.ItemID]
	integerGap := int(math.Round(gap))
	shifted := offsetMachineDirectPrototype(c, machineDirectOffset{0, int8(math.Round(4 * (gap - float64(integerGap))))})
	pair := machineDirectSlotsForPair(machineDirectPose{}, machineDirectPose{y: integerGap}, a.slots[0], shifted.slots[0], b.setting.InserterLv, offer, .76)
	if len(pair) == 0 {
		return mallTile{}, false, nil
	}
	link := pair[0].link
	fromSlot, toSlot := a.slots[0][link.fromSlot], c.slots[0][link.toSlot]
	facts, err := loadAssemblyFacts()
	if err != nil {
		return mallTile{}, false, err
	}
	pitch := max(machineSpacing(p[0].MachineType, facts.geometry[p[0].MachineType], b.setting.extraSpace(p[0].MachineType)), machineSpacing(p[1].MachineType, facts.geometry[p[1].MachineType], b.setting.extraSpace(p[1].MachineType)))
	ids := make([]int, 0, 2*len(group))
	machines := make(map[int]*placed, len(group)*2)
	rows := make(map[*transportRow]*transportRow, len(group)*2)
	direct := make(map[*transportRoute]*placed, len(group))
	tile := periodicTile{}
	for column, w := range group {
		x := 3 + float64(column)*pitch
		for side, id := range []int{w.from, w.to} {
			ids = append(ids, id)
			original := plan.facts.rows[id]
			work.owner = original.owner
			m := work.make(p[side].MachineID, x, float64(side)*gap, 0)
			m.layoutFootprint = plan.facts.prototypes[id].footprint
			m.record.Yaw, m.record.Yaw2 = 0, 0
			m.record.RecipeID = int16(p[side].RecipeID)
			m.record.InputToSlot = 0
			m.record.Parameters = []int32{int32(max(0, p[side].ProductionMode))}
			m.densityPattern = "direct-chain-row"
			row := *original
			row.outputs = nil
			row.line = &line{info: row.info, recipe: row.recipe, machines: []*placed{m}, machineDirect: true}
			rows[original], machines[id] = &row, m
			tile.lines = append(tile.lines, row.line)
		}
		start, end := vector{x: x + fromSlot.x, y: fromSlot.y}, vector{x: x + toSlot.x, y: float64(gap) + toSlot.y}
		work.owner = -1
		direct[w.route] = work.makeMachineDirectArm(machines[w.from], machines[w.to], start, end, machineDirectYaw(fromSlot.dx, fromSlot.dy), machineDirectYaw(-toSlot.dx, -toSlot.dy), link.fromSlot, link.toSlot, link.reach, w.route.edge.ItemID)
	}
	type tapKey struct {
		row  *transportRow
		item int
		out  bool
	}
	ends := map[tapKey]int{}
	for side, prototype := range []machineDirectPrototype{a, c} {
		sign := float64(2*side - 1)
		var face []rackSlot
		for i, s := range prototype.slots[0] {
			if s.dy*sign > .99 && math.Abs(s.dx) < .02 {
				face = append(face, rackSlot{i, s})
			}
		}
		sort.SliceStable(face, func(i, j int) bool { return math.Abs(face[i].x) < math.Abs(face[j].x) })
		if len(face) < len(ports[side]) {
			return mallTile{}, false, nil
		}
		for rank, port := range ports[side] {
			slot := face[rank]
			level := rank + 1
			y := float64(side)*gap + sign*(math.Ceil(math.Abs(slot.y))+float64(level))
			last := int(math.Round(3 + float64(len(group)-1)*pitch + slot.x))
			anchors := make([]bool, last+2)
			for i := range group {
				anchors[int(math.Round(3+float64(i)*pitch+slot.x))] = true
			}
			work.owner = -1
			path, lookup := work.standardTrackNodes(anchors, y, work.standardTrackStep())
			if port.output {
				reverse(path)
			}
			for _, w := range group {
				id := w.from
				if side == 1 {
					id = w.to
				}
				m := machines[id]
				base := vector{x: m.a.x + slot.x, y: m.a.y + slot.y}
				beltPoint := vector{x: base.x, y: y}
				belt := lookup[int(math.Round(base.x))]
				var arm *placed
				if port.output {
					yaw := machineDirectYaw(0, sign)
					arm = work.makeMachineDirectArm(m, belt, base, beltPoint, yaw, yaw, slot.index, -1, level, port.item)
				} else {
					yaw := machineDirectYaw(0, -sign)
					arm = work.makeMachineDirectArm(belt, m, beltPoint, base, yaw, yaw, -1, slot.index, level, port.item)
				}
				tile.taps = append(tile.taps, machineDirectPort{arm: arm, tip: path[0], sample: path[len(path)-1]})
				ends[tapKey{plan.facts.rows[id], port.item, port.output}] = len(tile.taps)
			}
		}
	}
	local, originals := mallLocalPlan(plan, ids)
	tile.entities, tile.routes, tile.ends = work.all, local.routes, make([][2]int, len(originals))
	for i, r := range tile.routes {
		for side, row := range []*transportRow{r.from, r.to} {
			if row == nil {
				continue
			}
			if side == 0 {
				r.from = rows[row]
				r.from.outputs = append(r.from.outputs, r)
			} else {
				r.to = rows[row]
			}
			if arm := direct[originals[i]]; arm != nil {
				r.machineEnds = [2]*placed{arm, arm}
				continue
			}
			tap := ends[tapKey{row, r.edge.ItemID, side == 0}]
			if tap == 0 {
				return mallTile{}, false, nil
			}
			tile.ends[i][side] = tap
		}
	}
	records, _, _, err := work.records()
	if err != nil {
		return mallTile{}, false, err
	}
	if err = checkPeriodicPlanar(ctx, records); err != nil {
		return mallTile{}, false, ctx.Err()
	}
	return mallTile{periodicTile: tile, original: originals}, true, nil
}
