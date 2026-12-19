package build

// 文件职责：证明回流优先门的单去向净产出可以直接出货。
// 使用：密铺省去重复过滤臂后的终检；边界：多去向仍需独立分流，不能使用优先回流口作为净出口。

import (
	"fmt"
	"math"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// prepareRecycleOutput 职责：构造独立的优先回流口和按净流声明的出货口；使用：原位装配及局部门位试摆；边界：不把净货过滤到优先回流口。
func (b *builder) prepareRecycleOutput(entry *machineRecycle, trunk *placed, x float64) error {
	if entry.compact && !exact.IsPositive(entry.netOutput) {
		// 毛产物全部回机时仅有一个去向，机器出货带本身就是回流起点。
		b.bindMachineRecycleOutput(entry, []*placed{trunk})
		return nil
	}
	for trunk.a.x > x+3 {
		belt := b.make(2000+b.setting.BeltLv, trunk.a.x-1, trunk.a.y, 0)
		connect(trunk, belt)
		entry.source = append(entry.source, belt)
		trunk = belt
	}
	prioritySlot, surplusSlot := recycleOutputSlots(entry, trunk.a.y-entry.row.line.machines[0].a.y)
	entry.outputSlot = prioritySlot
	entry.outputGate = b.recycleGate(x, trunk.a.y, entry.outputSlot, 0)
	gateInput, err := b.buildRecyclePort(entry.outputGate, 0, true)
	if err != nil {
		return err
	}
	connect(trunk, gateInput[0])
	entry.source = append(entry.source, gateInput...)
	returnOutput, err := b.buildRecyclePort(entry.outputGate, entry.outputSlot, false)
	if err != nil {
		return err
	}
	returnOutput[0].record.Parameters = []int32{int32(entry.item), beltRateLabel(entry.rate)}
	if exact.IsPositive(entry.netOutput) {
		entry.surplus, err = b.buildRecyclePort(entry.outputGate, surplusSlot, false)
		if err != nil {
			return err
		}
	}
	b.bindMachineRecycleOutput(entry, returnOutput)
	return nil
}

// recycleOutputSlots 职责：选择回流优先槽和独立净出货槽；使用：装配和实物方向复核；边界：只有短轴排的同侧毛流允许优先转向近处回机带。
func recycleOutputSlots(entry *machineRecycle, localY float64) (priority, surplus int8) {
	priority, surplus = 2, 1
	if localY < 0 {
		surplus = 3
	}
	if entry.compact && entry.row.line.recycleRack && exact.IsPositive(entry.netOutput) {
		return surplus, priority
	}
	return priority, surplus
}

// bindMachineRecycleOutput 职责：建立回机毛流的有向路线；使用：独占原出货口或优先门接头；边界：不登记为跨生产节点净边。
func (b *builder) bindMachineRecycleOutput(entry *machineRecycle, prefix []*placed) {
	entry.route = &transportRoute{
		edge: quant.FlowEdge{ID: fmt.Sprintf("machine-recycle:%d:%d:%d", entry.row.owner, len(b.machineRecycles), entry.item), ItemID: entry.item, FlowKind: "machine-recycle"},
		rate: entry.rate, from: entry.row, to: entry.row,
		start: prefix[0], routingEntry: prefix[len(prefix)-1], end: entry.returned, path: prefix,
	}
}

// validateRecycleOutput 职责：区分全部回机与有出货竞争的优先门并检查真实来源；使用：机器回流终检；边界：省门必须独立证明毛出货没有净流或其它分支。
func validateRecycleOutput(entry *machineRecycle, producer []*placed, indices map[*placed]int) error {
	fail := func(reason string) error {
		return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "机器回流出口无效：" + reason}
	}
	if len(producer) == 0 {
		return fail("缺少实际机器出货链")
	}
	tail := producer[len(producer)-1]
	if entry.outputGate == nil {
		facts := entry.row.info.facts
		if !entry.compact || exact.IsPositive(entry.netOutput) ||
			exact.Cmp(facts.ExpectedGrossOutputs[entry.item], facts.ExpectedRecipeInputs[entry.item]) > 0 ||
			len(entry.source) != 0 || len(entry.surplus) != 0 || entry.route.start != tail {
			return fail("省去回流门要求全部毛出货从机器原带直接回机")
		}
		for _, output := range entry.row.outputs {
			if output.edge.ItemID == entry.item {
				return fail("已有净出货路线需要独立出口")
			}
		}
		return nil
	}
	gate := entry.outputGate
	origin := entry.row.line.machines[0].a
	localGate := denseRotateVector(vector{gate.a.x - origin.x, gate.a.y - origin.y, 0}, -entry.row.quarterTurns)
	prioritySlot, surplusSlot := recycleOutputSlots(entry, localGate.y)
	if entry.outputSlot != prioritySlot {
		return fail("回流优先槽与机器排实际方向不匹配")
	}
	if err := validateRecycleGate(gate, prioritySlot, 0, entry.row.quarterTurns, indices); err != nil {
		return err
	}
	if tail.output != gate || tail.record.OutputToSlot != 0 ||
		entry.route.start.input != gate || entry.route.start.record.InputFromSlot != entry.outputSlot {
		return fail("机器毛出货或回流优先槽未接到门上")
	}
	if exact.IsPositive(entry.netOutput) {
		if len(entry.surplus) == 0 || entry.surplus[0].input != gate || entry.surplus[0].record.InputFromSlot != surplusSlot {
			return fail("净产物没有独立出口")
		}
	}
	return nil
}

