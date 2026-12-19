package build

import "DysonSphereBox/utils/exact"

// 文件职责：沿真实取放顺序核销配置毛流，按逐份额的来源和去向重算单件带负载。

import "context"

type stripProofLot struct {
	from, owner, coater int
	rate                materialRate
}

type stripProofStock struct {
	local, external         []stripProofLot
	localRate, externalRate materialRate
	present, dirty          bool
}

type stripProofShare struct {
	edge     stripProofEdge
	from, to int
	rate     materialRate
}

func (s *stripProofStock) add(added stripProofStock) {
	s.present = s.present || added.present
	s.dirty = s.dirty || added.dirty
	s.local = append(s.local, added.local...)
	s.external = append(s.external, added.external...)
	s.localRate = exact.Add(s.localRate, added.localRate)
	s.externalRate = exact.Add(s.externalRate, added.externalRate)
}

func (s *stripProofStock) coat(coater int) {
	s.dirty = false
	for _, lots := range [][]stripProofLot{s.local, s.external} {
		for i := range lots {
			if lots[i].coater < 0 {
				lots[i].coater = coater
			}
		}
	}
}

func (s *stripProofStock) capExternal(allowed materialRate) {
	for len(s.external) != 0 && exact.Cmp(s.externalRate, allowed) > 0 {
		last := len(s.external) - 1
		removed := exact.Min(s.external[last].rate, exact.Sub(s.externalRate, allowed))
		s.external[last].rate = exact.Sub(s.external[last].rate, removed)
		s.externalRate = exact.Sub(s.externalRate, removed)
		if exact.Sign(s.external[last].rate) <= 0 {
			s.external = s.external[:last]
		}
	}
}

func (p *stripCasimirProof) measure(ctx context.Context, dose bool) error {
	stock := make([]stripProofStock, len(p.nodes))
	for _, id := range p.order {
		if err := ctx.Err(); err != nil {
			return err
		}
		n := p.nodes[id]
		item := p.material[n.building]
		if (item == p.doseItem) != dose {
			continue
		}
		s := &stock[id]
		switch n.kind {
		case stripProofImport:
			s.present, s.dirty = true, !dose
			s.external = append(s.external, stripProofLot{id, stripProofBoundary, -1, p.capacity})
			s.externalRate = exact.Add(s.externalRate, p.capacity)
		case stripProofDeposit:
			s.present, s.dirty = true, true
			s.local = append(s.local, stripProofLot{id, n.owner, -1, n.rate})
			s.localRate = exact.Add(s.localRate, n.rate)
		case stripProofCoat:
			if !s.present {
				return stripCasimirError("喷涂机 %d 没有先到的真实物料", n.entity)
			}
			s.coat(n.entity)
		case stripProofDraw:
			if s.dirty {
				return stripCasimirError("取料臂 %d 的物料 %d 存在未走真实喷涂的前向来源", n.entity, item)
			}
			if err := p.allocateDraw(id, n.owner, n.rate, s); err != nil {
				return err
			}
		case stripProofDoseDraw:
			if !s.present {
				return stripCasimirError("喷涂机 %d 的供剂宿主不在实际塔口下游", n.entity)
			}
			for owner := range p.stages {
				if err := p.allocateDraw(id, owner, p.doseUse[n.entity][owner], s); err != nil {
					return err
				}
			}
		case stripProofProductSink:
			if exact.Sign(s.localRate) <= 0 || exact.IsPositive(s.externalRate) {
				return stripCasimirError("塔收货带 %d 未收到工厂自产成品", n.building)
			}
			if err := p.allocateDraw(id, stripProofBoundary, s.localRate, s); err != nil {
				return err
			}
		}
		if exact.Cmp(s.localRate, p.capacity) > 0 {
			return stripCasimirError("实体 %d 的物料 %d 自产毛流 %s 超过单件容量 %s", n.building, item, s.localRate, p.capacity)
		}
		s.capExternal(exact.Max(exact.Zero(), exact.Sub(p.capacity, s.localRate)))
		if n.next >= 0 {
			if !stock[n.next].present && len(stock[n.next].local) == 0 && len(stock[n.next].external) == 0 {
				stock[n.next] = *s
			} else {
				stock[n.next].add(*s)
			}
		} else if exact.IsPositive(s.localRate) {
			return stripCasimirError("带 %d 末端有 %s/min 自产物料 %d 没有真实去向", n.building, s.localRate, item)
		}
		*s = stripProofStock{}
	}
	return nil
}

