<script setup lang="ts">
import {
  Bold,
  Check,
  ChevronDown,
  Code,
  Heading1,
  Heading2,
  Heading3,
  Heading4,
  Italic,
  Link2,
  Pilcrow,
  Quote,
  RemoveFormatting,
  Strikethrough,
  Unlink,
  X,
} from '@lucide/vue'
import {NodeSelection} from '@tiptap/pm/state'
import {CellSelection} from '@tiptap/pm/tables'
import type {Editor} from '@tiptap/vue-3'
import {useMessage} from 'naive-ui'
import {computed, nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import type {ForumTextStyle, ForumTextStyleChange} from '../../utils/forum-text-style'
import ForumFontPicker from './forum-font-picker.vue'
import ForumTextStylePicker from './forum-text-style-picker.vue'
import type {SourceFormatAction, SourceFormatPayload} from './forum-editor-toolbar.vue'
import type {DocEditorMode} from './forum-editor-types'

// =============== 选区悬浮快捷格式工具条 ===============
// 说明：在发帖画布中划词或键盘选中正文文字后，贴近选区上方（顶部空间不足时自动翻转至下方）弹出紧凑悬浮条，
//       提供段落/标题层级切换、加粗、斜体、删除线、行内代码、引用、内联链接设置与清除格式。
// 交互：按钮均采用 mousedown.prevent 保持选区不失焦；拖拽划词期间静默，松手后平稳落位；支持 Esc 关闭与内联链接直编。
// 边界：不拦截代码块内、资源卡片节点（NodeSelection）或禁用/非活跃状态下的选区；所有格式严格对齐论坛 Markdown 管线。

export type BubbleSourceAction = SourceFormatAction | 'clearFormat'

const props = defineProps<{
  readonly editor: Editor | null | undefined
  readonly editorMode: DocEditorMode
  readonly hostEl: HTMLElement | null
  readonly scrollEl: HTMLElement | null
  readonly sourceTextarea: HTMLTextAreaElement | null
  readonly disabled: boolean
  readonly active: boolean
  readonly textStyle: ForumTextStyle
}>()

const emit = defineEmits<{
  (event: 'source-format', action: BubbleSourceAction, payload?: SourceFormatPayload): void
  (event: 'text-style', change: ForumTextStyleChange): void
}>()

const message = useMessage()

// =============== 悬浮条显隐、坐标与子面板状态 ===============
const bubbleRef = ref<HTMLElement | null>(null)
const linkInputRef = ref<HTMLInputElement | null>(null)

const visible = ref(false)
const placement = ref<'top' | 'bottom'>('top')
const posLeft = ref(0)
const posTop = ref(0)
const headingMenuOpen = ref(false)
const headingMenuUp = ref(false)
const linkEditing = ref(false)
const linkUrl = ref('')
const stateTick = ref(0)

let pointerDragging = false
let dismissedSelectionKey = ''
let rafId: number | null = null
let savedWysiwygRange: {from: number; to: number} | null = null
let savedSourceRange: {start: number; end: number} | null = null
let lastSourceAnchor: {x: number; y: number} | null = null
let attachedEditor: Editor | null = null
let attachedEditorDom: HTMLElement | null = null
let attachedScrollEl: HTMLElement | null = null
let attachedTextarea: HTMLTextAreaElement | null = null
let hostResizeObserver: ResizeObserver | null = null

const headingItems = [
  {key: 'paragraph', label: '正文', short: '正文', badge: 'P', icon: Pilcrow},
  {key: 'h1', label: '一级标题', short: 'H1', badge: 'H1', icon: Heading1},
  {key: 'h2', label: '二级标题', short: 'H2', badge: 'H2', icon: Heading2},
  {key: 'h3', label: '三级标题', short: 'H3', badge: 'H3', icon: Heading3},
  {key: 'h4', label: '四级标题', short: 'H4', badge: 'H4', icon: Heading4},
] as const

// =============== 当前选区格式激活态 ===============
const activeHeadingKey = computed(() => {
  void stateTick.value
  if (props.editorMode !== 'wysiwyg' || !props.editor) return 'paragraph'
  if (props.editor.isActive('heading', {level: 1})) return 'h1'
  if (props.editor.isActive('heading', {level: 2})) return 'h2'
  if (props.editor.isActive('heading', {level: 3})) return 'h3'
  if (props.editor.isActive('heading', {level: 4})) return 'h4'
  return 'paragraph'
})

const activeHeadingShort = computed(() => {
  if (props.editorMode === 'source') return '标题'
  const found = headingItems.find((item) => item.key === activeHeadingKey.value)
  return found?.short ?? '正文'
})

const isBoldActive = computed(() => {
  void stateTick.value
  return props.editorMode === 'wysiwyg' && Boolean(props.editor?.isActive('bold'))
})

const isItalicActive = computed(() => {
  void stateTick.value
  return props.editorMode === 'wysiwyg' && Boolean(props.editor?.isActive('italic'))
})

const isStrikeActive = computed(() => {
  void stateTick.value
  return props.editorMode === 'wysiwyg' && Boolean(props.editor?.isActive('strike'))
})

const isCodeActive = computed(() => {
  void stateTick.value
  return props.editorMode === 'wysiwyg' && Boolean(props.editor?.isActive('code'))
})

const isQuoteActive = computed(() => {
  void stateTick.value
  return props.editorMode === 'wysiwyg' && Boolean(props.editor?.isActive('blockquote'))
})

const isLinkActive = computed(() => {
  void stateTick.value
  return props.editorMode === 'wysiwyg' && Boolean(props.editor?.isActive('link'))
})

const hasTextStyle = computed(() => {
  void stateTick.value
  const editor = props.editor
  if (props.editorMode !== 'wysiwyg' || !editor) return false
  const {from, to} = editor.state.selection
  return editor.state.doc.rangeHasMark(from, to, editor.schema.marks.forumTextStyle)
})

const hasAnyFormatting = computed(() => {
  void stateTick.value
  if (props.editorMode === 'source') return true
  return (
    isBoldActive.value
    || isItalicActive.value
    || isStrikeActive.value
    || isCodeActive.value
    || isQuoteActive.value
    || isLinkActive.value
    || hasTextStyle.value
    || activeHeadingKey.value !== 'paragraph'
  )
})

// =============== 选区几何测量与定位 ===============
function hideBubble(resetDismiss = false): void {
  visible.value = false
  headingMenuOpen.value = false
  linkEditing.value = false
  savedWysiwygRange = null
  savedSourceRange = null
  if (resetDismiss) {
    dismissedSelectionKey = ''
  }
}

// 浮层由 Naive UI 挂到文档根部，焦点进入浮层仍属于同一次选区操作。
function isBubbleControl(target: EventTarget | null): boolean {
  return target instanceof Element
    && Boolean(bubbleRef.value?.contains(target) || target.closest('.forum-style-options'))
}

function scheduleUpdate(): void {
  if (rafId !== null) cancelAnimationFrame(rafId)
  rafId = requestAnimationFrame(() => {
    rafId = null
    updateBubblePosition()
  })
}

function isInsideInertHost(): boolean {
  const host = props.hostEl
  if (!host || !host.isConnected) return true
  return Boolean(host.closest('[inert]'))
}

function placeBubbleFromRect(
  anchorTop: number,
  anchorBottom: number,
  topCenterX: number,
  bottomCenterX: number,
): void {
  const host = props.hostEl
  if (!host) {
    hideBubble()
    return
  }
  const hostRect = host.getBoundingClientRect()
  const scrollRect = props.scrollEl?.getBoundingClientRect() ?? hostRect

  // 选区完全滚出可视滚动区域时自动收起，避免悬浮条悬停在顶部工具栏或底栏上。
  if (anchorBottom < scrollRect.top + 4 || anchorTop > scrollRect.bottom - 4) {
    visible.value = false
    headingMenuOpen.value = false
    return
  }

  const measuredWidth = bubbleRef.value?.offsetWidth || (linkEditing.value ? 320 : 326)
  const measuredHeight = bubbleRef.value?.offsetHeight || 38
  const gap = 10
  const edgePad = 12

  const relTop = anchorTop - hostRect.top
  const relBottom = anchorBottom - hostRect.top

  const canPlaceAbove = relTop - measuredHeight - gap >= 8
  const nextPlacement: 'top' | 'bottom' = canPlaceAbove ? 'top' : 'bottom'
  const rawTop = nextPlacement === 'top'
    ? relTop - measuredHeight - gap
    : relBottom + gap
  const maxTop = Math.max(8, hostRect.height - measuredHeight - 8)
  const clampedTop = Math.min(maxTop, Math.max(8, rawTop))

  const centerX = (nextPlacement === 'top' ? topCenterX : bottomCenterX) - hostRect.left
  const boundEl = props.editorMode === 'source' && props.sourceTextarea
    ? props.sourceTextarea
    : (host.querySelector<HTMLElement>('.doc-paper') ?? host)
  const boundRect = boundEl.getBoundingClientRect()
  const paperMinLeft = Math.max(edgePad, boundRect.left - hostRect.left)
  const paperMaxLeft = Math.min(hostRect.width - measuredWidth - edgePad, boundRect.right - hostRect.left - measuredWidth)
  const minLeft = paperMaxLeft >= paperMinLeft ? paperMinLeft : edgePad
  const maxLeft = paperMaxLeft >= paperMinLeft
    ? paperMaxLeft
    : Math.max(edgePad, hostRect.width - measuredWidth - edgePad)
  const clampedLeft = Math.min(maxLeft, Math.max(minLeft, centerX - measuredWidth / 2))

  placement.value = nextPlacement
  posTop.value = Math.round(clampedTop)
  posLeft.value = Math.round(clampedLeft)
  headingMenuUp.value = hostRect.height - (clampedTop + measuredHeight) < 196
  visible.value = true
}

function measureWysiwygSelectionRect(ed: Editor): {
  top: number
  bottom: number
  topCenterX: number
  bottomCenterX: number
} | null {
  const {from, to} = ed.state.selection
  const domSelection = window.getSelection()
  if (domSelection && domSelection.rangeCount > 0 && !domSelection.isCollapsed) {
    const range = domSelection.getRangeAt(0)
    const ancestor = range.commonAncestorContainer
    if (ed.view.dom.contains(ancestor)) {
      const rects = Array.from(range.getClientRects()).filter((rect) => rect.width > 0 || rect.height > 0)
      if (rects.length > 0) {
        let topRect = rects[0]
        let bottomRect = rects[0]
        for (const rect of rects) {
          if (rect.top < topRect.top) topRect = rect
          if (rect.bottom > bottomRect.bottom) bottomRect = rect
        }
        return {
          top: topRect.top,
          bottom: bottomRect.bottom,
          topCenterX: topRect.left + topRect.width / 2,
          bottomCenterX: bottomRect.left + bottomRect.width / 2,
        }
      }
      const box = range.getBoundingClientRect()
      if (box.width > 0 || box.height > 0) {
        return {
          top: box.top,
          bottom: box.bottom,
          topCenterX: box.left + box.width / 2,
          bottomCenterX: box.left + box.width / 2,
        }
      }
    }
  }

  try {
    const start = ed.view.coordsAtPos(from)
    const end = ed.view.coordsAtPos(to)
    const top = Math.min(start.top, end.top)
    const bottom = Math.max(start.bottom, end.bottom)
    const left = Math.min(start.left, end.left)
    const right = Math.max(start.right, end.right)
    return {
      top,
      bottom,
      topCenterX: (left + right) / 2,
      bottomCenterX: (left + right) / 2,
    }
  } catch {
    return null
  }
}

function updateWysiwygBubble(): void {
  const ed = props.editor
  if (!ed || !ed.isEditable || ed.isDestroyed) {
    hideBubble()
    return
  }

  if (linkEditing.value && savedWysiwygRange) {
    try {
      const start = ed.view.coordsAtPos(savedWysiwygRange.from)
      const end = ed.view.coordsAtPos(savedWysiwygRange.to)
      placeBubbleFromRect(
        Math.min(start.top, end.top),
        Math.max(start.bottom, end.bottom),
        (start.left + end.right) / 2,
        (start.left + end.right) / 2,
      )
    } catch {
      hideBubble()
    }
    return
  }

  const {selection} = ed.state
  if (selection.empty || selection instanceof NodeSelection || selection instanceof CellSelection) {
    hideBubble(true)
    return
  }
  if (ed.isActive('codeBlock')) {
    hideBubble(true)
    return
  }

  const selectedText = ed.state.doc.textBetween(selection.from, selection.to, ' ')
  if (!selectedText.trim()) {
    hideBubble(true)
    return
  }

  const activeEl = document.activeElement
  const focusInEditorOrBubble =
    ed.isFocused
    || Boolean(activeEl && ed.view.dom.contains(activeEl))
    || isBubbleControl(activeEl)
  if (!focusInEditorOrBubble) {
    hideBubble()
    return
  }

  const selectionKey = `w:${selection.from}:${selection.to}`
  if (dismissedSelectionKey && dismissedSelectionKey === selectionKey) {
    visible.value = false
    return
  }
  if (dismissedSelectionKey && dismissedSelectionKey !== selectionKey) {
    dismissedSelectionKey = ''
  }

  const rect = measureWysiwygSelectionRect(ed)
  if (!rect) {
    hideBubble()
    return
  }

  const wasHidden = !visible.value
  placeBubbleFromRect(rect.top, rect.bottom, rect.topCenterX, rect.bottomCenterX)
  // 首次显示后基于真实渲染宽度微调一次居中位置，避免初始估算宽度与真实宽度偏差。
  if (wasHidden && visible.value) {
    void nextTick(() => {
      if (visible.value) {
        placeBubbleFromRect(rect.top, rect.bottom, rect.topCenterX, rect.bottomCenterX)
      }
    })
  }
}

function updateSourceBubble(): void {
  const ta = props.sourceTextarea
  if (!ta || !ta.isConnected) {
    hideBubble()
    return
  }
  if (linkEditing.value && savedSourceRange && lastSourceAnchor) {
    placeBubbleFromRect(lastSourceAnchor.y - 12, lastSourceAnchor.y + 12, lastSourceAnchor.x, lastSourceAnchor.x)
    return
  }

  const start = ta.selectionStart ?? 0
  const end = ta.selectionEnd ?? 0
  if (start >= end || !ta.value.slice(start, end).trim()) {
    hideBubble(true)
    return
  }

  const activeEl = document.activeElement
  const focused = activeEl === ta || isBubbleControl(activeEl)
  if (!focused || !lastSourceAnchor) {
    hideBubble()
    return
  }

  const selectionKey = `s:${start}:${end}`
  if (dismissedSelectionKey && dismissedSelectionKey === selectionKey) {
    visible.value = false
    return
  }
  if (dismissedSelectionKey && dismissedSelectionKey !== selectionKey) {
    dismissedSelectionKey = ''
  }

  const taRect = ta.getBoundingClientRect()
  const clampedX = Math.min(taRect.right - 20, Math.max(taRect.left + 20, lastSourceAnchor.x))
  const clampedY = Math.min(taRect.bottom - 10, Math.max(taRect.top + 10, lastSourceAnchor.y))
  const wasHidden = !visible.value
  placeBubbleFromRect(clampedY - 12, clampedY + 12, clampedX, clampedX)
  if (wasHidden && visible.value) {
    void nextTick(() => {
      if (visible.value) {
        placeBubbleFromRect(clampedY - 12, clampedY + 12, clampedX, clampedX)
      }
    })
  }
}

function updateBubblePosition(): void {
  if (props.disabled || !props.active || pointerDragging || isInsideInertHost()) {
    if (props.disabled || !props.active || isInsideInertHost()) {
      hideBubble()
    }
    return
  }
  stateTick.value++
  if (props.editorMode === 'wysiwyg') {
    updateWysiwygBubble()
  } else {
    updateSourceBubble()
  }
}

// =============== 格式动作执行 ===============
function applyHeading(key: 'paragraph' | 'h1' | 'h2' | 'h3' | 'h4'): void {
  if (props.disabled) return
  headingMenuOpen.value = false
  if (props.editorMode === 'source') {
    emit('source-format', key)
    scheduleUpdate()
    return
  }
  const ed = props.editor
  if (!ed) return
  if (key === 'paragraph') {
    ed.chain().focus().setParagraph().run()
  } else {
    const level = Number(key.slice(1)) as 1 | 2 | 3 | 4
    ed.chain().focus().setHeading({level}).run()
  }
  scheduleUpdate()
}

function applyFormat(action: 'bold' | 'italic' | 'strike' | 'code' | 'blockquote'): void {
  if (props.disabled) return
  headingMenuOpen.value = false
  if (props.editorMode === 'source') {
    emit('source-format', action)
    scheduleUpdate()
    return
  }
  const ed = props.editor
  if (!ed) return
  switch (action) {
    case 'bold':
      ed.chain().focus().toggleBold().run()
      break
    case 'italic':
      ed.chain().focus().toggleItalic().run()
      break
    case 'strike':
      ed.chain().focus().toggleStrike().run()
      break
    case 'code':
      ed.chain().focus().toggleCode().run()
      break
    case 'blockquote':
      ed.chain().focus().toggleBlockquote().run()
      break
  }
  scheduleUpdate()
}

function clearSelectionFormatting(): void {
  if (props.disabled) return
  headingMenuOpen.value = false
  if (props.editorMode === 'source') {
    emit('source-format', 'clearFormat')
    scheduleUpdate()
    return
  }
  const ed = props.editor
  if (!ed) return
  const hasInlineMarks = isBoldActive.value || isItalicActive.value || isStrikeActive.value
    || isCodeActive.value || isLinkActive.value || hasTextStyle.value
  if (hasInlineMarks) {
    ed.chain().focus().unsetForumTextStyle().unsetAllMarks().run()
  } else if (isQuoteActive.value || activeHeadingKey.value !== 'paragraph') {
    ed.chain().focus().clearNodes().run()
  } else {
    ed.chain().focus().unsetForumTextStyle().unsetAllMarks().clearNodes().run()
  }
  scheduleUpdate()
}

// =============== 悬浮条内联链接直编 ===============
function openInlineLinkEditor(): void {
  if (props.disabled) return
  headingMenuOpen.value = false
  if (props.editorMode === 'wysiwyg') {
    const ed = props.editor
    if (!ed) return
    savedWysiwygRange = {
      from: ed.state.selection.from,
      to: ed.state.selection.to,
    }
    const {from, to} = savedWysiwygRange
    const selected = ed.state.doc.textBetween(from, to, '\n').trim()
    const selectedUrl = /^https?:\/\/\S+$/i.test(selected) ? selected : ''
    linkUrl.value = String(ed.getAttributes('link').href || selectedUrl)
  } else {
    const ta = props.sourceTextarea
    if (!ta) return
    savedSourceRange = {
      start: ta.selectionStart ?? 0,
      end: ta.selectionEnd ?? 0,
    }
    const selected = ta.value.slice(savedSourceRange.start, savedSourceRange.end)
    const linkMatch = /^\[[^\]]+\]\((https?:\/\/[^)]+)\)$/.exec(selected.trim())
    linkUrl.value = linkMatch ? linkMatch[1] : ''
  }
  linkEditing.value = true
  void nextTick(() => {
    scheduleUpdate()
    linkInputRef.value?.focus()
    linkInputRef.value?.select()
  })
}

