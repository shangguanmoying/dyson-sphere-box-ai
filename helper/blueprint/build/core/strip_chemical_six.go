package build

import (
	"context"
	"fmt"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

const (
	stripChemicalSixCount = 6
	stripChemicalLead     = 1.2
	stripChemicalBeltStep = 1.50
)

type stripChemicalLoad struct {
	production productionLine
	items      [3]int
	rates      [3]materialRate
	dose       int
	doseRate   materialRate
}

type stripChemicalArm struct {
	machine int
	slot    rackSlot
}

func stripChemicalError(format string, args ...any) error {
	return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "六台化工阵：" + fmt.Sprintf(format, args...)}
}

// buildStripChemicalSix 在两排各三台设备之间布置两组独立三轨。
// 每组服务三台，配有真实喷涂机。两组共用剂带，实体及开口可整体移动。
func (b *builder) buildStripChemicalSix(ctx context.Context, input *PreparedInput, p stripCasimirPlan) (stripUnit, error) {
	var empty stripUnit
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if input == nil || b.setting.BeltLv != 3 || b.setting.InserterLv != 4 ||
		!b.setting.NeedCoaterNet || b.setting.UseMixed || b.setting.EnableFlowMonitor {
		return empty, stripChemicalError("需要纯料、三级带、白爪和实物喷涂")
	}
	load, err := stripChemicalLoadFor(input, p)
	if err != nil {
		return empty, err
	}
	facts, err := b.machineDirectPrototypes([]int{load.production.MachineID})
	if err != nil {
		return empty, err
	}
	// 在独立装配上验证两侧净空，失败时不改变调用方实体。
	local, err := newBuilder(b.setting)
	if err != nil {
		return empty, err
	}
	local.owner, local.policy, local.generationCtx = p.chemical, b.policy, ctx
	unit, err := local.assembleStripChemicalSix(ctx, facts[0], load)
	if err != nil {
		return empty, err
	}
	if _, err = local.stripChemicalPlanarRecords(ctx); err != nil {
		return empty, err
	}
	b.all = append(b.all, unit.entities...)
	return unit, nil
}

// stripChemicalPlanarRecords 以共同净空规则检查实体与货物端点。
func (b *builder) stripChemicalPlanarRecords(ctx context.Context) ([]blueprint.Building, error) {
	ctx = context.WithValue(ctx, denseCollisionKey{}, false)
	records, _, _, err := b.records()
	if err != nil {
		return nil, err
	}
	if err = b.rebindReferenceCargo(ctx, nil, records); err != nil {
		return nil, err
	}
	records, _, _, err = b.records()
	if err != nil {
		return nil, err
	}
	return records, checkPeriodicPlanar(ctx, records)
}

func stripChemicalLoadFor(input *PreparedInput, plan stripCasimirPlan) (stripChemicalLoad, error) {
	var load stripChemicalLoad
	stages := input.request.productions
	if input.graph == nil || plan.chemical < 0 || plan.chemical >= len(stages) ||
		plan.casimir < 0 || plan.casimir >= len(stages) || plan.chemical == plan.casimir {
		return load, stripChemicalError("缺少化工和卡晶的规范节点")
	}
	p := stages[plan.chemical]
	if p.MachineID != 2309 || p.RecipeID != 32 || p.MachineCount < stripChemicalSixCount ||
		p.ProductionMode != 1 || p.IncreasePoints != 4 || p.IncreaseLv != 3 ||
		!exact.Equal(p.facts.ExactMachineCount, exact.Int(int64(p.MachineCount))) {
		return load, stripChemicalError("工序需要至少六台同工况的满载加速化工厂")
	}
	recipe, err := datasetRecipeForProduction(input.dataset, p)
	if err != nil {
		return load, err
	}
	if len(recipe.Items) != 1 || len(recipe.Results) != 2 || recipeHasMachineRecycle(recipe) {
		return load, stripChemicalError("配方需要一种原料和两种独立产物")
	}
	facts, err := quant.ValidatedProductionFacts(input.dataset, p.Production)
	if err != nil {
		return load, err
	}
	var source, sink string
	for _, node := range input.graph.Nodes {
		if node.Kind != "production" {
			continue
		}
		switch node.ProductionIndex {
		case plan.chemical:
			source = node.ID
		case plan.casimir:
			sink = node.ID
		}
	}
	if source == "" || sink == "" {
		return load, stripChemicalError("化工或卡晶生产节点缺失")
	}
	in, out := map[int]materialRate{}, map[int]materialRate{}
	for _, edge := range input.graph.Edges {
		if edge.TargetNodeID == source && edge.FlowKind == "external-input" {
			in[edge.ItemID] = exact.Add(in[edge.ItemID], edgeAmount(edge))
		}
		if edge.SourceNodeID == source && edge.TargetNodeID == sink && edge.FlowKind == "internal" {
			out[edge.ItemID] = exact.Add(out[edge.ItemID], edgeAmount(edge))
		}
	}
	load.production, load.dose = p, productionSprayItem(p)
	// 剂带通过两台实物喷涂机，三轨从西向东为产物、原料和联产物。
	load.items = [3]int{recipe.Results[0], recipe.Items[0], recipe.Results[1]}
	scale := exact.Frac(6, int64(p.MachineCount))
	for i, item := range load.items {
		want, found := facts.ConfiguredGrossOutputs[item], out[item]
		if i == 1 {
			want, found = facts.ConfiguredGrossInputs[item], in[item]
		}
		if !exact.IsPositive(want) || !exact.Equal(want, found) {
			return load, stripChemicalError("物料 %d 的配置毛流与规范边不一致", item)
		}
		load.rates[i] = exact.Mul(want, scale)
	}
	dose := facts.ConfiguredSprayInput
	if !exact.IsPositive(dose) || !exact.Equal(dose, in[load.dose]) {
		return load, stripChemicalError("供剂量与规范边不一致")
	}
	load.doseRate = exact.Mul(dose, scale)
	belt, err := transport.BeltCapacityRat(3)
	if err != nil {
		return load, err
	}
	if exact.Cmp(exact.Max(exact.Max(exact.Max(load.doseRate, exact.MustQuo(load.rates[0], exact.Int(2))), exact.MustQuo(load.rates[1], exact.Int(2))), exact.MustQuo(load.rates[2], exact.Int(2))), belt) > 0 {
		return load, stripChemicalError("三轨或供剂带超过单件带容量")
	}
	return load, nil
}

