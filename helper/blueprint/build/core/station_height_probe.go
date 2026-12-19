package build

// 文件职责：复用普通物流塔黑盒在同一请求内的相同规格试装列高。
// 使用：普通塔候选；边界：只缓存列高数值，失败、取消、实体、路线和预览继续独立。

import (
	"context"
	"crypto/sha256"
	"encoding/json"

	"DysonSphereBox/helper/quant"
)

// stationHeightProbeSpec 职责：去除列高试装不继承的候选摆位参数。
// 使用：普通黑盒列高缓存键；边界：保留所有模板、运力和上下文选项。
func stationHeightProbeSpec(spec StationCandidateSpec) StationCandidateSpec {
	spec.Order, spec.HeightChoice, spec.Rotation = 0, 0, 0
	spec.MaxSpan, spec.LatitudeSpan, spec.Refine = 0, 0, false
	return spec
}

// stationLayoutHeightCandidates 职责：复用普通黑盒等价试装生成的只读列高表。
// 使用：真实全场装箱之前；边界：有回流、联产、预览或专用布局的候选继续独立试装。
func (b *builder) stationLayoutHeightCandidates(ctx context.Context, req Request, dataset *quant.Dataset, spec StationCandidateSpec) ([]float64, error) {
	work := func() ([]float64, error) { return b.layoutHeightCandidates(ctx, req, dataset, true) }
	registry, _ := ctx.Value(candidateRegistryKey{}).(*candidateRegistry)
	if registry == nil || registry.stationLayoutHeights == nil || b.preview != nil || req.Density != densityStandard ||
		spec.Kind != "blackbox" || spec.Street || spec.HubModules || spec.Quadrants || spec.BranchChains ||
		spec.CompactProcess || spec.CasimirTracks || spec.WidebandRails || spec.SprayStreets || spec.CascadeModel != 0 ||
		b.setting.EnableIntermediateBuffer || spec.InputFingerprint == "" {
		return work()
	}
	input := b.verifiedRowSource(ctx, req, dataset)
	if input == nil || input.fingerprint != spec.InputFingerprint {
		return work()
	}
	for _, p := range req.productions {
		recipe, err := datasetRecipeForProduction(dataset, p)
		if err != nil || len(recipe.Results) != 1 || recipeHasMachineRecycle(recipe) {
			return work()
		}
	}
	data, err := json.Marshal(stationHeightProbeSpec(spec))
	if err != nil {
		return work()
	}
	return registry.stationLayoutHeights.Do(ctx, sha256.Sum256(data), work)
}
