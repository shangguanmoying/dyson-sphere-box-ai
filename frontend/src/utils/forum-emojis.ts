// =============== 社区论坛本地表情包清单与解析辅助 ===============
// 说明：
// 1. 服务端不存储任何表情包图片或字典，仅校验 [[emoji:<pack>:<id>]] 语法与数量上限；
// 2. 本文件作为桌面客户端唯一权威本地表情清单，涵盖「伊卡洛斯（25 款）」与「黑雾·强袭者（12 款）」两套主题包；
// 3. 所有资源位于 frontend/public/emojis/<pack>/<id>.webp，随 Wails 产物内嵌，离线零延迟加载。
// 边界：未知但语法合法的键（如未来版本新增表情）必须优雅回退为 [表情]，绝不拼出未登记的图片路径。

export type ForumEmojiPackKey = 'icarus' | 'darkfog'
export type ForumEmojiGroupKey = 'common' | 'dsp' | 'spicy' | 'guide' | 'aggro' | 'hive'

export interface ForumEmojiItem {
  /** 稳定全局键，格式为 `<pack>:<id>`，对应 Markdown 语法 `[[emoji:<pack>:<id>]]`。 */
  readonly key: string
  /** 所属表情包标识。 */
  readonly pack: ForumEmojiPackKey
  /** 包内稳定标识。 */
  readonly id: string
  /** 中文展示名，用于选择器提示、alt 文本与辅助阅读。 */
  readonly label: string
  /** 选择器分类分组。 */
  readonly group: ForumEmojiGroupKey
  /** 搜索别名关键词（支持中文俗称、情绪词与英文键）。 */
  readonly keywords: readonly string[]
  /** 客户端本地静态资源路径（严格限定在 `/emojis/...` 下）。 */
  readonly src: string
}

export interface ForumEmojiGroupMeta {
  readonly key: 'all' | ForumEmojiGroupKey
  readonly label: string
}

export interface ForumEmojiPackMeta {
  readonly key: ForumEmojiPackKey
  readonly name: string
  readonly iconSrc: string
  readonly groups: readonly ForumEmojiGroupMeta[]
}

// =============== 协议常量（与服务端 forum-api.md 保持完全一致） ===============
export const FORUM_EMOJI_KEY_PATTERN = /^[a-z][a-z0-9_-]{0,23}:[a-z][a-z0-9_-]{0,31}$/
export const FORUM_EMOJI_SAFE_SRC_PATTERN = /^\/emojis\/[a-z][a-z0-9_-]{0,23}\/[a-z][a-z0-9_-]{0,31}\.webp$/
export const FORUM_POST_MAX_EMOJIS = 32
export const FORUM_REPLY_MAX_EMOJIS = 16
export const FORUM_EMOJI_UNKNOWN_FALLBACK = '[表情]'

const RECENT_EMOJIS_STORAGE_KEY = 'dsbox:forum-recent-emojis'
const MAX_RECENT_EMOJIS = 8

export const FORUM_EMOJI_PACKS: readonly ForumEmojiPackMeta[] = [
  {
    key: 'icarus',
    name: '伊卡洛斯',
    iconSrc: '/emojis/icarus/like.webp',
    groups: [
      {key: 'all', label: '全部'},
      {key: 'common', label: '常用'},
      {key: 'dsp', label: '戴森球梗'},
      {key: 'spicy', label: '互怼'},
      {key: 'guide', label: '标记'},
    ],
  },
  {
    key: 'darkfog',
    name: '黑雾',
    iconSrc: '/emojis/darkfog/raid.webp',
    groups: [
      {key: 'all', label: '全部'},
      {key: 'aggro', label: '嘲讽进攻'},
      {key: 'hive', label: '蜂巢日常'},
    ],
  },
]

function defineEmoji(
  pack: ForumEmojiPackKey,
  id: string,
  label: string,
  group: ForumEmojiGroupKey,
  keywords: readonly string[],
): ForumEmojiItem {
  return {
    key: `${pack}:${id}`,
    pack,
    id,
    label,
    group,
    keywords,
    src: `/emojis/${pack}/${id}.webp`,
  }
}

