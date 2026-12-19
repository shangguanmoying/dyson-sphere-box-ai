import type {BusDirectedRelation, BusTableModel} from './factory-bus-layout'
import type {FlowLayoutEdge} from './factory-graph'

/** 总线表单元格在未缩放表体内的尺寸和落点。 */
export interface BusRailGeometry {
  rightX: number
  centerY: number
  height: number
}

type FocusTone = 'up' | 'down'
type WireTone = 'source' | 'normal' | 'dimmed' | FocusTone
interface StyledMark {
  key: string
  tone: WireTone
  color?: string
}
interface Wire extends StyledMark {d: string; width: number; cycle: boolean}
interface Halo {key: string; d: string; width: number}
interface Dot extends StyledMark {cx: number; cy: number; r: number}
interface Arrow extends StyledMark {points: string}
interface Label extends StyledMark {x: number; y: number; text: string}

interface Scene {
  halos: Halo[]
  trunks: Wire[]
  branches: Wire[]
  dots: Dot[]
  arrows: Arrow[]
  labels: Label[]
}

const emptyScene = (): Scene => ({halos: [], trunks: [], branches: [], dots: [], arrows: [], labels: []})

interface TrackTarget {
  edge: FlowLayoutEdge
  y: number
  straight: string
  bottom: string
  top: string
  arrow: string
  color?: string
}

interface TrackBounds {
  minY: number
  maxY: number
  cycle: boolean
  color?: string
}

interface Track {
  edges: FlowLayoutEdge[]
  base: Scene
  dimmed: Scene
  focus: (relation: BusDirectedRelation) => Scene
}

const focusTones = ['up', 'down'] as const
const dimMark = <T extends StyledMark>(mark: T): T => ({...mark, tone: 'dimmed'})

// 落点按源轨横坐标排序，与视图状态无关。同一份行几何用于完整轨道和截断高亮轨道。
const resolveTargetY = (model: BusTableModel, rows: ReadonlyMap<string, BusRailGeometry>): Map<string, number> => {
  const sourceX = new Map<string, number>()
  for (const track of model.sourceTracks) sourceX.set(track.node.id, track.x)
  for (const track of model.midTracks) sourceX.set(track.sourceNodeId, track.x)
  const result = new Map<string, number>()
  for (const [id, row] of rows) {
    const edges = model.incoming.get(id)?.filter(edge => edge.source !== edge.target)
    if (!edges?.length) continue
    edges.sort((a, b) => (sourceX.get(a.source) ?? 0) - (sourceX.get(b.source) ?? 0) || a.itemId - b.itemId)
    const maxHalf = Math.max(8, Math.min(16, (row.height - 16) / 2))
    const step = edges.length > 1 ? Math.min(13, (maxHalf * 2) / (edges.length - 1)) : 0
    const startY = row.centerY - ((edges.length - 1) * step) / 2
    edges.forEach((edge, index) => result.set(edge.id, startY + index * step))
  }
  return result
}

interface TrackOptions {
  id: string
  x: number
  edges: FlowLayoutEdge[]
  origin?: {x: number; y: number}
  color?: string
}

