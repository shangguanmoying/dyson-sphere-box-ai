package ai

// 文件职责：不调用外部大模型的本地中文需求解析；使用：未配置 AI 密钥或模型调用失败时的离线兜底（即开即用、不消耗 token）。
// 边界：只用内置数据集与本地规则（物品名/别名扫描 + 产量/外供/偏好关键词），不编造物品；配方链与台数仍由 quant 求解器推导。
// 支持示例：电磁矩阵 60/分钟，铁矿和铜矿外供；每分钟生产 60 个能量矩阵，高能石墨和氢外供，三级加速，极速传送带，密铺。

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"DysonSphereBox/helper/quant"
)

// localKeyword 职责：本地扫描用的关键词及对应规范物品名；使用：scanLocalMentions。
type localKeyword struct {
	text string
	name string
}

var (
	localKeywordOnce sync.Once
	localKeywordList []localKeyword
	localNumberRe    = regexp.MustCompile(`\d+(?:\.\d+)?`)
)

// localKeywords 职责：构建按长度降序排列的关键词表（图鉴规范名 + 同义词别名）；使用：本地扫描。
func localKeywords() []localKeyword {
	localKeywordOnce.Do(func() {
		dataset, err := quant.LoadVanillaDataset("Vanilla")
		if err != nil {
			return
		}
		table := map[string]string{}
		for _, item := range dataset.Items {
			key := normalize(item.Name)
			if key != "" {
				table[key] = item.Name
			}
		}
		for alias, canonical := range aliasMap {
			if _, ok := dataset.ByName[canonical]; ok {
				if _, exists := table[alias]; !exists {
					table[alias] = canonical
				}
			}
		}
		list := make([]localKeyword, 0, len(table))
		for text, name := range table {
			list = append(list, localKeyword{text: text, name: name})
		}
		sort.Slice(list, func(i, j int) bool {
			li, lj := utf8.RuneCountInString(list[i].text), utf8.RuneCountInString(list[j].text)
			if li != lj {
				return li > lj
			}
			return list[i].text < list[j].text
		})
		localKeywordList = list
	})
	return localKeywordList
}

// localMention 职责：文本中命中物品名的区间；使用：角色/产量归属。
type localMention struct {
	start int
	end   int
	name  string
}

// scanLocalMentions 职责：从左到右最长匹配扫描物品名（含别名）；使用：本地解析。
func scanLocalMentions(lower string) []localMention {
	keywords := localKeywords()
	mentions := []localMention{}
	for i := 0; i < len(lower); {
		matched := false
		for _, kw := range keywords {
			if strings.HasPrefix(lower[i:], kw.text) {
				mentions = append(mentions, localMention{start: i, end: i + len(kw.text), name: kw.name})
				i += len(kw.text)
				matched = true
				break
			}
		}
		if !matched {
			_, size := utf8.DecodeRuneInString(lower[i:])
			if size <= 0 {
				size = 1
			}
			i += size
		}
	}
	return mentions
}

// splitLocalClauses 职责：按中英文标点/换行切分子句；使用：角色与产量就近归属。
func splitLocalClauses(text string) [][2]int {
	clauses := [][2]int{}
	start := 0
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if strings.ContainsRune("，,。.；;！!？?\n", r) {
			if i > start {
				clauses = append(clauses, [2]int{start, i})
			}
			start = i + size
		}
		i += size
	}
	if start < len(text) {
		clauses = append(clauses, [2]int{start, len(text)})
	}
	return clauses
}

var (
	localSupplyKeywords = []string{
		"外供", "外购", "外买", "外采", "外部供", "外部提供", "外部给", "外部输入", "外部供给", "外部供应",
		"供给", "供应", "提供", "送过来", "送来", "输入", "靠外", "吃外", "直接给", "从外面", "外接",
		"不用生产", "不需要生产", "不生产", "采购", "由外部", "外调", "买", "按需供给",
	}
	localSupplyBeforeKeywords = append([]string{"用", "拿", "吃"}, localSupplyKeywords...)
	localTargetKeywords       = []string{
		"生产", "产出", "制造", "目标", "造", "做", "产线", "搓", "合成", "想要", "需要", "制作", "加工", "要",
	}
)

