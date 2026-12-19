package build

// 文件职责：以真实臂位和四组完整炉芯压缩普通铸造布局。
// 单件矿轨、喷涂、末端取料和尾端溢流沿用公共实体证明。

import (
	"context"
	"math"
)

const foundryTightTracks = 27

func isCompactFoundryTrackProfile(profile int) bool {
	return profile == foundryTightTracks || profile == foundryPairedDoseTracks || profile == foundrySparseTracks || profile == foundrySharedTaps
}

func foundryTrackProfile(ctx context.Context) int {
	if ctx == nil {
		return 0
	}
	profile, ok := ctx.Value(planarFoundryProfileKey{}).(int)
	if !ok {
		return 0
	}
	return profile + 1
}

// tightenFoundryTrackPitch moves each arm with its machine and keeps its real
// belt anchor. Unoccupied belt points follow the adjacent anchors.
func (b *builder) tightenFoundryTrackPitch(l *line, start int) error {
	if !b.foundrySingleFurnaceRow(l.info, l.recipe, len(l.machines)) ||
		len(l.inputs) != 1 || len(l.outputs) != 1 {
		return nil
	}
	reduction := .625
	if foundryTrackProfile(b.generationCtx) == foundrySharedTaps {
		reduction = .375
	}
	shifts := make(map[*placed]float64, len(l.machines))
	first := l.machines[0].a
	pitch := l.machines[1].a.x - first.x
	if usesFoundryPrototypePitch(b.generationCtx) {
		target, err := foundryPrototypePitch(l.machines[0])
		if err != nil {
			return err
		}
		target += float64(b.setting.extraSpace(l.info.MachineType))
		// 满载单排沿用既有窄排的最大缩距，保留用户设置的机间附加格。
		reduction = min(.625, max(0, pitch-target))
	}
	for i, machine := range l.machines {
		if math.Abs(machine.a.x-first.x-float64(i)*pitch) > 1e-6 || machine.a.y != first.y || machine.a.z != 0 || pitch < 3 {
			return quadrantError("窄炉排需要同节距的实物单排")
		}
		shifts[machine] = -float64(i) * reduction
	}

	anchors := make(map[*placed]float64, len(l.machines)*2)
	for _, arm := range b.all[start:] {
		if arm.record.ItemID < 2011 || arm.record.ItemID > 2014 {
			continue
		}
		delta, ok := shifts[arm.output]
		anchor := arm.input
		if !ok {
			delta, ok = shifts[arm.input]
			anchor = arm.output
		}
		if !ok || !isFoundryOverflowBelt(anchor) {
			return quadrantError("窄炉排缺少真实取放锚")
		}
		if prior, exists := anchors[anchor]; exists && prior != delta {
			return quadrantError("不同机位不能共用同一被移动的带锚")
		}
		anchors[anchor] = delta
		arm.a.x += delta
		arm.b.x += delta
	}
	for _, track := range [][]*placed{l.inputs[0], l.outputs[0]} {
		previous, offset := 0, 0.
		for i, node := range track {
			delta, exists := anchors[node]
			if !exists {
				continue
			}
			low, high := track[previous].a.x, node.a.x
			if i > previous && (high <= low || high+delta <= low+offset) {
				return quadrantError("窄炉排的实际带锚发生逆序")
			}
			for j := previous; j < i; j++ {
				point := track[j]
				part := (point.a.x - low) / (high - low)
				move := offset + (delta-offset)*part
				point.a.x += move
				point.b.x += move
			}
			previous, offset = i, delta
		}
		for _, node := range track[previous:] {
			node.a.x += offset
			node.b.x += offset
		}
	}
	for _, machine := range l.machines {
		machine.a.x += shifts[machine]
		machine.b.x += shifts[machine]
	}
	return nil
}

// compactFoundryTrackPairs moves only whole linked iron and steel modules.
func (b *builder) compactFoundryTrackPairs(ctx context.Context, plan *quadrantPlan, rows []*transportRow, units []denseSpatialUnit, limit float64) ([]denseSpatialUnit, error) {
	cells := plan.quadrantRows(rows)
	var pairs [quadrantCount]denseSpatialUnit
	blocks := make([]denseSpatialUnit, 0, len(units))
	for _, unit := range units {
		row := unit.row
		if row == nil || row.owner != plan.order[0] && row.owner != plan.order[1] {
			blocks = append(blocks, unit)
			continue
		}
		cell, ok := cells[row]
		if !ok {
			return nil, quadrantError("铁钢实体行没有实际分区")
		}
		pair := &pairs[cell]
		pair.entities = append(pair.entities, unit.entities...)
		pair.rows = append(pair.rows, row)
		pair.ports = append(pair.ports, unit.ports...)
	}
	for _, pair := range pairs {
		if len(pair.rows) != 2 {
			return nil, quadrantError("铁钢短接缺少完整刚体")
		}
		blocks = append(blocks, pair)
	}
	if err := b.compactDenseSpatialUnits(ctx, blocks, limit); err != nil {
		return nil, err
	}
	return blocks, nil
}
