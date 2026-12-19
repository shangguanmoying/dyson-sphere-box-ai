package build

// 文件职责：排序带实体缓存及消费级联的高纬向极边缘密铺塔窗口。
// 使用：球面窗口枚举完成后、探测窗口截取前；边界：保持原窗口集合和跨带授权，装配与规则仍逐项执行。

// prioritizeBufferedStationEdgeWindow 职责：优先尝试已有的较宽镜像窗口，为缓存支路及优先门留出纬向空间。
// 使用：密铺塔的邻带候选；边界：只有规范图声明消费级联、请求启用缓存且选中高纬向极边缘时调整顺序。
func prioritizeBufferedStationEdgeWindow(input *PreparedInput, selection densityLatitudeSelection, specs []SurfaceCandidateSpec) {
	req := input.request
	poleward := selection.hemisphere < 0 && selection.position == "south" ||
		selection.hemisphere > 0 && selection.position == "north"
	if req.Mode < 3 || req.Mode > 4 || req.Density != densityDense || !req.Setting.EnableIntermediateBuffer ||
		selection.tier < 4 || !poleward || !hasCascadeOutputs(input.graph) {
		return
	}
	// 复用邻带枚举中首个比理想窗口高一半的档位。半球旋转变换单元朝向与排布次序，
	// 只提前尝试能提供该空间的最小既有窗口。窄窗口及另一朝向仍保留。
	preferredRows := denseAdjacentIdealRows(req.Plan.MachineCount) * 3 / 2
	best := -1
	for i, spec := range specs {
		if spec.Strategy != "native-window" || !spec.ExpandAdjacent || !spec.Mirror || spec.OffsetWindow ||
			spec.ExtentRows < preferredRows || spec.LocalRectangleAspect != 0 || spec.TurnLongRows {
			continue
		}
		if best < 0 || spec.ExtentRows < specs[best].ExtentRows {
			best = i
		}
	}
	if best > 0 {
		leading := specs[best]
		copy(specs[1:best+1], specs[:best])
		specs[0] = leading
	}
}
