<script setup lang="ts">
import {ChevronDown, Crosshair, EyeOff, GripVertical, Lock, PackageOpen, Plus, RefreshCw, Trash2, Unlock} from '@lucide/vue'
import type {DropdownOption} from 'naive-ui'
import {computed, h, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch, type CSSProperties, type VNodeChild} from 'vue'
import type {QuantWorkspace} from '../../../composables/dysonSphere/useQuantWorkspace'
import {useThemeMode} from '../../../composables/useThemeMode'
import {
  BUS_TABLE_COLUMNS,
  buildBusTableModel,
  computeDirectedRelation,
  formatBeltCount,
  moveBusColumn,
  type BusColumnKey,
  type BusColumnVisibility,
  type BusTableColumnKey,
  type BusTableModel,
} from '../../../pages/services/dysonSphere/factory-bus-layout'
import {
  exactSelfRecycleRates,
  exactSpareRate,
  exactToInputText,
  formatExactTooltip,
  formatRatDisplay,
  isPositiveExactValue,
  parseExactOrNumber,
  ratToNumber,
} from '../../../pages/services/dysonSphere/factory-exact'
import {buildBusSvgLayout, type BusRailGeometry} from '../../../pages/services/dysonSphere/factory-bus-svg'
import type {FlowLayout, FlowLayoutNode, FlowNodeData} from '../../../pages/services/dysonSphere/factory-graph'
import {factoryIconColorReady, factoryIconWireColor} from '../../../pages/services/dysonSphere/factory-icons'
import {consumptionTierMeta} from '../../../pages/services/dysonSphere/factory-oil-cycle'
import type {FactoryNodeContext} from './factory-node.vue'
import ItemIcon from './item-icon.vue'

// =============== 总线量化表组件 ===============
// 职责：以「外部供给顶置方框 + 左侧正交总线轨 + 右侧异星工厂列对齐量化表」形式渲染完整规范物料图。
// 交互：与节点流图共享同一份 FactoryNodeContext 与 NodeContextMenu，支持行内编辑、列显隐、列排序与上下游闭环高亮。
// 边界：只读呈现后端规范流图，不自行推测连接；表体行高变化由 ResizeObserver 触发重新采样，确保每条水平支线精准对齐行左缘。

const props = withDefaults(defineProps<{
  w: QuantWorkspace
  graph: FlowLayout
  selectedNode: string | null
  context: FactoryNodeContext
  laneCounts: Map<string, number>
  visibleColumns: BusColumnVisibility
  columnOrder: readonly BusTableColumnKey[]
  zoom?: number
}>(), {
  zoom: 1,
})

const emit = defineEmits<{
  (event: 'select', nodeId: string | null): void
  (event: 'open-extend', payload: {nodeId: string; itemId?: number; anchorRect: DOMRect}): void
  (event: 'hide-column', key: BusColumnKey): void
  (event: 'update:columnOrder', order: BusTableColumnKey[]): void
  (event: 'update:zoom', value: number): void
}>()

const BUS_ZOOM_MIN = 0.5
const BUS_ZOOM_MAX = 1.6

const shellEl = ref<HTMLElement | null>(null)
const headViewportEl = ref<HTMLElement | null>(null)
const viewportEl = ref<HTMLElement | null>(null)
const tableEl = ref<HTMLElement | null>(null)
const headEl = ref<HTMLElement | null>(null)
const bodyEl = ref<HTMLElement | null>(null)
const hoveredNodeId = ref<string | null>(null)
const viewportWidth = ref(0)
const scrollbarWidth = ref(0)
const headNaturalHeight = ref(0)
const tableNaturalHeight = ref(0)
const {themeMode} = useThemeMode()

// =============== 轨道模型与有向闭环 ===============
const model = computed(() => buildBusTableModel(props.graph))
const nodeById = computed(() => new Map(props.graph.nodes.map(node => [node.id, node])))
const activeFocusId = computed(() => props.selectedNode ?? hoveredNodeId.value)
const relation = computed(() => computeDirectedRelation(model.value, activeFocusId.value))
const activeZone = computed(() => props.context.activeZone)

const isNodeDimmed = (id: string, zone?: string): boolean =>
  Boolean((activeZone.value && zone && zone !== activeZone.value)
    || (relation.value && !relation.value.allNodes.has(id)))

// 表头和每一行共用列顺序。首列流向轨独立于数据列，作为 SVG 支线的落点。
const visibleColumnKeys = computed(() => props.columnOrder.filter(key => key === 'item' || props.visibleColumns[key]))
const gridTemplateColumns = computed(() => [
  `${model.value.railWidth}px`,
  ...visibleColumnKeys.value.map(key => BUS_TABLE_COLUMNS[key].gridWidth),
].join(' '))
const tableMinWidthPx = computed(() => visibleColumnKeys.value.reduce(
  (width, key) => width + BUS_TABLE_COLUMNS[key].minWidth, model.value.railWidth,
))

// 等比整表铺满缩放：缩小倍率时按 viewportWidth / zoom 反向扩充布局宽度再等比 transform: scale(zoom)，
// 既让字体、图标、行高、轨道与控件全维度同步缩小，又始终横向铺满整个可视区不留右侧大片空白；放大超过可视区时按最小宽度撑开并出横向滚动条。
const isScaled = computed(() => Math.abs((props.zoom || 1) - 1) > 0.001)
const tableNaturalWidth = computed(() => {
  const z = props.zoom || 1
  const fillWidth = viewportWidth.value > 0 ? viewportWidth.value / z : 0
  return Math.max(tableMinWidthPx.value, fillWidth)
})
const headSizerStyle = computed(() => {
  const z = props.zoom || 1
  if (!isScaled.value) {
    return {
      width: '100%',
      minWidth: `${tableMinWidthPx.value}px`,
    }
  }
  const fitsViewport = viewportWidth.value > 0 && tableMinWidthPx.value * z <= viewportWidth.value + 0.5
  return {
    width: fitsViewport ? '100%' : `${Math.ceil(tableNaturalWidth.value * z)}px`,
    height: headNaturalHeight.value > 0 ? `${Math.ceil(headNaturalHeight.value * z)}px` : undefined,
  }
})
const bodySizerStyle = computed(() => {
  const z = props.zoom || 1
  if (!isScaled.value) {
    return {
      width: '100%',
      minWidth: `${tableMinWidthPx.value}px`,
      minHeight: 'calc(100% - 2px)',
    }
  }
  const fitsViewport = viewportWidth.value > 0 && tableMinWidthPx.value * z <= viewportWidth.value + 0.5
  return {
    width: fitsViewport ? '100%' : `${Math.ceil(tableNaturalWidth.value * z)}px`,
    height: tableNaturalHeight.value > 0 ? `${Math.ceil(tableNaturalHeight.value * z)}px` : undefined,
  }
})
const tableStyle = computed(() => {
  const z = props.zoom || 1
  if (!isScaled.value) {
    return {
      width: '100%',
      minWidth: `${tableMinWidthPx.value}px`,
    }
  }
  return {
    width: `${tableNaturalWidth.value}px`,
    transform: `scale(${z})`,
  }
})

// =============== 行数据辅助格式化 ===============
const toDropdownOptions = (list: {label: string; value: number; icon?: string}[]): DropdownOption[] =>
  list.map(opt => ({
    key: opt.value,
    label: opt.label,
    icon: opt.icon ? (): VNodeChild => h(ItemIcon, {name: opt.icon!, size: 15}) : undefined,
  }))

const displayTitle = (data: FlowNodeData): string =>
  data.recipeName && data.recipeName !== data.title ? data.recipeName : data.title

// 仅在节点具有特殊业务语义（目标/过剩/锁定/扩展）时输出状态标签，普通产线不挂无意义层级徽标。
const nodeKindBadge = (node: FlowLayoutNode): {text: string; tone: string} | null => {
  const d = node.data
  if (d.kind === 'target') {
    if (d.derivedTarget && !d.hasExplicitTarget) return {text: '正算产出', tone: 'is-success'}
    if (d.derivedTarget && d.hasExplicitTarget) return {text: '目标+正算', tone: 'is-warning'}
    return {text: '交付目标', tone: 'is-warning'}
  }
  if (d.kind === 'leftover') return {text: '持续过剩', tone: 'is-error'}
  if (d.pinnedRecipe) return {text: '已锁定', tone: 'is-brand'}
  if (d.isExtension) return {text: '扩展', tone: 'is-brand'}
  return null
}

const sourceCornerBadge = (data: FlowNodeData): {text: string; tone: string} | null => {
  if (data.isSeedInput) return {text: '起', tone: 'is-success'}
  if (data.fixedSupply?.mode === 'exact') return {text: '定', tone: 'is-brand'}
  if (data.fixedSupply?.mode === 'cap') return {text: '限', tone: 'is-warning'}
  if (data.externalSource) return {text: '外', tone: 'is-muted'}
  return null
}

const sourceTooltip = (data: FlowNodeData, rate: string): string => {
  const role = data.isSeedInput
    ? '原输入起点（草稿）'
    : data.fixedSupply?.mode === 'exact'
      ? '定量原输入（正向吃满）'
      : data.fixedSupply?.mode === 'cap'
        ? '限量配额（不足补产）'
        : data.externalSource
          ? '指定外部供应'
          : '外部原料（按需供给）'
  return `${data.title} · ${rate}/min · ${role}（点击聚焦下游，右键打开扩展面板）`
}

const loadRatioOf = (data: FlowNodeData): number => {
  if (data.kind !== 'production' || !data.capacity) return 1
  const utilRat = parseExactOrNumber(data.capacity.utilizationExact, data.capacity.utilization)
  const numeric = utilRat ? ratToNumber(utilRat) : data.capacity.utilization
  return Number.isFinite(numeric) ? Math.min(1, Math.max(0, numeric)) : 1
}

const spareTextOf = (data: FlowNodeData): string => {
  if (data.kind !== 'production') return ''
  const spare = exactSpareRate(data.capacity, data.expectedExact, data.expectedRate, data.itemId, data.itemId)
  return spare ? formatRatDisplay(spare, 2) : ''
}

interface SprayDisplayInfo {
  mode: number
  icon: string
  shortText: string
  points: number
  label: string
  showPoints: boolean
  pointLabel: string
}

