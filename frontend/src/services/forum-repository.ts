import {useMutation, useQueries} from '@tanstack/vue-query'
import {computed, shallowRef, watch} from 'vue'
import {accountSessionKey, accountUser} from '../pages/services/account'
import type {ForumModerationTargetType} from '../types/cocreator'
import type {ForumAuthorProfile, ForumPage, ForumPostDetail, ForumMyPostDetail, ForumPostShareResult, ForumPostSummary, ForumTitleBadge} from '../types/forum'
import * as api from './forum'
import {queryClient, scopedQueries} from './query'

// 查询键包含已验证会话，公共帖子与作者私读详情各有独立条目。
const resource = scopedQueries('forum', accountSessionKey, true)

export type PostsKey = readonly [categoryId: number, authorId: number, keyword: string, featured: boolean,
  sort: '' | NonNullable<api.FetchForumPostsInput['sort']>, page: number, size: number]
export type MyPostsKey = readonly [status: NonNullable<api.FetchForumMyPostsInput['status']>,
  keyword: string, page: number, size: number]
export type RepliesKey = readonly [postId: number, page: number, size: number]
export type ReplyChildrenKey = readonly [postId: number, replyId: number, page: number, size: number]

/** 论坛实体和分页视图的共享查询，查询键保留完整筛选与分页语义。 */
export const forumRepository = {
  categories: resource('categories', (_: true, force, snapshotOnly) => api.fetchForumCategories(force, snapshotOnly)),
  limits: resource('limits', (_: true, force, snapshotOnly) => api.fetchForumLimits(force, snapshotOnly)),
  authors: resource('author', api.fetchForumAuthorProfile),
  posts: resource('posts', ([categoryId, authorId, keyword, onlyFeatured, sort, page, pageSize]: PostsKey, force, snapshotOnly) =>
    api.fetchForumPosts({categoryId, authorId, keyword, onlyFeatured, sort: sort || undefined, page, pageSize, force, snapshotOnly})),
  detail: resource('detail', api.fetchForumPostDetail),
  replies: resource('replies', ([postId, page, size]: RepliesKey, force, snapshotOnly) => api.fetchForumReplies(postId, page, size, force, snapshotOnly)),
  replyChildren: resource('reply-children', ([postId, replyId, page, size]: ReplyChildrenKey, force, snapshotOnly) =>
    api.fetchForumReplyChildren(postId, replyId, page, size, force, snapshotOnly)),
  myPosts: resource('my-posts', ([status, keyword, page, pageSize]: MyPostsKey, force, snapshotOnly) =>
    api.fetchForumMyPosts({status, keyword, page, pageSize, force, snapshotOnly})),
  myDetail: resource('my-detail', api.fetchForumMyPostDetail),
  overview: resource('overview', (_: true, force, snapshotOnly) => api.fetchForumMyOverview(force, snapshotOnly)),
  titles: resource('titles', (_: true, force, snapshotOnly) => api.fetchForumMyTitles(force, snapshotOnly)),
  titleStyles: resource('title-styles', (_: true, force, snapshotOnly) => api.fetchForumTitleStylesheet(force, snapshotOnly)),
  drafts: resource('drafts', (_: true) => api.listForumLocalDrafts()),
}

/** 提取事件中的实际分页筛选，按 Go 的默认值归一化当前查询键。 */
export function matchesForumPage(
  target: string, key: PostsKey | MyPostsKey | RepliesKey,
): boolean {
  const [id, query] = target.split('?', 2)
  const current = new URLSearchParams(query)
  const expected = new URLSearchParams()
  if (key.length === 7) {
    const [category, author, keyword, featured, sort, page, size] = key
    if (category) expected.set('categoryId', String(category))
    if (author) expected.set('authorId', String(author))
    if (keyword) expected.set('keyword', keyword)
    if (featured) expected.set('onlyFeatured', 'true')
    if (sort && sort !== 'latest') expected.set('sort', sort)
    expected.set('page', String(page))
    expected.set('pageSize', String(size))
  } else if (key.length === 4) {
    const [status, keyword, page, size] = key
    if (status !== 'all') expected.set('status', status)
    if (keyword) expected.set('keyword', keyword)
    expected.set('page', String(page))
    expected.set('pageSize', String(size))
  } else {
    const [post, page, size] = key
    if (id !== String(post)) return false
    expected.set('page', String(page))
    expected.set('pageSize', String(size))
  }
  current.sort()
  expected.sort()
  return current.toString() === expected.toString()
}

