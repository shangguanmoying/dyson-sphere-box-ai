package build

import (
	"context"
	"fmt"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/density"
)

// thinNeighborhoodCargoRuns 只重采样固定球面锚点上的独占直段。
// 试排前后由同一个原版货物采样器比较保护段的累计整数距离。
func (b *builder) thinNeighborhoodCargoRuns(ctx context.Context) error {
	frame := b.connectedPowerEncoding
	if frame == nil || frame.planar || len(frame.areas) != 1 || frame.rootCoordinates ||
		len(frame.longitudeScales) != 0 || frame.relocation != nil {
		return nil
	}
	routes := b.transportRoutingRoutes()
	protected := b.transportShortcutProtected(ctx, routes)
	if protected == nil {
		return ctx.Err()
	}
	for _, line := range b.machineLines {
		for _, p := range line.all {
			protected[p] = true
		}
	}
	for _, route := range append(append([]*transportRoute{}, b.byproductPriorityRoutes()...), b.productionBufferRoutes()...) {
		for _, p := range route.path {
			protected[p] = true
		}
		for _, p := range route.sharedPath {
			protected[p] = true
		}
	}
	protectHubCoaterBelts(b.all, protected)
	incoming := make(map[*placed][]*placed)
	for _, p := range b.all {
		if surfaceIsBelt(p.record.ItemID) && p.output != nil && surfaceIsBelt(p.output.record.ItemID) {
			incoming[p.output] = append(incoming[p.output], p)
		}
		if surfaceIsBelt(p.record.ItemID) && (p.input != nil || p.output == nil || !surfaceIsBelt(p.output.record.ItemID)) {
			protected[p] = true
		}
	}
	for _, p := range b.all {
		if surfaceIsBelt(p.record.ItemID) && len(incoming[p]) != 1 {
			protected[p] = true
		}
	}
	// 锚点两侧保留两节，另保留各段首尾邻居用于独立采样比较。
	for range 2 {
		next := make(map[*placed]bool)
		for p := range protected {
			if p == nil || !surfaceIsBelt(p.record.ItemID) {
				continue
			}
			next[p.output] = true
			for _, before := range incoming[p] {
				next[before] = true
			}
		}
		for p := range next {
			protected[p] = true
		}
	}
	removed := make(map[*placed]bool)
	saved := make(map[*placed]placed)
	originalAll := b.all
	runs, eligible := 0, 0
	committed := false
	defer func() {
		if !committed {
			for ptr, old := range saved {
				*ptr = old
			}
			b.all = originalAll
		}
	}()
	for _, route := range routes {
		path := route.path
		for i := 1; i+3 < len(path); {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			free := func(k int) bool {
				p := path[k]
				_, moved := saved[p]
				return p != nil && !protected[p] && !removed[p] && !moved && p.owner == -1 && p.input == nil &&
					len(incoming[p]) == 1 && surfaceIsBelt(p.record.ItemID)
			}
			if !free(i) || path[i-1].output != path[i] {
				i++
				continue
			}
			end := i
			for end+2 < len(path) && free(end+1) && path[end].output == path[end+1] &&
				path[end+1].record.ItemID == path[i].record.ItemID &&
				(end == i || neighborhoodStraight(path[i].a, path[end].a, path[end+1].a)) {
				end++
			}
			if end-i < 2 || path[end].output != path[end+1] {
				i = end + 1
				continue
			}
			eligible++
			replacement := neighborhoodPhaseReplacement(ctx, frame, path[i-1:end+2])
			if len(replacement) == 0 {
				i = end + 1
				continue
			}
			old := path[i : end+1]
			kept := append(slices.Clone(old[:len(replacement)-1]), old[len(old)-1])
			for j, p := range kept[:len(kept)-1] {
				saved[p] = *p
				p.a, p.b = replacement[j], replacement[j]
				connect(p, kept[j+1])
			}
			for _, p := range old[len(replacement)-1 : len(old)-1] {
				removed[p] = true
			}
			runs++
			i = end + 2
		}
	}
	if len(removed) == 0 {
		return nil
	}
	b.all = slices.DeleteFunc(slices.Clone(b.all), func(p *placed) bool { return removed[p] })
	records, _, _, err := b.records()
	if err != nil {
		return err
	}
	if err = frame.applyRecords(b.all, records); err != nil {
		return err
	}
	for _, rule := range []RuleKind{RuleReferences, RulePastedSlots, RuleBeltDistance, RuleBeltCrossings, RuleBeltBuildingOccupancy} {
		if _, err = executePlanetRule(ctx, rule, Request{}, frame, records); err != nil {
			// 保留原几何，再由同一个候选完成共同终检。
			return ctx.Err()
		}
	}
	for _, ref := range b.neighborhoodPhasePaths(routes) {
		*ref = withoutDenseRouteCorners(*ref, removed)
	}
	for p := range removed {
		delete(frame.byBuilding, p)
	}
	frame.plan.Bands[0].BuildingCount = len(b.all)
	committed = true
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{
		RuleID: "neighborhood-cargo-phase", Status: "passed",
		Message: fmt.Sprintf("核对 %d 段独占直带，%d 段保持保护端的原版货物样本长度并减少 %d 个带节点", eligible, runs, len(removed)),
	})
	return nil
}

