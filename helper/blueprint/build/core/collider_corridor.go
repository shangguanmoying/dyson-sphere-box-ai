package build

// 文件职责：将对撞机端面三路纯料与侧槽产物物理汇集到外廊。
// 边界：所有臂、额定容量、供剂与带段继续使用原工作流验证。

import (
	"context"
	"math"

	"DysonSphereBox/helper/blueprint"
)

const colliderCorridorKind = "production-stations-collider-corridor"

type colliderCorridorKey struct{}

func colliderCorridorStyle(ctx context.Context) int {
	if ctx == nil {
		return 0
	}
	v, _ := ctx.Value(colliderCorridorKey{}).(int)
	return v
}

// colliderSideSlots 从实际有向长边槽选离中间原料轨最远的输出槽。
func colliderSideSlots(p machineDirectPrototype, g *shortRackGeometry) ([2]rackSlot, bool) {
	var result [2]rackSlot
	for side, f := range []rackFace{g.south, g.north} {
		far := math.Inf(-1)
		for i, s := range p.slots[f.yaw] {
			if s.dx < .99 || math.Abs(s.dy) > .03 {
				continue
			}
			value := s.y
			if side == 0 {
				value = -value
			}
			if value > far {
				result[side] = rackSlot{i, s}
				far = value
			}
		}
		if math.IsInf(far, -1) {
			return result, false
		}
	}
	return result, true
}

// buildColliderCorridor 从各机器真实的侧槽右出，在列间地面走一段短支线；两排
// 共用一条同产品返回树。最后绕过末列原型外盒，连接另一侧纵廊。
func (b *builder) buildColliderCorridor(l *line, g *shortRackGeometry, count int, position func(int) (int, int, float64, float64)) error {
	output := l.recipe.Results[0]
	if count < 2 {
		return colliderBankError("侧廊需要双排")
	}
	branches := make([][]*placed, 2)
	back := [2]float64{}
	endX := 0.
	for i, m := range l.machines {
		side, _, x, y := position(i)
		slot := g.corridorSlots[side]
		at := vector{x: x + slot.x, y: y + slot.y}
		take := vector{x: x + 3, y: y + math.Round(slot.y)}
		edge := y - g.south.distance - 1.2
		if side == 1 {
			edge = y + g.north.distance + 1.2
		}
		back[side] = math.Round(edge)
		last := vector{x: take.x, y: back[side]}
		spur := b.byPath(manhattan(take, last, false))
		branches[side] = append(branches[side], spur[len(spur)-1])
		endX = max(endX, take.x)
		beltPort := vector{x: take.x, y: at.y}
		arm := b.makeMachineDirectArm(m, spur[0], at, beltPort, 90, 90, slot.index, -1, 1, output)
		if arm.record.Parameters[0] != 1 {
			return colliderBankError("侧槽跨度")
		}
		l.outputs[0] = append(l.outputs[0], spur...)
	}
	members := l.outputs[0]
	var head *placed
	for side, taps := range branches {
		if len(taps) == 0 {
			return colliderBankError("侧廊缺少实际收货行")
		}
		if side == 0 {
			head = b.colliderCorridorRun(taps, -1, vector{x: 0, y: back[0]}, &members)
		} else {
			// 北线由东端跨过机箱连接南线的东端，两个根都收到同一出口。
			northEnd := vector{x: endX + 1, y: back[1]}
			north := b.colliderCorridorRun(taps, 1, northEnd, &members)
			bend := b.byPath(colliderSpacedRun(northEnd, vector{x: endX + 1, y: back[0]})[1:])
			connect(north, bend[0])
			for _, node := range bend {
				members = append(members, node)
			}
			south := branches[0][len(branches[0])-1]
			tail := bend[len(bend)-1]
			if tail.a.x != south.a.x || tail.a.y != south.a.y {
				extra := colliderSpacedRun(tail.a, south.a)
				if len(extra) > 2 {
					pieces := b.byPath(extra[1 : len(extra)-1])
					connect(tail, pieces[0])
					tail = pieces[len(pieces)-1]
					members = append(members, pieces...)
				}
			}
			connect(tail, south)
		}
	}
	result := make([]*placed, 1, 1+len(members))
	result[0] = head
	for _, node := range members {
		if node != head {
			result = append(result, node)
		}
	}
	l.outputs[0], l.output = result, result
	l.colliderCorridor = true
	return nil
}

func (b *builder) colliderCorridorRun(taps []*placed, sign int, end vector, members *[]*placed) *placed {
	previous := taps[0]
	remaining := taps[1:]
	if sign < 0 {
		previous = taps[len(taps)-1]
		remaining = make([]*placed, 0, len(taps)-1)
		for i := len(taps) - 2; i >= 0; i-- {
			remaining = append(remaining, taps[i])
		}
	}
	bridge := func(target *placed) {
		points := colliderSpacedRun(previous.a, target.a)
		if len(points) > 2 {
			segment := b.byPath(points[1 : len(points)-1])
			connect(previous, segment[0])
			previous = segment[len(segment)-1]
			*members = append(*members, segment...)
		}
		connect(previous, target)
		previous = target
	}
	for _, target := range remaining {
		bridge(target)
	}
	if previous.a != end {
		target := b.make(2000+b.setting.BeltLv, end.x, end.y, end.z)
		*members = append(*members, target)
		bridge(target)
	}
	return previous
}

func colliderSpacedRun(a, c vector) []vector {
	delta := math.Hypot(c.x-a.x, c.y-a.y)
	n := max(1, int(math.Ceil(delta/1.4)))
	points := make([]vector, n+1)
	for i := range points {
		u := float64(i) / float64(n)
		points[i] = vector{x: a.x + (c.x-a.x)*u, y: a.y + (c.y-a.y)*u, z: a.z + (c.z-a.z)*u}
	}
	return points
}

// validateColliderReturnTree 要求每个实体带沿真实输出指针汇到同一个已登记出口。
func validateColliderReturnTree(row []*placed, incoming map[*placed][]*placed) error {
	if len(row) == 0 {
		return colliderBankError("缺少外廊出口")
	}
	root := row[0]
	members := make(map[*placed]bool, len(row))
	for _, p := range row {
		if p == nil || !surfaceIsBelt(p.record.ItemID) || members[p] {
			return colliderBankError("外廊出现无效或重复实体")
		}
		members[p] = true
	}
	if members[root.output] {
		return colliderBankError("外廊出口指向内部")
	}
	for _, node := range row {
		for _, from := range incoming[node] {
			if surfaceIsBelt(from.record.ItemID) && !members[from] {
				return colliderBankError("独立产物外廊混入未登记来源")
			}
		}
	}

	valid := map[*placed]bool{root: true}
	for _, start := range row {
		var walk []*placed
		p := start
		for members[p] && !valid[p] && len(walk) < len(row) {
			walk = append(walk, p)
			p = p.output
		}
		if !valid[p] {
			return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "外廊支线未到达同一真实回塔出口"}
		}
		for _, node := range walk {
			valid[node] = true
		}
	}
	return nil
}
