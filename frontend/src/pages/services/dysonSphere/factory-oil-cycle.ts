import type {build, factorycontract, quant} from '../../../../wailsjs/go/models'
import {
  addRat,
  compareRat,
  divRat,
  exactSelfRecycleRates,
  formatRatDisplay,
  makeRat,
  mulRat,
  ONE_RAT,
  parseExactOrNumber,
  parseExactText,
  ratToExactInputText,
  ratToNumber,
  subRat,
  ZERO_RAT,
  type BigRat,
} from './factory-exact'

// =============== 多级自消耗与油氢双出口领域逻辑 ===============
// 职责：提供消费优先级元数据、活跃本地配方可交付闭包计算、重整精炼 + X 射线裂解油氢闭环状态识别、精确有理数可行域验算与四层去向账本。
// 边界：纯 TypeScript 无 Vue 依赖，仅做无损 BigInt 推导与状态汇总，不替代后端 Go 求解器或蓝图物流核验。

export type ConsumptionTier = 0 | 1 | 2 | 3

// 支持蓝图制造产线的六类原版设备 ID（与后端 quant.MachineKind 严格同步）。
const SUPPORTED_FACTORY_IDS = new Set([2302, 2315, 2319, 2303, 2304, 2305, 2318, 2308, 2309, 2317, 2310, 2901, 2902])

// =============== 原版油氢闭环物品与配方常量 ===============
export const OIL_CYCLE_ITEMS = {
  coal: 1006,
  crudeOil: 1007,
  graphite: 1109,
  refinedOil: 1114,
  hydrogen: 1120,
} as const

export const OIL_CYCLE_RECIPES = {
  plasmaRefining: 16,
  xrayCracking: 58,
  reformingRefine: 121,
} as const

const CORE_CYCLE_RECIPE_SET = new Set<number>([
  OIL_CYCLE_RECIPES.plasmaRefining,
  OIL_CYCLE_RECIPES.xrayCracking,
  OIL_CYCLE_RECIPES.reformingRefine,
])

export type OilSourceRoute = 'crude' | 'refined-oil'
export type OilControlMode = 'dual-target' | 'forward-supply'

export interface ConsumptionTierMeta {
  tier: 1 | 2 | 3
  level: 'L2' | 'L3' | 'L4'
  shortLabel: string
  fullLabel: string
  tone: 'brand' | 'warn' | 'success'
  orderLabel: string
}

export interface CascadeCheckEntry {
  ruleId: string
  title: string
  status: string
  passed: boolean
  message: string
}

export interface CascadeChecksSummary {
  cascade: CascadeCheckEntry | null
  recycle: CascadeCheckEntry | null
  items: CascadeCheckEntry[]
  allPassed: boolean
}

export interface OilCycleFeasibility {
  status: 'ok' | 'degenerate' | 'infeasible'
  summary: string
  detail: string
  /** 若不可行，提供无损推荐修正建议（按当前模式自动指向石墨/氢或油/煤速率） */
  suggestedFix?: {
    label: string
    graphiteRate?: BigRat
    hydrogenRate?: BigRat
    oilRate?: BigRat
    coalRate?: BigRat
  }
}

export interface OilCycleConsumerEntry {
  nodeId: string
  recipeId: number
  recipeName: string
  mainItemId: number
  mainItemName: string
  order: number
  rate: BigRat
  rateText: string
}

export interface OilCycleLayerSummary {
  /** L1：机器排内毛流自回流（裂解氢自回 + 重整精炼油自回） */
  l1Recycles: {recipeId: number; recipeName: string; itemId: number; itemName: string; rateText: string; fraction: string}[]
  /** L2：核心闭环净氢回流（给重整精炼 #121） */
  l2ReformingH: BigRat
  l2ReformingHText: string
  /** L3：厂内其余下游耗氢（按 consumptionOrder 排序） */
  l3Consumers: OilCycleConsumerEntry[]
  l3TotalH: BigRat
  l3TotalHText: string
  /** 厂内其余下游消耗高能石墨总量（用于可行域总账验算） */
  internalGraphiteDemand: BigRat
  /** L4：最终净氢出口与最终净石墨出口 */
  l4ExportH: BigRat
  l4ExportHText: string
  l4ExportG: BigRat
  l4ExportGText: string
  /** 氢出口是否处于正式交付（目标/派生交付）而非持续过剩 */
  hydrogenExportFormal: boolean
}

export interface OilCycleAnalysis {
  supported: boolean
  active: boolean
  route: OilSourceRoute
  controlMode: OilControlMode
  /** 当前界面回显的两组核心控制值（双目标：石墨/氢；正推：原油或精炼油 / 煤矿） */
  graphiteRate: number
  graphiteExact?: string
  hydrogenRate: number
  hydrogenExact?: string
  oilSupplyRate: number
  oilSupplyExact?: string
  coalSupplyRate: number
  coalSupplyExact?: string
  /** 等离子精炼（#16）在当前喷涂下的额外产出倍率 p（1 / 1.125 / 1.2 / 1.25） */
  plasmaExtraMultiplier: BigRat
  /** 核心三配方实际运行台数快照 */
  machines: {plasma: number; reforming: number; cracking: number}
  feasibility: OilCycleFeasibility
  layers: OilCycleLayerSummary
}

