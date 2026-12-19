package build

// 文件职责：为成对精炼整厂选择实际供需相邻且包络紧凑的区域摆放。
// 使用：普通塔的专用工序候选；边界：使用真实轮廓，不改变端口、路线权限或最终形状规则。

import (
	"context"
	"fmt"
	"math"
	"sort"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/utils/exact"
)

// refineryFactoryKind 是保留独立预算及回退的显式整厂候选。
const refineryFactoryKind = "refinery-factory"

// refineryFactoryKey 在单候选装配上传递摆放规格，值为净空间隔。
type refineryFactoryKey struct{}

// refineryFactoryEligible 只根据可信整厂规范边、可验证配方和带臂能力投放候选。
func refineryFactoryEligible(input *PreparedInput) bool {
	req := input.request
	if !stationGroundModuleZone(input) || req.Setting.EnableIntermediateBuffer ||
		req.Setting.EnableFlowMonitor || req.Setting.UseMixed || len(req.productions) < 2 {
		return false
	}
	nodes := map[string]int{}
	for _, node := range input.graph.Nodes {
		if node.Kind == "production" {
			nodes[node.ID] = node.ProductionIndex
		}
	}
	for _, edge := range input.graph.Edges {
		from, a := nodes[edge.SourceNodeID]
		to, c := nodes[edge.TargetNodeID]
		if edge.FlowKind != "internal" || !a || !c {
			continue
		}
		left, right := req.productions[from], req.productions[to]
		lr, err := datasetRecipeForProduction(input.dataset, left)
		if err != nil {
			return false
		}
		rr, err := datasetRecipeForProduction(input.dataset, right)
		if err != nil {
			return false
		}
		if _, ok := refineryPairMaterials(&transportRow{owner: from, info: left, recipe: lr},
			&transportRow{owner: to, info: right, recipe: rr}, edge.ItemID); ok &&
			exact.Equal(edgeAmount(edge), left.netOutputs[edge.ItemID]) {
			isolated := true
			for _, other := range input.graph.Edges {
				if other.ID != edge.ID && other.ItemID == edge.ItemID &&
					(other.SourceNodeID == edge.SourceNodeID || other.TargetNodeID == edge.TargetNodeID) {
					isolated = false
				}
			}
			if isolated {
				return true
			}
		}
	}
	return false
}

// placeRefineryFactory 保留块内闭环和实体端口，用分区域货架按实际线路逐块推进。
func (b *builder) placeRefineryFactory(ctx context.Context, units []denseSpatialUnit, clearance int) error {
	measured := make([]standardShelfMeasuredUnit, len(units))
	blocks := make([]neighborBlock, len(units))
	initial := b.rememberNeighborPlacement(units)
	area := 0
	for i, unit := range units {
		base, high := bounds(unit.entities)
		measured[i] = standardShelfMeasuredUnit{unit, base, high}
		for turn := range 4 {
			lo, hi := bounds(unit.entities)
			contour, err := b.denseSpatialContour(ctx, unit, turn)
			if err != nil {
				initial.restore(b)
				return err
			}
			for _, shape := range contour.shapes {
				lo.x = math.Min(lo.x, shape.low[0]/planarGridLength)
				lo.y = math.Min(lo.y, shape.low[2]/planarGridLength)
				hi.x = math.Max(hi.x, shape.high[0]/planarGridLength)
				hi.y = math.Max(hi.y, shape.high[2]/planarGridLength)
			}
			frame := neighborFrame{low: vector{x: math.Floor(lo.x), y: math.Floor(lo.y)},
				width:  int(math.Ceil(hi.x)-math.Floor(lo.x)) + clearance,
				height: int(math.Ceil(hi.y)-math.Floor(lo.y)) + clearance}
			for _, p := range unit.entities {
				if surfaceIsStation(p.record.ItemID) {
					frame.towers = append(frame.towers, vector{x: p.a.x - frame.low.x, y: p.a.y - frame.low.y})
				}
			}
			blocks[i].frames[turn] = frame
			rotatePlacedQuarter(unit.entities, 1)
		}
		f := blocks[i].frames[0]
		area += (f.width + 1) * (f.height + 1)
	}
	initial.restore(b)
	links, err := standardShelfSwapEdges(ctx, measured, b.transportRoutingRoutes())
	if err != nil {
		return err
	}
	for _, edge := range links {
		a, c := edge.from.unit, edge.to.unit
		// 按原实体端点转换到已测量的保守外框原点。
		ports := func(i int, point standardShelfSwapPoint) (result [4]vector) {
			lo := measured[i].low
			absolute := vector{x: math.Floor(lo.x) + point.x, y: math.Floor(lo.y) + point.y}
			for t, f := range blocks[i].frames {
				p := denseRotateVector(absolute, t)
				result[t] = vector{x: p.x - f.low.x, y: p.y - f.low.y}
			}
			return
		}
		left, right := ports(a, edge.from), ports(c, edge.to)
		blocks[a].edges = append(blocks[a].edges, neighborEdge{c, left, right, 1 + edge.weight})
		blocks[c].edges = append(blocks[c].edges, neighborEdge{a, right, left, 1 + edge.weight})
	}
	limit := denseLatitudeHeightLimit(ctx, math.Ceil(math.Sqrt(float64(area))*1.55))
	towerGap := 0.
	if b.policy.station != nil {
		id := int16(b.policy.station.Config.StationID)
		towerGap = math.Sqrt(float64(surfaceStationDistanceLimit(id, id)))/stationFieldGridMetres(ctx) + 2
	}
	better := math.Inf(1)
	var winner neighborPlacement
	target := math.Sqrt(float64(area))
	minWidth := float64(area) / math.Max(1, limit) * 1.04
	tried := map[int]bool{}
	fits, minAspect := 0, math.Inf(1)
	var outlineError error
	for _, scale := range []float64{.85, .93, 1, 1.10, 1.22, 1.35, 1.53, 1.72, 1.9, 2.15, 2.4} {
		width := int(math.Ceil(math.Max(target*scale, minWidth)))
		if tried[width] {
			continue
		}
		tried[width] = true
		poses, err := refineryPlaceRegions(ctx, blocks, width, int(limit), towerGap)
		if err != nil {
			return err
		}
		if poses == nil {
			continue
		}
		fits++
		for i, p := range poses {
			rotatePlacedQuarter(units[i].entities, p.turn)
			f := blocks[i].frames[p.turn]
			shift(units[i].entities, float64(p.x)-f.low.x, float64(p.y)-f.low.y, 0)
			for _, row := range units[i].transportRows() {
				row.quarterTurns = (row.quarterTurns + p.turn) % 4
			}
		}
		lo, hi := bounds(b.all)
		w, h := hi.x-lo.x+1, hi.y-lo.y+1
		aspect := math.Max(w, h) / math.Min(w, h)
		minAspect = math.Min(minAspect, aspect)
		outline := checkLayoutOutline(len(b.all), func(i int) [2]float64 {
			return [2]float64{b.all[i].a.x, b.all[i].a.y}
		})
		if outline != nil {
			outlineError = outline
		}
		if aspect <= b.policy.shape.MaxAspect && outline == nil {
			_, wire := b.predictedWiring()
			wireWeight := 6.
			if tight, _ := ctx.Value(priorityFactoryTightKey{}).(bool); tight {
				wireWeight = 2
			}
			score := layoutShapeCost(1.5, w*h, aspect) + wire*wireWeight
			if score < better {
				better, winner = score, b.rememberNeighborPlacement(units)
			}
		}
		initial.restore(b)
	}
	if winner.poses == nil {
		return &blueprint.Error{Code: "GEN_E_SHAPE", Message: fmt.Sprintf("炼厂区域无合格排版：%d 块、累计格面积 %d、限高 %.0f、%d 个排版、最小比例 %.3f，外形 %v", len(units), area, limit, fits, minAspect, outlineError)}
	}
	winner.restore(b)
	return nil
}

