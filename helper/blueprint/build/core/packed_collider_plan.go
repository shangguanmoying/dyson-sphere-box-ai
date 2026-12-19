package build

// 文件职责：按可信配方、整数设备与单件塔口容量决定是否加入实体集装候选。

import (
	"slices"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

const packedColliderKind = "production-stations-packed-collider"

// compactPackedColliderKind 标识已验证的紧凑实体布局，使用相同的纯料容量资格和终检。
const compactPackedColliderKind = "production-stations-packed-collider-compact"

const (
	packedOre               = 1001
	packedIron              = 1101
	packedHeavy             = 1121
	packedProduct           = 1127
	packedDose              = 1143
	packedContainer         = 1206
	packedPiler             = 2040
	packedPortCapacity      = 1800
	packedDemandPerCollider = 150
	packedCollidersPerPort  = packedPortCapacity / packedDemandPerCollider
	packedCollidersPerUnit  = 2 * packedCollidersPerPort
)

type packedColliderPlan struct {
	collider, furnace             productionLine
	colliderRecipe, furnaceRecipe quant.Recipe
	colliderOwner, furnaceOwner   int
}

func planPackedColliders(input *PreparedInput) (packedColliderPlan, bool) {
	var p packedColliderPlan
	req := input.request
	s := req.Setting
	if req.Mode != 4 || !stationGroundModuleZone(input) || (req.SurfaceLayout != nil && req.SurfaceLayout.polarRoot) ||
		input.policy.separateBelts || s.BeltLv != 3 || s.InserterLv != 4 || s.StationInputPilerLevel > 1 || s.UseMixed ||
		!s.NeedCoaterNet || s.EnableFlowMonitor || s.EnableIntermediateBuffer || s.RequestStationWarpers ||
		len(req.productions) != 2 || len(req.Plan.Leftovers) != 0 || len(req.Plan.Targets) != 1 ||
		req.Plan.Targets[0].ItemID != packedProduct || s.ColliderOtherSpace != 0 {
		return p, false
	}
	for owner, production := range req.productions {
		if production.Capacity == nil || production.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad ||
			production.IncreasePoints != 4 || production.ProductionMode != 1 ||
			!exact.Equal(production.facts.ExactMachineCount, exact.Int(int64(production.MachineCount))) {
			return p, false
		}
		recipe, err := datasetRecipeForProduction(input.dataset, production)
		if err != nil {
			return p, false
		}
		switch {
		case production.MachineID == 2310 && recipe.ID == 104:
			p.collider, p.colliderRecipe, p.colliderOwner = production, recipe, owner
		case production.MachineID == 2319 && recipe.ID == 1:
			p.furnace, p.furnaceRecipe, p.furnaceOwner = production, recipe, owner
		default:
			return p, false
		}
	}
	n := p.collider.MachineCount
	if n < packedCollidersPerUnit || n != p.furnace.MachineCount*packedCollidersPerPort ||
		n%packedCollidersPerUnit != 0 || s.maxCount(p.collider.MachineType) < packedCollidersPerPort ||
		s.maxCount(p.furnace.MachineType) < 2 || s.extraSpace(p.furnace.MachineType) != 0 ||
		len(p.colliderRecipe.Items) != 3 || !slices.Contains(p.colliderRecipe.Items, packedHeavy) ||
		!slices.Contains(p.colliderRecipe.Items, packedIron) || !slices.Contains(p.colliderRecipe.Items, packedContainer) ||
		!slices.Equal(p.colliderRecipe.Results, []int{packedProduct}) ||
		!slices.Equal(p.furnaceRecipe.Items, []int{packedOre}) || !slices.Equal(p.furnaceRecipe.Results, []int{packedIron}) {
		return p, false
	}
	// 逐把分拣器及启动顺序的原版回归对应这组毛流和相向端口，量化变化须重新验证。
	for _, v := range []struct {
		production productionLine
		item       int
		output     bool
		each       materialRate
	}{
		{p.collider, packedHeavy, false, exact.Int(150)}, {p.collider, packedContainer, false, exact.Int(30)},
		{p.collider, packedIron, false, exact.Int(30)}, {p.collider, packedProduct, true, exact.Int(15)}, {p.collider, packedDose, false, exact.Frac(7, 2)},
		{p.furnace, packedOre, false, exact.Int(360)}, {p.furnace, packedIron, true, exact.Int(360)}, {p.furnace, packedDose, false, exact.Int(6)},
	} {
		rates := v.production.facts.ConfiguredGrossInputs
		if v.output {
			rates = v.production.facts.ConfiguredGrossOutputs
		}
		if !exact.Equal(rates[v.item], exact.Mul(v.each, exact.Int(int64(v.production.MachineCount)))) {
			return p, false
		}
	}
	return p, true
}
