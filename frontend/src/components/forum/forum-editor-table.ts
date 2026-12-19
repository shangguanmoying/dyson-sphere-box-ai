import Table from '@tiptap/extension-table'
import TableCell from '@tiptap/extension-table-cell'
import TableHeader from '@tiptap/extension-table-header'
import TableRow from '@tiptap/extension-table-row'
import type {Node as ProseMirrorNode} from '@tiptap/pm/model'
import {TextSelection} from '@tiptap/pm/state'
import {
  addColumn,
  addRow,
  CellSelection,
  cellAround,
  deleteColumn,
  deleteRow,
  TableMap,
} from '@tiptap/pm/tables'
import type {EditorView, NodeView} from '@tiptap/pm/view'
import type {Editor} from '@tiptap/vue-3'
import {hasMarkdownTable, markdownToTiptapHtml} from '../../utils/forum-markdown'
import {
  FORUM_TABLE_CELL_ATTRS,
  FORUM_TABLE_META_ATTRS,
  isEqualForumTableColWidths,
  normalizeCellAlign,
  normalizeCellBg,
  normalizeCellValign,
  normalizeForumTableColWidths,
  normalizeForumTableWidth,
  type ForumTableCellAlign,
  type ForumTableCellBg,
  type ForumTableCellValign,
} from '../../utils/forum-table-style'

// =============== 论坛表格 TipTap 扩展与金山文档风格表格命令集 ===============
// 职责：
// 1. 扩展 Table / TableHeader / TableCell 支持受控的列宽比例（colWidths）、整体页宽（tableWidth）、单元格背景色与水平/垂直对齐；
// 2. 通过自定义 TableView 实时同步 <colgroup> 百分比列宽与宽表最小横向滚动宽；
// 3. 提供行列整选、边界任意位插行列、拖拽列宽提交、均分列宽、适应页宽、样式/内容清除等原子事务命令，供表格控制浮层调用。
// 边界：绝不写入非法属性或内联样式到 Markdown；删除/插入首行后自动保持首行为 tableHeader 以兼容 GFM 表格契约。

export type ForumTableSelectionKind = 'none' | 'cell' | 'cells' | 'row' | 'col' | 'table'

export interface ForumTableSelectionSnapshot {
  readonly inTable: boolean
  readonly tablePos: number
  readonly rowCount: number
  readonly colCount: number
  readonly tableWidth: number | null
  readonly colWidths: number[] | null
  readonly selectionKind: ForumTableSelectionKind
  readonly isTextRangeInCell: boolean
  readonly selectedRows: number[]
  readonly selectedCols: number[]
  readonly activeBg: ForumTableCellBg | null
  readonly activeAlign: ForumTableCellAlign
  readonly activeValign: ForumTableCellValign
}

function getTableColCount(node: ProseMirrorNode): number {
  const firstRow = node.firstChild
  if (!firstRow) return 0
  let count = 0
  for (let i = 0; i < firstRow.childCount; i++) {
    count += Math.max(1, Number(firstRow.child(i).attrs.colspan ?? 1) || 1)
  }
  return count
}

function syncTableViewColumns(node: ProseMirrorNode, colgroup: HTMLElement, table: HTMLTableElement): void {
  const colCount = getTableColCount(node)
  if (!colCount) return

  const rawWidths = node.attrs.colWidths as number[] | null | undefined
  const widths = normalizeForumTableColWidths(rawWidths, colCount)
  const tableWidth = normalizeForumTableWidth(node.attrs.tableWidth)

  if (tableWidth !== undefined) {
    table.setAttribute(FORUM_TABLE_META_ATTRS.tableWidth, String(tableWidth))
    table.style.width = `${tableWidth}%`
  } else {
    table.removeAttribute(FORUM_TABLE_META_ATTRS.tableWidth)
    table.style.width = '100%'
  }

  if (widths && !isEqualForumTableColWidths(widths)) {
    table.setAttribute(FORUM_TABLE_META_ATTRS.colWidths, widths.join(','))
  } else {
    table.removeAttribute(FORUM_TABLE_META_ATTRS.colWidths)
  }

  // 宽表保底最小列宽，超出容器时仅在 tableWrapper 内部横向滚动而不挤爆正文。
  table.style.minWidth = colCount > 7 ? `${colCount * 76}px` : ''

  let nextCol = colgroup.firstChild as HTMLElement | null
  for (let i = 0; i < colCount; i++) {
    const pct = widths ? `${widths[i]}%` : `${(100 / colCount).toFixed(4)}%`
    if (!nextCol) {
      const el = document.createElement('col')
      el.style.width = pct
      colgroup.appendChild(el)
    } else {
      if (nextCol.style.width !== pct) {
        nextCol.style.width = pct
      }
      nextCol = nextCol.nextSibling as HTMLElement | null
    }
  }
  while (nextCol) {
    const after = nextCol.nextSibling as HTMLElement | null
    nextCol.remove()
    nextCol = after
  }
}

