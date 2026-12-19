package build

// stripUnit 表示按原型槽位合成的独立产线截面。装到厂内时整体平移或转动。
type stripUnit struct {
	entities []*placed
	ports    []stripPort
}

// stripPort 的 tip 是待接的最外带，inner 是本段相邻的带。入料由 tip 流向 inner。
// owner 用量化 productionIndex；dose 和成品仍使用真实物品 ID。
type stripPort struct {
	owner, item   int
	input, coated bool
	rate          materialRate
	tip, inner    *placed
	// localFirst 标识同组石墨烯较先到达的一路氢消耗。
	localFirst bool
}

// stripCasimirPlan 保存四道工序的量化数组下标。各模块依据配方、实际机器与喷涂条件构造。
type stripCasimirPlan struct {
	smelt, chemical, crystal, casimir int
}
