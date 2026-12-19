package build

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

type stripSourceStage struct {
	owner, count int
	production   productionLine
	recipe       quant.Recipe
	raw, dose    materialRate
	outputs      []materialRate
}

type stripSourceRack struct {
	unit stripUnit
	line *line
}

func stripSourceError(reason string) error {
	return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "上游熔炼化工块：" + reason}
}

// buildStripSources commits all entities and machine registrations together.
// The returned ports are the only external boundary. Power belongs to the caller.
func (b *builder) buildStripSources(ctx context.Context, input *PreparedInput, plan stripCasimirPlan) (stripUnit, error) {
	var empty stripUnit
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if input == nil || input.graph == nil || b.setting.UseMixed || b.setting.EnableFlowMonitor {
		return empty, stripSourceError("缺少纯料及规范量化图")
	}
	smelter, err := stripSourcePlan(input, plan.smelt, 9, 1, []int{plan.crystal})
	if err != nil {
		return empty, err
	}
	chemical, err := stripSourcePlan(input, plan.chemical, 3, 4, []int{plan.casimir, plan.casimir})
	if err != nil {
		return empty, err
	}
	dose := productionSprayItem(smelter.production)
	if dose == 0 || dose != productionSprayItem(chemical.production) {
		return empty, stripSourceError("两道工序须使用同一实际供剂")
	}
	capacity, err := transport.BeltCapacityRat(b.setting.BeltLv)
	if err != nil {
		return empty, err
	}
	for _, stage := range []stripSourceStage{smelter, chemical} {
		if exact.Cmp(stage.raw, capacity) > 0 || slices.ContainsFunc(stage.outputs, func(rate materialRate) bool { return exact.Cmp(rate, capacity) > 0 }) {
			return empty, stripSourceError("一条实物原料或产物带容量不足")
		}
	}
	if exact.Cmp(exact.Add(smelter.dose, chemical.dose), capacity) > 0 {
		return empty, stripSourceError("共享供剂带容量不足")
	}
	var selected []*line
	var failure error
	bestArea := 441
	rowLimit := b.setting.productionRowLimit(smelter.production.MachineType)
	for _, banks := range []struct {
		columns                int
		shortSouth, thirdInGap bool
	}{{5, false, false}, {6, false, false}, {7, false, false}, {5, true, false}, {6, true, false}, {7, true, false}, {3, false, false}, {3, false, true}} {
		if banks.columns > rowLimit {
			continue
		}
		for _, format := range []int{0, 1, 2} {
			for _, shortOutlet := range []bool{false, true} {
				if err := ctx.Err(); err != nil {
					return empty, err
				}
				unit, lines, err := b.tryStripSourceRacks(ctx, smelter, chemical, banks.columns, banks.shortSouth, shortOutlet, banks.thirdInGap, format, bestArea)
				if err != nil {
					if failure == nil {
						failure = err
					}
					continue
				}
				area := stripSourceArea(unit.entities)
				if area < bestArea {
					empty, selected, bestArea = unit, lines, area
				}
			}
		}
	}
	if len(selected) == 0 {
		if failure == nil {
			return empty, stripSourceError("排长与占地限制下没有可装配的炉排")
		}
		return empty, failure
	}
	b.all = append(b.all, empty.entities...)
	b.machineLines = append(b.machineLines, selected...)
	return empty, nil
}

