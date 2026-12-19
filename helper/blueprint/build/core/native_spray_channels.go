package build

// 文件职责：校正原生球面上仿射缩放后偏出通道的高层供剂节点。
// 使用：原生槽位适配事务内，在货物重绑之前；边界：只移动指定供剂带及附着监测器，保留物料带、设备、层高和连接。

import (
	"context"
	"math"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
)

// nativeSprayDock 职责：保留已定位供剂宿主和连续剂带方向；使用：同段的槽位与节点一起校正；边界：不会跨弯或进入不同高度。
type nativeSprayDock struct {
	point     vector
	alongX    bool
	needsMove bool
}

// alignNativeSprayChannels 职责：将失配的供剂带中心落回喷涂机原型槽；使用：已固定200分段根坐标；边界：只修改候选副本，完整终检失败由外层端口事务回滚。
func (b *builder) alignNativeSprayChannels(ctx context.Context, encoding *surfaceEncoding, records []blueprint.Building) error {
	if len(b.machineLines) == 0 {
		return nil
	}
	var coaters map[*placed]bool
	for _, line := range b.machineLines {
		for _, coater := range line.coaters {
			if coaters == nil {
				coaters = make(map[*placed]bool)
			}
			coaters[coater] = true
		}
	}
	if len(coaters) == 0 {
		return nil
	}
	world, err := encoding.surfaceWorldPositions(records)
	if err != nil {
		return err
	}
	catalog, err := placement.LoadCatalog()
	if err != nil {
		return err
	}
	indices := make(map[*placed]int, len(b.all))
	for i, entity := range b.all {
		indices[entity] = i
	}
	belts := indexFinalCoaterBelts(b.all)
	docks := make(map[int]nativeSprayDock)
	coaterHosts := make(map[int]int)
	maxX, maxY := encoding.entityBounds()
	for i, coater := range b.all {
		if !coaters[coater] {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		host, err := assembledCoaterDoseHost(coater, belts)
		if err != nil {
			return err
		}
		n, exists := indices[host]
		if !exists {
			// 异形模板可能采用共享剂路，由冻结记录证明其真正的槽和物料。
			continue
		}
		record := records[i]
		proto, err := catalog.Geometry(record.ItemID, record.ModelIndex)
		if err != nil {
			return err
		}
		pose, err := encoding.recordPose(world[i], record.Yaw, 0, 0)
		if err != nil {
			return err
		}
		channel, err := sprayChannelAt(proto, pose, 1)
		if err != nil {
			return err
		}
		point := nativeSingleAreaPoint(encoding, channel.logical, host.a.x)
		point.z = host.a.z
		if existing, ok := docks[n]; ok && !flySamePoint(existing.point, point) {
			return surfaceSprayError("供剂带%d无法同时对齐多个喷涂槽", records[n].Index)
		}
		yaw := float64(record.Yaw) * math.Pi / 180
		docks[n] = nativeSprayDock{point, math.Abs(math.Cos(yaw)) > .5,
			!channel.contains(placement.Vector{world[n].x, world[n].y, world[n].z})}
		coaterHosts[i] = n
	}
	proposals := b.nativeSprayBeltProposals(indices, docks)
	for i, point := range proposals {
		if point.x < 0 || point.y < 0 || point.x > float64(maxX) || point.y > float64(maxY) {
			return surfaceSprayError("真实供剂带%d超出当前编码包络", records[i].Index)
		}
	}
	for i, entity := range b.all {
		if host, ok := coaterHosts[i]; ok {
			if point, moved := proposals[host]; moved && point != b.all[host].a {
				entity.nativeAlignedDoseHost = b.all[host]
			}
		}
	}
	for i, entity := range b.all {
		point, moved := proposals[i]
		if host, exists := indices[entity.flowMonitorHost]; !moved && exists {
			point, moved = proposals[host]
		}
		if moved {
			entity.a, entity.b = point, point
			records[i].LocalOffset = blueprint.Point{X: float32(point.x), Y: float32(point.y), Z: float32(point.z)}
			records[i].LocalOffset2 = records[i].LocalOffset
		}
	}
	return nil
}

// nativeSprayBeltProposals 职责：沿真实直连同层剂路在各已校正端口间连续插值；使用：原生试摆；边界：碰到弯头、汇分流或高差停止，保持所有连接与槽号。
func (b *builder) nativeSprayBeltProposals(indices map[*placed]int, docks map[int]nativeSprayDock) map[int]vector {
	previous := map[int][]int{}
	for i, p := range b.all {
		if j, exists := indices[p.output]; exists && surfaceIsBelt(p.record.ItemID) && surfaceIsBelt(p.output.record.ItemID) {
			previous[j] = append(previous[j], i)
		}
	}
	proposals := make(map[int]vector)
	seen := make(map[int]bool)
	for first := range b.all {
		dock, exists := docks[first]
		if !exists || seen[first] || !dock.needsMove {
			continue
		}
		point := b.all[first].a
		collinear := func(i int) bool {
			q := b.all[i].a
			if !surfaceIsBelt(b.all[i].record.ItemID) || math.Abs(q.z-point.z) > 1e-6 {
				return false
			}
			if dock.alongX {
				return math.Abs(q.y-point.y) <= 1e-6
			}
			return math.Abs(q.x-point.x) <= 1e-6
		}
		route := []int{first}
		left := first
		seen[first] = true
		for len(previous[left]) == 1 {
			n := previous[left][0]
			if seen[n] || !collinear(n) {
				break
			}
			left = n
			seen[left] = true
			route = append(route, left)
		}
		slices.Reverse(route)
		for right := first; ; {
			n, exists := indices[b.all[right].output]
			if !exists || seen[n] || !collinear(n) || len(previous[n]) != 1 {
				break
			}
			right = n
			seen[right] = true
			route = append(route, right)
		}
		b.setNativeSprayTrackProposals(route, docks, proposals, dock.alongX)
	}
	return proposals
}

// setNativeSprayTrackProposals 职责：让相邻剂带节点跟随物理槽位的经纬补偿，避免只移动一格使带的切向超限；使用：同一直轨；边界：保留投影到原轨的层高，不新增实体。
func (b *builder) setNativeSprayTrackProposals(route []int, docks map[int]nativeSprayDock, proposals map[int]vector, alongX bool) {
	anchors := make([]int, 0, len(route))
	for rank, i := range route {
		if _, exists := docks[i]; exists {
			anchors = append(anchors, rank)
		}
	}
	along := func(p vector) float64 {
		if alongX {
			return p.x
		}
		return p.y
	}
	for rank, i := range route {
		point := b.all[i].a
		next, _ := slices.BinarySearch(anchors, rank)
		lo, hi := route[anchors[max(0, next-1)]], route[anchors[min(next, len(anchors)-1)]]
		a, c := b.all[lo].a, b.all[hi].a
		p, q := docks[lo].point, docks[hi].point
		t := 0.
		if gap := along(c) - along(a); math.Abs(gap) > 1e-6 {
			t = max(0, min(1, (along(point)-along(a))/gap))
		}
		proposals[i] = vector{x: point.x + (p.x-a.x)*(1-t) + (q.x-c.x)*t,
			y: point.y + (p.y-a.y)*(1-t) + (q.y-c.y)*t, z: point.z}
	}
}
