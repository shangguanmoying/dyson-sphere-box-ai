package build

// 文件职责：在小型配送黑盒的机排周围贴放真实配送与旁挂库存单元。
// 使用：独立短带候选。边界：保持箱、臂、监测、缓存、喷涂及各规范路线，整图通过原终检才可比较成本。

import (
	"cmp"
	"context"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/helper/blueprint"
)

type compactFlyDockKey struct{}

func compactFlyCellsError(message string) error {
	return &blueprint.Error{Code: "GEN_E_DENSITY_LAYOUT", Message: "小型配送紧排：" + message}
}

func (b *builder) canAssembleCompactFlyCells(req Request, street bool) bool {
	return !street && b.polarFrame == nil && req.Density == densityDense &&
		req.Plan.MachineCount >= 2 && req.Plan.MachineCount <= 8 && len(req.productions) == 1
}

// assembleCompactFlyCells 职责：以单条生产排为锚，按实际输入、缓存和出货方向逐块接入。
// 边界：只有树形独占连接可使用本候选，存在合流、回流或多机排时由原候选处理。
func (b *builder) assembleCompactFlyCells(ctx context.Context, units []denseSpatialUnit) ([]denseSpatialUnit, error) {
	if len(units) < 2 || len(units) > 7 {
		return nil, compactFlyCellsError("设施块数量超出近接预算")
	}
	if err := b.trimConnectedTails(); err != nil {
		return nil, err
	}
	live := make(map[*placed]bool, len(b.all))
	for _, p := range b.all {
		live[p] = true
	}
	member := make(map[*placed]int, len(b.all))
	anchor := -1
	for i := range units {
		u := &units[i]
		if len(u.transportRows()) > 0 {
			if anchor != -1 || len(u.transportRows()) != 1 {
				return nil, compactFlyCellsError("需要单个连续生产排")
			}
			anchor = i
		}
		u.entities = slices.DeleteFunc(slices.Clone(u.entities), func(p *placed) bool { return !live[p] })
		for _, p := range u.entities {
			member[p] = i
		}
	}
	routes := b.transportRoutingRoutes()
	if anchor < 0 || len(routes) != len(units)-1 || len(member) != len(b.all) {
		return nil, compactFlyCellsError("设施和真实接驳不构成独占单元")
	}
	// 先贴设普通配方进料箱，再安排缓存和其他端口，避免后放的原料箱被入口侧的附属设备堵住。
	sort.SliceStable(routes, func(i, j int) bool {
		a, c := routes[i], routes[j]
		return a.from == nil && a.inputRole == recipeInputRole && (c.from != nil || c.inputRole != recipeInputRole)
	})
	prev := map[*placed]*placed{}
	incoming := map[*placed]int{}
	for _, p := range b.all {
		if surfaceIsBelt(p.record.ItemID) && p.output != nil {
			prev[p.output] = p
			incoming[p.output]++
		}
	}
	for _, r := range routes {
		if r.start == nil || r.end == nil || r.transportSource() != r.start || r.start.output != nil ||
			prev[r.start] == nil || r.end.output == nil || incoming[r.start] != 1 || incoming[r.end] != 0 ||
			r.priorityInput != nil || len(r.path) == 0 || r.path[len(r.path)-1] != r.start ||
			math.Abs(r.start.a.z-r.end.a.z) > 1e-6 {
			return nil, compactFlyCellsError("接驳口缺少独占同层带端")
		}
		incoming[r.end]++
	}
	fixed := slices.Clone(units[anchor].entities)
	placedUnits := map[int]bool{anchor: true}
	for len(placedUnits) < len(units) {
		advanced := false
		for _, r := range routes {
			s, sOK := member[r.start]
			t, tOK := member[r.end]
			if !sOK || !tOK || placedUnits[s] == placedUnits[t] {
				continue
			}
			moving := t
			reversePath := placedUnits[t]
			if reversePath {
				moving = s
			}
			path, err := b.placeCompactFlyNeighbor(ctx, fixed, units[moving], r, prev[r.start], reversePath)
			if err != nil {
				return nil, err
			}
			if len(path) == 0 {
				continue
			}
			if len(b.all)+len(path)-2 > generationBuildingBudget(ctx) {
				return nil, compactFlyCellsError("短接超出实体预算")
			}
			middle := b.byPath(path[1 : len(path)-1])
			last := r.start
			for _, p := range middle {
				connect(last, p)
				last = p
			}
			connect(last, r.end)
			r.path = append(append(r.path, middle...), r.end)
			r.placedJoin = true
			fixed = append(append(fixed, units[moving].entities...), middle...)
			placedUnits[moving], advanced = true, true
		}
		if !advanced {
			return nil, compactFlyCellsError("既有端口间没有通过净空检查的局部短带")
		}
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{
		RuleID: "fly-compact-cells", Status: "passed",
		Message: "小型配送箱和缓存按真实切线完成近接，保留原独占带、并联箱臂与监测宿主",
	})
	return []denseSpatialUnit{{entities: fixed, rows: units[anchor].transportRows()}}, nil
}

