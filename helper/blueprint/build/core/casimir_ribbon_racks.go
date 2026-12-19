package build

// 职责：从建造盒和同侧真实臂槽导出相向机列。
// 使用：普通塔的整数工序轨候选；边界：最终仍执行公共物料、碰撞、槽位及喷涂核验。

import (
	"math"
	"sort"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// ribbonRackPitch 从面向中央轨的实际建造盒推导列距，保留槽位使用的四分之一格相位。
func (b *builder) ribbonRackPitch(plan shortRackPlan, production productionLine) (shortRackPlan, error) {
	facts, err := b.machineDirectPrototypes([]int{production.MachineID})
	if err != nil {
		return plan, err
	}
	width := 0.
	for _, yaw := range []int{plan.geometry.south.yaw, plan.geometry.north.yaw} {
		low, high := math.Inf(1), math.Inf(-1)
		for _, box := range facts[0].boxes[yaw] {
			a, c := box.Bounds()
			low, high = min(low, a[0]), max(high, c[0])
		}
		width = max(width, (high-low)/planarGridLength)
	}
	pitch := math.Ceil((width+.12)*4)/4 + float64(b.setting.extraSpace(production.MachineType))
	if finitePositive(pitch) && pitch < float64(plan.pitch) {
		plan.ribbonPitch = pitch
	}
	return plan, nil
}

// ribbonCrystalRack 用中间三轨服务两排真实制造台，并按各料的最大臂距复核满载能力。
func (b *builder) ribbonCrystalRack(p productionLine, recipe quant.Recipe) (shortRackPlan, bool, error) {
	plan := shortRackPlan{outerInput: -1}
	load := shortRackPrototypes[p.MachineID]
	if load == nil || p.MachineType != 2 || len(recipe.Items) != 2 || len(recipe.Results) != 1 || recipeHasMachineRecycle(recipe) {
		return plan, false, nil
	}
	geometry, err := load()
	if err != nil || geometry == nil {
		return plan, false, err
	}
	in, out, err := machineInserterRates(p, recipe)
	if err != nil {
		return plan, false, err
	}
	rates := append(in, out...)
	rails := []int{0, 1, 2}
	sort.SliceStable(rails, func(i, j int) bool { return exact.Cmp(rates[rails[i]], rates[rails[j]]) > 0 })
	rails[0], rails[1] = rails[1], rails[0]
	for rail, material := range rails {
		if exact.Cmp(rates[material], inserterCapacityPerMinute(b.setting.InserterLv, max(rail+1, 3-rail))) > 0 {
			return plan, false, nil
		}
	}
	plan.geometry, plan.paired, plan.rails = geometry, true, rails
	plan.pitch = max(4, geometry.pitch) + b.setting.extraSpace(p.MachineType)
	plan, err = b.ribbonRackPitch(plan, p)
	return plan, plan.ribbonPitch > 0, err
}

// ribbonChemicalRack 使用短边的真实双产物槽。独立外侧原料轨经过原喷涂前缀再给两排供料。
func (b *builder) ribbonChemicalRack(p productionLine, recipe quant.Recipe) (shortRackPlan, bool, error) {
	plan := shortRackPlan{}
	if p.MachineType != 4 || len(recipe.Items) != 1 || len(recipe.Results) != 2 || recipeHasMachineRecycle(recipe) {
		return plan, false, nil
	}
	in, out, err := machineInserterRates(p, recipe)
	if err != nil {
		return plan, false, err
	}
	if exact.Cmp(in[0], inserterCapacityPerMinute(b.setting.InserterLv, 1)) > 0 ||
		exact.Cmp(exact.Max(out[0], out[1]), inserterCapacityPerMinute(b.setting.InserterLv, 2)) > 0 {
		return plan, false, nil
	}
	facts, err := b.machineDirectPrototypes([]int{p.MachineID})
	if err != nil {
		return plan, false, err
	}
	prototype := facts[0]
	face := func(yaw int, direction float64) rackFace {
		f := rackFace{yaw: yaw}
		for index, slot := range prototype.slots[yaw] {
			if direction*slot.dy > .99 && math.Abs(slot.dx) < .03 {
				f.ports = append(f.ports, rackSlot{index, slot})
				f.distance = max(f.distance, math.Abs(slot.y))
			}
		}
		sort.SliceStable(f.ports, func(i, j int) bool { return f.ports[i].x < f.ports[j].x })
		return f
	}
	for yaw := range 4 {
		opposite := (yaw + 2) % 4
		south, north := face(yaw, 1), face(opposite, -1)
		outsideSouth, outsideNorth := face(yaw, -1), face(opposite, 1)
		if len(south.ports) != 2 || len(north.ports) != 2 || len(outsideSouth.ports) == 0 || len(outsideNorth.ports) == 0 {
			continue
		}
		g := &shortRackGeometry{south: south, north: north, footprint: prototype.footprint,
			outerSlots: [2]rackSlot{centralRackSlot(outsideSouth.ports), centralRackSlot(outsideNorth.ports)}}
		next := shortRackPlan{geometry: g, paired: true, pitch: 20, rails: []int{1, 2}, outerInput: 0, ribbonNarrowFace: true}
		next, err = b.ribbonRackPitch(next, p)
		if err != nil {
			return plan, false, err
		}
		if next.ribbonPitch > 0 && (plan.geometry == nil || next.ribbonPitch < plan.ribbonPitch) {
			g.pitch = int(math.Ceil(next.ribbonPitch))
			next.pitch = g.pitch
			plan = next
		}
	}
	return plan, plan.geometry != nil, nil
}
