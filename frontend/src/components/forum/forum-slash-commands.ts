import {
  filterForumEmojis,
  type ForumEmojiItem,
} from '../../utils/forum-emojis'
import {
  FORUM_TEXT_BACKGROUND_LABELS,
  FORUM_TEXT_COLOR_LABELS,
  FORUM_TEXT_FONT_LABELS,
  FORUM_TEXT_GRADIENT_LABELS,
  type ForumTextStyle,
  type ForumTextStyleChange,
} from '../../utils/forum-text-style'

// =============== 社区发帖 `/` 快捷指令清单与直达检索索引 ===============
// 职责：定义发帖工作台 `/` 快捷指令菜单的分组命令、二级子面板入口、颜色/渐变/背景/字族与表情的统一关键词检索排序。
// 使用：由 ForumSlashMenu 消费，空查询时按功能分组展示，输入关键词时合并排序直达命令、样式、字体与表情。
// 边界：纯无副作用静态清单与过滤函数；依赖 forum-emojis 与 forum-text-style 协议表，绝不硬编码越界样式键或表情路径。

export type ForumSlashGroupKey = 'insert' | 'style' | 'block' | 'inline'
export type ForumSlashSubView = 'emoji' | 'style' | 'font'

export type ForumSlashActionId =
  | 'open-emoji'
  | 'open-style'
  | 'open-font'
  | 'clear-style'
  | 'insert-image'
  | 'insert-table'
  | 'insert-columns'
  | 'insert-blueprint'
  | 'insert-mod'
  | 'insert-save'
  | 'insert-video'
  | 'insert-mention'
  | 'insert-link'
  | 'h1'
  | 'h2'
  | 'h3'
  | 'h4'
  | 'bullet-list'
  | 'ordered-list'
  | 'blockquote'
  | 'code-block'
  | 'hr'
  | 'bold'
  | 'italic'
  | 'strike'
  | 'inline-code'

export interface ForumSlashCommandDef {
  readonly id: ForumSlashActionId
  readonly group: ForumSlashGroupKey
  readonly label: string
  readonly hint?: string
  readonly subView?: ForumSlashSubView
  readonly keywords: readonly string[]
}

export type ForumSlashDisplayEntry =
  | {
    readonly key: string
    readonly kind: 'command'
    readonly command: ForumSlashCommandDef
  }
  | {
    readonly key: string
    readonly kind: 'emoji'
    readonly emoji: ForumEmojiItem
  }
  | {
    readonly key: string
    readonly kind: 'style'
    readonly styleKind: 'color' | 'gradient' | 'background'
    readonly tokenKey: string
    readonly label: string
    readonly categoryLabel: string
    readonly change: ForumTextStyleChange
  }
  | {
    readonly key: string
    readonly kind: 'font'
    readonly font: ForumTextStyle['fontFamily']
    readonly label: string
  }

export const FORUM_SLASH_GROUPS: ReadonlyArray<{readonly key: ForumSlashGroupKey; readonly label: string}> = [
  {key: 'insert', label: '快捷插入'},
  {key: 'style', label: '文字样式'},
  {key: 'block', label: '文档结构'},
  {key: 'inline', label: '行内格式'},
]

