package build

import (
	"context"
	"math"
)

// orientProductionInlets 为已落位的直连工厂选择进出料边。内部相对位置保持刚性，
// 只在纬圈高度容许的姿态中按真实输入/出货头到西边界的连接距离选向。
func (b *builder) orientProductionInlets(ctx context.Context, rows []*transportRow, heightLimit float64) {
	lo, hi := bounds(b.all)
	maxHeight := denseLatitudeHeightLimit(ctx, heightLimit)
	heads := make([]vector, 0, len(b.transportRoutes))
	for _, r := range b.transportRoutes {
		if r.from == nil && r.end != nil {
			heads = append(heads, r.end.a)
		}
		if r.to == nil && r.start != nil {
			heads = append(heads, r.start.a)
		}
	}
	if len(heads) == 0 {
		return
	}
	best, chosen := math.Inf(1), 0
	for turn := range 4 {
		a, c := denseRotateVector(lo, turn), denseRotateVector(hi, turn)
		h := math.Abs(a.y-c.y) + 1
		if turn > 0 && h > maxHeight {
			continue
		}
		left := math.Min(a.x, c.x)
		cost := 0.
		for _, p := range heads {
			cost += denseRotateVector(p, turn).x - left
		}
		if cost < best {
			best, chosen = cost, turn
		}
	}
	if chosen == 0 {
		return
	}
	rotatePlacedQuarter(b.all, chosen)
	minimum, _ := bounds(b.all)
	shift(b.all, -math.Floor(minimum.x), -math.Floor(minimum.y), 0)
	for _, r := range rows {
		r.quarterTurns = (r.quarterTurns + chosen) % 4
	}
}

// lineBoundaryPositions 为单个地面生产单元直接对接已有料带。所有原料口须沿同一边向东，
// 同级独立出货带向西；保留游戏中的真实交付末两节和供需标识。带臂、缓存或升层接头沿用全场边界规划。
func (b *builder) lineBoundaryPositions() ([]vector, bool) {
	if b.policy == nil || b.policy.mode != 1 || b.policy.density != densityStandard || b.policy.separateBelts ||
		b.directBoundaryUnits != nil || b.polarFrame != nil || b.setting.EnableFlowMonitor || b.setting.EnableIntermediateBuffer ||
		len(b.machineLines) != 1 || len(b.machineRecycles) != 0 {
		return nil, false
	}
	minimum, _ := bounds(b.all)
	x := math.Floor(minimum.x) - 1
	inputs := []vector{}
	outputs := []vector{}
	for _, route := range b.transportRoutes {
		if route.from == nil && route.to != nil {
			p := route.end
			if p == nil || p.output == nil || p.a.z != 0 || p.output.a.x <= p.a.x ||
				p.output.a.y != p.a.y || p.a.x-x > 4 {
				return nil, false
			}
			inputs = append(inputs, vector{x, p.a.y, 0})
		} else if route.from != nil && route.to == nil {
			p := route.start
			src := route.from.line.outputForItem(route.edge.ItemID)
			if p == nil || len(src) < 2 || p != src[0] || src[1].output != p || p.a.z != 0 ||
				src[1].a.x <= p.a.x || src[1].a.y != p.a.y || p.a.x-x < 2 || p.a.x-x > 5 {
				return nil, false
			}
			outputs = append(outputs, p.a)
		} else {
			return nil, false
		}
	}
	for _, output := range outputs {
		for _, input := range inputs {
			if math.Abs(input.y-output.y) < 1 {
				return nil, false
			}
		}
	}
	return inputs, len(inputs) > 0 && len(outputs) > 0
}

// lineBoundaryPitch 允许单元两条反向直带在相邻格进出；带段碰撞、接口朝向和末路货物仍逐项验证。
func (b *builder) lineBoundaryPitch() float64 {
	if b.policy != nil && b.policy.mode == 1 && b.policy.density == densityStandard && !b.policy.separateBelts &&
		len(b.machineLines) == 1 && !b.setting.EnableFlowMonitor && !b.setting.EnableIntermediateBuffer && b.polarFrame == nil {
		return 1
	}
	return 2
}
