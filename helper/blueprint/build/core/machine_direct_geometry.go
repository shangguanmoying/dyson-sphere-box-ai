package build

// 文件职责：仅用已核对原型槽位搜索单机制造组的相对位置和直递臂。

import (
	"context"
	"slices"
	"sort"

	"DysonSphereBox/helper/blueprint/build/placement"
)

const machineDirectMaxRows = 8

// machineDirectMinSlotGap 给需要同时安排成品箱和多个原料带头的小厂保留机器间接驳净空。
const machineDirectMinSlotGap = 1.47

// machineDirectPlane 取本次局部试排独占的切平面，复用相同端口坐标和姿态变换。每根臂的跨度及运动盒仍参与当次校验。
func machineDirectPlane(ctx context.Context)*surfaceEncoding {
	if cache,_:=ctx.Value(nativeInserterSurfaceCacheKey{}).(*nativeInserterSurfaceCache);cache!=nil && cache.encoding!=nil && cache.encoding.planar {
		return cache.encoding
	}
	return newPlanarRuleEncoding()
}

// MachineDirectTopology 指定哪些内部份额进入直递位置搜索。
type MachineDirectTopology string

const (
	machineDirectAllLinks   MachineDirectTopology = "all-internal"
	machineDirectBeltFanout MachineDirectTopology = "belt-high-fanout"
)

// MachineDirectPreference 指定同一组只读几何种子的排序和局部端口放置顺序。
type MachineDirectPreference string

const (
	machineDirectShortLinks MachineDirectPreference = "prefer-direct-links"
	machineDirectSmallBody  MachineDirectPreference = "prefer-compact-body"
)

// MachineDirectSpec 保存确定的只读位置种子。候选仅复算槽对和实体规则，不重复位置束搜索。
type MachineDirectSpec struct {
	// Seams 保存紧凑种子的四分之一格局部相位，原整数种子仍为默认。
	Seams machineDirectSeamOffsets `json:"seams,omitzero"`
	// PackedCollection 保留整块搜索确认的实际成品箱位置和正交方向。
	PackedCollection bool                         `json:"packedCollection,omitempty"`
	Collection       [3]int                       `json:"collection,omitempty"`
	Envelope         [4]int                       `json:"envelope,omitempty"`
	Topology         MachineDirectTopology        `json:"topology"`
	Preference       MachineDirectPreference      `json:"preference"`
	PositionIndex    int                          `json:"positionIndex"`
	Positions        [machineDirectMaxRows][3]int `json:"positions"`
}

type machineDirectPose struct {
	x, y, yaw int
	placed    bool
}

type machineDirectSlot struct {
	x, y, dx, dy float64
}

type machineDirectPrototype struct {
	slots     [4][]machineDirectSlot
	boxes     [4][]placement.Box
	footprint *[2]vector
}

type machineDirectWire struct {
	from, to int
	route    *transportRoute
}

type machineDirectLink struct {
	fromSlot, toSlot, reach int
}

type machineDirectLayout struct {
	poses        [machineDirectMaxRows]machineDirectPose
	used         [machineDirectMaxRows]uint16
	links        []machineDirectLink
	direct, area int
	railMissing  int
	armCost      float64
}

// machineDirectPrototypes 将四个正交方向的建筑盒和端口换算到普通布局切平面。
func (b *builder) machineDirectPrototypes(items []int) ([]machineDirectPrototype, error) {
	catalog, err := placement.LoadCatalog()
	if err != nil {
		return nil, err
	}
	plane := newPlanarRuleEncoding()
	prototypes := make([]machineDirectPrototype, len(items))
	for i, item := range items {
		id, model := int16(item), b.models[item]
		key := [2]int16{id, model}
		if cached, ok := machineDirectPrototypeCoordinates.Load(key); ok {
			prototypes[i] = cached.(machineDirectPrototype)
			continue
		}
		geometry, err := catalog.Geometry(id, model)
		if err != nil {
			return nil, err
		}
		shapes, err := catalog.Shapes(id, model)
		if err != nil {
			return nil, err
		}
		prototypes[i].footprint, err = prototypeLayoutFootprint(id, model)
		if err != nil {
			return nil, err
		}
		for yaw := range 4 {
			base, err := plane.recordPose(vector{}, float32(yaw*90), 0, 0)
			if err != nil {
				return nil, err
			}
			for _, slot := range geometry.SlotPoses {
				port := surfaceSlotPose(base, slot, false)
				prototypes[i].slots[yaw] = append(prototypes[i].slots[yaw], machineDirectSlot{
					x: port.position[0] / planarGridLength, y: port.position[2] / planarGridLength,
					dx: port.axes[2][0], dy: port.axes[2][2],
				})
			}
			for _, shape := range shapes {
				box, err := plane.colliderBox(vector{}, float32(yaw*90), shape)
				if err != nil {
					return nil, err
				}
				prototypes[i].boxes[yaw] = append(prototypes[i].boxes[yaw], box)
			}
		}
		machineDirectPrototypeCoordinates.Store(key, prototypes[i])
	}
	return prototypes, nil
}

