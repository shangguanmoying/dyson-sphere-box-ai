package build

// 文件职责：按蓝图图表的 production 口径测量最终记录的连续空框，并提供候选软代价。
// 使用：生成入口为适合比较的任务启用一次，终检度量对该任务中的新旧布局一视同仁。
// 边界：不修改布局或规则，不把传送带、分拣器、分流器等算为生产占用，不参与公开 JSON。

import (
	"context"
	"math"
	"sync"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
	"DysonSphereBox/helper/quant"
)

// productionGapObjectiveKey 职责：标记任务软目标；使用：生成上下文；边界：不覆盖规则或验收参数。
type productionGapObjectiveKey struct{}

// WithProductionGapObjective 职责：为整个生成任务启用生产空框择优；使用：在候选派生前调用；
// 边界：只影响同任务的最终排序，包括旧候选；不增加候选或降低硬验收要求。
func WithProductionGapObjective(ctx context.Context) context.Context {
	return context.WithValue(ctx, productionGapObjectiveKey{}, true)
}

// productionGapObjectiveEnabled 职责：读取同面积的空框评分开关；使用：终检度量；边界：所有任务均先比较占地。
func productionGapObjectiveEnabled(ctx context.Context) bool {
	enabled, _ := ctx.Value(productionGapObjectiveKey{}).(bool)
	return enabled
}

// productionGapMetrics 职责：携带最大空框及宽空框分布；使用：同任务最终候选比较；
// 边界：仅存值，缺少投影或超出度量预算时 complete 为 false。
type productionGapMetrics struct {
	enabled, complete bool
	largest           productionGapRect
	widestBlank       int
	wideBlankSum      int64
}

// productionGapCellBudget 职责：限定一次候选度量的栅格工作量；使用：累计非空生产区采样格数；
// 边界：纯空区直接计算，不为复杂大图分配无限栅格或改变其有效性。
const productionGapCellBudget = 2 * 1024 * 1024

// productionGapOriginLatitude 职责：从结构化粘贴位置计算图表默认纬度原点；使用：密铺显式选区；
// 边界：无提示或多区按名义格距投影，沿用密铺提示的两位小数精度。
func productionGapOriginLatitude(doc blueprint.Document, plan *SurfacePlan) (float64, bool) {
	if plan == nil || plan.LatitudeZoneLabel == "" || len(doc.Areas) != 1 || doc.CursorTargetArea != int32(doc.Areas[0].Index) {
		return 0, false
	}
	degrees := math.RoundToEven(plan.LatitudeDegrees*100)/100 - float64(doc.CursorOffset.Y)*.36
	return degrees, math.Abs(degrees) <= 90
}

// productionGapNominalGrid 职责：保持图表原版赤道细格的米长；使用：建造盒投影；边界：保持图表的 float32 纬度步长。
const productionGapNominalGrid = 200.2 * float64(float32(2*float64(float32(math.Pi))/1000))

// productionGapEastScale 职责：按建筑中心纬度和所属区经向分段换算东西方向；使用：旋转后的米制投影；边界：极点或无锚点时沿用图表的名义值。
func productionGapEastScale(y float64, segments int16, latitude float64, known bool) float64 {
	if known && segments > 0 {
		meters := 200.2 * math.Cos((latitude+y*.36)*math.Pi/180) * 2 * math.Pi / (5 * float64(segments))
		if meters > 1e-4 {
			return productionGapNominalGrid / meters
		}
	}
	return 1
}

// productionGapFactories 职责：派生与图表 speeds 表相同的设备集合；使用：最终建筑按原型过滤；
// 边界：机器是否配置配方、启用生产或叠层不改变投影。
var productionGapFactories = sync.OnceValues(func() (map[int16]bool, error) {
	data, err := quant.LoadDataset("")
	if err != nil {
		return nil, err
	}
	factories := make(map[int16]bool)
	for _, recipe := range data.Recipes {
		for _, item := range recipe.Factories {
			if item >= 2000 && data.ByID[item].Speed > 0 {
				factories[int16(item)] = true
			}
		}
	}
	return factories, nil
})

