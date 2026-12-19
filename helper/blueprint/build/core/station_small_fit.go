package build

// 文件职责：在小型塔厂的已验证单纬带内重排真实径向塔口。
// 使用：已存在独立塔黑盒规格的局部精修；边界：所有带、缓存和设施仍参加完整装配及物理证明。

import (
	"context"
	"fmt"
	"math"
	"sort"

	"DysonSphereBox/helper/blueprint"
)

// permitsSmallStationFit 职责：检查有限轮廓试排的有效输入；使用：派生和装配规格；边界：显式选区只允许赤道环，极向狭窄原生轮廓留给既有布局。
func (spec StationCandidateSpec) permitsSmallStationFit(req Request) bool {
	layout := req.SurfaceLayout
	if layout == nil {
		return false
	}
	selected, hasZone := densityLatitudeSelectionFor(layout.LatitudeZone)
	automatic := layout.Mode == "autoTropic" && !hasZone
	equator := layout.Mode == "explicitTropic" && hasZone && selected.tier == 1
	return spec.Kind == "blackbox" &&
		(req.Mode == 3 || req.Mode == 4) && req.Plan.MachineCount <= smallStationSupplyRefineMaxMachines &&
		(automatic || equator) &&
		!spec.RowPacking && !spec.Street && !spec.HubModules && !spec.Quadrants &&
		!spec.ContourPacking && !spec.MaterialOrder && !spec.ProductionPacking.ProcessCells
}

// StationSmallFitRefinements 职责：从已验证的小型多塔布局派生有限的靠拢试排；使用：生成精修与原成品比较。
// 边界：基线需是小型单区多塔布局，试排仍调用原装配和完整校验。
func (snapshot VerifiedSnapshot) StationSmallFitRefinements(spec StationCandidateSpec) []StationCandidateSpec {
	g := snapshot.geometry.data
	if g == nil || snapshot.validation.data == nil || snapshot.validation.data.geometry != g || spec.SmallStationFit ||
		g.evidence == nil || len(g.document.Areas) != 1 || !spec.permitsSmallStationFit(g.request) ||
		g.evidence.polarFrame == nil && !spec.ProductionPacking.ShortBelts {
		return nil
	}
	towers, err := StationCandidateTowerCount(snapshot.geometry)
	if err != nil || towers < 2 || towers > 3 {
		return nil
	}
	result := make([]StationCandidateSpec, 0, 12)
	spec.SmallStationFit, spec.NearbyInputPorts = true, true
	for rank := range 12 {
		spec.SmallStationFitRank = rank
		result = append(result, spec)
	}
	return result
}

