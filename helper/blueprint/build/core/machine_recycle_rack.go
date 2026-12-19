package build

// 文件职责：在有真实端面和侧面槽的机器上装配短轴回流排。
// 使用：普通直连的独立精修候选；边界：仍使用原毛流、回流门、全场路由和终检。

import (
	"math"
	"slices"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// recycleRackPlan 职责：保存四条料带与可用原型槽的对应；使用：短轴重复排；边界：每台使用相同端面，侧面按所在配对间隙选择。
type recycleRackPlan struct {
	yaw                        int
	end                        [3]rackSlot
	left, right                rackSlot
	rails                      [3]int
	side                       int
	pairPitch, gapPitch, sideY float64
}

const (
	recycleRackSubdivisions = 4
	recycleRackRailGap      = .5
	recycleRackSlotGap      = .93
)

// CanUseRecycleRack 职责：判断是否有实际支持短轴回流排的生产；使用：独立精修派发；边界：最终分行仍核验真实槽及物理可建性。
func (input *PreparedInput) CanUseRecycleRack() bool {
	if input.Mode() != 1 || input.Density() != densityStandard ||
		input.request.Setting.EnableIntermediateBuffer || input.request.Setting.EnableFlowMonitor {
		return false
	}
	facts, err := loadAssemblyFacts()
	if err != nil {
		return false
	}
	probe := builder{policy: input.policy, setting: input.request.Setting, models: facts.models}
	for _, p := range input.request.productions {
		r, err := datasetRecipeForProduction(input.dataset, p)
		if err != nil {
			continue
		}
		if _, ok := probe.planRecycleRack(p, r, p.MachineCount, facts.geometry[p.MachineType]); ok {
			return true
		}
	}
	return false
}

// planRecycleRack 职责：查找允许三条端面轨和一条侧槽轨的姿态；使用：按单机毛流分配分拣距离；边界：只在已核实原型盒、真实槽与请求分拣器都支持时装配。
func (b *builder) planRecycleRack(p productionLine, r quant.Recipe, count int, conf geometry) (recycleRackPlan, bool) {
	if b.policy == nil || b.policy.mode != 1 || b.policy.density != densityStandard || b.policy.separateBelts ||
		!b.policy.lineAssembly.reverseOutputRows || count < 2 || p.IncreasePoints != 0 ||
		b.setting.EnableIntermediateBuffer || b.setting.EnableFlowMonitor ||
		len(r.Items)+len(r.Results) != 4 || !recipeHasMachineRecycle(r) {
		return recycleRackPlan{}, false
	}
	models, err := b.machineDirectPrototypes([]int{p.MachineID})
	if err != nil {
		return recycleRackPlan{}, false
	}
	ins, outs, err := machineInserterRates(p, r)
	if err != nil {
		return recycleRackPlan{}, false
	}
	rates := slices.Concat(ins, outs)
	items := slices.Concat(r.Items, r.Results)
	side := -1
	for i, item := range items {
		if slices.Contains(r.Items, item) && slices.Contains(r.Results, item) ||
			exact.Cmp(rates[i], inserterCapacityPerMinute(b.setting.InserterLv, 1)) > 0 {
			continue
		}
		// 较轻的非回流物料走有折返的外轨，把毛流较大的回流轨留在端面近处。
		if side < 0 || exact.Cmp(rates[i], rates[side]) <= 0 {
			side = i
		}
	}
	if side < 0 {
		return recycleRackPlan{}, false
	}
	var rails []int
	for i := range items {
		if i != side {
			rails = append(rails, i)
		}
	}
	slices.SortStableFunc(rails, func(a, c int) int { return exact.Cmp(rates[c], rates[a]) })
	for i, material := range rails {
		reach := int(math.Round(recycleRackSlotGap + float64(i)*recycleRackRailGap))
		if exact.Cmp(rates[material], inserterCapacityPerMinute(b.setting.InserterLv, reach)) > 0 {
			return recycleRackPlan{}, false
		}
	}
	model := models[0]
	for yaw, slots := range model.slots {
		var end []rackSlot
		left, right := rackSlot{index: -1}, rackSlot{index: -1}
		for i, slot := range slots {
			switch {
			case slot.dy > .99 && math.Abs(slot.dx) < .03:
				end = append(end, rackSlot{i, slot})
			case slot.dx < -.99 && math.Abs(slot.dy) < .03:
				if left.index < 0 || slot.y < left.y {
					left = rackSlot{i, slot}
				}
			case slot.dx > .99 && math.Abs(slot.dy) < .03:
				if right.index < 0 || slot.y < right.y {
					right = rackSlot{i, slot}
				}
			}
		}
		if len(end) != 3 || left.index < 0 || right.index < 0 || math.Abs(left.y-right.y) > .04 {
			continue
		}
		slices.SortFunc(end, func(a, c rackSlot) int {
			if a.x < c.x {
				return -1
			}
			if a.x > c.x {
				return 1
			}
			return a.index - c.index
		})
		lowX, highX, lowY := math.Inf(1), math.Inf(-1), math.Inf(1)
		for _, shape := range model.boxes[yaw] {
			low, high := shape.Bounds()
			lowX, highX = min(lowX, low[0]/planarGridLength), max(highX, high[0]/planarGridLength)
			lowY = min(lowY, low[2]/planarGridLength)
		}
		// 间隙容纳两条中心距半格的同一轨折返段。各侧臂仍留真正的一格取放跨度。
		extra := float64(b.setting.extraSpace(p.MachineType))
		pitch := math.Ceil(recycleRackSubdivisions*max(highX-lowX+.6, right.x-left.x+2*recycleRackSlotGap+recycleRackRailGap))/recycleRackSubdivisions + extra
		// 两组之间没有带进入设备间隙，仅需两台实体的横向建造盒净空。
		interPairPitch := math.Ceil(highX-lowX+.08) + extra
		if pitch >= conf.Space+extra || interPairPitch > pitch ||
			(end[2].x-end[0].x) < 1.35 || math.Abs(end[2].y-end[0].y) > .04 {
			continue
		}
		// 侧轨紧邻背面实际建造盒，留下带段半宽与曲面投影余量。
		sideY := math.Floor((lowY-.24)*8) / 8
		return recycleRackPlan{yaw: yaw, end: [3]rackSlot(end), left: left, right: right,
			rails: [3]int(rails), side: side, pairPitch: pitch, gapPitch: interPairPitch, sideY: sideY}, true
	}
	return recycleRackPlan{}, false
}

// buildRecycleRack 职责：各物料保留一条连续独立地面轨；使用：三条平行端面轨与一条从背面折入成对间隙的侧轨；边界：由原管线装配并验收完整回流。
func (b *builder) buildRecycleRack(p productionLine, r quant.Recipe, count int, conf geometry) (*line, error) {
	if !productionPackingOptions(b.generationCtx).RecycleRack {
		return nil, nil
	}
	plan, ok := b.planRecycleRack(p, r, count, conf)
	if !ok {
		return nil, nil
	}
	const subdivisions = recycleRackSubdivisions
	begin := len(b.all)
	// 最西侧取放锚点放在两格接驳之后，并按真实原型槽相位对齐普通地面带。
	first := max(2, 2-math.Round(plan.end[0].x*subdivisions)/subdivisions)
	machineX := func(i int) float64 {
		return first + float64(i/2)*(plan.pairPitch+plan.gapPitch) + float64(i%2)*plan.pairPitch
	}
	last := machineX(count - 1)
	end := int(math.Ceil(last+2)) * subdivisions
	step := b.standardTrackStep()
	l := &line{info: p, recipe: r, shortAxisRack: true, recycleRack: true, inputs: make([][]*placed, len(r.Items)), outputs: make([][]*placed, len(r.Results))}
	trackFor := func(material int, track []*placed) {
		if material < len(r.Items) {
			l.inputs[material] = track
		} else {
			l.outputs[material-len(r.Items)] = track
		}
	}
	armFor := func(machine, cargo *placed, socket rackSlot, material int) {
		point := vector{x: machine.a.x + socket.x, y: socket.y}
		reach := int(math.Round(math.Hypot(point.x-cargo.a.x, point.y-cargo.a.y)))
		if material < len(r.Items) {
			yaw := machineDirectYaw(point.x-cargo.a.x, point.y-cargo.a.y)
			b.makeMachineDirectArm(cargo, machine, cargo.a, point, yaw, yaw, -1, socket.index, reach, 0)
		} else {
			yaw := machineDirectYaw(cargo.a.x-point.x, cargo.a.y-point.y)
			b.makeMachineDirectArm(machine, cargo, point, cargo.a, yaw, yaw, socket.index, -1, reach, r.Results[material-len(r.Items)])
		}
	}
	var anchors [3][]*placed
	for rail, material := range plan.rails {
		wanted := make([]bool, end+1)
		for i := 0; i < count; i++ {
			wanted[int(math.Round((machineX(i)+plan.end[rail].x)*subdivisions))] = true
		}
		track, lookup := b.groundTrackNodes(wanted, plan.end[rail].y+recycleRackSlotGap+float64(rail)*recycleRackRailGap, step, subdivisions)
		trackFor(material, track)
		anchors[rail] = lookup
	}
	path := []vector{{y: plan.sideY}, {x: 1, y: plan.sideY}}
	lateral := make([]int, count)
	appendPoint := func(point vector) {
		from := path[len(path)-1]
		length := math.Hypot(from.x-point.x, from.y-point.y)
		parts := int(math.Ceil(length / step))
		for i := 1; i <= parts; i++ {
			ratio := float64(i) / float64(parts)
			path = append(path, vector{x: from.x + (point.x-from.x)*ratio, y: from.y + (point.y-from.y)*ratio})
		}
	}
	for i := 0; i < count; i += 2 {
		x := machineX(i) + (plan.pairPitch-recycleRackRailGap)/2
		appendPoint(vector{x: x, y: plan.sideY})
		appendPoint(vector{x: x, y: plan.right.y})
		lateral[i] = len(path) - 1
		if i+1 < count {
			x += recycleRackRailGap
			appendPoint(vector{x: x, y: plan.left.y})
			lateral[i+1] = len(path) - 1
			appendPoint(vector{x: x, y: plan.sideY})
		}
	}
	sideTrack := b.byPath(path)
	trackFor(plan.side, sideTrack)
	l.output = l.outputs[0]
	for i := 0; i < count; i++ {
		if err := b.checkGeneration("短轴回流排装配"); err != nil {
			return nil, err
		}
		x := machineX(i)
		machine := b.make(p.MachineID, x, 0, 0)
		machine.record.RecipeID = int16(p.RecipeID)
		machine.record.Yaw, machine.record.Yaw2 = float32(plan.yaw*90), float32(plan.yaw*90)
		machine.record.InputToSlot = 0
		machine.record.Parameters = []int32{int32(max(0, p.ProductionMode))}
		l.machines = append(l.machines, machine)
		for rail, material := range plan.rails {
			slot := plan.end[rail]
			armFor(machine, anchors[rail][int(math.Round((x+slot.x)*subdivisions))], slot, material)
		}
		side := plan.right
		if i%2 == 1 {
			side = plan.left
		}
		armFor(machine, sideTrack[lateral[i]], side, plan.side)
	}
	b.trimMachineTrackEnds(l, begin)
	if b.logistics != nil {
		appendUniqueRuleChecks(b, LogisticsCheck{RuleID: "machine-recycle-short-axis-rack", Status: "passed", Message: "独立毛流轨接入实际端面槽，外轨通过成对机器之间的侧槽取放；回流门与逐机臂带仍参加完整终检"})
	}
	return l, nil
}
