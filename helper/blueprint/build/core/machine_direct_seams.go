package build

// 文件职责：从已找到的整块单机种子派生相邻行列缩缝，重用实际槽与机器盒。

import (
	"context"
	"math"
	"slices"
)

type machineDirectOffset [2]int8
type machineDirectSeamOffsets [machineDirectMaxRows]machineDirectOffset

func (offset machineDirectOffset) point() vector {
	return vector{x: float64(offset[0]) / 4, y: float64(offset[1]) / 4}
}

// offsetMachineDirectPrototype 对所选候选建立独立端口和碰撞盒，原型缓存保持只读。
func offsetMachineDirectPrototype(proto machineDirectPrototype, offset machineDirectOffset) machineDirectPrototype {
	delta := offset.point()
	if delta == (vector{}) {
		return proto
	}
	for yaw := range proto.slots {
		proto.slots[yaw] = slices.Clone(proto.slots[yaw])
		for i := range proto.slots[yaw] {
			proto.slots[yaw][i].x += delta.x
			proto.slots[yaw][i].y += delta.y
		}
		proto.boxes[yaw] = slices.Clone(proto.boxes[yaw])
		for i := range proto.boxes[yaw] {
			proto.boxes[yaw][i].Center[0] += delta.x * planarGridLength
			proto.boxes[yaw][i].Center[2] += delta.y * planarGridLength
		}
	}
	return proto
}

// machineDirectPhaseCatalog 在一次原型序列搜索中复用相同分数格位移后的只读槽和盒。
// 不含机器位置、可用槽掩码或布局结论，跨候选的实体身份仍须重建。
type machineDirectPhaseCatalog []map[machineDirectOffset]machineDirectPrototype

func (cache machineDirectPhaseCatalog) shifted(index int,base machineDirectPrototype,delta machineDirectOffset) machineDirectPrototype {
	if delta==(machineDirectOffset{}) {return base}
	if cache[index]==nil {cache[index]=make(map[machineDirectOffset]machineDirectPrototype)}
	if saved,ok:=cache[index][delta];ok{return saved}
	value:=offsetMachineDirectPrototype(base,delta)
	cache[index][delta]=value
	return value
}

func (spec MachineDirectSpec) validSeams(count int) bool {
	if spec.PackedCollection && count >= machineDirectMaxRows {
		return false
	}
	for i, offset := range spec.Seams {
		for _, quarter := range offset {
			if quarter < -2 || quarter > 2 || quarter != 0 && (!spec.PackedCollection || i > count) {
				return false
			}
		}
	}
	return true
}

func machineDirectSeamAxis(positions [machineDirectMaxRows][3]int, count, axis int) [][machineDirectMaxRows]int8 {
	var coordinates []int
	for _, p := range positions[:count] {
		if !slices.Contains(coordinates, p[axis]) {
			coordinates = append(coordinates, p[axis])
		}
	}
	slices.Sort(coordinates)
	shifts := make([][machineDirectMaxRows]int8, 1)
	for _, seam := range coordinates[1:] {
		for quarter := int8(1); quarter <= 4; quarter++ {
			var offsets [machineDirectMaxRows]int8
			for i, p := range positions[:count] {
				if p[axis] >= seam {
					offsets[i] = -quarter
				}
			}
			shifts = append(shifts, offsets)
		}
	}
	return shifts
}

type machineDirectSeamRank struct {
	spec         MachineDirectSpec
	area, linked int
	cost         float64
}

