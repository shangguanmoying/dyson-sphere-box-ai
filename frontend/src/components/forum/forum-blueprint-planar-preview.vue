<script setup lang="ts">
import {
  AlertCircle,
  ChevronsRight,
  Crosshair,
  Eye,
  EyeOff,
  Layers,
  Maximize2,
  Minimize2,
  Pause,
  Play,
  RefreshCw,
  RotateCcw,
  RotateCw,
} from '@lucide/vue'
import {computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, onMounted, reactive, ref, shallowRef, watch} from 'vue'
import type {blueprint} from '../../../wailsjs/go/models'
import {useBuildingPanel, type BuildingPanelWorkspace} from '../../composables/dysonSphere/useBuildingPanel'
import {useThemeMode} from '../../composables/useThemeMode'
import {
  createAlgorithmViz,
  type AlgorithmVizController,
  type AlgoVizArea,
  type AlgoVizBuilding,
  type AlgoVizIcon,
  type AlgoVizIconGroup,
  type AlgoVizProgress,
  type AlgoVizScreenAnchor,
  type AlgoVizSelection,
} from '../../packages/algorithm-viz/src'
import {accountSessionKey} from '../../pages/services/account'
import {
  algorithmVizIconSheet,
  algorithmVizMaskUrls,
  algorithmVizModelUrls,
  algorithmVizTranscoderUrls,
  ensureFactoryVanillaDataset,
  factoryVanillaDataset,
  readAlgorithmVizIconPrefs,
  saveAlgorithmVizIconPrefs,
} from '../../pages/services/dysonSphere/algorithm-viz-assets'
import {ensureFactoryIcons, factoryIconCell, factoryIconsReady} from '../../pages/services/dysonSphere/factory-icons'
import {ForumError} from '../../services/forum'
import {
  buildForumBlueprintCacheKey,
  claimPooledPlanarInstance,
  ensurePlanarDocument,
  evictPooledPlanarInstance,
  hasPooledPlanarInstance,
  parkPooledPlanarInstance,
  peekPlanarDocument,
  syncForumBlueprintCacheSession,
  type PooledPlanarCallbacks,
  type PooledPlanarInstance,
} from '../../services/forum-blueprint-preview-cache'
import type {ForumResource} from '../../types/forum'
import {ALGORITHM_REPLAY_CHUNK, prepareAlgorithmReplay, yieldAlgorithmReplay} from '../../utils/algorithm-replay'
import BriefCard from '../dysonSphere/factory/panel/brief-card.vue'
import LabWindow from '../dysonSphere/factory/panel/lab-window.vue'
import StationWindow from '../dysonSphere/factory/panel/station-window.vue'

// =============== 论坛蓝图平面预览内核（接入会话缓存与活实例池） ===============
// 说明：复用量化与蓝图页的 @dyson/algorithm-viz 渲染内核；支持独立挂载或嵌于 ForumBlueprintPreview 多视图舞台。
//       卸载或切换视图时将已构建完成的 WebGL 场景停靠进 LRU 活实例池，重返帖子时零重建秒开。
// 边界：切换账号或超出池上限时由缓存中心统一释放 WebGL 资源；正在回放或异常态实例不入池，直接安全销毁。

const props = withDefaults(defineProps<{
  readonly resource: ForumResource
  /** 嵌于 ForumBlueprintPreview 多视图外壳时开启，复用外层全屏与模式切换栏。 */
  readonly embedded?: boolean
  readonly expanded?: boolean
}>(), {
  embedded: false,
  expanded: false,
})

const emit = defineEmits<{
  (event: 'toggle-expand'): void
  (event: 'status-change', payload: {
    status: 'idle' | 'loading' | 'ready' | 'empty' | 'error'
    buildingCount: number
    replaying: boolean
    progressObjects: number
    paused: boolean
    speed: number
    canOperate: boolean
    hasSelection: boolean
    iconVisible: {beltInput: boolean; beltOutput: boolean; building: boolean}
  }): void
}>()

const rootRef = ref<HTMLDivElement | null>(null)
const host = ref<HTMLDivElement | null>(null)
const {themeMode, loadThemeMode} = useThemeMode()

type PreviewStatus = 'idle' | 'loading' | 'ready' | 'empty' | 'error'
const initialCacheKey = buildForumBlueprintCacheKey(props.resource)
const initialHasPooled = hasPooledPlanarInstance(accountSessionKey.value, initialCacheKey)
const initialDocHit = initialHasPooled ? peekPlanarDocument(accountSessionKey.value, props.resource) : undefined
const status = ref<PreviewStatus>(initialHasPooled ? 'ready' : 'idle')
const statusMessage = ref('等待加载平面预览…')
const errorMessage = ref('')
const webglSupported = ref(true)
const buildingCount = ref(initialDocHit?.buildingCount ?? 0)
const blueprintCode = ref('')
const currentDocument = shallowRef<blueprint.Document | null>(null)
const documentByIndex = shallowRef<Map<number, blueprint.Building>>(new Map())

const progress = ref<AlgoVizProgress | null>(null)
const speeds = [0.5, 1, 2, 4]
const speed = ref(1)
const paused = ref(false)
const replaying = ref(false)
const enqueuing = ref(false)
const localExpanded = ref(false)
const displayMenuOpen = ref(false)
const selection = ref<AlgoVizSelection | null>(null)

const isExpanded = computed(() => (props.embedded ? props.expanded : localExpanded.value))

