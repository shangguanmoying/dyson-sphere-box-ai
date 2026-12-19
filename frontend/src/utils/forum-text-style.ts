import type MarkdownIt from 'markdown-it'
import {parseForumMarkdown} from './forum-markdown'

// =============== 正文文字样式协议 v1 ===============
// 说明：色板、字族与 DOM 属性由冻结协议统一约定，默认字族不写入 Markdown。
export const FORUM_POST_MAX_STYLES = 120
export const FORUM_TEXT_COLOR_LABELS = {
  gray: '墨灰', red: '绯红', orange: '熔橙', amber: '琥珀金', green: '翡翠绿',
  teal: '青碧', blue: '星海蓝', purple: '星云紫', pink: '蔷薇粉',
} as const
export const FORUM_TEXT_GRADIENT_LABELS = {
  aurora: '极光蓝青', sunset: '戴森落日', nebula: '星云紫粉',
  emerald: '翡翠极光', gold: '恒星鎏金', prism: '棱镜幻彩',
} as const
export const FORUM_TEXT_BACKGROUND_LABELS = {
  gray: '浅灰底', red: '绯红底', orange: '熔橙底', amber: '琥珀底',
  green: '翡翠底', teal: '青碧底', blue: '星海底', purple: '星云底',
} as const
export const FORUM_TEXT_FONT_LABELS = {
  serif: '优雅宋体', kai: '雅致楷体', fangsong: '档案仿宋', rounded: '圆润幼圆',
  mono: '工程等宽', scifi: '星际科幻', cyber: '赛博朋克', mecha: '机甲重工', pixel: '赛博像素',
} as const

export interface ForumTextStyle {
  color?: keyof typeof FORUM_TEXT_COLOR_LABELS
  gradient?: keyof typeof FORUM_TEXT_GRADIENT_LABELS
  background?: keyof typeof FORUM_TEXT_BACKGROUND_LABELS
  fontFamily?: keyof typeof FORUM_TEXT_FONT_LABELS
}

// undefined 值用于显式清除某个维度，null 用于清除全部维度。
export type ForumTextStyleChange = ForumTextStyle | null

export const FORUM_TEXT_STYLE_ATTRS = {
  color: 'data-forum-color',
  gradient: 'data-forum-gradient',
  background: 'data-forum-bg',
  fontFamily: 'data-forum-font',
} as const
export const FORUM_TEXT_STYLE_MARKER = 'data-forum-text-style'
const STYLE_START = '[[style:'
const STYLE_END = '[[/style]]'
const STYLE_START_PATTERN = /^\[\[style:([a-z]{1,2}=[a-z0-9_-]{1,16}(?:;[a-z]{1,2}=[a-z0-9_-]{1,16}){0,3})\]\]$/
const MAX_OPEN_LENGTH = STYLE_START.length + 4 * 19 + 3 + 2
type MarkdownParser = InstanceType<typeof MarkdownIt>
type StyleToken = ReturnType<MarkdownParser['parse']>[number]
interface StyleTokenMeta extends Record<string, unknown> {
  start: number
  end: number
  attributes?: ForumTextStyle
  effective?: ForumTextStyle
  openStart?: number
  double?: boolean
}

// 职责：统一校验 Markdown 和编辑器收到的属性，并让合法渐变优先。
export function normalizeForumTextStyle(attributes: Partial<Record<keyof ForumTextStyle, unknown>>): ForumTextStyle {
  const {color, gradient, background, fontFamily} = attributes
  const style: ForumTextStyle = {}
  if (isKey(FORUM_TEXT_GRADIENT_LABELS, gradient)) style.gradient = gradient
  else if (isKey(FORUM_TEXT_COLOR_LABELS, color)) style.color = color
  if (isKey(FORUM_TEXT_BACKGROUND_LABELS, background)) style.background = background
  if (isKey(FORUM_TEXT_FONT_LABELS, fontFamily)) style.fontFamily = fontFamily
  return style
}

function isKey<T extends object>(dictionary: T, value: unknown): value is keyof T {
  return typeof value === 'string' && Object.prototype.hasOwnProperty.call(dictionary, value)
}

// 职责：覆盖指定维度，子层指定纯色或渐变时同时替换父层的文字着色。
export function mergeForumTextStyle(base: ForumTextStyle, change: ForumTextStyleChange): ForumTextStyle {
  if (change === null) return {}
  return normalizeForumTextStyle({
    ...base,
    ...(change.color || change.gradient ? {color: undefined, gradient: undefined} : {}),
    ...change,
  })
}

// 使用：序列化起始标签；空样式返回空字符串，供源码编辑和 TipTap 共同使用。
export function formatForumTextStyleToken(style: ForumTextStyle): string {
  const {color, gradient, background, fontFamily} = normalizeForumTextStyle(style)
  const pairs = [
    gradient ? `g=${gradient}` : color ? `c=${color}` : '',
    background ? `bg=${background}` : '',
    fontFamily ? `f=${fontFamily}` : '',
  ].filter(Boolean)
  return pairs.length ? `${STYLE_START}${pairs.join(';')}]]` : ''
}

