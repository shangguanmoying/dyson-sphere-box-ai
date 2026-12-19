import type {JSONContent} from '@tiptap/core'
import type {
  ForumCategory,
  ForumCoverAction,
  ForumDraftBindings,
  ForumMentionUser,
  ForumPostStatus,
  ForumResource,
} from '../../types/forum'

// =============== 发帖编辑器共享类型与大纲提取 ===============
// 说明：集中声明金山文档风发帖工作台使用的视图模式、大纲节点、附件摘要与草稿模型，并提供 TipTap / Markdown 双向标题提取。
// 使用：由 forum-post-editor-view.vue、forum-editor-outline.vue、forum-editor-toolbar.vue 与 forum-editor-inspector.vue 共享。
// 边界：纯类型与无副作用解析函数，不持有响应式状态，不调用 Wails 绑定。

export type DocEditorMode = 'wysiwyg' | 'source'
export type DocWidthMode = 'standard' | 'wide'
export type DocOutlineTab = 'outline' | 'attachments'
export type DocResourceKind = 'image' | 'video' | 'blueprint' | 'mod' | 'save' | 'unknown'

export interface ForumPostDraftModel {
  editingPostId: number
  editingStatus: '' | ForumPostStatus
  editingReviewReason: string
  editingOriginalCategory: ForumCategory | null
  editingOriginalCoverId: number
  coverAction: ForumCoverAction
  bodyFormat: 'markdown' | 'plain'
  plainKeepResources: ForumResource[]
  localDraftId: number
  categoryId: number | null
  title: string
  coverJpeg: string
  croppingCover: boolean
  body: string
  editingMentions?: ForumMentionUser[]
  bindings: ForumDraftBindings
  requestId: string
  submitting: boolean
  savingDraft: boolean
  loadingEditDetail: boolean
  editLoadError: string
  lastError: string
}

export interface DocOutlineHeading {
  /** 稳定节点键（含顺序与级别，避免同名标题冲突） */
  id: string
  /** 标题级别 1..4 */
  level: number
  /** 显示文本 */
  text: string
  /** 在所有标题中的顺序索引，用于精确定位 DOM 标题 */
  index: number
  /** TipTap 文档位置（仅可视化模式可用） */
  pos?: number
  /** Markdown 源码行号（从 0 开始，仅源码模式可用） */
  line?: number
  /** 最近的上级标题索引；无上级时为 null */
  parentIndex: number | null
  /** 是否存在下级子标题，用于渲染折叠三角 */
  hasChildren: boolean
  /** 相对视觉缩进层级（0..3），避免全篇只用 H2/H3 时左侧留白过大 */
  depth: number
}

export interface DocAttachmentItem {
  slot: string
  kind: DocResourceKind
  label: string
  detail: string
  referenced: boolean
  isRemote: boolean
  isTakenDown?: boolean
  previewUrl?: string
}

export interface DocSelectableCategory {
  id: number
  name: string
  code?: string
  sort?: number
  disabledHint?: boolean
}

export interface DocPublishCheckItem {
  key: string
  label: string
  detail: string
  status: 'ok' | 'pending' | 'error'
}

// =============== 标题大纲层级归一化 ===============
// 说明：计算每个标题的父级索引、子级存在性与相对缩进深度，支撑编辑与阅读视图左侧目录树的折叠与导航。
export function buildOutlineTree(
  rawList: Array<{id?: string; level: number; text: string; pos?: number; line?: number}>,
): DocOutlineHeading[] {
  if (!rawList.length) return []

  const minLevel = rawList.reduce((min, item) => Math.min(min, item.level), 4)
  const items: DocOutlineHeading[] = []
  const stack: Array<{index: number; level: number}> = []

  rawList.forEach((raw, index) => {
    const level = Math.min(4, Math.max(1, raw.level))
    while (stack.length > 0 && stack[stack.length - 1].level >= level) {
      stack.pop()
    }
    const parentIndex = stack.length > 0 ? stack[stack.length - 1].index : null
    if (parentIndex !== null) {
      items[parentIndex].hasChildren = true
    }

    const heading: DocOutlineHeading = {
      id: raw.id || `h-${index}-${level}`,
      level,
      text: raw.text.trim() || '未命名标题',
      index,
      pos: raw.pos,
      line: raw.line,
      parentIndex,
      hasChildren: false,
      depth: Math.min(3, Math.max(0, level - minLevel)),
    }
    items.push(heading)
    stack.push({index, level})
  })

  return items
}

