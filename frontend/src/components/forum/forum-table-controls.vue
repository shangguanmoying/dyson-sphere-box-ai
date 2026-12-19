<script setup lang="ts">
import {
  AlignCenter,
  AlignLeft,
  AlignRight,
  AlignVerticalJustifyCenter,
  AlignVerticalJustifyEnd,
  AlignVerticalJustifyStart,
  ArrowDownToLine,
  ArrowLeftToLine,
  ArrowRightToLine,
  ArrowUpToLine,
  Check,
  ChevronDown,
  CircleOff,
  Eraser,
  Maximize2,
  PaintBucket,
  Plus,
  Trash2,
} from '@lucide/vue'
import type {Editor} from '@tiptap/vue-3'
import {computed, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import {FORUM_TEXT_BACKGROUND_LABELS} from '../../utils/forum-text-style'
import {
  FORUM_TABLE_MAX_WIDTH_PCT,
  FORUM_TABLE_MIN_COL_PCT,
  FORUM_TABLE_MIN_WIDTH_PCT,
  normalizeForumTableColWidths,
  type ForumTableCellAlign,
  type ForumTableCellBg,
  type ForumTableCellValign,
} from '../../utils/forum-table-style'
import {
  clearForumTableCellsContent,
  clearForumTableCellsStyle,
  deleteForumTableTarget,
  findActiveTableDom,
  findTablePosByDom,
  insertForumTableColumnAt,
  insertForumTableRowAt,
  readForumTableSelection,
  selectForumTableAll,
  selectForumTableColumn,
  selectForumTableRow,
  setForumTableCellsAttr,
  setForumTableColWidths,
  setForumTableWidth,
  type ForumTableSelectionSnapshot,
} from './forum-editor-table'
import type {DocEditorMode} from './forum-editor-types'

// =============== 金山文档风格表格控制条与悬浮操作栏 ===============
// 职责：
// 1. 在画布顶层为悬停或激活的表格渲染行列控制条、左上角全选块、边界点位「+ 插入行 / 插入列」引导线，以及列宽/表宽拖拽手柄；
// 2. 光标落入单元格或选中行列/多格/整表时，在表格上方呈现紧凑悬浮工具栏（清除样式/内容、背景色、水平对齐、垂直对齐、1:1 均分列宽、适应页宽、快捷插行列与删除）；
// 3. 全部按钮阻止 mousedown 默认行为以维持 ProseMirror CellSelection 不失焦，选区内普通划词时自动让位于划词格式条。
// 边界：挂载于 .doc-canvas-host，不被 .tableWrapper 横向滚动裁剪；拖拽过程直接预览并在松手时提交单次可撤销事务。

const props = defineProps<{
  readonly editor: Editor | null | undefined
  readonly editorMode: DocEditorMode
  readonly hostEl: HTMLElement | null
  readonly scrollEl: HTMLElement | null
  readonly disabled: boolean
  readonly active: boolean
}>()

interface RowMetric {
  readonly index: number
  readonly top: number
  readonly height: number
}

interface ColMetric {
  readonly index: number
  readonly left: number
  readonly width: number
}

interface TableGeometry {
  readonly left: number
  readonly top: number
  readonly width: number
  readonly height: number
  readonly clipLeft: number
  readonly clipRight: number
  readonly clipTop: number
  readonly clipBottom: number
  readonly rows: readonly RowMetric[]
  readonly cols: readonly ColMetric[]
  readonly rowBoundaries: ReadonlyArray<{readonly index: number; readonly y: number}>
  readonly colBoundaries: ReadonlyArray<{readonly index: number; readonly x: number}>
}

type OpenDropdown = 'clear' | 'bg' | 'align' | 'valign' | 'delete' | null

// =============== 活跃表格、几何测量与交互状态 ===============
const toolbarRef = ref<HTMLElement | null>(null)
const snapshot = ref<ForumTableSelectionSnapshot | null>(null)
const geometry = ref<TableGeometry | null>(null)
const openDropdown = ref<OpenDropdown>(null)
const hoveredRowBoundary = ref<number | null>(null)
const hoveredColBoundary = ref<number | null>(null)
const hoveredBgLabel = ref('')

// 拖拽调列宽 / 调表宽实时状态
const colDragState = ref<{
  readonly dividerIndex: number
  readonly guideX: number
  readonly leftPct: number
  readonly rightPct: number
  readonly widths: number[]
} | null>(null)

const widthDragState = ref<{
  readonly guideX: number
  readonly widthPct: number
} | null>(null)

let activeTableEl: HTMLTableElement | null = null
let activeTablePos = -1
let pointerInsideControls = false
let hoverHideTimer: ReturnType<typeof setTimeout> | null = null
let measureRaf: number | null = null
let attachedEditor: Editor | null = null
let attachedScrollEl: HTMLElement | null = null
let tableResizeObserver: ResizeObserver | null = null
let hostResizeObserver: ResizeObserver | null = null

const bgOptions = Object.entries(FORUM_TEXT_BACKGROUND_LABELS) as Array<[ForumTableCellBg, string]>

const alignOptions: ReadonlyArray<{readonly value: ForumTableCellAlign; readonly label: string}> = [
  {value: 'left', label: '左对齐'},
  {value: 'center', label: '居中对齐'},
  {value: 'right', label: '右对齐'},
]

const valignOptions: ReadonlyArray<{readonly value: ForumTableCellValign; readonly label: string}> = [
  {value: 'top', label: '顶部对齐'},
  {value: 'middle', label: '垂直居中'},
  {value: 'bottom', label: '底部对齐'},
]

const isDragging = computed(() => Boolean(colDragState.value || widthDragState.value))

const canRenderControls = computed(() => (
  props.active
  && !props.disabled
  && props.editorMode === 'wysiwyg'
  && Boolean(props.editor && !props.editor.isDestroyed)
  && Boolean(geometry.value && snapshot.value)
))

// 仅在光标/选区位于表格内且并非单元格内普通划词时展示表格悬浮工具栏，避免与划词格式条重叠。
const showFloatingToolbar = computed(() => (
  canRenderControls.value
  && Boolean(snapshot.value?.inTable)
  && !snapshot.value?.isTextRangeInCell
  && !isDragging.value
))

const isColumnContext = computed(() => snapshot.value?.selectionKind === 'col')

const activeAlignIcon = computed(() => {
  const align = snapshot.value?.activeAlign ?? 'left'
  if (align === 'center') return AlignCenter
  if (align === 'right') return AlignRight
  return AlignLeft
})

const activeValignIcon = computed(() => {
  const valign = snapshot.value?.activeValign ?? 'top'
  if (valign === 'middle') return AlignVerticalJustifyCenter
  if (valign === 'bottom') return AlignVerticalJustifyEnd
  return AlignVerticalJustifyStart
})

const deleteButtonTitle = computed(() => {
  const kind = snapshot.value?.selectionKind
  if (kind === 'table') return '删除整个表格'
  if (kind === 'row') return '删除选中行'
  if (kind === 'col') return '删除选中列'
  return '删除行 / 列 / 表格'
})

// 计算悬浮工具栏坐标（优先停靠在列表头控制条上方，顶部不足时翻转至表格下方）。
const floatingToolbarStyle = computed(() => {
  const g = geometry.value
  const host = props.hostEl
  if (!g || !host) return {}
  const hostWidth = host.clientWidth || 800
  const hostHeight = host.clientHeight || 600
  const barWidth = toolbarRef.value?.offsetWidth || 344
  const barHeight = toolbarRef.value?.offsetHeight || 36
  const gap = 10

  const topAbove = g.top - 14 - gap - barHeight
  const placeBelow = topAbove < Math.max(8, g.clipTop + 4)
  const rawTop = placeBelow ? g.top + g.height + 10 : topAbove
  const clampedTop = Math.min(hostHeight - barHeight - 8, Math.max(8, rawTop))

  const centerX = (Math.max(g.left, g.clipLeft) + Math.min(g.left + g.width, g.clipRight)) / 2
  const clampedLeft = Math.min(hostWidth - barWidth - 12, Math.max(12, centerX - barWidth / 2))

  return {
    left: `${Math.round(clampedLeft)}px`,
    top: `${Math.round(clampedTop)}px`,
  }
})

// =============== 表格几何测量与追踪 ===============
function clearHoverHideTimer(): void {
  if (hoverHideTimer !== null) {
    clearTimeout(hoverHideTimer)
    hoverHideTimer = null
  }
}

function observeActiveTable(el: HTMLTableElement | null): void {
  tableResizeObserver?.disconnect()
  if (el && typeof ResizeObserver !== 'undefined') {
    tableResizeObserver = new ResizeObserver(() => scheduleMeasure())
    tableResizeObserver.observe(el)
  }
}

function resetState(): void {
  activeTableEl = null
  activeTablePos = -1
  snapshot.value = null
  geometry.value = null
  openDropdown.value = null
  hoveredRowBoundary.value = null
  hoveredColBoundary.value = null
  observeActiveTable(null)
}

function measureNow(): void {
  const ed = props.editor
  const host = props.hostEl
  if (!ed || ed.isDestroyed || !host || !props.active || props.disabled || props.editorMode !== 'wysiwyg') {
    resetState()
    return
  }

  // 若光标当前处于某张表格内，优先锁定该表格；否则维持当前悬停表格。
  const focusedTable = findActiveTableDom(ed)
  if (focusedTable) {
    if (activeTableEl !== focusedTable.dom) {
      activeTableEl = focusedTable.dom
      observeActiveTable(activeTableEl)
    }
    activeTablePos = focusedTable.pos
  } else if (activeTableEl) {
    if (!activeTableEl.isConnected || !ed.view.dom.contains(activeTableEl)) {
      resetState()
      return
    }
    const found = findTablePosByDom(ed, activeTableEl)
    if (!found) {
      resetState()
      return
    }
    activeTablePos = found.pos
  } else {
    resetState()
    return
  }

  const nextSnap = readForumTableSelection(ed, activeTablePos)
  if (!nextSnap) {
    resetState()
    return
  }
  snapshot.value = nextSnap

  const hostRect = host.getBoundingClientRect()
  const scrollRect = props.scrollEl?.getBoundingClientRect() ?? hostRect
  const tableRect = activeTableEl.getBoundingClientRect()
  const wrapperEl = activeTableEl.closest<HTMLElement>('.tableWrapper')
  const wrapperRect = wrapperEl?.getBoundingClientRect() ?? tableRect

  // 表格完全滚出画布可视区域时收起控制层。
  if (
    tableRect.width <= 0
    || tableRect.height <= 0
    || tableRect.bottom < scrollRect.top + 8
    || tableRect.top > scrollRect.bottom - 8
  ) {
    geometry.value = null
    openDropdown.value = null
    return
  }

  const rowEls = Array.from(activeTableEl.querySelectorAll<HTMLTableRowElement>(':scope > tbody > tr'))
  if (!rowEls.length) {
    geometry.value = null
    return
  }
  const firstRowCells = Array.from(rowEls[0].querySelectorAll<HTMLTableCellElement>(':scope > th, :scope > td'))
  if (!firstRowCells.length) {
    geometry.value = null
    return
  }

  const rows: RowMetric[] = rowEls.map((tr, index) => {
    const r = tr.getBoundingClientRect()
    return {index, top: r.top - hostRect.top, height: r.height}
  })

  const cols: ColMetric[] = firstRowCells.map((cell, index) => {
    const c = cell.getBoundingClientRect()
    return {index, left: c.left - hostRect.left, width: c.width}
  })

  const rowBoundaries: Array<{index: number; y: number}> = [
    {index: 0, y: rows[0].top},
    ...rows.map((r, idx) => ({index: idx + 1, y: r.top + r.height})),
  ]

  const colBoundaries: Array<{index: number; x: number}> = [
    {index: 0, x: cols[0].left},
    ...cols.map((c, idx) => ({index: idx + 1, x: c.left + c.width})),
  ]

  geometry.value = {
    left: tableRect.left - hostRect.left,
    top: tableRect.top - hostRect.top,
    width: tableRect.width,
    height: tableRect.height,
    clipLeft: Math.max(scrollRect.left, wrapperRect.left) - hostRect.left,
    clipRight: Math.min(scrollRect.right, wrapperRect.right) - hostRect.left,
    clipTop: scrollRect.top - hostRect.top,
    clipBottom: scrollRect.bottom - hostRect.top,
    rows,
    cols,
    rowBoundaries,
    colBoundaries,
  }
}

function scheduleMeasure(): void {
  if (measureRaf !== null) cancelAnimationFrame(measureRaf)
  measureRaf = requestAnimationFrame(() => {
    measureRaf = null
    measureNow()
  })
}

function scheduleHideHoveredTable(): void {
  clearHoverHideTimer()
  hoverHideTimer = setTimeout(() => {
    hoverHideTimer = null
    if (pointerInsideControls || isDragging.value) return
    const ed = props.editor
    if (ed && findActiveTableDom(ed)) return
    resetState()
  }, 160)
}

function handleScrollHostMouseMove(event: MouseEvent): void {
  if (!props.active || props.disabled || props.editorMode !== 'wysiwyg' || isDragging.value) return
  const target = event.target
  if (!(target instanceof Element)) return
  const table = target.closest<HTMLTableElement>('table[data-forum-table]')
  if (table) {
    clearHoverHideTimer()
    if (table !== activeTableEl) {
      const ed = props.editor
      if (!ed) return
      const found = findTablePosByDom(ed, table)
      if (!found) return
      activeTableEl = table
      activeTablePos = found.pos
      observeActiveTable(table)
      scheduleMeasure()
    }
    return
  }

  // 光标不在任何表格内且鼠标移出表格区（含上方/左侧控制条缓冲区）时，延迟收起悬停条。
  const g = geometry.value
  const host = props.hostEl
  if (activeTableEl && g && host && !snapshot.value?.inTable) {
    const hr = host.getBoundingClientRect()
    const mx = event.clientX - hr.left
    const my = event.clientY - hr.top
    const inNearZone = (
      mx >= g.left - 28
      && mx <= g.left + g.width + 20
      && my >= g.top - 32
      && my <= g.top + g.height + 16
    )
    if (!inNearZone) {
      scheduleHideHoveredTable()
    }
  }
}

function handleScrollCapture(): void {
  if (activeTableEl || props.editor?.isActive('table')) {
    scheduleMeasure()
  }
}

function handleDocumentPointerDown(event: PointerEvent): void {
  if (!openDropdown.value) return
  const target = event.target
  if (target instanceof Element && target.closest('.ftc-toolbar')) return
  openDropdown.value = null
}

function handleKeyDownGlobal(event: KeyboardEvent): void {
  if (event.key === 'Escape' && openDropdown.value) {
    openDropdown.value = null
  }
}

// =============== 列宽拖拽与整体表宽拖拽 ===============
function startColResize(dividerIndex: number, event: PointerEvent): void {
  const ed = props.editor
  const g = geometry.value
  const snap = snapshot.value
  const host = props.hostEl
  if (!ed || !g || !snap || !host || !activeTableEl || dividerIndex <= 0 || dividerIndex >= snap.colCount) return

  event.preventDefault()
  event.stopPropagation()
  openDropdown.value = null

  const startX = event.clientX
  const hostRect = host.getBoundingClientRect()
  const tableWidthPx = Math.max(1, g.width)
  const initialRawWidths = g.cols.map((c) => Math.max(FORUM_TABLE_MIN_COL_PCT, (c.width / tableWidthPx) * 100))
  const startWidths = normalizeForumTableColWidths(initialRawWidths, snap.colCount)
    ?? Array.from({length: snap.colCount}, () => Math.round(100 / snap.colCount))
  const leftIdx = dividerIndex - 1
  const rightIdx = dividerIndex
  const pairTotal = startWidths[leftIdx] + startWidths[rightIdx]
  const minCol = Math.min(FORUM_TABLE_MIN_COL_PCT, Math.floor(pairTotal / 2))
  const colEls = Array.from(activeTableEl.querySelectorAll<HTMLElement>(':scope > colgroup > col'))

  colDragState.value = {
    dividerIndex,
    guideX: g.cols[rightIdx].left,
    leftPct: startWidths[leftIdx],
    rightPct: startWidths[rightIdx],
    widths: [...startWidths],
  }

  const onMove = (moveEv: PointerEvent): void => {
    const deltaPct = ((moveEv.clientX - startX) / tableWidthPx) * 100
    const nextLeft = Math.round(Math.min(pairTotal - minCol, Math.max(minCol, startWidths[leftIdx] + deltaPct)))
    const nextRight = pairTotal - nextLeft
    const nextWidths = [...startWidths]
    nextWidths[leftIdx] = nextLeft
    nextWidths[rightIdx] = nextRight

    if (colEls[leftIdx]) colEls[leftIdx].style.width = `${nextLeft}%`
    if (colEls[rightIdx]) colEls[rightIdx].style.width = `${nextRight}%`

    const rightCell = activeTableEl?.querySelectorAll<HTMLTableCellElement>(':scope > tbody > tr:first-child > :is(th, td)')[rightIdx]
    const guideX = rightCell
      ? rightCell.getBoundingClientRect().left - hostRect.left
      : g.cols[rightIdx].left + (moveEv.clientX - startX)

    colDragState.value = {
      dividerIndex,
      guideX,
      leftPct: nextLeft,
      rightPct: nextRight,
      widths: nextWidths,
    }
  }

  const onUp = (): void => {
    window.removeEventListener('pointermove', onMove)
    window.removeEventListener('pointerup', onUp)
    window.removeEventListener('pointercancel', onUp)
    const committed = colDragState.value?.widths ?? null
    colDragState.value = null
    if (committed && activeTablePos >= 0) {
      setForumTableColWidths(ed, activeTablePos, committed)
    }
    scheduleMeasure()
  }

  window.addEventListener('pointermove', onMove)
  window.addEventListener('pointerup', onUp)
  window.addEventListener('pointercancel', onUp)
}

function startTableWidthResize(event: PointerEvent): void {
  const ed = props.editor
  const g = geometry.value
  const host = props.hostEl
  if (!ed || !g || !host || !activeTableEl) return

  event.preventDefault()
  event.stopPropagation()
  openDropdown.value = null

  const wrapperEl = activeTableEl.closest<HTMLElement>('.tableWrapper')
  const wrapperWidth = Math.max(1, wrapperEl?.clientWidth ?? g.width)
  const hostRect = host.getBoundingClientRect()
  const startX = event.clientX
  const startWidthPx = g.width
  const initialPct = Math.round(Math.min(FORUM_TABLE_MAX_WIDTH_PCT, Math.max(FORUM_TABLE_MIN_WIDTH_PCT, (startWidthPx / wrapperWidth) * 100)))

  widthDragState.value = {
    guideX: g.left + g.width,
    widthPct: initialPct,
  }

  const onMove = (moveEv: PointerEvent): void => {
    const nextPx = startWidthPx + (moveEv.clientX - startX)
    const nextPct = Math.round(Math.min(FORUM_TABLE_MAX_WIDTH_PCT, Math.max(FORUM_TABLE_MIN_WIDTH_PCT, (nextPx / wrapperWidth) * 100)))
    if (activeTableEl) {
      activeTableEl.style.width = `${nextPct}%`
    }
    const rect = activeTableEl?.getBoundingClientRect()
    widthDragState.value = {
      guideX: rect ? rect.right - hostRect.left : g.left + nextPx,
      widthPct: nextPct,
    }
  }

  const onUp = (): void => {
    window.removeEventListener('pointermove', onMove)
    window.removeEventListener('pointerup', onUp)
    window.removeEventListener('pointercancel', onUp)
    const committedPct = widthDragState.value?.widthPct ?? 100
    widthDragState.value = null
    if (activeTablePos >= 0) {
      setForumTableWidth(ed, activeTablePos, committedPct >= 100 ? null : committedPct)
    }
    scheduleMeasure()
  }

  window.addEventListener('pointermove', onMove)
  window.addEventListener('pointerup', onUp)
  window.addEventListener('pointercancel', onUp)
}

// =============== 行列控制条与悬浮工具栏动作 ===============
function isRowHighlighted(rowIndex: number): boolean {
  const snap = snapshot.value
  if (!snap || !snap.inTable) return false
  return (snap.selectionKind === 'row' || snap.selectionKind === 'table') && snap.selectedRows.includes(rowIndex)
}

function isRowSoftActive(rowIndex: number): boolean {
  const snap = snapshot.value
  if (!snap || !snap.inTable) return false
  return snap.selectionKind !== 'row' && snap.selectionKind !== 'table' && snap.selectedRows.includes(rowIndex)
}

function isColHighlighted(colIndex: number): boolean {
  const snap = snapshot.value
  if (!snap || !snap.inTable) return false
  return (snap.selectionKind === 'col' || snap.selectionKind === 'table') && snap.selectedCols.includes(colIndex)
}

function isColSoftActive(colIndex: number): boolean {
  const snap = snapshot.value
  if (!snap || !snap.inTable) return false
  return snap.selectionKind !== 'col' && snap.selectionKind !== 'table' && snap.selectedCols.includes(colIndex)
}

function toggleDropdown(name: Exclude<OpenDropdown, null>): void {
  openDropdown.value = openDropdown.value === name ? null : name
}

function handleControlsMouseLeave(): void {
  pointerInsideControls = false
  if (!snapshot.value?.inTable) {
    scheduleHideHoveredTable()
  }
}

function handleLeaveColBoundary(index: number): void {
  if (hoveredColBoundary.value === index) {
    hoveredColBoundary.value = null
  }
}

function handleLeaveRowBoundary(index: number): void {
  if (hoveredRowBoundary.value === index) {
    hoveredRowBoundary.value = null
  }
}

function handleSelectAll(): void {
  if (!props.editor || activeTablePos < 0) return
  openDropdown.value = null
  selectForumTableAll(props.editor, activeTablePos)
  scheduleMeasure()
}

function handleSelectRow(rowIndex: number): void {
  if (!props.editor || activeTablePos < 0) return
  openDropdown.value = null
  selectForumTableRow(props.editor, activeTablePos, rowIndex)
  scheduleMeasure()
}

function handleSelectCol(colIndex: number): void {
  if (!props.editor || activeTablePos < 0) return
  openDropdown.value = null
  selectForumTableColumn(props.editor, activeTablePos, colIndex)
  scheduleMeasure()
}

function handleInsertRowAt(boundaryIndex: number): void {
  if (!props.editor || activeTablePos < 0) return
  openDropdown.value = null
  hoveredRowBoundary.value = null
  insertForumTableRowAt(props.editor, activeTablePos, boundaryIndex)
  scheduleMeasure()
}

function handleInsertColAt(boundaryIndex: number): void {
  if (!props.editor || activeTablePos < 0) return
  openDropdown.value = null
  hoveredColBoundary.value = null
  insertForumTableColumnAt(props.editor, activeTablePos, boundaryIndex)
  scheduleMeasure()
}

function handleContextInsert(side: 'before' | 'after'): void {
  const ed = props.editor
  const snap = snapshot.value
  if (!ed || !snap || activeTablePos < 0) return
  openDropdown.value = null
  if (snap.selectionKind === 'col') {
    const colIdx = side === 'before'
      ? (snap.selectedCols[0] ?? 0)
      : ((snap.selectedCols[snap.selectedCols.length - 1] ?? 0) + 1)
    insertForumTableColumnAt(ed, activeTablePos, colIdx)
  } else {
    const rowIdx = side === 'before'
      ? (snap.selectedRows[0] ?? 0)
      : ((snap.selectedRows[snap.selectedRows.length - 1] ?? 0) + 1)
    insertForumTableRowAt(ed, activeTablePos, rowIdx)
  }
  scheduleMeasure()
}

function handleSetBg(bg: ForumTableCellBg | null): void {
  if (!props.editor || activeTablePos < 0) return
  setForumTableCellsAttr(props.editor, activeTablePos, 'background', bg)
  openDropdown.value = null
  scheduleMeasure()
}

function handleSetAlign(align: ForumTableCellAlign): void {
  if (!props.editor || activeTablePos < 0) return
  setForumTableCellsAttr(props.editor, activeTablePos, 'textAlign', align === 'left' ? null : align)
  openDropdown.value = null
  scheduleMeasure()
}

function handleSetValign(valign: ForumTableCellValign): void {
  if (!props.editor || activeTablePos < 0) return
  setForumTableCellsAttr(props.editor, activeTablePos, 'verticalAlign', valign === 'top' ? null : valign)
  openDropdown.value = null
  scheduleMeasure()
}

function handleClearStyle(): void {
  if (!props.editor || activeTablePos < 0) return
  clearForumTableCellsStyle(props.editor, activeTablePos)
  openDropdown.value = null
  scheduleMeasure()
}

function handleClearContent(): void {
  if (!props.editor || activeTablePos < 0) return
  clearForumTableCellsContent(props.editor, activeTablePos)
  openDropdown.value = null
  scheduleMeasure()
}

function handleEqualizeColumns(): void {
  if (!props.editor || activeTablePos < 0) return
  openDropdown.value = null
  setForumTableColWidths(props.editor, activeTablePos, null)
  scheduleMeasure()
}

function handleFitTableWidth(): void {
  if (!props.editor || activeTablePos < 0) return
  openDropdown.value = null
  setForumTableWidth(props.editor, activeTablePos, null)
  scheduleMeasure()
}

function handleDeleteButtonClick(): void {
  const snap = snapshot.value
  if (!props.editor || !snap || activeTablePos < 0) return
  if (snap.selectionKind === 'table') {
    handleDeleteTarget('table')
    return
  }
  if (snap.selectionKind === 'row') {
    handleDeleteTarget('row')
    return
  }
  if (snap.selectionKind === 'col') {
    handleDeleteTarget('col')
    return
  }
  toggleDropdown('delete')
}

function handleDeleteTarget(target: 'row' | 'col' | 'table'): void {
  if (!props.editor || activeTablePos < 0) return
  openDropdown.value = null
  deleteForumTableTarget(props.editor, activeTablePos, target)
  scheduleMeasure()
}

// =============== 事件绑定与生命周期 ===============
function bindEditor(next: Editor | null | undefined): void {
  if (attachedEditor === next) return
  if (attachedEditor) {
    attachedEditor.off('selectionUpdate', scheduleMeasure)
    attachedEditor.off('transaction', scheduleMeasure)
    attachedEditor.off('update', scheduleMeasure)
    attachedEditor.off('focus', scheduleMeasure)
    attachedEditor.off('blur', scheduleMeasure)
  }
  attachedEditor = next ?? null
  if (attachedEditor) {
    attachedEditor.on('selectionUpdate', scheduleMeasure)
    attachedEditor.on('transaction', scheduleMeasure)
    attachedEditor.on('update', scheduleMeasure)
    attachedEditor.on('focus', scheduleMeasure)
    attachedEditor.on('blur', scheduleMeasure)
  }
  scheduleMeasure()
}

function bindScrollEl(next: HTMLElement | null): void {
  if (attachedScrollEl === next) return
  if (attachedScrollEl) {
    attachedScrollEl.removeEventListener('mousemove', handleScrollHostMouseMove)
    attachedScrollEl.removeEventListener('scroll', handleScrollCapture, true)
  }
  attachedScrollEl = next
  if (attachedScrollEl) {
    attachedScrollEl.addEventListener('mousemove', handleScrollHostMouseMove, {passive: true})
    attachedScrollEl.addEventListener('scroll', handleScrollCapture, {capture: true, passive: true})
  }
}

watch(() => props.editor, (ed) => bindEditor(ed), {immediate: true})
watch(() => props.scrollEl, (el) => bindScrollEl(el), {immediate: true})
watch(() => [props.active, props.disabled, props.editorMode] as const, () => {
  if (!props.active || props.disabled || props.editorMode !== 'wysiwyg') {
    resetState()
  } else {
    scheduleMeasure()
  }
})

onMounted(() => {
  document.addEventListener('pointerdown', handleDocumentPointerDown)
  window.addEventListener('keydown', handleKeyDownGlobal)
  window.addEventListener('resize', scheduleMeasure, {passive: true})
  if (props.hostEl && typeof ResizeObserver !== 'undefined') {
    hostResizeObserver = new ResizeObserver(() => scheduleMeasure())
    hostResizeObserver.observe(props.hostEl)
  }
  scheduleMeasure()
})

onBeforeUnmount(() => {
  clearHoverHideTimer()
  if (measureRaf !== null) cancelAnimationFrame(measureRaf)
  bindEditor(null)
  bindScrollEl(null)
  tableResizeObserver?.disconnect()
  hostResizeObserver?.disconnect()
  document.removeEventListener('pointerdown', handleDocumentPointerDown)
  window.removeEventListener('keydown', handleKeyDownGlobal)
  window.removeEventListener('resize', scheduleMeasure)
})
</script>

<template>
  <!-- ~ 金山文档风格表格控制层（行列控制条 + 边界 `+` 插入 + 列宽/表宽拖拽 + 表头悬浮操作栏） -->
  <!-- * 说明：悬浮于 .doc-canvas-host 内，完全独立于 ProseMirror DOM 与 .tableWrapper 横向滚动容器，避免裁剪与 DOM 变更冲突 -->
  <!-- * 交互：点击行列条整选行/列、点左上角全选表格、悬停边界圆点一键插入行/列、拖拽竖线调列宽、上方悬浮栏调背景与对齐 -->
  <!-- * 依赖：forum-editor-table.ts 原子表格命令与 forum-text-style.scss 全局背景色板 -->
  <!-- * 边界：仅发帖工作台可视化模式启用；单元格内普通划词时隐藏表头悬浮栏以避免与划词格式条冲突 -->
  <div
    v-if="canRenderControls && geometry && snapshot"
    class="ftc-root"
    @mouseenter="pointerInsideControls = true; clearHoverHideTimer()"
    @mouseleave="handleControlsMouseLeave"
  >
    <!-- 1. 左上角全选块 -->
    <button
      type="button"
      class="ftc-corner"
      :class="{'is-selected': snapshot.selectionKind === 'table'}"
      :style="{left: `${geometry.left - 13}px`, top: `${geometry.top - 13}px`}"
      title="全选表格"
      aria-label="全选表格"
      @mousedown.prevent
      @click="handleSelectAll"
    />

    <!-- 2. 顶部列控制条 -->
    <div
      class="ftc-col-strip"
      :style="{
        left: `${geometry.left}px`,
        top: `${geometry.top - 13}px`,
        width: `${geometry.width}px`,
      }"
    >
      <button
        v-for="col in geometry.cols"
        :key="`col-${col.index}`"
        type="button"
        class="ftc-col-seg"
        :class="{
          'is-selected': isColHighlighted(col.index),
          'is-soft': isColSoftActive(col.index),
        }"
        :style="{left: `${col.left - geometry.left}px`, width: `${col.width}px`}"
        :title="`选中第 ${col.index + 1} 列`"
        :aria-label="`选中第 ${col.index + 1} 列`"
        @mousedown.prevent
        @click="handleSelectCol(col.index)"
      />
    </div>

    <!-- 3. 左侧行控制条 -->
    <div
      class="ftc-row-strip"
      :style="{
        left: `${geometry.left - 13}px`,
        top: `${geometry.top}px`,
        height: `${geometry.height}px`,
      }"
    >
      <button
        v-for="row in geometry.rows"
        :key="`row-${row.index}`"
        type="button"
        class="ftc-row-seg"
        :class="{
          'is-selected': isRowHighlighted(row.index),
          'is-soft': isRowSoftActive(row.index),
        }"
        :style="{top: `${row.top - geometry.top}px`, height: `${row.height}px`}"
        :title="`选中第 ${row.index + 1} 行`"
        :aria-label="`选中第 ${row.index + 1} 行`"
        @mousedown.prevent
        @click="handleSelectRow(row.index)"
      />
    </div>

    <!-- 4. 列边界点位与「+ 插入列」引导线 -->
    <template v-if="!isDragging && snapshot.colCount < 20">
      <div
        v-for="b in geometry.colBoundaries"
        :key="`col-b-${b.index}`"
        class="ftc-col-inserter"
        :class="{'is-hot': hoveredColBoundary === b.index}"
        :style="{left: `${b.x}px`, top: `${geometry.top - 7}px`}"
        @mouseenter="hoveredColBoundary = b.index"
        @mouseleave="handleLeaveColBoundary(b.index)"
      >
        <button
          type="button"
          class="ftc-insert-dot"
          :aria-label="`在第 ${b.index + 1} 列位置插入列`"
          @mousedown.prevent
          @click="handleInsertColAt(b.index)"
        >
          <Plus v-if="hoveredColBoundary === b.index" :size="11" :stroke-width="2.6" />
        </button>
        <span v-if="hoveredColBoundary === b.index" class="ftc-insert-tip">插入列</span>
      </div>

      <div
        v-if="hoveredColBoundary !== null && geometry.colBoundaries[hoveredColBoundary]"
        class="ftc-guide-v"
        :style="{
          left: `${geometry.colBoundaries[hoveredColBoundary].x - 1}px`,
          top: `${geometry.top}px`,
          height: `${geometry.height}px`,
        }"
        aria-hidden="true"
      />
    </template>

    <!-- 5. 行边界点位与「+ 插入行」引导线 -->
    <template v-if="!isDragging">
      <div
        v-for="b in geometry.rowBoundaries"
        :key="`row-b-${b.index}`"
        class="ftc-row-inserter"
        :class="{'is-hot': hoveredRowBoundary === b.index}"
        :style="{left: `${geometry.left - 7}px`, top: `${b.y}px`}"
        @mouseenter="hoveredRowBoundary = b.index"
        @mouseleave="handleLeaveRowBoundary(b.index)"
      >
        <button
          type="button"
          class="ftc-insert-dot"
          :aria-label="`在第 ${b.index + 1} 行位置插入行`"
          @mousedown.prevent
          @click="handleInsertRowAt(b.index)"
        >
          <Plus v-if="hoveredRowBoundary === b.index" :size="11" :stroke-width="2.6" />
        </button>
        <span v-if="hoveredRowBoundary === b.index" class="ftc-insert-tip is-row">插入行</span>
      </div>

      <div
        v-if="hoveredRowBoundary !== null && geometry.rowBoundaries[hoveredRowBoundary]"
        class="ftc-guide-h"
        :style="{
          left: `${geometry.left}px`,
          top: `${geometry.rowBoundaries[hoveredRowBoundary].y - 1}px`,
          width: `${geometry.width}px`,
        }"
        aria-hidden="true"
      />
    </template>

    <!-- 6. 内部列分割线拖拽手柄 -->
    <div
      v-for="b in geometry.colBoundaries.slice(1, -1)"
      :key="`resize-col-${b.index}`"
      class="ftc-col-resizer"
      :class="{'is-dragging': colDragState?.dividerIndex === b.index}"
      :style="{
        left: `${b.x - 4}px`,
        top: `${geometry.top}px`,
        height: `${geometry.height}px`,
      }"
      title="拖动调整列宽"
      @pointerdown="startColResize(b.index, $event)"
    />

    <!-- 7. 右侧表格整体宽度拖拽手柄 -->
    <div
      class="ftc-width-resizer"
      :class="{'is-dragging': Boolean(widthDragState)}"
      :style="{
        left: `${geometry.left + geometry.width + 2}px`,
        top: `${geometry.top}px`,
        height: `${geometry.height}px`,
      }"
      title="拖动调整表格宽度"
      @pointerdown="startTableWidthResize"
    >
      <span class="ftc-width-pill" aria-hidden="true" />
    </div>

    <!-- 8. 拖拽列宽 / 表宽实时引导线与百分比指示 -->
    <template v-if="colDragState">
      <div
        class="ftc-guide-v is-resize"
        :style="{
          left: `${colDragState.guideX - 1}px`,
          top: `${geometry.top - 13}px`,
          height: `${geometry.height + 13}px`,
        }"
        aria-hidden="true"
      />
      <div
        class="ftc-resize-badge type-mono"
        :style="{
          left: `${colDragState.guideX}px`,
          top: `${geometry.top - 22}px`,
        }"
      >
        {{ colDragState.leftPct }}% · {{ colDragState.rightPct }}%
      </div>
    </template>

    <template v-if="widthDragState">
      <div
        class="ftc-guide-v is-resize"
        :style="{
          left: `${widthDragState.guideX - 1}px`,
          top: `${geometry.top - 13}px`,
          height: `${geometry.height + 13}px`,
        }"
        aria-hidden="true"
      />
      <div
        class="ftc-resize-badge type-mono"
        :style="{
          left: `${widthDragState.guideX}px`,
          top: `${geometry.top - 22}px`,
        }"
      >
        {{ widthDragState.widthPct }}%
      </div>
    </template>

    <!-- 9. 金山文档风格表格悬浮操作栏 -->
    <div
      v-if="showFloatingToolbar"
      ref="toolbarRef"
      class="ftc-toolbar"
      :style="floatingToolbarStyle"
      role="toolbar"
      aria-label="表格样式与行列操作"
      @mousedown.prevent
    >
      <!-- 清除样式 / 清空内容 -->
      <div class="ftc-tool-wrap">
        <button
          type="button"
          class="ftc-btn"
          :class="{'is-open': openDropdown === 'clear'}"
          title="清除样式或内容"
          aria-label="清除样式或内容"
          @click="toggleDropdown('clear')"
        >
          <Eraser :size="15" :stroke-width="1.85" />
        </button>
        <div v-if="openDropdown === 'clear'" class="ftc-popover ftc-menu-list" role="menu">
          <button type="button" class="ftc-menu-item" role="menuitem" @click="handleClearStyle">
            <span>清除单元格样式</span>
          </button>
          <button type="button" class="ftc-menu-item" role="menuitem" @click="handleClearContent">
            <span>清空单元格内容</span>
          </button>
        </div>
      </div>

      <!-- 单元格背景色 -->
      <div class="ftc-tool-wrap">
        <button
          type="button"
          class="ftc-btn has-caret"
          :class="{'is-open': openDropdown === 'bg'}"
          title="单元格背景色"
          aria-label="单元格背景色"
          @click="toggleDropdown('bg')"
        >
          <span class="ftc-bucket-stack">
            <PaintBucket :size="14" :stroke-width="1.85" />
            <span class="ftc-bucket-bar" :data-cell-bg="snapshot.activeBg || undefined" />
          </span>
          <ChevronDown :size="11" class="ftc-caret" />
        </button>
        <div v-if="openDropdown === 'bg'" class="ftc-popover ftc-bg-popover" role="dialog" aria-label="单元格背景色">
          <div class="ftc-bg-head">
            <span>单元格背景</span>
            <span class="ftc-bg-name">{{ hoveredBgLabel || (snapshot.activeBg ? FORUM_TEXT_BACKGROUND_LABELS[snapshot.activeBg] : '无背景') }}</span>
          </div>
          <div class="ftc-bg-grid">
            <button
              type="button"
              class="ftc-swatch"
              :aria-pressed="!snapshot.activeBg"
              title="无背景"
              aria-label="无背景"
              @mouseenter="hoveredBgLabel = '无背景'"
              @mouseleave="hoveredBgLabel = ''"
              @click="handleSetBg(null)"
            >
              <CircleOff :size="13" />
            </button>
            <button
              v-for="[bgKey, label] in bgOptions"
              :key="bgKey"
              type="button"
              class="ftc-swatch"
              :aria-pressed="snapshot.activeBg === bgKey"
              :title="label"
              :aria-label="label"
              @mouseenter="hoveredBgLabel = label"
              @mouseleave="hoveredBgLabel = ''"
              @click="handleSetBg(bgKey)"
            >
              <span class="ftc-swatch-chip" :data-forum-bg="bgKey" />
            </button>
          </div>
        </div>
      </div>

      <!-- 水平对齐 -->
      <div class="ftc-tool-wrap">
        <button
          type="button"
          class="ftc-btn has-caret"
          :class="{'is-open': openDropdown === 'align'}"
          title="单元格水平对齐"
          aria-label="单元格水平对齐"
          @click="toggleDropdown('align')"
        >
          <component :is="activeAlignIcon" :size="15" :stroke-width="1.85" />
          <ChevronDown :size="11" class="ftc-caret" />
        </button>
        <div v-if="openDropdown === 'align'" class="ftc-popover ftc-menu-list" role="menu">
          <button
            v-for="opt in alignOptions"
            :key="opt.value"
            type="button"
            class="ftc-menu-item"
            :class="{'is-active': snapshot.activeAlign === opt.value}"
            role="menuitemradio"
            :aria-checked="snapshot.activeAlign === opt.value"
            @click="handleSetAlign(opt.value)"
          >
            <AlignLeft v-if="opt.value === 'left'" :size="14" />
            <AlignCenter v-else-if="opt.value === 'center'" :size="14" />
            <AlignRight v-else :size="14" />
            <span>{{ opt.label }}</span>
            <Check v-if="snapshot.activeAlign === opt.value" :size="13" class="ftc-item-check" />
          </button>
        </div>
      </div>

      <!-- 垂直对齐 -->
      <div class="ftc-tool-wrap">
        <button
          type="button"
          class="ftc-btn has-caret"
          :class="{'is-open': openDropdown === 'valign'}"
          title="单元格垂直对齐"
          aria-label="单元格垂直对齐"
          @click="toggleDropdown('valign')"
        >
          <component :is="activeValignIcon" :size="15" :stroke-width="1.85" />
          <ChevronDown :size="11" class="ftc-caret" />
        </button>
        <div v-if="openDropdown === 'valign'" class="ftc-popover ftc-menu-list" role="menu">
          <button
            v-for="opt in valignOptions"
            :key="opt.value"
            type="button"
            class="ftc-menu-item"
            :class="{'is-active': snapshot.activeValign === opt.value}"
            role="menuitemradio"
            :aria-checked="snapshot.activeValign === opt.value"
            @click="handleSetValign(opt.value)"
          >
            <AlignVerticalJustifyStart v-if="opt.value === 'top'" :size="14" />
            <AlignVerticalJustifyCenter v-else-if="opt.value === 'middle'" :size="14" />
            <AlignVerticalJustifyEnd v-else :size="14" />
            <span>{{ opt.label }}</span>
            <Check v-if="snapshot.activeValign === opt.value" :size="13" class="ftc-item-check" />
          </button>
        </div>
      </div>

      <span class="ftc-sep" aria-hidden="true" />

      <!-- 1:1 平均分布各列 -->
      <button
        type="button"
        class="ftc-btn ftc-ratio-btn"
        :class="{'is-accent': Boolean(snapshot.colWidths)}"
        title="平均分布各列 (1:1)"
        aria-label="平均分布各列"
        @click="handleEqualizeColumns"
      >
        <span class="ftc-ratio-glyph type-mono">1:1</span>
      </button>

      <!-- 适应页面宽度 (100%) -->
      <button
        type="button"
        class="ftc-btn"
        :class="{'is-accent': snapshot.tableWidth !== null}"
        title="适应页面宽度 (100%)"
        aria-label="适应页面宽度"
        @click="handleFitTableWidth"
      >
        <Maximize2 :size="14" :stroke-width="1.9" />
      </button>

      <span class="ftc-sep" aria-hidden="true" />

      <!-- 上下文快捷插入行 / 列 -->
      <button
        type="button"
        class="ftc-btn"
        :title="isColumnContext ? '左侧插入列' : '上方插入行'"
        :aria-label="isColumnContext ? '左侧插入列' : '上方插入行'"
        @click="handleContextInsert('before')"
      >
        <ArrowLeftToLine v-if="isColumnContext" :size="15" :stroke-width="1.85" />
        <ArrowUpToLine v-else :size="15" :stroke-width="1.85" />
      </button>

      <button
        type="button"
        class="ftc-btn"
        :title="isColumnContext ? '右侧插入列' : '下方插入行'"
        :aria-label="isColumnContext ? '右侧插入列' : '下方插入行'"
        @click="handleContextInsert('after')"
      >
        <ArrowRightToLine v-if="isColumnContext" :size="15" :stroke-width="1.85" />
        <ArrowDownToLine v-else :size="15" :stroke-width="1.85" />
      </button>

      <!-- 删除行 / 列 / 表格 -->
      <div class="ftc-tool-wrap">
        <button
          type="button"
          class="ftc-btn is-danger"
          :class="{'is-open': openDropdown === 'delete'}"
          :title="deleteButtonTitle"
          :aria-label="deleteButtonTitle"
          @click="handleDeleteButtonClick"
        >
          <Trash2 :size="15" :stroke-width="1.85" />
        </button>
        <div v-if="openDropdown === 'delete'" class="ftc-popover ftc-menu-list is-right" role="menu">
          <button type="button" class="ftc-menu-item" role="menuitem" @click="handleDeleteTarget('row')">
            <span>删除当前行</span>
          </button>
          <button type="button" class="ftc-menu-item" role="menuitem" @click="handleDeleteTarget('col')">
            <span>删除当前列</span>
          </button>
          <div class="ftc-menu-sep" aria-hidden="true" />
          <button type="button" class="ftc-menu-item is-danger" role="menuitem" @click="handleDeleteTarget('table')">
            <span>删除整个表格</span>
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped lang="scss">
.ftc-root {
  position: absolute;
  inset: 0;
  pointer-events: none;
  z-index: 26;
  user-select: none;
}