// =============== 客户端本地表情包全量清单（37 款：伊卡洛斯 25 + 黑雾·强袭者 12） ===============
export const FORUM_EMOJI_CATALOG: readonly ForumEmojiItem[] = [
  // ---------- 套系 1：伊卡洛斯（25 款） ----------
  // 常用互动（8 款）
  defineEmoji('icarus', 'like', '点赞', 'common', ['赞', '稳', '好耶', '大拇指', '不错', '支持', 'like']),
  defineEmoji('icarus', 'shock', '震惊', 'common', ['牛逼', '惊了', '大佬', '震撼', '哇', 'shock', 'wow']),
  defineEmoji('icarus', 'confused', '懵了', 'common', ['问号', '疑惑', '不懂', '求助', '啥', '?', 'confused']),
  defineEmoji('icarus', 'salute', '抱拳', 'common', ['谢大佬', '感谢', '膜拜', '致敬', '多谢', 'salute']),
  defineEmoji('icarus', 'laugh', '乐了', 'common', ['笑哭', '哈哈', '绷不住', '笑死', '开心', 'laugh']),
  defineEmoji('icarus', 'sweat', '汗颜', 'common', ['尬住', '无语', '流汗', '尴尬', '翻车', 'sweat']),
  defineEmoji('icarus', 'beg', '求求了', 'common', ['哭唧唧', '求蓝图', '拜托', '求带飞', '委屈', 'beg']),
  defineEmoji('icarus', 'cool', '洒洒水', 'common', ['墨镜', '装杯', '基操', '小场面', '帅', 'cool']),

  // 戴森球名梗（8 款）
  defineEmoji('icarus', 'low_power', '缺电了', 'dsp', ['没电', '寄了', '断电', '累了', '趴了', '电量不足', 'low_power']),
  defineEmoji('icarus', 'spaghetti', '传送带意面', 'dsp', ['意面', '打结', '拉线', '传送带', '乱了', 'spaghetti']),
  defineEmoji('icarus', 'steal_bp', '拿来吧你', 'dsp', ['抄蓝图', '蓝图', '白嫖', '想要', '借走', 'steal_bp']),
  defineEmoji('icarus', 'craft', '手搓肝帝', 'dsp', ['手搓', '肝', '拧螺丝', '修厂', '打工', '扳手', 'craft']),
  defineEmoji('icarus', 'warp', '曲速溜了', 'dsp', ['翘曲', '曲速', '起飞', '告辞', '溜了', '冲', 'warp']),
  defineEmoji('icarus', 'full_power', '满电复活', 'dsp', ['满电', '复活', '充能', '燃料棒', '反物质', 'full_power']),
  defineEmoji('icarus', 'dark_fog', '黑雾警报', 'dsp', ['警报', '危险', '催更', '警戒', '防御', 'dark_fog']),
  defineEmoji('icarus', 'turtle', '龟龟伊卡洛斯', 'dsp', ['龟龟', '乌龟', '慢', '摆烂', '佛系', '养老', 'turtle']),

  // 辣味互怼（6 款）
  defineEmoji('icarus', 'smug', '就这？', 'spicy', ['嘲讽', '滑稽', '坏笑', '欠揍', '得意', '轻蔑', 'smug']),
  defineEmoji('icarus', 'disdain', '鄙视', 'spicy', ['嫌弃', '白眼', '看不起', '切', '呵呵', 'disdain']),
  defineEmoji('icarus', 'stomp', '踩在脚底', 'spicy', ['踩', '碾压', '踩扁', '脚底', '暴打', 'stomp']),
  defineEmoji('icarus', 'bonk', '敲头', 'spicy', ['挨打', '给爷爬', '扳手', '邦邦两拳', '教训', 'bonk']),
  defineEmoji('icarus', 'rage', '红温破防', 'spicy', ['红温', '破防', '气死了', '暴怒', '生气', '急了', 'rage']),
  defineEmoji('icarus', 'facepalm', '没眼看', 'spicy', ['捂脸', '无语', '没救了', '叹气', '离谱', 'facepalm']),

  // 发帖标记（3 款）
  defineEmoji('icarus', 'idea', '灵光一闪', 'guide', ['灵感', '主意', '技巧', '灯泡', '太阳', '戴森球', 'idea']),
  defineEmoji('icarus', 'warn', '避坑警告', 'guide', ['警告', '避坑', '注意', '划重点', '提醒', 'warn']),
  defineEmoji('icarus', 'popcorn', '吃瓜围观', 'guide', ['吃瓜', '围观', '看戏', '前排', '搬凳子', 'popcorn']),

  // ---------- 套系 2：黑雾·强袭者（12 款，3×4 满格，纯机械单位） ----------
  // 嘲讽进攻（7 款）
  defineEmoji('darkfog', 'mock', '黑雾嘲笑', 'aggro', ['黑雾', '强袭者', 'raider', '嘲讽', '嘲笑', '菜就多练', '就这', '笑话', 'mock']),
  defineEmoji('darkfog', 'disdain', '高等蔑视', 'aggro', ['黑雾', '强袭者', 'raider', '鄙视', '嫌弃', '无语', '看垃圾', '蔑视', 'disdain']),
  defineEmoji('darkfog', 'stomp', '碾碎踩扁', 'aggro', ['黑雾', '强袭者', 'raider', '踩', '踩在脚底', '碾压', '踏平', '踩扁', 'stomp']),
  defineEmoji('darkfog', 'laser', '激光洗地', 'aggro', ['黑雾', '强袭者', 'raider', '激光', '开炮', '集火', '攻击', '洗地', 'laser']),
  defineEmoji('darkfog', 'raid', '拆家来了', 'aggro', ['黑雾', '强袭者', 'raider', '突袭', '拆家', '冲锋', '进攻', '电网', 'raid']),
  defineEmoji('darkfog', 'threat', '盯上你了', 'aggro', ['黑雾', '强袭者', 'raider', '威胁', '锁定', '准星', '警告', '瞄准', 'threat']),
  defineEmoji('darkfog', 'angry', '黑雾红温', 'aggro', ['黑雾', '强袭者', 'raider', '狂暴', '红温', '破防', '暴怒', '过载', 'angry']),

  // 蜂巢日常（5 款）
  defineEmoji('darkfog', 'lurk', '暗中观察', 'hive', ['黑雾', '强袭者', 'raider', '潜伏', '偷窥', '观察', '蹲点', '阴险', 'lurk']),
  defineEmoji('darkfog', 'farmed', '别刷我了', 'hive', ['黑雾', '强袭者', 'raider', '刷经验', '经验宝宝', '求饶', '白旗', '救命', 'farmed']),
  defineEmoji('darkfog', 'loot', '爆装备了', 'hive', ['黑雾', '强袭者', 'raider', '掉落', '爆装', '黑雾矩阵', '全给你', '发财', 'loot']),
  defineEmoji('darkfog', 'gg', '蜂巢扬了', 'hive', ['黑雾', '强袭者', 'raider', '寄了', '炸了', '清除', '翻车', 'gg', '凉了']),
  defineEmoji('darkfog', 'salute', '反派认可', 'hive', ['黑雾', '强袭者', 'raider', '认可', '致敬', '有点东西', '大佬', 'salute']),
]

