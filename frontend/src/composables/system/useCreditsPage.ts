import {computed, onMounted, ref, watch} from 'vue'
import {
  accountIsAuthenticated,
  accountSessionKey,
  accountSessionStatus,
  refreshAccountSession,
  requestOpenAccountModal,
  verifiedAccountSession,
} from '../../pages/services/account'
import {serverEffectiveAddress} from '../../pages/services/server'
import {isCancelledError, useQueries} from '@tanstack/vue-query'
import {queryClient} from '../../services/query'
import {SponsorError} from '../../services/sponsor'
import {sponsorRepository} from '../../services/sponsor-repository'
import type {
  SponsorAcknowledgmentTierGroup,
  SponsorAcknowledgmentVisibility,
  SponsorMyAcknowledgment,
} from '../../types/sponsor'

// =============== 独立致谢页状态编排 ===============
// 说明：统一维护公开赞助致谢名单分页合并、已登录用户个人致谢展示意愿读写、
//       Unicode 码点长度校验以及账号/服务器切换时的状态重置。
// 使用：由 pages/system/credits.vue 与其子组件读取。
// 边界：匿名公开名单不依赖登录；保存个人设置失败时保留草稿；保存成功后立即重刷公开名单第 1 页。

export const MAX_ACK_DISPLAY_NAME_RUNES = 24
export const MAX_ACK_MESSAGE_RUNES = 80
const DEFAULT_PAGE_SIZE = 40

/** 统计字符串的 Unicode 码点数，与 Go 侧 utf8.RuneCountInString 保持一致。 */
export function countUnicodeCodePoints(value: string): number {
  return Array.from(value).length
}

/** 将公开赞助致谢名单下一页分区按 level 合并到已有分区中，保留服务端档位排序。 */
function mergeTierGroups(
  existing: readonly SponsorAcknowledgmentTierGroup[],
  incoming: readonly SponsorAcknowledgmentTierGroup[],
): SponsorAcknowledgmentTierGroup[] {
  const byLevel = new Map<number, SponsorAcknowledgmentTierGroup>()
  const mergedOrder: number[] = []

  for (const group of existing) {
    byLevel.set(group.level, {
      ...group,
      sponsors: [...group.sponsors],
    })
    mergedOrder.push(group.level)
  }

  for (const nextGroup of incoming) {
    const prev = byLevel.get(nextGroup.level)
    if (prev) {
      byLevel.set(nextGroup.level, {
        ...nextGroup,
        sponsors: [...prev.sponsors, ...nextGroup.sponsors],
      })
    } else {
      byLevel.set(nextGroup.level, {
        ...nextGroup,
        sponsors: [...nextGroup.sponsors],
      })
      mergedOrder.push(nextGroup.level)
    }
  }

  return mergedOrder
    .map(level => byLevel.get(level))
    .filter((item): item is SponsorAcknowledgmentTierGroup => Boolean(item))
}

