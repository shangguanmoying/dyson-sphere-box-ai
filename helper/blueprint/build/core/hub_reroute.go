package build

// 文件职责：已落位后缩短无外接点的自由带，保留全部物料接口以及优先、回流和过滤实物。
// 使用：初次寻路成功后核对可替换的独占带段；边界：保持工程净空与真实端点，未找到更短的合法走线时保留原带。

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
)

type hubFreeRun struct {
	route          *transportRoute
	nodes          []*placed
	length, excess float64
}
type hubRerouteKey struct{}

// rerouteHubFreeRuns 在已有锚点和实际占用上尝试换掉一段独占自由带。
// 只在候选通过相同米制净空、坡度和端部规则且节点及带长都下降时提交。
func (b *builder) rerouteHubFreeRuns(ctx context.Context, env *transportEnvironment, routes []*transportRoute, incoming map[*placed]int) int {
	street, _ := ctx.Value(hubStreetKey{}).(*hubStreetPlan)
	denseInterleave := street != nil && street.interleave && b.policy.density == densityDense
	if env.densePorts == nil || (!env.densePorts.strictBelts || usesDenseBeltCollisions(ctx)) && !denseInterleave {
		return 0
	}
	protected := b.transportShortcutProtected(ctx, routes)
	if protected == nil {
		return 0
	}
	// 原有带、机器内轨、供剂宿主、预接坡和任何显式设施端口都不属于后加自由带。
	known := map[*placed]bool{}
	for _, line := range b.machineLines {
		for _, entity := range line.all {
			known[entity] = true
		}
	}
	for _, r := range routes {
		// 供剂仍可精简自由段，专门为回流、余料和优先接驳建立的带链整体保留。
		if r.priorityInput == nil && r.edge.FlowKind != "leftover" {
			continue
		}
		for _, p := range r.path {
			known[p] = true
		}
		for _, p := range r.sharedPath {
			known[p] = true
		}
	}
	for _, p := range b.byproductPriorityRoutes() {
		for _, node := range p.path {
			known[node] = true
		}
	}
	protectHubCoaterBelts(b.all,known)
	free := func(p *placed) bool {
		return surfaceIsBelt(p.record.ItemID) && !protected[p] && !known[p] && p.owner == -1 &&
			incoming[p] == 1 && p.input == nil && !env.densePorts.boundarySegment(p.a, p.a) &&
			!env.reservedByOther(p.a, nil, nil)
	}
	var runs []hubFreeRun
	for _, r := range routes {
		if r.priorityInput != nil || r.start == nil || r.end == nil || r.placedJoin ||
			len(r.filters) > 0 && r.edge.FlowKind == "leftover" || len(r.path) < 13 {
			continue
		}
		// 从最后一次实际接驳之后开始，保留进出各三节。
		start := r.transportSource()
		path := r.path
		if idx := slices.Index(path, start); idx >= 0 {
			path = path[idx:]
		}
		for i := 3; i < len(path)-4; {
			left := i
			for i < len(path)-4 && free(path[i]) && path[i].output == path[i+1] && (i == left || path[i].record.ItemID == path[left].record.ItemID) {
				i++
			}
			if i-left >= 9 {
				// 冻结自由段两端的节点和相邻原线。循环内不尝试改变合流节点。
				nodes := path[left:i]
				length := hubPathMeters(env.densePorts, nodes)
				chord := transportShortcutLength(transportShortcutNodeWorld(env.densePorts, nodes[0]), transportShortcutNodeWorld(env.densePorts, nodes[len(nodes)-1]))
				// 任何两端固定的合法路线均不短于弦长，一段也不能超过真实带距。任一界已排除缩短时不重建占位场。
				if length-chord >= .2-1e-6 && chord <= float64(len(nodes)-2)*denseRouteMaximumSpan+1e-6 {
					runs = append(runs, hubFreeRun{r, slices.Clone(nodes), length, length - chord})
				}
			}
			if i == left {
				i++
			}
		}
	}
	sort.SliceStable(runs, func(i, j int) bool {
		return float64(len(runs[i].nodes))*.25+runs[i].excess > float64(len(runs[j].nodes))*.25+runs[j].excess
	})
	removed, edited, saved := 0, 0, 0.
	windowBudget, windowsChanged, windowNodes := 0, 0, 0
	windowMetres := 0.
	if street != nil && street.interleave {
		windowBudget = 28
	}
	maxWork := 600000
	if active, _ := ctx.Value(hubFreeBeltShortcutsKey{}).(bool); active {
		maxWork = 1300000
	}
	attempts:=min(80,max(1,maxWork/max(1,len(b.all))))
	for _, run := range runs[:min(len(runs), attempts)] {
		if ctx.Err() != nil {
			break
		}
		count, distance := b.replaceHubFreeRun(ctx, env, run)
		if count == 0 && len(run.nodes) >= 25 && run.excess >= 5 {
			// 某些大弯无法整段擦过障碍，最多重试两个独立子段。
			mid := len(run.nodes) / 2
			for _, nodes := range [][]*placed{run.nodes[:mid], run.nodes[mid:]} {
				c, d := b.replaceHubFreeRun(ctx, env, hubFreeRun{route: run.route, nodes: nodes, length: hubPathMeters(env.densePorts, nodes)})
				count += c
				distance += d
			}
		}
		if count == 0 && windowBudget > 0 && len(run.nodes) >= 15 {
			for _, window := range hubTurnWindows(env.densePorts, run) {
				if ctx.Err() != nil || windowBudget == 0 {
					break
				}
				windowBudget--
				count, distance = b.replaceHubFreeRun(ctx, env, window)
				if count > 0 {
					windowsChanged++
					windowNodes += count
					windowMetres += distance
					break
				}
			}
		}
		if count > 0 {
			removed += count
			edited++
			saved += distance
		}
	}
	if removed > 0 {
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "hub-fixed-anchor-reroute", Status: "passed",
			Message: fmt.Sprintf("在已摆定实体及固定端点上，缩短%d个非共享带段，省去%d节点及%.2f米；物料端、原带等级、附属与过滤/回流保持实际绑定", edited, removed, saved)})
	}
	if windowsChanged > 0 {
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "hub-interleave-bends", Status: "passed",
			Message: fmt.Sprintf("另有%d处长带内部折返通过实物净空重接，省%d节点和%.2f米", windowsChanged, windowNodes, windowMetres)})
	}
	return removed
}

