package build

// 文件职责：按生产设备和物流塔的实际主体组织整场刚体。
// 使用：全场轮廓搜索的独立候选。边界：只选择放置顺序及位置代价，碰撞、端口净空和最终实际接线沿用原流程。

import (
	"context"
	"math"
	"sort"
)

// productionPlacementBounds 职责：记录当前姿态主体的平面包络。使用：候选排序及位置评分。边界：空包络表示纯附属单元，包络不用于碰撞。
type productionPlacementBounds struct {
	low, high vector
	valid     bool
}

// union 职责：合并已放置主体和当前平移后的主体。使用：搜索与提交。边界：不改传入包络或实体。
func (box productionPlacementBounds) union(other productionPlacementBounds, dx, dy float64) productionPlacementBounds {
	if !other.valid {
		return box
	}
	other.low.x, other.low.y = other.low.x+dx, other.low.y+dy
	other.high.x, other.high.y = other.high.x+dx, other.high.y+dy
	if !box.valid {
		return other
	}
	box.low.x, box.low.y = math.Min(box.low.x, other.low.x), math.Min(box.low.y, other.low.y)
	box.high.x, box.high.y = math.Max(box.high.x, other.high.x), math.Max(box.high.y, other.high.y)
	return box
}

// size 职责：返回主体实际平面跨度。使用：比较不同姿态的占地。边界：空包络的两个跨度均为零。
func (box productionPlacementBounds) size() (width, height float64) {
	return box.high.x - box.low.x, box.high.y - box.low.y
}

// productionPlacement 职责：维护候选私有的主体足迹和真实接线对。使用：主体先摆，附属单元靠已摆端口选位。边界：缓存零朝向足迹与端点身份，不固定当前坐标。
type productionPlacement struct {
	footprints map[*placed]*[2]vector
	wires      [][]denseSpatialWire
	boundary   [][]productionPlacementPort
	body       productionPlacementBounds
	// shortBelts 让实际接线对参与整场排布，门的外壳和剩余端口继续参加完整净空检验。
	shortBelts bool
}

// productionPlacementPort 职责：记录需到西边界的真实端点及相邻内带。使用：模式一姿态评分。边界：方向信息只用于计算额外转向代价。
type productionPlacementPort struct {
	head, inner *placed
}

// bodyBounds 职责：按当前实体朝向求生产设备和物流塔的合计外包。使用：放置优先级与各姿态评分。边界：只读取实体，相邻分拣器、门和带仍按完整轮廓验碰。
func (p *productionPlacement) bodyBounds(unit denseSpatialUnit) productionPlacementBounds {
	var body productionPlacementBounds
	for _, entity := range unit.entities {
		footprint := p.footprints[entity]
		if footprint == nil {
			continue
		}
		current := *entity
		current.layoutFootprint = footprint
		low, high := placedFootprint(&current)
		body = body.union(productionPlacementBounds{low, high, true}, entity.a.x, entity.a.y)
	}
	return body
}

