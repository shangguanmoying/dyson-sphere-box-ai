package build

// 文件职责：把密铺分数坐标的低层带端口接入整数寻路网格，保留每一段真实带链。
// 使用：密铺全场接线；边界：仅新增经过静态盒、节点净距和带长检查的接驳，不移动机器或借接其它物料。

import (
	"context"
	"math"
	"sort"

	"DysonSphereBox/helper/blueprint/build/placement"
)

// denseRouteNodeClearance 职责：保存独立带节点的米制净距；使用：接驳及整链复核；边界：仅实际复用的端点可豁免自身。
const denseRouteNodeClearance = .35

// denseRouteMaximumSpan 职责：限制相邻真实带段的米制长度；使用：分数端口升降和整数搜索；边界：不允许用长跳绕过中间静态盒。
const denseRouteMaximumSpan = 2.15

// denseRouteBeltBounds 职责：保留登记带段的半径包围盒；使用：精确带段距离前的宽相位；边界：与 belts 同序，仅排除三轴分离候选。
type denseRouteBeltBounds struct {
	low, high placement.Vector
}

// denseRouteNodeWorld 职责：保留节点坐标及其原生世界点；使用：节点桶净距查询；边界：索引坐标系固定，节点位置改变时重新计算。
type denseRouteNodeWorld struct {
	point vector
	world placement.Vector
}

// denseRoutePortIndex 职责：索引当前真实静态盒和带节点；使用：分数接驳及整数边检查；边界：普通模式额外检查带段交叉，超密度保留原路由规则。
type denseRoutePortIndex struct {
	// footprintLow/High 职责：保存接线前实体包络；使用：外绕软代价；边界：新增路线不扩大此基准，空索引不启用。
	footprintLow, footprintHigh vector
	footprintReady              bool
	// polarFrame 职责：令所有距离及静态盒使用同一原生球面；使用：跨子环接线；边界：nil仍用既有平面预检。
	polarFrame *densePolarFrame
	// worldCache 职责：复用固定球面框架下的纯格点投影；使用：串行候选寻路；边界：有界且不缓存动态占位或规则结论。
	worldCache *denseRouteWorldCache
	denseRouteStaticIndex
	// strictBelts 职责：普通布局寻路时禁止与已提交的独立带段相交；使用：共享塔/配送全场候选；边界：超密度保留原带段规则，最终仍统一验收。
	strictBelts bool
	// boundary 职责：为左侧输入输出区启用严格带段规则；使用：三层独立接口；边界：厂内密铺不因本字段变成普通碰撞模式。
	boundary *denseBoundaryLayout
	belts    []surfaceBeltSpan
	// beltBounds 职责：缓存与 belts 同下标的 .23 米包围盒；使用：宽相位；边界：不替代精确距离或共同端点豁免。
	beltBounds []denseRouteBeltBounds
	beltCells  map[[3]int][]int
	beltEdges  map[[2]*placed]bool
	nodes      map[[3]int][]*placed
	// nodeWorld 职责：为既有节点桶保留世界点；使用：登记时预存，外部直接登记首次查询时补齐；边界：不改变桶类型和实体身份豁免。
	nodeWorld map[*placed]denseRouteNodeWorld
	previous  map[*placed][]*placed
	edges     map[[2]vector]bool
	// integerEdges 职责：缓存实际边界内无权限整数邻边；使用：避免稀疏缓存饱和后重复实算；边界：动态节点及原生端口权限始终独立判断。
	integerEdges *denseIntegerEdgeCache
	// beltSpanCache 职责：跨追加复用有向整数边的带段净空；使用：全局路由的严格带段区；边界：带段、框架和整数边槽同属一个索引，重建时不交接。
	beltSpanCache *denseBeltSpanCache
	registered    map[*placed]bool
	// staticQuery/beltQuery 职责：分别去重静态盒与动态带段的宽相位结果；使用：串行路由查询；边界：两阶段独立，不缓存动态碰撞结论。
	staticQuery, beltQuery collisionQueryMarks
}

// newDenseRoutePortIndex 职责：沿用全场真实轮廓的静态模型建立接驳索引；使用：密铺寻路开始；边界：不把分拣器粗矩形加回密铺障碍。
func (b *builder) newDenseRoutePortIndex(ctx context.Context) (*denseRoutePortIndex, error) {
	return b.buildDenseRoutePortIndex(ctx, false)
}

