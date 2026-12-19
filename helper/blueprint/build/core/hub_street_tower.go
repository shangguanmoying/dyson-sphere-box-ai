package build

import "DysonSphereBox/utils/exact"

// Dock one existing shared supply tower to the street when most of its
// physical traffic belongs to this region. It still serves the other rows.
func (b *builder) dockHubStreetTower(region, other []denseSpatialUnit, plan *hubStreetPlan) ([]denseSpatialUnit, []denseSpatialUnit) {
	inside := map[*placed]bool{}
	for _, u := range region {
		for _, p := range u.entities {
			inside[p] = true
		}
	}
	type traffic struct {
		total materialRate
		local materialRate
		ports int
	}
	flows := map[*placed]traffic{}
	for _, r := range b.transportRoutingRoutes() {
		if r.boundary == nil || !surfaceIsStation(r.boundary.record.ItemID) || !exact.IsPositive(r.rate) {
			continue
		}
		view := flows[r.boundary]
		view.total = exact.Add(view.total, r.rate)
		if r.from == nil && inside[r.end] || r.to == nil && inside[r.start] {
			view.local = exact.Add(view.local, r.rate)
			view.ports++
		}
		flows[r.boundary] = view
	}
	best, winning := -1, exact.Zero()
	for i, unit := range other {
		var tower *placed
		if len(unit.transportRows()) > 0 {
			continue
		}
		for _, p := range unit.entities {
			if surfaceIsStation(p.record.ItemID) {
				if tower != nil {
					tower = nil
					break
				}
				tower = p
			}
		}
		view := flows[tower]
		if view.ports >= 2 && exact.Cmp(view.local, exact.Mul(view.total, exact.Frac(3, 5))) >= 0 && exact.Cmp(view.local, winning) > 0 {
			best, winning = i, view.local
			plan.tower = tower
		}
	}
	if best >= 0 {
		region = append(region, other[best])
		other = append(other[:best], other[best+1:]...)
	}
	return region, other
}

// Read back the actually used port map after the ordinary same-material port
// exchange. One physical route consumes one real tower port and stock slot.
func (b *builder) hubStreetTowerPorts(plan *hubStreetPlan, routes []*transportRoute, alive map[*placed]bool) (int, materialRate, error) {
	if plan.tower == nil {
		return 0, exact.Zero(), nil
	}
	if !alive[plan.tower] || len(plan.tower.record.Parameters) != 2048 {
		return 0, exact.Zero(), hubStreetError("高流量区缺少落位后的实物共享塔")
	}
	attached := map[*placed]bool{}
	for _, link := range b.stationLinks {
		if link.tower == plan.tower && alive[link.belt] && alive[link.head] &&
			(link.belt.input == plan.tower || link.belt.output == plan.tower) {
			attached[link.head] = true
		}
	}
	count, rate := 0, exact.Zero()
	seen := map[*placed]bool{}
	for _, r := range routes {
		if r.boundary != plan.tower {
			continue
		}
		var head *placed
		if r.from == nil && r.to != nil && plan.owners[r.to.owner] {
			head = r.start
		}
		if r.to == nil && r.from != nil && plan.owners[r.from.owner] {
			head = r.end
		}
		if head == nil {
			continue
		}
		if !attached[head] {
			return 0, exact.Zero(), hubStreetError("高流量区的出入货未绑定共享塔的真实带口")
		}
		if !seen[head] {
			seen[head] = true
			count++
			rate = exact.Add(rate, r.rate)
		}
	}
	return count, rate, nil
}
