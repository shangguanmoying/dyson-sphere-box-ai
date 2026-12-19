package build

// 文件职责：合成实物炉与装配机共轨单元。每种物料的带、槽、取放锚点在装配时确定。

import (
	"cmp"
	"math"
	"slices"
)

const (
	directFoundryFurnace   = 2319
	directFoundryAssembler = 2318
	directFoundryOre       = 1001
	directFoundryRock      = 1005
	directFoundryIron      = 1101
	directFoundrySteel     = 1103
	directFoundryBrick     = 1108
	directFoundryOutput    = 1131
	directFoundrySpray     = 1143
)

const (
	foundryTileFurnaceStart   = 2.2
	foundryTileFurnacePitch   = 2.38
	foundryTileAssemblerStart = 1.90
	foundryTileAssemblerPitch = 3.10
	foundryTileBeltStep       = 1.78
	foundryTilePhase          = .30
)

type foundryTileFrame struct {
	x, y         float64
	signX, signY float64
}

func (f foundryTileFrame) point(x, y, z float64) vector {
	return vector{f.x + f.signX*x, f.y + f.signY*y, z}
}

type directFoundryTile struct {
	frame                                    foundryTileFrame
	ore, rock, brickTail, steelTail, product *placed
	dose                                     [3]*placed
}

type directFoundryPlan struct {
	owners               [4]int // 铁块、钢材、石材、地基
	furnaces, assemblers int
	unitProduct          materialRate
}

// directFoundryLine 保留原型臂指向的真实取放位置，带节按最长合法直段插值。
func (b *builder) directFoundryLine(frame foundryTileFrame, y, z float64, stops ...float64) []*placed {
	points := []vector{frame.point(stops[0], y, z)}
	for i := 1; i < len(stops); i++ {
		left, right := stops[i-1], stops[i]
		if math.Abs(left-right) < 1e-7 {
			continue
		}
		segments := int(math.Ceil(math.Abs(right-left) / foundryTileBeltStep))
		for j := 1; j <= segments; j++ {
			x := left + (right-left)*float64(j)/float64(segments)
			points = append(points, frame.point(x, y, z))
		}
	}
	return b.byPath(points)
}

func (b *builder) directFoundryMachine(p machineDirectPrototype, item, recipe, mode int, position vector) *placed {
	m := b.make(item, position.x, position.y, position.z)
	m.record.Yaw, m.record.Yaw2 = 0, 0
	m.record.RecipeID = int16(recipe)
	m.record.Parameters = []int32{int32(mode)}
	m.layoutFootprint = p.footprint
	if b.policy != nil && b.policy.density == densityDense {
		m.densityPattern = "single-row"
	}
	return m
}

// directFoundryAttach 从实体面槽选择取放端，绑定到该纯料带的原版货物曲线。
func (b *builder) directFoundryAttach(model machineDirectPrototype, m *placed, rail []*placed, rank, item int, output bool) {
	y, z := rail[0].a.y, rail[0].a.z
	sign := math.Copysign(1, y-m.a.y)
	var choices []int
	for index, p := range model.slots[0] {
		if sign*p.dy > .99 {
			choices = append(choices, index)
		}
	}
	slices.SortFunc(choices, func(i, j int) int { return cmp.Compare(model.slots[0][i].x, model.slots[0][j].x) })
	index := choices[rank+1]
	slot := model.slots[0][index]
	point := vector{m.a.x + slot.x, m.a.y + slot.y, m.a.z}
	cargo := vector{point.x, y, z}
	near := rail[0]
	for _, belt := range rail[1:] {
		if math.Abs(belt.a.x-cargo.x) < math.Abs(near.a.x-cargo.x) {
			near = belt
		}
	}
	reach := int(math.Round(math.Abs(point.y - cargo.y)))
	yaw := machineDirectYaw(0, point.y-cargo.y)
	var arm *placed
	if output {
		yaw = machineDirectYaw(0, cargo.y-point.y)
		arm = b.makeMachineDirectArm(m, near, point, cargo, yaw, yaw, index, -1, reach, item)
	} else {
		arm = b.makeMachineDirectArm(near, m, cargo, point, yaw, yaw, -1, index, reach, item)
	}
	cargo.z += .15 / 1.3333333
	setDenseCargoTarget(arm, near, rail, cargo, output)
}

func (b *builder) directFoundryCoater(frame foundryTileFrame, rail []*placed, x, y float64) *placed {
	point := frame.point(x, y, 0)
	coater := b.make(2313, point.x, point.y, point.z)
	coater.record.Yaw = machineDirectYaw(frame.signX, 0)
	coater.record.Yaw2 = coater.record.Yaw
	coater.record.OutputToSlot, coater.record.InputFromSlot = 14, 15
	coater.record.OutputFromSlot, coater.record.InputToSlot = 15, 14
	for _, belt := range rail {
		if belt.a == point {
			pose := frame.point(x-1, y, 1)
			return b.make(2003, pose.x, pose.y, pose.z)
		}
	}
	panic("in-line spray host missing")
}

