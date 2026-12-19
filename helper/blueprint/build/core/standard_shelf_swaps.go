package build

// 文件职责：为已经选定的普通货架整数槽做有限的等轮廓换位。
// 使用：货架选位结束后、首次平移实体前；边界：只计算槽的排列，不改变路线、槽集合及后续的几何验证。

import (
	"context"
	"math"
	"sort"

	"DysonSphereBox/utils/exact"
)

// 搜索限制用于约束每个普通装箱候选的额外工作，预算以操作数计，边界与墙钟及候选完成次序无关。
const (
	// standardShelfSwapPasses 限制稳定遍历所有单元的轮数。
	standardShelfSwapPasses = 2
	// standardShelfSwapWindow 限制每个单元在相邻目标槽两侧试探的数量。
	standardShelfSwapWindow = 4
	// standardShelfSwapEdgeBudget 限制所有试探对实际路线做增量计分的总次数上界。
	standardShelfSwapEdgeBudget = 16384
	// standardShelfSwapEpsilon 防止浮点噪声触发换位。权重按当前路线最大速率归一。
	standardShelfSwapEpsilon = 1e-7
)

// standardShelfMeasuredUnit 职责：保存原行阵刚体和首次平移前的外框；使用：选槽和换位共用；边界：不重新扫描实体以计算范围。
type standardShelfMeasuredUnit struct {
	unit      denseSpatialUnit
	low, high vector
}

// standardShelfSwapPoint 职责：记录一端的单位及相对整数槽坐标；使用：有向路线距离计算；边界：无端点但仍归属已装箱行时才使用中心。
type standardShelfSwapPoint struct {
	unit int
	x, y float64
}

// standardShelfSwapEdge 职责：保存几何计分所需的有向源宿与流量；使用：增量评估换位；边界：保留真实路线的对象身份与速率。
type standardShelfSwapEdge struct {
	from, to standardShelfSwapPoint
	weight   float64
}

// standardShelfOutline 职责：计算单位放入指定整数槽后的包络；使用：分组和换位前精确核对；边界：保留两轴的分数相位与不平移的高度范围。
func standardShelfOutline(u standardShelfMeasuredUnit, slot surfacePackedBlock) [6]float64 {
	dx := float64(slot.x) - math.Floor(u.low.x)
	dy := float64(slot.y) - math.Floor(u.low.y)
	return [6]float64{u.low.x + dx, u.low.y + dy, u.low.z, u.high.x + dx, u.high.y + dy, u.high.z}
}

