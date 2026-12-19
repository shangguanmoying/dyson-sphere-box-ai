package build

// 文件职责：根据原生窗口识别直连排向候选，并将窗口高度独立于基础排序和跨度配对。
// 使用：直连候选枚举；边界：只追加有限基础种子，原布局仍保留，所有候选经过共同物理规则。

import "context"

// connectedPolarWindow 职责：识别需要真实极区窗口适配的密铺直连候选。
// 使用：直连封闭短行朝向搜索；边界：严格矩形、单带和其它模式仍沿用各自策略。
func connectedPolarWindow(input *PreparedInput) bool {
	req := input.request
	if req.Mode != 1 || req.Density != densityDense || input.geometry.Strategy != "native-window" || req.SurfaceLayout == nil {
		return false
	}
	selection, ok := densityLatitudeSelectionFor(req.SurfaceLayout.LatitudeZone)
	return ok && selection.tier == 5
}

// connectedMonitoredShortRowWindow 职责：识别可尝试竖置的原生密铺单产线；使用：添加同纬带形状候选。
// 边界：实际分行须只含一个单元，旋转资格和正式几何规则继续由通用装配检查。
func connectedMonitoredShortRowWindow(input *PreparedInput) bool {
	req := input.request
	return req.Mode == 1 && req.Density == densityDense && req.Setting.EnableFlowMonitor &&
		len(req.productions) == 1 && input.geometry.Strategy == "native-window" && req.SurfaceLayout != nil
}

// addConnectedMonitoredTurn 职责：在同一短行的原规格之后追加竖置策略；使用：监测原生直连候选枚举。
// 边界：分行探针不认证几何，每个跨度最多探测一次，保留原始首个布局及候选相对顺序。
func addConnectedMonitoredTurn(ctx context.Context, input *PreparedInput, planned []ConnectedCandidateSpec) []ConnectedCandidateSpec {
	probed := make(map[float64]bool)
	for i, spec := range planned {
		if ctx.Err() != nil {
			break
		}
		if probed[spec.DenseSpan] || spec.Street || spec.Refine || spec.CapacityFill || spec.ProducerSplits || spec.TranslateCompact || spec.BentRows {
			continue
		}
		probed[spec.DenseSpan] = true
		rows, err := connectedExecutionRows(ctx, input, spec.DenseSpan, false)
		if err == nil && rows.rowCount == 1 {
			spec.TurnNativeRows = true
			withTurn := append([]ConnectedCandidateSpec{}, planned[:i+1]...)
			return append(append(withTurn, spec), planned[i+1:]...)
		}
	}
	return planned
}

// connectedSurfaceHeightSeeds 职责：给每个已有基础策略增加同一真实窗口高度的起始排布。
// 使用：完整派生之后、规范化和实际分行去重之前；边界：不派生街道、分流、微调或折行，不改输入、选区和执行预算。
func connectedSurfaceHeightSeeds(ctx context.Context, input *PreparedInput, planned []ConnectedCandidateSpec) []ConnectedCandidateSpec {
	req, surface := input.request, input.geometry
	if req.Mode != 1 || req.Density != densityDense || req.Plan.MachineCount < req.search.LargeLayoutThreshold || surface.Strategy != "native-window" || surface.LocalRectangleAspect <= 0 || surface.ExtentRows < 6 {
		return planned
	}
	height := denseLatitudeHeightLimit(ctx, float64(surface.ExtentRows))
	seen := make(map[ConnectedCandidateSpec]bool)
	seeds := make([]ConnectedCandidateSpec, 0, len(planned))
	for _, spec := range planned {
		if spec.Street || spec.Refine || spec.CapacityFill || spec.ProducerSplits || spec.BentRows || spec.TranslateCompact || spec.PairedOutputs {
			continue
		}
		spec.Limit = height
		spec = normalizeConnectedCandidate(req, spec)
		if !seen[spec] {
			seen[spec] = true
			seeds = append(seeds, spec)
		}
	}
	// 同工作量优先真实窗口种子；旧候选仍按原相对次序进入同一个去重/排序入口。
	return append(seeds, planned...)
}
