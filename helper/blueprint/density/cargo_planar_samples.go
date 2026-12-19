package density

// 文件职责：复用完全相同的平面带段基础曲线。
// 使用：同一次请求的街道相位试探与独立装配；边界：只共享精确坐标对应的不可变样本，邻接与目标绑定各自复核。

import (
	"math"
	"sync"
)

// CargoPlanarSamples 职责：为多份采样器共享只读基础曲线；使用：每次请求独立的零值缓存；
// 边界：按采样数限额，只缓存成功几何，不持有布局实体或失败结果。
type CargoPlanarSamples struct {
	mu      sync.RWMutex
	curves  map[cargoPlanarSampleKey]cargoSegment
	samples int
}

// cargoPlanarSampleKey 职责：保存影响基础曲线的世界坐标和法向；使用：完全相同的邻域；
// 边界：保留浮点位串及两个端点的存在状态。
type cargoPlanarSampleKey struct {
	points               [12]uint64
	hasPrevious, hasNext bool
}

// makeCargoPlanarSampleKey 职责：绑定已核验的相邻坐标；使用：计算基础曲线前；边界：仅固定法向使用。
func makeCargoPlanarSampleKey(previous, center, next, up CargoPoint, hasPrevious, hasNext bool) cargoPlanarSampleKey {
	key := cargoPlanarSampleKey{hasPrevious: hasPrevious, hasNext: hasNext}
	for i, point := range [...]CargoPoint{previous, center, next, up} {
		for axis, value := range point {
			key.points[i*3+axis] = math.Float64bits(value)
		}
	}
	return key
}

// load 职责：读取已发布的同坐标曲线；使用：邻接校验完成后；边界：样本切片只读。
func (cache *CargoPlanarSamples) load(key cargoPlanarSampleKey) (cargoSegment, bool) {
	cache.mu.RLock()
	defer cache.mu.RUnlock()
	curve, ok := cache.curves[key]
	return curve, ok
}

// store 职责：发布成功的完整基础曲线；使用：采样完成后；边界：达到限额仍实时计算所有未命中曲线。
func (cache *CargoPlanarSamples) store(key cargoPlanarSampleKey, curve cargoSegment) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if _, ok := cache.curves[key]; ok || cache.samples+len(curve.samples) > 65536 {
		return
	}
	if cache.curves == nil {
		cache.curves = make(map[cargoPlanarSampleKey]cargoSegment)
	}
	cache.curves[key] = curve
	cache.samples += len(curve.samples)
}
