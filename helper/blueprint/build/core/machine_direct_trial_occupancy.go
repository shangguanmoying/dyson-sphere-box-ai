package build

// 文件职责：复用小型单机组端口试排中不可变前缀的静态盒和带节点占用形状。
// 使用：一次递归的兄弟槽位试探；边界：只处理无附加通道、无静态直连且不跨前缀接带的记录，其他情况走完整规则。

import (
	"context"
	"fmt"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
)

// machineDirectTrialOccupancy 职责：保留当前递归层的只读基准；使用：轮换实际附加端口时；边界：退回上层即废弃，禁止沿用到已改变的前缀。
type machineDirectTrialOccupancy struct {
	base             machineDirectTrialShapes
	ready, supported bool
}

// machineDirectTrialShapes 职责：保存单个独立记录段的盒和带节点球胶囊；使用：前缀与增量交叉核验；边界：两个段之间没有物理带接线。
type machineDirectTrialShapes struct {
	buildings []placement.OwnedBox
	belts     []machineDirectTrialBelt
}

// machineDirectTrialBelt 职责：将正式占位形状绑定实际带号；使用：相交检查诊断；边界：此处没有能关联静态建筑的原生设施带口。
type machineDirectTrialBelt struct {
	index int32
	probe surfaceBeltNodeProbe
}

// readMachineDirectTrialShapes 职责：在隔离记录段内按正式规则构造全部只读几何；使用：解析局部追加记录；边界：编号不连续、链接不纯或形状未知时退回公共规则。
func readMachineDirectTrialShapes(ctx context.Context, plane *surfaceEncoding, records []blueprint.Building, first int) (machineDirectTrialShapes, bool) {
	var out machineDirectTrialShapes
	if ctx.Err() != nil || !plane.planar || len(records) > 96 {
		return out, false
	}
	var previous [96]int // 上游位置使用加一编码，零表示带头。
	for i, record := range records {
		if int(record.Index) != first+i || record.AreaIndex != 0 {
			return out, false
		}
		if !surfaceIsBelt(record.ItemID) {
			switch record.ItemID {
			case 2020, 2030, 2313:
				return out, false
			default:
				if record.RecipeID <= 0 && record.ItemID != 2101 && !regionIsInserter(record.ItemID) {
					return out, false
				}
			}
			continue
		}
		if record.InputObjIdx >= 0 {
			return out, false
		}
		if record.OutputObjIdx >= 0 {
			next := int(record.OutputObjIdx) - first
			if next < 0 || next >= len(records) || !surfaceIsBelt(records[next].ItemID) || previous[next] != 0 {
				return out, false
			}
			previous[next] = i + 1
		}
	}
	cache := nativeInserterCacheFromContext(ctx, plane)
	var positions []vector
	var err error
	if cache == nil {
		positions, err = plane.surfaceWorldPositions(records)
	} else {
		positions, err = cache.positions(records, false)
	}
	catalog, catalogErr := placement.LoadCatalog()
	if err != nil || catalogErr != nil {
		return out, false
	}
	for i, record := range records {
		if regionIsInserter(record.ItemID) {
			continue
		}
		if surfaceIsBelt(record.ItemID) {
			point := placement.Vector{positions[i].x, positions[i].y, positions[i].z}
			before, after := point, point
			through := previous[i] > 0 && record.OutputObjIdx >= 0
			if through {
				upstream, downstream := positions[previous[i]-1], positions[int(record.OutputObjIdx)-first]
				before = placement.Vector{upstream.x, upstream.y, upstream.z}
				after = placement.Vector{downstream.x, downstream.y, downstream.z}
			}
			out.belts = append(out.belts, machineDirectTrialBelt{record.Index, plane.beltNodeProbe(point, before, after, through)})
			continue
		}
		shapes, err := catalog.Shapes(record.ItemID, record.ModelIndex)
		if err != nil {
			return out, false
		}
		for _, shape := range shapes {
			box, err := plane.colliderBox(positions[i], record.Yaw, shape)
			if err != nil {
				return out, false
			}
			out.buildings = append(out.buildings, placement.OwnedBox{Owner: int(record.Index), Geometry: box})
		}
	}
	return out, true
}

// checkMachineDirectTrialOccupancy 职责：用公共节点球和缩短胶囊判定隔离的带盒对；使用：单次局部增量；边界：调用前已排除一切带与非带的连接豁免。
func checkMachineDirectTrialOccupancy(belts []machineDirectTrialBelt, buildings []placement.OwnedBox) error {
	for _, belt := range belts {
		for _, building := range buildings {
			if belt.probe.overlapsBox(building.Geometry) {
				return &blueprint.Error{Code: "GEN_E_COLLISION", Message: fmt.Sprintf("局部传送带 %d 侵占建筑 %d 的真实建造盒", belt.index, building.Owner)}
			}
		}
	}
	return nil
}

// validate 职责：在固定前缀规则事实基础上只计算本次追加的带盒冲突；使用：局部端口或交付箱试排；边界：未知形状和连线仍由完整占用规则验证。
func (t *machineDirectTrialOccupancy) validate(ctx context.Context, plane *surfaceEncoding, records []blueprint.Building, fixed int) error {
	if fixed < 0 || fixed > len(records) {
		return plane.validateBeltBuildingOccupancy(ctx, records)
	}
	if !t.ready {
		t.base, t.supported = readMachineDirectTrialShapes(ctx, plane, records[:fixed], 0)
		if t.supported {
			t.supported = checkMachineDirectTrialOccupancy(t.base.belts, t.base.buildings) == nil
		}
		t.ready = true
	}
	if t.supported {
		if added, ok := readMachineDirectTrialShapes(ctx, plane, records[fixed:], fixed); ok {
			if err := checkMachineDirectTrialOccupancy(added.belts, t.base.buildings); err != nil {
				return err
			}
			if err := checkMachineDirectTrialOccupancy(t.base.belts, added.buildings); err != nil {
				return err
			}
			return checkMachineDirectTrialOccupancy(added.belts, added.buildings)
		}
	}
	return plane.validateBeltBuildingOccupancy(ctx, records)
}
