<script setup lang="ts">
import {Background} from '@vue-flow/background'
import {useVueFlow, VueFlow, type NodeMouseEvent} from '@vue-flow/core'
import '@vue-flow/core/dist/style.css'
import {AlertTriangle, Columns3, Crosshair, GitBranch, Layers, LayoutGrid, LayoutList, Maximize2, Minus, Plus, Redo2, Search, Table2, Undo2, X} from '@lucide/vue'
import {computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, shallowRef, watch} from 'vue'
import type {QuantWorkspace} from '../../../composables/dysonSphere/useQuantWorkspace'
import {BUS_TABLE_COLUMNS, DEFAULT_BUS_COLUMNS, DEFAULT_BUS_COLUMN_ORDER, normalizeBusColumnOrder, type BusColumnKey, type BusColumnVisibility, type BusTableColumnKey} from '../../../pages/services/dysonSphere/factory-bus-layout'
import {buildFlowGraph, relatedFlowElements, type FlowLayoutNode} from '../../../pages/services/dysonSphere/factory-graph'
import {ensureFactoryIcons} from '../../../pages/services/dysonSphere/factory-icons'
import BusTable from './bus-table.vue'
import CascadeDock from './cascade-dock.vue'
import FactoryNode, {type FactoryNodeContext} from './factory-node.vue'
import FlowEdge from './flow-edge.vue'
import IconSelect from './icon-select.vue'
import ItemIcon from './item-icon.vue'
import NodeContextMenu from './node-context-menu.vue'

const props = defineProps<{w: QuantWorkspace}>()
const selectedNode = defineModel<string | null>('selected', {default: null})
const cascadeOpen = defineModel<boolean>('cascadeOpen', {default: false})
const flowId = 'quant-flow'
const stageEl = ref<HTMLElement | null>(null)
const stageSize = ref({width: 0, height: 0})
const overlayTopEl = ref<HTMLElement | null>(null)
const overlayTopHeight = ref(28)
// 顶部避让高度：工具栏在窄画布自动折行或展开多目标图例时动态撑开，避免遮挡总线表首行与右键扩展浮层。
const overlayTopInset = computed(() => Math.max(44, Math.ceil(overlayTopHeight.value) + 16))
let overlayTopObserver: ResizeObserver | null = null
let stageObserver: ResizeObserver | null = null
const busTableRef = ref<InstanceType<typeof BusTable> | null>(null)
const {fitView, zoomIn, zoomOut, setCenter, findNode, getNodes, onNodesInitialized, viewport} = useVueFlow(flowId)
ensureFactoryIcons()

// =============== 画布面板模式与总线列设置 ===============
// 说明：节点流图与总线量化表共享工作区。列顺序和显隐独立持久化，切换视图或重新求解后仍沿用。
type CanvasViewMode = 'flow' | 'bus'
const canvasViewKey = 'dsbox.quant.canvasView'
const readCanvasView = (): CanvasViewMode => {
  try { return localStorage.getItem(canvasViewKey) === 'bus' ? 'bus' : 'flow' } catch { return 'flow' }
}
const canvasView = ref<CanvasViewMode>(readCanvasView())
watch(canvasView, value => {
  closeContextMenu()
  try { localStorage.setItem(canvasViewKey, value) } catch { /* 存储不可用时仅保留本次会话 */ }
  if (value === 'flow') fitPending = true
})

const busColumnsKey = 'dsbox.quant.busTableColumns'
const readBusColumns = (): BusColumnVisibility => {
  try {
    const raw = localStorage.getItem(busColumnsKey)
    if (!raw) return {...DEFAULT_BUS_COLUMNS}
    const parsed = JSON.parse(raw) as Partial<BusColumnVisibility>
    return {
      rate: parsed.rate !== false,
      machine: parsed.machine !== false,
      spray: parsed.spray !== false,
      load: parsed.load !== false,
      actions: parsed.actions !== false,
    }
  } catch {
    return {...DEFAULT_BUS_COLUMNS}
  }
}
const busColumns = reactive<BusColumnVisibility>(readBusColumns())
watch(
  () => ({...busColumns}),
  value => { try { localStorage.setItem(busColumnsKey, JSON.stringify(value)) } catch { /* 存储不可用时仅保留本次会话 */ } },
)
const busColumnOrderKey = 'dsbox.quant.busTableColumnOrder'
const readBusColumnOrder = (): BusTableColumnKey[] => {
  try {
    return normalizeBusColumnOrder(JSON.parse(localStorage.getItem(busColumnOrderKey) ?? 'null'))
  } catch {
    return [...DEFAULT_BUS_COLUMN_ORDER]
  }
}
const busColumnOrder = ref(readBusColumnOrder())
watch(busColumnOrder, value => {
  try { localStorage.setItem(busColumnOrderKey, JSON.stringify(value)) } catch { /* 存储不可用时仅保留本次会话 */ }
})
const optionalBusColumns = computed(() => busColumnOrder.value.filter((key): key is BusColumnKey => key !== 'item'))
const hiddenBusColumnCount = computed(() => optionalBusColumns.value.filter(key => !busColumns[key]).length)
const hasCustomBusColumnOrder = computed(() => DEFAULT_BUS_COLUMN_ORDER.some((key, index) => busColumnOrder.value[index] !== key))
const hideBusColumn = (key: BusColumnKey): void => { busColumns[key] = false }
const resetBusColumns = (): void => { Object.assign(busColumns, DEFAULT_BUS_COLUMNS) }
const resetBusColumnOrder = (): void => { busColumnOrder.value = [...DEFAULT_BUS_COLUMN_ORDER] }

// 总线量化表整体缩放（支持工具栏步进、快捷键及长按 Alt / Ctrl + 滚轮缩放，本地持久化）
const BUS_ZOOM_MIN = 0.5
const BUS_ZOOM_MAX = 1.6
const BUS_ZOOM_STEP = 0.1
const busZoomKey = 'dsbox.quant.busZoom'
const clampBusZoom = (value: number): number => Math.round(Math.min(BUS_ZOOM_MAX, Math.max(BUS_ZOOM_MIN, value)) * 100) / 100
const readBusZoom = (): number => {
  try {
    const parsed = Number(localStorage.getItem(busZoomKey))
    return Number.isFinite(parsed) && parsed > 0 ? clampBusZoom(parsed) : 1
  } catch {
    return 1
  }
}
const busZoom = ref<number>(readBusZoom())
watch(busZoom, value => {
  try { localStorage.setItem(busZoomKey, String(clampBusZoom(value))) } catch { /* 存储不可用时仅保留本次会话 */ }
})
const busZoomPercent = computed(() => Math.round(busZoom.value * 100))
const zoomBusBy = (delta: number): void => { busZoom.value = clampBusZoom(busZoom.value + delta) }
const resetBusZoom = (): void => { busZoom.value = 1 }

// =============== 图数据 ===============
// 说明：节点位置来自确定性分层；用户拖动过的节点在同一方案的后续求解中保留位置，「整理」恢复自动布局。
// 首次渲染按估算高度布局，节点完成测量后用实际高度重排一次，避免同列节点重叠；无求解结果但存在草稿原输入时仍展示起点卡片。
const measured = shallowRef(new Map<string, number>())
const graph = computed(() => !props.w.replay && (props.w.plan || props.w.seedInputs.length)
  ? buildFlowGraph(props.w.plan, props.w.itemName, id => measured.value.get(id), props.w.flowOverlay)
  : {nodes: [], edges: [], notice: ''})
const pinned = shallowRef(new Map<string, {x: number; y: number}>())
const nodeById = computed(() => new Map(graph.value.nodes.map(node => [node.id, node])))
// 检查器直接复用画布已经构建的节点数据，点选不会再次解析物料图。
const selectedData = computed(() => nodeById.value.get(selectedNode.value ?? '')?.data ?? null)
defineExpose({selectedData})

