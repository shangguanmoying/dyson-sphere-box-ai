package build

// 文件职责：使普通重复炼化区按整数份额确定成排设备。共享带只服务同一份可闭合生产账。

import (
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

type widebandRailsKey struct{}

type widebandRailsPlan struct {
	regions, rowLimit int
}

func widebandRails(input *PreparedInput) (widebandRailsPlan, bool) {
	req := input.request
	if req.Mode != 4 || !stationGroundModuleZone(input) ||
		req.Setting.StationInputPilerLevel > 1 || !refineryFactoryEligible(input) || len(req.Plan.Leftovers) != 0 {
		return widebandRailsPlan{}, false
	}
	for _, p := range req.productions {
		if p.IncreasePoints != 0 || p.Capacity == nil || p.Capacity.Basis != quant.ProductionCapacityBasisConfiguredFullLoad {
			return widebandRailsPlan{}, false
		}
	}
	regions := max(1, refineryCellPlan(input))
	if regions == 1 && req.Plan.MachineCount > 32 {
		return widebandRailsPlan{}, false
	}
	return widebandRailsPlan{regions: regions, rowLimit: 12}, true
}

// widebandRowCounts 使用配置满载能力按区域独立分行。避免先全厂拆行再从中间切出短尾。
func (b *builder) widebandRowCounts(p productionLine, r quant.Recipe, plan widebandRailsPlan) ([]int, error) {
	if plan.regions < 1 || p.MachineCount < plan.regions || p.MachineCount%plan.regions != 0 {
		return nil, refineryPairError("实际机器数无法按净流区域整分")
	}
	limit := min(b.setting.productionRowLimit(p.MachineType), plan.rowLimit)
	if p.MachineType == 3 {
		limit = min(limit, 8)
	}
	for side, items := range [][]int{r.Items, r.Results} {
		for _, item := range items {
			full := p.facts.ConfiguredGrossOutputs[item]
			if side == 0 {
				var err error
				full, err = configuredRoleInputRate(p, r, item, recipeInputRole)
				if err != nil {
					return nil, err
				}
			}
			if !exact.IsPositive(full) {
				return nil, refineryPairError("生产轨缺少真实配置满载流量")
			}
			limit = min(limit, rateFloorCount(exact.MustQuo(exact.Mul(b.logistics.beltCapacity, exact.Int(int64(p.MachineCount))), full)))
		}
	}
	if limit < 1 {
		return nil, refineryPairError("单件带无法覆盖一台机器的配置满载")
	}
	n := p.MachineCount / plan.regions
	rows := (n + limit - 1) / limit
	result := make([]int, 0, plan.regions*rows)
	for range plan.regions {
		for i := range rows {
			count := n / rows
			if i < n%rows {
				count++
			}
			result = append(result, count)
		}
	}
	return result, nil
}