class ForumTableView implements NodeView {
  node: ProseMirrorNode
  dom: HTMLElement
  table: HTMLTableElement
  colgroup: HTMLElement
  contentDOM: HTMLElement

  constructor(node: ProseMirrorNode) {
    this.node = node
    this.dom = document.createElement('div')
    this.dom.className = 'tableWrapper'
    this.table = this.dom.appendChild(document.createElement('table'))
    this.table.setAttribute('data-forum-table', '')
    this.colgroup = this.table.appendChild(document.createElement('colgroup'))
    this.contentDOM = this.table.appendChild(document.createElement('tbody'))
    syncTableViewColumns(node, this.colgroup, this.table)
  }

  update(node: ProseMirrorNode): boolean {
    if (node.type !== this.node.type) return false
    this.node = node
    syncTableViewColumns(node, this.colgroup, this.table)
    return true
  }

  ignoreMutation(mutation: MutationRecord | {type: 'selection'; target: Node}): boolean {
    if (mutation.type === 'selection') return false
    return (
      mutation.target === this.table
      || mutation.target === this.colgroup
      || this.colgroup.contains(mutation.target)
    )
  }
}

function parseColWidthsFromElement(element: HTMLElement): number[] | null {
  const attr = element.getAttribute(FORUM_TABLE_META_ATTRS.colWidths)
  if (attr) {
    const parsed = normalizeForumTableColWidths(attr)
    if (parsed && !isEqualForumTableColWidths(parsed)) return parsed
  }
  const cols = Array.from(element.querySelectorAll(':scope > colgroup > col'))
  if (cols.length > 0) {
    const raw = cols.map((col) => {
      const w = (col.getAttribute('width') || '').trim()
      const m = /^(\d+(?:\.\d+)?)%$/.exec(w)
      return m ? Number(m[1]) : NaN
    })
    const parsed = normalizeForumTableColWidths(raw)
    if (parsed && !isEqualForumTableColWidths(parsed)) return parsed
  }
  return null
}

function createCellAttributes() {
  return {
    background: {
      default: null as ForumTableCellBg | null,
      parseHTML: (element: HTMLElement) => normalizeCellBg(element.getAttribute(FORUM_TABLE_CELL_ATTRS.bg)) ?? null,
      renderHTML: (attributes: Record<string, unknown>) => {
        const bg = normalizeCellBg(attributes.background)
        return bg ? {[FORUM_TABLE_CELL_ATTRS.bg]: bg} : {}
      },
    },
    textAlign: {
      default: null as ForumTableCellAlign | null,
      parseHTML: (element: HTMLElement) => {
        const raw = normalizeCellAlign(element.getAttribute(FORUM_TABLE_CELL_ATTRS.align))
        return raw && raw !== 'left' ? raw : null
      },
      renderHTML: (attributes: Record<string, unknown>) => {
        const align = normalizeCellAlign(attributes.textAlign)
        return align && align !== 'left' ? {[FORUM_TABLE_CELL_ATTRS.align]: align} : {}
      },
    },
    verticalAlign: {
      default: null as ForumTableCellValign | null,
      parseHTML: (element: HTMLElement) => {
        const raw = normalizeCellValign(element.getAttribute(FORUM_TABLE_CELL_ATTRS.valign))
        return raw && raw !== 'top' ? raw : null
      },
      renderHTML: (attributes: Record<string, unknown>) => {
        const valign = normalizeCellValign(attributes.verticalAlign)
        return valign && valign !== 'top' ? {[FORUM_TABLE_CELL_ATTRS.valign]: valign} : {}
      },
    },
  }
}

