package build

// 文件职责：承载蓝图生成前的参数规范化与产线拆列计算。
// 使用：由统一生成入口和各模式布局阶段复用，保证所有模式使用同一份输入边界与带宽约束。
// 边界：不选择具体模式、不放置建筑、不装配物流网络，也不发布预览事件。

import (
	"math"
	"reflect"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

// NormalizeSetting 让方案分享与生成入口共用设备默认值、等级限制和额定带宽；仅校验配置，不执行布局。
func NormalizeSetting(s Setting) (Setting, error) { return normalizeSetting(s) }

// normalizeSetting 职责：补齐参考默认值并限制生成规模；使用：布局前；边界：不截断请求机器总数。
func normalizeSetting(s Setting) (Setting, error) {
	defaults := Setting{MaxMachineInALine: 15, BeltLv: 1, InserterLv: 1, MaxLays: 3, SmelterMaxCount: 15, WorkbenchMaxCount: 15, RefineryMaxCount: 15, ChemicalMaxCount: 15, ColliderMaxCount: 15, MatrixMaxCount: 999, MergeType: 2, BlockWidthLimit: 50, LocalStationHitRadius: 7}
	v, d := reflect.ValueOf(&s).Elem(), reflect.ValueOf(defaults)
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		switch field.Kind() {
		case reflect.Int:
			if field.Int() < 0 || field.Int() > 10000 {
				return s, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "布局整数参数超限"}
			}
			if field.Int() == 0 {
				field.Set(d.Field(i))
			}
		case reflect.Float64:
			n := field.Float()
			if n < 0 || n > 1000000 || math.IsNaN(n) || math.IsInf(n, 0) {
				return s, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "布局数值无效"}
			}
			if n == 0 {
				field.Set(d.Field(i))
			}
		}
	}
	if s.NeedPower == nil {
		value := true
		s.NeedPower = &value
	}
	if s.Mix2 == nil {
		value := true
		s.Mix2 = &value
	}
	if s.StationInputPilerLevel > 4 {
		return s, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "塔进料场景的集装级别必须为 0 到 4"}
	}
	if s.BeltLv > 3 || s.InserterLv > 4 || s.MaxLays > 15 || s.MergeType > 2 || s.BlockWidthLimit < 10 {
		return s, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "带/分拣器等级、堆叠或布局方式无效"}
	}
	// 旧工作区的 BeltSpeed 只作读取兼容，不能覆盖所选等级的单带能力。
	capacity, err := transport.BeltCapacityRat(s.BeltLv)
	if err != nil {
		return s, err
	}
	s.BeltSpeed = exact.Float64(capacity)
	return s, nil
}

// lineCounts 职责：按单机满负荷毛流、真实带宽和列上限均匀拆列；使用：每条量化产线；边界：不把期望速率均摊到整数机器当作已降速，不丢机器。
func lineCounts(p productionLine, r quant.Recipe, s Setting) ([]int, error) {
	return lineCountsWithStrategy(p, r, s, false)
}

// lineCountsWithStrategy 职责：在同一真实容量和行上限内选择均衡或优先填满分组；使用：mode1密铺独立候选；边界：默认仍均衡，策略不改变机器数、每台能力或请求设置。
func lineCountsWithStrategy(p productionLine, r quant.Recipe, s Setting, capacityFill bool) ([]int, error) {
	return lineCountsWithinRows(p, r, s, capacityFill, s.productionRowLimit(p.MachineType))
}

// productionRowLimit 给出玩家对一条物理机器排设定的上限。研究站按其独立的堆叠列数处理。
func (s Setting) productionRowLimit(machineType int) int {
	limit := s.maxCount(machineType)
	if s.MaxMachineInALine > 0 && machineType != 6 {
		limit = min(limit, s.MaxMachineInALine)
	}
	return limit
}

// lineCountsWithinRows 在已知物理排位上限内，再以每种物料的实际单带毛流收紧容量组。
func lineCountsWithinRows(p productionLine, r quant.Recipe, s Setting, capacityFill bool, rowLimit int) ([]int, error) {
	limit, err := productionBeltRowLimit(p, r, s, rowLimit)
	if err != nil {
		return nil, err
	}
	lines := (p.MachineCount + limit - 1) / limit
	balanced := (p.MachineCount + lines - 1) / lines
	if capacityFill {
		balanced = limit
	}
	result := make([]int, 0, lines)
	for left := p.MachineCount; left > 0; {
		n := min(left, balanced)
		result = append(result, n)
		left -= n
	}
	return result, nil
}

// productionBeltRowLimit 职责：求单行满负荷上限；使用：档位试算和真实拆行；边界：只核验能力，最小档位试算无需生成逐行数组。
func productionBeltRowLimit(p productionLine, r quant.Recipe, s Setting, rowLimit int) (int, error) {
	capacity, err := transport.BeltCapacityRat(s.BeltLv)
	if err != nil {
		return 0, err
	}
	if p.MachineCount <= 0 || p.MachineCount > 10000 || p.facts == nil {
		return 0, &blueprint.Error{Code: "GEN_E_PLAN_STALE", Message: "无效的机器数或产线事实"}
	}
	limit := rowLimit
	if labSevenPorts(p, r) {
		ports := planLabSevenInserters(p, r, s, p.MachineCount)
		if ports.capacityError != nil {
			return 0, ports.capacityError
		}
		limit = min(limit, ports.layers)
	}
	// 喷涂及自定义倍率以可信计划的单机毛流为准；每种物品独立占带，
	// 不能累加不同产物，也不能用期望流量/取整机器数低估整行满载需求。
	maximum := exact.Clone(p.facts.SingleMachineSprayInput)
	for _, loads := range []map[int]materialRate{p.facts.SingleMachineRecipeInputs, p.facts.SingleMachineGrossOutputs} {
		for _, amount := range loads {
			maximum = exact.Max(maximum, amount)
		}
	}
	if !exact.IsPositive(maximum) {
		return 0, machineMaterialFlowError(r.ID, "单机没有正的物料毛流")
	}
	limit = min(limit, rateFloorCount(exact.MustQuo(capacity, maximum)))
	if limit <= 0 {
		return 0, &blueprint.Error{Code: "GEN_E_OVERFLOW", Message: "带速不足以支持一台机器，请升级传送带"}
	}
	return limit, nil
}
