package build

// 文件职责：把最终实体转为有向货物事件。主链按实际样本，侧汇入按原版目标带枢轴。

import (
	"context"
	"slices"

	"DysonSphereBox/helper/blueprint/density"
)

type stripProofKind uint8

const (
	stripProofCarry stripProofKind = iota
	stripProofImport
	stripProofProductSink
	stripProofGate
	stripProofMerge
	stripProofDeposit
	stripProofDraw
	stripProofCoat
	stripProofDoseDraw
)

type stripProofAction struct {
	kind                  stripProofKind
	sample, entity, owner int
	rate                  materialRate
	window                [5]density.CargoSample
}

type stripProofNode struct {
	stripProofAction
	building, next int
	previous       []int
}

type stripProofSample struct {
	belt   int32
	sample int
}

func (p *stripCasimirProof) traceMaterials(ctx context.Context) error {
	queue := make([]int, 0, len(p.records))
	for i, item := range p.material {
		if item > 0 {
			queue = append(queue, i)
		}
	}
	for j := 0; j < len(queue); j++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		at := queue[j]
		connect := func(next int) error {
			if p.material[next] == 0 {
				queue = append(queue, next)
			}
			return p.seed(next, p.material[at])
		}
		for _, prev := range p.previous[at] {
			if err := connect(prev); err != nil {
				return err
			}
		}
		var next int
		if p.records[at].ItemID == 2020 {
			next = p.attachments[at][0]
		} else {
			next = int(p.records[at].OutputObjIdx)
			if in := p.records[at].InputObjIdx; in >= 0 && p.records[in].ItemID == 2020 {
				if err := connect(int(in)); err != nil {
					return err
				}
			}
		}
		if next >= 0 && !surfaceIsStation(p.records[next].ItemID) {
			if err := connect(next); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *stripCasimirProof) addNode(building int, action stripProofAction) int {
	id := len(p.nodes)
	p.nodes = append(p.nodes, stripProofNode{stripProofAction: action, building: building, next: -1})
	return id
}

func (p *stripCasimirProof) linkNodes(from, to int) {
	p.nodes[from].next = to
	p.nodes[to].previous = append(p.nodes[to].previous, from)
}

func (p *stripCasimirProof) buildEventGraph(ctx context.Context) error {
	n := len(p.records)
	p.first, p.last = make([]int, n), make([]int, n)
	mergeNode := make([]int, n)
	windows, err := p.actionWindows(ctx)
	if err != nil {
		return err
	}
	for belt, record := range p.records {
		if err := ctx.Err(); err != nil {
			return err
		}
		if record.ItemID == 2020 {
			p.first[belt] = p.addNode(belt, stripProofAction{kind: stripProofGate, entity: belt})
			p.last[belt] = p.first[belt]
			continue
		}
		if !surfaceIsBelt(record.ItemID) {
			continue
		}
		if p.material[belt] == 0 {
			return stripCasimirError("带 %d 没有任何原版纯料端点", belt)
		}
		port, boundary := p.boundary[belt]
		head, tail := stripProofCarry, stripProofCarry
		if boundary {
			if port.receive {
				tail = stripProofProductSink
			} else {
				head = stripProofImport
			}
		}
		p.first[belt] = p.addNode(belt, stripProofAction{kind: head, entity: port.tower})
		prev := p.first[belt]
		actions := p.actions[belt]
		identity, err := p.sampler.PathIdentity(int32(belt))
		if err != nil {
			return err
		}
		if len(p.previous[belt]) > 0 && (len(p.previous[belt]) > 1 || identity.MainInputIndex < 0) {
			pivot, err := p.sampler.ResolveAt(int32(belt), 0)
			if err != nil {
				return stripCasimirError("侧合流带 %d 无法定位原版枢轴：%v", belt, err)
			}
			if err := p.checkMergeWindow(pivot, windows); err != nil {
				return err
			}
			actions = append(actions, stripProofAction{kind: stripProofMerge, sample: pivot.SampleIndex})
		}
		slices.SortStableFunc(actions, func(a, b stripProofAction) int {
			if a.sample != b.sample {
				return a.sample - b.sample
			}
			return int(a.kind) - int(b.kind)
		})
		for _, action := range actions {
			id := p.addNode(belt, action)
			p.linkNodes(prev, id)
			prev = id
			if action.kind == stripProofMerge {
				mergeNode[belt] = id
			}
		}
		p.last[belt] = p.addNode(belt, stripProofAction{kind: tail, entity: port.tower})
		p.linkNodes(prev, p.last[belt])
	}
	for i, r := range p.records {
		switch {
		case r.ItemID == 2020:
			out := p.attachments[i][0]
			if len(p.previous[out]) != 0 {
				return stripCasimirError("门 %d 的出带 %d 在实体接头内被侧汇", i, out)
			}
			p.linkNodes(p.last[i], p.first[out])
		case surfaceIsBelt(r.ItemID) && r.OutputObjIdx >= 0:
			target := int(r.OutputObjIdx)
			if surfaceIsStation(p.records[target].ItemID) {
				continue
			}
			dest := p.first[target]
			if surfaceIsBelt(p.records[target].ItemID) {
				path, err := p.sampler.PathIdentity(int32(i))
				if err != nil {
					return err
				}
				if path.SideOutputIndex == int32(target) {
					dest = mergeNode[target]
					if dest == 0 {
						return stripCasimirError("带 %d 的侧汇未落到带 %d 的原版枢轴", i, target)
					}
				}
			}
			p.linkNodes(p.last[i], dest)
		}
	}
	degrees := make([]int, len(p.nodes))
	for id, node := range p.nodes {
		degrees[id] = len(node.previous)
		if degrees[id] == 0 {
			p.order = append(p.order, id)
		}
	}
	for j := 0; j < len(p.order); j++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if next := p.nodes[p.order[j]].next; next >= 0 {
			degrees[next]--
			if degrees[next] == 0 {
				p.order = append(p.order, next)
			}
		}
	}
	if len(p.order) != len(p.nodes) {
		return stripCasimirError("有向物料带存在回环")
	}
	return nil
}

