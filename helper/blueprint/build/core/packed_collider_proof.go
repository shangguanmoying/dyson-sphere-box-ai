package build

// 文件职责：从真实带图证明每台机器取放、供剂消耗、现场铁块及实际成品回塔。

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/utils/exact"
)

func (g *packedColliderNetwork) materialInputs(path []int, item, machineID, recipeID, count, reach int, each materialRate, dosePath []int, doseEnd *int) ([]int, error) {
	var arms []int
	machines := map[int32]bool{}
	coater, host, lastTap := -1, -1, -1
	left := exact.Mul(each, exact.Int(int64(count)))
	for _, belt := range path {
		load := g.ratings[belt]
		if len(g.inputArms[belt]) != 0 {
			return nil, packedColliderError("原料带混入额外供料臂")
		}
		if id, ok := g.coaters[belt]; ok {
			if coater >= 0 || g.claimed[id] {
				return nil, packedColliderError("原料喷涂机重复")
			}
			coater, host = id, belt
			g.claimed[id] = true
		}
		load.items = left
		g.ratings[belt] = load
		for _, i := range g.outputArms[belt] {
			arm := g.records[i]
			m := g.records[arm.OutputObjIdx]
			if g.claimed[i] || m.ItemID != int16(machineID) || m.RecipeID != int16(recipeID) || len(m.Parameters) != 1 || m.Parameters[0] != 1 ||
				machines[m.Index] || (arm.FilterID != 0 && arm.FilterID != int16(item)) ||
				(reach != 0 && (arm.Parameters[0] != int32(reach) || (arm.InputOffset != 0 && (load.packetSize != 4 || !g.matchesColliderTransferPickup(arm))))) || exact.Cmp(each, inserterCapacityPerMinute(4, int(arm.Parameters[0]))) > 0 {
				return nil, packedColliderError("机器输入物料、单臂速度或实际槽不符")
			}
			if err := g.coatedPickup(host, arm); err != nil {
				return nil, err
			}
			left = exact.Sub(left, each)
			lastTap = belt
			g.claimed[i] = true
			machines[m.Index] = true
			arms = append(arms, i)
		}
	}
	if len(machines) != count || exact.IsPositive(exact.Abs(left)) || coater < 0 {
		return nil, packedColliderError("原料未按满负荷抵达全部机器")
	}
	if item == packedHeavy && lastTap != path[len(path)-1] {
		return nil, packedColliderError("重氢封尾有未经验证的空段")
	}
	end, err := g.doseThrough(dosePath, coater, exact.MustQuo(exact.Mul(each, exact.Int(int64(count))), exact.Int(60)))
	if err != nil {
		return nil, err
	}
	*doseEnd = max(*doseEnd, end)
	return append(append(slices.Clone(path), coater), arms...), nil
}

func (g *packedColliderNetwork) coatedPickup(host int, arm blueprint.Building) error {
	if host < 0 {
		return packedColliderError("机器在喷涂前取料")
	}
	spray, err := g.sampler.ResolveAt(int32(host), 0)
	if err != nil {
		return err
	}
	taps, err := g.sampler.PickupWindowAt(arm.InputObjIdx, int(arm.InputOffset))
	if err != nil {
		return err
	}
	distance, err := g.sampler.ForwardSampleDistance(spray, taps[0])
	if err != nil || distance < 2 {
		return packedColliderError("五样本取料窗口未完全位于喷涂后")
	}
	return nil
}

