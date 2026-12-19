package build

import (
	"context"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/helper/blueprint/build/contract"
)

type refineryMallBlock struct {
	unit           denseSpatialUnit
	frames         [4]periodicPackFrame
	ports          [4][]refineryMallPort
	xShort, yShort bool
	tower          *placed
	exact          [4]*packingIndex
	shapes         [4]packingContour
}

type refineryMallPlacement struct {
	offsets   []periodicPackOffset
	low, high vector
	cost      float64
	wire      float64
}

type refineryMallPort struct {
	item  int
	input bool
	point vector
}

// packAndConnectRefineryMall 按实际轮廓和物料端点排位，联调真实双塔带路。
func (b *builder) packAndConnectRefineryMall(ctx context.Context, req Request, config contract.StationConfig, units []denseSpatialUnit, nets []*periodicNetwork, height float64) error {
	order := slices.Clone(units)
	sort.SliceStable(order, func(i, j int) bool { return periodicEnvelope(order[i].entities) > periodicEnvelope(order[j].entities) })
	blocks := make([]refineryMallBlock, len(order))
	for i, u := range order {
		frames, err := b.periodicPackingFrames(ctx, u)
		if err != nil {
			return err
		}
		block := refineryMallBlock{unit: u, frames: frames}
		for turns := range 4 {
			for _, port := range u.ports {
				block.ports[turns] = append(block.ports[turns], refineryMallPort{port.item, port.input, denseRotateVector(port.head.a, turns)})
			}
		}
		if err := b.refineryMallExactShapes(ctx, &block); err != nil {
			return err
		}
		for _, p := range u.entities {
			if p.record.ItemID < 2011 || p.record.ItemID > 2014 || p.output == nil || p.input == nil || p.output.record.RecipeID <= 0 || p.input.record.RecipeID <= 0 {
				continue
			}
			dx, dy := math.Abs(p.input.a.x-p.output.a.x), math.Abs(p.input.a.y-p.output.a.y)
			if dx >= 3 && dx < 3.5 && dy < .25 {
				block.xShort = true
			}
			if dy >= 3 && dy < 3.5 && dx < .25 {
				block.yShort = true
			}
		}
		blocks[i] = block
	}
	grid := stationFieldGridMetres(ctx)
	if grid < planarGridLength*.97 && blocks[0].xShort {
		blocks[0].xShort = false
	}
	external := refineryMallBoundaryGroups(nets, 0)
	if len(external[0]) == 0 || len(external[1]) == 0 {
		return mallUnsupported("要求两个实际外部库存组")
	}
	var towerBlocks []refineryMallBlock
	var towers [2]*placed
	for _, group := range external {
		stub := *b
		stub.all = nil
		tower := stub.createStation(vector{}, nil, config)
		unit := denseSpatialUnit{entities: stub.all}
		frames, err := b.periodicPackingFrames(ctx, unit)
		if err != nil {
			return err
		}
		block := refineryMallBlock{unit: unit, frames: frames, tower: tower}
		for i := range block.ports {
			for _, net := range group {
				block.ports[i] = append(block.ports[i], refineryMallPort{net.key.item, net.key.boundary > 0, vector{}})
			}
		}
		if err := b.refineryMallExactShapes(ctx, &block); err != nil {
			return err
		}
		towers[len(towerBlocks)] = tower
		towerBlocks = append(towerBlocks, block)
	}
	shapeHeights := []float64{height - 1, height + 1, height - 4}
	var best *builder
	bestCost := math.Inf(1)
	var last error
	for i, h := range shapeHeights {
		search := slices.Clone(blocks)
		if i == 0 {
			search = slices.Insert(search, min(2, len(search)), towerBlocks[0])
			search = slices.Insert(search, min(5, len(search)), towerBlocks[1])
		} else if i == 1 {
			search = append(search, towerBlocks...)
		}
		weight := .25
		placements, err := b.refineryMallPackings(ctx, search, int(math.Floor(denseLatitudeHeightLimit(ctx, h))), grid, weight, i < 2)
		if err != nil {
			last = err
			continue
		}
		for _, placement := range placements[:min(len(placements), 3)] {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			for j, offset := range placement.offsets {
				rotatePlacedQuarter(search[j].unit.entities, offset.turns)
				shift(search[j].unit.entities, float64(offset.x), float64(offset.y), 0)
			}
			lo, hi := bounds(b.all)
			work := *b
			var prefer *[2]vector
			if i < 2 {
				prefer = &[2]vector{towers[0].a, towers[1].a}
			}
			err = work.connectRefineryMallStations(ctx, req, config, nets, lo, hi, prefer)
			for j, offset := range placement.offsets {
				shift(search[j].unit.entities, -float64(offset.x), -float64(offset.y), 0)
				rotatePlacedQuarter(search[j].unit.entities, -offset.turns)
			}
			if err != nil {
				last = err
				continue
			}
			cost := periodicEnvelope(work.all) + 4*float64(len(work.all))
			if cost < bestCost {
				best, bestCost = &work, cost
			}
			if best != nil {
				break
			}
		}
		if best != nil {
			break
		}
	}
	if best == nil {
		if last != nil {
			return last
		}
		return mallUnsupported("矩形内没有合法的分组和塔口")
	}
	*b = *best
	return nil
}