const inViewport = ref(false)
const pageActive = ref(true)
let unmounted = false
let loadVersion = 0
let loadedSignature = ''
let activeInstance: PooledPlanarInstance | null = null
let activePoolSession = ''
let activePoolKey = ''
let viz: AlgorithmVizController | null = null
let viewportObserver: IntersectionObserver | null = null

// =============== 物品与配方信息映射 ===============
ensureFactoryIcons()
const itemNames = computed(() => new Map((factoryVanillaDataset.value?.items ?? []).map(item => [item.id, item.name] as const)))
const recipeMainItem = computed(() => new Map((factoryVanillaDataset.value?.recipes ?? []).map(recipe => [recipe.id, recipe.results[0]] as const)))
const itemName = (id: number): string => itemNames.value.get(id) || `#${id}`

const productionLabel = (building: AlgoVizBuilding): string => {
  const group = building.group ?? -1
  return group < 0 ? '共享设施' : `配方组 ${group + 1}`
}
const describe = (building: AlgoVizBuilding): string => {
  if (building.iconRole && building.iconItemId) {
    const roleText = building.iconRole === 'input' ? '传送带入口' : '传送带出口'
    return `${roleText} · ${itemName(building.iconItemId)}（${itemName(building.itemId)}）`
  }
  return `${itemName(building.itemId)} · ${productionLabel(building)}`
}

// =============== 世界图标开关 ===============
const iconVisible = reactive(readAlgorithmVizIconPrefs())
const anyIconVisible = computed(() => iconVisible.beltInput || iconVisible.beltOutput || iconVisible.building)
watch(iconVisible, saveAlgorithmVizIconPrefs)

const resolveIcon = (building: AlgoVizBuilding): AlgoVizIcon | null => {
  const itemId = building.iconRole && building.iconItemId
    ? building.iconItemId
    : building.recipeId
      ? recipeMainItem.value.get(building.recipeId)
      : undefined
  return itemId ? factoryIconCell(itemName(itemId)) : null
}

const setIconVisible = (group: AlgoVizIconGroup, visible: boolean): void => {
  iconVisible[group] = visible
  viz?.setIconsVisible(group, visible)
}

function syncIconPrefsFromStorage(): void {
  const saved = readAlgorithmVizIconPrefs()
  for (const group of ['beltInput', 'beltOutput', 'building'] as const) {
    if (iconVisible[group] !== saved[group]) {
      iconVisible[group] = saved[group]
      viz?.setIconsVisible(group, saved[group])
    }
  }
}

// =============== 选中建筑吸附面板 ===============
const PANEL_SCALE = .72
const panelWorkspace: BuildingPanelWorkspace = {
  get detail() { return factoryVanillaDataset.value },
  replay: true,
  plan: null,
  get code() { return blueprintCode.value },
  generating: false,
  itemName,
}
const recordAt = async (index: number): Promise<blueprint.Building | null> => documentByIndex.value.get(index) ?? null
const {panel} = useBuildingPanel(panelWorkspace, selection, {owner: productionLabel, recordAt})

const anchor = reactive<AlgoVizScreenAnchor>({
  x: 0,
  y: 0,
  pixelsPerUnit: 0,
  bounds: {left: 0, top: 0, right: 0, bottom: 0},
  visible: false,
})
const dockSide = ref<'left' | 'right'>('right')
const stageSize = reactive({width: 0, height: 0})
const briefHost = ref<HTMLDivElement | null>(null)
const briefSize = reactive({width: 0, height: 0})
const windowHost = ref<HTMLDivElement | null>(null)
const windowSize = reactive({width: 0, height: 0})

let resizeObserver: ResizeObserver | undefined
const observeSizes = (): void => {
  resizeObserver?.disconnect()
  resizeObserver = new ResizeObserver(entries => {
    for (const entry of entries) {
      const target = entry.target === host.value ? stageSize : entry.target === briefHost.value ? briefSize : windowSize
      target.width = entry.contentRect.width
      target.height = entry.contentRect.height
    }
  })
  for (const element of [host.value, briefHost.value, windowHost.value]) {
    if (element) resizeObserver.observe(element)
  }
}
watch([host, briefHost, windowHost], observeSizes)

