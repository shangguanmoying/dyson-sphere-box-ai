package build

// 文件职责：将配方同物品的毛输入/输出抵消量落实为本地优先回流。
// 使用：直连带和总线模式在机器行装箱前创建、全图寻路后复核；边界：不改变规范净流，不伪造启动种子或持续供料。

import (
	"fmt"
	"math"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// machineRecycle 职责：保存单行单物品的优先回收证据；使用：路由和最终实体核验；边界：route是局部毛流，不属于规范FlowGraph边。
type machineRecycle struct {
	row             *transportRow
	item            int
	rate, netInput  materialRate
	netOutput       materialRate
	source, surplus []*placed
	intake          []*placed
	// outputGate/inputGate 职责：保存有竞争去向或来料时的优先门；使用：装配与终检；边界：省门须经零净进出料与实体直连证明。
	outputGate, inputGate *placed
	fresh, returned       *placed
	// freshPath/returnedPath 职责：保存外端到真实槽口的完整带链；使用：连通与毛流复核；边界：不计入规范净流边。
	freshPath, returnedPath []*placed
	outputSlot              int8
	route                   *transportRoute
	// compact 职责：保留紧凑接头来源；使用：净出口接线和冻结后核验；边界：仍须证明净出口的实体与容量。
	compact bool
}

// recipeHasMachineRecycle 职责：识别配方层面同物品输入与输出；使用：选择支持本地回流的模式；边界：不把不同生产节点的SCC误作设备内部循环。
func recipeHasMachineRecycle(recipe quant.Recipe) bool {
	for _, input := range recipe.Items {
		for _, output := range recipe.Results {
			if input == output {
				return true
			}
		}
	}
	return false
}

// prepareMachineRecycles 职责：为同物品创建先回收后出货、必要时先回料后补新的优先链；使用：机器行完成输入stub之后；边界：净补料为零的密铺直接回机，其它情况保留已核对的双优先门。
func (b *builder) prepareMachineRecycles(row *transportRow) error {
	return b.prepareMachineRecyclesWithClosedIntake(row, false)
}

// prepareMachineRecyclesWithClosedIntake 职责：装配每种回流物料的进出门；使用：机器行或组合行；边界：关闭新料入口必须证明净补料为零。
func (b *builder) prepareMachineRecyclesWithClosedIntake(row *transportRow, closedIntake bool) error {
	if !recipeHasMachineRecycle(row.recipe) {
		return nil
	}
	flows, err := productionMaterialFlows(row.info, row.recipe)
	if err != nil {
		return err
	}
	share := exact.Frac(int64(row.count), int64(row.info.MachineCount))
	compact := !closedIntake && b.canCompactMachineRecycles(row)
	inputCursor := math.Inf(1)
	for _, input := range row.inputs {
		inputCursor = math.Min(inputCursor, input.a.x-4)
	}
	// 普通产物先在机器旁完成过滤，回流门及其西向回收口再放到整个有限
	// 过滤区之外；否则外轨产物横带会穿过邻近内轨回收门的真实建造盒。
	outputCursor := inputCursor - 4*float64(len(flows.recycle)) - 4
	for _, route := range row.outputs {
		if exact.Sign(flows.recycle[route.edge.ItemID]) <= 0 {
			capacity := inserterCapacityPerMinute(b.setting.InserterLv, 1)
			outputCursor -= float64(max(1, rateCeilCount(exact.MustQuo(route.rate, capacity))) + 3)
		}
	}
	for index, item := range row.recipe.Results {
		rate := exact.Mul(flows.recycle[item], share)
		if exact.Sign(rate) <= 0 {
			continue
		}
		inputIndex := -1
		for i, candidate := range row.recipe.Items {
			if candidate == item {
				inputIndex = i
				break
			}
		}
		stub := row.inputStubs[item]
		output := row.line.outputForItem(item)
		if inputIndex < 0 || len(stub) == 0 || len(output) == 0 {
			return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: fmt.Sprintf("配方%d回流物品%d缺少独立机器原料/出货带", row.recipe.ID, item)}
		}
		grossIn, grossOut := exact.Mul(flows.inputs[inputIndex], share), exact.Mul(flows.outputs[index], share)
		if exact.Cmp(grossIn, b.logistics.beltCapacity) > 0 || exact.Cmp(grossOut, b.logistics.beltCapacity) > 0 {
			return &blueprint.Error{Code: "GEN_E_PORT_CAPACITY", Message: fmt.Sprintf("配方%d回流物品%d机器行毛输入/输出%.3f/%.3f超过单带容量%.3f/min", row.recipe.ID, item, exact.Float64(grossIn), exact.Float64(grossOut), exact.Float64(b.logistics.beltCapacity))}
		}
		entry := &machineRecycle{row: row, item: item, rate: rate, netInput: exact.Max(exact.Zero(), exact.Sub(grossIn, grossOut)), netOutput: exact.Max(exact.Zero(), exact.Sub(grossOut, grossIn)), compact: compact}
		intakeX := inputCursor
		if compact && exact.IsPositive(entry.netInput) {
			intakeX, err = b.findCompactRecycleGate(row, entry, stub[0].a.x-3, inputCursor, true, flows.recycle)
			if err != nil {
				return err
			}
		}
		if err := b.prepareRecycleIntake(entry, stub, intakeX, closedIntake || compact); err != nil {
			return err
		}
		row.inputs[item] = entry.fresh
		// 出货门放在所有原料接口西侧，避免其上下优先口落到邻近原料stub上。
		x := outputCursor
		if len(flows.recycle) == 1 && entry.inputGate == nil {
			x = b.compactRecycleOutputX(row, x)
		}
		for _, previous := range row.recycles {
			if previous.outputGate != nil {
				x = math.Min(x, previous.outputGate.a.x-4)
			}
		}
		if compact && exact.IsPositive(entry.netOutput) {
			x, err = b.findCompactRecycleGate(row, entry, output[0].a.x-3, x, false, flows.recycle)
			if err != nil {
				return err
			}
		}
		if err := b.prepareRecycleOutput(entry, output[0], x); err != nil {
			return err
		}
		row.recycles = append(row.recycles, entry)
		b.machineRecycles = append(b.machineRecycles, entry)
		inputCursor -= 4
		if exact.Sign(entry.netInput) <= 0 {
			message := fmt.Sprintf("配方%d物品%d使用本地优先回流；净输入为零，启动前需在该行机器或带图标的预充口加入种子物料，稳定后不得持续灌入额外物料；离线未验证启动库存和运行时序", row.recipe.ID, item)
			if !containsExact(b.warnings, message) {
				b.warnings = append(b.warnings, message)
			}
		} else {
			message := fmt.Sprintf("配方%d物品%d毛输入%.3f/min、毛回收%.3f/min；净补料%.3f/min通过本地优先门接入，持续供料与启动时序未在游戏内验证", row.recipe.ID, item, exact.Float64(exact.Mul(flows.inputs[inputIndex], share)), exact.Float64(rate), exact.Float64(entry.netInput))
			if !containsExact(b.warnings, message) {
				b.warnings = append(b.warnings, message)
			}
		}
	}
	return nil
}