func containsAny(text string, keywords ...string) bool {
	for _, kw := range keywords {
		if kw != "" && strings.Contains(text, kw) {
			return true
		}
	}
	return false
}

// isLocalConnector 职责：判断两个物品名之间的间隔是否仅为并列连接词（和/与/、等）；使用：合并同一组外供或目标。
func isLocalConnector(gap string) bool {
	g := strings.TrimSpace(gap)
	if g == "" {
		return true
	}
	for _, c := range []string{"、", "和", "与", "跟", "及", "还有", "以及", "加", "+", "/"} {
		g = strings.ReplaceAll(g, c, "")
	}
	return strings.TrimSpace(g) == ""
}

// localIntervalDistance 职责：两个字节区间的最近距离；使用：数字/物品就近归属。
func localIntervalDistance(aStart, aEnd, bStart, bEnd int) int {
	if aEnd <= bStart {
		return bStart - aEnd
	}
	if bEnd <= aStart {
		return aStart - bEnd
	}
	return 0
}

// isLocalLogisticsItem 职责：判断物品名是否属于传送带/分拣器（常作为偏好词出现）；使用：过滤偏好语境里的误识别。
func isLocalLogisticsItem(name string) bool {
	return strings.Contains(name, "传送带") || strings.Contains(name, "分拣器")
}

// clauseHasLocalRate 职责：判断子句里是否存在像产量的数字（排除 级/点/层/台/条/倍/组/% 后缀）；使用：区分“极速传送带 60/min”与纯偏好词。
func clauseHasLocalRate(lower string, clauseStart, clauseEnd int) bool {
	for _, loc := range localNumberRe.FindAllStringIndex(lower[clauseStart:clauseEnd], -1) {
		_, numEnd := clauseStart+loc[0], clauseStart+loc[1]
		suffix := lower[numEnd:min(clauseEnd, numEnd+6)]
		if suffix != "" && strings.ContainsRune("级点层台条倍组%", rune(suffix[0])) {
			continue
		}
		return true
	}
	return false
}

var (
	localBeltPatterns = []struct {
		re *regexp.Regexp
		lv int
	}{
		{regexp.MustCompile(`(?:极速|三级|3级)[^，。；,;]{0,4}传送带|传送带[^，。；,;]{0,6}?(?:极速|三级|3级)`), 3},
		{regexp.MustCompile(`(?:高速|二级|2级)[^，。；,;]{0,4}传送带|传送带[^，。；,;]{0,6}?(?:高速|二级|2级)`), 2},
		{regexp.MustCompile(`(?:普通|一级|1级)[^，。；,;]{0,4}传送带|传送带[^，。；,;]{0,6}?(?:普通|一级|1级)`), 1},
	}
	localInserterPatterns = []struct {
		re *regexp.Regexp
		lv int
	}{
		{regexp.MustCompile(`(?:极速|三级|3级)[^，。；,;]{0,4}分拣器|分拣器[^，。；,;]{0,6}?(?:极速|三级|3级)`), 3},
		{regexp.MustCompile(`(?:高速|二级|2级)[^，。；,;]{0,4}分拣器|分拣器[^，。；,;]{0,6}?(?:高速|二级|2级)`), 2},
		{regexp.MustCompile(`(?:普通|一级|1级)[^，。；,;]{0,4}分拣器|分拣器[^，。；,;]{0,6}?(?:普通|一级|1级)`), 1},
	}
	localPointsPatterns = []struct {
		re     *regexp.Regexp
		points int
	}{
		{regexp.MustCompile(`mk\.?\s*iii|mk\s*3`), 4},
		{regexp.MustCompile(`(?:三|3)\s*级\s*(?:增产剂|增产|加速|喷涂)`), 4},
		{regexp.MustCompile(`(?:四|4)\s*点`), 4},
		{regexp.MustCompile(`mk\.?\s*ii|mk\s*2`), 2},
		{regexp.MustCompile(`(?:二|2)\s*级\s*(?:增产剂|增产|加速|喷涂)`), 2},
		{regexp.MustCompile(`(?:二|2)\s*点`), 2},
		{regexp.MustCompile(`mk\.?\s*i\b|mk\s*1\b`), 1},
		{regexp.MustCompile(`(?:一|1)\s*级\s*(?:增产剂|增产|加速|喷涂)`), 1},
		{regexp.MustCompile(`(?:一|1)\s*点`), 1},
	}
	localStackRegexes = []*regexp.Regexp{
		regexp.MustCompile(`(?:堆叠|叠加|叠)[^0-9]{0,6}(\d{1,2})`),
		regexp.MustCompile(`(\d{1,2})\s*层\s*(?:堆叠|叠加)`),
		regexp.MustCompile(`研究站[^，。；,;]{0,4}(\d{1,2})\s*层`),
	}
)

