package build

// 文件职责：提供超密度全场布局的端口旋转与独立单去向出货证明。
// 使用：空间搜索和最终物流核验；边界：不能省略多去向分流或用无过滤混带冒充独立物料。

// denseRotateVector 职责：旋转局部端口方向；使用：全场四向摆放；边界：高度不变。
func denseRotateVector(point vector, turns int) vector {
	for step := 0; step < (turns%4+4)%4; step++ {
		point.x, point.y = point.y, -point.x
	}
	return point
}

// canConnectOutputBelt 标识使用独立产物轨的装配器，包含普通直连与采用同一实体拓扑的空间布局。
func (b *builder) canConnectOutputBelt() bool {
	return b.denseSpatial || b.policy != nil && b.policy.mode == 1 && !b.policy.separateBelts
}

// validateDirectOutput 职责：逐段核对无中转臂的出货链；使用：直连和空间布局的物流终检；边界：按实际机器槽、独立物料轨及去向证明。
func (b *builder) validateDirectOutput(route *transportRoute) error {
	if route.cascade != nil {
		return b.validateCascadeDirectOutput(route)
	}
	if route.from != nil && route.from.terminalShare != nil {
		return b.checkTerminalShareRoute(route, nil)
	}
	if handled, err := b.proveFoundryConsumptionOverflow(route); handled {
		return err
	}
	if route.trunkContinuation {
		return b.validateOutputTrunkContinuation(route)
	}
	if route.from != nil && route.from.buffers[route.edge.ItemID] != nil {
		return b.validateBufferedDirectOutput(route)
	}
	if handled, err := b.validateDenseProducerSplitOutput(route); handled {
		return err
	}
	if handled, err := b.validateDenseMaterialDirectOutput(route); handled {
		return err
	}
	fail := func(reason string) error {
		return transportAllocationError(route.edge, route.rate, "独立出货直连无效："+reason)
	}
	if !b.canConnectOutputBelt() || route.from == nil || route.from.line == nil || len(route.path) == 0 {
		return fail("没有完整生产行或实体出货路径")
	}
	row := route.from
	if productionSprayItem(row.info) == route.edge.ItemID {
		if err := validateDenseConnectedSelfBranch(row, route.edge.ItemID); err != nil {
			return fail(err.Error())
		}
	}
	for _, recycle := range row.recycles {
		if recycle.item == route.edge.ItemID {
			return b.validateRecycleDirectOutput(route, recycle)
		}
	}
	count := 0
	for _, other := range row.outputs {
		if other.edge.ItemID == route.edge.ItemID {
			count++
			if other != route {
				return fail("同一产物存在其它去向")
			}
		}
	}
	belts := row.line.outputForItem(route.edge.ItemID)
	if count != 1 || len(belts) == 0 || belts[0] != route.start || route.path[0] != route.start {
		return fail("未接到实际独立产物带")
	}
	for i := len(belts) - 1; i > 0; i-- {
		if belts[i].output != belts[i-1] {
			return fail("机器出货带内部断开")
		}
	}
	members := map[*placed]bool{}
	for _, belt := range belts {
		members[belt] = true
	}
	machines := map[*placed]bool{}
	for _, machine := range row.line.machines {
		machines[machine] = true
	}
	feeds := 0
	for _, entity := range row.line.all {
		if machines[entity.input] && members[entity.output] {
			feeds++
			if len(row.recipe.Results) > 1 && int(entity.record.FilterID) != route.edge.ItemID {
				return fail("多产物机器端没有明确过滤")
			}
		}
	}
	if feeds == 0 {
		return fail("没有真实机器出货臂")
	}
	return nil
}
