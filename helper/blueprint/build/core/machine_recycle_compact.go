package build

// 文件职责：在机器行的真实带轨、取货支路与优先门之间选择紧凑接头。
// 使用：紧凑生产候选在全场装箱前试摆；边界：所有试摆实体与正式行隔离，最后仍执行球面和路由终检。

import (
	"errors"
	"fmt"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/utils/exact"
)

// canCompactMachineRecycles 职责：限定可重复试摆出货的行；使用：回流装配开始前；边界：缓存和其它专用净出口保留原装配路径。
func (b *builder) canCompactMachineRecycles(row *transportRow) bool {
	return (compactProductionPorts(b.generationCtx) || shortProductionBelts(b.generationCtx)) && b.canConnectOutputBelt() &&
		b.policy != nil && b.policy.logistics.validateConnectedRoutes && !b.setting.EnableIntermediateBuffer &&
		row.terminalShare == nil && row.terminalTrunk == nil && b.denseMaterialNetworks == nil
}

// findCompactRecycleGate 职责：从最靠近真实带头的合法接线距离开始试摆；使用：正净进料合流门与全部回流优先门；边界：原接驳预算只作为有限搜索边界，无解即淘汰本候选。
func (b *builder) findCompactRecycleGate(row *transportRow, entry *machineRecycle, near, far float64, intake bool, recycle map[int]materialRate) (float64, error) {
	if len(row.line.all) == 0 {
		return 0, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "紧凑回流缺少已装配的机器行"}
	}
	first := slices.Index(b.all, row.line.all[0])
	if first < 0 {
		return 0, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "紧凑回流缺少已装配的机器行"}
	}
	var lastError error
	for x := near; x >= far-1e-6; x-- {
		if err := b.checkGeneration("机器行回流门试摆"); err != nil {
			return 0, err
		}
		err := b.probeCompactRecycleGate(b.all[first:], row, entry, x, intake, recycle)
		if err == nil {
			return x, nil
		}
		var placementError *blueprint.Error
		if !errors.As(err, &placementError) || placementError.Code != "GEN_E_COLLISION" {
			return 0, err
		}
		lastError = err
	}
	return 0, &blueprint.Error{Code: "GEN_E_COLLISION", Message: fmt.Sprintf("机器行物品%d紧凑回流门无可用接头：%v", entry.item, lastError)}
}

// probeCompactRecycleGate 职责：在独立副本重建候选门、已有接头及真实过滤支路；使用：逐门位宽度搜索；边界：尚未装配回流门的其它物料留到后续试摆，规范路线和原始实体不被改动。
// 逻辑流：1. 复制当前机器行 => 2. 装配被试门 => 3. 复用真实出货装配 => 4. 核对同一平面上的真实实体占用。
func (b *builder) probeCompactRecycleGate(entities []*placed, row *transportRow, entry *machineRecycle, x float64, intake bool, recycle map[int]materialRate) error {
	c := newFinalizationCloner()
	draftRow := new(transportRow)
	c.pointers[row] = draftRow
	c.seedPlacedGraph(entities)
	seed := *row
	seed.outputs = nil
	*draftRow = c.buildTransportRow(seed)
	draftEntry := c.buildMachineRecycle(*entry)
	draft := &builder{all: clonePlacedSlice(c, entities), owner: b.owner, policy: b.policy,
		setting: b.setting, models: b.models, generationCtx: b.generationCtx, denseSpatial: b.denseSpatial}
	if intake {
		if err := draft.prepareRecycleIntake(&draftEntry, draftRow.inputStubs[entry.item], x, true); err != nil {
			return err
		}
		draftRow.inputs[entry.item] = draftEntry.fresh
	} else {
		if err := draft.prepareRecycleOutput(&draftEntry, draftRow.line.outputForItem(entry.item)[0], x); err != nil {
			return err
		}
		draftRow.recycles = append(draftRow.recycles, &draftEntry)
	}
	ready := map[int]bool{}
	for _, placed := range draftRow.recycles {
		ready[placed.item] = true
	}
	for _, route := range row.outputs {
		if exact.IsPositive(recycle[route.edge.ItemID]) && !ready[route.edge.ItemID] {
			continue
		}
		trialRoute := *route
		trialRoute.from, trialRoute.filters = draftRow, nil
		draftRow.outputs = append(draftRow.outputs, &trialRoute)
	}
	if err := draft.attachFilteredOutputs(draftRow); err != nil {
		return err
	}
	records, _, _, err := draft.records()
	if err != nil {
		return err
	}
	ctx := b.generationCtx
	encoding := newPlanarRuleEncoding()
	if err := encoding.validateBeltCrossings(ctx, records); err != nil {
		return err
	}
	if err := encoding.validateSplitterClearance(ctx, records); err != nil {
		return err
	}
	return encoding.validateBeltBuildingOccupancy(ctx, records)
}