// neighborhoodPhasePaths 更新共同最终验证消费的所有路线切片。
func (b *builder) neighborhoodPhasePaths(routes []*transportRoute) []*[]*placed {
	refs := b.transportPathEvidence()
	seen := make(map[*[]*placed]bool, len(refs))
	for _, ref := range refs {
		seen[ref] = true
	}
	add := func(ref *[]*placed) {
		if !seen[ref] {
			seen[ref] = true
			refs = append(refs, ref)
		}
	}
	addRoute := func(r *transportRoute) {
		if r == nil {
			return
		}
		add(&r.path)
		add(&r.sharedPath)
	}
	for _, r := range routes {
		addRoute(r)
	}
	for _, line := range b.machineLines {
		add(&line.all)
		add(&line.output)
		for i := range line.inputs {
			add(&line.inputs[i])
		}
		for i := range line.outputs {
			add(&line.outputs[i])
		}
	}
	if plan := b.denseMaterialNetworks; plan != nil {
		for _, group := range plan.groups {
			for i := range group.tracks {
				add(&group.tracks[i])
			}
			add(&group.intake)
			for _, tap := range group.taps {
				add(&tap.mainPrefix)
			}
		}
		for _, r := range plan.physical {
			addRoute(r)
		}
		for _, r := range plan.canonical {
			addRoute(r)
		}
	}
	if plan := b.denseStationSprayNetwork; plan != nil {
		for _, group := range plan.groups {
			add(&group.chain)
			addRoute(group.physical)
		}
	}
	return refs
}

func neighborhoodStraight(a, m, z vector) bool {
	ab, bc := vector{m.x - a.x, m.y - a.y, m.z - a.z}, vector{z.x - m.x, z.y - m.y, z.z - m.z}
	cross := math.Abs(ab.x*bc.y-ab.y*bc.x) + math.Abs(ab.x*bc.z-ab.z*bc.x) + math.Abs(ab.y*bc.z-ab.z*bc.y)
	return ab.x*bc.x+ab.y*bc.y+ab.z*bc.z > 0 && cross < 1e-7
}

