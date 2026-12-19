package build

// 文件职责：在已紧排的配送厂内提交相邻箱口与真实消费轨之间的短接。
// 使用：密铺局部供给与等额匹配组合；边界：不移动机器、箱及原有轨道，未接通的份额继续进入原全图路由。

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/utils/exact"
)

// shortenPlacedFlyFeeds 职责：在剩余全图接通后缩短外供及独立生产段只有一条份额使用的绕行。
// 使用：紧排配送的余路精修；边界：箱臂、带头、已有的明确设施与共享证据冻结，只提交世界米制及节点数都下降的可建短段。
func (b *builder) shortenPlacedFlyFeeds(ctx context.Context) error {
	routes := b.transportRoutingRoutes()
	protected := b.transportShortcutProtected(ctx, routes)
	if protected == nil {
		return ctx.Err()
	}
	for _, store := range b.denseFlyBlackbox.stores {
		for _, entity := range store.entities {
			protected[entity] = true
		}
	}
	for _, line := range b.machineLines {
		for _, entity := range line.all {
			protected[entity] = true
		}
	}
	protectHubCoaterBelts(b.all, protected)
	references, incoming := map[*placed]int{}, map[*placed]int{}
	for _, path := range b.transportPathEvidence() {
		for _, node := range *path {
			references[node]++
		}
	}
	for _, node := range b.all {
		if node.output != nil {
			incoming[node.output]++
		}
	}
	index, err := b.newDenseRoutePortIndex(ctx)
	if err != nil {
		return err
	}
	low, high := bounds(b.all)
	low.z, high.z = 0, transportMaxHeight
	env := transportEnvironment{densePorts: index, minimum: low, maximum: high}
	env.reserveDenseBoundaryEscapes(routes)
	var runs []hubFreeRun
	compact := productionPackingOptions(ctx).CompactFlyCells
	windowBudget := 0
	if compact {
		windowBudget = 24
	}
	for _, r := range b.transportRoutes {
		external := r.from == nil && r.edge.FlowKind == "external-input" && r.boundary != nil
		internal := r.from != nil && r.to != nil && r.edge.FlowKind == "internal" &&
			r.cascade == nil && !r.localCofeed && len(r.directArms) == 0
		delivery := compact && r.from != nil && r.to == nil && r.edge.FlowKind == "target-output"
		if (!external && !internal && !delivery) || r.placedJoin || r.priorityInput != nil {
			continue
		}
		for i := 3; i < len(r.path)-3; {
			left := i
			for i < len(r.path)-3 {
				node := r.path[i]
				if protected[node] || references[node] != 1 || incoming[node] != 1 || node.input != nil ||
					node.owner != -1 || node.output != r.path[i+1] || !surfaceIsBelt(node.record.ItemID) {
					break
				}
				i++
			}
			if i-left >= 7 {
				nodes := r.path[left:i]
				length := hubPathMeters(index, nodes)
				chord := transportShortcutLength(index.world(nodes[0].a), index.world(nodes[len(nodes)-1].a))
				if length-chord > .5 {
					runs = append(runs, hubFreeRun{r, slices.Clone(nodes), length, length - chord})
				}
			}
			if i == left {
				i++
			}
		}
	}
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].excess > runs[j].excess })
	count, saved := 0, 0.
	for _, run := range runs[:min(len(runs), 64)] {
		if err := ctx.Err(); err != nil {
			return err
		}
		nodes, distance := b.replaceHubFreeRun(ctx, &env, run)
		if nodes == 0 && windowBudget > 0 {
			for _, window := range hubTurnWindows(index, run) {
				if windowBudget == 0 || ctx.Err() != nil {
					break
				}
				windowBudget--
				nodes, distance = b.replaceHubFreeRun(ctx, &env, window)
				if nodes > 0 {
					break
				}
			}
		}
		if nodes > 0 {
			count++
			saved += distance
		}
	}
	if count > 0 {
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "fly-placed-supply-shortcuts", Status: "passed",
			Message: fmt.Sprintf("%d段配送或生产接驳的独占自由带共缩短%.2f米，保留合流、过滤及容量证据", count, saved)})
	}
	return nil
}

