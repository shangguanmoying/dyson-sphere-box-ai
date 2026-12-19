package build

// 文件职责：为满载机排选择同侧双层物料轨，并使用地面模板的原型节距。
// 使用：密铺共轨候选和普通塔工序单元在通用直连生产核心内装配相向排。
// 边界：一次单带容量分组同时限制两排；原型槽位、臂跨度与球面碰撞仍完整复验。

import "DysonSphereBox/helper/quant"

// usesCapacityPairedTracks 职责：筛选能共用两条独立实物带的原型和满载流量。
// 使用：统一拆行及机器装配；边界：喷涂、缓存、监测和独立带回退继续使用各自原模板。
func (b *builder) usesCapacityPairedTracks(p productionLine, r quant.Recipe) bool {
	if b.policy == nil {
		return false
	}
	stationPair := b.policy.density == densityStandard && usesStationProcessCells(b.generationCtx)
	densePair := b.policy.density == densityDense && productionPackingOptions(b.generationCtx).PairedRows
	if (!stationPair && !densePair) ||
		!b.policy.logistics.validateConnectedRoutes || !b.policy.lineAssembly.reverseOutputRows ||
		!b.denseSpatial || b.policy.separateBelts || b.policy.lineAssembly.branchSingleRow ||
		b.denseStreetCandidate || b.setting.EnableIntermediateBuffer || b.setting.EnableFlowMonitor ||
		p.MachineCount < 2 || p.IncreasePoints != 0 || !densePairRecipe(p, r) || !referenceLowRecipe(p, r) ||
		!referenceSingleArmsSufficient(p, r, b.setting.InserterLv) {
		return false
	}
	if stationPair && usesCompactStationProcessCells(b.generationCtx) {
		if shape, active := compactStationProcessShapeFrom(b.generationCtx); !active || shape.cells > 1 {
			if _, ground := b.planStandardCompactPair(p, r); ground {
				return false
			}
		}
	}
	if _, specialized := b.generationCtx.Value(quadrantPlanKey{}).(*quadrantPlan); specialized {
		return false
	}
	root, _ := b.generationCtx.Value(densityPolarRootKey{}).(bool)
	if !root {
		return true
	}
	zone, _ := b.generationCtx.Value(densityLatitudeKey{}).(string)
	selection, ok := densityLatitudeSelectionFor(zone)
	return ok && selection.tier <= 3
}

// capacityPairedTrackPitch 职责：按现有地面重复间距给两排留出球面投影余量。
// 使用：拆行跨度和相向排实体装配；边界：保留用户额外间距，不缩小原型静态建造盒。
func capacityPairedTrackPitch(kind, extra int) (float64, error) {
	facts, err := loadAssemblyFacts()
	if err != nil {
		return 0, err
	}
	return machineSpacing(kind, facts.geometry[kind], extra), nil
}
