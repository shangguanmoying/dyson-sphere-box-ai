<script setup lang="ts">
import {
  AlertTriangle,
  Check,
  Copy,
  Download,
  DraftingCompass,
  Moon,
  RefreshCw,
  RotateCcw,
  Sun,
  X,
  ZoomIn,
  ZoomOut,
} from '@lucide/vue'
import type {SelectOption} from 'naive-ui'
import {computed, h, onBeforeUnmount, onMounted, reactive, ref, watch, type VNodeChild} from 'vue'
import type {QuantWorkspace} from '../../../composables/dysonSphere/useQuantWorkspace'
import {
  REPORT_LAYER_ITEMS,
  REPORT_PRESETS,
  REPORT_WIDTH_PRESETS,
  useBlueprintReport,
  type ReportHighlightOption,
} from '../../../composables/dysonSphere/useBlueprintReport'
import OrbitalLoader from '../../common/orbital-loader.vue'
import ItemIcon from './item-icon.vue'

// =============== 蓝图工程报告导出台 ===============
// 职责：接入 blueprint-charts 库，提供所见即所得的蓝图工程俯视图审阅、图层/画幅/主题精调与原生 PNG 导出能力。
// 使用：蓝图生成器传入量化工作区 w；蓝图资源库等独立入口直接传入 code / title / loading / active。
// 边界：不修改工作区或磁盘蓝图编码、不修改应用全局日夜主题；弹窗关闭或页面失活时自动释放后台解析任务。

const props = withDefaults(defineProps<{
  w?: QuantWorkspace
  code?: string
  title?: string
  loading?: boolean
  active?: boolean
  heading?: string
  itemName?: (id: number) => string
}>(), {
  code: '',
  title: '',
  loading: false,
  active: true,
  heading: '蓝图工程报告',
})
const show = defineModel<boolean>('show', {default: false})

const blueprintCode = computed(() => props.code || props.w?.code || '')
const blueprintTitle = computed(() => props.title || props.w?.name || props.w?.sourceName || '工厂蓝图')
const hostActive = computed(() => (props.w ? props.w.active : props.active))

const report = reactive(useBlueprintReport({
  code: blueprintCode,
  defaultTitle: blueprintTitle,
  visible: show,
  itemName: props.itemName ?? (props.w ? id => props.w!.itemName(id) : undefined),
}))

// 页面进入 KeepAlive 失活态时自动收起弹窗，防止残留后台任务或遮挡其它页面。
watch(hostActive, active => {
  if (!active && show.value) show.value = false
})

// =============== 交互式图纸舞台（缩放与平移） ===============
// 说明：默认自动适应窗口完整呈现图纸；支持滚轮以指针为锚点缩放、拖拽平移与双击在「适应 ↔ 100%」间快速切换。
const stageViewport = ref<HTMLElement | null>(null)
const canvasHost = ref<HTMLElement | null>(null)
const stageSize = reactive({width: 820, height: 600})
const zoomMode = ref<'fit' | 'manual'>('fit')
const manualZoom = ref(1)
const pan = reactive({x: 0, y: 0})
const dragging = ref(false)
let dragOrigin = {pointerX: 0, pointerY: 0, panX: 0, panY: 0}
let stageObserver: ResizeObserver | undefined

const MIN_ZOOM = 0.2
const MAX_ZOOM = 3.2
const STAGE_PADDING = 32

const fitScale = computed(() => {
  const current = report.preview
  if (!current || stageSize.width <= 0 || stageSize.height <= 0) return 1
  const availW = Math.max(120, stageSize.width - STAGE_PADDING * 2)
  const availH = Math.max(120, stageSize.height - STAGE_PADDING * 2)
  return Math.min(1, availW / current.width, availH / current.height)
})

const effectiveScale = computed(() => (zoomMode.value === 'fit' ? fitScale.value : manualZoom.value))
const zoomPercent = computed(() => Math.round(effectiveScale.value * 100))

const clampPan = (x: number, y: number, scale: number): {x: number; y: number} => {
  const current = report.preview
  if (!current) return {x: 0, y: 0}
  const limitX = Math.max(80, (current.width * scale) / 2 + stageSize.width / 2 - 96)
  const limitY = Math.max(80, (current.height * scale) / 2 + stageSize.height / 2 - 96)
  return {
    x: Math.min(limitX, Math.max(-limitX, x)),
    y: Math.min(limitY, Math.max(-limitY, y)),
  }
}

const resetToFit = (): void => {
  zoomMode.value = 'fit'
  pan.x = 0
  pan.y = 0
}

const setZoomAt = (nextScale: number, anchorX = 0, anchorY = 0): void => {
  const oldScale = effectiveScale.value
  const clamped = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, nextScale))
  const ratio = clamped / Math.max(0.01, oldScale)
  const nextPan = clampPan(
    anchorX - (anchorX - pan.x) * ratio,
    anchorY - (anchorY - pan.y) * ratio,
    clamped,
  )
  zoomMode.value = 'manual'
  manualZoom.value = clamped
  pan.x = nextPan.x
  pan.y = nextPan.y
}

const setNativeZoom = (): void => {
  zoomMode.value = 'manual'
  manualZoom.value = 1
  pan.x = 0
  pan.y = 0
}

const stepZoom = (factor: number): void => {
  setZoomAt(effectiveScale.value * factor, 0, 0)
}

const onStageWheel = (event: WheelEvent): void => {
  if (!report.preview || !stageViewport.value) return
  event.preventDefault()
  const rect = stageViewport.value.getBoundingClientRect()
  const dx = event.clientX - (rect.left + rect.width / 2)
  const dy = event.clientY - (rect.top + rect.height / 2)
  const factor = event.deltaY < 0 ? 1.14 : 1 / 1.14
  setZoomAt(effectiveScale.value * factor, dx, dy)
}

const onStageDoubleClick = (event: MouseEvent): void => {
  if (!report.preview || !stageViewport.value) return
  if (zoomMode.value === 'fit') {
    const rect = stageViewport.value.getBoundingClientRect()
    const dx = event.clientX - (rect.left + rect.width / 2)
    const dy = event.clientY - (rect.top + rect.height / 2)
    setZoomAt(1, dx, dy)
  } else {
    resetToFit()
  }
}

