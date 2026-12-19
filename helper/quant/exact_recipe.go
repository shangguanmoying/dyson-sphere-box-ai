package quant

// 文件职责：以精确有理数建立单条配方的统一事实模型（毛/净物料向量、单机执行速率、功率、成本与满负荷能力）；使用：Solve、VerifyProductionCapacity、BuildStatistics 共用；边界：零中间浮点运算，不修改只读数据集。

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// NormalizeRecipeScheme 校验一条配方的设施与喷涂选择；分享时也校验未启用的配方，不改变原始覆盖项。
func NormalizeRecipeScheme(r Recipe, rs RecipeScheme) (RecipeScheme, error) {
	if r.Proliferator == 8 && rs.ProductionMode == 0 {
		rs.ProductionMode = 4
	}
	if rs.ProductionMode > 0 && rs.IncreasePoints == 0 {
		rs.IncreasePoints = 4
	}
	if rs.Building < 0 || rs.Building >= len(r.Factories) || rs.ProductionMode < 0 || rs.ProductionMode > 4 || rs.IncreasePoints < 0 || rs.IncreasePoints > 4 {
		return rs, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("配方 %d 的设施或喷涂配置无效", r.ID))
	}
	if rs.ProductionMode > 0 && r.Proliferator&(1<<uint(rs.ProductionMode-1)) == 0 {
		return rs, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("配方 %d 不支持所选增产模式", r.ID))
	}
	return rs, nil
}

// recipeFact 职责：承载一条具体配方在指定设备与喷涂配置下的无损精确事实；使用：配方级 LP 建列、产线构造与能力复核；边界：只在单次求解或复核内使用。
type recipeFact struct {
	// recipeIndex 职责：保存过滤后数据集中的配方索引；使用：SchemeForRecipe 映射与稳定排序；边界：范围 [0, len(d.Recipes))。
	recipeIndex int
	// recipe 职责：保存原型配方副本；使用：读取原料与产物；边界：只读。
	recipe Recipe
	// scheme 职责：保存归一化后的建筑与喷涂选择；使用：产线元数据与喷涂计算；边界：已通过合法性检查。
	scheme RecipeScheme
	// factory 职责：保存所选制造设施原型；使用：速度、占地与功耗；边界：只读副本。
	factory Item
	// machineType 职责：保存蓝图参考设施枚举；使用：Production.MachineType；边界：不支持设施为 -1。
	machineType int
	// machineLv 职责：保存设施等级；使用：Production.MachineLv；边界：不支持设施为 0。
	machineLv int
	// increaseLv 职责：保存增产剂等级 0..3；使用：Production.IncreaseLv；边界：对应 0/1/2/4 点。
	increaseLv int
	// unsupportedFactory 职责：标记该设施不在六类可生成制造设备内；使用：回退外供与告警；边界：true 时不进入本地制造产线。
	unsupportedFactory bool
	// sprayItemID 职责：记录本配方启用增产剂时的供剂物品编号（0 表示未喷涂，1141/1142/1143 对应 1/2/4 点）；使用：区分配方原料槽与喷涂供剂角色；边界：不依赖推算。
	sprayItemID int
	// recipeInputsPerRun 职责：保存单次执行的纯配方原料消耗（不含喷涂供剂），键为物品 ID；使用：分离同物品兼作原料与供剂；边界：全部严格为正。
	recipeInputsPerRun map[int]*big.Rat
	// sprayInputPerRun 职责：保存单次执行的喷涂供剂精确耗量（未喷涂时为 0）；使用：喷涂供剂端口精确核算；边界：非负。
	sprayInputPerRun *big.Rat
	// grossInputs 职责：保存单次执行的毛原料（含供剂消耗），键为物品 ID；使用：毛流能力与冷启动检测；边界：全部严格为正。
	grossInputs map[int]*big.Rat
	// grossOutputs 职责：保存单次执行的毛产物（含额外产出/透镜倍率），键为物品 ID；使用：毛流能力；边界：全部严格为正。
	grossOutputs map[int]*big.Rat
	// net 职责：保存单次执行的净物料向量（grossOutputs - grossInputs），键为物品 ID；使用：LP 守恒矩阵与净流输出；边界：仅保留非零项。
	net map[int]*big.Rat
	// runsPerMachinePerMinute 职责：保存单台设备每分钟精确配方执行次数（ρ_k）；使用：台数与锁定换算；边界：严格为正。
	runsPerMachinePerMinute *big.Rat
	// powerMultiplier 职责：保存增产功耗倍率；使用：工作功耗计算；边界：未喷涂为 1。
	powerMultiplier *big.Rat
	// powerPerMachineMW 职责：保存单台设备满载工作功耗 MW；使用：期望与满负荷功耗；边界：精确等于 WorkEnergyPerTick * 3 / 50000 * powerMultiplier。
	powerPerMachineMW *big.Rat
	// canonicalCostItem 职责：保存联产配方固定的额外成本归属物品名；使用：避免仅切换展示主产物改变最优解；边界：取首个净产出为正的产物。
	canonicalCostItem string
}

