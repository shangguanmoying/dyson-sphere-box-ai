import type {ForumPostSummary} from './forum'

// =============== 作者资料与社区治理枚举 ===============
// 说明：表单选项和输入范围与客户端接口契约一致，可直接作为选择器选项。

export const COCREATOR_DIRECTIONS = [
  {value: 'mod', label: 'Mod 开发'},
  {value: 'tool', label: '工具开发'},
  {value: 'blueprint', label: '蓝图创作'},
  {value: 'guide_i18n', label: '攻略与翻译'},
  {value: 'multiplayer', label: '联机协作'},
  {value: 'content', label: '内容创作'},
  {value: 'other', label: '其他'},
] as const

export const COCREATOR_PRIVILEGES = ['custom_profile', 'skip_review', 'quota_boost'] as const

export const COCREATOR_PROJECT_KINDS = [
  {value: 'mod', label: 'Mod'},
  {value: 'tool', label: '工具'},
  {value: 'website', label: '网站'},
  {value: 'blueprint', label: '蓝图'},
  {value: 'opensource', label: '开源项目'},
  {value: 'i18n', label: '翻译'},
  {value: 'other', label: '其他'},
] as const

export const COCREATOR_SOCIAL_PLATFORMS = [
  {value: 'bilibili', label: '哔哩哔哩'},
  {value: 'youtube', label: 'YouTube'},
  {value: 'douyin', label: '抖音'},
  {value: 'github', label: 'GitHub'},
  {value: 'gitee', label: 'Gitee'},
  {value: 'thunderstore', label: 'Thunderstore'},
  {value: 'website', label: '网站'},
  {value: 'community', label: '社区'},
] as const

export const COCREATOR_ACCENT_THEMES = [
  {value: 'default', label: '默认'},
  {value: 'starlight_gold', label: '星光金'},
  {value: 'aurora_cyan', label: '极光青'},
  {value: 'nebula_violet', label: '星云紫'},
  {value: 'amber_flare', label: '琥珀橙'},
] as const

export const MUTE_DURATION_PRESETS = [
  {value: 3600, label: '1 小时'},
  {value: 86400, label: '24 小时'},
  {value: 604800, label: '7 天'},
  {value: 2592000, label: '30 天'},
  {value: 0, label: '永久'},
] as const

export const COCREATOR_PROFILE_LIMITS = {specialtyTags: 6, projects: 6, socialLinks: 8, pinnedPosts: 2} as const

export type CoCreatorDirection = (typeof COCREATOR_DIRECTIONS)[number]['value']
export type CoCreatorPrivilege = (typeof COCREATOR_PRIVILEGES)[number]
export type CoCreatorProjectKind = (typeof COCREATOR_PROJECT_KINDS)[number]['value']
export type CoCreatorSocialPlatform = (typeof COCREATOR_SOCIAL_PLATFORMS)[number]['value']
export type CoCreatorAccentTheme = (typeof COCREATOR_ACCENT_THEMES)[number]['value']
export type CoCreatorMembershipStatus = 'active' | 'revoked'
export type ForumModerationTargetType = 'post' | 'reply'

// =============== 共创计划及作者主页 ===============

export interface CoCreatorAssignedRole {
  authorityId: number
  authorityName: string
}

export interface CoCreatorMembership {
  status: CoCreatorMembershipStatus | (string & {})
  titleCode: string
  directions: CoCreatorDirection[]
  privileges: CoCreatorPrivilege[]
  assignedRoles: CoCreatorAssignedRole[]
  grantedAt: string
  quotaLimitBytes: number
}

export interface CoCreatorProject {
  kind: CoCreatorProjectKind
  name: string
  url: string
  summary?: string
  repoSlug?: string
  badge?: string
}

export interface CoCreatorSocialLink {
  platform: CoCreatorSocialPlatform
  label: string
  url: string
}

export interface CoCreatorProfile {
  tagline: string
  bio: string
  specialtyTags: string[]
  projects: CoCreatorProject[]
  socialLinks: CoCreatorSocialLink[]
  pinnedPostIds: number[]
  accentTheme: CoCreatorAccentTheme
}

export type UpdateCoCreatorProfileRequest = CoCreatorProfile

export interface CoCreatorState {
  membership: CoCreatorMembership | null
  profile: CoCreatorProfile | null
  governanceCapabilities?: GovernanceCapabilities
  muteStatus?: MuteStatus
}

export interface AuthorCoCreator {
  active: boolean
  directions: CoCreatorDirection[]
  grantedAt: string
  profile: CoCreatorProfile | null
  pinnedPosts: ForumPostSummary[]
}

// =============== 社区治理投影与操作参数 ===============

export interface GovernanceCapabilities {
  canFeaturePost: boolean
  canHideContent: boolean
  canWithdrawReply: boolean
  canMuteUser: boolean
  canBanUser: boolean
}

export interface MuteStatus {
  muted: boolean
  permanent: boolean
  expiresAt?: string
  reason?: string
  actorName?: string
}

export interface UserMutedDetails {
  permanent: boolean
  mutedUntil?: string
  muteReason: string
}

export interface AuthorGovernanceTarget {
  userId: number
  enable: number
  muted: boolean
  permanentMute: boolean
  mutedUntil?: string
  muteReason?: string
  muteActorName?: string
  canMute: boolean
  canBan: boolean
}

export interface UserGovernanceAction {
  id: number
  action: string
  actorId: number
  actorName: string
  authorityId: number
  authorityName?: string
  reason: string
  createdAt: string
  expiresAt?: string
}

export interface UserGovernanceStatus extends AuthorGovernanceTarget {
  muteStatus: MuteStatus
  history: UserGovernanceAction[]
}

// =============== URL 与禁言错误字段 ===============

/** HTTPS 外链须包含有效主机并且不含凭据、空白、控制字符或反斜杠。长度以 UTF-8 字节计。 */
export function isSafeCoCreatorHttpsUrl(raw: string | undefined): boolean {
  if (!raw?.startsWith('https://') || new TextEncoder().encode(raw).length > 512 ||
      /[\p{White_Space}\p{Cc}\uFEFF\\]/u.test(raw)) return false
  const authority = raw.slice('https://'.length).split(/[/?#]/, 1)[0]
  if (!authority || authority.includes('@')) return false
  try {
    const parsed = new URL(raw)
    return parsed.protocol === 'https:' && Boolean(parsed.hostname) && !parsed.username && !parsed.password
  } catch {
    return false
  }
}

/** 解析论坛和反馈的禁言拒绝字段，使 UI 可以同时使用中文提示与截止时间。 */
export function readUserMutedDetails(payload: Record<string, unknown>): UserMutedDetails {
  return {
    permanent: payload.permanent === true,
    mutedUntil: typeof payload.mutedUntil === 'string' ? payload.mutedUntil : undefined,
    muteReason: typeof payload.muteReason === 'string' ? payload.muteReason : '',
  }
}