const onStagePointerDown = (event: PointerEvent): void => {
  if (event.button !== 0 || !report.preview) return
  const target = event.currentTarget as HTMLElement
  target.setPointerCapture(event.pointerId)
  dragging.value = true
  dragOrigin = {pointerX: event.clientX, pointerY: event.clientY, panX: pan.x, panY: pan.y}
  if (zoomMode.value === 'fit') {
    manualZoom.value = fitScale.value
    zoomMode.value = 'manual'
  }
}

const onStagePointerMove = (event: PointerEvent): void => {
  if (!dragging.value) return
  const next = clampPan(
    dragOrigin.panX + (event.clientX - dragOrigin.pointerX),
    dragOrigin.panY + (event.clientY - dragOrigin.pointerY),
    effectiveScale.value,
  )
  pan.x = next.x
  pan.y = next.y
}

const onStagePointerUp = (event: PointerEvent): void => {
  if (!dragging.value) return
  dragging.value = false
  const target = event.currentTarget as HTMLElement
  if (target.hasPointerCapture(event.pointerId)) {
    target.releasePointerCapture(event.pointerId)
  }
}

const sheetPlateStyle = computed(() => {
  const current = report.preview
  if (!current) return undefined
  return {
    width: `${current.width}px`,
    height: `${current.height}px`,
    transform: `translate3d(calc(-50% + ${pan.x}px), calc(-50% + ${pan.y}px), 0) scale(${effectiveScale.value})`,
  }
})

// 挂载最新渲染的 Canvas，首次挂载或画幅比例变化时恢复适应视图以防超出可见区。
watch(
  [canvasHost, () => report.preview],
  ([host, current], [prevHost, prev]) => {
    if (!host) return
    if (!current) {
      host.replaceChildren()
      return
    }
    host.replaceChildren(current.canvas)
    if (!prevHost || !prev || prev.width !== current.width || prev.height !== current.height) {
      resetToFit()
    }
  },
  {flush: 'post', immediate: true},
)

// 追踪舞台容器尺寸变化以实时校准适应缩放比。
watch(stageViewport, el => {
  stageObserver?.disconnect()
  stageObserver = undefined
  if (!el) return
  const sync = (): void => {
    stageSize.width = el.clientWidth
    stageSize.height = el.clientHeight
  }
  sync()
  stageObserver = new ResizeObserver(sync)
  stageObserver.observe(el)
}, {flush: 'post'})

// 键盘快捷缩放：仅在弹窗开启且焦点未落入输入框时生效。
const onKeyDown = (event: KeyboardEvent): void => {
  if (!show.value || !report.preview) return
  const target = event.target as HTMLElement | null
  if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable)) return
  if (event.key === '+' || event.key === '=') {
    event.preventDefault()
    stepZoom(1.18)
  } else if (event.key === '-') {
    event.preventDefault()
    stepZoom(1 / 1.18)
  } else if (event.key === '0') {
    event.preventDefault()
    resetToFit()
  } else if (event.key === '1') {
    event.preventDefault()
    setNativeZoom()
  }
}

onMounted(() => window.addEventListener('keydown', onKeyDown))
onBeforeUnmount(() => {
  stageObserver?.disconnect()
  window.removeEventListener('keydown', onKeyDown)
})

// =============== 产物高亮与遥测渲染辅助 ===============
const highlightSelectOptions = computed<SelectOption[]>(() =>
  report.highlightOptions.map(item => ({
    value: item.value,
    label: item.label,
    kind: item.kind,
    iconName: item.iconName,
    rateText: item.rateText,
  })),
)

const renderHighlightLabel = (option: SelectOption): VNodeChild => {
  const meta = option as unknown as ReportHighlightOption
  return h('span', {class: 'highlight-opt'}, [
    meta.iconName ? h(ItemIcon, {name: meta.iconName, size: 14}) : null,
    h('span', {class: 'highlight-opt-name'}, meta.label),
    meta.rateText ? h('span', {class: 'highlight-opt-rate type-display'}, meta.rateText) : null,
  ])
}

const telemetryDetailTooltip = computed(() => {
  const t = report.telemetry
  if (!t) return ''
  const lines = []
  if (t.nativeScale) {
    lines.push(`原画材质：32 px/格 无损不压缩（导出强制分块拼接，共 ${t.tileCount} 块）`)
    if (t.previewDownscaled) {
      lines.push(`预览画布已等比适配以保持缩放流畅，导出 PNG 为完整 ${t.canvasWidth} × ${t.canvasHeight} px 原画`)
    }
  }
  lines.push(
    `统计范围：${t.scopeLabel} · ${t.buildingTypes} 类建筑`,
    `实体总数：${t.entities.toLocaleString('zh-CN')}（生产设备 ${t.machines.toLocaleString('zh-CN')} 台，物流塔 ${t.stations} 座）`,
    `去重占地：${t.footprintGrid2.toLocaleString('zh-CN')} 格²`,
    `额定耗电：${report.formatCompactWatts(t.totalDemandWatts)}`,
  )
  if (t.totalGenerationWatts > 0) {
    lines.push(`额定发电：${report.formatCompactWatts(t.totalGenerationWatts)}`)
  }
  if (t.unknownModels > 0) {
    lines.push(`未收录模型：${t.unknownModels} 种（已在图中标示物品编号）`)
  }
  return lines.join('\n')
})

const stageBusy = computed(() => props.loading || report.busy)
const canRunExport = computed(() => !props.loading && report.canExport)

const stageStatusText = computed(() => {
  if (props.loading) return '正在读取蓝图文件…'
  if (report.exportProgress) {
    return `正在强制分块无损拼接（${report.exportProgress.done} / ${report.exportProgress.total} 块）…`
  }
  if (report.exporting) return '正在编码无损 PNG…'
  if (report.analyzing) return '正在解析蓝图结构…'
  if (report.painting) return '正在渲染高清工程图纸…'
  return ''
})

const exportProgressRatio = computed(() => {
  const p = report.exportProgress
  if (!p || p.total <= 0) return null
  return Math.max(0.04, Math.min(1, p.done / p.total))
})

const exportButtonText = computed(() => {
  if (report.exportProgress) {
    return `拼接 ${report.exportProgress.done}/${report.exportProgress.total}`
  }
  if (report.exporting) return '导出中…'
  return report.settings.nativeScale ? '拼接导出 PNG' : '导出 PNG'
})
</script>