// prepareDenseRoutePortIndex 职责：准备边界接驳并交接已构建的固定占位；使用：同一次主路布线前的边界预检；边界：无准备作用域时只构建当前视图。
func (b *builder) prepareDenseRoutePortIndex(ctx context.Context) (*denseRoutePortIndex, error) {
	return b.buildDenseRoutePortIndex(ctx, true)
}

// buildDenseRoutePortIndex 职责：组装固定盒与当前带节点；使用：边界准备和主路由；边界：准备产物只交接一次，动态状态始终独占。
func (b *builder) buildDenseRoutePortIndex(ctx context.Context, prepare bool) (*denseRoutePortIndex, error) {
	catalog, err := placement.LoadCatalog()
	if err != nil {
		return nil, err
	}
	index := &denseRoutePortIndex{strictBelts: b.policy != nil && (b.policy.density == densityStandard || foundryTrackProfile(ctx) == foundrySharedTaps), nodes: map[[3]int][]*placed{}, previous: map[*placed][]*placed{}, edges: map[[2]vector]bool{}, registered: map[*placed]bool{}, beltCells: map[[3]int][]int{}, beltEdges: map[[2]*placed]bool{}}
	if len(b.all) > 0 {
		index.footprintLow, index.footprintHigh = bounds(b.all)
		index.footprintReady = true
	}
	if b.polarFrame != nil {
		frame := *b.polarFrame
		index.polarFrame = &frame
	}
	roof := b.policy != nil && b.policy.density == densityDense
	preparation, _ := ctx.Value(denseRouteStaticPreparationKey{}).(*denseRouteStaticPreparation)
	var signatures *[]denseRouteStaticEntity
	if preparation != nil && preparation.owner == b {
		if prepare {
			signatures = new([]denseRouteStaticEntity)
		} else if prepared := preparation.geometry; prepared != nil {
			preparation.geometry = nil
			matches, err := prepared.matches(ctx, b.all, index.polarFrame, roof)
			if err != nil {
				return nil, err
			}
			if matches {
				index.denseRouteStaticIndex = prepared.index
			}
		}
	}
	if index.cells == nil {
		if err := index.buildStatic(ctx, catalog, b.all, roof, signatures); err != nil {
			return nil, err
		}
	}
	for _, p := range b.all {
		index.addNode(p)
		if surfaceIsBelt(p.record.ItemID) && p.output != nil && surfaceIsBelt(p.output.record.ItemID) {
			index.previous[p.output] = append(index.previous[p.output], p)
		}
	}
	if signatures != nil && ctx.Err() == nil {
		preparation.geometry = &denseRouteStaticGeometry{index: index.denseRouteStaticIndex, entities: *signatures, frame: index.polarFrame, roofs: roof}
	}
	return index, nil
}

// buildStatic 职责：建立精确静态盒及对应桶；使用：几何准备或失效后的重建；边界：每个建筑仍按原版模型、姿态及取消顺序核对。
func (index *denseRoutePortIndex) buildStatic(ctx context.Context, catalog *placement.Catalog, entities []*placed, roofs bool, signatures *[]denseRouteStaticEntity) error {
	index.cells = map[[3]int][]int{}
	encoding := newPlanarRuleEncoding()
	if index.polarFrame != nil {
		encoding = &surfaceEncoding{}
	}
	for _, entity := range entities {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !denseRouteStaticObstacle(entity) {
			continue
		}
		if signatures != nil {
			*signatures = append(*signatures, denseRouteStaticSignature(entity))
		}
		shapes, err := splitterClearanceShapes(catalog, entity.record.ItemID, entity.record.ModelIndex)
		if err != nil {
			return err
		}
		normalShapes := len(shapes)
		if roofs && expandableStorage(entity.record.ItemID) {
			roof, roofErr := storageRoofCollider(catalog, entity.record.ItemID, entity.record.ModelIndex)
			if roofErr != nil {
				return roofErr
			}
			shapes = append(append([]placement.Collider{}, shapes...), roof)
		}
		origin := placement.Vector{entity.a.x * planarGridLength, entity.a.z*1.3333333 + .2, entity.a.y * planarGridLength}
		if index.polarFrame != nil {
			origin = index.polarFrame.world(entity.a, 0)
		}
		for shapeIndex, collider := range shapes {
			box, err := encoding.colliderBox(vector{origin[0], origin[1], origin[2]}, entity.record.Yaw, collider)
			if err != nil {
				return err
			}
			shape := boxPackingShape("static", box)
			if shapeIndex >= normalShapes {
				shape.kind = "storage-roof"
			}
			n := len(index.boxes)
			index.boxes = append(index.boxes, shape)
			index.origins = append(index.origins, origin)
			index.owners = append(index.owners, entity)
			packingShapeCells(shape, func(cell [3]int) bool {
				index.cells[cell] = append(index.cells[cell], n)
				return true
			})
		}
	}
	return nil
}

