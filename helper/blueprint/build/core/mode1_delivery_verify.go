package build

// 文件职责：从最终实际图重建独立交付链、来源贡献、毛负载及原料隔离。
// 使用：公共物流和producer尾链保护之前；边界：不信任成员path自身声明的终点，只有登记且独立验证的边才能共享。

import (
	"fmt"
	"math"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

// validateMode1Deliveries 职责：从真实output图重建每份完整交付，复核独立左边界、来源和实际带段毛负载；使用：producer与共同物流终检之前；边界：所有新来源、混料、倒带、丢末端和伪造份额都拒绝。
func (b *builder) validateMode1Deliveries() error {
	p := b.mode1Deliveries
	if p == nil {
		return nil
	}
	p.verified = false
	fail := func(s string) error {
		return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "左侧独立交付验证失败：" + s}
	}
	if !p.committed {
		return fail("未完成交付尾链提交")
	}
	alive := map[*placed]bool{}
	for _, node := range b.all {
		alive[node] = true
	}
	present := map[*transportRoute]bool{}
	raw := map[*placed]bool{}
	for _, r := range b.transportRoutes {
		present[r] = true
		if r.from == nil {
			for _, nodes := range [][]*placed{r.path, r.sharedPath} {
				for _, n := range nodes {
					if surfaceIsBelt(n.record.ItemID) {
						raw[n] = true
					}
				}
			}
		}
	}
	edges := map[[2]*placed]bool{}
	colors := map[*placed]int{}
	allowed := map[*placed]bool{}
	arms := map[*placed]bool{}
	loads := map[*placed]map[mode1DeliverySource]materialRate{}
	seenRoutes := map[*transportRoute]bool{}
	step := 1.
	if b.nativeLatitudeScaled && b.nativeLongitudeScale > 0 {
		step = b.nativeLongitudeScale
	}
	for _, g := range p.groups {
		if len(g.members) == 0 || !exact.IsPositive(g.planned) || !exact.IsPositive(g.maximum) {
			return fail("交付组没有正的真实规范份额或配置毛能力")
		}
		if !alive[g.head] || !alive[g.end] || g.head == g.end || g.head.output != g.end || g.end.output != nil || math.Abs(g.head.a.x-g.end.a.x-step) > 1e-5 || math.Abs(g.head.a.y-g.end.a.y) > 1e-5 || math.Abs(g.head.a.z) > 1e-5 || math.Abs(g.end.a.z) > 1e-5 {
			return fail("预定尾链不再是独立地面向西交付")
		}
		if b.polarFrame != nil && (g.end.a.y < 0 || g.end.a.y > float64(b.polarFrame.height-1)) {
			return fail("交付尾链越出原生球面纬向边界")
		}
		// 合流头已按真实带链验明，中间格不重复标注；开放交付末端保留整组净流。
		marker := g.end.record.Parameters
		if len(marker) != 2 || int(marker[0]) != g.item || int(marker[1]) != rateCeilCount(g.planned) {
			return fail("开放交付末端缺少聚合净流标注")
		}
		for _, input := range p.inputs {
			// 普通投影与原生球面都保留真实高度；二、三层入口不能被误当作地面交付占位。
			sameHeight := math.Abs(input.a.z-g.end.a.z) < 1e-5
			clearance := 2.
			if input.output != nil && input.output.a.x > input.a.x && math.Abs(input.output.a.y-input.a.y) < 1e-5 && math.Abs(input.output.a.z-input.a.z) < 1e-5 {
				clearance = b.lineBoundaryPitch()
			}
			if !alive[input] || input == g.end || math.Abs(input.a.x-g.end.a.x) > 1e-5 || sameHeight && math.Abs(input.a.y-g.end.a.y) < clearance-1e-5 {
				return fail("交付口没有与原料入口保持独立同侧边界")
			}
		}
		fulls := map[mode1DeliverySource]materialRate{}
		net, maximum := exact.Zero(), exact.Zero()
		for _, r := range g.members {
			id, ok := p.identities[r]
			if !ok || !present[r] || seenRoutes[r] || p.byRoute[r] != g || !quant.EqualFlowEdge(r.edge, id.edge) || !exact.Equal(r.rate, id.rate) || r.from != id.from || r.to != id.to || r.inputRole != id.role || r.start != id.start || r.edge.ItemID != g.item || r.end != g.end || r.boundary != g.end {
				return fail("canonical份额或真实交付边界被改变")
			}
			seenRoutes[r] = true
			actual, e := denseMaterialDirectedPath(id.first, g.end, alive)
			if e != nil || !sameDenseMaterialNodes(actual, r.path) {
				return fail("成员路径不是从原生产接带到预定交付口的完整真实链")
			}
			hasStart, hasHead := false, false
			for i, node := range actual {
				hasStart = hasStart || node == id.start
				hasHead = hasHead || node == g.head
				if i > 0 {
					edges[[2]*placed{actual[i-1], node}] = true
				}
			}
			if !hasStart || !hasHead {
				return fail("成员未经过自己的物理起点或预定合流头")
			}
			source, full, e := b.mode1DeliverySourceMaximum(r)
			if e != nil {
				return e
			}
			if _, known := fulls[source]; !known {
				fulls[source] = full
				maximum = exact.Add(maximum, full)
			}
			net = exact.Add(net, r.rate)
			checked := actual
			// 级联主带和机器毛流由独立规则核验，交付容量从溢流带开始。
			if r.cascade == nil {
				checked = append(append([]*placed{}, actual...), r.sharedPath...)
			}
			for _, node := range checked {
				if !alive[node] {
					return fail("份额引用蓝图外实体")
				}
				if !surfaceIsBelt(node.record.ItemID) {
					continue
				}
				if raw[node] {
					return fail("成品交付带混入原料带")
				}
				if item, known := colors[node]; known && item != g.item {
					return fail("不同交付物品混用带段")
				}
				colors[node] = g.item
				allowed[node] = true
				if loads[node] == nil {
					loads[node] = map[mode1DeliverySource]materialRate{}
				}
				loads[node][source] = full
			}
			for _, arm := range r.filters {
				arms[arm] = true
			}
			if buffer := r.from.buffers[r.edge.ItemID]; buffer != nil {
				for _, arm := range buffer.outArms {
					if alive[arm] && allowed[arm.output] {
						arms[arm] = true
					}
				}
			}
			if r.from.line != nil {
				for _, arm := range r.from.line.all {
					if arm.record.ItemID >= 2011 && arm.record.ItemID <= 2014 && arm.input != nil && arm.input.record.RecipeID > 0 && allowed[arm.output] {
						arms[arm] = true
					}
				}
			}
		}
		if len(fulls) != len(g.sources) || !exact.Equal(net, g.planned) || !exact.Equal(maximum, g.maximum) || exact.Cmp(maximum, b.logistics.beltCapacity) > 0 || exact.Cmp(net, maximum) > 0 {
			return fail("来源配置毛能力或净份额不守恒/超带宽")
		}
		for source, full := range fulls {
			if !exact.Equal(g.sources[source], full) {
				return fail("配置来源与计划不一致")
			}
		}
	}
	for _, r := range b.transportRoutes {
		if r.from != nil && r.to == nil && !seenRoutes[r] {
			return fail("对外份额缺少独立交付登记")
		}
	}
	for node, sources := range loads {
		full := exact.Zero()
		for _, v := range sources {
			full = exact.Add(full, v)
		}
		capacity, e := transport.BeltCapacityRat(int(node.record.ItemID) - 2000)
		if e != nil || int(node.record.ItemID) != 2000+b.setting.BeltLv || node.record.ModelIndex != node.record.ItemID-1966 {
			return fail("真实交付带等级或模型与请求不一致")
		}
		if exact.Cmp(full, capacity) > 0 {
			return &blueprint.Error{Code: "GEN_E_PORT_CAPACITY", Message: fmt.Sprintf("交付物品%d实际带段毛负载%.6f超过真实容量%.6f/min", colors[node], exact.Float64(full), exact.Float64(capacity))}
		}
	}
	for _, node := range b.all {
		if allowed[node.output] && !allowed[node] && !arms[node] {
			return fail("交付带被无关实体追加来源")
		}
	}
	p.edges = edges
	p.verified = true
	return nil
}
