package build

// 文件职责：识别必须通过真实本地毛流闭环处理的普通与密铺黑盒请求。
// 使用：配送/物流塔候选分派；边界：只读可信配方，不把净流供需当作循环已经接好，含回流请求不能落回旧远程端点候选。

import "DysonSphereBox/helper/quant"

// denseBlackboxHasMachineRecycle 职责：按规范生产配方查找机器内回流；使用：普通与密铺模式2/3/4选择候选及机器行跨度；边界：只识别需求，支持声明及实体回流仍由适配器和装配器负责。
func denseBlackboxHasMachineRecycle(lines []productionLine, dataset *quant.Dataset) (bool, error) {
	for _, production := range lines {
		recipe, err := datasetRecipeForProduction(dataset, production)
		if err != nil {
			return false, err
		}
		if recipeHasMachineRecycle(recipe) {
			return true, nil
		}
	}
	return false, nil
}
