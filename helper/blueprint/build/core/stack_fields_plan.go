package build

// 文件职责：为独立纯料工序塔规划逐物料满载行及纵向塔口分配。

import (
	"context"
	"math"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/helper/blueprint/build/stationfeed"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

const productionStackFieldsKind = "production-stations-stack-fields"

type stackFieldsKey struct{}
type stackFieldColumnsKey struct{}

func stackFieldColumns(ctx context.Context) bool {
	value, _ := ctx.Value(stackFieldColumnsKey{}).(bool)
	return value
}

func stackFieldsEnabled(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	enabled, _ := ctx.Value(stackFieldsKey{}).(bool)
	return enabled
}

func stackFieldError(reason string) error {
	return &blueprint.Error{Code: "GEN_E_STATION_PORT", Message: "纯料集装工序塔：" + reason}
}

func stackFieldsEligible(input *PreparedInput) bool {
	req := input.request
	return req.Setting.StationInputPilerLevel > 1 &&
		(req.Mode == 3 || req.Mode == 4) && req.Density == densityStandard &&
		!input.policy.separateBelts && !req.Setting.UseMixed &&
		!req.Setting.EnableIntermediateBuffer && !req.Setting.EnableFlowMonitor &&
		len(req.productions) > 1 && len(req.Plan.Leftovers) == 0 &&
		!needsByproductPriority(req.Plan, input.graph, input.dataset)
}

// prepareStackFieldRows 只放宽已经分开的配方原料，不放宽产出或供剂。
func prepareStackFieldRows(ctx context.Context, input *contract.StationLayoutInput, lines []productionLine, s Setting) bool {
	base, err := transport.BeltCapacityRat(s.BeltLv)
	if err != nil || s.StationInputPilerLevel < 2 {
		return false
	}
	changed := false
	for i, p := range lines {
		entry := &input.Productions[i]
		r := entry.Recipe
		limit := stackFieldLineLimit(p, r, s, base)
		if stackFieldColumns(ctx) {
			// 预留塔侧接驳净空，减少一列以便整个局部块可转向纬向。
			limit = min(limit, s.productionRowLimit(p.MachineType)-1)
		}
		if limit <= 0 || len(entry.Counts) <= 1 {
			continue
		}
		groups := (p.MachineCount + limit - 1) / limit
		if groups >= len(entry.Counts) {
			continue
		}
		balanced := (p.MachineCount + groups - 1) / groups
		counts := make([]int, 0, groups)
		for left := p.MachineCount; left > 0; {
			n := min(left, balanced)
			counts = append(counts, n)
			left -= n
		}
		entry.Counts = counts
		changed = true
	}
	return changed
}

func stackFieldLineLimit(p productionLine, r quant.Recipe, s Setting, base materialRate) int {
	if p.Capacity == nil || p.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad || p.MachineCount <= 0 ||
		p.MachineType < 1 || p.MachineType > 5 || recipeHasMachineRecycle(r) {
		return 0
	}
	count := exact.Int(int64(p.MachineCount))
	limit := min(s.maxCount(p.MachineType), s.MaxMachineInALine)
	constrain := func(full, capacity materialRate) bool {
		if !exact.IsPositive(full) {
			return false
		}
		limit = min(limit, rateFloorCount(exact.MustQuo(capacity, exact.MustQuo(full, count))))
		return true
	}
	for _, id := range r.Items {
		full, err := configuredRoleInputRate(p, r, id, recipeInputRole)
		if err != nil || id == productionSprayItem(p) || !constrain(full, exact.Mul(base, exact.Int(int64(s.StationInputPilerLevel)))) {
			return 0
		}
	}
	for _, id := range r.Results {
		if !constrain(p.facts.ConfiguredGrossOutputs[id], base) {
			return 0
		}
	}
	if id := productionSprayItem(p); id != 0 {
		full, err := configuredRoleInputRate(p, r, id, sprayInputRole)
		if err != nil || !constrain(full, base) {
			return 0
		}
	}
	return limit
}

// assignStackFieldSidePorts 同塔的两侧列共用十二个真实槽位。所有输入、供剂和出货份额
// 一起求最小距离配对，纵向错位成本单列，避免逐条贪心把近口留给塔的另一侧。
func assignStackFieldSidePorts(tower *denseStationTower, routes []denseStationRoute, indices []int, used map[int]bool) error {
	if len(indices) == 0 || len(indices) > 12 {
		return stackFieldError("实际塔口数超限")
	}
	const slots = 12
	costs := make([][]float64, slots)
	for i := range costs {
		costs[i] = make([]float64, slots)
		if i >= len(indices) {
			continue
		}
		head := routes[indices[i]].head.a
		for j := range costs[i] {
			port := denseStationOuter(tower.tower.a, j)
			costs[i][j] = math.Abs(head.x-port.x) + 2*math.Abs(head.y-port.y)
		}
	}
	assignment := minimumStationPortAssignment(costs)
	if len(assignment) != slots {
		return stackFieldError("无完整塔侧端口配对")
	}
	for i, index := range indices {
		routes[index].slot = assignment[i]
		used[assignment[i]] = true
	}
	return nil
}

// bindStackFieldInput 只在实际单一物料已经选择了库存和物理塔口时承认本候选的规划。
func (b *builder) bindStackFieldInput(l *line, link *stationTransportLink) error {
	if link.output || link.sprayRecycle != nil || l == nil || link.item == productionSprayItem(l.info) {
		return nil
	}
	full, err := configuredRoleInputRate(l.info, l.recipe, link.item, recipeInputRole)
	if err != nil {
		return err
	}
	if exact.Sign(full) <= 0 {
		return nil
	}
	full = exact.Mul(full, exact.Frac(int64(len(l.machines)), int64(l.info.MachineCount)))
	if exact.Cmp(full, b.logistics.beltCapacity) <= 0 {
		return nil
	}
	link.tower.record.Parameters[328] = int32(b.setting.StationInputPilerLevel)
	s := stationfeed.Scenario{StationPilerLevel: b.setting.StationInputPilerLevel}
	budget, err := stationfeed.InspectPort(link.tower.record, link.slot, link.item, &s)
	if err != nil {
		return stackFieldError(err.Error())
	}
	if _, _, err = budget.BeltLoadRat(int(link.belt.record.ItemID)-2000, full); err != nil {
		return stackFieldError(err.Error())
	}
	link.stackFieldLine = l
	return nil
}

func hasStackFieldLink(links []stationTransportLink) bool {
	for i := range links {
		if links[i].stackFieldLine != nil {
			return true
		}
	}
	return false
}
