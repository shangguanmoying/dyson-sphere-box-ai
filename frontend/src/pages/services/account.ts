// =============== 账号接口契约 ===============
// 说明：集中维护账号认证、全局响应式会话状态、启动自登录恢复与统一刷新入口，字段以 auth-account-api.md 为准。
// 使用：账号界面和需要账号数据的页面读取本模块导出的响应式状态，并通过 refreshAccountSession / syncAccountSessionFromBackend 统一同步。
// 边界：前端只调用 Wails 绑定的 AccountService，由客户端后端经全局 HTTP 客户端请求应用服务器；
// token 由后端保存，不进入前端存储。未运行在 Wails 桌面环境时绑定不存在，调用直接返回可读错误。

import {computed, ref} from 'vue'
import {EventsOn} from '../../../wailsjs/runtime/runtime'
import {
  BindEmail,
  ChangePassword,
  GetCaptcha,
  GetSessionState,
  Login,
  Logout,
  Register,
  ResetPassword,
  SendBindEmailCode,
  SendEmailCode,
  SetSelfInfo,
  SetSelfSetting,
  SyncSession,
  UploadAvatar,
} from '../../../wailsjs/go/system/AccountService'
import {system} from '../../../wailsjs/go/models'
import defaultAvatarAssetUrl from '../../../../resources/images/avatar_dsq.png?url'
import {applyServerAddressFromSession, loadServerAddress, serverAddressReady} from './server'

export type CaptchaInfo = system.AccountCaptcha
export type AccountUser = system.AccountUser
export type AccountSession = system.AccountSessionState
export type EmailCodePurpose = 'register' | 'reset'
export type EmailCodeReceipt = system.AccountEmailCodeReceipt
export type AccountModalTarget = 'default' | 'bindEmail'

// defaultAvatarUrl 是账号无头像、头像解析失败或图片加载失败时统一使用的默认头像。
// 使用：快捷栏、账号弹窗和联机座位只在该地址为空或加载失败时渲染它。
// 边界：资源来自项目根 resources/images，由 Vite 打包为静态地址，不依赖账号服务器。
export const defaultAvatarUrl = defaultAvatarAssetUrl

// 账号会话阶段。
// 说明：后端返回 initializing、anonymous、pending、authenticated、passwordRequired、expired、offline；
// 前端额外使用 idle 与 error 表示尚未开始同步或绑定调用失败。
export type AccountStatus = 'idle' | 'syncing' | 'initializing' | 'anonymous' | 'pending' | 'authenticated' | 'passwordRequired' | 'expired' | 'offline' | 'error'

// 后端主动推送与业务层异常同步共用的会话变更提示。
export type AccountSyncHint = 'unauthorized' | 'expired' | 'passwordRequired' | 'stale' | 'serverSwapped' | 'cleared' | 'verified'

const accountStatuses = new Set<AccountStatus>([
  'initializing', 'anonymous', 'pending', 'authenticated', 'passwordRequired', 'expired', 'offline',
])

const ACCOUNT_SESSION_RUNTIME_EVENT = 'system:accountSession'
const OFFLINE_BACKOFF_DELAYS_MS = [2500, 5000, 12000, 25000, 30000] as const

interface AccountBridgeWindow extends Window {
  go?: {
    system?: {
      AccountService?: Record<string, unknown>
    }
  }
  runtime?: {
    EventsOnMultiple?: unknown
  }
}

// 旧版本曾把 token 存在 WebView localStorage，现改由后端持有，这里清理残留
const legacyTokenStorageKey = 'dsbox:account-token'
try {
  localStorage.removeItem(legacyTokenStorageKey)
} catch {
  // WebView 存储不可用时无需清理
}

// =============== 全局会话状态 ===============
// 说明：账号用户、会话快照、同步阶段与后台重连调度只在本模块维护，所有页面通过导出的响应式引用读取，避免状态分裂。
// 边界：页面不得直接调用 GetSessionState 或自行拼装登录态；需要最新资料时统一调用 refreshAccountSession。
const session = ref<AccountSession | null>(null)
const currentUser = ref<AccountUser | null>(null)
const sessionStatus = ref<AccountStatus>('idle')
const lastError = ref('')
const bootstrapDone = ref(false)
const isSyncingSession = ref(false)
const avatarUploading = ref(false)
// 供任意业务浮层（如赞助卡片、个人主页绑定邮箱入口）主动唤起主布局的账号弹窗，只保存一次性目标视图与递增序号。
const accountModalRequestTick = ref(0)
const accountModalClosedTick = ref(0)
// 账号窗口关闭时仅通知订阅视图重新判断资格，不下发窗口输入或登录凭据。
export const accountModalClosed = computed(() => accountModalClosedTick.value)
export function notifyAccountModalClosed(): void {
  accountModalClosedTick.value += 1
}
const accountModalTarget = ref<AccountModalTarget>('default')