export const FORUM_SLASH_COMMANDS: readonly ForumSlashCommandDef[] = [
  // ---------- 快捷插入 ----------
  {
    id: 'open-emoji',
    group: 'insert',
    label: '表情',
    subView: 'emoji',
    keywords: ['表情', '表情包', 'biaoqing', 'bq', 'emoji', 'smile', '伊卡洛斯', '黑雾'],
  },
  {
    id: 'insert-image',
    group: 'insert',
    label: '图片',
    keywords: ['图片', '插图', '照片', 'tupian', 'tp', 'image', 'img', 'pic'],
  },
  {
    id: 'insert-table',
    group: 'insert',
    label: '表格',
    hint: '3×3',
    keywords: ['表格', '数据表', '矩阵表', 'biaoge', 'table', 'grid'],
  },
  {
    id: 'insert-columns',
    group: 'insert',
    label: '双栏排版',
    hint: '2栏',
    keywords: ['双栏', '分栏', '两栏', '并排', '左右', '排版', 'shuanglan', 'fenlan', 'sl', 'fl', 'columns', 'col', 'layout'],
  },
  {
    id: 'insert-blueprint',
    group: 'insert',
    label: '蓝图',
    keywords: ['蓝图', '蓝图库', 'lantu', 'lt', 'blueprint', 'bp'],
  },
  {
    id: 'insert-mod',
    group: 'insert',
    label: '模组',
    keywords: ['模组', '插件', 'mozu', 'mz', 'mod', 'thunderstore'],
  },
  {
    id: 'insert-save',
    group: 'insert',
    label: '存档',
    keywords: ['存档', '游戏存档', 'cundang', 'cd', 'save', 'dsv'],
  },
  {
    id: 'insert-video',
    group: 'insert',
    label: '视频',
    keywords: ['视频', '录像', 'shipin', 'sp', 'video', 'mp4'],
  },
  {
    id: 'insert-mention',
    group: 'insert',
    label: '提及用户',
    hint: '@',
    keywords: ['提及', '用户', '人', 'tiji', 'tj', 'mention', 'at', '@'],
  },
  {
    id: 'insert-link',
    group: 'insert',
    label: '插入链接',
    hint: 'URL',
    keywords: ['链接', '超链接', '网址', 'lianjie', 'lj', 'link', 'url'],
  },

  // ---------- 文字样式 ----------
  {
    id: 'open-style',
    group: 'style',
    label: '文字颜色与背景',
    subView: 'style',
    keywords: ['颜色', '字色', '渐变', '背景', '高亮', '底色', '样式', 'yanse', 'ys', 'yangshi', 'color', 'gradient', 'bg', 'highlight', 'style'],
  },
  {
    id: 'open-font',
    group: 'style',
    label: '切换字体',
    subView: 'font',
    keywords: ['字体', '字族', 'ziti', 'zt', 'font', 'family'],
  },
  {
    id: 'clear-style',
    group: 'style',
    label: '清除文字样式',
    keywords: ['清除', '重置', '默认样式', '恢复默认', 'qingchu', 'qc', 'clear', 'reset'],
  },

  // ---------- 文档结构 ----------
  {
    id: 'h1',
    group: 'block',
    label: '一级标题',
    hint: 'H1',
    keywords: ['一级标题', '标题1', '大标题', 'biaoti', 'bt1', 'h1', 'heading1', '#'],
  },
  {
    id: 'h2',
    group: 'block',
    label: '二级标题',
    hint: 'H2',
    keywords: ['二级标题', '标题2', '小标题', 'biaoti', 'bt2', 'h2', 'heading2', '##'],
  },
  {
    id: 'h3',
    group: 'block',
    label: '三级标题',
    hint: 'H3',
    keywords: ['三级标题', '标题3', 'biaoti', 'bt3', 'h3', 'heading3', '###'],
  },
  {
    id: 'h4',
    group: 'block',
    label: '四级标题',
    hint: 'H4',
    keywords: ['四级标题', '标题4', 'biaoti', 'bt4', 'h4', 'heading4', '####'],
  },
  {
    id: 'bullet-list',
    group: 'block',
    label: '无序列表',
    hint: '•',
    keywords: ['无序列表', '项目列表', '列表', 'liebiao', 'ul', 'bullet', 'list', '-'],
  },
  {
    id: 'ordered-list',
    group: 'block',
    label: '有序列表',
    hint: '1.',
    keywords: ['有序列表', '编号列表', '数字列表', 'ol', 'ordered', 'number', '1.'],
  },
  {
    id: 'blockquote',
    group: 'block',
    label: '引用块',
    hint: '>',
    keywords: ['引用', '引用块', '摘录', 'yinyong', 'yy', 'quote', 'blockquote', '>'],
  },
  {
    id: 'code-block',
    group: 'block',
    label: '代码块',
    hint: '```',
    keywords: ['代码块', '代码', '程序', 'daima', 'dm', 'code', 'codeblock', 'pre', '```'],
  },
  {
    id: 'hr',
    group: 'block',
    label: '分割线',
    hint: '---',
    keywords: ['分割线', '分隔线', '横线', 'fengexian', 'fgx', 'hr', 'divider', 'line', '---'],
  },

  // ---------- 行内格式 ----------
  {
    id: 'bold',
    group: 'inline',
    label: '加粗',
    hint: 'B',
    keywords: ['加粗', '粗体', 'jiacu', 'jc', 'bold', 'b'],
  },
  {
    id: 'italic',
    group: 'inline',
    label: '斜体',
    hint: 'I',
    keywords: ['斜体', '倾斜', 'xieti', 'xt', 'italic', 'i'],
  },
  {
    id: 'strike',
    group: 'inline',
    label: '删除线',
    hint: '~~',
    keywords: ['删除线', '划掉', 'shanchuxian', 'scx', 'strike', 'del', '~~'],
  },
  {
    id: 'inline-code',
    group: 'inline',
    label: '行内代码',
    hint: '` `',
    keywords: ['行内代码', '行内', 'hangnei', 'inline', 'code', '`'],
  },
]

