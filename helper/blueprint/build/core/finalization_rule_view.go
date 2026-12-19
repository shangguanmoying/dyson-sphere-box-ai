package build

// 文件职责：从不可变终检证据构造规则临时视图。
// 使用：已经确认只读实体关系的规则；边界：修改实体、路线或关系的调用方使用完整副本。

import "maps"

// readOnlyValidationView 职责：共享同一个定稿中的实体身份和只读关系；使用：经审查的终检规则；边界：报告和交付标记由每项规则独占，视图不得调用装配或修复方法。
func (source *finalizationEvidence) readOnlyValidationView(c *finalizationCloner) *builder {
	result := &builder{
		productionBuffers:        source.productionBuffers,
		byproductInputs:          source.byproductInputs,
		denseBoundary:            source.denseBoundary,
		denseProducerSplits:      source.denseProducerSplits,
		denseStationOutputs:      source.denseStationOutputs,
		denseSpatial:             source.denseSpatial,
		nativeLatitudeScaled:     source.nativeLatitudeScaled,
		nativeLongitudeScale:     source.nativeLongitudeScale,
		polarFrame:               source.polarFrame,
		denseStationSprayNetwork: source.denseStationSprayNetwork,
		denseMaterialNetworks:    source.denseMaterialNetworks,
		denseFlyBlackbox:         source.denseFlyBlackbox,
		denseConnectedStreets:    source.denseConnectedStreets,
		all:                      source.all,
		machineLines:             source.machineLines,
		setting:                  source.setting,
		flowGraph:                source.flowGraph,
		transportRoutes:          source.transportRoutes,
		machineRecycles:          source.machineRecycles,
		logistics:                copyFinalizationPointer(c, source.logistics, c.buildLogisticsSummary),
		stationLinks:             source.stationLinks,
		stationLeftovers:         source.stationLeftovers,
		flyEndpoints:             source.flyEndpoints,
		busLinks:                 source.busLinks,
		busLayers:                source.busLayers,
		busLayerBelts:            source.busLayerBelts,
		busFabric:                source.busFabric,
		policy:                   source.policy,
	}
	if source.mode1Deliveries != nil {
		plan := *source.mode1Deliveries
		plan.edges = maps.Clone(plan.edges)
		result.mode1Deliveries = &plan
	}
	if source.directBoundary {
		result.directBoundaryUnits = finalizationBoundaryMarker
	}
	return result
}
