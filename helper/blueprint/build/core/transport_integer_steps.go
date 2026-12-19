package build

// 文件职责：复用已确认的整数格点和正交邻边；使用：多目的地 A* 内部展开；边界：分数主路沿用真实坐标计算。

// integerTransportCell 职责：复用已为整数的原始坐标；使用：整数 A* 的邻格占位；边界：不用于任意候选端口。
func integerTransportCell(p vector) vector { return p }

// transportCellReserved 职责：读取已对齐格点的预留权限；使用：邻格占位查询；边界：仅源和宿保留原豁免。
func (env *transportEnvironment) transportCellReserved(cell vector, source, target *placed) bool {
	for owner := range env.reserved[cell] {
		if owner != source && owner != target {
			return true
		}
	}
	return false
}

// destinationStepCost 职责：对精确整数邻边简化恒为0或1的水平长度；使用：多终点展开；边界：横向权重与原浮点累加顺序一致，分数路径保留通用成本。
func (env *transportEnvironment) destinationStepCost(from, to vector, integer, dense bool) float64 {
	if !integer {
		return env.transportStepCost(from, to)
	}
	if from.z != to.z {
		return 1.5
	}
	weight := 1.
	if env.preferCorridor && !(env.isTransportBeltColumn(int(from.x), int(from.y)) && env.isTransportBeltColumn(int(to.x), int(to.y))) {
		weight = 1.25
	}
	if dense {
		weight += denseRouteHeightPenalty * max(0, from.z)
		weight += denseRouteOuterPenalty * (env.transportFootprintOverflow(from) + env.transportFootprintOverflow(to)) / 2
	}
	return weight
}
