package build

// 文件职责：按真实投影、端点与宿主几何复用原生分拣器端点域。
// 使用：同一次生成的单区端点枚举；边界：联合碰撞和最终货物流仍分别检查，跨区或不完整输入实算。

import (
	"context"
	"math"
	"slices"
	"sync"
	"unsafe"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
)

// nativeInserterDomainMemoBytes 职责：限制域缓存的候选内存；使用：发布完整端点域时；边界：超过容量依然枚举所有候选。
const nativeInserterDomainMemoBytes = 32 << 20

// nativeInserterDomainMemo 职责：在独立候选间发布只读端点域；使用：请求注册表；边界：局部排序独占切片，盒的原型几何只读共享。
type nativeInserterDomainMemo struct {
	sync.RWMutex
	entries map[nativeInserterDomainKey]nativeInserterMemoEntry
	bytes   uintptr
}

// nativeInserterDomainRecord 职责：记录单臂或宿主参与端点枚举的几何和值契约；使用：域键；边界：局部连接身份按臂、输入、输出位置表达。
type nativeInserterDomainRecord struct {
	pose                [12]uint32
	item, model, recipe int16
}

// nativeInserterDomainKey 职责：绑定单区投影、裁切、选项和三条记录；使用：精确比较结构字段；边界：保留有符号零，不简化原生坐标。
type nativeInserterDomainKey struct {
	records                        [3]nativeInserterDomainRecord
	anchor, segments               int
	fromSlot, toSlot               int8
	root, cargo, short, configured bool
}

// nativeInserterMemoEntry 职责：保存完整域和裁切证据；使用：同姿态在不同尺寸窗口重试；边界：发生上界裁切时仅同实际边界可用。
type nativeInserterMemoEntry struct {
	choices []nativeInserterChoice
	bounds  nativeInserterDomainBounds
	bytes   uintptr
}

// nativeInserterDomainBounds 职责：跟踪枚举实际触及的非负端点上界；使用：证明新窗口没有改变几何候选；边界：负坐标在所有窗口均保持拒绝。
type nativeInserterDomainBounds struct {
	x, y, requiredX, requiredY float32
	clipped                    bool
}

// observe 职责：累计原规则使用的候选上界；使用：生成及检查端点；边界：不改变原候选的裁切与失败分派。
func (bounds *nativeInserterDomainBounds) observe(p blueprint.Point) {
	if p.X < 0 || p.Y < 0 {
		return
	}
	bounds.requiredX = max(bounds.requiredX, p.X)
	bounds.requiredY = max(bounds.requiredY, p.Y)
	bounds.clipped = bounds.clipped || !(p.X <= bounds.x && p.Y <= bounds.y)
}

// nativeDomainMemoFrom 职责：取请求私有端点域；使用：fitNativeInserterEndpoints；边界：多区坐标父链保持独立枚举。
func nativeDomainMemoFrom(ctx context.Context, encoding *surfaceEncoding) *nativeInserterDomainMemo {
	registry, _ := ctx.Value(candidateRegistryKey{}).(*candidateRegistry)
	if registry == nil || encoding.planar || encoding.plan == nil ||
		len(encoding.areas) != 1 || encoding.plan.PrimaryAreaIndex != 0 || encoding.relocation != nil {
		return nil
	}
	return &registry.nativeDomains
}

// makeNativeInserterDomainKey 职责：固定单臂试探的全部域输入；使用：已解析输入输出宿主；边界：有别名、跨区或其它分拣器宿主时拒绝缓存。
func makeNativeInserterDomainKey(encoding *surfaceEncoding, arm, input, output blueprint.Building, cargo, short bool) (nativeInserterDomainKey, bool) {
	if arm.AreaIndex != 0 || input.AreaIndex != 0 || output.AreaIndex != 0 ||
		arm.Index == input.Index || arm.Index == output.Index || input.Index == output.Index ||
		input.ItemID >= 2011 && input.ItemID <= 2014 || output.ItemID >= 2011 && output.ItemID <= 2014 {
		return nativeInserterDomainKey{}, false
	}
	key := nativeInserterDomainKey{
		anchor:   encoding.plan.AnchorLatitudeGrid,
		segments: encoding.plan.GridSegment, root: encoding.rootCoordinates, cargo: cargo, short: short,
		fromSlot: arm.InputFromSlot, toSlot: arm.OutputToSlot, configured: len(arm.Parameters) > 0,
	}
	for i, record := range [3]blueprint.Building{arm, input, output} {
		geometry := nativeInserterDomainRecord{item: record.ItemID, model: record.ModelIndex, recipe: record.RecipeID}
		for axis, value := range [...]float32{
			record.LocalOffset.X, record.LocalOffset.Y, record.LocalOffset.Z,
			record.LocalOffset2.X, record.LocalOffset2.Y, record.LocalOffset2.Z,
			record.Yaw, record.Tilt, record.Pitch, record.Yaw2, record.Tilt2, record.Pitch2,
		} {
			geometry.pose[axis] = math.Float32bits(value)
		}
		key.records[i] = geometry
	}
	return key, true
}

// load 职责：取出同姿态同宿主的完整候选集合；使用：端点枚举入口；边界：排序使用独立副本，冲突图不读取缓存盒的旧记录号。
func (memo *nativeInserterDomainMemo) load(key nativeInserterDomainKey, maxX, maxY float32) []nativeInserterChoice {
	memo.RLock()
	entry := memo.entries[key]
	memo.RUnlock()
	bounds := entry.bounds
	if bounds.x == maxX && bounds.y == maxY || !bounds.clipped && bounds.requiredX <= maxX && bounds.requiredY <= maxY {
		return slices.Clone(entry.choices)
	}
	return nil
}

// store 职责：发布已通过槽位、姿态和跨度检查的完整域；使用：端点枚举完成后；边界：域尚未排序，内存预算与搜索预算无关。
func (memo *nativeInserterDomainMemo) store(key nativeInserterDomainKey, choices []nativeInserterChoice, bounds nativeInserterDomainBounds) {
	bytes := unsafe.Sizeof(key) + 128 + uintptr(len(choices))*unsafe.Sizeof(nativeInserterChoice{})
	for _, choice := range choices {
		bytes += uintptr(cap(choice.boxes)) * unsafe.Sizeof(placement.OwnedBox{})
	}
	memo.Lock()
	defer memo.Unlock()
	old := memo.entries[key]
	if old.choices != nil && (!old.bounds.clipped || bounds.clipped) || bytes > nativeInserterDomainMemoBytes-memo.bytes+old.bytes {
		return
	}
	if memo.entries == nil {
		memo.entries = make(map[nativeInserterDomainKey]nativeInserterMemoEntry)
	}
	memo.entries[key] = nativeInserterMemoEntry{choices: slices.Clone(choices), bounds: bounds, bytes: bytes}
	memo.bytes = memo.bytes - old.bytes + bytes
}