func (g *packedColliderNetwork) productReturns(unit *packedColliderUnitProof, rs []int, terminal int) error {
	for _, id := range rs {
		m := g.records[g.records[id].OutputObjIdx]
		if g.claimed[int(m.Index)] || len(g.inputArms[m.Index]) != 3 || len(g.outputArms[m.Index]) != 1 {
			return packedColliderError("对撞机必须具有独立三入一出")
		}
		g.claimed[int(m.Index)] = true
		arms := g.inputArms[m.Index]
		slots := map[int8]bool{}
		for _, i := range arms {
			if !g.claimed[i] || slots[g.records[i].OutputToSlot] {
				return packedColliderError("对撞机入槽未证明或重复")
			}
			slots[g.records[i].OutputToSlot] = true
		}
		arm := g.outputArms[m.Index][0]
		a := g.records[arm]
		if g.claimed[arm] || a.FilterID != packedProduct || slots[a.InputFromSlot] ||
			exact.Cmp(exact.Int(15), inserterCapacityPerMinute(4, int(a.Parameters[0]))) > 0 {
			return packedColliderError("成品取出槽、过滤或能力不符")
		}
		g.claimed[arm] = true
		unit.paths[packedProduct] = append(unit.paths[packedProduct], int(m.Index), arm)
		reached := false
		for next, steps := int(a.OutputObjIdx), 0; next >= 0 && steps < len(g.records); steps++ {
			load := g.ratings[next]
			if g.records[next].ItemID != 2003 || (load.item != 0 && load.item != packedProduct) {
				return packedColliderError("成品回塔混入其它物料")
			}
			if !g.claimed[next] {
				unit.paths[packedProduct] = append(unit.paths[packedProduct], next)
			}
			g.claimed[next] = true
			g.ratings[next] = packedColliderBelt{packedProduct, 1, exact.Add(load.items, exact.Int(15))}
			if next == terminal {
				reached = true
				break
			}
			next = int(g.records[next].OutputObjIdx)
		}
		if !reached {
			return packedColliderError("实际成品轨未进入指定回塔口")
		}
	}
	return nil
}

