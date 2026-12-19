package build

// 文件职责：在同站的单一连续原料轨首行保留真实喷涂机，并复核共享剂路和所有机器取料点。

import (
	"context"
	"fmt"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/utils/exact"
)

type stationSharedCoatersKey struct{}
type stationSharedCoaterOptions struct{ matchProfiles bool }

type stationSharedCoatProfile struct {
	item, points, mode, productionMode int
}

func sharedStationCoatProfile(row *transportRow) stationSharedCoatProfile {
	p := row.info
	return stationSharedCoatProfile{productionSprayItem(p), p.IncreasePoints, p.ProliferatorMode, p.ProductionMode}
}

func stationSharedCoatError(reason string) error {
	return &blueprint.Error{Code: "GEN_E_SPRAY_ORDER", Message: "本站集中喷涂：" + reason}
}

// stationRowCoaterOnTrack 从已创建的本行带轨取回唯一宿主，原点重叠的其它行不参加选择。
func stationRowCoaterOnTrack(row *transportRow, item int) (*placed, bool) {
	index := denseMaterialInputIndex(row, item)
	if row.line == nil || index < 0 || index >= len(row.line.inputs) {
		return nil, false
	}
	var host *placed
	for _, coater := range row.line.coaters {
		if coater.record.ItemID != 2313 {
			return nil, false
		}
		for _, belt := range row.line.inputs[index] {
			if !flySamePoint(coater.a, belt.a) {
				continue
			}
			if host != nil {
				return nil, false
			}
			host = coater
		}
	}
	return host, host != nil
}

// prepareStationSharedCoaters 只重组已经具备保守毛流预算的料带。
// 首个有真实供剂份额的行沿原轨喷涂，后续行仍使用原始独立输入与制造槽。
func (b *builder) prepareStationSharedCoaters(ctx context.Context, units []denseSpatialUnit) error {
	_, enabled := ctx.Value(stationSharedCoatersKey{}).(stationSharedCoaterOptions)
	if !enabled || len(b.denseConnectedStreets) != 0 {
		return nil
	}
	plan := b.denseMaterialNetworks
	if plan == nil {
		return nil
	}
	doses := map[*transportRow]int{}
	for i, route := range b.transportRoutes {
		if route.to == nil || route.inputRole != sprayInputRole {
			continue
		}
		if _, repeated := doses[route.to]; repeated || route.from != nil || route.edge.FlowKind != "external-input" {
			doses[route.to] = -1
		} else {
			doses[route.to] = i
		}
	}
	removed := map[*placed]bool{}
	retainedHosts := map[*placed]bool{}
	groupCount, coaterCount, doseBeltCount := 0, 0, 0
	for _, group := range plan.groups {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !group.tapped || group.splitInput != nil || len(group.rows) < 2 || !stationSharedRawSource(plan, group) {
			continue
		}
		profile := sharedStationCoatProfile(group.rows[0])
		if profile.item == 0 {
			continue
		}
		hosts := map[*transportRow]*placed{}
		order := make([]int, len(group.rows))
		eligible := true
		for i, row := range group.rows {
			order[i] = i
			pos, found := doses[row]
			coater, valid := stationRowCoaterOnTrack(row, group.item)
			if !found || pos < 0 || !valid || sharedStationCoatProfile(row) != profile ||
				recipeHasMachineRecycle(row.recipe) || hasRecipeInput(row.recipe, profile.item) ||
				row.line.sprayStreetShared || row.line.coaterInput == nil || row.sprayInput == nil {
				eligible = false
				break
			}
			hosts[row] = coater
		}
		if !eligible {
			continue
		}
		slices.SortStableFunc(order, func(a, c int) int { return doses[group.rows[a]] - doses[group.rows[c]] })
		unusedDose := map[*transportRow][]*placed{}
		for _, index := range order[1:] {
			row := group.rows[index]
			if retainedHosts[hosts[row]] {
				eligible = false
				break
			}
			if len(row.line.coaters) == 1 {
				chain := b.stationSharedUnusedDose(row, units)
				if len(chain) == 0 {
					eligible = false
					break
				}
				unusedDose[row] = chain
			}
		}
		if !eligible {
			continue
		}
		reorderStationSharedRaw(plan, group, order)
		group.sharedCoater = hosts[group.rows[0]]
		retainedHosts[group.sharedCoater] = true
		for source, members := range plan.members {
			if len(members) > 0 && plan.bindings[members[0]].group == group {
				source.to = group.rows[0]
			}
		}
		groupCount++
		for _, row := range group.rows[1:] {
			drop := hosts[row]
			removed[drop] = true
			for _, arm := range row.line.all {
				if arm.densityCargo.coater == drop {
					arm.densityCargo.coater = group.sharedCoater
				}
			}
			coaterCount++
			if chain := unusedDose[row]; len(chain) > 0 {
				for _, node := range chain {
					removed[node] = true
				}
				doseBeltCount += len(chain)
				b.aliasStationSharedDose(row, group.rows[0])
			}
			row.line.coaters = slices.DeleteFunc(row.line.coaters, func(p *placed) bool { return p == drop })
			row.line.all = keepBranchEntities(row.line.all, removed)
		}
		group.tapped = false
		if err := b.reportStationSharedHost(group); err != nil {
			return err
		}
	}
	if len(removed) == 0 {
		return stationSharedCoatError("没有足够的真实连续同料轨及同剂种工序")
	}
	b.all = keepBranchEntities(b.all, removed)
	for i := range units {
		units[i].entities = keepBranchEntities(units[i].entities, removed)
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "station-shared-coaters", Status: "passed",
		Message: fmt.Sprintf("%d组同条件实料采用连续单带，集中喷涂移除%d台重复喷涂机及%d节独立剂线；最终逐机核对原料与供剂路径", groupCount, coaterCount, doseBeltCount)})
	return nil
}