<template>
  <!-- ~ 蓝图工程报告导出台弹窗 -->
  <!-- * 说明：左幅为交互式工程图纸审阅舞台（支持滚轮锚点缩放、拖拽平移与双击 1:1 检验），右栏为精简参数控制轨与原生 PNG 导出动作 -->
  <!-- * 交互：实时复用已解析场景切换日夜成图、图层预设、画幅与产物高亮；支持一键复制图片或通过桌面原生对话框保存 PNG -->
  <!-- * 依赖：useBlueprintReport（封装 blueprint-charts Worker 解析与 Canvas 渲染）及 useQuantWorkspace 蓝图状态 -->
  <!-- * 边界：仅在弹窗显示时激活解析；参数改动期间工作区若处于上次结果态，提供非阻塞提醒与快捷重新生成入口 -->
  <n-modal
    v-model:show="show"
    :auto-focus="false"
    :mask-closable="true"
    transform-origin="center"
  >
    <section
      class="report-studio"
      role="dialog"
      aria-modal="true"
      aria-labelledby="report-studio-title"
    >
      <!-- 顶部工作室标题栏 -->
      <header class="studio-head">
        <div class="studio-identity">
          <span class="studio-emblem" aria-hidden="true">
            <DraftingCompass :size="15" />
          </span>
          <h2 id="report-studio-title">{{ heading }}</h2>
          <span class="head-sep" aria-hidden="true" />
          <span class="studio-doc-name" :title="report.effectiveTitle">{{ report.effectiveTitle }}</span>
          <template v-if="w">
            <span v-if="w.replay" class="studio-badge is-neutral">导入回放</span>
            <span v-else-if="w.generating" class="studio-badge is-live">
              <OrbitalLoader size="xs" inline label="工作区正在生成新蓝图" />
            </span>
            <span v-else-if="w.previewStale" class="studio-badge is-warn" title="工作区参数已改动，当前图纸对应上一次成功生成的蓝图">
              上次结果
            </span>
          </template>
        </div>
        <div class="studio-head-actions">
          <slot name="header-actions" />
          <button type="button" class="studio-close" aria-label="关闭蓝图工程报告" @click="show = false">
            <X :size="15" />
          </button>
        </div>
      </header>

      <!-- 主体双栏工作区：左图纸审阅舞台 + 右参数控制轨 -->
      <div class="studio-body">
        <!-- ~ 左侧：交互式图纸舞台 -->
        <div class="studio-stage" :aria-busy="stageBusy || report.exporting">
          <!-- 顶部无阻塞扫光/分块拼接进度条 -->
          <div
            v-if="stageBusy || report.exporting"
            class="stage-progress"
            :class="{'is-determinate': exportProgressRatio !== null}"
            :style="exportProgressRatio !== null ? {'--progress': String(exportProgressRatio)} : undefined"
            role="progressbar"
            :aria-valuetext="stageStatusText"
          />

          <!-- 上次结果非阻塞提醒条 -->
          <div v-if="w && !w.replay && w.previewStale && !w.generating" class="stage-banner is-warn">
            <AlertTriangle :size="13" />
            <span>{{ w.generationFailed ? '最近一次蓝图生成未成功，当前预览基于上次成功结果。' : '工作区量化参数已变动，当前图纸基于上次成功结果。' }}</span>
            <button
              v-if="!w.autoRun && w.plan && !w.quantStale && !w.solving"
              type="button"
              class="banner-action"
              @click="w.generate"
            >
              <RefreshCw :size="11" />重新生成
            </button>
          </div>

          <!-- 错误提示条（保留上一次有效图纸以便对照修正） -->
          <div v-if="report.problem" class="stage-banner is-error" role="alert">
            <AlertTriangle :size="13" />
            <span>{{ report.problem }}</span>
            <button v-if="!report.dimensionError" type="button" class="banner-action" @click="report.retry">
              <RefreshCw :size="11" />重试
            </button>
          </div>

          <!-- 制图板画布视口 -->
          <div
            ref="stageViewport"
            class="stage-viewport"
            :class="{'is-dragging': dragging, 'is-pannable': Boolean(report.preview)}"
            @wheel="onStageWheel"
            @dblclick="onStageDoubleClick"
            @pointerdown="onStagePointerDown"
            @pointermove="onStagePointerMove"
            @pointerup="onStagePointerUp"
            @pointercancel="onStagePointerUp"
          >
            <!-- 四角精密对准刻标 -->
            <span class="stage-tick is-tl" aria-hidden="true" />
            <span class="stage-tick is-tr" aria-hidden="true" />
            <span class="stage-tick is-bl" aria-hidden="true" />
            <span class="stage-tick is-br" aria-hidden="true" />

            <!-- 渲染出的工程报告图板 -->
            <div
              v-show="report.preview"
              class="sheet-plate"
              :class="[
                report.preview?.theme === 'dark' ? 'is-sheet-dark' : 'is-sheet-light',
                {'is-updating': stageBusy},
              ]"
              :style="sheetPlateStyle"
            >
              <div ref="canvasHost" class="sheet-canvas-host" />
            </div>

            <!-- 首次加载占位态 -->
            <div v-if="!report.preview" class="stage-empty">
              <OrbitalLoader v-if="stageBusy" size="md" />
              <DraftingCompass v-else :size="24" class="empty-ico" />
              <p>{{ stageBusy ? stageStatusText : (report.problem || '准备生成蓝图工程报告…') }}</p>
            </div>

            <!-- 局部重绘/分块拼接轻量角标提示 -->
            <div v-if="report.preview && (stageBusy || report.exporting)" class="stage-busy-chip">
              <OrbitalLoader size="xs" inline :label="stageStatusText" />
            </div>
          </div>

          <!-- 底部工程遥测与缩放操控栏 -->
          <footer class="stage-foot">
            <div v-if="report.telemetry" class="stage-telemetry" :title="telemetryDetailTooltip">
              <span class="tele-item is-strong type-display">
                {{ report.telemetry.canvasWidth }} × {{ report.telemetry.canvasHeight }} px
              </span>
              <span v-if="report.telemetry.nativeScale" class="tele-native-badge">
                原画 1:1
              </span>
              <span class="tele-sep" aria-hidden="true" />
              <span class="tele-item">
                <strong class="type-display">{{ report.telemetry.entities.toLocaleString('zh-CN') }}</strong> 实体
              </span>
              <span class="tele-item">
                <strong class="type-display">{{ report.telemetry.machines.toLocaleString('zh-CN') }}</strong> 设备
              </span>
              <span class="tele-item">
                <strong class="type-display">{{ report.telemetry.stations }}</strong> 塔
              </span>
              <span v-if="report.telemetry.areaCount > 1" class="tele-item">
                <strong class="type-display">{{ report.telemetry.areaCount }}</strong> 区域
              </span>
              <span v-if="report.telemetry.totalDemandWatts > 0" class="tele-item is-power">
                耗电 <strong class="type-display">{{ report.formatCompactWatts(report.telemetry.totalDemandWatts) }}</strong>
              </span>
            </div>
            <div v-else class="stage-telemetry is-muted">
              <span>{{ stageStatusText || '等待工程图纸就绪' }}</span>
            </div>

            <div class="zoom-dock" role="group" aria-label="图纸预览缩放">
              <button
                type="button"
                class="zoom-btn"
                :class="{'is-active': zoomMode === 'fit'}"
                :aria-pressed="zoomMode === 'fit'"
                :disabled="!report.preview"
                title="适应窗口显示完整图纸（快捷键 0）"
                @click="resetToFit"
              >适应</button>
              <button
                type="button"
                class="zoom-btn type-display"
                :class="{'is-active': zoomMode === 'manual' && zoomPercent === 100}"
                :aria-pressed="zoomMode === 'manual' && zoomPercent === 100"
                :disabled="!report.preview"
                :title="report.preview?.previewDownscaled ? '100% 预览画布像素（原画过大已适配预览，导出仍为完整无损原画）' : '100% 原始像素检验（快捷键 1 或双击图纸）'"
                @click="setNativeZoom"
              >100%</button>
              <span class="zoom-sep" aria-hidden="true" />
              <button
                type="button"
                class="zoom-icon-btn"
                aria-label="缩小预览"
                title="缩小（快捷键 -）"
                :disabled="!report.preview || effectiveScale <= MIN_ZOOM + 0.01"
                @click="stepZoom(1 / 1.18)"
              ><ZoomOut :size="13" /></button>
              <span class="zoom-readout type-display" aria-live="polite">{{ report.preview ? `${zoomPercent}%` : '—' }}</span>
              <button
                type="button"
                class="zoom-icon-btn"
                aria-label="放大预览"
                title="放大（快捷键 +）"
                :disabled="!report.preview || effectiveScale >= MAX_ZOOM - 0.01"
                @click="stepZoom(1.18)"
              ><ZoomIn :size="13" /></button>
            </div>
          </footer>
        </div>

        <!-- ~ 右侧：制图参数控制轨 -->
        <aside class="studio-rail" aria-label="报告导出参数">
          <div class="rail-scroll">
            <!-- 分区 1：成图外观与工程面板 -->
            <section class="rail-section">
              <div class="section-head">
                <span class="section-title">成图外观</span>
                <span class="section-hint">独立于应用主题</span>
              </div>
              <div class="theme-seg" :class="{'is-dark': report.settings.theme === 'dark'}" role="radiogroup" aria-label="成图日夜风格">
                <i class="seg-thumb" aria-hidden="true" />
                <button
                  type="button"
                  role="radio"
                  class="seg-opt"
                  :class="{'is-on': report.settings.theme === 'light'}"
                  :aria-checked="report.settings.theme === 'light'"
                  @click="report.setTheme('light')"
                ><Sun :size="13" /><span>日间制图</span></button>
                <button
                  type="button"
                  role="radio"
                  class="seg-opt"
                  :class="{'is-on': report.settings.theme === 'dark'}"
                  :aria-checked="report.settings.theme === 'dark'"
                  @click="report.setTheme('dark')"
                ><Moon :size="13" /><span>深空暗室</span></button>
              </div>

              <label class="switch-row">
                <span class="switch-copy">
                  <span class="switch-title">右侧工程分析面板</span>
                  <span class="switch-desc">产能净流 · 分组建筑清单 · 占地与电力</span>
                </span>
                <n-switch v-model:value="report.settings.buildingList" size="small" />
              </label>
            </section>

            <!-- 分区 2：画幅规格 -->
            <section class="rail-section">
              <div class="section-head">
                <span class="section-title">画幅规格</span>
                <span class="section-hint">{{ report.settings.nativeScale ? '不压缩 · 强制分块拼接' : '导出与预览 1:1 一致' }}</span>
              </div>
              <div class="width-presets" role="group" aria-label="预设画幅规格">
                <button
                  v-for="item in REPORT_WIDTH_PRESETS"
                  :key="item.key"
                  type="button"
                  class="preset-tile"
                  :class="{'is-active': report.activeWidthPreset === item.key}"
                  :aria-pressed="report.activeWidthPreset === item.key"
                  :disabled="report.exporting"
                  :title="item.hint"
                  @click="report.applyWidthPreset(item)"
                >
                  <span class="tile-name">{{ item.label }}</span>
                  <span class="tile-val type-display">{{ item.badge }}</span>
                </button>
              </div>
              <div v-if="report.settings.nativeScale" class="native-spec-box">
                <div class="native-spec-row">
                  <span class="field-label">导出原画尺寸</span>
                  <span class="native-spec-dim type-mono">
                    {{ report.layoutSummary ? `${report.layoutSummary.width} × ${report.layoutSummary.height} px` : '计算中…' }}
                  </span>
                </div>
                <p class="native-spec-note">
                  <span>原生 32px/格不压缩 · 强制分块拼接（{{ report.layoutSummary?.tileCount ?? 1 }} 块）</span>
                  <span v-if="report.preview?.previewDownscaled" class="native-spec-preview-tag">· 舞台等比预览</span>
                </p>
              </div>
              <div v-else class="dim-grid">
                <label class="dim-field">
                  <span class="field-label">宽度</span>
                  <span class="dim-input-wrap">
                    <input
                      v-model="report.settings.width"
                      class="dim-input type-mono"
                      inputmode="numeric"
                      placeholder="1600"
                      :disabled="report.exporting"
                      aria-label="图表宽度（像素）"
                    />
                    <span class="dim-unit type-mono">px</span>
                  </span>
                </label>
                <label class="dim-field">
                  <span class="field-label">高度</span>
                  <span class="dim-input-wrap">
                    <input
                      v-model="report.settings.height"
                      class="dim-input type-mono"
                      inputmode="numeric"
                      placeholder="自动"
                      :disabled="report.exporting"
                      aria-label="图表高度（像素，留空自动按比例）"
                    />
                    <span class="dim-unit type-mono">px</span>
                  </span>
                </label>
              </div>
            </section>

            <!-- 分区 3：图纸图层与快捷预设 -->
            <section class="rail-section">
              <div class="section-head">
                <span class="section-title">图纸图层</span>
                <div class="preset-pills" role="group" aria-label="图层快捷预设">
                  <button
                    v-for="preset in REPORT_PRESETS"
                    :key="preset.key"
                    type="button"
                    class="mini-pill"
                    :class="{'is-active': report.activePreset === preset.key}"
                    :title="preset.hint"
                    @click="report.applyPreset(preset.key)"
                  >{{ preset.label }}</button>
                </div>
              </div>
              <div class="layer-matrix" role="group" aria-label="图纸显示图层">
                <button
                  v-for="item in REPORT_LAYER_ITEMS"
                  :key="item.key"
                  type="button"
                  class="layer-chip"
                  :class="{'is-on': report.layers[item.key]}"
                  :aria-pressed="report.layers[item.key]"
                  @click="report.toggleLayer(item.key)"
                >
                  <span class="layer-dot" :style="{'--dot': item.dotColor}" aria-hidden="true" />
                  <span class="layer-label">{{ item.label }}</span>
                </button>
              </div>
              <label class="switch-row">
                <span class="switch-copy">
                  <span class="switch-title">设备产物图标</span>
                  <span class="switch-desc">在建造设备上同比缩放渲染配方产物图标</span>
                </span>
                <n-switch v-model:value="report.layers.recipeIcons" size="small" aria-label="设备产物图标" />
              </label>
            </section>

            <!-- 分区 4：标注与口径 -->
            <section class="rail-section">
              <div class="section-head">
                <span class="section-title">标注与口径</span>
              </div>
              <div class="form-stack">
                <label class="form-field">
                  <span class="field-label">图幅标题</span>
                  <n-input
                    v-model:value="report.settings.title"
                    size="small"
                    clearable
                    maxlength="80"
                    :placeholder="blueprintTitle"
                    aria-label="工程报告图幅标题"
                  />
                </label>

                <div class="form-field">
                  <span class="field-label">产物路线高亮</span>
                  <n-select
                    v-model:value="report.settings.highlight"
                    size="small"
                    :options="highlightSelectOptions"
                    :render-label="renderHighlightLabel"
                    :consistent-menu-width="false"
                    aria-label="高亮产物路线"
                  />
                </div>

                <div class="form-field">
                  <span class="field-label">空白区域统计口径</span>
                  <div class="occ-seg" role="radiogroup" aria-label="空白区域统计口径">
                    <button
                      type="button"
                      role="radio"
                      class="occ-btn"
                      :class="{'is-on': report.settings.occupancy === 'production'}"
                      :aria-checked="report.settings.occupancy === 'production'"
                      title="仅按生产设备与物流塔的建造盒统计空白矩形"
                      @click="report.settings.occupancy = 'production'"
                    >生产与物流塔</button>
                    <button
                      type="button"
                      role="radio"
                      class="occ-btn"
                      :class="{'is-on': report.settings.occupancy === 'facilities'}"
                      :aria-checked="report.settings.occupancy === 'facilities'"
                      title="将供电、仓储、分流与防御等全部已知固定建筑纳入占位"
                      @click="report.settings.occupancy = 'facilities'"
                    >全部固定建筑</button>
                  </div>
                </div>

                <div v-if="report.areaOptions.length" class="form-field">
                  <span class="field-label">导出分区</span>
                  <n-select
                    v-model:value="report.settings.area"
                    size="small"
                    :options="report.areaOptions"
                    aria-label="选择导出蓝图分区"
                  />
                </div>
              </div>
            </section>
          </div>

          <!-- 底部固定导出操作栏 -->
          <footer class="rail-foot">
            <n-tooltip>
              <template #trigger>
                <n-button
                  size="small"
                  quaternary
                  :disabled="report.exporting"
                  aria-label="恢复默认导出设置"
                  @click="report.resetSettings"
                >
                  <template #icon><RotateCcw :size="14" /></template>
                </n-button>
              </template>
              恢复默认制图配置
            </n-tooltip>

            <div class="foot-primary-group">
              <n-button
                size="small"
                secondary
                :disabled="!canRunExport || report.exporting"
                :loading="report.copying"
                @click="report.copyImage"
              >
                <template #icon>
                  <Check v-if="report.copied" :size="14" />
                  <Copy v-else :size="14" />
                </template>
                {{ report.copied ? '已复制' : '复制图片' }}
              </n-button>
              <n-button
                size="small"
                type="primary"
                :disabled="!canRunExport"
                :loading="report.exporting"
                @click="report.exportPng"
              >
                <template #icon><Download :size="14" /></template>
                {{ exportButtonText }}
              </n-button>
            </div>
          </footer>
        </aside>
      </div>
    </section>
  </n-modal>
