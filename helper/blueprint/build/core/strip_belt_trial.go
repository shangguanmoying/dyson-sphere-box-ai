package build

import (
	"context"

	"DysonSphereBox/helper/blueprint/build/placement"
)

// stripBeltTrialIndex 缓存一条接线开始时已经通过切平面规则的实体。其它工艺接线一旦提交便重建索引。
// 只给新增普通带和两个原开放端签发净空结果。可能用到喷涂、槽位或分流器短接豁免时走原完整预检。
type stripBeltTrialIndex struct {
	plane         *surfaceEncoding
	ids           map[*placed]int32
	world         map[*placed]placement.Vector
	before        map[*placed]*placed
	occupiedInput map[*placed]bool
	spans         ordinaryBeltSpanIndex
	obstacles     worldSpatialIndex
	boxes         []stripTrialBox
	selections    worldSpatialIndex
	gates         []stripTrialBox
}

type stripTrialBox struct {
	body *placed
	box  placement.Box
}

func (b *builder) newStripBeltTrialIndex(ctx context.Context) *stripBeltTrialIndex {
	if usesDenseBeltCollisions(ctx) || b.setting.EnableFlowMonitor || ctx.Err() != nil {
		return nil
	}
	if w, ok := ctx.Value(stripFieldWindowKey{}).(stripFieldWindow); ok && w.Period > 0 && ctx.Value(stripFieldSeamKey{}) == nil {
		return nil
	}
	// 原有的静态体、分拣器姿态、全部接线和动态带节点必须先合法；开放端本身尚待接驳时允许回到完整试排。
	if err := b.checkStripNewBelts(ctx); err != nil {
		return nil
	}
	catalog, err := placement.LoadCatalog()
	if err != nil {
		return nil
	}
	s := &stripBeltTrialIndex{plane: newPlanarRuleEncoding(), ids: make(map[*placed]int32, len(b.all)),
		world: make(map[*placed]placement.Vector, len(b.all)), before: map[*placed]*placed{}, occupiedInput: map[*placed]bool{}}
	for i, p := range b.all {
		if p.record.InputObjIdx >= 0 || p.record.OutputObjIdx >= 0 {
			// 原始编号可能来自外部记录，须交给完整编号和连接池规则解析。
			return nil
		}
		world, err := stripBeltWorld(p.a)
		if err != nil {
			return nil
		}
		s.world[p], s.ids[p] = world, int32(i)
		if p.input != nil {
			s.before[p] = p.input
			s.occupiedInput[p] = true
		}
		if p.output != nil && !surfaceIsBelt(p.record.ItemID) && p.record.OutputToSlot >= 1 && p.record.OutputToSlot <= 3 {
			s.occupiedInput[p.output] = true
		}
	}
	for _, p := range b.all {
		if ctx.Err() != nil {
			return nil
		}
		r := p.record
		w := s.world[p]
		if surfaceIsBelt(r.ItemID) {
			q := p
			if p.output != nil && surfaceIsBelt(p.output.record.ItemID) {
				q = p.output
				// 与原规则按建筑顺序由 output 回填 input 的顺序一致。
				s.before[q] = p
				s.occupiedInput[q] = true
			}
			s.spans.add(s.belt(s.ids[p], s.ids[q], w, s.world[q]))
			continue
		}
		if regionIsInserter(r.ItemID) {
			continue
		}
		shapes, err := catalog.Shapes(r.ItemID, r.ModelIndex)
		if err != nil {
			return nil
		}
		at := vector{w[0], w[1], w[2]}
		for _, c := range shapes {
			box, err := s.plane.colliderBox(at, r.Yaw, c)
			if err != nil {
				return nil
			}
			lo, hi := box.Bounds()
			s.obstacles.add(worldSpatialBounds(lo, hi, 3), len(s.boxes))
			s.boxes = append(s.boxes, stripTrialBox{p, box})
		}
		if r.ItemID == 2020 && usesStripBoard(ctx) {
			profile, err := catalog.SplitterProfile(r.ItemID, r.ModelIndex)
			if err != nil {
				return nil
			}
			box, err := s.plane.colliderBox(at, r.Yaw, profile.Selection)
			if err != nil {
				return nil
			}
			lo, hi := box.Bounds()
			s.selections.add(worldSpatialBounds(lo, hi, 3), len(s.gates))
			s.gates = append(s.gates, stripTrialBox{p, box})
		}
	}
	return s
}

func (s *stripBeltTrialIndex) belt(a, b int32, p, q placement.Vector) ordinaryBeltBounds {
	up := placement.Vector{0, .2, 0}
	return boundOrdinaryBelt(surfaceBeltSpan{indices: [2]int32{a, b}, ends: [2]placement.Vector{p.Add(up), q.Add(up)}})
}

