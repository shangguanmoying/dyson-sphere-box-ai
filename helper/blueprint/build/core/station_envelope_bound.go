package build

// 文件职责：在普通物流塔候选已完成摆位后，用不可移动设备证明成品面积下界。
// 使用：公共精修派发和普通黑盒布线之前；边界：无上界或非单带原生布局沿用完整原流程。

import (
	"context"
	"fmt"
	"math"

	"DysonSphereBox/helper/blueprint"
)

// stationEnvelopeLimitKey 职责：隔离已验收成品的普通塔面积上界。
// 使用：当前精修候选；边界：不改变请求、占地评分或接受条件。
type stationEnvelopeLimitKey struct{}

// WithOrdinaryStationEnvelopeLimit 职责：给普通塔黑盒传入已验收成品的面积上界。
// 使用：精修候选调用装配前；边界：无上界、基线和非普通单带布局保持原路径。
func WithOrdinaryStationEnvelopeLimit(ctx context.Context, area float64) context.Context {
	if area <= 0 || math.IsNaN(area) || math.IsInf(area, 0) {
		return ctx
	}
	return context.WithValue(ctx, stationEnvelopeLimitKey{}, area)
}

// rejectOrdinaryStationEnvelope 职责：验证实际设备和塔已占据的矩形是否超过成品上界。
// 使用：工序块和塔刚体已放定、全场接线前；边界：只使用保留的设备与塔，不计可裁尾或可补电实体。
func (b *builder) rejectOrdinaryStationEnvelope(ctx context.Context, req Request) error {
	limit, _ := ctx.Value(stationEnvelopeLimitKey{}).(float64)
	layout := req.SurfaceLayout
	if limit <= 0 || req.Density != densityStandard || layout == nil || layout.Mode != "explicitTropic" ||
		layout.LatitudeZone == "" || layout.polarRoot || len(b.surfaceBlocks) != 0 {
		return nil
	}
	fixed := make([]*placed, 0, len(b.all)/4)
	for _, entity := range b.all {
		if entity.record.RecipeID > 0 || surfaceIsStation(entity.record.ItemID) {
			fixed = append(fixed, entity)
		}
	}
	if len(fixed) == 0 {
		return nil
	}
	low, high := bounds(fixed)
	area := (math.Ceil(high.x-low.x) + 1) * (math.Ceil(high.y-low.y) + 1)
	if envelopeAreaDominated(area, limit) {
		return &blueprint.Error{Code: "GEN_I_DENSITY_DOMINATED", Message: fmt.Sprintf("普通物流塔候选不可移动设备已占 %.0f 格，超过已验收的 %.0f 格", area, limit)}
	}
	return nil
}
