package build

// 文件职责：以普通碰撞规则装配共用原料及产物轨的紧凑相向机器排。
// 使用：独立普通密度候选；边界：仍走原生分拣器、严格带段及整厂物流和供电验收。

import (
	"fmt"
	"math"
	"slices"
	"sync"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// standardCompactPairGeometry 职责：保存同一原型相向的实际槽位；使用：整轨候选装配；边界：槽位、朝向及机器外形来自原型验证目录。
type standardCompactPairGeometry struct {
	south, north [2]rackSlot
	yaw          int
}

// standardCompactPairKey 职责：按真实物品和模型区分原型槽；使用：只读原型计算复用；边界：不缓存实体或候选结果。
type standardCompactPairKey struct {
	item  int
	model int16
}

// standardCompactPairPrototypes 职责：共享只读的常见原型槽位结果；使用：拆行及装配；边界：具体供料及空间范围每条线重新计算。
var standardCompactPairPrototypes sync.Map

// standardCompactPair 职责：描述两个地面料带、两侧机器坐标与实际臂跨格；使用：按满载毛流接受独立布局；边界：机器仅用用户选择的臂和带。
type standardCompactPair struct {
	geometry standardCompactPairGeometry
	railY    [2]float64
	machineY [2]float64
	reach    [2][2]int
	pitch    float64
}

// standardCompactPairPrototype 职责：选取可在中心两条轨上分开工作的南北真实槽；使用：一原料一产物的普通熔炉或制造台；边界：不挪用同一机器槽或假设原型对称。
func (b *builder) standardCompactPairPrototype(p productionLine) (standardCompactPairGeometry, bool) {
	key := standardCompactPairKey{item: p.MachineID, model: b.models[p.MachineID]}
	if shared, ok := standardCompactPairPrototypes.Load(key); ok {
		return shared.(standardCompactPairGeometry), true
	}
	models, err := b.machineDirectPrototypes([]int{p.MachineID})
	if err != nil || len(models) != 1 {
		return standardCompactPairGeometry{}, false
	}
	// 普通地面行沿 X 方向重复，南北槽保持原生产行的朝向。
	const yaw = 0
	var south, north []rackSlot
	for index, slot := range models[0].slots[yaw] {
		if math.Abs(slot.dx) > .03 {
			continue
		}
		if slot.dy > .99 {
			south = append(south, rackSlot{index, slot})
		}
		if slot.dy < -.99 {
			north = append(north, rackSlot{index, slot})
		}
	}
	sortSlots := func(slots []rackSlot) {
		slices.SortFunc(slots, func(a, c rackSlot) int {
			if a.x < c.x {
				return -1
			}
			if a.x > c.x {
				return 1
			}
			return a.index - c.index
		})
	}
	sortSlots(south)
	sortSlots(north)
	if len(south) != 3 || len(north) != 3 {
		return standardCompactPairGeometry{}, false
	}
	pair := standardCompactPairGeometry{
		south: [2]rackSlot{south[1], south[0]},
		north: [2]rackSlot{north[2], north[1]},
		yaw:   yaw,
	}
	standardCompactPairPrototypes.Store(key, pair)
	return pair, true
}

// planStandardCompactPair 职责：用实际单机毛流检验中央双轨分拣能力；使用：容量组拆行和局部装配；边界：回流、附件及不匹配槽形照旧装配。
func (b *builder) planStandardCompactPair(p productionLine, r quant.Recipe) (standardCompactPair, bool) {
	if !productionPackingOptions(b.generationCtx).StandardPairedRows || b.policy == nil ||
		b.policy.density != densityStandard || !b.denseSpatial || b.policy.separateBelts ||
		b.policy.lineAssembly.branchSingleRow || !b.policy.lineAssembly.reverseOutputRows ||
		(b.policy.mode != 1 && b.policy.mode != 2 && b.policy.mode != 3 && b.policy.mode != 4) ||
		(p.MachineType != 1 && p.MachineType != 2) || p.MachineCount < 2 ||
		b.setting.EnableIntermediateBuffer || b.setting.EnableFlowMonitor ||
		p.IncreasePoints != 0 || len(r.Items) != 1 || len(r.Results) != 1 || recipeHasMachineRecycle(r) {
		return standardCompactPair{}, false
	}
	geom, ok := b.standardCompactPairPrototype(p)
	if !ok {
		return standardCompactPair{}, false
	}
	facts, err := loadAssemblyFacts()
	if err != nil {
		return standardCompactPair{}, false
	}
	conf, exists := facts.geometry[p.MachineType]
	if !exists {
		return standardCompactPair{}, false
	}
	inputs, outputs, err := machineInserterRates(p, r)
	if err != nil {
		return standardCompactPair{}, false
	}
	// 两条地面轨相隔半格，保证大于严格带段的 0.46 米中心距。
	// 最近取放点略大于机带臂的 0.88 格下界，远点保持在一格跨度的 1.5 格舍入边界内。
	const trackGap, slotGap = .5, .92
	plan := standardCompactPair{
		geometry: geom,
		railY:    [2]float64{0, trackGap},
		machineY: [2]float64{-max(geom.south[0].y, geom.south[1].y) - slotGap, trackGap - min(geom.north[0].y, geom.north[1].y) + slotGap},
		pitch:    machineSpacing(p.MachineType, conf, b.setting.extraSpace(p.MachineType)),
	}
	for side, slots := range [2][2]rackSlot{geom.south, geom.north} {
		for track, rate := range [2]materialRate{inputs[0], outputs[0]} {
			distance := math.Abs(plan.railY[track] - plan.machineY[side] - slots[track].y)
			reach := int(math.Round(distance))
			if distance < .88 || reach < 1 || reach > 3 || exact.Cmp(rate, inserterCapacityPerMinute(b.setting.InserterLv, reach)) > 0 {
				return standardCompactPair{}, false
			}
			plan.reach[side][track] = reach
		}
	}
	return plan, true
}

// buildStandardCompactPair 职责：创建实际共享轨道及其两侧的独立原型槽；使用：普通候选的局部线装配；边界：真实对外带头保留给原布线路径，未使用密铺节点或臂标记。
func (b *builder) buildStandardCompactPair(p productionLine, r quant.Recipe, count int, plan standardCompactPair) (*line, error) {
	limit, err := productionBeltRowLimit(p, r, b.setting, count)
	if err != nil {
		return nil, err
	}
	if count > limit {
		return nil, &blueprint.Error{Code: "GEN_E_OVERFLOW", Message: fmt.Sprintf("普通双面排的单带毛流只支持 %d 台，当前实际为 %d 台", limit, count)}
	}
	begin := len(b.all)
	const divisions = 4
	faces := [2][2]rackSlot{plan.geometry.south, plan.geometry.north}
	left, right := 0., 0.
	for _, face := range faces {
		for _, socket := range face {
			gridX := math.Round(socket.x*divisions) / divisions
			left, right = min(left, gridX), max(right, gridX)
		}
	}
	// 带头在 x=0 与 x=1 保持接驳切向，首个四分之一格取放点与 x=1 至少相隔半格。
	first := max(2, 1.5-left)
	columns := (count + 1) / 2
	machineX := func(i int) float64 { return first + float64(i/2)*plan.pitch }
	end := int(math.Ceil((first + float64(columns-1)*plan.pitch + max(2, right+1)) * divisions))
	var tracks, anchors [2][]*placed
	for track := range tracks {
		wanted := make([]bool, end+1)
		for i := 0; i < count; i++ {
			x := machineX(i) + faces[i%2][track].x
			wanted[int(math.Round(x*divisions))] = true
		}
		tracks[track], anchors[track] = b.groundTrackNodes(wanted, plan.railY[track], b.standardTrackStep(), divisions)
	}
	l := &line{info: p, recipe: r, standardCompactPaired: true, inputs: [][]*placed{tracks[0]}, outputs: [][]*placed{tracks[1]}, output: tracks[1]}
	for i := 0; i < count; i++ {
		if err := b.checkGeneration("普通双面共轨装配"); err != nil {
			return nil, err
		}
		side, x := i%2, machineX(i)
		machine := b.make(p.MachineID, x, plan.machineY[side], 0)
		machine.record.RecipeID = int16(p.RecipeID)
		machine.record.Yaw, machine.record.Yaw2 = float32(plan.geometry.yaw*90), float32(plan.geometry.yaw*90)
		machine.record.InputToSlot = 0
		machine.record.Parameters = []int32{int32(max(0, p.ProductionMode))}
		l.machines = append(l.machines, machine)
		for track, socket := range faces[side] {
			slot := vector{x: x + socket.x, y: machine.a.y + socket.y}
			belt := anchors[track][int(math.Round(slot.x*divisions))]
			cargo := belt.a
			if track == 0 {
				yaw := machineDirectYaw(slot.x-cargo.x, slot.y-cargo.y)
				b.makeMachineDirectArm(belt, machine, cargo, slot, yaw, yaw, -1, socket.index, plan.reach[side][track], 0)
			} else {
				yaw := machineDirectYaw(cargo.x-slot.x, cargo.y-slot.y)
				b.makeMachineDirectArm(machine, belt, slot, cargo, yaw, yaw, socket.index, -1, plan.reach[side][track], 0)
			}
		}
	}
	b.trimMachineTrackEnds(l, begin)
	if b.logistics != nil {
		appendUniqueRuleChecks(b, LogisticsCheck{RuleID: "standard-compact-paired-rows", Status: "passed", Message: "相向生产设备共用中央独立原料带与产物带；使用实际原型槽和请求分拣器等级，整厂执行普通带段与供电校验"})
	}
	return l, nil
}
