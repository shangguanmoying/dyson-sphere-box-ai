package quant

import (
	"DysonSphereBox/helper/factory/statistics"
	"DysonSphereBox/utils/exact"
)

// 文件职责：定义量化请求、金融级精确数值契约、参考设置与求解结果；使用：纯 Go 引擎及 Wails 服务；边界：内部物品保持名称或原型键，不承载持久化，保持与蓝图生成层的兼容字段。

// ExactNumber 职责：以最简分数分子、正分母与规范十进制文本承载无损金融级精确数值；使用：输入解析、求解结果与蓝图诊断精确回显与校验；边界：作为独立具名类型复用 utils/exact.Rational 结构，保持 Wails 绑定继续生成 quant.ExactNumber。
type ExactNumber exact.Rational

// Item 职责：承载原型物品；使用：量化边界；边界：不访问系统资源。
type Item struct {
	// ID 职责：保存物品编号；使用：引擎传递；边界：不隐式改变单位。
	ID int `json:"id"`
	// Name 职责：保存名称键；使用：引擎传递；边界：不隐式改变单位。
	Name string `json:"name"`
	// Type 职责：保存原型类别；使用：引擎传递；边界：不隐式改变单位。
	Type int `json:"type"`
	// GridIndex 职责：保存展示位置；使用：引擎传递；边界：不隐式改变单位。
	GridIndex int `json:"gridIndex"`
	// Speed 职责：保存工作倍率；使用：引擎传递；边界：不隐式改变单位。
	Speed float64 `json:"speed"`
	// Space 职责：保存占地；使用：引擎传递；边界：不隐式改变单位。
	Space float64 `json:"space"`
	// WorkEnergyPerTick 职责：保存每 tick 工作能耗；使用：引擎传递；边界：不隐式改变单位。
	WorkEnergyPerTick float64 `json:"workEnergyPerTick"`
	// IdleEnergyPerTick 职责：保存每 tick 待机能耗；使用：引擎传递；边界：不隐式改变单位。
	IdleEnergyPerTick float64 `json:"idleEnergyPerTick"`
	// ModelIndex 职责：保存模型编号；使用：引擎传递；边界：不隐式改变单位。
	ModelIndex int `json:"modelIndex"`
}

// Recipe 职责：承载原型配方；使用：量化边界；边界：不访问系统资源。
type Recipe struct {
	// ID 职责：保存配方编号；使用：引擎传递；边界：不隐式改变单位。
	ID int `json:"id"`
	// Name 职责：保存配方名；使用：引擎传递；边界：不隐式改变单位。
	Name string `json:"name"`
	// Type 职责：保存机器类型；使用：引擎传递；边界：不隐式改变单位。
	Type int `json:"type"`
	// Factories 职责：保存设施原型序列；使用：引擎传递；边界：不隐式改变单位。
	Factories []int `json:"factories"`
	// Items 职责：保存原料原型序列；使用：引擎传递；边界：不隐式改变单位。
	Items []int `json:"items"`
	// ItemCounts 职责：保存原料数量；使用：引擎传递；边界：不隐式改变单位。
	ItemCounts []float64 `json:"itemCounts"`
	// Results 职责：保存产物序列；使用：引擎传递；边界：不隐式改变单位。
	Results []int `json:"results"`
	// ResultCounts 职责：保存产物数量；使用：引擎传递；边界：不隐式改变单位。
	ResultCounts []float64 `json:"resultCounts"`
	// TimeSpend 职责：保存耗时 tick；使用：引擎传递；边界：不隐式改变单位。
	TimeSpend float64 `json:"timeSpend"`
	// Proliferator 职责：保存可选喷涂模式位域；使用：引擎传递；边界：不隐式改变单位。
	Proliferator int `json:"proliferator"`
}

// DatasetInfo 职责：承载内置数据摘要；使用：量化边界；边界：不访问系统资源。
type DatasetInfo struct {
	// Key 职责：保存数据集键；使用：引擎传递；边界：不隐式改变单位。
	Key string `json:"key"`
	// Name 职责：保存显示名称；使用：引擎传递；边界：不隐式改变单位。
	Name string `json:"name"`
	// GameVersion 职责：保存参考游戏版本；使用：引擎传递；边界：不隐式改变单位。
	GameVersion string `json:"gameVersion"`
	// DataVersion 职责：保存数据摘要；使用：引擎传递；边界：不隐式改变单位。
	DataVersion string `json:"dataVersion"`
	// ItemCount 职责：保存物品数量；使用：引擎传递；边界：不隐式改变单位。
	ItemCount int `json:"itemCount"`
	// RecipeCount 职责：保存配方数量；使用：引擎传递；边界：不隐式改变单位。
	RecipeCount int `json:"recipeCount"`
}

