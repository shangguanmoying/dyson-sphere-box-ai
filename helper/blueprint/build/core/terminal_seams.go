package build

// 文件职责：从产品末端抽取不需经过喷涂的独占机间交接。
// 使用：塔黑盒局部机器行装配；边界：其它规范路线保持原实体接口。

import (
	"context"
	"fmt"
	"slices"
	"sort"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// terminalSeamsKey 职责：选择单个末端候选；使用：行规划和布线；边界：零值沿用原规格。
type terminalSeamsKey struct{}

// terminalSeamOptions 职责：记录是否比较常规与短接路径；使用：末端布线；边界：不修改物料合同。
type terminalSeamOptions struct{ compare bool }

// terminalSeamsEnabled 职责：检测正式末端候选；使用：行规划及布线；边界：其它候选沿用原路径。
func terminalSeamsEnabled(ctx context.Context) bool {
	_, ok := ctx.Value(terminalSeamsKey{}).(terminalSeamOptions)
	return ok
}

// terminalSeamsCompare 职责：在超密里比较实体短接与公共常规路由；使用：需保持高轨避障时；边界：两侧共用终检。
func terminalSeamsCompare(ctx context.Context) bool {
	options, _ := ctx.Value(terminalSeamsKey{}).(terminalSeamOptions)
	return options.compare
}

// terminalSeamsEligible 职责：发现可深入的单机塔末端；使用：公开枚举；边界：逐槽运力由装配和终检判断。
func terminalSeamsEligible(input *PreparedInput) bool {
	if !stationHubEligible(input) {
		return false
	}
	n := 0
	for node := range terminalSeamsDepth(input.graph) {
		p := input.request.productions[node]
		if p.MachineCount == 1 && p.IncreasePoints == 0 && (p.MachineType == 1 || p.MachineType == 2) {
			n++
		}
	}
	return n >= 2
}

// terminalSeamsDepth 职责：按交付边向上游确定有限工序；使用：末端识别；边界：输入是重建的规范图。
func terminalSeamsDepth(graph *quant.FlowGraph) map[int]int {
	owners, depths := map[string]int{}, map[string]int{}
	if graph == nil {
		return map[int]int{}
	}
	for _, n := range graph.Nodes {
		if n.Kind == "production" {
			owners[n.ID] = n.ProductionIndex
		}
	}
	for _, edge := range graph.Edges {
		if edge.FlowKind == "target-output" {
			depths[edge.SourceNodeID] = 0
		}
	}
	for level := range 5 {
		for _, edge := range graph.Edges {
			d, ok := depths[edge.TargetNodeID]
			_, known := depths[edge.SourceNodeID]
			if edge.FlowKind == "internal" && ok && d == level && !known {
				depths[edge.SourceNodeID] = level + 1
			}
		}
	}
	result := map[int]int{}
	for node, depth := range depths {
		if owner, ok := owners[node]; ok {
			result[owner] = depth
		}
	}
	return result
}

// terminalSeamFull 职责：独立求实际源和宿的毛能力；使用：候选与终检；边界：要求独占净流，保留目标喷涂需求。
func terminalSeamFull(route *transportRoute) (materialRate, materialRate, bool) {
	a, c, item := route.from, route.to, route.edge.ItemID
	if a == nil || c == nil || a == c || a.count != 1 || c.count != 1 || a.info.MachineCount != 1 || c.info.MachineCount != 1 ||
		route.edge.FlowKind != "internal" || route.inputRole != recipeInputRole || !exact.IsPositive(route.rate) ||
		len(a.outputs) != 1 || a.outputs[0] != route || len(a.recipe.Results) != 1 || a.recipe.Results[0] != item ||
		!slices.Contains(c.recipe.Items, item) || c.info.IncreasePoints != 0 || recipeHasMachineRecycle(a.recipe) || recipeHasMachineRecycle(c.recipe) ||
		a.info.Capacity == nil || c.info.Capacity == nil || a.info.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad ||
		c.info.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad {
		return exact.Zero(), exact.Zero(), false
	}
	offer := a.info.facts.ConfiguredGrossOutputs[item]
	need := c.info.facts.ConfiguredGrossInputs[item]
	netOut := a.info.netOutputs[item]
	netIn := c.info.netInputs[item]
	return offer, need, exact.IsPositive(offer) && exact.IsPositive(need) && exact.Cmp(offer, need) >= 0 &&
		exact.Cmp(route.rate, need) <= 0 && terminalEqualRate(netOut, route.rate) && terminalEqualRate(netIn, route.rate)
}

// terminalEqualRate 职责：精确比较规范份额；使用：校验同一原份额；边界：不容许补量。
func terminalEqualRate(a, c materialRate) bool {
	return exact.Equal(a, c)
}

// terminalSeamRoutes 职责：按交付距离筛选真实单源物料；使用：共网规划和其它实体组装前；边界：不把多个规范来源压入一条直递。
func (b *builder) terminalSeamRoutes(ctx context.Context) []*transportRoute {
	if !terminalSeamsEnabled(ctx) || b.flowGraph == nil {
		return nil
	}
	depth := terminalSeamsDepth(b.flowGraph)
	ins := map[denseMaterialInputKey]int{}
	for _, r := range b.transportRoutes {
		if r.to != nil && r.inputRole == recipeInputRole {
			ins[denseMaterialInputKey{r.to, r.edge.ItemID}]++
		}
	}
	var routes []*transportRoute
	for _, r := range b.transportRoutes {
		if r.from == nil || r.to == nil || ins[denseMaterialInputKey{r.to, r.edge.ItemID}] != 1 {
			continue
		}
		if value, ok := depth[r.to.owner]; !ok || value > 3 {
			continue
		}
		if _, _, ok := terminalSeamFull(r); !ok || r.from.info.MachineType < 1 || r.from.info.MachineType > 2 ||
			r.to.info.MachineType < 1 || r.to.info.MachineType > 2 {
			continue
		}
		routes = append(routes, r)
	}
	sort.SliceStable(routes, func(i, j int) bool {
		return depth[routes[i].to.owner] < depth[routes[j].to.owner]
	})
	return routes
}

// joinTerminalSeams 职责：在优先被消费的末端先建立真实直递连接；
// 使用：成行后、公共物料网实例化前；边界：试探失败保留原有轨道。
func (b *builder) joinTerminalSeams(ctx context.Context, units []denseSpatialUnit) ([]denseSpatialUnit, error) {
	byRow := map[*transportRow]int{}
	for i, unit := range units {
		for _, row := range unit.transportRows() {
			byRow[row] = i
		}
	}
	removed := map[int]bool{}
	installed, belts := 0, 0
	for _, route := range b.terminalSeamRoutes(ctx) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		a, ok := byRow[route.from]
		c, okC := byRow[route.to]
		if !ok || !okC || len(route.directArms) != 0 {
			continue
		}
		left, right := units[a], units[c]
		if a == c {
			left, right = terminalSplitJoinedUnit(left, route.from)
		}
		next, drop, err := b.tryTerminalSeam(ctx, left, right, route)
		if err != nil {
			return nil, err
		}
		if len(drop) == 0 {
			continue
		}
		installed++
		for node := range drop {
			if surfaceIsBelt(node.record.ItemID) {
				belts++
			}
		}
		// 每次提交后立即移除旧轨供下一次真实占位试探。
		b.all = keepBranchEntities(b.all, drop)
		if a != c {
			removed[a] = true
		}
		units[c] = next
		for _, row := range next.transportRows() {
			byRow[row] = c
		}
	}
	if installed == 0 {
		return units, nil
	}
	out := units[:0]
	for i, unit := range units {
		if !removed[i] {
			out = append(out, unit)
		}
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "terminal-seam-direct", Status: "passed",
		Message: fmt.Sprintf("%d条原规范边由占用独立真实槽位的机间臂承载，取消%d节专用机器轨和接头，余料口继续走实际带", installed, belts)})
	return out, nil
}

// terminalSplitJoinedUnit 职责：从已用带接合的单元分出一个可试放的生产行。
// 使用：原来的末端输料带将整段撤除时；边界：真实指针审计禁止拆开其它连接。
func terminalSplitJoinedUnit(unit denseSpatialUnit, source *transportRow) (denseSpatialUnit, denseSpatialUnit) {
	left := denseSpatialUnit{row: source}
	right := denseSpatialUnit{bent: true}
	for _, row := range unit.transportRows() {
		if row != source {
			right.rows = append(right.rows, row)
		}
	}
	for _, node := range unit.entities {
		if node.owner == source.owner {
			left.entities = append(left.entities, node)
		} else {
			right.entities = append(right.entities, node)
		}
	}
	for _, port := range unit.ports {
		if port.head.owner == source.owner {
			left.ports = append(left.ports, port)
		} else {
			right.ports = append(right.ports, port)
		}
	}
	return left, right
}