// buildRecipeFact 职责：从只读数据集、配方索引、配方配置与归一化设置构建精确配方事实；使用：Solve 构图与 capacity_verify 共用；边界：配置越界或喷涂模式不支持立即报错。
// 逻辑流：1. 校验建筑与喷涂配置 => 2. 用精确有理数构建单次毛输入、供剂与毛输出 => 3. 计算单次净向量 => 4. 直接从 3600/TimeSpend 与设备倍率算精确单机执行速率与功率。
func buildRecipeFact(d *Dataset, recipeIndex int, rawScheme RecipeScheme, s Settings) (*recipeFact, error) {
	if recipeIndex < 0 || recipeIndex >= len(d.Recipes) {
		return nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("配方索引 %d 不存在", recipeIndex))
	}
	r := d.Recipes[recipeIndex]
	rs, err := NormalizeRecipeScheme(r, rawScheme)
	if err != nil {
		return nil, err
	}
	factory, ok := d.ByID[r.Factories[rs.Building]]
	if !ok {
		return nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("配方 %d 引用未知设施 %d", r.ID, r.Factories[rs.Building]))
	}
	typ, lv := MachineKind(factory.ID)
	incLv := 0
	if rs.IncreasePoints > 0 {
		incLv = 1
		if rs.IncreasePoints >= 2 {
			incLv = 2
		}
		if rs.IncreasePoints >= 4 {
			incLv = 3
		}
	}
	fact := &recipeFact{
		recipeIndex:        recipeIndex,
		recipe:             r,
		scheme:             rs,
		factory:            factory,
		machineType:        typ,
		machineLv:          lv,
		increaseLv:         incLv,
		unsupportedFactory: typ < 0 && len(r.Items) > 0,
		recipeInputsPerRun: map[int]*big.Rat{},
		sprayInputPerRun:   ratZero(),
		grossInputs:        map[int]*big.Rat{},
		grossOutputs:       map[int]*big.Rat{},
		net:                map[int]*big.Rat{},
		powerMultiplier:    ratOne(),
	}
	addRat := func(target map[int]*big.Rat, id int, delta *big.Rat) {
		if delta == nil || delta.Sign() == 0 {
			return
		}
		if existing := target[id]; existing != nil {
			target[id] = ratAdd(existing, delta)
		} else {
			target[id] = ratClone(delta)
		}
	}
	totalRawInputs := ratZero()
	for i, id := range r.Items {
		count, err := d.RecipeItemCountRat(r, i)
		if err != nil {
			return nil, err
		}
		addRat(fact.recipeInputsPerRun, id, count)
		addRat(fact.grossInputs, id, count)
		totalRawInputs = ratAdd(totalRawInputs, count)
	}
	produce := ratOne()
	runSpeedMult := ratOne()
	if rs.ProductionMode > 0 && rs.IncreasePoints > 0 {
		sprayID, _, perInputCost, err := exactSprayCost(d, rs.IncreasePoints)
		if err != nil {
			return nil, err
		}
		sprayDose := ratMul(totalRawInputs, perInputCost)
		fact.sprayItemID = sprayID
		fact.sprayInputPerRun = sprayDose
		addRat(fact.grossInputs, sprayID, sprayDose)
		inc, speed, power := exactEffects(rs.IncreasePoints)
		fact.powerMultiplier = power
		switch rs.ProductionMode {
		case 1:
			runSpeedMult = speed
		case 2:
			produce = inc
		case 3:
			produce = speed
		case 4:
			runSpeedMult = big.NewRat(int64(rs.IncreasePoints), 10)
		}
	}
	for i, id := range r.Results {
		count, err := d.RecipeResultCountRat(r, i)
		if err != nil {
			return nil, err
		}
		addRat(fact.grossOutputs, id, ratMul(count, produce))
	}
	// 合并构建精确单次净物料向量（毛产出减毛消耗）。
	itemIDs := map[int]bool{}
	for id := range fact.grossInputs {
		itemIDs[id] = true
	}
	for id := range fact.grossOutputs {
		itemIDs[id] = true
	}
	for id := range itemIDs {
		diff := ratSub(fact.grossOutputs[id], fact.grossInputs[id])
		if diff.Sign() != 0 {
			fact.net[id] = diff
		}
	}
	// 确定规范成本归属主产物：固定取配方 Results 中首个净产出严格为正的产物。
	for _, id := range r.Results {
		if v := fact.net[id]; v != nil && v.Sign() > 0 {
			fact.canonicalCostItem = d.ByID[id].Name
			break
		}
	}
	// 从 3600/TimeSpend 直接构造精确单机每分钟执行速率 ρ_k。
	timeSpend, err := d.RecipeTimeSpendRat(r)
	if err != nil || timeSpend.Sign() <= 0 {
		return nil, qerror("Q_E_DATASET", fmt.Sprintf("配方 %d 耗时无效", r.ID))
	}
	factorySpeed, err := d.ItemSpeedRat(factory.ID)
	if err != nil {
		return nil, err
	}
	if factorySpeed.Sign() <= 0 {
		factorySpeed = ratOne()
	}
	runsPerMin := ratQuo(ratInt(3600), timeSpend)
	runsPerMin = ratMul(runsPerMin, factorySpeed)
	runsPerMin = ratMul(runsPerMin, runSpeedMult)
	runsPerMin, err = applyExactFacilityMultiplier(runsPerMin, factory, fact.canonicalCostItem, s)
	if err != nil {
		return nil, err
	}
	if runsPerMin.Sign() <= 0 {
		return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("配方 %d 单机执行速率无效", r.ID))
	}
	fact.runsPerMachinePerMinute = runsPerMin
	workEnergy, err := d.ItemWorkEnergyRat(factory.ID)
	if err != nil {
		return nil, err
	}
	// 1 MW = 10^6 W，每 tick 消耗按 60 tick/s 折算：WorkEnergyPerTick * 60 / 1_000_000 = WorkEnergyPerTick * 3 / 50000。
	fact.powerPerMachineMW = ratMul(ratMul(workEnergy, big.NewRat(3, 50000)), fact.powerMultiplier)
	return fact, nil
}