// authoritativeEpoch 只由“远端同步、显式登录/注销/切服、后端广播”递增；
// 普通本地轻快照（syncSessionState）不递增它，避免公开接口（如拉验证码）吞掉正在进行的自登录验证。
let authoritativeEpoch = 0
let localSnapshotSequence = 0
let sessionRevision = 0
let userRevision = 0
// 显式登录/注销在途标记：用于屏蔽本次操作自身在 Go 侧触发的 cleared / verified 广播，避免自撞 sessionRevision。
let activeAuthTransition: 'login' | 'logout' | null = null

// getAccountSessionRevision 返回会话身份代次。
// 说明：登录、退出、切服或身份变化时递增，用于丢弃迟到响应；不代表同步次数。
export const getAccountSessionRevision = (): number => sessionRevision

const authenticated = computed(() => session.value?.authenticated === true)
const needsPasswordChange = computed(() => session.value?.needChangePassword === true)
// 已验证会话才允许公告、翻译等能力使用；仅有 token 或离线缓存不足以调用这些接口。
export const verifiedAccountSession = computed<AccountSession | null>(() => {
  const state = session.value
  return state && state.authenticated && state.verified && !state.needChangePassword && state.subjectId && currentUser.value
    ? state
    : null
})
// 公告、翻译和联机使用同一作用域键，身份或服务器变化时所有依赖方一起失效。
export const accountSessionKey = computed(() => {
  const state = verifiedAccountSession.value
  return state ? [state.serverKey, state.subjectId, state.generation].join('\n') : ''
})
export const accountUser = currentUser
export const accountIsAuthenticated = authenticated
export const accountNeedsPasswordChange = needsPasswordChange
export const accountSessionStatus = computed(() => sessionStatus.value)
export const accountSessionReady = computed(() => bootstrapDone.value)
export const accountIsSyncing = computed(() => isSyncingSession.value)
// 标识本地存在持久化凭据且正在执行自动登录或离线重验，供顶栏/快捷栏头像动效与门禁提示消费。
export const accountAutoLoginInProgress = computed(() => (
  authenticated.value
  && !needsPasswordChange.value
  && !verifiedAccountSession.value
  && (isSyncingSession.value || sessionStatus.value === 'pending' || sessionStatus.value === 'syncing')
))
export const accountLastError = computed(() => lastError.value)
export const accountAvatarUploading = computed(() => avatarUploading.value)
export const accountModalRequestCount = computed(() => accountModalRequestTick.value)
export const accountVerifiedEmail = computed(() => getAccountVerifiedEmail(currentUser.value))

/** 归一化邮箱地址（去除首尾空白并转小写），与服务端唯一约束保持一致。 */
export function normalizeAccountEmail(raw: string): string {
  return raw.trim().toLowerCase()
}

/** 读取服务端已确认的验证邮箱；旧资料中的未验证 email 不计入已绑定状态。 */
export function getAccountVerifiedEmail(user: AccountUser | null | undefined): string {
  return typeof user?.verifiedEmail === 'string' ? user.verifiedEmail.trim() : ''
}

/** 请求主壳层打开账号弹窗；可选指定首次绑定邮箱等目标子视图，消费后自动复位。 */
export function requestOpenAccountModal(target: AccountModalTarget = 'default'): void {
  accountModalTarget.value = target
  accountModalRequestTick.value += 1
}

/** 读取并消费外部唤起账号弹窗时指定的目标子视图。 */
export function consumeAccountModalTarget(): AccountModalTarget {
  const target = accountModalTarget.value
  accountModalTarget.value = 'default'
  return target
}

export class AccountApiError extends Error {
  constructor(
    message: string,
    readonly reason = 'requestFailed',
    readonly retryAfterSeconds = 0,
  ) {
    super(message)
    this.name = 'AccountApiError'
  }
}

const accountErrorLabels: Record<string, string> = {
  invalidRequest: '请求参数无效，请检查后重试。',
  invalid: '账号请求参数无效，请检查后重试。',
  invalidEmail: '邮箱格式无效，请检查后重试。',
  invalidCaptcha: '图形验证码无效或已过期，请刷新后重试。',
  invalidEmailCode: '邮箱验证码无效或已过期，请重试。',
  emailInUse: '该邮箱已被其他账号使用，请更换邮箱。',
  emailAlreadyBound: '当前账号已绑定验证邮箱，不支持重复绑定。',
  emailBindingRequired: '当前账号需先完成邮箱验证绑定。',
  usernameInUse: '该用户名已被使用，请更换。',
  invalidPassword: '密码不符合安全要求，请调整后重试。',
  emailUnavailable: '邮件服务暂不可用或邮箱不可达，请稍后重试。',
  rateLimited: '操作过于频繁，请稍后再试。',
  unauthorized: '登录已失效，请重新登录。',
  passwordRequired: '请先修改账号密码。',
  stale: '账号会话或服务器已切换，请重试。',
  unavailable: '服务器连接尚未初始化。',
  transport: '无法连接账号服务器，请稍后重试。',
  timeout: '账号请求超时，请稍后重试。',
  canceled: '账号请求已取消。',
  readFailed: '账号响应读取失败，请稍后重试。',
  invalidEnvelope: '账号响应格式无效。',
  invalidData: '账号响应字段格式无效。',
}

