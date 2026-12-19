<script setup lang="ts">
import {ArrowRight, Camera, Eye, EyeOff, KeyRound, LockKeyhole, LogOut, Mail, PencilLine, Phone, RefreshCw, ShieldCheck, UserRound, X} from '@lucide/vue'
import {computed, nextTick, onBeforeUnmount, reactive, ref, watch} from 'vue'
import {useMessage} from 'naive-ui'
import AvatarCropperModal from '../common/avatar-cropper-modal.vue'
import {usePreloadedAvatar} from '../../composables/usePreloadedAvatar'
import {
  AccountApiError,
  accountAutoLoginInProgress,
  accountAvatarUploading,
  accountIsAuthenticated,
  accountIsSyncing,
  accountLastError,
  accountModalRequestCount,
  accountNeedsPasswordChange,
  accountSessionKey,
  accountSessionReady,
  accountSessionStatus,
  accountUser,
  accountVerifiedEmail,
  bindAccountEmail,
  bootstrapAccountSession,
  changeAccountPassword,
  consumeAccountModalTarget,
  fetchCaptcha,
  loginAccount,
  logoutAccount,
  normalizeAccountEmail,
  refreshAccountSession,
  registerAccount,
  resetAccountPassword,
  resolveAvatarUrl,
  sendBindEmailCode,
  sendEmailCode,
  updateSelfInfo,
  uploadAccountAvatar,
  type CaptchaInfo,
} from '../../pages/services/account'
import {loadServerAddress, serverAddressReady, serverEffectiveAddress} from '../../pages/services/server'
import {useCropImagePicker} from '../../composables/useCropImagePicker'

interface AccountModalProps {
  readonly open: boolean
}

type AccountModalMode = 'login' | 'register' | 'resetPassword' | 'changePassword' | 'editProfile' | 'bindEmail'
type EmailCooldownScope = 'register' | 'reset' | 'bindEmail'

const props = defineProps<AccountModalProps>()
const emit = defineEmits<{close: []}>()
const message = useMessage()
const mode = ref<AccountModalMode>('login')
const username = ref('')
const password = ref('')
const confirmPassword = ref('')
const newPassword = ref('')
const emailInput = ref('')
const emailCode = ref('')
const emailCodeSentHint = ref('')
const emailPrefilledFromLegacy = ref(false)
const captchaValue = ref('')
const captchaInfo = ref<CaptchaInfo | null>(null)
const isSubmitting = ref(false)
const isRefreshingCaptcha = ref(false)
const showPassword = ref(false)
const firstField = ref<HTMLInputElement | null>(null)
const modalCard = ref<HTMLElement | null>(null)
let previousFocus: HTMLElement | null = null
const bindEmailReturnMode = ref<'login' | 'editProfile'>('login')
const pendingBindEmailTarget = ref(false)
// 代次限制响应更新当前视图，在途锁保留到对应请求完成。
let emailCodeRequestSeq = 0
let captchaRequestSeq = 0
let submitRequestSeq = 0
let signingOutAfterPasswordChange = false
let serverRevision = 0
let disposed = false

const isAuthenticated = accountIsAuthenticated
const user = accountUser
const verifiedEmail = accountVerifiedEmail
// 历史未验证资料邮箱：仅作为首次绑定邮箱时的输入提示，不可用于找回密码或充当已绑定状态。
const legacyUnverifiedEmail = computed(() => {
  if (verifiedEmail.value) return ''
  return user.value?.email?.trim() ?? ''
})
// 已登录时登录/注册/重置视图均回落为账号概览；改密、编辑资料与首次绑定邮箱是从账号信息进入的子视图。
const isShowingProfile = computed(() => (
  isAuthenticated.value && (mode.value === 'login' || mode.value === 'register' || mode.value === 'resetPassword')
))
// 匿名注册和重置密码的发码阶段始终强制图形验证码（忽略 openCaptcha）；登录仍按 openCaptcha 开关控制。
const requiresCaptcha = computed(() => (
  !isAuthenticated.value && (
    mode.value === 'register'
    || mode.value === 'resetPassword'
    || (mode.value === 'login' && (!captchaInfo.value || captchaInfo.value.openCaptcha))
  )
))
const isRegisterLayout = computed(() => !isShowingProfile.value && mode.value === 'register')
const isDenseAuthForm = computed(() => !isShowingProfile.value && (mode.value === 'register' || mode.value === 'resetPassword'))
const formTransitionName = computed(() => mode.value === 'login' ? 'account-form-backward' : 'account-form-forward')
const viewTransitionName = computed(() => mode.value === 'editProfile' ? 'account-edit-open' : 'account-edit-return')
const titleId = computed(() => (
  isShowingProfile.value
    ? 'account-profile-title'
    : mode.value === 'login'
      ? 'account-login-title'
      : mode.value === 'register'
        ? 'account-register-title'
        : mode.value === 'resetPassword'
          ? 'account-reset-title'
          : mode.value === 'bindEmail'
            ? 'account-bind-email-title'
            : mode.value === 'changePassword'
              ? 'account-password-title'
              : 'account-edit-title'
))
const displayName = computed(() => user.value?.nickName || user.value?.userName || '')
// 自愿改密可返回账号信息；登录后被要求强制改密时不提供返回入口
const canLeavePasswordChange = computed(() => isAuthenticated.value && !accountNeedsPasswordChange.value)
// 改密校验“不含用户名”时，恢复会话后登录输入框为空，改用当前用户的登录名
const passwordAccountName = computed(() => username.value.trim() || user.value?.userName || '')

// =============== 邮箱发码倒计时与敏感草稿清理 ===============
// 说明：在途锁和冷却以服务器、用途、归一化邮箱和绑定会话隔离。换邮箱时保留原请求的锁。
const cooldownDeadlines = reactive<Record<string, number>>({})
const inFlightEmailCodes = reactive(new Set<string>())
const cooldownNow = ref(Date.now())
let cooldownTimer: ReturnType<typeof setInterval> | null = null

const pruneExpiredCooldowns = (now: number): boolean => {
  let hasActive = false
  for (const key of Object.keys(cooldownDeadlines)) {
    if (cooldownDeadlines[key] <= now) {
      delete cooldownDeadlines[key]
    } else {
      hasActive = true
    }
  }
  return hasActive
}

const stopCooldownTimer = (): void => {
  if (cooldownTimer !== null) {
    clearInterval(cooldownTimer)
    cooldownTimer = null
  }
}

const syncCooldownTimer = (): void => {
  const now = Date.now()
  cooldownNow.value = now
  if (!pruneExpiredCooldowns(now)) {
    stopCooldownTimer()
    return
  }
  if (cooldownTimer === null) {
    cooldownTimer = setInterval(() => {
      const current = Date.now()
      cooldownNow.value = current
      if (!pruneExpiredCooldowns(current)) {
        stopCooldownTimer()
      }
    }, 500)
  }
}

const startEmailCooldown = (key: string, seconds: number): void => {
  const deadline = Date.now() + Math.max(1, Math.ceil(seconds)) * 1000
  cooldownDeadlines[key] = Math.max(cooldownDeadlines[key] ?? 0, deadline)
  syncCooldownTimer()
}

const activeEmailCooldownScope = computed<EmailCooldownScope | null>(() => {
  if (mode.value === 'register') return 'register'
  if (mode.value === 'resetPassword') return 'reset'
  if (mode.value === 'bindEmail') return 'bindEmail'
  return null
})

const normalizedEmailInput = computed(() => normalizeAccountEmail(emailInput.value))
const activeEmailKey = computed(() => {
  const scope = activeEmailCooldownScope.value
  const email = normalizedEmailInput.value
  if (!scope || !email) return ''
  const bindingSession = scope === 'bindEmail' ? accountSessionKey.value : ''
  if (scope === 'bindEmail' ? !bindingSession : isAuthenticated.value) return ''
  return JSON.stringify([serverEffectiveAddress.value, scope, email, bindingSession])
})
const isSendingEmailCode = computed(() => inFlightEmailCodes.has(activeEmailKey.value))

const activeEmailCooldownSeconds = computed(() => {
  const deadline = cooldownDeadlines[activeEmailKey.value] ?? 0
  return Math.max(0, Math.ceil((deadline - cooldownNow.value) / 1000))
})

const formatDurationText = (seconds: number): string => {
  const safe = Math.max(1, Math.round(seconds))
  return safe % 60 === 0 ? `${safe / 60} 分钟` : `${safe} 秒`
}

// 换邮箱时清除旧验证码和提示，原请求仍可为有效服务器及会话记录冷却。
watch(normalizedEmailInput, (next, prev) => {
  if (next === prev || !activeEmailCooldownScope.value) return
  emailCodeRequestSeq += 1
  emailCode.value = ''
  emailCodeSentHint.value = ''
  if (emailPrefilledFromLegacy.value && next !== normalizeAccountEmail(legacyUnverifiedEmail.value)) {
    emailPrefilledFromLegacy.value = false
  }
})

// 清理临时敏感输入与旧发码提示，保留本次提交的收尾回调。
const clearSensitiveInputs = (): void => {
  emailCodeRequestSeq += 1
  showPassword.value = false
  password.value = ''
  newPassword.value = ''
  confirmPassword.value = ''
  emailCode.value = ''
  emailCodeSentHint.value = ''
  captchaValue.value = ''
}

// 关闭、切服或意外失去账号时作废提交；本人提交造成的资料更新仅清理敏感草稿。
const invalidateSubmission = (): void => { submitRequestSeq += 1 }

const captchaScope = computed(() => {
  if (!props.open || !accountSessionReady.value || isAuthenticated.value) return ''
  if (mode.value !== 'login' && mode.value !== 'register' && mode.value !== 'resetPassword') return ''
  return JSON.stringify([serverEffectiveAddress.value, mode.value])
})
watch(captchaScope, scope => {
  captchaRequestSeq += 1
  captchaInfo.value = null
  captchaValue.value = ''
  isRefreshingCaptcha.value = false
  if (scope) void refreshCaptcha()
}, {immediate: true})

watch(serverEffectiveAddress, () => {
  serverRevision += 1
  invalidateSubmission()
  clearSensitiveInputs()
}, {flush: 'sync'})

// =============== 账号资料 ===============
// 说明：资料编辑仅包含昵称与手机，永不通过 SetSelfInfo 提交邮箱；头像加载失败回退为默认图。
const profileKeys = ['nickName', 'phone'] as const
type ProfileKey = typeof profileKeys[number]
const profileDraft = reactive<Record<ProfileKey, string>>({nickName: '', phone: ''})
const avatarUploadError = ref('')
const avatarCropperOpen = ref(false)
const pendingAvatarFile = ref<File | null>(null)
const isUploadingAvatar = accountAvatarUploading
watch(avatarCropperOpen, (open) => {
  if (!open) pendingAvatarFile.value = null
})
const isLoadingUser = ref(false)
const needsUserRefresh = ref(false)
// 相对头像路径属于账号服务器，不能落到 Wails 本地资源根；先离屏预解码远端头像后再切换，避免登录后短暂空白闪烁。
const avatarSource = computed(() => (
  resolveAvatarUrl(user.value?.headerImg, serverEffectiveAddress.value, serverAddressReady.value)
))
const {
  displayedUrl: renderedAvatarUrl,
  failed: avatarFailed,
  handleRenderError: handleAvatarRenderError,
  markFailed: markAvatarFailed,
  retry: retryAvatarLoad,
} = usePreloadedAvatar(avatarSource, {
  identity: () => user.value?.ID,
})
// 会话在编辑资料、绑定邮箱、改密或打开窗口期间失效（401、切换服务器），平稳回到登录表单并清理敏感输入。
watch(isAuthenticated, (authenticated) => {
  if (!authenticated) {
    avatarUploadError.value = ''
    avatarCropperOpen.value = false
    pendingAvatarFile.value = null
    pendingBindEmailTarget.value = false
    emailPrefilledFromLegacy.value = false
  }
  if (!authenticated && (mode.value === 'editProfile' || mode.value === 'changePassword' || mode.value === 'bindEmail')) {
    if (!signingOutAfterPasswordChange) invalidateSubmission()
    mode.value = 'login'
    clearSensitiveInputs()
    emailInput.value = ''
  }
})
watch(accountSessionKey, (key, previous) => {
  if (!previous || key === previous) return
  avatarCropperOpen.value = false
  if (mode.value !== 'bindEmail') return
  invalidateSubmission()
  clearSensitiveInputs()
  emailInput.value = ''
  emailPrefilledFromLegacy.value = false
  mode.value = accountNeedsPasswordChange.value ? 'changePassword' : 'login'
})
// 受保护接口返回 409/10001 时立即切到改密视图，恢复会话、绑定邮箱和资料编辑共用此入口。
watch(accountNeedsPasswordChange, (required) => {
  if (required && isAuthenticated.value) {
    pendingBindEmailTarget.value = false
    clearSensitiveInputs()
    mode.value = 'changePassword'
  }
})
// 若当前会话已检测到验证邮箱，则禁止停留在首次绑定视图，立即回到账号信息。
watch(verifiedEmail, (bound) => {
  if (bound && mode.value === 'bindEmail') {
    clearSensitiveInputs()
    mode.value = bindEmailReturnMode.value === 'editProfile' ? 'editProfile' : 'login'
  }
})
// 外部直接请求打开首次绑定邮箱时，等待账号资料就绪后自动进入绑定视图。
watch(user, (current) => {
  if (!pendingBindEmailTarget.value || !props.open || !current) return
  pendingBindEmailTarget.value = false
  if (!accountNeedsPasswordChange.value && !verifiedEmail.value) {
    startBindEmail('login')
  }
})
// 品牌区换位动画：切到注册时向左移出、从右侧移入；回到登录时向右移出、从左侧移入。
// 为空表示不播放，弹窗每次打开时重置，避免挂载时重放上一次的换位动画。
const artMotion = ref<'to-login' | 'to-register' | null>(null)
// =============== 电路生长 ===============
// 说明：品牌区固定若干条纵向分带，每条分带同一时间只有一条随机走线；走线按“生长 → 脉冲 → 淡出”
//       播放一个周期，周期结束（animationend）后在同一分带内重新随机生成，不重复固定轨道。
// 边界：时间轴百分比由样式中的 account-circuit-* 关键帧定义，这里只提供周期时长与起始延迟。
interface CircuitTrace {
  readonly id: number
  readonly slot: number
  readonly d: string
  readonly end: readonly [number, number]
  readonly cycle: number
  readonly delay: number
}

