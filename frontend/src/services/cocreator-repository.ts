import {accountSessionKey, accountUser} from '../pages/services/account'
import type {CoCreatorState, UpdateCoCreatorProfileRequest, UserGovernanceStatus} from '../types/cocreator'
import type {ForumAuthorProfile, ForumPage, ForumPostSummary} from '../types/forum'
import * as api from './cocreator'
import {forumRepository} from './forum-repository'
import {queryClient, scopedQueries} from './query'

// =============== 共创与用户治理共享仓库 ===============
// 说明：查询随已验证账号隔离，写后同步本人状态和受影响的论坛视图。

const resource = scopedQueries('cocreator', accountSessionKey, true)

export const coCreatorRepository = {
  state: resource('state', (_: true) => api.getCoCreatorState()),
  profile: resource('profile', (_: true) => api.getCoCreatorProfile()),
  governance: resource('governance', (userId: number) => api.getUserGovernanceStatus(userId)),
}

async function applyGovernance(
  userId: number,
  operation: () => Promise<UserGovernanceStatus>,
): Promise<UserGovernanceStatus> {
  const repo = coCreatorRepository.governance
  const key = repo.keyOf(userId)
  const result = await operation()
  if (key[1] !== accountSessionKey.value) return result
  await queryClient.cancelQueries(repo.filter(userId))
  if (key[1] === accountSessionKey.value) {
    queryClient.setQueryData(key, result)
    void forumRepository.authors.refresh(userId)
  }
  return result
}

// 说明：从同一账号作用域已缓存的帖子列表中即时拼装置顶帖摘要，保存后立即可见，随后仍由后台作者档案刷新与服务端最终对齐。
function resolveCachedPinnedPosts(
  scope: string,
  pinnedPostIds: readonly number[],
  existingPinned?: readonly ForumPostSummary[],
): ForumPostSummary[] {
  if (!pinnedPostIds.length) return []
  const byId = new Map<number, ForumPostSummary>()
  for (const post of existingPinned ?? []) {
    byId.set(post.id, post)
  }
  const collectFromPages = (prefix: readonly unknown[]): void => {
    for (const [, page] of queryClient.getQueriesData<ForumPage<ForumPostSummary>>({queryKey: prefix})) {
      for (const post of page?.list ?? []) {
        if (!byId.has(post.id)) byId.set(post.id, post)
      }
    }
  }
  collectFromPages(['forum', scope, 'my-posts'])
  collectFromPages(['forum', scope, 'posts'])
  const resolved: ForumPostSummary[] = []
  for (const id of pinnedPostIds) {
    const post = byId.get(id)
    if (post) resolved.push(post)
  }
  return resolved
}

export const coCreatorActions = {
  async updateProfile(input: UpdateCoCreatorProfileRequest): ReturnType<typeof api.updateCoCreatorProfile> {
    const scope = accountSessionKey.value
    const userId = accountUser.value?.ID
    const result = await api.updateCoCreatorProfile(input)
    const {profile, state} = coCreatorRepository
    if (scope !== accountSessionKey.value) return result
    await Promise.all([
      queryClient.cancelQueries(profile.filter(true)),
      queryClient.cancelQueries(state.filter(true)),
      ...(userId ? [queryClient.cancelQueries(forumRepository.authors.filter(userId))] : []),
    ])
    if (scope === accountSessionKey.value) {
      queryClient.setQueryData(profile.keyOf(true), result)
      const nextState = queryClient.setQueryData<CoCreatorState>(
        state.keyOf(true),
        (previous) => previous && {...previous, profile: result},
      )
      if (userId) {
        // 先将服务端已确认的保存结果直接同步进本人作者档案缓存，避免退出定制面板后闪回旧数据再等二次请求。
        queryClient.setQueryData<ForumAuthorProfile>(forumRepository.authors.keyOf(userId), (current) => {
          if (!current) return current
          const prevCoCreator = current.coCreator
          const pinnedPosts = resolveCachedPinnedPosts(scope, result.pinnedPostIds, prevCoCreator?.pinnedPosts)
          return {
            ...current,
            coCreator: prevCoCreator
              ? {...prevCoCreator, active: true, profile: result, pinnedPosts}
              : {
                  active: true,
                  directions: nextState?.membership?.directions ?? [],
                  grantedAt: nextState?.membership?.grantedAt ?? '',
                  profile: result,
                  pinnedPosts,
                },
          }
        })
        void forumRepository.authors.refresh(userId)
      }
    }
    return result
  },
  muteUser(userId: number, durationSeconds: number, reason: string): Promise<UserGovernanceStatus> {
    return applyGovernance(userId, () => api.muteUser(userId, durationSeconds, reason))
  },
  unmuteUser(userId: number, reason: string): Promise<UserGovernanceStatus> {
    return applyGovernance(userId, () => api.unmuteUser(userId, reason))
  },
  banUser(userId: number, reason: string): Promise<UserGovernanceStatus> {
    return applyGovernance(userId, () => api.banUser(userId, reason))
  },
  unbanUser(userId: number, reason: string): Promise<UserGovernanceStatus> {
    return applyGovernance(userId, () => api.unbanUser(userId, reason))
  },
}
