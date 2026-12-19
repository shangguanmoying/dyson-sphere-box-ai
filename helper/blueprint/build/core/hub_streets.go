package build

// High-flow streets use the regular rows, shared material trunks and boundary
// towers. Their local links are chosen from original single-source allocations.
import (
	"context"
	"fmt"
	"math"
	"sort"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

type hubStreetKey struct{}

type hubStreetInput struct {
	consumer string
	item     int
}

type hubStreetPlan struct {
	owners map[int]bool
	count  int
	single map[hubStreetInput]string
	local  map[*transportRoute]bool
	direct map[*transportRoute]bool
	joined []*transportRoute
	tower  *placed
	seam   bool
	// interleave 与 units 只在本次候选放置阶段保留实际刚体组成。
	interleave      bool
	interleaveUnits []denseSpatialUnit
	// compactBanks 职责：选择紧排街道姿态；使用：布线前原有刚体；边界：无效姿态仍由独立候选退出。
	compactBanks bool
}

func hubStreetBelt(setting Setting) materialRate {
	belt, _ := transport.BeltCapacityRat(setting.BeltLv)
	return belt
}

// selectHubStreet ranks connected production sets using independently rebuilt
// canonical edges. In particular, a byproduct plus imported makeup cannot
// receive single-source credit even if only one source reaches a given row.
func selectHubStreet(graph *quant.FlowGraph, productions []productionLine, belt materialRate) *hubStreetPlan {
	if graph == nil || len(productions) < 8 || len(productions) > 128 || !exact.IsPositive(belt) {
		return nil
	}
	owners := map[string]int{}
	for _, node := range graph.Nodes {
		if node.Kind == "production" && node.ProductionIndex >= 0 && node.ProductionIndex < len(productions) {
			owners[node.ID] = node.ProductionIndex
		}
	}
	single := map[hubStreetInput]string{}
	for _, edge := range graph.Edges {
		key := hubStreetInput{edge.TargetNodeID, edge.ItemID}
		if previous, seen := single[key]; !seen {
			single[key] = edge.SourceNodeID
		} else if previous != edge.SourceNodeID {
			single[key] = ""
		}
	}
	type link struct {
		a, c int
		flow materialRate
	}
	var links []link
	for _, edge := range graph.Edges {
		a, from := owners[edge.SourceNodeID]
		c, to := owners[edge.TargetNodeID]
		if !from || !to || a == c || edge.FlowKind != "internal" || exact.Cmp(edgeAmount(edge), exact.MustQuo(belt, exact.Int(6))) < 0 ||
			productions[a].MachineCount < 3 || productions[c].MachineCount < 3 ||
			single[hubStreetInput{edge.TargetNodeID, edge.ItemID}] != edge.SourceNodeID {
			continue
		}
		links = append(links, link{a, c, exact.MustQuo(edgeAmount(edge), belt)})
	}
	if len(links) < 3 || len(links) > 512 {
		return nil
	}
	type region struct {
		members [6]int
		count   int
	}
	var current []region
	seen := map[region]bool{}
	for _, link := range links {
		pair := region{members: [6]int{min(link.a, link.c), max(link.a, link.c)}, count: 2}
		if !seen[pair] {
			current = append(current, pair)
			seen[pair] = true
		}
	}
	contains := func(r region, owner int) bool {
		for _, member := range r.members[:r.count] {
			if member == owner {
				return true
			}
		}
		return false
	}
	score := func(r region) materialRate {
		total := exact.Zero()
		for _, owner := range r.members[:r.count] {
			// A repeatedly occupied rack represents more removable cross-row
			// wiring than an equally connected small rack.
			total = exact.Add(total, exact.Frac(int64(productions[owner].MachineCount), 60))
		}
		for _, e := range links {
			if contains(r, e.a) && contains(r, e.c) {
				total = exact.Add(total, e.flow)
			}
		}
		return total
	}
	var winner region
	for size := 3; size <= 6 && len(current) > 0; size++ {
		var next []region
		for _, r := range current {
			for _, e := range links {
				hasA, hasC := contains(r, e.a), contains(r, e.c)
				if hasA == hasC {
					continue
				}
				candidate := r
				add := e.a
				if hasA {
					add = e.c
				}
				candidate.members[r.count], candidate.count = add, size
				sort.Ints(candidate.members[:size])
				if !seen[candidate] {
					seen[candidate] = true
					next = append(next, candidate)
				}
			}
		}
		sort.SliceStable(next, func(i, j int) bool { return exact.Cmp(score(next[i]), score(next[j])) > 0 })
		if size >= 4 && len(next) > 0 && exact.Cmp(score(next[0]), score(winner)) > 0 {
			winner = next[0]
		}
		current = next[:min(len(next), 12)]
	}
	if winner.count < 4 {
		return nil
	}
	selected := map[int]bool{}
	count := 0
	for _, owner := range winner.members[:winner.count] {
		selected[owner] = true
		count += productions[owner].MachineCount
	}
	return &hubStreetPlan{owners: selected, count: count, single: single, local: map[*transportRoute]bool{}, direct: map[*transportRoute]bool{}}
}

func (p *hubStreetPlan) singleEdge(r *transportRoute) bool {
	return r != nil && r.from != nil && r.to != nil && p.owners[r.from.owner] && p.owners[r.to.owner] &&
		r.edge.FlowKind == "internal" && r.inputRole == recipeInputRole &&
		r.edge.SourceNodeID != "" &&
		p.single[hubStreetInput{r.edge.TargetNodeID, r.edge.ItemID}] == r.edge.SourceNodeID
}

// groupHubStreet keeps the selected physical rows and exclusively served tap
// blocks together. A mixed-purpose tap block remains a public blackbox port.
func (b *builder) groupHubStreet(ctx context.Context, units []denseSpatialUnit, height float64, plan *hubStreetPlan) ([]denseSpatialUnit, error) {
	clear(plan.local)
	clear(plan.direct)
	plan.joined = nil
	plan.tower = nil
	region, other := []denseSpatialUnit{}, []denseSpatialUnit{}
	selectedTaps := map[*placed]bool{}
	localRoutes := map[*transportRoute]bool{}
	if networks := b.denseMaterialNetworks; networks != nil {
		for _, group := range networks.groups {
			if !group.tapped && group.sharedCoater == nil || group.supplyHead == nil {
				continue
			}
			var sources []*transportRoute
			sourceID := ""
			exclusive := true
			for _, physical := range networks.physical {
				members := networks.members[physical]
				if len(members) == 0 || networks.bindings[members[0]].group != group {
					continue
				}
				sources = append(sources, physical)
				for _, member := range members {
					if sourceID == "" {
						sourceID = member.edge.SourceNodeID
					}
					exclusive = exclusive && plan.singleEdge(member) && member.edge.SourceNodeID == sourceID
				}
			}
			if exclusive && len(sources) > 0 {
				if group.tapped {
					selectedTaps[group.supplyHead] = true
				}
				if group.sharedCoater != nil {
					for _, join := range group.joins {
						localRoutes[join] = true
					}
				}
				for _, source := range sources {
					localRoutes[source] = true
				}
				for _, tap := range group.taps {
					localRoutes[tap.route] = true
				}
			}
		}
	}
	machines := 0
	for _, unit := range units {
		rows := unit.transportRows()
		in := len(rows) > 0
		for _, row := range rows {
			in = in && plan.owners[row.owner]
		}
		if len(rows) == 0 {
			for _, port := range unit.ports {
				in = in || selectedTaps[port.head]
			}
		}
		if in {
			for _, row := range rows {
				machines += row.count
			}
			region = append(region, unit)
		} else {
			other = append(other, unit)
		}
	}
	if len(region) < 4 || len(region) > 24 || machines != plan.count {
		return nil, hubStreetError("高流量区缺少可独立落位的容量行")
	}
	region, other = b.dockHubStreetTower(region, other, plan)
	members := map[*placed]bool{}
	totalArea := 0.
	for _, unit := range region {
		lo, hi := bounds(unit.entities)
		totalArea += (math.Ceil(hi.x-lo.x) + 1) * (math.Ceil(hi.y-lo.y) + 1)
		for _, entity := range unit.entities {
			members[entity] = true
		}
	}
	routes := b.transportRoutingRoutes()
	incoming := map[*placed]int{}
	for _, route := range routes {
		incoming[route.end]++
	}
	for _, route := range routes {
		if route.priorityInput != nil || route.routingEntry != nil || !members[route.start] || !members[route.end] ||
			(!localRoutes[route] && !plan.singleEdge(route)) {
			continue
		}
		plan.local[route] = true
		plan.direct[route] = incoming[route.end] == 1
		route.placementWeight = 4
	}
	if len(plan.local) == 0 {
		return nil, hubStreetError("高流量区没有可核销的内部单源带口")
	}
	var err error
	region, err = b.joinHubStreetRows(ctx, region, plan, routes)
	if err != nil {
		return nil, err
	}
	// Keep long production racks intact and search actual contours in a
	// region-sized box. Units outside are packed by the same public pipeline.
	sort.SliceStable(region, func(i, j int) bool {
		a, c := bounds(region[i].entities)
		d, e := bounds(region[j].entities)
		return (c.x-a.x+1)*(c.y-a.y+1) > (e.x-d.x+1)*(e.y-d.y+1)
	})
	limit := min(height, math.Ceil(math.Sqrt(totalArea)*1.25))
	placed, err := b.placeHubStreetBanks(ctx, region, plan, limit)
	if err != nil {
		return nil, err
	}
	plan.seam = placed
	if !placed {
		if plan.compactBanks {
			return nil, hubStreetError("紧排未找到保留中央通道的对向机排")
		}
		if err := b.placeDenseSpatialUnits(ctx, region, limit); err != nil {
			return nil, err
		}
	}
	if plan.interleave {
		plan.interleaveUnits = append(append([]denseSpatialUnit(nil), region...), other...)
	}
	combined := denseSpatialUnit{bent: true}
	for _, unit := range region {
		combined.entities = append(combined.entities, unit.entities...)
		combined.rows = append(combined.rows, unit.transportRows()...)
		combined.ports = append(combined.ports, unit.ports...)
	}
	return append([]denseSpatialUnit{combined}, other...), nil
}

// Join compatible real row ports before the rest of the bank settles. This
// gives the street a continuous rigid seam even when later paths are busy.
func (b *builder) joinHubStreetRows(ctx context.Context, region []denseSpatialUnit, plan *hubStreetPlan, routes []*transportRoute) ([]denseSpatialUnit, error) {
	byRow := map[*transportRow]int{}
	for i, unit := range region {
		if unit.row != nil {
			byRow[unit.row] = i
		}
	}
	var possible []*transportRoute
	for _, r := range routes {
		a, from := byRow[r.from]
		c, to := byRow[r.to]
		if from && to && a != c && plan.direct[r] && len(r.path) > 0 && r.path[len(r.path)-1] == r.start {
			possible = append(possible, r)
		}
	}
	sort.SliceStable(possible, func(i, j int) bool { return exact.Cmp(possible[i].rate, possible[j].rate) > 0 })
	taken, removed := map[int]bool{}, map[int]bool{}
	for _, r := range possible {
		a, c := byRow[r.from], byRow[r.to]
		if taken[a] || taken[c] {
			continue
		}
		var previous *placed
		if len(r.path) > 1 {
			previous = r.path[len(r.path)-2]
		} else if track := r.from.line.outputForItem(r.edge.ItemID); len(track) > 1 && track[0] == r.start {
			previous = track[1]
		}
		if previous == nil || previous.output != r.start {
			continue
		}
		unit, ok, err := b.tryCompactProcessFold(ctx, region[a], region[c], r, previous)
		if !ok && err == nil {
			unit, ok, err = b.tryFoldedProductionJoin(ctx, region[a], region[c], r, previous)
		}
		if !ok && err == nil {
			unit, ok, err = b.tryConsumptionJoin(ctx, region[a], region[c], r, previous)
		}
		if err != nil {
			return nil, err
		}
		if ok {
			unit.bent = true
			region[a] = unit
			taken[a], taken[c], removed[c] = true, true, true
			plan.joined = append(plan.joined, r)
		}
	}
	remaining := region[:0]
	for i, unit := range region {
		if !removed[i] {
			remaining = append(remaining, unit)
		}
	}
	return remaining, nil
}

func hubStreetError(message string) error {
	return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: message}
}

