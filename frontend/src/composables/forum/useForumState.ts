import {useMessage} from 'naive-ui'
import {computed, onActivated, onBeforeUnmount, onDeactivated, onMounted, onScopeDispose, reactive, ref, shallowRef, watch} from 'vue'
import {useRouter} from 'vue-router'
import {accountSessionKey, accountUser, verifiedAccountSession} from '../../pages/services/account'
import {serverAddressReady} from '../../pages/services/server'
import {
  createForumRequestId,
  fetchForumBlueprintCode,
  ForumError,
  forumReviewTarget,
  forumSelfStudioTarget,
  getForumLocalDraft,
  importForumBlueprint,
  importForumMod,
  importForumSave,
  locateForumReply,
  releaseForumLocalPreviews,
  setPendingForumModTarget,
  verifyForumResource,
} from '../../services/forum'
import {isCancelledError, replaceEqualDeep} from '@tanstack/vue-query'
import {forgetForumDetail, forumActions, forumRepository as repo, matchesForumPage, refreshForumContent, useForumAttribution, useForumAuthor, useRetainedForumDetail, type RepliesKey} from '../../services/forum-repository'
import type {
  ForumCategory,
  ForumCoverAction,
  ForumDraftBindings,
  ForumMentionCandidate,
  ForumMentionUser,
  ForumMyPostDetail,
  ForumMyPostFilterStatus,
  ForumPostDetail,
  ForumPostStatus,
  ForumReply,
  ForumReportTarget,
  ForumResource,
  ForumSelectedLocalFile,
} from '../../types/forum'
import {
  buildThunderstorePackageUrl,
  countForumEmojis,
  extractMentionedUserIds,
  extractReferencedResourceSlots,
  isNumericResourceSlot,
  isTakenDownSlot,
  summarizeDraftResources,
} from '../../utils/forum-markdown'
import {formatErrorMessage} from '../../utils/format'
import {extractForumShareCode} from '../../utils/forum-share'
import {countForumStyles} from '../../utils/forum-text-style'
import {pendingShareCode, requestForumShare} from './useForumDeepLink'
import {resolveForumPostShare} from '../../services/forum'
import {useForumLimits} from './useForumLimits'
import {useForumRecentPosts, type ForumRecentPostTab} from './useForumRecentPosts'
import {useForumTitleStylesheet} from './useForumTitleStylesheet'
import {useForumListMotion} from './useForumListMotion'
import {pruneAndReleaseUnreferencedBindings} from './useForumBindingSync'
import {onCommunityCacheUpdate, type CommunityCacheUpdate} from '../../services/community-cache-updates'
import {useForegroundRefresh} from '../community/useForegroundRefresh'

// =============== 社区论坛页面状态组合 ===============
// 说明：集中维护论坛广场、帖子详情/回复、作者主页、我的帖子与草稿箱、发帖/编辑重提、举报和资源导入等完整状态流。
// 边界：所有远端请求与本地草稿读写均绑定当前已验证账号会话；账号切换或注销时自动清理全部状态并释放本地预览令牌。

export type ForumViewMode = 'list' | 'detail' | 'compose' | 'author'
export type ForumMySection = 'posts' | 'drafts'
export type ForumAuthorSort = 'latest' | 'replies'
export type ForumEntryMode = 'forum' | 'profile'

export interface ForumDetailPrivateMeta {
  status: ForumPostStatus
  reviewReason?: string
  moderationReason?: string
  canEdit: boolean
  canDelete: boolean
  storageBytes: number
}

export interface ForumDetailReviewWaiting {
  readonly postId: number
  readonly phase: 'polling' | 'timeout'
  readonly attempt: number
  readonly maxAttempts: number
  readonly postTitle: string
}

export interface ForumChildThreadState {
  expanded: boolean
  page: number
  pageSize: number
  total: number
  list: ForumReply[]
  loading: boolean
  error: string
  seq: number
}

// 发帖后审核结果轮询节拍（毫秒）：第 1 次立即查询，随后按温和退避持续检测约 16.5 秒，兼顾快速机审与人工审核队列。
const POST_REVIEW_POLL_DELAYS_MS = [1500, 2000, 2000, 2500, 2500, 3000, 3000] as const
const POST_REVIEW_MAX_ATTEMPTS = POST_REVIEW_POLL_DELAYS_MS.length + 1
const REPLY_CHILDREN_PREVIEW_LIMIT = 3
const REPLY_CHILDREN_PAGE_SIZE = 10
const REPLY_SILENT_POLL_INTERVAL_MS = 30_000

type NavHistoryEntry =
  | {mode: 'list'}
  | {mode: 'author'; authorId: number}
  | {mode: 'detail'; postId: number; isPrivate?: boolean}

function normalizePostStatus(raw?: string): ForumPostStatus {
  if (raw === 'published' || raw === 'pending' || raw === 'rejected' || raw === 'hidden') return raw
  return 'pending'
}

// 仅保留各筛选条件的浏览页码，分页数据由论坛仓库按完整查询键管理。
function buildCategoryPageCacheKey(categoryId: number, onlyFeatured: boolean): string {
  return categoryId + ':' + onlyFeatured
}

function queryError(error: unknown): string {
  return error && !isCancelledError(error) ? formatErrorMessage(error) : ''
}

function createEmptyBindings(): ForumDraftBindings {
  return {
    images: {},
    video: null,
    blueprint: null,
    mod: null,
    save: null,
    remote: {},
    takenDown: {},
  }
}

function collectPreviewTokens(bindings: ForumDraftBindings): string[] {
  const tokens: string[] = []
  for (const file of Object.values(bindings.images)) {
    if (file?.previewToken) tokens.push(file.previewToken)
  }
  if (bindings.video?.previewToken) {
    tokens.push(bindings.video.previewToken)
  }
  return tokens
}

function clearBindings(bindings: ForumDraftBindings): void {
  const tokens = collectPreviewTokens(bindings)
  for (const key of Object.keys(bindings.images)) {
    delete bindings.images[key]
  }
  bindings.video = null
  bindings.blueprint = null
  bindings.mod = null
  bindings.save = null
  bindings.remote = {}
  bindings.takenDown = {}
  if (tokens.length) {
    void releaseForumLocalPreviews(tokens)
  }
}

// 序列化本地草稿绑定，仅保留持久路径与元信息，不保存会失效的预览令牌。
function serializeLocalBindings(bindings: ForumDraftBindings): string {
  const stripFile = (file?: ForumSelectedLocalFile | null) => (
    file ? {path: file.path, name: file.name, size: file.size, ext: file.ext, contentType: file.contentType} : null
  )
  const images: Record<string, {path: string; name: string; size: number; ext: string; contentType: string}> = {}
  for (const [slot, file] of Object.entries(bindings.images)) {
    if (file?.path) {
      images[slot] = {path: file.path, name: file.name, size: file.size, ext: file.ext, contentType: file.contentType}
    }
  }
  return JSON.stringify({
    images,
    video: stripFile(bindings.video),
    blueprint: bindings.blueprint
      ? {
          mode: bindings.blueprint.mode,
          name: bindings.blueprint.name,
          blueprintCode: bindings.blueprint.blueprintCode || undefined,
          file: stripFile(bindings.blueprint.file),
        }
      : null,
    mod: bindings.mod
      ? {
          mode: bindings.mod.mode,
          label: bindings.mod.label,
          namespace: bindings.mod.namespace || undefined,
          packageName: bindings.mod.packageName || undefined,
          version: bindings.mod.version || undefined,
          url: bindings.mod.url || undefined,
          file: stripFile(bindings.mod.file),
        }
      : null,
    save: stripFile(bindings.save),
  })
}

function buildPostDraftSignature(params: {
  editingPostId: number
  coverAction: ForumCoverAction
  coverJpeg: string
  categoryId: number | null
  title: string
  body: string
  bodyFormat: 'markdown' | 'plain'
  plainKeepIds: number[]
  bindings: ForumDraftBindings
}): string {
  return JSON.stringify({
    editingPostId: params.editingPostId,
    coverAction: params.coverAction,
    categoryId: params.categoryId,
    coverJpeg: params.coverJpeg,
    title: params.title.trim(),
    body: params.body,
    bodyFormat: params.bodyFormat,
    plainKeepIds: params.plainKeepIds,
    images: Object.keys(params.bindings.images).sort().map((slot) => [slot, params.bindings.images[slot]?.path]),
    video: params.bindings.video?.path ?? '',
    blueprint: params.bindings.blueprint
      ? [params.bindings.blueprint.mode, params.bindings.blueprint.name, params.bindings.blueprint.file?.path ?? '', params.bindings.blueprint.blueprintCode ?? '']
      : null,
    mod: params.bindings.mod
      ? [params.bindings.mod.mode, params.bindings.mod.file?.path ?? '', params.bindings.mod.namespace ?? '', params.bindings.mod.packageName ?? '', params.bindings.mod.version ?? '', params.bindings.mod.url ?? '']
      : null,
    save: params.bindings.save?.path ?? '',
  })
}

function buildReplyDraftSignature(postId: number, body: string, bindings: ForumDraftBindings, replyToReplyId = 0): string {
  return JSON.stringify({
    postId,
    replyToReplyId,
    body,
    images: Object.keys(bindings.images).sort().map((slot) => [slot, bindings.images[slot]?.path]),
  })
}

