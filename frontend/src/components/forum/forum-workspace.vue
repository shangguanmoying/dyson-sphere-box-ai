<script setup lang="ts">
import {
  AlertCircle,
  ArrowUp,
  ChevronDown,
  ChevronUp,
  Clock,
  CornerUpLeft,
  EyeOff,
  FileText,
  Flag,
  LayoutGrid,
  LayoutList,
  ListTree,
  MessageSquare,
  Package,
  Pencil,
  PenLine,
  PenSquare,
  RefreshCw,
  Search,
  Share2,
  Star,
  Trash2,
  Undo2,
  X,
  ZoomIn,
} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {computed, nextTick, onBeforeUnmount, onDeactivated, ref, watch, watchPostEffect} from 'vue'
import ForumMuteBanner from './forum-mute-banner.vue'
import ForumGovernanceModal, {type GovernanceModalIntent} from './forum-governance-modal.vue'
import {useForumModeration} from '../../composables/forum/useForumModeration'
import ForumAuthorView from './forum-author-view.vue'
import ForumBodyRenderer from './forum-body-renderer.vue'
import ForumDetailRecentTabs from './forum-detail-recent-tabs.vue'
import ForumDetailSidebar, {
  type DetailResourceSummaryItem,
  type DetailSectionAnchor,
} from './forum-detail-sidebar.vue'
import ForumDetailToc from './forum-detail-toc.vue'
import ForumEditor from './forum-editor.vue'
import {buildOutlineTree, type DocOutlineHeading} from './forum-editor-types'
import ForumFeaturedBadge from './forum-featured-badge.vue'
import ForumMediaImage from './forum-media-image.vue'
import ForumPostCard from './forum-post-card.vue'
import ForumPostCoverThumb from './forum-post-cover-thumb.vue'
import ForumQuietPostList from './forum-quiet-post-list.vue'
import ForumReplyTransitionList from './forum-reply-transition-list.vue'
import ForumPostEditorView from './forum-post-editor-view.vue'
import ForumReportModal from './forum-report-modal.vue'
import ForumShareCopyButton from './forum-share-copy-button.vue'
import ForumShareModal from './forum-share-modal.vue'
import UserTitleBadge from '../common/user-title-badge.vue'
import ForumTitleDrawer from './forum-title-drawer.vue'
import OrbitalLoader from '../common/orbital-loader.vue'
import PageTransition from '../layout/page-transition.vue'
import type {ForumRecentPostTab} from '../../composables/forum/useForumRecentPosts'
import {useForumState, type ForumEntryMode} from '../../composables/forum/useForumState'
import {accountUser, defaultAvatarUrl, resolveAvatarUrl} from '../../pages/services/account'
import {serverAddressReady, serverEffectiveAddress} from '../../pages/services/server'
import {buildForumMediaUrl} from '../../services/forum'
import type {ForumCategory, ForumMyPostSummary, ForumPostDetail, ForumReply} from '../../types/forum'
import {useForumAuthor} from '../../services/forum-repository'
import {useForumAuthorCover} from '../../composables/forum/useForumAuthorCover'
import {replaceForumMentionsWithPlainText} from '../../utils/forum-markdown'
import {extractForumShareCode} from '../../utils/forum-share'
import {formatFileSize} from '../../utils/format'

// =============== 社区论坛与个人主页共享工作区 ===============
// 说明：按 entry 模式分别承接社区「论坛」与「个人」两个侧边栏子页，共享详情阅读、发帖编辑与作者主页视图。
// 边界：不在页面顶部渲染重复子导航；两个页面通过 KeepAlive 各自保活，并订阅同一论坛仓库。
const props = defineProps<{
  readonly entry: ForumEntryMode
}>()

const listStageRef = ref<HTMLElement | null>(null)
const listScroll = () => listStageRef.value?.querySelector<HTMLElement>('.chronicle-list')
const forum = useForumState(props.entry, () => listScroll()?.scrollTop ?? 0)
const {
  viewMode,
  backButtonLabel,
  showAuthorBack,
  isAuthenticated,
  currentUserId,
  isOwnPostDetail,
  isOwnAuthorProfile,
  categories,
  categoriesLoading,
  enabledCategories,
  selectedCategoryId,
  postsSearch,
  postsOnlyFeatured,
  posts,
  postsTotal,
  postsPage,
  postsPageSize,
  postsLoading,
  postsError,
  pendingPostsUpdate,
  animatePosts,
  animateAuthorPosts,
  animateMyPosts,
  animateReplies,
  animateChildReplies,
  detailRemoved,
  currentPostId,
  recentPosts,
  postDetail,
  detailPrivateMeta,
  detailReviewWaiting,
  detailLoading,
  detailError,
  replies,
  repliesTotal,
  repliesPage,
  repliesPageSize,
  repliesLoading,
  repliesError,
  focusedReplyId,
  childThreads,
  childThreadsRevision,
  mentionLocalParticipants,
  authorProfile,
  authorProfileLoading,
  authorProfileError,
  authorPosts,
  authorPostsTotal,
  authorPostsPage,
  authorPostsPageSize,
  authorPostsLoading,
  authorPostsError,
  authorSearch,
  authorSort,
  authorBannerMutating,
  mySection,
  myStatus,
  mySearch,
  myPosts,
  myPostsTotal,
  myPostsPage,
  myPostsPageSize,
  myPostsLoading,
  myPostsError,
  myOverview,
  myOverviewLoading,
  deletingPostId,
  deletingReplyId,
  localDrafts,
  localDraftsLoading,
  myTitleCenter,
  myTitlesLoading,
  myTitlesError,
  myTitlesUnsupported,
  titleDrawerOpen,
  equippingTitleCode,
  postDraft,
  replyDraft,
  inlineReplyDraft,
  busyResourceAction,
  reportModalOpen,
  reportTarget,
  reportSubmitting,
} = forum

// =============== 广场帖子展示视图切换（列表 / 网格） ===============
// 说明：支持在经典列表流与无外框画廊网格之间即时切换，偏好持久化到本地存储并在重开页面后保持。
// 边界：本地存储不可用时回退默认列表视图；仅影响广场帖子流，不改变搜索、分页和缓存分桶。
type ForumPostsLayoutMode = 'list' | 'grid'

const POSTS_LAYOUT_STORAGE_KEY = 'dsbox.forum.postsLayout'

function readStoredPostsLayout(): ForumPostsLayoutMode {
  try {
    return window.localStorage.getItem(POSTS_LAYOUT_STORAGE_KEY) === 'grid' ? 'grid' : 'list'
  } catch {
    return 'list'
  }
}

const postsLayout = ref<ForumPostsLayoutMode>(readStoredPostsLayout())

function setPostsLayout(mode: ForumPostsLayoutMode): void {
  if (postsLayout.value === mode) return
  postsLayout.value = mode
  try {
    window.localStorage.setItem(POSTS_LAYOUT_STORAGE_KEY, mode)
  } catch {
    // 浏览器存储不可用时仅保留当前会话状态。
  }
}

// =============== 广场帖子搜索交互 ===============
// 说明：同步顶部搜索输入框内容到论坛列表状态，支持防抖检索、回车即时提交与一键清空。
function handlePostsSearchInput(event: Event): void {
  const target = event.target as HTMLInputElement
  forum.setPostsSearch(target.value)
}

// 先识别剪贴板完整文案，避免搜索框的关键词长度上限截断短链。
function handlePostsSearchPaste(event: ClipboardEvent): void {
  const text = event.clipboardData?.getData('text/plain')
  if (!text || !extractForumShareCode(text)) return
  event.preventDefault()
  forum.setPostsSearch(text.replace(/[\r\n]+/g, ' '))
}

// 回车提交当前输入，中文输入法确认选词时保留默认行为。
function handlePostsSearchSubmit(event: KeyboardEvent): void {
  if (event.isComposing) return
  event.preventDefault()
  forum.submitPostsSearch()
}

async function applyListUpdate(): Promise<void> {
  if (!await forum.applyPendingPosts()) return
  await nextTick()
  const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches
    || Boolean(listScroll()?.closest('.ds-page-animations-off'))
  listScroll()?.scrollTo({top: 0, behavior: reduceMotion ? 'instant' : 'smooth'})
}

// =============== 详情确认弹窗、社区治理与头像解析 ===============
const message = useMessage()
const moderation = useForumModeration()
const governanceCapabilities = moderation.capabilities
const selfMuteStatus = moderation.muteStatus
const governanceModalOpen = ref(false)
const governanceIntent = ref<GovernanceModalIntent | null>(null)
const detailDeleteConfirmOpen = ref(false)
const withdrawConfirmReplyId = ref(0)

const canFeatureCurrentPost = computed(() => Boolean(
  governanceCapabilities.value?.canFeaturePost
  && postDetail.value
  && !detailPrivateMeta.value
  && !detailReviewWaiting.value,
))

const canHideCurrentPost = computed(() => Boolean(
  governanceCapabilities.value?.canHideContent
  && postDetail.value
  && !detailPrivateMeta.value
  && !detailReviewWaiting.value
  && !isOwnPostDetail.value,
))

const canWithdrawOtherReply = computed(() => Boolean(governanceCapabilities.value?.canWithdrawReply))
const canHideOtherReply = computed(() => Boolean(governanceCapabilities.value?.canHideContent))

function summarizeReplyBody(reply: ForumReply): string {
  const plain = replaceForumMentionsWithPlainText(reply.body || '', reply.mentions)
    .replace(/\[\[resource:[^\]]+\]\]/g, '[附件]')
    .replace(/\s+/g, ' ')
    .trim()
  return plain.length > 80 ? `${plain.slice(0, 80)}…` : plain
}

async function handleTogglePostFeatured(): Promise<void> {
  const detail = postDetail.value
  if (!detail || detailRemoved.value || !canFeatureCurrentPost.value || moderation.loading.value) return
  const nextFeatured = !detail.isFeatured
  try {
    await moderation.setPostFeatured(detail.id, nextFeatured)
    message.success(nextFeatured ? '已将帖子设为官方精华' : '已取消该帖的精华标记')
  } catch (error) {
    message.error(error instanceof Error ? error.message : String(error))
  }
}

function openPostHideModal(): void {
  const detail = postDetail.value
  if (!detail || detailRemoved.value || !canHideCurrentPost.value) return
  governanceIntent.value = {
    kind: 'hide-post',
    postId: detail.id,
    title: detail.title,
  }
  governanceModalOpen.value = true
}

function openReplyGovernanceModal(kind: 'withdraw-reply' | 'hide-reply', reply: ForumReply): void {
  const postId = currentPostId.value
  if (!postId || detailRemoved.value || isOwnReply(reply)) return
  governanceIntent.value = {
    kind,
    postId,
    replyId: reply.id,
    authorName: resolveReplyAuthorDisplay(reply).name || reply.authorName,
    excerpt: summarizeReplyBody(reply),
    subReplyCount: !reply.rootReplyId ? getReplySubCount(reply) : 0,
  }
  governanceModalOpen.value = true
}

function handleGovernanceDone(intent: GovernanceModalIntent): void {
  if (intent.kind === 'hide-post') {
    void forum.closeRecentPost(intent.postId)
    return
  }
  if (intent.kind === 'hide-reply' || intent.kind === 'withdraw-reply') {
    void forum.refreshCurrentDetail()
  }
}

function isOwnReply(reply: ForumReply): boolean {
  return currentUserId.value > 0 && reply.authorId === currentUserId.value
}

function getReplySubCount(reply: ForumReply): number {
  const thread = childThreads[reply.id]
  if (thread?.expanded) return thread.total
  return Math.max(reply.subReplyCount ?? 0, reply.subReplies?.length ?? 0)
}

function getWithdrawConfirmText(reply: ForumReply): string {
  if (!reply.rootReplyId) {
    const subCount = getReplySubCount(reply)
    if (subCount > 0) {
      return `撤回后该楼层及楼下 ${subCount} 条回复将一并移除且不可恢复，确定撤回吗？`
    }
  }
  return '确定撤回这条评论吗？撤回后将不可恢复。'
}

function setWithdrawConfirmOpen(replyId: number, open: boolean): void {
  if (open) {
    withdrawConfirmReplyId.value = replyId
  } else if (withdrawConfirmReplyId.value === replyId) {
    withdrawConfirmReplyId.value = 0
  }
}

async function handleConfirmWithdrawReply(reply: ForumReply): Promise<void> {
  try {
    await forum.deleteReply(reply)
  } finally {
    if (withdrawConfirmReplyId.value === reply.id) {
      withdrawConfirmReplyId.value = 0
    }
  }
}

function resolveUserAvatar(raw?: string): string {
  if (!raw) return defaultAvatarUrl
  return resolveAvatarUrl(raw, serverEffectiveAddress.value, serverAddressReady.value) || defaultAvatarUrl
}

function handleAvatarError(event: Event): void {
  const img = event.currentTarget as HTMLImageElement | null
  if (img && img.src !== defaultAvatarUrl) {
    img.src = defaultAvatarUrl
  }
}

function openAuthor(authorId?: number): void {
  if (!authorId || authorId <= 0) return
  void forum.openAuthorProfile(authorId)
}

// 判定某条回复是否属于楼主：实名账号优先按正整数 authorId 核对，示例/未绑定账号的旧帖回退按作者昵称比对。
function isPostAuthorReply(reply: ForumReply, detail: ForumPostDetail): boolean {
  if (detail.authorId > 0 && reply.authorId > 0) {
    return reply.authorId === detail.authorId
  }
  return Boolean(detail.authorName && reply.authorName && reply.authorName === detail.authorName)
}

// =============== 上下层子回复展示与隐式楼层回复 ===============
const inlineReplyEditors = new Map<number, InstanceType<typeof ForumEditor>>()

const totalVisibleRepliesCount = computed(() => Math.max(postDetail.value?.replyCount ?? 0, repliesTotal.value))

const hasReplyDraftContent = computed(() => (
  Boolean(replyDraft.body.trim()) || Object.keys(replyDraft.bindings.images).length > 0
))

function resolveReplyAuthorDisplay(reply: ForumReply): {name: string; avatar?: string} {
  if (accountUser.value && reply.authorId === accountUser.value.ID) {
    return {
      name: accountUser.value.nickName || reply.authorName,
      avatar: accountUser.value.headerImg ?? reply.authorAvatar,
    }
  }
  return {name: reply.authorName, avatar: reply.authorAvatar}
}

// 折叠状态下每个主楼最多展示 3 条子回复，超出部分隐藏并由点击展开。
const COLLAPSED_CHILD_PREVIEW_LIMIT = 3

function getVisibleChildReplies(root: ForumReply): ForumReply[] {
  const thread = childThreads[root.id]
  if (thread?.expanded) return thread.list
  return (root.subReplies ?? []).slice(0, COLLAPSED_CHILD_PREVIEW_LIMIT)
}

function getRemainingCollapsedChildren(root: ForumReply): number {
  const shown = Math.min(root.subReplies?.length ?? 0, COLLAPSED_CHILD_PREVIEW_LIMIT)
  const total = Math.max(root.subReplyCount ?? 0, root.subReplies?.length ?? 0)
  return Math.max(0, total - shown)
}

function hasChildThreadSection(root: ForumReply): boolean {
  return Boolean(
    (root.subReplyCount ?? 0) > 0
    || (root.subReplies?.length ?? 0) > 0
    || childThreads[root.id]?.expanded
    || inlineReplyDraft.rootReplyId === root.id,
  )
}

function bindInlineReplyEditor(rootId: number, el: unknown): void {
  if (el) {
    inlineReplyEditors.set(rootId, el as InstanceType<typeof ForumEditor>)
  } else {
    inlineReplyEditors.delete(rootId)
  }
}

function handleTriggerReply(target: ForumReply): void {
  const opened = forum.openInlineReply(target)
  if (!opened) return
  void nextTick(() => {
    inlineReplyEditors.get(opened.rootReplyId)?.applyReplyTarget({
      userId: opened.userId,
      label: opened.label,
      replyToReplyId: opened.replyToReplyId,
    })
  })
}

function openMyPostItem(item: ForumMyPostSummary): void {
  if (item.status === 'published') {
    void forum.openPostDetail(item.id)
  } else {
    void forum.openPrivatePostDetail(item.id)
  }
}

function handleSelectRecentTab(tab: ForumRecentPostTab): void {
  tocDrawerOpen.value = false
  void forum.switchRecentPost(tab)
}

function handleCloseRecentTab(postId: number): void {
  void forum.closeRecentPost(postId)
}

function handleCloseOtherRecentTabs(): void {
  forum.closeOtherRecentTabs()
}

async function confirmDeleteCurrentDetail(): Promise<void> {
  if (detailRemoved.value) {
    detailDeleteConfirmOpen.value = false
    return
  }
  const targetId = postDetail.value?.id
  detailDeleteConfirmOpen.value = false
  if (targetId) {
    await forum.deleteMyPost(targetId)
  }
}

watch(detailRemoved, (removed) => {
  if (removed) {
    detailDeleteConfirmOpen.value = false
    reportModalOpen.value = false
  }
})

// 详情主封面 URL、加载态、大图预览与裂图兜底状态：按含会话代次的完整 URL 维度重置，支持点击放大查看原图与手动刷新重试。
const detailCoverUrl = computed(() => (
  postDetail.value?.coverResourceId ? buildForumMediaUrl(postDetail.value.coverResourceId) : ''
))
const detailCoverFailed = ref(false)
const detailCoverLoaded = ref(false)
const detailCoverAttempt = ref(0)
const detailCoverLightboxOpen = ref(false)
const detailCoverLightboxLoading = ref(false)
const detailShareModalOpen = ref(false)
const detailCoverImgRef = ref<HTMLImageElement | null>(null)
const detailCoverRenderKey = computed(() => (
  detailCoverUrl.value ? `${detailCoverUrl.value}#${detailCoverAttempt.value}` : ''
))

function syncCachedDetailCover(): void {
  const img = detailCoverImgRef.value
  if (img && img.complete && img.naturalWidth > 0) {
    detailCoverLoaded.value = true
  }
}

watch(detailCoverImgRef, () => {
  syncCachedDetailCover()
})

watch(detailCoverUrl, () => {
  detailCoverFailed.value = false
  detailCoverLoaded.value = false
  detailCoverAttempt.value = 0
  detailCoverLightboxOpen.value = false
  void nextTick(syncCachedDetailCover)
})

function handleRefreshCurrentDetail(): void {
  if (detailCoverFailed.value && detailCoverUrl.value) {
    detailCoverFailed.value = false
    detailCoverLoaded.value = false
    detailCoverAttempt.value += 1
  }
  void forum.refreshCurrentDetail()
}

async function handleUploadAuthorBanner(payload: {fileName: string; contentBase64: string; done: (ok: boolean) => void}): Promise<void> {
  const ok = await forum.uploadMyProfileBanner(payload.fileName, payload.contentBase64)
  payload.done(ok)
}

// 篇首署名和页尾博主卡共用作者档案与封面回退规则。
const {profile: detailAuthor} = useForumAuthor(() => viewMode.value === 'detail' ? postDetail.value?.authorId : undefined)
const {coverUrl: detailAuthorCoverUrl, onError: onDetailCoverError} = useForumAuthorCover(
  () => postDetail.value?.authorId,
  () => detailAuthor.value?.banner,
  () => postDetail.value?.authorTitle?.coverImage,
)

