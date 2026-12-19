import {GetActivity, InvokeActivityAction} from '../../wailsjs/go/community/CommunityService'
import {community} from '../../wailsjs/go/models'
import type {OperationRequest} from '../types/activity-view'
import {accountSessionKey, syncAccountSessionFromBackend} from '../pages/services/account'
import {isValidActivitySlug, type ActivityPageDTO} from '../types/activity'
import {hasCommunityBridgeMethod, normalizeCommunityError} from './community'

// =============== 玩家活动 Wails 查询与错误 ===============

const errorMessages: Readonly<Record<string, string>> = {
  invalid: '活动标识无效。',
  notFound: '活动不存在或已下线。',
  unsupported: '当前服务器暂未提供社区活动功能。',
  bridgeUnsupported: '当前客户端运行进程尚未包含社区活动接口，请重启客户端。',
  unauthorized: '请登录并完成账号验证后查看活动。',
  passwordRequired: '请先在账号窗口修改密码。',
  stale: '账号会话已切换，请重试。',
  timeout: '活动请求超时，请稍后重试。',
  canceled: '活动请求已取消。',
  unavailable: '社区活动服务暂不可用，请稍后重试。',
  requestFailed: '读取社区活动失败，请稍后重试。',
  forbidden: '当前账号无权执行此操作。',
  conflict: '页面内容已变更，请核对最新内容。',
  tooLarge: '提交内容超过 32 KiB，请精简后重试。',
  rateLimited: '操作过于频繁，请稍后重试。',
}

export function activityErrorMessage(reason: string): string {
  return Object.hasOwn(errorMessages, reason) ? errorMessages[reason] : errorMessages.requestFailed
}

export class ActivityError extends Error {
  constructor(readonly reason: string, message = activityErrorMessage(reason),
    readonly fields: Record<string, string> = {}, readonly retryAfter = 0) {
    super(message)
    this.name = 'ActivityError'
  }
}

/** Wails 端侧最多等待十秒；超时不再次发起写入，也不接收迟到回包。 */
async function withDeadline<T>(call: Promise<T>): Promise<T> {
  let timer: ReturnType<typeof setTimeout> | undefined
  try {
    return await Promise.race([call, new Promise<never>((_, reject) => {
      timer = setTimeout(() => reject(new ActivityError('timeout')), 10_000)
    })])
  } finally {
    clearTimeout(timer)
  }
}

function normalizePage(result: community.ActivityPageDTO, slug: string): ActivityPageDTO {
  if (!result || result.slug !== slug) throw new ActivityError('requestFailed')
  if (result.status === 'draft' || result.status === 'offline') throw new ActivityError('notFound')
  if ((result.status !== 'published' && result.status !== 'ended')
    || (result.effectiveStatus !== 'published' && result.effectiveStatus !== 'ended')) throw new ActivityError('requestFailed')
  return {
    ...result, status: result.status, effectiveStatus: result.effectiveStatus, startsAt: result.startsAt ?? null,
    endsAt: result.endsAt ?? null, publishedAt: result.publishedAt ?? null,
  }
}

/** 使用当前已验证账号查询活动；会话变化时丢弃旧请求结果。 */
export async function getCommunityActivity(slug: string): Promise<ActivityPageDTO> {
  if (!isValidActivitySlug(slug)) throw new ActivityError('invalid')
  const sessionKey = accountSessionKey.value
  if (!sessionKey) throw new ActivityError('unauthorized')
  if (!hasCommunityBridgeMethod('GetActivity')) throw new ActivityError('bridgeUnsupported')
  try {
    const result = await withDeadline(GetActivity(slug))
    if (sessionKey !== accountSessionKey.value) throw new ActivityError('stale')
    return normalizePage(result, slug)
  } catch (error) {
    if (sessionKey !== accountSessionKey.value) throw new ActivityError('stale')
    const failure = error instanceof ActivityError ? error : new ActivityError(normalizeCommunityError(error).reason)
    if (failure.reason === 'unauthorized' || failure.reason === 'passwordRequired' || failure.reason === 'stale') {
      void syncAccountSessionFromBackend(failure.reason, failure.message)
    }
    throw failure
  }
}

/** 只解析 Go 业务层返回的结构化错误；未知传输错误不展示原文。 */
function actionError(error: unknown): ActivityError {
  if (error instanceof ActivityError) return error
  const fallback = new ActivityError('requestFailed', '尚未确认提交结果，请保持填写内容不变并重试。')
  try {
    const data = JSON.parse(typeof error === 'string' ? error : error instanceof Error ? error.message : '')
    if (!data || typeof data.reason !== 'string') return fallback
    const fields = Object.fromEntries(Object.entries(data.fieldErrors ?? {}).filter((pair): pair is [string,string] => typeof pair[1] === 'string'))
    const message = typeof data.message === 'string' && data.message.trim() ? data.message
      : data.reason === 'invalid' ? '请检查填写内容。' : undefined
    return new ActivityError(data.reason, message, fields,
      Number.isSafeInteger(data.retryAfterSeconds) ? Math.max(0, data.retryAfterSeconds) : 0)
  } catch {
    return fallback
  }
}

/** 单次操作只使用已验证账号和生成的专用绑定，响应必须仍是同活动的新版视图。 */
export async function invokeActivity(slug: string, body: OperationRequest) {
  const scope = accountSessionKey.value
  if (!scope || !isValidActivitySlug(slug)) throw new ActivityError('stale')
  if (!hasCommunityBridgeMethod('InvokeActivityAction')) throw new ActivityError('bridgeUnsupported')
  try {
    const response = await withDeadline(InvokeActivityAction(slug, scope, community.ActivityActionRequest.createFrom(body)))
    if (scope !== accountSessionKey.value) throw new ActivityError('stale')
    const page = normalizePage(response.page, slug)
    if (!Object.hasOwn(page.meta ?? {}, 'page')) throw new ActivityError('requestFailed')
    return {page, message: typeof response.message === 'string' ? response.message : ''}
  } catch (error) {
    if (scope !== accountSessionKey.value) throw new ActivityError('stale')
    const failure = actionError(error)
    if (failure.reason === 'unauthorized' || failure.reason === 'passwordRequired') {
      void syncAccountSessionFromBackend(failure.reason, failure.message)
    }
    throw failure
  }
}
