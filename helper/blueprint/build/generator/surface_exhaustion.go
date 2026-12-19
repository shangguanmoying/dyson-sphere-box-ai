package generator

// 文件职责：记录同一次配送生成中已穷尽的邻带试装。
// 使用：邻带首项试装和随后同组完整遍历；边界：仅复用实际完成的全失败证据，不记录取消、截止和成功结果。

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"

	"DysonSphereBox/helper/blueprint"
	core "DysonSphereBox/helper/blueprint/build/core"
	"DysonSphereBox/helper/blueprint/build/workflow"
)

// expandedAttemptInput 职责：读取可能改写布局枚举的全部父级输入；使用：首试装与完整遍历同一入口；边界：未归入同一外层归约时禁用复用。
func expandedAttemptInput(s *workflow.StepContext, a artifacts) (expandedAttemptKey, error) {
	input, err := workflow.Read(s, a.transport)
	if err != nil {
		return expandedAttemptKey{}, err
	}
	window, err := workflow.Read(s, a.searchWindow)
	if err != nil {
		return expandedAttemptKey{}, err
	}
	fallback, err := workflow.Read(s, a.packingFallback)
	if err != nil {
		return expandedAttemptKey{}, err
	}
	return expandedAttemptKey{transport: input, window: window, fallback: fallback, group: adjacentTrialGroup(s.Node())}, nil
}

// ApplyExpandedSurface 职责：正常准备邻带几何并标识首试或全遍历；使用：邻带叶入口；边界：失败证据仍须由完整引擎拒绝事件确认。
func (t *toolset) ApplyExpandedSurface(ctx context.Context, s *workflow.StepContext, args indexArgs) error {
	if err := t.ApplySurface(ctx, s, args); err != nil {
		return err
	}
	state := surfaceExhaustionFrom(ctx)
	if state == nil {
		return nil
	}
	probe, err := workflow.Read(s, t.keys.searchPassProbe)
	if err != nil {
		return err
	}
	key, err := expandedAttemptInput(s, t.keys)
	if err != nil {
		return err
	}
	path, hasApply := strings.CutSuffix(s.Node(), "/apply")
	if !hasApply || key.group == "" || key.transport.Mode() != 2 || key.fallback {
		return nil
	}
	specs, err := workflow.Read(s, t.keys.surfaceSpecs)
	if err != nil {
		return err
	}
	key.surface = specs[args.Index]
	state.begin(path, key, probe)
	return nil
}

// surfaceExhaustionKey 职责：隔离单次生成的证据；使用：工具和候选观察生命周期；边界：不跨请求保留。
type surfaceExhaustionKey struct{}

// expandedAttemptKey 职责：约束可复用的具体地理和布局输入；使用：同一次 prefer-single-band 归约；边界：传输输入为原冻结对象，窗口、规格和备用策略任一变化均实算。
type expandedAttemptKey struct {
	transport *core.PreparedInput
	surface   core.SurfaceCandidateSpec
	window    candidateWindowArgs
	group     string
	fallback  bool
}

// expandedAttempt 职责：为同一试装收集实际配送叶的拒绝凭据；使用：枚举发布以后逐项注销；边界：未登记、重复枚举、未知或成功项不能形成全失败证明。
type expandedAttempt struct {
	key        expandedAttemptKey
	probe      bool
	layout     expandedDistributorLayout
	remaining  map[string]struct{}
	startedSet bool
	incomplete bool
}

// expandedDistributorLayout 职责：保存实际派发的有序配送规格、已准备输入指纹和相对工作链；
// 使用：再次完整枚举后逐项核对；边界：不保存实体、求解器或执行结果。
type expandedDistributorLayout struct {
	chain, prepared string
	specs           []core.DistributorCandidateSpec
}

// surfaceExhaustion 职责：维护待完成试装和已穷尽的内容键；使用：单次 GenerateDetailed；边界：只保存值、路径及不可变输入身份。
type surfaceExhaustion struct {
	mu        sync.Mutex
	pending   map[string]*expandedAttempt
	exhausted map[expandedAttemptKey]expandedDistributorLayout
	// insured 职责：记录已验收的同级保险身份；边界：仅给同一隔离归约的原分支裁掉再向外扩展的阶段。
	insured map[distributorInsuranceKey]struct{}
}

// surfaceExhaustionFrom 职责：取当前运行的旁路证据；使用：邻带提供器和试装入口；边界：无证据时按原候选表执行。
func surfaceExhaustionFrom(ctx context.Context) *surfaceExhaustion {
	state, _ := ctx.Value(surfaceExhaustionKey{}).(*surfaceExhaustion)
	return state
}

