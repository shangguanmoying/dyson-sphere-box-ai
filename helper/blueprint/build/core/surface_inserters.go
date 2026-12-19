package build

// 文件职责：根据原型 slotPoses 修正球面分拣器端点并还原动态建造盒。
// 使用：最终 float32 记录的动态预检；边界：数值复现不等同于 Unity Physics、地形或已有建筑查询。

import (
	"context"
	"fmt"
	"math"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
)

// surfacePose 职责：保存世界位置及单位旋转基；使用：端口与动态盒变换；边界：不表示原始蓝图格坐标。
type surfacePose struct {
	position placement.Vector
	axes     [3]placement.Vector
}

// transform 职责：把局部向量旋转到世界；使用：端口位置和轴；边界：不加位置平移。
func (pose surfacePose) transform(v placement.Vector) placement.Vector {
	return pose.axes[0].Scale(v[0]).Add(pose.axes[1].Scale(v[1])).Add(pose.axes[2].Scale(v[2]))
}

// rotateSurfaceQuaternion 职责：按已提取的 Unity 四元数旋转局部向量；使用：slotPoses 与碰撞体；边界：四元数须为单位值。
func rotateSurfaceQuaternion(v placement.Vector, q [4]float32) placement.Vector {
	u := placement.Vector{float64(q[0]), float64(q[1]), float64(q[2])}
	cross := u.Cross(v)
	return v.Add(cross.Scale(2 * float64(q[3]))).Add(u.Cross(cross).Scale(2))
}

// surfaceSlotPose 职责：把原型端口变换为世界姿态，并按输出端反转水平朝向；使用：分拣器修正及独立 DLL 契约测试；边界：端口与建筑姿态须来自已核对目录，不判断修正量是否合法。
func surfaceSlotPose(base surfacePose, slot placement.Pose, output bool) surfacePose {
	port := surfacePose{position: base.position.Add(base.transform(placement.Vector{float64(slot.Position[0]), float64(slot.Position[1]), float64(slot.Position[2])}))}
	for axis, unit := range [3]placement.Vector{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}} {
		port.axes[axis] = base.transform(rotateSurfaceQuaternion(unit, slot.Rotation))
	}
	if output {
		port.axes[0] = port.axes[0].Scale(-1)
		port.axes[2] = port.axes[2].Scale(-1)
	}
	return port
}

// surfacePoseFromBox 职责：在已选坐标基上附加俯仰和倾斜；使用：平面与球面姿态适配；边界：不改变原型盒或 yaw。
func surfacePoseFromBox(box placement.Box, pitch, tilt float32) surfacePose {
	pose := surfacePose{position: box.Center, axes: box.Axes}
	x, z := float64(pitch)*math.Pi/180, float64(tilt)*math.Pi/180
	sx, cx, sz, cz := math.Sin(x), math.Cos(x), math.Sin(z), math.Cos(z)
	pose.axes = [3]placement.Vector{
		pose.transform(placement.Vector{cz, sz * cx, sz * sx}),
		pose.transform(placement.Vector{-sz, cz * cx, cz * sx}),
		pose.transform(placement.Vector{0, -sx, cx}),
	}
	return pose
}

// surfaceUnit 职责：安全归一化世界向量；使用：动态方向计算；边界：零向量返回零，不产生 NaN。
func surfaceUnit(v placement.Vector) placement.Vector {
	if length := math.Sqrt(v.Dot(v)); length > 1e-9 {
		return v.Scale(1 / length)
	}
	return placement.Vector{}
}

// surfaceInserterBuried 职责：复现游戏两端均埋入基准球面的 MayBeBuried 判定；使用：端口修正后；边界：仅支持已核对的半径 200，不代替实际地形高度查询。
func surfaceInserterBuried(poses [2]surfacePose) bool {
	limit := float32(200) - float32(.1)
	limit *= limit
	for _, pose := range poses {
		// Unity 对位置加端点 up 后按 float32 顺序求平方和，边界相等时不判埋入。
		x := float32(pose.position[0]) + float32(pose.axes[1][0])
		y := float32(pose.position[1]) + float32(pose.axes[1][1])
		z := float32(pose.position[2]) + float32(pose.axes[1][2])
		if x*x+y*y+z*z >= limit {
			return false
		}
	}
	return true
}

