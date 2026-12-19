package build

// 文件职责：将实际交付箱纳入单机制造组的只读位置种子，保留普通无约束分支作为回退。

import (
	"context"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/utils/exact"
)

type machineDirectPackingKey struct{}
type machineDirectCompactSearchKey struct{}

type machineDirectCompactSearch struct {
	span, rowPitch int
	groups         []machineDirectRailGroup
}

// machineDirectPacking 保存一次候选的箱位及原料接驳偏好，值随装配上下文传递。
type machineDirectPacking struct {
	collection [3]int
	seams      machineDirectSeamOffsets
	envelope   [4]int
	// collectionStaticChecked 记录当前机器姿态和固定箱位的静态盒已核验；仅供本次局部端口试排使用。
	collectionStaticChecked bool
}

func (p machineDirectPacking) contains(point vector) bool {
	return point.x >= float64(p.envelope[0]) && point.x <= float64(p.envelope[2]) &&
		point.y >= float64(p.envelope[1]) && point.y <= float64(p.envelope[3])
}

// checkMachineDirectPackedPower 确保真实供电设施的物理外缘也落在已完成的 Area 里。
// 供电使用共同选位和终检。候选失败正常回退，不移动任何已绑定端口。
func (b *builder) finishMachineDirectPacking(ctx context.Context, req Request) error {
	encoding := b.connectedPowerEncoding
	if encoding != nil && len(encoding.areas) != 1 {
		return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "单机整块的补电与紧凑选址需要单一物理区域"}
	}
	for _, p := range b.all {
		if !surfaceIsPowerNode(p.record.ItemID) {
			continue
		}
		footprint, err := prototypeLayoutFootprint(p.record.ItemID, p.record.ModelIndex)
		if err != nil {
			return err
		}
		p.layoutFootprint = footprint
	}
	if encoding != nil {
		area := encoding.areas[0]
		lo, hi := bounds(b.all)
		if lo.x < -1e-6 || lo.y < -1e-6 || hi.x > float64(area.Width)-1+1e-6 || hi.y > float64(area.Height)-1+1e-6 {
			return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "单机整块补电后真实包络越出已验证 Area"}
		}
	}
	records, _, _, err := b.records()
	if err != nil {
		return err
	}
	if encoding == nil {
		encoding = newPlanarRuleEncoding()
	} else if err := encoding.applyRecords(b.all, records); err != nil {
		return err
	}
	spans := map[int32]int32{}
	if _, err := encoding.surfaceInserterBoxesMeasured(ctx, records, spans); err != nil {
		return err
	}
	for i, r := range records {
		if span, ok := spans[r.Index]; ok {
			b.all[i].record.Parameters = []int32{span}
		}
	}
	_, err = b.checkMachineDirectRoutes(req.productions)
	return err
}

// machineDirectCentersFit 在紧凑分支控制中心跨度，仍允许各机器整格错位及非矩形边界。
func (p machineDirectCompactSearch) centersFit(layout machineDirectLayout) bool {
	loX, loY, hiX, hiY := 0, 0, 0, 0
	for _, pose := range layout.poses {
		if pose.placed {
			loX, loY = min(loX, pose.x), min(loY, pose.y)
			hiX, hiY = max(hiX, pose.x), max(hiY, pose.y)
		}
	}
	return hiX-loX <= p.span && hiY-loY <= p.span
}

// railMiss 统计部分布局中没有共同轨道锚点的端口数，只用于有界位置排序。
func (p machineDirectCompactSearch) railMiss(layout machineDirectLayout, prototypes []machineDirectPrototype, setting Setting) int {
	missing := 0
	const radius = 24
	for _, group := range p.groups {
		if len(group.terminals) > 4 {
			continue
		}
		placed := 0
		var hits [2][radius*2 + 1]uint8
		maximum := 0
		for i, terminal := range group.terminals {
			pose := layout.poses[terminal.row]
			if !pose.placed {
				continue
			}
			placed++
			for index, slot := range prototypes[terminal.row].slots[pose.yaw] {
				if layout.used[terminal.row]&(1<<index) != 0 {
					continue
				}
				x, y := int(math.Round(slot.dx)), int(math.Round(slot.dy))
				if absInt(x)+absInt(y) != 1 {
					continue
				}
				point := pose.port(slot)
				cross, direction, axis := int(math.Round(point.y)), y, 0
				if x != 0 {
					cross, direction, axis = int(math.Round(point.x)), x, 1
				}
				for reach := 1; reach <= 3; reach++ {
					if exact.Cmp(inserterCapacityPerMinute(setting.InserterLv, reach), terminal.rate) < 0 {
						break
					}
					at := cross + reach*direction + radius
					if at >= 0 && at < len(hits[axis]) {
						hits[axis][at] |= 1 << i
					}
				}
			}
		}
		for _, axis := range hits {
			for _, mask := range axis {
				// 每位只代表同一个真实机口。
				aligned := 0
				for mask != 0 {
					mask &= mask - 1
					aligned++
				}
				maximum = max(maximum, aligned)
			}
		}
		missing += placed - maximum
	}
	return missing
}