type compactFlyDock struct {
	delta vector
	shape []vector
	turn  int
	cost  float64
}

// placeCompactFlyNeighbor 职责：枚举同线、直角及折线贴合点，以实物外框及加带长度排序。
// 边界：接驳净空使用真实带段，不以端口预留柱扩大已对接单元的占位。
func (b *builder) placeCompactFlyNeighbor(ctx context.Context, fixed []*placed, moving denseSpatialUnit, route *transportRoute, previous *placed, reversed bool) ([]vector, error) {
	from, fromInner, to, toInner := route.start, previous, route.end, route.end.output
	if reversed {
		from, fromInner, to, toInner = to, toInner, from, fromInner
	}
	out, ok := consumptionHeading(fromInner.a, from.a)
	into, targetOK := consumptionHeading(to.a, toInner.a)
	if !ok || !targetOK {
		return nil, nil
	}
	shape, err := b.denseSpatialContour(ctx, denseSpatialUnit{entities: fixed}, 0)
	if err != nil {
		return nil, err
	}
	pack := &packingIndex{cells: map[[3]int][]int{}}
	pack.register(shape, 0, 0)
	local := &builder{all: moving.entities}
	initial := local.rememberNeighborPlacement(nil)
	committed := false
	defer func() {
		if !committed {
			initial.restore(local)
		}
	}()
	lo, hi := bounds(fixed)
	var choices []compactFlyDock
	for turn := range 4 {
		initial.restore(local)
		rotatePlacedQuarter(moving.entities, turn)
		shape, err := b.denseSpatialContour(ctx, denseSpatialUnit{entities: moving.entities}, 0)
		if err != nil {
			return nil, err
		}
		enter := denseRotateVector(into, turn)
		a, c := bounds(moving.entities)
		for _, path := range compactFlyPaths(from.a, out, enter) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			end := path[len(path)-1]
			delta := vector{x: end.x - to.a.x, y: end.y - to.a.y}
			if pack.fits(ctx, shape, delta.x, delta.y) {
				w := math.Max(hi.x, c.x+delta.x) - math.Min(lo.x, a.x+delta.x) + 1
				h := math.Max(hi.y, c.y+delta.y) - math.Min(lo.y, a.y+delta.y) + 1
				cost := w*h + 5*denseRouteLength(path)
				choices = append(choices, compactFlyDock{delta, path, turn, cost})
			}
		}
	}
	slices.SortStableFunc(choices, func(a, c compactFlyDock) int {
		return cmp.Compare(a.cost, c.cost)
	})
	for _, choice := range choices[:min(64, len(choices))] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		initial.restore(local)
		rotatePlacedQuarter(moving.entities, choice.turn)
		shift(moving.entities, choice.delta.x, choice.delta.y, 0)
		probe := &builder{all: slices.Concat(fixed, moving.entities), models: b.models, setting: b.setting, policy: b.policy, generationCtx: ctx}
		index, err := probe.newDenseRoutePortIndex(ctx)
		if err != nil {
			return nil, err
		}
		points := []vector{choice.shape[0]}
		for _, point := range choice.shape[1:] {
			last := points[len(points)-1]
			steps := int(math.Ceil(denseRouteLength([]vector{last, point}) / 1.30))
			points = neighborhoodSubdivide(points, last, point, steps)
		}
		if reversed {
			slices.Reverse(points)
		}
		points[0], points[len(points)-1] = route.start.a, route.end.a
		env := transportEnvironment{densePorts: index}
		if hubStreetRailTurns(points) && env.densePathClear(points, route.start, route.end) {
			committed = true
			return points, nil
		}
	}
	return nil, nil
}

// compactFlyPaths 职责：从真实切线生成有限折点。每一段在提交前按物理距离重新采样。
func compactFlyPaths(start, out, into vector) [][]vector {
	advance := func(p, heading vector, distance float64) vector {
		return vector{x: p.x + heading.x*distance, y: p.y + heading.y*distance, z: p.z}
	}
	var paths [][]vector
	stems := []float64{1, 1.5, 2, 2.5, 3, 3.5, 4, 4.5, 5, 5.5, 6, 6.5, 7, 7.5, 8, 8.5, 9}
	if out == into {
		for _, reach := range stems {
			paths = append(paths, []vector{start, advance(start, out, reach)})
		}
	}
	for _, lead := range stems {
		first := advance(start, out, lead)
		for _, tail := range stems {
			if out.x*into.x+out.y*into.y == 0 {
				paths = append(paths, []vector{start, first, advance(first, into, tail)})
				continue
			}
			for _, side := range []float64{-7, -6, -5, -4, -3, -2.5, -2, -1.5, -1, 1, 1.5, 2, 2.5, 3, 4, 5, 6, 7} {
				corner := advance(first, denseRotateVector(out, 1), side)
				paths = append(paths, []vector{start, first, corner, advance(corner, into, tail)})
			}
		}
	}
	return paths
}