// recycleGate 职责：创建Model38、Yaw90的地面四向优先门；使用：回流产出与新料合流；边界：slot0东/1南/2西/3北，优先参数来自已核实BuildingParameters六参数协议。
func (b *builder) recycleGate(x, y float64, priority int8, filter int) *placed {
	gate := b.make(2020, x, y, 0)
	gate.record.ModelIndex = 38
	gate.record.Parameters = make([]int32, 6)
	gate.record.Parameters[priority] = 1
	gate.record.Parameters[4] = 1 << priority
	gate.record.Parameters[5] = int32(filter)
	gate.record.FilterID = int16(filter)
	return gate
}

// validateMachineRecycles 职责：从实际实体重建优先出口、可选新料合流及机器毛流能力；使用：直连与设施黑盒最终物流出口；边界：回流负载叠加规范净流，不能只验证孤立回流链或伪造规范边。
func (b *builder) validateMachineRecycles(indices map[*placed]int, beltLoads map[*placed]materialRate) error {
	for _, entry := range b.machineRecycles {
		if err := b.checkGeneration("机器内部回流核验"); err != nil {
			return err
		}
		if entry == nil || entry.row == nil || entry.row.line == nil || entry.route == nil || !exact.IsPositive(entry.rate) {
			return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "机器内部回流缺少实际行、物料或实体路线"}
		}
		flows, err := productionMaterialFlows(entry.row.info, entry.row.recipe)
		if err != nil {
			return err
		}
		want := exact.MustQuo(exact.Mul(flows.recycle[entry.item], exact.Int(int64(entry.row.count))), exact.Int(int64(entry.row.info.MachineCount)))
		if !exact.IsPositive(want) || !exact.Equal(entry.rate, want) {
			return &blueprint.Error{Code: "GEN_E_FLOW", Message: "机器回流份额与毛输入/输出的共同部分不守恒"}
		}
		route := entry.route
		if len(route.path) < 2 || route.start != route.path[0] || route.end != entry.returned || route.path[len(route.path)-1] != entry.returned {
			return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "机器回流带没有从优先出货口连接到优先回料口"}
		}
		if err := validateBusFabricChain(route.path, indices); err != nil {
			return err
		}
		if err := validateRecycleIntake(entry, indices); err != nil {
			return err
		}
		var input []*placed
		for index, item := range entry.row.recipe.Items {
			if item == entry.item {
				input = entry.row.line.inputs[index]
			}
		}
		output := entry.row.line.outputForItem(entry.item)
		producer := append(append([]*placed{}, output...), entry.source...)
		for i, j := 0, len(output)-1; i < j; i, j = i+1, j-1 {
			producer[i], producer[j] = producer[j], producer[i]
		}
		if err := validateBusFabricChain(producer, indices); err != nil {
			return err
		}
		if err := validateRecycleOutput(entry, producer, indices); err != nil {
			return err
		}
		// 回流链、共同毛出货段和共同机器进料段各叠加一次；新料与净出口按独立容量
		// 核算，不能以未承诺的逐帧速度限制假装库存和启动已经验证。
		seen := map[*placed]bool{}
		parts := append(append(append(append([]*placed{}, producer...), route.path...), entry.intake...), input...)
		parts = append(parts, entry.returnedPath...)
		for _, belt := range parts {
			if !seen[belt] {
				beltLoads[belt] = exact.Add(beltLoads[belt], entry.rate)
				seen[belt] = true
			}
		}
		if exact.Cmp(exact.Add(entry.rate, entry.netOutput), b.logistics.beltCapacity) > 0 || exact.Cmp(exact.Add(entry.rate, entry.netInput), b.logistics.beltCapacity) > 0 {
			return &blueprint.Error{Code: "GEN_E_PORT_CAPACITY", Message: "机器回流物品毛输入或毛输出超过所选单带能力"}
		}
	}
	if len(b.machineRecycles) > 0 {
		checks := b.logistics.Checks[:0]
		for _, check := range b.logistics.Checks {
			if check.RuleID != "machine-local-recycle" && check.RuleID != "machine-recycle-startup" {
				checks = append(checks, check)
			}
		}
		b.logistics.Checks = append(checks, LogisticsCheck{RuleID: "machine-local-recycle", Status: "passed", Message: fmt.Sprintf("%d条机器内部毛流已接入本地优先回收链；规范净边不变，毛输入/输出和实际共享带独立核算", len(b.machineRecycles))}, LogisticsCheck{RuleID: "machine-recycle-startup", Status: "unverified", Message: "回料优先于新料、循环优先于净出货；零净输入的自催化物品仍需启动预充，离线不验证库存、回压或连续运行时序"})
	}
	return nil
}

// validateRecycleGate 职责：逐参数确认分流器优先槽与预设没有被替换；使用：最终回流核验；边界：不接受仅有图标而缺少优先配置的普通分流器。
func validateRecycleGate(gate *placed, priority int8, filter, quarterTurns int, indices map[*placed]int) error {
	wantYaw := float32((90 + 90*quarterTurns) % 360)
	if gate == nil || gate.record.ItemID != 2020 || gate.record.ModelIndex != 38 || gate.record.Yaw != wantYaw || len(gate.record.Parameters) != 6 || int(gate.record.FilterID) != filter {
		return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "机器回流优先门原型、模型、方向或过滤物品不符"}
	}
	if _, exists := indices[gate]; !exists {
		return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "机器回流优先门引用蓝图外建筑"}
	}
	for slot := 0; slot < 4; slot++ {
		want := int32(0)
		if int(priority) == slot {
			want = 1
		}
		if gate.record.Parameters[slot] != want {
			return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "机器回流优先槽配置缺失或错误"}
		}
	}
	if gate.record.Parameters[4] != 1<<priority || gate.record.Parameters[5] != int32(filter) {
		return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "机器回流优先预设或物品过滤配置错误"}
	}
	return nil
}
