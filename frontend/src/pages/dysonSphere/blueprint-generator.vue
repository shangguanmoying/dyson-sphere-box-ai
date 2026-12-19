<script setup lang="ts">
import {computed, onBeforeUnmount, onDeactivated, reactive, ref, watch} from 'vue'
import {Calculator, Copy, Download, FileImage, FileInput, FolderOpen, Layers, Pause, Play, RotateCcw, Save, Share2, Sparkles} from '@lucide/vue'
import BlueprintViewerPanel from '../../components/dysonSphere/blueprint/viewer-panel.vue'
import OrbitalLoader from '../../components/common/orbital-loader.vue'
import AlgorithmHeatmap from '../../components/dysonSphere/factory/algorithm-heatmap.vue'
import GenerationError from '../../components/dysonSphere/factory/generation-error.vue'
import FlowCanvas from '../../components/dysonSphere/factory/flow-canvas.vue'
import InspectorPanel from '../../components/dysonSphere/factory/inspector-panel.vue'
import PlanCodeModal from '../../components/dysonSphere/factory/plan-code-modal.vue'
import AiPlannerPanel from '../../components/dysonSphere/factory/ai-planner-panel.vue'
import {useQuantWorkspace, type FactoryPreviewApi, type PreviewState} from '../../composables/dysonSphere/useQuantWorkspace'
import {useBlueprintPreviewFeed} from '../../composables/dysonSphere/useBlueprintPreviewFeed'
import {useBlueprintPreviewTabs} from '../../composables/dysonSphere/useBlueprintPreviewTabs'
import {generationDebugOptions} from '../../composables/dysonSphere/useGenerationTimeline'
import {isWorkspacePlanCode} from '../services/dysonSphere/factory'
import {defineResilientAsyncComponent} from '../../utils/async-component'

import LazyPanel from '../../components/dysonSphere/factory/lazy-panel.vue'

const loadAlgorithmStage = () => import('../../components/dysonSphere/factory/algorithm-stage.vue')
const loadAnalysisStage = () => import('../../components/dysonSphere/factory/analysis/analysis-stage.vue')
const EventTimeline = defineResilientAsyncComponent(() => import('../../components/dysonSphere/factory/event-timeline.vue'))
const BlueprintReportModal = defineResilientAsyncComponent(() => import('../../components/dysonSphere/factory/blueprint-report-modal.vue'))

// 说明：BlueprintViewerPanel defineExpose 暴露的完整方法签名；页面只需要 resetCamera 和预览四动作，其余为类型完整性。
interface ViewerPanelExpose {
  resetCamera(): void
  selectBuildings(indices: number[]): void
  focusBuilding(index: number | null): void
  captureImage(): string | null
  setRenderSettings(showRealModels: boolean, maxInstancesPerModel: number): void
  beginPreview(): void
  applyPreviewDelta(event: unknown): boolean
  commitPreview(blueprint: string): unknown
  beginPreviewReplay(): void
  finishPreviewClear(): boolean
  discardPreview(): void
  isReady(): boolean
  finishPreviewReplay(): void
  getPreviewing(): boolean
  getPreviewStats(): unknown | null
}

definePage({meta: {layout: 'main', title: '量化与蓝图', keepAlive: true, pageTransition: 'fade'}})
const w = reactive(useQuantWorkspace())
const fileInput = ref<HTMLInputElement | null>(null)
const viewer = ref<ViewerPanelExpose | null>(null)
// 空白星球首次就绪时，工作区仍等待真实生成结果。
const onPreviewerReady = (value: {buildingCount: number; blank?: boolean}): void => {
  if (!value.blank) w.onPreviewReady(value)
}
// =============== 预览标签页 ===============
// 说明：下层卡片在「蓝图预览」「平面预览」「量化分析」间切换；切走时预览只隐藏不卸载，避免重建 WebGL 视图。
// 平面预览与量化分析在首次切换时挂载，之后同样只隐藏：渲染循环随容器不可见自动暂停，分析页保留子标签与筛选状态。
const {tab: previewTab, previewTabs, algorithmMounted, analysisMounted, selectTab} = useBlueprintPreviewTabs()
const viewerMounted = ref(false)
// 联动蓝图或蓝图回放，且有结果或即将生成时才首次准备立体预览；纯求解模式下不占用 WebGL 资源。
const showBlueprintRegion = computed(() => w.blueprintEnabled || w.replay)
watch([
  () => w.showPreview && showBlueprintRegion.value,
  () => w.active && previewTab.value === 'preview' && Boolean(w.code || w.plan),
], ([enabled, requested], _, onCleanup) => {
  if (!w.showPreview) viewerMounted.value = false
  if (!enabled || !requested || viewerMounted.value) return

  let frame = window.requestAnimationFrame(() => {
    frame = window.requestAnimationFrame(() => { viewerMounted.value = true })
  })
  onCleanup(() => window.cancelAnimationFrame(frame))
}, {immediate: true})
const previewAvailable = (): boolean => w.active && showBlueprintRegion.value && w.showPreview && previewTab.value === 'preview'
const previewFeed = useBlueprintPreviewFeed(w, () => viewer.value, previewAvailable)

