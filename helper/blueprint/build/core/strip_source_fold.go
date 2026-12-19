package build

import (
	"context"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/utils/exact"
)

func (b *builder) buildStripSmeltBank(s stripSourceStage, conf geometry, columns, short int, shortSouth, coated, shortOutlet bool) (stripSourceRack, error) {
	b.all = nil
	b.owner = s.owner
	tracks, ok := planStandardSharedInputs(s.production, s.recipe, b.setting, true, false)
	if !ok || tracks.outerFeed {
		return stripSourceRack{}, stripSourceError("熔炉中间双轨没有已核验的臂槽")
	}
	tracks.sprayPrefix = 3
	seed := 2*columns - 1
	if short == columns || shortSouth {
		seed++
	}
	first, err := b.buildStandardSharedTracks(s.production, s.recipe, seed, conf, tracks)
	if err != nil {
		return stripSourceRack{}, err
	}
	// Leave unused actual seats vacant before recording the rack.
	dropped := map[*placed]bool{}
	for i, m := range first.machines {
		if !shortSouth && i%2 == 1 && i/2 >= short ||
			shortSouth && i%2 == 0 && i/2 < columns-short {
			dropped[m] = true
		}
	}
	first.machines = slices.DeleteFunc(first.machines, func(m *placed) bool { return dropped[m] })
	b.all = slices.DeleteFunc(b.all, func(p *placed) bool { return dropped[p] || dropped[p.input] || dropped[p.output] })
	if err = b.narrowStripSmelters(first); err != nil {
		return stripSourceRack{}, err
	}
	return b.finishStripSourceRack(s, first, coated, shortOutlet)
}

// buildStripSmeltFold uses two opposite rows and a rotated third row. Ore
// turns after the last pickup of the first two rows, while the third row's
// product feeds the first free node of their outgoing rail.
func (b *builder) buildStripSmeltFold(ctx context.Context, s stripSourceStage, conf geometry) (stripSourceRack, error) {
	dual, single := s, s
	dual.count, single.count = 6, 3
	dual.raw, single.raw = exact.MustQuo(exact.Mul(s.raw, exact.Int(2)), exact.Int(3)), exact.MustQuo(s.raw, exact.Int(3))
	dual.outputs, single.outputs = []materialRate{exact.MustQuo(exact.Mul(s.outputs[0], exact.Int(2)), exact.Int(3))}, []materialRate{exact.MustQuo(s.outputs[0], exact.Int(3))}
	a, err := b.buildStripSmeltBank(dual, conf, 3, 3, false, true, false)
	if err != nil {
		return stripSourceRack{}, err
	}
	c, err := b.buildStripSmeltBank(single, conf, 3, 0, false, false, false)
	if err != nil {
		return stripSourceRack{}, err
	}
	rotatePlacedQuarter(c.unit.entities, 2)
	aShape, err := b.connectedBlockShape(ctx, &transportRow{}, a.unit.entities)
	if err != nil {
		return stripSourceRack{}, err
	}
	cShape, err := b.connectedBlockShape(ctx, &transportRow{}, c.unit.entities)
	if err != nil {
		return stripSourceRack{}, err
	}
	packing := &packingIndex{}
	packing.register(aShape, 0, 0)
	inA, inC := a.line.inputs[0], c.line.inputs[0]
	outA, outC := a.line.outputs[0], c.line.outputs[0]
	x := inA[len(inA)-1].a.x - inC[0].a.x
	y := a.line.machines[1].a.y - c.line.machines[0].a.y
	initial := append(slices.Clone(a.unit.entities), c.unit.entities...)
	aTail, cTail := inA[len(inA)-1], outC[len(outC)-1]
	for _, gap := range []float64{3.5, 4, 4.5, 5, 5.5, 6} {
		for _, stagger := range []float64{0, .5, -.5, 1, -1, 1.5, -1.5} {
			if err := ctx.Err(); err != nil {
				return stripSourceRack{}, err
			}
			dx, dy := x+stagger, y+gap
			if !packing.fits(ctx, cShape, dx, dy) {
				continue
			}
			shift(c.unit.entities, dx, dy, 0)
			b.all = slices.Clone(initial)
			ore, prod, err := b.joinStripSmeltFold(ctx, aTail, inC[0], cTail, outA[0])
			if err != nil {
				return stripSourceRack{}, err
			}
			if len(ore) > 0 && len(prod) > 0 {
				a.line.inputs[0] = append(append(inA, ore...), inC...)
				a.line.outputs[0] = append(append(outC, prod...), outA...)
				a.line.output = a.line.outputs[0]
				a.line.machines = append(a.line.machines, c.line.machines...)
				a.line.all = b.all
				a.unit.entities = b.all
				a.unit.ports[0].rate, a.unit.ports[1].rate = s.raw, s.outputs[0]
				for i := range a.unit.ports {
					a.unit.ports[i].tip.record.Parameters[1] = beltRateLabel(a.unit.ports[i].rate)
				}
				if err := validateLineSprayOrder(a.line); err != nil {
					return stripSourceRack{}, err
				}
				if err := validateLineMachineInserters(a.line, b.setting); err != nil {
					return stripSourceRack{}, err
				}
				return a, nil
			}
			shift(c.unit.entities, -dx, -dy, 0)
		}
	}
	return stripSourceRack{}, stripSourceError("三排折线缺少两个独立地面收口")
}

