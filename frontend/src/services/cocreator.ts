import * as bindings from '../../wailsjs/go/cocreator/CoCreatorService'
import {cocreator as models} from '../../wailsjs/go/models'
import {accountSessionKey, syncAccountSessionFromBackend} from '../pages/services/account'
import {
  COCREATOR_ACCENT_THEMES, COCREATOR_DIRECTIONS, COCREATOR_PRIVILEGES, COCREATOR_PROJECT_KINDS,
  COCREATOR_SOCIAL_PLATFORMS, isSafeCoCreatorHttpsUrl,
  type CoCreatorDirection, type CoCreatorPrivilege, type CoCreatorProfile,
  type CoCreatorState,
  type UpdateCoCreatorProfileRequest, type UserGovernanceStatus,
} from '../types/cocreator'

// =============== Wails 调用与中文错误 ===============
// 说明：所有操作使用桌面桥。切换账号或服务器时丢弃旧会话的回执。

export class CoCreatorError extends Error {
  public constructor(public readonly reason: string, message: string) {
    super(message)
    this.name = 'CoCreatorError'
  }
}

const errorMessages: Readonly<Record<string, string>> = {
  invalid: '提交内容不符合要求，请检查后重试。',
  rateLimited: '操作过于频繁，请稍后重试。',
  invalidPinnedPost: '最多可置顶两篇本人已公开的帖子，请检查所选帖子。',
  forbidden: '当前账号无权执行此操作。',
  cannotModifySelf: '无法对本人执行此治理操作。',
  protectedTarget: '目标账号受保护，无法执行此治理操作。',
  protectedUser: '目标账号受保护，无法执行此治理操作。',
  notFound: '目标账号或记录不存在。',
  conflict: '目标状态已变化，请刷新后重试。',
  unavailable: '共创或治理服务暂不可用，请稍后重试。',
  unsupported: '当前服务器暂未提供此共创或社区治理功能。',
  bridgeUnsupported: '当前客户端运行进程尚未包含共创接口，请重启客户端。',
  unauthorized: '请重新登录并完成账号验证。',
  passwordRequired: '请先在账号窗口修改密码。',
  stale: '账号会话已切换，请重试。',
  timeout: '请求超时，请稍后重试。',
  canceled: '请求已取消。',
  requestFailed: '连接共创或社区治理服务失败，请稍后重试。',
}

export function coCreatorErrorMessage(reason: string): string {
  return Object.hasOwn(errorMessages, reason) ? errorMessages[reason] : errorMessages.requestFailed
}

export function isCoCreatorUnsupported(error: unknown): boolean {
  return error instanceof CoCreatorError && ['unsupported', 'bridgeUnsupported'].includes(error.reason)
}

function normalizeError(error: unknown): CoCreatorError {
  if (error instanceof CoCreatorError) return error
  const raw = typeof error === 'string' ? error : error instanceof Error ? error.message : ''
  try {
    const data: unknown = JSON.parse(raw)
    if (data && typeof data === 'object' && 'reason' in data && typeof data.reason === 'string') {
      const message = 'message' in data && typeof data.message === 'string' && data.message.trim()
      return new CoCreatorError(data.reason, message || coCreatorErrorMessage(data.reason))
    }
  } catch {
    // 非结构化桥接失败使用本地提示。
  }
  return new CoCreatorError('requestFailed', errorMessages.requestFailed)
}

async function call<T>(method: keyof typeof bindings, invoke: () => Promise<T>): Promise<T> {
  const sessionKey = accountSessionKey.value
  if (!sessionKey) throw new CoCreatorError('unauthorized', errorMessages.unauthorized)
  const native = (window as Window & {
    go?: {cocreator?: {CoCreatorService?: Partial<Record<keyof typeof bindings, unknown>>}}
  }).go?.cocreator?.CoCreatorService
  if (typeof native?.[method] !== 'function') throw new CoCreatorError('bridgeUnsupported', errorMessages.bridgeUnsupported)
  try {
    const result = await invoke()
    if (sessionKey !== accountSessionKey.value) throw new CoCreatorError('stale', errorMessages.stale)
    return result
  } catch (error) {
    if (sessionKey !== accountSessionKey.value) throw new CoCreatorError('stale', errorMessages.stale)
    const failure = normalizeError(error)
    if (failure.reason === 'unauthorized' || failure.reason === 'passwordRequired' || failure.reason === 'stale') {
      void syncAccountSessionFromBackend(failure.reason, failure.message)
    }
    throw failure
  }
}

