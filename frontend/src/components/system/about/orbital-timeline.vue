<script setup lang="ts">
import {computed, onActivated, onBeforeUnmount, onDeactivated, onMounted, ref, watch} from 'vue'
import {
  createAboutChronicleThree,
  type AboutChronicleThreeController,
  type ThreeActivePulseInput,
} from '../../../composables/system/chronicleThree/useAboutChronicleThree'
import type {
  AboutAccentTone,
  AboutDeveloperProfile,
  AboutTimelineKindFilter,
  AboutTimelineMajorGap,
  AboutTimelineMonthTick,
  AboutTimelineNode,
} from '../../../types/about'
import MemberAvatar from './member-avatar.vue'
import TimelineBubble from './timeline-bubble.vue'

// =============== 开发者多轨星图与平滑贝塞尔演进时间线 ===============
// 说明：整合星系对数螺旋星盘背景、量化蓝图双级网格、左侧固定开发者轨道铭牌与多轨 SVG 演进图；
//       1) 固定舒适视野与可视区裁剪：默认 100% 为舒适固定比例局部窗口（不将所有历史强行挤进一屏），
//          仅渲染视口及缓冲范围内的节点与轨道曲线，后期上百个发行版本仍保持流畅清爽；
//       2) 完整分支闭环曲线：每个开发者研发分支均以平滑三次贝塞尔 S 曲线从 MAIN 分叉并在合入/发版点接回 MAIN；
//       3) 当前运行版本高亮：自动匹配 appVersion（或开发态 HEAD），以双环信标与「当前」标签突出展示并支持一键定位。
// 使用：由 pages/system/about.vue 嵌入全幅舞台区，通过 defineExpose 响应底栏滑块、按钮与定位当前指令。
// 边界：所有 SVG 元素按稳定 key 就地复用；严格遵守 animationsEnabled 与 reduced-motion。

interface OrbitalTimelineProps {
  readonly developers: readonly AboutDeveloperProfile[]
  readonly nodes: readonly AboutTimelineNode[]
  readonly months: readonly AboutTimelineMonthTick[]
  readonly majorGaps: readonly AboutTimelineMajorGap[]
  readonly launchDate: string
  readonly snapshotDate: string
  readonly currentVersion: string
  readonly kindFilter: AboutTimelineKindFilter
  readonly activeAuthorId: string | null
  readonly hoveredDevId: string | null
  readonly isDark: boolean
  readonly animationsEnabled: boolean
}

const props = defineProps<OrbitalTimelineProps>()

const emit = defineEmits<{
  (e: 'hover-dev', id: string | null): void
  (e: 'toggle-author', id: string): void
  (e: 'clear-author'): void
  (e: 'zoom-change', percent: number): void
  (e: 'current-match-change', payload: { matched: boolean; label: string; isOutdated: boolean }): void
  (e: 'stage-click'): void
}>()

interface LayoutNode extends AboutTimelineNode {
  readonly idx: number
  readonly dayOffset: number
  readonly wx: number
}

interface DeveloperBranchCycle {
  readonly key: string
  readonly devId: string
  readonly tone: AboutAccentTone
  readonly nodeIds: ReadonlySet<string>
  readonly d: string
  readonly forkCurveD: string
  readonly forkStartX: number
  readonly forkEndX: number
  readonly firstNodeX: number
  readonly mergeStartX: number
  readonly mergeEndX: number
  readonly laneY: number
  readonly showForkDot: boolean
  readonly showMergeDot: boolean
  readonly color: string
  readonly dimmed: boolean
  readonly emphasized: boolean
}

interface MainAxisSegment {
  readonly key: string
  readonly kind: 'solid' | 'gap' | 'future'
  readonly x1: number
  readonly x2: number
  readonly startWx: number
  readonly endWx: number
  readonly gapLabel?: string
  readonly gapDaysText?: string
}

interface LabelSlotPlacement {
  readonly side: 'up' | 'down'
  readonly tier: 0 | 1
}

// =============== 世界坐标与固定舒适视口常量 ===============
// 说明：100% 缩放恒等于 BASE_COMFORT_SCALE（每节点间距 ~96~125px），确保未来版本不断增多时视野密度恒定；
//       可视区外超 OVERSCAN_PX 的 SVG 节点与轨道段自动裁剪不挂载，保持恒定渲染开销。
const MS_PER_DAY = 86_400_000
const LEFT_GUTTER = 122
const RIGHT_PAD = 44
const BASE_COMFORT_SCALE = 1.0
const MIN_ZOOM_PCT = 50
const MAX_ZOOM_PCT = 200
const OVERSCAN_PX = 260
const BUBBLE_WIDTH = 326

const clamp = (value: number, min: number, max: number): number => Math.max(min, Math.min(max, value))

const parseIsoDay = (iso: string): number => {
  const d = new Date(`${iso}T00:00:00`)
  return Number.isNaN(d.getTime()) ? 0 : Math.round(d.getTime() / MS_PER_DAY)
}

const normalizeVersion = (raw: string): string => raw.trim().replace(/^v/i, '').toLowerCase()

const launchDay = computed(() => parseIsoDay(props.launchDate))
const totalDays = computed(() => Math.max(1, parseIsoDay(props.snapshotDate) - launchDay.value))

/** 构造光学曲率自适应的平滑三次贝塞尔 S 形曲线（两端严格水平相切，并按纵横比柔化中段斜率） */
const smoothSCurveTo = (x0: number, y0: number, x1: number, y1: number): string => {
  const dx = x1 - x0
  const absDx = Math.max(1, Math.abs(dx))
  const aspect = Math.abs(y1 - y0) / absDx
  // 纵横比越大越适当收束控制柄比例，避免跨双轨或缩小时中段骤陡呈折崖感；标准轨距保持优雅舒展的 S 弧
  const handleRatio = clamp(0.52 - Math.max(0, aspect - 0.95) * 0.085, 0.41, 0.52)
  const cp = dx * handleRatio
  return `C ${(x0 + cp).toFixed(2)} ${y0.toFixed(2)}, ${(x1 - cp).toFixed(2)} ${y1.toFixed(2)}, ${x1.toFixed(2)} ${y1.toFixed(2)}`
}

const toneColorVar = (tone: AboutAccentTone): string => {
  switch (tone) {
    case 'teal':
      return 'var(--about-teal)'
    case 'gold':
      return 'var(--about-gold)'
    case 'purple':
      return 'var(--about-purple)'
    default:
      return 'var(--about-star-cyan)'
  }
}

const majorGapByPair = computed(() => {
  const map = new Map<string, AboutTimelineMajorGap>()
  for (const g of props.majorGaps) {
    map.set(`${g.fromNodeId}->${g.toNodeId}`, g)
  }
  return map
})

const layoutData = computed(() => {
  const list: LayoutNode[] = []
  const baseDay = launchDay.value
  let cx = 120
  for (let i = 0; i < props.nodes.length; i++) {
    const node = props.nodes[i]
    if (i > 0) {
      const prev = props.nodes[i - 1]
      const gapDays = parseIsoDay(node.date) - parseIsoDay(prev.date)
      const majorGap = majorGapByPair.value.get(`${prev.id}->${node.id}`)
      if (majorGap) {
        cx += Math.round(clamp(160 + majorGap.days * 1.15, 196, 260))
      } else if (prev.kind === 'origin' && node.kind === 'origin') {
        cx += 186
      } else if (prev.lane === 'main' || node.lane === 'main') {
        // 进出 MAIN 主干的分叉与合入处预留舒展的水平展幅，保证 S 曲线斜率舒缓优雅
        cx += Math.round(124 + Math.min(28, Math.sqrt(Math.max(0, gapDays)) * 7.5))
      } else if (prev.lane !== node.lane) {
        // 多开发者并行同日提交保持轻盈错位，既避免纵向堆叠也不割裂分支节奏
        cx += Math.round(98 + Math.min(26, Math.sqrt(Math.max(0, gapDays)) * 7.5))
      } else {
        cx += Math.round(90 + Math.min(28, Math.sqrt(Math.max(0, gapDays)) * 7.5))
      }
    }
    list.push({
      ...node,
      idx: i,
      dayOffset: Math.max(0, parseIsoDay(node.date) - baseDay),
      wx: cx,
    })
  }
  const byId = new Map<string, LayoutNode>(list.map(item => [item.id, item]))
  return {
    nodes: list,
    byId,
    minWx: list.length > 0 ? list[0].wx : 120,
    maxWx: cx + 152,
  }
})

const developerMap = computed(() => new Map(props.developers.map(d => [d.id, d])))

// =============== 当前运行版本匹配与高亮状态 ===============
// 说明：正式发行版精确匹配节点 releaseTags；未注入正式版本号的本地开发态（v0.0.0 / dev）则标注最新 HEAD 节点。
const currentVersionInfo = computed(() => {
  const nodes = layoutData.value.nodes
  if (nodes.length === 0) return null

  const releaseNodes = nodes.filter(n => (n.releaseTags?.length ?? 0) > 0)
  const latestReleaseNode = releaseNodes[releaseNodes.length - 1] ?? null

  const rawVer = props.currentVersion.trim()
  const norm = normalizeVersion(rawVer)
  const isDevVer = !norm || norm === '0.0.0' || norm === 'dev'

  if (!isDevVer) {
    const matched = nodes.find(n => (
      n.releaseTags?.some(tag => normalizeVersion(tag) === norm)
      || normalizeVersion(n.badge) === norm
    ))
    if (matched) {
      const displayVer = rawVer.startsWith('v') || rawVer.startsWith('V') ? rawVer : `v${rawVer}`
      const isOutdated = Boolean(latestReleaseNode && matched.idx < latestReleaseNode.idx)
      return {
        node: matched,
        mode: 'release' as const,
        badgeLabel: `当前 · ${displayVer}`,
        bubbleTag: isOutdated ? `当前版本（已有新版 ${latestReleaseNode?.badge ?? ''}）` : '当前运行版本',
        isOutdated,
      }
    }
    return null
  }

  const headNode = nodes[nodes.length - 1]
  return {
    node: headNode,
    mode: 'dev' as const,
    badgeLabel: '当前 · 开发版',
    bubbleTag: '当前运行（开发态 HEAD）',
    isOutdated: false,
  }
})

watch(
  currentVersionInfo,
  (info) => {
    emit('current-match-change', {
      matched: Boolean(info),
      label: info?.badgeLabel ?? '',
      isOutdated: Boolean(info?.isOutdated),
    })
  },
  { immediate: true },
)

