package build

import (
	"context"
	"math"
	"sort"

	"DysonSphereBox/utils/exact"
)

// joinNeighborProductionRows 优先把独占输入口与真实上游带头配成刚体。保留原有过滤支路前缀，
// 只有经过当前段净空检查的短带才省去一次全场寻路。
func (b *builder) joinNeighborProductionRows(ctx context.Context, units []denseSpatialUnit) ([]denseSpatialUnit, error) {
	root, _ := ctx.Value(densityPolarRootKey{}).(bool)
	if root || b.setting.EnableIntermediateBuffer {
		return units, nil
	}
	byRow := map[*transportRow]int{}
	for i, u := range units {
		if u.row != nil && len(u.rows) == 0 {
			byRow[u.row] = i
		}
	}
	type job struct {
		a, c     int
		r        *transportRoute
		previous *placed
	}
	demand := map[*placed]int{}
	for _, r := range b.transportRoutes {
		if r.to != nil {
			end := r.to.inputEndpoint(r.edge.ItemID, r.inputRole)
			if r.priorityInput != nil {
				end = r.priorityInput
			}
			demand[end]++
		}
	}
	jobs := make([]job, 0)
	for _, r := range b.transportRoutes {
		a, sa := byRow[r.from]
		c, sc := byRow[r.to]
		if !sa || !sc || a == c || r.priorityInput != nil || r.routingEntry != nil || r.inputRole != recipeInputRole || r.edge.FlowKind != "internal" || r.placedJoin || r.start == nil || r.start.output != nil || len(r.path) == 0 || r.path[len(r.path)-1] != r.start {
			continue
		}
		if r.from.processCell != r.to.processCell {
			continue
		}
		if plan := b.denseMaterialNetworks; plan != nil && len(plan.members[r]) > 0 {
			layout, _ := ctx.Value(casimirLayoutKey{}).(casimirLayout)
			if !casimirAllowsDirectDock(layout, r, plan) {
				continue
			}
		}
		r.end = r.to.inputEndpoint(r.edge.ItemID, r.inputRole)
		if r.end == nil || demand[r.end] != 1 {
			continue
		}
		var previous *placed
		if len(r.path) >= 2 {
			previous = r.path[len(r.path)-2]
		} else if track := r.from.line.outputForItem(r.edge.ItemID); len(track) >= 2 && track[0] == r.start {
			previous = track[1]
		}
		if previous != nil && previous.output == r.start {
			jobs = append(jobs, job{a, c, r, previous})
		}
	}
	sort.SliceStable(jobs, func(i, j int) bool { return exact.Cmp(jobs[i].r.rate, jobs[j].r.rate) > 0 })
	taken, removed := make([]bool, len(units)), make([]bool, len(units))
	street, _ := ctx.Value(hubStreetKey{}).(*hubStreetPlan)
	for _, j := range jobs {
		if street != nil && (street.owners[j.r.from.owner] || street.owners[j.r.to.owner]) && !b.compactProcessMayDock(ctx, j.r) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if taken[j.a] || taken[j.c] {
			continue
		}
		var pair denseSpatialUnit
		var ok bool
		var err error
		pair, ok, err = b.tryCompactProcessFold(ctx, units[j.a], units[j.c], j.r, j.previous)
		if !ok && err == nil && b.policy.foldProductionRows {
			pair, ok, err = b.tryFoldedProductionJoin(ctx, units[j.a], units[j.c], j.r, j.previous)
		}
		if !ok && err == nil {
			pair, ok, err = b.tryConsumptionJoin(ctx, units[j.a], units[j.c], j.r, j.previous)
		}
		if err != nil {
			return nil, err
		}
		if ok {
			units[j.a] = pair
			taken[j.a], taken[j.c], removed[j.c] = true, true, true
		}
	}
	out := make([]denseSpatialUnit, 0, len(units))
	for i, u := range units {
		if !removed[i] {
			out = append(out, u)
		}
	}
	return out, nil
}

// joinNeighborConsumptionRows 为同一物料的相邻消费行直接续接实际进料轨。两个刚体的设备及端口先验净空，
// 成功后作为一个单元参与全厂装箱；没有可用通道的组仍使用独立接线。
func (b *builder) joinNeighborConsumptionRows(ctx context.Context, units []denseSpatialUnit) ([]denseSpatialUnit, error) {
	root, _ := ctx.Value(densityPolarRootKey{}).(bool)
	if root {
		return units, nil
	}
	byRow := make(map[*transportRow]int)
	for i, u := range units {
		if u.row != nil && len(u.rows) == 0 {
			byRow[u.row] = i
		}
	}
	used := make([]bool, len(units))
	removed := make([]bool, len(units))
	for _, group := range b.denseMaterialNetworks.groups {
		if group.tapped || group.splitInput != nil {
			continue
		}
		for i, join := range group.joins {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			a, okA := byRow[join.from]
			c, okC := byRow[join.to]
			if !okA || !okC || a == c || used[a] || used[c] {
				continue
			}
			combined, ok, err := b.tryConsumptionJoin(ctx, units[a], units[c], join, group.predecessors[i])
			if err != nil {
				return nil, err
			}
			if ok {
				units[a] = combined
				used[a], used[c], removed[c] = true, true, true
			}
		}
	}
	result := make([]denseSpatialUnit, 0, len(units))
	for i, u := range units {
		if !removed[i] {
			result = append(result, u)
		}
	}
	return result, nil
}