// machineDirectBodyArea 复用原型盒真实面积来选择外缘机器。精确臂和带盒仍由全部终检证明。
func machineDirectBodyArea(layout machineDirectLayout, prototypes []machineDirectPrototype) int {
	low, high := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for i, pose := range layout.poses[:len(prototypes)] {
		if !pose.placed {
			continue
		}
		for _, box := range prototypes[i].boxes[pose.yaw] {
			a, c := pose.box(box).Bounds()
			low[0], high[0] = min(low[0], a[0]), max(high[0], c[0])
			low[1], high[1] = min(low[1], a[2]), max(high[1], c[2])
		}
	}
	return int(math.Ceil((high[0]-low[0])/planarGridLength)+1) * int(math.Ceil((high[1]-low[1])/planarGridLength)+1)
}

func machineDirectPackingRailGroups(f machineDirectFacts, routes []*transportRoute, chosen map[*transportRoute]bool, capacity materialRate) []machineDirectRailGroup {
	var terminals []machineDirectTerminal
	belts := map[*transportRoute][]*transportRoute{}
	followers := map[*transportRoute]bool{}
	for _, row := range f.rows {
		if len(row.outputs) < 2 || slices.ContainsFunc(row.outputs, func(r *transportRoute) bool { return r.to == nil || chosen[r] }) {
			continue
		}
		belts[row.outputs[0]] = row.outputs
		for _, route := range row.outputs[1:] {
			followers[route] = true
		}
	}
	for _, route := range routes {
		if chosen[route] {
			continue
		}
		if route.from != nil && !followers[route] {
			rate := route.rate
			if len(belts[route]) > 1 {
				rate = route.from.info.facts.ConfiguredGrossOutputs[route.edge.ItemID]
			}
			terminals = append(terminals, machineDirectTerminal{route, f.names[route.from], true, rate})
		}
		if route.to != nil {
			terminals = append(terminals, machineDirectTerminal{route, f.names[route.to], false, route.rate})
		}
	}
	return machineDirectRailGroups(terminals, belts, capacity)
}

