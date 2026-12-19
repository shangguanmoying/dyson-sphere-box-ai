import type {blueprint} from '../../wailsjs/go/models'
import type {
  AlgorithmVizController,
  AlgoVizProgress,
  AlgoVizScreenAnchor,
  AlgoVizSelection,
} from '../packages/algorithm-viz/src'
import {
  analyzeBlueprint,
  defaultFloorplanLayers,
  renderFloorplan,
  type FloorplanScene,
  type FloorplanTheme,
} from '../packages/blueprint-charts/src'
import {ensureFactoryVanillaDataset} from '../pages/services/dysonSphere/algorithm-viz-assets'
import type {
  BlueprintEditorBridge,
  BlueprintEditorThemeMode,
  BlueprintViewerBridgeState,
} from '../pages/services/dysonSphere/blueprint-editor-bridge'
import {decodeFactoryBlueprint} from '../pages/services/dysonSphere/factory'
import type {ForumResource} from '../types/forum'
import {fetchForumBlueprintCode} from './forum'

// =============== 论坛蓝图多视图会话级缓存中心 ===============
// 职责：统一缓存论坛蓝图编码、工程图解析场景（FloorplanScene）、已渲染纯净工程图画布、平面预览解码文档，
//       以及轻量级平面 WebGL 活实例池与单资源视图偏好，避免离开帖子或切页返回时重复拉取、解码与重绘。
// 使用：由 ForumBlueprintPreview 与 ForumBlueprintPlanarPreview 共同消费。
// 边界：严格按 accountSessionKey 隔离；切换账号、退出或切服时清空全部缓存并释放池内 WebGL 实例。

export type ForumBlueprintViewMode = 'chart' | 'planar' | '3d'

export interface ForumBlueprintChartViewState {
  readonly zoomMode: 'fit' | 'manual'
  readonly manualZoom: number
  readonly panX: number
  readonly panY: number
}

export interface ForumBlueprintPreviewPrefs {
  readonly mode: ForumBlueprintViewMode
  readonly recipeIcons: boolean
  readonly chartView: ForumBlueprintChartViewState
}

export interface CachedFloorplanRender {
  readonly canvas: HTMLCanvasElement
  readonly width: number
  readonly height: number
  readonly entities: number
  readonly machines: number
  readonly stations: number
  readonly theme: FloorplanTheme
  readonly recipeIcons: boolean
}

export interface CachedPlanarDocument {
  readonly code: string
  readonly document: blueprint.Document
  readonly documentByIndex: Map<number, blueprint.Building>
  readonly buildingCount: number
}

export interface PooledPlanarCallbacks {
  onProgress?: (value: AlgoVizProgress) => void
  onSelect?: (value: AlgoVizSelection | null) => void
  onSelectionMove?: (screen: AlgoVizScreenAnchor) => void
}

export interface PooledPlanarInstance {
  readonly hostEl: HTMLDivElement
  readonly viz: AlgorithmVizController
  readonly callbacks: PooledPlanarCallbacks
  readonly code: string
  readonly document: blueprint.Document
  readonly documentByIndex: Map<number, blueprint.Building>
  readonly buildingCount: number
}

export interface Pooled3dCallbacks {
  onReady?: (payload: {buildingCount: number; blank?: boolean}) => void
  onError?: (payload: {code: string; message: string}) => void
  onStateChange?: (state: BlueprintViewerBridgeState) => void
}

export interface Pooled3dInstance {
  readonly hostEl: HTMLDivElement
  readonly bridge: BlueprintEditorBridge
  readonly callbacks: Pooled3dCallbacks
  readonly code: string
  buildingCount: number
  notice: string
  theme: BlueprintEditorThemeMode
  loaded: boolean
}

const CODE_CACHE_LIMIT = 24
const SCENE_CACHE_LIMIT = 20
const RENDER_CACHE_LIMIT = 24
const DOC_CACHE_LIMIT = 16
const PREFS_CACHE_LIMIT = 48
const PLANAR_POOL_LIMIT = 2
const VIEWER_3D_POOL_LIMIT = 2

