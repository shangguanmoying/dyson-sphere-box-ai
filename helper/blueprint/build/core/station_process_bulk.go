package build

// 文件职责：把由大宗外供物料主导的黑盒塔场按真实容量轨和塔口组织。
// 使用：工序单元候选；边界：不增加原料带宽，不改物流库存及终检，不能局部接通的份额继续全场寻路。

import (
	"context"
	"math"
	"slices"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

// stationBulkProcessKey 职责：在一次塔场装配中携带已识别的主供料工序；使用：分行及局部刚体布置；边界：不跨候选共享。
type stationBulkProcessKey struct{}

// stationBulkProcessPlan 职责：保存大宗原料的消费设备归属和可解释的塔侧分区数；使用：整数容量轨分组；边界：不能替代真实塔口计数。
type stationBulkProcessPlan struct {
	owner, item, cells int
}

// HasBulkStationProcessCells 职责：供塔候选枚举识别需要按大宗原料组织的密铺输入。
// 使用：允许既有枢纽黑盒作为工序种子；边界：不装配、不替代实际设备和库存端口验证。
func (input *PreparedInput) HasBulkStationProcessCells() bool {
	if input == nil || input.request.Density != densityDense || input.request.Mode < 3 || input.request.Mode > 4 {
		return false
	}
	capacity, err := transport.BeltCapacityRat(input.request.Setting.BeltLv)
	if err != nil {
		return false
	}
	_, detected := stationBulkProcess(input.graph, capacity)
	return detected
}

// stationBulkProcess 职责：用规范边和所选带宽识别占多数塔带口的独占大宗原料。
// 使用：密铺工序单元；边界：多个消费工序共用同一原料时继续原布局，实际扇出仍由实体需求计算。
func stationBulkProcess(graph *quant.FlowGraph, capacity materialRate) (stationBulkProcessPlan, bool) {
	if graph == nil || !exact.IsPositive(capacity) {
		return stationBulkProcessPlan{}, false
	}
	nodes := make(map[string]int)
	for _, node := range graph.Nodes {
		if node.Kind == "production" {
			nodes[node.ID] = node.ProductionIndex
		}
	}
	rawPorts := 0
	best := 0
	var plan stationBulkProcessPlan
	for _, edge := range graph.Edges {
		if edge.FlowKind != "external-input" && edge.FlowKind != "target-output" && edge.FlowKind != "leftover" {
			continue
		}
		lanes := rateCeilCount(exact.MustQuo(edgeAmount(edge), capacity))
		rawPorts += lanes
		owner, production := nodes[edge.TargetNodeID]
		if edge.FlowKind == "external-input" && production && lanes > best {
			best, plan.owner, plan.item = lanes, owner, edge.ItemID
		}
	}
	if best <= 12 || best <= rawPorts-best {
		return stationBulkProcessPlan{}, false
	}
	for _, edge := range graph.Edges {
		if owner, ok := nodes[edge.TargetNodeID]; edge.ItemID == plan.item && edge.FlowKind == "external-input" && ok && owner != plan.owner {
			return stationBulkProcessPlan{}, false
		}
	}
	// 支区按大宗带计算，留出邻近工序的接驳端。支区数量可以多于实际库存规划所得的塔数。
	target := 12 - min(2, rawPorts-best)
	plan.cells = min(maxStationProcessCells, (best+target-1)/target)
	return plan, true
}

// stationBulkProcessPlanFrom 职责：读取当前已启用的大宗原料分区；使用：公共分行和装箱回调；边界：缺省沿用普通工序单元。
func stationBulkProcessPlanFrom(ctx context.Context) (stationBulkProcessPlan, bool) {
	if ctx == nil {
		return stationBulkProcessPlan{}, false
	}
	plan, ok := ctx.Value(stationBulkProcessKey{}).(stationBulkProcessPlan)
	return plan, ok
}

// stationBulkProcessCuts 职责：沿满载机排队列按真实带条数分区。
// 使用：剩余工序按主供料支区累计整机比例拆分；边界：原料尾排只出现一次，未消化的比例差走跨区物料边。
func stationBulkProcessCuts(total, limit, cells int) []int {
	lanes := (total + limit - 1) / limit
	cuts := make([]int, min(lanes, cells)+1)
	for i := 1; i < len(cuts); i++ {
		boundary := (i*lanes + (len(cuts)-1)/2) / (len(cuts) - 1)
		cuts[i] = min(total, boundary*limit)
	}
	return cuts
}

// stationBulkPlacementMargin 职责：给紧邻生产设备保留球面扣除余量。
// 使用：大宗密铺工序装箱实体轮廓；边界：只收紧试摆净空，碰撞及相关分拣器规则仍独立终验。
func stationBulkPlacementMargin(ctx context.Context) float32 {
	_, active := stationBulkProcessPlanFrom(ctx)
	if !active {
		return 0
	}
	zone, _ := ctx.Value(densityLatitudeKey{}).(string)
	band, _, err := densityContextBand(ctx, zone, defaultSurfaceGridSegment)
	if err != nil {
		return .32
	}
	outer := max(math.Abs(float64(band.low)), math.Abs(float64(band.high)))
	squeeze := 1 - math.Cos(outer*math.Pi/500)
	return float32(max(.32, 2*squeeze))
}

// reassignBulkProcessTowerPorts 职责：把每个大宗供料支区的真实带尽量安排在同一塔。
// 使用：原有最少塔规划之后；边界：保持原塔数、每塔十二口及真实库存约束，无完整分配时沿用原塔表。
func reassignBulkProcessTowerPorts(plan *denseStationBoundaryPlan, bulk stationBulkProcessPlan, inventory stationInventory) {
	stocks := make([]denseStationTower, len(plan.towers))
	cellTower := map[int]int{}
	primaryCells := make([]int, len(stocks))
	used := make([]bool, len(plan.routes))
	var rawTail []int
	add := func(tower, index int) bool {
		return addStationProcessPort(&stocks[tower], plan.routes[index], index, inventory)
	}
	for i, route := range plan.routes {
		if route.to == nil || route.to.owner != bulk.owner || route.edge.ItemID != bulk.item || route.to.processCell == 0 {
			continue
		}
		cell := route.to.processCell
		tower, found := cellTower[cell]
		if !found {
			tower = len(cellTower)
			if tower < len(stocks) {
				cellTower[cell], primaryCells[tower] = tower, cell
			}
		}
		if tower >= len(stocks) || !add(tower, i) {
			rawTail = append(rawTail, i)
			continue
		}
		used[i] = true
	}
	order := make([]int, len(stocks))
	for i := range order {
		order[i] = i
	}
	for _, index := range rawTail {
		cell := plan.routes[index].to.processCell
		// 一个支区没有整塔时，先借用相邻支区的空口；不把其它已经同塔的原料带打散。
		slices.SortStableFunc(order, func(a, c int) int {
			return absInt(primaryCells[a]-cell) - absInt(primaryCells[c]-cell)
		})
		for _, tower := range order {
			if add(tower, index) {
				used[index] = true
				break
			}
		}
		if !used[index] {
			return
		}
	}
	for i, route := range plan.routes {
		if used[i] {
			continue
		}
		row := route.to
		if row == nil {
			row = route.from
		}
		tower, found := cellTower[row.processCell]
		if found && add(tower, i) {
			continue
		}
		assigned := false
		for j := range stocks {
			if add(j, i) {
				assigned = true
				break
			}
		}
		if !assigned {
			return
		}
	}
	for _, stock := range stocks {
		if len(stock.routes) == 0 {
			return
		}
	}
	plan.towers = stocks
}