const CIRCUIT_SLOT_COUNT = 5
const CIRCUIT_AREA = {top: 70, bottom: 500, startX: -10, maxX: 250}
const circuitRandom = (min: number, max: number): number => min + Math.random() * (max - min)
let circuitSerial = 0

// 生成一条从左侧出发的折线：水平段为主，穿插垂直段与 45° 斜段，终点限制在 maxX 内。
const createCircuitTrace = (slot: number, delay: number): CircuitTrace => {
  const bandHeight = (CIRCUIT_AREA.bottom - CIRCUIT_AREA.top) / CIRCUIT_SLOT_COUNT
  const bandTop = CIRCUIT_AREA.top + slot * bandHeight
  const bandBottom = bandTop + bandHeight
  const points: Array<[number, number]> = [[CIRCUIT_AREA.startX, circuitRandom(bandTop + 8, bandBottom - 8)]]
  const segmentCount = 4 + Math.floor(Math.random() * 3)
  let length = 0
  for (let index = 0; index < segmentCount; index += 1) {
    const [x, y] = points[points.length - 1]
    if (x >= CIRCUIT_AREA.maxX - 12) break
    // 偶数段水平前进；奇数段随机选垂直或 45° 斜段，方向朝分带内较空的一侧
    let nextX = x
    let nextY = y
    if (index % 2 === 0) {
      nextX = Math.min(CIRCUIT_AREA.maxX, x + circuitRandom(36, 96))
    } else {
      const span = circuitRandom(14, 44)
      const direction = Math.random() < (bandBottom - y) / (bandBottom - bandTop) ? 1 : -1
      nextY = Math.min(bandBottom + 12, Math.max(bandTop - 12, y + direction * span))
      if (Math.random() < 0.4) nextX = Math.min(CIRCUIT_AREA.maxX, x + Math.abs(nextY - y))
    }
    if (nextX === x && nextY === y) continue
    length += Math.hypot(nextX - x, nextY - y)
    points.push([nextX, nextY])
  }
  const end = points[points.length - 1]
  circuitSerial += 1
  return {
    id: circuitSerial,
    slot,
    d: points.map(([x, y], index) => `${index === 0 ? 'M' : 'L'} ${x.toFixed(1)} ${y.toFixed(1)}`).join(' '),
    end: [end[0], end[1]],
    // 周期随走线长度增长，使长短走线的生长速度接近
    cycle: 6 + length / 70 + circuitRandom(0, 1.5),
    delay,
  }
}

// 初始走线用负延迟错开相位，弹窗打开时各分带不会同时从零开始生长
const seedCircuitTraces = (): CircuitTrace[] => (
  Array.from({length: CIRCUIT_SLOT_COUNT}, (_, slot) => {
    const trace = createCircuitTrace(slot, 0)
    return {...trace, delay: circuitRandom(-trace.cycle * 0.75, 0.6)}
  })
)
const circuitTraces = ref<CircuitTrace[]>(seedCircuitTraces())
const circuitStyle = (trace: CircuitTrace) => ({
  '--circuit-cycle': `${trace.cycle}s`,
  '--circuit-delay': `${trace.delay}s`,
})
const circuitTipStyle = (trace: CircuitTrace) => ({offsetPath: `path('${trace.d}')`})

// 只响应整条走线的生命周期动画结束，子元素动画的冒泡事件忽略；scoped 样式会给关键帧名追加作用域后缀，故用前缀匹配
const handleCircuitEnd = (event: AnimationEvent, trace: CircuitTrace): void => {
  if (event.target !== event.currentTarget || !event.animationName.startsWith('account-circuit-life')) return
  const next = [...circuitTraces.value]
  next[trace.slot] = createCircuitTrace(trace.slot, circuitRandom(0.3, 2.2))
  circuitTraces.value = next
}

// =============== 弹窗生命周期 ===============
// 说明：管理 Escape 关闭、验证码加载、外部目标子视图消费、首个输入框聚焦和页面滚动锁定。
const handleKeydown = (event: KeyboardEvent): void => {
  const card = modalCard.value
  if (!props.open || !card || avatarCropperOpen.value) return
  if (event.key === 'Escape' && !event.isComposing) {
    event.preventDefault()
    event.stopImmediatePropagation()
    emit('close')
  } else if (event.key === 'Tab') {
    const fields = Array.from(card.querySelectorAll<HTMLElement>('button, input, select, textarea, a[href], [tabindex]'))
      .filter(element => element.tabIndex >= 0 && !element.matches(':disabled') && element.getClientRects().length > 0
        && getComputedStyle(element).visibility === 'visible')
    const current = fields.indexOf(document.activeElement as HTMLElement)
    if (current < 0 || (event.shiftKey ? current === 0 : current === fields.length - 1)) {
      event.preventDefault()
      const nextField = fields[event.shiftKey ? fields.length - 1 : 0] ?? card
      nextField.focus()
    }
  }
}

// 表单之外的账号概览也要接管焦点，使 Escape 和 Tab 保持在当前模态层内。
const focusModal = (): void => { (firstField.value ?? modalCard.value)?.focus({preventScroll: true}) }

const applyExternalModalTarget = (): boolean => {
  const target = consumeAccountModalTarget()
  if (target !== 'bindEmail') return false
  if (!isAuthenticated.value || accountNeedsPasswordChange.value) return false
  if (!user.value) {
    pendingBindEmailTarget.value = true
    return false
  }
  if (verifiedEmail.value) {
    message.info('当前账号已绑定验证邮箱。')
    return false
  }
  startBindEmail('login')
  return true
}

watch(
  [() => props.open, accountModalRequestCount],
  async ([open, reqCount], prev) => {
    const prevOpen = prev?.[0] ?? false
    const prevReqCount = prev?.[1] ?? 0
    if (open && prevOpen) {
      // 弹窗已打开时外部再次请求进入特定子视图（如个人主页点击绑定邮箱），直接消费并切换。
      if (reqCount !== prevReqCount && applyExternalModalTarget()) {
        await nextTick()
        if (props.open) focusModal()
      }
      return
    }
    document.body.classList.toggle('account-modal-open', open)
    if (!open) {
      pendingBindEmailTarget.value = false
      invalidateSubmission()
      clearSensitiveInputs()
      if (!isUploadingAvatar.value) {
        avatarCropperOpen.value = false
        pendingAvatarFile.value = null
      }
      const restoreFocus = previousFocus
      previousFocus = null
      await nextTick()
      if (!props.open && restoreFocus?.isConnected) restoreFocus.focus({preventScroll: true})
      return
    }
    previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null
    // 启动引导可能因后端尚未初始化而超时；打开账号入口时重新启动一次，随后由会话状态决定展示登录或资料。
    if (!accountSessionReady.value) void bootstrapAccountSession()
    void loadServerAddress().catch(() => { markAvatarFailed() })
    artMotion.value = null
    circuitTraces.value = seedCircuitTraces()
    if (accountNeedsPasswordChange.value) mode.value = 'changePassword'
    // 重新打开时先回到账号信息或登录，再消费外部目标子视图（如从个人主页直接进入首次绑定邮箱），避免双 watcher 竞态。
    if (canLeavePasswordChange.value && (mode.value === 'editProfile' || mode.value === 'changePassword' || mode.value === 'bindEmail')) {
      mode.value = 'login'
    }
    if (!isAuthenticated.value && mode.value === 'resetPassword') {
      mode.value = 'login'
    }
    applyExternalModalTarget()
    // 已持有 token 但尚未验证、资料缺失或上次同步离线时，打开账号入口即走统一刷新，不再要求用户额外点击。
    if (isAuthenticated.value && !accountIsSyncing.value && (accountSessionStatus.value !== 'authenticated' || !user.value || needsUserRefresh.value)) {
      void reloadUser()
    }
    await nextTick()
    if (props.open) focusModal()
  },
  {immediate: true},
)

// 品牌区只在未登录的注册模式位于右侧，其余模式（登录、重置密码、改密、首次绑定邮箱、账号信息）位于左侧；仅跨越两侧时播放换位动画
watch(mode, (next, prev) => {
  if (next === 'editProfile' || prev === 'editProfile') {
    artMotion.value = null
    return
  }
  if (isAuthenticated.value) {
    artMotion.value = null
    return
  }
  const wasRight = prev === 'register'
  const isRight = next === 'register'
  if (wasRight !== isRight) {
    artMotion.value = isRight ? 'to-register' : 'to-login'
  }
})

window.addEventListener('keydown', handleKeydown, true)
onBeforeUnmount(() => {
  disposed = true
  captchaRequestSeq += 1
  invalidateSubmission()
  stopCooldownTimer()
  clearSensitiveInputs()
  document.body.classList.remove('account-modal-open')
  window.removeEventListener('keydown', handleKeydown, true)
})

// =============== 模式切换与验证码 ===============
// 说明：登录、注册与重置密码切换时清空密码和验证码草稿并刷新一次性图形验证码。
const toggleMode = (): void => {
  if (isSubmitting.value) return
  mode.value = mode.value === 'login' ? 'register' : 'login'
  clearSensitiveInputs()
  emailPrefilledFromLegacy.value = false
}

const startResetPassword = (): void => {
  if (isSubmitting.value) return
  mode.value = 'resetPassword'
  clearSensitiveInputs()
  emailPrefilledFromLegacy.value = false
}

const backToLogin = (): void => {
  if (isSubmitting.value) return
  mode.value = 'login'
  clearSensitiveInputs()
  emailPrefilledFromLegacy.value = false
}

async function refreshCaptcha(): Promise<void> {
  const scope = captchaScope.value
  if (!scope) return
  const revision = serverRevision
  const request = ++captchaRequestSeq
  const isCurrent = (): boolean => !disposed && request === captchaRequestSeq && scope === captchaScope.value && revision === serverRevision
  isRefreshingCaptcha.value = true
  captchaInfo.value = null
  captchaValue.value = ''
  try {
    const next = await fetchCaptcha()
    if (isCurrent()) captchaInfo.value = next
  } catch (error) {
    if (isCurrent()) message.error(`验证码加载失败：${error instanceof Error ? error.message : String(error)}`)
  } finally {
    if (isCurrent()) isRefreshingCaptcha.value = false
  }
}

const isEmailLocallyValid = (raw: string): boolean => {
  const normalized = normalizeAccountEmail(raw)
  return Boolean(normalized)
    && new TextEncoder().encode(normalized).length <= 254
    && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(normalized)
}

const isEmailCodeLocallyValid = (raw: string): boolean => /^\d{6}$/.test(raw.trim())