func (b *builder) joinStripSmeltFold(ctx context.Context, oreFrom, oreTo, productFrom, productTo *placed) ([]*placed, []*placed, error) {
	return b.joinStripFoldAxes(ctx, oreFrom, oreTo, productFrom, productTo, vector{x: -1})
}

func (b *builder) joinStripFoldAxes(ctx context.Context, oreFrom, oreTo, productFrom, productTo *placed, side vector) ([]*placed, []*placed, error) {
	index, err := b.newDenseRoutePortIndex(ctx)
	if err != nil {
		return nil, nil, err
	}
	env := &transportEnvironment{densePorts: index}
	ore := ribbonGroundJoint(env, oreFrom, oreTo, vector{x: 1}, side)
	if len(ore) < 3 {
		return nil, nil, nil
	}
	first := b.byPath(ore[1 : len(ore)-1])
	connect(oreFrom, first[0])
	connect(first[len(first)-1], oreTo)
	index, err = b.newDenseRoutePortIndex(ctx)
	if err != nil {
		return nil, nil, err
	}
	env.densePorts = index
	prod := ribbonGroundJoint(env, productFrom, productTo, side, vector{x: 1})
	if len(prod) < 3 {
		oreFrom.output = nil
		return nil, nil, nil
	}
	second := b.byPath(prod[1 : len(prod)-1])
	connect(productFrom, second[0])
	connect(second[len(second)-1], productTo)
	return first, second, nil
}

