package build

// 文件职责：从原型槽位选择副产物级联门的下料及续接角色。
// 使用：装配与最终证明共用角色选择；边界：楼层来自原生槽点，过滤始终关闭。

import (
	"math"

	"DysonSphereBox/helper/blueprint"
)

// cascadeSplitterGateSpec 职责：选择西输入、东溢流和地面优先下料；使用：装配者可设置origin；
// 边界：输入与溢流保持同一原生最高层，下料取最低层，未知几何失败。
func cascadeSplitterGateSpec(model int16) (splitterGateSpec, error) {
	profile, err := loadSplitterPortProfile(model)
	if err != nil {
		return splitterGateSpec{}, err
	}
	low, high := math.Inf(1), math.Inf(-1)
	for _, port := range profile.ports {
		low = math.Min(low, port.point[1])
		high = math.Max(high, port.point[1])
	}
	const tolerance = 1e-5
	for _, yaw := range []float32{90, 0, 180, 270} {
		input, overflow, priority := int8(-1), int8(-1), int8(-1)
		best := math.Inf(-1)
		for slot, port := range profile.ports {
			direction := splitterGateRotate(port.forward, yaw)
			if math.Abs(port.point[1]-high) < tolerance && math.Abs(direction[2]) < tolerance {
				if direction[0] < -.999 {
					input = int8(slot)
				}
				if direction[0] > .999 {
					overflow = int8(slot)
				}
				continue
			}
			// 低层优先朝东下料，地面十字门则选南侧口，避免与续接争用。
			score := 2*direction[0] - direction[2]
			if math.Abs(port.point[1]-low) < tolerance && score > best+tolerance {
				best, priority = score, int8(slot)
			}
		}
		if input >= 0 && overflow >= 0 && priority >= 0 {
			return splitterGateSpec{model: model, yaw: yaw, input: input, outputs: []int8{priority, overflow}, priorityOutput: true}, nil
		}
	}
	return splitterGateSpec{}, &blueprint.Error{Code: "GEN_E_PORT_UNVERIFIED", Message: "分流器缺少同层续接槽或地面优先槽"}
}

// splitterGateParameters 职责：编码共同门的游戏参数；使用：装配与终检查收；边界：slot经角色校验，关闭优先时保持六位全零。
func splitterGateParameters(priorityOutput bool, slot int8) [6]int32 {
	var parameters [6]int32
	if priorityOutput {
		parameters[slot], parameters[4] = 1, 1<<slot
	}
	return parameters
}
