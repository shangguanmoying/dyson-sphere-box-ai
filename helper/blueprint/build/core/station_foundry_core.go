package build

import (
	"context"
	"fmt"
	"math"
	"slices"

	"DysonSphereBox/helper/quant"
)

const foundryCompactCore = 25

type foundryCorePortsKey struct{}

func usesFoundryCore(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	profile, _ := ctx.Value(planarFoundryProfileKey{}).(int)
	return profile+1 == foundryCompactCore || usesFoundryThroughRails(ctx)
}

// compactFoundryCorePorts exchanges the two single-reach ports before the
// real machine slots and arms are made. The shape never mirrors a slot ID.
func (b *builder) compactFoundryCorePorts(p productionLine, r quant.Recipe) (machineInserterPlan, bool) {
	flip, _ := b.generationCtx.Value(foundryCorePortsKey{}).(bool)
	if ports, ok := b.generationCtx.Value(foundrySharedFurnacePortsKey{}).(machineInserterPlan); ok {
		return ports, true
	}
	if ports, ok := b.pairedFoundryIronPorts(flip); ok {
		return ports, machineInserterPlanError(p, r, b.setting, ports) == nil
	}
	if !flip {
		return machineInserterPlan{}, false
	}
	ports := orderedMachineInserters(1, 1, 1, 1, []int{1, 0})
	return ports, machineInserterPlanError(p, r, b.setting, ports) == nil
}

// prepareFoundryCorePorts identifies the outside of the actual steel side of
// each terminal. Both furnace I/O plans must be compatible with that side.
func (b *builder) prepareFoundryCorePorts(ctx context.Context, plan *quadrantPlan, rows []*transportRow, cells map[*transportRow]int) (map[*transportRow]bool, error) {
	var steelNorth [quadrantCount]bool
	for _, row := range rows {
		if row.owner != plan.sink {
			continue
		}
		previous := b.generationCtx
		b.generationCtx = context.WithValue(ctx, foundationTapMirrorKey{}, cells[row]%2 == 0)
		ports, ok := b.foundationTapAssemblerPorts(row.info, row.recipe)
		b.generationCtx = previous
		if !ok {
			return nil, quadrantError("紧邻炉芯缺少真实双侧末端端口")
		}
		itemIndex := -1
		for _, r := range b.transportRoutes {
			if r.to == row && r.from != nil && r.from.owner == plan.order[1] {
				itemIndex = slices.Index(row.recipe.Items, r.edge.ItemID)
				break
			}
		}
		if itemIndex < 0 {
			return nil, quadrantError("紧邻炉芯缺少钢入料边")
		}
		steelNorth[cells[row]] = ports.inputs[itemIndex].top
	}
	flip := map[*transportRow]bool{}
	for _, row := range rows {
		if row.owner == plan.order[0] || row.owner == plan.order[1] {
			if len(row.recipe.Items) != 1 || len(row.recipe.Results) != 1 {
				return nil, quadrantError("紧邻炉芯仅接一进一出炉排")
			}
			_, paired := planStandardSharedInputs(row.info, row.recipe, b.setting, true, false)
			paired = paired && !b.foundrySingleFurnaceRow(row.info, row.recipe, row.count)
			flip[row] = !(paired && row.count >= 4) && steelNorth[cells[row]]
		}
	}
	return flip, nil
}