const privateStatusCopy = computed(() => {
  const meta = detailPrivateMeta.value
  if (!meta) return null
  if (meta.status === 'pending') {
    return {
      tone: 'is-pending',
      title: '该帖子正在审核中',
      desc: '审核通过前仅你本人可见，可继续修改内容或等待审核完成。',
    }
  }
  if (meta.status === 'rejected') {
    return {
      tone: 'is-rejected',
      title: '审核未通过',
      desc: meta.reviewReason || '请根据审核建议修改帖子内容后重新提交。',
    }
  }
  return {
    tone: 'is-hidden',
    title: '该帖子已被版务隐藏',
    desc: meta.moderationReason || '目前仅你本人可查看原内容，暂不可编辑，如有需要可自行删除。',
  }
})

// =============== 分类色彩标识映射 ===============
const categoryTonePalette = ['tone-brand', 'tone-emerald', 'tone-gold', 'tone-muted'] as const

// =============== 实景骨架节奏配置 ===============
// 说明：为广场列表、分类命令轨与回复流骨架提供错落有致的宽度节奏，贴近真实内容密度。
const categoryTabSkeletonWidths = [46, 58, 52, 60] as const

const chronicleSkeletonRows = [
  {tone: 'tone-brand', catWidth: '56px', timeWidth: '70px', titleWidth: '68%', excerptWidth: '88%', authorWidth: '74px'},
  {tone: 'tone-emerald', catWidth: '64px', timeWidth: '76px', titleWidth: '54%', excerptWidth: '78%', authorWidth: '88px'},
  {tone: 'tone-gold', catWidth: '48px', timeWidth: '66px', titleWidth: '76%', excerptWidth: '92%', authorWidth: '64px'},
  {tone: 'tone-muted', catWidth: '58px', timeWidth: '72px', titleWidth: '62%', excerptWidth: '82%', authorWidth: '80px'},
  {tone: 'tone-brand', catWidth: '52px', timeWidth: '70px', titleWidth: '70%', excerptWidth: '74%', authorWidth: '68px'},
] as const

const forumGridSkeletonCards = [
  {titleWidth: '72%', excerptWidth: '90%', authorWidth: '58px', timeWidth: '48px'},
  {titleWidth: '58%', excerptWidth: '82%', authorWidth: '68px', timeWidth: '52px'},
  {titleWidth: '80%', excerptWidth: '74%', authorWidth: '54px', timeWidth: '46px'},
  {titleWidth: '64%', excerptWidth: '86%', authorWidth: '64px', timeWidth: '50px'},
  {titleWidth: '76%', excerptWidth: '68%', authorWidth: '60px', timeWidth: '48px'},
  {titleWidth: '62%', excerptWidth: '84%', authorWidth: '66px', timeWidth: '52px'},
  {titleWidth: '70%', excerptWidth: '78%', authorWidth: '56px', timeWidth: '46px'},
  {titleWidth: '56%', excerptWidth: '88%', authorWidth: '62px', timeWidth: '50px'},
  {titleWidth: '74%', excerptWidth: '76%', authorWidth: '60px', timeWidth: '48px'},
  {titleWidth: '66%', excerptWidth: '82%', authorWidth: '58px', timeWidth: '50px'},
] as const

const replySkeletonRows = [
  {authorWidth: '78px', timeWidth: '104px', lines: ['92%', '64%']},
  {authorWidth: '96px', timeWidth: '104px', lines: ['86%', '94%', '48%']},
  {authorWidth: '66px', timeWidth: '104px', lines: ['78%', '54%']},
] as const

function categoryToneClass(category?: ForumCategory | null): string {
  if (!category) return 'tone-muted'
  const code = (category.code || '').toLowerCase()
  const name = category.name || ''
  if (code.includes('guide') || name.includes('攻略') || name.includes('教程')) return 'tone-brand'
  if (code.includes('work') || code.includes('show') || name.includes('作品') || name.includes('蓝图')) return 'tone-emerald'
  if (code.includes('chat') || code.includes('talk') || name.includes('闲聊') || name.includes('交流')) return 'tone-muted'
  const index = Math.abs((category.id || 0) + (category.sort || 0)) % categoryTonePalette.length
  return categoryTonePalette[index]
}

