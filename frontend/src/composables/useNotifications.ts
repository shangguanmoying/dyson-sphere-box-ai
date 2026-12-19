import {computed, ref, shallowRef, watch} from 'vue'
import {EventsOn} from '../../wailsjs/runtime/runtime'
import {accountSessionKey, syncNotificationSession} from '../pages/services/account'
import {
  fetchNotificationInbox,
  fetchNotificationUnread,
  markAllNotificationsRead,
  markNotificationRead,
  type InboxEntry,
  type InboxPage,
  type UnreadCount,
} from '../services/notifications'
import {useAnnouncements} from './useAnnouncements'

// =============== 应用级消息状态 ===============
// 说明：切换账号时整体作废同步队列；连续 SSE 事件合并为当前一轮和至多一轮补查；
//       通过 inboxRevision/countRevision 隔离在途读取与单条/批量标读竞态，避免旧列表响应回写未读态。
interface RefreshScope {
  key: string
  unread: boolean
  list: boolean
  more: boolean
  running: boolean
  inboxRevision: number
  countRevision: number
  pendingWrites: number
  staleInboxMode: 'none' | 'refresh' | 'more'
}

const announcements = useAnnouncements()
const panelOpen = ref(false)
const announcementTab = ref(false)
const unread = shallowRef<UnreadCount | null>(null)
const inbox = shallowRef<Pick<InboxPage, 'page' | 'list'> | null>(null)
const listRevision = ref(0)
const hasMore = ref(false)
const moreError = ref('')
const listLoading = ref(false)
const listError = ref('')
const actionError = ref('')
const markingAllRead = ref(false)
const unreadCount = computed(() => unread.value?.total ?? 0)
const hasUnread = computed(() => unreadCount.value > 0 || announcements.hasUnread.value)
const optimisticReadAt = new Map<string, string>()
let scope: RefreshScope | undefined
let syncAnnouncement = false

function isCurrent(current: RefreshScope): boolean {
  return scope === current && current.key === accountSessionKey.value
}

// 本地同步站内信条目的已读时间，避免点击展开或一键已读后等待重拉整页列表造成闪烁。
function patchInboxEntriesReadAt(ids: ReadonlySet<string>, readAt: string): void {
  const currentInbox = inbox.value
  if (!currentInbox || !ids.size) return
  let changed = false
  const list = currentInbox.list.map((item) => {
    if (!ids.has(item.ID) || item.readAt === readAt) return item
    changed = true
    return {...item, readAt} as InboxEntry
  })
  if (changed) inbox.value = {page: currentInbox.page, list}
}

// 写操作结束后若此前有被丢弃的在途列表刷新/翻页请求，待全部写入完成后统一补拉一次最新数据。
function scheduleStaleInboxRecovery(current: RefreshScope): void {
  if (current.pendingWrites > 0) {
    refresh(true, false)
    return
  }
  const staleMode = current.staleInboxMode
  current.staleInboxMode = 'none'
  if (staleMode === 'refresh') {
    refresh(true, panelOpen.value)
    return
  }
  if (staleMode === 'more' && panelOpen.value && !announcementTab.value && hasMore.value) {
    current.more = true
    refresh(true, false)
    return
  }
  refresh(true, false)
}

// 后端查询没有前端副作用，只有请求归属与当前页面匹配、未处于一键已读提交期间且计数代次未变更时才更新未读数。
async function loadCount(current: RefreshScope): Promise<void> {
  const startCountRevision = current.countRevision
  try {
    const count = await fetchNotificationUnread(current.key)
    if (isCurrent(current) && !markingAllRead.value && startCountRevision === current.countRevision) {
      unread.value = count
    }
  } catch {
    if (isCurrent(current) && startCountRevision === current.countRevision) {
      void syncNotificationSession(current.key)
    }
  }
}

