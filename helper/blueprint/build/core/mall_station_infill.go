package build

// 文件职责：在已经落位的小型制造组外缘和空隙中搜索单一物流塔，用真实塔体、料口和接线成本排位。

import (
	"context"
	"math"
	"math/bits"
	"slices"

	"DysonSphereBox/helper/blueprint/build/contract"
)

type mallTowerPosition struct {
	point      vector
	mask       uint16
	assignment []int
	score      float64
}

// mallTowerPositions 复用同一只读占位索引，保留外围中点，并扫描厂体内及接壤区域的整格位。
func (b *builder) mallTowerPositions(ctx context.Context, config contract.StationConfig, low, high, original vector, external []*periodicNetwork) ([]mallTowerPosition, error) {
	index, err := b.newDenseRoutePortIndex(ctx)
	if err != nil {
		return nil, err
	}
	footprint, err := prototypeLayoutFootprint(int16(config.StationID), b.models[config.StationID])
	if err != nil {
		return nil, err
	}
	var positions []mallTowerPosition
	seen := map[vector]bool{}
	add := func(point vector) {
		if seen[point] || ctx.Err() != nil {
			return
		}
		seen[point] = true
		width := math.Ceil(max(high.x, point.x+footprint[1].x)-min(low.x, point.x+footprint[0].x)) + 1
		height := math.Ceil(max(high.y, point.y+footprint[1].y)-min(low.y, point.y+footprint[0].y)) + 1
		score := width * height
		for _, net := range external {
			score += periodicNearestTapDistance(point, mallTowerTaps(net))
		}
		positions = append(positions, mallTowerPosition{point: point, score: score})
	}
	add(original)
	for x := math.Floor(low.x) - 4; x <= math.Ceil(high.x)+4; x++ {
		for y := math.Floor(low.y) - 4; y <= math.Ceil(high.y)+4; y++ {
			add(vector{x: x, y: y})
		}
	}
	rankMallTowerPositions(positions)
	integer := make([]mallTowerPosition, 0, len(positions))
	for _, p := range positions[:min(len(positions), 80)] {
		integer = append(integer, p)
	}
	for _, p := range integer {
		for _, dx := range []float64{-.5, 0, .5} {
			for _, dy := range []float64{-.5, 0, .5} {
				add(vector{x: p.point.x + dx, y: p.point.y + dy})
			}
		}
	}
	rankMallTowerPositions(positions)
	var ready []mallTowerPosition
	for _, candidate := range positions[:min(640, len(positions))] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		mask, err := b.periodicGroundPortsIndexed(ctx, candidate.point, config, index, len(external))
		if err != nil || bits.OnesCount16(mask) < len(external) {
			continue
		}
		assignment, distance := assignMallTowerSlots(candidate.point, external, mask)
		if len(assignment) != len(external) {
			continue
		}
		candidate.mask, candidate.assignment = mask, assignment
		var weightedDistance float64
		for _, net := range external {
			weightedDistance += periodicNearestTapDistance(candidate.point, mallTowerTaps(net))
		}
		candidate.score += 2*distance - weightedDistance
		ready = append(ready, candidate)
	}
	rankMallTowerPositions(ready)
	return ready, nil
}

func rankMallTowerPositions(positions []mallTowerPosition) {
	slices.SortStableFunc(positions, func(a, c mallTowerPosition) int {
		if a.score < c.score {
			return -1
		}
		if a.score > c.score {
			return 1
		}
		return 0
	})
}

func mallTowerTaps(net *periodicNetwork) []machineDirectPort {
	if net.key.boundary > 0 {
		return net.taps[0]
	}
	return net.taps[1]
}