func stationSharedRawSource(plan *denseMaterialNetworkPlan, group *denseMaterialNetwork) bool {
	sources := 0
	for _, source := range plan.physical {
		members := plan.members[source]
		if len(members) == 0 || plan.bindings[members[0]].group != group {
			continue
		}
		if len(source.filters) != 0 {
			return false
		}
		sources++
	}
	return sources == 1
}

// reorderStationSharedRaw 保持规范边身份，仅更新每个消费者在真实连续轨上的次序。
func reorderStationSharedRaw(plan *denseMaterialNetworkPlan, group *denseMaterialNetwork, order []int) {
	rows, planned, configured := slices.Clone(group.rows), slices.Clone(group.planned), slices.Clone(group.configured)
	positions := make([]int, len(order))
	for i, old := range order {
		group.rows[i], group.planned[i], group.configured[i] = rows[old], planned[old], configured[old]
		positions[old] = i
	}
	for route, binding := range plan.bindings {
		if binding.group == group {
			binding.target = positions[binding.target]
			plan.bindings[route] = binding
		}
	}
}

func (b *builder) hasStationSharedCoaters() bool {
	return b.denseMaterialNetworks != nil && slices.ContainsFunc(b.denseMaterialNetworks.groups,
		func(group *denseMaterialNetwork) bool { return group.sharedCoater != nil })
}

// stationSharedCoaterDoseNode 复用供剂端姿态定位，要求真实侧向供剂格在已验证的供剂带上。
func stationSharedCoaterDoseNode(coater *placed, all []*placed) *placed {
	angle := (float64(coater.record.Yaw) - 90) * math.Pi / 180
	scale := coater.nativeUnitScale
	if scale <= 0 {
		scale = 1
	}
	point := vector{coater.a.x - math.Cos(angle)*scale, coater.a.y + math.Sin(angle), coater.a.z + 1}
	var sample *placed
	for _, p := range all {
		if surfaceIsBelt(p.record.ItemID) && flySamePoint(p.a, point) {
			if sample != nil {
				return nil
			}
			sample = p
		}
	}
	return sample
}

