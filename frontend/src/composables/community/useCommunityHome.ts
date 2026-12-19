import {isCancelledError, useQueries} from '@tanstack/vue-query'
import {useMessage} from 'naive-ui'
import {computed, onActivated, onBeforeUnmount, onDeactivated, onMounted, onScopeDispose, ref, shallowRef, watch} from 'vue'
import {useRouter} from 'vue-router'
import {BrowserOpenURL} from '../../../wailsjs/runtime/runtime'
import {accountSessionKey, verifiedAccountSession} from '../../pages/services/account'
import {serverAddressReady, serverEffectiveAddress} from '../../pages/services/server'
import {ActivityError, activityErrorMessage} from '../../services/activity'
import {activityRepository} from '../../services/activity-repository'
import {activityTarget} from '../../router'
import {CommunityError} from '../../services/community'
import {
  ForumError,
  forumReviewTarget,
} from '../../services/forum'
import type {CommunityBannerItem} from '../../types/community'
import {isValidActivitySlug} from '../../types/activity'
import {forumRepository, matchesForumPage, useForumAttribution} from '../../services/forum-repository'
import {queryClient} from '../../services/query'
import {communityRepository} from '../../services/community-repository'
import {onCommunityCacheUpdate} from '../../services/community-cache-updates'
import {useForegroundRefresh} from './useForegroundRefresh'
import {isSafeExternalHttpsUrl} from '../../utils/community'
import {formatErrorMessage} from '../../utils/format'
import {useForumTitleStylesheet} from '../forum/useForumTitleStylesheet'
import {useAnnouncements} from '../useAnnouncements'

// =============== 社区首页组合状态 ===============
// 说明：编排社区首页两层视图（顶部 3D 景深轮播 + 下方「大家正在聊」双行横滑讨论墙）的数据加载、排期刷新与点击跳转。
// 边界：轮播与帖子各自独立请求和容错；所有快照仅在当前已验证账号作用域内生效，切号或登出立即清空状态与定时器。

const discussionPageSize = 12
// 首页「大家正在聊」定位为热门讨论精选横滑预览，最多加载 5 页（60 篇），超出后引导进入论坛查看全量分页列表。
const discussionMaxPages = 5

