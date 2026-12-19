package statistics

// 文件职责：定义量化和实体蓝图共用的分析数据契约（兼容浮点投影与金融级无损 Rational 并存）；使用：算法返回值、蓝图统计增强及分析页；边界：静态预测不冒充游戏实测，未知值使用 nil 及覆盖计数。

import "DysonSphereBox/utils/exact"

// Rate 职责：统一物料速率单位；使用：产线与设施输入输出；边界：每分钟件数，不是库存，精确值见 Exact。
type Rate struct {
	// ItemID 职责：关联原型物品编号；使用：分类和展示；边界：主键。
	ItemID int `json:"itemId"`
	// Name 职责：保存原型物品名称；使用：展示；边界：不作为主键。
	Name string `json:"name"`
	// RatePerMinute 职责：记录已计增产的每分钟速率浮点投影；使用：兼容图表与旧调用方；边界：口径由所在列表决定。
	RatePerMinute float64 `json:"ratePerMinute"`
	// Exact 职责：保存无损最简分数与十进制文本；使用：精确核验、蓝图实体汇总与金融精度展示；边界：旧快照可缺省。
	Exact *exact.Rational `json:"exact,omitempty"`
}

// Power 职责：区分基准、满载和预测功耗；使用：单台/产线/分类/全厂汇总；边界：UnknownCount 表示未估算的运行负载，MissingCount 表示原型也未知。
type Power struct {
	// IdleMW 职责：已知设施全待机功率浮点投影；使用：静态比较；边界：不表示运行时最低值。
	IdleMW float64 `json:"idleMw"`
	// IdleMWExact 职责：已知设施全待机功率无损精确值；使用：跨实体零漂移汇总；边界：单位 MW。
	IdleMWExact *exact.Rational `json:"idleMwExact,omitempty"`
	// BaseWorkMW 职责：未喷涂额定功率浮点投影；使用：增产对照；边界：不是无喷涂方案重新求解的全厂功耗。
	BaseWorkMW float64 `json:"baseWorkMw"`
	// BaseWorkMWExact 职责：未喷涂额定功率无损精确值；使用：精确增产对照；边界：单位 MW。
	BaseWorkMWExact *exact.Rational `json:"baseWorkMwExact,omitempty"`
	// ConfiguredWorkMW 职责：配置额定工作功率浮点投影；使用：供电规划；边界：含制造增产倍率，物流充电及科技可能改变运行值。
	ConfiguredWorkMW float64 `json:"configuredWorkMw"`
	// ConfiguredWorkMWExact 职责：配置额定工作功率无损精确值；使用：蓝图单机均摊与零漂移汇总；边界：单位 MW。
	ConfiguredWorkMWExact *exact.Rational `json:"configuredWorkMwExact,omitempty"`
	// KnownExpectedMW 职责：已可估算设备的工作/待机加权值浮点投影；使用：部分覆盖时仍能分析；边界：不可当全厂总量。
	KnownExpectedMW float64 `json:"knownExpectedMw"`
	// KnownExpectedMWExact 职责：已可估算设备的工作/待机加权值无损精确值；使用：零漂移汇总；边界：单位 MW。
	KnownExpectedMWExact *exact.Rational `json:"knownExpectedMwExact,omitempty"`
	// ExpectedMW 职责：全部设备均可估算时提供总预测浮点投影；使用：图表；边界：任何未知负载则 nil。
	ExpectedMW *float64 `json:"expectedMw"`
	// ExpectedMWExact 职责：全部设备均可估算时提供总预测无损精确值；使用：精确核验；边界：存在未知或缺失设备时为 nil。
	ExpectedMWExact *exact.Rational `json:"expectedMwExact,omitempty"`
	// UnknownCount 职责：明确运行负载未知设备台数；使用：分析可信度；边界：不得把未知解释成零。
	UnknownCount int `json:"unknownCount"`
	// MissingCount 职责：明确缺少功耗原型的设备台数；使用：分析可信度；边界：不得把缺失解释成零。
	MissingCount int `json:"missingCount"`
}

