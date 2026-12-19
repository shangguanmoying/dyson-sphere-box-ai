package build

// 文件职责：把实物供需证明投影到公共规范边和逐带单件负载。

import (
	"context"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

func (p *foundryPhysicalProof) evidence(path []int) []int {
	seen := map[int]bool{}
	var indices []int
	add := func(i int) {
		if !seen[i] {
			seen[i] = true
			indices = append(indices, i)
		}
	}
	for _, i := range path {
		add(i)
		for _, tap := range p.taps[i] {
			add(tap.arm)
			add(tap.machine)
		}
		if coater, ok := p.coaters[i]; ok {
			add(coater)
		}
	}
	return indices
}

func (p *foundryPhysicalProof) upstream(terminal int) []int {
	indices := []int{terminal}
	for i := 0; i < len(indices); i++ {
		indices = append(indices, p.previous[indices[i]]...)
	}
	return indices
}

func (p *foundryPhysicalProof) report(b *builder) error {
	report := b.logistics
	report.Lanes, report.ExternalPorts, report.PacketBelts = nil, nil, nil
	nodes := map[string]quant.FlowNode{}
	for _, n := range b.flowGraph.Nodes {
		nodes[n.ID] = n
	}
	var hosts []int
	for host := range p.doseRoutes {
		hosts = append(hosts, host)
	}
	slices.Sort(hosts)
	for _, edge := range b.flowGraph.Edges {
		add := func(path []int, port int, rate materialRate) {
			report.Lanes = append(report.Lanes, TransportLane{EdgeID: edge.ID, ItemID: edge.ItemID, SourceNodeID: edge.SourceNodeID,
				TargetNodeID: edge.TargetNodeID, FlowKind: edge.FlowKind, rate: rate, capacity: exact.Int(1800),
				utilization: exact.MustQuo(rate, exact.Int(1800)), BuildingIndices: path, InternalConnected: edge.FlowKind == "internal"})
			if port >= 0 {
				slot := p.records[port].InputFromSlot
				if edge.FlowKind == "target-output" {
					slot = p.records[port].OutputToSlot
				}
				report.ExternalPorts = append(report.ExternalPorts, BoundaryPort{EdgeID: edge.ID, ItemID: edge.ItemID, Kind: edge.FlowKind,
					rate: rate, BuildingIndex: port, StationPort: &StationPortAddress{StationIndex: p.tower, Slot: slot}})
			}
		}
		switch edge.FlowKind {
		case "external-input":
			if edge.ItemID == directFoundrySpray {
				for _, host := range hosts {
					dest := map[int]int{directFoundryOre: directFoundryIron, directFoundryRock: directFoundryBrick, directFoundryIron: directFoundrySteel}[p.mark[host]]
					if nodes[edge.TargetNodeID].ItemID == dest {
						path := p.doseRoutes[host]
						add(append([]int{p.tower}, path...), path[0], exact.Int(int64(6*p.furnaces)))
					}
				}
			} else {
				for _, port := range p.physicalPorts[edge.ItemID] {
					add(append([]int{p.tower}, p.evidence(p.path(port))...), port, exact.Int(int64(p.furnaces*360)))
				}
			}
		case "internal":
			for _, root := range p.order {
				if p.mark[root] != edge.ItemID || len(p.previous[root]) != 0 {
					continue
				}
				path := p.path(root)
				var volume materialRate
				for _, belt := range path {
					if len(p.previous[belt]) > 1 {
						break
					}
					for _, tap := range p.taps[belt] {
						if tap.output {
							volume = exact.Add(volume, exact.Int(int64(directFoundryRecipes[p.records[tap.machine].RecipeID].output)))
						}
					}
				}
				if exact.Sign(volume) <= 0 {
					return foundryProofError("规范内部物料 %d 的实际根带没有出料", edge.ItemID)
				}
				add(p.evidence(path), -1, volume)
			}
		case "target-output":
			for _, port := range p.physicalPorts[edge.ItemID] {
				add(append(p.evidence(p.upstream(port)), p.tower), port, p.ratings[port].items)
			}
		default:
			return foundryProofError("存在未知规范边 %s", edge.ID)
		}
	}
	for id, item := range p.mark {
		if item != 0 {
			report.PacketBelts = append(report.PacketBelts, PacketBeltLoad{BuildingIndex: id, ItemID: item, itemsRate: p.peak[id], packetRate: p.peak[id], ItemsPerPacket: 1})
		}
	}
	report.Metrics.ExternalInputCount = len(p.physicalPorts[directFoundryOre]) + len(p.physicalPorts[directFoundryRock]) + len(p.physicalPorts[directFoundrySpray])
	appendUniqueRuleChecks(b, LogisticsCheck{RuleID: "direct-foundry-native-samples", Status: "passed", Message: "按货物曲线实际样本重算全部矿物、钢砖共享轨、取料尾部余量、喷涂和单件成品回塔"})
	return checkReportedLogisticsConservation(b)
}

func (b *builder) reportDirectFoundry(ctx context.Context, records []blueprint.Building, frame *surfaceEncoding, plan quant.Result) error {
	if err := validateStationPorts(ctx, records, 0); err != nil {
		return err
	}
	p, err := proveDirectFoundry(ctx, records, frame, plan)
	if err != nil {
		return err
	}
	return p.report(b)
}
