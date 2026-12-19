package build

// 文件职责：把超密度配送的机器核心和配送设施分开选址，再按真实端口统一布线。
// 使用：mode2 dense 专用装配；边界：不预留产线独占矩形，不改规范物流份额，原料回收与自产剂反馈保留必要局部关系。

import (
	"context"
	"fmt"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// denseFlyWire 职责：关联配送设施真实短尾和待接线端口；使用：全场布线后重建配送证据；边界：临时 transportRoute 不替代规范配送边。
type denseFlyWire struct {
	// endpoint 职责：保留实际配送端点；使用：回写有向接驳；边界：回料链复用自产剂出货端点，不新增净流端点。
	endpoint *flyTransportEndpoint
	// tail 职责：保留设施侧原始短尾；使用：拼接机器侧路线；边界：不能复制带节点。
	tail []*placed
	// route 职责：保存待建立的实际物理路线；使用：借用全场寻路；边界：装配后清除，不作为远程配送规范边发布。
	route *transportRoute
	// recycle 职责：区分自产剂真实回料链；使用：布线后绑定毛流证据；边界：不是外供配送端点。
	recycle *flySelfSpray
}

// denseFlyConstrainedOwners 职责：识别已有原料侧回收关系的生产行；使用：分离设施之前；边界：仅保留回收所需局部关系，其余设施独立选址。
func (b *builder) denseFlyConstrainedOwners() map[int]bool {
	owners := map[string]int{}
	for _, node := range b.flowGraph.Nodes {
		if node.Kind == "production" {
			owners[node.ID] = node.ProductionIndex
		}
	}
	constrained := map[int]bool{}
	for _, edge := range b.flowGraph.Edges {
		if edge.FlowKind == "leftover" {
			if owner, ok := owners[edge.SourceNodeID]; ok {
				constrained[owner] = true
			}
		}
	}
	return constrained
}

// assembleDenseFlyLayout 职责：建立核心/设施独立集合并全场布线、补电；使用：每个密铺候选；边界：布局完成后不允许旧球面流程逐块重排，失败整候选丢弃。
func (b *builder) assembleDenseFlyLayout(ctx context.Context, req Request, dataset *quant.Dataset, scale float64, streetVariant ...bool) error {
	if recycle, err := denseBlackboxHasMachineRecycle(req.productions, dataset); err != nil {
		return err
	} else if recycle {
		return &blueprint.Error{Code: "GEN_E_PORT_UNVERIFIED", Message: "机器内部毛流回收必须使用配送黑盒真实闭环，不能落回旧远程净流端点候选"}
	}
	originalPower := b.setting.NeedPower
	disabled := false
	b.setting.NeedPower = &disabled
	defer func() { b.setting.NeedPower = originalPower }()
	constrained := b.denseFlyConstrainedOwners()
	units := []denseSpatialUnit{}
	wires := []denseFlyWire{}
	streetWorks := []*denseFlyStreetWork{}
	useStreet := len(streetVariant) > 0 && streetVariant[0]
	streetOwners := 0
	// 先创建需要局部反馈的产线，单独完成原料侧回收，随后才与其它实体一起全场排布。
	for _, owner := range b.flowGraph.ProductionOrder {
		if !constrained[owner] {
			continue
		}
		p := req.productions[owner]
		recipe, err := datasetRecipeForProduction(dataset, p)
		if err != nil {
			return err
		}
		counts, err := denseFlyLineCounts(p, recipe, b.setting)
		if err != nil {
			return err
		}
		b.owner = owner
		for _, count := range counts {
			begin := len(b.all)
			if _, err := b.buildLine(p, recipe, count, 2, 0, true); err != nil {
				return err
			}
			b.flyLayoutBlocks = append(b.flyLayoutBlocks, surfaceBlockRange{begin: begin, end: len(b.all)})
		}
	}
	if len(b.flyLayoutBlocks) > 0 {
		fullGraph := b.flowGraph
		partial := *fullGraph
		partial.Edges = nil
		owners := map[string]int{}
		for _, node := range fullGraph.Nodes {
			if node.Kind == "production" {
				owners[node.ID] = node.ProductionIndex
			}
		}
		for _, edge := range fullGraph.Edges {
			if owner, ok := owners[edge.SourceNodeID]; ok && constrained[owner] {
				partial.Edges = append(partial.Edges, edge)
			}
		}
		b.flowGraph = &partial
		err := b.prepareFlyLeftovers(ctx, 2)
		b.flowGraph = fullGraph
		if err != nil {
			return err
		}
		for _, group := range b.flyLayoutBlocks {
			units = append(units, denseSpatialUnit{entities: b.all[group.begin:group.end]})
		}
	}
	for _, owner := range b.flowGraph.ProductionOrder {
		if constrained[owner] {
			continue
		}
		if err := b.checkGeneration("配送核心与设施拆分装配"); err != nil {
			return err
		}
		p := req.productions[owner]
		recipe, err := datasetRecipeForProduction(dataset, p)
		if err != nil {
			return err
		}
		counts, err := denseFlyLineCounts(p, recipe, b.setting)
		if err != nil {
			return err
		}
		b.owner = owner
		var street *denseStreet
		var streetRows []*transportRow
		var streetWork *denseFlyStreetWork
		if useStreet && denseFlyStreetEligible(p, recipe, counts, b.setting) {
			var err error
			streetWork, err = b.prepareDenseFlyStreet(ctx, p, recipe, counts, owner)
			if err != nil {
				return err
			}
			street, streetRows = streetWork.assembly.street, streetWork.rows
			units = append(units, streetWork.units...)
			streetWorks = append(streetWorks, streetWork)
			streetOwners++
		}
		for group, count := range counts {
			begin := len(b.all)
			var machineLine *line
			var core *transportRow
			if street != nil {
				machineLine, core = street.groups[group], streetRows[group]
			} else {
				originalAdapter := b.policy
				coreAdapter := *originalAdapter
				coreAdapter.lineAssembly.useFlyTransport = false
				coreAdapter.lineAssembly.reverseOutputRows = true
				b.policy = &coreAdapter
				var err error
				machineLine, err = b.buildLine(p, recipe, count, 2, 0, true)
				b.policy = originalAdapter
				if err != nil {
					return err
				}
				if err := b.coatSupply([]*line{machineLine}); err != nil {
					return err
				}
				core = &transportRow{owner: owner, count: count, info: p, recipe: recipe, line: machineLine, inputs: map[int]*placed{}}
				machineLine.all = b.all[begin:]
				coreUnit := denseSpatialUnit{entities: machineLine.all, row: core}
				units = append(units, coreUnit)
			}
			ports := []flyIndependentPort{}
			sprayItem := productionSprayItem(p)
			selfSpray := machineLine.coaterInput != nil && exact.Sign(p.netInputs[sprayItem]) == 0 && exact.IsPositive(p.netOutputs[sprayItem])
			for i, row := range machineLine.inputs {
				core.inputs[recipe.Items[i]] = row[0]
				if streetWork == nil {
					ports = append(ports, flyIndependentPort{item: recipe.Items[i], input: true, link: row[0]})
				}
			}
			if streetWork != nil {
				for _, port := range streetWork.assembly.ports {
					if port.group == group {
						ports = append(ports, flyIndependentPort{item: port.item, input: port.input, link: port.head})
					}
				}
			}
			if machineLine.coaterInput != nil {
				item := productionSprayItem(p)
				if streetWork == nil {
					core.inputs[item] = machineLine.coaterInput
				} else {
					streetWork.byEntity[machineLine.coaterInput].inputs[item] = machineLine.coaterInput
				}
				if !selfSpray {
					ports = append(ports, flyIndependentPort{item: item, input: true, link: machineLine.coaterInput, role: sprayInputRole})
				}
			}
			for i, row := range machineLine.outputs {
				if streetWork == nil {
					ports = append(ports, flyIndependentPort{item: recipe.Results[i], link: row[0]})
				}
			}
			for _, port := range ports {
				rate, err := flyPortRate(p, recipe, port, count)
				if err != nil {
					return err
				}
				returned, net := exact.Zero(), rate
				if selfSpray && !port.input && port.item == sprayItem {
					var err error
					net, returned, err = flySelfSprayRates(machineLine)
					if err != nil {
						return err
					}
					rate = exact.Add(net, returned)
				}
				facilityBegin := len(b.all)
				facilityRate := rate
				portRow := core
				if street != nil {
					portRow = streetWork.byEntity[port.link]
					for _, required := range append(append([]denseStreetPort(nil), streetWork.assembly.ports...), streetWork.assembly.sprayPorts...) {
						if required.group == group && required.head == port.link && required.item == port.item && required.input == port.input {
							facilityRate = exact.Max(facilityRate, required.requiredRate)
							break
						}
					}
				}
				endpoint, tail, entities, err := b.makeDenseFlyFacility(port, facilityRate)
				if err != nil {
					return err
				}
				endpoint.rate = rate
				facility := &transportRow{owner: owner, inputs: map[int]*placed{}}
				route := &transportRoute{edge: quant.FlowEdge{ID: fmt.Sprintf("dense-fly:%d:%d", owner, len(wires)), ItemID: port.item, FlowKind: "internal"}, rate: rate}
				if port.input {
					route.from, route.to, route.start, route.end = facility, portRow, tail[0], port.link
					facility.outputs = []*transportRoute{route}
				} else {
					route.from, route.to, route.start, route.end = portRow, facility, port.link, tail[0]
					portRow.outputs = append(portRow.outputs, route)
					facility.inputs[port.item] = tail[0]
				}
				route.path = []*placed{route.start}
				b.transportRoutes = append(b.transportRoutes, route)
				wires = append(wires, denseFlyWire{endpoint: endpoint, tail: tail, route: route})
				if exact.IsPositive(returned) {
					returnHead, arm, err := b.makeDenseFlyReturnArm(endpoint, returned)
					if err != nil {
						return err
					}
					endpoint.rate = net
					recycle := &flySelfSpray{line: machineLine, arm: arm, path: []*placed{returnHead}}
					endpoint.selfSpray = recycle
					returnRoute := &transportRoute{edge: quant.FlowEdge{ID: fmt.Sprintf("dense-fly-return:%d:%d", owner, len(wires)), ItemID: sprayItem, FlowKind: "internal"}, rate: returned, from: facility, to: core, start: returnHead, end: machineLine.coaterInput, path: []*placed{returnHead}}
					if streetWork != nil {
						returnRoute.to = streetWork.byEntity[machineLine.coaterInput]
					}
					facility.outputs = append(facility.outputs, returnRoute)
					b.transportRoutes = append(b.transportRoutes, returnRoute)
					wires = append(wires, denseFlyWire{endpoint: endpoint, route: returnRoute, recycle: recycle})
					entities = b.all[facilityBegin:]
					b.warnings = append(b.warnings, fmt.Sprintf("产线 %d 的自产增产剂 %d 从真实出货箱回到喷涂入口；首次启动仍需预充库存", owner, sprayItem))
				}
				units = append(units, denseSpatialUnit{entities: entities, row: facility})
				b.flyEndpoints = append(b.flyEndpoints, endpoint)
			}
		}
	}
	if err := b.rejectDenseFlyFacilityDominance(ctx); err != nil {
		return err
	}
	if useStreet && streetOwners == 0 {
		return &blueprint.Error{Code: "GEN_E_DENSITY_STREET_SCOPE", Message: "本配送候选没有可用的真实参考机器街道"}
	}
	if err := b.trimDenseFlyOrdinaryTails(streetWorks); err != nil {
		return err
	}
	retained := map[*placed]bool{}
	for _, entity := range b.all {
		retained[entity] = true
	}
	area := 0.
	for i := range units {
		entities := make([]*placed, 0, len(units[i].entities))
		for _, entity := range units[i].entities {
			if retained[entity] {
				entities = append(entities, entity)
			}
		}
		units[i].entities = entities
		lo, hi := bounds(entities)
		area += (math.Ceil(hi.x-lo.x) + 1) * (math.Ceil(hi.y-lo.y) + 1)
	}
	limit := math.Max(16, math.Ceil(math.Sqrt(area)*scale))
	if b.candidateExtentProbe != nil {
		b.candidateExtentProbe.area = area
		return errCandidateExtentReady
	}
	if err := b.placeDenseSpatialUnits(ctx, units, limit); err != nil {
		return err
	}
	if err := b.preflightFlySingleBand(req); err != nil {
		return err
	}
	if *originalPower {
		if err := b.preflightFixedRoutingGeometry(ctx, req); err != nil {
			return err
		}
	}
	if err := b.routeDenseFlyStreets(ctx, streetWorks); err != nil {
		return err
	}
	if err := b.completeDenseFlyStreets(streetWorks); err != nil {
		return err
	}
	for _, wire := range wires {
		path := wire.route.path
		if len(path) < 2 || path[len(path)-1] != wire.route.end {
			return flyEndpointFailure(wire.endpoint, "全场接驳未到达端口")
		}
		if wire.recycle != nil {
			wire.recycle.path = append([]*placed(nil), path...)
			for _, entity := range path {
				entity.owner = wire.endpoint.owner
			}
			continue
		}
		if wire.endpoint.input {
			middle := append([]*placed(nil), path[1:len(path)-1]...)
			slices.Reverse(middle)
			wire.endpoint.belts = append(middle, wire.tail...)
		} else {
			wire.endpoint.belts = append(append([]*placed(nil), path[1:len(path)-1]...), wire.tail...)
		}
		for _, entity := range wire.endpoint.belts {
			entity.owner = wire.endpoint.owner
		}
	}
	b.transportRoutes = nil
	b.logistics.Metrics.InternalBeltLength = b.denseFlyLocalBeltLength() + b.denseFlyAccessoryLength(streetWorks)
	checks := b.logistics.Checks[:0]
	for _, check := range b.logistics.Checks {
		if check.RuleID != "mode1-internal-connectivity" && check.RuleID != "belt-lanes" {
			checks = append(checks, check)
		}
	}
	b.logistics.Checks = checks
	b.setting.NeedPower = originalPower
	if *originalPower {
		// 独立设施密铺同样取消了旧地面长头，所有密铺候选统一使用真实空隙和共享覆盖求解。
		b.connectedGlobalPower = true
		var err error
		if req.SurfaceLayout != nil && req.SurfaceLayout.Mode != "planar" {
			err = b.completeConnectedSurfacePower(ctx, req)
		} else {
			err = b.completeConnectedPower(ctx)
		}
		if err != nil {
			return err
		}
	}
	b.surfaceBlocks = nil
	b.zoneRanges = nil
	b.zones = planZones(req.Plan)
	if err := b.validateFlyEndpointTopology(2); err != nil {
		return err
	}
	b.previewCheckpoint("routing")
	return nil
}
