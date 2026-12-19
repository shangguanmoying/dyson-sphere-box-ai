import {Node, mergeAttributes} from '@tiptap/core'
import type {Node as ProseMirrorNode} from '@tiptap/pm/model'
import {TextSelection} from '@tiptap/pm/state'
import type {EditorView, NodeView} from '@tiptap/pm/view'
import {
  FORUM_COLUMNS_ATTRS,
  FORUM_COLUMNS_DEFAULT_LEFT,
  FORUM_COLUMNS_MAX_LEFT,
  FORUM_COLUMNS_MIN_LEFT,
  normalizeForumColumnsLeftRatio,
} from '../../utils/forum-columns-style'

// =============== 社区论坛正文双栏排版 TipTap 扩展 ===============
// 职责：
// 1. 定义 forumColumns（双栏容器）与 forumColumn（单栏单元）两个受控 ProseMirror 块节点，Schema 层天然禁止嵌套双栏；
// 2. 通过 ForumColumnsView 提供悬浮快捷栏（50/50、60/40、40/60、互换左右栏、拆回单栏、删除）与中缝拖拽实时调宽手柄；
// 3. 提供 insertForumColumns 命令与空分栏退格删除、Ctrl+Enter 跳出分栏等编辑人体工学快捷键。
// 使用：注册在 forum-post-editor-view.vue 的 TipTap extensions 列表中（...forumColumnsExtensions）。
// 边界：不写入非法内联样式至持久化 Markdown；仅将 25..75 合法左栏占比同步至节点属性。

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    forumColumns: {
      insertForumColumns: (leftRatio?: number) => ReturnType
    }
  }
}

const COLUMN_GAP_PX = 16
const QUICK_RATIOS = [50, 60, 40] as const

function applyColumnGridVars(
  dom: HTMLElement,
  grid: HTMLElement,
  resizer: HTMLElement,
  pill: HTMLElement,
  ratioButtons: HTMLButtonElement[],
  leftRatio: number,
): void {
  const left = normalizeForumColumnsLeftRatio(leftRatio)
  const right = 100 - left
  dom.setAttribute(FORUM_COLUMNS_ATTRS.left, String(left))
  grid.style.setProperty('--forum-col-left', `${left}fr`)
  grid.style.setProperty('--forum-col-right', `${right}fr`)
  // 精准定位双栏中缝几何中心：left% + (0.5 - left%) * gap。
  const gapOffset = (((50 - left) / 100) * COLUMN_GAP_PX).toFixed(2)
  resizer.style.left = `calc(${left}% + ${gapOffset}px)`
  pill.textContent = `${left} / ${right}`
  for (const btn of ratioButtons) {
    const val = Number(btn.dataset.ratio || '50')
    btn.classList.toggle('is-active', val === left)
  }
}

class ForumColumnsView implements NodeView {
  node: ProseMirrorNode
  view: EditorView
  getPos: () => number | undefined
  dom: HTMLElement
  toolbar: HTMLElement
  grid: HTMLElement
  contentDOM: HTMLElement
  resizer: HTMLElement
  pill: HTMLElement
  ratioButtons: HTMLButtonElement[] = []

  private dragPointerId: number | null = null
  private dragGridRect: DOMRect | null = null
  private draftRatio: number

