package build

// 文件职责：把静态实体对确定冲突的一片平移原点一次写入网格。
// 使用：固定朝向的整格装箱；边界：只删除被原碰撞规则证明无解的位置，剩余位置照常核验所有实体。

import (
	"context"
	"math"

	"DysonSphereBox/helper/blueprint/build/placement"
)

// originGrid 职责：在本轮姿态搜索中索引带坐标原点的二维矩形；使用：网格差分及候选查询；边界：下一朝向复用底层存储。
type originGrid struct {
	x, y, stride int
	cells        []int32
}

// blocks 职责：查询枚举范围内的整格原点；使用：评分及精确轮廓检测前；边界：空网格表示未启用预筛。
func (g originGrid) blocks(x, y int) bool {
	return g.cells != nil && g.cells[(y-g.y)*g.stride+x-g.x] != 0
}

// forbiddenPackingOrigins 职责：将一对定向盒的平移碰撞区域内接矩形栅格化；使用：同一已放置场与一个移动姿态；
// 边界：十五轴的相交条件均为平移量的线性区间，四角严格相交才可排除内部；预算不足不影响后续精确核验。
func (p *packingIndex) forbiddenPackingOrigins(ctx context.Context, contour packingContour, low vector, minX, maxX, minY, maxY int) originGrid {
	width, height := maxX-minX+1, maxY-minY+1
	const maxCells = 128 * 1024
	if width <= 0 || height <= 0 || width+1 > maxCells/(height+1) || width*height < 128 || len(p.staticShapeIDs) == 0 {
		return originGrid{}
	}
	stride := width + 1
	size := stride * (height + 1)
	if cap(p.forbiddenOrigins) < size {
		p.forbiddenOrigins = make([]int32, size)
	} else {
		p.forbiddenOrigins = p.forbiddenOrigins[:size]
		clear(p.forbiddenOrigins)
	}
	grid := originGrid{minX, minY, stride, p.forbiddenOrigins}
	originX, originY := int(math.Floor(low.x)), int(math.Floor(low.y))
	// 最大生成规模也保持有界；少看盒对只会遗漏预筛机会。
	pairs := 0
	// 常见整角机排的轴向内盒能直接证明整片冲突；异形或有转角的实体仍走四角窄相位。
	fixedCores := make([]placement.Vector, len(p.staticShapeIDs))
	for i, id := range p.staticShapeIDs {
		fixedCores[i] = packingBoxAxialCore(p.shapes[id].box)
	}
	for _, moving := range contour.shapes {
		if moving.kind != "static" || moving.gridPort {
			continue
		}
		if pairs+len(p.staticShapeIDs) > maxCells {
			break
		}
		pairs += len(p.staticShapeIDs)
		movingCore := packingBoxAxialCore(moving.box)
		for k, id := range p.staticShapeIDs {
			if k%256 == 0 && ctx.Err() != nil {
				return originGrid{}
			}
			fixed := &p.shapes[id]
			if moving.high[1] <= fixed.low[1] || fixed.high[1] <= moving.low[1] {
				continue
			}
			// 开区间保留相切位置；四角再用窄相位确认旋转形状真正相交。
			l := max(minX, originX+int(math.Floor((fixed.low[0]-moving.high[0])/planarGridLength))+1)
			r := min(maxX, originX+int(math.Ceil((fixed.high[0]-moving.low[0])/planarGridLength))-1)
			b := max(minY, originY+int(math.Floor((fixed.low[2]-moving.high[2])/planarGridLength))+1)
			t := min(maxY, originY+int(math.Ceil((fixed.high[2]-moving.low[2])/planarGridLength))-1)
			if l > r || b > t {
				continue
			}
			intersects := func(x, y int) bool {
				box := moving.box
				// 减去数值余量后仍有正体积交叠，避免在浮点相切处误判整片原点。
				for axis := range box.HalfSize {
					box.HalfSize[axis] -= 1e-7
					if box.HalfSize[axis] <= 0 {
						return false
					}
				}
				box.Center[0] += float64(x-originX) * planarGridLength
				box.Center[2] += float64(y-originY) * planarGridLength
				return placement.BoxesOverlap(&box, &fixed.box)
			}
			fixedCore := fixedCores[k]
			if !packingCoresIntersectThroughout(moving.box.Center, fixed.box.Center, movingCore, fixedCore, l-originX, r-originX, b-originY, t-originY) &&
				(!intersects(l, b) || !intersects(l, t) || !intersects(r, b) || !intersects(r, t)) {
				continue
			}
			i, j := (b-minY)*stride, (t+1-minY)*stride
			grid.cells[i+l-minX]++
			grid.cells[i+r+1-minX]--
			grid.cells[j+l-minX]--
			grid.cells[j+r+1-minX]++
		}
	}
	if pairs == 0 {
		return originGrid{}
	}
	for y := 0; y < height; y++ {
		var count int32
		for x := 0; x < width; x++ {
			i := y*stride + x
			count += grid.cells[i]
			grid.cells[i] = count
			if y > 0 {
				grid.cells[i] += grid.cells[i-stride]
			}
		}
	}
	return grid
}

// packingBoxAxialCore 职责：构造经原定向盒投影核实的轴向内盒；使用：固定姿态整片冲突证明；
// 边界：无法逐局部轴证明包含时返回空内盒，近直角舍入稍有误差也不依赖外包矩形。
func packingBoxAxialCore(box placement.Box) placement.Vector {
	var inner placement.Vector
	// 整格装箱的直角翻转通常只有三角函数残差。保守留出比窄相位更多的数值余量。
	const inset = 1e-6
	for local, axis := range box.Axes {
		world := -1
		for i, v := range axis {
			if math.Abs(v) >= 1-1e-8 {
				world = i
				break
			}
		}
		if world < 0 || inner[world] != 0 || box.HalfSize[local] <= inset {
			return placement.Vector{}
		}
		inner[world] = box.HalfSize[local] - inset
	}
	for local, axis := range box.Axes {
		reach := math.Abs(axis[0])*inner[0] + math.Abs(axis[1])*inner[1] + math.Abs(axis[2])*inner[2]
		if reach >= box.HalfSize[local]-1e-7 {
			return placement.Vector{}
		}
	}
	return inner
}

// packingCoresIntersectThroughout 职责：核对两轴最大分离时内盒仍有正体积交叠；使用：平移差分矩形；
// 边界：内盒不重叠时没有结论，调用方继续完整四角判定。
func packingCoresIntersectThroughout(moving, fixed, movingCore, fixedCore placement.Vector, minX, maxX, minY, maxY int) bool {
	if movingCore[0] == 0 || fixedCore[0] == 0 {
		return false
	}
	delta := moving.Sub(fixed)
	x := max(math.Abs(delta[0]+float64(minX)*planarGridLength), math.Abs(delta[0]+float64(maxX)*planarGridLength))
	y := max(math.Abs(delta[2]+float64(minY)*planarGridLength), math.Abs(delta[2]+float64(maxY)*planarGridLength))
	return x < movingCore[0]+fixedCore[0] && math.Abs(delta[1]) < movingCore[1]+fixedCore[1] && y < movingCore[2]+fixedCore[2]
}