// Thermal 职责：记录燃料化学能与发电原型；使用：热值/能量分析；边界：物料热值通量不是烧掉的燃料或建筑散热。
type Thermal struct {
	// InputPotentialMW 职责：每分钟毛物料输入热值换算 MW 浮点投影；使用：产线能量载体分析；边界：不将中间流累加为外部发电。
	InputPotentialMW float64 `json:"inputPotentialMw"`
	// InputPotentialMWExact 职责：输入热值通量无损精确值；使用：蓝图实体均摊与汇总；边界：单位 MW。
	InputPotentialMWExact *exact.Rational `json:"inputPotentialMwExact,omitempty"`
	// OutputPotentialMW 职责：每分钟毛物料输出热值换算 MW 浮点投影；使用：产线能量载体分析；边界：不将中间流累加为外部发电。
	OutputPotentialMW float64 `json:"outputPotentialMw"`
	// OutputPotentialMWExact 职责：输出热值通量无损精确值；使用：蓝图实体均摊与汇总；边界：单位 MW。
	OutputPotentialMWExact *exact.Rational `json:"outputPotentialMwExact,omitempty"`
	// RatedGenerationMW 职责：保存原型额定发电 MW 浮点投影；使用：设施分类；边界：不含天气、燃料喷涂、供给和运行负荷。
	RatedGenerationMW float64 `json:"ratedGenerationMw"`
	// RatedGenerationMWExact 职责：原型额定发电无损精确值；使用：零漂移汇总；边界：单位 MW。
	RatedGenerationMWExact *exact.Rational `json:"ratedGenerationMwExact,omitempty"`
	// RatedFuelUseMW 职责：保存原型额定燃料热消耗 MW 浮点投影；使用：设施分类；边界：不含运行负荷。
	RatedFuelUseMW float64 `json:"ratedFuelUseMw"`
	// RatedFuelUseMWExact 职责：原型额定燃料热消耗无损精确值；使用：零漂移汇总；边界：单位 MW。
	RatedFuelUseMWExact *exact.Rational `json:"ratedFuelUseMwExact,omitempty"`
	// DissipationMW 职责：为散热分析保留明确未知；使用：区别电耗与热量；边界：当前游戏规则没有建筑散热模型，始终 nil。
	DissipationMW *float64 `json:"dissipationMw"`
}

// Line 职责：保存可关联量化产线的能力与负载；使用：产能/热力图；边界：满负荷能力逐线独立，不代表全厂可同时满产。
type Line struct {
	// ProductionIndex 职责：关联原方案产线下标；使用：节点联动；边界：下标只对同一 PlanID 有效。
	ProductionIndex int `json:"productionIndex"`
	// RecipeID 职责：标识产线配方原型；使用：展示与核验；边界：来自量化方案。
	RecipeID int `json:"recipeId"`
	// MachineID 职责：标识制造设备原型；使用：设施绑定校验；边界：来自量化方案。
	MachineID int `json:"machineId"`
	// MachineName 职责：保存制造设备名称；使用：展示；边界：不作主键。
	MachineName string `json:"machineName"`
	// Count 职责：记录向上取整后的整数设备台数；使用：实体绑定核对；边界：正整数。
	Count int `json:"count"`
	// ExactCount 职责：记录精确设备需求台数浮点投影；使用：展示；边界：精确值见 ExactCountExact。
	ExactCount float64 `json:"exactCount"`
	// ExactCountExact 职责：记录精确设备需求台数无损值；使用：精确核验；边界：与 Count 满足 ExactCount <= Count。
	ExactCountExact *exact.Rational `json:"exactCountExact,omitempty"`
	// Utilization 职责：期望产量除以配置产能浮点投影；使用：统一平均负载热力图；边界：不声称单台真实开停状态。
	Utilization float64 `json:"utilization"`
	// UtilizationExact 职责：期望负载率无损分数；使用：蓝图单台功率精确重算；边界：范围 (0, 1]。
	UtilizationExact *exact.Rational `json:"utilizationExact,omitempty"`
	// ProliferatorMode 职责：记录量化喷涂模式；使用：能耗解释；边界：毛流和功率已应用效果，不能再次乘倍率。
	ProliferatorMode int `json:"proliferatorMode"`
	// Points 职责：记录有效增产点数；使用：能耗解释；边界：支持原版 0/1/2/4 点。
	Points int `json:"points"`
	// PowerMultiplier 职责：记录增产功耗倍率浮点投影；使用：能耗解释；边界：精确值见 PowerMultiplierExact。
	PowerMultiplier float64 `json:"powerMultiplier"`
	// PowerMultiplierExact 职责：记录增产功耗倍率无损分数；使用：精确核验；边界：未喷涂为 1/1。
	PowerMultiplierExact *exact.Rational `json:"powerMultiplierExact,omitempty"`
	// Inputs 职责：期望毛输入，包含本地循环和供剂；使用：实际机器输送；边界：不得当作蓝图边界供需。
	Inputs []Rate `json:"inputs"`
	// Outputs 职责：期望毛输出，包含本地循环和副产物；使用：实际机器输送；边界：不得当作蓝图边界供需。
	Outputs []Rate `json:"outputs"`
	// NetInputs 职责：同线相同物料抵消后的期望净输入；使用：跨线收支；边界：不替代毛流。
	NetInputs []Rate `json:"netInputs"`
	// NetOutputs 职责：同线相同物料抵消后的期望净输出；使用：跨线收支；边界：不替代毛流。
	NetOutputs []Rate `json:"netOutputs"`
	// ConfiguredInputs 职责：全线整数设备满载毛输入；使用：容量对照；边界：需供料、电力和出货畅通。
	ConfiguredInputs []Rate `json:"configuredInputs"`
	// ConfiguredOutputs 职责：全线整数设备满载毛输出；使用：容量对照；边界：需供料、电力和出货畅通。
	ConfiguredOutputs []Rate `json:"configuredOutputs"`
	// JointProducts 职责：标识配方联产物品；使用：副产品分析；边界：不等于持续剩余。
	JointProducts []int `json:"jointProducts"`
	// Power 职责：产线级功率；使用：按建筑和配方分组；边界：含工作/待机加权。
	Power Power `json:"power"`
	// Thermal 职责：产线级热值通量；使用：能量结构分析；边界：不包括凭空设定的散热。
	Thermal Thermal `json:"thermal"`
}