// =============== 邮箱验证码发送 ===============
// 说明：统一发送注册、找回和首次绑定验证码，匿名请求独占一次性图形码。
// 边界：回执按原服务器及会话登记冷却，只有当前表单显示提示，找回回执保持中性。
const requestEmailVerificationCode = async (): Promise<void> => {
  const scope = activeEmailCooldownScope.value
  const key = activeEmailKey.value
  if (!scope || !key || inFlightEmailCodes.has(key) || isSubmitting.value || activeEmailCooldownSeconds.value > 0) return

  const normalizedEmail = normalizeAccountEmail(emailInput.value)
  if (!isEmailLocallyValid(normalizedEmail)) {
    message.warning('请输入有效的邮箱地址。')
    return
  }

  const requiresGraphicCaptcha = scope === 'register' || scope === 'reset'
  const initialCaptchaScope = captchaScope.value
  const sentCaptchaId = captchaInfo.value?.captchaId ?? ''
  const sentCaptchaValue = captchaValue.value.trim()
  if (requiresGraphicCaptcha && (!sentCaptchaId || !sentCaptchaValue)) {
    message.warning('发码前请先输入图形验证码。')
    return
  }

  const requestSeq = ++emailCodeRequestSeq
  const revision = serverRevision
  const bindingSession = accountSessionKey.value
  const isSameScope = (): boolean => !disposed && revision === serverRevision
    && (scope === 'bindEmail' ? bindingSession === accountSessionKey.value : !isAuthenticated.value)
  const isCurrentRequest = (): boolean => (
    requestSeq === emailCodeRequestSeq
    && props.open
    && key === activeEmailKey.value
    && isSameScope()
  )
  inFlightEmailCodes.add(key)
  if (requiresGraphicCaptcha) {
    captchaInfo.value = null
    captchaValue.value = ''
  }
  try {
    if (scope === 'bindEmail') {
      const receipt = await sendBindEmailCode(normalizedEmail)
      const waitSeconds = receipt.retryAfterSeconds > 0 ? receipt.retryAfterSeconds : 60
      if (isSameScope()) startEmailCooldown(key, waitSeconds)
      if (!isCurrentRequest()) return
      const expireText = formatDurationText(receipt.expiresInSeconds || 600)
      emailCodeSentHint.value = `验证码已发送至该邮箱，${expireText}内有效。`
      message.success('绑定验证码已发送，请查收邮件。')
    } else {
      const receipt = await sendEmailCode({
        purpose: scope,
        email: normalizedEmail,
        captchaId: sentCaptchaId,
        captcha: sentCaptchaValue,
      })
      const waitSeconds = receipt.retryAfterSeconds > 0 ? receipt.retryAfterSeconds : 60
      if (isSameScope()) startEmailCooldown(key, waitSeconds)
      if (!isCurrentRequest()) return
      const expireText = formatDurationText(receipt.expiresInSeconds || 600)
      if (scope === 'reset') {
        emailCodeSentHint.value = `若该邮箱已绑定有效账号，验证码已发送（${expireText}内有效，${waitSeconds} 秒后可重发）。`
        message.success('若该邮箱已绑定有效账号，验证码已发送，请查收邮件。')
      } else {
        emailCodeSentHint.value = `验证码已发送至该邮箱，${expireText}内有效。`
        message.success('邮箱验证码已发送，请查收邮件。')
      }
    }
  } catch (error) {
    if (error instanceof AccountApiError) {
      if (error.reason === 'rateLimited' && error.retryAfterSeconds > 0 && isSameScope()) {
        startEmailCooldown(key, error.retryAfterSeconds)
      }
      if (!isCurrentRequest()) return
      if (error.reason === 'rateLimited' && error.retryAfterSeconds > 0) {
        message.warning(`${error.message}（约 ${error.retryAfterSeconds} 秒后可重试）`)
      } else if (scope === 'bindEmail' && error.reason === 'emailAlreadyBound') {
        void refreshAccountSession({force: true, reason: 'email-already-bound'})
        clearSensitiveInputs()
        mode.value = bindEmailReturnMode.value === 'editProfile' ? 'editProfile' : 'login'
        message.info(error.message)
      } else if (accountNeedsPasswordChange.value) {
        clearSensitiveInputs()
        mode.value = 'changePassword'
      } else {
        message.error(error.message)
      }
    } else if (isCurrentRequest()) {
      message.error(error instanceof Error ? error.message : String(error))
    }
  } finally {
    inFlightEmailCodes.delete(key)
    // 有新图或另一轮刷新在途时，旧发码请求不接管当前验证码。
    if (requiresGraphicCaptcha && isSameScope() && captchaScope.value === initialCaptchaScope
      && !captchaInfo.value && !isRefreshingCaptcha.value) {
      await refreshCaptcha()
    }
  }
}

const formatAccountSubmitError = (error: unknown): string => {
  if (!(error instanceof AccountApiError)) {
    return error instanceof Error ? error.message : String(error)
  }
  if (error.reason === 'rateLimited' && error.retryAfterSeconds > 0) {
    return `${error.message}（约 ${error.retryAfterSeconds} 秒后可重试）`
  }
  if (error.reason === 'invalidEmailCode') {
    return '邮箱验证码无效或已过期，请核对 6 位验证码或重新发送。'
  }
  if (error.reason === 'invalidPassword') {
    return '新密码不符合安全策略（至少 8 位且含两类字符，不含用户名或常见弱口令），请修改后重试。'
  }
  return error.message
}

// =============== 表单提交 ===============
// 说明：按契约执行登录、邮箱验证注册、邮箱重置密码、首次绑定邮箱与原密码改密；敏感输入成功后立即清空。
const submit = async (): Promise<void> => {
  if (isSubmitting.value || isSendingEmailCode.value) return

  if (mode.value === 'bindEmail') {
    const normalizedEmail = normalizeAccountEmail(emailInput.value)
    const code = emailCode.value.trim()
    if (!isEmailLocallyValid(normalizedEmail)) {
      message.warning('请输入有效的邮箱地址。')
      return
    }
    if (!isEmailCodeLocallyValid(code)) {
      message.warning('请输入 6 位数字邮箱验证码。')
      return
    }
    const reqSeq = ++submitRequestSeq
    isSubmitting.value = true
    try {
      await bindAccountEmail(normalizedEmail, code)
      if (reqSeq !== submitRequestSeq) return
      clearSensitiveInputs()
      emailPrefilledFromLegacy.value = false
      message.success('邮箱已验证并绑定。')
      mode.value = bindEmailReturnMode.value === 'editProfile' ? 'editProfile' : 'login'
    } catch (error) {
      if (reqSeq !== submitRequestSeq) return
      if (error instanceof AccountApiError && error.reason === 'emailAlreadyBound') {
        void refreshAccountSession({force: true, reason: 'email-already-bound'})
        clearSensitiveInputs()
        mode.value = bindEmailReturnMode.value === 'editProfile' ? 'editProfile' : 'login'
        message.info(error.message)
      } else if (accountNeedsPasswordChange.value) {
        clearSensitiveInputs()
        mode.value = 'changePassword'
      } else {
        message.error(formatAccountSubmitError(error))
      }
    } finally {
      isSubmitting.value = false
    }
    return
  }

  if (mode.value === 'resetPassword') {
    const normalizedEmail = normalizeAccountEmail(emailInput.value)
    const code = emailCode.value.trim()
    if (!isEmailLocallyValid(normalizedEmail)) {
      message.warning('请输入有效的已验证邮箱。')
      return
    }
    if (!isEmailCodeLocallyValid(code)) {
      message.warning('请输入 6 位数字邮箱验证码。')
      return
    }
    if (!newPassword.value) {
      message.warning('请输入新密码。')
      return
    }
    if (newPassword.value !== confirmPassword.value) {
      message.warning('两次输入的新密码不一致。')
      return
    }
    if (!isPasswordLocallyValid(newPassword.value, '')) {
      message.warning('新密码至少 8 位，且需包含字母、数字、符号中的两类，不含空白字符。')
      return
    }
    const reqSeq = ++submitRequestSeq
    isSubmitting.value = true
    try {
      await resetAccountPassword({
        email: normalizedEmail,
        emailCode: code,
        newPassword: newPassword.value,
      })
      if (reqSeq !== submitRequestSeq) return
      clearSensitiveInputs()
      emailInput.value = ''
      mode.value = 'login'
      message.success('密码已重置，请使用用户名和新密码重新登录。')
    } catch (error) {
      if (reqSeq !== submitRequestSeq) return
      message.error(formatAccountSubmitError(error))
    } finally {
      isSubmitting.value = false
    }
    return
  }

  const accountName = username.value.trim()
  if (mode.value !== 'changePassword' && !accountName) {
    message.warning('请输入用户名。')
    return
  }
  if (mode.value !== 'changePassword' && !password.value) {
    message.warning('请输入密码。')
    return
  }
  if (mode.value === 'changePassword' && !password.value) {
    message.warning('请输入当前密码。')
    return
  }
  if (mode.value === 'register' && !/^[A-Za-z][A-Za-z0-9_]{3,31}$/.test(accountName)) {
    message.warning('用户名需以字母开头，长度为 4 至 32 位字母、数字或下划线。')
    return
  }
  if (mode.value === 'register' && ['admin', 'root', 'system', 'test'].includes(accountName.toLowerCase())) {
    message.warning('该用户名为系统保留，请更换。')
    return
  }
  if (mode.value === 'register' && !isEmailLocallyValid(emailInput.value)) {
    message.warning('请输入有效的邮箱地址。')
    return
  }
  if (mode.value === 'register' && !isEmailCodeLocallyValid(emailCode.value)) {
    message.warning('请输入 6 位数字邮箱验证码。')
    return
  }
  if (mode.value === 'register' && password.value !== confirmPassword.value) {
    message.warning('两次输入的密码不一致。')
    return
  }
  if (mode.value === 'register' && !isPasswordLocallyValid(password.value, accountName)) {
    message.warning('密码至少 8 位，且需包含字母、数字、符号中的两类，不含空白字符或用户名。')
    return
  }
  if (mode.value === 'changePassword' && newPassword.value !== confirmPassword.value) {
    message.warning('两次输入的新密码不一致。')
    return
  }
  if (mode.value === 'changePassword' && !isPasswordLocallyValid(newPassword.value, passwordAccountName.value)) {
    message.warning('新密码至少 8 位，且需包含字母、数字、符号中的两类，不含空白字符或用户名。')
    return
  }
  const usedLoginCaptcha = mode.value === 'login' && requiresCaptcha.value
  if (usedLoginCaptcha && (!captchaInfo.value || !captchaValue.value.trim())) {
    message.warning('请输入验证码。')
    return
  }

  const reqSeq = ++submitRequestSeq
  isSubmitting.value = true
  try {
    if (mode.value === 'register') {
      await registerAccount({
        username: accountName,
        password: password.value,
        email: normalizeAccountEmail(emailInput.value),
        emailCode: emailCode.value.trim(),
      })
      if (reqSeq !== submitRequestSeq) return
      message.success('注册成功，请登录。')
      clearSensitiveInputs()
      emailInput.value = ''
      mode.value = 'login'
      return
    }

    if (mode.value === 'changePassword') {
      const owner = user.value?.ID
      const revision = serverRevision
      await changeAccountPassword(password.value, newPassword.value)
      // 关闭弹窗只取消界面回执；已完成的改密仍应登出原账号。
      if (revision !== serverRevision || !isAuthenticated.value || owner !== user.value?.ID) return
      signingOutAfterPasswordChange = true
      try {
        await logoutAccount()
      } catch {
        // 密码已修改且本地会话已由 logoutAccount 清除，继续要求重新登录。
      } finally {
        signingOutAfterPasswordChange = false
      }
      if (reqSeq !== submitRequestSeq) return
      clearSensitiveInputs()
      mode.value = 'login'
      message.success('密码已修改，请重新登录。')
      return
    }

    const result = await loginAccount({
      username: accountName,
      password: password.value,
      ...(usedLoginCaptcha && captchaInfo.value
        ? {captcha: captchaValue.value.trim(), captchaId: captchaInfo.value.captchaId}
        : {}),
    })
    if (reqSeq !== submitRequestSeq) return
    clearSensitiveInputs()
    if (result.needChangePassword) {
      mode.value = 'changePassword'
      message.warning('此账号需要先修改密码。')
      return
    }
    // 登录响应已包含服务器确认的用户与主体；写操作完成后的本地快照同步会更新全局会话，不需要再手动拉取一次资料。
    message.success('登录成功。')
    emit('close')
  } catch (error) {
    if (reqSeq !== submitRequestSeq) return
    if (accountNeedsPasswordChange.value) {
      clearSensitiveInputs()
      mode.value = 'changePassword'
    } else {
      message.error(formatAccountSubmitError(error))
    }
    if (usedLoginCaptcha) await refreshCaptcha()
  } finally {
    isSubmitting.value = false
  }
}