// =============== 舞台尺寸与阻尼镜头物理引擎 ===============
const stageRef = ref<HTMLDivElement | null>(null)
const canvasRef = ref<HTMLCanvasElement | null>(null)
const scrubberRef = ref<HTMLDivElement | null>(null)

const stageWidth = ref(1080)
const stageHeight = ref(520)
const scale = ref(BASE_COMFORT_SCALE)
const panX = ref(LEFT_GUTTER)
const isDragging = ref(false)
const isScrubbing = ref(false)
const isCameraAnimating = ref(false)
const webglSupported = ref(true)

const hoveredNodeId = ref<string | null>(null)
const pinnedNodeId = ref<string | null>(null)
const measuredBubbleHeight = ref(172)
const bubbleInstantMove = ref(true)

let targetScale = BASE_COMFORT_SCALE
let targetPanX = LEFT_GUTTER
let panVelocity = 0
let cameraRaf = 0
let lastFrameTime = 0
let threeController: AboutChronicleThreeController | null = null
let resizeObserver: ResizeObserver | null = null
let hasInitialFramed = false

let dragMoved = false
let dragStartX = 0
let dragStartPan = 0
let lastPointerX = 0
let lastPointerTime = 0
let reducedMotionQuery: MediaQueryList | null = null
const prefersReducedMotion = ref(false)

const motionAllowed = computed(() => props.animationsEnabled && !prefersReducedMotion.value)

const clampPanFor = (s: number, p: number): number => {
  const minWx = layoutData.value.minWx
  const maxWx = layoutData.value.maxWx
  const contentSpan = (maxWx - minWx) * s
  const avail = stageWidth.value - LEFT_GUTTER - RIGHT_PAD
  if (contentSpan <= avail) {
    return LEFT_GUTTER - minWx * s + (avail - contentSpan) / 2
  }
  const minPan = stageWidth.value - RIGHT_PAD - maxWx * s
  const maxPan = LEFT_GUTTER + 24 - minWx * s
  return clamp(p, minPan, maxPan)
}

const zoomPercent = computed(() => clamp(Math.round((scale.value / BASE_COMFORT_SCALE) * 100), MIN_ZOOM_PCT, MAX_ZOOM_PCT))

watch(zoomPercent, (pct) => {
  emit('zoom-change', pct)
}, { immediate: true })

const drawGalaxy = (): void => {
  syncThreeScene()
}

const stopCameraLoop = (): void => {
  if (cameraRaf) {
    cancelAnimationFrame(cameraRaf)
    cameraRaf = 0
  }
  isCameraAnimating.value = false
}

const runCameraFrame = (now: number): void => {
  const dt = lastFrameTime > 0 ? Math.min(0.05, (now - lastFrameTime) / 1000) : 1 / 60
  lastFrameTime = now

  if (!isDragging.value && !isScrubbing.value && Math.abs(panVelocity) > 10 && motionAllowed.value) {
    const nextPan = clampPanFor(targetScale, targetPanX + panVelocity * dt)
    if (Math.abs(nextPan - targetPanX) < 0.05) {
      panVelocity = 0
    } else {
      targetPanX = nextPan
      panVelocity *= Math.exp(-8.5 * dt)
      if (Math.abs(panVelocity) <= 10) panVelocity = 0
    }
  } else if (!motionAllowed.value) {
    panVelocity = 0
  }

  const alpha = motionAllowed.value ? 1 - Math.exp(-15 * dt) : 1
  scale.value += (targetScale - scale.value) * alpha
  panX.value += (targetPanX - panX.value) * alpha
  panX.value = clampPanFor(scale.value, panX.value)
  drawGalaxy()

  const settled = Math.abs(targetScale - scale.value) < 0.00035
    && Math.abs(targetPanX - panX.value) < 0.14
    && Math.abs(panVelocity) <= 10

  if (settled) {
    scale.value = targetScale
    panX.value = clampPanFor(targetScale, targetPanX)
    panVelocity = 0
    drawGalaxy()
    stopCameraLoop()
    return
  }

  cameraRaf = requestAnimationFrame(runCameraFrame)
}

const ensureCameraLoop = (): void => {
  if (!motionAllowed.value) {
    stopCameraLoop()
    panVelocity = 0
    scale.value = targetScale
    panX.value = clampPanFor(targetScale, targetPanX)
    drawGalaxy()
    return
  }
  if (!cameraRaf) {
    isCameraAnimating.value = true
    lastFrameTime = performance.now()
    cameraRaf = requestAnimationFrame(runCameraFrame)
  }
}

const setZoomPercent = (pct: number, smooth = true, anchorX?: number): void => {
  const clampedPct = clamp(pct, MIN_ZOOM_PCT, MAX_ZOOM_PCT)
  panVelocity = 0
  const nextScale = BASE_COMFORT_SCALE * (clampedPct / 100)
  const anchor = anchorX ?? (stageWidth.value + LEFT_GUTTER) / 2
  const wx = (anchor - targetPanX) / targetScale
  targetScale = nextScale
  targetPanX = clampPanFor(nextScale, anchor - wx * nextScale)

  if (smooth && motionAllowed.value) {
    ensureCameraLoop()
  } else {
    stopCameraLoop()
    scale.value = targetScale
    panX.value = targetPanX
    drawGalaxy()
  }
}

const stepZoom = (deltaPct: number): void => {
  const currentTargetPct = clamp((targetScale / BASE_COMFORT_SCALE) * 100, MIN_ZOOM_PCT, MAX_ZOOM_PCT)
  setZoomPercent(currentTargetPct + deltaPct, true)
}

/** 定位到当前运行版本（或最新 HEAD），恢复 100% 舒适固定比例局部窗口 */
const focusCurrentVersion = (smooth = true): void => {
  panVelocity = 0
  const nextScale = BASE_COMFORT_SCALE
  const nodes = layoutData.value.nodes
  const focusNode = currentVersionInfo.value?.node ?? nodes[nodes.length - 1]
  const avail = stageWidth.value - LEFT_GUTTER - RIGHT_PAD

  // 若当前版本落后于最新发行版，将其居中偏右（约 58% 处）以便同时看到前后版本；
  // 若已是最新节点，则自然右对齐展示最近一段完整研发历程。
  let nextPan: number
  if (focusNode) {
    const anchorRatio = currentVersionInfo.value?.isOutdated ? 0.56 : 0.78
    const anchorX = LEFT_GUTTER + avail * anchorRatio
    nextPan = clampPanFor(nextScale, anchorX - focusNode.wx * nextScale)
  } else {
    nextPan = clampPanFor(nextScale, LEFT_GUTTER)
  }

  targetScale = nextScale
  targetPanX = nextPan
  if (smooth && motionAllowed.value) {
    ensureCameraLoop()
  } else {
    stopCameraLoop()
    scale.value = targetScale
    panX.value = targetPanX
    drawGalaxy()
  }
}

const clearPin = (): void => {
  pinnedNodeId.value = null
}

defineExpose({
  setZoomPercent,
  stepZoom,
  focusCurrentVersion,
  clearPin,
})

watch(
  () => `${props.nodes.length}:${props.snapshotDate}:${props.currentVersion}`,
  () => {
    if (pinnedNodeId.value && !layoutData.value.byId.has(pinnedNodeId.value)) {
      pinnedNodeId.value = null
    }
    if (!hasInitialFramed) {
      focusCurrentVersion(false)
      hasInitialFramed = true
    } else {
      targetPanX = clampPanFor(targetScale, targetPanX)
      panX.value = clampPanFor(scale.value, panX.value)
      drawGalaxy()
    }
  },
)

// =============== 轨道 Y 坐标、颜色与筛选语义 ===============
const worldToScreenX = (wx: number): number => wx * scale.value + panX.value

const laneYMap = computed(() => {
  const minSlot = props.developers.reduce((acc, d) => Math.min(acc, d.laneSlot), 0)
  const maxSlot = props.developers.reduce((acc, d) => Math.max(acc, d.laneSlot), 0)
  const totalSpanSlots = Math.max(2, maxSlot - minSlot)
  // 动态适配多条开发者轨道（含自动发现的新贡献者）：保持轨距 88~122px，同时为最上/最下轨外侧预留反方向卡片弹出空间
  const availForTracks = Math.max(180, stageHeight.value - 280)
  const gap = Math.round(clamp(availForTracks / totalSpanSlots, 88, 122))
  const totalTrackHeight = (maxSlot - minSlot) * gap
  const topEdgeY = Math.round((stageHeight.value - totalTrackHeight) / 2)
  const mid = topEdgeY + (-minSlot) * gap
  const map: Record<string, number> = { main: mid }
  for (const dev of props.developers) {
    map[dev.id] = mid + dev.laneSlot * gap
  }
  return map
})

const getLaneY = (laneId: string): number => laneYMap.value[laneId] ?? laneYMap.value.main

const getLaneColor = (laneId: string): string => {
  if (laneId === 'main') return 'var(--about-gold)'
  const dev = developerMap.value.get(laneId)
  return dev ? toneColorVar(dev.tone) : 'var(--about-star-cyan)'
}

const effectiveAuthorId = computed(() => props.activeAuthorId || props.hoveredDevId)

const nodeMatchesFilter = (node: AboutTimelineNode): boolean => {
  if (props.kindFilter !== 'all' && node.kind !== props.kindFilter) return false
  const author = effectiveAuthorId.value
  if (author && !node.authors.includes(author) && node.lane !== author) return false
  return true
}

// =============== 底部 3px 迷你视口定位滑条状态 ===============
const scrubberMeta = computed(() => {
  const minWx = layoutData.value.minWx
  const maxWx = layoutData.value.maxWx
  const totalWorld = Math.max(1, maxWx - minWx)
  const avail = Math.max(1, stageWidth.value - LEFT_GUTTER - RIGHT_PAD)
  const visibleWorld = avail / scale.value
  const scrollable = totalWorld > visibleWorld + 12

  const viewLeftWx = clamp((LEFT_GUTTER - panX.value) / scale.value, minWx, maxWx)
  const thumbWidthPct = clamp((visibleWorld / totalWorld) * 100, 8, 100)
  const thumbLeftPct = clamp(((viewLeftWx - minWx) / totalWorld) * 100, 0, 100 - thumbWidthPct)

  const curNode = currentVersionInfo.value?.node
  const currentPct = curNode ? clamp(((curNode.wx - minWx) / totalWorld) * 100, 0, 100) : null

  return {
    scrollable,
    thumbLeftPct,
    thumbWidthPct,
    currentPct,
  }
})