// 总线模式只读取规范图及其业务索引。VueFlow 的可视数组在切回流图时按最新选择计算。
const related = computed(() => relatedFlowElements(graph.value.edges, selectedNode.value))
const nodes = computed(() => graph.value.nodes.map(node => {
  const isRelated = related.value?.nodeIds.has(node.id) ?? false
  return {
    id: node.id,
    type: 'factory',
    position: pinned.value.get(node.id) ?? node.position,
    data: {...node.data, related: isRelated, dimmed: Boolean(related.value && !isRelated)},
    selected: selectedNode.value === node.id,
  }
}))
const laneCounts = computed(() => {
  const counts = new Map<string, number>()
  if (!props.w.previewStale && props.w.generated?.logisticsSummary?.flowGraphDigest === props.w.plan?.flowGraph?.digest) for (const lane of props.w.generated?.logisticsSummary?.lanes ?? []) counts.set(lane.edgeId, (counts.get(lane.edgeId) ?? 0) + 1)
  return counts
})
// 边标签与带路线宽复用原求解结果，选中节点时仅更新高亮字段。
const flowEdgeBase = computed(() => {
  const graphEdges = graph.value.edges
  const maxRate = graphEdges.reduce((max, edge) => Math.max(max, edge.rate), 1)
  const maxLogRate = Math.log1p(maxRate)
  const lanes = laneCounts.value
  return graphEdges.map(edge => ({
    id: edge.id, source: edge.source, target: edge.target, sourceHandle: edge.sourceHandle, targetHandle: edge.targetHandle, type: 'flow',
    data: {
      name: edge.name, rate: edge.rate, cycle: edge.cycle, consumptionTier: edge.consumptionTier, consumptionOrder: edge.consumptionOrder,
      label: `${edge.name} 期望 ${props.w.formatExact(edge.exact, edge.rate)}/min${lanes.has(edge.id) ? ` · ${lanes.get(edge.id)} 路` : ''}`, width: 1 + 3 * Math.log1p(edge.rate) / maxLogRate,
    },
  }))
})
const edges = computed(() => flowEdgeBase.value.map(edge => ({
  ...edge,
  data: {...edge.data, highlighted: related.value?.edgeIds.has(edge.id) ?? false, dimmed: related.value ? !related.value.edgeIds.has(edge.id) : false},
})))

// =============== 向后扩展面板与拖线交互 ===============
// 说明：支持点击卡片右下角「+」、右键卡片或从输出端口/「+」向右拖线松手弹出四层扩展面板，面板渲染在 VueFlow 缩放层内，与节点卡片同步缩放与平移。
const PANEL_W = 340
const PANEL_H = 444
const PANEL_MIN_H = 120
const PANEL_GAP = 12
interface ExtendPanelState {
  nodeId: string
  itemId?: number
  // anchor === 'node' 时 x/y 为相对宿主节点的流坐标偏移；'canvas' 为画布流坐标；'stage' 为相对 flow-stage 容器的像素坐标（供总线表使用）。
  anchor: 'node' | 'canvas' | 'stage'
  x: number
  y: number
  flipped: boolean
  originY: number
}
const contextMenu = ref<ExtendPanelState | null>(null)
const contextMenuNode = computed(() => contextMenu.value ? nodeById.value.get(contextMenu.value.nodeId)?.data ?? null : null)
const contextMenuPos = computed(() => {
  const menu = contextMenu.value
  if (!menu) return null
  if (menu.anchor === 'canvas' || menu.anchor === 'stage') return {x: menu.x, y: menu.y}
  const live = findNode(menu.nodeId)
  const fallback = nodeById.value.get(menu.nodeId)
  const baseX = live?.position.x ?? fallback?.position.x ?? 0
  const baseY = live?.position.y ?? fallback?.position.y ?? 0
  return {x: baseX + menu.x, y: baseY + menu.y}
})

// 按当前画布剩余高度（扣除顶部折行工具栏与底部留白）动态计算浮层限高；缩放层内按当前 zoom 换算回流坐标高度。
const resolvePanelMaxHeight = (anchor: ExtendPanelState['anchor'], stageHeight: number, zoom: number): number => {
  const availablePx = Math.max(PANEL_MIN_H, Math.floor(stageHeight - overlayTopInset.value - 10))
  if (anchor === 'stage') return Math.min(PANEL_H, availablePx)
  return Math.min(PANEL_H, Math.max(PANEL_MIN_H, Math.floor(availablePx / (zoom || 1))))
}
const contextMenuMaxHeight = computed(() => {
  const menu = contextMenu.value
  if (!menu) return PANEL_H
  const h = stageSize.value.height || stageEl.value?.getBoundingClientRect().height || (PANEL_H + overlayTopInset.value + 10)
  return resolvePanelMaxHeight(menu.anchor, h, viewport.value.zoom || 1)
})
const dragWire = ref<{path: string; badgeX: number; badgeY: number; itemName: string} | null>(null)
let cleanupDragListeners: (() => void) | null = null
let suppressNextNodeClick = false

const closeContextMenu = (): void => { contextMenu.value = null }

const clampNum = (value: number, lo: number, hi: number): number => Math.min(Math.max(value, lo), Math.max(lo, hi))

const openExtendPanel = (nodeId: string, options?: {itemId?: number; at?: {x: number; y: number}}): void => {
  const rect = stageEl.value?.getBoundingClientRect()
  if (!rect) return
  stageSize.value = {width: rect.width, height: rect.height}
  const {x: vx, y: vy, zoom: rawZoom} = viewport.value
  const zoom = rawZoom || 1
  const panelH = resolvePanelMaxHeight(options?.at ? 'canvas' : 'node', rect.height, zoom)
  // 将当前画布可视区（避开顶部工具栏）换算为流坐标，按当前剩余高度计算初始停靠边与防裁切位置。
  const viewMinX = (10 - vx) / zoom
  const viewMaxX = (rect.width - 10 - vx) / zoom
  const viewMinY = (overlayTopInset.value - vy) / zoom
  const viewMaxY = (rect.height - 10 - vy) / zoom

  if (options?.at) {
    const left = clampNum(options.at.x, viewMinX, viewMaxX - PANEL_W)
    const top = clampNum(options.at.y, viewMinY, viewMaxY - panelH)
    selectedNode.value = nodeId
    contextMenu.value = {nodeId, itemId: options.itemId, anchor: 'canvas', x: left, y: top, flipped: false, originY: Math.min(16, panelH)}
    return
  }

  const live = findNode(nodeId)
  const fallback = nodeById.value.get(nodeId)
  const nodeX = live?.position.x ?? fallback?.position.x ?? viewMinX + 40
  const nodeY = live?.position.y ?? fallback?.position.y ?? viewMinY + 20
  const nodeW = live?.dimensions.width || (fallback?.data.kind === 'production' ? 252 : 224)
  const nodeH = live?.dimensions.height || 160

  let left = nodeX + nodeW + PANEL_GAP
  let top = nodeY
  let flipped = false
  if (left + PANEL_W > viewMaxX) {
    const leftCandidate = nodeX - PANEL_W - PANEL_GAP
    if (leftCandidate >= viewMinX || nodeX - viewMinX > viewMaxX - (nodeX + nodeW)) {
      left = leftCandidate
      flipped = true
    }
  }
  left = clampNum(left, viewMinX, viewMaxX - PANEL_W)
  top = clampNum(top, viewMinY, viewMaxY - panelH)
  const originY = clampNum(nodeY + nodeH - 14 - top, 0, panelH)
  selectedNode.value = nodeId
  contextMenu.value = {
    nodeId,
    itemId: options?.itemId,
    anchor: 'node',
    x: left - nodeX,
    y: top - nodeY,
    flipped,
    originY,
  }
}

const openContextMenuAt = (nodeId: string, _event: MouseEvent | TouchEvent, itemId?: number): void => {
  openExtendPanel(nodeId, {itemId})
}

