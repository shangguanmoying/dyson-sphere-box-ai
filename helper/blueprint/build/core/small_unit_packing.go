package build

// 文件职责：为少量产线与物流设施保留多个可行的摆位。每个刚体可贴近已放单元的四边，
// 塔距、纬向预算和整数落点先行筛选，机器、带、分拣器及后续接线继续走公共实体校验。

import (
	"context"
	"math"
	"slices"
	"sort"
)

const smallPackingMaxUnits = 10

type smallPackingState struct {
	poses                    [smallPackingMaxUnits]neighborPose
	left, bottom, right, top int
	wire, cost               float64
}

func stationContourPackingEligible(input *PreparedInput) bool {
	r := input.request
	return (input.policy.sharedSupply || r.Density == densityDense) && !input.policy.separateBelts &&
		!input.RequiresNativeSurface() && len(r.productions) >= 2 && len(r.productions) <= smallPackingMaxUnits &&
		r.Plan.MachineCount <= 120 && !r.Setting.UseMixed && !r.Setting.EnableIntermediateBuffer && !r.Setting.EnableFlowMonitor
}

func stationHasShortThreeTrackRack(input *PreparedInput) bool {
	policy := *input.policy
	policy.sharedSupply, policy.neighborPacking, policy.groundRowGeometry = true, true, true
	for _, p := range input.request.productions {
		if p.MachineCount < 4 || shortRackPrototypes[p.MachineID] == nil {
			continue
		}
		r, err := datasetRecipeForProduction(input.dataset, p)
		if err != nil {
			continue
		}
		rack, ok := planShortMachineRack(p, r, input.request.Setting, &policy)
		if ok && rack.paired && rack.geometry.pitch < 4 && len(rack.rails) == 3 {
			return true
		}
	}
	return false
}

// packSmallUnits 同时考察留空后回填以及在已放单元左侧、下侧展开。调用前已量过四向包络和实际物流端点。
func (b *builder) packSmallUnits(ctx context.Context, blocks []neighborBlock, height int, towerGap float64) ([]neighborPose, float64, error) {
	if len(blocks) < 3 || len(blocks) > smallPackingMaxUnits {
		return nil, 0, nil
	}
	order := make([]int, len(blocks))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, c := blocks[order[i]].frames[0], blocks[order[j]].frames[0]
		return a.width*a.height > c.width*c.height
	})
	const beam = 16
	states := []smallPackingState{{}}
	for step, index := range order {
		next := make([]smallPackingState, 0, beam)
		for _, state := range states {
			if err := ctx.Err(); err != nil {
				return nil, 0, err
			}
			for turn, f := range blocks[index].frames {
				// 全部刚体同时半转后仍是等价的整数矩形装箱；后续单元的四种相对朝向均保留。
				if step == 0 && turn >= 2 {
					continue
				}
				xs, ys := []int{0}, []int{0}
				for _, prev := range order[:step] {
					p := state.poses[prev]
					old := blocks[prev].frames[p.turn]
					xs = append(xs, p.x-f.width, p.x, p.x+old.width-f.width, p.x+old.width)
					ys = append(ys, p.y-f.height, p.y, p.y+old.height-f.height, p.y+old.height)
					if blocks[index].solid != nil && blocks[prev].solid != nil {
						for _, inset := range []int{2, 5} {
							xs = append(xs, p.x-f.width+inset, p.x+old.width-inset)
							ys = append(ys, p.y-f.height+inset, p.y+old.height-inset)
						}
					}
				}
				for _, edge := range blocks[index].edges {
					p := state.poses[edge.other]
					if p.placed {
						xs = append(xs, p.x+int(math.Round(edge.remote[p.turn].x-edge.own[turn].x)))
						ys = append(ys, p.y+int(math.Round(edge.remote[p.turn].y-edge.own[turn].y)))
					}
				}
				slices.Sort(xs)
				slices.Sort(ys)
				xs, ys = slices.Compact(xs), slices.Compact(ys)
				for _, y := range ys {
					bottom, top := min(state.bottom, y), max(state.top, y+f.height)
					if top-bottom > height {
						continue
					}
					columns := xs
					if len(f.towers) > 0 {
						columns = smallTowerGapColumns(xs, y, f, blocks, state.poses[:], order[:step], towerGap)
					}
					for _, x := range columns {
						left, right := min(state.left, x), max(state.right, x+f.width)
						w, h := right-left, top-bottom
						if len(next) == beam && float64(w*h) > next[beam-1].cost {
							continue
						}
						candidate := neighborPose{x, y, turn, true}
						if !smallPlacementFits(blocks, &state, order[:step], index, candidate, towerGap) {
							continue
						}
						wire := state.wire
						for _, edge := range blocks[index].edges {
							other := state.poses[edge.other]
							if !other.placed {
								continue
							}
							a, c := edge.own[turn], edge.remote[other.turn]
							wire += edge.weight * (math.Abs(float64(x-other.x)+a.x-c.x) + math.Abs(float64(y-other.y)+a.y-c.y))
						}
						aspect := float64(max(w, h)) / float64(min(w, h))
						cost := b.policy.shape.packingCost(float64(w*h), aspect, wire)
						at := sort.Search(len(next), func(i int) bool { return next[i].cost > cost })
						if at >= beam {
							continue
						}
						s := state
						s.left, s.bottom, s.right, s.top, s.wire, s.cost = left, bottom, right, top, wire, cost
						s.poses[index] = candidate
						if len(next) < beam {
							next = append(next, smallPackingState{})
						}
						copy(next[at+1:], next[at:])
						next[at] = s
					}
				}
			}
		}
		if len(next) == 0 {
			return nil, 0, nil
		}
		states = next
	}
	best := states[0]
	poses := slices.Clone(best.poses[:len(blocks)])
	for i := range poses {
		poses[i].x -= best.left
		poses[i].y -= best.bottom
	}
	return poses, best.cost, nil
}

