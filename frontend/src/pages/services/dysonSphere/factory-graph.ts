import type {quant} from '../../../../wailsjs/go/models'
import {addRat, compareRat, isPositiveExactValue, parseExactNumber, parseExactOrNumber, parseExactText, ratToExactNumberLike} from './factory-exact'

// =============== 规范物料图展示 ===============
// 说明：只把后端守恒流图映射为画板节点、端口和坐标，并叠加未消费草稿原输入起点卡与锚点语义；不猜测产线连接。
// 边界：节点拖动仅影响展示；缺少规范图的旧快照必须重新量化，由后端重建流边。

export type FlowNodeKind = 'source' | 'production' | 'target' | 'leftover'

export interface FlowPort {
  id: string
  itemId: number
  name: string
  rate: number
  exact?: quant.ExactNumber
  deliverDeclared?: boolean
}

export interface FlowNodeOverlay {
  recipeName?: (recipeId: number) => string | undefined
  fixedSupplyOf?: (itemId: number) => {mode: 'exact' | 'cap'; ratePerMinute: number; rateExact?: string} | undefined
  pinnedRecipeOf?: (recipeId: number) => {machineCount?: number; ratePerMinute?: number; rateExact?: string} | undefined
  isExtensionRecipe?: (recipeId: number) => boolean
  isDeliverItem?: (itemId: number) => boolean
  seedInputs?: {itemId: number; ratePerMinute: number; rateExact?: string; mode: 'exact' | 'cap'}[]
}

export interface FlowNodeData {
  kind: FlowNodeKind
  itemId: number
  title: string
  recipeName?: string
  expectedRate: number
  expectedExact?: quant.ExactNumber
  related?: boolean
  dimmed?: boolean
  inputs: FlowPort[]
  outputs: FlowPort[]
  productionIndex?: number
  production?: quant.Production
  capacity?: quant.ProductionCapacity
  externalSource?: boolean
  derivedTarget?: boolean
  derivedExact?: quant.ExactNumber
  hasExplicitTarget?: boolean
  fixedSupply?: {mode: 'exact' | 'cap'; ratePerMinute: number; rateExact?: string}
  pinnedRecipe?: {machineCount?: number; ratePerMinute?: number; rateExact?: string}
  isExtension?: boolean
  isSeedInput?: boolean
  deliverDeclared?: boolean
  hasCascadeEdges?: boolean
}

export interface FlowLayoutNode {id: string; level: number; position: {x: number; y: number}; data: FlowNodeData}
export interface FlowLayoutEdge {id: string; source: string; target: string; sourceHandle: string; targetHandle: string; itemId: number; name: string; rate: number; exact?: quant.ExactNumber; cycle: boolean; consumptionTier?: number; consumptionOrder?: number}
export interface FlowLayout {nodes: FlowLayoutNode[]; edges: FlowLayoutEdge[]; notice: string}

// relatedFlowElements 职责：返回所选节点的有向上游和下游闭包；使用：画布关联高亮；边界：不把下游节点的其它独立上游支路纳入。
export const relatedFlowElements = (edges: FlowLayoutEdge[], selectedNode: string | null): {edgeIds: Set<string>; nodeIds: Set<string>} | null => {
  if (!selectedNode) return null
  const edgeIds = new Set<string>()
  const nodeIds = new Set<string>([selectedNode])
  const incoming = new Map<string, FlowLayoutEdge[]>()
  const outgoing = new Map<string, FlowLayoutEdge[]>()
  const addConnection = (map: Map<string, FlowLayoutEdge[]>, key: string, edge: FlowLayoutEdge): void => {
    const connections = map.get(key)
    if (connections) connections.push(edge)
    else map.set(key, [edge])
  }
  for (const edge of edges) {
    addConnection(incoming, edge.target, edge)
    addConnection(outgoing, edge.source, edge)
  }
  for (const direction of ['upstream', 'downstream'] as const) {
    const visited = new Set<string>([selectedNode])
    const queue = [selectedNode]
    while (queue.length) {
      const node = queue.shift()!
      const connections = direction === 'upstream' ? incoming.get(node) : outgoing.get(node)
      for (const edge of connections ?? []) {
        edgeIds.add(edge.id)
        const next = direction === 'upstream' ? edge.source : edge.target
        if (visited.has(next)) continue
        visited.add(next)
        nodeIds.add(next)
        queue.push(next)
      }
    }
  }
  return {edgeIds, nodeIds}
}

