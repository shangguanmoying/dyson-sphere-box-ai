package build

// 职责：构造三道真实分流门及 3:5:6 单料分配的两条回带。
// 使用：终端供料局部装配和最终来源核验；边界：外供由独占实带接入，比例按出口可消费的稳态计算。

import (
	"context"
	"fmt"
	"math"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

// terminalShareGate 保存实际外口和局部实体。outlets 的次序为 3、5、6。
type terminalShareGate struct {
	inlet    []*placed
	outlets  [3][]*placed
	entities []*placed
	gates    [3]*splitterGateAssembly
	branches [6][]*placed
}

// 按原生模型 38 的正交槽向，组装每一条带的真实可识别端头。
const (
	shareNorth int8 = 0
	shareEast  int8 = 1
	shareSouth int8 = 2
	shareWest  int8 = 3
)

// buildTerminalShareGate 生成局部接口。入口首带预留给独占外供，回带在其下游合流。
func (b *builder) buildTerminalShareGate(ctx context.Context) (_ *terminalShareGate, err error) {
	begin := len(b.all)
	defer func() {
		if err != nil {
			b.all = b.all[:begin]
		}
	}()
	g := &terminalShareGate{}
	for i, spec := range []splitterGateSpec{
		{model: 38, input: shareWest, outputs: []int8{shareNorth, shareEast, shareSouth}},
		{model: 38, origin: vector{x: 5}, input: shareWest, outputs: []int8{shareNorth, shareEast}},
		{model: 38, origin: vector{y: -5}, input: shareNorth, outputs: []int8{shareEast, shareSouth, shareWest}},
	} {
		g.gates[i], err = b.buildSplitterGate(ctx, spec)
		if err != nil {
			return nil, err
		}
	}
	root, half, third := g.gates[0], g.gates[1], g.gates[2]
	makeBelt := func(x, y float64) *placed { return b.make(2000+b.setting.BeltLv, x, y, 0) }
	last := lastTerminalShareBelt
	inlet := makeBelt(-5, 0)
	intake := makeBelt(-3, 0)
	feedback := makeBelt(-3, -5)
	five := makeBelt(8, 0)
	g.inlet = append(b.bridgeTerminalShare(inlet, intake), b.bridgeTerminalShare(intake, root.input[0])[1:]...)
	g.inlet = append(g.inlet, root.input[1:]...)
	g.branches[0] = b.bridgeTerminalShare(last(root.outputs[shareEast]), half.input[0])
	g.branches[1] = b.bridgeTerminalShare(last(root.outputs[shareSouth]), third.input[0])
	g.branches[2] = b.bridgeTerminalShare(last(third.outputs[shareEast]), five, vector{x: 8, y: -5})
	g.branches[3] = b.bridgeTerminalShare(last(third.outputs[shareWest]), feedback)
	g.branches[4] = b.bridgeTerminalShare(last(third.outputs[shareSouth]), feedback, vector{y: -8}, vector{x: -3, y: -8})
	g.branches[5] = b.bridgeTerminalShare(feedback, intake)
	g.outlets[0] = append(half.outputs[shareNorth], b.bridgeTerminalShare(last(half.outputs[shareNorth]), makeBelt(5, 3))[1:]...)
	g.outlets[1] = append(half.outputs[shareEast], b.bridgeTerminalShare(last(half.outputs[shareEast]), five)[1:]...)
	g.outlets[1] = append(g.outlets[1], b.bridgeTerminalShare(five, makeBelt(10, 0))[1:]...)
	g.outlets[2] = append(root.outputs[shareNorth], b.bridgeTerminalShare(last(root.outputs[shareNorth]), makeBelt(0, 3))[1:]...)
	g.entities = append([]*placed(nil), b.all[begin:]...)
	return g, nil
}

func lastTerminalShareBelt(path []*placed) *placed { return path[len(path)-1] }

// bridgeTerminalShare 以相同长度实际带节连接定向接头。终点可以另有一条合法物理来带。
func (b *builder) bridgeTerminalShare(from, to *placed, bends ...vector) []*placed {
	path := []*placed{from}
	points := append(bends, to.a)
	for i, end := range points {
		start := lastTerminalShareBelt(path).a
		distance := math.Hypot(end.x-start.x, end.y-start.y)
		steps := max(1, int(math.Ceil(distance/1.35)))
		for step := 1; step <= steps; step++ {
			var node *placed
			switch {
			case i == len(points)-1 && step == steps:
				node = to
			default:
				f := float64(step) / float64(steps)
				node = b.make(2000+b.setting.BeltLv, start.x+f*(end.x-start.x), start.y+f*(end.y-start.y), start.z)
			}
			connect(lastTerminalShareBelt(path), node)
			path = append(path, node)
		}
	}
	return path
}

// validateTerminalShareGate 使用完整存活实体集复查三门、回带、合流和额定新料的根带容量。
func (b *builder) validateTerminalShareGate(g *terminalShareGate, alive map[*placed]bool, configured materialRate) error {
	fail := func(reason string) error {
		return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "3:5:6 实物分流无效：" + reason}
	}
	capacity, err := transport.BeltCapacityRat(b.setting.BeltLv)
	if err != nil {
		return err
	}
	if !exact.IsPositive(configured) || exact.Cmp(configured, exact.MustQuo(exact.Mul(capacity, exact.Int(7)), exact.Int(9))) > 0 {
		return &blueprint.Error{Code: "GEN_E_PORT_CAPACITY",
			Message: fmt.Sprintf("3:5:6 新供给 %.3f/min 的根带需求是 9/7 倍，超过单件带 %.3f/min", exact.Float64(configured), exact.Float64(capacity))}
	}
	if g == nil || len(g.inlet) == 0 {
		return fail("缺少实际入口")
	}
	owned := make(map[*placed]bool, len(g.entities))
	for _, entity := range g.entities {
		if entity == nil || !alive[entity] || owned[entity] {
			return fail("实体已移除或重复登记")
		}
		owned[entity] = true
	}
	root, half, third := g.gates[0], g.gates[1], g.gates[2]
	used := map[*placed]bool{}
	expected := map[*placed]*placed{}
	touches := map[*placed]*placed{}
	endpoints := map[*placed]bool{}
	checkPath := func(path []*placed) bool {
		if len(path) == 0 {
			return false
		}
		visited := map[*placed]bool{}
		for i, node := range path {
			if !owned[node] || visited[node] || int(node.record.ItemID) != 2000+b.setting.BeltLv ||
				node.record.ModelIndex != node.record.ItemID-1966 {
				return false
			}
			visited[node], used[node] = true, true
			if i+1 < len(path) {
				next := path[i+1]
				if node.output != next || node.record.OutputToSlot != 1 || expected[node] != nil && expected[node] != next {
					return false
				}
				expected[node] = next
			}
		}
		return true
	}
	for i, slots := range []struct {
		input   int8
		outputs []int8
	}{
		{shareWest, []int8{shareNorth, shareEast, shareSouth}},
		{shareWest, []int8{shareNorth, shareEast}},
		{shareNorth, []int8{shareEast, shareSouth, shareWest}},
	} {
		gate := g.gates[i]
		if gate == nil || gate.model != 38 || !owned[gate.gate] || used[gate.gate] ||
			gate.inputSlot != slots.input || len(gate.outputSlots) != len(slots.outputs) {
			return fail("三门或槽位职责不符")
		}
		if err := b.validateSplitterGateAssembly(gate, alive); err != nil {
			return err
		}
		used[gate.gate] = true
		if !checkPath(gate.input) {
			return fail("门内真实输入带断链")
		}
		expected[lastTerminalShareBelt(gate.input)] = gate.gate
		for _, slot := range slots.outputs {
			path := gate.outputs[slot]
			if !checkPath(path) {
				return fail("门内真实输出带断链或槽位错误")
			}
			touches[path[0]] = gate.gate
		}
	}
	if !checkPath(g.inlet) || len(g.inlet) <= len(root.input) ||
		!sameDenseMaterialNodes(g.inlet[len(g.inlet)-len(root.input):], root.input) {
		return fail("外供入口未到根门指定槽")
	}
	for i, head := range [][]*placed{half.outputs[shareNorth], half.outputs[shareEast], root.outputs[shareNorth]} {
		path := g.outlets[i]
		if !checkPath(path) || len(path) <= len(head) || !sameDenseMaterialNodes(path[:len(head)], head) {
			return fail("三、五、六份出口顺序或真实带链错误")
		}
		endpoints[lastTerminalShareBelt(path)] = true
	}
	for _, branch := range g.branches {
		if len(branch) < 2 || !checkPath(branch) {
			return fail("供料、五份侧路或回带断链")
		}
	}
	links := g.branches
	last := lastTerminalShareBelt
	five, returned, intake := last(links[2]), last(links[3]), last(links[5])
	if !owned[five] || !owned[returned] || !owned[intake] || five == returned || five == intake || intake == returned ||
		links[0][0] != last(root.outputs[shareEast]) || last(links[0]) != half.input[0] ||
		links[1][0] != last(root.outputs[shareSouth]) || last(links[1]) != third.input[0] ||
		links[2][0] != last(third.outputs[shareEast]) ||
		links[3][0] != last(third.outputs[shareWest]) ||
		links[4][0] != last(third.outputs[shareSouth]) || last(links[4]) != returned ||
		links[5][0] != returned || !terminalShareInterior(g.outlets[1], five) || !terminalShareInterior(g.inlet, intake) {
		return fail("回带或五份合流接错真实节点")
	}
	incoming := map[*placed]int{}
	for node, target := range expected {
		if node.output != target || endpoints[node] {
			return fail("内部节点实际去向改变")
		}
		if surfaceIsBelt(target.record.ItemID) {
			incoming[target]++
		}
	}
	for node := range owned {
		if !used[node] {
			return fail("存在未核销的额外实物")
		}
		if !surfaceIsBelt(node.record.ItemID) {
			continue
		}
		if node.input != touches[node] {
			return fail("带端另有未登记的实体输入")
		}
		if incoming[node] >= 2 && node != five && node != returned && node != intake {
			return fail("出现预期之外的合流")
		}
		if expected[node] == nil {
			if !endpoints[node] || node.output != nil && (!alive[node.output] || owned[node.output]) {
				return fail("物理出口被封闭或回接自身")
			}
		}
	}
	if incoming[five] != 2 || incoming[returned] != 2 || incoming[intake] != 2 || len(endpoints) != 3 {
		return fail("回带和五份的真正双路合流缺失")
	}
	external := 0
	for node, live := range alive {
		if !live || node == nil || owned[node] {
			continue
		}
		if owned[node.input] && (!surfaceIsBelt(node.record.ItemID) || !endpoints[node.input] || node.input.output != node) {
			return fail("内部物料带或分流门存在未登记的外接出货")
		}
		if !owned[node.output] {
			continue
		}
		if node.output != g.inlet[0] || !surfaceIsBelt(node.record.ItemID) || node.record.OutputToSlot != 1 || external != 0 {
			return fail("只有入口首带可接独占外供尾带")
		}
		feedCapacity, feedErr := transport.BeltCapacityRat(int(node.record.ItemID) - 2000)
		if feedErr != nil || exact.Cmp(configured, feedCapacity) > 0 {
			return &blueprint.Error{Code: "GEN_E_PORT_CAPACITY", Message: "3:5:6 外供尾带无法承载配置新料"}
		}
		external++
	}
	return nil
}

func terminalShareInterior(path []*placed, target *placed) bool {
	for i := 1; i+1 < len(path); i++ {
		if path[i] == target {
			return true
		}
	}
	return false
}

// cloneTerminalShareGate 通过现存实体映射复制值快照，保持回带、门和各真口的图内身份。
func (c *finalizationCloner) cloneTerminalShareGate(v terminalShareGate) terminalShareGate {
	out := v
	clone := func(path []*placed) []*placed {
		return copyFinalizationSlice(c, path, func(entity *placed) *placed {
			return copyFinalizationPointer(c, entity, c.buildPlaced)
		})
	}
	out.inlet, out.entities = clone(v.inlet), clone(v.entities)
	for i, path := range v.outlets {
		out.outlets[i] = clone(path)
		out.gates[i] = copyFinalizationPointer(c, v.gates[i], c.buildSplitterGateAssembly)
	}
	for i, path := range v.branches {
		out.branches[i] = clone(path)
	}
	return out
}
