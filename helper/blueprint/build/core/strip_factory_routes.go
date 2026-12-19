package build

import (
	"context"
	"fmt"
	"slices"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

func (b *builder) routeStripLinks(ctx context.Context, wires []stripWire) error {
	var err error
	base := len(b.all)
	original := slices.Clone(wires)
	owner := b.owner
	oldSlots := map[*placed]int8{}
	for _, w := range original {
		if w.from.tip.output != nil {
			return stripFactoryError("待路由源带已有后继")
		}
		oldSlots[w.from.tip] = w.from.tip.record.OutputToSlot
	}
	for attempt := 0; attempt < 3; attempt++ {
		wires, err = b.joinStripCurves(ctx, wires)
		if err != nil {
			return err
		}
		if len(wires) == 0 || attempt == 2 || base > 2500 {
			break
		}
		pending := map[*placed]bool{}
		for _, w := range wires {
			pending[w.from.tip] = true
		}
		order := slices.Clone(wires)
		if attempt == 1 {
			slices.Reverse(order)
		}
		for _, w := range original {
			if !pending[w.from.tip] {
				order = append(order, w)
			}
		}
		for p, slot := range oldSlots {
			p.output = nil
			p.record.OutputToSlot = slot
		}
		clear(b.all[base:])
		b.all = b.all[:base]
		b.owner = owner
		wires = order
	}
	if len(wires) == 0 {
		return nil
	}
	routes := make([]*transportRoute, 0, len(wires))
	for i, w := range wires {
		if w.from.input || !w.to.input || w.from.item != w.to.item || !exact.IsPositive(w.rate) || exact.Cmp(w.rate, b.logistics.beltCapacity) > 0 {
			return stripFactoryError("第%d条物料接带方向、流量或等级不匹配", i)
		}
		head, tail := w.from.tip, w.to.tip
		if head == nil || tail == nil || head.output != nil {
			return stripFactoryError("物料%d的接带端点已被占用", w.from.item)
		}
		item := w.from.item
		producer := &transportRow{owner: w.from.owner}
		consumer := &transportRow{owner: w.to.owner, inputs: map[int]*placed{item: tail}}
		routes = append(routes, &transportRoute{edge: quant.FlowEdge{ID: fmt.Sprintf("strip-%d-%d", item, i), ItemID: item, FlowKind: "internal"}, rate: w.rate, from: producer, to: consumer, start: head, end: tail, path: []*placed{head}, inputRole: recipeInputRole})
	}
	return b.routeTransportRoutes(ctx, nil, false, routes)
}
