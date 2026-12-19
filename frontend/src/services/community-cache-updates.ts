import {EventsOn} from '../../wailsjs/runtime/runtime'
import {accountSessionKey} from '../pages/services/account'

/** Go 后台重验发布的视图标识。正文通过原查询回读。 */
export interface CommunityCacheUpdate {
  sessionKey: string
  api: string
  target: string
  removed: boolean
}

const listeners = new Set<(update: CommunityCacheUpdate) => void>()

/** 在账号引导前安装唯一 Wails 监听，隔离切号与退出后的事件。 */
export function installCommunityCacheSync(): () => void {
  const runtime = (window as Window & {runtime?: {EventsOnMultiple?: unknown}}).runtime
  if (typeof runtime?.EventsOnMultiple !== 'function') return () => undefined
  return EventsOn('system:cacheUpdated', (update?: CommunityCacheUpdate) => {
    if (!update?.sessionKey || update.sessionKey !== accountSessionKey.value) return
    if (typeof update.api !== 'string' || typeof update.target !== 'string') return
    for (const listener of listeners) listener(update)
  })
}

/** 订阅仓库变化信号，由视图决定何时投影。 */
export function onCommunityCacheUpdate(listener: (update: CommunityCacheUpdate) => void): () => void {
  listeners.add(listener)
  return () => { listeners.delete(listener) }
}
