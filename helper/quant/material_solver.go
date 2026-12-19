package quant

// 文件职责：建立统一配方级精确物料守恒模型并调用有理数两阶段单纯形求解；使用：Solve 主入口；边界：零中间浮点运算，支持目标逆推、定量原输入、限量配额、锁定台数、副产物消化与同物品多配方油氢闭环。
// 逻辑流：1. 解析校验目标、定量供给、锁定产线与扩展配方 => 2. 沿毛输入展开活跃配方与物品闭包 => 3. 代入固定量并构建精确 LP 矩阵与成本 => 4. 执行全有理数单纯形与次级最优面去空转 => 5. 逐物品精确回代守恒并拆分派生交付与持续剩余。

import (
	"context"
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// parsedFixedSupply 职责：保存校验并归一化后的单物品外部供给约束；使用：solveMaterialsExact 内部建模；边界：mode 仅限 "exact" 或 "cap"。
type parsedFixedSupply struct {
	// itemID 职责：保存物品编号；使用：约束绑定；边界：存在于数据集。
	itemID int
	// mode 职责：保存归一化模式；使用：exact 固定外供或 cap 上界外供；边界：仅限 "exact" / "cap"。
	mode string
	// rate 职责：保存精确每分钟供给量；使用：LP 代入或上界；边界：exact > 0，cap >= 0。
	rate *big.Rat
}

// parsedPinnedRecipe 职责：保存校验并归一化后的单配方锁定规模；使用：solveMaterialsExact 内部代入；边界：同一配方只保留一条无冲突锁定。
type parsedPinnedRecipe struct {
	// recipeIndex 职责：保存过滤后数据集中的配方序号；使用：索引 recipeFact；边界：有效序号。
	recipeIndex int
	// mainItemID 职责：保存展示主产物编号；使用：Production.MainItemID；边界：净系数严格为正。
	mainItemID int
	// runs 职责：保存精确锁定执行速率（次/min）；使用：直接代入 LP 常量项；边界：严格为正。
	runs *big.Rat
	// deliverProduct 职责：保存可选派生交付开关；使用：判定主产物余量归属；边界：nil 表示按缺省规则自动判定。
	deliverProduct *bool
	// fact 职责：保存该配方的精确事实对象；使用：避免重复构造；边界：非 nil。
	fact *recipeFact
}

// parsedExtension 职责：保存校验并去重后的显式扩展配方；使用：solveMaterialsExact 闭包构建；边界：同配方 ID 合并约束但只执行一次。
type parsedExtension struct {
	// recipeIndex 职责：保存过滤后数据集中的配方序号；使用：活跃配方表；边界：有效序号。
	recipeIndex int
	// mainItemID 职责：保存首个声明的主产物编号；使用：节点展示；边界：净系数严格为正。
	mainItemID int
	// fact 职责：保存该配方的精确事实对象；使用：LP 建列与产线构造；边界：非 nil。
	fact *recipeFact
}

// solvedMaterialPlan 职责：承载配方级精确 LP 的无损输出明细；使用：Solve 组装 Result；边界：全部速率均为精确 *big.Rat。
type solvedMaterialPlan struct {
	// settings 职责：保存归一化后的设置；使用：PlanID 指纹与结果构建；边界：非零默认值已补齐。
	settings Settings
	// recipeOrder 职责：保存活跃且有正执行量的配方序号（稳定升序）；使用：按序构建 Productions；边界：无重复。
	recipeOrder []int
	// facts 职责：保存各活跃配方的精确事实；使用：产线、能力与冷启动分析；边界：键为 recipeIndex。
	facts map[int]*recipeFact
	// recipeMainItem 职责：保存各活跃配方展示主产物；使用：Production.MainItemID；边界：键为 recipeIndex。
	recipeMainItem map[int]int
	// runs 职责：保存各配方精确执行速率（次/min）；使用：产线构造；边界：均严格 > 0。
	runs map[int]*big.Rat
	// itemOrder 职责：保存活跃物品稳定顺序；使用：外供、剩余与 Amounts 确定性输出；边界：无重复。
	itemOrder []int
	// rawInputs 职责：保存实际外供量 > 0 的物品精确速率；使用：Result.RawInputs；边界：键为 itemID。
	rawInputs map[int]*big.Rat
	// unsupportedFactory 职责：记录因设施不受支持回退为外供的物品及设施名；使用：生成告警；边界：仅包含实际取用外供的物品。
	unsupportedFactory map[int]string
	// explicitTargetOrder 职责：保存原请求显式目标物品去重顺序；使用：Result.Targets 排序稳定；边界：只含显式目标。
	explicitTargetOrder []int
	// explicitDemands 职责：保存原请求显式目标精确速率；使用：与派生交付合并；边界：严格为正。
	explicitDemands map[int]*big.Rat
	// deliverItemIDs 职责：保存经闭包校验的显式交付选择；使用：结果投影与指纹；边界：按 ID 升序去重，不随余量变化。
	deliverItemIDs []int
	// derivedDeliveries 职责：保存正算/消化派生交付精确增量；使用：Result.DerivedTargets；边界：严格为正且来源于本地制造。
	derivedDeliveries map[int]*big.Rat
	// leftovers 职责：保存最终持续剩余副产物精确速率；使用：Result.Leftovers；边界：严格为正。
	leftovers map[int]*big.Rat
	// lpCost 职责：保存含固定列常数项在内的主目标精确成本；使用：Result.LPCostExact；边界：非 nil。
	lpCost *big.Rat
	// canonicalRequestHash 职责：保存区分任意精确分数差异的规范请求指纹；使用：Result.PlanID；边界：非空。
	canonicalRequestPayload interface{}
}

// recipeSchemeAt 职责：按过滤后配方索引安全读取配方配置；使用：构图与锁定校验；边界：越界返回零值默认配置。
func recipeSchemeAt(scheme Scheme, recipeIndex int) RecipeScheme {
	if recipeIndex >= 0 && recipeIndex < len(scheme.SchemeForRecipe) {
		return scheme.SchemeForRecipe[recipeIndex]
	}
	return RecipeScheme{}
}

// itemOverflowCost 职责：以精确有理数读取物品的副产物过剩处理成本；使用：LP 剩余变量成本构建；边界：未配置返回 0，格式非法返回错误。
func itemOverflowCost(scheme Scheme, itemName string) (*big.Rat, error) {
	extra, ok := scheme.CostWeight.ItemExtraCost[itemName]
	if !ok {
		return ratZero(), nil
	}
	return parseOptionalExactRat(extra.OverflowCostExact, extra.OverflowCost)
}

// solveMaterialsExact 职责：执行全链路精确有理数配方级物料求解；使用：Solve 主流程；边界：所有守恒、配额、锁定、消化与多配方闭环均通过无损有理数验证。
func solveMaterialsExact(ctx context.Context, d *Dataset, req Request) (*solvedMaterialPlan, error) {
	if err := ctx.Err(); err != nil {
		return nil, qerror("Q_E_TIMEOUT", "量化超过 5 秒")
	}
	settings, err := normalizeSettings(req.Settings)
	if err != nil {
		return nil, err
	}
	hasExtensions := len(req.FixedSupplies) > 0 || len(req.PinnedRecipes) > 0 || len(req.Extensions) > 0
	if hasExtensions && len(settings.NaturalProductionLine) > 0 {
		return nil, qerror("Q_E_BAD_REQUEST", "扩展驱动模式暂不支持同时使用旧版 NaturalProductionLine，请改用 PinnedRecipes")
	}
	if len(req.Targets) > 100 || len(req.FixedSupplies) > 100 || len(req.PinnedRecipes) > 100 || len(req.Extensions) > 100 {
		return nil, qerror("Q_E_BAD_REQUEST", "目标、定量供给、锁定产线或扩展配方各自不能超过 100 项")
	}
	if len(req.Targets) == 0 && len(req.FixedSupplies) == 0 && len(req.PinnedRecipes) == 0 {
		return nil, qerror("Q_E_BAD_REQUEST", "请设置 1 到 100 个正产量目标，或至少配置一个定量原输入/锁定产线")
	}

	// 1. 解析显式目标（支持 Exact+RateExact 无损回放，合并同物品并统一校验合计值域与位宽）。
	explicitDemands := map[int]*big.Rat{}
	explicitTargetOrder := []int{}
	for _, target := range req.Targets {
		item, ok := d.ByID[target.ItemID]
		if !ok {
			return nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("物品 %d 不在数据集中", target.ItemID))
		}
		rate, rErr := parseTargetExactRate(target, false)
		if rErr != nil {
			return nil, rErr
		}
		if err := exactRateLimitCheck(rate, false, fmt.Sprintf("目标 %s 每分钟产量", item.Name)); err != nil {
			return nil, err
		}
		if _, seen := explicitDemands[item.ID]; !seen {
			explicitTargetOrder = append(explicitTargetOrder, item.ID)
		}
		merged := ratAdd(explicitDemands[item.ID], rate)
		if !ratBitLenOk(merged) {
			return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("目标 %s 合计精确值位宽超出限制", item.Name))
		}
		if err := exactRateLimitCheck(merged, false, fmt.Sprintf("目标 %s 合计每分钟产量", item.Name)); err != nil {
			return nil, err
		}
		explicitDemands[item.ID] = merged
	}

	// 2. 解析定量原输入与限量配额。
	fixedSupplies := map[int]parsedFixedSupply{}
	zeroSurplusItems := map[int]bool{}
	for _, fs := range req.FixedSupplies {
		item, ok := d.ByID[fs.ItemID]
		if !ok {
			return nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("供给约束物品 %d 不在数据集中", fs.ItemID))
		}
		mode := strings.TrimSpace(strings.ToLower(fs.Mode))
		if mode == "" {
			mode = "exact"
		}
		if mode != "exact" && mode != "cap" {
			return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("物品 %s 的供给约束模式 %q 无效，仅支持 exact 或 cap", item.Name, fs.Mode))
		}
		if _, dup := fixedSupplies[item.ID]; dup {
			return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("物品 %s 重复配置了供给约束", item.Name))
		}
		rate, rErr := parseDriverExactRate(fs.Exact, fs.RateExact, fs.RatePerMinute, false, fmt.Sprintf("原输入 %s ", item.Name))
		if rErr != nil {
			return nil, rErr
		}
		if err := exactRateLimitCheck(rate, mode == "cap", fmt.Sprintf("原输入 %s 供给速率", item.Name)); err != nil {
			return nil, err
		}
		if mode == "exact" && explicitDemands[item.ID] != nil && explicitDemands[item.ID].Sign() > 0 {
			return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("物品 %s 已设为定量吃满原输入，不能同时作为显式交付目标", item.Name))
		}
		fixedSupplies[item.ID] = parsedFixedSupply{itemID: item.ID, mode: mode, rate: rate}
		if mode == "exact" {
			zeroSurplusItems[item.ID] = true
		}
	}

	// 旧无扩展模式下沿用无配方目标入口校验（有 cap/exact 供给时即使无配方仍可外供满足）。
	for _, id := range explicitTargetOrder {
		name := d.ByID[id].Name
		if _, hasFS := fixedSupplies[id]; hasFS {
			continue
		}
		if len(d.Choices[name]) == 0 && !d.ExternalOnly[name] && !settings.MineralizeList[name] {
			return nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("物品 %d %s 没有配方", id, name))
		}
	}

	// 3. 解析锁定产线（整数满负荷台数或主产物净速率）。
	pinnedRecipes := map[int]parsedPinnedRecipe{}
	for _, pin := range req.PinnedRecipes {
		rIdx, ok := d.RecipeByID[pin.RecipeID]
		if !ok {
			return nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("锁定配方 %d 不在数据集中", pin.RecipeID))
		}
		if _, ok := d.ByID[pin.MainItemID]; !ok {
			return nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("锁定配方 %d 的主产物 %d 不存在", pin.RecipeID, pin.MainItemID))
		}
		fact, fErr := buildRecipeFact(d, rIdx, recipeSchemeAt(req.Scheme, rIdx), settings)
		if fErr != nil {
			return nil, fErr
		}
		if fact.unsupportedFactory {
			return nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("锁定配方 %d (%s) 的设施 %s 不受制造产线支持", pin.RecipeID, fact.recipe.Name, fact.factory.Name))
		}
		netMain := fact.net[pin.MainItemID]
		inResults := false
		for _, rid := range fact.recipe.Results {
			if rid == pin.MainItemID {
				inResults = true
				break
			}
		}
		if !inResults || netMain == nil || netMain.Sign() <= 0 {
			return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("锁定配方 %d 对主产物 %d 无严格正净产出", pin.RecipeID, pin.MainItemID))
		}
		hasMachine := strings.TrimSpace(pin.MachineCountExact) != "" || pin.MachineCount != 0
		hasRate := pin.Exact != nil || strings.TrimSpace(pin.RateExact) != "" || pin.RatePerMinute != 0
		if !hasMachine && !hasRate {
			return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("锁定配方 %d 必须指定正整数台数或正主产物速率", pin.RecipeID))
		}
		var runsFromMachine, runsFromRate *big.Rat
		if hasMachine {
			mRat, mErr := parseOptionalExactRat(pin.MachineCountExact, pin.MachineCount)
			if mErr != nil {
				return nil, mErr
			}
			if mRat.Sign() <= 0 || !mRat.IsInt() {
				return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("锁定配方 %d 的满负荷台数必须为正整数（部分负载请改用速率锁定）", pin.RecipeID))
			}
			if mRat.Cmp(ratInt(maxAllowedMachineCount)) > 0 {
				return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("锁定配方 %d 的台数超过 100 万上限", pin.RecipeID))
			}
			runsFromMachine = ratMul(mRat, fact.runsPerMachinePerMinute)
		}
		if hasRate {
			pRat, pErr := parseDriverExactRate(pin.Exact, pin.RateExact, pin.RatePerMinute, false, fmt.Sprintf("锁定配方 %d 主产物速率", pin.RecipeID))
			if pErr != nil {
				return nil, pErr
			}
			if err := exactRateLimitCheck(pRat, false, fmt.Sprintf("锁定配方 %d 主产物速率", pin.RecipeID)); err != nil {
				return nil, err
			}
			runsFromRate = ratQuo(pRat, netMain)
			if _, cErr := ceilMachineCount(ratQuo(runsFromRate, fact.runsPerMachinePerMinute)); cErr != nil {
				return nil, cErr
			}
		}
		var pinnedRuns *big.Rat
		if hasMachine && hasRate {
			if runsFromMachine.Cmp(runsFromRate) != 0 {
				return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("锁定配方 %d 同时指定的台数与主产物速率不一致", pin.RecipeID))
			}
			pinnedRuns = runsFromMachine
		} else if hasMachine {
			pinnedRuns = runsFromMachine
		} else {
			pinnedRuns = runsFromRate
		}
		if prev, dup := pinnedRecipes[rIdx]; dup {
			if prev.runs.Cmp(pinnedRuns) != 0 {
				return nil, qerror("Q_E_INFEASIBLE", fmt.Sprintf("配方 %d (%s) 存在冲突的重复锁定", pin.RecipeID, fact.recipe.Name))
			}
			if prev.mainItemID != pin.MainItemID {
				return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("配方 %d 重复锁定时主产物不一致", pin.RecipeID))
			}
			if prev.deliverProduct == nil && pin.DeliverProduct != nil {
				v := *pin.DeliverProduct
				prev.deliverProduct = &v
				pinnedRecipes[rIdx] = prev
			} else if prev.deliverProduct != nil && pin.DeliverProduct != nil && *prev.deliverProduct != *pin.DeliverProduct {
				return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("配方 %d 重复锁定时交付设置冲突", pin.RecipeID))
			}
			continue
		}
		var deliverPtr *bool
		if pin.DeliverProduct != nil {
			v := *pin.DeliverProduct
			deliverPtr = &v
		}
		pinnedRecipes[rIdx] = parsedPinnedRecipe{recipeIndex: rIdx, mainItemID: pin.MainItemID, runs: pinnedRuns, deliverProduct: deliverPtr, fact: fact}
	}

	// 4. 解析显式扩展配方（向后接续、副产物消化、油氢闭环与同物品多配方）。
	// 先按与 PlanID 指纹完全一致的规范序排列扩展声明，确保交换等价扩展顺序后主产物选择与最终快照严格一致。
	sortedExts := make([]RecipeExtension, len(req.Extensions))
	copy(sortedExts, req.Extensions)
	sort.Slice(sortedExts, func(i, j int) bool {
		if sortedExts[i].RecipeID != sortedExts[j].RecipeID {
			return sortedExts[i].RecipeID < sortedExts[j].RecipeID
		}
		if sortedExts[i].MainItemID != sortedExts[j].MainItemID {
			return sortedExts[i].MainItemID < sortedExts[j].MainItemID
		}
		if sortedExts[i].ConsumeItemID != sortedExts[j].ConsumeItemID {
			return sortedExts[i].ConsumeItemID < sortedExts[j].ConsumeItemID
		}
		ri := strings.TrimSpace(strings.ToLower(sortedExts[i].Role))
		if ri == "" {
			ri = "forward"
		}
		rj := strings.TrimSpace(strings.ToLower(sortedExts[j].Role))
		if rj == "" {
			rj = "forward"
		}
		if ri != rj {
			return ri < rj
		}
		return !sortedExts[i].DeliverProduct && sortedExts[j].DeliverProduct
	})
	extensions := map[int]parsedExtension{}
	deliverableItems := map[int]bool{}
	for _, ext := range sortedExts {
		role := strings.TrimSpace(strings.ToLower(ext.Role))
		if role == "" {
			role = "forward"
		}
		if role != "forward" && role != "consume" && role != "cycle" {
			return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("扩展配方 %d 的角色 %q 无效，仅支持 forward/consume/cycle", ext.RecipeID, ext.Role))
		}
		rIdx, ok := d.RecipeByID[ext.RecipeID]
		if !ok {
			return nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("扩展配方 %d 不在数据集中", ext.RecipeID))
		}
		if _, ok := d.ByID[ext.MainItemID]; !ok {
			return nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("扩展配方 %d 的主产物 %d 不存在", ext.RecipeID, ext.MainItemID))
		}
		fact, fErr := buildRecipeFact(d, rIdx, recipeSchemeAt(req.Scheme, rIdx), settings)
		if fErr != nil {
			return nil, fErr
		}
		if fact.unsupportedFactory {
			return nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("扩展配方 %d (%s) 的设施 %s 不受制造产线支持", ext.RecipeID, fact.recipe.Name, fact.factory.Name))
		}
		inResults := false
		for _, rid := range fact.recipe.Results {
			if rid == ext.MainItemID {
				inResults = true
				break
			}
		}
		if !inResults || fact.net[ext.MainItemID] == nil || fact.net[ext.MainItemID].Sign() <= 0 {
			return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("扩展配方 %d 对主产物 %d 无严格正净产出", ext.RecipeID, ext.MainItemID))
		}
		if ext.ConsumeItemID != 0 {
			cItem, cOk := d.ByID[ext.ConsumeItemID]
			if !cOk {
				return nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("扩展配方 %d 声明的消化物品 %d 不存在", ext.RecipeID, ext.ConsumeItemID))
			}
			// 严格校验宣称消化某物品的配方对该物品的净系数为负（例如 X 射线裂解对氢净系数为 +1，不可作为消化氢配方）。
			if netC := fact.net[ext.ConsumeItemID]; netC == nil || netC.Sign() >= 0 {
				return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("配方 %s 对 %s 的净产出非负，不能作为该物品的消化配方", fact.recipe.Name, cItem.Name))
			}
			zeroSurplusItems[ext.ConsumeItemID] = true
		}
		if ext.DeliverProduct {
			if fs, ok := fixedSupplies[ext.MainItemID]; ok && fs.mode == "exact" {
				return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("物品 %s 已设为定量吃满原输入，不能同时作为派生交付目标", d.ByID[ext.MainItemID].Name))
			}
			deliverableItems[ext.MainItemID] = true
		}
		if _, exists := extensions[rIdx]; !exists {
			extensions[rIdx] = parsedExtension{recipeIndex: rIdx, mainItemID: ext.MainItemID, fact: fact}
		}
	}
	// 应用锁定产线的交付偏好（缺省仅对非显式目标且非零剩余约束的主产物开启自动交付）。
	for _, pin := range pinnedRecipes {
		if pin.deliverProduct != nil {
			if *pin.deliverProduct {
				if fs, ok := fixedSupplies[pin.mainItemID]; ok && fs.mode == "exact" {
					return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("物品 %s 已设为定量吃满原输入，不能同时作为派生交付目标", d.ByID[pin.mainItemID].Name))
				}
				deliverableItems[pin.mainItemID] = true
			}
		} else {
			if explicitDemands[pin.mainItemID] == nil && !zeroSurplusItems[pin.mainItemID] {
				if fs, ok := fixedSupplies[pin.mainItemID]; !ok || fs.mode != "exact" {
					deliverableItems[pin.mainItemID] = true
				}
			}
		}
	}
	// 零剩余约束与派生交付互斥：禁止对声明零剩余的物品做派生交付。
	for id := range zeroSurplusItems {
		delete(deliverableItems, id)
	}

	// 5. 兼容旧版 NaturalProductionLine（仅在无扩展驱动字段时启用）：解析为预置最低运行量并纳入守恒与结果账本。
	lpDemands := make(map[int]*big.Rat, len(explicitDemands))
	for id, r := range explicitDemands {
		lpDemands[id] = ratClone(r)
	}
	naturalLines := map[int]parsedNaturalLine{}
	if len(settings.NaturalProductionLine) > 0 {
		var nErr error
		naturalLines, nErr = parseNaturalLinesExact(d, settings)
		if nErr != nil {
			return nil, nErr
		}
	}

	// 6. 构建活跃物品与活跃配方闭包。
	activeItems := map[int]bool{}
	activeRecipes := map[int]*recipeFact{}
	recipeMainItem := map[int]int{}
	unsupportedExternal := map[int]string{}
	expandedProducer := map[int]bool{}
	producerQueue := []int{}

	enqueueProducer := func(id int) {
		activeItems[id] = true
		if !expandedProducer[id] {
			expandedProducer[id] = true
			producerQueue = append(producerQueue, id)
		}
	}
	registerRecipe := func(fact *recipeFact, mainItemID int) {
		if _, exists := activeRecipes[fact.recipeIndex]; !exists {
			activeRecipes[fact.recipeIndex] = fact
		}
		if recipeMainItem[fact.recipeIndex] == 0 && mainItemID > 0 {
			recipeMainItem[fact.recipeIndex] = mainItemID
		}
		// 纳入全部毛输入（含供剂）与全部联产物；毛输入继续向上游展开生产者。
		inIDs := make([]int, 0, len(fact.grossInputs))
		for id := range fact.grossInputs {
			inIDs = append(inIDs, id)
		}
		sort.Ints(inIDs)
		for _, id := range inIDs {
			enqueueProducer(id)
		}
		for id := range fact.grossOutputs {
			activeItems[id] = true
		}
	}

	for _, id := range explicitTargetOrder {
		enqueueProducer(id)
	}
	natIndices := make([]int, 0, len(naturalLines))
	for rIdx := range naturalLines {
		natIndices = append(natIndices, rIdx)
	}
	sort.Ints(natIndices)
	for _, rIdx := range natIndices {
		nat := naturalLines[rIdx]
		recipeMainItem[rIdx] = nat.mainItemID
		registerRecipe(nat.fact, nat.mainItemID)
	}
	for id := range fixedSupplies {
		activeItems[id] = true
	}
	// 先注册锁定产线与显式扩展配方（按稳定配方序号），锁定产线的主产物优先级最高。
	pinIndices := make([]int, 0, len(pinnedRecipes))
	for rIdx := range pinnedRecipes {
		pinIndices = append(pinIndices, rIdx)
	}
	sort.Ints(pinIndices)
	for _, rIdx := range pinIndices {
		pin := pinnedRecipes[rIdx]
		recipeMainItem[rIdx] = pin.mainItemID
		registerRecipe(pin.fact, pin.mainItemID)
	}
	expandableRecipes := map[int]bool{}
	extIndices := make([]int, 0, len(extensions))
	for rIdx := range extensions {
		extIndices = append(extIndices, rIdx)
	}
	sort.Ints(extIndices)
	for _, rIdx := range extIndices {
		ext := extensions[rIdx]
		expandableRecipes[rIdx] = true
		registerRecipe(ext.fact, ext.mainItemID)
	}

	// BFS 展开上游生产者：exact 固定供给、矿物化与纯外部原料不再向上展开配方；cap 配额若有本地配方仍展开以便不足时本地补足。
	for len(producerQueue) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, qerror("Q_E_TIMEOUT", "量化超过 5 秒")
		}
		itemID := producerQueue[0]
		producerQueue = producerQueue[1:]
		name := d.ByID[itemID].Name
		fs, hasFS := fixedSupplies[itemID]
		if hasFS && fs.mode == "exact" {
			continue
		}
		if !hasFS && (settings.MineralizeList[name] || d.ExternalOnly[name]) {
			continue
		}
		choices := d.Choices[name]
		if len(choices) == 0 {
			if hasFS {
				// cap 配额物品无本地配方完全合法，仅由配额变量提供外供。
				continue
			}
			return nil, qerror("Q_E_NO_RECIPE", "物料没有来源: "+name)
		}
		choice := req.Scheme.ItemRecipeChoices[name]
		if choice == 0 {
			choice = 1
		}
		if choice < 1 || choice > len(choices) {
			return nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("物品 %d %s 的配方选项 %d 不存在", itemID, name, choice))
		}
		rIdx := choices[choice-1]
		// 若已有产线使用了同配方但用户为增建指定了不同设备或喷涂，显式报错而不静默改用旧配置。
		if nat, hasNat := naturalLines[rIdx]; hasNat {
			userFact, fErr := buildRecipeFact(d, rIdx, recipeSchemeAt(req.Scheme, rIdx), settings)
			if fErr != nil {
				return nil, fErr
			}
			if userFact.scheme != nat.fact.scheme {
				return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("已有产线与配方 %d (%s) 的新增设备或喷涂配置不一致，请统一配置或改用不同配方", nat.fact.recipe.ID, nat.fact.recipe.Name))
			}
		}
		fact, exists := activeRecipes[rIdx]
		if !exists {
			var fErr error
			fact, fErr = buildRecipeFact(d, rIdx, recipeSchemeAt(req.Scheme, rIdx), settings)
			if fErr != nil {
				return nil, fErr
			}
		}
		if fact.unsupportedFactory {
			unsupportedExternal[itemID] = fact.factory.Name
			continue
		}
		if netV := fact.net[itemID]; netV == nil || netV.Sign() <= 0 {
			return nil, qerror("Q_E_NO_RECIPE", fmt.Sprintf("配方 %d 对 %s 无净产出", fact.recipe.ID, name))
		}
		expandableRecipes[rIdx] = true
		registerRecipe(fact, itemID)
	}

	selectedDeliveries, err := validateDeliverItems(d, req.DeliverItemIDs, activeRecipes, fixedSupplies)
	if err != nil {
		return nil, err
	}
	// 可交付的本地余量有实际出货口，沿用原有交付物品的免溢出成本；严格消化仍要求精确零剩余。
	for _, id := range selectedDeliveries {
		if !zeroSurplusItems[id] {
			deliverableItems[id] = true
		}
	}

	// 7. 确立物品与配方的稳定确定性顺序。
	itemOrder := make([]int, 0, len(activeItems))
	addedItem := map[int]bool{}
	for _, name := range d.Order {
		id := d.ByName[name].ID
		if activeItems[id] {
			itemOrder = append(itemOrder, id)
			addedItem[id] = true
		}
	}
	extraIDs := []int{}
	for id := range activeItems {
		if !addedItem[id] {
			extraIDs = append(extraIDs, id)
		}
	}
	sort.Ints(extraIDs)
	itemOrder = append(itemOrder, extraIDs...)

	allRecipeOrder := make([]int, 0, len(activeRecipes))
	for rIdx := range activeRecipes {
		allRecipeOrder = append(allRecipeOrder, rIdx)
	}
	sort.Ints(allRecipeOrder)

	// 8. 分配自由 LP 决策变量与固定代入常量。
	fixedRuns := map[int]*big.Rat{}
	fixedExt := map[int]*big.Rat{}
	fixedPrimaryCost := ratZero()
	for _, rIdx := range allRecipeOrder {
		if pin, ok := pinnedRecipes[rIdx]; ok {
			fixedRuns[rIdx] = ratClone(pin.runs)
			unitCost, cErr := activeRecipes[rIdx].costPerRun(d, req.Scheme, settings)
			if cErr != nil {
				return nil, cErr
			}
			fixedPrimaryCost = ratAdd(fixedPrimaryCost, ratMul(unitCost, pin.runs))
			if !ratBitLenOk(fixedPrimaryCost) {
				return nil, qerror("Q_E_BAD_REQUEST", "固定产线累计成本位宽超出限制")
			}
		}
	}
	for _, id := range itemOrder {
		if fs, ok := fixedSupplies[id]; ok && fs.mode == "exact" {
			fixedExt[id] = ratClone(fs.rate)
		}
	}

	colRecipe := map[int]int{}
	colExt := map[int]int{}
	colSurplus := map[int]int{}
	primaryCost := []*big.Rat{}
	secondaryCost := []*big.Rat{}

	for _, rIdx := range allRecipeOrder {
		if _, isFixed := fixedRuns[rIdx]; isFixed {
			continue
		}
		// 仅由已有产线引入、未被用户选作新增配方的产线保持固定既有产能，不自动赋予自由扩建列。
		if _, hasNat := naturalLines[rIdx]; hasNat && !expandableRecipes[rIdx] {
			continue
		}
		unitCost, cErr := activeRecipes[rIdx].costPerRun(d, req.Scheme, settings)
		if cErr != nil {
			return nil, cErr
		}
		colRecipe[rIdx] = len(primaryCost)
		primaryCost = append(primaryCost, unitCost)
		secondaryCost = append(secondaryCost, ratOne())
	}
	cappedItems := []int{}
	for _, id := range itemOrder {
		if _, isFixed := fixedExt[id]; isFixed {
			continue
		}
		name := d.ByID[id].Name
		if fs, hasFS := fixedSupplies[id]; hasFS {
			// cap 模式覆盖 ExternalOnly 与 MineralizeList；配额为 0 时不建外供列。
			if fs.mode == "cap" && fs.rate.Sign() > 0 {
				colExt[id] = len(primaryCost)
				primaryCost = append(primaryCost, ratZero())
				secondaryCost = append(secondaryCost, ratOne())
				cappedItems = append(cappedItems, id)
			}
			continue
		}
		if d.ExternalOnly[name] || settings.MineralizeList[name] || unsupportedExternal[id] != "" {
			colExt[id] = len(primaryCost)
			primaryCost = append(primaryCost, ratZero())
			secondaryCost = append(secondaryCost, ratOne())
		}
	}
	overflowCosts := map[int]*big.Rat{}
	for _, id := range itemOrder {
		// 仅对未声明交付的持续剩余物料收取溢出惩罚；可派生交付产物直接作为交付出货，不计入余料惩罚。
		if zeroSurplusItems[id] || deliverableItems[id] {
			continue
		}
		ov, oErr := itemOverflowCost(req.Scheme, d.ByID[id].Name)
		if oErr != nil {
			return nil, oErr
		}
		if ov.Sign() != 0 {
			overflowCosts[id] = ov
			colSurplus[id] = len(primaryCost)
			primaryCost = append(primaryCost, ov)
			secondaryCost = append(secondaryCost, ratZero())
		}
	}

	varCount := len(primaryCost)
	constraints := make([]exactLPConstraint, 0, len(itemOrder)+len(cappedItems))
	itemRowCount := 0
	for _, id := range itemOrder {
		coeffs := make([]*big.Rat, varCount)
		for j := 0; j < varCount; j++ {
			coeffs[j] = ratZero()
		}
		// 守恒式：sum(N_ik * r_k) + e_i - w_i = d_i
		// 移项代入固定列与已有产线预置下界：sum_free(N_ik * r_k) + e_i_free [- w_i] {== | >=} d_i - sum_fixed(N_ik * r_k) - sum_nat(N_ik * r_nat) - e_i_fixed
		rhs := ratClone(lpDemands[id])
		for _, rIdx := range allRecipeOrder {
			netCoeff := activeRecipes[rIdx].net[id]
			if netCoeff == nil || netCoeff.Sign() == 0 {
				continue
			}
			if fixedR, isFixed := fixedRuns[rIdx]; isFixed {
				rhs = ratSub(rhs, ratMul(netCoeff, fixedR))
			} else {
				if nat, hasNat := naturalLines[rIdx]; hasNat {
					rhs = ratSub(rhs, ratMul(netCoeff, nat.runs))
				}
				if cIdx, hasFree := colRecipe[rIdx]; hasFree {
					coeffs[cIdx] = ratClone(netCoeff)
				}
			}
		}
		if fixedE, isFixed := fixedExt[id]; isFixed {
			rhs = ratSub(rhs, fixedE)
		} else if cIdx, hasExt := colExt[id]; hasExt {
			coeffs[cIdx] = ratOne()
		}
		sense := senseGE
		if zeroSurplusItems[id] {
			sense = senseEQ
		} else if sIdx, hasSurplusCol := colSurplus[id]; hasSurplusCol {
			coeffs[sIdx] = ratInt(-1)
			sense = senseEQ
		}
		rowLabel := fmt.Sprintf("物品 %s(%d) 物料平衡", d.ByID[id].Name, id)
		if zeroSurplusItems[id] {
			rowLabel = fmt.Sprintf("物品 %s(%d) 零剩余消耗约束", d.ByID[id].Name, id)
		} else if fs, ok := fixedSupplies[id]; ok && fs.mode == "exact" {
			rowLabel = fmt.Sprintf("定量原输入 %s(%d) 物料平衡", d.ByID[id].Name, id)
		}
		constraints = append(constraints, exactLPConstraint{
			name:   rowLabel,
			coeffs: coeffs,
			sense:  sense,
			rhs:    rhs,
		})
		itemRowCount++
	}
	// 配额上界行：e_i <= cap_i。
	for _, id := range cappedItems {
		coeffs := make([]*big.Rat, varCount)
		for j := 0; j < varCount; j++ {
			coeffs[j] = ratZero()
		}
		coeffs[colExt[id]] = ratOne()
		constraints = append(constraints, exactLPConstraint{
			name:   fmt.Sprintf("物品 %s(%d) 外供配额上限", d.ByID[id].Name, id),
			coeffs: coeffs,
			sense:  senseLE,
			rhs:    ratClone(fixedSupplies[id].rate),
		})
	}

	// 9. 执行全有理数两阶段单纯形求解。
	lpRes, err := solveExactLP(ctx, exactLPSpec{
		varCount:      varCount,
		constraints:   constraints,
		primaryCost:   primaryCost,
		secondaryCost: secondaryCost,
		sizeDiag:      fmt.Sprintf("物品约束 %d 行，配额上界 %d 行，决策变量 %d 列", itemRowCount, len(cappedItems), varCount),
	})
	if err != nil {
		return nil, err
	}

	// 10. 还原各配方精确执行速率与外供量（已有产线预置执行量叠加可选的自由增建量，确保守恒账闭合）。
	runs := map[int]*big.Rat{}
	activeRunOrder := []int{}
	for _, rIdx := range allRecipeOrder {
		var val *big.Rat
		if fixedR, isFixed := fixedRuns[rIdx]; isFixed {
			val = ratClone(fixedR)
		} else {
			val = ratZero()
			if cIdx, hasFree := colRecipe[rIdx]; hasFree {
				val = ratAdd(val, lpRes.values[cIdx])
			}
			if nat, hasNat := naturalLines[rIdx]; hasNat {
				val = ratAdd(val, nat.runs)
			}
		}
		if val.Sign() < 0 {
			return nil, qerror("Q_E_INFEASIBLE", fmt.Sprintf("配方 %d 出现负执行量", activeRecipes[rIdx].recipe.ID))
		}
		if val.Sign() > 0 {
			runs[rIdx] = val
			activeRunOrder = append(activeRunOrder, rIdx)
		}
	}
	rawInputs := map[int]*big.Rat{}
	for _, id := range itemOrder {
		var val *big.Rat
		if fixedE, isFixed := fixedExt[id]; isFixed {
			val = ratClone(fixedE)
		} else if cIdx, hasExt := colExt[id]; hasExt {
			val = ratClone(lpRes.values[cIdx])
		} else {
			val = ratZero()
		}
		if val.Sign() < 0 {
			return nil, qerror("Q_E_INFEASIBLE", fmt.Sprintf("物品 %s 出现负外供", d.ByID[id].Name))
		}
		if val.Sign() > 0 {
			rawInputs[id] = val
		}
	}

	// 11. 独立精确回代全部物品守恒，拆分派生交付 y_i 与持续剩余 w_i（禁止用进口制造派生交付）。
	derivedDeliveries := map[int]*big.Rat{}
	leftovers := map[int]*big.Rat{}
	for _, id := range itemOrder {
		localNet := ratZero()
		for _, rIdx := range activeRunOrder {
			if netC := activeRecipes[rIdx].net[id]; netC != nil && netC.Sign() != 0 {
				localNet = ratAdd(localNet, ratMul(netC, runs[rIdx]))
			}
		}
		imported := ratClone(rawInputs[id])
		demanded := ratClone(lpDemands[id])
		remaining := ratSub(ratAdd(localNet, imported), demanded)
		if remaining.Sign() < 0 {
			return nil, qerror("Q_E_INFEASIBLE", fmt.Sprintf("物料平衡回代缺少 %s %s/min", d.ByID[id].Name, ratNeg(remaining).RatString()))
		}
		if zeroSurplusItems[id] && remaining.Sign() != 0 {
			return nil, qerror("Q_E_INFEASIBLE", fmt.Sprintf("物品 %s 未满足零剩余约束，残余 %s/min", d.ByID[id].Name, remaining.RatString()))
		}
		if remaining.Sign() > 0 {
			// 回代后只允许本地正净产物进入余量交付，进口与显式需求继续独立核算。
			isExactSupply := fixedSupplies[id].mode == "exact"
			if deliverableItems[id] && !isExactSupply && localNet.Sign() > 0 && imported.Sign() == 0 {
				derivedDeliveries[id] = remaining
			} else {
				leftovers[id] = remaining
			}
		}
	}

	totalLPCost := ratAdd(fixedPrimaryCost, lpRes.primaryObj)
	if !ratBitLenOk(totalLPCost) {
		return nil, qerror("Q_E_BAD_REQUEST", "求解总成本位宽超出限制")
	}

	// 12. 构造包含完整无损精确值的规范请求指纹载荷（确保 15 与 15.0000000000000000001 指纹不同）。
	req.DeliverItemIDs = selectedDeliveries
	canonicalPayload := buildCanonicalRequestFingerprint(d, req, settings, explicitTargetOrder, explicitDemands, fixedSupplies, pinnedRecipes)

	return &solvedMaterialPlan{
		settings:                settings,
		recipeOrder:             activeRunOrder,
		facts:                   activeRecipes,
		recipeMainItem:          recipeMainItem,
		runs:                    runs,
		itemOrder:               itemOrder,
		rawInputs:               rawInputs,
		unsupportedFactory:      unsupportedExternal,
		explicitTargetOrder:     explicitTargetOrder,
		explicitDemands:         explicitDemands,
		deliverItemIDs:          selectedDeliveries,
		derivedDeliveries:       derivedDeliveries,
		leftovers:               leftovers,
		lpCost:                  totalLPCost,
		canonicalRequestPayload: canonicalPayload,
	}, nil
}