// surfaceInserterBoxes 职责：修正连接非带端口的两端，检查数据方向与距离并生成拉伸盒；使用：动态碰撞入口；边界：不改写蓝图原始端点，不冒充完整 CalcSegmentsAcross 与科技验证。
func (encoding *surfaceEncoding) surfaceInserterBoxes(ctx context.Context, records []blueprint.Building) ([]placement.OwnedBox, error) {
	return encoding.surfaceInserterBoxesMeasured(ctx, records, nil)
}

// surfaceInserterBoxesMeasured 职责：在同一端口修正流程中记录游戏实际跨格参数；使用：球面重定位后的能力一致性复核；边界：任一规则失败时调用方不得使用部分结果。
func (encoding *surfaceEncoding) surfaceInserterBoxesMeasured(ctx context.Context, records []blueprint.Building, spans map[int32]int32) ([]placement.OwnedBox, error) {
	return encoding.measureSurfaceInserterBoxes(ctx, records, spans, spans == nil)
}

// measureSurfaceInserterBoxes 职责：投影并核对同一组实际分拣器；使用：终检或所选锚点的同时测距校验；边界：写跨度可选，写值不隐式关闭直递设备的原配置检查。
func (encoding *surfaceEncoding) measureSurfaceInserterBoxes(ctx context.Context, records []blueprint.Building, spans map[int32]int32, requireExactMachineDirect bool) ([]placement.OwnedBox, error) {
	cache := nativeInserterCacheFromContext(ctx, encoding)
	var firstStorage, secondStorage [3]vector
	var first []vector
	var err error
	if cache != nil && len(records) <= len(firstStorage) {
		first = firstStorage[:len(records)]
		err = cache.positionsInto(first, records, false)
	} else if cache != nil {
		first, err = cache.positions(records, false)
	} else {
		first, err = encoding.surfaceWorldPositions(records)
	}
	if err != nil {
		return nil, err
	}
	var second []vector
	if cache != nil && len(records) <= len(secondStorage) {
		second = secondStorage[:len(records)]
		err = cache.positionsInto(second, records, true)
	} else if cache != nil {
		second, err = cache.positions(records, true)
	} else {
		second, err = encoding.surfaceSecondPositions(records)
	}
	if err != nil {
		return nil, err
	}
	return encoding.measureSurfaceInserterBoxesAtWorld(ctx, records, first, second, spans, requireExactMachineDirect)
}

// surfaceInserterBoxesAtWorld 职责：用明确世界端点执行正式分拣器槽位、方向、跨度及动态盒计算；使用：最终编码记录与原生单元落位共用；边界：端点须与记录一一对应，不修改实体姿态、碰撞原型或规则阈值。
func (encoding *surfaceEncoding) surfaceInserterBoxesAtWorld(ctx context.Context, records []blueprint.Building, first, second []vector, spans map[int32]int32) ([]placement.OwnedBox, error) {
	return encoding.measureSurfaceInserterBoxesAtWorld(ctx, records, first, second, spans, spans == nil)
}