// RecipeScheme 职责：承载每配方人工选择；使用：量化边界；边界：不访问系统资源。
type RecipeScheme struct {
	// Building 职责：保存建筑序号，从零开始；使用：引擎传递；边界：不隐式改变单位。
	Building int `json:"building"`
	// IncreasePoints 职责：保存增产点数 0 到 4；使用：引擎传递；边界：只支持原版的 1/2/4 点档位。
	IncreasePoints int `json:"increasePoints"`
	// ProductionMode 职责：保存参考模式 0 到 4；使用：引擎传递；边界：不隐式改变单位。
	ProductionMode int `json:"productionMode"`
}

// ItemCost 职责：承载额外成本；使用：量化边界；边界：不访问系统资源。
type ItemCost struct {
	// Cost 职责：保存单位成本；使用：引擎传递；边界：不隐式改变单位。
	Cost float64 `json:"cost"`
	// CostExact 职责：保存单位成本的精确十进制/分数文本；使用：避免极端小差成本被浮点吞并；边界：非空时优先于 Cost。
	CostExact string `json:"costExact,omitempty"`
	// Enabled 职责：保存是否启用；使用：引擎传递；边界：不隐式改变单位。
	Enabled bool `json:"enabled"`
	// Cumulative 职责：保存是否累计其它成本；使用：引擎传递；边界：不隐式改变单位。
	Cumulative bool `json:"cumulative"`
	// OverflowCost 职责：保存副产物处理成本；使用：引擎传递；边界：不隐式改变单位。
	OverflowCost float64 `json:"overflowCost"`
	// OverflowCostExact 职责：保存副产物处理成本的精确十进制/分数文本；使用：精确 LP 成本构建；边界：非空时优先于 OverflowCost。
	OverflowCostExact string `json:"overflowCostExact,omitempty"`
}

// CostWeight 职责：承载参考成本权重；使用：量化边界；边界：不访问系统资源。
type CostWeight struct {
	// Space 职责：保存占地权重，缺省为 1；使用：引擎传递；边界：不隐式改变单位。
	Space *float64 `json:"space,omitempty"`
	// SpaceExact 职责：保存占地权重的精确十进制/分数文本；使用：精确成本求解；边界：非空时优先于 Space。
	SpaceExact string `json:"spaceExact,omitempty"`
	// Power 职责：保存电力权重；使用：引擎传递；边界：不隐式改变单位。
	Power float64 `json:"power,omitempty"`
	// PowerExact 职责：保存电力权重的精确十进制/分数文本；使用：精确成本求解；边界：非空时优先于 Power。
	PowerExact string `json:"powerExact,omitempty"`
	// BuildingCost 职责：保存按建筑名称的成本；使用：引擎传递；边界：不隐式改变单位。
	BuildingCost map[string]float64 `json:"buildingCost,omitempty"`
	// BuildingCostExact 职责：保存按建筑名称的精确文本成本；使用：精确成本求解；边界：非空键优先于 BuildingCost。
	BuildingCostExact map[string]string `json:"buildingCostExact,omitempty"`
	// ItemExtraCost 职责：保存按物品名称的额外成本；使用：引擎传递；边界：不隐式改变单位。
	ItemExtraCost map[string]ItemCost `json:"itemExtraCost,omitempty"`
}

// Scheme 职责：承载参考方案；使用：量化边界；边界：不访问系统资源。
type Scheme struct {
	// ItemRecipeChoices 职责：保存物品到可选配方序号，从 1 开始；使用：引擎传递；边界：不隐式改变单位。
	ItemRecipeChoices map[string]int `json:"itemRecipeChoices,omitempty"`
	// SchemeForRecipe 职责：保存按数据集配方序号的配置；使用：引擎传递；边界：不隐式改变单位。
	SchemeForRecipe []RecipeScheme `json:"schemeForRecipe,omitempty"`
	// CostWeight 职责：保存成本权重；使用：引擎传递；边界：不隐式改变单位。
	CostWeight CostWeight `json:"costWeight"`
}