const scrubToClientX = (clientX: number, smooth: boolean): void => {
  const track = scrubberRef.value
  if (!track) return
  const rect = track.getBoundingClientRect()
  if (rect.width <= 0) return
  const ratio = clamp((clientX - rect.left) / rect.width, 0, 1)
  const minWx = layoutData.value.minWx
  const maxWx = layoutData.value.maxWx
  const targetCenterWx = minWx + ratio * (maxWx - minWx)
  const availCenterX = LEFT_GUTTER + (stageWidth.value - LEFT_GUTTER - RIGHT_PAD) / 2
  panVelocity = 0
  targetPanX = clampPanFor(targetScale, availCenterX - targetCenterWx * targetScale)
  if (smooth && motionAllowed.value) {
    ensureCameraLoop()
  } else {
    stopCameraLoop()
    panX.value = targetPanX
    drawGalaxy()
  }
}

const handleScrubberPointerDown = (event: PointerEvent): void => {
  if (event.button !== 0) return
  event.stopPropagation()
  isScrubbing.value = true
  scrubberRef.value?.setPointerCapture(event.pointerId)
  scrubToClientX(event.clientX, false)
}

const handleScrubberPointerMove = (event: PointerEvent): void => {
  if (!isScrubbing.value) return
  event.stopPropagation()
  scrubToClientX(event.clientX, false)
}

const handleScrubberPointerUp = (event: PointerEvent): void => {
  if (!isScrubbing.value) return
  event.stopPropagation()
  isScrubbing.value = false
  if (scrubberRef.value?.hasPointerCapture(event.pointerId)) {
    scrubberRef.value.releasePointerCapture(event.pointerId)
  }
}

// =============== 开发者轨道铭牌（协作者紧邻其首次提交落位，滚过首提交后智能贴左跟随） ===============
const estimatePillWidth = (label: string): number => {
  let units = 0
  for (const ch of label) {
    units += ch.charCodeAt(0) > 127 ? 1 : 0.62
  }
  return Math.ceil(42 + units * 11)
}

const developerSpanById = computed(() => {
  const map = new Map<string, { firstWx: number; lastWx: number }>()
  for (const node of layoutData.value.nodes) {
    if (node.lane === 'main') continue
    const exist = map.get(node.lane)
    if (!exist) {
      map.set(node.lane, { firstWx: node.wx, lastWx: node.wx })
    } else {
      exist.lastWx = node.wx
    }
  }
  return map
})

const laneHeaders = computed(() => {
  const items: Array<{
    id: string
    label: string
    color: string
    x: number
    y: number
    isDev: boolean
    dev: AboutDeveloperProfile | null
  }> = []

  const pushDevHeader = (dev: AboutDeveloperProfile): void => {
    const span = developerSpanById.value.get(dev.id)
    if (!span) return
    const firstX = worldToScreenX(span.firstWx)
    const lastX = worldToScreenX(span.lastWx)
    const pillW = estimatePillWidth(dev.name)
    // 紧邻该开发者首次提交节点的左侧（预留 42px 避让平滑入轨 S 弧线）
    const idealLeft = firstX - 42 - pillW
    let x: number
    if (idealLeft >= 14) {
      x = idealLeft
    } else if (lastX > 14 + pillW + 24) {
      // 滚过首次提交但该开发者仍有后续提交在视野内时，平滑贴左常驻标识归属
      x = 14
    } else {
      x = Math.min(14, lastX - pillW - 24)
    }
    if (x + pillW < -16 || x > stageWidth.value + 16) return
    items.push({
      id: dev.id,
      label: dev.name,
      color: toneColorVar(dev.tone),
      x,
      y: getLaneY(dev.id),
      isDev: true,
      dev,
    })
  }

  for (const d of props.developers.filter(d => d.laneSlot < 0).sort((a, b) => a.laneSlot - b.laneSlot)) {
    pushDevHeader(d)
  }

  items.push({
    id: 'main',
    label: 'MAIN 主干',
    color: 'var(--about-gold)',
    x: 14,
    y: getLaneY('main'),
    isDev: false,
    dev: null,
  })

  for (const d of props.developers.filter(d => d.laneSlot > 0).sort((a, b) => a.laneSlot - b.laneSlot)) {
    pushDevHeader(d)
  }

  return items
})

// =============== 完整 Git 分支闭环（从 MAIN 分叉 -> 开发者轨道 -> 平滑曲线接回 MAIN） ===============
const gridOffset20 = computed(() => panX.value % 20)
const gridOffset100 = computed(() => panX.value % 100)

const visibleMonthRules = computed(() => {
  const result: Array<{ label: string; x: number }> = []
  for (const m of props.months) {
    const nd = layoutData.value.byId.get(m.anchorNodeId)
    if (!nd) continue
    const x = worldToScreenX(nd.wx)
    if (x < LEFT_GUTTER - 30 || x > stageWidth.value + 60) continue
    result.push({ label: m.label, x })
  }
  return result
})

const referenceRails = computed(() => {
  const rails: Array<{ id: string; y: number; x1: number; x2: number }> = []
  for (const dev of props.developers) {
    const span = developerSpanById.value.get(dev.id)
    if (!span) continue
    const x1 = Math.max(14, worldToScreenX(span.firstWx))
    const rawX2 = dev.id === 'darkskl' ? stageWidth.value : worldToScreenX(span.lastWx) + 84
    const x2 = Math.min(stageWidth.value, rawX2)
    if (x2 <= x1 || x1 > stageWidth.value || x2 < 0) continue
    rails.push({
      id: dev.id,
      y: getLaneY(dev.id),
      x1,
      x2,
    })
  }
  return rails
})

const allDeveloperBranches = computed<DeveloperBranchCycle[]>(() => {
  const branches: DeveloperBranchCycle[] = []
  const allNodes = layoutData.value.nodes
  if (allNodes.length === 0) return branches

  const my = getLaneY('main')
  const idealShoulder = clamp(18 * Math.sqrt(scale.value), 10, 24)
  const author = effectiveAuthorId.value

  // 找出所有 MAIN 主干节点索引，将整条时间线自然切分为若干个「发版/合入周期」
  const mainIndices: number[] = []
  for (let i = 0; i < allNodes.length; i++) {
    if (allNodes[i].lane === 'main') mainIndices.push(i)
  }

  interface CycleRange {
    readonly prevMain: LayoutNode | null
    readonly nextMain: LayoutNode | null
    readonly startIdx: number
    readonly endIdx: number
  }

  const ranges: CycleRange[] = []
  if (mainIndices.length === 0) {
    ranges.push({ prevMain: null, nextMain: null, startIdx: 0, endIdx: allNodes.length - 1 })
  } else {
    if (mainIndices[0] > 0) {
      ranges.push({ prevMain: null, nextMain: allNodes[mainIndices[0]], startIdx: 0, endIdx: mainIndices[0] - 1 })
    }
    for (let k = 0; k < mainIndices.length; k++) {
      const mIdx = mainIndices[k]
      const nextMIdx = k + 1 < mainIndices.length ? mainIndices[k + 1] : allNodes.length
      if (nextMIdx - mIdx > 1) {
        ranges.push({
          prevMain: allNodes[mIdx],
          nextMain: nextMIdx < allNodes.length ? allNodes[nextMIdx] : null,
          startIdx: mIdx + 1,
          endIdx: nextMIdx - 1,
        })
      }
    }
  }

  for (const range of ranges) {
    const slice = allNodes.slice(range.startIdx, range.endIdx + 1)
    for (const dev of props.developers) {
      const laneY = getLaneY(dev.id)
      const color = toneColorVar(dev.tone)
      const devSlice = slice.filter(n => n.lane === dev.id)
      if (devSlice.length === 0) continue

      // 按轨道与主干的真实垂直落差动态缩放 S 弧展幅，使远轨（如第二协作者轨）同样呈现从容舒展的弧度
      const absDy = Math.abs(laneY - my)
      const curveSpan = clamp(absDy * 0.88 * Math.pow(scale.value, 0.45), 56, 152)

      // 若同一周期内跨过了长间隔段（segment 改变），再按 segment 细拆避免横跨虚线巡航段
      const segIds = [...new Set(devSlice.map(n => n.segment))].sort((a, b) => a - b)
      for (const segId of segIds) {
        const cycleNodes = devSlice.filter(n => n.segment === segId)
        if (cycleNodes.length === 0) continue

        const firstNode = cycleNodes[0]
        const lastNode = cycleNodes[cycleNodes.length - 1]
        const firstX = worldToScreenX(firstNode.wx)
        const lastX = worldToScreenX(lastNode.wx)

        const prevMainSameSeg = range.prevMain && range.prevMain.segment === segId ? range.prevMain : null
        const nextMainSameSeg = range.nextMain && range.nextMain.segment === segId ? range.nextMain : null

        // 1) 入轨分叉几何：为首个节点预留平直入轨肩段，避免单节点分支沦为尖峰正弦波
        let forkStartX: number
        let forkEndX: number
        let showForkDot: boolean

        if (prevMainSameSeg) {
          const prevMainX = worldToScreenX(prevMainSameSeg.wx)
          const availFork = firstX - prevMainX
          const snapToPrevMain = availFork <= curveSpan * 1.95
          if (snapToPrevMain) {
            forkStartX = prevMainX
            const enterShoulder = availFork > curveSpan + 24
              ? idealShoulder
              : clamp((availFork - 56) * 0.34, 0, idealShoulder)
            forkEndX = Math.min(firstX - enterShoulder, prevMainX + curveSpan)
            if (forkEndX <= forkStartX + 28) {
              forkEndX = Math.max(forkStartX + 28, firstX)
            }
            showForkDot = false
          } else {
            const candidateEndX = firstX - idealShoulder
            const candidateStartX = candidateEndX - curveSpan
            if (candidateStartX <= prevMainX + 34) {
              forkStartX = prevMainX
              forkEndX = Math.min(candidateEndX, prevMainX + curveSpan)
              showForkDot = false
            } else {
              forkStartX = candidateStartX
              forkEndX = candidateEndX
              showForkDot = true
            }
          }
        } else {
          forkEndX = firstX - idealShoulder
          forkStartX = forkEndX - curveSpan
          showForkDot = true
        }

        // 2) 回轨合入几何：同周期内距后续发版节点适中时沿本轨平直巡航再平滑汇入该发版节点，消除主干杂散空心点
        let mergeStartX: number
        let mergeEndX: number
        let showMergeDot: boolean

        if (nextMainSameSeg) {
          const nextMainX = worldToScreenX(nextMainSameSeg.wx)
          const availMerge = nextMainX - lastX
          const snapToNextMain = availMerge <= curveSpan * 3.85
          if (snapToNextMain) {
            mergeEndX = nextMainX
            const exitShoulder = availMerge > curveSpan + 24
              ? idealShoulder
              : clamp((availMerge - 56) * 0.34, 0, idealShoulder)
            mergeStartX = Math.max(lastX + exitShoulder, nextMainX - curveSpan)
            if (mergeEndX <= mergeStartX + 28) {
              mergeStartX = Math.min(mergeEndX - 28, lastX)
            }
            showMergeDot = false
          } else {
            mergeStartX = lastX + idealShoulder
            mergeEndX = mergeStartX + curveSpan
            showMergeDot = true
          }
        } else {
          mergeStartX = lastX + idealShoulder
          mergeEndX = mergeStartX + curveSpan
          showMergeDot = true
        }

        // 保证水平轨段严格非负，防止极端缩放时路径折返
        if (mergeStartX < forkEndX) {
          const mid = (forkEndX + mergeStartX) / 2
          forkEndX = mid
          mergeStartX = mid
        }

        const forkCurveD = smoothSCurveTo(forkStartX, my, forkEndX, laneY)
        const mergeCurveD = smoothSCurveTo(mergeStartX, laneY, mergeEndX, my)
        const d = [
          `M ${forkStartX.toFixed(2)} ${my.toFixed(2)}`,
          forkCurveD,
          `L ${mergeStartX.toFixed(2)} ${laneY.toFixed(2)}`,
          mergeCurveD,
        ].join(' ')

        const isDimmed = Boolean(
          (author && author !== dev.id)
          || (props.kindFilter !== 'all' && !cycleNodes.some(n => n.kind === props.kindFilter)),
        )
        const isEmphasized = author === dev.id

        branches.push({
          key: `branch-${dev.id}-${firstNode.id}-${lastNode.id}`,
          devId: dev.id,
          tone: dev.tone,
          nodeIds: new Set(cycleNodes.map(n => n.id)),
          d,
          forkCurveD,
          forkStartX,
          forkEndX,
          firstNodeX: firstX,
          mergeStartX,
          mergeEndX,
          laneY,
          showForkDot,
          showMergeDot,
          color,
          dimmed: isDimmed,
          emphasized: isEmphasized,
        })
      }
    }
  }

  return branches
})

