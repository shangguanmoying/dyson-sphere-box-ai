package build

import (
	"context"
	"math"

	"DysonSphereBox/helper/blueprint"
)

// stationCellSurfaceAvailable 在高纬只接受已经选定真实格网窗口的分支。低纬单区域按原编排验证。
func stationCellSurfaceAvailable(input *PreparedInput) bool {
	layout := input.request.SurfaceLayout
	return !input.RequiresNativeSurface() || layout != nil && layout.polarRoot
}

// stationGroundModuleZone 按真实选区判断可否试排地面生产模块。大厂估算量只决定何时切换原生搜索，
// 同一赤道或中纬选区的机型、槽位与带距不随工厂规模改变。
func stationGroundModuleZone(input *PreparedInput) bool {
	layout:=input.request.SurfaceLayout
	if layout==nil || layout.LatitudeZone=="" {return true}
	selection,ok:=densityLatitudeSelectionFor(layout.LatitudeZone)
	return ok && selection.tier<=3
}

// placeStationCellOnSurface 将整座塔、生产设备、实际槽位及内部物流作为一个刚体投影。
// 窄纬圈内沿经向格线环绕方向排长边，随后实际球面跨度、货物接点和建造盒仍逐项检查。
func (b *builder) placeStationCellOnSurface(ctx context.Context, input *PreparedInput, units []denseSpatialUnit) error {
	if len(units) != 1 || len(units[0].entities) != len(b.all) {
		return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "专用产线缺少完整的闭合单元"}
	}
	if layout := input.request.SurfaceLayout; layout != nil && layout.polarRoot {
		low, high := bounds(b.all)
		if high.y-low.y > high.x-low.x {
			rotatePlacedQuarter(b.all, 1)
			for _, r := range units[0].transportRows() {
				r.quarterTurns = (r.quarterTurns + 1) % 4
			}
			low, _ = bounds(b.all)
		}
		shift(b.all, -math.Floor(low.x), -math.Floor(low.y), 0)
		if err := b.placePolarUnitFrames(ctx, units); err != nil {
			return err
		}
	}
	b.surfaceBlocks = []surfaceBlockRange{{begin: 0, end: len(b.all)}}
	return ctx.Err()
}
