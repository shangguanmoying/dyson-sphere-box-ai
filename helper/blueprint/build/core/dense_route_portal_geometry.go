package build

// 文件职责：共用端口接驳的物理检查，生成既有侧向候选。
// 使用：主路径、局部搜索及侧向接驳；边界：端点位置、最长带段、端口权限、预留及整链净距由各自检查约束。

import (
	"math"
	"sort"
)

// denseLateralPortals 职责：在调用方固定的侧移距离与邻近整数点中生成真实短链。
// 使用：半格原候选及1/1.5格备用共用全部物理判断；边界：perLevelLimit为0时保留这组有限出口，所有段仍按真实世界净空校验，不因侧移格数获得距离豁免。
func (env *transportEnvironment) denseLateralPortals(endpoint, source, target *placed, preferred vector, sourceSide, fixedGroundStem bool, lengths []float64, perLevelLimit int) []denseRoutePortal {
	if env.densePorts == nil || endpoint == nil || fixedGroundStem {
		return nil
	}
	index := env.densePorts
	outward := index.outward(endpoint, preferred, sourceSide)
	linked := index.linkedPortBuildings(endpoint, sourceSide)
	clear := func(path []vector, point vector) bool {
		return env.densePortalPointClear(path, point, source, target, linked)
	}
	byExit := map[vector]denseRoutePortal{}
	for _, length := range lengths {
		for _, sign := range []float64{-1, 1} {
			stem := vector{endpoint.a.x - sign*outward.y*length, endpoint.a.y + sign*outward.x*length, endpoint.a.z}
			base := []vector{endpoint.a}
			if !clear(base, stem) {
				continue
			}
			base = append(base, stem)
			for z := math.Floor(stem.z); z <= min(float64(transportMaxHeight), math.Ceil(stem.z)+1); z++ {
				for dx := -1.; dx <= 1; dx++ {
					for dy := -1.; dy <= 1; dy++ {
						point := vector{math.Round(stem.x) + dx, math.Round(stem.y) + dy, z}
						if !clear(base, point) {
							continue
						}
						candidate := denseRoutePortal{points: []vector{endpoint.a, stem, point}, height: max(endpoint.a.z, z)}
						candidate.cost = denseRouteLength(candidate.points)
						if old, ok := byExit[point]; !ok || candidate.cost < old.cost-1e-9 {
							byExit[point] = candidate
						}
					}
				}
			}
		}
	}
	portals := make([]denseRoutePortal, 0, len(byExit))
	for _, p := range byExit {
		portals = append(portals, p)
	}
	sort.Slice(portals, func(i, j int) bool {
		a, b := portals[i], portals[j]
		if a.height != b.height {
			return a.height < b.height
		}
		if math.Abs(a.cost-b.cost) > 1e-9 {
			return a.cost < b.cost
		}
		x, y := a.points[2], b.points[2]
		if x.x != y.x {
			return x.x < y.x
		}
		if x.y != y.y {
			return x.y < y.y
		}
		return x.z < y.z
	})
	out := []denseRoutePortal{}
	levels := map[int]int{}
	for _, p := range portals {
		level := int(math.Ceil(p.height))
		if perLevelLimit <= 0 || levels[level] < perLevelLimit {
			out = append(out, p)
			levels[level]++
		}
	}
	return out
}

// densePortalPointClear 职责：统一有限接驳的新节点、真实连续段、端三跳权限及路径自距判断。
// 使用：半格、外侧及先升层源端接驳共用；边界：不豁免已有端点以外的节点，不放宽米制段长或连续预留。
func (env *transportEnvironment) densePortalPointClear(path []vector, point vector, source, target *placed, linked map[*placed]int) bool {
	last := path[len(path)-1]
	return env.densePortalNodeClear(point, source, target) &&
		env.densePortalEdgeClear(last, point, source, target, densePortalLinkPermissions(linked, len(path)-1, len(path))) &&
		env.densePorts.densePortalSelfClear(path, point)
}

// densePortalNodeClear 职责：检查有限接驳点的范围、动态净距和预留；使用：半格侧移及局部短链；边界：端点复用权限由边检查单独处理。
func (env *transportEnvironment) densePortalNodeClear(point vector, source, target *placed) bool {
	return point.x >= env.minimum.x && point.x <= env.maximum.x &&
		point.y >= env.minimum.y && point.y <= env.maximum.y && point.z >= 0 && point.z <= transportMaxHeight &&
		env.densePorts.nodeClear(point, nil) && !env.reservedByOther(point, source, target)
}

// densePortalEdgeClear 职责：检查有限接驳边的连续预留和物理净空；使用：两点已在接驳范围时；边界：仅按当前方向及端口跳数授权。
func (env *transportEnvironment) densePortalEdgeClear(first, second vector, source, target *placed, permissions map[*placed][2]bool) bool {
	return env.reservedSpanClear(first, second, source, target) && env.densePorts.spanClearWithLinks(first, second, permissions)
}

// densePortalSelfClear 职责：检查新节点与同一前缀已有各点的净距；使用：路径扩展；边界：总是按当前前缀逐点核对，不在不同前缀间复用结果。
func (index *denseRoutePortIndex) densePortalSelfClear(path []vector, point vector) bool {
	world := index.world(point)
	for _, previous := range path {
		delta := index.world(previous).Sub(world)
		if delta.Dot(delta) < denseRouteNodeClearance*denseRouteNodeClearance-1e-9 {
			return false
		}
	}
	return true
}