// 说明：提取 ProseMirror JSON 节点中的纯文本内容。
function extractJsonNodeText(node: JSONContent | undefined): string {
  if (!node) return ''
  if (node.type === 'forumMention') {
    const label = String(node.attrs?.label ?? '').trim()
    return label ? `@${label}` : ''
  }
  if (typeof node.text === 'string') return node.text
  if (!Array.isArray(node.content)) return ''
  return node.content.map((child) => extractJsonNodeText(child)).join('')
}

// 说明：从 TipTap JSON 文档提取顶层与嵌套标题列表，保留每个标题顺序供左侧目录展示。
export function extractOutlineFromTiptapJson(doc: JSONContent | null | undefined): DocOutlineHeading[] {
  if (!doc || !Array.isArray(doc.content)) return []
  const raw: Array<{level: number; text: string}> = []
  const walk = (nodes: JSONContent[]): void => {
    for (const node of nodes) {
      if (node.type === 'heading') {
        const level = Number(node.attrs?.level ?? 2)
        const text = extractJsonNodeText(node).trim()
        if (text) {
          raw.push({level, text})
        }
      } else if (Array.isArray(node.content)) {
        walk(node.content)
      }
    }
  }
  walk(doc.content)
  return buildOutlineTree(raw)
}

// 说明：直接从 ProseMirror 文档状态提取标题与精确文档 pos，便于点击目录时同步聚焦光标。
export function extractOutlineFromProseMirrorDoc(doc: {
  descendants: (callback: (node: {type: {name: string}; attrs: Record<string, unknown>; textContent: string}, pos: number) => boolean | void) => void
}): DocOutlineHeading[] {
  const raw: Array<{level: number; text: string; pos: number}> = []
  doc.descendants((node, pos) => {
    if (node.type.name === 'heading') {
      const level = Number(node.attrs?.level ?? 2)
      const text = (node.textContent || '').trim()
      if (text) {
        raw.push({level, text, pos})
      }
      return false
    }
    return true
  })
  return buildOutlineTree(raw)
}

// 说明：从 Markdown 源码提取 ATX 标题（#..####），自动跳过围栏代码块内部的注释行。
export function extractOutlineFromMarkdown(markdown: string): DocOutlineHeading[] {
  const lines = (markdown || '').replace(/\r\n/g, '\n').split('\n')
  const raw: Array<{level: number; text: string; line: number}> = []
  let activeFenceChar = ''
  let activeFenceLen = 0

  lines.forEach((line, lineIndex) => {
    const fenceMatch = /^\s{0,3}(`{3,}|~{3,})/.exec(line)
    if (fenceMatch) {
      const marker = fenceMatch[1]
      const ch = marker[0]
      if (!activeFenceChar) {
        activeFenceChar = ch
        activeFenceLen = marker.length
      } else if (ch === activeFenceChar && marker.length >= activeFenceLen && /^\s*$/.test(line.slice(fenceMatch[0].length))) {
        activeFenceChar = ''
        activeFenceLen = 0
      }
      return
    }
    if (activeFenceChar) return

    const headingMatch = /^\s{0,3}(#{1,4})\s+(.+?)\s*#*\s*$/.exec(line)
    if (!headingMatch) return
    const text = headingMatch[2]
      .replace(/\[\[mention:[1-9]\d*(?:\|([^\]\r\n]*))?\]\]/g, (_full, snap?: string) => (snap ? `@${snap}` : ''))
      .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
      .replace(/[*_`~]/g, '')
      .trim()
    if (text) {
      raw.push({
        level: headingMatch[1].length,
        text,
        line: lineIndex,
      })
    }
  })

  return buildOutlineTree(raw)
}

