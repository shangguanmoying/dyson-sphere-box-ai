package build

// 文件职责：在紧凑单机制造组内，让可共直轨的同物料机口使用一条真实地面带。
// 逻辑流：1. 分组并列举原型槽真实锚点 => 2. 验证逐实体带与臂 => 3. 为每份规范路线绑定原始接点。

import (
	"context"
	"math"
	"slices"
	"sort"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/utils/exact"
)

type machineDirectRailGroup struct {
	terminals []machineDirectTerminal
	// producer 标识首端由生产机器出料。外供组仅包含实际消费端。
	producer bool
}

type machineDirectRailTap struct {
	slot, reach, at int
}

type machineDirectRailChoice struct {
	taps      []machineDirectRailTap
	axis      int
	cross     int
	from, to  int
	direction int
	cost      float64
}

type machineDirectRail struct {
	choice machineDirectRailChoice
	group  machineDirectRailGroup
	belts  []*placed
	arms   []*placed
}

// machineDirectRailGroups 只接管可由实体带完整承担的物料组，原料按整机配置毛容量合计。
func machineDirectRailGroups(terminals []machineDirectTerminal, beltGroups map[*transportRoute][]*transportRoute, capacity materialRate) []machineDirectRailGroup {
	var groups []machineDirectRailGroup
	seenRaw := map[int]bool{}
nextTerminal:
	for _, terminal := range terminals {
		r := terminal.route
		if terminal.out {
			if r.to == nil {
				continue
			}
			branches := beltGroups[r]
			if len(branches) == 0 {
				branches = []*transportRoute{r}
			}
			group := machineDirectRailGroup{terminals: []machineDirectTerminal{terminal}, producer: true}
			for _, other := range terminals {
				if !other.out && slices.Contains(branches, other.route) {
					group.terminals = append(group.terminals, other)
				}
			}
			if len(group.terminals) == len(branches)+1 && exact.Cmp(terminal.rate, capacity) <= 0 {
				groups = append(groups, group)
			}
			continue
		}
		item := r.edge.ItemID
		if r.from != nil || seenRaw[item] {
			continue
		}
		seenRaw[item] = true
		group := machineDirectRailGroup{}
		full := exact.Zero()
		seenRow := map[int]bool{}
		for _, other := range terminals {
			if other.out || other.route.from != nil || other.route.edge.ItemID != item {
				continue
			}
			if seenRow[other.row] {
				// 一个行端口只能归入该原料轨一次。重复时舍弃整个物料组，避免把已累计的前缀当成可行轨道。
				continue nextTerminal
			}
			seenRow[other.row] = true
			full = exact.Add(full, other.route.to.info.facts.ConfiguredGrossInputs[item])
			group.terminals = append(group.terminals, other)
		}
		if len(group.terminals) > 0 && exact.Cmp(full, capacity) <= 0 {
			groups = append(groups, group)
		}
	}
	return groups
}

func machineDirectRailPoint(along, cross, axis int) vector {
	if axis == 0 {
		return vector{x: float64(along), y: float64(cross)}
	}
	return vector{x: float64(cross), y: float64(along)}
}

// machineDirectRailChoices 列举所有轨线共点组合，实际装配前只按真实带长和整块外框排序。
func (b *builder) machineDirectRailChoices(ctx context.Context, f machineDirectFacts, layout machineDirectLayout, group machineDirectRailGroup, fit machineDirectPacking) []machineDirectRailChoice {
	if len(group.terminals) > 4 {
		return nil
	}
	var result []machineDirectRailChoice
	low, high := bounds(b.all)
	for axis := range 2 {
		options := make([]map[int][]machineDirectRailTap, len(group.terminals))
		for i, t := range group.terminals {
			options[i] = map[int][]machineDirectRailTap{}
			p := layout.poses[t.row]
			for n, s := range f.prototypes[t.row].slots[p.yaw] {
				dx, dy := int(math.Round(s.dx)), int(math.Round(s.dy))
				if layout.used[t.row]&(1<<n) != 0 || axis == 0 && (dx != 0 || absInt(dy) != 1) || axis == 1 && (dy != 0 || absInt(dx) != 1) {
					continue
				}
				point := p.port(s)
				for reach := 1; reach <= 3; reach++ {
					if exact.Cmp(inserterCapacityPerMinute(b.setting.InserterLv, reach), t.rate) < 0 {
						break
					}
					x, y := int(math.Round(point.x))+dx*reach, int(math.Round(point.y))+dy*reach
					if !fit.contains(vector{x: float64(x), y: float64(y)}) {
						continue
					}
					if axis == 1 {
						x, y = y, x
					}
					options[i][y] = append(options[i][y], machineDirectRailTap{n, reach, x})
				}
			}
		}
		crossMin, crossMax := fit.envelope[1], fit.envelope[3]
		if axis == 1 {
			crossMin, crossMax = fit.envelope[0], fit.envelope[2]
		}
		taps := make([]machineDirectRailTap, len(options))
		for cross := crossMin; cross <= crossMax; cross++ {
			var visit func(int)
			visit = func(index int) {
				if ctx.Err() != nil {
					return
				}
				if index < len(options) {
					for _, tap := range options[index][cross] {
						taps[index] = tap
						visit(index + 1)
					}
					return
				}
				for _, direction := range []int{1, -1} {
					start, end := taps[0].at*direction, taps[0].at*direction
					armCost := 0
					valid := true
					for i, tap := range taps {
						armCost += tap.reach
						at := direction * tap.at
						if group.producer && i > 0 && at < start {
							valid = false
							break
						}
						start, end = min(start, at), max(end, at)
					}
					if !valid {
						continue
					}
					a, c := machineDirectRailPoint(start*direction, cross, axis), machineDirectRailPoint(end*direction, cross, axis)
					if start == end && len(group.terminals) != 1 {
						continue
					}
					if !fit.contains(a) || !fit.contains(c) || !b.machineDirectFreeBelt(f.prototypes, &layout, a, c) {
						continue
					}
					width := math.Ceil(max(high.x, a.x, c.x)-min(low.x, a.x, c.x)) + 1
					height := math.Ceil(max(high.y, a.y, c.y)-min(low.y, a.y, c.y)) + 1
					cost := 8*width*height + float64(end-start+armCost)
					result = append(result, machineDirectRailChoice{
						taps: slices.Clone(taps), axis: axis, cross: cross,
						from: start * direction, to: end * direction, direction: direction, cost: cost,
					})
				}
			}
			visit(0)
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].cost < result[j].cost })
	return result
}