// =============== 左上角全选块与行列控制条 ===============
.ftc-corner {
  position: absolute;
  width: 12px;
  height: 12px;
  padding: 0;
  border: 1px solid var(--ds-border-default);
  border-radius: 3px 0 0 0;
  background: var(--ds-bg-panel);
  pointer-events: auto;
  cursor: pointer;
  transition: background-color 110ms ease, border-color 110ms ease;

  &:hover {
    background: var(--ds-hover-bg);
    border-color: var(--ds-border-strong);
  }

  &.is-selected {
    background: var(--ds-brand);
    border-color: var(--ds-brand);
  }
}

.ftc-col-strip,
.ftc-row-strip {
  position: absolute;
  pointer-events: none;
}

.ftc-col-strip {
  height: 12px;
}

.ftc-row-strip {
  width: 12px;
}

.ftc-col-seg,
.ftc-row-seg {
  position: absolute;
  padding: 0;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel);
  pointer-events: auto;
  cursor: pointer;
  transition: background-color 100ms ease, border-color 100ms ease;

  &:hover {
    background: var(--ds-hover-bg);
  }

  &.is-soft {
    background: var(--ds-active-bg);
  }

  &.is-selected {
    background: var(--ds-brand);
    border-color: var(--ds-brand);
    z-index: 2;
  }
}

