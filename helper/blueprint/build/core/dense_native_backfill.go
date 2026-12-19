package build

// 文件职责：搜索原生工厂已落位单元之间的空隙，内收撑宽矩形的单元。
// 使用：已有完整可行基线时，显式请求一次独立的原生塔装配试摆。
// 边界：局部投影只负责候选排名，球面净空沿用原生装箱检查，试摆仍需完成全图接线与终检。

import (
	"context"
	"math"
	"sort"
)

// nativeStationBackfillKey 职责：标记本次独立的回填试摆；使用：装配上下文；边界：默认装配不启用。
type nativeStationBackfillKey struct{}

// WithNativeStationBackfill 职责：为当前原生塔装配尝试开启局部回填。
// 使用：从已验证基线另行装配，并比较通过完整终检的蓝图；边界：选项只作用于当前调用，调用方持有可行基线。
func WithNativeStationBackfill(ctx context.Context) context.Context {
	return context.WithValue(ctx, nativeStationBackfillKey{}, true)
}

// nativeStationBackfillEnabled 职责：读取局部回填试摆选项；使用：原生装箱成功后；边界：须由调用方显式开启。
func nativeStationBackfillEnabled(ctx context.Context) bool {
	enabled, _ := ctx.Value(nativeStationBackfillKey{}).(bool)
	return enabled
}

// nativeBackfillGrid 职责：按格累计实际实体占用；使用：给待试矩形估算已有占位；边界：二维投影只用于导向，不证明三维净空。
type nativeBackfillGrid struct {
	width, height int
	counts        []int
}

// add 职责：将实体或分拣器两端的投影写入差分表；使用：建立回填场；边界：不把单元外包框登记为占用。
func (grid nativeBackfillGrid) add(entity *placed) {
	lo, hi := placedFootprint(entity)
	left := max(0, int(math.Floor(math.Min(entity.a.x+lo.x, entity.b.x))))
	right := min(grid.width, int(math.Floor(math.Max(entity.a.x+hi.x, entity.b.x)))+1)
	bottom := max(0, int(math.Floor(math.Min(entity.a.y+lo.y, entity.b.y))))
	top := min(grid.height, int(math.Floor(math.Max(entity.a.y+hi.y, entity.b.y)))+1)
	if left >= right || bottom >= top {
		return
	}
	stride := grid.width + 2
	grid.counts[(bottom+1)*stride+left+1]++
	grid.counts[(bottom+1)*stride+right+1]--
	grid.counts[(top+1)*stride+left+1]--
	grid.counts[(top+1)*stride+right+1]++
}

// integrate 职责：生成实体投影并集的前缀表；使用：全部实体登记后；边界：原地消费差分表，随后只查询。
func (grid nativeBackfillGrid) integrate() {
	stride := grid.width + 2
	vertical := make([]int, stride)
	for y := 1; y <= grid.height; y++ {
		horizontal, row := 0, 0
		for x := 1; x <= grid.width; x++ {
			horizontal += grid.counts[y*stride+x]
			vertical[x] += horizontal
			if vertical[x] > 0 {
				row++
			}
			grid.counts[y*stride+x] = row + grid.counts[(y-1)*stride+x]
		}
	}
}

// occupied 职责：计算包围矩形内已占格数；使用：对有界矩形候选打分；边界：保留投影相交较少的候选供真实复核。
func (grid nativeBackfillGrid) occupied(x, y, width, height int) int {
	stride := grid.width + 2
	bottom, top := y*stride, (y+height)*stride
	return grid.counts[top+x+width] - grid.counts[bottom+x+width] - grid.counts[top+x] + grid.counts[bottom+x]
}

// nativeBackfillPose 职责：保存一个待验证的旋转后落点；使用：按投影占位和真实端口距离排序；边界：分数仅用于本次枚举。
type nativeBackfillPose struct {
	x, y, scale, score float64
}