// prepareProductionPlacement 职责：建立刚体优先级及实际全局接线索引。使用：任何实体落位之前。边界：仅重排传入切片，保留每个单元所有局部连接和端口。
// 逻辑流：缓存主体原型足迹 => 提取真实路由端点 => 从主体沿线标记附属设备的层次 => 在每层先放较大的完整单元。
func (b *builder) prepareProductionPlacement(ctx context.Context, ordered []denseSpatialUnit) (*productionPlacement, error) {
	p := &productionPlacement{
		footprints: map[*placed]*[2]vector{},
		wires:      make([][]denseSpatialWire, len(ordered)),
		boundary:   make([][]productionPlacementPort, len(ordered)),
		shortBelts: shortProductionBelts(ctx) && (b.policy.mode == 1 || productionPackingOptions(ctx).GroupConnectedUnits),
	}
	prototypes := map[[2]int16]*[2]vector{}
	owners := map[*placed]int{}
	for index, unit := range ordered {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, entity := range unit.entities {
			owners[entity] = index
			if entity.record.RecipeID <= 0 && !surfaceIsStation(entity.record.ItemID) {
				continue
			}
			key := [2]int16{entity.record.ItemID, entity.record.ModelIndex}
			if prototypes[key] == nil {
				footprint, err := prototypeLayoutFootprint(key[0], key[1])
				if err != nil {
					return nil, err
				}
				prototypes[key] = footprint
			}
			p.footprints[entity] = prototypes[key]
		}
	}
	if len(p.footprints) == 0 {
		return nil, nil
	}
	connections := make([][]int, len(ordered))
	wires := make([][]denseSpatialWire, len(ordered))
	boundary := make([][]productionPlacementPort, len(ordered))
	seenBoundary := map[*placed]bool{}
	for _, route := range b.transportRoutingRoutes() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		source, target := route.transportSource(), route.end
		if target == nil && route.to != nil {
			target = route.priorityInput
			if target == nil {
				target = route.to.inputEndpoint(route.edge.ItemID, route.inputRole)
			}
		}
		i, sourcePlaced := owners[source]
		j, targetPlaced := owners[target]
		if b.policy.mode == 1 {
			var port productionPlacementPort
			var owner int
			if sourcePlaced && route.to == nil {
				owner, port = i, productionPlacementPort{source, source.input}
			} else if targetPlaced && route.from == nil {
				owner, port = j, productionPlacementPort{target, target.output}
			}
			if port.head != nil && !seenBoundary[port.head] {
				boundary[owner] = append(boundary[owner], port)
				seenBoundary[port.head] = true
			}
		}
		if !sourcePlaced || !targetPlaced || i == j {
			continue
		}
		connections[i], connections[j] = append(connections[i], j), append(connections[j], i)
		wires[i] = append(wires[i], denseSpatialWire{moving: source, fixed: target, weight: route.placementWeight})
		wires[j] = append(wires[j], denseSpatialWire{moving: target, fixed: source, weight: route.placementWeight})
	}
	if productionPackingOptions(ctx).GroupConnectedUnits {
		order, err := connectedPlacementOrder(ctx, connections)
		if err != nil {
			return nil, err
		}
		source := append([]denseSpatialUnit(nil), ordered...)
		for i, unit := range order {
			ordered[i], p.wires[i], p.boundary[i] = source[unit], wires[unit], boundary[unit]
		}
		return p, nil
	}
	type priority struct {
		index, depth int
		area         float64
	}
	priorities := make([]priority, len(ordered))
	queue := make([]int, 0, len(ordered))
	for i, unit := range ordered {
		body := p.bodyBounds(unit)
		w, h := body.size()
		depth, area := len(ordered), w*h
		if body.valid {
			depth = 0
			queue = append(queue, i)
		} else {
			low, high := bounds(unit.entities)
			area = (high.x - low.x) * (high.y - low.y)
		}
		priorities[i] = priority{i, depth, area}
	}
	for head := 0; head < len(queue); head++ {
		i := queue[head]
		for _, j := range connections[i] {
			if priorities[j].depth == len(ordered) {
				priorities[j].depth = priorities[i].depth + 1
				queue = append(queue, j)
			}
		}
	}
	sort.SliceStable(priorities, func(i, j int) bool {
		a, c := priorities[i], priorities[j]
		if a.depth != c.depth {
			return a.depth < c.depth
		}
		return a.area > c.area
	})
	original := append([]denseSpatialUnit(nil), ordered...)
	for i, choice := range priorities {
		ordered[i], p.wires[i] = original[choice.index], wires[choice.index]
		p.boundary[i] = boundary[choice.index]
	}
	return p, nil
}

// placedWires 职责：提取另一端已经落位的真实连接。使用：当前单元位置代价。边界：未落位的端点没有可比较的距离。
func (p *productionPlacement) placedWires(index int, placedEntities map[*placed]bool) []denseSpatialWire {
	var ready []denseSpatialWire
	for _, wire := range p.wires[index] {
		if placedEntities[wire.fixed] {
			ready = append(ready, wire)
		}
	}
	return ready
}

// score 职责：用主体包络鼓励真实设备靠近，并按完整外形和实际端点距离保证附属单元就近。使用：整数及细格轮廓搜索。边界：评分只决定试探顺序，不绕过任何净空规则或改变成品评分。
func (p *productionPlacement) score(index int, body productionPlacementBounds, dx, dy, west, area, aspect, wire float64, policy *LayoutShapePolicy) float64 {
	for _, port := range p.boundary[index] {
		wire += math.Max(0, port.head.a.x+dx-west)
		if port.inner != nil {
			// 朝东的口需要额外回到共同西边界。按伸出一格后折返估计绕行距离。
			x := port.head.a.x - port.inner.a.x
			y := port.head.a.y - port.inner.a.y
			if span := math.Hypot(x, y); span > 1e-7 {
				wire += 2 * (1 + x/span)
			}
		}
	}
	score := policy.packingCost(area, aspect, wire)
	if p.shortBelts {
		// 按厂区的线性尺度计价：同样一格端口偏移在大包络中的面积代价也更高。
		score = policy.packingCost(area, aspect, 0) + wire*math.Sqrt(area)
	}
	if body.valid {
		width, height := p.body.union(body, dx, dy).size()
		score += layoutShapeCost(policy.PreferredAspect, width*height, math.Max(width, height)/math.Min(width, height))
	}
	return score
}