func (b *builder) refineryMallExactShapes(ctx context.Context, block *refineryMallBlock) error {
	for turn := range 4 {
		shape, err := b.denseSpatialContour(ctx, block.unit, turn)
		if err != nil {
			rotatePlacedQuarter(block.unit.entities, -turn)
			return err
		}
		block.shapes[turn] = shape
		index := &packingIndex{}
		index.register(shape, 0, 0)
		block.exact[turn] = index
		rotatePlacedQuarter(block.unit.entities, 1)
	}
	return nil
}

func (b *builder) refineryMallPackings(ctx context.Context, blocks []refineryMallBlock, height int, grid, wireWeight float64, exact bool) ([]refineryMallPlacement, error) {
	const keep = 12
	beam := []refineryMallPlacement{{}}
	for i, block := range blocks {
		type pair struct{ other, turn, otherTurn, x, y int }
		clear := map[pair]bool{}
		var next []refineryMallPlacement
		for _, state := range beam {
			for turn, frame := range block.frames {
				if i == 0 && turn >= 2 {
					break
				}
				if block.tower != nil && turn > 0 {
					break
				}
				if grid < planarGridLength*.97 && (turn%2 == 0 && block.xShort || turn%2 == 1 && block.yShort) {
					continue
				}
				xs, ys := []int{0}, []int{0}
				for j, old := range state.offsets {
					r := blocks[j].frames[old.turns]
					x, y := float64(old.x), float64(old.y)
					for _, delta := range []float64{0, 1, 3} {
						xs = append(xs, int(x+r.max.x-frame.min.x+1-delta), int(x+r.min.x-frame.max.x-1+delta))
						ys = append(ys, int(y+r.max.y-frame.min.y+1-delta), int(y+r.min.y-frame.max.y-1+delta))
					}
					xs = append(xs, int(x+r.min.x-frame.min.x), int(x+r.max.x-frame.max.x))
					ys = append(ys, int(y+r.min.y-frame.min.y), int(y+r.max.y-frame.max.y))
				}
				slices.Sort(xs)
				slices.Sort(ys)
				xs, ys = slices.Compact(xs), slices.Compact(ys)
				for _, y := range ys {
					if ctx.Err() != nil {
						return nil, ctx.Err()
					}
					loY, hiY := frame.min.y+float64(y), frame.max.y+float64(y)
					if i > 0 {
						loY, hiY = min(loY, state.low.y), max(hiY, state.high.y)
					}
					h := hiY - loY + 1
					if int(h) > height {
						continue
					}
					for _, x := range xs {
						loX, hiX := frame.min.x+float64(x), frame.max.x+float64(x)
						if i > 0 {
							loX, hiX = min(loX, state.low.x), max(hiX, state.high.x)
						}
						w := hiX - loX + 1
						cost := w * h * max(1, max(w, h)/min(w, h)/1.5)
						if len(next) == keep && cost+wireWeight*state.wire >= next[len(next)-1].cost {
							continue
						}
						fits := true
						for j, other := range state.offsets {
							if periodicPackingOverlap(frame, blocks[j].frames[other.turns], x, y, other.x, other.y, grid) {
								if !exact || block.tower != nil && blocks[j].tower != nil {
									fits = false
									break
								}
								identity := pair{j, turn, other.turns, x - other.x, y - other.y}
								valid, known := clear[identity]
								if !known {
									valid = blocks[j].exact[other.turns].fits(ctx, block.shapes[turn], float64(identity.x), float64(identity.y))
									clear[identity] = valid
								}
								if !valid {
									fits = false
									break
								}
							}
						}
						if !fits {
							continue
						}
						offset := periodicPackOffset{x: x, y: y, turns: turn}
						wire := state.wire + refineryMallWirePair(blocks, state.offsets, offset, block.ports[turn])
						cost += wireWeight * wire
						if len(next) == keep && cost >= next[len(next)-1].cost {
							continue
						}
						candidate := refineryMallPlacement{offsets: append(slices.Clone(state.offsets), offset), low: vector{x: loX, y: loY}, high: vector{x: hiX, y: hiY}, cost: cost, wire: wire}
						at := sort.Search(len(next), func(j int) bool { return next[j].cost > cost })
						next = slices.Insert(next, at, candidate)
						if len(next) > keep {
							next = next[:keep]
						}
					}
				}
			}
		}
		if len(next) == 0 {
			return nil, mallUnsupported("实体块超出许可纬带排布")
		}
		beam = next
	}
	return beam, nil
}

func refineryMallWirePair(blocks []refineryMallBlock, previous []periodicPackOffset, moving periodicPackOffset, ports []refineryMallPort) float64 {
	total := 0.
	for _, a := range ports {
		dist := math.Inf(1)
		for j, offset := range previous {
			for _, c := range blocks[j].ports[offset.turns] {
				if a.item != c.item || a.input == c.input {
					continue
				}
				dx, dy := a.point.x-c.point.x+float64(moving.x-offset.x), a.point.y-c.point.y+float64(moving.y-offset.y)
				dist = min(dist, math.Abs(dx)+math.Abs(dy))
			}
		}
		if !math.IsInf(dist, 1) {
			total += dist
		}
	}
	return total
}