// fitStripThirdRow is a separate layout from the parallel fold. The last
// three furnaces can enter a real chemical notch before the two rails join.
func (b *builder) fitStripThirdRow(ctx context.Context, unit stripUnit, a *line, s stripSourceStage, conf geometry, limit int) (stripUnit, error) {
	third := s
	third.count, third.raw, third.outputs = 3, exact.MustQuo(s.raw, exact.Int(3)), []materialRate{exact.MustQuo(s.outputs[0], exact.Int(3))}
	rack, err := b.buildStripSmeltBank(third, conf, 3, 0, false, false, false)
	if err != nil {
		return stripUnit{}, err
	}
	root, err := b.connectedBlockShape(ctx, &transportRow{}, unit.entities)
	if err != nil {
		return stripUnit{}, err
	}
	index := &packingIndex{}
	index.register(root, 0, 0)
	type pose struct {
		x, y       float64
		turn, area int
		join       float64
	}
	var poses []pose
	lo, hi := bounds(unit.entities)
	inA, outA := a.inputs[0], a.outputs[0]
	inB, outB := rack.line.inputs[0], rack.line.outputs[0]
	oreFrom, prodFrom := inA[len(inA)-1], outB[len(outB)-1]
	var shapes [4]packingContour
	for turn := range 4 {
		shapes[turn], err = b.connectedBlockShape(ctx, &transportRow{}, rack.unit.entities)
		if err != nil {
			return stripUnit{}, err
		}
		l, h := bounds(rack.unit.entities)
		for x := math.Floor(lo.x-h.x) - 1; x <= math.Ceil(hi.x-l.x)+1; x += .5 {
			for y := math.Floor(lo.y-h.y) - 1; y <= math.Ceil(hi.y-l.y)+1; y += .5 {
				w := math.Ceil(max(hi.x, h.x+x)-min(lo.x, l.x+x)-1e-7) + 1
				depth := math.Ceil(max(hi.y, h.y+y)-min(lo.y, l.y+y)-1e-7) + 1
				if w*depth >= float64(limit) {
					continue
				}
				cost := math.Abs(oreFrom.a.x-inB[0].a.x-x) + math.Abs(oreFrom.a.y-inB[0].a.y-y) +
					math.Abs(outA[0].a.x-prodFrom.a.x-x) + math.Abs(outA[0].a.y-prodFrom.a.y-y)
				if cost <= 26 {
					poses = append(poses, pose{x, y, turn, int(w * depth), cost})
				}
			}
		}
		rotatePlacedQuarter(rack.unit.entities, 1)
	}
	sort.SliceStable(poses, func(i, j int) bool {
		if poses[i].area != poses[j].area {
			return poses[i].area < poses[j].area
		}
		return poses[i].join < poses[j].join
	})
	entities := append(slices.Clone(unit.entities), rack.unit.entities...)
	checks := 0
	for _, p := range poses {
		if err := ctx.Err(); err != nil {
			return stripUnit{}, err
		}
		if checks >= 75 {
			break
		}
		if !index.fits(ctx, shapes[p.turn], p.x, p.y) {
			continue
		}
		checks++
		rotatePlacedQuarter(rack.unit.entities, p.turn)
		shift(rack.unit.entities, p.x, p.y, 0)
		b.all = slices.Clone(entities)
		ore, prod, err := b.joinStripFoldAxes(ctx, oreFrom, inB[0], prodFrom, outA[0], denseRotateVector(vector{x: 1}, p.turn))
		if err != nil {
			return stripUnit{}, err
		}
		if len(ore) > 0 && len(prod) > 0 && stripSourceArea(b.all) < limit && validateStripSourceContinuation(ctx, b, unit.ports) == nil {
			a.inputs[0] = append(append(inA, ore...), inB...)
			a.outputs[0] = append(append(outB, prod...), outA...)
			a.output = a.outputs[0]
			a.machines = append(a.machines, rack.line.machines...)
			a.all = b.all
			unit.entities = b.all
			unit.ports[0].rate, unit.ports[1].rate = s.raw, s.outputs[0]
			unit.ports[0].tip.record.Parameters[1], unit.ports[1].tip.record.Parameters[1] = beltRateLabel(s.raw), beltRateLabel(s.outputs[0])
			low, _ := bounds(b.all)
			shift(b.all, -low.x, -low.y, 0)
			if err := validateLineSprayOrder(a); err != nil {
				return stripUnit{}, err
			}
			if err := validateLineMachineInserters(a, b.setting); err != nil {
				return stripUnit{}, err
			}
			return unit, nil
		}
		oreFrom.output, prodFrom.output = nil, nil
		shift(rack.unit.entities, -p.x, -p.y, 0)
		rotatePlacedQuarter(rack.unit.entities, (4-p.turn)%4)
	}
	return stripUnit{}, stripSourceError("化工空档缺少第三排的两个实际净空收口")
}
