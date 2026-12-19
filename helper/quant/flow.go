package quant

// 文件职责：以精确有理数从可信量化净流量重建规范物料供需图；使用：Solve 和蓝图生成入口；边界：忽略输入 FlowGraph，精确模式下零容差守恒且保留任意微小正流，旧无精确字段快照保留浮点容差兼容。
// 逻辑流：1. 规范化产线、外供、目标与剩余 => 2. 对存在厂内及出口需求的勾选物品推断潜在闭环 => 3. 核对精确守恒并稳定配对 => 4. 对实际边做 Tarjan SCC 缩并排序 => 5. 生成与数组顺序无关的规范摘要。

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"sort"
	"strings"
)

// resultHasAnyExact 职责：判定整份量化快照是否属于携带精确字段的新快照；使用：BuildFlowGraphContext 与 BuildStatistics 严格区分纯旧快照与局部缺损的新快照；边界：禁止通过删除单个 Exact 字段把新快照降级到浮点容差。
func resultHasAnyExact(plan Result) bool {
	if plan.LPCostExact != nil || plan.PowerMWExact != nil {
		return true
	}
	for _, r := range plan.RawInputs {
		if r.Exact != nil {
			return true
		}
	}
	for _, t := range plan.Targets {
		if t.Exact != nil || strings.TrimSpace(t.RateExact) != "" {
			return true
		}
	}
	for _, dt := range plan.DerivedTargets {
		if dt.Exact != nil {
			return true
		}
	}
	for _, r := range plan.Leftovers {
		if r.Exact != nil {
			return true
		}
	}
	for _, p := range plan.Productions {
		if productionHasAnyExact(p) {
			return true
		}
	}
	return false
}

// flowEndpoint 职责：记录单物品可分配的端点及其精确待分配余额；使用：稳定贪心配对；边界：只保存剩余计划流量，不产生额外供给。
type flowEndpoint struct {
	// node 职责：保存规范节点 ID；使用：边引用；边界：已在节点表登记。
	node string
	// rate 职责：保存精确尚待分配量；使用：有理数配对消减；边界：精确归零才移出。
	rate *big.Rat
	// tier 和 order 职责：保存消费端级别与顺位；使用：配对时复制到来边；边界：非分级消费端为零。
	tier  int
	order int
}

// flowRateItem 职责：保存单物品规范化后的精确速率与是否全部具备无损来源标记；使用：BuildFlowGraphContext 内部配对；边界：不向外导出。
type flowRateItem struct {
	// itemID 职责：保存物品原型编号；使用：排序与端点索引；边界：存在于数据集。
	itemID int
	// name 职责：保存物品名称；使用：兼容 DTO；边界：来自数据集。
	name string
	// rate 职责：保存精确合并速率；使用：精确配对与守恒检查；边界：严格为正。
	rate *big.Rat
	// exact 职责：标识构成该速率的全部条目均携带无损 ExactNumber；使用：决定零容差或旧快照容差；边界：任一条目缺 Exact 即为 false。
	exact bool
}

// flowProduction 职责：保存不依赖数组序的生产语义；使用：稳定排序；边界：原索引只做映射，不参与排序键。
type flowProduction struct {
	// index 职责：引用原产线；使用：装配和联动；边界：不写回原数据。
	index int
	// key 职责：保存规范生产字段；使用：确定性排序与摘要；边界：不含物料边或画板坐标。
	key string
	// inputs 职责：保存逐物品精确净消耗；使用：配对；边界：与 outputs 同物品已相抵。
	inputs []flowRateItem
	// outputs 职责：保存逐物品精确净产出；使用：配对；边界：不按取整机器额定能力扩大。
	outputs []flowRateItem
}

// BuildFlowGraph 职责：重建并校验规范物料图；使用：旧快照恢复和纯数据调用；边界：无副作用，需要取消的生成任务应调用 BuildFlowGraphContext。
func BuildFlowGraph(plan Result) (FlowGraph, error) {
	return BuildFlowGraphContext(context.Background(), plan)
}

