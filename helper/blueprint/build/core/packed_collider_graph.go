package build

// 文件职责：从最终记录建立实物带图，核验塔后集装、合流、喷涂附着与货物采样。

import (
	"context"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
	"DysonSphereBox/helper/blueprint/density"
	"DysonSphereBox/utils/exact"
)

type packedColliderBelt struct {
	item, packetSize int
	items            materialRate
}

// packedColliderNetwork 只依赖最终实体编号和球面货物采样。每条路线核对实际连接和独立物料。
type packedColliderNetwork struct {
	frame    *surfaceEncoding
	world    []vector
	dosePose placement.Vector

	records               []blueprint.Building
	previous              [][]int
	inputArms, outputArms [][]int
	ports, attachments    [][]int
	positions             map[packedColliderPosition]int
	coaters               map[int]int
	ratings               map[int]packedColliderBelt
	claimed               map[int]bool
	sampler               *density.CargoSampler
	pilerPorts            []placement.Pose
}
type packedColliderPosition struct {
	area  int8
	point blueprint.Point
}
type packedColliderUnitProof struct {
	colliderCount             int
	tower                     int
	paths                     map[int][]int
	ports                     map[int][]int
	internal                  []int
	doseFurnace, doseCollider []int
	feedRoutes                [][]int
	merge                     int
}

func newPackedColliderNetwork(ctx context.Context, rs []blueprint.Building, frame *surfaceEncoding) (*packedColliderNetwork, error) {
	if frame == nil {
		frame = newPlanarRuleEncoding()
	}
	world, err := frame.surfaceWorldPositions(rs)
	if err != nil {
		return nil, err
	}
	coords := make([]density.CargoPoint, len(world))
	n := len(rs)
	g := &packedColliderNetwork{records: rs, frame: frame, world: world, previous: make([][]int, n), inputArms: make([][]int, n), outputArms: make([][]int, n),
		ports: make([][]int, n), attachments: make([][]int, n), positions: map[packedColliderPosition]int{}, coaters: map[int]int{}, ratings: map[int]packedColliderBelt{}, claimed: map[int]bool{}}
	for i, r := range rs {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		if r.Index != int32(i) || r.OutputObjIdx >= int32(n) || r.InputObjIdx >= int32(n) {
			return nil, packedColliderError("实体编号或引用无效")
		}
		if r.InputObjIdx >= 0 {
			g.attachments[r.InputObjIdx] = append(g.attachments[r.InputObjIdx], i)
		}
		v := world[i]
		coords[i] = density.CargoPoint{v.x, v.y, v.z}
		if surfaceIsBelt(r.ItemID) {
			if r.ItemID != 2003 {
				return nil, packedColliderError("存在其它带级")
			}
			k := packedColliderPosition{r.AreaIndex, r.LocalOffset}
			if _, ok := g.positions[k]; ok {
				return nil, packedColliderError("重叠带宿主")
			}
			g.positions[k] = i
			if r.OutputObjIdx >= 0 {
				g.previous[r.OutputObjIdx] = append(g.previous[r.OutputObjIdx], i)
				if surfaceIsStation(rs[r.OutputObjIdx].ItemID) {
					g.ports[r.OutputObjIdx] = append(g.ports[r.OutputObjIdx], i)
				}
			}
			if r.InputObjIdx >= 0 && surfaceIsStation(rs[r.InputObjIdx].ItemID) {
				g.ports[r.InputObjIdx] = append(g.ports[r.InputObjIdx], i)
			}
		}
		if r.ItemID >= 2011 && r.ItemID <= 2014 {
			if r.ItemID != 2014 || r.InputObjIdx < 0 || r.OutputObjIdx < 0 || len(r.Parameters) != 1 || r.Parameters[0] < 1 || r.Parameters[0] > 3 {
				return nil, packedColliderError("缺少已核对的白爪与跨距")
			}
			g.inputArms[r.OutputObjIdx] = append(g.inputArms[r.OutputObjIdx], i)
			g.outputArms[r.InputObjIdx] = append(g.outputArms[r.InputObjIdx], i)
		}
	}
	for i, r := range rs {
		if r.ItemID != 2313 {
			continue
		}
		host, ok := g.positions[packedColliderPosition{r.AreaIndex, r.LocalOffset}]
		if !ok {
			return nil, packedColliderError("喷涂机没有实际物料宿主")
		}
		if _, exists := g.coaters[host]; exists {
			return nil, packedColliderError("喷涂机宿主重复")
		}
		g.coaters[host] = i
	}
	options := density.CargoOptions{}
	if frame.planar {
		up := density.CargoPoint{0, 1, 0}
		options.PlanarUp = &up
	}
	g.sampler, err = density.NewCargoSampler(rs, coords, options)
	if err != nil {
		return nil, err
	}
	catalog, err := placement.LoadCatalog()
	if err != nil {
		return nil, err
	}
	piler, err := catalog.Geometry(packedPiler, 257)
	if err != nil {
		return nil, err
	}
	if len(piler.PortPoses) != 2 {
		return nil, packedColliderError("集装机原型槽不可验证")
	}
	g.pilerPorts = piler.PortPoses
	coater, err := catalog.Geometry(2313, 120)
	if err != nil {
		return nil, err
	}
	if len(coater.AddonAreaPoses) != 2 {
		return nil, packedColliderError("喷涂机供剂通道原型不可验证")
	}
	q := coater.AddonAreaPoses[1].Position
	g.dosePose = placement.Vector{float64(q[0]), float64(q[1]), float64(q[2])}
	return g, nil
}

