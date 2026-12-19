package generator

// 文件职责：在既有配送地理顺序中识别已成功的同级保险。
// 使用：原搜索仍运行原圈的全部窗口，并保留已获准优先的邻带首项试装。
// 边界：只在同一隔离归约已有完整区域验收成品时，跳过原圈无解之后的邻带全遍历。

import (
	"context"
	"reflect"
	"strings"

	core "DysonSphereBox/helper/blueprint/build/core"
	"DysonSphereBox/helper/blueprint/build/workflow"
)

// distributorInsuranceCandidateBoundary 职责：识别原保险归约的候选边界；使用：成功事件与原分支状态查询；边界：其它候选节点不授予裁剪资格。
const distributorInsuranceCandidateBoundary = "/recovery-and-original/candidate:"

// distributorInsuranceKey 职责：将已验证保险绑定本次归约和运输输入；使用：兄弟分支只读资格查询；边界：不缓存可变几何或发布成品。
type distributorInsuranceKey struct {
	group, input string
}

// observeDistributorInsurance 职责：只接受已提交区域验收的保险成功事件；
// 使用：配送候选同步观察；边界：子候选、中途验收、取消和其它运输档均不能终止原地理搜索。
func (s *surfaceExhaustion) observeDistributorInsurance(event workflow.CandidateEvent, a artifacts) {
	group, leaf, found := strings.Cut(event.Path, distributorInsuranceCandidateBoundary)
	if !found || leaf != "000000" || event.Kind != "succeeded" || event.Snapshot == nil ||
		event.Context == nil || event.Context.Err() != nil {
		return
	}
	choice, err := workflow.SnapshotRead(event.Snapshot, a.choice, "")
	if err != nil || choice.Family != "distributor" || !choice.Distributor.Recovery {
		return
	}
	if _, err := workflow.SnapshotRead(event.Snapshot, a.approved, ""); err != nil {
		return
	}
	input, err := workflow.SnapshotRead(event.Snapshot, a.transport, "")
	if err != nil || input == nil || input.Fingerprint() == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.insured == nil {
		s.insured = make(map[distributorInsuranceKey]struct{})
	}
	s.insured[distributorInsuranceKey{group: group, input: input.Fingerprint()}] = struct{}{}
}

// hasSameBandInsurance 职责：查询正在运行的原分支是否已有同级保险；
// 使用：只有进入已获准的邻带分支才查询；边界：仍由原归约比较真实成品，当前状态不提供蓝图或证明。
func (s *surfaceExhaustion) hasSameBandInsurance(path, fingerprint string) bool {
	group, leaf, found := strings.Cut(path, distributorInsuranceCandidateBoundary)
	if !found || !strings.HasPrefix(leaf, "000001/") {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.insured[distributorInsuranceKey{group: group, input: fingerprint}]
	return ok
}

// distributorAwareAdjacentTrials 职责：保留公共邻带顺序并询问配送保险；
// 使用：common/adjacent 的现有候选表；边界：原圈及已授权优先的首项试装都继续执行，非配送或无保险时保留完整列表。
func distributorAwareAdjacentTrials(key workflow.ArtifactKey[*core.PreparedInput]) workflow.StateProvider {
	return workflow.StateProvider{
		Name: "surface.adjacent-trials", Type: reflect.TypeFor[[]surfaceAlternative](),
		Requires: []workflow.Artifact{key.Ref()},
		Resolve: func(ctx context.Context, step *workflow.StepContext) (any, error) {
			input, err := workflow.Read(step, key)
			if err != nil {
				return nil, err
			}
			state := surfaceExhaustionFrom(ctx)
			insured := state != nil && input.Mode() == 2 && state.hasSameBandInsurance(step.Node(), input.Fingerprint())
			return insuranceAwareSurfaceTrials(input.PreferAdjacentWindow(), insured), nil
		},
	}
}

// insuranceAwareSurfaceTrials 职责：构造公共有序地理序列；使用：邻带状态属性；边界：仅剔除比已验收保险低一级的完整邻带搜索。
func insuranceAwareSurfaceTrials(preferProbe, insured bool) []surfaceAlternative {
	trials := []surfaceAlternative{}
	if preferProbe {
		trials = append(trials, surfaceAlternative{Alternative: "adjacent", Probe: true})
	}
	trials = append(trials, surfaceAlternative{Alternative: "strict"})
	if !insured {
		trials = append(trials, surfaceAlternative{Alternative: "adjacent"})
	}
	return trials
}
