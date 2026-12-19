package build

// 文件职责：在创建整条街道之前核对共轨机排是否有一致平移量。
// 使用：直连的相向熔炉或制造台街道；边界：两个重复节距或两侧相位不能接续才提前拒绝。

import (
	"math"

	"DysonSphereBox/helper/blueprint"
)

// denseStreetParityFits 职责：用实际模板两台的横向相位和两种重复节距检查所有容量段接缝；
// 使用：完成原型双排探针、正式创建带和分拣器之前；边界：只有两个实际机器列均要求不同平移量才拒绝。
func denseStreetParityFits(counts, order []int, perStreet int, pitch, pairedPitch, firstX, secondX float64) bool {
	rowCounts := [2]int{}
	basis := secondX - firstX
	for i, group := range order {
		if i%perStreet == 0 {
			rowCounts = [2]int{}
		}
		count := counts[group]
		size := [2]int{(count + 1) / 2, count / 2}
		floors := [2]float64{firstX, secondX}
		if rowCounts[0] > rowCounts[1] {
			// 旋转半周互换两排。原来最东的机器成为新排最西的机器。
			floors[0], floors[1] = -(secondX + float64(size[1]-1)*pairedPitch), -(firstX + float64(size[0]-1)*pairedPitch)
			size[0], size[1] = size[1], size[0]
		}
		if size[0] != 0 && size[1] != 0 {
			south := float64(rowCounts[0])*pitch - floors[0]
			north := float64(rowCounts[1])*pitch + basis - floors[1]
			// 解析式与先按原型逐台建坐标再旋转的累加次序不同。候选临界时保留原窄相位。
			if math.Abs(south-north) > 1.0001e-5 {
				return false
			}
		}
		rowCounts[0] += size[0]
		rowCounts[1] += size[1]
	}
	return true
}

// denseStreetParityError 职责：保留原容量接续失败代码；使用：先验接续与正式装配。
func denseStreetParityError() error {
	return &blueprint.Error{Code: "GEN_E_DENSITY_STREET_PARITY", Message: "容量组的奇偶布局无法按同一周期接续两排"}
}