// chain 追踪单向独立带。设施只可能出现在末端，并由调用者核实真实方向与槽。
func (g *packedColliderNetwork) chain(start, item, packetSize int, rate materialRate) ([]int, int, error) {
	var path []int
	for id := start; id >= 0; id = int(g.records[id].OutputObjIdx) {
		if g.records[id].ItemID != 2003 {
			return path, id, nil
		}
		if g.claimed[id] || len(g.previous[id]) > 1 {
			return nil, -1, packedColliderError("独立带出现合流、回路、交叉物料或其他组占用")
		}
		if len(path) == 0 && len(g.previous[id]) != 0 ||
			len(path) > 0 && (len(g.previous[id]) != 1 || g.previous[id][0] != path[len(path)-1] ||
				g.records[id].InputObjIdx >= 0 && int(g.records[id].InputObjIdx) != path[len(path)-1]) {
			return nil, -1, packedColliderError("供料链存在额外附着或中途注入")
		}
		g.claimed[id] = true
		g.ratings[id] = packedColliderBelt{item, packetSize, rate}
		path = append(path, id)
	}
	return path, -1, nil
}

func (g *packedColliderNetwork) outlet(facility, slot int) (int, error) {
	candidate := -1
	// InputObjIdx is the encoded attachment of a facility's downstream belt.
	// Piler and splitter occupy slots rather than belt-to-belt graph links.
	for _, i := range g.attachments[facility] {
		r := g.records[i]
		if candidate >= 0 || r.ItemID != 2003 || r.InputFromSlot != int8(slot) {
			return -1, packedColliderError("集装设施出带槽或支路数量不符")
		}
		candidate = i
	}
	if candidate < 0 {
		return -1, packedColliderError("集装设施没有出带")
	}
	return candidate, nil
}

func (g *packedColliderNetwork) pilerPort(piler, slot, belt int) bool {
	p, r := g.records[piler], g.records[belt]
	if p.AreaIndex != r.AreaIndex || p.LocalOffset.Z != r.LocalOffset.Z {
		return false
	}
	pose, err := g.frame.recordPose(g.world[piler], p.Yaw, 0, 0)
	if err != nil {
		return false
	}
	q := g.world[belt]
	delta := placement.Vector{q.x, q.y, q.z}.Sub(pose.position)
	sign := math.Copysign(1, float64(g.pilerPorts[slot].Position[2]))
	direction := pose.transform(placement.Vector{0, 0, sign})
	along := delta.Dot(direction)
	cross := delta.Sub(direction.Scale(along))
	// Radius and axis of the calibrated 1.5-grid lead, with allowance for
	// the common spherical relocation preserving native port occupancy.
	return math.Abs(along-1.5*planarGridLength) < .12 && cross.Dot(cross) < .01
}