func (p machineDirectPose) box(box placement.Box) placement.Box {
	box.Center[0] += float64(p.x) * planarGridLength
	box.Center[2] += float64(p.y) * planarGridLength
	return box
}

func (p machineDirectPose) port(slot machineDirectSlot) vector {
	return vector{x: float64(p.x) + slot.x, y: float64(p.y) + slot.y}
}

func machineDirectClash(prototypes []machineDirectPrototype, poses [machineDirectMaxRows]machineDirectPose, index int, pose machineDirectPose) bool {
	for i, other := range poses[:len(prototypes)] {
		if i == index || !other.placed {
			continue
		}
		for _, a := range prototypes[index].boxes[pose.yaw] {
			for _, b := range prototypes[i].boxes[other.yaw] {
				if pose.box(a).Overlaps(other.box(b)) {
					return true
				}
			}
		}
	}
	return false
}

// machineDirectMatch 为已摆定机器选不同的槽对，近似跨度先筛选，最终实体仍由现有规则实测。
func machineDirectMatch(layout *machineDirectLayout, prototypes []machineDirectPrototype, wires []machineDirectWire, setting Setting) {
	machineDirectMatchWithMinimum(layout, prototypes, wires, setting, machineDirectMinSlotGap)
}

// machineDirectMatchWithMinimum 控制近距候选的局部预筛，真实跨度由公共规则复测。
func machineDirectMatchWithMinimum(layout *machineDirectLayout, prototypes []machineDirectPrototype, wires []machineDirectWire, setting Setting, minimum float64) {
	layout.links = make([]machineDirectLink, len(wires))
	machineDirectMatchCached(layout, prototypes, wires, setting, minimum, nil)
}

// machineDirectMatchCached 职责：按同一顺序匹配真实槽位；使用：束搜索评分与正式端口选择；边界：只有具备独立链接缓冲区的布局保存逐边选择。
func machineDirectMatchCached(layout *machineDirectLayout, prototypes []machineDirectPrototype, wires []machineDirectWire, setting Setting, minimum float64, memo machineDirectSlotMemo) {
	layout.used = [machineDirectMaxRows]uint16{}
	count := 0
	cost := 0.
	for index, wire := range wires {
		a, b := layout.poses[wire.from], layout.poses[wire.to]
		if !a.placed || !b.placed {
			continue
		}
		link, best := findMachineDirectSlot(memo, index, machineDirectPosePair{a, b},
			prototypes[wire.from].slots[a.yaw], prototypes[wire.to].slots[b.yaw],
			setting.InserterLv, wire.route.rate, minimum, layout.used[wire.from], layout.used[wire.to])
		if layout.links != nil {
			layout.links[index] = link
		}
		if link.reach != 0 {
			layout.used[wire.from] |= 1 << link.fromSlot
			layout.used[wire.to] |= 1 << link.toSlot
			count++
			cost += best
		}
	}
	loX, loY, hiX, hiY := 0, 0, 0, 0
	for _, pose := range layout.poses {
		loX, loY, hiX, hiY = min(loX, pose.x), min(loY, pose.y), max(hiX, pose.x), max(hiY, pose.y)
	}
	width, height := hiX-loX+4, hiY-loY+4
	layout.direct, layout.area, layout.armCost = count, width*height, cost
}

// searchMachineDirectLayouts 按规范图邻接顺序进行有界束搜索；未能直递的边仍保留到真实带路阶段。
func searchMachineDirectLayouts(ctx context.Context, prototypes []machineDirectPrototype, wires []machineDirectWire, setting Setting) []machineDirectLayout {
	return searchMachineDirectLayoutsWithSlots(ctx, prototypes, wires, setting, newMachineDirectSlotMemo(len(wires)))
}