const sprayInfoOf = (data: FlowNodeData): SprayDisplayInfo => {
  const prod = data.production
  const recipeId = prod?.recipeId
  const ov = props.context.override(data.itemId, recipeId)
  const mode = ov.productionMode
  const effectivePoints = ov.increasePoints > 0
    ? ov.increasePoints
    : (prod?.increasePoints || props.w.selectedSpray?.points || 4)
  const tierIcon = effectivePoints <= 1 ? '增产剂 Mk.I' : effectivePoints <= 2 ? '增产剂 Mk.II' : '增产剂 Mk.III'
  const label = props.context.sprayOptions(data.itemId, recipeId).find(opt => opt.value === mode)?.label ?? '不喷涂'
  const pointLabel = props.context.pointOptions.find(opt => opt.value === ov.increasePoints)?.label ?? '默认'
  if (mode === 0) return {mode, icon: 'proliferator-disabled', shortText: '', points: 0, label, showPoints: false, pointLabel}
  if (mode === 1) return {mode, icon: tierIcon, shortText: '加速', points: effectivePoints, label, showPoints: true, pointLabel}
  if (mode === 2) return {mode, icon: tierIcon, shortText: '增产', points: effectivePoints, label, showPoints: true, pointLabel}
  if (mode === 3) return {mode, icon: '引力透镜', shortText: '透镜', points: 0, label, showPoints: false, pointLabel}
  return {mode, icon: '分馏塔', shortText: '分馏', points: 0, label, showPoints: false, pointLabel}
}

const inputSummary = (node: FlowLayoutNode): string => {
  if (!node.data.inputs.length) return '无上游输入'
  return node.data.inputs.map(port => `${port.name} ${props.context.formatExact(port.exact, port.rate)}`).join(' + ')
}

const selfRecycleSummary = (data: FlowNodeData): string => {
  const list = exactSelfRecycleRates(data.production)
  if (!list.length) return ''
  return list.map(entry => `${entry.name} ${entry.decimal}/min`).join('、')
}

const incomingTierBadges = (nodeId: string): {shortLabel: string; fullLabel: string; tone: string}[] => {
  const badges: {shortLabel: string; fullLabel: string; tone: string}[] = []
  const seen = new Set<string>()
  for (const edge of model.value.incoming.get(nodeId) ?? []) {
    const meta = consumptionTierMeta(edge.consumptionTier, edge.consumptionOrder)
    if (!meta || seen.has(meta.shortLabel)) continue
    seen.add(meta.shortLabel)
    badges.push({shortLabel: meta.shortLabel, fullLabel: meta.fullLabel, tone: meta.tone})
  }
  return badges
}

// 悬停、选中、滚动与缩放复用同一份展示数据。可选列仅在显示时读取对应字段。
const rowDisplays = computed(() => model.value.bodyRows.map(node => {
  const {data} = node
  const {production, capacity, itemId} = data
  const {rate, machine, spray, load, actions} = props.visibleColumns
  const isProduction = data.kind === 'production'
  const loadRatio = load && production ? loadRatioOf(data) : 1
  const loadPercent = Math.round(loadRatio * 100)
  const spare = load && production ? spareTextOf(data) : ''
  return {
    node,
    title: displayTitle(data),
    badge: nodeKindBadge(node),
    tierBadges: incomingTierBadges(node.id),
    recycle: selfRecycleSummary(data),
    input: inputSummary(node),
    zone: props.context.zoneOf(data.productionIndex),
    canSwitchRecipe: isProduction && !data.isExtension && !data.pinnedRecipe && props.context.recipeOptions(itemId).length > 1,
    machineName: machine && production ? props.context.itemName(production.machineId) : '',
    canSwitchMachine: Boolean(machine && production && props.context.buildingOptions(itemId, production.recipeId).length > 1),
    spray: spray && production ? sprayInfoOf(data) : undefined,
    beltCount: rate ? formatBeltCount(data.expectedRate, props.w.layout.beltLv) : '',
    rate: rate ? props.context.formatExact(data.expectedExact, data.expectedRate) : '',
    rateTooltip: rate ? formatExactTooltip(data.expectedExact) : '',
    fullRate: rate && isProduction && capacity ? props.context.formatExact(capacity.outputPerMinuteExact, capacity.outputPerMinute) : '',
    power: load && production ? props.context.formatExact(production.powerMwExact, production.powerMw) : '',
    powerTooltip: load && production ? formatExactTooltip(production.powerMwExact, ' MW') : '',
    loadPercent,
    loadFill: {transform: `scaleX(${loadRatio.toFixed(4)})`},
    loadTitle: `负载 ${loadPercent}%${spare ? ` · 可复用余量 ${spare}/min` : ' · 满载'}`,
    spare,
    isTarget: actions && isProduction && props.context.isTarget(itemId),
  }
}))

type RowMenuKind = 'recipe' | 'machine' | 'spray' | 'points'
interface RowMenu {
  id: string
  kind: RowMenuKind
  anchor: HTMLButtonElement
}

// 仅被点击的按钮挂载 Naive 下拉。锚点留在按钮内部，复用原生浮层的滚动跟随、碰撞定位和键盘操作。
const rowMenu = shallowRef<RowMenu | null>(null)
const rowMenuOpen = ref(false)
const rowMenuNode = computed(() => rowMenu.value ? nodeById.value.get(rowMenu.value.id) : undefined)
const rowMenuOptions = computed(() => {
  const data = rowMenuNode.value?.data
  const menu = rowMenu.value
  if (!data || !menu) return []
  const recipeId = data.production?.recipeId
  switch (menu.kind) {
    case 'recipe': return toDropdownOptions(props.context.recipeOptions(data.itemId))
    case 'machine': return toDropdownOptions(props.context.buildingOptions(data.itemId, recipeId))
    case 'spray': return toDropdownOptions(props.context.sprayOptions(data.itemId, recipeId))
    case 'points': return toDropdownOptions(props.context.pointOptions)
  }
})

const openRowMenu = (id: string, kind: RowMenuKind, event: MouseEvent): void => {
  const anchor = event.currentTarget
  if (props.context.locked || !(anchor instanceof HTMLButtonElement)) return
  if (rowMenu.value?.anchor === anchor) {
    rowMenuOpen.value = !rowMenuOpen.value
    return
  }
  rowMenu.value = {id, kind, anchor}
  rowMenuOpen.value = true
}

const closeRowMenuOutside = (event: MouseEvent): void => {
  const anchor = rowMenu.value?.anchor
  if (anchor && !event.composedPath().includes(anchor)) rowMenuOpen.value = false
}

const selectRowOption = (key: string | number): void => {
  const data = rowMenuNode.value?.data
  const menu = rowMenu.value
  if (!data || !menu || props.context.locked) return
  const value = Number(key)
  const recipeId = data.production?.recipeId
  switch (menu.kind) {
    case 'recipe': props.context.setRecipe(data.itemId, value); break
    case 'machine': props.context.setOverride(data.itemId, {building: value}, recipeId); break
    case 'spray': props.context.setOverride(data.itemId, {productionMode: value}, recipeId); break
    case 'points': props.context.setOverride(data.itemId, {increasePoints: value}, recipeId); break
  }
}

// 求解或切换列后，已消失的按钮不再保留浮层或选项。
watch([rowDisplays, () => props.context.locked], () => {
  if (rowMenu.value && !rowMenu.value.anchor.isConnected) {
    rowMenuOpen.value = false
    rowMenu.value = null
  } else if (props.context.locked) {
    rowMenuOpen.value = false
  }
}, {flush: 'post'})

// =============== 节点内联交互动作 ===============
const onSelectNode = (node: FlowLayoutNode): void => {
  const next = props.selectedNode === node.id ? null : node.id
  emit('select', next)
  if (next && node.data.productionIndex !== undefined) {
    props.w.selectProduction(node.data.productionIndex)
  }
}

const onOpenExtend = (node: FlowLayoutNode, event: MouseEvent, itemId?: number): void => {
  const target = (event.currentTarget as HTMLElement | null) ?? (event.target as HTMLElement | null)
  if (!target) return
  emit('open-extend', {nodeId: node.id, itemId, anchorRect: target.getBoundingClientRect()})
}

const onContextMenu = (node: FlowLayoutNode, event: MouseEvent): void => {
  event.preventDefault()
  const rect = new DOMRect(event.clientX, event.clientY, 1, 1)
  emit('open-extend', {nodeId: node.id, anchorRect: rect})
}

const onLockSourceExact = (data: FlowNodeData): void => {
  const exactText = isPositiveExactValue(data.expectedExact, data.expectedRate)
    ? exactToInputText(data.expectedExact)
    : undefined
  const rate = exactText ? data.expectedRate : (data.expectedRate > 0 ? data.expectedRate : 60)
  props.context.setFixedSupply(data.itemId, rate, 'exact', exactText)
}

const onTogglePin = (data: FlowNodeData): void => {
  if (!data.production) return
  if (data.pinnedRecipe) props.context.unpinRecipe(data.production.recipeId)
  else props.context.pinRecipe(data.production.recipeId, data.production.mainItemId, data.production.machineCount)
}

const onAddAsTarget = (data: FlowNodeData): void => {
  props.context.addTargetItem(data.itemId, data.expectedRate, exactToInputText(data.expectedExact))
}

// =============== SVG 总线与多入边分离落点绘制 ===============
// 主色与标签只在物料图、主题或格式口径变动时计算。相同图标在一轮配色内共用结果。
const wireColors = computed(() => {
  void factoryIconColorReady.value
  const theme = themeMode.value
  const byName = new Map<string, string | undefined>()
  const colorOf = (itemId: number, fallbackName?: string): string | undefined => {
    const name = props.context.itemName(itemId) || fallbackName || ''
    if (!byName.has(name)) byName.set(name, factoryIconWireColor(name, theme) ?? undefined)
    return byName.get(name)
  }
  const tracks = new Map<string, string | undefined>()
  const edges = new Map<string, string | undefined>()
  for (const {node, edges: outgoing} of model.value.sourceTracks) {
    tracks.set(node.id, colorOf(node.data.itemId, node.data.title))
    for (const edge of outgoing) edges.set(edge.id, colorOf(edge.itemId, node.data.title))
  }
  for (const {sourceNodeId, edges: outgoing} of model.value.midTracks) {
    const source = nodeById.value.get(sourceNodeId)?.data
    tracks.set(sourceNodeId, colorOf(source?.itemId ?? outgoing[0].itemId, source?.title))
    for (const edge of outgoing) edges.set(edge.id, colorOf(edge.itemId, source?.title))
  }
  return {tracks, edges}
})

