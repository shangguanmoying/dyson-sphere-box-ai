import { HelpCircle } from '@lucide/vue'
import { NButton, NTooltip, useDialog, useMessage } from 'naive-ui'
import { computed, h, nextTick, onActivated, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { CancelRemotePackageInstall, ContinueRemotePackageInstall, InstallRemotePackage, ListInstallProgressSnapshots, UninstallRemotePackage } from '../../../wailsjs/go/modDependence/InstallerService'
import { GetRemotePackageList, RefreshRemotePackageList, ResolveThunderstorePackage } from '../../../wailsjs/go/modDependence/MarketplaceService'
import { contract, modDependence } from '../../../wailsjs/go/models'
import { EventsOn } from '../../../wailsjs/runtime/runtime'
import { gameDirectory, getBepInExStatus, installBepInEx, loadGameDirectory } from '../../pages/services/dysonSphere/game'
import { installedMods } from '../../services/installed-mod-repository'
import { consumePendingForumModTarget, pendingForumModTarget } from '../../services/forum'
import type { InstallConflictAction, InstallProgressPayload } from '../../types/mod'
import { formatDownloadSpeed, formatErrorMessage } from '../../utils/format'
import { useModDescriptionTranslation } from './useModDescriptionTranslation'

// =============== 模组页面状态组合 ===============
// 说明：集中维护模组市场页的远端列表、安装进度、冲突处理与前置框架状态。
// 使用：页面只负责模板渲染，所有 Wails 调用和 KeepAlive 生命周期都在这里收敛。
export const useModPageState = () => {
  const pageSize = 20
  const sourceOptions = [
  {label: 'Thunderstore', value: 'thunderstore'},
  {label: '手动导入', value: 'manual'},
]

  const router = useRouter()

  const selectedPackKey = ref('')
  const resolvedForumPack = ref<modDependence.RemoteModPackageDTO | null>(null)
  const selectedSource = ref('thunderstore')
  const searchKeyword = ref('')
  const dialogVisible = ref(false)
  const isCheckingGamePath = ref(true)
  const isCheckingBepInEx = ref(false)
  const isInstallingBepInEx = ref(false)
  const canOpenModPage = ref(false)
  const isBepInExInstalled = ref(false)
  const bepInExVersion = ref('')
  const packageList = ref<modDependence.RemoteModPackageDTO[]>([])
  const currentPage = ref(0)
  const totalPackages = ref(0)
  const reachedPackageEnd = ref(false)
  const isLoadingPackages = ref(false)
  const packageLoadError = ref('')
  const loadMoreTarget = ref<HTMLElement | null>(null)
  const installedQuery = installedMods.use(() => true)
  const installedPackageKeys = computed<Record<string, boolean>>(() =>
    Object.fromEntries((installedQuery.data.value ?? []).map((pack) => [pack.packageKey, true])),
  )
  const installingPackageKeys = ref<Record<string, boolean>>({})
  const cancellingPackageKeys = ref<Record<string, boolean>>({})
  const failedPackageKeys = ref<Record<string, boolean>>({})
  const packageProgress = ref<Record<string, number>>({})
  const packageProgressStatus = ref<Record<string, string>>({})
  const packageDownloadSpeeds = ref<Record<string, string>>({})
  const packageFailureMessages = ref<Record<string, string>>({})
  const packageConflicts = ref<Record<string, contract.InstallConflictDTO | undefined>>({})
  const packageOperationVersions = ref<Record<string, number>>({})
  const activeConflictDialogKeys = ref<Record<string, string>>({})
  const lastHandledConflictDialogKeys = ref<Record<string, string>>({})
  const dialog = useDialog()
  const message = useMessage()

  let loadMoreObserver: IntersectionObserver | null = null
  let disposeInstallProgressListener: (() => void) | null = null
  let searchRefreshTimer: number | undefined
  let packageQuerySeq = 0

  const selectedPack = computed<modDependence.RemoteModPackageDTO | undefined>(() => {
  return packageList.value.find((pack) => pack.key === selectedPackKey.value)
    || (resolvedForumPack.value?.key === selectedPackKey.value ? resolvedForumPack.value : undefined)
})
  const descriptionTranslation = useModDescriptionTranslation({
    packages: packageList,
    selected: selectedPack,
    dialogVisible,
    available: computed(() => canOpenModPage.value && !isCheckingGamePath.value),
  })
  const hasLoadedAllPackages = computed(() => {
  return reachedPackageEnd.value || (
    totalPackages.value > 0 &&
    packageList.value.length >= totalPackages.value
  )
})
  const isManualSource = computed(() => selectedSource.value === 'manual')
  const canLoadMorePackages = computed(() => {
  return canOpenModPage.value && !isManualSource.value && !isLoadingPackages.value && !hasLoadedAllPackages.value
})
  const canInstallPackages = computed(() => {
  return canOpenModPage.value && isBepInExInstalled.value
})
  const selectedSourceLabel = computed(() => {
  return sourceOptions.find((item) => item.value === selectedSource.value)?.label || '选择来源'
})
  const bepinExStatusTitle = computed(() => {
  if (isCheckingBepInEx.value) {
    return '正在检查 BepInEx'
  }
  if (isBepInExInstalled.value) {
    return 'BepInEx 已就绪'
  }

  return '需要优先安装 BepInEx'
})
  const bepinExStatusDescription = computed(() => {
  if (isCheckingBepInEx.value) {
    return '正在确认当前游戏目录下的前置框架状态。'
  }
  if (isBepInExInstalled.value) {
    return `已检测到 BepInEx ${bepInExVersion.value || '未知版本'}，现在可以安装模组。`
  }

  return '安装模组前需要先安装 BepInEx 前置框架。'
})

  // =============== 模组列表 ===============
// 说明：维护远端模组分页数据，滚动到底部时追加下一页；重置查询（搜索/切源/刷新）通过递增序列号抢占旧请求。
// 边界：仅触底分页在加载中防重复；响应与收尾均核对 packageQuerySeq，丢弃旧源或旧关键词的迟到结果。
  const loadPackagePage = async (page: number, replace = false, showFeedback = false): Promise<void> => {
  if (!replace && isLoadingPackages.value) {
    return
  }
  const requestSeq = ++packageQuerySeq
  if (isManualSource.value) {
    isLoadingPackages.value = false
    packageLoadError.value = ''
    packageList.value = []
    currentPage.value = 1
    totalPackages.value = 0
    reachedPackageEnd.value = true
    if (showFeedback) {
      message.info('暂时不支持手动导入')
    }
    return
  }

  const source = selectedSource.value
  const keyword = searchKeyword.value.trim()
  isLoadingPackages.value = true
  packageLoadError.value = ''
  try {
    const result = showFeedback && replace
      ? await RefreshRemotePackageList(source, page, pageSize, keyword)
      : await GetRemotePackageList(source, page, pageSize, keyword)
    if (requestSeq !== packageQuerySeq) {
      return
    }
    const nextList = result.list ?? []

    if (replace) {
      packageList.value = nextList
    } else {
      const existingKeys = new Set(packageList.value.map((pack) => pack.key))
      packageList.value = [
        ...packageList.value,
        ...nextList.filter((pack) => !existingKeys.has(pack.key)),
      ]
    }

    currentPage.value = result.page || page
    totalPackages.value = result.total || 0
    reachedPackageEnd.value = (
      (result.total > 0 && packageList.value.length >= result.total) ||
      nextList.length < pageSize
    )
    if (showFeedback) {
      message.success(replace ? '模组列表已刷新' : '已加载下一页模组')
    }
    await syncInstalledPackageKeys()
  } catch (error) {
    if (requestSeq !== packageQuerySeq) {
      return
    }
    packageLoadError.value = formatErrorMessage(error)
    if (showFeedback) {
      message.error(`模组加载失败：${packageLoadError.value}`)
    }
  } finally {
    if (requestSeq === packageQuerySeq) {
      isLoadingPackages.value = false
    }
  }
}

  // =============== 安装状态标记 ===============
// 说明：按 packageKey 维护卡片安装中、失败、进度与文案状态。
// 边界：失败状态会保留在卡片上，直到用户重新安装、卸载或刷新来源列表。
  const resetPackageOperationState = (key: string): void => {
  packageProgress.value[key] = 0
  packageProgressStatus.value[key] = ''
  packageDownloadSpeeds.value[key] = ''
  failedPackageKeys.value[key] = false
  packageFailureMessages.value[key] = ''
  packageConflicts.value[key] = undefined
}

  const markPackageFailure = (key: string, error: unknown): void => {
  const errorMessage = formatErrorMessage(error)
  installingPackageKeys.value[key] = false
  failedPackageKeys.value[key] = true
  packageProgress.value[key] = 100
  packageProgressStatus.value[key] = '安装失败'
  packageDownloadSpeeds.value[key] = ''
  packageFailureMessages.value[key] = errorMessage
}

  const nextPackageOperationVersion = (key: string): number => {
  const nextVersion = (packageOperationVersions.value[key] || 0) + 1
  packageOperationVersions.value[key] = nextVersion
  return nextVersion
}

  const isCurrentPackageOperation = (key: string, version: number): boolean => {
  return packageOperationVersions.value[key] === version
}

  const applyProgressPayload = (payload: InstallProgressPayload): void => {
  if (!payload?.packageKey) {
    return
  }

  const key = payload.packageKey
  const state = payload.state || 'running'
  packageProgress.value[key] = Math.max(0, Math.min(100, payload.percent || 0))
  packageProgressStatus.value[key] = payload.status || payload.message || '处理中'
  packageDownloadSpeeds.value[key] = payload.stage === 'download' ? formatDownloadSpeed(payload.bytesPerSecond || 0) : ''

  if (state === 'failed') {
    installingPackageKeys.value[key] = false
    failedPackageKeys.value[key] = true
    packageDownloadSpeeds.value[key] = ''
    packageConflicts.value[key] = undefined
    packageFailureMessages.value[key] = payload.errorMessage || payload.message || payload.status || '操作失败'
    return
  }

  if (state === 'conflict') {
    installingPackageKeys.value[key] = false
    failedPackageKeys.value[key] = true
    packageDownloadSpeeds.value[key] = ''
    packageConflicts.value[key] = payload.conflict
    packageFailureMessages.value[key] = payload.conflict?.message || payload.errorMessage || payload.message || payload.status || '等待处理安装冲突'
    packageProgressStatus.value[key] = '等待处理冲突'
    return
  }

  if (state === 'done' || state === 'installed') {
    installingPackageKeys.value[key] = false
    failedPackageKeys.value[key] = false
    packageDownloadSpeeds.value[key] = ''
    packageFailureMessages.value[key] = ''
    packageConflicts.value[key] = undefined
    return
  }

  if (state === 'uninstalled') {
    installingPackageKeys.value[key] = false
    failedPackageKeys.value[key] = false
    packageDownloadSpeeds.value[key] = ''
    packageFailureMessages.value[key] = ''
    packageConflicts.value[key] = undefined
    return
  }

  installingPackageKeys.value[key] = true
  failedPackageKeys.value[key] = false
  packageConflicts.value[key] = undefined
  packageFailureMessages.value[key] = ''
}

  const restoreInstallProgressSnapshots = async (): Promise<void> => {
  try {
    const snapshots = await ListInstallProgressSnapshots()
    snapshots.forEach((snapshot) => applyProgressPayload(snapshot as InstallProgressPayload))
  } catch (error) {
    message.warning(`安装进度恢复失败：${formatErrorMessage(error)}`)
  }
}

  const applyInstallConflict = (key: string, conflict?: contract.InstallConflictDTO): void => {
  if (!conflict) {
    return
  }
  installingPackageKeys.value[key] = false
  failedPackageKeys.value[key] = true
  packageConflicts.value[key] = conflict
  packageProgress.value[key] = 100
  packageProgressStatus.value[key] = '等待处理冲突'
  packageFailureMessages.value[key] = conflict.message || '存在文件版本冲突，需要选择处理方式。'
}

  const refreshPackages = async (showFeedback = true): Promise<void> => {
  if (searchRefreshTimer !== undefined) {
    window.clearTimeout(searchRefreshTimer)
    searchRefreshTimer = undefined
  }
  await loadPackagePage(1, true, showFeedback)
  await nextTick()
  observeLoadMoreTarget()
}

  // =============== 模组搜索 ===============
// 说明：搜索框只改变远端列表查询条件，实际匹配由后端按名称、作者、命名空间和描述过滤。
// 边界：手动导入来源暂不支持数据源，输入变化仍只刷新为空态，不触发导入流程。
  const scheduleSearchRefresh = (): void => {
  if (searchRefreshTimer !== undefined) {
    window.clearTimeout(searchRefreshTimer)
  }
  searchRefreshTimer = window.setTimeout(() => {
    searchRefreshTimer = undefined
    if (!canOpenModPage.value) {
      return
    }
    void refreshPackages(false)
  }, 300)
}

  const loadNextPackagePage = async (): Promise<void> => {
  if (!canLoadMorePackages.value) {
    return
  }

  await loadPackagePage(currentPage.value + 1, false, Boolean(packageLoadError.value))
}

  // =============== 本地安装状态 ===============
// 说明：从本地 SQLite 读取已安装模组 ID，并映射到市场卡片状态。
// 边界：状态读取失败不阻止市场列表展示，只清空本地安装标记并给出轻提示。
  const syncInstalledPackageKeys = async (force = false): Promise<void> => {
    try {
      await installedMods.load(true, force)
    } catch (error) {
      message.warning(`本地安装状态读取失败：${formatErrorMessage(error)}`)
    }
  }

  // =============== 滚动加载 ===============
// 说明：用 IntersectionObserver 监听列表底部哨兵，进入可视区后请求下一页。
// 边界：页面被 KeepAlive 复用时会重复挂载观察器，因此每次绑定前先断开旧实例。
  const observeLoadMoreTarget = (): void => {
  loadMoreObserver?.disconnect()
  if (!loadMoreTarget.value) {
    return
  }

  loadMoreObserver = new IntersectionObserver((entries) => {
    if (entries.some((entry) => entry.isIntersecting)) {
      loadNextPackagePage()
    }
  }, {
    root: null,
    rootMargin: '220px 0px',
    threshold: 0.01,
  })
  loadMoreObserver.observe(loadMoreTarget.value)
}

  // =============== 模组交互 ===============
// 说明：安装与卸载均调用后端安装器，并在完成后同步本地 SQLite 安装状态。
  const openPack = (key: string): void => {
  selectedPackKey.value = key
  dialogVisible.value = true
}

  const executeUninstall = async (key: string): Promise<void> => {
  installingPackageKeys.value[key] = true
  resetPackageOperationState(key)
  packageProgress.value[key] = 1
  packageProgressStatus.value[key] = '准备卸载'
  try {
    const result = await UninstallRemotePackage(key)
    failedPackageKeys.value[key] = false
    packageProgress.value[key] = 100
    packageProgressStatus.value[key] = result.message || '卸载完成'
    message.success(result.message || '模组已卸载')
    await syncInstalledPackageKeys(true)
  } catch (error) {
    failedPackageKeys.value[key] = true
    packageFailureMessages.value[key] = formatErrorMessage(error)
    packageProgressStatus.value[key] = '卸载失败'
    packageDownloadSpeeds.value[key] = ''
    packageProgress.value[key] = 100
    message.error(`模组卸载失败：${formatErrorMessage(error)}`)
  } finally {
    installingPackageKeys.value[key] = false
  }
}

  const handleUninstall = (key: string): void => {
  if (installingPackageKeys.value[key]) {
    return
  }

  if (selectedPackKey.value === key) {
    dialogVisible.value = false
  }

  dialog.warning({
    title: '卸载模组',
    content: '将移除该模组中不再被其它模组引用的插件目录，并删除本地安装记录。',
    positiveText: '卸载',
    negativeText: '取消',
    onPositiveClick: () => {
      void executeUninstall(key)
    },
  })
}

  // 说明：仅在后端确认接受取消后才推进操作版本号；取消失败时恢复安装态并重新对齐后端快照，避免卡片永久卡死。
  const cancelInstall = async (key: string): Promise<void> => {
  if (!installingPackageKeys.value[key] || cancellingPackageKeys.value[key]) {
    return
  }

  cancellingPackageKeys.value[key] = true
  const previousStatus = packageProgressStatus.value[key]
  packageProgressStatus.value[key] = '正在取消安装'
  try {
    await CancelRemotePackageInstall(key)
    nextPackageOperationVersion(key)
    await restoreInstallProgressSnapshots()
    await syncInstalledPackageKeys(true)
    if (!packageFailureMessages.value[key]?.includes('清理失败')) {
      markPackageFailure(key, new Error('安装已取消'))
      message.warning('已取消安装。')
    } else {
      message.error(`安装取消清理未完成：${packageFailureMessages.value[key]}`)
    }
  } catch (error) {
    const errorText = formatErrorMessage(error)
    const noActiveInstall = errorText.includes('当前没有正在安装的整合包')
    packageProgressStatus.value[key] = previousStatus
    installingPackageKeys.value[key] = false
    await restoreInstallProgressSnapshots()
    await syncInstalledPackageKeys(true)
    if (noActiveInstall && !installingPackageKeys.value[key]) {
      if (installedPackageKeys.value[key]) {
        message.info('该模组安装已完成。')
      } else if (packageConflicts.value[key]) {
        message.warning('安装存在文件冲突，请点击修复处理。')
      } else {
        message.info('未检测到正在运行的安装任务，已刷新最新状态。')
      }
    } else {
      message.error(`取消安装失败：${errorText}`)
    }
  } finally {
    cancellingPackageKeys.value[key] = false
  }
}

  const resolveConflictAction = async (key: string, action: InstallConflictAction): Promise<void> => {
  const operationVersion = nextPackageOperationVersion(key)
  installingPackageKeys.value[key] = true
  packageProgress.value[key] = 1
  packageProgressStatus.value[key] = action === 'skip' ? '跳过冲突并继续安装' : '处理冲突并继续安装'
  try {
    const result = await ContinueRemotePackageInstall(key, action)
    if (!isCurrentPackageOperation(key, operationVersion)) {
      return
    }
    failedPackageKeys.value[key] = false
    packageConflicts.value[key] = undefined
    packageProgress.value[key] = 100
    packageProgressStatus.value[key] = result.message || '安装完成'
    message.success(result.message || '模组安装完成')
    await syncInstalledPackageKeys(true)
  } catch (error) {
    if (!isCurrentPackageOperation(key, operationVersion)) {
      return
    }
    await restoreInstallProgressSnapshots()
    const currentConflict = packageConflicts.value[key]
    if (action !== 'fail' && currentConflict) {
      applyInstallConflict(key, currentConflict)
      openConflictDialog(key)
      message.warning('发现新的版本冲突，请继续选择处理方式。')
    } else {
      markPackageFailure(key, error)
    }
    message.error(`模组安装未完成：${formatErrorMessage(error)}`)
  } finally {
    if (isCurrentPackageOperation(key, operationVersion)) {
      installingPackageKeys.value[key] = false
    }
  }
}

  const openConflictDialog = (key: string, force = false): void => {
  const conflict = packageConflicts.value[key]
  if (!conflict) {
    message.warning('未找到需要处理的安装冲突。')
    return
  }
  const dialogKey = buildConflictDialogKey(conflict)
  if (force) {
    activeConflictDialogKeys.value[key] = ''
  }
  if (activeConflictDialogKeys.value[key] === dialogKey) {
    return
  }
  if (!force && lastHandledConflictDialogKeys.value[key] === dialogKey) {
    return
  }
  activeConflictDialogKeys.value[key] = dialogKey

  const renderConflictHelp = (content: string) => h(NTooltip, {
    trigger: 'hover',
  }, {
    trigger: () => h(HelpCircle, {
      class: 'ml-1 inline-block align-[-2px] mod-conflict-help',
      size: 14,
      strokeWidth: 1.8,
    }),
    default: () => content,
  })
  const renderConflictRow = (label: string, value: string, help: string) => h('p', {}, [
    h('span', {class: 'font-medium mod-conflict-label'}, `${label}：`),
    h('span', {}, value),
    renderConflictHelp(help),
  ])
  const clearActiveConflictDialog = (): void => {
    if (activeConflictDialogKeys.value[key] === dialogKey) {
      activeConflictDialogKeys.value[key] = ''
    }
  }
  let closeConflictDialog: (() => void) | undefined
  const handleConflictDecision = (action: InstallConflictAction): void => {
    lastHandledConflictDialogKeys.value[key] = dialogKey
    closeConflictDialog?.()
    clearActiveConflictDialog()
    void resolveConflictAction(key, action)
  }
  const conflictDialog = dialog.warning({
    title: '处理模组版本冲突',
    content: () => h('div', {class: 'space-y-2 text-sm leading-6'}, [
      renderConflictRow('组件', conflict.componentName || conflict.componentKey, '发生冲突的模组组件。'),
      renderConflictRow(
        '当前已存在版本',
        `${conflict.existingComponentName || conflict.existingPackageName || conflict.existingPackageKey || '本地文件'} ${conflict.existingComponentVersion || '未知版本'}`,
        '游戏目录里已经存在的文件版本，可能来自其它模组、之前安装的模组，或手动放入的本地文件。',
      ),
      renderConflictRow(
        '本次将安装版本',
        `${conflict.componentName || conflict.componentKey} ${conflict.componentVersion || '未知版本'}`,
        '当前模组准备写入游戏目录的版本。选择覆盖会用这个版本替换当前已存在文件。',
      ),
      h('p', {class: 'break-all text-xs mod-conflict-path'}, `路径：${conflict.targetPath}`),
    ]),
    onClose: clearActiveConflictDialog,
    onAfterLeave: clearActiveConflictDialog,
    action: () => [
      h(NButton, {
        size: 'small',
        type: 'primary',
        onClick: () => handleConflictDecision('overwrite'),
      }, {default: () => '覆盖'}),
      h(NButton, {
        size: 'small',
        secondary: true,
        onClick: () => handleConflictDecision('skip'),
      }, {default: () => '跳过'}),
      h(NButton, {
        size: 'small',
        type: 'error',
        secondary: true,
        onClick: () => handleConflictDecision('fail'),
      }, {default: () => '失败'}),
    ],
  })
  closeConflictDialog = () => {
    clearActiveConflictDialog()
    conflictDialog.destroy()
  }
}

  const buildConflictDialogKey = (conflict: contract.InstallConflictDTO): string => {
  return [
    conflict.componentKey || '',
    conflict.targetPath || '',
    conflict.incomingSha256 || '',
    conflict.existingSha256 || '',
  ].join('|')
}

  const handleInstall = async (key: string): Promise<void> => {
  if (installingPackageKeys.value[key]) {
    return
  }
  if (!canInstallPackages.value) {
    message.warning('需要优先安装 BepInEx 后才能安装模组。')
    return
  }

  const pack = packageList.value.find((item) => item.key === key)
    || (resolvedForumPack.value?.key === key ? resolvedForumPack.value : undefined)
  if (!pack) {
    message.error('未找到要安装的模组。')
    return
  }

  installingPackageKeys.value[key] = true
  const operationVersion = nextPackageOperationVersion(key)
  resetPackageOperationState(key)
  packageProgress.value[key] = 1
  packageProgressStatus.value[key] = '准备安装'
  try {
    const result = await InstallRemotePackage(pack)
    if (!isCurrentPackageOperation(key, operationVersion)) {
      return
    }
    packageProgress.value[key] = 100
    packageProgressStatus.value[key] = result.message || '安装完成'
    isBepInExInstalled.value = result.bepInExStatus.installed
    bepInExVersion.value = result.bepInExStatus.installedVersion
    message.success(result.message || '模组安装完成')
    await syncInstalledPackageKeys(true)
  } catch (error) {
    if (!isCurrentPackageOperation(key, operationVersion) || cancellingPackageKeys.value[key]) {
      return
    }
    await restoreInstallProgressSnapshots()
    if (packageConflicts.value[key]) {
      openConflictDialog(key)
      message.warning('发现版本冲突，请选择处理方式。')
    } else {
      markPackageFailure(key, error)
      message.error(`模组安装失败：${formatErrorMessage(error)}`)
    }
  } finally {
    if (isCurrentPackageOperation(key, operationVersion)) {
      installingPackageKeys.value[key] = false
    }
  }
}

  // =============== 安装进度事件 ===============
// 说明：后端安装器通过 Wails runtime 事件推送下载、解压、复制与记录阶段进度。
// 边界：事件只更新正在操作的包；安装器最终结果仍以后端方法返回为准。
  const bindInstallProgressListener = (): void => {
  disposeInstallProgressListener?.()
  disposeInstallProgressListener = EventsOn('modDependence:installProgress', (payload: InstallProgressPayload) => {
    applyProgressPayload(payload)
  })
}

  // =============== 来源切换 ===============
// 说明：切换来源时重置分页与选中状态，统一使用包 key 映射安装状态。
  const handleSourceChange = async (): Promise<void> => {
  if (searchRefreshTimer !== undefined) {
    window.clearTimeout(searchRefreshTimer)
    searchRefreshTimer = undefined
  }
  selectedPackKey.value = ''
  dialogVisible.value = false
  packageList.value = []
  cancellingPackageKeys.value = {}
  failedPackageKeys.value = {}
  packageFailureMessages.value = {}
  packageConflicts.value = {}
  activeConflictDialogKeys.value = {}
  lastHandledConflictDialogKeys.value = {}
  packageOperationVersions.value = {}
  packageProgress.value = {}
  packageProgressStatus.value = {}
  packageDownloadSpeeds.value = {}
  currentPage.value = 0
  totalPackages.value = 0
  reachedPackageEnd.value = false
  await refreshPackages(false)
  await restoreInstallProgressSnapshots()
}

  // =============== BepInEx 前置安装 ===============
// 说明：在模组页直接触发前置框架安装，成功后刷新页面安装许可状态。
// 边界：安装失败时保留市场浏览能力，但继续阻止模组安装。
  const installBepInExFromModPage = async (): Promise<void> => {
  if (isInstallingBepInEx.value || isCheckingBepInEx.value) {
    return
  }

  isInstallingBepInEx.value = true
  try {
    const result = await installBepInEx()
    isBepInExInstalled.value = result.status.installed
    bepInExVersion.value = result.status.installedVersion

    if (result.status.installed) {
      message.success(result.message || 'BepInEx 已安装')
    } else {
      message.warning('BepInEx 安装未完成，请稍后重试。')
    }
  } catch (error) {
    message.error(`BepInEx 安装失败：${formatErrorMessage(error)}`)
  } finally {
    isInstallingBepInEx.value = false
  }
}

  // =============== 封面地址 ===============
// 说明：返回 Thunderstore API 提供的绝对封面地址。
// 边界：空值或相对地址返回空字符串，不再拼接本项目服务器地址。
  const resolveCoverUrl = (coverUrl?: string): string => {
  const trimmedCoverUrl = (coverUrl || '').trim()
  if (!trimmedCoverUrl) {
    return ''
  }
  if (/^https?:\/\//i.test(trimmedCoverUrl)) {
    return trimmedCoverUrl
  }

  return ''
}

  // =============== 游戏与前置框架检查 ===============
// 说明：沿用游戏设置页保存的游戏目录，目录有效时同步刷新 BepInEx 状态与本地安装标记。
// 边界：目录读取失败或已失效时按不可用处理，避免在错误目录下继续安装。
  const refreshGamePathAvailability = async (): Promise<void> => {
  isCheckingGamePath.value = true
  try {
    await loadGameDirectory()
    canOpenModPage.value = Boolean(gameDirectory.value)
    if (canOpenModPage.value) {
      await refreshBepInExAvailability()
      await syncInstalledPackageKeys()
      if (packageList.value.length === 0 && !isLoadingPackages.value) {
        await refreshPackages(false)
      }
    } else {
      isBepInExInstalled.value = false
      bepInExVersion.value = ''
    }
  } catch {
    canOpenModPage.value = false
    isBepInExInstalled.value = false
    bepInExVersion.value = ''
  } finally {
    isCheckingGamePath.value = false
  }
}

  const refreshBepInExAvailability = async (): Promise<void> => {
  isCheckingBepInEx.value = true
  try {
    const status = await getBepInExStatus()
    isBepInExInstalled.value = status.installed
    bepInExVersion.value = status.installedVersion
  } catch {
    isBepInExInstalled.value = false
    bepInExVersion.value = ''
  } finally {
    isCheckingBepInEx.value = false
  }
}

  // =============== 社区论坛模组定位 ===============
  // 说明：当用户从社区论坛模组卡跳转至模组市场时，按 namespace/packageName 和可选版本号解析并直接打开对应详情弹窗。
  const applyPendingForumModTarget = async (): Promise<void> => {
  const target = consumePendingForumModTarget()
  if (!target || !canOpenModPage.value) {
    return
  }
  if (selectedSource.value !== 'thunderstore') {
    selectedSource.value = 'thunderstore'
  }
  try {
    const resolved = await ResolveThunderstorePackage(target.namespace, target.packageName, target.version || '')
    if (resolved?.key) {
      resolvedForumPack.value = resolved
      if (!packageList.value.some((pack) => pack.key === resolved.key)) {
        packageList.value = [resolved, ...packageList.value]
      }
      await syncInstalledPackageKeys()
      selectedPackKey.value = resolved.key
      dialogVisible.value = true
      return
    }
  } catch (error) {
    message.warning(`未能直接定位该模组版本，已改为按包名搜索：${formatErrorMessage(error)}`)
  }
  searchKeyword.value = target.packageName || target.namespace
  await refreshPackages(false)
}

  onMounted(async () => {
  bindInstallProgressListener()
  await restoreInstallProgressSnapshots()
  await refreshGamePathAvailability()
  await applyPendingForumModTarget()
  await nextTick()
  observeLoadMoreTarget()
})
  onActivated(async () => {
  await restoreInstallProgressSnapshots()
  await refreshGamePathAvailability()
  await applyPendingForumModTarget()
  await nextTick()
  observeLoadMoreTarget()
})
  watch(pendingForumModTarget, (target) => {
  if (target && canOpenModPage.value) {
    void applyPendingForumModTarget()
  }
})
  onBeforeUnmount(() => {
  packageQuerySeq += 1
  loadMoreObserver?.disconnect()
  disposeInstallProgressListener?.()
  disposeInstallProgressListener = null
  if (searchRefreshTimer !== undefined) {
    window.clearTimeout(searchRefreshTimer)
    searchRefreshTimer = undefined
  }
})

  watch(searchKeyword, scheduleSearchRefresh)

  return {
    ...descriptionTranslation,
    router,
    sourceOptions,
    selectedSource,
    searchKeyword,
    dialogVisible,
    isCheckingGamePath,
    isCheckingBepInEx,
    isInstallingBepInEx,
    canOpenModPage,
    isBepInExInstalled,
    packageList,
    loadMoreTarget,
    installedPackageKeys,
    installingPackageKeys,
    failedPackageKeys,
    packageProgress,
    packageProgressStatus,
    packageDownloadSpeeds,
    packageFailureMessages,
    packageConflicts,
    selectedPack,
    hasLoadedAllPackages,
    isManualSource,
    canInstallPackages,
    selectedSourceLabel,
    bepinExStatusTitle,
    bepinExStatusDescription,
    packageLoadError,
    isLoadingPackages,
    totalPackages,
    openPack,
    handleUninstall,
    openConflictDialog,
    cancelInstall,
    handleInstall,
    refreshPackages,
    handleSourceChange,
    installBepInExFromModPage,
    resolveCoverUrl,
  }
}