</template>

<style scoped lang="scss">
// =============== 工作室切角外壳 ===============
// 说明：复用工作台统一的右上/左下 12px 切角语言与双层细边，保持无重影的精密工程感。
.report-studio {
  --chamfer: 12px;
  position: relative;
  display: flex;
  width: min(1320px, 94vw);
  height: min(860px, 90vh);
  min-height: 520px;
  flex-direction: column;
  overflow: hidden;
  isolation: isolate;
  color: var(--ds-text-primary);
  font-family: var(--ds-font-ui);
}
.report-studio::before {
  content: '';
  position: absolute;
  inset: 0;
  z-index: -2;
  background: var(--ds-border-default);
  clip-path: polygon(0 0, calc(100% - var(--chamfer)) 0, 100% var(--chamfer), 100% 100%, var(--chamfer) 100%, 0 calc(100% - var(--chamfer)));
}
.report-studio::after {
  content: '';
  position: absolute;
  inset: 1px;
  z-index: -1;
  background: var(--ds-bg-panel-elevated);
  clip-path: polygon(0 0, calc(100% - var(--chamfer)) 0, 100% var(--chamfer), 100% 100%, var(--chamfer) 100%, 0 calc(100% - var(--chamfer)));
}

// =============== 顶栏 ===============
.studio-head {
  display: flex;
  height: 46px;
  flex: 0 0 auto;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  border-bottom: 1px solid var(--ds-border-subtle);
  padding: 0 16px 0 18px;
  background: var(--ds-bg-panel-elevated);
}
.studio-identity {
  display: flex;
  min-width: 0;
  flex: 1;
  align-items: center;
  gap: 9px;
}
.studio-emblem {
  display: inline-flex;
  width: 24px;
  height: 24px;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  background: var(--ds-bg-panel);
  color: var(--ds-brand);
}
.studio-head h2 {
  margin: 0;
  flex: 0 0 auto;
  color: var(--ds-text-primary);
  font-size: 14.5px;
  font-weight: 700;
  line-height: 1.2;
}
.head-sep {
  width: 1px;
  height: 14px;
  flex: 0 0 auto;
  background: var(--ds-border-default);
}
.studio-doc-name {
  min-width: 0;
  overflow: hidden;
  color: var(--ds-text-secondary);
  font-size: 12.5px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.studio-badge {
  display: inline-flex;
  height: 20px;
  flex: 0 0 auto;
  align-items: center;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  padding: 0 7px;
  font-size: 11px;
  white-space: nowrap;
}
.studio-badge.is-neutral {
  background: var(--ds-hover-bg);
  color: var(--ds-text-secondary);
}
.studio-badge.is-live {
  border-color: color-mix(in srgb, var(--ds-brand) 38%, transparent);
  background: var(--ds-active-bg);
  color: var(--ds-brand);
}
.studio-badge.is-warn {
  border-color: var(--ds-warning-border);
  background: var(--ds-warning-bg);
  color: var(--ds-warning);
}
.studio-head-actions {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 8px;
}
.studio-close {
  display: inline-flex;
  width: 28px;
  height: 28px;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  border: 1px solid transparent;
  border-radius: 2px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  transition: background-color 140ms, border-color 140ms, color 140ms;
}
.studio-close:hover {
  border-color: var(--ds-border-subtle);
  background: var(--ds-hover-bg);
  color: var(--ds-text-primary);
}

// =============== 主体双栏 ===============
.studio-body {
  display: grid;
  min-height: 0;
  flex: 1;
  grid-template-columns: minmax(0, 1fr) 326px;
}

// =============== 左侧交互式图纸舞台 ===============
.studio-stage {
  position: relative;
  display: flex;
  min-width: 0;
  min-height: 0;
  flex-direction: column;
  background: var(--ds-bg-shell);
}
.stage-progress {
  position: absolute;
  top: 0;
  right: 0;
  left: 0;
  z-index: 6;
  height: 2px;
  overflow: hidden;
  background: var(--ds-border-subtle);
  pointer-events: none;
}
.stage-progress::after {
  content: '';
  position: absolute;
  inset: 0;
  background: var(--ds-brand);
  transform-origin: left;
  animation: studio-scan 1.3s linear infinite;
}
.stage-progress.is-determinate::after {
  animation: none;
  transform: scaleX(var(--progress, 0.04));
  transition: transform 140ms ease;
}
.stage-banner {
  position: relative;
  z-index: 5;
  display: flex;
  align-items: center;
  gap: 8px;
  border-bottom: 1px solid var(--ds-border-subtle);
  padding: 6px 14px;
  font-size: 12px;
  line-height: 1.4;
}
.stage-banner svg { flex: 0 0 auto; }
.stage-banner span { min-width: 0; flex: 1; }
.stage-banner.is-warn {
  border-bottom-color: var(--ds-warning-border);
  background: var(--ds-warning-bg);
  color: var(--ds-warning);
}
.stage-banner.is-error {
  border-bottom-color: var(--ds-error-border);
  background: var(--ds-error-bg);
  color: var(--ds-error);
}
.banner-action {
  display: inline-flex;
  height: 22px;
  flex: 0 0 auto;
  align-items: center;
  gap: 4px;
  border: 1px solid currentColor;
  border-radius: 2px;
  padding: 0 8px;
  background: var(--ds-bg-panel-elevated);
  color: inherit;
  font-size: 11px;
  cursor: pointer;
  transition: opacity 140ms;
}
.banner-action:hover { opacity: 0.85; }

.stage-viewport {
  position: relative;
  min-height: 0;
  flex: 1;
  overflow: hidden;
  user-select: none;
  touch-action: none;
  // 工程制图台精密坐标微格底纹：配合实际蓝图图纸构成制图桌面语境
  background-color: var(--ds-bg-shell);
  background-image:
    linear-gradient(to right, var(--ds-border-subtle) 1px, transparent 1px),
    linear-gradient(to bottom, var(--ds-border-subtle) 1px, transparent 1px);
  background-size: 32px 32px;
  background-position: center center;
}
.stage-viewport.is-pannable { cursor: grab; }
.stage-viewport.is-dragging { cursor: grabbing; }

// 四角制图板对准刻标
.stage-tick {
  position: absolute;
  z-index: 2;
  width: 10px;
  height: 10px;
  pointer-events: none;
  opacity: 0.65;
}
.stage-tick.is-tl { top: 12px; left: 12px; border-top: 1px solid var(--ds-border-default); border-left: 1px solid var(--ds-border-default); }
.stage-tick.is-tr { top: 12px; right: 12px; border-top: 1px solid var(--ds-border-default); border-right: 1px solid var(--ds-border-default); }
.stage-tick.is-bl { bottom: 12px; left: 12px; border-bottom: 1px solid var(--ds-border-default); border-left: 1px solid var(--ds-border-default); }
.stage-tick.is-br { right: 12px; bottom: 12px; border-right: 1px solid var(--ds-border-default); border-bottom: 1px solid var(--ds-border-default); }

.sheet-plate {
  position: absolute;
  top: 50%;
  left: 50%;
  transform-origin: center center;
  border-radius: 2px;
  will-change: transform;
  transition: opacity 160ms ease;
}
.sheet-plate.is-sheet-light {
  border: 1px solid rgb(0 0 0 / 0.16);
  box-shadow: 0 16px 40px -14px rgb(0 0 0 / 0.24);
}
.sheet-plate.is-sheet-dark {
  border: 1px solid rgb(140 170 230 / 0.26);
  box-shadow: 0 20px 48px -16px rgb(0 0 0 / 0.56);
}
.sheet-plate.is-updating { opacity: 0.76; }
.sheet-canvas-host {
  width: 100%;
  height: 100%;
}
.sheet-canvas-host :deep(canvas) {
  display: block;
  width: 100%;
  height: 100%;
}

.stage-empty {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 24px;
  color: var(--ds-text-muted);
  font-size: 13px;
  text-align: center;
}
.stage-empty p { margin: 0; max-width: 380px; line-height: 1.6; }
.empty-ico { opacity: 0.5; }

.stage-busy-chip {
  position: absolute;
  top: 12px;
  left: 50%;
  z-index: 4;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  padding: 3px 10px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-secondary);
  font-size: 11.5px;
  transform: translateX(-50%);
  pointer-events: none;
}

