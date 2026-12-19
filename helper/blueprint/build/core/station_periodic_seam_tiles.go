package build

import (
	"context"
	"math"
)

// buildPeriodicSeamTileBlock 将真实单元平移进矩形网格，在本区只布单元内物料。
// 切面端点直接来自活的分拣器短轨，不经绕塔布线。
func (b *builder) buildPeriodicSeamTileBlock(ctx context.Context, plan periodicPlan) error {
	short := context.WithValue(ctx, periodicShortReachKey{}, .76)
	layouts := searchMachineDirectLayouts(short, plan.facts.prototypes, plan.wires, b.setting)
	var raw []machineDirectTerminal
	for _, r := range plan.routes {
		if r.from == nil {
			raw = append(raw, machineDirectTerminal{route: r, row: plan.facts.names[r.to], rate: r.rate})
		}
	}
	groups := periodicRawRailGroups(raw)
	compactCtx := context.WithValue(ctx, machineDirectCompactSearchKey{}, machineDirectCompactSearch{span: 12, groups: groups})
	compact := searchMachineDirectLayouts(compactCtx, plan.facts.prototypes, plan.wires, b.setting)
	type seed struct {
		layout machineDirectLayout
		rail   bool
	}
	var seeds []seed
	for _, l := range compact[:min(3, len(compact))] {
		seeds = append(seeds, seed{l, true})
	}
	for _, l := range layouts[:min(4, len(layouts))] {
		seeds = append(seeds, seed{l, false})
	}
	var best *builder
	score := math.Inf(1)
	for _, seed := range seeds {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		tile, err := b.buildPeriodicTile(ctx, plan, seed.layout, false, seed.rail)
		if err != nil {
			continue
		}
		for turn := range 2 {
			for _, gap := range []int{0, 1} {
				work := *b
				_, nets := work.periodicPlace(tile.clone(), plan.copies, periodicPacking{
					columns: max(1, (plan.copies+1)/2), gap: gap, rotation: turn, towerSide: 1,
				})
				if area := periodicEnvelope(work.all); area+float64(len(work.all)) >= score {
					continue
				}
				if err = work.connectPeriodicLocalTileNets(ctx, nets); err != nil {
					continue
				}
				records, _, _, err := work.records()
				if err != nil || checkPeriodicPlanar(ctx, records) != nil {
					continue
				}
				value := periodicEnvelope(work.all) + float64(len(work.all))
				if value < score {
					best, score = &work, value
				}
			}
		}
	}
	if best == nil {
		return periodicUnsupported("无法铺排无塔的局部重复单元")
	}
	b.all, b.machineLines, b.transportRoutes = best.all, best.machineLines, best.transportRoutes
	return nil
}

func (b *builder) connectPeriodicLocalTileNets(ctx context.Context, nets []*periodicNetwork) error {
	blocked, err := denseTransportObstacles(ctx, b.all)
	if err != nil {
		return err
	}
	index, err := b.newDenseRoutePortIndex(ctx)
	if err != nil {
		return err
	}
	lo, hi := bounds(b.all)
	env := &transportEnvironment{blocked: blocked, densePorts: index, compactSteps: periodicBeltSteps(),
		minimum: vector{math.Floor(lo.x) - 1, math.Floor(lo.y) - 1, 0},
		maximum: vector{math.Ceil(hi.x) + 1, math.Ceil(hi.y) + 1, 2},
	}
	for _, p := range b.all {
		if surfaceIsBelt(p.record.ItemID) {
			blockDenseBeltNode(env.blocked, p.a)
		}
	}
	for _, net := range nets {
		if net.key.boundary == 0 {
			if err = b.connectPeriodicNetwork(ctx, env, net); err != nil {
				return err
			}
		}
	}
	incoming := map[*placed]*placed{}
	for _, p := range b.all {
		if surfaceIsBelt(p.record.ItemID) && p.output != nil && surfaceIsBelt(p.output.record.ItemID) {
			incoming[p.output] = p
		}
	}
	for _, net := range nets {
		if net.key.boundary == 0 {
			continue
		}
		for _, r := range net.routes {
			if r.from == nil {
				p := r.machineEnds[1].input
				for incoming[p] != nil {
					p = incoming[p]
				}
				r.start = p
			} else {
				p := r.machineEnds[0].output
				for p.output != nil {
					p = p.output
				}
				r.end = p
			}
		}
	}
	return nil
}