const visibleDeveloperBranches = computed(() => {
  const minX = LEFT_GUTTER - OVERSCAN_PX
  const maxX = stageWidth.value + OVERSCAN_PX
  return allDeveloperBranches.value.filter(b => b.mergeEndX >= minX && b.forkStartX <= maxX)
})

const mainAxisMeta = computed(() => {
  const list = layoutData.value.nodes
  const my = getLaneY('main')
  if (list.length === 0) {
    return {
      xStart: LEFT_GUTTER,
      xLast: LEFT_GUTTER,
      my,
      solidEnd: LEFT_GUTTER,
      futureStart: LEFT_GUTTER,
      futureEnd: LEFT_GUTTER + 128,
      mainNodeWxs: [] as number[],
      visibleSegments: [] as MainAxisSegment[],
    }
  }
  const firstWx = list[0].wx
  const lastWx = list[list.length - 1].wx
  const xStart = worldToScreenX(firstWx)
  const xLast = worldToScreenX(lastWx)
  const rightmostMergeX = allDeveloperBranches.value.reduce((acc, b) => Math.max(acc, b.mergeEndX), xLast + 26)
  const solidTailEnd = Math.max(xLast + 34, rightmostMergeX + 12)
  const solidTailWx = (solidTailEnd - panX.value) / scale.value
  const futureEnd = solidTailEnd + 128
  const futureEndWx = (futureEnd - panX.value) / scale.value
  const byId = layoutData.value.byId
  const mainNodeWxs = list.filter(n => n.lane === 'main').map(n => n.wx)

  const segments: MainAxisSegment[] = []
  let cursorWx = firstWx

  for (const gap of props.majorGaps) {
    const fromNd = byId.get(gap.fromNodeId)
    const toNd = byId.get(gap.toNodeId)
    if (!fromNd || !toNd) continue
    const gx1 = worldToScreenX(fromNd.wx)
    const gx2 = worldToScreenX(toNd.wx)
    if (fromNd.wx > cursorWx) {
      segments.push({
        key: `solid-before-${gap.key}`,
        kind: 'solid',
        x1: worldToScreenX(cursorWx),
        x2: gx1,
        startWx: cursorWx,
        endWx: fromNd.wx,
      })
    }
    segments.push({
      key: gap.key,
      kind: 'gap',
      x1: gx1,
      x2: gx2,
      startWx: fromNd.wx,
      endWx: toNd.wx,
      gapLabel: gap.label,
      gapDaysText: `${gap.days} DAYS`,
    })
    cursorWx = toNd.wx
  }

  segments.push({
    key: 'solid-tail',
    kind: 'solid',
    x1: worldToScreenX(cursorWx),
    x2: solidTailEnd,
    startWx: cursorWx,
    endWx: solidTailWx,
  })
  segments.push({
    key: 'ext-future',
    kind: 'future',
    x1: solidTailEnd,
    x2: futureEnd,
    startWx: solidTailWx,
    endWx: futureEndWx,
  })

  const minX = LEFT_GUTTER - OVERSCAN_PX
  const maxX = stageWidth.value + OVERSCAN_PX
  const visibleSegments = segments.filter(s => s.x2 >= minX && s.x1 <= maxX)

  return {
    xStart,
    xLast,
    my,
    solidEnd: solidTailEnd,
    futureStart: solidTailEnd,
    futureEnd,
    mainNodeWxs,
    visibleSegments,
  }
})

// =============== 视口裁剪 + 分轨道全量标题上下分置排版 ===============
const estimateLabelHalfWidth = (text: string, isOrigin: boolean): number => {
  let units = 0
  for (const ch of text) {
    units += ch.charCodeAt(0) > 127 ? 1 : 0.58
  }
  const fontSize = isOrigin ? 12 : 11
  return Math.max(22, Math.ceil((units * fontSize) / 2) + 5)
}

const culledNodes = computed(() => {
  const minX = LEFT_GUTTER - OVERSCAN_PX
  const maxX = stageWidth.value + OVERSCAN_PX
  return layoutData.value.nodes.filter((node) => {
    const x = worldToScreenX(node.wx)
    return x >= minX && x <= maxX
  })
})

const labelPlacementMap = computed(() => {
  const showFullTitle = scale.value >= 1.45
  type LaneOcc = {
    up0: Array<[number, number]>
    down0: Array<[number, number]>
    up1: Array<[number, number]>
    down1: Array<[number, number]>
  }
  const occByLane: Record<string, LaneOcc> = {}

  const ensureLaneOcc = (laneId: string): LaneOcc => {
    if (!occByLane[laneId]) {
      occByLane[laneId] = { up0: [], down0: [], up1: [], down1: [] }
    }
    return occByLane[laneId]
  }

  const fitsRow = (row: Array<[number, number]>, x: number, halfWidth: number): boolean => {
    for (const [l, r] of row) {
      if (x - halfWidth < r && x + halfWidth > l) return false
    }
    return true
  }

  const result = new Map<string, LabelSlotPlacement>()
  const ordered = [...culledNodes.value].sort((a, b) => {
    const rankA = a.kind === 'origin' ? 0 : a.key ? 1 : 2
    const rankB = b.kind === 'origin' ? 0 : b.key ? 1 : 2
    return rankA - rankB || a.idx - b.idx
  })

  for (const node of ordered) {
    if (!nodeMatchesFilter(node)) continue
    const x = worldToScreenX(node.wx)
    const text = showFullTitle ? node.title : node.short
    const halfWidth = estimateLabelHalfWidth(text, node.kind === 'origin')
    const occ = ensureLaneOcc(node.lane)
    const dev = node.lane !== 'main' ? developerMap.value.get(node.lane) : undefined
    const primary: 'up' | 'down' = dev && dev.laneSlot < 0 ? 'up' : 'down'
    const secondary: 'up' | 'down' = primary === 'up' ? 'down' : 'up'

    const candidates: Array<{ key: keyof LaneOcc; side: 'up' | 'down'; tier: 0 | 1 }> = [
      { key: primary === 'up' ? 'up0' : 'down0', side: primary, tier: 0 },
      { key: secondary === 'up' ? 'up0' : 'down0', side: secondary, tier: 0 },
      { key: secondary === 'up' ? 'up1' : 'down1', side: secondary, tier: 1 },
      { key: primary === 'up' ? 'up1' : 'down1', side: primary, tier: 1 },
    ]

    let placed: LabelSlotPlacement | null = null
    for (const cand of candidates) {
      if (fitsRow(occ[cand.key], x, halfWidth)) {
        occ[cand.key].push([x - halfWidth, x + halfWidth])
        placed = { side: cand.side, tier: cand.tier }
        break
      }
    }
    if (!placed) {
      const fallbackKey = secondary === 'up' ? 'up1' : 'down1'
      occ[fallbackKey].push([x - halfWidth, x + halfWidth])
      placed = { side: secondary, tier: 1 }
    }
    result.set(node.id, placed)
  }

  return result
})

const renderedNodes = computed(() => {
  const showFullTitle = scale.value >= 1.45
  const currentId = currentVersionInfo.value?.node.id ?? null
  const currentBadgeLabel = currentVersionInfo.value?.badgeLabel ?? ''

  return culledNodes.value.map((node) => {
    const x = worldToScreenX(node.wx)
    const y = getLaneY(node.lane)
    const isOrigin = node.kind === 'origin'
    const isRelease = (node.releaseTags?.length ?? 0) > 0
    const isCurrent = currentId === node.id
    const color = node.lane === 'main'
      ? (isOrigin ? 'var(--about-gold)' : 'var(--about-teal)')
      : getLaneColor(node.lane)
    const matched = nodeMatchesFilter(node)
    const placement = labelPlacementMap.value.get(node.id)
    const showLabel = placement !== undefined
    const labelUp = placement?.side === 'up'
    const labelTier = placement?.tier ?? 0
    const stemLen = labelTier === 0 ? 18 : 48
    const yEnd = labelUp ? y - stemLen : y + stemLen
    const yTitle = labelUp ? yEnd - 14 : yEnd + 13
    const yDate = labelUp ? yEnd - 2 : yEnd + 25
    // 「当前版本」信标徽章放在节点标题的相反方向，避免与节点标题重叠
    const beaconUp = !labelUp
    const beaconY = beaconUp ? y - 28 : y + 28
    const beaconWidth = Math.max(66, currentBadgeLabel.length * 8.2 + 16)

    return {
      node,
      x,
      y,
      color,
      isOrigin,
      isRelease,
      isCurrent,
      currentBadgeLabel,
      beaconUp,
      beaconY,
      beaconWidth,
      matched,
      showLabel,
      labelUp,
      labelTier,
      yStemStart: labelUp ? y - 9 : y + 9,
      yEnd,
      yTitle,
      yDate,
      labelText: showFullTitle ? node.title : node.short,
      dateShort: node.date.slice(5),
    }
  })
})

