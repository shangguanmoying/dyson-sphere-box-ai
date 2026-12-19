package build

// 文件职责：保持真实取放、标识及设施端点，基于实际球面几何缩短已核销的连续料轨。

import (
	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
	"context"
	"fmt"
	"math"
	"slices"
)

type refineryMallTrackProof struct {
	encoding *surfaceEncoding
	alives   map[*placed]bool
	pinned   map[*placed]bool
	next     map[*placed]*placed
	item     map[*placed]int
	boxes    []placement.Box
	boxIndex worldSpatialIndex
}

func (b *builder) refineRefineryMallTracks(ctx context.Context, req Request) {
	if req.SurfaceLayout == nil || req.SurfaceLayout.Mode == "planar" || nativeSurfaceCoordinates(req) || ctx.Err() != nil {
		return
	}
	work, _ := b.cloneMallTowerTrial(nil)
	proof, err := work.prepareRefineryMallTrackProof(ctx, req)
	if err != nil {
		return
	}
	before := len(work.all)
	oldArea := periodicEnvelope(work.all)
	work.retractRefineryMallFreeSides(ctx, proof)
	work.compactRefineryMallPaths(ctx, proof)
	removed := before - len(work.all)
	if removed == 0 && periodicEnvelope(work.all) >= oldArea {
		return
	}
	check, _ := work.cloneMallTowerTrial(nil)
	policy := *check.policy
	policy.density = req.Density
	check.policy = &policy
	if check.completeConnectedSurfacePower(ctx, req) != nil || check.finishMachineDirectPacking(ctx, req) != nil {
		return
	}
	records, _, _, err := check.records()
	if err != nil || check.connectedPowerEncoding.applyRecords(check.all, records) != nil {
		return
	}
	if check.rebindReferenceCargo(ctx, check.connectedPowerEncoding, records) != nil {
		return
	}
	work.logistics.Checks = append(work.logistics.Checks, LogisticsCheck{
		RuleID: "mall-track-resample", Status: "passed",
		Message: fmt.Sprintf("在实际球面与同料端点约束下重采样，删除 %d 个自由带节", removed),
	})
	*b = *work
}

func refineryMallIsBelt(p *placed) bool { return p != nil && surfaceIsBelt(p.record.ItemID) }

func (b *builder) prepareRefineryMallTrackProof(ctx context.Context, req Request) (*refineryMallTrackProof, error) {
	encoding, err := b.prepareSurfaceEncodingContext(ctx, req.SurfaceLayout)
	if err != nil {
		return nil, err
	}
	if len(encoding.areas) != 1 || encoding.packed || encoding.rootCoordinates {
		return nil, mallUnsupported("连续料带微调需要单一球面区域")
	}
	records, _, _, err := b.records()
	if err != nil {
		return nil, err
	}
	if err = encoding.applyRecords(b.all, records); err != nil {
		return nil, err
	}
	if err = encoding.validateAnchorCandidates(ctx, records); err != nil {
		return nil, err
	}
	proof := &refineryMallTrackProof{encoding: encoding, alives: map[*placed]bool{}, pinned: map[*placed]bool{}, next: map[*placed]*placed{}, item: map[*placed]int{}}
	if err = proof.captureRefineryMallTrackObstacles(ctx, records); err != nil {
		return nil, err
	}
	incoming := map[*placed]int{}
	for _, p := range b.all {
		proof.alives[p] = true
		proof.next[p] = p.output
		if !refineryMallIsBelt(p) {
			proof.pinned[p.input], proof.pinned[p.output] = true, true
			for _, host := range p.densityCargo.track {
				proof.pinned[host] = true
			}
			continue
		}
		incoming[p.output]++
		if p.input != nil || !refineryMallIsBelt(p.output) || len(p.record.Parameters) > 0 || p.productionRate != nil {
			proof.pinned[p] = true
		}
	}
	for _, p := range b.all {
		if refineryMallIsBelt(p) && incoming[p] != 1 {
			proof.pinned[p] = true
		}
	}
	for _, link := range b.stationLinks {
		proof.pinned[link.head], proof.pinned[link.belt] = true, true
		for _, p := range link.path {
			proof.pinned[p] = true
		}
	}
	for _, r := range b.transportRoutes {
		proof.pinned[r.start], proof.pinned[r.end] = true, true
		for _, p := range r.sharedPath {
			proof.pinned[p] = true
		}
		for _, path := range [][]*placed{r.path, r.sharedPath} {
			for _, p := range path {
				if refineryMallIsBelt(p) {
					if known := proof.item[p]; known != 0 && known != r.edge.ItemID {
						return nil, mallUnsupported("物料轨上有不同物品的规范份额")
					}
					proof.item[p] = r.edge.ItemID
				}
			}
		}
	}
	return proof, nil
}