// validateStationSharedCoaters 在冻结实体上重建原料与供剂路径。
// 只有通过全部物理检查的轨才可以替代该行局部喷涂谓词。
func (b *builder) validateStationSharedCoaters(ctx context.Context, alive map[*placed]bool) (map[*line]map[int]bool, error) {
	skips := map[*line]map[int]bool{}
	if !b.hasStationSharedCoaters() {
		for _, route := range b.transportRoutes {
			if route.to != nil && route.to.sharedDoseInput != nil {
				return nil, stationSharedCoatError("共享剂口丢失对应的真实物料宿主")
			}
		}
		return skips, nil
	}
	plan := b.denseMaterialNetworks
	if !plan.committed {
		return nil, stationSharedCoatError("规范原料网络尚未恢复")
	}
	incoming := map[*placed][]*placed{}
	for _, entity := range b.all {
		if entity.output != nil && (surfaceIsBelt(entity.record.ItemID) || entity.record.ItemID >= 2011 && entity.record.ItemID <= 2014) {
			incoming[entity.output] = append(incoming[entity.output], entity)
		}
	}
	doses := map[*transportRow]*transportRoute{}
	for _, route := range b.transportRoutes {
		if route.inputRole != sprayInputRole || route.to == nil {
			continue
		}
		if _, exists := doses[route.to]; exists {
			doses[route.to] = nil
		} else {
			doses[route.to] = route
		}
	}
	for _, group := range plan.groups {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if group.sharedCoater == nil {
			continue
		}
		if err := b.proveStationSharedCoater(group, doses, incoming, alive, skips); err != nil {
			return nil, err
		}
	}
	for row := range doses {
		if row.sharedDoseInput != nil && (row.line == nil || len(row.line.coaters) != 0 || len(skips[row.line]) != len(row.recipe.Items)) {
			return nil, stationSharedCoatError("已省除本地剂线的机器缺少全部原料宿主证明")
		}
	}
	if err := b.validateStationSharedDoseLedger(); err != nil {
		return nil, err
	}
	return skips, nil
}