// =============== 舞台底栏：工程遥测 + 缩放操控 ===============
.stage-foot {
  display: flex;
  height: 38px;
  flex: 0 0 auto;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  border-top: 1px solid var(--ds-border-subtle);
  padding: 0 14px;
  background: var(--ds-bg-panel);
}
.stage-telemetry {
  display: flex;
  min-width: 0;
  flex: 1;
  align-items: center;
  gap: 10px;
  overflow: hidden;
  color: var(--ds-text-secondary);
  font-size: 11.5px;
  white-space: nowrap;
  cursor: help;
}
.stage-telemetry.is-muted {
  color: var(--ds-text-muted);
  cursor: default;
}
.tele-item {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: baseline;
  gap: 3px;
}
.tele-item strong {
  color: var(--ds-text-primary);
  font-weight: 600;
}
.tele-item.is-strong {
  color: var(--ds-text-primary);
  font-weight: 600;
}
.tele-item.is-power strong {
  color: var(--ds-warning);
}
.tele-native-badge {
  display: inline-flex;
  height: 18px;
  flex: 0 0 auto;
  align-items: center;
  border: 1px solid color-mix(in srgb, var(--ds-brand) 42%, transparent);
  border-radius: 2px;
  padding: 0 5px;
  background: var(--ds-active-bg);
  color: var(--ds-brand);
  font-size: 10.5px;
  font-weight: 600;
  line-height: 1;
}
.tele-sep {
  width: 1px;
  height: 12px;
  flex: 0 0 auto;
  background: var(--ds-border-default);
}

