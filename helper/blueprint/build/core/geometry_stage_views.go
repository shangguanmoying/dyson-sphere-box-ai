package build

// 文件职责：为只新增物流证据或生产分区的几何变换复制变动字段。
// 使用：实际供电和区域检查通过后共享已冻结的实体及球面坐标；边界：产生或移动实体仍须恢复私有装配图。

import (
	"context"
	"fmt"
	"unsafe"
)

// finalPowerChangeChecks 职责：统一补电和删塔的实际数量与规则说明；使用：原地保留和有变更的两种几何步骤。
func finalPowerChangeChecks(added, removed int) [2]LogisticsCheck {
	return [2]LogisticsCheck{
		{RuleID: "final-power-repair", Status: "passed", Message: fmt.Sprintf("按最终坐标补建 %d 座地面感应塔，消费者覆盖与内部单网随后共同终检", added)},
		{RuleID: "final-power-prune", Status: "passed", Message: fmt.Sprintf("按最终坐标去除 %d 座冗余感应塔，保留消费者覆盖和原电网连接", removed)},
	}
}

// finishUnprunedPower 职责：在原图已证明无需删塔时只发布新检查列表；使用：保留当前覆盖的冻结快照；边界：即使旧列表有剩余容量也不在其后原地写入。
func finishUnprunedPower(ctx context.Context, draft GeometryDraft) (GeometryDraft, error) {
	next, err := advanceUnchangedGeometry(ctx, draft, geometryPowerRepaired, geometryPowerPruned)
	if err != nil {
		return GeometryDraft{}, err
	}
	assembly := *next.data.assembly.data
	evidence := *assembly.evidence
	if evidence.logistics == nil {
		return next, nil
	}
	logistics := *evidence.logistics
	added := finalPowerChangeChecks(next.data.addedPoles, 0)
	checks := make([]LogisticsCheck, len(logistics.Checks)+len(added))
	n := copy(checks, logistics.Checks)
	copy(checks[n:], added[:])
	logistics.Checks = checks
	evidence.logistics = &logistics
	assembly.evidence = &evidence
	extra := int64(cap(checks))*int64(unsafe.Sizeof(LogisticsCheck{})) + int64(len(added[0].Message)+len(added[1].Message)) + 1024
	next.data.bytes += extra
	assembly.bytes = next.data.bytes
	next.data.assembly.data = &assembly
	return next, nil
}

// finalizedZonesOnly 职责：从已经归位的私有只读实体计算实际分区；使用：区域坐标无须重定位时；边界：只替换新草稿的分区，后续几何操作照常验证。
func finalizedZonesOnly(ctx context.Context, draft GeometryDraft) (GeometryDraft, error) {
	next, err := advanceUnchangedGeometry(ctx, draft, geometryPowerPruned, geometryRelocated)
	if err != nil {
		return GeometryDraft{}, err
	}
	assembly := next.data.assembly.data
	view := builder{all: assembly.evidence.all, zones: assembly.zones}
	if next.data.surface != nil && next.data.surface.relocation != nil {
		next.data.zones = view.relocatedProductionZones(next.data.records)
	} else {
		next.data.zones = view.finalProductionZones()
	}
	next.data.bytes += int64(cap(next.data.zones))*int64(unsafe.Sizeof(Zone{})) + 128
	return next, ctx.Err()
}
