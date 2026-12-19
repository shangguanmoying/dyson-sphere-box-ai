package build

// 文件职责：按联产和外供的真实规范份额组织闭合生产区。

import (
	"fmt"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// validateCasimirCoatedSerial 保留每行自己的喷涂机，并要求同一剂种的共享供剂实体。
// 同级喷点可能在首个实际喷涂机消耗，故供剂能力必须由同一物理料带覆盖整组。
func (b *builder) validateCasimirCoatedSerial(group *denseMaterialNetwork, supply map[*transportRow]*denseStationSprayGroup, alive map[*placed]bool) error {
	fail := func(reason string) error {
		return &blueprint.Error{Code: "GEN_E_SPRAY_ORDER", Message: "连续喷涂轨：" + reason}
	}
	if len(group.rows) < 2 || len(group.tracks) != len(group.rows) || b.denseStationSprayNetwork == nil || !b.denseStationSprayNetwork.committed {
		return fail("缺少真实共同供剂")
	}
	base := group.rows[0]
	shared := supply[base]
	if shared == nil || exact.Cmp(shared.maximum, b.logistics.beltCapacity) > 0 {
		return fail("供剂配置毛流没有同一条实际带的容量证明")
	}
	for i, row := range group.rows {
		if row.owner != base.owner || row.info.IncreasePoints != base.info.IncreasePoints ||
			row.info.IncreaseLv != base.info.IncreaseLv || productionSprayItem(row.info) == 0 ||
			row.line == nil || supply[row] != shared {
			return fail("串轨需要同配方喷涂规格和连续供剂")
		}
		hosts := map[vector]bool{}
		for _, p := range group.tracks[i] {
			if alive[p] {
				hosts[p.a] = true
			}
		}
		found := 0
		for _, coat := range row.line.coaters {
			if alive[coat] && coat.record.ItemID == 2313 && hosts[coat.a] {
				found++
			}
		}
		if found != 1 {
			return fail("每条串供消费轨须有一台实际同料喷涂机")
		}
	}
	return nil
}

type casimirTracksKey struct{}
type casimirRowRegionsKey struct{}
type casimirTracksPlan struct {
	regions int
	supply  priorityAllocation
}

func casimirTracks(input *PreparedInput) (casimirTracksPlan, bool) {
	req := input.request
	if req.Mode != 4 || !req.Setting.NeedCoaterNet || req.Setting.StationInputPilerLevel > 1 ||
		len(req.Plan.Leftovers) != 0 || len(req.productions) < 3 {
		return casimirTracksPlan{}, false
	}
	priorities := priorityFactoryPlan(input)
	if len(priorities) != 1 {
		return casimirTracksPlan{}, false
	}
	for _, p := range req.productions {
		if p.Capacity == nil || p.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad ||
			!exact.Equal(p.facts.ExactMachineCount, exact.Int(int64(p.MachineCount))) {
			return casimirTracksPlan{}, false
		}
		r, err := datasetRecipeForProduction(input.dataset, p)
		if err != nil || recipeHasMachineRecycle(r) {
			return casimirTracksPlan{}, false
		}
	}
	for regions := 2; regions <= 5; regions++ {
		valid := true
		for _, p := range req.productions {
			valid = valid && p.MachineCount >= regions && p.MachineCount%regions == 0
		}
		if valid {
			return casimirTracksPlan{regions, priorities[0]}, true
		}
	}
	if req.Plan.MachineCount <= 64 {
		return casimirTracksPlan{1, priorities[0]}, true
	}
	return casimirTracksPlan{}, false
}

// verifyCasimirTracksZone 检查每区先消化全部联产份额，再由独立进口线路补足。
// 行在交界处可以包含多台机器，其共享路径由真实优先门规则另行验证。
func verifyCasimirTracksZone(graph *quant.FlowGraph, rows []*transportRow, parts []transportRowAllocation, supply priorityAllocation) error {
	local, imports := map[int]materialRate{}, map[int]materialRate{}
	for _, part := range parts {
		switch part.edge {
		case supply.localEdge:
			local[part.to] = exact.Add(local[part.to], part.rate)
		case supply.importEdge:
			imports[part.to] = exact.Add(imports[part.to], part.rate)
		}
	}
	left := edgeAmount(graph.Edges[supply.localEdge])
	for i, row := range rows {
		if row.owner != supply.owner {
			continue
		}
		demand := exact.Mul(exact.Int(int64(row.count)), supply.perMachine)
		own := exact.Min(left, demand)
		if !exact.Equal(local[i], own) || !exact.Equal(imports[i], exact.Sub(demand, own)) {
			return refineryPairError(fmt.Sprintf("区内物料%d第%d行来源份额未按毛能力闭合", supply.item, i))
		}
		left = exact.Max(exact.Zero(), exact.Sub(left, own))
	}
	if exact.IsPositive(left) {
		return refineryPairError("区内联产未完全接入实际消费行")
	}
	return nil
}

func casimirSupplyRegions(rows []*transportRow, count int) (map[*transportRow]int, bool) {
	ids, ok := refineryCellRowIndex(rows, count)
	if !ok {
		return nil, false
	}
	result := make(map[*transportRow]int, len(rows))
	for i, row := range rows {
		result[row] = ids[i]
	}
	return result, true
}