const FLOORPLAN_PREVIEW_WIDTH = 1600

let activeSessionKey = ''

const codeCache = new Map<string, string>()
const sceneCache = new Map<string, FloorplanScene>()
const renderCache = new Map<string, CachedFloorplanRender>()
const planarDocCache = new Map<string, CachedPlanarDocument>()
const prefsCache = new Map<string, ForumBlueprintPreviewPrefs>()
const planarLivePool = new Map<string, PooledPlanarInstance>()
const viewer3dLivePool = new Map<string, Pooled3dInstance>()

const inflightCode = new Map<string, Promise<string>>()
const inflightScene = new Map<string, Promise<FloorplanScene>>()
const inflightRender = new Map<string, Promise<CachedFloorplanRender>>()
const inflightPlanarDoc = new Map<string, Promise<CachedPlanarDocument>>()

const DEFAULT_PREFS: ForumBlueprintPreviewPrefs = Object.freeze({
  mode: 'chart',
  recipeIcons: false,
  chartView: Object.freeze({
    zoomMode: 'fit',
    manualZoom: 1,
    panX: 0,
    panY: 0,
  }),
})

function lruGet<T>(map: Map<string, T>, key: string): T | undefined {
  const hit = map.get(key)
  if (hit === undefined) return undefined
  map.delete(key)
  map.set(key, hit)
  return hit
}

function lruSet<T>(map: Map<string, T>, key: string, value: T, limit: number, onEvict?: (evicted: T) => void): void {
  if (map.has(key)) map.delete(key)
  map.set(key, value)
  while (map.size > limit) {
    const oldestKey = map.keys().next().value
    if (oldestKey === undefined) break
    const evicted = map.get(oldestKey)
    map.delete(oldestKey)
    if (evicted !== undefined && onEvict) onEvict(evicted)
  }
}

function disposePooledEntry(entry: PooledPlanarInstance): void {
  entry.callbacks.onProgress = undefined
  entry.callbacks.onSelect = undefined
  entry.callbacks.onSelectionMove = undefined
  entry.hostEl.remove()
  entry.viz.dispose()
}

function disposePooled3dEntry(entry: Pooled3dInstance): void {
  entry.callbacks.onReady = undefined
  entry.callbacks.onError = undefined
  entry.callbacks.onStateChange = undefined
  entry.bridge.dispose()
  entry.hostEl.remove()
}

/** 同步当前账号会话作用域；账号切换、退出或切服时清空全部会话缓存并释放活 WebGL 实例。 */
export function syncForumBlueprintCacheSession(sessionKey: string): void {
  if (sessionKey === activeSessionKey) return
  for (const entry of planarLivePool.values()) {
    disposePooledEntry(entry)
  }
  planarLivePool.clear()
  for (const entry of viewer3dLivePool.values()) {
    disposePooled3dEntry(entry)
  }
  viewer3dLivePool.clear()
  codeCache.clear()
  sceneCache.clear()
  renderCache.clear()
  planarDocCache.clear()
  prefsCache.clear()
  inflightCode.clear()
  inflightScene.clear()
  inflightRender.clear()
  inflightPlanarDoc.clear()
  activeSessionKey = sessionKey
}

/** 为单条蓝图资源生成稳定缓存键（兼容内联蓝图与托管文件）。 */
export function buildForumBlueprintCacheKey(resource: ForumResource): string {
  if (resource.source === 'inline') {
    const code = resource.blueprintCode?.trim() ?? ''
    return `${resource.id}\ninline\n${code.length}\n${code.slice(0, 32)}\n${code.slice(-16)}`
  }
  return `${resource.id}\n${resource.source}\n${resource.sha256 ?? ''}`
}

function buildRenderCacheKey(cacheKey: string, theme: FloorplanTheme, recipeIcons: boolean): string {
  return `${cacheKey}\n${theme}\n${recipeIcons ? 'icons' : 'clean'}`
}