func consumptionHeading(a, c vector) (vector, bool) {
	if math.Abs(c.z-a.z) > 1e-6 {
		return vector{}, false
	}
	if math.Abs(c.y-a.y) < 1e-6 && math.Abs(c.x-a.x) > .1 {
		return vector{x: math.Copysign(1, c.x-a.x)}, true
	}
	if math.Abs(c.x-a.x) < 1e-6 && math.Abs(c.y-a.y) > .1 {
		return vector{y: math.Copysign(1, c.y-a.y)}, true
	}
	return vector{}, false
}

func (b *builder) tryConsumptionJoin(ctx context.Context, a, c denseSpatialUnit, join *transportRoute, previous *placed) (denseSpatialUnit, bool, error) {
	return b.tryConsumptionJoinWithPhase(ctx, a, c, join, previous, false)
}

// tryConsumptionJoinWithPhase 职责：将独占带头沿已知切线直接对接；使用：整格生产接驳和保留分数槽偏移的级联门。
// 边界：允许分数平移时仍整体移动目标单元，并使用相同真实带段、碰撞和容量核验。
func (b *builder) tryConsumptionJoinWithPhase(ctx context.Context, a, c denseSpatialUnit, join *transportRoute, previous *placed, allowFractional bool) (denseSpatialUnit, bool, error) {
	if previous == nil || join.start == nil || join.end == nil || join.start.output != nil || join.end.output == nil || join.start.a.z != join.end.a.z || len(join.path) == 0 || join.path[len(join.path)-1] != join.start {
		return a, false, nil
	}
	dir, ok := consumptionHeading(previous.a, join.start.a)
	in, okIn := consumptionHeading(join.end.a, join.end.output.a)
	if !ok || !okIn {
		return a, false, nil
	}
	turn := 0
	for turn < 4 && denseRotateVector(in, turn) != dir {
		turn++
	}
	if turn == 4 {
		return a, false, nil
	}
	// 对接带按整数步生成，原型接口的分数相位通过目标整体平移对齐。
	local := &builder{all: c.entities}
	initial := local.rememberNeighborPlacement([]denseSpatialUnit{c})
	rotatePlacedQuarter(c.entities, turn)
	current := local.rememberNeighborPlacement([]denseSpatialUnit{c})
	fail := func(err error) (denseSpatialUnit, bool, error) { initial.restore(local); return a, false, err }
	first, err := b.denseSpatialContour(ctx, a, 0)
	if err != nil {
		return fail(err)
	}
	second, err := b.denseSpatialContour(ctx, c, turn)
	if err != nil {
		return fail(err)
	}
	pack := &packingIndex{cells: map[[3]int][]int{}}
	pack.register(first, 0, 0)
	alo, ahi := bounds(a.entities)
	clo, chi := bounds(c.entities)
	for steps := 1; steps <= 6; steps++ {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		dx := join.start.a.x + float64(steps)*dir.x - join.end.a.x
		dy := join.start.a.y + float64(steps)*dir.y - join.end.a.y
		if !allowFractional && (math.Abs(dx-math.Round(dx)) > 1e-6 || math.Abs(dy-math.Round(dy)) > 1e-6) {
			break
		}
		w := max(ahi.x, chi.x+dx) - min(alo.x, clo.x+dx) + 1
		h := max(ahi.y, chi.y+dy) - min(alo.y, clo.y+dy) + 1
		if max(w, h) > 8*min(w, h) || !pack.fits(ctx, second, dx, dy) {
			continue
		}
		shift(c.entities, dx, dy, 0)
		nodes := append(append([]*placed(nil), a.entities...), c.entities...)
		probe := &builder{all: nodes, policy: b.policy, models: b.models, setting: b.setting, generationCtx: ctx}
		index, err := probe.newDenseRoutePortIndex(ctx)
		if err != nil {
			return fail(err)
		}
		points := make([]vector, steps+1)
		for k := range points {
			points[k] = vector{join.start.a.x + float64(k)*dir.x, join.start.a.y + float64(k)*dir.y, join.start.a.z}
		}
		points[steps] = join.end.a
		env := transportEnvironment{densePorts: index}
		if !env.densePathClear(points, join.start, join.end) {
			current.restore(local)
			continue
		}
		return b.commitJoinedRows(a, c, join, turn, nodes, points), true, nil
	}
	return fail(nil)
}

// commitJoinedRows 只提交经过实际带距与净空检验的短接。过滤前缀、其余工序端口及物料边身份原样保留。
func (b *builder) commitJoinedRows(a, c denseSpatialUnit, join *transportRoute, turn int, nodes []*placed, points []vector) denseSpatialUnit {
	owner := b.owner
	b.owner = -1
	middle := b.byPath(points[1 : len(points)-1])
	b.owner = owner
	prefix := len(join.path)
	join.path = append(append(join.path, middle...), join.end)
	for k := prefix; k < len(join.path); k++ {
		connect(join.path[k-1], join.path[k])
	}
	join.placedJoin = true
	join.to.quarterTurns = (join.to.quarterTurns + turn) % 4
	ports := make([]denseStreetPort, 0, len(a.ports)+len(c.ports))
	for _, side := range [][]denseStreetPort{a.ports, c.ports} {
		for _, p := range side {
			if p.head != join.start && p.head != join.end {
				ports = append(ports, p)
			}
		}
	}
	return denseSpatialUnit{entities: append(nodes, middle...), rows: []*transportRow{join.from, join.to}, ports: ports}
}