// 总线量化表模式：以触发按钮或右键位置为锚点，在 flow-stage 视口坐标内防裁切展开同一套四层扩展面板。
const openExtendFromBus = ({nodeId, itemId, anchorRect}: {nodeId: string; itemId?: number; anchorRect: DOMRect}): void => {
  const stageRect = stageEl.value?.getBoundingClientRect()
  if (!stageRect) return
  stageSize.value = {width: stageRect.width, height: stageRect.height}
  const panelH = resolvePanelMaxHeight('stage', stageRect.height, 1)
  const viewMinX = 10
  const viewMaxX = stageRect.width - 10
  const viewMinY = overlayTopInset.value
  const viewMaxY = stageRect.height - 10
  const relRight = anchorRect.right - stageRect.left
  const relLeft = anchorRect.left - stageRect.left
  const relTop = anchorRect.top - stageRect.top

  let left = relRight + PANEL_GAP
  let flipped = false
  if (left + PANEL_W > viewMaxX) {
    left = relLeft - PANEL_W - PANEL_GAP
    flipped = true
  }
  left = clampNum(left, viewMinX, viewMaxX - PANEL_W)
  const top = clampNum(relTop - 24, viewMinY, viewMaxY - panelH)
  const originY = clampNum(relTop + anchorRect.height / 2 - top, 0, panelH)
  selectedNode.value = nodeId
  contextMenu.value = {nodeId, itemId, anchor: 'stage', x: left, y: top, flipped, originY}
}

// 工具栏折行、拖动分隔条缩短画布或缩放变化时重新钳制浮层落点，避免已展开面板被顶部工具栏或底边裁切。
watch([overlayTopInset, () => stageSize.value.width, () => stageSize.value.height, () => viewport.value.zoom], () => {
  const menu = contextMenu.value
  if (!menu) return
  const rect = stageEl.value?.getBoundingClientRect()
  const width = stageSize.value.width || rect?.width || 0
  const height = stageSize.value.height || rect?.height || 0
  if (width <= 0 || height <= 0) return

  if (menu.anchor === 'stage') {
    const panelH = resolvePanelMaxHeight('stage', height, 1)
    const nextX = clampNum(menu.x, 10, width - 10 - PANEL_W)
    const nextY = clampNum(menu.y, overlayTopInset.value, height - 10 - panelH)
    const nextOriginY = clampNum(menu.originY, 0, panelH)
    if (nextX !== menu.x || nextY !== menu.y || nextOriginY !== menu.originY) {
      contextMenu.value = {...menu, x: nextX, y: nextY, originY: nextOriginY}
    }
    return
  }

  const {x: vx, y: vy, zoom: rawZoom} = viewport.value
  const zoom = rawZoom || 1
  const panelH = resolvePanelMaxHeight(menu.anchor, height, zoom)
  const viewMinX = (10 - vx) / zoom
  const viewMaxX = (width - 10 - vx) / zoom
  const viewMinY = (overlayTopInset.value - vy) / zoom
  const viewMaxY = (height - 10 - vy) / zoom
  const live = menu.anchor === 'node' ? findNode(menu.nodeId) : null
  const fallback = menu.anchor === 'node' ? nodeById.value.get(menu.nodeId) : null
  const baseX = menu.anchor === 'node' ? (live?.position.x ?? fallback?.position.x ?? 0) : 0
  const baseY = menu.anchor === 'node' ? (live?.position.y ?? fallback?.position.y ?? 0) : 0
  const nextFlowX = clampNum(baseX + menu.x, viewMinX, viewMaxX - PANEL_W)
  const nextFlowY = clampNum(baseY + menu.y, viewMinY, viewMaxY - panelH)
  const nextX = nextFlowX - baseX
  const nextY = nextFlowY - baseY
  const nextOriginY = clampNum(menu.originY, 0, panelH)
  if (nextX !== menu.x || nextY !== menu.y || nextOriginY !== menu.originY) {
    contextMenu.value = {...menu, x: nextX, y: nextY, originY: nextOriginY}
  }
})

const startExtendDrag = (nodeId: string, itemId: number, event: MouseEvent): void => {
  const rect = stageEl.value?.getBoundingClientRect()
  if (!rect) return
  cleanupDragListeners?.()
  const triggerEl = event.currentTarget as HTMLElement | null
  const tr = triggerEl?.getBoundingClientRect()
  const sx = tr ? tr.right - rect.left : event.clientX - rect.left
  const sy = tr ? tr.top + tr.height / 2 - rect.top : event.clientY - rect.top
  const label = props.w.itemName(itemId)
  let moved = false

  const onMove = (ev: MouseEvent): void => {
    const cx = ev.clientX - rect.left
    const cy = ev.clientY - rect.top
    if (!moved && Math.hypot(cx - sx, cy - sy) > 8) {
      moved = true
      closeContextMenu()
    }
    if (!moved) return
    const dx = Math.max(40, Math.abs(cx - sx) * 0.5)
    dragWire.value = {
      path: `M ${sx} ${sy} C ${sx + dx} ${sy}, ${cx - dx} ${cy}, ${cx} ${cy}`,
      badgeX: cx + 12,
      badgeY: cy - 12,
      itemName: label,
    }
  }
  const onUp = (ev: MouseEvent): void => {
    cleanupDragListeners?.()
    cleanupDragListeners = null
    dragWire.value = null
    suppressNextNodeClick = true
    window.setTimeout(() => { suppressNextNodeClick = false }, 0)
    if (moved) {
      const cx = ev.clientX - rect.left
      const cy = ev.clientY - rect.top
      const zoom = viewport.value.zoom || 1
      openExtendPanel(nodeId, {
        itemId,
        at: {
          x: (cx - viewport.value.x) / zoom + 10,
          y: (cy - viewport.value.y) / zoom - 30,
        },
      })
    } else if (contextMenu.value?.nodeId === nodeId && (contextMenu.value.itemId ?? contextMenuNode.value?.itemId) === itemId) {
      closeContextMenu()
    } else {
      openExtendPanel(nodeId, {itemId})
    }
  }
  window.addEventListener('mousemove', onMove)
  window.addEventListener('mouseup', onUp)
  cleanupDragListeners = () => {
    window.removeEventListener('mousemove', onMove)
    window.removeEventListener('mouseup', onUp)
  }
}

const onNodeContextMenu = ({event, node}: NodeMouseEvent): void => {
  event.preventDefault()
  openExtendPanel(node.id)
}

// 全局撤销 / 重做与总线表缩放快捷键（仅本页面激活且焦点不在输入控件内时响应）。
const onCanvasKeyDown = (event: KeyboardEvent): void => {
  if (!props.w.active || props.w.replay) return
  const activeEl = document.activeElement as HTMLElement | null
  if (activeEl && (activeEl.tagName === 'INPUT' || activeEl.tagName === 'TEXTAREA' || activeEl.isContentEditable)) return
  const key = event.key.toLowerCase()
  if ((event.ctrlKey || event.metaKey) && key === 'z' && !event.shiftKey) {
    if (!props.w.canUndo) return
    event.preventDefault()
    closeContextMenu()
    props.w.undo()
  } else if ((event.ctrlKey || event.metaKey) && (key === 'y' || (key === 'z' && event.shiftKey))) {
    if (!props.w.canRedo) return
    event.preventDefault()
    closeContextMenu()
    props.w.redo()
  } else if (canvasView.value === 'bus' && (event.ctrlKey || event.metaKey)) {
    if (key === '=' || key === '+') {
      event.preventDefault()
      zoomBusBy(BUS_ZOOM_STEP)
    } else if (key === '-') {
      event.preventDefault()
      zoomBusBy(-BUS_ZOOM_STEP)
    } else if (key === '0') {
      event.preventDefault()
      resetBusZoom()
    }
  }
}
onMounted(() => {
  window.addEventListener('keydown', onCanvasKeyDown)
  if (overlayTopEl.value) {
    overlayTopHeight.value = overlayTopEl.value.getBoundingClientRect().height || 28
    if (typeof ResizeObserver !== 'undefined') {
      overlayTopObserver = new ResizeObserver(entries => {
        const entry = entries[0]
        if (entry) overlayTopHeight.value = entry.contentRect.height
      })
      overlayTopObserver.observe(overlayTopEl.value)
    }
  }
  if (stageEl.value) {
    const rect = stageEl.value.getBoundingClientRect()
    stageSize.value = {width: rect.width, height: rect.height}
    if (typeof ResizeObserver !== 'undefined') {
      stageObserver = new ResizeObserver(entries => {
        const entry = entries[0]
        if (entry) stageSize.value = {width: entry.contentRect.width, height: entry.contentRect.height}
      })
      stageObserver.observe(stageEl.value)
    }
  }
})
onBeforeUnmount(() => {
  cleanupDragListeners?.()
  overlayTopObserver?.disconnect()
  overlayTopObserver = null
  stageObserver?.disconnect()
  stageObserver = null
  window.removeEventListener('keydown', onCanvasKeyDown)
})