// =============== 时间与计数格式化 ===============
function formatDateTime(raw: string): string {
  if (!raw) return '—'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return raw
  return date.toLocaleString('zh-CN', {
    hour12: false,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function formatChronicleTime(raw: string): string {
  if (!raw) return '—'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return raw
  const now = new Date()
  const pad = (n: number): string => String(n).padStart(2, '0')
  const hm = `${pad(date.getHours())}:${pad(date.getMinutes())}`
  if (date.toDateString() === now.toDateString()) {
    return `今天 ${hm}`
  }
  const md = `${pad(date.getMonth() + 1)}/${pad(date.getDate())}`
  if (date.getFullYear() === now.getFullYear()) {
    return `${md} ${hm}`
  }
  return `${date.getFullYear()}/${md}`
}

function formatReplyCount(count: number): string {
  return String(Math.max(0, count || 0)).padStart(2, '0')
}

// =============== 详情阅读统计、目录提取与滚动跟踪 ===============
// 说明：计算当前帖子的纯文本字数、预计阅读时长与资源摘要；监听阅读舞台实际宽度在宽屏双栏与窄屏单栏之间切换，并同步目录高亮与阅读进度。
// 边界：滚动高亮采用 requestAnimationFrame 节流并在失活/卸载时清理；窄屏下目录抽屉响应 Escape 与切屏自动收起。
const DETAIL_COMPACT_BREAKPOINT = 900

const detailScrollRef = ref<HTMLElement | null>(null)
const editorialStageRef = ref<HTMLElement | null>(null)
const detailMainContentRef = ref<HTMLElement | null>(null)
const isCompactDetail = ref(false)
const tocDrawerOpen = ref(false)
const isDetailScrollable = ref(false)
const showBackToTop = ref(false)
const articleHeader = ref<HTMLElement | null>(null)
const articleBodyRef = ref<HTMLElement | null>(null)
const repliesHeading = ref<HTMLHeadingElement | null>(null)
const composerSectionRef = ref<HTMLElement | null>(null)
const titlePinned = ref(false)
const articleHeadings = ref<DocOutlineHeading[]>([])
const activeTocAnchorId = ref('article-top')
const readingProgress = ref(0)

let scrollRafId = 0

const articleWordCount = computed(() => {
  const raw = postDetail.value?.body || ''
  if (!raw) return 0
  return replaceForumMentionsWithPlainText(raw, postDetail.value?.mentions)
    .replace(/\[\[resource:[^\]]+\]\]/g, '')
    .replace(/```[\s\S]*?```/g, (block) => block.replace(/```[^\n]*\n?|\n?```/g, ''))
    .replace(/[#>*`~\-[\]()]/g, '')
    .replace(/\s+/g, '')
    .length
})

const articleReadMinutes = computed(() => (
  articleWordCount.value > 0 ? Math.max(1, Math.ceil(articleWordCount.value / 360)) : 1
))

const resourceKindLabels: Record<string, string> = {
  blueprint: '蓝图',
  save: '存档',
  mod: '模组',
  video: '视频',
  image: '图片',
}

const articleResourceSummary = computed<DetailResourceSummaryItem[]>(() => {
  const detail = postDetail.value
  if (!detail?.resources?.length) return []
  const order = ['blueprint', 'save', 'mod', 'video', 'image']
  const counts = new Map<string, number>()
  for (const res of detail.resources) {
    if (detail.coverResourceId && res.id === detail.coverResourceId) continue
    const key = res.type || 'other'
    counts.set(key, (counts.get(key) ?? 0) + 1)
  }
  const items: DetailResourceSummaryItem[] = []
  for (const key of order) {
    const count = counts.get(key) ?? 0
    if (count > 0) {
      items.push({key, label: resourceKindLabels[key] || key, count})
    }
  }
  return items
})

const articleResourceBannerText = computed(() => (
  articleResourceSummary.value
    .map((item) => `${item.label}${item.count > 1 ? ` ×${item.count}` : ''}`)
    .join(' · ')
))

// 监听阅读舞台实际宽度，与 CSS @container editorial-stage (max-width: 900px) 保持完全一致。
watch(editorialStageRef, (stageEl, _, onCleanup) => {
  if (!stageEl) return
  const syncWidth = (width: number) => {
    const compact = width > 0 && width <= DETAIL_COMPACT_BREAKPOINT
    if (isCompactDetail.value !== compact) {
      isCompactDetail.value = compact
      if (!compact) {
        tocDrawerOpen.value = false
      }
    }
    handleDetailScroll()
  }
  syncWidth(stageEl.clientWidth)
  if (typeof ResizeObserver === 'undefined') return
  const observer = new ResizeObserver((entries) => {
    const width = entries[0]?.contentRect.width ?? stageEl.clientWidth
    syncWidth(width)
  })
  observer.observe(stageEl)
  onCleanup(() => observer.disconnect())
}, {flush: 'post'})

// 窄屏目录抽屉开启时支持按 Escape 快速关闭。
watch(tocDrawerOpen, (open, _, onCleanup) => {
  if (!open) return
  const handleKeydown = (event: KeyboardEvent) => {
    if (event.key === 'Escape') {
      tocDrawerOpen.value = false
    }
  }
  window.addEventListener('keydown', handleKeydown)
  onCleanup(() => window.removeEventListener('keydown', handleKeydown))
})

// 整个篇首移出阅读区后才出现紧凑栏；封面、长标题和窗口缩放都会改变这个边界。
watch([detailScrollRef, articleHeader], ([root, header], _, onCleanup) => {
  titlePinned.value = false
  if (!root || !header || header.closest('[inert]')) return
  const observer = new IntersectionObserver(([entry]) => {
    titlePinned.value = !entry.isIntersecting && entry.rootBounds !== null
      && entry.boundingClientRect.bottom <= entry.rootBounds.top
  }, {root})
  observer.observe(header)
  onCleanup(() => observer.disconnect())
}, {flush: 'post'})

function updateReadingTelemetry(): void {
  const root = detailScrollRef.value
  if (!root) {
    showBackToTop.value = false
    isDetailScrollable.value = false
    readingProgress.value = 0
    activeTocAnchorId.value = 'article-top'
    return
  }

  const scrollTop = root.scrollTop
  showBackToTop.value = scrollTop > 120

  const maxScroll = Math.max(0, root.scrollHeight - root.clientHeight)
  isDetailScrollable.value = maxScroll > 8
  readingProgress.value = maxScroll <= 8
    ? 0
    : Math.min(100, Math.max(0, Math.round((scrollTop / maxScroll) * 100)))

  if (scrollTop > 24 && maxScroll > 48 && scrollTop >= maxScroll - 24) {
    if (composerSectionRef.value && !detailPrivateMeta.value) {
      activeTocAnchorId.value = 'article-composer'
      return
    }
    if (repliesHeading.value && !detailPrivateMeta.value) {
      activeTocAnchorId.value = 'article-replies'
      return
    }
  }

  const thresholdY = root.getBoundingClientRect().top + 96

  if (composerSectionRef.value && !detailPrivateMeta.value) {
    if (composerSectionRef.value.getBoundingClientRect().top <= thresholdY) {
      activeTocAnchorId.value = 'article-composer'
      return
    }
  }

  if (repliesHeading.value && !detailPrivateMeta.value) {
    if (repliesHeading.value.getBoundingClientRect().top <= thresholdY) {
      activeTocAnchorId.value = 'article-replies'
      return
    }
  }

  if (articleHeadings.value.length > 0 && articleBodyRef.value) {
    for (let i = articleHeadings.value.length - 1; i >= 0; i -= 1) {
      const item = articleHeadings.value[i]
      const el = articleBodyRef.value.querySelector<HTMLElement>(`[data-article-heading="${item.id}"]`)
      if (el && el.getBoundingClientRect().top <= thresholdY) {
        activeTocAnchorId.value = item.id
        return
      }
    }
    // 位于正文首段且尚未滚过首个标题时，高亮首个标题作为当前阅读段。
    activeTocAnchorId.value = articleHeadings.value[0].id
    return
  } else if (articleResourceSummary.value.length > 0 && articleBodyRef.value) {
    const firstResource = articleBodyRef.value.querySelector<HTMLElement>(
      '.forum-game-card, .forum-media-block, .forum-legacy-attachments',
    )
    if (firstResource && firstResource.getBoundingClientRect().top <= thresholdY) {
      activeTocAnchorId.value = 'article-resources'
      return
    }
  }

  activeTocAnchorId.value = 'article-top'
}

function handleDetailScroll(): void {
  if (scrollRafId) return
  scrollRafId = requestAnimationFrame(() => {
    scrollRafId = 0
    updateReadingTelemetry()
  })
}

function scrollDetailToTop(): void {
  detailScrollRef.value?.scrollTo({top: 0, behavior: 'smooth'})
}

function jumpToReplies(): void {
  repliesHeading.value?.scrollIntoView({behavior: 'smooth', block: 'start'})
  repliesHeading.value?.focus({preventScroll: true})
}

function jumpToArticleHeading(heading: DocOutlineHeading): void {
  const el = articleBodyRef.value?.querySelector<HTMLElement>(`[data-article-heading="${heading.id}"]`)
  if (!el) return
  tocDrawerOpen.value = false
  el.scrollIntoView({behavior: 'smooth', block: 'start'})
  activeTocAnchorId.value = heading.id
}

function jumpToDetailSection(section: DetailSectionAnchor): void {
  tocDrawerOpen.value = false
  if (section === 'top') {
    scrollDetailToTop()
    activeTocAnchorId.value = 'article-top'
    return
  }
  if (section === 'resources') {
    const firstResource = articleBodyRef.value?.querySelector<HTMLElement>(
      '.forum-game-card, .forum-media-block, .forum-legacy-attachments',
    )
    if (firstResource) {
      firstResource.scrollIntoView({behavior: 'smooth', block: 'center'})
      activeTocAnchorId.value = 'article-resources'
    }
    return
  }
  if (section === 'replies') {
    jumpToReplies()
    activeTocAnchorId.value = 'article-replies'
    return
  }
  if (section === 'composer') {
    composerSectionRef.value?.scrollIntoView({behavior: 'smooth', block: 'start'})
    activeTocAnchorId.value = 'article-composer'
  }
}

// 正文渲染完成后扫描实际 Markdown 标题节点，确保目录与 DOM 一一对应并立即同步阅读进度。
watchPostEffect(() => {
  const isDetail = viewMode.value === 'detail'
  const detail = postDetail.value
  const bodyEl = articleBodyRef.value
  if (!isDetail || !detail || !bodyEl) {
    if (!bodyEl?.closest('[inert]')) {
      articleHeadings.value = []
    }
    return
  }
  // 防止旧帖 280ms 退场期间新帖数据提前返回时误扫描旧帖 DOM。
  if (bodyEl.closest('[inert]') || detail.id !== currentPostId.value) return
  // 显式读取正文与回复计数以在内容变更后重新同步目录和进度。
  void detail.body
  void detail.bodyFormat
  void replies.value.length

  const nodes = bodyEl.querySelectorAll<HTMLElement>(
    '.forum-markdown-prose h1, .forum-markdown-prose h2, .forum-markdown-prose h3, .forum-markdown-prose h4',
  )
  const rawHeadings: Array<{id: string; level: number; text: string}> = []
  nodes.forEach((node, index) => {
    const text = (node.textContent || '').trim()
    if (!text) return
    const level = Math.min(4, Math.max(1, Number(node.tagName.slice(1)) || 2))
    const headingId = `article-h-${index}-${level}`
    node.setAttribute('data-article-heading', headingId)
    rawHeadings.push({id: headingId, level, text})
  })
  articleHeadings.value = buildOutlineTree(rawHeadings)
  updateReadingTelemetry()
})

watch([viewMode, currentPostId], () => {
  showBackToTop.value = false
  tocDrawerOpen.value = false
  detailDeleteConfirmOpen.value = false
  withdrawConfirmReplyId.value = 0
  governanceModalOpen.value = false
  governanceIntent.value = null
  detailCoverLightboxOpen.value = false
  detailShareModalOpen.value = false
  titlePinned.value = false
  activeTocAnchorId.value = 'article-top'
  readingProgress.value = 0
})

watch(detailRemoved, (removed) => {
  if (removed) {
    detailShareModalOpen.value = false
    governanceModalOpen.value = false
  }
})

// 等新帖根节点完成 out-in 过渡挂载后再将滚动位置归零，避免旧帖退场刚开始时瞬间跳回顶部。
watch(detailMainContentRef, (mainEl) => {
  if (!mainEl || mainEl.closest('[inert]')) return
  if (detailScrollRef.value) {
    detailScrollRef.value.scrollTop = 0
  }
  updateReadingTelemetry()
}, {flush: 'post'})

// 回复分页与帖子正文独立返回，且可能在新帖 out-in 挂载前就绪；待非退场 DOM 渲染完成后再聚焦通知对应回复（含二级子回复）。
watchPostEffect(() => {
  if (!focusedReplyId.value || !postDetail.value) return
  const mainEl = detailMainContentRef.value
  void articleBodyRef.value
  void replies.value.length
  void childThreadsRevision.value
  if (!mainEl || mainEl.closest('[inert]')) return
  const target = mainEl.querySelector<HTMLElement>(`[data-reply-id="${focusedReplyId.value}"]`)
  if (!target) return
  target.scrollIntoView({block: 'center'})
  target.focus({preventScroll: true})
})

onDeactivated(() => {
  reportModalOpen.value = false
  governanceModalOpen.value = false
  tocDrawerOpen.value = false
  detailDeleteConfirmOpen.value = false
  withdrawConfirmReplyId.value = 0
  detailCoverLightboxOpen.value = false
  detailShareModalOpen.value = false
  if (scrollRafId) {
    cancelAnimationFrame(scrollRafId)
    scrollRafId = 0
  }
})

onBeforeUnmount(() => {
  if (scrollRafId) {
    cancelAnimationFrame(scrollRafId)
    scrollRafId = 0
  }
})
</script>

<template>
  <!-- ~ 社区论坛与个人主页主容器 -->
  <!-- * 说明：承接广场列表、帖子阅读/私读、作者主页（本人主页集成帖子管理与本地草稿箱）、发帖与编辑重提四大视图 -->
  <!-- * 交互：论坛广场与个人主页由社区侧边栏分Tab承载；列表与详情所有作者署名均可点击进入对应主页 -->
  <!-- * 边界：未验证账号会话时仅显示登录提示态；退出登录自动销毁受限视图并清空本地草稿内存引用 -->
  <section class="forum-view-host" :aria-label="props.entry === 'profile' ? '社区个人主页' : '社区论坛'">
    <div v-if="!isAuthenticated" class="forum-page is-padded">
      <div class="forum-empty-gate">
        <h2>{{ props.entry === 'profile' ? '登录后查看个人主页' : '登录后进入社区论坛' }}</h2>
        <p>点击左侧栏头像登录戴森球盒子账号，即可浏览讨论、分享蓝图与模组，或管理你的创作内容。</p>
      </div>
    </div>

    <div v-else class="forum-page">
      <PageTransition>
        <!-- ~ 视图一：论坛广场列表 -->
        <div v-if="props.entry === 'forum' && viewMode === 'list'" key="list" class="forum-stage-frame">
          <div class="forum-stage-view">
          <header class="forum-command-rail">
            <div class="rail-filters">
              <nav class="category-tabs" role="tablist" aria-label="论坛分类">
                <button
                  type="button"
                  role="tab"
                  class="category-tab"
                  :class="{'is-active': selectedCategoryId === 0}"
                  :aria-selected="selectedCategoryId === 0"
                  @click="forum.selectCategory(0)"
                >
                  <span>全部</span>
                </button>
                <button
                  v-for="cat in categories"
                  :key="cat.id"
                  type="button"
                  role="tab"
                  class="category-tab"
                  :class="{'is-active': selectedCategoryId === cat.id}"
                  :aria-selected="selectedCategoryId === cat.id"
                  @click="forum.selectCategory(cat.id)"
                >
                  <span>{{ cat.name }}</span>
                </button>
                <template v-if="categoriesLoading && categories.length === 0">
                  <span
                    v-for="(width, idx) in categoryTabSkeletonWidths"
                    :key="`tab-skel-${idx}`"
                    class="category-tab is-skeleton"
                    aria-hidden="true"
                  >
                    <span class="ds-skel" :style="{width: `${width}px`, height: '14px'}" />
                  </span>
                </template>
              </nav>

              <span class="rail-divider" aria-hidden="true" />

              <!-- ~ 只看精华筛选开关 -->
              <!-- * 说明：紧随分类标签并置左侧筛选区，默认无框融入命令轨，激活时以克制金标提示仅看官方精华帖 -->
              <!-- * 交互：点击切换激活态，与分类和关键词自由组合并使用独立分页缓存分桶 -->
              <!-- * 依赖：postsOnlyFeatured 与 forum.togglePostsOnlyFeatured -->
              <button
                type="button"
                class="featured-filter-btn"
                :class="{'is-active': postsOnlyFeatured}"
                :aria-pressed="postsOnlyFeatured"
                :title="postsOnlyFeatured ? '当前仅看精华帖，点击查看全部帖子' : '仅筛选官方精华帖'"
                @click="forum.togglePostsOnlyFeatured()"
              >
                <Star class="featured-filter-icon" :size="13" :stroke-width="1.9" aria-hidden="true" />
                <span>只看精华</span>
              </button>
            </div>

            <div class="rail-actions">
              <!-- ~ 广场帖子搜索框 -->
              <!-- * 说明：按标题与正文关键词实时筛选当前分类下的公开帖子 -->
              <!-- * 交互：输入防抖触发搜索，支持回车立即查询、Esc 清空及右侧清空按钮 -->
              <!-- * 依赖：postsSearch、forum.setPostsSearch 与 forum.submitPostsSearch -->
              <!-- * 边界：关键词限 120 字符；完整分享文案优先识别短链，回车后直接打开帖子。 -->
              <div class="forum-search-pill">
                <Search :size="13" :stroke-width="1.9" class="forum-search-icon" aria-hidden="true" />
                <input
                  :value="postsSearch"
                  type="text"
                  maxlength="120"
                  placeholder="搜索帖子或粘贴分享链接…"
                  aria-label="搜索论坛帖子"
                  @input="handlePostsSearchInput"
                  @paste="handlePostsSearchPaste"
                  @keydown.enter="handlePostsSearchSubmit"
                  @keydown.esc.prevent="postsSearch && forum.setPostsSearch('')"
                />
                <button
                  v-if="postsSearch"
                  type="button"
                  class="forum-search-clear"
                  aria-label="清空搜索"
                  @click="forum.setPostsSearch('')"
                >
                  <X :size="13" />
                </button>
              </div>
              <!-- ~ 广场帖子视图切换（列表 / 网格） -->
              <!-- * 说明：内嵌式无双框分段切换，与搜索框、刷新按钮统一 30px 桌面控件高度并居中对齐基线 -->
              <!-- * 交互：单选按钮组点击即生效并写入本地存储，支持键盘焦点与悬浮提示 -->
              <!-- * 依赖：postsLayout 与 setPostsLayout -->
              <!-- * 边界：切换仅调整前端布局，不重置分类、关键词或当前分页 -->
              <div class="layout-view-switch" role="radiogroup" aria-label="帖子展示视图">
                <n-tooltip>
                  <template #trigger>
                    <button
                      type="button"
                      role="radio"
                      class="layout-switch-btn"
                      :class="{'is-active': postsLayout === 'list'}"
                      :aria-checked="postsLayout === 'list'"
                      aria-label="列表视图"
                      @click="setPostsLayout('list')"
                    >
                      <LayoutList :size="14" :stroke-width="1.85" aria-hidden="true" />
                    </button>
                  </template>
                  列表视图
                </n-tooltip>
                <n-tooltip>
                  <template #trigger>
                    <button
                      type="button"
                      role="radio"
                      class="layout-switch-btn"
                      :class="{'is-active': postsLayout === 'grid'}"
                      :aria-checked="postsLayout === 'grid'"
                      aria-label="网格视图"
                      @click="setPostsLayout('grid')"
                    >
                      <LayoutGrid :size="14" :stroke-width="1.85" aria-hidden="true" />
                    </button>
                  </template>
                  网格视图
                </n-tooltip>
              </div>
              <n-tooltip>
                <template #trigger>
                  <button
                    type="button"
                    class="rail-refresh-btn"
                    :class="{'is-loading': postsLoading}"
                    :disabled="postsLoading"
                    aria-label="刷新帖子列表"
                    @click="forum.refreshList()"
                  >
                    <RefreshCw :size="14" :stroke-width="1.85" aria-hidden="true" />
                  </button>
                </template>
                刷新列表
              </n-tooltip>
            </div>
          </header>

          <ForumMuteBanner
            v-if="selfMuteStatus?.muted"
            class="forum-list-mute-banner"
            variant="self"
            compact
            :mute="selfMuteStatus"
          />

          <div ref="listStageRef" class="chronicle-stage">
            <Transition name="forum-cache-notice">
              <button
                v-if="pendingPostsUpdate"
                type="button"
                class="forum-list-update"
                @click="applyListUpdate"
              >
                <RefreshCw :size="13" aria-hidden="true" />
                发现新动态 · 点击更新
              </button>
            </Transition>
            <div v-if="postsError" class="forum-state-box is-error">
              <p>{{ postsError }}</p>
              <n-button size="small" secondary @click="forum.refreshList()">重新加载</n-button>
            </div>

            <ul
              v-else-if="postsLoading && posts.length === 0"
              class="chronicle-loading"
              :class="{'is-grid': postsLayout === 'grid'}"
              role="status"
              aria-label="正在读取帖子列表"
            >
              <template v-if="postsLayout === 'grid'">
                <li
                  v-for="(card, index) in forumGridSkeletonCards"
                  :key="`grid-skel-${index}`"
                  class="forum-grid-skeleton"
                  aria-hidden="true"
                >
                  <div class="forum-grid-skeleton__media">
                    <span class="forum-grid-skeleton__cover ds-skel ds-skel-soft" />
                  </div>
                  <div class="forum-grid-skeleton__body">
                    <span class="ds-skel ds-skel-strong" :style="{width: card.titleWidth, height: '14px'}" />
                    <div class="forum-grid-skeleton__meta">
                      <span class="forum-grid-skeleton__author">
                        <span class="forum-grid-skeleton__avatar ds-skel ds-skel-round" />
                        <span class="ds-skel" :style="{width: card.authorWidth, height: '11px'}" />
                      </span>
                      <span class="ds-skel ds-skel-soft" :style="{width: card.timeWidth, height: '10px'}" />
                    </div>
                  </div>
                </li>
              </template>
              <template v-else>
                <li v-for="(row, index) in chronicleSkeletonRows" :key="index" class="chronicle-row is-skeleton" aria-hidden="true">
                  <div class="row-cover">
                    <span class="row-cover-skel ds-skel ds-skel-soft" />
                  </div>
                  <div class="row-left">
                    <span class="cat-tag">
                      <i class="cat-bar-mark" :class="row.tone" />
                      <span class="ds-skel" :style="{width: row.catWidth, height: '13px'}" />
                    </span>
                    <span class="ds-skel ds-skel-soft" :style="{width: row.timeWidth, height: '11px'}" />
                  </div>
                  <div class="row-center">
                    <span class="skel-row-title ds-skel ds-skel-strong" :style="{width: row.titleWidth}" />
                    <span class="skel-row-excerpt ds-skel ds-skel-soft" :style="{width: row.excerptWidth}" />
                    <div class="row-sub">
                      <span class="row-inline-cat">
                        <i class="cat-bar-mark" :class="row.tone" />
                        <span class="ds-skel" :style="{width: row.catWidth, height: '12px'}" />
                      </span>
                      <span class="author-link-inline is-static">
                        <span class="mini-avatar ds-skel ds-skel-round" />
                        <span class="ds-skel" :style="{width: row.authorWidth, height: '12px'}" />
                      </span>
                      <span class="row-inline-time">
                        <span class="ds-skel ds-skel-soft" :style="{width: row.timeWidth, height: '11px'}" />
                      </span>
                    </div>
                  </div>
                  <div class="row-right">
                    <span class="skel-reply-num ds-skel ds-skel-strong" />
                    <span class="reply-unit">回复</span>
                  </div>
                </li>
              </template>
            </ul>

            <ForumQuietPostList
              v-else
              :key="postsLayout"
              class="chronicle-list"
              :class="{'is-grid': postsLayout === 'grid'}"
              :layout="postsLayout"
              :animate="animatePosts"
            >
              <li v-if="posts.length === 0" key="empty" class="forum-state-box is-empty">
                <template v-if="postsOnlyFeatured && postsSearch.trim()">
                  <h3>没有找到与「{{ postsSearch.trim() }}」相关的精华帖</h3>
                  <p>可尝试清空关键词、切换到全部分类，或关闭「只看精华」查看全部讨论。</p>
                  <div class="state-actions">
                    <n-button size="small" secondary @click="forum.setPostsSearch('')">清空搜索</n-button>
                    <n-button size="small" type="primary" secondary @click="forum.setPostsOnlyFeatured(false)">
                      查看全部帖子
                    </n-button>
                    <n-button
                      v-if="selectedCategoryId !== 0"
                      size="small"
                      secondary
                      @click="forum.selectCategory(0)"
                    >
                      在全部分类中搜索
                    </n-button>
                  </div>
                </template>
                <template v-else-if="postsOnlyFeatured">
                  <h3>{{ selectedCategoryId === 0 ? '目前还没有官方精华帖' : '当前分类下还没有精华帖' }}</h3>
                  <p>
                    {{
                      selectedCategoryId === 0
                        ? '高质量蓝图、深度攻略与社区推荐讨论经管理员设精后会置顶展示于此。'
                        : '可以查看全部分类的精华推荐，或关闭筛选浏览该分类的全部帖子。'
                    }}
                  </p>
                  <div class="state-actions">
                    <n-button size="small" type="primary" secondary @click="forum.setPostsOnlyFeatured(false)">
                      查看全部帖子
                    </n-button>
                    <n-button
                      v-if="selectedCategoryId !== 0"
                      size="small"
                      secondary
                      @click="forum.selectCategory(0)"
                    >
                      查看全部分类精华
                    </n-button>
                  </div>
                </template>
                <template v-else-if="postsSearch.trim()">
                  <h3>没有找到与「{{ postsSearch.trim() }}」相关的帖子</h3>
                  <p>换个关键词试试，或切换到「全部」分类查看更多讨论。</p>
                  <div class="state-actions">
                    <n-button size="small" secondary @click="forum.setPostsSearch('')">清空搜索</n-button>
                    <n-button
                      v-if="selectedCategoryId !== 0"
                      size="small"
                      type="primary"
                      secondary
                      @click="forum.selectCategory(0)"
                    >
                      在全部分类中搜索
                    </n-button>
                  </div>
                </template>
                <template v-else>
                  <h3>当前分类下还没有讨论</h3>
                  <p>发布第一篇帖子，支持在正文中插入截图、视频、蓝图、模组与主存档。</p>
                  <n-button type="primary" secondary @click="forum.openCompose()">
                    <template #icon><PenSquare :size="15" /></template>
                    发布第一篇帖子
                  </n-button>
                </template>
              </li>
              <template v-else-if="postsLayout === 'grid'">
                <li
                  v-for="item in posts"
                  :key="item.id"
                  class="chronicle-grid-item"
                >
                  <ForumPostCard
                    :post="item"
                    :server-address="serverEffectiveAddress"
                    :server-address-ready="serverAddressReady"
                    @open="forum.openPostDetail"
                    @open-author="openAuthor"
                  />
                </li>
              </template>
              <template v-else>
                <li
                  v-for="item in posts"
                  :key="item.id"
                  class="chronicle-row ds-bracket-hover"
                  :class="{'is-featured': Boolean(item.isFeatured)}"
                  tabindex="0"
                  @click="forum.openPostDetail(item.id)"
                  @keydown.enter.prevent="forum.openPostDetail(item.id)"
                >
                  <div class="row-cover" aria-hidden="true">
                    <ForumPostCoverThumb :resource-id="item.coverResourceId" />
                  </div>
                  <div class="row-left">
                    <span class="cat-tag">
                      <i class="cat-bar-mark" :class="categoryToneClass(item.category)" aria-hidden="true" />
                      <span class="cat-name">{{ item.category?.name || '未分类' }}</span>
                    </span>
                    <time class="row-time type-mono" :title="formatDateTime(item.createdAt)">
                      {{ formatChronicleTime(item.createdAt) }}
                    </time>
                  </div>

                  <div class="row-center">
                    <div class="row-title-line">
                      <ForumFeaturedBadge
                        v-if="item.isFeatured"
                        size="sm"
                        :featured-at="item.featuredAt"
                      />
                      <h2 class="row-title" :title="item.title">{{ item.title }}</h2>
                    </div>
                    <p v-if="item.excerpt" class="row-excerpt">{{ item.excerpt }}</p>
                    <div class="row-sub">
                      <span class="row-inline-cat">
                        <i class="cat-bar-mark" :class="categoryToneClass(item.category)" aria-hidden="true" />
                        {{ item.category?.name || '未分类' }}
                      </span>
                      <button
                        type="button"
                        class="author-link-inline"
                        @click.stop="openAuthor(item.authorId)"
                      >
                        <img
                          class="mini-avatar"
                          :src="resolveUserAvatar(item.authorAvatar)"
                          alt=""
                          loading="lazy"
                          @error="handleAvatarError"
                        />
                        <span>{{ item.authorName }}</span>
                        <UserTitleBadge v-if="item.authorTitle" :title="item.authorTitle" size="xs" />
                      </button>
                      <span class="row-inline-time type-mono">{{ formatChronicleTime(item.createdAt) }}</span>
                    </div>
                  </div>
                  <div class="row-right" :aria-label="`${item.replyCount} 条回复`">
                    <span class="reply-num type-display" :class="{'is-zero': !item.replyCount}">
                      {{ formatReplyCount(item.replyCount) }}
                    </span>
                    <span class="reply-unit">回复</span>
                    <!-- ~ 广场公开帖一键复制分享 -->
                    <ForumShareCopyButton :post-id="item.id" />
                  </div>
                </li>
              </template>
            </ForumQuietPostList>

            <footer v-if="postsTotal > postsPageSize" class="chronicle-pager">
              <n-pagination
                :page="postsPage"
                :page-size="postsPageSize"
                :item-count="postsTotal"
                @update:page="forum.changePostsPage"
              />
            </footer>
          </div>

          <!-- ~ 广场右下角悬浮发布入口 -->
          <!-- * 说明：将「发布帖子」固定在论坛广场右下角，释放顶部命令轨用于分类切换与关键词搜索 -->
          <!-- * 交互：点击进入发帖工作台，采用主题品牌主色与轻浮阴影保持高辨识度 -->
          <!-- * 依赖：forum.openCompose -->
          <!-- * 边界：仅在广场列表视图显示，列表底部与分页栏右侧已预留安全留白避免遮挡 -->
          <button
            type="button"
            class="forum-compose-fab"
            aria-label="发布帖子"
            @click="forum.openCompose()"
          >
            <PenSquare :size="16" aria-hidden="true" />
            <span>发布帖子</span>
          </button>
          </div>
        </div>

        <!-- ~ 视图二：自适应文章阅读与作者私读（宽屏双栏 + 窄屏正文优先单栏与按需目录抽屉） -->
        <!-- * 说明：宽屏左侧粘性承接博主资料卡、目录导航卡与最近打开标签卡，右侧展示完整正文与回复；窄容器下隐藏独立侧栏，切换为正文优先的单栏阅读流，按需提供正文前单行目录条与右侧滑出目录抽屉 -->
        <!-- * 交互：滚动阅读同步更新目录高亮、阅读进度与吸顶精简栏；点击目录项、最近打开标签或作者名可即时定位/切换 -->
        <!-- * 依赖：postDetail、detailPrivateMeta、recentPosts、ForumDetailSidebar、ForumDetailToc、ForumDetailRecentTabs、ForumBodyRenderer 与 ForumEditor -->
        <!-- * 边界：窄屏下短帖无分级标题时不展示空目录占位，正文结束直接衔接回复讨论区 -->
        <div v-else-if="viewMode === 'detail'" key="detail" class="forum-stage-frame">
          <div class="forum-stage-view">
          <div v-if="detailRemoved && postDetail" class="forum-detail-unavailable">
            <span role="status">这篇帖子已不可见，你仍可阅读当前打开的内容。</span>
            <n-button text size="small" @click="forum.leaveRemovedDetail()">返回列表</n-button>
          </div>
          <div ref="detailScrollRef" class="editorial-scroll" @scroll.passive="handleDetailScroll">
            <div ref="editorialStageRef" class="editorial-stage">
              <div class="editorial-layout">
                <!-- 宽屏左侧常驻栏：博主卡与目录卡随 currentPostId 走 PageTransition，底部「最近打开」常驻可操作 -->
                <ForumDetailSidebar
                  v-if="!isCompactDetail"
                  :post="postDetail"
                  :loading="detailLoading"
                  :is-own-post="isOwnPostDetail"
                  :is-private="Boolean(detailPrivateMeta)"
                  :headings="articleHeadings"
                  :active-anchor-id="activeTocAnchorId"
                  :reading-progress="readingProgress"
                  :is-scrollable="isDetailScrollable"
                  :word-count="articleWordCount"
                  :replies-total="totalVisibleRepliesCount"
                  :resource-summary="articleResourceSummary"
                  :recent-tabs="recentPosts"
                  :active-post-id="currentPostId"
                  @open-author="openAuthor"
                  @open-post="forum.openPostDetail($event)"
                  @jump-heading="jumpToArticleHeading"
                  @jump-section="jumpToDetailSection"
                  @select-recent-tab="handleSelectRecentTab"
                  @close-recent-tab="handleCloseRecentTab"
                  @close-other-recent-tabs="handleCloseOtherRecentTabs"
                />

                <!-- 主阅读列：按 currentPostId 走 Nuxt 4 风格 PageTransition（ds-page / out-in），与左栏同步退场与入场 -->
                <div class="editorial-main-shell">
                  <PageTransition>
                    <div :key="currentPostId" ref="detailMainContentRef" class="editorial-main">
                      <!-- ~ 发帖后审核等待与队列态 -->
                      <!-- * 说明：新帖发布后可能进入审核流程导致公开详情暂不可见；优先展示加载态并自动轮询结果，超时后提供私读预览、待审列表与返回入口 -->
                      <!-- * 交互：自动检测通过后直达公开详情；任意时刻可前往待审帖子或返回来源页，不阻塞用户继续浏览 -->
                      <!-- * 依赖：detailReviewWaiting、OrbitalLoader、forum.openPrivatePostDetail、forum.openSelfProfile 与 forum.retryPostReviewCheck -->
                      <!-- * 边界：切换页面或离开详情时自动停止轮询，不遗留后台定时器 -->
                      <div
                        v-if="detailReviewWaiting && !postDetail"
                        class="editorial-surface forum-state-box forum-review-wait-card"
                        :class="{'is-timeout': detailReviewWaiting.phase === 'timeout'}"
                        role="status"
                        aria-live="polite"
                      >
                        <OrbitalLoader v-if="detailReviewWaiting.phase === 'polling'" size="md" />
                        <span v-else class="review-wait-icon" aria-hidden="true">
                          <Clock :size="24" />
                        </span>

                        <h3>
                          {{ detailReviewWaiting.phase === 'polling' ? '帖子已提交，正在等待审核结果' : '帖子已进入审核队列' }}
                        </h3>
                        <p v-if="detailReviewWaiting.postTitle" class="review-wait-title">
                          《{{ detailReviewWaiting.postTitle }}》
                        </p>
                        <p>
                          <template v-if="detailReviewWaiting.phase === 'polling'">
                            正在自动查询审核状态（第 {{ detailReviewWaiting.attempt }} / {{ detailReviewWaiting.maxAttempts }} 次），通过后将自动进入帖子详情；你也可以先返回继续浏览。
                          </template>
                          <template v-else>
                            当前审核尚未完成，通过后将自动公开发布。你可以先查看帖子私读预览、前往待审列表跟进进度，或返回继续浏览。
                          </template>
                        </p>

                        <div class="state-actions">
                          <n-button
                            v-if="detailReviewWaiting.phase === 'timeout'"
                            size="small"
                            type="primary"
                            @click="forum.openPrivatePostDetail(detailReviewWaiting.postId, false)"
                          >
                            查看帖子预览
                          </n-button>
                          <n-button
                            size="small"
                            secondary
                            @click="forum.openSelfProfile({section: 'posts', status: 'pending', resetStack: true, force: true})"
                          >
                            前往待审帖子
                          </n-button>
                          <n-button
                            v-if="detailReviewWaiting.phase === 'timeout'"
                            size="small"
                            secondary
                            @click="forum.retryPostReviewCheck()"
                          >
                            重新检测
                          </n-button>
                          <n-button size="small" secondary @click="forum.goBack(true)">
                            {{ backButtonLabel }}
                          </n-button>
                        </div>
                      </div>

                      <div v-else-if="detailError && !postDetail" class="editorial-surface forum-state-box is-error">
                        <p>{{ detailError }}</p>
                        <n-button size="small" secondary @click="forum.goBack(true)">{{ backButtonLabel }}</n-button>
                      </div>

                      <div v-else-if="detailLoading && !postDetail" role="status" aria-label="正在读取帖子详情">
                        <section class="editorial-surface editorial-article-surface" aria-hidden="true">
                          <header class="article-header">
                            <div class="article-top-strip">
                              <div class="article-category">
                                <i class="cat-bar-mark tone-brand" />
                                <span class="ds-skel" style="width: 60px; height: 13px;" />
                              </div>
                              <div class="article-reading-stats">
                                <span class="ds-skel ds-skel-soft" style="width: 56px; height: 12px;" />
                                <span class="meta-sep">·</span>
                                <span class="ds-skel ds-skel-soft" style="width: 68px; height: 12px;" />
                                <span class="meta-sep">·</span>
                                <span class="ds-skel ds-skel-soft" style="width: 62px; height: 12px;" />
                              </div>
                            </div>

                            <div class="skel-article-title-block">
                              <span class="ds-skel ds-skel-strong" style="width: 78%; height: 26px;" />
                              <span class="ds-skel ds-skel-strong" style="width: 44%; height: 24px;" />
                            </div>

                            <div class="article-meta">
                              <span class="author-link-inline is-article is-static">
                                <span class="mini-avatar is-md ds-skel ds-skel-round" />
                                <span class="ds-skel" style="width: 78px; height: 13px;" />
                              </span>
                              <span class="meta-sep">·</span>
                              <span class="ds-skel ds-skel-soft" style="width: 118px; height: 12px;" />
                              <div class="article-meta-right">
                                <span class="ds-skel ds-skel-soft ds-skel-round" style="width: 52px; height: 24px;" />
                                <span class="ds-skel ds-skel-soft ds-skel-round" style="width: 74px; height: 24px;" />
                              </div>
                            </div>
                          </header>

                          <div class="editorial-article skel-prose-flow">
                            <div class="skel-prose-group">
                              <span class="ds-skel" style="width: 96%; height: 15px;" />
                              <span class="ds-skel" style="width: 91%; height: 15px;" />
                              <span class="ds-skel" style="width: 66%; height: 15px;" />
                            </div>

                            <div class="skel-prose-h2">
                              <span class="ds-skel ds-skel-strong" style="width: 34%; height: 19px;" />
                            </div>

                            <div class="skel-prose-group">
                              <span class="ds-skel" style="width: 100%; height: 15px;" />
                              <span class="ds-skel" style="width: 89%; height: 15px;" />
                              <span class="ds-skel" style="width: 74%; height: 15px;" />
                            </div>

                            <div class="skel-resource-card">
                              <span class="skel-resource-icon ds-skel ds-skel-round" />
                              <div class="skel-resource-info">
                                <span class="ds-skel ds-skel-strong" style="width: 44%; height: 14px;" />
                                <span class="ds-skel ds-skel-soft" style="width: 62%; height: 12px;" />
                              </div>
                              <span class="ds-skel ds-skel-round" style="width: 84px; height: 28px;" />
                            </div>

                            <div class="skel-prose-group">
                              <span class="ds-skel" style="width: 88%; height: 15px;" />
                              <span class="ds-skel" style="width: 52%; height: 15px;" />
                            </div>
                          </div>

                          <footer class="article-end-strip">
                            <div class="article-end-meta">
                              <span class="ds-skel ds-skel-soft" style="width: 156px; height: 12px;" />
                              <span class="meta-sep">·</span>
                              <span class="ds-skel ds-skel-soft" style="width: 72px; height: 12px;" />
                            </div>
                            <div class="article-end-actions">
                              <span class="ds-skel ds-skel-soft ds-skel-round" style="width: 74px; height: 24px;" />
                            </div>
                          </footer>
                        </section>

                        <section class="editorial-surface editorial-discussion-surface" aria-hidden="true">
                          <div class="section-rule-head">
                            <h2>评论</h2>
                            <span class="ds-skel ds-skel-soft" style="width: 20px; height: 13px;" />
                          </div>
                          <ul class="reply-stream">
                            <li v-for="(row, idx) in replySkeletonRows.slice(0, 2)" :key="idx" class="reply-entry is-skeleton">
                              <span class="reply-avatar-skel ds-skel ds-skel-round" />
                              <div class="reply-main">
                                <div class="reply-head">
                                  <span class="ds-skel ds-skel-strong" :style="{width: row.authorWidth, height: '13px'}" />
                                </div>
                                <div class="reply-body skel-reply-body">
                                  <span
                                    v-for="(lineWidth, lineIdx) in row.lines"
                                    :key="lineIdx"
                                    class="ds-skel"
                                    :style="{width: lineWidth, height: '14px'}"
                                  />
                                </div>
                                <div class="reply-meta-foot">
                                  <span class="ds-skel ds-skel-soft" :style="{width: row.timeWidth, height: '11px'}" />
                                </div>
                              </div>
                            </li>
                          </ul>
                        </section>
                      </div>

                      <template v-else-if="postDetail">
                        <!-- 非公开状态私读横幅（审核中 / 未通过 / 已下架） -->
                        <div v-if="privateStatusCopy && detailPrivateMeta" class="private-status-banner" :class="privateStatusCopy.tone">
                    <AlertCircle :size="16" class="private-status-icon" aria-hidden="true" />
                    <div class="private-status-text">
                      <strong>{{ privateStatusCopy.title }}</strong>
                      <p>{{ privateStatusCopy.desc }}</p>
                    </div>
                    <div class="private-status-actions">
                      <n-button
                        v-if="detailPrivateMeta.canEdit"
                        size="small"
                        type="primary"
                        :disabled="detailRemoved"
                        @click="forum.openEditPost(postDetail.id)"
                      >
                        {{ detailPrivateMeta.status === 'rejected' ? '修改并重提' : '修改内容' }}
                      </n-button>
                      <n-button
                        v-if="detailPrivateMeta.canDelete"
                        size="small"
                        secondary
                        type="error"
                        :disabled="detailRemoved"
                        :loading="deletingPostId === postDetail.id"
                        @click="detailDeleteConfirmOpen = true"
                      >
                        删除
                      </n-button>
                    </div>
                  </div>

                  <!-- 吸顶层保持零占位，让切换和回滚不会改变正文位置。 -->
                  <div class="reading-bar-slot">
                    <Transition name="reading-bar">
                      <div v-if="titlePinned" class="reading-bar" :class="{'is-featured': Boolean(postDetail.isFeatured)}">
                        <i class="cat-bar-mark" :class="categoryToneClass(postDetail.category)" aria-hidden="true" />
                        <ForumFeaturedBadge
                          v-if="postDetail.isFeatured"
                          size="xs"
                          :featured-at="postDetail.featuredAt"
                        />
                        <span class="reading-title" :title="postDetail.title">{{ postDetail.title }}</span>
                        <button type="button" class="reading-author-btn" @click="openAuthor(postDetail.authorId)">
                          {{ postDetail.authorName }}
                        </button>
                        <button
                          v-if="isCompactDetail"
                          type="button"
                          class="reading-toc-btn"
                          :class="{'is-active': tocDrawerOpen}"
                          :aria-expanded="tocDrawerOpen"
                          :aria-label="articleHeadings.length > 0 ? '打开文章目录' : '打开页面导航'"
                          @click="tocDrawerOpen = !tocDrawerOpen"
                        >
                          <ListTree :size="14" aria-hidden="true" />
                          <span class="reading-toc-label">{{ articleHeadings.length > 0 ? '目录' : '导航' }}</span>
                        </button>
                        <button v-if="!detailPrivateMeta" type="button" class="reading-replies" aria-label="跳至全部回复" @click="jumpToReplies">
                          <MessageSquare :size="15" aria-hidden="true" />
                          <span>{{ postDetail.replyCount }} 条回复</span>
                        </button>
                        <span
                          v-if="isDetailScrollable"
                          class="reading-bar-progress"
                          :style="{width: `${readingProgress}%`}"
                          aria-hidden="true"
                        />
                      </div>
                    </Transition>
                  </div>

                  <section class="editorial-surface editorial-article-surface">
                    <header
                      ref="articleHeader"
                      class="article-header"
                      :class="{
                        'is-featured': Boolean(postDetail.isFeatured),
                        'has-cover': Boolean(detailCoverUrl && !detailCoverFailed),
                      }"
                    >
                      <!-- ~ 帖子详情定高全幅封面横幅 -->
                      <!-- * 说明：全幅铺满正文面板顶部并严格限制最大高度，兼顾首屏阅读空间与视觉张力 -->
                      <!-- * 交互：点击或回车打开原图大图预览；加载中展示哑光底板并平滑淡入，失败时自动折叠不留空白 -->
                      <button
                        v-if="detailCoverUrl && !detailCoverFailed"
                        type="button"
                        class="article-cover-hero ds-bracket-hover"
                        aria-label="查看完整封面原图"
                        @click="detailCoverLightboxOpen = true"
                      >
                        <span
                          class="ds-media-placeholder"
                          :class="{'is-loading': !detailCoverLoaded, 'is-loaded': detailCoverLoaded}"
                          aria-hidden="true"
                        />
                        <img
                          :key="detailCoverRenderKey"
                          ref="detailCoverImgRef"
                          class="article-cover-image"
                          :class="{'is-loaded': detailCoverLoaded}"
                          :src="detailCoverUrl"
                          alt="文章封面"
                          decoding="async"
                          @load="detailCoverLoaded = true"
                          @error="detailCoverFailed = true"
                        />
                        <span class="article-cover-scrim" aria-hidden="true" />
                        <span class="article-cover-zoom" aria-hidden="true">
                          <ZoomIn :size="12.5" />
                          <span>查看原图</span>
                        </span>
                      </button>

                      <div class="article-top-strip">
                        <div class="article-category">
                          <i class="cat-bar-mark" :class="categoryToneClass(postDetail.category)" aria-hidden="true" />
                          <span>{{ postDetail.category?.name || '未分类' }}</span>
                          <ForumFeaturedBadge
                            v-if="postDetail.isFeatured"
                            size="sm"
                            :featured-at="postDetail.featuredAt"
                          />
                          <n-tag v-if="postDetail.category && !postDetail.category.enabled" size="small" type="warning">原分类已停用</n-tag>
                        </div>

                        <div class="article-reading-stats" aria-label="阅读信息">
                          <span class="stat-pill">
                            <FileText :size="12" aria-hidden="true" />
                            <span>约 {{ articleWordCount }} 字</span>
                          </span>
                          <span class="meta-sep" aria-hidden="true">·</span>
                          <span class="stat-pill">
                            <Clock :size="12" aria-hidden="true" />
                            <span>{{ articleReadMinutes }} 分钟阅读</span>
                          </span>
                          <template v-if="articleResourceBannerText">
                            <span class="meta-sep" aria-hidden="true">·</span>
                            <button type="button" class="stat-pill is-link" @click="jumpToDetailSection('resources')">
                              <Package :size="12" aria-hidden="true" />
                              <span>{{ articleResourceBannerText }}</span>
                            </button>
                          </template>
                        </div>
                      </div>

                      <h1 class="article-title">{{ postDetail.title }}</h1>

                      <div class="article-meta" :class="{'has-title-cover': Boolean(detailAuthorCoverUrl)}">
                        <div v-if="detailAuthorCoverUrl" class="article-meta-backdrop" aria-hidden="true">
                          <img
                            :key="detailAuthorCoverUrl"
                            :src="detailAuthorCoverUrl"
                            alt=""
                            loading="lazy"
                            @error="onDetailCoverError"
                          />
                        </div>
                        <button type="button" class="author-link-inline is-article" @click="openAuthor(postDetail.authorId)">
                          <img
                            class="mini-avatar is-md"
                            :src="resolveUserAvatar(postDetail.authorAvatar)"
                            alt=""
                            @error="handleAvatarError"
                          />
                          <span class="meta-author">{{ postDetail.authorName }}</span>
                          <UserTitleBadge v-if="postDetail.authorTitle" :title="postDetail.authorTitle" size="sm" />
                        </button>
                        <span class="meta-sep" aria-hidden="true">·</span>
                        <time class="type-mono">{{ formatDateTime(postDetail.createdAt) }}</time>

                        <div class="article-meta-right">
                          <!-- ~ 公开帖分享卡片入口 -->
                          <!-- * 交互：点击弹出知乎风分享卡片弹窗，支持图片复制/保存与短链一键复制。 -->
                          <!-- * 边界：审核中、私有或已下架帖子不提供分享入口。 -->
                          <button
                            v-if="!detailPrivateMeta && !detailRemoved && !detailReviewWaiting"
                            type="button"
                            class="meta-action-btn"
                            :aria-expanded="detailShareModalOpen"
                            @click="detailShareModalOpen = true"
                          >
                            <Share2 :size="13" aria-hidden="true" />
                            <span>分享</span>
                          </button>
                          <!-- ~ 原生权限驱动的帖子精华与隐藏治理控件 -->
                          <!-- * 边界：严格受服务端 governanceCapabilities 门禁控制，无权限者完全不渲染 -->
                          <button
                            v-if="canFeatureCurrentPost"
                            type="button"
                            class="meta-action-btn"
                            :class="{'is-featured-active': Boolean(postDetail.isFeatured)}"
                            :disabled="detailRemoved || moderation.loading.value"
                            @click="handleTogglePostFeatured"
                          >
                            <Star :size="13" aria-hidden="true" />
                            <span>{{ postDetail.isFeatured ? '取消精华' : '设为精华' }}</span>
                          </button>
                          <button
                            v-if="canHideCurrentPost"
                            type="button"
                            class="meta-action-btn is-danger"
                            :disabled="detailRemoved || moderation.loading.value"
                            @click="openPostHideModal"
                          >
                            <EyeOff :size="13" aria-hidden="true" />
                            <span>隐藏帖子</span>
                          </button>
                          <template v-if="isOwnPostDetail && !detailPrivateMeta">
                            <button type="button" class="meta-action-btn" :disabled="detailRemoved" @click="forum.openEditPost(postDetail.id)">
                              <Pencil :size="13" aria-hidden="true" />
                              <span>编辑</span>
                            </button>
                            <button type="button" class="meta-action-btn is-danger" :disabled="detailRemoved" @click="detailDeleteConfirmOpen = true">
                              <Trash2 :size="13" aria-hidden="true" />
                              <span>删除</span>
                            </button>
                          </template>
                          <button
                            v-else-if="!detailPrivateMeta"
                            type="button"
                            class="meta-action-btn is-danger"
                            :disabled="detailRemoved"
                            @click="forum.openReport({targetType: 'post', targetId: postDetail.id, title: postDetail.title})"
                          >
                            <Flag :size="12.5" aria-hidden="true" />
                            <span>举报</span>
                          </button>
                          <button v-if="!detailPrivateMeta" type="button" class="reading-replies" @click="jumpToReplies">
                            <MessageSquare :size="14" aria-hidden="true" />
                            <span>{{ postDetail.replyCount }} 条回复</span>
                          </button>
                        </div>
                      </div>
                    </header>

                    <!-- 窄屏正文前单行可折叠目录条（仅正文存在分级标题时渲染） -->
                    <ForumDetailToc
                      v-if="isCompactDetail"
                      variant="inline"
                      :post-id="postDetail.id"
                      :is-private="Boolean(detailPrivateMeta)"
                      :headings="articleHeadings"
                      :active-anchor-id="activeTocAnchorId"
                      :reading-progress="readingProgress"
                      :is-scrollable="isDetailScrollable"
                      :replies-total="totalVisibleRepliesCount"
                      :resource-summary="articleResourceSummary"
                      @jump-heading="jumpToArticleHeading"
                      @jump-section="jumpToDetailSection"
                    />

                    <article class="editorial-article" :aria-label="postDetail.title">
                      <div ref="articleBodyRef" class="article-body">
                        <ForumBodyRenderer
                          :body="postDetail.body"
                          :body-format="postDetail.bodyFormat"
                          allow-text-style
                          :body-blocks="postDetail.bodyBlocks"
                          :resources="postDetail.resources"
                          :mentions="postDetail.mentions"
                          :current-user-id="currentUserId"
                          :busy-action="busyResourceAction"
                          @open-author="openAuthor"
                          @copy-blueprint="forum.handleCopyBlueprint"
                          @import-blueprint="forum.handleImportBlueprint"
                          @import-save="forum.handleImportSave"
                          @import-mod="forum.handleImportMod"
                          @open-thunderstore="forum.handleOpenThunderstore"
                          @report-resource="(res) => forum.openReport({targetType: 'resource', targetId: res.id, title: res.name || `资源 #${res.id}`})"
                        />
                      </div>
                    </article>

                    <footer class="article-end-strip">
                      <div class="article-end-meta">
                        <span>发布于 <time class="type-mono">{{ formatDateTime(postDetail.createdAt) }}</time></span>
                        <span class="meta-sep" aria-hidden="true">·</span>
                        <span>板块：{{ postDetail.category?.name || '未分类' }}</span>
                      </div>

                      <div class="article-end-actions">
                        <button
                          v-if="!detailPrivateMeta"
                          type="button"
                          class="meta-action-btn"
                          :disabled="detailRemoved"
                          @click="jumpToDetailSection('composer')"
                        >
                          <PenLine :size="13" aria-hidden="true" />
                          <span>参与讨论</span>
                        </button>
                        <button
                          v-if="isOwnPostDetail && (!detailPrivateMeta || detailPrivateMeta.canEdit)"
                          type="button"
                          class="meta-action-btn"
                          :disabled="detailRemoved"
                          @click="forum.openEditPost(postDetail.id)"
                        >
                          <Pencil :size="13" aria-hidden="true" />
                          <span>编辑帖子</span>
                        </button>
                      </div>
                    </footer>
                  </section>

                  <!-- 非公开帖暂不展示回复区 -->
                  <div v-if="detailPrivateMeta" class="editorial-surface private-replies-note">
                    帖子公开后将正常开放社区回复。
                  </div>

                  <section v-else class="editorial-surface editorial-discussion-surface" aria-label="帖子讨论区">
                    <div class="editorial-replies" aria-label="回复列表">
                      <div class="section-rule-head">
                        <h2 ref="repliesHeading" tabindex="-1">评论</h2>
                        <span v-if="totalVisibleRepliesCount > 0" class="section-count type-display">{{ totalVisibleRepliesCount }}</span>
                      </div>

                      <div v-if="repliesError" class="forum-state-box is-error">
                        <p>{{ repliesError }}</p>
                        <n-button size="small" secondary :disabled="detailRemoved" @click="forum.loadReplies()">重试</n-button>
                      </div>

                      <ul v-else-if="repliesLoading && replies.length === 0" class="reply-stream" role="status" aria-label="正在加载回复">
                        <li v-for="(row, idx) in replySkeletonRows" :key="idx" class="reply-entry is-skeleton" aria-hidden="true">
                          <span class="reply-avatar-skel ds-skel ds-skel-round" />
                          <div class="reply-main">
                            <div class="reply-head">
                              <span class="ds-skel ds-skel-strong" :style="{width: row.authorWidth, height: '13px'}" />
                            </div>
                            <div class="reply-body skel-reply-body">
                              <span
                                v-for="(lineWidth, lineIdx) in row.lines"
                                :key="lineIdx"
                                class="ds-skel"
                                :style="{width: lineWidth, height: '14px'}"
                              />
                            </div>
                            <div class="reply-meta-foot">
                              <span class="ds-skel ds-skel-soft" :style="{width: row.timeWidth, height: '11px'}" />
                            </div>
                          </div>
                        </li>
                      </ul>

                      <ForumReplyTransitionList v-else class="reply-stream" :animate="animateReplies">
                        <li v-if="replies.length === 0" key="empty-replies" class="replies-hint">
                          还没有评论，在下方写下第一条讨论。
                        </li>
                        <li
                          v-for="reply in replies"
                          :key="reply.id"
                          class="reply-entry"
                          :data-reply-id="reply.id"
                          :class="{'is-review-target': focusedReplyId === reply.id}"
                          tabindex="-1"
                        >
                          <button
                            type="button"
                            class="reply-avatar-btn"
                            :aria-label="`查看 ${reply.authorName} 的主页`"
                            @click="openAuthor(reply.authorId)"
                          >
                            <img
                              class="reply-avatar"
                              :src="resolveUserAvatar(reply.authorAvatar)"
                              alt=""
                              loading="lazy"
                              @error="handleAvatarError"
                            />
                          </button>

                          <div class="reply-main">
                            <div class="reply-head">
                              <div class="reply-author">
                                <button type="button" class="reply-author-name" @click="openAuthor(reply.authorId)">
                                  {{ reply.authorName }}
                                </button>
                                <UserTitleBadge v-if="reply.authorTitle" :title="reply.authorTitle" size="xs" />
                                <span v-if="isPostAuthorReply(reply, postDetail)" class="reply-op-badge">楼主</span>
                              </div>
                            </div>

                            <div class="reply-body">
                              <ForumBodyRenderer
                                :body="reply.body"
                                :body-format="reply.bodyFormat"
                                :body-blocks="reply.bodyBlocks"
                                :resources="reply.resources"
                                :mentions="reply.mentions"
                                :current-user-id="currentUserId"
                                :busy-action="busyResourceAction"
                                @open-author="openAuthor"
                                @report-resource="(res) => forum.openReport({targetType: 'resource', targetId: res.id, title: res.name || `资源 #${res.id}`})"
                              />
                            </div>

                            <div class="reply-meta-foot">
                              <time class="reply-time type-mono" :title="formatDateTime(reply.createdAt)">
                                {{ formatChronicleTime(reply.createdAt) }}
                              </time>
                              <button
                                type="button"
                                class="reply-action-btn"
                                :disabled="detailRemoved || deletingReplyId === reply.id"
                                @click="handleTriggerReply(reply)"
                              >
                                回复
                              </button>
                              <n-popconfirm
                                v-if="isOwnReply(reply)"
                                :show="withdrawConfirmReplyId === reply.id"
                                positive-text="确认撤回"
                                negative-text="取消"
                                :positive-button-props="{type: 'error', loading: deletingReplyId === reply.id}"
                                @update:show="(open: boolean) => setWithdrawConfirmOpen(reply.id, open)"
                                @positive-click="handleConfirmWithdrawReply(reply)"
                              >
                                <template #trigger>
                                  <button
                                    type="button"
                                    class="reply-withdraw-btn"
                                    :class="{'is-active': withdrawConfirmReplyId === reply.id || deletingReplyId === reply.id}"
                                    :disabled="detailRemoved || deletingReplyId > 0"
                                  >
                                    {{ deletingReplyId === reply.id ? '撤回中…' : '撤回' }}
                                  </button>
                                </template>
                                {{ getWithdrawConfirmText(reply) }}
                              </n-popconfirm>
                              <button
                                v-else
                                type="button"
                                class="reply-report-btn"
                                :disabled="detailRemoved"
                                @click="forum.openReport({targetType: 'reply', targetId: reply.id, title: `${reply.authorName} 的回复`})"
                              >
                                举报
                              </button>
                              <template v-if="!isOwnReply(reply)">
                                <button
                                  v-if="canWithdrawOtherReply"
                                  type="button"
                                  class="reply-mod-btn is-warning"
                                  :disabled="detailRemoved || moderation.loading.value"
                                  @click="openReplyGovernanceModal('withdraw-reply', reply)"
                                >
                                  <Undo2 :size="11.5" aria-hidden="true" />
                                  <span>版务撤回</span>
                                </button>
                                <button
                                  v-if="canHideOtherReply"
                                  type="button"
                                  class="reply-mod-btn is-danger"
                                  :disabled="detailRemoved || moderation.loading.value"
                                  @click="openReplyGovernanceModal('hide-reply', reply)"
                                >
                                  <EyeOff :size="11.5" aria-hidden="true" />
                                  <span>隐藏回复</span>
                                </button>
                              </template>
                            </div>

                            <!-- ~ 主楼下层子回复线程轨与行内回复框 -->
                            <!-- * 说明：去除嵌套灰框与多余横向分割线，改以克制的左侧 2px 线程导轨组织二级讨论 -->
                            <!-- * 交互：折叠态最多展示 3 条子回复，超出部分隐藏并支持点击展开（10 条/页）与收起；30 秒轮询静默同步并附带进出动效 -->
                            <!-- * 依赖：childThreads、inlineReplyDraft、animateChildReplies、ForumReplyTransitionList 与 ForumEditor -->
                            <!-- * 边界：删除自动填入的初始 @ 胶囊后自动解除 replyToReplyId，允许按主楼发表或随时取消 -->
                            <div v-if="hasChildThreadSection(reply)" class="reply-children-shell">
                              <ForumReplyTransitionList
                                v-if="getVisibleChildReplies(reply).length > 0"
                                class="reply-children-list"
                                :animate="animateChildReplies"
                                stagger
                              >
                                <li
                                  v-for="child in getVisibleChildReplies(reply)"
                                  :key="child.id"
                                  class="reply-child-entry"
                                  :data-reply-id="child.id"
                                  :class="{'is-review-target': focusedReplyId === child.id}"
                                  tabindex="-1"
                                >
                                  <button
                                    type="button"
                                    class="reply-avatar-btn is-child"
                                    :aria-label="`查看 ${resolveReplyAuthorDisplay(child).name} 的主页`"
                                    @click="openAuthor(child.authorId)"
                                  >
                                    <img
                                      class="reply-avatar is-child"
                                      :src="resolveUserAvatar(resolveReplyAuthorDisplay(child).avatar)"
                                      alt=""
                                      loading="lazy"
                                      @error="handleAvatarError"
                                    />
                                  </button>

                                  <div class="reply-main">
                                    <div class="reply-head is-child">
                                      <div class="reply-author">
                                        <button type="button" class="reply-author-name" @click="openAuthor(child.authorId)">
                                          {{ resolveReplyAuthorDisplay(child).name }}
                                        </button>
                                        <UserTitleBadge v-if="child.authorTitle" :title="child.authorTitle" size="xs" />
                                        <span v-if="isPostAuthorReply(child, postDetail)" class="reply-op-badge">楼主</span>
                                      </div>
                                    </div>

                                    <div class="reply-body is-child">
                                      <ForumBodyRenderer
                                        :body="child.body"
                                        :body-format="child.bodyFormat"
                                        :body-blocks="child.bodyBlocks"
                                        :resources="child.resources"
                                        :mentions="child.mentions"
                                        :current-user-id="currentUserId"
                                        :busy-action="busyResourceAction"
                                        @open-author="openAuthor"
                                        @report-resource="(res) => forum.openReport({targetType: 'resource', targetId: res.id, title: res.name || `资源 #${res.id}`})"
                                      />
                                    </div>

                                    <div class="reply-meta-foot is-child">
                                      <time class="reply-time type-mono" :title="formatDateTime(child.createdAt)">
                                        {{ formatChronicleTime(child.createdAt) }}
                                      </time>
                                      <button
                                        type="button"
                                        class="reply-action-btn"
                                        :disabled="detailRemoved || deletingReplyId === child.id"
                                        @click="handleTriggerReply(child)"
                                      >
                                        回复
                                      </button>
                                      <n-popconfirm
                                        v-if="isOwnReply(child)"
                                        :show="withdrawConfirmReplyId === child.id"
                                        positive-text="确认撤回"
                                        negative-text="取消"
                                        :positive-button-props="{type: 'error', loading: deletingReplyId === child.id}"
                                        @update:show="(open: boolean) => setWithdrawConfirmOpen(child.id, open)"
                                        @positive-click="handleConfirmWithdrawReply(child)"
                                      >
                                        <template #trigger>
                                          <button
                                            type="button"
                                            class="reply-withdraw-btn"
                                            :class="{'is-active': withdrawConfirmReplyId === child.id || deletingReplyId === child.id}"
                                            :disabled="detailRemoved || deletingReplyId > 0"
                                          >
                                            {{ deletingReplyId === child.id ? '撤回中…' : '撤回' }}
                                          </button>
                                        </template>
                                        {{ getWithdrawConfirmText(child) }}
                                      </n-popconfirm>
                                      <button
                                        v-else
                                        type="button"
                                        class="reply-report-btn"
                                        :disabled="detailRemoved"
                                        @click="forum.openReport({targetType: 'reply', targetId: child.id, title: `${child.authorName} 的回复`})"
                                      >
                                        举报
                                      </button>
                                      <template v-if="!isOwnReply(child)">
                                        <button
                                          v-if="canWithdrawOtherReply"
                                          type="button"
                                          class="reply-mod-btn is-warning"
                                          :disabled="detailRemoved || moderation.loading.value"
                                          @click="openReplyGovernanceModal('withdraw-reply', child)"
                                        >
                                          <Undo2 :size="11.5" aria-hidden="true" />
                                          <span>版务撤回</span>
                                        </button>
                                        <button
                                          v-if="canHideOtherReply"
                                          type="button"
                                          class="reply-mod-btn is-danger"
                                          :disabled="detailRemoved || moderation.loading.value"
                                          @click="openReplyGovernanceModal('hide-reply', child)"
                                        >
                                          <EyeOff :size="11.5" aria-hidden="true" />
                                          <span>隐藏回复</span>
                                        </button>
                                      </template>
                                    </div>
                                  </div>
                                </li>
                              </ForumReplyTransitionList>

                              <div v-if="childThreads[reply.id]?.loading" class="reply-children-status">
                                <OrbitalLoader size="xs" inline label="加载中…" />
                              </div>
                              <div v-else-if="childThreads[reply.id]?.error" class="reply-children-status is-error">
                                <span>{{ childThreads[reply.id].error }}</span>
                                <button
                                  type="button"
                                  class="reply-children-toggle"
                                  @click="forum.loadReplyChildren(reply.id, childThreads[reply.id].page, true)"
                                >
                                  重试
                                </button>
                              </div>

                              <div
                                v-if="!childThreads[reply.id]?.expanded && getRemainingCollapsedChildren(reply) > 0"
                                class="reply-children-footer"
                              >
                                <button
                                  type="button"
                                  class="reply-children-toggle"
                                  :disabled="detailRemoved"
                                  @click="forum.loadReplyChildren(reply.id, 1)"
                                >
                                  <ChevronDown :size="13" aria-hidden="true" />
                                  <span>展开其余 {{ getRemainingCollapsedChildren(reply) }} 条回复</span>
                                </button>
                              </div>

                              <div v-else-if="childThreads[reply.id]?.expanded" class="reply-children-footer is-expanded">
                                <n-pagination
                                  v-if="childThreads[reply.id].total > childThreads[reply.id].pageSize"
                                  size="small"
                                  :page="childThreads[reply.id].page"
                                  :page-size="childThreads[reply.id].pageSize"
                                  :item-count="childThreads[reply.id].total"
                                  :disabled="detailRemoved || childThreads[reply.id].loading"
                                  @update:page="(page) => forum.changeReplyChildrenPage(reply.id, page)"
                                />
                                <button
                                  type="button"
                                  class="reply-children-toggle"
                                  :disabled="childThreads[reply.id].loading"
                                  @click="forum.collapseReplyChildren(reply.id)"
                                >
                                  <ChevronUp :size="13" aria-hidden="true" />
                                  <span>收起</span>
                                </button>
                              </div>

                              <div v-if="inlineReplyDraft.rootReplyId === reply.id" class="reply-inline-composer">
                                <ForumEditor
                                  :ref="(el) => bindInlineReplyEditor(reply.id, el)"
                                  v-model="inlineReplyDraft.body"
                                  v-model:reply-to-reply-id="inlineReplyDraft.replyToReplyId"
                                  :bindings="inlineReplyDraft.bindings"
                                  mode="reply"
                                  compact
                                  :post-id="currentPostId"
                                  :local-participants="mentionLocalParticipants"
                                  :min-height="58"
                                  :disabled="inlineReplyDraft.submitting || detailRemoved"
                                  placeholder="写下回复，输入 @ 可提及他人…"
                                >
                                  <template #actions>
                                    <span v-if="inlineReplyDraft.lastError" class="composer-error">{{ inlineReplyDraft.lastError }}</span>
                                    <n-button
                                      quaternary
                                      size="small"
                                      :disabled="inlineReplyDraft.submitting"
                                      @click="forum.closeInlineReply()"
                                    >
                                      取消
                                    </n-button>
                                    <n-button
                                      type="primary"
                                      size="small"
                                      :loading="inlineReplyDraft.submitting"
                                      :disabled="detailRemoved"
                                      @click="forum.submitInlineReply()"
                                    >
                                      {{ inlineReplyDraft.lastError ? '重试' : '回复' }}
                                    </n-button>
                                  </template>
                                </ForumEditor>
                              </div>
                            </div>
                          </div>
                        </li>
                      </ForumReplyTransitionList>

                      <footer v-if="repliesTotal > repliesPageSize" class="chronicle-pager">
                        <n-pagination
                          :page="repliesPage"
                          :page-size="repliesPageSize"
                          :item-count="repliesTotal"
                          :disabled="detailRemoved"
                          @update:page="forum.changeRepliesPage"
                        />
                      </footer>
                    </div>

                    <section ref="composerSectionRef" class="editorial-composer" aria-label="发表回复">
                      <ForumMuteBanner
                        v-if="selfMuteStatus?.muted"
                        class="composer-mute-banner"
                        variant="self"
                        compact
                        :mute="selfMuteStatus"
                      />
                      <p v-if="replyDraft.lastError" class="composer-error is-block">{{ replyDraft.lastError }}</p>

                      <ForumEditor
                        v-model="replyDraft.body"
                        :bindings="replyDraft.bindings"
                        mode="reply"
                        compact
                        :post-id="currentPostId"
                        :local-participants="mentionLocalParticipants"
                        :min-height="72"
                        :disabled="replyDraft.submitting || detailRemoved"
                        placeholder="写下你的想法，输入 @ 可提及他人…"
                      >
                        <template #actions>
                          <n-button
                            v-if="hasReplyDraftContent"
                            quaternary
                            size="small"
                            :disabled="replyDraft.submitting || detailRemoved"
                            @click="forum.resetReplyDraft()"
                          >
                            清空
                          </n-button>
                          <n-button
                            type="primary"
                            size="small"
                            :loading="replyDraft.submitting"
                            :disabled="detailRemoved"
                            @click="forum.submitReply()"
                          >
                            {{ replyDraft.lastError ? '重试' : '回复' }}
                          </n-button>
                        </template>
                      </ForumEditor>
                    </section>
                  </section>
                      </template>
                    </div>
                  </PageTransition>
                </div>
              </div>
            </div>
          </div>

          <!-- ~ 详情页右下角悬浮操作坞 -->
          <aside class="detail-floating-dock" aria-label="帖子操作">
            <Transition name="float-btn">
              <n-tooltip v-if="showBackToTop" placement="left">
                <template #trigger>
                  <button
                    type="button"
                    class="floating-icon-btn ds-bracket-hover"
                    aria-label="回到顶部"
                    @click="scrollDetailToTop"
                  >
                    <ArrowUp :size="16" />
                  </button>
                </template>
                回到顶部
              </n-tooltip>
            </Transition>

            <n-tooltip v-if="isCompactDetail && postDetail" placement="left">
              <template #trigger>
                <button
                  type="button"
                  class="floating-icon-btn ds-bracket-hover"
                  :class="{'is-active': tocDrawerOpen}"
                  :aria-expanded="tocDrawerOpen"
                  :aria-label="articleHeadings.length > 0 ? '打开文章目录' : '打开页面导航'"
                  @click="tocDrawerOpen = !tocDrawerOpen"
                >
                  <ListTree :size="15" />
                </button>
              </template>
              {{ articleHeadings.length > 0 ? '文章目录' : '页面导航' }}
            </n-tooltip>

            <n-tooltip placement="left">
              <template #trigger>
                <button
                  type="button"
                  class="floating-icon-btn ds-bracket-hover"
                  :class="{'is-spinning': detailLoading || repliesLoading || detailReviewWaiting?.phase === 'polling'}"
                  :disabled="detailRemoved || detailLoading || repliesLoading || detailReviewWaiting?.phase === 'polling'"
                  aria-label="刷新帖子"
                  @click="handleRefreshCurrentDetail"
                >
                  <RefreshCw :size="15" />
                </button>
              </template>
              刷新帖子
            </n-tooltip>

            <!-- ~ 详情悬浮坞分享卡片入口 -->
            <!-- * 边界：与标题区分享入口共用同一公开可见条件，样式与其他悬浮操作按钮保持一致。 -->
            <n-tooltip
              v-if="postDetail && !detailPrivateMeta && !detailRemoved && !detailReviewWaiting"
              placement="left"
            >
              <template #trigger>
                <button
                  type="button"
                  class="floating-icon-btn ds-bracket-hover"
                  :class="{'is-active': detailShareModalOpen}"
                  :aria-expanded="detailShareModalOpen"
                  aria-label="分享帖子"
                  @click="detailShareModalOpen = true"
                >
                  <Share2 :size="15" />
                </button>
              </template>
              分享帖子
            </n-tooltip>

            <n-tooltip v-if="postDetail && isOwnPostDetail && (!detailPrivateMeta || detailPrivateMeta.canEdit)" placement="left">
              <template #trigger>
                <button
                  type="button"
                  class="floating-icon-btn ds-bracket-hover"
                  :disabled="detailRemoved"
                  aria-label="编辑帖子"
                  @click="forum.openEditPost(postDetail.id)"
                >
                  <Pencil :size="15" />
                </button>
              </template>
              编辑帖子
            </n-tooltip>

            <n-tooltip v-if="postDetail && isOwnPostDetail" placement="left">
              <template #trigger>
                <button
                  type="button"
                  class="floating-icon-btn is-danger ds-bracket-hover"
                  :disabled="detailRemoved"
                  aria-label="删除帖子"
                  @click="detailDeleteConfirmOpen = true"
                >
                  <Trash2 :size="15" />
                </button>
              </template>
              删除帖子
            </n-tooltip>

            <n-tooltip v-else-if="postDetail && !detailPrivateMeta" placement="left">
              <template #trigger>
                <button
                  type="button"
                  class="floating-icon-btn is-danger ds-bracket-hover"
                  :disabled="detailRemoved"
                  aria-label="举报帖子"
                  @click="forum.openReport({targetType: 'post', targetId: postDetail.id, title: postDetail.title})"
                >
                  <Flag :size="15" />
                </button>
              </template>
              举报帖子
            </n-tooltip>

            <n-tooltip placement="left">
              <template #trigger>
                <button
                  type="button"
                  class="floating-icon-btn ds-bracket-hover"
                  :aria-label="backButtonLabel"
                  @click="forum.goBack(false)"
                >
                  <CornerUpLeft :size="16" />
                </button>
              </template>
              {{ backButtonLabel }}
            </n-tooltip>
          </aside>

          <!-- ~ 窄屏侧滑目录、导航与最近打开抽屉 -->
          <!-- * 说明：在窄屏单栏模式下提供随时可唤出的完整目录树、页面结构锚点与最近打开标签切换列表，避免将侧栏卡片堆叠在正文上方 -->
          <!-- * 交互：点击悬浮坞或吸顶阅读栏目录按钮滑出；点击遮罩、按 Escape 或选择任意跳转项/最近标签后自动收起 -->
          <!-- * 依赖：isCompactDetail、tocDrawerOpen、postDetail、recentPosts、ForumDetailToc 与 ForumDetailRecentTabs -->
          <!-- * 边界：切回宽屏双栏、切换帖子或离开详情视图时自动关闭 -->
          <Transition name="toc-backdrop">
            <div
              v-if="isCompactDetail && tocDrawerOpen && postDetail"
              class="detail-toc-backdrop"
              aria-hidden="true"
              @click="tocDrawerOpen = false"
            />
          </Transition>
          <Transition name="toc-drawer">
            <aside
              v-if="isCompactDetail && tocDrawerOpen && postDetail"
              class="detail-toc-drawer"
              role="dialog"
              aria-modal="true"
              :aria-label="articleHeadings.length > 0 ? '文章目录' : '页面导航'"
            >
              <ForumDetailToc
                variant="drawer"
                :post-id="postDetail.id"
                :is-private="Boolean(detailPrivateMeta)"
                :headings="articleHeadings"
                :active-anchor-id="activeTocAnchorId"
                :reading-progress="readingProgress"
                :is-scrollable="isDetailScrollable"
                :replies-total="repliesTotal || postDetail.replyCount"
                :resource-summary="articleResourceSummary"
                @jump-heading="jumpToArticleHeading"
                @jump-section="jumpToDetailSection"
                @close="tocDrawerOpen = false"
              />
              <ForumDetailRecentTabs
                variant="drawer"
                :tabs="recentPosts"
                :active-post-id="currentPostId"
                @select-tab="handleSelectRecentTab"
                @close-tab="handleCloseRecentTab"
                @close-others="handleCloseOtherRecentTabs"
              />
            </aside>
          </Transition>
          </div>
        </div>

        <!-- ~ 视图三：作者主页（本人主页集成帖子管理与本地草稿箱，访客视角展示公开帖子流） -->
        <div v-else-if="viewMode === 'author'" key="author" class="forum-stage-frame">
          <div class="forum-stage-view">
          <ForumAuthorView
            :profile="authorProfile"
            :profile-loading="authorProfileLoading"
            :profile-error="authorProfileError"
            :posts="authorPosts"
            :posts-total="authorPostsTotal"
            :posts-page="authorPostsPage"
            :posts-page-size="authorPostsPageSize"
            :posts-loading="authorPostsLoading"
            :animate-posts="animateAuthorPosts"
            :posts-error="authorPostsError"
            :search="authorSearch"
            :sort="authorSort"
            :is-self="isOwnAuthorProfile"
            :overview="myOverview"
            :overview-loading="myOverviewLoading"
            :my-section="mySection"
            :my-status="myStatus"
            :my-search="mySearch"
            :my-posts="myPosts"
            :my-posts-total="myPostsTotal"
            :my-posts-page="myPostsPage"
            :my-posts-page-size="myPostsPageSize"
            :my-posts-loading="myPostsLoading"
            :animate-my-posts="animateMyPosts"
            :my-posts-error="myPostsError"
            :deleting-post-id="deletingPostId"
            :local-drafts="localDrafts"
            :local-drafts-loading="localDraftsLoading"
            :back-label="backButtonLabel"
            :show-back="showAuthorBack"
            :banner-uploading="authorBannerMutating"
            @back="forum.goBack(false)"
            @retry-profile="forum.loadAuthorProfile(undefined, true)"
            @retry-posts="forum.loadAuthorPosts(authorPostsPage, true)"
            @update:search="forum.setAuthorSearch"
            @update:sort="forum.setAuthorSort"
            @change-page="forum.changeAuthorPostsPage"
            @open-post="forum.openPostDetail($event)"
            @update:my-section="forum.setMySection"
            @update:my-status="forum.setMyStatus"
            @update:my-search="forum.setMySearch"
            @change-my-page="forum.changeMyPostsPage"
            @refresh-self="forum.refreshSelfStudio()"
            @open-my-post="openMyPostItem"
            @edit-post="forum.openEditPost($event)"
            @delete-post="forum.deleteMyPost($event)"
            @open-draft="forum.openLocalDraft($event)"
            @delete-draft="forum.deleteDraft($event)"
            @select-studio-filter="(status, section) => forum.selectSelfStudioFilter(status, section)"
            @open-compose="forum.openCompose()"
            @upload-banner="handleUploadAuthorBanner"
            @delete-banner="forum.deleteMyProfileBanner()"
            @open-titles="forum.openTitleDrawer()"
          />
          </div>
        </div>

        <!-- ~ 视图四：金山文档风宽屏发帖与编辑工作台 -->
        <div v-else key="compose" class="forum-stage-view">
          <ForumPostEditorView
            :draft="postDraft"
            :enabled-categories="enabledCategories"
            :back-label="backButtonLabel"
            :mute-status="selfMuteStatus"
            @back="forum.goBack(false)"
            @reset="forum.resetPostDraft()"
            @save-draft="forum.saveCurrentDraft()"
            @submit="forum.submitPost()"
            @retry-load="forum.openEditPost(postDraft.editingPostId)"
            @remove-plain-resource="forum.removePlainKeepResource($event)"
          />
        </div>
      </PageTransition>
    </div>

    <ForumReportModal
      v-model:show="reportModalOpen"
      :target="reportTarget"
      :submitting="reportSubmitting"
      @submit="forum.submitReport"
    />

    <ForumGovernanceModal
      v-model:show="governanceModalOpen"
      :intent="governanceIntent"
      @done="handleGovernanceDone"
    />

    <ForumShareModal
      v-model:show="detailShareModalOpen"
      :post="postDetail"
    />

    <ForumTitleDrawer
      v-model:show="titleDrawerOpen"
      :center="myTitleCenter"
      :loading="myTitlesLoading"
      :error="myTitlesError"
      :unsupported="myTitlesUnsupported"
      :equipping-code="equippingTitleCode"
      :display-name="accountUser?.nickName?.trim() || '戴森球玩家'"
      :avatar-source="accountUser?.headerImg ?? ''"
      @refresh="forum.loadMyTitles(true)"
      @equip="forum.equipTitle"
    />

    <!-- 详情页封面原图预览弹窗 -->
    <n-modal
      v-model:show="detailCoverLightboxOpen"
      preset="card"
      :title="postDetail ? `${postDetail.title} · 封面原图` : '文章封面'"
      style="width: min(92vw, 980px);"
    >
      <div v-if="detailCoverUrl && !detailCoverFailed" class="article-cover-lightbox">
        <div class="article-cover-lightbox-frame" :class="{'is-loading': detailCoverLightboxLoading}">
          <ForumMediaImage
            :src="detailCoverUrl"
            alt="文章封面原图"
            mode="intrinsic"
            loading="eager"
            @state-change="detailCoverLightboxLoading = $event === 'loading'"
          />
        </div>
      </div>
    </n-modal>

    <!-- 详情页删帖确认弹窗 -->
    <n-modal
      v-model:show="detailDeleteConfirmOpen"
      preset="card"
      title="确认删除帖子"
      style="width: min(92vw, 430px);"
    >
      <div v-if="postDetail" class="detail-delete-body">
        <p>确定要永久删除帖子<strong>「{{ postDetail.title }}」</strong>吗？</p>
        <p class="detail-delete-note">
          删除后内容无法恢复
          <template v-if="postDetail.replyCount > 0">，该帖下的 {{ postDetail.replyCount }} 条回复也会一并移除</template>
          <template v-if="detailPrivateMeta && detailPrivateMeta.storageBytes > 0">，并立即释放 {{ formatFileSize(detailPrivateMeta.storageBytes) }} 托管空间</template>
          。
        </p>
      </div>
      <template #footer>
        <div class="detail-delete-footer">
          <n-button secondary @click="detailDeleteConfirmOpen = false">取消</n-button>
          <n-button type="error" :loading="Boolean(deletingPostId)" @click="confirmDeleteCurrentDetail">确认删除</n-button>
        </div>
      </template>
    </n-modal>
  </section>
</template>

<style scoped lang="scss">
.forum-view-host {
  height: 100%;
}

.forum-page {
  position: relative;
  display: flex;
  flex-direction: column;
  width: 100%;
  height: 100%;
  min-height: 0;
  overflow: hidden;
  padding: 0;
  color: var(--ds-text-primary);

  &.is-padded {
    padding: clamp(12px, 1.8vw, 22px) var(--ds-page-padding-x) 0;
  }
}

// 说明：将常规视图外围留白归属到各过渡分支自身，确保发帖工作台（全幅）与常规视图之间执行 out-in 过渡时，
//       退场视图不会因父容器 padding 立即跳变而发生内缩、拉伸或触发二次排版。
.forum-stage-frame {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  padding: clamp(12px, 1.8vw, 22px) var(--ds-page-padding-x) 0;
  overflow: hidden;
}

.forum-stage-view {
  position: relative;
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  overflow: hidden;
}

.forum-empty-gate {
  margin: auto;
  text-align: center;
  max-width: 420px;

  h2 {
    margin: 0 0 10px;
    font-size: 19px;
    font-weight: 700;
  }

  p {
    margin: 0;
    font-size: 13px;
    color: var(--ds-text-muted);
    line-height: 1.8;
  }
}

// =============== 单行分类命令轨 ===============
// 说明：统一 44px 基准行高使左侧「分类 + 只看精华」筛选组与右侧「搜索 + 视图切换 + 刷新」工具组严格共线居中，
//       去除多余套框与双层描边，保持克制原生桌面工具质感。
.forum-command-rail {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  min-height: 44px;
  border-bottom: 1px solid var(--ds-border-subtle);
  flex-shrink: 0;
}

.rail-filters {
  display: flex;
  align-items: stretch;
  gap: 14px;
  min-width: 0;
  align-self: stretch;
}

.category-tabs {
  display: flex;
  align-items: stretch;
  flex-wrap: wrap;
  gap: 20px;
  min-width: 0;
}

.category-tab {
  position: relative;
  display: inline-flex;
  align-items: center;
  min-height: 44px;
  padding: 0 2px;
  border: none;
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 13.5px;
  font-weight: 500;
  line-height: 1;
  white-space: nowrap;
  cursor: pointer;
  transition: color 140ms ease;

  @media (hover: hover) and (pointer: fine) {
    &:hover {
      color: var(--ds-text-primary);
    }
  }

  &:focus-visible {
    outline: 1.5px solid var(--ds-focus-ring);
    outline-offset: -4px;
    border-radius: 3px;
  }

  &.is-active {
    color: var(--ds-text-primary);
    font-weight: 600;

    &::after {
      content: '';
      position: absolute;
      left: 0;
      right: 0;
      bottom: -1px;
      height: 2px;
      border-radius: 1px;
      background: var(--ds-brand);
    }
  }

  &.is-skeleton {
    cursor: default;
    pointer-events: none;
  }
}

.rail-divider {
  align-self: center;
  width: 1px;
  height: 14px;
  background: var(--ds-border-default);
  flex-shrink: 0;
}

.rail-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
  min-width: 0;
}

.featured-filter-btn {
  align-self: center;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  height: 28px;
  padding: 0 9px;
  border: 1px solid transparent;
  border-radius: 5px;
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 13px;
  font-weight: 500;
  line-height: 1;
  white-space: nowrap;
  flex-shrink: 0;
  cursor: pointer;
  transition:
    color 140ms ease,
    background-color 140ms ease,
    border-color 140ms ease,
    transform 120ms cubic-bezier(0.23, 1, 0.32, 1);

  @media (hover: hover) and (pointer: fine) {
    &:hover {
      color: var(--ds-text-primary);
      background: var(--ds-hover-bg);
    }
  }

  &:active {
    transform: scale(0.97);
  }

  &:focus-visible {
    outline: 1.5px solid var(--ds-focus-ring);
    outline-offset: 1px;
  }

  &.is-active {
    border-color: color-mix(in srgb, var(--ds-featured-accent) 34%, transparent);
    background: color-mix(in srgb, var(--ds-featured-accent) 11%, transparent);
    color: var(--ds-featured-text);
    font-weight: 600;

    .featured-filter-icon {
      color: var(--ds-featured-accent);
      fill: currentColor;
    }

    @media (hover: hover) and (pointer: fine) {
      &:hover {
        border-color: color-mix(in srgb, var(--ds-featured-accent) 52%, transparent);
        background: color-mix(in srgb, var(--ds-featured-accent) 16%, transparent);
      }
    }
  }
}

.featured-filter-icon {
  flex-shrink: 0;
  color: currentColor;
  transition: color 140ms ease;
}

.forum-search-pill {
  position: relative;
  display: inline-flex;
  align-items: center;
  width: clamp(190px, 21vw, 248px);
  height: 30px;
  padding: 0 6px 0 9px;
  border-radius: 5px;
  border: 1px solid var(--ds-border-subtle);
  background: color-mix(in srgb, var(--ds-text-primary) 3.5%, transparent);
  transition: border-color 140ms ease, background-color 140ms ease;

  @media (hover: hover) and (pointer: fine) {
    &:hover {
      border-color: var(--ds-border-default);
      background: color-mix(in srgb, var(--ds-text-primary) 5%, transparent);
    }
  }

  &:focus-within {
    border-color: var(--ds-border-strong);
    background: var(--ds-bg-panel-elevated);
  }

  input {
    flex: 1;
    min-width: 0;
    border: none;
    outline: none;
    background: transparent;
    color: var(--ds-text-primary);
    font: inherit;
    font-size: 12.5px;
    line-height: 1.4;
    padding: 0 5px;

    &::placeholder {
      color: var(--ds-text-muted);
    }
  }
}

.forum-search-icon {
  color: var(--ds-text-muted);
  flex-shrink: 0;
}

.forum-search-clear {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  padding: 0;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  flex-shrink: 0;
  transition: color 140ms ease, background-color 140ms ease;

  @media (hover: hover) and (pointer: fine) {
    &:hover {
      color: var(--ds-text-primary);
      background: var(--ds-hover-bg);
    }
  }
}

.layout-view-switch {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  height: 30px;
  padding: 2px;
  border-radius: 5px;
  background: color-mix(in srgb, var(--ds-text-primary) 4.5%, transparent);
  flex-shrink: 0;
}

.layout-switch-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  padding: 0;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  transition:
    color 140ms ease,
    background-color 140ms ease,
    box-shadow 140ms ease,
    transform 120ms cubic-bezier(0.23, 1, 0.32, 1);

  @media (hover: hover) and (pointer: fine) {
    &:hover:not(.is-active) {
      color: var(--ds-text-primary);
    }
  }

  &:active {
    transform: scale(0.95);
  }

  &:focus-visible {
    outline: 1.5px solid var(--ds-focus-ring);
    outline-offset: -1px;
  }

  &.is-active {
    background: var(--ds-bg-panel-elevated);
    color: var(--ds-text-primary);
    box-shadow: 0 1px 2px rgb(0 0 0 / 0.08), 0 0 0 0.5px var(--ds-border-subtle);
  }
}

:root[data-theme='dark'] .layout-switch-btn.is-active {
  background: var(--ds-active-bg);
  color: var(--ds-brand);
  box-shadow: none;
}

.rail-refresh-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  padding: 0;
  border: none;
  border-radius: 5px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  flex-shrink: 0;
  transition:
    color 140ms ease,
    background-color 140ms ease,
    transform 120ms cubic-bezier(0.23, 1, 0.32, 1);

  @media (hover: hover) and (pointer: fine) {
    &:hover:not(:disabled) {
      color: var(--ds-text-primary);
      background: var(--ds-hover-bg);
    }
  }

  &:active:not(:disabled) {
    transform: scale(0.94);
  }

  &:focus-visible {
    outline: 1.5px solid var(--ds-focus-ring);
    outline-offset: 1px;
  }

  &:disabled {
    cursor: default;
  }

  &.is-loading svg {
    animation: forum-spin 0.85s linear infinite;
  }
}

