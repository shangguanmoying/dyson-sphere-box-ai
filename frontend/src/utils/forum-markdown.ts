import DOMPurify from 'dompurify'
import MarkdownIt from 'markdown-it'
import type {JSONContent} from '@tiptap/core'
import type {
  ForumBodyBlock,
  ForumBlockState,
  ForumDraftBindings,
  ForumMentionUser,
  ForumResource,
} from '../types/forum'
import {
  FORUM_EMOJI_UNKNOWN_FALLBACK,
  FORUM_POST_MAX_EMOJIS,
  FORUM_REPLY_MAX_EMOJIS,
  formatForumEmojiToken,
  getForumEmojiByKey,
  isValidForumEmojiKey,
} from './forum-emojis'
import {
  formatForumTextStyleToken,
  FORUM_TEXT_STYLE_ATTRS,
  FORUM_TEXT_STYLE_MARKER,
  normalizeForumTextStyle,
  registerForumTextStyle,
  wrapForumTextStyle,
} from './forum-text-style'
import {
  escapeForumCellLiteralPrefix,
  FORUM_TABLE_CELL_ATTRS,
  FORUM_TABLE_META_ATTRS,
  formatForumCellStyleToken,
  formatForumTableMetaToken,
  normalizeForumTableCellStyle,
  normalizeForumTableColWidths,
  normalizeForumTableWidth,
  registerForumTableStyle,
  type ForumTableCellAlign,
  type ForumTableCellStyle,
} from './forum-table-style'
import {
  escapeForumColumnsReservedLines,
  FORUM_COLUMNS_ATTRS,
  FORUM_COLUMNS_DEFAULT_LEFT,
  formatForumColumnsOpenToken,
  normalizeForumColumnsLeftRatio,
  registerForumColumns,
} from './forum-columns-style'

// =============== 社区论坛 Markdown 解析与转换管线 ===============
// 说明：
// 1. 阅读与预览均将正文作为「一篇完整 Markdown 文档」解析，因此引用式链接 [文本][ref] 与定义 [ref]: url 可以隔着 [[resource:...]] 正常工作；
// 2. 通过自定义 markdown-it 块级规则识别独立行 [[resource:key]]，位于缩进代码块与围栏代码块中的标签自动保持普通文本；
// 3. 通过自定义 markdown-it 行内规则识别 [[mention:<userId>|<nickNameSnapshot>]] / [[mention:<userId>]] 与 [[emoji:<pack>:<id>]]，代码块、行内代码与转义标签自动保持字面文本；
// 4. 禁用原始 HTML 与外部图片直连加载，仅允许安全的文本、链接、受控提及胶囊与本地内置表情图；
// 5. 提供 TipTap 所见即所得文档与 CommonMark + [[resource:key]] / [[mention:...]] / [[emoji:<pack>:<id>]] 的双向转换。

const RESOURCE_LINE_PATTERN = /^\[\[resource:([A-Za-z0-9_-]+)\]\]$/

export const FORUM_POST_MAX_IMAGES = 32
export const FORUM_REPLY_MAX_IMAGES = 4
export const FORUM_HARD_MAX_POST_IMAGES = 64
export const FORUM_POST_MAX_MENTIONS = 10
export const FORUM_REPLY_MAX_MENTIONS = 5
export {FORUM_POST_MAX_EMOJIS, FORUM_REPLY_MAX_EMOJIS}

interface ForumMentionRenderEnv {
  mode: 'reading' | 'preview' | 'tiptap'
  mentionMap?: Map<number, ForumMentionUser>
  currentUserId?: number
}

// =============== @ 提及标记编解码辅助 ===============
// 说明：昵称快照不允许包含字面右方括号或换行；编码转义 %、[、]、\r、\n，解码沿用 URL 路径解码语义（与服务端一致）。
export function encodeMentionSnapshot(nickName: string): string {
  return String(nickName ?? '').replace(/[%[\]\r\n]/g, (ch) => {
    if (ch === '%') return '%25'
    if (ch === '[') return '%5B'
    if (ch === ']') return '%5D'
    if (ch === '\n') return '%0A'
    if (ch === '\r') return '%0D'
    return ch
  })
}

export function decodeMentionSnapshot(raw: string): string {
  const input = String(raw ?? '')
  if (!input.includes('%')) return input
  try {
    return decodeURIComponent(input)
  } catch {
    // 兼容历史或手写包含非标准百分号的快照：仅解码合法的百分号字节序列。
    return input.replace(/%(?:[0-9A-Fa-f]{2})+/g, (segment) => {
      try {
        return decodeURIComponent(segment)
      } catch {
        return segment
      }
    })
  }
}

export function formatForumMentionToken(userId: number, nickName?: string): string {
  if (!Number.isSafeInteger(userId) || userId <= 0) return ''
  const snapshot = encodeMentionSnapshot(String(nickName ?? '').trim())
  return snapshot ? `[[mention:${userId}|${snapshot}]]` : `[[mention:${userId}]]`
}

function buildMentionMap(mentions?: ForumMentionUser[]): Map<number, ForumMentionUser> {
  const map = new Map<number, ForumMentionUser>()
  for (const item of mentions ?? []) {
    if (item && Number.isSafeInteger(item.userId) && item.userId > 0) {
      map.set(item.userId, item)
    }
  }
  return map
}

function normalizeInlineMentionLabel(raw: string): string {
  return raw.replace(/[\r\n]+/g, ' ').trim()
}