// parseLocalSettings 职责：从中文描述里识别喷涂/传送带/分拣器/堆叠/密度等偏好；使用：本地解析组装 PlanSettings。
func parseLocalSettings(text string) *PlanSettings {
	low := strings.ToLower(text)
	s := &PlanSettings{}

	// 喷涂模式：明确说不用喷涂优先；其次区分额外产出与加速。
	switch {
	case containsAny(low, "不喷涂", "不用喷涂", "不喷", "别喷", "无喷涂", "免喷涂", "不需要喷涂", "不涂", "不使用增产", "不用增产", "不加增产", "不放增产", "不使用喷涂"):
		s.Proliferator = "none"
	case containsAny(low, "额外产出", "多产出", "额外生产", "增产模式", "多生产"):
		s.Proliferator = "extra"
	case containsAny(low, "加速"):
		s.Proliferator = "speed"
	case containsAny(low, "增产", "喷涂"):
		s.Proliferator = "extra"
	}
	if s.Proliferator != "" && s.Proliferator != "none" {
		for _, pattern := range localPointsPatterns {
			if pattern.re.MatchString(low) {
				s.ProliferatorPoints = pattern.points
				break
			}
		}
	}
	for _, pattern := range localBeltPatterns {
		if pattern.re.MatchString(low) {
			s.BeltLv = pattern.lv
			break
		}
	}
	for _, pattern := range localInserterPatterns {
		if pattern.re.MatchString(low) {
			s.InserterLv = pattern.lv
			break
		}
	}
	switch {
	case containsAny(low, "密铺", "密布", "密集", "紧凑", "超密度", "高密度", "dense"):
		s.Density = "dense"
	case containsAny(low, "标准布局", "常规布局", "普通布局", "标准模式", "宽松布局"):
		s.Density = "standard"
	}
	for _, re := range localStackRegexes {
		if m := re.FindStringSubmatch(low); len(m) == 2 {
			if v, err := strconv.Atoi(m[1]); err == nil && v > 0 {
				s.StackLabs = v
				break
			}
		}
	}
	return s
}