// refineMachineDirectSeams 不启动新的束搜索，只收缩候选已有的相邻行列缝。直递减少的几何交给原策略。
func (b *builder) refineMachineDirectSeams(ctx context.Context, facts machineDirectFacts, wires []machineDirectWire, seed MachineDirectSpec) []MachineDirectSpec {
	count := len(facts.rows)
	if count < 3 || !seed.PackedCollection || count >= machineDirectMaxRows {
		return nil
	}
	positions := seed.Positions
	positions[count] = seed.Collection
	prototypes := append(slices.Clone(facts.prototypes), facts.storage)
	physical := append(slices.Clone(wires), machineDirectWire{from: -1})
	for _, route := range b.transportRoutes {
		if route.edge.FlowKind == "target-output" && route.from != nil {
			physical[len(wires)] = machineDirectWire{from: facts.names[route.from], to: count, route: route}
			break
		}
	}
	if physical[len(wires)].from < 0 {
		return nil
	}
	baseline := machineDirectLayout{}
	for i, p := range positions[:count+1] {
		baseline.poses[i] = machineDirectPose{p[0], p[1], p[2], true}
	}
	machineDirectMatch(&baseline, prototypes, physical, b.setting)
	if baseline.links[len(wires)].reach == 0 {
		return nil
	}
	baseArea, _, _ := machineDirectSeamBounds(baseline, prototypes)
	var ranked []machineDirectSeamRank
	xSeams,ySeams:=machineDirectSeamAxis(positions,count+1,0),machineDirectSeamAxis(positions,count+1,1)
	catalog:=make(machineDirectPhaseCatalog,len(prototypes))
	shifted:=slices.Clone(prototypes)
	for _, x := range xSeams {
		if ctx.Err() != nil {
			return nil
		}
		for _, y := range ySeams {
			layout, updated := baseline, seed
			for i, p := range positions[:count+1] {
				dx, dy := int(math.Round(float64(x[i])/4)), int(math.Round(float64(y[i])/4))
				offset := machineDirectOffset{x[i] - int8(4*dx), y[i] - int8(4*dy)}
				p[0], p[1] = p[0]+dx, p[1]+dy
				if i == count {
					updated.Collection = p
				} else {
					updated.Positions[i] = p
				}
				updated.Seams[i] = offset
				shifted[i] = catalog.shifted(i,prototypes[i],offset)
				layout.poses[i] = machineDirectPose{p[0], p[1], p[2], true}
			}
			area, low, high := machineDirectSeamBounds(layout, shifted)
			if area >= baseArea {
				continue
			}
			clash := false
			for i, pose := range layout.poses[:count+1] {
				if machineDirectClash(shifted, layout.poses, i, pose) {
					clash = true
					break
				}
			}
			if clash {
				continue
			}
			machineDirectMatch(&layout, shifted, physical, b.setting)
			if layout.direct < baseline.direct || layout.links[len(wires)].reach == 0 {
				continue
			}
			updated.Envelope = [4]int{int(math.Floor(low[0])), int(math.Floor(low[1])), int(math.Ceil(high[0])), int(math.Ceil(high[1]))}
			ranked = append(ranked, machineDirectSeamRank{updated, area, layout.direct, layout.armCost})
		}
	}
	slices.SortStableFunc(ranked, func(a, c machineDirectSeamRank) int {
		if a.area != c.area {
			return a.area - c.area
		}
		if a.linked != c.linked {
			return c.linked - a.linked
		}
		if a.cost < c.cost {
			return -1
		}
		if a.cost > c.cost {
			return 1
		}
		return 0
	})
	var out []MachineDirectSpec
	for _, p := range ranked[:min(8, len(ranked))] {
		out = append(out, p.spec)
	}
	return out
}

func machineDirectSeamBounds(layout machineDirectLayout, prototypes []machineDirectPrototype) (int, [2]float64, [2]float64) {
	lo := [2]float64{math.Inf(1), math.Inf(1)}
	hi := [2]float64{math.Inf(-1), math.Inf(-1)}
	for i, pose := range layout.poses[:len(prototypes)] {
		for _, prototype := range prototypes[i].boxes[pose.yaw] {
			a, c := pose.box(prototype).Bounds()
			for j, axis := range []int{0, 2} {
				lo[j], hi[j] = min(lo[j], a[axis]/planarGridLength), max(hi[j], c[axis]/planarGridLength)
			}
		}
	}
	return (int(math.Ceil(hi[0]-lo[0]-1e-8)) + 1) * (int(math.Ceil(hi[1]-lo[1]-1e-8)) + 1), lo, hi
}
