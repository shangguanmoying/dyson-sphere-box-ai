package build

// 文件职责：证明按同一高度比较的某个已生成前缀无法改善当前完整路线。
// 使用：普通及原生密铺的无合流候选；边界：只比较可采纳的代价下界，尾链合流、同价择短与全部原回退继续参与。

import "math"

// densePrefixCanBeat 职责：加总已知前缀、无障碍整数主路下界和真实目标后缀的米格成本；使用：已有合格完整路线后。
// 边界：只拒绝所有相同窗口目标都严格更贵的前缀，并为真实逐段浮点累加保留余量。
func (env *transportEnvironment) densePrefixCanBeat(prefix []vector, prefixCost, bestCost float64, portals []denseRoutePortal) bool {
	if len(prefix) == 0 || len(portals) == 0 || math.IsInf(bestCost, 1) {
		return true
	}
	start := prefix[len(prefix)-1]
	if !transportGoalExactGrid(start) {
		return true
	}
	field := env.corridorPotential
	var startPotential float64
	var hasPotential bool
	if env.preferCorridor && field != nil && field.version == env.version &&
		float64(field.minX) <= env.minimum.x && float64(field.minY) <= env.minimum.y &&
		float64(field.minX+field.width-1) >= env.maximum.x && float64(field.minY+field.height-1) >= env.maximum.y {
		startPotential, hasPotential = field.distanceAt(start)
	}
	for _, portal := range portals {
		if len(portal.points) == 0 {
			return true
		}
		goal := portal.points[len(portal.points)-1]
		if !transportGoalExactGrid(goal) {
			return true
		}
		horizontal := math.Abs(start.x-goal.x) + math.Abs(start.y-goal.y)
		if hasPotential {
			if goalPotential, ok := field.distanceAt(goal); ok {
				horizontal = max(horizontal, math.Abs(startPotential-goalPotential))
			}
		}
		lower := prefixCost + horizontal + env.transportElevationLowerBound(start, goal)
		for i := len(portal.points) - 1; i > 0; i-- {
			lower += env.transportStepCost(portal.points[i], portal.points[i-1])
		}
		if !(lower > bestCost+1e-8*(1+lower+bestCost)) {
			return true
		}
	}
	return false
}