const isPasswordLocallyValid = (value: string, accountName: string): boolean => {
  const classes = [/\p{L}/u.test(value), /\p{Nd}/u.test(value), /[\p{P}\p{S}]/u.test(value)]
  const commonPasswords = new Set(['password123', '12345678', 'admin123'])
  return new TextEncoder().encode(value).length <= 72
    && Array.from(value).length >= 8
    && classes.filter(Boolean).length >= 2
    && !/[\p{White_Space}\p{Cc}]/u.test(value)
    && !(accountName && value.toLowerCase().includes(accountName.toLowerCase()))
    && !commonPasswords.has(value.toLowerCase())
}

// =============== 账号信息子视图 ===============
// 说明：编辑资料、首次绑定邮箱与自愿改密都从账号信息进入，返回时清空密码与验证码输入，不保留敏感草稿。
async function reloadUser(): Promise<void> {
  if (isLoadingUser.value) return
  isLoadingUser.value = true
  try {
    const result = await refreshAccountSession({force: true, reason: 'account-modal'})
    if (result.status === 'passwordRequired') {
      needsUserRefresh.value = false
      return
    }
    if (!result.ok || !user.value) throw new Error(result.message || '账号信息读取失败')
    needsUserRefresh.value = false
  } catch (error) {
    message.error(`账号信息读取失败：${error instanceof Error ? error.message : String(error)}`)
  } finally {
    isLoadingUser.value = false
  }
}

const startEditProfile = (): void => {
  const current = user.value
  if (!current) return
  for (const key of profileKeys) profileDraft[key] = current[key] ?? ''
  avatarUploadError.value = ''
  retryAvatarLoad()
  mode.value = 'editProfile'
}

const startBindEmail = (returnTo: 'login' | 'editProfile' = 'login'): void => {
  if (!user.value || verifiedEmail.value || isSubmitting.value || isSendingEmailCode.value) return
  clearSensitiveInputs()
  bindEmailReturnMode.value = returnTo
  const legacy = legacyUnverifiedEmail.value
  emailInput.value = legacy
  emailPrefilledFromLegacy.value = Boolean(legacy)
  mode.value = 'bindEmail'
}

const leaveBindEmail = (): void => {
  if (isSubmitting.value) return
  clearSensitiveInputs()
  emailPrefilledFromLegacy.value = false
  if (bindEmailReturnMode.value === 'editProfile' && user.value) {
    for (const key of profileKeys) profileDraft[key] = user.value[key] ?? ''
    mode.value = 'editProfile'
    return
  }
  mode.value = 'login'
}

// 账号资料和裁剪弹窗共用同一个选图入口，取消时保留当前裁剪。
const {pick: changeAvatar, picking: isPickingAvatar} = useCropImagePicker(
  'avatar',
  () => props.open && isAuthenticated.value && !isSubmitting.value && !isUploadingAvatar.value
    ? `${accountSessionKey.value}:${mode.value}:${avatarCropperOpen.value}`
    : undefined,
  (file) => {
    avatarUploadError.value = ''
    pendingAvatarFile.value = file
    avatarCropperOpen.value = true
  },
)

const uploadCroppedAvatar = async (file: File): Promise<void> => {
  if (isSubmitting.value || isUploadingAvatar.value) return
  avatarUploadError.value = ''
  try {
    await uploadAccountAvatar(file)
    retryAvatarLoad()
    avatarCropperOpen.value = false
    pendingAvatarFile.value = null
    message.success('头像已上传并保存。')
  } catch (error) {
    avatarUploadError.value = `头像上传失败：${error instanceof Error ? error.message : String(error)} 可重新选择图片重试。`
    message.error(avatarUploadError.value)
  }
}

const startChangePassword = (): void => {
  clearSensitiveInputs()
  mode.value = 'changePassword'
}

const backToProfile = (): void => {
  if (isSubmitting.value || isSendingEmailCode.value) return
  clearSensitiveInputs()
  emailPrefilledFromLegacy.value = false
  mode.value = 'login'
}

// saveProfile 只提交昵称与手机号的变化字段；永不回传头像草稿，也不经 SetSelfInfo 提交邮箱。
const saveProfile = async (): Promise<void> => {
  if (isSubmitting.value || isUploadingAvatar.value) return
  const current = user.value
  const next = Object.fromEntries(profileKeys.map((key) => [key, profileDraft[key].trim()])) as Record<ProfileKey, string>
  const nickLength = Array.from(next.nickName).length
  if (!nickLength || nickLength > 32) {
    message.warning('昵称需填写 1 至 32 个字符。')
    return
  }
  if (next.phone && (next.phone.length > 32 || !/^[0-9+ ()-]+$/.test(next.phone) || !/[0-9]/.test(next.phone))) {
    message.warning('请输入有效的手机号。')
    return
  }
  const changes: Partial<Record<ProfileKey, string>> = {}
  for (const key of profileKeys) {
    if (next[key] !== (current?.[key] ?? '')) changes[key] = next[key]
  }
  if (!Object.keys(changes).length) {
    message.info('资料没有变化。')
    mode.value = 'login'
    return
  }

  isSubmitting.value = true
  try {
    // updateSelfInfo 内部完成统一刷新；返回空表示资料已保存但最新用户读取失败。
    const updated = await updateSelfInfo(changes)
    needsUserRefresh.value = !updated
    if (!updated) message.warning('资料已保存，最新信息读取失败，请重新打开账号窗口重试。')
    else message.success('资料已更新。')
    mode.value = isAuthenticated.value && accountNeedsPasswordChange.value ? 'changePassword' : 'login'
  } catch (error) {
    message.error(error instanceof Error ? error.message : String(error))
  } finally {
    isSubmitting.value = false
  }
}

const signOut = async (): Promise<void> => {
  try {
    await logoutAccount()
    clearSensitiveInputs()
    emailInput.value = ''
    message.success('已退出登录。')
    mode.value = 'login'
  } catch (error) {
    message.error(error instanceof Error ? error.message : String(error))
  }
}
</script>

