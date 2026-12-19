<script setup lang="ts">
import {
  AlertCircle,
  ChevronsRight,
  Crosshair,
  Eye,
  EyeOff,
  Layers,
  Loader2,
  Maximize2,
  Minimize2,
  Minus,
  Pause,
  Play,
  Plus,
  RefreshCw,
  RotateCcw,
  RotateCw,
} from '@lucide/vue'
import {
  computed,
  nextTick,
  onActivated,
  onBeforeUnmount,
  onDeactivated,
  onMounted,
  reactive,
  ref,
  shallowRef,
  watch,
} from 'vue'
import {useThemeMode} from '../../composables/useThemeMode'
import type {AlgoVizIconGroup} from '../../packages/algorithm-viz/src'
import type {FloorplanTheme} from '../../packages/blueprint-charts/src'
import {accountSessionKey} from '../../pages/services/account'
import {
  BlueprintEditorBridge,
  type BlueprintViewerBridgeState,
} from '../../pages/services/dysonSphere/blueprint-editor-bridge'
import {BLUEPRINT_PREVIEW_BUILDING_LIMIT} from '../../pages/services/dysonSphere/blueprint-preview-host'
import {ForumError} from '../../services/forum'
import {
  buildForumBlueprintCacheKey,
  claimPooled3dInstance,
  ensureForumBlueprintCode,
  ensureRenderedFloorplan,
  evictPooled3dInstance,
  hasPooled3dInstance,
  hasPooledPlanarInstance,
  parkPooled3dInstance,
  peekForumBlueprintCode,
  peekRenderedFloorplan,
  readForumBlueprintPrefs,
  syncForumBlueprintCacheSession,
  writeForumBlueprintPrefs,
  type CachedFloorplanRender,
  type ForumBlueprintChartViewState,
  type ForumBlueprintViewMode,
  type Pooled3dCallbacks,
  type Pooled3dInstance,
} from '../../services/forum-blueprint-preview-cache'
import type {ForumResource} from '../../types/forum'
import {defineResilientAsyncComponent} from '../../utils/async-component'
import OrbitalLoader from '../common/orbital-loader.vue'

// =============== 论坛蓝图多视图预览舞台 ===============
// 职责：提供「工程图（默认纯净版 + 可选建筑图标） / 平面预览 / 立体预览」统一预览舞台，
//       顶栏采用一体化 34px 细线工具条，三类画布均具备页内免卸载保活与跨页会话级活实例池缓存。
// 使用：由 components/forum/forum-resource-card.vue 按需挂载于蓝图卡片下方。
// 边界：
//   1. 工程图复用离屏成图缓存；平面预览页内 v-show 保活 + 离页停靠 planarLivePool；
//      立体预览经官方 BlueprintEditorBridge（retainOnDeactivate + 主题隔离）页内暂停保活 + 离页停靠 viewer3dLivePool；
//   2. 切换账号或切服时由缓存中心统一释放全部活 WebGL 实例并清空缓存。

const ForumBlueprintPlanarPreview = defineResilientAsyncComponent(() => import('./forum-blueprint-planar-preview.vue'))

interface PlanarPreviewExposed {
  hasSelection: () => boolean
  clearSelection: () => void
  isDisplayMenuOpen: () => boolean
  togglePause: () => void
  cycleSpeed: () => void
  skipReplay: () => void
  replayAnimation: () => void
  rotateLeft: () => void
  rotateRight: () => void
  resetView: () => void
  setIconVisible: (group: AlgoVizIconGroup, visible: boolean) => void
}

const props = defineProps<{
  readonly resource: ForumResource
}>()

const {themeMode, isThemeReady, loadThemeMode} = useThemeMode()
const chartTheme = computed<FloorplanTheme>(() => (themeMode.value === 'dark' ? 'dark' : 'light'))

const rootRef = ref<HTMLDivElement | null>(null)
const chartViewportRef = ref<HTMLDivElement | null>(null)
const chartCanvasRef = ref<HTMLCanvasElement | null>(null)
const viewer3dMountRef = ref<HTMLDivElement | null>(null)
const planarRef = ref<PlanarPreviewExposed | null>(null)

// =============== 单资源偏好与首帧缓存命中初始化 ===============
const initialSessionKey = accountSessionKey.value
const initialCacheKey = buildForumBlueprintCacheKey(props.resource)
const initialPrefs = readForumBlueprintPrefs(initialSessionKey, initialCacheKey)
const initialCodeHit = peekForumBlueprintCode(initialSessionKey, props.resource)
const initialChartHit = initialPrefs.mode === 'chart'
  ? peekRenderedFloorplan(initialSessionKey, props.resource, chartTheme.value, initialPrefs.recipeIcons)
  : undefined
const initialHasPooledPlanar = hasPooledPlanarInstance(initialSessionKey, initialCacheKey)
const initialHasPooled3d = hasPooled3dInstance(initialSessionKey, initialCacheKey)

const activeMode = ref<ForumBlueprintViewMode>(initialPrefs.mode)
const recipeIcons = ref<boolean>(initialPrefs.recipeIcons)
const chartView = reactive<{
  -readonly [K in keyof ForumBlueprintChartViewState]: ForumBlueprintChartViewState[K]
}>({
  zoomMode: initialPrefs.chartView.zoomMode,
  manualZoom: initialPrefs.chartView.manualZoom,
  panX: initialPrefs.chartView.panX,
  panY: initialPrefs.chartView.panY,
})

// 平面预览首次切入时挂载，之后页内保持挂载（v-show），避免切换标签反复重建组件与 WebGL。
const planarMounted = ref(initialPrefs.mode === 'planar')
const planarDisplayMenuOpen = ref(false)
const expanded = ref(false)
const pageActive = ref(true)
const inViewport = ref(Boolean(initialChartHit || initialCodeHit || initialHasPooledPlanar || initialHasPooled3d))

// =============== 工程图（chart）状态与交互 ===============
type ChartStatus = 'idle' | 'loading' | 'ready' | 'empty' | 'error'
const chartStatus = ref<ChartStatus>(
  initialChartHit ? (initialChartHit.entities > 0 ? 'ready' : 'empty') : 'idle',
)
const chartRender = shallowRef<CachedFloorplanRender | null>(initialChartHit ?? null)
const chartRefreshing = ref(false)
const chartStatusMessage = ref('等待生成蓝图工程图…')
const chartError = ref('')

const viewportSize = reactive({width: 0, height: 0})
const isDraggingChart = ref(false)

let chartLoadVersion = 0
let loadedChartSignature = initialChartHit
  ? `${initialSessionKey}\n${initialCacheKey}\n${chartTheme.value}\n${initialPrefs.recipeIcons ? '1' : '0'}`
  : ''

const CHART_SIDE_PAD = 16
const CHART_TOP_PAD = 12
const CHART_BOTTOM_PAD = 14
const MAX_CHART_ZOOM = 4