// =============== 资料映射 ===============
// 说明：将 Go 的可空集合归一为空数组，按协议保护公开链接。

export function normalizeCoCreatorDirections(values?: string[] | null): CoCreatorDirection[] {
  return (values ?? []).filter((value): value is CoCreatorDirection =>
    COCREATOR_DIRECTIONS.some((direction) => direction.value === value))
}

export function normalizeCoCreatorPrivileges(values?: string[] | null): CoCreatorPrivilege[] {
  return (values ?? []).filter((value): value is CoCreatorPrivilege =>
    COCREATOR_PRIVILEGES.some((privilege) => privilege === value))
}

export function normalizeCoCreatorProfile(raw: models.CoCreatorProfileDTO): CoCreatorProfile {
  return {
    pinnedPostIds: raw.pinnedPostIds ?? [],
    tagline: raw.tagline ?? '',
    bio: raw.bio ?? '',
    specialtyTags: raw.specialtyTags ?? [],
    accentTheme: COCREATOR_ACCENT_THEMES.find((theme) => theme.value === raw.accentTheme)?.value ?? 'default',
    projects: (raw.projects ?? []).filter(({url}) => isSafeCoCreatorHttpsUrl(url)).map((project) => ({
      ...project,
      kind: COCREATOR_PROJECT_KINDS.find((kind) => kind.value === project.kind)?.value ?? 'other',
    })),
    socialLinks: (raw.socialLinks ?? []).filter(({url}) => isSafeCoCreatorHttpsUrl(url)).map((link) => ({
      ...link,
      platform: COCREATOR_SOCIAL_PLATFORMS.find((platform) => platform.value === link.platform)?.value ?? 'website',
    })),
  }
}

function normalizeState(raw: models.CoCreatorStateDTO): CoCreatorState {
  const membership = raw.membership
  return {
    ...raw,
    membership: membership ? {
      ...membership,
      directions: normalizeCoCreatorDirections(membership.directions),
      privileges: normalizeCoCreatorPrivileges(membership.privileges),
      assignedRoles: membership.assignedRoles ?? [],
    } : null,
    profile: raw.profile ? normalizeCoCreatorProfile(raw.profile) : null,
  }
}

// =============== 共创与账号治理服务 ===============

export async function getCoCreatorState(): Promise<CoCreatorState> {
  return normalizeState(await call('GetState', bindings.GetState))
}

export async function getCoCreatorProfile(): Promise<CoCreatorProfile> {
  return normalizeCoCreatorProfile(await call('GetProfile', bindings.GetProfile))
}

export async function updateCoCreatorProfile(input: UpdateCoCreatorProfileRequest): Promise<CoCreatorProfile> {
  const profile = await call('UpdateProfile', () => bindings.UpdateProfile(models.UpdateCoCreatorProfileRequest.createFrom(input)))
  return normalizeCoCreatorProfile(profile)
}

async function governanceCall(
  method: 'GetUserGovernanceStatus' | 'MuteUser' | 'UnmuteUser' | 'BanUser' | 'UnbanUser',
  invoke: () => Promise<UserGovernanceStatus>,
): Promise<UserGovernanceStatus> {
  const data = await call(method, invoke)
  return {...data, history: data.history ?? []}
}

export function getUserGovernanceStatus(userId: number): Promise<UserGovernanceStatus> {
  return governanceCall('GetUserGovernanceStatus', () => bindings.GetUserGovernanceStatus(userId))
}

export function muteUser(userId: number, durationSeconds: number, reason: string): Promise<UserGovernanceStatus> {
  return governanceCall('MuteUser', () => bindings.MuteUser(userId, durationSeconds, reason))
}

export function unmuteUser(userId: number, reason: string): Promise<UserGovernanceStatus> {
  return governanceCall('UnmuteUser', () => bindings.UnmuteUser(userId, reason))
}

export function banUser(userId: number, reason: string): Promise<UserGovernanceStatus> {
  return governanceCall('BanUser', () => bindings.BanUser(userId, reason))
}

export function unbanUser(userId: number, reason: string): Promise<UserGovernanceStatus> {
  return governanceCall('UnbanUser', () => bindings.UnbanUser(userId, reason))
}