// Target 职责：承载目标产量；使用：量化输入与交付结果；边界：输入侧 RateExact 非空时优先于 RatePerMinute。
type Target struct {
	// ItemID 职责：保存目标物品；使用：引擎传递；边界：不隐式改变单位。
	ItemID int `json:"itemId"`
	// RatePerMinute 职责：保存每分钟目标浮点投影；使用：兼容旧调用与蓝图生成；边界：精确计算以 RateExact 或 Exact 为准。
	RatePerMinute float64 `json:"ratePerMinute"`
	// RateExact 职责：保存每分钟目标的精确十进制或分数文本；使用：无损入参解析与展示；边界：非空时优先于 RatePerMinute。
	RateExact string `json:"rateExact,omitempty"`
	// Exact 职责：保存后端规范化后的无损分数与十进制；使用：精确核验与快照校验；边界：仅由后端结果填充。
	Exact *ExactNumber `json:"exact,omitempty"`
}

// FixedSupply 职责：声明外部原输入的定量供给约束；使用：正向吃满推演或限量配额补产；边界：按 ItemID 绑定，覆盖同物品的无限外供。
type FixedSupply struct {
	// ItemID 职责：标识原输入物品原型；使用：约束绑定；边界：必须存在于当前数据集。
	ItemID int `json:"itemId"`
	// RatePerMinute 职责：声明每分钟供给量浮点值；使用：兼容输入；边界：Mode 为 exact 时必须大于 0，cap 时允许为 0。
	RatePerMinute float64 `json:"ratePerMinute"`
	// RateExact 职责：声明每分钟供给量的精确十进制或分数文本；使用：防止前端浮点丢位；边界：非空时优先于 RatePerMinute。
	RateExact string `json:"rateExact,omitempty"`
	// Exact 职责：声明无损分数与十进制供给量；使用：长分数/极小精确值无损往返；边界：与 RateExact 同时提供时须精确一致。
	Exact *ExactNumber `json:"exact,omitempty"`
	// Mode 职责：区分供给约束模式（"exact" 严格吃满驱动下游 / "cap" 限量外供不足由本地补足）；使用：LP 外供列与边界构建；边界：缺省按 "exact" 处理，未知值拒绝。
	Mode string `json:"mode,omitempty"`
}

// PinnedRecipe 职责：锁定一条具体配方的运行规模（满负荷整数台数或主产物净速率）；使用：台数锚定与中间产线正推；边界：设备与喷涂沿用 SchemeForRecipe，同配方冲突锁定返回不可行。
type PinnedRecipe struct {
	// RecipeID 职责：标识被锁定的原型配方编号；使用：经 RecipeByID 绑定唯一配方变量；边界：必须为受支持制造设施的可制造配方。
	RecipeID int `json:"recipeId"`
	// MainItemID 职责：标识该配方展示与换算的主产物；使用：速率换算与节点展示；边界：必须属于该配方 Results 且单次净产出严格为正。
	MainItemID int `json:"mainItemId"`
	// MachineCount 职责：按正整数满负荷台数锁定运行速率；使用：玩家指定设备台数；边界：大于 0 时必须为正整数且不超过 100 万，与 RatePerMinute 同时提供时须精确一致。
	MachineCount float64 `json:"machineCount,omitempty"`
	// MachineCountExact 职责：按精确整数文本锁定满负荷台数；使用：无损入参；边界：非空时优先于 MachineCount，必须为正整数。
	MachineCountExact string `json:"machineCountExact,omitempty"`
	// RatePerMinute 职责：按主产物每分钟净产出锁定运行速率；使用：部分负载或按产出锚定；边界：有限正数且不超过 10 亿。
	RatePerMinute float64 `json:"ratePerMinute,omitempty"`
	// RateExact 职责：按精确十进制或分数文本锁定主产物每分钟净产出；使用：无损入参；边界：非空时优先于 RatePerMinute。
	RateExact string `json:"rateExact,omitempty"`
	// Exact 职责：按无损分数对象锁定主产物每分钟净产出；使用：长分数/极小精确值无损往返；边界：与 RateExact 同时提供时须精确一致。
	Exact *ExactNumber `json:"exact,omitempty"`
	// DeliverProduct 职责：控制未消费的主产物净余量是否自动转入派生交付目标；使用：缺省（nil）时若主产物非显式目标且无零剩余约束则自动交付，false 则保留为剩余；边界：禁止通过额外进口制造交付。
	DeliverProduct *bool `json:"deliverProduct,omitempty"`
}