// =============== 活跃节点、平滑上游脉冲与反向切角气泡定位 ===============
const activeNodeId = computed(() => hoveredNodeId.value || pinnedNodeId.value)

const activeNodeState = computed(() => {
  const id = activeNodeId.value
  if (!id) return null
  const node = layoutData.value.byId.get(id)
  if (!node) return null

  const x = worldToScreenX(node.wx)
  const y = getLaneY(node.lane)
  if (x < LEFT_GUTTER - 12 || x > stageWidth.value - 12) return null

  const dev = node.lane !== 'main' ? developerMap.value.get(node.lane) : undefined
  const accent = node.lane === 'main'
    ? (node.kind === 'origin' ? 'var(--about-gold)' : 'var(--about-teal)')
    : getLaneColor(node.lane)
  const laneLabel = node.lane === 'main'
    ? 'MAIN 主干轨'
    : `${dev?.name ?? node.lane} 专属轨`
  const authors = node.authors
    .map(aid => developerMap.value.get(aid))
    .filter((item): item is AboutDeveloperProfile => Boolean(item))

  // 上游脉冲路径：同时产出 WebGL HDR 脉冲参数（主路径）与无 WebGL 降级 SVG 路径
  const xStart = Math.max(mainAxisMeta.value.xStart, LEFT_GUTTER - 60)
  const my = mainAxisMeta.value.my
  let upstreamD = `M ${Math.min(xStart, x).toFixed(2)} ${my.toFixed(2)} L ${x.toFixed(2)} ${my.toFixed(2)}`
  let activeBranchKey = ''
  let threePulse: ThreeActivePulseInput = {
    startX: xStart,
    forkStartX: x,
    forkEndX: x,
    targetX: x,
    targetY: my,
    isMain: true,
    tone: node.kind === 'origin' ? 'main-origin' : 'main-update',
  }
  if (node.lane !== 'main') {
    const branch = allDeveloperBranches.value.find(b => b.devId === node.lane && b.nodeIds.has(node.id))
    if (branch) {
      activeBranchKey = branch.key
      upstreamD = [
        `M ${Math.min(xStart, branch.forkStartX).toFixed(2)} ${my.toFixed(2)}`,
        `L ${branch.forkStartX.toFixed(2)} ${my.toFixed(2)}`,
        branch.forkCurveD,
        `L ${x.toFixed(2)} ${y.toFixed(2)}`,
      ].join(' ')
      threePulse = {
        startX: xStart,
        forkStartX: branch.forkStartX,
        forkEndX: branch.forkEndX,
        targetX: x,
        targetY: y,
        isMain: false,
        tone: branch.tone,
      }
    }
  }

  // 气泡定位：严格遵循与节点文本相反方向渲染——文本在节点下方则卡片在上方，文本在节点上方则卡片在下方。
  const placement = labelPlacementMap.value.get(node.id)
  const labelUp = placement ? placement.side === 'up' : Boolean(dev && dev.laneSlot < 0)
  const bh = measuredBubbleHeight.value || 164
  const placeTop = !labelUp
  const availSideRoom = placeTop ? (y - 8) : (stageHeight.value - y - 8)
  const gap = clamp(availSideRoom - bh, 12, 24)
  const bx = clamp(x - BUBBLE_WIDTH / 2, LEFT_GUTTER + 8, stageWidth.value - BUBBLE_WIDTH - 16)
  const by = placeTop
    ? clamp(y - bh - gap, 6, Math.max(6, y - bh - 10))
    : clamp(y + gap, Math.min(stageHeight.value - bh - 6, y + 10), stageHeight.value - bh - 6)

  const portLocalX = clamp(x - bx, 28, BUBBLE_WIDTH - 28)
  const portX = bx + portLocalX
  const portY = placeTop ? by + bh : by
  const midY = (y + portY) / 2
  const wireD = `M ${x.toFixed(2)} ${y.toFixed(2)} C ${x.toFixed(2)} ${midY.toFixed(2)}, ${portX.toFixed(2)} ${midY.toFixed(2)}, ${portX.toFixed(2)} ${portY.toFixed(2)}`

  const isCurrent = currentVersionInfo.value?.node.id === node.id

  return {
    node,
    x,
    y,
    accent,
    laneLabel,
    authors,
    upstreamD,
    activeBranchKey,
    threePulse,
    wireD,
    bx,
    by,
    placeTop,
    portLocalX,
    pinned: pinnedNodeId.value === node.id,
    currentVersionTag: isCurrent ? (currentVersionInfo.value?.bubbleTag ?? '当前运行版本') : '',
  }
})

watch(activeNodeId, (nextId, prevId) => {
  if (!nextId) return
  bubbleInstantMove.value = !prevId || isDragging.value || isScrubbing.value || isCameraAnimating.value
})

const effectiveBubbleInstant = computed(() => (
  bubbleInstantMove.value || isDragging.value || isScrubbing.value || isCameraAnimating.value
))

// =============== 指针平移、滚轮缩放与节点交互 ===============
const handleWheel = (event: WheelEvent): void => {
  const rect = stageRef.value?.getBoundingClientRect()
  if (!rect) return
  // 按住 Shift + 滚轮或触控板横向滚动时支持水平平移，普通滚轮围绕光标平滑缩放
  if (Math.abs(event.deltaX) > Math.abs(event.deltaY) || event.shiftKey) {
    const delta = Math.abs(event.deltaX) > Math.abs(event.deltaY) ? event.deltaX : event.deltaY
    panVelocity = 0
    targetPanX = clampPanFor(targetScale, targetPanX - delta * 1.15)
    ensureCameraLoop()
    return
  }

  panVelocity = 0
  const cursorX = event.clientX - rect.left
  const factor = Math.exp(-clamp(event.deltaY, -240, 240) * 0.00145)
  const currentTargetPct = (targetScale / BASE_COMFORT_SCALE) * 100
  setZoomPercent(currentTargetPct * factor, true, cursorX)
}

const handleStagePointerDown = (event: PointerEvent): void => {
  if (event.button !== 0) return
  const target = event.target as HTMLElement | null
  if (target?.closest('.bubble-positioner') || target?.closest('.lane-pill') || target?.closest('.viewport-scrubber')) return

  stopCameraLoop()
  panVelocity = 0
  targetScale = scale.value
  targetPanX = panX.value

  isDragging.value = true
  dragMoved = false
  dragStartX = event.clientX
  dragStartPan = panX.value
  lastPointerX = event.clientX
  lastPointerTime = performance.now()
  stageRef.value?.setPointerCapture(event.pointerId)
}

const handleStagePointerMove = (event: PointerEvent): void => {
  if (!isDragging.value) return
  const dx = event.clientX - dragStartX
  if (Math.abs(dx) > 4) dragMoved = true

  const now = performance.now()
  const dtSec = Math.max(0.004, (now - lastPointerTime) / 1000)
  const instantVel = (event.clientX - lastPointerX) / dtSec
  panVelocity = panVelocity * 0.58 + clamp(instantVel, -2400, 2400) * 0.42
  lastPointerX = event.clientX
  lastPointerTime = now

  const nextPan = clampPanFor(scale.value, dragStartPan + dx)
  panX.value = nextPan
  targetPanX = nextPan
  drawGalaxy()
}

const finishDrag = (event: PointerEvent): void => {
  if (!isDragging.value) return
  isDragging.value = false
  if (stageRef.value?.hasPointerCapture(event.pointerId)) {
    stageRef.value.releasePointerCapture(event.pointerId)
  }
  const idleMs = performance.now() - lastPointerTime
  if (idleMs > 90 || !dragMoved || !motionAllowed.value) {
    panVelocity = 0
  } else if (Math.abs(panVelocity) > 36) {
    panVelocity *= 0.52
    ensureCameraLoop()
  } else {
    panVelocity = 0
  }
}

const handleStageClick = (): void => {
  if (!dragMoved && pinnedNodeId.value) {
    pinnedNodeId.value = null
  }
  emit('stage-click')
}

const handleNodeEnter = (nodeId: string): void => {
  if (isDragging.value || isScrubbing.value) return
  hoveredNodeId.value = nodeId
}

const handleNodeLeave = (nodeId: string): void => {
  if (hoveredNodeId.value === nodeId) {
    hoveredNodeId.value = null
  }
}

const handleNodeClick = (nodeId: string): void => {
  if (dragMoved) return
  pinnedNodeId.value = pinnedNodeId.value === nodeId ? null : nodeId
}

const handleLanePillClick = (laneId: string): void => {
  if (laneId === 'main') {
    emit('clear-author')
  } else {
    emit('toggle-author', laneId)
  }
}

const handleWindowKeyDown = (event: KeyboardEvent): void => {
  if (event.key === 'Escape') {
    pinnedNodeId.value = null
  }
}

const syncThreeScene = (): void => {
  if (!threeController || !threeController.supported) return
  const meta = mainAxisMeta.value
  const activeKey = activeNodeState.value?.activeBranchKey ?? ''

  threeController.syncScene({
    width: stageWidth.value,
    height: stageHeight.value,
    panX: panX.value,
    scale: scale.value,
    my: meta.my,
    xStart: meta.xStart,
    solidEnd: meta.solidEnd,
    futureEnd: meta.futureEnd,
    mainNodeWxs: meta.mainNodeWxs,
    worldToScreenX,
    mainSegments: meta.visibleSegments.map(s => ({
      kind: s.kind,
      x1: s.x1,
      x2: s.x2,
      startWx: s.startWx,
      endWx: s.endWx,
    })),
    branches: visibleDeveloperBranches.value.map(b => ({
      forkStartX: b.forkStartX,
      forkEndX: b.forkEndX,
      mergeStartX: b.mergeStartX,
      mergeEndX: b.mergeEndX,
      laneY: b.laneY,
      tone: b.tone,
      dimmed: b.dimmed,
      emphasized: b.emphasized || activeKey === b.key,
    })),
    beacons: renderedNodes.value
      .filter(item => item.matched && item.node.lane === 'main' && (item.isOrigin || item.isRelease || item.isCurrent))
      .map(item => ({
        x: item.x,
        y: item.y,
        major: item.isOrigin,
        isCurrent: item.isCurrent,
      })),
    activePulse: activeNodeState.value?.threePulse ?? null,
  })
}

