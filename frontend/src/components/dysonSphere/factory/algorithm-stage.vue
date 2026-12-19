<script setup lang="ts">
import {computed, onActivated, onBeforeUnmount, onDeactivated, onMounted, reactive, ref, watch, watchEffect} from 'vue'
import {ChevronsRight, Crosshair, Eye, EyeOff, Pause, Play, RefreshCw, RotateCcw, RotateCw, Save, Sparkles} from '@lucide/vue'
import {createAlgorithmViz, type AlgorithmVizController, type AlgoVizBuilding, type AlgoVizIcon, type AlgoVizIconGroup, type AlgoVizProgress, type AlgoVizScreenAnchor, type AlgoVizSelection} from '../../../packages/algorithm-viz/src'
import {recordAlgorithmActivity, resetAlgorithmActivity} from '../../../composables/dysonSphere/useAlgorithmActivity'
import {useThemeMode} from '../../../composables/useThemeMode'
import {algorithmFollow, algorithmFollowKey, useAlgorithmFeed} from '../../../composables/dysonSphere/useAlgorithmFeed'
import {useBuildingPanel} from '../../../composables/dysonSphere/useBuildingPanel'
import type {QuantWorkspace} from '../../../composables/dysonSphere/useQuantWorkspace'
import {
  algorithmVizIconSheet,
  algorithmVizMaskUrls,
  algorithmVizModelUrls,
  algorithmVizTranscoderUrls,
  readAlgorithmVizIconPrefs,
  saveAlgorithmVizIconPrefs,
} from '../../../pages/services/dysonSphere/algorithm-viz-assets'
import {ensureFactoryIcons, factoryIconCell, factoryIconsReady} from '../../../pages/services/dysonSphere/factory-icons'
import {eventBus} from '../../../utils/event-bus'
import BriefCard from './panel/brief-card.vue'
import LabWindow from './panel/lab-window.vue'
import StationWindow from './panel/station-window.vue'

const props = defineProps<{w: QuantWorkspace; active: boolean}>()

// =============== 场景与数据源 ===============
// 说明：挂载时创建 three.js 场景，数据源把生成事件与结果翻译为场景操作；卸载时释放 WebGL 资源。
const host = ref<HTMLDivElement | null>(null)
const {themeMode, loadThemeMode} = useThemeMode()
let viz: AlgorithmVizController | null = null
const feed = useAlgorithmFeed(props.w, () => viz)
const {source: feedSource, notice: feedNotice, decoding, phase} = feed
const progress = ref<AlgoVizProgress | null>(null)
const speeds = [0.5, 1, 2, 4]
const speed = ref(1)
const paused = ref(false)
const selection = ref<AlgoVizSelection | null>(null)

const productionLabel = (building: AlgoVizBuilding): string => {
  const group = building.group ?? -1
  if (group < 0) return '共享设施'
  const production = props.w.replay ? undefined : props.w.plan?.productions[group]
  return production ? `${props.w.itemName(production.mainItemId)} 产线` : props.w.replay ? `配方组 ${group + 1}` : `产线 ${group + 1}`
}
const describe = (building: AlgoVizBuilding): string => {
  if (building.iconRole && building.iconItemId) {
    const roleText = building.iconRole === 'input' ? '传送带入口' : '传送带出口'
    return `${roleText} · ${props.w.itemName(building.iconItemId)}（${props.w.itemName(building.itemId)}）`
  }
  return `${props.w.itemName(building.itemId)} · ${productionLabel(building)}`
}