// =============== 广场帖子流 ===============
.chronicle-stage {
  container: forum-plaza / inline-size;
  position: relative;
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
}

// 独立浮层保留列表几何尺寸，用户应用新数据后再主动回到顶部。
.forum-list-update,
.forum-detail-unavailable {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 10px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-primary);
  font-size: 13px;
}

.forum-list-update {
  position: absolute;
  inset: 8px auto auto 50%;
  z-index: 2;
  translate: -50% 0;
  white-space: nowrap;

  &:hover {
    border-color: var(--ds-brand);
  }

  &:focus-visible {
    outline: 1px solid var(--ds-brand);
    outline-offset: 2px;
  }
}

.forum-detail-unavailable {
  flex: none;
  justify-content: space-between;
  gap: 12px;
  margin: 0 0 8px;

  :deep(.n-button) {
    flex: none;
  }
}

.forum-cache-notice-enter-active,
.forum-cache-notice-leave-active {
  transition: opacity 140ms ease;
}

.forum-cache-notice-enter-from,
.forum-cache-notice-leave-to {
  opacity: 0;
}

.ds-page-animations-off .forum-cache-notice-enter-active,
.ds-page-animations-off .forum-cache-notice-leave-active {
  transition: none;
}

@media (prefers-reduced-motion: reduce) {
  .forum-cache-notice-enter-active,
  .forum-cache-notice-leave-active {
    transition: none;
  }
}

