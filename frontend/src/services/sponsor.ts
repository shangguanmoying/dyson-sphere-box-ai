import * as sponsorBindings from '../../wailsjs/go/sponsor/SponsorService'
import {sponsor as sponsorModels} from '../../wailsjs/go/models'
import {accountSessionKey, syncAccountSessionFromBackend} from '../pages/services/account'
import type {
  SponsorAcknowledgmentItem,
  SponsorAcknowledgmentsPage,
  SponsorAcknowledgmentTierGroup,
  SponsorAcknowledgmentVisibility,
  SponsorCatalogLevel,
  SponsorCatalogResult,
  SponsorCheckoutResult,
  SponsorMembershipState,
  SponsorMyAcknowledgment,
  SponsorPublicLevel,
  SponsorVerification,
} from '../types/sponsor'

// =============== 赞助模块 Wails 服务封装 ===============
// 说明：统一注入已验证账号 sessionKey、校验并发切号、归一化响应数据并标准化结构化错误（含 429 认领冷却秒数）。
// 使用：由 useSponsorCard 与后续需要读取赞助权益的页面调用。
// 边界：不持有账号凭据，不直接访问应用服务器；遇到登录失效或强制改密时同步重置前端账号会话。

export class SponsorError extends Error {
  constructor(
    readonly reason: string,
    message: string,
    readonly retryAfterSeconds = 0,
  ) {
    super(message)
    this.name = 'SponsorError'
  }
}

const errorLabels: Record<string, string> = {
  invalid: '赞助请求参数无效。',
  invalidInput: '提交的致谢参数无效，请检查后重试。',
  invalidText: '署名或星际寄语不符合格式规范，请使用单行纯文本且不包含联系方式或链接。',
  sponsorRequired: '需要有效的赞助权益后才可加入致谢名单。',
  tributeNotAllowed: '当前赞助权益暂不支持设置星际寄语。',
  unsupported: '当前服务器暂未提供该赞助功能。',
  timeout: '赞助服务请求超时，请稍后重试。',
  stale: '账号会话已切换。',
  canceled: '请求已取消。',
  unauthorized: '登录已失效，请重新登录。',
  passwordRequired: '请先在账号窗口修改密码。',
  rateLimited: '认领过于频繁，请稍后再试。',
  unavailable: '赞助服务暂不可用，请稍后重试。',
}

interface SponsorBridgeWindow extends Window {
  go?: {
    sponsor?: {
      SponsorService?: Record<string, unknown>
    }
  }
}

function normalizeSponsorError(error: unknown): SponsorError {
  if (error instanceof SponsorError) return error
  const messageField = error && typeof error === 'object' && 'message' in error ? error.message : ''
  const raw = typeof error === 'string' ? error : typeof messageField === 'string' ? messageField : ''
  let payload: {reason?: unknown; message?: unknown; retryAfterSeconds?: unknown} = {}
  try {
    const parsed: unknown = JSON.parse(raw)
    if (parsed && typeof parsed === 'object') {
      payload = parsed as {reason?: unknown; message?: unknown; retryAfterSeconds?: unknown}
    }
  } catch {
    // 非结构化异常走默认错误映射
  }
  const reason = typeof payload.reason === 'string' && payload.reason.trim()
    ? payload.reason.trim()
    : 'requestFailed'
  const message = typeof payload.message === 'string' && payload.message.trim()
    ? payload.message.trim()
    : errorLabels[reason] || '赞助请求失败，请稍后重试。'
  const retryAfterSeconds = typeof payload.retryAfterSeconds === 'number' && Number.isFinite(payload.retryAfterSeconds) && payload.retryAfterSeconds > 0
    ? Math.ceil(payload.retryAfterSeconds)
    : 0
  return new SponsorError(reason, message, retryAfterSeconds)
}

function assertSponsorBridge(method: keyof typeof sponsorBindings): void {
  const bridge = (window as SponsorBridgeWindow).go?.sponsor?.SponsorService
  if (typeof bridge?.[method] !== 'function') {
    throw new SponsorError('unsupported', '赞助功能需要在戴森球盒子桌面应用中运行（wails dev 或打包应用）。')
  }
}

function normalizeMembershipState(raw: string | undefined): SponsorMembershipState {
  if (raw === 'unlocked' || raw === 'bound_pending' || raw === 'unbound') {
    return raw
  }
  return 'unbound'
}

function normalizeCatalogLevels(raw: readonly sponsorModels.CatalogLevel[] | undefined): SponsorCatalogLevel[] {
  return (raw ?? []).map((item) => ({
    level: Number(item.level ?? 0),
    code: String(item.code ?? ''),
    name: String(item.name ?? ''),
    description: String(item.description ?? ''),
    minAmountCents: Number(item.minAmountCents ?? 0),
    hasPlanId: Boolean(item.hasPlanId),
  }))
}

