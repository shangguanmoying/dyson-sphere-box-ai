package build

// 文件职责是按最终许可纬度估计并传递源炉排机距下限。
// 使用于实物布局前，所有实体仍使用最终记录的球面规则验收。

import (
	"fmt"
	"math"

	buildgeometry "DysonSphereBox/helper/blueprint/build/geometry"
	"DysonSphereBox/helper/blueprint/build/placement"
)

// stripEastwardMachinePitch 按实际模型包络和最终经纬转换给出向上取整的机距。
// min/max 是最终纬向格界，longitudeStep 是装配经向一格的弧度。
// 同高同纬、0/180 度炉向共用东向分离轴。跨 Area 时每段按有效经度步长分别计算。
func stripEastwardMachinePitch(item, model int16, minGrid, maxGrid int, longitudeStep, clearance float64) (float64, error) {
	if minGrid < -250 || maxGrid > 250 || minGrid > maxGrid ||
		!finitePositive(longitudeStep) || !finitePositive(clearance) {
		return 0, fmt.Errorf("炉距估算缺少有效的最终纬度或经度步长")
	}
	catalog, err := placement.LoadCatalog()
	if err != nil {
		return 0, err
	}
	shapes, err := catalog.Shapes(item, model)
	if err != nil {
		return 0, err
	}
	plane := newPlanarRuleEncoding()
	eastLow, eastHigh, transverse := math.Inf(1), math.Inf(-1), 0.
	for _, yaw := range []float32{0, 180} {
		for _, shape := range shapes {
			box, err := plane.colliderBox(vector{}, yaw, shape)
			if err != nil {
				return 0, err
			}
			lo, hi := box.Bounds()
			eastLow, eastHigh = min(eastLow, lo[0]), max(eastHigh, hi[0])
			up := max(math.Abs(lo[1]), math.Abs(hi[1]))
			north := max(math.Abs(lo[2]), math.Abs(hi[2]))
			transverse = max(transverse, math.Hypot(up, north))
		}
	}
	latitudeStep, err := buildgeometry.LatitudeStep32(buildgeometry.Vanilla200)
	if err != nil {
		return 0, err
	}
	latitude := float64(max(absInt(minGrid), absInt(maxGrid))) * float64(latitudeStep)
	radius := 200 + float64(buildgeometry.BaseLift)
	// 中点东向的根点弦长为 2R cos(phi) sin(theta/2)。
	// 各定向盒离开根点切线的投影至多增加 transverse * sin(theta/2)。
	denominator := 2 * (radius*math.Cos(latitude) - transverse)
	ratio := (eastHigh - eastLow + clearance) / denominator
	if denominator <= 0 || !finitePositive(ratio) || ratio >= 1 {
		return 0, fmt.Errorf("模型 %d/%d 无有效的经向安全炉距", item, model)
	}
	return math.Ceil(2*math.Asin(ratio)/longitudeStep*20) / 20, nil
}