// 每条轨道预建基础路径和无关路径。聚焦时只组合高亮边、变动的出料引线与截断主干。
const createTrack = (
  {id, x, edges, origin, color}: TrackOptions,
  rows: ReadonlyMap<string, BusRailGeometry>,
  targetY: ReadonlyMap<string, number>,
  edgeColors: ReadonlyMap<string, string | undefined>,
  edgeLabels: ReadonlyMap<string, string>,
): Track | undefined => {
  const source = !origin
  const outY = origin?.y ?? 0
  const rad = source ? 5 : 4
  const targets: TrackTarget[] = []
  let minY = outY
  let maxY = outY
  for (const edge of edges) {
    const row = rows.get(edge.target)
    if (!row) continue
    const y = targetY.get(edge.id) ?? row.centerY
    const right = row.rightX
    targets.push({
      edge, y, color: edgeColors.get(edge.id) ?? color,
      straight: `M ${x} ${y} L ${right - 2} ${y}`,
      bottom: `M ${x} ${y - rad} Q ${x} ${y} ${x + rad} ${y} L ${right - 2} ${y}`,
      top: `M ${x} ${y + rad} Q ${x} ${y} ${x + rad} ${y} L ${right - 2} ${y}`,
      arrow: `${right - 6},${y - 3} ${right - 1},${y} ${right - 6},${y + 3}`,
    })
    minY = Math.min(minY, y)
    maxY = Math.max(maxY, y)
  }
  if (!targets.length) return undefined

  const bounds = {minY, maxY, color, cycle: !source && edges.every(edge => edge.cycle)}
  const defaultTone = source ? 'source' : 'normal'
  const prefix = source ? 'src' : 'mid'
  const base = emptyScene()
  const dimmed = emptyScene()
  const appendTrunk = (scene: Scene, span: TrackBounds, tone: WireTone, active: boolean): void => {
    const top = source ? 0 : span.minY < outY - rad ? span.minY + rad : outY + rad
    const bottom = source ? (span.maxY > rad ? span.maxY - rad : span.maxY)
      : span.maxY > outY + rad ? span.maxY - rad : outY - rad
    if (bottom <= top) return
    scene.trunks.push({key: `${prefix}-trunk-${active ? tone : 'base'}-${id}`,
      d: `M ${x} ${top} L ${x} ${bottom}`, width: active ? 2.2 : source ? 1.6 : 1.5,
      cycle: !source && span.cycle, color: span.color, tone})
  }
  appendTrunk(base, bounds, defaultTone, false)
  dimmed.trunks = base.trunks.map(dimMark)

  const appendBranch = (scene: Scene, key: string, d: string, tone: WireTone, cycle: boolean, stroke?: string): void => {
    const active = tone === 'up' || tone === 'down'
    scene.halos.push({key: `h-${key}`, d, width: source ? (active ? 6 : 5) : (active ? 5.6 : 4.8)})
    scene.branches.push({key: `b-${key}`, d, tone, width: active ? 2.2 : 1.5, cycle, color: stroke})
  }

  const outPaths = origin && {
    down: `M ${origin.x} ${outY} L ${x + rad} ${outY} Q ${x} ${outY} ${x} ${outY + rad}`,
    up: `M ${origin.x} ${outY} L ${x + rad} ${outY} Q ${x} ${outY} ${x} ${outY - rad}`,
    straight: `M ${origin.x} ${outY} L ${x} ${outY}`,
  }
  const appendOrigin = (scene: Scene, span: TrackBounds, tone: WireTone): void => {
    if (!origin || !outPaths) return
    const goingDown = span.maxY > outY + rad
    const goingUp = span.minY < outY - rad
    const d = goingDown && !goingUp ? outPaths.down : goingUp && !goingDown ? outPaths.up : outPaths.straight
    appendBranch(scene, `out-${id}`, d, tone, bounds.cycle, span.color)
    scene.dots.push({key: `d-out-${id}`, cx: origin.x, cy: outY, r: tone === 'up' || tone === 'down' ? 3 : 2.4, tone, color: span.color})
  }

  const appendTarget = (scene: Scene, target: TrackTarget, span: TrackBounds, tone: WireTone): void => {
    const {edge, y, color: stroke} = target
    const active = tone === 'up' || tone === 'down'
    const isBottom = Math.abs(y - span.maxY) < 0.6 && y > outY + rad
    const isTop = !source && Math.abs(y - span.minY) < 0.6 && y < outY - rad
    const d = isBottom ? target.bottom : isTop ? target.top : target.straight
    appendBranch(scene, edge.id, d, tone, edge.cycle, stroke)
    if (!isBottom && !isTop) {
      scene.dots.push({key: `d-${edge.id}`, cx: x, cy: y, r: source ? (active ? 3.2 : 2.6) : (active ? 3 : 2.4), tone, color: stroke})
    }
    scene.arrows.push({key: `a-${edge.id}`, points: target.arrow, tone, color: stroke})
    if (active) {
      scene.labels.push({key: `l-${edge.id}`, x: x + (source ? 8 : 7), y: y - 3.5,
        text: edgeLabels.get(edge.id) ?? '', tone, color: stroke})
    }
  }

  const baseOrigin = emptyScene()
  appendOrigin(baseOrigin, bounds, defaultTone)
  const dimmedOrigin = emptyScene()
  appendOrigin(dimmedOrigin, bounds, 'dimmed')
  const baseTargets = targets.map(target => {
    const scene = emptyScene()
    appendTarget(scene, target, bounds, defaultTone)
    return scene
  })
  const dimmedTargets = baseTargets.map(scene => ({...scene,
    branches: scene.branches.map(dimMark), dots: scene.dots.map(dimMark), arrows: scene.arrows.map(dimMark),
  }))
  appendScene(base, baseOrigin)
  appendScene(dimmed, dimmedOrigin)
  for (const scene of baseTargets) appendScene(base, scene)
  for (const scene of dimmedTargets) appendScene(dimmed, scene)

  const focus = (relation: BusDirectedRelation): Scene => {
    const scene = emptyScene()
    scene.trunks.push(...dimmed.trunks)
    let up: TrackBounds | undefined
    let down: TrackBounds | undefined
    const tones = targets.map(target => {
      const tone = relation.upEdges.has(target.edge.id) ? 'up' : relation.downEdges.has(target.edge.id) ? 'down' : 'dimmed'
      if (tone === 'dimmed') return tone
      const span = tone === 'up' ? up : down
      if (span) {
        span.minY = Math.min(span.minY, target.y)
        span.maxY = Math.max(span.maxY, target.y)
        span.cycle &&= target.edge.cycle
      } else {
        const next = {minY: Math.min(outY, target.y), maxY: Math.max(outY, target.y), cycle: target.edge.cycle, color: target.color}
        if (tone === 'up') up = next
        else down = next
      }
      return tone
    })
    const activeBounds = {up, down}
    for (const tone of focusTones) {
      const span = activeBounds[tone]
      if (span) appendTrunk(scene, span, tone, true)
    }
    // 循环边可能同时归入两向。入线沿用上游优先，出料引线沿用整组上游优先。
    const originTone = edges.some(edge => relation.upEdges.has(edge.id)) ? 'up'
      : edges.some(edge => relation.downEdges.has(edge.id)) ? 'down' : 'dimmed'
    if (originTone === 'dimmed') appendScene(scene, dimmedOrigin)
    else appendOrigin(scene, activeBounds[originTone] ?? bounds, originTone)
    targets.forEach((target, index) => {
      const tone = tones[index]
      if (tone === 'dimmed') appendScene(scene, dimmedTargets[index])
      else appendTarget(scene, target, activeBounds[tone] ?? bounds, tone)
    })
    return scene
  }

  return {edges, base, dimmed, focus}
}

