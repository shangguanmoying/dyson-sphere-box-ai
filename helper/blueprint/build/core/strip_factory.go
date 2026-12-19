package build

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/utils/exact"
)

const stripFactoryKind = "production-stations-crystal-strips"

func stripFactoryError(format string, args ...any) error {
	return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "晶体共轨工厂：" + fmt.Sprintf(format, args...)}
}

// stripDenseCenter 标识已经适配刚体迁移的原生赤道中心分支。
func stripDenseCenter(layout *SurfaceLayout) bool {
	if layout == nil || layout.Mode != "explicitTropic" || layout.GridSegment != defaultSurfaceGridSegment || layout.polarRoot {
		return false
	}
	selection, ok := densityLatitudeSelectionFor(layout.LatitudeZone)
	return ok && selection.tier == 1 && selection.position == "center"
}

func planStripFactory(input *PreparedInput) (stripCasimirPlan, int, bool) {
	p := stripCasimirPlan{-1, -1, -1, -1}
	r := input.request
	s := r.Setting
	if r.Density != densityStandard && (r.Density != densityDense || !stripDenseCenter(r.SurfaceLayout)) {
		return p, 0, false
	}
	if r.Mode != 4 || !stationGroundModuleZone(input) || s.UseMixed || s.EnableFlowMonitor || s.EnableIntermediateBuffer ||
		!s.NeedCoaterNet || s.BeltLv != 3 || s.InserterLv != 4 || s.StationInputPilerLevel > 1 || s.SmelterOtherSpace != 0 || s.WorkbenchOtherSpace != 0 ||
		len(r.Plan.Targets) != 1 || len(r.productions) != 4 || len(r.Plan.Leftovers) != 0 || r.Plan.Targets[0].ItemID != 1126 {
		return p, 0, false
	}
	n := r.Plan.MachineCount / 36
	if n < 2 || n%2 != 0 || n > 20 || r.Plan.MachineCount != 36*n || !exact.Equal(targetAmount(r.Plan.Targets[0]), exact.Mul(exact.Int(225), exact.Int(int64(n)))) {
		return p, 0, false
	}
	for i, stage := range r.productions {
		if stage.Capacity == nil || stage.IncreasePoints != 4 || productionSprayItem(stage) != 1143 || !exact.Equal(stage.facts.ExactMachineCount, exact.Int(int64(stage.MachineCount))) {
			return p, 0, false
		}
		rowLimit := s.productionRowLimit(stage.MachineType)
		switch stage.RecipeID {
		case 65:
			if stage.MachineID != 2302 || stage.MachineCount != 9*n || rowLimit < 3 {
				return p, 0, false
			}
			p.smelt = i
		case 32:
			if stage.MachineID != 2309 || stage.MachineCount != 3*n || rowLimit < 3 {
				return p, 0, false
			}
			p.chemical = i
		case 26:
			if stage.MachineID != 2303 || stage.MachineCount != 8*n || rowLimit < 8 {
				return p, 0, false
			}
			p.crystal = i
		case 28:
			if stage.MachineID != 2303 || stage.MachineCount != 16*n || rowLimit < 8 {
				return p, 0, false
			}
			p.casimir = i
		default:
			return p, 0, false
		}
	}
	if p.smelt < 0 || p.chemical < 0 || p.crystal < 0 || p.casimir < 0 || len(priorityFactoryPlan(input)) != 1 {
		return p, 0, false
	}
	return p, n, true
}

type stripWire struct {
	from, to stripPort
	rate     materialRate
}
type stripCell struct {
	body     []*placed
	external []stripPort
	internal []stripWire
}

// 这组相位在真实钛晶石工艺块中为氢门、喷点和独立塔口保留接驳位置。
const stripTerminalVerticalGap = 1.25
const stripTitaniumPortOffset = 2.75

func stripMatch(ports []stripPort, item int, input bool) []stripPort {
	var found []stripPort
	for _, p := range ports {
		if p.item == item && p.input == input {
			found = append(found, p)
		}
	}
	return found
}

func stripUnitBox(u stripUnit) (vector, vector) { return bounds(u.entities) }