.zoom-dock {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  background: var(--ds-bg-panel-elevated);
}
.zoom-btn,
.zoom-icon-btn {
  display: inline-flex;
  height: 24px;
  align-items: center;
  justify-content: center;
  border: 0;
  background: transparent;
  color: var(--ds-text-secondary);
  font-size: 11.5px;
  cursor: pointer;
  transition: background-color 140ms, color 140ms;
}
.zoom-btn { padding: 0 8px; }
.zoom-icon-btn { width: 24px; padding: 0; }
.zoom-btn:hover:not(:disabled),
.zoom-icon-btn:hover:not(:disabled) {
  background: var(--ds-hover-bg);
  color: var(--ds-text-primary);
}
.zoom-btn.is-active {
  background: var(--ds-active-bg);
  color: var(--ds-text-primary);
  font-weight: 600;
}
.zoom-btn:disabled,
.zoom-icon-btn:disabled {
  opacity: 0.36;
  cursor: default;
}
.zoom-sep {
  width: 1px;
  height: 14px;
  background: var(--ds-border-subtle);
}
.zoom-readout {
  display: inline-flex;
  width: 44px;
  justify-content: center;
  color: var(--ds-text-primary);
  font-size: 11.5px;
  font-weight: 600;
}

// =============== 右侧制图参数控制轨 ===============
.studio-rail {
  display: flex;
  min-height: 0;
  flex-direction: column;
  border-left: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);
}
.rail-scroll {
  min-height: 0;
  flex: 1;
  overflow-y: auto;
}
.rail-section {
  border-bottom: 1px solid var(--ds-border-subtle);
  padding: 13px 16px;
}
.rail-section:last-child { border-bottom: 0; }