<template>
  <!-- ~ 账号登录注册弹窗 -->
  <!-- * 说明：登录、注册、重置密码、首次绑定邮箱与账号概览使用品牌分栏；编辑资料使用独立居中表单，隐藏品牌装饰 -->
  <!-- * 交互：点击遮罩或关闭按钮退出，切换模式清空敏感草稿，Enter 提交当前表单，Escape 关闭弹窗 -->
  <!-- * 依赖：依赖 open、account 全局响应式状态与 useMessage -->
  <!-- * 边界：只经 Wails 账号服务调用服务器，token、密码与验证码不持久化；绑定后邮箱只读，无解绑/换绑入口 -->
  <Teleport to="body">
  <Transition name="account-modal">
    <div v-if="open" class="account-modal-backdrop" @pointerdown.self="emit('close')">
      <section
        ref="modalCard"
        class="account-modal-card"
        :class="{'is-register': isRegisterLayout}"
        role="dialog"
        aria-modal="true"
        tabindex="-1"
        :aria-labelledby="titleId"
        @pointerdown.stop
      >
        <button type="button" class="account-close" :class="{'is-edit-profile-close': mode === 'editProfile'}" aria-label="关闭" title="关闭" @click="emit('close')">
          <X :size="18" :stroke-width="1.8" />
        </button>

        <!-- ~ 编辑切换：概览与品牌区短距退出后移入编辑视图，返回时沿原路恢复；两段总时长为 460ms -->
        <Transition :name="viewTransitionName" mode="out-in" @after-enter="firstField?.focus()">
        <div :key="mode === 'editProfile' ? 'edit' : 'overview'" class="account-modal-view" :class="{'is-edit-profile': mode === 'editProfile'}">
        <!-- ~ 品牌区：渐变底色 + 电路脉冲线条 -->
        <div v-if="mode !== 'editProfile'" class="account-art" :class="artMotion ? `is-moving-${artMotion}` : ''" aria-hidden="true">
          <svg class="account-circuit" viewBox="0 0 320 580" preserveAspectRatio="xMidYMid slice">
            <!-- 每条走线以 id 作 key：重新生成即重新挂载，动画从头播放 -->
            <g v-for="trace in circuitTraces" :key="trace.id" class="account-circuit-line" :style="circuitStyle(trace)" @animationend="handleCircuitEnd($event, trace)">
              <path class="account-circuit-trace" :d="trace.d" pathLength="100" />
              <!-- 光晕与脉冲共用路径和时序：宽而淡的描边代替逐帧 drop-shadow 滤镜 -->
              <path class="account-circuit-pulse is-glow" :d="trace.d" pathLength="100" />
              <path class="account-circuit-pulse" :d="trace.d" pathLength="100" />
              <circle class="account-circuit-tip" r="2" :style="circuitTipStyle(trace)" />
              <circle class="account-circuit-ring" :cx="trace.end[0]" :cy="trace.end[1]" r="2.5" />
              <circle class="account-circuit-node" :cx="trace.end[0]" :cy="trace.end[1]" r="2.5" />
            </g>
          </svg>
          <div class="account-art-copy">
            <span class="account-art-kicker">DYSON SPHERE BOX</span>
            <strong>让每一次建造，<br />都有自己的轨道。</strong>
          </div>
        </div>

        <!-- ~ 账号表单区 -->
        <div class="account-form-panel">
          <Transition :name="formTransitionName">
            <div :key="isShowingProfile ? 'profile' : mode" class="account-form-inner">
              <div class="account-form-heading">
                <h2 v-if="isShowingProfile" id="account-profile-title">账号信息</h2>
                <h2 v-else-if="mode === 'login'" id="account-login-title">欢迎回来</h2>
                <h2 v-else-if="mode === 'register'" id="account-register-title">创建账号</h2>
                <h2 v-else-if="mode === 'resetPassword'" id="account-reset-title">重置密码</h2>
                <h2 v-else-if="mode === 'bindEmail'" id="account-bind-email-title">首次绑定邮箱</h2>
                <h2 v-else-if="mode === 'changePassword'" id="account-password-title">修改密码</h2>
                <h2 v-else id="account-edit-title">编辑资料</h2>
                <p v-if="isShowingProfile">管理你的工程师档案与登录安全。</p>
                <p v-else-if="mode === 'login'">使用用户名登录后继续管理你的戴森球工程。</p>
                <p v-else-if="mode === 'register'">通过邮箱验证码创建你的工程师档案。</p>
                <p v-else-if="mode === 'resetPassword'">仅支持此前验证过的邮箱；历史未验证邮箱不可用，若无法找回请联系管理员。</p>
                <p v-else-if="mode === 'bindEmail'">验证并绑定邮箱后可用于找回密码，绑定后不可修改或解绑。</p>
                <p v-else-if="mode === 'changePassword'">设置新密码后需要重新登录。</p>
                <p v-else>昵称会在联机大厅与房间中显示。</p>
                <!-- ~ 会话过期提示：服务器明确拒绝原 token 后展示，仅用于登录视图 -->
                <p v-if="!isShowingProfile && mode === 'login' && accountSessionStatus === 'expired'" class="account-session-expired" role="status">
                  {{ accountLastError || '登录状态已失效，请重新登录。' }}
                </p>
              </div>

              <!-- ~ 账号概览 -->
              <!-- * 说明：展示头像、昵称、已验证邮箱只读状态或首次绑定入口，以及资料/改密/退出操作 -->
              <!-- * 交互：未绑定验证邮箱时可进入首次绑定；已绑定时仅只读展示，不提供解绑或换绑 -->
              <!-- * 依赖：user、verifiedEmail、accountAutoLoginInProgress -->
              <!-- * 边界：未同步到 user 时隐藏邮箱状态行，提供重新验证按钮 -->
              <div v-if="isShowingProfile" class="account-profile">
                <div class="account-profile-card">
                  <span class="account-avatar" aria-hidden="true">
                    <img :src="renderedAvatarUrl" alt="" referrerpolicy="no-referrer" @error="handleAvatarRenderError" />
                  </span>
                  <div class="account-profile-identity">
                    <strong :title="displayName">{{ displayName || ((isLoadingUser || accountAutoLoginInProgress) ? '正在自动登录验证…' : '暂未连接账号服务器') }}</strong>
                    <span v-if="user?.userName">@{{ user.userName }}</span>
                    <span v-else-if="accountSessionStatus === 'offline'">{{ accountLastError || '网络恢复后将自动重连，也可手动重试。' }}</span>
                  </div>
                </div>

                <!-- ~ 邮箱验证状态行：已绑定只读，未绑定提供首次绑定入口 -->
                <div v-if="user" class="account-email-banner" :class="{'is-verified': Boolean(verifiedEmail)}">
                  <ShieldCheck v-if="verifiedEmail" :size="15" :stroke-width="1.9" class="account-email-banner-icon is-verified" aria-hidden="true" />
                  <Mail v-else :size="15" :stroke-width="1.8" class="account-email-banner-icon" aria-hidden="true" />
                  <div class="account-email-banner-copy">
                    <span v-if="verifiedEmail" class="account-email-banner-value" :title="`${verifiedEmail}（已验证，不可修改）`">{{ verifiedEmail }}</span>
                    <span v-else class="account-email-banner-value is-unbound" :title="legacyUnverifiedEmail ? `历史资料邮箱：${legacyUnverifiedEmail}（未验证）` : '尚未绑定验证邮箱'">
                      {{ legacyUnverifiedEmail ? `${legacyUnverifiedEmail}（未验证）` : '未绑定验证邮箱' }}
                    </span>
                  </div>
                  <span v-if="verifiedEmail" class="account-verified-badge">已验证</span>
                  <button v-else type="button" class="account-inline-action" @click="startBindEmail('login')">
                    首次绑定
                  </button>
                </div>

                <div class="account-profile-actions">
                  <button
                    v-if="!user && !isLoadingUser && !accountAutoLoginInProgress"
                    type="button"
                    class="account-secondary"
                    @click="reloadUser"
                  >
                    <RefreshCw :size="15" :stroke-width="1.8" /><span>重新验证</span>
                  </button>
                  <button v-else type="button" class="account-secondary" :disabled="!user" @click="startEditProfile">
                    <PencilLine :size="15" :stroke-width="1.8" /><span>编辑资料</span>
                  </button>
                  <button type="button" class="account-secondary" @click="startChangePassword">
                    <LockKeyhole :size="15" :stroke-width="1.8" /><span>修改密码</span>
                  </button>
                </div>
                <button type="button" class="account-secondary account-signout" @click="signOut">
                  <span>退出登录</span>
                  <LogOut :size="16" :stroke-width="1.8" />
                </button>
              </div>

              <!-- ~ 编辑资料 -->
              <!-- * 说明：只提交昵称与手机变化字段，永不通过 SetSelfInfo 提交邮箱 -->
              <!-- * 交互：验证邮箱在已绑定时只读展示；未绑定时引导进入首次绑定流程 -->
              <!-- * 依赖：profileDraft、verifiedEmail、legacyUnverifiedEmail、updateSelfInfo -->
              <!-- * 边界：绑定后邮箱无编辑、清空、解绑或换绑控件 -->
              <form v-else-if="mode === 'editProfile'" class="account-form account-profile-form" @submit.prevent="saveProfile">
                <!-- ~ 头像更换：点击头像选图后进入 1:1 裁剪弹窗确认上传；上传中禁用重复操作，失败保留原头像并提示重试 -->
                <div class="account-avatar-editor">
                  <button type="button" class="account-avatar account-avatar-edit" aria-label="选择图片裁剪并上传头像" title="点击选择并裁剪头像" :aria-busy="isPickingAvatar || isUploadingAvatar" :disabled="isSubmitting || isPickingAvatar || isUploadingAvatar" @click="changeAvatar">
                    <img :src="renderedAvatarUrl" alt="" referrerpolicy="no-referrer" @error="handleAvatarRenderError" />
                    <span class="account-avatar-edit-hint"><Camera :size="13" /></span>
                  </button>
                  <div class="account-avatar-editor-copy">
                    <p aria-live="polite" :role="avatarUploadError ? 'alert' : undefined">{{ isUploadingAvatar ? '正在上传，成功后自动保存；可以关闭窗口。' : avatarUploadError || (avatarFailed ? '头像图片加载失败，可点击头像重新上传' : '点击头像选图并支持 1:1 裁剪，确认后自动保存。') }}</p>
                  </div>
                </div>
                <label class="account-field">
                  <span>昵称</span>
                  <span class="account-input-wrap">
                    <UserRound :size="16" :stroke-width="1.8" />
                    <input ref="firstField" v-model="profileDraft.nickName" type="text" autocomplete="nickname" maxlength="32" placeholder="1 至 32 个字符" />
                  </span>
                </label>
                <div class="account-field">
                  <span class="account-field-head">
                    <span>验证邮箱</span>
                    <span v-if="verifiedEmail" class="account-verified-badge">已验证</span>
                    <span v-else class="account-unbound-badge">未绑定</span>
                  </span>
                  <div class="account-input-wrap is-readonly">
                    <ShieldCheck v-if="verifiedEmail" :size="16" :stroke-width="1.8" class="account-verified-icon" aria-hidden="true" />
                    <Mail v-else :size="16" :stroke-width="1.8" aria-hidden="true" />
                    <span
                      class="account-readonly-value"
                      :class="{'is-muted': !verifiedEmail}"
                      :title="verifiedEmail || (legacyUnverifiedEmail ? `${legacyUnverifiedEmail}（未验证）` : '尚未绑定验证邮箱')"
                    >
                      {{ verifiedEmail || (legacyUnverifiedEmail ? `${legacyUnverifiedEmail}（未验证）` : '尚未绑定验证邮箱') }}
                    </span>
                    <button
                      v-if="!verifiedEmail"
                      type="button"
                      class="account-inline-action"
                      :disabled="isSubmitting || isUploadingAvatar"
                      @click="startBindEmail('editProfile')"
                    >
                      去绑定
                    </button>
                  </div>
                  <span class="account-field-note">
                    {{ verifiedEmail ? '验证邮箱绑定后不可修改或解绑。' : '未验证邮箱不可用于找回密码，请通过验证码完成首次绑定。' }}
                  </span>
                </div>
                <label class="account-field">
                  <span>手机</span>
                  <span class="account-input-wrap">
                    <Phone :size="16" :stroke-width="1.8" />
                    <input v-model="profileDraft.phone" type="tel" autocomplete="tel" placeholder="可选" />
                  </span>
                </label>
                <div class="account-form-meta"><span>昵称必填，手机留空可清除；邮箱仅支持首次验证绑定。</span></div>
                <div class="account-form-actions">
                  <button type="button" class="account-secondary" :disabled="isSubmitting" @click="backToProfile">返回</button>
                  <button type="submit" class="account-submit" :disabled="isSubmitting || isUploadingAvatar">
                    <span>保存资料</span>
                    <ArrowRight :size="17" :stroke-width="1.8" />
                  </button>
                </div>
              </form>

              <!-- ~ 首次绑定邮箱 -->
              <!-- * 说明：为已登录且尚未绑定验证邮箱的老账号发送 6 位数字验证码并完成首次绑定 -->
              <!-- * 交互：若账号存在历史未验证 email 则自动预填提示，可直接发送验证码或更换地址 -->
              <!-- * 依赖：sendBindEmailCode、bindAccountEmail、activeEmailCooldownSeconds -->
              <!-- * 边界：不展示图形验证码；绑定成功后自动同步全局账号资料并返回来源视图 -->
              <form v-else-if="mode === 'bindEmail'" class="account-form" @submit.prevent="submit">
                <label class="account-field">
                  <span>绑定邮箱</span>
                  <span class="account-input-wrap">
                    <Mail :size="16" :stroke-width="1.8" />
                    <input
                      ref="firstField"
                      v-model="emailInput"
                      type="email"
                      autocomplete="email"
                      maxlength="254"
                      placeholder="输入要绑定的邮箱地址"
                    />
                  </span>
                  <span v-if="emailPrefilledFromLegacy" class="account-field-note">
                    已带入历史资料邮箱作为提示，可直接验证或修改后绑定。
                  </span>
                </label>

                <div class="account-code-row">
                  <label class="account-field account-code-field">
                    <span>邮箱验证码</span>
                    <span class="account-input-wrap">
                      <KeyRound :size="15" :stroke-width="1.8" />
                      <input
                        v-model="emailCode"
                        type="text"
                        inputmode="numeric"
                        autocomplete="one-time-code"
                        maxlength="6"
                        class="account-code-input"
                        placeholder="6 位数字验证码"
                      />
                    </span>
                  </label>
                  <button
                    type="button"
                    class="account-code-send"
                    :disabled="isSendingEmailCode || isSubmitting || activeEmailCooldownSeconds > 0"
                    @click="requestEmailVerificationCode"
                  >
                    {{ isSendingEmailCode ? '发送中…' : activeEmailCooldownSeconds > 0 ? `${activeEmailCooldownSeconds}s` : '发送验证码' }}
                  </button>
                </div>

                <div v-if="emailCodeSentHint" class="account-sent-hint" role="status">
                  {{ emailCodeSentHint }}
                </div>

                <div class="account-form-meta">
                  <span>验证码 10 分钟内有效，绑定后不可解绑或换绑。</span>
                </div>

                <div class="account-form-actions">
                  <button type="button" class="account-secondary" :disabled="isSubmitting" @click="leaveBindEmail">返回</button>
                  <button type="submit" class="account-submit" :disabled="isSubmitting || isSendingEmailCode">
                    <span>确认绑定</span>
                    <ArrowRight :size="17" :stroke-width="1.8" />
                  </button>
                </div>
              </form>

              <!-- ~ 匿名重置密码 -->
              <!-- * 说明：通过已验证邮箱 + 图形验证码发码 + 6 位邮箱验证码设置新密码，无需原密码或登录态 -->
              <!-- * 交互：发码强制校验图形验证码，发码后展示不泄露账号存在性的通用提示 -->
              <!-- * 依赖：sendEmailCode(purpose=reset)、resetAccountPassword、refreshCaptcha -->
              <!-- * 边界：重置成功后清空敏感草稿并返回登录视图，由用户使用用户名与新密码重新登录 -->
              <form v-else-if="mode === 'resetPassword'" class="account-form is-dense" @submit.prevent="submit">
                <label class="account-field">
                  <span>已验证邮箱</span>
                  <span class="account-input-wrap">
                    <Mail :size="16" :stroke-width="1.8" />
                    <input
                      ref="firstField"
                      v-model="emailInput"
                      type="email"
                      autocomplete="email"
                      maxlength="254"
                      placeholder="输入账号已验证的邮箱"
                    />
                  </span>
                </label>

                <div class="account-captcha-row">
                  <label class="account-field account-captcha-field">
                    <span>图形验证码</span>
                    <span class="account-input-wrap">
                      <input v-model="captchaValue" type="text" inputmode="numeric" autocomplete="off" :maxlength="captchaInfo?.captchaLength || 6" placeholder="用于发送邮箱验证码" />
                    </span>
                  </label>
                  <button type="button" class="account-captcha-image" :disabled="isRefreshingCaptcha" title="点击刷新验证码" @click="refreshCaptcha">
                    <img v-if="captchaInfo?.picPath" :src="captchaInfo.picPath" alt="验证码，点击刷新" />
                    <RefreshCw v-else :size="18" :class="{'is-spinning': isRefreshingCaptcha}" />
                  </button>
                </div>

                <div class="account-code-row">
                  <label class="account-field account-code-field">
                    <span>邮箱验证码</span>
                    <span class="account-input-wrap">
                      <KeyRound :size="15" :stroke-width="1.8" />
                      <input
                        v-model="emailCode"
                        type="text"
                        inputmode="numeric"
                        autocomplete="one-time-code"
                        maxlength="6"
                        class="account-code-input"
                        placeholder="6 位数字验证码"
                      />
                    </span>
                  </label>
                  <button
                    type="button"
                    class="account-code-send"
                    :disabled="isSendingEmailCode || isSubmitting || isRefreshingCaptcha || activeEmailCooldownSeconds > 0"
                    @click="requestEmailVerificationCode"
                  >
                    {{ isSendingEmailCode ? '发送中…' : activeEmailCooldownSeconds > 0 ? `${activeEmailCooldownSeconds}s` : '发送验证码' }}
                  </button>
                </div>

                <div v-if="emailCodeSentHint" class="account-sent-hint" role="status">
                  {{ emailCodeSentHint }}
                </div>

                <label class="account-field">
                  <span>新密码</span>
                  <span class="account-input-wrap">
                    <LockKeyhole :size="16" :stroke-width="1.8" />
                    <input v-model="newPassword" :type="showPassword ? 'text' : 'password'" autocomplete="new-password" placeholder="至少 8 位，含两类字符" />
                    <button type="button" class="account-input-action" :aria-label="showPassword ? '隐藏密码' : '显示密码'" @click="showPassword = !showPassword">
                      <EyeOff v-if="showPassword" :size="16" :stroke-width="1.8" />
                      <Eye v-else :size="16" :stroke-width="1.8" />
                    </button>
                  </span>
                </label>

                <label class="account-field">
                  <span>确认新密码</span>
                  <span class="account-input-wrap">
                    <LockKeyhole :size="16" :stroke-width="1.8" />
                    <input v-model="confirmPassword" type="password" autocomplete="new-password" placeholder="再次输入新密码" />
                  </span>
                </label>

                <div class="account-form-meta">
                  <span>重置后请使用用户名和新密码重新登录。</span>
                </div>

                <div class="account-form-actions">
                  <button type="button" class="account-secondary" :disabled="isSubmitting" @click="backToLogin">返回登录</button>
                  <button type="submit" class="account-submit" :disabled="isSubmitting || isSendingEmailCode">
                    <span>重置密码</span>
                    <ArrowRight :size="17" :stroke-width="1.8" />
                  </button>
                </div>
              </form>

              <!-- ~ 登录 / 邮箱验证注册 / 原密码修改密码 -->
              <!-- * 说明：登录沿用按需图形验证码并提供忘记密码入口；注册要求图形验证码发邮箱码后提交注册；改密沿用旧密码流程 -->
              <!-- * 依赖：loginAccount、sendEmailCode(purpose=register)、registerAccount、changeAccountPassword -->
              <!-- * 边界：注册提交只发送 email 与 emailCode，不再提交图形验证码 -->
              <form v-else class="account-form" :class="{'is-dense': isDenseAuthForm}" @submit.prevent="submit">
                <label v-if="mode !== 'changePassword'" class="account-field">
                  <span>用户名</span>
                  <span class="account-input-wrap">
                    <UserRound :size="16" :stroke-width="1.8" />
                    <input ref="firstField" v-model="username" type="text" autocomplete="username" placeholder="4 至 32 位字母、数字或下划线" />
                  </span>
                </label>

                <label v-if="mode === 'register'" class="account-field">
                  <span>邮箱</span>
                  <span class="account-input-wrap">
                    <Mail :size="16" :stroke-width="1.8" />
                    <input v-model="emailInput" type="email" autocomplete="email" maxlength="254" placeholder="用于验证账号与找回密码" />
                  </span>
                </label>

                <div v-if="mode === 'register' && requiresCaptcha" class="account-captcha-row">
                  <label class="account-field account-captcha-field">
                    <span>图形验证码</span>
                    <span class="account-input-wrap">
                      <input v-model="captchaValue" type="text" inputmode="numeric" autocomplete="off" :maxlength="captchaInfo?.captchaLength || 6" placeholder="用于发送邮箱验证码" />
                    </span>
                  </label>
                  <button type="button" class="account-captcha-image" :disabled="isRefreshingCaptcha" title="点击刷新验证码" @click="refreshCaptcha">
                    <img v-if="captchaInfo?.picPath" :src="captchaInfo.picPath" alt="验证码，点击刷新" />
                    <RefreshCw v-else :size="18" :class="{'is-spinning': isRefreshingCaptcha}" />
                  </button>
                </div>

                <div v-if="mode === 'register'" class="account-code-row">
                  <label class="account-field account-code-field">
                    <span>邮箱验证码</span>
                    <span class="account-input-wrap">
                      <KeyRound :size="15" :stroke-width="1.8" />
                      <input
                        v-model="emailCode"
                        type="text"
                        inputmode="numeric"
                        autocomplete="one-time-code"
                        maxlength="6"
                        class="account-code-input"
                        placeholder="6 位数字验证码"
                      />
                    </span>
                  </label>
                  <button
                    type="button"
                    class="account-code-send"
                    :disabled="isSendingEmailCode || isSubmitting || isRefreshingCaptcha || activeEmailCooldownSeconds > 0"
                    @click="requestEmailVerificationCode"
                  >
                    {{ isSendingEmailCode ? '发送中…' : activeEmailCooldownSeconds > 0 ? `${activeEmailCooldownSeconds}s` : '发送验证码' }}
                  </button>
                </div>

                <div v-if="mode === 'register' && emailCodeSentHint" class="account-sent-hint" role="status">
                  {{ emailCodeSentHint }}
                </div>

                <label class="account-field">
                  <span class="account-field-head">
                    <span>{{ mode === 'changePassword' ? '当前密码' : '密码' }}</span>
                    <button v-if="mode === 'login'" type="button" class="account-forgot-button" @click="startResetPassword">
                      忘记密码？
                    </button>
                  </span>
                  <span class="account-input-wrap">
                    <LockKeyhole :size="16" :stroke-width="1.8" />
                    <input v-model="password" :type="showPassword ? 'text' : 'password'" :autocomplete="mode === 'register' ? 'new-password' : 'current-password'" :placeholder="mode === 'changePassword' ? '请输入当前密码' : '请输入密码'" />
                    <button type="button" class="account-input-action" :aria-label="showPassword ? '隐藏密码' : '显示密码'" @click="showPassword = !showPassword">
                      <EyeOff v-if="showPassword" :size="16" :stroke-width="1.8" />
                      <Eye v-else :size="16" :stroke-width="1.8" />
                    </button>
                  </span>
                </label>

                <label v-if="mode === 'changePassword'" class="account-field">
                  <span>新密码</span>
                  <span class="account-input-wrap">
                    <LockKeyhole :size="16" :stroke-width="1.8" />
                    <input v-model="newPassword" type="password" autocomplete="new-password" placeholder="请输入新密码" />
                  </span>
                </label>

                <label v-if="mode === 'register' || mode === 'changePassword'" class="account-field">
                  <span>{{ mode === 'register' ? '确认密码' : '确认新密码' }}</span>
                  <span class="account-input-wrap">
                    <LockKeyhole :size="16" :stroke-width="1.8" />
                    <input v-model="confirmPassword" type="password" autocomplete="new-password" placeholder="再次输入密码" />
                  </span>
                </label>

                <div v-if="mode === 'login' && requiresCaptcha" class="account-captcha-row">
                  <label class="account-field account-captcha-field">
                    <span>验证码</span>
                    <span class="account-input-wrap">
                      <input v-model="captchaValue" type="text" inputmode="numeric" autocomplete="off" :maxlength="captchaInfo?.captchaLength || 6" placeholder="输入验证码" />
                    </span>
                  </label>
                  <button type="button" class="account-captcha-image" :disabled="isRefreshingCaptcha" title="点击刷新验证码" @click="refreshCaptcha">
                    <img v-if="captchaInfo?.picPath" :src="captchaInfo.picPath" alt="验证码，点击刷新" />
                    <RefreshCw v-else :size="18" :class="{'is-spinning': isRefreshingCaptcha}" />
                  </button>
                </div>

                <div class="account-form-meta">
                  <span v-if="mode === 'register'">发码需填图形验证码，注册后需手动登录</span>
                  <span v-else-if="mode === 'login' && captchaInfo && !captchaInfo.openCaptcha">登录暂不要求验证码</span>
                  <span v-else-if="mode === 'login'">验证码仅可使用一次</span>
                  <span v-else>密码至少 8 位且包含两类字符</span>
                </div>

                <div :class="{'account-form-actions': mode === 'changePassword' && canLeavePasswordChange}">
                  <button v-if="mode === 'changePassword' && canLeavePasswordChange" type="button" class="account-secondary" :disabled="isSubmitting" @click="backToProfile">返回</button>
                  <button type="submit" class="account-submit" :disabled="isSubmitting || isSendingEmailCode || (mode === 'login' && requiresCaptcha && isRefreshingCaptcha)">
                    <span>{{ mode === 'login' ? '登录工程台' : mode === 'register' ? '创建工程师账号' : '修改密码并继续' }}</span>
                    <ArrowRight :size="17" :stroke-width="1.8" />
                  </button>
                </div>
              </form>

              <div v-if="!isShowingProfile && (mode === 'login' || mode === 'register')" class="account-switch">
                <span>{{ mode === 'login' ? '还没有账号？' : '已经有账号？' }}</span>
                <button type="button" class="account-switch-button" @click="toggleMode">
                  {{ mode === 'login' ? '立即注册' : '返回登录' }}
                </button>
              </div>
            </div>
          </Transition>
        </div>
        </div>
        </Transition>
      </section>
    </div>
  </Transition>
  </Teleport>

  <AvatarCropperModal
    v-model:show="avatarCropperOpen"
    :z-index="2600"
    :file="pendingAvatarFile"
    :picking="isPickingAvatar"
    :uploading="isUploadingAvatar"
    @reselect="changeAvatar"
    @confirm="uploadCroppedAvatar"
  />
