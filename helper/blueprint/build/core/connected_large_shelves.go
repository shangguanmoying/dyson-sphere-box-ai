package build

// 文件职责：为普通直连大厂用完整工艺单元建立限纬行阵。
// 使用：直连新增候选的局部排布阶段；边界：完整缓存和实体接头随生产单元刚性移动，容量、碰撞和路由保持原规则。

import (
	"context"
	"fmt"
	"math"
	"sort"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/utils/exact"
)

// connectedBufferedShelfRows 职责：核对普通缓存大厂的可用连续纬带；使用：候选枚举和装配共同守护；边界：只接受自动选区或其严格分支。
func connectedBufferedShelfRows(ctx context.Context, input *PreparedInput) int {
	r := input.request
	if r.Mode != 1 || r.Density != densityStandard || r.Plan.MachineCount < r.search.LargeLayoutThreshold ||
		!r.Setting.EnableIntermediateBuffer || r.SurfaceLayout == nil || r.SurfaceLayout.Mode != "autoTropic" ||
		r.SurfaceLayout.GridSegment != 200 || input.geometry.Strategy != "" && input.geometry.Strategy != "strict" || input.policy.separateBelts ||
		hasCascadeOutputs(input.graph) {
		return 0
	}
	capacity := newLogisticsSummary(*input.graph, r.Setting).beltCapacity
	for _, edge := range input.graph.Edges {
		if ctx.Err() != nil {
			return 0
		}
		if edge.FlowKind == "internal" && exact.Cmp(edgeAmount(edge), capacity) > 0 {
			for _, band := range surfaceLatitudeBands(r.SurfaceLayout.GridSegment) {
				if band.low <= 0 && band.high >= 0 {
					return band.high - band.low + 1
				}
			}
		}
	}
	return 0
}

// preflightConnectedBufferedBand 职责：筛除已固定设施超出单区实际纬向容量的候选；使用：普通自动选区的缓存大厂在全图寻路之前。
// 边界：此分支在统一监测及补电前要求单区域。只计不参与带尾裁剪的固定设施，带、布线边界和余量仍由后续规则判定。
func (b *builder) preflightConnectedBufferedBand(ctx context.Context, input *PreparedInput) error {
	height := connectedBufferedShelfRows(ctx, input)
	if height == 0 || !b.connectedGlobalPower {
		return ctx.Err()
	}
	minimum, maximum := math.Inf(1), math.Inf(-1)
	for _, entity := range b.all {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if surfaceIsBelt(entity.record.ItemID) {
			continue
		}
		minimum = min(minimum, entity.a.y, entity.b.y)
		maximum = max(maximum, entity.a.y, entity.b.y)
		if math.Ceil(maximum-minimum)+1 > float64(height) {
			return &blueprint.Error{Code: "GEN_E_SURFACE_CAPACITY", Message: fmt.Sprintf("固定生产设施已超过单纬带的 %d 格容量", height)}
		}
	}
	return nil
}

// connectedBufferedShelfSpecs 职责：由实际纬带派生长排和限跨度两种独立规格；使用：工作流备用枚举；边界：不启动、升档或替换原候选。
func connectedBufferedShelfSpecs(ctx context.Context, input *PreparedInput, groups []ConnectedInputGroup) []ConnectedCandidateSpec {
	height := connectedBufferedShelfRows(ctx, input)
	if height == 0 {
		return nil
	}
	specs := []ConnectedCandidateSpec{}
	seen := map[ConnectedInputGroup]bool{}
	for _, group := range groups {
		if seen[group] {
			continue
		}
		seen[group] = true
		for _, span := range []float64{0, math.Floor(float64(height) * .65)} {
			spec := ConnectedCandidateSpec{BufferedShelf: true, Limit: float64(height - 4), DenseSpan: span, DenseOrder: 3, LegacyInputs: group == ConnectedConcentratedInputs}
			specs = append(specs, spec)
		}
	}
	return specs
}

// connectedBufferedShelfRule 职责：标识完成行阵装配的真实候选；使用：终检日志和同档归约；边界：预置规格本身不构成规则证据。
const connectedBufferedShelfRule = "connected-buffered-shelf"

// connectedBufferedShelfProof 职责：核对候选终检时的实际行阵证据；使用：普通直连同档归约；边界：布局成功仍须由完整终检确认。
func connectedBufferedShelfProof(candidate FinalValidation) bool {
	for _, check := range candidate.data.logistics.Checks {
		if check.RuleID == connectedBufferedShelfRule && check.Status == "passed" {
			return true
		}
	}
	return false
}