func (b *builder) assembleStripChemicalSix(ctx context.Context, model machineDirectPrototype, load stripChemicalLoad) (stripUnit, error) {
	var unit stripUnit
	// 短轴沿东西方向排三列。中列与两侧均以有槽的长边朝向共轨。
	turns := [...]int{1, 3, 1}
	var low, high [3]vector
	rowPitch := 0.
	for col, turn := range turns {
		low[col], high[col] = stripChemicalBox(model, turn)
		rowPitch = max(rowPitch, high[col].y-low[col].y)
	}
	rightSlots := stripChemicalFace(model, turns[0], 1)
	if len(rightSlots) < 3 {
		return unit, stripChemicalError("转向后的原版长边缺少独立三槽")
	}
	slotStagger := (rightSlots[1].y - rightSlots[0].y) / 2
	rowPitch += .8 + float64(b.setting.extraSpace(load.production.MachineType))
	const railInset, railGap = .36, .50
	bayWidth := 2*railInset + 2*railGap
	x := [3]float64{0}
	var railX [2][3]float64
	for bay := range railX {
		edge := x[bay] + high[bay].x
		x[bay+1] = edge + bayWidth - low[bay+1].x
		for lane := range railX[bay] {
			railX[bay][lane] = edge + railInset + float64(lane)*railGap
		}
	}
	var machines [stripChemicalSixCount]*placed
	var origins [stripChemicalSixCount]vector
	var draws [2][3][]stripChemicalArm
	lowY, beforeDraw := math.Inf(1), math.Inf(1)
	for i := range machines {
		row, col := i/3, i%3
		bay := 0
		if col == 2 || col == 1 && row == 1 {
			bay = 1
		}
		side := 1
		if col > bay {
			side = -1
		}
		origin := vector{x: x[col], y: float64(row)*rowPitch + float64(col%2)*slotStagger}
		origins[i] = origin
		face := stripChemicalFace(model, turns[col], side)
		if len(face) < 4 {
			return unit, stripChemicalError("机位 %d 对应通廊缺少三道独立槽", i)
		}
		lowY = min(lowY, origin.y+low[col].y)
		for rail := range railX[bay] {
			rank := rail
			if col == 1 {
				// 中列取后三个槽。伸得最远的两臂沿通廊分居取放区的两头。
				rank = rail + 1
				if side < 0 {
					rank = 3 - rail
				}
			} else if side > 0 {
				rank = 2 - rail
			}
			slot := face[rank]
			draws[bay][rail] = append(draws[bay][rail], stripChemicalArm{i, slot})
			if rail == 1 {
				beforeDraw = min(beforeDraw, origin.y+slot.y)
			}
		}
		m := b.make(load.production.MachineID, origin.x, origin.y, 0)
		m.record.Yaw, m.record.Yaw2 = float32(90*turns[col]), float32(90*turns[col])
		m.record.RecipeID = int16(load.production.RecipeID)
		m.record.Parameters = []int32{int32(load.production.ProductionMode)}
		m.layoutFootprint, m.densityPattern = model.footprint, "single-row"
		if col == 1 || col == 0 && row == 0 || col == 2 && row == 1 {
			m.densityPattern = "paired-rows"
		}
		machines[i] = m
	}
	coatY := min(beforeDraw-1.45, lowY+.48)
	var doseHosts [2]vector
	for bay := range railX {
		if err := ctx.Err(); err != nil {
			return unit, err
		}
		for rail, xpos := range railX[bay] {
			input := rail == 1
			anchors := make([]float64, 0, 5)
			for _, draw := range draws[bay][rail] {
				anchors = append(anchors, origins[draw.machine].y+draw.slot.y)
			}
			slices.Sort(anchors)
			if input {
				anchors = append([]float64{coatY - stripChemicalLead, coatY}, anchors...)
				coater := b.make(2313, xpos, coatY, 0)
				coater.record.Yaw, coater.record.Yaw2 = 0, 0
				coater.record.OutputToSlot, coater.record.InputFromSlot = 14, 15
				coater.record.OutputFromSlot, coater.record.InputToSlot = 15, 14
				doseHosts[bay] = vector{x: xpos, y: coatY - 1, z: 1}
			} else {
				anchors = append(anchors, anchors[len(anchors)-1]+stripChemicalLead)
			}
			track := b.stripChemicalTrack(xpos, anchors)
			for _, draw := range draws[bay][rail] {
				origin, slot := origins[draw.machine], draw.slot
				point := vector{x: origin.x + slot.x, y: origin.y + slot.y}
				cargo := vector{x: xpos, y: point.y}
				reach := max(1, int(math.RoundToEven(math.Abs(cargo.x-point.x))))
				if exact.Cmp(inserterCapacityPerMinute(b.setting.InserterLv, reach), exact.MustQuo(load.rates[rail], exact.Int(6))) < 0 {
					return unit, stripChemicalError("物料 %d 的真实槽距超过单臂满载能力", load.items[rail])
				}
				node := track[0]
				for _, q := range track[1:] {
					if math.Abs(q.a.y-cargo.y) < math.Abs(node.a.y-cargo.y) {
						node = q
					}
				}
				start, end := machines[draw.machine], node
				first, last, startSlot, endSlot := point, cargo, slot.index, -1
				if input {
					start, end = end, start
					first, last, startSlot, endSlot = last, first, endSlot, startSlot
				}
				yaw := machineDirectYaw(last.x-first.x, 0)
				arm := b.makeMachineDirectArm(start, end, first, last, yaw, yaw, startSlot, endSlot, reach, load.items[rail])
				cargo.z = .15 / 1.3333333
				setDenseCargoTarget(arm, node, track, cargo, !input)
			}
			unit.ports = append(unit.ports, b.stripChemicalPort(track, load.items[rail], exact.MustQuo(load.rates[rail], exact.Int(2)), input, input))
		}
	}
	host := doseHosts[0]
	dose := []vector{
		{x: host.x - 3.2, y: host.y}, {x: host.x - 2, y: host.y},
		{x: host.x - .90, y: host.y, z: .60}, host,
	}
	n := int(math.Ceil((doseHosts[1].x - host.x) / stripChemicalBeltStep))
	for i := 1; i <= n; i++ {
		dose = append(dose, vector{x: host.x + float64(i)/float64(n)*(doseHosts[1].x-host.x), y: host.y, z: 1})
	}
	unit.ports = append(unit.ports, b.stripChemicalPort(b.byPath(dose), load.dose, load.doseRate, true, false))
	lo, _ := bounds(b.all)
	shift(b.all, -lo.x, -lo.y, 0)
	unit.entities = b.all
	return unit, nil
}

