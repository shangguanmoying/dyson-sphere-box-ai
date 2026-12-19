package build

// 文件职责：按真实面槽构造八台钛晶石和十六台卡西米尔的刚体下游截面。

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

const (
	stripTerminalAssembler = 2303
	stripTerminalTitanium  = 1106
	stripTerminalOrganic   = 1117
	stripTerminalCrystal   = 1118
	stripTerminalHydrogen  = 1120
	stripTerminalGraphene  = 1123
	stripTerminalProduct   = 1126
	stripTerminalDose      = 1143
)

type stripTerminalRates struct {
	titanium, organic, crystal, graphene, hydrogen, product, crystalDose, casimirDose materialRate
}

func stripTerminalError(reason string, args ...any) error {
	return &blueprint.Error{Code: "GEN_E_PORT_UNVERIFIED", Message: "卡西米尔下游块：" + fmt.Sprintf(reason, args...)}
}

// terminalStripRates 只接受可信量化中的八比十六整数切口。氢端是毛需求，上游独占本地产氢的分配。
func terminalStripRates(input *PreparedInput, plan stripCasimirPlan) (stripTerminalRates, error) {
	var rates stripTerminalRates
	if input == nil || input.request.Setting.UseMixed || input.request.Setting.BeltLv != 3 || input.request.Setting.InserterLv != 4 || !input.request.Setting.NeedCoaterNet {
		return rates, stripTerminalError("要求纯料 Mk.III 带、白爪和现场喷涂")
	}
	ps := input.request.productions
	if plan.crystal < 0 || plan.crystal >= len(ps) || plan.casimir < 0 || plan.casimir >= len(ps) || plan.crystal == plan.casimir {
		return rates, stripTerminalError("缺少独立钛晶石和卡西米尔产线")
	}
	crystal, casimir := ps[plan.crystal], ps[plan.casimir]
	for _, stage := range []struct {
		process      productionLine
		recipe, mode int
		minimumCount int
	}{{crystal, 26, 1, 8}, {casimir, 28, 0, 16}} {
		p := stage.process
		if p.MachineID != stripTerminalAssembler || p.RecipeID != stage.recipe || p.ProductionMode != stage.mode || p.IncreasePoints != 4 || p.Capacity == nil ||
			p.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad || p.MachineCount < stage.minimumCount {
			return rates, stripTerminalError("工序 %d 的机型、喷涂或毛流切口不符", stage.recipe)
		}
	}
	crystalScale, casimirScale := exact.Frac(8, int64(crystal.MachineCount)), exact.Frac(16, int64(casimir.MachineCount))
	rates.titanium = exact.Mul(crystal.facts.ConfiguredGrossInputs[stripTerminalTitanium], crystalScale)
	rates.organic = exact.Mul(crystal.facts.ConfiguredGrossInputs[stripTerminalOrganic], crystalScale)
	rates.crystal = exact.Mul(crystal.facts.ConfiguredGrossOutputs[stripTerminalCrystal], crystalScale)
	rates.graphene = exact.Mul(casimir.facts.ConfiguredGrossInputs[stripTerminalGraphene], casimirScale)
	rates.hydrogen = exact.Mul(casimir.facts.ConfiguredGrossInputs[stripTerminalHydrogen], casimirScale)
	rates.product = exact.Mul(casimir.facts.ConfiguredGrossOutputs[stripTerminalProduct], casimirScale)
	rates.crystalDose = exact.Mul(crystal.facts.ConfiguredGrossInputs[stripTerminalDose], crystalScale)
	rates.casimirDose = exact.Mul(casimir.facts.ConfiguredGrossInputs[stripTerminalDose], casimirScale)
	crystalDemand := exact.Mul(casimir.facts.ConfiguredGrossInputs[stripTerminalCrystal], casimirScale)
	for _, pair := range [][2]materialRate{{rates.titanium, exact.Int(540)}, {rates.organic, exact.Int(180)}, {rates.crystal, exact.Int(180)}, {crystalDemand, exact.Int(180)}, {rates.graphene, exact.Int(360)}, {rates.hydrogen, exact.Int(2160)}, {rates.product, exact.Int(225)}, {rates.crystalDose, exact.Int(12)}, {rates.casimirDose, exact.Int(45)}} {
		if !exact.IsPositive(pair[0]) || !exact.Equal(pair[0], pair[1]) {
			return rates, stripTerminalError("实际毛流 %s 与截面能力 %s 不符", pair[0], pair[1])
		}
	}
	return rates, nil
}