// applyExactFacilityMultiplier 职责：按原版采集与特殊设施原型以精确有理数应用倍率；使用：buildRecipeFact；边界：六类制造设施均直接返回原速率。
func applyExactFacilityMultiplier(base *big.Rat, f Item, itemName string, s Settings) (*big.Rat, error) {
	mulFloat := func(v *big.Rat, factor float64) (*big.Rat, error) {
		r, err := ratFromFloat(factor)
		if err != nil {
			return nil, err
		}
		return ratMul(v, r), nil
	}
	var err error
	out := ratClone(base)
	switch f.ID {
	case 2301:
		if out, err = mulFloat(out, s.MiningSpeedMultiple); err != nil {
			return nil, err
		}
		return mulFloat(out, s.CoveredVeinsSmall)
	case 2316:
		if out, err = mulFloat(out, s.MiningSpeedMultiple); err != nil {
			return nil, err
		}
		if out, err = mulFloat(out, s.CoveredVeinsLarge); err != nil {
			return nil, err
		}
		return mulFloat(out, s.MiningEfficiencyLarge)
	case 2307:
		if out, err = mulFloat(out, s.MiningSpeedMultiple); err != nil {
			return nil, err
		}
		return mulFloat(out, s.MiningSpeedOil)
	case 2306:
		return mulFloat(out, s.MiningSpeedMultiple)
	case 2314:
		return mulFloat(out, s.FractionatingSpeed)
	case 1:
		return mulFloat(out, s.EnemyDropMultiple)
	case 0:
		return mulFloat(out, s.IcarusManufacturingSpeed)
	case 2105:
		rate := 1.0
		switch itemName {
		case "氢":
			rate = s.MiningSpeedHydrogen
		case "重氢":
			rate = s.MiningSpeedDeuterium
		case "可燃冰":
			rate = s.MiningSpeedGasHydrate
		}
		if out, err = mulFloat(out, s.MiningSpeedMultiple); err != nil {
			return nil, err
		}
		return mulFloat(out, rate)
	}
	return out, nil
}

