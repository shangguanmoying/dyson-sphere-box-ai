package build

// 文件职责是把真实六化工、十八炉和四排下游组成一座可独立收发的板。
// 用于普通与超密整厂候选，既有单件产线和最终证据规则继续竞争。

import (
	"context"
	"math"

	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/utils/exact"
)

// stripBoardFactoryKind 区分双工艺板和旧的双源块候选。
const stripBoardFactoryKind = "production-stations-crystal-board"

// stripBoardWeaveKind 在同一公开搜索内比较实物塔槽及缩缝板。
const stripBoardWeaveKind = "production-stations-crystal-board-weave"

// stripBoardContextKey 在同一试排内启用真实分流器短接净空及细粒补电。
type stripBoardContextKey struct{}

// usesStripBoard 判断本次路由、供电是否属于闭合板试排。
func usesStripBoard(ctx context.Context) bool {
	active, _ := ctx.Value(stripBoardContextKey{}).(bool)
	return active
}

// stripClosedBoard 保存生成出的各段真实体及其规范物料短接。
type stripClosedBoard struct {
	terminal, chemical, smelter stripUnit
	gates                       [2]stripUnit
	links                       []stripWire
	external                    []stripPort
}

// planStripBoardFactory 保留旧工艺规划的真实毛流条件，并独立核对该板的物理排长。
func planStripBoardFactory(input *PreparedInput) (stripCasimirPlan, int, bool) {
	plan, rows, ok := planStripFactory(input)
	if !ok || !stripDenseCenter(input.request.SurfaceLayout) {
		return plan, 0, false
	}
	ps, setting := input.request.productions, input.request.Setting
	for _, row := range []struct{ owner, seats int }{
		{plan.smelt, stripFurnaceRowCount},
		{plan.chemical, stripChemicalSixCount / 2},
		{plan.crystal, 4 + 8},
		{plan.casimir, 4 + 8},
	} {
		if setting.productionRowLimit(ps[row.owner].MachineType) < row.seats {
			return plan, 0, false
		}
	}
	return plan, rows, true
}

// assembleStripBoardFactory 只对机器数、配方、单件带与赤道网格一致的请求启用闭合板。
func (b *builder) assembleStripBoardFactory(ctx context.Context, input *PreparedInput, config contract.StationConfig, weave bool) error {
	plan, rows, ok := planStripBoardFactory(input)
	if !ok || config.StationID != 2104 {
		return stripFactoryError("请求缺少可验证的双工艺板、单件星际塔或赤道坐标")
	}
	policy := *b.policy
	policy.stripCasimir, policy.groundRowGeometry = true, true
	policy.records = recordStation
	policy.logistics = logisticsFinalization{preserveStationLanes: true}
	b.policy, b.connectedGlobalPower, b.denseSpatial = &policy, true, true
	ctx = context.WithValue(ctx, stripBoardContextKey{}, true)
	work := context.WithValue(ctx, denseCollisionKey{}, false)
	prototype, err := input.newAssembly(work, nil)
	if err != nil {
		return err
	}
	strict := policy
	strict.density = densityStandard
	prototype.policy = &strict
	prototype.warperStock, prototype.connectedGlobalPower, prototype.denseSpatial = b.warperStock, true, true
	board, err := prototype.makeClosedStripBoard(work, input, plan)
	if err != nil {
		return err
	}
	if err := prototype.closeStripBoard(work, board, config, weave); err != nil {
		return err
	}
	// 复制的是闭合实物，装箱移动只改变刚体位姿。
	b.policy = &strict
	packed := false
	if weave {
		lo, hi := bounds(prototype.all)
		span := min(hi.x-lo.x, hi.y-lo.y)
		cross := max(hi.x-lo.x, hi.y-lo.y)
		length := span + math.Ceil(span)*float64(rows/2-1)
		ceiling := (int(math.Ceil(length)) + 1) * (int(math.Ceil(cross)) + 1)
		packed, err = b.packTighterStripField(work, prototype, rows/2, ceiling)
	}
	if !packed && err == nil {
		err = b.packStripGroups(work, prototype, rows/2)
	}
	b.policy = &policy
	if err != nil {
		return err
	}
	rotatePlacedQuarter(b.all, 1)
	b.zones = planZones(input.request.Plan)
	return b.completeConnectedPower(ctx)
}