const clamp = (value: number, min: number, max: number): number => Math.max(min, Math.min(value, Math.max(min, max)))
const offscreen = computed(() => !anchor.visible)
const hudTopLimit = computed(() => (props.embedded ? 10 : 46))
const briefStyle = computed(() => {
  const width = briefSize.width || 200
  const height = briefSize.height || 78
  const right = anchor.x + 18 + width > stageSize.width - 8
  const below = anchor.y + 16 + height <= stageSize.height - 8
  const left = right ? anchor.x - 18 - width : anchor.x + 18
  const top = below ? anchor.y + 16 : anchor.y - 16 - height
  return {
    left: `${clamp(left, 8, stageSize.width - width - 8)}px`,
    top: `${clamp(top, hudTopLimit.value, stageSize.height - height - 8)}px`,
    visibility: offscreen.value ? 'hidden' as const : undefined,
  }
})
const windowScale = computed(() => clamp(anchor.pixelsPerUnit / 48, .22, .55))
const windowGap = computed(() => clamp(anchor.pixelsPerUnit * .3, 6, 14))
const windowBounds = computed(() => ({
  width: Math.max(1, stageSize.width - 24),
  height: Math.max(1, stageSize.height - (props.embedded ? 24 : 60)),
}))
watch(() => [anchor.bounds.left, anchor.bounds.right, windowSize.width, stageSize.width, windowGap.value] as const, ([left, right, width, stageWidth, gap]) => {
  if (!width) return
  const fitsRight = right + gap + width <= stageWidth - 12
  const fitsLeft = left - gap - width >= 12
  if (dockSide.value === 'right' && !fitsRight && fitsLeft) dockSide.value = 'left'
  else if (dockSide.value === 'left' && !fitsLeft && fitsRight) dockSide.value = 'right'
})
const windowPlacement = computed(() => {
  const width = windowSize.width || 809 * windowScale.value
  const height = windowSize.height || 526 * windowScale.value
  const right = dockSide.value === 'right'
  const attachX = right ? anchor.bounds.right : anchor.bounds.left
  const left = clamp(right ? attachX + windowGap.value : attachX - windowGap.value - width, 12, stageSize.width - width - 12)
  const top = clamp(anchor.y - height / 2, hudTopLimit.value, stageSize.height - height - 12)
  return {
    left,
    top,
    attachX,
    attachY: anchor.y,
    edgeX: right ? left : left + width,
    edgeY: clamp(anchor.y, top + 12, top + height - 12),
  }
})
const windowStyle = computed(() => ({
  left: `${windowPlacement.value.left}px`,
  top: `${windowPlacement.value.top}px`,
  visibility: offscreen.value ? 'hidden' as const : undefined,
}))
const windowTether = computed(() => {
  const {attachX, attachY, edgeX, edgeY} = windowPlacement.value
  const bend = (attachX + edgeX) / 2
  return `M${attachX},${attachY} L${bend},${attachY} L${edgeX},${edgeY}`
})

const onSelect = (value: AlgoVizSelection | null): void => {
  selection.value = value
  if (value) {
    Object.assign(anchor, value.screen)
    dockSide.value = anchor.x > stageSize.width / 2 ? 'left' : 'right'
  }
}
const closeSelection = (): void => viz?.select(null)

// =============== 活实例池挂载、停靠与释放 ===============
function bindInstanceCallbacks(callbacks: PooledPlanarCallbacks): void {
  callbacks.onProgress = value => {
    progress.value = value
    if (replaying.value && !enqueuing.value && value.pending === 0 && value.animating === 0 && value.objects > 0) {
      replaying.value = false
      paused.value = false
    }
  }
  callbacks.onSelect = onSelect
  callbacks.onSelectionMove = screen => { Object.assign(anchor, screen) }
}

function disposeCurrentInstance(): void {
  if (!activeInstance) {
    viz?.dispose()
    viz = null
    return
  }
  activeInstance.callbacks.onProgress = undefined
  activeInstance.callbacks.onSelect = undefined
  activeInstance.callbacks.onSelectionMove = undefined
  activeInstance.hostEl.remove()
  activeInstance.viz.dispose()
  activeInstance = null
  activePoolKey = ''
  activePoolSession = ''
  viz = null
}

function releaseOrParkCurrentInstance(): void {
  if (!activeInstance) {
    viz?.dispose()
    viz = null
    return
  }
  const canPark = Boolean(
    activePoolKey
    && status.value === 'ready'
    && webglSupported.value
    && !replaying.value
    && !enqueuing.value
    && activeInstance.buildingCount > 0,
  )
  const inst = activeInstance
  const sessionKey = activePoolSession
  const poolKey = activePoolKey
  activeInstance = null
  activePoolKey = ''
  activePoolSession = ''
  viz = null

  if (canPark) {
    parkPooledPlanarInstance(sessionKey, poolKey, inst)
  } else {
    inst.callbacks.onProgress = undefined
    inst.callbacks.onSelect = undefined
    inst.callbacks.onSelectionMove = undefined
    inst.hostEl.remove()
    inst.viz.dispose()
  }
}

function attachLiveHost(hostEl: HTMLDivElement): void {
  if (!host.value) return
  host.value.replaceChildren(hostEl)
  stageSize.width = host.value.clientWidth
  stageSize.height = host.value.clientHeight
  observeSizes()
}

// =============== 蓝图解析与平面场景提交 ===============
function buildRecipeGroups(buildings: readonly blueprint.Building[]): Map<number, number> {
  const recipes = new Map<number, number>()
  const groups = new Map<number, number>()
  for (const building of buildings) {
    if (building.recipeId <= 0) continue
    if (!recipes.has(building.recipeId)) recipes.set(building.recipeId, recipes.size)
    groups.set(building.index, recipes.get(building.recipeId) as number)
  }
  return groups
}

function buildAreas(document: blueprint.Document): AlgoVizArea[] {
  return (document.areas ?? []).map(area => ({
    index: area.index,
    parentIndex: area.parentIndex,
    anchorX: area.anchorLocalOffsetX,
    anchorY: area.anchorLocalOffsetY,
    width: area.width,
    height: area.height,
  }))
}

