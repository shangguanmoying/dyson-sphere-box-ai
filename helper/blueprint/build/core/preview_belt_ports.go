package build

// 文件职责：由真实连接推导最终带端方向，并在装配预览中识别已声明的外部端口。
// 使用：预览图标投影；边界：不写蓝图参数，不把邻近格、流量数值或库存角色当作带连接。

import "DysonSphereBox/helper/blueprint"

const (
	// beltInputIcon 表示已有下游、可从外部送入物料的带端。
	beltInputIcon = "input"
	// beltOutputIcon 表示已有上游、可向外继续接带的带端。
	beltOutputIcon = "output"
)

// previewCargoObject 排除监测器与喷涂机的带宿主关系；分拣器、设施端口及其他实际物料引用保留方向。
func previewCargoObject(item int16) bool { return item != 2030 && item != 2313 }

// beltPortLinks 对同一实体合并正反两种记录写法，重复引用不重复计数。
type beltPortLinks uint8

const (
	beltHasUpstream beltPortLinks = 1 << iota
	beltHasDownstream
)

// role 仅为恰有一侧连接的标记签发方向；孤立带、双向已接带和自环不产生额外端口。
func (s beltPortLinks) role() string {
	switch s {
	case beltHasDownstream:
		return beltInputIcon
	case beltHasUpstream:
		return beltOutputIcon
	default:
		return ""
	}
}

// beltCargoLinks 以实体身份记录当前可见的物料连接；编号从零开始，不以切片位置或平面坐标替代引用。
type beltCargoLinks[K comparable] map[K]beltPortLinks

// connect 忽略自引用、不可见端点及非物料宿主；两种引用写法投影为同一条有向边。
func (links beltCargoLinks[K]) connect(from, to K) {
	if from == to {
		return
	}
	a, validFrom := links[from]
	b, validTo := links[to]
	if validFrom && validTo {
		links[from] = a | beltHasDownstream
		links[to] = b | beltHasUpstream
	}
}

// finalBeltLinks 在同一份最终记录上核对所有入边与出边。只读索引也适用于非连续编号的解码蓝图。
func finalBeltLinks(records []blueprint.Building) beltCargoLinks[int32] {
	links := make(beltCargoLinks[int32], len(records))
	for _, r := range records {
		if r.Index >= 0 && previewCargoObject(r.ItemID) {
			links[r.Index] = 0
		}
	}
	for _, r := range records {
		links.connect(r.InputObjIdx, r.Index)
		links.connect(r.Index, r.OutputObjIdx)
	}
	return links
}

// temporaryBeltPorts 仅发布已有物料连接且匹配本次候选边界声明的图标。裁剪、换接后在完整场景重建，半成品机器排的临时断头始终不参与推断。
func (b *builder) temporaryBeltPorts() map[*placed]string {
	if len(b.transportRoutes) == 0 && len(b.stationLeftovers) == 0 {
		return nil
	}
	links := make(beltCargoLinks[*placed], len(b.all))
	for _, p := range b.all {
		if p != nil && previewCargoObject(p.record.ItemID) {
			links[p] = 0
		}
	}
	for _, p := range b.all {
		if p != nil {
			links.connect(p.input, p)
			links.connect(p, p.output)
		}
	}
	roles := map[*placed]string{}
	mark := func(p *placed, item int, role string) {
		if p != nil && links[p].role() == role && int(previewBeltMarkerItem(p.record)) == item && item > 0 {
			roles[p] = role
		}
	}
	for _, r := range b.transportRoutes {
		if r.boundary == nil || !surfaceIsBelt(r.boundary.record.ItemID) {
			continue
		}
		switch r.edge.FlowKind {
		case "external-input":
			mark(r.boundary, r.edge.ItemID, beltInputIcon)
			// 外供物品直接交付时，输入头和输出尾属于同一规范份额。
			if r.from == nil && r.to == nil {
				mark(r.end, r.edge.ItemID, beltOutputIcon)
			}
		case "target-output", "leftover":
			mark(r.boundary, r.edge.ItemID, beltOutputIcon)
		}
	}
	for _, r := range b.stationLeftovers {
		if len(r.path) > 0 {
			mark(r.path[len(r.path)-1], r.edge.ItemID, beltOutputIcon)
		}
	}
	return roles
}
