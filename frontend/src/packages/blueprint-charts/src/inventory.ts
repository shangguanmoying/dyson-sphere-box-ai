import type {BlueprintArea, BlueprintBuilding} from '../../dsp-blueprint-editor/dsp-blueprint-editor.esm'
import vanilla from './data/vanilla.json'
import {eastGridScale, projectFootprint, sweptPolygon} from './footprints'
import {OccupancyGrid} from './occupancy'
import type {BuildingInventory, BuildingInventoryRow, ChartBuilding, FloorplanArea, FloorplanScene} from './types'

interface Rating {generation: number; demand: number; charge?: number; discharge?: number; selfPowered?: number}
const ratings: Readonly<Record<number, Rating>> = vanilla.power
const names: Readonly<Record<number, string>> = vanilla.items
const isBelt = (id: number) => id >= 2001 && id <= 2003

function rowFor(itemId: number): BuildingInventoryRow {
  return {itemId, name: names[itemId] ?? `物品 ${itemId}`, count: 0, footprintGrid2: 0, missingFootprints: 0,
    generationWatts: 0, demandWatts: 0, missingPower: 0, chargeWatts: 0, dischargeWatts: 0, selfPoweredWatts: 0}
}

function addPower(row: BuildingInventoryRow, building: BlueprintBuilding) {
  const power = ratings[building.itemId]
  if (!power) { row.missingPower++; return }
  const configured = building.parameters?.workEnergyPerTick
  const station = building.itemId === 2103 || building.itemId === 2104
  row.demandWatts += station && typeof configured === 'number' && Number.isFinite(configured) && configured > 0
    ? configured * 60 : power.demand
  row.generationWatts += power.generation
  row.chargeWatts += power.charge ?? 0
  row.dischargeWatts += power.discharge ?? 0
  row.selfPoweredWatts += power.selfPowered ?? 0
}

function transportFootprints(b: BlueprintBuilding, byId: ReadonlyMap<number, BlueprintBuilding>,
                             segments: number, latitude: number | undefined) {
  const start = b.localOffset[0]
  const first = projectFootprint(b, eastGridScale(start.y, segments, latitude))
  if (!first.length) return first
  let end = b.localOffset[1], yaw = b.v2ExtraPose?.[4] ?? b.yaw[1]
  if (isBelt(b.itemId)) {
    const next = byId.get(b.outputObjIdx)
    if (!next || next.areaIndex !== b.areaIndex || !isBelt(next.itemId)) return first
    end = next.localOffset[0]
    yaw = next.yaw[0]
  }
  if (end.x === start.x && end.y === start.y && b.yaw[0] === yaw) return first
  const last = projectFootprint(b, eastGridScale(end.y, segments, latitude), end, yaw)
  return first.map((polygon,i) => sweptPolygon(polygon,last[i]))
}

/** 逐类型统计本区的实体与投影，复用同一份栅格生成全区并集和布局空框。 */
export function measureAreaInventory(area: BlueprintArea, records: readonly BlueprintBuilding[],
  fixedBuildings: readonly ChartBuilding[], byId: ReadonlyMap<number, BlueprintBuilding>,
  latitude: number | undefined, emptySpace: FloorplanScene['occupancy'], emptySpaceGrid: OccupancyGrid,
  gridWidth = area.size.x, gridHeight = area.size.y): BuildingInventory {
  const groups = new Map<number, BlueprintBuilding[]>()
  for (const b of records) {
    const group = groups.get(b.itemId)
    if (group) group.push(b)
    else groups.set(b.itemId, [b])
  }
  const fixed = new Map(fixedBuildings.map(b => [b.index,b]))
  const union = new OccupancyGrid(gridWidth, gridHeight)
  const byType = new OccupancyGrid(gridWidth, gridHeight)
  const rows: BuildingInventoryRow[] = []
  for (const [itemId, group] of groups) {
    const row = rowFor(itemId)
    const example = fixed.get(group[0].index)
    const includeInEmptySpace = example && (emptySpace === 'facilities' || example.manufacturing || example.stationNumber !== undefined)
    const onCell = (index: number, size: number) => {
      union.coverCell(index, size)
      if (includeInEmptySpace) emptySpaceGrid.coverCell(index, size)
    }
    byType.clear()
    row.count = group.length
    for (const b of group) {
      addPower(row, b)
      const polygons = fixed.get(b.index)?.polygons ?? transportFootprints(b, byId, area.areaSegments, latitude)
      if (!polygons.length) row.missingFootprints++
      for (const polygon of polygons) byType.mark(polygon, onCell)
    }
    row.footprintGrid2 = byType.occupiedArea
    rows.push(row)
  }
  return {rows, footprintGrid2: union.occupiedArea}
}

/** 按物品编号合并所选 Area，相同局部坐标在不同 Area 内各自计数。 */
export function summarizeBuildingInventory(areas: readonly FloorplanArea[]): BuildingInventory {
  const rows = new Map<number, BuildingInventoryRow>()
  let footprintGrid2 = 0
  for (const area of areas) {
    if (!area.inventory) throw new Error('此场景缺少建筑清单，请从蓝图编码重新分析')
    footprintGrid2 += area.inventory.footprintGrid2
    for (const row of area.inventory.rows) {
      const current = rows.get(row.itemId)
      if (!current) { rows.set(row.itemId, {...row}); continue }
      for (const key of ['count','footprintGrid2','missingFootprints','generationWatts','demandWatts','missingPower',
        'chargeWatts','dischargeWatts','selfPoweredWatts'] as const) current[key] += row[key]
    }
  }
  return {footprintGrid2, rows: [...rows.values()].sort((a,b) => b.count - a.count || a.itemId - b.itemId)}
}