/** 已打开的阅读视图可以保留下架前的正文，后续访问使用共享查询的正常结果。 */
export function useRetainedForumDetail() {
  const retained = shallowRef<ForumPostDetail | null>(null)
  const retainedPrivate = shallowRef<ForumMyPostDetail | null>(null)
  const release = () => {
    retained.value = null
    retainedPrivate.value = null
  }
  watch(accountSessionKey, release, {flush: 'sync'})
  return {
    data: computed(() => retainedPrivate.value ?? retained.value),
    privateData: computed(() => retainedPrivate.value),
    retainPrivate(detail: ForumMyPostDetail) { retainedPrivate.value = detail },
    retain(detail: ForumPostDetail) { retained.value = detail },
    release,
  }
}

/** 从共享查询移除已确认不可见的详情，避免后来打开该详情时复用旧数据。 */
export function forgetForumDetail(postId: number, privateDetail: boolean): void {
  queryClient.removeQueries((privateDetail ? forumRepository.myDetail : forumRepository.detail).filter(postId))
}

interface Attribution {
  authorId: number
  authorName: string
  authorAvatar?: string
  authorTitle?: ForumTitleBadge | null
}

function authorIdentity(authorId: number, profile?: ForumAuthorProfile, ownTitle?: ForumTitleBadge | null) {
  const user = accountUser.value?.ID === authorId ? accountUser.value : null
  return {
    name: user?.nickName || profile?.nickName,
    avatar: user?.headerImg ?? profile?.avatar,
    title: user && ownTitle !== undefined ? ownTitle : profile ? profile.equippedTitle ?? null : undefined,
  }
}

/** 头像、昵称和佩戴头衔由作者档案派生，本人账号资料以已验证会话为准。 */
export function useForumAuthor(authorId: () => number | undefined) {
  const query = forumRepository.authors.use(() => authorId() || undefined)
  const titles = forumRepository.titles.use(() => true, () => false)
  const profile = computed(() => {
    const data = query.data.value
    if (!data || data.authorId !== authorId()) return null
    const center = data.authorId === accountUser.value?.ID ? titles.data.value : undefined
    const identity = authorIdentity(data.authorId, data, center ? center.equippedTitle ?? null : undefined)
    return {...data, nickName: identity.name ?? data.nickName, avatar: identity.avatar ?? data.avatar,
      equippedTitle: identity.title, level: center?.level ?? data.level}
  })
  return {profile, loading: query.isLoading, error: query.error}
}

/** 将页面上的署名关联到共享作者实体。观察已有档案，列表读取不会逐作者发请求。 */
export function useForumAttribution<T extends Attribution>(rows: () => readonly T[]) {
  const ids = computed(() => [...new Set(rows().map((row) => row.authorId).filter((id) => id > 0))])
  const queries = useQueries({queries: computed(() => ids.value.map((id) => forumRepository.authors.options(id, false)))}, queryClient)
  const titles = forumRepository.titles.use(() => true, () => false)
  return computed<T[]>(() => {
    const profiles = new Map(queries.value.flatMap(({data}) => data ? [[data.authorId, data] as const] : []))
    const center = titles.data.value
    return rows().map((row) => {
      const identity = authorIdentity(row.authorId, profiles.get(row.authorId), center ? center.equippedTitle ?? null : undefined)
      return {...row, authorName: identity.name || row.authorName, authorAvatar: identity.avatar ?? row.authorAvatar,
        authorTitle: identity.title === undefined ? row.authorTitle : identity.title}
    })
  })
}

