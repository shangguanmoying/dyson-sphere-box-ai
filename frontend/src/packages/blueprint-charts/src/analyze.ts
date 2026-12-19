import type {BlueprintArea, BlueprintBuilding, BlueprintData} from '../../dsp-blueprint-editor/dsp-blueprint-editor.esm'
import {buildingKind, resolveModelKey} from '../../algorithm-viz/src/catalog'
import vanilla from './data/vanilla.json'
import {OccupancyGrid} from './occupancy'
import {eastGridScale, projectFootprint, toPhysicalPoint} from './footprints'
import {measureAreaInventory} from './inventory'
import {measureAreaProduction, recipeProductIds} from './production'
import {includeSpriteBounds} from './sprites'
import type {AnalysisOptions, ChartBuilding, ChartSegment, FloorplanArea, FloorplanScene} from './types'

const names: Readonly<Record<number, string>> = vanilla.items
const speeds: Readonly<Record<number, number>> = vanilla.speeds
const recipes: Readonly<Record<number, {factories: number[]; outputs: Record<number, number>; ticks: number}>> = vanilla.recipes
const isBelt = (id: number) => id >= 2001 && id <= 2003
const isSorter = (id: number) => id >= 2011 && id <= 2014
const isTower = (id: number) => id === 2103 || id === 2104

// 只从使用该配方的实际设备识别产物。研究态实验室可能保留上次选择的配方。
function activeRecipe(building: BlueprintBuilding) {
  const recipe = recipes[building.recipeId]
  return recipe?.factories.includes(building.itemId) && building.parameters?.researchMode !== 2 ? recipe : undefined
}

function selectProduct(doc: BlueprintData, requested: number | null | undefined): FloorplanScene['product'] {
  const rates = new Map<number, number | null>()
  for (const building of doc.buildings) {
    const recipe = activeRecipe(building)
    if (!recipe) continue
    for (const [key, count] of Object.entries(recipe.outputs)) {
      const id = Number(key), previous = rates.get(id)
      const rate = recipe.ticks > 0 && speeds[building.itemId] > 0
        ? 3600 * speeds[building.itemId] * count / recipe.ticks : null
      rates.set(id, previous === null || rate === null ? null : (previous ?? 0) + rate)
    }
  }
  const id = requested === undefined
    ? doc.header.icons.find(item => rates.has(item)) ?? (rates.size === 1 ? rates.keys().next().value : undefined)
    : requested
  if (id == null) return null
  if (!Number.isSafeInteger(id) || id < 1) throw new Error('物品编号必须是正整数')
  return {id, name: names[id] ?? `物品 ${id}`, baseProductionPerMinute: rates.get(id) ?? null}
}

// 沿目标物品的带标记和出料臂追踪有向带链。遇到明确的其他物料标记、非带设施或已访问的节点即停止。
function traceProduct(buildings: readonly BlueprintBuilding[], byId: Map<number, BlueprintBuilding>, item?: number) {
  const machines = new Set<number>(), belts = new Set<number>(), sorters = new Set<number>()
  if (item === undefined) return {machines, belts, sorters}
  const roots: number[] = []
  for (const b of buildings) {
    if (activeRecipe(b)?.outputs[item]) machines.add(b.index)
    if (isBelt(b.itemId) && b.parameters?.iconId === item) roots.push(b.index)
  }
  for (const b of buildings) {
    if (!isSorter(b.itemId) || !machines.has(b.inputObjIdx) || (b.filterId && b.filterId !== item)) continue
    const from = byId.get(b.inputObjIdx)!, to = byId.get(b.outputObjIdx)
    if (!to || !isBelt(to.itemId)) continue
    if (Object.keys(recipes[from.recipeId].outputs).length > 1 && b.filterId !== item && to.parameters?.iconId !== item) continue
    sorters.add(b.index)
    roots.push(to.index)
  }
  for (const root of roots) {
    let at = byId.get(root)
    while (at && isBelt(at.itemId) && !belts.has(at.index)) {
      if (at.parameters?.iconId && at.parameters.iconId !== item) break
      belts.add(at.index)
      at = byId.get(at.outputObjIdx)
    }
  }
  return {machines, belts, sorters}
}