func (b *builder) tryStripSourceRacks(ctx context.Context, smelter, chemical stripSourceStage, columns int, shortSouth, shortOutlet, thirdInGap bool, format, limit int) (stripUnit, []*line, error) {
	local, err := newBuilder(b.setting)
	if err != nil {
		return stripUnit{}, nil, err
	}
	local.generationCtx = ctx
	local.policy = &assemblyPolicy{density: densityStandard, mode: 4, groundRowGeometry: true, sharedSupply: true, neighborPacking: true}
	facts, err := loadAssemblyFacts()
	if err != nil {
		return stripUnit{}, nil, err
	}
	var a stripSourceRack
	if thirdInGap {
		six := smelter
		six.count = 6
		six.raw = exact.MustQuo(exact.Mul(smelter.raw, exact.Int(2)), exact.Int(3))
		six.outputs = []materialRate{exact.MustQuo(exact.Mul(smelter.outputs[0], exact.Int(2)), exact.Int(3))}
		a, err = local.buildStripSmeltBank(six, facts.geometry[1], 3, 3, false, true, shortOutlet)
	} else if columns == 3 {
		a, err = local.buildStripSmeltFold(ctx, smelter, facts.geometry[1])
	} else {
		a, err = local.buildStripSmeltBank(smelter, facts.geometry[1], columns, smelter.count-columns, shortSouth, true, shortOutlet)
	}
	if err != nil {
		return stripUnit{}, nil, err
	}
	first := a.line

	local.all = nil
	local.owner = chemical.owner
	g, ok := planShortMachineRack(chemical.production, chemical.recipe, local.setting, local.policy)
	if format == 1 {
		g, ok, err = local.ribbonChemicalRack(chemical.production, chemical.recipe)
	} else if ok {
		if format == 2 {
			g.paired = false
		}
		g, err = local.ribbonRackPitch(g, chemical.production)
	}
	if err != nil {
		return stripUnit{}, nil, err
	}
	if !ok {
		return stripUnit{}, nil, stripSourceError("化工厂没有可装配的三道实际料轨")
	}
	last, err := local.buildShortMachineRack(chemical.production, chemical.recipe, chemical.count, g)
	if err != nil {
		return stripUnit{}, nil, err
	}
	c, err := local.finishStripSourceRack(chemical, last, true, shortOutlet)
	if err != nil {
		return stripUnit{}, nil, err
	}
	dose := productionSprayItem(smelter.production)
	unit, err := local.placeSourceRacks(ctx, a, c, dose, exact.Add(smelter.dose, chemical.dose), limit)
	if err != nil {
		return stripUnit{}, nil, err
	}
	if thirdInGap {
		unit, err = local.fitStripThirdRow(ctx, unit, first, smelter, facts.geometry[1], limit)
		if err != nil {
			return stripUnit{}, nil, err
		}
	}
	root := unit.ports[len(unit.ports)-1].tip
	for _, line := range []*line{first, last} {
		line.coaterInput = root
		if err := local.annotateLineProductionRates(line); err != nil {
			return stripUnit{}, nil, err
		}
	}
	return unit, []*line{first, last}, nil
}

// stripSourcePlan checks the scaled configured dose and all actual recipe
// tracks against their original normative edges.
func stripSourcePlan(input *PreparedInput, owner, count, kind int, outputs []int) (stripSourceStage, error) {
	s := stripSourceStage{owner: owner, count: count}
	p := input.request.productions
	if owner < 0 || owner >= len(p) {
		return s, stripSourceError("产线下标越界")
	}
	s.production = p[owner]
	r, err := datasetRecipeForProduction(input.dataset, s.production)
	if err != nil {
		return s, err
	}
	s.recipe = r
	if s.production.MachineType != kind || s.production.MachineCount < count || len(r.Items) != 1 ||
		len(r.Results) != len(outputs) || recipeHasMachineRecycle(r) || s.production.Capacity == nil ||
		s.production.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad {
		return s, stripSourceError("配方没有相应的单原料满载实体")
	}
	nodes := map[int]string{}
	for _, node := range input.graph.Nodes {
		if node.Kind == "production" {
			nodes[node.ProductionIndex] = node.ID
		}
	}
	node := nodes[owner]
	if node == "" {
		return s, stripSourceError("缺少实际生产节点")
	}
	share := exact.Frac(int64(count), int64(s.production.MachineCount))
	rate := func(edgeside map[int]materialRate, item int, from, to, kind string) (materialRate, error) {
		want := edgeside[item]
		actual := exact.Zero()
		for _, e := range input.graph.Edges {
			if e.ItemID == item && e.FlowKind == kind && (from == "" || e.SourceNodeID == from) &&
				(to == "" || e.TargetNodeID == to) {
				actual = exact.Add(actual, edgeAmount(e))
			}
		}
		if !exact.IsPositive(want) || !exact.Equal(actual, want) {
			return exact.Zero(), stripSourceError(fmt.Sprintf("物料 %d 的规范边和配置毛流不一致", item))
		}
		return exact.Mul(want, share), nil
	}
	s.raw, err = rate(s.production.facts.ConfiguredGrossInputs, r.Items[0], "", node, "external-input")
	if err != nil {
		return s, err
	}
	s.dose, err = rate(s.production.facts.ConfiguredGrossInputs, productionSprayItem(s.production), "", node, "external-input")
	if err != nil {
		return s, err
	}
	for i, item := range r.Results {
		if nodes[outputs[i]] == "" {
			return s, stripSourceError("缺少产物真实下游")
		}
		flow, err := rate(s.production.facts.ConfiguredGrossOutputs, item, node, nodes[outputs[i]], "internal")
		if err != nil {
			return s, err
		}
		s.outputs = append(s.outputs, flow)
	}
	return s, nil
}