export interface OilCycleApplyParams {
  route: OilSourceRoute
  controlMode: OilControlMode
  graphiteRate?: number
  graphiteExact?: string
  hydrogenRate?: number
  hydrogenExact?: string
  oilSupplyRate?: number
  oilSupplyExact?: string
  coalSupplyRate?: number
  coalSupplyExact?: string
}

export interface OilCycleWorkspaceInput {
  detail: factorycontract.DatasetDetail | null
  plan: quant.Result | null
  targets: {itemId: number | null; ratePerMinute: number | null; rateExact?: string}[]
  fixedSupplies: {itemId: number; ratePerMinute: number; rateExact?: string; mode: 'exact' | 'cap'}[]
  pinnedRecipes: {recipeId: number; mainItemId: number}[]
  extensions: {recipeId: number; mainItemId: number; consumeItemId?: number}[]
  mineralized: string[]
  itemRecipeChoices: Record<string, number>
  deliverItemIds: number[]
  itemName: (id: number) => string
  recipeNameById: (recipeId: number) => string | undefined
  overrideForRecipe: (recipeId: number) => {building: number; increasePoints: number; productionMode: number}
  fixedDecimals: number
}

// =============== 通用辅助与活跃可交付闭包 ===============
/** 规范化多级交付物品清单：过滤非正 ID、去重并升序排列（与后端 Request.DeliverItemIDs 保持一致）。 */
export function normalizeDeliverItemIds(ids: readonly number[] | null | undefined): number[] {
  if (!ids?.length) return []
  return [...new Set(ids.filter(id => Number.isInteger(id) && id > 0))].sort((a, b) => a - b)
}

/**
 * 计算当前工作区请求展开后的活跃本地配方正净产出物品集合（与 Go material_solver.go 的 BFS 闭包严格对齐）。
 * 职责：在任意驱动/配方/外供变更后统一裁剪残留的 deliverItemIds，防止触发后端 Q_E_BAD_REQUEST。
 * 边界：仅基于数据集与请求配置推导；exact 定量原输入与无支持设施的物品不列入可交付集合。
 */
export function computeActiveLocalDeliverableItems(
  detail: factorycontract.DatasetDetail | null,
  input: {
    targets: {itemId: number | null}[]
    fixedSupplies: {itemId: number; mode: 'exact' | 'cap'}[]
    pinnedRecipes: {recipeId: number}[]
    extensions: {recipeId: number}[]
    mineralized: string[]
    itemRecipeChoices: Record<string, number>
    overrideForRecipe: (recipeId: number) => {building: number; increasePoints: number; productionMode: number}
  },
): Set<number> {
  const deliverable = new Set<number>()
  if (!detail) return deliverable

  const itemById = new Map<number, quant.Item>()
  for (const item of detail.items ?? []) itemById.set(item.id, item)

  const recipeById = new Map<number, quant.Recipe>()
  const choicesByItemName = new Map<string, quant.Recipe[]>()
  for (const recipe of detail.recipes ?? []) {
    recipeById.set(recipe.id, recipe)
    if (recipe.type === -1 || !(recipe.factories?.length)) continue
    for (const rid of recipe.results ?? []) {
      const name = itemById.get(rid)?.name
      if (!name) continue
      const list = choicesByItemName.get(name)
      if (list) list.push(recipe)
      else choicesByItemName.set(name, [recipe])
    }
  }

  const exactSupplyIds = new Set<number>()
  const fixedSupplyMode = new Map<number, 'exact' | 'cap'>()
  for (const fs of input.fixedSupplies) {
    fixedSupplyMode.set(fs.itemId, fs.mode)
    if (fs.mode === 'exact') exactSupplyIds.add(fs.itemId)
  }
  const mineralSet = new Set(input.mineralized)

  const activeRecipes = new Map<number, quant.Recipe>()
  const expanded = new Set<number>()
  const queue: number[] = []
  const enqueue = (itemId: number): void => {
    if (itemId <= 0 || expanded.has(itemId)) return
    expanded.add(itemId)
    queue.push(itemId)
  }
  const registerRecipe = (recipe: quant.Recipe | undefined): void => {
    if (!recipe || activeRecipes.has(recipe.id)) return
    const ov = input.overrideForRecipe(recipe.id)
    const factoryId = recipe.factories?.[ov.building] ?? recipe.factories?.[0] ?? 0
    if (!SUPPORTED_FACTORY_IDS.has(factoryId)) return
    activeRecipes.set(recipe.id, recipe)
    for (const inId of recipe.items ?? []) enqueue(inId)
  }

  for (const t of input.targets) {
    if (t.itemId && t.itemId > 0) enqueue(t.itemId)
  }
  for (const pin of input.pinnedRecipes) registerRecipe(recipeById.get(pin.recipeId))
  for (const ext of input.extensions) registerRecipe(recipeById.get(ext.recipeId))

  while (queue.length) {
    const itemId = queue.shift()!
    const item = itemById.get(itemId)
    if (!item) continue
    const fsMode = fixedSupplyMode.get(itemId)
    if (fsMode === 'exact') continue
    if (!fsMode && (mineralSet.has(item.name) || item.type === 1)) continue
    const choices = choicesByItemName.get(item.name) ?? []
    if (!choices.length) continue
    const choice = input.itemRecipeChoices[item.name] ?? 1
    const picked = choices[choice - 1] ?? choices[0]
    registerRecipe(picked)
  }

  // 收集活跃本地配方中净系数严格为正且非 exact 外供的 Results 物品。
  for (const recipe of activeRecipes.values()) {
    const ov = input.overrideForRecipe(recipe.id)
    const prodMul = ov.productionMode === 2 && (recipe.proliferator & 2) !== 0
      ? plasmaExtraRatioOf(ov)
      : ONE_RAT
    const inTotals = new Map<number, BigRat>()
    const outTotals = new Map<number, BigRat>()
    ;(recipe.items ?? []).forEach((id, idx) => {
      const c = parseExactOrNumber(undefined, recipe.itemCounts?.[idx] ?? 0) ?? ZERO_RAT
      inTotals.set(id, addRat(inTotals.get(id) ?? ZERO_RAT, c))
    })
    ;(recipe.results ?? []).forEach((id, idx) => {
      const c = parseExactOrNumber(undefined, recipe.resultCounts?.[idx] ?? 0) ?? ZERO_RAT
      outTotals.set(id, addRat(outTotals.get(id) ?? ZERO_RAT, mulRat(c, prodMul)))
    })
    for (const rid of recipe.results ?? []) {
      if (exactSupplyIds.has(rid)) continue
      const net = subRat(outTotals.get(rid) ?? ZERO_RAT, inTotals.get(rid) ?? ZERO_RAT)
      if (net.num > 0n) deliverable.add(rid)
    }
  }
  return deliverable
}

