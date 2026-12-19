package build

// 文件职责：以已验证真实几何比较严格带与跨带结果。
// 使用：引擎只读比较器；边界：不运行候选、不增加设施、不用改变产量换取更好的外观指标。

import (
	"fmt"

	"DysonSphereBox/helper/blueprint"
)

// UsesAdjacentSurface 职责：返回该完整结果实际使用的选区许可；使用：相邻带归约；边界：零值结果拒绝，不能把未验证结果当严格基线。
func UsesAdjacentSurface(snapshot VerifiedSnapshot) (bool, error) {
	if snapshot.geometry.data == nil || snapshot.validation.data == nil {
		return false, fmt.Errorf("surface comparison requires verified snapshot")
	}
	layout := snapshot.geometry.data.request.SurfaceLayout
	return layout != nil && layout.ExpandAdjacent, nil
}

// BetterAdjacentCandidate 职责：按共同形状规则比较跨带与严格带结果；使用：完整终检后的选区归约；边界：真实设施数计入同档排序，拒绝缺失或错配验证的快照，不写入诊断或实体。
func BetterAdjacentCandidate(candidate, base VerifiedSnapshot) (bool, error) {
	if candidate.geometry.data == nil || base.geometry.data == nil || candidate.validation.data == nil || base.validation.data == nil ||
		candidate.validation.data.geometry != candidate.geometry.data || base.validation.data.geometry != base.geometry.data ||
		candidate.validation.data.logistics == nil || base.validation.data.logistics == nil {
		return false, fmt.Errorf("surface comparison requires verified snapshots")
	}
	return betterLayoutCandidate(candidate.Metrics(), candidate.layoutFacilityCount(), base.Metrics(), base.layoutFacilityCount(), candidate.isStationLayout() && base.isStationLayout()), nil
}

// isStationLayout 职责：识别已冻结的行星与星际塔模式；使用：候选及过程预览共用择优口径；边界：调用者已取得完整验证快照。
func (snapshot VerifiedSnapshot) isStationLayout() bool {
	mode := snapshot.geometry.data.request.Mode
	return mode == 3 || mode == 4
}

// layoutFacilityCount 职责：从真实验证记录统计设施；使用：跨带与预览评分；边界：塔模式只计物流塔，配送器沿用其它模式的设施口径。
func (snapshot VerifiedSnapshot) layoutFacilityCount() int {
	return layoutFacilityCount(snapshot.geometry.data.document.Buildings, snapshot.isStationLayout())
}

// ShortBeltFacilityLimit 职责：交付已验收基线的实际设施上界；使用：短带前置比较；
// 边界：形状未达标或证据缺失不建立上界，因形状档位的优先级高于设施数。
func (snapshot VerifiedSnapshot) ShortBeltFacilityLimit() int {
	if snapshot.dataMismatch() || !LayoutShapeAccepted(snapshot.Metrics()) {
		return -1
	}
	return snapshot.layoutFacilityCount()
}

// layoutFacilityCount 职责：共用正式归约与物理图前置比较的设施口径；
// 使用：已验证或定稿实体；边界：塔模式不把配送器计作物流塔。
func layoutFacilityCount(records []blueprint.Building, station bool) int {
	count := 0
	for _, record := range records {
		if surfaceIsStation(record.ItemID) || !station && record.ItemID == 2107 {
			count++
		}
	}
	return count
}

// PreferShortBelts 职责：在相同工厂的短带精修中选择交通成本较低的成品；使用：各候选已经核对基线占地和带长上界；
// 边界：先满足形状、设备数和指定纬带，保留并列结果。米数来自最终带间连接。
func PreferShortBelts(candidate, incumbent VerifiedSnapshot) (bool, error) {
	if candidate.dataMismatch() || incumbent.dataMismatch() {
		return false, fmt.Errorf("short belt comparison requires matching geometry and validation")
	}
	a, b := candidate.Metrics(), incumbent.Metrics()
	if LayoutShapeAccepted(a) != LayoutShapeAccepted(b) {
		return LayoutShapeAccepted(a), nil
	}
	fa, fb := candidate.layoutFacilityCount(), incumbent.layoutFacilityCount()
	if fa != fb {
		return fa < fb, nil
	}
	if edge := compareDenseLatitudeEdge(candidate.geometry.data.request.SurfaceLayout, candidate.validation.data.surfacePlan, incumbent.validation.data.surfacePlan); edge != 0 {
		return edge < 0, nil
	}
	// 同一基线下，面积比与带长比的乘积和绝对乘积排序相同，两个指标都可影响择优。
	if ac, bc := a.EnvelopeArea*a.TotalBeltLengthMeters, b.EnvelopeArea*b.TotalBeltLengthMeters; ac != bc {
		return ac < bc, nil
	}
	if a.TotalBeltLengthMeters != b.TotalBeltLengthMeters {
		return a.TotalBeltLengthMeters < b.TotalBeltLengthMeters, nil
	}
	return a.EnvelopeArea < b.EnvelopeArea, nil
}

// dataMismatch 职责：检查只读度量的归属；使用：候选比较；边界：拒绝缺失或来自另一份实体图的验证。
func (snapshot VerifiedSnapshot) dataMismatch() bool {
	return snapshot.geometry.data == nil || snapshot.validation.data == nil || snapshot.validation.data.geometry != snapshot.geometry.data || snapshot.validation.data.logistics == nil
}
