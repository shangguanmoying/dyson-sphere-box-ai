package build

// 文件职责：以四条单件塔口供给两个并排对撞机容量组。共用回货、熔炉、喷涂和纯料轨。

import (
	"context"
	"fmt"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/utils/exact"
)

const sharedColliderKind = "production-stations-collider-shared-trunks"
const sharedColliderCount = 2 * packedCollidersPerUnit
const sharedColliderRackSpacing = 23
const sharedColliderPitch = 5.4

func planSharedColliders(input *PreparedInput) (packedColliderPlan, bool) {
	plan, ok := planPackedColliders(input)
	return plan, ok && plan.collider.MachineCount%sharedColliderCount == 0 &&
		input.request.Setting.productionRowLimit(plan.collider.MachineType) >= packedCollidersPerUnit/2 &&
		input.request.Setting.productionRowLimit(plan.furnace.MachineType) >= sharedColliderCount/packedCollidersPerPort
}

// assembleSharedColliders keeps each 48-machine group physically independent
// outside its own common tracks. Existing candidates keep their original geometry.
func (b *builder) assembleSharedColliders(ctx context.Context, input *PreparedInput, config contract.StationConfig) error {
	plan, ok := planSharedColliders(input)
	if !ok || config.StationID != 2104 {
		return packedColliderError("四件主干需要可整分的 48 台纯料工况")
	}
	if isLowerCollider(ctx) {
		b.connectedGlobalPower = true
	}
	policy := *b.policy
	policy.records, policy.packedCollider, policy.groundRowGeometry = recordStation, true, true
	policy.logistics = logisticsFinalization{preserveStationLanes: true}
	policy.lineAssembly = lineAssemblyCapabilities{reverseOutputRows: true}
	b.policy = &policy
	power, off := b.setting.NeedPower, false
	b.setting.NeedPower = &off
	defer func() { b.setting.NeedPower = power }()
	var modules [][]*placed
	var all []*placed
	for range plan.collider.MachineCount / sharedColliderCount {
		if err := b.checkGeneration("四件共轨单元"); err != nil {
			return err
		}
		b.all = nil
		if err := b.buildSharedColliderCell(ctx, plan, config); err != nil {
			return err
		}
		modules = append(modules, b.all)
		all = append(all, b.all...)
	}
	b.all = all
	if isLowerCollider(ctx) {
		placeLowerColliderCells(modules, true)
	} else {
		placeSharedColliderCells(modules, colliderTransferEnabled(ctx))
	}
	b.owner = -1
	b.zones = planZones(input.request.Plan)
	return nil
}

func placeSharedColliderCells(cells [][]*placed, tight bool) {
	lo, hi := bounds(cells[0])
	dx, dy := int(math.Ceil(hi.x-lo.x))+2, int(math.Ceil(hi.y-lo.y))+2
	if tight {
		dx--
		dy -= 2
	}
	columns, score := 1, math.MaxInt
	for width := 1; width <= len(cells); width++ {
		rows := (len(cells) + width - 1) / width
		if height := rows * dy; height <= 155 {
			if s := max(width*dx, height); s < score {
				columns, score = width, s
			}
		}
	}
	for i, cell := range cells {
		shift(cell, float64(i%columns*dx), float64(i/columns*dy), 0)
	}
}