  constructor(node: ProseMirrorNode, view: EditorView, getPos: () => number | undefined) {
    this.node = node
    this.view = view
    this.getPos = getPos
    this.draftRatio = normalizeForumColumnsLeftRatio(node.attrs.leftRatio)

    this.dom = document.createElement('div')
    this.dom.className = 'forum-columns-editor'
    this.dom.setAttribute(FORUM_COLUMNS_ATTRS.container, '')

    // 顶部悬浮轻量操作条（悬停或聚焦栏内时淡入）
    this.toolbar = document.createElement('div')
    this.toolbar.className = 'forum-columns-bar'
    this.toolbar.contentEditable = 'false'
    this.toolbar.setAttribute('aria-label', '双栏排版操作')

    for (const ratio of QUICK_RATIOS) {
      const btn = document.createElement('button')
      btn.type = 'button'
      btn.className = 'col-bar-btn type-mono'
      btn.dataset.ratio = String(ratio)
      btn.textContent = `${ratio}/${100 - ratio}`
      btn.title = `设为 ${ratio}:${100 - ratio} 栏宽`
      btn.addEventListener('mousedown', (e) => e.preventDefault())
      btn.addEventListener('click', (e) => {
        e.preventDefault()
        e.stopPropagation()
        this.commitRatio(ratio)
      })
      this.ratioButtons.push(btn)
      this.toolbar.appendChild(btn)
    }

    const sep = document.createElement('span')
    sep.className = 'col-bar-sep'
    sep.setAttribute('aria-hidden', 'true')
    this.toolbar.appendChild(sep)

    const swapBtn = this.createActionButton('互换', '互换左右两栏内容', () => this.swapColumns())
    const unwrapBtn = this.createActionButton('拆回单栏', '取消分栏并保留两栏全部内容', () => this.unwrapColumns())
    const delBtn = this.createActionButton('删除', '删除此双栏块', () => this.deleteColumns(), true)
    this.toolbar.append(swapBtn, unwrapBtn, delBtn)

    // 双栏内容网格容器（ProseMirror 在此挂载两个 forumColumn 节点）
    this.grid = document.createElement('div')
    this.grid.className = 'forum-columns-grid'
    this.contentDOM = this.grid

    // 中缝拖拽调宽手柄
    this.resizer = document.createElement('div')
    this.resizer.className = 'forum-columns-resizer'
    this.resizer.contentEditable = 'false'
    this.resizer.title = '左右拖动调整栏宽，双击恢复 50/50'
    this.resizer.setAttribute('role', 'separator')
    this.resizer.setAttribute('aria-orientation', 'vertical')
    this.resizer.setAttribute('aria-label', '拖动调整双栏宽度比例')

    const resizerLine = document.createElement('span')
    resizerLine.className = 'forum-columns-resizer-line'
    this.pill = document.createElement('span')
    this.pill.className = 'forum-columns-resizer-pill type-mono'
    this.resizer.append(resizerLine, this.pill)

    this.resizer.addEventListener('pointerdown', this.handleResizerPointerDown)
    this.resizer.addEventListener('pointermove', this.handleResizerPointerMove)
    this.resizer.addEventListener('pointerup', this.handleResizerPointerUp)
    this.resizer.addEventListener('pointercancel', this.handleResizerPointerUp)
    this.resizer.addEventListener('dblclick', this.handleResizerDoubleClick)

    this.dom.append(this.toolbar, this.grid, this.resizer)
    this.syncVisualRatio(this.draftRatio)
  }

  private createActionButton(label: string, title: string, onClick: () => void, danger = false): HTMLButtonElement {
    const btn = document.createElement('button')
    btn.type = 'button'
    btn.className = danger ? 'col-bar-btn is-danger' : 'col-bar-btn'
    btn.textContent = label
    btn.title = title
    btn.addEventListener('mousedown', (e) => e.preventDefault())
    btn.addEventListener('click', (e) => {
      e.preventDefault()
      e.stopPropagation()
      onClick()
    })
    return btn
  }

  private syncVisualRatio(ratio: number): void {
    applyColumnGridVars(this.dom, this.grid, this.resizer, this.pill, this.ratioButtons, ratio)
  }

  private commitRatio(nextLeft: number): void {
    if (!this.view.editable) return
    const pos = this.getPos()
    if (typeof pos !== 'number') return
    const clamped = normalizeForumColumnsLeftRatio(nextLeft)
    this.draftRatio = clamped
    this.syncVisualRatio(clamped)
    if (clamped === normalizeForumColumnsLeftRatio(this.node.attrs.leftRatio)) return
    const tr = this.view.state.tr.setNodeMarkup(pos, undefined, {
      ...this.node.attrs,
      leftRatio: clamped,
    })
    this.view.dispatch(tr)
  }

