package build

// 文件职责：用真实运输端点形成有界工序单元，再复用普通几何装箱及全图布线。
// 边界：同一实体只归一个刚体。只改变排布顺序及相对位置，完整喷涂、容量、连接与守恒规则照常执行。

import (
	"context"
	"fmt"
	"math"
	"sort"

	"DysonSphereBox/utils/exact"
)

type stationHubModulesKey struct{}
type stationHubCoatedKey struct{}

func stationHubModules(ctx context.Context) bool {
	enabled, _ := ctx.Value(stationHubModulesKey{}).(bool)
	return enabled
}

func stationHubCoated(ctx context.Context) bool {
	enabled, _ := ctx.Value(stationHubCoatedKey{}).(bool)
	return enabled
}

// prioritizeStationHubs 保持既有普通候选，确保高品类任务的正规窗口包含有限的归组规格。
func prioritizeStationHubs(specs []StationCandidateSpec) []StationCandidateSpec {
	result := make([]StationCandidateSpec, 0, len(specs))
	for _, wanted := range []bool{true, false} {
		for _, spec := range specs {
			if spec.HubModules == wanted {
				result = append(result, spec)
			}
		}
	}
	return result
}

// stationHubEligible 标识多工序普通布局，附件和特殊运力继续由各自候选负责。
func stationHubEligible(input *PreparedInput) bool {
	req := input.request
	return stationGroundModuleZone(input) && (req.Mode == 3 || req.Mode == 4) &&
		len(req.productions) >= 4 && !req.Setting.UseMixed && !req.Setting.EnableIntermediateBuffer &&
		!req.Setting.EnableFlowMonitor && len(req.Plan.Leftovers) == 0 && !input.policy.separateBelts &&
		(req.SurfaceLayout == nil || !req.SurfaceLayout.polarRoot)
}

type hubUnit struct {
	towers, machines int
	mall             bool
	area             float64
}

type hubRelation struct {
	a, b   int
	weight float64
}

// hubTerminalOwners 标识最终交付及其两个低流量加工层候选。具体负载仍由实际容量行筛选。
func (b *builder) hubTerminalOwners() map[int]int {
	nodes := map[string]int{}
	for _, n := range b.flowGraph.Nodes {
		if n.Kind == "production" {
			nodes[n.ID] = n.ProductionIndex
		}
	}
	depth := map[int]int{}
	for _, e := range b.flowGraph.Edges {
		if owner, ok := nodes[e.SourceNodeID]; ok && e.FlowKind == "target-output" {
			depth[owner] = 0
		}
	}
	for distance := 1; distance <= 2; distance++ {
		for _, e := range b.flowGraph.Edges {
			from, producer := nodes[e.SourceNodeID]
			to, consumer := nodes[e.TargetNodeID]
			d, known := depth[to]
			if _, already := depth[from]; !already && producer && consumer && known && d == distance-1 {
				depth[from] = distance
			}
		}
	}
	return depth
}

// hubPartition 以有界稳定归并缩小跨区割边。低流量小终端在存在实际共用原料或内部连接时优先同组。
func hubPartition(units []hubUnit, relations []hubRelation) [][]int {
	type group struct {
		members          []int
		towers, machines int
		area             float64
	}
	groups := make([]group, len(units))
	parent := make([]int, len(units))
	for i, unit := range units {
		groups[i] = group{[]int{i}, unit.towers, unit.machines, unit.area}
		parent[i] = i
	}
	// 每一轮重算当前组之间的总联系。多条小品类、短段共料的联系不会被一条高流量带盖过。
	for {
		cuts := map[[2]int]float64{}
		for _, link := range relations {
			a, b := parent[link.a], parent[link.b]
			if a != b {
				cuts[[2]int{min(a, b), max(a, b)}] += link.weight
			}
		}
		best := [2]int{-1, -1}
		bestValue := 0.
		for key, weight := range cuts {
			a, b := groups[key[0]], groups[key[1]]
			if len(a.members)+len(b.members) > 6 || a.towers+b.towers > 1 ||
				a.machines+b.machines > 36 || a.area+b.area > 900 {
				continue
			}
			value := weight / math.Sqrt(float64(len(a.members)+len(b.members)))
			if value > bestValue+1e-9 || math.Abs(value-bestValue) <= 1e-9 && (best[0] < 0 || key[0] < best[0] || key[0] == best[0] && key[1] < best[1]) {
				best, bestValue = key, value
			}
		}
		if best[0] < 0 {
			break
		}
		a, b := &groups[best[0]], &groups[best[1]]
		a.members = append(a.members, b.members...)
		a.towers += b.towers
		a.machines += b.machines
		a.area += b.area
		for _, i := range b.members {
			parent[i] = best[0]
		}
		b.members = nil
	}
	result := make([][]int, 0, len(groups))
	for _, group := range groups {
		if len(group.members) > 0 {
			sort.Ints(group.members)
			result = append(result, group.members)
		}
	}
	return result
}