// =============== 文字样式与字族直达搜索词典 ===============
const COLOR_ALIASES: Record<keyof typeof FORUM_TEXT_COLOR_LABELS, readonly string[]> = {
  gray: ['墨灰', '灰', '灰色', 'mohui', 'gray', 'grey'],
  red: ['绯红', '红', '红色', 'feihong', 'red', 'hong'],
  orange: ['熔橙', '橙', '橙色', 'rongcheng', 'orange', 'cheng'],
  amber: ['琥珀金', '琥珀', '金', '黄', '黄色', 'hupo', 'amber', 'gold', 'yellow'],
  green: ['翡翠绿', '绿', '绿色', 'feicui', 'green', 'lv'],
  teal: ['青碧', '青', '青色', 'qingbi', 'teal', 'cyan'],
  blue: ['星海蓝', '蓝', '蓝色', 'xinghai', 'blue', 'lan'],
  purple: ['星云紫', '紫', '紫色', 'xingyun', 'purple', 'zi'],
  pink: ['蔷薇粉', '粉', '粉色', 'qiangwei', 'pink', 'fen'],
}

const GRADIENT_ALIASES: Record<keyof typeof FORUM_TEXT_GRADIENT_LABELS, readonly string[]> = {
  aurora: ['极光蓝青', '极光', '渐变', 'jiguang', 'aurora', 'gradient'],
  sunset: ['戴森落日', '落日', '戴森', '渐变', 'luori', 'sunset', 'dyson'],
  nebula: ['星云紫粉', '星云', '渐变', 'xingyun', 'nebula'],
  emerald: ['翡翠极光', '翡翠', '渐变', 'feicui', 'emerald'],
  gold: ['恒星鎏金', '恒星', '鎏金', '渐变', 'liujin', 'gold', 'star'],
  prism: ['棱镜幻彩', '棱镜', '彩虹', '幻彩', '渐变', 'lengjing', 'prism', 'rainbow'],
}

const BACKGROUND_ALIASES: Record<keyof typeof FORUM_TEXT_BACKGROUND_LABELS, readonly string[]> = {
  gray: ['浅灰底', '灰底', '背景', '高亮', 'bg-gray'],
  red: ['绯红底', '红底', '背景', '高亮', 'bg-red'],
  orange: ['熔橙底', '橙底', '背景', '高亮', 'bg-orange'],
  amber: ['琥珀底', '黄底', '背景', '高亮', 'bg-amber'],
  green: ['翡翠底', '绿底', '背景', '高亮', 'bg-green'],
  teal: ['青碧底', '青底', '背景', '高亮', 'bg-teal'],
  blue: ['星海底', '蓝底', '背景', '高亮', 'bg-blue'],
  purple: ['星云底', '紫底', '背景', '高亮', 'bg-purple'],
}