// 说明：根据分类名称或编码映射与论坛列表一致的色调标识类。
const categoryTonePalette = ['tone-brand', 'tone-emerald', 'tone-gold', 'tone-muted'] as const

export function resolveForumCategoryTone(category?: Partial<Pick<ForumCategory, 'id' | 'code' | 'name' | 'sort'>> | null): string {
  if (!category) return 'tone-muted'
  const code = (category.code || '').toLowerCase()
  const name = category.name || ''
  if (code.includes('guide') || name.includes('攻略') || name.includes('教程')) return 'tone-brand'
  if (code.includes('work') || code.includes('show') || name.includes('作品') || name.includes('蓝图')) return 'tone-emerald'
  if (code.includes('chat') || code.includes('talk') || name.includes('闲聊') || name.includes('交流')) return 'tone-muted'
  const index = Math.abs((category.id || 0) + (category.sort || 0)) % categoryTonePalette.length
  return categoryTonePalette[index]
}

// =============== 资源选择器路径与时间格式化 ===============
// 说明：拼接托管资源库根目录与相对路径，保持与操作系统原生分隔符一致；同时提供绝对路径判断、路径归一化与紧凑时间文案。
// 边界：纯字符串与日期计算，不访问文件系统；不得对各路径段执行 trim，避免破坏目录或文件名合法前导空格。
export function isAbsoluteNativePath(rawPath: string | undefined): boolean {
  const trimmed = (rawPath || '').trim()
  if (!trimmed) return false
  return /^[A-Za-z]:[\\/]/.test(trimmed) || trimmed.startsWith('\\\\') || trimmed.startsWith('/')
}

export function joinNativePath(root: string, ...segments: string[]): string {
  const trimmedRoot = (root || '').trim()
  if (!trimmedRoot) return ''
  const sep = trimmedRoot.includes('\\') ? '\\' : '/'
  const cleanRoot = trimmedRoot.replace(/[\\/]+$/, '')
  const normalizedParts = segments
    .flatMap((seg) => (seg || '').split(/[\\/]+/))
    .filter((part) => part.length > 0 && part !== '.')
  if (!normalizedParts.length) return cleanRoot
  return `${cleanRoot}${sep}${normalizedParts.join(sep)}`
}

// 说明：将本地路径转为统一小写正斜杠形式，仅用于选中态回显比对。
export function normalizePathForCompare(rawPath: string | undefined): string {
  return (rawPath || '').trim().replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase()
}

// 说明：将时间字符串格式化为卡片底部使用的紧凑月日（MM/DD）；可选附带时分（MM/DD HH:mm）。
export function formatCompactDate(value: string | undefined, withTime = false): string {
  if (!value) return '--'
  const date = new Date(value)
  if (Number.isNaN(date.getTime()) || date.getFullYear() <= 1) return '--'
  const pad = (n: number): string => String(n).padStart(2, '0')
  const base = `${pad(date.getMonth() + 1)}/${pad(date.getDate())}`
  if (!withTime) return base
  return `${base} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

// 说明：将时间字符串格式化为详情摘要栏使用的完整日期时间（YYYY/MM/DD HH:mm）。
export function formatCompactDateTime(value: string | undefined): string {
  if (!value) return '未知时间'
  const date = new Date(value)
  if (Number.isNaN(date.getTime()) || date.getFullYear() <= 1) return '未知时间'
  const pad = (n: number): string => String(n).padStart(2, '0')
  return `${date.getFullYear()}/${pad(date.getMonth() + 1)}/${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}