// captureRefineryMallTrackObstacles 轨道微调阶段静态设施不移动，复用同一球面建造盒快照。
func (proof *refineryMallTrackProof) captureRefineryMallTrackObstacles(ctx context.Context, records []blueprint.Building) error {
	world, err := proof.encoding.surfaceWorldPositions(records)
	if err != nil {
		return err
	}
	catalog, err := placement.LoadCatalog()
	if err != nil {
		return err
	}
	for i, r := range records {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if surfaceIsBelt(r.ItemID) || r.ItemID >= 2011 && r.ItemID <= 2014 {
			continue
		}
		shapes, err := catalog.Shapes(r.ItemID, r.ModelIndex)
		if err != nil {
			return err
		}
		for _, shape := range shapes {
			box, err := proof.encoding.colliderBox(world[i], r.Yaw, shape)
			if err != nil {
				return err
			}
			low, high := box.Bounds()
			proof.boxIndex.add(worldSpatialBounds(low, high, 4), len(proof.boxes))
			proof.boxes = append(proof.boxes, box)
		}
	}
	return nil
}

// applyRefineryMallTrackEdit 提交前复查实体存活、方向、物料、接入节点和实际球面规则。
func (b *builder) applyRefineryMallTrackEdit(ctx context.Context, proof *refineryMallTrackProof, run []*placed, points []vector) error {
	fail := func(reason string) error { return mallUnsupported("带段微调：" + reason) }
	if len(run) < 3 || len(points) < 2 || len(points) > len(run) || run[0] == nil || run[len(run)-1] == nil ||
		points[0] != run[0].a || points[len(points)-1] != run[len(run)-1].a {
		return fail("弧端位置或采样数改变")
	}
	item := proof.item[run[0]]
	if item == 0 {
		return fail("起点无规范物料")
	}
	for i, p := range run {
		if !proof.alives[p] || !refineryMallIsBelt(p) || proof.item[p] != item || p.record.ItemID != run[0].record.ItemID ||
			i > 0 && (run[i-1].output != p || proof.next[run[i-1]] != p) ||
			i > 0 && i+1 < len(run) && proof.pinned[p] {
			return fail("内部带节是取放、边界、同料分支或失去实体连接")
		}
	}
	type state struct {
		a, b vector
		out  *placed
		slot int8
	}
	original := make([]state, len(run)-1)
	for i, p := range run[:len(run)-1] {
		original[i] = state{p.a, p.b, p.output, p.record.OutputToSlot}
	}
	removed := map[*placed]bool{}
	for _, p := range run[len(points)-1 : len(run)-1] {
		removed[p] = true
	}
	for i, p := range run[:len(points)-1] {
		p.a, p.b = points[i], points[i]
		next := run[i+1]
		if i+2 == len(points) {
			next = run[len(run)-1]
		}
		connect(p, next)
	}
	before := b.all
	b.all = withoutDenseRouteCorners(b.all, removed)
	if err := b.validateRefineryMallTrackGeometry(ctx, proof.encoding); err != nil {
		b.all = before
		for i, state := range original {
			p := run[i]
			p.a, p.b, p.output, p.record.OutputToSlot = state.a, state.b, state.out, state.slot
		}
		return err
	}
	for p := range removed {
		delete(proof.alives, p)
		delete(proof.next, p)
	}
	for _, p := range run[:len(points)-1] {
		proof.next[p] = p.output
	}
	for _, r := range b.transportRoutes {
		r.path = withoutDenseRouteCorners(r.path, removed)
	}
	for _, l := range b.machineLines {
		for i, row := range l.inputs {
			l.inputs[i] = withoutDenseRouteCorners(row, removed)
		}
		for i, row := range l.outputs {
			l.outputs[i] = withoutDenseRouteCorners(row, removed)
		}
		l.output = withoutDenseRouteCorners(l.output, removed)
		l.all = withoutDenseRouteCorners(l.all, removed)
	}
	return nil
}

func (b *builder) validateRefineryMallTrackGeometry(ctx context.Context, encoding *surfaceEncoding) error {
	records, _, _, err := b.records()
	if err != nil {
		return err
	}
	if err = encoding.applyRecords(b.all, records); err != nil {
		return err
	}
	for _, rule := range []RuleKind{RuleBeltDistance, RuleBeltCrossings, RuleBeltBuildingOccupancy} {
		if _, err = executePlanetRule(ctx, rule, Request{}, encoding, records); err != nil {
			return err
		}
	}
	return nil
}

func (b *builder) retractRefineryMallFreeSides(ctx context.Context, proof *refineryMallTrackProof) {
	_, maximum := bounds(b.all)
	before := map[*placed]*placed{}
	for _, p := range b.all {
		if refineryMallIsBelt(p) {
			before[p.output] = p
		}
	}
	for _, p := range b.all {
		if ctx.Err() != nil {
			return
		}
		if !refineryMallIsBelt(p) || proof.pinned[p] || p.a.x < maximum.x-1e-7 || before[p] == nil || p.output == nil {
			continue
		}
		run := []*placed{before[p], p, p.output}
		for _, dx := range []float64{1.02, 1.0, .75, .5} {
			newPoint := p.a
			newPoint.x -= dx
			if b.applyRefineryMallTrackEdit(ctx, proof, run, []vector{run[0].a, newPoint, run[2].a}) == nil {
				break
			}
		}
	}
}

