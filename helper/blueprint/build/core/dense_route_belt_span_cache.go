package build

// 文件职责：跨带段登记复用整数邻边的动态净空结论。
// 使用：无端口权限的正交整数邻边通过静态检查之后；边界：只读当前索引的带段桶，分数边、动态节点和预留段由原入口检查。

// denseBeltSpanCacheBits 职责：限制稀疏后备缓存为 16K 个直映槽；使用：分页缓存到达上限后；边界：冲突槽覆盖旧项。
const denseBeltSpanCacheBits = 14

// denseBeltSpanCacheEntry 职责：保存一次精确查询的结果与桶覆盖；使用：同边跨版本查询；边界：桶坐标装不下时通过项只能在同版本复用。
type denseBeltSpanCacheEntry struct {
	// token 的高 32 位是检查时的带段数量，低 32 位是有向边键和最低位的通过标记。全零表示空槽。
	token uint64
	// low 为三个桶下界。coverage 的低三位表示各轴是否跨入下一个桶，第 3 位表示成功保存范围。
	low      [3]int16
	coverage uint8
}

// 带段缓存分配只跟实际访问的格点增长；超过16MiB时后续页走原直映表。
const (
	denseBeltSpanPageBits  = 7
	denseBeltSpanPageCells = 1 << denseBeltSpanPageBits
	denseBeltSpanMaxPages  = (16 << 20) / (denseBeltSpanPageCells * 6 * 16)
)

// denseBeltSpanPage 职责：为一组已访问的格保存六条有向边；使用：避免搜索区域中的哈希槽互相驱逐；边界：空槽与旧版本仍由令牌识别。
type denseBeltSpanPage [denseBeltSpanPageCells][6]denseBeltSpanCacheEntry

// denseBeltSpanCache 职责：有界保存有向边净空；使用：同一串行路由索引；边界：网格更换即重建，页满回退同义后备缓存。
type denseBeltSpanCache struct {
	grid      *denseIntegerEdgeCache
	pages     []*denseBeltSpanPage
	allocated int
	recent    [1 << denseBeltSpanCacheBits]denseBeltSpanCacheEntry
}

// beltSpanEntry 职责：按整数格编号和方向返回精确缓存槽；使用：重复整段净空核验；边界：分页与后备槽复用相同索引版本规则。
func (cache *denseBeltSpanCache) beltSpanEntry(slot int, direction, key uint32) *denseBeltSpanCacheEntry {
	pageNumber := slot >> denseBeltSpanPageBits
	page := cache.pages[pageNumber]
	if page == nil && cache.allocated < denseBeltSpanMaxPages {
		page = new(denseBeltSpanPage)
		cache.pages[pageNumber] = page
		cache.allocated++
	}
	if page != nil {
		return &page[slot&(denseBeltSpanPageCells-1)][direction]
	}
	return &cache.recent[key*0x9e3779b1>>(32-denseBeltSpanCacheBits)]
}

// rememberCells 职责：压缩精确检查已算出的闭合桶范围；使用：保存通过结果；边界：任一轴超出表示范围则保留同版本缓存。
func (entry *denseBeltSpanCacheEntry) rememberCells(cells worldSpatialRange) {
	const coverageValid = 1 << 3
	entry.coverage = 0
	coverage := uint8(coverageValid)
	for axis, low := range cells.low {
		entry.low[axis] = int16(low)
		high := cells.high[axis]
		if int(entry.low[axis]) != low || (high != low && high != low+1) {
			return
		}
		if high != low {
			coverage |= 1 << axis
		}
	}
	entry.coverage = coverage
}

// cellsUnchanged 职责：用桶尾号核对通过项的占位；使用：同边跨版本命中；边界：桶中的带段编号只递增追加，空桶也参与判断。
func (entry *denseBeltSpanCacheEntry) cellsUnchanged(buckets map[[3]int][]int, checkedCount int) bool {
	if entry.coverage == 0 {
		return false
	}
	var cells worldSpatialRange
	for axis, low := range entry.low {
		cells.low[axis] = int(low)
		cells.high[axis] = int(low) + int(entry.coverage>>axis&1)
	}
	return cells.each(func(cell [3]int) bool {
		numbers := buckets[cell]
		return len(numbers) == 0 || numbers[len(numbers)-1] < checkedCount
	})
}

// cachedBeltSpanClear 职责：复用同一有向整数边的动态净空；使用：有紧凑槽且静态检查通过；边界：依赖带段只追加，新增候选仍执行原碰撞判定。
// 逻辑流：匹配有向边 => 复用同代或仍有效的结论 => 从已通过的编号后续查新增带段。
func (index *denseRoutePortIndex) cachedBeltSpanClear(first, second vector, slot int, shift uint) bool {
	revision := len(index.belts)
	if revision == 0 || !index.strictBelts && !index.boundarySegment(first, second) {
		return true
	}
	if uint64(revision) > uint64(^uint32(0)) {
		clear, _ := index.indexedBeltSpanClear(first, second, 0)
		return clear
	}
	if index.beltSpanCache == nil || index.beltSpanCache.grid != index.integerEdges {
		grid := index.integerEdges
		index.beltSpanCache = &denseBeltSpanCache{grid: grid, pages: make([]*denseBeltSpanPage, (len(grid.states)+denseBeltSpanPageCells-1)/denseBeltSpanPageCells)}
	}
	direction := integerEdgeDirection(first, second, shift)
	key := (uint32(slot)*6 + direction) << 1
	entry := index.beltSpanCache.beltSpanEntry(slot, direction, key)
	token := uint64(revision)<<32 | uint64(key)
	if entry.token&^1 == token {
		return entry.token&1 != 0
	}
	checkedCount := int(entry.token >> 32)
	if checkedCount > 0 && checkedCount < revision && uint32(entry.token)&^1 == key {
		if entry.token&1 == 0 {
			return false
		}
		if entry.cellsUnchanged(index.beltCells, checkedCount) {
			entry.token = token | 1
			return true
		}
	} else {
		checkedCount = 0
	}

	clear, cells := index.indexedBeltSpanClear(first, second, checkedCount)
	*entry = denseBeltSpanCacheEntry{token: token}
	if clear {
		entry.token |= 1
		entry.rememberCells(cells)
	}
	return clear
}
