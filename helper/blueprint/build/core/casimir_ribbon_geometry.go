package build

// 职责：按实物端口、槽位及建造盒短接同一分区的工序轨。
// 使用：普通塔的整数工序轨候选；边界：最终仍执行公共物料、碰撞、槽位及喷涂核验。

import (
	"context"
	"fmt"
	"math"
	"sort"
)

// dockExactSupplyRibbons 把同一条整数供料轨的折返段和上游接驳变成真实刚体。
// 未能局部接通的端口继续由原路由器负责。
func (b *builder) dockExactSupplyRibbons(ctx context.Context, units []denseSpatialUnit) ([]denseSpatialUnit, int, error) {
	plan := b.denseMaterialNetworks
	if plan == nil {
		return nil, 0, refineryPairError("连续工序轨需要已核销的真实整数分区")
	}
	type link struct {
		route *transportRoute
		prior *placed
	}
	owners, previous := map[*placed]int{}, map[*placed]*placed{}
	for i, unit := range units {
		for _, p := range unit.entities {
			owners[p] = i
			if p.output != nil && surfaceIsBelt(p.record.ItemID) {
				previous[p.output] = p
			}
		}
	}
	routes := b.transportRoutingRoutes()
	inputs := map[*placed]int{}
	for _, route := range routes {
		inputs[route.end]++
	}
	var links []link
	for _, group := range plan.groups {
		part, matched := sameRibbonPartition(group)
		if !matched {
			continue
		}
		for i, r := range group.joins {
			links = append(links, link{r, group.predecessors[i]})
		}
		if r := group.intakeRoute; r != nil {
			links = append(links, link{r, previous[r.start]})
		}
		for _, r := range plan.physical {
			members := plan.members[r]
			if r.from != nil && r.from.partitionForItem(group.item) == part && len(members) > 0 &&
				plan.bindings[members[0]].group == group {
				links = append(links, link{r, previous[r.start]})
			}
		}
	}
	var joined, length int
	for _, link := range links {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		r := link.route
		a, foundA := owners[r.start]
		c, foundC := owners[r.end]
		if !foundA || !foundC || a == c || inputs[r.end] != 1 || r.placedJoin || r.priorityInput != nil {
			continue
		}
		rigid, added, err := b.tryRibbonJoint(ctx, units[a], units[c], r, link.prior)
		if err != nil {
			return nil, 0, err
		}
		if added == 0 {
			continue
		}
		units[a], units[c] = rigid, denseSpatialUnit{}
		for _, p := range rigid.entities {
			owners[p] = a
		}
		joined++
		length += added
	}
	if joined != 0 {
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "casimir-ribbon-joints", Status: "passed",
			Message: fmt.Sprintf("共核验并实接%d条区内工序轨，实际地面段%d格", joined, length)})
	}
	kept := units[:0]
	for _, u := range units {
		if len(u.entities) > 0 {
			kept = append(kept, u)
		}
	}
	return kept, joined, nil
}

type ribbonOffset struct {
	dx, dy float64
	turns  int
	cost   float64
}

