package build

// 文件职责：把小范围、普通规则下的只读轮廓桶转换为平铺表。
// 使用：整块姿态反复检测；边界：不移动实体、不重排桶编号，稀疏或密铺分类索引继续走哈希。

// packingCompactCells 按登记范围索引原桶中的同序形状编号；仅由有界查询访问。
type packingCompactCells struct {
	low     [3]int
	y, z    int
	buckets [][]int
}

// indices 读取与已登记桶范围相交后的实际桶；调用者保证三轴均在登记范围。
func (table *packingCompactCells) indices(x, y, z int) []int {
	index := ((x-table.low[0])*table.y+y-table.low[1])*table.z + z - table.low[2]
	return table.buckets[index]
}

// compactOrdinaryCells 用紧凑只读表消除普通轮廓反复查桶的哈希开销。
// 使用：整个单元已经登记后；边界：大小或稀疏度不合适时保留原有索引。
func (packing *packingIndex) compactOrdinaryCells() {
	if packing.dense || len(packing.cells) == 0 {
		return
	}
	const maxBuckets = 4096
	cover := packing.coveredCells
	var size [3]int
	volume := 1
	for i := range size {
		size[i] = cover.high[i] - cover.low[i] + 1
		if size[i] <= 0 || size[i] > maxBuckets/volume {
			return
		}
		volume *= size[i]
	}
	if volume > 4*len(packing.cells) {
		return
	}
	table := &packingCompactCells{low: cover.low, y: size[1], z: size[2], buckets: make([][]int, volume)}
	for cell, numbers := range packing.cells {
		index := ((cell[0]-cover.low[0])*size[1]+cell[1]-cover.low[1])*size[2] + cell[2] - cover.low[2]
		table.buckets[index] = numbers
	}
	packing.compactCells = table
}
