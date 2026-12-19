import {computed, ref} from 'vue'
import {BrowserOpenURL, WindowIsMinimised} from '../../wailsjs/runtime/runtime'
import {
  captureAnnouncementSession,
  fetchAnnouncementDetail,
  fetchAnnouncementHistory,
  fetchAnnouncementHistoryItem,
  fetchLatestAnnouncement,
  markAnnouncementDetailRead,
  markAnnouncementHistoryRead,
  markAnnouncementRead,
  parseAnnouncementFailure,
  type NoticeHistoryEntry,
  type NoticeItem,
} from '../pages/services/announcement'
import {renderAnnouncement} from '../utils/announcement-content'
import {DEFAULT_SERVER_ADDRESS, serverEffectiveAddress} from '../pages/services/server'
import {accountSessionKey, getAccountSessionRevision, syncAccountSessionFromBackend} from '../pages/services/account'

// =============== 共享公告状态 ===============
// 说明：启动弹窗与历史入口共用账号作用域；查看和关闭只更新展示，用户按钮才提交已读。
const item = ref<NoticeItem | null>(null)
const html = ref('')
const open = ref(false)
const ready = ref(false)
const pending = ref(false)
const checking = ref(false)
const error = ref('')
const sessionID = ref('')
const visibleReady = ref(false)
// 历史列表仅保留摘要和来源页，详情正文从 Go 已校验的页中读取。
export type HistoryRow = Pick<NoticeHistoryEntry, 'id' | 'revision' | 'kind' | 'title' | 'publishedAt' | 'read' | 'readAt'> & {
  page: number
  pageSize: number
}
const history = ref<HistoryRow[]>([])
const historyHasMore = ref(false)
const historyMoreError = ref('')
const historyBatchSize = 10
let historyOffset = 0
let boundPage = 0
let boundPageSize = 0
const historyLoading = ref(false)
const historyError = ref('')
const historyDetail = ref<NoticeHistoryEntry | null>(null)
const historyDetailOpen = ref(false)
const historyDetailLoading = ref(false)
const historyDetailHtml = ref('')
const historyDetailReady = ref(false)
const historyDetailPending = ref(false)
const historyDetailError = ref('')
// =============== 按ID直达公告详情状态 ===============
// 说明：服务社区首页轮播公告直达，独立于启动最新弹窗与消息中心历史分页，确认回执三端同步。
const directDetail = ref<NoticeHistoryEntry | null>(null)
const directDetailOpen = ref(false)
const directDetailLoading = ref(false)
const directDetailHtml = ref('')
const directDetailReady = ref(false)
const directDetailPending = ref(false)
const directDetailError = ref('')
const directDetailNotice = ref('')
// 自动检查按账号作用域去重：只有成功取得最新公告结果后才记为该作用域已完成，失败允许聚焦或手动重试。
let automaticScope = ''
const presentedVersions = new Set<string>()
let requestSequence = 0
let historySequence = 0
let historyDetailSequence = 0
let directDetailSequence = 0
let historyServerTime = 0
let historyRequestStartedAt = 0
let historyExpiresAtMono = 0
let directExpiresAtMono = 0
let expiresAtMono = 0
// 说明：作用域同时包含后端已验证身份和前端当前服务器地址；身份切换、切服或 token 代次变化都会使旧结果失效。
// 边界：尚未完成账号验证时返回空串，自动检查不得据此发起公告请求。
const currentScope = (): string => {
  const sessionKey = accountSessionKey.value
  return sessionKey ? `${getAccountSessionRevision()}/${sessionKey}/${serverEffectiveAddress.value}` : ''
}

// 公告接口返回会话失效、强制改密或作用域过期时，触发无闪烁后端状态对齐。
const syncOnAnnouncementAuthFailure = (cause: unknown): void => {
  const failure = parseAnnouncementFailure(cause)
  if (failure.kind === 'unauthorized' || failure.kind === 'passwordRequired' || failure.kind === 'stale') {
    void syncAccountSessionFromBackend(failure.kind, failure.message)
  }
}