// nearFacility 只扩大可能存在的三跳带口豁免。真正的槽号、朝向和附加通道仍由完整检查决定。
func (s *stripBeltTrialIndex) nearFacility(p, body *placed) bool {
	for _, upstream := range []bool{true, false} {
		at := p
		for hop := 0; at != nil && hop < 3; hop++ {
			if upstream {
				at = s.before[at]
			} else {
				at = at.output
			}
			if at == body {
				return true
			}
			if at != nil && !surfaceIsBelt(at.record.ItemID) {
				break
			}
		}
	}
	return false
}

// classify 用新增带的同一组物理量检查距离、非连接带段、建筑盒以及分流器选择体。
// known 为 false 时，调用方必须把真实实体追加到当前 builder 并执行完整规则。
func (s *stripBeltTrialIndex) classify(path []vector, source, target *placed) (valid, known bool) {
	if s == nil || len(path) < 2 || source != nil && source.output != nil || target != nil && s.occupiedInput[target] || source == target {
		return false, false
	}
	points := make([]placement.Vector, len(path))
	ids := make([]int32, len(path))
	for i, p := range path {
		v, err := stripBeltWorld(p)
		if err != nil {
			return false, false
		}
		points[i], ids[i] = v, -int32(i+1)
	}
	replaced := int32(-1)
	for _, end := range []struct {
		node *placed
		at   int
	}{{source, 0}, {target, len(path) - 1}} {
		if end.node == nil {
			continue
		}
		id, ok := s.ids[end.node]
		if !ok || s.world[end.node] != points[end.at] || !surfaceIsBelt(end.node.record.ItemID) {
			return false, false
		}
		ids[end.at] = id
	}
	if source != nil {
		replaced = ids[0]
	}
	var self ordinaryBeltSpanIndex
	uncertain := false
	// 正在延长的旧端点没有真实出带，撤去旧点占位；其余带段全部按原编号比较。
	checkSpan := func(i, j int) bool {
		a, b := points[i], points[j]
		dx, dy, dz := float32(a[0])-float32(b[0]), float32(a[1])-float32(b[1]), float32(a[2])-float32(b[2])
		if dx*dx+dy*dy+dz*dz > 5.3 {
			return false
		}
		span := s.belt(ids[i], ids[j], a, b)
		if hit, _, _ := s.spans.crossingExcept(span, replaced); hit >= 0 {
			return false
		}
		if hit, _, _ := self.crossing(span); hit >= 0 {
			return false
		}
		self.add(span)
		lo, hi := polarSpanBounds(span.span, surfaceBeltNodeRadius)
		blocked := s.selections.any(worldSpatialBounds(lo, hi, 3), func(k int) bool {
			g := s.gates[k]
			if g.box.SegmentDistanceSquared(span.span.ends[0], span.span.ends[1]) >= surfaceBeltNodeRadius*surfaceBeltNodeRadius-1e-6 {
				return false
			}
			if s.nearFacility(source, g.body) || s.nearFacility(target, g.body) {
				uncertain = true
				return false
			}
			return true
		})
		return !blocked
	}
	margin := placement.Vector{surfaceBeltNodeRadius, surfaceBeltNodeRadius, surfaceBeltNodeRadius}
	for i, p := range points {
		if i > 0 && !checkSpan(i-1, i) {
			return false, true
		}
		before, after := p, p
		hasIn, hasOut := false, false
		if i > 0 {
			before, hasIn = points[i-1], true
		} else if prev := s.before[source]; prev != nil && surfaceIsBelt(prev.record.ItemID) {
			before, hasIn = s.world[prev], true
		}
		if i+1 < len(points) {
			after, hasOut = points[i+1], true
		} else if target != nil && target.output != nil && surfaceIsBelt(target.output.record.ItemID) {
			after, hasOut = s.world[target.output], true
		}
		probe := s.plane.beltNodeProbe(p, before, after, hasIn && hasOut)
		blocked := s.obstacles.any(worldSpatialBounds(probe.center.Sub(margin), probe.center.Add(margin), 3), func(k int) bool {
			part := s.boxes[k]
			if !probe.overlapsBox(part.box) {
				return false
			}
			if part.body.record.ItemID == 2313 || s.nearFacility(source, part.body) || s.nearFacility(target, part.body) {
				uncertain = true
				return false
			}
			return true
		})
		if blocked {
			return false, true
		}
	}
	if target == nil && !checkSpan(len(points)-1, len(points)-1) {
		return false, true
	}
	return !uncertain, !uncertain
}
