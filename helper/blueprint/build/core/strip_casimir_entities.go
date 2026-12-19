package build

// 文件职责：读取实际原型、装配口和原版货物取放窗，建立材料图的种子与设备端点。

import (
	"context"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
	"DysonSphereBox/helper/blueprint/density"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

func (p *stripCasimirProof) readEntities(ctx context.Context) error {
	if err := validateStationPorts(ctx, p.records, 0); err != nil {
		return err
	}
	if err := validatePastedConnections(ctx, p.records); err != nil {
		return err
	}
	if err := p.frame.validateBeltDistancesContext(ctx, p.records); err != nil {
		return err
	}
	spans := make(map[int32]int32)
	if _, err := p.frame.measureSurfaceInserterBoxes(ctx, p.records, spans, true); err != nil {
		return err
	}
	counts := make([]int, len(p.stages))
	for i, r := range p.records {
		if err := ctx.Err(); err != nil {
			return err
		}
		p.owner[i] = -1
		switch {
		case surfaceIsStation(r.ItemID):
			if err := p.readTower(i); err != nil {
				return err
			}
		case r.ItemID == 2020:
			if err := p.readGate(i); err != nil {
				return err
			}
		case surfaceIsBelt(r.ItemID), r.ItemID == 2014, r.ItemID == 2313, surfaceIsPowerNode(r.ItemID), r.ItemID == 2030:
			// 传送带、白爪及喷涂宿主由基础索引读取；供电与监测器继续走公共规则。
			if r.RecipeID != 0 || r.ItemID != 2003 && r.ItemID != 2014 && (r.InputObjIdx >= 0 || r.OutputObjIdx >= 0) {
				return stripCasimirError("实体 %d 不应充当额外生产或运输端点", i)
			}
			if r.ItemID == 2003 {
				if err := p.readBelt(i); err != nil {
					return err
				}
			}
		default:
			owner := slices.IndexFunc(p.stages, func(s stripProofProduction) bool {
				return int(r.ItemID) == s.info.MachineID && int(r.RecipeID) == s.info.RecipeID
			})
			if owner < 0 || len(r.Parameters) != 1 || r.Parameters[0] != int32(p.stages[owner].info.ProductionMode) ||
				r.InputObjIdx >= 0 || r.OutputObjIdx >= 0 {
				return stripCasimirError("实体 %d 的机型、配方、喷涂模式或连接不符", i)
			}
			if _, err := p.catalog.Geometry(r.ItemID, r.ModelIndex); err != nil {
				return err
			}
			p.owner[i] = owner
			counts[owner]++
		}
	}
	for owner, count := range counts {
		if count != p.stages[owner].info.MachineCount {
			return stripCasimirError("工序 %d 实际 %d 台，规范要求 %d 台", owner, count, p.stages[owner].info.MachineCount)
		}
	}
	for i, owner := range p.owner {
		if owner < 0 {
			continue
		}
		if err := p.readMachineArms(i, owner, spans); err != nil {
			return err
		}
	}
	for i, r := range p.records {
		if r.ItemID != 2014 {
			continue
		}
		src, dst := r.InputObjIdx, r.OutputObjIdx
		if !(p.owner[src] >= 0 && surfaceIsBelt(p.records[dst].ItemID) || p.owner[dst] >= 0 && surfaceIsBelt(p.records[src].ItemID)) {
			return stripCasimirError("臂 %d 缺一个已核对的生产机端与一个实际带端", i)
		}
	}
	return nil
}

func (p *stripCasimirProof) readBelt(i int) error {
	r := p.records[i]
	if to := r.OutputObjIdx; to >= 0 && !surfaceIsBelt(p.records[to].ItemID) &&
		!surfaceIsStation(p.records[to].ItemID) && p.records[to].ItemID != 2020 {
		return stripCasimirError("带 %d 有未核对的末端 %d", i, to)
	}
	if from := r.InputObjIdx; from >= 0 && !surfaceIsBelt(p.records[from].ItemID) &&
		!surfaceIsStation(p.records[from].ItemID) && p.records[from].ItemID != 2020 {
		return stripCasimirError("带 %d 有未核对的设施输入 %d", i, from)
	}
	if _, err := p.sampler.PathIdentity(int32(i)); err != nil {
		return stripCasimirError("带 %d 原版货路不确定：%v", i, err)
	}
	return nil
}

func (p *stripCasimirProof) readTower(i int) error {
	tower := p.records[i]
	if tower.Parameters[328] != 1 {
		return stripCasimirError("塔 %d 未明确固定单件（328=%d）", i, tower.Parameters[328])
	}
	if tower.RecipeID != 0 || tower.InputObjIdx >= 0 || tower.OutputObjIdx >= 0 || len(p.ports[i]) == 0 {
		return stripCasimirError("塔 %d 缺实际带口或含额外实体连接", i)
	}
	if _, err := p.catalog.Geometry(tower.ItemID, tower.ModelIndex); err != nil {
		return err
	}
	kinds, err := transport.StationItemKindLimit(int(tower.ItemID))
	if err != nil {
		return err
	}
	for _, belt := range p.ports[i] {
		r := p.records[belt]
		port := stripProofPort{tower: i, item: int(r.Parameters[0]), slot: r.InputFromSlot, receive: int(r.OutputObjIdx) == i}
		if port.receive {
			port.slot = r.OutputToSlot
		}
		if _, exists := p.boundary[belt]; exists || !stripTowerDock(tower, r, int(port.slot)) {
			return stripCasimirError("塔 %d 的带 %d 与实际槽 %d 不贴合，或同时占用两个塔口", i, belt, port.slot)
		}
		if port.receive {
			if port.item != stripProofProduct || !stripTowerStock(tower, kinds, port.item, 1) {
				return stripCasimirError("塔 %d 槽 %d 没有成品收货库存", i, port.slot)
			}
		} else if len(p.previous[belt]) != 0 || !stripTowerStock(tower, kinds, port.item, 2) {
			return stripCasimirError("塔 %d 槽 %d 未从独占的外供库存出货", i, port.slot)
		}
		if err := p.seed(belt, port.item); err != nil {
			return err
		}
		p.boundary[belt] = port
	}
	return nil
}

func stripTowerStock(tower blueprint.Building, kinds, item int, role int32) bool {
	for i := 0; i < kinds; i++ {
		slot := tower.Parameters[6*i:]
		if int(slot[0]) == item && slot[1] == role && (tower.ItemID != 2104 || slot[2] == role) && slot[3] > 0 {
			return true
		}
	}
	return false
}

// stripTowerDock 对照共享原版短接头校准，支持整个塔面旋转。塔口与首带应留在同一区域同层。
func stripTowerDock(tower, belt blueprint.Building, slot int) bool {
	if slot < 0 || slot >= 12 || tower.AreaIndex != belt.AreaIndex || tower.LocalOffset.Z != belt.LocalOffset.Z {
		return false
	}
	path := stationInner(vector{}, slot)
	tip := path[len(path)-1]
	s, c := math.Sincos(float64(tower.Yaw) * math.Pi / 180)
	x := c*tip.x + s*tip.y
	y := c*tip.y - s*tip.x
	dx := float64(belt.LocalOffset.X) - float64(tower.LocalOffset.X)
	dy := float64(belt.LocalOffset.Y) - float64(tower.LocalOffset.Y)
	return math.Hypot(dx-x, dy-y) <= .12
}

func (p *stripCasimirProof) readGate(gate int) error {
	r := p.records[gate]
	if r.RecipeID != 0 || r.InputObjIdx >= 0 || r.OutputObjIdx >= 0 || len(r.Parameters) != 6 ||
		len(p.previous[gate]) != 2 || len(p.attachments[gate]) != 1 ||
		r.FilterID != 0 && r.FilterID != stripProofHydrogen || r.Parameters[5] != 0 && r.Parameters[5] != stripProofHydrogen {
		return stripCasimirError("门 %d 需要两个实际进带、一个出带及可证明的氢优先设置", gate)
	}
	priority := -1
	for slot, flag := range r.Parameters[:4] {
		if flag == 1 && priority < 0 {
			priority = slot
		} else if flag != 0 {
			return stripCasimirError("门 %d 没有独占的优先输入槽", gate)
		}
	}
	if priority < 0 || r.Parameters[4] != 1<<priority {
		return stripCasimirError("门 %d 优先槽与原版位掩码不符", gate)
	}
	used := map[int8]bool{}
	output := p.attachments[gate][0]
	for _, belt := range []int{p.previous[gate][0], p.previous[gate][1], output} {
		br := p.records[belt]
		slot := br.OutputToSlot
		if belt == output {
			slot = br.InputFromSlot
		}
		port, forward, err := p.frame.splitterWorldPort(r, p.world[gate], slot)
		if err != nil || br.ItemID != 2003 || used[slot] ||
			!splitterPortProbesAllowed(p.stripWorld(gate), port, forward, []splitterPortProbe{{p.stripWorld(belt), true}}, !p.frame.planar) {
			return stripCasimirError("门 %d 槽 %d 的带 %d 未接真实原版槽", gate, slot, belt)
		}
		used[slot] = true
	}
	if !used[int8(priority)] || p.records[output].InputFromSlot == int8(priority) {
		return stripCasimirError("门 %d 的优先槽不是实际进料槽", gate)
	}
	p.gateSlot[gate] = int8(priority)
	return p.seed(gate, stripProofHydrogen)
}

func (p *stripCasimirProof) stripWorld(i int) placement.Vector {
	v := p.world[i]
	return placement.Vector{v.x, v.y, v.z}
}

func (p *stripCasimirProof) readMachineArms(machine, owner int, spans map[int32]int32) error {
	stage := p.stages[owner]
	used := map[int8]bool{}
	for _, side := range []struct {
		arms   []int
		rates  map[int]materialRate
		output bool
	}{{p.inputArms[machine], stage.in, false}, {p.outputArms[machine], stage.out, true}} {
		if len(side.arms) != len(side.rates) {
			return stripCasimirError("机器 %d 缺少逐物料独立取放臂", machine)
		}
		seen := map[int]bool{}
		for _, id := range side.arms {
			a := p.records[id]
			belt, slot := int(a.InputObjIdx), a.OutputToSlot
			if side.output {
				belt, slot = int(a.OutputObjIdx), a.InputFromSlot
			}
			if !surfaceIsBelt(p.records[belt].ItemID) || used[slot] {
				return stripCasimirError("机器 %d 的臂 %d 重复占槽或缺实际带端", machine, id)
			}
			used[slot] = true
			actual := spans[a.Index]
			rating, err := transport.InserterCapacityRat(4, int(max(actual, a.Parameters[0])))
			if err != nil || actual <= 0 {
				return stripCasimirError("臂 %d 的真实跨度无单件能力证据", id)
			}
			if !side.output {
				continue
			}
			item := int(a.FilterID)
			if item == 0 && len(side.rates) == 1 {
				for item = range side.rates {
				}
			}
			rate := side.rates[item]
			if exact.Sign(rate) <= 0 || seen[item] || exact.Cmp(rate, rating) > 0 {
				return stripCasimirError("机器 %d 的出料臂 %d 过滤、份额或额定跨度不符", machine, id)
			}
			sample, err := p.sampler.ResolveAt(a.OutputObjIdx, int(a.OutputOffset))
			if err != nil {
				return stripCasimirError("出料臂 %d 无实际落点：%v", id, err)
			}
			if err := p.seed(belt, item); err != nil {
				return err
			}
			p.addAction(sample, stripProofAction{kind: stripProofDeposit, entity: id, owner: owner, rate: rate})
			seen[item] = true
		}
	}
	// 留给读完纯料图后核销各进料臂。跨度仍来自同一最终姿态。
	for _, id := range p.inputArms[machine] {
		a := p.records[id]
		rate, _ := transport.InserterCapacityRat(4, int(max(spans[a.Index], a.Parameters[0])))
		window, err := p.sampler.PickupWindowAt(a.InputObjIdx, int(a.InputOffset))
		if err != nil {
			return stripCasimirError("进料臂 %d 无实际五样本窗口：%v", id, err)
		}
		p.addAction(window[0], stripProofAction{kind: stripProofDraw, entity: id, owner: owner, rate: rate, window: window})
	}
	return nil
}

func (p *stripCasimirProof) readDraws(ctx context.Context) error {
	seen := make([]map[int]bool, len(p.records))
	for belt, actions := range p.actions {
		if err := ctx.Err(); err != nil {
			return err
		}
		item := p.material[belt]
		for i, action := range actions {
			if action.kind != stripProofDraw {
				continue
			}
			arm := p.records[action.entity]
			id := arm.OutputObjIdx
			want := p.stages[action.owner].in[item]
			if exact.Sign(want) <= 0 || exact.Cmp(want, action.rate) > 0 || seen[id][item] ||
				(arm.FilterID != 0 && int(arm.FilterID) != item) {
				return stripCasimirError("机器 %d 的进料臂 %d 物料 %d 的过滤、份额或额定跨度不符", id, action.entity, item)
			}
			for _, point := range action.window {
				if p.material[point.NodeIndex] != item {
					return stripCasimirError("臂 %d 的五样本跨出物料 %d", action.entity, item)
				}
			}
			if seen[id] == nil {
				seen[id] = map[int]bool{}
			}
			seen[id][item] = true
			p.actions[belt][i].rate = want
		}
	}
	return nil
}

func (p *stripCasimirProof) addAction(s density.CargoSample, a stripProofAction) {
	a.sample = s.SampleIndex
	p.actions[s.NodeIndex] = append(p.actions[s.NodeIndex], a)
}