const syncStageSize = (initial = false): void => {
  const rect = stageRef.value?.getBoundingClientRect()
  if (!rect) return
  stageWidth.value = Math.max(540, Math.round(rect.width))
  stageHeight.value = Math.max(340, Math.round(rect.height))
  if (initial || !hasInitialFramed) {
    focusCurrentVersion(false)
    hasInitialFramed = true
  } else {
    targetPanX = clampPanFor(targetScale, targetPanX)
    panX.value = clampPanFor(scale.value, panX.value)
  }
  syncThreeScene()
}

watch(() => props.isDark, (dark) => {
  threeController?.setTheme(dark, false)
})

watch(motionAllowed, (enabled) => {
  threeController?.setMotion(enabled)
})

watch([mainAxisMeta, visibleDeveloperBranches, activeNodeState, renderedNodes], () => {
  syncThreeScene()
})

const handleReducedMotionChange = (event: MediaQueryListEvent): void => {
  prefersReducedMotion.value = event.matches
}

const handleDocumentVisibilityChange = (): void => {
  threeController?.setActive(!document.hidden)
}

onMounted(() => {
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    reducedMotionQuery = window.matchMedia('(prefers-reduced-motion: reduce)')
    prefersReducedMotion.value = reducedMotionQuery.matches
    reducedMotionQuery.addEventListener('change', handleReducedMotionChange)
  }

  if (canvasRef.value) {
    threeController = createAboutChronicleThree(canvasRef.value, props.isDark)
    webglSupported.value = threeController.supported
    threeController.setMotion(motionAllowed.value)
    threeController.setActive(!document.hidden)
  }
  syncStageSize(true)

  if (stageRef.value && typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => syncStageSize(false))
    resizeObserver.observe(stageRef.value)
  }
  window.addEventListener('keydown', handleWindowKeyDown)
  document.addEventListener('visibilitychange', handleDocumentVisibilityChange)
})

onActivated(() => {
  threeController?.setActive(!document.hidden)
  syncThreeScene()
})

onDeactivated(() => {
  threeController?.setActive(false)
})

onBeforeUnmount(() => {
  stopCameraLoop()
  threeController?.dispose()
  threeController = null
  resizeObserver?.disconnect()
  resizeObserver = null
  reducedMotionQuery?.removeEventListener('change', handleReducedMotionChange)
  reducedMotionQuery = null
  window.removeEventListener('keydown', handleWindowKeyDown)
  document.removeEventListener('visibilitychange', handleDocumentVisibilityChange)
})
</script>

