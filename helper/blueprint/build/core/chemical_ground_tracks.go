package build

// 文件职责：为两侧各有四个实际槽位的化工厂生成同向共带行，以及三原料配方绕到另侧的独立原料带。

import (
	"math"
	"slices"
)

func centralRackSlot(slots []rackSlot) rackSlot {
	best := slots[0]
	for _, slot := range slots[1:] {
		if math.Abs(slot.x) < math.Abs(best.x) {
			best = slot
		}
	}
	return best
}

// centralRackTriplet 选择最靠近机器中线的三个连续槽，保持原型横向顺序。
func centralRackTriplet(slots []rackSlot) []rackSlot {
	if math.Abs(slots[0].x) > math.Abs(slots[3].x) {
		return slots[1:]
	}
	return slots[:3]
}

// buildRackOuterFeed 把两排的外侧取料臂接到同一条首尾相连的 U 形地面带，货物先经过南排再经过北排。
func (b *builder) buildRackOuterFeed(g *shortRackGeometry, count, end int, northY float64, position func(int) (int, int, float64, float64), subdivisions int, spray bool) ([]*placed, [2][]*placed) {
	ys := [2]float64{math.Floor(g.outerSlots[0].y) - 1, northY + math.Ceil(g.outerSlots[1].y) + 1}
	var tracks, lookups [2][]*placed
	for side := range 2 {
		anchors := make([]bool, end*subdivisions+1)
		if spray && side == 0 {
			for x := 0; x <= min(end, 4); x++ {
				anchors[x*subdivisions] = true
			}
		}
		for i := side; i < count; i += 2 {
			_, _, x, _ := position(i)
			anchors[int(math.Round((x+g.outerSlots[side].x)*float64(subdivisions)))] = true
		}
		tracks[side], lookups[side] = b.groundTrackNodes(anchors, ys[side], b.standardTrackStep(), subdivisions)
	}
	reverse(tracks[1])
	slices.Reverse(tracks[1])
	// 最外列机器的原型包络在 end 之前，回弯再向外一格，逐段净空随后由公共几何核验。
	right := float64(end + 1)
	points := manhattan(vector{x: right, y: ys[0]}, vector{x: right, y: ys[1]}, false)
	if usesCasimirSectionFit(b.generationCtx) && g.hasProductEnd {
		points = fittedReturnBend(right, ys)
	}
	bend := b.byPath(points)
	connect(tracks[0][len(tracks[0])-1], bend[0])
	connect(bend[len(bend)-1], tracks[1][0])
	track := append(tracks[0], bend...)
	return append(track, tracks[1]...), lookups
}
