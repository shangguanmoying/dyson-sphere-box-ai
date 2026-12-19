package build

import (
	"context"
	"math"
	"sort"
)

const foundryThroughRails = 26

func usesFoundryThroughRails(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	profile, _ := ctx.Value(planarFoundryProfileKey{}).(int)
	return profile+1 == foundryThroughRails || isCompactFoundryTrackProfile(profile+1)
}

// throughRailPoints samples straight strokes at the normal physical chord
// limit. Anchors and turns are reused exactly; any overlap is checked by the
// same router index used for ordinary routes.
func throughRailPoints(env *transportEnvironment, way []vector) []vector {
	points := []vector{way[0]}
	for i := 1; i < len(way); i++ {
		a, c := way[i-1], way[i]
		if a == c {
			continue
		}
		length := transportShortcutLength(transportShortcutCenter(env.densePorts, a), transportShortcutCenter(env.densePorts, c))
		n := max(1, int(math.Ceil(length/(denseRouteMaximumSpan-.04))))
		for j := 1; j < n; j++ {
			f := float64(j) / float64(n)
			points = append(points, vector{x: a.x + (c.x-a.x)*f, y: a.y + (c.y-a.y)*f, z: a.z + (c.z-a.z)*f})
		}
		points = append(points, c)
	}
	return points
}

// tryFoundryThroughDose directly connects the actual supply hosts at z=1.
// Within a bank, each host is on one straight shared track. Two opposite
// banks use a short transverse stroke with the same tangents at the hosts.
func (env *transportEnvironment) tryFoundryThroughDose(route *transportRoute) []vector {
	if env.densePorts == nil || route.edge.FlowKind != "station-spray-chain" || route.start == nil || route.end == nil ||
		route.from == nil || route.to == nil || route.to.line == nil || route.start.a.z != 1 || route.end.a.z != 1 ||
		route.end != route.to.line.coaterInput {
		return nil
	}
	source, target := route.start, route.end
	a, c := source.a, target.a
	out := env.densePorts.outward(source, vector{y: 1}, true)
	back := env.densePorts.outward(target, vector{y: -1}, false)
	in := vector{x: -back.x, y: -back.y}
	if out.x != 0 || in.x != 0 {
		return nil
	}
	var best []vector
	bestLength := math.Inf(1)
	test := func(way []vector) {
		points := throughRailPoints(env, way)
		if len(points) < 2 || len(points) > 45 || len(best) > 0 && len(points) > len(best) {
			return
		}
		length := 0.
		for i := 1; i < len(way); i++ {
			length += math.Hypot(way[i].x-way[i-1].x, way[i].y-way[i-1].y)
		}
		if len(points) == len(best) && length >= bestLength-1e-6 {
			return
		}
		if !env.denseLongBeltCandidateClear(points, source, target) {
			return
		}
		best, bestLength = points, length
	}
	if math.Abs(a.x-c.x) < 1e-6 && out == in && out.y*(c.y-a.y) > .8 {
		test([]vector{a, c})
		for _, stem := range []float64{1, 1.1, .9, .75, 1.25} {
			if out.y*(c.y-a.y) <= 2*stem+.4 {
				continue
			}
			test([]vector{a, {x: a.x, y: a.y + out.y*stem, z: 1}, {x: c.x, y: c.y - in.y*stem, z: 1}, c})
		}
	}
	for _, extension := range []float64{.9, 1.4, 2, 3, 4, 5} {
		low, high := a.y+out.y*extension, c.y-in.y*extension
		for _, cross := range []float64{low, high} {
			if out.y*(cross-a.y) < .8 || in.y*(c.y-cross) < .8 {
				continue
			}
			test([]vector{a, {x: a.x, y: cross, z: 1}, {x: c.x, y: cross, z: 1}, c})
		}
		near, far := vector{x: a.x, y: low, z: 1}, vector{x: c.x, y: high, z: 1}
		if math.Hypot(near.x-far.x, near.y-far.y) > .8 {
			test([]vector{a, near, far, c})
		}
		middle := (a.x + c.x) / 2
		for _, delta := range []float64{0, 1, -1, 1.5, -1.5, 2, -2, 3, -3} {
			corner := middle + delta
			if math.Abs(corner-a.x) < .8 || math.Abs(corner-c.x) < .8 || math.Abs(high-low) < .8 {
				continue
			}
			test([]vector{a, near, {x: corner, y: low, z: 1}, {x: corner, y: high, z: 1}, far, c})
		}

	}
	if len(best) == 0 {
		return nil
	}
	return best[1:]
}

