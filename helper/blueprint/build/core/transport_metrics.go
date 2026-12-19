package build

// 文件职责：从最终编码记录统计真实传送带连接成本。
// 使用：物流摘要收尾及独立离线回归；边界：只度量已核验连接，不替代连接池、碰撞、容量或游戏输送检查。

import (
	"context"
	"fmt"
	"math"

	"DysonSphereBox/helper/blueprint"
)

// updateTotalBeltMetrics 职责：从最终世界位置计量唯一带实体及全部带间连接；使用：各模式共同收尾；边界：单次弦长不计重复lane，不把添加传送带作为提高空间利用率的奖励。
func updateTotalBeltMetrics(ctx context.Context, encoding *surfaceEncoding, records []blueprint.Building, metrics *LayoutMetrics) error {
	if encoding == nil {
		encoding = newPlanarRuleEncoding()
	}
	positions, err := encoding.surfaceWorldPositions(records)
	if err != nil {
		return err
	}
	var byIndex map[int32]int
	for i, record := range records {
		if record.Index != int32(i) {
			byIndex = make(map[int32]int, len(records))
			for j, entity := range records {
				byIndex[entity.Index] = j
			}
			break
		}
	}
	metrics.BeltCount, metrics.TotalBeltLengthMeters = 0, 0
	for i, record := range records {
		if ctx.Err() != nil {
			return &blueprint.Error{Code: "GEN_E_TIMEOUT", Message: "全带长度统计已取消或超时"}
		}
		if !surfaceIsBelt(record.ItemID) {
			continue
		}
		metrics.BeltCount++
		next := int(record.OutputObjIdx)
		if byIndex != nil {
			var ok bool
			next, ok = byIndex[record.OutputObjIdx]
			if !ok {
				continue
			}
		}
		if next < 0 || next >= len(records) || !surfaceIsBelt(records[next].ItemID) {
			continue
		}
		a, c := positions[i], positions[next]
		metrics.TotalBeltLengthMeters += math.Sqrt((a.x-c.x)*(a.x-c.x) + (a.y-c.y)*(a.y-c.y) + (a.z-c.z)*(a.z-c.z))
	}
	return nil
}

// documentEnvelopeArea 职责：以蓝图编码区计算占地；使用：提前比较和最终度量共用；边界：不同 Area 各自计量。
func documentEnvelopeArea(areas []blueprint.Area) float64 {
	var total float64
	for _, area := range areas {
		total += float64(area.Width) * float64(area.Height)
	}
	return total
}

// CheckPackingAreaBeforeRange 职责：使用已重定位且完成货物绑定的 Area 拒绝严格超限的精修；
// 使用：连续可用纬度扫描之前；边界：只限已确定的球面 Area，范围、运输绑定与速率注解不再改变它们。
func (draft GeometryDraft) CheckPackingAreaBeforeRange(ctx context.Context, maximum float64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if maximum <= 0 || draft.data == nil || draft.data.phase != geometryCargoBound || draft.data.surface == nil {
		return nil
	}
	area := documentEnvelopeArea(draft.data.surface.areas)
	if !envelopeAreaDominated(area, maximum) {
		return nil
	}
	return &blueprint.Error{Code: "GEN_I_DENSITY_DOMINATED",
		Message: fmt.Sprintf("定稿占地 %.0f 格超过已批准的 %.0f 格", area, maximum)}
}

// CheckTransportCostLimit 职责：在昂贵的完整验收之前排除超出已批准实物成本的候选；使用：几何定稿以后；
// 边界：零米是有效上界；没有已验收设施数时仍按原面积、带长规则；紧排比较不使用短带的顺序。
func (s GeometrySnapshot) CheckTransportCostLimit(ctx context.Context, maxArea float64, maxMeters *float64, maxFacilities *int) error {
	if err := checkGeometryInputs(ctx, s); err != nil {
		return err
	}
	area := documentEnvelopeArea(s.data.document.Areas)
	if maxArea > 0 && area > maxArea {
		return &blueprint.Error{Code: "GEN_I_DENSITY_DOMINATED", Message: fmt.Sprintf("定稿占地 %.0f 格超过已批准的 %.0f 格", area, maxArea)}
	}
	if maxMeters == nil {
		return nil
	}
	facilityTie := false
	if maxFacilities != nil && *maxFacilities >= 0 {
		mode := s.data.request.Mode
		facilities := layoutFacilityCount(s.data.document.Buildings, mode == 3 || mode == 4)
		if facilities > *maxFacilities {
			return &blueprint.Error{Code: "GEN_I_DENSITY_DOMINATED", Message: "短带候选的实际物流设施多于已验收布局"}
		}
		facilityTie = facilities == *maxFacilities
	}
	var metrics LayoutMetrics
	if err := updateTotalBeltMetrics(ctx, s.data.surface, s.data.document.Buildings, &metrics); err != nil {
		return err
	}
	if metrics.TotalBeltLengthMeters > *maxMeters {
		return &blueprint.Error{Code: "GEN_I_DENSITY_DOMINATED", Message: fmt.Sprintf("定稿带长 %.3f 米超过已批准的 %.3f 米", metrics.TotalBeltLengthMeters, *maxMeters)}
	}
	if facilityTie && area == maxArea && metrics.TotalBeltLengthMeters == *maxMeters && !shortBeltEdgeTieCanImprove(s.data.request.SurfaceLayout) {
		return &blueprint.Error{Code: "GEN_I_DENSITY_EQUIVALENT", Message: "短带候选的实际设施、占地和带长均未优于已验收布局"}
	}
	return nil
}

// shortBeltEdgeTieCanImprove 职责：识别短带比较中能在设施、面积及米数持平时领先的纬带条件；
// 使用：物理图前置同目标判定；边界：显式第三档边缘仍按完整区域许可与验收结果择优。
func shortBeltEdgeTieCanImprove(layout *SurfaceLayout) bool {
	if layout == nil {
		return false
	}
	selection, valid := densityLatitudeSelectionFor(layout.LatitudeZone)
	return valid && selection.tier == 3 && selection.position != "center"
}

// updateBeltConnectionMetrics 职责：按唯一实体输出重算跨区和升降带段；使用：所有模式完成最终编号后；边界：Area 局部 Z 均为离地高度，平面 XY 或不同 Area 原点不参与高度推断。
func updateBeltConnectionMetrics(metrics *LayoutMetrics, records []blueprint.Building) error {
	metrics.CrossAreaConnections, metrics.CrossLayerConnections = 0, 0
	for _, record := range records {
		if !surfaceIsBelt(record.ItemID) || record.OutputObjIdx < 0 {
			continue
		}
		if int(record.OutputObjIdx) >= len(records) {
			return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: fmt.Sprintf("带 %d 指向蓝图外建筑", record.Index)}
		}
		target := records[record.OutputObjIdx]
		if target.AreaIndex != record.AreaIndex {
			metrics.CrossAreaConnections++
		}
		if surfaceIsBelt(target.ItemID) && math.Abs(float64(record.LocalOffset.Z)-float64(target.LocalOffset.Z)) > 1e-6 {
			metrics.CrossLayerConnections++
		}
	}
	return nil
}
