import {isCancelledError} from '@tanstack/vue-query'
import {computed, ref, watch} from 'vue'
import {accountSessionKey} from '../../pages/services/account'
import {commitFeedback, feedbackRepository} from '../../services/feedback-repository'
import type {FeedbackNotice, MyStar, Page} from '../../types/feedback'

export const PERSONAL_PAGE_SIZE = 12

function emptyPage<T>(page: number): Page<T> {
  return {page, pageSize: PERSONAL_PAGE_SIZE, total: 0, list: []}
}

function errorText(error: unknown, fallback: string): string {
  if (!error || isCancelledError(error)) return ''
  return error instanceof Error ? error.message : fallback
}

// 我的星星和提醒读取共享分页，当前页码和打开操作由面板持有。
export function useFeedbackPersonal(onOpen: (starId: string, contentId?: string) => void) {
  const minePage = ref(0)
  const noticePage = ref(0)
  const readingNotices = new Set<string>()
  const readError = ref('')
  const mineQuery = feedbackRepository.mine.use(() => minePage.value ? [minePage.value, PERSONAL_PAGE_SIZE] : undefined)
  const noticeQuery = feedbackRepository.notices.use(() => noticePage.value ? [noticePage.value, PERSONAL_PAGE_SIZE] : undefined)

  const mine = computed(() => ({
    page: mineQuery.data.value ?? emptyPage<MyStar>(minePage.value || 1),
    busy: mineQuery.isLoading.value,
    error: errorText(mineQuery.error.value, '无法读取我的星星。'),
  }))
  const notices = computed(() => ({
    page: noticeQuery.data.value ?? emptyPage<FeedbackNotice>(noticePage.value || 1),
    busy: noticeQuery.isLoading.value,
    error: readError.value || errorText(noticeQuery.error.value, '无法读取提醒。'),
  }))
  const unreadCount = computed(() => noticeQuery.data.value?.unreadCount ?? 0)

  async function loadMine(page = minePage.value || 1, quiet = false): Promise<void> {
    if (!accountSessionKey.value) return
    minePage.value = page
    try {
      await feedbackRepository.mine.load([page, PERSONAL_PAGE_SIZE], quiet)
    } catch {
      // 查询失败由面板展示，静默轮询保留已加载数据。
    }
  }

  async function loadNotices(page = noticePage.value || 1, quiet = false): Promise<void> {
    if (!accountSessionKey.value) return
    noticePage.value = page
    readError.value = ''
    try {
      await feedbackRepository.notices.load([page, PERSONAL_PAGE_SIZE], quiet)
    } catch {
      // 查询失败由面板展示。
    }
  }

  async function openNotice(notice: FeedbackNotice): Promise<void> {
    onOpen(notice.starId, notice.contentId)
    if (notice.readAt || readingNotices.has(notice.id)) return
    const scope = accountSessionKey.value
    readingNotices.add(notice.id)
    readError.value = ''
    try {
      await commitFeedback('ReadNotice', {id: notice.id})
    } catch (error) {
      if (scope === accountSessionKey.value) readError.value = errorText(error, '标记已读失败。')
    } finally {
      if (scope === accountSessionKey.value) readingNotices.delete(notice.id)
    }
  }

  watch(accountSessionKey, () => {
    minePage.value = noticePage.value = 0
    readError.value = ''
    readingNotices.clear()
  }, {flush: 'sync'})

  return {mine, notices, unreadCount, loadMine, loadNotices, openNotice}
}
