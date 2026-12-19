package build

// 文件职责：组合已经冻结的实体、区域与关系证据，并建立最终内容指纹。
// 使用：geometry.freeze节点的最终复制边界；边界：不编排几何步骤、不执行规则或编码，实际变换位于geometry_steps.go。

import (
	"context"

	"DysonSphereBox/helper/blueprint"
)

// freezeFinalGeometry 职责：在最后一份不可变草稿上发布正式文档；使用：完成速率标注后；
// 边界：共享的记录和图始终私有只读，区域验收标记独立，预览不会改写旧阶段。编码仍需核对内容指纹和完整证明。
func freezeFinalGeometry(ctx context.Context, draft *geometryDraftData, document blueprint.Document) (GeometrySnapshot, error) {
	assembly := draft.assembly.data
	c := newFinalizationCloner()
	data := &finalizedGeometry{
		proofIdentity: new(ruleProofIdentity),
		document:      document, request: assembly.request, rules: assembly.context.Rules, dataset: assembly.catalog.dataset,
		evidence: assembly.evidence, bindings: draft.bindings, shared: draft.shared, zones: draft.zones, warnings: assembly.warnings,
	}
	if draft.surface != nil {
		view := *draft.surface
		view.plan = copyFinalizationPointer(c, view.plan, c.buildSurfacePlan)
		view.positionSnapshot = nil
		view.plan.BeltConnectionsChecked, view.plan.StaticCollidersChecked = false, false
		view.plan.CollisionCoverage = "none"
		data.surface = &view
	}
	if assembly.controls.previewActive && assembly.preview != nil {
		data.previewScene = c.previewCopy(captureFinalizationPreview(assembly.preview, assembly.evidence.all, document))
	}
	c.bytes += int64(len(document.Name)+len(document.Description)+len(document.GameVersion)) + 4096
	data.bytes = c.retainedBytes(draft.bytes)
	if err := ctx.Err(); err != nil {
		return GeometrySnapshot{}, err
	}
	digest, err := finalGeometryFingerprint(data.document, data.request, data.rules)
	if err != nil {
		return GeometrySnapshot{}, err
	}
	data.fingerprint = digest
	return GeometrySnapshot{data: data}, nil
}

// surfaceAnchorRetryable 职责：判断球面锚点失败是否可重试；使用：几何定稿及候选搜索；边界：未知原型、超时和未验证错误不被软化。
func surfaceAnchorRetryable(err error) bool {
	failure, ok := err.(*blueprint.Error)
	if !ok {
		return false
	}
	return failure.Code == "GEN_E_COLLISION" || failure.Code == "GEN_E_SURFACE_ROUTING"
}