// =============== 通用状态处理 ===============
// 说明：把后端返回的阶段、结构化 JSON 错误或原始异常统一转换为 AccountApiError；密码与验证码绝不进入错误文本。
const statusOf = (state: AccountSession): AccountStatus => {
  if (state.status && accountStatuses.has(state.status as AccountStatus)) return state.status as AccountStatus
  if (!state.ready) return 'initializing'
  if (!state.authenticated) return 'anonymous'
  if (state.needChangePassword) return 'passwordRequired'
  return state.verified ? 'authenticated' : 'pending'
}

export function parseAccountError(error: unknown): AccountApiError {
  if (error instanceof AccountApiError) return error
  const messageField = error && typeof error === 'object' && 'message' in error ? error.message : ''
  const raw = (typeof error === 'string' ? error : typeof messageField === 'string' ? messageField : String(error ?? '')).trim()
  if (raw.startsWith('{')) {
    try {
      const parsed: unknown = JSON.parse(raw)
      if (parsed && typeof parsed === 'object') {
        const payload = parsed as {reason?: unknown; message?: unknown; retryAfterSeconds?: unknown}
        const reason = typeof payload.reason === 'string' && payload.reason.trim()
          ? payload.reason.trim()
          : 'requestFailed'
        const readableMessage = typeof payload.message === 'string' && payload.message.trim()
          ? payload.message.trim()
          : (accountErrorLabels[reason] || '账号请求失败，请稍后重试。')
        const retryAfterSeconds = typeof payload.retryAfterSeconds === 'number'
          && Number.isFinite(payload.retryAfterSeconds)
          && payload.retryAfterSeconds > 0
          ? Math.ceil(payload.retryAfterSeconds)
          : 0
        return new AccountApiError(readableMessage, reason, retryAfterSeconds)
      }
    } catch {
      // 非 JSON 错误文本回退到纯文本提示
    }
  }
  return new AccountApiError(raw || '账号请求失败，请稍后重试。')
}

const errorMessage = (error: unknown): string => parseAccountError(error).message

const delay = (milliseconds: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, milliseconds))

const hasAccountBridge = (): boolean => (
  Boolean((window as AccountBridgeWindow).go?.system?.AccountService)
)

const stateIdentity = (state: AccountSession | null): string => (
  state?.authenticated ? [state.serverKey, state.subjectId, state.generation].join('\n') : ''
)

// =============== 离线后台退避恢复 ===============
// 说明：当启动自登录因网络/本地服务尚未就绪落入 offline 时，按指数退避在后台自动补验；
//       一旦验证成功、过期、退出或切换账号，立即停止定时器，不产生冗余轮询。
let offlineRetryTimer: ReturnType<typeof setTimeout> | null = null
let offlineRetryAttempt = 0

function cancelOfflineRetry(): void {
  if (offlineRetryTimer !== null) {
    clearTimeout(offlineRetryTimer)
    offlineRetryTimer = null
  }
  offlineRetryAttempt = 0
}

function scheduleOfflineRetry(): void {
  if (!authenticated.value || verifiedAccountSession.value || needsPasswordChange.value) {
    cancelOfflineRetry()
    return
  }
  if (sessionStatus.value !== 'offline' && sessionStatus.value !== 'pending') {
    cancelOfflineRetry()
    return
  }
  if (offlineRetryTimer !== null) return
  const index = Math.min(offlineRetryAttempt, OFFLINE_BACKOFF_DELAYS_MS.length - 1)
  const waitMs = OFFLINE_BACKOFF_DELAYS_MS[index]
  const scheduledRevision = sessionRevision
  offlineRetryTimer = setTimeout(() => {
    offlineRetryTimer = null
    if (scheduledRevision !== sessionRevision || !authenticated.value || verifiedAccountSession.value || needsPasswordChange.value) {
      cancelOfflineRetry()
      return
    }
    offlineRetryAttempt += 1
    void refreshAccountSession({force: true, reason: 'offline-backoff'}).then((result) => {
      if (result.status === 'offline' || result.status === 'pending') {
        scheduleOfflineRetry()
      } else {
        cancelOfflineRetry()
      }
    })
  }, waitMs)
}

function clearLocalSession(nextStatus: AccountStatus = 'anonymous', message = ''): void {
  cancelOfflineRetry()
  authoritativeEpoch++
  localSnapshotSequence++
  sessionRevision++
  userRevision++
  session.value = null
  currentUser.value = null
  sessionStatus.value = nextStatus
  lastError.value = message.trim()
}

