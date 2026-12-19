import type MarkdownIt from 'markdown-it'
import {FORUM_TEXT_BACKGROUND_LABELS} from './forum-text-style'

// =============== 论坛表格增强样式协议 v1 ===============
// 职责：提供表格列宽比例（[[table:...]]）与单元格背景/对齐（[[cell:...]]）的严格白名单校验、序列化及 markdown-it 解析增强。
// 使用：由 forum-markdown.ts 在编辑加载、实时预览与阅读渲染中统一挂载，并在 TipTap 序列化时仅对存在自定义样式的表格/单元格输出标记。
// 边界：绝不输出或放行内联 style 属性；所有色板与对齐值均映射为受控 data-* 属性或 <col width="N%">，标准无样式表格保持 100% 纯 GFM Markdown。

export type ForumTableCellBg = keyof typeof FORUM_TEXT_BACKGROUND_LABELS
export type ForumTableCellAlign = 'left' | 'center' | 'right'
export type ForumTableCellValign = 'top' | 'middle' | 'bottom'

export interface ForumTableCellStyle {
  bg?: ForumTableCellBg
  align?: ForumTableCellAlign
  valign?: ForumTableCellValign
}

export interface ForumTableMeta {
  colWidths?: number[]
  tableWidth?: number
}

export const FORUM_TABLE_CELL_ATTRS = {
  bg: 'data-cell-bg',
  align: 'data-cell-align',
  valign: 'data-cell-valign',
} as const

export const FORUM_TABLE_META_ATTRS = {
  tableWidth: 'data-table-width',
  colWidths: 'data-col-widths',
} as const

export const FORUM_TABLE_MIN_WIDTH_PCT = 40
export const FORUM_TABLE_MAX_WIDTH_PCT = 100
export const FORUM_TABLE_MIN_COL_PCT = 6
export const FORUM_TABLE_MAX_COLS = 20

const TABLE_META_LINE_PATTERN = /^\[\[table:([a-z0-9_,;=]{1,180})\]\]$/
const CELL_PREFIX_PATTERN = /^\[\[cell:([a-z0-9_=;]{1,64})\]\](?: )?/

const ALIGN_TO_SHORT: Record<ForumTableCellAlign, string> = {
  left: 'l',
  center: 'c',
  right: 'r',
}

const SHORT_TO_ALIGN: Record<string, ForumTableCellAlign> = {
  l: 'left',
  c: 'center',
  r: 'right',
  left: 'left',
  center: 'center',
  right: 'right',
}

const VALIGN_TO_SHORT: Record<ForumTableCellValign, string> = {
  top: 't',
  middle: 'm',
  bottom: 'b',
}

const SHORT_TO_VALIGN: Record<string, ForumTableCellValign> = {
  t: 'top',
  m: 'middle',
  b: 'bottom',
  top: 'top',
  middle: 'middle',
  bottom: 'bottom',
}

type MarkdownParser = InstanceType<typeof MarkdownIt>
type MarkdownToken = ReturnType<MarkdownParser['parse']>[number]

function isCellBgKey(value: unknown): value is ForumTableCellBg {
  return typeof value === 'string' && Object.prototype.hasOwnProperty.call(FORUM_TEXT_BACKGROUND_LABELS, value)
}

export function normalizeCellBg(value: unknown): ForumTableCellBg | undefined {
  return isCellBgKey(value) ? value : undefined
}

export function normalizeCellAlign(value: unknown): ForumTableCellAlign | undefined {
  if (typeof value !== 'string') return undefined
  return SHORT_TO_ALIGN[value.trim().toLowerCase()]
}

export function normalizeCellValign(value: unknown): ForumTableCellValign | undefined {
  if (typeof value !== 'string') return undefined
  return SHORT_TO_VALIGN[value.trim().toLowerCase()]
}

export function normalizeForumTableCellStyle(raw: Partial<Record<keyof ForumTableCellStyle, unknown>>): ForumTableCellStyle {
  const style: ForumTableCellStyle = {}
  const bg = normalizeCellBg(raw.bg)
  const align = normalizeCellAlign(raw.align)
  const valign = normalizeCellValign(raw.valign)
  if (bg) style.bg = bg
  if (align) style.align = align
  if (valign) style.valign = valign
  return style
}