// Material 职责：按物品汇总净边界与毛流；使用：输入输出、副产品及能量分析；边界：余量取自守恒方案，不能用缓存抵扣。
type Material struct {
	// ItemID 职责：物品原型编号；使用：主键排序；边界：同 ID 仅一行。
	ItemID int `json:"itemId"`
	// Name 职责：物品名称；使用：展示；边界：不作主键。
	Name string `json:"name"`
	// Imported 职责：每分钟外部净输入浮点投影；使用：守恒及外运；边界：精确值见 ImportedExact。
	Imported float64 `json:"importedPerMinute"`
	// ImportedExact 职责：外部净输入无损精确值；使用：精确守恒核对；边界：非负。
	ImportedExact *exact.Rational `json:"importedPerMinuteExact,omitempty"`
	// Produced 职责：每分钟跨线净产出浮点投影；使用：守恒及外运；边界：精确值见 ProducedExact。
	Produced float64 `json:"producedPerMinute"`
	// ProducedExact 职责：跨线净产出无损精确值；使用：精确守恒核对；边界：非负。
	ProducedExact *exact.Rational `json:"producedPerMinuteExact,omitempty"`
	// Consumed 职责：每分钟跨线净消耗浮点投影；使用：守恒及外运；边界：精确值见 ConsumedExact。
	Consumed float64 `json:"consumedPerMinute"`
	// ConsumedExact 职责：跨线净消耗无损精确值；使用：精确守恒核对；边界：非负。
	ConsumedExact *exact.Rational `json:"consumedPerMinuteExact,omitempty"`
	// Target 职责：每分钟目标交付浮点投影；使用：守恒及外运；边界：精确值见 TargetExact。
	Target float64 `json:"targetPerMinute"`
	// TargetExact 职责：目标交付无损精确值；使用：精确守恒核对；边界：非负。
	TargetExact *exact.Rational `json:"targetPerMinuteExact,omitempty"`
	// Surplus 职责：每分钟持续剩余浮点投影；使用：守恒及外运；边界：精确值见 SurplusExact。
	Surplus float64 `json:"surplusPerMinute"`
	// SurplusExact 职责：持续剩余无损精确值；使用：零容差过剩判定；边界：非负。
	SurplusExact *exact.Rational `json:"surplusPerMinuteExact,omitempty"`
	// GrossInput 职责：每分钟机器毛输入浮点投影；使用：输送成本；边界：精确值见 GrossInputExact。
	GrossInput float64 `json:"grossInputPerMinute"`
	// GrossInputExact 职责：机器毛输入无损精确值；使用：精确核对；边界：非负。
	GrossInputExact *exact.Rational `json:"grossInputPerMinuteExact,omitempty"`
	// GrossOutput 职责：每分钟机器毛输出浮点投影；使用：输送成本；边界：精确值见 GrossOutputExact。
	GrossOutput float64 `json:"grossOutputPerMinute"`
	// GrossOutputExact 职责：机器毛输出无损精确值；使用：精确核对；边界：非负。
	GrossOutputExact *exact.Rational `json:"grossOutputPerMinuteExact,omitempty"`
	// LocalRecycle 职责：同产线回流量浮点投影；使用：循环分析；边界：不把跨线转运当成本地回流。
	LocalRecycle float64 `json:"localRecyclePerMinute"`
	// LocalRecycleExact 职责：同产线回流量无损精确值；使用：精确循环核对；边界：非负。
	LocalRecycleExact *exact.Rational `json:"localRecyclePerMinuteExact,omitempty"`
	// BalanceResidual 职责：进口+生产-消耗-交付-余量残差浮点投影；使用：独立核对；边界：精确方案应恒为 0。
	BalanceResidual float64 `json:"balanceResidualPerMinute"`
	// BalanceResidualExact 职责：供需守恒残差无损精确值；使用：零容差独立核对；边界：精确求解方案恒为 0/1。
	BalanceResidualExact *exact.Rational `json:"balanceResidualPerMinuteExact,omitempty"`
	// JointProduct 职责：标识联产物；使用：阻塞风险提示；边界：不等于持续剩余。
	JointProduct bool `json:"jointProduct"`
	// HasSurplus 职责：标识是否存在严格大于零的持续过剩；使用：阻塞风险提示；边界：取整余量不自动当作期望剩余。
	HasSurplus bool `json:"hasSurplus"`
	// HeatValueMJ 职责：物品未喷涂原型热值浮点投影；使用：能量载体分析；边界：缺少原型则 nil。
	HeatValueMJ *float64 `json:"heatValueMj"`
	// HeatValueMJExact 职责：物品未喷涂原型热值无损精确值；使用：热值通量精确换算；边界：缺少原型则 nil。
	HeatValueMJExact *exact.Rational `json:"heatValueMjExact,omitempty"`
	// ImportPotentialMW 职责：外部净输入热值通量浮点投影；使用：全厂能量边界；边界：不意味着已经燃烧发电。
	ImportPotentialMW float64 `json:"importPotentialMw"`
	// ImportPotentialMWExact 职责：外部净输入热值通量无损精确值；使用：精确能量汇总；边界：单位 MW。
	ImportPotentialMWExact *exact.Rational `json:"importPotentialMwExact,omitempty"`
	// ExportPotentialMW 职责：目标加剩余热值通量浮点投影；使用：全厂能量边界；边界：不意味着已经燃烧发电。
	ExportPotentialMW float64 `json:"exportPotentialMw"`
	// ExportPotentialMWExact 职责：目标加剩余热值通量无损精确值；使用：精确能量汇总；边界：单位 MW。
	ExportPotentialMWExact *exact.Rational `json:"exportPotentialMwExact,omitempty"`
}

