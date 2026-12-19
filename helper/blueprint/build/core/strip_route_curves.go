package build

import (
	"context"
	"math"
	"sort"
)

type stripCurve struct {
	via    []vector
	length float64
}

func stripCurveDistance(p, q vector) float64 {
	return math.Sqrt((q.x-p.x)*(q.x-p.x) + (q.y-p.y)*(q.y-p.y) + 1.13*(q.z-p.z)*(q.z-p.z))
}
func stripForward(p, u vector, d, z float64) vector { return vector{p.x + d*u.x, p.y + d*u.y, z} }
func stripCurveParts(via []vector) []vector {
	points := []vector{via[0]}
	for i := 1; i < len(via); i++ {
		p, q := via[i-1], via[i]
		m := stripCurveDistance(p, q)
		if m < 1e-8 {
			continue
		}
		n := max(1, int(math.Ceil(m/1.56-1e-8)))
		for j := 1; j <= n; j++ {
			if j == n {
				points = append(points, q)
				continue
			}
			k := float64(j) / float64(n)
			points = append(points, vector{p.x + k*(q.x-p.x), p.y + k*(q.y-p.y), p.z + k*(q.z-p.z)})
		}
	}
	return points
}

func stripStraightEnds(src, dst stripPort, points []vector) bool {
	if len(points) < 2 {
		return false
	}
	a, b := stripPortExit(src), stripPortExit(dst)
	d0, d1 := points[1], points[len(points)-2]
	dx, dy := d0.x-src.tip.a.x, d0.y-src.tip.a.y
	ex, ey := d1.x-dst.tip.a.x, d1.y-dst.tip.a.y
	return dx*a.x+dy*a.y > .93*math.Hypot(dx, dy) && ex*b.x+ey*b.y > .93*math.Hypot(ex, ey)
}

func stripCurveChoices(w stripWire) []stripCurve {
	a, c := w.from.tip.a, w.to.tip.a
	u, v := stripPortExit(w.from), stripPortExit(w.to)
	out := []stripCurve{}
	seen := map[[9]vector]bool{}
	add := func(corners ...vector) {
		line := []vector{a}
		for _, q := range corners {
			if stripCurveDistance(line[len(line)-1], q) > .02 {
				line = append(line, q)
			}
		}
		if stripCurveDistance(line[len(line)-1], c) > .02 {
			line = append(line, c)
		}
		if !stripStraightEnds(w.from, w.to, line) || !hubStreetRailTurns(line) {
			return
		}
		var key [9]vector
		copy(key[:], line)
		key[8].x = float64(len(line))
		if seen[key] {
			return
		}
		seen[key] = true
		dist := 0.
		for i := 1; i < len(line); i++ {
			dist += stripCurveDistance(line[i-1], line[i])
		}
		out = append(out, stripCurve{line, dist})
	}
	add()
	for _, lead := range []float64{.65, 1.10, 2.3, 3.6, 5.1} {
		for _, height := range []float64{0, 2, 4.3, 6.4, 8.5, 11, 14} {
			z := max(a.z, c.z, height)
			s0 := stripForward(a, u, lead, a.z)
			t0 := stripForward(c, v, lead, c.z)
			for _, slope := range []float64{0, .48, 1.05} {
				if slope > 1 && z == a.z && z == c.z {
					continue
				}
				s1 := stripForward(s0, u, slope*(z-a.z), z)
				t1 := stripForward(t0, v, slope*(z-c.z), z)
				add(s0, s1, t1, t0)
				add(s0, s1, vector{s1.x, t1.y, z}, t1, t0)
				add(s0, s1, vector{t1.x, s1.y, z}, t1, t0)
				for _, side := range []float64{-3, 3, -6, 6} {
					offsetX := side * (-u.y)
					offsetY := side * u.x
					add(s0, s1, vector{s1.x + offsetX, s1.y + offsetY, z}, vector{t1.x + offsetX, t1.y + offsetY, z}, t1, t0)
				}
			}
		}
	}
	for _, z := range []float64{2.5, 4.5, 7.5, 10.5, 13.5, 16.5} {
		for _, l0 := range []float64{.8, 1.8, 3.3, 5.2} {
			for _, l1 := range []float64{.8, 1.8, 3.3, 5.2} {
				s0, t0 := stripForward(a, u, l0, a.z), stripForward(c, v, l1, c.z)
				s1, t1 := s0, t0
				s1.z, t1.z = z, z
				add(s0, s1, t1, t0)
				add(s0, s1, vector{s1.x, t1.y, z}, t1, t0)
				add(s0, s1, vector{t1.x, s1.y, z}, t1, t0)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].length < out[j].length })
	return out
}

