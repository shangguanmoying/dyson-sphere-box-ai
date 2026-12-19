package build

import (
	"context"
	"math"
	"math/bits"
	"slices"

	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/utils/exact"
)

type refineryMallRouteHeightKey struct{}

// connectRefineryMallStations 把外部原料和双目标放入可核对的真实塔槽，再共用全厂实体物料路由。
func refineryMallBoundaryGroups(nets []*periodicNetwork, moved int) [2][]*periodicNetwork {
	var groups [2][]*periodicNetwork
	var targets []*periodicNetwork
	for _, net := range nets {
		if net.key.boundary < 0 {
			groups[0] = append(groups[0], net)
		} else if net.key.boundary > 0 {
			targets = append(targets, net)
		}
	}
	for i, net := range targets {
		side := 1
		if i == moved {
			side = 0
		}
		groups[side] = append(groups[side], net)
	}
	return groups
}

func (b *builder) connectRefineryMallStations(ctx context.Context, req Request, config contract.StationConfig, nets []*periodicNetwork, low, high vector, fixed *[2]vector) error {
	if fixed != nil {
		nets = splitRefineryMallRawSides(nets, *fixed, b.logistics.beltCapacity)
	}
	var external, raw, targets []*periodicNetwork
	for _, net := range nets {
		if net.key.boundary == 0 {
			continue
		}
		external = append(external, net)
		if net.key.boundary < 0 {
			raw = append(raw, net)
		} else {
			targets = append(targets, net)
		}
	}
	if len(raw) < 1 || len(targets) != 2 {
		return b.connectMallStations(ctx, config, low, high, nets, 1, false)
	}
	center := vector{x: math.Round((low.x + high.x) / 2), y: math.Round((low.y + high.y) / 2)}
	outer := [4]vector{{x: math.Floor(low.x) - 4, y: center.y}, {x: center.x, y: math.Floor(low.y) - 4}, {x: math.Ceil(high.x) + 4, y: center.y}, {x: center.x, y: math.Ceil(high.y) + 4}}
	type trial struct {
		positions [2]mallTowerPosition
		groups    [2][]*periodicNetwork
		score     float64
	}
	var candidates []trial
	if fixed != nil {
		for _, a := range []vector{(*fixed)[0], {x: (*fixed)[0].x + 1, y: (*fixed)[0].y}, {x: (*fixed)[0].x, y: (*fixed)[0].y - 1}} {
			for _, c := range []vector{(*fixed)[1], {x: (*fixed)[1].x + 1, y: (*fixed)[1].y}, {x: (*fixed)[1].x, y: (*fixed)[1].y - 1}} {
				minimum := math.Sqrt(float64(surfaceStationDistanceLimit(int16(config.StationID), int16(config.StationID)))) + .3
				if math.Hypot(a.x-c.x, a.y-c.y)*stationFieldGridMetres(ctx) < minimum {
					continue
				}
				am, err := b.periodicGroundPorts(ctx, a, config)
				if err != nil || am == 0 {
					continue
				}
				cm, err := b.periodicGroundPorts(ctx, c, config)
				if err != nil || cm == 0 {
					continue
				}
				for _, groups := range refineryMallStockPartitions(external, config, [2]uint16{am, cm}) {
					ar, as := assignMallTowerSlots(a, groups[0], am)
					cr, cs := assignMallTowerSlots(c, groups[1], cm)
					if ar == nil || cr == nil {
						continue
					}
					value := periodicEnvelope(b.all) + 4*(as+cs) + refineryMallTowerReach(a, groups[0]) + refineryMallTowerReach(c, groups[1])
					candidates = append(candidates, trial{
						positions: [2]mallTowerPosition{{point: a, mask: am, assignment: ar}, {point: c, mask: cm, assignment: cr}}, groups: groups, score: value})
				}
			}
		}
	}
	for moved := -1; fixed == nil && moved < len(targets); moved++ {
		groups := refineryMallBoundaryGroups(nets, moved)
		var options [2][]mallTowerPosition
		for i, group := range groups {
			type allowed map[int]bool
			items := allowed{}
			for _, net := range group {
				items[net.key.item] = true
			}
			if len(items) > config.ItemSlots || len(group) > 12 {
				continue
			}
			preferred := outer[i*2]
			points, err := b.mallTowerPositions(ctx, config, low, high, preferred, group)
			if err != nil {
				return err
			}
			for _, p := range outer {
				mask, err := b.periodicGroundPorts(ctx, p, config)
				if err != nil || mask == 0 {
					continue
				}
				assignment, cost := assignMallTowerSlots(p, group, mask)
				if assignment != nil {
					points = append(points, mallTowerPosition{point: p, mask: mask, assignment: assignment, score: cost})
				}
			}
			rankMallTowerPositions(points)
			options[i] = points[:min(14, len(points))]
		}
		for _, a := range options[0] {
			for _, c := range options[1] {
				distance := math.Hypot(a.point.x-c.point.x, a.point.y-c.point.y) * stationFieldGridMetres(ctx)
				if distance < math.Sqrt(float64(surfaceStationDistanceLimit(int16(config.StationID), int16(config.StationID))))+.3 {
					continue
				}
				width := max(high.x, a.point.x+4, c.point.x+4) - min(low.x, a.point.x-4, c.point.x-4) + 1
				height := max(high.y, a.point.y+4, c.point.y+4) - min(low.y, a.point.y-4, c.point.y-4) + 1
				candidates = append(candidates, trial{[2]mallTowerPosition{a, c}, groups, width*height + 3*(a.score+c.score)})
			}
		}
	}
	slices.SortStableFunc(candidates, func(a, c trial) int {
		if a.score < c.score {
			return -1
		}
		if a.score > c.score {
			return 1
		}
		return 0
	})
	var best *builder
	bestScore := math.Inf(1)
	var last error
	for _, choice := range candidates[:min(5, len(candidates))] {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		for _, strategy := range []struct {
			order  int
			height float64
		}{{1, 6}, {2, 6}} {
			order := strategy.order
			work, networks := b.cloneMallTowerTrial(nets)
			identities := map[*periodicNetwork]*periodicNetwork{}
			for i, net := range nets {
				identities[net] = networks[i]
			}
			valid := true
			routeCtx := context.WithValue(ctx, periodicSeamModeKey{}, periodicSeamMode{routing: true, tight: fixed != nil})
			routeCtx = context.WithValue(routeCtx, periodicNearKey{}, periodicNearPlan{})
			routeCtx = context.WithValue(routeCtx, refineryMallRouteHeightKey{}, strategy.height)
			for i, pos := range choice.positions {
				var group []*periodicNetwork
				slots := map[*periodicNetwork]int{}
				for j, original := range choice.groups[i] {
					net := identities[original]
					group = append(group, net)
					slots[net] = pos.assignment[j]
				}
				if err := work.preparePeriodicStationPortsWithAssignment(routeCtx, config, pos.point, group, order, pos.mask, slots); err != nil {
					last = err
					valid = false
					break
				}
			}
			if !valid {
				continue
			}
			if err := work.routePeriodicNetworks(routeCtx, networks, order); err != nil {
				last = err
				continue
			}
			work.trimMallUnusedEnds()
			work.compactPeriodicTracks(ctx)
			plain := context.WithValue(ctx, refineryMallKey{}, false)
			work.compactPeriodicNearTurns(plain)
			records, _, _, err := work.records()
			if err == nil {
				err = checkPeriodicPlanar(ctx, records)
			}
			if err == nil && req.SurfaceLayout != nil && req.SurfaceLayout.Mode != "planar" {
				work.mallOrientSurface(req.SurfaceLayout)
				err = work.checkRefineryMallSurface(ctx, req)
			}
			if err != nil {
				last = err
				continue
			}
			tighter, _ := work.cloneMallTowerTrial(nil)
			for pass := 0; pass < 3; pass++ {
				before := len(tighter.all)
				tighter.compactPeriodicNearTurns(ctx)
				if len(tighter.all) == before {
					break
				}
			}
			if len(tighter.all) < len(work.all) {
				probe, _ := tighter.cloneMallTowerTrial(nil)
				policy := *probe.policy
				policy.density = req.Density
				probe.policy = &policy
				if req.SurfaceLayout == nil || req.SurfaceLayout.Mode == "planar" ||
					probe.completeConnectedSurfacePower(ctx, req) == nil && probe.finishMachineDirectPacking(ctx, req) == nil {
					work = tighter
				}
			}
			score := periodicEnvelope(work.all) + 4*float64(len(work.all))
			if score < bestScore {
				best, bestScore = work, score
			}
		}
		if best != nil {
			break
		}
	}
	if best == nil {
		if last != nil {
			return last
		}
		return mallUnsupported("共用物料和双目标未找到真实双塔接驳")
	}
	*b = *best
	b.refineRefineryMallTracks(ctx, req)
	return nil
}

