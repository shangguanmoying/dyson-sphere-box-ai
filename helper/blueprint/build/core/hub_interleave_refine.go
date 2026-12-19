package build

// 文件职责：在原街道落位的实际空隙中换位完整机排、塔和接口；
// 使用：布线前的可选交错候选；边界：邻接和外包用于排序，提交前核对真实轮廓和塔距。

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
)

// hubInterleaveExtent 职责：同时度量实体及机塔中心范围；使用：候选评分；边界：终态尺寸由公开球面流程复算。
type hubInterleaveExtent struct {
	low, high vector
}

// hubInterleaveBounds 职责：统计占位或机塔中心；使用：摆位排序；边界：仅在当前工作网格度量。
func hubInterleaveBounds(entities []*placed, centers bool) hubInterleaveExtent {
	if !centers {
		lo, hi := bounds(entities)
		return hubInterleaveExtent{lo, hi}
	}
	box := hubInterleaveExtent{vector{x: math.Inf(1), y: math.Inf(1)}, vector{x: math.Inf(-1), y: math.Inf(-1)}}
	for _, entity := range entities {
		if entity.record.RecipeID > 0 || surfaceIsStation(entity.record.ItemID) {
			box.low.x, box.low.y = min(box.low.x, entity.a.x), min(box.low.y, entity.a.y)
			box.high.x, box.high.y = max(box.high.x, entity.a.x), max(box.high.y, entity.a.y)
		}
	}
	return box
}

// areaWith 职责：读取平移后的合成包络；使用：比较候选；边界：不登记碰撞形状。
func (box hubInterleaveExtent) areaWith(moving hubInterleaveExtent, x, y float64) float64 {
	w := max(box.high.x, moving.high.x+x) - min(box.low.x, moving.low.x+x) + 1
	h := max(box.high.y, moving.high.y+y) - min(box.low.y, moving.low.y+y) + 1
	return w * h
}

// hubInterleaveMove 职责：保留便宜排位中有机会通过的前若干项；使用：单刚体旋转和平移的轮廓验证；边界：排序不提交坐标。
type hubInterleaveMove struct {
	dx, dy float64
	score  float64
	turn   int
}

// refineHubInterleaved 职责：以一个已完整落位的工厂为起点，围绕塔和真实料口试探凹槽；
// 使用：全场装箱后、路由前；边界：跨单元的现存实体连接冻结两端，保留原接缝。
func (b *builder) refineHubInterleaved(ctx context.Context, units []denseSpatialUnit, height float64) error {
	if len(units) < 4 || len(units) > 72 {
		return hubStreetError("交错摆位超出有限机排数量")
	}
	full := hubInterleaveBounds(b.all, false)
	before := hubInterleaveBounds(b.all, true)
	_, wireBefore := b.predictedWiring()
	owners := make(map[*placed]int, len(b.all))
	for i, unit := range units {
		for _, p := range unit.entities {
			if _, exists := owners[p]; exists {
				return hubStreetError("交错摆位的刚体重复拥有实体")
			}
			owners[p] = i
		}
	}
	if len(owners) != len(b.all) {
		return hubStreetError("交错摆位缺少部分生产实体")
	}
	frozen := make([]bool, len(units))
	for _, entity := range b.all {
		origin, exists := owners[entity]
		if !exists {
			return hubStreetError("交错摆位缺少实际占位实体")
		}
		for _, linked := range []*placed{entity.input, entity.output} {
			if linked == nil {
				continue
			}
			destination, exists := owners[linked]
			if !exists {
				return hubStreetError("交错摆位遇到未登记的真实连接端")
			}
			if origin != destination {
				frozen[origin], frozen[destination] = true, true
			}
		}
	}
	spatial := &denseCompactIndex{dense: b.policy.density == densityDense && !compactProcessActive(ctx) || b.policy.nodePacking, entries: make([]denseCompactIndexEntry, len(units))}
	for i, unit := range units {
		contour, err := b.interleaveContour(ctx, unit, 0)
		if err != nil {
			return err
		}
		spatial.replace(i, contour)
	}
	escape := b.hubInterleaveEscapes()
	moved := 0
	order := make([]int, len(units))
	for i := range order {
		order[i] = i
	}
	height = denseLatitudeHeightLimit(ctx, height)
	for pass := 0; pass < 3; pass++ {
		count := moved
		extent := hubInterleaveBounds(b.all, true)
		edgeRank := make([]int, len(units))
		for i := range units {
			part := hubInterleaveBounds(units[i].entities, true)
			if min(part.low.x-extent.low.x, extent.high.x-part.high.x, part.low.y-extent.low.y, extent.high.y-part.high.y) < 2 {
				edgeRank[i] = 1
			}
		}
		sort.SliceStable(order, func(i, j int) bool {
			a, c := order[i], order[j]
			return edgeRank[a] > edgeRank[c] || edgeRank[a] == edgeRank[c] && len(units[a].entities) > len(units[c].entities)
		})
		for _, i := range order {
			if err := ctx.Err(); err != nil {
				return err
			}
			if frozen[i] {
				continue
			}
			ok, err := b.refineHubInterleaveUnit(ctx, units, spatial, escape, i, full, height)
			if err != nil {
				return err
			}
			if ok {
				moved++
			}
		}
		if count == moved {
			break
		}
		slices.Reverse(order)
	}
	after := hubInterleaveBounds(b.all, true)
	_, wireAfter := b.predictedWiring()
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "hub-interleave", Status: "passed",
		Message: fmt.Sprintf("%d次实际机排和塔位调整，机塔中心%.1f×%.1f→%.1f×%.1f格，实口距离估计%.0f→%.0f格",
			moved, before.high.x-before.low.x, before.high.y-before.low.y, after.high.x-after.low.x, after.high.y-after.low.y, wireBefore, wireAfter)})
	return nil
}

