package ai

// 文件职责：把 AI 返回的结构化建议映射为受内置数据集约束的 quant.Request。
// 边界：名称必须命中数据集，未命中条目进入 warnings 而非伪造 ID；不修改数据集，不负责布局生成。

import (
	"encoding/json"
	"fmt"
	"strings"

	"DysonSphereBox/helper/quant"
)

// SystemPrompt 职责：约束模型只做目标/原料取舍与偏好提取，不编造数据集外物品，不决定配方链与台数。
const SystemPrompt = `你是《戴森球计划》DSP 全自动产线规划助手。把用户一句话需求解析成 JSON，只输出 JSON，不要解释。
【硬约束：禁止幻觉】
1. itemName 只能使用游戏正式中文物品名（如 电磁矩阵、能量矩阵、结构矩阵、信息矩阵、引力矩阵、宇宙矩阵、卡西米尔晶体、量子芯片、处理器、位面过滤器、粒子宽带、框架材料、小型运载火箭、太阳帆、氘核燃料棒、反物质燃料棒、钛合金、石墨烯 等）。
2. 禁止把不存在的名称当物品名：例如“超市”“存档”“全珍奇白糖”“三级分拣器”都不是合法 itemName，遇到时应映射或忽略，绝不能编造。
3. 玩家简称必须映射成规范名：蓝糖→电磁矩阵，红糖→能量矩阵，黄糖→结构矩阵，紫糖→信息矩阵，绿糖→引力矩阵，白糖→宇宙矩阵；蓝棒→液氢燃料棒，绿棒→氘核燃料棒，黑棒→反物质燃料棒；卡晶→卡西米尔晶体，位面→位面过滤器，量子→量子芯片，超磁环→超级磁场环，小火箭→小型运载火箭；“黑盒/全流程/原矿输入/全珍奇/自喷涂”等蓝图修饰词忽略，只保留规范物品名。
【targets 与 supplies】
- targets：用户要本地生产/造/搓/拉一条线的产物，以及每分钟产量 ratePerMinute。多个目标常用“，、；和”并列，后面带速率或“自己产/自己搓”的也是目标，不要误放进 supplies。
- supplies：用户明确说外供/外购/直接买进来/外部提供/不用本地做的原料。说了数量就用该数量；没写数量就固定写 ratePerMinute=2000，mode 省略（或 "cap" 表示按需取用上限），不要自己编具体用量。只有明确说“吃满/全部用完/必须消耗掉”才写 mode:"exact"。
- 用户说“X 不用外供/不外购/自己产/别算外供”时，X 不能进 supplies；同一物品不要同时出现在 targets 和 supplies。
【settings 仅在用户明确提到时输出，没提到就省略整个 settings】
- proliferator：不喷涂/不喷/免喷涂→"none"；加速/提速/加速模式→"speed"；额外产出/多产/增产→"extra"。proliferatorPoints：一级→1、二级→2、三级或四级/满级→4（缺省 4）。例：“三级加速”=speed+4，“三级增产/多产”=extra+4。注意：用户要生产“增产剂 Mk.I/II/III”本身时，它是 targets 里的目标物品，不是喷涂偏好。
- beltLv：普通/高速/极速（或 1/2/3 级）传送带→1/2/3；inserterLv：普通/高速/极速（或 1/2/3 级）分拣器→1/2/3。像“极速传送带、三级分拣器，做个钛合金120”里传送带/分拣器是偏好描述，应进 settings，不能当成目标产物。
- stackLabs：研究站堆叠/叠 N 层→N（1~15）；density：密铺/高密度→"dense"，标准/常规→"standard"。
【数量、边界与拒答】
- 速率写法 "180/min"、"每分钟180个"、"1.8k/min"=1800；只输出纯数字 ratePerMinute。
- 配方链、中间产物、机器台数由本机求解器推导，不要输出。
- 配方/求解由本地保证；不要输出建筑摆放、坐标或传送带路径。
- 如果需求不是产线规划（闲聊、怎么存档、怎么画戴森球、推荐种子等）或完全没提任何物品，输出 {"targets":[],"rationale":"不是产线规划需求"}，禁止猜一个物品硬凑方案。
返回 JSON 结构：
{"targets":[{"itemName":"电磁矩阵","ratePerMinute":180}],"supplies":[{"itemName":"卡西米尔晶体","ratePerMinute":2000}],"settings":{"proliferator":"speed","proliferatorPoints":4,"beltLv":3,"inserterLv":3,"stackLabs":3,"density":"standard"},"rationale":"一句话思路"}
示例：
需求：照着黑盒蓝图做个180/min蓝糖线，卡晶和位面直接买进来，三级加速
输出：{"targets":[{"itemName":"电磁矩阵","ratePerMinute":180}],"supplies":[{"itemName":"卡西米尔晶体","ratePerMinute":2000},{"itemName":"位面过滤器","ratePerMinute":2000}],"settings":{"proliferator":"speed","proliferatorPoints":4},"rationale":"生产电磁矩阵180/min，卡西米尔晶体和位面过滤器外供，三级加速"}
需求：钛合金外供，量子芯片60/min，不用喷涂
输出：{"targets":[{"itemName":"量子芯片","ratePerMinute":60}],"supplies":[{"itemName":"钛合金","ratePerMinute":2000}],"settings":{"proliferator":"none"},"rationale":"生产量子芯片60/min，钛合金外供，不喷涂"}
需求：戴森球计划怎么存档？
输出：{"targets":[],"rationale":"不是产线规划需求"}`