const sourceDisplays = computed(() => model.value.sourceTracks.map(track => {
  const {node, x} = track
  const {data} = node
  const rate = props.context.formatExact(data.expectedExact, data.expectedRate)
  return {
    track, rate, tooltip: sourceTooltip(data, rate), badge: sourceCornerBadge(data),
    zone: props.context.zoneOf(data.productionIndex),
    external: !data.fixedSupply && props.context.isExternal(data.itemId),
    style: {left: `${x}px`, width: `${model.value.sourceBoxWidth}px`, '--src-wire-color': wireColors.value.tracks.get(node.id)},
  }
}))

const edgeLabels = computed(() => new Map(props.graph.edges.map(edge => {
  const rate = props.context.formatExact(edge.exact, edge.rate)
  const tier = consumptionTierMeta(edge.consumptionTier, edge.consumptionOrder)
  const lanes = props.laneCounts.get(edge.id)
  const prefix = tier ? `${tier.shortLabel} ` : ''
  const suffix = lanes ? ` · ${lanes}路` : ''
  return [edge.id, `${prefix}${rate}${suffix}`]
})))

const rowGeometry = shallowRef<{model: BusTableModel; rows: ReadonlyMap<string, BusRailGeometry>} | null>(null)
const svgLayout = computed<ReturnType<typeof buildBusSvgLayout> | null>(previous => {
  const geometry = rowGeometry.value
  if (!geometry) return null
  // 行更新到测量完成之间沿用上一帧，避免用旧落点组装新轨道。
  if (geometry.model !== model.value) return previous ?? null
  return buildBusSvgLayout(geometry.model, geometry.rows, wireColors.value.tracks, wireColors.value.edges, edgeLabels.value)
})
const svgScene = computed(() => svgLayout.value?.(relation.value))

// 缩放由表头、表体共同应用，测量时只转换为局部 CSS 像素。SVG 无 viewBox，随表体同尺度缩放。
const measureRowGeometry = (): void => {
  const body = bodyEl.value
  const next = new Map<string, BusRailGeometry>()
  if (!body || !railCells.size) {
    rowGeometry.value = null
    return
  }
  const bRect = body.getBoundingClientRect()
  if (!bRect.width || !bRect.height) return
  const scale = isScaled.value ? props.zoom : 1
  const previous = rowGeometry.value
  const currentModel = model.value
  let changed = previous?.model !== currentModel || previous.rows.size !== railCells.size
  for (const [el, id] of railCells) {
    const rect = el.getBoundingClientRect()
    const geometry = {
      rightX: (rect.right - bRect.left) / scale,
      centerY: (rect.top + rect.height / 2 - bRect.top) / scale,
      height: rect.height / scale,
    }
    const old = previous?.rows.get(id)
    // 变换引入的浮点亚像素误差不触发路径重建。
    if (!old || Math.abs(old.rightX - geometry.rightX) > 0.01
      || Math.abs(old.centerY - geometry.centerY) > 0.01 || Math.abs(old.height - geometry.height) > 0.01) changed = true
    next.set(id, geometry)
  }
  if (changed) rowGeometry.value = {model: currentModel, rows: next}
}

const syncMetrics = (): void => {
  if (viewportEl.value) {
    const nextW = Math.floor(viewportEl.value.clientWidth)
    if (nextW > 0 && nextW !== viewportWidth.value) viewportWidth.value = nextW
    const nextSb = Math.max(0, viewportEl.value.offsetWidth - viewportEl.value.clientWidth)
    if (nextSb !== scrollbarWidth.value) scrollbarWidth.value = nextSb
  }
  if (headEl.value) {
    const nextHeadH = headEl.value.offsetHeight
    if (nextHeadH > 0 && nextHeadH !== headNaturalHeight.value) headNaturalHeight.value = nextHeadH
  }
  if (tableEl.value) {
    const nextH = tableEl.value.offsetHeight
    if (nextH > 0 && nextH !== tableNaturalHeight.value) tableNaturalHeight.value = nextH
  }
}

// 表体横向滚动时与顶部固定表头严格保持像素级水平同步。
const syncHeadScroll = (): void => {
  const head = headViewportEl.value
  const viewport = viewportEl.value
  if (head && viewport && head.scrollLeft !== viewport.scrollLeft) head.scrollLeft = viewport.scrollLeft
}

// =============== 数据列排序 ===============
// 拖动期间用位移预览落位，命中检测继续使用原始网格。松开时提交列顺序，滚动由表体同步至表头。
type ColumnDrop = {key: BusTableColumnKey; after: boolean}
type ColumnTrack = {key: BusTableColumnKey; width: number}
const draggedColumn = ref<BusTableColumnKey | null>(null)
const columnDrop = shallowRef<ColumnDrop | null>(null)
const columnTracks = shallowRef<ColumnTrack[]>([])
const previewColumnMotion = ref(false)
const committingColumns = ref(false)
const columnSettleAnimations = new Set<Animation>()
let columnDragX: number | null = null
let columnScrollFrame = 0

const columnHeadings = (): HTMLElement[] => Array.from(headEl.value?.querySelectorAll<HTMLElement>('[data-bus-column]') ?? [])
const columnMotionAllowed = (): boolean => !window.matchMedia('(prefers-reduced-motion: reduce)').matches
  && !shellEl.value?.closest('.ds-page-animations-off')
const measureColumnTracks = (): void => {
  columnTracks.value = columnHeadings().map((heading, index) => ({
    key: visibleColumnKeys.value[index], width: heading.getBoundingClientRect().width / props.zoom,
  }))
}

const getColumnDrop = (x: number): ColumnDrop | null => {
  const head = headEl.value
  if (!head) return null
  // 用未位移的轨道边界判断落点，指针停在边界时相邻列不会反复换位。
  let offset = (x - head.getBoundingClientRect().left) / props.zoom - model.value.railWidth
  if (offset < 0) return null
  for (const {key, width} of columnTracks.value) {
    if (offset < width) return key === draggedColumn.value ? null : {key, after: offset >= width / 2}
    offset -= width
  }
  return null
}

const columnPreviewStyles = computed<Partial<Record<BusTableColumnKey, CSSProperties>>>(() => {
  const source = draggedColumn.value
  if (!source) return {}
  const styles: Partial<Record<BusTableColumnKey, CSSProperties>> = {[source]: {opacity: 0.48}}
  if (!previewColumnMotion.value) return styles
  const target = columnDrop.value
  if (!target) return styles

  const widths = new Map<BusTableColumnKey, number>()
  const originalOffsets = new Map<BusTableColumnKey, number>()
  let originalLeft = 0
  for (const {key, width} of columnTracks.value) {
    widths.set(key, width)
    originalOffsets.set(key, originalLeft)
    originalLeft += width
  }
  let previewLeft = 0
  for (const key of moveBusColumn(visibleColumnKeys.value, source, target.key, target.after)) {
    const delta = previewLeft - (originalOffsets.get(key) ?? previewLeft)
    if (Math.abs(delta) > 0.5) styles[key] = {...styles[key], transform: `translateX(${delta}px)`}
    previewLeft += widths.get(key) ?? 0
  }
  return styles
})

const setColumnDrop = (next: ColumnDrop | null): void => {
  if (next?.key !== columnDrop.value?.key || next?.after !== columnDrop.value?.after) columnDrop.value = next
}

const scrollDuringColumnDrag = (): void => {
  columnScrollFrame = 0
  const viewport = viewportEl.value
  if (!viewport || columnDragX === null || viewport.scrollWidth <= viewport.clientWidth) return
  const x = columnDragX
  const left = viewport.getBoundingClientRect().left
  const right = left + viewport.clientWidth
  const edge = 28
  const speed = Math.max(0, x - right + edge) - Math.max(0, left + edge - x)
  if (!speed) return
  const previous = viewport.scrollLeft
  viewport.scrollLeft += Math.sign(speed) * Math.min(14, Math.ceil(Math.abs(speed) / 3))
  if (viewport.scrollLeft === previous) return
  syncHeadScroll()
  setColumnDrop(getColumnDrop(x))
  columnScrollFrame = window.requestAnimationFrame(scrollDuringColumnDrag)
}

const clearColumnDrop = (): void => {
  columnDrop.value = null
  columnDragX = null
  window.cancelAnimationFrame(columnScrollFrame)
  columnScrollFrame = 0
}

const endColumnDrag = (): void => {
  draggedColumn.value = null
  clearColumnDrop()
}

const cancelColumnSettle = (): void => {
  for (const animation of columnSettleAnimations) animation.cancel()
  columnSettleAnimations.clear()
}

const onColumnDragStart = (event: DragEvent, key: BusTableColumnKey): void => {
  if (!event.dataTransfer || visibleColumnKeys.value.length < 2) {
    event.preventDefault()
    return
  }
  cancelColumnSettle()
  rowMenuOpen.value = false
  measureColumnTracks()
  previewColumnMotion.value = columnMotionAllowed()
  const handle = (event.currentTarget as HTMLElement).querySelector<HTMLElement>('.col-handle')
  if (handle) event.dataTransfer.setDragImage(handle, 10, Math.round(handle.getBoundingClientRect().height / 2))
  event.dataTransfer.effectAllowed = 'move'
  event.dataTransfer.setData('application/x-dsbox-bus-column', key)
  draggedColumn.value = key
}

const onColumnDragOver = (event: DragEvent): void => {
  if (!draggedColumn.value) return
  event.preventDefault()
  if (event.dataTransfer) event.dataTransfer.dropEffect = 'move'
  setColumnDrop(getColumnDrop(event.clientX))
  columnDragX = event.clientX
  if (!columnScrollFrame) columnScrollFrame = window.requestAnimationFrame(scrollDuringColumnDrag)
}

const onColumnDragLeave = (event: DragEvent): void => {
  if (event.relatedTarget instanceof Node && headViewportEl.value?.contains(event.relatedTarget)) return
  clearColumnDrop()
}