func stripUnitContour(b *builder, ctx context.Context, u stripUnit) (packingContour, error) {
	ports := make([]denseStreetPort, 0, len(u.ports))
	for _, p := range u.ports {
		ports = append(ports, denseStreetPort{item: p.item, input: p.input, head: p.tip, inner: p.inner})
	}
	return b.denseSpatialContour(ctx, denseSpatialUnit{entities: u.entities, ports: ports}, 0)
}

// buildStripPriority 将化工联产氢接到明确的优先口。另一个输入带专门接星际塔的新氢。
func (b *builder) buildStripPriority(owner int, local, demand materialRate) (stripUnit, error) {
	first := len(b.all)
	b.owner = owner
	g := b.recycleGate(0, 0, 3, 1120)
	g.record.Yaw, g.record.Yaw2 = 0, 0
	ports := make([]stripPort, 0, 3)
	for _, slot := range []struct {
		s    int8
		in   bool
		rate materialRate
	}{{3, true, local}, {2, true, exact.Sub(demand, local)}, {1, false, demand}} {
		if !exact.IsPositive(slot.rate) || exact.Cmp(slot.rate, b.logistics.beltCapacity) > 0 {
			return stripUnit{}, stripFactoryError("氢优先门的单件份额超出带宽")
		}
		nodes, err := b.buildRecyclePort(g, slot.s, slot.in)
		if err != nil {
			return stripUnit{}, err
		}
		if len(nodes) < 2 {
			return stripUnit{}, stripFactoryError("氢优先门没有实际短接带")
		}
		a, c := nodes[0], nodes[1]
		if !slot.in {
			a, c = nodes[len(nodes)-1], nodes[len(nodes)-2]
		}
		ports = append(ports, stripPort{owner: owner, item: 1120, input: slot.in, rate: slot.rate, tip: a, inner: c})
	}
	return stripUnit{slices.Clone(b.all[first:]), ports}, nil
}

func stripDistance(a, b vector) float64 {
	x, y := math.Abs(a.x-b.x), math.Abs(a.y-b.y)
	return math.Max(x, y) + .55*math.Min(x, y) + 1.5*math.Abs(a.z-b.z)
}