// protectHubCoaterBelts 以与原净空相同的三轴开区间保留喷涂机周围所有带。按坐标桶筛选后仍检查实际浮点坐标。
func protectHubCoaterBelts(entities []*placed,protected map[*placed]bool) {
	const reach=2.1
	type cell struct{x,y,z int}
	bucket:=func(p vector)cell{return cell{int(math.Floor(p.x/4)),int(math.Floor(p.y/4)),int(math.Floor(p.z/4))}}
	near:=make(map[cell][]vector)
	for _,entity:=range entities {
		if entity.record.ItemID!=2313{continue}
		p:=entity.a
		lo,hi:=bucket(vector{x:p.x-reach,y:p.y-reach,z:p.z-reach}),bucket(vector{x:p.x+reach,y:p.y+reach,z:p.z+reach})
		for x:=lo.x;x<=hi.x;x++ {for y:=lo.y;y<=hi.y;y++ {for z:=lo.z;z<=hi.z;z++{
			at:=cell{x,y,z};near[at]=append(near[at],p)
		}}}
	}
	if len(near)==0{return}
	for _,belt:=range entities{
		if !surfaceIsBelt(belt.record.ItemID){continue}
		for _,p:=range near[bucket(belt.a)]{
			if math.Abs(belt.a.x-p.x)<reach && math.Abs(belt.a.y-p.y)<reach && math.Abs(belt.a.z-p.z)<reach{
				protected[belt]=true;break
			}
		}
	}
}

func hubPathMeters(index *denseRoutePortIndex, nodes []*placed) float64 {
	total := 0.
	for i := 1; i < len(nodes); i++ {
		total += transportShortcutLength(transportShortcutNodeWorld(index, nodes[i-1]), transportShortcutNodeWorld(index, nodes[i]))
	}
	return total
}