export const ForumTable = Table.extend({
  addAttributes() {
    return {
      ...this.parent?.(),
      colWidths: {
        default: null as number[] | null,
        parseHTML: (element: HTMLElement) => parseColWidthsFromElement(element),
        renderHTML: (attributes: Record<string, unknown>) => {
          const parsed = normalizeForumTableColWidths(attributes.colWidths)
          if (!parsed || isEqualForumTableColWidths(parsed)) return {}
          return {[FORUM_TABLE_META_ATTRS.colWidths]: parsed.join(',')}
        },
      },
      tableWidth: {
        default: null as number | null,
        parseHTML: (element: HTMLElement) => normalizeForumTableWidth(element.getAttribute(FORUM_TABLE_META_ATTRS.tableWidth)) ?? null,
        renderHTML: (attributes: Record<string, unknown>) => {
          const tw = normalizeForumTableWidth(attributes.tableWidth)
          return tw !== undefined ? {[FORUM_TABLE_META_ATTRS.tableWidth]: String(tw)} : {}
        },
      },
    }
  },

  addNodeView() {
    return ({node}) => new ForumTableView(node)
  },
})

export const ForumTableHeader = TableHeader.extend({
  addAttributes() {
    return {
      ...this.parent?.(),
      ...createCellAttributes(),
    }
  },
})

export const ForumTableCell = TableCell.extend({
  addAttributes() {
    return {
      ...this.parent?.(),
      ...createCellAttributes(),
    }
  },
})

// 两种编辑器共用表格结构与增强单元格属性，宽表只在表格容器内横向滚动。
export const forumTableExtensions = [
  ForumTable.configure({resizable: false, renderWrapper: true, cellMinWidth: 64}),
  TableRow,
  ForumTableHeader,
  ForumTableCell,
]

// 将纯文本中的 Markdown 表格交给原有粘贴管线，沿用选区和过滤规则。
export function pasteForumMarkdownTable(view: EditorView, event: ClipboardEvent, allowTextStyle = false): boolean {
  if (view.state.selection.$from.parent.type.spec.code) return false
  const text = event.clipboardData?.getData('text/plain') ?? ''
  if (!hasMarkdownTable(text)) return false
  return view.pasteHTML(markdownToTiptapHtml(text, undefined, allowTextStyle))
}

// =============== 表格定位、选区读取与原子编辑命令 ===============

// 说明：由 DOM `<table>` 元素反查对应的 ProseMirror 文档位置与节点。
export function findTablePosByDom(editor: Editor, tableEl: HTMLTableElement | null): {pos: number; node: ProseMirrorNode} | null {
  if (!tableEl || editor.isDestroyed) return null
  try {
    const rawPos = editor.view.posAtDOM(tableEl, 0)
    const $pos = editor.state.doc.resolve(Math.max(0, Math.min(rawPos, editor.state.doc.content.size)))
    for (let depth = $pos.depth; depth >= 0; depth--) {
      const node = $pos.node(depth)
      if (node.type.name === 'table') {
        return {pos: $pos.before(depth), node}
      }
    }
    const after = editor.state.doc.nodeAt(rawPos)
    if (after?.type.name === 'table') {
      return {pos: rawPos, node: after}
    }
    if (rawPos > 0) {
      const prev = editor.state.doc.nodeAt(rawPos - 1)
      if (prev?.type.name === 'table') {
        return {pos: rawPos - 1, node: prev}
      }
    }
  } catch {
    return null
  }
  return null
}

// 说明：查找当前光标/选区所在的表格及其对应 DOM 元素。
export function findActiveTableDom(editor: Editor): {pos: number; node: ProseMirrorNode; dom: HTMLTableElement} | null {
  if (editor.isDestroyed) return null
  const {$from} = editor.state.selection
  for (let depth = $from.depth; depth >= 0; depth--) {
    const node = $from.node(depth)
    if (node.type.name === 'table') {
      const pos = $from.before(depth)
      const nodeDom = editor.view.nodeDOM(pos)
      if (nodeDom instanceof HTMLElement) {
        const tableEl = nodeDom.tagName === 'TABLE'
          ? (nodeDom as HTMLTableElement)
          : nodeDom.querySelector<HTMLTableElement>('table')
        if (tableEl) return {pos, node, dom: tableEl}
      }
    }
  }
  return null
}

