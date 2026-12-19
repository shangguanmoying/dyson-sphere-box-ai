import {Extension} from '@tiptap/core'
import {Plugin, PluginKey} from '@tiptap/pm/state'
import type {EditorState} from '@tiptap/pm/state'
import type {EditorView} from '@tiptap/pm/view'

// =============== TipTap 发帖正文 `/` 快捷指令触发扩展 ===============
// 职责：实时检测可视化正文编辑器中位于行首或空白字符后的 `/` 触发区间，向外部浮层同步查询词、文档区间、视口坐标与键盘事件。
// 使用：挂载于发帖工作台 TipTap 实例，并配合 ForumSlashMenu 渲染光标旁指令面板与二级子面板。
// 边界：
// 1. 仅在行首、硬换行（Shift+Enter）后或空白字符后触发，避免在「蓝图/模组」「60/min」「https://」等正文斜杠中误弹出；
// 2. 排除代码块、行内代码与链接选区；输入空格或连续 `//` 自动退出；
// 3. IME 组词期间不拦截任何按键；Escape 先交由浮层判断是否返回上一级，未消费时按当前触发位置静默忽略本次 `/` 而不删除字符。

export interface ForumSlashSuggestState {
  active: boolean
  query: string
  from: number
  to: number
  coords: {left: number; top: number; bottom: number}
}

export interface ForumSlashExtensionOptions {
  onSuggestChange?: (state: ForumSlashSuggestState) => void
  onSuggestKeyDown?: (event: KeyboardEvent) => boolean
}

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    forumSlash: {
      dismissForumSlash: () => ReturnType
    }
  }
}

const MAX_SLASH_QUERY_RUNES = 32
const SLASH_SUGGEST_KEY = new PluginKey<{dismissedFrom: number | null}>('forumSlashSuggest')

const EMPTY_SLASH_STATE: ForumSlashSuggestState = {
  active: false,
  query: '',
  from: 0,
  to: 0,
  coords: {left: 0, top: 0, bottom: 0},
}

// 说明：检测折叠光标前是否存在合法的 `/`（或全角 `／`）快捷指令触发区间。
function findSlashTrigger(state: EditorState): {from: number; to: number; query: string} | null {
  const {selection} = state
  if (!selection.empty) return null

  const {$from} = selection
  if ($from.parent.type.spec.code) return null

  const activeMarks = state.storedMarks ?? $from.marks()
  if (activeMarks.some((mark) => mark.type.name === 'code' || mark.type.name === 'link')) {
    return null
  }

  // 将硬换行（Shift+Enter）映射为 `\n`，其余原子行内节点映射为 `\uFFFC`，保持偏移量与文档位置严格 1:1 对应。
  const textBefore = $from.parent.textBetween(
    0,
    $from.parentOffset,
    '\uFFFC',
    (leafNode) => (leafNode.type.name === 'hardBreak' ? '\n' : '\uFFFC'),
  )
  if (!textBefore) return null

  const slashIndex = Math.max(textBefore.lastIndexOf('/'), textBefore.lastIndexOf('／'))
  if (slashIndex < 0) return null

  // 严格限制在行首或空白字符后触发，避免「蓝图/模组」「60/min」「https://」误触发。
  if (slashIndex > 0 && !/\s/.test(textBefore[slashIndex - 1])) {
    return null
  }

  const query = textBefore.slice(slashIndex + 1)
  // 输入空白、再次输入斜杠（如 //）或包含原子节点占位符时立即退出。
  if (/[\s\uFFFC/／]/.test(query) || Array.from(query).length > MAX_SLASH_QUERY_RUNES) {
    return null
  }

  const from = $from.pos - (textBefore.length - slashIndex)
  const to = $from.pos
  return {from, to, query}
}

// 说明：安全读取触发点视口坐标，避免卸载或隐藏容器瞬间的 ProseMirror 测量异常。
function readSlashCoords(view: EditorView, pos: number): {left: number; top: number; bottom: number} {
  try {
    const clamped = Math.max(0, Math.min(pos, view.state.doc.content.size))
    const rect = view.coordsAtPos(clamped)
    return {left: rect.left, top: rect.top, bottom: rect.bottom}
  } catch {
    return {left: 0, top: 0, bottom: 0}
  }
}

