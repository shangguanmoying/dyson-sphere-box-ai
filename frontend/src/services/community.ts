import * as communityBindings from '../../wailsjs/go/community/CommunityService'
import {community as communityModels} from '../../wailsjs/go/models'
import {accountSessionKey, syncAccountSessionFromBackend} from '../pages/services/account'
import type {CommunityBannerActionType, CommunityBannerKind, CommunityBannerListResult} from '../types/community'

// =============== 社区首页 Wails 服务封装 ===============
// 说明：统一注入已验证账号 sessionKey、校验并发切号与标准化错误原因。
// 边界：不保存敏感令牌，不直接访问应用服务器；遇到登录失效或强制改密时同步重置前端会话。

export class CommunityError extends Error {
  constructor(readonly reason: string, message: string) {
    super(message)
  }
}

const errorLabels: Record<string, string> = {
  invalid: '社区首页请求参数无效。',
  unsupported: '当前服务器暂未提供社区首页轮播功能。',
  timeout: '社区首页请求超时，请稍后重试。',
  stale: '账号会话已切换。',
  canceled: '请求已取消。',
  unauthorized: '登录已失效，请重新登录。',
  passwordRequired: '请先在账号窗口修改密码。',
}

export function normalizeCommunityError(error: unknown): CommunityError {
  if (error instanceof CommunityError) return error
  const messageField = error && typeof error === 'object' && 'message' in error ? error.message : ''
  const raw = typeof error === 'string' ? error : typeof messageField === 'string' ? messageField : ''
  let payload: {reason?: string; message?: string} = {}
  try {
    const parsed: unknown = JSON.parse(raw)
    if (parsed && typeof parsed === 'object') payload = parsed as {reason?: string; message?: string}
  } catch {
    // 非结构化异常走默认错误映射
  }
  const reason = typeof payload.reason === 'string' ? payload.reason : 'requestFailed'
  const message = typeof payload.message === 'string' && payload.message.trim()
    ? payload.message.trim()
    : Object.hasOwn(errorLabels, reason) ? errorLabels[reason] : '读取社区首页轮播失败，请稍后重试。'
  return new CommunityError(reason, message)
}

export function hasCommunityBridgeMethod(name: keyof typeof communityBindings): boolean {
  const bridge = (window as Window & {go?: {community?: {CommunityService?: Record<string, unknown>}}}).go?.community?.CommunityService
  return typeof bridge?.[name] === 'function'
}

/** 读取社区首页生效轮播及排期边界，force=true 时跳过 Go 进程内快照。 */
export async function fetchCommunityBanners(force = false, snapshotOnly = false): Promise<CommunityBannerListResult> {
  const sessionKey = accountSessionKey.value
  if (!sessionKey) {
    throw new CommunityError('stale', errorLabels.stale)
  }
  if (!hasCommunityBridgeMethod('Banners')) throw new CommunityError('unsupported', errorLabels.unsupported)
  try {
    const result = await communityBindings.Banners(
      communityModels.BannerRequest.createFrom({sessionKey, force, snapshotOnly}),
    )
    if (sessionKey !== accountSessionKey.value) {
      throw new CommunityError('stale', errorLabels.stale)
    }
    return {
      serverTime: result.serverTime,
      snapshotAgeMs: result.snapshotAgeMs ?? 0,
      nextChangeAt: result.nextChangeAt || undefined,
      items: (result.items ?? []).map(item => ({
        ...item,
        kind: item.kind as CommunityBannerKind,
        action: {
          type: item.action.type as CommunityBannerActionType,
          postId: item.action.postId,
          announcementId: item.action.announcementId,
          activitySlug: item.action.activitySlug,
          url: item.action.url,
        },
      })),
    }
  } catch (error) {
    if (sessionKey !== accountSessionKey.value) {
      throw new CommunityError('stale', errorLabels.stale)
    }
    const failure = normalizeCommunityError(error)
    if (failure.reason === 'unauthorized' || failure.reason === 'passwordRequired' || failure.reason === 'stale') {
      void syncAccountSessionFromBackend(failure.reason, failure.message)
    }
    throw failure
  }
}
