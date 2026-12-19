package transport

// 文件职责：以精确有理数统一原版基础传送带每分钟额定容量和均匀拆带；使用：所有蓝图模式、预检、统计和诊断；边界：不推测科技、堆叠或 Mod 倍率，不静默升级等级。

import (
	"fmt"
	"math/big"

	"DysonSphereBox/utils/exact"
)

// BeltCapacityRat 职责：以精确有理数返回选定等级单条独立带的每分钟额定容量；使用：蓝图物流规划、拆路和容量核验唯一权威入口；边界：仅接受等级 1..3，精确值为 360/1、720/1、1800/1 件每分钟。
func BeltCapacityRat(level int) (*big.Rat, error) {
	switch level {
	case 1:
		return exact.Int(360), nil
	case 2:
		return exact.Int(720), nil
	case 3:
		return exact.Int(1800), nil
	default:
		return nil, fmt.Errorf("传送带等级 %d 无效，支持 1 到 3", level)
	}
}

// BeltCapacityExact 职责：以无损 Rational 返回选定等级单条独立带的每分钟额定容量；使用：物流诊断 DTO 输出；边界：仅接受等级 1..3。
func BeltCapacityExact(level int) (*exact.Rational, error) {
	capRat, err := BeltCapacityRat(level)
	if err != nil {
		return nil, err
	}
	return exact.FromRat(capRat), nil
}

// BeltCapacityPerMinute 职责：返回选定等级单条独立带容量的兼容浮点投影；使用：历史接口与最终 DTO 兼容边界；边界：内部业务比较请使用 BeltCapacityRat。
func BeltCapacityPerMinute(level int) (float64, error) {
	capRat, err := BeltCapacityRat(level)
	if err != nil {
		return 0, err
	}
	return exact.Float64(capRat), nil
}

// SplitLanesRat 职责：按所选带等级以零容差精确有理数把计划流量均分为独立 lane；使用：自动多入口下界与精确拆路；边界：拒绝 nil、负数和超出 100000 路上限的规模，360/min 恰为 1 路，360+1e-12 拆为 2 路。
func SplitLanesRat(rate *big.Rat, level int) ([]*big.Rat, error) {
	capacity, err := BeltCapacityRat(level)
	if err != nil {
		return nil, err
	}
	if rate == nil || rate.Sign() < 0 {
		return nil, fmt.Errorf("物料流量必须为有限非负数")
	}
	if err := exact.CheckBitLen(rate); err != nil {
		return nil, err
	}
	if rate.Sign() == 0 {
		return []*big.Rat{}, nil
	}
	count, err := exact.CeilIntBounded(exact.MustQuo(rate, capacity), 100000)
	if err != nil {
		return nil, fmt.Errorf("自动 lane 数超过 100000 上限，请拆分目标")
	}
	perLane := exact.MustQuo(rate, exact.Int(int64(count)))
	if err := exact.CheckBitLen(perLane); err != nil {
		return nil, err
	}
	lanes := make([]*big.Rat, count)
	for i := range lanes {
		lanes[i] = exact.Clone(perLane)
	}
	return lanes, nil
}

// SplitLanes 职责：按所选等级把浮点计划流量经精确有理数均分为独立 lane 并投影返回；使用：兼容既有调用方；边界：内部物流计算请优先使用 SplitLanesRat。
func SplitLanes(rate float64, level int) ([]float64, error) {
	r, err := exact.FromFloat(rate)
	if err != nil {
		return nil, fmt.Errorf("物料流量必须为有限非负数")
	}
	exactLanes, err := SplitLanesRat(r, level)
	if err != nil {
		return nil, err
	}
	lanes := make([]float64, len(exactLanes))
	for i, lane := range exactLanes {
		lanes[i] = exact.Float64(lane)
	}
	return lanes, nil
}
