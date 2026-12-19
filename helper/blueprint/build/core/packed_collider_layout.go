package build

// 文件职责：用现有短轴机排、径向塔口及刚体落位装配双件纯料对撞机单元。

import (
	"context"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/utils/exact"
)

func packedColliderError(message string) error {
	return &blueprint.Error{Code: "GEN_E_PORT_UNVERIFIED", Message: "实体集装对撞机：" + message}
}

// assemblePackedColliders 装配指定的集装布局变体。两种几何使用相同的配方、单件塔口和物流证明。
func (b *builder) assemblePackedColliders(ctx context.Context, input *PreparedInput, config contract.StationConfig, compact bool) error {
	p, ok := planPackedColliders(input)
	if !ok || config.StationID != 2104 {
		return packedColliderError("工况缺少已验证的闭合配方与单件星际塔")
	}
	policy := *b.policy
	policy.records = recordStation
	policy.packedCollider = true
	policy.groundRowGeometry = true
	policy.logistics = logisticsFinalization{preserveStationLanes: true}
	b.policy = &policy
	off := false
	b.policy.lineAssembly = lineAssemblyCapabilities{reverseOutputRows: true}
	power := b.setting.NeedPower
	b.setting.NeedPower = &off
	defer func() { b.setting.NeedPower = power }()
	n := p.collider.MachineCount / packedCollidersPerUnit
	var modules [][]*placed
	for range n {
		if err := b.checkGeneration("实体集装容量单元"); err != nil {
			return err
		}
		begin := len(b.all)
		if err := b.buildPackedColliderUnit(p, config, compact); err != nil {
			return err
		}
		members := b.all[begin:]
		modules = append(modules, members)
	}
	placePackedColliderUnits(modules, compact)
	b.setting.NeedPower = power
	b.owner = -1
	if !compact {
		if err := b.completeConnectedPower(ctx); err != nil {
			return err
		}
	}
	// 紧凑间隙的感应塔由公共 RepairGeometryPower 在最终球面上选位。
	b.zones = planZones(input.request.Plan)
	return nil
}

// placePackedColliderUnits 将成对单元的塔头错开并保留球面上完整的独立物料带。剩余奇数组沿用宽度相同的网格。
func placePackedColliderUnits(modules [][]*placed, compact bool) {
	groups := (len(modules) + 1) / 2
	lo, hi := bounds(modules[0])
	stepX := int(math.Ceil(hi.x-lo.x)) + 2
	const opposeOffset = 41
	const rowSeparation = 14
	stepY := opposeOffset + rowSeparation
	columns, longest := 1, math.MaxInt
	for x := 1; x <= groups; x++ {
		y := (groups + x - 1) / x
		// 紧凑变体的窄列会优先形成超过赤道单带高度的长条。预留边缘余量，实际纬带由公共定位核验。
		if compact && y*stepY > 155 {
			continue
		}
		span := max(x*stepX, y*stepY)
		if span < longest {
			columns, longest = x, span
		}
	}
	for i, members := range modules {
		pair := i / 2
		x, y := float64(pair%columns*stepX), float64(pair/columns*stepY)
		if i%2 == 1 {
			rotatePlacedQuarter(members, 2)
			x += math.Round(lo.x + hi.x)
			y += opposeOffset
		}
		shift(members, x, y, 0)
	}
}