// smallTowerGapColumns 职责：为当前摆位行补充塔间净距圆两侧的最邻近整格列；
// 使用：轮廓边缘靠拢的试排；边界：仍须逐塔核对净距并检查实体轮廓，碰撞规则不变。
func smallTowerGapColumns(columns []int, y int, frame neighborFrame, blocks []neighborBlock, poses []neighborPose, fixed []int, gap float64) []int {
	var added []int
	for _, index := range fixed {
		p := poses[index]
		for _, a := range frame.towers {
			for _, c := range blocks[index].frames[p.turn].towers {
				dy := float64(y-p.y) + a.y - c.y
				if math.Abs(dy) >= gap {
					continue
				}
				dx := math.Sqrt(gap*gap - dy*dy)
				center := float64(p.x) + c.x - a.x
				added = append(added, int(math.Floor(center-dx)), int(math.Ceil(center+dx)))
			}
		}
	}
	if len(added) == 0 {
		return columns
	}
	added = append(added, columns...)
	slices.Sort(added)
	return slices.Compact(added)
}

// smallPlacementFits 检查已放刚体的离散外框和所有真实塔中心，允许不同高度单元就近填空。
func smallPlacementFits(blocks []neighborBlock, state *smallPackingState, placed []int, moving int, p neighborPose, gap float64) bool {
	frame := blocks[moving].frames[p.turn]
	for _, index := range placed {
		prev := state.poses[index]
		other := blocks[index].frames[prev.turn]
		if p.x < prev.x+other.width && prev.x < p.x+frame.width && p.y < prev.y+other.height && prev.y < p.y+frame.height {
			first, second := blocks[moving].solid, blocks[index].solid
			if first == nil || second == nil || periodicPackingOverlap(first[p.turn], second[prev.turn],
				p.x-int(frame.low.x), p.y-int(frame.low.y), prev.x-int(other.low.x), prev.y-int(other.low.y), planarGridLength) {
				return false
			}
		}
		for _, a := range frame.towers {
			for _, c := range other.towers {
				dx, dy := float64(p.x-prev.x)+a.x-c.x, float64(p.y-prev.y)+a.y-c.y
				if dx*dx+dy*dy < gap*gap {
					return false
				}
			}
		}
	}
	return true
}