// 只用表头位移量结算可见行。快速松手时从过渡中的真实位置继续，已到位的列无需再次移动。
const settleColumnDrop = (first: ReadonlyMap<string, number>): void => {
  const viewport = viewportEl.value
  const shell = shellEl.value
  if (!viewport || !shell || !columnMotionAllowed()) return
  const headings = columnHeadings()
  const offsets = new Map(headings.map(heading => {
    const key = heading.dataset.busColumn ?? ''
    const left = heading.getBoundingClientRect().left
    return [key, ((first.get(key) ?? left) - left) / props.zoom]
  }))
  if (![...offsets.values()].some(offset => Math.abs(offset) > 0.5)) return

  const frame = viewport.getBoundingClientRect()
  const rows = Array.from(bodyEl.value?.querySelectorAll<HTMLElement>('.bus-row') ?? []).filter(row => {
    const rect = row.getBoundingClientRect()
    return rect.bottom > frame.top && rect.top < frame.bottom
  })
  const cells = rows.flatMap(row => Array.from(row.querySelectorAll<HTMLElement>('[data-bus-column-cell]')))
  const easing = getComputedStyle(shell).getPropertyValue('--ease-out').trim()
  for (const cell of [...headings, ...cells]) {
    const offset = offsets.get(cell.dataset.busColumn ?? cell.dataset.busColumnCell ?? '') ?? 0
    if (Math.abs(offset) <= 0.5) continue
    const animation = cell.animate([{transform: `translateX(${offset}px)`}, {transform: 'translateX(0)'}], {duration: 180, easing})
    columnSettleAnimations.add(animation)
    animation.onfinish = () => { columnSettleAnimations.delete(animation) }
  }
}

const onColumnDrop = async (event: DragEvent): Promise<void> => {
  const source = draggedColumn.value
  if (!source) return
  event.preventDefault()
  const target = getColumnDrop(event.clientX)
  const order = target && moveBusColumn(props.columnOrder, source, target.key, target.after)
  if (!order || order.every((key, index) => key === props.columnOrder[index])) {
    endColumnDrag()
    return
  }

  const first = previewColumnMotion.value && columnMotionAllowed()
    ? new Map(columnHeadings().map(heading => [heading.dataset.busColumn ?? '', heading.getBoundingClientRect().left]))
    : null
  committingColumns.value = Boolean(first)
  endColumnDrag()
  emit('update:columnOrder', order)
  if (first) {
    await nextTick()
    settleColumnDrop(first)
    committingColumns.value = false
  }
}

const moveColumnByKey = async (source: BusTableColumnKey, step: -1 | 1): Promise<void> => {
  const target = visibleColumnKeys.value[visibleColumnKeys.value.indexOf(source) + step]
  if (!target) return
  cancelColumnSettle()
  emit('update:columnOrder', moveBusColumn(props.columnOrder, source, target, step > 0))
  await nextTick()
  const heading = headEl.value?.querySelector<HTMLElement>(`[data-bus-column="${source}"]`)
  const viewport = viewportEl.value
  if (!heading || !viewport) return
  heading.focus({preventScroll: true})
  const rect = heading.getBoundingClientRect()
  const left = viewport.getBoundingClientRect().left
  const offset = Math.min(0, rect.left - left) + Math.max(0, rect.right - left - viewport.clientWidth)
  if (offset) {
    viewport.scrollLeft += offset
    syncHeadScroll()
  }
}

let rafId = 0
let geometryDirty = false
let metricsDirty = false
let railCells = new Map<HTMLElement, string>()
let resizeObserver: ResizeObserver | null = null

// 一帧内合并表头高度、滚动条与行尺寸变化。纯平移或变换缩放不会重新扫描行。
const scheduleMeasure = (): void => {
  if (rafId || (!metricsDirty && !geometryDirty)) return
  rafId = window.requestAnimationFrame(() => {
    rafId = 0
    if (geometryDirty) measureRowGeometry()
    if (metricsDirty) {
      syncMetrics()
      syncHeadScroll()
    }
    geometryDirty = false
    metricsDirty = false
  })
}

const observeRailCells = (): void => {
  if (!resizeObserver) return
  const next = new Map<HTMLElement, string>()
  bodyEl.value?.querySelectorAll<HTMLElement>('[data-bus-rail-row]').forEach(el => {
    const id = el.dataset.busRailRow
    if (!id) return
    next.set(el, id)
    if (!railCells.has(el)) resizeObserver?.observe(el)
  })
  for (const el of railCells.keys()) {
    if (!next.has(el)) resizeObserver.unobserve(el)
  }
  railCells = next
  geometryDirty = true
  scheduleMeasure()
}

// =============== 整体缩放与滚轮交互（长按 Alt / Ctrl + 滚轮缩放，Shift + 滚轮横向滚动） ===============
let altUsedForWheel = false
const normalizeWheelDeltaY = (event: WheelEvent, pageHeight: number): number => {
  if (event.deltaMode === 1) return event.deltaY * 18
  if (event.deltaMode === 2) return event.deltaY * Math.max(240, pageHeight * 0.8)
  return event.deltaY
}

const onShellWheel = (event: WheelEvent): void => {
  const vp = viewportEl.value
  if (!vp) return

  // 长按 Alt 或 Ctrl/Meta + 滚轮：以鼠标所在内容点为锚点等比缩放整张总线量化表（表头与表体同步缩放）。
  if (event.altKey || event.ctrlKey || event.metaKey) {
    event.preventDefault()
    if (event.altKey) altUsedForWheel = true
    const rawDelta = normalizeWheelDeltaY(event, event.deltaMode === 2 ? vp.clientHeight : 0)
    if (!rawDelta) return
    const clampedDelta = Math.max(-180, Math.min(180, rawDelta))
    const oldZoom = props.zoom || 1
    let nextZoom = Math.min(BUS_ZOOM_MAX, Math.max(BUS_ZOOM_MIN, oldZoom * Math.exp(-clampedDelta * 0.001)))
    if (oldZoom !== 1 && ((oldZoom < 1 && nextZoom > 1) || (oldZoom > 1 && nextZoom < 1) || Math.abs(nextZoom - 1) <= 0.022)) {
      nextZoom = 1
    }
    nextZoom = Math.round(nextZoom * 100) / 100
    if (nextZoom === oldZoom) return

    const rect = vp.getBoundingClientRect()
    const relX = event.clientX - rect.left
    const relY = Math.max(0, event.clientY - rect.top)
    const contentX = (vp.scrollLeft + relX) / oldZoom
    const contentY = (vp.scrollTop + relY) / oldZoom

    emit('update:zoom', nextZoom)
    void nextTick(() => {
      if (!viewportEl.value) return
      viewportEl.value.scrollLeft = Math.max(0, contentX * nextZoom - relX)
      viewportEl.value.scrollTop = Math.max(0, contentY * nextZoom - relY)
      syncHeadScroll()
    })
    return
  }

  // Shift + 滚轮：将纵向滚轮转为横向滚动，方便放大后浏览右侧列。
  if (event.shiftKey && Math.abs(event.deltaY) > Math.abs(event.deltaX) && vp.scrollWidth > vp.clientWidth) {
    event.preventDefault()
    vp.scrollLeft += normalizeWheelDeltaY(event, event.deltaMode === 2 ? vp.clientHeight : 0)
    syncHeadScroll()
    return
  }

  // 光标位于顶部固定表头区滚动滚轮时，平滑透传给下方表体滚动容器。
  if (headViewportEl.value && event.target instanceof Node && headViewportEl.value.contains(event.target)) {
    const dy = normalizeWheelDeltaY(event, event.deltaMode === 2 ? vp.clientHeight : 0)
    if (dy) {
      vp.scrollTop += dy
      event.preventDefault()
    }
  }
}

const onWindowKeyUp = (event: KeyboardEvent): void => {
  if (event.key === 'Alt' && altUsedForWheel) {
    event.preventDefault()
    altUsedForWheel = false
  }
}

onMounted(() => {
  resizeObserver = new ResizeObserver(entries => {
    for (const {target, contentRect} of entries) {
      if (target instanceof HTMLElement && railCells.has(target)) geometryDirty = true
      else if (target === viewportEl.value
        || (target === headEl.value && Math.round(contentRect.height) !== headNaturalHeight.value)
        || (target === tableEl.value && Math.round(contentRect.height) !== tableNaturalHeight.value)) metricsDirty = true
    }
    scheduleMeasure()
  })
  if (viewportEl.value) resizeObserver.observe(viewportEl.value)
  if (headEl.value) resizeObserver.observe(headEl.value)
  if (tableEl.value) resizeObserver.observe(tableEl.value)
  shellEl.value?.addEventListener('wheel', onShellWheel, {passive: false})
  viewportEl.value?.addEventListener('scroll', syncHeadScroll, {passive: true})
  window.addEventListener('keyup', onWindowKeyUp)
  metricsDirty = true
  observeRailCells()
})
onBeforeUnmount(() => {
  endColumnDrag()
  cancelColumnSettle()
  window.cancelAnimationFrame(rafId)
  resizeObserver?.disconnect()
  shellEl.value?.removeEventListener('wheel', onShellWheel)
  viewportEl.value?.removeEventListener('scroll', syncHeadScroll)
  window.removeEventListener('keyup', onWindowKeyUp)
})

// 替换图模型时行可能仅重排、尺寸不变，需要在 Vue 更新行节点后重新测量。
watch([model, bodyEl], observeRailCells, {flush: 'post'})
watch(gridTemplateColumns, () => {
  geometryDirty = true
  scheduleMeasure()
}, {flush: 'post'})
watch([gridTemplateColumns, viewportWidth, () => props.zoom], () => {
  if (draggedColumn.value) measureColumnTracks()
}, {flush: 'post'})

// 预览选中建筑时，把对应产线行平滑滚入可视区中央。
const scrollToProduction = (productionIndex: number): void => {
  const rowEl = bodyEl.value?.querySelector<HTMLElement>(`[data-production-row="${productionIndex}"]`)
  rowEl?.scrollIntoView({block: 'center', behavior: 'smooth'})
}

const scrollToTop = (): void => {
  viewportEl.value?.scrollTo({top: 0, behavior: 'smooth'})
}

defineExpose({scrollToTop, scrollToProduction})
</script>