// 选中节点或右键菜单目标在重算后消失（如改为外供或转为原输入）时清空，避免面板停留在过期节点。
watch(nodeById, index => {
  if (selectedNode.value && !index.has(selectedNode.value)) selectedNode.value = null
  if (contextMenu.value && !index.has(contextMenu.value.nodeId)) contextMenu.value = null
})

// 新方案（目标或草稿原输入集合变化）首次出现时适配视图；同一方案内参数微调不打断用户当前视角。
const planShape = computed(() => graph.value.nodes.map(node => node.id).sort().join('|'))
let lastShape = ''
let fitPending = true
watch(planShape, shape => {
  const before = new Set(lastShape.split('|').filter(Boolean))
  const after = shape.split('|').filter(Boolean)
  const anchorsChanged = after.filter(id => id.startsWith('target:') || id.startsWith('seed:')).join('|')
    !== [...before].filter(id => id.startsWith('target:') || id.startsWith('seed:')).join('|')
  lastShape = shape
  if (!shape) return
  // 目标或起点集合变化视为拓扑变更并清除手动位置；配方/喷涂引入或移除节点时只重新适配视图。
  if (anchorsChanged) pinned.value = new Map()
  if (anchorsChanged || after.some(id => !before.has(id)) || after.length !== before.size) fitPending = true
})
// 节点完成测量：记录实际高度（变化超过 2px 才更新，防止循环），首帧或新方案时适配视图。
onNodesInitialized(async () => {
  if (canvasView.value !== 'flow') return
  const next = new Map(measured.value)
  let changed = false
  for (const node of getNodes.value) {
    const height = node.dimensions.height
    if (height && Math.abs((next.get(node.id) ?? 0) - height) > 2) { next.set(node.id, height); changed = true }
  }
  if (changed) measured.value = next
  if (!fitPending) return
  fitPending = false
  await nextTick()
  if (canvasView.value !== 'flow') return
  void fitView({padding: .08, duration: 200, minZoom: .45, maxZoom: 1})
})

// =============== 节点交互上下文 ===============
// 说明：节点内控件通过同一上下文修改工作区请求；产线设备与喷涂优先按配方 ID 解析，安全兼容同产物多配方并存。
// 用访问器跟踪实时状态，菜单或分区变化时保持上下文对象和格式化函数引用稳定。
const context = computed<FactoryNodeContext>(() => ({
  format: props.w.number,
  formatExact: props.w.formatExact,
  itemName: props.w.itemName,
  recipeOptions: props.w.recipeOptions,
  recipeChoice: id => props.w.itemRecipeChoices[props.w.itemName(id)] ?? 1,
  buildingOptions: (id, recipeId) => recipeId ? props.w.buildingOptionsForRecipe(recipeId) : props.w.buildingOptions(props.w.selectedRecipe(id)),
  sprayOptions: (id, recipeId) => recipeId ? props.w.sprayModesForRecipe(recipeId) : props.w.sprayModes(props.w.selectedRecipe(id)),
  get pointOptions() { return props.w.pointOptions },
  override: (id, recipeId) => recipeId ? props.w.overrideForRecipe(recipeId) : props.w.overrideFor(props.w.selectedRecipe(id)),
  setRecipe: props.w.updateRecipe,
  setOverride: (id, patch, recipeId) => recipeId ? props.w.updateOverrideByRecipe(recipeId, patch) : props.w.updateOverride(props.w.selectedRecipe(id), patch),
  setTargetRate: props.w.setTargetRate,
  addTargetItem: props.w.addTargetItem,
  removeTarget: props.w.removeTarget,
  get canRemoveTarget() { return props.w.canRemoveTarget },
  isTarget: id => targetIds.value.has(id),
  setExternal: props.w.toggleExternal,
  isExternal: props.w.isExternal,
  setFixedSupply: props.w.setFixedSupply,
  removeFixedSupply: props.w.removeFixedSupply,
  updateSeedInput: props.w.updateSeedInput,
  removeSeedInput: props.w.removeSeedInput,
  pinRecipe: props.w.pinRecipe,
  updatePinnedRecipe: props.w.updatePinnedRecipe,
  unpinRecipe: props.w.unpinRecipe,
  removeExtension: props.w.removeExtension,
  promoteDerivedTarget: props.w.promoteDerivedTarget,
  convertTargetToSeedInput: props.w.convertTargetToSeedInput,
  openExtendMenu: (nodeId, event, itemId) => openContextMenuAt(nodeId, event, itemId),
  startExtendDrag,
  get activeMenuNodeId() { return contextMenu.value?.nodeId ?? null },
  zoneOf: index => index === undefined || props.w.zones.length < 2 ? undefined : props.w.zoneOfProduction.get(index),
  get activeZone() { return props.w.activeZone },
  get locked() { return props.w.loadingDataset || props.w.importing },
}))

const onNodeClick = ({node}: NodeMouseEvent): void => {
  if (suppressNextNodeClick) return
  closeContextMenu()
  selectedNode.value = node.id
  const index = (node.data as FlowLayoutNode['data']).productionIndex
  if (index !== undefined) props.w.selectProduction(index)
}
const onPaneClick = (): void => { closeContextMenu(); selectedNode.value = null }
const onNodeDragStop = ({node}: NodeMouseEvent): void => {
  const next = new Map(pinned.value)
  next.set(node.id, {...node.position})
  pinned.value = next
}
const relayout = async (): Promise<void> => {
  closeContextMenu()
  pinned.value = new Map()
  measured.value = new Map(getNodes.value.map(node => [node.id, node.dimensions.height]))
  await nextTick()
  void fitView({padding: .15, duration: 200, maxZoom: 1})
}

// 预览选中建筑时，在图中定位并高亮对应产线节点（节点流图居中聚焦，总线表平滑滚入可视区）。
watch(() => props.w.selectedProductions, async value => {
  const index = value[0]
  if (index === undefined) return
  const target = graph.value.nodes.find(node => node.data.productionIndex === index)
  if (!target) return
  selectedNode.value = target.id
  if (canvasView.value === 'bus') {
    await nextTick()
    busTableRef.value?.scrollToProduction(index)
    return
  }
  const live = findNode(target.id)
  if (live) void setCenter(live.position.x + (live.dimensions.width || 232) / 2, live.position.y + (live.dimensions.height || 160) / 2, {zoom: 1, duration: 250})
})

// =============== 物品面板 ===============
// 说明：支持在「目标」与「原输入」之间切换；前者加入需求目标，后者加入原输入起点卡片供右键向后扩展。
const paletteOpen = ref(true)
const paletteQuery = ref('')
const paletteMode = ref<'target' | 'input'>('target')
// 物品库视图：列表显示名称，网格只显示图标（名称在提示中）；选择记在本机，下次打开保持。
const paletteViewKey = 'dsbox.quant.paletteView'
const readPaletteView = (): 'list' | 'grid' => { try { return localStorage.getItem(paletteViewKey) === 'grid' ? 'grid' : 'list' } catch { return 'list' } }
const paletteView = ref<'list' | 'grid'>(readPaletteView())
watch(paletteView, value => { try { localStorage.setItem(paletteViewKey, value) } catch { /* 存储不可用时只保留本次会话 */ } })