function cancelInlineLinkEditor(): void {
  const restoreWysiwyg = savedWysiwygRange
  const restoreSource = savedSourceRange
  linkEditing.value = false
  savedWysiwygRange = null
  savedSourceRange = null
  if (props.editorMode === 'wysiwyg' && props.editor && restoreWysiwyg) {
    props.editor.chain().focus().setTextSelection(restoreWysiwyg).run()
  } else if (props.editorMode === 'source' && props.sourceTextarea && restoreSource) {
    props.sourceTextarea.focus()
    props.sourceTextarea.setSelectionRange(restoreSource.start, restoreSource.end)
  }
  scheduleUpdate()
}

function submitInlineLink(): void {
  const href = linkUrl.value.trim()
  if (props.editorMode === 'wysiwyg') {
    const ed = props.editor
    const range = savedWysiwygRange
    if (!ed || !range) {
      linkEditing.value = false
      return
    }
    if (!href) {
      linkEditing.value = false
      savedWysiwygRange = null
      ed.chain().focus().setTextSelection(range).extendMarkRange('link').unsetLink().run()
      scheduleUpdate()
      return
    }
    if (!/^https?:\/\//i.test(href)) {
      message.warning('仅支持 http:// 或 https:// 链接')
      linkInputRef.value?.focus()
      return
    }
    if (!ed.chain().setTextSelection(range).setLink({href}).run()) {
      message.warning('无法为当前选区设置链接')
      return
    }
    linkEditing.value = false
    savedWysiwygRange = null
    ed.commands.focus()
    scheduleUpdate()
    return
  }

  const range = savedSourceRange
  if (!href) {
    cancelInlineLinkEditor()
    return
  }
  if (!/^https?:\/\//i.test(href)) {
    message.warning('仅支持 http:// 或 https:// 链接')
    linkInputRef.value?.focus()
    return
  }
  linkEditing.value = false
  savedSourceRange = null
  emit('source-format', 'link', {href, range: range ?? undefined})
  scheduleUpdate()
}

