package build

// 文件职责：为有限等机数线性生产链装配直递臂、独立外部物料轨和一座真实塔。
// 使用：普通塔候选。边界：只替换适配的内部物料端，复用公共流图、塔口、定位和终检。

import (
	"context"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/helper/blueprint/build/placement"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// stationProductionChainKind 标识有限直递链，作为普通塔独立候选。
const stationProductionChainKind = "station-production-chain"

// stationCloseChainKind 比较按真实原型宽度排列的半格机列，两种机距分别经过球面终检。
const stationCloseChainKind = "station-close-chain"

// productionChainRow 保存生产行与真实外供份额。中间产物始终沿唯一的输出规范边。
type productionChainRow struct {
	row    *transportRow
	inputs []*transportRoute
	output *transportRoute
}

// productionChainRail 保存实体槽与塔槽的分工，轨位在局部正交坐标中计算。
type productionChainRail struct {
	route                    *transportRoute
	stage, slot, reach, dock int
	top, output              bool
	inset                    float64
}

// stationProductionChainEligible 以可信输入快速限定工序数、机器数、附件和纬圈。
func stationProductionChainEligible(input *PreparedInput) bool {
	req := input.request
	if input.policy.separateBelts || !stationCellSurfaceAvailable(input) ||
		len(req.productions) < 2 || len(req.productions) > 3 || len(req.Plan.Targets) != 1 || len(req.Plan.Leftovers) != 0 ||
		req.Setting.UseMixed || req.Setting.EnableIntermediateBuffer || req.Setting.EnableFlowMonitor {
		return false
	}
	count := req.productions[0].MachineCount
	if count < 2 || count > 8 {
		return false
	}
	for _, production := range req.productions {
		if production.MachineCount != count || production.IncreasePoints != 0 || production.MachineType < 1 || production.MachineType > 2 ||
			production.Capacity == nil || production.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad {
			return false
		}
	}
	return true
}

// assembleStationProductionChain 复用标准分行，并将专用固定几何送入现有黑盒终检。
func (b *builder) assembleStationProductionChain(ctx context.Context, input *PreparedInput, config contract.StationConfig, closePitch bool) error {
	if !stationProductionChainEligible(input) {
		return productionChainUnsupported("机器比例、附件或纬圈不符合固定直递链")
	}
	policy := *b.policy
	policy.groundRowGeometry = true
	policy.records = recordStationBlackbox
	policy.logistics = logisticsFinalization{validateConnectedRoutes: true, validateSelfSprays: true, validateEdgeConservation: true, reportSharedPath: true}
	b.policy, b.denseSpatial = &policy, true
	b.directBoundaryUnits = func(ctx context.Context, rows []*transportRow) ([]denseSpatialUnit, error) {
		chain, err := b.planStationProductionChain(rows, config)
		if err != nil {
			return nil, err
		}
		if err := b.buildStationProductionChain(ctx, chain, config, closePitch); err != nil {
			return nil, err
		}
		return []denseSpatialUnit{{entities: b.all}}, nil
	}
	rows, err := b.planTransportRows(ctx, input.request, input.dataset)
	if err != nil {
		return err
	}
	if len(rows) != len(input.request.productions) {
		return productionChainUnsupported("标准带容量要求进一步拆排")
	}
	units, err := b.directBoundaryUnits(ctx, rows)
	if err != nil {
		return err
	}
	return b.placeStationCellOnSurface(ctx, input, units)
}

// productionChainUnsupported 让不满足当前模板的请求由原候选接续。
func productionChainUnsupported(reason string) error {
	return &blueprint.Error{Code: "GEN_E_PORT_UNVERIFIED", Message: "固定塔直递链：" + reason}
}

// planStationProductionChain 验证现有规范边确实构成逐列可按满负荷配对的线性链。
func (b *builder) planStationProductionChain(rows []*transportRow, config contract.StationConfig) ([]*productionChainRow, error) {
	byRow := make(map[*transportRow]*productionChainRow, len(rows))
	parents := make(map[*transportRow]bool, len(rows))
	for _, row := range rows {
		if len(row.recipe.Results) != 1 || recipeHasMachineRecycle(row.recipe) || len(row.outputs) != 1 {
			return nil, productionChainUnsupported("需要无回流、单产物和单去向的生产排")
		}
		byRow[row] = &productionChainRow{row: row, output: row.outputs[0]}
	}
	capacity := b.logistics.beltCapacity
	stockItems := map[int]bool{}
	for _, route := range b.transportRoutes {
		if !exact.IsPositive(route.rate) || route.inputRole != recipeInputRole {
			return nil, productionChainUnsupported("缺少规范配方份额")
		}
		item := route.edge.ItemID
		switch {
		case route.from == nil && route.to != nil && route.edge.FlowKind == "external-input":
			row := route.to
			maximum := row.info.facts.ConfiguredGrossInputs[item]
			if byRow[row] == nil || stockItems[item] || !exact.IsPositive(maximum) || exact.Cmp(route.rate, maximum) > 0 || exact.Cmp(maximum, capacity) > 0 {
				return nil, productionChainUnsupported("真实原料轨无法独占一个满负荷带口")
			}
			stockItems[item] = true
			byRow[row].inputs = append(byRow[row].inputs, route)
		case route.from != nil && route.to != nil && route.edge.FlowKind == "internal":
			from, to := route.from, route.to
			if byRow[from] == nil || byRow[to] == nil || parents[to] || from.count != to.count || from.recipe.Results[0] != item || !slices.Contains(to.recipe.Items, item) {
				return nil, productionChainUnsupported("内部物料必须逐级一对一交付")
			}
			output := from.info.facts.ConfiguredGrossOutputs[item]
			input := to.info.facts.ConfiguredGrossInputs[item]
			if !exact.IsPositive(output) || !exact.Equal(output, input) || exact.Cmp(route.rate, output) > 0 {
				return nil, productionChainUnsupported("相邻各列的配置满负荷毛流不相等")
			}
			parents[to] = true
		case route.from != nil && route.to == nil && route.edge.FlowKind == "target-output":
			if _, err := b.stationOutputMaximum(route); err != nil {
				return nil, err
			}
			if stockItems[item] {
				return nil, productionChainUnsupported("同物品不能同时占用进出库存")
			}
			stockItems[item] = true
		default:
			return nil, productionChainUnsupported("边不属于直递链或对外塔口")
		}
	}
	var chain []*productionChainRow
	for _, row := range rows {
		if !parents[row] {
			chain = append(chain, byRow[row])
		}
	}
	if len(chain) != 1 {
		return nil, productionChainUnsupported("只接受一个线性起点")
	}
	for len(chain) < len(rows) && chain[len(chain)-1].output.to != nil {
		chain = append(chain, byRow[chain[len(chain)-1].output.to])
	}
	if len(chain) != len(rows) || chain[len(chain)-1].output.to != nil || len(chain[0].inputs) != 1 || len(chain[len(chain)-1].inputs) > 2 ||
		len(chain) == 3 && len(chain[1].inputs) > 0 || !stationCapacityAllows(config, len(stockItems), b.warperStock, stockItems) {
		return nil, productionChainUnsupported("外部物料超过固定端口或库存范围")
	}
	return chain, nil
}

// stationCapacityAllows 为已有的塔专用翘曲器库存预留原规格槽位。
func stationCapacityAllows(config contract.StationConfig, count, warpers int, items map[int]bool) bool {
	if warpers > 0 && config.DualRoleFields && !items[spaceWarperID] {
		count++
	}
	return count <= config.ItemSlots
}

// buildStationProductionChain 重复平行生产列，用公共抓取节点及原型槽连接外部轨和直接臂。
func (b *builder) buildStationProductionChain(ctx context.Context, chain []*productionChainRow, config contract.StationConfig, closePitch bool) error {
	facts, err := loadAssemblyFacts()
	if err != nil {
		return err
	}
	last := len(chain) - 1
	geometries := make([]geometry, len(chain))
	centers := make([]float64, len(chain))
	pitch, regularPitch := 0., 0.
	for i, stage := range chain {
		conf := facts.geometry[stage.row.info.MachineType]
		geometries[i] = conf
		extra := b.setting.extraSpace(stage.row.info.MachineType)
		spacing := machineSpacing(stage.row.info.MachineType, conf, extra)
		regularPitch = max(regularPitch, spacing)
		if closePitch {
			item := stage.row.info.MachineID
			foot, err := prototypeLayoutFootprint(int16(item), b.models[item])
			if err != nil {
				return err
			}
			body := placed{layoutFootprint: foot}
			body.record.Yaw = conf.Yaw
			lo, hi := placedFootprint(&body)
			// 对齐到半格，留出原型边缘余隙和用户指定的附加距离。
			spacing = math.Ceil(2*(hi.x-lo.x+.06))/2 + float64(extra)
		}
		pitch = max(pitch, spacing)
		if i > 0 {
			centers[i] = centers[i-1] + geometries[i-1].Top + conf.Bottom + 2
		}
	}
	if closePitch && pitch >= regularPitch {
		return productionChainUnsupported("半格机距无法缩短本生产链")
	}
	terminal := chain[last]
	sort.SliceStable(terminal.inputs, func(i, j int) bool { return exact.Cmp(terminal.inputs[i].rate, terminal.inputs[j].rate) > 0 })
	firstFeed, towerY, firstDock := geometries[0].Top+1, centers[last]-geometries[last].Bottom-1, 8
	if last == 1 {
		towerY, firstDock = firstFeed, 10
	}
	rails := []productionChainRail{{route: chain[0].inputs[0], slot: 2, reach: 1, top: true, dock: firstDock}}
	rails = append(rails, productionChainRail{route: terminal.output, stage: last, slot: 1, reach: 1, top: true, dock: 0, output: true})
	for i, route := range terminal.inputs {
		if last == 2 {
			input := productionChainRail{route: route, stage: last, slot: 2, reach: 1, dock: 10}
			if i == 1 {
				// 给无取放关系的相邻炉让出净空，第二条夹层轨保留同侧远槽。
				input.slot, input.reach, input.dock, input.inset = 0, 2, 9, .42
			}
			rails = append(rails, input)
			continue
		}
		reach, dock, slot := i+2, i+1, 2-2*i
		rails = append(rails, productionChainRail{route: route, stage: last, slot: slot, reach: reach, dock: dock, top: true})
	}
	// 按塔真实东口外端反推塔中心。东口直接接首个可取放节点，南北口沿各自留出的侧向走廊。
	eastHead := 1
	towerPosition := vector{float64(eastHead) - denseStationOuter(vector{}, 10).x, towerY, 0}
	items := make([]stationItem, 0, len(rails))
	for _, rail := range rails {
		items = append(items, stationItem{id: rail.route.edge.ItemID, provide: rail.output})
	}
	b.owner = -1
	tower := b.createStation(towerPosition, items, config)
	for i := 0; i < 12; i++ {
		tower.record.Parameters[192+4*i], tower.record.Parameters[193+4*i] = 0, 0
	}
	for i, stage := range chain {
		row, conf := stage.row, geometries[i]
		row.line = &line{info: row.info, recipe: row.recipe, inputs: make([][]*placed, len(row.recipe.Items)), outputs: make([][]*placed, len(row.recipe.Results))}
		b.owner = row.owner
		for j := 0; j < row.count; j++ {
			machine := b.make(row.info.MachineID, math.Floor(conf.Left+conf.Start)+float64(j)*pitch, centers[i], 0)
			machine.densityPattern = "direct-chain-row"
			machine.record.RecipeID, machine.record.Yaw, machine.record.Yaw2 = int16(row.info.RecipeID), conf.Yaw, conf.Yaw
			machine.record.InputToSlot = 0
			machine.record.Parameters = []int32{int32(max(0, row.info.ProductionMode))}
			row.line.machines = append(row.line.machines, machine)
		}
		row.line.all = append(row.line.all, row.line.machines...)
		b.machineLines = append(b.machineLines, row.line)
	}
	for i, rail := range rails {
		row := chain[rail.stage].row
		if err := b.buildProductionChainRail(row, rail, tower, i+1, geometries[rail.stage], pitch, eastHead); err != nil {
			return err
		}
	}
	return b.buildProductionChainDirectArms(ctx, chain, geometries, pitch)
}

// buildProductionChainRail 接真实塔槽及动态抓取轨。路径与共同容量账仍由普通直连规则核验。
func (b *builder) buildProductionChainRail(row *transportRow, rail productionChainRail, tower *placed, stock int, conf geometry, pitch float64, eastHead int) error {
	begin := len(b.all)
	item, route := rail.route.edge.ItemID, rail.route
	trackY := row.line.machines[0].a.y - conf.Bottom - float64(rail.reach)
	if rail.top {
		trackY = row.line.machines[0].a.y + conf.Top + float64(rail.reach)
	}
	trackY += rail.inset
	start := 0
	if rail.dock >= 9 {
		start = eastHead
	}
	first := int(conf.Start) + rail.slot
	subdivisions := 1
	if pitch != math.Trunc(pitch) {
		subdivisions = 2
	}
	firstTap, pitchSteps := (first-start)*subdivisions, int(math.Round(pitch*float64(subdivisions)))
	anchors := make([]bool, (row.count-1)*pitchSteps+firstTap+1)
	for i := 0; i < row.count; i++ {
		anchors[firstTap+i*pitchSteps] = true
	}
	b.owner = -1
	track, lookup := b.groundTrackNodes(anchors, trackY, b.standardTrackStep(), subdivisions)
	shift(track, float64(start), 0, 0)
	port := machineInserterPort{top: rail.top, reach: rail.reach, slots: []int{rail.slot}}
	b.owner = row.owner
	for i, machine := range row.line.machines {
		arm := b.addMachineInserterArm(machine, lookup[firstTap+i*pitchSteps], port, conf, rail.slot, rail.output, 0)
		arm.a.y += rail.inset
	}
	if rail.output {
		row.line.outputs[0], row.line.output = track, track
	} else {
		row.line.inputs[slices.Index(row.recipe.Items, item)] = track
		row.inputs[item] = track[0]
	}
	row.line.all = append(row.line.all, b.all[begin:]...)
	b.owner = -1
	outer := denseStationOuter(tower.a, rail.dock)
	points := manhattan(outer, track[0].a, rail.dock == 8)
	if rail.inset != 0 {
		// 保持塔最后两节带的姿态，在其外侧用一节短接完成小幅纬向过渡。
		outer.x -= .5
		points = []vector{outer, track[0].a}
	}
	lead := b.byPath(points[:len(points)-1])
	path := append(lead, track[0])
	if len(lead) > 0 {
		connect(lead[len(lead)-1], track[0])
	}
	head := path[0]
	if rail.output {
		reverse(track)
		reverse(path)
		slices.Reverse(path)
		stock = 0
	}
	b.connectStationRadialPort(tower, head, rail.dock, item, row.owner, route.rate, stock)
	radial := b.stationLinks[len(b.stationLinks)-1].path
	route.path = path
	route.sharedPath = append(append([]*placed(nil), track[1:]...), radial...)
	route.start, route.end, route.boundary = path[0], path[len(path)-1], tower
	head.record.Parameters = []int32{int32(item), beltRateLabel(route.rate)}
	return nil
}

// buildProductionChainDirectArms 复用目录的修正槽姿态，每列写一个真实有向机器直递臂。
func (b *builder) buildProductionChainDirectArms(ctx context.Context, chain []*productionChainRow, geometries []geometry, pitch float64) error {
	catalog, err := placement.LoadCatalog()
	if err != nil {
		return err
	}
	plane := newPlanarRuleEncoding()
	for i := 0; i+1 < len(chain); i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		from, to := chain[i].row, chain[i+1].row
		route := chain[i].output
		fromSlot, toSlot := geometries[i].Slots[4], geometries[i+1].Slots[1]
		point := func(machine *placed, slot int8, into bool) (vector, float32, error) {
			geometry, err := catalog.Geometry(machine.record.ItemID, machine.record.ModelIndex)
			if err != nil {
				return vector{}, 0, err
			}
			world, err := planarWorldPoint(machine.a, .2)
			if err != nil {
				return vector{}, 0, err
			}
			pose, err := plane.recordPose(vector{world[0], world[1], world[2]}, machine.record.Yaw, 0, 0)
			if err != nil {
				return vector{}, 0, err
			}
			port := surfaceSlotPose(pose, geometry.SlotPoses[slot], into)
			return vector{port.position[0] / planarGridLength, port.position[2] / planarGridLength, 0}, machineDirectYaw(port.axes[2][0], port.axes[2][2]), nil
		}
		a, yaw, err := point(from.line.machines[0], fromSlot, false)
		if err != nil {
			return err
		}
		z, yaw2, err := point(to.line.machines[0], toSlot, true)
		if err != nil {
			return err
		}
		reach := min(3, max(1, int(math.RoundToEven(math.Hypot(a.x-z.x, a.y-z.y)-.3))))
		if exact.Cmp(inserterCapacityPerMinute(b.setting.InserterLv, reach), exact.MustQuo(from.info.facts.ConfiguredGrossOutputs[route.edge.ItemID], exact.Int(int64(from.count)))) < 0 {
			return productionChainUnsupported("分拣器在真实跨度下不能承担单列满载")
		}
		b.owner = -1
		for j, machine := range from.line.machines {
			dx := float64(j) * pitch
			arm := b.makeMachineDirectArm(machine, to.line.machines[j], vector{a.x + dx, a.y, a.z}, vector{z.x + dx, z.y, z.z},
				yaw, yaw2, int(fromSlot), int(toSlot), reach, route.edge.ItemID)
			route.directArms = append(route.directArms, arm)
			from.line.all = append(from.line.all, arm)
			to.line.all = append(to.line.all, arm)
		}
	}
	return nil
}