// buildMachineDirectRail 创建每个存活带节点和臂一次，完全通过现有平面预检才保留。
func (b *builder) buildMachineDirectRail(ctx context.Context, f machineDirectFacts, layout machineDirectLayout, group machineDirectRailGroup, choice machineDirectRailChoice) (machineDirectRail, bool) {
	for at := min(choice.from, choice.to); at <= max(choice.from, choice.to); at++ {
		point := machineDirectRailPoint(at, choice.cross, choice.axis)
		if slices.ContainsFunc(b.all, func(p *placed) bool { return surfaceIsBelt(p.record.ItemID) && p.a == point }) {
			return machineDirectRail{}, false
		}
	}
	start, end := machineDirectRailPoint(choice.from, choice.cross, choice.axis), machineDirectRailPoint(choice.to, choice.cross, choice.axis)
	b.owner = -1
	belts := b.byPath(manhattan(start, end, choice.axis == 0))
	if len(belts) == 1 {
		direction := machineDirectRailPoint(choice.direction, 0, choice.axis)
		yaw := machineDirectYaw(direction.x, direction.y)
		belts[0].record.Yaw, belts[0].record.Yaw2 = yaw, yaw
	}
	rail := machineDirectRail{choice: choice, group: group, belts: belts}
	for i, terminal := range group.terminals {
		tap := choice.taps[i]
		pose := layout.poses[terminal.row]
		slot := f.prototypes[terminal.row].slots[pose.yaw][tap.slot]
		machine := f.rows[terminal.row].line.machines[0]
		sample := belts[absInt(tap.at-choice.from)]
		machinePoint := pose.port(slot)
		beltPoint := vector{x: machinePoint.x + math.Round(slot.dx)*float64(tap.reach), y: machinePoint.y + math.Round(slot.dy)*float64(tap.reach)}
		if terminal.out {
			yaw := machineDirectYaw(slot.dx, slot.dy)
			rail.arms = append(rail.arms, b.makeMachineDirectArm(machine, sample, machinePoint, beltPoint, yaw, yaw, tap.slot, -1, tap.reach, terminal.route.edge.ItemID))
		} else {
			yaw := machineDirectYaw(-slot.dx, -slot.dy)
			rail.arms = append(rail.arms, b.makeMachineDirectArm(sample, machine, beltPoint, machinePoint, yaw, yaw, -1, tap.slot, tap.reach, terminal.route.edge.ItemID))
		}
	}
	records, _, _, err := b.records()
	plane := machineDirectPlane(ctx)
	if err == nil {
		err = plane.validateInserterGeometry(ctx, records)
	}
	if err == nil {
		err = plane.validateBeltBuildingOccupancy(ctx, records)
	}
	if err == nil {
		err = plane.validateBeltCrossings(ctx, records)
	}
	return rail, err == nil
}

// bind 为每个消费者从物理首端截至其真实取料节点，每个共享实体只在本份额累加一次。
func (rail machineDirectRail) bind() {
	var producer *placed
	if rail.group.producer {
		producer = rail.arms[0]
	}
	total := exact.Zero()
	for i, terminal := range rail.group.terminals {
		if terminal.out {
			continue
		}
		route := terminal.route
		at := absInt(rail.choice.taps[i].at - rail.choice.from)
		route.machineEnds = [2]*placed{producer, rail.arms[i]}
		route.end, route.path = rail.belts[at], slices.Clone(rail.belts[:at+1])
		if producer == nil {
			route.start, route.boundary = rail.belts[0], rail.belts[0]
			total = exact.Add(total, route.rate)
		} else {
			route.start = rail.belts[0]
		}
	}
	if producer == nil {
		head := rail.belts[0]
		head.record.Parameters = []int32{int32(rail.group.terminals[0].route.edge.ItemID), beltRateLabel(total)}
	}
}