// buildStripTerminal 构造原地可移动的实物截面。外口均位于本地喷涂上游或成品下游。
// 供剂用两个独立外口记账，分别覆盖原有机/钛块二宿主与两氢/石墨烯/钛晶石四宿主。
func (b *builder) buildStripTerminal(ctx context.Context, input *PreparedInput, plan stripCasimirPlan) (_ stripUnit, err error) {
	rates, err := terminalStripRates(input, plan)
	if err != nil {
		return stripUnit{}, err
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
	const (
		pitch      = 3.07
		start      = 2.20
		offset     = .80
		upper      = 5.56
		crystalRow = 9.76
		coaterX    = .55
		leadX      = -.90
		lowH2Y     = 1.85
		crystalY   = 2.47
		grapheneY  = 3.09
		highH2Y    = 3.71
		productY   = 7.38
		localOutY  = 7.93
		titaniumY  = 11.59
		organicY   = 12.16
		returnX    = -.98
	)
	last := start + 7*pitch
	b.owner = plan.casimir
	h2low := b.stripTerminalLine(lowH2Y, 0, leadX, coaterX, last+.35)
	crystalIn := b.stripTerminalLine(crystalY, 0, returnX, coaterX, last+offset+1.03)
	graphene := b.stripTerminalLine(grapheneY, 0, leadX, coaterX, last+1.03)
	h2high := b.stripTerminalLine(highH2Y, 0, leadX, coaterX, last+offset+.35)
	productLow := b.stripTerminalLine(-1.82, 0, last+.35, .55, leadX)
	productHigh := b.stripTerminalLine(productY, 0, last+offset+.35, .55, leadX)
	casimirDose := b.stripTerminalDose(coaterX, 1.10, []float64{lowH2Y, crystalY, grapheneY, highH2Y})
	b.owner = plan.crystal
	titanium := b.stripTerminalLine(titaniumY, 0, leadX, coaterX, last+.35)
	organic := b.stripTerminalLine(organicY, 0, leadX, coaterX, last+1.03)
	crystalOut := b.stripTerminalLine(localOutY, 0, last+.35, .15)
	crystalDose := b.stripTerminalDose(coaterX, titaniumY-.88, []float64{titaniumY, organicY})
	b.joinCompactColliderBelts(crystalOut[len(crystalOut)-1], crystalIn[0],
		vector{returnX, localOutY, 1.85}, vector{returnX, crystalY + 1.09, 1.85})
	model := models[0]
	for col := range 8 {
		if err := ctx.Err(); err != nil {
			return stripUnit{}, err
		}
		x := start + float64(col)*pitch
		b.owner = plan.crystal
		m := b.stripTerminalMachine(model, 26, 1, x, crystalRow)
		b.stripTerminalArm(model, m, titanium, 0, stripTerminalTitanium, false)
		b.stripTerminalArm(model, m, organic, 1, stripTerminalOrganic, false)
		b.stripTerminalArm(model, m, crystalOut, 0, stripTerminalCrystal, true)
		b.owner = plan.casimir
		m = b.stripTerminalMachine(model, 28, 0, x, 0)
		b.stripTerminalArm(model, m, h2low, 0, stripTerminalHydrogen, false)
		b.stripTerminalArm(model, m, crystalIn, -1, stripTerminalCrystal, false)
		b.stripTerminalArm(model, m, graphene, 1, stripTerminalGraphene, false)
		b.stripTerminalArm(model, m, productLow, 0, stripTerminalProduct, true)
		m = b.stripTerminalMachine(model, 28, 0, x+offset, upper)
		b.stripTerminalArm(model, m, h2high, 0, stripTerminalHydrogen, false)
		b.stripTerminalArm(model, m, crystalIn, 1, stripTerminalCrystal, false)
		b.stripTerminalArm(model, m, graphene, -1, stripTerminalGraphene, false)
		b.stripTerminalArm(model, m, productHigh, 0, stripTerminalProduct, true)
	}
	preferredHydrogen := stripTerminalIn(plan.casimir, stripTerminalHydrogen, exact.MustQuo(rates.hydrogen, exact.Int(2)), h2high)
	// 上排石墨烯取料窗在每一列的共轨上先到。上级可在这条氢路接自产优先门。
	preferredHydrogen.localFirst = true
	return stripUnit{entities: slices.Clone(b.all[begin:]), ports: []stripPort{
		stripTerminalIn(plan.crystal, stripTerminalTitanium, rates.titanium, titanium),
		stripTerminalIn(plan.crystal, stripTerminalOrganic, rates.organic, organic),
		stripTerminalIn(plan.casimir, stripTerminalHydrogen, exact.MustQuo(rates.hydrogen, exact.Int(2)), h2low),
		preferredHydrogen,
		stripTerminalIn(plan.casimir, stripTerminalGraphene, rates.graphene, graphene),
		stripTerminalIn(plan.crystal, stripTerminalDose, rates.crystalDose, crystalDose),
		stripTerminalIn(plan.casimir, stripTerminalDose, rates.casimirDose, casimirDose),
		stripTerminalOut(plan.casimir, stripTerminalProduct, exact.MustQuo(rates.product, exact.Int(2)), productLow),
		stripTerminalOut(plan.casimir, stripTerminalProduct, exact.MustQuo(rates.product, exact.Int(2)), productHigh),
	}}, nil
}

func stripTerminalIn(owner, item int, rate materialRate, rail []*placed) stripPort {
	return stripPort{owner: owner, item: item, input: true, rate: rate, tip: rail[0], inner: rail[1]}
}

func stripTerminalOut(owner, item int, rate materialRate, rail []*placed) stripPort {
	return stripPort{owner: owner, item: item, rate: rate, tip: rail[len(rail)-1], inner: rail[len(rail)-2]}
}

func (b *builder) stripTerminalLine(y, z float64, xs ...float64) []*placed {
	points := []vector{{xs[0], y, z}}
	for i := 1; i < len(xs); i++ {
		from, to := xs[i-1], xs[i]
		segments := max(1, int(math.Ceil(math.Abs(to-from)/1.78)))
		for step := 1; step <= segments; step++ {
			points = append(points, vector{from + (to-from)*float64(step)/float64(segments), y, z})
		}
	}
	return b.byPath(points)
}

func (b *builder) stripTerminalDose(coaterX, leadY float64, rows []float64) []*placed {
	points := []vector{{coaterX - 1, leadY, 1}}
	for _, y := range rows {
		coater := b.make(2313, coaterX, y, 0)
		coater.record.OutputToSlot, coater.record.InputFromSlot = 14, 15
		coater.record.OutputFromSlot, coater.record.InputToSlot = 15, 14
		points = append(points, vector{coaterX - 1, y, 1})
	}
	return b.byPath(points)
}

func (b *builder) stripTerminalMachine(model machineDirectPrototype, recipe, mode int16, x, y float64) *placed {
	m := b.make(stripTerminalAssembler, x, y, 0)
	m.record.RecipeID = recipe
	m.record.Parameters = []int32{int32(mode)}
	m.record.Yaw, m.record.Yaw2 = 0, 0
	m.layoutFootprint = model.footprint
	return m
}

// stripTerminalArm 从原型正南/北面选实际槽，按连续货物采样定位，不用近邻实体冒充取货。
func (b *builder) stripTerminalArm(model machineDirectPrototype, m *placed, rail []*placed, rank, item int, output bool) {
	y := rail[0].a.y
	face := math.Copysign(1, y-m.a.y)
	var slots []int
	for i, slot := range model.slots[0] {
		if face*slot.dy > .99 {
			slots = append(slots, i)
		}
	}
	slices.SortFunc(slots, func(i, j int) int { return cmp.Compare(model.slots[0][i].x, model.slots[0][j].x) })
	id := slots[rank+1]
	slot := model.slots[0][id]
	point := vector{m.a.x + slot.x, m.a.y + slot.y, 0}
	cargo := vector{point.x, y, 0}
	belt := rail[0]
	for _, node := range rail[1:] {
		if math.Abs(node.a.x-cargo.x) < math.Abs(belt.a.x-cargo.x) {
			belt = node
		}
	}
	reach := int(math.Round(math.Abs(cargo.y - point.y)))
	var arm *placed
	if output {
		yaw := machineDirectYaw(0, cargo.y-point.y)
		arm = b.makeMachineDirectArm(m, belt, point, cargo, yaw, yaw, id, -1, reach, item)
	} else {
		yaw := machineDirectYaw(0, point.y-cargo.y)
		arm = b.makeMachineDirectArm(belt, m, cargo, point, yaw, yaw, -1, id, reach, item)
	}
	cargo.z += .15 / 1.3333333
	setDenseCargoTarget(arm, belt, rail, cargo, output)
}