// denseRouteWorld 职责：使用最终平面规则的带中心高度换算米制坐标；使用：接驳距离与碰撞；边界：球面终检仍在编码后独立执行。
func denseRouteWorld(p vector) placement.Vector {
	return placement.Vector{p.x * planarGridLength, p.z*1.3333333 + .4, p.y * planarGridLength}
}

// world 职责：在索引固定坐标系内计算带节点中心；使用：全部边和净距检查；边界：不能混用平面盒和球面点。
func (index *denseRoutePortIndex) world(p vector) placement.Vector {
	if index.polarFrame != nil {
		return index.cachedWorld(p)
	}
	return denseRouteWorld(p)
}

// denseRouteNodeCell 职责：索引带节点所在的两米空间桶；使用：动态占位及路径净距；边界：查询会枚举净距球覆盖的所有桶，实际距离仍逐点核对。
func denseRouteNodeCell(p placement.Vector) [3]int {
	return [3]int{int(math.Floor(p[0] / 2)), int(math.Floor(p[1] / 2)), int(math.Floor(p[2] / 2))}
}

// addNode 职责：登记已提交真实带节点；使用：增量接线；边界：同一实体仅登记一次。
func (index *denseRoutePortIndex) addNode(p *placed) {
	if !surfaceIsBelt(p.record.ItemID) {
		return
	}
	index.addBeltSpan(p)
	if index.registered[p] {
		return
	}
	index.registered[p] = true
	world := index.world(p.a)
	if index.nodeWorld == nil {
		index.nodeWorld = make(map[*placed]denseRouteNodeWorld)
	}
	index.nodeWorld[p] = denseRouteNodeWorld{point: p.a, world: world}
	cell := denseRouteNodeCell(world)
	index.nodes[cell] = append(index.nodes[cell], p)
}

// addBeltSpan 职责：增量登记真实有向带段；使用：普通全场与密铺外部接口寻路；边界：仅供带段避碰，不改变实体连接或厂内密铺规则。
func (index *denseRoutePortIndex) addBeltSpan(p *placed) {
	if p.output == nil || !surfaceIsBelt(p.output.record.ItemID) || !index.strictBelts && !index.boundarySegment(p.a, p.output.a) {
		return
	}
	key := [2]*placed{p, p.output}
	if index.beltEdges[key] {
		return
	}
	index.beltEdges[key] = true
	first, second := index.world(p.a), index.world(p.output.a)
	low, high := beltPackingBounds(first, second)
	index.belts = append(index.belts, surfaceBeltSpan{ends: [2]placement.Vector{first, second}})
	index.beltBounds = append(index.beltBounds, denseRouteBeltBounds{low: low, high: high})
	number := len(index.belts) - 1
	// 每个桶按带段编号追加。跨版本通过项以桶尾号判断是否新增了候选带段。
	worldSpatialBounds(low, high, packingCellMeters).each(func(cell [3]int) bool {
		index.beltCells[cell] = append(index.beltCells[cell], number)
		return true
	})
}

// beltSpanClear 职责：拒绝普通布局及密铺接口区的独立带段交叉；使用：低轨接驳及整数寻路；边界：共同端点由节点身份/连通性检查处理，静态净空另行检查。
func (index *denseRoutePortIndex) beltSpanClear(first, second vector) bool {
	if len(index.belts) == 0 || !index.strictBelts && !index.boundarySegment(first, second) {
		return true
	}
	clear, _ := index.indexedBeltSpanClear(first, second, 0)
	return clear
}