// =============== 预览协调 ===============
// 说明：把 Viewer 暴露的 beginPreview/applyPreviewDelta/commitPreview/discardPreview 注册给 workspace，
// workspace 在生成时自动编排四步生命周期（begin → 提交生成 → 边收边 apply → commit / discard）。
// 边界：viewer 未挂载时 workspace 自动走旧的静态预览链路，不阻塞生成。
watch(viewer, (panel) => {
  if (panel) {
    const api: FactoryPreviewApi = {
      beginPreview: () => panel.beginPreview(),
      applyPreviewDelta: (event) => panel.applyPreviewDelta(event),
      commitPreview: (blueprint) => panel.commitPreview(blueprint),
      discardPreview: () => {
        try { panel.discardPreview() } finally { previewFeed.finishTask() }
      },
      isReady: () => {
        previewFeed.finishTask()
        return previewAvailable() && panel.isReady()
      },
    }
    w.registerPreviewApi(api)
  } else {
    w.registerPreviewApi(undefined)
  }
}, {immediate: true})
const previewLabels: Record<PreviewState, string> = {idle: '等待生成', loading: '正在加载预览模型', ready: '实时预览', stale: '等待刷新', error: '预览不可用', empty: '没有建筑'}
// 预览失效期间共享空选择数组，避免分栏或其它界面更新触发预览重复选中。
const previewSelectedBuildings = computed(() => w.previewStale ? [] : w.selectedBuildings)
const previewStatus = computed(() => {
  if (w.generating) return {state: 'loading', text: w.generationProgress || '正在准备生成'}
  if (w.error?.source === 'generation') return {state: 'error', text: '蓝图生成失败'}
  if (w.previewStale) return {state: 'stale', text: w.generationFailed ? '显示上次成功结果' : '等待刷新'}
  if (w.code && !w.showPreview) return {state: 'idle', text: '预览已折叠'}
  return {state: w.previewState, text: previewLabels[w.previewState]}
})
const onFile = async (event: Event): Promise<void> => {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (file) await w.importFile(file)
  input.value = ''
}
const importIsPlanCode = computed(() => isWorkspacePlanCode(w.importText))
const submitImportText = (): void => {
  if (importIsPlanCode.value) void w.importPlanCode(w.importText, 'import-modal')
  else void w.loadCode(w.importText, '导入的蓝图')
}

// =============== 选中节点 ===============
// 说明：画布与格式面板共享选中节点 ID；面板读取同一份图数据，保证数值与画布一致。
const selectedNode = ref<string | null>(null)
const flowCanvas = ref<InstanceType<typeof FlowCanvas> | null>(null)
const cascadeOpen = ref(false)
const cascadeActive = computed(() => w.oilCycle.active || w.deliverItemIds.length > 0)
const selectedData = computed(() => flowCanvas.value?.selectedData ?? null)

// =============== 蓝图工程报告弹窗 ===============
// 说明：点击顶栏「导出报告」时按需挂载导出台，接入 blueprint-charts 预览并导出高清 PNG 工程图纸。
const reportVisible = ref(false)
const reportMounted = ref(false)
const openReportModal = (): void => {
  if (!w.code) return
  reportMounted.value = true
  reportVisible.value = true
}

// =============== AI 规划常驻面板（右侧竖栏，默认展开，工具栏按钮可切换显隐）===============
const aiPanelVisible = ref(true)