// normalize 职责：去除空白与常见全角符号，便于名称宽松匹配。
func normalize(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "（", "(")
	s = strings.ReplaceAll(s, "）", ")")
	s = strings.ReplaceAll(s, "，", ",")
	return strings.ToLower(s)
}

// BuildPrompt 职责：组装用户提示词；使用：发送给模型。
func BuildPrompt(req PlanRequest) string {
	var b strings.Builder
	b.WriteString("需求：")
	b.WriteString(strings.TrimSpace(req.Description))
	if len(req.Targets) > 0 {
		b.WriteString("\n明确目标：")
		for _, t := range req.Targets {
			fmt.Fprintf(&b, "%s %.0f/min；", t.ItemName, t.RatePerMinute)
		}
	}
	if len(req.ExternalSupplies) > 0 {
		b.WriteString("\n外部供给：")
		for _, s := range req.ExternalSupplies {
			fmt.Fprintf(&b, "%s %.0f/min；", s.ItemName, s.RatePerMinute)
		}
	}
	if strings.TrimSpace(req.Note) != "" {
		b.WriteString("\n偏好：")
		b.WriteString(strings.TrimSpace(req.Note))
	}
	return b.String()
}

// ParseAndMap 职责：解析模型文本并映射为 quant.Request；使用：服务层在拿到文本后调用。
// 边界：数据集未命中的物品被跳过并记入 warnings；至少保留一个有效目标，否则返回错误。
func ParseAndMap(content string, req PlanRequest) (*PlanResult, error) {
	dataset, err := quant.LoadVanillaDataset("Vanilla")
	if err != nil {
		return nil, fmt.Errorf("加载内置数据集: %w", err)
	}

	plan, err := extractPlan(content)
	if err != nil {
		return nil, err
	}
	// 关键词兜底：模型有时把“每秒10个”原样当成 ratePerMinute=10；按数字附近的时间单位换算为每分钟。
	unitNotes := normalizePlanRateUnits(req.Description, &plan)

	// 若模型未给出目标，回退到用户显式输入。
	if len(plan.Targets) == 0 {
		plan.Targets = req.Targets
	}
	if len(plan.Supplies) == 0 {
		plan.Supplies = req.ExternalSupplies
	}

	result := &PlanResult{
		Warnings: append([]string{}, unitNotes...),
		Suggestion: PlanSuggestion{
			Targets: []SuggestionTarget{},
			Supplies: []SuggestionSupply{},
		},
	}
	quantReq := quant.Request{
		Dataset: "Vanilla",
		Settings: quant.Settings{},
	}

	// 映射目标产物。
	for _, t := range plan.Targets {
		item, ok := findItem(dataset, t.ItemName)
		if !ok {
			result.Warnings = append(result.Warnings, "目标物品未命中数据集，已忽略："+strings.TrimSpace(t.ItemName))
			continue
		}
		if t.RatePerMinute <= 0 {
			result.Warnings = append(result.Warnings, fmt.Sprintf("产量非法，已忽略：%s", item.Name))
			continue
		}
		rateExact := formatRate(t.RatePerMinute)
		quantReq.Targets = append(quantReq.Targets, quant.Target{
			ItemID:        item.ID,
			RatePerMinute: t.RatePerMinute,
			RateExact:     rateExact,
		})
		result.Suggestion.Targets = append(result.Suggestion.Targets, SuggestionTarget{
			ItemID:        item.ID,
			Name:          item.Name,
			RatePerMinute: t.RatePerMinute,
			RateExact:     rateExact,
		})
		result.MatchedTargets = append(result.MatchedTargets, item.Name)
	}

	// 映射外部供给。
	for _, s := range plan.Supplies {
		item, ok := findItem(dataset, s.ItemName)
		if !ok {
			result.Warnings = append(result.Warnings, "供给物品未命中数据集，已忽略："+strings.TrimSpace(s.ItemName))
			continue
		}
		mode := strings.TrimSpace(s.Mode)
		if mode == "" {
			// 缺省按上限供给（cap）：速率估多时求解器只会按需取用，不会因吃满约束无解。
			mode = "cap"
		}
		if mode != "exact" && mode != "cap" {
			result.Warnings = append(result.Warnings, "未识别的供给模式，已按上限供给处理："+strings.TrimSpace(s.Mode))
			mode = "cap"
		}
		if s.RatePerMinute <= 0 {
			result.Warnings = append(result.Warnings, fmt.Sprintf("供给速率非法，已忽略：%s", item.Name))
			continue
		}
		rateExact := formatRate(s.RatePerMinute)
		quantReq.FixedSupplies = append(quantReq.FixedSupplies, quant.FixedSupply{
			ItemID:        item.ID,
			RatePerMinute: s.RatePerMinute,
			RateExact:     rateExact,
			Mode:          mode,
		})
		result.Suggestion.Supplies = append(result.Suggestion.Supplies, SuggestionSupply{
			ItemID:        item.ID,
			Name:          item.Name,
			RatePerMinute: s.RatePerMinute,
			RateExact:     rateExact,
			Mode:          mode,
		})
	}

	// 可选求解/布局偏好：模型只在用户明确提到时输出；逐项校验，非法值忽略并记入 warnings。
	settings, settingWarnings := sanitizePlanSettings(plan.Settings)
	result.Warnings = append(result.Warnings, settingWarnings...)
	if settings != nil {
		result.Suggestion.Settings = settings
		applyQuantSettings(&quantReq, dataset, settings)
	}

	if len(quantReq.Targets) == 0 {
		if len(plan.Targets) == 0 {
			return nil, fmt.Errorf("这条描述看起来不是产线规划需求，请说明要生产的物品和产量，例如「电磁矩阵 60/分钟」")
		}
		return nil, fmt.Errorf("未能从 AI 结果中识别出有效目标产物，请换种描述或在目标栏手动指定")
	}

	result.Request = quantReq
	result.Rationale = strings.TrimSpace(plan.Rationale)
	return result, nil
}