// =============== 世界图标 ===============
// 说明：传送带开放入口、开放出口与机器建筑上方的物品图标，由工具栏「显示」菜单分别开关，选择记在本机。
// 数据：带边界图标仅取具明确 input/output 角色的开放端，机器取配方的首个产物；图鉴精灵与量化数据集迟到时由下方监听重新解析。
// 边界：开关只改变渲染层的可见性，不改变场景对象、播放队列与蓝图数据；精灵图不可用或名称未收录的物品不显示图标。
ensureFactoryIcons()
const iconVisible = reactive(readAlgorithmVizIconPrefs())
const anyIconVisible = computed(() => iconVisible.beltInput || iconVisible.beltOutput || iconVisible.building)
watch(iconVisible, saveAlgorithmVizIconPrefs)
const recipeMainItem = computed(() => new Map((props.w.detail?.recipes ?? []).map(recipe => [recipe.id, recipe.results[0]] as const)))
const resolveIcon = (building: AlgoVizBuilding): AlgoVizIcon | null => {
  const itemId = building.iconRole && building.iconItemId
    ? building.iconItemId
    : building.recipeId
      ? recipeMainItem.value.get(building.recipeId)
      : undefined
  return itemId ? factoryIconCell(props.w.itemName(itemId)) : null
}
const setIconVisible = (group: AlgoVizIconGroup, visible: boolean): void => {
  iconVisible[group] = visible
  viz?.setIconsVisible(group, visible)
}
const syncIconPrefsFromStorage = (): void => {
  const saved = readAlgorithmVizIconPrefs()
  for (const group of ['beltInput', 'beltOutput', 'building'] as const) {
    if (iconVisible[group] !== saved[group]) {
      iconVisible[group] = saved[group]
      viz?.setIconsVisible(group, saved[group])
    }
  }
}

// 选中建筑时同步工作区：节点图高亮对应产线，蓝图预览定位同一建筑
const onSelect = (value: AlgoVizSelection | null): void => {
  selection.value = value
  if (value) {
    Object.assign(anchor, value.screen)
    dockSide.value = anchor.x > stageSize.width / 2 ? 'left' : 'right'
  }
  const index = value?.building.index
  if (index !== undefined && !value?.building.temporary) props.w.onBuildingSelect({index})
}
const closeSelection = (): void => viz?.select(null)

// =============== 选中建筑面板 ===============
// 说明：研究站与物流站窗口按建筑投影比例缩放，吸附在建筑轮廓一侧；短连接线在窗口避让边缘时仍标明所属建筑。
// 交互：相机缩放、平移、旋转与建筑动画同步更新位置和大小；当前侧放不下而另一侧可容纳时换边，Esc 关闭。
// 边界：所有面板都留在舞台内并避让工具栏，建筑完全离开画面后隐藏；普通建筑继续使用简短浮窗。
const PANEL_SCALE = .72
const {panel} = useBuildingPanel(props.w, selection, {owner: productionLabel, recordAt: feed.recordAt})
const anchor = reactive<AlgoVizScreenAnchor>({x: 0, y: 0, pixelsPerUnit: 0, bounds: {left: 0, top: 0, right: 0, bottom: 0}, visible: false})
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
  for (const element of [host.value, briefHost.value, windowHost.value]) if (element) resizeObserver.observe(element)
}
watch([briefHost, windowHost], observeSizes)
const clamp = (value: number, min: number, max: number): number => Math.max(min, Math.min(value, max))
// 卡片：舞台内坐标
const offscreen = computed(() => !anchor.visible)
const briefStyle = computed(() => {
  const width = briefSize.width || 200
  const height = briefSize.height || 78
  const right = anchor.x + 18 + width > stageSize.width - 8
  const below = anchor.y + 16 + height <= stageSize.height - 8
  const left = right ? anchor.x - 18 - width : anchor.x + 18
  const top = below ? anchor.y + 16 : anchor.y - 16 - height
  return {left: `${clamp(left, 8, stageSize.width - width - 8)}px`, top: `${clamp(top, 48, stageSize.height - height - 8)}px`, visibility: offscreen.value ? 'hidden' as const : undefined}
})
// 窗口只跟随场景的实际投影比例，设远近景上下限以避免极远时消失或近景遮满舞台；不叠加延迟动画。
const windowScale = computed(() => clamp(anchor.pixelsPerUnit / 48, .22, .55))
const windowGap = computed(() => clamp(anchor.pixelsPerUnit * .3, 6, 14))
const windowBounds = computed(() => ({width: Math.max(1, stageSize.width - 24), height: Math.max(1, stageSize.height - 64)}))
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
  const top = clamp(anchor.y - height / 2, 48, stageSize.height - height - 12)
  return {left, top, attachX, attachY: anchor.y, edgeX: right ? left : left + width, edgeY: clamp(anchor.y, top + 12, top + height - 12)}
})
const windowStyle = computed(() => ({left: `${windowPlacement.value.left}px`, top: `${windowPlacement.value.top}px`, visibility: offscreen.value ? 'hidden' as const : undefined}))
const windowTether = computed(() => {
  const {attachX, attachY, edgeX, edgeY} = windowPlacement.value
  const bend = (attachX + edgeX) / 2
  return `M${attachX},${attachY} L${bend},${attachY} L${edgeX},${edgeY}`
})
const onKeydown = (event: KeyboardEvent): void => {
  if (event.key !== 'Escape' || event.defaultPrevented || !selection.value || !props.active || !pageActive.value) return
  closeSelection()
}

