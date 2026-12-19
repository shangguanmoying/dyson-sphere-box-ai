package build

// 文件职责：交换已完成摆位的同构生产刚体，缩短随后接入的真实全场物料线。
// 使用：局部接线、最后一次摆位和坐标映射完成之后，全场占位索引与布线之前。
// 边界：保留槽位几何全集、两端高度、姿态、物料及指针归属；最终净空和物流仍通过原有规则。

import (
	"context"
	"encoding/binary"
	"math"
	"slices"

	buildgeometry "DysonSphereBox/helper/blueprint/build/geometry"
	"DysonSphereBox/helper/blueprint/build/placement"
)

// exchangePose 职责：保存占用原型和精确坐标的只读槽位；使用：同构比较与提交；边界：绝不复制功能参数或连接。
type exchangePose struct {
	entity *placed
	a, b   vector
	scale  float64
	key    [24]int64
}

// exchangePort 职责：标识路线端点当前可查的槽位；使用：增量计算换位收益；边界：unit为-1时端点固定。
type exchangePort struct {
	entity *placed
	unit   int
	slot   int
}

// exchangeWire 职责：保存一对尚待连通的实体端点与当前代价；使用：比较待布线长度；边界：同端点对只计一次。
type exchangeWire struct {
	from, to exchangePort
	cost     float64
}

// exchangeProductionUnits 职责：在同构槽位内寻找全网接线净节省；使用：构筑最终路由环境前；边界：取消时不提交任何换位。
// 逻辑流：1. 排除跨块固定连接 => 2. 按实体形状及刚体内部对象图分组 => 3. 交换相同槽形的位置 => 4. 一次提交首末端坐标。
func (b *builder) exchangeProductionUnits(ctx context.Context, units []denseSpatialUnit) error {
	if len(units) < 2 {
		return unchangedPackingRefinement(ctx, ProductionPackingOptions{ExchangeUnits: true})
	}
	membership, pinned := b.exchangeUnitMembership(units)
	slots := make([][]exchangePose, len(units))
	groups := make([][]int, 0)
	groupIndex := make(map[string]int)
	for i, unit := range units {
		if err := ctx.Err(); err != nil {
			return err
		}
		if pinned[i] || len(unit.entities) == 0 {
			continue
		}
		poses, key := productionExchangeShape(unit.entities)
		if len(poses) == 0 {
			continue
		}
		slots[i] = poses
		index, exists := groupIndex[key]
		if !exists {
			groupIndex[key] = len(groups)
			index = len(groups)
			groups = append(groups, nil)
		}
		groups[index] = append(groups[index], i)
	}
	ports := make(map[*placed]exchangePort, len(membership))
	for _, indices := range groups {
		if len(indices) < 2 {
			continue
		}
		for _, unit := range indices {
			for slot, pose := range slots[unit] {
				ports[pose.entity] = exchangePort{entity: pose.entity, unit: unit, slot: slot}
			}
		}
	}
	if len(ports) == 0 {
		return unchangedPackingRefinement(ctx, ProductionPackingOptions{ExchangeUnits: true})
	}
	site := make([]int, len(units))
	for i := range site {
		site[i] = i
	}
	wires, incidences := b.productionExchangeWires(ports, len(units))
	position := func(port exchangePort) vector {
		if port.unit < 0 {
			return port.entity.a
		}
		return slots[site[port.unit]][port.slot].a
	}
	var world func(vector) placement.Vector
	if b.polarFrame != nil {
		// 每个真实端点只在组内有限个既定槽位间移动；原生坐标投影可在本次比较复用。
		points := make(map[vector]placement.Vector)
		world = func(p vector) placement.Vector {
			point, found := points[p]
			if !found {
				point = b.polarFrame.world(p, .2)
				points[p] = point
			}
			return point
		}
	}
	cost := func(w exchangeWire) float64 {
		return productionExchangeDistance(position(w.from), position(w.to), world)
	}
	for i := range wires {
		wires[i].cost = cost(wires[i])
	}
	if err := improveProductionExchange(ctx, groups, site, wires, incidences, cost); err != nil {
		return err
	}
	changed := false
	for i, target := range site {
		if i == target {
			continue
		}
		changed = true
		for slot, source := range slots[i] {
			pose := slots[target][slot]
			// 同一槽位保留原来的坐标位串，避免多次加减影响最终边界取整。
			source.entity.a.x, source.entity.a.y = pose.a.x, pose.a.y
			source.entity.b.x, source.entity.b.y = pose.b.x, pose.b.y
			if source.scale > 0 && pose.scale != source.scale {
				source.entity.nativeUnitScale = pose.scale
				source.entity.densityCargo.relative.x *= pose.scale / source.scale
			}
		}
	}
	if !changed {
		return unchangedPackingRefinement(ctx, ProductionPackingOptions{ExchangeUnits: true})
	}
	return nil
}

