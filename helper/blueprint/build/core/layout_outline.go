package build

import (
	"fmt"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
)

// 文件职责：在厂区四边识别伸出主体的狭长产线或接线走廊。所有尺度使用建造格，
// 既检查实体装箱，也检查编码前最终位置，允许正常的单排工厂、短接头及边缘空隙。

type outlineSlice struct{ low, high float64 }

// checkLayoutOutline 按四格宽切片测量横纵厚度。主体以切片厚度的上四分位数估计，
// 从各边向内数连续窄片；仅在外伸同时超过绝对长度、厂区跨度比例和自身厚度时拒绝。
func checkLayoutOutline(count int, point func(int) [2]float64) error {
	if count < 3 {
		return nil
	}
	lo := [2]float64{math.Inf(1), math.Inf(1)}
	hi := [2]float64{math.Inf(-1), math.Inf(-1)}
	for i := 0; i < count; i++ {
		p := point(i)
		for axis, v := range p {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("厂区轮廓存在非有限坐标")
			}
			lo[axis], hi[axis] = math.Min(lo[axis], v), math.Max(hi[axis], v)
		}
	}
	var profiles [2][]outlineSlice
	var step [2]float64
	for axis := range profiles {
		span := hi[axis] - lo[axis]
		if math.IsInf(span, 0) {
			return fmt.Errorf("厂区轮廓跨度超出可表示范围")
		}
		if span < 16 || hi[1-axis]-lo[1-axis] < 11 {
			continue
		}
		step[axis] = math.Max(4, span/2048)
		profiles[axis] = make([]outlineSlice, int(math.Floor(span/step[axis]))+1)
		for i := range profiles[axis] {
			profiles[axis][i] = outlineSlice{math.Inf(1), math.Inf(-1)}
		}
	}
	if len(profiles[0]) == 0 && len(profiles[1]) == 0 {
		return nil
	}
	for i := 0; i < count; i++ {
		p := point(i)
		for axis, bins := range profiles {
			if len(bins) > 0 {
				bin := &bins[int(math.Floor((p[axis]-lo[axis])/step[axis]))]
				bin.low, bin.high = math.Min(bin.low, p[1-axis]), math.Max(bin.high, p[1-axis])
			}
		}
	}
	for axis, bins := range profiles {
		if len(bins) == 0 {
			continue
		}
		widths := make([]float64, len(bins))
		for i, bin := range bins {
			widths[i] = math.Max(0, bin.high-bin.low+1)
		}
		slices.Sort(widths)
		body := widths[3*len(widths)/4]
		if body < 12 {
			continue
		}
		narrow := math.Max(4, .23*body)
		for _, side := range []int{-1, 1} {
			run, width := 0, 0.
			for i := range bins {
				j := i
				if side > 0 {
					j = len(bins) - 1 - i
				}
				thickness := math.Max(0, bins[j].high-bins[j].low+1)
				if thickness > narrow {
					break
				}
				run++
				width = math.Max(width, thickness)
			}
			// 边缘切片有不足整格的部分，只用保守的完整长度。
			length := float64(run-1) * step[axis]
			if length >= math.Max(16, math.Max(.12*(hi[axis]-lo[axis]), 2.5*width)) {
				return &blueprint.Error{Code: "GEN_E_SHAPE", Message: fmt.Sprintf("厂区边缘存在狭长外伸：长 %.1f 格、宽 %.1f 格，主体厚度 %.1f 格", length, width, body)}
			}
		}
	}
	return nil
}

// checkRecordOutline 使用单区游戏坐标或跨区的共同球面投影检查实体，避免直接拼接不同纬带的局部坐标。
func checkRecordOutline(encoding *surfaceEncoding, records []blueprint.Building, world []vector) error {
	commonFrame := true
	for i := 1; i < len(records); i++ {
		if records[i].AreaIndex != records[0].AreaIndex {
			commonFrame = false
			break
		}
	}
	if commonFrame || encoding.planar {
		return checkLayoutOutline(len(records), func(i int) [2]float64 {
			p := records[i].LocalOffset
			return [2]float64{float64(p.X), float64(p.Y)}
		})
	}
	points := make([]placement.Vector, len(world))
	for i, p := range world {
		points[i] = placement.Vector{p.x, p.y, p.z}
	}
	projected, err := physicalShapeProjection(points, false)
	if err != nil {
		return err
	}
	return checkLayoutOutline(len(projected), func(i int) [2]float64 {
		return [2]float64{projected[i].x / planarGridLength, projected[i].y / planarGridLength}
	})
}

// uniformProductionStrip 检查长轴是否由真正生产设备连续支撑，允许合理的塔口与供电空位。
// 同一区坐标每八格一段，两端都要有生产机，带和装饰无法单独把空白长条判为生产排。
func uniformProductionStrip(records []blueprint.Building, metrics LayoutMetrics) bool {
	if len(records) == 0 || metrics.EnvelopeArea <= 0 || metrics.FootprintArea < .55*metrics.EnvelopeArea {
		return false
	}
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, r := range records {
		if r.AreaIndex != records[0].AreaIndex {
			return false
		}
		p := [2]float64{float64(r.LocalOffset.X), float64(r.LocalOffset.Y)}
		for a, v := range p {
			lo[a], hi[a] = math.Min(lo[a], v), math.Max(hi[a], v)
		}
	}
	axis := 0
	if hi[1]-lo[1] > hi[0]-lo[0] {
		axis = 1
	}
	length := hi[axis] - lo[axis]
	if length < 16 || length > 65536 {
		return false
	}
	parts := max(2, int(math.Round(length/8)))
	occupied := make([]bool, parts)
	count := 0
	for _, r := range records {
		if r.RecipeID <= 0 {
			continue
		}
		v := float64(r.LocalOffset.X)
		if axis == 1 {
			v = float64(r.LocalOffset.Y)
		}
		k := min(parts-1, int((v-lo[axis])*float64(parts)/length))
		if !occupied[k] {
			occupied[k] = true
			count++
		}
	}
	return occupied[0] && occupied[parts-1] && count*4 >= parts*3
}