function createForumMarkdownParser() {
  const md = new MarkdownIt({
    html: false,
    linkify: true,
    breaks: true,
  })

  // 在 html_block 之前（code 和 fence 之后）注册独立行 [[resource:key]] 块级规则：
  // 与服务端 bodyReferences 保持完全一致：仅顶层或双栏直属零缩进独立行匹配，缩进/围栏代码块与嵌套块中的标签保留为纯文本。
  md.block.ruler.before('html_block', 'forum_resource', (state, startLine, _endLine, silent) => {
    const parent = String(state.parentType)
    if ((parent !== 'root' && parent !== 'forum_column') || state.tShift[startLine] !== 0 || state.sCount[startLine] !== 0) {
      return false
    }
    const line = state.src.slice(state.bMarks[startLine], state.eMarks[startLine]).replace(/\r$/, '')
    const match = RESOURCE_LINE_PATTERN.exec(line)
    if (!match) {
      return false
    }
    if (silent) {
      return true
    }
    const token = state.push('forum_resource_slot', '', 0)
    token.block = true
    token.map = [startLine, startLine + 1]
    token.markup = line
    token.meta = {key: match[1]}
    state.line = startLine + 1
    return true
  }, {alt: ['paragraph', 'reference', 'blockquote', 'list']})

  // 在 backticks 之后注册行内 [[mention:<userId>|<nickNameSnapshot>]] / [[mention:<userId>]] 规则：
  // 自动跳过围栏代码块、缩进代码块与行内代码，并避免昵称中的特殊符号触发删除线或斜体。
  md.inline.ruler.after('backticks', 'forum_mention', (state, silent) => {
    const start = state.pos
    if (start + 13 > state.posMax || !state.src.startsWith('[[mention:', start)) {
      return false
    }
    const closeIdx = state.src.indexOf(']]', start + 10)
    if (closeIdx < 0 || closeIdx + 2 > state.posMax) {
      return false
    }
    const inner = state.src.slice(start + 10, closeIdx)
    if (!inner || /[\]\r\n]/.test(inner)) {
      return false
    }
    const pipeIdx = inner.indexOf('|')
    const rawId = pipeIdx >= 0 ? inner.slice(0, pipeIdx) : inner
    if (!/^[1-9]\d*$/.test(rawId)) {
      return false
    }
    const userId = Number(rawId)
    if (!Number.isSafeInteger(userId) || userId <= 0) {
      return false
    }
    const rawSnapshot = pipeIdx >= 0 ? inner.slice(pipeIdx + 1) : ''
    if (!silent) {
      const token = state.push('forum_mention', '', 0)
      token.markup = state.src.slice(start, closeIdx + 2)
      token.meta = {
        userId,
        snapshot: decodeMentionSnapshot(rawSnapshot),
      }
    }
    state.pos = closeIdx + 2
    return true
  })

  // 渲染受控 @ 提及标记：阅读态按服务端 mentions 优先展示最新昵称，缺失时回退规范化快照为不可用态。
  md.renderer.rules.forum_mention = (tokens, idx, _options, env) => {
    const meta = (tokens[idx].meta ?? {}) as {userId?: number; snapshot?: string}
    const userId = Number(meta.userId ?? 0)
    const snapshot = normalizeInlineMentionLabel(String(meta.snapshot ?? ''))
    if (!Number.isSafeInteger(userId) || userId <= 0) {
      return md.utils.escapeHtml(tokens[idx].markup || '')
    }
    const renderEnv = (env as {forumMentionRender?: ForumMentionRenderEnv} | undefined)?.forumMentionRender
    const mapped = renderEnv?.mentionMap?.get(userId)

    if (renderEnv?.mode === 'tiptap') {
      const label = normalizeInlineMentionLabel(mapped?.nickName || snapshot) || `用户#${userId}`
      const escapedLabel = md.utils.escapeHtml(label)
      return `<span data-forum-mention="" data-user-id="${userId}" data-label="${escapedLabel}">@${escapedLabel}</span>`
    }

    if (renderEnv?.mode === 'reading') {
      if (mapped) {
        const label = normalizeInlineMentionLabel(mapped.nickName) || snapshot || `用户#${userId}`
        const escapedLabel = md.utils.escapeHtml(label)
        const isSelf = Boolean(renderEnv.currentUserId && renderEnv.currentUserId === userId)
        const cls = isSelf ? 'forum-mention is-self' : 'forum-mention'
        return `<span class="${cls}" data-forum-mention="${userId}" role="button" tabindex="0" title="查看 ${escapedLabel} 的主页">@${escapedLabel}</span>`
      }
      const fallback = snapshot || '已注销用户'
      const escapedFallback = md.utils.escapeHtml(fallback)
      return `<span class="forum-mention is-unavailable" title="该用户当前不可用">@${escapedFallback}</span>`
    }

    const previewLabel = normalizeInlineMentionLabel(mapped?.nickName || snapshot) || `用户#${userId}`
    const escapedPreview = md.utils.escapeHtml(previewLabel)
    return `<span class="forum-mention" data-forum-mention="${userId}">@${escapedPreview}</span>`
  }

  // 在 forum_mention 之后注册行内 [[emoji:<pack>:<id>]] 规则：
  // 严格校验 pack:id 合法性（不接受 |label 与非法字符）；围栏代码、缩进代码、行内代码与转义标签自动保留字面量。
  md.inline.ruler.after('forum_mention', 'forum_emoji', (state, silent) => {
    const start = state.pos
    if (start + 13 > state.posMax || !state.src.startsWith('[[emoji:', start)) {
      return false
    }
    const closeIdx = state.src.indexOf(']]', start + 8)
    if (closeIdx < 0 || closeIdx + 2 > state.posMax) {
      return false
    }
    const key = state.src.slice(start + 8, closeIdx)
    if (!isValidForumEmojiKey(key)) {
      return false
    }
    if (!silent) {
      const token = state.push('forum_emoji', '', 0)
      token.markup = state.src.slice(start, closeIdx + 2)
      token.meta = {key, large: false}
    }
    state.pos = closeIdx + 2
    return true
  })

  registerForumColumns(md)
  registerForumTextStyle(md)
  registerForumTableStyle(md)

  // 在阅读与实时预览态检测「纯表情段落」（1–3 个已知本地表情且无其他正文），自动放大为 56px 贴纸展示。
  md.core.ruler.push('forum_emoji_standalone', (state) => {
    const renderEnv = (state.env as {forumMentionRender?: ForumMentionRenderEnv} | undefined)?.forumMentionRender
    if (!renderEnv || renderEnv.mode === 'tiptap') return
    const tokens = state.tokens
    for (let i = 0; i + 2 < tokens.length; i++) {
      const open = tokens[i]
      const inline = tokens[i + 1]
      const close = tokens[i + 2]
      if (open.type !== 'paragraph_open' || inline.type !== 'inline' || close.type !== 'paragraph_close') {
        continue
      }
      const children = inline.children ?? []
      if (!children.length) continue
      const emojiTokens: typeof children = []
      let pureEmojiOnly = true
      for (const child of children) {
        if (child.type === 'forum_emoji') {
          const key = String((child.meta as {key?: string} | undefined)?.key ?? '')
          if (!getForumEmojiByKey(key)) {
            pureEmojiOnly = false
            break
          }
          emojiTokens.push(child)
        } else if (child.type === 'softbreak' || child.type === 'hardbreak') {
          continue
        } else if (child.type === 'text' && !child.content.trim()) {
          continue
        } else {
          pureEmojiOnly = false
          break
        }
      }
      if (pureEmojiOnly && emojiTokens.length >= 1 && emojiTokens.length <= 3) {
        open.attrJoin('class', 'forum-emoji-only-line')
        for (const emojiToken of emojiTokens) {
          if (emojiToken.meta && typeof emojiToken.meta === 'object') {
            ;(emojiToken.meta as {large?: boolean}).large = true
          }
        }
      }
    }
  })

  // 渲染受控本地表情标签：编辑态输出 span 交由 TipTap 原子节点承载；阅读与预览态仅映射本地白名单 WebP，未知键回退为 [表情]。
  md.renderer.rules.forum_emoji = (tokens, idx, _options, env) => {
    const meta = (tokens[idx].meta ?? {}) as {key?: string; large?: boolean}
    const key = String(meta.key ?? '').trim()
    if (!isValidForumEmojiKey(key)) {
      return md.utils.escapeHtml(tokens[idx].markup || '')
    }
    const escapedKey = md.utils.escapeHtml(key)
    const renderEnv = (env as {forumMentionRender?: ForumMentionRenderEnv} | undefined)?.forumMentionRender

    if (renderEnv?.mode === 'tiptap') {
      return `<span data-forum-emoji="" data-emoji-key="${escapedKey}"></span>`
    }

    const emoji = getForumEmojiByKey(key)
    if (!emoji) {
      return `<span class="forum-emoji-fallback" data-forum-emoji="${escapedKey}" title="未收录表情 (${escapedKey})">${FORUM_EMOJI_UNKNOWN_FALLBACK}</span>`
    }

    const escapedLabel = md.utils.escapeHtml(emoji.label)
    const cls = meta.large ? 'forum-emoji is-large' : 'forum-emoji'
    return `<img class="${cls}" src="${emoji.src}" alt="[${escapedLabel}]" title="${escapedLabel}" data-forum-emoji="${escapedKey}" loading="lazy" decoding="async" draggable="false" />`
  }

  // 禁止直接加载外部图片：将标准 Markdown 图片退化为纯文本说明，防止 WebView 发起未受控外链图片请求。
  md.renderer.rules.image = (tokens, idx) => {
    const token = tokens[idx]
    const alt = String(token.content ?? '').trim()
    const src = String(token.attrGet('src') ?? '').trim()
    const text = alt ? `[外部图片：${alt}]` : src ? '[已拦截外部图片]' : '[图片]'
    return md.utils.escapeHtml(text)
  }

  // 安全渲染链接：仅允许 http/https，并标注 data-external-link 交由宿主桌面浏览器打开。
  const defaultLinkOpen = md.renderer.rules.link_open
  md.renderer.rules.link_open = (tokens, idx, options, env, self) => {
    const token = tokens[idx]
    const href = String(token.attrGet('href') ?? '').trim()
    if (!/^https?:\/\//i.test(href)) {
      token.attrSet('href', '#')
    } else {
      token.attrSet('target', '_blank')
      token.attrSet('rel', 'noopener noreferrer')
      token.attrSet('data-forum-link', href)
    }
    return defaultLinkOpen
      ? defaultLinkOpen(tokens, idx, options, env, self)
      : self.renderToken(tokens, idx, options)
  }

  // 默认把未消费的槽位令牌渲染成安全纯文本，防止泄露空节点。
  md.renderer.rules.forum_resource_slot = (tokens, idx) => {
    const markup = tokens[idx].markup || `[[resource:${tokens[idx].meta?.key ?? ''}]]`
    return `<p>${md.utils.escapeHtml(markup)}</p>\n`
  }

  return md
}

