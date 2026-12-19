package build

import (
	"context"
	"fmt"
	"math"
	"sort"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

type compactProcessKey struct{}

func compactProcessActive(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	active, _ := ctx.Value(compactProcessKey{}).(bool)
	return active
}

// compactProcessCapacity 将原有单排机器上限按真实物理两排解释。
// 每种物料的配置单带容量仍由正式分组函数独立收紧。
func (b *builder) compactProcessCapacity(p productionLine, r quant.Recipe) ([]int, bool, error) {
	if !compactProcessActive(b.generationCtx) {
		return nil, false, nil
	}
	_, ok, err := b.compactProcessRack(p, r)
	if err != nil {
		return nil, false, err
	}
	_, furnace := b.compactSmelterTracks(p, r)
	if !ok && !furnace {
		return nil, false, nil
	}
	limit := b.setting.productionRowLimit(p.MachineType)
	if limit <= 0 {
		return nil, false, nil
	}
	counts, err := lineCountsWithinRows(p, r, b.setting, false, min(10000, 2*limit))
	return counts, true, err
}

// compactProcessRack 复用实际原型槽、短边节距及逐机分拣器运力证明。
// 选择依据来自相同模板的设备数和配方形状。
func (b *builder) compactProcessRack(p productionLine, r quant.Recipe) (shortRackPlan, bool, error) {
	if !compactProcessActive(b.generationCtx) || b.policy == nil || !b.policy.usesGroundRows() || b.policy.separateBelts ||
		b.policy.lineAssembly.branchSingleRow || b.setting.EnableIntermediateBuffer ||
		b.setting.EnableFlowMonitor || p.MachineCount < 12 {
		return shortRackPlan{}, false, nil
	}
	if p.MachineType != 2 {
		return shortRackPlan{}, false, nil
	}
	return b.ribbonCrystalRack(p, r)
}

func (b *builder) compactSmelterTracks(p productionLine, r quant.Recipe) (standardTrackPlan, bool) {
	if !compactProcessActive(b.generationCtx) || b.policy == nil || !b.policy.usesGroundRows() || b.policy.separateBelts ||
		b.policy.lineAssembly.branchSingleRow || b.setting.EnableIntermediateBuffer || b.setting.EnableFlowMonitor ||
		p.MachineType != 1 || p.MachineCount < 12 {
		return standardTrackPlan{}, false
	}
	return planStandardSharedInputs(p, r, b.setting, true, false)
}

// compactProcessRowCounts 按真实两排节距细分已经核销过单带毛负载的容量组。
// 生产者拆分和工序边随后仍使用正式分配器。
func (b *builder) compactProcessRowCounts(p productionLine, r quant.Recipe, counts []int, span float64) ([]int, bool, error) {
	rack, ok, err := b.compactProcessRack(p, r)
	if err != nil {
		return nil, false, err
	}
	pitch := rack.ribbonPitch
	if ok {
		pitch = max(pitch, 3.5)
	}
	if !ok {
		if _, shared := b.compactSmelterTracks(p, r); !shared {
			return nil, false, nil
		}
		facts, err := loadAssemblyFacts()
		if err != nil {
			return nil, false, err
		}
		pitch = machineSpacing(p.MachineType, facts.geometry[p.MachineType], b.setting.extraSpace(p.MachineType))
	}
	columns := max(1, int(math.Floor((span-.5)/pitch))+1)
	if limit := b.setting.productionRowLimit(p.MachineType); limit > 0 {
		columns = min(columns, limit)
	}
	result, err := splitCapacityGroups(counts, func(int) (int, error) { return 2 * columns, nil }, false)
	return result, true, err
}

// buildCompactProcessLine 装配标准运输行可直接使用的相向共轨模块。
func (b *builder) buildCompactProcessLine(p productionLine, r quant.Recipe, count, mode, lineIndex int, last bool) (*line, bool, error) {
	if count < 4 {
		return nil, false, nil
	}
	rack, shortAxis, err := b.compactProcessRack(p, r)
	if err != nil {
		return nil, false, err
	}
	tracks, furnace := b.compactSmelterTracks(p, r)
	if !shortAxis && !furnace {
		return nil, false, nil
	}
	facts, err := loadAssemblyFacts()
	if err != nil {
		return nil, false, err
	}
	conf := facts.geometry[p.MachineType]
	start := len(b.all)
	var l *line
	if shortAxis {
		l, err = b.buildShortMachineRack(p, r, count, rack)
	} else {
		l, err = b.buildStandardSharedTracks(p, r, count, conf, tracks)
	}
	if err != nil {
		return nil, true, err
	}
	l, err = b.finishMachineTracks(l, conf, mode, lineIndex, last, start)
	return l, true, err
}

// compactProcessMayDock 允许实物共有出货端与下游进料端短接。
// 原端口唯一性、碰撞和位姿证明仍由公共的生产行短接负责。
func (b *builder) compactProcessMayDock(ctx context.Context, route *transportRoute) bool {
	if !compactProcessActive(ctx) || route.from == nil || route.to == nil ||
		route.from.terminalShare != nil || route.to.terminalShare != nil || route.from.terminalTrunk != nil ||
		route.from.owner == route.to.owner || len(route.from.recipe.Results) != 1 || exact.Cmp(route.rate, exact.Int(300)) < 0 {
		return false
	}
	if street, _ := ctx.Value(hubStreetKey{}).(*hubStreetPlan); street != nil &&
		street.owners[route.from.owner] != street.owners[route.to.owner] {
		return false
	}
	return route.from.info.MachineCount >= 12 || route.to.info.MachineCount >= 12
}

// tryCompactProcessFold 为真实分数格带头试四向对置短接。
// 两组设备只整体旋转和平移，短带逐段进入与全厂路由相同的净空验证。
func (b *builder) tryCompactProcessFold(ctx context.Context, a, c denseSpatialUnit, route *transportRoute, previous *placed) (denseSpatialUnit, bool, error) {
	if !b.compactProcessMayDock(ctx, route) || previous == nil || route.start == nil || route.end == nil ||
		route.end.output == nil || route.start.output != nil || route.start.a.z != route.end.a.z ||
		len(route.path) == 0 || route.path[len(route.path)-1] != route.start {
		return a, false, nil
	}
	dir, outOK := consumptionHeading(previous.a, route.start.a)
	in, inOK := consumptionHeading(route.end.a, route.end.output.a)
	if !outOK || !inOK {
		return a, false, nil
	}
	aim := vector{x: -dir.x, y: -dir.y}
	turn := 0
	for turn < 4 && denseRotateVector(in, turn) != aim {
		turn++
	}
	if turn == 4 {
		return a, false, nil
	}
	local := &builder{all: c.entities}
	original := local.rememberNeighborPlacement([]denseSpatialUnit{c})
	rotatePlacedQuarter(c.entities, turn)
	turned := local.rememberNeighborPlacement([]denseSpatialUnit{c})
	fail := func(err error) (denseSpatialUnit, bool, error) {
		original.restore(local)
		return a, false, err
	}
	first, err := b.denseSpatialContour(ctx, a, 0)
	if err != nil {
		return fail(err)
	}
	second, err := b.denseSpatialContour(ctx, c, turn)
	if err != nil {
		return fail(err)
	}
	pack := &packingIndex{dense: b.policy.density == densityDense || b.policy.nodePacking}
	pack.register(first, 0, 0)
	al, ah := bounds(a.entities)
	cl, ch := bounds(c.entities)
	start, end := route.start.a, route.end.a
	type candidate struct{ dx, dy, score float64 }
	var candidates []candidate
	for _, shiftAlong := range []float64{0, -1, 1, -2, 2} {
		for _, gap := range []float64{.55, 1.05, 1.55, 2.05} {
			for side := range 2 {
				dx, dy := start.x-end.x+shiftAlong, ah.y-cl.y+gap
				if side == 1 {
					dy = al.y - ch.y - gap
				}
				if dir.x == 0 {
					dx, dy = ah.x-cl.x+gap, start.y-end.y+shiftAlong
					if side == 1 {
						dx = al.x - ch.x - gap
					}
				}
				x, y := end.x+dx, end.y+dy
				distance := math.Abs(x-start.x) + math.Abs(y-start.y)
				w := max(ah.x, ch.x+dx) - min(al.x, cl.x+dx) + 1
				h := max(ah.y, ch.y+dy) - min(al.y, cl.y+dy) + 1
				if distance <= 13.5 && max(w, h) <= 5*min(w, h) && pack.fits(ctx, second, dx, dy) {
					candidates = append(candidates, candidate{dx, dy, w*h + 2*distance})
				}
			}
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].score < candidates[j].score })
	for _, p := range candidates[:min(10, len(candidates))] {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		shift(c.entities, p.dx, p.dy, 0)
		nodes := append(append([]*placed{}, a.entities...), c.entities...)
		probe := &builder{all: nodes, policy: b.policy, models: b.models, setting: b.setting, generationCtx: ctx}
		index, err := probe.newDenseRoutePortIndex(ctx)
		if err != nil {
			return fail(err)
		}
		env := transportEnvironment{densePorts: index}
		dest := route.end.a
		farthest := max((dest.x-start.x)*dir.x+(dest.y-start.y)*dir.y, 0)
		for _, reach := range []float64{1, 1.5, 2, 3} {
			along := farthest + reach
			corner := vector{x: start.x + along*dir.x, y: start.y + along*dir.y, z: start.z}
			other := corner
			if dir.x != 0 {
				other.y = dest.y
			} else {
				other.x = dest.x
			}
			path := compactFoldPath(start, corner, other, dest)
			if len(path) <= 18 && env.densePathClear(path, route.start, route.end) {
				b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{
					RuleID: "compact-process-dock", Status: "passed",
					Message: fmt.Sprintf("物品%d 工序%d→%d %.6f/min，折返接缝实带%d节",
						route.edge.ItemID, route.from.owner, route.to.owner, exact.Float64(route.rate), len(path)),
				})
				return b.commitJoinedRows(a, c, route, turn, nodes, path), true, nil
			}
		}
		turned.restore(local)
	}
	return fail(nil)
}

