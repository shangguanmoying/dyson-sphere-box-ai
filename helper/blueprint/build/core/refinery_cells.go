package build

// 文件职责：按可整除的实际设备和规范物流边构造炼化重复区。
// 使用：普通塔炼厂候选；边界：各区保留生产者、优先门、完整规范边和真实端点。

import (
	"context"
	"fmt"
	"sort"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// refineryCellsKind 标识采用等比例实际分块的炼化整厂。
const refineryCellsKind = "refinery-cells"

// refineryCellsKey 保存已经按全厂机数验证的区域数。
type refineryCellsKey struct{}

// refineryCellsTightKey 选择按区域重建配对分行并使用实体全场装箱。
type refineryCellsTightKey struct{}

// refineryCellPlan 只在所有有效生产者可完整划成重复区时启用。最多四区，避免小幅工况过度拆分。
func refineryCellPlan(input *PreparedInput) int {
	if !refineryFactoryEligible(input) {
		return 0
	}
	for _, count := range []int{4, 3, 2} {
		valid := true
		for _, p := range input.request.productions {
			if p.MachineCount%count != 0 || p.MachineCount < count {
				valid = false
				break
			}
		}
		if valid {
			return count
		}
	}
	return 0
}

// refineryCellRows 保留原合法分行，只在真实重复区间的边界额外切行。
func refineryCellRows(rows []*transportRow, count int) []*transportRow {
	if count < 2 {
		return rows
	}
	result := make([]*transportRow, 0, len(rows))
	seen := map[int]int{}
	for _, source := range rows {
		size := source.info.MachineCount / count
		start := seen[source.owner]
		for left := source.count; left > 0; {
			amount := min(left, size-start%size)
			if amount == source.count {
				result = append(result, source)
			} else {
				copy := *source
				copy.count, copy.inputs, copy.inputStubs = amount, map[int]*placed{}, map[int][]*placed{}
				result = append(result, &copy)
			}
			start += amount
			left -= amount
		}
		seen[source.owner] = start
	}
	return result
}

// balancedRefineryCellPairRows 复用配对的真实设备额度，中央区使用较长列，外围两个区保留同样的较短列。
// 其它规模沿用共同分行，避免扩大设备、配方或工况范围。
func (b *builder) balancedRefineryCellPairRows(rows []*transportRow, regions int) []*transportRow {
	if regions != 3 || b.setting.RefineryMaxCount < 8 || b.setting.MaxMachineInALine < 8 {
		return rows
	}
	nodes := map[string]int{}
	byOwner := map[int]*transportRow{}
	for _, n := range b.flowGraph.Nodes {
		if n.Kind == "production" {
			nodes[n.ID] = n.ProductionIndex
		}
	}
	for _, row := range rows {
		byOwner[row.owner] = row
	}
	for _, edge := range b.flowGraph.Edges {
		a, left := nodes[edge.SourceNodeID]
		c, right := nodes[edge.TargetNodeID]
		if edge.FlowKind != "internal" || !left || !right || byOwner[a] == nil || byOwner[c] == nil ||
			byOwner[a].info.MachineCount%regions != 0 {
			continue
		}
		if _, ok := refineryPairMaterials(byOwner[a], byOwner[c], edge.ItemID); !ok {
			continue
		}
		// 原机型上限及满载带宽覆盖每一条实际毛流轨。以整厂额度计算八列，不能用净流绕过。
		for _, row := range []*transportRow{byOwner[a], byOwner[c]} {
			for _, list := range []map[int]materialRate{row.info.facts.SingleMachineGrossInputs, row.info.facts.SingleMachineGrossOutputs} {
				for _, entry := range list {
					if exact.Cmp(exact.Mul(entry, exact.Int(8)), b.logistics.beltCapacity) > 0 {
						return rows
					}
				}
			}
		}
		perRegion := byOwner[a].info.MachineCount / regions
		var counts []int
		for _, maxColumns := range []int{6, 8, 6} {
			n := (perRegion + maxColumns - 1) / maxColumns
			for i := range n {
				width := perRegion / n
				if i < perRegion%n {
					width++
				}
				counts = append(counts, width)
			}
		}
		used := map[int]bool{}
		result := make([]*transportRow, 0, len(rows))
		for _, row := range rows {
			if row.owner != a && row.owner != c {
				result = append(result, row)
				continue
			}
			if !used[row.owner] {
				for _, n := range counts {
					copy := *row
					copy.count, copy.inputs, copy.inputStubs = n, map[int]*placed{}, map[int][]*placed{}
					result = append(result, &copy)
				}
			}
			used[row.owner] = true
		}
		return result
	}
	return rows
}

// refineryCellRowIndex 把物理行归属到一个实际区。-1 表示存在跨区行。
func refineryCellRowIndex(rows []*transportRow, count int) ([]int, bool) {
	seen := map[int]int{}
	result := make([]int, len(rows))
	for i, row := range rows {
		size := row.info.MachineCount / count
		start := seen[row.owner]
		if size <= 0 || row.info.MachineCount%count != 0 || row.count <= 0 || start+row.count > row.info.MachineCount ||
			start/size != (start+row.count-1)/size {
			return nil, false
		}
		result[i] = start / size
		seen[row.owner] = start + row.count
	}
	return result, true
}

// allocateRefineryCells 在每个实际区消费归一的规范份额，逐区机械重算，与全厂账核对。
func (b *builder) allocateRefineryCells(ctx context.Context, rows []*transportRow, count int, capacity, boundary materialRate, splitRoles bool) ([]transportRowAllocation, error) {
	regions, ok := refineryCellRowIndex(rows, count)
	if !ok {
		return nil, refineryPairError("重复区不能完整分割实际生产行")
	}
	copyGraph := *b.flowGraph
	copyGraph.Digest = ""
	copyGraph.Balances = nil
	copyGraph.Edges = append([]quant.FlowEdge(nil), b.flowGraph.Edges...)
	for i := range copyGraph.Edges {
		part, err := partitionEdge(copyGraph.Edges[i], count)
		if err != nil {
			return nil, err
		}
		copyGraph.Edges[i] = part
	}
	var result []transportRowAllocation
	for region := range count {
		var actual []*transportRow
		var indices []int
		for i, row := range rows {
			if regions[i] == region {
				actual = append(actual, row)
				indices = append(indices, i)
			}
		}
		var order []int
		casimir, casimirTracks := ctx.Value(casimirTracksKey{}).(casimirTracksPlan)
		if casimirTracks {
			order = priorityFactoryEdgeOrder(&copyGraph, []priorityAllocation{casimir.supply})
		}
		parts, err := planTransportAllocationsInOrder(ctx, &copyGraph, actual, capacity, boundary, splitRoles, true, order)
		if err != nil {
			return nil, err
		}
		if casimirTracks {
			if err := verifyCasimirTracksZone(&copyGraph, actual, parts, casimir.supply); err != nil {
				return nil, err
			}
		}
		for _, p := range parts {
			if p.from >= 0 {
				p.from = indices[p.from]
			}
			if p.to >= 0 {
				p.to = indices[p.to]
			}
			result = append(result, p)
		}
	}
	totals := make([]materialRate, len(copyGraph.Edges))
	for _, p := range result {
		totals[p.edge] = exact.Add(totals[p.edge], p.rate)
	}
	for i, expected := range b.flowGraph.Edges {
		if !exact.Equal(totals[i], edgeAmount(expected)) {
			return nil, transportAllocationError(expected, totals[i], "实际重复区无法保持全部规范份额")
		}
	}
	return result, verifyTransportAllocationCapacity(b.flowGraph, rows, result, capacity)
}

// refineryCellBlockGeometry 先以实际设备和门确定各区，不让共库生产线在区域间交错。
func (b *builder) refineryCellBlockGeometry(ctx context.Context, units []denseSpatialUnit, rows []*transportRow, count int) ([][]denseSpatialUnit, []denseSpatialUnit, error) {
	regions, ok := refineryCellRowIndex(rows, count)
	if !ok {
		return nil, nil, refineryPairError("无法定位实际重复生产区域")
	}
	byRow := map[*transportRow]int{}
	for i, row := range rows {
		byRow[row] = regions[i]
	}
	gates := map[*placed]int{}
	for _, group := range b.byproductInputs {
		if region, exists := byRow[group.row]; exists {
			gates[group.gate] = region
		}
	}
	cells := make([][]denseSpatialUnit, count)
	// 真实汇流缓冲归入首个消费行所属的区域。
	intakes := map[*placed]int{}
	if _, active := ribbonPlan(ctx); active && b.denseMaterialNetworks != nil {
		for _, group := range b.denseMaterialNetworks.groups {
			if len(group.intake) > 0 {
				if _, ok := sameRibbonPartition(group); ok {
					intakes[group.intake[0]] = byRow[group.rows[0]]
				}
			}
		}
	}
	var external []denseSpatialUnit
	for _, u := range units {
		region := -1
		for _, row := range u.transportRows() {
			if r, exists := byRow[row]; exists {
				if region >= 0 && region != r {
					return nil, nil, refineryPairError("一体设备横跨两个重复区")
				}
				region = r
			}
		}
		for _, p := range u.entities {
			if r, exists := gates[p]; exists {
				region = r
			}
			if r, exists := intakes[p]; exists {
				region = r
			}
		}
		if region < 0 {
			external = append(external, u)
		} else {
			cells[region] = append(cells[region], u)
		}
	}
	for _, cell := range cells {
		if len(cell) == 0 {
			return nil, nil, refineryPairError("重复区域缺少实际生产实体")
		}
	}
	return cells, external, ctx.Err()
}

// placeRefineryCells 把各区的实物端口排近，再用相反朝向的重复刚体共同落位。
func (b *builder) placeRefineryCells(ctx context.Context, units []denseSpatialUnit, rows []*transportRow, count int, heightLimit float64) ([]denseSpatialUnit, error) {
	cells, external, err := b.refineryCellBlockGeometry(ctx, units, rows, count)
	if err != nil {
		return nil, err
	}
	joins := 0
	for i, cell := range cells {
		var n int
		if _, active := ribbonPlan(ctx); active && b.denseMaterialNetworks != nil {
			cell, n, err = b.dockExactSupplyRibbons(ctx, cell)
			if err != nil {
				return nil, err
			}
			joins += n
		}
		cells[i], n, err = b.dockRefineryCell(ctx, cell)
		if err != nil {
			return nil, err
		}
		joins += n
	}
	all := make([]denseSpatialUnit, 0, len(units))
	for i, cell := range cells {
		if i%2 != 0 {
			for _, u := range cell {
				rotatePlacedQuarter(u.entities, 2)
				for _, r := range u.transportRows() {
					r.quarterTurns = (r.quarterTurns + 2) % 4
				}
			}
		}
		all = append(all, cell...)
	}
	all = append(all, external...)
	saved := b.rememberNeighborPlacement(all)
	tight, _ := ctx.Value(refineryCellsTightKey{}).(bool)
	combined := make([]denseSpatialUnit, 0, count+len(external))
	pack := func() ([]denseSpatialUnit, error) {
		for index, cell := range cells {
			module := denseSpatialUnit{}
			for _, u := range cell {
				module.entities = append(module.entities, u.entities...)
				module.rows = append(module.rows, u.transportRows()...)
				module.ports = append(module.ports, u.ports...)
			}
			local := *b
			local.all = module.entities
			if err := local.placeRefineryFactory(ctx, cell, 1); err != nil {
				return nil, fmt.Errorf("炼化区%d：%w", index+1, err)
			}
			combined = append(combined, module)
		}
		combined = append(combined, external...)
		if err := b.placeRefineryFactory(ctx, combined, 1); err != nil {
			return nil, err
		}
		return combined, nil
	}
	placed := all
	if tight {
		if _, active := ribbonPlan(ctx); active && b.directBoundaryUnits != nil {
			all, err = b.denseStationMaterialUnitOrder(ctx, all, true)
			if err != nil {
				return nil, err
			}
			previousOrder := b.denseSpatialOrder
			b.denseSpatialOrder = 1
			defer func() { b.denseSpatialOrder = previousOrder }()
		}
		err = b.placeDenseSpatialUnits(ctx, all, heightLimit)
		if err != nil {
			return nil, err
		}
	} else {
		placed, err = pack()
	}
	whole := err == nil && !tight
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		saved.restore(b)
		// 大矩形装不下时仍保留严格区内配额、半周相向与已实接的刚体。
		if err := b.placeRefineryFactory(ctx, all, 1); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			saved.restore(b)
			if realErr := b.placeDenseSpatialUnits(ctx, all, heightLimit); realErr != nil {
				return nil, fmt.Errorf("%v；实体轮廓排版：%w", err, realErr)
			}
		}
		placed = all
	}
	_, casimir := ctx.Value(casimirTracksKey{}).(casimirTracksPlan)
	if len(b.machineRecycles) == 0 && !casimir {
		return nil, &blueprint.Error{Code: "GEN_E_FLOW", Message: "重复炼化区没有真实回流装配"}
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "refinery-repeat-cells", Status: "passed",
		Message: fmt.Sprintf("%d个重复区，整体分区落位%t，已实接地面接头%d条；净产物和回流保持原来源", count, whole, joins)})
	return placed, nil
}