async function createFreshInstance(
  sessionKey: string,
  cacheKey: string,
  code: string,
  blueprintDoc: blueprint.Document,
  byIndex: Map<number, blueprint.Building>,
): Promise<AlgorithmVizController | null> {
  if (activeInstance && activePoolKey === cacheKey && activePoolSession === sessionKey) {
    return activeInstance.viz
  }
  releaseOrParkCurrentInstance()
  await loadThemeMode()
  await nextTick()
  if (unmounted || !host.value) return null

  const hostEl = window.document.createElement('div')
  hostEl.className = 'planar-live-host'
  attachLiveHost(hostEl)

  const callbacks: PooledPlanarCallbacks = {}
  bindInstanceCallbacks(callbacks)

  const controller = createAlgorithmViz(hostEl, {
    theme: themeMode.value,
    modelUrls: algorithmVizModelUrls,
    maskUrls: algorithmVizMaskUrls,
    transcoderUrls: algorithmVizTranscoderUrls,
    speed: speed.value,
    viewPaddingTop: props.embedded ? 14 : 48,
    emptyText: '',
    describe,
    iconSheet: algorithmVizIconSheet,
    icon: resolveIcon,
    iconsVisible: {beltInput: iconVisible.beltInput, beltOutput: iconVisible.beltOutput, building: iconVisible.building},
    onProgress: value => callbacks.onProgress?.(value),
    onSelect: value => callbacks.onSelect?.(value),
    onSelectionMove: screen => callbacks.onSelectionMove?.(screen),
  })

  activeInstance = {
    hostEl,
    viz: controller,
    callbacks,
    code,
    document: blueprintDoc,
    documentByIndex: byIndex,
    buildingCount: (blueprintDoc.buildings ?? []).length,
  }
  activePoolSession = sessionKey
  activePoolKey = cacheKey
  viz = controller
  webglSupported.value = controller.supported
  return controller
}

async function renderDocument(
  sessionKey: string,
  cacheKey: string,
  code: string,
  document: blueprint.Document,
  byIndex: Map<number, blueprint.Building>,
  version: number,
  instant: boolean,
): Promise<void> {
  const buildings = document.buildings ?? []
  buildingCount.value = buildings.length
  if (!buildings.length) {
    viz?.select(null)
    viz?.reset({animate: false})
    replaying.value = false
    enqueuing.value = false
    status.value = 'empty'
    return
  }

  const controller = await createFreshInstance(sessionKey, cacheKey, code, document, byIndex)
  if (version !== loadVersion || unmounted || !controller) return
  if (!controller.supported) {
    status.value = 'ready'
    return
  }

  statusMessage.value = '正在构建平面场景…'
  const groups = buildRecipeGroups(buildings)
  const areas = buildAreas(document)
  const diff = await prepareAlgorithmReplay(buildings, new Map(), groups, () => version === loadVersion && !unmounted)
  if (!diff || version !== loadVersion || unmounted || !viz) return

  viz.select(null)
  viz.reset({animate: false})
  viz.setPaused(false)
  paused.value = false
  replaying.value = !instant
  enqueuing.value = true
  if (instant) viz.flush()

  const operations = diff.adds
  for (let offset = 0; offset < operations.length; offset += ALGORITHM_REPLAY_CHUNK) {
    if (version !== loadVersion || unmounted || !viz) {
      enqueuing.value = false
      return
    }
    viz.enqueue({
      taskId: '',
      operations: operations.slice(offset, offset + ALGORITHM_REPLAY_CHUNK),
      coordinates: 'area',
      areas: offset === 0 ? areas : undefined,
      pace: 'replay',
    })
    if (offset + ALGORITHM_REPLAY_CHUNK < operations.length) {
      await yieldAlgorithmReplay()
    }
  }
  if (version !== loadVersion || unmounted || !viz) {
    enqueuing.value = false
    return
  }
  enqueuing.value = false
  if (instant) {
    viz.flush()
    viz.resetView()
  }
  status.value = 'ready'
}

function formatPreviewError(error: unknown): string {
  if (error instanceof ForumError) {
    if (error.reason === 'notFound') return '该蓝图资源暂不可用或已下架'
    if (error.reason === 'stale' || error.reason === 'unauthorized') return '账号会话已变更，请重新登录后重试'
    return error.message
  }
  if (error instanceof Error && error.message.trim()) return error.message.trim()
  return '蓝图解析失败，请稍后重试'
}

function buildResourceSignature(): string {
  return `${accountSessionKey.value}\n${buildForumBlueprintCacheKey(props.resource)}`
}

async function loadBlueprint(force = false): Promise<void> {
  const sessionKey = accountSessionKey.value
  const inlineCode = props.resource.blueprintCode?.trim() ?? ''
  if (!sessionKey && !inlineCode) return

  const signature = buildResourceSignature()
  if (!force && signature === loadedSignature && (status.value === 'ready' || status.value === 'empty')) {
    return
  }

  const cacheKey = buildForumBlueprintCacheKey(props.resource)
  const version = ++loadVersion
  loadedSignature = signature
  errorMessage.value = ''
  progress.value = null
  replaying.value = false
  enqueuing.value = false
  paused.value = false
  selection.value = null

  // 优先认领会话池中已构建好的平面 WebGL 活实例，实现离开帖子重进零重建秒开。
  if (!force) {
    const pooled = claimPooledPlanarInstance(sessionKey, cacheKey)
    if (pooled) {
      releaseOrParkCurrentInstance()
      if (!host.value) {
        await nextTick()
        if (version !== loadVersion || unmounted) {
          parkPooledPlanarInstance(sessionKey, cacheKey, pooled)
          return
        }
      }
      activeInstance = pooled
      activePoolSession = sessionKey
      activePoolKey = cacheKey
      viz = pooled.viz
      webglSupported.value = pooled.viz.supported
      blueprintCode.value = pooled.code
      currentDocument.value = pooled.document
      documentByIndex.value = pooled.documentByIndex
      buildingCount.value = pooled.buildingCount
      bindInstanceCallbacks(pooled.callbacks)
      attachLiveHost(pooled.hostEl)
      void ensureFactoryVanillaDataset()
      if (pooled.viz.getTheme() !== themeMode.value) {
        pooled.viz.setTheme(themeMode.value, true)
      }
      syncIconPrefsFromStorage()
      status.value = pooled.buildingCount > 0 ? 'ready' : 'empty'
      return
    }
  } else {
    evictPooledPlanarInstance(sessionKey, cacheKey)
    disposeCurrentInstance()
  }

  viz?.select(null)
  status.value = 'loading'
  statusMessage.value = inlineCode ? '正在解析蓝图结构…' : '正在读取蓝图编码…'

  const isCurrent = (): boolean => version === loadVersion && !unmounted && accountSessionKey.value === sessionKey

  try {
    const entry = await ensurePlanarDocument(sessionKey, props.resource, force)
    if (!isCurrent()) return
    blueprintCode.value = entry.code
    currentDocument.value = entry.document
    documentByIndex.value = entry.documentByIndex
    await renderDocument(sessionKey, cacheKey, entry.code, entry.document, entry.documentByIndex, version, true)
  } catch (error) {
    if (!isCurrent()) return
    loadedSignature = ''
    replaying.value = false
    enqueuing.value = false
    disposeCurrentInstance()
    status.value = 'error'
    errorMessage.value = formatPreviewError(error)
  }
}

