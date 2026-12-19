package build

// 文件职责：在生产实体的实际纬向范围内联合安排普通和密铺直连输入与输出，最多使用三层入口。
// 使用：mode1 边界实体创建前；边界：不扩大工厂高度、不合并不同物料、不改变流量或实际带宽。

import (
	"context"
	"fmt"
	"math"
	"sort"

	"DysonSphereBox/helper/blueprint"
)

// denseBoundaryLevels 职责：固定独立边界接口的0/2/4三层能力；使用：容量下界和实际槽位规划共用；边界：厂内寻路最高层不代表边界可用层数。
const denseBoundaryLevels = 3

// denseBoundaryLayout 职责：冻结共同入口边、直入交接点和交付组位置；使用：输入创建、输出创建和边界避碰共用；边界：仅属于当前装配候选，组身份取真实路线。
type denseBoundaryLayout struct {
	handoffX, maximumX float64
	// staggerInputs 让叠放的原料口在不同列交给寻路器，保持各自槽高。
	staggerInputs bool
	// levelLimitX 职责：划定三层平直接口末端；使用：接口之后允许在模型盒外升降接入厂内线路；边界：整个 maximumX 以西仍禁止独立带段交叉。
	levelLimitX                  float64
	minimumX, minimumY, maximumY float64
	outputs                      map[*transportRoute]vector
}

// planDenseBoundaries 职责：先保留就近地面输出，再按消费者纬向位置匹配三层输入槽；使用：原料位置草案完成后；边界：不使用已拉长的旧入口 y 作为目标，容量不足明确失败。
func (b *builder) planDenseBoundaries(ctx context.Context, positions []vector, low, high vector) ([]vector, error) {
	groups, err := b.planMode1DeliveryGroups(ctx)
	if err != nil {
		return nil, err
	}
	bottom, top := math.Ceil(low.y), math.Floor(high.y)
	if b.polarFrame != nil {
		bottom, top = max(0, bottom), min(float64(b.polarFrame.height-1), top)
	}
	left := positions[0].x
	for _, p := range positions {
		left = min(left, p.x)
	}
	// 实体原点外仍有模型盒；在盒外结束三层接口，留下厂内接驳升降空间，不能将低层接口硬贴到机器侧面。
	handoff := math.Floor(low.x) - 4
	left = min(left, handoff-3)
	plan := &denseBoundaryLayout{handoffX: handoff, levelLimitX: handoff + .5, maximumX: math.Floor(low.x) - .5, minimumX: left, minimumY: bottom, maximumY: top, outputs: make(map[*transportRoute]vector)}
	if b.polarFrame != nil {
		bottom, top, err = b.mode1NativeMonitoredBoundaryRows(ctx, bottom, top)
		if err != nil {
			return nil, err
		}
		bottom, top = mode1NativeBoundaryRows(b.polarFrame, left, bottom, top)
	}
	if top < bottom {
		return nil, &blueprint.Error{Code: "GEN_E_SURFACE_CAPACITY", Message: "生产实体范围内没有独立的输入输出槽"}
	}
	pitch := 2.
	rows := int((top-bottom)/pitch) + 1
	if !b.setting.EnableFlowMonitor && (len(groups) > rows || denseBoundaryLevels*rows-len(groups) < len(positions)) {
		pitch = 1
		rows = int(top-bottom) + 1
	}
	if len(groups) > rows || len(positions) > denseBoundaryLevels*rows-len(groups) {
		return nil, &blueprint.Error{Code: "GEN_E_SURFACE_CAPACITY", Message: fmt.Sprintf("当前工厂高度最多容纳%d条独立原料带（三层），实际需要%d条；请提高带等级或使用物流设施", max(0, denseBoundaryLevels*rows-len(groups)), len(positions))}
	}
	reserved := make(map[int]bool)
	outputRows := make(map[int]bool)
	for _, group := range groups {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		y := make([]float64, 0, len(group.members))
		for _, member := range group.members {
			if member.start == nil {
				return nil, &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "交付组缺少生产接带，无法安排边界"}
			}
			y = append(y, member.start.a.y)
		}
		sort.Float64s(y)
		desired, chosen, distance := y[len(y)/2], -1, math.Inf(1)
		for row := 0; row < rows; row++ {
			// 并行交付带按一格真实格距独立排列；原料地面槽仍保留两格隔离，不能混用同一个占位表。
			if cost := math.Abs(bottom + float64(row)*pitch - desired); !outputRows[row] && cost < distance {
				chosen, distance = row, cost
			}
		}
		if chosen < 0 {
			return nil, &blueprint.Error{Code: "GEN_E_SURFACE_CAPACITY", Message: "生产实体范围内缺少独立地面交付槽"}
		}
		reserved[chosen] = true
		outputRows[chosen] = true
		if pitch == 1 {
			if chosen > 0 {
				reserved[chosen-1] = true
			}
			if chosen+1 < rows {
				reserved[chosen+1] = true
			}
		}
		plan.outputs[group.members[0]] = vector{left, bottom + float64(chosen)*pitch, 0}
	}
	desired := append([]vector(nil), positions...)
	index := 0
	for _, route := range b.transportRoutes {
		if route.from != nil {
			continue
		}
		if index >= len(desired) {
			return nil, &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "原料接口草案与真实路线数量不一致"}
		}
		desired[index].x = left
		if route.end != nil {
			desired[index].y = min(top, max(bottom, route.end.a.y))
		}
		index++
	}
	if index != len(desired) {
		return nil, &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "原料接口草案与真实路线数量不一致"}
	}
	result, err := matchDenseBoundarySlots(ctx, desired, bottom, pitch, rows, reserved)
	if err != nil {
		return nil, err
	}
	for _, point := range result {
		plan.staggerInputs = plan.staggerInputs || point.z > 0
	}
	if err := b.compactDenseGroundBoundary(ctx, plan, result, low.x); err != nil {
		return nil, err
	}
	b.denseBoundary = plan
	return result, nil
}