func (b *builder) joinStripCurves(ctx context.Context, wires []stripWire) ([]stripWire, error) {
	ctx, err := b.withStripFieldSeam(ctx)
	if err != nil {
		return nil, err
	}
	index, err := b.newDenseRoutePortIndex(ctx)
	if err != nil {
		return nil, err
	}
	index.strictBelts = true
	for _, p := range b.all {
		if surfaceIsBelt(p.record.ItemID) {
			index.addBeltSpan(p)
		}
	}
	env := &transportEnvironment{densePorts: index}
	obstacles, err := b.stripRouteObstacles(ctx)
	if err != nil {
		return nil, err
	}
	var pending []stripWire
	for _, w := range wires {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if obstacles != nil {
			obstacles.trial = b.newStripBeltTrialIndex(ctx)
		}
		var path []vector
		choices := stripCurveChoices(w)
		for _, choice := range choices {
			points := stripCurveParts(choice.via)
			if env.densePathClear(points, w.from.tip, w.to.tip) && b.exactStripTrial(ctx, obstacles, w, points) {
				path = points
				break
			}
		}
		if len(path) < 2 {
			// 量化到整数格的寻路预留可能盖住彼此平行的短接带。仅尝试少量最短候选，
			// 以同一组实际端头和整厂正规切平面规则判定；带端处的真实方向依然固定。
			byHeight := map[int]int{}
			for i, choice := range choices {
				top := 0.
				for _, q := range choice.via {
					top = max(top, q.z)
				}
				level := int(math.Ceil(top))
				if i >= 24 && byHeight[level] >= 12 {
					continue
				}
				byHeight[level]++
				points := stripCurveParts(choice.via)
				if b.exactStripTrial(ctx, obstacles, w, points) {
					path = points
					break
				}
			}
		}
		if len(path) < 2 {
			path = b.escapeStripLink(ctx, obstacles, w)
		}
		if len(path) < 2 {
			pending = append(pending, w)
			continue
		}
		registerStripFieldPath(ctx, path)
		b.owner = -1
		nodes := b.byPath(path[1 : len(path)-1])
		prev := w.from.tip
		for _, q := range nodes {
			connect(prev, q)
			index.addBeltSpan(prev)
			index.addNode(q)
			prev = q
		}
		connect(prev, w.to.tip)
		index.addBeltSpan(prev)
	}
	return pending, nil
}

func (b *builder) exactStripTrial(ctx context.Context, obstacles *stripRouteObstacles, w stripWire, path []vector) bool {
	if ctx.Err() != nil || !stripFieldPathFits(ctx, path) {
		return false
	}
	if obstacles != nil && obstacles.trial != nil {
		if valid, known := obstacles.trial.classify(path, w.from.tip, w.to.tip); known {
			return valid
		}
	}
	return !obstacles.conflicts(path, w.from.tip, w.to.tip) && b.stripTrialError(ctx, w, path) == nil
}
func (b *builder) stripTrialError(ctx context.Context, w stripWire, path []vector) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !stripFieldPathFits(ctx, path) {
		return stripFactoryError("实带超出场地净空")
	}
	start := len(b.all)
	oldOwner := b.owner
	source := w.from.tip
	oldNext, oldSlot := source.output, source.record.OutputToSlot
	defer func() {
		source.output, source.record.OutputToSlot = oldNext, oldSlot
		clear(b.all[start:])
		b.all = b.all[:start]
		b.owner = oldOwner
	}()
	b.owner = -1
	prev := source
	for _, p := range b.byPath(path[1 : len(path)-1]) {
		connect(prev, p)
		prev = p
	}
	connect(prev, w.to.tip)
	return b.checkStripNewBelts(ctx)
}

// 本分支只追加带节点。静态建筑、电塔和既有机器臂没有移动，完整终检在组装后运行。
func (b *builder) checkStripNewBelts(ctx context.Context) error {
	records, _, _, err := b.records()
	if err != nil {
		return err
	}
	records, err = stripFieldRouteRecords(ctx, records)
	if err != nil {
		return err
	}
	plane := newPlanarRuleEncoding()
	rules := []RuleKind{RuleBeltDistance, RuleBeltCrossings, RuleBeltBuildingOccupancy}
	if usesStripBoard(ctx) {
		rules = append(rules, RuleSplitterClearance)
	}
	for _, rule := range rules {
		if _, err = executePlanetRule(ctx, rule, Request{}, plane, records); err != nil {
			return err
		}
	}
	return nil
}