func (b *builder) proveStationSharedCoater(group *denseMaterialNetwork, doses map[*transportRow]*transportRoute, incoming map[*placed][]*placed, alive map[*placed]bool, skips map[*line]map[int]bool) error {
	plan := b.denseMaterialNetworks
	if group.tapped || group.splitInput != nil || len(group.rows) < 2 || len(group.exits) != len(group.rows) ||
		!alive[group.sharedCoater] || !stationSharedRawSource(plan, group) {
		return stationSharedCoatError("缺少活的集中喷涂机或连续单料轨")
	}
	var source *transportRoute
	for _, r := range plan.physical {
		members := plan.members[r]
		if len(members) > 0 && plan.bindings[members[0]].group == group {
			source = r
			break
		}
	}
	if source == nil || source.edge.ItemID != group.item {
		return stationSharedCoatError("原料网络的实物来源物品错误")
	}
	if source.from == nil {
		if _, err := b.externalHubTrunkSource(source, alive); err != nil {
			return err
		}
	} else if source.from.line == nil || len(source.from.line.outputForItem(group.item)) == 0 ||
		!flyBeltReaches(source.from.line.outputForItem(group.item)[0], source.start) {
		return stationSharedCoatError("原料轨无法从指定物品的实际制造出口到达")
	}
	chain, err := denseMaterialDirectedPath(source.start, group.exits[len(group.exits)-1], alive)
	if err != nil {
		return err
	}
	leader := group.rows[0]
	host, valid := stationRowCoaterOnTrack(leader, group.item)
	if !valid || host != group.sharedCoater {
		return stationSharedCoatError("喷涂机没有对应首行唯一真实原料宿主")
	}
	positions, hostAt, err := stationSharedMaterialChain(chain, incoming, host, group.item)
	if err != nil {
		return err
	}
	doseNode := stationSharedCoaterDoseNode(host, b.all)
	lead := doses[leader]
	profile := sharedStationCoatProfile(leader)
	if doseNode == nil || lead == nil || lead.from != nil || lead.edge.ItemID != profile.item || lead.boundary == nil {
		return stationSharedCoatError("集中喷涂机缺少配方对应的真实塔供剂")
	}
	doseGroup := b.denseStationSprayNetwork
	if doseGroup == nil || !doseGroup.committed || doseGroup.byRoute[lead] == nil {
		return stationSharedCoatError("剂份额没有接入真实站内分配")
	}
	supply := doseGroup.byRoute[lead]
	if !stationSharedDosePort(supply.physical, b.stationLinks, alive) || !slices.Contains(supply.chain, doseNode) {
		return stationSharedCoatError("真实供剂带没有经过共同宿主")
	}
	rawFull, doseFull := exact.Zero(), exact.Zero()
	for i, row := range group.rows {
		route := doses[row]
		index := denseMaterialInputIndex(row, group.item)
		if route == nil || route.from != nil || route.edge.ItemID != profile.item ||
			route.start != lead.start || route.boundary != lead.boundary || doseGroup.byRoute[route] != supply ||
			i > 0 && !slices.Contains(route.path, doseNode) && !stationSharedDoseAliasReaches(row, route, lead, supply, doseNode) || sharedStationCoatProfile(row) != profile || index < 0 {
			return stationSharedCoatError("该行规范剂份额没有沿共用真实口到达喷涂宿主")
		}
		full, err := configuredRoleInputRate(row.info, row.recipe, group.item, recipeInputRole)
		if err != nil {
			return err
		}
		fraction := exact.Frac(int64(len(row.line.machines)), int64(row.info.MachineCount))
		full = exact.Mul(full, fraction)
		if !exact.IsPositive(full) || !exact.Equal(full, group.configured[i]) {
			return stationSharedCoatError("不能证明逐机配置原料毛流")
		}
		batchDose, err := configuredRoleInputRate(row.info, row.recipe, profile.item, sprayInputRole)
		if err != nil {
			return err
		}
		allRaw := exact.Zero()
		for _, item := range row.recipe.Items {
			rate, err := configuredRoleInputRate(row.info, row.recipe, item, recipeInputRole)
			if err != nil {
				return err
			}
			allRaw = exact.Add(allRaw, exact.Mul(rate, fraction))
		}
		if !exact.IsPositive(allRaw) || !exact.IsPositive(batchDose) || exact.Cmp(route.rate, exact.Mul(batchDose, fraction)) > 0 {
			return stationSharedCoatError("剂份额与真实配置配方不符")
		}
		rawFull = exact.Add(rawFull, full)
		doseFull = exact.Add(doseFull, exact.MustQuo(exact.Mul(exact.Mul(batchDose, fraction), full), allRaw))
		pickups := map[*placed]bool{}
		machines := map[*placed]bool{}
		for _, machine := range row.line.machines {
			machines[machine] = true
		}
		for _, arm := range row.line.all {
			if !alive[arm] || arm.record.ItemID < 2011 || arm.record.ItemID > 2014 || !machines[arm.output] ||
				!slices.Contains(row.line.inputs[index], arm.input) {
				continue
			}
			pos, known := positions[arm.input]
			if !known || pos <= hostAt || arm.record.FilterID != 0 && int(arm.record.FilterID) != group.item {
				return stationSharedCoatError("取料点不在实际喷涂宿主下游")
			}
			pickups[arm.output] = true
		}
		if len(pickups) != len(machines) {
			return stationSharedCoatError("存在未被真实喷涂原料覆盖的生产机器")
		}
		if i > 0 {
			if skips[row.line] == nil {
				skips[row.line] = map[int]bool{}
			}
			skips[row.line][index] = true
		}
	}
	if exact.Cmp(rawFull, b.logistics.beltCapacity) > 0 || !exact.IsPositive(doseFull) ||
		exact.Cmp(doseFull, supply.maximum) > 0 || exact.Cmp(supply.maximum, b.logistics.beltCapacity) > 0 {
		return stationSharedCoatError("合计原料或共同实际剂口配置毛需求超过实带")
	}
	return nil
}

func stationSharedCoatersEligible(req Request) bool {
	if req.Mode != 3 && req.Mode != 4 || !req.Setting.NeedCoaterNet || req.Setting.EnableFlowMonitor || req.Setting.EnableIntermediateBuffer {
		return false
	}
	sprayed := 0
	for _, production := range req.productions {
		if productionSprayItem(production) != 0 {
			sprayed += production.MachineCount
		}
	}
	return sprayed >= 2
}