// =============== 单资源视图偏好记忆 ===============
export function readForumBlueprintPrefs(sessionKey: string, cacheKey: string): ForumBlueprintPreviewPrefs {
  syncForumBlueprintCacheSession(sessionKey)
  const hit = lruGet(prefsCache, cacheKey)
  if (!hit) {
    return {
      mode: DEFAULT_PREFS.mode,
      recipeIcons: DEFAULT_PREFS.recipeIcons,
      chartView: {...DEFAULT_PREFS.chartView},
    }
  }
  return {
    mode: hit.mode,
    recipeIcons: hit.recipeIcons,
    chartView: {...hit.chartView},
  }
}

export function writeForumBlueprintPrefs(
  sessionKey: string,
  cacheKey: string,
  patch: Partial<ForumBlueprintPreviewPrefs>,
): void {
  syncForumBlueprintCacheSession(sessionKey)
  const current = readForumBlueprintPrefs(sessionKey, cacheKey)
  lruSet(
    prefsCache,
    cacheKey,
    {
      mode: patch.mode ?? current.mode,
      recipeIcons: patch.recipeIcons ?? current.recipeIcons,
      chartView: patch.chartView ? {...patch.chartView} : {...current.chartView},
    },
    PREFS_CACHE_LIMIT,
  )
}

// =============== 蓝图原始编码缓存 ===============
export function peekForumBlueprintCode(sessionKey: string, resource: ForumResource): string {
  syncForumBlueprintCacheSession(sessionKey)
  const inlineCode = resource.blueprintCode?.trim() ?? ''
  if (inlineCode) return inlineCode
  return lruGet(codeCache, buildForumBlueprintCacheKey(resource)) ?? ''
}

export async function ensureForumBlueprintCode(
  sessionKey: string,
  resource: ForumResource,
  force = false,
): Promise<string> {
  syncForumBlueprintCacheSession(sessionKey)
  const inlineCode = resource.blueprintCode?.trim() ?? ''
  const key = buildForumBlueprintCacheKey(resource)
  if (inlineCode) {
    lruSet(codeCache, key, inlineCode, CODE_CACHE_LIMIT)
    return inlineCode
  }
  if (!force) {
    const cached = lruGet(codeCache, key)
    if (cached) return cached
    const pending = inflightCode.get(key)
    if (pending) return pending
  }

  const task = (async () => {
    const fetched = await fetchForumBlueprintCode(resource.id)
    const code = fetched.blueprintCode?.trim() ?? ''
    if (!code) {
      throw new Error('蓝图文件内容为空，无法生成预览')
    }
    if (activeSessionKey === sessionKey) {
      lruSet(codeCache, key, code, CODE_CACHE_LIMIT)
    }
    return code
  })().finally(() => {
    if (inflightCode.get(key) === task) inflightCode.delete(key)
  })

  inflightCode.set(key, task)
  return task
}

// =============== 蓝图工程图场景与成图缓存 ===============
export function peekRenderedFloorplan(
  sessionKey: string,
  resource: ForumResource,
  theme: FloorplanTheme,
  recipeIcons: boolean,
): CachedFloorplanRender | undefined {
  syncForumBlueprintCacheSession(sessionKey)
  const renderKey = buildRenderCacheKey(buildForumBlueprintCacheKey(resource), theme, recipeIcons)
  return lruGet(renderCache, renderKey)
}

export async function ensureFloorplanScene(
  sessionKey: string,
  resource: ForumResource,
  force = false,
): Promise<FloorplanScene> {
  syncForumBlueprintCacheSession(sessionKey)
  const key = buildForumBlueprintCacheKey(resource)
  if (!force) {
    const cached = lruGet(sceneCache, key)
    if (cached) return cached
    const pending = inflightScene.get(key)
    if (pending) return pending
  }

  const task = (async () => {
    const code = await ensureForumBlueprintCode(sessionKey, resource, force)
    const scene = await analyzeBlueprint(code, {occupancy: 'production'})
    if (activeSessionKey === sessionKey) {
      lruSet(sceneCache, key, scene, SCENE_CACHE_LIMIT)
    }
    return scene
  })().finally(() => {
    if (inflightScene.get(key) === task) inflightScene.delete(key)
  })

  inflightScene.set(key, task)
  return task
}