// refineryFreeRect 是尚未占用的横纵整格范围。
type refineryFreeRect struct{ left, bottom, right, top int }

// refineryPlaceRegions 保留最大空矩形。首选难以插入的大件，同等级选择实际物流较近的落点。
func refineryPlaceRegions(ctx context.Context, blocks []neighborBlock, width, height int, towerGap float64) ([]neighborPose, error) {
	free := []refineryFreeRect{{0, 0, width, height}}
	poses := make([]neighborPose, len(blocks))
	order := make([]int, len(blocks))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, c := blocks[order[i]].frames[0], blocks[order[j]].frames[0]
		return a.width*a.height > c.width*c.height
	})
	var towers []vector
	for _, k := range order {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		block := blocks[k]
		best := math.Inf(1)
		var chosen neighborPose
		for _, r := range free {
			for turn, f := range block.frames {
				rx, ry := r.right-r.left-f.width, r.top-r.bottom-f.height
				if rx < 0 || ry < 0 {
					continue
				}
				for _, x := range []int{r.left, r.right - f.width} {
					for _, y := range []int{r.bottom, r.top - f.height} {
						fits := true
						for _, t := range f.towers {
							for _, prior := range towers {
								if math.Hypot(float64(x)+t.x-prior.x, float64(y)+t.y-prior.y) < towerGap {
									fits = false
								}
							}
						}
						if !fits {
							continue
						}
						wire := 0.
						for _, e := range block.edges {
							p := poses[e.other]
							if p.placed {
								a, c := e.own[turn], e.remote[p.turn]
								wire += e.weight * (math.Abs(float64(x-p.x)+a.x-c.x) + math.Abs(float64(y-p.y)+a.y-c.y))
							}
						}
						score := float64(min(rx, ry)*64+max(rx, ry)*2) + wire*.6 + float64(x+y)*.45
						if score < best {
							best, chosen = score, neighborPose{x, y, turn, true}
						}
					}
				}
			}
		}
		if !chosen.placed {
			return nil, nil
		}
		poses[k] = chosen
		f := block.frames[chosen.turn]
		for _, t := range f.towers {
			t.x += float64(chosen.x)
			t.y += float64(chosen.y)
			towers = append(towers, t)
		}
		x, y, right, top := chosen.x, chosen.y, chosen.x+f.width, chosen.y+f.height
		next := make([]refineryFreeRect, 0, len(free)+4)
		for _, r := range free {
			if x >= r.right || right <= r.left || y >= r.top || top <= r.bottom {
				next = append(next, r)
				continue
			}
			if r.left < x {
				next = append(next, refineryFreeRect{r.left, r.bottom, x, r.top})
			}
			if right < r.right {
				next = append(next, refineryFreeRect{right, r.bottom, r.right, r.top})
			}
			if r.bottom < y {
				next = append(next, refineryFreeRect{r.left, r.bottom, r.right, y})
			}
			if top < r.top {
				next = append(next, refineryFreeRect{r.left, top, r.right, r.top})
			}
		}
		free = free[:0]
		for i, r := range next {
			covered := false
			for j, s := range next {
				if j != i && (r != s || j < i) && s.left <= r.left && s.right >= r.right && s.bottom <= r.bottom && s.top >= r.top {
					covered = true
					break
				}
			}
			if !covered {
				free = append(free, r)
			}
		}
	}
	return poses, nil
}
