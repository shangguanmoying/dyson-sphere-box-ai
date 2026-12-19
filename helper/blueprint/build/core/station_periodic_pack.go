package build

// 文件职责：对多个闭合生产组件作有限轮廓排布，允许利用另一组件的无实体凹槽。

import (
	"context"
	"math"
	"sort"
)

type periodicPackFrame struct {
	min, max vector
	rows     []uint64
	towers   []*placed
	centers  []vector
}

type periodicPackOffset struct{ x, y, turns int }

type periodicPackState struct {
	offsets  []periodicPackOffset
	min, max vector
	cost     float64
}

// periodicPackingFrames 使用原版静态盒、臂和带轮廓建立保守整数占位。
func (b *builder) periodicPackingFrames(ctx context.Context, unit denseSpatialUnit) ([4]periodicPackFrame, error) {
	var result [4]periodicPackFrame
	// 保存塔实体类型和每个旋转角对应的独立位置快照。
	defer rotatePlacedQuarter(unit.entities, 1)
	for turn := range 4 {
		if turn > 0 {
			rotatePlacedQuarter(unit.entities, 1)
		}
		lo, hi := bounds(unit.entities)
		frame := periodicPackFrame{min: lo, max: hi}
		for _, p := range unit.entities {
			if surfaceIsStation(p.record.ItemID) {
				frame.towers = append(frame.towers, p)
				frame.centers = append(frame.centers, p.a)
			}
		}
		contour, err := b.denseSpatialContour(ctx, unit, turn)
		if err != nil {
			rotatePlacedQuarter(unit.entities, 3-turn)
			return result, err
		}
		boxes := make([][4]int, 0, len(contour.shapes))
		ax, ay, ex, ey := math.MaxInt, math.MaxInt, math.MinInt, math.MinInt
		for _, shape := range contour.shapes {
			x, y := int(math.Floor(shape.low[0]/planarGridLength+.5)), int(math.Floor(shape.low[2]/planarGridLength+.5))
			u, v := int(math.Floor(shape.high[0]/planarGridLength+.5)), int(math.Floor(shape.high[2]/planarGridLength+.5))
			ax, ay, ex, ey = min(x, ax), min(y, ay), max(u, ex), max(v, ey)
			boxes = append(boxes, [4]int{x, y, u, v})
		}
		if ax > ex || ex-ax >= 64 || ey-ay >= 64 {
			rotatePlacedQuarter(unit.entities, 3-turn)
			return result, periodicUnsupported("组件轮廓超出整数靠拢尺寸")
		}
		frame.rows = make([]uint64, ey-ay+1)
		for _, box := range boxes {
			for y := box[1]; y <= box[3]; y++ {
				for x := box[0]; x <= box[2]; x++ {
					frame.rows[y-ay] |= 1 << uint(x-ax)
				}
			}
		}
		frame.min.x, frame.min.y = float64(ax), float64(ay)
		frame.max.x, frame.max.y = float64(ex), float64(ey)
		result[turn] = frame
	}
	return result, nil
}

func periodicPackingOverlap(a, c periodicPackFrame, adx, ady, cdx, cdy int, grid float64) bool {
	for i, center := range a.centers {
		for j, other := range c.centers {
			dx, dy := center.x-other.x+float64(adx-cdx), center.y-other.y+float64(ady-cdy)
			needed := math.Sqrt(float64(surfaceStationDistanceLimit(a.towers[i].record.ItemID, c.towers[j].record.ItemID)))/grid + .35
			if dx*dx+dy*dy < needed*needed {
				return true
			}
		}
	}
	x := int(a.min.x-c.min.x) + adx - cdx
	y := int(a.min.y-c.min.y) + ady - cdy
	if x >= 64 || x <= -64 {
		return false
	}
	for row := max(0, y); row < min(y+len(a.rows), len(c.rows)); row++ {
		mask := a.rows[row-y]
		if x >= 0 {
			mask <<= uint(x)
		} else {
			mask >>= uint(-x)
		}
		if mask&c.rows[row] != 0 {
			return true
		}
	}
	return false
}