const forumMd = createForumMarkdownParser()

// 复用正文解析规则识别粘贴的表格，围栏代码内的示例会保持原样。
export function hasMarkdownTable(markdown: string): boolean {
  return markdown.includes('|') && forumMd.parse(markdown, {}).some((token) => token.type === 'table_open')
}
type ForumMarkdownToken = ReturnType<typeof forumMd.parse>[number]

// 职责：按真实论坛块级规则分词，供样式配额与源码选择检查共用。
export function parseForumMarkdown(markdown: string, env: {allowTextStyle: boolean}): ForumMarkdownToken[] {
  return forumMd.parse(markdown || '', env)
}

const BASE_ALLOWED_TAGS = [
  'p', 'br', 'strong', 'em', 'del', 's', 'code', 'pre', 'blockquote',
  'ul', 'ol', 'li', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'hr', 'a', 'span',
  'table', 'colgroup', 'col', 'thead', 'tbody', 'tr', 'th', 'td',
]

const TABLE_ALLOWED_ATTRS = [
  'width',
  ...Object.values(FORUM_TABLE_META_ATTRS),
  ...Object.values(FORUM_TABLE_CELL_ATTRS),
]

// 仅放行受控的 http(s) 链接与本地内置 /emojis/<pack>/<id>.webp 静态资源，阻断任意外链图片与脚本协议。
const FORUM_SAFE_URI_REGEXP = /^(?:https?:\/\/|\/emojis\/[a-z][a-z0-9_-]{0,23}\/[a-z][a-z0-9_-]{0,31}\.webp$)/i

function sanitizeForumHtml(rawHtml: string): string {
  return DOMPurify.sanitize(rawHtml, {
    ALLOWED_TAGS: [...BASE_ALLOWED_TAGS, 'img'],
    ALLOWED_ATTR: [
      'href', 'title', 'target', 'rel', 'class', 'role', 'tabindex',
      'src', 'alt', 'loading', 'decoding', 'draggable',
      'data-forum-link', 'data-forum-mention', 'data-forum-emoji',
    ],
    ALLOWED_URI_REGEXP: FORUM_SAFE_URI_REGEXP,
    ALLOW_DATA_ATTR: false,
    ADD_ATTR: [
      'loading', 'decoding', 'draggable', 'data-forum-link', 'data-forum-mention', 'data-forum-emoji',
      ...Object.values(FORUM_TEXT_STYLE_ATTRS),
      ...TABLE_ALLOWED_ATTRS,
    ],
    ADD_URI_SAFE_ATTR: [
      'data-forum-emoji',
      ...Object.values(FORUM_TEXT_STYLE_ATTRS),
      ...TABLE_ALLOWED_ATTRS,
    ],
    FORBID_ATTR: ['style'],
  })
}