function latitudeAtOrigin(doc: BlueprintData, area: BlueprintArea, options: AnalysisOptions, effectiveAreaCount: number): number | undefined {
  const provided = options.areaLatitudes?.[area.index]
  if (provided !== undefined) {
    if (!Number.isFinite(provided) || Math.abs(provided) > 90) throw new Error('Area 纬度须在 -90 到 90 度之间')
    return provided
  }
  if (effectiveAreaCount !== 1 || doc.cursorTargetArea !== area.index) return
  const hint = /蓝图光标建议位置：(赤道（0°）|([南北])纬(\d+(?:\.\d+)?)°)，请以默认方向整张粘贴/.exec(doc.header.desc)
  if (hint) {
    const degrees = hint[2] ? Number(hint[3]) * (hint[2] === '南' ? -1 : 1) : 0
    const origin = degrees - doc.cursorOffset.y * .36
    if (Math.abs(origin) <= 90) return origin
  }
}

interface AreaSpan {
  readonly width: number
  readonly height: number
}

/**
 * 识别并折叠跨纬带根坐标编码产生的空过渡子 Area：
 * 说明：戴森球跨纬带蓝图会在父链上附带多个仅用于声明纬圈分段（200→160→120→100）的空子 Area，
 *       所有实体实际编码在根 Area 坐标系中并纵向跨越全部纬带高度。将空过渡子 Area 折叠进根 Area 后，
 *       既消除画布上大片无意义的空绿框，又避免 OccupancyGrid 按根区局部高度截断高纬建筑占地统计。
 */
function resolveEffectiveAreas(
  docAreas: readonly BlueprintArea[],
  groups: ReadonlyMap<number, readonly BlueprintBuilding[]>,
  transfers: ReadonlyMap<number, readonly FloorplanArea['transfers'][number][]>,
): {activeAreas: BlueprintArea[]; spans: Map<number, AreaSpan>} {
  const byIndex = new Map(docAreas.map(a => [a.index, a]))
  const rootInfo = new Map<number, {rootIndex: number; offsetY: number}>()

  const traceRoot = (area: BlueprintArea): {rootIndex: number; offsetY: number} => {
    const cached = rootInfo.get(area.index)
    if (cached) return cached
    let cur = area
    let offsetY = 0
    const visited = new Set<number>([cur.index])
    while (cur.parentIndex >= 0 && cur.parentIndex !== cur.index && !visited.has(cur.parentIndex)) {
      const parent = byIndex.get(cur.parentIndex)
      if (!parent) break
      offsetY += cur.anchorLocalOffset?.y ?? 0
      visited.add(parent.index)
      cur = parent
    }
    const info = {rootIndex: cur.index, offsetY}
    rootInfo.set(area.index, info)
    return info
  }

  const folded = new Set<number>()
  const spans = new Map<number, AreaSpan>()
  for (const area of docAreas) {
    spans.set(area.index, {width: area.size.x, height: area.size.y})
  }

  for (const area of docAreas) {
    const {rootIndex, offsetY} = traceRoot(area)
    if (rootIndex === area.index) continue
    const isEmptyArea = (groups.get(area.index)?.length ?? 0) === 0 && (transfers.get(area.index)?.length ?? 0) === 0
    const rootHasEntities = (groups.get(rootIndex)?.length ?? 0) > 0
    if (!isEmptyArea || !rootHasEntities) continue

    folded.add(area.index)
    const rootSpan = spans.get(rootIndex)!
    const childTop = offsetY + area.size.y
    if (childTop > rootSpan.height) {
      spans.set(rootIndex, {width: rootSpan.width, height: childTop})
    }
  }

  const activeAreas = docAreas.filter(area => !folded.has(area.index))
  return {activeAreas: activeAreas.length ? activeAreas : [...docAreas], spans}
}