const COLUMN_GAP = 320
const ROW_GAP = 28
const PORT_HEIGHT = 22
const NODE_BASE = {source: 94, production: 158, target: 112, leftover: 94}

export const portId = (side: 'in' | 'out', itemId: number): string => `${side}-${itemId}`
const estimateHeight = (node: FlowLayoutNode): number => NODE_BASE[node.data.kind] + Math.max(node.data.inputs.length, node.data.outputs.length, 1) * PORT_HEIGHT

/** 职责：仅接收完整的配置满负荷数据；使用：节点映射；边界：不替旧快照推算缺失值，不把未提供显示成零产能。 */
function configuredCapacity(production: quant.Production | undefined): quant.ProductionCapacity | undefined {
  const capacity = production?.capacity
  if (capacity?.basis !== 'configured-full-load') return undefined
  const ratesOk = isPositiveExactValue(capacity.outputPerMinuteExact, capacity.outputPerMinute)
    && isPositiveExactValue(capacity.outputPerMachinePerMinuteExact, capacity.outputPerMachinePerMinute)
    && isPositiveExactValue(capacity.cyclesPerMinuteExact, capacity.cyclesPerMinute)
  const totals = [capacity.utilization, capacity.powerMw]
  return ratesOk && totals.every(value => Number.isFinite(value) && value >= 0) ? capacity : undefined
}

function seedExactOf(seed: {rateExact?: string}): quant.ExactNumber | undefined {
  const rat = parseExactText(seed.rateExact)
  return rat ? (ratToExactNumberLike(rat) as quant.ExactNumber) : undefined
}

/** 职责：按有理数优先判定流边流量严格为正；使用：buildFlowGraph 边合法性校验；边界：允许极小正精确值的浮点投影下溢至 0。 */
function isValidFlowEdgeRate(edge: quant.FlowEdge): boolean {
  if (!Number.isFinite(edge.ratePerMinute) || edge.ratePerMinute < 0) return false
  return isPositiveExactValue(edge.exact, edge.ratePerMinute)
}

/**
 * buildFlowGraph 展示后端的唯一规范物料图，并兼容呈现未接下游的草稿原输入卡片。
 * 逻辑流：1. 读取稳定节点与精确流边 => 2. 汇总边速率作为端口标签 => 3. 注入锚点/派生/循环元数据 => 4. 沿后端 SCC 层级排布。
 */