// machineDirectPackedSeeds 使用现有已核对槽与实体碰撞盒，把箱位当成单一固体交付的真实邻接对象。
// 箱不计制造设备，所有正式末端、路由、布线及供电仍通过公共程序。
func (b *builder) machineDirectPackedSeeds(ctx context.Context, facts machineDirectFacts, topology MachineDirectTopology, wires []machineDirectWire) []MachineDirectSpec {
	if len(facts.rows) >= machineDirectMaxRows {
		return nil
	}
	var delivery *transportRoute
	for _, route := range b.transportRoutes {
		if route.edge.FlowKind != "target-output" {
			continue
		}
		if delivery != nil || route.from == nil || route.to != nil || bufferFluid(route.edge.ItemID) {
			return nil
		}
		delivery = route
	}
	if delivery == nil {
		return nil
	}
	count := len(facts.rows)
	prototypes := append(slices.Clone(facts.prototypes), facts.storage)
	physical := append(slices.Clone(wires), machineDirectWire{from: facts.names[delivery.from], to: count, route: delivery})
	// 从已核对原型的实体边长推导重复机距，不读取样本面积或样本坐标。
	pitch := 1
	for _, prototype := range prototypes {
		d := prototype.footprint
		pitch = max(pitch, int(math.Ceil(max(d[1].x-d[0].x, d[1].y-d[0].y))))
	}
	span := (int(math.Ceil(math.Sqrt(float64(len(prototypes)))))-1)*pitch + 1
	assigned := map[*transportRoute]bool{}
	for _, wire := range wires {
		assigned[wire.route] = true
	}
	search := machineDirectCompactSearch{span: span, groups: machineDirectPackingRailGroups(facts, b.transportRoutes, assigned, b.logistics.beltCapacity)}
	slots := newMachineDirectSlotMemo(len(physical))
	layouts := searchMachineDirectLayoutsWithSlots(context.WithValue(ctx, machineDirectCompactSearchKey{}, search), prototypes, physical, b.setting, slots)
	search.rowPitch = pitch
	aligned := searchMachineDirectLayoutsWithSlots(context.WithValue(ctx, machineDirectCompactSearchKey{}, search), prototypes, physical, b.setting, slots)
	layouts = append(layouts, aligned...)
	type ranked struct {
		spec   MachineDirectSpec
		layout machineDirectLayout
		tracks int
		area   float64
	}
	var ready []ranked
	seen := map[[machineDirectMaxRows]machineDirectPose]bool{}
	for _, layout := range layouts {
		key := machineDirectRotationKey(layout.poses)
		if seen[key] {
			continue
		}
		seen[key] = true
		if layout.direct < 2 || layout.links[len(wires)].reach == 0 {
			continue
		}
		work := &builder{setting: b.setting, models: b.models, generationCtx: context.WithValue(ctx, machineDirectPackingKey{}, machineDirectPacking{})}
		work.installMachineDirectCore(facts, wires, layout, false)
		records, _, _, err := work.records()
		if err != nil || machineDirectPlane(ctx).validateInserterGeometry(ctx, records) != nil {
			continue
		}
		box := layout.poses[count]
		spec := MachineDirectSpec{Topology: topology, PackedCollection: true, Collection: [3]int{box.x, box.y, box.yaw}}
		work.logistics = b.logistics
		container := work.make(2101, float64(box.x), float64(box.y), 0)
		container.record.Yaw, container.record.Yaw2 = float32(box.yaw*90), float32(box.yaw*90)
		container.layoutFootprint = facts.storage.footprint
		lo, hi := bounds(work.all)
		spec.Envelope = [4]int{int(math.Floor(lo.x)), int(math.Floor(lo.y)), int(math.Ceil(hi.x)), int(math.Ceil(hi.y))}
		for i, pose := range layout.poses[:count] {
			spec.Positions[i] = [3]int{pose.x, pose.y, pose.yaw}
		}
		matched := map[*transportRoute]bool{}
		for i, wire := range wires {
			matched[wire.route] = layout.links[i].reach != 0
		}
		tracks := 0
		fit := machineDirectPacking{collection: spec.Collection, envelope: spec.Envelope}
		for _, group := range machineDirectPackingRailGroups(facts, b.transportRoutes, matched, b.logistics.beltCapacity) {
			if len(work.machineDirectRailChoices(ctx, facts, layout, group, fit)) > 0 {
				tracks++
			}
		}
		area := (math.Ceil(hi.x-lo.x) + 1) * (math.Ceil(hi.y-lo.y) + 1)
		ready = append(ready, ranked{spec, layout, tracks, area})
	}
	const seedsPerPreference = 8
	var specs []MachineDirectSpec
	for _, pref := range []MachineDirectPreference{machineDirectShortLinks, machineDirectSmallBody} {
		slices.SortStableFunc(ready, func(a, c ranked) int {
			if pref == machineDirectShortLinks && a.layout.direct != c.layout.direct {
				return c.layout.direct - a.layout.direct
			}
			if pref == machineDirectShortLinks && a.tracks != c.tracks {
				return c.tracks - a.tracks
			}
			if a.area < c.area {
				return -1
			}
			if a.area > c.area {
				return 1
			}
			if a.tracks != c.tracks {
				return c.tracks - a.tracks
			}
			return c.layout.direct - a.layout.direct
		})
		for i, candidate := range ready[:min(len(ready), seedsPerPreference)] {
			spec := candidate.spec
			spec.Preference, spec.PositionIndex = pref, i
			specs = append(specs, spec)
		}
	}
	return specs
}