// 续载只读取下一批；刷新重读已经展示的范围，使新增、撤回及已读状态同步生效；
// 若请求期间发生单条标读或一键已读（inboxRevision 变更），丢弃旧快照避免覆盖本地已读状态。
async function loadInbox(current: RefreshScope, append: boolean): Promise<void> {
  const startInboxRevision = current.inboxRevision
  const previous = inbox.value
  const last = previous?.page ?? 1
  const first = append ? last + 1 : 1
  const end = append ? first : last
  const entries = new Map<string, InboxEntry>()
  if (append) {
    for (const entry of previous?.list ?? []) entries.set(entry.ID, entry)
  }
  listLoading.value = true
  listError.value = ''
  moreError.value = ''
  try {
    for (let page = first; page <= end; page++) {
      const result = await fetchNotificationInbox(current.key, page)
      if (!isCurrent(current)) return
      if (startInboxRevision !== current.inboxRevision) {
        if (current.pendingWrites > 0) {
          current.staleInboxMode = append && current.staleInboxMode === 'none' ? 'more' : 'refresh'
        } else if (panelOpen.value) {
          if (append && !current.list) current.more = true
          else current.list = true
        }
        return
      }
      for (const entry of result.list) {
        const pendingReadAt = !entry.readAt && !entry.recalledAt ? optimisticReadAt.get(entry.ID) : undefined
        entries.set(entry.ID, pendingReadAt ? ({...entry, readAt: pendingReadAt} as InboxEntry) : entry)
      }
      const remaining = result.list.length > 0 && page * result.pageSize < result.total
      if (!remaining || page === end) {
        if (startInboxRevision !== current.inboxRevision) return
        inbox.value = {page, list: [...entries.values()]}
        hasMore.value = remaining
        if (!append) listRevision.value += 1
        break
      }
    }
  } catch (error) {
    if (isCurrent(current) && startInboxRevision === current.inboxRevision) {
      const target = append ? moreError : listError
      target.value = error instanceof Error ? error.message : String(error)
      void syncNotificationSession(current.key)
    }
  } finally {
    if (isCurrent(current)) listLoading.value = false
  }
}

// 先消费本轮刷新标志，执行中到达的信号会在本轮完成后补查。
async function drain(current: RefreshScope): Promise<void> {
  current.running = true
  try {
    while (isCurrent(current) && (current.unread || current.list || current.more)) {
      const count = current.unread
      const list = current.list && panelOpen.value
      const append = current.more && panelOpen.value && !announcementTab.value
      current.more = false
      current.unread = false
      current.list = false
      await Promise.all([
        count ? loadCount(current) : undefined,
        list || append ? loadInbox(current, !list) : undefined,
      ])
    }
  } finally {
    current.running = false
  }
}

function refresh(count = true, list = panelOpen.value): void {
  if (!scope) return
  scope.unread ||= count
  scope.list ||= list
  if (!scope.running) void drain(scope)
}

// =============== 旧公告同步 ===============
// 说明：连接成功后重查公告；等待正在展示的历史详情和用户确认完成，以保留其版本绑定。
function flushAnnouncements(): void {
  if (!scope || !syncAnnouncement || announcements.checking.value || announcements.pending.value || announcements.historyDetailOpen.value || announcements.historyDetailPending.value) return
  syncAnnouncement = false
  void announcements.check(false, true)
}

// =============== 应用监听 ===============
// 说明：在账号引导前接收 Wails 事件；账号首次可用时补查，即使连接或事件先于界面初始化。
export function installNotificationSync(): () => void {
  const disposeScope = watch(accountSessionKey, (key) => {
    scope = key
      ? {
          key,
          unread: false,
          list: false,
          more: false,
          running: false,
          inboxRevision: 0,
          countRevision: 0,
          pendingWrites: 0,
          staleInboxMode: 'none',
        }
      : undefined
    unread.value = null
    inbox.value = null
    listRevision.value = 0
    optimisticReadAt.clear()
    panelOpen.value = false
    announcementTab.value = false
    hasMore.value = false
    moreError.value = ''
    listLoading.value = false
    listError.value = ''
    actionError.value = ''
    markingAllRead.value = false
    syncAnnouncement = false
    announcements.resetSession()
    if (key) {
      refresh()
      void announcements.check()
    }
  }, {immediate: true, flush: 'sync'})
  const disposeAnnouncement = watch([
    announcements.checking, announcements.pending, announcements.historyDetailOpen, announcements.historyDetailPending,
  ], flushAnnouncements)
  const runtime = window as Window & {runtime?: {EventsOnMultiple?: unknown}}
  const disposeEvents = typeof runtime.runtime?.EventsOnMultiple === 'function'
    ? EventsOn('system:notifications', (key: string, event: string) => {
        if (scope?.key !== key) return
        if (event === 'invalidated') {
          void syncNotificationSession(key)
          return
        }
        if (event === 'connected') {
          syncAnnouncement = true
          flushAnnouncements()
          if (panelOpen.value && announcementTab.value) void announcements.loadHistory()
        }
        if (event === 'connected' || event === 'notify:message' || event === 'notify:recall') refresh()
      })
    : undefined
  const retry = (): void => { if (scope) void announcements.check() }
  window.addEventListener('focus', retry)
  window.addEventListener('online', retry)
  return () => {
    window.removeEventListener('focus', retry)
    window.removeEventListener('online', retry)
    disposeEvents?.()
    disposeScope()
    disposeAnnouncement()
    scope = undefined
  }
}