// RecipeExtension 职责：在画布或请求中显式启用一条额外配方（向后扩展、副产物消化、油氢闭环或同物品多配方）；使用：打破一物一配方并驱动下游；边界：同配方 ID 去重执行一次，不修改原数据集。
type RecipeExtension struct {
	// RecipeID 职责：标识额外启用的原型配方编号；使用：建立独立配方执行变量；边界：必须为受支持制造设施的可制造配方。
	RecipeID int `json:"recipeId"`
	// MainItemID 职责：标识该扩展配方的主产物；使用：节点展示与派生交付判定；边界：必须属于该配方 Results 且单次净产出严格为正。
	MainItemID int `json:"mainItemId"`
	// ConsumeItemID 职责：声明本扩展要严格消化的上游或过剩物品（非 0 时约束该物品零剩余）；使用：副产物消化、油氢重整闭环与正向级联；边界：非 0 时该配方对该物品的单次净系数必须严格为负。
	ConsumeItemID int `json:"consumeItemId,omitempty"`
	// Role 职责：标识扩展角色（"forward" 正向接续 / "consume" 副产物消化 / "cycle" 闭环协同）；使用：语义校验与展示；边界：缺省按 "forward"，未知枚举拒绝。
	Role string `json:"role,omitempty"`
	// DeliverProduct 职责：是否将该扩展配方主产物的最终正净余量自动转为交付目标；使用：正向推演与副产物消化产出；边界：不通过额外进口制造交付。
	DeliverProduct bool `json:"deliverProduct,omitempty"`
}

// DerivedTarget 职责：记录由定量原输入、锁定台数或副产物消化自动推算出的交付增量；使用：画布区分原目标锚点与正算产出；边界：与原目标同物品合并进 Result.Targets，不重复计入物料守恒。
type DerivedTarget struct {
	// ItemID 职责：保存派生交付物品编号；使用：与目标节点联动；边界：必须存在于数据集。
	ItemID int `json:"itemId"`
	// Name 职责：保存物品名称；使用：界面展示；边界：不作为实体身份。
	Name string `json:"name"`
	// RatePerMinute 职责：保存派生增量浮点投影；使用：兼容展示；边界：精确值见 Exact。
	RatePerMinute float64 `json:"ratePerMinute"`
	// Exact 职责：保存无损派生交付增量；使用：精确核验与界面精准显示；边界：严格为正。
	Exact *ExactNumber `json:"exact,omitempty"`
}

// NaturalProduction 职责：承载现有固定产线；使用：量化边界；边界：不访问系统资源。
type NaturalProduction struct {
	// TargetItem 职责：保存目标名称；使用：引擎传递；边界：不隐式改变单位。
	TargetItem string `json:"targetItem"`
	// RecipeChoice 职责：保存配方选项，从 1 开始；使用：引擎传递；边界：不隐式改变单位。
	RecipeChoice int `json:"recipeChoice"`
	// Building 职责：保存设施序号；使用：引擎传递；边界：不隐式改变单位。
	Building int `json:"building"`
	// MachineCount 职责：保存已有机器数；使用：引擎传递；边界：不隐式改变单位。
	MachineCount float64 `json:"machineCount"`
	// ProductionMode 职责：保存喷涂模式；使用：引擎传递；边界：不隐式改变单位。
	ProductionMode int `json:"productionMode"`
	// IncreasePoints 职责：保存增产点数；使用：引擎传递；边界：不隐式改变单位。
	IncreasePoints int `json:"increasePoints"`
}

