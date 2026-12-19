package build

// 文件职责：检查球面蓝图内部的动态物流占用。
// 使用：静态盒检查之后检查带交叉与修正后的分拣器动态盒；边界：尚不覆盖已有世界实体、Unity Physics 和完整带胶囊豁免。

import (
	"context"

	"DysonSphereBox/helper/blueprint"
)

// validateDynamicFacilities 职责：验证端口修正和分拣器互相占用；使用：最终记录出口；边界：按游戏预览规则分拣器与非分拣器互免，不混进静态占用集合。
func (encoding *surfaceEncoding) validateDynamicFacilities(ctx context.Context, records []blueprint.Building) error {
	return encoding.validateDynamicFacilitiesMeasured(ctx, records, nil)
}

// validateDynamicFacilitiesMeasured 职责：完整复算动态占用并可记录同次实际跨度；使用：连续纬带探测；边界：始终保留机对机臂原配置和运动盒要求。
func (encoding *surfaceEncoding) validateDynamicFacilitiesMeasured(ctx context.Context, records []blueprint.Building, spans map[int32]int32) error {
	restore, err := encoding.beginPositionSnapshot(records)
	if err != nil {
		return err
	}
	defer restore()
	if err := encoding.validateTankBufferPorts(ctx, records); err != nil {
		return err
	}
	if err := encoding.validateSurfacePowerNodeSpacing(ctx, records); err != nil {
		return err
	}
	if err := encoding.validateSurfaceStationSpacing(ctx, records); err != nil {
		return err
	}
	if err := encoding.validateBeltCrossings(ctx, records); err != nil {
		return err
	}
	if err := encoding.validateBeltBuildingOccupancy(ctx, records); err != nil {
		return err
	}
	boxes, err := encoding.measureSurfaceInserterBoxes(ctx, records, spans, true)
	if err != nil {
		return err
	}
	if err := checkInserterBoxConflicts(ctx, boxes); err != nil {
		return err
	}
	encoding.plan.CollisionCoverage = "staticBuildColliders+powerNodeSpacing+stationSpacing+beltCrossings+beltBuildingOccupancy+spraycoaterChannels+inserterSlotPoses+inserterBuildColliders"
	return nil
}