function normalizeAcknowledgmentVisibility(raw: string | undefined): SponsorAcknowledgmentVisibility {
  if (raw === 'named' || raw === 'anonymous' || raw === 'hidden') {
    return raw
  }
  return 'hidden'
}

function normalizeAcknowledgmentsPage(raw: sponsorModels.AcknowledgmentsResult): SponsorAcknowledgmentsPage {
  const list: SponsorAcknowledgmentTierGroup[] = (raw.list ?? []).map((group) => {
    const sponsors: SponsorAcknowledgmentItem[] = (group.sponsors ?? []).map((item) => {
      const anonymous = Boolean(item.anonymous)
      return {
        displayName: String(item.displayName ?? ''),
        avatar: anonymous ? '' : String(item.avatar ?? '').trim(),
        anonymous,
        message: anonymous ? '' : String(item.message ?? ''),
      }
    })
    return {
      level: Number(group.level ?? 0),
      code: String(group.code ?? ''),
      name: String(group.name ?? ''),
      minAmountCents: Number(group.minAmountCents ?? 0),
      totalSponsors: Number(group.totalSponsors ?? 0),
      sponsors,
    }
  })

  return {
    page: Number(raw.page ?? 1),
    pageSize: Number(raw.pageSize ?? 20),
    total: Number(raw.total ?? 0),
    list,
    asOf: String(raw.asOf ?? ''),
  }
}

function normalizeMyAcknowledgment(raw: sponsorModels.MyAcknowledgmentResult): SponsorMyAcknowledgment {
  return {
    eligible: Boolean(raw.eligible),
    canSetMessage: Boolean(raw.canSetMessage),
    listed: Boolean(raw.listed),
    visibility: normalizeAcknowledgmentVisibility(raw.visibility),
    displayName: String(raw.displayName ?? ''),
    message: String(raw.message ?? ''),
  }
}

function normalizeVerification(raw: sponsorModels.VerificationResult): SponsorVerification {
  const binding = raw.binding ?? sponsorModels.Binding.createFrom()
  const membership = raw.membership ?? sponsorModels.Membership.createFrom()
  const levels: SponsorPublicLevel[] = (raw.levels ?? []).map((item) => ({
    level: Number(item.level ?? 0),
    code: String(item.code ?? ''),
    name: String(item.name ?? ''),
    description: String(item.description ?? ''),
    minAmountCents: Number(item.minAmountCents ?? 0),
    planId: String(item.planId ?? ''),
    hasPlanId: Boolean(item.hasPlanId),
    entitlements: Array.isArray(item.entitlements) ? item.entitlements.map(String) : [],
  }))

  return {
    userId: Number(raw.userId ?? 0),
    binding: {
      bound: Boolean(binding.bound),
      provider: String(binding.provider || 'afdian'),
      afdianUserId: String(binding.afdianUserId ?? ''),
      afdianName: String(binding.afdianName ?? ''),
      boundAt: typeof binding.boundAt === 'string' && binding.boundAt.trim() ? binding.boundAt : null,
      canUnbind: Boolean(binding.canUnbind),
    },
    membership: {
      state: normalizeMembershipState(membership.state),
      isActive: Boolean(membership.isActive),
      isPermanent: Boolean(membership.isPermanent),
      level: Number(membership.level ?? 0),
      levelCode: String(membership.levelCode ?? ''),
      levelName: String(membership.levelName ?? ''),
      accumulatedCents: Number(membership.accumulatedCents ?? 0),
      thresholdCents: Number(membership.thresholdCents ?? 0),
      nextLevelCents: typeof membership.nextLevelCents === 'number' && Number.isFinite(membership.nextLevelCents)
        ? membership.nextLevelCents
        : null,
      remainingCents: Number(membership.remainingCents ?? 0),
      entitlements: Array.isArray(membership.entitlements) ? membership.entitlements.map(String) : [],
      unlockedAt: typeof membership.unlockedAt === 'string' && membership.unlockedAt.trim() ? membership.unlockedAt : null,
    },
    levels,
  }
}

async function runSponsorCall<T>(
  method: keyof typeof sponsorBindings,
  action: (sessionKey: string) => Promise<T>,
): Promise<T> {
  const sessionKey = accountSessionKey.value
  if (!sessionKey) {
    throw new SponsorError('unauthorized', errorLabels.unauthorized)
  }
  assertSponsorBridge(method)
  try {
    const result = await action(sessionKey)
    if (sessionKey !== accountSessionKey.value) {
      throw new SponsorError('stale', errorLabels.stale)
    }
    return result
  } catch (error) {
    if (sessionKey !== accountSessionKey.value) {
      throw new SponsorError('stale', errorLabels.stale)
    }
    const failure = normalizeSponsorError(error)
    if (failure.reason === 'unauthorized' || failure.reason === 'passwordRequired' || failure.reason === 'stale') {
      void syncAccountSessionFromBackend(failure.reason, failure.message)
    }
    throw failure
  }
}

