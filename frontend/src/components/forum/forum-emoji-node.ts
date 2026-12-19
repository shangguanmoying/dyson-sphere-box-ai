import {Node, mergeAttributes} from '@tiptap/core'
import {
  FORUM_EMOJI_UNKNOWN_FALLBACK,
  formatForumEmojiToken,
  getForumEmojiByKey,
  isValidForumEmojiKey,
} from '../../utils/forum-emojis'

// =============== TipTap 论坛本地表情自定义行内原子节点 ===============
// 说明：
// 1. 将 [[emoji:<pack>:<id>]] 映射为 TipTap 行内原子节点，编辑态直接渲染本地 WebP 表情图；
// 2. 序列化为 Markdown 或复制纯文本时无损还原为 [[emoji:<pack>:<id>]]，退格键可整块删除；
// 3. 粘贴与 HTML 导入仅通过受控 span[data-forum-emoji][data-emoji-key] 识别，绝不放行外部 <img>。
// 边界：若编辑历史/未来版本帖子时遇到本地未收录但语法合法的表情键，保留 key 并渲染 [表情] 占位，不丢数据也不请求外链。

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    forumEmoji: {
      insertForumEmoji: (key: string) => ReturnType
    }
  }
}

export const ForumEmojiNode = Node.create({
  name: 'forumEmoji',
  group: 'inline',
  inline: true,
  atom: true,
  marks: '',
  selectable: true,

  addAttributes() {
    return {
      key: {
        default: '',
        parseHTML: (element) => {
          const raw = String(element.getAttribute('data-emoji-key') || '').trim()
          return isValidForumEmojiKey(raw) ? raw : ''
        },
        renderHTML: (attributes) => {
          const key = String(attributes.key || '').trim()
          return key ? {'data-emoji-key': key} : {}
        },
      },
    }
  },

  parseHTML() {
    return [
      {
        tag: 'span[data-forum-emoji][data-emoji-key]',
        getAttrs: (element) => {
          if (!(element instanceof HTMLElement)) return false
          const key = String(element.getAttribute('data-emoji-key') || '').trim()
          if (!isValidForumEmojiKey(key)) return false
          return {key}
        },
      },
    ]
  },

  renderHTML({node, HTMLAttributes}) {
    const key = String(node.attrs.key || '').trim()
    const emoji = getForumEmojiByKey(key)
    if (emoji) {
      return [
        'span',
        mergeAttributes(HTMLAttributes, {
          'data-forum-emoji': '',
          'data-emoji-key': emoji.key,
          class: 'forum-editor-emoji',
          contenteditable: 'false',
          title: emoji.label,
        }),
        [
          'img',
          {
            src: emoji.src,
            alt: `[${emoji.label}]`,
            class: 'forum-editor-emoji-img',
            draggable: 'false',
            decoding: 'async',
          },
        ],
      ]
    }

    return [
      'span',
      mergeAttributes(HTMLAttributes, {
        'data-forum-emoji': '',
        'data-emoji-key': key,
        class: 'forum-editor-emoji is-unknown',
        contenteditable: 'false',
        title: key ? `未收录表情 (${key})` : '未收录表情',
      }),
      FORUM_EMOJI_UNKNOWN_FALLBACK,
    ]
  },

  // 复制纯文本时输出标准协议短码，便于在源码模式或跨编辑区无损粘贴。
  renderText({node}) {
    const key = String(node.attrs.key || '').trim()
    return formatForumEmojiToken(key) || FORUM_EMOJI_UNKNOWN_FALLBACK
  },

  addCommands() {
    return {
      insertForumEmoji:
        (rawKey: string) =>
        ({state, chain}) => {
          const key = String(rawKey || '').trim()
          if (!isValidForumEmojiKey(key)) return false
          const {$from} = state.selection
          // 位于代码块内时保持与 Markdown 规范一致，直接写入字面量而不插入行内节点。
          if ($from.parent.type.spec.code) {
            return chain().focus().insertContent(formatForumEmojiToken(key)).run()
          }
          // 若当前处于行内代码标记中，先脱离代码样式再插入表情原子节点。
          if ($from.marks().some((mark) => mark.type.name === 'code') || state.storedMarks?.some((mark) => mark.type.name === 'code')) {
            return chain()
              .focus()
              .unsetCode()
              .insertContent({type: this.name, attrs: {key}})
              .run()
          }
          return chain()
            .focus()
            .insertContent({type: this.name, attrs: {key}})
            .run()
        },
    }
  },
})