.chronicle-list,
.chronicle-loading {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  list-style: none;
  margin: 0;
  padding: 0 0 76px;
  scrollbar-width: none;
  -ms-overflow-style: none;

  &::-webkit-scrollbar {
    display: none;
  }

  // =============== 广场帖子网格布局（通透画廊式容器响应） ===============
  // 说明：按广场舞台容器宽度在 2～6 列间响应式切换，常规桌面窗口默认呈现一行 4～5 张通透卡片；
  //       加大行距让无外框卡片的封面与下方标题形成明确归属感。
  &.is-grid {
    --forum-grid-columns: 2;
    display: grid;
    grid-template-columns: repeat(var(--forum-grid-columns), minmax(0, 1fr));
    align-content: start;
    align-items: stretch;
    column-gap: 16px;
    row-gap: 22px;
    padding: 18px 2px 84px;

    > .forum-state-box.is-empty {
      grid-column: 1 / -1;
    }
  }
}

@container forum-plaza (min-width: 540px) {
  .chronicle-list.is-grid,
  .chronicle-loading.is-grid {
    --forum-grid-columns: 3;
  }
}

@container forum-plaza (min-width: 740px) {
  .chronicle-list.is-grid,
  .chronicle-loading.is-grid {
    --forum-grid-columns: 4;
  }
}

