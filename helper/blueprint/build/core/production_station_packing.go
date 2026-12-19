package build

import (
	"context"
	"math"
	"sort"

	"DysonSphereBox/helper/blueprint"
)

// stationFieldGridMetres 给出已选纬圈内保守的平面格距，供塔间净距预留。最终在实际游戏球面重新量距。
func stationFieldGridMetres(ctx context.Context) float64 {
	zone, _ := ctx.Value(densityLatitudeKey{}).(string)
	if zone == "" {
		return planarGridLength
	}
	band, _, err := densityContextBand(ctx, zone, defaultSurfaceGridSegment)
	if err != nil || band.segments <= 0 {
		return planarGridLength
	}
	far := max(absInt(band.low), absInt(band.high))
	east := planarGridLength * float64(defaultSurfaceGridSegment) / float64(band.segments) * math.Cos(float64(far)*math.Pi/500)
	if !finitePositive(east) {
		return planarGridLength
	}
	return min(planarGridLength, east)
}

// packProductionStations 按真实闭合模块的外框和塔位装箱；候选必须在纬向高度内放下全部模块。
// 单元之间通过物流塔交换，整块平移不会改变任何机器臂、带段或塔口。
func (b *builder) packProductionStations(ctx context.Context, units []denseSpatialUnit, heightLimit float64) error {
	type block struct {
		unit   denseSpatialUnit
		low    vector
		size   surfaceBlockSize
		towers []*placed
	}
	blocks := make([]block, len(units))
	vertical := stackFieldColumns(ctx) || colliderBankRotate(ctx)
	columnHeight := int(math.Floor(denseLatitudeHeightLimit(ctx, heightLimit)))
	area := 0.
	widest := 0
	for i, unit := range units {
		lo, hi := bounds(unit.entities)
		width, height := int(math.Ceil(hi.x)-math.Floor(lo.x))+1, int(math.Ceil(hi.y)-math.Floor(lo.y))+1
		if !vertical && height > width || vertical && width > height && width <= columnHeight {
			rotatePlacedQuarter(unit.entities, 1)
			lo, hi = bounds(unit.entities)
			width, height = int(math.Ceil(hi.x)-math.Floor(lo.x))+1, int(math.Ceil(hi.y)-math.Floor(lo.y))+1
		}
		data := block{unit: unit, low: vector{x: math.Floor(lo.x), y: math.Floor(lo.y)}, size: surfaceBlockSize{width: width, height: height}}
		for _, p := range unit.entities {
			if surfaceIsStation(p.record.ItemID) {
				data.towers = append(data.towers, p)
			}
		}
		blocks[i] = data
		widest = max(widest, width)
		area += float64((width + 2) * (height + 2))
	}
	sort.SliceStable(blocks, func(i, j int) bool { return blocks[i].size.height > blocks[j].size.height })
	sizes := make([]surfaceBlockSize, len(blocks))
	for i := range blocks {
		sizes[i] = blocks[i].size
	}
	gridMetres := stationFieldGridMetres(ctx)
	fits := func(p surfacePackPlacement, placed []surfacePackPlacement) bool {
		current := blocks[p.index]
		for _, q := range placed {
			prev := blocks[q.index]
			for _, a := range current.towers {
				for _, c := range prev.towers {
					dx := float64(p.x-q.x) + (a.a.x - current.low.x) - (c.a.x - prev.low.x)
					dy := float64(p.y-q.y) + (a.a.y - current.low.y) - (c.a.y - prev.low.y)
					r := math.Sqrt(float64(surfaceStationDistanceLimit(a.record.ItemID, c.record.ItemID)))/gridMetres + 1
					if dx*dx+dy*dy < r*r {
						return false
					}
				}
			}
		}
		return true
	}
	limit := int(math.Floor(denseLatitudeHeightLimit(ctx, heightLimit)))
	if limit < 1 {
		return &blueprint.Error{Code: "GEN_E_SURFACE_CAPACITY", Message: "许可纬圈不足以容纳工序塔模块"}
	}
	start := max(widest, int(math.Ceil(area/float64(limit))), int(math.Ceil(math.Sqrt(area)*.8)))
	bestCost := math.Inf(1)
	gap := 2
	if vertical {
		// 同侧纵铺时相邻行塔常位于同一经线，为沿经线对齐的塔留出原生间距。
		gap = 6
	}
	var best *surfacePackAttempt
	trials, step := 10, max(3, start/12)
	if colliderCorridorStyle(ctx) == 3 {
		trials, step = 20, 3
	}
	for i := 0; i < trials; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		width := start + i*step
		band := surfacePackedBand{low: 0, high: limit - 1, segments: (width + 4) / 5}
		attempt, err := packSurfaceBands([]surfacePackedBand{band}, []int{0}, sizes, surfacePackRules{gap: gap, widthLimit: width, ctx: ctx, acceptPlacement: fits}, 1)
		if err != nil {
			continue
		}
		w, h := 0, 0
		for k, p := range attempt.blocks {
			w = max(w, p.x+sizes[k].width)
			h = max(h, p.y+sizes[k].height)
		}
		aspect := float64(max(w, h)) / float64(min(w, h))
		cost := layoutShapeCost(b.policy.shape.PreferredAspect, float64(w*h), aspect)
		if colliderCorridorStyle(ctx) == 3 {
			cost = float64(w*h) * math.Pow(math.Max(1, aspect/1.35), 3)
		}
		if cost < bestCost {
			bestCost, best = cost, attempt
		}
	}
	if best == nil {
		return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "工序塔模块在当前纬圈不能形成合格行阵"}
	}
	for i, x := range blocks {
		p := best.blocks[i]
		shift(x.unit.entities, float64(p.x)-x.low.x, float64(p.y)-x.low.y, 0)
	}
	return checkLayoutOutline(len(b.all), func(i int) [2]float64 { return [2]float64{b.all[i].a.x, b.all[i].a.y} })
}