export function buildFlowGraph(
  plan: quant.Result | null,
  itemName: (id: number) => string,
  measure?: (id: string) => number | undefined,
  overlay?: FlowNodeOverlay,
): FlowLayout {
  const seeds = overlay?.seedInputs ?? []
  if (!plan) {
    if (!seeds.length) return {nodes: [], edges: [], notice: ''}
    const seedNodes: FlowLayoutNode[] = seeds.map((seed, index) => {
      const seedExact = seedExactOf(seed)
      return {
        id: `seed:${seed.itemId}`,
        level: 0,
        position: {x: 0, y: index * 140},
        data: {
          kind: 'source',
          itemId: seed.itemId,
          title: itemName(seed.itemId),
          expectedRate: seed.ratePerMinute,
          expectedExact: seedExact,
          inputs: [],
          outputs: [{id: portId('out', seed.itemId), itemId: seed.itemId, name: itemName(seed.itemId), rate: seed.ratePerMinute, exact: seedExact}],
          externalSource: true,
          fixedSupply: {mode: seed.mode, ratePerMinute: seed.ratePerMinute, rateExact: seed.rateExact},
          isSeedInput: true,
        },
      }
    })
    return {nodes: seedNodes, edges: [], notice: ''}
  }

  const graph = plan.flowGraph
  if (!graph) return {nodes: [], edges: [], notice: '此方案没有规范物流图，请重新计算；前端不会推测供需连接。'}

  const nodeIds = new Set(graph.nodes.map(node => node.id))
  const edgeIds = new Set(graph.edges.map(edge => edge.edgeId))
  if (nodeIds.size !== graph.nodes.length || edgeIds.size !== graph.edges.length || graph.nodes.some(node => node.kind === 'production' && !plan.productions[node.productionIndex]) || graph.edges.some(edge => !nodeIds.has(edge.sourceNodeId) || !nodeIds.has(edge.targetNodeId) || !isValidFlowEdgeRate(edge))) {
    return {nodes: [], edges: [], notice: '规范物流图不完整或含无效流量，请重新计算；未显示推测连线。'}
  }
  const cyclicComponents = new Set((graph.components ?? []).filter(component => component.cyclic).map(component => component.id))
  const componentOf = new Map(graph.nodes.map(node => [node.id, node.componentId]))
  const cascadeNodeIds = new Set<string>()
  const edges: FlowLayoutEdge[] = graph.edges.map(edge => {
    const tier = edge.consumptionTier && edge.consumptionTier > 0 ? edge.consumptionTier : undefined
    const order = edge.consumptionOrder && edge.consumptionOrder > 0 ? edge.consumptionOrder : undefined
    if (tier) {
      cascadeNodeIds.add(edge.sourceNodeId)
      cascadeNodeIds.add(edge.targetNodeId)
    }
    return {
      id: edge.edgeId,
      source: edge.sourceNodeId,
      target: edge.targetNodeId,
      sourceHandle: portId('out', edge.itemId),
      targetHandle: portId('in', edge.itemId),
      itemId: edge.itemId,
      name: itemName(edge.itemId),
      rate: edge.ratePerMinute,
      exact: edge.exact,
      cycle: componentOf.get(edge.sourceNodeId) === componentOf.get(edge.targetNodeId) && cyclicComponents.has(componentOf.get(edge.sourceNodeId) ?? ''),
      consumptionTier: tier,
      consumptionOrder: order,
    }
  })

  const planDeliverSet = new Set(plan.deliverItemIds ?? [])
  const isDeliverDeclared = (itemId: number): boolean =>
    overlay?.isDeliverItem ? overlay.isDeliverItem(itemId) : planDeliverSet.has(itemId)

  const ports = new Map<string, {inputs: Map<number, {rate: number; exact?: quant.ExactNumber; count: number}>; outputs: Map<number, {rate: number; exact?: quant.ExactNumber; count: number}>}>()
  for (const node of graph.nodes) ports.set(node.id, {inputs: new Map(), outputs: new Map()})
  const accumPort = (bucket: Map<number, {rate: number; exact?: quant.ExactNumber; count: number}>, itemId: number, rate: number, exact?: quant.ExactNumber): void => {
    const existing = bucket.get(itemId)
    if (!existing) {
      bucket.set(itemId, {rate, exact, count: 1})
      return
    }
    const prevRat = parseExactNumber(existing.exact)
    const nextRat = parseExactNumber(exact)
    const mergedExact = prevRat && nextRat ? (ratToExactNumberLike(addRat(prevRat, nextRat)) as quant.ExactNumber) : undefined
    bucket.set(itemId, {rate: existing.rate + rate, exact: mergedExact, count: existing.count + 1})
  }
  for (const edge of edges) {
    accumPort(ports.get(edge.target)!.inputs, edge.itemId, edge.rate, edge.exact)
    accumPort(ports.get(edge.source)!.outputs, edge.itemId, edge.rate, edge.exact)
  }

  // 查找各边界精确速率索引（当端口聚合了多条边时，直接采用后端精确汇总值）。
  const rawExactMap = new Map<number, quant.ExactNumber>()
  for (const r of plan.rawInputs ?? []) if (r.exact) rawExactMap.set(r.itemId, r.exact)
  const targetExactMap = new Map<number, quant.ExactNumber>()
  for (const t of plan.targets ?? []) if (t.exact) targetExactMap.set(t.itemId, t.exact)
  const leftoverExactMap = new Map<number, quant.ExactNumber>()
  for (const l of plan.leftovers ?? []) if (l.exact) leftoverExactMap.set(l.itemId, l.exact)
  const derivedMap = new Map<number, quant.DerivedTarget>()
  for (const d of plan.derivedTargets ?? []) derivedMap.set(d.itemId, d)
  const derivedIds = new Set(plan.derivedTargetItemIds ?? [])

  const toPorts = (
    rates: Map<number, {rate: number; exact?: quant.ExactNumber; count: number}>,
    side: 'in' | 'out',
    production?: quant.Production,
    boundaryExact?: Map<number, quant.ExactNumber>,
  ): FlowPort[] => {
    const prodExact = new Map<number, quant.ExactNumber>()
    if (production) {
      for (const item of (side === 'in' ? production.inputs : production.outputs) ?? []) {
        if (item.exact) prodExact.set(item.itemId, item.exact)
      }
    }
    return [...rates.entries()].sort(([a], [b]) => a - b).map(([itemId, info]) => ({
      id: portId(side, itemId),
      itemId,
      name: itemName(itemId),
      rate: info.rate,
      exact: prodExact.get(itemId) ?? boundaryExact?.get(itemId) ?? info.exact,
      deliverDeclared: side === 'out' && isDeliverDeclared(itemId) ? true : undefined,
    }))
  }

  const levels = new Map(graph.nodes.map(node => [node.id, node.level]))
  const nodes: FlowLayoutNode[] = graph.nodes.map(node => {
    const production = node.kind === 'production' ? plan.productions[node.productionIndex] : undefined
    const nodePorts = ports.get(node.id)!
    const kind: FlowNodeKind = node.kind === 'production' ? 'production' : node.kind === 'target-sink' ? 'target' : node.kind === 'leftover-sink' ? 'leftover' : 'source'
    const boundaryExact = kind === 'source' ? rawExactMap : kind === 'target' ? targetExactMap : kind === 'leftover' ? leftoverExactMap : undefined
    const inputs = toPorts(nodePorts.inputs, 'in', production, boundaryExact)
    const outputs = toPorts(nodePorts.outputs, 'out', production, boundaryExact)
    const derived = kind === 'target' ? derivedMap.get(node.itemId) : undefined
    const isDerived = kind === 'target' && (derivedIds.has(node.itemId) || Boolean(derived))
    const expectedExact = production?.outputExact ?? boundaryExact?.get(node.itemId) ?? (kind === 'source' ? outputs[0]?.exact : inputs[0]?.exact)
    const totalRate = production?.outputCount ?? (kind === 'source' ? outputs : inputs).reduce((sum, port) => sum + port.rate, 0)
    let hasExplicitTarget = false
    if (kind === 'target') {
      if (!isDerived) {
        hasExplicitTarget = true
      } else if (derived) {
        const totalRat = parseExactOrNumber(expectedExact, totalRate)
        const derivedRat = parseExactOrNumber(derived.exact, derived.ratePerMinute)
        hasExplicitTarget = totalRat && derivedRat ? compareRat(totalRat, derivedRat) > 0 : totalRate - derived.ratePerMinute > 1e-9
      }
    }
    const recipeName = production ? overlay?.recipeName?.(production.recipeId) : undefined
    return {
      id: node.id,
      level: node.level,
      position: {x: 0, y: 0},
      data: {
        kind,
        itemId: node.itemId,
        title: itemName(node.itemId),
        recipeName,
        expectedRate: totalRate,
        expectedExact,
        inputs,
        outputs,
        productionIndex: production ? node.productionIndex : undefined,
        production,
        capacity: configuredCapacity(production),
        externalSource: node.kind === 'external-source',
        derivedTarget: isDerived,
        derivedExact: derived?.exact,
        hasExplicitTarget,
        fixedSupply: kind === 'source' ? overlay?.fixedSupplyOf?.(node.itemId) : undefined,
        pinnedRecipe: production ? overlay?.pinnedRecipeOf?.(production.recipeId) : undefined,
        isExtension: production ? overlay?.isExtensionRecipe?.(production.recipeId) : false,
        deliverDeclared: isDeliverDeclared(node.itemId) ? true : undefined,
        hasCascadeEdges: cascadeNodeIds.has(node.id) ? true : undefined,
      },
    }
  })

  // 把尚无消费边的草稿原输入起点挂在第 0 列，便于用户在画布中直接右键向后扩展。
  const existingSourceItems = new Set(nodes.filter(n => n.data.kind === 'source').map(n => n.data.itemId))
  for (const seed of seeds) {
    if (existingSourceItems.has(seed.itemId)) continue
    const id = `seed:${seed.itemId}`
    const seedExact = seedExactOf(seed)
    levels.set(id, 0)
    nodes.push({
      id,
      level: 0,
      position: {x: 0, y: 0},
      data: {
        kind: 'source',
        itemId: seed.itemId,
        title: itemName(seed.itemId),
        expectedRate: seed.ratePerMinute,
        expectedExact: seedExact,
        inputs: [],
        outputs: [{id: portId('out', seed.itemId), itemId: seed.itemId, name: itemName(seed.itemId), rate: seed.ratePerMinute, exact: seedExact}],
        externalSource: true,
        fixedSupply: {mode: seed.mode, ratePerMinute: seed.ratePerMinute, rateExact: seed.rateExact},
        isSeedInput: true,
      },
    })
  }

  layout(nodes, edges, levels, node => measure?.(node.id) ?? estimateHeight(node))
  return {nodes, edges, notice: ''}
}