function getSelectedCellPositionsInTable(editor: Editor, tablePos: number, tableNode: ProseMirrorNode): number[] {
  const tableStart = tablePos + 1
  const tableEnd = tablePos + tableNode.nodeSize
  const {selection} = editor.state

  if (selection instanceof CellSelection) {
    const positions: number[] = []
    selection.forEachCell((_cell, pos) => {
      if (pos >= tableStart && pos < tableEnd) {
        positions.push(pos)
      }
    })
    return positions
  }

  const $cell = cellAround(selection.$from)
  if ($cell && $cell.pos >= tableStart && $cell.pos < tableEnd) {
    return [$cell.pos]
  }
  return []
}

// 说明：汇总指定表格的几何规模、行列选区类型以及选中单元格的公共样式，供表格控制条与悬浮工具栏渲染激活态。
export function readForumTableSelection(editor: Editor, tablePos: number): ForumTableSelectionSnapshot | null {
  if (editor.isDestroyed) return null
  const tableNode = editor.state.doc.nodeAt(tablePos)
  if (!tableNode || tableNode.type.name !== 'table') return null

  const map = TableMap.get(tableNode)
  const rowCount = map.height
  const colCount = map.width
  const tableStart = tablePos + 1
  const tableEnd = tablePos + tableNode.nodeSize
  const {selection} = editor.state

  const rawColWidths = normalizeForumTableColWidths(tableNode.attrs.colWidths, colCount) ?? null
  const tableWidth = normalizeForumTableWidth(tableNode.attrs.tableWidth) ?? null

  const emptySnapshot: ForumTableSelectionSnapshot = {
    inTable: false,
    tablePos,
    rowCount,
    colCount,
    tableWidth,
    colWidths: rawColWidths && !isEqualForumTableColWidths(rawColWidths) ? rawColWidths : null,
    selectionKind: 'none',
    isTextRangeInCell: false,
    selectedRows: [],
    selectedCols: [],
    activeBg: null,
    activeAlign: 'left',
    activeValign: 'top',
  }

  const anchorInside = selection.from >= tableStart && selection.to <= tableEnd
  if (!anchorInside) return emptySnapshot

  const cellPositions = getSelectedCellPositionsInTable(editor, tablePos, tableNode)
  if (!cellPositions.length) return emptySnapshot

  const rowSet = new Set<number>()
  const colSet = new Set<number>()
  for (const cellPos of cellPositions) {
    try {
      const rect = map.findCell(cellPos - tableStart)
      for (let r = rect.top; r < rect.bottom; r++) rowSet.add(r)
      for (let c = rect.left; c < rect.right; c++) colSet.add(c)
    } catch {
      // 跳过异常单元格偏移
    }
  }
  const selectedRows = Array.from(rowSet).sort((a, b) => a - b)
  const selectedCols = Array.from(colSet).sort((a, b) => a - b)

  let selectionKind: ForumTableSelectionKind = 'cell'
  let isTextRangeInCell = false

  if (selection instanceof CellSelection) {
    const allRows = selectedRows.length === rowCount
    const allCols = selectedCols.length === colCount
    if (allRows && allCols) {
      selectionKind = 'table'
    } else if (allCols) {
      selectionKind = 'row'
    } else if (allRows) {
      selectionKind = 'col'
    } else {
      selectionKind = 'cells'
    }
  } else {
    selectionKind = 'cell'
    isTextRangeInCell = !selection.empty
  }

  const firstCell = editor.state.doc.nodeAt(cellPositions[0])
  const activeBg = normalizeCellBg(firstCell?.attrs?.background) ?? null
  const activeAlign = normalizeCellAlign(firstCell?.attrs?.textAlign) ?? 'left'
  const activeValign = normalizeCellValign(firstCell?.attrs?.verticalAlign) ?? 'top'

  return {
    inTable: true,
    tablePos,
    rowCount,
    colCount,
    tableWidth,
    colWidths: rawColWidths && !isEqualForumTableColWidths(rawColWidths) ? rawColWidths : null,
    selectionKind,
    isTextRangeInCell,
    selectedRows,
    selectedCols,
    activeBg,
    activeAlign,
    activeValign,
  }
}