// applySessionState 原子更新全局账号状态。
// 说明：身份变化时递增代次并清空旧用户，随后写入新会话、缓存用户、错误提示和服务器地址。
// 边界：只有当前请求代次可以调用；迟到响应由调用方在应用前丢弃。
function applySessionState(state: AccountSession, options: {message?: string; userRevision?: number} = {}): void {
  const previous = session.value
  const previousIdentity = stateIdentity(previous)
  const nextIdentity = stateIdentity(state)
  const identityChanged = nextIdentity !== previousIdentity
  if (identityChanged || Boolean(previous?.authenticated) !== Boolean(state.authenticated)) {
    sessionRevision++
    if (identityChanged) {
      userRevision++
      currentUser.value = null
    }
  }
  // 先校准服务器地址，再发布会话和用户；同步 watcher 立即读取公告作用域时不会拿到旧地址。
  if (state.serverKey) applyServerAddressFromSession(state.serverKey)
  session.value = state
  sessionStatus.value = statusOf(state)
  lastError.value = (options.message ?? '').trim()
  if (!state.authenticated) {
    currentUser.value = null
    cancelOfflineRetry()
  } else if (state.user && (identityChanged || options.userRevision === undefined || options.userRevision === userRevision)) {
    // 身份切换时快照用户属于新身份；同身份则用 revision 防止上传头像前发起的同步覆盖新头像。
    currentUser.value = state.user
  }
  if (state.authenticated && state.verified && !state.needChangePassword && currentUser.value) {
    cancelOfflineRetry()
  } else if (state.needChangePassword) {
    cancelOfflineRetry()
  }
}

// applyAccountUser 直接应用服务器已确认的用户响应，并让旧同步结果失效。
// 说明：登录与头像上传响应本身已包含完整用户，不需要再发一次资料请求。
// 边界：不改变会话身份；会话已被清除时由调用方负责丢弃响应。
function applyAccountUser(user: AccountUser): void {
  userRevision++
  currentUser.value = user
  if (session.value) session.value.user = user
  if (verifiedAccountSession.value) cancelOfflineRetry()
}

// =============== 统一刷新队列 ===============
// 说明：所有需要远端验证或最新用户资料的地方调用 refreshAccountSession；
//       同代次内已有同等或更强（force）的同步在途时直接复用，不重复轰炸 /user/getUserInfo；
//       若在途期间发生会话代次切换（登录/注销/切服）或升级为 force，则在当前轮结束后立刻补跑一次最新同步。
// 边界：网络失败不清除 token；只有后端返回 expired 才表示登录失效。
export interface AccountRefreshResult {
  readonly ok: boolean
  readonly status: AccountStatus
  readonly message: string
}

interface PendingRefreshRequest {
  force: boolean
  reason: string
  revision: number
}

let activeRefreshPromise: Promise<AccountRefreshResult> | null = null
let activeRefreshForce = false
let activeRefreshRevision = -1
let pendingRefresh: PendingRefreshRequest | null = null

export function refreshAccountSession(options: {force?: boolean; reason?: string} = {}): Promise<AccountRefreshResult> {
  const force = Boolean(options.force)
  const reason = options.reason ?? 'manual'
  const currentRevision = sessionRevision

  if (activeRefreshPromise) {
    // 同一代次且当前在途刷新已满足强度要求：直接合并等待，不触发冗余双发。
    if (activeRefreshRevision === currentRevision && (!force || activeRefreshForce) && !pendingRefresh) {
      return activeRefreshPromise
    }
    // 发生代次变更（如 resetAccountSession）或从非强制升级为强制刷新：登记下一轮补跑。
    pendingRefresh = {
      force: Boolean(pendingRefresh?.force || force),
      reason,
      revision: currentRevision,
    }
    return activeRefreshPromise
  }

  pendingRefresh = {force, reason, revision: currentRevision}
  activeRefreshPromise = drainRefreshQueue().finally(() => {
    activeRefreshPromise = null
    activeRefreshForce = false
    activeRefreshRevision = -1
    isSyncingSession.value = false
  })
  return activeRefreshPromise
}

async function drainRefreshQueue(): Promise<AccountRefreshResult> {
  let result: AccountRefreshResult = {ok: false, status: sessionStatus.value, message: lastError.value}
  isSyncingSession.value = true
  try {
    while (pendingRefresh) {
      const next = pendingRefresh
      pendingRefresh = null
      activeRefreshForce = next.force
      activeRefreshRevision = sessionRevision
      result = await refreshAccountOnce(next.force)
    }
    return result
  } finally {
    isSyncingSession.value = false
  }
}

async function refreshAccountOnce(force: boolean): Promise<AccountRefreshResult> {
  if (!hasAccountBridge()) {
    lastError.value = '账号功能需要在戴森球盒子桌面应用中运行（wails dev 或打包应用）。'
    if (!session.value?.authenticated) sessionStatus.value = 'error'
    return {ok: false, status: sessionStatus.value, message: lastError.value}
  }
  const epoch = ++authoritativeEpoch
  const revision = sessionRevision
  const requestUserRevision = userRevision
  if (!session.value) sessionStatus.value = 'syncing'
  try {
    const snapshot = await SyncSession(force)
    if (epoch !== authoritativeEpoch || revision !== sessionRevision) {
      return {ok: false, status: sessionStatus.value, message: '账号会话已切换。'}
    }
    applySessionState(snapshot.session, {message: snapshot.message, userRevision: requestUserRevision})
    return {ok: true, status: sessionStatus.value, message: lastError.value}
  } catch (error) {
    if (epoch !== authoritativeEpoch || revision !== sessionRevision) {
      return {ok: false, status: sessionStatus.value, message: '账号会话已切换。'}
    }
    const message = errorMessage(error)
    lastError.value = message
    if (!session.value?.authenticated) sessionStatus.value = 'error'
    else if (!currentUser.value) sessionStatus.value = 'offline'
    return {ok: false, status: sessionStatus.value, message}
  }
}

