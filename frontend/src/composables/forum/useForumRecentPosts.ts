import {computed, ref, watch} from 'vue'
import {verifiedAccountSession} from '../../pages/services/account'
import {useForumAttribution} from '../../services/forum-repository'
import type {ForumPostDetail, ForumPostStatus} from '../../types/forum'
import {communityCategoryToneClass} from '../../utils/community'

// =============== 最近打开帖子标签记录状态 ===============
// 说明：集中维护当前已验证账号在社区论坛/个人页中最近打开过的帖子记录，以类似浏览器标签页的方式供详情侧栏快速切换与关闭。
// 使用：由 useForumState 在帖子详情加载成功、删除或 404 时写入/清理，并在论坛与个人两个保活页面间共享同一份响应式记录。
// 边界：按服务端 serverKey 与账号 subjectId 隔离本地持久化键；未登录或切换账号/服务器时自动切换或清空，不泄露其他账号记录。

export type ForumRecentCategoryTone = 'tone-brand' | 'tone-emerald' | 'tone-gold' | 'tone-muted'

export interface ForumRecentPostTab {
  readonly id: number
  readonly title: string
  readonly categoryName: string
  readonly categoryTone: ForumRecentCategoryTone
  readonly authorName: string
  readonly authorId: number
  readonly isPrivate: boolean
  readonly privateStatus?: ForumPostStatus
  readonly openedAt: number
  readonly lastVisitedAt: number
}

const STORAGE_PREFIX = 'dsbox:forum-recent-posts:v1:'
const MAX_RECENT_POST_TABS = 12
const VALID_TONES = new Set<ForumRecentCategoryTone>(['tone-brand', 'tone-emerald', 'tone-gold', 'tone-muted'])
const VALID_PRIVATE_STATUSES = new Set<ForumPostStatus>(['published', 'pending', 'rejected', 'hidden'])

// =============== 模块级共享状态与会话持久化 ===============
// 说明：作用域键使用 serverKey + subjectId（不依赖会随重登变化的 generation），既保证跨账号/跨服务器严格隔离，又支持重启应用后恢复最近标签。
const recentPosts = ref<ForumRecentPostTab[]>([])

const recentStorageKey = computed(() => {
  const session = verifiedAccountSession.value
  if (!session?.serverKey || !session?.subjectId) return ''
  return `${STORAGE_PREFIX}${encodeURIComponent(session.serverKey)}:${encodeURIComponent(session.subjectId)}`
})

function normalizeCategoryTone(raw: unknown): ForumRecentCategoryTone {
  return typeof raw === 'string' && VALID_TONES.has(raw as ForumRecentCategoryTone)
    ? (raw as ForumRecentCategoryTone)
    : 'tone-muted'
}

function normalizePrivateStatus(raw: unknown): ForumPostStatus | undefined {
  return typeof raw === 'string' && VALID_PRIVATE_STATUSES.has(raw as ForumPostStatus)
    ? (raw as ForumPostStatus)
    : undefined
}

function parseStoredTabs(raw: string | null): ForumRecentPostTab[] {
  if (!raw) return []
  try {
    const parsed: unknown = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    const seen = new Set<number>()
    const result: ForumRecentPostTab[] = []
    for (const item of parsed) {
      if (!item || typeof item !== 'object') continue
      const record = item as Record<string, unknown>
      const id = Number(record.id)
      const title = typeof record.title === 'string' ? record.title.trim() : ''
      if (!Number.isInteger(id) || id <= 0 || !title || seen.has(id)) continue
      seen.add(id)
      const isPrivate = Boolean(record.isPrivate)
      const openedAt = Number(record.openedAt)
      const lastVisitedAt = Number(record.lastVisitedAt)
      const fallbackNow = Date.now()
      result.push({
        id,
        title,
        categoryName: typeof record.categoryName === 'string' && record.categoryName.trim()
          ? record.categoryName.trim()
          : '未分类',
        categoryTone: normalizeCategoryTone(record.categoryTone),
        authorName: typeof record.authorName === 'string' && record.authorName.trim()
          ? record.authorName.trim()
          : '戴森球玩家',
        authorId: Number.isInteger(Number(record.authorId)) && Number(record.authorId) > 0
          ? Number(record.authorId)
          : 0,
        isPrivate,
        privateStatus: isPrivate ? normalizePrivateStatus(record.privateStatus) : undefined,
        openedAt: Number.isFinite(openedAt) && openedAt > 0 ? openedAt : fallbackNow,
        lastVisitedAt: Number.isFinite(lastVisitedAt) && lastVisitedAt > 0 ? lastVisitedAt : fallbackNow,
      })
      if (result.length >= MAX_RECENT_POST_TABS) break
    }
    return result
  } catch {
    return []
  }
}

