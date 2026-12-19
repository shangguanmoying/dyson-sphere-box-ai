import {computed, onActivated, onBeforeUnmount, onDeactivated, ref} from 'vue'
import {accountNeedsPasswordChange, accountSessionKey, accountSessionReady} from '../../pages/services/account'
import {ActivityError} from '../../services/activity'
import {activityRepository} from '../../services/activity-repository'
import {queryClient} from '../../services/query'
import {isValidActivitySlug} from '../../types/activity'

/** 每个工作区路由实例只订阅自己的标识，失活立即释放私人视图及未完成的读取。 */
export function useActivityDetail(slug: string) {
  const active = ref(true)
  const validSlug = isValidActivitySlug(slug) ? slug : undefined
  const query = activityRepository.use(() => active.value ? validSlug : undefined)
  const reason = computed(() => {
    if (!validSlug) return 'invalid'
    if (!accountSessionKey.value && accountSessionReady.value) return accountNeedsPasswordChange.value ? 'passwordRequired' : 'unauthorized'
    if (!query.error.value) return ''
    return query.error.value instanceof ActivityError ? query.error.value.reason : 'requestFailed'
  })
  const activity = computed(() => {
    const entry = query.data.value
    if (!active.value || !entry || entry.sessionKey !== accountSessionKey.value || entry.detail.slug !== validSlug
      || ['notFound', 'unsupported', 'bridgeUnsupported', 'forbidden', 'unauthorized', 'passwordRequired'].includes(reason.value)) return null
    return entry.detail
  })
  const loading = computed(() => Boolean(validSlug && !activity.value
    && (!accountSessionReady.value || query.isFetching.value)))
  async function reload(): Promise<void> {
    if (!active.value || !accountSessionKey.value || !validSlug) return
    await activityRepository.load(validSlug, true).catch(() => undefined)
  }
  function release(): void {
    active.value = false
    if (validSlug) queryClient.removeQueries(activityRepository.filter(validSlug))
  }
  onActivated(() => { active.value = true })
  onDeactivated(release)
  onBeforeUnmount(release)
  return {activity, active, loading, reload, reason, fetching: query.isFetching}
}