// singleMachineNetOutput 职责：返回单台满负荷设备对该配方指定主产物的每分钟精确净产出；使用：产线台数与能力复核；边界：主产物净系数非正时返回错误。
func (f *recipeFact) singleMachineNetOutput(mainItemID int) (*big.Rat, error) {
	netPerRun := f.net[mainItemID]
	if netPerRun == nil || netPerRun.Sign() <= 0 {
		return nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("配方 %d 对物品 %d 无正净产出", f.recipe.ID, mainItemID))
	}
	return ratMul(f.runsPerMachinePerMinute, netPerRun), nil
}

// costPerRun 职责：计算该配方每执行 1 次/min 的精确设施成本（固定联产成本归属，不因展示主产物切换改变最优解）；使用：LP 主目标系数；边界：不含 OverflowCost，后者直接施加在剩余变量上。
func (f *recipeFact) costPerRun(d *Dataset, scheme Scheme, s Settings) (*big.Rat, error) {
	spaceWeight := ratOne()
	if strings.TrimSpace(scheme.CostWeight.SpaceExact) != "" {
		var err error
		if spaceWeight, err = parseExactRat(scheme.CostWeight.SpaceExact); err != nil {
			return nil, err
		}
	} else if scheme.CostWeight.Space != nil {
		var err error
		if spaceWeight, err = ratFromFloat(*scheme.CostWeight.Space); err != nil {
			return nil, err
		}
	}
	powerWeight, err := parseOptionalExactRat(scheme.CostWeight.PowerExact, scheme.CostWeight.Power)
	if err != nil {
		return nil, err
	}
	buildingCost := ratZero()
	if exactText := strings.TrimSpace(scheme.CostWeight.BuildingCostExact[f.factory.Name]); exactText != "" {
		if buildingCost, err = parseExactRat(exactText); err != nil {
			return nil, err
		}
	} else if rawCost, ok := scheme.CostWeight.BuildingCost[f.factory.Name]; ok && rawCost != 0 {
		if buildingCost, err = ratFromFloat(rawCost); err != nil {
			return nil, err
		}
	}
	spaceVal, err := d.ItemSpaceRat(f.factory.ID)
	if err != nil {
		return nil, err
	}
	layer := ratOne()
	if strings.HasSuffix(f.factory.Name, "研究站") {
		if layer, err = ratFromFloat(s.StackResearchLab); err != nil {
			return nil, err
		}
		if layer.Sign() <= 0 {
			layer = ratOne()
		}
	}
	// 每执行 1 次/min 对应的设备权重 = 60 / ρ_k（与旧 cost.go 的每秒单位标度精确一致，且与主产物选择无关）。
	perMachineWeight := ratAdd(ratAdd(ratMul(spaceWeight, ratQuo(spaceVal, layer)), ratMul(powerWeight, f.powerPerMachineMW)), buildingCost)
	facilityPerRun := ratMul(ratQuo(ratInt(60), f.runsPerMachinePerMinute), perMachineWeight)

	// 若针对配方规范归属产物配置了 ItemExtraCost，按该归属产物的单次净产出折算为每执行次成本。
	if f.canonicalCostItem != "" {
		if extra, ok := scheme.CostWeight.ItemExtraCost[f.canonicalCostItem]; ok && extra.Enabled {
			extraUnit, err := parseOptionalExactRat(extra.CostExact, extra.Cost)
			if err != nil {
				return nil, err
			}
			ownerID := d.ByName[f.canonicalCostItem].ID
			extraPerRun := ratMul(extraUnit, f.net[ownerID])
			if !extra.Cumulative {
				return extraPerRun, nil
			}
			return ratAdd(extraPerRun, facilityPerRun), nil
		}
	}
	return facilityPerRun, nil
}

