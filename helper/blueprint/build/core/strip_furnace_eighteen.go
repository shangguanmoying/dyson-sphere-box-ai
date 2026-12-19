package build

import (
	"context"
	"math"
	"slices"

	buildgeometry "DysonSphereBox/helper/blueprint/build/geometry"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

const stripFurnaceRowCount = 9
const stripFurnaceInletLead = 1.2

// stripFurnaceGeometry 描述两排炉共用的节距、四轨净空及两条出货方向。
// 两路原料同向经过独立喷点，若需从东进料可转动整块。
type stripFurnaceGeometry struct {
	pitch, railOffset, middleGap float64
	outputWest                   [2]bool
}

// buildStripFurnaceEighteen 装配两组各九台的独立炉排及真实供剂支路。
// 使用：上层整体移动返回的实体，按同一侧的进出料口接对应下游。
// 边界：上层负责塔口、补电和最终球面锚点，原料两轨保持独立单件供给。
func (b *builder) buildStripFurnaceEighteen(ctx context.Context, input *PreparedInput, p stripCasimirPlan) (stripUnit, error) {
	if err := ctx.Err(); err != nil {
		return stripUnit{}, err
	}
	if input == nil || input.graph == nil || b.setting.UseMixed || b.setting.EnableFlowMonitor ||
		!b.setting.NeedCoaterNet || b.setting.BeltLv != 3 || b.setting.InserterLv != 4 {
		return stripUnit{}, stripSourceError("十八炉块需要规范纯料、蓝带、白爪与现场喷涂")
	}
	stage, err := stripSourcePlan(input, p.smelt, 2*stripFurnaceRowCount, 1, []int{p.crystal})
	if err != nil {
		return stripUnit{}, err
	}
	production := stage.production
	if production.MachineID != 2302 || production.RecipeID != 65 || production.ProductionMode != 1 ||
		production.IncreasePoints != 4 || productionSprayItem(production) != 1143 ||
		stage.recipe.Items[0] != 1004 || stage.recipe.Results[0] != 1106 ||
		!exact.Equal(stage.raw, exact.Int(2160)) || !exact.Equal(stage.outputs[0], exact.Int(1080)) || !exact.Equal(stage.dose, exact.Int(36)) {
		return stripUnit{}, stripSourceError("机型、配方、喷涂或两组配置毛流不符")
	}
	stage.count /= 2
	stage.raw = exact.MustQuo(stage.raw, exact.Int(2))
	stage.outputs[0] = exact.MustQuo(stage.outputs[0], exact.Int(2))
	capacity, err := transport.BeltCapacityRat(b.setting.BeltLv)
	if err != nil {
		return stripUnit{}, err
	}
	if exact.Cmp(exact.Max(exact.Max(stage.raw, stage.outputs[0]), stage.dose), capacity) > 0 {
		return stripUnit{}, stripSourceError("独立物料口超过单件地面带能力")
	}
	prototypes, err := b.machineDirectPrototypes([]int{production.MachineID, 2313})
	if err != nil {
		return stripUnit{}, err
	}
	proto := prototypes[0]
	layout, err := b.stripFurnaceGeometry(input.request.SurfaceLayout, proto, prototypes[1], production.MachineID)
	if err != nil {
		return stripUnit{}, err
	}
	return b.buildStripFurnaceRows(ctx, stage, proto, prototypes[1].footprint, layout)
}

// stripFurnaceGeometry 按请求原生纬带求同排炉距，以原型北向建造盒确定地面带距。
func (b *builder) stripFurnaceGeometry(surface *SurfaceLayout, proto, coater machineDirectPrototype, item int) (stripFurnaceGeometry, error) {
	if surface == nil || surface.LatitudeZone == "" {
		surface = &SurfaceLayout{Mode: "explicitTropic", GridSegment: 200, LatitudeZone: "equator"}
	}
	if surface.GridSegment != 200 {
		return stripFurnaceGeometry{}, stripSourceError("十八炉块需要 200 段基础格网")
	}
	band, _, err := densityLayoutBand(surface)
	if err != nil {
		return stripFurnaceGeometry{}, err
	}
	latStep, err := buildgeometry.LatitudeStep32(buildgeometry.Vanilla200)
	if err != nil {
		return stripFurnaceGeometry{}, err
	}
	lonStep, err := buildgeometry.PasteLongitudeStep32(buildgeometry.Radians(float32(bandCenter(band))*float32(latStep)), buildgeometry.Vanilla200)
	if err != nil {
		return stripFurnaceGeometry{}, err
	}
	pitch, err := stripEastwardMachinePitch(int16(item), b.models[item], band.low, band.high, float64(lonStep), .04)
	if err != nil {
		return stripFurnaceGeometry{}, err
	}
	edge := 0.
	for _, box := range proto.boxes[0] {
		lo, hi := box.Bounds()
		edge = max(edge, -lo[2], hi[2])
	}
	// 原版机器端到带端至少跨 .88 格。带位同时满足槽位跨度及建造盒净空。
	railOffset := (edge + .38) / planarGridLength
	for _, slot := range proto.slots[0] {
		if math.Abs(slot.dy) > .99 {
			railOffset = max(railOffset, math.Abs(slot.y)+.90)
		}
	}
	south, north := math.Inf(1), math.Inf(-1)
	for _, box := range coater.boxes[1] {
		lo, hi := box.Bounds()
		south, north = min(south, lo[2]), max(north, hi[2])
	}
	gap := math.Ceil((north-south+.10)/planarGridLength*20) / 20
	return stripFurnaceGeometry{
		pitch: pitch, railOffset: math.Ceil(railOffset*20) / 20,
		middleGap: gap, outputWest: [2]bool{false, true},
	}, nil
}

// buildStripFurnaceRows 从实体槽构造四条平行轨，再用一条实际高架剂带串供两个喷点。
// 失败时临时实体与生产行留在独立 builder，调用方可继续使用原上游块。
func (b *builder) buildStripFurnaceRows(ctx context.Context, stage stripSourceStage, proto machineDirectPrototype, coaterFootprint *[2]vector, g stripFurnaceGeometry) (stripUnit, error) {
	local, err := newBuilder(b.setting)
	if err != nil {
		return stripUnit{}, err
	}
	local.owner, local.generationCtx, local.policy = stage.owner, ctx, b.policy
	var unit stripUnit
	lines := make([]*line, 0, 2)
	center := [2]int{-1, -1}
	for i, slot := range proto.slots[0] {
		if math.Abs(slot.dy) < .99 {
			continue
		}
		side := 0
		if slot.dy > 0 {
			side = 1
		}
		if center[side] < 0 || math.Abs(slot.x) < math.Abs(proto.slots[0][center[side]].x) {
			center[side] = i
		}
	}
	if center[0] < 0 || center[1] < 0 {
		return stripUnit{}, stripSourceError("炉模型缺少两侧可用分拣槽")
	}
	const (
		coaterX = -1.5
		tail    = .75
	)
	oreItem, productItem := stage.recipe.Items[0], stage.recipe.Results[0]
	for row := range 2 {
		if err := ctx.Err(); err != nil {
			return stripUnit{}, err
		}
		begin := len(local.all)
		oreY := float64(row) * g.middleGap
		outward := float64(2*row - 1)
		machineY := oreY + outward*g.railOffset
		productY := machineY + outward*g.railOffset
		oreSlot, productSlot := center[1-row], center[row]
		oreX, productX := proto.slots[0][oreSlot].x, proto.slots[0][productSlot].x
		// 喷点与最近的分拣窗口之间保留两个实带段，重绑后检查仍在喷点下游。
		oreAnchors := []float64{coaterX - stripFurnaceInletLead, coaterX, (coaterX + oreX) / 2}
		productAnchors := make([]float64, 0, stage.count+1)
		for col := range stage.count {
			oreAnchors = append(oreAnchors, float64(col)*g.pitch+oreX)
			productAnchors = append(productAnchors, float64(col)*g.pitch+productX)
		}
		oreAnchors = append(oreAnchors, oreAnchors[len(oreAnchors)-1]+tail)
		if g.outputWest[row] {
			productAnchors = append([]float64{productX - tail}, productAnchors...)
			slices.Reverse(productAnchors)
		} else {
			productAnchors = append(productAnchors, productAnchors[len(productAnchors)-1]+tail)
		}
		ore := local.stripFurnaceTrack(oreY, oreAnchors)
		product := local.stripFurnaceTrack(productY, productAnchors)
		coater := local.make(2313, coaterX, oreY, 0)
		coater.layoutFootprint = coaterFootprint
		coater.record.Yaw, coater.record.Yaw2 = 90, 90
		coater.record.OutputToSlot, coater.record.InputFromSlot = 14, 15
		coater.record.OutputFromSlot, coater.record.InputToSlot = 15, 14
		l := &line{info: stage.production, recipe: stage.recipe, inputs: [][]*placed{ore},
			outputs: [][]*placed{product}, output: product, coaters: []*placed{coater}}
		for col := range stage.count {
			x := float64(col) * g.pitch
			m := local.make(stage.production.MachineID, x, machineY, 0)
			m.layoutFootprint = proto.footprint
			m.record.Yaw, m.record.Yaw2 = 0, 0
			m.record.RecipeID = int16(stage.production.RecipeID)
			m.record.InputToSlot = 0
			m.record.Parameters = []int32{int32(stage.production.ProductionMode)}
			m.densityPattern = "single-row"
			l.machines = append(l.machines, m)
			local.stripFurnaceArm(m, ore, proto, oreSlot, oreItem, false).densityCargo.coater = coater
			local.stripFurnaceArm(m, product, proto, productSlot, productItem, true)
		}
		l.all = local.all[begin:]
		lines = append(lines, l)
		unit.ports = append(unit.ports,
			stripPort{owner: stage.owner, item: oreItem, input: true, coated: true, rate: stage.raw, tip: ore[0], inner: ore[1]},
			stripPort{owner: stage.owner, item: productItem, rate: stage.outputs[0], tip: product[len(product)-1], inner: product[len(product)-2]})
	}
	local.owner = -1
	x := coaterX - 1
	leadY := -2 * g.railOffset
	dose := local.byPath([]vector{
		{x, leadY, 0}, {x, leadY + stripFurnaceInletLead, 0}, {x, -.9, 1},
		{x, 0, 1}, {x, g.middleGap, 1}, {x, g.middleGap + tail, 1},
	})
	for _, belt := range dose {
		belt.record.Yaw, belt.record.Yaw2 = 0, 0
	}
	unit.ports = append(unit.ports, stripPort{owner: stage.owner, item: productionSprayItem(stage.production),
		input: true, rate: stage.dose, tip: dose[0], inner: dose[1]})
	for _, l := range lines {
		l.coaterInput = dose[0]
		if err := validateLineSprayOrder(l); err != nil {
			return stripUnit{}, err
		}
		if err := validateLineMachineInserters(l, local.setting); err != nil {
			return stripUnit{}, err
		}
		if err := local.annotateLineProductionRates(l); err != nil {
			return stripUnit{}, err
		}
	}
	for _, p := range unit.ports {
		p.tip.record.Parameters = []int32{int32(p.item), beltRateLabel(p.rate)}
	}
	lo, _ := bounds(local.all)
	shift(local.all, -lo.x, -lo.y, 0)
	unit.entities = local.all
	b.all = append(b.all, unit.entities...)
	b.machineLines = append(b.machineLines, lines...)
	return unit, nil
}

// stripFurnaceTrack 保留每个真实取放锚点，在较长的共线段中均匀补带。
func (b *builder) stripFurnaceTrack(y float64, anchors []float64) []*placed {
	points := []vector{{x: anchors[0], y: y}}
	for i, to := range anchors[1:] {
		from := anchors[i]
		steps := max(1, int(math.Ceil(math.Abs(to-from)/1.55)))
		for j := 1; j <= steps; j++ {
			points = append(points, vector{x: from + (to-from)*float64(j)/float64(steps), y: y})
		}
	}
	track := b.byPath(points)
	yaw := machineDirectYaw(anchors[1]-anchors[0], 0)
	for _, belt := range track {
		belt.record.Yaw, belt.record.Yaw2 = yaw, yaw
	}
	return track
}

// stripFurnaceArm 从实际槽和纯料轨定位双端，最终编码按真实带曲线重绑货物采样。
func (b *builder) stripFurnaceArm(m *placed, track []*placed, proto machineDirectPrototype, index, item int, output bool) *placed {
	slot := proto.slots[0][index]
	machine := vector{x: m.a.x + slot.x, y: m.a.y + slot.y}
	cargo := vector{x: machine.x, y: track[0].a.y}
	belt := track[0]
	for _, node := range track[1:] {
		if math.Abs(node.a.x-cargo.x) < math.Abs(belt.a.x-cargo.x) {
			belt = node
		}
	}
	reach := int(math.Round(math.Abs(cargo.y - machine.y)))
	yaw := machineDirectYaw(0, machine.y-cargo.y)
	var arm *placed
	if output {
		yaw = machineDirectYaw(0, cargo.y-machine.y)
		arm = b.makeMachineDirectArm(m, belt, machine, cargo, yaw, yaw, index, -1, reach, item)
	} else {
		arm = b.makeMachineDirectArm(belt, m, cargo, machine, yaw, yaw, -1, index, reach, item)
	}
	cargo.z = .15 / 1.3333333
	setDenseCargoTarget(arm, belt, track, cargo, output)
	return arm
}