// unit 按一个真实塔完成所有流量, 普通带保持单件，只有指定集装头后的重氢带可使用双件。
func (g *packedColliderNetwork) unit(tower int) (packedColliderUnitProof, error) {
	u := packedColliderUnitProof{tower: tower, paths: map[int][]int{}, ports: map[int][]int{}}
	station := g.records[tower]
	count, portCount := packedCollidersPerUnit, len(g.ports[tower])
	if portCount == 8 {
		count = sharedColliderCount
	}
	u.colliderCount = count
	if station.ItemID != 2104 || len(station.Parameters) != 2048 || station.Parameters[328] != 1 || (portCount != 6 && portCount != 8) {
		return u, packedColliderError("需要一座五库存、六个实体端口、固定单件的星际塔")
	}
	stock := map[int]bool{}
	for i := range 5 {
		item := int(station.Parameters[6*i])
		if item == 0 || stock[item] || item == packedIron {
			return u, packedColliderError("塔库存重复、空缺或将本地铁引入远程物流")
		}
		stock[item] = true
	}
	slots := map[int8]bool{}
	for _, belt := range g.ports[tower] {
		r := g.records[belt]
		input := r.OutputObjIdx == int32(tower)
		slot := r.InputFromSlot
		if input {
			slot = r.OutputToSlot
		}
		if slot < 0 || slot >= 12 || slots[slot] {
			return u, packedColliderError("塔方向槽无效或重复")
		}
		slots[slot] = true
		base := 192 + 4*int(slot)
		if input {
			if station.Parameters[base] != 2 || station.Parameters[base+1] != 0 || len(r.Parameters) == 0 || r.Parameters[0] != packedProduct || !stock[packedProduct] {
				return u, packedColliderError("产物回塔口库存、过滤或方向不符")
			}
			u.ports[packedProduct] = append(u.ports[packedProduct], belt)
			continue
		}
		position := int(station.Parameters[base+1])
		if station.Parameters[base] != 1 || position < 1 || position > 5 {
			return u, packedColliderError("塔口缺少实际库存选择")
		}
		item := int(station.Parameters[6*(position-1)])
		if len(r.Parameters) == 0 || int(r.Parameters[0]) != item || station.Parameters[6*(position-1)+1] != 2 {
			return u, packedColliderError("供给塔口带标记、库存物料或物流角色不符")
		}
		u.ports[item] = append(u.ports[item], belt)
	}
	g.claimed[tower] = true
	for _, item := range []int{packedOre, packedContainer, packedDose, packedProduct} {
		if len(u.ports[item]) != 1 {
			return u, packedColliderError("低流量物料缺少独占塔口")
		}
	}
	var trunk []int
	var err error
	if count == sharedColliderCount {
		trunk, err = g.heavyFourTrunk(&u, u.ports[packedHeavy])
	} else {
		trunk, err = g.heavyTrunk(&u, u.ports[packedHeavy])
	}
	if err != nil {
		return u, err
	}
	ordinary := map[int][]int{}
	for _, item := range []int{packedOre, packedContainer, packedDose} {
		path, end, err := g.chain(u.ports[item][0], item, 1, exact.Zero())
		if err != nil {
			return u, err
		}
		if end >= 0 || len(path) == 0 {
			return u, packedColliderError("低流量原料带必须有独立末端")
		}
		ordinary[item] = path
	}
	for _, belt := range ordinary[packedDose] {
		if len(g.inputArms[belt])+len(g.outputArms[belt]) != 0 {
			return u, packedColliderError("供剂带含未知装卸臂")
		}
	}
	furnaces := count / packedCollidersPerPort
	furnaceDoseEnd, colliderDoseEnd := -1, -1
	ore, err := g.materialInputs(ordinary[packedOre], packedOre, 2319, 1, furnaces, 0, exact.Int(360), ordinary[packedDose], &furnaceDoseEnd)
	if err != nil {
		return u, err
	}
	u.paths[packedOre] = ore
	containers, err := g.materialInputs(ordinary[packedContainer], packedContainer, 2310, 104, count, 0, exact.Int(30), ordinary[packedDose], &colliderDoseEnd)
	if err != nil {
		return u, err
	}
	u.paths[packedContainer] = containers
	for _, arm := range ore[len(ordinary[packedOre])+1:] {
		u.paths[packedOre] = append(u.paths[packedOre], int(g.records[arm].OutputObjIdx))
	}
	heavy, err := g.materialInputs(trunk, packedHeavy, 2310, 104, count, 2, exact.Int(150), ordinary[packedDose], &colliderDoseEnd)
	if err != nil {
		return u, err
	}
	u.paths[packedHeavy] = heavy
	// Find actual furnace arms and a common iron root, then prove concentrated
	// input before each tap. No warehouse or machine process is a belt hop.
	sources := map[int]materialRate{}
	root := -1
	for _, id := range ore[len(ordinary[packedOre])+1:] {
		machine := g.records[g.records[id].OutputObjIdx]
		if g.claimed[int(machine.Index)] || len(g.inputArms[machine.Index]) != 1 || len(g.outputArms[machine.Index]) != 1 {
			return u, packedColliderError("熔炉必须具备实际独立进出臂")
		}
		g.claimed[int(machine.Index)] = true
		arm := g.outputArms[machine.Index][0]
		a := g.records[arm]
		if g.claimed[arm] || (a.FilterID != 0 && a.FilterID != packedIron) || a.InputFromSlot == g.records[id].OutputToSlot ||
			exact.Cmp(exact.Int(360), inserterCapacityPerMinute(4, int(a.Parameters[0]))) > 0 {
			return u, packedColliderError("熔炉实际出铁臂或额定能力不足")
		}
		g.claimed[arm] = true
		u.internal = append(u.internal, int(machine.Index), arm)
		ix := int(a.OutputObjIdx)
		sources[ix] = exact.Add(sources[ix], exact.Int(360))
		for step := 0; len(g.previous[ix]) == 1; step++ {
			if step >= len(g.records) {
				return u, packedColliderError("铁轨有环")
			}
			ix = g.previous[ix][0]
		}
		if (root >= 0 && ix != root) || g.records[ix].InputObjIdx >= 0 {
			return u, packedColliderError("出铁轨断裂或接入外部供应")
		}
		root = ix
	}
	iron, end, err := g.chain(root, packedIron, 1, exact.Zero())
	if err != nil {
		return u, err
	}
	if end >= 0 || len(iron) == 0 {
		return u, packedColliderError("铁轨缺少纯料终点")
	}
	var ironArms []int
	var ironCoater int = -1
	remaining := exact.Zero()
	for _, belt := range iron {
		remaining = exact.Add(remaining, sources[belt])
		if len(g.inputArms[belt]) > 0 && !exact.Equal(sources[belt], exact.Mul(exact.Int(360), exact.Int(int64(len(g.inputArms[belt]))))) {
			return u, packedColliderError("铁轨混入其它物料注入")
		}
		g.ratings[belt] = packedColliderBelt{packedIron, 1, remaining}
		if id, ok := g.coaters[belt]; ok {
			if ironCoater >= 0 || g.claimed[id] {
				return u, packedColliderError("铁轨喷涂重复")
			}
			ironCoater = belt
		}
		for _, arm := range g.outputArms[belt] {
			remaining = exact.Sub(remaining, exact.Int(30))
			if exact.Sign(remaining) < 0 || g.claimed[arm] || (g.records[arm].FilterID != 0 && g.records[arm].FilterID != packedIron) ||
				g.records[g.records[arm].OutputObjIdx].ItemID != 2310 {
				return u, packedColliderError("铁轨分配不足或有不明消费者")
			}
			if err = g.coatedPickup(ironCoater, g.records[arm]); err != nil {
				return u, err
			}
			g.claimed[arm] = true
			ironArms = append(ironArms, arm)
		}
	}
	if len(ironArms) != count || exact.Sign(remaining) != 0 || ironCoater < 0 {
		return u, packedColliderError("本地铁出入未闭合")
	}
	c := g.coaters[ironCoater]
	g.claimed[c] = true
	doseEnd, err := g.doseThrough(ordinary[packedDose], c, exact.Frac(int64(count*30), 60))
	if err != nil {
		return u, err
	}
	colliderDoseEnd = max(colliderDoseEnd, doseEnd)
	u.internal = append(append(u.internal, iron...), c)
	u.internal = append(u.internal, ironArms...)
	taps := func(arms []int) map[int32]bool {
		result := make(map[int32]bool, len(arms))
		for _, arm := range arms {
			result[g.records[arm].OutputObjIdx] = true
		}
		return result
	}
	heavyArms := heavy[len(heavy)-count:]
	if !maps.Equal(taps(heavyArms), taps(containers[len(containers)-count:])) || !maps.Equal(taps(heavyArms), taps(ironArms)) {
		return u, packedColliderError("三种实际纯料必须服务同一个闭合机器组")
	}
	if err = g.productReturns(&u, heavyArms, u.ports[packedProduct][0]); err != nil {
		return u, err
	}
	u.doseFurnace = append(slices.Clone(ordinary[packedDose][:furnaceDoseEnd+1]), ore[len(ordinary[packedOre])])
	u.doseCollider = append(slices.Clone(ordinary[packedDose][:colliderDoseEnd+1]), containers[len(ordinary[packedContainer])], heavy[len(trunk)], c)
	return u, nil
}

