package build

// 铁、钢和砖各保留独立满载半排，两侧主装配使用同一根产供轨。
// 入口与喷涂沿用四单元的实体分配，只有相向半排的实物几何变化。
import (
	"context"
	"math"
	"slices"

	"DysonSphereBox/utils/exact"
)

const foundrySharedTaps = 34

type foundrySharedFurnacePortsKey struct{}

func canPlaceSharedFoundry(input *PreparedInput, plan *quadrantPlan) bool {
	if plan == nil || len(plan.order) != 4 || input.request.Setting.StationInputPilerLevel > 1 {
		return false
	}
	for _, owner := range plan.order[:3] {
		recipe, err := datasetRecipeForProduction(input.dataset, input.request.productions[owner])
		production := input.request.productions[owner]
		if err != nil || production.MachineType != 1 || len(recipe.Items) != 1 || len(recipe.Results) != 1 {
			return false
		}
		for _, counts := range plan.counts[owner] {
			if len(counts) != 1 || counts[0] < 4 {
				return false
			}
		}
	}
	if input.request.productions[plan.sink].MachineType != 2 {
		return false
	}
	counts := plan.counts[plan.sink]
	for pair := 0; pair < quadrantCount; pair += 2 {
		if len(counts[pair]) != 1 || len(counts[pair+1]) != 2 ||
			counts[pair][0] != counts[pair+1][0] || counts[pair+1][1] != 1 {
			return false
		}
	}
	return true
}

func (b *builder) sharedFoundryFurnacePorts(ctx context.Context, row *transportRow, cell int) (machineInserterPlan, error) {
	plan, _ := ctx.Value(quadrantPlanKey{}).(*quadrantPlan)
	if plan == nil || row.info.MachineType != 1 || len(row.recipe.Items) != 1 || len(row.recipe.Results) != 1 {
		return machineInserterPlan{}, quadrantError("相向半排采用单进单出的原额定单排炉")
	}
	feed := row
	if row.owner == plan.order[0] {
		if len(row.outputs) != 1 || row.outputs[0].to == nil || row.outputs[0].to.owner != plan.order[1] {
			return machineInserterPlan{}, quadrantError("相向铁炉缺少独占的短钢炉边")
		}
		feed = row.outputs[0].to
	}
	main, _ := foundryConsumptionOverflow(feed, plan.sink)
	if main == nil {
		return machineInserterPlan{}, quadrantError("相向半排缺少装配主份额")
	}
	target, valid := b.foundryTapTerminalPorts(main.to.info, main.to.recipe, cell%2 == 0)
	slot := slices.Index(main.to.recipe.Items, main.edge.ItemID)
	if !valid || slot < 0 {
		return machineInserterPlan{}, quadrantError("相向半排缺少合法装配双侧")
	}
	// The assembler turns to face the same cargo direction on the shared rail.
	north := !target.inputs[slot].top
	input := machineInserterPort{top: north, reach: 1, slots: []int{1}}
	output := machineInserterPort{top: !north, reach: 1, slots: []int{1}}
	bottom := 1
	if row.owner == plan.order[0] {
		input = machineInserterPort{top: !north, reach: 2, slots: []int{2}}
		bottom = 0
		if north {
			bottom = 2
		}
	}
	ports := machineInserterPlan{bottom: bottom, layers: 1,
		inputs: []machineInserterPort{input}, outputs: []machineInserterPort{output}}
	return ports, machineInserterPlanError(row.info, row.recipe, b.setting, ports)
}

type sharedFoundryPlacement struct {
	aisle, seam, assemblerPitch, auxiliaryY float64
	auxiliaryTurn                           int
}