// connectPlacedFlySupplyCells 职责：优先提交实际临近的原料短带；使用：球面落位与占用预检后。
// 边界：保持现有厂区包络、原供料账和保留通道；只有同边合流且总量未超容量才可占用同一入料轨。
func (b *builder) connectPlacedFlySupplyCells(ctx context.Context) error {
	routes := b.transportRoutingRoutes()
	if err := b.matchTransportInputs(ctx, routes); err != nil {
		return err
	}
	index, err := b.newDenseRoutePortIndex(ctx)
	if err != nil {
		return err
	}
	if err := matchPlacedFlySupplyTangents(ctx, routes, index); err != nil {
		return err
	}
	feeds := map[*placed][]*transportRoute{}
	incoming := map[*placed]int{}
	for _, r := range routes {
		if r.end != nil {
			feeds[r.end] = append(feeds[r.end], r)
		}
	}
	for _, entity := range b.all {
		if entity.output != nil {
			incoming[entity.output]++
		}
	}
	type feed struct {
		route    *transportRoute
		distance float64
	}
	var eligible []feed
	for _, r := range routes {
		if !interchangeableFeed(r) || r.from != nil || r.boundary == nil || r.boundary.record.ItemID != 2107 ||
			r.routingEntry != nil || r.start.output != nil || incoming[r.end] != 0 ||
			len(r.path) == 0 || r.path[len(r.path)-1] != r.start || !flyCellExternalFeeds(r, feeds[r.end], b.logistics.beltCapacity) {
			continue
		}
		distance := math.Hypot(r.start.a.x-r.end.a.x, r.start.a.y-r.end.a.y)
		if distance <= 84 {
			eligible = append(eligible, feed{r, distance})
		}
	}
	sort.SliceStable(eligible, func(i, j int) bool { return eligible[i].distance < eligible[j].distance })
	if len(eligible) == 0 {
		return nil
	}
	low, high := bounds(b.all)
	low.z, high.z = 0, 7
	env := transportEnvironment{densePorts: index, minimum: low, maximum: high}
	env.reserveDenseBoundaryEscapes(routes)
	owner := b.owner
	b.owner = -1
	defer func() { b.owner = owner }()
	count, rate := 0, exact.Zero()
	for _, candidate := range eligible {
		if err := ctx.Err(); err != nil {
			return err
		}
		r := candidate.route
		if incoming[r.end] > 0 {
			continue
		}
		points := tryPlacedFlySupplyRail(&env, r)
		if len(points) == 0 || len(b.all)+len(points)-1 > generationBuildingBudget(ctx) {
			continue
		}
		nodes := append(b.byPath(points[:len(points)-1]), r.end)
		previous := r.start
		for _, node := range nodes {
			connect(previous, node)
			index.addNode(previous)
			index.previous[node] = append(index.previous[node], previous)
			previous = node
		}
		r.path = append(r.path, nodes...)
		r.placedJoin = true
		incoming[r.end]++
		count++
		rate = exact.Add(rate, r.rate)
	}
	if count > 0 {
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "fly-placed-supply-cells", Status: "passed",
			Message: fmt.Sprintf("%d条真实外供份额（合计%.3f件/分钟）在全厂已有包络内完成箱侧短接", count, exact.Float64(rate))})
	}
	return nil
}