// foundryThroughIronU preserves both rail tangent headings but removes
// unit-length sampling in the clear transverse section.
func (env *transportEnvironment) foundryThroughIronU(a, c vector, sign, clearance float64) []vector {
	turn := math.Max(a.x, c.x) + clearance
	if sign < 0 {
		turn = math.Min(a.x, c.x) - clearance
	}
	return throughRailPoints(env, []vector{a, {x: turn, y: a.y}, {x: turn, y: c.y}, c})
}

// orderFoundryThroughInputs reserves the most constrained tower ingresses
// first. The physical source mapping and canonical allocation are untouched.
func (b *builder) orderFoundryThroughRoutes(routes []*transportRoute) {
	if b.denseStationSprayNetwork == nil {
		return
	}
	ranks := map[*placed]int{}
	position := 0
	for _, group := range b.denseStationSprayNetwork.groups {
		for _, member := range group.members {
			if member.exit != nil {
				ranks[member.exit] = position
				position++
			}
		}
	}

	rank := func(r *transportRoute) int {
		if r.edge.FlowKind == "station-spray-chain" {
			return 0
		}
		if r.from == nil && r.to != nil && r.inputRole == recipeInputRole {
			return 1
		}
		if usesFoundryPairedDose(b.generationCtx) {
			if r.from != nil && r.to != nil && !r.foundryOverflow {
				return 2
			}
			return 3
		}
		if r.to == nil && r.from != nil && r.edge.FlowKind == "target-output" {
			return 2
		}
		return 3
	}
	distance := func(r *transportRoute) float64 {
		if r.start == nil || r.end == nil {
			return math.Inf(1)
		}
		a, c := r.start.a, r.end.a
		return math.Abs(a.x-c.x) + math.Abs(a.y-c.y)
	}
	sort.SliceStable(routes, func(i, j int) bool {
		a, c := routes[i], routes[j]
		ar, cr := rank(a), rank(c)
		if ar != cr {
			return ar < cr
		}
		if ar == 0 {
			return ranks[a.start] < ranks[c.start]
		}
		if ar == 1 || ar == 2 {
			return distance(a) < distance(c)
		}
		return false
	})
}

// tryFoundryThroughOre lays a direct dedicated rail from an actual radial
// tower port to the row's first intake. A lane keeps its own full capacity.
func (env *transportEnvironment) tryFoundryThroughOre(route *transportRoute, preferred vector) []vector {
	if env.densePorts == nil || route.from != nil || route.to == nil || route.start == nil || route.end == nil ||
		route.inputRole != recipeInputRole || route.edge.FlowKind != "external-input" || route.routingEntry != nil ||
		route.boundary == nil || !surfaceIsStation(route.boundary.record.ItemID) {
		return nil
	}
	a, c := route.start, route.end
	if a.a.z != 0 || c.a.z != 0 {
		return nil
	}
	out := env.densePorts.outward(a, preferred, true)
	back := env.densePorts.outward(c, vector{x: -1}, false)
	var best []vector
	bestLength := math.Inf(1)
	test := func(way []vector) {
		points := throughRailPoints(env, way)
		if len(points) < 2 || len(points) > 32 || len(best) > 0 && len(points) > len(best) {
			return
		}
		distance := 0.
		for i := 1; i < len(way); i++ {
			distance += math.Hypot(way[i].x-way[i-1].x, way[i].y-way[i-1].y) + math.Abs(way[i].z-way[i-1].z)
		}
		if len(best) == len(points) && distance >= bestLength-1e-6 {
			return
		}
		if env.denseLongBeltCandidateClear(points, a, c) {
			best, bestLength = points, distance
		}
	}
	for _, first := range []float64{.9, 1.3, 1.65, 2.15, 3.1} {
		for _, last := range []float64{.9, 1.3, 1.65, 2.15} {
			o := vector{x: a.a.x + out.x*first, y: a.a.y + out.y*first}
			i := vector{x: c.a.x + back.x*last, y: c.a.y + back.y*last}
			if math.Hypot(o.x-i.x, o.y-i.y) > .55 {
				test([]vector{a.a, o, i, c.a})
			}
			for _, turn := range []vector{{x: o.x, y: i.y}, {x: i.x, y: o.y}} {
				test([]vector{a.a, o, turn, i, c.a})
			}
			if first == 1.3 && last == 1.3 {
				o.z, i.z = 1, 1
				if math.Hypot(o.x-i.x, o.y-i.y) > .8 {
					test([]vector{a.a, o, i, c.a})
				}
			}
		}
	}
	if len(best) == 0 {
		return nil
	}
	return best[1:]
}