onMounted(async () => {
  document.addEventListener('keydown', onKeydown)
  await loadThemeMode()
  if (!host.value) return
  observeSizes()
  viz = createAlgorithmViz(host.value, {
    theme: themeMode.value,
    modelUrls: algorithmVizModelUrls,
    maskUrls: algorithmVizMaskUrls,
    transcoderUrls: algorithmVizTranscoderUrls,
    speed: speed.value,
    viewPaddingTop: 64,
    describe,
    iconSheet: algorithmVizIconSheet,
    icon: resolveIcon,
    iconsVisible: {beltInput: iconVisible.beltInput, beltOutput: iconVisible.beltOutput, building: iconVisible.building},
    onProgress: value => { progress.value = value; recordAlgorithmActivity(value) },
    // 建筑通知由姿态生命周期触发，与后端生成进度独立。
    onBuildingBefore: event => eventBus.emit('algorithm:building:before', event),
    onBuildingAfter: event => eventBus.emit('algorithm:building:after', event),
    onSelect,
    onSelectionMove: screen => { Object.assign(anchor, screen) },
  })
  viz.beginGeneration(props.w.generationTaskId)
  viz.setViewLocked(props.w.generating)
  void feed.sync()
})
onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeydown)
  resizeObserver?.disconnect()
  algorithmFollow.active = false
  resetAlgorithmActivity()
  viz?.dispose()
  viz = null
})

// =============== 实时跟随 ===============
// 说明：标签页可见且所在页面处于激活状态时，生成请求开启过程差量，画面边计算边播放；
//       切走标签或离开页面（KeepAlive 停用）即关闭，避免后台生成承担额外事件开销。
const pageActive = ref(true)
onActivated(() => { pageActive.value = true; syncIconPrefsFromStorage() })
onDeactivated(() => { pageActive.value = false })
watchEffect(() => { algorithmFollow.active = props.active && pageActive.value })
const followUnsupported = computed(() => algorithmFollow.unsupported.has(algorithmFollowKey(props.w.mode, props.w.density)))
const canRegenerate = computed(() => Boolean(props.w.plan && props.w.plan.productions.length && !props.w.quantStale && !props.w.solving && !props.w.generating && !props.w.importing && !props.w.replay))
// 重新运行算法：对当前方案重新生成一次，可视化从头跟随整个计算过程
const regenerate = (): void => {
  if (!canRegenerate.value) return
  viz?.select(null)
  void props.w.generate()
}