  private swapColumns(): void {
    if (!this.view.editable) return
    const pos = this.getPos()
    if (typeof pos !== 'number' || this.node.childCount !== 2) return
    const leftCol = this.node.child(0)
    const rightCol = this.node.child(1)
    const nextLeft = 100 - normalizeForumColumnsLeftRatio(this.node.attrs.leftRatio)
    const swapped = this.node.type.create({...this.node.attrs, leftRatio: nextLeft}, [rightCol, leftCol])
    const tr = this.view.state.tr.replaceWith(pos, pos + this.node.nodeSize, swapped)
    this.view.dispatch(tr)
    this.view.focus()
  }

  private unwrapColumns(): void {
    if (!this.view.editable) return
    const pos = this.getPos()
    if (typeof pos !== 'number') return
    const allBlocks: ProseMirrorNode[] = []
    this.node.forEach((col) => {
      col.forEach((child) => {
        allBlocks.push(child)
      })
    })
    const meaningful = allBlocks.filter((block) => !(block.type.name === 'paragraph' && block.content.size === 0))
    const replacement = meaningful.length > 0 ? meaningful : allBlocks.slice(0, 1)
    if (!replacement.length) return
    const tr = this.view.state.tr.replaceWith(pos, pos + this.node.nodeSize, replacement)
    const targetPos = Math.min(pos + 1, tr.doc.content.size)
    tr.setSelection(TextSelection.near(tr.doc.resolve(targetPos)))
    this.view.dispatch(tr)
    this.view.focus()
  }

  private deleteColumns(): void {
    if (!this.view.editable) return
    const pos = this.getPos()
    if (typeof pos !== 'number') return
    const tr = this.view.state.tr.delete(pos, pos + this.node.nodeSize)
    this.view.dispatch(tr)
    this.view.focus()
  }

  private handleResizerPointerDown = (event: PointerEvent): void => {
    if (!this.view.editable || event.button !== 0) return
    event.preventDefault()
    event.stopPropagation()
    const rect = this.grid.getBoundingClientRect()
    if (rect.width <= 0) return
    this.dragPointerId = event.pointerId
    this.dragGridRect = rect
    this.draftRatio = normalizeForumColumnsLeftRatio(this.node.attrs.leftRatio)
    this.dom.classList.add('is-resizing')
    this.resizer.setPointerCapture(event.pointerId)
  }

  private handleResizerPointerMove = (event: PointerEvent): void => {
    if (this.dragPointerId !== event.pointerId || !this.dragGridRect) return
    const rawPct = ((event.clientX - this.dragGridRect.left) / this.dragGridRect.width) * 100
    // 经过 50% 中线时轻度吸附，方便拖回对称均分。
    const snapped = Math.abs(rawPct - FORUM_COLUMNS_DEFAULT_LEFT) <= 1.5
      ? FORUM_COLUMNS_DEFAULT_LEFT
      : Math.round(rawPct)
    const nextLeft = Math.min(FORUM_COLUMNS_MAX_LEFT, Math.max(FORUM_COLUMNS_MIN_LEFT, snapped))
    if (nextLeft !== this.draftRatio) {
      this.draftRatio = nextLeft
      this.syncVisualRatio(nextLeft)
    }
  }

  private handleResizerPointerUp = (event: PointerEvent): void => {
    if (this.dragPointerId !== event.pointerId) return
    this.dragPointerId = null
    this.dragGridRect = null
    this.dom.classList.remove('is-resizing')
    if (this.resizer.hasPointerCapture(event.pointerId)) {
      this.resizer.releasePointerCapture(event.pointerId)
    }
    this.commitRatio(this.draftRatio)
  }

