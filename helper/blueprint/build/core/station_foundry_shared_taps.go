package build

// 文件职责：在独立半排间铺共用地面料轨，按真实出货臂和取料臂的沿带顺序分配主份额及余量。
import (
	"math"
	"slices"
	"sort"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// foundryTapTerminalPorts 将钢与砖分别留在两侧，成品放在较轻物料和机位之间。
func (b *builder) foundryTapTerminalPorts(p productionLine, r quant.Recipe, mirrored bool) (machineInserterPlan, bool) {
	if p.MachineType != 2 || len(r.Items) != 2 || len(r.Results) != 1 || productionSprayItem(p) != 0 {
		return machineInserterPlan{}, false
	}
	rates, _, err := machineInserterRates(p, r)
	if err != nil {
		return machineInserterPlan{}, false
	}
	light := 0
	if exact.Cmp(rates[1], rates[0]) < 0 {
		light = 1
	}
	ports := machineInserterPlan{bottom: 2, layers: 1, inputs: make([]machineInserterPort, 2),
		outputs: []machineInserterPort{{top: mirrored, reach: 1, slots: []int{0}}}}
	if mirrored {
		ports.bottom = 1
	}
	ports.inputs[light] = machineInserterPort{top: mirrored, reach: 2, slots: []int{2}}
	ports.inputs[1-light] = machineInserterPort{top: !mirrored, reach: 1, slots: []int{1}}
	return ports, machineInserterPlanError(p, r, b.setting, ports) == nil
}

// reverseFoundryTapShipment 在建立规范路线前，将实际端点翻到与取料尾同侧。
func reverseFoundryTapShipment(l *line) {
	slices.Reverse(l.output)
	for i, belt := range l.output {
		belt.output = nil
		if i > 0 {
			connect(belt, l.output[i-1])
		}
	}
}

type foundryTapContact struct {
	belt *placed
	armX float64
}

// foundryTapContacts 恢复真实炉和装配臂；分拣器缺失或重复不能被计入顺序份额。
func foundryTapContacts(row *transportRow, track []*placed, output bool) ([]foundryTapContact, bool) {
	contacts := make([]foundryTapContact, 0, row.count)
	seen := map[*placed]bool{}
	for _, arm := range row.line.all {
		if arm.record.ItemID < 2011 || arm.record.ItemID > 2014 {
			continue
		}
		machine, belt, armX := arm.output, arm.input, arm.a.x
		if output {
			machine, belt, armX = arm.input, arm.output, arm.b.x
		}
		if !slices.Contains(track, belt) || !slices.Contains(row.line.machines, machine) {
			continue
		}
		if seen[machine] {
			return nil, false
		}
		seen[machine] = true
		contacts = append(contacts, foundryTapContact{belt, armX})
	}
	return contacts, len(contacts) == row.count
}

// dockFoundrySharedTap places the two sets of real arm anchors on one line.
// Positive prefix capacity is required before each successive machine takes.
func (b *builder) dockFoundrySharedTap(supplier, terminal *denseSpatialUnit) error {
	from, to := supplier.row, terminal.row
	main, overflow := foundryConsumptionOverflow(from, to.owner)
	if main == nil || main.to != to || !overflow.foundryOverflow || to.line == nil || from.line == nil {
		return quadrantError("地面共料轨需要满配主排和严格消费尾余量")
	}
	item := main.edge.ItemID
	itemIndex := slices.Index(to.recipe.Items, item)
	if itemIndex < 0 {
		return quadrantError("共料轨主排缺少实物配方口")
	}
	output, input := from.line.outputForItem(item), to.line.inputs[itemIndex]
	feed := exact.MustQuo(exact.Add(main.rate, overflow.rate), exact.Int(int64(from.count)))
	take := exact.MustQuo(main.rate, exact.Int(int64(to.count)))
	putters, pOK := foundryTapContacts(from, output, true)
	takers, tOK := foundryTapContacts(to, input, false)
	if !pOK || !tOK || len(output) < 2 || len(input) < 2 {
		return quadrantError("地面共料轨没有逐机真实投取锚")
	}
	sort.Slice(putters, func(i, j int) bool { return putters[i].belt.a.x > putters[j].belt.a.x })
	sort.Slice(takers, func(i, j int) bool { return takers[i].belt.a.x > takers[j].belt.a.x })
	const anchorGap, armGap = .45, .55
	dx := math.Inf(-1)
	for i, c := range takers {
		needed := sharedFoundryRequiredPuts(len(putters), exact.Mul(exact.Int(int64(i+1)), take), feed)
		dx = math.Max(dx, c.belt.a.x+anchorGap-putters[needed-1].belt.a.x)
	}
	phaseFound := false
	for offset := 0.; offset <= 2.75; offset += .0625 {
		clear := true
		for _, p := range putters {
			for _, q := range takers {
				clear = clear && math.Abs(p.belt.a.x+dx+offset-q.belt.a.x) >= anchorGap-1e-8 &&
					math.Abs(p.armX+dx+offset-q.armX) >= armGap-1e-8
			}
		}
		if clear {
			dx += offset
			phaseFound = true
			break
		}
	}
	if !phaseFound {
		return quadrantError("真实投取锚点的直带间距不足")
	}
	shift(supplier.entities, dx, input[0].a.y-output[0].a.y, 0)
	contacts := append(putters, takers...)
	sort.Slice(contacts, func(i, j int) bool { return contacts[i].belt.a.x > contacts[j].belt.a.x })

	keep := make(map[*placed]bool, len(contacts))
	var band, added []*placed
	owner := b.owner
	b.owner = -1
	for i, contact := range contacts {
		belt := contact.belt
		if i > 0 {
			start := contacts[i-1].belt.a
			spans := int(math.Ceil((start.x - belt.a.x) / 1.58))
			for j := 1; j < spans; j++ {
				f := float64(j) / float64(spans)
				node := b.make(2000+b.setting.BeltLv, start.x+(belt.a.x-start.x)*f, start.y, 0)
				band = append(band, node)
				added = append(added, node)
			}
		}
		band = append(band, belt)
		keep[belt] = true
	}
	b.owner = owner

	drop := map[*placed]bool{}
	for _, old := range [][]*placed{output, input, to.inputStubs[item]} {
		for _, node := range old {
			if !keep[node] {
				drop[node] = true
			}
		}
	}
	pass := func(p *placed) bool { return drop[p] }
	b.all = slices.DeleteFunc(slices.Clone(b.all), pass)
	for _, unit := range []*denseSpatialUnit{supplier, terminal} {
		unit.entities = slices.DeleteFunc(slices.Clone(unit.entities), pass)
		unit.row.line.all = slices.DeleteFunc(slices.Clone(unit.row.line.all), pass)
	}
	for i, node := range band {
		node.output, node.input = nil, nil
		if i+1 < len(band) {
			connect(node, band[i+1])
		}
	}
	supplier.entities = append(supplier.entities, added...)
	from.line.output = slices.Clone(band)
	slices.Reverse(from.line.output)
	from.line.outputs[0] = from.line.output
	to.line.inputs[itemIndex], to.inputs[item] = band, band[0]
	delete(to.inputStubs, item)
	main.start, main.end, main.path, main.sharedPath = band[0], band[len(band)-1], band, nil
	main.localCofeed, main.foundryTap = true, true
	overflow.start, overflow.path, overflow.sharedPath = band[0], []*placed{band[0]}, nil
	overflow.foundryTap, overflow.routingEntry = true, main.end
	return nil
}

// phaseFoundryTerminal gives both material tracks the same native pickup
// phase. The arms translate with their machine. The rest of each straight
// track is interpolated between the translated real belt contacts.
func phaseFoundryTerminal(s foundationStrip, step float64) bool {
	row := s.terminal[0].row.line
	if len(row.machines) < 2 {
		return false
	}
	base := row.machines[0].a.x
	moves := map[*placed]float64{}
	for i, m := range row.machines {
		moves[m] = base + float64(i)*step - m.a.x
	}
	anchors := map[*placed]float64{}
	for _, entity := range row.all {
		if entity.record.ItemID < 2011 || entity.record.ItemID > 2014 {
			continue
		}
		move, ok := moves[entity.output]
		contact := entity.input
		if !ok {
			move, ok = moves[entity.input]
			contact = entity.output
		}
		if !ok || !isFoundryOverflowBelt(contact) {
			return false
		}
		anchors[contact] = move
		entity.a.x += move
		entity.b.x += move
	}
	for _, track := range append(slices.Clone(row.inputs), row.output) {
		nodes := slices.Clone(track)
		sort.Slice(nodes, func(i, j int) bool { return nodes[i].a.x < nodes[j].a.x })
		var knots []*placed
		for _, node := range nodes {
			if _, ok := anchors[node]; ok {
				knots = append(knots, node)
			}
		}
		if len(knots) != len(row.machines) {
			return false
		}
		// Compute all translations before any knot coordinates change.
		delta := make([]float64, len(nodes))
		cursor := 0
		for i, node := range nodes {
			for cursor+1 < len(knots) && node.a.x > knots[cursor+1].a.x {
				cursor++
			}
			lo := knots[cursor]
			delta[i] = anchors[lo]
			if node.a.x > lo.a.x && cursor+1 < len(knots) {
				hi := knots[cursor+1]
				ratio := (node.a.x - lo.a.x) / (hi.a.x - lo.a.x)
				delta[i] += ratio * (anchors[hi] - anchors[lo])
			}
		}
		for i, node := range nodes {
			node.a.x += delta[i]
			node.b.x += delta[i]
		}
	}
	for m, dx := range moves {
		m.a.x += dx
		m.b.x += dx
	}
	return true
}
