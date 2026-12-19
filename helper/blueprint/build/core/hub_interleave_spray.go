package build

// 文件职责：比较固定首尾下的供剂插入换位；
// 使用：相邻生产区已完成真实落位时；边界：原供剂实现负责重核全组和每一实际喷涂机。

import (
	"math"
	"slices"
)

// hubInterleaveSprayOrder 职责：缩短有出入朝向的供剂串供；使用：普通街道已分配塔口后；边界：第一口与末口固定。
func (b *builder) hubInterleaveSprayOrder(original, seed []*denseStationSprayMember, oldGain float64) ([]*denseStationSprayMember, float64) {
	if len(seed) > 48 {
		return seed, oldGain
	}
	pose := b.hubInterleaveEscapes()
	distance := func(a, c *denseStationSprayMember) float64 {
		p, q := a.exit.a, c.entry.a
		s, t := pose[a.exit], pose[c.entry]
		return math.Abs(p.x+s.x-q.x-t.x) + math.Abs(p.y+s.y-q.y-t.y) + 1.5*math.Abs(p.z-q.z)
	}
	cost := func(order []*denseStationSprayMember) float64 {
		sum := 0.
		for i := 1; i < len(order); i++ {
			sum += distance(order[i-1], order[i])
		}
		return sum
	}
	order, best := slices.Clone(seed), cost(seed)
	for range 4 {
		before := best
		for i := 1; i < len(order)-1; i++ {
			for j := 1; j < len(order)-1; j++ {
				if i == j {
					continue
				}
				trial := slices.Clone(order)
				member := trial[i]
				trial = slices.Delete(trial, i, i+1)
				trial = slices.Insert(trial, j, member)
				if score := cost(trial); score+1e-6 < best {
					order, best = trial, score
				}
			}
		}
		if best == before {
			break
		}
	}
	gain := cost(original) - best
	if best+1 >= cost(seed) || gain <= 1 {
		return seed, oldGain
	}
	return order, gain
}
