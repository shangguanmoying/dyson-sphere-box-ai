package build

// 文件职责是从料轨、实体轮廓和塔口尺寸导出闭合板的相对布局。
// 同一块可在最终球面按现有规则逐项拒绝和回退。

import "math"

// normalizeClosedStripPart 将一个已经合成的局部机排放在自身包络原点。
func normalizeClosedStripPart(unit stripUnit) vector {
	low, high := bounds(unit.entities)
	shift(unit.entities, -low.x, -low.y, 0)
	return vector{x: high.x - low.x, y: high.y - low.y}
}

// placeClosedStripBoard 在终端域南侧共享炉列，东侧以化工和余料门收口。
// 炉列前端对准钛晶石工序末座，塔心由原生最远地面短接点和单格通廊定位。
func placeClosedStripBoard(board stripClosedBoard, towers []stripTower, weave bool) error {
	terminal := normalizeClosedStripPart(board.terminal)
	normalizeClosedStripPart(board.chemical)
	furnace := normalizeClosedStripPart(board.smelter)
	crystalEnd, furnaceFirst, chemicalEnd := math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, p := range board.terminal.entities {
		if p.record.RecipeID == 26 {
			crystalEnd = max(crystalEnd, p.a.x)
		}
	}
	for _, p := range board.smelter.entities {
		if p.record.RecipeID > 0 {
			furnaceFirst = min(furnaceFirst, p.a.x)
		}
	}
	for _, p := range board.chemical.entities {
		if p.record.RecipeID > 0 {
			chemicalEnd = max(chemicalEnd, p.a.x)
		}
	}
	if !finitePositive(crystalEnd) || !finitePositive(furnaceFirst) || !finitePositive(chemicalEnd) || len(towers) != 2 {
		return stripFactoryError("闭合板缺少实物排位尺寸")
	}
	radial := denseStationOuter(vector{}, 10).x
	const aisle = 1.
	smelterX, smelterY := math.Floor(crystalEnd-furnaceFirst), -math.Ceil(furnace.y)-aisle
	chemX, chemY := math.Ceil(terminal.x)+aisle, aisle
	eastTowerX := chemX + math.Floor(radial/2)
	westTowerX := radial
	gateAdvance := 0.
	if weave {
		// 三个四分之一格压缩炉列与终端之间的通廊。门与终端向通廊两侧靠拢。
		gateAdvance = 3 * aisle / 4
		shift(board.terminal.entities, 0, -gateAdvance, 0)
		// 半格相位允许炉外塔槽错开两条钛石轨，副产段沿右侧已空出的通道北移。
		chemX -= aisle / 2
		chemY += 2 * aisle
		westTowerX += aisle / 2
	}
	shift(board.smelter.entities, smelterX, smelterY, 0)
	if weave {
		for _, p := range board.smelter.ports {
			if p.item != 1143 || !p.input {
				continue
			}
			// 把炉组剂头转向西侧实际塔口。原剂轨、两个喷涂宿主和坡带保持连接。
			if p.tip.output != p.inner || p.tip.a.z != 0 || p.inner.a.z != 0 {
				return stripFactoryError("炉组剂口缺少可转向的相邻地面带")
			}
			p.tip.a = p.inner.a
			p.tip.a.x -= 1.2
			p.tip.b = p.tip.a
			p.tip.record.Yaw, p.tip.record.Yaw2 = 90, 90
		}
	}
	shift(board.chemical.entities, chemX, chemY, 0)
	gates := [2]vector{
		{x: math.Ceil(smelterX + furnace.x + .8), y: smelterY + math.Floor(radial/2) + gateAdvance},
		{x: chemX + math.Round(chemicalEnd), y: chemY - math.Floor(radial/2)},
	}
	for i, p := range gates {
		turn := 3 - 2*i
		rotatePlacedQuarter(board.gates[i].entities, turn)
		shift(board.gates[i].entities, p.x, p.y, 0)
	}
	y := -radial - aisle
	shift([]*placed{towers[0].tower}, westTowerX, y, 0)
	shift([]*placed{towers[1].tower}, eastTowerX, y, 0)
	// 两座塔既保留原版塔距，又保持短接端点朝各自供应侧开放。
	if math.Abs(towers[0].tower.a.x-towers[1].tower.a.x) < 25.2 {
		return stripFactoryError("闭合板的塔位低于数值预检间距")
	}
	return nil
}
