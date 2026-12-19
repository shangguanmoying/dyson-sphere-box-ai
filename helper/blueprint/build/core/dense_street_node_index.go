package build

// 文件职责：索引已就位容量段的带节点；使用：同一活动段的全部接缝试探；边界：只索引本轮保持原坐标的节点。

import (
	"math"

	"DysonSphereBox/helper/blueprint"
)

// denseStreetNodeIndex 职责：保存固定带中心；使用：活动段平移后的同高节点核验；边界：跨容量段提交后重新建立。
type denseStreetNodeIndex map[[3]int][]vector

// newDenseStreetNodeIndex 职责：登记活动段以外的带中心；使用：进入一组接缝试探前；边界：不依赖建筑序号或带连接。
func newDenseStreetNodeIndex(all, current []*placed) denseStreetNodeIndex {
	members := make(map[*placed]bool, len(current))
	for _, entity := range current {
		members[entity] = true
	}
	cells := make(denseStreetNodeIndex)
	for _, entity := range all {
		if surfaceIsBelt(entity.record.ItemID) && !members[entity] {
			point := denseStreetNodeWorld(entity)
			cell := denseStreetNodeCell(point)
			cells[cell] = append(cells[cell], point)
		}
	}
	return cells
}

// denseStreetNodeWorld 职责：将带节点中心转为米制坐标；使用：桶登记及查询；边界：保留接缝规则的原切平面和层高。
func denseStreetNodeWorld(entity *placed) vector {
	return vector{entity.a.x * planarGridLength, entity.a.y * planarGridLength, entity.a.z * 1.3333333}
}

// denseStreetNodeCell 职责：计算带中心覆盖桶；使用：宽相位；边界：负坐标按原向下取整。
func denseStreetNodeCell(p vector) [3]int {
	return [3]int{int(math.Floor(p.x / .35)), int(math.Floor(p.y / .35)), int(math.Floor(p.z / .35))}
}

// checkSeparation 职责：核对不同容量段的同高节点至少保留原有0.35米相位；使用：每次活动段试探；边界：异高节点仍走原球面去重与碰撞规则。
func (cells denseStreetNodeIndex) checkSeparation(current []*placed) error {
	for _, entity := range current {
		if !surfaceIsBelt(entity.record.ItemID) {
			continue
		}
		point := denseStreetNodeWorld(entity)
		key := denseStreetNodeCell(point)
		for x := -1; x <= 1; x++ {
			for y := -1; y <= 1; y++ {
				for z := -1; z <= 1; z++ {
					for _, other := range cells[[3]int{key[0] + x, key[1] + y, key[2] + z}] {
						if math.Abs(point.z-other.z) > 1e-6 {
							continue
						}
						if math.Pow(point.x-other.x, 2)+math.Pow(point.y-other.y, 2)+math.Pow(point.z-other.z, 2) < .35*.35-1e-9 {
							return &blueprint.Error{Code: "GEN_E_DENSITY_STREET_PHASE", Message: "相邻容量段的节点相位小于0.35米，不能合并独立带"}
						}
					}
				}
			}
		}
	}
	return nil
}
