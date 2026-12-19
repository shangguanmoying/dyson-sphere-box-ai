package build

// 文件职责：从一行已装配机器还原接带底座及其服务层数。
// 使用：分拣器容量和联产来源检查共用此口径；边界：只沿真实的同列堆叠槽连接归并机器。

import (
	"errors"
	"math"
)

// labLayerStep 是研究站相邻两层的装配高度。装配和端口核验均使用本地格坐标。
const labLayerStep = 3

// machinePortLayers 按底座统计实体层数，上层以零层保留在成员表中。
// 使用：底座承担整列进出料，归属和机器数包含所有层；边界：终检传入存活表，缺失、分叉或错接均失败。
func (l *line) machinePortLayers(alive map[*placed]bool) (map[*placed]int, error) {
	layers := make(map[*placed]int, len(l.machines))
	for _, machine := range l.machines {
		if _, exists := layers[machine]; exists || machine == nil || alive != nil && !alive[machine] {
			return nil, errors.New("物料端口所属的生产机器缺失或重复登记")
		}
		layers[machine] = 0
	}
	above := map[*placed]*placed{}
	for _, machine := range l.machines {
		lower := machine.input
		if lower == nil {
			if l.info.MachineType == 6 && math.Abs(machine.a.z) > 1e-6 {
				return nil, errors.New("研究站上层缺少通向底座的实际堆叠连接")
			}
			continue
		}
		if _, sameRow := layers[lower]; !sameRow || l.info.MachineType != 6 ||
			lower.owner != machine.owner || lower.record.ItemID != machine.record.ItemID ||
			lower.record.ModelIndex != machine.record.ModelIndex || lower.record.RecipeID != machine.record.RecipeID ||
			machine.record.InputFromSlot != 15 || machine.record.InputToSlot != 14 ||
			!flySamePoint(machine.a, vector{lower.a.x, lower.a.y, lower.a.z + labLayerStep}) {
			return nil, errors.New("研究站堆叠未通过同行、同配方、垂直槽位及相邻层位置核验")
		}
		if above[lower] != nil {
			return nil, errors.New("同一研究站顶槽连接了多个上层")
		}
		above[lower] = machine
	}
	// 每条已核对的边严格升高一层，故从各底座遍历一次即可覆盖各自的整列。
	for _, base := range l.machines {
		if base.input == nil {
			for machine := base; machine != nil; machine = above[machine] {
				layers[base]++
			}
		}
	}
	return layers, nil
}