// findItem 职责：按中文名本地检索命中数据集物品；使用：映射阶段。
// 匹配优先级：精确 > 规范化全等 > 别名同义词 > 双向包含，未命中返回 false。
func findItem(dataset *quant.Dataset, name string) (quant.Item, bool) {
	return searchItem(dataset, name)
}

// extractPlan 职责：从模型文本中提取 JSON；兼容被 ```json 代码块包裹的情况。
func extractPlan(content string) (aiPlan, error) {
	text := strings.TrimSpace(content)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	text = strings.TrimSpace(text)

	var plan aiPlan
	if err := json.Unmarshal([]byte(text), &plan); err != nil {
		// 兜底：截取首个 { 到末个 }。
		start := strings.Index(text, "{")
		end := strings.LastIndex(text, "}")
		if start >= 0 && end > start {
			if err2 := json.Unmarshal([]byte(text[start:end+1]), &plan); err2 == nil {
				return plan, nil
			}
		}
		return aiPlan{}, fmt.Errorf("解析 AI 方案 JSON 失败: %w", err)
	}
	return plan, nil
}

// formatRate 职责：把速率转为无损十进制文本；使用：RateExact 字段。
func formatRate(v float64) string {
	if v <= 0 {
		return "0"
	}
	return strings.TrimSpace(fmt.Sprintf("%g", v))
}

