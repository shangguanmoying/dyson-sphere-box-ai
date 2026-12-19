package build

// 文件职责：识别严格联产闭环并装配有独立净油接口的成对精炼行。
// 使用：普通黑盒的分行和局部装配；边界：只直递唯一无余量联产物，回流及两个原生产者的净油身份仍由公共规则逐线证明。

import (
	"context"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// refineryPairMaterial 保存纯直递物料与保留真实回流的共生产物。
type refineryPairMaterial struct {
	direct, recycle int
}

// refineryPairsEnabled 限定独立试验的普通精炼黑盒，不与街道或有附件的普通候选叠用。
func (b *builder) refineryPairsEnabled() bool {
	if b.generationCtx == nil {
		return false
	}
	_, selected := b.generationCtx.Value(refineryFactoryKey{}).(int)
	return selected && b.policy != nil &&
		b.policy.usesGroundRows() && b.directBoundaryUnits != nil && b.denseSpatial && !b.denseStreetCandidate &&
		!b.setting.EnableIntermediateBuffer && !b.setting.EnableFlowMonitor && !b.setting.UseMixed
}

// refineryPairError 返回可由原候选集处理的明确装配失败。
func refineryPairError(message string) error {
	return &blueprint.Error{Code: "GEN_E_PORT_UNVERIFIED", Message: "成对精炼：" + message}
}

// refineryPairMaterials 检查可重复的逐列联产关系及严格零净补料回流。机器类别只用于限定已实施的端口形状。
func refineryPairMaterials(source, receiver *transportRow, item int) (refineryPairMaterial, bool) {
	a, c := source.info, receiver.info
	if source.owner == receiver.owner || a.MachineType != 3 || c.MachineType != 3 || a.MachineID != c.MachineID ||
		a.MachineCount == 0 || a.MachineCount != c.MachineCount || a.IncreasePoints != 0 || c.IncreasePoints != 0 ||
		a.Capacity == nil || c.Capacity == nil || a.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad ||
		c.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad ||
		len(source.recipe.Items) != 1 || len(source.recipe.Results) != 2 ||
		recipeHasMachineRecycle(source.recipe) || len(receiver.recipe.Items) != 3 || len(receiver.recipe.Results) != 1 {
		return refineryPairMaterial{}, false
	}
	recycle := receiver.recipe.Results[0]
	if recycle == item || !slices.Contains(source.recipe.Results, item) || !slices.Contains(source.recipe.Results, recycle) ||
		!slices.Contains(receiver.recipe.Items, item) || !slices.Contains(receiver.recipe.Items, recycle) {
		return refineryPairMaterial{}, false
	}
	grossOil := c.facts.ConfiguredGrossInputs[recycle]
	netOil := c.netOutputs[recycle]
	grossA := a.facts.ConfiguredGrossOutputs[item]
	grossC := c.facts.ConfiguredGrossInputs[item]
	if !exact.IsPositive(grossA) || !exact.IsPositive(grossC) || !exact.Equal(grossA, grossC) ||
		!exact.Equal(a.netOutputs[item], grossA) || !exact.Equal(c.netInputs[item], grossC) ||
		!exact.IsPositive(grossOil) || !exact.IsPositive(netOil) || exact.IsPositive(c.netInputs[recycle]) ||
		!exact.Equal(exact.Sub(c.facts.ConfiguredGrossOutputs[recycle], grossOil), netOil) {
		return refineryPairMaterial{}, false
	}
	return refineryPairMaterial{direct: item, recycle: recycle}, true
}

// alignRefineryPairRows 使用两侧原有分行边界的并集，使逐列物料可对应。仅重复行事实，保留机数和小段上限。
func (b *builder) alignRefineryPairRows(rows []*transportRow) []*transportRow {
	if !b.refineryPairsEnabled() {
		return rows
	}
	nodes := map[string]int{}
	for _, node := range b.flowGraph.Nodes {
		if node.Kind == "production" {
			nodes[node.ID] = node.ProductionIndex
		}
	}
	owners := map[int][]*transportRow{}
	for _, row := range rows {
		owners[row.owner] = append(owners[row.owner], row)
	}
	replacement := map[int][]*transportRow{}
	for _, edge := range b.flowGraph.Edges {
		from, fromOK := nodes[edge.SourceNodeID]
		to, toOK := nodes[edge.TargetNodeID]
		if edge.FlowKind != "internal" || !fromOK || !toOK || len(owners[from]) == 0 || len(owners[to]) == 0 ||
			replacement[from] != nil || replacement[to] != nil {
			continue
		}
		a, c := owners[from][0], owners[to][0]
		if _, ok := refineryPairMaterials(a, c, edge.ItemID); !ok ||
			!exact.Equal(edgeAmount(edge), a.info.netOutputs[edge.ItemID]) {
			continue
		}
		isolated := true
		for _, other := range b.flowGraph.Edges {
			if other.ID != edge.ID && other.ItemID == edge.ItemID &&
				(other.SourceNodeID == edge.SourceNodeID || other.TargetNodeID == edge.TargetNodeID) {
				isolated = false
			}
		}
		if !isolated {
			continue
		}
		prior := 0
		var ends []int
		for _, group := range [][]*transportRow{owners[from], owners[to]} {
			cumulative := 0
			for _, row := range group {
				cumulative += row.count
				ends = append(ends, cumulative)
			}
		}
		slices.Sort(ends)
		for _, end := range slices.Compact(ends) {
			for prior < end {
				count := min(8, end-prior)
				for _, base := range []*transportRow{a, c} {
					row := *base
					row.count = count
					row.inputs = map[int]*placed{}
					replacement[row.owner] = append(replacement[row.owner], &row)
				}
				prior += count
			}
		}
	}
	if len(replacement) == 0 {
		return rows
	}
	result := make([]*transportRow, 0, len(rows))
	for _, row := range rows {
		next, exists := replacement[row.owner]
		if exists {
			result = append(result, next...)
			replacement[row.owner] = nil
		} else {
			result = append(result, row)
		}
	}
	return result
}

// strictRefineryPairEdge 证明当前真实行的全部直递物料只在这条规范份额上交付。
func (b *builder) strictRefineryPairEdge(route *transportRoute) (refineryPairMaterial, bool) {
	from, to, item := route.from, route.to, route.edge.ItemID
	if from == nil || to == nil || route.edge.FlowKind != "internal" || route.inputRole != recipeInputRole ||
		from.count <= 0 || from.count != to.count {
		return refineryPairMaterial{}, false
	}
	material, ok := refineryPairMaterials(from, to, item)
	if !ok || !exact.Equal(route.rate, exact.MustQuo(exact.Mul(from.info.netOutputs[item], exact.Int(int64(from.count))), exact.Int(int64(from.info.MachineCount)))) {
		return refineryPairMaterial{}, false
	}
	for _, other := range b.transportRoutes {
		if other == route {
			continue
		}
		if other.edge.ItemID == item && (other.from == from || other.to == to) ||
			other.to == to && other.edge.ItemID == material.recycle {
			return refineryPairMaterial{}, false
		}
	}
	return material, true
}

// assembleRefineryPairs 在普通装箱前做成完整刚体，有油回流、原料口和净产物口，其余行照常装配。
func (b *builder) assembleRefineryPairs(ctx context.Context, occupied map[*transportRow]bool) ([]denseSpatialUnit, map[*transportRow]bool, error) {
	if !b.refineryPairsEnabled() {
		return nil, nil, nil
	}
	matched := map[*transportRow]bool{}
	var units []denseSpatialUnit
	for _, route := range b.transportRoutes {
		material, ok := b.strictRefineryPairEdge(route)
		if !ok || matched[route.from] || matched[route.to] || occupied[route.from] || occupied[route.to] {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		begin := len(b.all)
		if err := b.buildRefineryPair(ctx, route, material); err != nil {
			return nil, nil, err
		}
		matched[route.from], matched[route.to] = true, true
		units = append(units, denseSpatialUnit{entities: b.all[begin:], rows: []*transportRow{route.from, route.to}})
	}
	return units, matched, nil
}

// buildRefineryPair 排布机对机传料间隙和两侧纯物料轨，继续用公共回流门及输出分配。
func (b *builder) buildRefineryPair(ctx context.Context, route *transportRoute, material refineryPairMaterial) error {
	facts, err := loadAssemblyFacts()
	if err != nil {
		return err
	}
	from, to := route.from, route.to
	conf := facts.geometry[from.info.MachineType]
	pitch := b.setting.productionRowPitch(from.info.MachineType, conf, b.policy)
	if pitch != math.Floor(pitch) || conf.Start != math.Floor(conf.Start) {
		return refineryPairError("整数抓取锚点无法共用")
	}
	space := conf.Top + conf.Bottom + 2
	for index, row := range []*transportRow{from, to} {
		begin := len(b.all)
		row.line = &line{info: row.info, recipe: row.recipe, inputs: make([][]*placed, len(row.recipe.Items)), outputs: make([][]*placed, len(row.recipe.Results))}
		b.owner = row.owner
		for column := 0; column < row.count; column++ {
			m := b.make(row.info.MachineID, math.Floor(conf.Left+conf.Start)+float64(column)*pitch, float64(index)*space, 0)
			if b.policy.density == densityDense {
				m.densityPattern = "direct-chain-row"
			}
			m.record.RecipeID, m.record.Yaw, m.record.Yaw2 = int16(row.info.RecipeID), conf.Yaw, conf.Yaw
			m.record.Parameters = []int32{int32(max(0, row.info.ProductionMode))}
			row.line.machines = append(row.line.machines, m)
		}
		rail := 0
		for _, output := range []bool{false, true} {
			items := row.recipe.Items
			if output {
				items = row.recipe.Results
			}
			for port, item := range items {
				if item == material.direct {
					continue
				}
				if err := b.buildRefineryPairRail(row, conf, pitch, rail, item, port, index == 1, output); err != nil {
					return err
				}
				rail++
			}
		}
		row.line.all = append([]*placed(nil), b.all[begin:]...)
		b.machineLines = append(b.machineLines, row.line)
	}
	catalog, err := placement.LoadCatalog()
	if err != nil {
		return err
	}
	geometry, err := catalog.Geometry(from.line.machines[0].record.ItemID, from.line.machines[0].record.ModelIndex)
	if err != nil {
		return err
	}
	plane := newPlanarRuleEncoding()
	sourcePorts := productionDirectPorts{outputs: map[*placed]int{}}
	targetPorts := productionDirectPorts{inputs: map[*placed]int{}}
	point := func(machine *placed, slot int8, input bool) (vector, float32, error) {
		world, err := planarWorldPoint(machine.a, .2)
		if err != nil {
			return vector{}, 0, err
		}
		pose, err := plane.recordPose(vector{world[0], world[1], world[2]}, machine.record.Yaw, 0, 0)
		if err != nil {
			return vector{}, 0, err
		}
		port := surfaceSlotPose(pose, geometry.SlotPoses[slot], input)
		return vector{port.position[0] / planarGridLength, port.position[2] / planarGridLength, 0}, machineDirectYaw(port.axes[2][0], port.axes[2][2]), nil
	}
	b.owner = from.owner
	for i, source := range from.line.machines {
		target := to.line.machines[i]
		out, in := conf.Slots[4], conf.Slots[1]
		a, yaw, err := point(source, out, false)
		if err != nil {
			return err
		}
		c, yaw2, err := point(target, in, true)
		if err != nil {
			return err
		}
		reach := int(math.RoundToEven(math.Hypot(a.x-c.x, a.y-c.y) - .3))
		if reach < 1 || reach > 3 || exact.Cmp(inserterCapacityPerMinute(b.setting.InserterLv, reach), exact.MustQuo(route.rate, exact.Int(int64(from.count)))) < 0 {
			return refineryPairError("所选分拣器不能在真实跨度直递配置毛流")
		}
		arm := b.makeMachineDirectArm(source, target, a, c, yaw, yaw2, int(out), int(in), reach, material.direct)
		route.directArms = append(route.directArms, arm)
		from.line.all = append(from.line.all, arm)
		to.line.all = append(to.line.all, arm)
		sourcePorts.outputs[arm] = slices.Index(from.recipe.Results, material.direct)
		targetPorts.inputs[arm] = slices.Index(to.recipe.Items, material.direct)
	}
	for _, row := range []*transportRow{from, to} {
		b.owner = row.owner
		for i, track := range row.line.inputs {
			if len(track) == 0 {
				continue
			}
			item := row.recipe.Items[i]
			stub := b.prepareConnectedInputStub(row, item, recipeInputRole, track[0])
			row.inputStubs[item], row.inputs[item] = stub, stub[0]
		}
		if row == to {
			if err := b.prepareMachineRecyclesWithClosedIntake(row, true); err != nil {
				return err
			}
		}
		if err := b.attachFilteredOutputs(row); err != nil {
			return err
		}
		ports := sourcePorts
		if row == to {
			ports = targetPorts
		}
		if err := validateLineMachineInsertersWithDirect(row.line, b.setting, ports); err != nil {
			return err
		}
		if err := b.annotateLineProductionRatesForDirect(row.line, ports); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// buildRefineryPairRail 使用一般抓取轨和所选带臂级别构造一条真实独立的外侧轨。
func (b *builder) buildRefineryPairRail(row *transportRow, conf geometry, pitch float64, rail, item, port int, top, output bool) error {
	reach := rail + 1
	slot := rail
	if top {
		slot = 2 - rail
	}
	y := row.line.machines[0].a.y - conf.Bottom - float64(reach)
	if top {
		y = row.line.machines[0].a.y + conf.Top + float64(reach)
	}
	anchor := int(conf.Start) + slot
	anchors := make([]bool, int(pitch)*(row.count-1)+anchor+2)
	for column := 0; column < row.count; column++ {
		anchors[column*int(pitch)+anchor] = true
	}
	track, lookup := b.standardTrackNodes(anchors, y, b.standardTrackStep())
	if output {
		reverse(track)
		row.line.outputs[port] = track
		row.line.output = track
	} else {
		row.line.inputs[port] = track
	}
	track[0].record.Parameters = []int32{int32(item), 0}
	p := machineInserterPort{top: top, reach: reach, slots: []int{slot}}
	for column, machine := range row.line.machines {
		filter := 0
		if output {
			filter = item
		}
		if err := b.buildMachineInserterPort(machine, lookup, p, conf, column, pitch, 0, output, filter); err != nil {
			return err
		}
	}
	return nil
}
