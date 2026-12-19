package build

// 文件职责：为分级消费物品保留生产行净出货、并行主带与规范份额之间的对应。
// 使用：公共行装配与路由工作集。边界：规范边的总额、来源及消费者保持，辅助段只参与实际运输。

import (
	"context"
	"fmt"
	"math/bits"
	"sort"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// cascadeSegmentKind 职责：标识级联的实体辅助段。使用：公共路由和机器接口核验。边界：不是规范 FlowKind。
const cascadeSegmentKind = "cascade-segment"

// cascadeTransportPlan 职责：收集参与分级的物品和公共路由段。使用：单候选装配。边界：终检证据随规范路线冻结。
type cascadeTransportPlan struct {
	items  []*cascadeTransportItem
	routes []*transportRoute
}

// cascadeTransportItem 职责：登记同物品的真实行出货和所有并行主带。使用：门、边界和容量分段。边界：外部补料不进入联合净出货主带。
type cascadeTransportItem struct {
	item    int
	sources []*transportRoute
	lanes   [][]*transportRoute
}

// cascadeTransportBinding 职责：记录规范份额的实际出货及跨门物理段。使用：路由收尾和冻结终检。边界：末段对外路线仍为原适配器对象。
type cascadeTransportBinding struct {
	source   *transportRoute
	upstream []*transportRoute
	target   *transportRoute
	// head 标识该规范份额进入的实体子通道，供末端交付按真实上游带去重。
	head *placed
}

// planCascadeTransport 职责：按行配置满负荷净出货和所选带宽划分平行容量。使用：过滤输出装配前。
// 边界：每个子通道保留完整消费顺序及所有来源，流量份额以精确分数等比分配，游戏内允许经共有消费口跨供。
func (b *builder) planCascadeTransport(ctx context.Context, rows []*transportRow) error {
	type outputPort struct {
		row  *transportRow
		item int
	}
	plan := &cascadeTransportPlan{}
	b.cascadeTransport = plan
	byItem := map[int]*cascadeTransportItem{}
	sourceByPort := map[outputPort]*transportRoute{}
	capacity := b.logistics.beltCapacity
	maximum := map[int]materialRate{}
	members := map[int]int{}
	for _, route := range b.transportRoutes {
		edge := route.edge
		if edge.ConsumptionTier == 0 || route.from == nil {
			continue
		}
		members[edge.ItemID]++
		if edge.ConsumptionOrder <= 0 || edge.ConsumptionTier < 1 || edge.ConsumptionTier > 3 || (edge.ConsumptionTier == 3) != (route.to == nil) {
			return transportAllocationError(edge, route.rate, "分级边的消费顺序或边界角色无效")
		}
		item := byItem[edge.ItemID]
		if item == nil {
			item = &cascadeTransportItem{item: edge.ItemID}
			byItem[edge.ItemID] = item
			plan.items = append(plan.items, item)
		}
		key := outputPort{row: route.from, item: edge.ItemID}
		source := sourceByPort[key]
		if source == nil {
			row := route.from
			net := exact.Sub(row.info.facts.ConfiguredGrossOutputs[edge.ItemID], row.info.facts.ConfiguredGrossInputs[edge.ItemID])
			maxRate := exact.Mul(net, exact.Frac(int64(row.count), int64(row.info.MachineCount)))
			if !exact.IsPositive(maxRate) || exact.Cmp(maxRate, capacity) > 0 {
				return transportAllocationError(edge, route.rate, "生产行的满负荷净出货超过子通道带宽或无效")
			}
			maximum[edge.ItemID] = exact.Add(maximum[edge.ItemID], maxRate)
			source = b.newCascadeRoute(edge.ItemID, row, &transportRow{owner: -1})
			sourceByPort[key] = source
			item.sources = append(item.sources, source)
		}
		source.rate = exact.Add(source.rate, route.rate)
	}
	for _, item := range plan.items {
		count := cascadeLaneCount(maximum[item.item], capacity)
		// 每个子通道都须保留规范份额及实体接头，超过建筑预算时尽早停止展开。
		if count <= 0 || count > generationBuildingBudget(ctx)/max(len(item.sources), members[item.item]) {
			return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: fmt.Sprintf("物品%d的等深并行级联超过本次建筑预算", item.item)}
		}
		item.lanes = make([][]*transportRoute, count)
	}
	// 真实行仅保留一个该物品净出货口。并行分配从净出货口之后开始。
	for _, row := range rows {
		outputs := row.outputs[:0]
		seen := map[int]bool{}
		for _, route := range row.outputs {
			if route.edge.ConsumptionTier == 0 {
				if sourceByPort[outputPort{row: row, item: route.edge.ItemID}] != nil {
					return transportAllocationError(route.edge, route.rate, "参与级联的生产行存在未分级的旁路出货")
				}
				outputs = append(outputs, route)
				continue
			}
			item := route.edge.ItemID
			if !seen[item] {
				seen[item] = true
				outputs = append(outputs, sourceByPort[outputPort{row: row, item: item}])
			}
		}
		row.outputs = outputs
	}
	canonical := make([]*transportRoute, 0, len(b.transportRoutes))
	for _, route := range b.transportRoutes {
		if err := ctx.Err(); err != nil {
			return err
		}
		if route.edge.ConsumptionTier == 0 || route.from == nil {
			canonical = append(canonical, route)
			continue
		}
		item := byItem[route.edge.ItemID]
		rate := exact.MustQuo(route.rate, exact.Int(int64(len(item.lanes))))
		for lane := range item.lanes {
			part := *route
			part.rate = rate
			part.cascade = &cascadeTransportBinding{source: sourceByPort[outputPort{row: part.from, item: item.item}]}
			item.lanes[lane] = append(item.lanes[lane], &part)
			canonical = append(canonical, &part)
		}
	}
	for _, item := range plan.items {
		for _, lane := range item.lanes {
			sort.SliceStable(lane, func(i, j int) bool {
				a, c := lane[i].edge, lane[j].edge
				if a.ConsumptionTier != c.ConsumptionTier {
					return a.ConsumptionTier < c.ConsumptionTier
				}
				return a.ConsumptionOrder < c.ConsumptionOrder
			})
		}
	}
	b.transportRoutes = canonical
	return nil
}

