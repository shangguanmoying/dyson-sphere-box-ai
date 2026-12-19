import {Mark, type Command} from '@tiptap/core'
import Code from '@tiptap/extension-code'
import {
  FORUM_TEXT_STYLE_ATTRS,
  FORUM_TEXT_STYLE_MARKER,
  formatForumTextStyleToken,
  forumTextStyleDOMAttrs,
  mergeForumTextStyle,
  normalizeForumTextStyle,
  type ForumTextStyle,
  type ForumTextStyleChange,
} from '../../utils/forum-text-style'

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    forumTextStyle: {
      updateForumTextStyle: (change: ForumTextStyleChange) => ReturnType
      setForumTextColor: (color: ForumTextStyle['color']) => ReturnType
      setForumTextGradient: (gradient: ForumTextStyle['gradient']) => ReturnType
      setForumTextBackground: (background: ForumTextStyle['background']) => ReturnType
      setForumTextFont: (fontFamily: ForumTextStyle['fontFamily']) => ReturnType
      unsetForumTextStyle: () => ReturnType
    }
  }
}

// 行内代码可同时作为链接文字，保存为 Markdown 时保留等宽格式。
export const ForumStyledCode = Code.extend({excludes: 'bold italic strike'})

// 职责：在视觉编辑器中保留组合属性。高亮与渐变绘制在独立的 span 上。
export const ForumTextStyleMark = Mark.create({
  name: 'forumTextStyle',
  // 先渲染样式容器，再渲染代码、加粗等内部行内格式。
  priority: 110,

  addAttributes() {
    const read = (element: HTMLElement, attr: keyof ForumTextStyle): string | null => {
      if (attr === 'gradient' && element.classList.contains('forum-text-style-bg')) {
        return element.firstElementChild?.getAttribute(FORUM_TEXT_STYLE_ATTRS.gradient) ?? null
      }
      return element.getAttribute(FORUM_TEXT_STYLE_ATTRS[attr])
    }
    const attrs = (name: keyof ForumTextStyle) => ({
      default: null,
      rendered: false,
      parseHTML: (element: HTMLElement) => read(element, name),
    })
    return {
      color: attrs('color'),
      gradient: attrs('gradient'),
      background: attrs('background'),
      fontFamily: attrs('fontFamily'),
    }
  },

  parseHTML() {
    return [{tag: `span[${FORUM_TEXT_STYLE_MARKER}]`}]
  },

  renderHTML({mark}) {
    const style = normalizeForumTextStyle(mark.attrs)
    const identity = {[FORUM_TEXT_STYLE_MARKER]: ''}
    if (style.gradient && style.background) {
      return ['span', {
        ...identity,
        class: 'forum-text-style forum-text-style-bg',
        ...forumTextStyleDOMAttrs({...style, gradient: undefined}),
      }, ['span', {
        class: 'forum-text-style-gradient',
        [FORUM_TEXT_STYLE_ATTRS.gradient]: style.gradient,
      }, 0]]
    }
    return ['span', {...identity, class: 'forum-text-style', ...forumTextStyleDOMAttrs(style)}, 0]
  },

  addCommands() {
    return {
      updateForumTextStyle: (change) => changeForumTextStyle(this.name, change),
      setForumTextColor: (color) => changeForumTextStyle(this.name, {color, gradient: undefined}),
      setForumTextGradient: (gradient) => changeForumTextStyle(this.name, {gradient, color: undefined}),
      setForumTextBackground: (background) => changeForumTextStyle(this.name, {background}),
      setForumTextFont: (fontFamily) => changeForumTextStyle(this.name, {fontFamily}),
      unsetForumTextStyle: () => changeForumTextStyle(this.name, null),
    }
  },
})

// 边界：只更新所选行内节点的目标维度，跨样式划词时保留每段的其他维度。
function changeForumTextStyle(markName: string, change: ForumTextStyleChange): Command {
  return ({tr, state, dispatch}) => {
    const type = state.schema.marks[markName]
    const selection = tr.selection
    if (selection.empty) {
      if (!selection.$from.parent.type.allowsMarkType(type)) return false
      const current = type.isInSet(tr.storedMarks ?? selection.$from.marks())
      const style = mergeForumTextStyle(current?.attrs ?? {}, change)
      if (dispatch) {
        if (formatForumTextStyleToken(style)) tr.addStoredMark(type.create(style))
        else tr.removeStoredMark(type)
      }
      return true
    }

    for (const {$from, $to} of selection.ranges) {
      const {pos: from} = $from
      const {pos: to} = $to
      tr.doc.nodesBetween(from, to, (node, pos, parent) => {
        if (!node.isInline || !parent?.type.allowsMarkType(type)) return
        const current = type.isInSet(node.marks)
        const style = mergeForumTextStyle(current?.attrs ?? {}, change)
        if (dispatch) {
          const start = Math.max(from, pos)
          const end = Math.min(to, pos + node.nodeSize)
          tr.removeMark(start, end, type)
          if (formatForumTextStyleToken(style)) tr.addMark(start, end, type.create(style))
        }
      })
    }
    return true
  }
}
