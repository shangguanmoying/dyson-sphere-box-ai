package build

// 文件职责：在同物品净供给上装配实体级联门、并行分供和消费出口。
// 使用：机器行及原优先补料口创建后、各模式附件布局前。边界：对外出货只从最后一级溢流进入本模式边界。

import (
	"context"
	"fmt"

	"DysonSphereBox/utils/exact"
)

// cascadeDemand 职责：累计同一优先消费口在当前带的份额。使用：单根主带的级联顺序。边界：不同用途、补料槽和边界分别接入。
type cascadeDemand struct {
	routes []*transportRoute
	rate   materialRate
}

// cascadeLaneDemands 职责：合并同一实际消费口的多个规范来源。使用：每个通道的门数规划。边界：模式边界始终保留原份额对象。
func cascadeLaneDemands(routes []*transportRoute) []cascadeDemand {
	type port struct {
		row   *transportRow
		role  productionInputRole
		order int
	}
	demands := []cascadeDemand{}
	byPort := map[port]int{}
	for _, route := range routes {
		key := port{route.to, route.inputRole, route.edge.ConsumptionOrder}
		index, found := byPort[key]
		if !found || route.to == nil {
			index = len(demands)
			byPort[key] = index
			demands = append(demands, cascadeDemand{})
		}
		demand := &demands[index]
		demand.routes = append(demand.routes, route)
		demand.rate = exact.Add(demand.rate, route.rate)
	}
	return demands
}

// cascadeGateUnit 职责：用共同槽位原型装配一个分配或下料门。使用：级联布局前。边界：不把槽内带当作可裁剪运输尾带。
func (b *builder) cascadeGateUnit(ctx context.Context, spec splitterGateSpec, item int) (*splitterGateAssembly, denseSpatialUnit, error) {
	b.owner = -1
	gate, err := b.buildSplitterGate(ctx, spec)
	if err != nil {
		return nil, denseSpatialUnit{}, err
	}
	ports := []denseStreetPort{{item: item, input: true, head: gate.input[0], inner: gate.input[1]}}
	for _, slot := range gate.outputSlots {
		nodes := gate.outputs[slot]
		ports = append(ports, denseStreetPort{item: item, head: nodes[len(nodes)-1], inner: nodes[len(nodes)-2]})
	}
	return gate, denseSpatialUnit{entities: gate.entities, ports: ports}, nil
}

// setCascadeOutlet 职责：将真实槽口带链作为一段全局路线的固定前缀。使用：门输出路由。边界：寻路从离壳带头继续，不重写槽内连接。
func setCascadeOutlet(route *transportRoute, path []*placed) {
	route.start = path[0]
	route.routingEntry = path[len(path)-1]
	route.path = append([]*placed(nil), path...)
	route.start.record.Parameters = []int32{int32(route.edge.ItemID), beltRateLabel(route.rate)}
}

// cascadeOverflowFloor 职责：从真实相连的两个级联门槽取得续接带的稳定下界。使用：密铺和普通共用寻路。
// 边界：只限制优先门之间的溢流，净供给进脊柱和最后出货仍可降到边界要求的高度。
func cascadeOverflowFloor(route *transportRoute) float64 {
	if route.edge.FlowKind != cascadeSegmentKind || route.start == nil || route.end == nil {
		return 0
	}
	out, in := route.start.splitterPortLink, route.end.splitterPortLink
	if out == nil || in == nil || out.input || !in.input || !out.assembly.priorityOutput || !in.assembly.priorityOutput ||
		len(out.assembly.outputSlots) != 2 || out.slot != out.assembly.outputSlots[1] {
		return 0
	}
	return max(out.nodes[0].a.z, in.nodes[len(in.nodes)-1].a.z)
}