// stationSharedMaterialChain 拒绝无物理宿主或可在宿主后混入原料的实际连续轨。
func stationSharedMaterialChain(chain []*placed, incoming map[*placed][]*placed, host *placed, item int) (map[*placed]int, int, error) {
	positions := map[*placed]int{}
	hostAt := -1
	for i, node := range chain {
		positions[node] = i
		if node.productionRate != nil && node.productionRate.ItemID != item {
			return nil, 0, stationSharedCoatError("连续带出现其它物品的配置毛流锚点")
		}
		if flySamePoint(node.a, host.a) {
			if hostAt >= 0 {
				return nil, 0, stationSharedCoatError("原料宿主位置重复")
			}
			hostAt = i
		}
		if i > 0 && (len(incoming[node]) != 1 || incoming[node][0] != chain[i-1] || node.input != nil) {
			return nil, 0, stationSharedCoatError("喷涂连续轨出现额外汇入或未喷旁路")
		}
	}
	if hostAt < 0 {
		return nil, 0, stationSharedCoatError("原料连续轨没有穿过喷涂机")
	}
	return positions, hostAt, nil
}

func (b *builder) reportStationSharedHost(group *denseMaterialNetwork) error {
	var owners []int
	rawFull, plannedDose, fullDose := exact.Zero(), exact.Zero(), exact.Zero()
	for i, row := range group.rows {
		owners = append(owners, row.owner)
		total := exact.Zero()
		for _, item := range row.recipe.Items {
			amount, err := configuredRoleInputRate(row.info, row.recipe, item, recipeInputRole)
			if err != nil {
				return err
			}
			total = exact.Add(total, amount)
		}
		dose, err := configuredRoleInputRate(row.info, row.recipe, productionSprayItem(row.info), sprayInputRole)
		if err != nil {
			return err
		}
		if !exact.IsPositive(total) || !exact.IsPositive(dose) {
			return stationSharedCoatError("不能核算宿主的原料和剂量")
		}
		ratio := exact.MustQuo(dose, total)
		rawFull = exact.Add(rawFull, group.configured[i])
		plannedDose = exact.Add(plannedDose, exact.Mul(group.planned[i], ratio))
		fullDose = exact.Add(fullDose, exact.Mul(group.configured[i], ratio))
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "station-shared-coater-dose", Status: "passed",
		Message: fmt.Sprintf("物料%d，生产行%v，同一真实宿主满载原料%.6f/min；剂%d的计划用量%.6f/min、配置满载%.6f/min", group.item, owners, exact.Float64(rawFull), productionSprayItem(group.rows[0].info), exact.Float64(plannedDose), exact.Float64(fullDose))})
	return nil
}

// sharedStationCargoCoater 把超密取料窗口绑定到本物料的真实上游宿主。
func (b *builder) sharedStationCargoCoater(line *line, item int) *placed {
	if b.denseMaterialNetworks == nil {
		return nil
	}
	for _, group := range b.denseMaterialNetworks.groups {
		if group.sharedCoater != nil && group.item == item {
			for _, row := range group.rows {
				if row.line == line {
					return group.sharedCoater
				}
			}
		}
	}
	return nil
}

// auditHubStreetSharedCoaters 记录在街道生产区内实际串接的共喷消费轨，拒绝只有外围共喷的联合候选。
func (b *builder) auditHubStreetSharedCoaters(street *hubStreetPlan, alive map[*placed]bool) error {
	if !b.hasStationSharedCoaters() {
		return nil
	}
	groups, spans := 0, 0
	for _, group := range b.denseMaterialNetworks.groups {
		if group.sharedCoater == nil || !alive[group.sharedCoater] || len(group.joins) == 0 ||
			slices.ContainsFunc(group.rows, func(row *transportRow) bool { return !street.owners[row.owner] }) {
			continue
		}
		for _, join := range group.joins {
			if join.edge.ItemID != group.item {
				return stationSharedCoatError("街道中的共喷接口物品不符")
			}
			path, err := denseMaterialDirectedPath(join.start, join.end, alive)
			if err != nil || !sameDenseMaterialNodes(path, join.path) {
				return stationSharedCoatError("街道共喷组没有实际连续接线")
			}
			spans += len(path) - 1
		}
		groups++
	}
	if groups == 0 {
		return stationSharedCoatError("未形成位于生产街道中的共喷实物")
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "hub-street-shared-coaters", Status: "passed",
		Message: fmt.Sprintf("生产街道内部有%d个共喷组，实际逐物检查%d个连续带段", groups, spans)})
	return nil
}