func orderHubStreetRoutes(plan *hubStreetPlan, routes []*transportRoute) {
	sort.SliceStable(routes, func(i, j int) bool {
		a, c := routes[i], routes[j]
		if plan.local[a] != plan.local[c] {
			return plan.local[a]
		}
		if !plan.local[a] {
			return false
		}
		distance := func(r *transportRoute) float64 {
			return math.Abs(r.start.a.x-r.end.a.x) + math.Abs(r.start.a.y-r.end.a.y)
		}
		return distance(a) < distance(c)
	})
}

// checkHubStreetRail verifies the actual committed consecutive belt entities.
// The normal transport proof still owns all allocations, spray and capacity.
func checkHubStreetRail(route *transportRoute, first int, alive map[*placed]bool, belt int) error {
	path := route.path
	if first < 0 || first >= len(path)-1 || path[first] != route.transportSource() || path[len(path)-1] != route.end {
		return hubStreetError("生产街道缺少实际源口或消费轨")
	}
	seen := map[*placed]bool{}
	for i, node := range path[first:] {
		if node == nil || !alive[node] || node.record.ItemID != int16(2000+belt) || seen[node] ||
			(i+first+1 < len(path) && node.output != path[i+first+1]) {
			return hubStreetError(fmt.Sprintf("生产街道物料%d存在断带、环或错误带速", route.edge.ItemID))
		}
		seen[node] = true
	}
	return nil
}

