import {ref} from 'vue'
import {ListInstalledPackages} from '../../wailsjs/go/modDependence/InstallerService'
import {EventsOn} from '../../wailsjs/runtime/runtime'
import type {InstallProgressPayload} from '../types/mod'
import {refreshQueries, scopedQueries} from './query'

const local = scopedQueries('installed-mods', ref('device'))

/** 资源页与市场使用同一份安装记录，市场标记由包摘要的 key 派生。 */
export const installedMods = local('packages', async (_: true) => (await ListInstalledPackages()) ?? [])

/** 安装器完成写入后刷新安装记录，页面可独立订阅进度与冲突提示。 */
export function installInstalledModSync(): () => void {
  const runtime = (window as Window & {runtime?: {EventsOnMultiple?: unknown}}).runtime
  if (typeof runtime?.EventsOnMultiple !== 'function') return () => undefined
  return EventsOn('modDependence:installProgress', ({state}: InstallProgressPayload) => {
    if (state !== 'done' && state !== 'installed' && state !== 'uninstalled') return
    void refreshQueries(installedMods.filter(true))
  })
}