func provePackedColliderNetwork(ctx context.Context, rs []blueprint.Building, frame *surfaceEncoding) ([]packedColliderUnitProof, map[int]packedColliderBelt, error) {
	g, err := newPackedColliderNetwork(ctx, rs, frame)
	if err != nil {
		return nil, nil, err
	}
	var units []packedColliderUnitProof
	for i, r := range rs {
		if !surfaceIsStation(r.ItemID) {
			continue
		}
		if err = ctx.Err(); err != nil {
			return nil, nil, err
		}
		u, err := g.unit(i)
		if err != nil {
			return nil, nil, fmt.Errorf("塔 %d：%w", i, err)
		}
		units = append(units, u)
	}
	if len(units) == 0 {
		return nil, nil, packedColliderError("缺少已接线单元")
	}
	for i, r := range rs {
		if !g.claimed[i] && !surfaceIsPowerNode(r.ItemID) {
			return nil, nil, packedColliderError(fmt.Sprintf("实体 %d 未纳入独立物料与端点证据", i))
		}
	}
	for i, load := range g.ratings {
		if exact.Sign(load.items) < 0 || exact.Cmp(exact.MustQuo(load.items, exact.Int(int64(load.packetSize))), exact.Int(1800)) > 0 {
			return nil, nil, packedColliderError(fmt.Sprintf("带 %d 的实体货包超限", i))
		}
	}
	return units, g.ratings, nil
}