// measureSurfaceInserterBoxesAtWorld 职责：执行已映射端点的槽位修正、跨度和运动盒计算；使用：只读坐标阶段；边界：跨度写入与直递参数硬检查分别由调用方指定。
func (encoding *surfaceEncoding) measureSurfaceInserterBoxesAtWorld(ctx context.Context, records []blueprint.Building, first, second []vector, spans map[int32]int32, requireExactMachineDirect bool) ([]placement.OwnedBox, error) {
	if len(first) != len(records) || len(second) != len(records) {
		return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "分拣器世界端点与建筑记录数量不一致"}
	}
	catalog, err := placement.LoadCatalog()
	if err != nil {
		return nil, err
	}
	var byIndex map[int32]int
	if len(records) > 3 {
		byIndex = make(map[int32]int, len(records))
		for i, record := range records {
			byIndex[record.Index] = i
		}
	}
	cache := nativeInserterCacheFromContext(ctx, encoding)
	boxes := []placement.OwnedBox{}
	for i, record := range records {
		if ctx.Err() != nil {
			return nil, &blueprint.Error{Code: "GEN_E_TIMEOUT", Message: "分拣器动态检查已取消或超时"}
		}
		if record.ItemID < 2011 || record.ItemID > 2014 {
			continue
		}
		poses := [2]surfacePose{}
		poses[0], err = cache.pose(encoding, first[i], record.Yaw, record.Pitch, record.Tilt)
		if err != nil {
			return nil, err
		}
		poses[1], err = cache.pose(encoding, second[i], record.Yaw2, record.Pitch2, record.Tilt2)
		if err != nil {
			return nil, err
		}
		connections := [2]int32{record.InputObjIdx, record.OutputObjIdx}
		slots := [2]int8{record.InputFromSlot, record.OutputToSlot}
		var hosts [2]int
		belt := [2]bool{}
		for end, index := range connections {
			if index < 0 {
				return nil, &blueprint.Error{Code: "GEN_E_SURFACE_ROUTING", Message: fmt.Sprintf("分拣器 %d 缺少已知连接端点", record.Index)}
			}
			j := inserterHostIndex(records, byIndex, index)
			if j < 0 {
				return nil, &blueprint.Error{Code: "GEN_E_SURFACE_ROUTING", Message: "分拣器连接指向蓝图外部"}
			}
			hosts[end] = j
			belt[end] = surfaceIsBelt(records[j].ItemID)
		}
		for end, index := range connections {
			if belt[end] {
				continue
			}
			j := hosts[end]
			key := nativeInserterPortKey{point: first[j], yaw: records[j].Yaw, item: records[j].ItemID, model: records[j].ModelIndex, slot: slots[end], output: end == 1}
			var cached *nativeInserterPortValue
			if cache != nil {
				cached = cache.ports[key]
			}
			var base, port surfacePose
			if cached != nil {
				base, port = cached.base, cached.port
			} else {
				geometry, err := catalog.Geometry(records[j].ItemID, records[j].ModelIndex)
				if err != nil || int(slots[end]) < 0 || int(slots[end]) >= len(geometry.SlotPoses) {
					return nil, &blueprint.Error{Code: "GEN_E_COLLISION_UNVERIFIED", Message: fmt.Sprintf("分拣器 %d 连接建筑 %d 的端口 %d 无已核对几何", record.Index, index, slots[end])}
				}
				base, err = cache.pose(encoding, first[j], records[j].Yaw, 0, 0)
				if err != nil {
					return nil, err
				}
				port = surfaceSlotPose(base, geometry.SlotPoses[slots[end]], end == 1)
				if cache != nil {
					if len(cache.ports) >= 8192 {
						clear(cache.ports)
					}
					cached = &nativeInserterPortValue{base: base, port: port}
					cache.ports[key] = cached
				}
			}
			delta := port.position.Sub(poses[end].position)
			poses[end] = port
			other := 1 - end
			if belt[other] {
				// 带端沿原分拣器 forward 投影，保持带方向垂直的端点校正分量。
				beltHost := hosts[other]
				beltRecord := records[beltHost]
				beltPose, err := cache.pose(encoding, first[beltHost], beltRecord.Yaw, 0, 0)
				if err != nil {
					return nil, err
				}
				if math.Abs(surfaceUnit(poses[1].position.Sub(poses[0].position)).Dot(beltPose.axes[2])) < .5 {
					forward := poses[other].axes[2]
					poses[other].position = poses[other].position.Add(delta.Sub(forward.Scale(delta.Dot(forward))))
				}
			}
			var grid float64
			if cached != nil && cached.gridReady {
				grid = cached.grid
			} else {
				grid, err = encoding.localGridSize(base.position, port.axes[2])
				if err != nil {
					return nil, err
				}
				if cached != nil {
					cached.grid, cached.gridReady = grid, true
				}
			}
			correction := math.Sqrt(delta.Dot(delta)) / grid
			lateral := math.Abs(port.axes[0].Dot(delta))
			invalid := correction > .8001 && (lateral > .5001 || lateral < .1 && correction > 1.6001 || lateral >= .1 && correction > .8001)
			if records[j].ItemID == 2312 {
				limit := 2.5 - .1*float64(end)
				invalid = correction > limit+1e-4 && lateral > limit+1e-4
			}
			if invalid {
				return nil, &blueprint.Error{Code: "GEN_E_SURFACE_ROUTING", Message: fmt.Sprintf("分拣器 %d 的端口修正量超出游戏限制", record.Index)}
			}
			// 游戏在修正每一端后立即保留反向数据错误；不能只检查两端都修正后的最终姿态。
			if surfaceUnit(poses[1].position.Sub(poses[0].position)).Dot(poses[end].axes[2]) < 0 {
				return nil, &blueprint.Error{Code: "GEN_E_SURFACE_ROUTING", Message: fmt.Sprintf("分拣器 %d 在第 %d 端口修正时方向反向", record.Index, end+1)}
			}
		}
		direction := poses[1].position.Sub(poses[0].position)
		length := math.Sqrt(direction.Dot(direction))
		minimum, maximum := .6, 5.5
		if belt[0] && belt[1] {
			minimum, maximum = .4, 5
		} else if !belt[0] && !belt[1] {
			minimum, maximum = .9, 7.5
		}
		if length < minimum-1e-4 || length > maximum+1e-4 {
			return nil, &blueprint.Error{Code: "GEN_E_SURFACE_ROUTING", Message: fmt.Sprintf("分拣器 %d 修正后长度 %.3f 超出游戏范围", record.Index, length)}
		}
		centers := [2]placement.Vector{}
		for end, host := range hosts {
			p := first[host]
			centers[end] = placement.Vector{p.x, p.y, p.z}
		}
		reference := centers[0].Add(centers[1]).Scale(.5)
		acrossLimit, minimumGrid := 3.499, .88
		if belt[0] && !belt[1] {
			reference = centers[1]
		} else if !belt[0] && belt[1] {
			reference = centers[0]
		} else if belt[0] && belt[1] {
			acrossLimit, minimumGrid = 3.2, .8
		} else {
			acrossLimit, minimumGrid = 3.799, 1.451
		}
		across, err := encoding.segmentsAcross(reference, poses[0].position, poses[1].position)
		if err != nil {
			return nil, err
		}
		height := encoding.endpointHeightGap(poses[0].position, poses[1].position)
		if across > acrossLimit+1e-4 || math.Hypot(across, height) < minimumGrid-1e-4 {
			return nil, &blueprint.Error{Code: "GEN_E_SURFACE_ROUTING", Message: fmt.Sprintf("分拣器 %d 修正后的跨格距离 %.3f 超出游戏范围", record.Index, across)}
		}
		forward := surfaceUnit(direction)
		trace := 0.
		for axis := range poses[0].axes {
			trace += poses[0].axes[axis].Dot(poses[1].axes[axis])
		}
		backwards := !belt[0] && forward.Dot(poses[0].axes[2]) < 0 || !belt[1] && forward.Dot(poses[1].axes[2]) < 0
		if backwards || surfaceInserterAngleLimitExceeded(forward.Dot(poses[0].axes[2]), forward.Dot(poses[1].axes[2]), (trace-1)*.5) {
			return nil, &blueprint.Error{Code: "GEN_E_SURFACE_ROUTING", Message: fmt.Sprintf("分拣器 %d 修正后的端点偏斜超过游戏限制（端点夹角%.2f°/%.2f°，姿态差%.2f°）", record.Index, math.Acos(math.Min(1, math.Abs(forward.Dot(poses[0].axes[2]))))*180/math.Pi, math.Acos(math.Min(1, math.Abs(forward.Dot(poses[1].axes[2]))))*180/math.Pi, math.Acos(math.Max(-1, math.Min(1, (trace-1)*.5)))*180/math.Pi)}
		}
		if encoding.inserterBuried(poses) {
			return nil, &blueprint.Error{Code: "GEN_E_SURFACE_ROUTING", Message: fmt.Sprintf("分拣器 %d 修正后的两端埋入行星基准球面", record.Index)}
		}
		machineDirect := !belt[0] && !belt[1] && records[hosts[0]].RecipeID > 0 && records[hosts[1]].RecipeID > 0
		if spans != nil || machineDirect {
			// 游戏在最终姿态上取跨格值，双建筑端先减0.3，再用Mathf的偶数舍入写参数。
			reach := float32(across)
			if !belt[0] && !belt[1] {
				reach -= .3
			}
			actual := int32(math.RoundToEven(float64(max(float32(1), min(float32(3), reach)))))
			if requireExactMachineDirect && machineDirect && (len(record.Parameters) != 1 || record.Parameters[0] != actual) {
				return nil, &blueprint.Error{Code: "GEN_E_INSERTER_CAPACITY", Message: fmt.Sprintf("机对机分拣器 %d 最终跨格 %d 与配置不一致", record.Index, actual)}
			}
			if spans != nil {
				spans[record.Index] = actual
			}
		}
		right := surfaceUnit(poses[0].axes[1].Add(poses[1].axes[1]).Cross(forward))
		frame := surfacePose{position: poses[0].position.Add(poses[1].position).Scale(.5), axes: [3]placement.Vector{right, forward.Cross(right), forward}}
		shapes, err := cache.colliderShapes(catalog, record.ItemID, record.ModelIndex)
		if err != nil {
			return nil, err
		}
		for _, shape := range shapes {
			shape.Extents[2] += float32(length*.5) - .5
			for end := range belt {
				if belt[end] {
					shape.Position[2] += float32(end*2-1) * .35
					shape.Extents[2] += .35
				}
			}
			shape.Extents[2] = max(.1, shape.Extents[2])
			box := placement.Box{Center: frame.position.Add(frame.transform(placement.Vector{float64(shape.Position[0]), float64(shape.Position[1]), float64(shape.Position[2])})), HalfSize: placement.Vector{float64(shape.Extents[0]), float64(shape.Extents[1]), float64(shape.Extents[2])}}
			for axis, unit := range [3]placement.Vector{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}} {
				box.Axes[axis] = frame.transform(rotateSurfaceQuaternion(unit, shape.Rotation))
			}
			boxes = append(boxes, placement.OwnedBox{Owner: int(record.Index), Geometry: box})
		}
	}
	return boxes, nil
}

// inserterHostIndex 职责：定位指定记录号的连接宿主；使用：单臂枚举直接查三条记录，完整终检使用映射；边界：重复记录号与原映射一致，均取最后一条。
func inserterHostIndex(records []blueprint.Building, byIndex map[int32]int, index int32) int {
	if byIndex != nil {
		if position, exists := byIndex[index]; exists {
			return position
		}
		return -1
	}
	for i := len(records) - 1; i >= 0; i-- {
		if records[i].Index == index {
			return i
		}
	}
	return -1
}

// surfaceInserterAngleLimitExceeded 职责：对齐原生24度端点偏角及30度姿态差上限；使用：完整分拣器校验；边界：不在余弦阈值上减容差，以免把实际超过角度上限的记录放行。
func surfaceInserterAngleLimitExceeded(firstDot, secondDot, relativeCos float64) bool {
	return math.Abs(firstDot) < math.Cos(24*math.Pi/180) || math.Abs(secondDot) < math.Cos(24*math.Pi/180) || relativeCos < math.Cos(30*math.Pi/180)
}
