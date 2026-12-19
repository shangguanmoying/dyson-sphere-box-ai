package build

// 文件职责：按实际机器和规范边份额建立可独立装箱的生产单元。
// 使用：通用物流塔黑盒候选在建立带路之前启用；边界：整机及所有剩余物流仍参加公共终检。

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// stationProcessCellsKey 职责：标记已进入通用塔黑盒单元装配；使用：分行、分配和摆位；边界：不由通用解析器隐式设置。
type stationProcessCellsKey struct{}

// HasStationProcessCells 职责：在派发前识别可分入同一制造单元的实际内部供需；使用：与成品装配共用必要条件；边界：库存、端口、槽位仍逐候选验证。
func (input *PreparedInput) HasStationProcessCells() bool { return processCellGraph(input.graph) }

func processCellGraph(g *quant.FlowGraph) bool {
	return g != nil && !hasCascadeOutputs(g) && slices.ContainsFunc(g.Edges, func(e quant.FlowEdge) bool { return e.FlowKind == "internal" })
}

// maxStationProcessCells 职责：限制各塔黑盒的重复物流单元数量；使用：整机分区及端口归组；边界：额外设备仍进入合法容量行。
const maxStationProcessCells = 8

// usesStationProcessCells 职责：读取候选局部装配策略；使用：分行等步骤；边界：缺省沿原布局。
func usesStationProcessCells(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	active, _ := ctx.Value(stationProcessCellsKey{}).(bool)
	return active
}

// usesCompactStationProcessCells 职责：选择保留完整容量行的普通双面工序候选。
// 使用：共轨、拆行和塔口摆位；边界：普通工序原候选和密铺布局仍使用各自的分区。
func usesCompactStationProcessCells(ctx context.Context) bool {
	return usesStationProcessCells(ctx) && productionPackingOptions(ctx).StandardPairedRows
}

// recordStationProcessAllocation 职责：登记已按行核销的单元和尾料份额；使用：分配结束。
// 边界：只统计实际行归属，完整路径碰撞与逐带满载仍由正式规则负责。
func (b *builder) recordStationProcessAllocation(rows []*transportRow, parts []transportRowAllocation) {
	cells := map[int]bool{}
	local, remainder := 0, 0
	for _, row := range rows {
		cells[row.processCell] = true
	}
	for _, part := range parts {
		if part.from < 0 || part.to < 0 {
			continue
		}
		if rows[part.from].processCell == rows[part.to].processCell {
			local++
		} else {
			remainder++
		}
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "station-process-cell-allocation", Status: "passed",
		Message: fmt.Sprintf("%d个整机工序单元优先消费%d条同区规范份额；%d条非整比跨区份额保留并继续按实物路线核验", len(cells), local, remainder)})
}

