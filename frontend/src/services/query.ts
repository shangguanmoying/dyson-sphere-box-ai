import {QueryClient, hashKey, replaceEqualDeep, useQuery, type QueryFilters, type QueryFunctionContext} from '@tanstack/vue-query'
import {watch, type Ref} from 'vue'

// Wails 负责连接与重试。网页的在线状态无法判定桌面桥和本地数据库是否可用。
export const queryClient = new QueryClient({
  defaultOptions: {queries: {retry: false, networkMode: 'always', staleTime: 15_000, refetchOnWindowFocus: false}},
})

/** 写入成功后让旧请求退出，并从当前已提交状态刷新所有订阅者。 */
export async function refreshQueries(filter: QueryFilters): Promise<void> {
  await queryClient.cancelQueries(filter)
  await queryClient.invalidateQueries(filter)
}

/** 为同一业务域的查询绑定身份边界，身份变更时移除旧查询和在途响应。 */
export function scopedQueries(domain: string, scope: Readonly<Ref<string>>, backendCache = false) {
  watch(scope, (_, previous) => {
    if (previous) queryClient.removeQueries({queryKey: [domain, previous]})
  }, {flush: 'sync'})

  return function resource<K, T>(name: string, fetch: (key: K, force: boolean, snapshotOnly?: boolean) => Promise<T>) {
    const forcedReads = new Map<string, Promise<T>>()
    const syncReads = new Map<string, Promise<T | undefined>>()
    const keyOf = (key?: K) => [domain, scope.value, name, key] as const

    function options(key: K | undefined, enabled = true, force = false) {
      const expectedScope = scope.value
      return {
        queryKey: keyOf(key),
        enabled: enabled && Boolean(expectedScope) && key !== undefined,
        ...(backendCache || force ? {staleTime: 0} : {}),
        queryFn: async ({queryKey, signal}: QueryFunctionContext): Promise<T> => {
          signal.throwIfAborted()
          if (!expectedScope || expectedScope !== scope.value || key === undefined) {
            throw new Error('数据作用域已切换')
          }
          // Go 管理的视图只在显式强刷时绕过它的缓存；旧域保留原有失效行为。
          const result = await fetch(key, force || (!backendCache && Boolean(queryClient.getQueryState(queryKey)?.isInvalidated)))
          signal.throwIfAborted()
          return result
        },
      }
    }

    function use(key: () => K | undefined, enabled?: () => boolean) {
      return useQuery<T>(() => options(key(), enabled?.()), queryClient)
    }

    async function load(key: K, force = false): Promise<T> {
      const request = options(key, true, force)
      if (!backendCache || !force) return queryClient.fetchQuery(request)
      const hash = hashKey(request.queryKey)
      const previous = forcedReads.get(hash)
      if (previous) return previous
      // 确保强刷不会搭上此前仅向 Go 读取快照的查询。
      const read = queryClient.cancelQueries({queryKey: request.queryKey, exact: true})
        .then(() => queryClient.fetchQuery(request))
      forcedReads.set(hash, read)
      try {
        return await read
      } finally {
        if (forcedReads.get(hash) === read) forcedReads.delete(hash)
      }
    }

    function filter(key?: K) {
      return {queryKey: key === undefined ? keyOf().slice(0, 3) : keyOf(key), exact: key !== undefined}
    }

    // 静默回读不修改查询的请求状态或错误，写入中途若有更新请求则让后发请求接管。
    async function sync(
      key: K,
      {snapshotOnly = false, force = false, apply = () => true}: {
        snapshotOnly?: boolean
        force?: boolean
        apply?: () => boolean
      } = {},
    ): Promise<T | undefined> {
      const queryKey = keyOf(key)
      const expectedScope = queryKey[1]
      if (!expectedScope) return
      const hash = hashKey(queryKey)
      const previous = syncReads.get(hash)
      const read = (async (): Promise<T | undefined> => {
        await previous?.catch(() => undefined)
        const query = queryClient.getQueryCache().find({queryKey, exact: true})
        if (query?.state.fetchStatus === 'fetching') await query.promise?.catch(() => undefined)
        if (scope.value !== expectedScope) return
        const state = queryClient.getQueryState<T>(queryKey)
        const effectiveForce = force || (!snapshotOnly && Boolean(state?.isInvalidated))
        const result = await fetch(key, effectiveForce, snapshotOnly)
        if (scope.value !== expectedScope || queryClient.getQueryState(queryKey) !== state) return
        const projected = replaceEqualDeep(state?.data, result)
        const changed = projected !== state?.data
        if ((changed && apply()) || (!changed && (state?.error || (effectiveForce && state?.isInvalidated)))) {
          queryClient.setQueryData(queryKey, projected)
        }
        return result
      })()
      syncReads.set(hash, read)
      try {
        return await read
      } finally {
        if (syncReads.get(hash) === read) syncReads.delete(hash)
      }
    }

    // 主动写后刷新只强刷在用的查询，其余视图在重新进入时向 Go 校准。
    async function refresh(key?: K, predicate?: QueryFilters['predicate']): Promise<void> {
      const selection = {...filter(key), predicate}
      const expectedScope = scope.value
      await queryClient.cancelQueries(selection)
      if (expectedScope !== scope.value) return
      await queryClient.invalidateQueries({...selection, refetchType: 'none'})
      if (expectedScope !== scope.value) return
      await Promise.allSettled(queryClient.getQueryCache().findAll({...selection, type: 'active'})
        .map((query) => load(query.queryKey[3] as K, true)))
    }

    return {options, use, load, sync, refresh, filter, keyOf}
  }
}