.ftc-col-seg {
  top: 0;
  height: 12px;
  border-bottom: none;
  margin-left: -1px;

  &:first-child {
    margin-left: 0;
  }

  &:last-child {
    border-top-right-radius: 3px;
  }
}

.ftc-row-seg {
  left: 0;
  width: 12px;
  border-right: none;
  margin-top: -1px;

  &:first-child {
    margin-top: 0;
  }

  &:last-child {
    border-bottom-left-radius: 3px;
  }
}

// =============== 边界圆点与「+ 插入行 / 插入列」 ===============
.ftc-col-inserter,
.ftc-row-inserter {
  position: absolute;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  transform: translate(-50%, -50%);
  pointer-events: auto;
  z-index: 6;

  &.is-hot {
    z-index: 12;
  }
}

.ftc-insert-dot {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 5px;
  height: 5px;
  padding: 0;
  border: none;
  border-radius: 999px;
  background: var(--ds-text-muted);
  opacity: 0.72;
  color: var(--ds-brand-contrast-text);
  box-shadow: 0 0 0 1px var(--ds-bg-panel-elevated);
  cursor: pointer;
  transition:
    width 120ms cubic-bezier(0.23, 1, 0.32, 1),
    height 120ms cubic-bezier(0.23, 1, 0.32, 1),
    background-color 120ms ease,
    opacity 120ms ease,
    box-shadow 120ms ease;

  .ftc-col-inserter.is-hot &,
  .ftc-row-inserter.is-hot & {
    width: 18px;
    height: 18px;
    opacity: 1;
    background: var(--ds-brand);
    color: var(--ds-brand-contrast-text);
    box-shadow: 0 2px 8px rgb(0 0 0 / 0.2);
  }
}

