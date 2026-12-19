package build

// 文件职责：验证稀疏并排产线的共同喷涂边，并为低流量供剂尝试真实外侧接驳。
// 边界：只以配置单带运力参与生成，不使用参考塔的推断堆叠；所有原有球面、喷涂及供剂规则继续执行。

import (
	"math"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

// stationSprayStreetsEligible 识别存在多组独立同料取放的普通塔喷涂请求。
func stationSprayStreetsEligible(input *PreparedInput) bool {
	req := input.request
	if input.policy.separateBelts || !stationGroundModuleZone(input) || req.Setting.UseMixed ||
		req.Setting.EnableIntermediateBuffer || req.Setting.EnableFlowMonitor || len(req.Plan.Leftovers) > 0 || len(req.productions) < 2 {
		return false
	}
	for _, p := range req.productions {
		r, err := datasetRecipeForProduction(input.dataset, p)
		if err == nil && p.IncreasePoints > 0 && p.MachineCount >= 4 && (p.MachineType == 1 || p.MachineType == 2) &&
			len(r.Items) == 1 && len(r.Results) == 1 && !recipeHasMachineRecycle(r) {
			return true
		}
	}
	return false
}

// sprayStreetHasOutputPair 只在真实目标配置下留出额外合流候选，判定不替代正式塔口满载核验。
func sprayStreetHasOutputPair(input *PreparedInput) bool {
	s := input.request.Setting
	capacity, err := transport.BeltCapacityRat(s.BeltLv)
	if err != nil {
		return false
	}
	for _, p := range input.request.productions {
		if p.Capacity == nil || p.MachineCount < 2 {
			continue
		}
		r, err := datasetRecipeForProduction(input.dataset, p)
		if err != nil || len(r.Results) != 1 {
			continue
		}
		target := false
		for _, edge := range input.graph.Edges {
			if edge.FlowKind == "target-output" && edge.ItemID == r.Results[0] {
				target = true
				break
			}
		}
		if !target {
			continue
		}
		rows, err := layoutLineCounts(p, r, s, densityStandard)
		if err != nil || len(rows) < 2 {
			continue
		}
		one, two := math.MaxInt, math.MaxInt
		for _, row := range rows {
			if row < one {
				one, two = row, one
			} else if row < two {
				two = row
			}
		}
		gross := p.facts.ConfiguredGrossOutputs[r.Results[0]]
		if exact.IsPositive(gross) && exact.Cmp(exact.MustQuo(exact.Mul(gross, exact.Int(int64(one+two))), exact.Int(int64(p.MachineCount))), capacity) <= 0 {
			return true
		}
	}
	return false
}

// sprayStreetDominates 验证某个实际喷涂宿主支配所有分支取料。未喷旁路、来路缺失或环均失败。
// predecessors 必须来源于实际带连接；分流器仅在接口与物料已验证后作为有向节点接入。
func sprayStreetDominates(pred map[*placed][]*placed, host *placed, pickups []*placed) bool {
	if host == nil || len(pickups) == 0 {
		return false
	}
	const (
		visiting = 1
		good     = 2
		bad      = 3
	)
	state := map[*placed]int{host: good}
	var visit func(*placed) bool
	visit = func(node *placed) bool {
		if seen := state[node]; seen != 0 {
			return seen == good
		}
		if node == nil || len(pred[node]) == 0 {
			return false
		}
		state[node] = visiting
		for _, before := range pred[node] {
			if !visit(before) {
				state[node] = bad
				return false
			}
		}
		state[node] = good
		return true
	}
	for _, pickup := range pickups {
		if !visit(pickup) {
			return false
		}
	}
	return true
}

// checkSprayStreetDominance 是共享喷涂行的完整先后规则。普通行仍走自己的喷涂带序，所有行共用供剂检查。
// 共享宿主可在行外或分流前，须由同一真实物品的输入支路引用；未知来路作为未喷涂源保留。
func (b *builder) checkSprayStreetDominance(alive map[*placed]bool) error {
	if b.policy == nil || !b.policy.sprayStreets {
		return nil
	}
	pred := make(map[*placed][]*placed)
	hosts := make(map[vector][]*placed)
	for _, p := range b.all {
		if surfaceIsBelt(p.record.ItemID) && alive[p] {
			hosts[p.a] = append(hosts[p.a], p)
		}
		if surfaceIsBelt(p.record.ItemID) && p.input != nil && alive[p.input] {
			pred[p] = append(pred[p], p.input)
		}
		if p.output != nil && alive[p.output] && surfaceIsBelt(p.output.record.ItemID) {
			pred[p.output] = append(pred[p.output], p)
		}
		if p.record.ItemID == 2020 && p.output != nil && !surfaceIsBelt(p.output.record.ItemID) {
			return &blueprint.Error{Code: "GEN_E_SPRAY_ORDER", Message: "喷涂街道存在不明分流端"}
		}
		if p.output != nil && alive[p.output] && p.output.record.ItemID == 2020 {
			pred[p.output] = append(pred[p.output], p)
		}
	}
	type coverage struct {
		coater *placed
		item   int
	}
	covered := make(map[*placed]coverage)
	for _, line := range b.machineLines {
		if !line.sprayStreetShared {
			continue
		}
		if len(line.inputs) != 1 || len(line.recipe.Items) != 1 || len(line.coaters) != 1 || !alive[line.coaters[0]] || line.coaters[0].record.ItemID != 2313 {
			return &blueprint.Error{Code: "GEN_E_SPRAY_ORDER", Message: "喷涂街道缺少独立物料或实际喷涂机"}
		}
		candidates := hosts[line.coaters[0].a]
		if len(candidates) != 1 {
			return &blueprint.Error{Code: "GEN_E_SPRAY_ORDER", Message: "喷涂街道没有唯一的真实货物宿主"}
		}
		host := candidates[0]
		wanted := coverage{line.coaters[0], line.recipe.Items[0]}
		if prior, exists := covered[host]; exists && prior != wanted {
			return &blueprint.Error{Code: "GEN_E_SPRAY_ORDER", Message: "同一喷涂宿主不能声明不同货物或不同设备"}
		}
		covered[host] = wanted
		members, machines := map[*placed]bool{}, map[*placed]bool{}
		for _, node := range line.inputs[0] {
			if alive[node] {
				members[node] = true
			}
		}
		for _, machine := range line.machines {
			machines[machine] = true
		}
		var pickups []*placed
		for _, arm := range line.all {
			if alive[arm] && arm.record.ItemID >= 2011 && arm.record.ItemID <= 2014 && machines[arm.output] && members[arm.input] {
				pickups = append(pickups, arm.input)
			}
		}
		if !sprayStreetDominates(pred, host, pickups) {
			return &blueprint.Error{Code: "GEN_E_SPRAY_ORDER", Message: "实际取料支路可以绕过同料喷涂宿主"}
		}
	}
	return nil
}

// trySprayStreetOuter 只尝试纯供剂的短外环。候选点与普通布线共用实际线段、预留和端口净空；最终仍复验。
func (env *transportEnvironment) trySprayStreetOuter(source, target *placed, low, high vector) []vector {
	if source == nil || target == nil || env.densePorts == nil || !denseIntegerNode(source.a) || !denseIntegerNode(target.a) || math.Abs(source.a.z-target.a.z) > 1 {
		return nil
	}
	first := env.densePorts.outward(source, vector{x: -1}, true)
	last := env.densePorts.outward(target, vector{x: -1}, false)
	a := vector{source.a.x + first.x, source.a.y + first.y, source.a.z}
	c := vector{target.a.x + last.x, target.a.y + last.y, target.a.z}
	var best []vector
	for _, outside := range []float64{math.Floor(low.x) - 1, math.Ceil(high.x) + 1} {
		// 降层只发生在带外侧的最后一次平移，保留同轴的真实斜带。
		before := vector{c.x, c.y, a.z}
		if c.z != a.z {
			if math.Abs(c.x-outside) < 2 {
				continue
			}
			before.x -= math.Copysign(1, c.x-outside)
		}
		waypoints := []vector{source.a, a, {outside, a.y, a.z}, {outside, c.y, a.z}, before}
		path := []vector{waypoints[0]}
		for i := 1; i < len(waypoints); i++ {
			path = append(path, manhattan(waypoints[i-1], waypoints[i], true)[1:]...)
		}
		if before != c {
			path = append(path, c)
		}
		path = append(path, target.a)
		if len(path) > int(math.Abs(source.a.x-target.a.x)+math.Abs(source.a.y-target.a.y))+11 || len(best) > 0 && len(best) <= len(path) {
			continue
		}
		seen := map[vector]bool{}
		valid := true
		for _, p := range path {
			if p.x < env.minimum.x || p.x > env.maximum.x || p.y < env.minimum.y || p.y > env.maximum.y || seen[p] {
				valid = false
				break
			}
			seen[p] = true
		}
		if valid && env.densePathClear(path, source, target) {
			best = path[1:]
		}
	}
	return best
}