// planStationProcessRows 职责：按主要工序的单带满载分组数建立真实整数子单元。
// 使用：规范边分配之前；边界：不足一个机器的份额留给其它单元，全部列仍受本物料单带及设置上限约束。
func (b *builder) planStationProcessRows(rows []*transportRow) ([]*transportRow, error) {
	cells := 2
	limits := make(map[int]int)
	offered := make(map[int]int)
	for _, row := range rows {
		offered[row.owner] = max(offered[row.owner], row.count)
		if _, ok := limits[row.owner]; ok {
			continue
		}
		limit, err := productionBeltRowLimit(row.info, row.recipe, b.setting, b.setting.productionRowLimit(row.info.MachineType))
		if err != nil {
			return nil, err
		}
		limits[row.owner] = limit
		cells = max(cells, min(maxStationProcessCells, (row.info.MachineCount+limit-1)/limit))
	}
	if b.policy.density == densityStandard {
		// 每个支区可布多根独立容量轨。减少整区数量，给塔及其余量接口保留共享空间。
		cells = max(2, (cells+1)/2)
	}
	compact := b.policy.density == densityStandard && usesCompactStationProcessCells(b.generationCtx)
	if shape, active := compactStationProcessShapeFrom(b.generationCtx); compact && active {
		cells = shape.cells
	}
	var cuts []int
	if bulk, active := stationBulkProcessPlanFrom(b.generationCtx); active {
		for _, row := range rows {
			if row.owner == bulk.owner {
				cuts = stationBulkProcessCuts(row.info.MachineCount, limits[row.owner], bulk.cells)
				cells = len(cuts) - 1
				break
			}
		}
	}
	result := make([]*transportRow, 0, len(rows))
	seen := make(map[int]bool)
	for _, row := range rows {
		if seen[row.owner] {
			continue
		}
		seen[row.owner] = true
		total := row.info.MachineCount
		bulk, bulkActive := stationBulkProcessPlanFrom(b.generationCtx)
		limit := limits[row.owner]
		if compact && row.info.MachineType == 6 {
			// 研究站继续采用该种子核过的堆叠列跨度，整组供料不把实际堆叠拓展成过长的刚体。
			limit = min(limit, offered[row.owner])
		}
		bands := (total + limit - 1) / limit
		if compact || bulkActive && row.owner != bulk.owner && bands < cells {
			// 较低流量的入口和成品汇集不随每座原料塔复制。一根容量带所属的机器从中点归入支区。
			for group := 0; group < bands; group++ {
				start := group * total / bands
				stop := (group + 1) * total / bands
				cell := 1 + (start+stop)*cells/(2*total)
				copy := *row
				copy.processCell, copy.count = cell, stop-start
				copy.inputs, copy.inputStubs = map[int]*placed{}, map[int][]*placed{}
				result = append(result, &copy)
			}
			continue
		}
		for cell := 1; cell <= cells; cell++ {
			// 累积分配控制整数尾排误差，使不同工序的差额不在同一端累积。
			before := ((cell-1)*total + cells/2) / cells
			after := (cell*total + cells/2) / cells
			if len(cuts) != 0 {
				sourceTotal := cuts[len(cuts)-1]
				before = (cuts[cell-1]*total + sourceTotal/2) / sourceTotal
				after = (cuts[cell]*total + sourceTotal/2) / sourceTotal
			}
			for left := after - before; left > 0; {
				copy := *row
				copy.processCell, copy.count = cell, min(left, limits[row.owner])
				copy.inputs, copy.inputStubs = map[int]*placed{}, map[int][]*placed{}
				result = append(result, &copy)
				left -= copy.count
			}
		}
	}
	return result, nil
}

// allocateProcessCellEdge 职责：先核销同一单元的真实供需；使用：每条原有内部边的逐份额分配。
// 边界：不超出规范边、实际行的余量或单带上限，剩余跨区份额交给原分配器。
func allocateProcessCellEdge(parts []transportRowAllocation, edge int, rows []*transportRow, sources, targets []rowFlow, left, capacity materialRate) ([]transportRowAllocation, materialRate) {
	start := 0
	for i := range sources {
		source := &sources[i]
		cell := rows[source.row].processCell
		for start < len(targets) && rows[targets[start].row].processCell < cell {
			start++
		}
		for j := start; j < len(targets) && rows[targets[j].row].processCell == cell && exact.IsPositive(left) && exact.IsPositive(source.remaining); j++ {
			target := &targets[j]
			if !exact.IsPositive(target.remaining) {
				continue
			}
			rate := exact.Min(exact.Min(source.remaining, target.remaining), exact.Min(left, capacity))
			source.remaining, target.remaining = exact.Sub(source.remaining, rate), exact.Sub(target.remaining, rate)
			parts = append(parts, transportRowAllocation{edge: edge, from: source.row, to: target.row, rate: rate, role: target.role})
			left = exact.Sub(left, rate)
		}
	}
	return parts, left
}

// processCellTowerSlots 职责：把同一单元的真实供料和出货按塔面顺序排列。
// 使用：库存分配之后、实际塔口创建之前；边界：只置换同塔端口次序，保留12口和库存承载条件。
func processCellTowerSlots(indices []int, routes []*transportRoute) []int {
	cell := func(index int) int {
		route := routes[index]
		if route.to != nil {
			return route.to.processCell
		}
		return route.from.processCell
	}
	sort.SliceStable(indices, func(i, j int) bool { return cell(indices[i]) < cell(indices[j]) })
	return []int{10, 9, 11, 1, 2, 0, 7, 6, 8, 4, 3, 5}
}

