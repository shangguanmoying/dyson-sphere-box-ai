package quant

// 文件职责：保留能力口径常量并委托统一精确配方事实引擎计算满负荷能力；使用：Solve 结果桥梁与能力校验；边界：零中间浮点运算，不重写供需图，不代替游戏运输和产能验收。

import (
	"fmt"
	"math/big"
	"slices"
)

// ProductionCapacityBasisConfiguredFullLoad 职责：标识能力来自原版配置推导；使用：前后端能力来源说明；边界：不等于实测产量或整线已验证吞吐。
const ProductionCapacityBasisConfiguredFullLoad = "configured-full-load"

// exactRequiredMachineCount 职责：由精确需求净产出与单机精确净产出计算无损精确台数与向上取整台数；使用：测试与兼容路径；边界：全链路使用 *big.Rat，不经由 float64 除算。
func exactRequiredMachineCount(amount, singleOutput *big.Rat) (*big.Rat, int, error) {
	if amount == nil || amount.Sign() <= 0 || singleOutput == nil || singleOutput.Sign() <= 0 {
		return nil, 0, qerror("Q_E_BAD_REQUEST", "设备配置满负荷速率超出计算范围")
	}
	exact := ratQuo(amount, singleOutput)
	count, err := ceilMachineCount(exact)
	if err != nil {
		return nil, 0, err
	}
	return exact, count, nil
}

// configuredRecipeFactForProduction 职责：由 Production 原型字段独立重建唯一精确配方事实；使用：capacity_verify 与统计回退；边界：仅依赖原版原型数据，不读取请求中可伪造的流量或能力字段。
func configuredRecipeFactForProduction(d *Dataset, p Production) (*recipeFact, error) {
	if d == nil || !IsVanillaDatasetKey(d.Info.Key) {
		return nil, qerror("Q_E_DATASET", "配置能力复核缺少原版数据")
	}
	index, exists := d.RecipeByID[p.RecipeID]
	item, known := d.ByID[p.MainItemID]
	if !exists || index < 0 || index >= len(d.Recipes) || !known || d.ExternalOnly[item.Name] || p.ProliferatorMode < 0 || p.ProliferatorMode > 4 || p.ProductionMode != blueprintMode(p.ProliferatorMode) {
		return nil, qerror("Q_E_BAD_REQUEST", "配置能力复核的配方、物品或喷涂模式无效")
	}
	building := -1
	for candidate, id := range d.Recipes[index].Factories {
		if id == p.MachineID {
			building = candidate
		}
	}
	hasMain := slices.Contains(d.Choices[item.Name], index)
	typ, level := MachineKind(p.MachineID)
	pointsLevel := 0
	if p.IncreasePoints > 0 {
		pointsLevel = 1
		if p.IncreasePoints >= 2 {
			pointsLevel = 2
		}
		if p.IncreasePoints >= 4 {
			pointsLevel = 3
		}
	}
	if building < 0 || !hasMain || typ < 0 || p.MachineType != typ || p.MachineLv != level || p.IncreaseLv != pointsLevel {
		return nil, qerror("Q_E_BAD_REQUEST", "配置能力复核的机器或增产等级无效")
	}
	settings, err := normalizeSettings(Settings{})
	if err != nil {
		return nil, err
	}
	rs := RecipeScheme{Building: building, IncreasePoints: p.IncreasePoints, ProductionMode: p.ProliferatorMode}
	fact, err := buildRecipeFact(d, index, rs, settings)
	if err != nil {
		return nil, err
	}
	if fact.unsupportedFactory || fact.scheme.ProductionMode != p.ProliferatorMode || fact.scheme.IncreasePoints != p.IncreasePoints {
		return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("配置能力复核未能恢复配方 %d 的一致执行向量", p.RecipeID))
	}
	return fact, nil
}