// doseThrough matches the actual world-space additive port against the
// continuous pure supply track, including after orthogonal latitude relocation.
func (g *packedColliderNetwork) doseThrough(path []int, coater int, rate materialRate) (int, error) {
	c := g.records[coater]
	pose, err := g.frame.recordPose(g.world[coater], c.Yaw, 0, 0)
	if err != nil {
		return -1, err
	}
	center := pose.position.Add(pose.transform(g.dosePose))
	found := -1
	for i, id := range path {
		v := g.world[id]
		delta := placement.Vector{v.x, v.y, v.z}.Sub(center)
		// Same squared proximity used in the common addon-channel rule.
		if delta.Dot(delta) < .05 {
			if found >= 0 {
				return -1, packedColliderError("喷涂机对应多个供剂宿主")
			}
			found = i
		}
	}
	if found < 0 {
		return -1, packedColliderError("喷涂机缺少实际塔供剂路径")
	}
	for _, id := range path[:found+1] {
		load := g.ratings[id]
		load.items = exact.Add(load.items, rate)
		g.ratings[id] = load
	}
	return found, nil
}

func (g *packedColliderNetwork) heavyTrunk(u *packedColliderUnitProof, heads []int) ([]int, error) {
	if len(heads) != 2 {
		return nil, packedColliderError("需要两个固定单件重氢塔口")
	}
	gate := -1
	usedSlots := map[int8]bool{}
	for _, start := range heads {
		up, piler, err := g.chain(start, packedHeavy, 1, exact.Int(1800))
		if err != nil {
			return nil, err
		}
		if len(up) == 0 || piler < 0 || g.claimed[piler] || g.records[piler].ItemID != packedPiler ||
			g.records[piler].ModelIndex != 257 || g.records[piler].InputToSlot != 1 || len(g.previous[piler]) != 1 ||
			g.records[up[len(up)-1]].OutputToSlot != 1 || !g.pilerPort(piler, 1, up[len(up)-1]) {
			return nil, packedColliderError("集装机入口、模式或轴线不符")
		}
		g.claimed[piler] = true
		down, err := g.outlet(piler, 0)
		if err != nil {
			return nil, err
		}
		if !g.pilerPort(piler, 0, down) {
			return nil, packedColliderError("集装机出带轴线不符")
		}
		part, merge, err := g.chain(down, packedHeavy, 2, exact.Int(1800))
		if err != nil {
			return nil, err
		}
		if len(part) == 0 || merge < 0 || (gate >= 0 && merge != gate) || g.records[merge].ItemID != 2020 ||
			g.records[merge].ModelIndex != 38 || g.records[merge].FilterID != 0 ||
			!slices.Equal(g.records[merge].Parameters, []int32{0, 0, 0, 0, 0, 0}) || len(g.previous[merge]) != 2 {
			return nil, packedColliderError("需要同一台实体、无优先的二入一出合流器")
		}
		slot := g.records[part[len(part)-1]].OutputToSlot
		if (slot != 0 && slot != 2) || usedSlots[slot] {
			return nil, packedColliderError("实体合流入口错误或重复")
		}
		u.feedRoutes = append(u.feedRoutes, append(append(up, piler), part...))
		usedSlots[slot] = true
		gate = merge
	}
	if g.claimed[gate] {
		return nil, packedColliderError("合流器已被另一单元使用")
	}
	g.claimed[gate] = true
	u.merge = gate
	down, err := g.outlet(gate, 1)
	if err != nil {
		return nil, err
	}
	trunk, end, err := g.chain(down, packedHeavy, 2, exact.Mul(exact.Int(2), exact.Int(1800)))
	if err != nil {
		return nil, err
	}
	if len(trunk) == 0 || end >= 0 {
		return nil, packedColliderError("双件主干必须专用且封尾")
	}
	return trunk, nil
}