// =============== 本地快照轻同步与后端事件对齐 ===============
// syncSessionState 只读取后端本地会话快照，不发起远端验证。
// 说明：仅用于鉴权写操作完成后的状态校对；不递增 authoritativeEpoch，避免打断正在进行的自登录 SyncSession。
// 边界：在途远端同步运行中或代次已变化时直接放弃，不得用旧本地快照覆盖远端验证结果。
async function syncSessionState(expectedRevision = sessionRevision): Promise<void> {
  if (!hasAccountBridge() || activeRefreshPromise) return
  const sequence = ++localSnapshotSequence
  const epoch = authoritativeEpoch
  const requestUserRevision = userRevision
  try {
    const state = await GetSessionState()
    if (sequence !== localSnapshotSequence || epoch !== authoritativeEpoch || expectedRevision !== sessionRevision || activeRefreshPromise) {
      return
    }
    applySessionState(state, {userRevision: requestUserRevision})
  } catch {
    // 同步失败时保留当前状态，下一次统一刷新会再次同步
  }
}

// syncAccountSessionFromBackend 以 Go 后端真实快照为准无闪烁同步前端会话。
// 说明：供论坛/社区/反馈/赞助/公告/通知异常以及 Go 侧 system:accountSession 事件调用；
//       不预先 clearLocalSession，从而在静默续期导致的良性 stale 时不卸载页面，在 401 时完整保留 expired 提示。
export async function syncAccountSessionFromBackend(hint?: AccountSyncHint, hintMessage = ''): Promise<void> {
  if (!hasAccountBridge()) return
  const revisionBefore = sessionRevision
  const requestUserRevision = userRevision
  try {
    const state = await GetSessionState()
    // 读取期间用户已完成重新登录或主动退出，丢弃旧提示。
    if (revisionBefore !== sessionRevision) return

    if (!state.authenticated) {
      authoritativeEpoch++
      const expired = hint === 'unauthorized' || hint === 'expired'
      const nextState = system.AccountSessionState.createFrom({
        ...state,
        status: expired ? 'expired' : (state.status || 'anonymous'),
      })
      const message = expired
        ? (hintMessage.trim() || '登录已失效，请重新登录。')
        : hintMessage.trim()
      applySessionState(nextState, {message, userRevision: requestUserRevision})
      return
    }

    if (state.needChangePassword) {
      authoritativeEpoch++
      applySessionState(state, {
        message: hintMessage.trim() || '请先修改账号密码。',
        userRevision: requestUserRevision,
      })
      return
    }

    if (state.verified) {
      const sameIdentity = stateIdentity(state) === stateIdentity(session.value)
      if (sameIdentity && verifiedAccountSession.value && currentUser.value) {
        // 后端仍是同一有效已验证会话（例如并发静默续期触发的良性 stale），不清空界面、不闪弹窗。
        if (state.user && requestUserRevision === userRevision) {
          currentUser.value = state.user
        }
        return
      }
      authoritativeEpoch++
      applySessionState(state, {userRevision: requestUserRevision})
      if (!currentUser.value) {
        void refreshAccountSession({force: false, reason: `backend-sync:${hint ?? 'verified'}`})
      }
      return
    }

    // 后端仍持有 token 但尚未验证：更新状态并触发远端核验。
    authoritativeEpoch++
    applySessionState(state, {message: hintMessage.trim(), userRevision: requestUserRevision})
    void refreshAccountSession({force: true, reason: `backend-sync:${hint ?? 'pending'}`})
  } catch {
    // 读本地快照失败时保留现有界面，由后续同步或聚焦重试恢复。
  }
}

// syncNotificationSession 职责：把后台通知流发现的过期或改密同步到界面；使用：通知会话事件或请求失败后；边界：不覆盖切号后的界面或已验证的账号资料。
export async function syncNotificationSession(expectedKey: string): Promise<void> {
  if (!expectedKey || accountSessionKey.value !== expectedKey || !hasAccountBridge()) return
  await syncAccountSessionFromBackend('expired')
}

