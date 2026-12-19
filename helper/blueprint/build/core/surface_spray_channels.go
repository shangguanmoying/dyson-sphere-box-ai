package build

// 文件职责：使用最终蓝图记录证明原版喷涂机的底带与高层供剂带实际穿过各自通道。
// 使用：公共喷涂终检和锚点范围；边界：货物到达通道只证明几何可取，剂种及持续份额另由物流验证。

import (
	"context"
	"fmt"
	"math"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
	"DysonSphereBox/helper/blueprint/density"
)

// sprayChannel 职责：保存原型通道的实际世界姿态；使用：宿主与供剂位置核对；边界：保留逻辑中心和碰撞中心的差异。
type sprayChannel struct {
	logical, center, axis placement.Vector
	half, width           float64
}

// sprayChannelHosts 职责：记录最终物料与剂带所属实体；使用：连接实际几何和产线证据；边界：保存记录下标而非蓝图连接编号。
type sprayChannelHosts struct {
	material, dose int
}

// sprayChannelAt 职责：按原版模型姿态还原通道；使用：定位及证明共同入口；边界：未知或残缺模型无法借其它原型通过。
func sprayChannelAt(geometry placement.PrefabGeometry, pose surfacePose, slot int) (sprayChannel, error) {
	if len(geometry.AddonAreaPoses) != 2 || len(geometry.AddonAreaColPoses) != 2 || len(geometry.AddonAreaSize) != 2 {
		return sprayChannel{}, surfaceSprayError("原型未提供两个已核对的喷涂通道")
	}
	world := func(p [3]float32) placement.Vector {
		return pose.position.Add(pose.transform(placement.Vector{float64(p[0]), float64(p[1]), float64(p[2])}))
	}
	collider := geometry.AddonAreaColPoses[slot]
	return sprayChannel{
		logical: world(geometry.AddonAreaPoses[slot].Position),
		center:  world(collider.Position),
		axis:    surfaceUnit(pose.transform(rotateSurfaceQuaternion(placement.Vector{0, 0, 1}, collider.Rotation))),
		half:    float64(geometry.AddonAreaSize[slot][2]),
		width:   float64(geometry.AddonAreaSize[slot][0]),
	}, nil
}

// contains 职责：核对带中心与真实通道轴的净距；使用：宿主搜索及采样；边界：不把另一条平行带的轮廓擦边视为供剂。
func (channel sprayChannel) contains(point placement.Vector) bool {
	delta := point.Sub(channel.center)
	along := delta.Dot(channel.axis)
	cross := delta.Sub(channel.axis.Scale(along))
	return math.Abs(along) <= channel.half && cross.Dot(cross) < channel.width*channel.width
}

// surfaceSprayError 职责：统一输出可诊断的喷涂几何失败；使用：公共规则及原生试摆；边界：不能当作已通过但未验证。
func surfaceSprayError(format string, args ...any) error {
	return &blueprint.Error{Code: "GEN_E_SPRAY_ORDER", Message: fmt.Sprintf(format, args...)}
}