function sanitizeTiptapHtml(rawHtml: string): string {
  return DOMPurify.sanitize(rawHtml, {
    ALLOWED_TAGS: BASE_ALLOWED_TAGS,
    ALLOWED_ATTR: [
      'href', 'title', 'target', 'rel',
      'data-forum-link', 'data-forum-mention', 'data-user-id', 'data-label',
      'data-forum-emoji', 'data-emoji-key',
    ],
    ALLOW_DATA_ATTR: false,
    ADD_ATTR: [
      'data-forum-link', 'data-forum-mention', 'data-user-id', 'data-label', 'data-forum-emoji', 'data-emoji-key',
      FORUM_TEXT_STYLE_MARKER,
      ...Object.values(FORUM_TEXT_STYLE_ATTRS),
      ...TABLE_ALLOWED_ATTRS,
    ],
    ADD_URI_SAFE_ATTR: ['data-label', 'data-emoji-key', ...TABLE_ALLOWED_ATTRS],
    FORBID_ATTR: ['style'],
  })
}

// =============== 阅读模式：全文解析并按 bodyBlocks 确认插入点 ===============

export type ForumReadingLeafSegment =
  | {kind: 'html'; html: string}
  | {kind: 'resource'; resourceId: number; state: ForumBlockState; resource?: ForumResource}

export type ForumReadingSegment =
  | ForumReadingLeafSegment
  | {kind: 'columns'; leftRatio: number; columns: [ForumReadingLeafSegment[], ForumReadingLeafSegment[]]}

export function buildForumReadingSegments(
  body: string,
  bodyBlocks: ForumBodyBlock[] | undefined,
  resources: ForumResource[] | undefined,
  mentions?: ForumMentionUser[],
  currentUserId?: number,
  allowTextStyle = false,
): ForumReadingSegment[] {
  const resourceMap = new Map<number, ForumResource>()
  for (const item of resources ?? []) {
    resourceMap.set(item.id, item)
  }

  const confirmedBlocks = (bodyBlocks ?? []).filter((block) => block.type === 'resource')
  const env: Record<string, unknown> = {
    allowTextStyle,
    forumMentionRender: {
      mode: 'reading',
      mentionMap: buildMentionMap(mentions),
      currentUserId,
    } satisfies ForumMentionRenderEnv,
  }
  const tokens = forumMd.parse(body || '', env)

  const segments: ForumReadingSegment[] = []
  let pendingTokens: ForumMarkdownToken[] = []
  let confirmCursor = 0
  let activeColumns: {leftRatio: number; columns: [ForumReadingLeafSegment[], ForumReadingLeafSegment[]]; colIndex: number} | null = null

  const pushLeaf = (leaf: ForumReadingLeafSegment): void => {
    if (activeColumns && activeColumns.colIndex >= 0) {
      activeColumns.columns[activeColumns.colIndex].push(leaf)
    } else {
      segments.push(leaf)
    }
  }

  const flushPending = (): void => {
    if (!pendingTokens.length) return
    const rendered = sanitizeForumHtml(forumMd.renderer.render(pendingTokens, forumMd.options, env))
    if (rendered.trim()) {
      pushLeaf({kind: 'html', html: rendered})
    }
    pendingTokens = []
  }

  for (const token of tokens) {
    if (token.type === 'forum_columns_open') {
      flushPending()
      activeColumns = {
        leftRatio: normalizeForumColumnsLeftRatio((token.meta as {leftRatio?: unknown} | undefined)?.leftRatio),
        columns: [[], []],
        colIndex: -1,
      }
      continue
    }
    if (token.type === 'forum_column_open') {
      flushPending()
      if (activeColumns) {
        activeColumns.colIndex = Number((token.meta as {index?: unknown} | undefined)?.index ?? 0) === 1 ? 1 : 0
      }
      continue
    }
    if (token.type === 'forum_column_close') {
      flushPending()
      if (activeColumns) {
        activeColumns.colIndex = -1
      }
      continue
    }
    if (token.type === 'forum_columns_close') {
      flushPending()
      if (activeColumns) {
        segments.push({
          kind: 'columns',
          leftRatio: activeColumns.leftRatio,
          columns: activeColumns.columns,
        })
        activeColumns = null
      }
      continue
    }
    if (token.type === 'forum_resource_slot') {
      const slotKey = String(token.meta?.key ?? '')
      const parsedId = /^\d+$/.test(slotKey) ? Number(slotKey) : 0
      const expected = confirmedBlocks[confirmCursor]
      if (expected && parsedId > 0 && expected.resourceId === parsedId) {
        flushPending()
        const state = normalizeBlockState(expected.state)
        pushLeaf({
          kind: 'resource',
          resourceId: parsedId,
          state,
          resource: state === 'visible' ? resourceMap.get(parsedId) : undefined,
        })
        confirmCursor += 1
        continue
      }
    }
    pendingTokens.push(token)
  }
  flushPending()

  // 兜底：若服务端确认的 bodyBlocks 中仍有未匹配到的资源块（例如位于嵌套容器内），按序补齐展示，确保不丢失任何资源或下架提示。
  while (confirmCursor < confirmedBlocks.length) {
    const block = confirmedBlocks[confirmCursor]
    confirmCursor += 1
    const resourceId = block.resourceId ?? 0
    const state = normalizeBlockState(block.state)
    segments.push({
      kind: 'resource',
      resourceId,
      state,
      resource: state === 'visible' ? resourceMap.get(resourceId) : undefined,
    })
  }

  return segments
}

function normalizeBlockState(raw?: string): ForumBlockState {
  if (raw === 'takenDown' || raw === 'unavailable') return raw
  return 'visible'
}

// =============== 编辑实时预览：按完整文档解析并映射草稿绑定 ===============

