package build

import "DysonSphereBox/utils/exact"

// 文件职责：装配及独立证明同物料的双段集装带汇流。单件塔口仍各自受额定带速约束。

func (b *builder) lowerColliderBeltMerge(center vector, sources [2]*placed) *placed {
	joint := b.make(2003, center.x, center.y, center.z)
	for _, source := range sources {
		outlet := b.make(2003, source.a.x+1.5, source.a.y, source.a.z)
		outlet.input, outlet.record.InputFromSlot = source, 0
		b.joinCompactColliderBelts(outlet, joint)
	}
	return joint
}

// lowerHasBeltMerge 在不认领载荷前识别首个接头；完整路径及两个阶段的输入均另行证明。
func (g *packedColliderNetwork) lowerHasBeltMerge(head int) bool {
	for count := 0; count < len(g.records) && head >= 0; count++ {
		record := g.records[head]
		switch record.ItemID {
		case 2003:
			if len(g.previous[head]) > 1 {
				return true
			}
			head = int(record.OutputObjIdx)
		case packedPiler:
			out, err := g.outlet(head, 0)
			if err != nil {
				return false
			}
			head = out
		default:
			return false
		}
	}
	return false
}

// lowerBeltPath 在实际双输入带节停止或从已证明的汇合开始。每条支链都逐节认领，禁止额外注入。
func (g *packedColliderNetwork) lowerBeltPath(start, packets, flow int, joinedStart, stopAtJoin bool) ([]int, int, error) {
	var path []int
	for node := start; node >= 0; node = int(g.records[node].OutputObjIdx) {
		record := g.records[node]
		if record.ItemID != 2003 {
			return path, node, nil
		}
		inbound := g.previous[node]
		if len(path) > 0 && stopAtJoin && len(inbound) == 2 {
			return path, node, nil
		}
		if g.claimed[node] || len(g.inputArms[node]) != 0 || len(path) == 0 && len(inbound) != 0 && !joinedStart ||
			len(path) != 0 && (len(inbound) != 1 || inbound[0] != path[len(path)-1] ||
				record.InputObjIdx >= 0 && int(record.InputObjIdx) != inbound[0]) {
			return nil, -1, packedColliderError("集装带支路含未验证汇入、循环或重复认领")
		}
		if len(path) == 0 && joinedStart && (len(inbound) != 2 || record.InputObjIdx >= 0) {
			return nil, -1, packedColliderError("集装带汇合存在额外实体输入")
		}
		g.claimed[node] = true
		g.ratings[node] = packedColliderBelt{packedHeavy, packets, exact.Int(int64(flow))}
		path = append(path, node)
	}
	return path, -1, nil
}

func (g *packedColliderNetwork) lowerFeedFromPiler(start, packetSize, rate int, joinedStart bool) (sharedColliderFeed, error) {
	var feed sharedColliderFeed
	upstream, piler, err := g.lowerBeltPath(start, packetSize, rate, joinedStart, false)
	if err != nil {
		return feed, err
	}
	if len(upstream) == 0 || piler < 0 || g.claimed[piler] || g.records[piler].ItemID != packedPiler ||
		g.records[piler].ModelIndex != 257 || g.records[piler].InputToSlot != 1 || len(g.previous[piler]) != 1 {
		return feed, packedColliderError("集装带汇合缺少实际集装机")
	}
	entry := upstream[len(upstream)-1]
	if g.records[entry].OutputToSlot != 1 || !g.pilerPort(piler, 1, entry) {
		return feed, packedColliderError("集装带入口接槽错误")
	}
	g.claimed[piler] = true
	out, err := g.outlet(piler, 0)
	if err != nil || !g.pilerPort(piler, 0, out) {
		return feed, packedColliderError("集装带出口接槽错误")
	}
	downstream, join, err := g.lowerBeltPath(out, packetSize*2, rate, false, true)
	if err != nil || len(downstream) == 0 || join < 0 || g.records[join].ItemID != 2003 {
		return feed, packedColliderError("集装后的同料带未进入双输入汇点")
	}
	slot := g.records[downstream[len(downstream)-1]].OutputToSlot
	if slot < 1 || slot > 3 {
		return feed, packedColliderError("实物带汇合槽不在 1 至 3")
	}
	return sharedColliderFeed{append(append(upstream, piler), downstream...), join, slot}, nil
}

func (g *packedColliderNetwork) lowerFourBeltTrunk(u *packedColliderUnitProof, heads []int) ([]int, error) {
	groups := map[int][]sharedColliderFeed{}
	var order []int
	for _, head := range heads {
		feed, err := g.lowerFeedFromPiler(head, 1, packedPortCapacity, false)
		if err != nil {
			return nil, err
		}
		if len(groups[feed.gate]) == 0 {
			order = append(order, feed.gate)
		}
		groups[feed.gate] = append(groups[feed.gate], feed)
	}
	if len(order) != 2 {
		return nil, packedColliderError("四路单件需分成两个实物双件汇点")
	}
	var second []sharedColliderFeed
	for _, junction := range order {
		feeds := groups[junction]
		if len(feeds) != 2 || feeds[0].gateSlot == feeds[1].gateSlot {
			return nil, packedColliderError("双件带汇合缺少独立输入槽")
		}
		joined, err := g.lowerFeedFromPiler(junction, 2, 2*packedPortCapacity, true)
		if err != nil {
			return nil, err
		}
		second = append(second, joined)
		for _, feed := range feeds {
			u.feedRoutes = append(u.feedRoutes, append(feed.path, joined.path...))
		}
	}
	if second[0].gate != second[1].gate || second[0].gateSlot == second[1].gateSlot {
		return nil, packedColliderError("四件主干未由不同槽位汇入同一个带节")
	}
	u.merge = second[0].gate
	trunk, end, err := g.lowerBeltPath(u.merge, 4, 4*packedPortCapacity, true, false)
	if err != nil || end >= 0 || len(trunk) == 0 {
		return nil, packedColliderError("四件实物带汇合未直接到达纯料主干")
	}
	return trunk, nil
}
