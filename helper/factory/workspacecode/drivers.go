package workspacecode

// 文件职责：把三类定量驱动的速率转换为单一精确分数字段。使用：第一版载荷往返；边界：零配额、未指定锁定速率与显式零严格区分。

import (
	"strings"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

// itemDriver 是目标或定量原输入的共享表示，仅原输入允许指定供给模式。
type itemDriver struct {
	Item int    `json:"i"`
	Rate string `json:"r"`
	Mode string `json:"m,omitempty"`
}

// recipePin 使用原型 ID 标识配方与主产物；保留按台数、按速率或两者同时锁定的意图。
type recipePin struct {
	Recipe  int    `json:"i"`
	Item    int    `json:"p"`
	Rate    string `json:"r,omitempty"`
	Count   string `json:"c,omitempty"`
	Deliver *bool  `json:"d,omitempty"`
}

// rateText 提取已通过求解器一致性校验的输入，兼容仅提供浮点的旧调用者。
func rateText(value *quant.ExactNumber, text string, number float64) (string, error) {
	if value != nil {
		r, err := quant.ParseExactNumber(value)
		if err != nil {
			return "", err
		}
		return r.RatString(), nil
	}
	r, err := exact.ParseOptionalText(text, number)
	if err != nil {
		return "", err
	}
	return r.RatString(), nil
}

// restoreRate 从受限分数解析兼容浮点，超过短文本输入上限时同时返回 Exact 供求解与再次分享。
func restoreRate(text string) (string, float64, *quant.ExactNumber, error) {
	r, err := exact.ParseRatWithMaxLen(text, 2*exact.MaxStoredDigits+2)
	if err != nil {
		return "", 0, nil, formatError("方案含无效的精确速率")
	}
	obj, f, err := quant.ToExactNumberChecked(r)
	if err != nil {
		return "", 0, nil, err
	}
	canonical := r.RatString()
	if len(canonical) <= exact.MaxTextLength {
		obj = nil
	}
	return canonical, f, obj, nil
}

// packDrivers 保留各类驱动的顺序和可选布尔状态，不把求解产生的目标写入方案。
func (p *payload) packDrivers(req quant.Request) error {
	for _, v := range req.Targets {
		rate, err := rateText(v.Exact, v.RateExact, v.RatePerMinute)
		if err != nil {
			return err
		}
		p.Targets = append(p.Targets, itemDriver{Item: v.ItemID, Rate: rate})
	}
	for _, v := range req.FixedSupplies {
		rate, err := rateText(v.Exact, v.RateExact, v.RatePerMinute)
		if err != nil {
			return err
		}
		mode := strings.ToLower(strings.TrimSpace(v.Mode))
		if mode == "exact" {
			mode = ""
		}
		p.Supplies = append(p.Supplies, itemDriver{Item: v.ItemID, Rate: rate, Mode: mode})
	}
	for _, v := range req.PinnedRecipes {
		pin := recipePin{Recipe: v.RecipeID, Item: v.MainItemID, Deliver: v.DeliverProduct}
		var err error
		if v.Exact != nil || strings.TrimSpace(v.RateExact) != "" || v.RatePerMinute != 0 {
			pin.Rate, err = rateText(v.Exact, v.RateExact, v.RatePerMinute)
			if err != nil {
				return err
			}
		}
		if v.MachineCount != 0 || strings.TrimSpace(v.MachineCountExact) != "" {
			pin.Count, err = rateText(nil, v.MachineCountExact, v.MachineCount)
			if err != nil {
				return err
			}
		}
		p.Pins = append(p.Pins, pin)
	}
	for _, ext := range req.Extensions {
		ext.Role = strings.ToLower(strings.TrimSpace(ext.Role))
		if ext.Role == "forward" {
			ext.Role = ""
		}
		p.Extensions = append(p.Extensions, ext)
	}
	return nil
}

// restoreDrivers 在调用求解器前恢复速率的无损与兼容表示，锁定台数继续服从求解器的整数限制。
func (p payload) restoreDrivers(req *quant.Request) error {
	if len(p.Targets) > 100 || len(p.Supplies) > 100 || len(p.Pins) > 100 || len(p.Extensions) > 100 {
		return formatError("每类量化驱动最多支持 100 项")
	}
	for _, v := range p.Targets {
		if v.Mode != "" {
			return formatError("目标不能指定原输入模式")
		}
		s, f, x, err := restoreRate(v.Rate)
		if err != nil {
			return err
		}
		req.Targets = append(req.Targets, quant.Target{ItemID: v.Item, RateExact: s, RatePerMinute: f, Exact: x})
	}
	for _, v := range p.Supplies {
		s, f, x, err := restoreRate(v.Rate)
		if err != nil {
			return err
		}
		mode := strings.ToLower(strings.TrimSpace(v.Mode))
		if mode == "" {
			mode = "exact"
		}
		req.FixedSupplies = append(req.FixedSupplies, quant.FixedSupply{ItemID: v.Item, RateExact: s, RatePerMinute: f, Exact: x, Mode: mode})
	}
	for _, v := range p.Pins {
		pin := quant.PinnedRecipe{RecipeID: v.Recipe, MainItemID: v.Item, DeliverProduct: v.Deliver}
		if v.Rate != "" {
			var err error
			pin.RateExact, pin.RatePerMinute, pin.Exact, err = restoreRate(v.Rate)
			if err != nil {
				return err
			}
		}
		if v.Count != "" {
			count, err := exact.ParseRat(v.Count)
			if err != nil || !count.IsInt() || count.Sign() <= 0 {
				return formatError("锁定台数必须是正整数")
			}
			pin.MachineCountExact = count.RatString()
			pin.MachineCount, _ = count.Float64()
		}
		req.PinnedRecipes = append(req.PinnedRecipes, pin)
	}
	for _, ext := range p.Extensions {
		ext.Role = strings.ToLower(strings.TrimSpace(ext.Role))
		if ext.Role == "" {
			ext.Role = "forward"
		}
		req.Extensions = append(req.Extensions, ext)
	}
	return nil
}