export function useCommunityHome() {
  const router = useRouter()
  const message = useMessage()
  const announcements = useAnnouncements()
  useForumTitleStylesheet()

  const isAuthenticated = computed(() => Boolean(verifiedAccountSession.value && accountSessionKey.value))
  const active = ref(false)

  // =============== 轮播状态与排期边界 ===============
  const bannerRepo = communityRepository.banners
  const bannerQuery = bannerRepo.use(() => true, () => false)
  const bannersLoading = bannerQuery.isFetching
  const bannersUnsupported = computed(() => bannerQuery.error.value instanceof CommunityError
    && bannerQuery.error.value.reason === 'unsupported')
  const bannersLoaded = computed(() => bannerQuery.data.value !== undefined || bannersUnsupported.value)
  const bannersError = computed(() => bannerQuery.error.value && !bannersUnsupported.value
    ? formatErrorMessage(bannerQuery.error.value) : '')
  const activeBannerIndex = ref(0)
  const busyBannerId = ref(0)
  const visibleBanners = shallowRef<CommunityBannerItem[]>([])
  let scheduleTimer: ReturnType<typeof setTimeout> | undefined
  let expiryTickTimer: ReturnType<typeof setInterval> | undefined

  function toMonotonic(raw?: string): number {
    const anchor = communityRepository.getBannerClockAnchor()
    const time = raw ? Date.parse(raw) : NaN
    return anchor && Number.isFinite(time)
      ? anchor.serverTimeMono + time - anchor.serverTimeMs
      : Number.POSITIVE_INFINITY
  }

  function resolveNextChangeAt(): number {
    const snapshot = bannerQuery.data.value
    const anchor = communityRepository.getBannerClockAnchor()
    const next = toMonotonic(snapshot?.nextChangeAt)
    return snapshot && anchor && next > anchor.serverTimeMono ? next : Number.POSITIVE_INFINITY
  }

  // 仅在轮播条目引用或到期状态真实变化时更新数组引用，避免静默心跳与定时检查反复重建列表触发裂图重试。
  function syncVisibleBanners(now = performance.now()): void {
    const items = bannerQuery.data.value?.items ?? []
    const next = items.filter((banner) => toMonotonic(banner.endsAt) > now)
    const prev = visibleBanners.value
    if (prev.length === next.length && prev.every((item, idx) => item === next[idx])) {
      return
    }
    visibleBanners.value = next
  }

  watch(visibleBanners, (list) => {
    if (!list.length) {
      activeBannerIndex.value = 0
    } else if (activeBannerIndex.value >= list.length) {
      activeBannerIndex.value = 0
    }
  })

  // =============== 大家正在聊状态 ===============
  const postsPage = ref(1)
  const visiblePageHint = ref(1)
  const loadingMorePosts = ref(false)
  const stalePagesAfterRefresh = new Set<number>()
  const discussionKey = (page: number) => [0, 0, '', false, 'hot', page, discussionPageSize] as const
  const discussionQueries = useQueries({queries: computed(() => Array.from({length: postsPage.value}, (_, index) =>
    forumRepository.posts.options(discussionKey(index + 1), false),
  ))}, queryClient)
  const posts = useForumAttribution(() => {
    const seen = new Set<number>()
    return discussionQueries.value.flatMap(({data}) => (data?.list ?? []).filter((post) => {
      if (seen.has(post.id)) return false
      seen.add(post.id)
      return true
    }))
  })
  const loadedMaxPage = computed(() => {
    let maxLoaded = 0
    for (let i = 0; i < discussionQueries.value.length; i++) {
      if (discussionQueries.value[i]?.data) maxLoaded = i + 1
      else break
    }
    return maxLoaded
  })
  const postsTotal = computed(() => discussionQueries.value[0]?.data?.total ?? 0)
  const postsLoading = computed(() => Boolean(discussionQueries.value[0]?.isFetching))
  const postsLoadingMore = computed(() => loadingMorePosts.value)
  const postsError = computed(() => {
    const error = discussionQueries.value[0]?.error
    return error ? formatErrorMessage(error) : ''
  })
  const hasMoreOnServer = computed(() => {
    const loaded = loadedMaxPage.value
    if (loaded === 0) return false
    const last = discussionQueries.value[loaded - 1]?.data
    return !!last && (last.list?.length ?? 0) >= discussionPageSize
      && loaded * discussionPageSize < postsTotal.value
  })
  const postsHasMore = computed(() => loadedMaxPage.value < discussionMaxPages && hasMoreOnServer.value)
  const postsCapped = computed(() => loadedMaxPage.value >= discussionMaxPages && hasMoreOnServer.value)

  let postsSequence = 0
  let lastLoadMoreErrorAt = 0
  const loadMoreErrorCooldownMs = 3000

  // =============== 排期定时器管理 ===============
  function clearBannerTimers(): void {
    clearTimeout(scheduleTimer)
    scheduleTimer = undefined
    clearInterval(expiryTickTimer)
    expiryTickTimer = undefined
  }

  function armBannerTimers(): void {
    clearBannerTimers()
    if (!active.value || !isAuthenticated.value || bannersUnsupported.value) return

    // 有到期时间窗时定期核对过期边界，仅当条目真正跨过到期时刻才更新可见列表。
    const hasExpiringBanner = bannerQuery.data.value?.items.some((item) => Boolean(item.endsAt))
    if (hasExpiringBanner) {
      expiryTickTimer = setInterval(() => {
        syncVisibleBanners()
      }, 15_000)
    }

    const changeAt = resolveNextChangeAt()
    if (Number.isFinite(changeAt)) {
      const delay = Math.max(500, Math.round(changeAt - performance.now()) + 250)
      scheduleTimer = setTimeout(() => {
        if (canRefresh()) refreshBannerSchedule()
      }, Math.min(delay, 2_147_483_647))
    }
  }

  watch(bannerQuery.data, () => {
    syncVisibleBanners()
    armBannerTimers()
  }, {immediate: true})

  function refreshBannerSchedule(): void {
    clearTimeout(scheduleTimer)
    scheduleTimer = undefined
    syncVisibleBanners()
    const sessionKey = accountSessionKey.value
    void bannerRepo.sync(true, {force: true})
      .catch(() => undefined)
      .finally(() => {
        if (sessionKey !== accountSessionKey.value) return
        syncVisibleBanners()
        armBannerTimers()
      })
  }

  async function loadBanners(force = false): Promise<void> {
    if (!isAuthenticated.value) return
    try {
      await bannerRepo.load(true, force)
      syncVisibleBanners()
      armBannerTimers()
    } catch (error) {
      if (force && bannerQuery.data.value && !isCancelledError(error)) {
        message.error(formatErrorMessage(error))
      }
    }
  }

  async function loadPosts(reset = true, force = false): Promise<void> {
    if (!isAuthenticated.value || (!force && (postsLoading.value || postsLoadingMore.value))) return
    const loadedPage = Math.max(1, loadedMaxPage.value)
    if (!reset && (loadedPage >= discussionMaxPages || !postsHasMore.value || (performance.now() - lastLoadMoreErrorAt < loadMoreErrorCooldownMs && lastLoadMoreErrorAt > 0))) return
    const targetPage = reset ? 1 : loadedPage + 1
    const sessionKey = accountSessionKey.value
    const sequence = ++postsSequence
    const isCurrent = () => sessionKey === accountSessionKey.value && sequence === postsSequence
    const shouldForce = force || (!reset && stalePagesAfterRefresh.has(targetPage))
    loadingMorePosts.value = !reset

    try {
      await forumRepository.posts.load(discussionKey(targetPage), shouldForce)
      if (!isCurrent()) return
      if (reset && force) {
        stalePagesAfterRefresh.clear()
        for (let page = 2; page <= discussionMaxPages; page++) stalePagesAfterRefresh.add(page)
        visiblePageHint.value = 1
      } else {
        stalePagesAfterRefresh.delete(targetPage)
      }
      postsPage.value = targetPage
      lastLoadMoreErrorAt = 0
    } catch (error) {
      if (!isCurrent()) return
      postsPage.value = Math.max(1, loadedMaxPage.value)
      if (isCancelledError(error)) return
      if (!reset) {
        lastLoadMoreErrorAt = performance.now()
      }
      if (!reset || (force && posts.value.length)) message.error(formatErrorMessage(error))
    } finally {
      if (isCurrent()) {
        loadingMorePosts.value = false
      }
    }
  }

  // =============== 用户交互：追加分页、刷新与点击分发 ===============
  function setVisiblePage(page: number): void {
    if (!Number.isFinite(page)) return
    visiblePageHint.value = Math.max(1, Math.min(discussionMaxPages, Math.floor(page)))
  }

  function loadMorePosts(): void {
    void loadPosts(false, false)
  }

  async function refreshAll(): Promise<void> {
    await Promise.all([
      loadBanners(true),
      loadPosts(true, true),
    ])
  }

  async function openPost(postId: number): Promise<void> {
    if (!postId || !isAuthenticated.value) return
    forumReviewTarget.value = {
      sessionKey: accountSessionKey.value,
      postId,
      replyId: 0,
    }
    await router.push('/community/forum')
  }

  async function openForum(): Promise<void> {
    await router.push('/community/forum')
  }

  // 对帖子、公告与活动做实时可用性核验，目标下架或失效时提示并刷新轮播。
  async function handleBannerSelect(banner: CommunityBannerItem): Promise<void> {
    if (!isAuthenticated.value || busyBannerId.value) return
    const {action} = banner
    if (action.type === 'none') return

    if (action.type === 'url') {
      if (!isSafeExternalHttpsUrl(action.url)) {
        message.warning('该轮播链接无效，已阻止打开')
        return
      }
      BrowserOpenURL(action.url!)
      return
    }

    if (action.type === 'post') {
      const postId = action.postId ?? 0
      if (!postId) return
      const sessionKey = accountSessionKey.value
      busyBannerId.value = banner.id
      try {
        await forumRepository.detail.load(postId, true)
        if (sessionKey !== accountSessionKey.value) return
        forumReviewTarget.value = {
          sessionKey,
          postId,
          replyId: 0,
        }
        await router.push('/community/forum')
      } catch (error) {
        if (sessionKey !== accountSessionKey.value) return
        if (error instanceof ForumError && error.reason === 'notFound') {
          message.warning('该轮播关联的帖子不存在或已下架')
          void loadBanners(true)
        } else {
          message.error(formatErrorMessage(error))
        }
      } finally {
        if (busyBannerId.value === banner.id) busyBannerId.value = 0
      }
      return
    }

    if (action.type === 'activity') {
      const slug = action.activitySlug
      if (!isValidActivitySlug(slug)) {
        message.warning(activityErrorMessage('invalid'))
        return
      }
      const sessionKey = accountSessionKey.value
      busyBannerId.value = banner.id
      try {
        const target = activityTarget(slug)
        await activityRepository.load(target.params.slug)
        if (active.value && sessionKey === accountSessionKey.value) {
          await router.push(target)
        }
      } catch (error) {
        if (!active.value || sessionKey !== accountSessionKey.value) return
        if (error instanceof ActivityError && error.reason === 'notFound') {
          message.warning(activityErrorMessage('notFound'))
          void loadBanners(true)
        } else {
          message.error(formatErrorMessage(error))
        }
      } finally {
        if (sessionKey === accountSessionKey.value && busyBannerId.value === banner.id) busyBannerId.value = 0
      }
      return
    }

    if (action.type === 'announcement') {
      const announcementId = action.announcementId?.trim() ?? ''
      if (!announcementId) return
      const sessionKey = accountSessionKey.value
      busyBannerId.value = banner.id
      try {
        const result = await announcements.openDirectDetail(announcementId)
        if (sessionKey !== accountSessionKey.value) return
        if (!result.ok && result.reason !== 'stale') {
          if (result.reason === 'announcementUnavailable') {
            message.warning(result.message || '公告不存在或已失效')
            void loadBanners(true)
          } else if (result.message) {
            message.error(result.message)
          }
        }
      } finally {
        if (busyBannerId.value === banner.id) busyBannerId.value = 0
      }
    }
  }

  // =============== 前台恢复、缓存页激活与账号切换 ===============
  function canRefresh(): boolean {
    return active.value && isAuthenticated.value && document.visibilityState === 'visible'
  }

  function refreshVisible(): void {
    if (!canRefresh()) return
    const now = performance.now()
    syncVisibleBanners(now)
    if (!bannersUnsupported.value) {
      if (!bannersLoaded.value) {
        if (!bannersLoading.value) void loadBanners()
      } else if (now >= resolveNextChangeAt()) {
        if (!bannersLoading.value) refreshBannerSchedule()
      } else {
        armBannerTimers()
        void bannerRepo.sync(true).catch(() => undefined)
      }
    }
    if (!discussionQueries.value[0]?.data) {
      if (!postsLoading.value) void loadPosts()
    } else {
      // 切回前台或重新激活时仅校准首页第 1 页与当前停留页（最多 2 页），避免翻越多页后产生并发刷新风暴。
      const pagesToSync = new Set<number>([1])
      const currentVisible = Math.min(postsPage.value, Math.max(1, visiblePageHint.value))
      pagesToSync.add(currentVisible)
      for (const page of pagesToSync) {
        if (discussionQueries.value[page - 1]?.data) {
          void forumRepository.posts.sync(discussionKey(page)).catch(() => undefined)
        }
      }
    }
    void forumRepository.titleStyles.sync(true).catch(() => undefined)
  }

  const stopUpdates = onCommunityCacheUpdate(({api, target, removed}) => {
    if (!canRefresh() || removed) return
    if (api === 'community.banners') {
      void bannerRepo.sync(true, {snapshotOnly: true}).catch(() => undefined)
    } else if (api === 'forum.posts') {
      for (let page = 1; page <= postsPage.value; page++) {
        const key = discussionKey(page)
        if (matchesForumPage(target, key)) void forumRepository.posts.sync(key, {snapshotOnly: true}).catch(() => undefined)
      }
    }
  })
  onScopeDispose(stopUpdates)
  useForegroundRefresh(canRefresh, refreshVisible)

  function activatePage(): void {
    if (active.value) return
    active.value = true
    refreshVisible()
  }

  function deactivatePage(): void {
    active.value = false
    clearBannerTimers()
  }

  watch(accountSessionKey, () => {
    clearBannerTimers()
    postsSequence++
    activeBannerIndex.value = 0
    busyBannerId.value = 0
    visibleBanners.value = []
    postsPage.value = 1
    visiblePageHint.value = 1
    stalePagesAfterRefresh.clear()
    loadingMorePosts.value = false
    lastLoadMoreErrorAt = 0
    refreshVisible()
  })

  onMounted(activatePage)
  onActivated(activatePage)
  onDeactivated(deactivatePage)
  onBeforeUnmount(deactivatePage)

  return {
    active,
    isAuthenticated,
    serverAddress: serverEffectiveAddress,
    serverAddressReady,
    visibleBanners,
    bannersLoading,
    bannersLoaded,
    bannersError,
    bannersUnsupported,
    activeBannerIndex,
    busyBannerId,
    discussionPageSize,
    posts,
    postsTotal,
    postsHasMore,
    postsCapped,
    postsLoading,
    postsLoadingMore,
    postsError,
    loadBanners,
    loadPosts,
    loadMorePosts,
    setVisiblePage,
    refreshAll,
    openPost,
    openForum,
    handleBannerSelect,
  }
}
