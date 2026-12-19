package build

// 文件职责：由量化净流与配方计量恢复机器端毛流和本地回流。
// 使用：机器带拆行、分拣器能力和循环接驳共用；边界：不修改量化快照，不猜测丢失的自定义增产倍率，无法唯一恢复时硬失败。

import (
	"fmt"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// machineMaterialFlows 职责：保存整条量化产线的机器毛流；使用：按真实台数或精确台数换算局部需求；边界：切片遵循配方顺序，喷涂剂附加供给不占机器槽位。
type machineMaterialFlows struct {
	inputs, outputs []materialRate
	// recycle 职责：保存同物品出入可在本产线闭合的毛流份额；使用：优先回流规划；边界：不表示启动库存已提供或回流实体已建成。
	recycle map[int]materialRate
}

// datasetRecipeForProduction 职责：从数据集原配方得到本条产线的有效端口配方；使用：所有生成模式入口统一配方视图；边界：只读数据集并在调用端处理配方不存在。
func datasetRecipeForProduction(dataset *quant.Dataset, p productionLine) (quant.Recipe, error) {
	index, ok := dataset.RecipeByID[p.RecipeID]
	if !ok {
		return quant.Recipe{}, &blueprint.Error{Code: "GEN_E_PLAN_STALE", Message: fmt.Sprintf("配方 %d 不存在", p.RecipeID)}
	}
	return effectiveProductionRecipe(p, dataset.Recipes[index])
}

// effectiveProductionRecipe 职责：补充已验证的额外出料口。使用：机器接线。边界：配方 DTO 数量仅投影用于兼容，原型切片不被修改。
func effectiveProductionRecipe(p productionLine, recipe quant.Recipe) (quant.Recipe, error) {
	if p.facts == nil {
		return recipe, machineMaterialFlowError(recipe.ID, "缺少已验证产线事实")
	}
	if p.Capacity == nil {
		return recipe, nil
	}
	for _, item := range p.facts.Capacity.GrossOutputs {
		if slices.Contains(recipe.Results, item.ItemID) {
			continue
		}
		recipe.Results = append(slices.Clone(recipe.Results), item.ItemID)
		recipe.ResultCounts = append(slices.Clone(recipe.ResultCounts), exact.Float64(p.facts.GrossOutputPerRun[item.ItemID]))
	}
	return recipe, nil
}

// orderedRates 职责：按原型槽位提取精确毛流。使用：分拣器配置与带标记。边界：返回独立切片，数值只读。
func orderedRates(items []int, amounts map[int]materialRate) []materialRate {
	rates := make([]materialRate, len(items))
	for i, id := range items {
		rates[i] = amounts[id]
	}
	return rates
}

// productionMaterialFlows 职责：读取已验证机器毛流与同线回流。使用：布局和定稿双侧复核。边界：喷涂附加剂量使用独立端口。
func productionMaterialFlows(p productionLine, recipe quant.Recipe) (machineMaterialFlows, error) {
	recipe, err := effectiveProductionRecipe(p, recipe)
	if err != nil {
		return machineMaterialFlows{}, err
	}
	return machineMaterialFlows{inputs: orderedRates(recipe.Items, p.facts.ExpectedRecipeInputs), outputs: orderedRates(recipe.Results, p.facts.ExpectedGrossOutputs), recycle: p.facts.ExpectedLocalRecycle}, nil
}

// machineMaterialFlowError 职责：统一毛流恢复数值错误的硬失败分类；使用：机器规划及预检；边界：不能降级为可兼容的分拣器容量不足。
func machineMaterialFlowError(recipe int, reason string) error {
	return &blueprint.Error{Code: "GEN_E_PLAN_STALE", Message: fmt.Sprintf("配方 %d 机器毛流恢复失败：%s", recipe, reason)}
}