// 说明：整选指定行，匹配金山文档点击行控制条的交互体验。
export function selectForumTableRow(editor: Editor, tablePos: number, rowIndex: number): boolean {
  const tableNode = editor.state.doc.nodeAt(tablePos)
  if (!tableNode || tableNode.type.name !== 'table') return false
  const map = TableMap.get(tableNode)
  if (rowIndex < 0 || rowIndex >= map.height) return false
  const tableStart = tablePos + 1
  const firstPos = tableStart + map.map[rowIndex * map.width]
  const lastPos = tableStart + map.map[rowIndex * map.width + map.width - 1]
  const tr = editor.state.tr.setSelection(
    CellSelection.rowSelection(editor.state.doc.resolve(firstPos), editor.state.doc.resolve(lastPos)),
  )
  editor.view.dispatch(tr)
  editor.view.focus()
  return true
}

// 说明：整选指定列，匹配金山文档点击列控制条的交互体验。
export function selectForumTableColumn(editor: Editor, tablePos: number, colIndex: number): boolean {
  const tableNode = editor.state.doc.nodeAt(tablePos)
  if (!tableNode || tableNode.type.name !== 'table') return false
  const map = TableMap.get(tableNode)
  if (colIndex < 0 || colIndex >= map.width) return false
  const tableStart = tablePos + 1
  const firstPos = tableStart + map.map[colIndex]
  const lastPos = tableStart + map.map[(map.height - 1) * map.width + colIndex]
  const tr = editor.state.tr.setSelection(
    CellSelection.colSelection(editor.state.doc.resolve(firstPos), editor.state.doc.resolve(lastPos)),
  )
  editor.view.dispatch(tr)
  editor.view.focus()
  return true
}

// 说明：点击表格左上角全选整张表格。
export function selectForumTableAll(editor: Editor, tablePos: number): boolean {
  const tableNode = editor.state.doc.nodeAt(tablePos)
  if (!tableNode || tableNode.type.name !== 'table') return false
  const map = TableMap.get(tableNode)
  if (!map.width || !map.height) return false
  const tableStart = tablePos + 1
  const firstPos = tableStart + map.map[0]
  const lastPos = tableStart + map.map[map.map.length - 1]
  const tr = editor.state.tr.setSelection(
    CellSelection.create(editor.state.doc, firstPos, lastPos),
  )
  editor.view.dispatch(tr)
  editor.view.focus()
  return true
}

// 说明：保持首行为 tableHeader、其余行为 tableCell，确保与 GFM 表格表头语义一致。
function normalizeHeaderRowTypes(editor: Editor, tablePos: number): void {
  const tableNode = editor.state.doc.nodeAt(tablePos)
  if (!tableNode || tableNode.type.name !== 'table') return
  const headerType = editor.state.schema.nodes.tableHeader
  const cellType = editor.state.schema.nodes.tableCell
  if (!headerType || !cellType) return

  const tr = editor.state.tr
  let changed = false
  let rowOffset = tablePos + 1
  for (let r = 0; r < tableNode.childCount; r++) {
    const row = tableNode.child(r)
    const expectedType = r === 0 ? headerType : cellType
    let cellOffset = rowOffset + 1
    for (let c = 0; c < row.childCount; c++) {
      const cell = row.child(c)
      if (cell.type !== expectedType) {
        tr.setNodeMarkup(cellOffset, expectedType, cell.attrs)
        changed = true
      }
      cellOffset += cell.nodeSize
    }
    rowOffset += row.nodeSize
  }
  if (changed) {
    editor.view.dispatch(tr)
  }
}

// 说明：在指定行边界（0..rowCount）插入新行，并将光标落入新行首格。
export function insertForumTableRowAt(editor: Editor, tablePos: number, boundaryIndex: number): boolean {
  const tableNode = editor.state.doc.nodeAt(tablePos)
  if (!tableNode || tableNode.type.name !== 'table') return false
  const map = TableMap.get(tableNode)
  const clampedRow = Math.max(0, Math.min(boundaryIndex, map.height))
  const rect = {
    map,
    tableStart: tablePos + 1,
    table: tableNode,
    top: 0,
    left: 0,
    bottom: map.height,
    right: map.width,
  }
  const tr = addRow(editor.state.tr, rect, clampedRow)
  editor.view.dispatch(tr)
  normalizeHeaderRowTypes(editor, tablePos)

  // 光标平滑落入新插入行的首格。
  const nextTable = editor.state.doc.nodeAt(tablePos)
  if (nextTable && nextTable.type.name === 'table') {
    const nextMap = TableMap.get(nextTable)
    const targetRow = Math.min(clampedRow, nextMap.height - 1)
    const cellPos = tablePos + 1 + nextMap.map[targetRow * nextMap.width]
    const nextTr = editor.state.tr.setSelection(TextSelection.near(editor.state.doc.resolve(cellPos + 1)))
    editor.view.dispatch(nextTr)
  }
  editor.view.focus()
  return true
}