// adjacentTrialGroup 职责：识别共用外层归约的首试装和完整遍历；使用：索引同一组的失败证据；边界：严格与其他地理分支不会登记。
func adjacentTrialGroup(path string) string {
	group, _, found := strings.Cut(path, "/prefer-single-band/candidate:")
	if !found {
		return ""
	}
	return group + "/prefer-single-band"
}

// begin 职责：绑定实际进入首试装的叶路径；使用：地理输入成功固定之后；边界：拒绝不同流程或未知路径。
func (s *surfaceExhaustion) begin(path string, key expandedAttemptKey, probe bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil {
		s.pending = make(map[string]*expandedAttempt)
	}
	s.pending[path] = &expandedAttempt{key: key, probe: probe}
}

// visitDistributorGroups 职责：登记首试全部配送叶，或核对全遍历的真实布局是否可以跳过；使用：引擎解析配送组时；
// 边界：缺少任何已派发叶的完整失败证据仍执行原组，所有原失败已由同一外层归约保留。
func (s *surfaceExhaustion) visitDistributorGroups(path, prepared string, specs []core.DistributorCandidateSpec, groups []workflow.CandidateGroup) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for root, attempt := range s.pending {
		if !strings.HasPrefix(path, root+"/") {
			continue
		}
		layout := expandedDistributorLayout{chain: path[len(root):], prepared: prepared, specs: specs}
		if !attempt.probe {
			old, exhausted := s.exhausted[attempt.key]
			return exhausted && reflect.DeepEqual(old, layout)
		}
		if attempt.startedSet {
			attempt.incomplete = true
			return false
		}
		attempt.startedSet = true
		attempt.layout = layout
		attempt.remaining = make(map[string]struct{})
		for ordinal, group := range groups {
			base := fmt.Sprintf("%s/group:%06d:%s", path, ordinal, url.PathEscape(group.ID))
			for index := range group.Items {
				leaf := fmt.Sprintf("%s/candidate:%06d", base, index)
				attempt.remaining[leaf] = struct{}{}
			}
		}
		attempt.incomplete = len(attempt.remaining) == 0
		return false
	}
	return false
}

// observe 职责：只用引擎真实拒绝事件注销配送叶；使用：首个邻带的配送组搜索；边界：成功、未调度和非确定性失败均不能生成证据。
func (s *surfaceExhaustion) observe(event workflow.CandidateEvent) {
	if event.Kind != "rejected" && event.Kind != "succeeded" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for root, attempt := range s.pending {
		if event.Path == root {
			delete(s.pending, root)
			if attempt.probe && event.Kind == "rejected" && attempt.startedSet && !attempt.incomplete && len(attempt.remaining) == 0 &&
				event.Context.Err() == nil && reusableSurfaceRejection(event.Failure) {
				if s.exhausted == nil {
					s.exhausted = make(map[expandedAttemptKey]expandedDistributorLayout)
				}
				s.exhausted[attempt.key] = attempt.layout
			}
			return
		}
		if _, expected := attempt.remaining[event.Path]; expected {
			delete(attempt.remaining, event.Path)
			if event.Kind != "rejected" || event.Context.Err() != nil || !reusableSurfaceRejection(event.Failure) {
				attempt.incomplete = true
			}
			return
		}
	}
}

// reusableSurfaceRejection 职责：核对错误树只含完整确定的领域拒绝；使用：叶和外层地理试装收尾；边界：截止、取消、临时剪枝和无来源汇总一律拒绝复用。
func reusableSurfaceRejection(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || workflow.IsCandidateDeadline(err) {
		return false
	}
	switch failure := err.(type) {
	case *workflow.ExecutionError:
		return failure.Recoverable && failure.Stack == "" && reusableSurfaceRejection(failure.Cause)
	case *workflow.Failure:
		return (failure.Code == "no-candidate" || reusableSurfaceCode(failure.Code)) && reusableSurfaceRejection(failure.Cause)
	case *blueprint.Error:
		return reusableSurfaceCode(failure.Code)
	case interface{ Unwrap() []error }:
		children := failure.Unwrap()
		if len(children) == 0 {
			return false
		}
		for _, child := range children {
			if !reusableSurfaceRejection(child) {
				return false
			}
		}
		return true
	case interface{ Unwrap() error }:
		return reusableSurfaceRejection(failure.Unwrap())
	default:
		return false
	}
}

// reusableSurfaceCode 职责：识别白名单内的真实领域失败；使用：证据树验证；边界：排除优化阶段依赖实时基线的剪枝。
func reusableSurfaceCode(code string) bool {
	return strings.HasPrefix(code, "GEN_E_") && slices.Contains(solutionFailures, code)
}