// BuildingGroup 职责：按实际建筑原型聚合数量与能量；使用：分类图表；边界：制造物品的目标数不算已建建筑。
type BuildingGroup struct {
	// ItemID 职责：设施原型编号；使用：分组主键；边界：有效物品 ID。
	ItemID int `json:"itemId"`
	// Name 职责：设施名称；使用：展示；边界：不作主键。
	Name string `json:"name"`
	// Category 职责：设施分类键；使用：分类图表；边界：见 Category 函数。
	Category string `json:"category"`
	// Count 职责：实体台数或传送带节数；使用：清单汇总；边界：非负整数。
	Count int `json:"count"`
	// Inputs 职责：本类制造设施的期望毛输入汇总；使用：按建筑分析产能；边界：物流设施没有配方产能。
	Inputs []Rate `json:"inputs"`
	// Outputs 职责：本类制造设施的期望毛输出汇总；使用：按建筑分析产能；边界：物流设施没有配方产能。
	Outputs []Rate `json:"outputs"`
	// ConfiguredInputs 职责：本类制造设施的满载毛输入汇总；使用：按建筑分析产能；边界：物流设施为空。
	ConfiguredInputs []Rate `json:"configuredInputs"`
	// ConfiguredOutputs 职责：本类制造设施的满载毛输出汇总；使用：按建筑分析产能；边界：物流设施为空。
	ConfiguredOutputs []Rate `json:"configuredOutputs"`
	// Power 职责：本类设施功率汇总；使用：能耗分析；边界：工作功率是原型额定值。
	Power Power `json:"power"`
	// Thermal 职责：本类设施热值汇总；使用：能量结构；边界：不含散热。
	Thermal Thermal `json:"thermal"`
	// Utilization 职责：按数量加权的制造平均负载浮点投影；使用：热力图图例；边界：含运行负载未知设备则 nil。
	Utilization *float64 `json:"utilization"`
	// UtilizationExact 职责：按数量加权的制造平均负载无损精确值；使用：精确核验；边界：含运行负载未知设备则 nil。
	UtilizationExact *exact.Rational `json:"utilizationExact,omitempty"`
}