// cascadeLaneCount 职责：选择能够由完整二分树均衡的最少子通道。使用：按配置满负荷净量预留带宽。边界：所有叶有相同深度。
func cascadeLaneCount(maximum, capacity materialRate) int {
	required := rateCeilCount(exact.MustQuo(maximum, capacity))
	return 1 << bits.Len(uint(max(1, required)-1))
}

// newCascadeRoute 职责：登记待布线的真实辅助段。使用：出货汇合、主带或分支。边界：辅助身份只进入公共路由工作集。
func (b *builder) newCascadeRoute(item int, from, to *transportRow) *transportRoute {
	plan := b.cascadeTransport
	route := &transportRoute{
		edge: quant.FlowEdge{ID: fmt.Sprintf("cascade-segment:%d", len(plan.routes)), ItemID: item, FlowKind: cascadeSegmentKind},
		from: from, to: to,
	}
	plan.routes = append(plan.routes, route)
	return route
}

// cascadePhysicalRoutes 职责：返回全部辅助实体线路；使用：带尾保留和容量证据；边界：含装箱前已完成的短接。
func (b *builder) cascadePhysicalRoutes() []*transportRoute {
	if b.cascadeTransport == nil {
		return nil
	}
	return b.cascadeTransport.routes
}

// cascadeRoutingRoutes 职责：返回尚待接线的级联辅助段；使用：公共布线和端点距离评分；边界：已接段仍保留在实际级联链。
func (b *builder) cascadeRoutingRoutes() []*transportRoute {
	routes := b.cascadePhysicalRoutes()
	if !shortProductionBelts(b.generationCtx) {
		return routes
	}
	pending := make([]*transportRoute, 0, len(routes))
	for _, route := range routes {
		if !route.placedJoin {
			pending = append(pending, route)
		}
	}
	return pending
}