// 边界：保留源码模式主动插入的空模板。可视化序列化单独清理空内容。
export function wrapForumTextStyle(open: string, content: string): string {
  return open ? `${open}${content}${STYLE_END}` : content
}

// 职责：校验整个起始标签。重复键在未知属性过滤之前拒绝。
export function parseForumTextStyleToken(token: string): ForumTextStyle | undefined {
  const match = STYLE_START_PATTERN.exec(token)
  if (!match || match[0] !== token) return
  const attrs = new Map<string, string>()
  for (const pair of match[1].split(';')) {
    const [key, value] = pair.split('=')
    if (attrs.has(key)) return
    attrs.set(key, value)
  }
  const style = normalizeForumTextStyle({
    color: attrs.get('c'), gradient: attrs.get('g'), background: attrs.get('bg'), fontFamily: attrs.get('f'),
  })
  return formatForumTextStyleToken(style) ? style : undefined
}

// 使用：供阅读 HTML 和 ProseMirror DOM 共享白名单属性。
export function forumTextStyleDOMAttrs(style: ForumTextStyle): Record<string, string> {
  const attrs: Record<string, string> = {}
  for (const name of Object.keys(FORUM_TEXT_STYLE_ATTRS) as (keyof ForumTextStyle)[]) {
    const value = style[name]
    if (value) attrs[FORUM_TEXT_STYLE_ATTRS[name]] = value
  }
  return attrs
}

// 职责：按正文的真实解析节点统计配额，合法空标签同样计入。
export function countForumStyles(markdown: string): number {
  let count = 0
  for (const block of parseForumMarkdown(markdown, {allowTextStyle: true})) {
    for (const token of block.children ?? []) {
      if (token.type === 'forum_text_style_open') count++
    }
  }
  return count
}

// =============== Markdown 行内配对与受控 DOM ===============
// 说明：第一遍由 Markdown 分词处理反引号和转义，第二遍在各行内流配对。
// 边界：样式与其他行内元素可互相包含，交叉边界保留字面量，避免生成交叉 HTML。
export function registerForumTextStyle(md: MarkdownParser): void {
  md.inline.ruler.after('forum_emoji', 'forum_text_style', (state, silent) => {
    if (!state.env?.allowTextStyle) return false
    const start = state.pos
    let end: number
    let attributes: ForumTextStyle | undefined
    if (state.src.startsWith(STYLE_END, start)) {
      end = start + STYLE_END.length
    } else if (state.src.startsWith(STYLE_START, start)) {
      const limit = Math.min(start + MAX_OPEN_LENGTH, state.posMax)
      const candidate = state.src.slice(start, limit)
      const close = candidate.indexOf(']]', STYLE_START.length)
      if (close < 0) return false
      if (/[\[\]\r\n]/.test(candidate.slice(STYLE_START.length, close))) return false
      end = start + close + 2
      attributes = parseForumTextStyleToken(candidate.slice(0, close + 2))
    } else {
      return false
    }
    if (end > state.posMax) return false
    if (!silent) {
      const token = state.push('forum_text_style_literal', '', 0)
      token.content = state.src.slice(start, end)
      token.meta = {start, end, attributes}
    }
    state.pos = end
    return true
  })

  md.core.ruler.after('inline', 'forum_text_style', (state) => {
    if (!state.env?.allowTextStyle) return
    for (const block of state.tokens) {
      if (block.children) pairForumTextStyles(block.children)
    }
  })

  md.renderer.rules.forum_text_style_literal = (tokens, index) => md.utils.escapeHtml(tokens[index].content)
  md.renderer.rules.forum_text_style_open = (tokens, index, _options, env) => {
    const {attributes, effective} = tokens[index].meta as StyleTokenMeta
    if (!attributes || !effective) return ''
    if (env?.forumTextStyleMode === 'tiptap') {
      return renderStyleSpan({[FORUM_TEXT_STYLE_MARKER]: '', ...forumTextStyleDOMAttrs(effective)})
    }
    if (attributes.gradient && attributes.background) {
      return renderStyleSpan({
        class: 'forum-text-style forum-text-style-bg',
        ...forumTextStyleDOMAttrs({...attributes, gradient: undefined}),
      }) + renderStyleSpan({
        class: 'forum-text-style-gradient',
        [FORUM_TEXT_STYLE_ATTRS.gradient]: attributes.gradient,
      })
    }
    return renderStyleSpan({class: 'forum-text-style', ...forumTextStyleDOMAttrs(attributes)})
  }
  md.renderer.rules.forum_text_style_close = (tokens, index, _options, env) => (
    tokens[index].meta?.double && env?.forumTextStyleMode !== 'tiptap' ? '</span></span>' : '</span>'
  )
}

