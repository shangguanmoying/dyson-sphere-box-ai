package build

import "DysonSphereBox/utils/exact"

import "math"

// shortenResidualFurnaceInlets 缩短共供补量炉的独占末端，使满料时也能吃满原料。
// 已完成的共同带路保留前驱和所有机口。缩短后照常复核货物采样、原型净空、真实跨度和规范流量。
func (b *builder) shortenResidualFurnaceInlets() error {
	required := map[*placed]materialRate{}
	for _, route := range b.transportRoutes {
		if exact.Sign(route.residualFeedCapacity) <= 0 {
			continue
		}
		arm := route.machineEnds[1]
		if arm == nil || arm.input == nil || arm.output == nil || arm.output.record.RecipeID <= 0 || !surfaceIsBelt(arm.input.record.ItemID) {
			return mallUnsupported("补量炉缺少真实原料端")
		}
		required[arm] = exact.Add(required[arm], route.residualFeedCapacity)
		route.mallGrossRate[1] = route.residualFeedCapacity
	}
	for _, arm := range b.all {
		demand := required[arm]
		if exact.Sign(demand) == 0 {
			continue
		}
		current, err := flyEntityInserterCapacity(arm)
		if err != nil {
			return err
		}
		if exact.Cmp(current, demand) >= 0 {
			continue
		}
		reach := int(arm.record.Parameters[0])
		newReach := reach - 1
		for newReach > 0 && exact.Cmp(inserterCapacityPerMinute(b.setting.InserterLv, newReach), demand) < 0 {
			newReach--
		}
		host := arm.input
		if newReach == 0 || host.output != nil || host.input != nil || math.Abs(arm.a.z-arm.b.z) > .01 {
			return mallUnsupported("共供补量炉的原料带末端无法缩短到额定机距")
		}
		for _, other := range b.all {
			if other != arm && other.input == host {
				return mallUnsupported("补量炉的带端另有实际取货设备")
			}
		}
		dx, dy := arm.b.x-arm.a.x, arm.b.y-arm.a.y
		length := math.Hypot(dx, dy)
		if length <= float64(reach-newReach) {
			return mallUnsupported("补量机口没有真实的同向缩短距离")
		}
		scale := float64(reach-newReach) / length
		dx, dy = dx*scale, dy*scale
		shift([]*placed{host}, dx, dy, 0)
		arm.a.x, arm.a.y = arm.a.x+dx, arm.a.y+dy
		arm.record.Parameters = []int32{int32(newReach)}
	}
	return nil
}