/** 从已解码文档构造纯数据场景，供 Canvas、统计图或调用方自定义渲染器复用。 */
export function analyzeFloorplanDocument(doc: BlueprintData, options: AnalysisOptions = {}): FloorplanScene {
  options.signal?.throwIfAborted()
  const occupancy = options.occupancy ?? 'production'
  const product = selectProduct(doc, options.itemId)
  const byId = new Map<number, BlueprintBuilding>(), incoming = new Set<number>()
  const groups = new Map<number, BlueprintBuilding[]>()
  for (const area of doc.areas) {
    if (groups.has(area.index) || ![area.size.x, area.size.y].every(n => Number.isSafeInteger(n) && n >= 0)) {
      throw new Error('蓝图 Area 尺寸或编号无效')
    }
    groups.set(area.index, [])
  }
  const itemCounts: Record<number, number> = {}, recipeCounts: Record<number, number> = {}
  const stats = {entities: doc.buildings.length, machines: 0, stations: 0, belts: 0, sorters: 0, crossAreaBelts: 0, itemCounts, recipeCounts}
  for (const b of doc.buildings) {
    const group = groups.get(b.areaIndex)
    if (!group || byId.has(b.index) || !b.localOffset.every(p => [p.x, p.y, p.z].every(Number.isFinite)) || !Number.isFinite(b.yaw[0])) {
      throw new Error(`建筑 ${b.index} 的编号、坐标或 Area 无效`)
    }
    group.push(b); byId.set(b.index, b)
    if (isBelt(b.itemId) && b.outputObjIdx >= 0) incoming.add(b.outputObjIdx)
    itemCounts[b.itemId] = (itemCounts[b.itemId] ?? 0) + 1
    if (activeRecipe(b)) recipeCounts[b.recipeId] = (recipeCounts[b.recipeId] ?? 0) + 1
  }
  const selected = traceProduct(doc.buildings, byId, product?.id)
  const unknown = new Set<number>()
  type Transfer = FloorplanArea['transfers'][number]
  const transfers = new Map(doc.areas.map(a => [a.index, [] as Transfer[]]))
  // 先扫描跨区传送带，确保判断空过渡子 Area 时已知晓所有跨区连接。
  for (const b of doc.buildings) {
    if (!isBelt(b.itemId)) continue
    const next = byId.get(b.outputObjIdx)
    if (next && isBelt(next.itemId) && next.areaIndex !== b.areaIndex) {
      const highlighted = selected.belts.has(b.index)
      stats.crossAreaBelts++
      transfers.get(b.areaIndex)!.push({position: b.localOffset[0], otherArea: next.areaIndex, highlighted})
      transfers.get(next.areaIndex)!.push({position: next.localOffset[0], otherArea: b.areaIndex, highlighted})
    }
  }

  const {activeAreas, spans} = resolveEffectiveAreas(doc.areas, groups, transfers)
  const areas = activeAreas.map((area): FloorplanArea => {
    const records = groups.get(area.index)!
    const span = spans.get(area.index) ?? {width: area.size.x, height: area.size.y}
    let width = span.width
    let height = span.height
    for (const b of records) {
      const [p, end] = b.localOffset
      if (p.x > width) width = Math.ceil(p.x)
      if (p.y > height) height = Math.ceil(p.y)
      if (isSorter(b.itemId)) {
        if (end.x > width) width = Math.ceil(end.x)
        if (end.y > height) height = Math.ceil(end.y)
      }
    }
    const grid = new OccupancyGrid(width, height), latitude = latitudeAtOrigin(doc, area, options, activeAreas.length)
    const projection = latitude !== undefined && area.areaSegments > 0
      ? {originLatitude: latitude, segments: area.areaSegments, centerX: width / 2}
      : undefined
    const buildings: ChartBuilding[] = [], belts: ChartSegment[] = [], sorters: ChartSegment[] = []
    const isolatedBelts: FloorplanArea['isolatedBelts'][number][] = []
    let left = Infinity, bottom = Infinity, right = -Infinity, top = -Infinity
    const includePhysical = (px: number, py: number) => {
      left = Math.min(left, px); bottom = Math.min(bottom, py); right = Math.max(right, px); top = Math.max(top, py)
    }
    const include = (x: number, y: number) => {
      const pt = toPhysicalPoint(x, y, projection)
      includePhysical(pt.x, pt.y)
    }
    // 纳入完整地图底板边界（启用高纬投影时沿左右经线采样以准确包络弯曲边）
    const edgeSteps = projection ? Math.max(2, Math.ceil(height / 4)) : 1
    for (let i = 0; i <= edgeSteps; i++) {
      const sy = (height * i) / edgeSteps
      include(0, sy)
      include(width, sy)
    }
    for (const b of records) {
      const [p, end] = b.localOffset
      include(p.x, p.y)
      if (isBelt(b.itemId)) {
        stats.belts++
        const next = byId.get(b.outputObjIdx), highlighted = selected.belts.has(b.index)
        if (next && isBelt(next.itemId)) {
          if (next.areaIndex === area.index) {
            belts.push({entityIndex: b.index, itemId: b.itemId, inputIndex: b.inputObjIdx, outputIndex: b.outputObjIdx,
              from: p, to: next.localOffset[0], yaw: b.yaw, highlighted})
          }
        } else if (!incoming.has(b.index)) isolatedBelts.push({entityIndex: b.index, position: p, itemId: b.itemId, yaw: b.yaw[0], highlighted})
      } else if (isSorter(b.itemId)) {
        stats.sorters++
        include(end.x, end.y)
        // v2 的附加位姿依次为 pitch、终点 XYZ、yaw2、tilt2、pitch2；旧解析器的 yaw[1] 在此布局取到了 pitch2。
        const endYaw = b.v2ExtraPose?.[4] ?? b.yaw[1]
        sorters.push({entityIndex: b.index, itemId: b.itemId, inputIndex: b.inputObjIdx, outputIndex: b.outputObjIdx,
          from: p, to: end, yaw: [b.yaw[0], endYaw], highlighted: selected.sorters.has(b.index)})
      } else {
        const manufacturing = !!speeds[b.itemId], tower = isTower(b.itemId)
        const eastScale = eastGridScale(p.y, area.areaSegments, latitude)
        const polygons = projectFootprint(b, eastScale)
        if (!polygons.length) unknown.add(b.modelIndex)
        for (const polygon of polygons) {
          for (let i = 0; i < polygon.length; i += 2) include(polygon[i], polygon[i + 1])
        }
        if (manufacturing) stats.machines++
        const modelKey = resolveModelKey(b.itemId, b.modelIndex)
        const pPhys = toPhysicalPoint(p.x, p.y, projection)
        includeSpriteBounds(modelKey, pPhys.x, pPhys.y, b.yaw[0], projection ? 1 : eastScale, includePhysical)
        const activeRec = activeRecipe(b)
        const productIds = activeRec ? recipeProductIds(b.recipeId, b.itemId) : []
        buildings.push({index: b.index, itemId: b.itemId, name: names[b.itemId] ?? `物品 ${b.itemId}`, modelIndex: b.modelIndex, recipeId: b.recipeId,
          productItemIds: productIds.length ? productIds : undefined,
          position: p, yaw: b.yaw[0], eastScale, kind: buildingKind(b.itemId), manufacturing, polygons,
          modelKey, highlighted: selected.machines.has(b.index),
          stationNumber: tower ? ++stats.stations : undefined})
      }
    }
    buildings.sort((a, b) => a.position.z - b.position.z || a.index - b.index)
    const inventory = measureAreaInventory(area, records, buildings, byId, latitude, occupancy, grid, width, height)
    const production = measureAreaProduction(records)
    return {index: area.index, width, height, bounds: {x: left, y: bottom, width: right-left, height: top-bottom}, projection,
      buildings, belts, sorters, transfers: transfers.get(area.index)!, isolatedBelts, emptyRects: grid.emptyRects(),
      occupancyCellSize: grid.step, occupiedGridArea: grid.occupiedArea, footprintScale: latitude === undefined ? 'nominal' : 'latitude', inventory, production}
  })
  return {title: doc.header.shortDesc || '工厂蓝图', gameVersion: doc.header.gameVersion, checksum: '',
    primaryAreaIndex: doc.primaryAreaIdx, occupancy, stats, areas, product, unknownModels: [...unknown].sort((a,b) => a-b)}
}
