package build

// 文件职责：在落位后的塔上为真实输入与输出重选径向接头。
// 使用：物流塔黑盒的独立短线装配；边界：保留塔、库存、带身份、规范份额与三节点径向结构。

import (
	"context"
	"fmt"
	"math"
)

// shortenStationRadialEnds 职责：按真实机器接头和当前障碍分配塔口；使用：全场落位后、路由前。
// 边界：共享汇流、供剂多用途与已接线端口保留原位置；所有新带仍须通过后续物理终检。
func (b *builder) shortenStationRadialEnds(ctx context.Context) error {
	routeByHead := make(map[*placed][]*transportRoute)
	for _, r := range b.transportRoutes {
		if r.from == nil && r.to != nil {
			routeByHead[r.start] = append(routeByHead[r.start], r)
		}
		if r.to == nil && r.from != nil {
			routeByHead[r.end] = append(routeByHead[r.end], r)
		}
	}
	groups := make(map[*placed][]int)
	var towers []*placed
	for i, link := range b.stationLinks {
		if len(groups[link.tower]) == 0 {
			towers = append(towers, link.tower)
		}
		groups[link.tower] = append(groups[link.tower], i)
	}
	moved := 0
	for _, tower := range towers {
		if err := ctx.Err(); err != nil {
			return err
		}
		group := groups[tower]
		if len(group) > 12 {
			continue
		}
		var movable []int
		var reserved [12]bool
		omit := map[*placed]bool{}
		for _, index := range group {
			link := b.stationLinks[index]
			routes := routeByHead[link.head]
			if len(routes) != 1 || len(link.path) != 2 || link.sprayRecycle != nil ||
				routes[0].inputRole != recipeInputRole || routes[0].routingEntry != nil || routes[0].placedJoin ||
				routes[0].boundary != tower || routes[0].edge.ItemID != link.item ||
				(link.output && (b.denseStationOutputs != nil || routes[0].transportSource() == nil)) ||
				(!link.output && (link.head.output != nil || routes[0].end == nil)) {
				reserved[link.slot] = true
				continue
			}
			movable = append(movable, index)
			omit[link.head], omit[link.path[0]], omit[link.path[1]] = true, true, true
		}
		if len(movable) == 0 {
			continue
		}
		probe := *b
		probe.all = make([]*placed, 0, len(b.all)-len(omit))
		for _, entity := range b.all {
			if !omit[entity] {
				probe.all = append(probe.all, entity)
			}
		}
		physical, err := probe.newDenseRoutePortIndex(ctx)
		if err != nil {
			return err
		}
		points, clear := stationShortRadialSlots(tower, physical, reserved)
		var costs [12][]float64
		before := 0.
		for i := range costs {
			costs[i] = make([]float64, 12)
			if i >= len(movable) {
				continue
			}
			link := &b.stationLinks[movable[i]]
			route := routeByHead[link.head][0]
			other := route.end
			if link.output {
				other = route.transportSource()
			}
			for slot, radial := range points {
				costs[i][slot] = 1e9
				if clear[slot] {
					costs[i][slot] = stationShortRadialCost(radial, other.a)
				}
			}
			costs[i][link.slot] = stationShortRadialCost([3]vector{link.head.a, link.path[0].a, link.path[1].a}, other.a)
			before += costs[i][link.slot]
		}
		slots := minimumStationPortAssignment(costs[:])
		if len(slots) != 12 {
			continue
		}
		after := 0.
		for i, slot := range slots[:len(movable)] {
			after += costs[i][slot]
		}
		if after >= before-1e-6 {
			continue
		}
		// 将四个原槽参数一起迁移，保留请求堆叠及过滤配置。
		parameters := append([]int32(nil), tower.record.Parameters...)
		for _, index := range movable {
			base := 192 + 4*b.stationLinks[index].slot
			tower.record.Parameters[base], tower.record.Parameters[base+1] = 0, 0
		}
		for i, index := range movable {
			link, slot := &b.stationLinks[index], slots[i]
			old, next := 192+4*link.slot, 192+4*slot
			copy(tower.record.Parameters[next:next+4], parameters[old:old+4])
			if link.slot == slot {
				continue
			}
			moved++
			link.slot = slot
			for j, entity := range []*placed{link.head, link.path[0], link.path[1]} {
				entity.a, entity.b = points[slot][j], points[slot][j]
			}
			if link.output {
				link.belt.record.OutputToSlot = int8(slot)
			} else {
				link.belt.record.InputFromSlot = int8(slot)
			}
		}
	}
	if moved > 0 && b.logistics != nil {
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{
			RuleID: "station-radial-ports", Status: "passed",
			Message: fmt.Sprintf("%d个实际物流塔口按已落位的生产端点调整方向，保留物料过滤、库存角色与独立带", moved),
		})
	}
	return nil
}

// stationShortRadialSlots 职责：在当前塔姿态下复建原版径向点，检测邻物和向外第一步；使用：候选匹配；边界：塔自身仅豁免真实塔口内两段。
func stationShortRadialSlots(tower *placed, physical *denseRoutePortIndex, reserved [12]bool) (points [12][3]vector, available [12]bool) {
	turns := int(math.Round(float64(tower.record.Yaw) / 90))
	scale := 1.
	if tower.nativeUnitScale > 0 {
		scale = tower.nativeUnitScale
	}
	for slot := range points {
		inner := denseStationInner(vector{}, slot)
		for i, p := range [3]vector{denseStationOuter(vector{}, slot), inner[0], inner[1]} {
			p = denseRotateVector(p, turns)
			points[slot][i] = vector{tower.a.x + p.x*scale, tower.a.y + p.y, tower.a.z + p.z}
		}
		radial := points[slot]
		if reserved[slot] || !physical.nodeClear(radial[0], nil) || !physical.nodeClear(radial[1], nil) || !physical.nodeClear(radial[2], nil) {
			continue
		}
		permission := map[*placed][2]bool{tower: {true, true}}
		away := stationShortRadialEscape(radial)
		if frame := physical.polarFrame; frame != nil && (away.y < 0 || away.y >= float64(frame.height) || away.x < 0 || away.x >= frame.longitudeLimit()) {
			continue
		}
		available[slot] = physical.spanClearWithLinks(radial[0], radial[1], permission) &&
			physical.spanClearWithLinks(radial[1], radial[2], permission) &&
			physical.nodeClear(away, nil) && physical.spanClear(radial[0], away)
	}
	return points, available
}

// stationShortRadialEscape 职责：沿塔口朝向获得首个地面格；使用：匹配前预检；边界：忽略塔口小数横向校准，以真实径向主轴为准。
func stationShortRadialEscape(radial [3]vector) vector {
	head, inner := radial[0], radial[1]
	if math.Abs(head.x-inner.x) > math.Abs(head.y-inner.y) {
		head.x += math.Copysign(1, head.x-inner.x)
	} else {
		head.y += math.Copysign(1, head.y-inner.y)
	}
	return head
}

// stationShortRadialCost 职责：计入真实塔口向外第一格及折返代价；使用：输入和输出共同匹配；边界：只作排序，完整接线由原路由器提交。
func stationShortRadialCost(radial [3]vector, other vector) float64 {
	escape := stationShortRadialEscape(radial)
	head := radial[0]
	inward := (other.x-head.x)*(escape.x-head.x) + (other.y-head.y)*(escape.y-head.y)
	return math.Abs(escape.x-other.x) + math.Abs(escape.y-other.y) + 2*math.Max(0, -inward)
}