function renderStyleSpan(attrs: Record<string, string>): string {
  return `<span${Object.entries(attrs).map(([key, value]) => ` ${key}="${value}"`).join('')}>`
}

// 说明：链接、强调等容器各自维护起始位置。只让合法起始标签参与配对。
function pairForumTextStyles(tokens: StyleToken[]): void {
  const openings: number[][] = [[]]
  const pairs = new Map<number, number>()
  for (let index = 0; index < tokens.length; index++) {
    const token = tokens[index]
    if (token.nesting === 1) openings.push([])
    if (token.nesting === -1) openings.pop()
    if (token.type !== 'forum_text_style_literal') continue
    const scope = openings[openings.length - 1]
    if (token.meta?.attributes) {
      scope.push(index)
    } else if (token.content === STYLE_END) {
      const start = scope.pop()
      if (start !== undefined) pairs.set(start, index)
    }
  }

  const active: {end: number; style: ForumTextStyle}[] = []
  for (let index = 0; index < tokens.length; index++) {
    if (active[active.length - 1]?.end === index) active.pop()
    const end = pairs.get(index)
    if (end === undefined || active.length >= 2) continue
    const open = tokens[index]
    const openMeta = open.meta as StyleTokenMeta
    const attributes = openMeta.attributes
    if (!attributes) continue
    const effective = mergeForumTextStyle(active[active.length - 1]?.style ?? {}, attributes)
    active.push({end, style: effective})
    open.type = 'forum_text_style_open'
    openMeta.effective = effective
    const close = tokens[end]
    close.type = 'forum_text_style_close'
    const closeMeta = close.meta as StyleTokenMeta
    closeMeta.double = Boolean(attributes.gradient && attributes.background)
    closeMeta.openStart = openMeta.start
  }
}

// 使用：识别完整选中的外壳。嵌套内容保留原文，由可视化序列化负责拍平。
function readForumTextStyleWrapper(markdown: string): {style: ForumTextStyle; content: string} | undefined {
  if (!markdown.startsWith(STYLE_START) || !markdown.endsWith(STYLE_END)) return
  const blocks = parseForumMarkdown(markdown, {allowTextStyle: true})
  if (blocks.length !== 3 || blocks[0].type !== 'paragraph_open') return
  const children = blocks[1].children ?? []
  const open = children[0]
  const close = children[children.length - 1]
  if (open?.type !== 'forum_text_style_open' || close?.type !== 'forum_text_style_close') return
  const openMeta = open.meta as StyleTokenMeta
  const closeMeta = close.meta as StyleTokenMeta
  if (!openMeta.attributes || closeMeta.end !== markdown.length || closeMeta.openStart !== openMeta.start) return
  return {style: openMeta.attributes, content: markdown.slice(openMeta.end, closeMeta.start)}
}

// 职责：定位源码选区与可直接更新的样式外壳，允许光标停在空模板中。
export function forumSourceStyleSelection(markdown: string, start: number, end: number): {
  start: number
  end: number
  content: string
  style: ForumTextStyle
} {
  const selected = markdown.slice(start, end)
  const wrapper = readForumTextStyleWrapper(selected)
  if (wrapper) return {start, end, ...wrapper}

  if (markdown.startsWith(STYLE_END, end)) {
    const openAt = markdown.lastIndexOf(STYLE_START, start)
    if (openAt >= 0 && start - openAt <= MAX_OPEN_LENGTH) {
      const style = parseForumTextStyleToken(markdown.slice(openAt, start))
      if (style) return {start: openAt, end: end + STYLE_END.length, content: selected, style}
    }
  }
  return {start, end, content: selected, style: {}}
}

// 边界：不在源码中制造跨块或代码区样式。选中内容仍保留，空模板将光标放入标签之间。
export function applyForumSourceStyle(
  markdown: string,
  start: number,
  end: number,
  change: ForumTextStyleChange,
): {markdown: string; start: number; end: number} | undefined {
  const selection = forumSourceStyleSelection(markdown, start, end)
  const oldOpen = formatForumTextStyleToken(selection.style)
  const open = formatForumTextStyleToken(mergeForumTextStyle(selection.style, change))
  const replacement = wrapForumTextStyle(open, selection.content)
  const before = markdown.slice(0, selection.start)
  const after = markdown.slice(selection.end)
  const next = before + replacement + after
  if (oldOpen || open) {
    const unwrapped = before + selection.content + after
    const plainCount = countForumStyles(unwrapped)
    if ((oldOpen && countForumStyles(markdown) <= plainCount) || (open && countForumStyles(next) <= plainCount)) return
  }
  const offset = selection.start + open.length
  return {markdown: next, start: offset, end: offset + selection.content.length}
}
