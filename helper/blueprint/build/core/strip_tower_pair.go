package build

import (
	"context"
	"math"
	"math/bits"
	"slices"
	"sort"

	"DysonSphereBox/helper/blueprint/build/contract"
)

type stripPairSites struct {
	positions [2]vector
	inventory [2][]stationItem
}
type stripTowerSite struct {
	at       vector
	distance []float64
	extra    float64
}
type stripTowerSiteScore struct {
	index int
	score float64
}
type stripStockPair struct {
	maskA, maskB, siteA, siteB int
	cost                       float64
}

func stripRegionArea(lo, hi vector, points ...vector) float64 {
	l, h := lo, hi
	for _, p := range points {
		l.x = min(l.x, p.x-4)
		l.y = min(l.y, p.y-4)
		h.x = max(h.x, p.x+4)
		h.y = max(h.y, p.y+4)
	}
	return (math.Ceil(h.x-l.x) + 1) * (math.Ceil(h.y-l.y) + 1)
}

// chooseStripTowerPair 从同一工艺组的全部实际端口选两座塔，物料槽和塔位同时参加评分。
// 每塔四类实际进出，另留曲速槽。带级与各路线独占的实际塔口由后续双射核实。
func (b *builder) chooseStripTowerPair(ctx context.Context, occupied *packingIndex, ports []stripPort, lo, hi vector, config contract.StationConfig) (stripPairSites, error) {
	ids := []int{1004, 1011, 1117, 1120, 1143, 1126}
	which := make([]int, len(ports))
	for i, p := range ports {
		index := slices.Index(ids, p.item)
		if index < 0 || p.input == (p.item == 1126) {
			return stripPairSites{}, stripFactoryError("区域塔收到错误方向的物料要求")
		}
		which[i] = 1 << index
	}
	begin := len(b.all)
	tower := b.createStation(vector{}, nil, config)
	shape, err := b.denseStationTowerContour(ctx, tower)
	clear(b.all[begin:])
	b.all = b.all[:begin]
	if err != nil {
		return stripPairSites{}, err
	}
	const weight = 5.
	baseArea := stripRegionArea(lo, hi)
	sites := []stripTowerSite{}
	for x := int(math.Floor(lo.x)) - 7; x <= int(math.Ceil(hi.x))+7; x++ {
		if ctx.Err() != nil {
			return stripPairSites{}, ctx.Err()
		}
		for y := int(math.Floor(lo.y)) - 7; y <= int(math.Ceil(hi.y))+7; y++ {
			if !occupied.fits(ctx, shape, float64(x), float64(y)) {
				continue
			}
			v := vector{float64(x), float64(y), 0}
			dist := make([]float64, len(ports))
			for k, p := range ports {
				a := stripForward(p.tip.a, stripPortExit(p), 1.6, p.tip.a.z)
				cost := math.Inf(1)
				for slot := range 12 {
					h := denseStationOuter(v, slot)
					d := vector{}
					if math.Abs(h.x-v.x) > math.Abs(h.y-v.y) {
						d.x = math.Copysign(1, h.x-v.x)
					} else {
						d.y = math.Copysign(1, h.y-v.y)
					}
					cost = min(cost, stripDistance(stripForward(h, d, 1.75, 0), a)+.25*stripDistance(h, p.tip.a))
				}
				dist[k] = cost
			}
			sites = append(sites, stripTowerSite{v, dist, stripRegionArea(lo, hi, v) - baseArea})
		}
	}
	if len(sites) < 2 {
		return stripPairSites{}, stripFactoryError("候选范围内可用塔位少于两个")
	}
	pick := func(mask, other int) []int {
		list := make([]stripTowerSiteScore, len(sites))
		for i, s := range sites {
			q := weight * s.extra
			for k, bit := range which {
				if mask&bit == 0 {
					continue
				}
				w := 1.
				if other&bit != 0 {
					w = .29
				}
				q += w * s.distance[k]
			}
			list[i] = stripTowerSiteScore{i, q}
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].score < list[j].score })
		diverse := map[[2]int]bool{}
		chosen := []int{}
		for _, q := range list {
			p := sites[q.index].at
			key := [2]int{int(math.Floor(p.x / 3.5)), int(math.Floor(p.y / 3.5))}
			if diverse[key] {
				continue
			}
			diverse[key] = true
			chosen = append(chosen, q.index)
			if len(chosen) == 42 {
				break
			}
		}
		return chosen
	}
	var choices []stripStockPair
	for a := 1; a < 64; a++ {
		if bits.OnesCount(uint(a)) != 4 {
			continue
		}
		for c := a + 1; c < 64; c++ {
			if a|c != 63 || bits.OnesCount(uint(c)) != 4 {
				continue
			}
			if ctx.Err() != nil {
				return stripPairSites{}, ctx.Err()
			}
			as, cs := pick(a, c), pick(c, a)
			candidates := []stripStockPair{}
			for _, i := range as {
				for _, j := range cs {
					o, p := sites[i], sites[j]
					if math.Hypot(o.at.x-p.at.x, o.at.y-p.at.y) < 25.2 {
						continue
					}
					cost := weight * (stripRegionArea(lo, hi, o.at, p.at) - baseArea)
					ca, cb := 0, 0
					for k, v := range which {
						da, db := o.distance[k], p.distance[k]
						if a&v == 0 {
							da = math.Inf(1)
						}
						if c&v == 0 {
							db = math.Inf(1)
						}
						if da < db {
							ca++
							cost += da
						} else {
							cb++
							cost += db
						}
					}
					cost += float64(max(0, ca-12)+max(0, cb-12)) * 15
					candidates = append(candidates, stripStockPair{a, c, i, j, cost})
				}
			}
			sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].cost < candidates[j].cost })
			choices = append(choices, candidates[:min(4, len(candidates))]...)
		}
	}
	sort.SliceStable(choices, func(i, j int) bool { return choices[i].cost < choices[j].cost })
	for _, q := range choices {
		pa, pc := sites[q.siteA].at, sites[q.siteB].at
		result := stripPairSites{positions: [2]vector{pa, pc}}
		for j, mask := range []int{q.maskA, q.maskB} {
			for bit, id := range ids {
				if mask&(1<<bit) != 0 {
					result.inventory[j] = append(result.inventory[j], stationItem{id: id, provide: id == 1126})
				}
			}
		}
		return result, nil
	}
	return stripPairSites{}, stripFactoryError("找不到满足实物塔距的区域库存和双塔位置")
}
