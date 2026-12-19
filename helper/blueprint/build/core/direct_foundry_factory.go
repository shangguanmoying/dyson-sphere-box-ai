package build

// 文件职责：将径向星际塔、四个闭合产能块、两台余量装配和分层短接合成一个独立整厂。

import (
	"context"
	"math"

	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/utils/exact"
)

const (
	directFoundryKind  = "production-stations-direct-foundry"
	directFoundryHeadX = 4.30
	directFoundrySeamY = 1.36
)

// buildDirectFoundryFactory 根据四个单件矿切口布置相向的炉片。径向首尾遵守原生塔口。
func (b *builder) buildDirectFoundryFactory(ctx context.Context, p directFoundryPlan, config contract.StationConfig) error {
	models, err := b.machineDirectPrototypes([]int{directFoundryFurnace, directFoundryAssembler})
	if err != nil {
		return err
	}
	b.owner = -1
	tower := b.createStation(vector{}, []stationItem{{id: directFoundryOre}, {id: directFoundryRock}, {id: directFoundryOutput, provide: true}, {id: directFoundrySpray}}, config)
	tower.record.Parameters[328] = 1
	for slot := range 12 {
		base := 192 + 4*slot
		tower.record.Parameters[base], tower.record.Parameters[base+1] = 0, 0
	}
	for _, side := range []struct {
		sign          float64
		ore, rock     [2]int
		product, dose int
	}{
		{1, [2]int{0, 2}, [2]int{11, 3}, 1, 10},
		{-1, [2]int{6, 8}, [2]int{5, 9}, 7, 4},
	} {
		var tiles [2]directFoundryTile
		for i, signX := range []float64{side.sign, -side.sign} {
			if err := ctx.Err(); err != nil {
				return err
			}
			frame := foundryTileFrame{x: directFoundryHeadX * signX, y: directFoundrySeamY * side.sign, signX: signX, signY: side.sign}
			tile, err := b.buildDirectFoundryTile(p, models, frame)
			if err != nil {
				return err
			}
			tiles[i] = tile
			b.owner = -1
			ore := b.packedColliderStationPort(tower, side.ore[i], directFoundryOre, p.owners[0], 1, exact.Int(int64(360*p.furnaces)))
			y := side.sign
			b.joinCompactColliderBelts(ore, tile.ore, vector{ore.a.x, 4.62 * y, 4.1}, vector{ore.a.x, 10.75 * y, 4.1},
				vector{2.02 * signX, 14.75 * y, 1}, vector{2.67 * signX, tile.ore.a.y, 0})
			rock := b.packedColliderStationPort(tower, side.rock[i], directFoundryRock, p.owners[2], 2, exact.Int(int64(360*p.furnaces)))
			b.joinCompactColliderBelts(rock, tile.rock)
		}
		b.owner = -1
		product := b.packedColliderStationPort(tower, side.product, directFoundryOutput, p.owners[3], 0, exact.Mul(exact.Int(2), p.unitProduct))
		dose := b.packedColliderStationPort(tower, side.dose, directFoundrySpray, p.owners[0], 4, exact.Int(int64(36*p.furnaces)))
		b.buildDirectFoundryWing(p, models[1], tiles, product, dose)
	}
	b.owner = -1
	return nil
}

func (b *builder) extendDirectFoundryRail(head *placed, end vector) []*placed {
	tail := b.make(2003, end.x, end.y, end.z)
	b.joinCompactColliderBelts(head, tail)
	var row []*placed
	for belt := head; belt != nil; belt = belt.output {
		row = append(row, belt)
	}
	return row
}