// buildCanonicalRequestFingerprint 职责：构造包含无损最简分数的规范请求指纹对象；使用：Solve 生成 PlanID；边界：区分投影到同一 float64 的不同精确入参，并忽略扩展字段 omitted/null/[] 差异。
func buildCanonicalRequestFingerprint(
	d *Dataset,
	req Request,
	settings Settings,
	explicitTargetOrder []int,
	explicitDemands map[int]*big.Rat,
	fixedSupplies map[int]parsedFixedSupply,
	pinnedRecipes map[int]parsedPinnedRecipe,
) interface{} {
	type targetEntry struct {
		ItemID int    `json:"itemId"`
		Rate   string `json:"rate"`
	}
	type supplyEntry struct {
		ItemID int    `json:"itemId"`
		Mode   string `json:"mode"`
		Rate   string `json:"rate"`
	}
	type pinEntry struct {
		RecipeID       int    `json:"recipeId"`
		MainItemID     int    `json:"mainItemId"`
		Runs           string `json:"runs"`
		DeliverProduct *bool  `json:"deliverProduct,omitempty"`
	}
	type extEntry struct {
		RecipeID       int    `json:"recipeId"`
		MainItemID     int    `json:"mainItemId"`
		ConsumeItemID  int    `json:"consumeItemId,omitempty"`
		Role           string `json:"role"`
		DeliverProduct bool   `json:"deliverProduct,omitempty"`
	}
	targets := make([]targetEntry, 0, len(explicitTargetOrder))
	for _, id := range explicitTargetOrder {
		targets = append(targets, targetEntry{ItemID: id, Rate: explicitDemands[id].RatString()})
	}
	supplyIDs := make([]int, 0, len(fixedSupplies))
	for id := range fixedSupplies {
		supplyIDs = append(supplyIDs, id)
	}
	sort.Ints(supplyIDs)
	supplies := make([]supplyEntry, 0, len(supplyIDs))
	for _, id := range supplyIDs {
		fs := fixedSupplies[id]
		supplies = append(supplies, supplyEntry{ItemID: id, Mode: fs.mode, Rate: fs.rate.RatString()})
	}
	pinIDs := make([]int, 0, len(pinnedRecipes))
	for rIdx := range pinnedRecipes {
		pinIDs = append(pinIDs, rIdx)
	}
	sort.Ints(pinIDs)
	pins := make([]pinEntry, 0, len(pinIDs))
	for _, rIdx := range pinIDs {
		p := pinnedRecipes[rIdx]
		pins = append(pins, pinEntry{RecipeID: d.Recipes[rIdx].ID, MainItemID: p.mainItemID, Runs: p.runs.RatString(), DeliverProduct: p.deliverProduct})
	}
	exts := make([]extEntry, 0, len(req.Extensions))
	for _, ext := range req.Extensions {
		role := strings.TrimSpace(strings.ToLower(ext.Role))
		if role == "" {
			role = "forward"
		}
		exts = append(exts, extEntry{RecipeID: ext.RecipeID, MainItemID: ext.MainItemID, ConsumeItemID: ext.ConsumeItemID, Role: role, DeliverProduct: ext.DeliverProduct})
	}
	sort.Slice(exts, func(i, j int) bool {
		if exts[i].RecipeID != exts[j].RecipeID {
			return exts[i].RecipeID < exts[j].RecipeID
		}
		if exts[i].MainItemID != exts[j].MainItemID {
			return exts[i].MainItemID < exts[j].MainItemID
		}
		if exts[i].ConsumeItemID != exts[j].ConsumeItemID {
			return exts[i].ConsumeItemID < exts[j].ConsumeItemID
		}
		if exts[i].Role != exts[j].Role {
			return exts[i].Role < exts[j].Role
		}
		return !exts[i].DeliverProduct && exts[j].DeliverProduct
	})
	return struct {
		Dataset       string        `json:"dataset"`
		DataVersion   string        `json:"dataVersion"`
		Targets       []targetEntry `json:"targets"`
		FixedSupplies []supplyEntry `json:"fixedSupplies,omitempty"`
		PinnedRecipes []pinEntry    `json:"pinnedRecipes,omitempty"`
		Extensions    []extEntry    `json:"extensions,omitempty"`
		Scheme        Scheme        `json:"scheme"`
		Settings      Settings      `json:"settings"`

		// DeliverItemIDs 职责：把交付意图纳入方案身份；使用：以已验证的规范顺序参与哈希；边界：空值省略以保持历史指纹。
		DeliverItemIDs []int `json:"deliverItemIds,omitempty"`
	}{
		Dataset:        d.Info.Key,
		DataVersion:    d.Info.DataVersion,
		Targets:        targets,
		FixedSupplies:  supplies,
		PinnedRecipes:  pins,
		Extensions:     exts,
		Scheme:         req.Scheme,
		Settings:       settings,
		DeliverItemIDs: req.DeliverItemIDs,
	}
}
