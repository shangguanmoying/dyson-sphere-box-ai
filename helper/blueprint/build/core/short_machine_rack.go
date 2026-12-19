package build

import (
	"math"
	"slices"
	"sort"
	"sync"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// 文件职责：使用非对称机器的短边作为重复轴。在真实端面槽旁铺设两至三条独立物料带，
// 两侧分拣器有充足额定能力时共享轨道，否则在近侧按实际跨度单排取放。
type rackSlot struct {
	index int
	machineDirectSlot
}
type rackFace struct {
	yaw      int
	ports    []rackSlot
	distance float64
}
type shortRackGeometry struct {
	corridorSlots [2]rackSlot
	hasCorridor   bool
	pitch         int
	south, north  rackFace
	footprint     *[2]vector
	outerSlots    [2]rackSlot
	productEnd    [2]rackSlot
	hasProductEnd bool
	fourRail      *shortRackGeometry
	hasOuter      bool
}

var shortRackPrototypes = func() map[int]func() (*shortRackGeometry, error) {
	result := map[int]func() (*shortRackGeometry, error){}
	for _, id := range []int{2308, 2310, 2309, 2317, 2303, 2304, 2305, 2318} {
		result[id] = sync.OnceValues(func() (*shortRackGeometry, error) {
			facts, err := loadAssemblyFacts()
			if err != nil {
				return nil, err
			}
			prototypes, err := (&builder{models: facts.models}).machineDirectPrototypes([]int{id})
			if err != nil {
				return nil, err
			}
			p := prototypes[0]
			face := func(yaw int, sign float64) rackFace {
				f := rackFace{yaw: yaw}
				for i, s := range p.slots[yaw] {
					if sign*s.dy > .99 && math.Abs(s.dx) < .03 {
						f.ports = append(f.ports, rackSlot{i, s})
						f.distance = max(f.distance, math.Abs(s.y))
					}
				}
				sort.Slice(f.ports, func(i, j int) bool { return f.ports[i].x < f.ports[j].x })
				return f
			}
			var best, four *shortRackGeometry
			for yaw := range 4 {
				s, n := face(yaw, 1), face((yaw+2)%4, -1)
				chemical := len(s.ports) == 4 && len(face(yaw, -1).ports) == 4
				var outer [2]rackSlot
				if chemical {
					// 不对称化工厂保持两行同向，面对中轨的是两组不同的原型槽。第四原料用反面的真实外槽。
					n = face(yaw, -1)
					outer = [2]rackSlot{centralRackSlot(n.ports), centralRackSlot(s.ports)}
					s.ports, n.ports = centralRackTriplet(s.ports), centralRackTriplet(n.ports)
				}
				var productEnd [2]rackSlot
				hasProductEnd := false
				if id == 2310 || id == 2303 || id == 2304 || id == 2305 || id == 2318 {
					outsideS, outsideN := face(s.yaw, -1), face(n.yaw, 1)
					if len(outsideS.ports) > 0 && len(outsideN.ports) > 0 {
						productEnd = [2]rackSlot{centralRackSlot(outsideS.ports), centralRackSlot(outsideN.ports)}
						hasProductEnd = true
					}
				}
				if len(s.ports) != 3 || len(n.ports) != 3 {
					continue
				}
				lo, hi := math.Inf(1), math.Inf(-1)
				for _, box := range p.boxes[yaw] {
					a, c := box.Bounds()
					lo, hi = min(lo, a[0]), max(hi, c[0])
				}
				pitch := int(math.Ceil((hi-lo)/planarGridLength + .04))
				candidate := &shortRackGeometry{pitch: pitch, south: s, north: n, footprint: p.footprint, outerSlots: outer, hasOuter: chemical, productEnd: productEnd, hasProductEnd: hasProductEnd}
				if id == 2310 {
					candidate.corridorSlots, candidate.hasCorridor = colliderSideSlots(p, candidate)
				}
				if best == nil || pitch < best.pitch {
					best = candidate
				}
				if hasProductEnd && (four == nil || pitch < four.pitch) {
					four = candidate
				}
			}
			if best != nil {
				best.fourRail = four
			}
			return best, nil
		})
	}
	return result
}()

// shortRackPlan 保存按真实单机毛流选出的物料次序。下标先原料后产物，独立带与配方槽一一对应。
type shortRackPlan struct {
	offsetCollider bool
	transferHeavy  bool
	sharedCollider bool
	// compactCollider 为实体集装紧凑候选采用已核验的半格机距及带距。
	compactCollider  bool
	corridor         bool
	geometry         *shortRackGeometry
	rails            []int
	paired           bool
	pitch            int
	ribbonPitch      float64
	ribbonNarrowFace bool
	outerInput       int
	outerOutput      bool
	halfOffset       bool
}

func planShortMachineRack(p productionLine, r quant.Recipe, setting Setting, policy *assemblyPolicy) (shortRackPlan, bool) {
	plan := shortRackPlan{outerInput: -1}
	n := len(r.Items) + len(r.Results)
	load := shortRackPrototypes[p.MachineID]
	if load == nil || p.MachineType == 2 || !policy.usesGroundRows() || !policy.sharedSupply || setting.UseMixed || len(r.Items) == 0 || len(r.Results) == 0 || n > 4 || recipeHasMachineRecycle(r) {
		return plan, false
	}
	g, err := load()
	if err != nil || g == nil {
		return plan, false
	}
	collider := policy.colliderBanks && p.MachineID == 2310 && g.fourRail != nil && len(r.Items) == 3 && len(r.Results) == 1
	if collider {
		plan.corridor = policy.colliderCorridor && g.hasCorridor
		if !plan.corridor {
			g = g.fourRail
		}
	}
	if g.hasOuter && !policy.neighborPacking || n == 4 && !collider && (!g.hasOuter || len(r.Items) != 3 || p.IncreasePoints > 0) {
		return plan, false
	}
	in, out, err := machineInserterRates(p, r)
	if err != nil {
		return plan, false
	}
	rates := append(in, out...)
	items := make([]int, n)
	for i := range items {
		items[i] = i
	}
	sort.SliceStable(items, func(i, j int) bool { return exact.Cmp(rates[items[i]], rates[items[j]]) > 0 })
	if collider {
		if exact.Cmp(out[0], inserterCapacityPerMinute(setting.InserterLv, 1)) > 0 {
			return plan, false
		}
		plan.outerOutput = true
		items = slices.DeleteFunc(items, func(index int) bool { return index >= len(r.Items) })
		n = len(items)
	} else if n == 4 {
		at := slices.IndexFunc(items, func(item int) bool { return item < len(r.Items) })
		plan.outerInput = items[at]
		if exact.Cmp(rates[plan.outerInput], inserterCapacityPerMinute(setting.InserterLv, 1)) > 0 {
			return plan, false
		}
		items = slices.Delete(items, at, at+1)
		n = len(items)
	}
	plan.geometry, plan.pitch = g, g.pitch+setting.extraSpace(p.MachineType)
	plan.rails = append([]int(nil), items...)
	if n == 3 {
		plan.rails[0], plan.rails[1] = plan.rails[1], plan.rails[0]
	}
	plan.paired = true
	for rail, item := range plan.rails {
		if exact.Cmp(rates[item], inserterCapacityPerMinute(setting.InserterLv, max(rail+1, n-rail))) > 0 {
			plan.paired = false
			break
		}
	}
	if plan.paired {
		if n == 3 {
			plan.pitch = max(g.pitch, 4) + setting.extraSpace(p.MachineType)
			if plan.corridor {
				plan.pitch = max(g.pitch+1, 6) + setting.extraSpace(p.MachineType)
			}
			if g.pitch < 4 && policy.halfOffsetRack {
				// 两排错开半格，取放端使用四分之一格的真实近邻。三格重复周期仍需通过逐臂运动盒校验。
				plan.pitch, plan.halfOffset = g.pitch+setting.extraSpace(p.MachineType), true
			}
		}
		return plan, true
	}
	if plan.outerInput >= 0 || plan.outerOutput {
		return shortRackPlan{}, false
	}
	plan.rails = items
	for rail, item := range plan.rails {
		if exact.Cmp(rates[item], inserterCapacityPerMinute(setting.InserterLv, rail+1)) > 0 {
			return shortRackPlan{}, false
		}
	}
	return plan, true
}

// buildShortMachineRack 将法向相对的真实槽接到整数货物锚点。朝向来自原型，设备数量及配方与请求相同。
func (b *builder) buildShortMachineRack(p productionLine, r quant.Recipe, count int, plan shortRackPlan) (*line, error) {
	begin := len(b.all)
	g, n := plan.geometry, len(plan.rails)
	paired := plan.paired && count > 1
	columns := count
	if paired {
		columns = (count + 1) / 2
	}
	stagger := 0.
	subdivisions := 1
	if paired && n == 3 {
		stagger = 1
		if plan.halfOffset {
			stagger, subdivisions = .5, 4
		}
	}
	pitch, trackStep := float64(plan.pitch), b.standardTrackStep()
	if plan.compactCollider {
		pitch, subdivisions, trackStep = compactColliderPitch, 4, compactColliderBeltStep
	}
	if plan.sharedCollider {
		pitch = sharedColliderPitch
		if plan.offsetCollider {
			pitch = 5.45
		}
	}
	outerSubdivisions := 1
	if paired && plan.ribbonPitch > 0 {
		pitch, stagger, subdivisions = plan.ribbonPitch, .5, 4
		outerSubdivisions = subdivisions
	}
	firstX := 3
	if p.IncreasePoints > 0 && p.ProductionMode >= 0 {
		firstX += 4
	}
	ys := make([]float64, n)
	for i := range ys {
		ys[i] = math.Ceil(g.south.distance) + float64(i+1)
	}
	northY := ys[n-1] + math.Ceil(g.north.distance) + 1
	fit := fittedCasimirRack(b.generationCtx, p, plan, paired)
	if fit {
		northY = 5.2
		copy(ys, []float64{1.95, 2.6, 3.25})
		// 相向制造台保持实际槽位相位，并留出与源列相符的真实建造盒余量。
		pitch = max(pitch, 3.5)
	}
	faces := [2]rackFace{g.south, g.north}
	slotAt := func(rail, side int) rackSlot {
		rank := rail
		if paired {
			if plan.ribbonNarrowFace {
				rank = [2][2]int{{1, 0}, {0, 1}}[side][rail]
			} else if n == 2 {
				rank = [2][2]int{{1, 0}, {2, 1}}[side][rail]
			} else {
				rank = [2][3]int{{1, 2, 0}, {2, 0, 1}}[side][rail]
			}
		}
		return faces[side].ports[rank]
	}
	machinePosition := func(i int) (side, col int, x, y float64) {
		col = i
		if paired {
			side, col = i%2, i/2
		}
		x = float64(firstX) + float64(col)*pitch + float64(side)*stagger
		if plan.offsetCollider && col%2 == 1 {
			x += .09
		}
		if side == 1 {
			y = northY
		}
		return
	}
	tail := 3
	if plan.outerOutput {
		// 长边出货绕线要跨过最远一台的整个原型盒。
		tail = max(tail, (g.pitch+1)/2+1)
	}
	end := firstX + int(math.Ceil(float64(columns-1)*pitch)) + int(math.Ceil(stagger)) + tail
	if paired && plan.ribbonPitch > 0 {
		end = firstX + int(math.Ceil(float64(columns-1)*pitch+stagger)) + tail
	}
	l := &line{info: p, recipe: r, shortAxisRack: true, inputs: make([][]*placed, len(r.Items)), outputs: make([][]*placed, len(r.Results))}
	lookups := make([][]*placed, n)
	for rail, item := range plan.rails {
		anchors := make([]bool, end*subdivisions+1)
		exactTail := 0.
		if p.IncreasePoints > 0 {
			for x := 0; x <= 4; x++ {
				anchors[x*subdivisions] = true
			}
		}
		for i := 0; i < count; i++ {
			side, _, x, _ := machinePosition(i)
			s := slotAt(rail, side)
			anchors[int(math.Round((x+s.x)*float64(subdivisions)))] = true
			if plan.offsetCollider {
				exactTail = max(exactTail, x+s.x)
			}
		}

		var track, lookup []*placed
		if plan.sharedCollider && item < len(r.Items) && (r.Items[item] != packedHeavy || plan.transferHeavy) {
			track, lookup = b.buildSharedSparseFeedTrack(anchors, ys[rail], subdivisions, exactTail)
		} else {
			track, lookup = b.groundTrackNodes(anchors, ys[rail], trackStep, subdivisions)
		}
		lookups[rail] = lookup
		if item < len(r.Items) {
			l.inputs[item] = track
		} else {
			l.outputs[item-len(r.Items)] = track
		}
	}
	var outerLookups [2][]*placed
	if plan.outerInput >= 0 {
		outerTrack, lookups := b.buildRackOuterFeed(g, count, end, northY, machinePosition, outerSubdivisions, plan.ribbonNarrowFace && p.IncreasePoints > 0)
		l.inputs[plan.outerInput], outerLookups = outerTrack, lookups
	}
	if plan.outerOutput && !plan.corridor {
		outer := *g
		outer.outerSlots = g.productEnd
		l.outputs[0], outerLookups = b.buildRackOuterFeed(&outer, count, end, northY, machinePosition, outerSubdivisions, false)
	}
	l.output = l.outputs[0]
	for i := 0; i < count; i++ {
		if err := b.checkGeneration("短边生产排"); err != nil {
			return nil, err
		}
		side, _, x, y := machinePosition(i)
		m := b.make(p.MachineID, x, y, 0)
		if b.policy.density == densityDense {
			m.densityPattern = "single-row"
			if paired && i < count/2*2 {
				m.densityPattern = "paired-rows"
			}
		}
		m.layoutFootprint = g.footprint
		m.record.Yaw = float32(faces[side].yaw * 90)
		m.record.Yaw2 = m.record.Yaw
		m.record.RecipeID = int16(p.RecipeID)
		m.record.InputToSlot = 0
		m.record.Parameters = []int32{int32(max(0, p.ProductionMode))}
		l.machines = append(l.machines, m)
		if plan.outerInput >= 0 {
			slot := g.outerSlots[side]
			belt := outerLookups[side][int(math.Round((x+slot.x)*float64(outerSubdivisions)))]
			machinePort := vector{x: x + slot.x, y: y + slot.y}
			beltPort := vector{x: machinePort.x, y: belt.a.y}
			yaw := machineDirectYaw(0, machinePort.y-beltPort.y)
			b.makeMachineDirectArm(belt, m, beltPort, machinePort, yaw, yaw, -1, slot.index, 1, 0)
		}
		if plan.outerOutput && !plan.corridor {
			slot := g.productEnd[side]
			belt := outerLookups[side][int(math.Round((x+slot.x)*float64(outerSubdivisions)))]
			part := vector{x: x + slot.x, y: y + slot.y}
			cargo := vector{x: part.x, y: belt.a.y}
			yaw := machineDirectYaw(0, cargo.y-part.y)
			b.makeMachineDirectArm(m, belt, part, cargo, yaw, yaw, slot.index, -1, 1, r.Results[0])
		}
		for rail, item := range plan.rails {
			s := slotAt(rail, side)
			point := vector{x + s.x, y + s.y, 0}
			cargo := vector{point.x, ys[rail], 0}
			belt := lookups[rail][int(math.Round((x+s.x)*float64(subdivisions)))]
			reach := rail + 1
			if side == 1 {
				reach = n - rail
			}
			if fit {
				reach = int(math.Round(math.Hypot(cargo.x-point.x, cargo.y-point.y)))
			}
			if item < len(r.Items) {
				yaw := machineDirectYaw(0, point.y-cargo.y)
				arm := b.makeMachineDirectArm(belt, m, cargo, point, yaw, yaw, -1, s.index, reach, 0)
				if plan.sharedCollider && (r.Items[item] != packedHeavy || plan.transferHeavy) {
					sample := cargo
					sample.z = .15 / 1.3333333
					setDenseCargoTarget(arm, belt, l.inputs[item], sample, false)
				}
			} else {
				filter := 0
				if len(r.Results) > 1 {
					filter = r.Results[item-len(r.Items)]
				}
				yaw := machineDirectYaw(0, cargo.y-point.y)
				b.makeMachineDirectArm(m, belt, point, cargo, yaw, yaw, s.index, -1, reach, filter)
			}
		}
	}
	if plan.corridor {
		if err := b.buildColliderCorridor(l, g, count, machinePosition); err != nil {
			return nil, err
		}
	}
	if shortProductionBelts(b.generationCtx) && b.policy.lineAssembly.reverseOutputRows &&
		!plan.corridor && !plan.sharedCollider && !plan.outerOutput && plan.outerInput < 0 &&
		!usesFoundryCore(b.generationCtx) {
		b.trimMachineTrackEnds(l, begin)
	}
	return l, nil
}