// mode1NativeMonitoredBoundaryRows 职责：给直连东西向接口的监测器预留原型纬向占地；使用：分配监测带所在整数行前。
// 边界：只约束接口槽位，不扩大原生窗口或改变带段和监测器的正式几何校验。
func (b *builder) mode1NativeMonitoredBoundaryRows(ctx context.Context, bottom, top float64) (float64, float64, error) {
	overflow, _ := ctx.Value(mode1MonitorBoundaryRetryKey{}).(*mode1MonitorBoundaryOverflow)
	if overflow == nil || !b.setting.EnableFlowMonitor {
		return bottom, top, nil
	}
	footprint, err := prototypeLayoutFootprint(2030, b.models[2030])
	if err != nil {
		return 0, 0, err
	}
	// 东向入料与西向交付的方向相反。监测器局部经向外包旋转成纬向外包，两种朝向都要容纳。
	inset := math.Ceil(math.Max(-footprint[0].x, footprint[1].x))
	if overflow.north {
		return bottom, min(top, float64(b.polarFrame.height-1)-inset), nil
	}
	return max(bottom, inset), top, nil
}

// mode1NativeBoundaryRows 职责：去掉极点收缩后无法放置相邻带头的端行；使用：直连固定短带的槽位分配。
// 边界：用和实际边界索引一致的带段净距筛选，布局仍须检查完整静态盒、跨层带段和最终球面规则。
func mode1NativeBoundaryRows(frame *densePolarFrame, x, bottom, top float64) (float64, float64) {
	// 原料固定短带至少有三个连续带段，第一段与第三段没有公共端点。
	// 在逐槽配对之前，用同一米制中心和带段净距筛除这些端行。
	const clearance = 2 * ordinaryBeltRadius
	index := &denseRoutePortIndex{polarFrame: frame}
	fits := func(y float64) bool {
		a := vector{x: x, y: y}
		c := vector{x: x + 1, y: y}
		first, second := index.world(a), index.world(c)
		delta := first.Sub(second)
		// 同纬线相邻两段的最近端点相隔一格。比较等价的地面中间带段米制长度。
		return delta.Dot(delta) >= clearance*clearance-1e-6
	}
	for bottom <= top && !fits(bottom) {
		bottom++
	}
	for top >= bottom && !fits(top) {
		top--
	}
	return bottom, top
}