// fitMachineDirectRails 选择真实轨道，再用原端口求解完成余下附件。局部试探写入失败时逐组回滚。
func (b *builder) fitMachineDirectRails(ctx context.Context, f machineDirectFacts, layout *machineDirectLayout, terminals []machineDirectTerminal, beltGroups map[*transportRoute][]*transportRoute, fit machineDirectPacking) (map[*transportRoute]bool, []machineDirectTerminal, []machineDirectPort, error) {
	if fit.collectionStaticChecked {
		ctx = context.WithValue(ctx, machineDirectTerminalMemoKey{}, make(map[machineDirectTerminalFactKey]machineDirectTerminalFact))
	}
	groups := machineDirectRailGroups(terminals, beltGroups, b.logistics.beltCapacity)
	if !b.machineDirectTerminalDomains(ctx, f, *layout, terminals, groups, fit) {
		if err := ctx.Err(); err != nil {
			return nil, nil, nil, err
		}
		return nil, nil, nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "固定单机布局至少有一个机口无法接入独立端点或同物料轨"}
	}
	var rails []machineDirectRail
	claimed := map[machineDirectTerminal]bool{}
	var remaining []machineDirectTerminal
	var ports []machineDirectPort
	portBudget := 850
	railBudget := 48
	var visit func(int) bool
	visit = func(groupIndex int) bool {
		if ctx.Err() != nil {
			return false
		}
		if groupIndex == len(groups) {
			remaining = remaining[:0]
			for _, t := range terminals {
				if !claimed[t] {
					remaining = append(remaining, t)
				}
			}
			ports = make([]machineDirectPort, len(remaining))
			return b.machineDirectPorts(ctx, f.rows, f.prototypes, f.storage, layout, remaining, ports, 0, &portBudget)
		}
		group := groups[groupIndex]
		for _, choice := range b.machineDirectRailChoices(ctx, f, *layout, group, fit) {
			if railBudget <= 0 || portBudget <= 0 {
				break
			}
			railBudget--
			start := len(b.all)
			rail, ok := b.buildMachineDirectRail(ctx, f, *layout, group, choice)
			if ok {
				for i, t := range group.terminals {
					layout.used[t.row] |= 1 << choice.taps[i].slot
					claimed[t] = true
				}
				rails = append(rails, rail)
				if visit(groupIndex + 1) {
					return true
				}
				rails = rails[:len(rails)-1]
				for i, t := range group.terminals {
					layout.used[t.row] &^= 1 << choice.taps[i].slot
					delete(claimed, t)
				}
			}
			b.all = b.all[:start]
		}
		return visit(groupIndex + 1)
	}
	if !visit(0) {
		if err := ctx.Err(); err != nil {
			return nil, nil, nil, err
		}
		return nil, nil, nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "单机整块的直轨、余下机口或交付箱没有可行净空"}
	}
	local := map[*transportRoute]bool{}
	for _, rail := range rails {
		rail.bind()
		for _, t := range rail.group.terminals {
			local[t.route] = true
		}
	}
	return local, remaining, ports, nil
}

// machineDirectTerminalDomains 职责：检查固定机身、交付箱位置下每个末端至少有一种可放置方式；使用：有界整块试排之前。
// 边界：在其它端点占位之前以宽松同料轨或单独末端探测。实际互斥、择位次序、试排预算及终检由原流程处理。
func (b *builder) machineDirectTerminalDomains(ctx context.Context, f machineDirectFacts, layout machineDirectLayout, terminals []machineDirectTerminal, groups []machineDirectRailGroup, fit machineDirectPacking) bool {
	railOptions := map[machineDirectTerminal]bool{}
	for _, group := range groups {
		if len(b.machineDirectRailChoices(ctx, f, layout, group, fit)) != 0 {
			for _, terminal := range group.terminals {
				railOptions[terminal] = true
			}
		}
	}
	for _, terminal := range terminals {
		if railOptions[terminal] {
			continue
		}
		probe := layout
		begin, owner := len(b.all), b.owner
		// 每根臂至多16个槽位，收货箱固定时每个生产槽至多对应一个位置及16个箱槽。
		// 临时探针只检查这一端；无冲突前缀下用上界覆盖全部原枚举。
		attempts := 16 * 16
		var port [1]machineDirectPort
		fitOne := b.machineDirectPorts(ctx, f.rows, f.prototypes, f.storage, &probe, []machineDirectTerminal{terminal}, port[:], 0, &attempts)
		b.all, b.owner = b.all[:begin], owner
		if ctx.Err() != nil || !fitOne && attempts > 0 {
			return false
		}
	}
	return true
}