// buildProduction 职责：由精确执行速率 runsPerMin 构造完整的 Production 与 ProductionCapacity（含无损精确字段与兼容浮点投影）；使用：Solve；边界：主产物必须具有严格正净产出。
func (f *recipeFact) buildProduction(d *Dataset, mainItemID int, runsPerMin *big.Rat) (Production, *big.Rat, error) {
	if runsPerMin == nil || runsPerMin.Sign() <= 0 {
		return Production{}, nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("配方 %d 的执行速率必须为正", f.recipe.ID))
	}
	netMain := f.net[mainItemID]
	if netMain == nil || netMain.Sign() <= 0 {
		return Production{}, nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("配方 %d 对物品 %d 无正净产出", f.recipe.ID, mainItemID))
	}
	outputExact := ratMul(runsPerMin, netMain)
	exactMachines := ratQuo(runsPerMin, f.runsPerMachinePerMinute)
	machineCount, err := ceilMachineCount(exactMachines)
	if err != nil {
		return Production{}, nil, err
	}
	roundingMargin := ratSub(ratInt(int64(machineCount)), exactMachines)
	powerExact := ratMul(exactMachines, f.powerPerMachineMW)

	inputs, outputs := f.exactNetFlows(d, runsPerMin)
	capObj, err := f.buildCapacity(d, mainItemID, machineCount, exactMachines)
	if err != nil {
		return Production{}, nil, err
	}
	p := Production{
		ProliferatorMode:       f.scheme.ProductionMode,
		RecipeID:               f.recipe.ID,
		MachineCount:           machineCount,
		ExactMachineCount:      ratFloat64(exactMachines),
		ExactMachineCountExact: exactFromRat(exactMachines),
		RoundingMargin:         ratFloat64(roundingMargin),
		RoundingMarginExact:    exactFromRat(roundingMargin),
		RunsPerMinuteExact:     exactFromRat(runsPerMin),
		MachineType:            f.machineType,
		MachineLv:              f.machineLv,
		BeltLv:                 1,
		MachineID:              f.factory.ID,
		OutputCount:            ratFloat64(outputExact),
		OutputExact:            exactFromRat(outputExact),
		MainItemID:             mainItemID,
		ProductionMode:         blueprintMode(f.scheme.ProductionMode),
		IncreaseLv:             f.increaseLv,
		IncreasePoints:         f.scheme.IncreasePoints,
		Inputs:                 inputs,
		Outputs:                outputs,
		PowerMW:                ratFloat64(powerExact),
		PowerMWExact:           exactFromRat(powerExact),
		Capacity:               capObj,
		TargetItemIDs:          []int{},
	}
	return p, powerExact, nil
}