// HeatmapEntry 职责：为带负载意义的实体提供定位和指标；使用：后续热力图；边界：省略无耗电的纯运输带，未建布局时列表为空；坐标属于几何字段保持 float64。
type HeatmapEntry struct {
	// BuildingIndex 职责：关联最终蓝图建筑下标；使用：点击定位；边界：非负整数。
	BuildingIndex int `json:"buildingIndex"`
	// ItemID 职责：标识实体原型；使用：展示；边界：有效物品 ID。
	ItemID int `json:"itemId"`
	// ProductionIndex 职责：关联产线下标；使用：联动；边界：非生产设施为 -1。
	ProductionIndex int `json:"productionIndex"`
	// AreaIndex 职责：蓝图区域编号；使用：局部坐标定位；边界：不同 Area 坐标不能直接相减。
	AreaIndex int `json:"areaIndex"`
	// X 职责：蓝图局部横坐标；使用：交给预览器变换；边界：几何坐标字段。
	X float64 `json:"x"`
	// Y 职责：蓝图局部纵坐标；使用：交给预览器变换；边界：几何坐标字段。
	Y float64 `json:"y"`
	// Z 职责：蓝图局部高度坐标；使用：交给预览器变换；边界：几何坐标字段。
	Z float64 `json:"z"`
	// Utilization 职责：单台预测负载率浮点投影；使用：颜色及提示；边界：nil 为运行状态未知，不是零负荷。
	Utilization *float64 `json:"utilization"`
	// UtilizationExact 职责：单台预测负载率无损精确值；使用：精确核验；边界：未知时 nil。
	UtilizationExact *exact.Rational `json:"utilizationExact,omitempty"`
	// ExpectedMW 职责：单台预测功率浮点投影；使用：颜色及提示；边界：nil 为运行状态未知。
	ExpectedMW *float64 `json:"expectedMw"`
	// ExpectedMWExact 职责：单台预测功率无损精确值；使用：精确核验；边界：未知时 nil。
	ExpectedMWExact *exact.Rational `json:"expectedMwExact,omitempty"`
	// ConfiguredWorkMW 职责：单台额定工作功率浮点投影；使用：提示；边界：单位 MW。
	ConfiguredWorkMW float64 `json:"configuredWorkMw"`
	// ConfiguredWorkMWExact 职责：单台额定工作功率无损精确值；使用：精确核验；边界：单位 MW。
	ConfiguredWorkMWExact *exact.Rational `json:"configuredWorkMwExact,omitempty"`
	// Thermal 职责：按设备均摊的物料能量和原型能力；使用：热值视图；边界：不是温度。
	Thermal Thermal `json:"thermal"`
}