.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 9px;
}
.section-title {
  color: var(--ds-text-primary);
  font-size: 12px;
  font-weight: 700;
  line-height: 1.3;
}
.section-hint {
  color: var(--ds-text-muted);
  font-size: 11px;
}

// 日夜滑动分段开关
.theme-seg {
  position: relative;
  display: grid;
  height: 30px;
  grid-template-columns: 1fr 1fr;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  background: var(--ds-bg-shell);
}
.seg-thumb {
  position: absolute;
  top: 2px;
  bottom: 2px;
  left: 2px;
  width: calc(50% - 2px);
  border: 1px solid color-mix(in srgb, var(--ds-brand) 48%, var(--ds-border-default));
  border-radius: 2px;
  background: var(--ds-bg-panel-elevated);
  transition: transform 200ms cubic-bezier(0.22, 1, 0.36, 1);
}
.theme-seg.is-dark .seg-thumb { transform: translateX(100%); }
.seg-opt {
  position: relative;
  z-index: 1;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  border: 0;
  padding: 0 6px;
  background: transparent;
  color: var(--ds-text-muted);
  font-size: 12px;
  cursor: pointer;
  transition: color 140ms;
}
.seg-opt:hover { color: var(--ds-text-primary); }
.seg-opt.is-on { color: var(--ds-text-primary); font-weight: 600; }

// 右侧工程面板开关行
.switch-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: 10px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  padding: 7px 10px;
  background: var(--ds-bg-panel);
  cursor: pointer;
  transition: border-color 140ms;
}
.switch-row:hover { border-color: var(--ds-border-default); }
.switch-copy {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 2px;
}
.switch-title {
  color: var(--ds-text-primary);
  font-size: 12px;
  font-weight: 600;
  line-height: 1.3;
}
.switch-desc {
  color: var(--ds-text-muted);
  font-size: 10.5px;
  line-height: 1.3;
}

