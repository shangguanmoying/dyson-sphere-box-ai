package build

// 文件职责：把四列钛晶石和八列卡西米尔直接合成双条纵列，现场共享取放与供剂。

import (
	"context"
	"slices"

	"DysonSphereBox/utils/exact"
)

const (
	stripPairPitch       = 3.06
	stripPairStart       = 1.20
	stripPairStagger     = .80
	stripPairPhaseGap    = .60
	stripPairOuter       = 1.81
	stripPairCrystal     = 1.82
	stripPairGraphene    = 2.44
	stripPairProduct     = 3.06
	stripPairOppositeRow = 4.88
	stripPairMiddleGap   = 1.3
	stripPairTransverse  = 1.045
	stripPairLead        = -.90
	stripPairRawCoaterX  = .10
)

type stripPairSide struct {
	origin, sign float64
}

func (s stripPairSide) point(x, y, z float64) vector {
	return vector{x, (s.origin + s.sign*y) * stripPairTransverse, z}
}

func stripPairPhaseX() (float64, float64) {
	lastCrystal := stripPairStart + 3*stripPairPitch
	firstCasimir := lastCrystal + stripPairPitch + stripPairPhaseGap
	return lastCrystal, firstCasimir
}

// buildStripTerminalPair 追加实际 48 台下游，并返回可供上级刚体落位的外口。每个纵段的相向两排共用出货轨，三条剂轨跨两个纵段串供。
func (b *builder) buildStripTerminalPair(ctx context.Context, input *PreparedInput, plan stripCasimirPlan) (_ stripUnit, err error) {
	rates, err := terminalStripRates(input, plan)
	if err != nil {
		return stripUnit{}, err
	}
	if input.request.productions[plan.crystal].MachineCount < 16 || input.request.productions[plan.casimir].MachineCount < 32 {
		return stripUnit{}, stripTerminalError("双纵列需要至少 16 台钛晶石和 32 台卡西米尔")
	}
	models, err := b.machineDirectPrototypes([]int{stripTerminalAssembler})
	if err != nil {
		return stripUnit{}, err
	}
	begin, previousOwner := len(b.all), b.owner
	defer func() {
		b.owner = previousOwner
		if err != nil {
			b.all = b.all[:begin]
		}
	}()
	sides := [2]stripPairSide{{sign: 1}, {origin: 2*(stripPairOppositeRow+stripPairOuter) + stripPairMiddleGap, sign: -1}}
	lastCrystal, firstCasimir := stripPairPhaseX()
	lastCasimir := firstCasimir + 7*stripPairPitch
	lowerDoseX := (lastCrystal + firstCasimir) / 2
	upperDoseX := lowerDoseX + stripPairStagger
	grapheneCoaterX := lastCasimir + 1.58
	var ports []stripPort
	for _, s := range sides {
		var built []stripPort
		built, err = b.buildStripPairSide(ctx, plan, rates, models[0], s)
		if err != nil {
			return stripUnit{}, err
		}
		ports = append(ports, built...)
	}
	b.owner = plan.crystal
	rawDoseX := stripPairRawCoaterX - 1
	rawDose := b.stripPairPolyline(
		sides[0].point(rawDoseX, 1.62, 1), sides[0].point(rawDoseX, stripPairGraphene, 1), sides[0].point(rawDoseX, stripPairProduct, 1),
		sides[1].point(rawDoseX, stripPairProduct, 1), sides[1].point(rawDoseX, stripPairGraphene, 1))
	b.owner = plan.casimir
	stageSites := func(s stripPairSide) []vector {
		return []vector{s.point(lowerDoseX, -stripPairOuter, 1), s.point(lowerDoseX, stripPairCrystal, 1),
			s.point(lowerDoseX, 2.35, 1), s.point(upperDoseX, 2.82, 1), s.point(upperDoseX, stripPairOppositeRow+stripPairOuter, 1)}
	}
	second := stageSites(sides[1])
	slices.Reverse(second)
	stagePath := append([]vector{sides[0].point(lowerDoseX, -stripPairOuter-.39, 1)}, stageSites(sides[0])...)
	stageDose := b.stripPairPolyline(append(stagePath, second...)...)
	grapheneDoseX := grapheneCoaterX + 1
	grapheneDose := b.stripPairPolyline(sides[0].point(grapheneDoseX, 1.61, 1),
		sides[0].point(grapheneDoseX, stripPairGraphene, 1), sides[1].point(grapheneDoseX, stripPairGraphene, 1))
	ports = append(ports,
		stripTerminalIn(plan.crystal, stripTerminalDose, exact.Mul(exact.Int(2), rates.crystalDose), rawDose),
		stripTerminalIn(plan.casimir, stripTerminalDose, exact.MustQuo(exact.Mul(exact.Int(2), exact.Add(rates.hydrogen, rates.crystal)), exact.Int(60)), stageDose),
		stripTerminalIn(plan.casimir, stripTerminalDose, exact.MustQuo(exact.Mul(exact.Int(2), rates.graphene), exact.Int(60)), grapheneDose))
	return stripUnit{entities: slices.Clone(b.all[begin:]), ports: ports}, nil
}

