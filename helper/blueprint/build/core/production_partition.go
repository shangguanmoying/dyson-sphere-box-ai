package build

// 文件职责：构造局部单机或重复区的精确工况，保留规范流图和原始整线。
// 使用：商城与周期塔、炼油分区。边界：拒绝过载、无效份额及超宽投影。
import (
	"fmt"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// partitionEdge 职责：复制区域边并同步写入两个协议表示。使用：等份重复区。边界：原边不变，零副本失败。
func partitionEdge(edge quant.FlowEdge, copies int) (quant.FlowEdge, error) {
	if copies <= 0 {
		return quant.FlowEdge{}, fmt.Errorf("物料分区数量必须为正")
	}
	rate, err := quant.FlowEdgeExactRate(edge)
	if err != nil {
		return quant.FlowEdge{}, err
	}
	edge.Exact, edge.RatePerMinute, err = quant.ToExactNumberChecked(exact.MustQuo(rate, exact.Int(int64(copies))))
	return edge, err
}

// singleMachineLine 职责：按本机执行份额重新建立完整产能事实。使用：不等负荷商城单元。边界：独立验证满负荷上限，绝不借用整线 DTO 作本机能力。
func singleMachineLine(dataset *quant.Dataset, line productionLine, share materialRate) (productionLine, error) {
	f := line.facts
	m := exact.Mul(f.ExactMachineCount, share)
	if !exact.IsPositive(m) || exact.Cmp(m, exact.One()) > 0 {
		return productionLine{}, machineMaterialFlowError(line.RecipeID, "单机份额超出满负荷")
	}
	p := line.Production
	p.MachineCount, p.Capacity = 1, nil
	var err error
	p.OutputExact, p.OutputCount, err = quant.ToExactNumberChecked(exact.Mul(f.OutputPerMinute, share))
	if err != nil {
		return productionLine{}, err
	}
	p.ExactMachineCountExact, p.ExactMachineCount, err = quant.ToExactNumberChecked(m)
	if err != nil {
		return productionLine{}, err
	}
	p.RoundingMarginExact, p.RoundingMargin, err = quant.ToExactNumberChecked(exact.Sub(exact.One(), m))
	if err != nil {
		return productionLine{}, err
	}
	p.PowerMWExact, p.PowerMW, err = quant.ToExactNumberChecked(exact.Mul(f.PowerMW, share))
	if err != nil {
		return productionLine{}, err
	}
	p.RunsPerMinuteExact, _, err = quant.ToExactNumberChecked(exact.Mul(f.RunsPerMinute, share))
	if err != nil {
		return productionLine{}, err
	}
	scale := func(items []quant.ItemRate, amounts map[int]materialRate) ([]quant.ItemRate, error) {
		out := make([]quant.ItemRate, len(items))
		for i, item := range items {
			var err error
			item.Exact, item.RatePerMinute, err = quant.ToExactNumberChecked(exact.Mul(amounts[item.ItemID], share))
			if err != nil {
				return nil, err
			}
			out[i] = item
		}
		return out, nil
	}
	p.Inputs, err = scale(p.Inputs, f.ExpectedNetInputs)
	if err != nil {
		return productionLine{}, err
	}
	p.Outputs, err = scale(p.Outputs, f.ExpectedNetOutputs)
	if err != nil {
		return productionLine{}, err
	}
	facts, err := quant.ValidatedProductionFacts(dataset, p)
	if err != nil {
		return productionLine{}, err
	}
	p.Capacity = facts.Capacity
	return productionLine{Production: p, facts: facts, netInputs: facts.ExpectedNetInputs, netOutputs: facts.ExpectedNetOutputs}, nil
}
