package build

// 文件职责：为相邻对撞机用真实的左右向槽和同料货运端点共同收货。

import (
	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
	"context"
	"math"
	"slices"
	"sort"
)

const transferColliderKind = "production-stations-collider-transfer"

type transferColliderKey struct{}

func colliderTransferEnabled(ctx context.Context) bool {
	enable, _ := ctx.Value(transferColliderKey{}).(bool)
	return enable
}

// colliderDropSlot 按出货臂的修正方向与纵向试排选择原型槽。
func colliderDropSlot(model machineDirectPrototype, m *placed, side, direction, rank int) (rackSlot, bool) {
	var slots []rackSlot
	for index, slot := range model.slots[int(m.record.Yaw/90)] {
		if float64(direction)*slot.dx > .99 && math.Abs(slot.dy) < .03 {
			slots = append(slots, rackSlot{index, slot})
		}
	}
	if rank >= len(slots) {
		return rackSlot{}, false
	}
	// 朝向面对内轨的一边记为正。
	sign := float64(1 - 2*side)
	sort.SliceStable(slots, func(i, j int) bool { return sign*slots[i].y > sign*slots[j].y })
	return slots[rank], true
}

// colliderTransferDrop 将两台相邻机器对着单一纯料支轨的两个取放点。
// 相邻机器的碰撞盒、取放臂和每一段货路由原规则校验。
func (b *builder) colliderTransferDrop(model machineDirectPrototype, left, right *placed, side int, item int) ([]*placed, error) {
	sign := float64(1 - 2*side)
	gapX := (left.a.x + right.a.x) / 2
	taps := make([]*placed, 2)
	for i, m := range []*placed{left, right} {
		dir := 1 - 2*i
		rank := 1 - i
		slot, ok := colliderDropSlot(model, m, side, dir, rank)
		if !ok {
			return nil, packedColliderError("共享回货缺相向实体槽")
		}
		origin := vector{x: m.a.x + slot.x, y: m.a.y + slot.y}
		anchor := vector{x: gapX, y: origin.y + .31*sign*float64(2*i-1)}
		tap := b.make(2003, anchor.x, anchor.y, anchor.z)
		b.makeMachineDirectArm(m, tap, origin, anchor, machineDirectYaw(float64(dir), 0),
			machineDirectYaw(anchor.x-origin.x, anchor.y-origin.y), slot.index, -1, 1, item)
		taps[i] = tap
	}
	b.joinCompactColliderBelts(taps[0], taps[1])
	return taps, nil
}

// colliderTransferReturns 每四台用一根对向支轨合入中置单件成品带。
func (b *builder) colliderTransferReturns(l *line, sparseRails bool) ([]sharedColliderReturn, error) {
	models, err := b.machineDirectPrototypes([]int{l.info.MachineID})
	if err != nil {
		return nil, err
	}
	item := l.recipe.Results[0]
	low, high := l.machines[0].a.y, l.machines[1].a.y
	first := len(b.all)
	y := (low + high) / 2
	var junctions []*placed
	for index := 0; index < len(l.machines); index += 4 {
		left, right := l.machines[index], l.machines[index+2]
		low, high := left.a.y, l.machines[index+1].a.y
		junction := b.make(2003, (left.a.x+right.a.x)/2+.5, (low+high)/2, .85)
		junctions = append(junctions, junction)
		for side := range 2 {
			taps, err := b.colliderTransferDrop(models[0], l.machines[index+side], l.machines[index+side+2], side, item)
			if err != nil {
				return nil, err
			}
			near := taps[1]
			upward := vector{x: near.a.x, y: low + 4.4, z: .45}
			if side == 1 {
				upward.y = high - 4.4
			}
			b.joinCompactColliderBelts(near, junction, upward)
		}
	}
	tail := b.make(2003, 0, y, 2.6)
	b.joinCompactColliderBelts(junctions[0], tail, vector{5, y, 2.6})
	for i := 1; i < len(junctions); i++ {
		if sparseRails {
			b.joinLowerStraightReturn(junctions[i], junctions[i-1])
		} else {
			b.joinCompactColliderBelts(junctions[i], junctions[i-1])
		}
	}
	var members []*placed
	for _, entity := range b.all[first:] {
		if surfaceIsBelt(entity.record.ItemID) {
			members = append(members, entity)
		}
	}
	return []sharedColliderReturn{{end: tail, members: members}}, nil
}

// selectColliderTransferReturns 使两种回货模式共用外供、炉和配平。
func (b *builder) selectColliderTransferReturns(ctx context.Context, l *line) ([]sharedColliderReturn, error) {
	if colliderTransferEnabled(ctx) {
		return b.colliderTransferReturns(l, false)
	}
	r, err := b.sharedColliderReturns(l)
	return slices.Clone(r[:]), err
}

// matchesColliderTransferPickup 校验非零偏移的四件重氢取点落于真实白爪端点。
// 取料顺序、整条轨道的喷涂与流量另由公共规则核验。
func (g *packedColliderNetwork) matchesColliderTransferPickup(arm blueprint.Building) bool {
	actual, err := g.sampler.ResolveAt(arm.InputObjIdx, int(arm.InputOffset))
	if err != nil {
		return false
	}
	p := g.world[arm.Index]
	point := placement.Vector{p.x, p.y, p.z}
	expected := point.Add(g.frame.localUp(point).Scale(.15))
	delta := placement.Vector(actual.Position).Sub(expected)
	return delta.Dot(delta) <= referenceCargoTolerance*referenceCargoTolerance+1e-7
}