// LocalPlan 职责：不调用外部模型，用本地规则把中文需求解析成与 AI 相同契约的 PlanResult；使用：未配置 AI 或调用失败时兜底。
// 边界：只识别物品名/别名、产量、外供与常见偏好；识别不到目标时给出带示例的明确错误。
func LocalPlan(req PlanRequest) (*PlanResult, error) {
	started := time.Now()
	dataset, err := quant.LoadVanillaDataset("Vanilla")
	if err != nil {
		return nil, fmt.Errorf("加载内置数据集: %w", err)
	}
	text := strings.TrimSpace(req.Description)
	if text == "" {
		if len(req.Targets) == 0 && len(req.ExternalSupplies) == 0 {
			return nil, fmt.Errorf("请描述想要生产的产物和产量，例如：电磁矩阵 60/分钟，铁矿和铜矿外供")
		}
		payload, _ := json.Marshal(aiPlan{Targets: req.Targets, Supplies: req.ExternalSupplies})
		result, mapErr := ParseAndMap(string(payload), req)
		if mapErr != nil {
			return nil, mapErr
		}
		result.Engine = "local"
		result.Model = "内置离线规则解析"
		result.ElapsedMs = time.Since(started).Milliseconds()
		return result, nil
	}

	lower := strings.ToLower(text)
	mentions := scanLocalMentions(lower)
	if len(mentions) == 0 {
		return nil, fmt.Errorf("没有识别到物品名：请用图鉴里的物品名描述，例如「电磁矩阵 60/分钟，铁矿和铜矿外供」")
	}

	type localGroup struct {
		mentions []int
		start    int
		end      int
	}
	type localDecision struct {
		role    string
		rate    float64
		hasRate bool
	}
	decisions := make([]localDecision, len(mentions))

	for _, clause := range splitLocalClauses(lower) {
		clauseStart, clauseEnd := clause[0], clause[1]
		indexes := []int{}
		clauseText := lower[clauseStart:clauseEnd]
		clauseRate := clauseHasLocalRate(lower, clauseStart, clauseEnd)
		for i, mention := range mentions {
			if mention.start < clauseStart || mention.end > clauseEnd {
				continue
			}
			// 传送带/分拣器常作为偏好词出现（如“用极速传送带和极速分拣器”）：子句里没有任何产量/目标/外供语境时忽略，避免误当物品。
			if isLocalLogisticsItem(mention.name) && !clauseRate && !containsAny(clauseText, localSupplyKeywords...) && !containsAny(clauseText, localTargetKeywords...) {
				decisions[i].role = "ignored"
				continue
			}
			indexes = append(indexes, i)
		}
		if len(indexes) == 0 {
			continue
		}

		groups := []localGroup{}
		for _, mi := range indexes {
			mention := mentions[mi]
			if n := len(groups); n > 0 {
				last := &groups[n-1]
				if isLocalConnector(lower[last.end:mention.start]) {
					last.mentions = append(last.mentions, mi)
					last.end = mention.end
					continue
				}
			}
			groups = append(groups, localGroup{mentions: []int{mi}, start: mention.start, end: mention.end})
		}

		// 子句内的数字：排除“级/点/层/台/条/倍/组/%”等非产量数字后，按最近距离归属到物品。
		for _, loc := range localNumberRe.FindAllStringIndex(lower[clauseStart:clauseEnd], -1) {
			numStart, numEnd := clauseStart+loc[0], clauseStart+loc[1]
			insideMention := false
			for _, mention := range mentions {
				if numStart >= mention.start && numEnd <= mention.end {
					insideMention = true
					break
				}
			}
			if insideMention {
				continue
			}
			suffix := lower[numEnd:min(clauseEnd, numEnd+6)]
			if suffix != "" && strings.ContainsRune("级点层台条倍组%", rune(suffix[0])) {
				continue
			}
			value, convErr := strconv.ParseFloat(lower[numStart:numEnd], 64)
			if convErr != nil || value <= 0 {
				continue
			}
			rate := value
			switch {
			case strings.HasPrefix(suffix, "/h") || strings.HasPrefix(suffix, "每小时") || strings.HasPrefix(suffix, "小时"):
				rate = value / 60
			case strings.HasPrefix(suffix, "/s") || strings.HasPrefix(suffix, "每秒"):
				rate = value * 60
			}
			bestGroup, bestDist := -1, 1<<30
			for gi, g := range groups {
				if d := localIntervalDistance(numStart, numEnd, g.start, g.end); d < bestDist {
					bestDist, bestGroup = d, gi
				}
			}
			if bestGroup < 0 || bestDist > 24 {
				continue
			}
			bestMention, bestMentionDist := -1, 1<<30
			for _, mi := range groups[bestGroup].mentions {
				if d := localIntervalDistance(numStart, numEnd, mentions[mi].start, mentions[mi].end); d < bestMentionDist {
					bestMentionDist, bestMention = d, mi
				}
			}
			if bestMention >= 0 && !decisions[bestMention].hasRate {
				decisions[bestMention].rate = rate
				decisions[bestMention].hasRate = true
			}
		}

		// 角色判定：看物品组前后的邻近片段里是外供关键词还是目标关键词；
		// 子句末尾是“外供”时（如“石墨烯 600/min 和光子合并器 300/min 外供”），前面没有目标语境的同组物品也归为外供。
		clauseTail := lower[groups[len(groups)-1].end:clauseEnd]
		clauseHasSupplyTail := containsAny(clauseTail, localSupplyKeywords...)
		for gi, g := range groups {
			prevEnd := clauseStart
			if gi > 0 {
				prevEnd = groups[gi-1].end
			}
			nextStart := clauseEnd
			if gi+1 < len(groups) {
				nextStart = groups[gi+1].start
			}
			before := lower[prevEnd:g.start]
			after := lower[g.end:nextStart]
			role := "target"
			switch {
			case containsAny(after, localSupplyKeywords...):
				role = "supply"
			case containsAny(after, localTargetKeywords...):
				role = "target"
			case containsAny(before, localSupplyBeforeKeywords...):
				role = "supply"
			case containsAny(before, localTargetKeywords...):
				role = "target"
			case clauseHasSupplyTail:
				role = "supply"
			}
			for _, mi := range g.mentions {
				decisions[mi].role = role
			}
		}
	}

	// 汇总同一物品的多次提及：目标优先于外供，后识别的产量覆盖前值。
	type localAgg struct {
		name    string
		role    string
		rate    float64
		hasRate bool
	}
	aggregated := map[string]*localAgg{}
	order := []string{}
	for i, mention := range mentions {
		decision := decisions[i]
		if decision.role == "ignored" {
			continue
		}
		role := decision.role
		if role == "" {
			role = "target"
		}
		entry, ok := aggregated[mention.name]
		if !ok {
			entry = &localAgg{name: mention.name, role: role}
			aggregated[mention.name] = entry
			order = append(order, mention.name)
		}
		if role == "target" {
			entry.role = "target"
		}
		if decision.hasRate {
			entry.rate = decision.rate
			entry.hasRate = true
		}
	}

	result := &PlanResult{
		Warnings:       []string{},
		Engine:         "local",
		Model:          "内置离线规则解析",
		MatchedTargets: []string{},
		Suggestion: PlanSuggestion{
			Targets:       []SuggestionTarget{},
			Supplies:      []SuggestionSupply{},
			ExternalNames: []string{},
		},
	}
	quantReq := quant.Request{Dataset: "Vanilla", Settings: quant.Settings{}}
	targetNames := []string{}
	supplyNames := []string{}

	for _, name := range order {
		entry := aggregated[name]
		item, found := searchItem(dataset, name)
		if !found {
			result.Warnings = append(result.Warnings, "物品名未命中数据集，已忽略："+name)
			continue
		}
		if entry.role == "supply" && entry.hasRate {
			rateExact := formatRate(entry.rate)
			quantReq.FixedSupplies = append(quantReq.FixedSupplies, quant.FixedSupply{
				ItemID:        item.ID,
				RatePerMinute: entry.rate,
				RateExact:     rateExact,
				Mode:          "cap",
			})
			result.Suggestion.Supplies = append(result.Suggestion.Supplies, SuggestionSupply{
				ItemID:        item.ID,
				Name:          item.Name,
				RatePerMinute: entry.rate,
				RateExact:     rateExact,
				Mode:          "cap",
			})
			supplyNames = append(supplyNames, fmt.Sprintf("%s %.0f/min", item.Name, entry.rate))
			continue
		}
		if entry.role == "supply" {
			// 未写数量的外供：按不限量外部供给处理（原矿化外供）。
			if quantReq.Settings.MineralizeList == nil {
				quantReq.Settings.MineralizeList = map[string]bool{}
			}
			quantReq.Settings.MineralizeList[item.Name] = true
			result.Suggestion.ExternalNames = append(result.Suggestion.ExternalNames, item.Name)
			supplyNames = append(supplyNames, item.Name+"（不限量）")
			continue
		}
		rate := entry.rate
		if !entry.hasRate {
			rate = 60
			result.Warnings = append(result.Warnings, "未写产量，已按 60/分钟 处理："+item.Name)
		}
		rateExact := formatRate(rate)
		quantReq.Targets = append(quantReq.Targets, quant.Target{ItemID: item.ID, RatePerMinute: rate, RateExact: rateExact})
		result.Suggestion.Targets = append(result.Suggestion.Targets, SuggestionTarget{
			ItemID:        item.ID,
			Name:          item.Name,
			RatePerMinute: rate,
			RateExact:     rateExact,
		})
		result.MatchedTargets = append(result.MatchedTargets, item.Name)
		targetNames = append(targetNames, fmt.Sprintf("%s %.0f/min", item.Name, rate))
	}

	if len(quantReq.Targets) == 0 {
		return nil, fmt.Errorf("只识别到外供物品、没有目标产物：请补充要生产什么及产量，例如「电磁矩阵 60/分钟，铁矿和铜矿外供」")
	}

	rawSettings := parseLocalSettings(text)
	sanitized, settingWarnings := sanitizePlanSettings(rawSettings)
	result.Warnings = append(result.Warnings, settingWarnings...)
	preferenceText := "未指定偏好，沿用工作区当前设置"
	if sanitized != nil {
		result.Suggestion.Settings = sanitized
		applyQuantSettings(&quantReq, dataset, sanitized)
		preferenceText = "偏好：" + describeLocalSettings(sanitized)
	}

	result.Request = quantReq

	targetDetail := "目标：" + strings.Join(result.MatchedTargets, "、")
	if len(supplyNames) > 0 {
		targetDetail += "；外供：" + strings.Join(supplyNames, "、")
	} else {
		targetDetail += "；外供：无（由求解器按配方表自动推导上游）"
	}
	if len(result.Warnings) > 0 {
		targetDetail += fmt.Sprintf("；%d 条警告", len(result.Warnings))
	}
	// 步骤记录与模型路径同构，前端可原样拼接工作区步骤。
	result.Steps = []PlanStep{
		{Key: "request", Title: "解析需求", Detail: truncateRunesLocal(text, 80)},
		{Key: "model", Title: "本地规则解析（离线）", Detail: fmt.Sprintf("不调用外部模型、不消耗 token：识别目标 %d 个、外供 %d 个", len(targetNames), len(supplyNames)), ElapsedMs: time.Since(started).Milliseconds()},
		{Key: "match", Title: "物品名匹配与校验", Detail: targetDetail, ElapsedMs: time.Since(started).Milliseconds()},
		{Key: "plan", Title: "生成求解请求", Detail: "配方链、中间产物与台数交由本机求解器自动推导；" + preferenceText},
	}

	rationale := "本地离线解析（不消耗 token）：" + strings.Join(targetNames, "、")
	if len(supplyNames) > 0 {
		rationale += "；外供 " + strings.Join(supplyNames, "、")
	} else {
		rationale += "；未指定外供，交由求解器从原矿自动推导整条上游链"
	}
	rationale += "；" + preferenceText
	result.Rationale = rationale
	result.ElapsedMs = time.Since(started).Milliseconds()
	return result, nil
}