<template>
  <!-- ~ 总线量化表视图 -->
  <!-- * 说明：所有外部供给/无上游输入顶置在左上轨道表头并垂直下垂主干总线；表体为异星工厂风格的列对齐量化表 -->
  <!-- * 交互：点击左上源头块或表体行高亮上下游流向并联动右侧检查器与预览；线路按对应物品图标主色自动着色，支持列显隐、行内切配方/设备/喷涂与右键扩展 -->
  <!-- * 依赖：同一份 buildFlowGraph 规范物料图与 FactoryNodeContext 回调，与节点流图 100% 功能一致 -->
  <!-- * 边界：仅有原输入草稿时顶部显示源头块并给出扩展提示；多入边在行左缘自动垂直分离避免重叠 -->
  <div ref="shellEl" class="bus-shell" :class="{'is-committing-columns': committingColumns}" @click="emit('select', null)">
    <!-- 顶部固定表头区：外部供给源头方框 + 数据列名始终钉在工具栏下方，不随纵向滚动移位或被下方行穿透 -->
    <div
      ref="headViewportEl"
      class="bus-head-viewport"
      :style="scrollbarWidth ? {paddingRight: `${scrollbarWidth}px`} : undefined"
      @dragenter="onColumnDragOver"
      @dragover="onColumnDragOver"
      @dragleave="onColumnDragLeave"
      @drop="onColumnDrop"
    >
      <div class="bus-head-sizer" :style="headSizerStyle">
        <header
          ref="headEl"
          class="bus-head"
          :class="{'is-scaled': isScaled, 'is-reordering-columns': draggedColumn !== null}"
          :style="[tableStyle, {gridTemplateColumns}]"
          @click.stop
        >
        <div class="bus-head-rail">
          <div
            v-for="source in sourceDisplays"
            :key="source.track.node.id"
            v-memo="[source, selectedNode === source.track.node.id, relation?.upNodes.has(source.track.node.id), isNodeDimmed(source.track.node.id, source.zone?.key), context.locked]"
            class="src-box"
            :class="{
              'is-selected': selectedNode === source.track.node.id,
              'is-up': relation?.upNodes.has(source.track.node.id),
              'is-dimmed': isNodeDimmed(source.track.node.id, source.zone?.key),
              'is-fixed': Boolean(source.track.node.data.fixedSupply),
              'is-seed': Boolean(source.track.node.data.isSeedInput),
            }"
            :style="source.style"
            :title="source.tooltip"
            @click.stop="onSelectNode(source.track.node)"
            @mouseenter="hoveredNodeId = source.track.node.id"
            @mouseleave="hoveredNodeId = null"
            @contextmenu.stop="e => onContextMenu(source.track.node, e)"
          >
            <i v-if="source.badge" class="src-badge" :class="source.badge.tone">
              {{ source.badge.text }}
            </i>
            <!-- 悬停/选中时上方浮现轻量快捷操作条 -->
            <div class="src-quick" @click.stop>
              <template v-if="source.track.node.data.isSeedInput && source.track.node.data.fixedSupply">
                <button
                  type="button"
                  class="src-qbtn"
                  :disabled="context.locked"
                  @click="context.updateSeedInput(source.track.node.data.itemId, {mode: source.track.node.data.fixedSupply!.mode === 'exact' ? 'cap' : 'exact'})"
                >{{ source.track.node.data.fixedSupply.mode === 'exact' ? '配额' : '吃满' }}</button>
                <button type="button" class="src-qbtn is-danger" :disabled="context.locked" title="移除原输入起点" @click="context.removeSeedInput(source.track.node.data.itemId)">删</button>
              </template>
              <template v-else-if="source.track.node.data.fixedSupply">
                <button
                  type="button"
                  class="src-qbtn"
                  :disabled="context.locked"
                  @click="context.setFixedSupply(source.track.node.data.itemId, source.track.node.data.fixedSupply!.ratePerMinute, source.track.node.data.fixedSupply!.mode === 'exact' ? 'cap' : 'exact', source.track.node.data.fixedSupply!.rateExact)"
                >{{ source.track.node.data.fixedSupply.mode === 'exact' ? '配额' : '吃满' }}</button>
                <button type="button" class="src-qbtn" :disabled="context.locked" title="解除定量约束" @click="context.removeFixedSupply(source.track.node.data.itemId)">解</button>
              </template>
              <template v-else>
                <button type="button" class="src-qbtn" :disabled="context.locked" title="锁定为定量原输入" @click="onLockSourceExact(source.track.node.data)">锁</button>
                <button v-if="source.external" type="button" class="src-qbtn" :disabled="context.locked" title="恢复本地生产" @click="context.setExternal(source.track.node.data.itemId, false)">本地</button>
              </template>
              <button type="button" class="src-qbtn is-plus" :disabled="context.locked" title="打开向后扩展面板" @click="e => onOpenExtend(source.track.node, e)">+</button>
            </div>

            <ItemIcon :name="source.track.node.data.title" :size="16" />
            <span class="src-name">{{ source.track.node.data.title }}</span>
            <span class="src-rate type-display">{{ source.rate }}</span>
            <i v-if="source.track.edges.length" class="src-stem" />
          </div>
          <span v-if="model.midCols > 0" class="rail-caption">中间流</span>
          <span v-else-if="!model.sourceTracks.length" class="rail-caption">流向轨</span>
        </div>

        <div
          v-for="key in visibleColumnKeys"
          :key="key"
          class="bus-head-col"
          :class="{
            'is-right': BUS_TABLE_COLUMNS[key].alignRight,
            'is-dragging': draggedColumn === key,
            'drop-before': columnDrop?.key === key && !columnDrop.after,
            'drop-after': columnDrop?.key === key && columnDrop.after,
          }"
          :style="columnPreviewStyles[key]"
          :data-bus-column="key"
          :draggable="visibleColumnKeys.length > 1"
          :tabindex="visibleColumnKeys.length > 1 ? 0 : undefined"
          :title="visibleColumnKeys.length > 1 ? `${BUS_TABLE_COLUMNS[key].label} · 拖动或按左右方向键调整列顺序` : BUS_TABLE_COLUMNS[key].label"
          :aria-label="BUS_TABLE_COLUMNS[key].label"
          :aria-keyshortcuts="visibleColumnKeys.length > 1 ? 'ArrowLeft ArrowRight' : undefined"
          @dragstart="onColumnDragStart($event, key)"
          @dragend="endColumnDrag"
          @keydown.left.self.prevent="moveColumnByKey(key, -1)"
          @keydown.right.self.prevent="moveColumnByKey(key, 1)"
        >
          <span class="col-handle">
            <GripVertical v-if="visibleColumnKeys.length > 1" :size="11" class="col-grip" aria-hidden="true" />
            <span class="col-label">{{ BUS_TABLE_COLUMNS[key].label }}</span>
          </span>
          <button
            v-if="key !== 'item'"
            type="button"
            class="col-hide-btn"
            :title="`隐藏「${BUS_TABLE_COLUMNS[key].label}」列`"
            :aria-label="`隐藏「${BUS_TABLE_COLUMNS[key].label}」列`"
            @click="emit('hide-column', key)"
          ><EyeOff :size="11" /></button>
        </div>
        </header>
      </div>
    </div>

    <!-- 下方独立滚动表体：纵向滚动仅作用于表体行，横向滚动实时同步顶部固定表头 -->
    <div ref="viewportEl" class="bus-viewport">
      <div class="bus-zoom-sizer" :style="bodySizerStyle">
        <div
          ref="tableEl"
          class="bus-table"
          :class="{'is-scaled': isScaled}"
          :style="tableStyle"
        >
          <!-- 表体：仅保留产线、交付目标与持续过剩行 + 覆盖式 SVG 轨道层 -->
          <div v-if="model.bodyRows.length" ref="bodyEl" class="bus-body">
        <!-- SVG 只更新属性发生变化的图元，保留原有淡入与高亮虚线动画。 -->
        <svg
          v-if="svgScene"
          v-memo="[svgScene]"
          class="bus-svg"
          aria-hidden="true"
        >
          <path v-for="item in svgScene.halos" :key="item.key" v-memo="[item.d, item.width]" :d="item.d" class="wire-halo" :stroke-width="item.width" />
          <path
            v-for="item in svgScene.trunks"
            :key="item.key"
            v-memo="[item.d, item.width, item.tone, item.cycle, item.color]"
            :d="item.d"
            class="wire"
            :class="[`is-${item.tone}`, {'is-cycle': item.cycle}]"
            :stroke-width="item.width"
            :style="item.color ? {stroke: item.color} : undefined"
          />
          <path
            v-for="item in svgScene.branches"
            :key="item.key"
            v-memo="[item.d, item.width, item.tone, item.cycle, item.color]"
            :d="item.d"
            class="wire"
            :class="[`is-${item.tone}`, {'is-cycle': item.cycle}]"
            :stroke-width="item.width"
            :style="item.color ? {stroke: item.color} : undefined"
          />
          <circle
            v-for="dot in svgScene.dots"
            :key="dot.key"
            v-memo="[dot.cx, dot.cy, dot.r, dot.tone, dot.color]"
            :cx="dot.cx"
            :cy="dot.cy"
            :r="dot.r"
            class="wire-dot"
            :class="`is-${dot.tone}`"
            :style="dot.color ? {fill: dot.color} : undefined"
          />
          <polygon
            v-for="arrow in svgScene.arrows"
            :key="arrow.key"
            v-memo="[arrow.points, arrow.tone, arrow.color]"
            :points="arrow.points"
            class="wire-dot"
            :class="`is-${arrow.tone}`"
            :style="arrow.color ? {fill: arrow.color} : undefined"
          />
          <text
            v-for="lbl in svgScene.labels"
            :key="lbl.key"
            v-memo="[lbl.x, lbl.y, lbl.text, lbl.tone, lbl.color]"
            :x="lbl.x"
            :y="lbl.y"
            text-anchor="start"
            class="wire-lbl type-display"
            :class="`is-${lbl.tone}`"
            :style="lbl.color ? {fill: lbl.color} : undefined"
          >{{ lbl.text }}</text>
        </svg>

        <div
          v-for="row in rowDisplays"
          :key="row.node.id"
          v-memo="[row, visibleColumnKeys, gridTemplateColumns, columnPreviewStyles, selectedNode === row.node.id, isNodeDimmed(row.node.id, row.zone?.key), context.activeMenuNodeId === row.node.id, context.locked, context.canRemoveTarget]"
          class="bus-row"
          :class="[
            `is-${row.node.data.kind}`,
            {
              'is-selected': selectedNode === row.node.id,
              'is-dimmed': isNodeDimmed(row.node.id, row.zone?.key),
              'is-open': context.activeMenuNodeId === row.node.id,
            },
          ]"
          :style="[
            {gridTemplateColumns},
            row.zone ? {'--row-zone': row.zone.color} : undefined,
          ]"
          :data-production-row="row.node.data.productionIndex"
          @click.stop="onSelectNode(row.node)"
          @mouseenter="hoveredNodeId = row.node.id"
          @mouseleave="hoveredNodeId = null"
          @contextmenu.stop="e => onContextMenu(row.node, e)"
        >
          <!-- 左侧流向轨占位格 -->
          <div class="bus-cell is-rail" :data-bus-rail-row="row.node.id" />

          <!-- 按表头顺序挂载单元格，保持视觉顺序与键盘焦点顺序一致。 -->
          <template v-for="key in visibleColumnKeys" :key="key">
          <!-- 核心列：产物 / 配方 -->
          <div v-if="key === 'item'" class="bus-cell is-item" :data-bus-column-cell="key" :style="columnPreviewStyles[key]">
            <span v-if="row.zone" class="row-zone-bar" :title="row.zone.label" />
            <span class="row-icon"><ItemIcon :name="row.node.data.title" :size="22" /></span>
            <div class="row-title-wrap">
              <div class="row-title-top">
                <button v-if="row.canSwitchRecipe" type="button" class="row-title-pick bus-menu-trigger" :disabled="context.locked" :title="`切换 ${row.node.data.title} 配方`" @click.stop="openRowMenu(row.node.id, 'recipe', $event)">
                  <strong>{{ row.title }}</strong>
                  <ChevronDown :size="11" />
                </button>
                <strong v-else class="row-title-text" :title="row.title">{{ row.title }}</strong>

                <span v-if="row.badge" class="row-tag" :class="row.badge.tone">{{ row.badge.text }}</span>
                <span
                  v-for="tb in row.tierBadges"
                  :key="tb.shortLabel"
                  class="row-tag type-display"
                  :class="`is-${tb.tone}`"
                  :title="tb.fullLabel"
                >{{ tb.shortLabel }}</span>
                <span
                  v-if="row.recycle"
                  class="row-tag is-recycle"
                  :title="`本地自回流：${row.recycle}`"
                ><RefreshCw :size="9" />自回流</span>
              </div>
              <span class="row-sub" :title="`输入：${row.input}`">
                <template v-if="row.node.data.recipeName && row.node.data.recipeName !== row.node.data.title">主产 {{ row.node.data.title }} · </template>{{ row.input }}
              </span>
            </div>
          </div>

          <!-- 可选列：速率 / 带数 -->
          <div v-else-if="key === 'rate'" class="bus-cell is-rate" :data-bus-column-cell="key" :style="columnPreviewStyles[key]">
            <template v-if="row.node.data.kind === 'target' && row.node.data.hasExplicitTarget">
              <div class="inline-rate-wrap" @click.stop>
                <n-input-number
                  size="tiny"
                  class="bus-rate-input"
                  :value="row.node.data.expectedRate"
                  :min="0.000001"
                  :max="1000000000"
                  :show-button="false"
                  :disabled="context.locked"
                  aria-label="期望目标产量"
                  @update:value="val => val && context.setTargetRate(row.node.data.itemId, val)"
                />
              </div>
              <span class="rate-sub type-display">/min · {{ row.beltCount }} 带</span>
            </template>
            <template v-else>
              <span class="rate-now type-display" :title="row.rateTooltip">
                {{ row.rate }}<small>/m</small>
              </span>
              <span class="rate-sub type-display">
                <template v-if="row.node.data.kind === 'production' && row.node.data.capacity">满 {{ row.fullRate }} · </template>{{ row.beltCount }} 带
              </span>
            </template>
          </div>

          <!-- 可选列：生产设备（图标 × 数量） -->
          <div v-else-if="key === 'machine'" class="bus-cell is-machine" :data-bus-column-cell="key" :style="columnPreviewStyles[key]">
            <template v-if="row.node.data.kind === 'production' && row.node.data.production">
              <button v-if="row.canSwitchMachine"
                type="button"
                class="cell-pick bus-menu-trigger is-icon-qty"
                :disabled="context.locked"
                :title="`${row.machineName} × ${row.node.data.production.machineCount} · 点击切换生产设备`"
                @click.stop="openRowMenu(row.node.id, 'machine', $event)"
              >
                <ItemIcon :name="row.machineName" :size="20" />
                <template v-if="!row.node.data.pinnedRecipe">
                  <span class="qty-mul">×</span>
                  <b class="type-display">{{ row.node.data.production.machineCount }}</b>
                </template>
                <ChevronDown :size="10" class="chev" />
              </button>
              <span
                v-else
                class="cell-static is-icon-qty"
                :title="`${row.machineName} × ${row.node.data.production.machineCount}`"
              >
                <ItemIcon :name="row.machineName" :size="20" />
                <template v-if="!row.node.data.pinnedRecipe">
                  <span class="qty-mul">×</span>
                  <b class="type-display">{{ row.node.data.production.machineCount }}</b>
                </template>
              </span>

              <div v-if="row.node.data.pinnedRecipe" class="pin-inline" @click.stop>
                <span class="qty-mul">×</span>
                <n-input-number
                  size="tiny"
                  class="pin-input"
                  :value="row.node.data.pinnedRecipe.machineCount ?? row.node.data.production.machineCount"
                  :min="1"
                  :max="1000000"
                  :precision="0"
                  :show-button="false"
                  :disabled="context.locked"
                  aria-label="锁定整数台数"
                  @update:value="val => val && context.updatePinnedRecipe(row.node.data.production!.recipeId, val)"
                />
              </div>
            </template>
            <span v-else class="cell-muted">{{ row.node.data.kind === 'target' ? '交付终点' : '持续过剩' }}</span>
          </div>

          <!-- 可选列：增产喷涂（图标 + 模式 × 点数） -->
          <div v-else-if="key === 'spray'" class="bus-cell is-spray" :data-bus-column-cell="key" :style="columnPreviewStyles[key]">
            <template v-if="row.spray">
              <button
                type="button"
                class="cell-pick bus-menu-trigger is-icon-qty"
                :class="row.spray.mode > 0 ? 'is-on' : 'is-spray-off'"
                :disabled="context.locked"
                :title="`${row.spray.label} · 点击切换喷涂模式`"
                @click.stop="openRowMenu(row.node.id, 'spray', $event)"
              >
                <ItemIcon :name="row.spray.icon" :size="20" />
                <span v-if="row.spray.shortText" class="spray-tag">{{ row.spray.shortText }}</span>
                <ChevronDown :size="10" class="chev" />
              </button>

              <button v-if="row.spray.showPoints"
                type="button"
                class="cell-pick bus-menu-trigger is-on is-compact is-icon-qty"
                :disabled="context.locked"
                :title="`增产点数：${row.spray.pointLabel} · 点击切换点数`"
                @click.stop="openRowMenu(row.node.id, 'points', $event)"
              >
                <span class="qty-mul">×</span>
                <b class="type-display">{{ row.spray.points }}</b>
              </button>
            </template>
            <span v-else class="cell-muted">—</span>
          </div>

          <!-- 可选列：负载与功耗 -->
          <div v-else-if="key === 'load'" class="bus-cell is-load" :data-bus-column-cell="key" :style="columnPreviewStyles[key]">
            <template v-if="row.node.data.kind === 'production' && row.node.data.production">
              <div class="load-top">
                <strong class="type-display" :title="row.powerTooltip">
                  {{ row.power }} MW
                </strong>
                <span class="type-display">
                  <em v-if="row.spare">余 {{ row.spare }}</em>
                  <template v-else>{{ row.loadPercent }}%</template>
                </span>
              </div>
              <div class="load-bar" :title="row.loadTitle">
                <i v-if="row.spare" class="load-spare" />
                <i class="load-fill" :style="row.loadFill" />
              </div>
            </template>
            <span v-else class="cell-muted">—</span>
          </div>

          <!-- 可选列：操作 -->
          <div v-else class="bus-cell is-ops" :data-bus-column-cell="key" :style="columnPreviewStyles[key]" @click.stop>
            <template v-if="row.node.data.kind === 'production' && row.node.data.production">
              <button
                type="button"
                class="op-btn"
                :class="{'is-on': Boolean(row.node.data.pinnedRecipe)}"
                :disabled="context.locked"
                :title="row.node.data.pinnedRecipe ? '取消台数锁定' : `锁定当前 ${row.node.data.production.machineCount} 台满负荷`"
                @click="onTogglePin(row.node.data)"
              ><Unlock v-if="row.node.data.pinnedRecipe" :size="11" /><Lock v-else :size="11" /></button>
              <button
                type="button"
                class="op-btn"
                :class="{'is-on': row.isTarget}"
                :disabled="context.locked"
                :title="`将 ${row.node.data.title} 设为交付目标`"
                @click="onAddAsTarget(row.node.data)"
              ><Crosshair :size="11" /></button>
              <button
                v-if="row.node.data.isExtension"
                type="button"
                class="op-btn is-danger"
                :disabled="context.locked"
                title="移除此扩展产线"
                @click="context.removeExtension(row.node.data.production!.recipeId)"
              ><Trash2 :size="11" /></button>
              <button
                v-else
                type="button"
                class="op-btn"
                :disabled="context.locked"
                title="改为外部供应（移至左上源头区）"
                @click="context.setExternal(row.node.data.itemId, true)"
              ><PackageOpen :size="11" /></button>
            </template>

            <template v-else-if="row.node.data.kind === 'target'">
              <button
                v-if="row.node.data.derivedTarget && !row.node.data.hasExplicitTarget"
                type="button"
                class="op-btn"
                :disabled="context.locked"
                title="转为显式交付目标"
                @click="context.promoteDerivedTarget(row.node.data.itemId)"
              ><Crosshair :size="11" /></button>
              <button
                type="button"
                class="op-btn"
                :disabled="context.locked"
                title="截断上游转为原输入起点"
                @click="context.convertTargetToSeedInput(row.node.data.itemId)"
              ><PackageOpen :size="11" /></button>
              <button
                v-if="row.node.data.hasExplicitTarget && context.canRemoveTarget"
                type="button"
                class="op-btn is-danger"
                :disabled="context.locked"
                title="移除交付目标"
                @click="context.removeTarget(row.node.data.itemId)"
              ><Trash2 :size="11" /></button>
            </template>

            <template v-else-if="row.node.data.kind === 'leftover'">
              <button
                type="button"
                class="op-btn"
                :disabled="context.locked"
                title="列为交付目标"
                @click="onAddAsTarget(row.node.data)"
              ><Crosshair :size="11" /></button>
            </template>

            <button
              type="button"
              class="op-btn is-plus"
              :disabled="context.locked"
              :title="`${row.node.data.title} 向后扩展配方`"
              :aria-label="`${row.node.data.title} 向后扩展配方`"
              @click="e => onOpenExtend(row.node, e)"
            ><Plus :size="12" /></button>
          </div>
          </template>
        </div>
      </div>

      <!-- 仅有草稿原输入起点时的轻量空体引导 -->
      <div v-else-if="model.sourceTracks.length" class="bus-seed-hint">
        <p>已添加 {{ model.sourceTracks.length }} 个顶置原输入起点，悬停左上源头方框点击「+」或右键即可向后扩展下游产线。</p>
      </div>
        </div>
      </div>
    </div>

    <!-- 浮层跟随真实按钮盒，代理锚点不占位也不截获鼠标事件。 -->
    <Teleport v-if="rowMenu" :to="rowMenu.anchor">
      <n-dropdown
        :key="`${rowMenu.id}:${rowMenu.kind}`"
        v-model:show="rowMenuOpen"
        trigger="manual"
        size="small"
        :disabled="context.locked"
        :options="rowMenuOptions"
        :on-clickoutside="closeRowMenuOutside"
        @select="selectRowOption"
      >
        <span class="bus-menu-anchor" aria-hidden="true" />
      </n-dropdown>
    </Teleport>
  </div>
