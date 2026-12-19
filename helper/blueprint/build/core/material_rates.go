package build

// 文件职责：从可信量化快照建立蓝图只读产线视图，同时保留原始计划的序列化身份。
// 使用：输入阶段一次核验后按产线索引传给各种物流候选。边界：局部机器的工况不回写原计划。
import (
	"context"
	"fmt"
	"math"
	"math/big"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// materialRate 职责：标明物料速率、能力及分配比例使用有理数。使用：所有物料账。边界：累加、缩放使用新接收者。
type materialRate = *big.Rat

// productionLine 职责：绑定输入快照与通过原型核查的精确数值。使用：拆行、设施及证明。边界：原始 Production 只读。
type productionLine struct {
	quant.Production
	facts *quant.ProductionFacts
	// netInputs、netOutputs 职责：保存跨节点实际分配的期望净流。使用：按行分配。边界：旧快照各字段独立投影，以重建规范边份额为准。
	netInputs, netOutputs map[int]materialRate
}

// validatedLines 职责：为每条产线建立同索引事实。使用：构图前核验。边界：不改写任一兼容浮点或原始 Capacity。
func validatedLines(ctx context.Context, plan quant.Result, dataset *quant.Dataset) ([]productionLine, error) {
	strict := quant.ResultHasAnyExact(plan)
	lines := make([]productionLine, len(plan.Productions))
	for i, p := range plan.Productions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		facts, err := quant.ValidatedProductionFacts(dataset, p)
		if err != nil {
			return nil, &blueprint.Error{Code: "GEN_E_PLAN_STALE", Message: err.Error()}
		}
		if strict && !facts.StrictExact {
			return nil, &blueprint.Error{Code: "GEN_E_PLAN_STALE", Message: fmt.Sprintf("精确快照的第%d条产线缺少精确字段", i)}
		}
		// 既有 DTO 的能力字段只在原本存在时用已核验配置建立工作视图，源计划及精度身份保持独立。
		if p.Capacity != nil {
			p.Capacity = facts.Capacity
		}
		lines[i] = productionLine{Production: p, facts: facts, netInputs: facts.ExpectedNetInputs, netOutputs: facts.ExpectedNetOutputs}
	}
	return lines, nil
}

// itemAmount 职责：读取已验证 DTO 的精确份额。使用：物料查表。边界：未经验证的输入须先调用返回错误的 quant.ItemRateExact。
func itemAmount(item quant.ItemRate) materialRate {
	r, err := quant.ItemRateExact(item)
	if err != nil {
		return nil
	}
	return r
}

// edgeAmount 职责：读取规范边的精确份额。使用：只处理构图阶段已经核验的规范边。边界：无效边返回 nil，不能参与分配。
func edgeAmount(edge quant.FlowEdge) materialRate {
	r, err := quant.FlowEdgeExactRate(edge)
	if err != nil {
		return nil
	}
	return r
}

// targetAmount 职责：读取已通过守恒图核对的目标。使用：模板准入。边界：纯旧目标在输入兼容边界转换一次。
func targetAmount(target quant.Target) materialRate {
	if target.Exact == nil && target.RateExact != "" {
		r, _ := exact.ParseRat(target.RateExact)
		return r
	}
	r, _ := quant.ParseExactNumberInput(target.Exact, target.RatePerMinute)
	return r
}

// rateFloorCount 职责：计算有限实体预算的容量商。使用：和实际机器数取小。边界：极大正数截顶到平台整数上限。
func rateFloorCount(r materialRate) int {
	n, err := exact.FloorIntBounded(r, math.MaxInt)
	if err != nil {
		return -1
	}
	return n
}

// rateCeilCount 职责：计算所需独立线路或并行臂数。使用：实体预算筛选。边界：超过可编码整数的需求按最大值参与预算拒绝。
func rateCeilCount(r materialRate) int {
	n, err := exact.CeilIntBounded(r, math.MaxInt)
	if err != nil {
		return math.MaxInt
	}
	return n
}

// beltRateLabel 职责：编码游戏带图标的向上取整数值。使用：物理参数写入。边界：负值是无效编码，最终实体校验拒绝。
func beltRateLabel(r materialRate) int32 {
	n, err := exact.CeilInt32(r)
	if err != nil {
		return -1
	}
	return n
}

// monitorRateLabel 职责：编码监测器的十分之一件读数。使用：一分钟交付目标。边界：越界标记由实体核验拒绝。
func monitorRateLabel(r materialRate) int32 {
	n, err := exact.RoundHalfAwayFromZeroInt32(r)
	if err != nil {
		return -1
	}
	return n
}

// bindLegacyFlow 职责：将纯旧快照的跨节点份额绑定到其实际规范边。使用：组合已核验生产输入时。边界：独立浮点投影可能与按主产物反推的净流有差额，原型毛流及规范图始终只读。
func bindLegacyFlow(lines []productionLine, g *quant.FlowGraph) ([]productionLine, error) {
	if len(lines) == 0 || lines[0].facts.StrictExact {
		return lines, nil
	}
	out := append([]productionLine(nil), lines...)
	owners := map[string]int{}
	for _, node := range g.Nodes {
		if node.Kind != "production" {
			continue
		}
		i := node.ProductionIndex
		if i < 0 || i >= len(out) {
			return nil, ruleProofError("旧规范节点缺少对应产线")
		}
		owners[node.ID] = i
		out[i].netInputs = make(map[int]materialRate)
		out[i].netOutputs = make(map[int]materialRate)
	}
	for _, edge := range g.Edges {
		rate, err := quant.FlowEdgeExactRate(edge)
		if err != nil {
			return nil, err
		}
		if i, ok := owners[edge.SourceNodeID]; ok {
			m := out[i].netOutputs
			m[edge.ItemID] = exact.Add(m[edge.ItemID], rate)
		}
		if i, ok := owners[edge.TargetNodeID]; ok {
			m := out[i].netInputs
			m[edge.ItemID] = exact.Add(m[edge.ItemID], rate)
		}
	}
	return out, nil
}

// rowNetRate 职责：将规范净输入或净输出按实体行台数分配。使用：配送端点和产线标注。边界：不使用局部毛回流扩大跨节点份额。
func (p productionLine) rowNetRate(item, count int, input bool) materialRate {
	if count <= 0 || p.MachineCount <= 0 {
		return exact.Zero()
	}
	m := p.netOutputs
	if input {
		m = p.netInputs
	}
	return exact.Mul(m[item], exact.Frac(int64(count), int64(p.MachineCount)))
}