/** 将后端消费优先级（consumptionTier / consumptionOrder）映射为前端展示语义与配色档位。 */
export function consumptionTierMeta(tier?: number, order?: number): ConsumptionTierMeta | null {
  if (tier !== 1 && tier !== 2 && tier !== 3) return null
  const orderLabel = order && order > 0 ? `#${order}` : ''
  const prefix = orderLabel ? `${orderLabel} ` : ''
  if (tier === 1) {
    return {
      tier: 1,
      level: 'L2',
      shortLabel: `${prefix}L2 优先`,
      fullLabel: orderLabel ? `第 ${order} 顺位 · L2 核心闭环优先消费` : 'L2 核心闭环优先消费',
      tone: 'brand',
      orderLabel,
    }
  }
  if (tier === 2) {
    return {
      tier: 2,
      level: 'L3',
      shortLabel: `${prefix}L3 消耗`,
      fullLabel: orderLabel ? `第 ${order} 顺位 · L3 厂内下游消费` : 'L3 厂内下游消费',
      tone: 'warn',
      orderLabel,
    }
  }
  return {
    tier: 3,
    level: 'L4',
    shortLabel: `${prefix}L4 出口`,
    fullLabel: orderLabel ? `第 ${order} 顺位 · L4 末级溢流出口` : 'L4 末级溢流出口',
    tone: 'success',
    orderLabel,
  }
}

/** 读取蓝图物流摘要中的多级优先分配与排内自回流预检结果。 */
export function extractCascadeChecks(summary: build.LogisticsSummary | null | undefined): CascadeChecksSummary {
  const checks = summary?.checks ?? []
  const findRule = (ruleId: string, title: string): CascadeCheckEntry | null => {
    const hit = checks.find(entry => entry.ruleId === ruleId)
    if (!hit) return null
    const status = hit.status || 'unknown'
    return {
      ruleId: hit.ruleId,
      title,
      status,
      passed: status === 'passed' || status === 'verified' || status === 'ok',
      message: hit.message || '',
    }
  }
  const cascade = findRule('cascade-output-priority', '多级优先分流')
  const recycle = findRule('machine-local-recycle', '排内自回流门')
  const items = [cascade, recycle].filter((item): item is CascadeCheckEntry => item !== null)
  return {
    cascade,
    recycle,
    items,
    allPassed: items.length > 0 && items.every(item => item.passed),
  }
}

/** 检测当前数据集是否具备原版油氢双出口闭环所需的全部物品与三条核心配方。 */
export function supportsOilHydrogenCycle(detail: factorycontract.DatasetDetail | null): boolean {
  if (!detail) return false
  const itemIds = new Set((detail.items ?? []).map(item => item.id))
  const recipeIds = new Set((detail.recipes ?? []).map(recipe => recipe.id))
  return itemIds.has(OIL_CYCLE_ITEMS.coal)
    && itemIds.has(OIL_CYCLE_ITEMS.crudeOil)
    && itemIds.has(OIL_CYCLE_ITEMS.graphite)
    && itemIds.has(OIL_CYCLE_ITEMS.refinedOil)
    && itemIds.has(OIL_CYCLE_ITEMS.hydrogen)
    && recipeIds.has(OIL_CYCLE_RECIPES.plasmaRefining)
    && recipeIds.has(OIL_CYCLE_RECIPES.xrayCracking)
    && recipeIds.has(OIL_CYCLE_RECIPES.reformingRefine)
}