</template>

<style scoped lang="scss">
// =============== 总线量化表外壳（固定顶栏表头 + 独立滚动态表体） ===============
.bus-shell {
  --ease-out: cubic-bezier(0.23, 1, 0.32, 1);
  --bus-line: color-mix(in srgb, var(--ds-text-primary) 26%, transparent);
  --bus-line-source: color-mix(in srgb, var(--ds-success) 56%, transparent);
  --bus-line-halo: var(--ds-bg-panel);
  position: relative;
  display: flex;
  width: 100%;
  height: 100%;
  flex-direction: column;
  padding-top: var(--flow-top-inset, 44px);
  box-sizing: border-box;
  background: var(--ds-bg-panel);
}
.bus-shell.has-zones {
  padding-top: var(--flow-top-inset, 70px);
}

.bus-head-viewport {
  position: relative;
  z-index: 4;
  flex: 0 0 auto;
  overflow: hidden;
  box-sizing: border-box;
  border-top: 1px solid var(--ds-border-subtle);
  border-bottom: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel);
}

.bus-head-sizer {
  position: relative;
}

.bus-viewport {
  position: relative;
  min-height: 0;
  flex: 1;
  overflow: auto;
  box-sizing: border-box;
  background: var(--ds-bg-panel);
}

.bus-zoom-sizer {
  position: relative;
}