// replaceHubFreeRun 事务式在旧带中段腾出占用。旧链到候选验证完成之前均可原样恢复。
func (b *builder) replaceHubFreeRun(ctx context.Context, env *transportEnvironment, run hubFreeRun) (int, float64) {
	nodes := run.nodes
	head, tail := nodes[0], nodes[len(nodes)-1]
	offset := slices.Index(run.route.path, head)
	if offset <= 0 || offset+len(nodes) >= len(run.route.path) || !slices.Equal(nodes, run.route.path[offset:offset+len(nodes)]) {
		return 0, 0
	}
	previous, next := run.route.path[offset-1], run.route.path[offset+len(nodes)]
	if previous.output != head || tail.output != next {
		return 0, 0
	}
	omit := map[*placed]bool{}
	for i, p := range nodes[1 : len(nodes)-1] {
		if nodes[i].output != p {
			return 0, 0
		}
		omit[p] = true
	}
	if nodes[len(nodes)-2].output != tail {
		return 0, 0
	}
	keep := make([]*placed, 0, len(b.all)-len(omit))
	for _, p := range b.all {
		if !omit[p] {
			keep = append(keep, p)
		}
	}
	initialOutput := head.output
	head.output = nil
	trial := *b
	trial.all = keep
	index, err := trial.newDenseRoutePortIndex(ctx)
	street, _ := ctx.Value(hubStreetKey{}).(*hubStreetPlan)
	if err == nil && street != nil && street.interleave && !index.strictBelts {
		// 只为新改接段建立严净空视图，原双层线路和货物采样规则继续沿用超密模式。
		index.strictBelts = true
		for _, p := range keep {
			if surfaceIsBelt(p.record.ItemID) {
				index.addBeltSpan(p)
			}
		}
	}
	head.output = initialOutput
	if err != nil {
		return 0, 0
	}
	local := *env
	local.densePorts = index
	index.boundary = env.densePorts.boundary
	index.integerEdges = nil
	var full []vector
	var length float64
	if b.policy.usesOrthogonalStationRoutes() {
		full, length = local.hubOrthogonalAlternatives(head, tail, previous, next, len(nodes), run.length)
	} else {
		full, length = hubFreeAlternatives(&local, head, tail, previous, next, len(nodes), run.length)
		if active, _ := ctx.Value(hubFreeBeltShortcutsKey{}).(bool); active {
			points := make([]vector, 0, len(nodes)-1)
			for _, node := range nodes[1:] {
				points = append(points, node.a)
			}
			short, gain := local.tightenNeighborhoodRoute(ctx, points, head, tail)
			if gain > 0 && (len(full) == 0 || len(short)+1 < len(full) ||
				len(short)+1 == len(full) && run.length-gain < length) {
				full = append([]vector{head.a}, short...)
				length = run.length - gain
			}
		}
	}
	if len(full) == 0 || ctx.Err() != nil {
		return 0, 0
	}
	b.all = keep
	owner := b.owner
	b.owner = -1
	inserted := b.byPath(full[1 : len(full)-1])
	b.owner = owner
	last := head
	if len(inserted) > 0 {
		connect(head, inserted[0])
		last = inserted[len(inserted)-1]
	}
	connect(last, tail)
	path := append(slices.Clone(run.route.path[:offset+1]), inserted...)
	run.route.path = append(path, run.route.path[offset+len(nodes)-1:]...)
	return len(nodes) - len(full), run.length - length
}

// hubFreeAlternatives 保持首末原朝向及坡度，比较直达、正交绕行和若干平滑过渡高度。
func hubFreeAlternatives(env *transportEnvironment, head, tail, previous, next *placed, oldNodes int, oldLength float64) ([]vector, float64) {
	a, c := head.a, tail.a
	var ways [][]vector
	ways = append(ways, []vector{a, c})
	for _, rise := range []float64{0, 1, 2, 3, 4, 6} {
		h := max(a.z, c.z) + rise
		if h > env.maximum.z {
			continue
		}
		dx, dy := c.x-a.x, c.y-a.y
		// 升降在水平方向上过渡。保持段内高出至少一个水平格，不借垂直堆带。
		for _, q := range []float64{.14, .28, .40} {
			left, right := vector{a.x + dx*q, a.y + dy*q, h}, vector{c.x - dx*q, c.y - dy*q, h}
			ways = append(ways, []vector{a, left, right, c})
			for _, corner := range []vector{{left.x, right.y, h}, {right.x, left.y, h}} {
				ways = append(ways, []vector{a, left, corner, right, c})
			}
		}
	}
	var best []vector
	bestLength := oldLength
	for _, way := range ways {
		points := []vector{a}
		length := 0.
		for i := 1; i < len(way); i++ {
			left, right := way[i-1], way[i]
			horizontal := math.Hypot(right.x-left.x, right.y-left.y)
			if horizontal < 1e-5 && math.Abs(left.z-right.z) < 1e-5 {
				continue
			}
			if horizontal < .9*math.Abs(left.z-right.z) {
				points = nil
				break
			}
			dist := transportShortcutLength(transportShortcutCenter(env.densePorts, left), transportShortcutCenter(env.densePorts, right))
			count := max(1, int(math.Ceil(dist/(denseRouteMaximumSpan-.045))))
			length += dist
			for j := 1; j <= count; j++ {
				f := float64(j) / float64(count)
				points = append(points, vector{left.x + f*(right.x-left.x), left.y + f*(right.y-left.y), left.z + f*(right.z-left.z)})
			}
		}
		if len(points) < 2 || len(points) >= oldNodes || length > oldLength-.2 ||
			len(best) > 0 && (len(best) < len(points) || len(best) == len(points) && bestLength <= length) ||
			!transportShortcutForward(previous.a, a, points[1]) || !transportShortcutForward(points[len(points)-2], c, next.a) ||
			!env.densePathClear(points, head, tail) {
			continue
		}
		best, bestLength = points, length
	}
	return best, bestLength
}