// buildDirectFoundryWing 在两条共轨取料末端从相向的独立货路接收余量。成品在补量机旁的外廊回塔。
func (b *builder) buildDirectFoundryWing(p directFoundryPlan, model machineDirectPrototype, tiles [2]directFoundryTile, product, dose *placed) {
	first, second := tiles[0], tiles[1]
	frame := first.frame
	xSign, ySign := frame.signX, frame.signY
	point := func(x, y, z float64) vector { return vector{xSign * x, ySign * y, z} }
	b.owner = p.owners[3]
	seam := math.Abs(frame.y)
	bonus := b.directFoundryMachine(model, directFoundryAssembler, 112, 0, point(0, seam+5.32, 0))
	for _, tile := range tiles {
		face := int(tile.frame.signX)
		endX := float64(face) * (model.slots[0][2].x - .25)
		brick := b.extendDirectFoundryRail(tile.brickTail, vector{endX, tile.brickTail.a.y, 0})
		steel := b.extendDirectFoundryRail(tile.steelTail, vector{endX, tile.steelTail.a.y, 0})
		b.directFoundryAttach(model, bonus, brick, face, directFoundryBrick, false)
		b.directFoundryAttach(model, bonus, steel, face, directFoundrySteel, false)
	}
	returnY, returnZ := math.Abs(first.product.a.y), first.product.a.z
	returns := b.extendDirectFoundryRail(first.product, point(0, returnY, returnZ))
	b.directFoundryAttach(model, bonus, returns, 0, directFoundryOutput, true)
	b.owner = -1
	jointPosition := point(-2.38, returnY, returnZ)
	joint := b.make(2003, jointPosition.x, jointPosition.y, jointPosition.z)
	b.joinCompactColliderBelts(returns[len(returns)-1], joint)
	b.joinCompactColliderBelts(second.product, joint, point(-3.75, returnY, returnZ), point(-3.30, returnY+1.09, returnZ+1.2), point(-2.38, returnY+1.14, returnZ+1.2))
	b.joinCompactColliderBelts(joint, product, point(-2.38, returnY-1.96, 1.5), point(-2.38, 4.66, 1.5), point(0, 4.62, 1.5))
	// 两条供剂塔口各穿过同纬侧的六个实际喷点，以外缘短桥接通两列。
	b.joinCompactColliderBelts(dose, first.dose[0], point(math.Abs(frame.x), .42, 1))
	last := first.dose[0]
	for _, host := range append(first.dose[1:], second.dose[2], second.dose[1], second.dose[0]) {
		b.joinCompactColliderBelts(last, host)
		last = host
	}
}

func directFoundryPlanFor(input *PreparedInput) (directFoundryPlan, bool) {
	var p directFoundryPlan
	s := input.request.Setting
	if s.BeltLv != 3 || s.InserterLv != 4 || s.StationInputPilerLevel > 1 ||
		s.SmelterOtherSpace != 0 || s.WorkbenchOtherSpace != 0 {
		return p, false
	}
	q, err := planStationQuadrants(input)
	if err != nil || len(q.order) != 4 {
		return p, false
	}
	copy(p.owners[:], q.order)
	for i, recipe := range []int16{1, 63, 4, 112} {
		process := input.request.productions[p.owners[i]]
		stage := directFoundryRecipes[recipe]
		mode, points := stage.mode, 4
		if i == 3 {
			mode, points = -1, 0
		}
		if process.Capacity == nil || process.MachineID != stage.machine || process.RecipeID != int(recipe) || process.ProductionMode != mode || process.IncreasePoints != points {
			return p, false
		}
		if i == 0 {
			p.furnaces = process.MachineCount / 4
		}
		if i < 3 && process.MachineCount != p.furnaces*4 {
			return p, false
		}
		if !exact.Equal(process.facts.ConfiguredGrossOutputs[stage.result], exact.Int(int64(process.MachineCount*stage.output))) {
			return p, false
		}
		for item, rate := range stage.inputs {
			if !exact.Equal(process.facts.ConfiguredGrossInputs[item], exact.Int(int64(process.MachineCount*rate))) {
				return p, false
			}
		}
		if i < 3 && !exact.Equal(process.facts.ConfiguredGrossInputs[directFoundrySpray], exact.Int(int64(6*process.MachineCount))) {
			return p, false
		}
	}
	p.unitProduct = exact.MustQuo(q.target, exact.Int(4))
	p.assemblers = rateFloorCount(exact.MustQuo(p.unitProduct, exact.Int(180)))
	if p.furnaces != 5 || p.assemblers != 3 || !exact.Equal(exact.Int(int64(120*p.furnaces)), p.unitProduct) ||
		input.request.productions[q.sink].MachineCount != p.assemblers*4+2 {
		return p, false
	}
	return p, true
}
