package build

// 文件职责：用原生编码拒绝时的真实监测器占地识别可修复的模式 1 边界候选。
// 使用：只为已证实的实体越界追加一次独立摆位；边界：不更改原生编码和碰撞验收。

// mode1MonitorBoundaryOverflow 职责：携带被真实监测器占地侵入的一侧；使用：独立重建同一候选；边界：沿用原编码错误和状态码。
type mode1MonitorBoundaryOverflow struct {
	cause error
	north bool
}

// Error 返回完整的原生编码错误。
func (e *mode1MonitorBoundaryOverflow) Error() string { return e.cause.Error() }

// Unwrap 保留原生编码错误链，供正常工作流分类。
func (e *mode1MonitorBoundaryOverflow) Unwrap() error { return e.cause }

// mode1MonitorBoundaryRetryKey 职责：将实体越界证据传至独占的重试装配；使用：边界槽分配；边界：原始候选不设置此值。
type mode1MonitorBoundaryRetryKey struct{}

// markMode1MonitorBoundaryOverflow 职责：确认南侧编码拒绝确实只由边界监测器占地引起；使用：编码后坐标。
// 边界：中心在框架内且其它实体未越界才允许候选重排，镜像时映射为原布局的北侧。
func (b *builder) markMode1MonitorBoundaryOverflow(cause error, mirrored bool) error {
	if b.policy == nil || b.policy.mode != 1 || b.denseBoundary == nil {
		return cause
	}
	witness := false
	for _, entity := range b.all {
		low, _ := placedFootprint(entity)
		if entity.a.y+low.y >= 0 && entity.a.y >= 0 && entity.b.y >= 0 {
			continue
		}
		if entity.owner >= 0 || entity.record.ItemID != 2030 || entity.flowMonitorHost == nil ||
			entity.a.y < 0 || entity.b.y < 0 {
			return cause
		}
		witness = true
	}
	if witness {
		return &mode1MonitorBoundaryOverflow{cause: cause, north: mirrored}
	}
	return cause
}