export async function ensureRenderedFloorplan(
  sessionKey: string,
  resource: ForumResource,
  options: {readonly theme: FloorplanTheme; readonly recipeIcons: boolean; readonly force?: boolean},
): Promise<CachedFloorplanRender> {
  syncForumBlueprintCacheSession(sessionKey)
  const baseKey = buildForumBlueprintCacheKey(resource)
  const renderKey = buildRenderCacheKey(baseKey, options.theme, options.recipeIcons)

  if (!options.force) {
    const cached = lruGet(renderCache, renderKey)
    if (cached) return cached
    const pending = inflightRender.get(renderKey)
    if (pending) return pending
  }

  const task = (async () => {
    const scene = await ensureFloorplanScene(sessionKey, resource, Boolean(options.force))
    const canvas = await renderFloorplan(scene, {
      theme: options.theme,
      pure: true,
      buildingList: false,
      width: FLOORPLAN_PREVIEW_WIDTH,
      layers: {
        ...defaultFloorplanLayers,
        emptyRects: false,
        recipeIcons: options.recipeIcons,
      },
    })
    const result: CachedFloorplanRender = {
      canvas,
      width: canvas.width,
      height: canvas.height,
      entities: scene.stats.entities,
      machines: scene.stats.machines,
      stations: scene.stats.stations,
      theme: options.theme,
      recipeIcons: options.recipeIcons,
    }
    if (activeSessionKey === sessionKey) {
      lruSet(renderCache, renderKey, result, RENDER_CACHE_LIMIT)
    }
    return result
  })().finally(() => {
    if (inflightRender.get(renderKey) === task) inflightRender.delete(renderKey)
  })

  inflightRender.set(renderKey, task)
  return task
}

// =============== 平面预览（AlgorithmViz）解码文档与活实例池 ===============
export function peekPlanarDocument(sessionKey: string, resource: ForumResource): CachedPlanarDocument | undefined {
  syncForumBlueprintCacheSession(sessionKey)
  return lruGet(planarDocCache, buildForumBlueprintCacheKey(resource))
}

export async function ensurePlanarDocument(
  sessionKey: string,
  resource: ForumResource,
  force = false,
): Promise<CachedPlanarDocument> {
  syncForumBlueprintCacheSession(sessionKey)
  const key = buildForumBlueprintCacheKey(resource)
  if (!force) {
    const cached = lruGet(planarDocCache, key)
    if (cached) return cached
    const pending = inflightPlanarDoc.get(key)
    if (pending) return pending
  }

  const task = (async () => {
    const code = await ensureForumBlueprintCode(sessionKey, resource, force)
    const [document] = await Promise.all([
      decodeFactoryBlueprint(code, false),
      ensureFactoryVanillaDataset(),
    ])
    const buildings = document.buildings ?? []
    const entry: CachedPlanarDocument = {
      code,
      document,
      documentByIndex: new Map(buildings.map(building => [building.index, building] as const)),
      buildingCount: buildings.length,
    }
    if (activeSessionKey === sessionKey) {
      lruSet(planarDocCache, key, entry, DOC_CACHE_LIMIT)
    }
    return entry
  })().finally(() => {
    if (inflightPlanarDoc.get(key) === task) inflightPlanarDoc.delete(key)
  })

  inflightPlanarDoc.set(key, task)
  return task
}

/** 查询池内是否存在指定资源的平面 WebGL 活实例（不取出，仅用于首帧跳过加载遮罩）。 */
export function hasPooledPlanarInstance(sessionKey: string, cacheKey: string): boolean {
  syncForumBlueprintCacheSession(sessionKey)
  return planarLivePool.has(cacheKey)
}