// refineHubInterleaveUnit 职责：评估一个完整刚体的多个姿态并提交无碰撞改善；
// 使用：每轮按设备数轮流改善；边界：货物窗口与插臂姿态随同旋转，实际连线稍后复核。
func (b *builder) refineHubInterleaveUnit(ctx context.Context, units []denseSpatialUnit, spatial *denseCompactIndex, escape map[*placed]vector, index int, frame hubInterleaveExtent, height float64) (bool, error) {
	unit := units[index]
	var fixed, towers []*placed
	owned := map[*placed]bool{}
	for i, other := range units {
		if i == index {
			continue
		}
		for _, entity := range other.entities {
			fixed = append(fixed, entity)
			owned[entity] = true
			if surfaceIsStation(entity.record.ItemID) {
				towers = append(towers, entity)
			}
		}
	}
	outer, centers := hubInterleaveBounds(fixed, false), hubInterleaveBounds(fixed, true)
	wires := b.denseSpatialUnitWires(unit, owned)
	var contours [4]packingContour
	var padded [4]packingContour
	var paddedBounds [4]denseCompactIndexEntry
	var movingTowers [4][]*placed
	var moves []hubInterleaveMove
	current := math.Inf(1)
	for turn := 0; turn < 4; turn++ {
		area, metal := hubInterleaveBounds(unit.entities, false), hubInterleaveBounds(unit.entities, true)
		type span struct{ dx, dy, penalty float64 }
		spans := make([]span, len(wires))
		for i, wire := range wires {
			from := denseRotateVector(escape[wire.moving], turn)
			to := escape[wire.fixed]
			spans[i] = span{wire.moving.a.x - wire.fixed.a.x + from.x - to.x, wire.moving.a.y - wire.fixed.a.y + from.y - to.y,
				1 + .25*max(0, wire.weight-1)}
		}
		score := func(x, y float64) float64 {
			wire := 0.
			for _, port := range spans {
				u, v := math.Abs(port.dx+x), math.Abs(port.dy+y)
				wire += port.penalty * (max(u, v) + .45*min(u, v))
			}
			return .55*outer.areaWith(area, x, y) + .45*centers.areaWith(metal, x, y) + 4*wire
		}
		if turn == 0 {
			current = score(0, 0)
		}
		x0 := int(math.Ceil(frame.low.x - area.low.x - 2))
		x1 := int(math.Floor(frame.high.x - area.high.x + 2))
		y0 := int(math.Ceil(frame.low.y - area.low.y))
		y1 := int(math.Floor(min(frame.high.y+2, frame.low.y+height-1) - area.high.y))
		for y := y0; y <= y1; y++ {
			if ctx.Err() != nil {
				rotatePlacedQuarter(unit.entities, 4-turn)
				return false, ctx.Err()
			}
			for x := x0; x <= x1; x++ {
				cost := score(float64(x), float64(y))
				if cost+1e-6 < current {
					moves = append(moves, hubInterleaveMove{float64(x), float64(y), cost, turn})
				}
			}
		}
		contour, err := b.interleaveContour(ctx, unit, turn)
		if err != nil {
			rotatePlacedQuarter(unit.entities, 4-turn)
			return false, err
		}
		contours[turn] = contour
		padded[turn] = paddedHubContour(contour)
		paddedBounds[turn] = compactContourBounds(padded[turn])
		for _, p := range unit.entities {
			if surfaceIsStation(p.record.ItemID) {
				movingTowers[turn] = append(movingTowers[turn], &placed{a: p.a, record: p.record})
			}
		}
		rotatePlacedQuarter(unit.entities, 1)
	}
	// 同分时沿用枚举顺序。按值交换，避免稳定排序反复搬移整段候选。
	slices.SortFunc(moves, func(a, b hubInterleaveMove) int {
		if order := cmp.Compare(a.score, b.score); order != 0 {
			return order
		}
		return cmp.Or(cmp.Compare(a.turn, b.turn), cmp.Compare(a.dy, b.dy), cmp.Compare(a.dx, b.dx))
	})
	grid := stationFieldGridMetres(ctx)
	used := map[[3]int]int{}
	checked := 0
	// 各小块只取一部分近似优先点，避免连续尝试同一个被机器挡住的机位。
	for _, move := range moves {
		key := [3]int{int(math.Floor(move.dx / 8)), int(math.Floor(move.dy / 8)), move.turn}
		if used[key] >= 12 {
			continue
		}
		used[key]++
		checked++
		if checked > 440 {
			break
		}
		clear := true
		for _, a := range movingTowers[move.turn] {
			for _, c := range towers {
				d := math.Hypot(a.a.x+move.dx-c.a.x, a.a.y+move.dy-c.a.y) * grid
				clear = clear && d >= stationPackingMinimum(a, c)+.75
			}
		}
		if !clear || !spatial.fitsPose(ctx, index, paddedBounds[move.turn], padded[move.turn], move.dx, move.dy) {
			continue
		}
		rotatePlacedQuarter(unit.entities, move.turn)
		shift(unit.entities, move.dx, move.dy, 0)
		for _, entity := range unit.entities {
			if direction, ok := escape[entity]; ok {
				escape[entity] = denseRotateVector(direction, move.turn)
			}
		}
		for _, row := range unit.transportRows() {
			row.quarterTurns = (row.quarterTurns + move.turn) % 4
		}
		moved := contours[move.turn]
		for i, shape := range moved.shapes {
			moved.shapes[i] = shiftPackingShape(shape, move.dx, move.dy)
		}
		spatial.replace(index, moved)
		return true, nil
	}
	return false, ctx.Err()
}