// searchMachineDirectLayoutsWithSlots 职责：在拓扑、设备、跨度和槽原型一致时复用只读槽候选；使用：整块自由和按行两束。
// 边界：保留每束自己的排序、占槽、束宽和位置。阶段内只保存评分所需数据，留到最后的种子才写入链接数组。
func searchMachineDirectLayoutsWithSlots(ctx context.Context, prototypes []machineDirectPrototype, wires []machineDirectWire, setting Setting, memo machineDirectSlotMemo) []machineDirectLayout {
	degree := make([]int, len(prototypes))
	for _, wire := range wires {
		degree[wire.from]++
		degree[wire.to]++
	}
	compact, _ := ctx.Value(machineDirectCompactSearchKey{}).(machineDirectCompactSearch)
	centerLimit := compact.span
	minimum := machineDirectMinSlotGap
	if value, ok := ctx.Value(periodicShortReachKey{}).(float64); ok {
		minimum = value
	}
	anchor := slices.Index(degree, slices.Max(degree))
	initial := machineDirectLayout{}
	initial.poses[anchor].placed = true
	beam := []machineDirectLayout{initial}
	for stage := 1; stage < len(prototypes); stage++ {
		if ctx.Err() != nil {
			return nil
		}
		var next []machineDirectLayout
		best, bestCount := -1, -1
		for i := range prototypes {
			if beam[0].poses[i].placed {
				continue
			}
			count := 0
			for _, w := range wires {
				if w.from == i && beam[0].poses[w.to].placed || w.to == i && beam[0].poses[w.from].placed {
					count++
				}
			}
			if rank := count*16 + degree[i]; rank > bestCount {
				best, bestCount = i, rank
			}
		}
		for _, layout := range beam {
			seen := map[machineDirectPose]bool{}
			for _, parent := range layout.poses {
				if !parent.placed {
					continue
				}
				for axis := range 2 {
					for _, sign := range []int{-1, 1} {
						for offset := 3; offset <= 5; offset++ {
							for lateral := -2; lateral <= 2; lateral++ {
								dx, dy := sign*offset, lateral
								if axis == 1 {
									dx, dy = dy, dx
								}
								// 六/十二槽的四向分布由目录给出；四向机身等价时重复位置在这里收敛。
								pose := machineDirectPose{x: parent.x + dx, y: parent.y + dy, placed: true}
								if seen[pose] {
									continue
								}
								seen[pose] = true
								candidate := layout
								candidate.poses[best] = pose
								if compact.rowPitch > 0 && pose.y%compact.rowPitch != 0 {
									continue
								}
								if centerLimit > 0 && !compact.centersFit(candidate) {
									continue
								}
								if machineDirectClash(prototypes, layout.poses, best, pose) {
									continue
								}
								machineDirectMatchCached(&candidate, prototypes, wires, setting, minimum, memo)
								if centerLimit > 0 {
									candidate.area = machineDirectBodyArea(candidate, prototypes)
									candidate.railMissing = compact.railMiss(candidate, prototypes, setting)
								}
								next = append(next, candidate)
							}
						}
					}
				}
			}
		}
		if len(next) == 0 {
			return nil
		}
		keyed := map[[machineDirectMaxRows]machineDirectPose]bool{}
		beam = beam[:0]
		widthPerPreference := 16
		if centerLimit > 0 {
			widthPerPreference = 56
		}
		for _, pref := range []MachineDirectPreference{machineDirectShortLinks, machineDirectSmallBody} {
			sortMachineDirectLayouts(next, pref)
			kept := 0
			for _, candidate := range next {
				key := machineDirectRotationKey(candidate.poses)
				if keyed[key] {
					continue
				}
				keyed[key] = true
				beam = append(beam, candidate)
				kept++
				if kept == widthPerPreference {
					break
				}
			}
		}
	}
	for i := range beam {
		candidate := &beam[i]
		area := candidate.area
		candidate.links = make([]machineDirectLink, len(wires))
		machineDirectMatchCached(candidate, prototypes, wires, setting, minimum, memo)
		candidate.area = area
	}
	return beam
}

func sortMachineDirectLayouts(layouts []machineDirectLayout, preference MachineDirectPreference) {
	sort.SliceStable(layouts, func(i, j int) bool {
		a, b := layouts[i], layouts[j]
		if preference == machineDirectSmallBody && a.area+12*a.railMissing != b.area+12*b.railMissing {
			return a.area+12*a.railMissing < b.area+12*b.railMissing
		}
		if a.direct != b.direct {
			return a.direct > b.direct
		}
		if a.area+12*a.railMissing != b.area+12*b.railMissing {
			return a.area+12*a.railMissing < b.area+12*b.railMissing
		}
		return a.armCost < b.armCost
	})
}

// machineDirectRotationKey 避免绕原点的四个整体转向耗尽束宽。实际装配保留候选原姿态。
func machineDirectRotationKey(poses [machineDirectMaxRows]machineDirectPose) [machineDirectMaxRows]machineDirectPose {
	key := poses
	for range 3 {
		for i := range poses {
			poses[i].x, poses[i].y = poses[i].y, -poses[i].x
		}
		for i, p := range poses {
			if p.x == key[i].x && p.y == key[i].y {
				continue
			}
			if p.x < key[i].x || p.x == key[i].x && p.y < key[i].y {
				key = poses
			}
			break
		}
	}
	return key
}