// The furnace pitch follows the actual model width. The belt anchors retain
// their arm offsets, and every intervening point follows its enclosing anchors.
func (b *builder) narrowStripSmelters(l *line) error {
	protos, err := b.machineDirectPrototypes([]int{l.info.MachineID})
	if err != nil {
		return err
	}
	yaw := int(l.machines[0].record.Yaw) / 90
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, box := range protos[0].boxes[yaw%4] {
		a, c := box.Bounds()
		lo, hi = min(lo, a[0]), max(hi, c[0])
	}
	pitch := math.Ceil(((hi-lo)/planarGridLength+0.43)*4) / 4
	original := math.Inf(1)
	for _, m := range l.machines[1:] {
		if step := m.a.x - l.machines[0].a.x; step > 1e-6 {
			original = min(original, step)
		}
	}
	if !finitePositive(pitch) || pitch >= original {
		return nil
	}
	offset := map[*placed]float64{}
	start := l.machines[0].a.x
	for _, m := range l.machines {
		col := math.Round((m.a.x - start) / original)
		dx := col * (pitch - original)
		offset[m] = dx
		m.a.x += dx
		m.b.x += dx
	}
	anchors := map[*placed]float64{}
	for _, p := range b.all {
		if p.record.ItemID < 2011 || p.record.ItemID > 2014 {
			continue
		}
		dx, ok := offset[p.input]
		belt := p.output
		if !ok {
			dx, ok = offset[p.output]
			belt = p.input
		}
		if !ok || belt == nil {
			return stripSourceError("熔炉臂缺少真实轨锚")
		}
		if prev, shared := anchors[belt]; shared && prev != dx {
			return stripSourceError("不同熔炉列引用同一带锚")
		}
		anchors[belt] = dx
		p.a.x += dx
		p.b.x += dx
	}
	for _, track := range [][]*placed{l.inputs[0], l.outputs[0]} {
		last, delta := 0, 0.
		for i, p := range track {
			move, ok := anchors[p]
			if !ok {
				continue
			}
			if i > last {
				a, c := track[last].a.x, p.a.x
				if c+move <= a+delta {
					return stripSourceError("压缩后轨锚发生逆序")
				}
				for j := last; j < i; j++ {
					jump := delta + (track[j].a.x-a)/(c-a)*(move-delta)
					track[j].a.x += jump
					track[j].b.x += jump
				}
			}
			last, delta = i, move
		}
		for _, p := range track[last:] {
			p.a.x += delta
			p.b.x += delta
		}
	}
	return nil
}

