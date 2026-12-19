import {accountSessionKey} from '../pages/services/account'
import {ActivityError, getCommunityActivity, invokeActivity} from './activity'
import {queryClient, scopedQueries} from './query'
import type {OperationRequest} from '../types/activity-view'

// 活动数据按活动标识和会话统一管理，轮播点击与活动页面可共享在途读取。
const resource = scopedQueries('community-activity', accountSessionKey, true)

export const activityRepository = resource('detail', async (slug: string) => {
  const sessionKey = accountSessionKey.value
  return {sessionKey, detail: await getCommunityActivity(slug)}
})

/** 同账号写后用完整回执替换页面，撤销旧读取，相关权益仅在有订阅时回读。 */
export async function performActivityAction(slug: string, request: OperationRequest, current: () => boolean) {
  const sessionKey = accountSessionKey.value
  const filter = activityRepository.filter(slug)
  await queryClient.cancelQueries(filter)
  if (!current() || sessionKey !== accountSessionKey.value) throw new ActivityError('stale')
  const result = await invokeActivity(slug, request)
  if (sessionKey !== accountSessionKey.value) throw new ActivityError('stale')
  void queryClient.invalidateQueries({queryKey: ['forum', sessionKey]})
  if (!current()) throw new ActivityError('stale')
  await queryClient.cancelQueries(filter)
  if (!current() || sessionKey !== accountSessionKey.value) throw new ActivityError('stale')
  queryClient.setQueryData(activityRepository.keyOf(slug), {sessionKey, detail: result.page})
  return result.message
}