// exchangeUnitMembership 职责：登记存活实体并锁定固定实物连接；使用：组形前；边界：跨块连接的两侧都不能移动。
func (b *builder) exchangeUnitMembership(units []denseSpatialUnit) (map[*placed]int, []bool) {
	owner := make(map[*placed]int, len(b.all))
	for _, p := range b.all {
		owner[p] = -1
	}
	pinned := make([]bool, len(units))
	for i, unit := range units {
		for _, p := range unit.entities {
			prev, alive := owner[p]
			if !alive || p == nil || prev >= 0 {
				pinned[i] = true
				if prev >= 0 && alive {
					pinned[prev] = true
				}
				continue
			}
			owner[p] = i
		}
	}
	pinCrossing := func(p, q *placed) {
		if p == nil || q == nil {
			return
		}
		i, iKnown := owner[p]
		j, jKnown := owner[q]
		if iKnown && jKnown && i == j {
			return
		}
		if iKnown && i >= 0 {
			pinned[i] = true
		}
		if jKnown && j >= 0 {
			pinned[j] = true
		}
	}
	for _, p := range b.all {
		pinCrossing(p, p.input)
		pinCrossing(p, p.output)
		pinCrossing(p, p.flowMonitorHost)
		pinCrossing(p, p.densityCargo.coater)
		for _, endpoint := range p.densityCargo.track {
			pinCrossing(p, endpoint)
		}
		if gate := p.splitterGate; gate != nil {
			for _, endpoint := range gate.entities {
				pinCrossing(p, endpoint)
			}
		}
		if link := p.splitterPortLink; link != nil && link.assembly != nil {
			pinCrossing(p, link.assembly.gate)
		}
	}
	for _, unit := range units {
		for _, port := range unit.ports {
			pinCrossing(port.head, port.inner)
		}
	}
	return owner, pinned
}

// productionExchangeShape 职责：生成与原点无关的确定性实体和拓扑签名；使用：仅合并相同占位、朝向和刚体结构；边界：物品过滤和租用库存不参与分组。
func productionExchangeShape(entities []*placed) ([]exchangePose, string) {
	// 平移造成的浮点舍入保留到百万分之一格；面积始终沿用目的槽位的原始坐标。
	low := entities[0].a
	scale := 1.
	for _, p := range entities {
		low.x = min(low.x, p.a.x, p.b.x)
		low.y = min(low.y, p.a.y, p.b.y)
		if p.nativeUnitScale > 0 {
			scale = p.nativeUnitScale
		}
	}
	relative := func(value, origin, scale float64) int64 {
		return int64(math.Round((value - origin) / scale * 1e6))
	}
	poses := make([]exchangePose, len(entities))
	for i, p := range entities {
		r := &p.record
		if p.nativeUnitScale > 0 && p.nativeUnitScale != scale {
			return nil, ""
		}
		k := [24]int64{
			relative(p.a.x, low.x, scale), relative(p.a.y, low.y, 1), int64(math.Float64bits(p.a.z)),
			relative(p.b.x, low.x, scale), relative(p.b.y, low.y, 1), int64(math.Float64bits(p.b.z)),
			int64(r.ItemID), int64(r.ModelIndex),
			int64(math.Float32bits(r.Yaw)), int64(math.Float32bits(r.Yaw2)),
			int64(math.Float32bits(r.Tilt)), int64(math.Float32bits(r.Tilt2)),
			int64(math.Float32bits(r.Pitch)), int64(math.Float32bits(r.Pitch2)),
			0, int64(r.AreaIndex),
		}
		if p.nativeUnitScale > 0 {
			k[14] = 1
		}
		k[23] = int64(p.nativeInserterSpan)
		if p.layoutFootprint != nil {
			f := p.layoutFootprint
			k[16], k[17], k[18] = int64(math.Float64bits(f[0].x)), int64(math.Float64bits(f[0].y)), int64(math.Float64bits(f[0].z))
			k[19], k[20], k[21] = int64(math.Float64bits(f[1].x)), int64(math.Float64bits(f[1].y)), int64(math.Float64bits(f[1].z))
			k[22] = 1
		}
		poses[i] = exchangePose{entity: p, a: p.a, b: p.b, scale: p.nativeUnitScale, key: k}
	}
	slices.SortFunc(poses, func(a, c exchangePose) int {
		return slices.Compare(a.key[:], c.key[:])
	})
	index := make(map[*placed]uint64, len(poses))
	for i, p := range poses {
		if i > 0 && p.key == poses[i-1].key {
			// 同位同原型时没有唯一的物理对应，保持原位置。
			return nil, ""
		}
		index[p.entity] = uint64(i + 1)
	}
	signature := make([]byte, 0, len(poses)*52)
	for _, p := range poses {
		for _, field := range p.key {
			signature = binary.AppendVarint(signature, field)
		}
		signature = binary.AppendUvarint(signature, index[p.entity.input])
		signature = binary.AppendUvarint(signature, index[p.entity.output])
	}
	return poses, string(signature)
}