// indexedBeltSpanClear 职责：精确检查指定编号之后登记的带段并返回查询桶范围；使用：完整检查传入 0，命中的通过项传入已检查数量；边界：保留遍历顺序、端点豁免和浮点比较。
func (index *denseRoutePortIndex) indexedBeltSpanClear(first, second vector, checkedCount int) (bool, worldSpatialRange) {
	a, c := index.world(first), index.world(second)
	low, high := beltPackingBounds(a, c)
	candidate := surfaceBeltSpan{ends: [2]placement.Vector{a, c}}
	cells := worldSpatialBounds(low, high, packingCellMeters)
	index.beltQuery.begin(len(index.belts))
	clear := cells.each(func(cell [3]int) bool {
		numbers := index.beltCells[cell]
		if checkedCount > 0 {
			if len(numbers) == 0 || numbers[len(numbers)-1] < checkedCount {
				return true
			}
			numbers = numbers[sort.SearchInts(numbers, checkedCount):]
		}
		for _, number := range numbers {
			if index.beltQuery.seen(number) {
				continue
			}
			bounds := index.beltBounds[number]
			if high[0] < bounds.low[0] || bounds.high[0] < low[0] ||
				high[1] < bounds.low[1] || bounds.high[1] < low[1] ||
				high[2] < bounds.low[2] || bounds.high[2] < low[2] {
				continue
			}
			existing := index.belts[number]
			if a == existing.ends[0] || a == existing.ends[1] || c == existing.ends[0] || c == existing.ends[1] {
				continue
			}
			if surfaceSpanDistanceSquared(candidate, existing) < .46*.46-1e-6 {
				return false
			}
		}
		return true
	})
	return clear, cells
}

// nodeClear 职责：检查新节点不会被现有带自动合并；使用：分数接驳；边界：只豁免明确复用的已有端点自身，不豁免其它同物料节点。
func (index *denseRoutePortIndex) nodeClear(p vector, reused *placed) bool {
	world := index.world(p)
	padding := placement.Vector{denseRouteNodeClearance, denseRouteNodeClearance, denseRouteNodeClearance}
	low, high := denseRouteNodeCell(world.Sub(padding)), denseRouteNodeCell(world.Add(padding))
	for x := low[0]; x <= high[0]; x++ {
		for y := low[1]; y <= high[1]; y++ {
			for z := low[2]; z <= high[2]; z++ {
				for _, existing := range index.nodes[[3]int{x, y, z}] {
					if existing == reused && existing.a == p {
						continue
					}
					cached, known := index.nodeWorld[existing]
					if !known || cached.point != existing.a {
						cached = denseRouteNodeWorld{point: existing.a, world: index.world(existing.a)}
						if index.nodeWorld == nil {
							index.nodeWorld = make(map[*placed]denseRouteNodeWorld)
						}
						index.nodeWorld[existing] = cached
					}
					delta := world.Sub(cached.world)
					if delta.Dot(delta) < denseRouteNodeClearance*denseRouteNodeClearance-1e-9 {
						return false
					}
				}
			}
		}
	}
	return true
}

// spanClear 职责：核对相邻真实带段长度及沿途静态盒；使用：接驳和密铺A*边；边界：不使用只检测两个端点的穿墙近似。
func (index *denseRoutePortIndex) spanClear(first, second vector) bool {
	return index.spanClearWithLinks(first, second, nil)
}

