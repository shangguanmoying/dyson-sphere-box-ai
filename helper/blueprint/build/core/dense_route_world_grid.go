package build

// 文件职责：按整数格分页复用严格带段检查中的球面投影；使用：索引临近整数节点；边界：仅保存纯坐标结果，分数、负零与页满回退原缓存。

import (
	"math"

	"DysonSphereBox/helper/blueprint/build/placement"
)

// 分页预算独立于搜索范围；最多分配4096页，每页128个三维世界位置。
const (
	denseRouteWorldPageBits = 7
	denseRouteWorldPageSize = 1 << denseRouteWorldPageBits
	denseRouteWorldMaxPages = 4096
)

// denseRouteWorldPage 职责：保存已投影格点及有效位；使用：整数格点查询；边界：零世界点与尚未计算有独立表示。
type denseRouteWorldPage struct {
	points [denseRouteWorldPageSize]placement.Vector
	valid  [denseRouteWorldPageSize / 64]uint64
}

// denseRouteWorldGrid 职责：以当前整数格为索引域共享原生投影；使用：固定锚点的严格带段索引；边界：格点表或坐标框架变化时整体替换。
type denseRouteWorldGrid struct {
	slots     *denseIntegerEdgeCache
	pages     []*denseRouteWorldPage
	allocated int
}

// newDenseRouteWorldGrid 职责：准备页目录；使用：首次访问固定整数网格；边界：实际坐标值按需分配。
func newDenseRouteWorldGrid(grid *denseIntegerEdgeCache) *denseRouteWorldGrid {
	return &denseRouteWorldGrid{slots: grid, pages: make([]*denseRouteWorldPage, (len(grid.states)+denseRouteWorldPageSize-1)/denseRouteWorldPageSize)}
}

// read 职责：返回与原投影逐位一致的规则坐标；使用：重复查询整数格点；边界：只接收网格及浮点位模式均可精确表示的节点。
func (grid *denseRouteWorldGrid) read(frame *densePolarFrame, point vector) (placement.Vector, bool) {
	x, y, z := int(point.x), int(point.y), int(point.z)
	if float64(x) != point.x || float64(y) != point.y || float64(z) != point.z ||
		x == 0 && math.Signbit(point.x) || y == 0 && math.Signbit(point.y) || z == 0 && math.Signbit(point.z) {
		return placement.Vector{}, false
	}
	slots := grid.slots
	x, y, z = x-slots.minimum[0], y-slots.minimum[1], z-slots.minimum[2]
	if x < 0 || x >= slots.size[0] || y < 0 || y >= slots.size[1] || z < 0 || z >= slots.size[2] {
		return placement.Vector{}, false
	}
	slot := z*slots.plane + y*slots.size[0] + x
	pageNumber := slot >> denseRouteWorldPageBits
	page := grid.pages[pageNumber]
	if page == nil {
		if grid.allocated == denseRouteWorldMaxPages {
			return placement.Vector{}, false
		}
		page = new(denseRouteWorldPage)
		grid.pages[pageNumber] = page
		grid.allocated++
	}
	offset := slot & (denseRouteWorldPageSize - 1)
	word, bit := offset>>6, uint64(1)<<(offset&63)
	if page.valid[word]&bit == 0 {
		page.points[offset] = frame.world(point, .2)
		page.valid[word] |= bit
	}
	return page.points[offset], true
}