// trimFoundryTrackTails removes rail past the last actual arm and spare
// collection lead upstream of the exposed routing endpoint. All input
// starts and their spray hosts remain accessible.
func (b *builder) trimFoundryTrackTails(l *line, start int) {
	removed := map[*placed]bool{}
	used := map[*placed]bool{}
	for _, p := range b.all[start:] {
		if p.record.ItemID >= 2011 && p.record.ItemID <= 2014 {
			used[p.input] = true
			used[p.output] = true
		}
	}
	trim := func(track []*placed, output bool) []*placed {
		first, last := -1, -1
		for i, p := range track {
			if used[p] {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		if first < 0 {
			return track
		}
		if output {
			first = max(0, first-1)
		} else {
			first = 0
		}
		for _, p := range track[:first] {
			removed[p] = true
		}
		for _, p := range track[last+1:] {
			removed[p] = true
		}
		track[last].output = nil
		return track[first : last+1]
	}
	for i, track := range l.inputs {
		l.inputs[i] = trim(track, false)
	}
	for i, track := range l.outputs {
		l.outputs[i] = trim(track, true)
	}
	l.output = l.outputs[0]
	if len(removed) > 0 {
		b.all = append(b.all[:start], slices.DeleteFunc(b.all[start:], func(p *placed) bool { return removed[p] })...)
	}
}

// placeFoundryCoreIron places the two material rails back to back, one grid
// apart. Normal compact outlet and spray supply entities follow their rows.
func placeFoundryCoreIron(s foundationStrip, north bool, gap float64) error {
	iron := s.iron.row.line
	steel := s.steel.row.line
	if len(iron.outputs) != 1 || len(steel.inputs) != 1 || len(iron.coaters) != 1 || len(steel.coaters) != 1 {
		return quadrantError("炉芯缺少单根出货或现场喷涂轨")
	}
	out, in := iron.output[0].a, steel.inputs[0][0].a
	d := 1.
	if !north {
		d = -1
	}
	dy := in.y + d*gap - out.y
	if iron.sprayStreetShared || steel.sprayStreetShared {
		lo, hi := bounds(s.steel.entities)
		ironLow, ironHigh := bounds(s.iron.entities)
		const gap = .45
		dy = lo.y - ironHigh.y - gap
		if north {
			dy = hi.y - ironLow.y + gap
		}
	} else if d*(iron.machines[0].a.y-out.y) <= 0 || d*(steel.machines[0].a.y-in.y) >= 0 {
		return quadrantError("铁出料臂与钢进料臂必须面对相邻轨")
	}
	shift(s.iron.entities, steel.coaters[0].a.x-iron.coaters[0].a.x, dy, 0)
	return nil
}

func foundryCoreU(a, c vector, sign, clearance float64) []vector {
	turn := math.Max(a.x, c.x)
	if sign < 0 {
		turn = math.Min(a.x, c.x)
	}
	turn += sign * clearance
	way := []vector{a, {x: turn, y: a.y}, {x: turn, y: c.y}, c}
	points := []vector{a}
	for i := 1; i < len(way); i++ {
		p, q := way[i-1], way[i]
		n := int(math.Ceil(math.Hypot(q.x-p.x, q.y-p.y) / 1.15))
		for j := 1; j <= n; j++ {
			f := float64(j) / float64(n)
			points = append(points, vector{x: p.x + (q.x-p.x)*f, y: p.y + (q.y-p.y)*f})
		}
	}
	return points
}

func (b *builder) joinFoundryCore(ctx context.Context, plan *quadrantPlan, rows []*transportRow, units []denseSpatialUnit) error {
	cells := plan.quadrantRows(rows)
	index, err := b.newDenseRoutePortIndex(ctx)
	if err != nil {
		return err
	}
	env := transportEnvironment{densePorts: index}
	var done [quadrantCount]bool
	for _, r := range b.transportRoutes {
		if r.from == nil || r.to == nil || r.from.owner != plan.order[0] || r.to.owner != plan.order[1] {
			continue
		}
		a, c := r.start, r.end
		src, srcOK := cells[r.from]
		dst, dstOK := cells[r.to]
		if !srcOK || !dstOK || src != dst || done[src] || r.boundary != nil || r.edge.FlowKind != "internal" ||
			a == nil || c == nil || a.output != nil || c.output == nil || len(r.path) != 1 || r.path[0] != a ||
			a.a.z != 0 || c.a.z != 0 || math.Abs(a.a.y-c.a.y) < .8 || math.Abs(a.a.y-c.a.y) > 15 || len(index.previous[a]) != 1 {
			return quadrantError(fmt.Sprintf("第%d区炉芯缺少独占地面端点", src+1))
		}
		out, ok := consumptionHeading(index.previous[a][0].a, a.a)
		in, valid := consumptionHeading(c.a, c.output.a)
		if !ok || !valid || math.Abs(out.x) != 1 || in.x != -out.x {
			return quadrantError("炉芯折返与真实带向不一致")
		}
		var path []vector
		for _, step := range []float64{.85, 1.25, 1.75, 2.25, 3.25} {
			points := foundryCoreU(a.a, c.a, out.x, step)
			if usesFoundryThroughRails(ctx) {
				candidate := env.foundryThroughIronU(a.a, c.a, out.x, step)
				if len(candidate) < len(points) && env.densePathClear(candidate, a, c) {
					points = candidate
				}
			}
			if len(points) <= 26 && env.densePathClear(points, a, c) {
				path = points
				break
			}
		}
		if len(path) == 0 {
			return quadrantError(fmt.Sprintf("第%d区短折返无净空 %v→%v", src+1, a.a, c.a))
		}
		owner := b.owner
		b.owner = -1
		middle := b.byPath(path[1 : len(path)-1])
		b.owner = owner
		connect(a, middle[0])
		connect(middle[len(middle)-1], c)
		r.path = append(append(r.path, middle...), c)
		r.placedJoin = true
		index.addBeltSpan(a)
		for _, p := range middle {
			index.addNode(p)
		}
		for i, u := range units {
			if u.row == r.from {
				units[i].entities = append(append([]*placed(nil), u.entities...), middle...)
				break
			}
		}
		done[src] = true
	}
	for _, found := range done {
		if !found {
			return quadrantError("缺少完整的四个真实铁钢炉芯")
		}
	}
	return nil
}

// validateFoundryCore 用冻结实体的有向短接及钢炉轨复核先喷后取。
func (b *builder) validateFoundryCore() error {
	alive := make(map[*placed]bool, len(b.all))
	incoming := make(map[*placed]int, len(b.all))
	for _, p := range b.all {
		alive[p] = true
		if p.output != nil {
			incoming[p.output]++
		}
	}
	source, target := map[*transportRow]bool{}, map[*transportRow]bool{}
	physical := map[*placed]bool{}
	for _, r := range b.transportRoutes {
		if !r.placedJoin {
			continue
		}
		if r.from == nil || r.to == nil || r.to.line == nil || source[r.from] || target[r.to] ||
			r.edge.FlowKind != "internal" || r.boundary != nil || r.stationStackInput || r.inputRole != recipeInputRole ||
			len(r.path) < 2 || r.path[0] != r.start || r.path[len(r.path)-1] != r.end {
			return quadrantError("最终铁钢炉芯没有独占的规范起终端")
		}
		for i, p := range r.path {
			if !alive[p] || !surfaceIsBelt(p.record.ItemID) || math.Abs(p.a.z) > 1e-6 ||
				physical[p] || incoming[p] != 1 || i > 0 && r.path[i-1].output != p {
				return quadrantError("最终炉芯铁带断链、抬高或出现额外来料")
			}
			physical[p] = true
		}
		l := r.to.line
		if len(l.inputs) != 1 || len(l.coaters) != 1 || !alive[l.coaters[0]] {
			return quadrantError("最终钢炉缺少真实现场喷涂")
		}
		host := l.coaters[0]
		track := map[*placed]bool{}
		for _, p := range l.inputs[0] {
			track[p] = true
		}
		visited := map[*placed]bool{}
		reached := false
		for p := r.end; p != nil && alive[p] && !visited[p]; p = p.output {
			if !surfaceIsBelt(p.record.ItemID) || math.Abs(p.a.z) > 1e-6 || incoming[p] != 1 {
				break
			}
			if track[p] && flySamePoint(p.a, host.a) {
				reached = true
				break
			}
			visited[p] = true
		}
		if !reached {
			return quadrantError("最终短接绕过钢炉的地面喷涂入口")
		}
		if err := validateLineSprayOrder(l); err != nil {
			return err
		}
		source[r.from], target[r.to] = true, true
	}
	if len(source) != quadrantCount {
		return quadrantError("最终库存缺少四个完整地面炉芯")
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{
		RuleID: "foundry-ground-cores", Status: "passed", Message: "四个炉芯的真实地面铁带先经钢炉直线喷涂再取货；未增加物料端或改写原始规范份额",
	})
	return nil
}