// spanClearWithLinks 职责：只为真实原生端口的有限连接跳数应用逐端点豁免；使用：portal端部；边界：无端口身份时仍按完整静态带段检查，许可不进入无权限缓存。
func (index *denseRoutePortIndex) spanClearWithLinks(first, second vector, links map[*placed][2]bool) bool {
	if !index.boundarySpanAllowed(first, second) {
		return false
	}
	slot, shift := -1, uint(0)
	if len(links) == 0 {
		slot, shift = index.integerEdges.slot(first, second)
		if slot >= 0 {
			if state := index.integerEdges.states[slot] >> shift & 3; state != 0 {
				return state == 2 && index.cachedBeltSpanClear(first, second, slot, shift)
			}
		}
	}
	var key [2]vector
	if slot < 0 {
		key = [2]vector{first, second}
		if first.x > second.x || first.x == second.x && (first.y > second.y || first.y == second.y && first.z > second.z) {
			key[0], key[1] = second, first
		}
		if clear, known := index.edges[key]; known && len(links) == 0 {
			return clear && index.beltSpanClear(first, second)
		}
	}
	a, c := index.world(first), index.world(second)
	delta := a.Sub(c)
	lengthSquared := delta.Dot(delta)
	clear := lengthSquared >= denseRouteNodeClearance*denseRouteNodeClearance-1e-9 && lengthSquared <= denseRouteMaximumSpan*denseRouteMaximumSpan+1e-9
	if clear {
		span := beltPackingShape(a, c)
		// 曲率只可能把擦顶带向对象局部切平面降低；扩大查询范围以发现跨空间桶的临界顶部，不扩大任何碰撞盒。
		span.low[1] -= .5
		index.staticQuery.begin(len(index.boxes))
		packingShapeCells(span, func(cell [3]int) bool {
			for _, n := range index.cells[cell] {
				if index.staticQuery.seen(n) {
					continue
				}
				if n < len(index.owners) && index.boxes[n].kind != "storage-roof" {
					owner := index.owners[n]
					allowed := links[owner]
					if owner.record.ItemID == 2020 && !index.splitterRouteSpanAllowed(owner, first, second, allowed) {
						allowed = [2]bool{}
					}
					if (allowed[0] || allowed[1]) && (allowed[0] || index.boxes[n].box.SegmentDistanceSquared(a, a) >= .23*.23-1e-6) && (allowed[1] || index.boxes[n].box.SegmentDistanceSquared(c, c) >= .23*.23-1e-6) {
						continue
					}
				}
				if index.boxes[n].box.SegmentDistanceSquared(a, c) < .23*.23-1e-6 {
					clear = false
					break
				}
				if index.polarFrame == nil && n < len(index.origins) && math.Min(a[1], c[1]) > index.boxes[n].high[1] {
					firstCurved := denseRouteCurvedPoint(a, index.origins[n])
					secondCurved := denseRouteCurvedPoint(c, index.origins[n])
					if index.boxes[n].box.SegmentDistanceSquared(firstCurved, secondCurved) < .23*.23-1e-6 {
						clear = false
						break
					}
				}
			}
			return clear
		})
	}
	// 只缓存静态几何，正反方向共用一个键；大场景达到上限后继续实算，不膨胀为整个三维搜索空间的永久副本。
	if slot >= 0 {
		index.integerEdges.store(slot, shift, clear)
		return clear && index.cachedBeltSpanClear(first, second, slot, shift)
	}
	if len(links) == 0 && len(index.edges) < 131072 {
		index.edges[key] = clear
	}
	return clear && index.beltSpanClear(first, second)
}

// denseRouteCurvedPoint 职责：把候选点投影到建筑原点的200米局部球面切平面；使用：高架擦顶复核；边界：保留真实径向高度和横向展开，最终选区坐标仍由球面终检决定，低轨不走此附加分支。
func denseRouteCurvedPoint(point, origin placement.Vector) placement.Vector {
	dx, dz := point[0]-origin[0], point[2]-origin[2]
	distance := math.Hypot(dx, dz)
	if distance < 1e-9 {
		return point
	}
	angle := distance / 200.2
	radius := 200 + point[1]
	scale := radius * math.Sin(angle) / distance
	return placement.Vector{origin[0] + dx*scale, radius*math.Cos(angle) - 200, origin[2] + dz*scale}
}

// denseTransportStepClear 职责：为密铺整数A*补充整段静态检查；使用：所有共享寻路器；边界：普通模式索引为空时保持原行为。
func (env *transportEnvironment) denseTransportStepClear(first, second vector) bool {
	return env.densePorts == nil || env.densePorts.spanClear(first, second)
}

// denseIntegerNode 职责：区分可作为整数A*根的真实节点；使用：合流目标筛选；边界：分数尾链仍保留并参与实际接线。
func denseIntegerNode(p vector) bool {
	return p.x == math.Round(p.x) && p.y == math.Round(p.y) && p.z == math.Round(p.z)
}

