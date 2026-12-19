package build

// 文件职责：在已存在的物料轨附近搜索少节点的接驳。固定点、设施与其它料轨沿用实际球面坐标。

import (
	"context"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
)

type refineryMallRibbonNode struct {
	point  vector
	order  int
	entity *placed
}

type refineryMallBeltObstacle struct {
	from, to *placed
	span     surfaceBeltSpan
}

type refineryMallRibbonScene struct {
	boxIndex, beltIndex worldSpatialIndex
	boxes               []placement.Box
	belts               []refineryMallBeltObstacle
}

// refineryMallRibbonScene 忽略本次替换的旧弧，真实相邻跨弧连接保留。
func (b *builder) refineryMallRibbonScene(ctx context.Context, proof *refineryMallTrackProof, run []*placed) (*refineryMallRibbonScene, error) {
	records := make([]blueprint.Building, len(b.all))
	for i, node := range b.all {
		records[i].LocalOffset = blueprint.Point{X: float32(node.a.x), Y: float32(node.a.y), Z: float32(node.a.z)}
	}
	world, err := proof.encoding.surfaceWorldPositions(records)
	if err != nil {
		return nil, err
	}
	skipped := map[*placed]bool{}
	for _, p := range run[1 : len(run)-1] {
		skipped[p] = true
	}
	byPlaced := map[*placed]int{}
	for i, p := range b.all {
		byPlaced[p] = i
	}
	result := &refineryMallRibbonScene{boxes: proof.boxes, boxIndex: proof.boxIndex}
	for i, p := range b.all {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		point := world[i]
		if refineryMallIsBelt(p) {
			if skipped[p] {
				continue
			}
			a := refineryMallWorldLift(proof.encoding, point)
			target := p
			if p != run[0] && refineryMallIsBelt(p.output) && !skipped[p.output] {
				target = p.output
			}
			c := refineryMallWorldLift(proof.encoding, world[byPlaced[target]])
			span := surfaceBeltSpan{ends: [2]placement.Vector{a, c}}
			low, high := polarSpanBounds(span, ordinaryBeltRadius)
			result.beltIndex.add(worldSpatialBounds(low, high, 4), len(result.belts))
			result.belts = append(result.belts, refineryMallBeltObstacle{p, target, span})
			continue
		}
	}
	return result, nil
}

func refineryMallWorldLift(encoding *surfaceEncoding, point vector) placement.Vector {
	p := placement.Vector{point.x, point.y, point.z}
	return p.Add(encoding.localUp(p).Scale(.2))
}

func (scene *refineryMallRibbonScene) clear(a, c placement.Vector, from, to *placed, strict bool) bool {
	span := surfaceBeltSpan{ends: [2]placement.Vector{a, c}}
	low, high := polarSpanBounds(span, ordinaryBeltRadius)
	cells := worldSpatialBounds(low, high, 4)
	if scene.boxIndex.any(cells, func(i int) bool {
		return scene.boxes[i].SegmentDistanceSquared(a, c) < ordinaryBeltRadius*ordinaryBeltRadius-1e-7
	}) {
		return false
	}
	if !strict {
		return true
	}
	return !scene.beltIndex.any(cells, func(i int) bool {
		existing := scene.belts[i]
		if from != nil && (existing.from == from || existing.to == from) || to != nil && (existing.from == to || existing.to == to) {
			return false
		}
		return surfaceSpanDistanceSquared(span, existing.span) < 4*ordinaryBeltRadius*ordinaryBeltRadius-1e-7
	})
}

// refineryMallRibbonRoute 允许在原带段两侧以分数格尝试直弧，最短路保持物料方向。
func (b *builder) refineryMallRibbonRoute(ctx context.Context, proof *refineryMallTrackProof, run []*placed, highestX float64) []vector {
	scene, err := b.refineryMallRibbonScene(ctx, proof, run)
	if err != nil {
		return nil
	}
	area := proof.encoding.areas[0]
	first, last := run[0], run[len(run)-1]
	nodes := []refineryMallRibbonNode{{first.a, 0, first}}
	seen := map[vector]bool{first.a: true, last.a: true}
	add := func(a vector, order int) {
		if a.x < 0 || a.y < 0 || a.z < 0 || a.x > min(highestX, float64(area.Width)-1) || a.y > float64(area.Height)-1 || seen[a] {
			return
		}
		seen[a] = true
		nodes = append(nodes, refineryMallRibbonNode{point: a, order: order})
	}
	for i := range len(run) - 1 {
		a, c := run[i].a, run[i+1].a
		for step, f := range []float64{0, .3333333333, .6666666667} {
			p := vector{a.x + f*(c.x-a.x), a.y + f*(c.y-a.y), a.z + f*(c.z-a.z)}
			order := i*3 + step + 1
			add(p, order)
			for _, d := range []float64{-.65, -.33, .33, .65} {
				add(vector{p.x + d, p.y, p.z}, order)
				add(vector{p.x, p.y + d, p.z}, order)
			}
			if p.z > 0 {
				add(vector{p.x, p.y, p.z - .28}, order)
			}
		}
	}
	nodes = append(nodes, refineryMallRibbonNode{last.a, len(run) * 3, last})
	records := make([]blueprint.Building, len(nodes))
	for i, n := range nodes {
		records[i].LocalOffset = blueprint.Point{X: float32(n.point.x), Y: float32(n.point.y), Z: float32(n.point.z)}
	}
	world, err := proof.encoding.surfaceWorldPositions(records)
	if err != nil {
		return nil
	}
	type state struct {
		steps, previous int
		cost            float64
	}
	best := make([]state, len(nodes))
	lifted := make([]placement.Vector, len(nodes))
	for i, p := range world {
		lifted[i] = refineryMallWorldLift(proof.encoding, p)
		best[i] = state{len(run), -1, math.Inf(1)}
	}
	best[0] = state{0, -1, 0}
	for to, target := range nodes[1:] {
		to++
		if ctx.Err() != nil {
			return nil
		}
		for from := to - 1; from >= 0; from-- {
			a := nodes[from]
			if a.order == target.order || best[from].steps >= len(run)-2 || best[from].steps+1 > best[to].steps {
				continue
			}
			delta := lifted[from].Sub(lifted[to])
			length := delta.Dot(delta)
			if length < .34*.34 || length > 5.24 {
				continue
			}
			cost := best[from].cost + math.Sqrt(length)
			if best[from].steps+1 == best[to].steps && cost >= best[to].cost {
				continue
			}
			if !scene.clear(lifted[from], lifted[to], a.entity, target.entity, !usesDenseBeltCollisions(ctx)) {
				continue
			}
			best[to] = state{best[from].steps + 1, from, cost}
		}
	}
	end := len(nodes) - 1
	if best[end].previous < 0 || best[end].steps+1 > len(run) {
		return nil
	}
	var result []vector
	for i := end; i >= 0; i = best[i].previous {
		result = append(result, nodes[i].point)
	}
	slices.Reverse(result)
	return result
}
