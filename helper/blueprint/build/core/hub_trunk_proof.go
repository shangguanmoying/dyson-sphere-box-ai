package build

import "DysonSphereBox/utils/exact"

// 文件职责：独立从实际站塔及连续带证明外供过滤主干的唯一单品源。

import "DysonSphereBox/helper/blueprint"

// externalHubTrunkSource 检查同一单品塔库存实际出带、塔到主干的连续前缀与所有旁路。
// 使用：共享主干的物料规则。边界：额定容量仍由标准轨与过滤臂证明，不假设塔输出集装。
func (b *builder) externalHubTrunkSource(route *transportRoute, alive map[*placed]bool) ([]*placed, error) {
	fail := func(reason string) ([]*placed, error) {
		return nil, &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "单品塔主干不完整：" + reason}
	}
	if route == nil || route.from != nil || route.edge.FlowKind != "external-input" || route.inputRole != recipeInputRole ||
		route.start == nil || !alive[route.start] || route.boundary == nil || !alive[route.boundary] ||
		!surfaceIsStation(route.boundary.record.ItemID) || len(route.filters) != 0 {
		return fail("缺少真实外供边界")
	}
	var found *stationTransportLink
	for i := range b.stationLinks {
		link := &b.stationLinks[i]
		if link.head != route.start {
			continue
		}
		if found != nil || link.item != route.edge.ItemID || link.tower != route.boundary || link.output ||
			link.belt == nil || !alive[link.belt] || link.belt.input != link.tower || link.belt.record.InputFromSlot != int8(link.slot) ||
			link.slot < 0 || link.slot >= 12 || !exact.Equal(link.rate, route.rate) {
			return fail("塔口物料、方向、供给份额或身份不符")
		}
		found = link
	}
	if found == nil {
		return fail("外供头没有登记的实物塔口")
	}
	tower := found.tower
	params := tower.record.Parameters
	port := 192 + found.slot*4
	if len(params) != 2048 || params[port] != 1 || params[port+1] < 1 || params[port+1] > 5 {
		return fail("塔没有任何对应的实物出带槽")
	}
	stock := (params[port+1] - 1) * 6
	if int(params[stock]) != found.item || params[stock+1] != 2 || params[stock+3] <= 0 {
		return fail("塔库存未按实际物料配置")
	}
	prefix, err := denseMaterialDirectedPath(found.belt, route.start, alive)
	if err != nil || len(prefix) != len(found.path)+1 {
		return fail("塔径向接驳断链")
	}
	for i, node := range found.path {
		if prefix[len(prefix)-2-i] != node {
			return fail("塔径向接驳与真实带不一致")
		}
	}
	full := append(append([]*placed(nil), prefix[:len(prefix)-1]...), route.path...)
	if len(route.path) == 0 || route.path[0] != route.start {
		return fail("物理供给没有完整带路")
	}
	allowed := map[*placed]bool{}
	for _, p := range full {
		allowed[p] = true
	}
	for _, p := range b.all {
		if allowed[p.output] && !allowed[p] && p != tower {
			return fail("进入单品塔主干前出现额外带或分拣器喂料")
		}
	}
	return full, nil
}
