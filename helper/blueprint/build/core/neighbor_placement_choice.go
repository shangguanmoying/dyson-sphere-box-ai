package build

import (
	"context"
	"math"

	"DysonSphereBox/helper/blueprint"
)

// placementPose 保存平面刚体摆位会更改的值。两种布局共用真实实体、物流账和端口，仅比较接线前的摆放。
type placementPose struct {
	node        *placed
	a, b, cargo vector
	yaw, yaw2   float32
}
type neighborPlacement struct {
	poses  []placementPose
	turns  map[*transportRow]int
	checks []LogisticsCheck
}

func (b *builder) rememberNeighborPlacement(units []denseSpatialUnit) neighborPlacement {
	s := neighborPlacement{poses: make([]placementPose, len(b.all)), turns: map[*transportRow]int{}}
	for i, p := range b.all {
		s.poses[i] = placementPose{p, p.a, p.b, p.densityCargo.relative, p.record.Yaw, p.record.Yaw2}
	}
	for _, u := range units {
		for _, r := range u.transportRows() {
			s.turns[r] = r.quarterTurns
		}
	}
	if b.logistics != nil {
		s.checks = append([]LogisticsCheck(nil), b.logistics.Checks...)
	}
	return s
}

func (s neighborPlacement) restore(b *builder) {
	for _, v := range s.poses {
		p := v.node
		p.a, p.b, p.densityCargo.relative, p.record.Yaw, p.record.Yaw2 = v.a, v.b, v.cargo, v.yaw, v.yaw2
	}
	for r, turns := range s.turns {
		r.quarterTurns = turns
	}
	if b.logistics != nil {
		b.logistics.Checks = s.checks
	}
}

// predictedWiring 使用真实端口和生产区外供边估计接线路程，按每条物理线路计一次。
func (b *builder) predictedWiring() (float64, float64) {
	low, high := bounds(b.all)
	area := (math.Ceil(high.x) - math.Floor(low.x) + 1) * (math.Ceil(high.y) - math.Floor(low.y) + 1)
	wire := 0.
	for _, r := range b.transportRoutingRoutes() {
		a, c := r.transportSource(), r.end
		if c == nil && r.to != nil {
			c = r.to.inputEndpoint(r.edge.ItemID, r.inputRole)
		}
		if a != nil && c != nil {
			wire += math.Abs(a.a.x-c.a.x) + math.Abs(a.a.y-c.a.y) + math.Abs(a.a.z-c.a.z)
		} else if c != nil && r.from == nil {
			wire += math.Max(0, c.a.x-low.x) + 4
		} else if a != nil && r.to == nil {
			wire += math.Max(0, a.a.x-low.x) + 4
		}
	}
	return area, wire
}

// placeProductionUnits 把邻接排与原轮廓排放到同一实体基线上比较。邻接排须同时不增包络和估算走线，
// 或在原候选确实不能摆放时作为独立方案通过，后续仍完成真实路由和终态几何审计。
func (b *builder) placeProductionUnits(ctx context.Context, units []denseSpatialUnit, limit float64) ([]denseSpatialUnit, error) {
	if b.denseFlyBlackbox != nil && b.denseFlyBlackbox.localSupplyCells && b.policy.density == densityStandard {
		if machines, _ := ctx.Value(generationWorkloadKey{}).(int); machines >= b.policy.search.LargeLayoutThreshold {
			return b.placeFlySupplyCellShelves(ctx, units, limit)
		}
	}
	if compactProductionLayout(ctx) {
		// 保持附属门独立，先由实体轮廓排主体，再找可用接线位置。
		return units, b.placeDenseSpatialUnits(ctx, units, limit)
	}
	original := func() ([]denseSpatialUnit, error) {
		ordered := units
		var err error
		if b.denseUnitOrder != nil {
			ordered, err = b.denseUnitOrder(ctx, ordered)
			if err != nil {
				return nil, err
			}
		}
		return ordered, b.placeDenseSpatialUnits(ctx, ordered, limit)
	}
	root, _ := ctx.Value(densityPolarRootKey{}).(bool)
	if b.policy.contourPacking {
		if len(units) <= smallPackingMaxUnits && !root {
			placed, err := b.placeNeighborUnits(ctx, units, limit)
			if err != nil {
				return nil, err
			}
			if placed {
				// 整数轮廓用于筛选朝向；已选位置再用实际静态盒、运动臂盒和端口净空靠拢。
				return units, b.compactDenseSpatialUnits(ctx, units, denseLatitudeHeightLimit(ctx, limit))
			}
		}
		return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "有限工序没有可用的独立轮廓落点"}
	}
	if !b.policy.neighborPacking || len(units) < 4 || len(units) > 512 || root {
		return original()
	}
	initial := b.rememberNeighborPlacement(units)
	placed, err := b.placeNeighborUnits(ctx, units, limit)
	if err != nil {
		return nil, err
	}
	if !placed {
		return original()
	}
	if err := checkLayoutOutline(len(b.all), func(i int) [2]float64 { return [2]float64{b.all[i].a.x, b.all[i].a.y} }); err != nil {
		initial.restore(b)
		return original()
	}
	nearArea, nearWire := b.predictedWiring()
	near := b.rememberNeighborPlacement(units)
	initial.restore(b)
	ordered, err := original()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		domain, ok := err.(*blueprint.Error)
		if !ok || domain.Code != "GEN_E_DENSITY_LAYOUT" && domain.Code != "GEN_E_LAYOUT" {
			return nil, err
		}
	} else {
		area, wire := b.predictedWiring()
		if nearArea > area || nearWire > wire || nearArea == area && nearWire == wire {
			return ordered, nil
		}
	}
	near.restore(b)
	return units, nil
}
