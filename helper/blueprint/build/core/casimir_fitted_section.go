package build

// 职责：为普通相向制造机列提供窄截面、跨层产带和精确供剂宿主。
// 使用：已核销整数份额的工序轨；边界：保留实际臂、单件载荷和最终全部物理校验。

import (
	"context"
	"math"
	"slices"
)

type casimirSectionFitKey struct{}

func usesCasimirSectionFit(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	fit, _ := ctx.Value(casimirSectionFitKey{}).(bool)
	return fit
}

func fittedCasimirRack(ctx context.Context, p productionLine, rack shortRackPlan, paired bool) bool {
	return usesCasimirSectionFit(ctx) && paired && p.MachineType == 2 && rack.ribbonPitch > 0 &&
		len(rack.rails) == 3 && !rack.sharedCollider && !rack.ribbonNarrowFace
}

// fittedReturnBend 把产物的回折越过实际的独立原料轨，在两端回到分拣臂所处地面。
func fittedReturnBend(right float64, ys [2]float64) []vector {
	n := int(math.Ceil(math.Abs(ys[1] - ys[0])))
	points := make([]vector, n+1)
	for i := 0; i <= n; i++ {
		y := ys[0] + (ys[1]-ys[0])*float64(i)/float64(n)
		points[i] = vector{right, y, float64(min(i, n-i, 2))}
	}
	return points
}

// installFittedDose 经过每个实体宿主的精确横坐标，覆盖小数间距的独立喷涂机。
func (b *builder) installFittedDose(l *line) bool {
	if !usesCasimirSectionFit(b.generationCtx) || l.coaterInput != nil || len(l.coaters) == 0 {
		return false
	}
	coaters := slices.Clone(l.coaters)
	slices.SortFunc(coaters, func(a, c *placed) int {
		switch {
		case a.a.y < c.a.y:
			return -1
		case a.a.y > c.a.y:
			return 1
		}
		return 0
	})
	x, z := coaters[0].a.x, coaters[0].a.z
	item := productionSprayItem(l.info)
	if item == 0 {
		return false
	}
	for i, node := range coaters {
		if node.a.x != x || node.a.z != z || i > 0 && node.a.y-coaters[i-1].a.y < .5 {
			return false
		}
	}
	points := []vector{{x - 1, coaters[0].a.y - 1, z + 1}}
	for _, node := range coaters {
		from := points[len(points)-1]
		n := int(math.Ceil((node.a.y - from.y) / 1.4))
		for j := 1; j <= n; j++ {
			points = append(points, vector{from.x, from.y + (node.a.y-from.y)*float64(j)/float64(n), from.z})
		}
	}
	path := b.byPath(points)
	for _, node := range path {
		node.record.Yaw, node.record.Yaw2 = 0, 0
	}
	path[0].record.Parameters = []int32{int32(item), 0}
	l.coaterInput = path[0]
	l.all = append(slices.Clone(l.all), path...)
	b.coaterLinks[item] = append(b.coaterLinks[item], path[0])
	return true
}