// =============== 工具栏播放与视图交互 ===============
const busy = computed(() => Boolean(progress.value && (progress.value.pending > 0 || progress.value.animating > 0)))
const showPlaybackControls = computed(() => replaying.value && (busy.value || enqueuing.value))
const canOperateScene = computed(() => status.value === 'ready' && webglSupported.value)

watch(
  [
    status,
    buildingCount,
    showPlaybackControls,
    () => progress.value?.objects ?? 0,
    paused,
    speed,
    canOperateScene,
    () => Boolean(selection.value),
    () => iconVisible.beltInput,
    () => iconVisible.beltOutput,
    () => iconVisible.building,
  ],
  ([st, count, rep, objs, isPaused, currentSpeed, operable, selected, beltInput, beltOutput, building]) => {
    emit('status-change', {
      status: st,
      buildingCount: count,
      replaying: rep,
      progressObjects: objs,
      paused: isPaused,
      speed: currentSpeed,
      canOperate: operable,
      hasSelection: selected,
      iconVisible: {beltInput, beltOutput, building},
    })
  },
  {immediate: true},
)

const togglePause = (): void => {
  paused.value = !paused.value
  viz?.setPaused(paused.value)
}
const cycleSpeed = (): void => {
  speed.value = speeds[(speeds.indexOf(speed.value) + 1) % speeds.length]
  viz?.setSpeed(speed.value)
}
const skipReplay = (): void => {
  viz?.flush()
  replaying.value = false
  paused.value = false
}
const replayAnimation = (): void => {
  const document = currentDocument.value
  if (!document || !canOperateScene.value) return
  const sessionKey = accountSessionKey.value
  const cacheKey = buildForumBlueprintCacheKey(props.resource)
  const version = ++loadVersion
  void renderDocument(sessionKey, cacheKey, blueprintCode.value, document, documentByIndex.value, version, false)
}
const toggleExpanded = (): void => {
  if (props.embedded) {
    emit('toggle-expand')
    return
  }
  localExpanded.value = !localExpanded.value
}
const closeExpanded = (): void => {
  if (props.embedded) {
    emit('toggle-expand')
    return
  }
  localExpanded.value = false
}

const onKeydown = (event: KeyboardEvent): void => {
  if (props.embedded || event.key !== 'Escape' || !pageActive.value || displayMenuOpen.value) return
  if (selection.value) {
    closeSelection()
    event.preventDefault()
    event.stopPropagation()
    return
  }
  if (localExpanded.value) {
    closeExpanded()
    event.preventDefault()
    event.stopPropagation()
  }
}

// =============== 生命周期与外部状态同步 ===============
watch(accountSessionKey, (nextKey) => {
  syncForumBlueprintCacheSession(nextKey)
  loadedSignature = ''
  if (!nextKey && props.resource.source !== 'inline') {
    loadVersion++
    localExpanded.value = false
    disposeCurrentInstance()
  }
})

watch(
  [
    inViewport,
    accountSessionKey,
    () => props.resource.id,
    () => props.resource.sha256,
    () => props.resource.source,
    () => props.resource.blueprintCode,
  ],
  ([visible]) => {
    if (!visible) return
    void loadBlueprint(false)
  },
)

watch(themeMode, mode => viz?.setTheme(mode, true))
watch([factoryIconsReady, factoryVanillaDataset], () => viz?.refreshIcons())

onMounted(() => {
  document.addEventListener('keydown', onKeydown, true)
  if (props.embedded) {
    inViewport.value = true
    void loadBlueprint(false)
    return
  }
  if (typeof IntersectionObserver !== 'undefined' && rootRef.value) {
    viewportObserver = new IntersectionObserver(entries => {
      if (entries.some(entry => entry.isIntersecting)) {
        inViewport.value = true
        viewportObserver?.disconnect()
        viewportObserver = null
      }
    }, {rootMargin: '240px'})
    viewportObserver.observe(rootRef.value)
  } else {
    inViewport.value = true
  }
})

onActivated(() => {
  pageActive.value = true
  syncIconPrefsFromStorage()
})

onDeactivated(() => {
  pageActive.value = false
  displayMenuOpen.value = false
  localExpanded.value = false
  viz?.select(null)
})

