import {Node, mergeAttributes} from '@tiptap/core'
import {Plugin, PluginKey, TextSelection} from '@tiptap/pm/state'
import type {EditorState} from '@tiptap/pm/state'
import type {EditorView} from '@tiptap/pm/view'

// =============== TipTap 论坛 @ 提及自定义行内节点与内联触发插件 ===============
// 说明：
// 1. 将 [[mention:<userId>|<nickNameSnapshot>]] 映射为 TipTap 行内原子节点，编辑态展示为不可拆分的 @昵称 胶囊；
// 2. 内置 ProseMirror 触发检测插件，实时识别正常文本中的 @ 关键词并向外部内联检索器同步光标坐标与键盘导航；
// 3. 支持为点击楼层「回复」自动插入的初始胶囊绑定内存态 replyToReplyId，删除胶囊时外部可自动解除隐式回复关系。
// 边界：不参与代码块/行内代码解析；IME 组词期间不拦截回车或方向键；replyToReplyId 仅驻留内存，不写入 Markdown。

export interface ForumMentionSuggestState {
  active: boolean
  query: string
  from: number
  to: number
  coords: {left: number; top: number; bottom: number}
}

export interface ForumMentionInsertAttrs {
  userId: number
  label: string
  replyToReplyId?: number
}

export interface ForumMentionNodeOptions {
  onSuggestChange?: (state: ForumMentionSuggestState) => void
  onSuggestKeyDown?: (event: KeyboardEvent) => boolean
}

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    forumMention: {
      insertForumMention: (attrs: ForumMentionInsertAttrs, range?: {from: number; to: number}) => ReturnType
      setLeadingReplyMention: (attrs: {userId: number; label: string; replyToReplyId: number}) => ReturnType
      triggerForumMention: () => ReturnType
    }
  }
}

const MAX_MENTION_QUERY_RUNES = 60
const EMAIL_PREFIX_CHAR = /[A-Za-z0-9._+-]/
const MENTION_SUGGEST_KEY = new PluginKey<{dismissedFrom: number | null}>('forumMentionSuggest')

const EMPTY_SUGGEST_STATE: ForumMentionSuggestState = {
  active: false,
  query: '',
  from: 0,
  to: 0,
  coords: {left: 0, top: 0, bottom: 0},
}

// 说明：检测当前折叠光标前是否存在合法的 @ 触发区间（排除代码块、行内代码与邮箱前缀字符）。
function findMentionTrigger(state: EditorState): {from: number; to: number; query: string} | null {
  const {selection} = state
  if (!selection.empty) return null

  const {$from} = selection
  if ($from.parent.type.spec.code) return null
  if ($from.marks().some((mark) => mark.type.name === 'code')) return null
  if (state.storedMarks?.some((mark) => mark.type.name === 'code')) return null

  const textBefore = $from.parent.textBetween(0, $from.parentOffset, '\uFFFC', '\uFFFC')
  if (!textBefore) return null

  const atIndex = textBefore.lastIndexOf('@')
  if (atIndex < 0) return null

  const query = textBefore.slice(atIndex + 1)
  // 若中间存在空白、对象占位符或超出长度上限，则不再视为待补全的 @ 检索。
  if (/[\s\uFFFC]/.test(query) || Array.from(query).length > MAX_MENTION_QUERY_RUNES) {
    return null
  }

  // 避免在邮箱或英文标识符中间（如 foo@bar）误弹出检索器；中文后直接输入 @ 正常触发。
  if (atIndex > 0) {
    const prevChar = textBefore[atIndex - 1]
    if (EMAIL_PREFIX_CHAR.test(prevChar)) return null
  }

  const from = $from.pos - (textBefore.length - atIndex)
  const to = $from.pos
  return {from, to, query}
}

// 说明：安全读取光标视口坐标，避免隐藏或卸载瞬间的测量异常。
function readCoords(view: EditorView, pos: number): {left: number; top: number; bottom: number} {
  try {
    const rect = view.coordsAtPos(pos)
    return {left: rect.left, top: rect.top, bottom: rect.bottom}
  } catch {
    return {left: 0, top: 0, bottom: 0}
  }
}

// 说明：检查文档中是否仍存在由点击楼层「回复」自动填入的隐式回复 @ 胶囊，返回其绑定的 replyToReplyId。
export function findImplicitReplyMentionId(doc: {
  descendants: (callback: (node: {type: {name: string}; attrs: Record<string, unknown>}) => boolean | void) => void
}): number {
  let found = 0
  doc.descendants((node) => {
    if (found > 0) return false
    if (node.type.name === 'forumMention') {
      const replyId = Number(node.attrs?.replyToReplyId ?? 0)
      if (Number.isSafeInteger(replyId) && replyId > 0) {
        found = replyId
        return false
      }
    }
    return true
  })
  return found
}

