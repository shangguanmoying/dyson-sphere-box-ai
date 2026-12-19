package build

// 文件职责：为重复单元生成连续的单物料带、真实径向塔接驳和规范边实体路径。

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/utils/exact"
)

type periodicNetworkKey struct {
	cell, item, boundary int
}

type periodicNetwork struct {
	key         periodicNetworkKey
	routes      []*transportRoute
	taps        [2][]machineDirectPort
	tower, head *placed
	radial      []*placed
	stops       [][2]*placed
}

func periodicDistance(a, c vector) float64 {
	return math.Abs(a.x-c.x) + math.Abs(a.y-c.y)
}

func periodicTapOrder(taps []machineDirectPort, start vector, output bool) []machineDirectPort {
	if len(taps) > 1 && len(taps) <= 12 {
		return periodicShortestTapOrder(taps, start, output)
	}
	left := slices.Clone(taps)
	result := make([]machineDirectPort, 0, len(taps))
	for len(left) > 0 {
		best, distance := 0, math.Inf(1)
		for i, tap := range left {
			if d := periodicDistance(start, tap.tip.a); d < distance {
				best, distance = i, d
			}
		}
		selected := left[best]
		result = append(result, selected)
		start = selected.sample.a
		left = append(left[:best], left[best+1:]...)
	}
	if output {
		slices.Reverse(result)
	}
	return result
}

// periodicShortestTapOrder minimizes local connection distance over complete directed stubs.
func periodicShortestTapOrder(taps []machineDirectPort, start vector, output bool) []machineDirectPort {
	n := len(taps)
	type cell struct {
		cost     float64
		previous int
	}
	states := make([]cell, (1<<n)*n)
	for i := range states {
		states[i].cost = math.Inf(1)
	}
	distance := func(a, c vector) float64 {
		x, y := math.Abs(a.x-c.x), math.Abs(a.y-c.y)
		return max(x, y) + .4*min(x, y)
	}
	for i, tap := range taps {
		states[(1<<i)*n+i] = cell{distance(start, tap.tip.a), -1}
	}
	for mask := 1; mask < 1<<n; mask++ {
		for a, from := range taps {
			current := states[mask*n+a]
			if math.IsInf(current.cost, 1) {
				continue
			}
			for c, to := range taps {
				if mask&(1<<c) != 0 {
					continue
				}
				cost := current.cost + distance(from.sample.a, to.tip.a)
				next := &states[(mask|1<<c)*n+c]
				if cost < next.cost {
					*next = cell{cost, a}
				}
			}
		}
	}
	mask := (1 << n) - 1
	last := 0
	for i := 1; i < n; i++ {
		if states[mask*n+i].cost < states[mask*n+last].cost {
			last = i
		}
	}
	result := make([]machineDirectPort, n)
	for i := n - 1; i >= 0; i-- {
		result[i] = taps[last]
		previous := states[mask*n+last].previous
		mask &^= 1 << last
		last = previous
	}
	if output {
		slices.Reverse(result)
	}
	return result
}
func (b *builder) connectPeriodicStation(ctx context.Context, config contract.StationConfig, position vector, nets []*periodicNetwork, strategy int, slots uint16) error {
	if err := b.preparePeriodicStationPorts(ctx, config, position, nets, strategy, slots); err != nil {
		return err
	}
	return b.routePeriodicNetworks(ctx, nets, strategy)
}

// preparePeriodicStationPorts 建立本座实体塔的实际库存和径向短接，不在其它塔尚未落位时占全局路线。
func (b *builder) preparePeriodicStationPorts(ctx context.Context, config contract.StationConfig, position vector, nets []*periodicNetwork, strategy int, slots uint16) error {
	return b.preparePeriodicStationPortsWithAssignment(ctx, config, position, nets, strategy, slots, nil)
}