onBeforeUnmount(() => {
  unmounted = true
  loadVersion++
  document.removeEventListener('keydown', onKeydown, true)
  viewportObserver?.disconnect()
  viewportObserver = null
  resizeObserver?.disconnect()
  resizeObserver = undefined
  localExpanded.value = false
  releaseOrParkCurrentInstance()
})

const badgeState = computed(() => {
  if (status.value === 'loading' || status.value === 'idle') return 'busy'
  if (status.value === 'error') return 'error'
  if (status.value === 'empty') return 'muted'
  return showPlaybackControls.value ? 'live' : 'ready'
})

defineExpose({
  hasSelection: () => Boolean(selection.value),
  clearSelection: () => closeSelection(),
  isDisplayMenuOpen: () => displayMenuOpen.value,
  togglePause,
  cycleSpeed,
  skipReplay,
  replayAnimation,
  rotateLeft: () => viz?.rotate(-1),
  rotateRight: () => viz?.rotate(1),
  resetView: () => viz?.resetView(),
  setIconVisible,
})
</script>

<template>
  <!-- ~ 论坛蓝图平面预览容器 -->
  <!-- * 说明：直接嵌于蓝图资源卡或多视图舞台中，复用 @dyson/algorithm-viz 内核并接入会话级活实例池缓存 -->
  <!-- * 交互：左键拖动旋转、右键拖动平移、滚轮缩放、双击空白复位、点击建筑弹出详情窗；工具栏控制回放、视角、图标显示与放大预览 -->
  <!-- * 边界：卸载时将已就绪场景停靠进活实例池而非销毁，重返帖子时毫秒级恢复；异常/回放态实例安全释放 -->
  <div ref="rootRef" class="planar-inline-slot" :class="{'is-embedded': embedded}">
    <div v-if="!embedded && localExpanded" class="planar-expanded-placeholder">
      <span>正在放大查看蓝图平面预览</span>
      <button type="button" class="planar-inline-return" @click="closeExpanded">返回文章位置</button>
    </div>

    <Teleport to="body" :disabled="embedded || !localExpanded">
      <div
        class="planar-overlay"
        :class="{'is-expanded': !embedded && localExpanded}"
        @click.self="!embedded && localExpanded && closeExpanded()"
      >
        <div class="planar-stage" :class="{'is-expanded': !embedded && localExpanded}">
          <div ref="host" class="planar-canvas" />

          <!-- 左上状态徽章（独立挂载模式展示；嵌入多视图外壳时由外层统一呈递） -->
          <div v-if="!embedded" class="planar-hud">
            <span class="planar-badge" :class="`is-${badgeState}`">
              <i aria-hidden="true" />
              <template v-if="status === 'idle' || status === 'loading'">{{ statusMessage }}</template>
              <template v-else-if="status === 'error'">预览不可用</template>
              <template v-else-if="status === 'empty'">空蓝图</template>
              <template v-else-if="showPlaybackControls">
                装配回放 · <span class="type-display">{{ progress?.objects ?? 0 }}/{{ buildingCount }}</span>
              </template>
              <template v-else>
                平面预览 · <span class="type-display">{{ buildingCount }}</span> 个建筑
              </template>
            </span>
            <span v-if="localExpanded" class="planar-title" :title="resource.name">{{ resource.name }}</span>
          </div>

          <!-- 右上工具栏（独立挂载时展示；嵌入多视图舞台时由外层细线顶栏统一呈递） -->
          <div v-if="!embedded && canOperateScene" class="planar-tools" role="toolbar" aria-label="蓝图平面预览控制">
            <template v-if="showPlaybackControls">
              <n-tooltip>
                <template #trigger>
                  <button
                    type="button"
                    class="tool-button icon-only"
                    :class="{'is-on': paused}"
                    :aria-label="paused ? '继续播放' : '暂停播放'"
                    @click="togglePause"
                  >
                    <Play v-if="paused" :size="14" />
                    <Pause v-else :size="14" />
                  </button>
                </template>
                {{ paused ? '继续播放' : '暂停播放' }}
              </n-tooltip>
              <n-tooltip>
                <template #trigger>
                  <button type="button" class="tool-button speed" aria-label="切换播放速度" @click="cycleSpeed">
                    <span class="type-display">{{ speed }}×</span>
                  </button>
                </template>
                播放速度，点击切换
              </n-tooltip>
              <n-tooltip>
                <template #trigger>
                  <button type="button" class="tool-button icon-only" aria-label="跳过动画" @click="skipReplay">
                    <ChevronsRight :size="14" />
                  </button>
                </template>
                跳过动画，直接显示完整蓝图
              </n-tooltip>
            </template>

            <n-tooltip>
              <template #trigger>
                <button type="button" class="tool-button icon-only" aria-label="重新回放" @click="replayAnimation">
                  <RefreshCw :size="14" />
                </button>
              </template>
              按装配顺序重新播放建筑落位动画
            </n-tooltip>

            <span class="tool-divider" />

            <n-tooltip>
              <template #trigger>
                <button type="button" class="tool-button icon-only" aria-label="向左旋转" @click="viz?.rotate(-1)">
                  <RotateCcw :size="14" />
                </button>
              </template>
              向左旋转 90°
            </n-tooltip>
            <n-tooltip>
              <template #trigger>
                <button type="button" class="tool-button icon-only" aria-label="向右旋转" @click="viz?.rotate(1)">
                  <RotateCw :size="14" />
                </button>
              </template>
              向右旋转 90°
            </n-tooltip>
            <n-tooltip>
              <template #trigger>
                <button type="button" class="tool-button icon-only" aria-label="复位视角" @click="viz?.resetView()">
                  <Crosshair :size="14" />
                </button>
              </template>
              复位视角并恢复自动取景
            </n-tooltip>

            <span class="tool-divider" />

            <n-popover
              v-model:show="displayMenuOpen"
              trigger="click"
              placement="bottom-end"
              :show-arrow="false"
              :style="{padding: '8px 10px'}"
            >
              <template #trigger>
                <button
                  type="button"
                  class="tool-button display"
                  :class="{'is-on': anyIconVisible}"
                  aria-label="显示设置"
                  aria-haspopup="true"
                >
                  <Eye v-if="anyIconVisible" :size="14" />
                  <EyeOff v-else :size="14" />
                  <span>显示</span>
                </button>
              </template>
              <div class="display-menu" role="group" aria-label="图标显示">
                <n-checkbox :checked="iconVisible.beltInput" size="small" @update:checked="setIconVisible('beltInput', $event)">
                  <span class="display-item"><i class="display-dot is-input" aria-hidden="true" /><span>传送带入口图标</span></span>
                </n-checkbox>
                <n-checkbox :checked="iconVisible.beltOutput" size="small" @update:checked="setIconVisible('beltOutput', $event)">
                  <span class="display-item"><i class="display-dot is-output" aria-hidden="true" /><span>传送带出口图标</span></span>
                </n-checkbox>
                <n-checkbox :checked="iconVisible.building" size="small" @update:checked="setIconVisible('building', $event)">
                  <span class="display-item"><i class="display-dot is-building" aria-hidden="true" /><span>建筑图标</span></span>
                </n-checkbox>
              </div>
            </n-popover>

            <span class="tool-divider" />

            <n-tooltip>
              <template #trigger>
                <button
                  type="button"
                  class="tool-button icon-only"
                  :class="{'is-on': isExpanded}"
                  :aria-label="isExpanded ? '退出放大' : '放大预览'"
                  @click="toggleExpanded"
                >
                  <Minimize2 v-if="isExpanded" :size="14" />
                  <Maximize2 v-else :size="14" />
                </button>
              </template>
              {{ isExpanded ? '退出放大 (Esc)' : '放大平面预览' }}
            </n-tooltip>
          </div>

          <!-- 建筑吸附详情面板 -->
          <template v-if="selection && pageActive && panel && canOperateScene">
            <div v-if="panel.kind === 'brief'" ref="briefHost" class="planar-brief" :style="briefStyle">
              <BriefCard :panel="panel" :scale="PANEL_SCALE" @close="closeSelection" />
            </div>
            <template v-else>
              <svg v-if="!offscreen" class="planar-tether" aria-hidden="true">
                <path :d="windowTether" />
                <circle :cx="windowPlacement.attachX" :cy="windowPlacement.attachY" r="2.5" />
              </svg>
              <div :key="panel.id" ref="windowHost" class="planar-window" :style="windowStyle">
                <LabWindow
                  v-if="panel.kind === 'lab'"
                  :panel="panel"
                  :bounds="windowBounds"
                  :scale="windowScale"
                  @close="closeSelection"
                />
                <StationWindow
                  v-else
                  :panel="panel"
                  :bounds="windowBounds"
                  :scale="windowScale"
                  @close="closeSelection"
                />
              </div>
            </template>
          </template>

          <!-- 交互提示（独立挂载时展示；嵌入多视图舞台时由外层统一呈递） -->
          <div v-if="!embedded && canOperateScene && !selection" class="planar-hint" aria-hidden="true">
            <span class="hint-full">左键旋转 · 右键平移 · 滚轮缩放 · 点击建筑查看详情</span>
            <span class="hint-compact">拖拽旋转 · 滚轮缩放 · 点击查建筑</span>
          </div>

          <!-- 加载/空蓝图/异常状态覆盖层 -->
          <div v-if="status !== 'ready'" class="planar-state" role="status">
            <template v-if="status === 'idle' || status === 'loading'">
              <n-spin size="small" />
              <span class="planar-state-text">{{ statusMessage }}</span>
            </template>
            <template v-else-if="status === 'empty'">
              <Layers :size="18" class="planar-state-icon" />
              <span class="planar-state-text">该蓝图不包含可展示的建筑记录</span>
            </template>
            <template v-else>
              <AlertCircle :size="18" class="planar-state-icon is-error" />
              <span class="planar-state-text">{{ errorMessage }}</span>
              <n-button size="tiny" secondary @click="loadBlueprint(true)">重试加载</n-button>
            </template>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<style scoped lang="scss">
