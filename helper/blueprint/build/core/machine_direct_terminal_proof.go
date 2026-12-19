package build

// 文件职责：在固定单机组的端口试排中共享不随实体编号改变的真实几何。
// 使用：整块试排和独立末端探针；边界：仅支持追加独立短带或唯一固定箱及其分拣器，最终仍运行公共终检。

import (
	"context"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
)

// machineDirectTerminalMemoKey 职责：限定同一次整块试排的几何缓存；使用：各轨道分支和单口探针；边界：跨装配候选独立。
type machineDirectTerminalMemoKey struct{}

// machineDirectTerminalPrefixKey 职责：绑定当前可回滚的前缀；使用：末端递归；边界：前缀不跟随整个布局快照保存。
type machineDirectTerminalPrefixKey struct{}

// machineDirectTerminalPose 职责：标识正式盒与带节点规则实际使用的记录字段；使用：位置域缓存；边界：记录号在局部域归一，运力由真实选槽和最终物流核对。
type machineDirectTerminalPose struct {
	point, second       blueprint.Point
	angles              [6]float32
	item, model, recipe int16
	in, out             int32
	pick, insert        int8
	span                int32
}

// machineDirectTerminalFactKey 职责：区分短带、交付箱、臂及固定机器端点；使用：缓存已生成的形状；边界：所有记录均为同一切面 Area 0。
type machineDirectTerminalFactKey struct {
	poses [4]machineDirectTerminalPose
	added int
}

// machineDirectTerminalFact 职责：保存局部新增实体的形状；使用：与实际现有前缀交叉核验；边界：有效形状仍可能与当前前缀冲突。
type machineDirectTerminalFact struct {
	shapes machineDirectTrialShapes
	arms   []placement.OwnedBox
	valid  bool
}

// machineDirectTerminalState 职责：递归内积累已证实的前缀几何；使用：试排追加及回滚；边界：外层轨道变更时从真实记录重建。
type machineDirectTerminalState struct {
	count  int
	shapes machineDirectTrialShapes
	arms   []placement.OwnedBox
}

// machineDirectTerminalMark 职责：记录一次成功追加之前的切片长度；使用：从子分支返回时恢复上层；边界：只回滚证明，不触碰实际实体图。
type machineDirectTerminalMark struct {
	state                         *machineDirectTerminalState
	count, buildings, belts, arms int
}

// restore 职责：清除本次成功追加的影响；使用：兄弟分支前；边界：全量规则回退时无增量状态。
func (m machineDirectTerminalMark) restore() {
	if m.state != nil {
		m.state.count = m.count
		m.state.shapes.buildings = m.state.shapes.buildings[:m.buildings]
		m.state.shapes.belts = m.state.shapes.belts[:m.belts]
		m.state.arms = m.state.arms[:m.arms]
	}
}

// machineDirectTerminalPrefix 职责：从当前真实轨道前缀提取完整只读几何；使用：每次独立末端搜索的根；边界：未知拓扑或非法前缀交给原检查。
func (b *builder) machineDirectTerminalPrefix(ctx context.Context) context.Context {
	if ctx.Value(machineDirectTerminalMemoKey{}) == nil {
		return ctx
	}
	records, _, _, err := b.records()
	if err != nil {
		return ctx
	}
	plane := machineDirectPlane(ctx)
	shapes, ok := readMachineDirectTrialShapes(ctx, plane, records, 0)
	if !ok || checkMachineDirectTrialOccupancy(shapes.belts, shapes.buildings) != nil {
		return ctx
	}
	arms, err := plane.surfaceInserterBoxes(ctx, records)
	if err != nil || checkInserterBoxConflicts(ctx, arms) != nil {
		return ctx
	}
	return context.WithValue(ctx, machineDirectTerminalPrefixKey{}, &machineDirectTerminalState{count: len(records), shapes: shapes, arms: arms})
}

// machineDirectTerminalRecords 职责：用同一编号规则构造隔离的实际臂和固定宿主几何；使用：编译新增形状；边界：只接受本地两节独立带或固定箱，臂接真实前缀机器。
func machineDirectTerminalRecords(all []*placed, fixed int, fixedBox bool) ([4]blueprint.Building, bool) {
	var records [4]blueprint.Building
	added := len(all) - fixed
	if fixed < 1 || added < 2 || added > 3 {
		return records, false
	}
	first, arm := all[fixed], all[len(all)-1]
	if !regionIsInserter(arm.record.ItemID) || len(arm.record.Parameters) != 1 {
		return records, false
	}
	host, attachment := arm.input, arm.output
	hostSlot, attachSlot := int32(added), int32(0)
	if host != nil && host.record.RecipeID <= 0 {
		host, attachment = attachment, host
		hostSlot, attachSlot = attachSlot, hostSlot
	}
	if host == nil || host.record.RecipeID <= 0 || !slices.Contains(all[:fixed], host) {
		return records, false
	}
	attachIndex := 0
	if added == 2 {
		if !fixedBox || first.record.ItemID != 2101 || attachment != first || first.input != nil || first.output != nil || arm.input != host {
			return records, false
		}
	} else {
		second := all[fixed+1]
		if !surfaceIsBelt(first.record.ItemID) || !surfaceIsBelt(second.record.ItemID) || first.input != nil || second.input != nil ||
			first.output != second || second.output != nil || first.record.OutputToSlot != 1 || attachment != first && attachment != second ||
			arm.input == host && arm.record.OutputToSlot != -1 {
			return records, false
		}
		if attachment == second {
			attachIndex = 1
		}
	}
	for i, entity := range all[fixed:] {
		records[i] = entity.geometryRecord(int32(i))
	}
	records[added] = host.geometryRecord(int32(added))
	for _, record := range records[:added+1] {
		if record.AreaIndex != 0 || record.ModelIndex <= 0 || record.InputObjIdx != -1 || record.OutputObjIdx != -1 {
			return records, false
		}
	}
	if added == 3 {
		records[0].OutputObjIdx = 1
	}
	if arm.input == host {
		attachSlot = int32(attachIndex)
	} else {
		hostSlot = int32(attachIndex)
	}
	records[added-1].InputObjIdx = hostSlot
	records[added-1].OutputObjIdx = attachSlot
	return records, true
}

