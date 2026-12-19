package build

import (
	"context"
	"slices"

	"DysonSphereBox/helper/blueprint/build/contract"
)

type periodicNearKey struct{}
type periodicNearPlan struct {
	seed       int
	columns    int
	rank       float64
	splitBanks bool
}

func periodicNearMode(ctx context.Context) (periodicNearPlan, bool) {
	value, ok := ctx.Value(periodicNearKey{}).(periodicNearPlan)
	return value, ok
}

// tryPeriodicNearPorts 只扩展含可直递末级的制造闭包，独立候选持有全部暂态实体。
func (b *builder) tryPeriodicNearPorts(ctx context.Context, input *PreparedInput, config contract.StationConfig, scope periodicJoinScope) bool {
	for _, mode := range []periodicNearPlan{
		{seed: 0, columns: 2, rank: 3, splitBanks: true},
		{seed: 0, columns: 2, rank: 7, splitBanks: false},
		{seed: 1, columns: 2, rank: 4, splitBanks: true},
	} {
		if ctx.Err() != nil {
			break
		}
		work, err := b.newCandidateBuilder()
		if err != nil {
			return false
		}
		policy := *b.policy
		policy.density = densityStandard
		work.policy = &policy
		work.flowGraph, work.logistics, work.generationCtx, work.warperStock = b.flowGraph, newLogisticsSummary(*b.flowGraph, b.setting), ctx, b.warperStock
		trial := context.WithValue(ctx, periodicNearKey{}, mode)
		trial = context.WithValue(trial, periodicSeamModeKey{}, periodicSeamMode{mergeLocal: true, tileBlock: true, trim: true})
		if err = work.buildPeriodicSeam(trial, input, config, scope); err != nil {
			continue
		}
		b.all, b.machineLines, b.transportRoutes, b.stationLinks = work.all, work.machineLines, work.transportRoutes, work.stationLinks
		b.zones, b.denseSpatial, b.connectedGlobalPower, b.surfaceBlocks = work.zones, work.denseSpatial, work.connectedGlobalPower, work.surfaceBlocks
		b.logistics.Checks = append(b.logistics.Checks, work.logistics.Checks...)
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "periodic-near-ports", Status: "passed",
			Message: "重复单元保留末级机对机直递，同料炉排按真实独立带端转向并就近接合"})
		return true
	}
	return false
}

// buildPeriodicNearTileBlock 优先保留产出末级的真实直递臂，再选紧凑的独立炉料取放端。
func (b *builder) buildPeriodicNearTileBlock(ctx context.Context, plan periodicPlan, near periodicNearPlan) error {
	terminal := map[*transportRow]bool{}
	for _, r := range plan.routes {
		if r.edge.FlowKind == "target-output" && r.from != nil {
			terminal[r.from] = true
		}
	}
	preferred := map[*transportRoute]bool{}
	wires := slices.Clone(plan.wires)
	for _, wire := range wires {
		if terminal[wire.route.to] {
			preferred[wire.route] = true
		}
	}
	if len(preferred) == 0 {
		return periodicUnsupported("制造闭包缺少可近接的末级内部边")
	}
	slices.SortStableFunc(wires, func(a, c machineDirectWire) int {
		if preferred[a.route] == preferred[c.route] {
			return 0
		}
		if preferred[a.route] {
			return -1
		}
		return 1
	})
	plan.wires = wires
	var raw []machineDirectTerminal
	for _, r := range plan.routes {
		if r.from == nil {
			raw = append(raw, machineDirectTerminal{route: r, row: plan.facts.names[r.to], rate: r.rate})
		}
	}
	short := context.WithValue(ctx, periodicShortReachKey{}, .76)
	compact := context.WithValue(short, machineDirectCompactSearchKey{}, machineDirectCompactSearch{span: 12, groups: periodicRawRailGroups(raw)})
	layouts := append(searchMachineDirectLayouts(compact, plan.facts.prototypes, wires, b.setting),
		searchMachineDirectLayouts(short, plan.facts.prototypes, wires, b.setting)...)
	type proposal struct {
		work   *builder
		score  float64
		links  int
		direct int
	}
	var proposals []proposal
	seen := map[[machineDirectMaxRows]machineDirectPose]bool{}
	for _, layout := range layouts {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		id := machineDirectRotationKey(layout.poses)
		if seen[id] {
			continue
		}
		seen[id] = true
		count := 0
		for i, l := range layout.links {
			if preferred[wires[i].route] && l.reach > 0 {
				count++
			}
		}
		if count == 0 {
			continue
		}
		for _, rail := range []bool{true, false} {
			for _, reverse := range []bool{false, true} {
				tile, err := b.buildPeriodicTile(ctx, plan, layout, reverse, rail)
				if err != nil {
					continue
				}
				work := *b
				_, nets := work.periodicPlace(tile, plan.copies, periodicPacking{columns: min(plan.copies, near.columns), gap: 0, towerSide: 1})
				if err = work.connectPeriodicLocalTileNets(ctx, nets); err != nil {
					continue
				}
				records, _, _, err := work.records()
				if err != nil || checkPeriodicPlanar(ctx, records) != nil {
					continue
				}
				proposals = append(proposals, proposal{&work, periodicEnvelope(work.all) + 2*float64(len(work.all)), count, layout.direct})
			}
		}
		if len(proposals) >= 16 {
			break
		}
	}
	if len(proposals) == 0 {
		return periodicUnsupported("末级直递及必要带端无法同区装配")
	}
	slices.SortStableFunc(proposals, func(a, c proposal) int {
		if a.links != c.links {
			return c.links - a.links
		}
		if a.direct != c.direct {
			return c.direct - a.direct
		}
		if a.score < c.score {
			return -1
		}
		if a.score > c.score {
			return 1
		}
		return 0
	})
	best := proposals[min(near.seed, len(proposals)-1)].work
	b.all, b.machineLines, b.transportRoutes = best.all, best.machineLines, best.transportRoutes
	return nil
}

func splitPeriodicNearBanks(group periodicSmelterBanks) [][]periodicSmelterBanks {
	parts := make([][]periodicSmelterBanks, 0, len(group.banks))
	for _, bank := range group.banks {
		piece := group
		piece.banks = [][]stationBankRow{bank}
		parts = append(parts, []periodicSmelterBanks{piece})
	}
	return parts
}