// Settings 职责：承载量化参考设置；使用：量化边界；边界：不访问系统资源。
type Settings struct {
	// MiningSpeedOil 职责：保存油井面板速率；使用：引擎传递；边界：不隐式改变单位。
	MiningSpeedOil float64 `json:"miningSpeedOil,omitempty"`
	// MiningSpeedHydrogen 职责：保存巨星氢速率；使用：引擎传递；边界：不隐式改变单位。
	MiningSpeedHydrogen float64 `json:"miningSpeedHydrogen,omitempty"`
	// MiningSpeedDeuterium 职责：保存重氢速率；使用：引擎传递；边界：不隐式改变单位。
	MiningSpeedDeuterium float64 `json:"miningSpeedDeuterium,omitempty"`
	// MiningSpeedGasHydrate 职责：保存可燃冰速率；使用：引擎传递；边界：不隐式改变单位。
	MiningSpeedGasHydrate float64 `json:"miningSpeedGasHydrate,omitempty"`
	// CoveredVeinsSmall 职责：保存小矿机覆盖；使用：引擎传递；边界：不隐式改变单位。
	CoveredVeinsSmall float64 `json:"coveredVeinsSmall,omitempty"`
	// CoveredVeinsLarge 职责：保存大矿机覆盖；使用：引擎传递；边界：不隐式改变单位。
	CoveredVeinsLarge float64 `json:"coveredVeinsLarge,omitempty"`
	// MiningEfficiencyLarge 职责：保存大矿机速度；使用：引擎传递；边界：不隐式改变单位。
	MiningEfficiencyLarge float64 `json:"miningEfficiencyLarge,omitempty"`
	// MiningSpeedMultiple 职责：保存采矿倍率；使用：引擎传递；边界：不隐式改变单位。
	MiningSpeedMultiple float64 `json:"miningSpeedMultiple,omitempty"`
	// EnemyDropMultiple 职责：保存掉落倍率；使用：引擎传递；边界：不隐式改变单位。
	EnemyDropMultiple float64 `json:"enemyDropMultiple,omitempty"`
	// IcarusManufacturingSpeed 职责：保存机甲制造倍率；使用：引擎传递；边界：不隐式改变单位。
	IcarusManufacturingSpeed float64 `json:"icarusManufacturingSpeed,omitempty"`
	// FractionatingSpeed 职责：保存分馏每秒过带速率；使用：引擎传递；边界：不隐式改变单位。
	FractionatingSpeed float64 `json:"fractionatingSpeed,omitempty"`
	// FixedNum 职责：保存显示小数位，缺省 2；使用：引擎传递；边界：不隐式改变单位。
	FixedNum *int `json:"fixedNum,omitempty"`
	// StackResearchLab 职责：保存研究站堆叠；使用：引擎传递；边界：不隐式改变单位。
	StackResearchLab float64 `json:"stackResearchLab,omitempty"`
	// ProliferateItself 职责：兼容历史自喷请求，缺省 false；使用：true 时提示已忽略节省；边界：一律按未自喷消耗计算。
	ProliferateItself *bool `json:"proliferateItself,omitempty"`
	// AccRate 职责：保存加速修正；使用：原版校验要求缺省 0 或 1；边界：非 1 值将被拒绝以保证能力核验一致。
	AccRate float64 `json:"accRate,omitempty"`
	// IncRate 职责：保存增产修正；使用：原版校验要求缺省 0 或 1；边界：非 1 值将被拒绝以保证能力核验一致。
	IncRate float64 `json:"incRate,omitempty"`
	// MineralizeList 职责：保存原矿化名称集合；使用：引擎传递；边界：不隐式改变单位。
	MineralizeList map[string]bool `json:"mineralizeList,omitempty"`
	// NaturalProductionLine 职责：保存已有产线；使用：旧请求兼容；边界：不可与扩展驱动字段混用。
	NaturalProductionLine []NaturalProduction `json:"naturalProductionLine,omitempty"`
}

// Request 职责：承载量化请求；使用：量化边界；边界：支持纯目标逆推与混合驱动扩展，不访问系统资源。
type Request struct {
	// Targets 职责：保存显式需求目标集合；使用：引擎传递；边界：在无固定供给/锁定产线时至少 1 项，最多 100 项。
	Targets []Target `json:"targets"`
	// Dataset 职责：保存数据集键；使用：引擎传递；边界：仅支持原版数据集。
	Dataset string `json:"dataset"`
	// Scheme 职责：保存人工选择方案；使用：引擎传递；边界：不隐式改变单位。
	Scheme Scheme `json:"scheme"`
	// Settings 职责：保存设置；使用：引擎传递；边界：不隐式改变单位。
	Settings Settings `json:"settings"`
	// FixedSupplies 职责：保存定量原输入供给或限量外供配额；使用：正向吃满推演与配额补产；边界：最多 100 项。
	FixedSupplies []FixedSupply `json:"fixedSupplies,omitempty"`
	// PinnedRecipes 职责：保存锁定台数或主产物净速率的产线锚点；使用：按台数或固定产出正向推演；边界：最多 100 项。
	PinnedRecipes []PinnedRecipe `json:"pinnedRecipes,omitempty"`
	// Extensions 职责：保存显式启用的额外配方（向后扩展、副产物消化、油氢闭环）；使用：打破一物一配方；边界：最多 100 项。
	Extensions []RecipeExtension `json:"extensions,omitempty"`
	// DeliverItemIDs 职责：指定本地物品的余量交付意图；使用：免除其溢出处理成本并在内部消耗和显式需求结算后出货；边界：只能选择已激活配方的正净产物。
	DeliverItemIDs []int `json:"deliverItemIds,omitempty"`
}

