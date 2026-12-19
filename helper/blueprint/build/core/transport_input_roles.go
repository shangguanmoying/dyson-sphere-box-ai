package build

import (
	"math"
	"sort"
)

// 文件职责：维护直连输入的配方/供剂实体身份。
// 使用：普通mode1与街道附件共同绑定；边界：同物料的两个用途保持独立带头，不复制规范需求。

// inputEndpoint 职责：按规范lane用途返回真实消费者入口；使用：最终端口绑定；边界：未带用途元数据的兼容路线仍读原inputs。
func (row *transportRow) inputEndpoint(item int, role productionInputRole) *placed {
	if role == sprayInputRole && row.sharedDoseInput != nil {
		return row.sharedDoseInput
	}
	if role == sprayInputRole && row.sprayInput != nil {
		return row.sprayInput
	}
	return row.inputs[item]
}

// allInputEndpoints 职责：返回去重的全部输入实体；使用：接驳预留和出货过滤区避让；边界：配方与供剂同item不因map键相同而丢失。
func (row *transportRow) allInputEndpoints() []*placed {
	result := []*placed{}
	seen := map[*placed]bool{}
	items := make([]int, 0, len(row.inputs))
	for item := range row.inputs {
		items = append(items, item)
	}
	sort.Ints(items)
	for _, item := range items {
		input := row.inputs[item]
		if input != nil && !seen[input] {
			seen[input] = true
			result = append(result, input)
		}
	}
	if row.sprayInput != nil && !seen[row.sprayInput] {
		result = append(result, row.sprayInput)
	}
	return result
}

// prepareConnectedInputStub 职责：为指定输入用途保留原有连续接驳与逐lane端口；使用：普通mode1及内部兼容入口；边界：只给匹配用途分配此实体头，不复制需求。
func (b *builder) prepareConnectedInputStub(row *transportRow, item int, role productionInputRole, endpoint *placed) []*placed {
	if role == sprayInputRole && usesCasimirSectionFit(b.generationCtx) && endpoint.a.z > 0 {
		return []*placed{endpoint}
	}
	length := 5
	if b.canConnectOutputBelt() && row.info.IncreasePoints == 0 && !recipeHasMachineRecycle(row.recipe) {
		length = 1
	}
	if shortProductionBelts(b.generationCtx) && b.policy != nil && b.policy.mode == 1 && b.canConnectOutputBelt() &&
		role == recipeInputRole && row.info.IncreasePoints == 0 && !b.setting.EnableIntermediateBuffer {
		length = 1
	}
	if b.policy != nil && b.policy.connectedRows.reservePerRouteInputStubs {
		count := 0
		for _, route := range b.transportRoutes {
			if route.to == row && route.edge.ItemID == item && route.inputRole == role {
				count++
			}
		}
		length = max(length, count*3+2)
	}
	if b.generationCtx != nil {
		if local, _ := b.generationCtx.Value(compactFlyDockKey{}).(bool); local && !recipeHasMachineRecycle(row.recipe) {
			// 单元近接再按实际切线布线，只给独占入口预制一格接头。
			if !b.policy.connectedRows.reservePerRouteInputStubs {
				length = 1
			}
		}
		if _, foundry := b.generationCtx.Value(planarFoundryProfileKey{}).(int); foundry {
			length = 1
		}
		if role == sprayInputRole && compactFoundryDose(b.generationCtx) {
			return []*placed{endpoint}
		}
	}
	if _, active := ribbonPlan(b.generationCtx); active && role == recipeInputRole &&
		row.partitionForItem(item).group > 0 && b.ribbonSerialContinuation(row, item) {
		length = min(length, 2)
	}
	points := []vector{}
	direction := connectedInputOutward(endpoint)
	for step := length; step > 0; step-- {
		points = append(points, vector{endpoint.a.x + float64(step)*direction.x, endpoint.a.y + float64(step)*direction.y, endpoint.a.z})
	}
	stub := b.byPath(points)
	connect(stub[len(stub)-1], endpoint)
	next := 0
	for _, route := range b.transportRoutes {
		if route.to != row || route.edge.ItemID != item || route.inputRole != role {
			continue
		}
		route.end = stub[0]
		if b.policy != nil && b.policy.connectedRows.reservePerRouteInputStubs {
			route.end = stub[next*3+1]
			next++
		}
	}
	return stub
}

// connectedInputOutward 职责：避免西向接头折回已有反向轨道；使用：反向机器行与双排尾组；边界：原西侧接入未侵入轨道时保留原布局，不改动合法的垂直接驳。
func connectedInputOutward(endpoint *placed) vector {
	direction := vector{x: -1}
	if endpoint == nil || endpoint.output == nil || !surfaceIsBelt(endpoint.output.record.ItemID) {
		return direction
	}
	dx, dy := endpoint.a.x-endpoint.output.a.x, endpoint.a.y-endpoint.output.a.y
	if dx > 1e-8 && math.Abs(dy) < 1e-8 {
		return vector{x: 1}
	}
	return direction
}

// bindSprayInput 职责：登记供剂头并保留旧非双用途map兼容；使用：普通喷涂准备和独立附件；边界：已存在的机器原料头不被替换。
func (row *transportRow) bindSprayInput(item int, head *placed) {
	row.sprayInput = head
	if row.inputs[item] == nil {
		row.inputs[item] = head
	}
}