// installAccountSessionSync 订阅 Go 后端主动广播的账号会话变更事件。
// 说明：无论 401/409/切服发生在社区预热、媒体代理、通知流还是翻译中，前端都能第一时间对齐，不再滞后或假在线。
export function installAccountSessionSync(): () => void {
  const runtime = window as AccountBridgeWindow
  if (typeof runtime.runtime?.EventsOnMultiple !== 'function') {
    return () => undefined
  }
  const dispose = EventsOn(ACCOUNT_SESSION_RUNTIME_EVENT, (reason: string, message: string) => {
    const normalized = String(reason ?? '').trim() as AccountSyncHint
    const readableMessage = typeof message === 'string' ? message.trim() : ''
    // 登录/注销在途时，Go 侧 beginLoginRequest / beginLogoutRequest / Login 成功本身会触发事件，由当前 RPC 返回原子落盘。
    if (activeAuthTransition === 'login' && (normalized === 'cleared' || normalized === 'verified' || normalized === 'passwordRequired')) {
      return
    }
    if (activeAuthTransition === 'logout' && normalized === 'cleared') {
      return
    }
    // 远端 SyncSession 已在途时，verified 广播由即将返回的快照统一应用，避免提前递增代次使调用方拿到“会话已切换”。
    if (normalized === 'verified' && activeRefreshPromise) {
      return
    }
    if (
      normalized === 'expired'
      || normalized === 'passwordRequired'
      || normalized === 'serverSwapped'
      || normalized === 'cleared'
      || normalized === 'verified'
    ) {
      void syncAccountSessionFromBackend(normalized, readableMessage)
    }
  })
  return () => {
    dispose()
  }
}

// =============== 启动引导与离线恢复 ===============
// 说明：应用启动时等待后端基础设施就绪，校准服务器地址；若存在已保存 token 则自动完成远端会话验证并在离线时启动后台指数退避重连。
// 边界：引导只并发执行一次；无 token 时立即结束引导，不向服务端发多余验证请求。
let bootstrapPromise: Promise<void> | null = null

export function bootstrapAccountSession(): Promise<void> {
  bootstrapPromise ??= runBootstrap()
  return bootstrapPromise
}

async function runBootstrap(): Promise<void> {
  if (sessionStatus.value === 'idle') sessionStatus.value = 'initializing'
  let readyState: AccountSession | null = null
  for (let attempt = 0; attempt < 60; attempt += 1) {
    if (!hasAccountBridge()) {
      await delay(100)
      continue
    }
    try {
      const state = await GetSessionState()
      if (state.ready) {
        readyState = state
        applySessionState(state, {userRevision})
        break
      }
    } catch {
      // Wails startup 与前端挂载并发，后端基础设施可能尚未初始化，短暂等待后重试
    }
    await delay(150)
  }
  if (!readyState) {
    bootstrapPromise = null
    lastError.value = '账号服务初始化超时，可稍后在账号入口重试。'
    if (!session.value?.authenticated) sessionStatus.value = 'error'
    // Wails 桥接存在但后端尚未就绪时保持 ready=false，窗口聚焦或打开账号入口会再次引导；
    // 纯浏览器预览没有桥接，则标记引导结束，避免每次打开账号入口都重复等待。
    bootstrapDone.value = !hasAccountBridge()
    return
  }

  // 若会话快照尚未校准服务器地址，则补读配置；已由 serverKey 校准时无需额外查库。
  if (!serverAddressReady.value) {
    await loadServerAddress(true)
  }

  // 本地无持久化 token：确定为未登录态，直接结束引导，避免无效动效闪烁与多余同步。
  if (!readyState.authenticated) {
    bootstrapDone.value = true
    return
  }

  // 本地已持有 token：执行自动登录验证；首次短暂网络抖动快速补试一次，持续离线则交由后台指数退避接管。
  let result = await refreshAccountSession({force: true, reason: 'bootstrap'})
  if (result.status === 'offline') {
    await delay(900)
    if (authenticated.value && !verifiedAccountSession.value && !needsPasswordChange.value) {
      result = await refreshAccountSession({force: true, reason: 'bootstrap-retry'})
    }
  }
  bootstrapDone.value = true
  if (result.status === 'offline' || result.status === 'pending') {
    scheduleOfflineRetry()
  }
}

// nudgeAccountRecovery 供窗口聚焦（focus）与网络恢复（online）统一触发自愈。
// 说明：覆盖启动超时（error / 未就绪）以及离线待验证（offline / pending），立即重试并重置退避节奏。
export function nudgeAccountRecovery(reason = 'focus-retry'): void {
  if (!hasAccountBridge()) return
  if (!bootstrapDone.value || sessionStatus.value === 'error' || sessionStatus.value === 'initializing') {
    if (!bootstrapPromise) void bootstrapAccountSession()
    return
  }
  const status = sessionStatus.value
  if (authenticated.value && !needsPasswordChange.value && (status === 'offline' || status === 'pending' || !verifiedAccountSession.value)) {
    cancelOfflineRetry()
    void refreshAccountSession({force: true, reason}).then((result) => {
      if (result.status === 'offline' || result.status === 'pending') {
        scheduleOfflineRetry()
      }
    })
  }
}