const chartFitScale = computed(() => {
  const render = chartRender.value
  if (!render || !render.width || !render.height || !viewportSize.width || !viewportSize.height) return 1
  const availW = Math.max(80, viewportSize.width - CHART_SIDE_PAD * 2)
  const availH = Math.max(80, viewportSize.height - CHART_TOP_PAD - CHART_BOTTOM_PAD)
  return Math.min(availW / render.width, availH / render.height)
})

const chartEffectiveScale = computed(() => {
  if (chartView.zoomMode === 'fit') return chartFitScale.value
  return chartView.manualZoom
})

const chartZoomPercent = computed(() => Math.max(1, Math.round(chartEffectiveScale.value * 100)))

const chartBaseCenter = computed(() => ({
  x: viewportSize.width / 2,
  y: CHART_TOP_PAD + Math.max(0, viewportSize.height - CHART_TOP_PAD - CHART_BOTTOM_PAD) / 2,
}))

const chartCanvasStyle = computed(() => {
  const render = chartRender.value
  if (!render || !viewportSize.width || !viewportSize.height) {
    return {opacity: '0'}
  }
  const scale = chartEffectiveScale.value
  const originX = chartBaseCenter.value.x + chartView.panX - (render.width * scale) / 2
  const originY = chartBaseCenter.value.y + chartView.panY - (render.height * scale) / 2
  return {
    width: `${render.width}px`,
    height: `${render.height}px`,
    transform: `translate3d(${originX}px, ${originY}px, 0) scale(${scale})`,
  }
})

function persistPrefs(): void {
  const sessionKey = accountSessionKey.value
  const cacheKey = buildForumBlueprintCacheKey(props.resource)
  writeForumBlueprintPrefs(sessionKey, cacheKey, {
    mode: activeMode.value,
    recipeIcons: recipeIcons.value,
    chartView: {
      zoomMode: chartView.zoomMode,
      manualZoom: chartView.manualZoom,
      panX: chartView.panX,
      panY: chartView.panY,
    },
  })
}

function paintDisplayCanvas(): void {
  const canvas = chartCanvasRef.value
  const render = chartRender.value
  if (!canvas || !render) return
  if (canvas.width !== render.width) canvas.width = render.width
  if (canvas.height !== render.height) canvas.height = render.height
  const ctx = canvas.getContext('2d')
  if (!ctx) return
  ctx.setTransform(1, 0, 0, 1, 0, 0)
  ctx.clearRect(0, 0, render.width, render.height)
  ctx.drawImage(render.canvas, 0, 0)
}

watch([chartCanvasRef, chartRender], () => {
  paintDisplayCanvas()
}, {flush: 'post', immediate: true})

function clampChartZoom(nextScale: number): number {
  const minZoom = Math.min(0.15, chartFitScale.value * 0.55)
  return Math.max(minZoom, Math.min(MAX_CHART_ZOOM, nextScale))
}

function zoomChartAt(nextScaleRaw: number, anchorX: number, anchorY: number): void {
  const render = chartRender.value
  if (!render || !viewportSize.width || !viewportSize.height) return
  const oldScale = chartEffectiveScale.value
  const nextScale = clampChartZoom(nextScaleRaw)
  if (Math.abs(nextScale - oldScale) < 1e-4) return

  const center = chartBaseCenter.value
  const oldOriginX = center.x + chartView.panX - (render.width * oldScale) / 2
  const oldOriginY = center.y + chartView.panY - (render.height * oldScale) / 2
  const canvasX = (anchorX - oldOriginX) / oldScale
  const canvasY = (anchorY - oldOriginY) / oldScale

  const nextOriginX = anchorX - canvasX * nextScale
  const nextOriginY = anchorY - canvasY * nextScale

  chartView.zoomMode = 'manual'
  chartView.manualZoom = nextScale
  chartView.panX = nextOriginX - center.x + (render.width * nextScale) / 2
  chartView.panY = nextOriginY - center.y + (render.height * nextScale) / 2
  persistPrefs()
}

function onChartWheel(event: WheelEvent): void {
  if (chartStatus.value !== 'ready' || !chartViewportRef.value) return
  const rect = chartViewportRef.value.getBoundingClientRect()
  const mx = event.clientX - rect.left
  const my = event.clientY - rect.top
  const factor = Math.exp(-event.deltaY * 0.0014)
  zoomChartAt(chartEffectiveScale.value * factor, mx, my)
}

function stepChartZoom(multiplier: number): void {
  if (chartStatus.value !== 'ready') return
  zoomChartAt(chartEffectiveScale.value * multiplier, chartBaseCenter.value.x, chartBaseCenter.value.y)
}

function resetChartView(): void {
  chartView.zoomMode = 'fit'
  chartView.manualZoom = 1
  chartView.panX = 0
  chartView.panY = 0
  persistPrefs()
}

function toggleChartFitOrNative(anchorX?: number, anchorY?: number): void {
  if (chartStatus.value !== 'ready') return
  const nearFit = chartView.zoomMode === 'fit'
    || (Math.abs(chartEffectiveScale.value - chartFitScale.value) < 0.03
      && Math.abs(chartView.panX) < 6
      && Math.abs(chartView.panY) < 6)
  if (!nearFit) {
    resetChartView()
    return
  }
  const targetScale = chartFitScale.value < 0.92 ? 1 : Math.min(MAX_CHART_ZOOM, chartFitScale.value * 1.8)
  zoomChartAt(targetScale, anchorX ?? chartBaseCenter.value.x, anchorY ?? chartBaseCenter.value.y)
}

function onChartDoubleClick(event: MouseEvent): void {
  if (chartStatus.value !== 'ready' || !chartViewportRef.value) return
  const rect = chartViewportRef.value.getBoundingClientRect()
  toggleChartFitOrNative(event.clientX - rect.left, event.clientY - rect.top)
}

let dragPointerId = -1
let dragLastX = 0
let dragLastY = 0
let dragMoved = false

function onChartPointerDown(event: PointerEvent): void {
  if (event.button !== 0 || chartStatus.value !== 'ready' || !chartViewportRef.value) return
  dragPointerId = event.pointerId
  dragLastX = event.clientX
  dragLastY = event.clientY
  dragMoved = false
  isDraggingChart.value = true
  chartViewportRef.value.setPointerCapture(event.pointerId)
}

function onChartPointerMove(event: PointerEvent): void {
  if (!isDraggingChart.value || event.pointerId !== dragPointerId) return
  const dx = event.clientX - dragLastX
  const dy = event.clientY - dragLastY
  if (!dragMoved && Math.hypot(dx, dy) < 2) return
  dragMoved = true
  dragLastX = event.clientX
  dragLastY = event.clientY
  if (chartView.zoomMode === 'fit') {
    chartView.zoomMode = 'manual'
    chartView.manualZoom = chartFitScale.value
  }
  chartView.panX += dx
  chartView.panY += dy
}

