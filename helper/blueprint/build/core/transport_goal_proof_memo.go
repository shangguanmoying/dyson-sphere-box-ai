package build

// 文件职责：复用同一真实路线占位下的反向端点证明。
// 使用：多前缀、不同终点组合对同一格点的查询；边界：只缓存穷举闭域和原阈值见证，不把搜索预算耗尽当作无解。

import "math"

// transportGoalProofMemo 职责：保留一次布线的可复用端点证明；使用：原始和备用前缀；边界：完整候选之间不共享可变占位。
type transportGoalProofMemo struct {
	entries     map[transportGoalProofKey]transportGoalProof
	calls, hits int
}

// transportGoalProofKey 职责：绑定反向图的固定语义；使用：同环境和实际端口；边界：临时格点通过证书在查询时核对。
type transportGoalProofKey struct {
	goal, minimum, maximum, sourcePoint, targetPoint vector
	source, target                                   *placed
	version, belts, reservedSpans                    int
}

// goalProofKey 职责：收集搜索区域、实际端口豁免及占位版本；使用：反向证书索引；边界：调用者需要以单路实际静态索引限定生命周期。
func (env *transportEnvironment) goalProofKey(goal vector, source, target *placed) transportGoalProofKey {
	key := transportGoalProofKey{goal: goal, minimum: env.minimum, maximum: env.maximum,
		source: source, target: target, version: env.version, reservedSpans: len(env.reservedSpans)}
	if env.densePorts != nil {
		key.belts = len(env.densePorts.belts)
	}
	if source != nil {
		key.sourcePoint = source.a
	}
	if target != nil {
		key.targetPoint = target.a
	}
	return key
}

// transportGoalProof 职责：保存反向封闭集或达到原预检阈值的见证；使用：跨前缀判断能否省去同一预检；边界：仍需执行后续真实 A*。
type transportGoalProof struct {
	vertices, blocked []vector
	open              bool
}

// applies 职责：检查临时占位和新起点是否保持证明成立；使用：反向预检入口；边界：空闲见证必须仍可通过，闭域前沿必须保持封闭且不能新获起点豁免。
func (proof transportGoalProof) applies(start vector, blocked map[vector]bool) bool {
	if proof.open {
		for _, point := range proof.vertices {
			if blocked[point] && point != start {
				return false
			}
		}
		return true
	}
	for _, point := range proof.vertices {
		if math.Abs(point.x-start.x)+math.Abs(point.y-start.y)+math.Abs(point.z-start.z) <= 1 {
			return false
		}
	}
	for _, point := range proof.blocked {
		if !blocked[point] {
			return false
		}
	}
	return true
}

// store 职责：保存可独立核对的完整证明；使用：反向预检达到见证阈值或穷尽小分量之后；边界：上限只约束缓存占用，额外查询照常计算。
func (memo *transportGoalProofMemo) store(key transportGoalProofKey, open bool, vertices []vector, next vector, blocked []vector) {
	if len(memo.entries) >= 128 {
		if _, exists := memo.entries[key]; !exists {
			return
		}
	}
	if memo.entries == nil {
		memo.entries = make(map[transportGoalProofKey]transportGoalProof)
	}
	proof := transportGoalProof{vertices: append([]vector(nil), vertices...), blocked: append([]vector(nil), blocked...), open: open}
	if open {
		proof.vertices = append(proof.vertices, next)
	}
	memo.entries[key] = proof
}
