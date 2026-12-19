package build

// 文件职责：从已通过形状与实体终检的候选取得占地上界，拒绝同一比较组内必败的小厂直递方案。
// 使用：小型单机组的区域固定后；边界：状态只保存在单次任务与比较窗口，候选成功仍须完整终检。

import (
	"context"
	"fmt"
	"sync"

	"DysonSphereBox/helper/blueprint"
)

type machineDirectObjectiveKey struct{}
type machineDirectObjectives struct {
	mu        sync.Mutex
	areaUpper map[string]float64
}

// WithSmallConnectedObjectives 职责：为小型直连任务保留比较组上界；使用：生成入口；边界：超出单机组适配范围时沿用原搜索。
func WithSmallConnectedObjectives(ctx context.Context, req Request) context.Context {
	if !machineDirectEligible(req) || req.Plan.MachineCount > machineDirectMaxRows {
		return ctx
	}
	return context.WithValue(ctx, machineDirectObjectiveKey{}, &machineDirectObjectives{areaUpper: map[string]float64{}})
}

func machineDirectObjectiveScope(req Request) bool {
	if req.Mode != 1 || req.Density != densityStandard && req.Density != densityDense || req.SurfaceLayout == nil || req.SurfaceLayout.polarRoot {
		return false
	}
	selection, ok := densityLatitudeSelectionFor(req.SurfaceLayout.LatitudeZone)
	// 这档的比较器先看纬带边缘，不能仅用面积证明支配。
	return !ok || selection.tier != 3 || selection.position == "center"
}

// RememberSmallConnectedObjective 只接收已经通过形状门的同一窗口组候选。
func (snapshot VerifiedSnapshot) RememberSmallConnectedObjective(ctx context.Context, scope string) {
	objectives, _ := ctx.Value(machineDirectObjectiveKey{}).(*machineDirectObjectives)
	data := snapshot.geometry.data
	if objectives == nil || scope == "" || data == nil || !machineDirectObjectiveScope(data.request) {
		return
	}
	metrics := snapshot.Metrics()
	if !LayoutShapeAccepted(metrics) {
		return
	}
	objectives.mu.Lock()
	defer objectives.mu.Unlock()
	if old := objectives.areaUpper[scope]; old <= 0 || metrics.EnvelopeArea < old {
		objectives.areaUpper[scope] = metrics.EnvelopeArea
	}
}

// SmallConnectedObjectivePruning 职责：以固定包络比较同组已终检的最小占地；使用：普通定位后或密铺绑定货物后。
// 边界：密铺迁移前允许改变包络，故延后至记录与区域皆固定，再省去连续纬度范围扫描；同分保留原比较流程。
func (draft GeometryDraft) SmallConnectedObjectivePruning(ctx context.Context, scope string) error {
	objectives, _ := ctx.Value(machineDirectObjectiveKey{}).(*machineDirectObjectives)
	if objectives == nil || scope == "" || draft.data == nil || draft.data.assembly.data == nil {
		return nil
	}
	data := draft.data.assembly.data
	if data.evidence == nil || !machineDirectObjectiveScope(data.request) {
		return nil
	}
	encoding := draft.data.surface
	if encoding == nil || encoding.rootCoordinates || len(encoding.areas) != 1 {
		return nil
	}
	switch draft.data.phase {
	case geometryPositioned:
		if data.request.Density != densityStandard || encoding.packed {
			return nil
		}
	case geometryCargoBound:
		if data.request.Density != densityDense {
			return nil
		}
	default:
		return nil
	}
	area := encoding.areas[0]
	if area.Width <= 0 || area.Height <= 0 {
		return nil
	}
	lower := float64(area.Width) * float64(area.Height)
	objectives.mu.Lock()
	upper := objectives.areaUpper[scope]
	objectives.mu.Unlock()
	if envelopeAreaDominated(lower, upper) {
		return &blueprint.Error{Code: "GEN_I_DENSITY_DOMINATED", Message: fmt.Sprintf("单机候选的固定区域面积 %.0f 高于本组完整终检上界 %.0f", lower, upper)}
	}
	return nil
}
