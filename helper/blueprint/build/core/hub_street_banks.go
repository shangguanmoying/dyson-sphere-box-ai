package build

// 文件职责：为高流量生产街道排布两列完整机排。
// 使用：街道组装在全场落位之前按候选策略搜索；边界：中央接线通道保持完整，实体轮廓和端口净空检查通过后才提交位置。

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"slices"
)

// placeHubStreetBanks 职责：搜索实际端口接近的对向机排；使用：高流量生产街道装配；边界：不能拆分刚体，摆位失败恢复原坐标。
func (b *builder) placeHubStreetBanks(ctx context.Context, units []denseSpatialUnit, plan *hubStreetPlan, height float64) (bool, error) {
	initial := b.rememberNeighborPlacement(units)
	frames := make([][2]neighborFrame, len(units))
	index := map[*placed]int{}
	longest := 0
	for i, unit := range units {
		for _, node := range unit.entities {
			index[node] = i
		}
		for f := 0; f < 2; f++ {
			lo, hi := bounds(unit.entities)
			lx, ly := math.Floor(lo.x), math.Floor(lo.y)
			frames[i][f] = neighborFrame{
				low: vector{x: lx, y: ly}, width: int(math.Ceil(hi.x)-lx) + 1, height: int(math.Ceil(hi.y)-ly) + 1,
			}
			longest = max(longest, frames[i][f].width)
			rotatePlacedQuarter(unit.entities, 2)
		}
	}
	type joint struct {
		source, consumer int
		first, last      [2]vector
	}
	var joints []joint
	for _, r := range b.transportRoutingRoutes() {
		u, from := index[r.start]
		v, to := index[r.end]
		if !from || !to || u == v {
			continue
		}
		if !plan.local[r] {
			continue
		}
		link := joint{source: u, consumer: v}
		for f := range 2 {
			start, end := denseRotateVector(r.start.a, f*2), denseRotateVector(r.end.a, f*2)
			link.first[f] = vector{x: start.x - frames[u][f].low.x, y: start.y - frames[u][f].low.y}
			link.last[f] = vector{x: end.x - frames[v][f].low.x, y: end.y - frames[v][f].low.y}
		}
		joints = append(joints, link)
	}
	if len(joints) == 0 {
		return false, nil
	}
	type bankItem struct{ unit, facing int }
	const seam = 5
	rowGap := 2
	if plan.compactBanks {
		// 轮廓已包含每排的实体带口，同侧机排可以只留一格，中央走廊仍保留五格用于独立接线。
		rowGap = 1
	}
	evaluate := func(order []bankItem, cut int, poses []neighborPose) float64 {
		west, east, top, y := 0, 0, 0, 0
		for i, option := range order {
			f := frames[option.unit][option.facing]
			if i == cut {
				y = 0
			}
			x := seam
			if i < cut {
				x = -f.width
				west = max(west, f.width)
			} else {
				east = max(east, f.width)
			}
			poses[option.unit] = neighborPose{x: x, y: y, turn: option.facing * 2, placed: true}
			top = max(top, y+f.height)
			y += f.height + rowGap
		}
		if float64(top) > height {
			return math.Inf(1)
		}
		wire := 0.
		for _, j := range joints {
			a, c := poses[j.source], poses[j.consumer]
			first, last := j.first[a.turn/2], j.last[c.turn/2]
			wire += math.Abs(float64(a.x-c.x)+first.x-last.x) + math.Abs(float64(a.y-c.y)+first.y-last.y)
		}
		return float64((west+east+seam)*top)/float64(max(10, longest)) + 2.5*wire
	}
	type solution struct {
		order []bankItem
		cut   int
		cost  float64
	}
	best := solution{cost: math.Inf(1)}
	n := len(units)
	work := make([]neighborPose, n)
	rng := rand.New(rand.NewSource(0))
	for start := 0; start < 12; start++ {
		order := make([]bankItem, n)
		for i := range order {
			order[i] = bankItem{i, rng.Intn(2)}
		}
		rng.Shuffle(n, func(i, j int) { order[i], order[j] = order[j], order[i] })
		cut := n / 2
		current := evaluate(order, cut, work)
		for step := 0; step < 320; step++ {
			if step%32 == 0 {
				if err := ctx.Err(); err != nil {
					initial.restore(b)
					return false, err
				}
			}
			if current < best.cost {
				best = solution{slices.Clone(order), cut, current}
			}
			i, j := rng.Intn(n), rng.Intn(n)
			newCut := cut
			change := rng.Intn(3)
			switch change {
			case 0:
				order[i], order[j] = order[j], order[i]
			case 1:
				order[i].facing = 1 - order[i].facing
			default:
				newCut = min(n-1, max(1, cut+2*rng.Intn(2)-1))
			}
			trial := evaluate(order, newCut, work)
			temperature := 10 * (1 - float64(step)/320)
			if trial < current || trial < math.Inf(1) && rng.Float64() < math.Exp((current-trial)/temperature) {
				cut, current = newCut, trial
				continue
			}
			switch change {
			case 0:
				order[i], order[j] = order[j], order[i]
			case 1:
				order[i].facing = 1 - order[i].facing
			}
		}
	}
	if best.order == nil {
		initial.restore(b)
		return false, nil
	}
	evaluate(best.order, best.cut, work)
	pack := &packingIndex{dense: b.policy.density == densityDense && !compactProcessActive(ctx), cells: map[[3]int][]int{}}
	for i, unit := range units {
		pose := work[i]
		frame := frames[i][pose.turn/2]
		rotatePlacedQuarter(unit.entities, pose.turn)
		shape, err := b.denseSpatialContour(ctx, unit, pose.turn)
		if err != nil {
			initial.restore(b)
			return false, err
		}
		dx, dy := float64(pose.x)-frame.low.x, float64(pose.y)-frame.low.y
		if !pack.fits(ctx, shape, dx, dy) {
			initial.restore(b)
			return false, ctx.Err()
		}
		pack.register(shape, dx, dy)
		shift(unit.entities, dx, dy, 0)
		for _, row := range unit.transportRows() {
			row.quarterTurns = (row.quarterTurns + pose.turn) % 4
		}
	}
	if plan.compactBanks {
		b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "hub-bank-spacing", Status: "passed",
			Message: fmt.Sprintf("生产街道初始落位同侧机排留%d格，中央接线走廊%d格；已按实体轮廓核对各排净空", rowGap, seam)})
	}
	return true, nil
}