// =============== 顶部参数栏 ===============
// 说明：最常改的数据集、生成模式放在画布顶部，其余参数留在格式面板。
const modeOptions = [{label: '机器直连带', value: 1, icon: '传送带'}, {label: '物流配送器', value: 2, icon: '物流配送器'}, {label: '行星内物流塔', value: 3, icon: '行星内物流运输站'}, {label: '星际物流塔', value: 4, icon: '星际物流运输站'}]
const datasetOptions = computed(() => props.w.datasets.map(item => ({label: item.name, value: item.key, icon: ''})))
const paletteItems = computed(() => {
  const query = paletteQuery.value.trim().toLowerCase()
  const list = paletteMode.value === 'target' ? props.w.itemOptions : props.w.inputItemOptions
  return query ? list.filter(item => item.label.toLowerCase().includes(query) || String(item.value).includes(query)) : list
})
const targetIds = computed(() => new Set(props.w.targets.map(target => target.itemId)))
const inputIds = computed(() => new Set([
  ...props.w.fixedSupplies.map(item => item.itemId),
  ...props.w.seedInputs.map(item => item.itemId),
]))
const onPalettePick = (itemId: number): void => {
  if (paletteMode.value === 'target') props.w.addTargetItem(itemId)
  else props.w.addSeedInput(itemId)
}
</script>