// productionExchangeWires 职责：按实际路由起点和终点收集全网物理线；使用：换位评分；边界：不计同一刚体内固定长度及尚未建立的外部端口。
func (b *builder) productionExchangeWires(moving map[*placed]exchangePort, units int) ([]exchangeWire, [][]int) {
	wires := []exchangeWire{}
	incidences := make([][]int, units)
	seen := make(map[[2]*placed]bool)
	canonical := make(map[*transportRoute]bool, len(b.transportRoutes))
	for _, route := range b.transportRoutes {
		canonical[route] = true
	}
	port := func(p *placed) exchangePort {
		if value, ok := moving[p]; ok {
			return value
		}
		return exchangePort{entity: p, unit: -1}
	}
	for _, r := range b.transportRoutingRoutes() {
		start, end := r.transportSource(), r.end
		if canonical[r] && r.to != nil && r.cascade == nil && (b.policy == nil || !b.policy.connectedRows.keepAssignedRouteEnd || end == nil) {
			end = r.to.inputEndpoint(r.edge.ItemID, r.inputRole)
			if r.priorityInput != nil {
				end = r.priorityInput
			}
		}
		if r.foundryOverflow && r.to != nil && usesFoundryPairedDose(b.generationCtx) {
			main, _ := foundryConsumptionOverflow(r.from, r.to.owner)
			if main != nil {
				if path, ok := foundryOverflowPrefix(main); ok {
					start = path[len(path)-1]
				}
			}
		}
		pair := [2]*placed{start, end}
		if start == nil || end == nil || seen[pair] {
			continue
		}
		from, to := port(start), port(end)
		if from.unit == to.unit {
			continue
		}
		seen[pair] = true
		i := len(wires)
		wires = append(wires, exchangeWire{from: from, to: to})
		if from.unit >= 0 {
			incidences[from.unit] = append(incidences[from.unit], i)
		}
		if to.unit >= 0 {
			incidences[to.unit] = append(incidences[to.unit], i)
		}
	}
	return wires, incidences
}

// productionExchangeDistance 职责：按当前路由坐标衡量端点距离；使用：平面正交路由与原生球面已摆放的带口；边界：是估算下界，完整绕障后以成品米数为准。
func productionExchangeDistance(a, c vector, world func(vector) placement.Vector) float64 {
	if world != nil {
		delta := world(a).Sub(world(c))
		return math.Sqrt(delta.Dot(delta))
	}
	return planarGridLength*(math.Abs(a.x-c.x)+math.Abs(a.y-c.y)) + float64(buildgeometry.LayerPitch)*math.Abs(a.z-c.z)
}

// improveProductionExchange 职责：遍历同形组的交换并按全部受影响线比较；使用：原地更新虚拟槽位；边界：相邻交换的两端共同计价，平手和非净节省保持原状。
func improveProductionExchange(ctx context.Context, groups [][]int, site []int, wires []exchangeWire, incidences [][]int, cost func(exchangeWire) float64) error {
	// 同构组可能有数百单元；限制最坏试探量，避免挤占原布局和终检的时间预算。
	remaining := 400_000
	for pass := 0; pass < 3 && remaining > 0; pass++ {
		changed := false
		for _, group := range groups {
			for i, a := range group {
				if err := ctx.Err(); err != nil {
					return err
				}
				for _, c := range group[i+1:] {
					if remaining == 0 {
						return ctx.Err()
					}
					remaining--
					if len(incidences[a])+len(incidences[c]) == 0 {
						continue
					}
					site[a], site[c] = site[c], site[a]
					gain := productionExchangeGain(wires, incidences, a, c, cost)
					if !(gain > 1e-6) {
						site[a], site[c] = site[c], site[a]
						continue
					}
					for _, index := range incidences[a] {
						wires[index].cost = cost(wires[index])
					}
					for _, index := range incidences[c] {
						wires[index].cost = cost(wires[index])
					}
					changed = true
				}
			}
		}
		if !changed {
			break
		}
	}
	return ctx.Err()
}

// productionExchangeGain 职责：对两块共同变化的路线做一次差分；使用：位置试交换后；边界：共用边不会重复计入。
func productionExchangeGain(wires []exchangeWire, incidences [][]int, a, c int, cost func(exchangeWire) float64) float64 {
	gain := 0.
	for _, index := range incidences[a] {
		w := wires[index]
		gain += w.cost - cost(w)
	}
	for _, index := range incidences[c] {
		w := wires[index]
		if w.from.unit != a && w.to.unit != a {
			gain += w.cost - cost(w)
		}
	}
	return gain
}
