import {computed, onScopeDispose, ref, watch, type Ref} from 'vue'

import {accountSessionKey} from '../../pages/services/account'
import {isCancelledError} from '@tanstack/vue-query'
import {FeedbackError} from '../../services/feedback'
import {commitFeedback, feedbackRepository} from '../../services/feedback-repository'
import type {StarDetail} from '../../types/feedback'

const DISCUSSION_PAGE_SIZE = 20

// 精确比较十进制字符串游标：仅当 candidate 严格大于 baseline 时返回 true。
function isNewerVersion(candidate: string, baseline: string): boolean {
  if (!candidate) return false
  if (!baseline) return true
  return candidate.length > baseline.length || (candidate.length === baseline.length && candidate > baseline)
}

// =============== 独立详情与可见性 ===============
// 说明：星图移动不切换阅读目标，重新取数只更新当前目标、页码和会话。
// 边界：将「切换目标星代次」与「同星刷新代次」分离，确保 2 秒静默轮询不会冲掉在途 markSeen 的游标更新。
export function useFeedbackDetail(foreground: Ref<boolean>, onUnavailable: (starId: string) => void) {
  const target = ref('')
  const highlightedEntry = ref('')
  const page = ref(1)
  const busy = ref(false)
  const unavailable = ref(false)
  const query = feedbackRepository.detail.use(() => target.value
    ? [target.value, page.value, DISCUSSION_PAGE_SIZE] : undefined,
    () => foreground.value && !unavailable.value)
  const detail = computed(() => {
    const data = query.data.value
    return !unavailable.value && data?.starId === target.value && !data.withdrawn ? data : null
  })
  const error = computed(() => {
    if (unavailable.value) return '这颗星已不可用。'
    const failure = query.error.value
    if (!failure || isCancelledError(failure)) return ''
    return failure instanceof Error ? failure.message : '详情加载失败。'
  })
  // targetEpoch 仅在切星、关闭详情、失权或切号时递增，用于保护在途 markSeen；refreshSeq 仅用于管理加载态。
  let targetEpoch = 0
  let refreshSeq = 0
  let lastSeenVersion = ''
  let pendingSeenVersion = ''

  function close(): void {
    targetEpoch++
    refreshSeq++
    target.value = ''
    highlightedEntry.value = ''
    page.value = 1
    busy.value = false
    unavailable.value = false
    lastSeenVersion = ''
    pendingSeenVersion = ''
  }

  function open(starId: string, contentId = ''): void {
    close()
    target.value = starId
    highlightedEntry.value = contentId
    void refresh()
  }

  // 仅推进到当前页实际收到的已公开玩家留言，审核游标使用精确的十进制字符串。
  async function markSeen(snapshot: StarDetail, epoch: number): Promise<void> {
    if (!foreground.value || !snapshot.owned || snapshot.withdrawn) return
    const entries = snapshot.replies.list ?? []
    const newest = entries.reduce((latest, entry) => {
      const version = entry.reviewVersion
      if (entry.kind !== 'comment' || entry.reviewState !== 'approved' || !/^\d+$/.test(version)) return latest
      return isNewerVersion(version, latest) ? version : latest
    }, '')
    const watermark = isNewerVersion(pendingSeenVersion, lastSeenVersion) ? pendingSeenVersion : lastSeenVersion
    if (!isNewerVersion(newest, watermark)) return
    pendingSeenVersion = newest
    try {
      await commitFeedback('Seen', {starId: snapshot.starId, reviewVersion: newest})
      if (epoch === targetEpoch && isNewerVersion(newest, lastSeenVersion)) {
        lastSeenVersion = newest
      }
    } catch {
      // 游标失败不影响阅读，下次详情同步继续尝试。
    } finally {
      if (epoch === targetEpoch && pendingSeenVersion === newest) pendingSeenVersion = ''
    }
  }

  function clearUnavailable(starId: string): void {
    if (target.value !== starId || unavailable.value) return
    targetEpoch++
    refreshSeq++
    busy.value = false
    unavailable.value = true
    lastSeenVersion = ''
    pendingSeenVersion = ''
    onUnavailable(starId)
  }

  async function refresh(quiet = false, force = false): Promise<void> {
    if (!target.value || (unavailable.value && quiet)) return
    const seq = ++refreshSeq
    const starId = target.value
    if (!quiet) busy.value = true
    unavailable.value = false
    try {
      await feedbackRepository.detail.load([starId, page.value, DISCUSSION_PAGE_SIZE], force || quiet)
    } catch {
      // 当前目标的查询错误由详情面板展示。
    } finally {
      if (seq === refreshSeq) busy.value = false
    }
  }

  watch([query.data, query.dataUpdatedAt, query.error], ([data, , failure]) => {
    if (!target.value) return
    if (data?.withdrawn || (failure instanceof FeedbackError && failure.reason === 'unavailable')) {
      clearUnavailable(target.value)
    } else if (data?.starId === target.value) {
      void markSeen(data, targetEpoch)
    }
  })

  function changePage(next: number): void {
    page.value = next
    void refresh(false, true)
  }

  watch(accountSessionKey, close, {flush: 'sync'})
  onScopeDispose(close)

  return {target, detail, highlightedEntry, busy, error, unavailable, refresh, open, close, changePage, clearUnavailable}
}