// =============== 画板分层 ===============
// 说明：后端完成 SCC 缩并与上游到下游层级；前端只在同列按已知上游的流量重心排序，减少视觉交叉。
// 边界：循环边完整保留并用虚线标识，不以 DFS 回边删除真实依赖，不把坐标回传为生成输入。
function layout(nodes: FlowLayoutNode[], edges: FlowLayoutEdge[], levels: Map<string, number>, nodeHeight: (node: FlowLayoutNode) => number): void {
  const columns = new Map<number, FlowLayoutNode[]>()
  for (const node of nodes) {
    const column = levels.get(node.id) ?? 0
    columns.set(column, [...(columns.get(column) ?? []), node])
  }
  const incoming = new Map<string, FlowLayoutEdge[]>()
  for (const edge of edges) if (!edge.cycle) incoming.set(edge.target, [...(incoming.get(edge.target) ?? []), edge])
  const centerY = new Map<string, number>()
  for (const column of [...columns.keys()].sort((a, b) => a - b)) {
    const list = columns.get(column) ?? []
    const weight = (node: FlowLayoutNode, order: number): number => {
      const parents = (incoming.get(node.id) ?? []).filter(edge => centerY.has(edge.source))
      const total = parents.reduce((sum, edge) => sum + edge.rate, 0)
      return total > 0 ? parents.reduce((sum, edge) => sum + centerY.get(edge.source)! * edge.rate, 0) / total : order * 1000
    }
    const sorted = list.map((node, order) => ({node, key: weight(node, order), order})).sort((a, b) => a.key - b.key || a.order - b.order).map(entry => entry.node)
    let y = 0
    for (const node of sorted) {
      const height = nodeHeight(node)
      node.position = {x: column * COLUMN_GAP, y}
      centerY.set(node.id, y + height / 2)
      y += height + ROW_GAP
    }
    const offset = y / 2
    for (const node of sorted) {
      node.position.y -= offset
      centerY.set(node.id, (centerY.get(node.id) ?? 0) - offset)
    }
  }
}
