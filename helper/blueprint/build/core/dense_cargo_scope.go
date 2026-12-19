package build

// 文件职责：为最终机器带侧建立只读物料窗口身份，覆盖参考臂及普通/并联臂。
// 使用：固定offset跨纬验证；边界：窗口scope不改变生成Nearest锚点白名单，不把未知物料轨道当作已证明。

import "DysonSphereBox/helper/blueprint"

// denseMachineCargoScope 职责：保存真实机器带侧、物料链与喷涂宿主；使用：取放样本身份验证；边界：不记录或修改理想世界坐标。
type denseMachineCargoScope struct {
	arm    *placed
	item   int
	output bool
	track  []*placed
	coater *placed
}

// denseMachineCargoScopes 职责：从最终存活行登记推导每根机器臂的实际物料窗口；使用：原生范围证明；边界：参考元数据独立夹具可直接核验，正式机器臂必须拥有已登记物料行。
func (b *builder) denseMachineCargoScopes() ([]denseMachineCargoScope, error) {
	alive := map[*placed]bool{}
	result := []denseMachineCargoScope{}
	known := map[*placed]int{}
	for _, entity := range b.all {
		alive[entity] = true
		if entity.densityCargo.enabled {
			known[entity] = len(result)
			result = append(result, denseMachineCargoScope{arm: entity, output: entity.densityCargo.output, track: entity.densityCargo.track, coater: entity.densityCargo.coater})
		}
	}
	// 真正的机对机和机器直接投箱没有传送带货物窗口。只接纳可从规范路线、两端实物和槽位核对的臂。
	// 接带的单机端口仍须在最终带分量中证明同种物料和五样本窗口。
	withoutBelt := map[*placed]bool{}
	registered := map[*placed]bool{}
	fail := func() error {
		return &blueprint.Error{Code: "GEN_E_DENSITY_CARGO", Message: "直递或局部带机口与实际端点、物料或槽位不符"}
	}
	for _, route := range b.transportRoutes {
		if len(route.directArms) > 0 {
			if _, err := b.checkProductionDirectTransfer(route, func(p *placed) bool { return alive[p] }); err != nil {
				return nil, err
			}
			for _, arm := range route.directArms {
				withoutBelt[arm] = true
			}
		}
		for side, arm := range route.machineEnds {
			if arm == nil {
				continue
			}
			row, machine, other := route.from, arm.input, arm.output
			if side == 1 {
				row, machine, other = route.to, arm.output, arm.input
			}
			if row == nil || row.line == nil || !alive[arm] || !alive[machine] || !alive[other] || int(arm.record.FilterID) != route.edge.ItemID ||
				machine.record.RecipeID <= 0 || machine.owner != row.owner || !containsPlaced(row.line.machines, machine) {
				return nil, fail()
			}
			if side == 0 && arm.record.InputFromSlot < 0 || side == 1 && arm.record.OutputToSlot < 0 {
				return nil, fail()
			}
			if !surfaceIsBelt(other.record.ItemID) {
				if !(route.isMachineDirect() && other.record.RecipeID > 0 || route.isMachineCollection() && side == 0 && other == route.boundary) {
					return nil, fail()
				}
				withoutBelt[arm] = true
				continue
			}
			if old, ok := known[arm]; ok {
				if result[old].output != (side == 0) || result[old].item != 0 && result[old].item != route.edge.ItemID {
					return nil, fail()
				}
			} else {
				known[arm] = len(result)
				result = append(result, denseMachineCargoScope{arm: arm, output: side == 0, track: []*placed{other}, item: route.edge.ItemID})
			}
			registered[arm] = true
		}
	}
	for _, line := range b.machineLines {
		if line == nil {
			continue
		}
		machines := map[*placed]bool{}
		for _, machine := range line.machines {
			if alive[machine] {
				machines[machine] = true
			}
		}
		type rowScope struct {
			item   int
			track  []*placed
			coater *placed
		}
		inputs, outputs := map[*placed]*rowScope{}, map[*placed]*rowScope{}
		for direction, rows := range [][][]*placed{line.inputs, line.outputRows()} {
			for rowIndex, row := range rows {
				scope := &rowScope{}
				items := line.recipe.Items
				if direction == 1 {
					items = line.recipe.Results
				}
				if rowIndex >= len(items) {
					return nil, &blueprint.Error{Code: "GEN_E_DENSITY_CARGO", Message: "机器物料行缺少可信配方物品身份"}
				}
				scope.item = items[rowIndex]
				members := map[*placed]bool{}
				for _, node := range row {
					if alive[node] && surfaceIsBelt(node.record.ItemID) {
						scope.track = append(scope.track, node)
						members[node] = true
					}
				}
				if direction == 0 {
					scope.coater = b.sharedStationCargoCoater(line, scope.item)
					for _, coater := range line.coaters {
						host, err := b.denseCargoCoaterHost(coater)
						if err != nil {
							return nil, err
						}
						if members[host] {
							scope.coater = coater
							break
						}
					}
					if len(line.coaters) > 0 && scope.coater == nil {
						return nil, &blueprint.Error{Code: "GEN_E_SPRAY_ORDER", Message: "机器取货窗口缺少本物料行的真实喷涂宿主"}
					}
				}
				for _, node := range scope.track {
					if direction == 0 {
						inputs[node] = scope
					} else {
						outputs[node] = scope
					}
				}
			}
		}
		for _, arm := range line.all {
			if !alive[arm] || arm.record.ItemID < 2011 || arm.record.ItemID > 2014 {
				continue
			}
			if withoutBelt[arm] {
				continue
			}
			output := machines[arm.input]
			input := machines[arm.output]
			if !output && !input {
				continue
			}
			var row *rowScope
			if output && !input {
				row = outputs[arm.output]
			} else if input && !output {
				row = inputs[arm.input]
			}
			if row == nil {
				if registered[arm] {
					continue
				}
				return nil, &blueprint.Error{Code: "GEN_E_DENSITY_CARGO", Message: "最终机器臂缺少唯一已登记物料窗口轨道"}
			}
			scope := denseMachineCargoScope{arm: arm, output: output, track: row.track, coater: row.coater, item: row.item}
			if i, exists := known[arm]; exists {
				if result[i].output != output || result[i].item != 0 && result[i].item != row.item {
					return nil, &blueprint.Error{Code: "GEN_E_DENSITY_CARGO", Message: "机器带侧方向与参考身份不符"}
				}
				if result[i].coater != nil && result[i].coater != row.coater {
					return nil, &blueprint.Error{Code: "GEN_E_SPRAY_ORDER", Message: "机器窗口喷涂身份与参考元数据不符"}
				}
				result[i] = scope
			} else {
				known[arm] = len(result)
				result = append(result, scope)
			}
		}
	}
	for _, arm := range b.all {
		if arm.record.ItemID < 2011 || arm.record.ItemID > 2014 {
			continue
		}
		machine := arm.input != nil && arm.input.record.RecipeID > 0 || arm.output != nil && arm.output.record.RecipeID > 0
		if _, exists := known[arm]; machine && !exists && !withoutBelt[arm] {
			return nil, &blueprint.Error{Code: "GEN_E_DENSITY_CARGO", Message: "未登记机器臂不能计入固定offset可用范围"}
		}
	}
	return b.completeCargoWindowScopes(result)
}
