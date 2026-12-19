package build

// 文件职责：在确定的原生纬度中事务式适配机器分拣器及同物料取货点。
// 使用：第4档整厂补电前；边界：不改机器朝向、带路、碰撞阈值或设备等级。

import (
	"context"
	"fmt"
	"math"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
)

// alignNativeInserterPorts 职责：按真实槽位调整不合法臂端点并重标定货物采样；使用：已定位的单Area整厂；边界：完整校验成功才提交，失败恢复全部引用与端点。
func (b *builder) alignNativeInserterPorts(ctx context.Context, encoding *surfaceEncoding, records []blueprint.Building) (result []blueprint.Building, err error) {
	if encoding == nil || encoding.planar || encoding.plan == nil || encoding.plan.GridSegment != 200 || encoding.plan.PrimaryAreaIndex != 0 || (len(encoding.areas) != 1 && !encoding.rootCoordinates) || encoding.relocation != nil || len(records) != len(b.all) || len(records) == 0 {
		return nil, &blueprint.Error{Code: "GEN_E_SURFACE_UNVERIFIED", Message: "原生端口适配需要已定位的200分段单Area实体"}
	}
	if int(encoding.areas[0].AreaSegments) != longitudeSegmentCount(encoding.plan.AnchorLatitudeGrid, 200) || !candidateFitsRing(encoding.plan.AnchorLatitudeGrid, 0, int(encoding.areas[0].Height)-1, int(encoding.areas[0].Width), 200) {
		return nil, &blueprint.Error{Code: "GEN_E_SURFACE_UNVERIFIED", Message: "原生单元的区域段数与实际纬度不匹配"}
	}
	for i, p := range b.all {
		r := records[i]
		if r.Index != int32(i) || r.AreaIndex != 0 || r.ItemID != p.record.ItemID || r.ModelIndex != p.record.ModelIndex || r.Yaw != p.record.Yaw || r.Yaw2 != p.record.Yaw2 || r.LocalOffset != (blueprint.Point{X: float32(p.a.x), Y: float32(p.a.y), Z: float32(p.a.z)}) || r.LocalOffset2 != (blueprint.Point{X: float32(p.b.x), Y: float32(p.b.y), Z: float32(p.b.z)}) {
			return nil, &blueprint.Error{Code: "GEN_E_SURFACE_UNVERIFIED", Message: "原生端口记录与当前实体坐标不一致"}
		}
	}
	snapshots := make([]placed, len(b.all))
	for i, p := range b.all {
		snapshots[i] = *p
	}
	checks := 0
	if b.logistics != nil {
		checks = len(b.logistics.Checks)
	}
	defer func() {
		if err != nil {
			for i, p := range b.all {
				*p = snapshots[i]
			}
			if b.logistics != nil {
				b.logistics.Checks = b.logistics.Checks[:checks]
			}
		}
	}()
	result = append([]blueprint.Building(nil), records...)
	trial, plan := *encoding, *encoding.plan
	plan.Bands = append([]SurfaceBandPlan(nil), encoding.plan.Bands...)
	trial.plan = &plan

	if err = b.alignNativeTankPorts(ctx, &trial, result); err != nil {
		return nil, err
	}
	if err = b.alignNativeSprayChannels(ctx, &trial, result); err != nil {
		return nil, err
	}
	if err = b.rebindReferenceCargo(ctx, &trial, result); err != nil {
		return nil, err
	}
	adjusted, err := b.fitNativeInserterEndpoints(ctx, &trial, result)
	if err != nil {
		return nil, err
	}
	disabled := false
	if err = validateRelocatedSurface(ctx, Request{Setting: Setting{NeedPower: &disabled}}, &trial, result); err != nil {
		return nil, err
	}
	mode, density := 1, densityDense
	if b.policy != nil {
		mode, density = b.policy.mode, b.policy.density
	}
	if err = checkNativeRelocatedRemainder(ctx, Request{Mode: mode, Density: density, Setting: Setting{NeedPower: &disabled}}, &trial, result); err != nil {
		return nil, err
	}
	if err = b.validateRelocatedCargoOffsets(&trial, result); err != nil {
		return nil, err
	}
	encoding.plan = trial.plan
	if b.logistics != nil {
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "native-inserter-ports", Status: "passed", Message: fmt.Sprintf("%d根机器臂以最小端点修正通过原生槽位、真实货物采样和动态几何检查", adjusted)})
	}
	return result, nil
}

// checkNativeRelocatedRemainder 职责：补验同一原生锚点上重定位预检未覆盖的规则。
// 使用：alignNativeInserterPorts 的 validateRelocatedSurface 成功后立即调用；边界：期间记录、锚点与规则上下文不变，最终工作流仍独立签发全部证明。
func checkNativeRelocatedRemainder(ctx context.Context, req Request, encoding *surfaceEncoding, records []blueprint.Building) error {
	if err := ctx.Err(); err != nil {
		return previewContextError(err)
	}
	if _, err := verifiedRuleProfile(); err != nil {
		return &blueprint.Error{Code: "GEN_E_COLLISION_UNVERIFIED", Message: err.Error()}
	}
	for _, kind := range [...]RuleKind{RuleReferences, RulePastedSlots, RuleStationPorts, RuleStorageRoof} {
		if _, err := executePlanetRule(ctx, kind, req, encoding, records); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return previewContextError(err)
	}
	// 旧预检在复查静态盒时写入此标记；该检查已由紧接在前的重定位预检执行。
	encoding.plan.CollisionCoverage = "staticBuildColliders"
	recordCandidatePlans(ctx, "native-relocated-rule-overlap", 13, 4, 0)
	return nil
}

// nativeSingleAreaPoint 职责：将真实槽位位置反算为当前单Area坐标；使用：局部端点对齐；边界：仅200分段球面，环向取与原端点最近的等价位置，不调整高度。
func nativeSingleAreaPoint(encoding *surfaceEncoding, point placement.Vector, nearX float64) vector {
	step := float32(2*float32(math.Pi)) / 1000
	latitude := float32(encoding.plan.AnchorLatitudeGrid) * step
	longitudeStep := surfacePasteLongitudeStep(latitude)
	x := math.Atan2(point[0], -point[2]) / float64(longitudeStep)
	period := 2 * math.Pi / float64(longitudeStep)
	x += math.Round((nearX-x)/period) * period
	y := (math.Atan2(point[1], math.Hypot(point[0], point[2])) - float64(latitude)) / float64(step)
	return vector{x: x, y: y}
}
