import type {blueprint} from '../../wailsjs/go/models'
import type {AlgoVizBuilding, AlgoVizIconRole, AlgoVizOperation} from '../packages/algorithm-viz/src'

// =============== 完整蓝图的协作式回放准备 ===============
// 说明：保留全部记录与跨批连接，分批建立身份索引、边界带标记拓扑和新旧差量；期间让出主线程供绘制和交互。
// 边界：只准备数据，不操作场景或镜像；任务变化时丢弃尚未提交的差量，不截断建筑数量。
export const ALGORITHM_REPLAY_CHUNK = 512

export interface AlgorithmMirrorEntry {
  readonly building: AlgoVizBuilding
  readonly index?: number
}

export interface AlgorithmReplayDiff {
  readonly removes: AlgoVizOperation[]
  readonly replaces: AlgoVizOperation[]
  readonly adds: AlgoVizOperation[]
}

/** 传送带边界图标解析结果：仅开放原料入口（input）或开放成品/余量出口（output）保留，一实体一图标。 */
export interface BeltBoundaryMarker {
  readonly itemId: number
  readonly role: AlgoVizIconRole
}

type BeltTopologyRecord = Pick<blueprint.Building, 'index' | 'itemId' | 'inputObjIdx' | 'outputObjIdx' | 'parameters'>

/** 附着在传送带上的透传装置（流速监测器、喷涂机）：不构成物料上下游端点，统计拓扑连接时忽略涉及它们的边。 */
const BELT_ATTACHMENT_ITEMS = new Set([2030, 2313])

/** 让浏览器处理输入与绘制；隐藏页面也能完成，不依赖会暂停的动画帧。 */
export const yieldAlgorithmReplay = (): Promise<void> => new Promise(resolve => { window.setTimeout(resolve, 0) })

const sameBuilding = (a: AlgoVizBuilding, b: AlgoVizBuilding): boolean => {
  const near = (p?: number, q?: number): boolean => Math.abs((p ?? 0) - (q ?? 0)) < 1e-3
  return a.itemId === b.itemId && a.modelIndex === b.modelIndex && a.areaIndex === b.areaIndex && a.group === b.group
    && Boolean(a.temporary) === Boolean(b.temporary) && a.outputId === b.outputId
    && (a.recipeId ?? 0) === (b.recipeId ?? 0)
    && (a.iconItemId ?? 0) === (b.iconItemId ?? 0)
    && a.iconRole === b.iconRole
    && near(a.x, b.x) && near(a.y, b.y) && near(a.z, b.z) && near(a.x2, b.x2) && near(a.y2, b.y2) && near(a.z2, b.z2)
    && Math.abs((a.yaw ?? 0) - (b.yaw ?? 0)) < 0.01
}

/** 传送带原始标记物品：只认传送带（2001~2003）且参数不少于二的记录，与后端同一规则；其他建筑的参数含义不同。 */
export const beltMarkerItem = (record: Pick<blueprint.Building, 'itemId' | 'parameters'>): number | undefined => {
  if (record.itemId < 2001 || record.itemId > 2003 || (record.parameters?.length ?? 0) < 2) return undefined
  const item = record.parameters[0]
  return item > 0 ? item : undefined
}

const linkMaterialEdge = (
  from: BeltTopologyRecord,
  to: BeltTopologyRecord,
  hasUpstream: Set<number>,
  hasDownstream: Set<number>,
): void => {
  if (from.index < 0 || to.index < 0 || from.index === to.index) return
  if (BELT_ATTACHMENT_ITEMS.has(from.itemId) || BELT_ATTACHMENT_ITEMS.has(to.itemId)) return
  hasDownstream.add(from.index)
  hasUpstream.add(to.index)
}

const recordEdges = (
  record: BeltTopologyRecord,
  byIndex: ReadonlyMap<number, BeltTopologyRecord>,
  hasUpstream: Set<number>,
  hasDownstream: Set<number>,
): void => {
  if (record.inputObjIdx >= 0 && record.inputObjIdx !== record.index) {
    const upstream = byIndex.get(record.inputObjIdx)
    if (upstream) linkMaterialEdge(upstream, record, hasUpstream, hasDownstream)
  }
  if (record.outputObjIdx >= 0 && record.outputObjIdx !== record.index) {
    const downstream = byIndex.get(record.outputObjIdx)
    if (downstream) linkMaterialEdge(record, downstream, hasUpstream, hasDownstream)
  }
}

const classifyBeltMarker = (
  record: BeltTopologyRecord,
  hasUpstream: ReadonlySet<number>,
  hasDownstream: ReadonlySet<number>,
): BeltBoundaryMarker | undefined => {
  const itemId = beltMarkerItem(record)
  if (itemId === undefined) return undefined
  const upstream = hasUpstream.has(record.index)
  const downstream = hasDownstream.has(record.index)
  if (!upstream && downstream) return {itemId, role: 'input'}
  if (upstream && !downstream) return {itemId, role: 'output'}
  return undefined
}