// =============== 上下分栏 ===============
// 说明：拖动分隔条调整网格与预览高度，比例限制在 30%–80%；双击分隔条恢复默认。
const split = ref(58)
const host = ref<HTMLElement | null>(null)
let stopResize: (() => void) | undefined
const startResize = (event: PointerEvent): void => {
  if (event.button !== 0 || stopResize) return
  const target = event.currentTarget as HTMLElement
  const pointerId = event.pointerId
  target.setPointerCapture(pointerId)
  const move = (next: PointerEvent): void => {
    if (next.pointerId !== pointerId) return
    const rect = host.value?.getBoundingClientRect()
    if (rect?.height) split.value = Math.min(80, Math.max(30, (next.clientY - rect.top) / rect.height * 100))
  }
  const finish = (next: PointerEvent): void => {
    if (next.pointerId === pointerId) stopResize?.()
  }
  stopResize = () => {
    stopResize = undefined
    target.removeEventListener('pointermove', move)
    target.removeEventListener('pointerup', finish)
    target.removeEventListener('pointercancel', finish)
    target.removeEventListener('lostpointercapture', finish)
    if (target.hasPointerCapture(pointerId)) target.releasePointerCapture(pointerId)
  }
  target.addEventListener('pointermove', move)
  target.addEventListener('pointerup', finish)
  target.addEventListener('pointercancel', finish)
  target.addEventListener('lostpointercapture', finish)
}
onBeforeUnmount(() => stopResize?.())
onDeactivated(() => stopResize?.())
const resizeByKey = (event: KeyboardEvent): void => {
  if (event.key === 'ArrowUp') split.value = Math.max(30, split.value - 4)
  if (event.key === 'ArrowDown') split.value = Math.min(80, split.value + 4)
}
</script>