// =============== 外部状态同步 ===============
// 说明：只读应用主题；应用自身有圆形揭示动画，场景立即切换避免新旧配色混杂。切走标签页时关闭选中卡片。
watch(themeMode, mode => viz?.setTheme(mode, true))
// 图鉴精灵就绪或量化数据集（物品名、配方）更换后，已显示的建筑需要重新解析图标
watch([factoryIconsReady, () => props.w.detail], () => viz?.refreshIcons())
watch(() => props.active, active => { if (!active) viz?.select(null) })
// 计算过程中强制处于复位视角：自动取景跟随画面，不允许旋转、平移、缩放，计算结束后恢复
watch(() => props.w.generating, generating => viz?.setViewLocked(generating))

// =============== 播放控制 ===============
const togglePause = (): void => {
  paused.value = !paused.value
  viz?.setPaused(paused.value)
}
const cycleSpeed = (): void => {
  speed.value = speeds[(speeds.indexOf(speed.value) + 1) % speeds.length]
  viz?.setSpeed(speed.value)
}
const skip = (): void => viz?.flush()
const rebuild = (): void => {
  viz?.select(null)
  feed.rebuild()
}

// =============== 状态展示 ===============
const sourceLabel = computed(() => decoding.value ? '解析结果' : feedSource.value === 'live'
  ? props.w.generating ? '计算中 · 候选演示' : progress.value && (progress.value.pending || progress.value.animating || progress.value.falling || progress.value.candidates > 1) ? '计算完成 · 演示中' : feedNotice.value ? '本次演示已结束' : '已保留获选方案'
  : feedSource.value === 'replay' ? '结果回放' : '等待结果')
const sourceHint = computed(() => feedSource.value === 'live'
  ? '正在计算的候选按需展示；后端明确淘汰后立即下坠并释放待播队列，新的候选继续进入。最终只保留获选方案，可调速、暂停或跳过'
  : followUnsupported.value
    ? '当前模式与密度暂不提供完整的过程快照，已改为结果回放：生成完成后按装配顺序重建'
    : '显示的是打开本页前生成或导入的结果，按装配顺序回放；点击「重新运行算法」可从头跟随计算过程')
const phaseText = computed(() => {
  const value = phase.value
  if (!value) return ''
  return value.total > 0 ? `${value.message} · ${value.current}/${value.total}` : value.message
})
const busy = computed(() => Boolean(progress.value && (progress.value.pending > 0 || progress.value.animating > 0)))

// =============== 渲染结果保存 ===============
// 说明：当前有效蓝图的全部建筑落位、候选退场结束后显示保存入口，直接复用蓝图预览区的入库与启用流程。
// 边界：生成、解析、导入或结果过期时隐藏；保存加载状态由工作区共享，不将候选画面当作可保存结果。
const showSave = computed(() => {
  const state = progress.value
  return Boolean(props.w.code && !props.w.generating && !props.w.solving && !props.w.importing && !props.w.previewStale
    && !decoding.value && feedSource.value !== 'idle' && state && state.objects > 0 && state.objects === props.w.expectedBuildings
    && state.pending === 0 && state.animating === 0 && state.falling === 0 && state.candidates <= 1)
})
</script>