func (b *builder) finishStripSourceRack(s stripSourceStage, l *line, coated, shortOutlet bool) (stripSourceRack, error) {
	var result stripSourceRack
	if len(l.machines) != s.count || len(l.inputs) != 1 || len(l.outputs) != len(s.outputs) {
		return result, stripSourceError("局部机器轨缺失")
	}
	used := map[*placed]bool{}
	for _, p := range b.all {
		if p.record.ItemID >= 2011 && p.record.ItemID <= 2014 {
			used[p.input], used[p.output] = true, true
		}
	}
	keep := map[*placed]bool{}
	raw := l.inputs[0]
	first, last := -1, -1
	for i, p := range raw {
		if used[p] {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 1 {
		return result, stripSourceError("真实取料口缺少相邻带")
	}
	begin := first - 1
	if coated {
		if first < 3 {
			return result, stripSourceError("真实取料前缺少直线喷涂段")
		}
		coat := first - 2
		for coat > 1 && raw[first].a.x-raw[coat].a.x < 2.2 {
			coat--
		}
		begin = coat - 1
		host := raw[coat]
		c := b.make(2313, host.a.x, host.a.y, 0)
		c.record.OutputToSlot, c.record.InputFromSlot, c.record.OutputFromSlot, c.record.InputToSlot = 14, 15, 15, 14
		l.coaters = []*placed{c}
	}
	l.inputs[0] = raw[begin : last+1]
	l.inputs[0][len(l.inputs[0])-1].output = nil
	for _, p := range l.inputs[0] {
		keep[p] = true
	}
	in := l.inputs[0]
	in[0].record.Parameters = []int32{int32(s.recipe.Items[0]), beltRateLabel(s.raw)}
	result.unit.ports = append(result.unit.ports, stripPort{owner: s.owner, item: s.recipe.Items[0], input: true, coated: coated, rate: s.raw, tip: in[0], inner: in[1]})
	for i, track := range l.outputs {
		first, last := -1, -1
		for j, p := range track {
			if used[p] {
				if first < 0 {
					first = j
				}
				last = j
			}
		}
		if first < 0 {
			return result, stripSourceError("产物没有实际出料臂")
		}
		end := last + 2
		if shortOutlet && last > first {
			end = last + 1
		}
		track = track[first:min(len(track), end)]
		if len(track) < 2 {
			return result, stripSourceError("产物端缺少内侧带")
		}
		for _, p := range track {
			keep[p] = true
		}
		tip, inner := track[len(track)-1], track[len(track)-2]
		tip.output = nil
		tip.record.Parameters = []int32{int32(s.recipe.Results[i]), beltRateLabel(s.outputs[i])}
		l.outputs[i] = track
		result.unit.ports = append(result.unit.ports, stripPort{owner: s.owner, item: s.recipe.Results[i], rate: s.outputs[i], tip: tip, inner: inner})
	}
	l.output = l.outputs[0]
	for _, p := range b.all {
		if !surfaceIsBelt(p.record.ItemID) || keep[p] {
			result.unit.entities = append(result.unit.entities, p)
		}
	}
	l.all = result.unit.entities
	if err := validateLineSprayOrder(l); err != nil {
		return result, err
	}
	if err := validateLineMachineInserters(l, b.setting); err != nil {
		return result, err
	}
	result.line = l
	return result, nil
}

// placeSourceRacks searches only the relative pose of two already built racks.
// The exact sphere checks run before the first valid candidate is committed.
func (b *builder) placeSourceRacks(ctx context.Context, a, c stripSourceRack, item int, rate materialRate, limit int) (stripUnit, error) {
	type option struct {
		x, y           float64
		turn, area     int
		coaterDistance float64
	}
	var options []option
	lo, hi := bounds(a.unit.entities)
	shape, err := b.connectedBlockShape(ctx, &transportRow{}, a.unit.entities)
	if err != nil {
		return stripUnit{}, err
	}
	index := &packingIndex{}
	index.register(shape, 0, 0)
	var contours [4]packingContour
	for turn := range 4 {
		contours[turn], err = b.connectedBlockShape(ctx, &transportRow{}, c.unit.entities)
		if err != nil {
			return stripUnit{}, err
		}
		cl, ch := bounds(c.unit.entities)
		for x := math.Floor(lo.x-ch.x) - 2.; x <= math.Ceil(hi.x-cl.x)+2.; x += .5 {
			for y := math.Floor(lo.y-ch.y) - 2.; y <= math.Ceil(hi.y-cl.y)+2.; y += .5 {
				w := math.Ceil(max(hi.x, ch.x+x)-min(lo.x, cl.x+x)) + 1
				h := math.Ceil(max(hi.y, ch.y+y)-min(lo.y, cl.y+y)) + 1
				if w*h >= float64(limit) || max(w, h) > 2.5*min(w, h) {
					continue
				}
				ca, cc := a.line.coaters[0].a, c.line.coaters[0].a
				options = append(options, option{x, y, turn, int(w * h), math.Abs(ca.x-cc.x-x) + math.Abs(ca.y-cc.y-y)})
			}
		}
		rotatePlacedQuarter(c.unit.entities, 1)
	}
	sort.SliceStable(options, func(i, j int) bool {
		p, q := options[i], options[j]
		if p.area != q.area {
			return p.area < q.area
		}
		if (p.turn == 0) != (q.turn == 0) {
			return p.turn == 0
		}
		return p.coaterDistance < q.coaterDistance
	})
	var firstFailure error
	var bestPose option
	var bestDose []vector
	bestArea := limit
	checked := 0
	for _, p := range options {
		if err := ctx.Err(); err != nil {
			return stripUnit{}, err
		}
		if p.area >= bestArea || checked >= 90 {
			break
		}
		if !index.fits(ctx, contours[p.turn], p.x, p.y) {
			continue
		}
		checked++
		rotatePlacedQuarter(c.unit.entities, p.turn)
		shift(c.unit.entities, p.x, p.y, 0)
		b.all = append(slices.Clone(a.unit.entities), c.unit.entities...)
		b.owner = -1
		dose, err := b.joinStripDose(ctx, a.line.coaters[0], c.line.coaters[0], p.turn, bestArea, append(slices.Clone(a.unit.ports), c.unit.ports...))
		if firstFailure == nil && err != nil {
			firstFailure = err
		}
		if len(dose) != 0 {
			bestPose, bestDose, bestArea = p, dose, stripSourceArea(b.all)
		}
		shift(c.unit.entities, -p.x, -p.y, 0)
		rotatePlacedQuarter(c.unit.entities, (4-p.turn)%4)
	}
	if len(bestDose) == 0 {
		return stripUnit{}, stripSourceError(fmt.Sprintf("无更紧的实际接驳净空，首个校验结果 %v", firstFailure))
	}
	rotatePlacedQuarter(c.unit.entities, bestPose.turn)
	shift(c.unit.entities, bestPose.x, bestPose.y, 0)
	b.all = append(slices.Clone(a.unit.entities), c.unit.entities...)
	dose := b.byPath(bestDose)
	dose[0].record.Parameters = []int32{int32(item), beltRateLabel(rate)}
	ports := append(slices.Clone(a.unit.ports), c.unit.ports...)
	ports = append(ports, stripPort{owner: a.unit.ports[0].owner, item: item, input: true, rate: rate, tip: dose[0], inner: dose[1]})
	l, _ := bounds(b.all)
	shift(b.all, -l.x, -l.y, 0)
	return stripUnit{entities: b.all, ports: ports}, nil
}

func stripSourceArea(entities []*placed) int {
	l, h := bounds(entities)
	return int(math.Ceil(h.x-l.x-1e-7)+1) * int(math.Ceil(h.y-l.y-1e-7)+1)
}

// joinStripDose connects both original addon slots across a single dose belt.
// The first pair of nodes is an ordinary ground-level route entry.
func (b *builder) joinStripDose(ctx context.Context, a, c *placed, turn, limit int, ports []stripPort) ([]vector, error) {
	first := vector{a.a.x - 1, a.a.y, 1}
	offset := denseRotateVector(vector{x: -1}, turn)
	second := vector{c.a.x + offset.x, c.a.y + offset.y, 1}
	axis := denseRotateVector(vector{y: 1}, turn)
	tt := []struct{ p, d vector }{{first, vector{y: 1}}, {second, axis}}
	base := len(b.all)
	var failure error
	var best []vector
	for order := range 2 {
		from, to := tt[order], tt[1-order]
		for _, d := range []float64{1, -1} {
			for _, e := range []float64{1, -1} {
				lead := vector{from.p.x - d*from.d.x, from.p.y - d*from.d.y, 1}
				ground := vector{from.p.x - 2*d*from.d.x, from.p.y - 2*d*from.d.y, 0}
				entry := vector{from.p.x - 3*d*from.d.x, from.p.y - 3*d*from.d.y, 0}
				exit := vector{from.p.x + d*from.d.x, from.p.y + d*from.d.y, 1}
				tip := vector{to.p.x - e*to.d.x, to.p.y - e*to.d.y, 1}
				ways := [][]vector{
					{entry, ground, lead, from.p, exit, vector{exit.x, tip.y, 1}, tip, to.p},
					{entry, ground, lead, from.p, exit, vector{tip.x, exit.y, 1}, tip, to.p},
					{entry, ground, lead, from.p, exit, tip, to.p},
				}
				// A brief higher run can clear intermediate machines without
				// increasing the horizontal area. Hosts still use their original altitude.
				highA := vector{exit.x + d*from.d.x, exit.y + d*from.d.y, 2}
				highB := vector{tip.x - e*to.d.x, tip.y - e*to.d.y, 2}
				ways = append(ways, []vector{entry, ground, lead, from.p, exit, highA, highB, tip, to.p})
				for _, way := range ways {
					b.all = b.all[:base]
					path := stripDosePoints(way)
					if len(path) < 5 {
						continue
					}
					dose := b.byPath(path)
					area := stripSourceArea(b.all)
					if area >= limit {
						continue
					}
					allPorts := append(slices.Clone(ports), stripPort{input: true, tip: dose[0], inner: dose[1]})
					if err := validateStripSourceContinuation(ctx, b, allPorts); err == nil {
						best, limit = path, area
					} else if failure == nil {
						failure = err
					}
				}
			}
		}
	}
	b.all = b.all[:base]
	if len(best) > 0 {
		b.byPath(best)
	}
	return best, failure
}

func stripDosePoints(way []vector) []vector {
	result := []vector{way[0]}
	for i := 1; i < len(way); i++ {
		a, c := way[i-1], way[i]
		if flySamePoint(a, c) {
			continue
		}
		n := max(1, int(math.Ceil(math.Hypot(c.x-a.x, c.y-a.y)/1.55)))
		for k := 1; k <= n; k++ {
			f := float64(k) / float64(n)
			node := vector{a.x + f*(c.x-a.x), a.y + f*(c.y-a.y), a.z + f*(c.z-a.z)}
			for _, old := range result {
				if flySamePoint(node, old) {
					return nil
				}
			}
			result = append(result, node)
		}
	}
	return result
}

// Check one more real straight ground segment beyond each exposed endpoint.
// Those neighboring positions stay available to the parent layout.
func validateStripSourceContinuation(ctx context.Context, b *builder, ports []stripPort) error {
	type endpoint struct {
		tip, next *placed
		slot      int8
	}
	base := len(b.all)
	var restore []endpoint
	defer func() {
		for _, p := range restore {
			p.tip.output, p.tip.record.OutputToSlot = p.next, p.slot
		}
		b.all = b.all[:base]
	}()
	for _, p := range ports {
		tip, inner := p.tip, p.inner
		if tip == nil || inner == nil || tip.a.z != 0 || inner.a.z != 0 ||
			p.input && tip.output != inner || !p.input && (inner.output != tip || tip.output != nil) {
			return stripSourceError("外口的真实带向不符")
		}
		dx, dy := tip.a.x-inner.a.x, tip.a.y-inner.a.y
		distance := math.Hypot(dx, dy)
		if distance < 1e-6 {
			return stripSourceError("外口缺少可延伸方向")
		}
		probe := b.make(2000+b.setting.BeltLv, tip.a.x+dx/distance, tip.a.y+dy/distance, 0)
		if p.input {
			connect(probe, tip)
		} else {
			restore = append(restore, endpoint{tip, tip.output, tip.record.OutputToSlot})
			connect(tip, probe)
		}
	}
	return validateStripSourceGeometry(ctx, b)
}

func validateStripSourceGeometry(ctx context.Context, b *builder) error {
	rs, _, _, err := b.records()
	if err != nil {
		return err
	}
	lo, hi := bounds(b.all)
	w, h := int(math.Ceil(hi.x-lo.x))+1, int(math.Ceil(hi.y-lo.y))+1
	for i := range rs {
		rs[i].AreaIndex = 0
		rs[i].LocalOffset.X -= float32(lo.x)
		rs[i].LocalOffset.Y -= float32(lo.y)
		rs[i].LocalOffset2.X -= float32(lo.x)
		rs[i].LocalOffset2.Y -= float32(lo.y)
	}
	encoding := &surfaceEncoding{areas: []blueprint.Area{{Index: 0, ParentIndex: -1, AreaSegments: 200, Width: int16(w), Height: int16(h)}},
		plan: makeSurfacePlan("explicitTropic", 200, 0, -h/2, w, h)}
	for _, kind := range []RuleKind{RuleReferences, RulePastedSlots, RuleBeltDistance, RuleStaticColliders, RuleBeltCrossings, RuleBeltBuildingOccupancy, RuleInserterGeometry} {
		if _, err := executePlanetRule(ctx, kind, Request{}, encoding, rs); err != nil {
			return err
		}
	}
	return nil
}
