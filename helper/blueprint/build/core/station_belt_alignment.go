package build

// 文件职责：从实际带间连接度量跨机排的连续斜带；使用：超密度物流塔候选择优；边界：不改变路由，不跨区域拼接局部坐标。

import (
	"math"

	"DysonSphereBox/helper/blueprint"
)

// stationDiagonalRuns 职责：统计与两个网格轴偏差均至少十度、连续长度达到八格的斜向主线；使用：终检后比较塔布局；边界：短口、汇流和超过五度的转向分开计量，跨层采用平面投影。
func stationDiagonalRuns(records []blueprint.Building) int {
	// 正数是唯一入带的数组下标加一，负数表示汇流。一条物理带不因多条规范物料路径而重复计算。
	previous := make([]int32, len(records))
	for i := range records {
		r := &records[i]
		j := int(r.OutputObjIdx)
		if !surfaceIsBelt(r.ItemID) || j < 0 || j >= len(records) || !surfaceIsBelt(records[j].ItemID) || r.AreaIndex != records[j].AreaIndex {
			continue
		}
		if previous[j] == 0 {
			previous[j] = int32(i + 1)
		} else {
			previous[j] = -1
		}
	}
	count := 0
	for i := range records {
		d, diagonal := stationDiagonalEdge(records, i)
		if !diagonal {
			continue
		}
		if from := previous[i]; from > 0 {
			if prior, ok := stationDiagonalEdge(records, int(from)-1); ok && stationBeltContinues(prior, d) {
				continue
			}
		}
		length := math.Hypot(d.x, d.y)
		at := i
		for length < 8 {
			next := int(records[at].OutputObjIdx)
			if previous[next] != int32(at+1) {
				break
			}
			v, ok := stationDiagonalEdge(records, next)
			if !ok || !stationBeltContinues(d, v) {
				break
			}
			length += math.Hypot(v.x, v.y)
			at, d = next, v
		}
		if length >= 8 {
			count++
		}
	}
	return count
}

// stationDiagonalEdge 职责：读取同一区域内一条实际斜带的平面位移；使用：识别长直段；边界：不计建筑端口、纯升降和沿轴接驳。
func stationDiagonalEdge(records []blueprint.Building, i int) (vector, bool) {
	r := &records[i]
	j := int(r.OutputObjIdx)
	if !surfaceIsBelt(r.ItemID) || j < 0 || j >= len(records) {
		return vector{}, false
	}
	to := &records[j]
	if !surfaceIsBelt(to.ItemID) || r.AreaIndex != to.AreaIndex {
		return vector{}, false
	}
	d := vector{x: float64(to.LocalOffset.X) - float64(r.LocalOffset.X), y: float64(to.LocalOffset.Y) - float64(r.LocalOffset.Y)}
	ax, ay := math.Abs(d.x), math.Abs(d.y)
	return d, min(ax, ay) > 0 && min(ax, ay) >= max(ax, ay)*math.Tan(10*math.Pi/180)
}

// stationBeltContinues 职责：判定两条实际出带是否沿同一方向延伸；使用：识别连续斜段；边界：允许五度内的落点误差，折返和直角均切断当前段。
func stationBeltContinues(a, b vector) bool {
	dot := a.x*b.x + a.y*b.y
	return dot > 0 && math.Abs(a.x*b.y-a.y*b.x) <= dot*math.Tan(5*math.Pi/180)
}
