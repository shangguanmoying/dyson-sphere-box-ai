package build

import (
	"context"
	"math"
)

// 文件职责：在有实际供需连接的普通功能单元之间缩短接线。以各姿态的真实外框建立格列高度，
// 同时比较新占地和已放置端口间的路线距离。只平移、旋转完整刚体，保留后续实际接线和球面终检。
type neighborPose struct {
	x, y, turn int
	placed     bool
}
type neighborFrame struct {
	low           vector
	width, height int
	towers        []vector
}
type neighborEdge struct {
	other       int
	own, remote [4]vector
	weight      float64
}
type neighborBlock struct {
	frames [4]neighborFrame
	edges  []neighborEdge
	solid  *[4]periodicPackFrame
}

func neighborPortFrames(block neighborBlock, point standardShelfSwapPoint) (ports [4]vector) {
	absolute := vector{x: block.frames[0].low.x + point.x, y: block.frames[0].low.y + point.y}
	for turn, frame := range block.frames {
		p := denseRotateVector(absolute, turn)
		ports[turn] = vector{x: p.x - frame.low.x, y: p.y - frame.low.y}
	}
	return
}

// placeNeighborUnits 在有限宽度候选中寻找完整落点；描绘期间保持原几何，只有获选的平移和旋转才提交。
func (b *builder) placeNeighborUnits(ctx context.Context, units []denseSpatialUnit, heightLimit float64) (bool, error) {
	root, _ := ctx.Value(densityPolarRootKey{}).(bool)
	if root || len(units) > 512 {
		return false, nil
	}
	measured := make([]standardShelfMeasuredUnit, len(units))
	for i, u := range units {
		lo, hi := bounds(u.entities)
		measured[i] = standardShelfMeasuredUnit{u, lo, hi}
	}
	links, err := standardShelfSwapEdges(ctx, measured, b.transportRoutingRoutes())
	if err != nil || len(links) == 0 {
		return false, err
	}
	blocks := make([]neighborBlock, len(units))
	area := 0.
	minWidth, minimumHeight := 1, 1
	for i, u := range units {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		for turn := range 4 {
			lo, hi := bounds(u.entities)
			frame := neighborFrame{low: vector{x: math.Floor(lo.x), y: math.Floor(lo.y)}, width: int(math.Ceil(hi.x)-math.Floor(lo.x)) + 1, height: int(math.Ceil(hi.y)-math.Floor(lo.y)) + 1}
			for _, p := range u.entities {
				if surfaceIsStation(p.record.ItemID) {
					frame.towers = append(frame.towers, vector{x: p.a.x - frame.low.x, y: p.a.y - frame.low.y})
				}
			}
			blocks[i].frames[turn] = frame
			rotatePlacedQuarter(u.entities, 1)
		}
		f := blocks[i].frames[0]
		minWidth = max(minWidth, min(f.width, f.height))
		minimumHeight = max(minimumHeight, min(f.width, f.height))
		area += float64((f.width + 1) * (f.height + 1))
	}
	for _, e := range links {
		i, j := e.from.unit, e.to.unit
		a, c := neighborPortFrames(blocks[i], e.from), neighborPortFrames(blocks[j], e.to)
		blocks[i].edges = append(blocks[i].edges, neighborEdge{j, a, c, 1 + e.weight})
		blocks[j].edges = append(blocks[j].edges, neighborEdge{i, c, a, 1 + e.weight})
	}
	limit := denseLatitudeHeightLimit(ctx, heightLimit)
	if math.IsInf(limit, 1) {
		limit = math.Ceil(math.Sqrt(area) * 1.4)
	}
	if limit < float64(minimumHeight) {
		return false, nil
	}
	minWidth = max(minWidth, int(math.Ceil(area/limit)))
	var towerGap float64
	if b.policy.station != nil {
		id := int16(b.policy.station.Config.StationID)
		towerGap = math.Sqrt(float64(surfaceStationDistanceLimit(id, id)))/stationFieldGridMetres(ctx) + 1
	}
	var winner []neighborPose
	best := math.Inf(1)
	if b.policy.contourPacking {
		for i, u := range units {
			frames, err := b.periodicPackingFrames(ctx, u)
			if err != nil {
				if ctx.Err() != nil {
					return false, ctx.Err()
				}
				continue
			}
			blocks[i].solid = &frames
		}
		poses, cost, err := b.packSmallUnits(ctx, blocks, int(limit), towerGap)
		if err != nil {
			return false, err
		}
		if poses != nil {
			winner, best = poses, cost
		}
	}
	seenWidths := map[int]bool{}
	for _, factor := range []float64{.9, 1.05, 1.25, 1.5, 1.8} {
		if b.policy.contourPacking {
			break
		}
		width := max(minWidth, int(math.Ceil(math.Sqrt(area)*factor)))
		if width > 2048 || seenWidths[width] {
			continue
		}
		seenWidths[width] = true
		poses, cost, err := b.neighborShelf(ctx, blocks, width, int(limit), towerGap)
		if err != nil {
			return false, err
		}
		if poses != nil && cost < best {
			winner, best = poses, cost
		}
	}
	if winner == nil {
		return false, nil
	}
	for i, p := range winner {
		unit := units[i]
		frame := blocks[i].frames[p.turn]
		rotatePlacedQuarter(unit.entities, p.turn)
		shift(unit.entities, float64(p.x)-frame.low.x, float64(p.y)-frame.low.y, 0)
		for _, r := range unit.transportRows() {
			r.quarterTurns = (r.quarterTurns + p.turn) % 4
		}
	}
	return true, nil
}