// compactDenseGroundBoundary 职责：为可在地面接入的接口去掉大型分层接入预留；使用：联合槽位已确定、端口尚未创建；边界：先按真实静态盒及节点核验所有新短带和交付尾带，不可行时保持原三层方案。
func (b *builder) compactDenseGroundBoundary(ctx context.Context, plan *denseBoundaryLayout, inputs []vector, productionLeft float64) error {
	for _, p := range inputs {
		if p.z != 0 {
			return nil
		}
	}
	if compactProductionPorts(ctx) {
		left, ok, err := b.findDenseGroundBoundaryColumn(ctx, plan, inputs, math.Floor(productionLeft))
		if err != nil {
			return err
		}
		if ok {
			plan.moveDenseGroundBoundary(left, inputs)
			plan.maximumX = max(plan.maximumX, plan.levelLimitX)
			return nil
		}
	}
	index, err := b.prepareDenseRoutePortIndex(ctx)
	if err != nil {
		return err
	}
	left := math.Floor(productionLeft) - 3
	positions := append([]vector(nil), inputs...)
	for _, p := range plan.outputs {
		positions = append(positions, p)
	}
	for _, p := range positions {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// 两格短接包含即将进入厂区的第一步；不因缩短接口而让源端埋入模型盒。
		previous := vector{left, p.y, 0}
		if !index.nodeClear(previous, nil) {
			return nil
		}
		for step := 1.; step <= 2; step++ {
			next := vector{left + step, p.y, 0}
			if !index.nodeClear(next, nil) || !index.spanClear(previous, next) {
				return nil
			}
			previous = next
		}
	}
	plan.moveDenseGroundBoundary(left, inputs)
	return nil
}

// moveDenseGroundBoundary 职责：提交已验证的地面列及其真实短带交接列；使用：两种地面边界规划；边界：不移动已有生产实体或改变槽位高度。
func (plan *denseBoundaryLayout) moveDenseGroundBoundary(left float64, inputs []vector) {
	plan.minimumX, plan.handoffX, plan.levelLimitX = left, left+1, left+1.5
	for i := range inputs {
		inputs[i].x = left
	}
	for group, p := range plan.outputs {
		p.x = left
		plan.outputs[group] = p
	}
}

// findDenseGroundBoundaryColumn 职责：从生产最西列向外逐列查找可接线的地面边界；使用：启用紧凑接口的候选；边界：只试原地面方案向内的改变量，无解仍交由原规划。
func (b *builder) findDenseGroundBoundaryColumn(ctx context.Context, plan *denseBoundaryLayout, inputs []vector, productionColumn float64) (float64, bool, error) {
	outputs := make([]vector, 0, len(plan.outputs))
	for _, p := range plan.outputs {
		outputs = append(outputs, p)
	}
	sort.Slice(outputs, func(i, j int) bool { return outputs[i].y < outputs[j].y })
	routes := b.transportRoutingRoutes()
	for x := productionColumn; x > productionColumn-3; x-- {
		if err := ctx.Err(); err != nil {
			return 0, false, err
		}
		trial := *plan
		trial.minimumX, trial.handoffX, trial.levelLimitX = x, x+1, x+1.5
		trial.maximumX = max(trial.maximumX, trial.levelLimitX)
		index, err := b.newDenseRoutePortIndex(ctx)
		if err != nil {
			return 0, false, err
		}
		index.boundary = &trial
		if b.fitsDenseGroundBoundary(ctx, index, inputs, outputs, routes) {
			return x, true, nil
		}
	}
	return 0, false, ctx.Err()
}

// fitsDenseGroundBoundary 职责：核对已有边界段、拟建短带与生产端第一步可达性；使用：地面列试摆；边界：试摆索引独占，完整路径及最终球面规则保持原验收。
func (b *builder) fitsDenseGroundBoundary(ctx context.Context, index *denseRoutePortIndex, inputs, outputs []vector, routes []*transportRoute) bool {
	plan := index.boundary
	for _, entity := range b.all {
		if !surfaceIsBelt(entity.record.ItemID) {
			continue
		}
		next := entity
		if entity.output != nil && surfaceIsBelt(entity.output.record.ItemID) {
			next = entity.output
		}
		if !index.boundarySpanAllowed(entity.a, next.a) {
			return false
		}
		index.addBeltSpan(entity)
	}
	monitorHosts := make([]*placed, 0, len(inputs)+len(outputs))
	trialNodes := make([]*placed, 0, 3*(len(inputs)+len(outputs)))
	appendStem := func(p vector, output bool, count int) bool {
		path := make([]*placed, count)
		for step := range path {
			point := vector{plan.minimumX + float64(step), p.y, 0}
			if !index.nodeClear(point, nil) || step > 0 && !index.spanClear(path[step-1].a, point) {
				return false
			}
			node := &placed{a: point, b: point, record: blueprint.Building{ItemID: int16(2000 + b.setting.BeltLv)}}
			path[step] = node
			if step > 0 {
				if output {
					connect(node, path[step-1])
					index.addBeltSpan(node)
				} else {
					connect(path[step-1], node)
					index.addBeltSpan(path[step-1])
				}
			}
			index.addNode(node)
		}
		// 第二节点及其两侧包含真实监测宿主与第一条走廊带段。
		monitorHosts = append(monitorHosts, path[1])
		trialNodes = append(trialNodes, path...)
		return true
	}
	for _, p := range inputs {
		if ctx.Err() != nil || !appendStem(p, false, 3) {
			return false
		}
	}
	outputCount := 3
	if b.setting.EnableFlowMonitor {
		outputCount++
	}
	for _, p := range outputs {
		if ctx.Err() != nil || !appendStem(p, true, outputCount) {
			return false
		}
	}
	if b.setting.EnableFlowMonitor {
		all := append(append([]*placed(nil), b.all...), trialNodes...)
		for _, host := range monitorHosts {
			if !b.flowMonitorNodeClearAmong(host, all) {
				return false
			}
		}
	}
	_, high := bounds(b.all)
	env := transportEnvironment{densePorts: index,
		minimum: vector{plan.minimumX, plan.minimumY - 8, 0},
		maximum: vector{math.Ceil(high.x) + 8, plan.maximumY + 8, transportMaxHeight}}
	if b.polarFrame != nil {
		env.minimum.x = max(env.minimum.x, -8)
		env.minimum.y = max(env.minimum.y, 0)
		env.maximum.x = min(env.maximum.x, b.polarFrame.longitudeLimit()+8)
		env.maximum.y = min(env.maximum.y, float64(b.polarFrame.height-1))
	}
	for _, route := range routes {
		if ctx.Err() != nil || !denseBoundaryPortEscapes(&env, route.transportSource(), true) ||
			!denseBoundaryPortEscapes(&env, route.end, false) {
			return false
		}
	}
	return true
}