// Production 职责：承载量化到生成的产线桥梁；使用：量化边界；边界：兼容既有浮点字段并提供无损精确字段，不访问系统资源。
type Production struct {
	// ProliferatorMode 职责：保存量化喷涂模式 0..4；使用：显示原方案；边界：区别蓝图 acceleratorMode。
	ProliferatorMode int `json:"proliferatorMode"`
	// RecipeID 职责：保存原型配方；使用：引擎传递；边界：同一方案内每条配方至多一行。
	RecipeID int `json:"recipeId"`
	// MachineCount 职责：保存精确向上取整后的整数机器数；使用：引擎传递；边界：由精确有理数分子分母向上取整。
	MachineCount int `json:"machineCount"`
	// ExactMachineCount 职责：保存精确机器数浮点投影；使用：兼容调用方；边界：精确无损值见 ExactMachineCountExact。
	ExactMachineCount float64 `json:"exactMachineCount"`
	// ExactMachineCountExact 职责：保存精确机器数无损分数与十进制；使用：精确核验与展示；边界：与 MachineCount 一致。
	ExactMachineCountExact *ExactNumber `json:"exactMachineCountExact,omitempty"`
	// RoundingMargin 职责：保存取整余量浮点投影；使用：兼容调用方；边界：精确无损值见 RoundingMarginExact。
	RoundingMargin float64 `json:"roundingMargin"`
	// RoundingMarginExact 职责：保存取整余量无损分数与十进制；使用：精确核验；边界：等于 MachineCount - ExactMachineCount。
	RoundingMarginExact *ExactNumber `json:"roundingMarginExact,omitempty"`
	// RunsPerMinuteExact 职责：保存本产线每分钟精确配方执行次数；使用：精确守恒核验与台数换算；边界：严格为正。
	RunsPerMinuteExact *ExactNumber `json:"runsPerMinuteExact,omitempty"`
	// MachineType 职责：保存参考机器枚举；使用：引擎传递；边界：不隐式改变单位。
	MachineType int `json:"machineType"`
	// MachineLv 职责：保存机器等级；使用：引擎传递；边界：不隐式改变单位。
	MachineLv int `json:"machineLv"`
	// BeltLv 职责：保存传送带等级；使用：引擎传递；边界：不隐式改变单位。
	BeltLv int `json:"beltLv"`
	// MachineID 职责：保存设施原型；使用：引擎传递；边界：不隐式改变单位。
	MachineID int `json:"machineId"`
	// OutputCount 职责：保存期望的主产物每分钟净产出浮点投影；使用：需求守恒及蓝图节点计划；边界：精确无损值见 OutputExact。
	OutputCount float64 `json:"outputCount"`
	// OutputExact 职责：保存期望的主产物每分钟净产出无损值；使用：精确核验与界面精准显示；边界：不随机器取整扩大。
	OutputExact *ExactNumber `json:"outputExact,omitempty"`
	// MainItemID 职责：保存主产物原型；使用：引擎传递；边界：必须属于该配方 Results 且净系数为正。
	MainItemID int `json:"mainItemId"`
	// ProductionMode 职责：保存参考喷涂模式；使用：引擎传递；边界：不隐式改变单位。
	ProductionMode int `json:"productionMode"`
	// IncreaseLv 职责：保存喷涂等级；使用：引擎传递；边界：不隐式改变单位。
	IncreaseLv int `json:"increaseLv"`
	// IncreasePoints 职责：保存实际点数；使用：引擎传递；边界：不隐式改变单位。
	IncreasePoints int `json:"increasePoints"`
	// Inputs 职责：保存本产线每分钟净消耗（含增产剂）；使用：节点图入边；边界：同一物品出入相抵后只出现在一侧。
	Inputs []ItemRate `json:"inputs"`
	// Outputs 职责：保存本产线每分钟净产出（主产物与副产物）；使用：节点图出边；边界：主产物等于 OutputCount/OutputExact。
	Outputs []ItemRate `json:"outputs"`
	// PowerMW 职责：保存本产线制造工作功耗 MW 浮点投影；使用：节点功耗显示；边界：精确值见 PowerMWExact。
	PowerMW float64 `json:"powerMw"`
	// PowerMWExact 职责：保存本产线制造工作功耗无损值；使用：精确核验与汇总；边界：合计精确等于 Result.PowerMWExact。
	PowerMWExact *ExactNumber `json:"powerMwExact,omitempty"`
	// Capacity 职责：保存配置下整数机器的满负荷能力；使用：区分期望净流与额定能力；边界：旧快照可缺省，不代表游戏实测或整线供料保证。
	Capacity *ProductionCapacity `json:"capacity,omitempty"`
	// TargetItemIDs 职责：保存本产线服务的目标物品（按目标顺序）；使用：蓝图按目标分区与节点流着色；边界：多于一个即为共用产线，空表示只供副产物剩余。
	TargetItemIDs []int `json:"targetItemIds"`
}

