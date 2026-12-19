import {
  computed,
  nextTick,
  onActivated,
  onBeforeUnmount,
  onDeactivated,
  readonly,
  ref,
  watch,
  type Ref,
} from 'vue'

// =============== 讨论墙区块进度缓动横滑控制器 ===============
// 说明：为双行横向讨论墙提供整列对齐的区块划分、强缓出（cubic-bezier(0.23, 1, 0.32, 1)）平滑滚动、
//       滚轮/触控板手势防抖步进、手滑松手就近吸附与尾部触底自动加载更多能力。
// 边界：不直接发网络请求，仅通过 onLoadMore 回调通知业务层分页；系统开启减少动态时跳过补间动画直接落位；
//       组件失活或卸载时完整释放 RAF、定时器与观察器。

export interface UseBlockScrollRailOptions {
  /** 横向滚动容器元素引用。 */
  readonly railRef: Ref<HTMLElement | null>
  /** 双行网格容器元素引用，用于读取列起点像素偏移。 */
  readonly gridRef: Ref<HTMLElement | null>
  /** 尾部触底哨兵元素引用，用于 IntersectionObserver 预加载下一页。 */
  readonly sentinelRef: Ref<HTMLElement | null>
  /** 当前已加载的卡片数量（不含加载中占位骨架）。 */
  readonly itemCount: Ref<number>
  /** 服务端是否仍有更多帖子分页。 */
  readonly hasMore: Ref<boolean>
  /** 是否处于首次加载态。 */
  readonly loading: Ref<boolean>
  /** 是否处于追加分页加载态。 */
  readonly loadingMore: Ref<boolean>
  /** 触达尾部区块时触发的追加加载回调。 */
  readonly onLoadMore: () => void
  /** 网格固定行数，默认为双行（2）。 */
  readonly rows?: number
}

const DEFAULT_ROWS = 2
const LOAD_THRESHOLD_PX = 220
const RAIL_HORIZONTAL_PADDING_PX = 4
const DESKTOP_GAP_PX = 16
const COMPACT_GAP_PX = 12
const COMPACT_BREAKPOINT_PX = 680
const DESKTOP_MIN_COL_PX = 224
const COMPACT_MIN_COL_PX = 216
const MAX_VISIBLE_COLS = 6

// 滚轮与触控板区块步进参数
const WHEEL_GESTURE_IDLE_MS = 140
const WHEEL_DISCRETE_COOLDOWN_MS = 150
const WHEEL_DISCRETE_MIN_DELTA_PX = 48
const WHEEL_TRACKPAD_DOWNGRADE_DELTA_PX = 40
const WHEEL_TRACKPAD_THRESHOLD_PX = 44
const MANUAL_SNAP_SETTLE_MS = 140

// 强缓出贝塞尔参数：cubic-bezier(0.23, 1, 0.32, 1)
const EASE_X1 = 0.23
const EASE_Y1 = 1
const EASE_X2 = 0.32
const EASE_Y2 = 1

/** 求解三次贝塞尔缓出曲线 cubic-bezier(0.23, 1, 0.32, 1) 在归一化时间 t 处的进度值。 */
function easeOutStrong(t: number): number {
  if (t <= 0) return 0
  if (t >= 1) return 1

  const sampleX = (u: number) => {
    const inv = 1 - u
    return 3 * inv * inv * u * EASE_X1 + 3 * inv * u * u * EASE_X2 + u * u * u
  }
  const sampleDerivativeX = (u: number) => {
    const inv = 1 - u
    return 3 * inv * inv * EASE_X1 + 6 * inv * u * (EASE_X2 - EASE_X1) + 3 * u * u * (1 - EASE_X2)
  }
  const sampleY = (u: number) => {
    const inv = 1 - u
    return 3 * inv * inv * u * EASE_Y1 + 3 * inv * u * u * EASE_Y2 + u * u * u
  }

  let u = t
  for (let i = 0; i < 6; i++) {
    const err = sampleX(u) - t
    if (Math.abs(err) < 1e-5) break
    const deriv = sampleDerivativeX(u)
    if (Math.abs(deriv) < 1e-6) break
    u = Math.min(1, Math.max(0, u - err / deriv))
  }

  // 若牛顿迭代未收敛则回退二分查找保证单调精度。
  if (Math.abs(sampleX(u) - t) > 1e-4) {
    let low = 0
    let high = 1
    u = t
    for (let i = 0; i < 10; i++) {
      const midX = sampleX(u)
      if (Math.abs(midX - t) < 1e-5) break
      if (midX < t) low = u
      else high = u
      u = (low + high) / 2
    }
  }

  return sampleY(u)
}