// =============== 后端调用与会话同步 ===============
// 说明：鉴权写操作捕获会话代次，完成后按需用本地快照校对状态；公开接口（验证码/注册）与登录接口显式关闭尾随快照，
//       避免和在途自登录竞争或覆盖原子登录结果。
async function callAccount<T>(action: () => Promise<T>, options: {syncAfter?: boolean} = {}): Promise<T> {
  const {syncAfter = true} = options
  const revision = sessionRevision
  if (!hasAccountBridge()) {
    throw new AccountApiError('账号功能需要在戴森球盒子桌面应用中运行（wails dev 或打包应用）。')
  }

  try {
    const result = await action()
    if (revision !== sessionRevision) throw new AccountApiError('账号会话已切换。', 'stale')
    return result
  } catch (error) {
    throw parseAccountError(error)
  } finally {
    if (syncAfter && revision === sessionRevision) await syncSessionState(revision)
  }
}

// =============== 公开认证接口 ===============
// 说明：验证码、发码、注册、重置密码与登录不携带 token；公开接口严禁触发尾随 syncSessionState 干扰自动登录。
export function fetchCaptcha(): Promise<CaptchaInfo> {
  return callAccount(() => GetCaptcha(), {syncAfter: false})
}

// sendEmailCode 发送匿名邮箱验证码（注册或重置密码），发码阶段强制校验图形验证码。
export function sendEmailCode(payload: {
  purpose: EmailCodePurpose
  email: string
  captchaId: string
  captcha: string
}): Promise<EmailCodeReceipt> {
  return callAccount(
    () => SendEmailCode(system.AccountSendEmailCodeRequest.createFrom({
      purpose: payload.purpose,
      email: normalizeAccountEmail(payload.email),
      captchaId: payload.captchaId.trim(),
      captcha: payload.captcha.trim(),
    })),
    {syncAfter: false},
  )
}

// registerAccount 按邮箱验证契约创建账号，注册成功后不会自动登录。
export function registerAccount(payload: {
  username: string
  password: string
  nickName?: string
  email: string
  emailCode: string
}): Promise<AccountUser> {
  return callAccount(
    () => Register(system.AccountRegisterRequest.createFrom({
      username: payload.username.trim(),
      password: payload.password,
      ...(payload.nickName?.trim() ? {nickName: payload.nickName.trim()} : {}),
      email: normalizeAccountEmail(payload.email),
      emailCode: payload.emailCode.trim(),
    })),
    {syncAfter: false},
  )
}

// resetAccountPassword 凭已验证邮箱与 6 位邮箱验证码重置密码；无需登录与原密码。
export function resetAccountPassword(payload: {
  email: string
  emailCode: string
  newPassword: string
}): Promise<void> {
  return callAccount(
    () => ResetPassword(system.AccountResetPasswordRequest.createFrom({
      email: normalizeAccountEmail(payload.email),
      emailCode: payload.emailCode.trim(),
      newPassword: payload.newPassword,
    })),
    {syncAfter: false},
  )
}

// sendBindEmailCode 向当前已登录且尚未绑定邮箱的用户发送首次绑定验证码。
export function sendBindEmailCode(email: string): Promise<EmailCodeReceipt> {
  return callAccount(
    () => SendBindEmailCode(system.AccountSendBindEmailCodeRequest.createFrom({
      email: normalizeAccountEmail(email),
    })),
  )
}

// bindAccountEmail 提交 6 位邮箱验证码完成首次绑定，成功后立即同步全局账号用户快照。
export async function bindAccountEmail(email: string, emailCode: string): Promise<AccountUser> {
  const revision = sessionRevision
  const userID = currentUser.value?.ID
  const user = await callAccount(
    () => BindEmail(system.AccountBindEmailRequest.createFrom({
      email: normalizeAccountEmail(email),
      emailCode: emailCode.trim(),
    })),
  )
  if (revision !== sessionRevision || !accountIsAuthenticated.value || (userID && user.ID !== userID)) {
    throw new AccountApiError('账号会话已变化，请重新打开账号窗口确认绑定状态。', 'stale')
  }
  applyAccountUser(user)
  return user
}

// loginAccount 登录，token 由后端保存；直接原子应用登录响应附带的会话快照与用户资料，不依赖额外 GetSessionState IPC。
export async function loginAccount(payload: {
  username: string
  password: string
  captcha?: string
  captchaId?: string
}): Promise<system.AccountLoginResult> {
  clearLocalSession()
  const revision = sessionRevision
  activeAuthTransition = 'login'
  try {
    const result = await callAccount(
      () => Login(system.AccountLoginRequest.createFrom(payload)),
      {syncAfter: false},
    )
    if (revision === sessionRevision) {
      authoritativeEpoch++
      if (result.session) applySessionState(result.session, {userRevision})
      if (result.user) applyAccountUser(result.user)
      if (!accountIsAuthenticated.value) {
        await refreshAccountSession({force: true, reason: 'login'})
      }
    }
    return result
  } finally {
    if (activeAuthTransition === 'login') activeAuthTransition = null
  }
}

