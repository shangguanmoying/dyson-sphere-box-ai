package build

// 文件职责：按 Area 裁剪建造盒的地面投影并提取连续空矩形。
// 使用：最终生产空框度量；边界：格网与图表使用同样的采样步长，重叠和叠层只占一格。

import (
	"context"
	"math"

	"DysonSphereBox/helper/blueprint/build/placement"
)

// productionGapRect 职责：记录 Area 局部空框；使用：格网消隐及跨区度量；边界：单位为实际蓝图格，尾格裁边。
type productionGapRect struct{ x, y, width, height int }

// area 职责：给图表口径的空框求面积；使用：最大框对账；边界：空矩形面积为零。
func (r productionGapRect) area() int { return r.width * r.height }

// usableArea 职责：扣除各轴两侧共四格的余量；使用：连续空白评分；边界：细条和边缘走线余量不获得权重。
func (r productionGapRect) usableArea() int { return max(0, r.width-4) * max(0, r.height-4) }

// productionGapGrid 职责：存放占用与采样维度；使用：单个 Area 分配和扫描；边界：坐标以 Area 的 [0, width]×[0, height] 为限。
type productionGapGrid struct {
	width, height       int
	step, columns, rows int
	cells               []bool
}

// newProductionGapGrid 职责：确定与图表等价的格网采样；使用：累计栅格预算后分配 cells；边界：单区每轴最多 1024 格。
func newProductionGapGrid(width, height int) productionGapGrid {
	step := max(1, (max(width, height)+1023)/1024)
	return productionGapGrid{
		width: width, height: height, step: step,
		columns: (width + step - 1) / step, rows: (height + step - 1) / step,
	}
}

// markBox 职责：登记与凸建造盒投影正面积相交的格子；使用：已经通过共享几何旋转的米制盒；
// 边界：支持任意 yaw 及原型内部倾斜，忽略高度叠层和仅贴边接触，最后一行/列按实际尺寸裁剪。
func (g productionGapGrid) markBox(box placement.Box, x, y, eastScale float64) {
	const epsilon = 1e-8
	scaleX, scaleY := eastScale/productionGapNominalGrid, 1/productionGapNominalGrid
	x, y = x+box.Center[0]*scaleX, y+box.Center[2]*scaleY
	var edges [3]physicalShapePoint
	halfX, halfY := 0., 0.
	for i, axis := range box.Axes {
		edges[i] = physicalShapePoint{axis[0] * box.HalfSize[i] * scaleX, axis[2] * box.HalfSize[i] * scaleY}
		halfX += math.Abs(edges[i].x)
		halfY += math.Abs(edges[i].y)
	}

	// 投影是三个线段的 Minkowski 和，除横纵裁边外只需测试投影边的法向。
	type projectionAxis struct{ x, y, radius float64 }
	var axes [3]projectionAxis
	count := 0
	for _, edge := range edges {
		length := math.Hypot(edge.x, edge.y)
		if length <= 1e-12 {
			continue
		}
		axis := projectionAxis{x: -edge.y / length, y: edge.x / length}
		for _, other := range edges {
			axis.radius += math.Abs(axis.x*other.x + axis.y*other.y)
		}
		axes[count] = axis
		count++
	}

	step := float64(g.step)
	endX := min(g.columns, int(math.Ceil((x+halfX-epsilon)/step)))
	endY := min(g.rows, int(math.Ceil((y+halfY-epsilon)/step)))
	firstX := max(0, int(math.Floor((x-halfX+epsilon)/step)))
	firstY := max(0, int(math.Floor((y-halfY+epsilon)/step)))
	for row := firstY; row < endY; row++ {
		h := .5 * float64(min(g.step, g.height-row*g.step))
		cy := float64(row*g.step) + h - y
		if math.Abs(cy) >= halfY+h-epsilon {
			continue
		}
		for col := firstX; col < endX; col++ {
			index := row*g.columns + col
			if g.cells[index] {
				continue
			}
			w := .5 * float64(min(g.step, g.width-col*g.step))
			cx := float64(col*g.step) + w - x
			if math.Abs(cx) >= halfX+w-epsilon {
				continue
			}
			inside := true
			for _, axis := range axes[:count] {
				cellRadius := math.Abs(axis.x)*w + math.Abs(axis.y)*h
				if math.Abs(cx*axis.x+cy*axis.y) >= axis.radius+cellRadius-epsilon {
					inside = false
					break
				}
			}
			g.cells[index] = inside
		}
	}
}

// emptyRects 职责：统计最大空框及连续可用空地的分布；使用：共同候选度量；
// 边界：每区最多六次线性扫描，次级空框屏蔽已经计费的位置且不以细条消耗扫描次数。
func (g productionGapGrid) emptyRects(ctx context.Context) (largest productionGapRect, widest, total int, err error) {
	heights := make([]int, g.columns)
	type bar struct{ start, height int }
	stack := make([]bar, 0, g.columns)
	for pass := 0; pass < 6; pass++ {
		clear(heights)
		var best productionGapRect
		for row := 0; row < g.rows; row++ {
			if err := ctx.Err(); err != nil {
				return largest, widest, total, err
			}
			stack = stack[:0]
			for col := 0; col <= g.columns; col++ {
				height, start := 0, col
				if col < g.columns {
					if !g.cells[row*g.columns+col] {
						height = heights[col] + 1
					}
					heights[col] = height
				}
				for len(stack) > 0 && stack[len(stack)-1].height > height {
					previous := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					start = previous.start
					x, y := start*g.step, (row+1-previous.height)*g.step
					rect := productionGapRect{x, y, min(g.width, col*g.step) - x, min(g.height, (row+1)*g.step) - y}
					if pass == 0 && rect.area() > largest.area() {
						largest = rect
					}
					if rect.usableArea() > best.usableArea() {
						best = rect
					}
				}
				if height > 0 && (len(stack) == 0 || stack[len(stack)-1].height < height) {
					stack = append(stack, bar{start, height})
				}
			}
		}
		usable := best.usableArea()
		if usable == 0 {
			break
		}
		widest = max(widest, usable)
		total += usable
		for y := best.y; y < best.y+best.height; y += g.step {
			for x := best.x; x < best.x+best.width; x += g.step {
				g.cells[(y/g.step)*g.columns+x/g.step] = true
			}
		}
	}
	return largest, widest, total, nil
}