// compactSmallStationTowers 职责：将单个塔及径向带一起试平移和旋转；使用：初排与正式布线之间。
// 边界：已短接到生产块的塔保持原位，旋转后仍保留原槽位，最终建造盒及真实球面间距继续终检。
func (b *builder) compactSmallStationTowers(ctx context.Context, rank int) error {
	turn, position := rank%4, rank/4
	indices := map[*placed]int{}
	var units []denseSpatialUnit
	for _, link := range b.stationLinks {
		if len(link.path) != 2 {
			return noSmallStationFit(0)
		}
		index, ok := indices[link.tower]
		if !ok {
			index = len(units)
			indices[link.tower] = index
			units = append(units, denseSpatialUnit{entities: []*placed{link.tower}})
		}
		unit := &units[index]
		unit.entities = append(unit.entities, link.head, link.path[0], link.path[1])
		unit.ports = append(unit.ports, denseStreetPort{item: link.item, input: link.output, head: link.head, inner: link.path[0]})
	}
	if len(units) < 2 || len(units) > 3 {
		return noSmallStationFit(0)
	}
	type trial struct {
		unit       int
		delta      vector
		area, wire float64
	}
	var feasible []trial
	for i, unit := range units {
		members := map[*placed]bool{}
		for _, entity := range unit.entities {
			members[entity] = true
		}
		fixed, connected := []*placed{}, false
		for _, entity := range b.all {
			if !members[entity] {
				fixed = append(fixed, entity)
			}
			for _, linked := range []*placed{entity.input, entity.output} {
				if linked != nil && members[linked] != members[entity] {
					connected = true
				}
			}
		}
		if connected || len(fixed) == 0 {
			continue
		}
		fixedContour, err := b.denseSpatialContour(ctx, denseSpatialUnit{entities: fixed}, 0)
		if err != nil {
			return err
		}
		index := &denseCompactIndex{dense: b.policy.density == densityDense, entries: make([]denseCompactIndexEntry, 2)}
		index.replace(0, fixedContour)
		fixedPoints := map[*placed]bool{}
		for _, entity := range fixed {
			fixedPoints[entity] = true
		}
		wires := b.denseSpatialUnitWires(unit, fixedPoints)
		flo, fhi := bounds(fixed)
		pivot := unit.entities[0].a
		err = func() error {
			initial := make([]placementPose, 0, len(unit.entities))
			for _, p := range unit.entities {
				initial = append(initial, placementPose{p, p.a, p.b, p.densityCargo.relative, p.record.Yaw, p.record.Yaw2})
			}
			defer func() {
				for _, pose := range initial {
					p := pose.node
					p.a, p.b, p.densityCargo.relative = pose.a, pose.b, pose.cargo
					p.record.Yaw, p.record.Yaw2 = pose.yaw, pose.yaw2
				}
			}()
			spinSmallStationTower(unit.entities, pivot, turn)
			contour, err := b.denseSpatialContour(ctx, unit, 0)
			if err != nil {
				return err
			}
			index.replace(1, contour)
			lo, hi := bounds(unit.entities)
			for dy := -8; dy <= 8; dy++ {
				for dx := -8; dx <= 8; dx++ {
					if err := ctx.Err(); err != nil {
						return err
					}
					if dx == 0 && dy == 0 && turn == 0 {
						continue
					}
					d := vector{x: float64(dx), y: float64(dy)}
					if frame := b.polarFrame; frame != nil &&
						(lo.y+d.y < 0 || hi.y+d.y >= float64(frame.height) || lo.x+d.x < 0 || hi.x+d.x >= frame.longitudeLimit()) {
						continue
					}
					if !smallStationPlacementClear(unit.entities[0], indices, d, b.polarFrame) || !index.fits(ctx, 1, contour, d.x, d.y) {
						continue
					}
					_, area := b.denseCompactObjective(
						vector{x: math.Min(flo.x, lo.x+d.x), y: math.Min(flo.y, lo.y+d.y)},
						vector{x: math.Max(fhi.x, hi.x+d.x), y: math.Max(fhi.y, hi.y+d.y)})
					wire := denseSpatialWireCost(wires, d.x, d.y)
					feasible = append(feasible, trial{unit: i, delta: d, area: area, wire: wire})
				}
			}
			return nil
		}()
		if err != nil {
			return err
		}
	}
	sort.SliceStable(feasible, func(i, j int) bool {
		a, c := feasible[i], feasible[j]
		if a.area != c.area {
			return a.area < c.area
		}
		return a.wire < c.wire
	})
	if position >= len(feasible) {
		return noSmallStationFit(len(feasible))
	}
	fit := feasible[position]
	spinSmallStationTower(units[fit.unit].entities, units[fit.unit].entities[0].a, turn)
	shift(units[fit.unit].entities, fit.delta.x, fit.delta.y, 0)
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "station-local-fit", Status: "passed", Message: fmt.Sprintf("试排塔位%d，转向%d度，平移(%g,%g)格；本朝向有%d项位移通过轮廓预检", fit.unit+1, turn*90, fit.delta.x, fit.delta.y, len(feasible))})
	return nil
}

// noSmallStationFit 职责：记录指定试排序号没有独立塔位；使用：枚举的单项装配；边界：没有几何可供终检。
func noSmallStationFit(count int) error {
	return &blueprint.Error{Code: "GEN_I_DENSITY_EQUIVALENT", Message: fmt.Sprintf("近端物流塔此朝向只找到%d项轮廓可行位移", count)}
}

// spinSmallStationTower 职责：以塔中心旋转塔和所有径向带；使用：轮廓试排；边界：保持塔口编号、带高与连接。
func spinSmallStationTower(entities []*placed, pivot vector, turn int) {
	if turn == 0 {
		return
	}
	shift(entities, -pivot.x, -pivot.y, 0)
	scale := entities[0].nativeUnitScale
	if scale > 0 {
		for _, p := range entities {
			p.a.x, p.b.x = p.a.x/scale, p.b.x/scale
		}
	}
	rotatePlacedQuarter(entities, turn)
	if scale > 0 {
		for _, p := range entities {
			p.a.x, p.b.x = p.a.x*scale, p.b.x*scale
		}
	}
	shift(entities, pivot.x, pivot.y, 0)
}

// smallStationPlacementClear 职责：筛除达不到塔距的试排位置；使用：有原生坐标时比较真实世界点，否则按赤道格距。
// 边界：最终编码锚点与全部实体间距还须由现有规则复核。
func smallStationPlacementClear(tower *placed, all map[*placed]int, d vector, frame *densePolarFrame) bool {
	for other := range all {
		if tower == other {
			continue
		}
		limit := float64(surfaceStationDistanceLimit(tower.record.ItemID, other.record.ItemID))
		if frame != nil {
			diff := frame.world(vector{tower.a.x + d.x, tower.a.y + d.y, tower.a.z}, 0).Sub(frame.world(other.a, 0))
			if diff.Dot(diff) < limit {
				return false
			}
			continue
		}
		x := (tower.a.x + d.x - other.a.x) * planarGridLength
		y := (tower.a.y + d.y - other.a.y) * planarGridLength
		if x*x+y*y < limit {
			return false
		}
	}
	return true
}