func neighborhoodPhaseReplacement(ctx context.Context, frame *surfaceEncoding, path []*placed) []vector {
	old := make([]vector, len(path))
	item, model := path[0].record.ItemID, path[0].record.ModelIndex
	for i, p := range path {
		if p.record.ItemID != item || p.record.ModelIndex != model {
			return nil
		}
		old[i] = p.a
	}
	want, ok := neighborhoodNativeDistance(frame, old, item, model, false)
	if !ok {
		return nil
	}
	first, last := old[1], old[len(old)-2]
	length := math.Hypot(math.Hypot(last.x-first.x, last.y-first.y), (last.z-first.z)*1.06)
	if length < 2 {
		return nil
	}
	// 调整未占用节点的分数格相位，以接续原版半段整数取样。
	at := func(f float64) vector {
		return vector{first.x + f*(last.x-first.x), first.y + f*(last.y-first.y), first.z + f*(last.z-first.z)}
	}
	for segments := max(1, int(math.Ceil(length*planarGridLength/2.24))); segments < len(old)-3; segments++ {
		if ctx.Err() != nil {
			return nil
		}
		var nearest []vector
		gap := math.MaxInt
		for _, shift := range []float64{0, .035, -.035, .07, -.07, .105, -.105, .14, -.14, .19, -.19, .24, -.24} {
			for _, mode := range []int{0, 1, 2} {
				candidate := []vector{old[0], first}
				for i := 1; i < segments; i++ {
					t := float64(i) / float64(segments)
					extra := shift
					switch mode {
					case 1:
						if i%2 == 0 {
							extra = -extra
						}
					case 2:
						extra *= math.Sin(2 * math.Pi * t)
					}
					t += extra / length
					candidate = append(candidate, at(t))
				}
				candidate = append(candidate, last, old[len(old)-1])
				if count, ok := neighborhoodNativeDistance(frame, candidate, item, model, true); ok {
					if count == want {
						return candidate[1 : len(candidate)-1]
					}
					if d := absInt(count - want); d < gap {
						nearest, gap = candidate, d
					}
				}
				if shift == 0 {
					break
				}
			}
		}
		if gap == math.MaxInt || gap > 6 || segments < 2 {
			continue
		}
		// 在已合法的整数距离附近逐个调整未占用节点。
		denom := math.Pow(last.x-first.x, 2) + math.Pow(last.y-first.y, 2) + math.Pow(last.z-first.z, 2)
		for pass := 0; pass < 2; pass++ {
			start := gap
			for i := 2; i < len(nearest)-2; i++ {
				p := nearest[i]
				f := ((p.x-first.x)*(last.x-first.x) + (p.y-first.y)*(last.y-first.y) + (p.z-first.z)*(last.z-first.z)) / denom
				for _, move := range []float64{.028, -.028, .056, -.056, .084, -.084, .112, -.112} {
					nearest[i] = at(f + move/length)
					count, ok := neighborhoodNativeDistance(frame, nearest, item, model, true)
					if !ok || absInt(count-want) >= gap {
						nearest[i] = p
						continue
					}
					gap = absInt(count - want)
					if gap == 0 {
						return nearest[1 : len(nearest)-1]
					}
					break
				}
			}
			if gap == start {
				break
			}
		}
	}
	return nil
}

func neighborhoodNativeDistance(frame *surfaceEncoding, points []vector, item, model int16, newSpan bool) (int, bool) {
	records := make([]blueprint.Building, len(points))
	for i, p := range points {
		r := &records[i]
		r.Index, r.ItemID, r.ModelIndex = int32(i), item, model
		r.InputObjIdx, r.OutputObjIdx = -1, int32(i+1)
		r.OutputToSlot = 1
		r.LocalOffset = blueprint.Point{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)}
	}
	records[len(records)-1].OutputObjIdx = -1
	world, err := frame.surfaceWorldPositions(records)
	if err != nil {
		return 0, false
	}
	positions := make([]density.CargoPoint, len(world))
	for i, p := range world {
		positions[i] = density.CargoPoint{p.x, p.y, p.z}
		if newSpan && i > 1 && i < len(world)-1 {
			q := world[i-1]
			d := math.Hypot(math.Hypot(p.x-q.x, p.y-q.y), p.z-q.z)
			if d < .42 || d > 2.24 {
				return 0, false
			}
		}
	}
	distance, err := density.LinearChainSampleDistance(positions)
	return distance, err == nil
}