// =============== 公告查询与用户操作 ===============
// 说明：所有异步结果同时核对请求次序和账号代次；旧响应不得修改当前展示或查阅状态。
export function useAnnouncements() {
  const title = computed(() => item.value?.title ?? '')
  const hasUnread = computed(() => Boolean(item.value))
  // 登录和重连可重新同步，同一公告版本在本次会话中只自动弹出一次。
  const check = async (manual = false, reconnect = false): Promise<void> => {
    const scope = currentScope()
    if (!scope) {
      if (manual) {
        error.value = '请先登录账号并完成账号信息同步。'
        open.value = true
      }
      return
    }
    if (!manual && !reconnect && automaticScope === scope) return
    if (checking.value || pending.value || historyDetailPending.value) return
    checking.value = true
    const sequence = ++requestSequence
    try {
      const session = sessionID.value || await captureAnnouncementSession()
      if (sequence !== requestSequence || scope !== currentScope()) return
      sessionID.value = session
      const requestStartedAt = performance.now()
      const latest = await fetchLatestAnnouncement(session)
      if (sequence !== requestSequence || scope !== currentScope()) return
      // 服务器已给出确定性结果（含“暂无公告”），同一作用域不再自动重复查询；失败分支不写入，允许重试。
      automaticScope = scope
      if (!latest.item) { item.value = null; close(); return }
      const serverNow = Date.parse(latest.serverTime)
      if (!Number.isFinite(serverNow)) throw new Error('公告服务器时间无效')
      expiresAtMono = latest.item.endsAt ? requestStartedAt + (Date.parse(latest.item.endsAt) - serverNow) : Number.POSITIVE_INFINITY
      if (expiresAtMono <= performance.now()) { item.value = null; close(); return }
      if (!manual && item.value?.id === latest.item.id && item.value.revision === latest.item.revision) return
      item.value = latest.item
      if (latest.item.contentFormat !== 'html' && latest.item.contentFormat !== 'markdown') throw new Error('公告格式不受支持')
      const configuredServer = serverEffectiveAddress.value || DEFAULT_SERVER_ADDRESS
      html.value = renderAnnouncement(latest.item.contentFormat, latest.item.content, new URL(configuredServer).origin)
      ready.value = false
      visibleReady.value = Boolean(html.value)
      error.value = visibleReady.value ? '' : '公告正文无法显示。'
      const version = `${latest.item.id}:${latest.item.revision}`
      open.value = visibleReady.value && (manual || !presentedVersions.has(version))
      if (open.value) presentedVersions.add(version)
    } catch (cause) {
      if (sequence !== requestSequence || scope !== currentScope()) return
      syncOnAnnouncementAuthFailure(cause)
      if (manual) {
        error.value = parseAnnouncementFailure(cause).message
        open.value = true
      }
    } finally {
      if (sequence === requestSequence) checking.value = false
    }
  }
  const closeHistoryDetail = (): void => {
    historyDetailSequence++
    historyDetailOpen.value = false
    historyDetailLoading.value = false
    historyDetail.value = null
    historyDetailHtml.value = ''
    historyDetailReady.value = false
    historyDetailError.value = ''
    historyDetailPending.value = false
    historyExpiresAtMono = 0
  }
  const closeDirectDetail = (): void => {
    directDetailSequence++
    directDetailOpen.value = false
    directDetailLoading.value = false
    directDetail.value = null
    directDetailHtml.value = ''
    directDetailReady.value = false
    directDetailError.value = ''
    directDetailNotice.value = ''
    directDetailPending.value = false
    directExpiresAtMono = 0
  }
  const resetSession = (): void => {
    requestSequence++
    historySequence++
    automaticScope = ''
    presentedVersions.clear()
    item.value = null
    html.value = ''
    open.value = false
    ready.value = false
    visibleReady.value = false
    sessionID.value = ''
    error.value = ''
    checking.value = false
    pending.value = false
    history.value = []
    historyOffset = 0
    boundPage = 0
    historyMoreError.value = ''
    historyHasMore.value = false
    historyLoading.value = false
    historyError.value = ''
    closeHistoryDetail()
    closeDirectDetail()
  }
  // Go 只绑定最近一次成功查询的页，失败查询也会撤销旧绑定。
  const queryHistoryPage = async (page: number, pageSize: number, sequence: number) => {
    boundPage = 0
    const startedAt = performance.now()
    const result = await fetchAnnouncementHistory(sessionID.value, page, pageSize)
    if (sequence !== historySequence) throw new Error('公告查询已更新')
    const serverTime = Date.parse(result.serverTime)
    if (!Number.isFinite(serverTime)) throw new Error('公告服务器时间无效')
    historyServerTime = serverTime
    historyRequestStartedAt = startedAt
    boundPage = result.page
    boundPageSize = result.pageSize
    return result
  }

  // 续载保留现有摘要；刷新重新校验已展示范围，成功后统一替换。
  const loadHistory = async (append = false): Promise<void> => {
    const scope = currentScope()
    if (!scope || historyLoading.value || pending.value || historyDetailOpen.value || (append && !historyHasMore.value)) return
    const sequence = ++historySequence
    historyLoading.value = true
    historyError.value = ''
    historyMoreError.value = ''
    try {
      if (!sessionID.value) {
        const session = await captureAnnouncementSession()
        if (sequence !== historySequence || scope !== currentScope()) return
        sessionID.value = session
      }
      const rows = new Map<string, HistoryRow>()
      if (append) {
        for (const row of history.value) rows.set(`${row.id}:${row.revision}`, row)
      }
      let offset = append ? historyOffset : 0
      let more: boolean
      do {
        // 长正文可能触及单次响应上限，缩至单条后继续同一偏移。
        const size = offset % historyBatchSize === 0 ? historyBatchSize : 1
        let result
        try {
          result = await queryHistoryPage(offset / size + 1, size, sequence)
        } catch (cause) {
          if (size === 1 || !String(cause).includes('超过4MiB') || sequence !== historySequence || scope !== currentScope()) throw cause
          result = await queryHistoryPage(offset + 1, 1, sequence)
        }
        if (sequence !== historySequence || scope !== currentScope()) return
        for (const {id, revision, kind, title, publishedAt, read, readAt} of result.list) {
          rows.set(`${id}:${revision}`, {id, revision, kind, title, publishedAt, read, readAt, page: result.page, pageSize: result.pageSize})
        }
        offset = result.page * result.pageSize
        more = result.list.length > 0 && offset < result.total
      } while (!append && more && offset < historyOffset)
      history.value = [...rows.values()]
      historyOffset = offset
      historyHasMore.value = more
    } catch (cause) {
      if (sequence === historySequence && scope === currentScope()) {
        syncOnAnnouncementAuthFailure(cause)
        const target = append ? historyMoreError : historyError
        target.value = parseAnnouncementFailure(cause).message
      }
    } finally {
      if (sequence === historySequence && scope === currentScope()) historyLoading.value = false
    }
  }
  // 从较早批次打开时先重读来源页，再让 Go 校验选中的 ID 和版本。
  const openHistoryDetail = async (entry: HistoryRow): Promise<void> => {
    if (!sessionID.value || historyLoading.value || historyDetailPending.value) return
    const sequence = historySequence
    const detailSequence = ++historyDetailSequence
    const scope = currentScope()
    historyDetailOpen.value = true
    historyDetailLoading.value = true
    historyDetail.value = null
    historyDetailHtml.value = ''
    historyDetailReady.value = false
    historyDetailError.value = ''
    historyDetailPending.value = false
    try {
      if (boundPage !== entry.page || boundPageSize !== entry.pageSize) {
        await queryHistoryPage(entry.page, entry.pageSize, sequence)
        if (sequence !== historySequence || detailSequence !== historyDetailSequence || scope !== currentScope()) return
      }
      const detail = await fetchAnnouncementHistoryItem(sessionID.value, entry.id, entry.revision)
      if (sequence !== historySequence || detailSequence !== historyDetailSequence || scope !== currentScope()) return
      historyDetail.value = detail
      historyExpiresAtMono = detail.endsAt ? historyRequestStartedAt + Date.parse(detail.endsAt) - historyServerTime : Number.POSITIVE_INFINITY
      const configuredServer = serverEffectiveAddress.value || DEFAULT_SERVER_ADDRESS
      if (detail.contentFormat !== 'html' && detail.contentFormat !== 'markdown') throw new Error('公告格式不受支持')
      const rendered = renderAnnouncement(detail.contentFormat, detail.content, new URL(configuredServer).origin)
      historyDetailHtml.value = rendered
      historyDetailError.value = rendered ? '' : '公告正文无法显示。'
    } catch (cause) {
      if (sequence === historySequence && detailSequence === historyDetailSequence && scope === currentScope()) {
        syncOnAnnouncementAuthFailure(cause)
        historyDetailError.value = parseAnnouncementFailure(cause).message
      }
    } finally {
      if (sequence === historySequence && detailSequence === historyDetailSequence && scope === currentScope()) historyDetailLoading.value = false
    }
  }
  const isHistoryExpired = (): boolean => historyExpiresAtMono <= performance.now()
  // 正文真实可见只解锁按钮和延迟图片，过期条目依然允许查看；异步检查完成后一次性写入最终状态避免按钮闪断。
  const verifyHistoryVisible = async (element: HTMLElement | null): Promise<void> => {
    const sequence = historyDetailSequence
    if (!element || !historyDetailOpen.value || !historyDetailHtml.value || document.visibilityState !== 'visible') {
      historyDetailReady.value = false
      return
    }
    try {
      if (await WindowIsMinimised()) {
        if (sequence === historyDetailSequence) historyDetailReady.value = false
        return
      }
    } catch {
      if (sequence === historyDetailSequence) historyDetailReady.value = false
      return
    }
    if (sequence !== historyDetailSequence) return
    if (!element.isConnected || document.visibilityState !== 'visible' || !historyDetailOpen.value || !historyDetailHtml.value) {
      historyDetailReady.value = false
      return
    }
    const rect = element.getBoundingClientRect()
    const visible = rect.width > 0 && rect.height > 0 && rect.bottom > 0 && rect.right > 0 && rect.top < innerHeight && rect.left < innerWidth
    const style = getComputedStyle(element)
    const readyToAck = visible
      && style.visibility === 'visible'
      && style.display !== 'none'
      && !document.querySelector('.driver-overlay, .driver-active-element')
    if (readyToAck) {
      element.querySelectorAll<HTMLImageElement>('img[data-announcement-src]').forEach((image) => {
        const targetSrc = image.dataset.announcementSrc ?? ''
        if (targetSrc && image.getAttribute('src') !== targetSrc) {
          image.src = targetSrc
        }
      })
    }
    historyDetailReady.value = readyToAck && !isHistoryExpired()
  }
  const acknowledgeHistory = async (): Promise<void> => {
    const selected = historyDetail.value
    if (!selected || selected.read || !historyDetailOpen.value || !historyDetailReady.value || isHistoryExpired() || document.visibilityState !== 'visible' || historyDetailPending.value || !sessionID.value) return
    const sequence = historySequence
    const detailSequence = historyDetailSequence
    const scope = currentScope()
    historyDetailPending.value = true
    historyDetailError.value = ''
    try {
      const receipt = await markAnnouncementHistoryRead(sessionID.value, selected.id, selected.revision)
      if (sequence === historySequence && detailSequence === historyDetailSequence && scope === currentScope() && receipt.id === selected.id && receipt.revision === selected.revision) {
        applyReadReceipt(selected.id, selected.revision, receipt.firstReadAt)
      }
    } catch (cause) {
      if (sequence === historySequence && detailSequence === historyDetailSequence && scope === currentScope()) {
        syncOnAnnouncementAuthFailure(cause)
        historyDetailError.value = parseAnnouncementFailure(cause).message
      }
    } finally {
      if (sequence === historySequence && detailSequence === historyDetailSequence && scope === currentScope()) historyDetailPending.value = false
    }
  }
  const markVisible = (element: HTMLElement | null): void => {
    if (!open.value || !visibleReady.value || !element || document.visibilityState !== 'visible' || expiresAtMono <= performance.now()) { ready.value = false; return }
    const rect = element.getBoundingClientRect()
    const visible = rect.width > 0 && rect.height > 0 && rect.bottom > 0 && rect.right > 0 && rect.top < innerHeight && rect.left < innerWidth
    const style = getComputedStyle(element)
    ready.value = element.isConnected && visible && style.visibility === 'visible' && style.display !== 'none' && !document.querySelector('.driver-overlay, .driver-active-element')
    if (ready.value) element.querySelectorAll<HTMLImageElement>('img[data-announcement-src]').forEach((image) => image.src = image.dataset.announcementSrc ?? '')
  }
  const verifyVisible = async (element: HTMLElement | null): Promise<void> => {
    const sequence = requestSequence
    if (!element || document.visibilityState !== 'visible') { ready.value = false; return }
    try { if (await WindowIsMinimised()) { ready.value = false; return } } catch { ready.value = false; return }
    if (sequence === requestSequence && document.visibilityState === 'visible' && open.value) markVisible(element)
  }
  const acknowledge = async (): Promise<void> => {
    if (!ready.value || expiresAtMono <= performance.now() || document.visibilityState !== 'visible' || pending.value || !item.value || !sessionID.value) return
    const sequence = requestSequence
    const scope = currentScope()
    const submittedItem = item.value
    pending.value = true
    try {
      const receipt = await markAnnouncementRead(sessionID.value, submittedItem.id, submittedItem.revision)
      if (sequence === requestSequence && currentScope() === scope && receipt.id === submittedItem.id && receipt.revision === submittedItem.revision) {
        applyReadReceipt(submittedItem.id, submittedItem.revision, receipt.firstReadAt)
        open.value = false
        item.value = null
      }
    } catch (cause) {
      if (sequence === requestSequence && currentScope() === scope) {
        syncOnAnnouncementAuthFailure(cause)
        error.value = parseAnnouncementFailure(cause).message
      }
    }
    finally {
      if (sequence === requestSequence && currentScope() === scope) pending.value = false
    }
  }
  const isDirectExpired = (): boolean => directExpiresAtMono <= performance.now()
  // 按公告 ID 读取当前有效公告并弹出详情；目标已失效时关闭弹窗并把原因返回调用方，以便刷新轮播。
  const openDirectDetail = async (
    noticeId: string,
    options: {noticeText?: string} = {},
  ): Promise<{ok: boolean; reason?: string; message?: string}> => {
    const scope = currentScope()
    const cleanId = noticeId.trim()
    if (!scope || !cleanId) {
      return {ok: false, reason: 'invalid', message: '账号尚未验证或公告标识无效'}
    }
    const sequence = ++directDetailSequence
    directDetailLoading.value = true
    directDetailReady.value = false
    directDetailError.value = ''
    directDetailNotice.value = options.noticeText ?? ''
    directDetailPending.value = false
    try {
      if (!sessionID.value) {
        const session = await captureAnnouncementSession()
        if (sequence !== directDetailSequence || scope !== currentScope()) return {ok: false, reason: 'stale'}
        sessionID.value = session
      }
      const startedAt = performance.now()
      const result = await fetchAnnouncementDetail(sessionID.value, cleanId)
      if (sequence !== directDetailSequence || scope !== currentScope()) return {ok: false, reason: 'stale'}
      const serverNow = Date.parse(result.serverTime)
      if (!Number.isFinite(serverNow)) throw new Error('公告服务器时间无效')
      const entry = result.item
      if (entry.contentFormat !== 'html' && entry.contentFormat !== 'markdown') {
        throw new Error('公告格式不受支持')
      }
      const configuredServer = serverEffectiveAddress.value || DEFAULT_SERVER_ADDRESS
      const rendered = renderAnnouncement(entry.contentFormat, entry.content, new URL(configuredServer).origin)
      if (!rendered) throw new Error('公告正文无法显示。')
      directExpiresAtMono = entry.endsAt
        ? startedAt + (Date.parse(entry.endsAt) - serverNow)
        : Number.POSITIVE_INFINITY
      directDetail.value = entry
      directDetailHtml.value = rendered
      directDetailError.value = ''
      directDetailOpen.value = true
      return {ok: true}
    } catch (cause) {
      if (sequence !== directDetailSequence || scope !== currentScope()) return {ok: false, reason: 'stale'}
      syncOnAnnouncementAuthFailure(cause)
      const failure = parseAnnouncementFailure(cause)
      if (failure.kind === 'announcementUnavailable') {
        closeDirectDetail()
      } else {
        directDetailError.value = failure.message
      }
      return {ok: false, reason: failure.kind, message: failure.message}
    } finally {
      if (sequence === directDetailSequence && scope === currentScope()) {
        directDetailLoading.value = false
      }
    }
  }
  // 说明：全部前置与异步窗口最小化校验完成后一次性写入 directDetailReady，避免触发按钮禁用闪断与 MutationObserver 循环。
  const verifyDirectVisible = async (element: HTMLElement | null): Promise<void> => {
    const sequence = directDetailSequence
    if (!element || !directDetailOpen.value || !directDetailHtml.value || document.visibilityState !== 'visible') {
      directDetailReady.value = false
      return
    }
    try {
      if (await WindowIsMinimised()) {
        if (sequence === directDetailSequence) directDetailReady.value = false
        return
      }
    } catch {
      if (sequence === directDetailSequence) directDetailReady.value = false
      return
    }
    if (sequence !== directDetailSequence) return
    if (!element.isConnected || document.visibilityState !== 'visible' || !directDetailOpen.value || !directDetailHtml.value) {
      directDetailReady.value = false
      return
    }
    const rect = element.getBoundingClientRect()
    const visible = rect.width > 0 && rect.height > 0 && rect.bottom > 0 && rect.right > 0 && rect.top < innerHeight && rect.left < innerWidth
    const style = getComputedStyle(element)
    const readyToAck = visible
      && style.visibility === 'visible'
      && style.display !== 'none'
      && !document.querySelector('.driver-overlay, .driver-active-element')
    if (readyToAck) {
      element.querySelectorAll<HTMLImageElement>('img[data-announcement-src]').forEach((image) => {
        const targetSrc = image.dataset.announcementSrc ?? ''
        if (targetSrc && image.getAttribute('src') !== targetSrc) {
          image.src = targetSrc
        }
      })
    }
    directDetailReady.value = readyToAck && !isDirectExpired()
  }
  const acknowledgeDirect = async (): Promise<void> => {
    const selected = directDetail.value
    if (!selected || selected.read || !directDetailOpen.value || !directDetailReady.value || isDirectExpired() || document.visibilityState !== 'visible' || directDetailPending.value || !sessionID.value) return
    const sequence = directDetailSequence
    const scope = currentScope()
    directDetailPending.value = true
    directDetailError.value = ''
    directDetailNotice.value = ''
    try {
      const receipt = await markAnnouncementDetailRead(sessionID.value, selected.id, selected.revision)
      if (sequence === directDetailSequence && scope === currentScope() && receipt.id === selected.id && receipt.revision === selected.revision) {
        applyReadReceipt(selected.id, selected.revision, receipt.firstReadAt)
      }
    } catch (cause) {
      if (sequence !== directDetailSequence || scope !== currentScope()) return
      syncOnAnnouncementAuthFailure(cause)
      const failure = parseAnnouncementFailure(cause)
      if (failure.kind === 'revisionChanged') {
        // 服务端版本已更新：重拉最新详情并等待用户手动确认。
        directDetailPending.value = false
        await openDirectDetail(selected.id, {noticeText: '公告内容已更新，请查看最新版本后再点击「已查阅」。'})
        return
      }
      directDetailError.value = failure.message
    } finally {
      if (sequence === directDetailSequence && scope === currentScope()) {
        directDetailPending.value = false
      }
    }
  }
  const close = (): void => { open.value = false; ready.value = false }
  // 最新弹窗、历史详情与按ID直达详情共享同一首次回执，避免任一入口残留未读状态。
  const applyReadReceipt = (id: string, revision: number, readAt: string): void => {
    const row = history.value.find((entry) => entry.id === id && entry.revision === revision)
    if (row) { row.read = true; row.readAt = readAt }
    if (historyDetail.value?.id === id && historyDetail.value.revision === revision) {
      historyDetail.value.read = true
      historyDetail.value.readAt = readAt
    }
    if (directDetail.value?.id === id && directDetail.value.revision === revision) {
      directDetail.value.read = true
      directDetail.value.readAt = readAt
      directDetailNotice.value = ''
    }
    if (item.value?.id === id && item.value.revision === revision) {
      close()
      item.value = null
    }
  }
  // 清洗器已移除href；仅委托鼠标主键/中键和Enter，防止右键打开或整块正文吞掉Enter。
  const openLink = (event: Event): void => {
    if (!(event.target instanceof Element)) return
    const target = event.target.closest<HTMLAnchorElement>('a[data-external-href]')
    const href = target?.dataset.externalHref
    if (!href) return
    if (event instanceof MouseEvent && event.button > 1) return
    event.preventDefault(); event.stopPropagation(); void BrowserOpenURL(href)
  }
  return {
    item, title, html, open, ready, pending, checking, error, hasUnread, check, acknowledge, close, openLink,
    markVisible, verifyVisible, resetSession,
    history, historyHasMore, historyMoreError, historyLoading, historyError,
    historyDetail, historyDetailOpen, historyDetailLoading, historyDetailHtml, historyDetailReady, historyDetailPending, historyDetailError,
    loadHistory, openHistoryDetail, closeHistoryDetail, acknowledgeHistory, verifyHistoryVisible, isHistoryExpired,
    directDetail, directDetailOpen, directDetailLoading, directDetailHtml, directDetailReady, directDetailPending, directDetailError, directDetailNotice,
    openDirectDetail, closeDirectDetail, verifyDirectVisible, acknowledgeDirect, isDirectExpired,
  }
}