</template>

<style scoped lang="scss">
:global(body.account-modal-open) {
  overflow: hidden;
}

.account-modal-backdrop {
  position: fixed;
  z-index: 2500;
  inset: 0;
  display: grid;
  place-items: center;
  padding: 24px;
  background: rgb(1 4 12 / 0.62);
  backdrop-filter: blur(10px);
}

// =============== 弹窗卡片与品牌区配色 ===============
// 说明：品牌区配色随主题切换；日间沿用石墨黑无彩色基调，夜间使用深空蓝底与炫蓝脉冲。
// 布局：各模式保留卡片尺寸；编辑资料隐藏品牌区、将表单居中，窄窗口单独处理滚动。
.account-modal-card {
  --account-motion: 620ms cubic-bezier(0.65, 0, 0.35, 1);
  // 品牌区斜边的水平跨度
  --account-slant: 56px;
  --account-art-bg:
    radial-gradient(ellipse 80% 55% at 18% 12%, rgb(255 255 255 / 0.07), transparent 70%),
    linear-gradient(160deg, #2c2c2f 0%, #1c1c1e 55%, #111113 100%);
  --account-art-line: rgb(255 255 255 / 0.09);
  --account-art-pulse: rgb(245 245 245 / 0.75);
  --account-art-pulse-glow: rgb(255 255 255 / 0.35);
  --account-art-kicker: rgb(245 245 245 / 0.62);
  --account-art-text: #f5f5f5;

  position: relative;
  width: min(760px, calc(100vw - 32px));
  // 常规高度按包含邮箱验证步骤的注册表单确定，所有模式共用；低窗口缩到可视区内，由表单面板承接纵向滚动。
  height: min(616px, calc(100vh - 48px));
  overflow: hidden;
  border: 1px solid var(--ds-border-default);
  border-radius: 8px;
  background: var(--ds-bg-panel);
  box-shadow: 0 28px 80px rgb(0 0 0 / 0.36);
  isolation: isolate;
  // 作为尺寸容器，子元素用 cqw 按卡片宽度定位
  container-type: inline-size;
}

.account-modal-view {
  position: absolute;
  inset: 0;
}

:root[data-theme='dark'] .account-modal-card {
  --account-art-bg:
    radial-gradient(ellipse 80% 55% at 18% 12%, rgb(76 194 255 / 0.14), transparent 70%),
    radial-gradient(ellipse 70% 50% at 90% 95%, rgb(122 108 255 / 0.12), transparent 70%),
    linear-gradient(160deg, #0b1a33 0%, #071225 55%, #050b17 100%);
  --account-art-line: rgb(125 212 255 / 0.13);
  --account-art-pulse: rgb(125 212 255 / 0.9);
  --account-art-pulse-glow: rgb(76 194 255 / 0.6);
  --account-art-kicker: var(--ds-brand);
  --account-art-text: #f3f6ff;
}

.account-close {
  position: absolute;
  z-index: 6;
  top: 14px;
  right: 14px;
  display: grid;
  width: 34px;
  height: 34px;
  place-items: center;
  border: 1px solid var(--ds-border-default);
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-primary);
  cursor: pointer;
  transition: color var(--account-motion), border-color var(--account-motion), background-color 160ms ease, transform 160ms ease;
}

.account-close:hover {
  border-color: var(--ds-border-strong);
  background: var(--ds-hover-bg);
  transform: rotate(4deg);
}

// 注册模式下关闭按钮位于品牌区之上，改用品牌区文字色
.is-register .account-close {
  border-color: rgb(255 255 255 / 0.16);
  color: var(--account-art-text);
}

.is-register .account-close:hover {
  border-color: rgb(255 255 255 / 0.36);
  background: rgb(255 255 255 / 0.08);
}

.account-art,
.account-form-panel {
  position: absolute;
  top: 0;
  bottom: 0;
}

.account-form-panel {
  transition: transform var(--account-motion);
}

// =============== 品牌区 ===============
// 说明：品牌区是固定形状的平行四边形（两条斜边同向），比可见槽位宽一个斜边跨度；
//       登录时左斜边伸出卡片左侧，注册时右斜边伸出卡片右侧，被卡片 overflow 裁掉。
//       切换时只做整体平移，clip-path 不变，靠近表单的斜边始终保持同一方向。
// 边界：斜边只裁掉品牌区自身，露出的三角区域为卡片底色，不侵入表单区。
.account-art {
  z-index: 2;
  left: calc(var(--account-slant) * -1);
  width: calc(42cqw + var(--account-slant));
  overflow: hidden;
  background: var(--account-art-bg);
  clip-path: polygon(var(--account-slant) 0, 100% 0, calc(100% - var(--account-slant)) 100%, 0 100%);
}

.is-register .account-art {
  transform: translateX(calc(58cqw + var(--account-slant)));
}

// 换位动画：先沿切换方向移出卡片，再从卡片另一侧移入到新槽位，不从表单区上方横穿
// 位置：-42cqw 为完全移出左侧，100cqw + 斜边跨度为完全移出右侧
.account-art.is-moving-to-register {
  animation: account-art-to-register 760ms both;
}

.account-art.is-moving-to-login {
  animation: account-art-to-login 760ms both;
}

.account-circuit {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  fill: none;
  mask-image: linear-gradient(180deg, #000 0%, #000 45%, transparent 78%);
}

// 一条走线的时间轴（占单个周期的百分比）：0–34% 生长，34–68% 脉冲沿线抵达并点亮终点，88–100% 整体淡出。
// 周期时长与起始延迟由走线元素上的 --circuit-cycle / --circuit-delay 提供，子元素共用同一时序。
// 周期只播放一次，结束后由脚本在同一分带重新生成走线。
.account-circuit-line {
  animation: account-circuit-life var(--circuit-cycle) linear var(--circuit-delay) 1 both;
}

// 底线：pathLength 归一化为 100，用 dashoffset 从起点向终点“长出”，生长完成后保持完整
.account-circuit-trace {
  stroke: var(--account-art-line);
  stroke-width: 1;
  stroke-dasharray: 100;
  stroke-dashoffset: 0;
  animation: account-circuit-grow var(--circuit-cycle) cubic-bezier(0.3, 0.1, 0.4, 1) var(--circuit-delay) 1 both;
}

// 生长尖端：沿同一路径与同一缓动前进，与底线生长前沿对齐；不支持 offset-path 时不显示
.account-circuit-tip {
  display: none;
  fill: var(--account-art-pulse);
  opacity: 0;
}

@supports (offset-path: path('M 0 0 L 1 1')) {
  .account-circuit-tip {
    display: block;
    animation:
      account-circuit-tip-move var(--circuit-cycle) cubic-bezier(0.3, 0.1, 0.4, 1) var(--circuit-delay) 1 both,
      account-circuit-tip-fade var(--circuit-cycle) linear var(--circuit-delay) 1 both;
  }
}

// 脉冲：pathLength 归一化为 100，短划在生长完成后从起点走到终点，其余时间静止，形成间歇信号。
// 行进用缓入缓出曲线（起步加速、抵达前减速落入节点），透明度独立动画让短划在两端淡入淡出，不在边缘突然出现或消失。
.account-circuit-pulse {
  stroke: var(--account-art-pulse);
  stroke-width: 1.5;
  stroke-linecap: round;
  stroke-dasharray: 14 100;
  stroke-dashoffset: 14;
  opacity: 0;
  animation-name: account-circuit-travel, account-circuit-fade;
  animation-duration: var(--circuit-cycle);
  animation-delay: var(--circuit-delay);
  animation-timing-function: cubic-bezier(0.55, 0, 0.25, 1), linear;
  animation-iteration-count: 1;
  animation-fill-mode: both;
}

.account-circuit-pulse.is-glow {
  stroke: var(--account-art-pulse-glow);
  stroke-width: 5;
  stroke-opacity: 0.5;
}

.account-circuit-node,
.account-circuit-ring {
  transform-box: fill-box;
  transform-origin: center;
  animation-duration: var(--circuit-cycle);
  animation-delay: var(--circuit-delay);
  animation-iteration-count: 1;
  animation-fill-mode: both;
}

// 节点与对应脉冲同周期：生长完成后浮现，脉冲抵达时快速点亮并轻微放大，随后缓慢回落
.account-circuit-node {
  fill: var(--account-art-pulse);
  opacity: 0.28;
  animation-name: account-circuit-node;
}

// 抵达时向外扩散一圈涟漪，强调信号落点
.account-circuit-ring {
  fill: none;
  stroke: var(--account-art-pulse);
  stroke-width: 1;
  opacity: 0;
  animation-name: account-circuit-ring;
  animation-timing-function: cubic-bezier(0.2, 0.7, 0.3, 1);
}

// 文案始终对齐卡片内的可见槽位：登录时槽位在品牌区内偏移一个斜边跨度，注册时偏移为 0
.account-art-copy {
  position: absolute;
  z-index: 1;
  bottom: 44px;
  left: 32px;
  display: grid;
  // 右侧额外让出一个斜边跨度，文案底部不会碰到斜边
  width: calc(42cqw - 64px - var(--account-slant));
  gap: 10px;
  color: var(--account-art-text);
  transform: translateX(var(--account-slant));
  // 在品牌区完全移出卡片的瞬间（换位动画 46% ≈ 350ms）切换偏移，移入时文案已在新位置
  transition: transform 0s 350ms;
}

.is-register .account-art-copy {
  transform: translateX(0);
}

.account-art-kicker {
  color: var(--account-art-kicker);
  font-family: var(--ds-font-display);
  font-size: 10px;
  font-weight: 700;
  letter-spacing: 0.2em;
}

.account-art-copy strong {
  font-size: 21px;
  font-weight: 650;
  line-height: 1.4;
  letter-spacing: 0.02em;
}

// =============== 表单区 ===============
// 说明：新旧表单内容叠放在同一网格单元内交叉过渡，离场内容不占位，避免切换时跳动。
// 边界：显式约束网格轨道与子项最小宽度，避免 WebView 按输入框固有宽度撑开表单；低窗口允许纵向滚动。
.account-form-panel {
  z-index: 1;
  left: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  width: 58cqw;
  align-items: safe center;
  justify-items: center;
  padding: 26px 48px 22px;
  overflow: hidden;
  overflow-y: auto;
  transform: translateX(42cqw);
}

.is-register .account-form-panel {
  transform: translateX(0);
}

.account-form-inner {
  grid-area: 1 / 1;
  min-width: 0;
  width: 100%;
  max-width: 320px;
}

.account-form-heading h2 {
  margin: 0 0 4px;
  color: var(--ds-text-primary);
  font-size: 25px;
  font-weight: 700;
  letter-spacing: 0.01em;
  line-height: 1.15;
}

.account-form-heading p {
  margin: 0;
  color: var(--ds-text-secondary);
  font-size: 12.5px;
  line-height: 1.5;
}

// 会话过期提示沿用警告色，无独立背景与圆角，避免在登录表单顶部增加卡片层级。
.account-form-heading .account-session-expired {
  margin-top: 6px;
  color: var(--ds-warning);
}

.account-form {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 10px;
  margin-top: 18px;
}

.account-form.is-dense {
  gap: 8px;
  margin-top: 12px;
}

.account-form.is-dense .account-field {
  gap: 4px;
}

.account-form.is-dense .account-input-wrap,
.account-form.is-dense .account-captcha-image,
.account-form.is-dense .account-code-send {
  height: 34px;
}

.account-field {
  display: grid;
  min-width: 0;
  gap: 5px;
  color: var(--ds-text-secondary);
  font-size: 11px;
  font-weight: 650;
  line-height: 1.4;
}

.account-field-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.account-field-note {
  color: var(--ds-text-muted);
  font-size: 11px;
  font-weight: 400;
  line-height: 1.45;
}

.account-input-wrap {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 9px;
  height: 36px;
  padding: 0 11px;
  border: 1px solid var(--ds-border-default);
  border-radius: 4px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-muted);
  transition: border-color 160ms ease, box-shadow 160ms ease;
}

.account-input-wrap.is-readonly {
  background: var(--ds-bg-panel);
  border-color: var(--ds-border-subtle);
}

.account-input-wrap.is-readonly:focus-within {
  border-color: var(--ds-border-default);
  box-shadow: none;
}

.account-readonly-value {
  min-width: 0;
  flex: 1;
  overflow: hidden;
  color: var(--ds-text-primary);
  font-size: 13px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.account-readonly-value.is-muted {
  color: var(--ds-text-muted);
  font-weight: 400;
}

.account-verified-icon {
  color: var(--ds-success);
}

.account-verified-badge,
.account-unbound-badge {
  display: inline-flex;
  align-items: center;
  height: 20px;
  padding: 0 6px;
  border-radius: 4px;
  font-size: 11px;
  font-weight: 600;
  white-space: nowrap;
  flex-shrink: 0;
}

.account-verified-badge {
  border: 1px solid color-mix(in srgb, var(--ds-success) 34%, transparent);
  background: color-mix(in srgb, var(--ds-success) 12%, transparent);
  color: var(--ds-success);
}

.account-unbound-badge {
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-muted);
}

.account-inline-action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 24px;
  padding: 0 8px;
  border: 1px solid var(--ds-border-default);
  border-radius: 4px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-primary);
  font: inherit;
  font-size: 11px;
  font-weight: 600;
  white-space: nowrap;
  flex-shrink: 0;
  cursor: pointer;
  transition: border-color 140ms ease, background-color 140ms ease, color 140ms ease;
}