// BuildFlowGraphContext 职责：可取消地按精确有理数重建守恒流图；使用：量化和所有蓝图模式；边界：无效速率、物品或真实供需缺口硬失败，不接受请求提供的任意边。
func BuildFlowGraphContext(ctx context.Context, plan Result) (FlowGraph, error) {
	out := FlowGraph{Nodes: []FlowNode{}, Edges: []FlowEdge{}, Components: []FlowComponent{}, ProductionOrder: []int{}, Balances: []FlowBalance{}}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	d, err := LoadDataset(plan.Dataset)
	if err != nil {
		return out, err
	}
	if len(plan.Productions) > 10000 {
		return out, qerror("Q_E_FLOW", "生产节点超过 10000 上限，请拆分目标")
	}
	strictExact := resultHasAnyExact(plan)
	productions := make([]flowProduction, 0, len(plan.Productions))
	for i, p := range plan.Productions {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if _, ok := d.ByID[p.MainItemID]; !ok {
			return out, qerror("Q_E_FLOW", fmt.Sprintf("产线 %d 引用无效主产物 %d", i, p.MainItemID))
		}
		inputs, err := normalizeExactFlowRates(d, p.Inputs, fmt.Sprintf("产线 %d 输入", i), strictExact)
		if err != nil {
			return out, err
		}
		outputs, err := normalizeExactFlowRates(d, p.Outputs, fmt.Sprintf("产线 %d 输出", i), strictExact)
		if err != nil {
			return out, err
		}
		inputs, outputs = netExactFlowRates(d, inputs, outputs)
		canonical := p
		// 条件能力不是期望净流图的一部分，旧快照与新元数据保持稳定规范摘要。
		canonical.Capacity = nil
		canonical.Inputs = flowItemsToDTO(d, inputs)
		canonical.Outputs = flowItemsToDTO(d, outputs)
		canonical.TargetItemIDs = append([]int{}, p.TargetItemIDs...)
		sort.Ints(canonical.TargetItemIDs)
		key, err := json.Marshal(canonical)
		if err != nil {
			return out, qerror("Q_E_FLOW", fmt.Sprintf("产线 %d 包含非有限配置", i))
		}
		productions = append(productions, flowProduction{index: i, key: string(key), inputs: inputs, outputs: outputs})
	}
	sort.SliceStable(productions, func(i, j int) bool { return productions[i].key < productions[j].key })

	offers, needs := map[int][]flowEndpoint{}, map[int][]flowEndpoint{}

	for ordinal, p := range productions {
		id := fmt.Sprintf("production:%d", ordinal)
		out.Nodes = append(out.Nodes, FlowNode{ID: id, Kind: "production", ItemID: plan.Productions[p.index].MainItemID, ProductionIndex: p.index})
		for _, rate := range p.inputs {
			needs[rate.itemID] = append(needs[rate.itemID], flowEndpoint{node: id, rate: ratClone(rate.rate)})
		}
		for _, rate := range p.outputs {
			offers[rate.itemID] = append(offers[rate.itemID], flowEndpoint{node: id, rate: ratClone(rate.rate)})
		}
	}

	raw, err := normalizeExactFlowRates(d, plan.RawInputs, "外部输入", strictExact)
	if err != nil {
		return out, err
	}
	external := map[int]bool{}
	for _, id := range plan.ExternalInputItemIDs {
		if _, ok := d.ByID[id]; !ok || external[id] {
			return out, qerror("Q_E_FLOW", fmt.Sprintf("显式外供标记 %d 无效或重复", id))
		}
		external[id] = true
	}
	for _, rate := range raw {
		id, kind := fmt.Sprintf("source:%d", rate.itemID), "raw-source"
		if external[rate.itemID] {
			id, kind = fmt.Sprintf("external:%d", rate.itemID), "external-source"
			delete(external, rate.itemID)
		}
		out.Nodes = append(out.Nodes, FlowNode{ID: id, Kind: kind, ItemID: rate.itemID, ProductionIndex: -1})
		offers[rate.itemID] = append(offers[rate.itemID], flowEndpoint{node: id, rate: ratClone(rate.rate)})
	}
	if len(external) > 0 {
		return out, qerror("Q_E_FLOW", "显式外供标记必须对应非零 RawInputs")
	}

	targetRates := make([]ItemRate, 0, len(plan.Targets))
	for _, target := range plan.Targets {
		if strictExact {
			r, parseErr := parseTargetExactRate(target, true)
			if parseErr != nil {
				return out, qerror("Q_E_FLOW", fmt.Sprintf("目标交付的物品 %d 精确速率无效：%s", target.ItemID, parseErr.Error()))
			}
			targetRates = append(targetRates, ItemRate{ItemID: target.ItemID, RatePerMinute: target.RatePerMinute, Exact: exactFromRat(r)})
		} else {
			targetRates = append(targetRates, ItemRate{ItemID: target.ItemID, RatePerMinute: target.RatePerMinute})
		}
	}
	targets, err := normalizeExactFlowRates(d, targetRates, "目标交付", strictExact)
	if err != nil {
		return out, err
	}
	leftovers, err := normalizeExactFlowRates(d, plan.Leftovers, "剩余副产物", strictExact)
	if err != nil {
		return out, err
	}
	for _, group := range []struct {
		kind   string
		prefix string
		rates  []flowRateItem
	}{{"target-sink", "target", targets}, {"leftover-sink", "leftover", leftovers}} {
		for _, rate := range group.rates {
			id := fmt.Sprintf("%s:%d", group.prefix, rate.itemID)
			out.Nodes = append(out.Nodes, FlowNode{ID: id, Kind: group.kind, ItemID: rate.itemID, ProductionIndex: -1})
			needs[rate.itemID] = append(needs[rate.itemID], flowEndpoint{node: id, rate: ratClone(rate.rate)})
		}
	}

	sort.Slice(out.Nodes, func(i, j int) bool { return out.Nodes[i].ID < out.Nodes[j].ID })
	nodes := make(map[string]FlowNode, len(out.Nodes))
	for _, n := range out.Nodes {
		nodes[n.ID] = n
	}

	itemSet := map[int]bool{}
	for id := range offers {
		itemSet[id] = true
	}
	for id := range needs {
		itemSet[id] = true
	}
	items := make([]int, 0, len(itemSet))
	for id := range itemSet {
		items = append(items, id)
	}
	sort.Ints(items)

	prioritized := deliveryCompetition(plan.DeliverItemIDs, offers, needs, nodes)
	var potential flowTopology
	if len(prioritized) > 0 {
		potential, err = potentialFlowTopology(ctx, items, offers, needs, nodes)
		if err != nil {
			return out, err
		}
	}

	for _, itemID := range items {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		supply, demand := ratZero(), ratZero()
		for _, v := range offers[itemID] {
			supply = ratAdd(supply, v.rate)
		}
		for _, v := range needs[itemID] {
			demand = ratAdd(demand, v.rate)
		}
		diff := ratSub(supply, demand)
		if strictExact {
			if diff.Sign() != 0 {
				return out, qerror("Q_E_FLOW", fmt.Sprintf("物品 %d %s 精确供需不守恒：供给 %s/min，需求 %s/min，差额 %s/min；供给节点 %v，消费节点 %v", itemID, d.ByID[itemID].Name, supply.RatString(), demand.RatString(), diff.RatString(), flowEndpointIDs(offers[itemID]), flowEndpointIDs(needs[itemID])))
			}
		} else {
			sf, df := ratFloat64(supply), ratFloat64(demand)
			tolerance := FlowTolerance(sf, df)
			if math.Abs(sf-df) > tolerance {
				return out, qerror("Q_E_FLOW", fmt.Sprintf("物品 %d %s 供需不守恒：供给 %.9g/min，需求 %.9g/min，差额 %+.9g/min；供给节点 %v，消费节点 %v", itemID, d.ByID[itemID].Name, sf, df, sf-df, flowEndpointIDs(offers[itemID]), flowEndpointIDs(needs[itemID])))
			}
		}
		out.Balances = append(out.Balances, FlowBalance{
			ItemID:              itemID,
			SupplyPerMinute:     ratFloat64(supply),
			SupplyExact:         exactFromRat(supply),
			DemandPerMinute:     ratFloat64(demand),
			DemandExact:         exactFromRat(demand),
			DifferencePerMinute: ratFloat64(diff),
			DifferenceExact:     exactFromRat(diff),
		})
		// 联产优先于其它本地产出，补给排在本地产出之后；没有竞争的物品沿用原有规范顺序。
		os, ns := offers[itemID], needs[itemID]
		priority := func(endpoint flowEndpoint) int {
			node := nodes[endpoint.node]
			if node.Kind != "production" {
				return 2
			}
			production := plan.Productions[node.ProductionIndex]
			if index, ok := d.RecipeByID[production.RecipeID]; ok && len(d.Recipes[index].Results) > 1 {
				return 0
			}
			return 1
		}
		if prioritized[itemID] {
			pairDeliveryFlow(&out, itemID, os, ns, nodes, potential, priority)
		} else {
			sort.SliceStable(os, func(i, j int) bool { return priority(os[i]) < priority(os[j]) })
			pairFlowEndpoints(&out, itemID, os, ns, nodes)
		}
	}

	sort.Slice(out.Edges, func(i, j int) bool { return out.Edges[i].ID < out.Edges[j].ID })
	if err := orderFlowComponents(ctx, &out); err != nil {
		return out, err
	}
	semanticKeys := make([]string, len(productions))
	for i, p := range productions {
		semanticKeys[i] = p.key
	}
	canonicalNodes := append([]FlowNode{}, out.Nodes...)
	for i := range canonicalNodes {
		canonicalNodes[i].ProductionIndex = -1
	}
	canonical, err := json.Marshal(struct {
		Dataset     string
		DataVersion string
		Productions []string
		Nodes       []FlowNode
		Edges       []FlowEdge
		Balances    []FlowBalance
	}{d.Info.Key, plan.DataVersion, semanticKeys, canonicalNodes, out.Edges, out.Balances})
	if err != nil {
		return out, qerror("Q_E_FLOW", "规范流图包含非有限流量")
	}
	digest := sha256.Sum256(canonical)
	out.Digest = hex.EncodeToString(digest[:])
	return out, nil
}