// denseBoundaryPortEscapes 职责：在新边界限制与临时带占位下检查向西接头可离开实际端口；使用：试摆靠近西墙的既有源宿；边界：沿用寻路器端口方向和原生槽位权限。
func denseBoundaryPortEscapes(env *transportEnvironment, port *placed, source bool) bool {
	if port == nil || !surfaceIsBelt(port.record.ItemID) || port.a.x > env.densePorts.boundary.maximumX+1 {
		return true
	}
	preferred := vector{x: -1}
	if env.densePorts.outward(port, preferred, source).x >= -1e-6 {
		return true
	}
	return len(env.densePortals(port, port, port, preferred, source, false)) > 0
}

// matchDenseBoundarySlots 职责：以保序动态规划最小化纬向偏移和升层代价；使用：输入端一维有序槽位匹配；边界：每个槽只使用一次，保留路线原顺序，最多三层且不越过地面输出预留。
func matchDenseBoundarySlots(ctx context.Context, desired []vector, bottom, pitch float64, rows int, reserved map[int]bool) ([]vector, error) {
	order := make([]int, len(desired))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return desired[order[i]].y < desired[order[j]].y })
	// 保留横向选择余地，前两层能容纳所有独立接口时，无需为了靠近消费者而启用第三层。
	levels := denseBoundaryLevels
	if len(desired) <= 2*rows-len(reserved) {
		levels = 2
	}
	slots := make([]vector, 0, rows*levels)
	for row := 0; row < rows; row++ {
		for level := 0; level < levels; level++ {
			if level == 0 && reserved[row] {
				continue
			}
			slots = append(slots, vector{0, bottom + float64(row)*pitch, float64(level * 2)})
		}
	}
	if len(desired) > len(slots) {
		return nil, &blueprint.Error{Code: "GEN_E_SURFACE_CAPACITY", Message: "三层独立原料槽容量不足"}
	}
	width := len(slots) + 1
	take := make([]bool, (len(desired)+1)*width)
	previous, current := make([]float64, width), make([]float64, width)
	for i, id := range order {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		current[0] = math.Inf(1)
		for j, slot := range slots {
			match := previous[j] + math.Abs(desired[id].y-slot.y) + slot.z*2
			current[j+1] = current[j]
			if match < current[j+1] {
				current[j+1] = match
				take[(i+1)*width+j+1] = true
			}
		}
		previous, current = current, previous
	}
	if math.IsInf(previous[len(slots)], 1) || math.IsNaN(previous[len(slots)]) {
		return nil, &blueprint.Error{Code: "GEN_E_SURFACE_CAPACITY", Message: "无法为全部原料分配独立三层接口"}
	}
	result := make([]vector, len(desired))
	for i, j := len(desired), len(slots); i > 0 && j > 0; j-- {
		if take[i*width+j] {
			id := order[i-1]
			result[id] = slots[j-1]
			result[id].x = desired[id].x
			i--
		}
	}
	return result, nil
}