<template>
  <!-- ~ 平面预览 -->
  <!-- * 说明：在等距视角的浮空平台上播放蓝图生成算法：建筑落位、平移替换、候选回退与正式提交 -->
  <!-- * 交互：左键拖动旋转（松手吸附 90°），右键拖动平移，滚轮缩放，双击空白复位；点击建筑查看详情并联动产线 -->
  <!-- * 依赖：@dyson/algorithm-viz 渲染包、useAlgorithmFeed 数据源、useQuantWorkspace 结果与产线 -->
  <!-- * 边界：只读旁路；可见时为生成请求开启过程差量，模式无法提供完整过程时由工作区改为普通生成；WebGL 不可用时由渲染包显示降级提示 -->
  <div class="algo-stage">
    <div ref="host" class="algo-canvas" />

    <!-- 左上：数据来源、操作统计与算法实时阶段 -->
    <div class="algo-hud">
      <div class="algo-hud-row">
        <n-tooltip placement="bottom-start"><template #trigger><span class="algo-source" :class="`is-${decoding ? 'busy' : feedSource}`"><i />{{ sourceLabel }}</span></template>{{ sourceHint }}</n-tooltip>
      </div>
      <!-- 算法实时阶段：直接取自生成过程的阶段事件，与画面播放进度无关；生成结束后隐藏 -->
      <p v-if="phaseText" class="algo-phase" :title="phase?.detail" role="status" aria-live="polite"><i aria-hidden="true" />{{ phaseText }}</p>
    </div>

    <!-- 右上：算法、播放与视角控制 -->
    <div class="algo-tools" role="toolbar" aria-label="平面预览控制">
      <n-tooltip><template #trigger><button type="button" class="tool-button run" :disabled="!canRegenerate" aria-label="重新运行算法" @click="regenerate"><Sparkles :size="13" /><span>重新运行算法</span></button></template>对当前方案重新生成一次，从头跟随算法的计算过程</n-tooltip>
      <!-- ~ 保存当前蓝图 -->
      <!-- * 说明：渲染完成后显示入库入口；交互：复用 w.save，保存中禁用并显示加载状态。 -->
      <!-- * 依赖：showSave 与工作区 saving；边界：只保存正式蓝图编码，沿用名称处理、快照校验和入库后启用提示。 -->
      <n-tooltip v-if="showSave"><template #trigger><n-button size="tiny" class="save-button" :loading="w.saving" :disabled="w.saving" aria-label="存入蓝图库" @click="w.save"><template #icon><Save :size="14" /></template></n-button></template>保存蓝图到蓝图库</n-tooltip>
      <span class="tool-divider" />
      <n-tooltip><template #trigger><button type="button" class="tool-button icon-only" :class="{'is-on': paused}" :aria-label="paused ? '继续播放' : '暂停播放'" @click="togglePause"><Play v-if="paused" :size="14" /><Pause v-else :size="14" /></button></template>{{ paused ? '继续播放' : '暂停播放' }}</n-tooltip>
      <n-tooltip><template #trigger><button type="button" class="tool-button speed" aria-label="切换播放速度" @click="cycleSpeed"><span class="type-display">{{ speed }}×</span></button></template>播放速度，点击切换</n-tooltip>
      <n-tooltip><template #trigger><button type="button" class="tool-button icon-only" :disabled="!busy" aria-label="跳过动画" @click="skip"><ChevronsRight :size="14" /></button></template>跳过动画，直接显示最终状态</n-tooltip>
      <n-tooltip><template #trigger><button type="button" class="tool-button icon-only" :disabled="!w.code" aria-label="重新回放" @click="rebuild"><RefreshCw :size="14" /></button></template>清空舞台，按装配顺序重新回放当前结果</n-tooltip>
      <span class="tool-divider" />
      <n-tooltip><template #trigger><button type="button" class="tool-button icon-only" aria-label="向左旋转" :disabled="w.generating" @click="viz?.rotate(-1)"><RotateCcw :size="14" /></button></template>向左旋转 90°</n-tooltip>
      <n-tooltip><template #trigger><button type="button" class="tool-button icon-only" aria-label="向右旋转" :disabled="w.generating" @click="viz?.rotate(1)"><RotateCw :size="14" /></button></template>向右旋转 90°</n-tooltip>
      <n-tooltip><template #trigger><button type="button" class="tool-button icon-only" aria-label="复位视角" @click="viz?.resetView()"><Crosshair :size="14" /></button></template>复位视角并恢复自动取景</n-tooltip>
      <span class="tool-divider" />
      <!-- ~ 显示设置 -->
      <!-- * 说明：控制传送带开放入口、开放出口与机器建筑上方的物品图标是否渲染；三类可分别开关，选择记在本机 -->
      <!-- * 交互：点击「显示」展开菜单，勾选即时生效；色块与场景内图标边框颜色对应，全部关闭时按钮高亮取消 -->
      <!-- * 依赖：iconVisible 本机偏好、viz.setIconsVisible；带边界角色来自实时协议或蓝图记录拓扑，内部中段带不展示 -->
      <!-- * 边界：只切换渲染层可见性，不影响场景对象、播放与蓝图数据；图鉴精灵不可用时菜单仍可操作，但没有图标可显示 -->
      <n-popover trigger="click" placement="bottom-end" :show-arrow="false" :style="{padding: '8px 10px'}">
        <template #trigger>
          <button type="button" class="tool-button display" :class="{'is-on': anyIconVisible}" aria-label="显示设置" aria-haspopup="true"><Eye v-if="anyIconVisible" :size="14" /><EyeOff v-else :size="14" /><span>显示</span></button>
        </template>
        <div class="display-menu" role="group" aria-label="图标显示">
          <n-checkbox :checked="iconVisible.beltInput" size="small" @update:checked="setIconVisible('beltInput', $event)"><span class="display-item"><i class="display-dot is-input" aria-hidden="true" /><span>传送带入口图标</span></span></n-checkbox>
          <n-checkbox :checked="iconVisible.beltOutput" size="small" @update:checked="setIconVisible('beltOutput', $event)"><span class="display-item"><i class="display-dot is-output" aria-hidden="true" /><span>传送带出口图标</span></span></n-checkbox>
          <n-checkbox :checked="iconVisible.building" size="small" @update:checked="setIconVisible('building', $event)"><span class="display-item"><i class="display-dot is-building" aria-hidden="true" /><span>建筑图标</span></span></n-checkbox>
        </div>
      </n-popover>
    </div>

    <!-- ~ 建筑吸附面板 -->
    <!-- * 说明：研究站与物流站窗口贴近建筑轮廓并随场景缩放，连接线标明建筑归属；普通建筑保持简短浮窗。 -->
    <!-- * 交互：窗口在舞台内避让边缘，关闭按钮或 Esc 取消选择；依赖：渲染包的投影锚点及窗口实测尺寸。 -->
    <!-- * 边界：建筑移出画面后隐藏窗口与连接线，页面和标签停用时不显示，不覆盖上层量化节点图。 -->
    <template v-if="selection && active && pageActive && panel">
      <div v-if="panel.kind === 'brief'" ref="briefHost" class="algo-brief" :style="briefStyle"><BriefCard :panel="panel" :scale="PANEL_SCALE" @close="closeSelection" /></div>
      <template v-else>
        <svg v-if="!offscreen" class="algo-tether" aria-hidden="true"><path :d="windowTether" /><circle :cx="windowPlacement.attachX" :cy="windowPlacement.attachY" r="2.5" /></svg>
        <div :key="panel.id" ref="windowHost" class="algo-window" :style="windowStyle">
          <LabWindow v-if="panel.kind === 'lab'" :panel="panel" :bounds="windowBounds" :scale="windowScale" @close="closeSelection" />
          <StationWindow v-else :panel="panel" :bounds="windowBounds" :scale="windowScale" @close="closeSelection" />
        </div>
      </template>
    </template>

    <p v-if="feedNotice" class="algo-notice" role="status">{{ feedNotice }}</p>
  </div>