.ftc-insert-tip {
  position: absolute;
  bottom: calc(100% + 5px);
  left: 50%;
  transform: translateX(-50%);
  padding: 2px 7px;
  border: 1px solid var(--ds-border-default);
  border-radius: 4px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-primary);
  font-size: 11px;
  line-height: 1.4;
  white-space: nowrap;
  box-shadow: 0 4px 12px rgb(0 0 0 / 0.12);
  pointer-events: none;

  &.is-row {
    left: 50%;
  }
}

.ftc-guide-v,
.ftc-guide-h {
  position: absolute;
  background: var(--ds-brand);
  pointer-events: none;
  z-index: 8;

  &.is-resize {
    opacity: 0.9;
  }
}

.ftc-guide-v {
  width: 2px;
}

.ftc-guide-h {
  height: 2px;
}

// =============== 列宽与表宽拖拽手柄 ===============
.ftc-col-resizer {
  position: absolute;
  width: 8px;
  pointer-events: auto;
  cursor: col-resize;
  z-index: 5;

  &:hover::after,
  &.is-dragging::after {
    content: '';
    position: absolute;
    left: 3px;
    top: 0;
    bottom: 0;
    width: 2px;
    background: var(--ds-brand);
    opacity: 0.72;
  }
}

.ftc-width-resizer {
  position: absolute;
  width: 10px;
  display: flex;
  align-items: center;
  justify-content: center;
  pointer-events: auto;
  cursor: ew-resize;
  z-index: 5;

  &:hover .ftc-width-pill,
  &.is-dragging .ftc-width-pill {
    opacity: 1;
    background: var(--ds-brand);
  }
}

