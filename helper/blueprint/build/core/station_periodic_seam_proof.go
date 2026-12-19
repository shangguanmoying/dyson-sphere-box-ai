package build

import "DysonSphereBox/utils/exact"

// validatePeriodicSeamGross 从可信每机配置和实际路径重建最坏负载，包括未满利用率的工序。
func (b *builder) validatePeriodicSeamGross(productions []productionLine) error {
	armRates := map[*placed][2]materialRate{}
	beltRates := map[*placed]materialRate{}
	for _, route := range b.transportRoutes {
		item := route.edge.ItemID
		maximum := route.rate
		for side, row := range []*transportRow{route.from, route.to} {
			if row == nil {
				continue
			}
			if row.owner < 0 || row.owner >= len(productions) {
				return periodicUnsupported("接缝满载缺少可信机器归属")
			}
			p := productions[row.owner]
			if p.Capacity == nil {
				return periodicUnsupported("接缝缺少配置满载")
			}
			net, gross := p.netOutputs, p.facts.ConfiguredGrossOutputs
			if side == 1 {
				net, gross = p.netInputs, p.facts.ConfiguredGrossInputs
			}
			planned, full := net[item], gross[item]
			if !exact.IsPositive(planned) || !exact.IsPositive(full) || exact.Cmp(planned, full) > 0 {
				return transportAllocationError(route.edge, route.rate, "接缝毛流依据无效")
			}
			rate := exact.MustQuo(exact.Mul(route.rate, full), planned)
			arm := route.machineEnds[side]
			if arm == nil {
				return transportAllocationError(route.edge, route.rate, "满载接缝缺少实际分拣臂")
			}
			load := armRates[arm]
			load[side] = exact.Add(load[side], rate)
			armRates[arm] = load
			capacity, err := flyEntityInserterCapacity(arm)
			if err != nil || exact.Cmp(exact.Max(load[0], load[1]), capacity) > 0 {
				return transportAllocationError(route.edge, rate, "逐机配置满载超过实际臂运力")
			}
			maximum = exact.Max(maximum, rate)
		}
		for _, steps := range [][]*placed{route.path, route.sharedPath} {
			for _, belt := range steps {
				beltRates[belt] = exact.Add(beltRates[belt], maximum)
				if exact.Cmp(beltRates[belt], b.logistics.beltCapacity) > 0 {
					return transportAllocationError(route.edge, beltRates[belt], "同一真实接缝带段的配置满载超过容量")
				}
			}
		}
	}
	return nil
}