/**
 * 按完整蓝图记录拓扑筛选有意义的传送带出入口图标（与后端正式预览使用同一规则）：
 * - 按 record.index 建索引，计入 inputObjIdx → 本记录 与 本记录 → outputObjIdx 的真实物料连接（含分拣器、分流器、存储、物流塔等）；
 * - 忽略负索引、自引用、缺失端及涉及 2030 流速监测器、2313 喷涂机的附着关系；
 * - 仅带有效标记的传送带保留：无上游且有下游为 input，有上游且无下游为 output，双有或双无隐藏。
 */
export const resolveBeltBoundaryMarkers = (buildings: readonly BeltTopologyRecord[]): Map<number, BeltBoundaryMarker> => {
  const byIndex = new Map<number, BeltTopologyRecord>()
  for (const record of buildings) {
    if (record.index >= 0) byIndex.set(record.index, record)
  }
  const hasUpstream = new Set<number>()
  const hasDownstream = new Set<number>()
  for (const record of buildings) recordEdges(record, byIndex, hasUpstream, hasDownstream)
  const markers = new Map<number, BeltBoundaryMarker>()
  for (const record of buildings) {
    const marker = classifyBeltMarker(record, hasUpstream, hasDownstream)
    if (marker) markers.set(record.index, marker)
  }
  return markers
}

/** 准备完整差量；身份索引与边界带拓扑先于建筑转换，避免跨批或超出旧阈值的带连接丢失。取消返回 null，原镜像保持原样。 */
export const prepareAlgorithmReplay = async (
  buildings: readonly blueprint.Building[],
  mirror: ReadonlyMap<string, AlgorithmMirrorEntry>,
  groups: ReadonlyMap<number, number>,
  isCurrent: () => boolean,
  yieldControl: () => Promise<void> = yieldAlgorithmReplay,
): Promise<AlgorithmReplayDiff | null> => {
  if (!isCurrent()) return null
  const idOfIndex = new Map<number, string>()
  const byIndex = new Map<number, BeltTopologyRecord>()
  const hasUpstream = new Set<number>()
  const hasDownstream = new Set<number>()
  const seen = new Set<string>()
  const removes: AlgoVizOperation[] = [], replaces: AlgoVizOperation[] = [], adds: AlgoVizOperation[] = []
  let work = 0
  for (const [id, entry] of mirror) {
    if (entry.index !== undefined) idOfIndex.set(entry.index, id)
    if (++work % ALGORITHM_REPLAY_CHUNK === 0) { await yieldControl(); if (!isCurrent()) return null }
  }
  for (const building of buildings) {
    if (!idOfIndex.has(building.index)) idOfIndex.set(building.index, `bp:${building.index}`)
    if (building.index >= 0) byIndex.set(building.index, building)
    if (++work % ALGORITHM_REPLAY_CHUNK === 0) { await yieldControl(); if (!isCurrent()) return null }
  }
  for (const record of buildings) {
    recordEdges(record, byIndex, hasUpstream, hasDownstream)
    if (++work % ALGORITHM_REPLAY_CHUNK === 0) { await yieldControl(); if (!isCurrent()) return null }
  }
  for (const record of buildings) {
    const id = idOfIndex.get(record.index) as string
    seen.add(id)
    const boundaryMarker = classifyBeltMarker(record, hasUpstream, hasDownstream)
    const building: AlgoVizBuilding = {
      itemId: record.itemId, modelIndex: record.modelIndex, x: record.localOffset.x, y: record.localOffset.y, z: record.localOffset.z,
      x2: record.localOffset2.x, y2: record.localOffset2.y, z2: record.localOffset2.z, yaw: record.yaw, areaIndex: record.areaIndex,
      group: groups.get(record.index) ?? -1, temporary: false,
      outputId: record.outputObjIdx >= 0 ? idOfIndex.get(record.outputObjIdx) : undefined, index: record.index,
      recipeId: record.recipeId > 0 ? record.recipeId : undefined,
      iconItemId: boundaryMarker?.itemId,
      iconRole: boundaryMarker?.role,
    }
    const previous = mirror.get(id)
    if (!previous) adds.push({type: 'add', id, building})
    else if (!sameBuilding(previous.building, building)) replaces.push({type: 'replace', id, building})
    if (++work % ALGORITHM_REPLAY_CHUNK === 0) { await yieldControl(); if (!isCurrent()) return null }
  }
  for (const id of mirror.keys()) {
    if (!seen.has(id)) removes.push({type: 'remove', id})
    if (++work % ALGORITHM_REPLAY_CHUNK === 0) { await yieldControl(); if (!isCurrent()) return null }
  }
  return isCurrent() ? {removes, replaces, adds} : null
}