// 画幅预设与宽高输入
.width-presets {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px;
  margin-bottom: 9px;
}
.preset-tile {
  display: flex;
  height: 38px;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 1px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  background: var(--ds-bg-panel);
  color: var(--ds-text-secondary);
  cursor: pointer;
  transition: border-color 140ms, background-color 140ms, color 140ms;
}
.preset-tile:hover:not(:disabled) {
  border-color: var(--ds-border-default);
  color: var(--ds-text-primary);
}
.preset-tile:disabled {
  opacity: 0.55;
  cursor: default;
}
.preset-tile.is-active {
  border-color: var(--ds-border-strong);
  background: var(--ds-active-bg);
  color: var(--ds-text-primary);
}
.tile-name { font-size: 11.5px; font-weight: 600; line-height: 1.2; }
.tile-val { color: var(--ds-text-muted); font-size: 10.5px; line-height: 1.2; }
.preset-tile.is-active .tile-val { color: var(--ds-brand); }

.native-spec-box {
  display: flex;
  flex-direction: column;
  gap: 4px;
  border: 1px solid color-mix(in srgb, var(--ds-brand) 36%, var(--ds-border-subtle));
  border-radius: 2px;
  padding: 7px 9px;
  background: var(--ds-bg-panel);
}
.native-spec-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}
.native-spec-dim {
  color: var(--ds-brand);
  font-size: 11.5px;
  font-weight: 600;
  line-height: 1.2;
}
.native-spec-note {
  display: flex;
  flex-wrap: wrap;
  gap: 0 4px;
  margin: 0;
  color: var(--ds-text-muted);
  font-size: 10.5px;
  line-height: 1.45;
}
.native-spec-preview-tag {
  white-space: nowrap;
}

.dim-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
}
.dim-field {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 4px;
}
.field-label {
  color: var(--ds-text-secondary);
  font-size: 11px;
  font-weight: 500;
  line-height: 1.2;
}
.dim-input-wrap {
  position: relative;
  display: flex;
  align-items: center;
}
.dim-input {
  width: 100%;
  min-width: 0;
  height: 28px;
  box-sizing: border-box;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  padding: 0 28px 0 8px;
  background: var(--ds-bg-panel);
  color: var(--ds-text-primary);
  font-size: 12px;
  transition: border-color 140ms;
}
.dim-input::placeholder { color: var(--ds-text-muted); }
.dim-input:hover { border-color: var(--ds-border-strong); }
.dim-input:focus {
  outline: none;
  border-color: var(--ds-brand);
}
.dim-unit {
  position: absolute;
  right: 8px;
  color: var(--ds-text-muted);
  font-size: 10.5px;
  pointer-events: none;
}

// 图层快捷预设与开关矩阵
.preset-pills {
  display: inline-flex;
  gap: 3px;
}
.mini-pill {
  height: 20px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  padding: 0 7px;
  background: transparent;
  color: var(--ds-text-muted);
  font-size: 10.5px;
  cursor: pointer;
  transition: border-color 140ms, background-color 140ms, color 140ms;
}
.mini-pill:hover {
  border-color: var(--ds-border-default);
  color: var(--ds-text-primary);
}
.mini-pill.is-active {
  border-color: var(--ds-border-strong);
  background: var(--ds-active-bg);
  color: var(--ds-text-primary);
  font-weight: 600;
}

.layer-matrix {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 5px;
}
.layer-chip {
  display: inline-flex;
  height: 27px;
  min-width: 0;
  align-items: center;
  gap: 6px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  padding: 0 7px;
  background: transparent;
  color: var(--ds-text-muted);
  font-size: 11px;
  text-align: left;
  cursor: pointer;
  transition: border-color 140ms, background-color 140ms, color 140ms;
}
.layer-chip:hover {
  border-color: var(--ds-border-default);
  color: var(--ds-text-primary);
}
.layer-chip.is-on {
  border-color: var(--ds-border-default);
  background: var(--ds-bg-panel);
  color: var(--ds-text-primary);
  font-weight: 500;
}
.layer-dot {
  width: 6px;
  height: 6px;
  flex: 0 0 auto;
  border-radius: 1px;
  background: var(--ds-border-default);
  transition: background-color 140ms, opacity 140ms;
}
.layer-chip.is-on .layer-dot {
  background: var(--dot);
}
.layer-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

// 标注与口径表单
.form-stack {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.form-field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.occ-seg {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 5px;
}
.occ-btn {
  height: 28px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  background: transparent;
  color: var(--ds-text-muted);
  font-size: 11.5px;
  cursor: pointer;
  transition: border-color 140ms, background-color 140ms, color 140ms;
}
.occ-btn:hover {
  border-color: var(--ds-border-default);
  color: var(--ds-text-primary);
}
.occ-btn.is-on {
  border-color: var(--ds-border-strong);
  background: var(--ds-active-bg);
  color: var(--ds-text-primary);
  font-weight: 600;
}

// =============== 底部固定导出操作栏 ===============
.rail-foot {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  border-top: 1px solid var(--ds-border-subtle);
  padding: 11px 14px;
  background: var(--ds-bg-panel);
}
.foot-primary-group {
  display: flex;
  align-items: center;
  gap: 6px;
}

// 下拉项内联图标与速率（Naive Select 浮层挂载于 body，同时在 :global 补充样式确保对齐）
:global(.highlight-opt) {
  display: inline-flex;
  width: 100%;
  min-width: 0;
  align-items: center;
  gap: 6px;
}
:global(.highlight-opt-name) {
  min-width: 0;
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
:global(.highlight-opt-rate) {
  flex: 0 0 auto;
  margin-left: 8px;
  color: var(--ds-text-muted);
  font-size: 11px;
}

@keyframes studio-scan {
  from { transform: translateX(-35%) scaleX(0.35); }
  to { transform: translateX(100%) scaleX(0.35); }
}

// 窄屏自适配：舞台置顶、参数轨下置，不产生横向溢出
@media (max-width: 960px) {
  .report-studio {
    width: 96vw;
    height: 92vh;
  }
  .studio-body {
    grid-template-columns: minmax(0, 1fr);
    grid-template-rows: minmax(260px, 1.15fr) minmax(240px, 1fr);
  }
  .studio-rail {
    border-top: 1px solid var(--ds-border-subtle);
    border-left: 0;
  }
  .layer-matrix {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (prefers-reduced-motion: reduce) {
  .stage-progress::after { animation: none; transform: scaleX(1); opacity: 0.65; }
  .seg-thumb,
  .sheet-plate { transition: none; }
}
</style>