// =============== 头像即时上传 ===============
// 说明：上传状态由模块共享，关闭弹窗也继续完成；服务器返回用户后直接更新全局资料。
// 边界：失败保留当前头像；会话切换后丢弃旧响应，重复调用不会再次上传。
export async function uploadAccountAvatar(file: File): Promise<AccountUser> {
  if (avatarUploading.value) throw new AccountApiError('头像正在上传，请稍候。')
  if (!['image/jpeg', 'image/png', 'image/webp'].includes(file.type) || !file.size || file.size > 2 * 1024 * 1024) {
    throw new AccountApiError('请选择不超过 2 MiB 的 JPEG、PNG 或 WebP 图片。')
  }
  avatarUploading.value = true
  const revision = sessionRevision
  const userID = currentUser.value?.ID
  try {
    const content = await new Promise<string>((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => typeof reader.result === 'string'
        ? resolve(reader.result.slice(reader.result.indexOf(',') + 1))
        : reject(new AccountApiError('读取图片失败，请重新选择图片重试。'))
      reader.onerror = () => reject(new AccountApiError('读取图片失败，请重新选择图片重试。'))
      reader.onabort = () => reject(new AccountApiError('读取图片已取消，请重新选择图片重试。'))
      reader.readAsDataURL(file)
    })
    if (revision !== sessionRevision) throw new AccountApiError('账号会话已切换，请重新选择图片。')
    const user = await callAccount(() => UploadAvatar(file.name, content))
    if (revision !== sessionRevision || !accountIsAuthenticated.value || user.ID !== userID) {
      throw new AccountApiError('账号会话已变化，请重新打开资料页确认头像。')
    }
    applyAccountUser(user)
    return user
  } finally {
    avatarUploading.value = false
  }
}

// updateSelfInfo 保存后发布 Go 会话快照中的用户资料，供所有视图直接订阅。
// 说明：仅提交昵称、头像清空和手机号，不提交 email；省略字段保持原值，回执只应用于原会话。
export async function updateSelfInfo(payload: {
  nickName?: string
  headerImg?: ''
  phone?: string
}): Promise<AccountUser | null> {
  const revision = sessionRevision
  await callAccount(() => SetSelfInfo(system.AccountSelfInfoRequest.createFrom(payload)))
  if (revision !== sessionRevision) return null
  if (currentUser.value) {
    // Go 已将成功提交的字段写入会话镜像。同步到共享用户并拒绝更早启动的远端资料读取。
    const confirmed = Object.fromEntries(Object.entries(payload).filter(([, value]) => value !== undefined))
    applyAccountUser(system.AccountUser.createFrom({...currentUser.value, ...confirmed}))
    return currentUser.value
  }
  const result = await refreshAccountSession({force: true, reason: 'profile'})
  return result.ok && revision === sessionRevision ? currentUser.value : null
}

// updateSelfSetting 覆盖保存个人界面配置。
export function updateSelfSetting(settings: Record<string, unknown>): Promise<void> {
  return callAccount(() => SetSelfSetting(settings))
}

// changeAccountPassword 使用当前密码修改账户密码。
export function changeAccountPassword(password: string, newPassword: string): Promise<void> {
  return callAccount(() => ChangePassword(system.AccountChangePasswordRequest.createFrom({password, newPassword})))
}

// logoutAccount 请求注销；后端无论请求结果如何都会清除已保存的 token。
export async function logoutAccount(): Promise<void> {
  // 全局响应式状态是唯一订阅源；清空后依赖页面通过 accountSessionKey、accountUser 等自动失效。
  clearLocalSession()
  activeAuthTransition = 'logout'
  try {
    await callAccount(() => Logout(), {syncAfter: false})
  } finally {
    if (activeAuthTransition === 'logout') activeAuthTransition = null
  }
}

// resetAccountSession 仅用于服务器地址切换后清空前端会话，随后按新代次同步后端快照。
export function resetAccountSession(): void {
  clearLocalSession()
  void refreshAccountSession({reason: 'server-changed'})
}

// resolveAvatarUrl 把账号头像字段解析为可直接渲染的绝对地址。
// 说明：相对路径属于账号服务器，不能落到 Wails 本地资源根；地址未加载完成时返回空串，由调用方回退到图标或首字母。
// 边界：只接受 http/https，拒绝带账号信息的地址和协议相对地址；不附带 token。
export function resolveAvatarUrl(raw: string | undefined, serverAddress: string, ready: boolean): string {
  const value = raw?.trim() ?? ''
  if (!value || !ready || value.startsWith('//')) return ''
  try {
    const url = new URL(value, `${serverAddress}/`)
    // 旧账号未设置头像时，服务端会返回这张公共占位图，界面统一使用盒子默认头像。
    if (url.host === 'qmplusimg.henrongyi.top' && url.pathname === '/gva_header.jpg') return ''
    return ['http:', 'https:'].includes(url.protocol) && !url.username && !url.password ? url.href : ''
  } catch {
    return ''
  }
}