/** 认领池内已构建完成的平面 WebGL 活实例（离开帖子后重进可零重建秒开）。 */
export function claimPooledPlanarInstance(sessionKey: string, cacheKey: string): PooledPlanarInstance | undefined {
  syncForumBlueprintCacheSession(sessionKey)
  const hit = planarLivePool.get(cacheKey)
  if (!hit) return undefined
  planarLivePool.delete(cacheKey)
  return hit
}

/** 组件卸载或切走视图时将平面 WebGL 活实例停靠进 LRU 池，超出上限自动释放最久未用实例。 */
export function parkPooledPlanarInstance(
  sessionKey: string,
  cacheKey: string,
  instance: PooledPlanarInstance,
): void {
  syncForumBlueprintCacheSession(sessionKey)
  if (sessionKey !== activeSessionKey) {
    disposePooledEntry(instance)
    return
  }
  instance.callbacks.onProgress = undefined
  instance.callbacks.onSelect = undefined
  instance.callbacks.onSelectionMove = undefined
  instance.viz.select(null)
  instance.hostEl.remove()
  const existing = planarLivePool.get(cacheKey)
  if (existing && existing !== instance) {
    disposePooledEntry(existing)
    planarLivePool.delete(cacheKey)
  }
  lruSet(planarLivePool, cacheKey, instance, PLANAR_POOL_LIMIT, disposePooledEntry)
}

/** 主动销毁并清除某个资源的已缓存平面活实例（例如用户强制重试加载时）。 */
export function evictPooledPlanarInstance(sessionKey: string, cacheKey: string): void {
  syncForumBlueprintCacheSession(sessionKey)
  const hit = planarLivePool.get(cacheKey)
  if (!hit) return
  planarLivePool.delete(cacheKey)
  disposePooledEntry(hit)
}

// =============== 立体蓝图预览（BlueprintEditorBridge）活实例池 ===============
/** 查询池内是否存在指定资源的立体预览活实例（不取出，用于首帧跳过加载提示）。 */
export function hasPooled3dInstance(sessionKey: string, cacheKey: string): boolean {
  syncForumBlueprintCacheSession(sessionKey)
  return viewer3dLivePool.has(cacheKey)
}

/** 认领池内已构建完成的立体预览活实例（离开帖子后重进可零重建秒开）。 */
export function claimPooled3dInstance(sessionKey: string, cacheKey: string): Pooled3dInstance | undefined {
  syncForumBlueprintCacheSession(sessionKey)
  const hit = viewer3dLivePool.get(cacheKey)
  if (!hit) return undefined
  viewer3dLivePool.delete(cacheKey)
  return hit
}

/** 组件卸载时暂停立体预览渲染循环、归还前台席位并停靠入 LRU 池；超出上限自动释放最久未用实例。 */
export function parkPooled3dInstance(
  sessionKey: string,
  cacheKey: string,
  instance: Pooled3dInstance,
): void {
  syncForumBlueprintCacheSession(sessionKey)
  if (sessionKey !== activeSessionKey) {
    disposePooled3dEntry(instance)
    return
  }
  instance.callbacks.onReady = undefined
  instance.callbacks.onError = undefined
  instance.callbacks.onStateChange = undefined
  instance.bridge.deactivate()
  instance.hostEl.remove()
  const existing = viewer3dLivePool.get(cacheKey)
  if (existing && existing !== instance) {
    disposePooled3dEntry(existing)
    viewer3dLivePool.delete(cacheKey)
  }
  lruSet(viewer3dLivePool, cacheKey, instance, VIEWER_3D_POOL_LIMIT, disposePooled3dEntry)
}

/** 主动销毁并清除某个资源的已缓存立体预览活实例（例如强制重试加载时）。 */
export function evictPooled3dInstance(sessionKey: string, cacheKey: string): void {
  syncForumBlueprintCacheSession(sessionKey)
  const hit = viewer3dLivePool.get(cacheKey)
  if (!hit) return
  viewer3dLivePool.delete(cacheKey)
  disposePooled3dEntry(hit)
}