// 说明：校验并归一化表格整体宽度百分比（40..99），满宽 100% 省略。
export function normalizeForumTableWidth(raw: unknown): number | undefined {
  const num = typeof raw === 'number' ? raw : typeof raw === 'string' && /^\d{2,3}$/.test(raw.trim()) ? Number(raw.trim()) : NaN
  if (!Number.isFinite(num)) return undefined
  const clamped = Math.round(Math.min(FORUM_TABLE_MAX_WIDTH_PCT, Math.max(FORUM_TABLE_MIN_WIDTH_PCT, num)))
  return clamped < FORUM_TABLE_MAX_WIDTH_PCT ? clamped : undefined
}

// 说明：将任意正权重数组归一化为和严格等于 100 的整数百分比数组，确保每列不低于最小可读占比。
export function normalizeForumTableColWidths(raw: unknown, expectedCols?: number): number[] | undefined {
  let values: number[] = []
  if (Array.isArray(raw)) {
    values = raw.map((item) => Number(item))
  } else if (typeof raw === 'string' && raw.trim()) {
    values = raw.split(',').map((part) => Number(part.trim()))
  } else {
    return undefined
  }
  if (!values.length || values.length > FORUM_TABLE_MAX_COLS) return undefined
  if (expectedCols && values.length !== expectedCols) return undefined
  if (values.some((n) => !Number.isFinite(n) || n <= 0)) return undefined

  const count = values.length
  const minEach = Math.min(FORUM_TABLE_MIN_COL_PCT, Math.floor(100 / count))
  const total = values.reduce((acc, n) => acc + n, 0)
  if (total <= 0) return undefined

  const scaled = values.map((n) => Math.max(minEach, Math.round((n / total) * 100)))
  let sum = scaled.reduce((acc, n) => acc + n, 0)

  // 将四舍五入尾差吸收到最宽（或非最小值）列，保证总和严格为 100。
  while (sum !== 100) {
    if (sum > 100) {
      let bestIdx = -1
      let bestVal = minEach
      for (let i = 0; i < count; i++) {
        if (scaled[i] > bestVal) {
          bestVal = scaled[i]
          bestIdx = i
        }
      }
      if (bestIdx < 0) break
      scaled[bestIdx] -= 1
      sum -= 1
    } else {
      let bestIdx = 0
      for (let i = 1; i < count; i++) {
        if (scaled[i] > scaled[bestIdx]) bestIdx = i
      }
      scaled[bestIdx] += 1
      sum += 1
    }
  }
  return scaled
}

// 说明：判断列宽数组是否已等同于均分列宽（容许整数取整 1% 尾差）。
export function isEqualForumTableColWidths(widths: number[] | null | undefined): boolean {
  if (!widths || widths.length <= 1) return true
  const base = Math.floor(100 / widths.length)
  return widths.every((w) => w >= base && w <= base + 1)
}

export function formatForumTableMetaToken(meta: ForumTableMeta): string {
  const parts: string[] = []
  const tw = normalizeForumTableWidth(meta.tableWidth)
  if (tw !== undefined) parts.push(`tw=${tw}`)
  const cw = normalizeForumTableColWidths(meta.colWidths)
  if (cw && !isEqualForumTableColWidths(cw)) {
    parts.push(`w=${cw.join(',')}`)
  }
  return parts.length ? `[[table:${parts.join(';')}]]` : ''
}

export function parseForumTableMetaToken(line: string): ForumTableMeta | undefined {
  const match = TABLE_META_LINE_PATTERN.exec(line.trim())
  if (!match) return undefined
  const seen = new Set<string>()
  const meta: ForumTableMeta = {}
  for (const pair of match[1].split(';')) {
    const eq = pair.indexOf('=')
    if (eq <= 0) return undefined
    const key = pair.slice(0, eq)
    const val = pair.slice(eq + 1)
    if (!val || seen.has(key)) return undefined
    seen.add(key)
    if (key === 'tw') {
      const tw = normalizeForumTableWidth(val)
      if (tw === undefined) return undefined
      meta.tableWidth = tw
    } else if (key === 'w') {
      const cw = normalizeForumTableColWidths(val)
      if (!cw) return undefined
      meta.colWidths = cw
    } else {
      return undefined
    }
  }
  return meta.tableWidth !== undefined || meta.colWidths !== undefined ? meta : undefined
}

