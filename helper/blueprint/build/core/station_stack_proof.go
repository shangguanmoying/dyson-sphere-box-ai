package build

// 文件职责：依据最终实体证明普通工序塔的逐段集装额度。
// 边界：不共享可变证据。规则阶段各自从同一冻结文档重建。

import (
	"fmt"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/stationfeed"
	"DysonSphereBox/utils/exact"
)

type stationStackBelt struct {
	entity  *placed
	index   int
	planned materialRate
}

type stationStackRoute struct {
	capacity materialRate
	belts    []stationStackBelt
}

type stationStackProof struct {
	routes       map[*transportRoute]stationStackRoute
	headCapacity map[*placed]materialRate
	beltRate     map[*placed]materialRate
}

// proveStationStackInputs 将已规划的机器毛份额绑定实际塔口、带及入料臂，
// 以独立蓝图记录重证。普通运输无需构造索引。
func (b *builder) proveStationStackInputs(records []blueprint.Building) (stationStackProof, error) {
	if b.setting.StationInputPilerLevel <= 1 {
		return stationStackProof{}, nil // 旧请求不构造或遍历塔集装证明。
	}

	var routes []*transportRoute
	for _, route := range b.transportRoutes {
		if route.stationStackInput {
			routes = append(routes, route)
		}
	}
	if len(routes) == 0 {
		return stationStackProof{}, nil
	}
	if b.policy == nil || b.policy.records != recordStationBlackbox || len(records) != len(b.all) {
		return stationStackProof{}, &blueprint.Error{Code: "GEN_E_STATION_PORT", Message: "塔集装证明缺少真实黑盒装配记录"}
	}
	indices := make(map[*placed]int, len(records))
	byIndex := make(map[int32]int, len(records))
	for i, p := range b.all {
		indices[p], byIndex[records[i].Index] = i, i
	}
	byHead := make(map[*placed]*stationTransportLink, len(b.stationLinks))
	for i := range b.stationLinks {
		link := &b.stationLinks[i]
		if !link.output {
			if byHead[link.head] != nil {
				return stationStackProof{}, &blueprint.Error{Code: "GEN_E_STATION_PORT", Message: "重复塔进料头"}
			}
			byHead[link.head] = link
		}
	}
	feeds := make([]stationfeed.FeedRat, 0, len(routes))
	for _, route := range routes {
		input, err := buildStationStackFeed(route, byHead[route.start], indices, records)
		if err != nil {
			return stationStackProof{}, err
		}
		feeds = append(feeds, input)
	}
	scenario := stationfeed.Scenario{StationPilerLevel: b.setting.StationInputPilerLevel}
	checked, err := stationfeed.VerifyDirectFeedsRat(records, &scenario, feeds)
	if err != nil {
		return stationStackProof{}, &blueprint.Error{Code: "GEN_E_STATION_PORT", Message: "专用塔集装进料终检失败：" + err.Error()}
	}
	proof := stationStackProof{map[*transportRoute]stationStackRoute{}, map[*placed]materialRate{}, map[*placed]materialRate{}}
	for i, result := range checked {
		route, feed := routes[i], feeds[i]
		bound := stationStackRoute{capacity: nil}
		for _, belt := range result.Belts {
			index := byIndex[belt.Index]
			entity := b.all[index]
			if _, exists := proof.beltRate[entity]; exists {
				return stationStackProof{}, transportAllocationError(route.edge, route.rate, "同一带不得重复使用塔集装额度")
			}
			planned := exact.MustQuo(exact.Mul(belt.ItemsPerMinute, route.rate), feed.TotalItemsPerMinute)
			bound.belts = append(bound.belts, stationStackBelt{entity, index, planned})
			proof.beltRate[entity] = planned
			if exact.IsPositive(belt.ItemsPerMinute) {
				bound.capacity = exact.MinCap(bound.capacity, exact.MustQuo(exact.Mul(belt.RatedItemsPerMinute, feed.TotalItemsPerMinute), belt.ItemsPerMinute))
			}
		}
		if !exact.IsPositive(bound.capacity) || exact.Cmp(route.rate, bound.capacity) > 0 {
			return stationStackProof{}, transportAllocationError(route.edge, route.rate, "专用塔口不能满足实际规划份额")
		}
		proof.routes[route], proof.headCapacity[route.start] = bound, bound.capacity
	}
	return proof, nil
}

func buildStationStackFeed(route *transportRoute, link *stationTransportLink, indices map[*placed]int, records []blueprint.Building) (stationfeed.FeedRat, error) {
	row := route.to
	if link == nil || link.tower != route.boundary || link.item != route.edge.ItemID || link.sprayRecycle != nil ||
		route.from != nil || row == nil || row.line == nil || row.info.Capacity == nil || row.count != len(row.line.machines) ||
		route.inputRole != recipeInputRole || len(route.filters) != 0 || route.machineEnds != [2]*placed{} || route.edge.FlowKind != "external-input" || !exact.Equal(link.rate, route.rate) {
		return stationfeed.FeedRat{}, transportAllocationError(route.edge, route.rate, "额外容量未绑定实际独占塔口、外供边和消费行")
	}
	i, ok := indices[link.tower]
	if !ok {
		return stationfeed.FeedRat{}, transportAllocationError(route.edge, route.rate, "塔实体缺失")
	}
	full := stationStackFullInput(route)
	if !exact.IsPositive(full) || !exact.IsPositive(route.rate) || exact.Cmp(route.rate, full) > 0 {
		return stationfeed.FeedRat{}, transportAllocationError(route.edge, route.rate, "进料份额超出机器配置毛需求")
	}
	feed := stationfeed.FeedRat{StationIndex: records[i].Index, Port: link.slot, ItemID: link.item, TotalItemsPerMinute: full}
	machines := make(map[*placed]bool, row.count)
	for _, p := range row.line.machines {
		machines[p] = true
	}
	for _, p := range row.line.all {
		if !machines[p.output] || p.input == nil || !surfaceIsBelt(p.input.record.ItemID) || p.record.ItemID < 2011 || p.record.ItemID > 2014 {
			continue
		}
		arm, aok := indices[p]
		target, tok := indices[p.output]
		if !aok || !tok {
			return stationfeed.FeedRat{}, transportAllocationError(route.edge, route.rate, "额定进料引用蓝图外消费者")
		}
		feed.Taps = append(feed.Taps, stationfeed.TapRat{SorterIndex: records[arm].Index, MachineIndex: records[target].Index, ItemsPerMinute: exact.MustQuo(full, exact.Int(int64(row.count)))})
	}
	if len(feed.Taps) != row.count {
		return stationfeed.FeedRat{}, transportAllocationError(route.edge, route.rate, fmt.Sprintf("需要每台机器恰有一个专用进料臂，得到 %d/%d", len(feed.Taps), row.count))
	}
	return feed, nil
}