export function useCreditsPage() {
  // =============== 公开致谢名单状态 ===============
  const currentPage = ref(0)
  const pageKey = (page: number) => [page, DEFAULT_PAGE_SIZE] as const
  const pages = useQueries({queries: computed(() => Array.from({length: currentPage.value}, (_, index) =>
    sponsorRepository.acknowledgments.options(pageKey(index + 1)),
  ))}, queryClient)
  const groups = computed(() => pages.value.reduce<SponsorAcknowledgmentTierGroup[]>((all, page) =>
    mergeTierGroups(all, page.data?.list ?? []), []))
  const totalSponsors = computed(() => pages.value[0]?.data?.total ?? 0)
  const asOf = computed(() => pages.value[0]?.data?.asOf ?? '')
  const listLoading = ref(false)
  const listRefreshing = ref(false)
  const loadingMore = ref(false)
  const listError = ref('')
  const listErrorReason = ref('')

  // =============== 个人致谢设置状态 ===============
  const settingsQuery = sponsorRepository.myAcknowledgment.use(() => true)
  const mySettings = computed(() => settingsQuery.data.value ?? null)
  const myLoading = ref(false)
  const mySaving = ref(false)
  const myError = ref('')
  const mySaveFeedback = ref('')

  const draftVisibility = ref<SponsorAcknowledgmentVisibility>('hidden')
  const draftDisplayName = ref('')
  const draftMessage = ref('')

  watch(mySettings, (value, previous) => {
    if (value && (!previous || (
      draftVisibility.value === previous.visibility &&
      draftDisplayName.value === previous.displayName &&
      draftMessage.value === (previous.canSetMessage ? previous.message : '')
    ))) syncDraftFromSettings(value)
  })

  let listSeq = 0
  let mySeq = 0

  // =============== 派生状态 ===============
  const isVerifiedAccount = computed(() => Boolean(verifiedAccountSession.value && accountSessionKey.value))
  const needsPasswordChange = computed(() => accountSessionStatus.value === 'passwordRequired')
  const isAccountOffline = computed(() => (
    accountIsAuthenticated.value && !isVerifiedAccount.value && !needsPasswordChange.value
  ))

  const loadedSponsorsCount = computed(() => (
    groups.value.reduce((sum, group) => sum + group.sponsors.length, 0)
  ))
  const hasMoreSponsors = computed(() => (
    currentPage.value > 0 && loadedSponsorsCount.value < totalSponsors.value
  ))

  const displayNameRunes = computed(() => countUnicodeCodePoints(draftDisplayName.value.trim()))
  const messageRunes = computed(() => countUnicodeCodePoints(draftMessage.value.trim()))

  const localValidationError = computed(() => {
    if (draftVisibility.value !== 'named') return ''
    if (/[\r\n]/.test(draftDisplayName.value)) return '公开署名仅支持单行纯文本。'
    if (displayNameRunes.value > MAX_ACK_DISPLAY_NAME_RUNES) {
      return `公开署名最多 ${MAX_ACK_DISPLAY_NAME_RUNES} 个字符。`
    }
    if (mySettings.value?.canSetMessage) {
      if (/[\r\n]/.test(draftMessage.value)) return '星际寄语仅支持单行纯文本。'
      if (messageRunes.value > MAX_ACK_MESSAGE_RUNES) {
        return `星际寄语最多 ${MAX_ACK_MESSAGE_RUNES} 个字符。`
      }
    }
    return ''
  })

  const hasPendingDraftChange = computed(() => {
    const saved = mySettings.value
    if (!saved) return false
    if (draftVisibility.value !== saved.visibility) return true
    if (draftVisibility.value !== 'named') return false
    if (draftDisplayName.value.trim() !== saved.displayName.trim()) return true
    if (saved.canSetMessage && draftMessage.value.trim() !== saved.message.trim()) return true
    return false
  })

  const syncDraftFromSettings = (settings: SponsorMyAcknowledgment): void => {
    draftVisibility.value = settings.visibility
    draftDisplayName.value = settings.displayName
    draftMessage.value = settings.canSetMessage ? settings.message : ''
  }

  // =============== 公开致谢名单加载与翻页 ===============
  /** 从第 1 页加载或全量刷新公开赞助致谢名单。 */
  const loadPublicAcknowledgments = async (mode: 'initial' | 'refresh' = 'initial'): Promise<void> => {
    const seq = ++listSeq
    const serverAddr = serverEffectiveAddress.value

    if (mode === 'initial' && groups.value.length === 0) {
      listLoading.value = true
    } else {
      listRefreshing.value = true
    }
    listError.value = ''
    listErrorReason.value = ''

    try {
      const res = await sponsorRepository.acknowledgments.load(pageKey(1), mode === 'refresh')
      if (seq !== listSeq || serverAddr !== serverEffectiveAddress.value) return
      currentPage.value = res.page
    } catch (error) {
      if (seq !== listSeq || serverAddr !== serverEffectiveAddress.value || isCancelledError(error)) return
      const err = error instanceof SponsorError ? error : new SponsorError('requestFailed', '读取赞助致谢名单失败，请稍后重试。')
      listError.value = err.message
      listErrorReason.value = err.reason
    } finally {
      if (seq === listSeq) {
        listLoading.value = false
        listRefreshing.value = false
      }
    }
  }

  /** 按人数分页加载下一页赞助者，并按 level 合并进对应档位分区。 */
  const loadMoreSponsors = async (): Promise<void> => {
    if (loadingMore.value || listLoading.value || listRefreshing.value || !hasMoreSponsors.value) return
    const seq = ++listSeq
    const serverAddr = serverEffectiveAddress.value
    const nextPage = currentPage.value + 1

    loadingMore.value = true
    listError.value = ''

    try {
      const res = await sponsorRepository.acknowledgments.load(pageKey(nextPage))
      if (seq !== listSeq || serverAddr !== serverEffectiveAddress.value) return
      currentPage.value = res.page
    } catch (error) {
      if (seq !== listSeq || serverAddr !== serverEffectiveAddress.value || isCancelledError(error)) return
      const err = error instanceof SponsorError ? error : new SponsorError('requestFailed', '加载更多赞助者失败，请稍后重试。')
      listError.value = err.message
      listErrorReason.value = err.reason
    } finally {
      if (seq === listSeq) {
        loadingMore.value = false
      }
    }
  }

  // =============== 个人致谢展示意愿读写 ===============
  /** 读取当前已验证账号的致谢展示意愿与星际寄语资格。 */
  const loadMyAcknowledgment = async (): Promise<void> => {
    if (!isVerifiedAccount.value) {
      myError.value = ''
      mySaveFeedback.value = ''
      return
    }
    const seq = ++mySeq
    const sessionKey = accountSessionKey.value
    myLoading.value = true
    myError.value = ''

    try {
      const data = await sponsorRepository.myAcknowledgment.load(true, true)
      if (seq !== mySeq || sessionKey !== accountSessionKey.value) return
      syncDraftFromSettings(data)
    } catch (error) {
      if (seq !== mySeq || sessionKey !== accountSessionKey.value) return
      const err = error instanceof SponsorError ? error : new SponsorError('requestFailed', '读取个人致谢设置失败，请稍后重试。')
      if (isCancelledError(error) || err.reason === 'stale' || err.reason === 'canceled') return
      myError.value = err.message
    } finally {
      if (seq === mySeq) {
        myLoading.value = false
      }
    }
  }

  /** 提交完整替换的个人致谢展示设置，并在成功后立即刷新公开致谢名单。 */
  const saveMyAcknowledgment = async (overrideVisibility?: SponsorAcknowledgmentVisibility): Promise<boolean> => {
    if (!isVerifiedAccount.value || mySaving.value) return false
    const targetVisibility = overrideVisibility ?? draftVisibility.value
    if (overrideVisibility) {
      draftVisibility.value = overrideVisibility
    }
    if (targetVisibility === 'named' && localValidationError.value) {
      myError.value = localValidationError.value
      return false
    }

    const sessionKey = accountSessionKey.value
    mySaving.value = true
    myError.value = ''
    mySaveFeedback.value = ''

    try {
      const canSubmitMessage = Boolean(mySettings.value?.canSetMessage)
      const updated = await sponsorRepository.updateAcknowledgment({
        visibility: targetVisibility,
        displayName: targetVisibility === 'named' ? draftDisplayName.value.trim() : '',
        message: targetVisibility === 'named' && canSubmitMessage ? draftMessage.value.trim() : '',
      })
      if (sessionKey !== accountSessionKey.value) return false
      syncDraftFromSettings(updated)
      if (updated.visibility === 'hidden') {
        mySaveFeedback.value = '已撤回公开展示，你的信息已从致谢名单中移除。'
      } else if (updated.visibility === 'anonymous') {
        mySaveFeedback.value = '已保存为匿名致谢，公开名单已同步更新。'
      } else {
        mySaveFeedback.value = '已保存署名致谢设置，公开名单已同步更新。'
      }
      return true
    } catch (error) {
      if (sessionKey !== accountSessionKey.value) return false
      const err = error instanceof SponsorError ? error : new SponsorError('requestFailed', '保存致谢设置失败，请稍后重试。')
      if (isCancelledError(error) || err.reason === 'stale' || err.reason === 'canceled') return false
      // 保存失败时保留草稿文本，便于用户直接修改后重新提交
      myError.value = err.message
      return false
    } finally {
      if (sessionKey === accountSessionKey.value) mySaving.value = false
    }
  }

  const refreshAll = async (): Promise<void> => {
    const tasks: Promise<unknown>[] = [loadPublicAcknowledgments('refresh')]
    if (isVerifiedAccount.value) {
      tasks.push(loadMyAcknowledgment())
    }
    await Promise.all(tasks)
  }

  const openLoginDialog = (): void => {
    requestOpenAccountModal()
  }

  const retryAccountVerify = async (): Promise<void> => {
    const result = await refreshAccountSession({force: true, reason: 'credits-page'})
    if (result.status !== 'authenticated') {
      requestOpenAccountModal()
    }
  }

  // =============== 生命周期与会话/服务器联动 ===============
  onMounted(() => {
    void loadPublicAcknowledgments('initial')
    if (isVerifiedAccount.value) {
      void loadMyAcknowledgment()
    }
  })

  watch(accountSessionKey, (nextKey, prevKey) => {
    if (nextKey === prevKey) return
    mySeq += 1
    myLoading.value = false
    mySaving.value = false
    myError.value = ''
    mySaveFeedback.value = ''
    draftVisibility.value = 'hidden'
    draftDisplayName.value = ''
    draftMessage.value = ''
    if (nextKey) {
      void loadMyAcknowledgment()
    }
  })

  watch(serverEffectiveAddress, (nextAddr, prevAddr) => {
    if (nextAddr === prevAddr) return
    loadingMore.value = false
    currentPage.value = 0
    void loadPublicAcknowledgments('initial')
  })

  return {
    groups,
    totalSponsors,
    loadedSponsorsCount,
    hasMoreSponsors,
    asOf,
    listLoading,
    listRefreshing,
    loadingMore,
    listError,
    listErrorReason,
    mySettings,
    myLoading,
    mySaving,
    myError,
    mySaveFeedback,
    draftVisibility,
    draftDisplayName,
    draftMessage,
    displayNameRunes,
    messageRunes,
    localValidationError,
    hasPendingDraftChange,
    isVerifiedAccount,
    needsPasswordChange,
    isAccountOffline,
    loadPublicAcknowledgments,
    loadMoreSponsors,
    loadMyAcknowledgment,
    saveMyAcknowledgment,
    refreshAll,
    openLoginDialog,
    retryAccountVerify,
  }
}