// buildPackedColliderUnit 使用同一闭合制造单元和塔库存，以所选几何连接真实供需口。
func (b *builder) buildPackedColliderUnit(p packedColliderPlan, config contract.StationConfig, compact bool) error {
	g, err := shortRackPrototypes[2310]()
	if err != nil {
		return err
	}
	if g == nil || !g.hasCorridor {
		return packedColliderError("缺少四个真实机器槽")
	}
	rails := []int{slices.Index(p.colliderRecipe.Items, packedContainer), slices.Index(p.colliderRecipe.Items, packedHeavy),
		slices.Index(p.colliderRecipe.Items, packedIron)}
	b.owner = p.colliderOwner
	begin := len(b.all)
	machineLine, err := b.buildShortMachineRack(p.collider, p.colliderRecipe, packedCollidersPerUnit, shortRackPlan{
		geometry: g, rails: rails, paired: true, pitch: max(6, g.pitch+1), outerOutput: !compact, outerInput: -1, corridor: !compact,
		compactCollider: compact,
	})
	if err != nil {
		return err
	}
	if compact {
		if err := b.buildCompactColliderReturns(machineLine); err != nil {
			return err
		}
	}
	machineLine.packedInput = packedHeavy
	b.closePackedTrackTails(machineLine, begin)
	facts, err := loadAssemblyFacts()
	if err != nil {
		return err
	}
	if _, err = b.finishMachineTracks(machineLine, facts.geometry[p.collider.MachineType], config.Mode, 0, true, begin); err != nil {
		return err
	}
	heavy, particle, iron := machineLine.inputs[rails[1]][0], machineLine.inputs[rails[0]][0], machineLine.inputs[rails[2]][0]
	b.owner = -1
	feeds, out, err := b.buildPackedColliderHead(heavy.a.y, compact)
	if err != nil {
		return err
	}
	join := b.joinPackedColliderBelts
	towerX := -16.
	productSlot, containerSlot, doseSlot := 8, 9, 11
	if compact {
		join = b.joinCompactColliderBelts
		towerX = -12
		productSlot, containerSlot, doseSlot = 7, 2, 10
	}
	join(out, heavy)
	tower := b.createStation(vector{x: towerX, y: heavy.a.y}, []stationItem{
		{id: packedHeavy}, {id: packedContainer}, {id: packedOre}, {id: packedDose}, {id: packedProduct, provide: true},
	}, config)
	tower.record.Parameters[328] = 1
	for i := range 12 {
		tower.record.Parameters[192+4*i], tower.record.Parameters[193+4*i] = 0, 0
	}
	for _, in := range feeds {
		side := math.Copysign(1, in.a.y-heavy.a.y)
		slot, compactSlot := 1, 11
		if side < 0 {
			slot, compactSlot = 7, 9
		}
		if compact {
			slot = compactSlot
		}
		stub := b.packedColliderStationPort(tower, slot, packedHeavy, p.colliderOwner, 1, exact.Int(1800))
		outerY := in.a.y + side*1.5
		if compact {
			join(stub, in, vector{-7.5, stub.a.y, 0}, vector{-7.5, outerY, 0}, vector{in.a.x, outerY, 0})
		} else {
			join(stub, in, vector{stub.a.x, outerY, 0}, vector{in.a.x, outerY, 0})
		}
	}
	product := b.packedColliderStationPort(tower, productSlot, packedProduct, p.colliderOwner, 0, exact.Mul(exact.Int(24), exact.Int(15)))
	if compact {
		join(machineLine.outputs[0][0], product, vector{product.a.x, -5, 0})
	} else {
		join(machineLine.outputs[0][0], product, vector{product.a.x, -5, 0}, vector{product.a.x, -3, 2},
			vector{product.a.x, 0, 2}, vector{product.a.x, 1, 1})
	}
	containers := b.packedColliderStationPort(tower, containerSlot, packedContainer, p.colliderOwner, 2, exact.Mul(exact.Int(24), exact.Int(30)))
	if compact {
		join(containers, particle, vector{containers.a.x, 12, 1}, vector{-10, 12, 3}, vector{-6, 12, 3},
			vector{-5, 5, 3}, vector{-2, 5, 2}, vector{-1, 5, 1})
	} else {
		join(containers, particle, vector{-11, 5, 0}, vector{-9, 5, 2}, vector{-2, 5, 2}, vector{-1, 5, 1})
	}
	b.owner = p.furnaceOwner
	furnaceStart := len(b.all)
	// 炉与既有单件接驳共享同一地面模板；密铺仍用自己的球面、占用及货物终检。
	candidatePolicy := b.policy
	groundPolicy := *candidatePolicy
	groundPolicy.density = densityStandard
	b.policy = &groundPolicy
	furnace, err := b.buildLine(p.furnace, p.furnaceRecipe, 2, config.Mode, 0, true)
	b.policy = candidatePolicy
	if err != nil {
		return err
	}
	if candidatePolicy.density == densityDense {
		for _, m := range furnace.machines {
			m.densityPattern = "single-row"
		}
	}
	rotatePlacedQuarter(b.all[furnaceStart:], 2)
	shift(b.all[furnaceStart:], -1, 20, 0)
	firstIn, firstOut := furnace.inputs[0][0], furnace.outputs[0][0]
	b.owner = -1
	ore := b.packedColliderStationPort(tower, 0, packedOre, p.furnaceOwner, 3, exact.Int(720))
	join(ore, firstIn, vector{ore.a.x, 11, 0}, vector{ore.a.x, 14, 3}, vector{ore.a.x, 21, 3}, vector{1, 21, 3},
		vector{1, 21, 2}, vector{1, 20, 1}, vector{0, 20, 0})
	join(firstOut, iron, vector{0, firstOut.a.y, 0}, vector{0, iron.a.y + 1, 0}, vector{-1, iron.a.y + 1, 0}, vector{-1, iron.a.y, 0})
	dose := b.packedColliderStationPort(tower, doseSlot, packedDose, p.colliderOwner, 4, exact.Int(96))
	doseBegin := b.make(2003, 1, 4, 1)
	doseTail := doseBegin
	for y := 5.; y <= 19; y++ {
		next := b.make(2003, 1, y, 1)
		connect(doseTail, next)
		doseTail = next
	}
	doseEnd := b.make(2003, -2, 20, 1)
	b.joinPackedColliderBelts(doseTail, doseEnd, vector{-2, 19, 1})
	if compact {
		join(dose, doseBegin, vector{-7, 6, 1}, vector{-5, 6, 4.25}, vector{-5, 3, 4.25}, vector{-2, 3, 3}, vector{0, 3, 2}, vector{1, 3, 1})
	} else {
		join(dose, doseBegin, vector{-11, 7, 0}, vector{-8, 7, 3}, vector{-7, 7, 3},
			vector{-7, 3, 3}, vector{-2, 3, 3}, vector{0, 3, 2}, vector{1, 3, 1})
	}
	machineLine.coaterInput, furnace.coaterInput = dose, dose
	return nil
}