<template>
  <!-- ~ 多轨星图交互舞台 -->
  <!-- * 说明：固定舒适比例窗口 + 可视区裁剪渲染；每个开发者分支均具备平滑分叉与合回主干曲线；自动高亮当前运行版本 -->
  <!-- * 交互：滚轮缩放、拖拽或横向滚动平移、底部 3px 视口滑条快速跳转、悬停/点击节点在标题反方向弹出切角气泡 -->
  <!-- * 依赖：依赖 createAboutGalaxyRenderer、TimelineBubble 与 MemberAvatar -->
  <!-- * 边界：仅挂载视口及缓冲范围内的 SVG 节点与轨道，上百个版本也能保持流畅 -->
  <main
    ref="stageRef"
    class="timeline-stage"
    :class="{
      'is-dark': isDark,
      'is-dragging': isDragging,
      'is-motion-off': !motionAllowed,
    }"
    aria-label="项目演进开发者多轨时间线"
    @wheel.prevent="handleWheel"
    @pointerdown="handleStagePointerDown"
    @pointermove="handleStagePointerMove"
    @pointerup="finishDrag"
    @pointercancel="finishDrag"
    @click="handleStageClick"
  >
    <!-- Three.js 透明前景 WebGL 画布（复用主壳全局 CosmicBackdrop 背景，专注绘制 3D 主干螺旋、微星尘与分支曲线） -->
    <canvas ref="canvasRef" class="galaxy-canvas" aria-hidden="true" />

    <svg
      class="stage-svg"
      :viewBox="`0 0 ${stageWidth} ${stageHeight}`"
      role="img"
      aria-label="戴森球盒子开发者多轨演进星图"
    >
      <defs>
        <pattern
          id="aboutBpGrid20"
          width="20"
          height="20"
          patternUnits="userSpaceOnUse"
          :patternTransform="`translate(${gridOffset20.toFixed(2)}, 0)`"
        >
          <path d="M 20 0 L 0 0 0 20" fill="none" stroke="var(--about-grid)" stroke-width="1" />
        </pattern>
        <pattern
          id="aboutBpGrid100"
          width="100"
          height="100"
          patternUnits="userSpaceOnUse"
          :patternTransform="`translate(${gridOffset100.toFixed(2)}, 0)`"
        >
          <path d="M 100 0 L 0 0 0 100" fill="none" stroke="var(--about-grid-major)" stroke-width="1" />
        </pattern>
      </defs>

      <!-- 1) 量化蓝图双级极淡参考网格（透出主壳层全局宇宙背景） -->
      <rect :width="stageWidth" :height="stageHeight" fill="url(#aboutBpGrid20)" opacity="0.34" pointer-events="none" />
      <rect :width="stageWidth" :height="stageHeight" fill="url(#aboutBpGrid100)" opacity="0.34" pointer-events="none" />

      <!-- 2) 可视区月份纵向坐标标尺 -->
      <g v-for="rule in visibleMonthRules" :key="rule.label" pointer-events="none">
        <line
          :x1="rule.x"
          y1="16"
          :x2="rule.x"
          :y2="stageHeight - 16"
          stroke="var(--ds-border-subtle)"
        />
        <text
          :x="rule.x + 6"
          y="28"
          fill="var(--ds-text-muted)"
          font-size="10.5"
          class="svg-mono"
        >
          {{ rule.label }}
        </text>
      </g>

      <!-- 3) 开发者轨道极淡水平参考基线（从该开发者首次提交处起始） -->
      <line
        v-for="rail in referenceRails"
        :key="`rail-${rail.id}`"
        :x1="rail.x1"
        :y1="rail.y"
        :x2="rail.x2"
        :y2="rail.y"
        stroke="var(--about-rail-faint)"
        stroke-dasharray="2 6"
        pointer-events="none"
      />

      <!-- 4) 无 WebGL 环境静默降级线框（正常 WebGL 模式下由 Three.js 着色器绘制主干与全部曲线） -->
      <g v-if="!webglSupported" pointer-events="none">
        <template v-for="seg in mainAxisMeta.visibleSegments" :key="`fb-${seg.key}`">
          <line
            :x1="seg.x1"
            :y1="mainAxisMeta.my"
            :x2="seg.x2"
            :y2="mainAxisMeta.my"
            stroke="var(--about-axis)"
            :stroke-width="seg.kind === 'solid' ? 1.8 : 1.1"
            :stroke-dasharray="seg.kind === 'solid' ? undefined : '3 5'"
          />
        </template>
        <path
          v-for="branch in visibleDeveloperBranches"
          :key="`fb-${branch.key}`"
          class="lane-path"
          :class="{
            'is-dimmed': branch.dimmed,
            'is-emphasized': branch.emphasized || activeNodeState?.activeBranchKey === branch.key,
          }"
          :d="branch.d"
          fill="none"
          :stroke="branch.color"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
      </g>

      <!-- 5) 长间隔段清晰文字标注 + 开放主干变轨微端口环 -->
      <g pointer-events="none">
        <template v-for="seg in mainAxisMeta.visibleSegments" :key="`gap-meta-${seg.key}`">
          <template v-if="seg.kind === 'gap' && seg.gapDaysText && seg.x2 - seg.x1 > 56">
            <circle
              :cx="(seg.x1 + seg.x2) / 2"
              :cy="mainAxisMeta.my"
              r="2.4"
              fill="var(--about-panel-elevated)"
              stroke="var(--about-star-cyan)"
              stroke-width="1.1"
              stroke-opacity="0.78"
            />
            <text
              :x="(seg.x1 + seg.x2) / 2"
              :y="mainAxisMeta.my - 15"
              fill="var(--ds-text-muted)"
              font-size="10.5"
              font-weight="600"
              text-anchor="middle"
            >
              {{ seg.gapLabel }}
            </text>
            <text
              :x="(seg.x1 + seg.x2) / 2"
              :y="mainAxisMeta.my + 22"
              fill="var(--about-star-cyan)"
              fill-opacity="0.78"
              font-size="9.5"
              text-anchor="middle"
              class="svg-mono"
            >
              {{ seg.gapDaysText }}
            </text>
          </template>
        </template>

        <template v-for="branch in visibleDeveloperBranches" :key="`junc-${branch.key}`">
          <g
            v-if="branch.showForkDot"
            class="lane-junction"
            :class="{
              'is-dimmed': branch.dimmed,
              'is-emphasized': branch.emphasized || activeNodeState?.activeBranchKey === branch.key,
            }"
          >
            <circle
              :cx="branch.forkStartX"
              :cy="mainAxisMeta.my"
              r="2.8"
              fill="var(--about-panel-elevated)"
              :stroke="branch.color"
              stroke-width="1.25"
            />
            <circle
              :cx="branch.forkStartX"
              :cy="mainAxisMeta.my"
              r="1.05"
              :fill="branch.color"
            />
          </g>
          <g
            v-if="branch.showMergeDot"
            class="lane-junction"
            :class="{
              'is-dimmed': branch.dimmed,
              'is-emphasized': branch.emphasized || activeNodeState?.activeBranchKey === branch.key,
            }"
          >
            <circle
              :cx="branch.mergeEndX"
              :cy="mainAxisMeta.my"
              r="3"
              fill="var(--about-panel-elevated)"
              :stroke="branch.color"
              stroke-width="1.35"
            />
            <circle
              :cx="branch.mergeEndX"
              :cy="mainAxisMeta.my"
              r="1.15"
              :fill="branch.color"
            />
          </g>
        </template>
      </g>

      <!-- 6) 气泡对接细线、无 WebGL 降级流线脉冲与轨道准星 -->
      <path
        v-if="!webglSupported"
        class="flow-pulse-edge"
        :class="{ 'is-active': Boolean(activeNodeState) }"
        :d="activeNodeState?.upstreamD ?? ''"
        fill="none"
        :stroke="activeNodeState?.accent ?? 'var(--about-brand)'"
        stroke-width="2"
        stroke-linecap="round"
        pointer-events="none"
      />
      <path
        class="flow-pulse-edge"
        :class="{ 'is-active': Boolean(activeNodeState) }"
        :d="activeNodeState?.wireD ?? ''"
        fill="none"
        :stroke="activeNodeState?.accent ?? 'var(--about-brand)'"
        stroke-width="1.5"
        stroke-linecap="round"
        pointer-events="none"
      />
      <g
        class="focus-ring-wrap"
        :class="{ 'is-active': Boolean(activeNodeState) }"
        :transform="`translate(${(activeNodeState?.x ?? -100).toFixed(2)}, ${(activeNodeState?.y ?? -100).toFixed(2)})`"
        pointer-events="none"
      >
        <g class="focus-ring-scale">
          <circle
            class="focus-ring"
            cx="0"
            cy="0"
            r="14.5"
            fill="none"
            :stroke="activeNodeState?.accent ?? 'var(--about-brand)'"
            stroke-width="1.15"
            stroke-dasharray="3.2 3.2"
          />
        </g>
      </g>

      <!-- 7) 视口裁剪后的持久化多轨演进节点（含当前运行版本双环信标高亮） -->
      <g
        v-for="item in renderedNodes"
        :key="item.node.id"
        class="tl-node"
        :class="{
          'is-dimmed': !item.matched,
          'is-active': activeNodeId === item.node.id,
          'is-current': item.isCurrent,
        }"
        tabindex="0"
        role="button"
        :aria-label="`${item.node.date} ${item.node.title}${item.isCurrent ? '（当前运行版本）' : ''}`"
        @mouseenter="handleNodeEnter(item.node.id)"
        @mouseleave="handleNodeLeave(item.node.id)"
        @focus="handleNodeEnter(item.node.id)"
        @blur="handleNodeLeave(item.node.id)"
        @click.stop="handleNodeClick(item.node.id)"
        @keydown.enter.prevent.stop="handleNodeClick(item.node.id)"
        @keydown.space.prevent.stop="handleNodeClick(item.node.id)"
      >
        <g
          class="tl-node-marker"
          :transform="`translate(${item.x.toFixed(2)}, ${item.y.toFixed(2)})`"
        >
          <!-- 当前版本双环定位信标 -->
          <template v-if="item.isCurrent">
            <circle
              class="current-beacon-pulse"
              cx="0"
              cy="0"
              r="15"
              fill="none"
              stroke="var(--about-current-accent)"
              stroke-width="1.2"
            />
            <circle
              cx="0"
              cy="0"
              r="11.5"
              fill="var(--about-current-accent)"
              fill-opacity="0.14"
              stroke="var(--about-current-accent)"
              stroke-width="1.4"
            />
          </template>

          <g class="tl-node-scale">
            <template v-if="item.isOrigin || item.isRelease">
              <polygon
                :points="item.isOrigin ? '0,-10 10,0 0,10 -10,0' : '0,-8.5 8.5,0 0,8.5 -8.5,0'"
                fill="none"
                :stroke="item.isCurrent ? 'var(--about-current-accent)' : item.color"
                stroke-width="1.15"
                :stroke-opacity="item.isOrigin ? 0.75 : 0.7"
              />
              <path
                :d="item.isOrigin
                  ? 'M -13 0 L 0 -0.9 L 13 0 L 0 0.9 Z M 0 -13 L 0.9 0 L 0 13 L -0.9 0 Z'
                  : 'M -11 0 L 0 -0.8 L 11 0 L 0 0.8 Z M 0 -11 L 0.8 0 L 0 11 L -0.8 0 Z'"
                :fill="item.isCurrent ? 'var(--about-current-accent)' : item.color"
                :opacity="isDark ? 0.96 : 0.88"
              />
              <circle
                cx="0"
                cy="0"
                :r="item.isOrigin ? 4.6 : 4.0"
                :fill="item.isCurrent ? 'var(--about-current-accent)' : item.color"
                :fill-opacity="isDark ? 0.48 : 0.28"
              />
              <circle
                cx="0"
                cy="0"
                :r="item.isOrigin ? 2.6 : 2.3"
                :fill="isDark ? '#ffffff' : (item.isCurrent ? 'var(--about-current-accent)' : item.color)"
                :stroke="item.isCurrent ? 'var(--about-current-accent)' : item.color"
                stroke-width="1.2"
              />
            </template>

            <template v-else-if="item.node.lane !== 'main'">
              <rect
                x="-4.6"
                y="-4.6"
                width="9.2"
                height="9.2"
                rx="1"
                fill="var(--about-panel-elevated)"
                :stroke="item.isCurrent ? 'var(--about-current-accent)' : item.color"
                :stroke-width="item.isCurrent ? 1.9 : 1.6"
              />
              <circle cx="0" cy="0" r="2.0" :fill="isDark ? '#ffffff' : (item.isCurrent ? 'var(--about-current-accent)' : item.color)" />
            </template>

            <template v-else>
              <circle
                cx="0"
                cy="0"
                :r="item.isCurrent ? 4.6 : 3.8"
                :fill="item.isCurrent ? 'var(--about-current-accent)' : item.color"
                stroke="var(--about-shell)"
                stroke-width="1.2"
              />
              <circle cx="0" cy="0" r="1.4" :fill="isDark ? '#ffffff' : '#efede8'" opacity="0.95" />
            </template>
          </g>
        </g>

        <!-- 当前运行版本精炼徽标（置于节点标题的对侧，气泡朝该侧展开时自动淡隐避免重叠） -->
        <g
          v-if="item.isCurrent"
          class="current-beacon-tag"
          :class="{
            'is-covered': activeNodeId === item.node.id && activeNodeState?.placeTop === item.beaconUp,
          }"
          :transform="`translate(${item.x.toFixed(2)}, ${item.beaconY.toFixed(2)})`"
          pointer-events="none"
        >
          <line
            x1="0"
            :y1="item.beaconUp ? 10 : -10"
            x2="0"
            :y2="item.beaconUp ? 16 : -16"
            stroke="var(--about-current-accent)"
            stroke-width="1.2"
            stroke-opacity="0.85"
          />
          <rect
            :x="-item.beaconWidth / 2"
            y="-9.5"
            :width="item.beaconWidth"
            height="19"
            rx="2"
            fill="var(--about-panel-elevated)"
            stroke="var(--about-current-accent)"
            stroke-width="1.15"
          />
          <text
            x="0"
            y="3.5"
            fill="var(--about-current-accent)"
            font-size="10"
            font-weight="700"
            text-anchor="middle"
            class="svg-mono"
          >
            {{ item.currentBadgeLabel }}
          </text>
        </g>

        <g
          v-if="item.showLabel"
          class="tl-node-label"
          :class="{
            'is-covered': activeNodeId === item.node.id && activeNodeState?.placeTop === item.labelUp,
          }"
          pointer-events="none"
        >
          <line
            :x1="item.x"
            :y1="item.yStemStart"
            :x2="item.x"
            :y2="item.yEnd"
            :stroke="item.isCurrent ? 'var(--about-current-accent)' : activeNodeId === item.node.id ? item.color : 'var(--ds-border-default)'"
            :stroke-dasharray="item.labelTier > 0 ? '2 2' : undefined"
            :stroke-opacity="item.isCurrent || activeNodeId === item.node.id ? 0.92 : item.labelTier > 0 ? 0.56 : 0.8"
            stroke-width="1"
          />
          <text
            :x="item.x"
            :y="item.yTitle"
            :fill="item.isCurrent || item.isOrigin || item.isRelease || activeNodeId === item.node.id ? 'var(--ds-text-primary)' : 'var(--ds-text-secondary)'"
            :font-size="item.isOrigin || item.isCurrent || item.isRelease ? 12 : 11"
            :font-weight="item.isOrigin || item.isCurrent || item.isRelease || activeNodeId === item.node.id ? 700 : 500"
            text-anchor="middle"
          >
            {{ item.labelText }}
          </text>
          <text
            :x="item.x"
            :y="item.yDate"
            :fill="item.isCurrent ? 'var(--about-current-accent)' : item.isOrigin || item.isRelease || item.node.lane !== 'main' || activeNodeId === item.node.id ? item.color : 'var(--ds-text-muted)'"
            font-size="9.5"
            text-anchor="middle"
            class="svg-mono"
          >
            {{ item.dateShort }}
          </text>
        </g>

        <circle :cx="item.x" :cy="item.y" r="18" fill="transparent" />
      </g>
    </svg>

    <!-- ~ 开发者轨道铭牌（协作者默认锚定在首次提交左侧，滚过首提交后智能贴左跟随） -->
    <aside class="lane-headers" aria-label="开发者轨道图例与筛选">
      <button
        v-for="item in laneHeaders"
        :key="item.id"
        type="button"
        class="lane-pill"
        :class="{
          'is-main-pill': !item.isDev,
          'is-active': activeAuthorId === item.id,
          'is-dimmed': Boolean(effectiveAuthorId && item.isDev && effectiveAuthorId !== item.id),
        }"
        :style="{
          left: `${Math.round(item.x)}px`,
          top: `${item.y}px`,
          '--lane-color': item.color,
        }"
        :title="item.isDev ? `点击独显 ${item.label} 的轨道节点` : '点击显示全部轨道'"
        @mouseenter="item.isDev && emit('hover-dev', item.id)"
        @mouseleave="item.isDev && emit('hover-dev', null)"
        @click.stop="handleLanePillClick(item.id)"
      >
        <div v-if="item.dev" class="lane-av">
          <MemberAvatar
            :preset="item.dev.avatarPreset"
            :name="item.dev.name"
            :src="item.dev.avatarSrc"
            :object-position="item.dev.avatarPosition"
            :unique-key="`lane-${item.dev.id}`"
          />
        </div>
        <span v-else class="lane-diamond" aria-hidden="true" />
        <span>{{ item.label }}</span>
      </button>
    </aside>

    <!-- ~ 底部极细视口定位滑条（仅在历史超出单屏时出现，标示当前窗口区间与当前版本所在位置） -->
    <div
      v-if="scrubberMeta.scrollable"
      ref="scrubberRef"
      class="viewport-scrubber"
      role="slider"
      aria-label="时间线视口定位条"
      :aria-valuenow="Math.round(scrubberMeta.thumbLeftPct)"
      aria-valuemin="0"
      aria-valuemax="100"
      title="点击或拖动快速浏览整段历史"
      @pointerdown="handleScrubberPointerDown"
      @pointermove="handleScrubberPointerMove"
      @pointerup="handleScrubberPointerUp"
      @pointercancel="handleScrubberPointerUp"
    >
      <div class="scrubber-rail">
        <div
          class="scrubber-thumb"
          :style="{
            left: `${scrubberMeta.thumbLeftPct.toFixed(2)}%`,
            width: `${scrubberMeta.thumbWidthPct.toFixed(2)}%`,
          }"
        />
        <span
          v-if="scrubberMeta.currentPct !== null"
          class="scrubber-current-dot"
          :style="{ left: `${scrubberMeta.currentPct.toFixed(2)}%` }"
          aria-hidden="true"
        />
      </div>
    </div>

    <!-- ~ 量化蓝图切角悬浮气泡 -->
    <TimelineBubble
      :node="activeNodeState?.node ?? null"
      :x="activeNodeState?.bx ?? 0"
      :y="activeNodeState?.by ?? 0"
      :port-local-x="activeNodeState?.portLocalX ?? 160"
      :place-top="activeNodeState?.placeTop ?? true"
      :day-offset="activeNodeState?.node.dayOffset ?? 0"
      :total-days="totalDays"
      :lane-label="activeNodeState?.laneLabel ?? ''"
      :accent-color="activeNodeState?.accent ?? 'var(--about-brand)'"
      :authors="activeNodeState?.authors ?? []"
      :pinned="activeNodeState?.pinned ?? false"
      :current-version-tag="activeNodeState?.currentVersionTag ?? ''"
      :instant-move="effectiveBubbleInstant"
      :animations-enabled="motionAllowed"
      @height-change="(h) => { measuredBubbleHeight = h }"
    />
  </main>
