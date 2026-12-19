import type {FlowLayout, FlowLayoutEdge, FlowLayoutNode} from './factory-graph'

// =============== 总线量化表列配置 ===============
// 说明：流向轨固定在左侧，所有数据列均可排序。产物/配方始终显示，其余列可独立隐藏。
export type BusColumnKey = 'rate' | 'machine' | 'spray' | 'load' | 'actions'
export type BusTableColumnKey = 'item' | BusColumnKey

export type BusColumnVisibility = Record<BusColumnKey, boolean>

export const DEFAULT_BUS_COLUMNS: BusColumnVisibility = {
  rate: true,
  machine: true,
  spray: true,
  load: true,
  actions: true,
}

export const BUS_TABLE_COLUMNS: Record<BusTableColumnKey, {
  label: string
  gridWidth: string
  minWidth: number
  desc?: string
  alignRight?: boolean
}> = {
  item: {label: '产物 / 配方', gridWidth: 'minmax(176px, 1.8fr)', minWidth: 180},
  rate: {label: '速率 / 带数', gridWidth: 'minmax(86px, 116px)', minWidth: 88, alignRight: true, desc: '期望净产率、满载上限与传送带折算'},
  machine: {label: '生产设备', gridWidth: 'minmax(82px, 112px)', minWidth: 84, desc: '整数台数、设备切换与锁定微调'},
  spray: {label: '增产喷涂', gridWidth: 'minmax(78px, 112px)', minWidth: 80, desc: '喷涂模式与增产点数切换'},
  load: {label: '负载与功耗', gridWidth: 'minmax(100px, 152px)', minWidth: 102, desc: '期望功耗、负载刻度与可复用余量'},
  actions: {label: '操作', gridWidth: 'minmax(96px, 116px)', minWidth: 98, alignRight: true, desc: '锁定、设为目标、外供与向后扩展入口'},
}

export const DEFAULT_BUS_COLUMN_ORDER: readonly BusTableColumnKey[] = Object.keys(BUS_TABLE_COLUMNS) as BusTableColumnKey[]

// 保留旧偏好的有效顺序，忽略重复或失效的列键，新列接在末尾。
export function normalizeBusColumnOrder(value: unknown): BusTableColumnKey[] {
  const order = new Set<BusTableColumnKey>()
  if (Array.isArray(value)) {
    for (const valueKey of value) {
      const key = DEFAULT_BUS_COLUMN_ORDER.find(column => column === valueKey)
      if (key) order.add(key)
    }
  }
  for (const key of DEFAULT_BUS_COLUMN_ORDER) order.add(key)
  return [...order]
}

// 按可见列的落点移动。隐藏列保留在完整顺序中，恢复显示时沿用其位置。
export function moveBusColumn(order: readonly BusTableColumnKey[], source: BusTableColumnKey, target: BusTableColumnKey, after: boolean): BusTableColumnKey[] {
  if (source === target || !order.includes(source) || !order.includes(target)) return [...order]
  const next = order.filter(key => key !== source)
  next.splice(next.indexOf(target) + Number(after), 0, source)
  return next
}

// =============== 总线量化表轨道模型 ===============
// 说明：把规范物料图（FlowLayout）拆分为「顶置外部供给方框 + 表体产线/目标行」，并计算左侧竖直总线与区间复用轨道坐标。
// 边界：只做确定性展示排布，不改变求解器边集；跨行循环边完整保留，自循环边保留在节点行徽标中。

export interface BusSourceTrack {
  node: FlowLayoutNode
  x: number
  edges: FlowLayoutEdge[]
}

export interface BusMidTrack {
  sourceNodeId: string
  slot: number
  x: number
  minRow: number
  maxRow: number
  edges: FlowLayoutEdge[]
}

export interface BusTableModel {
  sources: FlowLayoutNode[]
  bodyRows: FlowLayoutNode[]
  sourceTracks: BusSourceTrack[]
  incoming: Map<string, FlowLayoutEdge[]>
  outgoing: Map<string, FlowLayoutEdge[]>
  midTracks: BusMidTrack[]
  midStartX: number
  midCols: number
  sourceBoxWidth: number
  railWidth: number
}

export interface BusDirectedRelation {
  selectedId: string
  upNodes: Set<string>
  downNodes: Set<string>
  upEdges: Set<string>
  downEdges: Set<string>
  allNodes: Set<string>
}

// =============== 传送带运力折算 ===============
// 说明：按戴森球计划 1/2/3 级传送带（6/12/30 格每秒 => 360/720/1800 每分钟）估算单层所需带数。
export const beltSpeedPerMinute = (beltLv: number): number => {
  if (beltLv === 3) return 1800
  if (beltLv === 2) return 720
  return 360
}

export const formatBeltCount = (rate: number, beltLv: number): string => {
  if (!Number.isFinite(rate) || rate <= 0) return '0'
  const belts = rate / beltSpeedPerMinute(beltLv)
  if (belts >= 100) return Math.round(belts).toString()
  if (belts >= 10) return belts.toFixed(1).replace(/\.0$/, '')
  if (belts >= 0.01) return belts.toFixed(2).replace(/0$/, '').replace(/\.0$/, '')
  return '<0.01'
}

