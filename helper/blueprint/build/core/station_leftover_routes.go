package build

// 文件职责：在预留塔口与本组原料入口侧之间装配真实有向回收带。
// 使用：副产物组内事务；边界：固定所选带等级、有限三维寻路与完整占位检查，不穿其它塔或占用普通物料端口。

import (
	"context"
	"fmt"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/utils/exact"
)

// addStationLeftover 职责：从真实供货库存槽建立筛选出带并导到独立开放端；使用：逐规范剩余份额；边界：不更改本来供货角色，不减少内部份额或假造另一个生产节点。
func (b *builder) addStationLeftover(ctx context.Context, use stationLeftoverUse, rawHead *placed, rawItemMatched bool, slot int, targets []vector, blockBegin int, future map[vector]bool) error {
	link := b.stationLinks[use.linkIndex]
	tower := link.tower
	route := stationLeftoverReturn{edge: use.edge, rate: use.rate, tower: tower, sourceBelt: link.belt, rawHead: rawHead, rawItemMatched: rawItemMatched, slot: slot}
	if tower == nil || len(tower.record.Parameters) != 2048 || slot < 0 || slot >= 12 || !exact.IsPositive(use.rate) || exact.Cmp(use.rate, b.logistics.beltCapacity) > 0 {
		return stationLeftoverFailure(route, "塔、物理端口或所选单带容量无效")
	}
	for _, other := range b.stationLinks {
		if other.tower == tower && other.slot == slot {
			return stationLeftoverFailure(route, "预留出带口已被普通物料路线占用")
		}
	}
	for _, other := range b.stationLeftovers {
		if other.tower == tower && other.slot == slot {
			return stationLeftoverFailure(route, "真实副产物出带口被重复占用")
		}
	}
	for itemSlot := 0; itemSlot < 5; itemSlot++ {
		if tower.record.Parameters[itemSlot*6] == int32(link.item) && tower.record.Parameters[itemSlot*6+1] == 1 {
			route.itemSlot = itemSlot + 1
			break
		}
	}
	if route.itemSlot == 0 {
		return stationLeftoverFailure(route, "源塔没有保留同物品的真实供货库存槽")
	}
	prefix := stationInner(tower.a, slot)
	if b.denseSpatial {
		prefix = denseStationInner(tower.a, slot)
	}
	for i, j := 0, len(prefix)-1; i < j; i, j = i+1, j-1 {
		prefix[i], prefix[j] = prefix[j], prefix[i]
	}
	outer := slotOffset(slot)[0]
	outer.x, outer.y = outer.x+tower.a.x, outer.y+tower.a.y
	if b.denseSpatial {
		outer = denseStationOuter(tower.a, slot)
	}
	prefix = append(prefix, outer)
	existing := b.all[blockBegin:]
	withoutTower := make([]*placed, 0, len(existing)-1)
	for _, p := range existing {
		if p != tower {
			withoutTower = append(withoutTower, p)
		}
	}
	if err := b.validateFlyPathCandidate(prefix, tower, nil, withoutTower); err != nil {
		return stationLeftoverFailure(route, fmt.Sprintf("塔口 %d 固定接驳：%v", slot, err))
	}
	points, err := b.stationLeftoverPath(ctx, outer, targets, existing, future, b.stationLeftoverApproach(slot))
	if err != nil {
		return stationLeftoverFailure(route, fmt.Sprintf("塔口 %d 外部接驳：%v", slot, err))
	}
	points = append(prefix, points[1:]...)
	route.path = b.byPath(points)
	first, last := route.path[0], route.path[len(route.path)-1]
	first.input, first.record.InputFromSlot = tower, int8(slot)
	first.record.Parameters = []int32{int32(link.item), beltRateLabel(use.rate)}
	last.record.Parameters = []int32{int32(link.item), beltRateLabel(use.rate)}
	base := 192 + slot*4
	tower.record.Parameters[base], tower.record.Parameters[base+1] = 1, int32(route.itemSlot)
	route.offset = vector{last.a.x - rawHead.a.x, last.a.y - rawHead.a.y, last.a.z - rawHead.a.z}
	b.stationLeftovers = append(b.stationLeftovers, route)
	return nil
}

