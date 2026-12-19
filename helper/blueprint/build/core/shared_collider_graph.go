package build

import "DysonSphereBox/utils/exact"

// 文件职责：从严格解码后的实物连接重算单件、双件与四件三档货流。每个集装上游和下游分别核验。

import "slices"

type sharedColliderFeed struct {
	path     []int
	gate     int
	gateSlot int8
}

func (g *packedColliderNetwork) packedFeedToMerge(start, inputStack, rate int) (sharedColliderFeed, error) {
	var feed sharedColliderFeed
	upstream, piler, err := g.chain(start, packedHeavy, inputStack, exact.Int(int64(rate)))
	if err != nil {
		return feed, err
	}
	if len(upstream) == 0 || piler < 0 || g.claimed[piler] || g.records[piler].ItemID != packedPiler ||
		g.records[piler].ModelIndex != 257 || g.records[piler].InputToSlot != 1 || len(g.previous[piler]) != 1 ||
		g.records[upstream[len(upstream)-1]].OutputToSlot != 1 || !g.pilerPort(piler, 1, upstream[len(upstream)-1]) {
		return feed, packedColliderError("两级集装头的实物进带、模式或轴线不符")
	}
	g.claimed[piler] = true
	output, err := g.outlet(piler, 0)
	if err != nil {
		return feed, err
	}
	if !g.pilerPort(piler, 0, output) {
		return feed, packedColliderError("两级集装头的实物出带不符")
	}
	downstream, gate, err := g.chain(output, packedHeavy, inputStack*2, exact.Int(int64(rate)))
	if err != nil {
		return feed, err
	}
	if len(downstream) == 0 || gate < 0 || g.claimed[gate] || g.records[gate].ItemID != 2020 ||
		g.records[gate].ModelIndex != 38 || g.records[gate].FilterID != 0 ||
		len(g.previous[gate]) != 2 || !slices.Equal(g.records[gate].Parameters, []int32{0, 0, 0, 0, 0, 0}) {
		return feed, packedColliderError("两级集装头缺少无优先的实物双输入汇合")
	}
	slot := g.records[downstream[len(downstream)-1]].OutputToSlot
	if slot != 0 && slot != 2 {
		return feed, packedColliderError("两级集装头汇合槽无效")
	}
	return sharedColliderFeed{append(append(upstream, piler), downstream...), gate, slot}, nil
}

func (g *packedColliderNetwork) heavyFourTrunk(u *packedColliderUnitProof, heads []int) ([]int, error) {
	if len(heads) != 4 {
		return nil, packedColliderError("四件主干需要四路单件塔口")
	}
	if g.lowerHasBeltMerge(heads[0]) {
		return g.lowerFourBeltTrunk(u, heads)
	}
	first := make([]sharedColliderFeed, len(heads))
	var orderedGates []int
	inputs := map[int]map[int8]bool{}
	for i, head := range heads {
		feed, err := g.packedFeedToMerge(head, 1, packedPortCapacity)
		if err != nil {
			return nil, err
		}
		if inputs[feed.gate] == nil {
			inputs[feed.gate] = map[int8]bool{}
			orderedGates = append(orderedGates, feed.gate)
		}
		if inputs[feed.gate][feed.gateSlot] {
			return nil, packedColliderError("双件汇合输入重复")
		}
		inputs[feed.gate][feed.gateSlot] = true
		first[i] = feed
	}
	if len(orderedGates) != 2 {
		return nil, packedColliderError("第一段需要两个独立双件汇合")
	}
	second := map[int]sharedColliderFeed{}
	finalGate, finalSlot := -1, int8(-1)
	for _, gate := range orderedGates {
		if len(inputs[gate]) != 2 {
			return nil, packedColliderError("第一段汇合没有两条单件源")
		}
		g.claimed[gate] = true
		output, err := g.outlet(gate, 1)
		if err != nil {
			return nil, err
		}
		feed, err := g.packedFeedToMerge(output, 2, 2*packedPortCapacity)
		if err != nil {
			return nil, err
		}
		if finalGate >= 0 && (feed.gate != finalGate || feed.gateSlot == finalSlot) {
			return nil, packedColliderError("四件汇合需要同一实物和两个方向槽")
		}
		finalGate, finalSlot = feed.gate, feed.gateSlot
		second[gate] = feed
	}
	g.claimed[finalGate] = true
	u.merge = finalGate
	for _, feed := range first {
		path := append(append(feed.path, feed.gate), second[feed.gate].path...)
		u.feedRoutes = append(u.feedRoutes, path)
	}
	output, err := g.outlet(finalGate, 1)
	if err != nil {
		return nil, err
	}
	trunk, end, err := g.chain(output, packedHeavy, 4, exact.Mul(exact.Int(4), exact.Int(1800)))
	if err != nil {
		return nil, err
	}
	if len(trunk) == 0 || end >= 0 {
		return nil, packedColliderError("四件主干需要实物封尾")
	}
	return trunk, nil
}