// backfillNativeStationEdge 职责：尝试把撑宽右边界的长单元旋转并填入现有矩形空隙。
// 使用：居中的均衡原生塔布局已找到初次摆位后；边界：所有固定单元保持位置，移动单元必须自含已存在的物理连接。
// 逻辑流：1. 寻找撑宽外缘的单元 => 2. 恢复单元尺度后四分之一圈旋转 => 3. 按真实占位和物料端点试摆 => 4. 球面净空失败则恢复原姿态。
func (b *builder) backfillNativeStationEdge(ctx context.Context, units []denseSpatialUnit, preciseNodes bool) {
	frame := b.polarFrame
	localFlyCells := b.denseFlyBlackbox != nil && b.denseFlyBlackbox.localSupplyCells
	tightFlyCells := localFlyCells && b.denseFlyBlackbox.placedSupplyCells
	if b.policy == nil || b.policy.density != densityDense || b.policy.records != recordStationBlackbox && !localFlyCells ||
		!frame.compactLongitude || frame.position != "center" || len(units) < 2 {
		return
	}
	movingIndex := -1
	var low, high vector
	right := 0.
	for i, unit := range units {
		if len(unit.entities) == 0 {
			continue
		}
		a, c := bounds(unit.entities)
		if c.x > right {
			movingIndex, low, high, right = i, a, c, c.x
		}
	}
	if movingIndex < 0 || !tightFlyCells && high.x-low.x <= high.y-low.y {
		return
	}
	moving := units[movingIndex]
	original := make(map[*placed]placed, len(moving.entities))
	for _, entity := range moving.entities {
		if surfaceIsStation(entity.record.ItemID) || !finitePositive(entity.nativeUnitScale) {
			return
		}
		original[entity] = *entity
	}
	rows := make(map[*transportRow]bool)
	for _, row := range moving.transportRows() {
		// 行朝向随所有机器共同变化。拆到不同单元的行没有独立旋转权限。
		if row.line != nil {
			for _, machine := range row.line.machines {
				if _, moves := original[machine]; !moves {
					return
				}
			}
		}
		rows[row] = true
	}
	fixed := make(map[*placed]bool, len(b.all))
	otherRight := 0.
	for i, unit := range units {
		if i == movingIndex || len(unit.entities) == 0 {
			continue
		}
		_, hi := bounds(unit.entities)
		otherRight = math.Max(otherRight, hi.x)
		for _, entity := range unit.entities {
			if _, shared := original[entity]; shared {
				return
			}
			fixed[entity] = true
		}
	}
	if !tightFlyCells && right-otherRight < 2 || otherRight < 1 || ctx.Err() != nil {
		return
	}
	if tightFlyCells {
		// 即使有多个单元踩在同一外缘，也可逐个将它们移至真实内侧空位。
		otherRight = math.Min(otherRight, right-1)
	}
	grid := nativeBackfillGrid{width: int(math.Floor(otherRight)), height: frame.height}
	grid.counts = make([]int, (grid.width+2)*(grid.height+2))
	for _, entity := range b.all {
		_, movingEntity := original[entity]
		_, movingInput := original[entity.input]
		_, movingOutput := original[entity.output]
		if entity.input != nil && movingEntity != movingInput || entity.output != nil && movingEntity != movingOutput {
			return
		}
		if !movingEntity {
			grid.add(entity)
		}
	}
	grid.integrate()
	wires := b.denseSpatialUnitWires(moving, fixed)
	before := denseSpatialWireCost(wires, 0, 0)
	if tightFlyCells {
		// 允许内移引入少量尚未装配的距离，最终按实际带长与已验收布局比较。
		before = before*1.12 + 4
	}
	committed := false
	defer func() {
		if !committed {
			for entity, pose := range original {
				*entity = pose
			}
		}
	}()
	if tightFlyCells {
		// 同纬度内直接挪一小段可复用原生格距，也能填入外包矩形误判为拥挤的窄隙。
		for _, shiftX := range []float64{-4, -3, -2, -1, -.5} {
			if low.x+shiftX < 0 || denseSpatialWireCost(wires, shiftX, 0) > before {
				continue
			}
			shift(moving.entities, shiftX, 0, 0)
			if _, err := b.packPolarUnitGeometry(ctx, units, preciseNodes, true); err == nil {
				committed = true
				return
			}
			for entity, pose := range original {
				*entity = pose
			}
		}
	}
	orientations := []int{1, 3}
	if tightFlyCells {
		orientations = []int{0, 1, 3, 2}
	}
	for _, turns := range orientations {
		for entity, pose := range original {
			*entity = pose
			entity.a.x = (entity.a.x - low.x) / pose.nativeUnitScale
			entity.b.x = (entity.b.x - low.x) / pose.nativeUnitScale
			entity.densityCargo.relative.x /= pose.nativeUnitScale
		}
		rotatePlacedQuarter(moving.entities, turns)
		rotatedLow, rotatedHigh := bounds(moving.entities)
		rotated := make(map[*placed]placed, len(original))
		for _, entity := range moving.entities {
			rotated[entity] = *entity
		}
		choices := frame.nativeBackfillPoses(ctx, moving, grid, rotatedLow, rotatedHigh, wires, before)
		for _, choice := range choices {
			if ctx.Err() != nil {
				return
			}
			for entity, pose := range rotated {
				*entity = pose
				entity.a.x = choice.x + (pose.a.x-rotatedLow.x)*choice.scale
				entity.b.x = choice.x + (pose.b.x-rotatedLow.x)*choice.scale
				entity.a.y = choice.y + pose.a.y - rotatedLow.y
				entity.b.y = choice.y + pose.b.y - rotatedLow.y
				entity.densityCargo.relative.x *= choice.scale
				entity.nativeUnitScale = choice.scale
			}
			a, c := bounds(moving.entities)
			if a.x < -1e-6 || a.y < -1e-6 || c.x > otherRight || c.y > float64(frame.height-1) {
				continue
			}
			if _, err := b.packPolarUnitGeometry(ctx, units, preciseNodes, true); err == nil {
				for row := range rows {
					row.quarterTurns = (row.quarterTurns + turns) % 4
				}
				committed = true
				return
			}
		}
	}
}