const appendScene = (scene: Scene, part: Scene): void => {
  scene.halos.push(...part.halos)
  scene.trunks.push(...part.trunks)
  scene.branches.push(...part.branches)
  scene.dots.push(...part.dots)
  scene.arrows.push(...part.arrows)
  scene.labels.push(...part.labels)
}

const appendByFocus = <T extends StyledMark>(base: T[], active: T[], marks: T[]): void => {
  for (const mark of marks) (mark.tone === 'up' || mark.tone === 'down' ? active : base).push(mark)
}

/** 建立未缩放的 SVG 场景。聚焦只读取适用轨道，保持底线、晕边与高亮线原有叠放顺序。 */
export const buildBusSvgLayout = (
  model: BusTableModel,
  rows: ReadonlyMap<string, BusRailGeometry>,
  trackColors: ReadonlyMap<string, string | undefined>,
  edgeColors: ReadonlyMap<string, string | undefined>,
  edgeLabels: ReadonlyMap<string, string>,
): ((relation: BusDirectedRelation | null) => Scene) => {
  const targetY = resolveTargetY(model, rows)
  const tracks: Track[] = []
  const trackByEdge = new Map<string, Track>()
  const addTrack = (options: TrackOptions): void => {
    const track = createTrack(options, rows, targetY, edgeColors, edgeLabels)
    if (!track) return
    tracks.push(track)
    for (const edge of track.edges) trackByEdge.set(edge.id, track)
  }
  for (const track of model.sourceTracks) {
    addTrack({id: track.node.id, x: track.x, edges: track.edges, color: trackColors.get(track.node.id)})
  }
  for (const {sourceNodeId: id, x, edges} of model.midTracks) {
    const row = rows.get(id)
    if (!row) continue
    const hasIncoming = model.incoming.get(id)?.some(edge => edge.source !== id)
    const y = Math.min(row.centerY + (hasIncoming ? 12 : 0), row.centerY + row.height / 2 - 7)
    addTrack({id, x, edges, origin: {x: row.rightX - 2, y}, color: trackColors.get(id)})
  }

  const base = emptyScene()
  for (const track of tracks) appendScene(base, track.base)
  return relation => {
    if (!relation) return base
    const activeTracks = new Set<Track>()
    const collect = (ids: Set<string>): void => {
      for (const id of ids) {
        const track = trackByEdge.get(id)
        if (track) activeTracks.add(track)
      }
    }
    collect(relation.upEdges)
    collect(relation.downEdges)
    const scene = emptyScene()
    const highlighted = emptyScene()
    for (const track of tracks) {
      if (!activeTracks.has(track)) {
        appendScene(scene, track.dimmed)
        continue
      }
      const part = track.focus(relation)
      scene.halos.push(...part.halos)
      scene.labels.push(...part.labels)
      appendByFocus(scene.trunks, highlighted.trunks, part.trunks)
      appendByFocus(scene.branches, highlighted.branches, part.branches)
      appendByFocus(scene.dots, highlighted.dots, part.dots)
      appendByFocus(scene.arrows, highlighted.arrows, part.arrows)
    }
    appendScene(scene, highlighted)
    return scene
  }
}