@container forum-plaza (min-width: 960px) {
  .chronicle-list.is-grid,
  .chronicle-loading.is-grid {
    --forum-grid-columns: 5;
  }
}

@container forum-plaza (min-width: 1280px) {
  .chronicle-list.is-grid,
  .chronicle-loading.is-grid {
    --forum-grid-columns: 6;
  }
}

.chronicle-grid-item {
  display: flex;
  min-width: 0;
}

.forum-grid-skeleton {
  display: flex;
  flex-direction: column;
  gap: 9px;
  min-width: 0;
}

.forum-grid-skeleton__media {
  position: relative;
  aspect-ratio: 16 / 9;
  overflow: hidden;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  background-color: var(--ds-bg-panel);
  background-image: url('../../assets/images/community/card-loading-light.webp');
  background-size: cover;
  background-position: center;
  background-repeat: no-repeat;
}

:root[data-theme='dark'] .forum-grid-skeleton__media {
  background-color: #080e1a;
  background-image: url('../../assets/images/community/card-loading-dark.webp');
}

.forum-grid-skeleton__cover {
  display: block;
  width: 100%;
  height: 100%;
  border-radius: 0;
  background: transparent;
}

.forum-grid-skeleton__body {
  display: flex;
  flex-direction: column;
  gap: 7px;
  padding: 0 2px;
}