/** 发帖审核状态或内容变化会影响列表成员、统计、成长和目标详情。 */
export function refreshForumContent(postId = 0, visibility: 'unchanged' | 'private' | 'deleted' = 'unchanged'): void {
  const repo = forumRepository
  if (visibility !== 'unchanged') {
    void hidePublicPost(postId)
  } else {
    void repo.posts.refresh()
  }
  void repo.myPosts.refresh()
  void repo.overview.refresh()
  void repo.titles.refresh()
  const self = accountUser.value?.ID
  if (self) void repo.authors.refresh(self)
  if (postId > 0) {
    if (visibility === 'unchanged') void repo.detail.refresh(postId)
    if (visibility === 'deleted') void queryClient.resetQueries(repo.myDetail.filter(postId))
    else void repo.myDetail.refresh(postId)
    const scope = accountSessionKey.value
    void repo.replies.refresh(undefined, (query) => {
      const key = query.queryKey[3]
      return query.queryKey[1] === scope && Array.isArray(key) && key[0] === postId
    })
    void repo.replyChildren.refresh(undefined, (query) => {
      const key = query.queryKey[3]
      return query.queryKey[1] === scope && Array.isArray(key) && key[0] === postId
    })
  }
}

/** 封面、佩戴和内容写入在服务成功后统一更新仓库。 */
export const forumActions = {
  report: api.reportForumTarget,
  createShare: createShare,
  async uploadBanner(fileName: string, content: string): Promise<void> {
    const scope = accountSessionKey.value
    const result = await api.uploadForumMyBanner(fileName, content)
    if (scope === accountSessionKey.value) await syncBanner(result.banner)
  },
  async deleteBanner(): Promise<void> {
    const scope = accountSessionKey.value
    const result = await api.deleteForumMyBanner()
    if (scope === accountSessionKey.value) await syncBanner(result.banner || '')
  },
  async equipTitle(code: string) {
    const titles = forumRepository.titles
    const key = titles.keyOf(true)
    const result = await api.equipForumMyTitle(code)
    if (key[1] !== accountSessionKey.value) return result
    await queryClient.cancelQueries(titles.filter(true))
    if (key[1] === accountSessionKey.value) {
      queryClient.setQueryData(key, result)
      const id = accountUser.value?.ID
      if (id) void forumRepository.authors.refresh(id)
      void forumRepository.titleStyles.refresh()
    }
    return result
  },
  async publishPost(payload: api.PublishForumPostPayload) {
    const scope = accountSessionKey.value
    const result = await api.publishForumPost(payload)
    if (scope === accountSessionKey.value) refreshForumContent()
    return result
  },
  async updatePost(payload: api.UpdateForumPostPayload) {
    const scope = accountSessionKey.value
    const result = await api.updateForumPost(payload)
    if (scope === accountSessionKey.value) {
      refreshForumContent(payload.postId, result.status === 'published' ? 'unchanged' : 'private')
    }
    return result
  },
  async deletePost(id: number): Promise<void> {
    const scope = accountSessionKey.value
    await api.deleteForumPost(id)
    if (scope === accountSessionKey.value) refreshForumContent(id, 'deleted')
  },
  async publishReply(payload: api.PublishForumReplyPayload) {
    const scope = accountSessionKey.value
    const result = await api.publishForumReply(payload)
    const pendingReview = !result.id || (Boolean(result.review?.status) && result.review?.status !== 'approved')
    if (scope === accountSessionKey.value && !pendingReview) {
      refreshForumContent(payload.postId)
    }
    return result
  },
  async deleteReply(postId: number, replyId: number) {
    const scope = accountSessionKey.value
    const result = await api.deleteForumReply(postId, replyId)
    if (scope === accountSessionKey.value) refreshForumContent(postId)
    return result
  },
  async setPostFeatured(postId: number, featured: boolean): Promise<void> {
    const scope = accountSessionKey.value
    await api.setForumPostFeatured(postId, featured)
    if (scope === accountSessionKey.value) {
      // 成功回执后先同步本地详情投影，避免后台刷新完成前按钮先解锁导致按旧 isFeatured 重发同方向操作。
      queryClient.setQueryData<ForumPostDetail | undefined>(
        forumRepository.detail.keyOf(postId),
        (prev) => (prev ? {...prev, isFeatured: featured} : prev),
      )
      queryClient.setQueryData<ForumMyPostDetail | undefined>(
        forumRepository.myDetail.keyOf(postId),
        (prev) => (prev ? {...prev, isFeatured: featured} : prev),
      )
      void forumRepository.posts.refresh()
      void forumRepository.detail.refresh(postId)
      void forumRepository.myDetail.refresh(postId)
      void forumRepository.myPosts.refresh()
      void forumRepository.authors.refresh()
    }
  },
  async hideTarget(targetType: ForumModerationTargetType, targetId: number, reason: string, postId?: number): Promise<void> {
    const scope = accountSessionKey.value
    await api.hideForumTarget(targetType, targetId, reason)
    if (scope !== accountSessionKey.value) return
    if (targetType === 'post') {
      refreshForumContent(targetId, 'private')
    } else if (postId) {
      refreshForumContent(postId)
    } else {
      // 单独的回复条目可能只有回复 ID，交给活动查询重读父帖与回复。
      refreshForumContent()
      void forumRepository.detail.refresh()
      void forumRepository.replies.refresh()
      void forumRepository.replyChildren.refresh()
    }
    void forumRepository.authors.refresh()
  },
  async withdrawReplyByModerator(postId: number, replyId: number, reason: string): Promise<void> {
    const scope = accountSessionKey.value
    await api.withdrawForumReplyByModerator(postId, replyId, reason)
    if (scope === accountSessionKey.value) {
      refreshForumContent(postId)
      void forumRepository.authors.refresh()
    }
  },
  async saveDraft(payload: api.SaveForumLocalDraftPayload) {
    const scope = accountSessionKey.value
    const draft = await api.saveForumLocalDraft(payload)
    if (scope === accountSessionKey.value) void forumRepository.drafts.refresh()
    return draft
  },
  async deleteDraft(id: number): Promise<void> {
    const scope = accountSessionKey.value
    await api.deleteForumLocalDraft(id)
    if (scope === accountSessionKey.value) void forumRepository.drafts.refresh()
  },
}

