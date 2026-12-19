package build

// 文件职责：在已验证的共享供料布局旁保留有限的独立供料试排。
// 使用：小型普通物流塔精修；边界：候选仍重新装配、布设监测器并执行完整终检。

import "slices"

// smallStationSupplyRefineMaxMachines 职责：限制重排的机器规模；使用：已验证塔布局精修；边界：超过上限沿用原搜索。
const smallStationSupplyRefineMaxMachines = 24

// permitsIndependentSupply 职责：核对独立供料精修应用范围；使用：派生和装配；边界：仅复用普通行规格，不改写依赖共享供料的专用拓扑。
func (spec StationCandidateSpec) permitsIndependentSupply(req Request, policy *assemblyPolicy) bool {
	if policy == nil || !policy.sharedSupply || policy.separateBelts || req.Density != densityStandard ||
		!req.Setting.EnableFlowMonitor || req.Plan.MachineCount > smallStationSupplyRefineMaxMachines ||
		spec.Kind != "blackbox" {
		return false
	}
	return spec == (StationCandidateSpec{
		Kind: spec.Kind, Density: spec.Density, InputFingerprint: spec.InputFingerprint, StationID: spec.StationID,
		Order: spec.Order, MaxSpan: spec.MaxSpan, Refine: spec.Refine, LinearTowers: spec.LinearTowers,
		HeightChoice: spec.HeightChoice, IndependentStations: spec.IndependentStations, WarperStock: spec.WarperStock,
		RowPacking: spec.RowPacking, IndependentSupply: spec.IndependentSupply, NearbyInputPorts: spec.NearbyInputPorts,
	})
}

// StationIndependentSupplyRefinements 职责：在实际共享外供入口的布局旁试排独立供料。
// 使用：已验证塔布局的精修；边界：只试获选行和有限基础行，全部用真实塔数、包络和线路比较。
func (snapshot VerifiedSnapshot) StationIndependentSupplyRefinements(spec StationCandidateSpec) []StationCandidateSpec {
	geometry := snapshot.geometry.data
	if geometry == nil || snapshot.validation.data == nil || snapshot.validation.data.geometry != geometry ||
		geometry.evidence == nil || geometry.evidence.polarFrame != nil || spec.IndependentSupply ||
		!spec.permitsIndependentSupply(geometry.request, geometry.evidence.policy) {
		return nil
	}
	plan := geometry.evidence.denseMaterialNetworks
	if plan == nil || !plan.committed {
		return nil
	}
	shared := false
	for source, members := range plan.members {
		if source.from == nil && source.edge.FlowKind == "external-input" && len(members) > 1 {
			shared = true
			break
		}
	}
	if !shared {
		return nil
	}
	spec.IndependentSupply = true
	result := []StationCandidateSpec{spec}
	// 独立供料会改变端口位置和走线代价，获选的共用机排未必适合独立塔口。
	for _, plan := range stationRowPlans() {
		trial := plan.spec
		trial.Street, trial.Rotation = false, 0
		trial.InputFingerprint, trial.Density, trial.StationID = spec.InputFingerprint, spec.Density, spec.StationID
		trial.WarperStock = spec.WarperStock
		trial.IndependentSupply, trial.NearbyInputPorts = true, true
		if !slices.Contains(result, trial) {
			result = append(result, trial)
		}
	}
	return result
}