.forum-grid-skeleton__meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.forum-grid-skeleton__author {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.forum-grid-skeleton__avatar {
  width: 16px;
  height: 16px;
  border-radius: 4px;
}

.chronicle-row {
  display: grid;
  grid-template-columns: 112px 148px minmax(0, 1fr) 76px;
  align-items: center;
  gap: 22px;
  padding: 18px 16px;
  border-bottom: 1px solid var(--ds-border-subtle);
  cursor: pointer;
  transition: background-color 150ms ease;

  &:hover {
    background: var(--ds-hover-bg);
  }

  // 精华帖行（方案 A · 星环铭牌）：以克制星金底晕与盒子原生对角星金括线构筑层次，摒弃左侧竖线。
  &.is-featured {
    --bracket-color: var(--ds-featured-accent);
    --bracket-size: 20px;
    background: var(--ds-featured-surface-bg);

    &::after {
      --bracket-len: 10px;
    }

    &:hover,
    &:focus-visible {
      background: var(--ds-featured-surface-hover-bg);

      &::after {
        --bracket-len: var(--bracket-size);
      }
    }

    .row-cover {
      border-color: var(--ds-featured-border);
      box-shadow: var(--ds-featured-glow);
    }

    .reply-num:not(.is-zero) {
      color: var(--ds-featured-text);
    }
  }

  &.is-skeleton {
    cursor: default;

    &:hover {
      background: transparent;
    }
  }
}

.row-cover {
  position: relative;
  aspect-ratio: 16 / 9;
  overflow: hidden;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  background-color: var(--ds-bg-panel);
  background-image: url('../../assets/images/community/card-loading-light.webp');
  background-size: cover;
  background-position: center;
  background-repeat: no-repeat;
}

:root[data-theme='dark'] .row-cover {
  background-color: #080e1a;
  background-image: url('../../assets/images/community/card-loading-dark.webp');
}

.row-cover-skel {
  display: block;
  width: 100%;
  height: 100%;
  border-radius: 0;
  background: transparent;
}

.skel-row-title {
  height: 17px;
  margin-block: 3px;
}

.skel-row-excerpt {
  height: 13px;
  margin-block: 3px;
}

.skel-reply-num {
  width: 28px;
  height: 20px;
}

.author-link-inline.is-static {
  cursor: default;
  pointer-events: none;
}

.row-left {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding-right: 18px;
  border-right: 1px solid var(--ds-border-subtle);
  min-width: 0;
}

.cat-tag {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ds-text-primary);
  min-width: 0;
}

.cat-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cat-bar-mark {
  display: inline-block;
  width: 2px;
  height: 12px;
  border-radius: 1px;
  flex-shrink: 0;

  &.tone-brand { background: var(--ds-brand); }
  &.tone-emerald { background: var(--ds-res-on); }
  &.tone-gold { background: var(--ds-folder-accent); }
  &.tone-muted { background: var(--ds-text-muted); }
}

.row-time {
  font-size: 11.5px;
  color: var(--ds-text-muted);
  white-space: nowrap;
}

.row-center {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.row-title-line {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.row-title {
  flex: 1;
  min-width: 0;
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  line-height: 1.42;
  color: var(--ds-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.row-excerpt {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--ds-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.row-sub {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 12.5px;
  color: var(--ds-text-muted);
}

.author-link-inline {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 1px 4px 1px 0;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: inherit;
  font: inherit;
  cursor: pointer;
  transition: color 140ms ease;

  &:hover {
    color: var(--ds-brand);

    .meta-author,
    strong {
      color: var(--ds-brand);
    }
  }
}

.mini-avatar {
  width: 18px;
  height: 18px;
  border-radius: 4px;
  object-fit: cover;
  flex-shrink: 0;
  background: var(--ds-bg-panel);

  &.is-md {
    width: 22px;
    height: 22px;
  }
}

.row-inline-cat,
.row-inline-time {
  display: none;
}

.row-right {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
}

.reply-num {
  font-size: 20px;
  font-weight: 600;
  line-height: 1.1;
  color: var(--ds-text-primary);

  &.is-zero {
    color: var(--ds-text-muted);
    font-weight: 500;
  }
}

.reply-unit {
  font-size: 10.5px;
  color: var(--ds-text-muted);
}

.chronicle-pager {
  display: flex;
  justify-content: flex-end;
  padding: 14px 4px 20px;
  border-top: 1px solid var(--ds-border-subtle);
  flex-shrink: 0;
}

.chronicle-stage > .chronicle-pager {
  padding-right: 136px;
}

// =============== 广场右下角悬浮发布按钮 ===============
.forum-compose-fab {
  position: absolute;
  right: 0;
  bottom: 20px;
  z-index: 20;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  height: 40px;
  padding: 0 16px;
  border: 1px solid var(--ds-brand);
  border-radius: 4px;
  background: var(--ds-brand);
  color: var(--ds-brand-contrast-text);
  font: inherit;
  font-size: 13px;
  font-weight: 600;
  line-height: 1;
  white-space: nowrap;
  cursor: pointer;
  box-shadow: 0 6px 18px rgb(0 0 0 / 0.16);
  transition: background-color 150ms ease, border-color 150ms ease, transform 150ms ease, box-shadow 150ms ease;

  &:hover {
    background: var(--ds-brand-hover);
    border-color: var(--ds-brand-hover);
    transform: translateY(-1px);
    box-shadow: 0 10px 24px rgb(0 0 0 / 0.22);
  }

  &:active {
    background: var(--ds-brand-pressed, var(--ds-brand-hover));
    border-color: var(--ds-brand-pressed, var(--ds-brand-hover));
    transform: translateY(0);
  }

  &:focus-visible {
    outline: 2px solid var(--ds-brand);
    outline-offset: 2px;
  }
}

:root[data-theme='dark'] .forum-compose-fab {
  box-shadow: 0 8px 24px rgb(0 0 0 / 0.42), 0 0 0 1px rgb(76 194 255 / 0.22);

  &:hover {
    box-shadow: 0 10px 28px rgb(0 0 0 / 0.52), 0 0 14px rgb(76 194 255 / 0.28);
  }
}

.forum-state-box {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 64px 20px;
  text-align: center;
  color: var(--ds-text-muted);
  font-size: 13px;

  h3 {
    margin: 0;
    font-size: 17px;
    font-weight: 700;
    color: var(--ds-text-primary);
  }

  p {
    margin: 0;
    max-width: 420px;
    line-height: 1.75;
  }

  .state-actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: center;
    gap: 8px;
    margin-top: 4px;
  }

  &.is-error {
    color: var(--ds-error);
  }
}

.forum-review-wait-card {
  gap: 12px;
  padding: 56px 24px;

  .review-wait-icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 44px;
    height: 44px;
    border-radius: 50%;
    border: 1px solid var(--ds-warning-border);
    background: var(--ds-warning-bg);
    color: var(--ds-warning);
  }

  .review-wait-title {
    max-width: min(520px, 90%);
    color: var(--ds-text-primary);
    font-size: 13.5px;
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .state-actions {
    margin-top: 6px;
  }
}

// =============== 详情阅读画布与私读横幅 ===============
.editorial-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-anchor: auto;
  padding: 0 48px 0 0;
  scrollbar-width: none;
  -ms-overflow-style: none;

  &::-webkit-scrollbar {
    display: none;
  }
}

.editorial-stage {
  container-type: inline-size;
  container-name: editorial-stage;
  width: 100%;
  max-width: 1220px;
  margin: 0 auto;
  padding: 6px 0 88px;
}

.editorial-layout {
  display: grid;
  grid-template-columns: 272px minmax(0, 1fr);
  align-items: start;
  gap: 20px;
}

.editorial-main-shell {
  min-width: 0;
}

.editorial-main {
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.editorial-surface {
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);
}

.editorial-article-surface {
  --article-pad-top: 24px;
  --article-pad-x: 30px;
  padding: var(--article-pad-top) var(--article-pad-x) 20px;
}

.editorial-discussion-surface {
  margin-top: 16px;
  padding: 22px 30px 26px;
}

.skel-article-title-block {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 0 0 14px;
}

.skel-prose-flow {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.skel-prose-group {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.skel-prose-h2 {
  margin-top: 8px;
  padding-bottom: 8px;
  border-bottom: 1px solid var(--ds-border-subtle);
}

.skel-resource-card {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 14px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
}

.skel-resource-icon {
  width: 38px;
  height: 38px;
}

.skel-resource-info {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.skel-reply-body {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-top: 4px;
}

.private-status-banner {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  margin-bottom: 14px;
  padding: 12px 16px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);

  &.is-pending {
    border-color: var(--ds-warning-border);
    background: var(--ds-warning-bg);
    color: var(--ds-warning);
  }

  &.is-rejected {
    border-color: var(--ds-error-border);
    background: var(--ds-error-bg);
    color: var(--ds-error);
  }

  &.is-hidden {
    border-color: var(--ds-border-default);
    color: var(--ds-text-secondary);
  }
}

.private-status-icon {
  margin-top: 2px;
  flex-shrink: 0;
}

.private-status-text {
  flex: 1;
  min-width: 0;

  strong {
    display: block;
    font-size: 13.5px;
    font-weight: 600;
  }

  p {
    margin: 3px 0 0;
    font-size: 12.5px;
    line-height: 1.6;
  }
}

.private-status-actions {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.private-replies-note {
  margin-top: 16px;
  padding: 16px 24px;
  font-size: 13px;
  color: var(--ds-text-muted);
}

// =============== 详情页右下角悬浮操作坞与窄屏目录抽屉 ===============
.detail-floating-dock {
  position: absolute;
  right: 0;
  bottom: 20px;
  z-index: 20;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
}

.floating-icon-btn {
  --bracket-inset: -1px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  padding: 0;
  border-radius: 4px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-secondary);
  cursor: pointer;
  transition: background-color 150ms ease, border-color 150ms ease, color 150ms ease, transform 150ms ease;

  &:hover:not(:disabled) {
    border-color: transparent;
    background: var(--ds-bg-panel);
    color: var(--ds-text-primary);
    transform: translateY(-1px);
  }

  &.is-active {
    border-color: var(--ds-brand);
    background: var(--ds-active-bg);
    color: var(--ds-brand);
  }

  &.is-danger:hover:not(:disabled) {
    color: var(--ds-error);
    background: var(--ds-error-bg);
  }

  &:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }

  &.is-spinning svg {
    animation: forum-spin 0.9s linear infinite;
  }
}

@keyframes forum-spin {
  to {
    transform: rotate(360deg);
  }
}

.float-btn-enter-active,
.float-btn-leave-active {
  transition: opacity 180ms ease, transform 180ms cubic-bezier(0.22, 1, 0.36, 1);
}

.float-btn-enter-from,
.float-btn-leave-to {
  opacity: 0;
  transform: translateY(6px);
}

.editorial-article {
  padding: 20px 0 22px;
}

.article-top-strip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 14px;
  margin-bottom: 12px;
}

.article-category {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ds-text-secondary);
}

.article-reading-stats {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 7px;
  font-size: 12px;
  color: var(--ds-text-muted);
}

.stat-pill {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  border: none;
  background: transparent;
  padding: 0;
  font: inherit;
  color: inherit;

  &.is-link {
    color: var(--ds-text-secondary);
    cursor: pointer;
    transition: color 140ms ease;

    &:hover {
      color: var(--ds-brand);
    }
  }
}

.article-header {
  position: relative;
  padding-bottom: 16px;
  border-bottom: 1px solid var(--ds-border-subtle);

  // 精华帖篇首：以两端羽化的星金细线收束篇首；含封面时同步点亮封面舞台边缘。
  &.is-featured {
    border-bottom-color: transparent;

    &::after {
      content: '';
      position: absolute;
      left: 0;
      right: 0;
      bottom: 0;
      height: 1px;
      background: var(--ds-featured-hairline);
      pointer-events: none;
    }

    .article-cover-hero {
      border-bottom-color: var(--ds-featured-border);
      --bracket-color: var(--ds-featured-accent);
      --bracket-size: 18px;

      &::after {
        --bracket-len: 10px;
      }
    }
  }
}

// =============== 详情页定高全幅封面横幅 ===============
// 说明：严格限制最大高度（桌面 ≤ 236px），全幅铺满正文面板顶缘，悬停微缩放并支持点击查看完整 16:9 原图。
.article-cover-hero {
  --bracket-color: rgb(255 255 255 / 0.88);
  --bracket-size: 16px;
  appearance: none;
  position: relative;
  display: block;
  width: calc(100% + var(--article-pad-x) * 2);
  height: clamp(180px, 28cqi, 236px);
  max-height: 236px;
  padding: 0;
  margin: calc(var(--article-pad-top) * -1) calc(var(--article-pad-x) * -1) 18px;
  border: none;
  border-bottom: 1px solid var(--ds-border-subtle);
  border-radius: 3px 3px 0 0;
  overflow: hidden;
  background: var(--ds-bg-panel);
  cursor: zoom-in;
  outline: none;
  user-select: none;

  &::after {
    z-index: 4;
  }

  &:hover,
  &:focus-visible {
    &::after {
      --bracket-len: var(--bracket-size);
    }

    .article-cover-image {
      transform: scale(1.02);
    }

    .article-cover-zoom {
      opacity: 1;
      transform: translateY(0);
    }
  }

  &:focus-visible {
    box-shadow: inset 0 0 0 2px var(--ds-brand);
  }
}

:root[data-theme='dark'] .article-cover-hero {
  --bracket-color: var(--ds-brand);
  background: #060b16;
}

.article-cover-image {
  position: relative;
  z-index: 1;
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: center;
  opacity: 0;
  transition:
    opacity 200ms ease-out,
    transform 360ms cubic-bezier(0.22, 1, 0.36, 1);

  &.is-loaded {
    opacity: 1;
  }
}

.article-cover-scrim {
  position: absolute;
  inset: 0;
  z-index: 2;
  pointer-events: none;
  background: linear-gradient(to top, rgb(4 8 18 / 0.36) 0%, transparent 44%);
  box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.14);
}

.article-cover-zoom {
  position: absolute;
  right: 12px;
  bottom: 10px;
  z-index: 3;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 4px 9px;
  border-radius: 3px;
  border: 1px solid rgb(255 255 255 / 0.22);
  background: rgb(5 10 22 / 0.7);
  color: #f1f5f9;
  font-size: 11.5px;
  font-weight: 500;
  line-height: 1.3;
  backdrop-filter: blur(6px);
  opacity: 0;
  transform: translateY(3px);
  pointer-events: none;
  transition: opacity 160ms ease, transform 180ms cubic-bezier(0.22, 1, 0.36, 1);
}

.article-cover-lightbox {
  display: flex;
  align-items: center;
  justify-content: center;
}

.article-cover-lightbox-frame {
  --forum-image-max-height: 76vh;
  position: relative;
  display: inline-block;
  max-width: 100%;
  line-height: 0;
  border-radius: 4px;
  overflow: hidden;

  &.is-loading {
    display: block;
    width: 560px;
    max-width: 100%;
  }
}

.ds-page-animations-off {
  .article-cover-image,
  .article-cover-zoom {
    transition: none;
  }
}

// 阅读栏与正文共享滚动容器，零占位挂载让淡入淡出不触发正文重排。
.reading-bar-slot {
  position: sticky;
  top: 6px;
  z-index: 8;
  height: 0;
}

.reading-bar {
  position: relative;
  overflow: hidden;
  display: flex;
  align-items: center;
  gap: 12px;
  height: 44px;
  padding-inline: 14px 8px;
  border: 1px solid var(--ds-border-default);
  border-radius: 4px;
  background: var(--ds-bg-panel-elevated);

  &.is-featured {
    border-color: var(--ds-featured-border);

    &::before {
      content: '';
      position: absolute;
      left: 10%;
      right: 10%;
      top: 0;
      height: 1px;
      background: var(--ds-featured-hairline);
      pointer-events: none;
    }
  }

  .cat-bar-mark {
    width: 14px;
    height: 14px;
    border-radius: 0;
    mask-image: repeating-linear-gradient(to right, black 0 2px, transparent 2px 6px);
    transform: skewX(-30deg);
  }

  @supports (backdrop-filter: blur(1px)) {
    background: color-mix(in srgb, var(--ds-bg-panel-elevated) 84%, transparent);
    backdrop-filter: blur(16px) saturate(120%);
  }
}

.reading-bar-progress {
  position: absolute;
  left: 0;
  bottom: 0;
  height: 2px;
  background: var(--ds-brand);
  transition: width 120ms ease-out;
  pointer-events: none;
}

.reading-title,
.reading-author-btn {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.reading-title {
  flex: 1;
  min-width: 0;
  font-weight: 600;
  font-size: 14.5px;
  color: var(--ds-text-primary);
}

.reading-author-btn {
  flex: none;
  max-width: 22%;
  border: none;
  background: transparent;
  padding: 2px 4px;
  font: inherit;
  font-size: 12px;
  color: var(--ds-text-secondary);
  cursor: pointer;

  &:hover {
    color: var(--ds-brand);
  }
}

.reading-toc-btn,
.reading-replies {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex: none;
  min-height: 28px;
  padding-inline: 8px;
  border: none;
  border-radius: 4px;
  background: transparent;
  font: inherit;
  font-size: 12.5px;
  color: var(--ds-text-secondary);
  cursor: pointer;
  transition: background-color 140ms ease, color 140ms ease;

  &:hover {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &.is-active {
    background: var(--ds-active-bg);
    color: var(--ds-brand);
  }

  &:focus-visible {
    outline: 2px solid var(--ds-brand);
  }
}

.detail-toc-backdrop {
  position: absolute;
  inset: 0;
  z-index: 28;
  border-radius: 4px;
  background: rgb(0 0 0 / 0.24);
}

.detail-toc-drawer {
  position: absolute;
  top: 6px;
  right: 0;
  bottom: 12px;
  z-index: 30;
  display: flex;
  flex-direction: column;
  width: min(296px, calc(100% - 20px));
  border-radius: 4px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel-elevated);
  box-shadow: -8px 0 24px rgb(0 0 0 / 0.16);
  overflow: hidden;
}

.toc-backdrop-enter-active,
.toc-backdrop-leave-active {
  transition: opacity 180ms ease;
}

.toc-backdrop-enter-from,
.toc-backdrop-leave-to {
  opacity: 0;
}

.toc-drawer-enter-active,
.toc-drawer-leave-active {
  transition: transform 220ms cubic-bezier(0.22, 1, 0.36, 1), opacity 180ms ease;
}

.toc-drawer-enter-from,
.toc-drawer-leave-to {
  transform: translateX(16px);
  opacity: 0;
}

.reading-bar-enter-active,
.reading-bar-leave-active {
  transition: opacity 160ms ease-out, transform 160ms ease-out;
}

.reading-bar-enter-from,
.reading-bar-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}

@media (prefers-reduced-motion: reduce) {
  .featured-filter-btn,
  .featured-filter-icon,
  .layout-switch-btn,
  .rail-refresh-btn,
  .forum-compose-fab,
  .article-cover-image,
  .article-cover-zoom,
  .reading-bar-enter-active,
  .reading-bar-leave-active,
  .reading-bar-progress,
  .toc-backdrop-enter-active,
  .toc-backdrop-leave-active,
  .toc-drawer-enter-active,
  .toc-drawer-leave-active {
    transition: none;
  }

  .article-cover-hero:hover .article-cover-image,
  .article-cover-hero:focus-visible .article-cover-image {
    transform: none;
  }

  .forum-compose-fab:hover {
    transform: none;
  }
}

.article-title {
  margin: 0 0 12px;
  font-size: 24px;
  font-weight: 700;
  line-height: 1.38;
  text-wrap: balance;
  color: var(--ds-text-primary);
  word-break: break-word;
}

.article-meta {
  position: relative;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 10px;
  font-size: 12.5px;
  color: var(--ds-text-muted);

  &.has-title-cover {
    padding: 7px 10px;
    border-radius: 4px;
    border: 1px solid var(--ds-border-subtle);
    background: var(--ds-bg-panel);

    > :not(.article-meta-backdrop) {
      position: relative;
      z-index: 1;
    }
  }
}

.article-meta-backdrop {
  position: absolute;
  inset: 0;
  z-index: 0;
  border-radius: 3px;
  overflow: hidden;
  pointer-events: none;

  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    object-position: center 45%;
    display: block;
    opacity: 0.26;
    -webkit-mask-image: linear-gradient(
      90deg,
      transparent 4%,
      rgb(0 0 0 / 0.25) 28%,
      rgb(0 0 0 / 0.72) 68%,
      rgb(0 0 0 / 0.92) 100%
    );
    mask-image: linear-gradient(
      90deg,
      transparent 4%,
      rgb(0 0 0 / 0.25) 28%,
      rgb(0 0 0 / 0.72) 68%,
      rgb(0 0 0 / 0.92) 100%
    );
  }

  &::after {
    content: '';
    position: absolute;
    inset: 0;
    background: linear-gradient(90deg, var(--ds-bg-panel) 8%, transparent 52%);
  }
}

