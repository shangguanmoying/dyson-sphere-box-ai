package build

// 文件职责：普通单件地基单元把钢与砖的主带直接对齐到末端双侧取料。保留原有源份额和真实喷涂。

import (
	"context"
	"math"
	"sort"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// 两种相向双轨布局的装配相同，供剂分别从两列的首端或尾端进入。
const (
	foundryAdjacentTracks        = 23
	foundryReverseAdjacentTracks = 24
)

type foundationTapMirrorKey struct{}

func foundationTracks(ctx context.Context) (active, reverse bool) {
	if ctx == nil {
		return false, false
	}
	profile, ok := ctx.Value(planarFoundryProfileKey{}).(int)
	if !ok {
		return false, false
	}
	return usesFoundryCore(ctx) || profile+1 == foundryAdjacentTracks || profile+1 == foundryReverseAdjacentTracks, profile+1 == foundryReverseAdjacentTracks
}

// orderFoundationDose 让紧邻的两列剂带各贯穿一次，沿同侧依真实炉行次序串接。
func (b *builder) orderFoundationDose(plan *quadrantPlan, rows []*transportRow, reverse bool) {
	cells := plan.quadrantRows(rows)
	stages := map[int]int{}
	for i, owner := range plan.order {
		stages[owner] = i
	}
	rank := [quadrantCount]int{0, 1, 3, 2}
	position := func(r *transportRoute) int {
		cell := cells[r.to]
		stage := stages[r.to.owner]
		if cell%2 == 0 {
			stage = 2 - stage
		}
		order := rank[cell]*3 + stage
		if reverse {
			return -order
		}
		return order
	}
	sort.SliceStable(b.transportRoutes, func(i, j int) bool {
		a, c := b.transportRoutes[i], b.transportRoutes[j]
		sprayA := a.inputRole == sprayInputRole && a.to != nil
		sprayC := c.inputRole == sprayInputRole && c.to != nil
		if sprayA != sprayC {
			return !sprayA
		}
		if !sprayA {
			return false
		}
		return position(a) < position(c)
	})
}

// buildFoundationRow 令同对单元旋转后仍把同种材料留在同一侧。
func (b *builder) buildFoundationRow(row *transportRow, branch bool, cells map[*transportRow]int) (*line, error) {
	cell, ok := cells[row]
	if ok && row.info.MachineType == 1 && foundryTrackProfile(b.generationCtx) == foundrySharedTaps {
		original := b.generationCtx
		ports, err := b.sharedFoundryFurnacePorts(original, row, cell)
		if err != nil {
			return nil, err
		}
		b.generationCtx = context.WithValue(original, foundrySharedFurnacePortsKey{}, ports)
		defer func() { b.generationCtx = original }()
		return b.buildBranchAssemblyLine(row, branch)
	}
	if !ok || cell%2 == 1 {
		return b.buildBranchAssemblyLine(row, branch)
	}
	original := b.generationCtx
	b.generationCtx = context.WithValue(original, foundationTapMirrorKey{}, true)
	defer func() { b.generationCtx = original }()
	return b.buildBranchAssemblyLine(row, branch)
}

// foundationTapAssemblerPorts 让最高流量原料独占一侧近轨，其余料和产物沿另一侧。
func (b *builder) foundationTapAssemblerPorts(p productionLine, r quant.Recipe) (machineInserterPlan, bool) {
	if active, _ := foundationTracks(b.generationCtx); !active || p.MachineType != 2 || productionSprayItem(p) != 0 || len(r.Items) != 2 || len(r.Results) != 1 {
		return machineInserterPlan{}, false
	}
	rates, _, err := machineInserterRates(p, r)
	if err != nil {
		return machineInserterPlan{}, false
	}
	heavy := 0
	if exact.Cmp(rates[1], rates[0]) > 0 {
		heavy = 1
	}
	if foundryTrackProfile(b.generationCtx) == foundrySharedTaps {
		mirrored, _ := b.generationCtx.Value(foundationTapMirrorKey{}).(bool)
		return b.foundryTapTerminalPorts(p, r, mirrored)
	}
	if mirrored, _ := b.generationCtx.Value(foundationTapMirrorKey{}).(bool); mirrored {
		heavy = 1 - heavy
	}
	ports := machineInserterPlan{bottom: 2, layers: 1, inputs: make([]machineInserterPort, 2), outputs: []machineInserterPort{
		{reach: 2, slots: []int{2}},
	}}
	ports.inputs[1-heavy] = machineInserterPort{reach: 1, slots: []int{1}}
	ports.inputs[heavy] = machineInserterPort{top: true, reach: 1, slots: []int{1}}
	if machineInserterPlanError(p, r, b.setting, ports) != nil {
		return machineInserterPlan{}, false
	}
	return ports, true
}

// orderFoundationTrunk 把少量分拨留给独立过滤臂，大份额留在连续的同一主轨。
// 只处理原配方相同物品、全部进入无喷涂地基设备的真实内边。
func (b *builder) orderFoundationTrunk(row *transportRow) {
	if active, _ := foundationTracks(b.generationCtx); !active || len(row.outputs) < 2 || len(row.recipe.Results) != 1 {
		return
	}
	item := row.recipe.Results[0]
	if !b.canContinueOutputTrunk(row, item) {
		return
	}
	for _, route := range row.outputs {
		if route.from != row || route.to == nil || route.to.info.MachineType != 2 || len(route.to.recipe.Items) != 2 ||
			route.edge.ItemID != item || route.edge.FlowKind != "internal" || route.inputRole != recipeInputRole ||
			productionSprayItem(route.to.info) != 0 || route.priorityInput != nil || len(route.directArms) != 0 {
			return
		}
	}
	sort.SliceStable(row.outputs, func(i, j int) bool { return exact.Cmp(row.outputs[i].rate, row.outputs[j].rate) < 0 })
}

type foundationStrip struct {
	iron, steel, brick denseSpatialUnit
	terminal           []denseSpatialUnit
}

// foundationTapPlacement 按实际出货与取货锚点在同一刚体侧拼接生产排，保留原料和供剂独立端。
func (b *builder) foundationTapPlacement(ctx context.Context, plan *quadrantPlan, rows []*transportRow, units []denseSpatialUnit) error {
	cells := plan.quadrantRows(rows)
	var strips [quadrantCount]foundationStrip
	var tower *placed
	for _, u := range units {
		if len(u.transportRows()) == 0 {
			for _, p := range u.entities {
				if surfaceIsStation(p.record.ItemID) {
					if tower != nil {
						return quadrantError("末端轨只接受一座实塔")
					}
					tower = p
				}
			}
			continue
		}
		row := u.row
		cell, ok := cells[row]
		if !ok || len(u.transportRows()) != 1 {
			return quadrantError("缺少独立实体行或容量归属")
		}
		s := &strips[cell]
		switch row.owner {
		case plan.order[0]:
			s.iron = u
		case plan.order[1]:
			s.steel = u
		case plan.order[2]:
			s.brick = u
		case plan.sink:
			s.terminal = append(s.terminal, u)
		}
	}
	if tower == nil {
		return quadrantError("末端轨缺少实塔")
	}
	if foundryTrackProfile(ctx) == foundrySharedTaps {
		return b.placeSharedFoundryStrips(ctx, strips, tower, units)
	}
	rowsMicro := 0
	// 在共同空间中尝试四个局部带模块。左右列反向，以独立入带接续真实塔。
	for cell, s := range strips {
		if err := ctx.Err(); err != nil {
			return err
		}
		if s.iron.row == nil || s.steel.row == nil || s.brick.row == nil || len(s.terminal) < 1 || len(s.terminal) > 2 {
			return quadrantError("不完整的末端轨组合")
		}
		minX, minY, maxX, maxY, err := dockFoundationStrip(ctx, s, usesFoundryCore(ctx))
		if err != nil {
			return err
		}
		full := append([]denseSpatialUnit{s.iron, s.steel, s.brick}, s.terminal...)
		east, north := cell%2 == 1, cell >= 2

		// 局部轨尺度以其实际轮廓确定。模块整体锁定，不靠跨全场寻路反转物料。
		rails := []*placed{}
		for _, u := range full {
			rails = append(rails, u.entities...)
		}
		if !east {
			rotatePlacedQuarter(rails, 2)
			for _, u := range full {
				u.row.quarterTurns = (u.row.quarterTurns + 2) % 4
			}
			minX, maxX, minY, maxY = -maxX, -minX, -maxY, -minY
		}
		shoulder, seam := 2.5, 0.5
		// 单排临塔输入不可复用双排轨前的净空。
		if usesFoundryCore(ctx) && (!s.iron.row.line.sprayStreetShared || !s.steel.row.line.sprayStreetShared) {
			shoulder = 3.5
		}
		dx := shoulder - minX
		if !east {
			dx = -shoulder - maxX
		}
		dy := seam - minY
		if !north {
			dy = -seam - maxY
		}
		shift(rails, tower.a.x+dx, tower.a.y+dy, 0)
		if len(s.terminal) > 1 {
			// 同对立面之间是补量机位，较靠近两个源的侧取口。
			shift(s.terminal[1].entities, -2, 1, 0)
		}
		rowsMicro += len(s.terminal)
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "foundation-adjacent-material-taps", Status: "passed",
		Message: "钢砖分别接入末端两侧，补量机布局保留原有钢砖分拨份额与现场喷涂"})
	if rowsMicro < 4 {
		return quadrantError("末端行数量有误")
	}
	return nil
}