function removeCurrentLink(): void {
  const ed = props.editor
  const range = savedWysiwygRange
  linkEditing.value = false
  savedWysiwygRange = null
  if (!ed) return
  if (range) {
    ed.chain().focus().setTextSelection(range).extendMarkRange('link').unsetLink().run()
  } else {
    ed.chain().focus().extendMarkRange('link').unsetLink().run()
  }
  scheduleUpdate()
}

// =============== 事件绑定与清理 ===============
function handleEditorSelectionOrTx(): void {
  stateTick.value++
  if (!pointerDragging) {
    scheduleUpdate()
  }
}

function handleEditorFocus(): void {
  if (!pointerDragging) {
    scheduleUpdate()
  }
}

function handleEditorBlur({event}: {event: FocusEvent}): void {
  if (linkEditing.value) return
  if (isBubbleControl(event.relatedTarget)) return
  // 延迟到下一帧，等待焦点落定后再判断是否真正离开编辑器与悬浮条。
  requestAnimationFrame(() => {
    if (linkEditing.value) return
    const activeEl = document.activeElement
    if (isBubbleControl(activeEl) || (activeEl && attachedEditorDom?.contains(activeEl))) return
    hideBubble()
  })
}

function handleEditorPointerDown(event: PointerEvent): void {
  if (event.button !== 0) return
  pointerDragging = true
  headingMenuOpen.value = false
  if (linkEditing.value) {
    linkEditing.value = false
    savedWysiwygRange = null
  }
  visible.value = false
}