// outward 职责：从真实低轨邻居恢复端口向外方向；使用：折排和四向街道；边界：未知或合流端点才回退到调用者已有方向。
func (index *denseRoutePortIndex) outward(endpoint *placed, fallback vector, source bool) vector {
	inner := endpoint.output
	if source {
		inner = endpoint.input
		if previous := index.previous[endpoint]; len(previous) == 1 {
			inner = previous[0]
		}
	}
	if inner != nil && (surfaceIsBelt(inner.record.ItemID) || denseNativeBeltPort(inner.record.ItemID)) {
		dx, dy := endpoint.a.x-inner.a.x, endpoint.a.y-inner.a.y
		if length := math.Hypot(dx, dy); length > 1e-6 {
			return vector{dx / length, dy / length, 0}
		}
	}
	if length := math.Hypot(fallback.x, fallback.y); length > 1e-6 {
		return vector{fallback.x / length, fallback.y / length, 0}
	}
	return vector{x: -1}
}

// denseRoutePortal 职责：保存从现有端点到整数格的完整连续带链；使用：源前缀及反向目标后缀；边界：首节点为复用实体，其余节点尚未创建。
type denseRoutePortal struct {
	points []vector
	cost   float64
	height float64
}

// denseRouteLength 职责：计算真实米制接驳长度；使用：最低层内优先短接；边界：不把参考臂端点当成带节点。
func denseRouteLength(points []vector) float64 {
	length := 0.
	for i := 1; i < len(points); i++ {
		delta := denseRouteWorld(points[i]).Sub(denseRouteWorld(points[i-1]))
		length += math.Sqrt(delta.Dot(delta))
	}
	return length
}

