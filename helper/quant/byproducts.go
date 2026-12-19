package quant

// 文件职责：以精确有理数公开多产物配方的实际供需与持续过剩，区分缓冲和消耗；使用：量化结果及界面物料平衡说明；边界：所有数值来自已守恒净流，不把有限库存当作永久去向。

import (
	"math/big"
	"sort"
)

// ByproductBalance 职责：汇总耦合产物的期望供需（含无损精确值）；使用：界面展示内部利用与必须外运量；边界：不代表所有整数设备同时满负荷。
type ByproductBalance struct {
	// ItemID 职责：标识物料；使用：图节点联动；边界：必须存在于原型数据。
	ItemID int `json:"itemId"`
	// Name 职责：提供物料名称；使用：结果提示；边界：不作为实体身份。
	Name string `json:"name"`
	// ProducedPerMinute 职责：汇总本厂净产出浮点投影；使用：扣除机器内回收后的供给；边界：精确值见 ProducedExact。
	ProducedPerMinute float64 `json:"producedPerMinute"`
	// ProducedExact 职责：汇总本厂净产出无损值；使用：精确核验；边界：包含各配方来源。
	ProducedExact *ExactNumber `json:"producedExact,omitempty"`
	// ConsumedPerMinute 职责：汇总厂内净消耗浮点投影；使用：说明优先利用份额；边界：精确值见 ConsumedExact。
	ConsumedPerMinute float64 `json:"consumedPerMinute"`
	// ConsumedExact 职责：汇总厂内净消耗无损值；使用：精确核验；边界：包含生产及喷涂需求。
	ConsumedExact *ExactNumber `json:"consumedExact,omitempty"`
	// ImportedPerMinute 职责：记录补足内部缺口的外供浮点投影；使用：区分联产与外部原料；边界：精确值见 ImportedExact。
	ImportedPerMinute float64 `json:"importedPerMinute"`
	// ImportedExact 职责：记录补足内部缺口的外供无损值；使用：精确核验；边界：不是额外副产物。
	ImportedExact *ExactNumber `json:"importedExact,omitempty"`
	// TargetPerMinute 职责：记录已经分配的目标交付浮点投影；使用：从过剩中排除显式产品；边界：精确值见 TargetExact。
	TargetPerMinute float64 `json:"targetPerMinute"`
	// TargetExact 职责：记录已经分配的目标交付无损值；使用：精确核验；边界：目标本身仍需取走。
	TargetExact *ExactNumber `json:"targetExact,omitempty"`
	// SurplusPerMinute 职责：记录必须持续排出的剩余浮点投影；使用：出口、缓存与运行提示；边界：精确值见 SurplusExact。
	SurplusPerMinute float64 `json:"surplusPerMinute"`
	// SurplusExact 职责：记录必须持续排出的剩余无损值；使用：精确核验；边界：缓存不能令该数值消失。
	SurplusExact *ExactNumber `json:"surplusExact,omitempty"`
}

// byproductBalances 职责：以精确有理数从已验证供需的输入输出汇总联产物料；使用：Solve 收尾；边界：不修改方案或虚增下游消耗。
func byproductBalances(d *Dataset, plan Result) []ByproductBalance {
	items := map[int]bool{}
	for _, p := range plan.Productions {
		index, exists := d.RecipeByID[p.RecipeID]
		if exists && len(d.Recipes[index].Results) > 1 {
			for _, id := range d.Recipes[index].Results {
				items[id] = true
			}
		}
	}
	ids := make([]int, 0, len(items))
	for id := range items {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	rateOf := func(item ItemRate) *big.Rat {
		r, err := parseExactNumberInput(item.Exact, item.RatePerMinute)
		if err != nil {
			return ratZero()
		}
		return r
	}
	targetOf := func(t Target) *big.Rat {
		if t.Exact != nil {
			if r, err := ratFromExact(t.Exact); err == nil {
				return r
			}
		}
		r, err := parseOptionalExactRat(t.RateExact, t.RatePerMinute)
		if err != nil {
			return ratZero()
		}
		return r
	}
	out := make([]ByproductBalance, 0, len(ids))
	for _, id := range ids {
		produced, consumed, imported, targeted, surplus := ratZero(), ratZero(), ratZero(), ratZero(), ratZero()
		for _, p := range plan.Productions {
			for _, rate := range p.Outputs {
				if rate.ItemID == id {
					produced = ratAdd(produced, rateOf(rate))
				}
			}
			for _, rate := range p.Inputs {
				if rate.ItemID == id {
					consumed = ratAdd(consumed, rateOf(rate))
				}
			}
		}
		for _, rate := range plan.RawInputs {
			if rate.ItemID == id {
				imported = ratAdd(imported, rateOf(rate))
			}
		}
		for _, target := range plan.Targets {
			if target.ItemID == id {
				targeted = ratAdd(targeted, targetOf(target))
			}
		}
		for _, rate := range plan.Leftovers {
			if rate.ItemID == id {
				surplus = ratAdd(surplus, rateOf(rate))
			}
		}
		out = append(out, ByproductBalance{
			ItemID:            id,
			Name:              d.ByID[id].Name,
			ProducedPerMinute: ratFloat64(produced),
			ProducedExact:     exactFromRat(produced),
			ConsumedPerMinute: ratFloat64(consumed),
			ConsumedExact:     exactFromRat(consumed),
			ImportedPerMinute: ratFloat64(imported),
			ImportedExact:     exactFromRat(imported),
			TargetPerMinute:   ratFloat64(targeted),
			TargetExact:       exactFromRat(targeted),
			SurplusPerMinute:  ratFloat64(surplus),
			SurplusExact:      exactFromRat(surplus),
		})
	}
	return out
}