.account-inline-action:hover:not(:disabled) {
  border-color: var(--ds-brand);
  background: var(--ds-hover-bg);
  color: var(--ds-brand);
}

.account-inline-action:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}

.account-input-wrap:focus-within {
  border-color: var(--ds-brand);
  box-shadow: 0 0 0 3px var(--ds-brand-glow);
}

.account-input-wrap input {
  min-width: 0;
  flex: 1;
  border: 0;
  outline: 0;
  background: transparent;
  color: var(--ds-text-primary);
  font: inherit;
  font-size: 13px;
}

.account-input-wrap input.account-code-input {
  font-family: var(--ds-font-mono);
  font-variant-numeric: tabular-nums;
}

.account-input-wrap > svg {
  flex: 0 0 16px;
}

.account-input-wrap input::placeholder {
  color: var(--ds-text-muted);
  opacity: 0.8;
}

.account-input-action,
.account-text-button,
.account-switch-button,
.account-forgot-button {
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  cursor: pointer;
}

.account-forgot-button {
  color: var(--ds-text-secondary);
  font-weight: 600;
  white-space: nowrap;
  flex-shrink: 0;
}

.account-input-action:hover,
.account-text-button:hover,
.account-switch-button:hover,
.account-forgot-button:hover {
  color: var(--ds-brand);
}

.account-captcha-row,
.account-code-row {
  display: flex;
  align-items: end;
  gap: 10px;
}

.account-captcha-field,
.account-code-field {
  flex: 1 1 0;
}

.account-code-send {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 112px;
  height: 36px;
  flex: 0 0 112px;
  padding: 0 10px;
  border: 1px solid var(--ds-border-default);
  border-radius: 4px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-primary);
  font: inherit;
  font-size: 12px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  cursor: pointer;
  transition: border-color 140ms ease, background-color 140ms ease, color 140ms ease;
}

.account-code-send:hover:not(:disabled) {
  border-color: var(--ds-brand);
  background: var(--ds-hover-bg);
  color: var(--ds-brand);
}

.account-code-send:focus-visible,
.account-inline-action:focus-visible,
.account-forgot-button:focus-visible {
  outline: 2px solid var(--ds-focus-ring);
  outline-offset: 2px;
}

.account-code-send:disabled {
  cursor: not-allowed;
  opacity: 0.58;
}

.account-sent-hint {
  color: var(--ds-success);
  font-size: 11px;
  line-height: 1.45;
}

.account-email-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  padding: 8px 10px;
  border: 1px solid var(--ds-border-default);
  border-radius: 4px;
  background: var(--ds-bg-panel-elevated);
}

.account-email-banner.is-verified {
  border-color: color-mix(in srgb, var(--ds-success) 26%, var(--ds-border-default));
}

.account-email-banner-icon {
  flex: 0 0 15px;
  color: var(--ds-text-muted);
}

.account-email-banner-icon.is-verified {
  color: var(--ds-success);
}

.account-email-banner-copy {
  min-width: 0;
  flex: 1;
}

.account-email-banner-value {
  display: block;
  overflow: hidden;
  color: var(--ds-text-primary);
  font-size: 12px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.account-email-banner-value.is-unbound {
  color: var(--ds-text-muted);
  font-weight: 400;
}

.account-captcha-image {
  display: grid;
  width: 112px;
  height: 36px;
  flex: 0 0 112px;
  place-items: center;
  overflow: hidden;
  border: 1px solid var(--ds-border-default);
  border-radius: 4px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-muted);
  cursor: pointer;
}

