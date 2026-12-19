import type MarkdownIt from 'markdown-it'

// =============== 社区论坛正文双栏排版协议与解析注册 ===============
// 职责：
// 1. 定义正文双栏块（:::columns / :::columns[60:40] / :::column / :::）的受控比例范围与规范化/序列化工具；
// 2. 向 markdown-it 注册块级解析规则，在不改动服务端的前提下兼容栏内独立行 [[resource:...]]、标题、列表、表格、代码与文字样式；
// 3. 禁止嵌套分栏，并在扫描栏边界时自动跳过栏内围栏代码块，避免代码示例里的 ::: 误截断分栏。
// 使用：由 forum-markdown.ts 在解析器初始化时调用 registerForumColumns(md)，并供 TipTap 扩展与序列化共用规范函数。
// 边界：严格限制左右比例为 25..75 整数且之和为 100；未闭合的 :::columns 回退为普通文本不吞噬后续正文。

export const FORUM_COLUMNS_MIN_LEFT = 25
export const FORUM_COLUMNS_MAX_LEFT = 75
export const FORUM_COLUMNS_DEFAULT_LEFT = 50
export const FORUM_COLUMNS_PRESETS = [50, 60, 40, 70, 30] as const

export const FORUM_COLUMNS_ATTRS = {
  container: 'data-forum-columns',
  left: 'data-columns-left',
  column: 'data-forum-column',
} as const

