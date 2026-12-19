package build

// 文件职责：在物品槽、供需角色及真实带口约束下紧排塔库存。
// 使用：黑盒边界和共享塔场的容量规划；边界：只分配库存，不改规范物料流或物理路线。

import (
	"context"
	"sort"

	"DysonSphereBox/helper/blueprint"
)

// stationPortGroup 职责：保存需要同塔的同角色端口；使用：单条边界带或同一行的自产供剂等端口；边界：剩余流出口通过 extra 额外计费。
type stationPortGroup struct {
	item   stationItem
	routes []int
	extra  int
}

// packStationPortGroups 职责：先安排端口负载较大的角色，并填满现有兼容库存；使用：共享塔库存装箱的确定性基线；边界：不拆同塔组，未证明全局最少塔数。
func packStationPortGroups(ctx context.Context, groups []stationPortGroup, inventory stationInventory) ([]denseStationTower, error) {
	loads := make(map[stationItem]int)
	for _, group := range groups {
		loads[group.item] += len(group.routes) + group.extra
	}
	// 先集中消耗口较多的角色，避免零散小组占用最后一个物品槽或带口。
	sort.SliceStable(groups, func(i, j int) bool {
		a, b := groups[i], groups[j]
		if loads[a.item] != loads[b.item] {
			return loads[a.item] > loads[b.item]
		}
		if a.item.id != b.item.id {
			return a.item.id < b.item.id
		}
		if a.item.provide != b.item.provide {
			return !a.item.provide
		}
		return len(a.routes)+a.extra > len(b.routes)+b.extra
	})
	var towers []denseStationTower
	// 每组仅使用一个物品槽。优先复用同角色槽，同等条件下优先填满带口。
	for _, group := range groups {
		ports := len(group.routes) + group.extra
		if ports > 12 || !inventory.fits([]stationItem{group.item}) {
			return nil, &blueprint.Error{Code: "GEN_E_STATION_PORT", Message: "物流塔端口组超过物品槽或十二带口容量"}
		}
		best, bestUsed, bestReuse := -1, -1, false
		for i, tower := range towers {
			if i%32 == 0 && ctx.Err() != nil {
				return nil, &blueprint.Error{Code: "GEN_E_TIMEOUT", Message: "共享塔库存规划已取消"}
			}
			used := len(tower.routes) + tower.leftovers
			if used+ports > 12 {
				continue
			}
			reuse, conflict := false, false
			for _, item := range tower.items {
				if item.id == group.item.id {
					reuse, conflict = item == group.item, item != group.item
					break
				}
			}
			hasWarper := group.item.id == spaceWarperID || containsWarper(tower.items)
			if conflict || !reuse && len(tower.items) >= inventory.businessSlots(hasWarper) {
				continue
			}
			if best < 0 || reuse && !bestReuse || reuse == bestReuse && used > bestUsed {
				best, bestUsed, bestReuse = i, used, reuse
			}
		}
		if ctx.Err() != nil {
			return nil, &blueprint.Error{Code: "GEN_E_TIMEOUT", Message: "共享塔库存规划已取消"}
		}
		if best < 0 {
			best = len(towers)
			towers = append(towers, denseStationTower{})
		}
		tower := &towers[best]
		if !bestReuse {
			tower.items = append(tower.items, group.item)
		}
		tower.routes = append(tower.routes, group.routes...)
		tower.leftovers += group.extra
	}
	return towers, nil
}
