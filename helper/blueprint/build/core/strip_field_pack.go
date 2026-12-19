package build

import (
	"context"
	"math"
)

// stripFieldGroupPose 是已闭合工艺组的实际场位。坐标以转向后的真实占地左下角为基准。
type stripFieldGroupPose struct {
	group *builder
	x, y  float64
	turn  int
}

// placeStripFieldGroups 以完整物流实体复制每组，允许空包络相交。
// 候选试排失败时保留调用方原状态，端口、产线和供电设施随各自闭合图移动。
func (b *builder) placeStripFieldGroups(ctx context.Context, poses []stripFieldGroupPose) error {
	if len(poses) == 0 {
		return stripFactoryError("整厂缺少闭合工艺组")
	}
	entities := len(b.all)
	lines, links := len(b.machineLines), len(b.stationLinks)
	commit := false
	defer func() {
		if !commit {
			clear(b.all[entities:])
			b.all = b.all[:entities]
			clear(b.machineLines[lines:])
			b.machineLines = b.machineLines[:lines]
			clear(b.stationLinks[links:])
			b.stationLinks = b.stationLinks[:links]
		}
	}()
	for _, pose := range poses {
		if err := ctx.Err(); err != nil {
			return err
		}
		if pose.group == nil || len(pose.group.all) == 0 || math.IsNaN(pose.x) || math.IsNaN(pose.y) ||
			math.IsInf(pose.x, 0) || math.IsInf(pose.y, 0) {
			return stripFactoryError("工艺组缺失或场位无效")
		}
		cloner := newFinalizationCloner()
		body := clonePlacedSlice(cloner, pose.group.all)
		rotatePlacedQuarter(body, pose.turn)
		lo, _ := bounds(body)
		shift(body, pose.x-lo.x, pose.y-lo.y, 0)
		b.all = append(b.all, body...)
		for _, l := range pose.group.machineLines {
			b.machineLines = append(b.machineLines, copyFinalizationPointer(cloner, l, cloner.buildLine))
		}
		for _, l := range pose.group.stationLinks {
			b.stationLinks = append(b.stationLinks, cloner.buildStationTransportLink(l))
		}
	}
	records, _, _, err := b.records()
	if err != nil {
		return err
	}
	if err = checkPeriodicPlanar(ctx, records); err != nil {
		return err
	}
	plane := newPlanarRuleEncoding()
	for _, rule := range []RuleKind{RuleReferences, RulePastedSlots, RuleStationSpacing, RuleSplitterClearance, RulePowerSpacing} {
		if _, err = executePlanetRule(ctx, rule, Request{}, plane, records); err != nil {
			return err
		}
	}
	commit = true
	return nil
}