// dockRefineryCell 试接区内独占高流量端口。真实优先门输入可被就地短接，但仍按原物料、原侧和原链终检。
func (b *builder) dockRefineryCell(ctx context.Context, units []denseSpatialUnit) ([]denseSpatialUnit, int, error) {
	type candidate struct {
		route *transportRoute
		prior *placed
	}
	routes := b.transportRoutingRoutes()
	use := map[*placed]int{}
	for _, route := range routes {
		use[route.end]++
	}
	_, wideband := ctx.Value(widebandRailsKey{}).(widebandRailsPlan)
	_, casimir := ctx.Value(casimirTracksKey{}).(casimirTracksPlan)
	wideband = wideband || casimir
	var candidates []candidate
	refineryOutputs := map[*transportRow]bool{}
	polymerRows := map[*transportRow]bool{}
	for _, r := range b.transportRoutes {
		if len(r.directArms) != 0 {
			refineryOutputs[r.from], refineryOutputs[r.to] = true, true
		}
	}
	for _, r := range b.transportRoutes {
		if refineryOutputs[r.from] && r.to != nil && !refineryOutputs[r.to] && len(r.directArms) == 0 {
			polymerRows[r.to] = true
		}
	}
	for _, route := range routes {
		if route.edge.FlowKind != "internal" || route.inputRole != recipeInputRole || route.start == nil || route.end == nil || route.end.output == nil ||
			route.start.a.z != 0 || route.end.a.z != 0 || route.routingEntry != nil || use[route.end] != 1 || route.start.output != nil ||
			len(route.path) == 0 || route.path[len(route.path)-1] != route.start {
			continue
		}
		if !wideband && !refineryOutputs[route.from] && !polymerRows[route.from] && !polymerRows[route.to] {
			continue
		}
		var previous *placed
		if len(route.path) >= 2 {
			previous = route.path[len(route.path)-2]
		} else {
			for _, u := range units {
				for _, p := range u.entities {
					if p.output == route.start && surfaceIsBelt(p.record.ItemID) {
						previous = p
						break
					}
				}
			}
		}
		if previous != nil {
			candidates = append(candidates, candidate{route, previous})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return exact.Cmp(candidates[i].route.rate, candidates[j].route.rate) > 0 })
	occupied := map[*placed]int{}
	for i, u := range units {
		for _, p := range u.entities {
			occupied[p] = i
		}
	}
	load := make([]int, len(units))
	joins := 0
	for _, job := range candidates {
		route := job.route
		a, aOK := occupied[route.start]
		c, cOK := occupied[route.end]
		if !aOK || !cOK || a == c || load[a]+load[c] >= 2 {
			continue
		}
		sinkRows := units[c].transportRows()
		dir, aOK := consumptionHeading(job.prior.a, route.start.a)
		heading, cOK := consumptionHeading(route.end.a, route.end.output.a)
		if !aOK || !cOK {
			continue
		}
		turn := 0
		for denseRotateVector(heading, turn) != dir {
			turn++
		}
		merged, ok, err := b.tryConsumptionJoin(ctx, units[a], units[c], route, job.prior)
		if err != nil {
			return nil, 0, err
		}
		if !ok {
			continue
		}
		merged.rows = append(append([]*transportRow(nil), units[a].transportRows()...), sinkRows...)
		for _, row := range sinkRows {
			if row != route.to {
				row.quarterTurns = (row.quarterTurns + turn) % 4
			}
		}
		units[a], units[c] = merged, denseSpatialUnit{}
		for _, p := range merged.entities {
			occupied[p] = a
		}
		load[a] += load[c] + 1
		joins++
	}
	result := units[:0]
	for _, u := range units {
		if len(u.entities) != 0 {
			result = append(result, u)
		}
	}
	return result, joins, nil
}