// ProductionCapacity 职责：承载已选设备、配方和喷涂的整数机器满负荷能力；使用：能力展示及物理端口规划；边界：全部由精确有理数引擎计算，不代表游戏实测速率。
type ProductionCapacity struct {
	// Basis 职责：标识能力来自配置计算；使用：前端区分测产与额定值；边界：configured-full-load 不证明蓝图运输或外部供给足额。
	Basis string `json:"basis"`
	// OutputPerMinute 职责：保存全线主产物满负荷净产出浮点投影；使用：与 OutputCount 并列；边界：精确值见 OutputPerMinuteExact。
	OutputPerMinute float64 `json:"outputPerMinute"`
	// OutputPerMinuteExact 职责：保存全线主产物满负荷净产出无损值；使用：精确能力校验；边界：同物品循环原料已抵消。
	OutputPerMinuteExact *ExactNumber `json:"outputPerMinuteExact,omitempty"`
	// OutputPerMachinePerMinute 职责：保存单机主产物满负荷净产出浮点投影；使用：整数设备能力解释；边界：精确值见 OutputPerMachinePerMinuteExact。
	OutputPerMachinePerMinute float64 `json:"outputPerMachinePerMinute"`
	// OutputPerMachinePerMinuteExact 职责：保存单机主产物满负荷净产出无损值；使用：精确台数计算与能力校验；边界：严格按原版精确分数计算。
	OutputPerMachinePerMinuteExact *ExactNumber `json:"outputPerMachinePerMinuteExact,omitempty"`
	// CyclesPerMinute 职责：保存单机每分钟等效配方执行次数浮点投影；使用：解释周期与每次产出；边界：精确值见 CyclesPerMinuteExact。
	CyclesPerMinute float64 `json:"cyclesPerMinute"`
	// CyclesPerMinuteExact 职责：保存单机每分钟精确配方执行次数；使用：精确能力复核；边界：不乘每次产物件数。
	CyclesPerMinuteExact *ExactNumber `json:"cyclesPerMinuteExact,omitempty"`
	// Inputs 职责：保存全线满负荷净消耗；使用：条件供料能力展示；边界：不能替换期望流图的 Inputs。
	Inputs []ItemRate `json:"inputs"`
	// Outputs 职责：保存全线满负荷净产出；使用：主副产物能力展示；边界：不能替换期望流图的 Outputs。
	Outputs []ItemRate `json:"outputs"`
	// GrossInputs 职责：保存全线满负荷毛消耗；使用：包含循环物料及增产剂的设备端口规划；边界：与 GrossOutputs 同物品时必须保留两侧。
	GrossInputs []ItemRate `json:"grossInputs"`
	// GrossOutputs 职责：保存全线满负荷毛产出；使用：包含循环及副产物的设备端口规划；边界：毛产出不全部等于可对外净供给。
	GrossOutputs []ItemRate `json:"grossOutputs"`
	// Utilization 职责：保存期望负荷占整数机器能力的比例浮点投影；使用：解释取整余量；边界：精确值见 UtilizationExact。
	Utilization float64 `json:"utilization"`
	// UtilizationExact 职责：保存期望负荷占比无损分数；使用：精确能力复核；边界：范围 (0, 1]。
	UtilizationExact *ExactNumber `json:"utilizationExact,omitempty"`
	// PowerMW 职责：保存全线整数机器满负荷工作功耗 MW 浮点投影；使用：与期望功耗对照；边界：精确值见 PowerMWExact。
	PowerMW float64 `json:"powerMw"`
	// PowerMWExact 职责：保存全线整数机器满负荷工作功耗无损值；使用：精确核验；边界：不含待机、电网与运输设施。
	PowerMWExact *ExactNumber `json:"powerMwExact,omitempty"`
}

// ItemRate 职责：承载每分钟物品量；使用：量化边界；边界：精确核验与流图优先使用 Exact。
type ItemRate struct {
	// ItemID 职责：保存物品原型；使用：引擎传递；边界：不隐式改变单位。
	ItemID int `json:"itemId"`
	// Name 职责：保存物品名；使用：引擎传递；边界：不隐式改变单位。
	Name string `json:"name"`
	// RatePerMinute 职责：保存每分钟速率浮点投影；使用：兼容调用方与蓝图引擎；边界：精确值见 Exact。
	RatePerMinute float64 `json:"ratePerMinute"`
	// Exact 职责：保存每分钟速率无损分数与十进制；使用：精确守恒核验与金融精度展示；边界：严格为正。
	Exact *ExactNumber `json:"exact,omitempty"`
}