function handleSourcePointerDown(event: PointerEvent): void {
  if (event.button !== 0) return
  pointerDragging = true
  headingMenuOpen.value = false
  if (linkEditing.value) {
    linkEditing.value = false
    savedSourceRange = null
  }
  visible.value = false
}

function handleSourcePointerUp(event: PointerEvent): void {
  lastSourceAnchor = {x: event.clientX, y: event.clientY}
}

function handleSourceKeyOrBlur(event: Event): void {
  if (event.type === 'blur') {
    if (linkEditing.value) return
    const fe = event as FocusEvent
    if (isBubbleControl(fe.relatedTarget)) return
    hideBubble()
    return
  }
  const ta = props.sourceTextarea
  if (!ta || ta.selectionStart === ta.selectionEnd) {
    hideBubble(true)
  }
}

function handleWindowPointerUp(): void {
  if (!pointerDragging) return
  pointerDragging = false
  scheduleUpdate()
}

function handleWindowPointerDown(event: PointerEvent): void {
  if (!visible.value && !headingMenuOpen.value && !linkEditing.value) return
  const target = event.target as Node | null
  if (!target) return
  if (isBubbleControl(event.target)) return
  if (attachedEditorDom?.contains(target)) {
    headingMenuOpen.value = false
    return
  }
  if (attachedTextarea?.contains(target)) {
    headingMenuOpen.value = false
    return
  }
  hideBubble()
}