// describeLocalSettings 职责：把规范化偏好转为中文摘要；使用：本地解析思路与步骤文本。
func describeLocalSettings(s *PlanSettings) string {
	parts := []string{}
	switch s.Proliferator {
	case "none":
		parts = append(parts, "不喷涂")
	case "speed":
		points := s.ProliferatorPoints
		if points == 0 {
			points = 4
		}
		parts = append(parts, fmt.Sprintf("加速 %d 点", points))
	case "extra":
		points := s.ProliferatorPoints
		if points == 0 {
			points = 4
		}
		parts = append(parts, fmt.Sprintf("额外产出 %d 点", points))
	}
	if s.BeltLv > 0 {
		parts = append(parts, fmt.Sprintf("传送带 %d 级", s.BeltLv))
	}
	if s.InserterLv > 0 {
		parts = append(parts, fmt.Sprintf("分拣器 %d 级", s.InserterLv))
	}
	if s.StackLabs > 0 {
		parts = append(parts, fmt.Sprintf("研究站堆叠 %d 层", s.StackLabs))
	}
	if s.Density == "dense" {
		parts = append(parts, "密铺布局")
	} else if s.Density == "standard" {
		parts = append(parts, "标准布局")
	}
	if len(parts) == 0 {
		return "无"
	}
	return strings.Join(parts, "、")
}

// truncateRunesLocal 职责：按字符截断长文本；使用：步骤详情。
func truncateRunesLocal(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "…"
}