.ftc-width-pill {
  width: 3px;
  height: min(36px, 50%);
  min-height: 18px;
  border-radius: 999px;
  background: var(--ds-border-strong);
  opacity: 0.55;
  transition: opacity 120ms ease, background-color 120ms ease;
}

.ftc-resize-badge {
  position: absolute;
  transform: translate(-50%, -100%);
  padding: 2px 7px;
  border: 1px solid var(--ds-border-default);
  border-radius: 4px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-primary);
  font-size: 11px;
  line-height: 1.35;
  white-space: nowrap;
  box-shadow: 0 4px 12px rgb(0 0 0 / 0.14);
  pointer-events: none;
  z-index: 16;
}

// =============== 金山文档风格表格悬浮工具栏 ===============
.ftc-toolbar {
  position: absolute;
  display: inline-flex;
  align-items: center;
  gap: 2px;
  height: 36px;
  padding: 0 6px;
  border: 1px solid var(--ds-border-default);
  border-radius: 6px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-primary);
  box-shadow: 0 8px 24px rgb(0 0 0 / 0.13), 0 1px 3px rgb(0 0 0 / 0.06);
  pointer-events: auto;
  z-index: 20;
}

:root[data-theme='dark'] .ftc-toolbar {
  box-shadow: 0 12px 30px rgb(0 0 0 / 0.52), 0 1px 4px rgb(0 0 0 / 0.24);
}

