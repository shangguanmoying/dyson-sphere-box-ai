package build

// 文件职责：规划普通单工序专用塔进料。边界：机出及其它候选继续使用原单层容量。

import (
	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/stationfeed"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

const stationBanksStackInputsKind = "station-banks-stacked-inputs"

// stationBankInputPlan 仅记录预检通过的候选行数。值类型随输入快照复制。
type stationBankInputPlan struct {
	rows   int
	counts [4]int
}

// planStationBankInputs 先保留旧容量证明，再为可独占塔口的进料建立候选。
// 输出仍按每行配置毛产出约束。输入只使用声明的满叠条件估算，终检必须证实端口和路径。
func planStationBankInputs(req Request, dataset *quant.Dataset) stationBankInputPlan {
	s := req.Setting
	if s.StationInputPilerLevel <= 1 || req.Mode != 3 && req.Mode != 4 || req.Density != densityStandard ||
		len(req.productions) != 1 || s.UseMixed || s.EnableIntermediateBuffer || s.EnableFlowMonitor || s.RequestStationWarpers {
		return stationBankInputPlan{}
	}
	p := req.productions[0]
	recipe, err := datasetRecipeForProduction(dataset, p)
	if err != nil || (p.MachineType != 1 && p.MachineType != 2) || !densePairRecipe(p, recipe) ||
		!densePairPortsSupported(p, recipe, s) || p.Capacity == nil || p.MachineCount <= 0 {
		return stationBankInputPlan{}
	}
	base, err := transport.BeltCapacityRat(s.BeltLv)
	if err != nil {
		return stationBankInputPlan{}
	}
	fullInput := exact.MustQuo(p.facts.ConfiguredGrossInputs[recipe.Items[0]], exact.Int(int64(p.MachineCount)))
	fullOutput := exact.MustQuo(p.facts.ConfiguredGrossOutputs[recipe.Results[0]], exact.Int(int64(p.MachineCount)))
	if !exact.IsPositive(fullInput) || !exact.IsPositive(fullOutput) {
		return stationBankInputPlan{}
	}
	limit := min(s.maxCount(p.MachineType), s.MaxMachineInALine,
		rateFloorCount(exact.MustQuo(exact.Mul(base, exact.Int(int64(s.StationInputPilerLevel))), fullInput)),
		rateFloorCount(exact.MustQuo(base, fullOutput)))
	if limit <= 0 {
		return stationBankInputPlan{}
	}
	count := (p.MachineCount + limit - 1) / limit
	if count > 4 {
		return stationBankInputPlan{}
	}
	plan := stationBankInputPlan{rows: count}
	rows := make([]stationBankRow, count)
	oversized := false
	balanced := (p.MachineCount + count - 1) / count
	for i, left := 0, p.MachineCount; left > 0; i++ {
		size := min(balanced, left)
		plan.counts[i] = size
		rows[i].maximum = exact.Mul(exact.Int(int64(size)), fullOutput)
		oversized = oversized || exact.Cmp(exact.Mul(exact.Int(int64(size)), fullInput), base) > 0
		left -= size
	}
	if !oversized || len(pairStationBanks(rows, base)) > 2 {
		return stationBankInputPlan{}
	}
	return plan
}

// stationBankStackEdges 只接受唯一的外供料及目标产物。普通及内部合流无法使用该候选的预算。
func stationBankStackEdges(input *PreparedInput, recipe quant.Recipe) (in, out quant.FlowEdge, ok bool) {
	if input.graph == nil || len(input.graph.Edges) != 2 {
		return in, out, false
	}
	for _, edge := range input.graph.Edges {
		if edge.FlowKind == "external-input" && edge.ItemID == recipe.Items[0] {
			in = edge
		}
		if edge.FlowKind == "target-output" && edge.ItemID == recipe.Results[0] {
			out = edge
		}
	}
	return in, out, in.ID != "" && out.ID != "" && in.TargetNodeID == out.SourceNodeID
}

func stationBankStackInputsEligible(input *PreparedInput) bool {
	if input.stationBanks.rows == 0 || input.policy.separateBelts || input.RequiresNativeSurface() {
		return false
	}
	recipe, err := datasetRecipeForProduction(input.dataset, input.request.productions[0])
	if err != nil {
		return false
	}
	_, _, ok := stationBankStackEdges(input, recipe)
	return ok
}

// planStationBankTransport 按已通过预检的整数行分拆唯一规范供需边。两边沿用同一机器份额，常规分配器完全不变。
func (b *builder) planStationBankTransport(input *PreparedInput) ([]*transportRow, error) {
	p := input.request.productions[0]
	recipe, err := datasetRecipeForProduction(input.dataset, p)
	if err != nil {
		return nil, err
	}
	in, out, ok := stationBankStackEdges(input, recipe)
	if !ok {
		return nil, &blueprint.Error{Code: "GEN_E_PORT_UNVERIFIED", Message: "塔集装候选需要唯一的外供和出货边"}
	}
	var rows []*transportRow
	for _, n := range input.stationBanks.counts {
		if n == 0 {
			break
		}
		row := &transportRow{owner: 0, count: n, info: p, recipe: recipe, inputs: map[int]*placed{}, inputStubs: map[int][]*placed{}}
		share := exact.Frac(int64(n), int64(p.MachineCount))
		feed := &transportRoute{edge: in, to: row, rate: exact.Mul(edgeAmount(in), share)}
		output := &transportRoute{edge: out, from: row, rate: exact.Mul(edgeAmount(out), share)}
		row.outputs = []*transportRoute{output}
		b.transportRoutes = append(b.transportRoutes, feed, output)
		rows = append(rows, row)
	}
	return rows, nil
}

func stationStackFullInput(route *transportRoute) materialRate {
	row := route.to
	return exact.MustQuo(exact.Mul(row.info.facts.ConfiguredGrossInputs[route.edge.ItemID], exact.Int(int64(row.count))), exact.Int(int64(row.info.MachineCount)))
}

// bindStationStackInput 在真实塔口写入后限定本候选的满载预算。最终独立终检仍须逐带复算。
func (b *builder) bindStationStackInput(tower *placed, port int, route *transportRoute) error {
	scenario := stationfeed.Scenario{StationPilerLevel: b.setting.StationInputPilerLevel}
	budget, err := stationfeed.InspectPort(tower.record, port, route.edge.ItemID, &scenario)
	if err == nil {
		_, _, err = budget.BeltLoadRat(b.setting.BeltLv, stationStackFullInput(route))
	}
	if err != nil {
		return transportAllocationError(route.edge, route.rate, err.Error())
	}
	route.stationStackInput = true
	return nil
}