func (p *stripCasimirProof) actionWindows(ctx context.Context) (map[stripProofSample]stripProofAction, error) {
	windows := map[stripProofSample]stripProofAction{}
	for belt, actions := range p.actions {
		for _, action := range actions {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			switch action.kind {
			case stripProofDraw, stripProofDoseDraw:
				for _, sample := range action.window {
					windows[stripProofSample{sample.NodeIndex, sample.SampleIndex}] = action
				}
			case stripProofCoat:
				for sample := action.sample - 2; sample <= action.sample; sample++ {
					windows[stripProofSample{int32(belt), sample}] = action
				}
			}
		}
	}
	for _, actions := range p.actions {
		for _, action := range actions {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if action.kind != stripProofDeposit {
				continue
			}
			r := p.records[action.entity]
			for offset := -4; offset <= 3; offset++ {
				point, err := p.sampler.ResolveAt(r.OutputObjIdx, int(r.OutputOffset)+offset)
				if err != nil {
					continue
				}
				if at, exists := windows[stripProofSample{point.NodeIndex, point.SampleIndex}]; exists {
					return nil, stripCasimirError("出料臂 %d 的原版插入区间与实体 %d 的取料/喷涂重叠", action.entity, at.entity)
				}
			}
		}
	}
	return windows, nil
}

func (p *stripCasimirProof) checkMergeWindow(pivot density.CargoSample, windows map[stripProofSample]stripProofAction) error {
	// 原版 CargoPath.Update 在目标枢轴或枢轴加本带每帧速度处尝试放货，
	// TryInsertCargo 可向前回退四样本或再向后让三样本。只在此区间没有其它取放或喷涂时做确定排序。
	// ResolveAt 同时扫过近枢轴的主链邻居，避免格短时漏掉跨段的窗口。
	for offset := -5; offset <= 9; offset++ {
		point, err := p.sampler.ResolveAt(pivot.NodeIndex, offset)
		if err != nil {
			continue // 原版端部保护区也不允许设定主动取放中心。
		}
		if action, exists := windows[stripProofSample{point.NodeIndex, point.SampleIndex}]; exists {
			return stripCasimirError("带 %d 的侧汇枢轴与实体 %d 取料/喷涂区间重叠", pivot.NodeIndex, action.entity)
		}
	}
	return nil
}

func (p *stripCasimirProof) verifyHydrogen(ctx context.Context) error {
	// 负值是两种尚无保护的独立来源。正值是已经过该编号实体门的混合货流。
	const local, fresh = -1, -2
	origin := make([]int, len(p.nodes))
	for _, id := range p.order {
		if err := ctx.Err(); err != nil {
			return err
		}
		n := p.nodes[id]
		if p.material[n.building] != stripProofHydrogen {
			continue
		}
		if n.kind == stripProofGate {
			for _, prev := range n.previous {
				belt := p.nodes[prev].building
				want := fresh
				if p.records[belt].OutputToSlot == p.gateSlot[n.building] {
					want = local
				}
				if origin[prev] != want {
					return stripCasimirError("氢优先门 %d 的真实输入 %d 没有对应纯自产/纯进口来源", n.building, belt)
				}
			}
			origin[id] = n.building + 1
			continue
		}
		switch n.kind {
		case stripProofImport:
			origin[id] = fresh
		case stripProofDeposit:
			origin[id] = local
		}
		for _, prev := range n.previous {
			from := origin[prev]
			if from == 0 {
				continue
			}
			if origin[id] != 0 && origin[id] != from {
				return stripCasimirError("氢在实体 %d 绕过独占的自产优先门发生混源", n.building)
			}
			origin[id] = from
		}
		if n.kind == stripProofDraw && origin[id] == 0 {
			return stripCasimirError("耗氢臂 %d 缺实际有向氢来源", n.entity)
		}
	}
	return nil
}
