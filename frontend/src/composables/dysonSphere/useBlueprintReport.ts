import {computed, onScopeDispose, reactive, ref, shallowRef, watch, type Ref} from 'vue'
import {useMessage} from 'naive-ui'
import {
  analyzeBlueprint,
  defaultFloorplanLayers,
  NATIVE_SPRITE_PIXELS_PER_GRID,
  planFloorplanLayout,
  renderFloorplan,
  renderFloorplanTiled,
  summarizeAreaProduction,
  summarizeBuildingInventory,
  type FloorplanLayer,
  type FloorplanLayoutSummary,
  type FloorplanScene,
  type FloorplanTheme,
  type RenderOptions,
} from '../../packages/blueprint-charts/src'
import {formatFlowRate, itemNameOf} from '../../packages/blueprint-charts/src/production'
import {
  abortFactoryReportStitch,
  appendFactoryReportTile,
  beginFactoryReportStitch,
  exportFactoryReportPNG,
  finishFactoryReportStitch,
  hasDesktopReportStitchBridge,
} from '../../pages/services/dysonSphere/factory'
import {useThemeMode} from '../useThemeMode'

// =============== 蓝图工程报告预设与常量 ===============
// 说明：集中维护制图图层预设、常用导出画幅与数值边界；所有预设均可自由微调，不锁定用户自定义组合。
export type ReportPresetKey = 'overview' | 'clean' | 'inspect' | 'custom'
export type ReportHighlightValue = 'auto' | 'none' | number

export interface ReportLayerMeta {
  readonly key: FloorplanLayer
  readonly label: string
  readonly dotColor: string
}

export interface ReportPresetOption {
  readonly key: Exclude<ReportPresetKey, 'custom'>
  readonly label: string
  readonly hint: string
  readonly layers: Readonly<Record<FloorplanLayer, boolean>>
}

export interface ReportWidthPreset {
  readonly key: 'standard' | 'hd' | 'uhd' | 'native'
  readonly label: string
  readonly width?: number
  readonly badge: string
  readonly nativeScale?: boolean
  readonly hint: string
}

export interface ReportExportProgress {
  readonly done: number
  readonly total: number
}

export interface ReportHighlightOption {
  readonly value: ReportHighlightValue
  readonly label: string
  readonly kind: 'auto' | 'none' | 'item'
  readonly iconName?: string
  readonly rateText?: string
}

export interface ReportPreview {
  readonly canvas: HTMLCanvasElement
  readonly scene: FloorplanScene
  readonly title: string
  /** 预览画布实际像素尺寸（用于舞台缩放定位）。 */
  readonly width: number
  readonly height: number
  /** 最终导出无损 PNG 真实像素尺寸（原画模式下可能大于预览画布）。 */
  readonly exportWidth: number
  readonly exportHeight: number
  readonly nativeScale: boolean
  readonly previewDownscaled: boolean
  readonly tileCount: number
  readonly theme: FloorplanTheme
}

export interface ReportTelemetry {
  readonly canvasWidth: number
  readonly canvasHeight: number
  readonly nativeScale: boolean
  readonly tileCount: number
  readonly previewDownscaled: boolean
  readonly entities: number
  readonly machines: number
  readonly stations: number
  readonly areaCount: number
  readonly scopeLabel: string
  readonly buildingTypes: number
  readonly footprintGrid2: number
  readonly totalDemandWatts: number
  readonly totalGenerationWatts: number
  readonly unknownModels: number
}

export const REPORT_WIDTH_PRESETS: readonly ReportWidthPreset[] = [
  {key: 'standard', label: '标准', width: 1600, badge: '1600', hint: '1600 px · 适合即时查阅与群聊分享'},
  {key: 'hd', label: '高清', width: 2400, badge: '2400', hint: '2400 px · 适合社区发帖与密集排线'},
  {key: 'uhd', label: '超清', width: 3600, badge: '3600', hint: '3600 px · 适合大型产线蓝图归档'},
  {key: 'native', label: '原画材质', badge: `${NATIVE_SPRITE_PIXELS_PER_GRID}px/格`, nativeScale: true, hint: `原生 ${NATIVE_SPRITE_PIXELS_PER_GRID}px/格贴图不压缩，导出时强制分块无损拼接完整大图`},
]

