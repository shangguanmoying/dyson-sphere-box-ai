package build

// 文件职责：将极区整厂靠赤道一侧的外缘单元移入已有排布，再按原生球面净空和运输规则验收。
// 使用：跨越多个原生纬环的已验收工厂精修；边界：保留极侧锚点和所有跨单元连接。

import (
	"context"
	"math"
	"slices"
	"sort"
)

// polarInsetPose 保存刚体新原点、纬度引起的经向缩放以及可行位置的排序代价。
type polarInsetPose struct{ x, y, ratio, score float64 }

// insetPolarUnits 将较细经向分格上的外缘收进原有工厂，失败时恢复所有参与试摆的单元。
// 逻辑流：固定极侧及跨块连接 => 外缘整块就近试摆 => 净空通过后重新采样带段 => 全图布线和终检择优。
func (b *builder) insetPolarUnits(ctx context.Context, units []denseSpatialUnit) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if b.polarFrame == nil || len(units) < 2 {
		return nil
	}
	_, pinned := b.exchangeUnitMembership(units)
	low, high := bounds(b.all)
	equatorToNorth := b.polarFrame.start < 0
	yMin, yMax := low.y, high.y
	// 把约五分之一的纬向外缘作为一次有界的紧排尝试，不改变获准的原生纬带。
	inset := (high.y - low.y) * .20
	if equatorToNorth {
		yMax -= inset
	} else {
		yMin += inset
	}
	fixed := make([]denseSpatialUnit, 0, len(units))
	var movable []denseSpatialUnit
	original := make(map[*placed]placed)
	for i, unit := range units {
		bottom, top := bounds(unit.entities)
		atPolarEdge := equatorToNorth && bottom.y < low.y+.001 || !equatorToNorth && top.y > high.y-.001
		if pinned[i] || atPolarEdge || bottom.y >= yMin && top.y <= yMax {
			fixed = append(fixed, unit)
			continue
		}
		movable = append(movable, unit)
		for _, entity := range unit.entities {
			original[entity] = *entity
		}
	}
	if len(movable) == 0 {
		return nil
	}
	size := func(unit denseSpatialUnit) float64 {
		a, z := bounds(unit.entities)
		return (z.x - a.x) * (z.y - a.y)
	}
	sort.SliceStable(movable, func(i, j int) bool { return size(movable[i]) > size(movable[j]) })
	for _, unit := range movable {
		set := append(fixed, unit)
		if !b.tryPolarInset(ctx, unit, fixed, set, original, low.x, high.x, yMin, yMax) {
			for entity, pose := range original {
				*entity = pose
			}
			return ctx.Err()
		}
		fixed = set
	}
	return b.resamplePolarLocalBelts(ctx, units)
}

// tryPolarInset 从原位重建每种姿态，用现有单元球面装箱器核对净空。完整分拣器和供剂校正仍由原生布线阶段执行。
func (b *builder) tryPolarInset(ctx context.Context, unit denseSpatialUnit, fixed, trial []denseSpatialUnit, original map[*placed]placed, west, east, south, north float64) bool {
	grid := nativeBackfillGrid{width: int(math.Ceil(east)) + 1, height: b.polarFrame.height}
	grid.counts = make([]int, (grid.width+2)*(grid.height+2))
	settled := map[*placed]bool{}
	for _, group := range fixed {
		for _, entity := range group.entities {
			grid.add(entity)
			settled[entity] = true
		}
	}
	grid.integrate()
	scale := 0.
	for _, p := range unit.entities {
		if p.nativeUnitScale > 0 {
			scale = p.nativeUnitScale
		}
	}
	if !finitePositive(scale) {
		return false
	}
	low, high := bounds(unit.entities)
	wires := b.denseSpatialUnitWires(unit, settled)
	for _, p := range b.polarFrame.insetPoses(ctx, unit, grid, low, high, west, south, north, scale, wires) {
		if ctx.Err() != nil {
			return false
		}
		for _, entity := range unit.entities {
			base := original[entity]
			*entity = base
			entity.a.x = p.x + (base.a.x-low.x)*p.ratio
			entity.b.x = p.x + (base.b.x-low.x)*p.ratio
			entity.a.y = p.y + base.a.y - low.y
			entity.b.y = p.y + base.b.y - low.y
			entity.densityCargo.relative.x *= p.ratio
			entity.nativeUnitScale *= p.ratio
		}
		if _, err := b.packPolarUnitGeometry(ctx, trial, false, true); err == nil {
			return true
		}
	}
	return false
}

// insetPoses 先按投影占用及实际待接端口距离选择位置，再交给球面几何验证。
// 边界：每纬行保留四个分离的位置，避免同一个障碍遮掉该纬度的全部候选。
func (frame densePolarFrame) insetPoses(ctx context.Context, unit denseSpatialUnit, grid nativeBackfillGrid, low, high vector, west, south, north, oldScale float64, wires []denseSpatialWire) []polarInsetPose {
	var choices []polarInsetPose
	height := int(math.Ceil(high.y-low.y)) + 1
	lastRow := min(grid.height-height, int(math.Floor(north-(high.y-low.y))))
	for y := max(0, int(math.Ceil(south))); y <= lastRow; y++ {
		if ctx.Err() != nil {
			return nil
		}
		targetLo, targetHi := low, high
		targetLo.y, targetHi.y = float64(y), float64(y)+high.y-low.y
		ratio := frame.unitScale(unit, targetLo, targetHi) / oldScale
		width := int(math.Ceil((high.x-low.x)*ratio)) + 1
		var row []polarInsetPose
		for x := max(0, int(math.Floor(west))); x+width <= grid.width; x++ {
			overlap := float64(grid.occupied(x, y, width, height)) / float64(width*height)
			if overlap > .4 {
				continue
			}
			var distance, weights float64
			for _, wire := range wires {
				weight := max(1., wire.weight)
				dx := float64(x) + (wire.moving.a.x-low.x)*ratio - wire.fixed.a.x
				dy := float64(y) + wire.moving.a.y - low.y - wire.fixed.a.y
				distance += weight * (math.Abs(dx)/(ratio*oldScale) + math.Abs(dy))
				weights += weight
			}
			score := overlap*60 + distance/max(1., weights) + .02*math.Abs(float64(x)-low.x)/oldScale
			row = append(row, polarInsetPose{float64(x), float64(y), ratio, score})
		}
		sort.SliceStable(row, func(i, j int) bool { return row[i].score < row[j].score })
		var picked []polarInsetPose
		for _, candidate := range row {
			if !slices.ContainsFunc(picked, func(p polarInsetPose) bool { return math.Abs(p.x-candidate.x) < 3 }) {
				picked = append(picked, candidate)
			}
			if len(picked) == 4 {
				break
			}
		}
		choices = append(choices, picked...)
	}
	sort.SliceStable(choices, func(i, j int) bool { return choices[i].score < choices[j].score })
	return choices
}