const FONT_ALIASES: Record<keyof typeof FORUM_TEXT_FONT_LABELS, readonly string[]> = {
  serif: ['优雅宋体', '宋体', '衬线', 'songti', 'st', 'serif'],
  kai: ['雅致楷体', '楷体', '楷书', 'kaiti', 'kt', 'kai'],
  fangsong: ['档案仿宋', '仿宋', 'fangsong', 'fs'],
  rounded: ['圆润幼圆', '幼圆', '圆体', 'youyuan', 'rounded'],
  mono: ['工程等宽', '等宽', '代码体', 'dengkuan', 'mono', 'monospace'],
  scifi: ['星际科幻', '科幻', '星际', 'kehuan', 'kh', 'scifi'],
  cyber: ['赛博朋克', '赛博', 'saibo', 'sb', 'cyber', 'cyberpunk'],
  mecha: ['机甲重工', '机甲', '重工', 'jijia', 'jj', 'mecha'],
  pixel: ['赛博像素', '像素', '像素体', 'xiangsu', 'xs', 'pixel'],
}

export const FORUM_SLASH_FONT_GROUPS = [
  {label: '经典文档', options: [undefined, 'serif', 'kai', 'fangsong', 'rounded', 'mono']},
  {label: '未来专题', options: ['scifi', 'cyber', 'mecha', 'pixel']},
] as const

function scoreKeywordMatch(label: string, keywords: readonly string[], queryLower: string): number {
  const lowerLabel = label.toLowerCase()
  if (lowerLabel === queryLower) return 100
  if (lowerLabel.startsWith(queryLower)) return 88
  let best = lowerLabel.includes(queryLower) ? 74 : 0
  for (const kw of keywords) {
    const lowerKw = kw.toLowerCase()
    if (lowerKw === queryLower) {
      best = Math.max(best, 96)
    } else if (lowerKw.startsWith(queryLower)) {
      best = Math.max(best, 80)
    } else if (lowerKw.includes(queryLower)) {
      best = Math.max(best, 64)
    }
  }
  return best
}

