package build

// 文件职责：装配普通单进单出物流塔的定长容量组。每组独立进料，同侧双排按毛流共享真实出货。
// 使用：塔候选短路径。边界：保留旧候选和既有物料终检，本模块不进行全场寻路或改变带档、产量、请求纬带。

import (
	"context"
	"math"
	"sort"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

// stationBanksKind 职责：标识固定容量组候选；使用：塔候选枚举及装配；边界：不参与其它候选的精修。
const stationBanksKind = "station-banks"

// stationBankRow 职责：绑定真实生产行的独立供料与出货份额；使用：组合与装配；边界：保留配置毛流的出货上限。
type stationBankRow struct {
	// row 绑定已拆分的机器数和配方槽。
	row *transportRow
	// input 与 output 保留本行的规范份额和真实路线身份。
	input, output *transportRoute
	// maximum 是本行所有机器的配置满负荷净出货上界。
	maximum materialRate
}

// stationBanksEligible 职责：在规范输入上过滤有明确适用范围的短候选；使用：枚举及单规格校验；边界：实际可建性仍交最终规则。
func stationBanksEligible(input *PreparedInput) bool {
	req := input.request
	if input.policy.separateBelts || !stationCellSurfaceAvailable(input) || len(req.productions) != 1 || len(input.graph.Edges) != 2 ||
		req.Setting.UseMixed || req.Setting.EnableIntermediateBuffer || req.Setting.EnableFlowMonitor {
		return false
	}
	p := req.productions[0]
	recipe, err := datasetRecipeForProduction(input.dataset, p)
	if err != nil || (p.MachineType != 1 && p.MachineType != 2) || !densePairRecipe(p, recipe) || !densePairPortsSupported(p, recipe, req.Setting) || p.Capacity == nil {
		return false
	}
	counts, err := layoutLineCounts(p, recipe, req.Setting, densityStandard)
	if err != nil || len(counts) < 2 || len(counts) > 4 {
		return false
	}
	fullOutput := p.facts.ConfiguredGrossOutputs[recipe.Results[0]]
	if !exact.IsPositive(fullOutput) || p.MachineCount <= 0 {
		return false
	}
	rows := make([]stationBankRow, len(counts))
	for i, count := range counts {
		rows[i].maximum = exact.MustQuo(exact.Mul(fullOutput, exact.Int(int64(count))), exact.Int(int64(p.MachineCount)))
	}
	capacity, err := transport.BeltCapacityRat(req.Setting.BeltLv)
	return err == nil && len(pairStationBanks(rows, capacity)) <= 2
}

// pairStationBanks 职责：用最大组和最小组优先配对；使用：单塔支持的两个相对面；边界：每组至多两排，超容量保留独立输出。
func pairStationBanks(rows []stationBankRow, capacity materialRate) [][]stationBankRow {
	ordered := append([]stationBankRow(nil), rows...)
	sort.SliceStable(ordered, func(i, j int) bool { return exact.Cmp(ordered[i].maximum, ordered[j].maximum) > 0 })
	var banks [][]stationBankRow
	for len(ordered) > 0 {
		first, last := ordered[0], len(ordered)-1
		bank := []stationBankRow{first}
		if last > 0 && exact.Cmp(exact.Add(first.maximum, ordered[last].maximum), capacity) <= 0 {
			bank = append(bank, ordered[last])
			ordered = ordered[:last]
		}
		banks = append(banks, bank)
		ordered = ordered[1:]
	}
	return banks
}

// assembleStationBanks 职责：挂接专用普通塔几何并保留公共黑盒终检；使用：单候选装配入口；边界：失败由既有候选接续。
func (b *builder) assembleStationBanks(ctx context.Context, input *PreparedInput, config contract.StationConfig, stacked bool) error {
	if stacked && !stationBankStackInputsEligible(input) || !stacked && !stationBanksEligible(input) {
		return &blueprint.Error{Code: "GEN_E_PORT_UNVERIFIED", Message: "当前请求不具备单塔独立容量组资格"}
	}
	policy := *b.policy
	policy.groundRowGeometry = true
	policy.records = recordStationBlackbox
	policy.logistics = logisticsFinalization{validateConnectedRoutes: true, validateSelfSprays: true, validateEdgeConservation: true}
	b.policy = &policy
	b.denseSpatial = true // 独立带可直达真实塔带头，碰撞规则仍按普通密度选择。
	b.directBoundaryUnits = func(ctx context.Context, rows []*transportRow) ([]denseSpatialUnit, error) {
		return b.buildStationBanks(ctx, rows, config, stacked)
	}
	var rows []*transportRow
	var err error
	if stacked {
		rows, err = b.planStationBankTransport(input)
	} else {
		rows, err = b.planTransportRows(ctx, input.request, input.dataset)
	}
	if err != nil {
		return err
	}
	units, err := b.directBoundaryUnits(ctx, rows)
	if err != nil {
		return err
	}
	return b.placeStationCellOnSurface(ctx, input, units)
}

// buildStationBanks 职责：把已有分行和规范份额装成一个固定塔块；使用：普通单工序直连接驳；边界：不改变任何份额或机器数。
func (b *builder) buildStationBanks(ctx context.Context, rows []*transportRow, config contract.StationConfig, stacked bool) ([]denseSpatialUnit, error) {
	capacity := b.logistics.beltCapacity
	if len(rows) == 0 || !stacked && len(rows) < 2 || len(rows) > 4 || len(b.transportRoutes) != 2*len(rows) {
		return nil, &blueprint.Error{Code: "GEN_E_PORT_UNVERIFIED", Message: "固定塔容量组仅接受每排独立的一进一出份额"}
	}
	inputItem, outputItem := rows[0].recipe.Items[0], rows[0].recipe.Results[0]
	inputs := make(map[*transportRow]*transportRoute, len(rows))
	for _, route := range b.transportRoutes {
		if route.from == nil && route.to != nil && route.edge.ItemID == inputItem && route.inputRole == recipeInputRole {
			if inputs[route.to] != nil {
				return nil, &blueprint.Error{Code: "GEN_E_PORT_UNVERIFIED", Message: "固定塔容量组不能合并独立输入份额"}
			}
			inputs[route.to] = route
		}
	}
	groups := make([]stationBankRow, 0, len(rows))
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		in := inputs[row]
		fullInput := exact.MustQuo(exact.Mul(row.info.facts.ConfiguredGrossInputs[inputItem], exact.Int(int64(row.count))), exact.Int(int64(row.info.MachineCount)))
		if in == nil || !exact.IsPositive(in.rate) || !exact.IsPositive(fullInput) || exact.Cmp(in.rate, fullInput) > 0 || !stacked && exact.Cmp(fullInput, capacity) > 0 || len(row.outputs) != 1 || row.outputs[0].edge.ItemID != outputItem {
			return nil, &blueprint.Error{Code: "GEN_E_PORT_CAPACITY", Message: "单个容量组没有独立且覆盖满负荷的物流塔进出"}
		}
		out := row.outputs[0]
		maximum, err := b.stationOutputMaximum(out)
		if err != nil {
			return nil, err
		}
		groups = append(groups, stationBankRow{row, in, out, maximum})
	}
	banks := pairStationBanks(groups, capacity)
	if len(banks) > 2 {
		return nil, &blueprint.Error{Code: "GEN_I_DENSITY_EQUIVALENT", Message: "独立出口多于两面，保留通用塔候选"}
	}
	facts, err := loadAssemblyFacts()
	if err != nil {
		return nil, err
	}
	conf := facts.geometry[rows[0].info.MachineType]
	b.owner = -1
	tower := b.createStation(vector{}, []stationItem{{id: inputItem}, {id: outputItem, provide: true}}, config)
	for slot := 0; slot < 12; slot++ {
		tower.record.Parameters[192+slot*4], tower.record.Parameters[193+slot*4] = 0, 0
	}
	if stacked {
		tower.record.Parameters[328] = int32(b.setting.StationInputPilerLevel)
	}
	for i, bank := range banks {
		if err := b.buildStationBank(bank, tower, conf, i*2, stacked); err != nil {
			return nil, err
		}
	}
	return []denseSpatialUnit{{entities: b.all}}, nil
}

