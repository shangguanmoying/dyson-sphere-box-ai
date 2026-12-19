package build

// 文件职责：以已落位单元的真实接线数决定下一次排布顺序。
// 使用：短带候选先聚拢相互供料的机排、塔和箱，再由轮廓引擎寻找合法位置。
// 边界：每项连接代表一条实际运输份额，排序不改变份额、额定带宽或端口优先级。

import (
	"container/heap"
	"context"
)

// placementFrontier 职责：维护尚待放置的单元；使用：每落一个单元更新相邻端点；边界：堆下标仅用于本轮排序。
type placementFrontier struct {
	units, positions, contacts []int
	neighbors                  [][]int
}

func (f placementFrontier) Len() int { return len(f.units) }

// Less 职责：优先闭合最多悬空带；使用：有接点时先完成已能接齐的单元，断开分量从分支最多的设施展开；边界：同分依原顺序。
func (f placementFrontier) Less(a, b int) bool {
	i, j := f.units[a], f.units[b]
	if f.contacts[i] != f.contacts[j] {
		return f.contacts[i] > f.contacts[j]
	}
	if len(f.neighbors[i]) != len(f.neighbors[j]) {
		if f.contacts[i] > 0 {
			return len(f.neighbors[i]) < len(f.neighbors[j])
		}
		return len(f.neighbors[i]) > len(f.neighbors[j])
	}
	return i < j
}

func (f placementFrontier) Swap(i, j int) {
	f.units[i], f.units[j] = f.units[j], f.units[i]
	f.positions[f.units[i]], f.positions[f.units[j]] = i, j
}

func (f *placementFrontier) Push(v any) {
	i := v.(int)
	f.positions[i] = len(f.units)
	f.units = append(f.units, i)
}

func (f *placementFrontier) Pop() any {
	last := len(f.units) - 1
	i := f.units[last]
	f.units = f.units[:last]
	f.positions[i] = -1
	return i
}

// connectedPlacementOrder 职责：按网表生成可重复的装箱顺序；使用：端点归属确定之后；边界：无连接的单元也恰好输出一次，取消不交付部分排序。
func connectedPlacementOrder(ctx context.Context, neighbors [][]int) ([]int, error) {
	n := len(neighbors)
	f := placementFrontier{units: make([]int, n), positions: make([]int, n), contacts: make([]int, n), neighbors: neighbors}
	for i := range neighbors {
		f.units[i], f.positions[i] = i, i
	}
	heap.Init(&f)
	order := make([]int, 0, n)
	for f.Len() > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		i := heap.Pop(&f).(int)
		order = append(order, i)
		for _, j := range neighbors[i] {
			if f.positions[j] >= 0 {
				f.contacts[j]++
				heap.Fix(&f, f.positions[j])
			}
		}
	}
	return order, nil
}

// orderNativeProductionUnits 职责：把已投影的球面刚体重排为实物端口邻接序；使用：有实际原生位置选取自由的中心窗口；
// 边界：只重排整块，原型盒、纬向比例、固定约束和终检仍由原生装箱器负责。
func (b *builder) orderNativeProductionUnits(ctx context.Context, parts []polarUnitOccupancy) (*productionPlacement, error) {
	units := make([]denseSpatialUnit, len(parts))
	byFirst := make(map[*placed]int, len(parts))
	for i, part := range parts {
		if len(part.unit.entities) == 0 {
			return nil, nil
		}
		units[i] = part.unit
		byFirst[part.unit.entities[0]] = i
	}
	network, err := b.prepareProductionPlacement(ctx, units)
	if network == nil || err != nil {
		return nil, err
	}
	prior := append([]polarUnitOccupancy(nil), parts...)
	for i, unit := range units {
		parts[i] = prior[byFirst[unit.entities[0]]]
	}
	return network, nil
}