  private handleResizerDoubleClick = (event: MouseEvent): void => {
    if (!this.view.editable) return
    event.preventDefault()
    event.stopPropagation()
    this.commitRatio(FORUM_COLUMNS_DEFAULT_LEFT)
  }

  update(node: ProseMirrorNode): boolean {
    if (node.type !== this.node.type) return false
    this.node = node
    if (this.dragPointerId === null) {
      this.draftRatio = normalizeForumColumnsLeftRatio(node.attrs.leftRatio)
      this.syncVisualRatio(this.draftRatio)
    }
    return true
  }

  stopEvent(event: Event): boolean {
    const target = event.target as globalThis.Node | null
    if (!target) return false
    return this.toolbar.contains(target) || this.resizer.contains(target)
  }

  ignoreMutation(mutation: MutationRecord | {type: 'selection'; target: globalThis.Node}): boolean {
    if (mutation.type === 'selection') return false
    return !this.contentDOM.contains(mutation.target) || mutation.target === this.contentDOM
  }

  destroy(): void {
    this.resizer.removeEventListener('pointerdown', this.handleResizerPointerDown)
    this.resizer.removeEventListener('pointermove', this.handleResizerPointerMove)
    this.resizer.removeEventListener('pointerup', this.handleResizerPointerUp)
    this.resizer.removeEventListener('pointercancel', this.handleResizerPointerUp)
    this.resizer.removeEventListener('dblclick', this.handleResizerDoubleClick)
  }
}

function isEmptyColumn(col: ProseMirrorNode): boolean {
  return (
    col.childCount === 1
    && col.firstChild?.type.name === 'paragraph'
    && col.firstChild.content.size === 0
  )
}

export const ForumColumn = Node.create({
  name: 'forumColumn',
  content: '(paragraph | heading | blockquote | bulletList | orderedList | codeBlock | horizontalRule | table | forumResource)+',
  isolating: true,
  defining: true,

  parseHTML() {
    return [{tag: `div[${FORUM_COLUMNS_ATTRS.column}]`}]
  },

  renderHTML({HTMLAttributes}) {
    return ['div', mergeAttributes({[FORUM_COLUMNS_ATTRS.column]: '', class: 'forum-column-cell'}, HTMLAttributes), 0]
  },
})

