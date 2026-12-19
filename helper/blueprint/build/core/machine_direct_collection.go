package build

// 文件职责：把局部成品端接到真实可取货箱。只接受固体目标，仍按规范边记实际臂能力。

import (
	"context"
	"math"

	"DysonSphereBox/utils/exact"
)

func (route *transportRoute) isMachineCollection() bool {
	return route.machineEnds[0] != nil && route.to == nil && route.boundary != nil && route.boundary.record.ItemID == 2101
}

// makeMachineDirectStore 职责：以同一箱位和局部相位构造交付箱；使用：装配及静态盒试排；边界：端口、带占用和物流另行核验。
func (b *builder) makeMachineDirectStore(count int, center machineDirectPose, storage machineDirectPrototype, packing machineDirectPacking, packed bool) *placed {
	delta := packing.seams[count].point()
	store := b.make(2101, float64(center.x)+delta.x, float64(center.y)+delta.y, 0)
	store.record.Yaw, store.record.Yaw2 = float32(center.yaw*90), float32(center.yaw*90)
	if packed {
		store.layoutFootprint = storage.footprint
	}
	store.record.Parameters = make([]int32, 110)
	return store
}

// checkPackedMachineDirectStore 职责：对已固定的机器和唯一交付箱运行一次完整静态碰撞规则；使用：端口递归前。
// 边界：试排仅追加带和臂，不能移动机器或箱位。多交付口保留逐次验证，实际带占用和臂盒仍逐次检查。
func (b *builder) checkPackedMachineDirectStore(ctx context.Context, req Request, facts machineDirectFacts, packing machineDirectPacking) (bool, error) {
	count := 0
	for _, route := range b.transportRoutes {
		if route.to == nil {
			if route.from == nil || route.edge.FlowKind != "target-output" || bufferFluid(route.edge.ItemID) {
				return false, nil
			}
			count++
		}
	}
	if count != 1 {
		return false, nil
	}
	begin, owner := len(b.all), b.owner
	b.owner = -1
	defer func() { b.all, b.owner = b.all[:begin], owner }()
	x, y, yaw := packing.collection[0], packing.collection[1], packing.collection[2]
	b.makeMachineDirectStore(len(facts.rows), machineDirectPose{x: x, y: y, yaw: yaw, placed: true}, facts.storage, packing, true)
	if err := b.rejectMachineDirectPartial(ctx, req); err != nil {
		return false, err
	}
	records, _, _, err := b.records()
	if err != nil {
		return false, err
	}
	if err := machineDirectPlane(ctx).validateStaticColliders(ctx, records); err != nil {
		return false, err
	}
	return true, nil
}

// placeMachineDirectCollection 搜索同层实体箱和直达空槽，验证失败时回滚局部建筑。
func (b *builder) placeMachineDirectCollection(ctx context.Context, rows []*transportRow, prototypes []machineDirectPrototype, storage machineDirectPrototype, layout *machineDirectLayout, pending []machineDirectTerminal, ports []machineDirectPort, index int, budget *int) bool {
	t := pending[index]
	row, pose := t.row, layout.poses[t.row]
	packing, packed := ctx.Value(machineDirectPackingKey{}).(machineDirectPacking)
	var trial machineDirectTerminalTrial
	for slotIndex, slot := range prototypes[row].slots[pose.yaw] {
		mask := uint16(1) << slotIndex
		dx, dy := int(math.Round(slot.dx)), int(math.Round(slot.dy))
		if layout.used[row]&mask != 0 || absInt(dx)+absInt(dy) != 1 {
			continue
		}
		from := pose.port(slot)
		for distance := 3; distance <= 5; distance++ {
			for _, offset := range []int{0, -1, 1, -2, 2} {
				center := machineDirectPose{x: pose.x + dx*distance - dy*offset, y: pose.y + dy*distance + dx*offset, placed: true}
				if packed {
					if center.x != packing.collection[0] || center.y != packing.collection[1] {
						continue
					}
					center.yaw = packing.collection[2]
				}
				for storageSlot, target := range storage.slots[center.yaw] {
					if target.dx*slot.dx+target.dy*slot.dy > -.92 {
						continue
					}
					to := center.port(target)
					x, y := to.x-from.x, to.y-from.y
					length := math.Hypot(x, y)
					if length < machineDirectMinSlotGap || length > 3.77 || (x*slot.dx+y*slot.dy)/length < .925 {
						continue
					}
					reach := min(3, max(1, int(math.RoundToEven(length-.3))))
					if exact.Cmp(inserterCapacityPerMinute(b.setting.InserterLv, reach), t.route.rate) < 0 {
						continue
					}
					*budget--
					if *budget < 0 || ctx.Err() != nil {
						return false
					}
					begin := len(b.all)
					b.owner = -1
					store := b.makeMachineDirectStore(len(rows), center, storage, packing, packed)
					arm := b.makeMachineDirectArm(rows[row].line.machines[0], store, from, to,
						machineDirectYaw(slot.dx, slot.dy), machineDirectYaw(-target.dx, -target.dy),
						slotIndex, storageSlot, reach, t.route.edge.ItemID)
					if mark, valid := trial.accept(ctx, b, begin, false, !packing.collectionStaticChecked); valid {
						layout.used[row] |= mask
						ports[index] = machineDirectPort{arm: arm, tip: store}
						placed := b.machineDirectPorts(ctx, rows, prototypes, storage, layout, pending, ports, index+1, budget)
						mark.restore()
						if placed {
							return true
						}
						layout.used[row] &^= mask
					}
					b.all = b.all[:begin]
				}
			}
		}
	}
	return false
}