// standardShelfSwapEdges 职责：从已有有向物流路线提取可比较的单位间连接；使用：换位准备；边界：已知却不属于本批单位的端点不推测归属。
func standardShelfSwapEdges(ctx context.Context, units []standardShelfMeasuredUnit, routes []*transportRoute) ([]standardShelfSwapEdge, error) {
	type routePoints struct {
		route       *transportRoute
		first, last *placed
	}
	endpoints := make(map[*placed]int)
	work := make([]routePoints, 0, len(routes))
	seen := make(map[*transportRoute]bool, len(routes))
	for _, route := range routes {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if route == nil || !exact.IsPositive(route.rate) || seen[route] {
			continue
		}
		seen[route] = true
		first, last := route.transportSource(), route.end
		if last == nil {
			last = route.priorityInput
			if last == nil && route.to != nil {
				last = route.to.inputEndpoint(route.edge.ItemID, route.inputRole)
			}
		}
		if first != nil {
			endpoints[first] = -1
		}
		if last != nil {
			endpoints[last] = -1
		}
		work = append(work, routePoints{route, first, last})
	}
	if len(work) == 0 {
		return nil, nil
	}
	rows := make(map[*transportRow]int, len(units))
	for i, measured := range units {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		for _, row := range measured.unit.transportRows() {
			if row == nil {
				continue
			}
			if current, exists := rows[row]; exists && current != i {
				rows[row] = -1
			} else {
				rows[row] = i
			}
		}
		if len(endpoints) > 0 {
			for _, entity := range measured.unit.entities {
				if current, wanted := endpoints[entity]; wanted {
					if current == -1 || current == i {
						endpoints[entity] = i
					} else {
						endpoints[entity] = -2
					}
				}
			}
		}
	}
	resolve := func(entity *placed, row *transportRow) (standardShelfSwapPoint, bool) {
		i, found := rows[row]
		if entity != nil {
			i, found = endpoints[entity]
		}
		if !found || i < 0 {
			return standardShelfSwapPoint{}, false
		}
		u := units[i]
		x, y := (u.low.x+u.high.x)/2, (u.low.y+u.high.y)/2
		if entity != nil {
			x, y = entity.a.x, entity.a.y
		}
		x -= math.Floor(u.low.x)
		y -= math.Floor(u.low.y)
		if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
			return standardShelfSwapPoint{}, false
		}
		return standardShelfSwapPoint{i, x, y}, true
	}
	edges := make([]standardShelfSwapEdge, 0, len(work))
	weights := make([]materialRate, 0, len(work))
	maxRate := exact.Zero()
	for _, item := range work {
		a, aOK := resolve(item.first, item.route.from)
		b, bOK := resolve(item.last, item.route.to)
		if aOK && bOK && a.unit != b.unit {
			edges = append(edges, standardShelfSwapEdge{from: a, to: b})
			weights = append(weights, item.route.rate)
			maxRate = exact.Max(maxRate, item.route.rate)
		}
	}
	for i := range edges {
		edges[i].weight = exact.Float64(exact.MustQuo(weights[i], maxRate))
	}
	return edges, nil
}

// standardShelfEdgeDistance 职责：计算两个已移动端点的平面正交距离；使用：固定窗口选择和精确增量打分；边界：是寻路前的代理，不是实际带长。
func standardShelfEdgeDistance(edge standardShelfSwapEdge, a, b surfacePackedBlock) float64 {
	return math.Abs((float64(a.x)+edge.from.x)-(float64(b.x)+edge.to.x)) +
		math.Abs((float64(a.y)+edge.from.y)-(float64(b.y)+edge.to.y))
}

// standardShelfSwapDelta 职责：只重算交换触及的有向边；使用：已通过几何筛选的槽对；边界：两单位共享的边仅计一次，顺序由原路线决定。
func standardShelfSwapDelta(edges []standardShelfSwapEdge, incident [][]int, slots []surfacePackedBlock, unitSlot []int, i, j int) float64 {
	slot := func(unit int) surfacePackedBlock { return slots[unitSlot[unit]] }
	moved := func(unit int) surfacePackedBlock {
		switch unit {
		case i:
			return slot(j)
		case j:
			return slot(i)
		default:
			return slot(unit)
		}
	}
	delta := func(edge standardShelfSwapEdge) float64 {
		a, b := edge.from.unit, edge.to.unit
		return edge.weight * (standardShelfEdgeDistance(edge, moved(a), moved(b)) - standardShelfEdgeDistance(edge, slot(a), slot(b)))
	}
	change := 0.
	for _, k := range incident[i] {
		change += delta(edges[k])
	}
	for _, k := range incident[j] {
		edge := edges[k]
		if edge.from.unit != i && edge.to.unit != i {
			change += delta(edge)
		}
	}
	return change
}