// Result 职责：承载已求解方案；使用：量化边界；边界：所有核心数值由精确有理数求得后再投影兼容浮点字段，不访问系统资源。
type Result struct {
	// Statistics 职责：提供派生分析数据；使用：后续分析页；边界：可重算，旧快照可缺省，不能作为生成权威输入。
	Statistics *statistics.Report `json:"statistics,omitempty"`
	// Targets 职责：保存最终交付目标（原显式目标与派生交付按物品合并）；使用：总线区分净导出与内部流量；边界：不从产线顺序推测。
	Targets []Target `json:"targets"`
	// DerivedTargetItemIDs 职责：标识含正算派生交付的目标物品 ID 集合；使用：画布区分原目标锚点与正算产出；边界：已排序去重，子集于 Targets。
	DerivedTargetItemIDs []int `json:"derivedTargetItemIds"`
	// DeliverItemIDs 职责：回显规范化后的显式交付选择；使用：快照复核与工作区回放；边界：升序去重，零余量的有效选择仍保留。
	DeliverItemIDs []int `json:"deliverItemIds,omitempty"`
	// DerivedTargets 职责：保存每项派生交付的精确增量明细；使用：当同物品兼有显式目标与派生增量时区分两部分来源；边界：不重复入账物料守恒。
	DerivedTargets []DerivedTarget `json:"derivedTargets"`
	// Dataset 职责：保存数据集键；使用：引擎传递；边界：不隐式改变单位。
	Dataset string `json:"dataset"`
	// DataVersion 职责：保存数据指纹；使用：引擎传递；边界：不隐式改变单位。
	DataVersion string `json:"dataVersion"`
	// GameVersion 职责：保存游戏版本；使用：引擎传递；边界：不隐式改变单位。
	GameVersion string `json:"gameVersion"`
	// PlanID 职责：保存精确请求指纹；使用：服务快照缓存与篡改校验；边界：区分投影到同一 float64 的不同精确输入。
	PlanID string `json:"planId"`
	// Productions 职责：保存制造产线；使用：引擎传递；边界：同配方至多一行。
	Productions []Production `json:"productions"`
	// RawInputs 职责：保存原矿或外部输入；使用：引擎传递；边界：只记录实际取用量大于零的条目。
	RawInputs []ItemRate `json:"rawInputs"`
	// ExternalInputItemIDs 职责：标识显式外供而非纯原矿的 RawInputs；使用：流图与边界诊断；边界：去重且每一项均对应正数 RawInputs。
	ExternalInputItemIDs []int `json:"externalInputItemIds"`
	// FlowGraph 职责：保存后端生成的规范供需边和 SCC 顺序；使用：画板展示与蓝图规划共用；边界：生成时必须由可信物料字段重建，不信任请求中任意修改的边。
	FlowGraph *FlowGraph `json:"flowGraph,omitempty"`
	// Leftovers 职责：保存净溢出副产物；使用：引擎传递；边界：不访问系统资源。
	Leftovers []ItemRate `json:"leftovers"`
	// Byproducts 职责：提供联产物料的内部利用、目标交付和持续过剩；使用：运行规划与界面；边界：旧方案可缺省，不能替代规范流图。
	Byproducts []ByproductBalance `json:"byproducts"`
	// PowerMW 职责：保存制造工作能耗 MW 浮点投影；使用：引擎传递；边界：精确值见 PowerMWExact。
	PowerMW float64 `json:"powerMw"`
	// PowerMWExact 职责：保存制造工作能耗无损汇总；使用：精确核验；边界：等于全部 Productions.PowerMWExact 之和。
	PowerMWExact *ExactNumber `json:"powerMwExact,omitempty"`
	// MachineCount 职责：保存制造建筑总数；使用：引擎传递；边界：等于全部 Productions.MachineCount 之和。
	MachineCount int `json:"machineCount"`
	// LPCost 职责：保存 LP 诊断目标浮点投影；使用：引擎传递；边界：精确值见 LPCostExact。
	LPCost float64 `json:"lpCost"`
	// LPCostExact 职责：保存 LP 主目标精确无损值（含固定列常数项）；使用：精确核验；边界：不代表真实游戏功耗。
	LPCostExact *ExactNumber `json:"lpCostExact,omitempty"`
	// KeyItems 职责：保存循环关键物品；使用：引擎传递；边界：不隐式改变单位。
	KeyItems []int `json:"keyItems"`
	// Warnings 职责：保存明确警告（含过剩、自喷忽略与闭环冷启动预填提示）；使用：界面提示；边界：不替代错误处理。
	Warnings []string `json:"warnings"`
	// Amounts 职责：保存按物品汇总的每分钟净执行/外供量，供兼容对拍；使用：引擎传递；边界：多配方合产同一物品时为该物品总净产出。
	Amounts map[string]float64 `json:"amounts"`
}