.ftc-tool-wrap {
  position: relative;
  display: inline-flex;
  align-items: center;
}

.ftc-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 2px;
  height: 26px;
  min-width: 26px;
  padding: 0 5px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  cursor: pointer;
  transition: background-color 110ms ease, color 110ms ease;

  &:hover,
  &.is-open {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &.is-accent {
    color: var(--ds-brand);
  }

  &.is-danger:hover,
  &.is-danger.is-open {
    background: var(--ds-error-bg);
    color: var(--ds-error);
  }
}

.ftc-caret {
  color: var(--ds-text-muted);
  margin-left: 1px;
}

.ftc-bucket-stack {
  display: inline-flex;
  flex-direction: column;
  align-items: center;
  gap: 1px;
  line-height: 1;
}

.ftc-bucket-bar {
  width: 13px;
  height: 2.5px;
  border-radius: 1px;
  background: var(--ds-border-strong);

  &[data-cell-bg] {
    background: var(--forum-table-bg, var(--ds-brand));
    border: 1px solid var(--ds-border-default);
  }
}

.ftc-ratio-btn {
  padding: 0 6px;
}

.ftc-ratio-glyph {
  font-size: 11px;
  font-weight: 700;
  line-height: 1;
  letter-spacing: -0.03em;
}

.ftc-sep {
  width: 1px;
  height: 15px;
  margin: 0 3px;
  background: var(--ds-border-subtle);
  flex-shrink: 0;
}