.bus-table {
  position: relative;
  min-height: calc(100% - 2px);
  transform-origin: 0 0;
  background: var(--ds-bg-panel);
}
.bus-table.is-scaled {
  position: absolute;
  top: 0;
  left: 0;
  min-height: 0;
}

// =============== 固定一体表头（左侧顶置外部供给方框 + 右侧列名） ===============
.bus-head {
  position: relative;
  display: grid;
  align-items: stretch;
  transform-origin: 0 0;
  background: var(--ds-bg-panel);
}
.bus-head.is-scaled {
  position: absolute;
  top: 0;
  left: 0;
}

// 预览位移期间由表头容器接收拖放，经过鼠标下方的列不改变浏览器的落点目标。
.bus-head.is-reordering-columns > *,
.bus-head.is-reordering-columns .src-box .src-quick { pointer-events: none; }

.bus-head-rail {
  position: relative;
  min-height: 80px;
  border-right: 1px solid var(--ds-border-subtle);
}

.rail-caption {
  position: absolute;
  right: 6px;
  bottom: 6px;
  color: var(--ds-text-muted);
  font-size: 10px;
  pointer-events: none;
}

.src-box {
  --chamfer: 6px;
  position: absolute;
  bottom: 9px;
  transform: translateX(-50%);
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 1px;
  padding: 5px 2px 4px;
  cursor: pointer;
  isolation: isolate;
  transition: transform 140ms ease, opacity 140ms ease;
}
.src-box::before,
.src-box::after {
  content: '';
  position: absolute;
  z-index: -1;
  clip-path: polygon(0 0, calc(100% - var(--chamfer)) 0, 100% var(--chamfer), 100% 100%, var(--chamfer) 100%, 0 calc(100% - var(--chamfer)));
}
.src-box::before {
  inset: 0;
  background: color-mix(in srgb, var(--src-wire-color, var(--ds-success)) 64%, var(--ds-border-default));
  transition: background-color 140ms ease;
}
.src-box::after {
  inset: 1px;
  background: var(--ds-bg-panel-elevated);
}
.src-box:hover { transform: translateX(-50%) translateY(-2px); }
.src-box:hover::before,
.src-box.is-up::before { background: var(--src-wire-color, var(--ds-success)); }
.src-box.is-selected::before { background: var(--src-wire-color, var(--ds-brand)); }
.src-box.is-selected::after { background: color-mix(in srgb, var(--ds-bg-panel-elevated) 92%, var(--src-wire-color, var(--ds-brand))); }
.src-box.is-dimmed { opacity: 0.28; }