function loadRecentPostsFromStorage(storageKey: string): ForumRecentPostTab[] {
  if (!storageKey) return []
  try {
    return parseStoredTabs(localStorage.getItem(storageKey))
  } catch {
    return []
  }
}

function persistRecentPosts(storageKey: string, tabs: ForumRecentPostTab[]): void {
  if (!storageKey) return
  try {
    if (tabs.length === 0) {
      localStorage.removeItem(storageKey)
    } else {
      localStorage.setItem(storageKey, JSON.stringify(tabs))
    }
  } catch {
    // WebView 本地存储不可用时降级为当前会话内存态
  }
}

watch(
  recentStorageKey,
  (nextKey) => {
    recentPosts.value = nextKey ? loadRecentPostsFromStorage(nextKey) : []
  },
  {immediate: true},
)

// =============== 标签记录读写操作 ===============
// 说明：已有标签再次访问时仅原地刷新元信息与访问时间，不改变标签排列顺序，避免像浏览器切页时标签跳动。
function recordRecentPost(detail: ForumPostDetail, privateStatus: ForumPostStatus | null = null): void {
  const storageKey = recentStorageKey.value
  if (!storageKey || !detail?.id || detail.id <= 0) return

  const now = Date.now()
  const isPrivate = Boolean(privateStatus && privateStatus !== 'published')
  const title = (detail.title || '').trim() || `帖子 #${detail.id}`
  const categoryName = (detail.category?.name || '').trim() || '未分类'
  const categoryTone = normalizeCategoryTone(communityCategoryToneClass(detail.category))
  const authorName = (detail.authorName || '').trim() || '戴森球玩家'
  const authorId = detail.authorId > 0 ? detail.authorId : 0

  const current = recentPosts.value
  const existingIndex = current.findIndex((item) => item.id === detail.id)

  if (existingIndex >= 0) {
    const existing = current[existingIndex]
    const updated: ForumRecentPostTab = {
      id: detail.id,
      title,
      categoryName,
      categoryTone,
      authorName,
      authorId,
      isPrivate,
      privateStatus: isPrivate ? (privateStatus ?? undefined) : undefined,
      openedAt: existing.openedAt,
      lastVisitedAt: now,
    }
    const next = current.slice()
    next[existingIndex] = updated
    recentPosts.value = next
    persistRecentPosts(storageKey, next)
    return
  }

  const created: ForumRecentPostTab = {
    id: detail.id,
    title,
    categoryName,
    categoryTone,
    authorName,
    authorId,
    isPrivate,
    privateStatus: isPrivate ? (privateStatus ?? undefined) : undefined,
    openedAt: now,
    lastVisitedAt: now,
  }

  const next = [created, ...current]
  // 超出容量上限时淘汰最早未访问的旧标签（跳过刚插入的首项）。
  while (next.length > MAX_RECENT_POST_TABS) {
    let evictIndex = next.length - 1
    let oldestVisited = next[evictIndex].lastVisitedAt
    for (let i = 1; i < next.length; i += 1) {
      if (next[i].lastVisitedAt < oldestVisited) {
        oldestVisited = next[i].lastVisitedAt
        evictIndex = i
      }
    }
    next.splice(evictIndex, 1)
  }

  recentPosts.value = next
  persistRecentPosts(storageKey, next)
}

function removeRecentPost(postId: number): void {
  if (!postId) return
  const current = recentPosts.value
  const next = current.filter((item) => item.id !== postId)
  if (next.length === current.length) return
  recentPosts.value = next
  persistRecentPosts(recentStorageKey.value, next)
}

function closeOtherRecentPosts(keepPostId: number): void {
  if (!keepPostId) return
  const current = recentPosts.value
  const next = current.filter((item) => item.id === keepPostId)
  if (next.length === current.length) return
  recentPosts.value = next
  persistRecentPosts(recentStorageKey.value, next)
}

export function useForumRecentPosts() {
  return {
    recentPosts: useForumAttribution(() => recentPosts.value),
    recordRecentPost,
    removeRecentPost,
    closeOtherRecentPosts,
  }
}
