package build

// 文件职责：从机器真实物料总额核验配置满负荷上界及配方比例，确认各目标使用独立真实口。

import "DysonSphereBox/utils/exact"

// mallMachineLoad 推导同一机器的计划工况。期望率可以低于配置满载，所有端口必须同步按配方缩放。
func mallMachineLoad(p productionLine, machine *placed, totals map[periodicMachineMaterial]materialRate) (materialRate, error) {
	if p.Capacity == nil || p.MachineCount <= 0 {
		return exact.Zero(), mallUnsupported("实际机器缺少可信容量")
	}
	var load materialRate
	for side, group := range []map[int]materialRate{p.facts.SingleMachineGrossInputs, p.facts.SingleMachineGrossOutputs} {
		for item, full := range group {
			key := periodicMachineMaterial{machine, item, side == 1}

			actual := totals[key]
			if !exact.IsPositive(full) || !exact.IsPositive(actual) || exact.Cmp(actual, full) > 0 {
				return exact.Zero(), mallUnsupported("逐机已连接的份额无效或超过该机配置满载")
			}
			ratio := exact.MustQuo(actual, full)
			if load == nil {
				load = ratio
			}
			if !exact.Equal(ratio, load) {
				return exact.Zero(), mallUnsupported("同一实际机器各物料份额不符合配方比例")
			}
		}
	}
	if !exact.IsPositive(load) {
		return exact.Zero(), mallUnsupported("机器没有已证明的实际计划工况")
	}
	return load, nil
}

// checkMallGroundBoundary 保证普通制造组的终端头确为同物品边界，且不同目标之间不共用实体。
func (b *builder) checkMallGroundBoundary(route *transportRoute, roleAtHead map[*placed]periodicNetworkKey) error {
	role, head := -1, route.start
	if route.to == nil {
		role, head = 1, route.end
	}
	if head == nil || head != route.boundary || !surfaceIsBelt(head.record.ItemID) ||
		len(route.sharedPath) != 0 || len(head.record.Parameters) < 2 || int(head.record.Parameters[0]) != route.edge.ItemID ||
		role == 1 && head.output != nil {
		return mallUnsupported("独立交付或原料头没有匹配的实带与物料标记")
	}
	key := periodicNetworkKey{item: route.edge.ItemID, boundary: role}
	if existing, ok := roleAtHead[head]; ok && existing != key {
		return mallUnsupported("两个物料或方向共用了同一真实外部端口")
	}
	roleAtHead[head] = key
	return nil
}

// aggregateMallGroundPorts 合并同一真实头的逐台份额，同时保持规范 Lanes 独立。
func (b *builder) aggregateMallGroundPorts(summary *LogisticsSummary) {
	if b.policy == nil || !b.policy.logistics.mallCells || b.policy.logistics.periodicStation {
		return
	}
	type key struct {
		head, item int
		kind       string
	}
	known := map[key]int{}
	ports := summary.ExternalPorts[:0]
	for _, p := range summary.ExternalPorts {
		k := key{p.BuildingIndex, p.ItemID, p.Kind}
		if i, ok := known[k]; ok {
			ports[i].rate = exact.Add(ports[i].rate, p.rate)
			continue
		}
		known[k] = len(ports)
		ports = append(ports, p)
	}
	summary.ExternalPorts = ports
}
