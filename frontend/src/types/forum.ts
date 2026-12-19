import type {
  AuthorCoCreator, AuthorGovernanceTarget, CoCreatorPrivilege, GovernanceCapabilities, MuteStatus,
} from './cocreator'

// =============== 社区论坛类型定义 ===============
// 说明：集中声明论坛分类、帖子、作者档案、我的帖子、配额概览、回复、资源块、草稿绑定、本地草稿与举报参数，严格对齐服务端 forum-api.md 与 Wails 绑定。
// 边界：服务端返回的动态分类与资源状态不做硬编码假设。

export type ForumBodyFormat = 'plain' | 'markdown'

export type ForumPostSort = 'latest' | 'hot' | 'replies'

export type ForumPostStatus = 'published' | 'pending' | 'rejected' | 'hidden'

export type ForumMyPostFilterStatus = 'all' | ForumPostStatus

export type ForumCoverAction = 'keep' | 'replace' | 'remove'

export type ForumPostResourceKind = 'blueprint' | 'save' | 'mod' | 'video'

export type ForumResourceType = 'blueprint' | 'save' | 'mod' | 'image' | 'video'

export type ForumResourceSource = 'upload' | 'inline' | 'thunderstore'

export type ForumBlockState = 'visible' | 'takenDown' | 'unavailable'

export type ForumReportTargetType = 'post' | 'reply' | 'resource'

export type ForumTitleCategory = 'level' | 'achievement' | 'sponsor' | 'official' | 'custom'

export type ForumTitleStyle = 'basic' | 'advanced' | 'rare' | 'sponsor' | 'official'

export type ForumTitleIcon = '' | 'none' | 'star' | 'shield' | 'crown' | 'spark' | 'orbit'

export type ForumTitleOrnamentPosition = '' | 'top-left' | 'top-right' | 'left' | 'right'

export type ForumTitleEquipMode = 'auto' | 'manual'

export interface ForumPostLimits {
  titleMaxChars: number
  bodyMaxChars: number
  maxImages: number
  maxEmojis: number
  maxMentions: number
  maxStyles: number
}

export interface ForumReplyLimits {
  bodyMaxChars: number
  maxImages: number
  maxEmojis: number
  maxMentions: number
}

export interface ForumFileLimits {
  maxImageBytes: number
  maxVideoBytes: number
  maxBlueprintBytes: number
  maxModBytes: number
  maxSaveBytes: number
  maxCoverBytes: number
  maxAuthorBannerBytes: number
  quotaBytes: number
}

export interface ForumLimits {
  post: ForumPostLimits
  reply: ForumReplyLimits
  files: ForumFileLimits
  coCreatorPrivileges?: CoCreatorPrivilege[]
  governanceCapabilities?: GovernanceCapabilities
  muteStatus?: MuteStatus
}

export interface ForumTitleBadge {
  code: string
  name: string
  category: ForumTitleCategory | string
  style: ForumTitleStyle | string
  icon?: ForumTitleIcon | string
  description?: string
  grantedAt?: string
  coverImage?: string
  ornamentImage?: string
  ornamentPosition?: ForumTitleOrnamentPosition | string
}

export interface ForumAuthorLevelSummary {
  level: number
  exp: number
  currentLevelExp: number
  nextLevelExp: number
  titleCode: string
  titleName: string
  isMax: boolean
}

export interface ForumAuthorTitleItem {
  code: string
  name: string
  category: ForumTitleCategory | string
  style: ForumTitleStyle | string
  icon?: ForumTitleIcon | string
  description: string
  grantedAt: string
  coverImage?: string
  ornamentImage?: string
  ornamentPosition?: ForumTitleOrnamentPosition | string
}

export interface ForumExpRuleItem {
  key: string
  label: string
  exp: number
  note: string
}

export interface ForumMyTitleItem {
  code: string
  name: string
  category: ForumTitleCategory | string
  style: ForumTitleStyle | string
  icon?: ForumTitleIcon | string
  description: string
  unlocked: boolean
  equipped: boolean
  grantedAt?: string
  coverImage?: string
  ornamentImage?: string
  ornamentPosition?: ForumTitleOrnamentPosition | string
  progressCurrent: number
  progressTarget: number
  progressUnit?: string
  sort: number
}

export interface ForumMyTitleCenter {
  equipMode: ForumTitleEquipMode | string
  equippedTitleCode: string
  equippedTitle?: ForumTitleBadge | null
  level: ForumAuthorLevelSummary
  expRules: ForumExpRuleItem[]
  items: ForumMyTitleItem[]
}

export interface ForumTitleStylesheet {
  version: string
  css: string
}

export interface ForumCategory {
  id: number
  code: string
  name: string
  sort: number
  enabled: boolean
}

export interface ForumPublicationReview {
  id: number
  status: string
  postId: number
  targetType: string
  targetId: number
  reason?: string
}

export interface ForumPostSummary {
  coverResourceId?: number
  id: number
  category: ForumCategory
  title: string
  isFeatured?: boolean
  featuredAt?: string
  authorId: number
  authorName: string
  authorAvatar?: string
  authorTitle?: ForumTitleBadge | null
  excerpt?: string
  createdAt: string
  replyCount: number
  resourceTypes?: ForumPostResourceKind[]
}

export interface ForumBodyBlock {
  type: 'markdown' | 'resource' | string
  text?: string
  resourceId?: number
  state?: ForumBlockState | string
}

export interface ForumResource {
  id: number
  type: ForumResourceType | string
  source: ForumResourceSource | string
  name: string
  blueprintCode?: string
  size?: number
  sha256?: string
  namespace?: string
  packageName?: string
  version?: string
  url?: string
  contentType?: string
}

