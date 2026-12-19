package build

// 文件职责：按实际取放点和配置毛流切带容量，并在每根生产连续带上绑定原规范边份额。

import (
	"context"
	"fmt"
	"slices"
	"sort"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

type periodicSeamTrackTap struct {
	periodicSeamTap
	track int
}

type periodicSeamFlow struct {
	edge      quant.FlowEdge
	remaining materialRate
}

func (b *builder) planPeriodicSeamNetworks(ctx context.Context, rails []periodicSeamRail) ([]*periodicNetwork, error) {
	covered := map[string]materialRate{}
	for _, r := range b.transportRoutes {
		covered[r.edge.ID] = exact.Add(covered[r.edge.ID], r.rate)
	}
	flows := map[int][]periodicSeamFlow{}
	external := map[int]int{}
	var order []int
	for _, edge := range b.flowGraph.Edges {
		left := exact.Sub(edgeAmount(edge), covered[edge.ID])
		if exact.Sign(left) < 0 {
			return nil, transportAllocationError(edge, left, "已有局部份额超过规范边")
		}
		if exact.Sign(left) <= 0 {
			continue
		}
		if len(flows[edge.ItemID]) == 0 {
			order = append(order, edge.ItemID)
		}
		flows[edge.ItemID] = append(flows[edge.ItemID], periodicSeamFlow{edge, left})
		switch edge.FlowKind {
		case "external-input":
			external[edge.ItemID] = -1
		case "target-output":
			external[edge.ItemID] = 1
		}
	}
	nodes := periodicSeamOwnerNodes(b.flowGraph)
	capacity := b.logistics.beltCapacity
	var networks []*periodicNetwork
	remove := map[*placed]bool{}
	for _, item := range order {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var sides [2][]periodicSeamTrackTap
		var indices []int
		for i, rail := range rails {
			if rail.item == item {
				indices = append(indices, i)
			}
		}
		// 同方向排序保持同一连续轨的取放顺序，优先相邻组件走同一容量带。
		mode, _ := ctx.Value(periodicSeamModeKey{}).(periodicSeamMode)
		sort.SliceStable(indices, func(i, j int) bool {
			a, c := rails[indices[i]].belts[0].a, rails[indices[j]].belts[0].a
			if mode.alternateRails {
				a.x, a.y = a.y, a.x
				c.x, c.y = c.y, c.x
			}
			if a.x != c.x {
				return a.x < c.x
			}
			return a.y < c.y
		})
		for _, i := range indices {
			side := 1
			if rails[i].output {
				side = 0
			}
			for _, tap := range rails[i].taps {
				sides[side] = append(sides[side], periodicSeamTrackTap{tap, i})
			}
		}
		boundary := external[item]
		if _, near := periodicNearMode(ctx); near {
			sides = nearestPeriodicRailOrder(sides, rails, boundary, capacity)
		}
		for len(sides[0])+len(sides[1]) > 0 {
			lengths, err := periodicSeamPartition(sides, boundary, capacity)
			if err != nil {
				return nil, periodicUnsupported(fmt.Sprintf("物品%d %s", item, err))
			}
			chunk := [2][]periodicSeamTrackTap{sides[0][:lengths[0]], sides[1][:lengths[1]]}
			net := &periodicNetwork{key: periodicNetworkKey{cell: len(networks), item: item, boundary: boundary}}
			net.routes, err = allocatePeriodicSeamFlow(chunk, boundary, flows[item], nodes)
			if err != nil {
				return nil, err
			}
			for side, list := range chunk {
				for i := 0; i < len(list); {
					j := i + 1
					track := list[i].track
					for j < len(list) && list[j].track == track {
						j++
					}
					rail := &rails[track]
					lo, hi := slices.Index(rail.belts, list[i].sample), slices.Index(rail.belts, list[j-1].sample)
					if lo < 0 || hi < lo {
						return nil, periodicUnsupported("容量段采样节点不在同一有向轨")
					}
					head, end := rail.belts[0], rail.belts[len(rail.belts)-1]
					last := j == len(list) && j < len(sides[side]) && sides[side][j].track == track
					if last {
						next := slices.Index(rail.belts, sides[side][j].sample)
						if next <= hi {
							return nil, periodicUnsupported("同一实际采样点不能跨两条物料带")
						}
						end = rail.belts[next-1]
						rail.belts = rail.belts[next:]
					}
					if side == 0 {
						for _, belt := range railBeforeSample(head, list[i].sample, b.all) {
							remove[belt] = true
						}
						head = list[i].sample
					} else if !last {
						for p := list[j-1].sample.output; p != nil; p = p.output {
							remove[p] = true
							if p == end {
								break
							}
						}
						end = list[j-1].sample
					}
					end.output = nil
					if side == 0 {
						net.taps[side] = append(net.taps[side], machineDirectPort{sample: head, tip: end})
					} else {
						net.taps[side] = append(net.taps[side], machineDirectPort{tip: head, sample: end})
					}
					i = j
				}
				sides[side] = sides[side][lengths[side]:]
			}
			networks = append(networks, net)
		}
		for _, flow := range flows[item] {
			if exact.IsPositive(exact.Abs(flow.remaining)) {
				return nil, transportAllocationError(flow.edge, flow.remaining, "没有真实传送带容量段核销此份额")
			}
		}
	}
	b.all = slices.DeleteFunc(b.all, func(p *placed) bool { return remove[p] })
	return networks, nil
}

func railBeforeSample(head, sample *placed, all []*placed) []*placed {
	var result []*placed
	for p := head; p != nil && p != sample && len(result) < len(all); p = p.output {
		result = append(result, p)
	}
	return result
}

// periodicSeamPartition 使用有效共同前缀和真实毛容量拆组；同一采样点上的多臂不可被分隔。
func periodicSeamPartition(sides [2][]periodicSeamTrackTap, boundary int, capacity materialRate) ([2]int, error) {
	type prefix struct {
		n    int
		rate materialRate
	}
	var fits [2][]prefix
	for side, taps := range sides {
		rate, gross := exact.Zero(), exact.Zero()
		for i, tap := range taps {
			rate = exact.Add(rate, tap.rate)
			gross = exact.Add(gross, tap.gross)
			if exact.Cmp(gross, capacity) > 0 {
				break
			}
			if i+1 < len(taps) && taps[i+1].sample == tap.sample {
				continue
			}
			fits[side] = append(fits[side], prefix{i + 1, rate})
		}
	}
	if boundary != 0 {
		side := 1
		if boundary > 0 {
			side = 0
		}
		n := [2]int{}
		if len(fits[side]) == 0 || len(sides[1-side]) != 0 {
			return n, fmt.Errorf("外部料带两侧角色或容量不符")
		}
		n[side] = fits[side][len(fits[side])-1].n
		return n, nil
	}
	for i := len(fits[0]) - 1; i >= 0; i-- {
		for j := len(fits[1]) - 1; j >= 0; j-- {
			if exact.Equal(fits[0][i].rate, fits[1][j].rate) {
				return [2]int{fits[0][i].n, fits[1][j].n}, nil
			}
		}
	}
	return [2]int{}, fmt.Errorf("没有同时满足供需和配置毛容量的同料切缝")
}

func allocatePeriodicSeamFlow(taps [2][]periodicSeamTrackTap, boundary int, flows []periodicSeamFlow, nodes map[int]string) ([]*transportRoute, error) {
	var left [2][]materialRate
	unassigned := exact.Zero()
	for side, list := range taps {
		for _, tap := range list {
			left[side] = append(left[side], tap.rate)
			unassigned = exact.Add(unassigned, tap.rate)
		}
	}
	if boundary == 0 {
		unassigned = exact.MustQuo(unassigned, exact.Int(2))
	}
	var result []*transportRoute
	for i := range flows {
		flow := &flows[i]
		for exact.IsPositive(flow.remaining) && exact.IsPositive(unassigned) {
			positions := [2]int{-1, -1}
			for side, id := range []string{flow.edge.SourceNodeID, flow.edge.TargetNodeID} {
				for j, tap := range taps[side] {
					if exact.IsPositive(left[side][j]) && nodes[tap.row.owner] == id {
						positions[side] = j
						break
					}
				}
			}
			if positions[0] < 0 && boundary != -1 || positions[1] < 0 && boundary != 1 {
				break
			}
			r := &transportRoute{edge: flow.edge, rate: flow.remaining, inputRole: recipeInputRole}
			for side, j := range positions {
				if j >= 0 {
					r.rate = exact.Min(r.rate, left[side][j])
				}
			}
			if j := positions[0]; j >= 0 {
				r.from, r.machineEnds[0] = taps[0][j].row, taps[0][j].arm
				left[0][j] = exact.Sub(left[0][j], r.rate)
			}
			if j := positions[1]; j >= 0 {
				r.to, r.machineEnds[1] = taps[1][j].row, taps[1][j].arm
				left[1][j] = exact.Sub(left[1][j], r.rate)
			}
			result = append(result, r)
			flow.remaining = exact.Sub(flow.remaining, r.rate)
			unassigned = exact.Sub(unassigned, r.rate)
		}
	}
	if exact.IsPositive(unassigned) {
		return nil, periodicUnsupported("同料容量段无法保持原生产者、消费者和规范边比例")
	}
	return result, nil
}
