package build

// 文件职责：在真实寻路前，以塔面容量与局部端口间距排位重复布局。

import (
	"context"
	"math"
	"math/bits"
	"slices"
	"sort"

	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/utils/exact"
)

type periodicRankedPacking struct {
	tile     periodicTile
	packing  periodicPacking
	estimate float64
	mask     uint16
}

// periodicGroundPorts 核对塔体和径向接驳在同一物理场景的净空。不同份额分组共享结果。
func (b *builder) periodicGroundPorts(ctx context.Context, position vector, config contract.StationConfig) (uint16, error) {
	index, err := b.newDenseRoutePortIndex(ctx)
	if err != nil {
		return 0, err
	}
	return b.periodicGroundPortsIndexed(ctx, position, config, index, 1)
}

func (b *builder) periodicGroundPortsIndexed(ctx context.Context, position vector, config contract.StationConfig, index *denseRoutePortIndex, minSlots int) (uint16, error) {
	mask := uint16(0)
	for slot := range 12 {
		outer, inner := denseStationOuter(position, slot), denseStationInner(position, slot)
		if index.nodeClear(outer, nil) && index.spanClear(outer, inner[0]) && index.spanClear(inner[0], inner[1]) {
			mask |= 1 << slot
		}
	}
	if bits.OnesCount16(mask) < minSlots {
		return 0, nil
	}
	all, owner := b.all, b.owner
	b.owner = -1
	b.createStation(position, nil, config)
	records, _, _, err := b.records()
	b.all, b.owner = all, owner
	if err != nil {
		return 0, err
	}
	if err = newPlanarRuleEncoding().validateStaticColliders(ctx, records); err != nil {
		return 0, err
	}
	return mask, nil
}

// rankPeriodicPacking 使用已生成真实臂端的位置估价，不对候选赋予几何或物料通过证明。
func (b *builder) rankPeriodicPacking(work *builder, tower vector, nets []*periodicNetwork, config contract.StationConfig, mask uint16) (float64, bool) {
	items := map[int]bool{}
	ports := 0
	kindByItem := map[int]int{}
	slotOccupied := uint16(0)
	score := periodicEnvelope(work.all) + float64(len(work.all))
	for _, net := range nets {
		item, bound := net.key.item, net.key.boundary
		start := vector{}
		length := 0.
		if bound != 0 {
			ports++
			if kind := kindByItem[item]; kind != 0 && kind != bound {
				return 0, false
			}
			kindByItem[item] = bound
			items[item] = true
			rate := exact.Zero()
			for _, route := range net.routes {
				rate = exact.Add(rate, route.rate)
			}
			if exact.Cmp(rate, b.logistics.beltCapacity) > 0 {
				return 0, false
			}
			side := 1
			if bound > 0 {
				side = 0
			}
			best, slot := math.Inf(1), 0
			for candidate := range 12 {
				if mask&(1<<candidate) == 0 || slotOccupied&(1<<candidate) != 0 {
					continue
				}
				point := denseStationOuter(tower, candidate)
				distance := periodicNearestTapDistance(point, net.taps[side])
				if distance < best {
					best, slot = distance, candidate
				}
			}
			if !finitePositive(best) && best != 0 {
				return 0, false
			}
			slotOccupied |= 1 << slot
			start = denseStationOuter(tower, slot)
			score += 3
		} else if len(net.taps[0]) > 0 {
			start = net.taps[0][0].tip.a
		}
		for side := range 2 {
			if bound > 0 && side == 1 {
				break
			}
			left := slices.Clone(net.taps[side])
			for len(left) > 0 {
				best, chosen := math.Inf(1), 0
				for i, tap := range left {
					if d := periodicEstimatedDistance(start, tap.tip.a); d < best {
						best, chosen = d, i
					}
				}
				length += best
				start = left[chosen].sample.a
				left = append(left[:chosen], left[chosen+1:]...)
			}
		}
		score += length * .85
	}
	return score, ports <= 12 && stationCapacityAllows(config, len(items), b.warperStock, items)
}

func periodicNearestTapDistance(point vector, taps []machineDirectPort) float64 {
	best := math.Inf(1)
	for _, tap := range taps {
		best = min(best, periodicEstimatedDistance(point, tap.tip.a))
	}
	return best
}

func periodicEstimatedDistance(a, c vector) float64 {
	x, y := math.Abs(a.x-c.x), math.Abs(a.y-c.y)
	return max(x, y) + .35*min(x, y)
}

func sortPeriodicRankedPackings(choices []periodicRankedPacking) {
	sort.SliceStable(choices, func(i, j int) bool { return choices[i].estimate < choices[j].estimate })
}