// =============== 子菜单与背景色板浮层 ===============
.ftc-popover {
  position: absolute;
  top: calc(100% + 6px);
  left: 0;
  border: 1px solid var(--ds-border-default);
  border-radius: 6px;
  background: var(--ds-bg-panel-elevated);
  box-shadow: 0 10px 26px rgb(0 0 0 / 0.14), 0 1px 3px rgb(0 0 0 / 0.06);
  z-index: 30;

  &.is-right {
    left: auto;
    right: 0;
  }
}

:root[data-theme='dark'] .ftc-popover {
  box-shadow: 0 12px 32px rgb(0 0 0 / 0.54);
}

.ftc-menu-list {
  min-width: 132px;
  padding: 4px;
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.ftc-menu-item {
  display: flex;
  align-items: center;
  gap: 7px;
  width: 100%;
  height: 28px;
  padding: 0 8px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-primary);
  font: inherit;
  font-size: 12px;
  text-align: left;
  white-space: nowrap;
  cursor: pointer;
  transition: background-color 100ms ease, color 100ms ease;

  &:hover {
    background: var(--ds-hover-bg);
  }

  &.is-active {
    background: var(--ds-active-bg);
    font-weight: 600;
  }

  &.is-danger {
    color: var(--ds-error);

    &:hover {
      background: var(--ds-error-bg);
    }
  }
}

.ftc-item-check {
  margin-left: auto;
  color: var(--ds-brand);
}

.ftc-menu-sep {
  height: 1px;
  margin: 3px 4px;
  background: var(--ds-border-subtle);
}

.ftc-bg-popover {
  width: 248px;
  padding: 8px;
}

.ftc-bg-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
  font-size: 11px;
  color: var(--ds-text-muted);
}

.ftc-bg-name {
  color: var(--ds-text-secondary);
  font-weight: 500;
}

.ftc-bg-grid {
  display: grid;
  grid-template-columns: repeat(9, 23px);
  gap: 3px;
}

.ftc-swatch {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 23px;
  height: 23px;
  padding: 0;
  border: 1px solid transparent;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-secondary);
  cursor: pointer;
  transition: background-color 100ms ease, border-color 100ms ease;

  &:hover {
    background: var(--ds-hover-bg);
    border-color: var(--ds-border-strong);
  }

  &[aria-pressed='true'] {
    border-color: var(--ds-brand);
    background: var(--ds-active-bg);
  }
}

.ftc-swatch-chip {
  width: 14px;
  height: 14px;
  border-radius: 2px;
  background-color: var(--forum-text-bg);
  border: 1px solid var(--ds-border-default);
}
</style>