export type ForumPreviewLeafSegment =
  | {kind: 'html'; html: string}
  | {kind: 'slot'; slot: string; bound: boolean}

export type ForumPreviewSegment =
  | ForumPreviewLeafSegment
  | {kind: 'columns'; leftRatio: number; columns: [ForumPreviewLeafSegment[], ForumPreviewLeafSegment[]]}

export function buildForumPreviewSegments(
  markdown: string,
  bindings: ForumDraftBindings,
  mentions?: ForumMentionUser[],
  currentUserId?: number,
  allowTextStyle = false,
): ForumPreviewSegment[] {
  const env: Record<string, unknown> = {
    allowTextStyle,
    forumMentionRender: {
      mode: 'preview',
      mentionMap: buildMentionMap(mentions),
      currentUserId,
    } satisfies ForumMentionRenderEnv,
  }
  const tokens = forumMd.parse(markdown || '', env)
  const segments: ForumPreviewSegment[] = []
  let pendingTokens: ForumMarkdownToken[] = []
  let activeColumns: {leftRatio: number; columns: [ForumPreviewLeafSegment[], ForumPreviewLeafSegment[]]; colIndex: number} | null = null

  const pushLeaf = (leaf: ForumPreviewLeafSegment): void => {
    if (activeColumns && activeColumns.colIndex >= 0) {
      activeColumns.columns[activeColumns.colIndex].push(leaf)
    } else {
      segments.push(leaf)
    }
  }

  const flushPending = (): void => {
    if (!pendingTokens.length) return
    const rendered = sanitizeForumHtml(forumMd.renderer.render(pendingTokens, forumMd.options, env))
    if (rendered.trim()) {
      pushLeaf({kind: 'html', html: rendered})
    }
    pendingTokens = []
  }

  for (const token of tokens) {
    if (token.type === 'forum_columns_open') {
      flushPending()
      activeColumns = {
        leftRatio: normalizeForumColumnsLeftRatio((token.meta as {leftRatio?: unknown} | undefined)?.leftRatio),
        columns: [[], []],
        colIndex: -1,
      }
      continue
    }
    if (token.type === 'forum_column_open') {
      flushPending()
      if (activeColumns) {
        activeColumns.colIndex = Number((token.meta as {index?: unknown} | undefined)?.index ?? 0) === 1 ? 1 : 0
      }
      continue
    }
    if (token.type === 'forum_column_close') {
      flushPending()
      if (activeColumns) {
        activeColumns.colIndex = -1
      }
      continue
    }
    if (token.type === 'forum_columns_close') {
      flushPending()
      if (activeColumns) {
        segments.push({
          kind: 'columns',
          leftRatio: activeColumns.leftRatio,
          columns: activeColumns.columns,
        })
        activeColumns = null
      }
      continue
    }
    if (token.type === 'forum_resource_slot') {
      flushPending()
      const slot = String(token.meta?.key ?? '')
      pushLeaf({
        kind: 'slot',
        slot,
        bound: isSlotBound(slot, bindings),
      })
      continue
    }
    pendingTokens.push(token)
  }
  flushPending()
  return segments
}

export function isNumericResourceSlot(slot: string): boolean {
  return /^\d+$/.test(slot)
}

/** 判断槽位键是否为合法本地图片槽位（image1..imageN，拒绝前导零与越界编号）。 */
export function isImageResourceSlot(slot: string, maxImages = FORUM_HARD_MAX_POST_IMAGES): boolean {
  const match = /^image([1-9]\d*)$/.exec(slot)
  if (!match) return false
  const index = Number(match[1])
  return index >= 1 && index <= maxImages
}

export function isSlotBound(slot: string, bindings: ForumDraftBindings): boolean {
  if (slot === 'video') return Boolean(bindings.video)
  if (slot === 'blueprint') return Boolean(bindings.blueprint)
  if (slot === 'mod') return Boolean(bindings.mod)
  if (slot === 'save') return Boolean(bindings.save)
  if (isImageResourceSlot(slot)) return Boolean(bindings.images[slot])
  if (isNumericResourceSlot(slot)) return Boolean(bindings.remote?.[slot])
  return false
}

export function isTakenDownSlot(slot: string, bindings: ForumDraftBindings): boolean {
  return isNumericResourceSlot(slot) && Boolean(bindings.takenDown?.[slot])
}

/** 生成用于本地草稿箱展示的简短中文资源摘要。 */
export function summarizeDraftResources(bindings: ForumDraftBindings): string {
  const parts: string[] = []
  const imgCount = Object.keys(bindings.images).length
  if (imgCount > 0) parts.push(`${imgCount} 张图片`)
  if (bindings.video) parts.push('1 个视频')
  if (bindings.blueprint) parts.push('1 份蓝图')
  if (bindings.mod) parts.push('1 个模组')
  if (bindings.save) parts.push('1 份存档')
  return parts.join('、')
}

// 说明：提取正文中实际生效的（非代码块内）资源标签键列表，用于发布前核对资源与正文标签的一致性。
export function extractReferencedResourceSlots(markdown: string): string[] {
  const env: Record<string, unknown> = {}
  const tokens = forumMd.parse(markdown || '', env)
  const result: string[] = []
  const walk = (list: ForumMarkdownToken[]): void => {
    for (const token of list) {
      if (token.type === 'forum_resource_slot') {
        const key = String(token.meta?.key ?? '')
        if (key) result.push(key)
      }
      if (token.children?.length) {
        walk(token.children)
      }
    }
  }
  walk(tokens)
  return result
}

// 说明：提取正文中实际生效的（非代码块/行内代码内）去重被提及用户 ID 列表（按首次出现顺序）。
export function extractMentionedUserIds(markdown: string): number[] {
  const env: Record<string, unknown> = {}
  const tokens = forumMd.parse(markdown || '', env)
  const seen = new Set<number>()
  const result: number[] = []
  const walk = (list: ForumMarkdownToken[]): void => {
    for (const token of list) {
      if (token.type === 'forum_mention') {
        const userId = Number((token.meta as {userId?: number} | undefined)?.userId ?? 0)
        if (Number.isSafeInteger(userId) && userId > 0 && !seen.has(userId)) {
          seen.add(userId)
          result.push(userId)
        }
      }
      if (token.children?.length) {
        walk(token.children)
      }
    }
  }
  walk(tokens)
  return result
}

