import {isCancelledError} from '@tanstack/vue-query'
import {computed, onBeforeUnmount, onMounted, ref, watch, type Ref} from 'vue'
import {
  accountIsAuthenticated,
  accountSessionKey,
  accountSessionStatus,
  refreshAccountSession,
  requestOpenAccountModal,
  verifiedAccountSession,
} from '../../pages/services/account'
import {serverEffectiveAddress} from '../../pages/services/server'
import {
  createSponsorCheckout,
  SponsorError,
} from '../../services/sponsor'
import {sponsorRepository} from '../../services/sponsor-repository'
import type {
  SponsorActiveCheckout,
  SponsorCatalogLevel,
  SponsorMembershipState,
  SponsorPendingGuestSelection,
  SponsorSelection,
  SponsorVerification,
} from '../../types/sponsor'

// =============== 赞助卡片状态编排与回流刷新 ===============
// 说明：集中维护游客匿名实时档位目录、已登录态权益快照与档位核对、方案选择、防重复跳链、
//       浏览器回流定时补查及订单认领冷却状态。
// 使用：由 components/system/about/sponsor-popover.vue 调用，接收浮卡显隐状态与外链打开回调。
// 边界：账号切换或浮卡关闭时自动取消回流补查定时器；游客选档在登录后会按 verify 结果重新核对价格与在售状态。

interface SponsorBaselineSnapshot {
  readonly state: SponsorMembershipState
  readonly level: number
  readonly accumulatedCents: number
  readonly bound: boolean
}

const OUT_TRADE_NO_PATTERN = /^[A-Za-z0-9_-]{1,64}$/
const RETURN_POLL_DELAYS_MS = [3_000, 10_000, 30_000] as const

/** 将人民币整数分格式化为展示金额（如 1200 -> ¥12，888 -> ¥8.88）。 */
export function formatSponsorCents(cents: number): string {
  const safe = Number.isFinite(cents) ? Math.max(0, Math.round(cents)) : 0
  if (safe % 100 === 0) {
    return `¥${safe / 100}`
  }
  return `¥${(safe / 100).toFixed(2)}`
}

