package build

// 文件职责：把多级消费图的地面与立体分流方案映射到同一组真实生产排候选。
// 使用：直连、配送黑盒和塔黑盒在常规候选去重后展开模型，在装配前绑定候选上下文。
// 边界：以重建的规范图为准，未声明消费优先级的方案沿用原候选集合和顺序。

import (
	"context"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
)

// cascadeModelKey 职责：隔离单个输出级联候选的模型选择；使用：装配生产排与级联通道；边界：其它原料分流树有独立模型。
type cascadeModelKey struct{}

// hasCascadeOutputs 职责：检测规范图声明的物料竞争；使用：生成候选及最终证明；边界：仅分级边可以触发。
func hasCascadeOutputs(graph *quant.FlowGraph) bool {
	return graph != nil && slices.ContainsFunc(graph.Edges, func(edge quant.FlowEdge) bool {
		return edge.ConsumptionTier > 0
	})
}

// cascadeModel 职责：读取当前输出级联门的原型模型；使用：按真实槽位构造脊柱；边界：独立测量缺省使用地面十字门。
func cascadeModel(ctx context.Context) int16 {
	if model, ok := ctx.Value(cascadeModelKey{}).(int16); ok {
		return model
	}
	return 38
}

// cascadeCandidateContext 职责：绑定经过范围和图意图核验的模型；使用：三个模式适配器；边界：零值保留旧候选的上下文。
func cascadeCandidateContext(ctx context.Context, graph *quant.FlowGraph, model int16) (context.Context, error) {
	if model == 0 {
		return ctx, nil
	}
	if model < 38 || model > 40 || !hasCascadeOutputs(graph) {
		return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "多层输出候选缺少相应的消费边或有效分流器模型"}
	}
	return context.WithValue(ctx, cascadeModelKey{}, model), nil
}

// cascadeCandidates 职责：为每种可接入共同生产排的布局枚举三个独立实物模型；使用：公开模式完成布局去重后调用。
// 边界：modelField 返回 nil 表示布局绕过共同生产排，无法兑现该请求的优先出口；同一布局的三个模型在同组评分。
func cascadeCandidates[T any](graph *quant.FlowGraph, base []T, modelField func(*T) *int16) []T {
	if !hasCascadeOutputs(graph) {
		return base
	}
	var expanded []T
	for _, spec := range base {
		field := modelField(&spec)
		if field == nil {
			continue
		}
		for _, model := range [...]int16{39, 40, 38} {
			*field = model
			expanded = append(expanded, spec)
		}
	}
	return expanded
}
