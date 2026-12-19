package build

import (
	"context"
	"slices"
)

type mallStarterPhase struct {
	layout     machineDirectLayout
	phase      machineDirectSeamOffsets
	prototypes []machineDirectPrototype
}

// mallStarterPhases 仅在原有槽网格种子旁移动小组成员。短臂必须同时满足两端满载和原有最小跨度。
func mallStarterPhases(ctx context.Context, seeds []machineDirectLayout, prototypes []machineDirectPrototype, wires []machineDirectWire, setting Setting) []mallStarterPhase {
	if len(wires) == 0 || len(prototypes) > 4 {
		return nil
	}
	var candidates []mallStarterPhase
	catalog:=make(machineDirectPhaseCatalog,len(prototypes))
	seen := map[[machineDirectMaxRows][2]int]bool{}
	for _, seed := range seeds[:min(8, len(seeds))] {
		var visit func(int, int, machineDirectSeamOffsets)
		visit = func(row, changes int, offsets machineDirectSeamOffsets) {
			if ctx.Err() != nil {
				return
			}
			if row == len(prototypes) {
				if changes == 0 {
					return
				}
				layout := seed
				var key [machineDirectMaxRows][2]int
				for i, p := range layout.poses[:len(prototypes)] {
					key[i] = [2]int{4*(p.x-layout.poses[0].x) + int(offsets[i][0]), 4*(p.y-layout.poses[0].y) + int(offsets[i][1])}
				}
				if seen[key] {
					return
				}
				seen[key] = true
				protos := slices.Clone(prototypes)
				for i := range protos {
					protos[i] = catalog.shifted(i,prototypes[i],offsets[i])
				}
				for i, p := range layout.poses[:len(protos)] {
					if machineDirectClash(protos, layout.poses, i, p) {
						return
					}
				}
				machineDirectMatch(&layout, protos, wires, setting)
				if layout.direct <= seed.direct {
					return
				}
				layout.area = machineDirectBodyArea(layout, protos)
				candidates = append(candidates, mallStarterPhase{layout, offsets, protos})
				return
			}
			visit(row+1, changes, offsets)
			if row == 0 || changes == 2 {
				return
			}
			for _, shift := range []machineDirectOffset{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-2, 0}, {2, 0}, {0, -2}, {0, 2}, {-3, 0}, {3, 0}, {0, -3}, {0, 3}} {
				offsets[row] = shift
				visit(row+1, changes+1, offsets)
			}
		}
		visit(0, 0, machineDirectSeamOffsets{})
	}
	slices.SortStableFunc(candidates, func(a, c mallStarterPhase) int {
		if a.layout.direct != c.layout.direct {
			return c.layout.direct - a.layout.direct
		}
		if a.layout.area != c.layout.area {
			return a.layout.area - c.layout.area
		}
		return 0
	})
	return candidates[:min(12, len(candidates))]
}
