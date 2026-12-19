package quant

// 文件职责：校验本地交付选择；使用：精确物料求解器展开配方闭包后调用；边界：不增加需求或启用配方。

import (
	"fmt"
	"slices"
)

// validateDeliverItems 职责：验证每项选择具备本地正净产物资格；使用：对完整活跃闭包校验后用于结果归类。
// 边界：允许配方最终零执行或产物零余量；未知物品、定量吃满外供和无本地正净来源分别报错。
func validateDeliverItems(d *Dataset, ids []int, facts map[int]*recipeFact, supplies map[int]parsedFixedSupply) ([]int, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	positiveResults := map[int]bool{}
	for _, fact := range facts {
		for _, id := range fact.recipe.Results {
			if coefficient := fact.net[id]; coefficient != nil && coefficient.Sign() > 0 {
				positiveResults[id] = true
			}
		}
	}
	canonical := slices.Clone(ids)
	slices.Sort(canonical)
	canonical = slices.Compact(canonical)
	for _, id := range canonical {
		item, ok := d.ByID[id]
		if !ok {
			return nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("交付选择物品 %d 不在数据集中", id))
		}
		if supplies[id].mode == "exact" {
			return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("物品 %s(%d) 已设为定量吃满原输入，不能选择余量交付", item.Name, id))
		}
		if !positiveResults[id] {
			return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("物品 %s(%d) 不是已激活本地配方的正净产物，不能选择余量交付", item.Name, id))
		}
	}
	return canonical, nil
}
