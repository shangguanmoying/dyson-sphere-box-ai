package generator

// 文件职责：把近方形要求作为显式工作流验证步骤。
// 使用：完整布局及物理规则通过后、窗口候选择优前；边界：不改实体、不添加填充建筑，不把不达标窗口作为成功截断后续搜索。

import (
	"DysonSphereBox/helper/blueprint"
	core "DysonSphereBox/helper/blueprint/build/core"
	"DysonSphereBox/helper/blueprint/build/workflow"
	"context"
	"fmt"
)

// CheckShape 职责：验证已选方案的物理形状；使用：各方案最终汇合；边界：塔口精修允许先改进基线再做最终验收。
func (t *toolset) CheckShape(ctx context.Context, s *workflow.StepContext, _ emptyArgs) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	selected, err := workflow.Read(s, t.keys.selected)
	if err != nil {
		return err
	}
	return checkLayoutShape(ctx, s, selected.Verified.Metrics())
}

// CheckCandidateShape 职责：核对最终形状和可选的总占地上界；使用：候选完成全厂规则核验后参与择优；边界：初次搜索只验形状，紧排使用已批准基线的总面积。
func (t *toolset) CheckCandidateShape(ctx context.Context, s *workflow.StepContext, args candidateShapeArgs) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	verified, err := workflow.Read(s, t.keys.verified)
	if err != nil {
		return err
	}
	if width, height, count, ok := verified.Geometry().ConnectedFinalDimensions(); ok {
		if err := s.Diagnostic(fmt.Sprintf("final-dimensions:%d,%d,%d", width, height, count)); err != nil {
			return err
		}
	}
	metrics := verified.Metrics()
	if err := checkLayoutShape(ctx, s, metrics); err != nil {
		return err
	}
	if args.MaximumEnvelopeArea > 0 && metrics.EnvelopeArea > args.MaximumEnvelopeArea {
		return domainFailure(ctx, s, &blueprint.Error{Code: "GEN_I_DENSITY_DOMINATED",
			Message: fmt.Sprintf("紧排后的总占地 %.0f 格超过已验收布局的 %.0f 格", metrics.EnvelopeArea, args.MaximumEnvelopeArea)})
	}
	if args.MaximumBeltLengthMeters != nil && metrics.TotalBeltLengthMeters > *args.MaximumBeltLengthMeters {
		return domainFailure(ctx, s, &blueprint.Error{Code: "GEN_I_DENSITY_DOMINATED",
			Message: fmt.Sprintf("精修后的实物带长 %.3f 米超过已验收布局的 %.3f 米", metrics.TotalBeltLengthMeters, *args.MaximumBeltLengthMeters)})
	}
	return nil
}

// candidateShapeArgs 职责：传递同一任务已验收的面积上界；使用：紧排阶段在模式择优之前复核；边界：初次搜索没有基线，零值仅检查原有形状要求。
type candidateShapeArgs struct {
	// MaximumEnvelopeArea 职责：限制最终编码各区域面积之和；使用：与该次精修的基线对照；边界：零值不启用上界。
	MaximumEnvelopeArea float64 `json:"maximumEnvelopeArea,omitempty" min:"0"`
	// MaximumBeltLengthMeters 职责：约束实物带间连接总长；使用：短带精修以冻结基线为上界；边界：零米也是有效限制，省略表示只检查形状和面积。
	MaximumBeltLengthMeters *float64 `json:"maximumBeltLengthMeters,omitempty" min:"0"`
	// MaximumFacilities 职责：携带短带归约优先比较的真实设施上界；使用：物理图前置比较；边界：缺省或负数沿用原上界。
	MaximumFacilities *int `json:"maximumFacilities,omitempty" min:"-1"`
}

// CheckPackingCost 职责：在物理图定稿时立即应用基线成本上界；使用：精修叶完整规则验证之前；边界：此步骤没有验证或编码权限。
func (t *toolset) CheckPackingCost(ctx context.Context, s *workflow.StepContext, args candidateShapeArgs) error {
	g, err := workflow.Read(s, t.keys.geometry)
	if err != nil {
		return err
	}
	if err = g.CheckTransportCostLimit(ctx, args.MaximumEnvelopeArea, args.MaximumBeltLengthMeters, args.MaximumFacilities); err != nil {
		return domainFailure(ctx, s, err)
	}
	return nil
}

// checkLayoutShape 职责：复用唯一物理形状判定；使用：候选和最终选择的只读适配；边界：只读已算指标，不重算实体几何或放宽阈值。
func checkLayoutShape(ctx context.Context, s *workflow.StepContext, metrics core.LayoutMetrics) error {
	if !core.LayoutShapeAccepted(metrics) {
		return domainFailure(ctx, s, &blueprint.Error{Code: "GEN_E_SHAPE", Message: fmt.Sprintf("当前排布的实际长宽比 %.3f 超出近方形上限%.1f", metrics.EnvelopeAspectRatio, core.LayoutAspectLimit(metrics))})
	}
	return nil
}
