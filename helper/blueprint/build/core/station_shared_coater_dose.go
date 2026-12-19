package build

import (
	"slices"

	"DysonSphereBox/utils/exact"
)

// stationSharedUnusedDose 识别只服务单原料行的独立剂线，确保整条链仍属本组且还没有外部接线。
func (b *builder) stationSharedUnusedDose(row *transportRow, units []denseSpatialUnit) []*placed {
	if len(row.recipe.Items) != 1 || row.sprayInput == nil || row.line.coaterInput == nil {
		return nil
	}
	var local []*placed
	for _, unit := range units {
		if unit.row == row {
			local = unit.entities
			break
		}
	}
	seen := map[*placed]bool{}
	var chain []*placed
	for node := row.sprayInput; node != nil; node = node.output {
		if seen[node] || !surfaceIsBelt(node.record.ItemID) || node.input != nil || !slices.Contains(local, node) {
			return nil
		}
		seen[node] = true
		chain = append(chain, node)
	}
	if !seen[row.line.coaterInput] {
		return nil
	}
	for _, p := range b.all {
		if seen[p.input] || seen[p.output] && !seen[p] {
			return nil
		}
	}
	for _, route := range b.transportRoutes {
		if seen[route.end] && (route.to != row || route.inputRole != sprayInputRole) ||
			seen[route.start] || seen[route.boundary] {
			return nil
		}
	}
	return chain
}

func (b *builder) aliasStationSharedDose(row, leader *transportRow) {
	item := productionSprayItem(row.info)
	old := row.line.coaterInput
	b.coaterLinks[item] = slices.DeleteFunc(b.coaterLinks[item], func(p *placed) bool { return p == old })
	delete(row.inputs, item)
	delete(row.inputStubs, item)
	row.line.coaterInput, row.sprayInput, row.sprayStub = leader.line.coaterInput, nil, nil
	row.sharedDoseInput = leader.sprayInput
}

// stationDosePhysicalMembers 保留全部规范剂份额，把同一真实入口登记为一个实体成员。
func stationDosePhysicalMembers(routes []*transportRoute) ([]*transportRoute, map[*transportRoute][]*transportRoute, error) {
	if !slices.ContainsFunc(routes, func(route *transportRoute) bool { return route.to.sharedDoseInput != nil }) {
		return routes, nil, nil
	}
	byEntry := map[*placed]*transportRoute{}
	var physical []*transportRoute
	for _, route := range routes {
		if route.to.sharedDoseInput == nil {
			if byEntry[route.end] != nil {
				return nil, nil, stationSharedCoatError("两个实际供剂成员重复占用入口")
			}
			byEntry[route.end] = route
			physical = append(physical, route)
		}
	}
	aliases := map[*transportRoute][]*transportRoute{}
	for _, route := range routes {
		if route.to.sharedDoseInput != nil {
			leader := byEntry[route.end]
			if leader == nil || route.end != route.to.sharedDoseInput || leader.edge.ItemID != route.edge.ItemID || leader.inputRole != route.inputRole {
				return nil, nil, stationSharedCoatError("被合并的剂份额缺少实际同站入口")
			}
			aliases[leader] = append(aliases[leader], route)
		}
	}
	return physical, aliases, nil
}

func (member *denseStationSprayMember) doseRoutes() []*transportRoute {
	return append([]*transportRoute{member.route}, member.aliases...)
}

func stationDoseConfigured(route *transportRoute) (materialRate, error) {
	row := route.to
	full, err := configuredRoleInputRate(row.info, row.recipe, route.edge.ItemID, sprayInputRole)
	if err != nil {
		return exact.Zero(), err
	}
	return exact.MustQuo(exact.Mul(full, exact.Int(int64(row.count))), exact.Int(int64(row.info.MachineCount))), nil
}

func stationSharedDoseAliasReaches(row *transportRow, route, leader *transportRoute, group *denseStationSprayGroup, node *placed) bool {
	if row.sharedDoseInput == nil || row.sharedDoseInput != leader.end || route.end != leader.end {
		return false
	}
	entry := slices.Index(group.chain, route.end)
	return entry >= 0 && slices.Index(group.chain, node) >= entry
}

// stationSharedDosePrecedence 将共用宿主排在由它服务的各个真实剂口之前。
func (b *builder) stationSharedDosePrecedence(members []*denseStationSprayMember) map[*denseStationSprayMember][]*denseStationSprayMember {
	if !b.hasStationSharedCoaters() {
		return nil
	}
	byRow := map[*transportRow]*denseStationSprayMember{}
	for _, member := range members {
		for _, route := range member.doseRoutes() {
			byRow[route.to] = member
		}
	}
	before := map[*denseStationSprayMember][]*denseStationSprayMember{}
	for _, group := range b.denseMaterialNetworks.groups {
		if group.sharedCoater == nil {
			continue
		}
		leader := byRow[group.rows[0]]
		if leader == nil {
			continue
		}
		for _, row := range group.rows[1:] {
			member := byRow[row]
			if member != nil && member != leader && !slices.Contains(before[member], leader) {
				before[member] = append(before[member], leader)
			}
		}
	}
	return before
}