<template>
  <!-- ~ 量化网格画布 -->
  <!-- * 说明：上层为 draw.io 式网格节点图：左侧物品面板加入目标，画布展示来源 → 产线 → 目标的物料流 -->
  <!-- * 交互：节点内直接改配方、设备、喷涂、产量与外供；拖动节点、平移缩放；点击节点高亮相关连线并联动预览 -->
  <!-- * 依赖：工作区量化快照与求解请求编辑方法；布局与连线速率来自 factory-graph -->
  <!-- * 边界：连线由求解器决定，不能手动连接；导入回放只读时不显示图 -->
  <section class="flow-shell">
    <aside v-show="paletteOpen" class="flow-palette" aria-label="物品面板">
      <header class="palette-head">
        <span>物品库</span>
        <div class="view-switch" role="radiogroup" aria-label="物品库视图">
          <n-tooltip><template #trigger><button type="button" role="radio" class="icon-button" :class="{'is-on': paletteView === 'list'}" :aria-checked="paletteView === 'list'" aria-label="列表视图" @click="paletteView = 'list'"><LayoutList :size="14" /></button></template>列表</n-tooltip>
          <n-tooltip><template #trigger><button type="button" role="radio" class="icon-button" :class="{'is-on': paletteView === 'grid'}" :aria-checked="paletteView === 'grid'" aria-label="图标网格视图" @click="paletteView = 'grid'"><LayoutGrid :size="14" /></button></template>图标网格</n-tooltip>
        </div>
        <button type="button" class="icon-button" aria-label="收起物品库" @click="paletteOpen = false"><X :size="14" /></button>
      </header>
      <div class="palette-tabs" role="tablist" aria-label="添加方式">
        <button type="button" role="tab" class="palette-tab" :class="{'is-active': paletteMode === 'target'}" :aria-selected="paletteMode === 'target'" @click="paletteMode = 'target'">目标产物</button>
        <button type="button" role="tab" class="palette-tab" :class="{'is-active': paletteMode === 'input'}" :aria-selected="paletteMode === 'input'" @click="paletteMode = 'input'">原输入</button>
      </div>
      <n-input v-model:value="paletteQuery" size="small" class="palette-search flow-field" :placeholder="paletteMode === 'target' ? '搜索目标物品或 ID' : '搜索原矿/中间产物'" clearable aria-label="搜索物品">
        <template #prefix><Search :size="13" /></template>
      </n-input>
      <div class="palette-list" :class="`is-${paletteView}`">
        <button v-for="item in paletteItems" :key="item.value" v-memo="[item, paletteView, paletteMode, paletteMode === 'target' ? targetIds.has(item.value) : inputIds.has(item.value)]" type="button" class="palette-item" :class="{'is-target': paletteMode === 'target' && targetIds.has(item.value), 'is-input': paletteMode === 'input' && inputIds.has(item.value)}" :title="paletteMode === 'target' ? `${item.label}：${targetIds.has(item.value) ? '已是目标，点击追加 60/min' : '加入目标 60/min'}` : `${item.label}：${inputIds.has(item.value) ? '已是原输入，点击追加 60/min' : '添加原输入起点卡片 60/min（右键向后扩展）'}`" :aria-label="`${item.label}，${paletteMode === 'target' ? '加入目标' : '添加原输入'}`" @click="onPalettePick(item.value)">
          <ItemIcon :name="item.label" :size="paletteView === 'grid' ? 28 : 22" /><template v-if="paletteView === 'list'"><span class="palette-label">{{ item.label }}</span><Plus :size="12" /></template>
        </button>
        <p v-if="!paletteItems.length" class="palette-empty">{{ paletteMode === 'target' ? '没有匹配的可生产物品' : '没有匹配的原料或中间产物' }}</p>
      </div>
    </aside>

    <div ref="stageEl" class="flow-stage" :style="{'--flow-top-inset': `${overlayTopInset}px`}">
      <!-- 顶部浮层栈：左侧常用参数（窄屏自动折行不裁切）、中间统计与同步状态、右侧视图控制，下方紧接多目标分区图例 -->
      <div ref="overlayTopEl" class="flow-overlay-top">
        <div class="flow-toolbar">
          <button v-if="!paletteOpen" type="button" class="tool-button palette-open-btn" aria-label="展开物品库" title="展开物品库" @click="paletteOpen = true"><LayoutGrid :size="14" /><span>物品库</span></button>
          <div v-if="datasetOptions.length > 1 || w.blueprintEnabled" class="tool-group is-params">
            <IconSelect v-if="datasetOptions.length > 1" v-model:value="w.datasetKey" class="tool-select dataset" :options="datasetOptions" :loading="w.loadingDataset" :disabled="w.solving || w.generating" aria-label="数据集" />
            <IconSelect v-if="w.blueprintEnabled" v-model:value="w.mode" class="tool-select mode" :options="modeOptions" aria-label="生成模式" />
          </div>
          <span v-if="w.plan && !w.replay" class="flow-stats"><span><strong class="type-display">{{ w.plan.machineCount }}</strong> 台</span><span title="按精确期望速率折算的制造设备工作功耗">期望功耗 <strong class="type-display">{{ w.formatExact(w.plan.powerMwExact, w.plan.powerMw) }}</strong> MW</span><span><strong class="type-display">{{ w.plan.productions.length }}</strong> 线</span></span>
          <n-tooltip v-if="w.warnings.length && !w.replay">
            <template #trigger>
              <span class="flow-warning-badge" role="status"><AlertTriangle :size="13" /><span class="badge-label">{{ w.warnings.length }} 条提醒</span><em class="badge-count type-display">{{ w.warnings.length }}</em></span>
            </template>
            <div class="warning-tooltip"><p v-for="(msg, idx) in w.warnings" :key="idx">{{ msg }}</p></div>
          </n-tooltip>
          <n-tooltip v-if="w.blueprintEnabled && !w.replay && !w.previewStale && w.cascadeLogisticsChecks.cascade">
            <template #trigger>
              <button type="button" class="flow-cascade-badge" :class="w.cascadeLogisticsChecks.cascade.passed ? 'is-ok' : 'is-fail'" :aria-expanded="cascadeOpen" @click="cascadeOpen = !cascadeOpen">
                <Layers :size="13" /><span>{{ w.cascadeLogisticsChecks.cascade.passed ? '多级优先已核验' : '多级优先未通过' }}</span>
              </button>
            </template>
            <div class="warning-tooltip">
              <p><code class="type-mono">{{ w.cascadeLogisticsChecks.cascade.ruleId }}</code></p>
              <p>{{ w.cascadeLogisticsChecks.cascade.message || '已完成物理优先口与末级溢流出口结构校验。' }}</p>
            </div>
          </n-tooltip>
          <span class="flow-state" :class="{'is-busy': w.solving}">{{ w.solving ? '计算中…' : w.quantStale ? '等待计算' : w.plan ? '已同步' : w.seedInputs.length ? '待右键扩展' : '' }}</span>
          <div class="tool-group is-view">
            <!-- 面板视图切换：节点流图 ⇄ 总线表（窄屏自动收敛为纯图标避免挤压左侧参数选择器） -->
            <div class="panel-mode-switch" role="tablist" aria-label="量化面板视图">
              <n-tooltip>
                <template #trigger>
                  <button type="button" role="tab" class="panel-mode-tab" :class="{'is-active': canvasView === 'flow'}" :aria-selected="canvasView === 'flow'" aria-label="节点流图" @click="canvasView = 'flow'"><GitBranch :size="13" /><span>流图</span></button>
                </template>
                节点流图
              </n-tooltip>
              <n-tooltip>
                <template #trigger>
                  <button type="button" role="tab" class="panel-mode-tab" :class="{'is-active': canvasView === 'bus'}" :aria-selected="canvasView === 'bus'" aria-label="总线量化表" @click="canvasView = 'bus'"><Table2 :size="13" /><span>总线</span></button>
                </template>
                总线量化表
              </n-tooltip>
            </div>
            <n-tooltip><template #trigger><button type="button" class="tool-button icon-only" :disabled="!w.canUndo || w.replay" aria-label="撤销" @click="closeContextMenu(); w.undo()"><Undo2 :size="14" /></button></template>撤销 (Ctrl+Z)</n-tooltip>
            <n-tooltip><template #trigger><button type="button" class="tool-button icon-only" :disabled="!w.canRedo || w.replay" aria-label="重做" @click="closeContextMenu(); w.redo()"><Redo2 :size="14" /></button></template>重做 (Ctrl+Y)</n-tooltip>
            <template v-if="canvasView === 'flow'">
              <n-tooltip><template #trigger><button type="button" class="tool-button icon-only" aria-label="放大" @click="zoomIn({duration: 150})"><Plus :size="14" /></button></template>放大</n-tooltip>
              <n-tooltip><template #trigger><button type="button" class="tool-button icon-only" aria-label="缩小" @click="zoomOut({duration: 150})"><Minus :size="14" /></button></template>缩小</n-tooltip>
              <n-tooltip><template #trigger><button type="button" class="tool-button icon-only" aria-label="适配视图" @click="fitView({padding: .15, duration: 200, maxZoom: 1})"><Maximize2 :size="14" /></button></template>适配视图</n-tooltip>
              <n-tooltip><template #trigger><button type="button" class="tool-button icon-only" aria-label="整理布局" @click="relayout"><Crosshair :size="14" /></button></template>整理布局</n-tooltip>
            </template>
            <template v-else>
              <div class="bus-zoom-group" role="group" aria-label="总线表缩放">
                <n-tooltip><template #trigger><button type="button" class="bus-zoom-btn bus-zoom-step" :disabled="busZoom <= BUS_ZOOM_MIN" aria-label="缩小总线表" @click="zoomBusBy(-BUS_ZOOM_STEP)"><Minus :size="13" /></button></template>缩小 (Alt/Ctrl + 滚轮)</n-tooltip>
                <n-tooltip><template #trigger><button type="button" class="bus-zoom-btn bus-zoom-val type-display" :class="{'is-scaled': busZoomPercent !== 100}" aria-label="重置总线表缩放" @click="resetBusZoom">{{ busZoomPercent }}%</button></template>点击重置 100% · 按住 Alt 或 Ctrl + 滚轮缩放</n-tooltip>
                <n-tooltip><template #trigger><button type="button" class="bus-zoom-btn bus-zoom-step" :disabled="busZoom >= BUS_ZOOM_MAX" aria-label="放大总线表" @click="zoomBusBy(BUS_ZOOM_STEP)"><Plus :size="13" /></button></template>放大 (Alt/Ctrl + 滚轮)</n-tooltip>
              </div>
              <n-popover trigger="click" placement="bottom-end" :show-arrow="false">
                <template #trigger>
                  <button type="button" class="tool-button col-trigger" :class="{'is-accent': hiddenBusColumnCount > 0}" aria-label="列设置" title="选择总线表显示或隐藏的数据列">
                    <Columns3 :size="14" />
                    <span class="col-trigger-text">列</span>
                    <em v-if="hiddenBusColumnCount" class="col-trigger-count type-display">{{ optionalBusColumns.length - hiddenBusColumnCount }}/{{ optionalBusColumns.length }}</em>
                  </button>
                </template>
                <div class="col-picker">
                  <div class="col-picker-head">
                    <strong>显示列</strong>
                    <button v-if="hasCustomBusColumnOrder" type="button" class="col-reset" @click="resetBusColumnOrder">恢复顺序</button>
                    <button v-if="hiddenBusColumnCount > 0" type="button" class="col-reset" @click="resetBusColumns">全部显示</button>
                  </div>
                  <label v-for="key in optionalBusColumns" :key="key" class="col-picker-item">
                    <n-checkbox v-model:checked="busColumns[key]" size="small" />
                    <span class="col-picker-text">
                      <b>{{ BUS_TABLE_COLUMNS[key].label }}</b>
                      <small>{{ BUS_TABLE_COLUMNS[key].desc }}</small>
                    </span>
                  </label>
                </div>
              </n-popover>
            </template>
          </div>
        </div>
        <!-- 多目标分区图例：与预览分区同色，点击聚焦对应节点流 -->
        <div v-if="w.zones.length > 1 && !w.replay" class="zone-legend" role="group" aria-label="目标分区">
          <button v-for="zone in w.zones" :key="zone.key" type="button" class="zone-chip" :class="{'is-active': w.activeZone === zone.key, 'is-muted': w.activeZone && w.activeZone !== zone.key}" :style="{'--zone': zone.color}" :aria-pressed="w.activeZone === zone.key" @click="w.focusZone(zone.key, true)"><i />{{ zone.label }}<span>{{ zone.productionIndices.length }}</span></button>
        </div>
      </div>

      <VueFlow v-if="canvasView === 'flow' && graph.nodes.length" :id="flowId" :nodes="nodes" :edges="edges" :min-zoom=".2" :max-zoom="1.6" :nodes-connectable="false" :edges-updatable="false" :elements-selectable="true" :snap-to-grid="true" :snap-grid="[20, 20]" :default-viewport="{zoom: .8, x: 40, y: 200}" class="flow-canvas" @node-click="onNodeClick" @node-context-menu="onNodeContextMenu" @pane-click="onPaneClick" @node-drag-stop="onNodeDragStop">
        <Background variant="lines" :gap="20" :line-width="1" color="var(--flow-grid)" />
        <Background id="major" variant="lines" :gap="100" :line-width="1" color="var(--flow-grid-major)" />
        <template #node-factory="nodeProps"><FactoryNode :id="nodeProps.id" :data="nodeProps.data" :selected="nodeProps.selected" :context="context" /></template>
        <template #edge-flow="edgeProps"><FlowEdge v-bind="edgeProps" /></template>
        <!-- 扩展面板挂载到 VueFlow 缩放层，与节点卡片同步缩放与平移 -->
        <template #zoom-pane>
          <NodeContextMenu
            v-if="contextMenu && contextMenu.anchor !== 'stage' && contextMenuNode && contextMenuPos"
            :key="contextMenu.nodeId"
            :w="w"
            :node="contextMenuNode"
            :initial-item-id="contextMenu.itemId"
            :x="contextMenuPos.x"
            :y="contextMenuPos.y"
            :max-height="contextMenuMaxHeight"
            :flipped="contextMenu.flipped"
            :origin-y="contextMenu.originY"
            @close="closeContextMenu"
          />
        </template>
      </VueFlow>
      <BusTable
        v-else-if="canvasView === 'bus' && graph.nodes.length"
        ref="busTableRef"
        v-model:zoom="busZoom"
        v-model:column-order="busColumnOrder"
        :class="{'has-zones': w.zones.length > 1 && !w.replay}"
        :w="w"
        :graph="graph"
        :selected-node="selectedNode"
        :context="context"
        :lane-counts="laneCounts"
        :visible-columns="busColumns"
        @select="id => { closeContextMenu(); selectedNode = id }"
        @open-extend="openExtendFromBus"
        @hide-column="hideBusColumn"
      />
      <div v-else class="flow-empty">
        <Background variant="lines" :gap="20" :line-width="1" color="var(--flow-grid)" />
        <LayoutGrid :size="26" />
        <p v-if="w.replay">导入的蓝图为只读回放，转为量化目标后可在网格中编辑。</p>
        <p v-else-if="w.solving">正在计算产线…</p>
        <p v-else-if="graph.notice" role="alert">{{ graph.notice }}</p>
        <p v-else>从左侧物品库选择目标产物或原输入起点，产线会自动计算并支持右键卡片向后扩展。</p>
      </div>
      <!-- 总线量化表模式下的向后扩展浮层（与节点流图复用同一套 NodeContextMenu） -->
      <div v-if="canvasView === 'bus' && contextMenu && contextMenu.anchor === 'stage' && contextMenuNode && contextMenuPos" class="bus-menu-layer">
        <NodeContextMenu
          :key="contextMenu.nodeId"
          :w="w"
          :node="contextMenuNode"
          :initial-item-id="contextMenu.itemId"
          :x="contextMenuPos.x"
          :y="contextMenuPos.y"
          :max-height="contextMenuMaxHeight"
          :flipped="contextMenu.flipped"
          :origin-y="contextMenu.originY"
          @close="closeContextMenu"
        />
      </div>
      <svg v-if="dragWire" class="drag-wire-layer" aria-hidden="true">
        <path class="drag-wire-path" :d="dragWire.path" />
      </svg>
      <div v-if="dragWire" class="drag-wire-badge" :style="{left: `${dragWire.badgeX}px`, top: `${dragWire.badgeY}px`}">
        <ItemIcon :name="dragWire.itemName" :size="14" /><span>松开，扩展{{ dragWire.itemName }}</span>
      </div>
      <!-- 外置油氢与多级出口控制舱（抽离自右侧计算与布局面板，按需展开） -->
      <CascadeDock v-model:open="cascadeOpen" :w="w" />
    </div>
  </section>
