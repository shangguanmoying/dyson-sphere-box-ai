package build

// 文件职责：检查生成设施的感应塔覆盖并统计需要外部供电的网络分量。
// 使用：最终记录数值规则出口；边界：验证覆盖与网络连通，不假设蓝图自带发电，也不估算玩家电网容量。

import (
	"context"
	"fmt"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/transport"
)

// finalPowerConsumer 职责：识别本生成器支持且需要供电的实体；使用：覆盖检查；边界：带、箱、分流器和喷涂机不伪造耗电需求。
func finalPowerConsumer(record blueprint.Building) bool {
	return record.ItemID == packedPiler || record.RecipeID > 0 || record.ItemID >= 2011 && record.ItemID <= 2014 || surfaceIsStation(record.ItemID) || record.ItemID == 2030 || record.ItemID == 2107 || record.ItemID == 2313
}

// powerResearchLab 职责：识别使用研究站堆叠插槽的生产设施；使用：补塔、规则和剪塔；边界：仅覆盖两个受支持的原版研究站原型。
func powerResearchLab(record blueprint.Building) bool {
	return (record.ItemID == 2901 || record.ItemID == 2902) && record.RecipeID > 0
}

// validPowerLabSupport 职责：验证 PowerSystem 追到底层所需的真实相邻堆叠边；使用：装配指针和正式记录共用；边界：同列、同原型、同配方并通过 14 到 15 的堆叠插槽，不能借用远处设施。
func validPowerLabSupport(upper, lower blueprint.Building, top, bottom vector) bool {
	return upper.ItemID == lower.ItemID && upper.ModelIndex == lower.ModelIndex && upper.RecipeID == lower.RecipeID &&
		upper.InputToSlot == 14 && upper.InputFromSlot == 15 && top.z > bottom.z &&
		flySamePoint(top, vector{bottom.x, bottom.y, bottom.z + labLayerStep})
}

// validateFinalPowerCoverage 职责：检查实际消费者接电位置的感应塔覆盖，并统计塔网络；使用：NeedPower 请求；边界：分拣器使用首端实体位置，研究站上层复用有效连接的底层，不以碰撞盒中点代替接电点。
func validateFinalPowerCoverage(ctx context.Context, encoding *surfaceEncoding, records []blueprint.Building) (int, error) {
	coverRadius, err := transport.TeslaPowerCoverRadius()
	if err != nil {
		return 0, err
	}
	connectDistance, err := transport.TeslaPowerConnectDistance()
	if err != nil {
		return 0, err
	}
	positions, err := encoding.surfaceWorldPositions(records)
	if err != nil {
		return 0, err
	}
	byIndex := make(map[int32]int, len(records))
	for i := range records {
		byIndex[records[i].Index] = i
	}
	centers, err := finalPowerConsumerCenters(ctx, records, byIndex, positions)
	if err != nil {
		return 0, err
	}
	poles := []int{}
	occupied := worldSpatialIndex{}

	parents := make([]int, len(records))
	for i := range parents {
		parents[i] = i
	}
	var root func(int) int
	root = func(i int) int {
		for parents[i] != i {
			parents[i] = parents[parents[i]]
			i = parents[i]
		}
		return i
	}
	for i, record := range records {
		if ctx.Err() != nil {
			return 0, &blueprint.Error{Code: "GEN_E_TIMEOUT", Message: "供电网络检查已取消或超时"}
		}
		if record.ItemID != 2201 {
			continue
		}
		occupied.any(worldSpatialNeighbors(positions[i], connectDistance), func(j int) bool {
			if float64(surfacePowerDistanceSquared(positions[i], positions[j])) <= connectDistance*connectDistance {
				parents[root(i)] = root(j)
			}
			return false
		})
		poles = append(poles, i)
		occupied.addPoint(positions[i], connectDistance, i)
	}
	for i, record := range records {
		if ctx.Err() != nil {
			return 0, &blueprint.Error{Code: "GEN_E_TIMEOUT", Message: "供电覆盖检查已取消或超时"}
		}
		if !finalPowerConsumer(record) {
			continue
		}
		point := centers[i]
		covered := occupied.any(worldSpatialNeighbors(point, connectDistance), func(j int) bool {
			return float64(surfacePowerDistanceSquared(point, positions[j])) <= coverRadius*coverRadius
		})
		if !covered {
			return 0, &blueprint.Error{Code: "GEN_E_POWER_COVERAGE", Message: fmt.Sprintf("建筑 %d（物品 %d）不在已生成感应塔的 %.1f 米覆盖范围内", record.Index, record.ItemID, coverRadius)}
		}
	}
	networks := map[int]bool{}
	for _, i := range poles {
		networks[root(i)] = true
	}
	return len(networks), nil
}

// finalPowerConsumerCenters 职责：从正式记录解析消费者接电位置；使用：覆盖审计与剪塔共用；边界：破损的研究站链明确失败，分拣器仍使用实体首端。
func finalPowerConsumerCenters(ctx context.Context, records []blueprint.Building, byIndex map[int32]int, positions []vector) ([]vector, error) {
	centers := append([]vector(nil), positions...)
	for i, record := range records {
		if ctx.Err() != nil {
			return nil, &blueprint.Error{Code: "GEN_E_TIMEOUT", Message: "接电位置检查已取消或超时"}
		}
		if !powerResearchLab(record) {
			continue
		}
		current := i
		for records[current].InputObjIdx >= 0 {
			upper := records[current]
			j, exists := byIndex[upper.InputObjIdx]
			if !exists || records[j].AreaIndex != upper.AreaIndex ||
				!validPowerLabSupport(upper, records[j], localPowerOffset(upper), localPowerOffset(records[j])) {
				return nil, &blueprint.Error{Code: "GEN_E_POWER_COVERAGE", Message: fmt.Sprintf("研究站 %d 的堆叠供电链无效", record.Index)}
			}
			current = j
		}
		if records[current].LocalOffset.Z != 0 {
			return nil, &blueprint.Error{Code: "GEN_E_POWER_COVERAGE", Message: fmt.Sprintf("研究站 %d 的堆叠缺少接地底层", record.Index)}
		}
		centers[i] = positions[current]
	}
	return centers, nil
}

// localPowerOffset 职责：读取正式记录的首端局部坐标；使用：堆叠槽位置复核；边界：不用于球面覆盖距离计算。
func localPowerOffset(record blueprint.Building) vector {
	point := record.LocalOffset
	return vector{float64(point.X), float64(point.Y), float64(point.Z)}
}