// tryRibbonJoint 依据接驳点和实际碰撞轮廓枚举相向、错列和直延的短带布局。
func (b *builder) tryRibbonJoint(ctx context.Context, a, c denseSpatialUnit, route *transportRoute, prior *placed) (denseSpatialUnit, int, error) {
	start, end := route.start, route.end
	if prior == nil || prior.output != start || start.output != nil || end.output == nil ||
		start.a.z != 0 || end.a.z != 0 || len(route.path) == 0 || route.path[len(route.path)-1] != start {
		return a, 0, nil
	}
	out, valid := consumptionHeading(prior.a, start.a)
	if !valid {
		return a, 0, nil
	}
	local := &builder{all: c.entities}
	saved := local.rememberNeighborPlacement([]denseSpatialUnit{c})
	failure := func(err error) (denseSpatialUnit, int, error) {
		saved.restore(local)
		return a, 0, err
	}
	first, err := b.denseSpatialContour(ctx, a, 0)
	if err != nil {
		return failure(err)
	}
	pack := &packingIndex{cells: map[[3]int][]int{}}
	pack.register(first, 0, 0)
	al, ah := bounds(a.entities)
	var offsets []ribbonOffset
	for turns := range 4 {
		cl, ch := bounds(c.entities)
		centerX := math.Round(start.a.x - end.a.x)
		centerY := math.Round(start.a.y - end.a.y)
		for x := -12; x <= 12; x++ {
			for y := -12; y <= 12; y++ {
				d := math.Abs(float64(x)) + math.Abs(float64(y))
				if d > 16 || d < 1 {
					continue
				}
				dx, dy := centerX+float64(x), centerY+float64(y)
				w := math.Ceil(max(ah.x, ch.x+dx)) - math.Floor(min(al.x, cl.x+dx)) + 1
				h := math.Ceil(max(ah.y, ch.y+dy)) - math.Floor(min(al.y, cl.y+dy)) + 1
				if max(w, h) > 7*min(w, h) {
					continue
				}
				cost := w*h + 4*d + 2*math.Max(w, h)
				offsets = append(offsets, ribbonOffset{dx, dy, turns, cost})
			}
		}
		rotatePlacedQuarter(c.entities, 1)
	}
	sort.SliceStable(offsets, func(i, j int) bool { return offsets[i].cost < offsets[j].cost })
	var contours [4]packingContour
	for turns := range 4 {
		contours[turns], err = b.denseSpatialContour(ctx, c, turns)
		if err != nil {
			return failure(err)
		}
		rotatePlacedQuarter(c.entities, 1)
	}
	nodes := append(append([]*placed(nil), a.entities...), c.entities...)
	probe := &builder{all: nodes, policy: b.policy, models: b.models, setting: b.setting, generationCtx: ctx}
	attempts := 0
	for _, offset := range offsets {
		if err := ctx.Err(); err != nil {
			return failure(err)
		}
		if !pack.fits(ctx, contours[offset.turns], offset.dx, offset.dy) {
			continue
		}
		if attempts >= 24 {
			break
		}
		attempts++
		rotatePlacedQuarter(c.entities, offset.turns)
		shift(c.entities, offset.dx, offset.dy, 0)
		in, valid := consumptionHeading(end.a, end.output.a)
		if valid {
			index, err := probe.newDenseRoutePortIndex(ctx)
			if err != nil {
				return failure(err)
			}
			env := transportEnvironment{densePorts: index}
			path := ribbonGroundJoint(&env, start, end, out, in)
			if len(path) != 0 {
				return b.commitRibbonJoint(a, c, route, offset.turns, nodes, path), len(path) - 1, nil
			}
		}
		saved.restore(local)
	}
	return failure(nil)
}

// ribbonGroundJoint 只通过实际地面节点连接，沿两端的原直线切向进入货物路径。
func ribbonGroundJoint(env *transportEnvironment, start, end *placed, out, in vector) []vector {
	delta := vector{x: end.a.x - start.a.x, y: end.a.y - start.a.y}
	if heading, ok := consumptionHeading(start.a, end.a); ok && heading == out && heading == in {
		path := manhattan(start.a, end.a, true)
		if env.densePathClear(path, start, end) {
			return path
		}
	}
	var best []vector
	for lead := 1; lead <= 3; lead++ {
		for tail := 1; tail <= 3; tail++ {
			first := vector{x: start.a.x + float64(lead)*out.x, y: start.a.y + float64(lead)*out.y}
			last := vector{x: end.a.x - float64(tail)*in.x, y: end.a.y - float64(tail)*in.y}
			if length := lead + tail + int(math.Ceil(math.Abs(last.x-first.x)+math.Abs(last.y-first.y))); length > 22 ||
				length < int(math.Floor(math.Abs(delta.x)+math.Abs(delta.y))) || (len(best) > 0 && length >= len(best)-1) {
				continue
			}
			for _, axis := range []bool{true, false} {
				path := manhattan(start.a, first, true)
				path = append(path, manhattan(first, last, axis)[1:]...)
				path = append(path, manhattan(last, end.a, true)[1:]...)
				if env.densePathClear(path, start, end) {
					best = path
				}
			}
		}
	}
	return best
}

func (b *builder) commitRibbonJoint(a, c denseSpatialUnit, route *transportRoute, turns int, nodes []*placed, path []vector) denseSpatialUnit {
	owner := b.owner
	b.owner = -1
	middle := b.byPath(path[1 : len(path)-1])
	b.owner = owner
	route.path = append(append(route.path, middle...), route.end)
	for i := len(route.path) - len(middle) - 1; i < len(route.path); i++ {
		connect(route.path[i-1], route.path[i])
	}
	route.placedJoin = true
	for _, row := range c.transportRows() {
		row.quarterTurns = (row.quarterTurns + turns) % 4
	}
	ports := []denseStreetPort{}
	for _, unit := range []denseSpatialUnit{a, c} {
		for _, port := range unit.ports {
			if port.head != route.start && port.head != route.end {
				ports = append(ports, port)
			}
		}
	}
	return denseSpatialUnit{entities: append(nodes, middle...), rows: append(append([]*transportRow(nil), a.transportRows()...), c.transportRows()...), ports: ports}
}