/** 计算增产额外产出倍率 p（未选额外产出时恒为 1）。 */
function plasmaExtraRatioOf(override: {productionMode: number; increasePoints: number}): BigRat {
  if (override.productionMode !== 2) return ONE_RAT
  const pts = override.increasePoints > 0 ? override.increasePoints : 4
  if (pts === 1) return makeRat(9n, 8n)
  return makeRat(BigInt(46 + pts), 40n)
}

// =============== 精确有理数可行域验算 ===============
// 说明：严格采用含厂内 L3 消耗在内的全厂净需求（G_tot = G + D_G，H_tot = H + D_H）校验守恒可行域。
// 边界：
// - 原油路线 A（#16 + #121 + #58）：重整执行量 x = G_tot - (2/3)*H_tot（与 #16 增产倍率 p 无关），需 G_tot >= (2/3)*H_tot。
// - 外油路线 B（外油 + 煤 -> #121 + #58）：重整执行量 x = G_tot - H_tot、外油 = H_tot，需 G_tot >= H_tot。
// - 正推模式（原油/精炼油 + 煤矿）：原油路线总净氢 = (3/2)*p*原油，外油路线总净氢 = 外油，需同时满足总净氢 ≥ D_H 且总净石墨 ≥ D_G。
export function evaluateOilCycleFeasibility(
  route: OilSourceRoute,
  controlMode: OilControlMode,
  values: {graphite: BigRat; hydrogen: BigRat; oilSupply: BigRat; coalSupply: BigRat},
  internalDemand: {hydrogen: BigRat; graphite: BigRat},
  plasmaExtraMultiplier: BigRat = ONE_RAT,
  fixedDecimals = 2,
): OilCycleFeasibility {
  const twoThirds = makeRat(2n, 3n)
  const threeHalves = makeRat(3n, 2n)
  const dH = internalDemand.hydrogen
  const dG = internalDemand.graphite
  const hasInternalH = dH.num > 0n
  const internalNote = hasInternalH ? `（含 L3 厂内耗氢 ${formatRatDisplay(dH, fixedDecimals)}/min）` : ''

  if (controlMode === 'dual-target') {
    const gTot = addRat(values.graphite, dG)
    const hTot = addRat(values.hydrogen, dH)
    if (values.graphite.num <= 0n || gTot.num <= 0n || values.hydrogen.num < 0n) {
      return {
        status: 'infeasible',
        summary: '请填写正的产率目标',
        detail: '双目标控产要求高能石墨目标严格为正，氢气目标非负。',
      }
    }

    if (route === 'crude') {
      const minGTot = mulRat(twoThirds, hTot)
      const cmp = compareRat(gTot, minGTot)
      if (cmp > 0) {
        const reformingRuns = subRat(gTot, minGTot)
        const plasmaRuns = divRat(hTot, mulRat(makeRat(3n, 1n), plasmaExtraMultiplier)) ?? ZERO_RAT
        return {
          status: 'ok',
          summary: '原油闭环可行 · 重整精炼运行中',
          detail: `总氢需求 ${formatRatDisplay(hTot, fixedDecimals)}/min${internalNote}；重整精炼净产油 ${formatRatDisplay(reformingRuns, fixedDecimals)}/min，等离子精炼 ${formatRatDisplay(plasmaRuns, fixedDecimals)} 次/min。`,
        }
      }
      if (cmp === 0) {
        return {
          status: 'degenerate',
          summary: '位于边界 · 重整精炼退化为 0 台',
          detail: `当前总石墨（${formatRatDisplay(gTot, fixedDecimals)}）恰好等于 2/3 × 总氢（${formatRatDisplay(hTot, fixedDecimals)}）${internalNote}，仅由等离子精炼与裂解即可平衡。提高石墨或降低氢可启用重整精炼。`,
        }
      }
      const neededGOut = subRat(minGTot, dG)
      const maxHOut = subRat(mulRat(threeHalves, gTot), dH)
      const suggestedG = neededGOut.num > 0n ? addRat(neededGOut, makeRat(10n, 1n)) : makeRat(60n, 1n)
      return {
        status: 'infeasible',
        summary: '超出原油路线可行域（氢占比过高）',
        detail: `原油路线要求总石墨 ≥ 2/3 × 总氢${internalNote}。当前总石墨至少需 ${formatRatDisplay(minGTot, fixedDecimals)}/min（或将氢出口降至 ≤ ${formatRatDisplay(maxHOut.num > 0n ? maxHOut : ZERO_RAT, fixedDecimals)}/min）。`,
        suggestedFix: {
          label: `调至石墨 ${formatRatDisplay(suggestedG, fixedDecimals)}`,
          graphiteRate: suggestedG,
        },
      }
    }

    // 外供精炼油路线 B：G_tot >= H_tot
    const cmp = compareRat(gTot, hTot)
    if (cmp > 0) {
      const reformingRuns = subRat(gTot, hTot)
      return {
        status: 'ok',
        summary: '外油闭环可行 · 重整精炼运行中',
        detail: `总氢需求 ${formatRatDisplay(hTot, fixedDecimals)}/min${internalNote}；需外供精炼油 ${formatRatDisplay(hTot, fixedDecimals)}/min，重整精炼消耗煤矿 ${formatRatDisplay(reformingRuns, fixedDecimals)}/min。`,
      }
    }
    if (cmp === 0) {
      return {
        status: 'degenerate',
        summary: '位于边界 · 重整精炼退化为 0 台',
        detail: `当前总石墨（${formatRatDisplay(gTot, fixedDecimals)}）等于总氢（${formatRatDisplay(hTot, fixedDecimals)}）${internalNote}，外供精炼油直入裂解即可完成 1:1 产出，重整精炼不启动。提高石墨目标可启用重整增产。`,
      }
    }
    const neededGOut = subRat(hTot, dG)
    const maxHOut = subRat(gTot, dH)
    const suggestedG = neededGOut.num > 0n ? addRat(neededGOut, makeRat(15n, 1n)) : makeRat(60n, 1n)
    return {
      status: 'infeasible',
      summary: '超出外油路线可行域（总氢 > 总石墨）',
      detail: `外供精炼油路线每单位裂解最多净产 1 石墨 + 1 氢，要求总石墨 ≥ 总氢${internalNote}；建议将石墨升至 > ${formatRatDisplay(neededGOut.num > 0n ? neededGOut : ZERO_RAT, fixedDecimals)}/min（或将氢出口降至 ≤ ${formatRatDisplay(maxHOut.num > 0n ? maxHOut : ZERO_RAT, fixedDecimals)}/min），或切回原油路线。`,
      suggestedFix: {
        label: `调至石墨 ${formatRatDisplay(suggestedG, fixedDecimals)}`,
        graphiteRate: suggestedG,
      },
    }
  }

  // 正向供给模式（原油/外油 + 煤矿正推）
  const oil = values.oilSupply
  const coal = values.coalSupply
  if (coal.num < 0n) {
    return {
      status: 'infeasible',
      summary: '煤矿供给不能为负',
      detail: '请填写非负的煤矿每分钟供给量（0 表示仅由油源裂解、不启用重整精炼）。',
      suggestedFix: {label: '设为煤矿 30/min', coalRate: makeRat(30n, 1n)},
    }
  }
  if (oil.num <= 0n) {
    return {
      status: 'infeasible',
      summary: '纯煤零外油无法净产氢',
      detail: '纯重整精炼 + X 射线裂解在无外部油源时满足 x = y，净氢严格为 0；请提供正的外部原油或精炼油供给。',
      suggestedFix: {label: '设为 30/min 供油', oilRate: makeRat(30n, 1n)},
    }
  }
  const producedH = route === 'crude'
    ? mulRat(mulRat(threeHalves, plasmaExtraMultiplier), oil)
    : oil
  const producedG = route === 'crude'
    ? addRat(mulRat(plasmaExtraMultiplier, oil), coal)
    : addRat(oil, coal)
  const netExportH = subRat(producedH, dH)
  const netExportG = subRat(producedG, dG)

  if (netExportH.num < 0n || netExportG.num < 0n) {
    // 若仅石墨不足而氢富余，优先建议提高煤矿驱动重整精炼扩产石墨；若氢不足（或双不足），按氢/石墨两项上界取最大供油量。
    if (netExportH.num >= 0n && netExportG.num < 0n) {
      const oilPartG = route === 'crude' ? mulRat(plasmaExtraMultiplier, oil) : oil
      const minCoal = subRat(dG, oilPartG)
      const suggestedCoal = addRat(minCoal.num > 0n ? minCoal : ZERO_RAT, makeRat(10n, 1n))
      return {
        status: 'infeasible',
        summary: '高能石墨产量低于厂内下游消耗',
        detail: `当前原料可净产石墨 ${formatRatDisplay(producedG, fixedDecimals)}/min，低于厂内消耗 ${formatRatDisplay(dG, fixedDecimals)}/min。提高煤矿供给可通过重整精炼扩产石墨。`,
        suggestedFix: {
          label: `提高煤矿至 ${formatRatDisplay(suggestedCoal, fixedDecimals)}`,
          coalRate: suggestedCoal,
        },
      }
    }
    const minOilForH = route === 'crude'
      ? (divRat(dH, mulRat(threeHalves, plasmaExtraMultiplier)) ?? oil)
      : dH
    const gDeficitAfterCoal = subRat(dG, coal)
    const minOilForG = gDeficitAfterCoal.num > 0n
      ? (route === 'crude' ? (divRat(gDeficitAfterCoal, plasmaExtraMultiplier) ?? ZERO_RAT) : gDeficitAfterCoal)
      : ZERO_RAT
    const minOil = compareRat(minOilForH, minOilForG) >= 0 ? minOilForH : minOilForG
    const suggestedOil = addRat(compareRat(minOil, oil) > 0 ? minOil : oil, makeRat(10n, 1n))
    return {
      status: 'infeasible',
      summary: '正推供给不足以覆盖厂内下游消耗',
      detail: `当前原料可净产氢 ${formatRatDisplay(producedH, fixedDecimals)}/min、石墨 ${formatRatDisplay(producedG, fixedDecimals)}/min，低于厂内消耗（氢 ${formatRatDisplay(dH, fixedDecimals)}、石墨 ${formatRatDisplay(dG, fixedDecimals)}）。`,
      suggestedFix: {
        label: `提高供油至 ${formatRatDisplay(suggestedOil, fixedDecimals)}`,
        oilRate: suggestedOil,
      },
    }
  }
  if (coal.num <= 0n) {
    return {
      status: 'degenerate',
      summary: '未配煤矿 · 重整精炼未参与',
      detail: `预计派生交付石墨 ${formatRatDisplay(netExportG, fixedDecimals)}/min、氢 ${formatRatDisplay(netExportH, fixedDecimals)}/min${internalNote}。增加煤矿供给可驱动重整精炼扩产石墨。`,
    }
  }
  return {
    status: 'ok',
    summary: '正推多级自消耗可行',
    detail: `预计派生交付高能石墨 ${formatRatDisplay(netExportG, fixedDecimals)}/min、末级溢流氢 ${formatRatDisplay(netExportH, fixedDecimals)}/min${internalNote}。`,
  }
}