func (b *builder) buildStripPairSide(ctx context.Context, plan stripCasimirPlan, rates stripTerminalRates, model machineDirectPrototype, s stripPairSide) ([]stripPort, error) {
	lastCrystal, firstCasimir := stripPairPhaseX()
	lastCasimir := firstCasimir + 7*stripPairPitch
	lowerCoaterX := (lastCrystal+firstCasimir)/2 + 1
	upperCoaterX := lowerCoaterX + stripPairStagger
	grapheneCoaterX := lastCasimir + 1.58
	line := func(y float64, xs ...float64) []*placed {
		rail := b.stripTerminalLine(s.point(0, y, 0).y, 0, xs...)
		if xs[len(xs)-1] < xs[0] {
			for _, node := range rail {
				node.record.Yaw, node.record.Yaw2 = 270, 270
			}
		}
		return rail
	}
	b.owner = plan.crystal
	titanium := line(stripPairGraphene, stripPairLead, stripPairRawCoaterX, lastCrystal+1.03)
	organic := line(stripPairProduct, stripPairLead, stripPairRawCoaterX, lastCrystal+stripPairStagger+.24)
	b.stripPairCoater(s.point(stripPairRawCoaterX, stripPairGraphene, 0), 90)
	b.stripPairCoater(s.point(stripPairRawCoaterX, stripPairProduct, 0), 90)
	crystal := line(stripPairCrystal, stripPairStart-.26, lowerCoaterX, lastCasimir+stripPairStagger+1.03)
	b.owner = plan.casimir
	lowerHydrogen := line(-stripPairOuter, stripPairLead, lowerCoaterX, lastCasimir+.30)
	upperHydrogen := line(stripPairOppositeRow+stripPairOuter, stripPairLead, upperCoaterX, lastCasimir+stripPairStagger+.30)
	graphene := line(stripPairGraphene, grapheneCoaterX+1, grapheneCoaterX, firstCasimir+stripPairStagger-1.05)
	product := line(stripPairProduct, firstCasimir-1.03, lastCasimir+stripPairStagger+1.18)
	b.stripPairCoater(s.point(lowerCoaterX, stripPairCrystal, 0), 90)
	b.stripPairCoater(s.point(lowerCoaterX, -stripPairOuter, 0), 90)
	b.stripPairCoater(s.point(upperCoaterX, stripPairOppositeRow+stripPairOuter, 0), 90)
	b.stripPairCoater(s.point(grapheneCoaterX, stripPairGraphene, 0), 270)
	for col := range 12 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		x := stripPairStart + float64(col)*stripPairPitch
		if col >= 4 {
			x += stripPairPhaseGap
		}
		for row := range 2 {
			center := s.point(x+float64(row)*stripPairStagger, float64(row)*stripPairOppositeRow, 0)
			// 两面上投影重叠的臂用不同的原型槽。共享轨上的货物位置仍逐臂标定。
			crystalSlot, grapheneSlot, productSlot := [2]int{0, 1}[row], [2]int{1, -1}[row], [2]int{-1, 0}[row]
			if col < 4 {
				b.owner = plan.crystal
				m := b.stripTerminalMachine(model, 26, 1, center.x, center.y)
				m.densityPattern = "paired-rows"
				b.stripTerminalArm(model, m, titanium, grapheneSlot, stripTerminalTitanium, false)
				b.stripTerminalArm(model, m, organic, productSlot, stripTerminalOrganic, false)
				b.stripTerminalArm(model, m, crystal, crystalSlot, stripTerminalCrystal, true)
				continue
			}
			b.owner = plan.casimir
			m := b.stripTerminalMachine(model, 28, 0, center.x, center.y)
			m.densityPattern = "paired-rows"
			b.stripTerminalArm(model, m, crystal, crystalSlot, stripTerminalCrystal, false)
			b.stripTerminalArm(model, m, graphene, grapheneSlot, stripTerminalGraphene, false)
			b.stripTerminalArm(model, m, product, productSlot, stripTerminalProduct, true)
			b.stripTerminalArm(model, m, [2][]*placed{lowerHydrogen, upperHydrogen}[row], 0, stripTerminalHydrogen, false)
		}
	}
	priority := stripTerminalIn(plan.casimir, stripTerminalHydrogen, exact.MustQuo(rates.hydrogen, exact.Int(2)), lowerHydrogen)
	// 石墨烯由东向西，使每列 X 较大的下排实际取料窗先经过货物。
	priority.localFirst = true
	return []stripPort{
		stripTerminalIn(plan.crystal, stripTerminalTitanium, rates.titanium, titanium),
		stripTerminalIn(plan.crystal, stripTerminalOrganic, rates.organic, organic),
		priority,
		stripTerminalIn(plan.casimir, stripTerminalHydrogen, exact.MustQuo(rates.hydrogen, exact.Int(2)), upperHydrogen),
		stripTerminalIn(plan.casimir, stripTerminalGraphene, rates.graphene, graphene),
		stripTerminalOut(plan.casimir, stripTerminalProduct, rates.product, product),
	}, nil
}

func (b *builder) stripPairPolyline(sites ...vector) []*placed {
	from := b.make(2003, sites[0].x, sites[0].y, sites[0].z)
	head := from
	for _, p := range sites[1:] {
		to := b.make(2003, p.x, p.y, p.z)
		b.joinCompactColliderBelts(from, to)
		from = to
	}
	var path []*placed
	for node := head; node != nil; node = node.output {
		path = append(path, node)
	}
	return path
}

func (b *builder) stripPairCoater(p vector, yaw float32) {
	c := b.make(2313, p.x, p.y, p.z)
	c.record.Yaw, c.record.Yaw2 = yaw, yaw
	c.record.OutputToSlot, c.record.InputFromSlot = 14, 15
	c.record.OutputFromSlot, c.record.InputToSlot = 15, 14
}
