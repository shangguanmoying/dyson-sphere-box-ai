package generator

import (
	"context"
	"reflect"

	core "DysonSphereBox/helper/blueprint/build/core"
	"DysonSphereBox/helper/blueprint/build/workflow"
)

// stationTrialSet 将同一窗口内的专用产线与通用塔场分轮，专用产线需要通过完整物理与形状检查。
type stationTrialSet struct {
	Kind   string `json:"kind"`
	Window string `json:"window"`
}

func stationTrialSets(key workflow.ArtifactKey[[]core.StationCandidateSpec]) workflow.StateProvider {
	return workflow.StateProvider{Name: "station.trial-sets", Type: reflect.TypeFor[[]stationTrialSet](), Requires: []workflow.Artifact{key.Ref()}, Resolve: func(_ context.Context, s *workflow.StepContext) (any, error) {
		specs, err := workflow.Read(s, key)
		if err != nil {
			return nil, err
		}
		found := map[string]bool{}
		for _, spec := range specs {
			found[spec.ProductionTrialClass()] = true
		}
		sets := make([]stationTrialSet, 0, len(found))
		for _, kind := range []string{"fixed", "periodic", "foundry-overflow", "mall", "mall-alternate", "collider", "refinery-cells", "refinery", "regional-priority", "native-output-ratios", "terminal-supply-shares", "coproduct-overflow", "terminal-seams", "production-street", "whole-row-supply", "priority", "general"} {
			if found[kind] {
				window := "settled"
				if kind == "mall" || kind == "priority" || kind == "native-output-ratios" {
					window = "finite"
				}
				sets = append(sets, stationTrialSet{Kind: kind, Window: window})
			}
		}
		return sets, nil
	}}
}

// SelectStationSet 在本轮独占工作区内取对应的实际塔规格，保持窗口中的稳定顺序。
func (t *toolset) SelectStationSet(_ context.Context, s *workflow.StepContext, args stationTrialSet) error {
	specs, err := workflow.Read(s, t.keys.station)
	if err != nil {
		return err
	}
	selected := make([]core.StationCandidateSpec, 0, len(specs))
	for _, spec := range specs {
		if spec.ProductionTrialClass() == args.Kind {
			selected = append(selected, spec)
		}
	}
	return workflow.Stage(s, t.keys.station, selected)
}
