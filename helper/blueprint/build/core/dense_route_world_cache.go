package build

// 文件职责：复用同一串行路由索引的纯球面格点投影，减少邻边与节点查询中的重复三角函数和坐标校验。
// 使用：denseRoutePortIndex.world；边界：原生投影仍由唯一frame.world完成，不跨候选、不存规则成功或失败，平面路径保持原计算。
import (
	"math"
	"math/bits"

	"DysonSphereBox/helper/blueprint/build/placement"
)

// denseRouteWorldCacheLimit 限定后备投影表条目数；表满时清空，另有 256 个近期查询槽。
const denseRouteWorldCacheLimit = 32768

// denseRouteWorldRecent 保存近期邻边反复使用的精确投影。直接寻址的小表只在索引积累了一批不同坐标后创建。
type denseRouteWorldRecent [256]struct {
	key   [3]uint64
	world placement.Vector
	valid bool
}

// denseRouteWorldCache 职责：绑定完整固定框架与精确输入位模式；使用：重复查询带中心；边界：输出按值保存，框架变化立即失效，索引本身仍由候选独占。
type denseRouteWorldCache struct {
	frame   densePolarFrame
	points  map[[3]uint64]placement.Vector
	recent  *denseRouteWorldRecent
	lattice *denseRouteWorldLattice
	grid    *denseRouteWorldGrid
}

// denseRouteWorldLattice 为 A* 反复访问的整数邻格保留 4096 个直接寻址槽。精确键包含整格三轴；
// 分数、负零和超出紧凑表示范围的坐标继续使用完整 float64 位模式。
type denseRouteWorldLattice [4096]struct {
	key   uint32
	point placement.Vector
}

func worldLatticeKey(p vector) (uint32, bool) {
	x, y, z := int32(p.x), int32(p.y), int32(p.z)
	if float64(x) != p.x || float64(y) != p.y || float64(z) != p.z ||
		x < -2048 || x >= 2048 || y < -2048 || y >= 2048 || z < -32 || z >= 32 ||
		x == 0 && math.Signbit(p.x) || y == 0 && math.Signbit(p.y) || z == 0 && math.Signbit(p.z) {
		return 0, false
	}
	return 1<<30 | uint32(x+2048)<<18 | uint32(y+2048)<<6 | uint32(z+32), true
}

// cachedWorld 职责：返回与原float32球面转换逐位一致的带中心；使用：仅非nil原生frame的内部入口。
// 边界：正负零不合并，非法坐标仍由原方法拒绝，错误不会存入缓存；容量耗尽仅清空纯结果而不影响求解语义。
func (index *denseRoutePortIndex) cachedWorld(p vector) placement.Vector {
	cache := index.worldCache
	if cache == nil {
		cache = &denseRouteWorldCache{frame: *index.polarFrame, points: make(map[[3]uint64]placement.Vector)}
		index.worldCache = cache
	} else if cache.frame != *index.polarFrame {
		clear(cache.points)
		if cache.recent != nil {
			clear(cache.recent[:])
		}
		if cache.lattice != nil {
			clear(cache.lattice[:])
		}
		cache.grid = nil
		cache.frame = *index.polarFrame
	}
	if index.strictBelts && index.integerEdges != nil {
		if cache.grid == nil || cache.grid.slots != index.integerEdges {
			cache.grid = newDenseRouteWorldGrid(index.integerEdges)
		}
		if world, ok := cache.grid.read(index.polarFrame, p); ok {
			return world
		}
	}
	if cache.lattice == nil && len(cache.points) >= 96 {
		cache.lattice = new(denseRouteWorldLattice)
	}
	var gridKey, gridSlot uint32
	if cache.lattice != nil {
		if key, ok := worldLatticeKey(p); ok {
			gridKey = key
			gridSlot = (key * 0x9e3779b1) >> 20
			if entry := &cache.lattice[gridSlot]; entry.key == gridKey {
				return entry.point
			}
		}
	}
	key := [3]uint64{math.Float64bits(p.x), math.Float64bits(p.y), math.Float64bits(p.z)}
	if cache.recent == nil && len(cache.points) >= 32 {
		cache.recent = new(denseRouteWorldRecent)
	}
	var slot uint64
	if cache.recent != nil {
		h := key[0] ^ bits.RotateLeft64(key[1], 21) ^ bits.RotateLeft64(key[2], 42)
		slot = ((h ^ (h >> 29)) * 0x9e3779b97f4a7c15) >> 56
		if entry := &cache.recent[slot]; entry.valid && entry.key == key {
			return entry.world
		}
	}
	point, exists := cache.points[key]
	if !exists {
		point = index.polarFrame.world(p, .2)
		if len(cache.points) >= denseRouteWorldCacheLimit {
			clear(cache.points)
		}
		cache.points[key] = point
	}
	if cache.recent != nil {
		entry := &cache.recent[slot]
		entry.key, entry.world, entry.valid = key, point, true
	}
	if gridKey != 0 {
		entry := &cache.lattice[gridSlot]
		entry.key, entry.point = gridKey, point
	}
	return point
}