export const ForumMentionNode = Node.create<ForumMentionNodeOptions>({
  name: 'forumMention',
  group: 'inline',
  inline: true,
  atom: true,
  marks: '',
  selectable: true,

  addOptions() {
    return {
      onSuggestChange: undefined,
      onSuggestKeyDown: undefined,
    }
  },

  addAttributes() {
    return {
      userId: {
        default: 0,
        parseHTML: (element) => {
          const raw = Number(element.getAttribute('data-user-id') || '0')
          return Number.isSafeInteger(raw) && raw > 0 ? raw : 0
        },
        renderHTML: (attributes) => ({'data-user-id': String(attributes.userId || 0)}),
      },
      label: {
        default: '',
        parseHTML: (element) => {
          const attr = element.getAttribute('data-label')
          if (attr !== null) return attr
          return (element.textContent || '').replace(/^@/, '').trim()
        },
        renderHTML: (attributes) => ({'data-label': String(attributes.label || '')}),
      },
      // 仅用于内存追踪点击楼层「回复」产生的隐式回复胶囊，不输出到 HTML/Markdown。
      replyToReplyId: {
        default: 0,
        parseHTML: () => 0,
        renderHTML: () => ({}),
      },
    }
  },

  parseHTML() {
    return [{tag: 'span[data-forum-mention]'}]
  },

  renderHTML({node, HTMLAttributes}) {
    const label = String(node.attrs.label || '').trim() || `用户#${node.attrs.userId || ''}`
    return [
      'span',
      mergeAttributes(
        {
          class: 'forum-mention-node',
          'data-forum-mention': '',
          contenteditable: 'false',
        },
        HTMLAttributes,
      ),
      `@${label}`,
    ]
  },

  renderText({node}) {
    const label = String(node.attrs.label || '').trim()
    return label ? `@${label}` : ''
  },

  addCommands() {
    return {
      insertForumMention:
        (attrs, range) =>
        ({tr, state, dispatch}) => {
          if (!Number.isSafeInteger(attrs.userId) || attrs.userId <= 0) return false
          const mentionNode = this.type.create({
            userId: attrs.userId,
            label: attrs.label.trim() || `用户#${attrs.userId}`,
            replyToReplyId: attrs.replyToReplyId || 0,
          })
          const spaceNode = state.schema.text(' ')
          const from = range ? Math.max(0, Math.min(range.from, state.doc.content.size)) : state.selection.from
          const to = range ? Math.max(from, Math.min(range.to, state.doc.content.size)) : state.selection.to
          tr.replaceWith(from, to, [mentionNode, spaceNode])
          const nextPos = Math.min(from + mentionNode.nodeSize + spaceNode.nodeSize, tr.doc.content.size)
          tr.setSelection(TextSelection.create(tr.doc, nextPos))
          tr.scrollIntoView()
          if (dispatch) dispatch(tr)
          return true
        },

      setLeadingReplyMention:
        (attrs) =>
        ({tr, state, dispatch}) => {
          if (!Number.isSafeInteger(attrs.userId) || attrs.userId <= 0 || attrs.replyToReplyId <= 0) return false
          const mentionNode = this.type.create({
            userId: attrs.userId,
            label: attrs.label.trim() || `用户#${attrs.userId}`,
            replyToReplyId: attrs.replyToReplyId,
          })

          // 若文档中已存在上一条隐式回复胶囊，原地替换之以保留用户已输入的后续正文。
          let existingFrom = -1
          let existingTo = -1
          state.doc.descendants((node, pos) => {
            if (existingFrom >= 0) return false
            if (node.type.name === this.name && Number(node.attrs.replyToReplyId || 0) > 0) {
              existingFrom = pos
              existingTo = pos + node.nodeSize
              return false
            }
            return true
          })

          if (existingFrom >= 0) {
            tr.replaceWith(existingFrom, existingTo, mentionNode)
            const endPos = Math.max(1, tr.doc.content.size - 1)
            tr.setSelection(TextSelection.near(tr.doc.resolve(endPos)))
            tr.scrollIntoView()
            if (dispatch) dispatch(tr)
            return true
          }

          const spaceNode = state.schema.text(' ')
          const firstChild = state.doc.firstChild
          if (firstChild && firstChild.type.name === 'paragraph') {
            tr.insert(1, [mentionNode, spaceNode])
            const afterPos = Math.min(1 + mentionNode.nodeSize + spaceNode.nodeSize, tr.doc.content.size)
            tr.setSelection(TextSelection.create(tr.doc, afterPos))
          } else {
            const para = state.schema.nodes.paragraph?.create(null, [mentionNode, spaceNode])
            if (!para) return false
            tr.insert(0, para)
            const afterPos = Math.min(1 + mentionNode.nodeSize + spaceNode.nodeSize, tr.doc.content.size)
            tr.setSelection(TextSelection.create(tr.doc, afterPos))
          }
          tr.scrollIntoView()
          if (dispatch) dispatch(tr)
          return true
        },

      triggerForumMention:
        () =>
        ({state, tr, dispatch}) => {
          const {$from} = state.selection
          if ($from.parent.type.spec.code) return false
          const activeTrigger = findMentionTrigger(state)
          if (activeTrigger && activeTrigger.query === '') {
            tr.setMeta(MENTION_SUGGEST_KEY, {dismissFrom: null})
            if (dispatch) dispatch(tr)
            return true
          }
          const textBefore = $from.parent.textBetween(0, $from.parentOffset, '\uFFFC', '\uFFFC')
          const needsSpace = textBefore.length > 0 && EMAIL_PREFIX_CHAR.test(textBefore[textBefore.length - 1])
          const insertText = needsSpace ? ' @' : '@'
          tr.insertText(insertText, state.selection.from, state.selection.to)
          tr.scrollIntoView()
          if (dispatch) dispatch(tr)
          return true
        },
    }
  },

  addProseMirrorPlugins() {
    const options = this.options
    let currentState: ForumMentionSuggestState = EMPTY_SUGGEST_STATE

    const emitState = (next: ForumMentionSuggestState): void => {
      if (
        currentState.active === next.active
        && currentState.query === next.query
        && currentState.from === next.from
        && currentState.to === next.to
        && Math.abs(currentState.coords.left - next.coords.left) < 1
        && Math.abs(currentState.coords.bottom - next.coords.bottom) < 1
      ) {
        return
      }
      currentState = next
      options.onSuggestChange?.(next)
    }

    const syncSuggest = (view: EditorView): void => {
      if (!view.editable || !view.hasFocus()) {
        emitState(EMPTY_SUGGEST_STATE)
        return
      }
      const trigger = findMentionTrigger(view.state)
      const pluginState = MENTION_SUGGEST_KEY.getState(view.state)
      if (!trigger || (pluginState && pluginState.dismissedFrom === trigger.from)) {
        emitState(EMPTY_SUGGEST_STATE)
        return
      }
      emitState({
        active: true,
        query: trigger.query,
        from: trigger.from,
        to: trigger.to,
        coords: readCoords(view, trigger.from),
      })
    }

    return [
      new Plugin({
        key: MENTION_SUGGEST_KEY,
        state: {
          init: () => ({dismissedFrom: null as number | null}),
          apply: (tr, prev, _oldState, newState) => {
            const meta = tr.getMeta(MENTION_SUGGEST_KEY) as {dismissFrom?: number | null} | undefined
            if (meta && 'dismissFrom' in meta) {
              return {dismissedFrom: meta.dismissFrom ?? null}
            }
            if (prev.dismissedFrom === null) return prev
            const trigger = findMentionTrigger(newState)
            if (!trigger || trigger.from !== prev.dismissedFrom) {
              return {dismissedFrom: null}
            }
            return prev
          },
        },
        view: (editorView) => {
          const handleCompositionEnd = (): void => {
            syncSuggest(editorView)
          }
          const handleFocus = (): void => {
            syncSuggest(editorView)
          }
          const handleBlur = (): void => {
            emitState(EMPTY_SUGGEST_STATE)
          }
          editorView.dom.addEventListener('compositionend', handleCompositionEnd)
          editorView.dom.addEventListener('focus', handleFocus)
          editorView.dom.addEventListener('blur', handleBlur)
          return {
            update: (view) => {
              syncSuggest(view)
            },
            destroy: () => {
              editorView.dom.removeEventListener('compositionend', handleCompositionEnd)
              editorView.dom.removeEventListener('focus', handleFocus)
              editorView.dom.removeEventListener('blur', handleBlur)
              emitState(EMPTY_SUGGEST_STATE)
            },
          }
        },
        props: {
          handleKeyDown: (view, event) => {
            if (!currentState.active || view.composing) return false
            if (event.key === 'Escape') {
              event.preventDefault()
              view.dispatch(view.state.tr.setMeta(MENTION_SUGGEST_KEY, {dismissFrom: currentState.from}))
              return true
            }
            if (options.onSuggestKeyDown?.(event)) {
              return true
            }
            return false
          },
        },
      }),
    ]
  },
})
