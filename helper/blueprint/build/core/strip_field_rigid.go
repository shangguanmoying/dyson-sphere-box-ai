package build

import (
	"context"
	"math"
	"sort"
)

// packTighterStripField 枚举短轴四分之一格接缝和相邻组转向，保留完整地面证据。
// 仅当矩形比调用方的上界小才提交，供电和球面验证由候选出口复核。
func (b *builder) packTighterStripField(ctx context.Context, group *builder, count, ceilingArea int) (bool, error) {
	if group == nil || count < 2 || len(group.all) == 0 || len(b.all) != 0 || ceilingArea <= 0 {
		return false, nil
	}
	low, high := bounds(group.all)
	width, height := high.x-low.x, high.y-low.y
	vertical := width >= height
	span := min(width, height)
	type option struct {
		pitch, offset float64
		alternating   bool
		area          int
	}
	var options []option
	for step := int(math.Ceil(.78 * span * 4)); float64(step) < span*4; step++ {
		pitch := float64(step) / 4
		for _, offset := range []float64{0, .5, -.5, 1, -1, 2, -2} {
			a := int(math.Ceil(max(width, height)+math.Abs(offset))) + 1
			c := int(math.Ceil(span+float64(count-1)*pitch)) + 1
			area := a * c
			if area >= ceilingArea {
				continue
			}
			options = append(options, option{pitch, offset, false, area}, option{pitch, offset, true, area})
		}
	}
	sort.SliceStable(options, func(i, j int) bool { return options[i].area < options[j].area })
	local, err := newBuilder(b.setting)
	if err != nil {
		return false, err
	}
	for _, candidate := range options {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		poses := make([]stripFieldGroupPose, count)
		for i := range poses {
			s, t := float64(i%2)*candidate.offset, float64(i)*candidate.pitch
			if !vertical {
				s, t = t, s
			}
			turn := 0
			if candidate.alternating {
				turn = 2 * (i % 2)
			}
			poses[i] = stripFieldGroupPose{group: group, x: s, y: t, turn: turn}
		}
		// 相邻组是必要条件。每种方向的下一道接缝也先于整场检查。
		if err := local.placeStripFieldGroups(ctx, poses[:2]); err != nil {
			continue
		}
		local.all, local.machineLines, local.stationLinks = nil, nil, nil
		if count > 2 && (candidate.offset != 0 || candidate.alternating) {
			if err := local.placeStripFieldGroups(ctx, poses[1:3]); err != nil {
				continue
			}
			local.all, local.machineLines, local.stationLinks = nil, nil, nil
		}
		if err := b.placeStripFieldGroups(ctx, poses); err == nil {
			return true, nil
		}
	}
	return false, ctx.Err()
}
