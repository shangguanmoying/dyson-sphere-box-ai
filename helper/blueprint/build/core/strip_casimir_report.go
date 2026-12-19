package build

// 文件职责：把逐臂、喷点和真实塔带的已核销份额投影为公共物流报告。

import (
	"fmt"
	"slices"

	"DysonSphereBox/utils/exact"
)

type stripProofLaneKey struct {
	edge   stripProofEdge
	anchor int
}

type stripProofLane struct {
	lane TransportLane
	seen map[int]bool
	port int
}

// report 职责：发布规范边、逐带峰值和实际塔槽；使用：同一冻结实物的运输规则；边界：失败时不提交报告，所列速率为满载静态证据。
func (p *stripCasimirProof) report(b *builder) error {
	if p == nil || b == nil || b.flowGraph == nil || b.logistics == nil ||
		len(b.all) != len(p.records) || b.flowGraph.Digest != p.digest {
		return stripCasimirError("见证与当前冻结实体或规范流图不匹配")
	}
	if b.logistics.BeltLevel != 3 || !stripSameRate(b.logistics.beltCapacity, p.capacity) {
		return stripCasimirError("当前报告的传送带档级与实物不同")
	}
	for i, entity := range b.all {
		if entity == nil || entity.record.ItemID != p.records[i].ItemID ||
			entity.record.ModelIndex != p.records[i].ModelIndex || entity.record.RecipeID != p.records[i].RecipeID {
			return stripCasimirError("报告中的实体 %d 与实物类型不一致", i)
		}
	}
	summary := *b.logistics
	summary.FlowGraphDigest = p.digest
	summary.Lanes, summary.ExternalPorts, summary.PacketBelts = nil, nil, nil
	summary.Checks = slices.Clone(summary.Checks)
	lanes := map[stripProofLaneKey]*stripProofLane{}
	var keys []stripProofLaneKey
	for _, share := range p.shares {
		if b.generationCtx != nil && b.generationCtx.Err() != nil {
			return b.generationCtx.Err()
		}
		edge := p.edges[share.edge]
		anchor, port := share.from, -1
		switch edge.FlowKind {
		case "external-input":
			port = p.nodes[share.from].building
		case "target-output":
			anchor, port = share.to, p.nodes[share.to].building
		}
		key := stripProofLaneKey{share.edge, anchor}
		if lanes[key] == nil {
			lanes[key] = &stripProofLane{
				lane: TransportLane{EdgeID: edge.ID, ItemID: edge.ItemID, SourceNodeID: edge.SourceNodeID, TargetNodeID: edge.TargetNodeID,
					FlowKind: edge.FlowKind, capacity: p.capacity, InternalConnected: edge.FlowKind == "internal"},
				seen: map[int]bool{}, port: port,
			}
			keys = append(keys, key)
		}
		lane := lanes[key]
		lane.lane.rate = exact.Add(lane.lane.rate, share.rate)
		if err := p.addLaneEvidence(lane, share); err != nil {
			return err
		}
	}
	physicalInputs := map[int]bool{}
	for _, key := range keys {
		entry := lanes[key]
		lane := entry.lane
		lane.utilization = exact.MustQuo(lane.rate, lane.capacity)
		summary.Lanes = append(summary.Lanes, lane)
		if entry.port >= 0 {
			port := p.boundary[entry.port]
			summary.ExternalPorts = append(summary.ExternalPorts, BoundaryPort{EdgeID: lane.EdgeID,
				ItemID: lane.ItemID, Kind: lane.FlowKind, rate: lane.rate,
				BuildingIndex: entry.port, StationPort: &StationPortAddress{StationIndex: port.tower, Slot: port.slot}})
			if !port.receive {
				physicalInputs[entry.port] = true
			}
		}
	}
	for i, r := range p.records {
		if surfaceIsBelt(r.ItemID) {
			summary.PacketBelts = append(summary.PacketBelts, PacketBeltLoad{BuildingIndex: i, ItemID: p.material[i],
				itemsRate: p.peak[i], packetRate: p.peak[i], ItemsPerPacket: 1})
		}
	}
	var local, fresh, product, dose materialRate
	for _, share := range p.shares {
		switch share.edge.item {
		case stripProofHydrogen:
			if share.edge.source == stripProofBoundary {
				fresh = exact.Add(fresh, share.rate)
			} else {
				local = exact.Add(local, share.rate)
			}
		case stripProofProduct:
			product = exact.Add(product, share.rate)
		case p.doseItem:
			dose = exact.Add(dose, share.rate)
		}
	}
	summary.Metrics.ExternalInputCount = len(physicalInputs)
	view := *b
	view.logistics = &summary
	appendUniqueRuleChecks(&view,
		LogisticsCheck{RuleID: "strip-casimir-material-access", Status: "passed", Message: fmt.Sprintf("最终实体按原版采样核销四道工序的逐机毛流和单件运输，成品塔收货 %.6g/min", exact.Float64(product))},
		LogisticsCheck{RuleID: "strip-casimir-site-coating", Status: "passed", Message: fmt.Sprintf("%d 台实物喷涂机有塔供剂路径，取料窗前有效供剂 %.6g/min", len(p.coaters), exact.Float64(dose))},
		LogisticsCheck{RuleID: "strip-casimir-hydrogen-priority", Status: "passed", Message: fmt.Sprintf("%d 个实际优先门，自产氢 %.6g/min 有真实去向，进口氢 %.6g/min 按独立塔口核销", len(p.gateSlot), exact.Float64(local), exact.Float64(fresh))},
		LogisticsCheck{RuleID: "strip-casimir-runtime", Status: "unverified", Message: "满载静态证据依赖持续供电、塔外足额供料、空收货库存和游戏运行工况"},
	)
	if err := checkReportedLogisticsConservation(&view); err != nil {
		return err
	}
	*b.logistics = summary
	return nil
}

func (p *stripCasimirProof) addLaneEvidence(lane *stripProofLane, share stripProofShare) error {
	add := func(i int) {
		if !lane.seen[i] {
			lane.seen[i] = true
			lane.lane.BuildingIndices = append(lane.lane.BuildingIndices, i)
		}
	}
	source := p.nodes[share.from]
	switch source.kind {
	case stripProofImport:
		add(source.entity)
	case stripProofDeposit:
		add(int(p.records[source.entity].InputObjIdx))
		add(source.entity)
	}
	for i := share.from; i >= 0; i = p.nodes[i].next {
		n := p.nodes[i]
		add(n.building)
		if n.kind == stripProofCoat {
			add(n.entity)
		}
		if i != share.to {
			continue
		}
		add(n.entity)
		if n.kind == stripProofDraw {
			add(int(p.records[n.entity].OutputObjIdx))
		}
		return nil
	}
	return stripCasimirError("物料 %d 的已分份额缺少实物前向路径", share.edge.item)
}