func (p *stripCasimirProof) allocateDraw(id, owner int, want materialRate, stock *stripProofStock) error {
	if exact.Sign(want) <= 0 {
		return nil
	}
	n := p.nodes[id]
	item := p.material[n.building]
	if exact.Cmp(exact.Add(stock.localRate, stock.externalRate), want) < 0 {
		return stripCasimirError("实体 %d 在带 %d 的物料 %d 需 %s/min，实际前缀最多 %s/min", n.entity, n.building, item, want, exact.Add(stock.localRate, stock.externalRate))
	}
	// 优先门输入已由 verifyHydrogen 证明。没有混源的轨上，此次顺序不会改变货物物理来源。
	for _, side := range []struct {
		lots *[]stripProofLot
		rate *materialRate
	}{{&stock.local, &stock.localRate}, {&stock.external, &stock.externalRate}} {
		for exact.IsPositive(want) && len(*side.lots) > 0 {
			lot := &(*side.lots)[0]
			draw := exact.Min(want, lot.rate)
			edge := stripProofEdge{item, lot.owner, owner}
			if _, ok := p.edges[edge]; !ok {
				return stripCasimirError("实体 %d 消费了没有对应规范边的物料 %d", n.entity, item)
			}
			p.shares = append(p.shares, stripProofShare{edge, lot.from, id, draw})
			if n.kind == stripProofDraw {
				if lot.coater < 0 {
					return stripCasimirError("取料臂 %d 分得未喷物料 %d", n.entity, item)
				}
				if p.doseUse[lot.coater] == nil {
					p.doseUse[lot.coater] = map[int]materialRate{}
				}
				p.doseUse[lot.coater][owner] = exact.Add(p.doseUse[lot.coater][owner], exact.Mul(draw, p.stages[owner].dose))
			}
			lot.rate = exact.Sub(lot.rate, draw)
			*side.rate = exact.Sub(*side.rate, draw)
			want = exact.Sub(want, draw)
			if exact.Sign(lot.rate) <= 0 {
				*side.lots = (*side.lots)[1:]
			}
		}
	}
	if exact.IsPositive(want) {
		return stripCasimirError("实体 %d 缺少 %s/min 实物份额", n.entity, want)
	}
	return nil
}

func (p *stripCasimirProof) verifyShares(ctx context.Context) error {
	// 只累加已核销的份额。塔口能力预算中的未使用部分不算入带负载。
	in, out := make([]materialRate, len(p.nodes)), make([]materialRate, len(p.nodes))
	totals := make(map[stripProofEdge]materialRate, len(p.edges))
	for _, share := range p.shares {
		totals[share.edge] = exact.Add(totals[share.edge], share.rate)
		in[share.from] = exact.Add(in[share.from], share.rate)
		out[share.to] = exact.Add(out[share.to], share.rate)
	}
	for key, edge := range p.edges {
		if !stripSameRate(totals[key], edgeAmount(edge)) {
			return transportAllocationError(edge, totals[key], "实际塔口、取放臂与供剂份额不守恒")
		}
	}
	for _, id := range p.order {
		if err := ctx.Err(); err != nil {
			return err
		}
		n := p.nodes[id]
		flow := in[id]
		limit := p.capacity
		if exact.Cmp(flow, limit) > 0 || exact.Cmp(out[id], flow) > 0 {
			return stripCasimirError("实体 %d 物料 %d 逐份额实带峰值 %s/min、取用 %s/min 与单件上限不符", n.building, p.material[n.building], flow, out[id])
		}
		p.peak[n.building] = exact.Max(p.peak[n.building], flow)
		flow = exact.Sub(flow, out[id])
		if n.next >= 0 {
			in[n.next] = exact.Add(in[n.next], flow)
		} else if !stripSameRate(flow, exact.Zero()) {
			return stripCasimirError("带 %d 末端仍有未核销真实份额 %s/min", n.building, flow)
		}
		if (n.kind == stripProofImport || n.kind == stripProofProductSink) && exact.Sign(p.peak[n.building]) <= 0 {
			return stripCasimirError("塔 %d 的带口 %d 缺少实际生产份额", n.entity, n.building)
		}
	}
	return nil
}
