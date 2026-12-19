package build

// 文件职责：让普通熔炉和制造台两排共用中间的地面料带。每种物料使用独立轨道，
// 两排通过不同的实体槽位直接取放。机器节距、带速、增产剂和分拣器能力取自当前请求。

import (
	"math"
	"slices"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// standardTrackPort 表示同一物料在两排机器上的槽位，物理轨道从南向北编号。
type standardTrackPort struct {
	southSlot, northSlot int
}

type standardTrackPlan struct {
	ports       []standardTrackPort
	outerFeed   bool
	sprayPrefix int
}

// planStandardSharedTracks 按最远一侧的真实跨度核验每种物料，放不下并联臂或需要喷涂的产线继续使用通用行。
func planStandardSharedTracks(p productionLine, recipe quant.Recipe, setting Setting) (standardTrackPlan, bool) {
	return planStandardSharedTrackGeometry(p, recipe, setting, false)
}

// planStandardSharedTrackGeometry 给选定喷涂候选的同料输入保留已验证的首段净空。
func planStandardSharedTrackGeometry(p productionLine, recipe quant.Recipe, setting Setting, permitSpray bool) (standardTrackPlan, bool) {
	return planStandardSharedInputs(p, recipe, setting, permitSpray, false)
}

func planStandardSharedInputs(p productionLine, recipe quant.Recipe, setting Setting, permitSpray, permitTwoCoaters bool) (standardTrackPlan, bool) {
	plan := standardTrackPlan{}
	if p.IncreasePoints > 0 {
		if !permitSpray || len(recipe.Items) != 1 && (!permitTwoCoaters || len(recipe.Items) != 2) || p.ProductionMode < 0 {
			return plan, false
		}
		plan.sprayPrefix = 4
	}
	if (p.MachineType != 1 && p.MachineType != 2) || len(recipe.Results) != 1 ||
		len(recipe.Items) < 1 || len(recipe.Items) > 2 || recipeHasMachineRecycle(recipe) {
		return plan, false
	}
	ports := []standardTrackPort{{1, 2}, {0, 1}}
	if len(recipe.Items) == 2 {
		if p.MachineType != 2 {
			return plan, false
		}
		// 北排东移一格。两排中相对的分拣器各自止于相邻轨，最长的两根臂分别使用无人占用的外槽。
		ports = []standardTrackPort{{1, 2}, {2, 0}, {0, 1}}
	}
	inputs, outputs, err := machineInserterRates(p, recipe)
	if err != nil {
		return plan, false
	}
	plan.ports = ports
	for rail, rate := range append(inputs, outputs...) {
		reach := max(rail+1, len(ports)-rail)
		if exact.Cmp(rate, inserterCapacityPerMinute(setting.InserterLv, reach)) > 0 {
			if len(ports) != 2 || exact.Cmp(exact.Max(inputs[0], outputs[0]), inserterCapacityPerMinute(setting.InserterLv, 1)) > 0 {
				return standardTrackPlan{}, false
			}
			// 一格臂能满产时将进料放在两外侧，共用中间一条出货带，两行中心相距四格。
			plan.outerFeed = true
			break
		}
	}
	return plan, true
}

// buildStandardSharedTracks 将已核验的南北槽位接到同一组整数格地面带；奇数台的最后一列只建一台。
func (b *builder) buildStandardSharedTracks(p productionLine, recipe quant.Recipe, count int, conf geometry, plan standardTrackPlan) (*line, error) {
	begin := len(b.all)
	ports := plan.ports
	l := &line{info: p, recipe: recipe, sprayStreetShared: plan.sprayPrefix != 0 && len(recipe.Items) == 1}
	pitch := machineSpacing(p.MachineType, conf, b.setting.extraSpace(p.MachineType))
	columns := (count + 1) / 2
	stagger := 0
	if len(ports) == 3 {
		stagger = 1
	}
	lastAnchor := (columns-1)*int(pitch) + int(conf.Start) + plan.sprayPrefix + 2
	if count%2 == 0 {
		lastAnchor += stagger
	}
	tracks := make([][]*placed, len(ports))
	lookups := make([][]*placed, len(ports))
	step := b.standardTrackStep()
	for rail, slots := range ports {
		anchors := make([]bool, lastAnchor+2)
		// 入口净空内保留整数宿主，x=2 是公共 finishMachineTracks 的喷涂位置。
		for x := 0; x < plan.sprayPrefix; x++ {
			anchors[x] = true
		}
		for column := 0; column < columns; column++ {
			x := column*int(pitch) + int(conf.Start) + plan.sprayPrefix
			anchors[x+slots.southSlot] = true
			if column < count/2 && !(plan.outerFeed && rail == 0) {
				anchors[x+stagger+slots.northSlot] = true
			}
		}
		tracks[rail], lookups[rail] = b.standardTrackNodes(anchors, conf.Top+1+float64(rail), step)
	}
	var northFeed, northLookup []*placed
	if plan.outerFeed {
		// 把两条既有轨移到南外供料、中央出货位置，在机器末端一次折向北外侧。
		shift(tracks[0], 0, -(conf.Bottom + conf.Top + 2), 0)
		shift(tracks[1], 0, -1, 0)
		northY := 2*(conf.Top+1) + conf.Bottom + 1
		anchors := make([]bool, lastAnchor+2)
		for column := 0; column < count/2; column++ {
			anchors[column*int(pitch)+int(conf.Start)+plan.sprayPrefix+ports[0].northSlot] = true
		}
		northFeed, northLookup = b.standardTrackNodes(anchors, northY, step)
	}
	l.inputs, l.outputs = tracks[:len(recipe.Items)], tracks[len(recipe.Items):]
	l.output = l.outputs[0]
	for index := 0; index < count; index++ {
		if err := b.checkGeneration("普通双排共带装配"); err != nil {
			return nil, err
		}
		north := index%2 == 1
		shiftX, y := 0, 0.
		if north {
			shiftX, y = stagger, conf.Top+float64(len(ports))+conf.Bottom+1
			if plan.outerFeed {
				y = conf.Top + conf.Bottom + 2
			}
		}
		machine := b.make(p.MachineID, math.Floor(conf.Left+conf.Start)+float64(plan.sprayPrefix)+float64(index/2)*pitch+float64(shiftX), y, 0)
		if b.policy.density == densityDense {
			machine.densityPattern = "single-row"
			if index < count/2*2 {
				machine.densityPattern = "paired-rows"
			}
		}
		machine.record.RecipeID, machine.record.Yaw, machine.record.Yaw2 = int16(p.RecipeID), conf.Yaw, conf.Yaw
		machine.record.InputToSlot = 0
		machine.record.Parameters = []int32{int32(max(0, p.ProductionMode))}
		l.machines = append(l.machines, machine)
		for rail, slots := range ports {
			reach, slot := rail+1, slots.southSlot
			if north {
				reach, slot = len(ports)-rail, slots.northSlot
			}
			port := machineInserterPort{top: !north, reach: reach, slots: []int{slot}}
			track := lookups[rail]
			if plan.outerFeed {
				port.reach = 1
				if rail == 0 {
					port.top = north
					if north {
						track = northLookup
					}
				}
			}
			if err := b.buildMachineInserterPort(machine, track, port, conf, index/2, pitch, float64(shiftX+plan.sprayPrefix), rail == len(ports)-1, 0); err != nil {
				return nil, err
			}
		}
	}
	if plan.outerFeed {
		south := tracks[0][len(tracks[0])-1]
		reverse(northFeed)
		slices.Reverse(northFeed)
		cornerX := south.a.x + 1
		corner := b.byPath(manhattan(vector{cornerX, south.a.y, 0}, vector{cornerX, northFeed[0].a.y, 0}, false))
		connect(south, corner[0])
		connect(corner[len(corner)-1], northFeed[0])
		l.inputs[0] = append(append(tracks[0], corner...), northFeed...)
	}
	if shortProductionBelts(b.generationCtx) && b.policy != nil && b.policy.lineAssembly.reverseOutputRows &&
		!usesFoundryCore(b.generationCtx) {
		b.trimMachineTrackEnds(l, begin)
	}
	return l, nil
}