.account-captcha-image img {
  width: 100%;
  height: 100%;
  object-fit: contain;
}

.account-captcha-image:disabled,
.account-submit:disabled {
  cursor: wait;
  opacity: 0.65;
}

// =============== 账号信息与资料编辑 ===============
// 说明：概览仅展示身份与操作；编辑模式使用单栏表单与头像草稿预览，低窗口允许滚动。
.account-profile {
  display: grid;
  gap: 14px;
  margin-top: 22px;
}

.account-profile-card {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}

.account-avatar {
  display: grid;
  width: 46px;
  height: 46px;
  flex: 0 0 46px;
  place-items: center;
  overflow: hidden;
  border: 1px solid var(--ds-border-default);
  border-radius: 4px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-muted);
}

.account-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.account-profile-identity {
  display: grid;
  min-width: 0;
  flex: 1;
  gap: 2px;
}

.account-profile-identity strong {
  overflow: hidden;
  color: var(--ds-text-primary);
  font-size: 15px;
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.account-profile-identity span {
  overflow: hidden;
  color: var(--ds-text-muted);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.account-text-button {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font: inherit;
  font-size: 12px;
}

.account-avatar-editor {
  display: flex;
  align-items: center;
  gap: 14px;
  padding-bottom: 14px;
  border-bottom: 1px solid var(--ds-border-default);
}

.account-profile-form {
  grid-template-columns: minmax(0, 1fr);
  gap: 14px;
}

.account-profile-form > .account-field {
  min-width: 0;
  font-size: 12px;
}

.account-profile-form > .account-form-actions {
  padding-top: 14px;
  border-top: 1px solid var(--ds-border-default);
}

.account-avatar-edit {
  position: relative;
  width: 64px;
  height: 64px;
  flex-basis: 64px;
  padding: 0;
  cursor: pointer;
}

.account-avatar-edit-hint {
  position: absolute;
  right: 0;
  bottom: 0;
  display: grid;
  width: 22px;
  height: 22px;
  place-items: center;
  background: var(--ds-brand);
  color: var(--ds-brand-contrast-text);
}

.account-avatar-editor-copy {
  min-width: 0;
}

.account-avatar-editor button:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}

.account-avatar-editor button:focus-visible {
  outline: 2px solid var(--ds-brand);
  outline-offset: 3px;
}

.account-avatar-editor-copy p {
  margin: 4px 0 0;
  color: var(--ds-text-muted);
  font-size: 11px;
  line-height: 1.5;
}

.account-profile-actions,
.account-form-actions {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}

.account-form-actions {
  grid-template-columns: auto 1fr;
}

// =============== 弹窗按钮 ===============
// 说明：主按钮（提交）与次按钮（返回、编辑、改密、退出）共用高度、圆角、字号与焦点环，只以填充区分层级。
// 交互：悬停变色，按下轻微下沉；禁用时降低不透明度，提交中显示等待光标。
.account-secondary,
.account-submit {
  display: flex;
  width: 100%;
  min-height: 42px;
  align-items: center;
  justify-content: center;
  gap: 8px;
  margin-top: 4px;
  padding: 0 18px;
  border: 1px solid transparent;
  border-radius: 4px;
  cursor: pointer;
  font: inherit;
  font-size: 13px;
  font-weight: 650;
  letter-spacing: 0.02em;
  white-space: nowrap;
  transition:
    background-color 160ms ease,
    border-color 160ms ease,
    color 160ms ease,
    transform 120ms ease;
}

.account-secondary:focus-visible,
.account-submit:focus-visible {
  outline: 2px solid var(--ds-focus-ring);
  outline-offset: 2px;
}

.account-secondary:active:not(:disabled),
.account-submit:active:not(:disabled) {
  transform: translateY(1px);
}

.account-secondary {
  border-color: var(--ds-border-default);
  background: var(--ds-bg-panel);
  color: var(--ds-text-primary);
}

.account-secondary:hover:not(:disabled) {
  border-color: var(--ds-border-strong);
  background: var(--ds-hover-bg);
}

.account-secondary:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}

// 退出登录为次按钮，悬停时以错误色提示这是离开会话的操作。
.account-signout:hover:not(:disabled) {
  border-color: var(--ds-error-border);
  background: var(--ds-error-bg);
  color: var(--ds-error);
}

.account-form-actions .account-secondary {
  width: auto;
  min-width: 88px;
}

.is-spinning {
  animation: account-spin 900ms linear infinite;
}

@keyframes account-spin {
  to { transform: rotate(360deg); }
}

.account-form-meta,
.account-switch {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  color: var(--ds-text-muted);
  font-size: 11px;
  line-height: 1.45;
}

.account-check {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  cursor: pointer;
}

.account-check input {
  accent-color: var(--ds-brand);
}

.account-terms {
  max-width: 280px;
  line-height: 1.45;
}

.account-submit {
  border-color: var(--ds-brand);
  background: var(--ds-brand);
  color: var(--ds-brand-contrast-text);
  font-weight: 700;
}

.account-submit:hover:not(:disabled) {
  border-color: var(--ds-brand-hover);
  background: var(--ds-brand-hover);
}

// 箭头图标随悬停向右轻移，提示“继续”方向。
.account-submit svg {
  transition: transform 160ms ease;
}

.account-submit:hover:not(:disabled) svg {
  transform: translateX(2px);
}

.account-switch {
  justify-content: center;
  margin-top: 14px;
}

.account-switch-button {
  color: var(--ds-brand);
  font-weight: 700;
}

// =============== 过渡动画 ===============
.account-edit-open-enter-active,
.account-edit-open-leave-active,
.account-edit-return-enter-active,
.account-edit-return-leave-active {
  pointer-events: none;
  transition: transform 260ms cubic-bezier(0.23, 1, 0.32, 1), opacity 260ms ease;
}

.account-edit-open-leave-active,
.account-edit-return-leave-active {
  transition-duration: 200ms;
}

.account-edit-open-leave-to,
.account-edit-return-enter-from {
  opacity: 0;
  transform: translateX(-24px);
}

.account-edit-open-enter-from,
.account-edit-return-leave-to {
  opacity: 0;
  transform: translateX(24px);
}

.account-modal-enter-active,
.account-modal-leave-active {
  transition: opacity 260ms ease;
}

.account-modal-enter-from,
.account-modal-leave-to {
  opacity: 0;
}

// 表单内容：旧内容先快速离场，新内容在面板平移过半后进场
.account-form-forward-leave-active,
.account-form-backward-leave-active {
  transition: opacity 220ms ease-in, transform 220ms ease-in;
}

.account-form-forward-enter-active,
.account-form-backward-enter-active {
  transition: opacity 340ms ease-out 240ms, transform 340ms cubic-bezier(0.22, 1, 0.36, 1) 240ms;
}

.account-form-forward-leave-to,
.account-form-backward-enter-from {
  opacity: 0;
  transform: translateX(-24px);
}

.account-form-forward-enter-from,
.account-form-backward-leave-to {
  opacity: 0;
  transform: translateX(24px);
}

// 前半程加速移出，后半程在卡片另一侧外瞬移后减速移入
@keyframes account-art-to-register {
  0% {
    transform: translateX(0);
    animation-timing-function: cubic-bezier(0.55, 0, 0.9, 0.45);
  }
  46% { transform: translateX(-42cqw); }
  46.01% {
    transform: translateX(calc(100cqw + var(--account-slant)));
    animation-timing-function: cubic-bezier(0.1, 0.55, 0.3, 1);
  }
  100% { transform: translateX(calc(58cqw + var(--account-slant))); }
}

@keyframes account-art-to-login {
  0% {
    transform: translateX(calc(58cqw + var(--account-slant)));
    animation-timing-function: cubic-bezier(0.55, 0, 0.9, 0.45);
  }
  46% { transform: translateX(calc(100cqw + var(--account-slant))); }
  46.01% {
    transform: translateX(-42cqw);
    animation-timing-function: cubic-bezier(0.1, 0.55, 0.3, 1);
  }
  100% { transform: translateX(0); }
}

@keyframes account-circuit-life {
  0%,
  88% { opacity: 1; }
  100% { opacity: 0; }
}

@keyframes account-circuit-grow {
  0% { stroke-dashoffset: 100; }
  34%,
  100% { stroke-dashoffset: 0; }
}

@keyframes account-circuit-tip-move {
  0% { offset-distance: 0%; }
  34%,
  100% { offset-distance: 100%; }
}

@keyframes account-circuit-tip-fade {
  0% { opacity: 0; }
  3%,
  32% { opacity: 1; }
  38%,
  100% { opacity: 0; }
}

// 短划头部在 66% 到达终点（dashoffset 0 时短划尾端位于起点，-86 时头部位于终点）
@keyframes account-circuit-travel {
  0%,
  38% { stroke-dashoffset: 14; }
  66%,
  100% { stroke-dashoffset: -86; }
}

@keyframes account-circuit-fade {
  0%,
  38% { opacity: 0; }
  42%,
  62% { opacity: 1; }
  68%,
  100% { opacity: 0; }
}

@keyframes account-circuit-node {
  0%,
  28% {
    opacity: 0;
    transform: scale(1);
  }
  34%,
  62% {
    opacity: 0.28;
    transform: scale(1);
    animation-timing-function: cubic-bezier(0.2, 0.8, 0.3, 1);
  }
  67% {
    opacity: 0.95;
    transform: scale(1.5);
    animation-timing-function: ease-out;
  }
  86%,
  100% {
    opacity: 0.28;
    transform: scale(1);
  }
}

@keyframes account-circuit-ring {
  0%,
  64% {
    opacity: 0;
    transform: scale(1);
  }
  66% { opacity: 0.6; }
  86%,
  100% {
    opacity: 0;
    transform: scale(4);
  }
}

@media (max-width: 700px) {
  .account-modal-backdrop {
    padding: 12px;
  }

  .account-modal-card {
    height: min(760px, calc(100vh - 24px));
  }

  .account-art,
  .is-register .account-art,
  .account-art.is-moving-to-register,
  .account-art.is-moving-to-login {
    right: 0;
    left: 0;
    animation: none;
    bottom: auto;
    width: 100%;
    height: 170px;
    transform: none;
    clip-path: polygon(0 0, 100% 0, 100% 78%, 0 100%);
  }

  .account-form-panel,
  .is-register .account-form-panel {
    top: 170px;
    right: 0;
    width: 100%;
    align-items: start;
    padding: 24px;
    transform: none;
  }

  .account-art-copy,
  .is-register .account-art-copy {
    right: 28px;
    bottom: 40px;
    left: 28px;
    width: auto;
    transform: none;
  }

  .account-art-copy strong {
    font-size: 18px;
  }

  .account-close,
  .is-register .account-close {
    border-color: rgb(255 255 255 / 0.16);
    color: var(--account-art-text);
  }
}

// 编辑时使用完整面板居中表单；覆盖窄窗口品牌区占位，滚动只作用于表单内容。
.is-edit-profile .account-form-panel {
  inset: 0;
  width: 100%;
  align-items: safe center;
  padding: 28px 24px;
  overflow-y: auto;
  transform: none;
}

.is-edit-profile .account-form-inner {
  max-width: 400px;
}

.account-close.is-edit-profile-close {
  border-color: var(--ds-border-default);
  color: var(--ds-text-primary);
}

@media (prefers-reduced-motion: reduce) {
  .account-art,
  .account-art-copy,
  .account-form-panel,
  .account-close,
  .account-secondary,
  .account-submit,
  .account-submit svg,
  .account-code-send,
  .account-inline-action {
    transition: none;
  }

  .account-art.is-moving-to-register,
  .account-art.is-moving-to-login {
    animation: none;
  }

  .account-circuit-pulse,
  .account-circuit-ring,
  .account-circuit-tip {
    display: none;
    animation: none;
  }

  .account-circuit-line,
  .account-circuit-trace,
  .account-circuit-node,
  .is-spinning {
    animation: none;
  }

  .account-form-forward-enter-active,
  .account-form-forward-leave-active,
  .account-form-backward-enter-active,
  .account-form-backward-leave-active {
    transition: opacity 160ms ease;
  }

  .account-edit-open-enter-active,
  .account-edit-open-leave-active,
  .account-edit-return-enter-active,
  .account-edit-return-leave-active {
    transition: opacity 160ms ease;
  }

  .account-edit-open-enter-from,
  .account-edit-open-leave-to,
  .account-edit-return-enter-from,
  .account-edit-return-leave-to {
    transform: none;
  }

  .account-form-forward-leave-to,
  .account-form-forward-enter-from,
  .account-form-backward-leave-to,
  .account-form-backward-enter-from {
    transform: none;
  }
}
</style>