.src-badge {
  position: absolute;
  top: -4px;
  left: -3px;
  display: grid;
  width: 14px;
  height: 14px;
  place-items: center;
  border-radius: 2px;
  background: var(--ds-brand);
  color: var(--ds-brand-contrast-text);
  font-size: 8.5px;
  font-style: normal;
  font-weight: 700;
}
.src-badge.is-success { background: var(--ds-success); color: #fff; }
.src-badge.is-warning { background: var(--ds-warning); color: #fff; }
.src-badge.is-muted { background: var(--ds-text-muted); color: var(--ds-bg-panel-elevated); }

.src-name {
  max-width: calc(100% - 4px);
  overflow: hidden;
  color: var(--ds-text-primary);
  font-size: 9.5px;
  font-weight: 600;
  line-height: 1.15;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.src-rate {
  color: var(--ds-success);
  font-size: 9.5px;
  font-weight: 700;
  line-height: 1.1;
}
.src-box.is-fixed .src-rate { color: var(--ds-brand); }

.src-stem {
  position: absolute;
  bottom: -10px;
  left: 50%;
  width: 2px;
  height: 10px;
  transform: translateX(-50%);
  background: var(--src-wire-color, var(--bus-line-source));
  opacity: 0.72;
  pointer-events: none;
  transition: opacity 140ms ease, background-color 140ms ease;
}
.src-box:hover .src-stem,
.src-box.is-selected .src-stem,
.src-box.is-up .src-stem { opacity: 1; }

.src-quick {
  position: absolute;
  top: -19px;
  left: 50%;
  z-index: 6;
  display: flex;
  gap: 2px;
  transform: translateX(-50%);
  opacity: 0;
  pointer-events: none;
  white-space: nowrap;
  transition: opacity 120ms ease;
}
.src-box:hover .src-quick,
.src-box.is-selected .src-quick {
  opacity: 1;
  pointer-events: auto;
}
.src-qbtn {
  height: 16px;
  padding: 0 4px;
  border: 1px solid var(--ds-border-default);
  border-radius: 2px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-secondary);
  font-size: 9.5px;
  line-height: 14px;
  cursor: pointer;
}
.src-qbtn:hover:not(:disabled) { border-color: var(--ds-brand); color: var(--ds-brand); }
.src-qbtn.is-danger:hover:not(:disabled) { border-color: var(--ds-error); color: var(--ds-error); }
.src-qbtn.is-plus { color: var(--ds-brand); font-weight: 700; }
.src-qbtn:disabled { opacity: 0.4; cursor: not-allowed; }

.bus-head-col {
  position: relative;
  display: flex;
  min-width: 0;
  align-items: flex-end;
  gap: 4px;
  padding: 0 6px 5px;
  color: var(--ds-text-muted);
  font-size: 11px;
  font-weight: 600;
  white-space: nowrap;
}
.bus-head-col.is-right { justify-content: flex-end; }
.bus-head-col[draggable='true'] { cursor: grab; user-select: none; }
.bus-head-col.is-dragging { cursor: grabbing; }
.bus-head-col:focus-visible { outline: 1px solid var(--ds-brand); outline-offset: -2px; }
.bus-head-col.drop-before::after,
.bus-head-col.drop-after::after {
  position: absolute;
  inset-block: 0;
  width: 2px;
  background: var(--ds-brand);
  pointer-events: none;
  content: '';
}
.bus-head-col.drop-before::after { left: 0; }
.bus-head-col.drop-after::after { right: 0; }
.col-handle {
  display: inline-flex;
  min-width: 0;
  height: 22px;
  align-items: center;
  gap: 2px;
  padding: 0 3px;
  border: 1px solid transparent;
  border-radius: 4px;
}
.col-grip { flex: 0 0 auto; opacity: 0.62; }
.col-label { overflow: hidden; text-overflow: ellipsis; }
@media (hover: hover) and (pointer: fine) {
  .bus-head-col[draggable='true']:hover .col-handle {
    border-color: var(--ds-border-default);
    background: var(--ds-bg-panel-elevated);
    color: var(--ds-text-primary);
  }
}

// 数据列只过渡位移和提起时的透明度，行本身和左侧轨道仍使用原始网格。
:is([data-bus-column], [data-bus-column-cell]) {
  transition: transform 180ms var(--ease-out), opacity 120ms var(--ease-out);
}
.is-committing-columns :is([data-bus-column], [data-bus-column-cell]) { transition-property: opacity; }
@media (prefers-reduced-motion: reduce) {
  :is([data-bus-column], [data-bus-column-cell]) {
    transform: none !important;
    transition-property: opacity;
  }
}
:global(.ds-page-animations-off .bus-shell :is([data-bus-column], [data-bus-column-cell])) {
  transform: none !important;
  transition: none;
}

.col-hide-btn {
  position: absolute;
  top: 6px;
  right: 6px;
  display: inline-flex;
  width: 18px;
  height: 18px;
  align-items: center;
  justify-content: center;
  border: 0;
  border-radius: 2px;
  background: transparent;
  color: var(--ds-text-muted);
  opacity: 0;
  cursor: pointer;
  transition: opacity 120ms ease, background-color 120ms ease, color 120ms ease;
}
.bus-head-col:hover .col-hide-btn,
.bus-head-col:focus-within .col-hide-btn { opacity: 0.85; }
.col-hide-btn:hover { opacity: 1; background: var(--ds-hover-bg); color: var(--ds-text-primary); }

// =============== 表体与 SVG 轨道层 ===============
.bus-body {
  position: relative;
}
.bus-svg {
  position: absolute;
  inset: 0;
  z-index: 3;
  width: 100%;
  height: 100%;
  pointer-events: none;
  overflow: visible;
}
.wire-halo {
  fill: none;
  stroke: var(--bus-line-halo);
  stroke-linejoin: round;
}
.wire {
  fill: none;
  stroke: var(--bus-line);
  stroke-linecap: round;
  stroke-linejoin: round;
  opacity: 0.72;
  transition: stroke 140ms ease, opacity 140ms ease;
}
.wire.is-source { stroke: var(--bus-line-source); }
.wire.is-cycle { stroke-dasharray: 5 4; }
.wire.is-up {
  stroke: var(--ds-success);
  stroke-dasharray: 8 5;
  opacity: 1;
  animation: bus-wire-flow 850ms linear infinite;
}
.wire.is-down {
  stroke: var(--ds-brand);
  stroke-dasharray: 8 5;
  opacity: 1;
  animation: bus-wire-flow 850ms linear infinite;
}
.wire.is-dimmed { opacity: 0.14; }
.wire-dot {
  fill: var(--bus-line);
  opacity: 0.78;
  transition: fill 140ms ease, opacity 140ms ease;
}
.wire-dot.is-source { fill: var(--bus-line-source); }
.wire-dot.is-up { fill: var(--ds-success); opacity: 1; }
.wire-dot.is-down { fill: var(--ds-brand); opacity: 1; }
.wire-dot.is-dimmed { opacity: 0.14; }
.wire-lbl {
  font-size: 9.5px;
  font-weight: 700;
  fill: var(--ds-text-primary);
  paint-order: stroke;
  stroke: var(--bus-line-halo);
  stroke-width: 3.5px;
}
.wire-lbl.is-up { fill: var(--ds-success); }
.wire-lbl.is-down { fill: var(--ds-brand); }

@keyframes bus-wire-flow {
  to { stroke-dashoffset: -13; }
}
@media (prefers-reduced-motion: reduce) {
  .wire.is-up,
  .wire.is-down { animation: none; }
}

// =============== 表体行与单元格 ===============
.bus-row {
  position: relative;
  z-index: 2;
  display: grid;
  min-height: 52px;
  align-items: center;
  border-bottom: 1px solid var(--ds-border-subtle);
  cursor: pointer;
  transition: background-color 120ms ease, opacity 140ms ease;
}
.bus-row:hover { background: var(--ds-hover-bg); }
.bus-row.is-selected,
.bus-row.is-open { background: var(--ds-active-bg); }
.bus-row.is-dimmed { opacity: 0.28; }
.bus-row.is-target { background: color-mix(in srgb, var(--ds-warning) 5%, transparent); }
.bus-row.is-target:hover { background: color-mix(in srgb, var(--ds-warning) 9%, transparent); }
.bus-row.is-leftover { background: color-mix(in srgb, var(--ds-error) 5%, transparent); }

.bus-cell {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 6px;
  padding: 6px 10px;
}
.bus-cell.is-rail {
  height: 100%;
  padding: 0;
  border-right: 1px solid var(--ds-border-subtle);
}

// 浮层锚点覆盖原触发按钮，保持原有点击范围、弹出定位与滚动跟随。
.bus-menu-trigger { position: relative; }
.bus-menu-anchor { position: absolute; inset: 0; pointer-events: none; }

// 产物/配方列
.bus-cell.is-item { position: relative; gap: 8px; }
.row-zone-bar {
  position: absolute;
  top: 8px;
  bottom: 8px;
  left: 0;
  width: 2.5px;
  background: var(--row-zone, var(--ds-brand));
}
.row-icon {
  display: grid;
  width: 24px;
  height: 24px;
  flex: 0 0 auto;
  place-items: center;
}

.row-title-wrap {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 1px;
}
.row-title-top {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 5px;
}
.row-title-text {
  overflow: hidden;
  color: var(--ds-text-primary);
  font-size: 12.5px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.row-title-pick {
  display: inline-flex;
  max-width: 100%;
  align-items: center;
  gap: 3px;
  margin-left: -4px;
  padding: 0 4px;
  border: 0;
  border-radius: 2px;
  background: transparent;
  color: var(--ds-text-primary);
  font-size: 12.5px;
  cursor: pointer;
}
.row-title-pick strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.row-title-pick:hover:not(:disabled) { background: var(--ds-hover-bg); }
.row-tag {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 2px;
  padding: 0 4px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 2px;
  background: var(--ds-hover-bg);
  color: var(--ds-text-muted);
  font-size: 9.5px;
  line-height: 15px;
  white-space: nowrap;
}
.row-tag.is-brand { border-color: color-mix(in srgb, var(--ds-brand) 48%, transparent); color: var(--ds-brand); }
.row-tag.is-warning,
.row-tag.is-warn { border-color: var(--ds-warning-border); background: var(--ds-warning-bg); color: var(--ds-warning); }
.row-tag.is-success { border-color: var(--ds-success-border); background: var(--ds-success-bg); color: var(--ds-success); }
.row-tag.is-error { border-color: var(--ds-error-border); background: var(--ds-error-bg); color: var(--ds-error); }
.row-tag.is-recycle { color: var(--ds-text-secondary); }
.row-sub {
  overflow: hidden;
  color: var(--ds-text-muted);
  font-size: 10.5px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

// 速率与带数列
.bus-cell.is-rate {
  flex-direction: column;
  align-items: flex-end;
  justify-content: center;
  gap: 1px;
}
.rate-now {
  color: var(--ds-text-primary);
  font-size: 13px;
  font-weight: 700;
  white-space: nowrap;
}
.bus-row.is-target .rate-now { color: var(--ds-warning); }
.bus-row.is-leftover .rate-now { color: var(--ds-error); }
.rate-now small { margin-left: 1px; color: var(--ds-text-muted); font-size: 9.5px; font-weight: 400; }
.rate-sub { color: var(--ds-text-muted); font-size: 10px; white-space: nowrap; }
.inline-rate-wrap { width: 78px; }
.bus-rate-input { width: 100%; }

// 设备与喷涂列：采用「图标 × 数量」扁平无框触发，信息直观紧凑且无成排硬边框。
.bus-cell.is-machine { flex-wrap: nowrap; gap: 2px; }
.bus-cell.is-spray { flex-wrap: nowrap; gap: 2px; }
.cell-pick,
.cell-static {
  display: inline-flex;
  height: 26px;
  max-width: 100%;
  min-width: 0;
  align-items: center;
  gap: 4px;
  margin-left: -5px;
  padding: 0 5px;
  border: 0;
  border-radius: 2px;
  background: transparent;
  color: var(--ds-text-secondary);
  font-size: 11.5px;
}
.cell-pick { cursor: pointer; transition: background-color 120ms ease, color 120ms ease, opacity 120ms ease; }
.cell-pick:hover:not(:disabled) { background: var(--ds-hover-bg); color: var(--ds-text-primary); }
.cell-pick:disabled { opacity: 0.5; cursor: not-allowed; }
.cell-pick.is-on { color: var(--ds-brand); }
.cell-pick.is-spray-off { opacity: 0.62; }
.cell-pick.is-spray-off:hover:not(:disabled),
.bus-row:hover .cell-pick.is-spray-off { opacity: 1; }
.cell-pick.is-compact { margin-left: 0; padding: 0 4px; font-size: 11px; }
.cell-pick.is-icon-qty,
.cell-static.is-icon-qty { gap: 3px; }
.qty-mul {
  flex: 0 0 auto;
  color: var(--ds-text-muted);
  font-size: 10.5px;
  font-weight: 500;
  line-height: 1;
}
.spray-tag {
  font-size: 11px;
  font-weight: 500;
  line-height: 1;
}
.cell-pick b,
.cell-static b { color: var(--ds-text-primary); font-size: 12.5px; font-weight: 700; }
.cell-pick.is-on b { color: var(--ds-brand); }
.cell-pick span,
.cell-static span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.cell-pick .chev { flex: 0 0 auto; color: var(--ds-text-muted); opacity: 0.32; transition: opacity 120ms ease; }
.bus-row:hover .cell-pick .chev,
.bus-row.is-selected .cell-pick .chev { opacity: 0.9; }
.cell-muted { color: var(--ds-text-muted); font-size: 11px; }
.pin-inline {
  display: inline-flex;
  align-items: center;
  gap: 3px;
}
.pin-input { width: 52px; }

// 负载与功耗列
.bus-cell.is-load {
  flex-direction: column;
  align-items: stretch;
  justify-content: center;
  gap: 3px;
}
.load-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 4px;
  color: var(--ds-text-muted);
  font-size: 10.5px;
  white-space: nowrap;
}
.load-top strong { color: var(--ds-text-secondary); font-weight: 600; }
.load-top em { color: var(--ds-warning); font-style: normal; }
.load-bar {
  position: relative;
  height: 3px;
  overflow: hidden;
  border-radius: 1px;
  background: var(--ds-border-subtle);
}
.load-spare {
  position: absolute;
  inset: 0;
  background: color-mix(in srgb, var(--ds-warning) 80%, transparent);
}
.load-fill {
  position: absolute;
  inset: 0;
  transform-origin: left center;
  background: var(--ds-brand);
  transition: transform 240ms ease;
}

// 操作列：静息态保持克制低噪，行悬停/选中时清晰呈现。
.bus-cell.is-ops {
  justify-content: flex-end;
  gap: 2px;
}
.op-btn {
  display: inline-flex;
  width: 24px;
  height: 24px;
  align-items: center;
  justify-content: center;
  border: 0;
  border-radius: 2px;
  background: transparent;
  color: var(--ds-text-muted);
  opacity: 0.52;
  cursor: pointer;
  transition: opacity 120ms ease, background-color 120ms ease, color 120ms ease;
}
.bus-row:hover .op-btn,
.bus-row.is-selected .op-btn,
.bus-row.is-open .op-btn { opacity: 1; }
.op-btn:hover:not(:disabled) {
  background: var(--ds-hover-bg);
  color: var(--ds-text-primary);
}
.op-btn.is-on { opacity: 1; color: var(--ds-brand); }
.op-btn.is-danger:hover:not(:disabled) { background: var(--ds-error-bg); color: var(--ds-error); }
.op-btn.is-plus {
  opacity: 0.85;
  background: var(--ds-hover-bg);
  color: var(--ds-brand);
}
.op-btn.is-plus:hover:not(:disabled) {
  opacity: 1;
  background: var(--ds-brand);
  color: var(--ds-brand-contrast-text);
}
.op-btn:disabled { opacity: 0.35; cursor: not-allowed; }

.bus-seed-hint {
  display: flex;
  min-height: 160px;
  align-items: center;
  justify-content: center;
  padding: 20px;
  color: var(--ds-text-muted);
  font-size: 12.5px;
  text-align: center;
}
.bus-seed-hint p { margin: 0; max-width: 380px; line-height: 1.6; }
</style>