:root[data-theme='dark'] .article-meta-backdrop img {
  opacity: 0.42;
}

.article-meta-right {
  margin-left: auto;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.meta-action-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 28px;
  padding: 0 8px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 12.5px;
  cursor: pointer;
  transition: background-color 140ms ease, color 140ms ease;

  &:hover:not(:disabled) {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &.is-danger:hover:not(:disabled) {
    background: var(--ds-error-bg);
    color: var(--ds-error);
  }

  &.is-featured-active {
    color: var(--ds-featured-accent);
    background: color-mix(in srgb, var(--ds-featured-accent) 11%, transparent);

    &:hover:not(:disabled) {
      background: color-mix(in srgb, var(--ds-featured-accent) 18%, transparent);
      color: var(--ds-featured-accent);
    }
  }

  &:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }
}

.meta-author {
  color: var(--ds-text-secondary);
  font-weight: 500;
}

.meta-sep {
  opacity: 0.4;
}

.article-body {
  min-width: 0;

  :deep(.forum-markdown-prose),
  :deep(.forum-plain-body) {
    font-size: 15px;
    line-height: 1.82;
  }

  :deep(.forum-markdown-prose h2) {
    margin: 24px 0 10px;
    padding-bottom: 6px;
    border-bottom: 1px solid var(--ds-border-subtle);
    font-size: 18px;
  }

  :deep(.forum-markdown-prose h3) {
    margin: 20px 0 8px;
    font-size: 15.5px;
  }
}

.article-end-strip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 14px;
  padding-top: 14px;
  border-top: 1px solid var(--ds-border-subtle);
  font-size: 12px;
  color: var(--ds-text-muted);
}

.article-end-meta {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.article-end-actions {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

// =============== 回复流与轻量化回复输入区 ===============
.editorial-replies {
  padding-top: 0;
}

.editorial-composer {
  margin-top: 18px;
  padding-top: 18px;
  border-top: 1px solid var(--ds-border-subtle);
  scroll-margin-top: 64px;

  :deep(.forum-editor.is-compact) {
    background: var(--ds-bg-panel);
  }
}

.editorial-replies h2 {
  scroll-margin-top: 64px;

  &:focus-visible {
    outline: 1px solid var(--ds-brand);
    outline-offset: 4px;
  }
}

.section-rule-head {
  display: flex;
  align-items: baseline;
  justify-content: flex-start;
  gap: 8px;
  margin-bottom: 10px;

  h2 {
    margin: 0;
    font-size: 15px;
    font-weight: 700;
    color: var(--ds-text-primary);
  }
}

.section-count {
  font-size: 13px;
  font-weight: 600;
  line-height: 1;
  color: var(--ds-text-muted);
}

.replies-hint {
  padding: 20px 0 8px;
  font-size: 13px;
  color: var(--ds-text-muted);
}

.reply-stream {
  list-style: none;
  margin: 0;
  padding: 0;
}

// 说明：采用左头像列 + 右正文列的常规社区评论排布，消除行内小头像与硬编码缩进，操作项贴近正文底部。
.reply-entry {
  display: grid;
  grid-template-columns: 32px minmax(0, 1fr);
  column-gap: 12px;
  align-items: start;
  padding: 16px 0;
  border-bottom: 1px solid var(--ds-border-subtle);
  transition: background-color 180ms ease;

  &.is-review-target {
    margin-inline: -10px;
    padding-inline: 10px;
    border-radius: 4px;
    background: var(--ds-active-bg);
  }

  &:last-child {
    border-bottom: none;
  }
}

.reply-avatar-btn {
  display: block;
  width: 32px;
  height: 32px;
  padding: 0;
  margin-top: 1px;
  border: none;
  border-radius: 5px;
  background: transparent;
  cursor: pointer;
  overflow: hidden;
  transition: opacity 140ms ease;

  &:hover {
    opacity: 0.86;
  }

  &:focus-visible {
    outline: 1px solid var(--ds-brand);
    outline-offset: 2px;
  }

  &.is-child {
    width: 22px;
    height: 22px;
    border-radius: 4px;
    margin-top: 2px;
  }
}

.reply-avatar {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
  background: var(--ds-bg-panel);
}

.reply-avatar-skel {
  width: 32px;
  height: 32px;
  border-radius: 5px;
}

.reply-main {
  min-width: 0;
}

.reply-head {
  display: flex;
  align-items: center;
  min-height: 20px;
  margin-bottom: 4px;

  &.is-child {
    margin-bottom: 2px;
  }
}

.reply-author {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  min-width: 0;
}

.reply-author-name {
  padding: 0;
  border: none;
  background: transparent;
  color: var(--ds-text-primary);
  font: inherit;
  font-size: 13px;
  font-weight: 600;
  line-height: 1.3;
  cursor: pointer;
  transition: color 140ms ease;

  &:hover,
  &:focus-visible {
    color: var(--ds-brand);
    outline: none;
  }
}

.reply-body {
  --forum-image-loading-width: 280px;
  --forum-image-max-height: 360px;
  min-width: 0;

  :deep(.forum-image-frame img) {
    max-height: 360px;
  }

  &.is-child {
    --forum-image-loading-width: 220px;
    --forum-image-max-height: 260px;
    font-size: 13.5px;
    line-height: 1.65;

    :deep(.forum-image-frame img) {
      max-height: 260px;
    }
  }
}

.reply-op-badge {
  display: inline-flex;
  align-items: center;
  height: 16px;
  padding: 0 5px;
  border-radius: 3px;
  background: var(--ds-active-bg);
  color: var(--ds-text-secondary);
  font-size: 10.5px;
  font-weight: 500;
  line-height: 1;
}

.reply-meta-foot {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 6px;
  line-height: 1.2;

  &.is-child {
    margin-top: 4px;
  }
}

.reply-time {
  font-size: 11.5px;
  color: var(--ds-text-muted);
}

.reply-action-btn,
.reply-report-btn,
.reply-withdraw-btn,
.reply-mod-btn {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 1px 4px;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 12px;
  line-height: 1.3;
  cursor: pointer;
  transition: opacity 140ms ease, color 140ms ease, background-color 140ms ease;

  &:disabled {
    opacity: 0.35;
    cursor: not-allowed;
  }
}

.reply-mod-btn.is-warning:hover:not(:disabled),
.reply-mod-btn.is-warning:focus-visible {
  opacity: 1;
  color: var(--ds-warning);
  background: var(--ds-warning-bg);
  outline: none;
}

.reply-mod-btn.is-danger:hover:not(:disabled),
.reply-mod-btn.is-danger:focus-visible {
  opacity: 1;
  color: var(--ds-error);
  background: var(--ds-error-bg);
  outline: none;
}

.forum-list-mute-banner {
  margin: 10px 0 2px;
  flex-shrink: 0;
}

.composer-mute-banner {
  margin-bottom: 10px;
}

.reply-action-btn:hover:not(:disabled),
.reply-action-btn:focus-visible {
  color: var(--ds-text-primary);
  background: var(--ds-hover-bg);
  outline: none;
}

.reply-report-btn:hover:not(:disabled),
.reply-report-btn:focus-visible,
.reply-withdraw-btn:hover:not(:disabled),
.reply-withdraw-btn:focus-visible,
.reply-withdraw-btn.is-active {
  opacity: 1;
  color: var(--ds-error);
  background: var(--ds-error-bg);
  outline: none;
}

@media (hover: hover) and (pointer: fine) {
  .reply-entry > .reply-main > .reply-meta-foot .reply-report-btn,
  .reply-child-entry > .reply-main > .reply-meta-foot .reply-report-btn,
  .reply-entry > .reply-main > .reply-meta-foot .reply-mod-btn,
  .reply-child-entry > .reply-main > .reply-meta-foot .reply-mod-btn,
  .reply-entry > .reply-main > .reply-meta-foot .reply-withdraw-btn:not(.is-active),
  .reply-child-entry > .reply-main > .reply-meta-foot .reply-withdraw-btn:not(.is-active) {
    opacity: 0;
  }

  .reply-entry:hover > .reply-main > .reply-meta-foot .reply-report-btn,
  .reply-entry:focus-within > .reply-main > .reply-meta-foot .reply-report-btn,
  .reply-child-entry:hover > .reply-main > .reply-meta-foot .reply-report-btn,
  .reply-child-entry:focus-within > .reply-main > .reply-meta-foot .reply-report-btn,
  .reply-entry:hover > .reply-main > .reply-meta-foot .reply-mod-btn,
  .reply-entry:focus-within > .reply-main > .reply-meta-foot .reply-mod-btn,
  .reply-child-entry:hover > .reply-main > .reply-meta-foot .reply-mod-btn,
  .reply-child-entry:focus-within > .reply-main > .reply-meta-foot .reply-mod-btn,
  .reply-entry:hover > .reply-main > .reply-meta-foot .reply-withdraw-btn,
  .reply-entry:focus-within > .reply-main > .reply-meta-foot .reply-withdraw-btn,
  .reply-child-entry:hover > .reply-main > .reply-meta-foot .reply-withdraw-btn,
  .reply-child-entry:focus-within > .reply-main > .reply-meta-foot .reply-withdraw-btn {
    opacity: 0.85;
  }

  .reply-entry > .reply-main > .reply-meta-foot .reply-withdraw-btn.is-active,
  .reply-child-entry > .reply-main > .reply-meta-foot .reply-withdraw-btn.is-active {
    opacity: 1;
  }
}

// =============== 主楼下层子回复线程轨与行内回复框 ===============
// 说明：摒弃卡片内嵌灰盒与逐条分割线，改用左侧 2px 细线导轨与宽松行距承接二级回复。
.reply-children-shell {
  margin-top: 12px;
  padding-left: 14px;
  border-left: 2px solid var(--ds-border-subtle);
}

.reply-children-list {
  list-style: none;
  margin: 0;
  padding: 0;
}

.reply-child-entry {
  display: grid;
  grid-template-columns: 22px minmax(0, 1fr);
  column-gap: 9px;
  align-items: start;
  padding: 7px 0;
  transition: background-color 180ms ease;

  &:first-child {
    padding-top: 0;
  }

  &:last-child {
    padding-bottom: 0;
  }

  &.is-review-target {
    margin-inline: -8px;
    padding-inline: 8px;
    border-radius: 4px;
    background: var(--ds-active-bg);
  }
}

.reply-children-status {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 0 2px;
  font-size: 12px;
  color: var(--ds-text-muted);

  &.is-error {
    color: var(--ds-error);
  }
}

.reply-children-footer {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 8px;

  &.is-expanded {
    justify-content: space-between;
  }
}

.reply-children-toggle {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 2px 5px 2px 2px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 12px;
  cursor: pointer;
  transition: color 140ms ease, background-color 140ms ease;

  &:hover:not(:disabled) {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }
}

.reply-inline-composer {
  margin-top: 10px;

  &:first-child {
    margin-top: 0;
  }

  :deep(.forum-editor.is-compact) {
    background: var(--ds-bg-panel);
  }
}

.composer-error {
  font-size: 12px;
  color: var(--ds-error);

  &.is-block {
    margin: 0 0 8px;
  }
}

.detail-delete-body {
  font-size: 13.5px;
  line-height: 1.65;

  p {
    margin: 0;
  }
}

.detail-delete-note {
  margin-top: 8px !important;
  font-size: 12.5px;
  color: var(--ds-text-muted);
}

.detail-delete-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

// =============== 阅读舞台容器宽度响应与窄窗自适应 ===============
// 说明：按阅读舞台实际可用宽度切换宽屏双栏与窄屏单栏；窄屏正文优先展示，隐藏侧栏与骨架占位，避免双卡压在标题上方。
@container editorial-stage (max-width: 1060px) {
  .editorial-layout {
    grid-template-columns: 248px minmax(0, 1fr);
    gap: 16px;
  }
}

@container editorial-stage (max-width: 900px) {
  .editorial-layout {
    grid-template-columns: minmax(0, 1fr);
    gap: 0;
    max-width: 780px;
    margin: 0 auto;
  }

  .editorial-layout > :deep(.detail-sidebar) {
    display: none;
  }

  .editorial-article-surface {
    --article-pad-top: 20px;
    --article-pad-x: 22px;
    padding: var(--article-pad-top) var(--article-pad-x) 18px;
  }

  .editorial-discussion-surface {
    margin-top: 14px;
    padding: 18px 22px 22px;
  }
}

@container editorial-stage (max-width: 640px) {
  .reading-author-btn {
    display: none;
  }

  .reading-bar {
    gap: 8px;
    padding-inline: 10px 6px;
  }

  .article-title {
    font-size: 20px;
  }

  .editorial-article-surface {
    --article-pad-top: 16px;
    --article-pad-x: 16px;
    padding: var(--article-pad-top) var(--article-pad-x) 14px;
  }

  .article-cover-hero {
    height: clamp(152px, 42cqi, 196px);
    max-height: 196px;
    margin-bottom: 14px;
  }

  .editorial-discussion-surface {
    padding: 16px 16px 20px;
  }

  .reply-entry {
    grid-template-columns: 26px minmax(0, 1fr);
    column-gap: 10px;
  }

  .reply-avatar-btn,
  .reply-avatar-skel {
    width: 26px;
    height: 26px;
  }

  .reply-children-shell {
    padding-left: 10px;
  }
}

@container editorial-stage (max-width: 480px) {
  .reading-toc-label {
    display: none;
  }
}

@media (max-width: 760px) {
  .editorial-scroll {
    padding: 0 42px 0 0;
  }

  .detail-floating-dock {
    right: 0;
    bottom: 14px;
  }

  .floating-icon-btn {
    width: 34px;
    height: 34px;
  }

  .forum-command-rail {
    flex-wrap: wrap;
    align-items: center;
    gap: 0 12px;
  }

  .rail-filters {
    width: 100%;
    min-height: 40px;
    gap: 10px;
  }

  .category-tab {
    min-height: 40px;
  }

  .rail-actions {
    width: 100%;
    padding: 4px 0 10px;
  }

  .forum-search-pill {
    flex: 1;
    width: auto;
    min-width: 0;
  }

  .forum-compose-fab {
    bottom: 14px;
    height: 36px;
    padding: 0 13px;
  }

  .chronicle-stage > .chronicle-pager {
    padding-right: 118px;
  }

  .category-tabs {
    gap: 16px;
  }

  .chronicle-row {
    grid-template-columns: 80px minmax(0, 1fr) 56px;
    gap: 14px;
    padding: 15px 10px;
  }

  .row-left {
    display: none;
  }

  .row-inline-cat {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    color: var(--ds-text-secondary);
    font-weight: 500;
  }

  .row-inline-time {
    display: inline;
  }
}
</style>