// prepareCascadeTransport 职责：按消费顺位串联优先门，以同物品完整消费序列构造各并行主带。
// 使用：公共行装配。边界：辅助路线不登记外部端口，所有真实门和连接参加空间解算。
func (b *builder) prepareCascadeTransport(ctx context.Context, units []denseSpatialUnit) ([]denseSpatialUnit, error) {
	plan := b.cascadeTransport
	if plan == nil {
		return units, nil
	}
	spec, err := cascadeSplitterGateSpec(cascadeModel(ctx))
	if err != nil {
		return nil, err
	}
	junction := &transportRow{owner: -1}
	for _, item := range plan.items {
		heads := make([]*placed, len(item.lanes))
		parts := make(map[*transportRoute][][]*transportRoute, len(item.sources))
		for _, source := range item.sources {
			parts[source] = make([][]*transportRoute, len(item.lanes))
		}
		for i, lane := range item.lanes {
			var joins []*transportRoute
			var pending []*placed
			left := exact.Zero()
			for _, route := range lane {
				left = exact.Add(left, route.rate)
				source := route.cascade.source
				parts[source][i] = append(parts[source][i], route)
			}
			demands := cascadeLaneDemands(lane)
			for n, demand := range demands {
				route := demand.routes[0]
				inside := route.to != nil
				outlet := pending
				// 使用真实分流门按顺序截取需求。最后一个出口直接接续，避免虚构空载出口。
				if inside || len(pending) == 0 || n+1 < len(demands) {
					next := spec
					next.priorityOutput = inside
					if n+1 == len(demands) {
						next.outputs = next.outputs[:1]
					}
					gate, unit, err := b.cascadeGateUnit(ctx, next, item.item)
					if err != nil {
						return nil, err
					}
					units = append(units, unit)
					if len(pending) == 0 {
						heads[i] = gate.input[0]
					} else {
						join := b.newCascadeRoute(item.item, junction, junction)
						join.rate, join.end = left, gate.input[0]
						setCascadeOutlet(join, pending)
						joins = append(joins, join)
					}
					outlet = gate.outputs[next.outputs[0]]
					if len(next.outputs) > 1 {
						pending = gate.outputs[next.outputs[1]]
					}
				}
				if inside {
					feed := b.newCascadeRoute(item.item, junction, route.to)
					feed.rate = demand.rate
					feed.end = route.to.inputEndpoint(item.item, route.inputRole)
					if route.priorityInput != nil {
						feed.end = route.priorityInput
					}
					if feed.end == nil {
						return nil, transportAllocationError(route.edge, route.rate, "级联下料缺少实际消费口")
					}
					setCascadeOutlet(feed, outlet)
					for _, part := range demand.routes {
						if part.priorityInput != route.priorityInput {
							return nil, transportAllocationError(part.edge, part.rate, "共享净供给不能同时接到两个补料优先槽")
						}
						part.cascade.target = feed
						part.end = feed.end
					}
				} else {
					setCascadeOutlet(route, outlet)
					route.boundary = route.start
					route.cascade.target = route
				}
				for _, part := range demand.routes {
					part.cascade.upstream = append([]*transportRoute(nil), joins...)
				}
				left = exact.Sub(left, demand.rate)
			}
			if heads[i] == nil || exact.Sign(left) != 0 {
				return nil, fmt.Errorf("物品%d级联子通道缺少入口或精确份额未核销", item.item)
			}
			for _, route := range lane {
				route.cascade.head = heads[i]
			}
		}
		// 所有来源在分流之后都能供任意子通道的同一个优先消费端。
		for _, source := range item.sources {
			units, err = b.connectCascadeSource(ctx, spec, units, source, heads, parts[source], nil)
			if err != nil {
				return nil, err
			}
		}
	}
	return units, nil
}

// connectCascadeSource 职责：把每个净出货通过完整无优先二分树接入全部主带。使用：并行主带源侧。
// 边界：每级一分为二、出口无过滤；二的幂叶深一致以匹配离线均衡份额，运行中以真实背压跨供。
func (b *builder) connectCascadeSource(ctx context.Context, spec splitterGateSpec, units []denseSpatialUnit, segment *transportRoute, heads []*placed, lanes [][]*transportRoute, prefix []*transportRoute) ([]denseSpatialUnit, error) {
	prefix = append(append([]*transportRoute{}, prefix...), segment)
	if len(heads) == 1 {
		segment.end = heads[0]
		for _, route := range lanes[0] {
			route.cascade.upstream = append(append([]*transportRoute{}, prefix...), route.cascade.upstream...)
		}
		return units, nil
	}
	spec.priorityOutput = false
	gate, unit, err := b.cascadeGateUnit(ctx, spec, segment.edge.ItemID)
	if err != nil {
		return nil, err
	}
	units = append(units, unit)
	segment.end = gate.input[0]
	half := len(heads) / 2
	for i, slot := range gate.outputSlots {
		branch := b.newCascadeRoute(segment.edge.ItemID, &transportRow{owner: -1}, segment.to)
		branch.rate = exact.MustQuo(segment.rate, exact.Int(2))
		setCascadeOutlet(branch, gate.outputs[slot])
		units, err = b.connectCascadeSource(ctx, spec, units, branch, heads[i*half:(i+1)*half], lanes[i*half:(i+1)*half], prefix)
		if err != nil {
			return nil, err
		}
	}
	return units, nil
}

// preserveCascadeTransport 职责：保护净出货真实首尾及路由段。使用：通用带尾裁剪。边界：不保留机器末端未使用带。
func (b *builder) preserveCascadeTransport(required map[*placed]bool) {
	for _, route := range b.cascadePhysicalRoutes() {
		required[route.start], required[route.end] = true, true
		for _, node := range route.path {
			required[node] = true
		}
	}
}