// dockFoundationStrip 先以真实末端双轨摆定主装配，再把上下两个熔炼净产物端头对到同侧。
func dockFoundationStrip(ctx context.Context, s foundationStrip, compactCore bool) (float64, float64, float64, float64, error) {
	sort.SliceStable(s.terminal, func(i, j int) bool { return s.terminal[i].row.count > s.terminal[j].row.count })
	main := s.terminal[0]
	low, _ := bounds(main.entities)
	shift(main.entities, -math.Floor(low.x), 0, 0)
	if len(s.terminal) > 1 {
		mini := s.terminal[1]
		_, high := bounds(mini.entities)
		shift(mini.entities, -math.Ceil(high.x)-1, 0, 0)
	}
	terminalLow, terminalHigh := bounds(main.entities)
	northEntry := math.Inf(-1)
	for _, item := range main.row.recipe.Items {
		entry := main.row.inputEndpoint(item, recipeInputRole)
		if entry == nil {
			return 0, 0, 0, 0, quadrantError("末端缺少经过装配的真实取料口")
		}
		northEntry = math.Max(northEntry, entry.a.y)
	}
	for _, origin := range []denseSpatialUnit{s.steel, s.brick} {
		row := origin.row
		item := row.recipe.Results[0]
		entry := main.row.inputEndpoint(item, recipeInputRole)
		if entry == nil {
			return 0, 0, 0, 0, quadrantError("地基双侧需有实物原料头")
		}
		var source *placed
		for _, r := range row.outputs {
			if r.to == main.row && r.edge.ItemID == item {
				source = r.start
			}
		}
		if source == nil {
			return 0, 0, 0, 0, quadrantError("缺少本单元的大份额实物出料")
		}
		originLow, originHigh := bounds(origin.entities)
		const gap = 0.5
		dy := terminalLow.y - originHigh.y - gap
		if entry.a.y == northEntry {
			dy = terminalHigh.y - originLow.y + gap
		}
		dx := math.Floor(terminalLow.x) - math.Floor(originLow.x)
		shift(origin.entities, dx, dy, 0)
	}
	// 铁与钢采用已存在的两条物料轨和喷涂口，仅随整排移动。
	if compactCore {
		north := s.steel.row.line.machines[0].a.y > s.brick.row.line.machines[0].a.y
		gap := 1.
		if usesFoundryPairedDose(ctx) {
			gap = 2
		}
		if err := placeFoundryCoreIron(s, north, gap); err != nil {
			return 0, 0, 0, 0, err
		}
	} else if s.iron.row != nil {
		l, h := bounds(s.steel.entities)
		lo, hi := bounds(s.iron.entities)
		ironY := l.y - hi.y - 1
		if s.steel.row.line.machines[0].a.y > s.brick.row.line.machines[0].a.y {
			ironY = h.y - lo.y + 1
		}
		dx := math.Floor(l.x) - math.Floor(lo.x)
		if len(s.iron.row.line.coaters) == 1 && len(s.steel.row.line.coaters) == 1 {
			dx = s.steel.row.line.coaters[0].a.x - s.iron.row.line.coaters[0].a.x
		}
		shift(s.iron.entities, dx, ironY, 0)
	}
	all := append(append([]*placed{}, s.steel.entities...), s.brick.entities...)
	all = append(all, s.iron.entities...)
	for _, u := range s.terminal {
		all = append(all, u.entities...)
	}
	lo, hi := bounds(all)
	return lo.x, lo.y, hi.x, hi.y, nil
}
