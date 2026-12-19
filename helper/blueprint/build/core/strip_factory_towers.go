package build

import (
	"context"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint/build/contract"
)

type stripTower struct {
	tower *placed
	stock []stationItem
}

func (t stripTower) stockSlot(port stripPort) int {
	for i, s := range t.stock {
		if s.id == port.item && s.provide != port.input {
			return i + 1
		}
	}
	return 0
}

// placeStripTowers 选择不同物料库存组合的星际塔。物料、收发方向、真实端口与实体一一对应。
func (b *builder) placeStripTowers(ctx context.Context, cells []stripCell, config contract.StationConfig) ([]stripWire, error) {
	var ports []stripPort
	occupied := &packingIndex{dense: b.policy.density == densityDense}
	for _, c := range cells {
		ports = append(ports, c.external...)
		shape, err := stripUnitContour(b, ctx, stripUnit{c.body, c.external})
		if err != nil {
			return nil, err
		}
		occupied.register(shape, 0, 0)
	}
	if len(cells) != 2 || len(ports) > 24 {
		return nil, stripFactoryError("两块工艺的边界超过双星际塔端口数")
	}
	lo, hi := bounds(b.all)
	pair, err := b.chooseStripTowerPair(ctx, occupied, ports, lo, hi, config)
	if err != nil {
		return nil, err
	}
	towers := make([]stripTower, 2)
	for i, items := range pair.inventory {
		at := pair.positions[i]
		b.owner = -1
		t := b.createStation(vector{}, items, config)
		t.record.Parameters[328] = 1
		for k := range 12 {
			t.record.Parameters[192+4*k], t.record.Parameters[193+4*k] = 0, 0
		}
		towers[i] = stripTower{t, items}
		shift([]*placed{t}, at.x, at.y, 0)
	}
	return b.attachStripTowerPorts(ports, towers)
}

func (b *builder) attachStripTowerPorts(ports []stripPort, towers []stripTower) ([]stripWire, error) {
	var allowed [][]bool
	if b.generationCtx != nil {
		if _, active := b.generationCtx.Value(stripFieldWindowKey{}).(stripFieldWindow); active {
			var err error
			allowed, err = b.stripFieldTowerSlots(b.generationCtx, ports, towers)
			if err != nil {
				return nil, err
			}
		}
	}
	costs := make([][]float64, len(ports))
	for i, p := range ports {
		costs[i] = make([]float64, 12*len(towers))
		for j, t := range towers {
			for slot := range 12 {
				idx := 12*j + slot
				if t.stockSlot(p) == 0 || allowed != nil && !allowed[i][idx] {
					costs[i][idx] = 1e7
					continue
				}
				head := denseStationOuter(t.tower.a, slot)
				dx, dy := head.x-t.tower.a.x, head.y-t.tower.a.y
				exit := head
				if math.Abs(dx) > math.Abs(dy) {
					exit.x += math.Copysign(2, dx)
				} else {
					exit.y += math.Copysign(2, dy)
				}
				outer := stripPortExit(p)
				q := p.tip.a
				q.x += 2 * outer.x
				q.y += 2 * outer.y
				costs[i][idx] = stripDistance(exit, q) + .25*stripDistance(head, p.tip.a)
			}
		}
	}
	assignment, ok := stripPortAssignment(costs)
	if !ok {
		return nil, stripFactoryError("没有同时满足方向、物料与单件负载的塔口匹配")
	}
	var wires []stripWire
	for i, p := range ports {
		column := assignment[i]
		t := towers[column/12]
		slot := column % 12
		stock := t.stockSlot(p)
		if !p.input {
			stock = 0
		}
		head := b.packedColliderStationPort(t.tower, slot, p.item, p.owner, stock, p.rate)
		link := b.stationLinks[len(b.stationLinks)-1]
		inner := link.path[0]
		port := stripPort{owner: p.owner, item: p.item, input: !p.input, rate: p.rate, tip: head, inner: inner}
		if p.input {
			wires = append(wires, stripWire{port, p, p.rate})
		} else {
			wires = append(wires, stripWire{p, port, p.rate})
		}
	}
	return wires, nil
}

func stripPortExit(p stripPort) vector {
	dx, dy := p.tip.a.x-p.inner.a.x, p.tip.a.y-p.inner.a.y
	n := math.Hypot(dx, dy)
	if n < 1e-8 {
		return vector{}
	}
	return vector{dx / n, dy / n, 0}
}

// stripPortAssignment 对多塔端口作最小总代价匹配，多余列自然保留为空口。
func stripPortAssignment(cost [][]float64) ([]int, bool) {
	n := len(cost)
	if n == 0 {
		return nil, true
	}
	m := len(cost[0])
	if m < n {
		return nil, false
	}
	u, v := make([]float64, n+1), make([]float64, m+1)
	match, prev := make([]int, m+1), make([]int, m+1)
	for row := 1; row <= n; row++ {
		match[0] = row
		col := 0
		low := make([]float64, m+1)
		used := make([]bool, m+1)
		for j := 1; j <= m; j++ {
			low[j] = math.Inf(1)
		}
		for {
			used[col] = true
			i := match[col]
			delta := math.Inf(1)
			next := 0
			for j := 1; j <= m; j++ {
				if used[j] {
					continue
				}
				d := cost[i-1][j-1] - u[i] - v[j]
				if d < low[j] {
					low[j], prev[j] = d, col
				}
				if low[j] < delta {
					delta, next = low[j], j
				}
			}
			if next == 0 || math.IsInf(delta, 1) {
				return nil, false
			}
			for j := 0; j <= m; j++ {
				if used[j] {
					u[match[j]] += delta
					v[j] -= delta
				} else {
					low[j] -= delta
				}
			}
			col = next
			if match[col] == 0 {
				break
			}
		}
		for col != 0 {
			j := prev[col]
			match[col] = match[j]
			col = j
		}
	}
	output := slices.Repeat([]int{-1}, n)
	for j := 1; j <= m; j++ {
		if i := match[j]; i > 0 {
			if cost[i-1][j-1] >= 1e7 {
				return nil, false
			}
			output[i-1] = j - 1
		}
	}
	return output, !slices.Contains(output, -1)
}