const COLUMNS_OPEN_RE = /^:::columns(?:\[(\d{2}):(\d{2})\])?$/
const COLUMN_DIVIDER_RE = /^:::column$/
const COLUMNS_CLOSE_RE = /^:::$/
const FENCE_MARKER_RE = /^\s{0,3}(`{3,}|~{3,})/

/** 将任意左栏占比值归一化为 25..75 整数；缺省、空串或无效值回退默认 50。 */
export function normalizeForumColumnsLeftRatio(raw: unknown): number {
  if (raw === null || raw === undefined || typeof raw === 'boolean') {
    return FORUM_COLUMNS_DEFAULT_LEFT
  }
  if (typeof raw === 'string' && raw.trim() === '') {
    return FORUM_COLUMNS_DEFAULT_LEFT
  }
  const num = typeof raw === 'number' ? raw : Number(raw)
  if (!Number.isFinite(num)) return FORUM_COLUMNS_DEFAULT_LEFT
  const rounded = Math.round(num)
  if (rounded < FORUM_COLUMNS_MIN_LEFT || rounded > FORUM_COLUMNS_MAX_LEFT) {
    return Math.min(FORUM_COLUMNS_MAX_LEFT, Math.max(FORUM_COLUMNS_MIN_LEFT, rounded))
  }
  return rounded
}

/** 解析双栏起始标记行；合法时返回左栏占比（25..75），否则返回 null。 */
export function parseForumColumnsOpenLine(line: string): number | null {
  const match = COLUMNS_OPEN_RE.exec(line.trim())
  if (!match) return null
  if (!match[1] || !match[2]) return FORUM_COLUMNS_DEFAULT_LEFT
  const left = Number(match[1])
  const right = Number(match[2])
  if (
    !Number.isInteger(left)
    || !Number.isInteger(right)
    || left < FORUM_COLUMNS_MIN_LEFT
    || left > FORUM_COLUMNS_MAX_LEFT
    || left + right !== 100
  ) {
    return null
  }
  return left
}

/** 序列化双栏起始标记行；默认 50:50 时省略比例后缀以保持源码整洁。 */
export function formatForumColumnsOpenToken(leftRatio?: number): string {
  const left = normalizeForumColumnsLeftRatio(leftRatio)
  if (left === FORUM_COLUMNS_DEFAULT_LEFT) return ':::columns'
  return `:::columns[${left}:${100 - left}]`
}

/** 转义栏内非代码块中零缩进的保留分栏标记行（:::/:::column/:::columns），防止正文文本提前截断双栏块。 */
export function escapeForumColumnsReservedLines(markdown: string): string {
  if (!markdown || !markdown.includes(':::')) return markdown
  const lines = markdown.split('\n')
  let activeFenceChar = ''
  let activeFenceLen = 0
  let changed = false

  for (let i = 0; i < lines.length; i++) {
    const rawLine = lines[i].replace(/\r$/, '')
    const fenceMatch = FENCE_MARKER_RE.exec(rawLine)
    if (fenceMatch) {
      const marker = fenceMatch[1]
      const ch = marker[0]
      if (!activeFenceChar) {
        activeFenceChar = ch
        activeFenceLen = marker.length
      } else if (ch === activeFenceChar && marker.length >= activeFenceLen && /^\s*$/.test(rawLine.slice(fenceMatch[0].length))) {
        activeFenceChar = ''
        activeFenceLen = 0
      }
      continue
    }
    if (activeFenceChar) continue

    if (COLUMNS_CLOSE_RE.test(rawLine) || COLUMN_DIVIDER_RE.test(rawLine) || COLUMNS_OPEN_RE.test(rawLine)) {
      lines[i] = `\\${lines[i]}`
      changed = true
    }
  }
  return changed ? lines.join('\n') : markdown
}

/** 向 markdown-it 实例注册正文双栏排版块解析规则。 */
export function registerForumColumns(md: InstanceType<typeof MarkdownIt>): void {
  md.block.ruler.before(
    'html_block',
    'forum_columns',
    (state, startLine, endLine, silent) => {
      // 仅允许顶层零缩进出现，天然禁止双栏内部再嵌套双栏。
      if (state.parentType !== 'root' || state.tShift[startLine] !== 0 || state.sCount[startLine] !== 0) {
        return false
      }

      const openLine = state.src.slice(state.bMarks[startLine], state.eMarks[startLine]).replace(/\r$/, '')
      const leftRatio = parseForumColumnsOpenLine(openLine)
      if (leftRatio === null) {
        return false
      }

      let dividerLine = -1
      let closeLine = -1
      let activeFenceChar = ''
      let activeFenceLen = 0

      for (let lineNum = startLine + 1; lineNum < endLine; lineNum++) {
        const rawLine = state.src.slice(state.bMarks[lineNum], state.eMarks[lineNum]).replace(/\r$/, '')
        const fenceMatch = FENCE_MARKER_RE.exec(rawLine)
        if (fenceMatch) {
          const marker = fenceMatch[1]
          const ch = marker[0]
          if (!activeFenceChar) {
            activeFenceChar = ch
            activeFenceLen = marker.length
          } else if (ch === activeFenceChar && marker.length >= activeFenceLen && /^\s*$/.test(rawLine.slice(fenceMatch[0].length))) {
            activeFenceChar = ''
            activeFenceLen = 0
          }
          continue
        }
        if (activeFenceChar) continue

        if (state.tShift[lineNum] === 0 && state.sCount[lineNum] === 0) {
          if (dividerLine < 0 && COLUMN_DIVIDER_RE.test(rawLine)) {
            dividerLine = lineNum
            continue
          }
          if (COLUMNS_CLOSE_RE.test(rawLine)) {
            closeLine = lineNum
            break
          }
        }
      }

      // 未找到闭合 ::: 时放行给普通段落，避免源码输入中途吞掉后文。
      if (closeLine < 0) {
        return false
      }
      if (silent) {
        return true
      }

      const oldParent = state.parentType
      const oldLineMax = state.lineMax

      const containerOpen = state.push('forum_columns_open', 'div', 1)
      containerOpen.block = true
      containerOpen.markup = openLine
      containerOpen.map = [startLine, closeLine + 1]
      containerOpen.meta = {leftRatio}

      // 切换父级上下文为 forum_column：允许栏内独立行 [[resource:...]] 生效，同时阻止嵌套 :::columns。
      state.parentType = 'forum_column' as unknown as typeof state.parentType

      const col0Start = startLine + 1
      const col0End = dividerLine >= 0 ? dividerLine : closeLine
      const col0Open = state.push('forum_column_open', 'div', 1)
      col0Open.block = true
      col0Open.map = [col0Start, col0End]
      col0Open.meta = {index: 0}
      if (col0Start < col0End) {
        state.lineMax = col0End
        state.md.block.tokenize(state, col0Start, col0End)
      }
      const col0Close = state.push('forum_column_close', 'div', -1)
      col0Close.block = true

      const col1Start = dividerLine >= 0 ? dividerLine + 1 : closeLine
      const col1End = closeLine
      const col1Open = state.push('forum_column_open', 'div', 1)
      col1Open.block = true
      col1Open.map = [col1Start, col1End]
      col1Open.meta = {index: 1}
      if (col1Start < col1End) {
        state.lineMax = col1End
        state.md.block.tokenize(state, col1Start, col1End)
      }
      const col1Close = state.push('forum_column_close', 'div', -1)
      col1Close.block = true

      const containerClose = state.push('forum_columns_close', 'div', -1)
      containerClose.block = true
      containerClose.markup = ':::'

      state.parentType = oldParent
      state.lineMax = oldLineMax
      state.line = closeLine + 1
      return true
    },
    {alt: ['paragraph', 'reference', 'blockquote', 'list']},
  )
}