.planar-inline-slot {
  position: relative;
  width: 100%;
  height: clamp(320px, 44vh, 420px);
  background: var(--ds-bg-app);

  &.is-embedded {
    height: 100%;
  }
}

.planar-expanded-placeholder {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  width: 100%;
  height: 100%;
  color: var(--ds-text-muted);
  font-size: 12px;
  background: var(--ds-bg-panel);
}

.planar-inline-return {
  border: 1px solid var(--ds-border-default);
  border-radius: 4px;
  padding: 4px 10px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-primary);
  font-size: 12px;
  cursor: pointer;
  transition: border-color 150ms ease, color 150ms ease;

  &:hover {
    border-color: var(--ds-brand);
    color: var(--ds-brand);
  }
}

.planar-overlay {
  position: absolute;
  inset: 0;

  &.is-expanded {
    position: fixed;
    inset: 0;
    z-index: 1500;
    display: flex;
    padding: 42px 24px 24px;
    background: color-mix(in srgb, var(--ds-bg-app) 76%, rgb(0 0 0 / 0.56));
    backdrop-filter: blur(6px);
  }
}

.planar-stage {
  position: relative;
  width: 100%;
  height: 100%;
  overflow: hidden;
  container-type: inline-size;
  background: var(--ds-bg-app);

  &.is-expanded {
    border: 1px solid var(--ds-border-strong);
    border-radius: 4px;
    box-shadow: 0 24px 64px rgb(0 0 0 / 0.36);
  }
}