export function formatForumCellStyleToken(style: ForumTableCellStyle, columnAlign?: ForumTableCellAlign): string {
  const normalized = normalizeForumTableCellStyle(style)
  const parts: string[] = []
  if (normalized.bg) parts.push(`bg=${normalized.bg}`)
  // 当单元格水平对齐与所在列 GFM 分隔线对齐一致时省略 a=，保持 Markdown 精简。
  const effectiveColAlign = columnAlign ?? 'left'
  if (normalized.align && normalized.align !== effectiveColAlign) {
    parts.push(`a=${ALIGN_TO_SHORT[normalized.align]}`)
  }
  if (normalized.valign && normalized.valign !== 'top') {
    parts.push(`v=${VALIGN_TO_SHORT[normalized.valign]}`)
  }
  return parts.length ? `[[cell:${parts.join(';')}]]` : ''
}

export function parseForumCellStylePrefix(raw: string): {style: ForumTableCellStyle; rest: string} | undefined {
  const match = CELL_PREFIX_PATTERN.exec(raw)
  if (!match) return undefined
  const seen = new Set<string>()
  const style: ForumTableCellStyle = {}
  for (const pair of match[1].split(';')) {
    const eq = pair.indexOf('=')
    if (eq <= 0) return undefined
    const key = pair.slice(0, eq)
    const val = pair.slice(eq + 1)
    if (!val || seen.has(key)) return undefined
    seen.add(key)
    if (key === 'bg') {
      const bg = normalizeCellBg(val)
      if (!bg) return undefined
      style.bg = bg
    } else if (key === 'a') {
      const align = normalizeCellAlign(val)
      if (!align) return undefined
      style.align = align
    } else if (key === 'v') {
      const valign = normalizeCellValign(val)
      if (!valign) return undefined
      style.valign = valign
    } else {
      return undefined
    }
  }
  if (!style.bg && !style.align && !style.valign) return undefined
  return {style, rest: raw.slice(match[0].length)}
}

