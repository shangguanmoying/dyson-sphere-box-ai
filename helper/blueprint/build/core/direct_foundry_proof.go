package build

// 文件职责：从最终实物重建纯料流。沿原版货物采样顺序先核供给、后核余量，禁止把工艺或碰撞接近当成物流。

import (
	"context"
	"fmt"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/density"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

type foundryRecipeFlow struct {
	machine, mode, result, output int
	inputs                        map[int]int
}

var directFoundryRecipes = map[int16]foundryRecipeFlow{
	1:   {directFoundryFurnace, 1, directFoundryIron, 360, map[int]int{directFoundryOre: 360}},
	4:   {directFoundryFurnace, 1, directFoundryBrick, 360, map[int]int{directFoundryRock: 360}},
	63:  {directFoundryFurnace, 1, directFoundrySteel, 120, map[int]int{directFoundryIron: 360}},
	112: {directFoundryAssembler, 0, directFoundryOutput, 180, map[int]int{directFoundryBrick: 540, directFoundrySteel: 180}},
}

type foundryTap struct {
	arm, machine, sample int
	output               bool
}

type foundryPhysicalProof struct {
	*packedColliderNetwork
	tower         int
	physicalPorts map[int][]int
	mark          []int
	order         []int
	taps          [][]foundryTap
	input         map[int]map[int]materialRate
	product       map[int]materialRate
	peak          map[int]materialRate
	doseRoutes    map[int][]int
	furnaces      int
	target        materialRate
}

func foundryProofError(format string, args ...any) error {
	return &blueprint.Error{Code: "GEN_E_PORT_UNVERIFIED", Message: "直构炉厂：" + fmt.Sprintf(format, args...)}
}

func proveDirectFoundry(ctx context.Context, records []blueprint.Building, frame *surfaceEncoding, plan quant.Result) (*foundryPhysicalProof, error) {
	g, err := newPackedColliderNetwork(ctx, records, frame)
	if err != nil {
		return nil, err
	}
	if len(plan.Targets) != 1 || plan.Targets[0].ItemID != directFoundryOutput {
		return nil, foundryProofError("缺少闭合地基目标")
	}
	p := &foundryPhysicalProof{packedColliderNetwork: g, tower: -1, physicalPorts: map[int][]int{}, mark: make([]int, len(records)), taps: make([][]foundryTap, len(records)),
		input: map[int]map[int]materialRate{}, product: map[int]materialRate{}, peak: map[int]materialRate{}, doseRoutes: map[int][]int{}, target: targetAmount(plan.Targets[0])}
	counts := map[int16]int{}
	armCount := 0
	for i, r := range records {
		if r.RecipeID > 0 {
			counts[r.RecipeID]++
			arms, e := p.markMachine(i)
			if e != nil {
				return nil, e
			}
			armCount += arms
		} else if r.ItemID == 2104 {
			if p.tower >= 0 {
				return nil, foundryProofError("需要唯一实物塔")
			}
			p.tower = i
		}
	}
	if len(counts) != 4 || counts[1]%4 != 0 || counts[1] != counts[4] || counts[1] != counts[63] ||
		counts[112]+3*counts[1] != plan.MachineCount {
		return nil, foundryProofError("设备或配方计数不匹配")
	}
	for _, production := range plan.Productions {
		if counts[int16(production.RecipeID)] != production.MachineCount {
			return nil, foundryProofError("配方 %d 的实体机数与量化方案不匹配", production.RecipeID)
		}
	}
	p.furnaces = counts[1] / 4
	if p.furnaces < 2 || p.furnaces > 5 {
		return nil, foundryProofError("单件矿轨不能满足分组")
	}
	for _, r := range records {
		if r.ItemID == 2014 {
			armCount--
		}
		switch r.ItemID {
		case 2003, 2014, 2104, 2201, 2313, 2318, 2319:
		default:
			return nil, foundryProofError("存在未纳入纯料证明的设施 %d", r.ItemID)
		}
	}
	if armCount != 0 {
		return nil, foundryProofError("存在未纳入配方的搬运臂")
	}
	if err = p.markPorts(); err != nil {
		return nil, err
	}
	if err = p.propagateColors(ctx); err != nil {
		return nil, err
	}
	if err = p.verifyFractionalIntakes(); err != nil {
		return nil, err
	}
	for _, item := range []int{directFoundryOre, directFoundryRock, directFoundryIron, directFoundrySteel, directFoundryBrick} {
		if err = p.measureItem(item); err != nil {
			return nil, err
		}
	}
	var total materialRate
	for i, items := range p.input {
		if records[i].RecipeID != 112 {
			continue
		}
		steel, brick := items[directFoundrySteel], items[directFoundryBrick]
		if exact.Sign(steel) <= 0 || exact.Cmp(steel, exact.Int(180)) > 0 || !exact.Equal(exact.Mul(exact.Int(3), steel), brick) {
			return nil, foundryProofError("装配 %d 砖钢份额不相容 %s/%s", i, brick, steel)
		}
		p.product[i] = steel
		total = exact.Add(total, steel)
	}
	if len(p.product) != counts[112] || !exact.Equal(total, p.target) {
		return nil, foundryProofError("实物链目标产量 %s/min", total)
	}
	if err = p.measureItem(directFoundryOutput); err != nil {
		return nil, err
	}
	if err = p.proveDose(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *foundryPhysicalProof) seed(belt, item int) error {
	if belt < 0 || belt >= len(p.records) || p.records[belt].ItemID != 2003 || p.mark[belt] != 0 && p.mark[belt] != item {
		return foundryProofError("带 %d 混料或缺失，要求物料 %d", belt, item)
	}
	p.mark[belt] = item
	return nil
}

func (p *foundryPhysicalProof) markMachine(machine int) (int, error) {
	r := p.records[machine]
	f, ok := directFoundryRecipes[r.RecipeID]
	intakeCopies := 1
	if r.RecipeID == 112 && len(p.inputArms[machine]) == 4 {
		intakeCopies = 2
	}
	if !ok || int(r.ItemID) != f.machine || len(r.Parameters) != 1 || int(r.Parameters[0]) != f.mode ||
		len(p.inputArms[machine]) != len(f.inputs)*intakeCopies || len(p.outputArms[machine]) != 1 {
		return 0, foundryProofError("设备 %d 配方、模式或槽数不符", machine)
	}
	used := map[int8]bool{}
	items := map[int]int{}
	for _, i := range append(slices.Clone(p.inputArms[machine]), p.outputArms[machine][0]) {
		a := p.records[i]
		output := int(a.InputObjIdx) == machine
		item, belt, offset, slot := int(a.FilterID), int(a.InputObjIdx), int(a.InputOffset), a.OutputToSlot
		rate := f.inputs[item]
		if output {
			belt, offset, slot = int(a.OutputObjIdx), int(a.OutputOffset), a.InputFromSlot
			if item != f.result {
				return 0, foundryProofError("出料臂 %d 过滤错料", i)
			}
			rate = f.output
		}
		if used[slot] || (!output && items[item] >= intakeCopies) || a.ItemID != 2014 || rate <= 0 ||
			exact.Cmp(exact.Int(int64(rate)), inserterCapacityPerMinute(4, int(a.Parameters[0]))) > 0 {
			return 0, foundryProofError("实际臂 %d 槽位、过滤或跨度能力不符", i)
		}
		used[slot] = true
		items[item]++
		if err := p.seed(belt, item); err != nil {
			return 0, err
		}
		var sample density.CargoSample
		var err error
		if output {
			sample, err = p.sampler.ResolveAt(int32(belt), offset)
		} else {
			var window [5]density.CargoSample
			window, err = p.sampler.PickupWindowAt(int32(belt), offset)
			sample = window[0]
		}
		if err != nil {
			return 0, foundryProofError("臂 %d 的实际货物窗口 %v", i, err)
		}
		if err = p.seed(int(sample.NodeIndex), item); err != nil {
			return 0, err
		}
		p.taps[sample.NodeIndex] = append(p.taps[sample.NodeIndex], foundryTap{i, machine, sample.SampleIndex, output})
	}
	return len(p.inputArms[machine]) + 1, nil
}

// verifyFractionalIntakes 要求补量机分别取两条石材轨和两条钢轨的实际尾料。
func (p *foundryPhysicalProof) verifyFractionalIntakes() error {
	count := 0
	for i, r := range p.records {
		if r.RecipeID != 112 || len(p.inputArms[i]) != 4 {
			continue
		}
		count++
		roots := map[int]bool{}
		for _, arm := range p.inputArms[i] {
			root := int(p.records[arm].InputObjIdx)
			for len(p.previous[root]) == 1 {
				root = p.previous[root][0]
			}
			if len(p.previous[root]) != 0 || roots[root] {
				return foundryProofError("补量机 %d 的取料未保持四条独立尾轨", i)
			}
			roots[root] = true
		}
	}
	if count != 2 {
		return foundryProofError("需要两个实际补量装配机")
	}
	return nil
}

func (p *foundryPhysicalProof) markPorts() error {
	if p.tower < 0 {
		return foundryProofError("缺少真实星际塔")
	}
	tower := p.records[p.tower]
	if len(tower.Parameters) != 2048 || tower.Parameters[328] != 1 {
		return foundryProofError("要求固定单件塔设置")
	}
	slots := map[int]bool{}
	for _, id := range p.ports[p.tower] {
		r := p.records[id]
		input := int(r.OutputObjIdx) == p.tower
		slot := int(r.InputFromSlot)
		if input {
			slot = int(r.OutputToSlot)
		}
		if slots[slot] || slot < 0 || slot >= 12 || len(r.Parameters) == 0 {
			return foundryProofError("塔口 %d 方向、槽或标记不符", id)
		}
		slots[slot] = true
		base := 192 + 4*slot
		item := int(r.Parameters[0])
		if input {
			if tower.Parameters[base] != 2 || item != directFoundryOutput || len(p.previous[id]) != 1 {
				return foundryProofError("成品入口 %d 未接单件成品", slot)
			}
		} else {
			stock := int(tower.Parameters[base+1]) - 1
			if tower.Parameters[base] != 1 || stock < 0 || stock >= 5 || tower.Parameters[6*stock] != int32(item) ||
				tower.Parameters[6*stock+1] != 2 || len(p.previous[id]) != 0 ||
				(item != directFoundryOre && item != directFoundryRock && item != directFoundrySpray) {
				return foundryProofError("外供口 %d 库存或方向不符", slot)
			}
		}
		if err := p.seed(id, item); err != nil {
			return err
		}
		p.physicalPorts[item] = append(p.physicalPorts[item], id)
	}
	if len(p.physicalPorts[directFoundryOre]) != 4 || len(p.physicalPorts[directFoundryRock]) != 4 ||
		len(p.physicalPorts[directFoundrySpray]) != 2 || len(p.physicalPorts[directFoundryOutput]) != 2 {
		return foundryProofError("实体塔口数量不足或重复")
	}
	return nil
}

func (p *foundryPhysicalProof) propagateColors(ctx context.Context) error {
	var queue []int
	for i, item := range p.mark {
		if item != 0 {
			queue = append(queue, i)
		}
	}
	for i := 0; i < len(queue); i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		at := queue[i]
		next := int(p.records[at].OutputObjIdx)
		adj := p.previous[at]
		if next >= 0 && p.records[next].ItemID == 2003 {
			adj = append(slices.Clone(adj), next)
		}
		for _, n := range adj {
			if p.mark[n] == 0 {
				queue = append(queue, n)
			}
			if err := p.seed(n, p.mark[at]); err != nil {
				return err
			}
		}
	}
	degree := make([]int, len(p.records))
	count := 0
	for i, r := range p.records {
		if r.ItemID != 2003 {
			continue
		}
		count++
		if p.mark[i] == 0 || len(p.previous[i]) > 2 {
			return foundryProofError("带 %d 没有独占物料或出现未知合流", i)
		}
		if _, err := p.sampler.PathIdentity(int32(i)); err != nil {
			return foundryProofError("带 %d 的原版货路角色 %v", i, err)
		}
		degree[i] = len(p.previous[i])
		if degree[i] == 0 {
			p.order = append(p.order, i)
		}
	}
	for i := 0; i < len(p.order); i++ {
		n := int(p.records[p.order[i]].OutputObjIdx)
		if n < 0 || p.records[n].ItemID != 2003 {
			continue
		}
		degree[n]--
		if degree[n] == 0 {
			p.order = append(p.order, n)
		}
	}
	if len(p.order) != count {
		return foundryProofError("纯料带存在回环")
	}
	return nil
}

func (p *foundryPhysicalProof) measureItem(item int) error {
	pending := make([]materialRate, len(p.records))
	if item == directFoundryOre || item == directFoundryRock {
		for _, i := range p.physicalPorts[item] {
			pending[i] = exact.Int(int64(p.furnaces * 360))
		}
	}
	for _, i := range p.order {
		if p.mark[i] != item {
			continue
		}
		rate := pending[i]
		peak := rate
		slices.SortFunc(p.taps[i], func(a, b foundryTap) int { return a.sample - b.sample })
		for j, tap := range p.taps[i] {
			if j > 0 && tap.sample == p.taps[i][j-1].sample {
				return foundryProofError("带 %d 多根臂使用同一货点", i)
			}
			f := directFoundryRecipes[p.records[tap.machine].RecipeID]
			if tap.output {
				produced := exact.Int(int64(f.output))
				if item == directFoundryOutput {
					produced = p.product[tap.machine]
				}
				rate = exact.Add(rate, produced)
				peak = exact.Max(peak, rate)
				continue
			}
			want := exact.Int(int64(f.inputs[item]))
			found := exact.Min(want, rate)
			if f.machine != directFoundryAssembler && exact.Cmp(found, want) < 0 {
				return foundryProofError("炉 %d 缺实物料 %d %s/min", tap.machine, item, exact.Sub(want, found))
			}
			if p.input[tap.machine] == nil {
				p.input[tap.machine] = map[int]materialRate{}
			}
			p.input[tap.machine][item] = exact.Add(p.input[tap.machine][item], found)
			rate = exact.Sub(rate, found)
		}
		p.peak[i] = peak
		if exact.Cmp(peak, exact.Int(1800)) > 0 {
			return foundryProofError("带 %d 的物料 %d 单件超限 %s/min", i, item, peak)
		}
		next := int(p.records[i].OutputObjIdx)
		switch {
		case next >= 0 && p.records[next].ItemID == 2003:
			pending[next] = exact.Add(pending[next], rate)
		case next >= 0 && next == p.tower && item == directFoundryOutput:
			if !exact.Equal(rate, exact.MustQuo(p.target, exact.Int(2))) {
				return foundryProofError("成品塔口 %d 仅 %s/min", i, rate)
			}
			p.ratings[i] = packedColliderBelt{item, 1, rate}
		default:
			if exact.IsPositive(exact.Abs(rate)) {
				return foundryProofError("带 %d 末端留下 %s/min 未送达物料 %d", i, rate, item)
			}
		}
	}
	return nil
}

func (p *foundryPhysicalProof) path(start int) []int {
	var result []int
	for i := start; i >= 0 && p.records[i].ItemID == 2003; i = int(p.records[i].OutputObjIdx) {
		result = append(result, i)
	}
	return result
}

func (p *foundryPhysicalProof) proveDose() error {
	if len(p.coaters) != 12 {
		return foundryProofError("需要十二个实物喷剂宿主")
	}
	seen := map[int]bool{}
	for _, head := range p.physicalPorts[directFoundrySpray] {
		path := p.path(head)
		for _, belt := range path {
			if seen[belt] || len(p.previous[belt]) > 1 || len(p.taps[belt]) != 0 {
				return foundryProofError("供剂必须逐口纯料贯穿")
			}
			seen[belt] = true
		}
	}
	for _, root := range p.order {
		item := p.mark[root]
		if len(p.previous[root]) != 0 || (item != directFoundryOre && item != directFoundryIron && item != directFoundryRock) {
			continue
		}
		path := p.path(root)
		host, coater := -1, -1
		for _, belt := range path {
			if id, ok := p.coaters[belt]; ok {
				if host >= 0 {
					return foundryProofError("一根矿或铁带重复喷涂")
				}
				host, coater = belt, id
			}
		}
		if host < 0 {
			return foundryProofError("物料 %d 缺实物喷涂", item)
		}
		after := false
		for _, belt := range path {
			after = after || belt == host
			for _, tap := range p.taps[belt] {
				if tap.output {
					if after {
						return foundryProofError("铁炉在喷涂后放入未喷铁块")
					}
					continue
				}
				if err := p.coatedPickup(host, p.records[tap.arm]); err != nil {
					return err
				}
			}
		}
		matches := 0
		for _, head := range p.physicalPorts[directFoundrySpray] {
			dose := p.path(head)
			if end, err := p.doseThrough(dose, coater, exact.Int(int64(6*p.furnaces))); err == nil {
				p.doseRoutes[host] = append(slices.Clone(dose[:end+1]), coater)
				matches++
			}
		}
		if matches != 1 {
			return foundryProofError("喷涂机 %d 缺独占的塔供剂轨", coater)
		}
	}
	if len(p.doseRoutes) != len(p.coaters) {
		return foundryProofError("存在未证明的喷涂机")
	}
	for _, head := range p.physicalPorts[directFoundrySpray] {
		if !exact.Equal(p.ratings[head].items, exact.Int(int64(36*p.furnaces))) {
			return foundryProofError("供剂负载未覆盖半厂的实际宿主")
		}
		for _, belt := range p.path(head) {
			p.peak[belt] = p.ratings[belt].items
		}
	}
	return nil
}
