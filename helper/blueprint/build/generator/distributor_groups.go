package generator

// 文件职责：把配送核心的纯规格分组映射为引擎失败依赖描述。
// 使用：登记的distributor.groups只读提供器；边界：不读取执行结果，不自行触发备用、不运行任何候选。

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	core "DysonSphereBox/helper/blueprint/build/core"
	"DysonSphereBox/helper/blueprint/build/workflow"
)

// distributorGroups 职责：保留核心稳定组序、参数下标及备用因果；使用：状态属性；边界：拒绝同组不一致的条件而非猜测。
func distributorGroups(specs []core.DistributorCandidateSpec) ([]workflow.CandidateGroup, error) {
	groups := []workflow.CandidateGroup{}
	positions := map[string]int{}
	conditions := map[string]core.DistributorFallback{}
	for index, spec := range specs {
		if spec.GroupID == "" {
			return nil, fmt.Errorf("distributor candidate lacks group identity")
		}
		if len(spec.Fallback.AfterGroups) > 0 && (!spec.Fallback.RequireNoSuccess || !spec.Fallback.RequireFailure) {
			return nil, fmt.Errorf("unsupported distributor fallback condition")
		}
		position, exists := positions[spec.GroupID]
		if !exists {
			for _, dependency := range spec.Fallback.AfterGroups {
				if _, ok := positions[dependency]; !ok {
					return nil, fmt.Errorf("distributor group %s has missing or forward dependency %s", spec.GroupID, dependency)
				}
			}
			group := workflow.CandidateGroup{ID: spec.GroupID, Items: []map[string]any{}, AfterNoSuccess: append([]string(nil), spec.Fallback.AfterGroups...)}
			if spec.Fallback.ExcludedFailureCode != "" {
				group.ExcludeFailureCodes = []string{spec.Fallback.ExcludedFailureCode}
			}
			position = len(groups)
			groups = append(groups, group)
			positions[spec.GroupID] = position
			conditions[spec.GroupID] = spec.Fallback
		} else if !reflect.DeepEqual(conditions[spec.GroupID], spec.Fallback) {
			return nil, fmt.Errorf("distributor group %s has inconsistent failure dependencies", spec.GroupID)
		}
		groups[position].Items = append(groups[position].Items, map[string]any{"index": index})
	}
	return groups, nil
}

// distributorLargeFieldProvider 职责：让优先试装的配送大厂在关闭备用组前核验形状。
// 使用：配送候选完成装配和规则检查之后；边界：只读当前候选规格，保留旧组项的 index 参数格式。
func distributorLargeFieldProvider(key workflow.ArtifactKey[selection]) workflow.StateProvider {
	return workflow.StateProvider{Name: "distributor.large-field", Type: reflect.TypeFor[bool](), Requires: []workflow.Artifact{key.Ref()}, Resolve: func(_ context.Context, s *workflow.StepContext) (any, error) {
		choice, err := workflow.Read(s, key)
		if err != nil {
			return nil, err
		}
		return choice.Family == "distributor" && (choice.Distributor.LargeField || choice.Distributor.Recovery), nil
	}}
}

// distributorSurfaceBranch 职责：描述普通地理入口的固定分支；使用：先试保险再开放原搜索；
// 边界：资格不足时只有原搜索，不提前执行其区域验收。
type distributorSurfaceBranch struct {
	Recovery        bool `json:"recovery"`
	CompareApproved bool `json:"compareApproved"`
}

// distributorSurfaceProvider 职责：查询当前运输档位是否需要独立保险；使用：普通地理入口；
// 边界：正常入口已有机会执行一次保险，紧排备用阶段不重复。
func distributorSurfaceProvider(a artifacts) workflow.StateProvider {
	return workflow.StateProvider{
		Name: "distributor.surface-branches", Type: reflect.TypeFor[[]distributorSurfaceBranch](),
		Requires: []workflow.Artifact{a.base.Ref(), a.packingFallback.Ref()},
		Resolve: func(_ context.Context, s *workflow.StepContext) (any, error) {
			input, err := workflow.Read(s, a.base)
			if err != nil {
				return nil, err
			}
			fallback, err := workflow.Read(s, a.packingFallback)
			if err != nil {
				return nil, err
			}
			if fallback || !input.DistributorRecoveryEligible() {
				return []distributorSurfaceBranch{{}}, nil
			}
			return []distributorSurfaceBranch{{Recovery: true, CompareApproved: true}, {CompareApproved: true}}, nil
		},
	}
}

// distributorGroupProvider 职责：声明只读规格到引擎组参数的属性；使用：YAML groups引用；边界：无法访问工具目录、调度器或其他候选状态。
func distributorGroupProvider(key workflow.ArtifactKey[[]core.DistributorCandidateSpec], inputKey workflow.ArtifactKey[*core.PreparedInput]) workflow.StateProvider {
	return workflow.StateProvider{Name: "distributor.groups", Type: reflect.TypeFor[[]workflow.CandidateGroup](), Requires: []workflow.Artifact{key.Ref(), inputKey.Ref()}, Resolve: func(ctx context.Context, s *workflow.StepContext) (any, error) {
		specs, err := workflow.Read(s, key)
		if err != nil {
			return nil, err
		}
		groups, err := distributorGroups(specs)
		if err == nil {
			if state := surfaceExhaustionFrom(ctx); state != nil {
				if parent, ok := strings.CutSuffix(s.Node(), "/$state:distributor.groups"); ok {
					input, err := workflow.Read(s, inputKey)
					if err != nil {
						return nil, err
					}
					if state.visitDistributorGroups(parent, input.Fingerprint(), specs, groups) {
						return []workflow.CandidateGroup{}, nil
					}
				}
			}
		}
		return groups, err
	}}
}