</template>

<style scoped lang="scss">
.flow-shell { --flow-grid: color-mix(in srgb, var(--ds-text-primary) 5%, transparent); --flow-grid-major: color-mix(in srgb, var(--ds-text-primary) 9%, transparent); position: relative; display: flex; min-height: 0; height: 100%; }
.flow-palette { display: flex; width: clamp(168px, 16vw, 208px); flex: 0 0 auto; flex-direction: column; border-right: 1px solid var(--ds-border-subtle); background: color-mix(in srgb, var(--ds-bg-panel) 70%, transparent); }
.palette-head { display: flex; height: 36px; align-items: center; gap: 4px; padding: 0 8px 0 12px; color: var(--ds-text-primary); font-size: 13px; font-weight: 600; }
.palette-head > span { flex: 1; }
.view-switch { display: flex; gap: 2px; }
.view-switch .icon-button.is-on { background: var(--ds-active-bg); color: var(--ds-text-primary); }
.palette-tabs { display: grid; grid-template-columns: 1fr 1fr; gap: 3px; margin: 0 8px 6px; padding: 2px; border-radius: 2px; background: var(--ds-hover-bg); }
.palette-tab { height: 22px; border: 0; border-radius: 2px; background: transparent; color: var(--ds-text-muted); font-size: 11px; cursor: pointer; transition: background-color 140ms, color 140ms; }
.palette-tab:hover { color: var(--ds-text-primary); }
.palette-tab.is-active { background: var(--ds-bg-panel-elevated); color: var(--ds-text-primary); font-weight: 600; box-shadow: inset 0 0 0 1px var(--ds-border-default); }
.palette-search { margin: 0 8px 6px; width: auto; }
.palette-list { min-height: 0; flex: 1; overflow-y: auto; padding: 0 4px 8px; }
.palette-item { display: flex; width: 100%; align-items: center; gap: 8px; border: 1px solid transparent; border-radius: 2px; padding: 3px 6px; background: transparent; color: var(--ds-text-secondary); font-size: 12px; text-align: left; cursor: pointer; }
.palette-label { min-width: 0; flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.palette-item > svg { color: var(--ds-text-muted); opacity: 0; }
.palette-item:hover { background: var(--ds-hover-bg); color: var(--ds-text-primary); }
.palette-item:hover > svg { opacity: 1; }
.palette-item.is-target, .palette-item.is-input { color: var(--ds-text-primary); }
.palette-item.is-target::after { content: ''; width: 5px; height: 5px; border-radius: 50%; background: var(--ds-warning); }
.palette-item.is-input::after { content: ''; width: 5px; height: 5px; border-radius: 50%; background: var(--ds-brand); }
.palette-list.is-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(38px, 1fr)); align-content: start; gap: 3px; padding: 0 8px 8px; }
.is-grid .palette-item { position: relative; aspect-ratio: 1; justify-content: center; padding: 0; background: var(--ds-hover-bg); }
.is-grid .palette-item:hover { border-color: var(--ds-border-strong); background: var(--ds-active-bg); }
.is-grid .palette-item.is-target::after, .is-grid .palette-item.is-input::after { position: absolute; top: 3px; right: 3px; }
.palette-empty { padding: 16px 8px; color: var(--ds-text-muted); font-size: 12px; text-align: center; }
// 画布按自身宽度响应：窄时统计与次要文案先收敛，工具栏自动折行以确保数据集与生成模式（进料方式）始终完整可见可点。
.flow-stage { position: relative; min-width: 0; flex: 1; container: flow-stage / inline-size; }
.flow-canvas { width: 100%; height: 100%; }
.flow-overlay-top { position: absolute; top: 10px; left: 10px; right: 10px; z-index: 5; display: flex; flex-direction: column; gap: 6px; pointer-events: none; }
.flow-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; pointer-events: none; }
.tool-group { display: flex; min-width: 0; max-width: 100%; flex: 0 0 auto; align-items: center; gap: 4px; }
.tool-group.is-params { flex: 0 1 auto; }
.tool-group.is-view { flex: 0 0 auto; margin-left: auto; }
.tool-group > * { flex: 0 0 auto; }
.tool-group.is-params > .tool-select { flex: 0 1 auto; min-width: 0; }
.tool-select { width: 128px; }
.tool-select.dataset { width: 118px; }
.tool-select.dataset :deep(.qf-select-blank) { display: none; }
.tool-select.mode { width: 128px; }
.tool-select.short { width: 108px; }
.tool-select :deep(.n-base-selection) { --n-color: var(--ds-bg-panel-elevated) !important; --n-height: 28px !important; --n-font-size: 12px !important; }
.zone-legend { display: flex; flex-wrap: wrap; gap: 4px; max-width: 100%; pointer-events: none; }
.zone-legend > * { pointer-events: auto; }
.zone-chip { --zone: var(--ds-brand); display: inline-flex; height: 22px; align-items: center; gap: 5px; border: 1px solid color-mix(in srgb, var(--zone) 45%, transparent); border-radius: 2px; padding: 0 7px; background: color-mix(in srgb, var(--ds-bg-panel-elevated) 88%, var(--zone)); color: var(--ds-text-primary); font-size: 11px; cursor: pointer; transition: opacity 150ms, border-color 150ms; }
.zone-chip i { width: 8px; height: 8px; border-radius: 1px; background: var(--zone); }
.zone-chip span { color: var(--ds-text-muted); font-family: var(--ds-font-display); }
.zone-chip.is-active { border-color: var(--zone); box-shadow: inset 0 0 0 1px var(--zone); }
.zone-chip.is-muted { opacity: .45; }
.flow-toolbar > * { pointer-events: auto; }
.tool-button { display: inline-flex; height: 28px; align-items: center; gap: 5px; border: 1px solid var(--ds-border-default); border-radius: 2px; padding: 0 8px; background: var(--ds-bg-panel-elevated); color: var(--ds-text-secondary); font-size: 12px; cursor: pointer; transition: border-color 150ms, color 150ms; }
.tool-button.icon-only { width: 28px; justify-content: center; padding: 0; }
.tool-button.is-accent { border-color: color-mix(in srgb, var(--ds-brand) 55%, var(--ds-border-default)); color: var(--ds-brand); }
.tool-button:hover:not(:disabled) { border-color: var(--ds-border-strong); color: var(--ds-text-primary); }
.tool-button:disabled { opacity: .38; cursor: not-allowed; }
.panel-mode-switch { display: inline-flex; height: 28px; align-items: center; gap: 1px; padding: 2px; border: 1px solid var(--ds-border-default); border-radius: 2px; background: var(--ds-bg-panel-elevated); }
.panel-mode-tab { display: inline-flex; height: 22px; align-items: center; justify-content: center; gap: 4px; padding: 0 7px; border: 0; border-radius: 2px; background: transparent; color: var(--ds-text-muted); font-size: 11.5px; cursor: pointer; white-space: nowrap; transition: background-color 140ms, color 140ms; }
.panel-mode-tab:hover { color: var(--ds-text-primary); }
.panel-mode-tab.is-active { background: var(--ds-active-bg); color: var(--ds-text-primary); font-weight: 600; }
.bus-zoom-group { display: inline-flex; height: 28px; align-items: center; padding: 2px; border: 1px solid var(--ds-border-default); border-radius: 2px; background: var(--ds-bg-panel-elevated); }
.bus-zoom-btn { display: inline-flex; height: 22px; align-items: center; justify-content: center; border: 0; border-radius: 2px; background: transparent; color: var(--ds-text-secondary); cursor: pointer; transition: background-color 140ms, color 140ms; }
.bus-zoom-btn:hover:not(:disabled) { background: var(--ds-hover-bg); color: var(--ds-text-primary); }
.bus-zoom-btn:disabled { opacity: .36; cursor: not-allowed; }
.bus-zoom-step { width: 22px; padding: 0; }
.bus-zoom-val { min-width: 38px; padding: 0 4px; font-size: 11px; color: var(--ds-text-muted); }
.bus-zoom-val.is-scaled { color: var(--ds-brand); font-weight: 600; }
.col-trigger { gap: 4px; padding: 0 7px; }
.col-trigger-count { font-style: normal; font-size: 11px; color: var(--ds-brand); }
.col-picker { width: 224px; display: flex; flex-direction: column; gap: 6px; padding: 2px; }
.col-picker-head { display: flex; align-items: center; justify-content: space-between; padding-bottom: 4px; border-bottom: 1px solid var(--ds-border-subtle); font-size: 12px; color: var(--ds-text-primary); }
.col-reset { border: 0; padding: 0 4px; background: transparent; color: var(--ds-brand); font-size: 11px; cursor: pointer; }
.col-reset:hover { text-decoration: underline; }
.col-picker-item { display: flex; align-items: flex-start; gap: 8px; padding: 3px 4px; border-radius: 2px; cursor: pointer; }
.col-picker-item:hover { background: var(--ds-hover-bg); }
.col-picker-text { display: flex; flex-direction: column; gap: 1px; min-width: 0; }
.col-picker-text b { font-size: 12px; font-weight: 500; color: var(--ds-text-primary); line-height: 1.3; }
.col-picker-text small { font-size: 10.5px; color: var(--ds-text-muted); line-height: 1.3; }
.bus-menu-layer { position: absolute; inset: 0; z-index: 24; pointer-events: none; }
.bus-menu-layer > * { pointer-events: auto; }
.drag-wire-layer { position: absolute; inset: 0; z-index: 25; width: 100%; height: 100%; pointer-events: none; }
.drag-wire-path { fill: none; stroke: var(--ds-brand); stroke-width: 2; stroke-dasharray: 7 5; animation: drag-wire-pulse 650ms linear infinite; }
.drag-wire-badge { position: absolute; z-index: 26; display: inline-flex; align-items: center; gap: 5px; padding: 3px 8px; border: 1px solid var(--ds-border-strong); border-radius: 2px; background: var(--ds-bg-panel-elevated); color: var(--ds-text-primary); font-size: 11px; white-space: nowrap; pointer-events: none; }
@keyframes drag-wire-pulse { to { stroke-dashoffset: -12; } }
@media (prefers-reduced-motion: reduce) { .drag-wire-path { animation: none; } }
.icon-button { display: inline-flex; width: 22px; height: 22px; align-items: center; justify-content: center; border: 0; border-radius: 2px; background: transparent; color: var(--ds-text-muted); cursor: pointer; }
.icon-button:hover { background: var(--ds-hover-bg); color: var(--ds-text-primary); }
.flow-stats { display: inline-flex; height: 28px; flex: 0 0 auto; align-items: center; gap: 10px; margin-left: 4px; white-space: nowrap; border: 1px solid var(--ds-border-default); border-radius: 2px; padding: 0 10px; background: var(--ds-bg-panel-elevated); color: var(--ds-text-muted); font-size: 11px; }
.flow-stats strong { margin-right: 2px; color: var(--ds-text-primary); font-size: 13px; }
.flow-warning-badge { display: inline-flex; height: 28px; flex: 0 0 auto; align-items: center; gap: 5px; border: 1px solid color-mix(in srgb, var(--ds-warning) 55%, var(--ds-border-default)); border-radius: 2px; padding: 0 8px; background: color-mix(in srgb, var(--ds-warning) 10%, var(--ds-bg-panel-elevated)); color: var(--ds-warning); font-size: 11px; white-space: nowrap; cursor: help; }
.flow-warning-badge .badge-count { display: none; font-style: normal; font-weight: 600; }
.flow-cascade-badge { display: inline-flex; height: 28px; flex: 0 0 auto; align-items: center; gap: 5px; border: 1px solid var(--ds-border-default); border-radius: 2px; padding: 0 8px; background: var(--ds-bg-panel-elevated); font-size: 11px; white-space: nowrap; cursor: pointer; }
.flow-cascade-badge.is-ok { border-color: var(--ds-success-border); background: color-mix(in srgb, var(--ds-success) 10%, var(--ds-bg-panel-elevated)); color: var(--ds-success); }
.flow-cascade-badge.is-fail { border-color: var(--ds-error-border); background: color-mix(in srgb, var(--ds-error) 10%, var(--ds-bg-panel-elevated)); color: var(--ds-error); }
.warning-tooltip { max-width: 340px; display: flex; flex-direction: column; gap: 4px; font-size: 11.5px; line-height: 1.5; }
.warning-tooltip p { margin: 0; }
.flow-state { flex: 0 0 auto; color: var(--ds-text-muted); font-size: 11px; white-space: nowrap; }
@container flow-stage (max-width: 980px) { .flow-state { display: none; } .flow-cascade-badge span { display: none; } .flow-cascade-badge { padding: 0 6px; } }
@container flow-stage (max-width: 860px) { .flow-stats { display: none; } .tool-select.mode { width: 124px; } .tool-select.dataset { width: 108px; } .tool-select.short { width: 96px; } }
@container flow-stage (max-width: 620px) {
  .flow-warning-badge { gap: 4px; padding: 0 6px; }
  .flow-warning-badge .badge-label { display: none; }
  .flow-warning-badge .badge-count { display: inline; }
  .panel-mode-tab { width: 24px; padding: 0; }
  .panel-mode-tab span { display: none; }
  .bus-zoom-step { display: none; }
  .col-trigger { padding: 0 6px; }
  .col-trigger-text { display: none; }
  .palette-open-btn { width: 28px; justify-content: center; padding: 0; }
  .palette-open-btn span { display: none; }
  .tool-select.mode { width: 124px; }
  .tool-select.dataset { width: 102px; }
}
@container flow-stage (max-width: 460px) {
  .flow-overlay-top { top: 8px; left: 8px; right: 8px; gap: 4px; }
  .flow-toolbar { gap: 4px; }
  .tool-group.is-view { gap: 2px; }
  .tool-select.mode { width: 124px; }
  .tool-select.dataset { width: 98px; }
}
.flow-state.is-busy { color: var(--ds-brand); }
.flow-empty { position: relative; display: flex; height: 100%; flex-direction: column; align-items: center; justify-content: center; gap: 10px; color: var(--ds-text-muted); font-size: 13px; text-align: center; }
.flow-empty p { max-width: 320px; margin: 0; line-height: 1.7; }
.flow-field { --n-color: var(--ds-hover-bg) !important; --n-border-radius: 2px !important; --n-box-shadow-focus: none !important; }
:deep(.vue-flow__node-factory) { padding: 0; border: 0; background: transparent; }
:deep(.vue-flow__node.selected), :deep(.vue-flow__node:focus) { outline: none; box-shadow: none; }
:deep(.vue-flow__edge-path) { stroke-linecap: round; }
</style>
