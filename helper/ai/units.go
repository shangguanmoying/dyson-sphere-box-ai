package ai

// 文件职责：对模型解析出的速率做时间单位关键词兜底换算（每秒/每小时 -> 每分钟）。
// 使用：ParseAndMap 在名称映射前调用；边界：只在描述里的数字与解析速率相等且数字附近出现时间单位时换算，
// 不重复换算模型已经换算过的数值，避免“每秒10个”被模型原样输出成 10/min。

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

var rateNumberRe = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*([kK])?`)

type rateNumberToken struct {
	value float64
	start int // byte offset in description
	end   int
}

// normalizePlanRateUnits 职责：按描述中的“每秒/每小时”关键词把模型速率换算为每分钟；使用：ParseAndMap。
// 返回换算说明，调用方写入 warnings 让用户知道发生了换算。
func normalizePlanRateUnits(description string, plan *aiPlan) []string {
	desc := strings.TrimSpace(description)
	if desc == "" || plan == nil {
		return nil
	}
	tokens := findRateNumberTokens(desc)
	if len(tokens) == 0 {
		return nil
	}
	notes := []string{}
	for i := range plan.Targets {
		factor, raw, ok := rateUnitFactorFor(desc, tokens, plan.Targets[i].RatePerMinute)
		if !ok || factor == 1 {
			continue
		}
		old := plan.Targets[i].RatePerMinute
		plan.Targets[i].RatePerMinute = roundRate(old * factor)
		notes = append(notes, formatUnitConvertNote(plan.Targets[i].ItemName, old, plan.Targets[i].RatePerMinute, factor, raw))
	}
	for i := range plan.Supplies {
		// 未写速率的外供由模型填 2000 cap 哨兵值，不是用户输入的真实速率，不能跟着每秒换算。
		if plan.Supplies[i].RatePerMinute == 2000 && strings.TrimSpace(plan.Supplies[i].Mode) != "exact" {
			continue
		}
		factor, raw, ok := rateUnitFactorFor(desc, tokens, plan.Supplies[i].RatePerMinute)
		if !ok || factor == 1 {
			continue
		}
		old := plan.Supplies[i].RatePerMinute
		plan.Supplies[i].RatePerMinute = roundRate(old * factor)
		notes = append(notes, formatUnitConvertNote(plan.Supplies[i].ItemName, old, plan.Supplies[i].RatePerMinute, factor, raw))
	}
	return notes
}

func formatUnitConvertNote(name string, old, next, factor float64, raw string) string {
	unit := "每秒"
	if factor < 1 {
		unit = "每小时"
	}
	return "已按关键词“" + unit + "”换算产量：" + strings.TrimSpace(name) + " " + formatRate(old) + " → " + formatRate(next) + "/分钟（原文数字 " + raw + "）"
}

// rateUnitFactorFor 职责：找出与速率相等的描述数字，按该数字附近的单位关键词返回换算系数。
func rateUnitFactorFor(desc string, tokens []rateNumberToken, rate float64) (factor float64, raw string, ok bool) {
	if rate <= 0 {
		return 0, "", false
	}
	for _, tok := range tokens {
		if math.Abs(tok.value-rate) > 1e-6*math.Max(1, math.Abs(rate)) {
			continue
		}
		raw = desc[tok.start:tok.end]
		ctx := numberContext(desc, tok.start, tok.end)
		factor = unitFactorInContext(ctx)
		// 处理紧贴数字的英文单位写法：10s / 10m / 10h（但不把 10min 误判成 m）。
		suffix := strings.ToLower(strings.TrimSpace(desc[tok.end:]))
		switch {
		case strings.HasPrefix(suffix, "/s") || strings.HasPrefix(suffix, "s/") || (strings.HasPrefix(suffix, "s") && !strings.HasPrefix(suffix, "s分钟")):
			factor = 60
		case strings.HasPrefix(suffix, "/h") || (strings.HasPrefix(suffix, "h") && !strings.HasPrefix(suffix, "小时")):
			factor = 1.0 / 60.0
		case strings.HasPrefix(suffix, "min") || strings.HasPrefix(suffix, "m/") || strings.HasPrefix(suffix, "/m"):
			factor = 1
		}
		return factor, raw, true
	}
	return 0, "", false
}

// findRateNumberTokens 职责：提取描述中的数字（支持 1.5、1.8k），忽略紧贴字母的数字片段（如 “Mk3” 中的 3）。
func findRateNumberTokens(desc string) []rateNumberToken {
	matches := rateNumberRe.FindAllStringSubmatchIndex(desc, -1)
	out := make([]rateNumberToken, 0, len(matches))
	for _, m := range matches {
		start, end := m[0], m[1]
		numStart, numEnd := m[2], m[3]
		// 跳过“Mk3”“Lv3”“T3”等版本/等级数字，减少误换算。
		if numStart > 0 {
			prev := desc[numStart-1]
			if (prev >= 'a' && prev <= 'z') || (prev >= 'A' && prev <= 'Z') {
				continue
			}
		}
		val, err := strconv.ParseFloat(desc[numStart:numEnd], 64)
		if err != nil {
			continue
		}
		// “1.8k/min” 里的 k 乘 1000；保留原始子串用于说明。
		if m[4] >= 0 {
			val *= 1000
		}
		// 紧跟在数字后的 k 已算进 token；若数字后还有字母则跳过（如 10x、30s 中的单位由上下文识别，s 可保留）。
		afterNum := numEnd
		if m[4] >= 0 {
			afterNum = m[5]
		}
		if afterNum < len(desc) {
			next := desc[afterNum]
			if (next >= 'a' && next <= 'z') || (next >= 'A' && next <= 'Z') {
				// 允许常见时间单位紧贴：10s / 10m / 10h / 10min。
				rest := strings.ToLower(desc[afterNum:])
				if !strings.HasPrefix(rest, "s") && !strings.HasPrefix(rest, "m") && !strings.HasPrefix(rest, "h") {
					continue
				}
			}
		}
		out = append(out, rateNumberToken{value: val, start: start, end: end})
	}
	return out
}

// numberContext 职责：取数字前后各 12 个字符（按 rune）作为单位关键词上下文。
func numberContext(desc string, start, end int) string {
	const radius = 12
	runes := []rune(desc)
	// 把字节偏移换算成 rune 偏移，避免中文被截断。
	startRune, endRune := len([]rune(desc[:start])), len([]rune(desc[:end]))
	left := startRune - radius
	if left < 0 {
		left = 0
	}
	right := endRune + radius
	if right > len(runes) {
		right = len(runes)
	}
	return strings.ToLower(string(runes[left:right]))
}

// unitFactorInContext 职责：按关键词优先级判定换算系数；每分钟返回 1，每秒返回 60，每小时返回 1/60。
func unitFactorInContext(ctx string) float64 {
	// 分钟优先：每秒/每分钟混排时，紧邻的“每分钟”或“/min”更可信。
	if strings.Contains(ctx, "分钟") || strings.Contains(ctx, "每分") || strings.Contains(ctx, "/min") || strings.Contains(ctx, "/分") || strings.Contains(ctx, "min") {
		return 1
	}
	if strings.Contains(ctx, "每小时") || strings.Contains(ctx, "小时") || strings.Contains(ctx, "/h") || strings.Contains(ctx, "时产") || strings.Contains(ctx, "h/") {
		return 1.0 / 60.0
	}
	if strings.Contains(ctx, "每秒") || strings.Contains(ctx, "秒钟") || strings.Contains(ctx, "秒产") || strings.Contains(ctx, "/s") || strings.Contains(ctx, "/秒") || strings.Contains(ctx, "s/") {
		return 60
	}
	// 紧贴数字的 “10秒/10s” 写法：上下文里出现“秒”且无分钟/小时关键词。
	if strings.Contains(ctx, "秒") {
		return 60
	}
	return 1
}

func roundRate(v float64) float64 {
	if v <= 0 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}