// groupStationHubs 派生实际物料邻接，包括塔带、入料串供、供剂与中间品。不按参考坐标归组。
func (b *builder) groupStationHubs(ctx context.Context, units []denseSpatialUnit, height float64) ([]denseSpatialUnit, error) {
	if !stationHubModules(ctx) || len(units) < 4 || len(units) > 256 {
		return units, nil
	}
	view := make([]hubUnit, len(units))
	owner := make(map[*placed]int, len(b.all))
	limit := exact.MustQuo(b.logistics.beltCapacity, exact.Int(8))
	frontier := b.hubTerminalOwners()
	for i, u := range units {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		l, h := bounds(u.entities)
		view[i].area = math.Max(1, (h.x-l.x+1)*(h.y-l.y+1))
		for _, p := range u.entities {
			owner[p] = i
			if surfaceIsStation(p.record.ItemID) {
				view[i].towers++
			}
			if p.record.RecipeID > 0 {
				view[i].machines++
			}
		}
		rows := u.transportRows()
		view[i].mall = len(rows) > 0 && view[i].machines > 0 && view[i].machines <= 3
		for _, row := range rows {
			// 小额终端配方按真实设备数和配置产率识别，避免把主要供货线和低量尾端一起拆碎。
			view[i].mall = view[i].mall && row.info.Capacity != nil && exact.Cmp(exact.Mul(row.info.facts.SingleMachineOutput, exact.Int(int64(row.count))), limit) <= 0
			_, near := frontier[row.owner]
			view[i].mall = view[i].mall && near
		}
	}
	relations := []hubRelation{}
	for _, r := range b.transportRoutingRoutes() {
		end := r.end
		if end == nil && r.to != nil {
			end = r.to.inputEndpoint(r.edge.ItemID, r.inputRole)
		}
		a, hasA := owner[r.transportSource()]
		c, hasC := owner[end]
		if !hasA || !hasC || a == c || !exact.IsPositive(r.rate) {
			continue
		}
		weight := 4 + math.Sqrt(exact.Float64(r.rate))/4
		if r.inputRole == sprayInputRole {
			weight *= .75
		}
		if r.from != nil && r.to != nil {
			weight *= 1.35
			if view[a].mall && view[c].mall {
				weight *= 1.6
			}
		}
		relations = append(relations, hubRelation{a, c, weight})
	}
	partitions := hubPartition(view, relations)
	result := make([]denseSpatialUnit, 0, len(units))
	committed, mesh, mall := 0, 0, 0
	// 局部组在整数工作格上量相对位置。后续仍对整组作普通原生球面定位和终检。
	local := context.WithValue(ctx, densityPolarRootKey{}, false)
	for _, indices := range partitions {
		if len(indices) == 1 {
			result = append(result, units[indices[0]])
			continue
		}
		parts := make([]denseSpatialUnit, 0, len(indices))
		portable := true
		for _, i := range indices {
			u := units[i]
			portable = portable && u.buffer == nil
			parts = append(parts, u)
		}
		if !portable {
			result = append(result, parts...)
			continue
		}
		ok, err := b.placeNeighborUnits(local, parts, min(32, height))
		if err != nil {
			return nil, err
		}
		if !ok {
			result = append(result, parts...)
			continue
		}
		var merged denseSpatialUnit
		for _, u := range parts {
			merged.entities = append(merged.entities, u.entities...)
			merged.rows = append(merged.rows, u.transportRows()...)
			merged.ports = append(merged.ports, u.ports...)
		}
		committed++
		mesh += len(parts)
		for _, i := range indices {
			if view[i].mall {
				mall++
			}
		}
		result = append(result, merged)
	}
	if committed == 0 {
		return units, nil
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "station-hub-module-placement", Status: "passed",
		Message: fmt.Sprintf("%d个真实刚体工序组吸收%d个局部单元，其中%d个低流量小机组；按航线两端、共享料轨及供剂实际端口归组，完整规范路线随后继续接线", committed, mesh, mall)})
	return result, nil
}