// 说明：避免用户在单元格中字面输入 `[[cell:...]]` 在往返序列化后被误解析为单元格样式标记。
export function escapeForumCellLiteralPrefix(text: string): string {
  return text.replace(/^(\\*)\[\[cell:/, (_m, slashes: string) => `${slashes}${slashes}\\[[cell:`)
}

function unescapeForumCellLiteralPrefix(text: string): string {
  return text.replace(/^(\\*)\[\[(?=cell:)/, (_m, slashes: string) => {
    if (!slashes) return '[['
    return `${slashes.slice(0, Math.floor(slashes.length / 2))}[[`
  })
}

function countFirstRowColumns(tokens: MarkdownToken[], tableOpenIdx: number): number {
  let inFirstRow = false
  let cols = 0
  for (let i = tableOpenIdx + 1; i < tokens.length; i++) {
    const t = tokens[i]
    if (t.type === 'table_close') break
    if (t.type === 'tr_open') {
      if (inFirstRow) break
      inFirstRow = true
      continue
    }
    if (t.type === 'tr_close' && inFirstRow) break
    if (inFirstRow && (t.type === 'th_open' || t.type === 'td_open')) {
      cols += 1
    }
  }
  return cols
}

function extractGfmAlignFromStyle(styleAttr: string | null): ForumTableCellAlign | undefined {
  if (!styleAttr) return undefined
  const match = /text-align\s*:\s*(left|center|right)/i.exec(styleAttr)
  if (!match) return undefined
  return normalizeCellAlign(match[1])
}

// =============== markdown-it 表格增强规则注册 ===============
// 说明：
// 1. 块级规则 `forum_table_meta` 识别紧邻表格前方的 `[[table:...]]` 独立行；若后方未接表格则原样还原为普通段落；
// 2. 核心规则 `forum_table_enhance` 将 GFM 原生 `style="text-align:..."` 转为受控 `data-cell-align`（防止被 DOMPurify 禁止 style 清除），
//    并解析单元格前缀 `[[cell:...]]` 为 `data-cell-bg` / `data-cell-align` / `data-cell-valign`，同时注入受控 `<colgroup><col width="N%">`。
export function registerForumTableStyle(md: MarkdownParser): void {
  md.block.ruler.before('table', 'forum_table_meta', (state, startLine, _endLine, silent) => {
    if (state.parentType !== 'root' || state.tShift[startLine] !== 0 || state.sCount[startLine] !== 0) {
      return false
    }
    const line = state.src.slice(state.bMarks[startLine], state.eMarks[startLine]).replace(/\r$/, '')
    const meta = parseForumTableMetaToken(line)
    if (!meta) return false
    if (silent) return true

    const token = state.push('forum_table_meta', '', 0)
    token.block = true
    token.map = [startLine, startLine + 1]
    token.markup = line
    token.meta = {...meta}
    state.line = startLine + 1
    return true
  }, {alt: ['paragraph', 'reference', 'blockquote', 'list']})

  md.core.ruler.push('forum_table_enhance', (state) => {
    const TokenCtor = state.Token
    const src = state.tokens
    const out: MarkdownToken[] = []

    for (let i = 0; i < src.length; i++) {
      const token = src[i]

      // 1. 配对紧邻表格前方的 `[[table:...]]` 元数据行
      if (token.type === 'forum_table_meta') {
        const next = src[i + 1]
        if (next && next.type === 'table_open') {
          const meta = (token.meta ?? {}) as ForumTableMeta
          if (meta.tableWidth !== undefined) {
            next.attrSet(FORUM_TABLE_META_ATTRS.tableWidth, String(meta.tableWidth))
          }
          const colCount = countFirstRowColumns(src, i + 1)
          const widths = meta.colWidths && colCount > 0
            ? normalizeForumTableColWidths(meta.colWidths, colCount)
            : undefined

          out.push(next)
          if (widths && !isEqualForumTableColWidths(widths)) {
            next.attrSet(FORUM_TABLE_META_ATTRS.colWidths, widths.join(','))
            const cgOpen = new TokenCtor('colgroup_open', 'colgroup', 1)
            out.push(cgOpen)
            for (const w of widths) {
              const colToken = new TokenCtor('col', 'col', 0)
              colToken.attrSet('width', `${w}%`)
              out.push(colToken)
            }
            const cgClose = new TokenCtor('colgroup_close', 'colgroup', -1)
            out.push(cgClose)
          }
          i += 1
          continue
        }

        // 后方并非表格：退化为普通字面段落，绝不吞掉用户输入。
        const pOpen = new TokenCtor('paragraph_open', 'p', 1)
        const inline = new TokenCtor('inline', '', 0)
        inline.content = token.markup
        const text = new TokenCtor('text', '', 0)
        text.content = token.markup
        inline.children = [text]
        const pClose = new TokenCtor('paragraph_close', 'p', -1)
        out.push(pOpen, inline, pClose)
        continue
      }

      // 2. 转换 GFM 列对齐 style -> data-cell-align，并解析单元格前缀 `[[cell:...]]`
      if (token.type === 'th_open' || token.type === 'td_open') {
        const rawStyle = token.attrGet('style')
        const gfmAlign = extractGfmAlignFromStyle(typeof rawStyle === 'string' ? rawStyle : null)
        if (token.attrs) {
          token.attrs = token.attrs.filter(([name]) => name !== 'style')
        }
        if (gfmAlign && gfmAlign !== 'left') {
          token.attrSet(FORUM_TABLE_CELL_ATTRS.align, gfmAlign)
        }

        const inlineToken = src[i + 1]
        if (inlineToken && inlineToken.type === 'inline' && inlineToken.children?.length) {
          const first = inlineToken.children[0]
          if (first.type === 'text' && first.content) {
            const parsed = parseForumCellStylePrefix(first.content)
            if (parsed) {
              first.content = parsed.rest
              if (parsed.style.bg) {
                token.attrSet(FORUM_TABLE_CELL_ATTRS.bg, parsed.style.bg)
              }
              if (parsed.style.align) {
                if (parsed.style.align === 'left') {
                  if (token.attrs) {
                    token.attrs = token.attrs.filter(([name]) => name !== FORUM_TABLE_CELL_ATTRS.align)
                  }
                } else {
                  token.attrSet(FORUM_TABLE_CELL_ATTRS.align, parsed.style.align)
                }
              }
              if (parsed.style.valign && parsed.style.valign !== 'top') {
                token.attrSet(FORUM_TABLE_CELL_ATTRS.valign, parsed.style.valign)
              }
            } else if (/^\\+\[\[cell:/.test(first.content)) {
              first.content = unescapeForumCellLiteralPrefix(first.content)
            }
          }
        }
      }

      out.push(token)
    }

    state.tokens = out
  })
}