// densePortals 职责：先尝试直接短接，再按高度建立连续抬升的有限候选；使用：密铺端口，可按完整整数高度层延迟展开源端；边界：最多保留每高度两个不同出口，省略高度上限时覆盖全部层，所有新增节点逐个验净距。
func (env *transportEnvironment) densePortals(endpoint, source, target *placed, preferred vector, sourceSide, fixedGroundStem bool, heightLimits ...float64) []denseRoutePortal {
	index := env.densePorts
	maximumHeight := env.maximum.z
	if len(heightLimits) > 0 {
		maximumHeight = math.Min(maximumHeight, heightLimits[0])
	}
	outward := index.outward(endpoint, preferred, sourceSide)
	linked := index.linkedPortBuildings(endpoint, sourceSide)
	base := []vector{endpoint.a}
	if fixedGroundStem {
		stem := vector{endpoint.a.x + 1, endpoint.a.y, endpoint.a.z}
		if !index.nodeClear(stem, nil) || !index.spanClear(endpoint.a, stem) || env.reservedByOther(stem, source, target) {
			return nil
		}
		base = append(base, stem)
		outward = vector{x: 1}
	}
	inside := func(p vector) bool {
		return p.x >= env.minimum.x && p.x <= env.maximum.x && p.y >= env.minimum.y && p.y <= env.maximum.y && p.z+1e-6 >= env.minimum.z && p.z <= maximumHeight && p.z <= env.routeHeightLimit(p, source, target)
	}
	// 本轮枚举的端口、边界及占位固定，同一候选点只需检查一次，带段和路径自身净距仍逐条核对。
	pointClear := make(map[vector]bool)
	var permissionsByDepth [3]map[*placed][2]bool
	for depth := range permissionsByDepth {
		permissionsByDepth[depth] = densePortalLinkPermissions(linked, depth, depth+1)
	}
	clearNew := func(path []vector, p vector) bool {
		last := path[len(path)-1]
		if last == p || !inside(p) {
			return false
		}
		clear, known := pointClear[p]
		if !known {
			clear = index.nodeClear(p, nil) && !env.reservedByOther(p, source, target)
			pointClear[p] = clear
		}
		if !clear || !env.reservedSpanClear(last, p, source, target) {
			return false
		}
		var permissions map[*placed][2]bool
		if len(path) <= len(permissionsByDepth) {
			permissions = permissionsByDepth[len(path)-1]
		}
		if !index.spanClearWithLinks(last, p, permissions) {
			return false
		}
		return index.densePortalSelfClear(path, p)
	}
	byExit := map[vector]denseRoutePortal{}
	appendCandidate := func(path []vector, pathCost float64, p vector) {
		if !denseIntegerNode(p) || path[len(path)-1] == p {
			return
		}
		if len(path) == 1 && (p.x-endpoint.a.x)*outward.x+(p.y-endpoint.a.y)*outward.y < -1e-6 {
			return
		}
		delta := denseRouteWorld(p).Sub(denseRouteWorld(path[len(path)-1]))
		// 端口短链只平移或抬升，末节点已经代表前缀最高层。
		candidate := denseRoutePortal{cost: pathCost + math.Sqrt(delta.Dot(delta)), height: math.Max(p.z, path[len(path)-1].z)}
		old, exists := byExit[p]
		if (!exists || candidate.cost < old.cost-1e-9 || math.Abs(candidate.cost-old.cost) <= 1e-9 && len(path)+1 < len(old.points)) && clearNew(path, p) {
			// 先比较完整代价，仅为真正获选的出口分配一次路径。
			candidate.points = make([]vector, len(path)+1)
			copy(candidate.points, path)
			candidate.points[len(path)] = p
			byExit[p] = candidate
		}
	}
	last := base[len(base)-1]
	// 老整数口优先保持原有短接，分数口允许邻近整格，但不能退回低轨内部。
	appendCandidate(base, denseRouteLength(base), vector{math.Round(last.x + outward.x), math.Round(last.y + outward.y), math.Round(last.z)})
	stems := [][]vector{base}
	if !fixedGroundStem {
		for _, length := range []float64{.5, 1} {
			stem := vector{last.x + outward.x*length, last.y + outward.y*length, last.z}
			if clearNew(base, stem) {
				stems = append(stems, append(append([]vector{}, base...), stem))
			}
		}
	}
	for _, stem := range stems {
		origin := stem[len(stem)-1]
		reachable := [][]vector{stem}
		for z := math.Ceil(origin.z*2) / 2; z <= maximumHeight; z += .5 {
			path := stem
			if z > origin.z+1e-9 {
				point := vector{origin.x, origin.y, z}
				path = nil
				for i := len(reachable) - 1; i >= 0; i-- {
					previous := reachable[i]
					if z-previous[len(previous)-1].z > denseRouteMaximumSpan/1.3333333 {
						break
					}
					if (path == nil || len(previous)+1 < len(path)) && clearNew(previous, point) {
						path = append(append([]vector{}, previous...), point)
					}
				}
				if path == nil {
					continue
				}
				reachable = append(reachable, path)
			}
			point := path[len(path)-1]
			pathCost := denseRouteLength(path)
			if denseIntegerNode(point) && len(path) > 1 {
				candidate := denseRoutePortal{points: path, cost: pathCost, height: point.z}
				if old, exists := byExit[point]; !exists || candidate.cost < old.cost {
					byExit[point] = candidate
				}
			}
			for dx := -1.; dx <= 1; dx++ {
				for dy := -1.; dy <= 1; dy++ {
					appendCandidate(path, pathCost, vector{math.Round(point.x) + dx, math.Round(point.y) + dy, math.Round(z)})
				}
			}
		}
	}
	portals := make([]denseRoutePortal, 0, len(byExit))
	for _, portal := range byExit {
		portals = append(portals, portal)
	}
	sort.Slice(portals, func(i, j int) bool {
		a, c := portals[i], portals[j]
		if a.height != c.height {
			return a.height < c.height
		}
		if math.Abs(a.cost-c.cost) > 1e-9 {
			return a.cost < c.cost
		}
		if len(a.points) != len(c.points) {
			return len(a.points) < len(c.points)
		}
		x, y := a.points[len(a.points)-1], c.points[len(c.points)-1]
		// 外供接口同距离先保留直出，避免被两条侧移挤掉形成 U 形绕路；厂内接驳及目标端保留原有候选次序。
		if sourceSide && index.boundarySegment(endpoint.a, endpoint.a) {
			forwardA := (x.x-endpoint.a.x)*outward.x + (x.y-endpoint.a.y)*outward.y
			forwardC := (y.x-endpoint.a.x)*outward.x + (y.y-endpoint.a.y)*outward.y
			if math.Abs(forwardA-forwardC) > 1e-6 {
				return forwardA > forwardC
			}
		}
		if x.x != y.x {
			return x.x < y.x
		}
		if x.y != y.y {
			return x.y < y.y
		}
		return x.z < y.z
	})
	limited := make([]denseRoutePortal, 0, 2*(transportMaxHeight+1))
	levels := map[int]int{}
	for _, portal := range portals {
		level := int(math.Ceil(portal.height))
		if levels[level] < 2 {
			limited = append(limited, portal)
			levels[level]++
		}
	}
	return limited
}