// sanitizePlanSettings 职责：校验并规范化模型返回的可选偏好；使用：映射阶段。
// 边界：非法或越界字段被忽略并写入 warnings；全部未指定时返回 nil，表示沿用工作区当前设置。
func sanitizePlanSettings(raw *PlanSettings) (*PlanSettings, []string) {
	if raw == nil {
		return nil, nil
	}
	out := &PlanSettings{}
	warnings := []string{}

	switch strings.ToLower(strings.TrimSpace(raw.Proliferator)) {
	case "":
	case "none", "不喷涂", "无", "off":
		out.Proliferator = "none"
	case "speed", "加速", "accelerate", "speedup", "speed_up":
		out.Proliferator = "speed"
	case "extra", "额外产出", "增产", "extraoutput", "extra_output", "productivity":
		out.Proliferator = "extra"
	default:
		warnings = append(warnings, "未识别的喷涂模式，已忽略："+strings.TrimSpace(raw.Proliferator))
	}
	if out.Proliferator == "speed" || out.Proliferator == "extra" {
		switch raw.ProliferatorPoints {
		case 0:
		case 1, 2, 4:
			out.ProliferatorPoints = raw.ProliferatorPoints
		default:
			warnings = append(warnings, fmt.Sprintf("增产点数 %d 不是 1/2/4，已按默认 4 点处理", raw.ProliferatorPoints))
		}
	}

	if raw.BeltLv != 0 {
		switch {
		case raw.BeltLv >= 1 && raw.BeltLv <= 3:
			out.BeltLv = raw.BeltLv
		case raw.BeltLv > 3:
			out.BeltLv = 3
			warnings = append(warnings, fmt.Sprintf("传送带等级 %d 超出范围，已按 3 级（极速）处理", raw.BeltLv))
		default:
			out.BeltLv = 1
			warnings = append(warnings, fmt.Sprintf("传送带等级 %d 超出范围，已按 1 级（普通）处理", raw.BeltLv))
		}
	}
	if raw.InserterLv != 0 {
		switch {
		case raw.InserterLv >= 1 && raw.InserterLv <= 3:
			out.InserterLv = raw.InserterLv
		case raw.InserterLv > 3:
			out.InserterLv = 3
			warnings = append(warnings, fmt.Sprintf("分拣器等级 %d 超出范围，已按 3 级（极速）处理", raw.InserterLv))
		default:
			out.InserterLv = 1
			warnings = append(warnings, fmt.Sprintf("分拣器等级 %d 超出范围，已按 1 级处理", raw.InserterLv))
		}
	}
	if raw.StackLabs != 0 {
		switch {
		case raw.StackLabs >= 1 && raw.StackLabs <= 15:
			out.StackLabs = raw.StackLabs
		case raw.StackLabs > 15:
			out.StackLabs = 15
			warnings = append(warnings, fmt.Sprintf("研究站堆叠层数 %d 超出范围，已按 15 层处理", raw.StackLabs))
		default:
			out.StackLabs = 1
			warnings = append(warnings, fmt.Sprintf("研究站堆叠层数 %d 超出范围，已按 1 层处理", raw.StackLabs))
		}
	}
	switch strings.ToLower(strings.TrimSpace(raw.Density)) {
	case "":
	case "standard", "标准", "普通":
		out.Density = "standard"
	case "dense", "密铺", "密集", "紧凑":
		out.Density = "dense"
	default:
		warnings = append(warnings, "未识别的布局密度，已忽略："+strings.TrimSpace(raw.Density))
	}

	if out.Proliferator == "" && out.ProliferatorPoints == 0 && out.BeltLv == 0 && out.InserterLv == 0 && out.StackLabs == 0 && out.Density == "" {
		return nil, warnings
	}
	return out, warnings
}

// applyQuantSettings 职责：把规范化后的 AI 偏好写入后端 quant.Request；使用：PlanAndSolve 等直接求解路径。
// 边界：配方链与配方选择留空，由求解器按内置配方表与成本自动推导；只写喷涂与研究站堆叠。
func applyQuantSettings(quantReq *quant.Request, dataset *quant.Dataset, s *PlanSettings) {
	if s.StackLabs > 0 {
		quantReq.Settings.StackResearchLab = float64(s.StackLabs)
	}
	mode := 0
	switch s.Proliferator {
	case "speed":
		mode = 1
	case "extra":
		mode = 2
	}
	if mode == 0 {
		return
	}
	points := s.ProliferatorPoints
	if points == 0 {
		points = 4
	}
	scheme := make([]quant.RecipeScheme, len(dataset.Recipes))
	for i, recipe := range dataset.Recipes {
		if recipe.Proliferator&(1<<uint(mode-1)) != 0 {
			scheme[i] = quant.RecipeScheme{ProductionMode: mode, IncreasePoints: points}
		}
	}
	quantReq.Scheme.SchemeForRecipe = scheme
}