// buildStationBank 职责：装一侧同料生产排及其向塔的短接；使用：单侧一排或共用中间出货带的两排；边界：北侧、南侧原料永远物理分离。
func (b *builder) buildStationBank(bank []stationBankRow, tower *placed, conf geometry, turns int, stacked bool) error {
	begin := len(b.all)
	row := bank[0].row
	pitch := machineSpacing(row.info.MachineType, conf, b.setting.extraSpace(row.info.MachineType))
	outer := denseStationOuter(vector{}, 10)
	step := b.standardTrackStep()
	track := func(y float64, slots []int, counts []int) ([]*placed, []*placed) {
		end := 1
		for side, count := range counts {
			end = max(end, (count-1)*int(pitch)+int(conf.Start)+slots[side])
		}
		anchors := make([]bool, end+1)
		for side, count := range counts {
			for i := 0; i < count; i++ {
				anchors[i*int(pitch)+int(conf.Start)+slots[side]] = true
			}
		}
		path, lookup := b.standardTrackNodes(anchors, y, step)
		shift(path, outer.x, 0, 0)
		return path, lookup
	}
	outputSlots, counts := []int{0}, []int{row.count}
	if len(bank) == 2 {
		outputSlots, counts = append(outputSlots, 2), append(counts, bank[1].row.count)
	}
	b.owner = -1
	product, productAnchors := track(0, outputSlots, counts)
	reverse(product)
	for side, group := range bank {
		r := group.row
		north := side == 1
		machineY, feedY, slot := -(conf.Top + 1), -(conf.Top + conf.Bottom + 2), 9
		if north {
			machineY, feedY, slot = conf.Bottom+1, conf.Bottom+conf.Top+2, 11
		}
		feed, feedAnchors := track(feedY, []int{1}, []int{r.count})
		machineStart := len(b.all)
		b.owner = r.owner
		l := &line{recipe: r.recipe, info: r.info, inputs: [][]*placed{feed}, outputs: [][]*placed{product}, output: product}
		for i := 0; i < r.count; i++ {
			machine := b.make(r.info.MachineID, outer.x+math.Floor(conf.Left+conf.Start)+float64(i)*pitch, machineY, 0)
			if len(bank) == 2 {
				machine.densityPattern = "paired-rows"
			} else if r.count == 1 {
				machine.densityPattern = "single-machine"
			} else {
				machine.densityPattern = "single-row"
			}
			machine.record.RecipeID, machine.record.Yaw, machine.record.Yaw2 = int16(r.info.RecipeID), conf.Yaw, conf.Yaw
			machine.record.InputToSlot = 0
			machine.record.Parameters = []int32{int32(max(0, r.info.ProductionMode))}
			l.machines = append(l.machines, machine)
			if err := b.buildMachineInserterPort(machine, feedAnchors, machineInserterPort{top: north, reach: 1, slots: []int{1}}, conf, i, pitch, 0, false, 0); err != nil {
				return err
			}
			if err := b.buildMachineInserterPort(machine, productAnchors, machineInserterPort{top: !north, reach: 1, slots: []int{outputSlots[side]}}, conf, i, pitch, 0, true, 0); err != nil {
				return err
			}
		}
		l.all = append([]*placed(nil), b.all[machineStart:]...)
		if err := validateLineMachineInserters(l, b.setting); err != nil {
			return err
		}
		r.line, r.inputs[r.recipe.Items[0]] = l, feed[0]
		b.machineLines = append(b.machineLines, l)
		b.owner = -1
		slotOuter := denseStationOuter(vector{}, slot)
		points := manhattan(slotOuter, feed[0].a, false)
		lead := b.byPath(points[:len(points)-1])
		connect(lead[len(lead)-1], feed[0])
		group.input.start, group.input.end, group.input.boundary = lead[0], feed[0], tower
		group.input.path = append(lead, feed[0])
		group.input.sharedPath = append([]*placed(nil), feed[1:]...)
		group.input.start.record.Parameters = []int32{int32(group.input.edge.ItemID), beltRateLabel(group.input.rate)}
	}
	rotatePlacedQuarter(b.all[begin:], turns)
	b.owner = -1
	for side, group := range bank {
		slot := []int{9, 11}[side]
		port := (slot + turns*3) % 12
		stock := 0
		for i := range 5 {
			if tower.record.Parameters[i*6] == int32(group.input.edge.ItemID) && tower.record.Parameters[i*6+1] == 2 {
				stock = i + 1
				break
			}
		}
		if stock == 0 {
			return &blueprint.Error{Code: "GEN_E_STATION_PORT", Message: "独立进料带缺少真实塔需求库存槽"}
		}
		b.connectStationRadialPort(tower, group.input.start, port, group.input.edge.ItemID, group.row.owner, group.input.rate, stock)
		if stacked {
			if err := b.bindStationStackInput(tower, port, group.input); err != nil {
				return err
			}
		}
	}
	var planned, maximum materialRate
	shared := &denseStationOutputGroup{item: bank[0].output.edge.ItemID, head: product[0], tower: tower, sources: map[*transportRow]bool{}}
	for _, group := range bank {
		route := group.output
		route.start, route.end, route.boundary = product[0], product[0], tower
		route.path, route.sharedPath = []*placed{product[0]}, append([]*placed(nil), product[1:]...)
		planned = exact.Add(planned, route.rate)
		maximum = exact.Add(maximum, group.maximum)
		shared.members = append(shared.members, route)
		shared.sources[group.row] = true
	}
	if len(bank) > 1 {
		if b.denseStationOutputs == nil {
			b.denseStationOutputs = &denseStationOutputPlan{byRoute: map[*transportRoute]*denseStationOutputGroup{}}
		}
		shared.planned, shared.maximum = planned, maximum
		b.denseStationOutputs.groups = append(b.denseStationOutputs.groups, shared)
		for _, route := range shared.members {
			b.denseStationOutputs.byRoute[route] = shared
		}
	}
	product[0].record.Parameters = []int32{int32(shared.item), beltRateLabel(planned)}
	b.connectStationRadialPort(tower, product[0], (10+turns*3)%12, shared.item, row.owner, planned, 0)
	return nil
}

// connectStationRadialPort 通过既有径向偏移连接真实塔槽。库存为 0 时入塔，否则从指定的一基库存槽供料。
func (b *builder) connectStationRadialPort(tower, head *placed, slot, item, owner int, rate materialRate, stock int) {
	output := stock == 0
	path := b.byPath(denseStationInner(tower.a, slot))
	tail := path[len(path)-1]
	tail.record.Parameters = []int32{int32(item), 0}
	base := 192 + 4*slot
	if output {
		connect(head, path[0])
		tail.output, tail.record.OutputToSlot = tower, int8(slot)
		tower.record.Parameters[base] = 2
	} else {
		reverse(path)
		connect(path[0], head)
		tail.input, tail.record.InputFromSlot = tower, int8(slot)
		tower.record.Parameters[base], tower.record.Parameters[base+1] = 1, int32(stock)
	}
	b.stationLinks = append(b.stationLinks, stationTransportLink{tower: tower, belt: tail, head: head, slot: slot, path: path, item: item, output: output, owner: owner, rate: rate})
}