// densePathClear 职责：复核完整接驳带链的节点、静态盒和距离；使用：提交前；边界：只复用两端实体，跨物料或路径自身近点直接拒绝。
func (env *transportEnvironment) densePathClear(points []vector, source, target *placed) bool {
	firstLinks := env.densePorts.linkedPortBuildings(source, true)
	lastLinks := env.densePorts.linkedPortBuildings(target, false)
	self := newDenseRouteSelfIndex(len(points))
	for i, point := range points {
		if point.z+1e-6 < env.minimum.z {
			return false
		}
		var reused *placed
		if i == 0 {
			reused = source
		}
		if i == len(points)-1 {
			reused = target
		}
		if reused == nil && !env.densePorts.nodeClear(point, nil) {
			return false
		}
		if i > 0 {
			permissions := densePortalLinkPermissions(firstLinks, i-1, i)
			for owner, allowed := range densePortalLinkPermissions(lastLinks, len(points)-i, len(points)-i-1) {
				if permissions == nil {
					permissions = map[*placed][2]bool{}
				}
				previous := permissions[owner]
				permissions[owner] = [2]bool{previous[0] || allowed[0], previous[1] || allowed[1]}
			}
			if !env.reservedSpanClear(points[i-1], point, source, target) || !env.densePorts.spanClearWithLinks(points[i-1], point, permissions) {
				return false
			}
		}
		if !self.addClear(env.densePorts.world(point)) {
			return false
		}
	}
	return true
}

// findDenseTransportPathPrimary 职责：按完整端口路线代价比较最低可行源高度层；使用：密铺直连及配送；边界：返回不含源且包含复用目标的路径，合流索引保持原尾链身份，取消丢弃未提交结果。
func (env *transportEnvironment) findDenseTransportPathPrimary(ctx context.Context, route *transportRoute, tail []*placed, incoming map[*placed]int, preferred vector) (points []vector, tailIndex, expanded, maximum, searches int) {
	tailIndex = -1
	source, target := route.transportSource(), route.end
	var targetPortals []denseRoutePortal
	if len(tail) == 0 {
		fallback := vector{x: -1}
		if route.to != nil {
			fallback = denseRotateVector(fallback, route.to.quarterTurns)
		}
		// 裸带回收边界保持既有东向入口；塔/箱黑盒由真实内侧邻居确定方向。
		targetPortals = env.densePortals(target, source, target, fallback, false, route.to == nil && route.edge.FlowKind == "leftover" && route.boundary == route.end)
	}
	tried := map[vector]bool{}
	bounded, excluded := 0, 0
	defer func() {
		if bounded > 0 {
			recordCandidatePlans(ctx, "transport-prefix-cost-floor", bounded, bounded-excluded, 0)
		}
	}()
	initialHeight := math.Min(transportMaxHeight, math.Max(0, math.Ceil(source.a.z)))
	for height := initialHeight; height <= env.maximum.z; height++ {
		var best []vector
		bestIndex, bestLength, bestCost := -1, math.MaxInt, math.Inf(1)
		for _, prefix := range env.densePortals(source, source, target, preferred, true, false, height) {
			if ctx.Err() != nil {
				return nil, -1, expanded, maximum, searches
			}
			start := prefix.points[len(prefix.points)-1]
			if tried[start] {
				continue
			}
			tried[start] = true
			prefixCost := env.transportPathCost(prefix.points)
			if prefixCost > bestCost {
				continue
			}
			if len(tail) == 0 && !math.IsInf(bestCost, 1) {
				bounded++
				if !env.densePrefixCanBeat(prefix.points, prefixCost, bestCost, targetPortals) {
					excluded++
					continue
				}
			}
			full, selected, cost, length, steps, peak, calls := env.findDenseTransportPrefixPath(ctx, route, tail, incoming, prefix, targetPortals)
			expanded, maximum, searches = expanded+steps, max(maximum, peak), searches+calls
			if len(full) > 0 && (cost < bestCost || cost == bestCost && length < bestLength) {
				best, bestIndex, bestCost, bestLength = full, selected, cost, length
			}
		}
		if ctx.Err() != nil {
			return nil, -1, expanded, maximum, searches
		}
		if len(best) > 0 {
			return best[1:], bestIndex, expanded, maximum, searches
		}
	}
	return
}
