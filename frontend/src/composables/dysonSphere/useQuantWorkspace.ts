import {computed, h, onActivated, onBeforeUnmount, onDeactivated, onMounted, reactive, ref, shallowRef, watch, type UnwrapNestedRefs} from 'vue'
import {useDialog, useMessage} from 'naive-ui'
import {useRoute, useRouter} from 'vue-router'
import {build, factorycontract, quant} from '../../../wailsjs/go/models'
import {ClipboardSetText} from '../../../wailsjs/runtime/runtime'
import {FactoryError, decodeFactoryWorkspaceCode, describeFactoryDataset, encodeFactoryWorkspaceCode, exportFactoryBlueprint, generateFactory, inspectFactoryBlueprint, isWorkspacePlanCode, listFactoryDatasets, renameFactoryBlueprint, solveFactory, type FactoryFailure} from '../../pages/services/dysonSphere/factory'
import GenerationError from '../../components/dysonSphere/factory/generation-error.vue'
import {enableGeneratedEnvironmentBlueprint, getEnvironmentBlueprintDetail, saveGeneratedEnvironmentBlueprint} from '../../pages/services/dysonSphere/environment'
import {requestBlueprintLibrary} from '../../pages/services/dysonSphere/blueprint-navigation'
import {createFrameCoalescer} from '../../utils/frame-coalescer'
import {buildFactoryLayoutRequest} from '../../pages/services/dysonSphere/factory-layout'
import {addRat, compareRat, divRat, downstreamRecipesFor, estimateDownstreamUnit, exactToInputText, formatExactDecimalDisplay, isPositiveExactValue, makeRat, mulRat, ONE_RAT, parseExactNumber, parseExactOrNumber, parseExactText, ratToExactInputText, ratToExactNumberLike, ratToNumber, subRat, toExactInputText, type DownstreamRecipeOption, type DownstreamUnitRates} from '../../pages/services/dysonSphere/factory-exact'
import {analyzeOilHydrogenCycle, computeActiveLocalDeliverableItems, extractCascadeChecks, normalizeDeliverItemIds, OIL_CYCLE_ITEMS, OIL_CYCLE_RECIPES, resolveRateInput, supportsOilHydrogenCycle, type OilCycleApplyParams} from '../../pages/services/dysonSphere/factory-oil-cycle'
import type {FlowNodeOverlay} from '../../pages/services/dysonSphere/factory-graph'
import {BLUEPRINT_PREVIEW_BUILDING_LIMIT} from '../../pages/services/dysonSphere/blueprint-preview-host'
import type {FactoryGenerationProgress} from '../../types/factory-progress'
import {generationDebugOptions} from './useGenerationTimeline'
import {algorithmFollow, algorithmFollowKey} from './useAlgorithmFeed'

// 职责：定义立体预览协调契约；使用：页面把 BlueprintViewerPanel 暴露的方法注册进来。
export interface FactoryPreviewApi {
  beginPreview(): void
  /** 只接受单候选单场景差量（页面转发层已按获选候选过滤、重写对象 ID 并剥离候选字段）；v4 多候选过滤不在本层。 */
  applyPreviewDelta(event: FactoryGenerationProgress): boolean
  commitPreview(blueprint: string): unknown
  discardPreview(): void
  /** 内部 viewer 实例是否就绪；未就绪时增量预览调用全部静默失败，应回退静态预览链路 */
  isReady(): boolean
}

type RecipeOverride = {building: number; increasePoints: number; productionMode: number}
type GlobalSprayMode = 0 | 1 | 2
export const sprayTiers = [
  {label: '1 点', value: 1, icon: '增产剂 Mk.I'},
  {label: '2 点', value: 2, icon: '增产剂 Mk.II'},
  {label: '4 点', value: 4, icon: '增产剂 Mk.III'},
] as const
export type WorkspaceTarget = {key: number; itemId: number | null; ratePerMinute: number | null; rateExact?: string}
export type WorkspaceFixedSupply = {key: number; itemId: number; ratePerMinute: number; rateExact?: string; mode: 'exact' | 'cap'}
// AiPlanSettings 职责：AI 从自然语言提取的可选偏好；使用：applyAiPlan 回填布局与喷涂；边界：缺省字段沿用工作区当前值。
export interface AiPlanSettings {
  proliferator?: string
  proliferatorPoints?: number
  beltLv?: number
  inserterLv?: number
  stackLabs?: number
  density?: string
}
// AiPlanSuggestion 职责：AI 规划器回填的目标/外供/偏好/交付优化；使用：applyAiPlan。
export interface AiPlanSuggestion {
  targets: {itemId: number; ratePerMinute: number; rateExact?: string}[]
  supplies: {itemId: number; ratePerMinute: number; mode?: 'exact' | 'cap'; rateExact?: string}[]
  settings?: AiPlanSettings
  // 上下游产出优化：持续过剩的副产物由后端自动设为交付目标。
  deliverItemIds?: number[]
  // 不限量外供（未写数量）：对应工作区的“外部供给”标记。
  externalNames?: string[]
}
export type WorkspacePinnedRecipe = {key: number; recipeId: number; mainItemId: number; machineCount?: number; ratePerMinute?: number; rateExact?: string; deliverProduct?: boolean}
export type WorkspaceExtension = {key: number; recipeId: number; mainItemId: number; consumeItemId?: number; role: 'forward' | 'consume' | 'cycle'; deliverProduct: boolean}
export interface PartialConsumeSpec {
  mode: 'machines' | 'consumeRate'
  machineCount?: number
  consumeRateText?: string
  reduceExplicitTarget?: boolean
}
type ExportSnapshot = {code: string; name: string; revision: number; generated: build.Result | null}
export type PreviewState = 'idle' | 'loading' | 'ready' | 'stale' | 'error' | 'empty'