func (b *builder) preparePeriodicStationPortsWithAssignment(ctx context.Context, config contract.StationConfig, position vector, nets []*periodicNetwork, strategy int, slots uint16, assignment map[*periodicNetwork]int) error {
	var external []*periodicNetwork
	stock := map[int]bool{}
	stockSlots := map[int]int{}
	var items []stationItem
	for _, net := range nets {
		if net.key.boundary == 0 {
			continue
		}
		if i := stockSlots[net.key.item]; i > 0 {
			if items[i-1].provide != (net.key.boundary > 0) {
				return periodicUnsupported("同物品有多个塔方向")
			}
		} else {
			stock[net.key.item] = true
			items = append(items, stationItem{id: net.key.item, provide: net.key.boundary > 0})
			stockSlots[net.key.item] = len(items)
		}
		external = append(external, net)
	}
	if len(external) > 12 || !stationCapacityAllows(config, len(items), b.warperStock, stock) {
		return periodicUnsupported("实塔库存或槽位不足")
	}
	b.owner = -1
	tower := b.createStation(position, items, config)
	for slot := range 12 {
		tower.record.Parameters[192+4*slot], tower.record.Parameters[193+4*slot] = 0, 0
	}
	usedSlots := [12]bool{}
	if strategy == 1 {
		slices.Reverse(external)
	}
	if strategy == 2 {
		sort.SliceStable(external, func(i, j int) bool {
			a, c := external[i], external[j]
			return len(a.taps[0])+len(a.taps[1]) > len(c.taps[0])+len(c.taps[1])
		})
	}
	for _, net := range external {
		side := 1
		if net.key.boundary > 0 {
			side = 0
		}
		best := -1
		if assignment != nil {
			var exists bool
			best, exists = assignment[net]
			if !exists || best < 0 || best >= 12 || slots&(1<<best) == 0 || usedSlots[best] {
				return periodicUnsupported("指派塔口没有真实净空或重复")
			}
		} else {
			distance := math.Inf(1)
			for slot := range 12 {
				if usedSlots[slot] || slots&(1<<slot) == 0 {
					continue
				}
				point := denseStationOuter(position, slot)
				for _, tap := range net.taps[side] {
					if d := periodicDistance(point, tap.tip.a); d < distance {
						best, distance = slot, d
					}
				}
			}
			if best < 0 {
				return periodicUnsupported("塔的径向短接没有真实净空")
			}
		}
		usedSlots[best] = true
		point := denseStationOuter(position, best)
		net.tower = tower
		net.head = b.make(2000+b.setting.BeltLv, point.x, point.y, point.z)
		rate := exact.Zero()
		for _, route := range net.routes {
			rate = exact.Add(rate, route.rate)
		}
		if exact.Cmp(rate, b.logistics.beltCapacity) > 0 {
			return periodicUnsupported("重复单元累计超过一个实塔带口")
		}
		owner := net.routes[0].to
		store := stockSlots[net.key.item]
		if side == 0 {
			owner = net.routes[0].from
			store = 0
		}
		b.connectStationRadialPort(tower, net.head, best, net.key.item, owner.owner, rate, store)
		net.radial = b.stationLinks[len(b.stationLinks)-1].path
	}
	return nil
}

// routePeriodicNetworks 沿同一真实占位场连接已准备的塔口及内部物料。
func (b *builder) routePeriodicNetworks(ctx context.Context, nets []*periodicNetwork, strategy int) error {
	if _, near := periodicNearMode(ctx); near {
		if refineryMallMode(ctx) {
			b.orientRefineryMallShortTracks(nets)
		} else {
			b.orientIndependentPeriodicTracks(nets)
		}
	} else {
		b.orientMallTracks(nets)
	}
	blocked, err := denseTransportObstacles(ctx, b.all)
	if err != nil {
		return err
	}
	index, err := b.newDenseRoutePortIndex(ctx)
	if err != nil {
		return err
	}
	low, high := bounds(b.all)
	env := &transportEnvironment{
		blocked: blocked, densePorts: index, compactSteps: periodicBeltSteps(),
		minimum: vector{math.Floor(low.x) - 1, math.Floor(low.y) - 1, 0},
		maximum: vector{math.Ceil(high.x) + 1, math.Ceil(high.y) + 1, 3},
	}
	if b.policy != nil && b.policy.logistics.mallCells && len(b.machineLines) > 24 {
		env.minimum.x -= 3
		env.minimum.y -= 3
		env.maximum.x += 3
		env.maximum.y += 3
		env.maximum.z = 8
	}
	if periodicSeamRouting(ctx) {
		margin := periodicSeamPadding(ctx)
		env.minimum.x -= margin
		env.minimum.y -= margin
		env.maximum.x += margin
		env.maximum.y += margin
		env.maximum.z = 6
		if height, ok := ctx.Value(refineryMallRouteHeightKey{}).(float64); ok {
			env.maximum.z = height
		}
	}
	for _, p := range b.all {
		if surfaceIsBelt(p.record.ItemID) {
			blockDenseBeltNode(env.blocked, p.a)
			index.addNode(p)
		}
	}
	// 小单元内部先各自布线，外围同物料按实际接驳顺序串供或集货。
	order := slices.Clone(nets)
	sort.SliceStable(order, func(i, j int) bool {
		a, c := order[i], order[j]
		if (a.key.boundary == 0) != (c.key.boundary == 0) {
			return a.key.boundary == 0
		}
		if strategy == 1 && a.key.boundary != c.key.boundary {
			return a.key.boundary > c.key.boundary
		}
		if strategy == 2 {
			return len(a.routes) < len(c.routes)
		}
		return len(a.routes) > len(c.routes)
	})
	if _, near := periodicNearMode(ctx); near {
		reservePeriodicNearPorts(env, order)
	}
	for _, net := range order {
		if err := b.connectPeriodicNetwork(ctx, env, net); err != nil {
			return err
		}
	}
	return nil
}