// neighborShelf 始终先放连到已放区最多的单元。从外框变化处和现有端口对齐处试探落点，
// 同分使用先遇到的位置。每条边在其第二端落位时只记一次。
func (b *builder) neighborShelf(ctx context.Context, blocks []neighborBlock, width, limit int, towerGap float64) ([]neighborPose, float64, error) {
	heights := make([]int, width)
	poses := make([]neighborPose, len(blocks))
	adjacent := make([]float64, len(blocks))
	towers := []vector{}
	usedW, usedH, totalWire := 0, 0, 0.
	for range blocks {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		index := -1
		size := 0
		for i, block := range blocks {
			if poses[i].placed {
				continue
			}
			f := block.frames[0]
			a := f.width * f.height
			if index < 0 || adjacent[i] > adjacent[index] || adjacent[i] == adjacent[index] && a > size {
				index, size = i, a
			}
		}
		block := blocks[index]
		best, bestWire := math.Inf(1), 0.
		chosen := neighborPose{}
		for turn, frame := range block.frames {
			maxX := width - frame.width
			if maxX < 0 || frame.height > limit {
				continue
			}
			align := map[int]bool{0: true, maxX: true}
			for _, e := range block.edges {
				if p := poses[e.other]; p.placed {
					align[int(math.Round(float64(p.x)+e.remote[p.turn].x-e.own[turn].x))] = true
				}
			}
			for x := 0; x <= maxX; x++ {
				if x > 0 && x < maxX && !align[x] && heights[x] == heights[x-1] && heights[x+frame.width-1] == heights[x+frame.width] {
					continue
				}
				y := 0
				for _, h := range heights[x : x+frame.width] {
					y = max(y, h)
				}
				// 相邻塔即使分属不同模块仍须达到设备的物理净距。
				minY, blocked := y, false
				for _, t := range frame.towers {
					for _, old := range towers {
						dx := float64(x) + t.x - old.x
						if math.Abs(dx) >= towerGap {
							continue
						}
						above := math.Sqrt(towerGap*towerGap - dx*dx)
						if math.Abs(float64(y)+t.y-old.y) < above {
							blocked = true
						}
						minY = max(minY, int(math.Ceil(old.y+above-t.y)))
					}
				}
				if blocked {
					y = minY
				}
				h, w := max(usedH, y+frame.height), max(usedW, x+frame.width)
				if h > limit {
					continue
				}
				wire := 0.
				for _, e := range block.edges {
					p := poses[e.other]
					if !p.placed {
						continue
					}
					a, c := e.own[turn], e.remote[p.turn]
					wire += e.weight * (math.Abs(float64(x-p.x)+a.x-c.x) + math.Abs(float64(y-p.y)+a.y-c.y))
				}
				score := float64(h*w) + b.policy.shape.PackingWireWeight*wire
				if score < best {
					best, bestWire, chosen = score, wire, neighborPose{x, y, turn, true}
				}
			}
		}
		if !chosen.placed {
			return nil, 0, nil
		}
		poses[index] = chosen
		frame := block.frames[chosen.turn]
		usedW, usedH = max(usedW, chosen.x+frame.width), max(usedH, chosen.y+frame.height)
		for x := max(0, chosen.x-1); x < min(width, chosen.x+frame.width+1); x++ {
			heights[x] = max(heights[x], chosen.y+frame.height+1)
		}
		for _, t := range frame.towers {
			t.x += float64(chosen.x)
			t.y += float64(chosen.y)
			towers = append(towers, t)
		}
		for _, e := range block.edges {
			adjacent[e.other] += e.weight
		}
		totalWire += bestWire
	}
	aspect := float64(max(usedW, usedH)) / float64(min(usedW, usedH))
	return poses, b.policy.shape.packingCost(float64(usedW*usedH), aspect, totalWire), nil
}