</template>

<style scoped lang="scss">
.algo-stage { position: absolute; inset: 0; overflow: hidden; container-type: inline-size; }
.algo-canvas { position: absolute; inset: 0; }
.algo-hud { position: absolute; top: 10px; left: 12px; z-index: 2; display: flex; max-width: calc(100% - 470px); flex-direction: column; align-items: flex-start; gap: 6px; pointer-events: none; }
.algo-hud-row { display: flex; max-width: 100%; align-items: center; gap: 8px; }
.algo-hud-row > * { pointer-events: auto; }
.algo-phase { display: inline-flex; max-width: 100%; align-items: center; gap: 6px; margin: 0; overflow: hidden; padding: 0 2px; color: var(--ds-text-secondary); font-size: 12px; text-overflow: ellipsis; white-space: nowrap; text-shadow: 0 0 8px var(--ds-bg-app); }
.algo-phase i { width: 6px; height: 6px; flex: 0 0 6px; border-radius: 50%; background: var(--ds-brand); animation: algo-pulse 1s ease-in-out infinite; }
.algo-source { display: inline-flex; height: 24px; flex: 0 0 auto; align-items: center; gap: 6px; border: 1px solid var(--ds-border-default); border-radius: 2px; padding: 0 8px; background: color-mix(in srgb, var(--ds-bg-panel-elevated) 88%, transparent); color: var(--ds-text-primary); font-size: 12px; white-space: nowrap; }
.algo-source i { width: 6px; height: 6px; border-radius: 50%; background: var(--ds-text-muted); }
.algo-source.is-live i { background: var(--ds-brand); box-shadow: 0 0 6px var(--ds-brand); animation: algo-pulse 1.2s ease-in-out infinite; }
.algo-source.is-replay i { background: var(--ds-success); }
.algo-source.is-busy i { background: var(--ds-warning); animation: algo-pulse 1s ease-in-out infinite; }
.algo-tools { position: absolute; top: 10px; right: 12px; z-index: 2; display: flex; align-items: center; gap: 4px; }
.save-button { width: 28px; height: 28px; padding: 0; --n-border-radius: 2px !important; }
.tool-button { display: inline-flex; height: 28px; align-items: center; justify-content: center; border: 1px solid var(--ds-border-default); border-radius: 2px; padding: 0 8px; background: var(--ds-bg-panel-elevated); color: var(--ds-text-secondary); font-size: 12px; cursor: pointer; transition: border-color 150ms, color 150ms; }
.tool-button.icon-only { width: 28px; padding: 0; }
.tool-button.speed { min-width: 40px; }
.tool-button.run { gap: 5px; }
.tool-button.display { gap: 5px; }
.display-menu { display: flex; flex-direction: column; gap: 8px; font-size: 12px; }
.display-item { display: inline-flex; align-items: center; gap: 6px; }
.display-dot { width: 7px; height: 7px; flex: 0 0 7px; border-radius: 2px; }
.display-dot.is-input { background: var(--ds-success); }
.display-dot.is-output { background: var(--ds-warning); }
.display-dot.is-building { background: var(--ds-save-accent); }
.tool-button:hover:not(:disabled) { border-color: var(--ds-border-strong); color: var(--ds-text-primary); }
.tool-button:disabled { cursor: not-allowed; opacity: .45; }
.tool-button.is-on { border-color: var(--ds-brand); color: var(--ds-brand); }
.tool-button:focus-visible { outline: 1px solid var(--ds-brand); outline-offset: 1px; }
.tool-divider { width: 1px; height: 18px; margin: 0 2px; background: var(--ds-border-default); }
.algo-brief { position: absolute; z-index: 3; }
.algo-window { position: absolute; z-index: 4; display: flex; }
.algo-tether { position: absolute; inset: 0; z-index: 3; width: 100%; height: 100%; pointer-events: none; }
.algo-tether path { fill: none; stroke: var(--ds-brand); stroke-width: 1; opacity: .7; }
.algo-tether circle { fill: var(--ds-brand); }
.algo-notice { position: absolute; bottom: 10px; left: 12px; z-index: 2; max-width: calc(100% - 24px); margin: 0; border: 1px solid var(--ds-border-default); border-radius: 2px; padding: 4px 10px; background: var(--ds-bg-panel-elevated); color: var(--ds-warning); font-size: 12px; }
@keyframes algo-pulse { 50% { opacity: .35; } }
@media (prefers-reduced-motion: reduce) { .algo-source i, .algo-phase i { animation: none !important; } .tool-button { transition: none; } }
@container (max-width: 760px) { .tool-button.run span, .tool-button.display span { display: none; } .tool-button.run, .tool-button.display { width: 28px; padding: 0; } }
</style>