// makeStripCell 对齐真实钛块出口与钛晶石入口。相邻氢门从两组现有产线的空位里选择。
func (b *builder) makeStripCell(ctx context.Context, input *PreparedInput, plan stripCasimirPlan) (stripCell, error) {
	var out stripCell
	first := len(b.all)
	firstSourceLine := len(b.machineLines)
	s, err := b.buildStripSources(ctx, input, plan)
	if err != nil {
		return out, err
	}
	t, err := b.buildStripTerminal(ctx, input, plan)
	if err != nil {
		return out, err
	}
	if input.request.Density == densityDense {
		markStripDenseRows(b.machineLines[firstSourceLine:], t.entities, plan)
	}
	srcTi, dstTi := stripMatch(s.ports, 1106, false), stripMatch(t.ports, 1106, true)
	srcG, dstG := stripMatch(s.ports, 1123, false), stripMatch(t.ports, 1123, true)
	localH, rawH := stripMatch(s.ports, 1120, false), stripMatch(t.ports, 1120, true)
	if len(srcTi) != 1 || len(dstTi) != 1 || len(srcG) != 1 || len(dstG) != 1 || len(localH) != 1 || len(rawH) < 2 {
		return out, stripFactoryError("块内独占的原料接口不完整")
	}
	rotatePlacedQuarter(s.entities, 2)
	sl, _ := stripUnitBox(s)
	_, th := stripUnitBox(t)
	shift(s.entities, stripTitaniumPortOffset+dstTi[0].tip.a.x-srcTi[0].tip.a.x, th.y+stripTerminalVerticalGap-sl.y, 0)
	priority := rawH[0]
	for _, h := range rawH {
		if h.localFirst {
			priority = h
			break
		}
	}
	g, err := b.buildStripPriority(plan.casimir, localH[0].rate, priority.rate)
	if err != nil {
		return out, err
	}
	rotatePlacedQuarter(g.entities, 1)
	pi := &packingIndex{dense: b.policy.density == densityDense}
	for _, u := range []stripUnit{s, t} {
		c, e := stripUnitContour(b, ctx, u)
		if e != nil {
			return out, e
		}
		pi.register(c, 0, 0)
	}
	cg, err := stripUnitContour(b, ctx, g)
	if err != nil {
		return out, err
	}
	near := vector{x: (localH[0].tip.a.x + priority.tip.a.x) / 2, y: (localH[0].tip.a.y + priority.tip.a.y) / 2}
	type gatePose struct {
		at    vector
		score float64
	}
	var poses []gatePose
	for dy := -10; dy <= 10; dy++ {
		for dx := -10; dx <= 10; dx++ {
			x := math.Round(near.x) + float64(dx)
			y := math.Round(near.y) + float64(dy)
			d1 := stripForward(g.ports[0].tip.a, stripPortExit(g.ports[0]), 1.3, 0)
			d1.x += x
			d1.y += y
			d2 := stripForward(g.ports[2].tip.a, stripPortExit(g.ports[2]), 1.3, 0)
			d2.x += x
			d2.y += y
			p1 := stripForward(localH[0].tip.a, stripPortExit(localH[0]), 1.3, 0)
			p2 := stripForward(priority.tip.a, stripPortExit(priority), 1.3, 0)
			cost := stripDistance(d1, p1) + stripDistance(d2, p2)
			poses = append(poses, gatePose{vector{x, y, 0}, cost})
		}
	}
	sort.SliceStable(poses, func(i, j int) bool { return poses[i].score < poses[j].score })
	var gateCenter vector
	found := false
	for _, pose := range poses {
		if pi.fits(ctx, cg, pose.at.x, pose.at.y) {
			gateCenter = pose.at
			found = true
			break
		}
	}
	if !found {
		return out, stripFactoryError("真实产线之间没有可接线的优先门位置")
	}
	shift(g.entities, gateCenter.x, gateCenter.y, 0)
	out.internal = []stripWire{{srcTi[0], dstTi[0], srcTi[0].rate}, {srcG[0], dstG[0], srcG[0].rate}, {localH[0], g.ports[0], localH[0].rate}, {g.ports[2], priority, priority.rate}}
	for _, u := range []stripUnit{s, t} {
		for _, p := range u.ports {
			external := p.input && (p.item == 1004 || p.item == 1011 || p.item == 1117 || p.item == 1143 || p.item == 1120 && p.tip != priority.tip) || !p.input && p.item == 1126
			if external {
				out.external = append(out.external, p)
			}
		}
	}
	out.external = append(out.external, g.ports[1])
	out.body = slices.Clone(b.all[first:])
	return out, nil
}

// markStripDenseRows 按共享实轨上的相向或交错机列登记密铺报告。
func markStripDenseRows(source []*line, terminal []*placed, plan stripCasimirPlan) {
	for _, machine := range terminal {
		if machine.record.RecipeID <= 0 {
			continue
		}
		machine.densityPattern = "single-row"
		if machine.owner == plan.casimir {
			machine.densityPattern = "paired-rows"
		}
	}
	for _, row := range source {
		columns := make(map[float64]int, len(row.machines))
		for _, machine := range row.machines {
			columns[machine.a.x]++
		}
		for _, machine := range row.machines {
			machine.densityPattern = "single-row"
			if machine.owner == plan.smelt && columns[machine.a.x] == 2 {
				machine.densityPattern = "paired-rows"
			}
		}
		if len(row.machines) >= 2 && row.machines[0].owner == plan.chemical {
			first, second := row.machines[0], row.machines[1]
			// 短轴双排的首对在两个轴上均有位移，余座仍登记为单排。
			if math.Abs(first.a.x-second.a.x) > 1e-6 && math.Abs(first.a.y-second.a.y) > 1e-6 {
				first.densityPattern, second.densityPattern = "paired-rows", "paired-rows"
			}
		}
	}
}

// placeStripCells 对置两块的进出料端，将第二组纵向错开两格供两塔接线。
func placeStripCells(cells []stripCell) {
	step := 0.
	for _, cell := range cells {
		lo, hi := bounds(cell.body)
		step = max(step, math.Ceil(hi.x-lo.x+2))
	}
	for i, c := range cells {
		if i == 0 {
			rotatePlacedQuarter(c.body, 2)
		}
		lo, _ := bounds(c.body)
		shift(c.body, float64(i)*step-lo.x, -float64(i)*2-lo.y, 0)
	}
}