// groupStationProcessCells 职责：就地装箱各单元，并把服务单一单元的实际塔或汇流附件纳入其中。
// 使用：真实端口装配后；边界：服务多个单元的塔保留独立摆位，局部装箱无解时恢复原坐标。
func (b *builder) groupStationProcessCells(ctx context.Context, units []denseSpatialUnit, height float64) ([]denseSpatialUnit, error) {
	bulk, bulkActive := stationBulkProcessPlanFrom(ctx)
	form, compact := compactStationProcessShapeFrom(ctx)
	if b.policy.density == densityDense && !bulkActive || compact && form.cells == 1 {
		// 同区短接已作为刚体保留。其余机排允许交错进入塔和不同工序之间的真实空隙。
		return units, nil
	}
	owners := make(map[*placed]int, len(b.all))
	cellOf := make([]int, len(units))
	for i, unit := range units {
		for _, row := range unit.transportRows() {
			if cellOf[i] != 0 && cellOf[i] != row.processCell {
				cellOf[i] = -1
				break
			}
			cellOf[i] = row.processCell
		}
		for _, node := range unit.entities {
			owners[node] = i
		}
	}
	attachments := make([]int, len(units))
	rawSource := make(map[int][maxStationProcessCells + 1]int)
	for _, route := range b.transportRoutingRoutes() {
		source, sourceOK := owners[route.transportSource()]
		target, targetOK := owners[route.end]
		if !sourceOK || !targetOK || source == target {
			continue
		}
		if bulkActive && route.from == nil && route.to != nil && route.to.owner == bulk.owner && route.edge.ItemID == bulk.item {
			load := rawSource[source]
			load[route.to.processCell]++
			rawSource[source] = load
		}
		if cellOf[source] != 0 && cellOf[target] == 0 {
			source, target = target, source
		}
		if cellOf[source] != 0 || cellOf[target] <= 0 {
			continue
		}
		if attachments[source] == 0 {
			attachments[source] = cellOf[target]
		} else if attachments[source] != cellOf[target] {
			attachments[source] = -1
		}
	}
	if bulkActive {
		taken := [maxStationProcessCells + 1]bool{}
		for i := range units {
			cell, largest := 0, 0
			for c, n := range rawSource[i] {
				if c > 0 && !taken[c] && n > largest {
					cell, largest = c, n
				}
			}
			if cell > 0 {
				attachments[i], taken[cell] = cell, true
			}
		}
	}
	cells := [maxStationProcessCells + 1][]denseSpatialUnit{}
	result := make([]denseSpatialUnit, 0, len(units))
	for i, unit := range units {
		cell := cellOf[i]
		if cell == 0 {
			cell = attachments[i]
		}
		if cell <= 0 || compact && !form.dominant && len(unit.transportRows()) == 0 {
			result = append(result, unit)
		} else {
			cells[cell] = append(cells[cell], unit)
		}
	}
	var assembled int
	for _, units := range cells {
		if len(units) < 2 {
			result = append(result, units...)
			continue
		}
		merged := denseSpatialUnit{}
		var area float64
		for _, unit := range units {
			merged.entities = append(merged.entities, unit.entities...)
			merged.rows = append(merged.rows, unit.transportRows()...)
			merged.ports = append(merged.ports, unit.ports...)
			low, high := bounds(unit.entities)
			area += (high.x - low.x + 1) * (high.y - low.y + 1)
		}
		probe := *b
		probe.all, probe.logistics, probe.denseSpatialOrder = merged.entities, nil, 3
		earlier := probe.rememberNeighborPlacement(units)
		local := context.WithValue(ctx, densityPolarRootKey{}, false)
		options := productionPackingOptions(ctx)
		options.ClusterRows, options.GroupConnectedUnits = false, bulkActive || compact
		local = options.apply(local)
		// 局部刚体可沿实际机排展开，整厂再比较横向与纵向朝向。
		policy := *probe.policy
		shape := *policy.shape
		shape.PackingPreferredAspect = shape.MaxAspect
		scale := 1.25
		if bulkActive {
			// 并排的多塔支区优先保存近方形轮廓，避免本地长带和整场留白。
			shape.PackingPreferredAspect = 1
			scale = 1.12
		}
		if compact {
			shape.PackingPreferredAspect = min(shape.MaxAspect, 2)
			if form.dominant {
				shape.PackingPreferredAspect = shape.PreferredAspect
			}
		}
		policy.shape, probe.policy = &shape, &policy
		_, err := probe.packDenseSpatialUnits(local, units, min(height, math.Max(12, math.Ceil(math.Sqrt(area)*scale))), false)
		if err != nil {
			earlier.restore(&probe)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			result = append(result, units...)
			continue
		}
		assembled++
		result = append(result, merged)
	}
	if assembled == 0 {
		return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "没有可合并的物流塔工序单元"}
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "station-process-cells", Status: "passed",
		Message: fmt.Sprintf("%d个工序单元按同区规范份额装配，对外库存及未消化余量仍逐边核验", assembled)})
	return result, nil
}