// improveStandardShelfSlots 职责：找出降低有向端点代价的等轮廓槽排列；使用：单纬带普通货架确定槽后；边界：只在唯一生产行的刚体间交换，无有效改进返回 nil。
// 逻辑流：按实际占位和分数相位分组 => 提取可用物流边 => 在主要邻接目标附近有界试探 => 保持原槽顺序返回新的单位索引。
func (b *builder) improveStandardShelfSlots(ctx context.Context, units []standardShelfMeasuredUnit, slots []surfacePackedBlock) ([]int, error) {
	if len(units) < 2 {
		return nil, nil
	}
	groups := make(map[[6]float64][]int)
	outlines := make([][6]float64, len(units))
	keys := make([][6]float64, len(units))
	movable := make([]bool, len(units))
	hasPair := false
	for i, p := range units {
		rows := p.unit.transportRows()
		if len(rows) != 1 || rows[0] == nil || rows[0].count <= 0 || p.unit.bent || p.unit.buffer != nil {
			continue
		}
		key := standardShelfOutline(p, surfacePackedBlock{})
		valid := true
		for _, v := range key {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				valid = false
				break
			}
		}
		if !valid || key[0] > key[3] || key[1] > key[4] || key[2] > key[5] {
			continue
		}
		keys[i], outlines[i], movable[i] = key, standardShelfOutline(p, slots[i]), true
		groups[key] = append(groups[key], i)
		hasPair = hasPair || len(groups[key]) > 1
	}
	if !hasPair {
		return nil, nil
	}
	edges, err := standardShelfSwapEdges(ctx, units, b.transportRoutingRoutes())
	if err != nil || len(edges) == 0 {
		return nil, err
	}
	incident := make([][]int, len(units))
	for k, edge := range edges {
		i, j := edge.from.unit, edge.to.unit
		incident[i] = append(incident[i], k)
		incident[j] = append(incident[j], k)
	}
	unitSlot, slotUnit := make([]int, len(units)), make([]int, len(units))
	for i := range units {
		unitSlot[i], slotUnit[i] = i, i
	}
	remaining := standardShelfSwapEdgeBudget
	changed := false
	// 单纬带 shelf 本来就按纵坐标、横坐标放置，组内索引保留这一顺序。
	for range standardShelfSwapPasses {
		moved := false
		for i := range units {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if !movable[i] || len(incident[i]) == 0 || len(groups[keys[i]]) < 2 || len(incident[i]) > remaining {
				continue
			}
			here := slots[unitSlot[i]]
			targetX, targetY, strongest := 0., 0, 0.
			for _, k := range incident[i] {
				edge := edges[k]
				this, other := edge.from, edge.to
				if this.unit != i {
					this, other = other, this
				}
				there := slots[unitSlot[other.unit]]
				x := float64(there.x) + other.x - this.x
				y := float64(there.y) + other.y - this.y
				attraction := edge.weight * (math.Abs(float64(here.x)-x) + math.Abs(float64(here.y)-y))
				if attraction > strongest {
					strongest, targetX, targetY = attraction, x, there.y
				}
			}
			if strongest <= standardShelfSwapEpsilon {
				continue
			}
			group := groups[keys[i]]
			pivot := sort.Search(len(group), func(k int) bool {
				slot := slots[group[k]]
				return slot.y > targetY || slot.y == targetY && float64(slot.x) >= targetX
			})
			best, bestDelta := -1, -standardShelfSwapEpsilon
			for _, s := range group[max(0, pivot-standardShelfSwapWindow):min(len(group), pivot+standardShelfSwapWindow)] {
				j := slotUnit[s]
				if j == i || here.band != slots[s].band {
					continue
				}
				cost := len(incident[i]) + len(incident[j])
				if cost > remaining || standardShelfOutline(units[i], slots[s]) != outlines[s] ||
					standardShelfOutline(units[j], here) != outlines[unitSlot[i]] {
					continue
				}
				remaining -= cost
				delta := standardShelfSwapDelta(edges, incident, slots, unitSlot, i, j)
				if delta < bestDelta {
					best, bestDelta = j, delta
				}
			}
			if best >= 0 {
				s, t := unitSlot[i], unitSlot[best]
				unitSlot[i], unitSlot[best] = t, s
				slotUnit[s], slotUnit[t] = best, i
				moved, changed = true, true
			}
		}
		if !moved || remaining == 0 {
			break
		}
	}
	if !changed {
		return nil, nil
	}
	return slotUnit, nil
}
