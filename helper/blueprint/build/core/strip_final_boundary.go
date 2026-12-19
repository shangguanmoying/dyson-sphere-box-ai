package build

// stripBoundaryWitness 将最终解码逐臂及来源守恒证据定位回已有的机器行。
// 独立塔端与行头之间可以有真实供料线，沿实际方向追踪到该行每台机器的对应臂。
type stripBoundaryWitness struct {
	proof   *stripCasimirProof
	indices map[*placed]int
}

func (b *builder) retainStripBoundary(p *stripCasimirProof) {
	ids := make(map[*placed]int, len(b.all))
	for i, q := range b.all {
		ids[q] = i
	}
	b.stripBoundary = &stripBoundaryWitness{p, ids}
}
func (b *builder) checkStripBoundary(l *line, head *placed, item int, input bool, graph map[*placed][]finalMaterialEdge) error {
	w := b.stripBoundary
	if w == nil || w.proof == nil || len(w.proof.records) != len(b.all) {
		return stripCasimirError("工序实物边界缺少本次冻结记录的来源与份额证据")
	}
	p := w.proof
	hi, ok := w.indices[head]
	if !ok || p.material[hi] != item {
		return stripCasimirError("行端记录 %d 不是实物流图中已证的物料 %d", hi, item)
	}
	for _, m := range l.machines {
		id, exists := w.indices[m]
		if !exists || p.owner[id] != m.owner {
			return stripCasimirError("登记机行的配方归属不符")
		}
		arms := p.outputArms[id]
		if input {
			arms = p.inputArms[id]
		}
		matched := 0
		for _, arm := range arms {
			r := p.records[arm]
			belt := int(r.OutputObjIdx)
			if input {
				belt = int(r.InputObjIdx)
			}
			if belt < 0 || belt >= len(b.all) || p.material[belt] != item {
				continue
			}
			from, to := b.all[belt], head
			if input {
				from, to = to, from
			}
			if !finalMaterialReaches(graph, from, to, item) {
				return stripCasimirError("机器%d物料%d未在按实际方向通过行端的有向带上取放", id, item)
			}
			matched++
		}
		if matched != 1 {
			return stripCasimirError("机器%d物料%d缺少唯一已证明的真实臂", id, item)
		}
	}
	return nil
}