// makeClosedStripBoard 从生产图的原型及毛流生成各工序的真实端点。
func (b *builder) makeClosedStripBoard(ctx context.Context, input *PreparedInput, plan stripCasimirPlan) (stripClosedBoard, error) {
	var board stripClosedBoard
	terminal, err := b.buildStripTerminalPair(ctx, input, plan)
	if err != nil {
		return board, err
	}
	chemical, err := b.buildStripChemicalSix(ctx, input, plan)
	if err != nil {
		return board, err
	}
	smelter, err := b.buildStripFurnaceEighteen(ctx, input, plan)
	if err != nil {
		return board, err
	}
	board.terminal, board.chemical, board.smelter = terminal, chemical, smelter
	tiIn, tiOut := stripMatch(terminal.ports, 1106, true), stripMatch(smelter.ports, 1106, false)
	grIn, grOut := stripMatch(terminal.ports, 1123, true), stripMatch(chemical.ports, 1123, false)
	hOut := stripMatch(chemical.ports, 1120, false)
	var mixed []stripPort
	for _, p := range terminal.ports {
		if p.item == 1120 && p.input && p.localFirst {
			mixed = append(mixed, p)
		} else if p.item == 1117 || p.item == 1143 || p.item == 1126 || p.item == 1120 {
			board.external = append(board.external, p)
		}
	}
	for _, ports := range [][]stripPort{tiIn, tiOut, grIn, grOut, hOut, mixed} {
		if len(ports) != 2 {
			return board, stripFactoryError("双工艺板缺少一组实际进出料轨")
		}
	}
	for _, unit := range []stripUnit{chemical, smelter} {
		for _, p := range unit.ports {
			if p.input {
				board.external = append(board.external, p)
			}
		}
	}
	for i := range board.gates {
		gate, err := b.buildStripPriority(plan.casimir, hOut[i].rate, mixed[i].rate)
		if err != nil {
			return board, err
		}
		board.gates[i] = gate
		board.links = append(board.links,
			stripWire{tiOut[i], tiIn[i], tiOut[i].rate}, stripWire{grOut[i], grIn[i], grOut[i].rate},
			stripWire{hOut[i], gate.ports[0], hOut[i].rate}, stripWire{gate.ports[2], mixed[i], mixed[i].rate})
		board.external = append(board.external, gate.ports[1])
	}
	seen := map[*placed]bool{}
	for _, edge := range board.links {
		if edge.from.input || !edge.to.input || edge.from.item != edge.to.item ||
			!exact.Equal(edge.rate, edge.to.rate) || seen[edge.from.tip] || seen[edge.to.tip] {
			return board, stripFactoryError("双工艺板的真实短接方向、份额或端口不守恒")
		}
		seen[edge.from.tip], seen[edge.to.tip] = true, true
	}
	return board, nil
}

// closeStripBoard 先落实体及真塔口，再预布电并走完整有向纯料带。
func (b *builder) closeStripBoard(ctx context.Context, board stripClosedBoard, config contract.StationConfig, weave bool) error {
	b.owner = -1
	var towers []stripTower
	for _, items := range [][]stationItem{
		{{id: 1120}, {id: 1117}, {id: 1004}, {id: 1143}},
		{{id: 1011}, {id: 1126, provide: true}, {id: 1120}, {id: 1143}},
	} {
		tower := b.createStation(vector{}, items, config)
		clear(tower.record.Parameters[192:240])
		tower.record.Parameters[328] = 1
		towers = append(towers, stripTower{tower, items})
	}
	if err := placeClosedStripBoard(board, towers, weave); err != nil {
		return err
	}
	// 在同一非负整数格相位预布电和走线，四分之一格半值不应依赖模块坐标的正负号。
	minimum, _ := bounds(b.all)
	shift(b.all, 1-math.Floor(minimum.x), 1-math.Floor(minimum.y), 0)
	if weave {
		lo, hi := bounds(b.all)
		const portApproach = 1.6
		const turnMargin = .15
		pitch := math.Ceil(hi.y-lo.y) + 1
		ctx = context.WithValue(ctx, stripFieldWindowKey{}, stripFieldWindow{
			Period: pitch, MinX: lo.x - portApproach, MaxX: math.Ceil(hi.x*2)/2 + 2,
			MinY: lo.y - turnMargin, MaxY: lo.y + pitch,
		})
		b.generationCtx = ctx
	}
	external, err := b.attachStripTowerPorts(board.external, towers)
	if err != nil {
		return err
	}
	lo, hi := bounds(b.all)
	const poleMargin = .8
	scope := connectedPowerBounds{
		minimum: vector{x: lo.x - poleMargin, y: lo.y - poleMargin},
		maximum: vector{x: hi.x + poleMargin, y: hi.y + poleMargin},
	}
	if err := b.completeConnectedPowerWithin(ctx, &scope); err != nil {
		return err
	}
	return b.routeStripLinks(ctx, append(board.links, external...))
}