// Space 职责：保存最终布局的几何空间与带长指标；使用：占地和带长展示；边界：纯几何量保持 float64，量化阶段返回 nil，格网面积不冒充平方米。
type Space struct {
	// BuildingFootprintAreaGrid2 职责：固定设施投影格网并集；使用：建筑总占地；边界：排除传送带和分拣器，叠层不重复计，保守近似而非真实地表面积。
	BuildingFootprintAreaGrid2 float64 `json:"buildingFootprintAreaGrid2"`
	// EnvelopeAreaGrid2 职责：全部建筑与路线的包络格网面积；使用：紧凑度比较；边界：几何近似。
	EnvelopeAreaGrid2 float64 `json:"envelopeAreaGrid2"`
	// OccupiedAreaGrid2 职责：建筑与路线的占地并集格网面积；使用：紧凑度比较；边界：包含架空路线投影。
	OccupiedAreaGrid2 float64 `json:"occupiedAreaGrid2"`
	// Utilization 职责：占地除以包络的几何空间利用率；使用：紧凑度比较；边界：保守轮廓可能略超 1。
	Utilization float64 `json:"utilization"`
	// BeltCount 职责：最终实体传送带节数；使用：建造成本；边界：不按物料路线重复累计。
	BeltCount int `json:"beltCount"`
	// TotalBeltLengthMeters 职责：最终唯一带间连接米制弦长；使用：建造成本；边界：纯几何长度。
	TotalBeltLengthMeters float64 `json:"totalBeltLengthMeters"`
	// AreaCount 职责：最终蓝图区域数量；使用：解释坐标；边界：不代表工厂数量。
	AreaCount int `json:"areaCount"`
}

// Report 职责：统一分析数据接口；使用：Solve 及 Generate 返回；边界：SchemaVersion 变化需调用方迁移，未算字段不伪装成零。
type Report struct {
	// SchemaVersion 职责：标识统计契约版本；使用：接口兼容；边界：当前为 factory-statistics/v1。
	SchemaVersion string `json:"schemaVersion"`
	// Scope 职责：标识量化阶段或实体蓝图阶段范围；使用：前端范围切换；边界：planned-manufacturing 不含运输设施。
	Scope string `json:"scope"`
	// PlanID 职责：追溯量化方案指纹；使用：缓存与对比；边界：非空。
	PlanID string `json:"planId"`
	// DataVersion 职责：追溯数据集摘要；使用：版本对比；边界：不代表运行中游戏版本。
	DataVersion string `json:"dataVersion"`
	// GameVersion 职责：追溯游戏版本；使用：展示；边界：静态目录版本。
	GameVersion string `json:"gameVersion"`
	// FactsVersion 职责：追溯能耗与热值事实目录版本；使用：审计；边界：固定目录键。
	FactsVersion string `json:"factsVersion"`
	// BuildingCount 职责：实体总建筑数（量化期等于制造设备数）；使用：总览；边界：范围由 Scope 决定。
	BuildingCount int `json:"buildingCount"`
	// ProductionMachineCount 职责：制造设备总数；使用：总览；边界：等于各产线 Count 之和。
	ProductionMachineCount int `json:"productionMachineCount"`
	// ProductionLineCount 职责：产线条数；使用：总览；边界：等于 len(Lines)。
	ProductionLineCount int `json:"productionLineCount"`
	// Buildings 职责：按建筑原型汇总明细；使用：分析页分组；边界：按 ItemID 升序。
	Buildings []BuildingGroup `json:"buildings"`
	// Lines 职责：逐条产线明细；使用：分析页负载；边界：保留原产线顺序。
	Lines []Line `json:"lines"`
	// Materials 职责：逐物品收支明细；使用：分析页物料账；边界：按 ItemID 升序。
	Materials []Material `json:"materials"`
	// Power 职责：全厂功率汇总；使用：总览；边界：精确累加，存在未知设备时 ExpectedMW 为 nil。
	Power Power `json:"power"`
	// Thermal 职责：全厂外部物料热值边界与发电/燃料额定汇总；使用：总览；边界：不加总内部中间物料热流。
	Thermal Thermal `json:"thermal"`
	// HasSurplus 职责：标识是否存在严格正值的持续过剩；使用：运行分析；边界：缓存不能消除过剩。
	HasSurplus bool `json:"hasSurplus"`
	// SurplusItemCount 职责：持续过剩物品种数；使用：总览；边界：非负整数。
	SurplusItemCount int `json:"surplusItemCount"`
	// Space 职责：最终实体布局几何空间统计；使用：生成后分析；边界：量化阶段为 nil。
	Space *Space `json:"space"`
	// Heatmap 职责：带负载意义实体的热力图点集；使用：生成后热力图；边界：量化阶段为空切片。
	Heatmap []HeatmapEntry `json:"heatmap"`
	// Notes 职责：明示估算方法和边界；使用：界面解释静态指标；边界：不能把注释当成实测。
	Notes []string `json:"notes"`
}