// splitRefineryMallRawSides 保留共享轨的不可拆性，只在同一外部物品的两侧实体轨可独立供料时拆真实塔口。
func splitRefineryMallRawSides(nets []*periodicNetwork, towers [2]vector, capacity materialRate) []*periodicNetwork {
	result := make([]*periodicNetwork, 0, len(nets))
	for _, net := range nets {
		if net.key.boundary >= 0 || len(net.taps[1]) < 3 {
			result = append(result, net)
			continue
		}
		children := [2]*periodicNetwork{{key: net.key}, {key: net.key}}
		sideByHead := map[*placed]int{}
		saving := 0.
		for _, tap := range net.taps[1] {
			a, c := periodicEstimatedDistance(towers[0], tap.tip.a), periodicEstimatedDistance(towers[1], tap.tip.a)
			side := 0
			if c < a {
				side = 1
			}
			sideByHead[tap.tip] = side
			children[side].taps[1] = append(children[side].taps[1], tap)
			saving += math.Abs(a - c)
		}
		if len(children[0].taps[1]) == 0 || len(children[1].taps[1]) == 0 || saving < 14 {
			result = append(result, net)
			continue
		}
		rates := [2]materialRate{}
		valid := true
		for _, r := range net.routes {
			side, known := sideByHead[r.end]
			if !known {
				valid = false
				break
			}
			children[side].routes = append(children[side].routes, r)
			rates[side] = exact.Add(rates[side], r.rate)
		}
		if !valid || exact.Sign(rates[0]) <= 0 || exact.Sign(rates[1]) <= 0 || exact.Cmp(exact.Max(rates[0], rates[1]), capacity) > 0 {
			result = append(result, net)
			continue
		}
		children[0].key.cell, children[1].key.cell = len(result), len(result)+1
		result = append(result, children[:]...)
	}
	return result
}

