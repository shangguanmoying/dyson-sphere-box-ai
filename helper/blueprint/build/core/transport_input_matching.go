package build

// 文件职责：在实物带口全部就位后，将可互换的消费份额匹配给最近的供给端。
// 使用：全局短带布线或独立物流单元精修；边界：只置换同一规范边和同一精确速率的普通进料口，来源、优先门、专用工序和已建连接独立保留。

import (
	"context"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint/build/placement"
)

// interchangeableFeed 职责：识别可用等量供货端替换的工作行输入；使用：建立指派域；边界：真实绑定过的直送、回流、喷涂、分区与优先接口保持原路线。
func interchangeableFeed(r *transportRoute) bool {
	if r == nil || r.to == nil || r.rate == nil || r.rate.Sign() <= 0 || r.inputRole != recipeInputRole || r.edge.ConsumptionTier != 0 ||
		r.cascade != nil || r.priorityInput != nil || r.placedJoin || r.localCofeed || len(r.directArms) != 0 ||
		r.foundryTap || r.foundryOverflow || r.trunkContinuation || r.stationStackInput || r.machineEnds[1] != nil ||
		r.to.processCell != 0 || r.to.terminalShare != nil || r.to.terminalTrunk != nil || len(r.to.recycles) != 0 {
		return false
	}
	source := r.transportSource()
	return (r.edge.FlowKind == "external-input" || r.edge.FlowKind == "internal") &&
		source != nil && r.end != nil && r.end == r.to.inputEndpoint(r.edge.ItemID, r.inputRole)
}

// feedMatchKey 职责：限定同一规范边的等量消费份额；使用：精修前必要条件和真实路由共用；边界：分数精确相等才可属于同组。
type feedMatchKey struct {
	edge, rate string
	owner      int
}

func matchKey(r *transportRoute) feedMatchKey {
	return feedMatchKey{r.edge.ID, r.rate.RatString(), r.to.owner}
}

// HasInterchangeableFeeds 职责：从已通过终检的布局中识别能互换的两份供给；使用：原装配结构上的就近指派精修；
// 边界：只有两个不同的真实源宿才可能节省带长，改变机排拓扑的组合仍在自己的实体上重新判断。
func (s VerifiedSnapshot) HasInterchangeableFeeds() bool {
	if s.dataMismatch() {
		return false
	}
	first := make(map[feedMatchKey]*transportRoute)
	for _, r := range s.geometry.data.evidence.transportRoutes {
		if !interchangeableFeed(r) {
			continue
		}
		k := matchKey(r)
		if prior := first[k]; prior != nil {
			// 必要条件可宽松：同一来源但不同落点也保留给装配阶段复核。
			if prior.end != r.end {
				return true
			}
		} else {
			first[k] = r
		}
	}
	return false
}

// matchTransportInputs 职责：求置换消费端的最小总接线距离；使用：公共装配器冻结外供带头后、路由预留前；
// 边界：每个实物口收到原来同边同速的全部份额；局部匹配后继续逐路求合法带链并执行全厂守恒和容量证明。
func (b *builder) matchTransportInputs(ctx context.Context, routes []*transportRoute) error {
	groups := make(map[feedMatchKey]int)
	var streams [][]*transportRoute
	for _, r := range routes {
		if !interchangeableFeed(r) || r.transportSource().output != nil {
			continue
		}
		k := matchKey(r)
		i, ok := groups[k]
		if !ok {
			i = len(streams)
			groups[k] = i
			streams = append(streams, nil)
		}
		streams[i] = append(streams[i], r)
	}
	world := func(p vector) placement.Vector {
		if b.polarFrame != nil {
			return b.polarFrame.world(p, 0)
		}
		return placement.Vector{p.x * planarGridLength, p.z * 1.3333333, p.y * planarGridLength}
	}
	changed := false
	for _, stream := range streams {
		// 同一工序极大时分批精确匹配，避免让平方成本表随工厂规模无界增长。
		for group := range slices.Chunk(stream, 96) {
			if err := ctx.Err(); err != nil {
				return err
			}
			if len(group) < 2 {
				continue
			}
			type sink struct {
				row  *transportRow
				head *placed
			}
			sinks := make([]sink, len(group))
			positions := make([]placement.Vector, len(group))
			for i, r := range group {
				sinks[i] = sink{r.to, r.end}
				positions[i] = world(r.end.a)
			}
			costs := make([][]float64, len(group))
			for i, r := range group {
				origin := world(r.transportSource().a)
				costs[i] = make([]float64, len(group))
				for j, p := range positions {
					d := origin.Sub(p)
					costs[i][j] = math.Sqrt(d.Dot(d))
				}
			}
			slots, ok := stripPortAssignment(costs)
			if !ok {
				continue
			}
			before, after := 0., 0.
			for i, slot := range slots {
				before += costs[i][i]
				after += costs[i][slot]
			}
			if before-after < 1e-6 {
				continue
			}
			changed = true
			for i, slot := range slots {
				group[i].to, group[i].end = sinks[slot].row, sinks[slot].head
			}
		}
	}
	if !changed {
		return unchangedPackingRefinement(ctx, ProductionPackingOptions{MatchInputs: true})
	}
	return ctx.Err()
}
