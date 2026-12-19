package build

// 文件职责：在公共逐机检查中关联实体集装编排的实际塔口与本地中间料。

func (b *builder) validatePackedColliderBoundary(head *placed, item int, input bool, graph map[*placed][]finalMaterialEdge) error {
	for _, link := range b.stationLinks {
		if link.item != item || link.output == input {
			continue
		}
		if input && finalMaterialReaches(graph, link.head, head, item) ||
			!input && finalMaterialReaches(graph, head, link.head, item) {
			return nil
		}
	}
	// 铁块只有局部机器出铁带，两个方向都需要实际有向链。
	if item == packedIron {
		for _, candidate := range b.machineLines {
			if input && candidate.info.MachineID == 2319 && finalMaterialReaches(graph, candidate.outputs[0][0], head, item) {
				return nil
			}
			if !input && candidate.info.MachineID == 2310 {
				for i, ingredient := range candidate.recipe.Items {
					if ingredient == item && finalMaterialReaches(graph, head, candidate.inputs[i][0], item) {
						return nil
					}
				}
			}
		}
	}
	return packedColliderError("机器端点没有连接到同物料的实体供给或回收")
}