func (b *builder) buildSharedColliderCell(ctx context.Context, p packedColliderPlan, config contract.StationConfig) error {
	geometry, err := shortRackPrototypes[2310]()
	if err != nil {
		return err
	}
	if geometry == nil || !geometry.hasCorridor {
		return packedColliderError("缺少朝内机器槽")
	}
	recipe := p.colliderRecipe
	rails := []int{slices.Index(recipe.Items, packedContainer), slices.Index(recipe.Items, packedHeavy), slices.Index(recipe.Items, packedIron)}
	b.owner = p.colliderOwner
	idx := len(b.all)
	first, err := b.buildShortMachineRack(p.collider, recipe, packedCollidersPerUnit, shortRackPlan{
		geometry: geometry, rails: rails, paired: true, pitch: 6, outerInput: -1, compactCollider: true, sharedCollider: true, transferHeavy: colliderTransferEnabled(ctx), offsetCollider: isLowerCollider(ctx),
	})
	if err != nil {
		return err
	}
	b.closePackedTrackTails(first, idx)
	secondStart := len(b.all)
	secondRails := []int{rails[2], rails[1], rails[0]}
	if isLowerCollider(ctx) {
		secondRails = rails
	}
	second, err := b.buildShortMachineRack(p.collider, recipe, packedCollidersPerUnit, shortRackPlan{
		geometry: geometry, rails: secondRails, paired: true, pitch: 6, outerInput: -1, compactCollider: true, sharedCollider: true, transferHeavy: colliderTransferEnabled(ctx), offsetCollider: isLowerCollider(ctx),
	})
	if err != nil {
		return err
	}
	b.closePackedTrackTails(second, secondStart)
	var firstReturns, secondReturns []sharedColliderReturn
	if isLowerCollider(ctx) {
		b.joinOffsetColliderRacks(first, second, b.all[secondStart:])
		firstReturns, err = b.colliderTransferReturns(first, true)
		if err != nil {
			return err
		}
	} else {
		// 裁掉反向第二组封尾前的旧喷涂余量，保留取货臂的原锚点。
		b.trimSharedReverseTracks(second, secondStart)
		spacing := float64(sharedColliderRackSpacing)
		if colliderTransferEnabled(ctx) {
			spacing = 20
		}
		shift(b.all[secondStart:], 0, spacing, 0)
		firstReturns, err = b.selectColliderTransferReturns(ctx, first)
		if err != nil {
			return err
		}
		secondReturns, err = b.selectColliderTransferReturns(ctx, second)
		if err != nil {
			return err
		}
		// 两组的三种物料按嵌套的实际回头带保持分隔，最外侧为粒子容器。
		for rank, item := range rails {
			a, c := first.inputs[item], second.inputs[item]
			start, end := a[len(a)-1], c[0]
			x := 73.25 - float64(rank)*1.35
			before := len(b.all)
			b.joinCompactColliderBelts(start, end, vector{x, start.a.y, 0}, vector{x, end.a.y, 0})
			first.inputs[item] = append(append(a, b.all[before:]...), c...)
		}
		first.machines = append(first.machines, second.machines...)
	}
	var root *placed
	if isLowerCollider(ctx) {
		root = firstReturns[0].end
	} else {
		root = b.make(2003, -1.5, 17, 1)
	}
	var items []*placed
	for _, ret := range firstReturns {
		items = append(items, ret.members...)
	}
	for _, ret := range secondReturns {
		items = append(items, ret.members...)
	}
	items = slices.DeleteFunc(items, func(entity *placed) bool { return entity == root })
	first.outputs[0] = append([]*placed{root}, items...)
	first.output, first.colliderCorridor = first.outputs[0], true
	first.packedInput = packedHeavy
	facts, err := loadAssemblyFacts()
	if err != nil {
		return err
	}
	// 共用回货汇点在构造完整时才参与机器轨审计。
	before := len(b.all)
	slices.Reverse(firstReturns)
	for _, pair := range [][]sharedColliderReturn{firstReturns, secondReturns} {
		downstream := root
		for _, arm := range pair {
			ret := arm.end
			if ret == root {
				continue
			}
			joint := b.make(2003, -1.5, ret.a.y, max(ret.a.z, 1))
			if colliderTransferEnabled(ctx) && joint.a.z > 1 && joint.a.y > downstream.a.y {
				b.joinCompactColliderBelts(joint, downstream, vector{joint.a.x, 24, 3.05}, vector{joint.a.x, 22, 2.7})
			} else {
				b.joinCompactColliderBelts(joint, downstream)
			}
			b.joinCompactColliderBelts(ret, joint)
			downstream = joint
		}
	}
	first.outputs[0] = append(first.outputs[0], b.all[before:]...)
	first.output = first.outputs[0]
	if _, err = b.finishMachineTracks(first, facts.geometry[p.collider.MachineType], config.Mode, 0, true, idx); err != nil {
		return err
	}
	b.owner = p.furnaceOwner
	furnaceStart := len(b.all)
	candidatePolicy := b.policy
	groundPolicy := *candidatePolicy
	groundPolicy.density = densityStandard
	b.policy = &groundPolicy
	furnace, err := b.buildLine(p.furnace, p.furnaceRecipe, sharedColliderCount/packedCollidersPerPort, config.Mode, 0, true)
	b.policy = candidatePolicy
	if err != nil {
		return err
	}
	if candidatePolicy.density == densityDense {
		for _, machine := range furnace.machines {
			machine.densityPattern = "single-row"
		}
	}
	rotatePlacedQuarter(b.all[furnaceStart:], 2)
	furnaceX, furnaceY := -1., 26.
	if isLowerCollider(ctx) {
		furnaceX, furnaceY = -2.7, 27.6
	}
	shift(b.all[furnaceStart:], furnaceX, furnaceY, 0)
	b.owner = -1
	tight := colliderTransferEnabled(ctx)
	feed, head, err := b.buildSharedColliderHeader(first.inputs[rails[1]][0].a.y, tight, isLowerCollider(ctx))
	if err != nil {
		return err
	}
	heavy, container, iron := first.inputs[rails[1]][0], first.inputs[rails[0]][0], first.inputs[rails[2]][0]
	b.joinCompactColliderBelts(head, heavy)
	towerX := -18.
	if tight {
		towerX = -15.25
	}
	tower := b.createStation(vector{x: towerX, y: 18}, []stationItem{
		{id: packedHeavy}, {id: packedContainer}, {id: packedOre}, {id: packedDose}, {id: packedProduct, provide: true},
	}, config)
	tower.record.Parameters[328] = 1
	for i := range 12 {
		tower.record.Parameters[192+4*i], tower.record.Parameters[193+4*i] = 0, 0
	}
	heavySlots := [4]int{7, 4, 5, 8}
	if isLowerCollider(ctx) {
		heavySlots = [4]int{4, 5, 7, 8}
	}
	var heavyPorts [4]*placed
	for i, slot := range heavySlots {
		heavyPorts[i] = b.packedColliderStationPort(tower, slot, packedHeavy, p.colliderOwner, 1, exact.Int(1800))
	}
	product := b.packedColliderStationPort(tower, 9, packedProduct, p.colliderOwner, 0, exact.Mul(exact.Int(48), exact.Int(15)))
	ore := b.packedColliderStationPort(tower, 10, packedOre, p.furnaceOwner, 3, exact.Mul(exact.Int(48), exact.Int(30)))
	particles := b.packedColliderStationPort(tower, 11, packedContainer, p.colliderOwner, 2, exact.Mul(exact.Int(48), exact.Int(30)))
	if isLowerCollider(ctx) {
		b.connectLowerProduct(root, product)
	} else {
		b.joinCompactColliderBelts(root, product, vector{-8, 17, 1}, vector{product.a.x + 2, 17, 1}, vector{product.a.x + 1, 17, 0})
	}
	b.joinCompactColliderBelts(particles, container, vector{particles.a.x + 1, 19, 1}, vector{particles.a.x + 3, 19, 4}, vector{particles.a.x + 3, 5, 4},
		vector{-4, 5, 4}, vector{-1.5, 5, 2.5}, vector{-.75, 5, 1.1})
	var dose *placed
	if isLowerCollider(ctx) {
		dose = b.packedColliderStationPort(tower, 1, packedDose, p.colliderOwner, 4, exact.Mul(exact.Int(48), exact.Int(4)))
		b.connectLowerDose(dose, furnace.coaters[0])
	} else {
		dose = b.packedColliderStationPort(tower, 3, packedDose, p.colliderOwner, 4, exact.Mul(exact.Int(48), exact.Int(4)))
		doseTrackStart := len(b.all)
		doseBegin := b.make(2003, 1, 4, 1)
		doseTail := doseBegin
		for y := 5.; y <= 25; y++ {
			next := b.make(2003, 1, y, 1)
			connect(doseTail, next)
			doseTail = next
		}
		doseEnd := b.make(2003, -2, 26, 1)
		b.joinCompactColliderBelts(doseTail, doseEnd, vector{0, 24, 2.25}, vector{-2, 24, 2.25}, vector{-2, 25, 1})
		doseChain := []*placed{}
		for belt := doseBegin; belt != nil; belt = belt.output {
			doseChain = append(doseChain, belt)
		}
		if len(doseChain) != len(b.all)-doseTrackStart {
			return packedColliderError("共用供剂带断开")
		}
		reverse(doseChain)
		b.joinCompactColliderBelts(dose, doseEnd, vector{dose.a.x - 1, 19, 0}, vector{dose.a.x - 1, 23, 0}, vector{dose.a.x - 1, 27.5, 2},
			vector{-6, 28, 2}, vector{-2, 28, 2}, vector{-2, 27, 1})
	}
	if isLowerCollider(ctx) {
		b.connectLowerHeavyPorts(heavyPorts, feed)
	} else {
		for i, port := range heavyPorts {
			direction := vector{x: port.a.x - tower.a.x, y: port.a.y - tower.a.y}
			if err = b.routeSharedColliderHead(ctx, port, feed[i], direction); err != nil {
				return fmt.Errorf("重氢塔口%d: %w", heavySlots[i], err)
			}
		}
	}
	for _, link := range []struct {
		item       int
		start, end *placed
		preferred  vector
	}{
		{packedOre, ore, furnace.inputs[0][0], vector{x: 1}},
		{packedIron, furnace.outputs[0][0], iron, vector{x: -1}},
	} {
		if isLowerCollider(ctx) {
			if link.item == packedIron {
				b.connectLowerIron(link.start, link.end)
			} else {
				b.connectLowerOre(link.start, link.end)
			}
			continue
		}
		if err = b.routeSharedColliderHead(ctx, link.start, link.end, link.preferred); err != nil {
			return fmt.Errorf("物料%d: %w", link.item, err)
		}
	}
	first.coaterInput, furnace.coaterInput = dose, dose
	return nil
}