</template>

<style scoped lang="scss">
.timeline-stage {
  --tl-ease: cubic-bezier(0.23, 1, 0.32, 1);

  position: relative;
  width: 100%;
  height: 100%;
  min-height: 0;
  flex: 1 1 auto;
  overflow: hidden;
  cursor: grab;
  user-select: none;
  touch-action: none;
}

.timeline-stage.is-dragging {
  cursor: grabbing;
}

.galaxy-canvas,
.stage-svg {
  position: absolute;
  inset: 0;
  display: block;
  width: 100%;
  height: 100%;
}

.galaxy-canvas {
  pointer-events: none;
}

.stage-svg {
  z-index: 5;
}

.svg-mono {
  font-family: var(--ds-font-mono);
  font-variant-numeric: tabular-nums;
}

.lane-headers {
  position: absolute;
  inset: 0;
  z-index: 22;
  background: transparent;
  pointer-events: none;
}

.lane-pill {
  appearance: none;
  position: absolute;
  display: inline-flex;
  height: 30px;
  align-items: center;
  gap: 7px;
  padding: 0 10px 0 5px;
  border: 1px solid var(--ds-border-default);
  border-left: 2.5px solid var(--lane-color, var(--about-brand));
  border-radius: 2px;
  background: color-mix(in srgb, var(--about-panel-elevated) 94%, transparent);
  box-shadow: 0 2px 10px color-mix(in srgb, var(--about-shell) 65%, transparent);
  color: var(--ds-text-secondary);
  font-family: inherit;
  font-size: 11px;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
  pointer-events: auto;
  transform: translateY(-50%);
  transition:
    border-color 180ms ease,
    color 180ms ease,
    opacity 240ms var(--tl-ease),
    transform 220ms var(--tl-ease),
    box-shadow 220ms var(--tl-ease);
}

.lane-pill.is-main-pill {
  border-color: color-mix(in srgb, var(--about-gold) 44%, var(--ds-border-default));
  background: linear-gradient(
    90deg,
    color-mix(in srgb, var(--about-gold) 14%, var(--about-panel-elevated)) 0%,
    color-mix(in srgb, var(--about-panel-elevated) 94%, transparent) 62%
  );
  color: var(--ds-text-primary);
}

.lane-pill:hover {
  border-color: var(--lane-color);
  color: var(--ds-text-primary);
  transform: translateY(-50%) translateX(3px);
}

.lane-pill.is-active {
  border-color: var(--lane-color);
  color: var(--ds-text-primary);
  box-shadow: 0 0 0 1px color-mix(in srgb, var(--lane-color) 34%, transparent);
}

.lane-pill.is-dimmed {
  opacity: 0.34;
}

.lane-av {
  width: 22px;
  height: 22px;
  flex: none;
  overflow: hidden;
  border: 1.5px solid color-mix(in srgb, var(--lane-color, var(--ds-border-default)) 68%, transparent);
  border-radius: 50%;
}

.lane-diamond {
  width: 9px;
  height: 9px;
  flex: none;
  margin: 0 4px;
  border: 1.5px solid var(--about-gold);
  background: var(--about-panel);
  transform: rotate(45deg);
}

// =============== 底部极细 3px 视口定位滑条（与右下角缩放条同排透明悬浮） ===============
.viewport-scrubber {
  position: absolute;
  right: 274px;
  bottom: 14px;
  left: 24px;
  z-index: 26;
  display: flex;
  height: 16px;
  align-items: center;
  cursor: pointer;
}

.scrubber-rail {
  position: relative;
  width: 100%;
  height: 3px;
  border-radius: 2px;
  background: var(--ds-border-subtle);
  transition: height 160ms var(--tl-ease);
}

.viewport-scrubber:hover .scrubber-rail {
  height: 4px;
}

.scrubber-thumb {
  position: absolute;
  top: 0;
  bottom: 0;
  border-radius: 2px;
  background: color-mix(in srgb, var(--about-brand) 62%, transparent);
  transition: background-color 160ms ease;
}

.viewport-scrubber:hover .scrubber-thumb {
  background: var(--about-brand);
}

.scrubber-current-dot {
  position: absolute;
  top: 50%;
  width: 6px;
  height: 6px;
  border: 1px solid var(--about-shell);
  border-radius: 50%;
  background: var(--about-current-accent);
  transform: translate(-50%, -50%);
  pointer-events: none;
}

// =============== SVG 前景节点、变轨微环与无 WebGL 降级线框 ===============
.lane-path {
  stroke-width: 1.85;
  stroke-opacity: 0.84;
  transition:
    opacity 260ms var(--tl-ease),
    stroke-width 220ms var(--tl-ease),
    stroke-opacity 220ms ease;
}

.lane-path.is-emphasized {
  stroke-width: 2.3;
  stroke-opacity: 1;
}

.lane-path.is-dimmed {
  opacity: 0.14;
}

.lane-junction {
  opacity: 0.92;
  transition: opacity 240ms var(--tl-ease);
}

.lane-junction.is-emphasized {
  opacity: 1;
}

.lane-junction.is-dimmed {
  opacity: 0.14;
}

.flow-pulse-edge {
  opacity: 0;
  stroke-dasharray: 9 6;
  animation: about-flow-pulse 900ms linear infinite;
  transition: opacity 220ms var(--tl-ease);
}

.flow-pulse-edge.is-active {
  opacity: 0.92;
}

@keyframes about-flow-pulse {
  to {
    stroke-dashoffset: -15;
  }
}

.focus-ring-wrap {
  opacity: 0;
  transition: opacity 200ms var(--tl-ease);
}

.focus-ring-wrap.is-active {
  opacity: 0.88;
}

.focus-ring-scale {
  transform: scale(1.24);
  transform-box: fill-box;
  transform-origin: center;
  transition: transform 240ms var(--tl-ease);
}

.focus-ring-wrap.is-active .focus-ring-scale {
  transform: scale(1);
}

.focus-ring {
  transform-box: fill-box;
  transform-origin: center;
}

.focus-ring-wrap.is-active .focus-ring {
  animation: about-reticle-spin 16s linear infinite;
}

@keyframes about-reticle-spin {
  to {
    transform: rotate(360deg);
  }
}

.current-beacon-pulse {
  transform-box: fill-box;
  transform-origin: center;
  opacity: 0.65;
  animation: about-current-beacon 2.6s cubic-bezier(0.23, 1, 0.32, 1) infinite;
}

@keyframes about-current-beacon {
  0% {
    opacity: 0.72;
    transform: scale(0.92);
  }
  70% {
    opacity: 0;
    transform: scale(1.48);
  }
  100% {
    opacity: 0;
    transform: scale(1.48);
  }
}

.current-beacon-tag {
  transition: opacity 180ms ease;
}

.current-beacon-tag.is-covered {
  opacity: 0.12;
}

.tl-node {
  cursor: pointer;
  outline: none;
  transition: opacity 260ms var(--tl-ease);
}

.tl-node.is-dimmed {
  opacity: 0.14;
}

.tl-node-scale {
  transform: scale(1);
  transform-box: fill-box;
  transform-origin: center;
  transition: transform 220ms var(--tl-ease);
}

.tl-node:hover .tl-node-scale,
.tl-node:focus-visible .tl-node-scale,
.tl-node.is-active .tl-node-scale {
  transform: scale(1.2);
}

.tl-node-label {
  transition: opacity 200ms ease;
}

.tl-node-label.is-covered {
  opacity: 0.14;
}

.timeline-stage.is-motion-off .lane-pill,
.timeline-stage.is-motion-off .lane-path,
.timeline-stage.is-motion-off .lane-junction,
.timeline-stage.is-motion-off .flow-pulse-edge,
.timeline-stage.is-motion-off .focus-ring-wrap,
.timeline-stage.is-motion-off .focus-ring-scale,
.timeline-stage.is-motion-off .focus-ring,
.timeline-stage.is-motion-off .current-beacon-pulse,
.timeline-stage.is-motion-off .current-beacon-tag,
.timeline-stage.is-motion-off .tl-node,
.timeline-stage.is-motion-off .tl-node-scale {
  transition: none;
  animation: none;
}

@media (prefers-reduced-motion: reduce) {
  .lane-pill,
  .lane-path,
  .lane-junction,
  .flow-pulse-edge,
  .focus-ring-wrap,
  .focus-ring-scale,
  .focus-ring,
  .current-beacon-pulse,
  .current-beacon-tag,
  .tl-node,
  .tl-node-scale {
    transition: none;
    animation: none;
  }
}
</style>
