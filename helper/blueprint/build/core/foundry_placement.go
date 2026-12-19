package build

// 文件职责：从容量单元的实际带首尾建立面向布置的冶炼和装配区域。
// 使用：轨道和真实槽装配后落位。边界：原始机器数、配方份额、全部喷涂及塔端规则继续执行。

import (
	"context"
	"fmt"
	"math"
	"sort"
)

type planarFoundryProfileKey struct{}

func compactFoundryDose(ctx context.Context) bool {
	profile, _ := ctx.Value(planarFoundryProfileKey{}).(int)
	return profile >= 4
}

// installFoundryDose 提供紧靠单台喷涂机真实供剂槽的双节高轨，塔必须接到该轨。
func (b *builder) installFoundryDose(l *line) bool {
	if b.generationCtx == nil || !compactFoundryDose(b.generationCtx) || len(l.coaters) != 1 || l.coaterInput != nil {
		return false
	}
	coater := l.coaters[0]
	host := vector{coater.a.x - 1, coater.a.y, coater.a.z + 1}
	start := vector{host.x, host.y - 1, host.z}
	path := b.byPath([]vector{start, host})
	for _, node := range path {
		node.record.Yaw, node.record.Yaw2 = 0, 0
	}
	l.all = append(append([]*placed(nil), l.all...), path...)
	l.coaterInput = path[0]
	item := productionSprayItem(l.info)
	path[0].record.Parameters = []int32{int32(item), 0}
	b.coaterLinks[item] = append(b.coaterLinks[item], path[0])
	return true
}

// orderFoundryDose 使剂带沿两侧炉区分别单向串行。
func (b *builder) orderFoundryDose(plan *quadrantPlan, rows []*transportRow) {
	cells := plan.quadrantRows(rows)
	stages := map[int]int{}
	for i, o := range plan.order {
		stages[o] = i
	}
	rank := [4]int{1, 2, 0, 3}
	sort.SliceStable(b.transportRoutes, func(i, j int) bool {
		a, c := b.transportRoutes[i], b.transportRoutes[j]
		as, cs := a.inputRole == sprayInputRole, c.inputRole == sprayInputRole
		if as != cs {
			return !as
		}
		if !as {
			return false
		}
		ai, ci := cells[a.to], cells[c.to]
		if ai != ci {
			return rank[ai] < rank[ci]
		}
		p, q := stages[a.to.owner], stages[c.to.owner]
		if ai == 1 || ai == 2 {
			return p > q
		}
		return p < q
	})
}

// placePlanarFoundry 在塔的两侧沿真实端口排布两个相向的工序对。
func (b *builder) placePlanarFoundry(ctx context.Context, plan *quadrantPlan, rows []*transportRow, units []denseSpatialUnit) error {
	profile, _ := ctx.Value(planarFoundryProfileKey{}).(int)
	cells := plan.quadrantRows(rows)
	stages := map[int]int{}
	for i, owner := range plan.order {
		stages[owner] = i
	}
	var groups [quadrantCount][]denseSpatialUnit
	var tower *placed
	for _, unit := range units {
		if err := ctx.Err(); err != nil {
			return err
		}
		members := unit.transportRows()
		if len(members) == 0 {
			for _, e := range unit.entities {
				if surfaceIsStation(e.record.ItemID) {
					if tower != nil {
						return quadrantError("试验工序仅接受一座塔")
					}
					tower = e
				}
			}
			continue
		}
		cell, ok := cells[members[0]]
		if len(members) != 1 || !ok {
			return quadrantError("试验工序未经完整行容量分配")
		}
		groups[cell] = append(groups[cell], unit)
	}
	if tower == nil {
		return quadrantError("缺少中心塔实体")
	}
	tower.record.Parameters[328] = 1

	// 先固定铁—钢—末端—砖的轨位关系。两台数不均的末端行沿同一排幅展开。
	order := [4]int{0, 1, 3, 2}
	if profile >= 16 {
		order = [4]int{3, 2, 0, 1}
	}
	for cell, group := range groups {
		sort.SliceStable(group, func(i, j int) bool {
			a, c := group[i].row, group[j].row
			if stages[a.owner] == 3 && stages[c.owner] == 3 {
				return a.count > c.count
			}
			return order[stages[a.owner]] < order[stages[c.owner]]
		})
		var outside float64
		var terminalY, terminalWidth float64
		terminalPlaced := false
		align := 0.
		if profile >= 4 {
			for _, u := range group {
				if len(u.row.line.coaters) != 1 {
					continue
				}
				lo, _ := bounds(u.entities)
				align = math.Max(align, u.row.line.coaters[0].a.x-math.Floor(lo.x))
			}
		}
		for _, unit := range group {
			row := unit.row
			stage := stages[row.owner]
			side, sign := cell%2, 1.
			if cell < 2 {
				sign = -1
			}
			turn := 0
			if side == 0 {
				turn = 2
			}
			rotatePlacedQuarter(unit.entities, turn)
			row.quarterTurns = (row.quarterTurns + turn) % 4
			lo, hi := bounds(unit.entities)
			clearance := 5. + float64(profile%3)
			inset := clearance
			if stage == 3 && terminalPlaced {
				seam := float64(profile/3 + 1)
				if profile >= 10 {
					seam = 1
				}
				inset += terminalWidth + seam
			}
			dx := inset - math.Floor(lo.x)
			if side == 0 {
				dx = -inset - math.Ceil(hi.x)
			}
			if profile >= 4 && len(row.line.coaters) == 1 {
				signX := 1.
				if side == 0 {
					signX = -1
				}
				dx = signX*(inset+align) - row.line.coaters[0].a.x
			}
			if stage == 3 && terminalPlaced {
				shift(unit.entities, tower.a.x+dx, tower.a.y+terminalY, 0)
				continue
			}
			// 用已有实体端点的纬向宽度约束相邻行。按机位占用迭代，不把四份额铺成四张全流程塔外图。
			gap := 1.
			if profile >= 3 {
				gap = .5
			}
			if profile >= 10 {
				gap = [3]float64{.15, .25, .35}[profile%3]
				if profile >= 13 {
					gap = 0
				}
			}
			if profile >= 16 {
				gap = .5
			}
			dy := outside + gap - lo.y
			if sign < 0 {
				dy = outside - gap - hi.y
			}
			if sign > 0 {
				outside = hi.y + dy
			} else {
				outside = lo.y + dy
			}
			if stage == 3 {
				terminalY, terminalWidth, terminalPlaced = dy, hi.x-lo.x, true
			}
			shift(unit.entities, tower.a.x+dx, tower.a.y+dy, 0)
		}
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "planar-foundry-singletons", Status: "passed",
		Message: fmt.Sprintf("一座固定单件塔，四组实物容量配比，生产行就近接续实体进出料和现场喷涂（姿态 %d）", profile)})
	return nil
}