// 说明：在指定列边界（0..colCount）插入新列，若存在自定义列宽则按比例平滑重新分配。
export function insertForumTableColumnAt(editor: Editor, tablePos: number, boundaryIndex: number): boolean {
  const tableNode = editor.state.doc.nodeAt(tablePos)
  if (!tableNode || tableNode.type.name !== 'table') return false
  const map = TableMap.get(tableNode)
  if (map.width >= 20) return false
  const clampedCol = Math.max(0, Math.min(boundaryIndex, map.width))
  const oldWidths = normalizeForumTableColWidths(tableNode.attrs.colWidths, map.width)

  const rect = {
    map,
    tableStart: tablePos + 1,
    table: tableNode,
    top: 0,
    left: 0,
    bottom: map.height,
    right: map.width,
  }
  const tr = addColumn(editor.state.tr, rect, clampedCol)
  if (oldWidths && !isEqualForumTableColWidths(oldWidths)) {
    const newColWeight = Math.round(100 / (map.width + 1))
    const nextRaw = [...oldWidths]
    nextRaw.splice(clampedCol, 0, newColWeight)
    const normalized = normalizeForumTableColWidths(nextRaw, map.width + 1) ?? null
    const updatedTable = tr.doc.nodeAt(tablePos)
    if (updatedTable) {
      tr.setNodeMarkup(tablePos, undefined, {...updatedTable.attrs, colWidths: normalized})
    }
  }
  editor.view.dispatch(tr)
  normalizeHeaderRowTypes(editor, tablePos)

  const nextTable = editor.state.doc.nodeAt(tablePos)
  if (nextTable && nextTable.type.name === 'table') {
    const nextMap = TableMap.get(nextTable)
    const targetCol = Math.min(clampedCol, nextMap.width - 1)
    const cellPos = tablePos + 1 + nextMap.map[targetCol]
    const nextTr = editor.state.tr.setSelection(TextSelection.near(editor.state.doc.resolve(cellPos + 1)))
    editor.view.dispatch(nextTr)
  }
  editor.view.focus()
  return true
}

// 说明：批量设置当前选区（单格 / 整行 / 整列 / 多格 / 整表）的受控单元格样式属性。
export function setForumTableCellsAttr(
  editor: Editor,
  tablePos: number,
  attr: 'background' | 'textAlign' | 'verticalAlign',
  value: string | null,
): boolean {
  const tableNode = editor.state.doc.nodeAt(tablePos)
  if (!tableNode || tableNode.type.name !== 'table') return false
  const positions = getSelectedCellPositionsInTable(editor, tablePos, tableNode)
  if (!positions.length) return false

  const tr = editor.state.tr
  for (const pos of positions) {
    const cell = tr.doc.nodeAt(pos)
    if (!cell) continue
    tr.setNodeMarkup(pos, undefined, {...cell.attrs, [attr]: value})
  }
  editor.view.dispatch(tr)
  editor.view.focus()
  return true
}

// 说明：清除当前选中单元格的背景色、对齐方式及内部行内文字样式/格式标记。
export function clearForumTableCellsStyle(editor: Editor, tablePos: number): boolean {
  const tableNode = editor.state.doc.nodeAt(tablePos)
  if (!tableNode || tableNode.type.name !== 'table') return false
  const positions = getSelectedCellPositionsInTable(editor, tablePos, tableNode)
  if (!positions.length) return false

  const tr = editor.state.tr
  const clearableMarks = ['forumTextStyle', 'bold', 'italic', 'strike', 'code', 'link']
    .map((name) => editor.state.schema.marks[name])
    .filter(Boolean)

  for (const pos of positions) {
    const cell = tr.doc.nodeAt(pos)
    if (!cell) continue
    tr.setNodeMarkup(pos, undefined, {
      ...cell.attrs,
      background: null,
      textAlign: null,
      verticalAlign: null,
    })
    for (const markType of clearableMarks) {
      tr.removeMark(pos + 1, pos + cell.nodeSize - 1, markType)
    }
  }
  editor.view.dispatch(tr)
  editor.view.focus()
  return true
}