function handleWindowKeydown(event: KeyboardEvent): void {
  if (event.key !== 'Escape') return
  if (headingMenuOpen.value) {
    event.preventDefault()
    headingMenuOpen.value = false
    return
  }
  if (linkEditing.value) {
    event.preventDefault()
    cancelInlineLinkEditor()
    return
  }
  if (!visible.value) return
  if (props.editorMode === 'wysiwyg' && props.editor) {
    const {from, to} = props.editor.state.selection
    dismissedSelectionKey = `w:${from}:${to}`
  } else if (props.editorMode === 'source' && props.sourceTextarea) {
    dismissedSelectionKey = `s:${props.sourceTextarea.selectionStart}:${props.sourceTextarea.selectionEnd}`
  }
  visible.value = false
}

function handleScrollOrResize(): void {
  if (visible.value || linkEditing.value) {
    scheduleUpdate()
  }
}

function detachEditor(): void {
  if (attachedEditor) {
    attachedEditor.off('selectionUpdate', handleEditorSelectionOrTx)
    attachedEditor.off('transaction', handleEditorSelectionOrTx)
    attachedEditor.off('focus', handleEditorFocus)
    attachedEditor.off('blur', handleEditorBlur)
    attachedEditor = null
  }
  if (attachedEditorDom) {
    attachedEditorDom.removeEventListener('pointerdown', handleEditorPointerDown)
    attachedEditorDom = null
  }
}

function attachEditor(ed: Editor | null | undefined): void {
  detachEditor()
  if (!ed || ed.isDestroyed) return
  attachedEditor = ed
  ed.on('selectionUpdate', handleEditorSelectionOrTx)
  ed.on('transaction', handleEditorSelectionOrTx)
  ed.on('focus', handleEditorFocus)
  ed.on('blur', handleEditorBlur)
  if (ed.view?.dom) {
    attachedEditorDom = ed.view.dom
    attachedEditorDom.addEventListener('pointerdown', handleEditorPointerDown)
  }
}

function detachScroll(): void {
  if (attachedScrollEl) {
    attachedScrollEl.removeEventListener('scroll', handleScrollOrResize)
    attachedScrollEl = null
  }
}

function attachScroll(el: HTMLElement | null): void {
  detachScroll()
  if (!el) return
  attachedScrollEl = el
  el.addEventListener('scroll', handleScrollOrResize, {passive: true})
}

function detachTextarea(): void {
  if (attachedTextarea) {
    attachedTextarea.removeEventListener('pointerdown', handleSourcePointerDown)
    attachedTextarea.removeEventListener('pointerup', handleSourcePointerUp)
    attachedTextarea.removeEventListener('keyup', handleSourceKeyOrBlur)
    attachedTextarea.removeEventListener('blur', handleSourceKeyOrBlur)
    attachedTextarea = null
  }
}