// =============== 面板操作 ===============
// 说明：面板打开和翻页只查询；标读有独立的提交反馈，切号后丢弃任何旧结果。
export function useNotifications() {
  function setPanelOpen(open: boolean): void {
    panelOpen.value = open && !!scope
    if (panelOpen.value) refresh()
  }

  function setAnnouncementTab(active: boolean): void {
    announcementTab.value = active
  }

  function loadMore(): void {
    if (!scope || !panelOpen.value || announcementTab.value || listLoading.value || !hasMore.value) return
    scope.more = true
    if (!scope.running) void drain(scope)
  }

  // =============== 自动标读 ===============
  // 说明：点击未读站内信即乐观标为已读并按条目去重提交，支持连续点选多条；
  //       写入前后递增 inboxRevision/countRevision 防止在途旧列表响应把条目覆写回未读态，失败时回滚并同步未读数。
  async function markRead(entry: InboxEntry): Promise<void> {
    const current = scope
    if (!current || entry.readAt || entry.recalledAt || optimisticReadAt.has(entry.ID)) return
    const readAt = new Date().toISOString()
    const target = new Set([entry.ID])
    current.inboxRevision += 1
    current.countRevision += 1
    current.pendingWrites += 1
    optimisticReadAt.set(entry.ID, readAt)
    actionError.value = ''
    patchInboxEntriesReadAt(target, readAt)
    if (unread.value && unread.value.total > 0) {
      unread.value = {...unread.value, total: Math.max(0, unread.value.total - 1)}
    }
    try {
      await markNotificationRead(current.key, entry.ID)
      if (isCurrent(current)) {
        optimisticReadAt.delete(entry.ID)
        current.inboxRevision += 1
        current.countRevision += 1
        current.pendingWrites = Math.max(0, current.pendingWrites - 1)
        scheduleStaleInboxRecovery(current)
      }
    } catch (error) {
      if (isCurrent(current)) {
        optimisticReadAt.delete(entry.ID)
        current.inboxRevision += 1
        current.countRevision += 1
        current.pendingWrites = Math.max(0, current.pendingWrites - 1)
        patchInboxEntriesReadAt(target, '')
        actionError.value = error instanceof Error ? error.message : String(error)
        scheduleStaleInboxRecovery(current)
        void syncNotificationSession(current.key)
      }
    }
  }

  // =============== 一键已读 ===============
  // 说明：批量确认当前账号全部桌面可见未读站内信；写入前后递增 inboxRevision/countRevision 阻止旧列表/旧计数回写，
  //       成功回执只确认发起时已加载条目，并同步对账未读数与列表，防止期间新抵达的消息被误标已读。
  async function markAllRead(): Promise<boolean> {
    const current = scope
    if (!current || markingAllRead.value) return false
    const pendingIDs = (inbox.value?.list ?? [])
      .filter((entry) => !entry.readAt && !entry.recalledAt && !optimisticReadAt.has(entry.ID))
      .map((entry) => entry.ID)
    if (unreadCount.value <= 0 && pendingIDs.length === 0) return false
    const readAt = new Date().toISOString()
    const pendingSet = new Set(pendingIDs)
    const previousUnread = unread.value
    current.inboxRevision += 1
    current.countRevision += 1
    current.pendingWrites += 1
    markingAllRead.value = true
    actionError.value = ''
    for (const id of pendingIDs) optimisticReadAt.set(id, readAt)
    patchInboxEntriesReadAt(pendingSet, readAt)
    if (unread.value) {
      unread.value = {...unread.value, total: 0, categories: {}}
    }
    try {
      await markAllNotificationsRead(current.key)
      if (isCurrent(current)) {
        for (const id of pendingIDs) optimisticReadAt.delete(id)
        patchInboxEntriesReadAt(pendingSet, readAt)
        current.inboxRevision += 1
        current.countRevision += 1
        current.pendingWrites = Math.max(0, current.pendingWrites - 1)
        markingAllRead.value = false
        if (current.pendingWrites === 0) {
          current.staleInboxMode = 'none'
          refresh(true, panelOpen.value)
        } else {
          current.staleInboxMode = 'refresh'
          refresh(true, false)
        }
      }
      return true
    } catch (error) {
      if (isCurrent(current)) {
        for (const id of pendingIDs) optimisticReadAt.delete(id)
        current.inboxRevision += 1
        current.countRevision += 1
        current.pendingWrites = Math.max(0, current.pendingWrites - 1)
        current.staleInboxMode = 'none'
        markingAllRead.value = false
        patchInboxEntriesReadAt(pendingSet, '')
        unread.value = previousUnread
        actionError.value = error instanceof Error ? error.message : String(error)
        refresh(true, panelOpen.value)
        void syncNotificationSession(current.key)
      }
      return false
    }
  }

  return {
    unreadCount, hasUnread, inbox, listRevision, hasMore, moreError, listLoading, listError, actionError, markingAllRead,
    setPanelOpen, setAnnouncementTab, loadMore, markRead, markAllRead, refresh,
  }
}