func (b *builder) trimSharedReverseTracks(l *line, begin int) {
	taps := map[*placed]bool{}
	for _, r := range b.all[begin:] {
		if r.record.ItemID == 2014 {
			taps[r.input] = true
		}
	}
	removed := map[*placed]bool{}
	for i, path := range l.inputs {
		head := 0
		for !taps[path[head]] {
			removed[path[head]] = true
			head++
		}
		path = path[head:]
		reverse(path)
		slices.Reverse(path)
		l.inputs[i] = path
	}
	b.all = slices.DeleteFunc(b.all, func(p *placed) bool { return removed[p] })
}

type sharedColliderReturn struct {
	end     *placed
	members []*placed
}

func (b *builder) sharedColliderReturns(l *line) ([2]sharedColliderReturn, error) {
	var result [2]sharedColliderReturn
	models, err := b.machineDirectPrototypes([]int{l.info.MachineID})
	if err != nil {
		return result, err
	}
	var taps [2][]*placed
	collectorY := [2]float64{l.machines[0].a.y + 4.35, l.machines[1].a.y - 4.35}
	for i, machine := range l.machines {
		side := i % 2
		slot := rackSlot{index: -1}
		for id, pose := range models[0].slots[int(machine.record.Yaw/90)] {
			if pose.dx < .99 || math.Abs(pose.dy) > .03 {
				continue
			}
			if slot.index < 0 || (pose.y > slot.y) == (side == 0) {
				slot = rackSlot{id, pose}
			}
		}
		if slot.index < 0 {
			return result, packedColliderError("缺少向内出料槽")
		}
		port := vector{x: machine.a.x + slot.x, y: machine.a.y + slot.y}
		x := machine.a.x + 2.71
		drop := b.make(2003, x, port.y+.32*float64(1-2*side), 0)
		junction := b.make(2003, x, collectorY[side], 0)
		connect(drop, junction)
		b.makeMachineDirectArm(machine, drop, port, drop.a, 90, machineDirectYaw(drop.a.x-port.x, drop.a.y-port.y), slot.index, -1, 1, l.recipe.Results[0])
		result[side].members = append(result[side].members, drop, junction)
		taps[side] = append(taps[side], junction)
	}
	for i := range result {
		ret := &result[i]
		ret.end = b.buildSharedColliderReturnTrack(taps[i], collectorY[i], &ret.members)
	}
	return result, nil
}

func (b *builder) buildSharedColliderReturnTrack(taps []*placed, y float64, members *[]*placed) *placed {
	tail := b.make(2003, 0, y, 0)
	*members = append(*members, tail)
	target := tail
	for _, start := range taps {
		span := start.a.x - target.a.x
		segments := max(1, int(math.Ceil(span/1.81)))
		previous := start
		for j := 1; j < segments; j++ {
			belt := b.make(2003, start.a.x-span*float64(j)/float64(segments), y, 0)
			connect(previous, belt)
			previous = belt
			*members = append(*members, belt)
		}
		connect(previous, target)
		target = start
	}
	return tail
}
