package build

// 职责：按实际区域单件物料份额分配物流塔库存和带口。
// 使用：普通塔的整数工序轨候选；边界：最终仍执行公共物料、碰撞、槽位及喷涂核验。

import (
	"fmt"
	"slices"
	"sort"

	"DysonSphereBox/utils/exact"
)

// assignRibbonStationRegions 按实物行的区域核销，为每区配置本地大宗进料塔，余下带口使用公共塔。
// 保留原最少塔数、各条规范份额、供剂和真实塔口的单件容量。
func (b *builder) assignRibbonStationRegions(plan *denseStationBoundaryPlan, inventory stationInventory, regions map[*transportRow]int, count int) bool {
	if count < 2 || len(plan.towers) != count+1 || !plan.proven {
		return false
	}
	type family struct {
		item  int
		lanes [][]int
		total float64
		rate  materialRate
	}
	byItem := make(map[int]*family)
	for i, r := range plan.routes {
		zone, ok := regions[r.to]
		if !ok || zone < 0 || zone >= count || r.from != nil || r.inputRole != recipeInputRole {
			continue
		}
		item := r.edge.ItemID
		f := byItem[item]
		if f == nil {
			f = &family{item: item, lanes: make([][]int, count)}
			byItem[item] = f
		}
		f.lanes[zone] = append(f.lanes[zone], i)
		f.total++
		f.rate = exact.Add(f.rate, r.rate)
	}
	families := make([]*family, 0, len(byItem))
	for _, f := range byItem {
		if !slices.ContainsFunc(f.lanes, func(lanes []int) bool { return len(lanes) == 0 }) {
			families = append(families, f)
		}
	}
	sort.Slice(families, func(i, j int) bool {
		a, c := families[i], families[j]
		if a.total != c.total {
			return a.total > c.total
		}
		if !exact.Equal(a.rate, c.rate) {
			return exact.Cmp(a.rate, c.rate) > 0
		}
		return a.item < c.item
	})
	towers := make([]denseStationTower, count+1)
	assigned := make([]bool, len(plan.routes))
	for _, f := range families {
		role := stationItem{id: f.item}
		fits := true
		for zone, lanes := range f.lanes {
			t := towers[zone]
			if len(t.routes)+len(lanes) > 12 || !inventory.fits(append(t.items, role)) {
				fits = false
				break
			}
		}
		if !fits {
			continue
		}
		for zone, lanes := range f.lanes {
			t := &towers[zone]
			t.items = append(t.items, role)
			t.routes = append(t.routes, lanes...)
			for _, i := range lanes {
				assigned[i] = true
			}
		}
	}
	central := &towers[count]
	for i, r := range plan.routes {
		if assigned[i] {
			continue
		}
		role := stationItem{id: r.edge.ItemID, provide: r.to == nil}
		if slices.Contains(central.items, stationItem{id: role.id, provide: !role.provide}) {
			return false
		}
		if !slices.Contains(central.items, role) {
			central.items = append(central.items, role)
		}
		central.routes = append(central.routes, i)
	}
	if len(central.routes) == 0 || len(central.routes) > 12 || !inventory.fits(central.items) ||
		slices.ContainsFunc(towers[:count], func(t denseStationTower) bool { return len(t.routes) == 0 }) {
		return false
	}
	plan.towers = towers
	placed := 0
	for i, r := range plan.routes {
		if assigned[i] {
			r.placementWeight = 3
			placed++
		}
	}
	b.logistics.Checks = append(b.logistics.Checks, LogisticsCheck{RuleID: "casimir-ribbon-regional-ports", Status: "passed",
		Message: fmt.Sprintf("%d个区域独占%d条单件输入带；其余%d条实物边界经相同的公共塔库存和塔口核销", count, placed, len(central.routes))})
	return true
}