func compactFoldPath(start vector, corners ...vector) []vector {
	path := []vector{start}
	for _, end := range corners {
		a := path[len(path)-1]
		n := int(math.Ceil(math.Hypot(end.x-a.x, end.y-a.y) / 1.25))
		for i := 1; i <= n; i++ {
			f := float64(i) / float64(n)
			path = append(path, vector{x: a.x + f*(end.x-a.x), y: a.y + f*(end.y-a.y), z: a.z})
		}
	}
	return path
}

// reportCompactProcessRow 记录已建成机器和首尾的实际局部实体数值。
func (b *builder) reportCompactProcessRow(row *transportRow) {
	if b.logistics == nil || row.info.MachineCount < 12 || row.line == nil {
		return
	}
	l := row.line
	low, high := bounds(l.all)
	belts := 0
	for _, p := range l.all {
		if surfaceIsBelt(p.record.ItemID) {
			belts++
		}
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{
		RuleID: "compact-process-row", Status: "passed",
		Message: fmt.Sprintf("工序%d 配方%d 数量%d/%d 局部实体%d 带%d 中心跨度%.3f×%.3f格",
			row.owner, row.recipe.ID, row.count, row.info.MachineCount, len(l.all), belts, high.x-low.x, high.y-low.y),
	})
}
