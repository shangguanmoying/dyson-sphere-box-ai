package build

// 文件职责：用错轴接缝接通同一四件塔组的两对真实机器排，跨组交替放置塔头。

import (
	"context"
	"math"
	"slices"
)

const lowerColliderKind = "production-stations-collider-offset-racks"

type lowerColliderKey struct{}

func isLowerCollider(ctx context.Context) bool {
	ok, _ := ctx.Value(lowerColliderKey{}).(bool)
	return ok
}

func planLowerColliders(input *PreparedInput) (packedColliderPlan, bool) {
	plan, ok := planSharedColliders(input)
	// 四个塔组才有足够的纵向跨度满足公共近方形包络。
	return plan, ok && !input.request.Setting.UseMixed && plan.collider.MachineCount/sharedColliderCount >= 4
}

// joinOffsetColliderRacks 保留两对 12 台物理排和首个喷涂头。错轴接缝连接等序纯料槽，三个带头保持分隔。
func (b *builder) joinOffsetColliderRacks(first, second *line, entities []*placed) {
	const offsetY = 2
	const seamGap = 5.9
	x := first.machines[len(first.machines)-2].a.x - first.machines[0].a.x + sharedColliderPitch + seamGap
	shift(entities, x, offsetY, 0)
	exitX := first.machines[len(first.machines)-1].a.x + 2.8
	entryX := second.machines[0].a.x - 3.8
	discard := map[*placed]bool{}
	for item, source := range first.inputs {
		target := second.inputs[item]
		// 下游接驳保留 x=4 的引带和首取样锚点。
		for _, belt := range target[:4] {
			discard[belt] = true
		}
		target = target[4:]
		before := len(b.all)
		last := source[len(source)-1]
		b.joinCompactColliderBelts(last, target[0], vector{exitX, last.a.y, 0}, vector{entryX, target[0].a.y, 0})
		first.inputs[item] = append(append(source, b.all[before:]...), target...)
	}
	b.all = slices.DeleteFunc(b.all, func(entity *placed) bool { return discard[entity] })
	first.machines = append(first.machines, second.machines...)
}

// connectLowerHeavyPorts 从外到内嵌套四条单件带，远端进带占最外侧。各塔口与集装机引带保留真实端点。
func (b *builder) connectLowerHeavyPorts(ports, feeds [4]*placed) {
	for i, to := range feeds {
		from := ports[i]
		x := to.a.x - (4.55 - 1.22*float64(i))
		y := from.a.y
		var bends []vector
		if i == 3 {
			y = from.a.y - .7
			bends = append(bends, vector{from.a.x, y, 0})
		}
		bends = append(bends, vector{x, y, 0}, vector{x, to.a.y, 0})
		b.joinCompactColliderBelts(from, to, bends...)
	}
}

// joinLowerStraightReturn 按原版米制带距分割等高等纬长段，保留实际汇点和两侧取放带。
func (b *builder) joinLowerStraightReturn(from, to *placed) {
	a, z := from.a, to.a
	if a.y != z.y || a.z != z.z {
		b.joinCompactColliderBelts(from, to)
		return
	}
	length := math.Abs(z.x-a.x) * planarGridLength * (1 + a.z*1.3333333/200)
	segments := max(1, int(math.Ceil(length/(math.Sqrt(5.3)-.004))))
	previous := from
	for i := 1; i < segments; i++ {
		x := a.x + (z.x-a.x)*float64(i)/float64(segments)
		belt := b.make(2003, x, a.y, a.z)
		connect(previous, belt)
		previous = belt
	}
	connect(previous, to)
}

// placeLowerColliderCells 将相邻塔头放在连续双排的相反端，交错的炉区共享纵向包络。
func placeLowerColliderCells(cells [][]*placed, shortFront bool) {
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, entity := range cells[0] {
		if entity.record.ItemID == 2310 {
			minX, maxX = min(minX, entity.a.x), max(maxX, entity.a.x)
			minY, maxY = min(minY, entity.a.y), max(maxY, entity.a.y)
		}
	}
	spacing, overlap := 20., 0.
	if shortFront {
		spacing, overlap = 19.65, 5.9
	}
	for i, cell := range cells {
		x, y := 0., float64(i)*spacing
		if i%2 == 1 {
			rotatePlacedQuarter(cell, 2)
			x, y = minX+maxX-overlap, y+minY+maxY
		}
		shift(cell, x, y, 0)
	}
}