export function useSponsorCard(options: {
  readonly isOpen: Ref<boolean>
  readonly onOpenUrl: (url: string) => void
}) {
  // =============== 核心数据与加载态 ===============
  const catalogQuery = sponsorRepository.catalog.use(() => true, () => false)
  const guestCatalog = computed(() => catalogQuery.data.value ?? null)
  const catalogLoading = ref(false)
  const catalogRefreshing = ref(false)
  const catalogError = ref('')
  const catalogErrorReason = ref('')

  const verificationQuery = sponsorRepository.verification.use(() => true, () => false)
  const verification = computed(() => verificationQuery.data.value ?? null)
  const loading = ref(false)
  const refreshing = ref(false)
  const loadError = ref('')
  const loadErrorReason = ref('')

  // =============== 方案选择、游客续接与建链状态 ===============
  const selectedOption = ref<SponsorSelection>('custom')
  const selectionInitialized = ref(false)
  const pendingGuestSelection = ref<SponsorPendingGuestSelection | null>(null)
  const selectionNotice = ref('')
  const selectionNoticeTone = ref<'info' | 'warning'>('info')

  const checkingOut = ref(false)
  const checkoutError = ref('')
  const activeCheckout = ref<SponsorActiveCheckout | null>(null)
  const awaitingPaymentReturn = ref(false)
  const paymentFeedback = ref('')
  const membershipUpdated = ref(false)

  // =============== 手动订单认领状态 ===============
  const claimExpanded = ref(false)
  const claimOrderNo = ref('')
  const claiming = ref(false)
  const claimError = ref('')
  const claimNotice = ref('')
  const claimCooldownSeconds = ref(0)

  let catalogSequence = 0
  let verifySequence = 0
  let checkoutBaseline: SponsorBaselineSnapshot | null = null
  let returnTimers: number[] = []
  let cooldownTimer: number | null = null
  let lastFocusTriggerAt = 0

  // =============== 派生状态 ===============
  const isVerifiedAccount = computed(() => Boolean(verifiedAccountSession.value && accountSessionKey.value))
  const needsPasswordChange = computed(() => accountSessionStatus.value === 'passwordRequired')
  const isAccountOffline = computed(() => (
    accountIsAuthenticated.value && !isVerifiedAccount.value && !needsPasswordChange.value
  ))

  const levels = computed<readonly SponsorCatalogLevel[]>(() => (
    isVerifiedAccount.value
      ? (verification.value?.levels ?? [])
      : (guestCatalog.value?.levels ?? [])
  ))
  const hasLevelsData = computed(() => (
    isVerifiedAccount.value ? verification.value !== null : guestCatalog.value !== null
  ))
  const isBusyLoading = computed(() => (
    isVerifiedAccount.value ? loading.value : catalogLoading.value
  ))
  const isBusyRefreshing = computed(() => (
    isVerifiedAccount.value ? refreshing.value : catalogRefreshing.value
  ))

  const membership = computed(() => verification.value?.membership ?? null)
  const binding = computed(() => verification.value?.binding ?? null)

  const selectedLevel = computed<SponsorCatalogLevel | null>(() => {
    if (typeof selectedOption.value !== 'number') return null
    return levels.value.find(item => item.level === selectedOption.value && item.hasPlanId) ?? null
  })

  /** 当前是否可复用同账号、同方案、未过期的一次性跳链重新打开付款页 */
  const canReopenActiveCheckout = computed(() => {
    const record = activeCheckout.value
    if (!record || !record.checkoutUrl) return false
    if (record.sessionKey !== accountSessionKey.value) return false
    if (record.selection !== selectedOption.value) return false
    const expireMs = Date.parse(record.expireAt)
    return Number.isFinite(expireMs) ? Date.now() < expireMs - 10_000 : true
  })

  /** 下一档升级差额（分）；无下一档目标时返回 null，差额下限为 0 */
  const nextTierGapCents = computed<number | null>(() => {
    const m = membership.value
    if (!m || m.nextLevelCents === null) return null
    return Math.max(m.nextLevelCents - m.accumulatedCents, 0)
  })

  /** 顶部 2px 能量进度条填充比例 */
  const progressMeterRatio = computed(() => {
    if (!isVerifiedAccount.value) return guestCatalog.value ? 0.36 : 0.22
    const m = membership.value
    if (!m) return 0.16
    if (m.isActive && m.nextLevelCents === null) return 1
    if (m.nextLevelCents !== null && m.nextLevelCents > 0) {
      return Math.max(0.08, Math.min(1, m.accumulatedCents / m.nextLevelCents))
    }
    return m.isActive ? 1 : 0.14
  })

  // =============== 定时器与基准快照管理 ===============
  const clearReturnTimers = (): void => {
    for (const timerId of returnTimers) {
      window.clearTimeout(timerId)
    }
    returnTimers = []
  }

  const clearCooldownTimer = (): void => {
    if (cooldownTimer !== null) {
      window.clearInterval(cooldownTimer)
      cooldownTimer = null
    }
  }

  const startClaimCooldown = (seconds: number): void => {
    clearCooldownTimer()
    const normalized = Math.max(0, Math.ceil(seconds))
    claimCooldownSeconds.value = normalized
    if (normalized <= 0) return
    cooldownTimer = window.setInterval(() => {
      if (claimCooldownSeconds.value <= 1) {
        claimCooldownSeconds.value = 0
        clearCooldownTimer()
        return
      }
      claimCooldownSeconds.value -= 1
    }, 1000)
  }

  const captureBaseline = (data: SponsorVerification | null): SponsorBaselineSnapshot | null => {
    if (!data) return null
    return {
      state: data.membership.state,
      level: data.membership.level,
      accumulatedCents: data.membership.accumulatedCents,
      bound: data.binding.bound,
    }
  }

  const hasVerifiedUpgrade = (baseline: SponsorBaselineSnapshot | null, next: SponsorVerification): boolean => {
    if (!baseline) return false
    return (
      next.membership.accumulatedCents > baseline.accumulatedCents
      || next.membership.level !== baseline.level
      || next.membership.state !== baseline.state
      || (!baseline.bound && next.binding.bound)
    )
  }

  const reconcileSelection = (nextLevels: readonly SponsorCatalogLevel[]): void => {
    const selectableLevels = nextLevels.filter(item => item.hasPlanId)
    if (!selectionInitialized.value) {
      selectedOption.value = selectableLevels.length > 0 ? selectableLevels[0].level : 'custom'
      selectionInitialized.value = true
      return
    }
    if (typeof selectedOption.value === 'number') {
      const stillAvailable = selectableLevels.some(item => item.level === selectedOption.value)
      if (stillAvailable) return
      selectedOption.value = selectableLevels.length > 0 ? selectableLevels[0].level : 'custom'
    }
  }

  // 说明：游客选中档位后完成登录，按 verify 最新目录核对档位在售状态与价格是否变动。
  const applyPendingGuestSelection = (data: SponsorVerification): void => {
    const pending = pendingGuestSelection.value
    if (!pending) return
    pendingGuestSelection.value = null

    if (pending.selection === 'custom') {
      selectedOption.value = 'custom'
      selectionInitialized.value = true
      selectionNoticeTone.value = 'info'
      selectionNotice.value = '账号已登录，点击右下角即可自选金额前往爱发电赞助。'
      return
    }

    const matched = data.levels.find(item => item.level === pending.selection && item.hasPlanId)
    if (!matched) {
      const firstSelectable = data.levels.find(item => item.hasPlanId)
      selectedOption.value = firstSelectable ? firstSelectable.level : 'custom'
      selectionInitialized.value = true
      selectionNoticeTone.value = 'warning'
      selectionNotice.value = `刚才选择的方案「${pending.expectedName || `方案 ${pending.selection}`}」已下架或调整，请重新确认赞助方案。`
      return
    }

    selectedOption.value = matched.level
    selectionInitialized.value = true
    if (typeof pending.expectedMinAmountCents === 'number' && matched.minAmountCents !== pending.expectedMinAmountCents) {
      selectionNoticeTone.value = 'warning'
      selectionNotice.value = `所选方案「${matched.name || `方案 ${matched.level}`}」价格已更新为 ${formatSponsorCents(matched.minAmountCents)}，请核对后点击前往赞助。`
      return
    }

    selectionNoticeTone.value = 'info'
    selectionNotice.value = `已登录并保留所选方案「${matched.name || `方案 ${matched.level}`}（${formatSponsorCents(matched.minAmountCents)}）」，点击右下角即可前往爱发电。`
  }

  const applyVerification = (data: SponsorVerification): void => {
    if (pendingGuestSelection.value) {
      applyPendingGuestSelection(data)
    } else {
      reconcileSelection(data.levels)
    }
    loadError.value = ''
    loadErrorReason.value = ''

    if (awaitingPaymentReturn.value && hasVerifiedUpgrade(checkoutBaseline, data)) {
      awaitingPaymentReturn.value = false
      checkoutBaseline = null
      clearReturnTimers()
      membershipUpdated.value = true
      paymentFeedback.value = data.membership.isActive
        ? `赞助权益已更新（${data.membership.levelName || `Lv.${data.membership.level}`}）`
        : '已同步到最新赞助记录'
    }
  }

  const resetVerifiedState = (options?: {preservePendingGuest?: boolean}): void => {
    verifySequence += 1
    clearReturnTimers()
    clearCooldownTimer()
    loading.value = false
    refreshing.value = false
    loadError.value = ''
    loadErrorReason.value = ''
    if (!options?.preservePendingGuest) {
      pendingGuestSelection.value = null
      selectedOption.value = 'custom'
      selectionInitialized.value = false
    }
    selectionNotice.value = ''
    checkingOut.value = false
    checkoutError.value = ''
    activeCheckout.value = null
    awaitingPaymentReturn.value = false
    paymentFeedback.value = ''
    membershipUpdated.value = false
    checkoutBaseline = null
    claimExpanded.value = false
    claimOrderNo.value = ''
    claiming.value = false
    claimError.value = ''
    claimNotice.value = ''
    claimCooldownSeconds.value = 0
  }

  const resetGuestCatalog = (): void => {
    catalogSequence += 1
    catalogLoading.value = false
    catalogRefreshing.value = false
    catalogError.value = ''
    catalogErrorReason.value = ''
  }

  // =============== 核心业务动作 ===============
  /** 游客或未验证状态下匿名拉取实时赞助档位目录。 */
  const loadGuestCatalog = async (mode: 'initial' | 'refresh' = 'initial'): Promise<boolean> => {
    const seq = ++catalogSequence
    const serverAddr = serverEffectiveAddress.value

    if (mode === 'initial' && !guestCatalog.value) {
      catalogLoading.value = true
    } else {
      catalogRefreshing.value = true
    }
    catalogError.value = ''
    catalogErrorReason.value = ''

    try {
      const data = await sponsorRepository.catalog.load(true, mode === 'refresh')
      if (seq !== catalogSequence || serverAddr !== serverEffectiveAddress.value || isVerifiedAccount.value) {
        return false
      }
      reconcileSelection(data.levels)
      return true
    } catch (error) {
      if (seq !== catalogSequence || serverAddr !== serverEffectiveAddress.value || isVerifiedAccount.value) {
        return false
      }
      const err = error instanceof SponsorError ? error : new SponsorError('requestFailed', '暂未获取到实时赞助档位，请稍后重试。')
      catalogError.value = err.message
      catalogErrorReason.value = err.reason
      return false
    } finally {
      if (seq === catalogSequence) {
        catalogLoading.value = false
        catalogRefreshing.value = false
      }
    }
  }

  /** 向服务端实时读取当前已验证账号的赞助权益与启用档位目录。 */
  const loadSponsorData = async (mode: 'initial' | 'refresh' | 'poll' = 'initial'): Promise<boolean> => {
    if (!isVerifiedAccount.value) {
      if (mode === 'poll') return false
      return loadGuestCatalog(mode)
    }
    const currentKey = accountSessionKey.value
    const seq = ++verifySequence

    if (mode === 'initial' && !verification.value) {
      loading.value = true
    } else {
      refreshing.value = true
    }
    if (mode !== 'poll') {
      loadError.value = ''
      loadErrorReason.value = ''
    }

    try {
      const data = await sponsorRepository.verification.load(true, true)
      if (seq !== verifySequence || currentKey !== accountSessionKey.value) return false
      return Boolean(data)
    } catch (error) {
      if (seq !== verifySequence || currentKey !== accountSessionKey.value) return false
      const err = error instanceof SponsorError ? error : new SponsorError('requestFailed', '读取赞助信息失败，请稍后重试。')
      if (isCancelledError(error) || err.reason === 'stale' || err.reason === 'canceled') return false
      if (mode !== 'poll' || !verification.value) {
        loadError.value = err.message
        loadErrorReason.value = err.reason
      }
      return false
    } finally {
      if (seq === verifySequence) {
        loading.value = false
        refreshing.value = false
      }
    }
  }

  /** 选择固定档或自选金额（游客态和已登录态通用）。 */
  const selectOption = (selection: SponsorSelection): void => {
    if (typeof selection === 'number') {
      const target = levels.value.find(item => item.level === selection)
      if (!target || !target.hasPlanId) return
    }
    selectedOption.value = selection
    selectionInitialized.value = true
    checkoutError.value = ''
    selectionNotice.value = ''
  }

  /** 游客态点击赞助主按钮：记录当前选档并唤起登录或账号重验，成功后自动核对续接。 */
  const continueGuestToLogin = async (): Promise<void> => {
    const levelObj = selectedLevel.value
    pendingGuestSelection.value = levelObj
      ? {
          selection: levelObj.level,
          expectedMinAmountCents: levelObj.minAmountCents,
          expectedName: levelObj.name,
        }
      : {selection: 'custom'}

    if (isAccountOffline.value && !needsPasswordChange.value) {
      const result = await refreshAccountSession({force: true, reason: 'sponsor-card'})
      if (result.status !== 'authenticated') {
        requestOpenAccountModal()
      }
      return
    }
    requestOpenAccountModal()
  }

  /** 为当前选中方案生成爱发电收银台链接并在系统浏览器中打开。 */
  const submitCheckout = async (): Promise<void> => {
    if (!isVerifiedAccount.value) {
      await continueGuestToLogin()
      return
    }
    if (checkingOut.value) return
    const currentKey = accountSessionKey.value
    const currentSelection = selectedOption.value
    const fixedLevel = typeof currentSelection === 'number'
      ? levels.value.find(item => item.level === currentSelection && item.hasPlanId)
      : null

    if (typeof currentSelection === 'number' && !fixedLevel) {
      checkoutError.value = '当前所选赞助方案不可用，正在刷新目录。'
      await loadSponsorData('refresh')
      return
    }

    checkingOut.value = true
    checkoutError.value = ''
    selectionNotice.value = ''
    membershipUpdated.value = false
    const baseline = captureBaseline(verification.value)

    try {
      const result = fixedLevel
        ? await createSponsorCheckout({level: fixedLevel.level})
        : await createSponsorCheckout()

      if (currentKey !== accountSessionKey.value) return
      activeCheckout.value = {
        sessionKey: currentKey,
        selection: currentSelection,
        checkoutUrl: result.checkoutUrl,
        customOrderId: result.customOrderId,
        expireAt: result.expireAt,
      }
      checkoutBaseline = baseline
      awaitingPaymentReturn.value = true
      paymentFeedback.value = '已在浏览器打开爱发电付款页，完成支付后回到盒子将自动刷新权益。'
      options.onOpenUrl(result.checkoutUrl)
    } catch (error) {
      if (currentKey !== accountSessionKey.value) return
      const err = error instanceof SponsorError ? error : new SponsorError('requestFailed', '生成赞助链接失败，请稍后重试。')
      if (isCancelledError(error) || err.reason === 'stale' || err.reason === 'canceled') return
      checkoutError.value = err.message
      if (fixedLevel && err.reason === 'businessFailed') {
        void loadSponsorData('refresh')
      }
    } finally {
      checkingOut.value = false
    }
  }

  /** 复用当前有效期内已创建的爱发电跳链再次打开系统浏览器，避免重复生成关联标识。 */
  const reopenActiveCheckout = (): void => {
    if (!canReopenActiveCheckout.value || !activeCheckout.value) return
    checkoutError.value = ''
    if (!awaitingPaymentReturn.value) {
      checkoutBaseline = captureBaseline(verification.value)
      awaitingPaymentReturn.value = true
    }
    paymentFeedback.value = '已重新打开刚才生成的爱发电付款页，支付完成后回到此处将自动刷新权益。'
    options.onOpenUrl(activeCheckout.value.checkoutUrl)
  }

  /** 用户主动提交爱发电成功订单号认领绑定。 */
  const submitClaim = async (): Promise<void> => {
    if (claiming.value || claimCooldownSeconds.value > 0 || !isVerifiedAccount.value) return
    const trimmed = claimOrderNo.value.trim()
    if (!OUT_TRADE_NO_PATTERN.test(trimmed)) {
      claimError.value = '请输入 1–64 位爱发电成功订单号（仅支持字母、数字、- 和 _），请勿填写关联标识。'
      return
    }

    const currentKey = accountSessionKey.value
    claiming.value = true
    claimError.value = ''
    claimNotice.value = ''
    const baseline = captureBaseline(verification.value)

    try {
      const updated = await sponsorRepository.claim(trimmed)
      if (currentKey !== accountSessionKey.value) return
      checkoutBaseline = baseline
      awaitingPaymentReturn.value = false
      clearReturnTimers()
      claimOrderNo.value = ''
      membershipUpdated.value = updated.membership.isActive
      claimNotice.value = updated.membership.isActive
        ? `认领成功，当前永久权益：${updated.membership.levelName || `Lv.${updated.membership.level}`}`
        : '订单已认领并绑定当前账号，累计实付暂未达到首档生效门槛。'
    } catch (error) {
      if (currentKey !== accountSessionKey.value) return
      const err = error instanceof SponsorError ? error : new SponsorError('requestFailed', '订单认领失败，请稍后重试。')
      if (isCancelledError(error) || err.reason === 'stale' || err.reason === 'canceled') return
      claimError.value = err.message
      if (err.reason === 'rateLimited' && err.retryAfterSeconds > 0) {
        startClaimCooldown(err.retryAfterSeconds)
      }
    } finally {
      claiming.value = false
    }
  }

  const toggleClaimPanel = (): void => {
    claimExpanded.value = !claimExpanded.value
    claimError.value = ''
  }

  const openLoginDialog = (): void => {
    requestOpenAccountModal()
  }

  // =============== 浏览器回流定时补查 ===============
  const scheduleReturnRefresh = (): void => {
    if (!options.isOpen.value || !isVerifiedAccount.value || !awaitingPaymentReturn.value) return
    clearReturnTimers()
    void loadSponsorData('poll')
    for (const delay of RETURN_POLL_DELAYS_MS) {
      const timerId = window.setTimeout(() => {
        if (!options.isOpen.value || !isVerifiedAccount.value || !awaitingPaymentReturn.value) {
          clearReturnTimers()
          return
        }
        void loadSponsorData('poll')
      }, delay)
      returnTimers.push(timerId)
    }
  }

  const handleWindowFocus = (): void => {
    if (!options.isOpen.value || !isVerifiedAccount.value) return
    const now = Date.now()
    if (now - lastFocusTriggerAt < 1200) return
    lastFocusTriggerAt = now
    if (awaitingPaymentReturn.value) {
      scheduleReturnRefresh()
    } else if (verification.value) {
      void loadSponsorData('poll')
    }
  }

  const handleVisibilityChange = (): void => {
    if (document.visibilityState === 'visible') {
      handleWindowFocus()
    }
  }

  // =============== 生命周期与会话/服务器联动 ===============
  watch([verification, options.isOpen], ([data, open]) => {
    if (data && open) applyVerification(data)
  }, {immediate: true})

  watch(options.isOpen, (open) => {
    if (open) {
      checkoutError.value = ''
      if (isVerifiedAccount.value) {
        void loadSponsorData(verification.value ? 'refresh' : 'initial')
      } else {
        void loadGuestCatalog(guestCatalog.value ? 'refresh' : 'initial')
      }
    } else {
      clearReturnTimers()
    }
  }, {immediate: true})

  watch(accountSessionKey, (nextKey, prevKey) => {
    if (nextKey === prevKey) return
    const fromGuestToLoggedIn = !prevKey && Boolean(nextKey)
    resetVerifiedState({preservePendingGuest: fromGuestToLoggedIn})
    if (nextKey && options.isOpen.value) {
      void loadSponsorData('initial')
    } else if (!nextKey && options.isOpen.value) {
      void loadGuestCatalog(guestCatalog.value ? 'refresh' : 'initial')
    }
  })

  watch(serverEffectiveAddress, (nextAddr, prevAddr) => {
    if (nextAddr === prevAddr) return
    resetGuestCatalog()
    pendingGuestSelection.value = null
    if (!isVerifiedAccount.value) {
      selectionInitialized.value = false
      selectedOption.value = 'custom'
      if (options.isOpen.value) {
        void loadGuestCatalog('initial')
      }
    }
  })

  onMounted(() => {
    window.addEventListener('focus', handleWindowFocus)
    document.addEventListener('visibilitychange', handleVisibilityChange)
  })

  onBeforeUnmount(() => {
    clearReturnTimers()
    clearCooldownTimer()
    window.removeEventListener('focus', handleWindowFocus)
    document.removeEventListener('visibilitychange', handleVisibilityChange)
  })

  return {
    guestCatalog,
    catalogError,
    catalogErrorReason,
    verification,
    levels,
    hasLevelsData,
    membership,
    binding,
    loading: isBusyLoading,
    refreshing: isBusyRefreshing,
    loadError,
    loadErrorReason,
    isVerifiedAccount,
    needsPasswordChange,
    isAccountOffline,
    selectedOption,
    selectedLevel,
    selectionNotice,
    selectionNoticeTone,
    checkingOut,
    checkoutError,
    activeCheckout,
    canReopenActiveCheckout,
    awaitingPaymentReturn,
    paymentFeedback,
    membershipUpdated,
    nextTierGapCents,
    progressMeterRatio,
    claimExpanded,
    claimOrderNo,
    claiming,
    claimError,
    claimNotice,
    claimCooldownSeconds,
    loadSponsorData,
    selectOption,
    submitCheckout,
    reopenActiveCheckout,
    submitClaim,
    toggleClaimPanel,
    openLoginDialog,
  }
}