export function useForumState(entry: ForumEntryMode = 'forum', listScrollTop = () => 0) {
  const router = useRouter()
  const message = useMessage()
  const {
    recentPosts,
    recordRecentPost,
    removeRecentPost,
    closeOtherRecentPosts,
  } = useForumRecentPosts()
  const {syncForumTitleStylesheet} = useForumTitleStylesheet()
  const {forumLimits, syncForumLimits} = useForumLimits()

  const active = ref(false)
  const viewMode = ref<ForumViewMode>(entry === 'profile' ? 'author' : 'list')
  const navStack = ref<NavHistoryEntry[]>([])
  const isAuthenticated = computed(() => Boolean(verifiedAccountSession.value && accountSessionKey.value))
  const currentUserId = computed(() => accountUser.value?.ID ?? 0)

  // 查询结果由两个工作区共同读取，视图实例保留当前筛选、分页和导航状态。
  const selectedCategoryId = ref(0)
  const postsSearch = ref('')
  const postsOnlyFeatured = ref(false)
  const postsPage = ref(1)
  const postsPageSize = 20
  const categoryPages = new Map<string, number>()
  const postsKey = shallowRef<Parameters<typeof repo.posts.load>[0]>()
  const categoriesQuery = repo.categories.use(() => true)
  const categories = computed(() => categoriesQuery.data.value ?? [])
  const categoriesLoading = categoriesQuery.isLoading
  const postsQuery = repo.posts.use(() => postsKey.value)
  const pendingPostsUpdate = ref(false)
  const listMotion = useForumListMotion()
  watch(postsKey, () => {
    pendingPostsUpdate.value = false
    listMotion.stop()
  }, {flush: 'sync'})
  const posts = useForumAttribution(() => postsQuery.data.value?.list ?? [])
  const postsTotal = computed(() => postsQuery.data.value?.total ?? 0)
  const postsLoading = postsQuery.isLoading
  const postsError = computed(() => queryError(postsQuery.error.value))

  // 公开与私读详情按来源选择，审核等待期间不消费已有详情快照。
  const currentPostId = ref(0)
  const detailSource = ref<'public' | 'private' | null>(null)
  const retainedDetail = useRetainedForumDetail()
  const detailRemoved = computed(() => retainedDetail.data.value?.id === currentPostId.value)
  const detailActive = () => active.value && viewMode.value === 'detail' && !detailRemoved.value
  const publicDetail = repo.detail.use(() => detailSource.value === 'public' ? currentPostId.value || undefined : undefined, () => !detailRemoved.value)
  const privateDetail = repo.myDetail.use(() => detailSource.value === 'private' ? currentPostId.value || undefined : undefined, () => !detailRemoved.value)
  const detailQuery = computed(() => detailSource.value === 'private' ? privateDetail : publicDetail)
  const attributedDetail = useForumAttribution(() => {
    const detail = retainedDetail.data.value ?? detailQuery.value.data.value
    const error = detailQuery.value.error.value
    return detailSource.value && detail?.id === currentPostId.value
      && (detailRemoved.value || !(error instanceof ForumError && error.reason === 'notFound')) ? [detail] : []
  })
  const postDetail = computed(() => attributedDetail.value[0] ?? null)
  watch([viewMode, currentPostId, detailSource], () => {
    retainedDetail.release()
    pendingReplyLocate = null
  }, {flush: 'sync'})
  watch([currentPostId, detailSource], () => {
    clearChildThreads()
    resetInlineReplyDraft()
  })
  const detailPrivateMeta = computed<ForumDetailPrivateMeta | null>(() => {
    if (detailSource.value !== 'private') return null
    const detail = retainedDetail.privateData.value ?? privateDetail.data.value
    if (!detail || detail.id !== currentPostId.value || detail.status === 'published') return null
    return {
      status: normalizePostStatus(detail.status),
      reviewReason: detail.reviewReason || detail.review?.reason || '',
      moderationReason: detail.moderationReason || '',
      canEdit: detail.canEdit,
      canDelete: detail.canDelete,
      storageBytes: detail.storageBytes ?? 0,
    }
  })
  const detailReviewWaiting = ref<ForumDetailReviewWaiting | null>(null)
  const detailLoading = computed(() => !!detailSource.value && detailQuery.value.isLoading.value)
  const detailError = computed(() => detailSource.value ? queryError(detailQuery.value.error.value) : '')
  const repliesPage = ref(1)
  const repliesPageSize = ref(20)
  const repliesEnabled = ref(false)
  const locatingReply = ref(false)
  const repliesKey = computed<RepliesKey | undefined>(() =>
    repliesEnabled.value && !detailPrivateMeta.value && currentPostId.value
      ? [currentPostId.value, repliesPage.value, repliesPageSize.value] : undefined)
  const repliesQuery = repo.replies.use(() => repliesKey.value, () => !detailRemoved.value)
  const repliesMotion = useForumListMotion({allowReducedMotionFade: true})
  const childRepliesMotion = useForumListMotion({allowReducedMotionFade: true})
  let armedRepliesKeyHash = ''
  const serializeRepliesKey = (key?: RepliesKey): string => (key ? key.join(':') : '')
  watch(repliesKey, () => {
    armedRepliesKeyHash = ''
    repliesMotion.stop()
    childRepliesMotion.stop()
  }, {flush: 'sync'})
  // 同帖同页发生数据原地更新（30s 静默轮询、SSE 推送、发表或撤回评论）时自动开启列表进出动效；
  // 首次加载与翻页/切帖因 armedRepliesKeyHash 尚未武装而保持静默瞬切。
  watch(repliesQuery.data, (next, prev) => {
    const keyHash = serializeRepliesKey(repliesKey.value)
    if (!keyHash || !next) {
      armedRepliesKeyHash = ''
      return
    }
    if (armedRepliesKeyHash === keyHash && prev && next !== prev) {
      repliesMotion.start()
      childRepliesMotion.start()
    } else {
      armedRepliesKeyHash = keyHash
    }
  }, {flush: 'sync'})
  const replies = useForumAttribution(() => repliesQuery.data.value?.list ?? [])
  const repliesTotal = computed(() => repliesQuery.data.value?.total ?? 0)
  const repliesLoading = computed(() => locatingReply.value || repliesQuery.isLoading.value)
  const replyLookupError = ref('')
  const repliesError = computed(() => replyLookupError.value || queryError(repliesQuery.error.value))
  const focusedReplyId = ref(0)
  const childThreads = reactive<Record<number, ForumChildThreadState>>({})
  const childThreadsRevision = ref(0)

  function clearChildThreads(): void {
    for (const key of Object.keys(childThreads)) {
      delete childThreads[Number(key)]
    }
    childThreadsRevision.value += 1
  }

  // 说明：汇总当前帖子上下文参与者（楼主置顶 + 当前已加载的主楼及子回复作者去重），供内联 @ 检索器空关键词零请求展示。
  const mentionLocalParticipants = computed<ForumMentionCandidate[]>(() => {
    const detail = postDetail.value
    if (!detail) return []
    const seen = new Set<number>()
    const list: ForumMentionCandidate[] = []
    const pushCandidate = (
      userId: number,
      nickName: string,
      avatar: string | undefined,
      equippedTitle: ForumReply['authorTitle'],
      isPostAuthor: boolean,
    ): void => {
      if (!Number.isSafeInteger(userId) || userId <= 0 || seen.has(userId)) return
      const cleanName = (nickName || '').trim()
      if (!cleanName) return
      seen.add(userId)
      list.push({
        userId,
        nickName: cleanName,
        avatar: avatar || '',
        equippedTitle: equippedTitle ?? null,
        isPostAuthor,
        isParticipant: true,
      })
    }

    pushCandidate(detail.authorId, detail.authorName, detail.authorAvatar, detail.authorTitle, true)

    const collectReply = (reply: ForumReply): void => {
      pushCandidate(
        reply.authorId,
        reply.authorName,
        reply.authorAvatar,
        reply.authorTitle,
        reply.authorId === detail.authorId,
      )
    }

    for (const root of replies.value) {
      collectReply(root)
      const thread = childThreads[root.id]
      const children = thread?.expanded ? thread.list : (root.subReplies ?? [])
      for (const child of children) {
        collectReply(child)
      }
    }
    return list
  })

  const currentAuthorId = ref(0)
  const {profile: authorProfile, loading: authorProfileLoading, error: profileError} =
    useForumAuthor(() => currentAuthorId.value)
  const authorProfileError = computed(() => queryError(profileError.value))
  const authorPostsPage = ref(1)
  const authorPostsPageSize = 20
  const authorSearch = ref('')
  const authorSort = ref<ForumAuthorSort>('latest')
  const authorBannerMutating = ref(false)
  const authorPostsKey = shallowRef<Parameters<typeof repo.posts.load>[0]>()
  const authorPostsQuery = repo.posts.use(() => authorPostsKey.value)
  const authorPostsMotion = useForumListMotion()
  watch(authorPostsKey, authorPostsMotion.stop, {flush: 'sync'})
  const authorPosts = useForumAttribution(() => authorPostsQuery.data.value?.list ?? [])
  const authorPostsTotal = computed(() => authorPostsQuery.data.value?.total ?? 0)
  const authorPostsLoading = authorPostsQuery.isLoading
  const authorPostsError = computed(() => queryError(authorPostsQuery.error.value))

  const mySection = ref<ForumMySection>('posts')
  const myStatus = ref<ForumMyPostFilterStatus>('all')
  const mySearch = ref('')
  const myPostsPage = ref(1)
  const myPostsPageSize = 20
  const myStatusPages = new Map<ForumMyPostFilterStatus, number>()
  const myPostsKey = shallowRef<Parameters<typeof repo.myPosts.load>[0]>()
  const myPostsQuery = repo.myPosts.use(() => myPostsKey.value)
  const myPostsMotion = useForumListMotion()
  watch(myPostsKey, myPostsMotion.stop, {flush: 'sync'})
  const myPosts = useForumAttribution(() => myPostsQuery.data.value?.list ?? [])
  const myPostsTotal = computed(() => myPostsQuery.data.value?.total ?? 0)
  const myPostsLoading = myPostsQuery.isLoading
  const myPostsError = computed(() => queryError(myPostsQuery.error.value))
  const overviewEnabled = ref(false)
  const overviewQuery = repo.overview.use(() => overviewEnabled.value ? true : undefined)
  const myOverview = computed(() => overviewQuery.data.value ?? null)
  const myOverviewLoading = overviewQuery.isLoading
  const deletingPostId = ref(0)
  const deletingReplyId = ref(0)
  const draftsEnabled = ref(false)
  const draftsQuery = repo.drafts.use(() => draftsEnabled.value ? true : undefined)
  const localDrafts = computed(() => draftsQuery.data.value ?? [])
  const localDraftsLoading = draftsQuery.isLoading

  const titleDrawerOpen = ref(false)
  const titlesEnabled = ref(false)
  const titlesQuery = repo.titles.use(() => true, () => titlesEnabled.value)
  const myTitleCenter = computed(() => titlesQuery.data.value ?? null)
  const myTitlesLoading = titlesQuery.isLoading
  const myTitlesUnsupported = computed(() => {
    const error = titlesQuery.error.value
    return error instanceof ForumError && (error.reason === 'unsupported' || error.reason === 'notFound')
  })
  const myTitlesError = computed(() => myTitlesUnsupported.value ? '' : queryError(titlesQuery.error.value))
  const equippingTitleCode = ref<string | null>(null)

  let detailSequence = 0
  let repliesSequence = 0
  let replySubmitSequence = 0
  let inlineReplySubmitSequence = 0
  let editDetailSequence = 0
  let reviewPollSequence = 0
  let pendingReplyLocate: {postId: number; replyId: number; page: number} | null = null
  let postsSearchTimer: ReturnType<typeof setTimeout> | null = null
  let authorSearchTimer: ReturnType<typeof setTimeout> | null = null
  let mySearchTimer: ReturnType<typeof setTimeout> | null = null
  let reviewPollTimer: ReturnType<typeof setTimeout> | null = null

  // 写后刷新可能使原末页消失。页码回退由各视图执行，所有结果仍从同一查询读取。
  watch(postsQuery.data, (data) => {
    if (!data) return
    const last = Math.max(1, Math.ceil(data.total / postsPageSize))
    if (postsPage.value > last) void loadPosts(last)
  })
  watch(authorPostsQuery.data, (data) => {
    if (!data) return
    const last = Math.max(1, Math.ceil(data.total / authorPostsPageSize))
    if (authorPostsPage.value > last) void loadAuthorPosts(last)
  })
  watch(myPostsQuery.data, (data) => {
    if (!data) return
    const last = Math.max(1, Math.ceil(data.total / myPostsPageSize))
    if (myPostsPage.value > last) void loadMyPosts(last)
  })
  watch(repliesQuery.data, (data) => {
    if (!data || !repliesEnabled.value || detailRemoved.value) return
    const last = Math.max(1, Math.ceil(data.total / Math.max(1, repliesPageSize.value)))
    if (repliesPage.value > last) void loadReplies(currentPostId.value, last)
  })

  // =============== 发帖与编辑草稿状态 ===============
  const postDraft = reactive({
    editingPostId: 0,
    editingStatus: '' as '' | ForumPostStatus,
    editingReviewReason: '',
    editingOriginalCategory: null as ForumCategory | null,
    editingOriginalCoverId: 0,
    coverAction: 'keep' as ForumCoverAction,
    bodyFormat: 'markdown' as 'markdown' | 'plain',
    plainKeepResources: [] as ForumResource[],
    localDraftId: 0,
    categoryId: null as number | null,
    title: '',
    coverJpeg: '',
    croppingCover: false,
    body: '',
    editingMentions: [] as ForumMentionUser[],
    bindings: createEmptyBindings(),
    requestId: createForumRequestId(),
    lastSubmittedSignature: '',
    submitting: false,
    savingDraft: false,
    loadingEditDetail: false,
    editLoadError: '',
    lastError: '',
  })

  // 底部主楼回复草稿状态（保留重试 requestId 与已选图片）
  const replyDraft = reactive({
    body: '',
    bindings: createEmptyBindings(),
    requestId: createForumRequestId(),
    lastSubmittedSignature: '',
    submitting: false,
    lastError: '',
  })

  // 楼层内隐式回复草稿状态（挂在目标主楼下方，删除初始 @ 胶囊时 replyToReplyId 自动归零）
  const inlineReplyDraft = reactive({
    rootReplyId: 0,
    replyToReplyId: 0,
    body: '',
    bindings: createEmptyBindings(),
    requestId: createForumRequestId(),
    lastSubmittedSignature: '',
    submitting: false,
    lastError: '',
  })

  // 资源操作与举报弹窗状态
  const busyResourceAction = ref('')
  const reportModalOpen = ref(false)
  const reportTarget = ref<ForumReportTarget | null>(null)
  const reportSubmitting = ref(false)

  const enabledCategories = computed(() => categories.value.filter((item) => item.enabled))
  const isOwnPostDetail = computed(() => Boolean(
    postDetail.value && currentUserId.value > 0 && postDetail.value.authorId === currentUserId.value,
  ))
  const isOwnAuthorProfile = computed(() => Boolean(
    currentUserId.value > 0 && (authorProfile.value?.authorId ?? currentAuthorId.value) === currentUserId.value,
  ))
  const hasRejectedPosts = computed(() => (myOverview.value?.postCounts.rejected ?? 0) > 0)

  const showAuthorBack = computed(() => (
    entry === 'profile'
      ? !isOwnAuthorProfile.value || navStack.value.length > 0
      : true
  ))

  const backButtonLabel = computed(() => {
    const prev = navStack.value[navStack.value.length - 1]
    if (!prev) return entry === 'profile' ? '返回我的主页' : '返回论坛'
    if (prev.mode === 'author') return prev.authorId === currentUserId.value ? '返回我的主页' : '返回作者主页'
    if (prev.mode === 'detail') return '返回帖子'
    return entry === 'profile' ? '返回我的主页' : '返回论坛'
  })

  function clearReviewPollTimer(): void {
    if (reviewPollTimer) {
      clearTimeout(reviewPollTimer)
      reviewPollTimer = null
    }
  }

  function stopReviewPolling(clearState = true): void {
    reviewPollSequence++
    clearReviewPollTimer()
    if (clearState) {
      detailReviewWaiting.value = null
    }
  }

  function clearDebounceTimers(): void {
    if (postsSearchTimer) {
      clearTimeout(postsSearchTimer)
      postsSearchTimer = null
    }
    if (authorSearchTimer) {
      clearTimeout(authorSearchTimer)
      authorSearchTimer = null
    }
    if (mySearchTimer) {
      clearTimeout(mySearchTimer)
      mySearchTimer = null
    }
    clearReviewPollTimer()
  }

  function snapshotCurrentView(): NavHistoryEntry | null {
    if (viewMode.value === 'compose') return null
    if (viewMode.value === 'author' && currentAuthorId.value > 0) {
      return {mode: 'author', authorId: currentAuthorId.value}
    }
    if (viewMode.value === 'detail' && currentPostId.value > 0) {
      if (detailReviewWaiting.value) return null
      return {mode: 'detail', postId: currentPostId.value, isPrivate: Boolean(detailPrivateMeta.value)}
    }
    return {mode: 'list'}
  }

  function pushNavHistory(): void {
    const snap = snapshotCurrentView()
    if (!snap) return
    const last = navStack.value[navStack.value.length - 1]
    if (last && JSON.stringify(last) === JSON.stringify(snap)) return
    navStack.value.push(snap)
    if (navStack.value.length > 20) navStack.value.shift()
  }

  // =============== 广场分类与帖子列表加载 ===============
  async function loadCategories(force = false): Promise<void> {
    if (!isAuthenticated.value) return
    const key = accountSessionKey.value
    try {
      const list = await repo.categories.load(true, force)
      if (key !== accountSessionKey.value) return
      if (selectedCategoryId.value > 0 && !list?.some((item) => item.id === selectedCategoryId.value)) {
        selectCategory(0)
      }
      if (postDraft.editingPostId === 0 && postDraft.categoryId === null && enabledCategories.value.length > 0) {
        postDraft.categoryId = enabledCategories.value[0].id
      }
    } catch (error) {
      if (key === accountSessionKey.value && !isCancelledError(error)) message.error(formatErrorMessage(error))
    }
  }

  async function loadPosts(page = postsPage.value, force = false): Promise<void> {
    if (!isAuthenticated.value) return
    const categoryId = selectedCategoryId.value
    const onlyFeatured = postsOnlyFeatured.value
    const keyword = extractForumShareCode(postsSearch.value) ? '' : postsSearch.value.trim().slice(0, 120)
    const selection = [categoryId, 0, keyword, onlyFeatured, '', page, postsPageSize] as const
    const key = accountSessionKey.value
    if (JSON.stringify(postsKey.value) !== JSON.stringify(selection)) postsKey.value = selection
    const selected = postsKey.value
    if (force) pendingPostsUpdate.value = false
    postsPage.value = page
    try {
      const result = await repo.posts.load(selection, force)
      if (key !== accountSessionKey.value || postsKey.value !== selected) return
      const lastPage = Math.max(1, Math.ceil(result.total / postsPageSize))
      if (page > lastPage) {
        await loadPosts(lastPage, force)
        return
      }
      postsPage.value = result.page || page
      if (!keyword) categoryPages.set(buildCategoryPageCacheKey(categoryId, onlyFeatured), postsPage.value)
    } catch {
      // 查询错误由共享列表状态显示。
    }
  }

  async function refreshList(force = true): Promise<void> {
    if (force) {
      void syncForumTitleStylesheet(true)
      void syncForumLimits(true)
    }
    await Promise.all([loadCategories(force), loadPosts(postsPage.value, force), loadMyOverview(force)])
  }

  function selectCategory(categoryId: number): void {
    if (selectedCategoryId.value === categoryId) return
    selectedCategoryId.value = categoryId
    const cacheKey = buildCategoryPageCacheKey(categoryId, postsOnlyFeatured.value)
    const targetPage = postsSearch.value.trim() ? 1 : (categoryPages.get(cacheKey) ?? 1)
    void loadPosts(targetPage)
  }

  // 切换广场「只看精华」筛选：与全量列表使用独立分桶键，切换时可按需复用该分桶页码，绝不与全量缓存串页。
  function setPostsOnlyFeatured(onlyFeatured: boolean): void {
    if (postsOnlyFeatured.value === onlyFeatured) return
    postsOnlyFeatured.value = onlyFeatured
    const cacheKey = buildCategoryPageCacheKey(selectedCategoryId.value, onlyFeatured)
    const targetPage = postsSearch.value.trim() ? 1 : (categoryPages.get(cacheKey) ?? 1)
    void loadPosts(targetPage, false)
  }

  function togglePostsOnlyFeatured(): void {
    setPostsOnlyFeatured(!postsOnlyFeatured.value)
  }

  // 更新广场帖子搜索关键词：输入过程防抖触发服务端搜索，清空为空时立即恢复当前分类列表。
  function setPostsSearch(keyword: string): void {
    const prevTrimmed = postsSearch.value.trim()
    postsSearch.value = keyword
    if (postsSearchTimer) {
      clearTimeout(postsSearchTimer)
      postsSearchTimer = null
    }
    const nextTrimmed = keyword.trim()
    if (nextTrimmed === prevTrimmed) return
    if (extractForumShareCode(keyword)) return
    if (nextTrimmed === '') {
      const cacheKey = buildCategoryPageCacheKey(selectedCategoryId.value, postsOnlyFeatured.value)
      void loadPosts(categoryPages.get(cacheKey) ?? 1, false)
      return
    }
    postsSearchTimer = setTimeout(() => {
      postsSearchTimer = null
      void loadPosts(1, false)
    }, 260)
  }

  // 回车立即触发广场帖子搜索，跳过等待防抖窗口。
  function submitPostsSearch(): void {
    if (postsSearchTimer) {
      clearTimeout(postsSearchTimer)
      postsSearchTimer = null
    }
    const shareCode = extractForumShareCode(postsSearch.value)
    if (shareCode) {
      setPostsSearch('')
      requestForumShare(shareCode)
      return
    }
    const cacheKey = buildCategoryPageCacheKey(selectedCategoryId.value, postsOnlyFeatured.value)
    const targetPage = postsSearch.value.trim() ? 1 : (categoryPages.get(cacheKey) ?? 1)
    void loadPosts(targetPage, false)
  }

  function changePostsPage(page: number): void {
    void loadPosts(page)
  }

  function openList(force = false): void {
    stopReviewPolling()
    navStack.value = []
    viewMode.value = 'list'
    refreshReturningList(force)
  }

  // =============== 帖子详情与私读预览 ===============
  async function openPostDetail(postId: number, replyId = 0, pushHistory = true): Promise<void> {
    if (!postId || !isAuthenticated.value) return
    if (pushHistory && !(viewMode.value === 'detail' && currentPostId.value === postId && !detailPrivateMeta.value && !detailReviewWaiting.value)) {
      pushNavHistory()
    }
    stopReviewPolling()
    if (currentPostId.value !== postId || detailSource.value !== 'public') resetReplyDraft()
    currentPostId.value = postId
    detailSource.value = 'public'
    viewMode.value = 'detail'
    repliesPage.value = 1
    await Promise.all([loadPostDetail(postId), loadReplies(postId, 1, replyId)])
  }

  async function openPrivatePostDetail(postId: number, pushHistory = true): Promise<void> {
    if (!postId || !isAuthenticated.value) return
    if (pushHistory) {
      pushNavHistory()
    }
    stopReviewPolling()
    resetReplyDraft()
    repliesEnabled.value = false
    replyLookupError.value = ''
    currentPostId.value = postId
    detailSource.value = 'private'
    viewMode.value = 'detail'

    const key = accountSessionKey.value
    const sequence = ++detailSequence
    const current = () => key === accountSessionKey.value && sequence === detailSequence && postId === currentPostId.value
    try {
      const detail = await repo.myDetail.load(postId)
      if (!current()) return
      recordRecentPost(detail, normalizePostStatus(detail.status))
      if (detail.status === 'published') await loadReplies(postId, 1)
    } catch (error) {
      if (current() && error instanceof ForumError && error.reason === 'notFound') preserveUnavailableDetail(postId, true)
    }
  }

  // =============== 发帖后审核结果轮询 ===============
  // 说明：新帖发布后服务端可能进入机审或人工审核队列，公开详情会返回 notFound；先展示审核等待加载态并轮询作者私有详情，
  // 通过后自动进入公开详情，驳回则展示原因与重提入口，超时则转入审核队列提示并允许私读预览或返回主页。
  async function pollPostReviewStatus(
    postId: number,
    postTitle: string,
    attempt: number,
    sequence: number,
    sessionKey: string,
  ): Promise<void> {
    const isCurrent = () => (
      sessionKey === accountSessionKey.value
      && sequence === reviewPollSequence
      && postId === currentPostId.value
      && viewMode.value === 'detail'
    )
    if (!isCurrent()) return

    detailReviewWaiting.value = {
      postId,
      phase: 'polling',
      attempt,
      maxAttempts: POST_REVIEW_MAX_ATTEMPTS,
      postTitle,
    }

    const scheduleNextOrTimeout = (): void => {
      if (!isCurrent()) return
      if (attempt < POST_REVIEW_MAX_ATTEMPTS) {
        const delay = POST_REVIEW_POLL_DELAYS_MS[attempt - 1] ?? 3000
        clearReviewPollTimer()
        if (!active.value) return
        reviewPollTimer = setTimeout(() => {
          reviewPollTimer = null
          void pollPostReviewStatus(postId, postTitle, attempt + 1, sequence, sessionKey)
        }, delay)
        return
      }
      clearReviewPollTimer()
      detailReviewWaiting.value = {
        postId,
        phase: 'timeout',
        attempt,
        maxAttempts: POST_REVIEW_MAX_ATTEMPTS,
        postTitle,
      }
      refreshForumContent()
    }

    const finishAsPublished = async (detail: ForumPostDetail, source: 'public' | 'private'): Promise<void> => {
      if (!isCurrent()) return
      stopReviewPolling(true)
      detailSource.value = source
      recordRecentPost(detail, null)
      refreshForumContent()
      if (attempt > 1) {
        message.success('审核通过，帖子已公开发布')
      }
      await loadReplies(postId, 1, 0)
    }

    try {
      const detail = await repo.myDetail.load(postId, true)
      if (!isCurrent()) return

      if (detail.status === 'published') {
        await finishAsPublished(detail, 'private')
        return
      }

      if (detail.status === 'rejected' || detail.status === 'hidden') {
        stopReviewPolling(true)
        detailSource.value = 'private'
        recordRecentPost(detail, normalizePostStatus(detail.status))
        refreshForumContent()
        message.warning(
          detail.status === 'rejected'
            ? '帖子审核未通过，请查看原因并修改后重新提交'
            : '该帖子当前已隐藏，仅你本人可见',
        )
        return
      }

      scheduleNextOrTimeout()
    } catch (error) {
      if (!isCurrent()) return
      // 兼容旧版服务端未提供私有详情接口的情况：尝试读取公开详情，若已发布直接展示。
      if (error instanceof ForumError && error.reason === 'notFound') {
        try {
          const publicDetail = await repo.detail.load(postId, true)
          if (!isCurrent()) return
          await finishAsPublished(publicDetail, 'public')
          return
        } catch {
          if (!isCurrent()) return
        }
      }
      scheduleNextOrTimeout()
    }
  }

  async function openPublishedPostWithReview(postId: number, postTitle = ''): Promise<void> {
    if (!postId || !isAuthenticated.value) return
    stopReviewPolling(false)
    resetReplyDraft()
    detailSource.value = null
    repliesEnabled.value = false
    replyLookupError.value = ''
    currentPostId.value = postId
    viewMode.value = 'detail'
    repliesPage.value = 1

    const sequence = ++reviewPollSequence
    const sessionKey = accountSessionKey.value
    await pollPostReviewStatus(postId, postTitle.trim(), 1, sequence, sessionKey)
  }

  async function retryPostReviewCheck(): Promise<void> {
    const waiting = detailReviewWaiting.value
    if (!waiting || !isAuthenticated.value) return
    await openPublishedPostWithReview(waiting.postId, waiting.postTitle)
  }

  async function refreshCurrentDetail(): Promise<void> {
    if (!currentPostId.value || detailRemoved.value) return
    if (detailReviewWaiting.value && detailReviewWaiting.value.postId === currentPostId.value) {
      await retryPostReviewCheck()
      return
    }
    if (detailSource.value === 'private') {
      const postId = currentPostId.value
      const scope = accountSessionKey.value
      try {
        await repo.myDetail.load(postId, true)
        if (repliesKey.value && currentPostId.value === postId && scope === accountSessionKey.value) {
          await Promise.all([
            loadReplies(postId, repliesPage.value, 0, true),
            refreshExpandedReplyChildren(postId, true),
          ])
        }
      } catch (error) {
        if (currentPostId.value !== postId || scope !== accountSessionKey.value || isCancelledError(error)) return
        if (error instanceof ForumError && error.reason === 'notFound') preserveUnavailableDetail(postId, true)
        message.error(formatErrorMessage(error))
      }
      return
    }
    await Promise.all([
      loadPostDetail(currentPostId.value, true),
      loadReplies(currentPostId.value, repliesPage.value, 0, true),
      refreshExpandedReplyChildren(currentPostId.value, true),
    ])
  }

  async function loadPostDetail(postId = currentPostId.value, force = false): Promise<void> {
    if (!postId || !isAuthenticated.value) return
    const key = accountSessionKey.value
    const sequence = ++detailSequence
    const current = () => key === accountSessionKey.value && sequence === detailSequence && postId === currentPostId.value
    try {
      const result = await repo.detail.load(postId, force)
      if (current() && !detailRemoved.value) recordRecentPost(result, null)
    } catch (error) {
      if (!current() || isCancelledError(error)) return
      if (error instanceof ForumError && error.reason === 'notFound') preserveUnavailableDetail(postId, false)
      if (force) message.error(formatErrorMessage(error))
    }
  }

  // =============== 最近打开标签切换与关闭 ===============
  // 说明：复用浏览器标签页交互模型，切换标签时不额外压入返回栈；关闭激活标签自动切至相邻标签，关闭最后一张标签则退回非详情入口。
  async function switchRecentPost(tab: ForumRecentPostTab): Promise<void> {
    if (!tab?.id || !isAuthenticated.value) return
    if (viewMode.value === 'detail' && currentPostId.value === tab.id) return
    if (tab.isPrivate) {
      await openPrivatePostDetail(tab.id, false)
    } else {
      await openPostDetail(tab.id, 0, false)
    }
  }

  async function closeRecentPost(postId: number): Promise<void> {
    if (!postId) return
    const currentIndex = recentPosts.value.findIndex((item) => item.id === postId)
    removeRecentPost(postId)
    navStack.value = navStack.value.filter((item) => !(item.mode === 'detail' && item.postId === postId))
    if (viewMode.value !== 'detail' || currentPostId.value !== postId) return

    const remaining = recentPosts.value
    if (remaining.length > 0) {
      const nextIndex = currentIndex >= 0 ? Math.min(currentIndex, remaining.length - 1) : 0
      const nextTab = remaining[nextIndex]
      if (nextTab) {
        await switchRecentPost(nextTab)
        return
      }
    }

    while (navStack.value.length > 0 && navStack.value[navStack.value.length - 1].mode === 'detail') {
      navStack.value.pop()
    }
    await goBack(false)
  }

  function closeOtherRecentTabs(): void {
    if (!currentPostId.value) return
    closeOtherRecentPosts(currentPostId.value)
  }

  // =============== 主楼子回复按需展开与分页 ===============
  // 说明：主楼折叠态最多展示 3 条子回复预览；用户点击展开或由通知定位子回复时，按 10 条/页拉取该主楼全部可见子回复。
  async function loadReplyChildren(
    rootReplyId: number,
    page = 1,
    force = false,
    postId = currentPostId.value,
  ): Promise<ForumChildThreadState | null> {
    if (!postId || !rootReplyId || !isAuthenticated.value || detailPrivateMeta.value || detailRemoved.value) {
      return null
    }
    const key = accountSessionKey.value
    const prev = childThreads[rootReplyId]
    const wasExpanded = Boolean(prev?.expanded)
    const normalizedPage = Math.max(1, page)
    const rootRow = replies.value.find((item) => item.id === rootReplyId)
    const previewSeed = (rootRow?.subReplies ?? []).slice(0, REPLY_CHILDREN_PREVIEW_LIMIT)
    const initialList = prev?.list.length ? prev.list : previewSeed
    const initialTotal = prev?.total || Math.max(rootRow?.subReplyCount ?? 0, rootRow?.subReplies?.length ?? 0)
    const seq = (prev?.seq ?? 0) + 1
    const state: ForumChildThreadState = {
      expanded: true,
      page: normalizedPage,
      pageSize: REPLY_CHILDREN_PAGE_SIZE,
      total: initialTotal,
      list: initialList,
      loading: true,
      error: '',
      seq,
    }
    if (wasExpanded && prev && prev.page !== normalizedPage) {
      childRepliesMotion.stop()
    }
    childThreads[rootReplyId] = state
    childThreadsRevision.value += 1

    const isCurrent = () => (
      key === accountSessionKey.value
      && postId === currentPostId.value
      && viewMode.value === 'detail'
      && childThreads[rootReplyId]?.seq === seq
    )

    try {
      const result = await repo.replyChildren.load([postId, rootReplyId, state.page, REPLY_CHILDREN_PAGE_SIZE], force)
      if (!isCurrent()) return null
      const pageSize = result.pageSize || REPLY_CHILDREN_PAGE_SIZE
      if (result.total <= 0) {
        childRepliesMotion.start()
        delete childThreads[rootReplyId]
        childThreadsRevision.value += 1
        return null
      }
      const lastPage = Math.max(1, Math.ceil(result.total / Math.max(1, pageSize)))
      if (state.page > lastPage) {
        return await loadReplyChildren(rootReplyId, lastPage, force, postId)
      }
      const nextList = replaceEqualDeep(initialList, result.list ?? [])
      const nextPage = result.page || state.page
      const shouldAnimate = !wasExpanded || (prev?.page === nextPage && nextList !== initialList)
      if (shouldAnimate) {
        childRepliesMotion.start()
      }
      const nextState: ForumChildThreadState = {
        expanded: true,
        page: nextPage,
        pageSize,
        total: result.total,
        list: nextList,
        loading: false,
        error: '',
        seq,
      }
      childThreads[rootReplyId] = nextState
      childThreadsRevision.value += 1
      return nextState
    } catch (error) {
      if (!isCurrent() || isCancelledError(error)) return null
      if (error instanceof ForumError && error.reason === 'notFound') {
        childRepliesMotion.start()
        delete childThreads[rootReplyId]
        childThreadsRevision.value += 1
        void loadReplies(postId, repliesPage.value, 0, true)
        return null
      }
      childThreads[rootReplyId] = {
        ...state,
        loading: false,
        error: formatErrorMessage(error),
      }
      childThreadsRevision.value += 1
      return null
    }
  }

  function collapseReplyChildren(rootReplyId: number): void {
    if (!childThreads[rootReplyId]) return
    childRepliesMotion.start()
    delete childThreads[rootReplyId]
    childThreadsRevision.value += 1
  }

  function changeReplyChildrenPage(rootReplyId: number, page: number): void {
    if (detailRemoved.value) return
    void loadReplyChildren(rootReplyId, page, false)
  }

  async function refreshExpandedReplyChildren(postId = currentPostId.value, force = true): Promise<void> {
    if (!postId) return
    const expandedIds = Object.keys(childThreads)
      .map((raw) => Number(raw))
      .filter((id) => id > 0 && childThreads[id]?.expanded)
    if (!expandedIds.length) return
    await Promise.all(
      expandedIds.map((rootId) => loadReplyChildren(rootId, childThreads[rootId]?.page || 1, force, postId)),
    )
  }

  // 旧服务端未实现 locate 接口时的降级扫描：逐页查找回复所在页码。
  async function findReplyPage(postId: number, replyId: number, current: () => boolean): Promise<number | null> {
    for (let page = 1; current() && active.value; page++) {
      const result = await repo.replies.load([postId, page, 100], true)
      const list = result.list ?? []
      const index = list.findIndex((reply) => reply.id === replyId || reply.subReplies?.some((child) => child.id === replyId))
      const size = result.pageSize || 100
      if (index >= 0) return Math.floor(((page - 1) * size + index) / repliesPageSize.value) + 1
      if (!list.length || page * size >= result.total) break
    }
    return null
  }

  async function loadReplies(postId = currentPostId.value, page = repliesPage.value, replyId = 0, force = false): Promise<void> {
    if (!postId || !isAuthenticated.value || detailPrivateMeta.value || detailRemoved.value) return
    const key = accountSessionKey.value
    const sequence = ++repliesSequence
    const current = () => key === accountSessionKey.value && sequence === repliesSequence && postId === currentPostId.value && viewMode.value === 'detail'
    const initialPage = page
    pendingReplyLocate = null
    replyLookupError.value = ''
    focusedReplyId.value = 0
    locatingReply.value = Boolean(replyId)
    let locatedRootReplyId = 0
    let locatedChildPage = 0
    let locateMissing = false
    try {
      if (replyId) {
        repliesEnabled.value = false
        try {
          const location = await locateForumReply(postId, replyId, repliesPageSize.value, REPLY_CHILDREN_PAGE_SIZE)
          if (!current()) return
          if (!active.value) {
            pendingReplyLocate = {postId, replyId, page: initialPage}
            return
          }
          page = Math.max(1, location.page || 1)
          locatedRootReplyId = location.rootReplyId || 0
          locatedChildPage = location.childPage || 0
        } catch (locateError) {
          if (!current()) return
          if (locateError instanceof ForumError && locateError.reason === 'notFound') {
            locateMissing = true
          } else if (locateError instanceof ForumError && (locateError.reason === 'unsupported' || locateError.reason === 'bridgeUnsupported')) {
            const foundPage = await findReplyPage(postId, replyId, current)
            if (!current()) return
            if (!active.value) {
              pendingReplyLocate = {postId, replyId, page: initialPage}
              return
            }
            page = foundPage ?? page
          } else {
            throw locateError
          }
        }
      }
      repliesPage.value = page
      repliesEnabled.value = true
      const result = await repo.replies.load([postId, page, repliesPageSize.value], force || Boolean(replyId))
      if (!current()) return
      const lastPage = Math.max(1, Math.ceil(result.total / Math.max(1, repliesPageSize.value)))
      if (page > lastPage) {
        if (replyId && active.value) {
          message.warning('该回复当前不可见，已打开所属帖子。')
        }
        await loadReplies(postId, lastPage, 0, force)
        return
      }
      if (replyId && active.value) {
        if (locateMissing) {
          message.warning('该回复当前不可见，已打开所属帖子。')
          return
        }
        if (locatedRootReplyId > 0 && locatedChildPage > 0) {
          const thread = await loadReplyChildren(locatedRootReplyId, locatedChildPage, true, postId)
          if (!current()) return
          if (thread?.list.some((item) => item.id === replyId)) {
            focusedReplyId.value = replyId
          } else {
            message.warning('该回复当前不可见，已打开所属帖子。')
          }
          return
        }
        const matchedDirectly = result.list?.some(
          (reply) => reply.id === replyId || reply.subReplies?.some((child) => child.id === replyId),
        )
        if (matchedDirectly) focusedReplyId.value = replyId
        else message.warning('该回复当前不可见，已打开所属帖子。')
      }
    } catch (error) {
      if (current() && replyId) replyLookupError.value = queryError(error)
    } finally {
      if (current()) locatingReply.value = false
    }
  }

  function changeRepliesPage(page: number): void {
    if (detailRemoved.value) return
    resetInlineReplyDraft()
    repliesPage.value = page
    void loadReplies(currentPostId.value, page)
  }

  // =============== 作者主页 ===============
  async function loadAuthorProfile(authorId = currentAuthorId.value, force = false): Promise<void> {
    if (!authorId || !isAuthenticated.value) return
    try {
      await repo.authors.load(authorId, force)
    } catch {
      // 查询错误由作者档案状态显示。
    }
  }

  async function loadAuthorPosts(page = authorPostsPage.value, force = false): Promise<void> {
    if (!isAuthenticated.value || !currentAuthorId.value) return
    const selection = [0, currentAuthorId.value, authorSearch.value.trim().slice(0, 120),
      false, authorSort.value, page, authorPostsPageSize] as const
    const key = accountSessionKey.value
    authorPostsKey.value = selection
    authorPostsPage.value = page
    try {
      const result = await repo.posts.load(selection, force)
      if (key !== accountSessionKey.value || authorPostsKey.value !== selection) return
      const lastPage = Math.max(1, Math.ceil(result.total / authorPostsPageSize))
      if (page > lastPage) await loadAuthorPosts(lastPage, force)
    } catch {
      // 查询错误由共享分页状态显示。
    }
  }

  async function openAuthorProfile(authorId: number, resetStack = false, force = false): Promise<void> {
    if (!authorId || !isAuthenticated.value) return
    // 说明：论坛页点击本人署名时直接切到社区侧边栏「个人」子页，避免与个人入口重复呈现本人主页。
    if (entry === 'forum' && authorId === currentUserId.value) {
      stopReviewPolling()
      await router.push('/community/profile')
      return
    }
    const effectiveResetStack = resetStack || (entry === 'profile' && authorId === currentUserId.value)
    if (effectiveResetStack) {
      navStack.value = []
    } else if (!(viewMode.value === 'author' && currentAuthorId.value === authorId)) {
      pushNavHistory()
    }
    stopReviewPolling()
    const switchedAuthor = currentAuthorId.value !== authorId
    currentAuthorId.value = authorId
    if (switchedAuthor) {
      authorPostsKey.value = undefined
      authorSearch.value = ''
      authorSort.value = 'latest'
      authorPostsPage.value = 1
    }
    viewMode.value = 'author'
    if (authorId === currentUserId.value) {
      await Promise.all([
        loadAuthorProfile(authorId, force),
        loadMyOverview(force),
        loadLocalDrafts(force),
        mySection.value === 'posts' ? loadMyPosts(myPostsPage.value, force) : Promise.resolve(),
      ])
      return
    }
    await Promise.all([
      loadAuthorProfile(authorId, force),
      loadAuthorPosts(switchedAuthor ? 1 : authorPostsPage.value, force),
    ])
  }

  async function openSelfProfile(options?: {
    section?: ForumMySection
    status?: ForumMyPostFilterStatus
    resetStack?: boolean
    force?: boolean
  }): Promise<void> {
    if (!currentUserId.value || !isAuthenticated.value) return
    stopReviewPolling()
    if (entry === 'forum') {
      forumSelfStudioTarget.value = {
        sessionKey: accountSessionKey.value,
        section: options?.section,
        status: options?.status,
        force: options?.force ?? true,
      }
      await router.push('/community/profile')
      return
    }
    if (options?.section) {
      mySection.value = options.section
    }
    if (options?.status) {
      myStatus.value = options.status
      myPostsPage.value = 1
    }
    await openAuthorProfile(currentUserId.value, options?.resetStack ?? true, options?.force ?? false)
  }

  function setAuthorSearch(keyword: string): void {
    authorSearch.value = keyword
    if (authorSearchTimer) clearTimeout(authorSearchTimer)
    authorSearchTimer = setTimeout(() => {
      authorSearchTimer = null
      void loadAuthorPosts(1, false)
    }, 260)
  }

  function setAuthorSort(sort: ForumAuthorSort): void {
    if (authorSort.value === sort) return
    authorSort.value = sort
    void loadAuthorPosts(1, false)
  }

  function changeAuthorPostsPage(page: number): void {
    void loadAuthorPosts(page, false)
  }

  async function uploadMyProfileBanner(fileName: string, contentBase64: string): Promise<boolean> {
    if (!isAuthenticated.value || authorBannerMutating.value) return false
    const key = accountSessionKey.value
    authorBannerMutating.value = true
    try {
      await forumActions.uploadBanner(fileName, contentBase64)
      if (key !== accountSessionKey.value) return false
      message.success('个人主页封面已更新')
      return true
    } catch (error) {
      if (key === accountSessionKey.value) {
        message.error(formatErrorMessage(error))
      }
      return false
    } finally {
      if (key === accountSessionKey.value) {
        authorBannerMutating.value = false
      }
    }
  }

  async function deleteMyProfileBanner(): Promise<boolean> {
    if (!isAuthenticated.value || authorBannerMutating.value) return false
    const key = accountSessionKey.value
    authorBannerMutating.value = true
    try {
      await forumActions.deleteBanner()
      if (key !== accountSessionKey.value) return false
      message.success('已恢复默认主页封面')
      return true
    } catch (error) {
      if (key === accountSessionKey.value) {
        message.error(formatErrorMessage(error))
      }
      return false
    } finally {
      if (key === accountSessionKey.value) {
        authorBannerMutating.value = false
      }
    }
  }

  // =============== 我的头衔与成长管理 ===============
  async function loadMyTitles(force = false): Promise<void> {
    if (!isAuthenticated.value) return
    titlesEnabled.value = true
    if (force) void syncForumTitleStylesheet(true)
    try {
      await repo.titles.load(true, force)
    } catch {
      // 查询状态区分旧服务端和临时异常。
    }
  }

  function openTitleDrawer(): void {
    if (!isAuthenticated.value) return
    titleDrawerOpen.value = true
    void loadMyTitles(false)
  }

  async function equipTitle(titleCode: string): Promise<void> {
    if (!isAuthenticated.value || equippingTitleCode.value !== null) return
    const key = accountSessionKey.value
    equippingTitleCode.value = titleCode
    try {
      const center = await forumActions.equipTitle(titleCode)
      if (key !== accountSessionKey.value) return
      message.success(titleCode ? `已佩戴头衔「${center.equippedTitle?.name || ''}」` : '已恢复自动跟随当前最高等级头衔')
    } catch (error) {
      if (key === accountSessionKey.value) {
        message.error(formatErrorMessage(error))
      }
    } finally {
      if (key === accountSessionKey.value) {
        equippingTitleCode.value = null
      }
    }
  }

  // =============== 我的帖子与本地草稿箱 ===============
  async function loadMyOverview(force = false): Promise<void> {
    if (!isAuthenticated.value) return
    overviewEnabled.value = true
    try {
      await repo.overview.load(true, force)
    } catch {
      // 概览缺失不阻塞浏览。
    }
  }

  async function loadMyPosts(page = myPostsPage.value, force = false): Promise<void> {
    if (!isAuthenticated.value) return
    const status = myStatus.value
    const keyword = mySearch.value.trim().slice(0, 120)
    const selection = [status, keyword, page, myPostsPageSize] as const
    const key = accountSessionKey.value
    myPostsKey.value = selection
    myPostsPage.value = page
    try {
      const result = await repo.myPosts.load(selection, force)
      if (key !== accountSessionKey.value || myPostsKey.value !== selection) return
      const lastPage = Math.max(1, Math.ceil(result.total / myPostsPageSize))
      if (page > lastPage) {
        await loadMyPosts(lastPage, force)
        return
      }
      myPostsPage.value = result.page || page
      if (!keyword) myStatusPages.set(status, myPostsPage.value)
    } catch {
      // 查询错误由共享分页状态显示。
    }
  }

  async function loadLocalDrafts(force = false): Promise<void> {
    if (!isAuthenticated.value) return
    draftsEnabled.value = true
    const key = accountSessionKey.value
    try {
      await repo.drafts.load(true, force)
    } catch (error) {
      if (key === accountSessionKey.value && !isCancelledError(error)) message.error(formatErrorMessage(error))
    }
  }

  async function refreshSelfStudio(): Promise<void> {
    if (!isAuthenticated.value || !currentUserId.value) return
    void syncForumTitleStylesheet(true)
    void syncForumLimits(true)
    await Promise.all([
      loadAuthorProfile(currentUserId.value, true),
      loadMyOverview(true),
      loadLocalDrafts(true),
      mySection.value === 'posts' ? loadMyPosts(myPostsPage.value, true) : Promise.resolve(),
    ])
  }

  function selectSelfStudioFilter(status: ForumMyPostFilterStatus, section: ForumMySection): void {
    mySection.value = section
    if (section === 'posts') {
      myStatus.value = status
      const targetPage = mySearch.value.trim() ? 1 : (myStatusPages.get(status) ?? 1)
      void loadMyPosts(targetPage, false)
    } else {
      void loadLocalDrafts(false)
    }
  }

  function setMySection(section: ForumMySection): void {
    mySection.value = section
    if (section === 'posts') {
      const targetPage = mySearch.value.trim() ? myPostsPage.value : (myStatusPages.get(myStatus.value) ?? myPostsPage.value)
      void loadMyPosts(targetPage, false)
    } else {
      void loadLocalDrafts(false)
    }
  }

  function setMyStatus(status: ForumMyPostFilterStatus): void {
    if (myStatus.value === status) return
    myStatus.value = status
    const targetPage = mySearch.value.trim() ? 1 : (myStatusPages.get(status) ?? 1)
    void loadMyPosts(targetPage, false)
  }

  // 更新「我的帖子」搜索关键词：输入防抖检索，清空为空时立即恢复当前状态分桶缓存页。
  function setMySearch(keyword: string): void {
    const prevTrimmed = mySearch.value.trim()
    mySearch.value = keyword
    if (mySearchTimer) {
      clearTimeout(mySearchTimer)
      mySearchTimer = null
    }
    const nextTrimmed = keyword.trim()
    if (nextTrimmed === prevTrimmed) return
    if (nextTrimmed === '') {
      void loadMyPosts(myStatusPages.get(myStatus.value) ?? 1, false)
      return
    }
    mySearchTimer = setTimeout(() => {
      mySearchTimer = null
      void loadMyPosts(1, false)
    }, 260)
  }

  function changeMyPostsPage(page: number): void {
    void loadMyPosts(page, false)
  }

  async function deleteMyPost(postId: number): Promise<boolean> {
    if (!postId || deletingPostId.value) return false
    const key = accountSessionKey.value
    deletingPostId.value = postId
    try {
      await forumActions.deletePost(postId)
      if (accountSessionKey.value !== key) return false
      removeRecentPost(postId)
      navStack.value = navStack.value.filter((item) => !(item.mode === 'detail' && item.postId === postId))
      message.success('帖子已删除')
      if (viewMode.value === 'detail' && currentPostId.value === postId) {
        detailSource.value = null
        await goBack()
      }
      return true
    } catch (error) {
      if (accountSessionKey.value === key) message.error(formatErrorMessage(error))
      return false
    } finally {
      if (accountSessionKey.value === key) deletingPostId.value = 0
    }
  }

  // =============== 本地草稿保存与恢复 ===============
  async function saveCurrentDraft(): Promise<void> {
    if (postDraft.editingPostId > 0 || postDraft.savingDraft || postDraft.submitting || postDraft.croppingCover) return
    if (postDraft.bodyFormat !== 'plain') {
      pruneAndReleaseUnreferencedBindings(postDraft.body, postDraft.bindings, true)
    }
    const hasContent = Boolean(
      postDraft.title.trim()
      || postDraft.body.trim()
      || postDraft.coverJpeg
      || Object.keys(postDraft.bindings.images).length
      || postDraft.bindings.video
      || postDraft.bindings.blueprint
      || postDraft.bindings.mod
      || postDraft.bindings.save,
    )
    if (!hasContent) {
      message.warning('还没有可保存的内容')
      return
    }
    const key = accountSessionKey.value
    postDraft.savingDraft = true
    try {
      const saved = await forumActions.saveDraft({
        id: postDraft.localDraftId || 0,
        categoryId: postDraft.categoryId ?? 0,
        title: postDraft.title.trim(),
        body: postDraft.body,
        coverJpeg: postDraft.coverJpeg || '',
        bindingsJson: serializeLocalBindings(postDraft.bindings),
        resourceSummary: summarizeDraftResources(postDraft.bindings),
      })
      if (accountSessionKey.value !== key) return
      postDraft.localDraftId = saved.id
      message.success('已保存到本地草稿箱')
    } catch (error) {
      if (accountSessionKey.value === key) message.error(formatErrorMessage(error))
    } finally {
      if (accountSessionKey.value === key) postDraft.savingDraft = false
    }
  }

  async function openLocalDraft(draftId: number): Promise<void> {
    if (!draftId || !isAuthenticated.value) return
    if (!categories.value.length) void loadCategories(false)
    const key = accountSessionKey.value
    try {
      const detail = await getForumLocalDraft(draftId)
      if (accountSessionKey.value !== key) return
      pushNavHistory()
      resetPostDraft()
      postDraft.localDraftId = detail.id
      postDraft.categoryId = detail.categoryId > 0
        ? detail.categoryId
        : (enabledCategories.value[0]?.id ?? null)
      postDraft.title = detail.title || ''
      postDraft.body = detail.body || ''
      postDraft.coverJpeg = detail.coverJpeg || ''
      if (detail.bindingsJson) {
        try {
          const parsed = JSON.parse(detail.bindingsJson) as Partial<ForumDraftBindings>
          if (parsed.images && typeof parsed.images === 'object') {
            for (const [slot, file] of Object.entries(parsed.images)) {
              if (file) postDraft.bindings.images[slot] = file
            }
          }
          if (parsed.video) postDraft.bindings.video = parsed.video
          if (parsed.blueprint) postDraft.bindings.blueprint = parsed.blueprint
          if (parsed.mod) postDraft.bindings.mod = parsed.mod
          if (parsed.save) postDraft.bindings.save = parsed.save
        } catch {
          // 历史损坏 JSON 忽略附件绑定，仍保留正文与标题
        }
      }
      pruneAndReleaseUnreferencedBindings(postDraft.body, postDraft.bindings, true)
      if (detail.missingFiles?.length) {
        message.warning(`部分本地文件已移动或删除，已跳过：${detail.missingFiles.join('、')}`)
      }
      viewMode.value = 'compose'
    } catch (error) {
      if (accountSessionKey.value === key) message.error(formatErrorMessage(error))
    }
  }

  async function deleteDraft(draftId: number): Promise<void> {
    if (!draftId) return
    const key = accountSessionKey.value
    try {
      await forumActions.deleteDraft(draftId)
      if (accountSessionKey.value !== key) return
      if (postDraft.localDraftId === draftId) {
        postDraft.localDraftId = 0
      }
      message.success('草稿已删除')
    } catch (error) {
      if (accountSessionKey.value === key) message.error(formatErrorMessage(error))
    }
  }

  // =============== 发帖与编辑入口、返回导航 ===============
  function openCompose(): void {
    pushNavHistory()
    stopReviewPolling()
    if (isAuthenticated.value) void syncForumLimits(false)
    if (postDraft.editingPostId > 0) {
      resetPostDraft()
    }
    if (!categories.value.length && isAuthenticated.value) {
      void loadCategories()
    } else if (postDraft.categoryId === null && enabledCategories.value.length > 0) {
      postDraft.categoryId = enabledCategories.value[0].id
    }
    viewMode.value = 'compose'
  }

  async function openEditPost(postId: number): Promise<void> {
    if (!postId || !isAuthenticated.value) return
    void syncForumLimits(false)
    if (!categories.value.length) void loadCategories(false)
    pushNavHistory()
    stopReviewPolling()
    resetPostDraft()
    postDraft.editingPostId = postId
    postDraft.loadingEditDetail = true
    postDraft.editLoadError = ''
    viewMode.value = 'compose'

    const key = accountSessionKey.value
    const sequence = ++editDetailSequence
    const current = () => key === accountSessionKey.value && sequence === editDetailSequence && postDraft.editingPostId === postId
    try {
      const detail: ForumMyPostDetail = await repo.myDetail.load(postId, true)
      if (!current()) return
      if (detail.status === 'hidden' || !detail.canEdit) {
        message.warning('该帖子当前不可编辑')
        resetPostDraft()
        await goBack(false)
        return
      }
      postDraft.editingPostId = detail.id
      postDraft.editingStatus = normalizePostStatus(detail.status)
      postDraft.editingReviewReason = detail.reviewReason || detail.review?.reason || ''
      postDraft.editingOriginalCategory = detail.category || null
      postDraft.editingOriginalCoverId = detail.coverResourceId ?? 0
      postDraft.coverAction = 'keep'
      postDraft.coverJpeg = ''
      postDraft.categoryId = detail.category?.id ?? enabledCategories.value[0]?.id ?? null
      postDraft.title = detail.title || ''
      postDraft.body = detail.body || ''
      postDraft.editingMentions = detail.mentions ?? []
      postDraft.bodyFormat = detail.bodyFormat === 'plain' ? 'plain' : 'markdown'
      postDraft.requestId = createForumRequestId()
      postDraft.lastSubmittedSignature = ''
      postDraft.lastError = ''

      const remoteMap: Record<string, ForumResource> = {}
      const keepPlain: ForumResource[] = []
      for (const res of detail.resources ?? []) {
        if (detail.coverResourceId && res.id === detail.coverResourceId) continue
        remoteMap[String(res.id)] = res
        if (postDraft.bodyFormat === 'plain') {
          keepPlain.push(res)
        }
      }
      postDraft.bindings.remote = remoteMap
      postDraft.plainKeepResources = keepPlain

      const takenDownMap: Record<string, {resourceId: number; state: 'takenDown' | 'unavailable'}> = {}
      for (const block of detail.bodyBlocks ?? []) {
        if (block.type === 'resource' && block.resourceId && (block.state === 'takenDown' || block.state === 'unavailable')) {
          takenDownMap[String(block.resourceId)] = {resourceId: block.resourceId, state: block.state}
        }
      }
      postDraft.bindings.takenDown = takenDownMap
    } catch (error) {
      if (!current()) return
      postDraft.editLoadError = formatErrorMessage(error)
    } finally {
      if (current()) postDraft.loadingEditDetail = false
    }
  }

  function removePlainKeepResource(resourceId: number): void {
    postDraft.plainKeepResources = postDraft.plainKeepResources.filter((item) => item.id !== resourceId)
  }

  function backToList(force = false): void {
    stopReviewPolling()
    navStack.value = []
    viewMode.value = 'list'
    refreshReturningList(force)
  }

  async function goBack(forceRefresh = false): Promise<void> {
    stopReviewPolling()
    const target = navStack.value.pop()
    if (!target || target.mode === 'list') {
      if (entry === 'profile') {
        await openSelfProfile({resetStack: true, force: forceRefresh})
        return
      }
      viewMode.value = 'list'
      refreshReturningList(forceRefresh)
      return
    }
    if (target.mode === 'author') {
      const switchedBackAuthor = currentAuthorId.value !== target.authorId
      currentAuthorId.value = target.authorId
      viewMode.value = 'author'
      if (target.authorId === currentUserId.value) {
        await Promise.all([
          loadAuthorProfile(target.authorId, forceRefresh),
          loadMyOverview(forceRefresh),
          loadLocalDrafts(forceRefresh),
          mySection.value === 'posts' ? loadMyPosts(myPostsPage.value, forceRefresh) : Promise.resolve(),
        ])
      } else if (forceRefresh || switchedBackAuthor) {
        await Promise.all([
          loadAuthorProfile(target.authorId, forceRefresh),
          loadAuthorPosts(authorPostsPage.value, forceRefresh),
        ])
      }
      return
    }
    if (target.mode === 'detail') {
      if (target.isPrivate) {
        await openPrivatePostDetail(target.postId, false)
      } else {
        await openPostDetail(target.postId, 0, false)
      }
    }
  }

  function resetPostDraft(): void {
    postDraft.editingPostId = 0
    postDraft.editingStatus = ''
    postDraft.editingReviewReason = ''
    postDraft.editingOriginalCategory = null
    postDraft.editingOriginalCoverId = 0
    postDraft.coverAction = 'keep'
    postDraft.bodyFormat = 'markdown'
    postDraft.plainKeepResources = []
    postDraft.localDraftId = 0
    postDraft.title = ''
    postDraft.coverJpeg = ''
    postDraft.croppingCover = false
    postDraft.body = ''
    postDraft.editingMentions = []
    clearBindings(postDraft.bindings)
    postDraft.requestId = createForumRequestId()
    postDraft.lastSubmittedSignature = ''
    postDraft.loadingEditDetail = false
    postDraft.editLoadError = ''
    postDraft.lastError = ''
    postDraft.categoryId = enabledCategories.value[0]?.id ?? null
  }

  function resetReplyDraft(): void {
    replySubmitSequence++
    replyDraft.body = ''
    clearBindings(replyDraft.bindings)
    replyDraft.requestId = createForumRequestId()
    replyDraft.lastSubmittedSignature = ''
    replyDraft.submitting = false
    replyDraft.lastError = ''
  }

  function resetInlineReplyDraft(): void {
    inlineReplySubmitSequence++
    inlineReplyDraft.rootReplyId = 0
    inlineReplyDraft.replyToReplyId = 0
    inlineReplyDraft.body = ''
    clearBindings(inlineReplyDraft.bindings)
    inlineReplyDraft.requestId = createForumRequestId()
    inlineReplyDraft.lastSubmittedSignature = ''
    inlineReplyDraft.submitting = false
    inlineReplyDraft.lastError = ''
  }

  function closeInlineReply(): void {
    if (inlineReplyDraft.submitting) return
    resetInlineReplyDraft()
  }

  // 说明：点击主楼或子回复的「回复」按钮后，将隐式回复目标锚定到对应主楼下方的紧凑回复框。
  function openInlineReply(target: ForumReply): {rootReplyId: number; replyToReplyId: number; userId: number; label: string} | null {
    if (!target?.id || detailRemoved.value || detailPrivateMeta.value) return null
    const rootReplyId = target.rootReplyId && target.rootReplyId > 0 ? target.rootReplyId : target.id
    if (inlineReplyDraft.rootReplyId !== rootReplyId) {
      resetInlineReplyDraft()
      inlineReplyDraft.rootReplyId = rootReplyId
    }
    inlineReplyDraft.replyToReplyId = target.id
    inlineReplyDraft.lastError = ''
    return {
      rootReplyId,
      replyToReplyId: target.id,
      userId: target.authorId,
      label: target.authorName,
    }
  }

  // =============== 提交前资源标签与配额校验 ===============
  function validateDraftBindings(body: string, bindings: ForumDraftBindings, allowPostOnlyResources: boolean): string | null {
    // 兜底清理任何已不在正文中的本地附件，确保不会因滞留绑定阻断提交。
    pruneAndReleaseUnreferencedBindings(body, bindings, allowPostOnlyResources)
    const referenced = new Set(extractReferencedResourceSlots(body))
    const boundLocalSlots = new Set<string>()

    for (const slot of Object.keys(bindings.images)) {
      if (bindings.images[slot]) boundLocalSlots.add(slot)
    }
    if (allowPostOnlyResources) {
      if (bindings.video) boundLocalSlots.add('video')
      if (bindings.blueprint) boundLocalSlots.add('blueprint')
      if (bindings.mod) boundLocalSlots.add('mod')
      if (bindings.save) boundLocalSlots.add('save')
    }

    for (const slot of referenced) {
      if (isTakenDownSlot(slot, bindings)) {
        return '正文中包含已被下架的资源，请先移除后再提交。'
      }
    }

    let remoteImages = 0
    let remoteVideos = 0
    let remoteBlueprints = 0
    let remoteMods = 0
    let remoteSaves = 0

    for (const slot of referenced) {
      if (boundLocalSlots.has(slot)) continue
      if (allowPostOnlyResources && isNumericResourceSlot(slot) && bindings.remote?.[slot]) {
        const type = bindings.remote[slot].type
        if (type === 'image') remoteImages++
        else if (type === 'video') remoteVideos++
        else if (type === 'blueprint') remoteBlueprints++
        else if (type === 'mod') remoteMods++
        else if (type === 'save') remoteSaves++
        continue
      }
      return `正文中存在未关联附件的标记（${slot}），请重新选择对应附件或删除该占位。`
    }

    if (allowPostOnlyResources) {
      const maxPostImages = forumLimits.value.post.maxImages
      const totalImages = Object.keys(bindings.images).length + remoteImages
      if (totalImages > maxPostImages) return `帖子最多支持 ${maxPostImages} 张图片，请移除多余图片后再提交。`
      if ((bindings.video ? 1 : 0) + remoteVideos > 1) return '每篇帖子最多附带 1 个视频。'
      if ((bindings.blueprint ? 1 : 0) + remoteBlueprints > 1) return '每篇帖子最多附带 1 份蓝图。'
      if ((bindings.mod ? 1 : 0) + remoteMods > 1) return '每篇帖子最多附带 1 个模组。'
      if ((bindings.save ? 1 : 0) + remoteSaves > 1) return '每篇帖子最多附带 1 份存档。'
    } else {
      const maxReplyImages = forumLimits.value.reply.maxImages
      if (Object.keys(bindings.images).length > maxReplyImages) {
        return `回复最多支持 ${maxReplyImages} 张图片，请移除多余图片后再提交。`
      }
    }

    return null
  }

  function buildModPayload() {
    if (postDraft.bindings.mod?.mode !== 'thunderstore') return undefined
    if (postDraft.bindings.mod.url) {
      return {
        url: postDraft.bindings.mod.url,
        version: postDraft.bindings.mod.version || undefined,
      }
    }
    if (postDraft.bindings.mod.version) {
      return {
        namespace: postDraft.bindings.mod.namespace,
        packageName: postDraft.bindings.mod.packageName,
        version: postDraft.bindings.mod.version,
      }
    }
    return {
      url: buildThunderstorePackageUrl(
        postDraft.bindings.mod.namespace || '',
        postDraft.bindings.mod.packageName || '',
      ),
    }
  }

  // =============== 发帖与编辑重提提交 ===============
  async function submitPost(): Promise<void> {
    if (postDraft.submitting || postDraft.croppingCover || postDraft.loadingEditDetail) return
    if (!postDraft.categoryId) {
      message.warning('请选择帖子分类')
      return
    }
    const postLimits = forumLimits.value.post
    const title = postDraft.title.trim()
    if (!title) {
      message.warning('请输入帖子标题')
      return
    }
    if (Array.from(title).length > postLimits.titleMaxChars) {
      message.warning(`帖子标题不能超过 ${postLimits.titleMaxChars} 个字符`)
      return
    }
    if (!postDraft.body.trim()) {
      message.warning('请输入帖子正文')
      return
    }
    if (Array.from(postDraft.body).length > postLimits.bodyMaxChars) {
      message.warning(`帖子正文不能超过 ${postLimits.bodyMaxChars.toLocaleString('en-US')} 个字符`)
      return
    }
    if (postDraft.bodyFormat !== 'plain') {
      pruneAndReleaseUnreferencedBindings(postDraft.body, postDraft.bindings, true)
      const bindingError = validateDraftBindings(postDraft.body, postDraft.bindings, true)
      if (bindingError) {
        message.warning(bindingError)
        return
      }
      if (extractMentionedUserIds(postDraft.body).length > postLimits.maxMentions) {
        message.warning(`帖子正文最多提及 ${postLimits.maxMentions} 位不同用户`)
        return
      }
      if (countForumEmojis(postDraft.body) > postLimits.maxEmojis) {
        message.warning(`帖子正文最多使用 ${postLimits.maxEmojis} 个表情`)
        return
      }
      if (countForumStyles(postDraft.body) > postLimits.maxStyles) {
        message.warning(`正文文字样式标记超过上限（最多 ${postLimits.maxStyles} 处），请精简后重试`)
        return
      }
    }

    const editingId = postDraft.editingPostId
    const wasRejected = postDraft.editingStatus === 'rejected'
    const effectiveCoverAction: ForumCoverAction = postDraft.coverJpeg
      ? 'replace'
      : postDraft.coverAction === 'remove'
        ? 'remove'
        : 'keep'
    const plainKeepIds = postDraft.bodyFormat === 'plain'
      ? postDraft.plainKeepResources.map((item) => item.id)
      : []

    const signature = buildPostDraftSignature({
      editingPostId: editingId,
      coverAction: effectiveCoverAction,
      coverJpeg: postDraft.coverJpeg,
      categoryId: postDraft.categoryId,
      title,
      body: postDraft.body,
      bodyFormat: postDraft.bodyFormat,
      plainKeepIds,
      bindings: postDraft.bindings,
    })
    if (postDraft.lastSubmittedSignature && postDraft.lastSubmittedSignature !== signature) {
      postDraft.requestId = createForumRequestId()
    }
    postDraft.lastSubmittedSignature = signature
    const sessionKey = accountSessionKey.value
    postDraft.submitting = true
    postDraft.lastError = ''

    try {
      const media: Array<{slot: string; path: string}> = []
      for (const [slot, file] of Object.entries(postDraft.bindings.images)) {
        if (file?.path) media.push({slot, path: file.path})
      }
      if (postDraft.bindings.video?.path) {
        media.push({slot: 'video', path: postDraft.bindings.video.path})
      }

      const categoryId = postDraft.categoryId
      const blueprint = postDraft.bindings.blueprint?.mode === 'inline'
        ? {name: postDraft.bindings.blueprint.name, blueprintCode: postDraft.bindings.blueprint.blueprintCode || ''}
        : undefined
      const blueprintFilePath = postDraft.bindings.blueprint?.mode === 'file'
        ? postDraft.bindings.blueprint.file?.path
        : undefined
      const mod = buildModPayload()
      const modFilePath = postDraft.bindings.mod?.mode === 'file'
        ? postDraft.bindings.mod.file?.path
        : undefined
      const saveFilePath = postDraft.bindings.save?.path

      if (editingId > 0) {
        const result = await forumActions.updatePost({
          postId: editingId,
          requestId: postDraft.requestId,
          categoryId,
          title,
          body: postDraft.body,
          bodyFormat: postDraft.bodyFormat,
          coverAction: effectiveCoverAction,
          coverJpeg: effectiveCoverAction === 'replace' ? postDraft.coverJpeg : undefined,
          blueprint,
          blueprintFilePath,
          mod,
          modFilePath,
          saveFilePath,
          keepResourceIds: plainKeepIds.length ? plainKeepIds : undefined,
          media,
        })
        if (accountSessionKey.value !== sessionKey) return
        if (result.status === 'published') {
          message.success('修改已保存并生效')
          resetPostDraft()
          await openPostDetail(result.id || editingId, 0, false)
        } else {
          message.success(wasRejected ? '已重新提交审核，通过后将自动恢复公开' : '修改已提交审核，审核期间帖子暂不对其他用户显示')
          resetPostDraft()
          await openSelfProfile({section: 'posts', status: 'pending', resetStack: true, force: true})
        }
        return
      }

      const linkedDraftId = postDraft.localDraftId
      const result = await forumActions.publishPost({
        requestId: postDraft.requestId,
        coverJpeg: postDraft.coverJpeg || undefined,
        categoryId,
        title,
        body: postDraft.body,
        bodyFormat: 'markdown',
        blueprint,
        blueprintFilePath,
        mod,
        modFilePath,
        saveFilePath,
        media,
      })

      if (accountSessionKey.value !== sessionKey) return
      message.success('帖子已提交')
      if (linkedDraftId > 0) {
        void forumActions.deleteDraft(linkedDraftId).catch(() => {
          if (accountSessionKey.value === sessionKey) message.warning('帖子已提交，本地草稿未能自动清理')
        })
      }
      if (entry === 'profile') {
        void loadMyOverview(true)
        resetPostDraft()
        if (result.id > 0) {
          await openPublishedPostWithReview(result.id, title)
        } else {
          await openSelfProfile({resetStack: true, force: true})
        }
        return
      }
      resetPostDraft()
      selectedCategoryId.value = 0
      postsOnlyFeatured.value = false
      if (result.id > 0) {
        await openPublishedPostWithReview(result.id, title)
      } else {
        await loadPosts(1, true)
        if (accountSessionKey.value !== sessionKey) return
        openList(false)
      }
    } catch (error) {
      if (accountSessionKey.value !== sessionKey) return
      const text = formatErrorMessage(error)
      postDraft.lastError = text
      if (error instanceof ForumError && error.reason === 'conflict') {
        postDraft.requestId = createForumRequestId()
      }
      if (error instanceof ForumError && error.reason === 'categoryDisabled') {
        void loadCategories(true)
      }
      message.error(text)
    } finally {
      if (accountSessionKey.value === sessionKey) postDraft.submitting = false
    }
  }

  // 说明：判定提交返回的新回复是否处于待审核/人工复核态，避免前端将其当成已公开回复插入或跳转。
  function isPendingReviewReply(reply: ForumReply): boolean {
    if (!reply.id || reply.id <= 0) return true
    const status = reply.review?.status
    return Boolean(status && status !== 'approved')
  }

  // =============== 回复提交与失败重试 ===============
  async function submitReply(): Promise<void> {
    const postId = currentPostId.value
    if (!postId || replyDraft.submitting || detailPrivateMeta.value || detailRemoved.value) return
    const replyLimits = forumLimits.value.reply
    if (!replyDraft.body.trim()) {
      message.warning('请输入回复内容')
      return
    }
    if (Array.from(replyDraft.body).length > replyLimits.bodyMaxChars) {
      message.warning(`回复正文不能超过 ${replyLimits.bodyMaxChars.toLocaleString('en-US')} 个字符`)
      return
    }
    pruneAndReleaseUnreferencedBindings(replyDraft.body, replyDraft.bindings, false)
    const bindingError = validateDraftBindings(replyDraft.body, replyDraft.bindings, false)
    if (bindingError) {
      message.warning(bindingError)
      return
    }
    if (extractMentionedUserIds(replyDraft.body).length > replyLimits.maxMentions) {
      message.warning(`回复正文最多提及 ${replyLimits.maxMentions} 位不同用户`)
      return
    }
    if (countForumEmojis(replyDraft.body) > replyLimits.maxEmojis) {
      message.warning(`回复正文最多使用 ${replyLimits.maxEmojis} 个表情`)
      return
    }

    const signature = buildReplyDraftSignature(postId, replyDraft.body, replyDraft.bindings, 0)
    if (replyDraft.lastSubmittedSignature && replyDraft.lastSubmittedSignature !== signature) {
      replyDraft.requestId = createForumRequestId()
    }
    replyDraft.lastSubmittedSignature = signature
    const seq = ++replySubmitSequence
    replyDraft.submitting = true
    replyDraft.lastError = ''
    const key = accountSessionKey.value

    try {
      const images = Object.entries(replyDraft.bindings.images)
        .filter(([, file]) => Boolean(file?.path))
        .map(([slot, file]) => ({slot, path: file.path}))

      const created = await forumActions.publishReply({
        postId,
        requestId: replyDraft.requestId,
        body: replyDraft.body,
        bodyFormat: 'markdown',
        replyToReplyId: 0,
        images,
      })

      if (key !== accountSessionKey.value) return
      if (isPendingReviewReply(created)) {
        message.info('回复已提交审核，审核通过后将公开发布')
      } else {
        message.success('回复已发送')
      }
      if (seq === replySubmitSequence) resetReplyDraft()
    } catch (error) {
      if (key !== accountSessionKey.value) return
      const text = formatErrorMessage(error)
      if (seq === replySubmitSequence) {
        replyDraft.lastError = text
        if (error instanceof ForumError && error.reason === 'conflict') {
          replyDraft.requestId = createForumRequestId()
        }
      }
      message.error(text)
    } finally {
      if (key === accountSessionKey.value && seq === replySubmitSequence) replyDraft.submitting = false
    }
  }

  // =============== 楼层内隐式回复提交 ===============
  async function submitInlineReply(): Promise<void> {
    const postId = currentPostId.value
    const anchorRootId = inlineReplyDraft.rootReplyId
    if (!postId || !anchorRootId || inlineReplyDraft.submitting || detailPrivateMeta.value || detailRemoved.value) return
    const replyLimits = forumLimits.value.reply
    if (!inlineReplyDraft.body.trim()) {
      message.warning('请输入回复内容')
      return
    }
    if (Array.from(inlineReplyDraft.body).length > replyLimits.bodyMaxChars) {
      message.warning(`回复正文不能超过 ${replyLimits.bodyMaxChars.toLocaleString('en-US')} 个字符`)
      return
    }
    pruneAndReleaseUnreferencedBindings(inlineReplyDraft.body, inlineReplyDraft.bindings, false)
    const bindingError = validateDraftBindings(inlineReplyDraft.body, inlineReplyDraft.bindings, false)
    if (bindingError) {
      message.warning(bindingError)
      return
    }
    if (extractMentionedUserIds(inlineReplyDraft.body).length > replyLimits.maxMentions) {
      message.warning(`回复正文最多提及 ${replyLimits.maxMentions} 位不同用户`)
      return
    }
    if (countForumEmojis(inlineReplyDraft.body) > replyLimits.maxEmojis) {
      message.warning(`回复正文最多使用 ${replyLimits.maxEmojis} 个表情`)
      return
    }

    const replyToReplyId = inlineReplyDraft.replyToReplyId > 0 ? inlineReplyDraft.replyToReplyId : 0
    const signature = buildReplyDraftSignature(postId, inlineReplyDraft.body, inlineReplyDraft.bindings, replyToReplyId)
    if (inlineReplyDraft.lastSubmittedSignature && inlineReplyDraft.lastSubmittedSignature !== signature) {
      inlineReplyDraft.requestId = createForumRequestId()
    }
    inlineReplyDraft.lastSubmittedSignature = signature
    const seq = ++inlineReplySubmitSequence
    inlineReplyDraft.submitting = true
    inlineReplyDraft.lastError = ''
    const key = accountSessionKey.value

    try {
      const images = Object.entries(inlineReplyDraft.bindings.images)
        .filter(([, file]) => Boolean(file?.path))
        .map(([slot, file]) => ({slot, path: file.path}))

      const created = await forumActions.publishReply({
        postId,
        requestId: inlineReplyDraft.requestId,
        body: inlineReplyDraft.body,
        bodyFormat: 'markdown',
        replyToReplyId,
        images,
      })

      if (key !== accountSessionKey.value) return
      const pendingReview = isPendingReviewReply(created)
      if (pendingReview) {
        message.info('回复已提交审核，审核通过后将公开发布')
      } else if (replyToReplyId === 0) {
        message.success('已作为主楼回复发表')
      } else {
        message.success('回复已发送')
      }

      if (seq === inlineReplySubmitSequence) resetInlineReplyDraft()

      // 仅当新子回复已直接公开且归属某主楼时，自动刷新该主楼子回复末页使其立即可见；待审回复不插入公开列表。
      const targetRootId = created.rootReplyId && created.rootReplyId > 0 ? created.rootReplyId : 0
      if (!pendingReview && targetRootId > 0 && currentPostId.value === postId) {
        const existingThread = childThreads[targetRootId]
        const rootRow = replies.value.find((item) => item.id === targetRootId)
        const nextTotal = Math.max(existingThread?.total ?? 0, rootRow?.subReplyCount ?? 0) + 1
        if (existingThread?.expanded || nextTotal > 3) {
          const targetChildPage = Math.max(1, Math.ceil(nextTotal / REPLY_CHILDREN_PAGE_SIZE))
          await loadReplyChildren(targetRootId, targetChildPage, true, postId)
        }
      }
    } catch (error) {
      if (key !== accountSessionKey.value) return
      const text = formatErrorMessage(error)
      if (seq === inlineReplySubmitSequence) {
        inlineReplyDraft.lastError = text
        if (error instanceof ForumError && error.reason === 'conflict') {
          inlineReplyDraft.requestId = createForumRequestId()
        }
      }
      message.error(text)
    } finally {
      if (key === accountSessionKey.value && seq === inlineReplySubmitSequence) inlineReplyDraft.submitting = false
    }
  }

  // =============== 评论作者撤回本人评论 ===============
  async function deleteReply(reply: ForumReply): Promise<boolean> {
    const postId = currentPostId.value
    if (
      !postId
      || !isAuthenticated.value
      || detailPrivateMeta.value
      || detailRemoved.value
      || deletingReplyId.value
      || reply.authorId !== currentUserId.value
    ) {
      return false
    }
    const key = accountSessionKey.value
    deletingReplyId.value = reply.id
    try {
      const result = await forumActions.deleteReply(postId, reply.id)
      if (key !== accountSessionKey.value) return false

      const resolvedRootId = result.rootReplyId > 0 ? result.rootReplyId : (reply.rootReplyId || 0)
      if (
        focusedReplyId.value === reply.id
        || (resolvedRootId === 0 && childThreads[reply.id]?.list.some((item) => item.id === focusedReplyId.value))
      ) {
        focusedReplyId.value = 0
      }
      if (
        inlineReplyDraft.rootReplyId === reply.id
        || inlineReplyDraft.replyToReplyId === reply.id
      ) {
        closeInlineReply()
      }

      if (resolvedRootId === 0) {
        if (childThreads[reply.id]) {
          delete childThreads[reply.id]
          childThreadsRevision.value += 1
        }
        message.success('评论已撤回')
        if (currentPostId.value === postId && viewMode.value === 'detail') {
          await Promise.all([
            loadPostDetail(postId, true),
            loadReplies(postId, repliesPage.value, 0, true),
          ])
        }
        return true
      }

      message.success('评论已撤回')
      if (currentPostId.value === postId && viewMode.value === 'detail') {
        const reloadTasks: Array<Promise<unknown>> = [
          loadPostDetail(postId, true),
          loadReplies(postId, repliesPage.value, 0, true),
        ]
        if (childThreads[resolvedRootId]?.expanded) {
          reloadTasks.push(loadReplyChildren(resolvedRootId, childThreads[resolvedRootId].page, true, postId))
        }
        await Promise.all(reloadTasks)
      }
      return true
    } catch (error) {
      if (key !== accountSessionKey.value) return false
      if (error instanceof ForumError && error.reason === 'notFound') {
        message.warning('该评论已不存在或已被撤回')
        if (currentPostId.value === postId && viewMode.value === 'detail') {
          await Promise.all([
            loadPostDetail(postId, true),
            loadReplies(postId, repliesPage.value, 0, true),
            refreshExpandedReplyChildren(postId, true),
          ])
        }
        return false
      }
      message.error(formatErrorMessage(error))
      return false
    } finally {
      if (key === accountSessionKey.value && deletingReplyId.value === reply.id) {
        deletingReplyId.value = 0
      }
    }
  }

  // =============== 举报处理 ===============
  function openReport(target: ForumReportTarget): void {
    if (detailRemoved.value) return
    reportTarget.value = target
    reportModalOpen.value = true
  }

  async function submitReport(reason: string): Promise<void> {
    if (!reportTarget.value || reportSubmitting.value) return
    const key = accountSessionKey.value
    const target = reportTarget.value
    reportSubmitting.value = true
    try {
      await forumActions.report(target.targetType, target.targetId, reason)
      if (key !== accountSessionKey.value) return
      message.success('举报已提交，感谢你的反馈')
      reportModalOpen.value = false
      reportTarget.value = null
    } catch (error) {
      if (key !== accountSessionKey.value) return
      message.error(formatErrorMessage(error))
    } finally {
      if (key === accountSessionKey.value) reportSubmitting.value = false
    }
  }

  // =============== 游戏资源复用（蓝图/存档/模组） ===============
  async function handleResourceError(error: unknown, sessionKey = accountSessionKey.value): Promise<void> {
    if (sessionKey !== accountSessionKey.value) return
    if (error instanceof ForumError && error.reason === 'notFound') {
      message.warning('该资源已下架或不可用，已为你刷新最新状态。')
      if (currentPostId.value > 0 && !detailRemoved.value) {
        await refreshCurrentDetail()
      }
      return
    }
    if (error instanceof ForumError && error.reason === 'importConflict') {
      message.warning(error.message)
      return
    }
    message.error(formatErrorMessage(error))
  }

  async function handleCopyBlueprint(resource: ForumResource): Promise<void> {
    const actionKey = `${resource.id}:copy-blueprint`
    if (busyResourceAction.value) return
    const key = accountSessionKey.value
    busyResourceAction.value = actionKey
    try {
      const result = await fetchForumBlueprintCode(resource.id)
      if (key !== accountSessionKey.value) return
      await navigator.clipboard.writeText(result.blueprintCode)
      if (key !== accountSessionKey.value) return
      message.success(`已复制蓝图「${result.name}」的编码`)
    } catch (error) {
      if (key !== accountSessionKey.value) return
      await handleResourceError(error, key)
    } finally {
      if (key === accountSessionKey.value && busyResourceAction.value === actionKey) busyResourceAction.value = ''
    }
  }

  async function handleImportBlueprint(resource: ForumResource): Promise<void> {
    const actionKey = `${resource.id}:import-blueprint`
    if (busyResourceAction.value) return
    const key = accountSessionKey.value
    busyResourceAction.value = actionKey
    try {
      const result = await importForumBlueprint(resource.id)
      if (key !== accountSessionKey.value) return
      message.success(result.message || `蓝图「${result.name}」已导入资源库`)
    } catch (error) {
      if (key !== accountSessionKey.value) return
      await handleResourceError(error, key)
    } finally {
      if (key === accountSessionKey.value && busyResourceAction.value === actionKey) busyResourceAction.value = ''
    }
  }

  async function handleImportSave(resource: ForumResource): Promise<void> {
    const actionKey = `${resource.id}:import-save`
    if (busyResourceAction.value) return
    const key = accountSessionKey.value
    busyResourceAction.value = actionKey
    try {
      const result = await importForumSave(resource.id)
      if (key !== accountSessionKey.value) return
      message.success(result.message || `存档「${result.name}」已导入`)
    } catch (error) {
      if (key !== accountSessionKey.value) return
      await handleResourceError(error, key)
    } finally {
      if (key === accountSessionKey.value && busyResourceAction.value === actionKey) busyResourceAction.value = ''
    }
  }

  async function handleImportMod(resource: ForumResource): Promise<void> {
    const actionKey = `${resource.id}:import-mod`
    if (busyResourceAction.value) return
    const key = accountSessionKey.value
    busyResourceAction.value = actionKey
    try {
      const result = await importForumMod(resource.id)
      if (key !== accountSessionKey.value) return
      message.success(result.message || `模组「${result.name}」已导入本地库`)
    } catch (error) {
      if (key !== accountSessionKey.value) return
      await handleResourceError(error, key)
    } finally {
      if (key === accountSessionKey.value && busyResourceAction.value === actionKey) busyResourceAction.value = ''
    }
  }

  async function handleOpenThunderstore(resource: ForumResource): Promise<void> {
    const actionKey = `${resource.id}:open-thunderstore`
    if (busyResourceAction.value) return
    const key = accountSessionKey.value
    busyResourceAction.value = actionKey
    try {
      const latest = await verifyForumResource(resource.id)
      if (key !== accountSessionKey.value) return
      if (!latest.namespace || !latest.packageName) {
        message.warning('该模组资源缺少 Thunderstore 包坐标信息')
        return
      }
      setPendingForumModTarget({
        namespace: latest.namespace,
        packageName: latest.packageName,
        version: latest.version || undefined,
        url: latest.url || undefined,
      })
      await router.push('/dysonSphere/mod')
    } catch (error) {
      if (key !== accountSessionKey.value) return
      await handleResourceError(error, key)
    } finally {
      if (key === accountSessionKey.value && busyResourceAction.value === actionKey) busyResourceAction.value = ''
    }
  }

  // =============== 可见视图的静默刷新 ===============
  const replyEditing = computed(() => (
    replyDraft.submitting
    || Boolean(replyDraft.body)
    || Object.keys(replyDraft.bindings.images).length > 0
    || inlineReplyDraft.rootReplyId > 0
    || inlineReplyDraft.submitting
  ))

  function canRefresh(): boolean {
    return active.value && isAuthenticated.value && viewMode.value !== 'compose'
      && document.visibilityState === 'visible'
  }

  function canRefreshReading(): boolean {
    return canRefresh() && detailActive() && !detailReviewWaiting.value && !replyEditing.value
  }

  // 说明：帖子详情评论区静默轮询与缓存回读条件：允许用户在回复框输入草稿时仍接收新过审回复，
  //       仅避开正在提交/撤回、隐藏窗口、私读与已下架状态，确保无感静默更新不打断输入。
  function canPollReplies(): boolean {
    return canRefresh()
      && detailActive()
      && currentPostId.value > 0
      && detailSource.value !== null
      && !detailPrivateMeta.value
      && !detailReviewWaiting.value
      && repliesEnabled.value
      && !locatingReply.value
      && !replyDraft.submitting
      && !inlineReplyDraft.submitting
      && deletingReplyId.value === 0
  }

  async function syncList(snapshotOnly = false, accept = false): Promise<boolean> {
    const selection = postsKey.value
    if (!selection) return false
    const current = () => canRefresh() && viewMode.value === 'list' && postsKey.value === selection
    try {
      const result = await repo.posts.sync(selection, {
        snapshotOnly,
        apply() {
          if (!current()) return false
          if (!accept && postsQuery.data.value && (pendingPostsUpdate.value || listScrollTop() > 80)) {
            pendingPostsUpdate.value = true
            return false
          }
          if (!accept && postsQuery.data.value) listMotion.start()
          return true
        },
      })
      if (accept && result && current()) pendingPostsUpdate.value = false
      return Boolean(result && current())
    } catch {
      // 静默重验失败时继续显示当前页，等待下一次自然触发。
      return false
    }
  }

  async function applyPendingPosts(): Promise<boolean> {
    // 事件快照已被淘汰时允许用户发起新的自然读取，仍遵循 Go 的缓存策略。
    return await syncList(true, true) || await syncList(false, true)
  }

  function refreshReturningList(force: boolean): void {
    if (force || !postsQuery.data.value || !postsKey.value) {
      void loadPosts(postsPage.value, force)
    } else {
      pendingPostsUpdate.value = false
      void syncList(false, true)
    }
  }

  function preserveUnavailableDetail(postId: number, isPrivate: boolean, fromEvent = false): void {
    const matching = viewMode.value === 'detail' && currentPostId.value === postId
      && detailSource.value === (isPrivate ? 'private' : 'public')
    const visible = isPrivate ? privateDetail.data.value : publicDetail.data.value
    const tab = recentPosts.value.find((entry) => entry.id === postId)
    if (matching && visible?.id === postId) {
      if (isPrivate && privateDetail.data.value) retainedDetail.retainPrivate(privateDetail.data.value)
      else retainedDetail.retain(visible)
    }
    if (tab?.isPrivate === isPrivate) removeRecentPost(postId)
    navStack.value = navStack.value.filter((item) =>
      item.mode !== 'detail' || item.postId !== postId || Boolean(item.isPrivate) !== isPrivate)
    if (fromEvent || (matching && visible?.id === postId)) forgetForumDetail(postId, isPrivate)
  }

  function leaveRemovedDetail(): void {
    if (entry === 'profile') {
      void openSelfProfile({section: 'posts', resetStack: true})
    } else {
      backToList()
    }
  }

  async function syncDetail(snapshotOnly = false, allowWhileEditing = false, force = false): Promise<void> {
    const postId = currentPostId.value
    const source = detailSource.value
    if (!source || !postId) return
    const scope = accountSessionKey.value
    const current = () => (allowWhileEditing ? canPollReplies() : canRefreshReading())
      && currentPostId.value === postId && detailSource.value === source
    try {
      const resource = source === 'private' ? repo.myDetail : repo.detail
      await resource.sync(postId, {snapshotOnly, force, apply: current})
    } catch (error) {
      if (scope === accountSessionKey.value && current() && error instanceof ForumError && error.reason === 'notFound') {
        preserveUnavailableDetail(postId, source === 'private')
      }
    }
  }

  // =============== 帖子评论区静默回读与 30 秒轮询 ===============
  // 说明：每 30 秒在后台静默同步当前页主楼回复、已展开子回复及帖子回复总数；
  //       借助 replaceEqualDeep 仅在数据确实变化时写入并触发列表过渡，无变化时零重绘、不闪加载态。
  async function syncReplies(snapshotOnly = false, force = false): Promise<void> {
    const key = repliesKey.value
    if (!key || !canPollReplies()) return
    const current = () => canPollReplies() && serializeRepliesKey(repliesKey.value) === serializeRepliesKey(key)
    try {
      await repo.replies.sync(key, {
        snapshotOnly,
        force,
        apply: current,
      })
    } catch {
      // 静默轮询或后台重验失败时保留当前评论流，等待下一拍自然恢复。
    }
  }

  async function syncExpandedReplyChildren(snapshotOnly = false, force = false): Promise<void> {
    const postId = currentPostId.value
    if (!postId || !canPollReplies()) return
    const scope = accountSessionKey.value
    const expandedRoots = Object.keys(childThreads)
      .map((raw) => Number(raw))
      .filter((id) => id > 0 && childThreads[id]?.expanded && !childThreads[id]?.loading)
    if (!expandedRoots.length) return

    await Promise.all(expandedRoots.map(async (rootId) => {
      const before = childThreads[rootId]
      if (!before || !before.expanded || before.loading) return
      const page = before.page
      const pageSize = before.pageSize || REPLY_CHILDREN_PAGE_SIZE
      const seq = before.seq
      try {
        const result = await repo.replyChildren.sync([postId, rootId, page, pageSize], {
          snapshotOnly,
          force,
          apply: () => scope === accountSessionKey.value && canPollReplies() && currentPostId.value === postId,
        })
        if (!result) return
        const latest = childThreads[rootId]
        if (
          scope !== accountSessionKey.value
          || !canPollReplies()
          || currentPostId.value !== postId
          || !latest?.expanded
          || latest.loading
          || latest.seq !== seq
          || latest.page !== page
        ) {
          return
        }
        const resolvedPageSize = result.pageSize || pageSize
        if (result.total <= 0) {
          childRepliesMotion.start()
          delete childThreads[rootId]
          childThreadsRevision.value += 1
          return
        }
        const lastPage = Math.max(1, Math.ceil(result.total / Math.max(1, resolvedPageSize)))
        if (page > lastPage) {
          void loadReplyChildren(rootId, lastPage, false, postId)
          return
        }
        const nextList = replaceEqualDeep(latest.list, result.list ?? [])
        const nextPage = result.page || page
        if (nextList === latest.list && result.total === latest.total && nextPage === latest.page && resolvedPageSize === latest.pageSize) {
          return
        }
        childRepliesMotion.start()
        childThreads[rootId] = {
          ...latest,
          page: nextPage,
          pageSize: resolvedPageSize,
          total: result.total,
          list: nextList,
          error: '',
        }
        childThreadsRevision.value += 1
      } catch (error) {
        if (error instanceof ForumError && error.reason === 'notFound') {
          const latest = childThreads[rootId]
          if (scope === accountSessionKey.value && currentPostId.value === postId && latest?.seq === seq) {
            childRepliesMotion.start()
            delete childThreads[rootId]
            childThreadsRevision.value += 1
          }
        }
      }
    }))
  }

  let replyPollTimer: ReturnType<typeof setInterval> | null = null
  let replyPollInFlight = false

  function clearReplyPollTimer(): void {
    if (replyPollTimer !== null) {
      clearInterval(replyPollTimer)
      replyPollTimer = null
    }
  }

  async function pollDetailRepliesSilently(): Promise<void> {
    if (replyPollInFlight || !canPollReplies()) return
    replyPollInFlight = true
    try {
      await Promise.all([
        syncReplies(false, true),
        syncDetail(false, true, true),
        syncExpandedReplyChildren(false, true),
      ])
    } finally {
      replyPollInFlight = false
    }
  }

  const shouldPollDetailReplies = computed(() => (
    active.value
    && isAuthenticated.value
    && viewMode.value === 'detail'
    && currentPostId.value > 0
    && detailSource.value !== null
    && !detailPrivateMeta.value
    && !detailRemoved.value
    && !detailReviewWaiting.value
    && repliesEnabled.value
  ))

  function restartReplyPollTimer(): void {
    clearReplyPollTimer()
    if (!shouldPollDetailReplies.value) return
    replyPollTimer = setInterval(() => {
      void pollDetailRepliesSilently()
    }, REPLY_SILENT_POLL_INTERVAL_MS)
  }

  watch([shouldPollDetailReplies, currentPostId, repliesPage], () => {
    restartReplyPollTimer()
  }, {immediate: true})

  function syncAuthorPosts(snapshotOnly = false): void {
    const key = authorPostsKey.value
    if (!key) return
    void repo.posts.sync(key, {
      snapshotOnly,
      apply() {
        if (!canRefresh() || viewMode.value !== 'author' || isOwnAuthorProfile.value || key !== authorPostsKey.value) return false
        if (authorPostsQuery.data.value) authorPostsMotion.start()
        return true
      },
    }).catch(() => undefined)
  }

  function syncMyPosts(snapshotOnly = false): void {
    const key = myPostsKey.value
    if (!key) return
    void repo.myPosts.sync(key, {
      snapshotOnly,
      apply() {
        if (!canRefresh() || viewMode.value !== 'author' || !isOwnAuthorProfile.value
          || mySection.value !== 'posts' || key !== myPostsKey.value) return false
        if (myPostsQuery.data.value) myPostsMotion.start()
        return true
      },
    }).catch(() => undefined)
  }

  // 在重新激活详情视图时恢复因失活中断的回复定位或未启用的回复加载，避免 repliesEnabled 停在 false。
  function resumePendingRepliesIfNeeded(): boolean {
    if (!isAuthenticated.value || viewMode.value !== 'detail' || !currentPostId.value) return false
    if (detailRemoved.value || detailReviewWaiting.value || detailPrivateMeta.value) return false
    const canLoadRepliesForSource = detailSource.value === 'public'
      || (detailSource.value === 'private' && privateDetail.data.value?.status === 'published')
    if (!canLoadRepliesForSource) return false

    if (pendingReplyLocate && pendingReplyLocate.postId === currentPostId.value) {
      const pending = pendingReplyLocate
      pendingReplyLocate = null
      void loadReplies(pending.postId, pending.page, pending.replyId)
      return true
    }
    if (!repliesEnabled.value && !locatingReply.value && !replyLookupError.value) {
      void loadReplies(currentPostId.value, repliesPage.value)
      return true
    }
    return false
  }

  function refreshVisible(skipReplies = false): void {
    if (!canRefresh()) return
    void repo.titleStyles.sync(true).catch(() => undefined)
    if (viewMode.value === 'list') {
      if (!postsKey.value) {
        void refreshList(false)
        return
      }
      void repo.categories.sync(true).catch(() => undefined)
      if (overviewEnabled.value) void repo.overview.sync(true).catch(() => undefined)
      void syncList()
    } else if (viewMode.value === 'author') {
      if (currentAuthorId.value) void repo.authors.sync(currentAuthorId.value).catch(() => undefined)
      if (!isOwnAuthorProfile.value) syncAuthorPosts()
      if (isOwnAuthorProfile.value) {
        void repo.overview.sync(true).catch(() => undefined)
        if (mySection.value === 'posts') syncMyPosts()
      }
    } else if (canPollReplies()) {
      const authorId = postDetail.value?.authorId
      void syncDetail(false, true)
      if (!skipReplies && repliesKey.value) {
        void syncReplies(false)
        void syncExpandedReplyChildren(false)
        restartReplyPollTimer()
      }
      if (authorId) void repo.authors.sync(authorId).catch(() => undefined)
    } else if (canRefreshReading()) {
      const authorId = postDetail.value?.authorId
      void syncDetail()
      if (authorId) void repo.authors.sync(authorId).catch(() => undefined)
    }
    if (titlesEnabled.value || isOwnAuthorProfile.value || postDetail.value?.authorId === currentUserId.value) {
      void repo.titles.sync(true).catch(() => undefined)
    }
  }

  function consumeCacheUpdate({api, target, removed}: CommunityCacheUpdate): void {
    const detail = api === 'forum.postDetail' || api === 'forum.myPostDetail'
    if (removed) {
      if (detail) preserveUnavailableDetail(Number(target), api === 'forum.myPostDetail', true)
      return
    }
    if (!canRefresh()) return
    if (api === 'forum.posts') {
      if (viewMode.value === 'list' && postsKey.value && matchesForumPage(target, postsKey.value)) void syncList(true)
      if (viewMode.value === 'author' && !isOwnAuthorProfile.value && authorPostsKey.value && matchesForumPage(target, authorPostsKey.value)) {
        syncAuthorPosts(true)
      }
    } else if (viewMode.value === 'list' && api === 'forum.categories') {
      void repo.categories.sync(true, {snapshotOnly: true}).then((categories) => {
        if (viewMode.value === 'list' && categories && selectedCategoryId.value > 0
          && !categories.some((category) => category.id === selectedCategoryId.value)) selectCategory(0)
      }).catch(() => undefined)
    } else if (api === 'forum.myTitles') {
      void repo.titles.sync(true, {snapshotOnly: true}).catch(() => undefined)
    } else if (api === 'forum.myOverview' && (viewMode.value === 'list' || (viewMode.value === 'author' && isOwnAuthorProfile.value))) {
      void repo.overview.sync(true, {snapshotOnly: true}).catch(() => undefined)
    } else if (viewMode.value === 'author' && mySection.value === 'posts' && isOwnAuthorProfile.value
      && api === 'forum.myPosts' && myPostsKey.value && matchesForumPage(target, myPostsKey.value)) {
      syncMyPosts(true)
    } else if (api === 'forum.authorProfile' &&
      ((viewMode.value === 'author' && target === String(currentAuthorId.value))
        || (canRefreshReading() && target === String(postDetail.value?.authorId)))) {
      void repo.authors.sync(Number(target), {snapshotOnly: true}).catch(() => undefined)
    } else if (canPollReplies()) {
      if (detail && target === String(currentPostId.value) &&
        detailSource.value === (api === 'forum.myPostDetail' ? 'private' : 'public')) void syncDetail(true, true)
      if (api === 'forum.replies' && repliesKey.value && matchesForumPage(target, repliesKey.value)) {
        void syncReplies(true)
      }
      if (api === 'forum.replyChildren' && target.split('?', 1)[0] === String(currentPostId.value)) {
        void syncExpandedReplyChildren(true)
      }
    } else if (canRefreshReading()) {
      if (detail && target === String(currentPostId.value) &&
        detailSource.value === (api === 'forum.myPostDetail' ? 'private' : 'public')) void syncDetail(true)
    }
  }

  onScopeDispose(onCommunityCacheUpdate(consumeCacheUpdate))
  useForegroundRefresh(canRefresh, refreshVisible)
  watch(replyEditing, (editing) => { if (!editing && canRefreshReading()) refreshVisible() })

  // =============== 会话与外部导航协同 ===============
  // 分享短码在当前页面和会话就绪后反查，新意图或切号使旧响应失效。
  let resolvingShare: {code: string; key: string} | undefined
  function consumeShareTarget(): boolean {
    const code = pendingShareCode.value
    const key = accountSessionKey.value
    if (entry !== 'forum' || !active.value || !isAuthenticated.value || !serverAddressReady.value || !code) return false
    if (resolvingShare?.code === code && resolvingShare.key === key) return true
    const request = {code, key}
    resolvingShare = request
    void openResolvedShare(request)
    return true
  }

  async function openResolvedShare(request: {code: string; key: string}): Promise<void> {
    const isCurrent = () => resolvingShare === request && active.value
      && pendingShareCode.value === request.code && accountSessionKey.value === request.key
    try {
      const {postId} = await resolveForumPostShare(request.code)
      if (!isCurrent()) return
      pendingShareCode.value = undefined
      await openPostDetail(postId)
    } catch (error) {
      if (!isCurrent()) return
      if (error instanceof ForumError) {
        if (['unauthorized', 'passwordRequired', 'stale'].includes(error.reason)) return
        if (error.reason === 'notFound') {
          pendingShareCode.value = undefined
          message.warning('分享链接已失效或帖子已下架')
          return
        }
      }
      pendingShareCode.value = undefined
      message.error(formatErrorMessage(error))
    } finally {
      if (resolvingShare === request) resolvingShare = undefined
    }
  }

  function consumeReviewTarget(): boolean {
    if (entry !== 'forum') return false
    const target = forumReviewTarget.value
    if (!active.value || !target) return false
    forumReviewTarget.value = null
    if (target.sessionKey === accountSessionKey.value) {
      void openPostDetail(target.postId, target.replyId)
      return true
    }
    return false
  }

  function consumeSelfStudioTarget(): boolean {
    if (entry !== 'profile') return false
    const target = forumSelfStudioTarget.value
    if (!active.value || !target) return false
    forumSelfStudioTarget.value = null
    if (target.sessionKey === accountSessionKey.value) {
      void openSelfProfile({
        section: target.section,
        status: target.status,
        resetStack: true,
        force: target.force ?? true,
      })
      return true
    }
    return false
  }

  watch(forumReviewTarget, consumeReviewTarget, {flush: 'post'})
  watch(forumSelfStudioTarget, consumeSelfStudioTarget, {flush: 'post'})
  watch([pendingShareCode, active, accountSessionKey, serverAddressReady], consumeShareTarget, {flush: 'post'})

  onMounted(() => {
    active.value = true
  })

  onActivated(() => {
    active.value = true
    if (entry === 'forum') {
      if (consumeShareTarget()) return
      if (consumeReviewTarget()) return
      if (viewMode.value === 'detail' && detailReviewWaiting.value && detailReviewWaiting.value.postId === currentPostId.value && detailReviewWaiting.value.phase === 'polling') {
        void retryPostReviewCheck()
        return
      }
      const resumedReplies = resumePendingRepliesIfNeeded()
      refreshVisible(resumedReplies)
      return
    }

    if (consumeSelfStudioTarget()) return
    if (viewMode.value === 'detail' && detailReviewWaiting.value?.phase === 'polling') {
      void retryPostReviewCheck()
    } else if (viewMode.value === 'author' && !currentAuthorId.value && currentUserId.value > 0) {
      void openSelfProfile({resetStack: true, force: false})
    } else {
      const resumedReplies = resumePendingRepliesIfNeeded()
      refreshVisible(resumedReplies)
    }
  })
  onDeactivated(() => {
    active.value = false
    clearReviewPollTimer()
    clearReplyPollTimer()
  })

  watch(accountSessionKey, (nextKey, prevKey) => {
    if (nextKey === prevKey) return
    stopReviewPolling(true)
    clearReplyPollTimer()
    clearDebounceTimers()
    categoryPages.clear()
    myStatusPages.clear()
    detailSequence++
    repliesSequence++
    editDetailSequence++
    pendingReplyLocate = null
    navStack.value = []
    postsKey.value = undefined
    authorPostsKey.value = undefined
    myPostsKey.value = undefined
    overviewEnabled.value = false
    draftsEnabled.value = false
    titlesEnabled.value = false
    detailSource.value = null
    repliesEnabled.value = false
    locatingReply.value = false
    replyLookupError.value = ''
    focusedReplyId.value = 0
    selectedCategoryId.value = 0
    postsSearch.value = ''
    postsOnlyFeatured.value = false
    postsPage.value = 1
    currentPostId.value = 0
    currentAuthorId.value = 0
    authorPostsPage.value = 1
    authorSearch.value = ''
    authorSort.value = 'latest'
    authorBannerMutating.value = false
    mySection.value = 'posts'
    myStatus.value = 'all'
    mySearch.value = ''
    myPostsPage.value = 1
    deletingPostId.value = 0
    deletingReplyId.value = 0
    titleDrawerOpen.value = false
    equippingTitleCode.value = null

    busyResourceAction.value = ''
    reportModalOpen.value = false
    reportTarget.value = null
    reportSubmitting.value = false
    viewMode.value = entry === 'profile' ? 'author' : 'list'
    postDraft.submitting = false
    postDraft.savingDraft = false
    replyDraft.submitting = false
    inlineReplyDraft.submitting = false
    clearChildThreads()
    resetPostDraft()
    resetReplyDraft()
    resetInlineReplyDraft()
    if (nextKey) {
      if (entry === 'profile') {
        const hasPendingTarget = forumSelfStudioTarget.value?.sessionKey === nextKey
        if (!hasPendingTarget && currentUserId.value > 0) {
          void openSelfProfile({resetStack: true, force: false})
        }
      } else {
        void refreshList(false)
      }
    }
  }, {immediate: true})

  if (entry === 'profile') {
    watch(currentUserId, (userId) => {
      if (userId > 0 && isAuthenticated.value && viewMode.value === 'author' && currentAuthorId.value === 0) {
        void openSelfProfile({resetStack: true, force: false})
      }
    })
  }

  onBeforeUnmount(() => {
    stopReviewPolling(true)
    clearReplyPollTimer()
    clearDebounceTimers()
    clearBindings(postDraft.bindings)
    clearBindings(replyDraft.bindings)
    clearBindings(inlineReplyDraft.bindings)
  })

  return {
    viewMode,
    backButtonLabel,
    showAuthorBack,
    isAuthenticated,
    currentUserId,
    isOwnPostDetail,
    isOwnAuthorProfile,
    hasRejectedPosts,
    categories,
    enabledCategories,
    categoriesLoading,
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
    animatePosts: listMotion.animate,
    animateAuthorPosts: authorPostsMotion.animate,
    animateMyPosts: myPostsMotion.animate,
    animateReplies: repliesMotion.animate,
    animateChildReplies: childRepliesMotion.animate,
    applyPendingPosts,
    currentPostId,
    recentPosts,
    postDetail,
    detailPrivateMeta,
    detailReviewWaiting,
    detailLoading,
    detailError,
    detailRemoved,
    leaveRemovedDetail,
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
    currentAuthorId,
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
    refreshList,
    selectCategory,
    setPostsOnlyFeatured,
    togglePostsOnlyFeatured,
    setPostsSearch,
    submitPostsSearch,
    changePostsPage,
    openList,
    openPostDetail,
    openPrivatePostDetail,
    retryPostReviewCheck,
    switchRecentPost,
    closeRecentPost,
    closeOtherRecentTabs,
    refreshCurrentDetail,
    loadReplies,
    changeRepliesPage,
    loadReplyChildren,
    collapseReplyChildren,
    changeReplyChildrenPage,
    openAuthorProfile,
    openSelfProfile,
    loadAuthorProfile,
    loadAuthorPosts,
    setAuthorSearch,
    setAuthorSort,
    changeAuthorPostsPage,
    uploadMyProfileBanner,
    deleteMyProfileBanner,
    loadMyTitles,
    openTitleDrawer,
    equipTitle,
    refreshSelfStudio,
    selectSelfStudioFilter,
    loadMyOverview,
    loadMyPosts,
    loadLocalDrafts,
    setMySection,
    setMyStatus,
    setMySearch,
    changeMyPostsPage,
    deleteMyPost,
    saveCurrentDraft,
    openLocalDraft,
    deleteDraft,
    openCompose,
    openEditPost,
    removePlainKeepResource,
    backToList,
    goBack,
    resetPostDraft,
    resetReplyDraft,
    resetInlineReplyDraft,
    openInlineReply,
    closeInlineReply,
    submitPost,
    submitReply,
    submitInlineReply,
    deleteReply,
    openReport,
    submitReport,
    handleCopyBlueprint,
    handleImportBlueprint,
    handleImportSave,
    handleImportMod,
    handleOpenThunderstore,
  }
}