// 说明：按输入查询词实时归并排序「指令 + 样式色板 + 字族 + 社区表情」，实现 `/点赞`、`/绯红`、`/赛博` 等一击直达。
export function searchForumSlashEntries(rawQuery: string): ForumSlashDisplayEntry[] {
  const q = rawQuery.trim().toLowerCase()
  if (!q) {
    return FORUM_SLASH_COMMANDS.map((command) => ({
      key: `cmd:${command.id}`,
      kind: 'command',
      command,
    }))
  }

  const scored: Array<{score: number; order: number; entry: ForumSlashDisplayEntry}> = []
  let order = 0

  for (const command of FORUM_SLASH_COMMANDS) {
    const score = scoreKeywordMatch(command.label, command.keywords, q)
    if (score > 0) {
      // 标准指令略微优先，避免输入 `/蓝图` 时把表情「拿来吧你」排在「蓝图」指令前面。
      scored.push({
        score: score + 6,
        order: order++,
        entry: {key: `cmd:${command.id}`, kind: 'command', command},
      })
    }
  }

  // 文字颜色直达
  for (const [colorKey, label] of Object.entries(FORUM_TEXT_COLOR_LABELS) as Array<[keyof typeof FORUM_TEXT_COLOR_LABELS, string]>) {
    const score = scoreKeywordMatch(label, COLOR_ALIASES[colorKey], q)
    if (score > 0) {
      scored.push({
        score,
        order: order++,
        entry: {
          key: `style:color:${colorKey}`,
          kind: 'style',
          styleKind: 'color',
          tokenKey: colorKey,
          label,
          categoryLabel: '字色',
          change: {color: colorKey, gradient: undefined},
        },
      })
    }
  }

  // 渐变文字直达
  for (const [gradientKey, label] of Object.entries(FORUM_TEXT_GRADIENT_LABELS) as Array<[keyof typeof FORUM_TEXT_GRADIENT_LABELS, string]>) {
    const score = scoreKeywordMatch(label, GRADIENT_ALIASES[gradientKey], q)
    if (score > 0) {
      scored.push({
        score,
        order: order++,
        entry: {
          key: `style:gradient:${gradientKey}`,
          kind: 'style',
          styleKind: 'gradient',
          tokenKey: gradientKey,
          label,
          categoryLabel: '渐变',
          change: {gradient: gradientKey, color: undefined},
        },
      })
    }
  }

  // 字体背景直达
  for (const [bgKey, label] of Object.entries(FORUM_TEXT_BACKGROUND_LABELS) as Array<[keyof typeof FORUM_TEXT_BACKGROUND_LABELS, string]>) {
    const score = scoreKeywordMatch(label, BACKGROUND_ALIASES[bgKey], q)
    if (score > 0) {
      scored.push({
        score: score - 2,
        order: order++,
        entry: {
          key: `style:bg:${bgKey}`,
          kind: 'style',
          styleKind: 'background',
          tokenKey: bgKey,
          label,
          categoryLabel: '底色',
          change: {background: bgKey},
        },
      })
    }
  }

  // 字族直达（含默认黑体）
  const defaultFontScore = scoreKeywordMatch('默认黑体', ['默认黑体', '黑体', 'heiti', 'default', 'sans'], q)
  if (defaultFontScore > 0) {
    scored.push({
      score: defaultFontScore,
      order: order++,
      entry: {key: 'font:default', kind: 'font', font: undefined, label: '默认黑体'},
    })
  }
  for (const [fontKey, label] of Object.entries(FORUM_TEXT_FONT_LABELS) as Array<[keyof typeof FORUM_TEXT_FONT_LABELS, string]>) {
    const score = scoreKeywordMatch(label, FONT_ALIASES[fontKey], q)
    if (score > 0) {
      scored.push({
        score,
        order: order++,
        entry: {key: `font:${fontKey}`, kind: 'font', font: fontKey, label},
      })
    }
  }

  // 社区表情直达（最多取 6 项，避免长结果淹没命令）
  const matchedEmojis = filterForumEmojis(q, 'icarus', 'all').slice(0, 6)
  for (const emoji of matchedEmojis) {
    const score = scoreKeywordMatch(emoji.label, emoji.keywords, q)
    scored.push({
      score: Math.max(score, 62),
      order: order++,
      entry: {key: `emoji:${emoji.key}`, kind: 'emoji', emoji},
    })
  }

  scored.sort((a, b) => (b.score - a.score) || (a.order - b.order))
  return scored.slice(0, 14).map((item) => item.entry)
}

// 说明：将标题文本按命中的关键词片段拆分为普通段与高亮段，供命令列表渲染品牌色高亮。
export function splitSlashHighlight(text: string, rawQuery: string): Array<{text: string; matched: boolean}> {
  const kw = rawQuery.trim()
  if (!kw) return [{text, matched: false}]
  const idx = text.toLowerCase().indexOf(kw.toLowerCase())
  if (idx < 0) return [{text, matched: false}]
  const parts: Array<{text: string; matched: boolean}> = []
  if (idx > 0) parts.push({text: text.slice(0, idx), matched: false})
  parts.push({text: text.slice(idx, idx + kw.length), matched: true})
  if (idx + kw.length < text.length) parts.push({text: text.slice(idx + kw.length), matched: false})
  return parts
}