func (b *builder) auditHubStreetRails(plan *hubStreetPlan, rails map[*transportRoute]bool, routes []*transportRoute) error {
	alive := make(map[*placed]bool, len(b.all))
	for _, node := range b.all {
		alive[node] = true
	}
	shortPieces, totalPieces, verified := 0, 0, 0
	checked := map[*transportRoute]bool{}
	all := append(append([]*transportRoute(nil), plan.joined...), routes...)
	for _, r := range all {
		if !plan.local[r] || checked[r] {
			continue
		}
		checked[r] = true
		// Read physical output links. The lane may also refer to its shared
		// production or merge prefix, which is accounted for by the common
		// transport proof.
		physical := *r
		physical.path = nil
		seen := map[*placed]bool{}
		for node := r.transportSource(); node != nil && !seen[node] && alive[node]; node = node.output {
			seen[node] = true
			physical.path = append(physical.path, node)
			if node == r.end {
				break
			}
		}
		if err := checkHubStreetRail(&physical, 0, alive, b.setting.BeltLv); err != nil {
			return err
		}
		verified++
		pieces := len(physical.path) - 1
		totalPieces += pieces
		if rails[r] || r.placedJoin {
			shortPieces += pieces
		}
	}
	if err := b.auditHubStreetSharedCoaters(plan, alive); err != nil {
		return err
	}
	if verified != len(plan.local) {
		return hubStreetError(fmt.Sprintf("高流量区已接%d/%d条局部轨道", verified, len(plan.local)))
	}
	var owners []int
	for owner := range plan.owners {
		owners = append(owners, owner)
	}
	sort.Ints(owners)
	merged := 0
	for r := range plan.local {
		if !plan.direct[r] {
			merged++
		}
	}
	dockPorts, dockRate, err := b.hubStreetTowerPorts(plan, routes, alive)
	if err != nil {
		return err
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{
		RuleID: "hub-production-streets", Status: "passed",
		Message: fmt.Sprintf("规范工序%v组成生产区，对向接缝=%t；实物复验%d条内部接口，共%d节连接，其中%d条为局部独占轨，共%d节；同一规范来源的%d个物理合流入口沿用真实合流，异源联产保留优先门；就近共享塔实际接续%d口、%.3f/min",
			owners, plan.seam, verified, totalPieces, len(rails)+len(plan.joined), shortPieces, merged, dockPorts, exact.Float64(dockRate)),
	})
	return nil
}
