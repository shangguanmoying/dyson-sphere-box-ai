package build

import "DysonSphereBox/utils/exact"

// matchWholeTransportRows 直接配对同一物料上速率完全相同的供需行。部分份额留给原有分配器，
// 整厂的真实份额数量严格减少时才选用这份方案；同速率多行保持原始顺序。
func matchWholeTransportRows(parts []transportRowAllocation, edge int, supply, demand []rowFlow, left, capacity materialRate) ([]transportRowAllocation, materialRate) {
	if len(supply) < 2 || len(demand) < 2 {
		return parts, left
	}
	available := make(map[string][]int)
	for i, to := range demand {
		if exact.IsPositive(to.remaining) && exact.Cmp(to.remaining, capacity) <= 0 && exact.Cmp(to.remaining, left) <= 0 {
			key := exact.CanonicalKey(to.remaining)
			available[key] = append(available[key], i)
		}
	}
	for i := range supply {
		from := &supply[i]
		key := exact.CanonicalKey(from.remaining)
		queue := available[key]
		if len(queue) == 0 || exact.Cmp(from.remaining, left) > 0 {
			continue
		}
		to := &demand[queue[0]]
		available[key] = queue[1:]
		parts = append(parts, transportRowAllocation{edge: edge, from: from.row, to: to.row, role: to.role, rate: from.remaining})
		left = exact.Sub(left, from.remaining)
		to.remaining, from.remaining = exact.Zero(), exact.Zero()
	}
	return parts, left
}
