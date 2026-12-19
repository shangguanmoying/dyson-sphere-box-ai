package build

// 文件职责：在小厂性能诊断中读取真实快照尺寸。只访问只读几何和计数，不复制建筑。

import "math"

// ConnectedAssemblyDimensions 返回小型候选完成装配时的面积网格维度和实际实体数。
func (snapshot AssemblySnapshot) ConnectedAssemblyDimensions() (int, int, int, bool) {
	d := snapshot.data
	if d == nil || d.evidence == nil || !d.request.CollectPerformance || d.request.Plan.MachineCount > machineDirectMaxRows {
		return 0, 0, 0, false
	}
	lo, hi := bounds(d.evidence.all)
	return int(math.Ceil(hi.x-lo.x)) + 1, int(math.Ceil(hi.y-lo.y)) + 1, len(d.evidence.all), true
}

// ConnectedFinalDimensions 只在已完成的文档中读取最终区域和实体数，作为候选对照证据。
func (snapshot GeometrySnapshot) ConnectedFinalDimensions() (int, int, int, bool) {
	d := snapshot.data
	if d == nil || !d.request.CollectPerformance || d.request.Plan.MachineCount > machineDirectMaxRows {
		return 0, 0, 0, false
	}
	if len(d.document.Areas) == 1 {
		area := d.document.Areas[0]
		return int(area.Width), int(area.Height), len(d.document.Buildings), true
	}
	return int(d.document.DragBoxSize.X), int(d.document.DragBoxSize.Y), len(d.document.Buildings), true
}
