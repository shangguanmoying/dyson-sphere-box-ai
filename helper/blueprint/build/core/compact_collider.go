package build

// 文件职责：装配紧凑对撞机的向内回货带和立体短接。使用：实体集装紧凑候选。边界：逐槽、球面净空与吞吐走公共终检。

import (
	"math"
	"slices"
)

// 紧凑双排的机距和带段采样步长使用细格，正式上限由球面距离规则核验。
const (
	compactColliderPitch    = 5.5
	compactColliderBeltStep = 1.78
)

// buildCompactColliderReturns 从两排机器的朝内侧槽就地回货。北轨绕过封闭的原料带末端接入南轨，回到同一个单件塔入口。
func (b *builder) buildCompactColliderReturns(l *line) error {
	prototypes, err := b.machineDirectPrototypes([]int{l.info.MachineID})
	if err != nil {
		return err
	}
	north := l.machines[1].a.y
	returnY := [2]float64{4.35, north - 4.35}
	inward := [2]float64{1, -1}
	var taps [2][]*placed
	var members []*placed
	for i, machine := range l.machines {
		side := i % 2
		chosen := rackSlot{index: -1}
		for id, slot := range prototypes[0].slots[int(machine.record.Yaw/90)] {
			if slot.dx < .99 || math.Abs(slot.dy) > .03 {
				continue
			}
			if chosen.index < 0 || (slot.y > chosen.y) == (side == 0) {
				chosen = rackSlot{id, slot}
			}
		}
		if chosen.index < 0 {
			return packedColliderError("缺少向内回货的实体侧槽")
		}
		port := vector{x: machine.a.x + chosen.x, y: machine.a.y + chosen.y}
		x := machine.a.x + 2.92
		drop := b.make(2003, x, port.y+.32*inward[side], 0)
		junction := b.make(2003, x, returnY[side], 0)
		connect(drop, junction)
		b.makeMachineDirectArm(machine, drop, port, drop.a, 90, machineDirectYaw(drop.a.x-port.x, drop.a.y-port.y), chosen.index, -1, 1, l.recipe.Results[0])
		members = append(members, drop, junction)
		taps[side] = append(taps[side], junction)
	}
	south := b.buildCompactColliderReturnTrack(taps[0], true, vector{0, returnY[0], 0}, &members)
	wrapX := taps[1][len(taps[1])-1].a.x + 1.5
	northEnd := b.buildCompactColliderReturnTrack(taps[1], false, vector{wrapX, returnY[1], 0}, &members)
	begin := len(b.all)
	b.joinCompactColliderBelts(northEnd, taps[0][len(taps[0])-1], vector{wrapX, returnY[0], 0})
	members = append(members, b.all[begin:]...)
	outlet := b.make(2003, 0, -5, 0)
	begin = len(b.all)
	b.joinCompactColliderBelts(south, outlet)
	members = append(members, b.all[begin:]...)
	l.outputs[0] = append([]*placed{outlet}, members...)
	l.output, l.colliderCorridor = l.outputs[0], true
	return nil
}

// buildCompactColliderReturnTrack 补齐同一回货轨的实际带段。调用方传入机器顺序的汇入口并保留各汇入口的原始身份。
func (b *builder) buildCompactColliderReturnTrack(taps []*placed, reverseOrder bool, end vector, members *[]*placed) *placed {
	ordered := slices.Clone(taps)
	if reverseOrder {
		slices.Reverse(ordered)
	}
	tail := b.make(2003, end.x, end.y, end.z)
	begin := len(b.all)
	ordered = append(ordered, tail)
	for i := 1; i < len(ordered); i++ {
		b.joinCompactColliderBelts(ordered[i-1], ordered[i])
	}
	*members = append(append(*members, tail), b.all[begin:]...)
	return tail
}

// joinCompactColliderBelts 以实际高度对折线分段，连接紧凑候选的两个实物带端点。球面距离和所有占用仍由最终规则判定。
func (b *builder) joinCompactColliderBelts(start, end *placed, bends ...vector) {
	points := append(append([]vector{start.a}, bends...), end.a)
	tail := start
	for i := 1; i < len(points); i++ {
		from, to := points[i-1], points[i]
		if from == to {
			continue
		}
		dx, dy := to.x-from.x, to.y-from.y
		dz := (to.z - from.z) * 1.3333333 / planarGridLength
		count := max(1, int(math.Ceil(math.Sqrt(dx*dx+dy*dy+dz*dz)/compactColliderBeltStep)))
		for j := 1; j <= count; j++ {
			if j == count && i == len(points)-1 {
				break
			}
			fraction := float64(j) / float64(count)
			belt := b.make(2003, from.x+fraction*dx, from.y+fraction*dy, from.z+fraction*(to.z-from.z))
			connect(tail, belt)
			tail = belt
		}
	}
	connect(tail, end)
}