func periodicBeltSteps() []vector {
	result := []vector{{-1, 0, 0}, {0, 1, 0}, {1, 0, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}
	for _, a := range []float64{-1, 1} {
		for _, c := range []float64{-1, 1} {
			result = append(result, vector{a, c, 0}, vector{a, 0, c}, vector{0, a, c})
		}
	}
	return result
}

func periodicNetworkStops(net *periodicNetwork) [][2]*placed {
	start := vector{}
	if net.head != nil {
		start = net.head.a
	} else if len(net.taps[0]) > 0 {
		start = net.taps[0][0].tip.a
	}
	var stubs [][2]*placed
	if net.key.boundary < 0 {
		stubs = append(stubs, [2]*placed{net.head, net.head})
	}
	outTaps := periodicTapOrder(net.taps[0], start, net.head != nil)
	if net.key.boundary > 0 && net.head == net.tower && len(outTaps) > 0 && surfaceIsBelt(net.head.record.ItemID) {
		outTaps = mallPinnedTapOrder(net.taps[0], net.head, true)
	}
	for _, tap := range outTaps {
		stubs = append(stubs, [2]*placed{tap.sample, tap.tip})
		start = tap.tip.a
	}
	inTaps := periodicTapOrder(net.taps[1], start, false)
	if net.key.boundary < 0 && net.head == net.tower && len(inTaps) > 0 && surfaceIsBelt(net.head.record.ItemID) {
		inTaps = mallPinnedTapOrder(net.taps[1], net.head, false)
	}
	for _, tap := range inTaps {
		stubs = append(stubs, [2]*placed{tap.tip, tap.sample})
	}
	if net.key.boundary > 0 {
		stubs = append(stubs, [2]*placed{net.head, net.head})
	}
	return stubs
}

func (b *builder) connectPeriodicNetwork(ctx context.Context, env *transportEnvironment, net *periodicNetwork) error {
	stubs := net.stops
	if stubs == nil {
		stubs = periodicNetworkStops(net)
	}
	for i := 1; i < len(stubs); i++ {
		from, to := stubs[i-1][1], stubs[i][0]
		if from == to {
			continue
		}
		var path []vector
		if _, near := periodicNearMode(ctx); near {
			path = periodicNearDirectPath(ctx, env, from, to)
		}
		if len(path) < 2 {
			path, _ = env.findTransportPath(ctx, from.a, to.a, from, to, false)
		}
		if periodicSeamRouting(ctx) && len(path) < 2 {
			path = periodicSeamPortalPath(ctx, env, from, to)
			if _, near := periodicNearMode(ctx); near && len(path) < 2 {
				piece := &transportRoute{start: from, end: to, from: &transportRow{}, to: &transportRow{}}
				direction := env.densePorts.outward(from, vector{x: -1}, true)
				segment, _, _, _, _ := env.findDenseTransportPath(ctx, piece, nil, nil, direction)
				if len(segment) != 0 {
					path = append([]vector{from.a}, segment...)
				}
			}
		}
		if len(path) < 2 && b.policy != nil && b.policy.logistics.mallCells && len(b.machineLines) > 24 {
			piece := &transportRoute{start: from, end: to, from: &transportRow{}, to: &transportRow{}}
			direct := env.densePorts.outward(from, vector{x: -1}, true)
			segment, _, _, _, _ := env.findDenseTransportPath(ctx, piece, nil, nil, direct)
			if len(segment) != 0 {
				path = append([]vector{from.a}, segment...)
			}
		}
		if len(path) < 2 {
			return periodicUnsupported(fmt.Sprintf("物品%d未接通 %v → %v", net.key.item, from.a, to.a))
		}
		if periodicSeamRouting(ctx) {
			path = simplifyPeriodicSeamPath(ctx, env, path, from, to)
		}
		path = path[1:]
		path, _ = env.compactDenseLongRouteWithGuard(path, from, to, 0, 1.02)
		b.owner = -1
		newBelts := b.byPath(path[:len(path)-1])
		previous := from
		for _, p := range newBelts {
			connect(previous, p)
			env.densePorts.addBeltSpan(previous)
			previous = p
			blockDenseBeltNode(env.blocked, p.a)
			env.densePorts.addNode(p)
		}
		connect(previous, to)
		env.densePorts.addBeltSpan(previous)
	}
	for _, route := range net.routes {
		route.start, route.end, route.boundary = net.head, net.head, net.tower
		if route.from != nil {
			route.start = route.machineEnds[0].output
		}
		if route.to != nil {
			route.end = route.machineEnds[1].input
		}
		for p := route.start; p != nil && len(route.path) <= len(b.all); p = p.output {
			route.path = append(route.path, p)
			if p == route.end {
				break
			}
		}
		if len(route.path) == 0 || route.path[len(route.path)-1] != route.end {
			return transportAllocationError(route.edge, route.rate, "实际物料带未抵达指定机器或塔")
		}
		route.sharedPath = slices.Clone(net.radial)
	}
	return nil
}