// =============== 分享写入 ===============
// 说明：同一会话同一帖子只复用已在途的请求，每次重新开启分享时仍由服务端复核可见性。
const pendingShares = new Map<string, Promise<ForumPostShareResult>>()

function createShare(postId: number): Promise<ForumPostShareResult> {
  const key = JSON.stringify([accountSessionKey.value, postId])
  const previous = pendingShares.get(key)
  if (previous) return previous
  const request = api.createForumPostShare(postId).finally(() => pendingShares.delete(key))
  pendingShares.set(key, request)
  return request
}

/** 分享浮层订阅写入状态，关闭时释放其当前回执。 */
export function useForumPostShare() {
  return useMutation({mutationFn: forumActions.createShare, gcTime: 0, networkMode: 'always'}, queryClient)
}

async function syncBanner(banner: string): Promise<void> {
  const id = accountUser.value?.ID
  if (!id) return
  const authors = forumRepository.authors
  const key = authors.keyOf(id)
  await queryClient.cancelQueries(authors.filter(id))
  if (key[1] !== accountSessionKey.value) return
  queryClient.setQueryData<ForumAuthorProfile>(key, (current) => current && {...current, banner})
  void authors.refresh(id)
}

async function hidePublicPost(id: number): Promise<void> {
  const publicLists = forumRepository.posts.filter()
  const detail = forumRepository.detail.filter(id)
  const scope = accountSessionKey.value
  // 下架回执已确认公开不可见，先清除该帖，再由服务端重新计算分页和总数。
  void queryClient.resetQueries(detail)
  await queryClient.cancelQueries(publicLists)
  if (scope !== accountSessionKey.value) return
  queryClient.setQueriesData<ForumPage<ForumPostSummary>>(publicLists, (page) => {
    if (!page?.list?.some((post) => post.id === id)) return page
    return {...page, list: page.list.filter((post) => post.id !== id)}
  })
  await forumRepository.posts.refresh()
}
