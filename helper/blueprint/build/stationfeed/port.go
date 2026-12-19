// Package stationfeed 校验同一物流塔口到直接消费者的专用原料带。
package stationfeed

import (
	"errors"
	"fmt"
	"math/big"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

const (
	stationWords  = 2048
	pilerField    = 328
	maxCargoStack = 4
)

var (
	ErrScenario  = errors.New("无效的塔集装场景")
	ErrPort      = errors.New("无效的塔出带口")
	ErrNotDirect = errors.New("路线不是塔口到消费者的专用直连")
	ErrFlow      = errors.New("塔直供流量账无效")
	ErrCapacity  = errors.New("塔直供容量不足")
)

// Scenario 职责：声明运行条件里的原生 stationPilerLevel。边界：缺省或
// 零值按单件设计。大于一的值是显式工况假设，不能证明存档或库存状态。
type Scenario struct {
	StationPilerLevel int `json:"stationPilerLevel,omitempty"`
}

// PortBudget 职责：保存从塔记录复算的单口货包依据。使用：已分配塔槽后估算入口。
// 边界：规划结果须经最终实体复核。实际持续满叠还依赖供料、库存和取放节拍。
type PortBudget struct {
	StationIndex       int32 `json:"stationIndex"`
	Port               int   `json:"port"`
	ItemID             int   `json:"itemId"`
	StorageSlot        int   `json:"storageSlot"`
	EncodedPilerCount  int   `json:"encodedPilerCount"`
	ScenarioPilerLevel int   `json:"scenarioPilerLevel"`
	ItemsPerCargo      int   `json:"itemsPerCargo"`
}

// InspectPort 职责：校验实际塔记录、输出方向与对应库存，解析条件集装数。
// 边界：只支持普通本地/星际塔的物品库存槽，端口从零开始，库存槽从一开始。
func InspectPort(tower blueprint.Building, port, itemID int, scenario *Scenario) (PortBudget, error) {
	level := 0
	if scenario != nil {
		level = scenario.StationPilerLevel
	}
	if level < 0 || level > maxCargoStack {
		return PortBudget{}, fmt.Errorf("%w：stationPilerLevel=%d", ErrScenario, level)
	}
	slots, model := 0, int16(0)
	switch tower.ItemID {
	case 2103:
		slots, model = 4, 49
	case 2104:
		slots, model = 5, 50
	}
	if slots == 0 || tower.ModelIndex != model || tower.Index < 0 || len(tower.Parameters) != stationWords || port < 0 || port >= 12 || itemID <= 0 {
		return PortBudget{}, fmt.Errorf("%w：塔 %d 口 %d 物品 %d", ErrPort, tower.Index, port, itemID)
	}
	params := tower.Parameters
	base := 192 + port*4
	slot := int(params[base+1])
	if params[base] != 1 || slot < 1 || slot > slots {
		return PortBudget{}, fmt.Errorf("%w：塔 %d 口 %d 方向或库存号不匹配", ErrPort, tower.Index, port)
	}
	stock := (slot - 1) * 6
	if int(params[stock]) != itemID || params[stock+3] <= 0 {
		return PortBudget{}, fmt.Errorf("%w：塔 %d 口 %d 库存 %d 未配置物品 %d", ErrPort, tower.Index, port, slot, itemID)
	}
	encoded := int(params[pilerField])
	if encoded < 0 || encoded > maxCargoStack {
		return PortBudget{}, fmt.Errorf("%w：塔 %d 的 [328]=%d", ErrPort, tower.Index, encoded)
	}
	// 游戏落地会把超出科技的固定值重置为自动。两者均以落地科技为上界。
	stack := max(1, level)
	if encoded > 0 {
		stack = min(stack, encoded)
	}
	return PortBudget{tower.Index, port, itemID, slot, encoded, level, stack}, nil
}

// BeltLoad 职责：按已知带级和当前物料份额计算货包负载。边界：只给已检验的
// 专用塔出带使用该份额，机械臂及其它产线保持原容量检查。
func (p PortBudget) BeltLoad(beltGrade int, itemsPerMinute float64) (float64, float64, error) {
	rate, err := exact.FromFloat(itemsPerMinute)
	if err != nil {
		return 0, 0, err
	}
	packets, limit, err := p.BeltLoadRat(beltGrade, rate)
	return exact.Float64(packets), exact.Float64(limit), err
}

// BeltLoadRat 职责：按实物带等级及每包件数核算件流和货包流。使用：塔口逐段核验。边界：等于额定允许，任意正超额报错。
func (p PortBudget) BeltLoadRat(grade int, items *big.Rat) (packets, limit *big.Rat, err error) {
	if p.ItemsPerCargo < 1 || p.ItemsPerCargo > maxCargoStack || items == nil || items.Sign() < 0 {
		return nil, nil, ErrFlow
	}
	limit, err = transport.BeltCapacityRat(grade)
	if err != nil {
		return nil, nil, err
	}
	packets = exact.MustQuo(items, exact.Int(int64(p.ItemsPerCargo)))
	if exact.Cmp(packets, limit) > 0 {
		return packets, limit, fmt.Errorf("%w：%s 件/min，%s 包/min 超过 %s 包/min", ErrCapacity, items, packets, limit)
	}
	return packets, limit, nil
}