// stationLeftoverApproach 职责：按短塔口真实朝向返回回收带出塔的第一步；使用：普通塔预留和回收寻路共用；边界：旧阶梯塔口沿用其不同的接线偏移。
func (b *builder) stationLeftoverApproach(slot int) vector {
	if b.denseSpatial && b.policy != nil && b.policy.density == densityStandard && slot >= 3 && slot < 6 {
		return vector{x: -1}
	}
	return stationApproach(slot)
}

// stationLeftoverPath 职责：为塔口外侧到原料接入侧建立有界三维路径；使用：塔内微调路径已独立验证后；边界：组外建筑不在当前局部坐标中，禁止误当障碍或创建跨组连接。
func (b *builder) stationLeftoverPath(ctx context.Context, start vector, targets []vector, existing []*placed, future map[vector]bool, approach vector) ([]vector, error) {
	if len(targets) == 0 {
		return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "副产物塔回收带没有独立地面出口"}
	}
	env, err := b.stationLeftoverEnvironment(ctx, existing, targets[0])
	if err != nil {
		return nil, err
	}
	for point := range future {
		if point == beltCell(start) || point == beltCell(vector{start.x + approach.x, start.y + approach.y, 0}) {
			continue
		}
		for z := 0.; z <= transportMaxHeight; z++ {
			env.blocked[vector{point.x, point.y, z}] = true
		}
	}
	// 寻路器允许复用显式接驳端点；开放余料口必须是新实体，先检查真实带节点再试路。
	const maxAttempts = 12
	attempts := 0
	for _, end := range targets {
		if ctx.Err() != nil {
			return nil, &blueprint.Error{Code: "GEN_E_TIMEOUT", Message: "副产物塔回收带寻路已取消"}
		}
		if env.blocked[beltCell(end)] || env.densePorts != nil && !env.densePorts.nodeClear(end, nil) {
			continue
		}
		if attempts >= maxAttempts {
			break
		}
		attempts++
		points, expanded := env.findTransportPath(ctx, start, end, nil, nil, false)
		if ctx.Err() != nil {
			return nil, &blueprint.Error{Code: "GEN_E_TIMEOUT", Message: "副产物塔回收带寻路已取消"}
		}
		if len(points) < 2 || len(points) > 4096 {
			err = &blueprint.Error{Code: "GEN_E_LAYOUT", Message: fmt.Sprintf("副产物塔回收带从%+v到%+v没有预算内的真实通路（展开%d）", start, end, expanded)}
			continue
		}
		err = b.validateFlyPathCandidate(points, &placed{owner: b.owner}, nil, existing)
		if err == nil {
			return points, nil
		}
	}
	if err == nil {
		err = &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "副产物塔回收带的候选出口均已占用"}
	}
	return nil, err
}

// stationLeftoverEnvironment 按塔组实际排布建立回收带的占位索引。密铺短塔口按米制建造盒和已接通的带段检查每一步。
func (b *builder) stationLeftoverEnvironment(ctx context.Context, existing []*placed, end vector) (*transportEnvironment, error) {
	if !b.denseSpatial {
		return newLocalTransportEnvironment(ctx, existing, &end)
	}
	local := builder{all: existing, policy: b.policy, polarFrame: b.polarFrame}
	index, err := local.newDenseRoutePortIndex(ctx)
	if err != nil {
		return nil, err
	}
	index.strictBelts = true
	env := localTransportEnvironment(existing, &end, map[vector]bool{})
	env.densePorts = index
	for _, p := range existing {
		if surfaceIsBelt(p.record.ItemID) {
			index.blockNode(env.blocked, p.a)
			index.addBeltSpan(p)
			// 接驳预提交也会检查没有带类输出的开放末端和断点，寻路必须避开同一真实净距。
			if (b.policy == nil || b.policy.density == densityStandard) && (p.output == nil || !surfaceIsBelt(p.output.record.ItemID)) {
				env.reserveTransportSpan(p.a, p.a, p)
			}
		}
	}
	return env, nil
}