// matchPlacedFlySupplyTangents 职责：使已落位的箱口优先服务不必折返的同边等量消费轨。
// 使用：真实供料配对之后、路由预留之前；边界：完整置换同源同料同容量份额，最终仍需路由和验收。
func matchPlacedFlySupplyTangents(ctx context.Context, routes []*transportRoute, index *denseRoutePortIndex) error {
	var streams [][]*transportRoute
	byKey := map[feedMatchKey]int{}
	for _, r := range routes {
		if !interchangeableFeed(r) || r.from != nil || r.boundary == nil || r.boundary.record.ItemID != 2107 {
			continue
		}
		key := matchKey(r)
		i, ok := byKey[key]
		if !ok {
			i = len(streams)
			byKey[key] = i
			streams = append(streams, nil)
		}
		streams[i] = append(streams[i], r)
	}
	type input struct {
		row  *transportRow
		tip  *placed
		away vector
	}
	for _, stream := range streams {
		for group := range slices.Chunk(stream, 96) {
			if err := ctx.Err(); err != nil {
				return err
			}
			if len(group) < 2 {
				continue
			}
			ends := make([]input, len(group))
			for i, r := range group {
				ends[i] = input{r.to, r.end, index.outward(r.end, denseRotateVector(vector{x: -1}, r.to.quarterTurns), false)}
			}
			costs := make([][]float64, len(group))
			for i, r := range group {
				source := r.transportSource()
				from := index.outward(source, denseExternalStep(r), true)
				costs[i] = make([]float64, len(group))
				for j, end := range ends {
					dx, dy := end.tip.a.x-source.a.x, end.tip.a.y-source.a.y
					span := math.Max(1, math.Hypot(dx, dy))
					length := transportShortcutLength(index.world(source.a), index.world(end.tip.a))
					backStart := math.Max(0, -(dx*from.x+dy*from.y)/span)
					backEnd := math.Max(0, (dx*end.away.x+dy*end.away.y)/span)
					costs[i][j] = length + 5*(backStart+backEnd)
				}
			}
			slots, ok := stripPortAssignment(costs)
			if ok {
				for i, j := range slots {
					group[i].to, group[i].end = ends[j].row, ends[j].tip
				}
			}
		}
	}
	return nil
}

// tryPlacedFlySupplyRail 职责：以箱端、收料端真实切线试装低架斜直线；使用：在已紧排的包络内跨越相邻生产轨。
// 边界：全部带段按原生球面净空和实际跨度复核，无法由低架快速接通时交回原路由。
func tryPlacedFlySupplyRail(env *transportEnvironment, r *transportRoute) []vector {
	best := env.tryHubStreetRail(r, false)
	length := math.Inf(1)
	if len(best) > 0 {
		length = terminalFeedLength(env.densePorts, r.start.a, best)
	}
	source, target := r.start, r.end
	start, end := source.a, target.a
	from := env.densePorts.outward(source, denseExternalStep(r), true)
	into := env.densePorts.outward(target, denseRotateVector(vector{x: -1}, r.to.quarterTurns), false)
	for _, stem := range []float64{1, 2, 3} {
		a := vector{start.x + from.x*stem, start.y + from.y*stem, start.z}
		c := vector{end.x + into.x*stem, end.y + into.y*stem, end.z}
		dx, dy := c.x-a.x, c.y-a.y
		span := math.Hypot(dx, dy)
		if span < 3 {
			continue
		}
		for _, deck := range []float64{0, 2, 3.5, 5, 7} {
			height := math.Max(deck, max(a.z, c.z))
			rise, fall := 1.65*(height-a.z)/span, 1.65*(height-c.z)/span
			if rise+fall > .88 {
				continue
			}
			shape := []vector{start, a, {a.x + dx*rise, a.y + dy*rise, height},
				{c.x - dx*fall, c.y - dy*fall, height}, c, end}
			path, distance := samplePlacedFlySupplyRail(env, shape)
			if len(path) != 0 && distance < length-.05 && env.denseLongBeltCandidateClear(path, source, target) {
				best, length = path[1:], distance
			}
		}
	}
	return best
}

// samplePlacedFlySupplyRail 职责：保留直线转折并按世界米制等分；使用：低架箱侧试装；边界：不越出当前厂区的平面包络。
func samplePlacedFlySupplyRail(env *transportEnvironment, shape []vector) ([]vector, float64) {
	path := []vector{shape[0]}
	distance := 0.
	for _, point := range shape[1:] {
		prev := path[len(path)-1]
		if prev == point {
			continue
		}
		if point.x < env.minimum.x || point.x > env.maximum.x || point.y < env.minimum.y ||
			point.y > env.maximum.y || point.z > env.maximum.z {
			return nil, 0
		}
		span := terminalFeedLength(env.densePorts, prev, []vector{point})
		path = neighborhoodSubdivide(path, prev, point, max(1, int(math.Ceil(span/1.68))))
		distance += span
	}
	if !hubStreetRailTurns(path) {
		return nil, 0
	}
	return path, distance
}
