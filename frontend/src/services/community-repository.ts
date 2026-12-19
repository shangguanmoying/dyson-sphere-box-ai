import {watch} from 'vue'
import {accountSessionKey} from '../pages/services/account'
import type {CommunityBannerItem, CommunityBannerListResult} from '../types/community'
import {fetchCommunityBanners} from './community'
import {scopedQueries} from './query'

// =============== 社区首页轮播响应式仓库与时钟锚点 ===============
// 说明：Query Data 仅存放参与深度比较的稳定业务字段（items、nextChangeAt），
//       单调时钟锚点按会话存放在仓库侧独立非比较 Map 中，避免 snapshotAgeMs 与亚毫秒时钟抖动触发假刷新和裂图重试。
// 边界：切号或登出时自动清理旧会话锚点；静默回读命中同一服务端采样时间时沿用既有锚点。

export interface CommunityBannerViewData {
  nextChangeAt?: string
  items: CommunityBannerItem[]
}

export interface CommunityBannerClockAnchor {
  serverTime: string
  serverTimeMs: number
  serverTimeMono: number
}

const resource = scopedQueries('community', accountSessionKey, true)
const bannerClockAnchors = new Map<string, CommunityBannerClockAnchor>()

watch(accountSessionKey, (_, previous) => {
  if (previous) bannerClockAnchors.delete(previous)
}, {flush: 'sync'})

function recordBannerClockAnchor(sessionKey: string, result: CommunityBannerListResult, force: boolean): void {
  if (!sessionKey) return
  const serverTimeMs = Date.parse(result.serverTime)
  if (!Number.isFinite(serverTimeMs)) return
  const existing = bannerClockAnchors.get(sessionKey)
  if (!force && existing && existing.serverTime === result.serverTime) return
  bannerClockAnchors.set(sessionKey, {
    serverTime: result.serverTime,
    serverTimeMs,
    serverTimeMono: performance.now() - result.snapshotAgeMs,
  })
}

/** 轮播稳定视图随会话存放在响应式仓库，服务端时间锚点独立维护避免深度比较误判变更。 */
export const communityRepository = {
  banners: resource('banners', async (
    _: true, force, snapshotOnly,
  ): Promise<CommunityBannerViewData> => {
    const sessionKey = accountSessionKey.value
    const result = await fetchCommunityBanners(force, snapshotOnly)
    recordBannerClockAnchor(sessionKey, result, force)
    return {
      nextChangeAt: result.nextChangeAt,
      items: result.items,
    }
  }),
  getBannerClockAnchor(sessionKey = accountSessionKey.value): CommunityBannerClockAnchor | undefined {
    return sessionKey ? bannerClockAnchors.get(sessionKey) : undefined
  },
}
