package quant

// 文件职责：以精确有理数解析旧版 NaturalProductionLine 为已有产线的精确最低执行量；使用：兼容历史无扩展驱动字段的旧请求并确保流图与交付账闭合；边界：不与 FixedSupplies/PinnedRecipes/Extensions 混用，零中间浮点运算。

import (
	"fmt"
	"math/big"
)

// parsedNaturalLine 职责：记录旧版已有固定产线的配方事实、主产物及精确预置执行量；使用：material_solver 将已有产线以零新建成本下界并入守恒账本；边界：同配方重复声明时要求配置一致。
type parsedNaturalLine struct {
	// recipeIndex 职责：保存数据集配方序号；使用：索引与排序；边界：有效索引。
	recipeIndex int
	// mainItemID 职责：保存已有产线声明的主产物编号；使用：产线展示归属；边界：存在于数据集。
	mainItemID int
	// runs 职责：保存已有产线提供的精确每分钟执行次数；使用：产线执行下界与守恒闭合；边界：严格为正。
	runs *big.Rat
	// fact 职责：保存已有产线的配方事实；使用：并入活跃产线与能力构建；边界：不支持设施报错。
	fact *recipeFact
}

// parseNaturalLinesExact 职责：将旧请求中声明的已有固定产线以精确有理数解析为各配方的预置运行下界；使用：旧请求兼容求解；边界：配方、设施、喷涂无效或同配方配置冲突立即报错。
func parseNaturalLinesExact(d *Dataset, s Settings) (map[int]parsedNaturalLine, error) {
	out := map[int]parsedNaturalLine{}
	for _, line := range s.NaturalProductionLine {
		choices := d.Choices[line.TargetItem]
		if line.RecipeChoice < 1 || line.RecipeChoice > len(choices) || line.MachineCount < 0 {
			return nil, qerror("Q_E_BAD_REQUEST", "已有产线的配方或数量无效")
		}
		machineRat, err := ratFromFloat(line.MachineCount)
		if err != nil || machineRat.Sign() < 0 {
			return nil, qerror("Q_E_BAD_REQUEST", "已有产线的机器数量无效")
		}
		recipeIndex := choices[line.RecipeChoice-1]
		rs := RecipeScheme{Building: line.Building, ProductionMode: line.ProductionMode, IncreasePoints: line.IncreasePoints}
		fact, err := buildRecipeFact(d, recipeIndex, rs, s)
		if err != nil {
			return nil, err
		}
		if fact.unsupportedFactory {
			return nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("已有产线配方 %d (%s) 的设施 %s 不受制造产线支持", fact.recipe.ID, fact.recipe.Name, fact.factory.Name))
		}
		if machineRat.Sign() == 0 {
			continue
		}
		runsPerMin := ratMul(machineRat, fact.runsPerMachinePerMinute)
		targetItem := d.ByName[line.TargetItem]
		if prev, exists := out[recipeIndex]; exists {
			if prev.fact.scheme != fact.scheme {
				return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("已有产线对配方 %d (%s) 声明了冲突的设备或喷涂配置", fact.recipe.ID, fact.recipe.Name))
			}
			prev.runs = ratAdd(prev.runs, runsPerMin)
			out[recipeIndex] = prev
			continue
		}
		out[recipeIndex] = parsedNaturalLine{
			recipeIndex: recipeIndex,
			mainItemID:  targetItem.ID,
			runs:        runsPerMin,
			fact:        fact,
		}
	}
	return out, nil
}