// proveSurfaceSprayChannels 职责：由实际世界坐标找到每台喷涂机的两条通道和可用货物样本；使用：冻结记录与安全纬度复验；边界：返回记录下标，物料身份与方向由调用方复核。
func proveSurfaceSprayChannels(ctx context.Context, encoding *surfaceEncoding, records []blueprint.Building) (map[int]sprayChannelHosts, error) {
	hasCoater := false
	for _, record := range records {
		if record.ItemID == 2313 {
			hasCoater = true
			break
		}
	}
	if !hasCoater {
		return nil, nil
	}
	world, err := encoding.surfaceWorldPositions(records)
	if err != nil {
		return nil, err
	}
	catalog, err := placement.LoadCatalog()
	if err != nil {
		return nil, err
	}
	positions := make([]density.CargoPoint, len(world))
	var belts worldSpatialIndex
	for i, point := range world {
		positions[i] = density.CargoPoint{point.x, point.y, point.z}
		if surfaceIsBelt(records[i].ItemID) {
			belts.addPoint(point, 1, i)
		}
	}
	options := density.CargoOptions{}
	if encoding.planar {
		up := density.CargoPoint{0, 1, 0}
		options.PlanarUp = &up
	}
	sampler, err := density.NewCargoSampler(records, positions, options)
	if err != nil {
		return nil, err
	}
	matches := make(map[int]sprayChannelHosts)
	for i, coater := range records {
		if coater.ItemID != 2313 {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		proto, err := catalog.Geometry(coater.ItemID, coater.ModelIndex)
		if err != nil {
			return nil, err
		}
		pose, err := encoding.recordPose(world[i], coater.Yaw, 0, 0)
		if err != nil {
			return nil, err
		}
		var hosts [2]int
		for slot := range hosts {
			channel, err := sprayChannelAt(proto, pose, slot)
			if err != nil {
				return nil, err
			}
			host := findSurfaceSprayHost(encoding, records, positions, &belts, sampler, channel)
			if host < 0 {
				return nil, surfaceSprayError("喷涂机%d的通道%d缺少通过真实槽位及货物采样的传送带", coater.Index, slot)
			}
			hosts[slot] = host
		}
		if hosts[0] == hosts[1] {
			return nil, surfaceSprayError("喷涂机%d的物料槽与供剂槽引用同一条带", coater.Index)
		}
		matches[i] = sprayChannelHosts{material: hosts[0], dose: hosts[1]}
	}
	return matches, nil
}

// findSurfaceSprayHost 职责：匹配接近逻辑中心且货物路径进入通道的唯一带；使用：最终球面和切平面核验；边界：远处平行带、歧义带和不可寻址货物样本不能作证。
func findSurfaceSprayHost(encoding *surfaceEncoding, records []blueprint.Building, positions []density.CargoPoint, belts *worldSpatialIndex, sampler *density.CargoSampler, channel sprayChannel) int {
	host, best, second := -1, math.Inf(1), math.Inf(1)
	lift := encoding.localUp(channel.logical).Scale(.15)
	target := channel.logical.Add(lift)
	belts.any(worldSpatialNeighbors(vector{channel.logical[0], channel.logical[1], channel.logical[2]}, 1), func(i int) bool {
		point := placement.Vector(positions[i])
		offset := point.Sub(channel.logical)
		distance := offset.Dot(offset)
		if distance >= 1 || !channel.contains(point) {
			return false
		}
		sample, err := sampler.Nearest([]int32{records[i].Index}, density.CargoPoint(target), 1)
		if err != nil {
			return false
		}
		location := placement.Vector(sample.Position)
		if !channel.contains(location.Sub(encoding.localUp(location).Scale(.15))) {
			return false
		}
		if distance < best {
			host, best, second = i, distance, best
		} else if distance < second {
			second = distance
		}
		return false
	})
	if second-best < 1e-7 {
		return -1
	}
	return host
}

// verifySurfaceLineDoses 职责：验证匹配到真实通道的每个带节点均可从合规的产线供剂入口到达；使用：公共规则；边界：不以邻近但无关的传送带替代剂路。
func verifySurfaceLineDoses(line *line, entities []*placed, positions map[*placed]int, matches map[int]sprayChannelHosts, belts finalCoaterBelts, graph map[*placed][]finalMaterialEdge) error {
	if len(line.coaters) == 0 {
		return nil
	}
	item := productionSprayItem(line.info)
	if item == 0 || line.coaterInput == nil {
		return surfaceSprayError("最终喷涂机缺少真实供剂入口")
	}
	targets := make(map[*placed]bool, len(line.coaters))
	for _, coater := range line.coaters {
		index, exists := positions[coater]
		hosts, matched := matches[index]
		if !exists || !matched || hosts.material >= len(entities) || hosts.dose >= len(entities) {
			return surfaceSprayError("产线缺少已核对的喷涂机或供剂槽")
		}
		// 局部顺序证明使用与喷涂机重合的物料节点。实际采样须落到同一节点。
		if !flySamePoint(coater.a, entities[hosts.material].a) {
			return surfaceSprayError("喷涂机%d的实际通道未落在顺序检查的物料带上", index)
		}
		// 校正只移动指定带；未校正的槽仍从排布中取原宿主，防止邻近带改变剂路分配或候选资格。
		intended := coater.nativeAlignedDoseHost
		if intended == nil {
			var err error
			intended, err = assembledCoaterDoseHost(coater, belts)
			if err != nil {
				return err
			}
		}
		if intended != entities[hosts.dose] {
			return surfaceSprayError("喷涂机%d的装配供剂带与最终通道匹配不一致", index)
		}
		targets[intended] = true
	}
	if !visitFinalMaterial(graph, line.coaterInput, item, func(node *placed) bool {
		delete(targets, node)
		return len(targets) == 0
	}) {
		return surfaceSprayError("实际喷涂供剂槽无法从登记入口取得增产剂 %d", item)
	}
	return nil
}