export interface ForumMentionUser {
  userId: number
  nickName: string
  avatar?: string
  equippedTitle?: ForumTitleBadge | null
}

export interface ForumMentionCandidate {
  userId: number
  nickName: string
  avatar?: string
  equippedTitle?: ForumTitleBadge | null
  isPostAuthor: boolean
  isParticipant: boolean
}

export interface ForumMentionSearchPage {
  page: number
  pageSize: number
  total: number
  hasMore: boolean
  list: ForumMentionCandidate[]
}

export interface ForumReplyLocation {
  postId: number
  replyId: number
  rootReplyId: number
  page: number
  childPage: number
}

export interface ForumDeleteReplyResult {
  id: number
  postId: number
  rootReplyId: number
}

export interface ForumPostDetail extends ForumPostSummary {
  body: string
  bodyFormat: ForumBodyFormat | string
  bodyBlocks?: ForumBodyBlock[]
  resources: ForumResource[]
  mentions?: ForumMentionUser[]
}

export interface ForumReply {
  id: number
  postId: number
  rootReplyId?: number
  replyToReplyId?: number
  authorId: number
  authorName: string
  authorAvatar?: string
  authorTitle?: ForumTitleBadge | null
  createdAt: string
  body: string
  bodyFormat: ForumBodyFormat | string
  bodyBlocks?: ForumBodyBlock[]
  resources: ForumResource[]
  mentions?: ForumMentionUser[]
  subReplyCount?: number
  subReplies?: ForumReply[]
  review?: ForumPublicationReview
}

export interface ForumAuthorStats {
  postCount: number
  replyCount: number
  resourceCount: number
}

export interface ForumAuthorProfile {
  authorId: number
  nickName: string
  avatar: string
  banner?: string
  joinedAt: string
  stats: ForumAuthorStats
  equippedTitle?: ForumTitleBadge | null
  level?: ForumAuthorLevelSummary | null
  titles?: ForumAuthorTitleItem[]
  coCreator?: AuthorCoCreator
  governanceTarget?: AuthorGovernanceTarget
}

export interface ForumMyPostSummary extends ForumPostSummary {
  status: ForumPostStatus | string
  review?: ForumPublicationReview
  reviewReason?: string
  moderationReason?: string
  storageBytes: number
  updatedAt: string
  canEdit: boolean
  canDelete: boolean
}

export interface ForumMyPostDetail extends ForumMyPostSummary {
  body: string
  bodyFormat: ForumBodyFormat | string
  bodyBlocks?: ForumBodyBlock[]
  resources: ForumResource[]
  mentions?: ForumMentionUser[]
}

export interface ForumMyQuota {
  usedBytes: number
  limitBytes: number
}

export interface ForumMyPostCounts {
  all: number
  published: number
  pending: number
  rejected: number
  hidden: number
}

export interface ForumMyOverview {
  quota: ForumMyQuota
  postCounts: ForumMyPostCounts
}

export interface ForumUpdatePostResult {
  id: number
  status: ForumPostStatus | string
  review?: ForumPublicationReview
}

/** 已验证会话反查到的公开帖子位置，短码大小写保持不变。 */
export interface ForumShareResolveResult {
  readonly shareCode: string
  readonly postId: number
  readonly authorUsername: string
}

/** 服务端签发的规范短链及可直接复制的分享文案。 */
export interface ForumPostShareResult extends ForumShareResolveResult {
  readonly sharePath: string
  readonly shareUrl: string
  readonly title: string
  readonly categoryName: string
  readonly copyText: string
}

export interface ForumPage<T> {
  page: number
  pageSize: number
  total: number
  list: T[]
}

export interface ForumSelectedLocalFile {
  path: string
  name: string
  size: number
  ext: string
  contentType: string
  previewUrl?: string
  previewToken?: string
}

export interface ForumBlueprintDraft {
  mode: 'file' | 'inline'
  name: string
  file?: ForumSelectedLocalFile
  blueprintCode?: string
}

export interface ForumModDraft {
  mode: 'file' | 'thunderstore'
  label: string
  file?: ForumSelectedLocalFile
  namespace?: string
  packageName?: string
  version?: string
  url?: string
}

export interface ForumTakenDownBinding {
  resourceId: number
  state: ForumBlockState
}

export interface ForumDraftBindings {
  /** key 为 image1..image32（本次新上传的本地图片） */
  images: Record<string, ForumSelectedLocalFile>
  video: ForumSelectedLocalFile | null
  blueprint: ForumBlueprintDraft | null
  mod: ForumModDraft | null
  save: ForumSelectedLocalFile | null
  /** 编辑已有帖子时，key 为服务端数字资源 ID 字符串（如 "412"），保留即免重传 */
  remote?: Record<string, ForumResource>
  /** 编辑已有帖子时，已被版务下架/不可用的历史资源块占位，提交前需从正文移除 */
  takenDown?: Record<string, ForumTakenDownBinding>
}

export interface ForumLocalDraftSummary {
  id: number
  categoryId: number
  title: string
  excerpt: string
  hasCover: boolean
  resourceSummary: string
  updatedAt: string
}

export interface ForumLocalDraftDetail {
  id: number
  categoryId: number
  title: string
  body: string
  coverJpeg?: string
  bindingsJson: string
  missingFiles: string[]
  updatedAt: string
}

/** 从论坛模组卡跳转到模组市场时的定位目标 */
export interface PendingForumModTarget {
  namespace: string
  packageName: string
  version?: string
  url?: string
}

export interface ForumReportTarget {
  targetType: ForumReportTargetType
  targetId: number
  title: string
}