// paddedHubContour 职责：保留平面到球面的局部弧长余量；使用：变更位置的静态盒；
// 边界：原版碰撞盒仍用于正式核验。
func paddedHubContour(contour packingContour) packingContour {
	out := packingContour{shapes: slices.Clone(contour.shapes)}
	for i, shape := range out.shapes {
		if shape.kind == "static" {
			box := shape.box
			box.HalfSize[0] += .32
			box.HalfSize[2] += .32
			out.shapes[i] = boxPackingShape("static", box)
		}
	}
	return out
}

// hubInterleaveEscapes 职责：从已经真实连接的带头推导出入方向；
// 使用：接线前的近似排名；边界：共用或缺少内侧带的端口使用原坐标。
func (b *builder) hubInterleaveEscapes() map[*placed]vector {
	escapes := map[*placed]vector{}
	previous := map[*placed]*placed{}
	for _, p := range b.all {
		if p.output != nil && surfaceIsBelt(p.record.ItemID) {
			previous[p.output] = p
		}
	}
	set := func(head, inner *placed) {
		if head == nil || inner == nil || !surfaceIsBelt(inner.record.ItemID) {
			return
		}
		dx, dy := head.a.x-inner.a.x, head.a.y-inner.a.y
		n := math.Hypot(dx, dy)
		if n > 1e-6 {
			escapes[head] = vector{x: 2.5 * dx / n, y: 2.5 * dy / n}
		}
	}
	for _, r := range b.transportRoutingRoutes() {
		if r.transportSource() != nil {
			set(r.transportSource(), previous[r.transportSource()])
		}
		if r.end != nil {
			set(r.end, r.end.output)
		}
	}
	return escapes
}

// interleaveContour 职责：向公共碰撞器传入转后单行的实际端口方向；
// 使用：平移索引和候选姿态；边界：复合单元内部保留每行各自累计角度。
func (b *builder) interleaveContour(ctx context.Context, unit denseSpatialUnit, turn int) (packingContour, error) {
	if unit.row != nil {
		turn = (unit.row.quarterTurns + turn) % 4
	}
	return b.denseSpatialContour(ctx, unit, turn)
}