// buildDirectFoundryTile 先铺面向同一连续轨的设备。钢和砖在原地沿取料顺序注入，工序间不经过通用接线器。
func (b *builder) buildDirectFoundryTile(p directFoundryPlan, models []machineDirectPrototype, frame foundryTileFrame) (directFoundryTile, error) {
	const (
		rockY        = 0.
		brickY       = 3.50
		productY     = 7.10
		steelY       = 7.64
		steelIronY   = 11.14
		furnaceIronY = 12.07
		oreY         = 15.57
	)
	furnaceLast := foundryTileFurnaceStart + float64(p.furnaces-1)*foundryTileFurnacePitch
	assemblerLast := foundryTileAssemblerStart + float64(p.assemblers-1)*foundryTileAssemblerPitch
	if p.furnaces != 5 || p.assemblers != 3 {
		return directFoundryTile{}, quadrantError("实物共轨需要 3→2 和 2→1+余量的能力分段")
	}
	b.owner = p.owners[0]
	ore := b.directFoundryLine(frame, oreY, 0, 0, 1, 2, furnaceLast+.18)
	ironOut := b.directFoundryLine(frame, furnaceIronY, 0, furnaceLast+.18, -.55)
	oreDose := b.directFoundryCoater(frame, ore, 1, oreY)
	b.owner = p.owners[1]
	iron := b.directFoundryLine(frame, steelIronY, 0, 0, 1, 2, furnaceLast+foundryTilePhase+.18)
	steel := b.directFoundryPartition(frame, steelY, furnaceLast, models[0].slots[0][2].x)
	ironDose := b.directFoundryCoater(frame, iron, 1, steelIronY)
	b.joinCompactColliderBelts(ironOut[len(ironOut)-1], iron[0], frame.point(-1.35, furnaceIronY, 0), frame.point(-1.35, steelIronY, 0))
	b.owner = p.owners[2]
	rock := b.directFoundryLine(frame, rockY, 0, 0, 1, 2, furnaceLast+foundryTilePhase+.18)
	brick := b.directFoundryPartition(frame, brickY, furnaceLast, models[0].slots[0][2].x)
	rockDose := b.directFoundryCoater(frame, rock, 1, rockY)
	b.owner = p.owners[3]
	product := b.directFoundryLine(frame, productY, 0, assemblerLast+.98, .40)
	rankSign := int(frame.signX)
	for i := range p.furnaces {
		x := foundryTileFurnaceStart + float64(i)*foundryTileFurnacePitch
		branch := 0
		if i >= 2 {
			branch = 1
		}
		outRank := rankSign * [5]int{1, -1, 1, 0, 0}[i]
		for _, stage := range []struct {
			owner, recipe, inputItem, outputItem, outRank int
			rowY, phase                                   float64
			in, out                                       []*placed
		}{
			{p.owners[0], 1, directFoundryOre, directFoundryIron, 0, oreY - 1.75, 0, ore, ironOut},
			{p.owners[1], 63, directFoundryIron, directFoundrySteel, outRank, steelY + 1.75, foundryTilePhase, iron, steel[branch]},
			{p.owners[2], 4, directFoundryRock, directFoundryBrick, outRank, 1.75, foundryTilePhase, rock, brick[branch]},
		} {
			b.owner = stage.owner
			m := b.directFoundryMachine(models[0], directFoundryFurnace, stage.recipe, 1, frame.point(x+stage.phase, stage.rowY, 0))
			b.directFoundryAttach(models[0], m, stage.in, 0, stage.inputItem, false)
			b.directFoundryAttach(models[0], m, stage.out, stage.outRank, stage.outputItem, true)
		}
	}
	b.owner = p.owners[3]
	for i := range p.assemblers {
		x := foundryTileAssemblerStart + float64(i)*foundryTileAssemblerPitch
		m := b.directFoundryMachine(models[1], directFoundryAssembler, 112, 0, frame.point(x, 5.32, 0))
		branch, intakeRank := 0, 0
		if i > 0 {
			branch = 1
		}
		if i == 2 {
			intakeRank = -rankSign
		}
		b.directFoundryAttach(models[1], m, brick[branch], intakeRank, directFoundryBrick, false)
		b.directFoundryAttach(models[1], m, steel[branch], intakeRank, directFoundrySteel, false)
		b.directFoundryAttach(models[1], m, product, rankSign, directFoundryOutput, true)
	}
	return directFoundryTile{frame, ore[0], rock[0], brick[0][len(brick[0])-1], steel[0][len(steel[0])-1], product[len(product)-1], [3]*placed{rockDose, ironDose, oreDose}}, nil
}

// directFoundryPartition 将同轴的钢或石材切成两条实际独立轨。远段的三台炉只能喂两台满载装配机；近段的两台炉先喂一台再交余量。
func (b *builder) directFoundryPartition(frame foundryTileFrame, y, last, slot float64) [2][]*placed {
	first, far := foundryTileFurnaceStart+foundryTilePhase, last+foundryTilePhase
	return [2][]*placed{
		b.directFoundryLine(frame, y, 0, first+foundryTileFurnacePitch-slot+.25, .40),
		b.directFoundryLine(frame, y, 0, far+.25, foundryTileAssemblerStart+foundryTileAssemblerPitch-.18),
	}
}