// =============== 有向上下游闭环计算 ===============
// 说明：将选中节点的有向上游与下游分别归集，总线量化表以绿虚线标识上游供给、主色虚线标识下游消费。
export const computeDirectedRelation = (
  {incoming, outgoing}: Pick<BusTableModel, 'incoming' | 'outgoing'>,
  selectedId: string | null,
): BusDirectedRelation | null => {
  if (!selectedId) return null
  const upNodes = new Set<string>()
  const downNodes = new Set<string>()
  const upEdges = new Set<string>()
  const downEdges = new Set<string>()
  const walk = (direction: 'up' | 'down', nodeSet: Set<string>, edgeSet: Set<string>): void => {
    const visited = new Set<string>([selectedId])
    const queue = [selectedId]
    for (let cursor = 0; cursor < queue.length; cursor += 1) {
      const current = queue[cursor]
      const list = direction === 'up' ? incoming.get(current) : outgoing.get(current)
      for (const edge of list ?? []) {
        edgeSet.add(edge.id)
        const next = direction === 'up' ? edge.source : edge.target
        if (visited.has(next)) continue
        visited.add(next)
        nodeSet.add(next)
        queue.push(next)
      }
    }
  }
  walk('up', upNodes, upEdges)
  walk('down', downNodes, downEdges)
  const allNodes = new Set<string>([selectedId, ...upNodes, ...downNodes])
  return {selectedId, upNodes, downNodes, upEdges, downEdges, allNodes}
}

// =============== 轨道排布与区间复用 ===============
// 逻辑流：1. 分离顶置外部供给与表体行 => 2. 表体行按 SCC 层级与流图纵向序排列 => 3. 外部供给按槽分配独立竖轨 => 4. 中间产物按消费区间复用竖轨压缩宽度。
export const buildBusTableModel = (graph: FlowLayout): BusTableModel => {
  const sources = graph.nodes
    .filter(node => node.data.kind === 'source')
    .sort((a, b) => a.position.y - b.position.y || a.data.itemId - b.data.itemId)

  const kindOrder: Record<string, number> = {production: 0, target: 1, leftover: 2}
  const bodyRows = graph.nodes
    .filter(node => node.data.kind !== 'source')
    .sort((a, b) => a.level - b.level || (kindOrder[a.data.kind] ?? 9) - (kindOrder[b.data.kind] ?? 9) || a.position.y - b.position.y)

  const rowIndex = new Map<string, number>(bodyRows.map((node, index) => [node.id, index]))

  // 规范边只遍历一次。关联查询保留自环和全部节点，轨道仅使用指向表体的跨行边。
  const incoming = new Map<string, FlowLayoutEdge[]>()
  const outgoing = new Map<string, FlowLayoutEdge[]>()
  const trackEdges = new Map<string, FlowLayoutEdge[]>()
  const append = (index: Map<string, FlowLayoutEdge[]>, id: string, edge: FlowLayoutEdge): void => {
    const edges = index.get(id)
    if (edges) edges.push(edge)
    else index.set(id, [edge])
  }
  for (const edge of graph.edges) {
    append(incoming, edge.target, edge)
    append(outgoing, edge.source, edge)
    if (edge.source !== edge.target && rowIndex.has(edge.target)) append(trackEdges, edge.source, edge)
  }

  // 外部供给较多时略微收紧源头块间距，避免左侧轨道区挤压数据列。
  const compactSources = sources.length > 5
  const sourcePitch = compactSources ? 46 : 52
  const sourceBoxWidth = compactSources ? 42 : 46
  const sourceStartX = Math.ceil(sourceBoxWidth / 2) + 10

  const sourceTracks: BusSourceTrack[] = sources.map((node, index) => ({
    node,
    x: sourceStartX + index * sourcePitch,
    edges: trackEdges.get(node.id) ?? [],
  }))

  // 为每个产出中间物料给其它表体行的节点计算 [minRow, maxRow] 生命区间。
  interface RawInterval {
    sourceNodeId: string
    edges: FlowLayoutEdge[]
    minRow: number
    maxRow: number
    slot: number
  }
  const intervals: RawInterval[] = []
  for (const [index, row] of bodyRows.entries()) {
    const outEdges = trackEdges.get(row.id)
    if (!outEdges?.length) continue
    let minRow = index
    let maxRow = index
    for (const edge of outEdges) {
      const target = rowIndex.get(edge.target) ?? index
      minRow = Math.min(minRow, target)
      maxRow = Math.max(maxRow, target)
    }
    intervals.push({sourceNodeId: row.id, edges: outEdges, minRow, maxRow, slot: 0})
  }
  intervals.sort((a, b) => a.minRow - b.minRow || (b.maxRow - b.minRow) - (a.maxRow - a.minRow))

  const slotEnds: number[] = []
  for (const iv of intervals) {
    const reusable = slotEnds.findIndex(end => end < iv.minRow)
    if (reusable === -1) {
      iv.slot = slotEnds.length
      slotEnds.push(iv.maxRow)
    } else {
      iv.slot = reusable
      slotEnds[reusable] = iv.maxRow
    }
  }

  const midPitch = 20
  const midCols = slotEnds.length
  const midStartX = sources.length
    ? sourceStartX + (sources.length - 1) * sourcePitch + Math.ceil(sourceBoxWidth / 2) + 16
    : 22

  const midTracks: BusMidTrack[] = intervals.map(iv => ({
    sourceNodeId: iv.sourceNodeId,
    slot: iv.slot,
    // 槽位编号越小放越靠左，跨度最长的中间流靠近外侧，短跨度贴近表体左缘减少跨线交叉。
    x: midStartX + (midCols - 1 - iv.slot) * midPitch,
    minRow: iv.minRow,
    maxRow: iv.maxRow,
    edges: iv.edges,
  }))

  const railWidth = Math.max(
    84,
    midCols > 0
      ? midStartX + (midCols - 1) * midPitch + 22
      : sources.length
        ? sourceStartX + (sources.length - 1) * sourcePitch + Math.ceil(sourceBoxWidth / 2) + 16
        : 84,
  )

  return {
    sources,
    bodyRows,
    sourceTracks,
    incoming,
    outgoing,
    midTracks,
    midStartX,
    midCols,
    sourceBoxWidth,
    railWidth,
  }
}
