package stationfeed

// 文件职责：适配已有塔口输入输出 JSON。使用：外部 Go 调用。边界：内部逐段证明全程使用有理数。
import (
	"math/big"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
)

// Tap 职责：绑定一个可信计划消费份额到已放置的入料爪及生产机。
// 边界：速率来自调用方的规范流图或配置毛流校验，蓝图带标记不提供该速率。
type Tap struct {
	SorterIndex    int32   `json:"sorterIndex"`
	MachineIndex   int32   `json:"machineIndex"`
	ItemsPerMinute float64 `json:"itemsPerMinute"`
	// ItemsPerMinuteExact 职责：记录无损数值。使用：边界回放。边界：旧请求允许省略。
	ItemsPerMinuteExact *quant.ExactNumber `json:"itemsPerMinuteExact,omitempty"`
}

// Feed 职责：绑定单口物料和机器端消费份额。边界：塔和实体索引用对象编号，
// 同一口只允许登记一次，额定预算不适用于任意机器输出或再转运带。
type Feed struct {
	StationIndex        int32   `json:"stationIndex"`
	Port                int     `json:"port"`
	ItemID              int     `json:"itemId"`
	TotalItemsPerMinute float64 `json:"totalItemsPerMinute"`
	// TotalItemsPerMinuteExact 职责：记录无损数值。使用：边界回放。边界：旧请求允许省略。
	TotalItemsPerMinuteExact *quant.ExactNumber `json:"totalItemsPerMinuteExact,omitempty"`
	Taps                     []Tap              `json:"taps"`
}

// BeltProof 职责：记录最终带节点实际承载的余量。边界：份额已经扣除上游取料。
type BeltProof struct {
	Index          int32   `json:"index"`
	BeltGrade      int     `json:"beltGrade"`
	ItemsPerMinute float64 `json:"itemsPerMinute"`
	// ItemsPerMinuteExact 职责：记录无损数值。使用：边界回放。边界：旧请求允许省略。
	ItemsPerMinuteExact *quant.ExactNumber `json:"itemsPerMinuteExact,omitempty"`
	PacketsPerMinute    float64            `json:"packetsPerMinute"`
	// PacketsPerMinuteExact 职责：记录无损数值。使用：边界回放。边界：旧请求允许省略。
	PacketsPerMinuteExact *quant.ExactNumber `json:"packetsPerMinuteExact,omitempty"`
	RatedPacketsPerMinute float64            `json:"ratedPacketsPerMinute"`
	// RatedPacketsPerMinuteExact 职责：记录无损数值。使用：边界回放。边界：旧请求允许省略。
	RatedPacketsPerMinuteExact *quant.ExactNumber `json:"ratedPacketsPerMinuteExact,omitempty"`
	RatedItemsPerMinute        float64            `json:"ratedItemsPerMinute"`
	// RatedItemsPerMinuteExact 职责：记录无损数值。使用：边界回放。边界：旧请求允许省略。
	RatedItemsPerMinuteExact *quant.ExactNumber `json:"ratedItemsPerMinuteExact,omitempty"`
	ConsumerTaps             []Tap              `json:"consumerTaps,omitempty"`
}

// Proof 职责：回报重新解析的塔口及带链容量。边界：装配及运行几何另验。
type Proof struct {
	PortBudget PortBudget  `json:"portBudget"`
	Belts      []BeltProof `json:"belts"`
}

// VerifyDirectFeeds 职责：校验兼容输入并输出无损证据。使用：直接调用塔口核验。边界：任一双表示不一致或投影越界均报错。
func VerifyDirectFeeds(records []blueprint.Building, scenario *Scenario, feeds []Feed) ([]Proof, error) {
	input := make([]FeedRat, len(feeds))
	strict := false
	for _, feed := range feeds {
		strict = strict || feed.TotalItemsPerMinuteExact != nil
		for _, tap := range feed.Taps {
			strict = strict || tap.ItemsPerMinuteExact != nil
		}
	}
	read := quant.ParseExactNumberInput
	if strict {
		read = quant.ParseExactNumberWithFloat
	}
	for i, f := range feeds {
		value, err := read(f.TotalItemsPerMinuteExact, f.TotalItemsPerMinute)
		if err != nil {
			return nil, err
		}
		r := FeedRat{StationIndex: f.StationIndex, Port: f.Port, ItemID: f.ItemID, TotalItemsPerMinute: value}
		for _, t := range f.Taps {
			n, err := read(t.ItemsPerMinuteExact, t.ItemsPerMinute)
			if err != nil {
				return nil, err
			}
			r.Taps = append(r.Taps, TapRat{SorterIndex: t.SorterIndex, MachineIndex: t.MachineIndex, ItemsPerMinute: n})
		}
		input[i] = r
	}
	proofs, err := VerifyDirectFeedsRat(records, scenario, input)
	if err != nil {
		return nil, err
	}
	out := make([]Proof, len(proofs))
	for i, r := range proofs {
		out[i].PortBudget = r.PortBudget
		for _, belt := range r.Belts {
			v := BeltProof{Index: belt.Index, BeltGrade: belt.BeltGrade}
			project := func(amount *big.Rat, n **quant.ExactNumber, f *float64) error {
				var e error
				*n, *f, e = quant.ToExactNumberChecked(amount)
				return e
			}
			if err := project(belt.ItemsPerMinute, &v.ItemsPerMinuteExact, &v.ItemsPerMinute); err != nil {
				return nil, err
			}
			if err := project(belt.PacketsPerMinute, &v.PacketsPerMinuteExact, &v.PacketsPerMinute); err != nil {
				return nil, err
			}
			if err := project(belt.RatedPacketsPerMinute, &v.RatedPacketsPerMinuteExact, &v.RatedPacketsPerMinute); err != nil {
				return nil, err
			}
			if err := project(belt.RatedItemsPerMinute, &v.RatedItemsPerMinuteExact, &v.RatedItemsPerMinute); err != nil {
				return nil, err
			}
			for _, tap := range belt.ConsumerTaps {
				t := Tap{SorterIndex: tap.SorterIndex, MachineIndex: tap.MachineIndex}
				if err := project(tap.ItemsPerMinute, &t.ItemsPerMinuteExact, &t.ItemsPerMinute); err != nil {
					return nil, err
				}
				v.ConsumerTaps = append(v.ConsumerTaps, t)
			}
			out[i].Belts = append(out[i].Belts, v)
		}
	}
	return out, nil
}