func refineryMallStockPartitions(nets []*periodicNetwork, config contract.StationConfig, ports [2]uint16) [][2][]*periodicNetwork {
	if len(nets) < 2 || len(nets) > 12 {
		return nil
	}
	var out [][2][]*periodicNetwork
	for mask := 1; mask < (1<<len(nets))-1; mask++ {
		if bits.OnesCount(uint(mask)) > bits.OnesCount16(ports[1]) || len(nets)-bits.OnesCount(uint(mask)) > bits.OnesCount16(ports[0]) {
			continue
		}
		var groups [2][]*periodicNetwork
		items := [2]map[int]bool{{}, {}}
		for i, net := range nets {
			side := mask >> i & 1
			groups[side] = append(groups[side], net)
			items[side][net.key.item] = true
		}
		if len(items[0]) <= config.ItemSlots && len(items[1]) <= config.ItemSlots {
			out = append(out, groups)
		}
	}
	return out
}

func refineryMallTowerReach(position vector, nets []*periodicNetwork) float64 {
	est := 0.
	for _, net := range nets {
		points := mallTowerTaps(net)
		sum := 0.
		for _, tap := range points {
			sum += min(periodicDistance(position, tap.tip.a), periodicDistance(position, tap.sample.a))
		}
		if len(points) > 0 {
			est += sum / float64(len(points))
		}
	}
	return est
}

func (b *builder) checkRefineryMallSurface(ctx context.Context, req Request) error {
	encoding, err := b.prepareSurfaceEncodingContext(ctx, req.SurfaceLayout)
	if err != nil {
		return err
	}
	records, _, _, err := b.records()
	if err != nil {
		return err
	}
	if err = encoding.applyRecords(b.all, records); err != nil {
		return err
	}
	_, err = b.validateNativeSurfaceCandidates(ctx, req, encoding, records)
	return err
}