.planar-canvas {
  position: absolute;
  inset: 0;

  :deep(.planar-live-host) {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }
}

.planar-hud {
  position: absolute;
  top: 10px;
  left: 12px;
  z-index: 3;
  display: flex;
  align-items: center;
  gap: 6px;
  max-width: calc(100% - 310px);
  pointer-events: none;
}

.planar-badge {
  display: inline-flex;
  height: 24px;
  flex: 0 0 auto;
  align-items: center;
  gap: 6px;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  padding: 0 8px;
  background: color-mix(in srgb, var(--ds-bg-panel-elevated) 88%, transparent);
  color: var(--ds-text-primary);
  font-size: 12px;
  white-space: nowrap;

  i {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--ds-text-muted);
  }

  &.is-ready i {
    background: var(--ds-success);
  }

  &.is-live i {
    background: var(--ds-brand);
    box-shadow: 0 0 6px var(--ds-brand);
    animation: planar-pulse 1.2s ease-in-out infinite;
  }

  &.is-busy i {
    background: var(--ds-warning);
    animation: planar-pulse 1s ease-in-out infinite;
  }

  &.is-error i {
    background: var(--ds-error);
  }
}

.planar-title {
  display: inline-flex;
  height: 24px;
  min-width: 0;
  align-items: center;
  overflow: hidden;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  padding: 0 8px;
  background: color-mix(in srgb, var(--ds-bg-panel-elevated) 84%, transparent);
  color: var(--ds-text-secondary);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.planar-tools {
  position: absolute;
  top: 10px;
  right: 12px;
  z-index: 3;
  display: flex;
  align-items: center;
  gap: 4px;
}

.tool-button {
  display: inline-flex;
  height: 28px;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  padding: 0 8px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-secondary);
  font-size: 12px;
  cursor: pointer;
  transition: border-color 150ms, color 150ms;

  &.icon-only {
    width: 28px;
    padding: 0;
  }

  &.speed {
    min-width: 40px;
  }

  &.display {
    gap: 5px;
  }

  &:hover:not(:disabled) {
    border-color: var(--ds-border-strong);
    color: var(--ds-text-primary);
  }

  &:disabled {
    cursor: not-allowed;
    opacity: .45;
  }

  &.is-on {
    border-color: var(--ds-brand);
    color: var(--ds-brand);
  }

  &:focus-visible {
    outline: 1px solid var(--ds-brand);
    outline-offset: 1px;
  }
}

.tool-divider {
  width: 1px;
  height: 18px;
  margin: 0 2px;
  background: var(--ds-border-default);
}

.display-menu {
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: 12px;
}

.display-item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.display-dot {
  width: 7px;
  height: 7px;
  flex: 0 0 7px;
  border-radius: 2px;

  &.is-input {
    background: var(--ds-success);
  }

  &.is-output {
    background: var(--ds-warning);
  }

  &.is-building {
    background: var(--ds-save-accent);
  }
}

.planar-brief {
  position: absolute;
  z-index: 3;
}

.planar-window {
  position: absolute;
  z-index: 4;
  display: flex;
}

.planar-tether {
  position: absolute;
  inset: 0;
  z-index: 3;
  width: 100%;
  height: 100%;
  pointer-events: none;

  path {
    fill: none;
    stroke: var(--ds-brand);
    stroke-width: 1;
    opacity: .7;
  }

  circle {
    fill: var(--ds-brand);
  }
}

.planar-hint {
  position: absolute;
  right: 12px;
  bottom: 10px;
  z-index: 2;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  padding: 2px 8px;
  background: color-mix(in srgb, var(--ds-bg-panel-elevated) 82%, transparent);
  color: var(--ds-text-muted);
  font-size: 11px;
  pointer-events: none;
  user-select: none;

  .hint-compact {
    display: none;
  }
}

.planar-state {
  position: absolute;
  inset: 0;
  z-index: 2;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 20px;
  text-align: center;
  background: color-mix(in srgb, var(--ds-bg-panel) 92%, transparent);
}

.planar-state-icon {
  color: var(--ds-text-muted);

  &.is-error {
    color: var(--ds-error);
  }
}

.planar-state-text {
  max-width: 420px;
  color: var(--ds-text-secondary);
  font-size: 12px;
  line-height: 1.5;
}

@keyframes planar-pulse {
  50% {
    opacity: .35;
  }
}

@media (prefers-reduced-motion: reduce) {
  .planar-badge i {
    animation: none !important;
  }

  .tool-button,
  .planar-inline-return {
    transition: none;
  }
}

@container (max-width: 640px) {
  .tool-button.display {
    width: 28px;
    padding: 0;

    span {
      display: none;
    }
  }

  .planar-hud {
    max-width: calc(100% - 250px);
  }
}

@container (max-width: 560px) {
  .planar-hint {
    .hint-full {
      display: none;
    }

    .hint-compact {
      display: inline;
    }
  }
}
</style>
