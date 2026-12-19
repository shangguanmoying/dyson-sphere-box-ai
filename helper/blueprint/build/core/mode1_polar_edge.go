package build

// 文件职责：为密铺直连的北极北边缘候选选择贴边生产单元，并按端口适配后的实际实体重建根区域。
// 使用：直连候选枚举、原生单元装箱和补电前的编码；边界：只使用本次授权的相邻纬带，机器和连接随刚性单元移动，仍执行完整规则。

import (
	"context"
	"math"
)

// connectedPolarNorthAnchorKey 职责：标识本轮直连北缘种子；使用：装箱和编码；边界：仅通过候选规格显式启用。
type connectedPolarNorthAnchorKey struct{}

// PreferAdjacentConnectedPolarWindow 职责：识别可先试原生邻带窗口的多工序直连；使用：工作流搜索顺序及直连种子枚举。
// 边界：保留正式单带及完整邻带回退，不改变原纬区和扩带选项。
func (input *PreparedInput) PreferAdjacentConnectedPolarWindow() bool {
	req := input.request
	if req.Mode != 1 || req.Density != densityDense || len(req.productions) < 2 || req.SurfaceLayout == nil || !req.SurfaceLayout.ExpandAdjacent {
		return false
	}
	selection, ok := densityLatitudeSelectionFor(req.SurfaceLayout.LatitudeZone)
	return ok && selection.tier == 5 && selection.hemisphere > 0 && selection.position == "north"
}

// prioritizeConnectedPolarNorthUnit 职责：先试将经向实体跨度较窄的独立生产行贴近极点；使用：北缘种子的原生装箱。
// 边界：同宽按原排布顺序，保留其它单元的相对次序，没有独立生产行时沿用原装箱。
func prioritizeConnectedPolarNorthUnit(parts []polarUnitOccupancy) bool {
	first, smallest := -1, math.Inf(1)
	for i, part := range parts {
		if part.unit.row == nil || len(part.unit.entities) == 0 {
			continue
		}
		scale := part.unit.entities[0].nativeUnitScale
		if !finitePositive(scale) {
			continue
		}
		width := (part.high.x - part.low.x) / scale
		if width < smallest {
			first, smallest = i, width
		}
	}
	if first < 0 {
		return false
	}
	if first > 0 {
		part := parts[first]
		copy(parts[1:first+1], parts[:first])
		parts[0] = part
	}
	return true
}

// connectedPolarNorthAnchorRows 职责：按现有北缘位置约束计算锚定单元的扫描行数；使用：首个真实生产行。
// 边界：最终纬界仍按编码实体和静态建造盒验收。
func connectedPolarNorthAnchorRows(frame *densePolarFrame, selection densityLatitudeSelection) int {
	_, north := denseLatitudeReferenceRange(selection)
	return max(0, frame.start+frame.height-(north-denseLatitudeEdgeTolerance))
}

// refreshConnectedPolarEnvelope 职责：端口适配后若有真实端点超出初次区域，按实际占位重算根坐标。
// 使用：北缘直连种子在球面补电前；边界：只改变区域原点及坐标单位，区域和整圈容量仍由原生编码检查。
func (b *builder) refreshConnectedPolarEnvelope(ctx context.Context, layout *SurfaceLayout, encoding *surfaceEncoding) (*surfaceEncoding, error) {
	low, high := bounds(b.all)
	if low.x >= 0 && low.y >= 0 && high.x <= float64(encoding.plan.LayoutWidth-1) && high.y <= float64(encoding.plan.LayoutHeight-1) {
		return encoding, nil
	}
	if rows := int(math.Floor(low.y)); rows < 0 {
		shift(b.all, 0, -float64(rows), 0)
		b.polarFrame.start += rows
		b.polarFrame.height -= rows
	}
	return b.preparePolarRootEncoding(ctx, layout)
}
