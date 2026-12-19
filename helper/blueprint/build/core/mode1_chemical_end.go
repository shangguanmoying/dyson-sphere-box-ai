package build

// 文件职责：在原生密铺直连的单条化工机排上收紧最外端的真实机臂单元。
// 使用：短带精修候选装箱完成后、全局接线前；边界：保留所有实体、转向、喷涂宿主及完整终检。

import "math"

// compactMode1ChemicalEnd 职责：将独立短行的端部机身、取放臂和短轨一并挪到相邻机位方向。
// 使用：原生短带候选；边界：切面只能通过同一条直线传送带，所有设备和端口必须原样存活。
func (b *builder) compactMode1ChemicalEnd(units []denseSpatialUnit) {
	if b.polarFrame == nil || b.policy == nil || b.policy.density != densityDense || len(b.machineLines) != 1 {
		return
	}
	for _, unit := range units {
		if unit.row == nil || unit.row.line == nil || unit.bent || len(unit.rows) != 0 || unit.row.info.MachineType != 4 {
			continue
		}
		machines := unit.row.line.machines
		if len(machines) < 2 {
			continue
		}
		first, last := machines[0], machines[0]
		for _, machine := range machines[1:] {
			if machine.a.y != last.a.y {
				return
			}
			if machine.a.x > last.a.x {
				first, last = last, machine
			} else if first == last || machine.a.x > first.a.x {
				first = machine
			}
		}
		if first.a.x < last.a.x {
			b.shiftMode1ChemicalEnd(unit, (last.a.x+first.a.x)/2)
		}
		return
	}
}

// shiftMode1ChemicalEnd 职责：核查切面并压缩经向直带的末节间距。
// 使用：单个候选的闭合机器行；边界：任何连到机臂、监测器或其它设备的切口均不移动。
func (b *builder) shiftMode1ChemicalEnd(unit denseSpatialUnit, cut float64) {
	moved := make(map[*placed]bool, len(unit.entities))
	for _, p := range unit.entities {
		if (p.a.x >= cut) != (p.b.x >= cut) {
			return
		}
		moved[p] = p.a.x >= cut
	}
	frame := b.polarFrame
	// 把四分之三主区格换成路由经向坐标，最终纬度与带高不变。
	dx := float64(frame.segments) / float64(longitudeSegmentCount(frame.start, 200)) * .75
	straightCut := false
	for _, p := range b.all {
		if p.input != nil && moved[p] != moved[p.input] || p.flowMonitorHost != nil && moved[p] != moved[p.flowMonitorHost] {
			return
		}
		if moved[p] && (p.splitterGate != nil || p.splitterPortLink != nil) {
			return
		}
		q := p.output
		if q == nil || moved[q] == moved[p] {
			continue
		}
		_, inUnit := moved[q]
		_, sourceInUnit := moved[p]
		if !inUnit || !sourceInUnit || !surfaceIsBelt(p.record.ItemID) || !surfaceIsBelt(q.record.ItemID) ||
			math.Abs(p.a.y-q.a.y) > 1e-6 || p.a.z != q.a.z || math.Abs(p.a.x-q.a.x) <= dx {
			return
		}
		a, c := p.a, q.a
		if moved[p] {
			a.x -= dx
		} else {
			c.x -= dx
		}
		delta := frame.world(a, .2).Sub(frame.world(c, .2))
		if delta.Dot(delta) < denseRouteNodeClearance*denseRouteNodeClearance {
			return
		}
		straightCut = true
	}
	if !straightCut {
		return
	}
	for p, move := range moved {
		if move {
			p.a.x -= dx
			p.b.x -= dx
		}
	}
}