// 说明：清空当前选中单元格的文字内容，保留表格结构与单元格样式。
export function clearForumTableCellsContent(editor: Editor, tablePos: number): boolean {
  const tableNode = editor.state.doc.nodeAt(tablePos)
  if (!tableNode || tableNode.type.name !== 'table') return false
  const paragraphType = editor.state.schema.nodes.paragraph
  if (!paragraphType) return false
  const positions = getSelectedCellPositionsInTable(editor, tablePos, tableNode)
  if (!positions.length) return false

  const tr = editor.state.tr
  // 从后向前替换，避免前序单元格尺寸变化影响后续位置偏移。
  for (let i = positions.length - 1; i >= 0; i--) {
    const pos = positions[i]
    const cell = tr.doc.nodeAt(pos)
    if (!cell) continue
    tr.replaceWith(pos + 1, pos + cell.nodeSize - 1, paragraphType.create())
  }
  editor.view.dispatch(tr)
  editor.view.focus()
  return true
}

// 说明：更新表格列宽比例数组；传入 null 表示恢复 `1:1` 平均分布各列。
export function setForumTableColWidths(editor: Editor, tablePos: number, widths: number[] | null): boolean {
  const tableNode = editor.state.doc.nodeAt(tablePos)
  if (!tableNode || tableNode.type.name !== 'table') return false
  const colCount = getTableColCount(tableNode)
  const normalized = widths ? normalizeForumTableColWidths(widths, colCount) ?? null : null
  const finalWidths = normalized && !isEqualForumTableColWidths(normalized) ? normalized : null
  const tr = editor.state.tr.setNodeMarkup(tablePos, undefined, {
    ...tableNode.attrs,
    colWidths: finalWidths,
  })
  editor.view.dispatch(tr)
  editor.view.focus()
  return true
}

// 说明：更新表格整体页宽百分比（40..99），传入 null 表示适应页面满宽 100%。
export function setForumTableWidth(editor: Editor, tablePos: number, width: number | null): boolean {
  const tableNode = editor.state.doc.nodeAt(tablePos)
  if (!tableNode || tableNode.type.name !== 'table') return false
  const normalized = width !== null ? normalizeForumTableWidth(width) ?? null : null
  const tr = editor.state.tr.setNodeMarkup(tablePos, undefined, {
    ...tableNode.attrs,
    tableWidth: normalized,
  })
  editor.view.dispatch(tr)
  editor.view.focus()
  return true
}

// 说明：按当前上下文删除选中的行、列或整张表格；删除后自动保持首行表头并重算自定义列宽。
export function deleteForumTableTarget(
  editor: Editor,
  tablePos: number,
  target: 'row' | 'col' | 'table',
): boolean {
  const tableNode = editor.state.doc.nodeAt(tablePos)
  if (!tableNode || tableNode.type.name !== 'table') return false

  if (target === 'table') {
    const tr = editor.state.tr.delete(tablePos, tablePos + tableNode.nodeSize)
    editor.view.dispatch(tr)
    editor.view.focus()
    return true
  }

  const snap = readForumTableSelection(editor, tablePos)
  if (!snap || !snap.inTable) return false

  if (target === 'row') {
    if (snap.selectedRows.length >= snap.rowCount) {
      return deleteForumTableTarget(editor, tablePos, 'table')
    }
    const ok = deleteRow(editor.state, editor.view.dispatch)
    if (ok) normalizeHeaderRowTypes(editor, tablePos)
    editor.view.focus()
    return ok
  }

  if (snap.selectedCols.length >= snap.colCount) {
    return deleteForumTableTarget(editor, tablePos, 'table')
  }
  const oldWidths = snap.colWidths ? [...snap.colWidths] : null
  const removedCols = new Set(snap.selectedCols)
  const ok = deleteColumn(editor.state, editor.view.dispatch)
  if (ok && oldWidths) {
    const remaining = oldWidths.filter((_w, idx) => !removedCols.has(idx))
    setForumTableColWidths(editor, tablePos, remaining.length > 1 ? remaining : null)
  }
  editor.view.focus()
  return ok
}