// 说明：统计正文中实际生效的（非代码块/行内代码/转义内）表情出现总次数（同一表情每出现一次计一次，与服务端契约一致）。
export function countForumEmojis(markdown: string): number {
  const env: Record<string, unknown> = {}
  const tokens = forumMd.parse(markdown || '', env)
  let count = 0
  const walk = (list: ForumMarkdownToken[]): void => {
    for (const token of list) {
      if (token.type === 'forum_emoji') {
        count += 1
      }
      if (token.children?.length) {
        walk(token.children)
      }
    }
  }
  walk(tokens)
  return count
}

// 说明：将 Markdown 中的受控提及标记替换为 @昵称 纯文本，用于字数统计等场景。
export function replaceForumMentionsWithPlainText(markdown: string, mentions?: ForumMentionUser[]): string {
  const mentionMap = buildMentionMap(mentions)
  return (markdown || '').replace(/\[\[mention:([1-9]\d*)(?:\|([^\]\r\n]*))?\]\]/g, (_full, rawId: string, rawSnap?: string) => {
    const userId = Number(rawId)
    const mapped = Number.isSafeInteger(userId) ? mentionMap.get(userId) : undefined
    const label = normalizeInlineMentionLabel(mapped?.nickName || decodeMentionSnapshot(rawSnap ?? ''))
    return label ? `@${label}` : ''
  })
}

// =============== TipTap 所见即所得与 Markdown 双向转换 ===============

// 说明：将 Markdown 转为供 TipTap 加载的 HTML；独立行 [[resource:key]] 转为自定义块节点，:::columns 转为双栏容器节点，[[mention:...]] 转为自定义行内提及节点。
export function markdownToTiptapHtml(markdown: string, mentions?: ForumMentionUser[], allowTextStyle = false): string {
  const trimmed = (markdown || '').replace(/\r\n/g, '\n')
  if (!trimmed.trim()) return ''

  const env: Record<string, unknown> = {
    allowTextStyle,
    forumTextStyleMode: 'tiptap',
    forumMentionRender: {
      mode: 'tiptap',
      mentionMap: buildMentionMap(mentions),
    } satisfies ForumMentionRenderEnv,
  }
  const tokens = forumMd.parse(trimmed, env)
  const chunks: string[] = []
  let pending: ForumMarkdownToken[] = []
  let activeColumnChunks: string[] | null = null

  const pushHtml = (html: string): void => {
    if (!html.trim()) return
    if (activeColumnChunks) {
      activeColumnChunks.push(html)
    } else {
      chunks.push(html)
    }
  }

  const flush = (): void => {
    if (!pending.length) return
    pushHtml(sanitizeTiptapHtml(forumMd.renderer.render(pending, forumMd.options, env)))
    pending = []
  }

  for (const token of tokens) {
    if (token.type === 'forum_columns_open') {
      flush()
      const leftRatio = normalizeForumColumnsLeftRatio((token.meta as {leftRatio?: unknown} | undefined)?.leftRatio)
      const ratioAttr = leftRatio !== FORUM_COLUMNS_DEFAULT_LEFT ? ` ${FORUM_COLUMNS_ATTRS.left}="${leftRatio}"` : ''
      chunks.push(`<div ${FORUM_COLUMNS_ATTRS.container}=""${ratioAttr}>`)
      continue
    }
    if (token.type === 'forum_column_open') {
      flush()
      activeColumnChunks = []
      continue
    }
    if (token.type === 'forum_column_close') {
      flush()
      const inner = (activeColumnChunks ?? []).join('\n').trim() || '<p></p>'
      chunks.push(`<div ${FORUM_COLUMNS_ATTRS.column}="">${inner}</div>`)
      activeColumnChunks = null
      continue
    }
    if (token.type === 'forum_columns_close') {
      flush()
      chunks.push('</div>')
      continue
    }
    if (token.type === 'forum_resource_slot') {
      flush()
      const slot = String(token.meta?.key ?? '').replace(/[^A-Za-z0-9_-]/g, '')
      if (slot) {
        pushHtml(`<div data-forum-resource="" data-slot="${slot}"></div>`)
      }
      continue
    }
    pending.push(token)
  }
  flush()
  return chunks.join('\n')
}

// 说明：将 TipTap ProseMirror JSON 文档无损序列化为 CommonMark Markdown；forumResource 节点输出独立行 [[resource:slot]]。
export function tiptapDocToMarkdown(doc: JSONContent | null | undefined, allowTextStyle = false): string {
  if (!doc || !Array.isArray(doc.content)) return ''
  const blocks: string[] = []
  for (const node of doc.content) {
    const serialized = serializeBlockNode(node, 0, allowTextStyle)
    if (serialized !== null) {
      blocks.push(serialized)
    }
  }
  return blocks.join('\n\n').replace(/\n{3,}/g, '\n\n').trimEnd()
}

