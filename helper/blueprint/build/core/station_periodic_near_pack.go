package build

import (
	"context"
	"math"
	"slices"
)

type periodicNearPort struct {
	item             int
	output           bool
	point, direction vector
}

type periodicNearFrame struct {
	periodicPackFrame
	ports []periodicNearPort
}

type periodicNearUnit struct {
	unit   denseSpatialUnit
	frames [4]periodicNearFrame
}

type periodicNearPlacement struct {
	offsets    []periodicPackOffset
	low, high  vector
	lead, cost float64
}

// packPeriodicNearPorts 对真实独立子厂尝试转向和平移，先比较同料轨端的正向间距，再跑实际路由。
func (b *builder) packPeriodicNearPorts(ctx context.Context, modules []periodicSeamModule, tower *placed, items []stationItem, baseHeight float64, mode periodicNearPlan, accept func() bool) error {
	var units []periodicNearUnit
	for _, module := range modules {
		unit := denseSpatialUnit{entities: module.entities}
		frames, err := b.periodicPackingFrames(ctx, unit)
		if err != nil {
			return err
		}
		entry := periodicNearUnit{unit: unit}
		for turns, frame := range frames {
			view := periodicNearFrame{periodicPackFrame: frame}
			for _, rail := range module.rails {
				if len(rail.belts) < 2 {
					continue
				}
				a, c := rail.belts[0].a, rail.belts[1].a
				if rail.output {
					a, c = rail.belts[len(rail.belts)-1].a, rail.belts[len(rail.belts)-2].a
				}
				dir := vector{a.x - c.x, a.y - c.y, 0}
				view.ports = append(view.ports, periodicNearPort{rail.item, rail.output, denseRotateVector(a, turns), denseRotateVector(dir, turns)})
			}
			entry.frames[turns] = view
		}
		units = append(units, entry)
	}
	if len(units) < 2 || len(units) > 8 {
		return periodicUnsupported("贴合布局组件数超出预算")
	}
	slices.SortStableFunc(units[1:], func(a, c periodicNearUnit) int {
		return int(periodicEnvelope(c.unit.entities) - periodicEnvelope(a.unit.entities))
	})
	towerUnit := denseSpatialUnit{entities: []*placed{tower}}
	towerFrames, err := b.periodicPackingFrames(ctx, towerUnit)
	if err != nil {
		return err
	}
	entry := periodicNearUnit{unit: towerUnit}
	for turn, f := range towerFrames {
		view := periodicNearFrame{periodicPackFrame: f}
		for _, item := range items {
			view.ports = append(view.ports, periodicNearPort{item.id, !item.provide, vector{}, vector{}})
		}
		entry.frames[turn] = view
	}
	units = append(units, entry)
	height := denseLatitudeHeightLimit(ctx, max(33, baseHeight))
	grid := stationFieldGridMetres(ctx)
	initial := units[0].frames[0]
	beam := []periodicNearPlacement{{offsets: []periodicPackOffset{{}}, low: initial.min, high: initial.max}}
	const width = 28
	for i := 1; i < len(units); i++ {
		var next []periodicNearPlacement
		for _, state := range beam {
			for turns, frame := range units[i].frames {
				if i == len(units)-1 && turns > 0 {
					break
				}
				for y := int(state.low.y-frame.max.y) - 1; y <= int(state.high.y-frame.min.y)+2; y++ {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					lowY, highY := min(state.low.y, frame.min.y+float64(y)), max(state.high.y, frame.max.y+float64(y))
					if highY-lowY+1 > height {
						continue
					}
					for x := int(state.low.x-frame.max.x) - 2; x <= int(state.high.x-frame.min.x)+2; x++ {
						lowX, highX := min(state.low.x, frame.min.x+float64(x)), max(state.high.x, frame.max.x+float64(x))
						area := (highX - lowX + 1) * (highY - lowY + 1)
						if len(next) == width && area+mode.rank*state.lead >= next[width-1].cost {
							continue
						}
						ok := true
						for j, local := range state.offsets {
							if periodicPackingOverlap(frame.periodicPackFrame, units[j].frames[local.turns].periodicPackFrame, x, y, local.x, local.y, grid) {
								ok = false
								break
							}
						}
						if !ok {
							continue
						}
						offset := periodicPackOffset{x, y, turns}
						lead := state.lead + periodicNearLead(frame.ports, offset, units, state.offsets)
						cost := area + mode.rank*lead
						if len(next) == width && cost >= next[width-1].cost {
							continue
						}
						candidate := periodicNearPlacement{offsets: append(slices.Clone(state.offsets), offset), low: vector{x: lowX, y: lowY}, high: vector{x: highX, y: highY}, lead: lead, cost: cost}
						at, _ := slices.BinarySearchFunc(next, cost, func(a periodicNearPlacement, c float64) int {
							if a.cost < c {
								return -1
							}
							if a.cost > c {
								return 1
							}
							return 0
						})
						// 保留每一类末组件朝向的一个局部解，避免平移一格的同型占满束宽。
						duplicate := false
						for j := range next {
							last := next[j].offsets[len(next[j].offsets)-1]
							if last.turns == turns && absInt(last.x-x) <= 1 && absInt(last.y-y) <= 1 {
								if next[j].cost <= cost {
									duplicate = true
									break
								}
								next = slices.Delete(next, j, j+1)
								if j < at {
									at--
								}
								break
							}
						}
						if duplicate {
							continue
						}
						next = slices.Insert(next, at, candidate)
						if len(next) > width {
							next = next[:width]
						}
					}
				}
			}
		}
		if len(next) == 0 {
			return periodicUnsupported("实际接口无法在许可矩形同区摆放")
		}
		beam = next
	}
	for _, candidate := range beam {
		for i, offset := range candidate.offsets {
			rotatePlacedQuarter(units[i].unit.entities, offset.turns)
			shift(units[i].unit.entities, float64(offset.x), float64(offset.y), 0)
		}
		records, _, _, err := b.records()
		if err == nil {
			err = checkPeriodicPlanar(ctx, records)
		}
		if err == nil && accept() {
			return nil
		}
		for i, offset := range candidate.offsets {
			shift(units[i].unit.entities, -float64(offset.x), -float64(offset.y), 0)
			rotatePlacedQuarter(units[i].unit.entities, -offset.turns)
		}
	}
	return nil
}

func periodicNearLead(ports []periodicNearPort, offset periodicPackOffset, units []periodicNearUnit, previous []periodicPackOffset) float64 {
	sum := 0.
	for _, a := range ports {
		best := math.Inf(1)
		for i, o := range previous {
			for _, c := range units[i].frames[o.turns].ports {
				if a.item != c.item || a.output == c.output {
					continue
				}
				dx := c.point.x + float64(o.x) - a.point.x - float64(offset.x)
				dy := c.point.y + float64(o.y) - a.point.y - float64(offset.y)
				length := math.Hypot(dx, dy)
				awayA := max(0, -(a.direction.x*dx + a.direction.y*dy))
				awayC := max(0, c.direction.x*dx+c.direction.y*dy)
				best = min(best, length+1.2*(awayA+awayC)/max(1, length))
			}
		}
		if !math.IsInf(best, 1) {
			sum += best
		}
	}
	return sum
}