export const ForumColumns = Node.create({
  name: 'forumColumns',
  group: 'block',
  content: 'forumColumn{2}',
  isolating: true,
  defining: true,

  addAttributes() {
    return {
      leftRatio: {
        default: FORUM_COLUMNS_DEFAULT_LEFT,
        parseHTML: (element) => normalizeForumColumnsLeftRatio(element.getAttribute(FORUM_COLUMNS_ATTRS.left)),
        renderHTML: (attributes) => {
          const left = normalizeForumColumnsLeftRatio(attributes.leftRatio)
          return left !== FORUM_COLUMNS_DEFAULT_LEFT ? {[FORUM_COLUMNS_ATTRS.left]: String(left)} : {}
        },
      },
    }
  },

  parseHTML() {
    return [{tag: `div[${FORUM_COLUMNS_ATTRS.container}]`}]
  },

  renderHTML({HTMLAttributes}) {
    return ['div', mergeAttributes({[FORUM_COLUMNS_ATTRS.container]: ''}, HTMLAttributes), 0]
  },

  addNodeView() {
    return ({node, view, getPos}) => new ForumColumnsView(node, view, getPos)
  },

  addCommands() {
    return {
      insertForumColumns:
        (leftRatio = FORUM_COLUMNS_DEFAULT_LEFT) =>
        ({state, dispatch}) => {
          const {$from} = state.selection
          // 禁止在已有双栏块内部再次嵌套插入。
          for (let d = $from.depth; d >= 1; d--) {
            if ($from.node(d).type.name === this.name) {
              return false
            }
          }

          const columnsType = state.schema.nodes.forumColumns
          const columnType = state.schema.nodes.forumColumn
          const paragraphType = state.schema.nodes.paragraph
          if (!columnsType || !columnType || !paragraphType) return false

          const created = columnsType.create(
            {leftRatio: normalizeForumColumnsLeftRatio(leftRatio)},
            [
              columnType.create(null, [paragraphType.create()]),
              columnType.create(null, [paragraphType.create()]),
            ],
          )

          let insertPos: number | null = null
          let replaceEmptyBlock: {from: number; to: number} | null = null

          // 若光标在表格内部，自动插到表格之后。
          for (let d = $from.depth; d >= 1; d--) {
            if ($from.node(d).type.name === 'table') {
              insertPos = $from.after(d)
              break
            }
          }

          if (insertPos === null) {
            // 位于顶层空段落时直接原位替换，避免多出空行。
            if ($from.depth === 1 && $from.parent.type.name === 'paragraph' && $from.parent.content.size === 0) {
              replaceEmptyBlock = {from: $from.before(1), to: $from.after(1)}
            } else {
              insertPos = $from.depth >= 1 ? $from.after(1) : state.selection.to
            }
          }

          if (!dispatch) return true

          const tr = state.tr
          let nodeStart = 0
          if (replaceEmptyBlock) {
            nodeStart = replaceEmptyBlock.from
            tr.replaceWith(replaceEmptyBlock.from, replaceEmptyBlock.to, [created, paragraphType.create()])
          } else {
            nodeStart = insertPos!
            tr.insert(nodeStart, [created, paragraphType.create()])
          }

          // 将光标精准落入左栏首段，立即可开始输入。
          const leftParagraphPos = Math.min(nodeStart + 3, tr.doc.content.size)
          tr.setSelection(TextSelection.near(tr.doc.resolve(leftParagraphPos)))
          dispatch(tr.scrollIntoView())
          return true
        },
    }
  },

  addKeyboardShortcuts() {
    return {
      // 双栏两列均为空时按退格，直接退出并替换为普通空段，避免被困在空分栏中。
      Backspace: () => {
        const {state, view} = this.editor
        const {$from, empty} = state.selection
        if (!empty || $from.parentOffset !== 0) return false
        for (let d = $from.depth; d >= 1; d--) {
          const ancestor = $from.node(d)
          if (ancestor.type.name === this.name) {
            if (ancestor.childCount === 2 && isEmptyColumn(ancestor.child(0)) && isEmptyColumn(ancestor.child(1))) {
              const from = $from.before(d)
              const to = $from.after(d)
              const paragraphType = state.schema.nodes.paragraph
              if (!paragraphType) return false
              const tr = state.tr.replaceWith(from, to, paragraphType.create())
              tr.setSelection(TextSelection.near(tr.doc.resolve(Math.min(from + 1, tr.doc.content.size))))
              view.dispatch(tr.scrollIntoView())
              return true
            }
            return false
          }
        }
        return false
      },
      // 在双栏内按 Ctrl/Cmd + Enter 快捷跳出到分栏下方继续写单栏正文。
      'Mod-Enter': () => {
        const {state, view} = this.editor
        const {$from} = state.selection
        for (let d = $from.depth; d >= 1; d--) {
          if ($from.node(d).type.name === this.name) {
            const afterPos = $from.after(d)
            const paragraphType = state.schema.nodes.paragraph
            if (!paragraphType) return false
            const tr = state.tr
            const nextNode = tr.doc.nodeAt(afterPos)
            if (!nextNode || nextNode.type.name !== 'paragraph') {
              tr.insert(afterPos, paragraphType.create())
            }
            tr.setSelection(TextSelection.near(tr.doc.resolve(Math.min(afterPos + 1, tr.doc.content.size))))
            view.dispatch(tr.scrollIntoView())
            return true
          }
        }
        return false
      },
    }
  },
})

export const forumColumnsExtensions = [ForumColumn, ForumColumns]