<template>
  <!-- ~ 量化与蓝图工作台 -->
  <!-- * 说明：上层为 draw.io 式网格节点图（物品库 · 画布 · 格式面板），下层为实时蓝图预览 -->
  <!-- * 交互：节点或面板中改参数 => 自动量化 => 自动生成并刷新预览；可暂停实时模式改为手动生成 -->
  <!-- * 依赖：useQuantWorkspace 统一编排 Go 量化、生成、导入与导出；预览复用唯一的 BlueprintViewerPanel -->
  <!-- * 边界：生成串行执行，过程中的修改只保留最新一次；预览超过 10000 建筑时折叠，不影响导出 -->
  <section ref="host" class="quant-workbench" :class="{'is-debug': generationDebugOptions.debugMode && showBlueprintRegion, 'is-solver-only': !showBlueprintRegion, 'ai-hidden': !aiPanelVisible}" :style="{'--split-ratio': split / 100}">
    <header class="bench-bar">
      <div class="bench-title">
        <h1>量化与蓝图</h1>
        <!-- 工作模式切换：沿用下层预览栏的下划线页签语言，在纯量化求解与蓝图联动间无损切换 -->
        <div v-if="!w.replay" class="bench-mode-tabs" role="tablist" aria-label="工作模式">
          <n-tooltip>
            <template #trigger>
              <button type="button" role="tab" class="bench-mode-tab" :class="{'is-active': !w.blueprintEnabled}" :aria-selected="!w.blueprintEnabled" @click="w.blueprintEnabled = false">
                纯求解
              </button>
            </template>
            仅运行量化求解，不触发蓝图生成，画布占满整个工作区
          </n-tooltip>
          <n-tooltip>
            <template #trigger>
              <button type="button" role="tab" class="bench-mode-tab" :class="{'is-active': w.blueprintEnabled}" :aria-selected="w.blueprintEnabled" @click="w.blueprintEnabled = true">
                联动蓝图
              </button>
            </template>
            量化与蓝图生成自动联动，展开下层立体/平面预览与分析
          </n-tooltip>
        </div>
      </div>
      <div class="bench-actions">
        <n-tooltip><template #trigger><n-button size="small" :type="w.autoRun ? 'primary' : 'default'" secondary :aria-label="w.autoRun ? '实时' : '已暂停'" @click="w.autoRun = !w.autoRun"><template #icon><Pause v-if="w.autoRun" :size="14" /><Play v-else :size="14" /></template>{{ w.autoRun ? '实时' : '已暂停' }}</n-button></template>{{ w.autoRun ? (showBlueprintRegion ? '修改参数后自动计算并生成预览，点击暂停' : '修改参数后自动实时量化计算，点击暂停') : '已暂停自动计算，点击恢复实时模式' }}</n-tooltip>
        <n-tooltip v-if="!w.autoRun"><template #trigger><span class="bar-action-trigger"><n-button size="small" aria-label="计算" :loading="w.solving" :disabled="w.loadingDataset || !w.detail || w.generating || w.importing" @click="w.calculate"><template #icon><Calculator :size="14" /></template>计算</n-button></span></template>按当前参数执行一次量化计算</n-tooltip>
        <span class="bar-divider" />
        <n-button
          v-if="!w.replay && (w.supportsOilCycle || w.deliverItemIds.length || w.activeDeliverableItems.length)"
          size="small"
          :type="cascadeActive ? 'primary' : 'default'"
          :secondary="cascadeActive || cascadeOpen"
          :quaternary="!cascadeActive && !cascadeOpen"
          aria-label="油氢多级"
          :aria-expanded="cascadeOpen"
          :title="cascadeOpen ? '收起油氢与多级出口控制舱' : '展开油氢双出口闭环与多级优先出口控制舱'"
          @click="cascadeOpen = !cascadeOpen"
        ><template #icon><Layers :size="14" /></template>油氢多级</n-button>
        <n-button size="small" quaternary :type="aiPanelVisible ? 'primary' : 'default'" :secondary="aiPanelVisible" aria-label="AI 规划" :title="'AI 规划面板：点击展开 / 收起右侧常驻栏'" @click="aiPanelVisible = !aiPanelVisible"><template #icon><Sparkles :size="14" /></template>AI 规划</n-button>
        <n-button size="small" quaternary aria-label="导入反算" :title="'导入蓝图反算或方案编码'" @click="w.importVisible = true"><template #icon><FileInput :size="14" /></template>导入反算</n-button>
        <n-button size="small" quaternary aria-label="蓝图库" :title="'蓝图库'" @click="w.openLibrary"><template #icon><FolderOpen :size="14" /></template>蓝图库</n-button>
        <n-button size="small" quaternary aria-label="导出方案" :title="'导出或导入量化方案分享编码'" :disabled="!w.hasAnyDriver || w.replay || !w.detail || w.loadingDataset || w.solving" :loading="w.planCodeEncoding" @click="w.exportWorkspace"><template #icon><Share2 :size="14" /></template>导出方案</n-button>
        <n-button v-if="showBlueprintRegion || w.code" size="small" quaternary aria-label="导出报告" :title="w.code ? '预览并导出蓝图俯视图与工程分析 PNG 报告' : '等待蓝图生成或导入后即可导出工程报告'" :disabled="!w.code || w.loadingDataset" @click="openReportModal"><template #icon><FileImage :size="14" /></template>导出报告</n-button>
      </div>
    </header>
    <n-alert v-if="w.error" type="error" closable class="bench-alert" @close="w.error = null"><GenerationError :failure="w.error" /></n-alert>

    <!-- ~ 上层：量化求解工作区（节点流图 / 总线量化表 + 参数检查器） -->
    <div class="bench-graph">
      <FlowCanvas ref="flowCanvas" v-model:selected="selectedNode" v-model:cascade-open="cascadeOpen" :w="w" class="graph-canvas" />
      <InspectorPanel :w="w" :node="selectedData" @clear="selectedNode = null" />
    </div>

    <div v-show="showBlueprintRegion" class="bench-splitter" role="separator" aria-orientation="horizontal" aria-label="调整网格与预览高度" tabindex="0" :aria-valuenow="Math.round(split)" aria-valuemin="30" aria-valuemax="80" @pointerdown="startResize" @dblclick="split = 58" @keydown="resizeByKey"><span /></div>

    <!-- ~ 下层：实时蓝图预览（仅联动蓝图或蓝图回放时展开，切为纯求解时保留实例不销毁） -->
    <section v-show="showBlueprintRegion" class="bench-preview" aria-label="蓝图预览">
      <header class="preview-bar">
        <div class="preview-tabs" role="tablist" aria-label="预览视图">
          <button v-for="tab in previewTabs" :id="`preview-tab-${tab.key}`" :key="tab.key" type="button" role="tab" class="preview-tab" :class="{'is-active': previewTab === tab.key}" :aria-selected="previewTab === tab.key" :aria-controls="`preview-panel-${tab.key}`" @click="selectTab(tab.key)">{{ tab.label }}</button>
        </div>
        <span class="bar-divider" aria-hidden="true" />
        <!-- 算法活动热力图：仅在「平面预览」下显示，占满标签右侧到操作区之间的空间 -->
        <AlgorithmHeatmap v-if="previewTab === 'algorithm'" />
        <!-- 多目标归属只用于查看与聚焦，真实上下游路线由统一流图决定，不要求用户手工跨区分送。 -->
        <div v-if="previewTab === 'preview' && w.zones.length > 1 && !w.replay" class="preview-zones" role="group" aria-label="蓝图分区">
          <n-tooltip v-for="(zone, index) in w.zones" :key="zone.key"><template #trigger><button type="button" class="preview-zone" :class="{'is-active': w.activeZone === zone.key}" :style="{'--zone': zone.color}" :aria-pressed="w.activeZone === zone.key" @click="w.focusZone(zone.key)"><i />{{ zone.label }}</button></template>目标归属 {{ index + 1 }} · {{ zone.productionIndices.length }} 条产线{{ zone.key === 'shared' ? '，多个目标共享同一份上游产线' : '' }}</n-tooltip>
        </div>
        <!-- 蓝图名称：留空即按目标自动命名，输入后改为手动名称 -->
        <n-input v-if="previewTab === 'preview'" v-model:value="w.customName" size="tiny" class="name-input" :placeholder="w.autoName" maxlength="60" clearable aria-label="蓝图名称（留空自动命名）" :title="w.nameIsAuto ? `自动命名：${w.autoName}` : '手动名称，清空恢复自动命名'" />
        <div v-if="previewTab === 'preview'" class="preview-actions">
          <n-button v-if="!w.autoRun" size="tiny" type="primary" :loading="w.generating" :disabled="!w.plan || w.quantStale || w.solving || w.importing" @click="w.generate"><template #icon><Sparkles :size="13" /></template>生成</n-button>
          <n-tooltip><template #trigger><n-button size="tiny" quaternary :disabled="!w.code" aria-label="复制蓝图" @click="w.copy"><template #icon><Copy :size="14" /></template></n-button></template>复制蓝图编码</n-tooltip>
          <n-tooltip><template #trigger><n-button size="tiny" quaternary :disabled="!w.code" aria-label="导出文本" @click="w.download"><template #icon><Download :size="14" /></template></n-button></template>导出文本</n-tooltip>
          <n-tooltip><template #trigger><n-button size="tiny" quaternary :disabled="!w.code" :loading="w.saving" aria-label="存入蓝图库" @click="w.save"><template #icon><Save :size="14" /></template></n-button></template>存入蓝图库</n-tooltip>
          <n-tooltip><template #trigger><n-button size="tiny" quaternary :disabled="!w.code" aria-label="重置视角" @click="viewer?.resetCamera()"><template #icon><RotateCcw :size="14" /></template></n-button></template>重置视角</n-tooltip>
        </div>
        <div v-if="w.generating" class="preview-progress" role="progressbar" aria-label="蓝图生成进度" :aria-valuetext="w.generationProgress || '正在准备生成'" />
      </header>
      <div class="preview-body">
        <div id="preview-panel-preview" class="preview-stage" :class="{'is-hidden': previewTab !== 'preview'}" role="tabpanel" aria-labelledby="preview-tab-preview" :aria-hidden="previewTab !== 'preview'">
          <BlueprintViewerPanel v-if="viewerMounted" ref="viewer" :visible="showBlueprintRegion && previewTab === 'preview'" :code="w.code" :revision="w.previewRevision" interactive retain-on-deactivate :selected-buildings="previewSelectedBuildings" :focus-index="w.focusIndex" :focus-revision="w.focusRevision" @ready="onPreviewerReady" @select="w.onBuildingSelect" @error="w.onPreviewError" />
          <div v-if="!w.code || !w.showPreview" class="preview-empty">
            <OrbitalLoader v-if="!w.code && w.generating" size="lg" />
            <Sparkles v-else :size="22" />
            <p v-if="w.code && !w.showPreview">{{ w.previewNotice || '预览已折叠' }}</p>
            <p v-else-if="w.generating">{{ w.generationProgress || '正在准备生成' }}…</p>
            <p v-else>产线计算完成后会自动生成蓝图，并在这里实时预览。</p>
            <n-button v-if="w.code && !w.showPreview" size="tiny" @click="w.showPreview = true">仍然打开预览</n-button>
          </div>
          <div v-if="w.previewStale && w.code" class="preview-overlay">
            <OrbitalLoader v-if="!w.generationFailed && (w.generating || w.autoRun)" size="xs" inline :label="w.generating ? '正在生成，当前显示上次成功结果' : '参数已改变，正在刷新预览…'" />
            <template v-else>{{ w.generationFailed ? '最近一次生成未成功，当前显示上次成功结果' : '参数已改变，点击「生成」刷新预览' }}</template>
          </div>
        </div>
        <!-- 平面预览：首次切换到该标签时才创建场景，之后保持挂载以保留舞台与播放进度 -->
        <div v-if="algorithmMounted" v-show="previewTab === 'algorithm'" id="preview-panel-algorithm" class="preview-algorithm" role="tabpanel" aria-labelledby="preview-tab-algorithm">
          <LazyPanel label="平面预览" :load="loadAlgorithmStage" :w="w" :active="previewTab === 'algorithm'" />
        </div>
        <!-- 量化分析：首次切换时挂载，子标签切换四个基于全厂整体的图表页；之后保持挂载以保留子标签与口径选择 -->
        <div v-if="analysisMounted" v-show="previewTab === 'analysis'" id="preview-panel-analysis" class="preview-analysis" role="tabpanel" aria-labelledby="preview-tab-analysis">
          <LazyPanel label="量化分析" :load="loadAnalysisStage" :w="w" :active="previewTab === 'analysis'" />
        </div>
      </div>
    </section>

    <!-- ~ 最右侧：生成事件时间流（调试） -->
    <!-- * 说明：纵跨网格与预览两层，实时列出蓝图生成事件卡片，点击查看原始消息 -->
    <!-- * 边界：只旁路观察事件，不影响生成、预览与任务过滤；仅在检查面板开启调试模式时挂载，关闭后记录随之清空 -->
    <div v-if="generationDebugOptions.debugMode && showBlueprintRegion" class="bench-timeline"><EventTimeline :feed="previewFeed" :can-generate="Boolean(w.plan && !w.quantStale && !w.solving && !w.importing)" :generating="w.generating" @generate="w.generate" /></div>

    <n-modal v-model:show="w.importVisible" preset="card" title="导入蓝图反算 / 方案编码" class="import-modal" style="width: min(680px, 92vw)">
      <p class="muted">支持粘贴 <code>BLUEPRINT:</code> 蓝图串进行只读反算，或粘贴 <code>DSBPLAN:1:</code> 方案编码直接还原全部量化配置并重新求解。</p>
      <n-input v-model:value="w.importText" type="textarea" :rows="9" placeholder="粘贴 BLUEPRINT: 蓝图串，或 DSBPLAN:1: 量化方案编码" class="type-mono" />
      <p v-if="importIsPlanCode" class="import-detect">已识别为量化方案编码：导入后将直接还原目标、配方与布局配置并重新解析量化。</p>
      <div class="import-actions">
        <input ref="fileInput" type="file" accept=".txt,.dspbp" hidden @change="onFile" />
        <n-button @click="fileInput?.click()">选择文本文件</n-button>
        <n-button type="primary" :loading="w.importing" :disabled="!w.importText.trim()" @click="submitImportText">{{ importIsPlanCode ? '导入方案并解析量化' : '严格解析并预览' }}</n-button>
      </div>
      <n-alert v-if="w.error" type="error">{{ w.error.message }}</n-alert>
    </n-modal>

    <PlanCodeModal :w="w" />
    <BlueprintReportModal v-if="reportMounted" v-model:show="reportVisible" :w="w" />

    <!-- ~ 最右侧：AI 蓝图规划常驻竖栏（默认展开，工具栏按钮可收起） -->
    <aside v-show="aiPanelVisible" class="bench-ai" aria-label="AI 蓝图规划">
      <AiPlannerPanel :w="w" />
    </aside>
  </section>