// configureConnectedBufferedShelf 职责：向现有生产行装配传入完整工艺行阵和原生纬向限制；使用：单个普通缓存候选；边界：只改落位策略，原缓存、带臂、布线和球面验收沿用各自的已有实现。
func (b *builder) configureConnectedBufferedShelf(ctx context.Context, input *PreparedInput, spec ConnectedCandidateSpec) error {
	height := connectedBufferedShelfRows(ctx, input)
	if height == 0 || spec.Limit != float64(height-4) {
		return fmt.Errorf("缓存行阵缺少匹配的普通直连纬带")
	}
	if compactProductionLayout(ctx) || spec.SpatialRows {
		return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "普通缓存行阵不能与其它全场装箱策略叠加"}
	}
	policy := *b.policy
	policy.neighborPacking = false
	b.policy = &policy
	b.denseLatitudeSpan = spec.Limit
	b.denseSpatial, b.denseMaxSpan, b.denseSpatialOrder = true, spec.DenseSpan, spec.DenseOrder
	b.denseUnitOrder = func(ctx context.Context, units []denseSpatialUnit) ([]denseSpatialUnit, error) {
		// 生产实体外再留六格供边界路线调整；传送带仍受同一纬向路由限制。
		return b.connectedLargeShelfUnits(ctx, units, height-10, 2)
	}
	return nil
}

// connectedLargeShelfUnits 职责：按完整工艺块排入实际纬向预算；使用：大厂装配的独立行阵；边界：全量放不下则失败，不拆缓存、设施或已接驳的实体。
func (b *builder) connectedLargeShelfUnits(ctx context.Context, units []denseSpatialUnit, height, gap int) ([]denseSpatialUnit, error) {
	ordered, err := b.denseStationMaterialUnitOrder(ctx, units, false)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		a, c := bounds(ordered[i].entities)
		d, e := bounds(ordered[j].entities)
		return math.Ceil(c.y)-math.Floor(a.y) > math.Ceil(e.y)-math.Floor(d.y)
	})
	sizes := make([]surfaceBlockSize, len(ordered))
	lows := make([]vector, len(ordered))
	area, largest := 0, 0
	for i, unit := range ordered {
		lo, hi := bounds(unit.entities)
		lows[i] = vector{x: math.Floor(lo.x), y: math.Floor(lo.y)}
		w, h := int(math.Ceil(hi.x)-lows[i].x)+1, int(math.Ceil(hi.y)-lows[i].y)+1
		sizes[i] = surfaceBlockSize{width: w, height: h}
		area += (w + gap) * (h + gap)
		largest = max(largest, w)
	}
	bestScore := math.Inf(1)
	var best []surfacePackedBlock
	start := max(largest, int(math.Sqrt(float64(area))), (area+height-1)/height)
	for width := start; width <= min(int(float64(height)*b.policy.shape.MaxAspect), start*2); width += max(2, start/32) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		packing, w, h := packConnectedLargeShelves(sizes, width, height, gap)
		if packing == nil {
			continue
		}
		score := layoutShapeCost(b.policy.shape.PreferredAspect, float64(w*h), float64(max(w, h))/float64(min(w, h)))
		if score < bestScore {
			best, bestScore = packing, score
		}
	}
	if best == nil {
		return nil, &blueprint.Error{Code: "GEN_E_SURFACE_CAPACITY", Message: "普通直连工艺行阵无法放入当前纬向预算"}
	}
	panel := denseSpatialUnit{}
	for i, unit := range ordered {
		slot, low := best[i], lows[i]
		shift(unit.entities, float64(slot.x)-low.x, float64(slot.y)-low.y, 0)
		panel.entities = append(panel.entities, unit.entities...)
		panel.rows = append(panel.rows, unit.transportRows()...)
		panel.ports = append(panel.ports, unit.ports...)
	}
	appendUniqueRuleChecks(b, LogisticsCheck{RuleID: connectedBufferedShelfRule, Status: "passed", Message: "普通工艺机排与真实缓存按单纬带容量同向分区，保留逐边路由与共同终检"})
	return []denseSpatialUnit{panel}, nil
}

// packConnectedLargeShelves 职责：按已降序排列的高度回填每一排剩余宽度；使用：局部行阵宽度比较；边界：只生成块坐标，超出预算即报告该宽度无解。
func packConnectedLargeShelves(sizes []surfaceBlockSize, width, height, gap int) ([]surfacePackedBlock, int, int) {
	shelves := []surfaceShelfState{}
	placements := make([]surfacePackedBlock, len(sizes))
	w, h := 0, 0
	for i, size := range sizes {
		shelf := 0
		for shelf < len(shelves) && shelves[shelf].cursorX+gap+size.width > width {
			shelf++
		}
		if shelf == len(shelves) {
			y := h
			if y > 0 {
				y += gap
			}
			h = y + size.height
			if h > height || size.width > width {
				return nil, 0, 0
			}
			shelves = append(shelves, surfaceShelfState{shelfY: y, cursorX: -gap})
		}
		s := &shelves[shelf]
		x := s.cursorX + gap
		placements[i] = surfacePackedBlock{x: x, y: s.shelfY}
		s.cursorX = x + size.width
		w = max(w, s.cursorX)
	}
	return placements, w, h
}
