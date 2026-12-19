// =============== 社区首页类型定义 ===============
// 说明：声明社区首页轮播条目、动作类型与响应结构，严格对齐 /client/community/banners 契约与 Wails 绑定。
// 边界：不定义后台管理表单字段，时间字段统一保持服务端 UTC RFC3339 字符串。

export type CommunityBannerKind = 'news' | 'event' | 'promotion' | 'featured'

export type CommunityBannerActionType = 'post' | 'announcement' | 'activity' | 'url' | 'none'

export interface CommunityBannerAction {
  type: CommunityBannerActionType
  postId?: number
  announcementId?: string
  activitySlug?: string
  url?: string
}

export interface CommunityBannerItem {
  id: number
  kind: CommunityBannerKind
  title: string
  subtitle: string
  imageUrl: string
  publishedAt: string
  startsAt?: string
  endsAt?: string
  action: CommunityBannerAction
}

export interface CommunityBannerListResult {
  serverTime: string
  snapshotAgeMs: number
  nextChangeAt?: string
  items: CommunityBannerItem[]
}
