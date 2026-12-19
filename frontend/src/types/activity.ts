import {hasScopedActivityRules} from '../utils/activity-css'

// =============== 玩家活动协议与宿主渲染类型 ===============

export type ActivityStatus = 'draft' | 'published' | 'ended' | 'offline'

export interface ActivityPageDTO {
  id: number
  slug: string
  title: string
  subtitle: string
  badge: string
  coverImageUrl: string
  status: ActivityStatus
  effectiveStatus: 'published' | 'ended'
  publicVisible: boolean
  startsAt: string | null
  endsAt: string | null
  publishedAt: string | null
  sanitizedHtml: string
  compiledCss: string
  styleVersion: string
  meta: Record<string, unknown>
}

/** 用全串匹配约束前端路由与 Go 请求使用相同的活动标识。 */
export function isValidActivitySlug(value: unknown): value is string {
  return typeof value === 'string' && /^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$/.test(value)
}

/** 样式注入前校验协议禁用语法与活动作用域。 */
export function isSafeActivityCss(css: string, slug: string): boolean {
  return isValidActivitySlug(slug) && hasScopedActivityRules(css, slug)
}