// FlowTolerance 职责：提供旧无精确字段快照的浮点守恒容差；使用：旧快照兼容；边界：携带完整 ExactNumber 的新方案强制零容差，不调用此容差放行。
func FlowTolerance(supply, demand float64) float64 {
	return math.Max(1e-6, math.Max(math.Abs(supply), math.Abs(demand))*1e-8)
}

// normalizeExactFlowRates 职责：按精确有理数校验、合并并按物品 ID 排序速率；使用：规范图构造；边界：新精确快照强制每条速率携带规范 Exact 且投影一致，纯旧快照读取有限浮点；保留任意微小正流，负值与未知物品直接失败。
func normalizeExactFlowRates(d *Dataset, input []ItemRate, label string, strictExact bool) ([]flowRateItem, error) {
	values := map[int]*big.Rat{}
	for _, rate := range input {
		item, ok := d.ByID[rate.ItemID]
		if !ok || rate.RatePerMinute < 0 || !isFiniteFloat(rate.RatePerMinute) {
			return nil, qerror("Q_E_FLOW", fmt.Sprintf("%s 的物品 %d %s 或流量 %.9g 无效", label, rate.ItemID, item.Name, rate.RatePerMinute))
		}
		var v *big.Rat
		var err error
		if strictExact {
			if rate.Exact == nil {
				return nil, qerror("Q_E_FLOW", fmt.Sprintf("%s 的物品 %d %s 缺少精确流量字段", label, rate.ItemID, item.Name))
			}
			v, err = ratFromExactWithFloat(rate.Exact, rate.RatePerMinute)
		} else {
			v, err = ratFromFloat(rate.RatePerMinute)
		}
		if err != nil || v.Sign() < 0 {
			return nil, qerror("Q_E_FLOW", fmt.Sprintf("%s 的物品 %d %s 精确流量无效", label, rate.ItemID, item.Name))
		}
		values[rate.ItemID] = ratAdd(values[rate.ItemID], v)
	}
	ids := make([]int, 0, len(values))
	for id, value := range values {
		if value.Sign() > 0 {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	out := make([]flowRateItem, 0, len(ids))
	for _, id := range ids {
		out = append(out, flowRateItem{itemID: id, name: d.ByID[id].Name, rate: values[id], exact: strictExact})
	}
	return out, nil
}

// netExactFlowRates 职责：以精确有理数抵消同一产线实例内部同物品输入与输出；使用：规范图构造；边界：仅在单产线内部抵消，不吞掉不同节点间循环边。
func netExactFlowRates(d *Dataset, inputs, outputs []flowRateItem) ([]flowRateItem, []flowRateItem) {
	inMap := map[int]flowRateItem{}
	outMap := map[int]flowRateItem{}
	for _, r := range inputs {
		inMap[r.itemID] = r
	}
	for _, r := range outputs {
		outMap[r.itemID] = r
	}
	idSet := map[int]bool{}
	for id := range inMap {
		idSet[id] = true
	}
	for id := range outMap {
		idSet[id] = true
	}
	ids := make([]int, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	resIn, resOut := []flowRateItem{}, []flowRateItem{}
	for _, id := range ids {
		inItem, hasIn := inMap[id]
		outItem, hasOut := outMap[id]
		if hasIn && hasOut {
			diff := ratSub(outItem.rate, inItem.rate)
			isExact := inItem.exact && outItem.exact
			if diff.Sign() < 0 {
				resIn = append(resIn, flowRateItem{itemID: id, name: d.ByID[id].Name, rate: ratNeg(diff), exact: isExact})
			} else if diff.Sign() > 0 {
				resOut = append(resOut, flowRateItem{itemID: id, name: d.ByID[id].Name, rate: diff, exact: isExact})
			}
		} else if hasIn {
			resIn = append(resIn, inItem)
		} else if hasOut {
			resOut = append(resOut, outItem)
		}
	}
	return resIn, resOut
}

// flowItemsToDTO 职责：将内部精确流量项转回 ItemRate 切片供规范键序列化；使用：BuildFlowGraphContext；边界：保留原 exact 标记。
func flowItemsToDTO(d *Dataset, items []flowRateItem) []ItemRate {
	out := make([]ItemRate, 0, len(items))
	for _, item := range items {
		dto := ItemRate{ItemID: item.itemID, Name: d.ByID[item.itemID].Name, RatePerMinute: ratFloat64(item.rate)}
		if item.exact {
			dto.Exact = exactFromRat(item.rate)
		}
		out = append(out, dto)
	}
	return out
}

// flowEndpointIDs 职责：生成稳定错误端点列表；使用：守恒诊断；边界：只返回节点键，不访问用户路径。
func flowEndpointIDs(endpoints []flowEndpoint) []string {
	out := make([]string, 0, len(endpoints))
	for _, endpoint := range endpoints {
		out = append(out, endpoint.node)
	}
	return out
}
