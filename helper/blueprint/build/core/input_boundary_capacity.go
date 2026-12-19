package build

// 文件职责：在装配前证明直连原料带的必要容量下界；使用：最低运输计划与独立容量校验共用。
// 边界：只使用用户许可纬带及真实外供总流，忽略出口预留以保持保守；通过不代表实际接口或完整布局可行。
import (
	"fmt"
	"math/big"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

// parallelFactoryImports 职责：从真实原矿或外部供给识别需要多带并行的原料；使用：选择先在原生窗口试算的配送工厂；
// 边界：只影响已授权窗口的顺序，不能改带档位、选区或缩减后续规格。
func parallelFactoryImports(req Request) bool {
	capacity, err := transport.BeltCapacityRat(req.Setting.BeltLv)
	if err != nil {
		return false
	}
	for _, item := range req.Plan.RawInputs {
		amount, err := quant.ItemRateExact(item)
		if err == nil && amount.Cmp(capacity) > 0 {
			return true
		}
	}
	return false
}

// inputBoundaryCapacity 职责：比较外供每物品最少带数与许可纬带三层接口的理论上限；使用：排除所有几何候选都无法补救的低档位。
// 边界：只用于显式选区的直连方案，不以当前小候选的高度强迫升档；平面、塔及配送模式不适用此下界。
func inputBoundaryCapacity(req Request, setting Setting) error {
	if req.Mode != 1 || req.SurfaceLayout == nil || req.SurfaceLayout.Mode == "planar" {
		return nil
	}
	selection, ok := densityLatitudeSelectionFor(req.SurfaceLayout.LatitudeZone)
	if !ok {
		return nil
	}
	// surface枚举之前没有实际depth；必要下界采用已授权支持范围的最大深度，避免提前删去深层候选可行的低档。
	// 这只放宽必要条件，不作为真实部署许可；每个实际候选及最终物理校验仍消费其固定depth。
	depth := req.SurfaceLayout.adjacentDepth
	if req.SurfaceLayout.ExpandAdjacent {
		depth = 3
	}
	bands := denseLatitudeAllowedBands(selection, req.SurfaceLayout.ExpandAdjacent, depth)
	if len(bands) == 0 {
		return nil
	}
	maximum := (bands[len(bands)-1].high - bands[0].low + 1) * denseBoundaryLevels
	capacity, err := transport.BeltCapacityRat(setting.BeltLv)
	if err != nil {
		return err
	}
	rates := map[int]materialRate{}
	for _, item := range req.Plan.RawInputs {
		value, err := quant.ItemRateExact(item)
		if err != nil || exact.Sign(value) < 0 {
			return inputStageError("外供速率不是有效非负数")
		}
		rates[item.ItemID] = exact.Add(rates[item.ItemID], value)
	}
	minimum := new(big.Int)
	for _, amount := range rates {
		minimum.Add(minimum, exact.CeilInt(exact.MustQuo(amount, capacity)))
	}
	if minimum.Cmp(big.NewInt(int64(maximum))) > 0 {
		return &blueprint.Error{Code: "GEN_E_BELT_CAPACITY", Message: fmt.Sprintf("当前带等级的外供至少需要%s条独立原料带，超过许可纬带三层接口理论上限%d条", minimum, maximum)}
	}
	return nil
}