export const REPORT_LAYER_ITEMS: readonly ReportLayerMeta[] = [
  {key: 'buildings', label: '建筑模型', dotColor: '#3c9fdc'},
  {key: 'belts', label: '传送带', dotColor: '#5eab9f'},
  {key: 'sorters', label: '分拣器', dotColor: '#b39562'},
  {key: 'stations', label: '物流塔标', dotColor: '#e6a83c'},
  {key: 'product', label: '产物路线', dotColor: '#4cc2ff'},
  {key: 'emptyRects', label: '空白区域', dotColor: '#2fb88c'},
  {key: 'directions', label: '方向箭头', dotColor: '#7ebce8'},
  {key: 'footprints', label: '建造盒', dotColor: '#8d82d6'},
  {key: 'grid', label: '坐标网格', dotColor: '#8590a2'},
]

export const REPORT_PRESETS: readonly ReportPresetOption[] = [
  {
    key: 'overview',
    label: '全览',
    hint: '标准工程全览：含建筑、带路、物流塔、产物路线与空白区域统计',
    layers: {...defaultFloorplanLayers},
  },
  {
    key: 'clean',
    label: '纯净',
    hint: '隐藏空白区域框，突出工厂主体结构与产物路线',
    layers: {...defaultFloorplanLayers, emptyRects: false},
  },
  {
    key: 'inspect',
    label: '检修',
    hint: '开启建筑朝向、物流方向箭头与建造盒轮廓，便于核对排线细节',
    layers: {...defaultFloorplanLayers, emptyRects: false, directions: true, footprints: true},
  },
]

const MAX_CANVAS_EDGE = 8192
const MIN_CANVAS_EDGE = 240
const MAX_CANVAS_PIXELS = 32 * 1024 * 1024

const errorMessageOf = (err: unknown): string => (err instanceof Error ? err.message : String(err))

const formatCompactWatts = (watts: number): string => {
  if (!Number.isFinite(watts) || watts <= 0) return '0 W'
  for (const [unit, base] of [['GW', 1e9], ['MW', 1e6], ['kW', 1e3]] as const) {
    if (watts >= base) return `${Number((watts / base).toFixed(2))} ${unit}`
  }
  return `${Math.round(watts)} W`
}

const canvasToPngBlob = (canvas: HTMLCanvasElement): Promise<Blob> =>
  new Promise((resolve, reject) => {
    canvas.toBlob(blob => {
      if (blob) resolve(blob)
      else reject(new Error('PNG 图像编码失败'))
    }, 'image/png')
  })

const extractFileName = (savedPath: string): string => {
  const parts = savedPath.split(/[/\\]/)
  return parts[parts.length - 1] || savedPath
}

// =============== 蓝图工程报告状态编排 ===============
// 说明：封装 blueprint-charts 的异步 Worker 解码、场景复用、画布渲染、统计汇总与原生 PNG 导出/剪贴板复制。
// 边界：仅在弹窗开启时激活解析与渲染，关闭或参数变更时立即中止旧 Worker；画幅与图层切换直接复用已解析场景，不重复解码蓝图。
export interface UseBlueprintReportOptions {
  readonly code: Ref<string>
  readonly defaultTitle: Ref<string>
  readonly visible: Ref<boolean>
  readonly itemName?: (id: number) => string
}