// assignMallTowerSlots 由实际空闲槽建立最小成本指派。空行代表允许空置的槽。
func assignMallTowerSlots(point vector, nets []*periodicNetwork, mask uint16) ([]int, float64) {
	slots := make([]int, 0, 12)
	for i := range 12 {
		if mask&(1<<i) != 0 {
			slots = append(slots, i)
		}
	}
	if len(nets) == 0 || len(nets) > len(slots) {
		return nil, 0
	}
	costs := make([][]float64, len(slots))
	for i := range slots {
		costs[i] = make([]float64, len(slots))
		if i < len(nets) {
			for j, slot := range slots {
				taps := mallTowerTaps(nets[i])
				costs[i][j] = periodicNearestTapDistance(denseStationOuter(point, slot), taps)
			}
		}
	}
	match := minimumStationPortAssignment(costs)
	if match == nil {
		return nil, 0
	}
	score := 0.
	for i, j := range match[:len(nets)] {
		score += costs[i][j]
		match[i] = slots[j]
	}
	return match[:len(nets)], score
}

// cloneMallTowerTrial 在共享的已落位单元上建立独占的寻路图。失败试探不能污染下一个塔位的臂、带和规范份额。
func (b *builder) cloneMallTowerTrial(nets []*periodicNetwork) (*builder, []*periodicNetwork) {
	c := newFinalizationCloner()
	work := *b
	c.seedPlacedGraph(b.all)
	node := func(v *placed) *placed {
		return copyFinalizationPointer(c, v, c.buildPlaced)
	}
	route := func(v *transportRoute) *transportRoute {
		return copyFinalizationPointer(c, v, c.buildTransportRoute)
	}
	work.all = copyFinalizationSlice(c, b.all, node)
	work.machineLines = copyFinalizationSlice(c, b.machineLines, func(line *line) *line {
		return copyFinalizationPointer(c, line, c.buildLine)
	})
	work.transportRoutes = copyFinalizationSlice(c, b.transportRoutes, route)
	work.stationLinks = copyFinalizationSlice(c, b.stationLinks, c.buildStationTransportLink)
	work.logistics = copyFinalizationPointer(c, b.logistics, c.buildLogisticsSummary)
	cloned := make([]*periodicNetwork, len(nets))
	for i, net := range nets {
		copy := &periodicNetwork{key: net.key, routes: copyFinalizationSlice(c, net.routes, route)}
		for side, taps := range net.taps {
			for _, tap := range taps {
				copy.taps[side] = append(copy.taps[side], machineDirectPort{arm: node(tap.arm), sample: node(tap.sample), tip: node(tap.tip)})
			}
		}
		cloned[i] = copy
	}
	return &work, cloned
}

func (b *builder) connectInfillMallTower(ctx context.Context, config contract.StationConfig, low, high, original vector, nets, external []*periodicNetwork, profile int) error {
	positions, err := b.mallTowerPositions(ctx, config, low, high, original, external)
	if err != nil {
		return err
	}
	var best *builder
	bestScore := math.Inf(1)
	for _, position := range positions[:min(32, len(positions))] {
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, mode := range []periodicSeamMode{{routing: true, tight: true}, {routing: true, keepTangents: true}, {}} {
			for _, order := range []int{profile, (profile + 1) % 3, (profile + 2) % 3} {
				work, networks := b.cloneMallTowerTrial(nets)
				routeCtx := context.WithValue(ctx, periodicSeamModeKey{}, mode)
				assigned := map[*periodicNetwork]int{}
				for _, net := range networks {
					if net.key.boundary != 0 {
						assigned[net] = position.assignment[len(assigned)]
					}
				}
				if err := work.preparePeriodicStationPortsWithAssignment(ctx, config, position.point, networks, order, position.mask, assigned); err != nil {
					continue
				}
				if err := work.routePeriodicNetworks(routeCtx, networks, order); err != nil {
					continue
				}
				work.compactPeriodicTracks(ctx)
				score := periodicEnvelope(work.all) + float64(len(work.all))*2
				if score >= bestScore {
					continue
				}
				records, _, _, err := work.records()
				if err != nil || checkPeriodicPlanar(ctx, records) != nil {
					continue
				}
				best, bestScore = work, score
			}
		}
	}
	if best == nil {
		return mallUnsupported("凹角和内侧物流塔没有通过完整实体接线")
	}
	*b = *best
	return nil
}
