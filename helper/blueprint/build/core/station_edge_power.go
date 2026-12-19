package build

// 文件职责：为赤道边缘的整排供料塔候选固定补电锚点。
// 使用：全厂布线完成后、通用球面补电前；边界：仅单区赤道边缘，仍执行完整落地、供电及物流检查。

import (
	"context"

	"DysonSphereBox/helper/blueprint"
)

// stationEdgePowerKey 职责：声明塔候选在边缘原位补电；使用：整排供料的地面机排；边界：仅在本次候选装配中可见。
type stationEdgePowerKey struct{}

// stationEquatorEdge 职责：识别赤道单带边缘；使用：候选枚举和补电；边界：其它纬带及原生窗口沿用既有落位策略。
func stationEquatorEdge(layout *SurfaceLayout) bool {
	if layout == nil || layout.Mode == "planar" || layout.polarRoot || layout.nativeBand != nil {
		return false
	}
	selection, ok := densityLatitudeSelectionFor(layout.LatitudeZone)
	return ok && selection.tier == 1 && selection.position != "center"
}

// anchorStationEdgePower 职责：用赤道环北缘固定边缘塔候选的补电坐标；使用：机器与运输线全部落位后；边界：南缘交由正式半周重定位并复验，所有几何与物流规则照常执行。
func (b *builder) anchorStationEdgePower(ctx context.Context, layout *SurfaceLayout) error {
	if !stationEquatorEdge(layout) {
		return &blueprint.Error{Code: "GEN_E_SURFACE", Message: "整排供料的边缘塔候选需要赤道边缘"}
	}
	encoding, err := b.prepareSurfaceEncodingContext(ctx, layout)
	if err != nil {
		return err
	}
	if len(encoding.areas) != 1 {
		return &blueprint.Error{Code: "GEN_E_SURFACE_CAPACITY", Message: "边缘塔候选需要单区补电坐标"}
	}
	band, _, err := densityLayoutBand(layout)
	if err != nil {
		return err
	}
	width, height := int(encoding.areas[0].Width), int(encoding.areas[0].Height)
	// 南缘可由半周对称候选保留已补电的相对姿态，避免从赤道中部迁移时改变电网跨度和塔间距。
	anchor := band.high - height + 1
	if !candidateFitsRing(anchor, 0, height-1, width, layout.GridSegment) {
		return &blueprint.Error{Code: "GEN_E_SURFACE_CAPACITY", Message: "赤道边缘无法容纳整排供料塔候选"}
	}
	encoding.reanchorSurfaceEncoding(anchor)
	encoding.anchorCandidates = []int{anchor}
	b.connectedPowerEncoding = encoding
	return nil
}