export const useBlueprintReport = (options: UseBlueprintReportOptions) => {
  const message = useMessage()
  const {themeMode} = useThemeMode()

  // 成图主题默认继承当前应用日夜模式，但在弹窗内独立切换且不修改全局主题。
  const userPickedTheme = ref(false)
  const settings = reactive<{
    theme: FloorplanTheme
    buildingList: boolean
    title: string
    width: string
    height: string
    nativeScale: boolean
    occupancy: FloorplanScene['occupancy']
    highlight: ReportHighlightValue
    area: string
  }>({
    theme: themeMode.value === 'dark' ? 'dark' : 'light',
    buildingList: true,
    title: '',
    width: '1600',
    height: '',
    nativeScale: false,
    occupancy: 'production',
    highlight: 'auto',
    area: '',
  })
  const layers = reactive<Record<FloorplanLayer, boolean>>({...defaultFloorplanLayers})

  const scene = shallowRef<FloorplanScene | null>(null)
  const preview = shallowRef<ReportPreview | null>(null)
  const autoProductName = ref<string | null>(null)

  const analyzing = ref(false)
  const painting = ref(false)
  const exporting = ref(false)
  const exportProgress = ref<ReportExportProgress | null>(null)
  const copying = ref(false)
  const copied = ref(false)
  let copiedTimer: number | undefined
  let exportAbort: AbortController | undefined

  const analysisError = ref('')
  const paintError = ref('')
  const actionError = ref('')

  // 缓存上次成功解析与渲染的签名，避免关闭重开时重复解码或闪烁重绘。
  let lastAnalyzedKey = ''
  let lastRenderedKey = ''
  let analyzeAbort: AbortController | undefined
  let analyzeTimer: number | undefined
  let renderTimer: number | undefined
  let renderToken = 0

  const stopAnalyze = (): void => {
    window.clearTimeout(analyzeTimer)
    analyzeAbort?.abort()
    analyzeAbort = undefined
    analyzing.value = false
  }

  const stopRender = (): void => {
    window.clearTimeout(renderTimer)
    renderToken++
    painting.value = false
  }

  const stopExport = (): void => {
    exportAbort?.abort()
    exportAbort = undefined
  }

  // 首次打开或用户尚未手动指定图表主题时，自动跟随应用当前日夜模式。
  watch(options.visible, open => {
    if (open && !userPickedTheme.value) {
      settings.theme = themeMode.value === 'dark' ? 'dark' : 'light'
    }
    if (!open) {
      stopAnalyze()
      stopRender()
      stopExport()
      copied.value = false
      window.clearTimeout(copiedTimer)
    }
  })

  watch(themeMode, mode => {
    if (!userPickedTheme.value) {
      settings.theme = mode === 'dark' ? 'dark' : 'light'
    }
  })

  // 蓝图源码切换时重置区域选择与自动产物缓存，避免旧蓝图的区域索引污染新蓝图。
  watch(options.code, (next, prev) => {
    if (next !== prev) {
      settings.area = ''
      autoProductName.value = null
      if (typeof settings.highlight === 'number') settings.highlight = 'auto'
      if (!next.trim()) {
        settings.title = ''
        scene.value = null
        preview.value = null
        lastAnalyzedKey = ''
        lastRenderedKey = ''
      }
    }
  })

  const setTheme = (theme: FloorplanTheme): void => {
    userPickedTheme.value = true
    settings.theme = theme
  }

  // =============== 图层与画幅预设 ===============
  const activePreset = computed<ReportPresetKey>(() => {
    for (const preset of REPORT_PRESETS) {
      const matched = REPORT_LAYER_ITEMS.every(item => layers[item.key] === preset.layers[item.key])
      if (matched) return preset.key
    }
    return 'custom'
  })

  const applyPreset = (key: Exclude<ReportPresetKey, 'custom'>): void => {
    const target = REPORT_PRESETS.find(item => item.key === key)
    if (!target) return
    const keepRecipeIcons = layers.recipeIcons
    Object.assign(layers, target.layers, {recipeIcons: keepRecipeIcons})
  }

  const toggleLayer = (key: FloorplanLayer): void => {
    layers[key] = !layers[key]
  }

  const activeWidthPreset = computed<ReportWidthPreset['key'] | 'custom'>(() => {
    if (settings.nativeScale) return 'native'
    if (settings.height.trim()) return 'custom'
    const numeric = Number(settings.width.trim())
    return REPORT_WIDTH_PRESETS.find(item => !item.nativeScale && item.width === numeric)?.key ?? 'custom'
  })

  const applyWidthPreset = (preset: ReportWidthPreset): void => {
    if (preset.nativeScale) {
      settings.nativeScale = true
      return
    }
    settings.nativeScale = false
    settings.width = String(preset.width ?? 1600)
    settings.height = ''
  }

  // =============== 尺寸输入校验 ===============
  const dimensionError = computed(() => {
    if (settings.nativeScale) return ''
    const rawW = settings.width.trim()
    const rawH = settings.height.trim()
    const parsedW = rawW ? Number(rawW) : 1600
    if (rawW && (!/^\d+$/.test(rawW) || !Number.isSafeInteger(parsedW) || parsedW < MIN_CANVAS_EDGE || parsedW > MAX_CANVAS_EDGE)) {
      return `画幅宽度须为 ${MIN_CANVAS_EDGE}–${MAX_CANVAS_EDGE} 之间的整数像素`
    }
    if (rawH) {
      const parsedH = Number(rawH)
      if (!/^\d+$/.test(rawH) || !Number.isSafeInteger(parsedH) || parsedH < MIN_CANVAS_EDGE || parsedH > MAX_CANVAS_EDGE) {
        return `画幅高度须为 ${MIN_CANVAS_EDGE}–${MAX_CANVAS_EDGE} 之间的整数像素，留空自动按比例计算`
      }
      if (parsedW * parsedH > MAX_CANVAS_PIXELS) {
        return '画布总像素超过 3200 万上限，请调小宽高'
      }
    }
    return ''
  })

  // =============== 蓝图解析任务（独立 Worker） ===============
  const runAnalysis = (force = false): void => {
    const trimmed = options.code.value.trim()
    if (!options.visible.value || !trimmed) return
    const itemId = settings.highlight === 'auto' ? undefined : settings.highlight === 'none' ? null : settings.highlight
    const key = JSON.stringify([trimmed, settings.occupancy, itemId === undefined ? 'auto' : itemId])
    if (!force && key === lastAnalyzedKey && scene.value) return

    stopAnalyze()
    analysisError.value = ''
    actionError.value = ''
    const controller = new AbortController()
    analyzeAbort = controller
    analyzing.value = true

    analyzeTimer = window.setTimeout(async () => {
      try {
        const result = await analyzeBlueprint(trimmed, {
          occupancy: settings.occupancy,
          itemId,
          signal: controller.signal,
        })
        if (controller.signal.aborted) return
        if (settings.area && !result.areas.some(area => String(area.index) === settings.area)) {
          settings.area = ''
        }
        if (settings.highlight === 'auto') {
          autoProductName.value = result.product?.name ?? null
        }
        lastAnalyzedKey = key
        scene.value = result
      } catch (err) {
        if (!controller.signal.aborted) {
          analysisError.value = errorMessageOf(err)
        }
      } finally {
        if (analyzeAbort === controller) {
          analyzeAbort = undefined
          analyzing.value = false
        }
      }
    }, force ? 0 : 75)
  }

  watch(
    [options.visible, options.code, () => settings.occupancy, () => settings.highlight],
    ([open]) => {
      if (open) runAnalysis()
    },
    {immediate: true},
  )

  // =============== 画布渲染任务（复用场景） ===============
  const effectiveTitle = computed(() => settings.title.trim() || options.defaultTitle.value.trim() || scene.value?.title || '工厂蓝图')

  const renderOptions = computed<RenderOptions>(() => ({
    title: effectiveTitle.value,
    theme: settings.theme,
    buildingList: settings.buildingList,
    nativeScale: settings.nativeScale,
    width: settings.nativeScale ? undefined : (settings.width.trim() ? Number(settings.width.trim()) : 1600),
    height: settings.nativeScale ? undefined : (settings.height.trim() ? Number(settings.height.trim()) : undefined),
    areaIndex: settings.area === '' ? undefined : Number(settings.area),
    layers: {...layers},
  }))

  // 实时预估最终导出画布像素尺寸与分块数（原画模式下无需等待全量渲染即可准确回显）。
  const layoutSummary = computed<FloorplanLayoutSummary | null>(() => {
    const currentScene = scene.value
    if (!currentScene || dimensionError.value) return null
    try {
      return planFloorplanLayout(currentScene, renderOptions.value)
    } catch {
      return null
    }
  })

  const runRender = (force = false): void => {
    const currentScene = scene.value
    if (!options.visible.value || !currentScene) return
    if (dimensionError.value) {
      stopRender()
      paintError.value = ''
      return
    }
    const opts = renderOptions.value
    const renderKey = JSON.stringify([lastAnalyzedKey, opts])
    if (!force && renderKey === lastRenderedKey && preview.value) return

    stopRender()
    paintError.value = ''
    actionError.value = ''
    const token = ++renderToken
    painting.value = true

    renderTimer = window.setTimeout(async () => {
      try {
        const planned = planFloorplanLayout(currentScene, opts)
        const canvas = await renderFloorplan(currentScene, opts)
        if (token !== renderToken) return
        lastRenderedKey = renderKey
        preview.value = {
          canvas,
          scene: currentScene,
          title: opts.title ?? currentScene.title,
          width: canvas.width,
          height: canvas.height,
          exportWidth: planned.width,
          exportHeight: planned.height,
          nativeScale: planned.nativeScale,
          previewDownscaled: canvas.width !== planned.width || canvas.height !== planned.height,
          tileCount: planned.tileCount,
          theme: opts.theme ?? 'light',
        }
      } catch (err) {
        if (token === renderToken) {
          paintError.value = errorMessageOf(err)
        }
      } finally {
        if (token === renderToken) {
          painting.value = false
        }
      }
    }, force ? 0 : 55)
  }

  watch(
    [options.visible, scene, renderOptions, dimensionError],
    ([open, currentScene]) => {
      if (open && currentScene) runRender()
    },
    {immediate: true},
  )

  // =============== 产物高亮候选项与实时遥测 ===============
  const highlightOptions = computed<ReportHighlightOption[]>(() => {
    const autoSuffix = autoProductName.value ?? scene.value?.product?.name
    const list: ReportHighlightOption[] = [
      {
        value: 'auto',
        label: autoSuffix ? `自动识别 · ${autoSuffix}` : '自动识别产物',
        kind: 'auto',
        iconName: autoSuffix || undefined,
      },
      {value: 'none', label: '关闭产物高亮', kind: 'none'},
    ]
    const currentScene = scene.value
    if (!currentScene) return list

    const balance = summarizeAreaProduction(currentScene.areas, currentScene.product?.id)
    const seen = new Set<number>()
    const addItem = (itemId: number, fallbackName: string, rate: number): void => {
      if (seen.has(itemId)) return
      seen.add(itemId)
      const displayName = options.itemName?.(itemId) || fallbackName
      list.push({
        value: itemId,
        label: displayName,
        kind: 'item',
        iconName: displayName,
        rateText: rate > 0 ? `${formatFlowRate(rate, true)}/分` : undefined,
      })
    }

    for (const row of balance.outputs) {
      addItem(row.itemId, row.name, row.ratePerMinute)
    }
    // 补充中间品（仅被厂内完全消化、净产出为 0 但仍在产线中生产的物品），便于排线排查。
    const grossOutputs = new Map<number, number>()
    for (const area of currentScene.areas) {
      for (const [idStr, rate] of Object.entries(area.production?.grossOutputs ?? {})) {
        const id = Number(idStr)
        if (!seen.has(id) && rate > 0) {
          grossOutputs.set(id, (grossOutputs.get(id) ?? 0) + rate)
        }
      }
    }
    const intermediates = [...grossOutputs.entries()].sort((a, b) => b[1] - a[1] || a[0] - b[0])
    for (const [id, rate] of intermediates) {
      addItem(id, itemNameOf(id) ?? `物品 ${id}`, rate)
    }
    return list
  })

  const areaOptions = computed(() => {
    const areas = scene.value?.areas ?? []
    if (areas.length <= 1) return []
    return [
      {value: '', label: `全部区域 · 共 ${areas.length} 个`},
      ...areas.map(area => ({
        value: String(area.index),
        label: `Area ${area.index} · ${area.width} × ${area.height} 格`,
      })),
    ]
  })

  const telemetry = computed<ReportTelemetry | null>(() => {
    const current = preview.value
    if (!current) return null
    const selectedAreas = settings.area === ''
      ? current.scene.areas
      : current.scene.areas.filter(a => String(a.index) === settings.area)
    if (!selectedAreas.length) return null
    const inv = summarizeBuildingInventory(selectedAreas)
    let totalDemandWatts = 0
    let totalGenerationWatts = 0
    for (const row of inv.rows) {
      totalDemandWatts += row.demandWatts
      totalGenerationWatts += row.generationWatts
    }
    const entityCount = settings.area === ''
      ? current.scene.stats.entities
      : inv.rows.reduce((sum, row) => sum + row.count, 0)
    const machineCount = settings.area === ''
      ? current.scene.stats.machines
      : selectedAreas.reduce((sum, area) => sum + area.buildings.filter(b => b.manufacturing).length, 0)
    const stationCount = settings.area === ''
      ? current.scene.stats.stations
      : selectedAreas.reduce((sum, area) => sum + area.buildings.filter(b => b.stationNumber !== undefined).length, 0)
    return {
      canvasWidth: current.exportWidth,
      canvasHeight: current.exportHeight,
      nativeScale: current.nativeScale,
      tileCount: current.tileCount,
      previewDownscaled: current.previewDownscaled,
      entities: entityCount,
      machines: machineCount,
      stations: stationCount,
      areaCount: current.scene.areas.length,
      scopeLabel: settings.area === '' ? '全图' : `Area ${settings.area}`,
      buildingTypes: inv.rows.length,
      footprintGrid2: Math.round(inv.footprintGrid2),
      totalDemandWatts,
      totalGenerationWatts,
      unknownModels: current.scene.unknownModels.length,
    }
  })

  const busy = computed(() => analyzing.value || painting.value)
  const problem = computed(() => dimensionError.value || analysisError.value || paintError.value || actionError.value)
  const canExport = computed(() => Boolean(preview.value) && !busy.value && !dimensionError.value && !analysisError.value && !paintError.value)

  // =============== 导出、复制与重置动作 ===============
  const resetSettings = (): void => {
    const keepTheme = settings.theme
    settings.theme = keepTheme
    settings.buildingList = true
    settings.title = ''
    settings.width = '1600'
    settings.height = ''
    settings.nativeScale = false
    settings.occupancy = 'production'
    settings.highlight = 'auto'
    settings.area = ''
    Object.assign(layers, defaultFloorplanLayers)
    actionError.value = ''
  }

  const retry = (): void => {
    actionError.value = ''
    if (analysisError.value || !scene.value) runAnalysis(true)
    else runRender(true)
  }

  // 在浏览器侧将所有原画分块拼接到单张离屏 Canvas（用于剪贴板复制或非桌面端回退下载）。
  const stitchTilesInBrowser = async (
    currentScene: FloorplanScene,
    opts: RenderOptions,
    planned: FloorplanLayoutSummary,
    signal?: AbortSignal,
    onProgress?: (p: ReportExportProgress) => void,
  ): Promise<Blob> => {
    const maxBrowserEdge = 16384
    const maxBrowserPixels = 64 * 1024 * 1024
    if (planned.width > maxBrowserEdge || planned.height > maxBrowserEdge || planned.width * planned.height > maxBrowserPixels) {
      throw new Error(`原画尺寸（${planned.width} × ${planned.height} px）超出浏览器单画布上限，请在桌面端点击「导出 PNG」使用后端强制分块拼接`)
    }
    const merged = document.createElement('canvas')
    merged.width = planned.width
    merged.height = planned.height
    const mctx = merged.getContext('2d')
    if (!mctx) throw new Error('当前环境无法创建拼接画布')
    await renderFloorplanTiled(currentScene, {
      ...opts,
      signal,
      onTile: async chunk => {
        const bitmap = await createImageBitmap(chunk.blob)
        try {
          mctx.drawImage(bitmap, chunk.x, chunk.y)
        } finally {
          bitmap.close()
        }
        onProgress?.({done: chunk.index, total: chunk.total})
      },
    })
    return canvasToPngBlob(merged)
  }

  const exportPng = async (): Promise<boolean> => {
    const current = preview.value
    if (!current || !canExport.value || exporting.value) return false
    exporting.value = true
    exportProgress.value = null
    actionError.value = ''
    const controller = new AbortController()
    exportAbort = controller
    let activeSessionId = ''
    try {
      const opts = renderOptions.value
      // 原画材质模式强制走分块无损拼接管线（桌面端走 Go 行带流式直写磁盘，不压缩且不受浏览器单画布限制）。
      if (settings.nativeScale) {
        const planned = planFloorplanLayout(current.scene, opts)
        if (hasDesktopReportStitchBridge()) {
          const session = await beginFactoryReportStitch(current.title, planned.width, planned.height)
          if (!session.sessionId) return false
          activeSessionId = session.sessionId
          const totalTiles = Math.ceil(planned.width / session.tileWidth) * Math.ceil(planned.height / session.bandHeight)
          exportProgress.value = {done: 0, total: totalTiles}
          await renderFloorplanTiled(current.scene, {
            ...opts,
            tileWidth: session.tileWidth,
            bandHeight: session.bandHeight,
            signal: controller.signal,
            onTile: async chunk => {
              await appendFactoryReportTile(activeSessionId, chunk.x, chunk.y, chunk.blob)
              exportProgress.value = {done: chunk.index, total: chunk.total}
            },
          })
          const savedPath = await finishFactoryReportStitch(activeSessionId)
          activeSessionId = ''
          message.success(`原画材质工程报告已拼接导出（${planned.width} × ${planned.height} px）：${extractFileName(savedPath)}`)
          return true
        }
        exportProgress.value = {done: 0, total: planned.tileCount}
        const blob = await stitchTilesInBrowser(current.scene, opts, planned, controller.signal, p => { exportProgress.value = p })
        const savedPath = await exportFactoryReportPNG(current.title, blob)
        if (!savedPath) return false
        message.success(`原画材质工程报告已拼接导出：${extractFileName(savedPath)}`)
        return true
      }

      const blob = await canvasToPngBlob(current.canvas)
      const savedPath = await exportFactoryReportPNG(current.title, blob)
      if (!savedPath) return false
      message.success(`工程报告已导出：${extractFileName(savedPath)}`)
      return true
    } catch (err) {
      if (activeSessionId) {
        await abortFactoryReportStitch(activeSessionId)
      }
      if (!controller.signal.aborted) {
        actionError.value = errorMessageOf(err)
      }
      return false
    } finally {
      if (exportAbort === controller) exportAbort = undefined
      exportProgress.value = null
      exporting.value = false
    }
  }

  const copyImage = async (): Promise<boolean> => {
    const current = preview.value
    if (!current || !canExport.value || copying.value) return false
    copying.value = true
    actionError.value = ''
    try {
      if (typeof ClipboardItem === 'undefined' || !navigator.clipboard?.write) {
        throw new Error('当前运行环境不支持直接复制图片，请点击「导出 PNG」保存文件')
      }
      let blob: Blob
      if (settings.nativeScale) {
        const opts = renderOptions.value
        const planned = planFloorplanLayout(current.scene, opts)
        if (planned.width > MAX_CANVAS_EDGE || planned.height > MAX_CANVAS_EDGE || planned.width * planned.height > MAX_CANVAS_PIXELS) {
          throw new Error(`原画尺寸过大（${planned.width} × ${planned.height} px），超出剪贴板位图上限，请点击「导出 PNG」使用强制分块拼接保存`)
        }
        blob = current.previewDownscaled
          ? await stitchTilesInBrowser(current.scene, opts, planned)
          : await canvasToPngBlob(current.canvas)
      } else {
        blob = await canvasToPngBlob(current.canvas)
      }
      await navigator.clipboard.write([new ClipboardItem({'image/png': blob})])
      copied.value = true
      window.clearTimeout(copiedTimer)
      copiedTimer = window.setTimeout(() => { copied.value = false }, 2200)
      message.success(settings.nativeScale ? '原画材质工程报告已复制到剪贴板' : '工程报告图片已复制到剪贴板')
      return true
    } catch (err) {
      actionError.value = errorMessageOf(err)
      return false
    } finally {
      copying.value = false
    }
  }

  onScopeDispose(() => {
    stopAnalyze()
    stopRender()
    stopExport()
    window.clearTimeout(copiedTimer)
  })

  return {
    settings,
    layers,
    scene,
    preview,
    layoutSummary,
    telemetry,
    activePreset,
    activeWidthPreset,
    effectiveTitle,
    highlightOptions,
    areaOptions,
    analyzing,
    painting,
    busy,
    exporting,
    exportProgress,
    copying,
    copied,
    dimensionError,
    problem,
    canExport,
    setTheme,
    applyPreset,
    toggleLayer,
    applyWidthPreset,
    resetSettings,
    retry,
    exportPng,
    copyImage,
    formatCompactWatts,
  }
}