// machineDirectTerminalFacts 职责：由正式几何函数生成可重复使用的实际形状；使用：相同机口位置、模型和跨度反复试探时；边界：缓存结果与当前前缀的相交关系无关。
func machineDirectTerminalFacts(ctx context.Context, plane *surfaceEncoding, records [4]blueprint.Building, added int) (machineDirectTerminalFact, bool) {
	memo, _ := ctx.Value(machineDirectTerminalMemoKey{}).(map[machineDirectTerminalFactKey]machineDirectTerminalFact)
	key := machineDirectTerminalFactKey{added: added}
	for i, r := range records[:added+1] {
		pose := machineDirectTerminalPose{
			point: r.LocalOffset, second: r.LocalOffset2,
			angles: [6]float32{r.Yaw, r.Yaw2, r.Pitch, r.Pitch2, r.Tilt, r.Tilt2},
			item:   r.ItemID, model: r.ModelIndex, recipe: r.RecipeID,
			in: r.InputObjIdx, out: r.OutputObjIdx, pick: r.InputFromSlot, insert: r.OutputToSlot,
		}
		if i == added-1 {
			pose.span = r.Parameters[0]
		}
		key.poses[i] = pose
	}
	if fact, known := memo[key]; known {
		return fact, true
	}
	shapes, ok := readMachineDirectTrialShapes(ctx, plane, records[:added], 0)
	if !ok {
		return machineDirectTerminalFact{}, false
	}
	arms, err := plane.surfaceInserterBoxes(ctx, records[:added+1])
	fact := machineDirectTerminalFact{shapes: shapes, arms: arms, valid: err == nil}
	if ctx.Err() == nil && len(memo) < 512 {
		memo[key] = fact
	}
	return fact, true
}

// machineDirectTerminalTrial 职责：兼容未建立增量证明的原试排；使用：当前递归层；边界：未知后缀交回完整记录和规则流程。
type machineDirectTerminalTrial struct {
	arms      machineDirectTrialBoxes
	occupancy machineDirectTrialOccupancy
}

// accept 职责：核对本次实际追加实体并更新前缀；使用：两节带或交付箱试排后；边界：保留臂碰撞和带占用，相同前缀内的状态在回溯时恢复。
func (t *machineDirectTerminalTrial) accept(ctx context.Context, b *builder, begin int, station, checkStatic bool) (machineDirectTerminalMark, bool) {
	plane := machineDirectPlane(ctx)
	state, _ := ctx.Value(machineDirectTerminalPrefixKey{}).(*machineDirectTerminalState)
	if state != nil && state.count == begin && !station && !checkStatic && ctx.Err() == nil {
		if records, ok := machineDirectTerminalRecords(b.all, begin, true); ok {
			if fact, known := machineDirectTerminalFacts(ctx, plane, records, len(b.all)-begin); known {
				return state.append(ctx, len(b.all), fact)
			}
		}
	}
	records, _, _, err := b.records()
	if err == nil && checkStatic {
		err = plane.validateStaticColliders(ctx, records)
	}
	if err == nil {
		err = t.arms.validate(ctx, plane, records, begin)
	}
	if err == nil {
		if station {
			err = plane.validateBeltBuildingOccupancy(ctx, records)
		} else {
			err = t.occupancy.validate(ctx, plane, records, begin)
		}
	}
	return machineDirectTerminalMark{}, err == nil
}

// append 职责：对当前真实前缀执行新增臂盒与带建筑占用检查；使用：缓存形状通过来源校验后；边界：新增形状互斥仍须通过完整分拣器盒规则。
func (state *machineDirectTerminalState) append(ctx context.Context, count int, fact machineDirectTerminalFact) (machineDirectTerminalMark, bool) {
	if !fact.valid || ctx.Err() != nil {
		return machineDirectTerminalMark{}, false
	}
	all := state.arms
	for _, arm := range fact.arms {
		arm.Owner = count - 1
		all = append(all, arm)
	}
	if checkInserterBoxConflicts(ctx, all) != nil ||
		checkMachineDirectTrialOccupancy(fact.shapes.belts, state.shapes.buildings) != nil ||
		checkMachineDirectTrialOccupancy(state.shapes.belts, fact.shapes.buildings) != nil {
		return machineDirectTerminalMark{}, false
	}
	mark := machineDirectTerminalMark{state, state.count, len(state.shapes.buildings), len(state.shapes.belts), len(state.arms)}
	state.count, state.arms = count, all
	state.shapes.buildings = append(state.shapes.buildings, fact.shapes.buildings...)
	state.shapes.belts = append(state.shapes.belts, fact.shapes.belts...)
	return mark, true
}