function attachTextarea(el: HTMLTextAreaElement | null): void {
  detachTextarea()
  if (!el) return
  attachedTextarea = el
  el.addEventListener('pointerdown', handleSourcePointerDown)
  el.addEventListener('pointerup', handleSourcePointerUp)
  el.addEventListener('keyup', handleSourceKeyOrBlur)
  el.addEventListener('blur', handleSourceKeyOrBlur)
}

function attachHostObserver(el: HTMLElement | null): void {
  hostResizeObserver?.disconnect()
  hostResizeObserver = null
  if (!el || typeof ResizeObserver === 'undefined') return
  hostResizeObserver = new ResizeObserver(() => {
    if (visible.value || linkEditing.value) {
      scheduleUpdate()
    }
  })
  hostResizeObserver.observe(el)
}

watch(() => props.editor, (ed) => attachEditor(ed), {immediate: true})
watch(() => props.hostEl, (el) => attachHostObserver(el), {immediate: true})
watch(() => props.scrollEl, (el) => attachScroll(el), {immediate: true})
watch(() => props.sourceTextarea, (el) => attachTextarea(el), {immediate: true})
watch(
  () => [props.editorMode, props.disabled, props.active] as const,
  ([mode]) => {
    hideBubble(true)
    if (mode === 'wysiwyg' && props.editor) {
      void nextTick(() => attachEditor(props.editor))
    }
  },
)

onMounted(() => {
  window.addEventListener('pointerup', handleWindowPointerUp)
  window.addEventListener('pointercancel', handleWindowPointerUp)
  window.addEventListener('pointerdown', handleWindowPointerDown)
  window.addEventListener('keydown', handleWindowKeydown)
  window.addEventListener('resize', handleScrollOrResize)
})

onBeforeUnmount(() => {
  if (rafId !== null) cancelAnimationFrame(rafId)
  hostResizeObserver?.disconnect()
  hostResizeObserver = null
  detachEditor()
  detachScroll()
  detachTextarea()
  window.removeEventListener('pointerup', handleWindowPointerUp)
  window.removeEventListener('pointercancel', handleWindowPointerUp)
  window.removeEventListener('pointerdown', handleWindowPointerDown)
  window.removeEventListener('keydown', handleWindowKeydown)
  window.removeEventListener('resize', handleScrollOrResize)
})
</script>

