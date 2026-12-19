// =============== 社区首页展示与地址辅助工具 ===============
// 说明：集中处理轮播公开封面 URL 解析、外链 HTTPS 校验、分类色调映射与紧凑时间格式。
// 边界：不持有响应式状态或网络请求；所有外部链接严格禁止凭据与非 HTTPS 协议。

import type {CommunityBannerActionType, CommunityBannerKind} from '../types/community'
import type {ForumCategory, ForumPostResourceKind} from '../types/forum'

/** 解析轮播公开封面地址：相对路径按当前服务器地址补全，绝对地址仅允许无凭据 HTTPS。 */
export function resolveBannerImageUrl(raw: string | undefined, serverAddress: string, ready: boolean): string {
  const value = raw?.trim() ?? ''
  if (!value || value.startsWith('//') || /[\r\n]/.test(value)) return ''
  if (value.includes('://')) {
    return isSafeExternalHttpsUrl(value) ? value : ''
  }
  if (!ready || !serverAddress.trim()) return ''
  try {
    const base = serverAddress.endsWith('/') ? serverAddress : `${serverAddress}/`
    const resolved = new URL(value, base)
    return ['http:', 'https:'].includes(resolved.protocol) && !resolved.username && !resolved.password
      ? resolved.href
      : ''
  } catch {
    return ''
  }
}

/** 校验轮播外链跳转地址：必须为带主机名、无内嵌凭据的完整 HTTPS URL。 */
export function isSafeExternalHttpsUrl(raw: string | undefined): boolean {
  const value = raw?.trim() ?? ''
  if (!value || value.startsWith('//')) return false
  try {
    const parsed = new URL(value)
    return parsed.protocol === 'https:' && Boolean(parsed.hostname) && !parsed.username && !parsed.password
  } catch {
    return false
  }
}

/** 轮播类型角标文案映射。 */
export function bannerKindLabel(kind: CommunityBannerKind | string): string {
  switch (kind) {
    case 'event':
      return '社区活动'
    case 'promotion':
      return '合作推广'
    case 'featured':
      return '精选推荐'
    default:
      return '版本新闻'
  }
}

/** 轮播点击动作对应的引导按钮文案；none 时返回空串不展示按钮。 */
export function bannerActionLabel(type: CommunityBannerActionType | string): string {
  switch (type) {
    case 'post':
      return '查看帖子'
    case 'announcement':
      return '阅读公告'
    case 'activity':
      return '查看活动'
    case 'url':
      return '浏览器打开'
    default:
      return ''
  }
}

/** 格式化轮播排期或首次启用日期，空值返回空串。 */
export function formatBannerWindow(publishedAt?: string, startsAt?: string, endsAt?: string): string {
  const pad = (n: number): string => String(n).padStart(2, '0')
  const fmtMD = (raw?: string): string => {
    if (!raw) return ''
    const d = new Date(raw)
    if (Number.isNaN(d.getTime())) return ''
    return `${pad(d.getMonth() + 1)}/${pad(d.getDate())}`
  }
  const fmtYMD = (raw?: string): string => {
    if (!raw) return ''
    const d = new Date(raw)
    if (Number.isNaN(d.getTime())) return ''
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
  }
  const start = fmtMD(startsAt)
  const end = fmtMD(endsAt)
  if (start && end) return `${start} — ${end}`
  if (end) return `截至 ${end}`
  if (publishedAt) return fmtYMD(publishedAt)
  return start ? `${start} 起` : ''
}

/** 资源角标展示信息，固定对应 blueprint / save / mod。 */
export function forumResourceBadgeMeta(kind: ForumPostResourceKind | string): {label: string; toneClass: string} | null {
  switch (kind) {
    case 'blueprint':
      return {label: '含蓝图', toneClass: 'is-blueprint'}
    case 'save':
      return {label: '含存档', toneClass: 'is-save'}
    case 'mod':
      return {label: '含模组', toneClass: 'is-mod'}
    default:
      return null
  }
}

const categoryTonePalette = ['tone-brand', 'tone-emerald', 'tone-gold', 'tone-muted'] as const

/** 按论坛分类编码或名称稳定映射竖标色系，与论坛页保持一致。 */
export function communityCategoryToneClass(category?: ForumCategory | null): string {
  if (!category) return 'tone-muted'
  const code = (category.code || '').toLowerCase()
  const name = category.name || ''
  if (code.includes('guide') || name.includes('攻略') || name.includes('教程')) return 'tone-brand'
  if (code.includes('work') || code.includes('show') || name.includes('作品') || name.includes('蓝图')) return 'tone-emerald'
  if (code.includes('chat') || code.includes('talk') || name.includes('闲聊') || name.includes('交流')) return 'tone-muted'
  const index = Math.abs((category.id || 0) + (category.sort || 0)) % categoryTonePalette.length
  return categoryTonePalette[index]
}

/** 为无封面帖子的默认深空排版生成简短英文标号。 */
export function communityCategoryKicker(category?: ForumCategory | null): string {
  const code = (category?.code || '').trim().toUpperCase()
  if (code && /^[A-Z0-9_-]{2,16}$/.test(code)) return code
  const name = category?.name || ''
  if (name.includes('攻略') || name.includes('教程')) return 'GUIDE'
  if (name.includes('作品') || name.includes('蓝图')) return 'SHOWCASE'
  if (name.includes('闲聊') || name.includes('交流')) return 'DISCUSSION'
  return 'COMMUNITY'
}

/** 紧凑自适应时间格式：当天显示「今天 HH:mm」，当年显示「MM/DD HH:mm」，跨年显示「YYYY/MM/DD」。 */
export function formatCompactPostTime(raw: string): string {
  if (!raw) return '—'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return raw
  const now = new Date()
  const pad = (n: number): string => String(n).padStart(2, '0')
  const hm = `${pad(date.getHours())}:${pad(date.getMinutes())}`
  if (date.toDateString() === now.toDateString()) return `今天 ${hm}`
  const md = `${pad(date.getMonth() + 1)}/${pad(date.getDate())}`
  if (date.getFullYear() === now.getFullYear()) return `${md} ${hm}`
  return `${date.getFullYear()}/${md}`
}