// validateStationSharedDoseLedger 按每个配方原料角色累计实际喷涂宿主的剂量，从真实塔供剂口逐段扣除。
func (b *builder) validateStationSharedDoseLedger() error {
	if !b.hasStationSharedCoaters() {
		return nil
	}
	type materialKey struct {
		row  *transportRow
		item int
	}
	hosts := map[materialKey]*placed{}
	for _, g := range b.denseMaterialNetworks.groups {
		if g.sharedCoater != nil {
			for _, row := range g.rows {
				key := materialKey{row, g.item}
				if hosts[key] != nil {
					return stationSharedCoatError("一个配方原料重复计入集中喷涂")
				}
				hosts[key] = g.sharedCoater
			}
		}
	}
	nodes := map[*placed]*placed{}
	for _, group := range b.denseStationSprayNetwork.groups {
		affected := slices.ContainsFunc(group.members, func(member *denseStationSprayMember) bool {
			for _, route := range member.doseRoutes() {
				for _, item := range route.to.recipe.Items {
					if hosts[materialKey{route.to, item}] != nil {
						return true
					}
				}
			}
			return false
		})
		if !affected {
			continue
		}
		type charge struct{ planned, maximum materialRate }
		ledger := map[*placed]charge{}
		for _, member := range group.members {
			for _, route := range member.doseRoutes() {
				p := route.to
				rates := make([]materialRate, len(p.recipe.Items))
				total := exact.Zero()
				for i, item := range p.recipe.Items {
					value, err := configuredRoleInputRate(p.info, p.recipe, item, recipeInputRole)
					if err != nil {
						return err
					}
					rates[i] = value
					total = exact.Add(total, value)
				}
				full, err := stationDoseConfigured(route)
				if err != nil {
					return err
				}
				if !exact.IsPositive(total) || !exact.IsPositive(full) || exact.Cmp(route.rate, full) > 0 {
					return stationSharedCoatError("实际供剂份额超过可信逐机剂量")
				}
				for i, item := range p.recipe.Items {
					coater := hosts[materialKey{p, item}]
					if coater == nil {
						var exists bool
						coater, exists = stationRowCoaterOnTrack(p, item)
						if !exists {
							return stationSharedCoatError("一份剂量缺少保留的实际喷涂机")
						}
					}
					node, found := nodes[coater]
					if !found {
						node = stationSharedCoaterDoseNode(coater, b.all)
						nodes[coater] = node
					}
					if node == nil || !slices.Contains(group.chain, node) {
						return stationSharedCoatError("剂量未分配到本塔真实供剂主干上的宿主")
					}
					load := ledger[node]
					load.planned = exact.Add(load.planned, exact.MustQuo(exact.Mul(route.rate, rates[i]), total))
					load.maximum = exact.Add(load.maximum, exact.MustQuo(exact.Mul(full, rates[i]), total))
					ledger[node] = load
				}
			}
		}
		maximum, planned := group.maximum, group.physical.rate
		for _, node := range group.chain {
			if exact.Cmp(maximum, b.logistics.beltCapacity) > 0 || exact.Cmp(planned, maximum) > 0 {
				return stationSharedCoatError("真实剂带段的剩余供剂余量不足")
			}
			planned = exact.Sub(planned, ledger[node].planned)
			maximum = exact.Sub(maximum, ledger[node].maximum)
			if exact.Sign(planned) < 0 || exact.Sign(maximum) < 0 {
				return stationSharedCoatError("真实宿主抽取的剂量大于前置口供应")
			}
		}
		if exact.IsPositive(exact.Abs(maximum)) || exact.IsPositive(exact.Abs(planned)) {
			return stationSharedCoatError("物料共喷遗漏部分已声明剂份额")
		}
	}
	return nil
}

// stationSharedDosePort 识别唯一实物塔径向剂口及对应主动库存槽。
func stationSharedDosePort(route *transportRoute, links []stationTransportLink, alive map[*placed]bool) bool {
	if route == nil || route.inputRole != sprayInputRole || route.edge.FlowKind != "external-input" || route.start == nil || route.boundary == nil || !alive[route.start] ||
		!alive[route.boundary] || !surfaceIsStation(route.boundary.record.ItemID) {
		return false
	}
	var match *stationTransportLink
	for i := range links {
		link := &links[i]
		if link.head != route.start {
			continue
		}
		if match != nil || link.output || link.tower != route.boundary || link.item != route.edge.ItemID ||
			link.slot < 0 || link.slot >= 12 || link.belt == nil || !alive[link.belt] ||
			link.belt.input != link.tower || link.belt.record.InputFromSlot != int8(link.slot) ||
			!exact.Equal(link.rate, route.rate) {
			return false
		}
		match = link
	}
	if match == nil {
		return false
	}
	params := route.boundary.record.Parameters
	port := 192 + 4*match.slot
	if len(params) != 2048 || params[port] != 1 || params[port+1] < 1 || params[port+1] > 5 {
		return false
	}
	stock := (params[port+1] - 1) * 6
	if int(params[stock]) != match.item || params[stock+1] != 2 || params[stock+3] <= 0 {
		return false
	}
	_, err := denseMaterialDirectedPath(match.belt, route.start, alive)
	return err == nil
}