// canCompactRecycleDirectOutput 职责：标明紧凑回流行有已装配的独立正净出口；使用：唯一去向选择；边界：缓存、供剂和多去向仍由通用出货装配处理。
func (b *builder) canCompactRecycleDirectOutput(row *transportRow, item int) bool {
	for _, entry := range row.recycles {
		if entry.item == item && entry.compact && exact.IsPositive(entry.netOutput) && len(entry.surplus) > 0 {
			return true
		}
	}
	return false
}

// compactRecycleOutputX 职责：按实际独立出货结构缩短优先门前的预留；使用：单一回流、零补料的密铺行；边界：任一产物需要分流或自产供剂时保留原过滤区预算，门与其它端点至少相隔三格。
func (b *builder) compactRecycleOutputX(row *transportRow, fallback float64) float64 {
	if !b.denseSpatial || b.policy == nil || b.policy.density != densityDense {
		return fallback
	}
	left := math.Inf(1)
	for _, item := range row.recipe.Results {
		count := 0
		for _, route := range row.outputs {
			if route.edge.ItemID == item {
				count++
			}
		}
		if count > 1 || productionSprayItem(row.info) == item {
			return fallback
		}
		belts := row.line.outputForItem(item)
		if len(belts) == 0 {
			return fallback
		}
		left = math.Min(left, belts[0].a.x)
	}
	for _, input := range row.allInputEndpoints() {
		left = math.Min(left, input.a.x)
	}
	return left - 3
}

// validateRecycleDirectOutput 职责：复核净出口、唯一消费份额和共同毛流记录；使用：无二次过滤的回流产物；边界：完整回流和机器过滤臂仍由公共终检逐项证明。
func (b *builder) validateRecycleDirectOutput(route *transportRoute, recycle *machineRecycle) error {
	fail := func(reason string) error {
		return transportAllocationError(route.edge, route.rate, "回流净产出直连无效："+reason)
	}
	if b.policy == nil || (b.policy.density != densityDense && route.edge.FlowKind != cascadeSegmentKind && !recycle.compact) || recycle.row != route.from || recycle.outputGate == nil || exact.Sign(recycle.netOutput) <= 0 || len(recycle.surplus) == 0 || len(route.path) == 0 {
		return fail("缺少真实净产物出口")
	}
	count := 0
	for _, other := range route.from.outputs {
		if other.edge.ItemID == recycle.item {
			count++
			if other != route {
				return fail("同一净产物存在其它去向")
			}
		}
	}
	terminal := recycle.surplus[len(recycle.surplus)-1]
	if count != 1 || route.start != terminal || route.path[0] != terminal || recycle.surplus[0].input != recycle.outputGate || recycle.surplus[0].record.InputFromSlot == recycle.outputSlot {
		return fail("未从独立净出口直接出货")
	}
	for i := 1; i < len(recycle.surplus); i++ {
		if recycle.surplus[i-1].output != recycle.surplus[i] {
			return fail("净产物接头中断")
		}
	}
	expected := append(append(append([]*placed{}, route.from.line.outputForItem(recycle.item)...), recycle.source...), recycle.surplus[:len(recycle.surplus)-1]...)
	// 配送箱等边界设施可在末尾追加自己的共享短带；本行毛流前缀必须完整保留，边界尾链由各模式终检负责。
	if len(expected) > len(route.sharedPath) {
		return fail("共同毛流记录不完整")
	}
	for i, part := range expected {
		if route.sharedPath[i] != part {
			return fail("共同毛流带被替换")
		}
	}
	return nil
}