function serializeBlockNode(node: JSONContent, listDepth: number, allowTextStyle: boolean): string | null {
  switch (node.type) {
    case 'forumColumns': {
      const leftRatio = normalizeForumColumnsLeftRatio(node.attrs?.leftRatio)
      const header = formatForumColumnsOpenToken(leftRatio)
      const cols = (node.content ?? []).slice(0, 2)
      const serializeCol = (col: JSONContent | undefined): string => {
        if (!col?.content?.length) return ''
        const parts: string[] = []
        for (const child of col.content) {
          const serialized = serializeBlockNode(child, 0, allowTextStyle)
          if (serialized !== null) parts.push(serialized)
        }
        return parts.join('\n\n').replace(/\n{3,}/g, '\n\n').trim()
      }
      const leftMd = escapeForumColumnsReservedLines(serializeCol(cols[0]))
      const rightMd = escapeForumColumnsReservedLines(serializeCol(cols[1]))
      const segments: string[] = [header]
      if (leftMd) segments.push(leftMd)
      segments.push(':::column')
      if (rightMd) segments.push(rightMd)
      segments.push(':::')
      return segments.join('\n\n')
    }
    case 'forumResource': {
      const slot = String(node.attrs?.slot ?? '').trim()
      return slot ? `[[resource:${slot}]]` : null
    }
    case 'paragraph': {
      const inline = serializeInlineNodes(node.content, allowTextStyle)
      return inline
    }
    case 'heading': {
      const level = Math.min(6, Math.max(1, Number(node.attrs?.level ?? 2)))
      const inline = serializeInlineNodes(node.content, allowTextStyle)
      return `${'#'.repeat(level)} ${inline}`.trimEnd()
    }
    case 'blockquote': {
      const inner = (node.content ?? [])
        .map((child) => serializeBlockNode(child, listDepth, allowTextStyle))
        .filter((part): part is string => part !== null)
        .join('\n\n')
      return inner
        .split('\n')
        .map((line) => (line ? `> ${line}` : '>'))
        .join('\n')
    }
    case 'bulletList': {
      const indent = '  '.repeat(listDepth)
      return (node.content ?? [])
        .map((item) => serializeListItem(item, `${indent}- `, `${indent}  `, listDepth + 1, allowTextStyle))
        .join('\n')
    }
    case 'orderedList': {
      const indent = '  '.repeat(listDepth)
      const start = Number(node.attrs?.start ?? 1)
      return (node.content ?? [])
        .map((item, idx) => {
          const prefix = `${indent}${start + idx}. `
          const cont = `${indent}${' '.repeat(`${start + idx}. `.length)}`
          return serializeListItem(item, prefix, cont, listDepth + 1, allowTextStyle)
        })
        .join('\n')
    }
    case 'codeBlock': {
      const lang = String(node.attrs?.language ?? '').trim()
      const text = (node.content ?? []).map((child) => child.text ?? '').join('')
      let maxRun = 2
      for (const match of text.matchAll(/`+/g)) {
        if (match[0].length > maxRun) maxRun = match[0].length
      }
      const fence = '`'.repeat(maxRun + 1)
      return `${fence}${lang}\n${text}\n${fence}`
    }
    case 'horizontalRule':
      return '---'
    case 'table':
      return serializeTableNode(node, allowTextStyle)
    default: {
      if (node.content?.length) {
        return serializeInlineNodes(node.content, allowTextStyle)
      }
      return null
    }
  }
}

function serializeTableNode(node: JSONContent, allowTextStyle: boolean): string | null {
  const rows = node.content ?? []
  if (!rows.length) return null

  interface SerializedCell {
    text: string
    style: ForumTableCellStyle
  }

  // 按 colspan/rowspan 展开成矩形网格，同时保留每格的受控背景色与水平/垂直对齐属性。
  const matrix: SerializedCell[][] = []
  rows.forEach((row, rowIndex) => {
    const rowCells = row.content ?? []
    let columnIndex = 0
    for (const cell of rowCells) {
      while (matrix[rowIndex]?.[columnIndex] !== undefined) {
        columnIndex += 1
      }
      const colspan = Math.max(1, Math.min(20, Number(cell.attrs?.colspan ?? 1) || 1))
      const rowspan = Math.max(1, Math.min(100, Number(cell.attrs?.rowspan ?? 1) || 1))
      const rawText = serializeTableCellContent(cell, allowTextStyle)
      const text = escapeForumCellLiteralPrefix(rawText)
      const style = normalizeForumTableCellStyle({
        bg: cell.attrs?.background,
        align: cell.attrs?.textAlign,
        valign: cell.attrs?.verticalAlign,
      })
      for (let r = 0; r < rowspan; r++) {
        const targetRow = rowIndex + r
        if (!matrix[targetRow]) matrix[targetRow] = []
        for (let c = 0; c < colspan; c++) {
          if (matrix[targetRow][columnIndex + c] === undefined) {
            matrix[targetRow][columnIndex + c] = r === 0 && c === 0
              ? {text, style}
              : {text: '', style: {}}
          }
        }
      }
      columnIndex += colspan
    }
  })

  const columnCount = matrix.reduce((max, row) => Math.max(max, row.length), 0)
  if (!columnCount) return null

  const normalized: SerializedCell[][] = matrix.map((row) => {
    const cells = row.slice(0, columnCount)
    while (cells.length < columnCount) cells.push({text: '', style: {}})
    return cells
  })

  // 计算每列主导水平对齐：若全列一致为 center/right，直接用标准 GFM 分隔线表达，避免产生多余 [[cell:...]] 标记。
  const colAligns: ForumTableCellAlign[] = Array.from({length: columnCount}, (_, c) => {
    const first = normalized[0][c].style.align ?? 'left'
    if (first === 'left') return 'left'
    const allMatch = normalized.every((row) => (row[c].style.align ?? 'left') === first)
    return allMatch ? first : 'left'
  })

  const formatCell = (cell: SerializedCell, colIdx: number): string => {
    const token = formatForumCellStyleToken(cell.style, colAligns[colIdx])
    if (!token) return cell.text
    return cell.text ? `${token} ${cell.text}` : token
  }

  const [headerRow, ...bodyRows] = normalized
  const headerLine = `| ${headerRow.map((cell, c) => formatCell(cell, c)).join(' | ')} |`
  const dividerLine = `| ${colAligns.map((align) => (align === 'center' ? ':---:' : align === 'right' ? '---:' : '---')).join(' | ')} |`
  const lines = [
    headerLine,
    dividerLine,
    ...bodyRows.map((row) => `| ${row.map((cell, c) => formatCell(cell, c)).join(' | ')} |`),
  ]

  const metaLine = formatForumTableMetaToken({
    tableWidth: normalizeForumTableWidth(node.attrs?.tableWidth),
    colWidths: normalizeForumTableColWidths(node.attrs?.colWidths, columnCount),
  })
  if (metaLine) {
    lines.unshift(metaLine)
  }
  return lines.join('\n')
}

function serializeTableCellContent(cell: JSONContent, allowTextStyle: boolean): string {
  const parts = (cell.content ?? [])
    .map((block) => {
      if (block.type === 'paragraph' || block.type === 'heading') {
        return serializeInlineNodes(block.content, allowTextStyle)
      }
      return serializeBlockNode(block, 0, allowTextStyle) ?? ''
    })
    .filter((part) => part.length > 0)
  return parts
    .join(' ')
    .replace(/\r?\n/g, ' ')
    .replace(/\|/g, '\\|')
    .trim()
}

function serializeListItem(item: JSONContent, firstPrefix: string, contPrefix: string, nextDepth: number, allowTextStyle: boolean): string {
  const parts = (item.content ?? [])
    .map((child) => serializeBlockNode(child, nextDepth, allowTextStyle))
    .filter((part): part is string => part !== null)
  if (!parts.length) return firstPrefix.trimEnd()
  const lines = parts.join('\n').split('\n')
  return lines
    .map((line, idx) => (idx === 0 ? `${firstPrefix}${line}` : `${contPrefix}${line}`))
    .join('\n')
}

// 职责：在段落内合并相邻同样式节点，外层样式包住内部原有 Markdown 格式。
function serializeInlineNodes(nodes: JSONContent[] | undefined, allowTextStyle: boolean): string {
  if (!nodes?.length) return ''
  if (!allowTextStyle) return nodes.map((node) => serializeInlineNode(node, false)).join('')
  let result = ''
  let activeOpen = ''
  let content = ''
  const flush = (): void => {
    result += content.trim() ? wrapForumTextStyle(activeOpen, content) : content
    content = ''
  }
  for (const node of nodes) {
    // ProseMirror 的换行节点可无 Mark，沿用相邻片段的分组。
    if (node.type === 'hardBreak') {
      content += '  \n'
      continue
    }
    const mark = node.marks?.find((item) => item.type === 'forumTextStyle')
    const open = formatForumTextStyleToken(normalizeForumTextStyle(mark?.attrs ?? {}))
    if (open !== activeOpen) {
      flush()
      activeOpen = open
    }
    content += serializeInlineNode(node, true)
  }
  flush()
  return result
}

function serializeInlineNode(node: JSONContent, allowTextStyle: boolean): string {
    if (node.type === 'hardBreak') return '  \n'
    if (node.type === 'forumMention') {
      const userId = Number(node.attrs?.userId ?? 0)
      const label = String(node.attrs?.label ?? '').trim()
      return formatForumMentionToken(userId, label)
    }
    if (node.type === 'forumEmoji') {
      const key = String(node.attrs?.key ?? '').trim()
      return formatForumEmojiToken(key)
    }
    if (node.type !== 'text') return ''
    let text = node.text ?? ''
    const marks = node.marks ?? []
    const hasCode = marks.some((mark) => mark.type === 'code')

    if (hasCode) {
      let maxRun = 0
      for (const match of text.matchAll(/`+/g)) {
        if (match[0].length > maxRun) maxRun = match[0].length
      }
      const ticks = '`'.repeat(maxRun + 1)
      const needsPad = text.startsWith('`') || text.endsWith('`') || (text.startsWith(' ') && text.endsWith(' ') && text.trim().length > 0)
      text = needsPad ? `${ticks} ${text} ${ticks}` : `${ticks}${text}${ticks}`
    } else {
      if (allowTextStyle) {
        // 让无效、逃逸及超深标签经可视化编辑后继续保持字面文本。
        text = text.replace(/(\\*)\[(?=\[(?:style:|\/style\]\]))/g, (_match, slashes: string) => `${slashes}${slashes}\\[`)
      }
      for (const mark of marks) {
        if (mark.type === 'bold') text = `**${text}**`
        else if (mark.type === 'italic') text = `*${text}*`
        else if (mark.type === 'strike') text = `~~${text}~~`
      }
    }

    const linkMark = marks.find((mark) => mark.type === 'link')
    if (linkMark && linkMark.attrs?.href) {
      const href = String(linkMark.attrs.href).trim()
      if (/^https?:\/\//i.test(href)) {
        text = `[${text}](${href})`
      }
    }
    return text
}

// =============== Thunderstore 链接解析辅助 ===============
// 说明：与服务端 thunderstore.go 保持完全一致：接受 https://thunderstore.io 的包页、/v/{version}/ 版本页和官方下载链接。
const MOD_ID_PATTERN = /^[a-zA-Z0-9_]{1,120}$/
const MOD_VERSION_PATTERN = /^[0-9]+\.[0-9]+\.[0-9]+$/

export function isValidThunderstoreVersion(version: string): boolean {
  return version.length <= 120 && MOD_VERSION_PATTERN.test(version)
}

export function buildThunderstorePackageUrl(namespace: string, packageName: string, version?: string): string {
  const base = `https://thunderstore.io/c/dyson-sphere-program/p/${namespace}/${packageName}/`
  return version ? `${base}v/${version}/` : base
}

export function parseThunderstoreUrl(raw: string): {
  valid: boolean
  url: string
  namespace?: string
  packageName?: string
  version?: string
} {
  const trimmed = raw.trim()
  if (!trimmed) return {valid: false, url: ''}
  try {
    const parsed = new URL(trimmed)
    if (parsed.protocol !== 'https:' || parsed.hostname.toLowerCase() !== 'thunderstore.io' || parsed.username || parsed.password) {
      return {valid: false, url: trimmed}
    }
    const parts = parsed.pathname.replace(/\/+$/, '').split('/').filter(Boolean)
    let namespace = ''
    let packageName = ''
    let version: string | undefined

    // /package/download/{namespace}/{packageName}/{version}
    if (parts.length === 5 && parts[0] === 'package' && parts[1] === 'download') {
      namespace = parts[2]
      packageName = parts[3]
      version = parts[4]
      if (!isValidThunderstoreVersion(version)) {
        return {valid: false, url: trimmed}
      }
    } else if ((parts.length === 5 || parts.length === 7) && parts[0] === 'c' && parts[1] === 'dyson-sphere-program' && parts[2] === 'p') {
      // /c/dyson-sphere-program/p/{namespace}/{packageName} [/v/{version}]
      namespace = parts[3]
      packageName = parts[4]
      if (parts.length === 7) {
        if (parts[5] !== 'v' || !isValidThunderstoreVersion(parts[6])) {
          return {valid: false, url: trimmed}
        }
        version = parts[6]
      }
    } else {
      return {valid: false, url: trimmed}
    }

    if (!MOD_ID_PATTERN.test(namespace) || !MOD_ID_PATTERN.test(packageName)) {
      return {valid: false, url: trimmed}
    }
    return {valid: true, url: trimmed, namespace, packageName, version}
  } catch {
    return {valid: false, url: trimmed}
  }
}