<template>
  <!-- ~ 选区悬浮快捷格式工具条 -->
  <!-- * 说明：划词选中正文时浮现于选区上方（贴顶时自动下翻），就近完成标题层级、字形样式、引用、链接与清除格式 -->
  <!-- * 交互：所有格式按钮阻止 mousedown 失焦，支持连续多样式叠加；点击链接在条内原地展开紧凑 URL 输入框 -->
  <!-- * 边界：仅在选区包含有效文本且非代码块/非资源卡时出现；支持日夜双主题与减少动态效果偏好 -->
  <Transition name="bubble-pop">
    <div
      v-if="visible"
      ref="bubbleRef"
      class="selection-bubble"
      :class="[`is-${placement}`, {'is-link-mode': linkEditing}]"
      :style="{left: `${posLeft}px`, top: `${posTop}px`}"
      role="toolbar"
      aria-label="选区快捷格式"
    >
      <!-- 内联链接编辑态 -->
      <form v-if="linkEditing" class="bubble-link-form" @submit.prevent="submitInlineLink">
        <Link2 :size="14" class="link-prefix-icon" aria-hidden="true" />
        <input
          ref="linkInputRef"
          v-model="linkUrl"
          type="text"
          class="bubble-link-input type-mono"
          placeholder="https://example.com"
          aria-label="链接地址"
          @keydown.esc.stop.prevent="cancelInlineLinkEditor"
        />
        <button
          type="submit"
          class="bubble-btn is-confirm"
          title="应用链接 (Enter)"
          aria-label="应用链接"
        >
          <Check :size="14" :stroke-width="2.3" />
        </button>
        <button
          v-if="editorMode === 'wysiwyg' && isLinkActive"
          type="button"
          class="bubble-btn is-danger"
          title="移除链接"
          aria-label="移除链接"
          @mousedown.prevent
          @click="removeCurrentLink"
        >
          <Unlink :size="14" :stroke-width="1.95" />
        </button>
        <button
          type="button"
          class="bubble-btn"
          title="取消 (Esc)"
          aria-label="取消设置链接"
          @mousedown.prevent
          @click="cancelInlineLinkEditor"
        >
          <X :size="14" :stroke-width="2" />
        </button>
      </form>

      <!-- 标准快捷格式条 -->
      <div v-else class="bubble-row">
        <!-- 段落与 H1-H4 标题切换 -->
        <div class="bubble-heading-wrap">
          <button
            type="button"
            class="bubble-heading-btn"
            :class="{'is-open': headingMenuOpen, 'is-active': activeHeadingKey !== 'paragraph'}"
            title="切换正文或标题层级"
            aria-label="切换正文或标题层级"
            :aria-expanded="headingMenuOpen"
            @mousedown.prevent
            @click="headingMenuOpen = !headingMenuOpen"
          >
            <span>{{ activeHeadingShort }}</span>
            <ChevronDown :size="12" :stroke-width="2.1" class="heading-chevron" />
          </button>

          <Transition name="submenu-pop">
            <div
              v-if="headingMenuOpen"
              class="bubble-heading-menu"
              :class="{'is-up': headingMenuUp}"
              role="menu"
              aria-label="段落与标题层级"
            >
              <button
                v-for="item in headingItems"
                :key="item.key"
                type="button"
                role="menuitemradio"
                class="heading-option"
                :class="[`is-${item.key}`, {'is-selected': editorMode === 'wysiwyg' && activeHeadingKey === item.key}]"
                :aria-checked="editorMode === 'wysiwyg' && activeHeadingKey === item.key"
                @mousedown.prevent
                @click="applyHeading(item.key)"
              >
                <component :is="item.icon" :size="14" :stroke-width="1.9" class="option-icon" />
                <span class="option-label">{{ item.label }}</span>
                <Check
                  v-if="editorMode === 'wysiwyg' && activeHeadingKey === item.key"
                  :size="13"
                  :stroke-width="2.4"
                  class="option-check"
                />
                <span v-else class="option-badge type-mono">{{ item.badge }}</span>
              </button>
            </div>
          </Transition>
        </div>

        <span class="bubble-sep" aria-hidden="true" />

        <!-- 行内文字样式 -->
        <ForumFontPicker
          :value="textStyle.fontFamily"
          :placement="placement === 'top' ? 'top-start' : 'bottom-start'"
          :disabled="disabled"
          @select="emit('text-style', {fontFamily: $event})"
        />
        <ForumTextStylePicker
          :value="textStyle"
          :placement="placement === 'top' ? 'top-start' : 'bottom-start'"
          :disabled="disabled"
          @select="emit('text-style', $event)"
        />
        <button
          type="button"
          class="bubble-btn"
          :class="{'is-active': isBoldActive}"
          title="加粗 (Ctrl+B)"
          aria-label="加粗"
          :aria-pressed="isBoldActive"
          @mousedown.prevent
          @click="applyFormat('bold')"
        >
          <Bold :size="14" :stroke-width="2.2" />
        </button>
        <button
          type="button"
          class="bubble-btn"
          :class="{'is-active': isItalicActive}"
          title="斜体 (Ctrl+I)"
          aria-label="斜体"
          :aria-pressed="isItalicActive"
          @mousedown.prevent
          @click="applyFormat('italic')"
        >
          <Italic :size="14" :stroke-width="2" />
        </button>
        <button
          type="button"
          class="bubble-btn"
          :class="{'is-active': isStrikeActive}"
          title="删除线"
          aria-label="删除线"
          :aria-pressed="isStrikeActive"
          @mousedown.prevent
          @click="applyFormat('strike')"
        >
          <Strikethrough :size="14" :stroke-width="1.95" />
        </button>
        <button
          type="button"
          class="bubble-btn"
          :class="{'is-active': isCodeActive}"
          title="行内代码"
          aria-label="行内代码"
          :aria-pressed="isCodeActive"
          @mousedown.prevent
          @click="applyFormat('code')"
        >
          <Code :size="14" :stroke-width="1.95" />
        </button>

        <span class="bubble-sep" aria-hidden="true" />

        <!-- 引用、链接与清除格式 -->
        <button
          type="button"
          class="bubble-btn"
          :class="{'is-active': isQuoteActive}"
          title="引用块"
          aria-label="引用块"
          :aria-pressed="isQuoteActive"
          @mousedown.prevent
          @click="applyFormat('blockquote')"
        >
          <Quote :size="14" :stroke-width="1.95" />
        </button>
        <button
          type="button"
          class="bubble-btn"
          :class="{'is-active': isLinkActive}"
          :title="isLinkActive ? '编辑或移除链接' : '设置超链接'"
          aria-label="设置超链接"
          :aria-pressed="isLinkActive"
          @mousedown.prevent
          @click="openInlineLinkEditor"
        >
          <Link2 :size="14" :stroke-width="1.95" />
        </button>
        <button
          type="button"
          class="bubble-btn"
          :disabled="!hasAnyFormatting"
          title="清除所选文字格式"
          aria-label="清除格式"
          @mousedown.prevent
          @click="clearSelectionFormatting"
        >
          <RemoveFormatting :size="14" :stroke-width="1.9" />
        </button>
      </div>
    </div>
  </Transition>
</template>

<style scoped lang="scss">
.selection-bubble {
  position: absolute;
  z-index: 18;
  display: inline-flex;
  align-items: center;
  padding: 4px;
  border-radius: 6px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-primary);
  box-shadow:
    0 8px 24px rgb(0 0 0 / 0.12),
    0 2px 6px rgb(0 0 0 / 0.06);
  user-select: none;
  will-change: transform, opacity;

  &.is-top {
    transform-origin: bottom center;
  }

  &.is-bottom {
    transform-origin: top center;
  }
}

:root[data-theme='dark'] .selection-bubble {
  box-shadow:
    0 12px 28px rgb(0 0 0 / 0.48),
    0 0 0 1px rgb(76 194 255 / 0.12);
}

.bubble-row {
  display: inline-flex;
  align-items: center;
  gap: 2px;
}

.bubble-sep {
  width: 1px;
  height: 16px;
  margin: 0 4px;
  background: var(--ds-border-default);
  flex-shrink: 0;
}