func (b *builder) packedColliderStationPort(tower *placed, slot, item, owner, stock int, rate materialRate) *placed {
	a := denseStationOuter(tower.a, slot)
	head := b.make(2003, a.x, a.y, a.z)
	b.connectStationRadialPort(tower, head, slot, item, owner, rate, stock)
	return head
}

func (b *builder) buildPackedColliderHead(y float64, compact bool) ([2]*placed, *placed, error) {
	var feeds [2]*placed
	profile, err := loadSplitterPortProfile(38)
	if err != nil {
		return feeds, nil, err
	}
	// 普通端口的实物余量同样用于密铺，保持已验证的集装头轴线。
	advance, spacing := (&builder{policy: &assemblyPolicy{density: densityStandard}}).splitterGateSpacing()
	if compact {
		// 加长出壳过渡段以保留球面投影后的连续带段净空。
		spacing += .12
	}
	x := -4.
	gate := b.make(2020, x, y, 0)
	gate.record.ModelIndex, gate.record.Yaw, gate.record.Yaw2 = 38, 0, 0
	gate.record.Parameters = make([]int32, 6)
	lead := func(slot int8, input bool) []*placed {
		points := splitterGatePortOffsets(profile, slot, 0, input, advance, spacing)
		for i := range points {
			points[i].x += x
			points[i].y += y
		}
		return b.byPath(points)
	}
	for i, slot := range []int8{0, 2} {
		in := lead(slot, true)
		tip := in[len(in)-1]
		tip.output, tip.record.OutputToSlot = gate, slot
		sign := math.Copysign(1, in[0].a.y-y)
		p := b.make(packedPiler, x, in[0].a.y+1.5*sign, 0)
		p.record.ModelIndex = 257
		p.record.Yaw = machineDirectYaw(0, -sign)
		p.record.Yaw2 = p.record.Yaw
		in[0].input, in[0].record.InputFromSlot = p, 0
		entry := b.make(2003, x, p.a.y+1.5*sign, 0)
		entry.output, entry.record.OutputToSlot = p, 1
		p.record.InputToSlot = 1
		feeds[i] = entry
	}
	out := lead(1, false)
	out[0].input, out[0].record.InputFromSlot = gate, 1
	return feeds, out[len(out)-1], nil
}

func (b *builder) joinPackedColliderBelts(start, end *placed, bends ...vector) {
	points := append(append([]vector{start.a}, bends...), end.a)
	previous := start
	for i := 1; i < len(points); i++ {
		if points[i] == points[i-1] {
			continue
		}
		nodes := colliderSpacedRun(points[i-1], points[i])
		last := len(nodes)
		if i == len(points)-1 {
			last--
		}
		if last > 1 {
			segment := b.byPath(nodes[1:last])
			connect(previous, segment[0])
			previous = segment[len(segment)-1]
		}
	}
	connect(previous, end)
}

func (b *builder) closePackedTrackTails(l *line, begin int) {
	taps := map[*placed]bool{}
	for _, p := range b.all[begin:] {
		if p.record.ItemID == 2014 {
			taps[p.input] = true
		}
	}
	removed := map[*placed]bool{}
	for i, track := range l.inputs {
		tail := len(track) - 1
		for tail > 0 && !taps[track[tail]] {
			tail--
		}
		for _, node := range track[tail+1:] {
			removed[node] = true
		}
		track[tail].output = nil
		l.inputs[i] = track[:tail+1]
	}
	b.all = slices.DeleteFunc(b.all, func(p *placed) bool { return removed[p] })
}