func (b *builder) compactRefineryMallPaths(ctx context.Context, proof *refineryMallTrackProof) {
	var runs [][]*placed
	for _, p := range b.all {
		if !refineryMallIsBelt(p) || !proof.pinned[p] {
			continue
		}
		run := []*placed{p}
		for q := p.output; refineryMallIsBelt(q) && proof.item[q] == proof.item[p] && len(run) < 96; q = q.output {
			run = append(run, q)
			if proof.pinned[q] {
				break
			}
		}
		if len(run) > 2 && proof.pinned[run[len(run)-1]] {
			runs = append(runs, run)
		}
	}
	slices.SortStableFunc(runs, func(a, c []*placed) int { return len(c) - len(a) })
	attempts := 0
	for _, run := range runs {
		if ctx.Err() != nil || attempts >= 160 {
			return
		}
		_, maximum := bounds(b.all)
		limit := maximum.x
		if slices.ContainsFunc(run[1:len(run)-1], func(p *placed) bool { return p.a.x > math.Ceil(maximum.x)-1+1e-6 }) {
			limit = max(run[0].a.x, run[len(run)-1].a.x, math.Ceil(maximum.x)-1.001)
		}
		if len(run) >= 4 {
			if points := b.refineryMallRibbonRoute(ctx, proof, run, limit); len(points) > 0 &&
				(len(points) < len(run) || limit < maximum.x-1e-6) {
				attempts++
				if b.applyRefineryMallTrackEdit(ctx, proof, run, points) == nil {
					continue
				}
			}
		}
		p := make([]vector, len(run))
		for i, node := range run {
			p[i] = node.a
		}
		for _, points := range refineryMallSamplingOptions(p) {
			attempts++
			if b.applyRefineryMallTrackEdit(ctx, proof, run, points) == nil {
				break
			}
		}
	}
}

// refineryMallSamplingOptions 保持转弯附近，按已有轮廓与短弦试不同节点相位。
func refineryMallSamplingOptions(points []vector) [][]vector {
	n := len(points)
	type proposal struct {
		points []vector
		cost   float64
	}
	var choices []proposal
	estimate := func(a, c vector) float64 {
		return math.Hypot(math.Hypot((c.x-a.x)*1.22, (c.y-a.y)*1.257), (c.z-a.z)*1.335)
	}
	add := func(parts [][]vector, count int) {
		route := []vector{points[0]}
		for _, part := range parts {
			route = append(route, part[1:]...)
		}
		if len(route) >= n || len(route) != count+1 {
			return
		}
		maximum, length := 0., 0.
		for i := 1; i < len(route); i++ {
			d := estimate(route[i-1], route[i])
			maximum = max(maximum, d)
			length += d
		}
		if maximum > 2.32 {
			return
		}
		choices = append(choices, proposal{route, float64(count)*2 + .8*length})
	}
	first, last := points[0], points[n-1]
	for count := max(1, n-5); count < n-1; count++ {
		add([][]vector{refineryMallSamplePolyline([]vector{first, last}, count, .0, estimate)}, count)
		for _, phase := range []float64{0, -.16, .16} {
			add([][]vector{refineryMallSamplePolyline(points, count, phase, estimate)}, count)
		}
		for i := 2; i < n-2; i++ {
			middle := points[i]
			d1, d2 := estimate(first, middle), estimate(middle, last)
			left := max(1, int(math.Round(float64(count)*d1/(d1+d2))))
			right := count - left
			if right <= 0 {
				continue
			}
			add([][]vector{refineryMallSamplePolyline([]vector{first, middle}, left, 0, estimate), refineryMallSamplePolyline([]vector{middle, last}, right, 0, estimate)}, count)
		}
	}
	slices.SortStableFunc(choices, func(a, c proposal) int {
		if a.cost < c.cost {
			return -1
		}
		if a.cost > c.cost {
			return 1
		}
		return 0
	})
	var result [][]vector
	for _, choice := range choices {
		if !slices.ContainsFunc(result, func(existing []vector) bool { return slices.Equal(existing, choice.points) }) {
			result = append(result, choice.points)
		}
		if len(result) == 3 {
			break
		}
	}
	return result
}

func refineryMallSamplePolyline(points []vector, count int, phase float64, distance func(vector, vector) float64) []vector {
	cumulative := make([]float64, len(points))
	for i := 1; i < len(points); i++ {
		cumulative[i] = cumulative[i-1] + distance(points[i-1], points[i])
	}
	total := cumulative[len(cumulative)-1]
	out := []vector{points[0]}
	segment := 1
	for i := 1; i < count; i++ {
		at := total * (float64(i) + phase) / float64(count)
		for segment+1 < len(points) && cumulative[segment] < at {
			segment++
		}
		a, c := points[segment-1], points[segment]
		f := (at - cumulative[segment-1]) / (cumulative[segment] - cumulative[segment-1])
		out = append(out, vector{a.x + f*(c.x-a.x), a.y + f*(c.y-a.y), a.z + f*(c.z-a.z)})
	}
	return append(out, points[len(points)-1])
}