const EMOJI_BY_KEY = new Map<string, ForumEmojiItem>(
  FORUM_EMOJI_CATALOG.map((item) => [item.key, item]),
)

// =============== 查询与编码辅助 ===============

/** 校验内部键是否符合服务端与客户端共同约定的 `pack:id` 语法。 */
export function isValidForumEmojiKey(key: string): boolean {
  return FORUM_EMOJI_KEY_PATTERN.test(String(key ?? '').trim())
}

/** 校验表情静态图片地址是否严格落在本地受控 `/emojis/.../*.webp` 目录下。 */
export function isSafeForumEmojiSrc(src: string): boolean {
  return FORUM_EMOJI_SAFE_SRC_PATTERN.test(String(src ?? '').trim())
}

/** 按 `pack:id` 查询客户端本地表情清单项；未收录返回 undefined。 */
export function getForumEmojiByKey(key: string): ForumEmojiItem | undefined {
  return EMOJI_BY_KEY.get(String(key ?? '').trim())
}

/** 构造标准 Markdown 表情短码 `[[emoji:<pack>:<id>]]`；非法键返回空串。 */
export function formatForumEmojiToken(key: string): string {
  const normalized = String(key ?? '').trim()
  return isValidForumEmojiKey(normalized) ? `[[emoji:${normalized}]]` : ''
}

/** 按套系、分组或跨套系关键词检索表情列表（输入关键词时自动跨全部套系匹配）。 */
export function filterForumEmojis(
  query: string,
  pack: ForumEmojiPackKey,
  group: 'all' | ForumEmojiGroupKey = 'all',
): ForumEmojiItem[] {
  const normalizedQuery = query.trim().toLowerCase()
  if (normalizedQuery) {
    return FORUM_EMOJI_CATALOG.filter((item) => (
      item.label.toLowerCase().includes(normalizedQuery)
      || item.key.toLowerCase().includes(normalizedQuery)
      || item.keywords.some((kw) => kw.toLowerCase().includes(normalizedQuery))
    ))
  }
  return FORUM_EMOJI_CATALOG.filter((item) => (
    item.pack === pack && (group === 'all' || item.group === group)
  ))
}

// =============== 最近使用持久化（localStorage） ===============

/** 读取当前客户端记录的最近使用表情列表（自动过滤失效键并去重）。 */
export function loadRecentForumEmojis(): ForumEmojiItem[] {
  if (typeof window === 'undefined') return []
  try {
    const raw = window.localStorage.getItem(RECENT_EMOJIS_STORAGE_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    const seen = new Set<string>()
    const result: ForumEmojiItem[] = []
    for (const item of parsed) {
      if (typeof item !== 'string' || seen.has(item)) continue
      const found = EMOJI_BY_KEY.get(item)
      if (!found) continue
      seen.add(item)
      result.push(found)
      if (result.length >= MAX_RECENT_EMOJIS) break
    }
    return result
  } catch {
    return []
  }
}

/** 将最新选中的表情置顶写入最近使用列表并返回更新后的条目数组。 */
export function recordRecentForumEmoji(key: string): ForumEmojiItem[] {
  const found = EMOJI_BY_KEY.get(String(key ?? '').trim())
  if (!found) return loadRecentForumEmojis()
  const existing = loadRecentForumEmojis().filter((item) => item.key !== found.key)
  const next = [found, ...existing].slice(0, MAX_RECENT_EMOJIS)
  if (typeof window !== 'undefined') {
    try {
      window.localStorage.setItem(RECENT_EMOJIS_STORAGE_KEY, JSON.stringify(next.map((item) => item.key)))
    } catch {
      // 忽略私密模式或配额异常，不影响表情正常插入。
    }
  }
  return next
}