// 职责：工作区输入、异步快照与只读回放；使用：生成器页面；边界：所有配方/蓝图计算只走本机 Go，前端仅组装请求和展示。
// 实时链路：参数变化 => 防抖自动量化 => 防抖提交新生成；后端取消旧任务并串行接替，旧响应不更新当前预览。
export const useQuantWorkspace = () => {
  const message = useMessage()
  const dialog = useDialog()
  const route = useRoute()
  const router = useRouter()
  const active = ref(true)
  const datasets = ref<quant.DatasetInfo[]>([])
  const datasetKey = ref('Vanilla')
  // 桥接返回的数据集和结果按快照整体替换，避免大型只读数组及精确数值被逐层代理。
  const detail = shallowRef<factorycontract.DatasetDetail | null>(null)
  const targets = ref<WorkspaceTarget[]>([{key: 1, itemId: 6001, ratePerMinute: 60}])
  let targetCounter = 1
  // =============== 混合驱动与向后扩展状态 ===============
  // 说明：支持定量原输入（吃满正推/配额补产）、锁定产线台数/速率、显式多配方/循环扩展，以及尚未接出下游的草稿原输入起点卡片。
  const fixedSupplies = ref<WorkspaceFixedSupply[]>([])
  const pinnedRecipes = ref<WorkspacePinnedRecipe[]>([])
  const extensions = ref<WorkspaceExtension[]>([])
  const deliverItemIds = ref<number[]>([])
  const seedInputs = ref<WorkspaceFixedSupply[]>([])
  const itemRecipeChoices = reactive<Record<string, number>>({})
  const recipeOverrides = reactive<Record<number, RecipeOverride>>({})
  const machinePreference = reactive<Record<number, number>>({})
  const mineralized = ref<string[]>([])

  // =============== 工作区请求撤销 / 重做 ===============
  // 说明：仅对量化请求层参数做轻量快照，支持画布扩展、切换设备/喷涂、锁台数、外供与多级交付等操作一键 Ctrl+Z 撤回。
  // 边界：数据集切换或导入反算清空历史；同一复合原子操作通过 withUndo 合并为单步历史。
  interface QuantRequestSnapshot {
    targets: WorkspaceTarget[]
    fixedSupplies: WorkspaceFixedSupply[]
    pinnedRecipes: WorkspacePinnedRecipe[]
    extensions: WorkspaceExtension[]
    deliverItemIds: number[]
    seedInputs: WorkspaceFixedSupply[]
    itemRecipeChoices: Record<string, number>
    recipeOverrides: Record<number, RecipeOverride>
    machinePreference: Record<number, number>
    mineralized: string[]
  }
  const undoStack = ref<QuantRequestSnapshot[]>([])
  const redoStack = ref<QuantRequestSnapshot[]>([])
  let undoDepth = 0
  const captureRequestSnapshot = (): QuantRequestSnapshot => ({
    targets: targets.value.map(item => ({...item})),
    fixedSupplies: fixedSupplies.value.map(item => ({...item})),
    pinnedRecipes: pinnedRecipes.value.map(item => ({...item})),
    extensions: extensions.value.map(item => ({...item})),
    deliverItemIds: [...deliverItemIds.value],
    seedInputs: seedInputs.value.map(item => ({...item})),
    itemRecipeChoices: {...itemRecipeChoices},
    recipeOverrides: Object.fromEntries(Object.entries(recipeOverrides).map(([k, v]) => [Number(k), {...v}])),
    machinePreference: {...machinePreference},
    mineralized: [...mineralized.value],
  })
  const applyRequestSnapshot = (snap: QuantRequestSnapshot): void => {
    targets.value = snap.targets.map(item => ({...item}))
    fixedSupplies.value = snap.fixedSupplies.map(item => ({...item}))
    pinnedRecipes.value = snap.pinnedRecipes.map(item => ({...item}))
    extensions.value = snap.extensions.map(item => ({...item}))
    deliverItemIds.value = [...snap.deliverItemIds]
    seedInputs.value = snap.seedInputs.map(item => ({...item}))
    Object.keys(itemRecipeChoices).forEach(key => delete itemRecipeChoices[key])
    Object.assign(itemRecipeChoices, snap.itemRecipeChoices)
    Object.keys(recipeOverrides).forEach(key => delete recipeOverrides[Number(key)])
    for (const [k, v] of Object.entries(snap.recipeOverrides)) recipeOverrides[Number(k)] = {...v}
    Object.keys(machinePreference).forEach(key => delete machinePreference[Number(key)])
    Object.assign(machinePreference, snap.machinePreference)
    mineralized.value = [...snap.mineralized]
    if (!targets.value.length && !fixedSupplies.value.length && !pinnedRecipes.value.length) {
      plan.value = null
      solvedSignature.value = ''
      error.value = null
    }
  }
  const clearHistory = (): void => {
    undoStack.value = []
    redoStack.value = []
  }
  const withUndo = (fn: () => void): void => {
    if (undoDepth > 0) {
      fn()
      return
    }
    const before = captureRequestSnapshot()
    const beforeKey = JSON.stringify(before)
    undoDepth++
    try {
      fn()
    } finally {
      undoDepth--
    }
    if (JSON.stringify(captureRequestSnapshot()) !== beforeKey) {
      undoStack.value.push(before)
      if (undoStack.value.length > 40) undoStack.value.shift()
      redoStack.value = []
    }
  }
  const canUndo = computed(() => undoStack.value.length > 0)
  const canRedo = computed(() => redoStack.value.length > 0)
  const undo = (): void => {
    const snap = undoStack.value.pop()
    if (!snap) return
    redoStack.value.push(captureRequestSnapshot())
    applyRequestSnapshot(snap)
  }
  const redo = (): void => {
    const snap = redoStack.value.pop()
    if (!snap) return
    undoStack.value.push(captureRequestSnapshot())
    applyRequestSnapshot(snap)
  }
  const fixedNum = ref<number | null>(2)
  const sprayItself = ref(false)
  const spaceCost = ref<number | null>(1)
  const powerCost = ref<number | null>(0)
  const mode = ref(1)
  // =============== 密度与规则版本 ===============
  // 密度只使几何结果失效，不重新量化；规则版本来自后端，切换模式保留密度选项。
  const density = ref<'standard' | 'dense'>('standard')
  // 建造地区由后端提供合法选项；只影响几何请求，保留普通模式原有球面和量化设置。
  const denseLatitudeZone = ref('equator')
  // 蓝图名称：默认按目标自动生成（如「电磁矩阵 60 + 能量矩阵 60」）；用户手动修改后保持手动值，清空即恢复自动。
  const customName = ref('')
  const layout = reactive({beltLv: 1, inserterLv: 1, maxLays: 3, maxMachineInALine: 15, blockWidthLimit: 50, mergeType: 2, needPower: true, enableFlowMonitor: false, enableIntermediateBuffer: false, requestStationWarpers: false, stationInputPilerLevel: 1, useMixed: false, mix2: false, needCoaterNet: false})
  const surfaceLayout = reactive({mode: 'autoTropic', gridSegment: 200, latitudeGridIndex: 0, expandAdjacent: true})
  const plan = shallowRef<quant.Result | null>(null)
  const generated = shallowRef<build.Result | null>(null)
  // 保留生成时的规范图供旧结果诊断使用，避免新量化计划把旧端点误标为其它产线。
  const generatedFlowGraph = shallowRef<quant.FlowGraph | null>(null)
  const inspection = shallowRef<factorycontract.Inspection | null>(null)
  const code = ref('')
  const replay = ref(false)
  const loadingDataset = ref(false)
  const solving = ref(false)
  const generating = ref(false)
  const generationTaskId = ref('')
  // 失败后即使用户关闭错误提示，旧串仍属于上一次成功结果，导出必须再次确认。
  const generationFailed = ref(false)
  const generationProgress = ref('')
  const progressWriter = createFrameCoalescer<string>(text => { generationProgress.value = text })
  const importing = ref(false)
  const saving = ref(false)
  const error = ref<(FactoryFailure & {source?: 'generation'}) | null>(null)
  const previewState = ref<PreviewState>('idle')
  const previewRevision = ref(0)
  const previewNotice = ref('')
  const showPreview = ref(true)
  // =============== 预览数量策略 ===============
  // 生成与导入统一重置状态，避免新蓝图继承旧结果的折叠状态或告警；阈值内含 10000 个建筑。
  const resetPreviewState = (buildingCount: number): void => {
    showPreview.value = buildingCount <= BLUEPRINT_PREVIEW_BUILDING_LIMIT
    previewState.value = buildingCount ? 'loading' : 'empty'
    previewNotice.value = showPreview.value ? '' : `建筑超过 ${BLUEPRINT_PREVIEW_BUILDING_LIMIT}，已折叠预览；可按需打开，不影响复制与导出`
  }

  const narrow = ref(false)
  // 选中建筑支持多个下标：节点点击时点亮该产线全部机器，预览点击时只点亮单台。
  const selectedBuildings = ref<number[]>([])
  const selectedProductions = ref<number[]>([])
  // 聚焦请求只由上半部分触发；用 revision 区分「同一栋建筑再次聚焦」。
  const focusIndex = ref<number | null>(null)
  const focusRevision = ref(0)
  const requestFocus = (index: number | undefined): void => {
    if (index === undefined || index < 0) return
    focusIndex.value = index
    focusRevision.value++
  }
  const importVisible = ref(false)
  const importText = ref('')
  const planCodeVisible = ref(false)
  const planCodeTab = ref<'export' | 'import'>('export')
  const planCodeText = ref('')
  const planCodeImportText = ref('')
  const planCodeEncoding = ref(false)
  const planCodeDecoding = ref(false)
  const planCodeError = ref<FactoryFailure | null>(null)
  const sourceName = ref('导入的蓝图')
  const autoRun = ref(true)
  // 大方案人工确认闸门：AI 面板在规模过大时先暂停自动生成，等待用户选择“外供中间产物 / 拆出分厂 / 降低产量 / 仍然完整生成”。
  const autoGenerateHold = ref(false)
  const setAutoGenerateHold = (hold: boolean): void => {
    autoGenerateHold.value = hold
    if (hold) window.clearTimeout(generateTimer)
  }
  // =============== 蓝图联动开关（求解器 / 蓝图生成解耦） ===============
  // 说明：关闭时仅运行量化求解器，不调度后台蓝图生成也不占下层预览区；开启时自动与蓝图生成和预览联动。
  const blueprintEnabledKey = 'dsbox.quant.blueprintEnabled'
  const readBlueprintEnabled = (): boolean => {
    try { return localStorage.getItem(blueprintEnabledKey) !== '0' } catch { return true }
  }
  const blueprintEnabled = ref<boolean>(readBlueprintEnabled())
  const solvedSignature = ref('')
  const generatedSignature = ref('')
  const itemMap = computed(() => new Map((detail.value?.items ?? []).map(item => [item.id, item])))
  // 可合成目标集合：仅保留非原矿（type !== 1）且具备真实制造配方与设施的物品，排除无配方、原矿及纯外部采集/掉落项。
  const craftableItemIds = computed(() => {
    const products = new Set<number>()
    for (const recipe of detail.value?.recipes ?? []) {
      if (recipe.type === -1 || !(recipe.factories?.length)) continue
      for (const resultId of recipe.results ?? []) products.add(resultId)
    }
    const ids = new Set<number>()
    for (const item of detail.value?.items ?? []) {
      if (item.id > 0 && item.type !== 1 && products.has(item.id)) ids.add(item.id)
    }
    return ids
  })
  const itemOptions = computed(() => (detail.value?.items ?? []).filter(item => craftableItemIds.value.has(item.id)).map(item => ({label: item.name, value: item.id})))
  // 原输入候选集合：包含所有有效原矿（type === 1）与可合成中间产物，供画布左侧物品库切到「原输入」直接添加起点卡片。
  const inputItemOptions = computed(() => {
    const usedIds = new Set<number>()
    for (const recipe of detail.value?.recipes ?? []) {
      for (const id of recipe.items ?? []) usedIds.add(id)
      for (const id of recipe.results ?? []) usedIds.add(id)
    }
    return (detail.value?.items ?? []).filter(item => item.id > 0 && usedIds.has(item.id)).map(item => ({label: item.name, value: item.id, isRaw: item.type === 1}))
  })
  // 兼容导入反算可能带入的非标准产物（如石矿熔炼硅石）：仅保留当前已选值名称展示，不开放给其它目标新选。
  const targetOptionsFor = (currentId: number | null) => {
    if (!currentId || craftableItemIds.value.has(currentId) || !itemMap.value.has(currentId)) return itemOptions.value
    return [{label: itemName(currentId), value: currentId, disabled: true}, ...itemOptions.value]
  }
  // 自动球面布局固定使用默认量化精度与成本，不暴露平面优化参数；平面兼容模式仍可调节。
  const automaticSurface = computed(() => surfaceLayout.mode !== 'planar')
  const effectiveFixedNum = computed(() => automaticSurface.value ? 2 : fixedNum.value ?? 2)
  const requestSettings = computed(() => ({fixedNum: effectiveFixedNum.value, stackResearchLab: layout.maxLays || 3, proliferateItself: sprayItself.value, mineralizeList: Object.fromEntries(mineralized.value.map(value => [value, true]))}))
  const requestScheme = computed(() => ({itemRecipeChoices: {...itemRecipeChoices}, schemeForRecipe: (detail.value?.recipes ?? []).map((_recipe, index) => recipeOverrides[index] ?? {building: 0, productionMode: 0, increasePoints: 0}), costWeight: automaticSurface.value ? {space: 1, power: 0} : {space: spaceCost.value ?? 1, power: powerCost.value ?? 0}}))
  const serializeExactRate = (rateExact: string | undefined, ratePerMinute: number | null | undefined) => {
    const rat = parseExactOrNumber(rateExact, ratePerMinute)
    const exactText = rateExact?.trim() || (rat ? ratToExactInputText(rat) : toExactInputText(ratePerMinute))
    const numeric = ratePerMinute ?? (rat ? ratToNumber(rat) : 0)
    if (rat && exactText.length > 256) {
      return {
        ratePerMinute: ratToNumber(rat),
        exact: {numerator: rat.num.toString(), denominator: rat.den.toString(), decimal: ''},
      }
    }
    return {ratePerMinute: numeric, rateExact: exactText}
  }
  const requestFixedSupplies = computed(() => fixedSupplies.value.map(item => ({itemId: item.itemId, ...serializeExactRate(item.rateExact, item.ratePerMinute), mode: item.mode})))
  const requestPinnedRecipes = computed(() => pinnedRecipes.value.map(item => {
    const hasRate = Boolean(item.rateExact?.trim() || (item.ratePerMinute !== undefined && item.ratePerMinute > 0))
    const rateFields = hasRate ? serializeExactRate(item.rateExact, item.ratePerMinute) : {ratePerMinute: item.ratePerMinute, rateExact: undefined}
    return {
      recipeId: item.recipeId,
      mainItemId: item.mainItemId,
      machineCount: item.machineCount,
      machineCountExact: item.machineCount ? String(Math.round(item.machineCount)) : undefined,
      ...rateFields,
      deliverProduct: item.deliverProduct,
    }
  }))
  const requestExtensions = computed(() => extensions.value.map(item => ({recipeId: item.recipeId, mainItemId: item.mainItemId, consumeItemId: item.consumeItemId, role: item.role, deliverProduct: item.deliverProduct})))
  const requestDeliverItemIds = computed(() => normalizeDeliverItemIds(deliverItemIds.value))
  // 混带与旧供剂网络开关不再由工作台控制；请求保留 DTO 字段但固定为 false。
  const requestLayout = computed(() => buildFactoryLayoutRequest(layout, density.value === 'dense' || automaticSurface.value, mode.value))
  const denseLatitudeOptions = computed(() => detail.value?.densityLatitudeOptions ?? [])
  const denseLatitudeOption = computed(() => denseLatitudeOptions.value.find(option => option.value === denseLatitudeZone.value))
  const denseLatitudeError = computed(() => {
    if (density.value !== 'dense') return ''
    if (loadingDataset.value) return '正在读取建造位置，请等待数据集加载完成。'
    if (!detail.value) return '请先加载数据集，再选择超密度建造位置。'
    if (!denseLatitudeOptions.value.length) return '当前后端尚未提供建造位置选项。请重启应用或开发服务，再刷新页面。'
    return denseLatitudeOption.value ? '' : '当前建造位置不可用，请重新选择。'
  })
  // 超密度以选择的位置为放置基准，允许后端比较跨相邻纬带的完整矩形；最终已验证范围由结果说明。
  const requestSurfaceLayout = computed(() => density.value === 'dense'
    ? {mode: 'explicitTropic', gridSegment: 200, latitudeGridIndex: 0, expandAdjacent: true, latitudeZone: denseLatitudeZone.value}
    : {...surfaceLayout, mode: surfaceLayout.mode === 'explicitTropic' ? 'autoTropic' : surfaceLayout.mode})
  const querySignature = computed(() => JSON.stringify([datasetKey.value, targets.value.map(({itemId, ratePerMinute, rateExact}) => ({itemId, ratePerMinute, rateExact})), requestFixedSupplies.value, requestPinnedRecipes.value, requestExtensions.value, requestDeliverItemIds.value, requestSettings.value, requestScheme.value]))
  const generationSignature = computed(() => JSON.stringify([querySignature.value, mode.value, density.value, detail.value?.densityProfileVersion, requestLayout.value, requestSurfaceLayout.value]))
  const quantStale = computed(() => Boolean(plan.value && solvedSignature.value !== querySignature.value))
  const previewStale = computed(() => Boolean(code.value && !replay.value && (generatedSignature.value !== generationSignature.value || generating.value || generationFailed.value)))
  const expectedBuildings = computed(() => replay.value ? inspection.value?.summary.buildingCount ?? 0 : generated.value?.buildingCount ?? 0)
  const warnings = computed(() => replay.value ? inspection.value?.warnings ?? [] : [...(plan.value?.warnings ?? []), ...(generated.value?.warnings ?? [])])
  let datasetVersion = 0
  let initialized = false
  let importVersion = 0
  let encodeVersion = 0
  let solveVersion = 0
  let suppressDatasetWatch = false
  let disposed = false
  let media: MediaQueryList | null = null
  let solveTimer: number | undefined
  let generateTimer: number | undefined
  let generationObserver: AbortController | undefined
  const generationObservations = new Set<AbortController>()
  const stopGenerationObservations = (): void => {
    for (const observer of generationObservations) observer.abort()
    generationObservations.clear()
  }
  // =============== 增量预览协调 ===============
  // previewApi：页面注册的 Viewer 预览六动作；未注册时走旧的静态预览链路。
  let previewApi: FactoryPreviewApi | undefined
  // 当前任务 token：每个 generate 分配唯一 token，旧任务回调发现不匹配直接返回，不覆盖新画面。
  let currentTaskToken = 0
  // 页面卸载 / 切换任务时丢弃预览层的公共出口；页面侧也要自行清理（组件卸载），这里只兜底。
  const discardActivePreview = (): void => {
    if (previewApi) {
      try { previewApi.discardPreview() } catch { /* 预览层已释放 */ }
    }
  }
  // =============== 预览 API 注册 ===============
  const registerPreviewApi = (api: FactoryPreviewApi | undefined): void => {
    previewApi = api
    // 注册时若已有进行中的生成任务，立即丢弃旧预览（beginPreview 会在下一次 generate 调用时重新触发）。
    if (api && generating.value) {
      try { api.discardPreview() } catch { /* 忽略 */ }
    }
  }
  // 入库后的启用确认随工作区关闭，防止缓存页离开后仍接受启用操作或悬挂保存状态。
  let activationPrompt: {cancel: () => void; destroy: () => void} | undefined
  const closeActivationPrompt = (): void => {
    activationPrompt?.cancel()
    activationPrompt?.destroy()
    activationPrompt = undefined
  }
  const updateWidth = (): void => { narrow.value = media?.matches ?? false }
  // 生成操作在长结果列表下方；失败时就地保留详情，并弹窗通知，缓存页失活后不再打断其它页面。
  const report = (caught: unknown, source?: 'generation'): void => {
    const failure: FactoryFailure = caught instanceof FactoryError ? {code: caught.code, message: caught.message, suggestion: caught.suggestion, detail: caught.detail} : {code: 'REQUEST_FAILED', message: caught instanceof Error ? caught.message : String(caught)}
    error.value = {...failure, source}
    if (source === 'generation' && active.value && !disposed) {
      dialog.error({title: '蓝图生成失败', content: () => h(GenerationError, {failure}), positiveText: '知道了'})
    }
  }
  const number = (value: number | undefined): string => (value ?? 0).toLocaleString('zh-CN', {maximumFractionDigits: effectiveFixedNum.value})
  const formatExact = (exact: quant.ExactNumber | undefined, fallback?: number): string => formatExactDecimalDisplay(exact, fallback, effectiveFixedNum.value)
  const itemName = (id: number): string => itemMap.value.get(id)?.name ?? `物品 ${id}`
  // 按数据集索引稳定配方 ID、原数组位置与产物。重复 ID 延续首次匹配，多产物的选项顺序沿用数据集。
  const recipeIndex = computed(() => {
    const byId = new Map<number, {recipe: quant.Recipe; index: number}>()
    const byResult = new Map<number, quant.Recipe[]>()
    for (const [index, recipe] of (detail.value?.recipes ?? []).entries()) {
      if (!byId.has(recipe.id)) byId.set(recipe.id, {recipe, index})
      for (const id of new Set(recipe.results)) {
        const list = byResult.get(id)
        if (list) list.push(recipe)
        else byResult.set(id, [recipe])
      }
    }
    return {byId, byResult}
  })
  const recipeById = (recipeId: number): quant.Recipe | null => recipeIndex.value.byId.get(recipeId)?.recipe ?? null
  const recipeSlot = (recipe: quant.Recipe | null): number => recipe ? recipeIndex.value.byId.get(recipe.id)?.index ?? -1 : -1
  const recipeNameById = (recipeId: number): string | undefined => recipeById(recipeId)?.name
  // 自动名称：按目标物品与每分钟产量生成，无显式目标时按正算交付或定量原输入命名；多目标用「+」连接。
  // 去掉 Windows 文件名不允许的字符并限制 60 字，末尾不留空格或点号（与 Go safeWindowsName 规则一致）。
  const autoName = computed(() => {
    let parts = targets.value
      .filter(target => target.itemId && isPositiveExactValue(target.rateExact, target.ratePerMinute))
      .map(target => {
        const rat = parseExactOrNumber(target.rateExact, target.ratePerMinute)
        const exactObj = rat ? (ratToExactNumberLike(rat) as quant.ExactNumber) : undefined
        return `${itemName(target.itemId as number)} ${formatExact(exactObj, target.ratePerMinute ?? undefined)}`
      })
    if (!parts.length && !quantStale.value && plan.value?.targets?.length) {
      parts = plan.value.targets.map(target => `${itemName(target.itemId)} ${formatExact(target.exact, target.ratePerMinute)}`)
    }
    if (!parts.length && fixedSupplies.value.length) {
      parts = fixedSupplies.value.map(supply => {
        const rat = parseExactOrNumber(supply.rateExact, supply.ratePerMinute)
        const exactObj = rat ? (ratToExactNumberLike(rat) as quant.ExactNumber) : undefined
        return `${itemName(supply.itemId)} ${formatExact(exactObj, supply.ratePerMinute)}`
      })
    }
    if (!parts.length) return '量化产线'
    const text = parts.length > 3 ? `${parts.slice(0, 3).join(' + ')} 等 ${parts.length} 项` : parts.join(' + ')
    return `${text} 每分钟`.replace(/[<>:"/\\|?*]/g, '').slice(0, 60).replace(/[\s.]+$/, '')
  })
  // 选项 icon 为图鉴中文名：配方取首个产物，设备取设施本身，喷涂取对应等级增产剂；空串表示不显示图标。
  const name = computed<string>({get: () => customName.value.trim() || autoName.value, set: value => { customName.value = value === autoName.value ? '' : value }})
  const nameIsAuto = computed(() => !customName.value.trim())
  const recipeOptionsByItem = computed(() => new Map([...recipeIndex.value.byResult].map(([id, recipes]) => [
    id,
    recipes.map((recipe, index) => ({label: recipe.name, value: index + 1, icon: itemName(recipe.results[0] ?? id)})),
  ])))
  const recipeOptions = (id: number): {label: string; value: number; icon: string}[] => recipeOptionsByItem.value.get(id) ?? []
  const selectedRecipe = (id: number): quant.Recipe | null =>
    recipeIndex.value.byResult.get(id)?.[(itemRecipeChoices[itemName(id)] ?? 1) - 1] ?? null
  const overrideFor = (recipe: quant.Recipe | null): RecipeOverride => {
    const index = recipeSlot(recipe)
    return recipeOverrides[index] ?? {building: 0, productionMode: 0, increasePoints: 0}
  }
  const overrideForRecipe = (recipeId: number): RecipeOverride => overrideFor(recipeById(recipeId))
  // 按与 Go material_solver.go 一致的活跃配方闭包裁剪 deliverItemIds，消除任意编辑后残留的无效或外供物品声明。
  const pruneDeliverItemIds = (): void => {
    if (!deliverItemIds.value.length || !detail.value) return
    const valid = computeActiveLocalDeliverableItems(detail.value, {
      targets: targets.value,
      fixedSupplies: fixedSupplies.value,
      pinnedRecipes: pinnedRecipes.value,
      extensions: extensions.value,
      mineralized: mineralized.value,
      itemRecipeChoices,
      overrideForRecipe,
    })
    const next = normalizeDeliverItemIds(deliverItemIds.value.filter(id => valid.has(id)))
    if (next.length !== deliverItemIds.value.length || next.some((id, idx) => id !== deliverItemIds.value[idx])) {
      deliverItemIds.value = next
    }
  }
  const updateRecipe = (id: number, choice: number): void => withUndo(() => {
    itemRecipeChoices[itemName(id)] = choice
    pruneDeliverItemIds()
  })
  const updateOverride = (recipe: quant.Recipe | null, patch: Partial<RecipeOverride>): void => withUndo(() => {
    const index = recipeSlot(recipe)
    if (index >= 0) recipeOverrides[index] = {...overrideFor(recipe), ...patch}
  })
  const updateOverrideByRecipe = (recipeId: number, patch: Partial<RecipeOverride>): void => updateOverride(recipeById(recipeId), patch)
  const buildingOptions = (recipe: quant.Recipe | null): {label: string; value: number; icon: string}[] => (recipe?.factories ?? []).map((id, index) => ({label: itemName(id), value: index, icon: itemName(id)}))
  const buildingOptionsForRecipe = (recipeId: number) => buildingOptions(recipeById(recipeId))
  // 设备类型偏好：按配方类型（1 熔炼、2 化工、4 制造、15 矩阵）汇总可选设施，选中后写入该类型全部配方的设备序号；缺少该设施的配方保持原选择。
  const machineOptionsByType = computed(() => {
    const idsByType = new Map<number, Set<number>>()
    for (const recipe of detail.value?.recipes ?? []) {
      let ids = idsByType.get(recipe.type)
      if (!ids) {
        ids = new Set()
        idsByType.set(recipe.type, ids)
      }
      for (const id of recipe.factories) ids.add(id)
    }
    return new Map([...idsByType].map(([type, ids]) => [type, [...ids].map(id => {
      const label = itemName(id)
      return {label, value: id, icon: label}
    })]))
  })
  const machineChoices = (recipeType: number): {label: string; value: number; icon: string}[] => machineOptionsByType.value.get(recipeType) ?? []
  const selectedMachine = (recipeType: number): number | null => machinePreference[recipeType] ?? machineChoices(recipeType)[0]?.value ?? null
  const selectMachine = (recipeType: number, factoryId: number): void => withUndo(() => {
    machinePreference[recipeType] = factoryId
    detail.value?.recipes.forEach((recipe, index) => {
      const building = recipe.factories.indexOf(factoryId)
      if (recipe.type === recipeType && building >= 0) recipeOverrides[index] = {...(recipeOverrides[index] ?? {productionMode: 0, increasePoints: 0}), building}
    })
  })
  // 全局喷涂仅管理支持加速或额外产出的配方。能力位 1、2 分别对应这两种模式。
  const sprayRecipes = computed(() => (detail.value?.recipes ?? [])
    .map((recipe, index) => ({mask: recipe.proliferator, index}))
    .filter(({mask}) => mask & 3))
  const sprayAvailable = (mode: GlobalSprayMode): boolean => !loadingDataset.value && sprayRecipes.value.some(({mask}) => mode === 0 || (mask & mode) !== 0)
  const applicableSprayMode = (mask: number, mode: GlobalSprayMode) => (mask & mode) !== 0 ? mode : 0
  // 从逐配方设置反推高亮。后端将启用喷涂时的默认点数解释为 4；混合配置不对应全局档位。
  const selectedSpray = computed(() => {
    const sprayed = sprayRecipes.value.find(({index}) => recipeOverrides[index]?.productionMode)
    const first = sprayed && recipeOverrides[sprayed.index]
    const mode = first?.productionMode ?? 0
    if (mode !== 0 && mode !== 1 && mode !== 2) return null
    const points = mode ? first?.increasePoints || 4 : 0
    const matches = sprayRecipes.value.every(({mask, index}) => {
      const override = recipeOverrides[index]
      const actual = override?.productionMode ?? 0
      return actual === applicableSprayMode(mask, mode) && (!actual || (override.increasePoints || 4) === points)
    })
    return matches ? {mode, points} : null
  })
  // applySprayMode 职责：写入全部可喷涂配方的喷涂模式（不记撤销步）；使用：selectSpray 与 AI 回填复用。
  const applySprayMode = (mode: GlobalSprayMode, points: number): void => {
    if (!sprayAvailable(mode)) return
    for (const {mask, index} of sprayRecipes.value) {
      const productionMode = applicableSprayMode(mask, mode)
      const increasePoints = productionMode ? points : 0
      const current = recipeOverrides[index]
      if (current?.productionMode === productionMode && current.increasePoints === increasePoints) continue
      recipeOverrides[index] = {building: current?.building ?? 0, productionMode, increasePoints}
    }
  }
  const selectSpray = (mode: GlobalSprayMode, points: number): void => withUndo(() => applySprayMode(mode, points))
  const sprayModes = (recipe: quant.Recipe | null): {label: string; value: number; icon: string}[] => [{label: '不喷涂', value: 0, icon: ''}, ...[{label: '加速', value: 1, icon: '增产剂 Mk.III'}, {label: '额外产出', value: 2, icon: '增产剂 Mk.III'}, {label: '透镜', value: 3, icon: '引力透镜'}, {label: '分馏', value: 4, icon: '分馏塔'}].filter(value => Boolean((recipe?.proliferator ?? 0) & (1 << (value.value - 1))))]
  const sprayModesForRecipe = (recipeId: number) => sprayModes(recipeById(recipeId))
  const pointOptions = computed(() => [{label: '默认', value: 0, icon: ''}, ...sprayTiers])

  const loadDataset = async (keepImportVersion = false): Promise<void> => {
    const version = ++datasetVersion
    if (!keepImportVersion) importVersion++
    solveVersion++
    if (!keepImportVersion) importing.value = false
    solving.value = false
    loadingDataset.value = true
    try {
      const value = await describeFactoryDataset(datasetKey.value)
      if (version !== datasetVersion || disposed) return
      detail.value = value
      Object.keys(itemRecipeChoices).forEach(key => delete itemRecipeChoices[key])
      Object.keys(recipeOverrides).forEach(key => delete recipeOverrides[Number(key)])
      Object.keys(machinePreference).forEach(key => delete machinePreference[Number(key)])
      value.recipes.forEach((_recipe, index) => { recipeOverrides[index] = {building: 0, productionMode: 0, increasePoints: 0} })
      mineralized.value = []
      fixedSupplies.value = []
      pinnedRecipes.value = []
      extensions.value = []
      deliverItemIds.value = []
      seedInputs.value = []
      clearHistory()
      plan.value = null
    } catch (caught) { if (version === datasetVersion) report(caught) }
    finally { if (version === datasetVersion) loadingDataset.value = false }
  }
  const hasAnyDriver = computed(() => targets.value.length > 0 || fixedSupplies.value.length > 0 || pinnedRecipes.value.length > 0)
  const isValidInputRate = (rateExact: string | undefined, ratePerMinute: number | null | undefined, allowZero = false): boolean => {
    const rat = parseExactOrNumber(rateExact, ratePerMinute)
    return rat !== null && (allowZero ? rat.num >= 0n : rat.num > 0n)
  }
  const targetsReady = computed(() => {
    if (!hasAnyDriver.value) return false
    const targetsOk = targets.value.every(target => Boolean(target.itemId) && isValidInputRate(target.rateExact, target.ratePerMinute))
    const suppliesOk = fixedSupplies.value.every(item => item.itemId > 0 && isValidInputRate(item.rateExact, item.ratePerMinute, item.mode === 'cap'))
    const pinsOk = pinnedRecipes.value.every(item => item.recipeId > 0 && item.mainItemId > 0 && ((item.machineCount && item.machineCount > 0) || isValidInputRate(item.rateExact, item.ratePerMinute)))
    return targetsOk && suppliesOk && pinsOk
  })
  const buildSolveRequest = (): quant.Request => new quant.Request({
    dataset: datasetKey.value,
    targets: targets.value.map(target => ({itemId: target.itemId as number, ...serializeExactRate(target.rateExact, target.ratePerMinute)})),
    fixedSupplies: requestFixedSupplies.value.length ? requestFixedSupplies.value : undefined,
    pinnedRecipes: requestPinnedRecipes.value.length ? requestPinnedRecipes.value : undefined,
    extensions: requestExtensions.value.length ? requestExtensions.value : undefined,
    deliverItemIds: requestDeliverItemIds.value.length ? [...requestDeliverItemIds.value] : undefined,
    scheme: requestScheme.value,
    settings: requestSettings.value,
  })
  const calculate = async (): Promise<void> => {
    error.value = null
    if (!targetsReady.value) {
      if (!hasAnyDriver.value) { plan.value = null; solvedSignature.value = ''; return }
      error.value = {code: 'Q_E_BAD_REQUEST', message: '请为每个目标、定量原输入或锁定产线设置有效数值'}
      return
    }
    const signature = querySignature.value
    const version = ++solveVersion
    importVersion++
    const request = buildSolveRequest()
    solving.value = true
    try {
      const value = await solveFactory(request)
      if (disposed || version !== solveVersion || signature !== querySignature.value) return
      plan.value = value
      solvedSignature.value = signature
      replay.value = false
      inspection.value = null
      selectedBuildings.value = []
      selectedProductions.value = []
    } catch (caught) { if (version === solveVersion) report(caught) } finally { if (version === solveVersion) solving.value = false }
  }
  const toFailure = (caught: unknown): FactoryFailure =>
    caught instanceof FactoryError
      ? {code: caught.code, message: caught.message, suggestion: caught.suggestion, detail: caught.detail}
      : {code: 'REQUEST_FAILED', message: caught instanceof Error ? caught.message : String(caught)}

  const writeClipboardText = async (text: string): Promise<boolean> => {
    try {
      if (await ClipboardSetText(text)) return true
    } catch { /* 非桌面壳回退浏览器剪贴板 */ }
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      return true
    }
    return false
  }

  // =============== 方案编码导出与导入 ===============
  // 说明：仅由后端编码最小输入增量（DSBPLAN:1:...），导入时由后端校验并直接求解登记缓存，前端还原完整状态并跳过重复求解。
  const encodePlanCode = async (): Promise<string | null> => {
    const version = ++encodeVersion
    planCodeError.value = null
    if (!detail.value || loadingDataset.value) {
      planCodeError.value = {code: 'Q_E_DATASET', message: '数据集尚未就绪，请稍后再试'}
      return null
    }
    if (replay.value) {
      planCodeError.value = {code: 'Q_E_BAD_REQUEST', message: '当前处于导入蓝图回放模式，请先转为可编辑量化方案后再导出编码'}
      return null
    }
    if (!targetsReady.value) {
      planCodeError.value = {code: 'Q_E_BAD_REQUEST', message: '请先为目标、定量原输入或锁定产线设置有效数值'}
      return null
    }
    if (denseLatitudeError.value) {
      planCodeError.value = {code: 'GEN_E_DENSITY_REGION', message: denseLatitudeError.value}
      return null
    }
    planCodeEncoding.value = true
    try {
      const request = buildSolveRequest()
      const result = await encodeFactoryWorkspaceCode(new factorycontract.WorkspaceCodeEncodeRequest({
        name: customName.value.trim(),
        request,
        setting: requestLayout.value,
        surfaceLayout: requestSurfaceLayout.value,
        mode: mode.value,
        density: density.value,
      }))
      if (disposed || version !== encodeVersion) return null
      planCodeText.value = result.code
      return result.code
    } catch (caught) {
      if (version === encodeVersion) {
        planCodeText.value = ''
        planCodeError.value = toFailure(caught)
      }
      return null
    } finally {
      if (version === encodeVersion) planCodeEncoding.value = false
    }
  }

  const openPlanCodeModal = (tab: 'export' | 'import' = 'export'): void => {
    planCodeTab.value = tab
    planCodeError.value = null
    planCodeVisible.value = true
    if (tab === 'export') {
      planCodeText.value = ''
      void encodePlanCode()
    }
  }

  const copyPlanCode = async (): Promise<boolean> => {
    const text = planCodeText.value.trim()
    if (!text) return false
    try {
      if (!await writeClipboardText(text)) throw new Error('写入剪贴板失败')
      message.success('方案编码已复制，可直接分享给他人导入')
      return true
    } catch (caught) {
      planCodeError.value = toFailure(caught)
      return false
    }
  }

  const inferMachinePreferences = (): void => {
    Object.keys(machinePreference).forEach(key => delete machinePreference[Number(key)])
    for (const recipeType of [1, 2, 4, 15]) {
      const choices = machineChoices(recipeType).map(choice => choice.value)
      for (const factoryId of choices) {
        let matched = 0
        let consistent = true
        detail.value?.recipes.forEach((recipe, index) => {
          if (recipe.type !== recipeType) return
          const idx = recipe.factories.indexOf(factoryId)
          if (idx < 0) return
          matched++
          if ((recipeOverrides[index]?.building ?? 0) !== idx) consistent = false
        })
        if (matched > 0 && consistent) {
          machinePreference[recipeType] = factoryId
          break
        }
      }
    }
  }

  const restoreRateExact = (exact: quant.ExactNumber | undefined, rateExact: string | undefined): string | undefined =>
    exactToInputText(exact) ?? (rateExact?.trim() || undefined)

  const importPlanCode = async (rawText: string, source: 'plan-modal' | 'import-modal' = 'plan-modal'): Promise<boolean> => {
    const trimmed = rawText.trim()
    if (!trimmed) return false
    const version = ++importVersion
    solveVersion++
    solving.value = false
    window.clearTimeout(solveTimer)
    window.clearTimeout(generateTimer)
    planCodeError.value = null
    error.value = null
    planCodeDecoding.value = true
    importing.value = true
    try {
      const decoded = await decodeFactoryWorkspaceCode(trimmed)
      if (disposed || version !== importVersion) return false
      const targetDataset = decoded.request?.dataset || 'Vanilla'
      if (!detail.value || datasetKey.value !== targetDataset) {
        suppressDatasetWatch = true
        try {
          datasetKey.value = targetDataset
          await loadDataset(true)
        } finally {
          suppressDatasetWatch = false
        }
        if (disposed || version !== importVersion || !detail.value) return false
      }

      stopGenerationObservations()
      discardActivePreview()
      generationTaskId.value = ''
      generating.value = false
      progressWriter.cancel()
      generationProgress.value = ''

      const req = decoded.request
      targets.value = (req.targets ?? []).map(target => ({
        key: ++targetCounter,
        itemId: target.itemId,
        ratePerMinute: target.ratePerMinute,
        rateExact: restoreRateExact(target.exact, target.rateExact),
      }))
      fixedSupplies.value = (req.fixedSupplies ?? []).map(supply => ({
        key: ++targetCounter,
        itemId: supply.itemId,
        ratePerMinute: supply.ratePerMinute,
        rateExact: restoreRateExact(supply.exact, supply.rateExact),
        mode: supply.mode === 'cap' ? 'cap' : 'exact',
      }))
      pinnedRecipes.value = (req.pinnedRecipes ?? []).map(pin => {
        const rateExact = restoreRateExact(pin.exact, pin.rateExact)
        const hasRate = Boolean(rateExact || (pin.ratePerMinute && pin.ratePerMinute > 0))
        return {
          key: ++targetCounter,
          recipeId: pin.recipeId,
          mainItemId: pin.mainItemId,
          machineCount: pin.machineCount && pin.machineCount > 0 ? pin.machineCount : undefined,
          ratePerMinute: hasRate ? pin.ratePerMinute : undefined,
          rateExact,
          deliverProduct: pin.deliverProduct,
        }
      })
      extensions.value = (req.extensions ?? []).map(ext => ({
        key: ++targetCounter,
        recipeId: ext.recipeId,
        mainItemId: ext.mainItemId,
        consumeItemId: ext.consumeItemId || undefined,
        role: ext.role === 'consume' || ext.role === 'cycle' ? ext.role : 'forward',
        deliverProduct: Boolean(ext.deliverProduct),
      }))
      deliverItemIds.value = normalizeDeliverItemIds(req.deliverItemIds ?? decoded.plan?.deliverItemIds ?? [])
      seedInputs.value = []

      Object.keys(itemRecipeChoices).forEach(key => delete itemRecipeChoices[key])
      Object.assign(itemRecipeChoices, req.scheme?.itemRecipeChoices ?? {})
      Object.keys(recipeOverrides).forEach(key => delete recipeOverrides[Number(key)])
      const incomingSchemes = req.scheme?.schemeForRecipe ?? []
      detail.value.recipes.forEach((_recipe, index) => {
        const ov = incomingSchemes[index]
        recipeOverrides[index] = {
          building: ov?.building ?? 0,
          productionMode: ov?.productionMode ?? 0,
          increasePoints: ov?.increasePoints ?? 0,
        }
      })
      inferMachinePreferences()

      mineralized.value = Object.entries(req.settings?.mineralizeList ?? {})
        .filter(([, enabled]) => Boolean(enabled))
        .map(([itemName]) => itemName)
      fixedNum.value = req.settings?.fixedNum ?? 2
      sprayItself.value = Boolean(req.settings?.proliferateItself)
      spaceCost.value = req.scheme?.costWeight?.space ?? 1
      powerCost.value = req.scheme?.costWeight?.power ?? 0

      mode.value = decoded.mode >= 1 && decoded.mode <= 4 ? decoded.mode : 1
      density.value = decoded.density === 'dense' ? 'dense' : 'standard'
      layout.beltLv = decoded.setting?.beltLv ?? 1
      layout.inserterLv = decoded.setting?.inserterLv ?? 1
      layout.maxLays = decoded.setting?.maxLays || req.settings?.stackResearchLab || 3
      layout.maxMachineInALine = decoded.setting?.maxMachineInALine ?? 15
      layout.blockWidthLimit = decoded.setting?.blockWidthLimit ?? 50
      layout.mergeType = decoded.setting?.mergeType ?? 2
      layout.needPower = decoded.setting?.needPower ?? true
      layout.enableFlowMonitor = Boolean(decoded.setting?.enableFlowMonitor)
      layout.enableIntermediateBuffer = Boolean(decoded.setting?.enableIntermediateBuffer)
      layout.requestStationWarpers = Boolean(decoded.setting?.requestStationWarpers)
      layout.stationInputPilerLevel = decoded.setting?.stationInputPilerLevel ?? 1

      if (density.value === 'dense') {
        denseLatitudeZone.value = decoded.surfaceLayout?.latitudeZone || 'equator'
        surfaceLayout.mode = 'autoTropic'
        surfaceLayout.gridSegment = 200
        surfaceLayout.latitudeGridIndex = 0
        surfaceLayout.expandAdjacent = true
      } else {
        surfaceLayout.mode = decoded.surfaceLayout?.mode === 'planar' ? 'planar' : 'autoTropic'
        surfaceLayout.gridSegment = decoded.surfaceLayout?.gridSegment || 200
        surfaceLayout.latitudeGridIndex = decoded.surfaceLayout?.latitudeGridIndex ?? 0
        surfaceLayout.expandAdjacent = decoded.surfaceLayout?.expandAdjacent ?? true
      }

      customName.value = (decoded.name ?? '').trim()
      clearHistory()
      replay.value = false
      inspection.value = null
      generated.value = null
      generatedFlowGraph.value = null
      generationFailed.value = false
      generatedSignature.value = ''
      code.value = ''
      previewState.value = 'idle'
      previewNotice.value = ''
      showPreview.value = true
      selectedBuildings.value = []
      selectedProductions.value = []

      // 直接挂接后端解码并登记到可信缓存的求解结果，并对齐签名跳过重复 Solve。
      plan.value = decoded.plan
      solvedSignature.value = querySignature.value
      scheduleGenerate(150)

      planCodeVisible.value = false
      importVisible.value = false
      planCodeImportText.value = ''
      importText.value = ''
      message.success('已导入方案编码并完成量化解析')
      return true
    } catch (caught) {
      if (version === importVersion) {
        const failure = toFailure(caught)
        if (source === 'plan-modal') planCodeError.value = failure
        else error.value = failure
      }
      return false
    } finally {
      if (version === importVersion) {
        planCodeDecoding.value = false
        importing.value = false
      }
    }
  }

  const exportWorkspace = (): void => { openPlanCodeModal('export') }
  const generate = async (): Promise<void> => {
    if (!plan.value || quantStale.value) return
    if (!blueprintEnabled.value) blueprintEnabled.value = true
    // 中止旧任务：前端立即停止观察，不等后端 Go 结束；旧任务的迟到回调因 token 不匹配直接返回。
    stopGenerationObservations()
    // 每个任务分配独立 token，旧回调发现自己不是当前任务就什么都不做。
    const taskToken = ++currentTaskToken
    error.value = null
    const signature = generationSignature.value
    const sourcePlan = plan.value
    const source = plan.value.planId
    generating.value = true
    generationProgress.value = '正在校验生成参数'
    const observer = new AbortController()
    generationObserver = observer
    generationObservations.add(observer)
    // 预览差量：调试面板显式开启，或算法可视化正在跟随（已确认无法提供完整过程快照的模式与密度组合除外）
    const debugDeltas = generationDebugOptions.debugMode && generationDebugOptions.emitPreviewDeltas
    const followKey = algorithmFollowKey(mode.value, density.value)
    const followDeltas = algorithmFollow.active && !algorithmFollow.unsupported.has(followKey)
    const viewerReady = Boolean(previewApi?.isReady() && active.value && showPreview.value)
    const wantDeltas = debugDeltas || followDeltas || (viewerReady && !algorithmFollow.unsupported.has(followKey))
    // 协议版本与差量发射同源：只要本次请求要推进蓝图过程预览（调试差量或算法可视化跟随），就必须请求 v4。
    // v3 的多候选共用同一预览通知器，差量是"每个候选依次全量替换"的合并流，蓝图无法只留一个候选。
    // 阶段事件每秒可达数十条：只保留最新文案，每帧写入一次响应式状态
    progressWriter.cancel()
    const onProgress = (progress: FactoryGenerationProgress): void => {
      if (progress.taskId && progress.taskId !== generationTaskId.value) return
      if (disposed || generationObserver !== observer || signature !== generationSignature.value || plan.value?.planId !== source) return
      // 预览差量只负责画面更新，不能覆盖真实算法阶段或把候选开始误显示成整次任务状态。
      if (progress.kind && progress.kind !== 'phase' && progress.kind !== 'building-batch') return
      if (!progress.message) return
      if (progress.kind === 'building-batch' && progress.previewBatch) {
        const moduleName = progress.previewBatch.module.name || '共享设施'
        progressWriter.push(`${progress.message} · ${moduleName} ${progress.current}/${progress.total}`)
      } else {
        progressWriter.push(progress.total > 0 ? `${progress.message} · ${progress.current}/${progress.total}` : progress.message)
      }
    }
    const run = (emitPreviewDeltas: boolean): Promise<build.Result> => generateFactory(new build.Request({plan: sourcePlan, mode: mode.value, density: density.value, setting: requestLayout.value, surfaceLayout: requestSurfaceLayout.value, name: name.value, emitPreviewDeltas, previewProtocolVersion: emitPreviewDeltas ? 4 : 3, emitBlueprintProgress: emitPreviewDeltas ? false : undefined}), onProgress, observer.signal, taskId => { generationTaskId.value = taskId })
    // =============== 第一步：先开预览，再提交请求 ===============
    // 顺序不能颠倒——后端会在生成过程中陆续推 preview-delta，请求发出后开头的差量会在 beginPreview 前到达，漏掉会导致画面缺一块。
    // 生命周期与调试开关、协议版本解耦：viewer 就绪且本次请求会推进预览（v4 单候选过程）时，
    // 先 beginPreview 保存快照，成功时 commitPreview 原子替换，避免 code 变化触发全量重载闪白。
    const usePreviewLifecycle = viewerReady && wantDeltas
    try {
      if (denseLatitudeError.value) throw new FactoryError('GEN_E_DENSITY_REGION', denseLatitudeError.value)
      if (usePreviewLifecycle && previewApi) {
        try { previewApi.beginPreview() } catch { /* Viewer 未就绪或已释放：继续走旧链路 */ }
      }
      let result: build.Result
      try {
        result = await run(wantDeltas)
      } catch (caught) {
        // 过程预览不得改变生成成败：该组合缺少完整过程快照时记录并改为普通生成（v3、无差量）重试一次。
        // 之后同一模式/密度组合不再请求 v4，蓝图只剩 begin/commit 生命周期，无 delta 也不会闪白。
        const previewOnly = wantDeltas && caught instanceof FactoryError && caught.code === 'GEN_E_PROGRESS_PREVIEW'
        if (!previewOnly || disposed || generationObserver !== observer || observer.signal.aborted) throw caught
        algorithmFollow.unsupported.add(followKey)
        // 降级重试：先丢弃过程预览并恢复旧画面，避免整段重试期间停留在空场景；
        // 正式结果仍由下方 commitPreview 原子替换，成功后不会闪白，失败则由 catch 统一 discard。
        if (usePreviewLifecycle && previewApi) { try { previewApi.discardPreview() } catch { /* 忽略 */ } }
        result = await run(false)
      }
      if (disposed || generationObserver !== observer) return
      if (signature !== generationSignature.value || result.sourcePlanId !== source || plan.value?.planId !== source) { discardActivePreview(); if (active.value && !autoRun.value) message.warning('参数已变化，本次结果未替换预览，请重新量化或生成'); return }
      if (result.logisticsSummary && sourcePlan.flowGraph && result.logisticsSummary.flowGraphDigest !== sourcePlan.flowGraph.digest) throw new FactoryError('GEN_E_FLOW_MISMATCH', '生成物流摘要与量化物料图不一致，本次结果未替换预览。')
      if (result.densityReport?.requested !== density.value || result.densityReport?.profileVersion !== detail.value?.densityProfileVersion) throw new FactoryError('GEN_E_DENSITY_PROFILE', '生成规则或密度与当前工作区不一致，请刷新数据集后重新生成。')
      if (density.value === 'dense' && result.surfacePlan?.latitudeZone !== denseLatitudeZone.value) throw new FactoryError('GEN_E_DENSITY_REGION', '生成结果的建造地区与所选位置不一致，本次结果未替换预览。请重启应用或开发服务后重新生成。')
      // =============== 第三步：成功收尾 ===============
      generated.value = result
      generatedFlowGraph.value = sourcePlan.flowGraph ?? null
      generationFailed.value = false
      generatedSignature.value = signature
      replay.value = false
      selectedBuildings.value = []
      selectedProductions.value = []
      // 先置为 loading；commitPreview 成功后 emit('ready') 会置为 ready，失败则靠 code 变化触发的全量重载 emit ready
      resetPreviewState(result.buildingCount)
      if (usePreviewLifecycle && previewApi && showPreview.value) {
        // commitPreview 内部先建后换，不会闪白。commit 成功后预览层自动切换为正式场景，旧 temp 层被清掉。
        try { previewApi.commitPreview(result.blueprint) } catch { /* commit 失败不影响数据，只是画面回退到临时层 */ }
      }
      code.value = result.blueprint
      previewRevision.value++
    } catch (caught) {
      // =============== 第四步：失败 / 中止 → 丢弃预览层，保留上次成功画面 ===============
      if (usePreviewLifecycle && previewApi && currentTaskToken === taskToken) {
        try { previewApi.discardPreview() } catch { /* 忽略 */ }
      }
      if (caught instanceof FactoryError && caught.code === 'GEN_E_CANCELED') {
        if (generationObserver === observer && signature === generationSignature.value && !observer.signal.aborted) generationFailed.value = true
        return
      }
      if (!disposed && generationObserver === observer && signature === generationSignature.value && plan.value?.planId === source) { generationFailed.value = true; report(caught, 'generation') }
    } finally {
      if (generationObserver === observer) {
        generationObserver = undefined
        generating.value = false
        progressWriter.cancel()
        generationProgress.value = ''
      }
    }
  }
  const loadCode = async (text: string, title: string, version = ++importVersion): Promise<void> => {
    if (isWorkspacePlanCode(text)) {
      await importPlanCode(text, 'import-modal')
      return
    }
    const dataset = datasetKey.value
    solveVersion++
    solving.value = false
    error.value = null
    importing.value = true
    try {
      const value = await inspectFactoryBlueprint(text.trim().replace(/^\uFEFF/, ''), dataset)
      if (disposed || version !== importVersion || dataset !== datasetKey.value) return
      generationTaskId.value = ''
      discardActivePreview()
      inspection.value = value
      plan.value = null
      generated.value = null
      generatedFlowGraph.value = null
      generationFailed.value = false
      code.value = text.trim().replace(/^\uFEFF/, '')
      previewRevision.value++
      replay.value = true
      blueprintEnabled.value = true
      sourceName.value = title
      customName.value = title
      resetPreviewState(value.summary.buildingCount)
      selectedBuildings.value = []
      selectedProductions.value = []
      importVisible.value = false
    } catch (caught) { if (version === importVersion) report(caught) } finally { if (version === importVersion) importing.value = false }
  }
  const loadLibraryItem = async (itemId: string): Promise<void> => {
    const version = ++importVersion
    importing.value = true
    try { const value = await getEnvironmentBlueprintDetail(itemId); if (!disposed && version === importVersion) await loadCode(value.code, value.item.name, version) }
    catch (caught) { if (version === importVersion) { report(caught); importing.value = false } }
  }
  const importFile = async (file: File): Promise<void> => {
    if (file.size > 8 * 1024 * 1024) { error.value = {code: 'BP_E_TOO_LARGE', message: '文件超过 8 MiB，请拆分后导入'}; return }
    const content = await file.text()
    if (isWorkspacePlanCode(content)) {
      await importPlanCode(content, 'import-modal')
      return
    }
    await loadCode(content, file.name.replace(/\.[^.]+$/, ''))
  }
  const recalculateImport = (): void => {
    const positives = (inspection.value?.netRates ?? []).filter(value => isPositiveExactValue(value.exact, value.ratePerMinute))
    if (!positives.length) { error.value = {code: 'Q_E_BAD_REQUEST', message: '未识别出正的净产物，请手动添加目标'}; return }
    targets.value = positives.slice(0, 100).map(value => ({key: ++targetCounter, itemId: value.itemId, ratePerMinute: value.ratePerMinute, rateExact: exactToInputText(value.exact)}))
    fixedSupplies.value = []
    pinnedRecipes.value = []
    extensions.value = []
    deliverItemIds.value = []
    seedInputs.value = []
    clearHistory()
    customName.value = ''
    replay.value = false
    plan.value = null
    generatedSignature.value = ''
  }
  // 同一份生成快照复用产线绑定索引，选择产线时只读取对应建筑。
  const bindingByProduction = computed(() => {
    const bindings = new Map<number, NonNullable<build.Result['bindings']>[number]>()
    for (const binding of generated.value?.bindings ?? []) {
      if (!bindings.has(binding.productionIndex)) bindings.set(binding.productionIndex, binding)
    }
    return bindings
  })
  const selectProduction = (index: number): void => {
    if (previewStale.value || quantStale.value) return
    selectedProductions.value = [index]
    const binding = bindingByProduction.value.get(index)
    selectedBuildings.value = [...(binding?.machineIndices ?? [])]
    requestFocus(selectedBuildings.value[0])
  }
  const onBuildingSelect = ({index}: {index: number | null}): void => {
    if (previewStale.value || quantStale.value) return
    selectedBuildings.value = index === null ? [] : [index]
    selectedProductions.value = index === null ? [] : (generated.value?.bindings ?? []).filter(binding => binding.buildingIndices.includes(index)).map(binding => binding.productionIndex)
  }
  const onPreviewReady = ({buildingCount}: {buildingCount: number}): void => {
    previewState.value = previewStale.value ? 'stale' : buildingCount ? 'ready' : 'empty'
    if (buildingCount !== expectedBuildings.value) previewNotice.value = `预览识别 ${buildingCount} 个建筑，Go 结果 ${expectedBuildings.value} 个；导出仍以 Go 自检为准`
  }
  const onPreviewError = ({code: failureCode, message: text}: {code: string; message: string}): void => {
    previewNotice.value = text
    if (failureCode !== 'PREVIEW_E_LIMIT') previewState.value = 'error'
  }
  // 导出前确认旧结果并校验快照一致性；名称只在输出时更新编码，不触发布局重算或预览重载。
  const allowExport = async (): Promise<ExportSnapshot | null> => {
    if (!code.value) return null
    const snapshot: ExportSnapshot = {code: code.value, name: name.value || sourceName.value, revision: previewRevision.value, generated: generated.value}
    if (previewStale.value) {
      const confirmed = await new Promise<boolean>(resolve => {
        const reason = generationFailed.value ? '最近一次生成未成功' : generating.value ? '新结果仍在生成中' : '参数已经改变'
        dialog.warning({title: '导出上次结果', content: `${reason}，当前蓝图属于上一次成功生成结果。确认仍导出上次结果？`, positiveText: '导出上次结果', negativeText: '取消', onPositiveClick: () => resolve(true), onNegativeClick: () => resolve(false), onClose: () => resolve(false), onMaskClick: () => resolve(false)})
      })
      if (!confirmed) return null
    }
    let renamedCode: string
    try { renamedCode = await renameFactoryBlueprint(snapshot.code, snapshot.name) }
    catch (caught) { report(caught); return null }
    if (disposed) return null
    if (snapshot.revision !== previewRevision.value || snapshot.code !== code.value || snapshot.generated !== generated.value) {
      message.warning('准备导出期间蓝图结果已变化，已取消导出；请对当前结果重新确认。')
      return null
    }
    return {...snapshot, code: renamedCode}
  }
  const copy = async (): Promise<void> => {
    const snapshot = await allowExport()
    if (!snapshot) return
    try { if (!await ClipboardSetText(snapshot.code)) throw new Error('写入剪贴板失败'); message.success('蓝图编码已复制') } catch (caught) { report(caught) }
  }
  const download = async (): Promise<void> => {
    const snapshot = await allowExport()
    if (!snapshot) return
    try { const path = await exportFactoryBlueprint(snapshot.name, snapshot.code); if (path) message.success('蓝图文本已导出') }
    catch (caught) { report(caught) }
  }
  const save = async (): Promise<void> => {
    if (saving.value) return
    const snapshot = await allowExport()
    if (!snapshot || saving.value || disposed) return
    saving.value = true
    try {
      const result = await saveGeneratedEnvironmentBlueprint('', snapshot.name, snapshot.code)
      if (disposed || !active.value) return
      const savedBlueprint = result.blueprint
      if (!savedBlueprint?.id) {
        message.success(result.message)
        message.warning('未取得已保存蓝图的标识，请在蓝图库中启用。')
        return
      }
      const confirmed = await new Promise<boolean>(resolve => {
        const prompt = dialog.success({
          title: '已存入蓝图库',
          content: `是否立即启用蓝图「${savedBlueprint.name}」？启用后会同步到游戏蓝图目录，并覆盖同名蓝图。`,
          positiveText: '立即启用',
          negativeText: '暂不启用',
          onPositiveClick: () => resolve(true),
          onNegativeClick: () => resolve(false),
          onClose: () => resolve(false),
          onAfterLeave: () => resolve(false),
        })
        activationPrompt = {cancel: () => resolve(false), destroy: () => prompt.destroy()}
      })
      activationPrompt = undefined
      if (!confirmed || disposed || !active.value) return
      try {
        const enabled = await enableGeneratedEnvironmentBlueprint(savedBlueprint.id)
        if (!disposed) message.success(enabled.message)
      } catch (caught) {
        if (!disposed) message.error(`蓝图已保存，但启用失败：${caught instanceof Error ? caught.message : String(caught)}`)
      }
    }
    catch (caught) { if (!disposed) report(caught) } finally { saving.value = false }
  }
  // =============== 多目标分区 ===============
  // 说明：生成结果按目标划分分区；颜色按分区顺序固定，节点图、预览栏共用同一套，未生成时按量化归属推断。
  const zonePalette = ['#4cc2ff', '#3ee0b0', '#ffc15a', '#c58bff', '#ff8a65', '#7bd88f', '#f06292', '#90a4ae']
  const activeZone = ref<string | null>(null)
  const zones = computed(() => {
    const source = generated.value?.zones?.length && !previewStale.value ? generated.value.zones : null
    const list = source ?? (plan.value ? planZoneFallback(plan.value) : [])
    return list.map((zone, index) => ({key: zone.key, targetItemId: zone.targetItemId, productionIndices: zone.productionIndices ?? [], label: zone.targetItemId ? itemName(zone.targetItemId) : '共用中间产物', color: zone.key === 'shared' ? '#8a8fa3' : zonePalette[index % zonePalette.length]}))
  })
  const zoneOfProduction = computed(() => {
    const map = new Map<number, {key: string; color: string; label: string}>()
    for (const zone of zones.value) for (const index of zone.productionIndices) map.set(index, zone)
    return map
  })
  const focusZone = (key: string | null, focus = false): void => {
    activeZone.value = activeZone.value === key ? null : key
    const zone = zones.value.find(value => value.key === activeZone.value)
    if (!zone || previewStale.value || quantStale.value) return
    const binding = generated.value?.bindings?.find(value => zone.productionIndices.includes(value.productionIndex))
    selectedProductions.value = [...zone.productionIndices]
    selectedBuildings.value = binding?.machineIndices?.length ? [binding.machineIndices[0]] : []
    if (focus) requestFocus(selectedBuildings.value[0])
  }
  const targetFor = (id: number): WorkspaceTarget | undefined => targets.value.find(target => target.itemId === id)
  const setTargetRate = (id: number, rate: number): void => withUndo(() => {
    const target = targetFor(id)
    if (target) { target.ratePerMinute = rate; target.rateExact = undefined }
  })
  const canRemoveTarget = computed(() => targets.value.length > 1 || fixedSupplies.value.length > 0 || pinnedRecipes.value.length > 0)
  const removeTarget = (id: number): void => withUndo(() => {
    if (canRemoveTarget.value) {
      targets.value = targets.value.filter(target => target.itemId !== id)
      deliverItemIds.value = deliverItemIds.value.filter(item => item !== id)
      pruneDeliverItemIds()
    }
  })
  const setTargetItem = (targetKey: number, itemId: number | null): void => withUndo(() => {
    const target = targets.value.find(entry => entry.key === targetKey)
    if (!target) return
    target.itemId = itemId
    pruneDeliverItemIds()
  })
  const addTargetItem = (id: number, rate = 60, rateExact?: string): void => withUndo(() => {    // 若该物品曾被设为定量吃满原输入，转为显式交付目标前先移除冲突的 exact 原输入。
    if (fixedSupplies.value.some(item => item.itemId === id && item.mode === 'exact')) {
      fixedSupplies.value = fixedSupplies.value.filter(item => item.itemId !== id)
    }
    const deltaRat = parseExactOrNumber(rateExact, rate)
    const existing = targetFor(id)
    if (existing) {
      const prevRat = parseExactOrNumber(existing.rateExact, existing.ratePerMinute ?? 0)
      if (prevRat && deltaRat) {
        const total = addRat(prevRat, deltaRat)
        existing.rateExact = ratToExactInputText(total)
        existing.ratePerMinute = ratToNumber(total)
      } else {
        existing.ratePerMinute = (existing.ratePerMinute ?? 0) + rate
        existing.rateExact = undefined
      }
      return
    }
    if (targets.value.length < 100) {
      const exactText = rateExact?.trim() ? (deltaRat ? ratToExactInputText(deltaRat) : rateExact.trim()) : undefined
      const numericRate = deltaRat ? ratToNumber(deltaRat) : rate
      targets.value.push({key: ++targetCounter, itemId: id, ratePerMinute: numericRate, rateExact: exactText})
    }
  })

  // applyAiPlan 职责：用 AI 建议清空并回填目标/外供；使用：蓝图页 AI 面板确认后调用。
  // 边界：只操作请求层目标与外供，求解仍由现有 calculate 防抖触发；未命中物品由后端过滤，前端按 ID 落位。
  const applyAiPlan = (suggestion: AiPlanSuggestion): void => withUndo(() => {
    targets.value = []
    fixedSupplies.value = []
    pinnedRecipes.value = []
    extensions.value = []
    deliverItemIds.value = []
    seedInputs.value = []
    for (const target of suggestion.targets ?? []) {
      if (target.itemId > 0 && (target.ratePerMinute ?? 0) > 0) {
        targets.value.push({key: ++targetCounter, itemId: target.itemId, ratePerMinute: target.ratePerMinute, rateExact: target.rateExact})
      }
    }
    for (const supply of suggestion.supplies ?? []) {
      if (supply.itemId > 0 && (supply.ratePerMinute ?? 0) > 0) {
        const mode = supply.mode === 'cap' ? 'cap' : 'exact'
        fixedSupplies.value.push({key: ++targetCounter, itemId: supply.itemId, ratePerMinute: supply.ratePerMinute, rateExact: supply.rateExact, mode})
      }
    }
    // 不限量外供：未写数量的外供物品落到工作区“外部供给”标记。
    mineralized.value = [...new Set(suggestion.externalNames ?? [])]
    // 上下游产出优化：把持续过剩的副产物设为交付目标，避免阻塞产线。
    deliverItemIds.value = [...new Set(suggestion.deliverItemIds ?? [])]
    pruneDeliverItemIds()
    // 可选偏好：只在 AI 明确给出时覆盖工作区对应项，缺省保持用户当前设置。
    const preference = suggestion.settings
    if (preference) {
      if (preference.beltLv && preference.beltLv >= 1 && preference.beltLv <= 3) layout.beltLv = preference.beltLv
      if (preference.inserterLv && preference.inserterLv >= 1 && preference.inserterLv <= 3) layout.inserterLv = preference.inserterLv
      if (preference.stackLabs && preference.stackLabs >= 1 && preference.stackLabs <= 15) layout.maxLays = preference.stackLabs
      if (preference.density === 'standard' || preference.density === 'dense') density.value = preference.density
      if (preference.proliferator === 'none') {
        applySprayMode(0, 0)
      } else if (preference.proliferator === 'speed' || preference.proliferator === 'extra') {
        const points = preference.proliferatorPoints === 1 || preference.proliferatorPoints === 2 || preference.proliferatorPoints === 4 ? preference.proliferatorPoints : 4
        applySprayMode(preference.proliferator === 'speed' ? 1 : 2, points)
      }
    }
    plan.value = null
    solvedSignature.value = ''
    error.value = null
    // AI 全自动接管：确保实时模式与蓝图联动开启，回填后自动求解并生成蓝图。
    autoRun.value = true
    blueprintEnabled.value = true
    scheduleSolve()
  })
  const isExternal = (id: number): boolean => mineralized.value.includes(itemName(id))
  const toggleExternal = (id: number, external: boolean): void => withUndo(() => {
    const label = itemName(id)
    mineralized.value = external ? [...new Set([...mineralized.value, label])] : mineralized.value.filter(value => value !== label)
    if (!external) fixedSupplies.value = fixedSupplies.value.filter(item => item.itemId !== id)
    pruneDeliverItemIds()
  })
  const openLibrary = (): void => { requestBlueprintLibrary(); void router.push('/dysonSphere/environment') }
  const addTarget = (): void => withUndo(() => { if (targets.value.length < 100) targets.value.push({key: ++targetCounter, itemId: null, ratePerMinute: 60}) })
  const setExternal = (id: number | null): void => withUndo(() => {
    if (id && !mineralized.value.includes(itemName(id))) {
      mineralized.value.push(itemName(id))
      pruneDeliverItemIds()
    }
  })

  // =============== 定量原输入、锁定产线与右键向后扩展 ===============
  // 说明：统一维护卡片向后生长（目标接续、目标转原输入、分流双目标、吃满余量、锁定台数、过剩消化与油氢闭环）的原子状态切换。
  const fixedSupplyOf = (itemId: number): WorkspaceFixedSupply | undefined => fixedSupplies.value.find(item => item.itemId === itemId)
  const seedInputOf = (itemId: number): WorkspaceFixedSupply | undefined => seedInputs.value.find(item => item.itemId === itemId)
  const pinnedRecipeOf = (recipeId: number): WorkspacePinnedRecipe | undefined => pinnedRecipes.value.find(item => item.recipeId === recipeId)
  const isExtensionRecipe = (recipeId: number): boolean => extensions.value.some(item => item.recipeId === recipeId)
  // 扩展面板和检查器复用按物品查询的目录结果。更换数据集时整个缓存失效。
  const downstreamByItem = computed(() => {
    const dataset = detail.value
    const optionsByItem = new Map<number, DownstreamRecipeOption[]>()
    return (itemId: number): DownstreamRecipeOption[] => {
      const cached = optionsByItem.get(itemId)
      if (cached) return cached
      const options = downstreamRecipesFor(dataset, itemId, itemName)
      optionsByItem.set(itemId, options)
      return options
    }
  })
  const downstreamRecipes = (itemId: number): DownstreamRecipeOption[] => downstreamByItem.value(itemId)
  const estimateDownstream = (option: DownstreamRecipeOption): DownstreamUnitRates | null =>
    estimateDownstreamUnit(detail.value, option, overrideForRecipe(option.recipeId), itemName)

  const currentItemRate = (itemId: number): number => {
    const t = targetFor(itemId)
    if (t && isPositiveExactValue(t.rateExact, t.ratePerMinute)) return t.ratePerMinute ?? 0
    const pt = plan.value?.targets?.find(item => item.itemId === itemId)
    if (pt && isPositiveExactValue(pt.exact ?? pt.rateExact, pt.ratePerMinute)) return pt.ratePerMinute
    const fs = fixedSupplyOf(itemId) ?? seedInputOf(itemId)
    if (fs && isPositiveExactValue(fs.rateExact, fs.ratePerMinute)) return fs.ratePerMinute
    const raw = plan.value?.rawInputs?.find(item => item.itemId === itemId)
    if (raw && isPositiveExactValue(raw.exact, raw.ratePerMinute)) return raw.ratePerMinute
    const left = plan.value?.leftovers?.find(item => item.itemId === itemId)
    if (left && isPositiveExactValue(left.exact, left.ratePerMinute)) return left.ratePerMinute
    const prod = plan.value?.productions?.find(item => item.mainItemId === itemId)
    if (prod && isPositiveExactValue(prod.outputExact, prod.outputCount)) return prod.outputCount
    return 60
  }

  const currentItemExact = (itemId: number): string | undefined => {
    const t = targetFor(itemId)
    if (t && isPositiveExactValue(t.rateExact, t.ratePerMinute)) {
      const r = parseExactOrNumber(t.rateExact, t.ratePerMinute)
      return r ? ratToExactInputText(r) : t.rateExact
    }
    const pt = plan.value?.targets?.find(item => item.itemId === itemId)
    if (pt && isPositiveExactValue(pt.exact, pt.ratePerMinute)) {
      return exactToInputText(pt.exact) ?? (pt.rateExact?.trim() || undefined)
    }
    const fs = fixedSupplyOf(itemId) ?? seedInputOf(itemId)
    if (fs && isPositiveExactValue(fs.rateExact, fs.ratePerMinute)) {
      const r = parseExactOrNumber(fs.rateExact, fs.ratePerMinute)
      return r ? ratToExactInputText(r) : fs.rateExact
    }
    const raw = plan.value?.rawInputs?.find(item => item.itemId === itemId)
    if (raw && isPositiveExactValue(raw.exact, raw.ratePerMinute)) return exactToInputText(raw.exact)
    const left = plan.value?.leftovers?.find(item => item.itemId === itemId)
    if (left && isPositiveExactValue(left.exact, left.ratePerMinute)) return exactToInputText(left.exact)
    const prod = plan.value?.productions?.find(item => item.mainItemId === itemId)
    if (prod && isPositiveExactValue(prod.outputExact, prod.outputCount)) return exactToInputText(prod.outputExact)
    return undefined
  }

  const scaledDownstreamTarget = (sourceItemId: number, option: DownstreamRecipeOption): {rate: number; rateExact?: string} => {
    const sourceExact = currentItemExact(sourceItemId)
    const sourceRate = currentItemRate(sourceItemId)
    const sourceRat = parseExactOrNumber(sourceExact, sourceRate)
    const mainRat = parseExactOrNumber(undefined, option.mainNetCount)
    const consumeRat = parseExactOrNumber(undefined, option.consumeNetCount)
    if (sourceRat && mainRat && consumeRat && consumeRat.num > 0n) {
      const scaled = divRat(mulRat(sourceRat, mainRat), consumeRat)
      if (scaled && scaled.num > 0n) {
        return {rate: ratToNumber(scaled), rateExact: ratToExactInputText(scaled)}
      }
    }
    return {rate: Math.max(0.01, (sourceRate * option.mainNetCount) / option.consumeNetCount)}
  }

  const selectRecipeChoiceForItem = (itemId: number, recipeId: number): void => {
    const choices = (detail.value?.recipes ?? []).filter(recipe => recipe.results.includes(itemId))
    const idx = choices.findIndex(recipe => recipe.id === recipeId)
    if (idx === 0) delete itemRecipeChoices[itemName(itemId)]
    else if (idx > 0) itemRecipeChoices[itemName(itemId)] = idx + 1
  }

  const addSeedInput = (itemId: number, rate = 60, mode: 'exact' | 'cap' = 'exact', rateExact?: string): void => withUndo(() => {
    if (itemId <= 0) return
    const deltaRat = parseExactOrNumber(rateExact, rate)
    const addToSupply = (entry: WorkspaceFixedSupply): void => {
      const prevRat = parseExactOrNumber(entry.rateExact, entry.ratePerMinute)
      if (prevRat && deltaRat) {
        const total = addRat(prevRat, deltaRat)
        entry.rateExact = ratToExactInputText(total)
        entry.ratePerMinute = ratToNumber(total)
      } else {
        entry.ratePerMinute = entry.ratePerMinute + rate
        entry.rateExact = undefined
      }
    }
    const existingFixed = fixedSupplyOf(itemId)
    if (existingFixed) { addToSupply(existingFixed); return }
    const existingSeed = seedInputOf(itemId)
    if (existingSeed) { addToSupply(existingSeed); return }
    // 若该物品已经是当前方案的外部原料/输入，直接转为定量供给；否则作为待扩展的草稿原输入卡片放在画布上。
    const exactText = rateExact?.trim() ? (deltaRat ? ratToExactInputText(deltaRat) : rateExact.trim()) : undefined
    const numericRate = deltaRat ? ratToNumber(deltaRat) : rate
    const usedAsRaw = plan.value?.rawInputs?.some(item => item.itemId === itemId)
    if (usedAsRaw && mode === 'cap') {
      fixedSupplies.value.push({key: ++targetCounter, itemId, ratePerMinute: numericRate, rateExact: exactText, mode})
      return
    }
    if (seedInputs.value.length < 100) seedInputs.value.push({key: ++targetCounter, itemId, ratePerMinute: numericRate, rateExact: exactText, mode})
  })

  const updateSeedInput = (itemId: number, patch: Partial<Pick<WorkspaceFixedSupply, 'ratePerMinute' | 'mode'>>): void => withUndo(() => {
    const seed = seedInputOf(itemId)
    if (!seed) return
    if (patch.ratePerMinute !== undefined) { seed.ratePerMinute = patch.ratePerMinute; seed.rateExact = undefined }
    if (patch.mode !== undefined) seed.mode = patch.mode
  })

  const removeSeedInput = (itemId: number): void => withUndo(() => {
    seedInputs.value = seedInputs.value.filter(item => item.itemId !== itemId)
  })

  const setFixedSupply = (itemId: number, rate: number, mode: 'exact' | 'cap' = 'exact', rateExact?: string): void => withUndo(() => {
    if (mode === 'exact' && targetFor(itemId)) {
      message.warning(`「${itemName(itemId)}」当前是显式交付目标，请先通过「转为原输入」或移除该目标`)
      return
    }
    if (mode === 'exact') deliverItemIds.value = deliverItemIds.value.filter(item => item !== itemId)
    seedInputs.value = seedInputs.value.filter(item => item.itemId !== itemId)
    const exactRat = parseExactOrNumber(rateExact, rate)
    const exactText = rateExact?.trim() ? (exactRat ? ratToExactInputText(exactRat) : rateExact.trim()) : undefined
    const numericRate = exactRat ? ratToNumber(exactRat) : rate
    const existing = fixedSupplyOf(itemId)
    if (existing) {
      existing.ratePerMinute = numericRate
      existing.rateExact = exactText
      existing.mode = mode
      return
    }
    if (fixedSupplies.value.length < 100) fixedSupplies.value.push({key: ++targetCounter, itemId, ratePerMinute: numericRate, rateExact: exactText, mode})
  })

  const removeFixedSupply = (itemId: number): void => withUndo(() => {
    fixedSupplies.value = fixedSupplies.value.filter(item => item.itemId !== itemId)
    // 移除后若原方案没有任何目标或锁定产线，清理仅依赖该输入的孤立扩展配方与多级交付声明。
    if (!targets.value.length && !fixedSupplies.value.length && !pinnedRecipes.value.length) {
      extensions.value = []
      deliverItemIds.value = []
      plan.value = null
      solvedSignature.value = ''
      error.value = null
      return
    }
    pruneDeliverItemIds()
  })

  const pinRecipe = (recipeId: number, mainItemId: number, machineCount: number): void => withUndo(() => {
    const count = Math.max(1, Math.round(machineCount))
    const existing = pinnedRecipeOf(recipeId)
    if (existing) {
      existing.mainItemId = mainItemId
      existing.machineCount = count
      existing.ratePerMinute = undefined
      existing.rateExact = undefined
      return
    }
    if (pinnedRecipes.value.length < 100) pinnedRecipes.value.push({key: ++targetCounter, recipeId, mainItemId, machineCount: count})
  })

  const updatePinnedRecipe = (recipeId: number, machineCount: number): void => withUndo(() => {
    const existing = pinnedRecipeOf(recipeId)
    if (!existing) return
    existing.machineCount = Math.max(1, Math.round(machineCount))
    existing.ratePerMinute = undefined
    existing.rateExact = undefined
  })

  const unpinRecipe = (recipeId: number): void => withUndo(() => {
    pinnedRecipes.value = pinnedRecipes.value.filter(item => item.recipeId !== recipeId)
    if (!targets.value.length && !fixedSupplies.value.length && !pinnedRecipes.value.length) {
      extensions.value = []
      deliverItemIds.value = []
      plan.value = null
      solvedSignature.value = ''
      error.value = null
      return
    }
    pruneDeliverItemIds()
  })

  const removeExtension = (recipeId: number): void => withUndo(() => {
    const targetExt = extensions.value.find(item => item.recipeId === recipeId)
    extensions.value = extensions.value.filter(item => item.recipeId !== recipeId)
    // 若移除了整条正向链的唯一消费端，把孤立的定量原输入安全退回草稿原输入起点，避免无消费者报错。
    if (targetExt?.consumeItemId && !targets.value.length && !pinnedRecipes.value.length && !extensions.value.length) {
      const orphaned = fixedSupplyOf(targetExt.consumeItemId)
      if (orphaned) {
        fixedSupplies.value = fixedSupplies.value.filter(item => item.itemId !== orphaned.itemId)
        deliverItemIds.value = []
        if (!seedInputOf(orphaned.itemId)) seedInputs.value.push({key: ++targetCounter, itemId: orphaned.itemId, ratePerMinute: orphaned.ratePerMinute, rateExact: orphaned.rateExact, mode: orphaned.mode})
        plan.value = null
        solvedSignature.value = ''
        error.value = null
        return
      }
    }
    pruneDeliverItemIds()
  })

  const upsertExtension = (next: Omit<WorkspaceExtension, 'key'>): void => {
    const existing = extensions.value.find(item => item.recipeId === next.recipeId)
    if (existing) {
      existing.mainItemId = next.mainItemId
      if (next.consumeItemId !== undefined) existing.consumeItemId = next.consumeItemId
      existing.role = next.role
      existing.deliverProduct = next.deliverProduct
      return
    }
    if (extensions.value.length < 100) extensions.value.push({key: ++targetCounter, ...next})
  }

  // 模式 1：目标向后接续（需求倒推）—— 原目标降级为中间产线，新产物接续成为目标并按所选基准无损预填初始产量。
  // 边界：若上游已有产线以主产物或副产物形式联产新目标（如等离子精炼联产精炼油与氢，用户从氢接续重整精炼产精炼油），
  // 需同时用 consumeItemId 声明严格消化原目标（零剩余），避免 LP 直接用上游联产满足新目标而将刚选中的下游配方置零。
  const extendTargetContinue = (sourceItemId: number, option: DownstreamRecipeOption, rateOverride?: {rate: number; rateExact?: string}): void => withUndo(() => {
    const next = rateOverride ?? scaledDownstreamTarget(sourceItemId, option)
    targets.value = targets.value.filter(item => item.itemId !== sourceItemId)
    deliverItemIds.value = deliverItemIds.value.filter(item => item !== sourceItemId)
    const otherMainProducerExists = Boolean(plan.value?.productions?.some(p => p.mainItemId === option.mainItemId && p.recipeId !== option.recipeId))
    const otherCoProducerExists = Boolean(plan.value?.productions?.some(p => p.recipeId !== option.recipeId && (p.outputs ?? []).some(o => o.itemId === option.mainItemId)))
    if (!otherMainProducerExists) {
      selectRecipeChoiceForItem(option.mainItemId, option.recipeId)
    }
    if (otherMainProducerExists || otherCoProducerExists) {
      upsertExtension({
        recipeId: option.recipeId,
        mainItemId: option.mainItemId,
        consumeItemId: sourceItemId,
        role: option.suggestedRole,
        deliverProduct: false,
      })
    }
    addTargetItem(option.mainItemId, next.rate, next.rateExact)
  })

  // 模式 2：目标转为原输入并向后扩展（截断上游）—— 可选「定量原输入正向吃满」或「按需外供需求倒推」。
  const extendTargetAsInput = (sourceItemId: number, option: DownstreamRecipeOption, supplyMode: 'exact' | 'demand', rateOverride?: {rate: number; rateExact?: string}): void => withUndo(() => {
    const sourceRate = currentItemRate(sourceItemId)
    const sourceExact = currentItemExact(sourceItemId)
    const next = rateOverride ?? scaledDownstreamTarget(sourceItemId, option)
    targets.value = targets.value.filter(item => item.itemId !== sourceItemId)
    deliverItemIds.value = deliverItemIds.value.filter(item => item !== sourceItemId)
    seedInputs.value = seedInputs.value.filter(item => item.itemId !== sourceItemId)
    pinnedRecipes.value = pinnedRecipes.value.filter(item => item.mainItemId !== sourceItemId)
    extensions.value = extensions.value.filter(item => item.mainItemId !== sourceItemId)
    if (supplyMode === 'exact') {
      toggleExternal(sourceItemId, false)
      setFixedSupply(sourceItemId, sourceRate, 'exact', sourceExact)
      const hasTarget = Boolean(targetFor(option.mainItemId))
      upsertExtension({recipeId: option.recipeId, mainItemId: option.mainItemId, consumeItemId: sourceItemId, role: option.suggestedRole, deliverProduct: !hasTarget})
      return
    }
    fixedSupplies.value = fixedSupplies.value.filter(item => item.itemId !== sourceItemId)
    toggleExternal(sourceItemId, true)
    selectRecipeChoiceForItem(option.mainItemId, option.recipeId)
    addTargetItem(option.mainItemId, next.rate, next.rateExact)
  })

  // 模式 2 补充：将当前目标截断上游后作为原输入起点卡片暂留画布，方便继续挂载多个下游配方。
  const convertTargetToSeedInput = (sourceItemId: number): void => withUndo(() => {
    const sourceRate = currentItemRate(sourceItemId)
    const sourceExact = currentItemExact(sourceItemId)
    targets.value = targets.value.filter(item => item.itemId !== sourceItemId)
    deliverItemIds.value = deliverItemIds.value.filter(item => item !== sourceItemId)
    fixedSupplies.value = fixedSupplies.value.filter(item => item.itemId !== sourceItemId)
    pinnedRecipes.value = pinnedRecipes.value.filter(item => item.mainItemId !== sourceItemId)
    extensions.value = extensions.value.filter(item => item.mainItemId !== sourceItemId)
    toggleExternal(sourceItemId, false)
    if (!seedInputOf(sourceItemId)) seedInputs.value.push({key: ++targetCounter, itemId: sourceItemId, ratePerMinute: sourceRate, rateExact: sourceExact, mode: 'exact'})
    if (!hasAnyDriver.value) {
      deliverItemIds.value = []
      plan.value = null
      solvedSignature.value = ''
      error.value = null
      return
    }
    pruneDeliverItemIds()
  })

  // 模式 3A：分流追加新目标 —— 保留现有目标不动，向下游分叉新增一个目标（支持按吃满余量 / 下游 1 台 / 等量 / 自定义速率无损构造）。
  const extendBranchTarget = (sourceItemId: number, option: DownstreamRecipeOption, rateOverride?: {rate: number; rateExact?: string}): void => withUndo(() => {
    const next = rateOverride ?? scaledDownstreamTarget(sourceItemId, option)
    const otherProducerExists = plan.value?.productions?.some(p => p.mainItemId === option.mainItemId && p.recipeId !== option.recipeId)
    if (otherProducerExists) {
      upsertExtension({recipeId: option.recipeId, mainItemId: option.mainItemId, role: option.suggestedRole, deliverProduct: false})
    } else {
      selectRecipeChoiceForItem(option.mainItemId, option.recipeId)
    }
    addTargetItem(option.mainItemId, next.rate, next.rateExact)
  })

  // 模式 3B / 4 / 5：从原输入起点、过剩副产物、正算产出或锁定产线向后接消耗/循环配方（自动消解余量与多跳级联）。
  const extendForwardConsume = (sourceItemId: number, option: DownstreamRecipeOption, role: 'forward' | 'consume' | 'cycle' = option.suggestedRole): void => withUndo(() => {
    // 若起点是草稿原输入卡片，自动提升为正式定量原输入。
    const seed = seedInputOf(sourceItemId)
    if (seed) {
      seedInputs.value = seedInputs.value.filter(item => item.itemId !== sourceItemId)
      setFixedSupply(sourceItemId, seed.ratePerMinute, seed.mode, seed.rateExact)
    }
    // 多跳正向级联（如 铁矿 -> 铁块 -> 钢材）：若上游中间产物此前标记了派生交付，自动关闭其交付改为中间零剩余流向新下游。
    for (const ext of extensions.value) {
      if (ext.mainItemId === sourceItemId && ext.deliverProduct) ext.deliverProduct = false
    }
    deliverItemIds.value = deliverItemIds.value.filter(item => item !== sourceItemId)
    const alreadyTarget = Boolean(targetFor(option.mainItemId))
    const alreadyConsumedDownstream = extensions.value.some(ext => ext.consumeItemId === option.mainItemId)
    const isExactSource = fixedSupplyOf(option.mainItemId)?.mode === 'exact'
    const deliverProduct = !alreadyTarget && !alreadyConsumedDownstream && !isExactSource
    upsertExtension({
      recipeId: option.recipeId,
      mainItemId: option.mainItemId,
      consumeItemId: sourceItemId,
      role,
      deliverProduct,
    })
  })

  // 将正向推算出来的派生目标无损提升为显式需求目标锚点（保留最简分数，不经 4 位小数截断）。
  const promoteDerivedTarget = (itemId: number): void => withUndo(() => {
    const derived = plan.value?.derivedTargets?.find(item => item.itemId === itemId)
    const exactRat = parseExactNumber(derived?.exact)
    const exactText = exactRat ? ratToExactInputText(exactRat) : currentItemExact(itemId)
    const rate = exactRat ? ratToNumber(exactRat) : (derived?.ratePerMinute ?? currentItemRate(itemId))
    for (const ext of extensions.value) {
      if (ext.mainItemId === itemId) ext.deliverProduct = false
    }
    addTargetItem(itemId, rate, exactText)
  })

  // =============== 多级自消耗与显式余量交付 ===============
  // 说明：通过顶层 deliverItemIds 统一声明“厂内优先消耗后，余量继续作为正式多级出口”，覆盖普通配方、锁定产线、扩展配方与油氢双出口场景。
  const isDeliverItem = (itemId: number): boolean => deliverItemIds.value.includes(itemId)

  const toggleDeliverItem = (itemId: number, enabled?: boolean): void => withUndo(() => {
    const nextEnabled = enabled ?? !isDeliverItem(itemId)
    if (nextEnabled) {
      if (isExternal(itemId) || fixedSupplyOf(itemId)?.mode === 'exact') {
        message.warning(`「${itemName(itemId)}」当前为外部供给，不能声明为本地派生出口`)
        return
      }
      deliverItemIds.value = normalizeDeliverItemIds([...deliverItemIds.value, itemId])
      // 若此前有扩展把该物品锁成严格零余量且无显式目标，提示用户或放开严格零余量以便余量出口生效。
      if (!targetFor(itemId)) {
        for (const ext of extensions.value) {
          if (ext.consumeItemId === itemId) ext.consumeItemId = undefined
        }
      }
      return
    }
    deliverItemIds.value = deliverItemIds.value.filter(id => id !== itemId)
  })

  // 模式 6：部分消耗 · 余量继续向后出品 —— 挂载固定规模的下游消费产线（L3），不锁定原物品零余量，并保留源物品在 deliverItemIds 中继续向后出品（L4）。
  const extendPartialConsume = (sourceItemId: number, option: DownstreamRecipeOption, spec: PartialConsumeSpec): boolean => {
    // 先完成全部输入与配方比校验，再进入 withUndo 修改状态，避免非法输入误动草稿原输入或提前关闭菜单。
    const unit = estimateDownstream(option)
    const ratio = unit?.mainPerConsume ?? divRat(
      parseExactOrNumber(undefined, option.mainNetCount) ?? ONE_RAT,
      parseExactOrNumber(undefined, option.consumeNetCount) ?? ONE_RAT,
    )
    if (!ratio || ratio.num <= 0n) return false

    let consumeRat = parseExactText(spec.consumeRateText)
    let addedMainRat: ReturnType<typeof parseExactText> = null
    let addedMachines: number | undefined

    if (spec.mode === 'machines') {
      const rawMachines = spec.machineCount ?? 1
      if (!Number.isFinite(rawMachines) || rawMachines < 1) {
        message.warning('请输入有效的正整数台数')
        return false
      }
      addedMachines = Math.max(1, Math.round(rawMachines))
      if (unit) {
        consumeRat = mulRat(makeRat(BigInt(addedMachines), 1n), unit.consumePerMachine)
        addedMainRat = mulRat(makeRat(BigInt(addedMachines), 1n), unit.mainPerMachine)
      }
    } else {
      if (!consumeRat || consumeRat.num <= 0n) {
        message.warning('请输入有效的正消耗速率（支持小数或分数，如 10 或 1/3）')
        return false
      }
      addedMainRat = mulRat(consumeRat, ratio)
    }

    withUndo(() => {
      const seed = seedInputOf(sourceItemId)
      if (seed) {
        seedInputs.value = seedInputs.value.filter(item => item.itemId !== sourceItemId)
        setFixedSupply(sourceItemId, seed.ratePerMinute, seed.mode, seed.rateExact)
      }

      const existingPin = pinnedRecipeOf(option.recipeId)
      const shouldDeliverMain = !targetFor(option.mainItemId) && fixedSupplyOf(option.mainItemId)?.mode !== 'exact'
      if (existingPin) {
        if (spec.mode === 'machines' && addedMachines && existingPin.machineCount && !existingPin.rateExact && !existingPin.ratePerMinute) {
          existingPin.machineCount += addedMachines
        } else if (addedMainRat && addedMainRat.num > 0n) {
          const prevRat = existingPin.machineCount && unit
            ? mulRat(makeRat(BigInt(existingPin.machineCount), 1n), unit.mainPerMachine)
            : parseExactOrNumber(existingPin.rateExact, existingPin.ratePerMinute)
          const totalMain = prevRat ? addRat(prevRat, addedMainRat) : addedMainRat
          existingPin.machineCount = undefined
          existingPin.ratePerMinute = ratToNumber(totalMain)
          existingPin.rateExact = ratToExactInputText(totalMain)
        }
        if (existingPin.deliverProduct === undefined) existingPin.deliverProduct = shouldDeliverMain
      } else if (pinnedRecipes.value.length < 100) {
        if (spec.mode === 'machines' && addedMachines) {
          pinnedRecipes.value.push({
            key: ++targetCounter,
            recipeId: option.recipeId,
            mainItemId: option.mainItemId,
            machineCount: addedMachines,
            deliverProduct: shouldDeliverMain,
          })
        } else if (addedMainRat && addedMainRat.num > 0n) {
          pinnedRecipes.value.push({
            key: ++targetCounter,
            recipeId: option.recipeId,
            mainItemId: option.mainItemId,
            ratePerMinute: ratToNumber(addedMainRat),
            rateExact: ratToExactInputText(addedMainRat),
            deliverProduct: shouldDeliverMain,
          })
        }
      }

      // 若存在对该源物品的严格零余量扩展，解除该配方锁定；无显式目标时同时释放同源物品上的其余零余量锁定，确保余量可向后出品。
      const hasExplicitSourceTarget = Boolean(targetFor(sourceItemId))
      for (const ext of extensions.value) {
        if (ext.consumeItemId === sourceItemId && (ext.recipeId === option.recipeId || !hasExplicitSourceTarget)) {
          ext.consumeItemId = undefined
        }
      }

      // 仅对本地可生产净产出物品声明多级交付；外部供给或原矿不写入 deliverItemIds。
      const sourceIsExternalSupply = isExternal(sourceItemId) || Boolean(fixedSupplyOf(sourceItemId))
      const sourceLocallyProduced = Boolean(
        plan.value?.productions?.some(p => (p.outputs ?? []).some(o => o.itemId === sourceItemId))
        || (targetFor(sourceItemId) && craftableItemIds.value.has(sourceItemId)),
      )
      if (!sourceIsExternalSupply && sourceLocallyProduced) {
        deliverItemIds.value = normalizeDeliverItemIds([...deliverItemIds.value, sourceItemId])
      }

      // 显式目标节点若选择“从当前出口切出部分消耗”，无损扣减目标余量；若新消耗不小于当前目标，保留原出口并向上游扩容。
      const explicitTarget = targetFor(sourceItemId)
      if (spec.reduceExplicitTarget && explicitTarget && consumeRat && consumeRat.num > 0n) {
        const curRat = parseExactOrNumber(explicitTarget.rateExact, explicitTarget.ratePerMinute)
        if (curRat && compareRat(curRat, consumeRat) > 0) {
          const remRat = subRat(curRat, consumeRat)
          explicitTarget.rateExact = ratToExactInputText(remRat)
          explicitTarget.ratePerMinute = ratToNumber(remRat)
        } else if (curRat) {
          message.info(`消耗量不低于当前「${itemName(sourceItemId)}」目标，已保留原出口并自动向上游扩容`)
        }
      }

      // 无显式目标时（如正推模式），确保没有扩展把 sourceItemId 锁成零剩余，以允许余量继续在 L4 出口交付。
      if (!targetFor(sourceItemId)) {
        for (const ext of extensions.value) {
          if (ext.consumeItemId === sourceItemId) ext.consumeItemId = undefined
        }
      }
      pruneDeliverItemIds()
    })
    return true
  }

  // =============== 油氢双出口闭环（重整精炼 + X 射线裂解）编排 ===============
  const supportsOilCycle = computed(() => supportsOilHydrogenCycle(detail.value))
  const oilCycle = computed(() => analyzeOilHydrogenCycle({
    detail: detail.value,
    plan: plan.value,
    targets: targets.value,
    fixedSupplies: fixedSupplies.value,
    pinnedRecipes: pinnedRecipes.value,
    extensions: extensions.value,
    mineralized: mineralized.value,
    itemRecipeChoices,
    deliverItemIds: deliverItemIds.value,
    itemName,
    recipeNameById,
    overrideForRecipe,
    fixedDecimals: effectiveFixedNum.value,
  }))

  const applyOilCyclePreset = (params: OilCycleApplyParams & {replaceUnrelated?: boolean}): void => withUndo(() => {
    if (!supportsOilCycle.value) return
    const cycleRecipes = new Set<number>([
      OIL_CYCLE_RECIPES.plasmaRefining,
      OIL_CYCLE_RECIPES.xrayCracking,
      OIL_CYCLE_RECIPES.reformingRefine,
    ])
    const cycleSupplyItems = new Set<number>([
      OIL_CYCLE_ITEMS.crudeOil,
      OIL_CYCLE_ITEMS.refinedOil,
      OIL_CYCLE_ITEMS.coal,
    ])

    if (params.replaceUnrelated) {
      targets.value = []
      fixedSupplies.value = []
      pinnedRecipes.value = []
      extensions.value = []
      seedInputs.value = []
      deliverItemIds.value = []
      mineralized.value = []
    } else {
      fixedSupplies.value = fixedSupplies.value.filter(fs => !cycleSupplyItems.has(fs.itemId))
      seedInputs.value = seedInputs.value.filter(seed => !cycleSupplyItems.has(seed.itemId))
      pinnedRecipes.value = pinnedRecipes.value.filter(pin => !cycleRecipes.has(pin.recipeId))
      extensions.value = extensions.value.filter(ext => !cycleRecipes.has(ext.recipeId))
    }

    const setMineral = (itemId: number, enabled: boolean): void => {
      const label = itemName(itemId)
      mineralized.value = enabled ? [...new Set([...mineralized.value, label])] : mineralized.value.filter(v => v !== label)
    }
    const upsertTarget = (itemId: number, rate: number, rateExact?: string): void => {
      const existing = targetFor(itemId)
      if (existing) {
        existing.ratePerMinute = rate
        existing.rateExact = rateExact
        return
      }
      if (targets.value.length < 100) targets.value.push({key: ++targetCounter, itemId, ratePerMinute: rate, rateExact})
    }

    setMineral(OIL_CYCLE_ITEMS.graphite, false)
    setMineral(OIL_CYCLE_ITEMS.hydrogen, false)
    setMineral(OIL_CYCLE_ITEMS.crudeOil, false)
    setMineral(OIL_CYCLE_ITEMS.coal, false)
    selectRecipeChoiceForItem(OIL_CYCLE_ITEMS.graphite, OIL_CYCLE_RECIPES.xrayCracking)

    if (params.controlMode === 'dual-target') {
      const g = resolveRateInput(params.graphiteExact, params.graphiteRate, oilCycle.value.graphiteRate || 60)
      const h = resolveRateInput(params.hydrogenExact, params.hydrogenRate, oilCycle.value.hydrogenRate)
      upsertTarget(OIL_CYCLE_ITEMS.graphite, g.rat.num > 0n ? g.rate : 60, g.rat.num > 0n ? g.rateExact : undefined)
      if (h.rat.num > 0n) {
        upsertTarget(OIL_CYCLE_ITEMS.hydrogen, h.rate, h.rateExact)
      } else {
        targets.value = targets.value.filter(t => t.itemId !== OIL_CYCLE_ITEMS.hydrogen)
      }

      if (params.route === 'crude') {
        setMineral(OIL_CYCLE_ITEMS.refinedOil, false)
        selectRecipeChoiceForItem(OIL_CYCLE_ITEMS.refinedOil, OIL_CYCLE_RECIPES.plasmaRefining)
        selectRecipeChoiceForItem(OIL_CYCLE_ITEMS.hydrogen, OIL_CYCLE_RECIPES.plasmaRefining)
      } else {
        setMineral(OIL_CYCLE_ITEMS.refinedOil, true)
        // 外油路线必须将氢配方指向 X 射线裂解，避免上游展开把等离子精炼拉入活跃集合。
        selectRecipeChoiceForItem(OIL_CYCLE_ITEMS.hydrogen, OIL_CYCLE_RECIPES.xrayCracking)
      }
      // 精确双目标逆推为 #121 附加零余量氢约束（配合显式 H 目标实现精确配比）。
      upsertExtension({
        recipeId: OIL_CYCLE_RECIPES.reformingRefine,
        mainItemId: OIL_CYCLE_ITEMS.refinedOil,
        consumeItemId: OIL_CYCLE_ITEMS.hydrogen,
        role: 'cycle',
        deliverProduct: false,
      })
      const nextDeliver = h.rat.num > 0n
        ? [...deliverItemIds.value, OIL_CYCLE_ITEMS.graphite, OIL_CYCLE_ITEMS.hydrogen]
        : [...deliverItemIds.value.filter(id => id !== OIL_CYCLE_ITEMS.hydrogen), OIL_CYCLE_ITEMS.graphite]
      deliverItemIds.value = normalizeDeliverItemIds(nextDeliver)
      pruneDeliverItemIds()
      return
    }

    // 正向供给模式（原油/外供精炼油 + 煤矿正推，不给 #121 绑定 ConsumeItemID=1120，使余氢自然进入 L4 派生交付）。
    targets.value = targets.value.filter(
      t => t.itemId !== OIL_CYCLE_ITEMS.graphite
        && t.itemId !== OIL_CYCLE_ITEMS.hydrogen
        && (params.route !== 'refined-oil' || t.itemId !== OIL_CYCLE_ITEMS.refinedOil),
    )
    const oil = resolveRateInput(params.oilSupplyExact, params.oilSupplyRate, oilCycle.value.oilSupplyRate || 30)
    const coal = resolveRateInput(params.coalSupplyExact, params.coalSupplyRate, oilCycle.value.coalSupplyRate)
    const safeOilRate = oil.rat.num > 0n ? oil.rate : 30
    const safeOilExact = oil.rat.num > 0n ? oil.rateExact : undefined
    setMineral(OIL_CYCLE_ITEMS.refinedOil, false)

    if (params.route === 'crude') {
      selectRecipeChoiceForItem(OIL_CYCLE_ITEMS.refinedOil, OIL_CYCLE_RECIPES.plasmaRefining)
      selectRecipeChoiceForItem(OIL_CYCLE_ITEMS.hydrogen, OIL_CYCLE_RECIPES.plasmaRefining)
      fixedSupplies.value.push({key: ++targetCounter, itemId: OIL_CYCLE_ITEMS.crudeOil, ratePerMinute: safeOilRate, rateExact: safeOilExact, mode: 'exact'})
      upsertExtension({
        recipeId: OIL_CYCLE_RECIPES.plasmaRefining,
        mainItemId: OIL_CYCLE_ITEMS.refinedOil,
        consumeItemId: OIL_CYCLE_ITEMS.crudeOil,
        role: 'forward',
        deliverProduct: false,
      })
    } else {
      selectRecipeChoiceForItem(OIL_CYCLE_ITEMS.hydrogen, OIL_CYCLE_RECIPES.xrayCracking)
      fixedSupplies.value.push({key: ++targetCounter, itemId: OIL_CYCLE_ITEMS.refinedOil, ratePerMinute: safeOilRate, rateExact: safeOilExact, mode: 'exact'})
    }

    if (coal.rat.num > 0n) {
      fixedSupplies.value.push({key: ++targetCounter, itemId: OIL_CYCLE_ITEMS.coal, ratePerMinute: coal.rate, rateExact: coal.rateExact, mode: 'exact'})
      upsertExtension({
        recipeId: OIL_CYCLE_RECIPES.reformingRefine,
        mainItemId: OIL_CYCLE_ITEMS.refinedOil,
        consumeItemId: OIL_CYCLE_ITEMS.coal,
        role: 'cycle',
        deliverProduct: false,
      })
    }
    upsertExtension({
      recipeId: OIL_CYCLE_RECIPES.xrayCracking,
      mainItemId: OIL_CYCLE_ITEMS.graphite,
      consumeItemId: OIL_CYCLE_ITEMS.refinedOil,
      role: 'forward',
      deliverProduct: true,
    })
    deliverItemIds.value = normalizeDeliverItemIds([
      ...deliverItemIds.value.filter(id => params.route !== 'refined-oil' || id !== OIL_CYCLE_ITEMS.refinedOil),
      OIL_CYCLE_ITEMS.graphite,
      OIL_CYCLE_ITEMS.hydrogen,
    ])
    pruneDeliverItemIds()
  })

  // 当前请求活跃本地配方正净产出物品清单（供外部多级优先出口面板选择与切换）。
  const activeDeliverableItems = computed(() => {
    if (!detail.value) return [] as {itemId: number; name: string}[]
    const set = computeActiveLocalDeliverableItems(detail.value, {
      targets: targets.value,
      fixedSupplies: fixedSupplies.value,
      pinnedRecipes: pinnedRecipes.value,
      extensions: extensions.value,
      mineralized: mineralized.value,
      itemRecipeChoices,
      overrideForRecipe,
    })
    return [...set].sort((a, b) => a - b).map(itemId => ({itemId, name: itemName(itemId)}))
  })

  // 蓝图生成结果中的多级优先与排内自回流预检汇总。
  const cascadeLogisticsChecks = computed(() => extractCascadeChecks(generated.value?.logisticsSummary))

  // 提供给 buildFlowGraph 的叠加元数据（配方名、锚点状态、扩展标记、多级交付标记、待扩展原输入起点）。
  const flowOverlay = computed<FlowNodeOverlay>(() => ({
    recipeName: recipeNameById,
    fixedSupplyOf: id => fixedSupplyOf(id),
    pinnedRecipeOf: id => pinnedRecipeOf(id),
    isExtensionRecipe,
    isDeliverItem,
    seedInputs: seedInputs.value.map(({itemId, ratePerMinute, rateExact, mode: m}) => ({itemId, ratePerMinute, rateExact, mode: m})),
  }))

  // =============== 实时量化与生成 ===============
  // 说明：量化 400ms 防抖；生成在量化结果稳定 700ms 后触发。导入回放、数据集加载或关闭自动时不调度。
  const scheduleSolve = (): void => {
    window.clearTimeout(solveTimer)
    if (!autoRun.value || !initialized || replay.value || !detail.value) return
    if (!hasAnyDriver.value) { plan.value = null; solvedSignature.value = ''; error.value = null; return }
    if (!targetsReady.value) return
    solveTimer = window.setTimeout(() => { if (querySignature.value !== solvedSignature.value || !plan.value) void calculate() }, 400)
  }
  const scheduleGenerate = (delay = 700): void => {
    window.clearTimeout(generateTimer)
    if (autoGenerateHold.value) return
    if (!blueprintEnabled.value || !autoRun.value || replay.value || loadingDataset.value || denseLatitudeError.value || !plan.value || quantStale.value || !plan.value.productions.length) return
    if (code.value && !previewStale.value) return
    generateTimer = window.setTimeout(() => { if (autoGenerateHold.value) return; if (blueprintEnabled.value && !quantStale.value && (!code.value || previewStale.value)) void generate() }, delay)
  }
  // 用户已就大方案作出选择：释放闸门；若方案已是最新（未改动工作区）立即开始生成，否则由求解完成后的调度自动生成。
  const resumeAutoGenerate = (): void => {
    autoGenerateHold.value = false
    if (plan.value && !quantStale.value && !generating.value) void generate()
    else scheduleGenerate(0)
  }
  watch(querySignature, scheduleSolve)
  watch(() => [plan.value?.planId, generationSignature.value], () => scheduleGenerate())
  watch(autoRun, value => { if (value) { scheduleSolve(); scheduleGenerate(0) } else { window.clearTimeout(solveTimer); window.clearTimeout(generateTimer) } })
  watch(blueprintEnabled, value => {
    try { localStorage.setItem(blueprintEnabledKey, value ? '1' : '0') } catch { /* 存储不可用时仅保留本次会话 */ }
    if (!value) {
      window.clearTimeout(generateTimer)
      stopGenerationObservations()
      generationObserver = undefined
      generating.value = false
      progressWriter.cancel()
      generationProgress.value = ''
      discardActivePreview()
      if (error.value?.source === 'generation') error.value = null
      return
    }
    if (autoRun.value) scheduleGenerate(120)
  })
  watch(mode, value => { if (![1, 2, 3, 4].includes(value)) mode.value = 1 })
  watch(generationSignature, () => { if (generating.value) { progressWriter.cancel(); generationProgress.value = '参数已变化，等待重新生成' }; if (code.value && !replay.value) { previewState.value = 'stale'; selectedBuildings.value = []; selectedProductions.value = [] } })
  watch(datasetKey, () => { if (initialized && !suppressDatasetWatch) void loadDataset() })
  // 页面按路径缓存。同页链接由 watcher 处理，从其他页面返回时交给激活钩子恢复。
  const routeLibraryItemId = computed(() => route.path === '/dysonSphere/blueprint-generator' ? route.query.itemId : undefined)
  watch(routeLibraryItemId, value => { if (active.value && initialized && typeof value === 'string' && value) void loadLibraryItem(value) })
  onMounted(async () => {
    media = window.matchMedia('(max-width: 1099px)'); updateWidth(); media.addEventListener('change', updateWidth)
    try { datasets.value = await listFactoryDatasets(); await loadDataset(); initialized = true; if (typeof routeLibraryItemId.value === 'string') await loadLibraryItem(routeLibraryItemId.value); else scheduleSolve() } catch (caught) { report(caught) }
  })
  onActivated(() => { active.value = true; if (initialized && typeof routeLibraryItemId.value === 'string') void loadLibraryItem(routeLibraryItemId.value) })
  onDeactivated(() => { active.value = false; closeActivationPrompt() })
  onBeforeUnmount(() => { window.clearTimeout(solveTimer); window.clearTimeout(generateTimer); disposed = true; progressWriter.cancel(); stopGenerationObservations(); discardActivePreview(); closeActivationPrompt(); datasetVersion++; importVersion++; encodeVersion++; solveVersion++; media?.removeEventListener('change', updateWidth) })
  return {generationTaskId, blueprintEnabled, canUndo, canRedo, undo, redo, estimateDownstream, machineChoices, selectedMachine, selectMachine, selectedSpray, selectSpray, sprayAvailable, customName, autoName, nameIsAuto, zones, zoneOfProduction, activeZone, focusZone, number, formatExact, autoRun, targetsReady, hasAnyDriver, canRemoveTarget, setTargetRate, setTargetItem, removeTarget, addTargetItem, isExternal, toggleExternal, fixedSupplies, pinnedRecipes, extensions, deliverItemIds, activeDeliverableItems, isDeliverItem, toggleDeliverItem, extendPartialConsume, supportsOilCycle, oilCycle, applyOilCyclePreset, cascadeLogisticsChecks, seedInputs, inputItemOptions, recipeById, recipeNameById, overrideForRecipe, updateOverrideByRecipe, buildingOptionsForRecipe, sprayModesForRecipe, fixedSupplyOf, seedInputOf, pinnedRecipeOf, isExtensionRecipe, downstreamRecipes, addSeedInput, updateSeedInput, removeSeedInput, setFixedSupply, removeFixedSupply, pinRecipe, updatePinnedRecipe, unpinRecipe, removeExtension, extendTargetContinue, extendTargetAsInput, convertTargetToSeedInput, extendBranchTarget, extendForwardConsume, promoteDerivedTarget, flowOverlay, planCodeVisible, planCodeTab, planCodeText, planCodeImportText, planCodeEncoding, planCodeDecoding, planCodeError, openPlanCodeModal, encodePlanCode, copyPlanCode, importPlanCode, exportWorkspace, previewRevision, itemRecipeChoices, active, datasets, datasetKey, detail, targets, itemMap, itemOptions, targetOptionsFor, mineralized, fixedNum, effectiveFixedNum, automaticSurface, sprayItself, spaceCost, powerCost, mode, density, denseLatitudeZone, denseLatitudeOptions, denseLatitudeOption, denseLatitudeError, name, layout, surfaceLayout, plan, generated, generatedFlowGraph, inspection, code, replay, loadingDataset, solving, generating, generationFailed, generationProgress, importing, saving, error, previewState, previewNotice, showPreview, narrow, selectedBuildings, selectedProductions, focusIndex, focusRevision, importVisible, importText, sourceName, quantStale, previewStale, expectedBuildings, warnings, itemName, recipeOptions, selectedRecipe, overrideFor, updateRecipe, updateOverride, buildingOptions, sprayModes, pointOptions, calculate, generate, loadCode, importFile, recalculateImport, selectProduction, onBuildingSelect, onPreviewReady, onPreviewError, copy, download, save, openLibrary, addTarget, setExternal, registerPreviewApi, discardActivePreview, applyAiPlan, autoGenerateHold, setAutoGenerateHold, resumeAutoGenerate}
}

// planZoneFallback 职责：生成前按量化归属预估分区；使用：节点图着色；边界：与 Go planZones 规则一致，生成后以 Go 结果为准。
function planZoneFallback(plan: quant.Result): {key: string; targetItemId: number; productionIndices: number[]}[] {
  const targets = [...new Set((plan.targets ?? []).map(target => target.itemId))]
  const zones = targets.map(id => ({key: `target-${id}`, targetItemId: id, productionIndices: [] as number[]}))
  const shared = {key: 'shared', targetItemId: 0, productionIndices: [] as number[]}
  plan.productions.forEach((production, index) => {
    const owners = production.targetItemIds ?? []
    const zone = owners.length === 1 ? zones.find(value => value.targetItemId === owners[0]) : undefined
    ;(zone ?? shared).productionIndices.push(index)
  })
  if (zones.length <= 1) return zones.length ? [{...zones[0], productionIndices: [...shared.productionIndices, ...zones[0].productionIndices]}] : []
  return [...(shared.productionIndices.length ? [shared] : []), ...zones.filter(zone => zone.productionIndices.length)]
}
export type QuantWorkspace = UnwrapNestedRefs<ReturnType<typeof useQuantWorkspace>>
