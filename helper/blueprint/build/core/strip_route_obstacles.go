package build

import (
	"context"

	buildgeometry "DysonSphereBox/helper/blueprint/build/geometry"
	"DysonSphereBox/helper/blueprint/build/placement"
)

// stripRouteObstacles 缓存一次接带前已固定的带段与机器盒。新线只连接开放端，旧带段保持原有编号。
// 预筛只排除可证明的冲突，实际采用的路线仍需通过完整的切平面与球面检查。
type stripRouteObstacles struct {
	plane    *surfaceEncoding
	ids      map[*placed]int32
	belts    ordinaryBeltSpanIndex
	occupied worldSpatialIndex
	boxes    []placement.Box
	trial    *stripBeltTrialIndex
}

func (b *builder) stripRouteObstacles(ctx context.Context) (*stripRouteObstacles, error) {
	if usesDenseBeltCollisions(ctx) {
		return nil, nil
	}
	catalog, err := placement.LoadCatalog()
	if err != nil {
		return nil, err
	}
	index := &stripRouteObstacles{plane: newPlanarRuleEncoding(), ids: make(map[*placed]int32, len(b.all))}
	linked := make(map[*placed]bool)
	for i, entity := range b.all {
		index.ids[entity] = int32(i)
		if surfaceIsBelt(entity.record.ItemID) {
			for _, neighbor := range [2]*placed{entity.input, entity.output} {
				if neighbor != nil && !surfaceIsBelt(neighbor.record.ItemID) {
					linked[neighbor] = true
				}
			}
		}
	}
	for _, entity := range b.all {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		r := entity.record
		if surfaceIsBelt(r.ItemID) {
			next := entity.output
			if next != nil && surfaceIsBelt(next.record.ItemID) {
				nextID, exists := index.ids[next]
				if !exists {
					return nil, stripFactoryError("固定传送带连接到了装配区域外")
				}
				a, err := stripBeltWorld(entity.a)
				if err != nil {
					return nil, err
				}
				c, err := stripBeltWorld(next.a)
				if err != nil {
					return nil, err
				}
				index.belts.add(index.span(index.ids[entity], nextID, a, c))
			}
			continue
		}
		// 仅物理上没有直接带口的生产机和感应塔可以在这里排除。喷涂、物流塔和分流口由完整规则判定。
		if linked[entity] || r.RecipeID <= 0 && r.ItemID != 2201 {
			continue
		}
		shapes, err := catalog.Shapes(r.ItemID, r.ModelIndex)
		if err != nil {
			return nil, err
		}
		point, err := stripBeltWorld(entity.a)
		if err != nil {
			return nil, err
		}
		for _, shape := range shapes {
			box, err := index.plane.colliderBox(vector{point[0], point[1], point[2]}, r.Yaw, shape)
			if err != nil {
				return nil, err
			}
			low, high := box.Bounds()
			index.occupied.add(worldSpatialBounds(low, high, 3), len(index.boxes))
			index.boxes = append(index.boxes, box)
		}
	}
	return index, nil
}

// stripBeltWorld 先按蓝图坐标的单精度舍入，再走正式切平面转换，临界距离与编码记录一致。
func stripBeltWorld(point vector) (placement.Vector, error) {
	grid := vector{float64(float32(point.x)), float64(float32(point.y)), float64(float32(point.z))}
	return planarWorldPoint(grid, buildgeometry.BaseLift)
}

func (s *stripRouteObstacles) span(first, last int32, p, q placement.Vector) ordinaryBeltBounds {
	return boundOrdinaryBelt(surfaceBeltSpan{indices: [2]int32{first, last}, ends: [2]placement.Vector{
		p.Add(s.plane.localUp(p).Scale(.2)), q.Add(s.plane.localUp(q).Scale(.2)),
	}})
}

func (s *stripRouteObstacles) conflicts(path []vector, first, last *placed) bool {
	if s == nil || len(path) < 2 {
		return false
	}
	before, err := stripBeltWorld(path[0])
	if err != nil {
		return false
	}
	a, exists := s.ids[first]
	if !exists {
		a = -1
	}
	var previous placement.Vector
	margin := placement.Vector{surfaceBeltNodeRadius, surfaceBeltNodeRadius, surfaceBeltNodeRadius}
	for i := 1; i < len(path); i++ {
		point, err := stripBeltWorld(path[i])
		if err != nil {
			return false
		}
		b := -int32(i + 1)
		if i == len(path)-1 && last != nil {
			if endpoint, found := s.ids[last]; found {
				b = endpoint
			}
		}
		if hit, _, _ := s.belts.crossing(s.span(a, b, before, point)); hit >= 0 {
			return true
		}
		if i > 1 {
			probe := s.plane.beltNodeProbe(before, previous, point, true)
			cells := worldSpatialBounds(probe.center.Sub(margin), probe.center.Add(margin), 3)
			if s.occupied.any(cells, func(n int) bool { return probe.overlapsBox(s.boxes[n]) }) {
				return true
			}
		}
		previous, before, a = before, point, b
	}
	return false
}