/** 将 WheelEvent 不同 deltaMode 的增量统一换算为像素值。 */
function normalizeWheelDelta(delta: number, mode: number, pageSpan: number): number {
  if (mode === 1) return delta * 32
  if (mode === 2) return delta * Math.max(320, pageSpan)
  return delta
}

/** 判断用户系统是否开启减少动态偏好。 */
function prefersReducedMotion(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return false
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches
}

export function useBlockScrollRail(options: UseBlockScrollRailOptions) {
  const rows = options.rows ?? DEFAULT_ROWS

  // =============== 区块几何与进度状态 ===============
  const colsPerBlock = ref(4)
  const colWidthPx = ref(252)
  const colGapPx = ref(DESKTOP_GAP_PX)
  const blockOffsets = ref<number[]>([0])
  const activeBlockIndex = ref(0)
  const canScrollLeft = ref(false)
  const canScrollRight = ref(false)

  const blockCount = computed(() => Math.max(1, blockOffsets.value.length))
  const gridStyle = computed<Record<string, string>>(() => ({
    '--rail-col-width': `${colWidthPx.value}px`,
    '--rail-col-gap': `${colGapPx.value}px`,
  }))

  // =============== 动画与手势内部句柄 ===============
  let animationFrameId: number | null = null
  let animationReleaseFrameId: number | null = null
  let isAnimating = false
  let animTargetLeft: number | null = null
  let animTargetBlock: number | null = null
  let pendingAdvanceAfterLoad = false

  let wheelAccum = 0
  let lastWheelAt = 0
  let lastWheelDirection = 0
  let lastDiscreteStepAt = 0
  let wheelGestureKind: 'idle' | 'discrete' | 'trackpad' = 'idle'
  let trackpadGestureLocked = false
  let wheelResetTimer: ReturnType<typeof setTimeout> | null = null
  let snapSettleTimer: ReturnType<typeof setTimeout> | null = null

  let intersectionObserver: IntersectionObserver | null = null
  let resizeObserver: ResizeObserver | null = null
  let lastRailClientWidth = 0

  function cancelScrollAnimation(): void {
    if (animationFrameId !== null) {
      cancelAnimationFrame(animationFrameId)
      animationFrameId = null
    }
    if (animationReleaseFrameId !== null) {
      cancelAnimationFrame(animationReleaseFrameId)
      animationReleaseFrameId = null
    }
    isAnimating = false
    animTargetLeft = null
    animTargetBlock = null
  }

  function clearTimers(): void {
    if (wheelResetTimer !== null) {
      clearTimeout(wheelResetTimer)
      wheelResetTimer = null
    }
    if (snapSettleTimer !== null) {
      clearTimeout(snapSettleTimer)
      snapSettleTimer = null
    }
  }

  function getMaxScrollLeft(): number {
    const el = options.railRef.value
    if (!el) return 0
    return Math.max(0, el.scrollWidth - el.clientWidth)
  }

  /** 根据容器当前宽度计算整列铺满的列数与整数像素列宽，避免边缘裁切半张卡片。 */
  function measureGridMetrics(): boolean {
    const el = options.railRef.value
    if (!el || el.clientWidth <= 0) return false

    const innerWidth = Math.max(220, el.clientWidth - RAIL_HORIZONTAL_PADDING_PX)
    const isCompact = innerWidth <= COMPACT_BREAKPOINT_PX
    const nextGap = isCompact ? COMPACT_GAP_PX : DESKTOP_GAP_PX
    const minCol = isCompact ? COMPACT_MIN_COL_PX : DESKTOP_MIN_COL_PX
    const nextCols = Math.max(1, Math.min(MAX_VISIBLE_COLS, Math.floor((innerWidth + nextGap) / (minCol + nextGap))))
    const nextColWidth = Math.max(180, Math.floor((innerWidth - nextGap * (nextCols - 1)) / nextCols))

    const changed = nextCols !== colsPerBlock.value
      || nextColWidth !== colWidthPx.value
      || nextGap !== colGapPx.value

    colsPerBlock.value = nextCols
    colWidthPx.value = nextColWidth
    colGapPx.value = nextGap
    return changed
  }

  /** 基于当前列数与真实 DOM 列起点重建每个区块的精确对齐 scrollLeft 表。 */
  function recomputeBlockOffsets(): void {
    const el = options.railRef.value
    const grid = options.gridRef.value
    const count = options.itemCount.value

    if (!el || count <= 0) {
      blockOffsets.value = [0]
      activeBlockIndex.value = 0
      syncBoundaryFlags()
      return
    }

    const cols = colsPerBlock.value
    const totalCols = Math.max(1, Math.ceil(count / rows))
    const totalBlocks = Math.max(1, Math.ceil(totalCols / cols))
    const maxLeft = getMaxScrollLeft()
    const stride = colWidthPx.value + colGapPx.value

    const offsets: number[] = []
    for (let blockIdx = 0; blockIdx < totalBlocks; blockIdx++) {
      const startCol = blockIdx * cols
      const childIndex = startCol * rows
      let rawOffset = startCol * stride
      if (grid && childIndex < grid.children.length) {
        const child = grid.children[childIndex] as HTMLElement | undefined
        if (child) {
          rawOffset = child.offsetLeft
        }
      }
      const clamped = Math.min(maxLeft, Math.max(0, Math.round(rawOffset)))
      if (offsets.length === 0 || clamped > offsets[offsets.length - 1] + 2) {
        offsets.push(clamped)
      }
    }

    blockOffsets.value = offsets.length > 0 ? offsets : [0]
    if (activeBlockIndex.value >= blockOffsets.value.length) {
      activeBlockIndex.value = blockOffsets.value.length - 1
    }
    syncBoundaryFlags()
  }

  /** 在 scrollLeft 处寻找最近的区块索引，用于同步进度条与手滑吸附。 */
  function findNearestBlockIndex(scrollLeft: number): number {
    const offsets = blockOffsets.value
    if (offsets.length <= 1) return 0
    let bestIdx = 0
    let bestDist = Math.abs(scrollLeft - offsets[0])
    for (let i = 1; i < offsets.length; i++) {
      const dist = Math.abs(scrollLeft - offsets[i])
      if (dist < bestDist) {
        bestDist = dist
        bestIdx = i
      }
    }
    return bestIdx
  }

  function findNextBlockIndex(baseLeft: number): number {
    const offsets = blockOffsets.value
    for (let i = 0; i < offsets.length; i++) {
      if (offsets[i] > baseLeft + 4) return i
    }
    return -1
  }

  function findPrevBlockIndex(baseLeft: number): number {
    const offsets = blockOffsets.value
    for (let i = offsets.length - 1; i >= 0; i--) {
      if (offsets[i] < baseLeft - 4) return i
    }
    return -1
  }

  function syncBoundaryFlags(): void {
    const el = options.railRef.value
    if (!el) {
      canScrollLeft.value = false
      canScrollRight.value = false
      return
    }
    const refLeft = animTargetLeft !== null ? animTargetLeft : el.scrollLeft
    const maxLeft = getMaxScrollLeft()
    canScrollLeft.value = refLeft > 2
    canScrollRight.value = refLeft < maxLeft - 2
  }

  function maybeTriggerLoadMore(projectedBlockIdx?: number): void {
    const el = options.railRef.value
    if (!el || !options.hasMore.value || options.loading.value || options.loadingMore.value) return

    const nearLastBlock = projectedBlockIdx !== undefined
      ? projectedBlockIdx >= blockOffsets.value.length - 1
      : activeBlockIndex.value >= blockOffsets.value.length - 1
    const nearRightEdge = el.scrollLeft + el.clientWidth >= el.scrollWidth - LOAD_THRESHOLD_PX

    if (nearLastBlock || nearRightEdge) {
      options.onLoadMore()
    }
  }

  // =============== 强缓出平滑滚动核心 ===============
  /** 将滚动条以强缓出曲线平滑移动至指定区块，支持动画中途无缝改向。 */
  function animateToBlock(targetIdx: number, immediate = false): void {
    const el = options.railRef.value
    const offsets = blockOffsets.value
    if (!el || offsets.length === 0) return

    const clampedIdx = Math.max(0, Math.min(offsets.length - 1, targetIdx))
    const targetLeft = offsets[clampedIdx]

    cancelScrollAnimation()
    if (snapSettleTimer !== null) {
      clearTimeout(snapSettleTimer)
      snapSettleTimer = null
    }

    activeBlockIndex.value = clampedIdx
    maybeTriggerLoadMore(clampedIdx)

    const startLeft = el.scrollLeft
    const delta = targetLeft - startLeft

    if (immediate || prefersReducedMotion() || Math.abs(delta) < 1) {
      el.scrollLeft = targetLeft
      syncBoundaryFlags()
      return
    }

    const distancePx = Math.abs(delta)
    const blockSpan = Math.max(1, el.clientWidth)
    // 小幅吸附 220ms 干脆落位；常规单区块 340~420ms 强缓出滑行，多区块跨跳适度延长至 540ms。
    const durationMs = distancePx < 60
      ? 220
      : Math.min(540, Math.round(320 + Math.min(2.2, distancePx / blockSpan) * 100))

    const startTime = performance.now()
    isAnimating = true
    animTargetLeft = targetLeft
    animTargetBlock = clampedIdx
    syncBoundaryFlags()

    const tick = (now: number) => {
      const elapsed = now - startTime
      const progress = Math.min(1, elapsed / durationMs)
      const eased = easeOutStrong(progress)
      el.scrollLeft = startLeft + delta * eased

      if (progress < 1) {
        animationFrameId = requestAnimationFrame(tick)
        return
      }

      el.scrollLeft = targetLeft
      animationFrameId = null
      animTargetLeft = null
      animTargetBlock = null
      syncBoundaryFlags()
      maybeTriggerLoadMore(clampedIdx)

      // 延后一帧释放动画标记，避免末尾原生 scroll 事件误触发二次吸附。
      animationReleaseFrameId = requestAnimationFrame(() => {
        animationReleaseFrameId = null
        isAnimating = false
      })
    }

    animationFrameId = requestAnimationFrame(tick)
  }

  function scrollToBlock(blockIndex: number, immediate = false): void {
    pendingAdvanceAfterLoad = false
    animateToBlock(blockIndex, immediate)
  }

  function stepBlock(direction: -1 | 1): void {
    const el = options.railRef.value
    if (!el) return
    const baseLeft = animTargetLeft !== null ? animTargetLeft : el.scrollLeft

    if (direction > 0) {
      const nextIdx = findNextBlockIndex(baseLeft)
      if (nextIdx !== -1) {
        pendingAdvanceAfterLoad = false
        animateToBlock(nextIdx)
        return
      }
      if (options.hasMore.value) {
        pendingAdvanceAfterLoad = true
        options.onLoadMore()
      }
      return
    }

    pendingAdvanceAfterLoad = false
    const prevIdx = findPrevBlockIndex(baseLeft)
    if (prevIdx !== -1) {
      animateToBlock(prevIdx)
    }
  }

  function requestMoreAndAdvance(): void {
    if (!options.hasMore.value || options.loadingMore.value) return
    pendingAdvanceAfterLoad = true
    options.onLoadMore()
  }

  function resetWheelGestureState(): void {
    wheelAccum = 0
    lastWheelDirection = 0
    lastDiscreteStepAt = 0
    wheelGestureKind = 'idle'
    trackpadGestureLocked = false
  }

  function resetToStart(): void {
    cancelScrollAnimation()
    clearTimers()
    pendingAdvanceAfterLoad = false
    resetWheelGestureState()
    activeBlockIndex.value = 0
    if (options.railRef.value) {
      options.railRef.value.scrollLeft = 0
    }
    syncBoundaryFlags()
  }

  // =============== 滚轮、手动拖动吸附与键盘交互 ===============
  function scheduleSnapSettle(): void {
    if (snapSettleTimer !== null) {
      clearTimeout(snapSettleTimer)
    }
    snapSettleTimer = setTimeout(() => {
      snapSettleTimer = null
      const el = options.railRef.value
      if (!el || isAnimating) return
      const nearestIdx = findNearestBlockIndex(el.scrollLeft)
      const targetLeft = blockOffsets.value[nearestIdx] ?? 0
      if (Math.abs(el.scrollLeft - targetLeft) > 2) {
        animateToBlock(nearestIdx)
      } else {
        activeBlockIndex.value = nearestIdx
        syncBoundaryFlags()
      }
    }, MANUAL_SNAP_SETTLE_MS)
  }

  function handleRailScroll(): void {
    const el = options.railRef.value
    if (!el) return
    syncBoundaryFlags()
    maybeTriggerLoadMore()
    if (isAnimating) return
    activeBlockIndex.value = findNearestBlockIndex(el.scrollLeft)
    scheduleSnapSettle()
  }

  function handleRailPointerDown(): void {
    if (isAnimating) {
      cancelScrollAnimation()
    }
  }

  /** 将滚轮与触控板滑动映射为区块级缓动步进；存在横向区块或后续分页时完全接管滚轮，防止穿透触发整页纵向滚动。 */
  function handleRailWheel(event: WheelEvent): void {
    if (event.ctrlKey) return
    const el = options.railRef.value
    if (!el) return

    const dx = normalizeWheelDelta(event.deltaX, event.deltaMode, el.clientWidth)
    const dy = normalizeWheelDelta(event.deltaY, event.deltaMode, el.clientHeight)
    const horizontalPrimary = Math.abs(dx) > Math.abs(dy)
    const rawDelta = horizontalPrimary ? dx : dy

    const canScrollHorizontally = el.scrollWidth > el.clientWidth + 1
      || blockOffsets.value.length > 1
      || options.hasMore.value

    if (!canScrollHorizontally) {
      if (horizontalPrimary) {
        event.preventDefault()
        event.stopPropagation()
      }
      return
    }

    // 讨论墙处于可横滑状态时始终截断滚轮冒泡（含动画途中、惯性尾段与首尾边界），避免外层页面随动。
    event.preventDefault()
    event.stopPropagation()

    if (Math.abs(rawDelta) < 0.5) return

    const direction: -1 | 1 = rawDelta > 0 ? 1 : -1
    const now = performance.now()
    const dt = now - lastWheelAt
    if (dt > WHEEL_GESTURE_IDLE_MS) {
      wheelAccum = 0
      trackpadGestureLocked = false
      wheelGestureKind = 'idle'
    }
    if (lastWheelDirection !== 0 && lastWheelDirection !== direction) {
      wheelAccum = 0
      trackpadGestureLocked = false
      lastDiscreteStepAt = 0
      wheelGestureKind = 'idle'
    }
    lastWheelAt = now
    lastWheelDirection = direction

    if (wheelResetTimer !== null) {
      clearTimeout(wheelResetTimer)
    }
    wheelResetTimer = setTimeout(() => {
      wheelResetTimer = null
      wheelAccum = 0
      trackpadGestureLocked = false
      lastWheelDirection = 0
      wheelGestureKind = 'idle'
    }, WHEEL_GESTURE_IDLE_MS + 20)

    // 区分桌面有级滚轮与触控板连续惯性流：
    // Windows 125%/150%/175% DPI 缩放下有级滚轮单格常为 53~133px，按单轴首帧幅度识别，
    // 若紧随高频小增量（触控板快速起手惯性）则平滑切入触控板锁定吸收尾段。
    const isSingleAxis = Math.abs(dx) < 0.5 || Math.abs(dy) < 0.5
    const looksLikeDiscrete = event.deltaMode !== 0 || (isSingleAxis && Math.abs(rawDelta) >= WHEEL_DISCRETE_MIN_DELTA_PX)

    if (wheelGestureKind === 'idle') {
      wheelGestureKind = looksLikeDiscrete ? 'discrete' : 'trackpad'
    } else if (
      wheelGestureKind === 'discrete'
      && event.deltaMode === 0
      && dt < 45
      && Math.abs(rawDelta) < WHEEL_TRACKPAD_DOWNGRADE_DELTA_PX
    ) {
      wheelGestureKind = 'trackpad'
      trackpadGestureLocked = true
    }

    if (wheelGestureKind === 'discrete') {
      if (now - lastDiscreteStepAt < WHEEL_DISCRETE_COOLDOWN_MS) return
      lastDiscreteStepAt = now
      stepBlock(direction)
      return
    }

    if (trackpadGestureLocked) return
    wheelAccum += rawDelta
    if (Math.abs(wheelAccum) >= WHEEL_TRACKPAD_THRESHOLD_PX) {
      wheelAccum = 0
      trackpadGestureLocked = true
      stepBlock(direction)
    }
  }

  function handleRailKeydown(event: KeyboardEvent): void {
    const target = event.target as HTMLElement | null
    if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable)) {
      return
    }
    if (event.key === 'ArrowRight') {
      event.preventDefault()
      stepBlock(1)
    } else if (event.key === 'ArrowLeft') {
      event.preventDefault()
      stepBlock(-1)
    }
  }

  // =============== 观察器与生命周期 ===============
  async function refreshLayout(realignActiveBlock = false): Promise<void> {
    const metricsChanged = measureGridMetrics()
    if (metricsChanged) {
      await nextTick()
    }
    recomputeBlockOffsets()

    // 若翻至尾区块途中新分页刚好到达导致该区块对齐点右移，平滑续滑至新对齐点避免落停在旧位置。
    if (isAnimating && animTargetBlock !== null && animTargetLeft !== null) {
      const updatedLeft = blockOffsets.value[Math.min(animTargetBlock, blockOffsets.value.length - 1)]
      if (updatedLeft !== undefined && Math.abs(updatedLeft - animTargetLeft) > 2) {
        animateToBlock(animTargetBlock)
        return
      }
    }

    if (realignActiveBlock && !isAnimating && options.railRef.value) {
      const targetLeft = blockOffsets.value[activeBlockIndex.value] ?? 0
      if (Math.abs(options.railRef.value.scrollLeft - targetLeft) > 2) {
        options.railRef.value.scrollLeft = targetLeft
      }
      syncBoundaryFlags()
    }
  }

  function disconnectObservers(): void {
    intersectionObserver?.disconnect()
    intersectionObserver = null
    resizeObserver?.disconnect()
    resizeObserver = null
  }

  function cleanup(): void {
    cancelScrollAnimation()
    clearTimers()
    resetWheelGestureState()
    disconnectObservers()
  }

  function setupObservers(): void {
    disconnectObservers()
    const root = options.railRef.value
    if (!root) {
      syncBoundaryFlags()
      return
    }

    lastRailClientWidth = root.clientWidth
    void refreshLayout(true)

    if (typeof ResizeObserver !== 'undefined') {
      resizeObserver = new ResizeObserver(() => {
        const widthChanged = root.clientWidth !== lastRailClientWidth
        lastRailClientWidth = root.clientWidth
        void refreshLayout(widthChanged)
        maybeTriggerLoadMore()
      })
      resizeObserver.observe(root)
      if (options.gridRef.value) {
        resizeObserver.observe(options.gridRef.value)
      }
    }

    const sentinel = options.sentinelRef.value
    if (sentinel && typeof IntersectionObserver !== 'undefined') {
      intersectionObserver = new IntersectionObserver(
        (entries) => {
          if (entries.some((entry) => entry.isIntersecting)) {
            maybeTriggerLoadMore()
          }
        },
        {
          root,
          rootMargin: `0px ${LOAD_THRESHOLD_PX}px 0px 0px`,
          threshold: 0,
        },
      )
      intersectionObserver.observe(sentinel)
    }
  }

  watch([options.railRef, options.gridRef, options.sentinelRef], () => {
    setupObservers()
  }, {flush: 'post'})

  watch([options.itemCount, options.hasMore, options.loadingMore], async ([nextCount], [prevCount]) => {
    await nextTick()
    await refreshLayout(false)

    // 用户触底继续向右翻看并等待新分页到达后，自动平滑推进至下一区块。
    if (pendingAdvanceAfterLoad && !options.loadingMore.value) {
      pendingAdvanceAfterLoad = false
      if (nextCount > (prevCount ?? 0)) {
        stepBlock(1)
        return
      }
    }

    if (!options.loadingMore.value) {
      maybeTriggerLoadMore()
    }
  })

  onActivated(() => {
    setupObservers()
  })

  onDeactivated(cleanup)
  onBeforeUnmount(cleanup)

  return {
    colsPerBlock: readonly(colsPerBlock),
    colWidthPx: readonly(colWidthPx),
    colGapPx: readonly(colGapPx),
    gridStyle,
    blockCount,
    activeBlockIndex: readonly(activeBlockIndex),
    canScrollLeft: readonly(canScrollLeft),
    canScrollRight: readonly(canScrollRight),
    handleRailScroll,
    handleRailWheel,
    handleRailPointerDown,
    handleRailKeydown,
    stepBlock,
    scrollToBlock,
    requestMoreAndAdvance,
    resetToStart,
  }
}