export const ForumSlashExtension = Extension.create<ForumSlashExtensionOptions>({
  name: 'forumSlash',

  addOptions() {
    return {
      onSuggestChange: undefined,
      onSuggestKeyDown: undefined,
    }
  },

  addCommands() {
    return {
      dismissForumSlash:
        () =>
        ({state, tr, dispatch}) => {
          const trigger = findSlashTrigger(state)
          tr.setMeta(SLASH_SUGGEST_KEY, {dismissFrom: trigger ? trigger.from : null})
          if (dispatch) dispatch(tr)
          return true
        },
    }
  },

  addProseMirrorPlugins() {
    const options = this.options
    let currentState: ForumSlashSuggestState = EMPTY_SLASH_STATE

    const emitState = (next: ForumSlashSuggestState): void => {
      if (
        currentState.active === next.active
        && currentState.query === next.query
        && currentState.from === next.from
        && currentState.to === next.to
        && Math.abs(currentState.coords.left - next.coords.left) < 1
        && Math.abs(currentState.coords.top - next.coords.top) < 1
        && Math.abs(currentState.coords.bottom - next.coords.bottom) < 1
      ) {
        return
      }
      currentState = next
      options.onSuggestChange?.(next)
    }

    const syncSuggest = (view: EditorView): void => {
      if (!view.editable || !view.hasFocus()) {
        emitState(EMPTY_SLASH_STATE)
        return
      }
      const trigger = findSlashTrigger(view.state)
      const pluginState = SLASH_SUGGEST_KEY.getState(view.state)
      if (!trigger || (pluginState && pluginState.dismissedFrom === trigger.from)) {
        emitState(EMPTY_SLASH_STATE)
        return
      }
      emitState({
        active: true,
        query: trigger.query,
        from: trigger.from,
        to: trigger.to,
        coords: readSlashCoords(view, trigger.from),
      })
    }

    return [
      new Plugin({
        key: SLASH_SUGGEST_KEY,
        state: {
          init: () => ({dismissedFrom: null as number | null}),
          apply: (tr, prev, _oldState, newState) => {
            const meta = tr.getMeta(SLASH_SUGGEST_KEY) as {dismissFrom?: number | null} | undefined
            if (meta && 'dismissFrom' in meta) {
              return {dismissedFrom: meta.dismissFrom ?? null}
            }
            if (prev.dismissedFrom === null) return prev
            const trigger = findSlashTrigger(newState)
            if (!trigger || trigger.from !== prev.dismissedFrom) {
              return {dismissedFrom: null}
            }
            return prev
          },
        },
        view: (editorView) => {
          let scrollRaf: number | null = null

          const handleCompositionEnd = (): void => {
            syncSuggest(editorView)
          }
          const handleFocus = (): void => {
            syncSuggest(editorView)
          }
          const handleBlur = (): void => {
            emitState(EMPTY_SLASH_STATE)
          }
          // 画布滚动时实时刷新锚点坐标，确保浮层始终紧贴光标；忽略浮层自身内部列表的滚动事件。
          const handleScroll = (event: Event): void => {
            if (!currentState.active) return
            const target = event.target
            if (target instanceof Element && target.closest('.forum-slash-menu')) return
            if (scrollRaf !== null) return
            scrollRaf = window.requestAnimationFrame(() => {
              scrollRaf = null
              if (!currentState.active) return
              syncSuggest(editorView)
            })
          }

          editorView.dom.addEventListener('compositionend', handleCompositionEnd)
          editorView.dom.addEventListener('focus', handleFocus)
          editorView.dom.addEventListener('blur', handleBlur)
          window.addEventListener('scroll', handleScroll, {capture: true, passive: true})

          return {
            update: (view) => {
              syncSuggest(view)
            },
            destroy: () => {
              if (scrollRaf !== null) {
                window.cancelAnimationFrame(scrollRaf)
                scrollRaf = null
              }
              editorView.dom.removeEventListener('compositionend', handleCompositionEnd)
              editorView.dom.removeEventListener('focus', handleFocus)
              editorView.dom.removeEventListener('blur', handleBlur)
              window.removeEventListener('scroll', handleScroll, true)
              emitState(EMPTY_SLASH_STATE)
            },
          }
        },
        props: {
          handleKeyDown: (view, event) => {
            if (!currentState.active || view.composing) return false
            if (options.onSuggestKeyDown?.(event)) {
              return true
            }
            if (event.key === 'Escape') {
              event.preventDefault()
              view.dispatch(view.state.tr.setMeta(SLASH_SUGGEST_KEY, {dismissFrom: currentState.from}))
              return true
            }
            return false
          },
        },
      }),
    ]
  },
})
