package ai

// 文件职责：定义 AI 规划器与大模型之间的结构化契约；使用：提示词约束、响应解析与映射到量化请求。
// 边界：这是建议层契约，最终物料平衡仍由 quant 求解器复核；AI 输出的物品/配方名必须在内置数据集中存在才被采纳。

// PlanRequest 职责：承载用户的自然语言规划诉求；使用：service/ai 入参。
type PlanRequest struct {
	// Description 职责：自然语言描述，如“电磁矩阵 60/min，铁矿铜矿外供”。
	Description string `json:"description"`
	// Targets 职责：可选的显式目标；为空时由 AI 从描述中提取。
	Targets []PlanTarget `json:"targets,omitempty"`
	// ExternalSupplies 职责：声明外部供给物品（原料外供、不本地炼制）。
	ExternalSupplies []PlanSupply `json:"externalSupplies,omitempty"`
	// Note 职责：附加偏好（增产剂、布局密度等），交给模型参考并提取进可选的 settings 字段。
	Note string `json:"note,omitempty"`
}

// PlanTarget 职责：单个目标产物与每分钟产量。
type PlanTarget struct {
	ItemName      string  `json:"itemName"`
	RatePerMinute float64 `json:"ratePerMinute"`
}

// PlanSupply 职责：外部供给物品与每分钟速率。
type PlanSupply struct {
	ItemName      string  `json:"itemName"`
	RatePerMinute float64 `json:"ratePerMinute"`
	// Mode 职责：exact 严格吃满 / cap 限量外供不足由本地补足；缺省 exact。
	Mode string `json:"mode,omitempty"`
}

// PlanSettings 职责：AI 从自然语言提取的可选求解/布局偏好；使用：随 suggestion 回填工作区；
// 边界：所有字段缺省（零值/空串）表示用户未指定，沿用工作区当前值。
type PlanSettings struct {
	// Proliferator 职责：喷涂模式 none 不喷涂 / speed 加速 / extra 额外产出。
	Proliferator string `json:"proliferator,omitempty"`
	// ProliferatorPoints 职责：增产点数 1 / 2 / 4；0 表示未指定（按默认 4 点）。
	ProliferatorPoints int `json:"proliferatorPoints,omitempty"`
	// BeltLv 职责：传送带等级 1..3。
	BeltLv int `json:"beltLv,omitempty"`
	// InserterLv 职责：分拣器等级 1..3。
	InserterLv int `json:"inserterLv,omitempty"`
	// StackLabs 职责：研究站堆叠层数 1..15。
	StackLabs int `json:"stackLabs,omitempty"`
	// Density 职责：布局密度 standard 标准 / dense 密铺。
	Density string `json:"density,omitempty"`
}

// aiPlan 职责：大模型应返回的 JSON 结构；使用：解析响应。
type aiPlan struct {
	Targets   []PlanTarget  `json:"targets"`
	Supplies  []PlanSupply  `json:"supplies,omitempty"`
	Settings  *PlanSettings `json:"settings,omitempty"`
	Rationale string        `json:"rationale,omitempty"`
}

// TokenUsage 职责：单次模型调用的 token 用量；使用：结果面板展示消耗。
type TokenUsage struct {
	PromptTokens     int `json:"promptTokens"`
	CompletionTokens int `json:"completionTokens"`
	TotalTokens      int `json:"totalTokens"`
}

// PlanStep 职责：规划流程的单个步骤记录；使用：前端“步骤对话”展示执行过程。
type PlanStep struct {
	Key       string `json:"key"`
	Title     string `json:"title"`
	Detail    string `json:"detail,omitempty"`
	ElapsedMs int64  `json:"elapsedMs,omitempty"`
}

// PlanResult 职责：返回给前端的规划结果；使用：填入量化工作区。
type PlanResult struct {
	// Request 职责：映射并校验通过后的量化请求；使用：直接调用现有 Solve。
	Request interface{} `json:"request"`
	// Suggestion 职责：结构化回填建议；使用：前端按 itemId 写入目标/外供。
	Suggestion PlanSuggestion `json:"suggestion"`
	// Rationale 职责：AI 给出的简要思路说明；使用：界面展示，不参与求解。
	Rationale string `json:"rationale,omitempty"`
	// MatchedTargets 职责：已识别并命中数据集的目标物品名；使用：回显确认。
	MatchedTargets []string `json:"matchedTargets,omitempty"`
	// Warnings 职责：未命中或被忽略的条目说明；使用：界面提示。
	Warnings []string `json:"warnings,omitempty"`
	// Engine 职责：本次解析使用的引擎：small_model 本地小模型 / local 内置离线规则解析；使用：界面展示来源与用量文案。
	Engine string `json:"engine,omitempty"`
	// Model 职责：实际推理模型名；使用：界面展示来源。
	Model string `json:"model,omitempty"`
	// ElapsedMs 职责：从发起请求到完成映射的总耗时（毫秒）；使用：界面展示用时。
	ElapsedMs int64 `json:"elapsedMs"`
	// ModelElapsedMs 职责：模型调用耗时（毫秒）；使用：步骤展示。
	ModelElapsedMs int64 `json:"modelElapsedMs,omitempty"`
	// MapElapsedMs 职责：名称检索与映射耗时（毫秒）；使用：步骤展示。
	MapElapsedMs int64 `json:"mapElapsedMs,omitempty"`
	// Usage 职责：模型调用的 token 用量（本地小模型为估算值）；使用：界面展示消耗。
	Usage *TokenUsage `json:"usage,omitempty"`
	// Steps 职责：模型阶段步骤记录；使用：前端拼接本地求解/生成步骤形成完整“步骤对话”。
	Steps []PlanStep `json:"steps,omitempty"`
}

// PlanSuggestion 职责：前端可直接回填的目标与外供条目。
type PlanSuggestion struct {
	Targets  []SuggestionTarget `json:"targets"`
	Supplies []SuggestionSupply `json:"supplies"`
	Settings *PlanSettings      `json:"settings,omitempty"`
	// DeliverItemIDs 职责：本地预检发现的持续过剩副产物，自动设为交付目标避免阻塞；使用：applyAiPlan 写入 deliverItemIds。
	DeliverItemIDs []int `json:"deliverItemIds,omitempty"`
	// ExternalNames 职责：未写数量的外供物品名（按不限量外部供给处理）；使用：applyAiPlan 写入 mineralized（原矿化外供）。
	ExternalNames []string `json:"externalNames,omitempty"`
}

// SuggestionTarget 职责：单个回填目标。
type SuggestionTarget struct {
	ItemID        int     `json:"itemId"`
	Name          string  `json:"name"`
	RatePerMinute float64 `json:"ratePerMinute"`
	RateExact     string  `json:"rateExact,omitempty"`
}

// SuggestionSupply 职责：单个回填外供。
type SuggestionSupply struct {
	ItemID        int     `json:"itemId"`
	Name          string  `json:"name"`
	RatePerMinute float64 `json:"ratePerMinute"`
	RateExact     string  `json:"rateExact,omitempty"`
	Mode          string  `json:"mode"`
}
