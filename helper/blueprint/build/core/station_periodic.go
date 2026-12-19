package build

// 文件职责：由已核验的产能和规范边推导相同的制造单元。

import (
	"context"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

const stationPeriodicKind = "station-periodic"
const periodicMaxCopies = 12

type periodicPlan struct {
	mallPhases machineDirectSeamOffsets
	copies     int
	facts      machineDirectFacts
	routes     []*transportRoute
	wires      []machineDirectWire
}

func periodicUnsupported(reason string) error {
	return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "重复制造单元：" + reason}
}

// periodicRepeatCount 求所有生产组的最大公约数和单元实际机数。
func periodicRepeatCount(productions []productionLine) (int, int) {
	divisor, total := 0, 0
	for _, p := range productions {
		if p.MachineCount <= 0 || p.MachineCount > 10000 {
			return 0, 0
		}
		total += p.MachineCount
		a, b := divisor, p.MachineCount
		for b != 0 {
			a, b = b, a%b
		}
		divisor = a
	}
	if divisor == 0 {
		return 0, 0
	}
	return divisor, total / divisor
}

func stationPeriodicEligible(input *PreparedInput) bool {
	if !periodicStationRequest(input) {
		return false
	}
	req := input.request
	copies, size := periodicRepeatCount(req.productions)
	if copies < 2 || copies > periodicMaxCopies || size > machineDirectMaxRows {
		return false
	}
	for _, p := range req.productions {
		if !periodicStationProduction(p) {
			return false
		}
	}
	return true
}

func periodicStationRequest(input *PreparedInput) bool {
	req := input.request
	if input.policy.separateBelts || (req.Mode != 3 && req.Mode != 4) ||
		req.Setting.EnableIntermediateBuffer || req.Setting.EnableFlowMonitor ||
		req.Setting.UseMixed || len(req.Plan.Targets) != 1 || len(req.Plan.Leftovers) != 0 ||
		len(req.productions) < 2 || !stationCellSurfaceAvailable(input) {
		return false
	}
	return true
}

func periodicStationProduction(p productionLine) bool {
	return p.Capacity != nil && p.Capacity.Basis == quant.ProductionCapacityBasisConfiguredFullLoad &&
		exact.Equal(p.facts.ExactMachineCount, exact.Int(int64(p.MachineCount))) &&
		p.IncreasePoints == 0 && (p.MachineType == 1 || p.MachineType == 2)
}

// planPeriodicStation 仅对局部求份额，路线身份沿用完整规范边。
func (b *builder) planPeriodicStation(ctx context.Context, input *PreparedInput) (periodicPlan, error) {
	if !stationPeriodicEligible(input) {
		return periodicPlan{}, periodicUnsupported("配置满载的整数比例、原型或附件超出范围")
	}
	productions := input.request.productions
	copies, size := periodicRepeatCount(productions)
	return b.planPeriodicStationScope(ctx, input, nil, copies, size)
}

// planPeriodicStationScope 分配一个实际制造单元。切面只在分配阶段去掉远端生产节点，规范边身份始终保留。
func (b *builder) planPeriodicStationScope(ctx context.Context, input *PreparedInput, selected map[int]bool, copies, size int) (periodicPlan, error) {
	productions := input.request.productions
	inScope := func(owner int) bool { return selected == nil || selected[owner] }
	facts := machineDirectFacts{names: make(map[*transportRow]int, size)}
	items := make([]int, 0, size)
	for _, owner := range b.flowGraph.ProductionOrder {
		if !inScope(owner) {
			continue
		}
		p := productions[owner]
		recipe, err := datasetRecipeForProduction(input.dataset, p)
		if err != nil {
			return periodicPlan{}, err
		}
		if len(recipe.Results) != 1 || recipeHasMachineRecycle(recipe) {
			return periodicPlan{}, periodicUnsupported("需要单产物和独立供料")
		}
		for range p.MachineCount / copies {
			row := &transportRow{owner: owner, count: 1, info: p, recipe: recipe}
			facts.names[row] = len(facts.rows)
			facts.rows = append(facts.rows, row)
			items = append(items, p.MachineID)
		}
	}
	graph := *b.flowGraph
	graph.Digest = ""
	graph.Balances = nil
	graph.Nodes, graph.Edges = nil, nil
	points := map[string]bool{}
	for _, node := range b.flowGraph.Nodes {
		if node.Kind != "production" || inScope(node.ProductionIndex) {
			graph.Nodes = append(graph.Nodes, node)
		}
		points[node.ID] = node.Kind == "production" && inScope(node.ProductionIndex)
	}
	var original []quant.FlowEdge
	for _, edge := range b.flowGraph.Edges {
		if !points[edge.SourceNodeID] && !points[edge.TargetNodeID] {
			continue
		}
		original = append(original, edge)
		part, err := partitionEdge(edge, copies)
		if err != nil {
			return periodicPlan{}, err
		}
		edge = part
		graph.Edges = append(graph.Edges, edge)
	}
	capacity := b.logistics.beltCapacity
	parts, err := planTransportAllocations(ctx, &graph, facts.rows, capacity, capacity, true, false)
	if err != nil {
		return periodicPlan{}, err
	}
	plan := periodicPlan{copies: copies, facts: facts}
	for _, part := range parts {
		route := &transportRoute{edge: original[part.edge], rate: part.rate, inputRole: part.role}
		if part.from >= 0 {
			route.from = facts.rows[part.from]
			route.from.outputs = append(route.from.outputs, route)
		}
		if part.to >= 0 {
			route.to = facts.rows[part.to]
		}
		switch route.edge.FlowKind {
		case "internal":
			if route.from == route.to {
				return periodicPlan{}, periodicUnsupported("内部份额缺少不同的真实配方端")
			}
			if route.from != nil && route.to != nil {
				plan.wires = append(plan.wires, machineDirectWire{part.from, part.to, route})
			}
		case "external-input":
			if route.from != nil || route.to == nil {
				return periodicPlan{}, periodicUnsupported("原料份额缺少实际消费端")
			}
		case "target-output":
			if route.from == nil || route.to != nil {
				return periodicPlan{}, periodicUnsupported("出货份额缺少实际生产端")
			}
		default:
			return periodicPlan{}, periodicUnsupported("规范图含有当前单元未支持的边")
		}
		plan.routes = append(plan.routes, route)
	}
	if len(plan.wires) == 0 || len(plan.routes) > 32 {
		return periodicPlan{}, periodicUnsupported("局部份额数超出范围")
	}
	plan.facts.prototypes, err = b.machineDirectPrototypes(items)
	return plan, err
}
