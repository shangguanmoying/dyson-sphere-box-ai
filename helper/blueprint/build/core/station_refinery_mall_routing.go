package build

import (
	"math"
	"slices"
)

// orientRefineryMallShortTracks 在可反向的独立同料轨中联合选择顺序和方向。
func (b *builder) orientRefineryMallShortTracks(nets []*periodicNetwork) {
	inputs := map[*placed]int{}
	for _, p := range b.all {
		if surfaceIsBelt(p.record.ItemID) && p.output != nil && surfaceIsBelt(p.output.record.ItemID) {
			inputs[p.output]++
		}
	}
	for _, net := range nets {
		if len(net.taps[0])+len(net.taps[1]) > 10 {
			b.orientIndependentPeriodicTracks([]*periodicNetwork{net})
			continue
		}
		refineryMallTrackOrder(net, inputs)
	}
}

type refineryMallStop struct {
	ends   [2]*placed
	rail   []*placed
	supply bool
}

func refineryMallTrackOrder(net *periodicNetwork, inputs map[*placed]int) {
	var stops []refineryMallStop
	for side, taps := range net.taps {
		for _, tap := range taps {
			head, tail := tap.tip, tap.sample
			if side == 0 {
				head, tail = tail, head
			}
			stop := refineryMallStop{ends: [2]*placed{head, tail}, supply: side == 0}
			if head != tail && inputs[head] == 0 && tail.output == nil {
				for p := head; p != nil && surfaceIsBelt(p.record.ItemID) && p.input == nil; p = p.output {
					if p != head && inputs[p] != 1 {
						break
					}
					stop.rail = append(stop.rail, p)
					if p == tail {
						break
					}
				}
				if len(stop.rail) < 2 || stop.rail[len(stop.rail)-1] != tail {
					stop.rail = nil
				}
			}
			stops = append(stops, stop)
		}
	}
	n := len(stops)
	if n == 0 {
		net.stops = periodicNetworkStops(net)
		return
	}
	sources := (1 << len(net.taps[0])) - 1
	type state struct {
		cost     float64
		previous int
	}
	dp := make([]state, (1<<n)*n*2)
	for i := range dp {
		dp[i].cost = math.Inf(1)
	}
	cell := func(mask, i, turn int) *state { return &dp[(mask*n+i)*2+turn] }
	for i, stop := range stops {
		if sources != 0 && !stop.supply {
			continue
		}
		for turn := range 2 {
			if turn > 0 && stop.rail == nil {
				continue
			}
			cost := 0.
			if net.key.boundary < 0 {
				cost = refineryMallTrackDistance(net.head, stop.ends[turn])
			}
			*cell(1<<i, i, turn) = state{cost, -1}
		}
	}
	for mask := 1; mask < 1<<n; mask++ {
		for from, first := range stops {
			for turn := range 2 {
				current := cell(mask, from, turn)
				if math.IsInf(current.cost, 1) {
					continue
				}
				for to, next := range stops {
					if mask&(1<<to) != 0 || !next.supply && mask&sources != sources {
						continue
					}
					for dir := range 2 {
						if dir > 0 && next.rail == nil {
							continue
						}
						value := current.cost + refineryMallTrackDistance(first.ends[1-turn], next.ends[dir])
						updated := cell(mask|1<<to, to, dir)
						if value < updated.cost {
							*updated = state{value, from*2 + turn}
						}
					}
				}
			}
		}
	}
	mask := (1 << n) - 1
	best, last := math.Inf(1), -1
	for i, stop := range stops {
		for turn := range 2 {
			value := cell(mask, i, turn).cost
			if net.key.boundary > 0 {
				value += refineryMallTrackDistance(stop.ends[1-turn], net.head)
			}
			if value < best {
				best, last = value, i*2+turn
			}
		}
	}
	if last < 0 {
		net.stops = periodicNetworkStops(net)
		return
	}
	ordered := make([][2]*placed, 0, n+1)
	for mask > 0 {
		i, turn := last/2, last%2
		stop := stops[i]
		if turn > 0 {
			reverse(stop.rail)
		}
		ordered = append(ordered, [2]*placed{stop.ends[turn], stop.ends[1-turn]})
		last = cell(mask, i, turn).previous
		mask &^= 1 << i
	}
	if net.key.boundary < 0 {
		ordered = append(ordered, [2]*placed{net.head, net.head})
	}
	slices.Reverse(ordered)
	if net.key.boundary > 0 {
		ordered = append(ordered, [2]*placed{net.head, net.head})
	}
	net.stops = ordered
}

func refineryMallTrackDistance(a, c *placed) float64 {
	dx, dy := math.Abs(a.a.x-c.a.x), math.Abs(a.a.y-c.a.y)
	return max(dx, dy) + .4*min(dx, dy)
}