// measureProductionGap 职责：统计 Area 内连续空框；使用：终检度量及解码结果的离线核对；
// 边界：独立裁剪每区，纯空 Area 计全区，零尺寸计零，缺少可信几何时只降级软目标。
// 逻辑流：1. 按原型及 Area 分组 => 2. 复用建造盒 yaw 并投影到栅格 => 3. 查找最大空框和多块可用空白。
func measureProductionGap(ctx context.Context, doc blueprint.Document, plan *SurfacePlan) (productionGapMetrics, error) {
	metrics := productionGapMetrics{enabled: true}
	factories, err := productionGapFactories()
	if err != nil {
		return metrics, nil
	}
	catalog, err := placement.LoadCatalog()
	if err != nil {
		return metrics, nil
	}
	records := make(map[int8][]blueprint.Building)
	for _, record := range doc.Buildings {
		if factories[record.ItemID] || surfaceIsStation(record.ItemID) {
			records[record.AreaIndex] = append(records[record.AreaIndex], record)
		}
	}
	latitude, knownLatitude := productionGapOriginLatitude(doc, plan)
	plane := newPlanarRuleEncoding()
	budget := productionGapCellBudget
	for _, area := range doc.Areas {
		if err := ctx.Err(); err != nil {
			return metrics, err
		}
		buildings := records[area.Index]
		delete(records, area.Index)
		width, height := int(area.Width), int(area.Height)
		if width <= 0 || height <= 0 {
			continue
		}
		if len(buildings) == 0 {
			rect := productionGapRect{width: width, height: height}
			metrics.addArea(rect, rect.usableArea(), rect.usableArea())
			continue
		}
		grid := newProductionGapGrid(width, height)
		budget -= grid.columns * grid.rows
		if budget < 0 {
			return metrics, nil
		}
		grid.cells = make([]bool, grid.columns*grid.rows)
		for _, record := range buildings {
			if err := ctx.Err(); err != nil {
				return metrics, err
			}
			x, y := float64(record.LocalOffset.X), float64(record.LocalOffset.Y)
			scale := productionGapEastScale(y, area.AreaSegments, latitude, knownLatitude)
			boxes, err := catalog.Shapes(record.ItemID, record.ModelIndex)
			if err != nil {
				return metrics, nil
			}
			for _, shape := range boxes {
				box, err := plane.colliderBox(vector{}, record.Yaw, shape)
				if err != nil {
					return metrics, nil
				}
				grid.markBox(box, x, y, scale)
			}
		}
		largest, wide, total, err := grid.emptyRects(ctx)
		if err != nil {
			return metrics, err
		}
		metrics.addArea(largest, wide, total)
	}
	metrics.complete = len(records) == 0
	return metrics, ctx.Err()
}

// addArea 职责：累计按 Area 隔离的空白分布；使用：度量最终文档；边界：矩形不会跨 Area 拼接。
func (m *productionGapMetrics) addArea(largest productionGapRect, wide, total int) {
	if largest.area() > m.largest.area() {
		m.largest = largest
	}
	m.widestBlank = max(m.widestBlank, wide)
	m.wideBlankSum += int64(total)
}

// productionGapCost 职责：权衡空框和真实线路；使用：面积相同且达标的最终布局；
// 边界：空白加权最多增加 22% 面积代价，漏测采用上界，不参与跨面积比较或剪枝。
func productionGapCost(metrics LayoutMetrics) float64 {
	gap := metrics.productionGap
	penalty := .22 * metrics.EnvelopeArea
	if gap.complete {
		// 大空框与多个邻近宽空框一起计入，降低单台机器把一块空地截成几块的收益。
		penalty = min(penalty, .3*float64(gap.widestBlank)+.2*float64(gap.wideBlankSum))
	}
	entities := float64(metrics.entityCount) + metrics.TotalBeltLengthMeters/(4*planarGridLength)
	return (metrics.EnvelopeArea + penalty) * entities
}