func stripChemicalBox(model machineDirectPrototype, turn int) (lo, hi vector) {
	lo.x, lo.y, hi.x, hi.y = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, box := range model.boxes[turn] {
		a, c := box.Bounds()
		lo.x, lo.y = min(lo.x, a[0]/planarGridLength), min(lo.y, a[2]/planarGridLength)
		hi.x, hi.y = max(hi.x, c[0]/planarGridLength), max(hi.y, c[2]/planarGridLength)
	}
	return
}

func stripChemicalFace(model machineDirectPrototype, turn, side int) []rackSlot {
	var face []rackSlot
	for index, slot := range model.slots[turn] {
		if slot.dx*float64(side) > .99 && math.Abs(slot.dy) < .03 {
			face = append(face, rackSlot{index, slot})
		}
	}
	slices.SortFunc(face, func(a, c rackSlot) int {
		if a.y < c.y {
			return -1
		}
		if a.y > c.y {
			return 1
		}
		return 0
	})
	return face
}

func (b *builder) stripChemicalTrack(x float64, anchors []float64) []*placed {
	points := []vector{{x: x, y: anchors[0]}}
	for i, end := range anchors[1:] {
		begin := anchors[i]
		if end-begin < 1e-7 {
			continue
		}
		n := int(math.Ceil((end - begin) / stripChemicalBeltStep))
		for j := 1; j <= n; j++ {
			points = append(points, vector{x: x, y: begin + float64(j)/float64(n)*(end-begin)})
		}
	}
	return b.byPath(points)
}

func (b *builder) stripChemicalPort(track []*placed, item int, rate materialRate, input, coated bool) stripPort {
	tip, inner := track[0], track[1]
	if !input {
		tip, inner = track[len(track)-1], track[len(track)-2]
	}
	tip.record.Parameters = []int32{int32(item), beltRateLabel(rate)}
	return stripPort{owner: b.owner, item: item, input: input, coated: coated, rate: rate, tip: tip, inner: inner}
}