func (b *builder) placeSharedFoundryStrips(ctx context.Context, strips [quadrantCount]foundationStrip, tower *placed, units []denseSpatialUnit) error {
	pose := sharedFoundryPlacement{aisle: 2, seam: .4, assemblerPitch: 3.3, auxiliaryY: -4.75, auxiliaryTurn: 3}
	if b.policy.density == densityDense {
		pose.auxiliaryTurn = 1
	} else if usesFoundryPrototypePitch(ctx) {
		// 普通侧的反向补量机取外侧整格中心，再按真实带路重新接线。
		pose.auxiliaryY = math.Floor(pose.auxiliaryY)
	}
	for cell := range strips {
		s := &strips[cell]
		if s.iron.row == nil || s.steel.row == nil || s.brick.row == nil || len(s.terminal) != 1+cell%2 {
			return quadrantError("相向炉半排需要完整炉芯、装配主排和成对余量行")
		}
		slices.SortStableFunc(s.terminal, func(a, c denseSpatialUnit) int { return c.row.count - a.row.count })
		pitch := pose.assemblerPitch
		if usesFoundryPrototypePitch(ctx) {
			var err error
			pitch, err = foundryPrototypePitch(s.terminal[0].row.line.machines[0])
			if err != nil {
				return err
			}
			pitch += float64(b.setting.extraSpace(s.terminal[0].row.info.MachineType))
		}
		if !phaseFoundryTerminal(*s, pitch) {
			return quadrantError("主排无法移动全部真实取放锚")
		}
		terminal := &s.terminal[0]
		rotatePlacedQuarter(terminal.entities, 2)
		terminal.row.quarterTurns = 2
		first := terminal.row.line.machines[0].a
		shift(terminal.entities, -first.x, -first.y, 0)
		for _, supplier := range []*denseSpatialUnit{&s.steel, &s.brick} {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := b.dockFoundrySharedTap(supplier, terminal); err != nil {
				return err
			}
		}
		if err := placeFoundryCoreIron(*s, s.steel.row.line.machines[0].a.y > 0, 2); err != nil {
			return err
		}
		// Cargo tracks are already live. Any further move must carry all rows
		// and both sets of shared arm anchors as one module.
		for _, u := range foundrySharedModuleUnits(*s) {
			for j := range units {
				if units[j].row == u.row {
					units[j].entities = u.entities
					break
				}
			}
		}
	}

	for pair := range quadrantCount / 2 {
		var block []*placed
		var rows []*transportRow
		for half := 0; half < 2; half++ {
			s := strips[2*pair+half]
			var body []*placed
			for _, unit := range foundrySharedModuleUnits(s)[:4] {
				body = append(body, unit.entities...)
				rows = append(rows, unit.row)
				if half == 0 {
					unit.row.quarterTurns = (unit.row.quarterTurns + 2) % 4
				}
			}
			if half == 0 {
				rotatePlacedQuarter(body, 2)
			}
			lo, hi := bounds(body)
			dx := -pose.aisle*.5 - hi.x
			if half == 1 {
				dx = pose.aisle*.5 - lo.x
			}
			shift(body, dx, 0, 0)
			block = append(block, body...)
		}
		aux := strips[2*pair+1].terminal[1]
		rotatePlacedQuarter(aux.entities, pose.auxiliaryTurn)
		aux.row.quarterTurns = pose.auxiliaryTurn
		lo, hi := bounds(aux.entities)
		shift(aux.entities, -(lo.x+hi.x)*.5, pose.auxiliaryY-(lo.y+hi.y)*.5, 0)
		block = append(block, aux.entities...)
		rows = append(rows, aux.row)
		if pair == 1 {
			rotatePlacedQuarter(block, 2)
			for _, row := range rows {
				row.quarterTurns = (row.quarterTurns + 2) % 4
			}
		}
		lo, hi = bounds(block)
		dy := -pose.seam - hi.y
		if pair == 1 {
			dy = pose.seam - lo.y
		}
		shift(block, tower.a.x, tower.a.y+dy, 0)
	}
	return nil
}

func foundrySharedModuleUnits(s foundationStrip) []denseSpatialUnit {
	return append([]denseSpatialUnit{s.iron, s.steel, s.brick}, s.terminal...)
}

// A main assembly pickup has enough upstream producers for the cumulative
// take and the additional physical lead required by the independent banks.
func sharedFoundryRequiredPuts(count int, totalTake, feed materialRate) int {
	return min(count, rateCeilCount(exact.MustQuo(totalTake, feed))+2)
}
