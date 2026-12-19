package build

// 文件职责：从实际建筑模型得出相向炉排的较紧机距。
// 使用：只读候选在建立带和臂的接续前取节距；边界：不降低真实臂、带、喷涂和球面碰撞终检。

import (
	"context"
	"math"
)

// foundryPrototypePitchKey 标记对真实模型使用较紧机距的独立候选，原相向共轨候选保持可选。
type foundryPrototypePitchKey struct{}

// usesFoundryPrototypePitch 读取本候选的真实原型节距规格，未声明的候选保持原有装配几何。
func usesFoundryPrototypePitch(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	enabled, _ := ctx.Value(foundryPrototypePitchKey{}).(bool)
	return enabled
}

// foundryPrototypePitch 按真实建造盒宽度并向上量化，给布置留出半个节距量化步长的净距。
// 使用：同朝向的炉和制造台共轨；边界：切平面节距仅为候选，所有实际球面位姿仍需验证。
func foundryPrototypePitch(machine *placed) (float64, error) {
	limits, err := prototypeLayoutFootprint(machine.record.ItemID, machine.record.ModelIndex)
	if err != nil {
		return 0, err
	}
	const subdivisions = 8
	width := limits[1].x - limits[0].x
	return math.Ceil(width*subdivisions+.5) / subdivisions, nil
}
