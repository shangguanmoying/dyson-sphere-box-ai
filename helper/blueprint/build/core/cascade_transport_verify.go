package build

// 文件职责：从实际门槽与逐段传送带重建一条规范级联份额。
// 使用：公共路由提交和最终独立出货核验。边界：不把内部辅助路径计入规范边总额，也不越过未核对的门。

import (
	"slices"

	"DysonSphereBox/utils/exact"
)

// cascadeUpstreamEvidence 职责：从已接好的生产行出货逐段追踪至规范末段。使用：提交分段路径和复核。边界：缺失真实门槽或连续带链即拒绝。
func (b *builder) cascadeUpstreamEvidence(route *transportRoute, alive map[*placed]bool) ([]*placed, error) {
	fail := func(reason string) ([]*placed, error) {
		return nil, transportAllocationError(route.edge, route.rate, "分级消费："+reason)
	}
	link := route.cascade
	if link == nil || link.source == nil || link.target == nil || len(link.upstream) == 0 || link.upstream[0] != link.source ||
		link.source.from != route.from || link.target.end != route.end || link.source.edge.ItemID != route.edge.ItemID {
		return fail("实际生产行、出货链或消费者身份不一致")
	}
	if len(link.source.filters) == 0 {
		if err := b.validateDirectOutput(link.source); err != nil {
			return nil, err
		}
	}
	evidence := append([]*placed{}, link.source.sharedPath...)
	evidence = append(evidence, link.source.filters...)
	for i, segment := range link.upstream {
		if len(segment.path) == 0 || segment.end == nil || segment.path[len(segment.path)-1] != segment.end ||
			!exact.IsPositive(segment.rate) || exact.Cmp(segment.rate, b.logistics.beltCapacity) > 0 || segment.edge.ItemID != route.edge.ItemID {
			return fail("主带分段不完整或超出所选带宽")
		}
		path, err := denseMaterialDirectedPath(segment.path[0], segment.end, alive)
		if err != nil || !slices.Equal(path, segment.path) {
			return fail("主带分段不是实际有向带链")
		}
		next := link.target
		if i+1 < len(link.upstream) {
			next = link.upstream[i+1]
		}
		entry := segment.end.splitterPortLink
		if entry == nil || !entry.input || len(next.path) == 0 {
			return fail("主带未接到真实门入口")
		}
		exit := next.path[0].splitterPortLink
		if exit == nil || exit.input || exit.assembly != entry.assembly || exit.nodes[0] != next.path[0] {
			return fail("连续分段没有通过同一实体门")
		}
		gate := entry.assembly
		if err := b.validateSplitterGateAssembly(gate, alive); err != nil {
			return nil, err
		}
		priority := gate.priorityOutput && exit.slot == gate.outputSlots[0]
		if priority != (route.to != nil && next == link.target) {
			return fail("消费支路与主带溢流的实际优先槽不一致")
		}
		evidence = append(evidence, segment.path...)
		evidence = append(evidence, entry.nodes[1:]...)
		evidence = append(evidence, gate.gate)
	}
	return evidence, nil
}

// commitCascadeTransport 职责：将真实辅助带绑定到各规范份额，使共享负载按各份额精确累计。
// 使用：路由及模式边界接通后。边界：模式适配器已绑定的对外出货末段不改写。
func (b *builder) commitCascadeTransport() error {
	if b.cascadeTransport == nil {
		return nil
	}
	alive := make(map[*placed]bool, len(b.all))
	for _, node := range b.all {
		alive[node] = true
	}
	for _, route := range b.transportRoutes {
		link := route.cascade
		if link == nil {
			continue
		}
		if route.to != nil {
			route.path = append([]*placed{}, link.target.path...)
			route.start = link.source.start
		}
		evidence, err := b.cascadeUpstreamEvidence(route, alive)
		if err != nil {
			return err
		}
		seen := map[*placed]bool{}
		for _, node := range route.path {
			seen[node] = true
		}
		shared := make([]*placed, 0, len(evidence)+len(route.sharedPath))
		for _, node := range append(evidence, route.sharedPath...) {
			if !seen[node] {
				seen[node] = true
				shared = append(shared, node)
			}
		}
		route.sharedPath = shared
	}
	return nil
}

// validateCascadeDirectOutput 职责：复核规范份额共享带账上确有真实来源与门前证据。使用：共同出货核验。边界：不接受漏记带实体或用规范边号冒充连通。
func (b *builder) validateCascadeDirectOutput(route *transportRoute) error {
	if b.cascadeProofAlive == nil {
		b.cascadeProofAlive = make(map[*placed]bool, len(b.all))
		for _, node := range b.all {
			b.cascadeProofAlive[node] = true
		}
	}
	alive := b.cascadeProofAlive
	evidence, err := b.cascadeUpstreamEvidence(route, alive)
	if err != nil {
		return err
	}
	claimed := make(map[*placed]bool, len(route.path)+len(route.sharedPath))
	for _, path := range [][]*placed{route.path, route.sharedPath} {
		for _, node := range path {
			claimed[node] = true
		}
	}
	for _, node := range evidence {
		if !alive[node] || !claimed[node] {
			return transportAllocationError(route.edge, route.rate, "实际级联段未计入对应规范份额")
		}
	}
	return nil
}