func (b *builder) stripPrototype(ctx context.Context, input *PreparedInput, plan stripCasimirPlan) (*builder, stripCell, error) {
	local, err := input.newAssembly(ctx, nil)
	if err != nil {
		return nil, stripCell{}, err
	}
	local.policy = b.policy
	local.denseSpatial = true
	prototype, err := local.makeStripCell(ctx, input, plan)
	if err != nil {
		return local, prototype, err
	}
	if err = local.routeStripLinks(ctx, prototype.internal); err != nil {
		return local, prototype, fmt.Errorf("块内接驳：%w", err)
	}
	prototype.body = slices.Clone(local.all)
	prototype.internal = nil
	return local, prototype, nil
}

func (b *builder) buildStripFactory(ctx context.Context, input *PreparedInput, plan stripCasimirPlan, n int, config contract.StationConfig) error {
	if n > 2 {
		prototype, err := input.newAssembly(ctx, nil)
		if err != nil {
			return err
		}
		prototype.policy = b.policy
		prototype.denseSpatial = true
		prototype.warperStock = b.warperStock
		prototype.connectedGlobalPower = b.connectedGlobalPower
		if err = prototype.buildStripFactory(ctx, input, plan, 2, config); err != nil {
			return err
		}
		return b.packStripGroups(ctx, prototype, n/2)
	}
	first, prototype, err := b.stripPrototype(ctx, input, plan)
	if err != nil {
		return err
	}
	cells := make([]stripCell, n)
	for i := range cells {
		if err := ctx.Err(); err != nil {
			return err
		}
		proto, local := prototype, first
		c := newFinalizationCloner()
		cell := stripCell{body: clonePlacedSlice(c, proto.body), external: slices.Clone(proto.external)}
		for j := range cell.external {
			p := &cell.external[j]
			p.tip = copyFinalizationPointer(c, p.tip, c.buildPlaced)
			p.inner = copyFinalizationPointer(c, p.inner, c.buildPlaced)
		}
		for _, l := range local.machineLines {
			b.machineLines = append(b.machineLines, copyFinalizationPointer(c, l, c.buildLine))
		}
		cells[i] = cell
		b.all = append(b.all, cell.body...)
	}
	placeStripCells(cells)
	external, err := b.placeStripTowers(ctx, cells, config)
	if err != nil {
		return err
	}
	// 联合选择靠近已落位设施的塔位，并预留短接带绕行空间。最终球面补电另行复查。
	const powerMargin = .8
	low, high := bounds(b.all)
	limit := connectedPowerBounds{
		minimum: vector{x: low.x - powerMargin, y: low.y - powerMargin},
		maximum: vector{x: high.x + powerMargin, y: high.y + powerMargin},
	}
	if err = b.completeConnectedPowerWithin(ctx, &limit); err != nil {
		return err
	}
	return b.routeStripLinks(ctx, external)
}

func (b *builder) assembleStripFactory(ctx context.Context, input *PreparedInput, config contract.StationConfig) error {
	plan, n, ok := planStripFactory(input)
	if !ok || config.StationID != 2104 {
		return stripFactoryError("设备、量化工况或单件塔口不符合共轨块")
	}
	policy := *b.policy
	policy.stripCasimir = true
	policy.groundRowGeometry = true
	policy.records = recordStation
	policy.logistics = logisticsFinalization{preserveStationLanes: true}
	b.policy = &policy
	b.connectedGlobalPower = true
	b.denseSpatial = true
	buildCtx := ctx
	if policy.density == densityDense {
		// 闭合组按普通带段净空装配，再按请求的密铺规则校验最终记录。
		strict := policy
		strict.density = densityStandard
		b.policy = &strict
		buildCtx = context.WithValue(ctx, denseCollisionKey{}, false)
	}
	err := b.buildStripFactory(buildCtx, input, plan, n, config)
	b.policy = &policy
	if err != nil {
		return err
	}
	rotatePlacedQuarter(b.all, 1)
	b.zones = planZones(input.request.Plan)
	return b.completeConnectedPower(ctx)
}