// buildCapacity 职责：基于同一精确配方事实构造整数机器配置满负荷能力；使用：Solve 与 capacity_verify；边界：满载毛流与净流全部按有理数精确乘算，不丢弃任意微小正流。
func (f *recipeFact) buildCapacity(d *Dataset, mainItemID int, machineCount int, exactMachines *big.Rat) (*ProductionCapacity, error) {
	if machineCount <= 0 || exactMachines == nil || exactMachines.Sign() <= 0 {
		return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("配方 %d 的机器数无效", f.recipe.ID))
	}
	singleOutput, err := f.singleMachineNetOutput(mainItemID)
	if err != nil {
		return nil, err
	}
	countRat := ratInt(int64(machineCount))
	utilization := ratQuo(exactMachines, countRat)
	if utilization.Cmp(ratOne()) > 0 {
		return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("配方 %d 的期望负载超过整数设备满负荷上限", f.recipe.ID))
	}
	totalRuns := ratMul(f.runsPerMachinePerMinute, countRat)
	fullOutput := ratMul(singleOutput, countRat)
	fullPower := ratMul(f.powerPerMachineMW, countRat)

	capInputs, capOutputs := f.exactNetFlows(d, totalRuns)
	grossInputs := exactScaledMapRates(d, f.grossInputs, totalRuns)
	grossOutputs := exactScaledMapRates(d, f.grossOutputs, totalRuns)

	return &ProductionCapacity{
		Basis:                          ProductionCapacityBasisConfiguredFullLoad,
		OutputPerMinute:                ratFloat64(fullOutput),
		OutputPerMinuteExact:           exactFromRat(fullOutput),
		OutputPerMachinePerMinute:      ratFloat64(singleOutput),
		OutputPerMachinePerMinuteExact: exactFromRat(singleOutput),
		CyclesPerMinute:                ratFloat64(f.runsPerMachinePerMinute),
		CyclesPerMinuteExact:           exactFromRat(f.runsPerMachinePerMinute),
		Inputs:                         capInputs,
		Outputs:                        capOutputs,
		GrossInputs:                    grossInputs,
		GrossOutputs:                   grossOutputs,
		Utilization:                    ratFloat64(utilization),
		UtilizationExact:               exactFromRat(utilization),
		PowerMW:                        ratFloat64(fullPower),
		PowerMWExact:                   exactFromRat(fullPower),
	}, nil
}

// exactNetFlows 职责：把单次净物料向量按精确执行次数换算为排序稳定的净输入与净输出切片；使用：buildProduction 与 buildCapacity；边界：仅保留严格非零项，按物品 ID 升序稳定输出。
func (f *recipeFact) exactNetFlows(d *Dataset, runsPerMin *big.Rat) ([]ItemRate, []ItemRate) {
	ids := make([]int, 0, len(f.net))
	for id := range f.net {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	inputs, outputs := []ItemRate{}, []ItemRate{}
	for _, id := range ids {
		rate := ratMul(f.net[id], runsPerMin)
		if rate.Sign() < 0 {
			inputs = append(inputs, itemRateFromRat(d, id, ratNeg(rate)))
		} else if rate.Sign() > 0 {
			outputs = append(outputs, itemRateFromRat(d, id, rate))
		}
	}
	return inputs, outputs
}

// exactScaledMapRates 职责：按精确执行次数缩放毛物料映射并按物品 ID 排序输出；使用：buildCapacity；边界：保留同物品毛输入与毛输出双侧记录，不抵消自循环。
func exactScaledMapRates(d *Dataset, perRun map[int]*big.Rat, runsPerMin *big.Rat) []ItemRate {
	ids := make([]int, 0, len(perRun))
	for id := range perRun {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	out := make([]ItemRate, 0, len(ids))
	for _, id := range ids {
		rate := ratMul(perRun[id], runsPerMin)
		if rate.Sign() > 0 {
			out = append(out, itemRateFromRat(d, id, rate))
		}
	}
	return out
}
