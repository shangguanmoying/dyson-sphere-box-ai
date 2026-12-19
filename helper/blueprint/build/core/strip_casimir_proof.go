package build

// 文件职责：从最终编号、原版配方和实体连接重建卡晶工厂的单件运输证据。

import (
	"context"
	"fmt"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

const (
	stripProofTitanium = 1106
	stripProofCrystal  = 1118
	stripProofHydrogen = 1120
	stripProofGraphene = 1123
	stripProofProduct  = 1126
	stripProofBoundary = -1
)

type stripProofProduction struct {
	info productionLine
	in   map[int]materialRate
	out  map[int]materialRate
	dose materialRate
}

type stripProofEdge struct{ item, source, sink int }

type stripProofPort struct {
	tower, item int
	slot        int8
	receive     bool
}

type stripCasimirProof struct {
	*packedColliderNetwork
	catalog     *placement.Catalog
	capacity    materialRate
	doseItem    int
	digest      string
	stages      []stripProofProduction
	edges       map[stripProofEdge]quant.FlowEdge
	owner       []int
	material    []int
	boundary    map[int]stripProofPort
	actions     [][]stripProofAction
	gateSlot    map[int]int8
	first, last []int
	nodes       []stripProofNode
	order       []int
	doseUse     map[int]map[int]materialRate
	shares      []stripProofShare
	peak        []materialRate
}

func stripCasimirError(format string, args ...any) error {
	return &blueprint.Error{Code: "GEN_E_PORT_UNVERIFIED", Message: "卡晶直构实物：" + fmt.Sprintf(format, args...)}
}

// proveStripCasimir 职责：独立证明实物生产、混源优先、供剂和塔收货；使用：冻结记录与编码回读；边界：仅覆盖四段卡晶生产、无堆叠、无分流回环。
func proveStripCasimir(ctx context.Context, records []blueprint.Building, frame *surfaceEncoding, req Request) (*stripCasimirProof, error) {
	if frame == nil {
		return nil, stripCasimirError("缺少实际最终坐标系")
	}
	if err := validateFinalReferences(ctx, records); err != nil {
		return nil, err
	}
	network, err := newPackedColliderNetwork(ctx, records, frame)
	if err != nil {
		return nil, err
	}
	catalog, err := placement.LoadCatalog()
	if err != nil {
		return nil, err
	}
	capacity, err := transport.BeltCapacityRat(3)
	if err != nil {
		return nil, err
	}
	p := &stripCasimirProof{
		packedColliderNetwork: network, catalog: catalog, capacity: capacity,
		owner: make([]int, len(records)), material: make([]int, len(records)),
		boundary: map[int]stripProofPort{}, gateSlot: map[int]int8{},
		actions: make([][]stripProofAction, len(records)), doseUse: map[int]map[int]materialRate{},
		peak: make([]materialRate, len(records)),
	}
	if err := p.readPlan(ctx, req); err != nil {
		return nil, err
	}
	if err := p.readEntities(ctx); err != nil {
		return nil, err
	}
	if err := p.traceMaterials(ctx); err != nil {
		return nil, err
	}
	if err := p.readDraws(ctx); err != nil {
		return nil, err
	}
	if err := p.readSprayers(ctx); err != nil {
		return nil, err
	}
	if err := p.buildEventGraph(ctx); err != nil {
		return nil, err
	}
	if err := p.verifyHydrogen(ctx); err != nil {
		return nil, err
	}
	if err := p.measure(ctx, false); err != nil {
		return nil, err
	}
	if err := p.measure(ctx, true); err != nil {
		return nil, err
	}
	if err := p.verifyShares(ctx); err != nil {
		return nil, err
	}
	return p, nil
}

func stripSameRate(a, b materialRate) bool {
	return exact.Equal(a, b)
}

func (p *stripCasimirProof) readPlan(ctx context.Context, req Request) error {
	plan := req.Plan
	if len(plan.Productions) != 4 || len(plan.Targets) != 1 || plan.Targets[0].ItemID != stripProofProduct || len(plan.Leftovers) != 0 {
		return stripCasimirError("需要四段卡晶量化工况，联产品须全部用于生产")
	}
	dataset, err := quant.LoadDataset(plan.Dataset)
	if err != nil {
		return err
	}
	graph, err := quant.BuildFlowGraphContext(ctx, plan)
	if err != nil {
		return err
	}
	p.digest = graph.Digest
	p.edges = make(map[stripProofEdge]quant.FlowEdge, len(graph.Edges))
	wanted := map[int]bool{stripProofTitanium: true, stripProofCrystal: true, stripProofGraphene: true, stripProofProduct: true}
	lookup := make(map[string]quant.FlowNode, len(graph.Nodes))
	for _, node := range graph.Nodes {
		lookup[node.ID] = node
	}
	in, out := make([]map[int]materialRate, 4), make([]map[int]materialRate, 4)
	for i := range in {
		in[i], out[i] = map[int]materialRate{}, map[int]materialRate{}
	}
	for _, edge := range graph.Edges {
		source, sink := lookup[edge.SourceNodeID], lookup[edge.TargetNodeID]
		key := stripProofEdge{edge.ItemID, source.ProductionIndex, sink.ProductionIndex}
		if _, exists := p.edges[key]; exists || key.source == key.sink {
			return stripCasimirError("规范边 %s 无独立生产或边界归属", edge.ID)
		}
		p.edges[key] = edge
		if key.source >= 0 {
			out[key.source][key.item] = exact.Add(out[key.source][key.item], edgeAmount(edge))
		}
		if key.sink >= 0 {
			in[key.sink][key.item] = exact.Add(in[key.sink][key.item], edgeAmount(edge))
		}
	}
	machineCount := 0
	chem, casimir := -1, -1
	for owner, production := range req.productions {
		if !wanted[production.MainItemID] || !stripSameRate(production.facts.ExactMachineCount, exact.Int(int64(production.MachineCount))) {
			return stripCasimirError("工序 %d 缺少可逐机核销的满载份额", owner)
		}
		delete(wanted, production.MainItemID)
		facts, err := quant.ValidatedProductionFacts(dataset, production.Production)
		if err != nil {
			return err
		}
		dose := productionSprayItem(production)
		if dose == 0 || p.doseItem != 0 && p.doseItem != dose {
			return stripCasimirError("工序 %d 没有一致的真实供剂等级", owner)
		}
		p.doseItem = dose
		stage := stripProofProduction{info: production, in: map[int]materialRate{}, out: map[int]materialRate{}}
		for _, side := range []struct {
			gross   map[int]materialRate
			planned map[int]materialRate
			each    map[int]materialRate
		}{{facts.ConfiguredGrossInputs, in[owner], stage.in}, {facts.ConfiguredGrossOutputs, out[owner], stage.out}} {
			if len(side.gross) != len(side.planned) {
				return stripCasimirError("工序 %d 的配置毛流与规范净流存在未建模的回流或余量", owner)
			}
			for item, amount := range side.gross {
				if !exact.IsPositive(amount) || !exact.Equal(side.planned[item], amount) {
					return stripCasimirError("工序 %d 物料 %d 的毛流与预定份额不一致", owner, item)
				}
				side.each[item] = exact.MustQuo(amount, exact.Int(int64(production.MachineCount)))
			}
		}
		total := exact.Zero()
		for _, amount := range facts.RecipeInputPerRun {
			total = exact.Add(total, amount)
		}
		stage.dose, err = exact.Quo(facts.SprayInputPerRun, total)
		if err != nil || !exact.IsPositive(stage.dose) {
			return stripCasimirError("工序 %d 无可信供剂剂量", owner)
		}
		delete(stage.in, dose)
		p.stages = append(p.stages, stage)
		machineCount += production.MachineCount
		if production.MainItemID == stripProofGraphene {
			chem = owner
		}
		if production.MainItemID == stripProofProduct {
			casimir = owner
		}
	}
	if machineCount != plan.MachineCount || chem < 0 || casimir < 0 ||
		exact.Sign(edgeAmount(p.edges[stripProofEdge{stripProofHydrogen, chem, casimir}])) <= 0 {
		return stripCasimirError("联产氢缺少原版化工来源或卡晶消费，或计划机器总数不符")
	}
	return nil
}

func (p *stripCasimirProof) seed(belt, item int) error {
	if item <= 0 || (p.material[belt] != 0 && p.material[belt] != item) {
		return stripCasimirError("实体 %d 不能同时承载物料 %d 和 %d", belt, p.material[belt], item)
	}
	p.material[belt] = item
	return nil
}