.bubble-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  padding: 0;
  border: 1px solid transparent;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-secondary);
  cursor: pointer;
  flex-shrink: 0;
  transition:
    background-color 120ms ease,
    color 120ms ease,
    border-color 120ms ease,
    transform 120ms cubic-bezier(0.23, 1, 0.32, 1);

  &:hover:not(:disabled) {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &:active:not(:disabled) {
    transform: scale(0.94);
  }

  &.is-active {
    background: var(--ds-active-bg);
    color: var(--ds-brand);
  }

  &.is-confirm {
    color: var(--ds-brand);

    &:hover:not(:disabled) {
      background: var(--ds-active-bg);
      color: var(--ds-brand);
    }
  }

  &.is-danger:hover:not(:disabled) {
    background: var(--ds-error-bg);
    color: var(--ds-error);
  }

  &:disabled {
    opacity: 0.34;
    cursor: not-allowed;
  }
}

// =============== 段落与标题层级下拉 ===============
.bubble-heading-wrap {
  position: relative;
  display: inline-flex;
  align-items: center;
}

.bubble-heading-btn {
  display: inline-flex;
  align-items: center;
  justify-content: space-between;
  gap: 4px;
  height: 28px;
  min-width: 54px;
  padding: 0 7px 0 8px;
  border: 1px solid transparent;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-primary);
  font: inherit;
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
  transition:
    background-color 120ms ease,
    color 120ms ease,
    border-color 120ms ease,
    transform 120ms cubic-bezier(0.23, 1, 0.32, 1);

  &:hover {
    background: var(--ds-hover-bg);
  }

  &:active {
    transform: scale(0.96);
  }

  &.is-active {
    color: var(--ds-brand);
  }

  &.is-open {
    background: var(--ds-active-bg);
    border-color: var(--ds-border-subtle);

    .heading-chevron {
      transform: rotate(180deg);
    }
  }
}

.heading-chevron {
  color: var(--ds-text-muted);
  transition: transform 140ms cubic-bezier(0.23, 1, 0.32, 1);
}

.bubble-heading-menu {
  position: absolute;
  top: calc(100% + 6px);
  left: -4px;
  min-width: 148px;
  padding: 4px;
  border-radius: 6px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel-elevated);
  box-shadow:
    0 10px 26px rgb(0 0 0 / 0.14),
    0 2px 6px rgb(0 0 0 / 0.06);
  display: flex;
  flex-direction: column;
  gap: 2px;
  transform-origin: top left;

  &.is-up {
    top: auto;
    bottom: calc(100% + 6px);
    transform-origin: bottom left;
  }
}

:root[data-theme='dark'] .bubble-heading-menu {
  box-shadow:
    0 12px 30px rgb(0 0 0 / 0.52),
    0 0 0 1px rgb(76 194 255 / 0.12);
}

.heading-option {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  height: 30px;
  padding: 0 8px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-primary);
  font: inherit;
  font-size: 12.5px;
  text-align: left;
  cursor: pointer;
  transition: background-color 110ms ease, color 110ms ease;

  &:hover {
    background: var(--ds-hover-bg);
  }

  &.is-selected {
    background: var(--ds-active-bg);
    color: var(--ds-brand);
    font-weight: 600;
  }

  &.is-h1 .option-label { font-size: 13.5px; font-weight: 700; }
  &.is-h2 .option-label { font-size: 13px; font-weight: 700; }
  &.is-h3 .option-label { font-size: 12.5px; font-weight: 600; }
  &.is-h4 .option-label { font-size: 12px; font-weight: 600; }
}

.option-icon {
  color: var(--ds-text-muted);
  flex-shrink: 0;
}

.heading-option.is-selected .option-icon {
  color: var(--ds-brand);
}

.option-label {
  flex: 1;
  min-width: 0;
  white-space: nowrap;
}

.option-badge {
  font-size: 10.5px;
  color: var(--ds-text-muted);
}

.option-check {
  color: var(--ds-brand);
  flex-shrink: 0;
}

// =============== 内联链接编辑态 ===============
.bubble-link-form {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding-left: 6px;
}

.link-prefix-icon {
  color: var(--ds-text-muted);
  flex-shrink: 0;
}

.bubble-link-input {
  width: 210px;
  height: 26px;
  padding: 0 6px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  background: var(--ds-bg-panel);
  color: var(--ds-text-primary);
  font-size: 12px;
  outline: none;
  transition: border-color 120ms ease;

  &:focus {
    border-color: var(--ds-brand);
  }

  &::placeholder {
    color: var(--ds-text-muted);
  }
}

// =============== 轻快出入场动效 ===============
.bubble-pop-enter-active,
.bubble-pop-leave-active {
  transition:
    opacity 130ms cubic-bezier(0.23, 1, 0.32, 1),
    transform 130ms cubic-bezier(0.23, 1, 0.32, 1);
}

.bubble-pop-enter-from,
.bubble-pop-leave-to {
  opacity: 0;
  transform: translateY(4px) scale(0.96);
}

.selection-bubble.is-bottom.bubble-pop-enter-from,
.selection-bubble.is-bottom.bubble-pop-leave-to {
  transform: translateY(-4px) scale(0.96);
}

.submenu-pop-enter-active,
.submenu-pop-leave-active {
  transition:
    opacity 110ms cubic-bezier(0.23, 1, 0.32, 1),
    transform 110ms cubic-bezier(0.23, 1, 0.32, 1);
}

.submenu-pop-enter-from,
.submenu-pop-leave-to {
  opacity: 0;
  transform: scale(0.96);
}

@media (prefers-reduced-motion: reduce) {
  .bubble-pop-enter-active,
  .bubble-pop-leave-active,
  .submenu-pop-enter-active,
  .submenu-pop-leave-active,
  .bubble-btn,
  .bubble-heading-btn,
  .heading-chevron {
    transition: none;
  }
}
</style>