// =============== 全工作区油氢闭环状态解析与四层账本 ===============
export function analyzeOilHydrogenCycle(input: OilCycleWorkspaceInput): OilCycleAnalysis {
  const supported = supportsOilHydrogenCycle(input.detail)
  const emptyLayers: OilCycleLayerSummary = {
    l1Recycles: [],
    l2ReformingH: ZERO_RAT,
    l2ReformingHText: '0',
    l3Consumers: [],
    l3TotalH: ZERO_RAT,
    l3TotalHText: '0',
    internalGraphiteDemand: ZERO_RAT,
    l4ExportH: ZERO_RAT,
    l4ExportHText: '0',
    l4ExportG: ZERO_RAT,
    l4ExportGText: '0',
    hydrogenExportFormal: false,
  }
  const defaultRes: OilCycleAnalysis = {
    supported,
    active: false,
    route: 'crude',
    controlMode: 'dual-target',
    graphiteRate: 60,
    hydrogenRate: 30,
    oilSupplyRate: 30,
    coalSupplyRate: 30,
    plasmaExtraMultiplier: ONE_RAT,
    machines: {plasma: 0, reforming: 0, cracking: 0},
    feasibility: {status: 'ok', summary: '', detail: ''},
    layers: emptyLayers,
  }
  if (!supported) return defaultRes

  const plan = input.plan
  const productions = plan?.productions ?? []
  const prodByRecipe = new Map<number, quant.Production>()
  for (const p of productions) prodByRecipe.set(p.recipeId, p)

  // 从请求侧立即识别高能石墨是否选用了 X 射线裂解（#58），确保点击启用或暂停实时计算时状态即时反映，不等 400ms 防抖。
  const graphiteName = input.itemName(OIL_CYCLE_ITEMS.graphite)
  const graphiteRecipes = (input.detail?.recipes ?? []).filter(r => r.results.includes(OIL_CYCLE_ITEMS.graphite))
  const chosenGraphiteRecipe = graphiteRecipes[(input.itemRecipeChoices[graphiteName] ?? 1) - 1]
  const hasGraphiteTargetWithCracking = input.targets.some(t => t.itemId === OIL_CYCLE_ITEMS.graphite)
    && chosenGraphiteRecipe?.id === OIL_CYCLE_RECIPES.xrayCracking

  const hasCracking = hasGraphiteTargetWithCracking
    || prodByRecipe.has(OIL_CYCLE_RECIPES.xrayCracking)
    || input.extensions.some(ext => ext.recipeId === OIL_CYCLE_RECIPES.xrayCracking)
    || input.pinnedRecipes.some(pin => pin.recipeId === OIL_CYCLE_RECIPES.xrayCracking)
  const hasReforming = prodByRecipe.has(OIL_CYCLE_RECIPES.reformingRefine)
    || input.extensions.some(ext => ext.recipeId === OIL_CYCLE_RECIPES.reformingRefine)
    || input.pinnedRecipes.some(pin => pin.recipeId === OIL_CYCLE_RECIPES.reformingRefine)
  const hasPlasma = prodByRecipe.has(OIL_CYCLE_RECIPES.plasmaRefining)
    || input.extensions.some(ext => ext.recipeId === OIL_CYCLE_RECIPES.plasmaRefining)

  const active = hasCracking && (hasReforming || hasPlasma || input.targets.some(t => t.itemId === OIL_CYCLE_ITEMS.hydrogen) || input.deliverItemIds.includes(OIL_CYCLE_ITEMS.hydrogen))

  // 油源路线严格从当前请求态判断，避免切回原油路线后在 400ms 求解防抖期内被旧 plan.rawInputs 回弹为外供精炼油。
  const refinedOilName = input.itemName(OIL_CYCLE_ITEMS.refinedOil)
  const fsCrude = input.fixedSupplies.find(fs => fs.itemId === OIL_CYCLE_ITEMS.crudeOil)
  const fsRefined = input.fixedSupplies.find(fs => fs.itemId === OIL_CYCLE_ITEMS.refinedOil)
  const fsCoal = input.fixedSupplies.find(fs => fs.itemId === OIL_CYCLE_ITEMS.coal)
  const refinedOilExternal = Boolean(fsRefined) || input.mineralized.includes(refinedOilName)

  const route: OilSourceRoute = refinedOilExternal ? 'refined-oil' : 'crude'
  const controlMode: OilControlMode = (fsCrude || fsRefined) ? 'forward-supply' : 'dual-target'

  // 构建四层去向账本（优先读取后端 consumptionTier / consumptionOrder，缺省按节点角色无损回退）。
  const l1Recycles: OilCycleLayerSummary['l1Recycles'] = []
  for (const rId of [OIL_CYCLE_RECIPES.xrayCracking, OIL_CYCLE_RECIPES.reformingRefine]) {
    const prod = prodByRecipe.get(rId)
    if (!prod) continue
    for (const entry of exactSelfRecycleRates(prod)) {
      l1Recycles.push({
        recipeId: rId,
        recipeName: input.recipeNameById(rId) ?? `#${rId}`,
        itemId: entry.itemId,
        itemName: entry.name,
        rateText: entry.decimal,
        fraction: entry.fraction,
      })
    }
  }

  let l2ReformingH = ZERO_RAT
  let l3TotalH = ZERO_RAT
  let internalGraphiteDemand = ZERO_RAT
  let l4ExportH = ZERO_RAT
  let l4ExportG = ZERO_RAT
  let hydrogenExportFormal = false

  const l3Map = new Map<string, {nodeId: string; recipeId: number; recipeName: string; mainItemId: number; mainItemName: string; order: number; rate: BigRat}>()
  const graph = plan?.flowGraph
  const nodeById = new Map((graph?.nodes ?? []).map(node => [node.id, node]))

  for (const edge of graph?.edges ?? []) {
    const rate = parseExactOrNumber(edge.exact, edge.ratePerMinute) ?? ZERO_RAT
    if (rate.num <= 0n) continue
    const targetNode = nodeById.get(edge.targetNodeId)
    if (!targetNode) continue

    if (edge.itemId === OIL_CYCLE_ITEMS.hydrogen) {
      const targetProd = targetNode.kind === 'production' ? productions[targetNode.productionIndex] : undefined
      const tier = edge.consumptionTier ?? 0
      if (tier === 1 || (!tier && targetProd?.recipeId === OIL_CYCLE_RECIPES.reformingRefine)) {
        l2ReformingH = addRat(l2ReformingH, rate)
      } else if (tier === 2 || (!tier && targetProd && !CORE_CYCLE_RECIPE_SET.has(targetProd.recipeId))) {
        l3TotalH = addRat(l3TotalH, rate)
        if (targetProd) {
          const prev = l3Map.get(targetNode.id)
          const order = edge.consumptionOrder && edge.consumptionOrder > 0 ? edge.consumptionOrder : (prev?.order ?? 0)
          if (prev) {
            prev.rate = addRat(prev.rate, rate)
            if (order > 0 && (prev.order === 0 || order < prev.order)) prev.order = order
          } else {
            l3Map.set(targetNode.id, {
              nodeId: targetNode.id,
              recipeId: targetProd.recipeId,
              recipeName: input.recipeNameById(targetProd.recipeId) ?? input.itemName(targetProd.mainItemId),
              mainItemId: targetProd.mainItemId,
              mainItemName: input.itemName(targetProd.mainItemId),
              order,
              rate,
            })
          }
        }
      } else if (tier === 3 || targetNode.kind === 'target-sink' || targetNode.kind === 'leftover-sink') {
        l4ExportH = addRat(l4ExportH, rate)
        if (targetNode.kind === 'target-sink') hydrogenExportFormal = true
      }
    } else if (edge.itemId === OIL_CYCLE_ITEMS.graphite) {
      if (targetNode.kind === 'production') {
        internalGraphiteDemand = addRat(internalGraphiteDemand, rate)
      } else if (targetNode.kind === 'target-sink' || targetNode.kind === 'leftover-sink') {
        l4ExportG = addRat(l4ExportG, rate)
      }
    }
  }

  const l3Consumers: OilCycleConsumerEntry[] = [...l3Map.values()]
    .sort((a, b) => (a.order || 9999) - (b.order || 9999) || a.recipeId - b.recipeId)
    .map(entry => ({
      ...entry,
      rateText: formatRatDisplay(entry.rate, input.fixedDecimals),
    }))

  // 汇总当前输入框展示的精确速率：激活状态下严格忠实反映 0（如氢出口=0 或煤矿=0），不误回弹为 30。
  const reqTargetG = input.targets.find(t => t.itemId === OIL_CYCLE_ITEMS.graphite)
  const reqTargetH = input.targets.find(t => t.itemId === OIL_CYCLE_ITEMS.hydrogen)
  const gRat = (reqTargetG ? parseExactOrNumber(reqTargetG.rateExact, reqTargetG.ratePerMinute) : null)
    ?? (l4ExportG.num > 0n ? l4ExportG : makeRat(60n, 1n))
  const hRat = active && controlMode === 'dual-target'
    ? ((reqTargetH ? parseExactOrNumber(reqTargetH.rateExact, reqTargetH.ratePerMinute) : null) ?? ZERO_RAT)
    : ((reqTargetH ? parseExactOrNumber(reqTargetH.rateExact, reqTargetH.ratePerMinute) : null)
      ?? (l4ExportH.num > 0n ? l4ExportH : makeRat(30n, 1n)))

  const rawOilEntry = plan?.rawInputs?.find(r => r.itemId === (route === 'crude' ? OIL_CYCLE_ITEMS.crudeOil : OIL_CYCLE_ITEMS.refinedOil))
  const rawCoalEntry = plan?.rawInputs?.find(r => r.itemId === OIL_CYCLE_ITEMS.coal)
  const activeOilFS = route === 'crude' ? fsCrude : fsRefined
  const oilRat = (activeOilFS ? parseExactOrNumber(activeOilFS.rateExact, activeOilFS.ratePerMinute) : null)
    ?? (rawOilEntry ? parseExactOrNumber(rawOilEntry.exact, rawOilEntry.ratePerMinute) : null)
    ?? makeRat(30n, 1n)
  const coalRat = active && controlMode === 'forward-supply'
    ? ((fsCoal ? parseExactOrNumber(fsCoal.rateExact, fsCoal.ratePerMinute) : null) ?? ZERO_RAT)
    : ((fsCoal ? parseExactOrNumber(fsCoal.rateExact, fsCoal.ratePerMinute) : null)
      ?? (rawCoalEntry ? parseExactOrNumber(rawCoalEntry.exact, rawCoalEntry.ratePerMinute) : null)
      ?? makeRat(30n, 1n))

  const exactTextOrUndef = (r: BigRat): string | undefined => (r.den !== 1n ? ratToExactInputText(r) : undefined)
  const plasmaExtraMultiplier = plasmaExtraRatioOf(input.overrideForRecipe(OIL_CYCLE_RECIPES.plasmaRefining))
  const feasibility = evaluateOilCycleFeasibility(
    route,
    controlMode,
    {graphite: gRat, hydrogen: hRat, oilSupply: oilRat, coalSupply: coalRat},
    {hydrogen: l3TotalH, graphite: internalGraphiteDemand},
    plasmaExtraMultiplier,
    input.fixedDecimals,
  )

  return {
    supported,
    active,
    route,
    controlMode,
    graphiteRate: ratToNumber(gRat),
    graphiteExact: reqTargetG?.rateExact ?? exactTextOrUndef(gRat),
    hydrogenRate: ratToNumber(hRat),
    hydrogenExact: reqTargetH?.rateExact ?? exactTextOrUndef(hRat),
    oilSupplyRate: ratToNumber(oilRat),
    oilSupplyExact: activeOilFS?.rateExact ?? exactTextOrUndef(oilRat),
    coalSupplyRate: ratToNumber(coalRat),
    coalSupplyExact: fsCoal?.rateExact ?? exactTextOrUndef(coalRat),
    plasmaExtraMultiplier,
    machines: {
      plasma: prodByRecipe.get(OIL_CYCLE_RECIPES.plasmaRefining)?.machineCount ?? 0,
      reforming: prodByRecipe.get(OIL_CYCLE_RECIPES.reformingRefine)?.machineCount ?? 0,
      cracking: prodByRecipe.get(OIL_CYCLE_RECIPES.xrayCracking)?.machineCount ?? 0,
    },
    feasibility,
    layers: {
      l1Recycles,
      l2ReformingH,
      l2ReformingHText: formatRatDisplay(l2ReformingH, input.fixedDecimals),
      l3Consumers,
      l3TotalH,
      l3TotalHText: formatRatDisplay(l3TotalH, input.fixedDecimals),
      internalGraphiteDemand,
      l4ExportH,
      l4ExportHText: formatRatDisplay(l4ExportH, input.fixedDecimals),
      l4ExportG,
      l4ExportGText: formatRatDisplay(l4ExportG, input.fixedDecimals),
      hydrogenExportFormal,
    },
  }
}

/** 将可选数值或分数文本转为精确输入速率（默认 fallback）。 */
export function resolveRateInput(exactText: string | undefined, numeric: number | undefined, fallback: number): {rate: number; rateExact?: string; rat: BigRat} {
  const parsed = parseExactText(exactText) ?? parseExactOrNumber(undefined, numeric) ?? parseExactOrNumber(undefined, fallback) ?? ONE_RAT
  return {
    rate: ratToNumber(parsed),
    rateExact: exactText?.trim() ? ratToExactInputText(parsed) : (parsed.den !== 1n ? ratToExactInputText(parsed) : undefined),
    rat: parsed,
  }
}