function finishChartDrag(event: PointerEvent): void {
  if (!isDraggingChart.value || event.pointerId !== dragPointerId) return
  isDraggingChart.value = false
  dragPointerId = -1
  if (chartViewportRef.value?.hasPointerCapture(event.pointerId)) {
    chartViewportRef.value.releasePointerCapture(event.pointerId)
  }
  if (dragMoved) persistPrefs()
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

let unmounted = false

async function loadChart(force = false): Promise<void> {
  const sessionKey = accountSessionKey.value
  const inlineCode = props.resource.blueprintCode?.trim() ?? ''
  if (!sessionKey && !inlineCode) return

  const cacheKey = buildForumBlueprintCacheKey(props.resource)
  const theme = chartTheme.value
  const showIcons = recipeIcons.value
  const signature = `${sessionKey}\n${cacheKey}\n${theme}\n${showIcons ? '1' : '0'}`

  if (!force && signature === loadedChartSignature && (chartStatus.value === 'ready' || chartStatus.value === 'empty')) {
    return
  }

  if (!force) {
    const cached = peekRenderedFloorplan(sessionKey, props.resource, theme, showIcons)
    if (cached) {
      loadedChartSignature = signature
      chartError.value = ''
      chartRefreshing.value = false
      chartRender.value = cached
      chartStatus.value = cached.entities > 0 ? 'ready' : 'empty'
      return
    }
  }

  const version = ++chartLoadVersion
  loadedChartSignature = signature
  chartError.value = ''

  const hasExistingCanvas = Boolean(chartRender.value && chartStatus.value === 'ready' && !force)
  if (hasExistingCanvas) {
    chartRefreshing.value = true
  } else {
    chartStatus.value = 'loading'
    chartStatusMessage.value = peekForumBlueprintCode(sessionKey, props.resource)
      ? '正在绘制蓝图工程图…'
      : '正在读取蓝图编码…'
  }

  const isCurrent = (): boolean => version === chartLoadVersion && !unmounted && accountSessionKey.value === sessionKey

  try {
    const rendered = await ensureRenderedFloorplan(sessionKey, props.resource, {
      theme,
      recipeIcons: showIcons,
      force,
    })
    if (!isCurrent()) return
    chartRender.value = rendered
    chartStatus.value = rendered.entities > 0 ? 'ready' : 'empty'
  } catch (error) {
    if (!isCurrent()) return
    loadedChartSignature = ''
    if (!hasExistingCanvas) {
      chartStatus.value = 'error'
      chartError.value = formatPreviewError(error)
    }
  } finally {
    if (version === chartLoadVersion && !unmounted) {
      chartRefreshing.value = false
    }
  }
}

function toggleRecipeIcons(): void {
  recipeIcons.value = !recipeIcons.value
  persistPrefs()
  if (activeMode.value === 'chart' && inViewport.value) {
    void loadChart(false)
  }
}

// =============== 平面预览（planar）状态汇总 ===============
const planarState = reactive<{
  status: 'idle' | 'loading' | 'ready' | 'empty' | 'error'
  buildingCount: number
  replaying: boolean
  progressObjects: number
  paused: boolean
  speed: number
  canOperate: boolean
  hasSelection: boolean
  iconVisible: {beltInput: boolean; beltOutput: boolean; building: boolean}
}>({
  status: 'idle',
  buildingCount: 0,
  replaying: false,
  progressObjects: 0,
  paused: false,
  speed: 1,
  canOperate: false,
  hasSelection: false,
  iconVisible: {beltInput: true, beltOutput: true, building: true},
})

const planarAnyIconVisible = computed(
  () => planarState.iconVisible.beltInput || planarState.iconVisible.beltOutput || planarState.iconVisible.building,
)

function onPlanarStatusChange(payload: {
  status: 'idle' | 'loading' | 'ready' | 'empty' | 'error'
  buildingCount: number
  replaying: boolean
  progressObjects: number
  paused: boolean
  speed: number
  canOperate: boolean
  hasSelection: boolean
  iconVisible: {beltInput: boolean; beltOutput: boolean; building: boolean}
}): void {
  planarState.status = payload.status
  planarState.buildingCount = payload.buildingCount
  planarState.replaying = payload.replaying
  planarState.progressObjects = payload.progressObjects
  planarState.paused = payload.paused
  planarState.speed = payload.speed
  planarState.canOperate = payload.canOperate
  planarState.hasSelection = payload.hasSelection
  planarState.iconVisible.beltInput = payload.iconVisible.beltInput
  planarState.iconVisible.beltOutput = payload.iconVisible.beltOutput
  planarState.iconVisible.building = payload.iconVisible.building
}

function setPlanarIconVisible(group: AlgoVizIconGroup, visible: boolean): void {
  planarRef.value?.setIconVisible(group, visible)
}

// =============== 立体蓝图预览（3d）会话级活实例池调度 ===============
const viewer3dState = reactive<{
  loading: boolean
  ready: boolean
  error: string
  buildingCount: number
  notice: string
  loadingLabel: string
}>({
  loading: false,
  ready: false,
  error: '',
  buildingCount: 0,
  notice: '',
  loadingLabel: '正在加载模型',
})

let active3d: Pooled3dInstance | null = null
let active3dSession = ''
let active3dKey = ''
let viewer3dVersion = 0

function bind3dCallbacks(instance: Pooled3dInstance): void {
  instance.callbacks.onReady = (payload) => {
    instance.buildingCount = payload.buildingCount
    instance.loaded = !payload.blank
    viewer3dState.buildingCount = payload.buildingCount
    viewer3dState.ready = !payload.blank
    viewer3dState.loading = false
    viewer3dState.error = ''
  }
  instance.callbacks.onError = (payload) => {
    if (payload.code === 'PREVIEW_E_LIMIT') {
      instance.notice = payload.message
      viewer3dState.notice = payload.message
      return
    }
    viewer3dState.error = payload.message
    viewer3dState.loading = false
    viewer3dState.ready = false
  }
  instance.callbacks.onStateChange = (state: BlueprintViewerBridgeState) => {
    viewer3dState.loading = state.loading
    if (state.error) viewer3dState.error = state.error
    if (state.buildingCount > 0) {
      instance.buildingCount = state.buildingCount
      viewer3dState.buildingCount = state.buildingCount
    }
  }
}

function disposeActive3d(): void {
  if (!active3d) return
  active3d.callbacks.onReady = undefined
  active3d.callbacks.onError = undefined
  active3d.callbacks.onStateChange = undefined
  active3d.bridge.dispose()
  active3d.hostEl.remove()
  active3d = null
  active3dSession = ''
  active3dKey = ''
}

function releaseOrPark3dInstance(): void {
  if (!active3d) return
  const inst = active3d
  const sessionKey = active3dSession
  const poolKey = active3dKey
  const canPark = Boolean(poolKey && inst.loaded && !viewer3dState.error)

  active3d = null
  active3dSession = ''
  active3dKey = ''

  if (canPark) {
    parkPooled3dInstance(sessionKey, poolKey, inst)
  } else {
    inst.callbacks.onReady = undefined
    inst.callbacks.onError = undefined
    inst.callbacks.onStateChange = undefined
    inst.bridge.dispose()
    inst.hostEl.remove()
  }
}

function syncActive3dTheme(): void {
  if (!active3d) return
  const next = themeMode.value
  if (active3d.theme !== next) {
    active3d.bridge.setTheme(next)
    active3d.theme = next
  }
}

function ensure3dActive(): void {
  if (activeMode.value !== '3d' || !active3d) return
  syncActive3dTheme()
  if (!active3d.bridge.isReady()) {
    void active3d.bridge.activate()
  }
}

async function activate3d(force = false): Promise<void> {
  const sessionKey = accountSessionKey.value
  const inlineCode = props.resource.blueprintCode?.trim() ?? ''
  if (!sessionKey && !inlineCode) return

  const cacheKey = buildForumBlueprintCacheKey(props.resource)

  // 同资源已挂载活实例：直接恢复帧循环，零重载瞬切。
  if (!force && active3d && active3dKey === cacheKey && active3dSession === sessionKey) {
    syncActive3dTheme()
    viewer3dState.error = ''
    viewer3dState.buildingCount = active3d.buildingCount
    viewer3dState.notice = active3d.notice
    viewer3dState.ready = active3d.loaded
    viewer3dState.loading = !active3d.loaded
    void active3d.bridge.activate()
    return
  }

  const version = ++viewer3dVersion
  const isCurrent = (): boolean => version === viewer3dVersion && !unmounted && accountSessionKey.value === sessionKey

  if (force) {
    evictPooled3dInstance(sessionKey, cacheKey)
    disposeActive3d()
  } else {
    // 优先认领会话池内已构建好的立体预览活实例（离开帖子重返秒开）。
    const pooled = claimPooled3dInstance(sessionKey, cacheKey)
    if (pooled) {
      releaseOrPark3dInstance()
      if (!viewer3dMountRef.value) {
        await nextTick()
        if (!isCurrent()) {
          parkPooled3dInstance(sessionKey, cacheKey, pooled)
          return
        }
      }
      if (!viewer3dMountRef.value) {
        parkPooled3dInstance(sessionKey, cacheKey, pooled)
        return
      }
      active3d = pooled
      active3dSession = sessionKey
      active3dKey = cacheKey
      bind3dCallbacks(pooled)
      viewer3dMountRef.value.replaceChildren(pooled.hostEl)
      viewer3dState.error = ''
      viewer3dState.loading = false
      viewer3dState.ready = pooled.loaded
      viewer3dState.buildingCount = pooled.buildingCount
      viewer3dState.notice = pooled.notice
      syncActive3dTheme()
      if (activeMode.value === '3d') {
        void pooled.bridge.activate()
      }
      return
    }
  }

  releaseOrPark3dInstance()
  viewer3dState.loading = true
  viewer3dState.ready = false
  viewer3dState.error = ''
  viewer3dState.notice = ''
  viewer3dState.loadingLabel = peekForumBlueprintCode(sessionKey, props.resource)
    ? '正在加载立体模型…'
    : '正在读取蓝图编码…'

  try {
    const code = await ensureForumBlueprintCode(sessionKey, props.resource, force)
    if (!isCurrent() || activeMode.value !== '3d') return
    viewer3dState.loadingLabel = '正在加载立体模型…'
    if (!viewer3dMountRef.value) await nextTick()
    if (!isCurrent() || activeMode.value !== '3d' || !viewer3dMountRef.value) return

    const hostEl = window.document.createElement('div')
    hostEl.className = 'bp-3d-live-host'
    viewer3dMountRef.value.replaceChildren(hostEl)

    const callbacks: Pooled3dCallbacks = {}
    const bridge = new BlueprintEditorBridge({
      retainOnDeactivate: true,
      inputs: {
        container: () => hostEl,
        blueprint: () => ({code, revision: 0}),
        interactive: () => false,
        focusIndex: () => null,
        selectedBuildings: () => [],
        maxBuildings: () => BLUEPRINT_PREVIEW_BUILDING_LIMIT,
      },
      theme: {
        read: () => themeMode.value,
        isReady: () => isThemeReady.value,
      },
      events: {
        onReady: value => callbacks.onReady?.(value),
        onSelect: () => {},
        onError: value => callbacks.onError?.(value),
        onStateChange: state => callbacks.onStateChange?.(state),
      },
    })

    const instance: Pooled3dInstance = {
      hostEl,
      bridge,
      callbacks,
      code,
      buildingCount: 0,
      notice: '',
      theme: themeMode.value,
      loaded: false,
    }
    bind3dCallbacks(instance)
    active3d = instance
    active3dSession = sessionKey
    active3dKey = cacheKey
    await bridge.activate()
  } catch (error) {
    if (!isCurrent()) return
    disposeActive3d()
    viewer3dState.loading = false
    viewer3dState.ready = false
    viewer3dState.error = formatPreviewError(error)
  }
}

function resetViewerCamera(): void {
  ensure3dActive()
  active3d?.bridge.resetCamera()
}

// =============== 视图切换与全屏控制 ===============
const modeOptions: ReadonlyArray<{readonly value: ForumBlueprintViewMode; readonly label: string; readonly compact: string}> = [
  {value: 'chart', label: '工程图', compact: '工程图'},
  {value: 'planar', label: '平面预览', compact: '平面'},
  {value: '3d', label: '立体预览', compact: '立体'},
]

function selectMode(mode: ForumBlueprintViewMode): void {
  if (activeMode.value === mode) return
  if (activeMode.value === '3d') {
    active3d?.bridge.deactivate()
  }
  if (activeMode.value === 'planar') {
    planarDisplayMenuOpen.value = false
  }
  activeMode.value = mode
  inViewport.value = true
  persistPrefs()

  if (mode === 'chart') {
    void loadChart(false)
    void nextTick(() => {
      observeChartViewport()
      paintDisplayCanvas()
    })
  } else if (mode === 'planar') {
    planarMounted.value = true
  } else {
    void activate3d(false)
  }
}

function toggleExpanded(): void {
  expanded.value = !expanded.value
}

function closeExpanded(): void {
  expanded.value = false
}

const onKeydown = (event: KeyboardEvent): void => {
  if (event.key !== 'Escape' || !pageActive.value) return
  if (planarDisplayMenuOpen.value) return
  if (activeMode.value === 'planar' && planarRef.value?.hasSelection()) {
    planarRef.value.clearSelection()
    event.preventDefault()
    event.stopPropagation()
    return
  }
  if (expanded.value) {
    closeExpanded()
    event.preventDefault()
    event.stopPropagation()
  }
}

// =============== 顶栏事实读数与底部静默提示 ===============
const activeCountText = computed(() => {
  if (activeMode.value === 'chart') {
    if (chartStatus.value === 'ready' && chartRender.value) {
      return `${chartRender.value.entities.toLocaleString('zh-CN')} 建筑`
    }
    return ''
  }
  if (activeMode.value === 'planar') {
    if (planarState.status === 'ready') {
      if (planarState.replaying) {
        return `装配回放 ${planarState.progressObjects.toLocaleString('zh-CN')}/${planarState.buildingCount.toLocaleString('zh-CN')}`
      }
      return `${planarState.buildingCount.toLocaleString('zh-CN')} 建筑`
    }
    return ''
  }
  if (viewer3dState.ready && viewer3dState.buildingCount > 0) {
    return `${viewer3dState.buildingCount.toLocaleString('zh-CN')} 建筑`
  }
  return ''
})

const activeHint = computed<{full: string; compact: string} | null>(() => {
  if (activeMode.value === 'chart' && chartStatus.value === 'ready') {
    return {full: '滚轮缩放 · 左键拖拽平移 · 双击切换原尺寸', compact: '滚轮缩放 · 拖拽平移'}
  }
  if (activeMode.value === 'planar' && planarState.canOperate && !planarState.hasSelection) {
    return {full: '左键旋转 · 右键平移 · 滚轮缩放 · 点击建筑查看详情', compact: '拖拽旋转 · 滚轮缩放'}
  }
  if (activeMode.value === '3d' && viewer3dState.ready && !viewer3dState.error) {
    return {full: '左键拖动平移 · 右键拖动旋转 · 滚轮缩放', compact: '左键平移 · 右键旋转 · 滚轮缩放'}
  }
  return null
})

// =============== 视口尺寸与懒加载观察 ===============
let viewportObserver: IntersectionObserver | null = null
let chartResizeObserver: ResizeObserver | null = null

function observeChartViewport(): void {
  chartResizeObserver?.disconnect()
  const el = chartViewportRef.value
  if (!el) return
  if (el.clientWidth > 0 && el.clientHeight > 0) {
    viewportSize.width = el.clientWidth
    viewportSize.height = el.clientHeight
  }
  chartResizeObserver = new ResizeObserver(entries => {
    for (const entry of entries) {
      if (entry.contentRect.width > 0 && entry.contentRect.height > 0) {
        viewportSize.width = entry.contentRect.width
        viewportSize.height = entry.contentRect.height
      }
    }
  })
  chartResizeObserver.observe(el)
}

watch(chartViewportRef, () => {
  observeChartViewport()
}, {flush: 'post'})

watch(expanded, () => {
  void nextTick(() => {
    observeChartViewport()
  })
})

// =============== 资源、会话与主题同步 ===============
function syncResourceContext(): void {
  const sessionKey = accountSessionKey.value
  const cacheKey = buildForumBlueprintCacheKey(props.resource)
  const prefs = readForumBlueprintPrefs(sessionKey, cacheKey)

  releaseOrPark3dInstance()
  viewer3dVersion++

  activeMode.value = prefs.mode
  recipeIcons.value = prefs.recipeIcons
  planarMounted.value = prefs.mode === 'planar'
  planarDisplayMenuOpen.value = false
  chartView.zoomMode = prefs.chartView.zoomMode
  chartView.manualZoom = prefs.chartView.manualZoom
  chartView.panX = prefs.chartView.panX
  chartView.panY = prefs.chartView.panY

  const cachedCode = peekForumBlueprintCode(sessionKey, props.resource)
  loadedChartSignature = ''
  chartError.value = ''
  chartRefreshing.value = false
  viewer3dState.loading = false
  viewer3dState.ready = false
  viewer3dState.error = ''
  viewer3dState.buildingCount = 0
  viewer3dState.notice = ''

  const cachedChart = peekRenderedFloorplan(sessionKey, props.resource, chartTheme.value, recipeIcons.value)
  if (cachedChart) {
    chartRender.value = cachedChart
    chartStatus.value = cachedChart.entities > 0 ? 'ready' : 'empty'
    loadedChartSignature = `${sessionKey}\n${cacheKey}\n${chartTheme.value}\n${recipeIcons.value ? '1' : '0'}`
    if (activeMode.value === 'chart') inViewport.value = true
  } else {
    chartRender.value = null
    chartStatus.value = 'idle'
    if (cachedCode || hasPooledPlanarInstance(sessionKey, cacheKey) || hasPooled3dInstance(sessionKey, cacheKey)) {
      inViewport.value = true
    }
  }
}

watch(accountSessionKey, (nextKey) => {
  syncForumBlueprintCacheSession(nextKey)
  loadedChartSignature = ''
  if (!nextKey && props.resource.source !== 'inline') {
    chartLoadVersion++
    viewer3dVersion++
    expanded.value = false
    chartRender.value = null
    chartStatus.value = 'idle'
    disposeActive3d()
    viewer3dState.loading = false
    viewer3dState.ready = false
    viewer3dState.error = ''
    viewer3dState.buildingCount = 0
  }
})

watch(
  [
    () => props.resource.id,
    () => props.resource.sha256,
    () => props.resource.source,
    () => props.resource.blueprintCode,
  ],
  () => {
    syncResourceContext()
    if (!inViewport.value) return
    if (activeMode.value === 'chart') void loadChart(false)
    else if (activeMode.value === '3d') void activate3d(false)
  },
)

watch([inViewport, accountSessionKey, chartTheme], ([visible]) => {
  if (!visible) return
  if (activeMode.value === 'chart') {
    void loadChart(false)
  } else if (activeMode.value === '3d') {
    void activate3d(false)
  }
})

watch(themeMode, () => {
  syncActive3dTheme()
})

onMounted(() => {
  void loadThemeMode()
  document.addEventListener('keydown', onKeydown, true)
  observeChartViewport()

  if (inViewport.value) {
    if (activeMode.value === 'chart') void loadChart(false)
    else if (activeMode.value === '3d') void activate3d(false)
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
  void nextTick(() => {
    observeChartViewport()
    paintDisplayCanvas()
    if (activeMode.value === '3d') {
      ensure3dActive()
    }
  })
})

onDeactivated(() => {
  pageActive.value = false
  planarDisplayMenuOpen.value = false
  expanded.value = false
  active3d?.bridge.deactivate()
})

onBeforeUnmount(() => {
  unmounted = true
  chartLoadVersion++
  viewer3dVersion++
  document.removeEventListener('keydown', onKeydown, true)
  viewportObserver?.disconnect()
  viewportObserver = null
  chartResizeObserver?.disconnect()
  chartResizeObserver = null
  planarDisplayMenuOpen.value = false
  expanded.value = false
  releaseOrPark3dInstance()
})
</script>

<template>
  <!-- ~ 论坛蓝图多视图预览舞台 -->
  <!-- * 说明：采用一体化 34px 细线顶栏 + 100% 无遮挡画布，默认展示纯净工程图（可选叠加建筑图标），支持免重载切换平面与立体预览 -->
  <!-- * 交互：顶部左侧下划线页签切视图并附静默建筑计数，右侧按模式提供扁平无框控制按钮与全屏放大，支持 Esc 退出 -->
  <!-- * 边界：三种视图均接入会话级缓存与活实例池，页内切签与离页重返均可瞬时恢复；切号时自动清理全部 GPU 资源 -->
  <div ref="rootRef" class="bp-inline-slot">
    <div v-if="expanded" class="bp-expanded-placeholder">
      <span>正在全屏查看蓝图预览</span>
      <button type="button" class="bp-inline-return" @click="closeExpanded">返回文章位置</button>
    </div>

    <Teleport to="body" :disabled="!expanded">
      <div
        class="bp-overlay"
        :class="{'is-expanded': expanded}"
        @click.self="expanded && closeExpanded()"
      >
        <div class="bp-stage" :class="{'is-expanded': expanded}">
          <!-- 一体化细线顶栏（零悬浮贴纸，不遮挡下方星体或图纸） -->
          <div class="bp-bar">
            <div class="bp-bar-left">
              <div class="bp-tabs" role="tablist" aria-label="蓝图预览模式">
                <button
                  v-for="option in modeOptions"
                  :key="option.value"
                  type="button"
                  role="tab"
                  class="bp-tab"
                  :class="{'is-active': activeMode === option.value}"
                  :aria-selected="activeMode === option.value"
                  @click="selectMode(option.value)"
                >
                  <span class="tab-full">{{ option.label }}</span>
                  <span class="tab-compact">{{ option.compact }}</span>
                </button>
              </div>

              <template v-if="activeCountText">
                <span class="bar-sep is-count-sep" :class="{'is-always-visible': expanded}" aria-hidden="true" />
                <n-tooltip :disabled="!viewer3dState.notice || activeMode !== '3d'">
                  <template #trigger>
                    <span class="bp-count type-mono" :class="{'is-always-visible': expanded}">
                      {{ activeCountText }}
                    </span>
                  </template>
                  {{ viewer3dState.notice }}
                </n-tooltip>
              </template>

              <template v-if="expanded">
                <span class="bar-sep" aria-hidden="true" />
                <span class="bp-title" :title="resource.name">{{ resource.name }}</span>
              </template>
            </div>

            <!-- 右侧扁平模式工具栏 -->
            <div class="bp-bar-right" role="toolbar" aria-label="蓝图预览控制">
              <!-- 工程图工具 -->
              <template v-if="activeMode === 'chart' && chartStatus === 'ready'">
                <n-tooltip>
                  <template #trigger>
                    <button
                      type="button"
                      class="bar-btn is-toggle"
                      :class="{'is-on': recipeIcons}"
                      :aria-pressed="recipeIcons"
                      aria-label="切换建筑产物图标"
                      @click="toggleRecipeIcons"
                    >
                      <Loader2 v-if="chartRefreshing" :size="13" class="bp-spin" />
                      <Eye v-else-if="recipeIcons" :size="13" />
                      <EyeOff v-else :size="13" />
                      <span class="bar-btn-label">建筑图标</span>
                    </button>
                  </template>
                  {{ recipeIcons ? '隐藏建筑产物图标，返回纯净工程图' : '在生产设备上叠加建筑产物图标' }}
                </n-tooltip>

                <span class="bar-sep" aria-hidden="true" />

                <n-tooltip>
                  <template #trigger>
                    <button type="button" class="bar-btn is-icon" aria-label="缩小" @click="stepChartZoom(1 / 1.25)">
                      <Minus :size="13" />
                    </button>
                  </template>
                  缩小视图
                </n-tooltip>

                <n-tooltip>
                  <template #trigger>
                    <button
                      type="button"
                      class="bar-btn is-zoom type-mono"
                      aria-label="切换适应窗口与原尺寸"
                      @click="toggleChartFitOrNative()"
                    >
                      {{ chartZoomPercent }}%
                    </button>
                  </template>
                  点击在适应窗口与 100% 之间切换
                </n-tooltip>

                <n-tooltip>
                  <template #trigger>
                    <button type="button" class="bar-btn is-icon" aria-label="放大" @click="stepChartZoom(1.25)">
                      <Plus :size="13" />
                    </button>
                  </template>
                  放大视图
                </n-tooltip>

                <n-tooltip>
                  <template #trigger>
                    <button type="button" class="bar-btn is-icon" aria-label="适应窗口" @click="resetChartView">
                      <Crosshair :size="13" />
                    </button>
                  </template>
                  适应窗口并居中
                </n-tooltip>

                <span class="bar-sep" aria-hidden="true" />
              </template>

              <!-- 平面预览工具 -->
              <template v-else-if="activeMode === 'planar' && planarState.canOperate">
                <template v-if="planarState.replaying">
                  <n-tooltip>
                    <template #trigger>
                      <button
                        type="button"
                        class="bar-btn is-icon"
                        :class="{'is-on': planarState.paused}"
                        :aria-label="planarState.paused ? '继续播放' : '暂停播放'"
                        @click="planarRef?.togglePause()"
                      >
                        <Play v-if="planarState.paused" :size="13" />
                        <Pause v-else :size="13" />
                      </button>
                    </template>
                    {{ planarState.paused ? '继续播放' : '暂停播放' }}
                  </n-tooltip>

                  <n-tooltip>
                    <template #trigger>
                      <button
                        type="button"
                        class="bar-btn is-zoom type-mono"
                        aria-label="切换播放速度"
                        @click="planarRef?.cycleSpeed()"
                      >
                        {{ planarState.speed }}×
                      </button>
                    </template>
                    播放速度，点击切换
                  </n-tooltip>

                  <n-tooltip>
                    <template #trigger>
                      <button type="button" class="bar-btn is-icon" aria-label="跳过动画" @click="planarRef?.skipReplay()">
                        <ChevronsRight :size="13" />
                      </button>
                    </template>
                    跳过动画，直接显示完整蓝图
                  </n-tooltip>
                </template>

                <n-tooltip>
                  <template #trigger>
                    <button type="button" class="bar-btn is-icon" aria-label="重新回放" @click="planarRef?.replayAnimation()">
                      <RefreshCw :size="13" />
                    </button>
                  </template>
                  按装配顺序重新播放建筑落位动画
                </n-tooltip>

                <span class="bar-sep" aria-hidden="true" />

                <n-tooltip>
                  <template #trigger>
                    <button type="button" class="bar-btn is-icon" aria-label="向左旋转" @click="planarRef?.rotateLeft()">
                      <RotateCcw :size="13" />
                    </button>
                  </template>
                  向左旋转 90°
                </n-tooltip>

                <n-tooltip>
                  <template #trigger>
                    <button type="button" class="bar-btn is-icon" aria-label="向右旋转" @click="planarRef?.rotateRight()">
                      <RotateCw :size="13" />
                    </button>
                  </template>
                  向右旋转 90°
                </n-tooltip>

                <n-tooltip>
                  <template #trigger>
                    <button type="button" class="bar-btn is-icon" aria-label="复位视角" @click="planarRef?.resetView()">
                      <Crosshair :size="13" />
                    </button>
                  </template>
                  复位视角并恢复自动取景
                </n-tooltip>

                <span class="bar-sep" aria-hidden="true" />

                <n-popover
                  v-model:show="planarDisplayMenuOpen"
                  trigger="click"
                  placement="bottom-end"
                  :show-arrow="false"
                  :style="{padding: '8px 10px'}"
                >
                  <template #trigger>
                    <button
                      type="button"
                      class="bar-btn is-toggle"
                      :class="{'is-on': planarAnyIconVisible}"
                      aria-label="显示设置"
                      aria-haspopup="true"
                    >
                      <Eye v-if="planarAnyIconVisible" :size="13" />
                      <EyeOff v-else :size="13" />
                      <span class="bar-btn-label">显示</span>
                    </button>
                  </template>
                  <div class="display-menu" role="group" aria-label="图标显示">
                    <n-checkbox
                      :checked="planarState.iconVisible.beltInput"
                      size="small"
                      @update:checked="setPlanarIconVisible('beltInput', $event)"
                    >
                      <span class="display-item"><i class="display-dot is-input" aria-hidden="true" /><span>传送带入口图标</span></span>
                    </n-checkbox>
                    <n-checkbox
                      :checked="planarState.iconVisible.beltOutput"
                      size="small"
                      @update:checked="setPlanarIconVisible('beltOutput', $event)"
                    >
                      <span class="display-item"><i class="display-dot is-output" aria-hidden="true" /><span>传送带出口图标</span></span>
                    </n-checkbox>
                    <n-checkbox
                      :checked="planarState.iconVisible.building"
                      size="small"
                      @update:checked="setPlanarIconVisible('building', $event)"
                    >
                      <span class="display-item"><i class="display-dot is-building" aria-hidden="true" /><span>建筑图标</span></span>
                    </n-checkbox>
                  </div>
                </n-popover>

                <span class="bar-sep" aria-hidden="true" />
              </template>

              <!-- 立体预览工具 -->
              <template v-else-if="activeMode === '3d'">
                <n-tooltip>
                  <template #trigger>
                    <button
                      type="button"
                      class="bar-btn is-icon"
                      :disabled="!viewer3dState.ready"
                      aria-label="复位立体视角"
                      @click="resetViewerCamera"
                    >
                      <Crosshair :size="13" />
                    </button>
                  </template>
                  复位立体预览视角
                </n-tooltip>

                <span class="bar-sep" aria-hidden="true" />
              </template>

              <!-- 统一全屏放大 -->
              <n-tooltip>
                <template #trigger>
                  <button
                    type="button"
                    class="bar-btn is-icon"
                    :class="{'is-on': expanded}"
                    :aria-label="expanded ? '退出全屏' : '全屏预览'"
                    @click="toggleExpanded"
                  >
                    <Minimize2 v-if="expanded" :size="13" />
                    <Maximize2 v-else :size="13" />
                  </button>
                </template>
                {{ expanded ? '退出放大 (Esc)' : '放大蓝图预览' }}
              </n-tooltip>
            </div>
          </div>

          <!-- 100% 无遮挡画布区域 -->
          <div class="bp-viewport-area" :class="`is-mode-${activeMode}`">
            <!-- 视图一：蓝图工程图（v-show 页内保活） -->
            <div v-show="activeMode === 'chart'" class="bp-layer is-chart">
              <div
                ref="chartViewportRef"
                class="bp-chart-viewport"
                :class="{'is-ready': chartStatus === 'ready', 'is-dragging': isDraggingChart}"
                @wheel.prevent="onChartWheel"
                @pointerdown="onChartPointerDown"
                @pointermove="onChartPointerMove"
                @pointerup="finishChartDrag"
                @pointercancel="finishChartDrag"
                @dblclick="onChartDoubleClick"
              >
                <canvas
                  v-show="chartStatus === 'ready'"
                  ref="chartCanvasRef"
                  class="bp-chart-canvas"
                  :style="chartCanvasStyle"
                />
              </div>

              <div v-if="chartStatus !== 'ready'" class="bp-state" role="status">
                <template v-if="chartStatus === 'idle' || chartStatus === 'loading'">
                  <n-spin size="small" />
                  <span class="bp-state-text">{{ chartStatusMessage }}</span>
                </template>
                <template v-else-if="chartStatus === 'empty'">
                  <Layers :size="18" class="bp-state-icon" />
                  <span class="bp-state-text">该蓝图不包含可展示的建筑记录</span>
                </template>
                <template v-else>
                  <AlertCircle :size="18" class="bp-state-icon is-error" />
                  <span class="bp-state-text">{{ chartError }}</span>
                  <n-button size="tiny" secondary @click="loadChart(true)">重试加载</n-button>
                </template>
              </div>
            </div>

            <!-- 视图二：平面预览（首次切换挂载，页内 v-show 零卸载 + 离页入池） -->
            <div v-if="planarMounted" v-show="activeMode === 'planar'" class="bp-layer">
              <ForumBlueprintPlanarPreview
                ref="planarRef"
                :resource="resource"
                :embedded="true"
                :expanded="expanded"
                @toggle-expand="toggleExpanded"
                @status-change="onPlanarStatusChange"
              />
            </div>

            <!-- 视图三：立体蓝图预览（visibility 隐藏保尺寸 + deactivate 停循环 + 离页入池） -->
            <div
              class="bp-layer bp-3d-host"
              :class="{'is-hidden': activeMode !== '3d'}"
              :aria-hidden="activeMode !== '3d'"
              @pointerdown.capture="ensure3dActive"
            >
              <div ref="viewer3dMountRef" class="bp-3d-mount" />

              <div v-if="activeMode === '3d' && viewer3dState.loading" class="bp-3d-overlay" role="status">
                <OrbitalLoader size="md" :label="viewer3dState.loadingLabel" />
              </div>

              <div v-if="activeMode === '3d' && viewer3dState.error" class="bp-state" role="status">
                <AlertCircle :size="18" class="bp-state-icon is-error" />
                <span class="bp-state-text">{{ viewer3dState.error }}</span>
                <n-button size="tiny" secondary @click="activate3d(true)">重试加载</n-button>
              </div>
            </div>

            <!-- 统一静默交互提示（无边框低存在感） -->
            <div v-if="activeHint" class="bp-hint" aria-hidden="true">
              <span class="hint-full">{{ activeHint.full }}</span>
              <span class="hint-compact">{{ activeHint.compact }}</span>
            </div>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<style scoped lang="scss">
.bp-inline-slot {
  position: relative;
  width: 100%;
  height: clamp(356px, 46vh, 456px);
  background: var(--ds-bg-app);
}

.bp-expanded-placeholder {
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

.bp-inline-return {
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

.bp-overlay {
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

.bp-stage {
  position: relative;
  display: flex;
  flex-direction: column;
  width: 100%;
  height: 100%;
  overflow: hidden;
  container-type: inline-size;
  background: var(--ds-bg-panel);

  &.is-expanded {
    border: 1px solid var(--ds-border-strong);
    border-radius: 4px;
    box-shadow: 0 24px 64px rgb(0 0 0 / 0.36);
  }
}

// =============== 一体化 34px 细线顶栏 ===============
.bp-bar {
  display: flex;
  align-items: stretch;
  justify-content: space-between;
  gap: 10px;
  height: 34px;
  padding: 0 10px 0 14px;
  flex-shrink: 0;
  border-bottom: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
}

.bp-bar-left {
  display: flex;
  align-items: center;
  min-width: 0;
  gap: 10px;
}

.bp-tabs {
  display: flex;
  align-items: stretch;
  height: 100%;
  gap: 14px;
  flex-shrink: 0;
}

.bp-tab {
  position: relative;
  display: inline-flex;
  align-items: center;
  height: 100%;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;
  cursor: pointer;
  transition: color 140ms ease;

  &::after {
    content: '';
    position: absolute;
    left: 0;
    right: 0;
    bottom: -1px;
    height: 1.5px;
    background: var(--ds-text-primary);
    transform: scaleX(0);
    transform-origin: center;
    transition: transform 160ms ease;
  }

  &:hover:not(.is-active) {
    color: var(--ds-text-primary);
  }

  &.is-active {
    color: var(--ds-text-primary);
    font-weight: 600;

    &::after {
      transform: scaleX(1);
    }
  }

  &:focus-visible {
    outline: 1px solid var(--ds-brand);
    outline-offset: -3px;
  }

  .tab-compact {
    display: none;
  }
}

:root[data-theme='dark'] .bp-tab.is-active::after {
  background: var(--ds-brand);
}

.bp-count {
  color: var(--ds-text-muted);
  font-size: 11.5px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  flex-shrink: 0;
}

.bp-title {
  min-width: 0;
  overflow: hidden;
  color: var(--ds-text-secondary);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.bp-bar-right {
  display: flex;
  align-items: center;
  gap: 2px;
  flex-shrink: 0;
}

.bar-sep {
  width: 1px;
  height: 13px;
  margin: 0 3px;
  background: var(--ds-border-subtle);
  flex-shrink: 0;
}

.bar-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 24px;
  padding: 0 7px;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 11.5px;
  font-weight: 500;
  line-height: 1;
  white-space: nowrap;
  cursor: pointer;
  transition: background-color 140ms ease, color 140ms ease;

  &.is-icon {
    width: 24px;
    padding: 0;
  }

  &.is-toggle {
    gap: 5px;
  }

  &.is-zoom {
    min-width: 42px;
    padding: 0 5px;
    font-size: 11px;
    font-variant-numeric: tabular-nums;
    color: var(--ds-text-muted);
  }

  &:hover:not(:disabled) {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &:disabled {
    opacity: 0.38;
    cursor: not-allowed;
  }

  &.is-on {
    background: color-mix(in srgb, var(--ds-brand) 12%, transparent);
    color: var(--ds-brand);
  }

  &:focus-visible {
    outline: 1px solid var(--ds-brand);
    outline-offset: 1px;
  }
}

.bp-spin {
  animation: bp-spin-rotate 800ms linear infinite;
}

@keyframes bp-spin-rotate {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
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

// =============== 100% 无遮挡画布区域 ===============
.bp-viewport-area {
  position: relative;
  flex: 1 1 auto;
  min-height: 0;
  overflow: hidden;
  background: var(--ds-bg-app);

  &.is-mode-chart {
    background: #eceff3;
  }

  &.is-mode-3d {
    background: var(--ds-bg-panel);
  }
}

:root[data-theme='dark'] .bp-viewport-area.is-mode-chart {
  background: #060a13;
}

.bp-layer {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
}

// =============== 工程图画布 ===============
.bp-chart-viewport {
  position: absolute;
  inset: 0;
  overflow: hidden;
  touch-action: none;
  user-select: none;

  &.is-ready {
    cursor: grab;
  }

  &.is-dragging {
    cursor: grabbing;
  }
}

.bp-chart-canvas {
  position: absolute;
  top: 0;
  left: 0;
  display: block;
  transform-origin: 0 0;
  will-change: transform;
  pointer-events: none;
}

// =============== 立体蓝图预览宿主 ===============
.bp-3d-host {
  &.is-hidden {
    visibility: hidden;
    pointer-events: none;
  }
}

.bp-3d-mount {
  width: 100%;
  height: 100%;

  :deep(.bp-3d-live-host) {
    width: 100%;
    height: 100%;
  }

  :deep(canvas) {
    display: block;
    width: 100% !important;
    height: 100% !important;
    cursor: grab;
    touch-action: none;

    &:active {
      cursor: grabbing;
    }
  }
}

.bp-3d-overlay {
  position: absolute;
  inset: 0;
  z-index: 2;
  display: flex;
  align-items: center;
  justify-content: center;
  background: color-mix(in srgb, var(--ds-bg-panel) 84%, transparent);
  pointer-events: none;
}

// =============== 底部静默提示与状态覆盖层 ===============
.bp-hint {
  position: absolute;
  right: 10px;
  bottom: 8px;
  z-index: 2;
  border-radius: 2px;
  padding: 2px 6px;
  background: color-mix(in srgb, var(--ds-bg-panel) 56%, transparent);
  color: var(--ds-text-muted);
  font-size: 11px;
  line-height: 1.35;
  pointer-events: none;
  user-select: none;

  .hint-compact {
    display: none;
  }
}

.bp-state {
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

.bp-state-icon {
  color: var(--ds-text-muted);

  &.is-error {
    color: var(--ds-error);
  }
}

.bp-state-text {
  max-width: 420px;
  color: var(--ds-text-secondary);
  font-size: 12px;
  line-height: 1.5;
}

@media (prefers-reduced-motion: reduce) {
  .bp-tab,
  .bp-tab::after,
  .bar-btn,
  .bp-inline-return {
    transition: none;
  }
}

@container (max-width: 660px) {
  .bp-count:not(.is-always-visible),
  .bar-sep.is-count-sep:not(.is-always-visible) {
    display: none;
  }
}

@container (max-width: 560px) {
  .bp-tabs {
    gap: 10px;
  }

  .bp-tab {
    .tab-full {
      display: none;
    }

    .tab-compact {
      display: inline;
    }
  }

  .bar-btn.is-toggle {
    width: 24px;
    padding: 0;

    .bar-btn-label {
      display: none;
    }
  }

  .bar-btn.is-zoom {
    display: none;
  }

  .bp-hint {
    .hint-full {
      display: none;
    }

    .hint-compact {
      display: inline;
    }
  }
}
</style>
