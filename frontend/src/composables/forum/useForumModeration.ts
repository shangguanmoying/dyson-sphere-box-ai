import {computed, ref, shallowRef, watch} from 'vue'

import {accountSessionKey} from '../../pages/services/account'
import {CoCreatorError, coCreatorErrorMessage, isCoCreatorUnsupported} from '../../services/cocreator'
import {coCreatorActions, coCreatorRepository} from '../../services/cocreator-repository'
import {ForumError} from '../../services/forum'
import {forumActions, forumRepository} from '../../services/forum-repository'
import type {ForumModerationTargetType, UserGovernanceStatus} from '../../types/cocreator'

type ForumModerationAction =
  'feature' | 'hide' | 'withdrawReply' | 'mute' | 'unmute' | 'ban' | 'unban'

// =============== 论坛帖子、回复及账号治理动作 ===============
// 说明：页面用目标回调订阅弹窗数据，或按需调用查询。权限以服务器返回的能力和目标判定为准。
export function useForumModeration(targetUserId?: () => number | undefined) {
  const limits = forumRepository.limits.use(() => true)
  const selectedUserId = ref<number>()
  const statusId = computed(() => targetUserId?.() ?? selectedUserId.value)
  const statusQuery = coCreatorRepository.governance.use(() => statusId.value, () => Boolean(targetUserId?.()))
  const status = computed(() => {
    const data = statusQuery.data.value
    return accountSessionKey.value && data?.userId === statusId.value ? data : undefined
  })
  const pendingAction = ref<ForumModerationAction | null>(null)
  const actionError = shallowRef<Error | null>(null)
  const actionUnsupported = computed(() => isCoCreatorUnsupported(actionError.value) ||
    (actionError.value instanceof ForumError && ['unsupported', 'bridgeUnsupported'].includes(actionError.value.reason)))

  watch(accountSessionKey, () => {
    selectedUserId.value = undefined
    pendingAction.value = null
    actionError.value = null
  }, {flush: 'sync'})

  async function runAction<T>(action: ForumModerationAction, operation: () => Promise<T>): Promise<T> {
    if (pendingAction.value) throw new CoCreatorError('busy', '上一项治理操作正在处理中。')
    const scope = accountSessionKey.value
    if (!scope) throw new CoCreatorError('unauthorized', coCreatorErrorMessage('unauthorized'))
    pendingAction.value = action
    actionError.value = null
    try {
      const result = await operation()
      if (scope !== accountSessionKey.value) throw new CoCreatorError('stale', coCreatorErrorMessage('stale'))
      return result
    } catch (error) {
      const failure = error instanceof Error ? error : new CoCreatorError('requestFailed', coCreatorErrorMessage('requestFailed'))
      if (scope === accountSessionKey.value) actionError.value = failure
      throw failure
    } finally {
      if (scope === accountSessionKey.value) pendingAction.value = null
    }
  }

  function getUserGovernanceStatus(userId: number): Promise<UserGovernanceStatus> {
    if (!accountSessionKey.value) {
      return Promise.reject(new CoCreatorError('unauthorized', coCreatorErrorMessage('unauthorized')))
    }
    selectedUserId.value = userId
    return coCreatorRepository.governance.load(userId, true)
  }

  function setPostFeatured(postId: number, featured: boolean): Promise<void> {
    return runAction('feature', () => forumActions.setPostFeatured(postId, featured))
  }

  function hideTarget(targetType: ForumModerationTargetType, targetId: number, reason: string, postId?: number): Promise<void> {
    return runAction('hide', () => forumActions.hideTarget(targetType, targetId, reason, postId))
  }

  function withdrawReplyByModerator(postId: number, replyId: number, reason: string): Promise<void> {
    return runAction('withdrawReply', () => forumActions.withdrawReplyByModerator(postId, replyId, reason))
  }

  function muteUser(userId: number, durationSeconds: number, reason: string): Promise<UserGovernanceStatus> {
    return runAction('mute', () => coCreatorActions.muteUser(userId, durationSeconds, reason))
  }

  function unmuteUser(userId: number, reason: string): Promise<UserGovernanceStatus> {
    return runAction('unmute', () => coCreatorActions.unmuteUser(userId, reason))
  }

  function banUser(userId: number, reason: string): Promise<UserGovernanceStatus> {
    return runAction('ban', () => coCreatorActions.banUser(userId, reason))
  }

  function unbanUser(userId: number, reason: string): Promise<UserGovernanceStatus> {
    return runAction('unban', () => coCreatorActions.unbanUser(userId, reason))
  }

  return {
    capabilities: computed(() => accountSessionKey.value ? limits.data.value?.governanceCapabilities : undefined),
    muteStatus: computed(() => accountSessionKey.value ? limits.data.value?.muteStatus : undefined),
    status, statusLoading: statusQuery.isFetching, statusError: statusQuery.error,
    statusUnsupported: computed(() => isCoCreatorUnsupported(statusQuery.error.value)),
    pendingAction, loading: computed(() => pendingAction.value !== null), actionError, actionUnsupported,
    setPostFeatured, hideTarget, withdrawReplyByModerator,
    getUserGovernanceStatus, muteUser, unmuteUser, banUser, unbanUser,
  }
}
