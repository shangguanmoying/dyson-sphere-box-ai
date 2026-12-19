package build

import (
	"context"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
)

type stripFieldWindowKey struct{}
type stripFieldSeamKey struct{}

// stripFieldWindow 描述重复带廊的平移和当前道的经向接线边界。
// Period 为零时只核验本组。范围外不放新带，已有机器及实体按完整规则检查。
type stripFieldWindow struct {
	Period, MinX, MaxX float64
	MinY, MaxY         float64
}

type stripFieldSeam struct {
	period    float64
	neighbors packingIndex
}

// withStripFieldSeam 索引前后相邻实际工艺道。成功接线后，同一引带马上登记到相邻道。
func (b *builder) withStripFieldSeam(ctx context.Context) (context.Context, error) {
	window, ok := ctx.Value(stripFieldWindowKey{}).(stripFieldWindow)
	if !ok || window.Period <= 0 {
		return ctx, nil
	}
	contour, err := b.connectedBlockShape(ctx, &transportRow{}, b.all)
	if err != nil {
		return ctx, err
	}
	seam := &stripFieldSeam{period: window.Period}
	seam.neighbors.register(contour, 0, -seam.period)
	seam.neighbors.register(contour, 0, seam.period)
	return context.WithValue(ctx, stripFieldSeamKey{}, seam), nil
}

func stripFieldRouteContour(points []vector) packingContour {
	result := packingContour{shapes: make([]packingShape, 0, len(points)-1)}
	world := func(p vector) placement.Vector {
		return placement.Vector{p.x * planarGridLength, p.z*1.3333333 + .4, p.y * planarGridLength}
	}
	for i, to := range points[1:] {
		result.shapes = append(result.shapes, beltPackingShape(world(points[i]), world(to)))
	}
	return result
}

// stripFieldPathFits 先拒绝超出实地包络的路线，再核验邻道静态盒和实带。
// 本组真实附加通道、末端、带距及球面规则仍由各自现有检查完成。
func stripFieldPathFits(ctx context.Context, points []vector) bool {
	if len(points) < 2 {
		return false
	}
	window, ok := ctx.Value(stripFieldWindowKey{}).(stripFieldWindow)
	if !ok {
		return true
	}
	low, high := math.Inf(1), math.Inf(-1)
	for _, p := range points {
		if !window.includes(p.x, p.y) {
			return false
		}
		low, high = min(low, p.y), max(high, p.y)
	}
	seam, _ := ctx.Value(stripFieldSeamKey{}).(*stripFieldSeam)
	if seam == nil {
		return true
	}
	contour := stripFieldRouteContour(points)
	if !seam.neighbors.fits(ctx, contour, 0, 0) {
		return false
	}
	if high-low < seam.period-1 {
		return true
	}
	var self packingIndex
	self.register(contour, 0, 0)
	return self.fits(ctx, contour, 0, seam.period)
}

func registerStripFieldPath(ctx context.Context, points []vector) {
	seam, _ := ctx.Value(stripFieldSeamKey{}).(*stripFieldSeam)
	if seam == nil {
		return
	}
	contour := stripFieldRouteContour(points)
	seam.neighbors.register(contour, 0, -seam.period)
	seam.neighbors.register(contour, 0, seam.period)
}

// stripFieldRouteRecords 按编号完整复制相邻道，用已有静态及带路规则复核接缝。
// 这些记录只参与试接，返回蓝图只使用实际选定的工艺组。
func stripFieldRouteRecords(ctx context.Context, records []blueprint.Building) ([]blueprint.Building, error) {
	window, ok := ctx.Value(stripFieldWindowKey{}).(stripFieldWindow)
	if !ok {
		return records, nil
	}
	for _, r := range records {
		if surfaceIsBelt(r.ItemID) && !window.includes(float64(r.LocalOffset.X), float64(r.LocalOffset.Y)) {
			return nil, stripFactoryError("实带 %d 超出共享工艺带廊边界", r.Index)
		}
	}
	if window.Period == 0 {
		return records, nil
	}
	if seam, _ := ctx.Value(stripFieldSeamKey{}).(*stripFieldSeam); seam != nil {
		return records, nil
	}
	size := len(records)
	repeated := make([]blueprint.Building, size, 3*size)
	copy(repeated, records)
	for i, dy := range []float64{-window.Period, window.Period} {
		offset := int32((i + 1) * size)
		for _, r := range records {
			r.Index += offset
			if r.InputObjIdx >= 0 {
				r.InputObjIdx += offset
			}
			if r.OutputObjIdx >= 0 {
				r.OutputObjIdx += offset
			}
			r.LocalOffset.Y += float32(dy)
			r.LocalOffset2.Y += float32(dy)
			repeated = append(repeated, r)
		}
	}
	return repeated, nil
}

func (w stripFieldWindow) includes(x, y float64) bool {
	const eps = 1e-5
	return x >= w.MinX-eps && x <= w.MaxX+eps && (w.MinY == w.MaxY || y >= w.MinY-eps && y <= w.MaxY+eps)
}

// stripFieldTowerSlots 以真实塔体、端口模型与邻组实体检查每个实际可用槽。
// 试接撤销临时带和库存参数后，再由共同最小代价匹配在可用槽中选择。
func (b *builder) stripFieldTowerSlots(ctx context.Context, ports []stripPort, towers []stripTower) ([][]bool, error) {
	allowed := make([][]bool, len(ports))
	groups := [2]bool{false, true}
	for i, t := range towers {
		samples := [2]int{-1, -1}
		for j, p := range ports {
			if p.input {
				samples[1] = j
			} else {
				samples[0] = j
			}
		}
		begin, links, owner := len(b.all), len(b.stationLinks), b.owner
		parameters := slices.Clone(t.tower.record.Parameters)
		var fits [2][12]bool
		for side, input := range groups {
			if samples[side] < 0 {
				continue
			}
			port := ports[samples[side]]
			for slot := range fits[side] {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				stock := 0
				if input {
					stock = 1
				}
				b.packedColliderStationPort(t.tower, slot, port.item, port.owner, stock, port.rate)
				fits[side][slot] = b.checkStripNewBelts(ctx) == nil
				b.owner = owner
				copy(t.tower.record.Parameters, parameters)
				clear(b.all[begin:])
				b.all = b.all[:begin]
				b.stationLinks = b.stationLinks[:links]
			}
		}
		for j, p := range ports {
			if allowed[j] == nil {
				allowed[j] = make([]bool, 12*len(towers))
			}
			side := 0
			if p.input {
				side = 1
			}
			copy(allowed[j][12*i:], fits[side][:])
		}
	}
	return allowed, nil
}