</template>

<style scoped lang="scss">
// 命名区域：提示条按需出现时不会挤占其它行；网格与预览按分隔比例分配剩余高度。
// 右侧常驻 AI 栏（ai）与调试时间流（timeline）各占一列，顺序按调试模式有无切换。
.quant-workbench { display: grid; height: 100%; min-height: 600px; box-sizing: border-box; overflow: hidden; grid-template-areas: 'bar bar' 'alert alert' 'graph ai' 'split ai' 'preview ai'; grid-template-columns: minmax(0, 1fr) 300px; column-gap: 10px; grid-template-rows: auto auto minmax(240px, calc((100% - 120px) * var(--split-ratio))) 10px minmax(200px, 1fr); padding: 14px var(--ds-page-padding-x) 14px; color: var(--ds-text-primary); }
.bench-bar { position: relative; z-index: 2; grid-area: bar; }
.bench-alert { grid-area: alert; }
.bench-graph { grid-area: graph; }
.bench-splitter { grid-area: split; }
.bench-preview { grid-area: preview; }
.bench-timeline { grid-area: timeline; }
.bench-ai { grid-area: ai; min-height: 0; overflow-y: auto; overflow-x: hidden; }
// 调试模式：时间流占最右列，AI 栏退到中间列。
.quant-workbench.is-debug { grid-template-areas: 'bar bar bar' 'alert alert alert' 'graph ai timeline' 'split ai timeline' 'preview ai timeline'; grid-template-columns: minmax(0, 1fr) 300px auto; }
// AI 栏收起（ai-hidden）：单列布局，网格与预览占满宽度。
.quant-workbench.ai-hidden { grid-template-areas: 'bar' 'alert' 'graph' 'split' 'preview'; grid-template-columns: minmax(0, 1fr); column-gap: 0; }
.quant-workbench.ai-hidden.is-debug { grid-template-areas: 'bar' 'alert' 'graph timeline' 'split timeline' 'preview timeline'; grid-template-columns: minmax(0, 1fr) auto; }
// 纯求解器模式：隐藏下层蓝图预览与分隔条，上层量化画布/总线表独享剩余高度。
.quant-workbench.is-solver-only { grid-template-areas: 'bar' 'alert' 'graph ai'; grid-template-columns: minmax(0, 1fr) 300px; grid-template-rows: auto auto minmax(260px, 1fr); column-gap: 10px; }
.quant-workbench.is-solver-only.ai-hidden { grid-template-areas: 'bar' 'alert' 'graph'; grid-template-columns: minmax(0, 1fr); column-gap: 0; }
.bench-bar { display: flex; min-height: 28px; align-items: center; justify-content: space-between; gap: 16px; margin-bottom: 10px; }
.bench-title { display: flex; flex: 0 0 auto; align-items: center; gap: 14px; }
.bench-title h1 { margin: 0; font-size: 19px; font-weight: 700; line-height: 1.3; }
.bench-mode-tabs { display: inline-flex; height: 28px; align-items: stretch; gap: 2px; border-left: 1px solid var(--ds-border-default); padding-left: 10px; }
.bench-mode-tab { position: relative; display: inline-flex; align-items: center; padding: 0 8px; border: 0; background: transparent; color: var(--ds-text-muted); font-size: 12.5px; cursor: pointer; white-space: nowrap; transition: color 140ms; }
.bench-mode-tab::after { content: ''; position: absolute; right: 8px; bottom: 0; left: 8px; height: 2px; background: var(--ds-brand); transform: scaleX(0); transition: transform 150ms; }
.bench-mode-tab:hover { color: var(--ds-text-primary); }
.bench-mode-tab.is-active { color: var(--ds-text-primary); font-weight: 600; }
.bench-mode-tab.is-active::after { transform: scaleX(1); }
.bench-actions { display: flex; min-width: 0; flex-wrap: wrap; justify-content: flex-end; align-items: center; gap: 4px; }
.bar-action-trigger { display: inline-flex; }
.bar-divider { width: 1px; height: 18px; margin: 0 4px; background: var(--ds-border-default); }
.bench-alert { margin-bottom: 8px; }
// 两层面板共用切角外框，与图鉴等页面同一视觉语言。
.bench-graph, .bench-preview, .bench-timeline, .bench-ai { --chamfer: 12px; position: relative; display: flex; min-height: 0; overflow: hidden; isolation: isolate; }
.bench-graph::before, .bench-preview::before, .bench-timeline::before, .bench-ai::before { content: ''; position: absolute; inset: 0; z-index: -2; background: var(--ds-border-default); clip-path: polygon(0 0, calc(100% - var(--chamfer)) 0, 100% var(--chamfer), 100% 100%, var(--chamfer) 100%, 0 calc(100% - var(--chamfer))); }
.bench-graph::after, .bench-preview::after, .bench-timeline::after, .bench-ai::after { content: ''; position: absolute; inset: 1px; z-index: -1; background: var(--ds-bg-panel); clip-path: polygon(0 0, calc(100% - var(--chamfer)) 0, 100% var(--chamfer), 100% 100%, var(--chamfer) 100%, 0 calc(100% - var(--chamfer))); }
.bench-ai { flex-direction: column; overflow-y: auto; overflow-x: hidden; }
.graph-canvas { min-width: 0; flex: 1; }
.bench-splitter { display: flex; align-items: center; justify-content: center; cursor: row-resize; touch-action: none; }
.bench-splitter span { width: 48px; height: 3px; border-radius: 2px; background: var(--ds-border-default); transition: background-color 150ms, width 150ms; }
.bench-splitter:hover span, .bench-splitter:focus-visible span { width: 72px; background: var(--ds-brand); }
.bench-splitter:focus-visible { outline: none; }
.bench-preview { flex-direction: column; }
.preview-bar { position: relative; display: flex; min-height: 38px; min-width: 0; flex-shrink: 0; align-items: center; gap: 10px; white-space: nowrap; border-bottom: 1px solid var(--ds-border-subtle); padding: 0 16px 0 14px; }
.preview-progress { position: absolute; right: 0; bottom: -1px; left: 0; height: 2px; overflow: hidden; background: var(--ds-border-subtle); pointer-events: none; }
.preview-progress::after { content: ''; position: absolute; inset: 0; background: var(--ds-brand); transform-origin: left; animation: preview-progress-travel 1.4s linear infinite; }
.preview-zones { display: flex; min-width: 0; gap: 2px; overflow-x: auto; scrollbar-width: none; }
.preview-zone { --zone: var(--ds-brand); position: relative; display: inline-flex; height: 24px; flex: 0 0 auto; align-items: center; gap: 5px; border: 0; border-radius: 2px; padding: 0 8px; background: transparent; color: var(--ds-text-secondary); font-size: 12px; white-space: nowrap; cursor: pointer; }
.preview-zone i { width: 8px; height: 8px; border-radius: 1px; background: var(--zone); }
.preview-zone::after { content: ''; position: absolute; right: 8px; bottom: 0; left: 8px; height: 2px; background: var(--zone); transform: scaleX(0); transition: transform 150ms; }
.preview-zone:hover { background: var(--ds-hover-bg); color: var(--ds-text-primary); }
.preview-zone.is-active { color: var(--ds-text-primary); font-weight: 600; }
.preview-zone.is-active::after { transform: scaleX(1); }
.name-input { width: 180px; flex: 0 1 180px; min-width: 96px; margin-left: auto; --n-border-radius: 2px !important; --n-color: var(--ds-hover-bg) !important; }
.preview-actions { display: flex; flex: 0 0 auto; align-items: center; gap: 2px; }
.preview-tabs { display: flex; flex: 0 0 auto; align-self: stretch; gap: 2px; }
.preview-tab { position: relative; display: inline-flex; flex: 0 0 auto; align-items: center; border: 0; padding: 0 8px; background: transparent; color: var(--ds-text-secondary); font-size: 13px; white-space: nowrap; cursor: pointer; transition: color 150ms; }
.preview-tab::after { content: ''; position: absolute; right: 8px; bottom: -1px; left: 8px; height: 2px; background: var(--ds-brand); transform: scaleX(0); transition: transform 150ms; }
.preview-tab:hover { color: var(--ds-text-primary); }
.preview-tab:focus-visible { outline: 1px solid var(--ds-brand); outline-offset: -4px; }
.preview-tab.is-active { color: var(--ds-text-primary); font-weight: 600; }
.preview-tab.is-active::after { transform: scaleX(1); }
// 隐藏而非卸载：保留预览尺寸与 WebGL 上下文，切回时无需重建。
.preview-stage.is-hidden { visibility: hidden; pointer-events: none; }
.preview-algorithm, .preview-analysis { position: absolute; inset: 0; }
.preview-body { position: relative; display: flex; min-height: 0; flex: 1; }
.preview-stage { position: relative; min-width: 0; flex: 1; }
// 空态覆盖在已挂载的预览器之上：不遮挡空白蓝图渲染出的星球主体，仅给提示文字加底。
.preview-empty { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 8px; color: var(--ds-text-muted); font-size: 13px; pointer-events: none; }
.preview-empty p { margin: 0; padding: 4px 10px; border-radius: 2px; background: color-mix(in srgb, var(--ds-bg-panel) 82%, transparent); }
.preview-empty :deep(.n-button) { pointer-events: auto; }
// 预览器预加载期间占用网格区域，避免流程图抢先挂载导致初始化顺序倒置。
.preview-overlay { position: absolute; top: 10px; left: 50%; border: 1px solid var(--ds-border-default); border-radius: 2px; padding: 3px 10px; background: var(--ds-bg-panel-elevated); color: var(--ds-text-secondary); font-size: 12px; transform: translateX(-50%); pointer-events: none; }
.muted { color: var(--ds-text-muted); font-size: 12px; line-height: 1.6; }
.muted code { padding: 1px 4px; border-radius: 2px; background: var(--ds-hover-bg); color: var(--ds-text-secondary); font-family: var(--ds-font-mono); font-size: 11px; }
.import-detect { margin: 8px 0 0; color: var(--ds-success); font-size: 12px; }
.import-actions { display: flex; justify-content: space-between; margin: 16px 0; }
@keyframes preview-progress-travel { from { transform: translateX(-35%) scaleX(.35); } to { transform: translateX(100%) scaleX(.35); } }
@media (max-width: 1099px) { .bench-actions :deep(.n-button:has(.n-button__icon) .n-button__content) { display: none; } .bench-actions :deep(.n-button__icon) { margin: 0; } }
@media (prefers-reduced-motion: reduce) { .preview-progress::after { animation: none; transform: scaleX(1); opacity: .65; } .bench-splitter span { transition: none; } .preview-tab, .preview-tab::after { transition: none; } }
</style>