// packJoinedPeriodicUnits 先用整数轮廓和实际塔最小间距筛位置，最终提交前执行公共几何。
func (b *builder) packJoinedPeriodicUnits(ctx context.Context, units []denseSpatialUnit, baseHeight float64) error {
	if len(units) < 2 || len(units) > 6 {
		return b.packProductionStations(ctx, units, baseHeight)
	}
	ordered := append([]denseSpatialUnit(nil), units...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return periodicEnvelope(ordered[i].entities) > periodicEnvelope(ordered[j].entities)
	})
	frames := make([][4]periodicPackFrame, len(ordered))
	for i, unit := range ordered {
		frame, err := b.periodicPackingFrames(ctx, unit)
		if err != nil {
			return b.packProductionStations(ctx, units, baseHeight)
		}
		frames[i] = frame
	}
	grid := stationFieldGridMetres(ctx)
	height := denseLatitudeHeightLimit(ctx, max(36, baseHeight))
	seed := frames[0][0]
	beam := []periodicPackState{{offsets: []periodicPackOffset{{}}, min: seed.min, max: seed.max}}
	keep := 5
	seam, _ := ctx.Value(periodicSeamPackingKey{}).(periodicSeamPacking)
	if seam.accept != nil {
		keep = 12
	}
	for i := 1; i < len(frames); i++ {
		var next []periodicPackState
		for _, state := range beam {
			for turns, a := range frames[i] {
				for y := int(state.min.y-a.max.y) - 4; y <= int(state.max.y-a.min.y)+4; y++ {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					loY, hiY := min(state.min.y, a.min.y+float64(y)), max(state.max.y, a.max.y+float64(y))
					h := hiY - loY + 1
					if h > height {
						continue
					}
					for x := int(state.min.x-a.max.x) - 14; x <= int(state.max.x-a.min.x)+14; x++ {
						loX, hiX := min(state.min.x, a.min.x+float64(x)), max(state.max.x, a.max.x+float64(x))
						w := hiX - loX + 1
						cost := layoutShapeCost(b.policy.shape.PreferredAspect, w*h, max(w, h)/min(w, h))
						if len(next) == keep && cost >= next[len(next)-1].cost {
							continue
						}
						blocked := false
						for j, p := range state.offsets {
							if periodicPackingOverlap(a, frames[j][p.turns], x, y, p.x, p.y, grid) {
								blocked = true
								break
							}
						}
						if blocked {
							continue
						}
						choice := periodicPackState{offsets: append(append([]periodicPackOffset(nil), state.offsets...), periodicPackOffset{x, y, turns}), min: vector{x: loX, y: loY}, max: vector{x: hiX, y: hiY}, cost: cost}
						at := sort.Search(len(next), func(j int) bool { return next[j].cost > choice.cost })
						next = append(next, periodicPackState{})
						copy(next[at+1:], next[at:])
						next[at] = choice
						if len(next) > keep {
							next = next[:keep]
						}
					}
				}
			}
		}
		if len(next) == 0 {
			return b.packProductionStations(ctx, units, baseHeight)
		}
		beam = next
	}
	for _, state := range beam {
		for i, p := range state.offsets {
			rotatePlacedQuarter(ordered[i].entities, p.turns)
			shift(ordered[i].entities, float64(p.x), float64(p.y), 0)
		}
		records, _, _, err := b.records()
		if err == nil {
			err = checkPeriodicPlanar(ctx, records)
		}
		if err == nil {
			err = newPlanarRuleEncoding().validateSurfaceStationSpacing(ctx, records)
		}
		if err == nil && (seam.accept == nil || seam.accept()) {
			return nil
		}
		for i, p := range state.offsets {
			shift(ordered[i].entities, -float64(p.x), -float64(p.y), 0)
			rotatePlacedQuarter(ordered[i].entities, -p.turns)
		}
	}
	return b.packProductionStations(ctx, units, baseHeight)
}