// =============== 公开赞助调用接口 ===============
// 说明：提供游客匿名目录查询，以及已登录态的权益核验、创建跳链与手动订单认领。

/** 匿名查询服务端当前启用的赞助档位目录，无需账号登录。 */
export async function fetchSponsorCatalog(): Promise<SponsorCatalogResult> {
  assertSponsorBridge('Catalog')
  try {
    const result = await sponsorBindings.Catalog()
    return {
      levels: normalizeCatalogLevels(result?.levels),
    }
  } catch (error) {
    throw normalizeSponsorError(error)
  }
}

/** 查询当前账号的赞助绑定状态、权益快照与服务端启用的档位目录。 */
export async function verifySponsor(): Promise<SponsorVerification> {
  const result = await runSponsorCall('Verify', (sessionKey) =>
    sponsorBindings.Verify(sponsorModels.VerifyRequest.createFrom({sessionKey})),
  )
  return normalizeVerification(result)
}

/** 创建爱发电赞助收银台跳链；固定档传正整数 level，自选金额不传 level/planId。 */
export async function createSponsorCheckout(options: {
  level?: number
  planId?: string
} = {}): Promise<SponsorCheckoutResult> {
  const payload: {sessionKey?: string; level?: number; planId?: string} = {}
  if (typeof options.level === 'number' && options.level > 0) {
    payload.level = Math.trunc(options.level)
  } else if (typeof options.planId === 'string' && options.planId.trim()) {
    payload.planId = options.planId.trim()
  }

  const result = await runSponsorCall('Checkout', (sessionKey) =>
    sponsorBindings.Checkout(sponsorModels.CheckoutRequest.createFrom({...payload, sessionKey})),
  )
  return {
    checkoutUrl: String(result.checkoutUrl ?? '').trim(),
    customOrderId: String(result.customOrderId ?? '').trim(),
    expireAt: String(result.expireAt ?? '').trim(),
  }
}

/** 匿名分页查询公开赞助致谢名单，无需账号登录。 */
export async function fetchSponsorAcknowledgments(options: {
  page?: number
  pageSize?: number
} = {}): Promise<SponsorAcknowledgmentsPage> {
  assertSponsorBridge('Acknowledgments')
  try {
    const result = await sponsorBindings.Acknowledgments(
      sponsorModels.AcknowledgmentsRequest.createFrom({
        page: options.page ?? 1,
        pageSize: options.pageSize ?? 20,
      }),
    )
    return normalizeAcknowledgmentsPage(result)
  } catch (error) {
    throw normalizeSponsorError(error)
  }
}

/** 读取当前已验证账号的致谢上榜资格与个人展示意愿。 */
export async function fetchMySponsorAcknowledgment(): Promise<SponsorMyAcknowledgment> {
  const result = await runSponsorCall('GetMyAcknowledgment', (sessionKey) =>
    sponsorBindings.GetMyAcknowledgment(sponsorModels.MyAcknowledgmentRequest.createFrom({sessionKey})),
  )
  return normalizeMyAcknowledgment(result)
}

/** 完整替换当前已验证账号的致谢展示方式、公开署名与星际寄语。 */
export async function updateMySponsorAcknowledgment(payload: {
  visibility: SponsorAcknowledgmentVisibility
  displayName?: string
  message?: string
}): Promise<SponsorMyAcknowledgment> {
  const result = await runSponsorCall('UpdateMyAcknowledgment', (sessionKey) =>
    sponsorBindings.UpdateMyAcknowledgment(
      sponsorModels.UpdateMyAcknowledgmentRequest.createFrom({
        sessionKey,
        visibility: payload.visibility,
        displayName: payload.visibility === 'named' ? (payload.displayName ?? '') : '',
        message: payload.visibility === 'named' ? (payload.message ?? '') : '',
      }),
    ),
  )
  return normalizeMyAcknowledgment(result)
}

/** 提交爱发电成功订单号认领绑定关系，成功后返回最新赞助快照。 */
export async function claimSponsorOrder(outTradeNo: string): Promise<SponsorVerification> {
  const trimmed = outTradeNo.trim()
  const result = await runSponsorCall('Claim', (sessionKey) =>
    sponsorBindings.Claim(sponsorModels.ClaimRequest.createFrom({sessionKey, outTradeNo: trimmed})),
  )
  return normalizeVerification(result)
}