// nativeBackfillPoses 职责：在已有矩形内枚举低占用且不会拉长估算接线的位置；使用：每种旋转方向各一次；边界：棋盘步长和精确试摆次数有上限。
func (frame densePolarFrame) nativeBackfillPoses(ctx context.Context, unit denseSpatialUnit, grid nativeBackfillGrid, low, high vector, wires []denseSpatialWire, wireLimit float64) []nativeBackfillPose {
	choices := []nativeBackfillPose{}
	unitHeight := high.y - low.y
	height := int(math.Ceil(unitHeight)) + 1
	step := max(1, int(math.Ceil(math.Sqrt(float64(grid.width*grid.height)/32768))))
	for y := 0; y+height <= grid.height; y += step {
		if ctx.Err() != nil {
			return nil
		}
		bottom, top := vector{y: float64(y)}, vector{y: float64(y) + unitHeight}
		scale := frame.unitScale(unit, bottom, top)
		width := int(math.Ceil((high.x-low.x)*scale)) + 1
		for x := 0; x+width <= grid.width; x += step {
			overlap := float64(grid.occupied(x, y, width, height)) / float64(width*height)
			if overlap > 1./3 {
				continue
			}
			cost, weights := 0., 0.
			for _, wire := range wires {
				weight := wire.weight
				if weight <= 0 {
					weight = 1
				}
				wireX := float64(x) + (wire.moving.a.x-low.x)*scale
				wireY := float64(y) + wire.moving.a.y - low.y
				cost += weight * (math.Abs(wireX-wire.fixed.a.x) + math.Abs(wireY-wire.fixed.a.y))
				weights += weight
			}
			if cost <= wireLimit+1e-6 {
				choices = append(choices, nativeBackfillPose{float64(x), float64(y), scale, 150*overlap + .3*cost/math.Max(1, weights)})
			}
		}
	}
	sort.SliceStable(choices, func(i, j int) bool { return choices[i].score < choices[j].score })
	// 每个方向最多做十六次整场固定落点检查，单次检查只核对一个位置。
	return choices[:min(16, len(choices))]
}
