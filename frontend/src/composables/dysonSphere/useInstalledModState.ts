import {NButton, useDialog, useMessage} from 'naive-ui'
import {computed, h, onActivated, onBeforeUnmount, onDeactivated, onMounted, reactive, ref} from 'vue'
import {
  CancelRemotePackageInstall, ContinueRemotePackageInstall,
  ListInstallProgressSnapshots, UninstallRemotePackage,
} from '../../../wailsjs/go/modDependence/InstallerService'
import {EventsOn} from '../../../wailsjs/runtime/runtime'
import type {contract, updates} from '../../../wailsjs/go/models'
import {installedMods} from '../../services/installed-mod-repository'
import {checkInstalledModUpdates, updateInstalledMod} from '../../services/mod-updates'
import type {InstalledModUpdateTask} from '../../types/mod-update'
import type {InstallProgressPayload} from '../../types/mod'
import {formatDownloadSpeed, formatErrorMessage} from '../../utils/format'

// =============== 更新任务的页面间恢复 ===============
// 说明：旧卡片映射新任务 key；组件重建后保留映射，由后端快照补齐进度，不自动重放安装。
const updateTasks = reactive<Record<string, InstalledModUpdateTask>>({})
const packageIdentity = (key: string): string => key.split(':').slice(0, 3).join(':').toLowerCase()
// 说明：进入页面自动检查远端索引的最小间隔，兼顾及时发现新版本与避免短时间反复拉取全量索引。
const AUTO_REMOTE_CHECK_INTERVAL_MS = 30_000

// =============== 已安装市场模组与更新 ===============
// 说明：本地列表先显示，版本检查在后台完成；更新复用现有安装器，不先卸载旧版。
export const useInstalledModState = (onUpdated?: () => Promise<void>) => {
  const message = useMessage()
  const dialog = useDialog()
  const installedQuery = installedMods.use(() => true)
  const installedPackages = computed(() => installedQuery.data.value ?? [])
  const isLoadingInstalledPackages = ref(false)
  const uninstallingPackageKeys = ref<Record<string, boolean>>({})
  const selectedInstalledPackageKey = ref('')
  const packageUpdates = ref<Record<string, updates.PackageUpdate>>({})
  const isCheckingUpdates = ref(false)
  const hasActiveOperation = computed(() => Object.values(updateTasks).some((task) => (
    task.running || task.requesting || Boolean(task.conflict)
  )) || Object.values(uninstallingPackageKeys.value).some(Boolean))
  const selectedInstalledPackage = computed(() => (
    installedPackages.value.find((pack) => pack.packageKey === selectedInstalledPackageKey.value) ?? null
  ))
  let active = true
  let disposed = false
  let loading: Promise<void> | null = null
  let pendingCheckForUpdates = false
  let checking: Promise<void> | null = null
  let checkingForced = false
  let showFeedbackOnActiveCheck = false
  let lastCheckedFingerprint = ''
  let lastCheckedAt = 0
  let lastRemoteCheckedAt = 0
  let reloadTimer: number | undefined
  let stopProgress: (() => void) | undefined
  const fingerprint = (): string => installedPackages.value.map((pack) => pack.packageKey).sort().join('|')

  // =============== 安装事件映射 ===============
  // 说明：按 targetKey 匹配更新；页面重载后由同一来源和模组身份恢复旧卡片映射。
  const applyProgress = (payload: InstallProgressPayload): void => {
    if (!payload?.packageKey || disposed) return
    let task = Object.values(updateTasks).find((item) => item.targetKey === payload.packageKey)
    if (!task && (payload.state === 'running' || payload.state === 'conflict')) {
      const pack = installedPackages.value.find((item) => item.source === 'thunderstore'
        && item.packageKey !== payload.packageKey && packageIdentity(item.packageKey) === packageIdentity(payload.packageKey))
      if (!pack) return
      updateTasks[pack.packageKey] = {
        packageKey: pack.packageKey, targetKey: payload.packageKey,
        running: false, requesting: false, cancelRequested: false,
        percent: 0, status: '', downloadSpeed: '', failureMessage: '',
      }
      task = updateTasks[pack.packageKey]
    }
    if (!task) return
    const isRunning = !payload.state || payload.state === 'running'
    task.percent = Math.max(0, Math.min(100, Number.isFinite(payload.percent) ? payload.percent : 0))
    // 说明：用户已发起取消且后端仍在推送常规运行态进度时保留“正在取消更新”提示，直到进入清理超时提示或终态再更新文案。
    if (!(task.cancelRequested && isRunning && payload.stage !== 'cleanup')) {
      task.status = payload.status || payload.message || '正在更新'
    }
    task.downloadSpeed = isRunning && payload.stage === 'download' ? formatDownloadSpeed(payload.bytesPerSecond || 0) : ''
    task.running = isRunning
    task.conflict = payload.state === 'conflict' ? payload.conflict : undefined
    task.failureMessage = payload.state === 'failed' || payload.state === 'conflict'
      ? payload.errorMessage || payload.conflict?.message || payload.message || '更新未完成' : ''
    const cleanupFailed = Boolean(payload.errorMessage?.includes('清理失败'))
    const isCleanCancelled = payload.state === 'failed' && !cleanupFailed
      && (task.cancelRequested || payload.status === '安装已取消' || payload.errorMessage === '安装已取消')
    if (isCleanCancelled) {
      task.failureMessage = ''
      task.status = '已取消更新'
    }
    if (!isRunning && !task.requesting) {
      task.cancelRequested = false
    }
    if (payload.state === 'done' || payload.state === 'installed' || payload.state === 'uninstalled') {
      task.failureMessage = ''
      if (reloadTimer !== undefined) window.clearTimeout(reloadTimer)
      reloadTimer = window.setTimeout(() => { if (!disposed) void loadInstalledPackages() }, 100)
    }
  }

  // 说明：快照恢复只读，不依据远端最新版本改写正在运行的 targetKey；
  //       同时对已不在后端快照中的非请求中任务执行收口，避免离开页面或漏收事件后卡片永久停留在更新中。
  const restoreUpdateSnapshots = async (): Promise<void> => {
    try {
      const snapshots = await ListInstallProgressSnapshots()
      if (disposed) return
      const snapshotByKey = new Map<string, InstallProgressPayload>()
      for (const snapshot of snapshots) {
        const payload = snapshot as InstallProgressPayload
        if (payload?.packageKey) snapshotByKey.set(payload.packageKey, payload)
        applyProgress(payload)
      }
      for (const [key, task] of Object.entries(updateTasks)) {
        if (task.requesting) continue
        const snapshot = snapshotByKey.get(task.targetKey)
        if (!snapshot) {
          if (task.running || task.conflict || task.cancelRequested) {
            delete updateTasks[key]
          }
          continue
        }
        if (snapshot.state !== 'running') {
          task.running = false
          task.cancelRequested = false
          task.downloadSpeed = ''
          if (!task.conflict && !task.failureMessage) {
            delete updateTasks[key]
          }
        }
      }
    } catch { /* 本地列表继续展示，下一次进入或实时事件再次补齐进度。 */ }
  }

  // =============== 后台检查更新 ===============
  // 说明：首次进入及超过冷却期重入时自动向远端核对最新索引（断网由后端自动回退本地缓存）；
  //       短时间内仅列表变化则复用近期索引快速计算，手动检查强制刷新并弹出结果反馈。
  const checkUpdates = (forceRefresh = false, showFeedback = false): Promise<void> => {
    if (disposed) return Promise.resolve()
    const hasThunderstorePackage = installedPackages.value.some((pack) => pack.source === 'thunderstore')
    if (!hasThunderstorePackage) {
      packageUpdates.value = {}
      lastCheckedFingerprint = ''
      lastCheckedAt = 0
      lastRemoteCheckedAt = 0
      return Promise.resolve()
    }
    const current = fingerprint()
    const now = Date.now()
    const shouldRefreshRemote = forceRefresh
      || lastRemoteCheckedAt === 0
      || now - lastRemoteCheckedAt >= AUTO_REMOTE_CHECK_INTERVAL_MS
    if (checking) {
      if (shouldRefreshRemote && !checkingForced) {
        return checking.then(() => checkUpdates(true, showFeedback))
      }
      if (showFeedback) showFeedbackOnActiveCheck = true
      return checking
    }
    if (!forceRefresh && !shouldRefreshRemote && current === lastCheckedFingerprint && now - lastCheckedAt < AUTO_REMOTE_CHECK_INTERVAL_MS) {
      return Promise.resolve()
    }
    isCheckingUpdates.value = true
    checkingForced = shouldRefreshRemote
    showFeedbackOnActiveCheck = showFeedback
    checking = (async (): Promise<void> => {
      try {
        const results = await checkInstalledModUpdates(shouldRefreshRemote)
        if (disposed || fingerprint() !== current) return
        packageUpdates.value = Object.fromEntries(results.map((item) => [item.packageKey, item]))
        const finishedAt = Date.now()
        lastCheckedFingerprint = current
        lastCheckedAt = finishedAt
        if (shouldRefreshRemote) lastRemoteCheckedAt = finishedAt
        if (showFeedbackOnActiveCheck && active) {
          message.success(results.length ? `发现 ${results.length} 个模组可更新` : '市场模组已是最新版本')
        }
      } catch (error) {
        if (showFeedbackOnActiveCheck && active && !disposed) {
          message.error(`检查模组更新失败：${formatErrorMessage(error)}`)
        }
      } finally {
        isCheckingUpdates.value = false
        checking = null
        checkingForced = false
        showFeedbackOnActiveCheck = false
        if (!disposed && fingerprint() !== current) queueMicrotask(() => { if (!disposed) void checkUpdates() })
      }
    })()
    return checking
  }

  // 说明：本地记录先返回，不等待远端检查；成功后新 key 替换旧卡片，失败保留旧版。
  const loadInstalledPackages = (checkForUpdates = true): Promise<void> => {
    if (checkForUpdates) pendingCheckForUpdates = true
    if (loading) return loading
    isLoadingInstalledPackages.value = true
    loading = (async (): Promise<void> => {
      try {
        const list = await installedMods.load(true, true)
        if (disposed) return
        const keys = new Set(list.map((pack) => pack.packageKey))
        packageUpdates.value = Object.fromEntries(Object.entries(packageUpdates.value).filter(([key]) => keys.has(key)))
        for (const [key, task] of Object.entries(updateTasks)) {
          if (!keys.has(key) && !task.requesting && !task.running && !task.conflict) delete updateTasks[key]
        }
        await restoreUpdateSnapshots()
        const shouldCheck = pendingCheckForUpdates
        pendingCheckForUpdates = false
        if (shouldCheck && !hasActiveOperation.value) void checkUpdates()
      } catch (error) {
        pendingCheckForUpdates = false
        if (active && !disposed) message.error(`读取已安装模组失败：${formatErrorMessage(error)}`)
      } finally {
        isLoadingInstalledPackages.value = false
        loading = null
      }
    })()
    return loading
  }

  const openInstalledPackage = (key: string): void => { selectedInstalledPackageKey.value = key }
  const closeInstalledPackage = (): void => { selectedInstalledPackageKey.value = '' }

  // =============== 更新执行与取消 ===============
  // 说明：点击徽标只启动一次升级；先建立旧卡片到新任务的映射，再调用后端。
  const executeUpdate = async (key: string, continuation = false): Promise<void> => {
    if (disposed || (!continuation && hasActiveOperation.value)) return
    const update = packageUpdates.value[key]
    const previous = updateTasks[key]
    const targetKey = continuation ? previous?.targetKey : update?.latestPackage.key
    if (!targetKey) return
    updateTasks[key] = {
      packageKey: key, targetKey, running: true, requesting: true, cancelRequested: false,
      percent: continuation ? previous?.percent ?? 0 : 0,
      status: continuation ? '正在继续更新' : '准备更新', downloadSpeed: '', failureMessage: '',
    }
    const task = updateTasks[key]
    try {
      const result = continuation ? await ContinueRemotePackageInstall(targetKey, 'overwrite') : await updateInstalledMod(key, targetKey)
      task.running = false
      task.percent = 100
      task.status = '更新完成'
      if (selectedInstalledPackageKey.value === key) selectedInstalledPackageKey.value = result.packageKey
      delete packageUpdates.value[key]
      if (!disposed) {
        await loadInstalledPackages()
        await onUpdated?.()
        if (active) message.success('模组更新完成')
      }
    } catch (error) {
      task.running = false
      task.downloadSpeed = ''
      const wasCancelRequested = task.cancelRequested
      const errorText = formatErrorMessage(error)
      const cleanupFailed = errorText.includes('清理失败')
      if (wasCancelRequested && !cleanupFailed) {
        task.failureMessage = ''
        task.status = '已取消更新'
        delete updateTasks[key]
        if (active && !disposed) message.warning('已取消模组更新')
      } else {
        const snapshots = await ListInstallProgressSnapshots().catch(() => [])
        if (!disposed) snapshots.forEach((snapshot) => applyProgress(snapshot as InstallProgressPayload))
        // 说明：后端调用已经返回错误，当前任务不应继续处于运行中。
        task.running = false
        task.cancelRequested = false
        if (!task.conflict) {
          task.failureMessage = errorText
          task.status = wasCancelRequested ? '取消清理失败' : '更新失败'
        }
        if (active && !disposed) message.error(`模组更新未完成：${errorText}`)
      }
    } finally {
      task.running = false
      task.requesting = false
      task.cancelRequested = false
      task.downloadSpeed = ''
      if (!disposed) {
        await loadInstalledPackages()
        if (!hasActiveOperation.value) void checkUpdates()
      }
    }
  }

  const updateInstalledPackage = async (key: string): Promise<void> => executeUpdate(key)

  // 说明：取消失败时必须恢复原状态并与后端快照和已安装列表重新对账，避免卡片永久卡死在「正在取消更新」。
  const cancelPackageUpdate = async (key: string): Promise<void> => {
    const task = updateTasks[key]
    if (!task || !task.running || task.cancelRequested) return
    const targetKey = task.targetKey
    const previousStatus = task.status
    task.cancelRequested = true
    task.status = '正在取消更新'
    try {
      await CancelRemotePackageInstall(targetKey)
      // 说明：跨页恢复的任务由后台独立驱动，取消返回后主动对账以确保卡片立即收敛。
      if (!disposed && !task.requesting) {
        await loadInstalledPackages(false)
        const current = updateTasks[key]
        if (current && !current.running && !current.conflict && !current.failureMessage) {
          delete updateTasks[key]
        }
        if (active && (!updateTasks[key] || !updateTasks[key].failureMessage)) {
          message.warning('已取消模组更新')
        }
        if (!hasActiveOperation.value) void checkUpdates()
      }
    } catch (error) {
      task.cancelRequested = false
      task.status = previousStatus
      task.downloadSpeed = ''
      const errorText = formatErrorMessage(error)
      const noActiveInstall = errorText.includes('当前没有正在安装的整合包')
      if (!task.requesting || noActiveInstall) {
        task.running = false
      }
      if (!disposed) {
        await loadInstalledPackages(false)
        if (!hasActiveOperation.value) void checkUpdates()
      }
      if (!active || disposed) return
      const current = updateTasks[key]
      const stillRunning = Boolean(current?.running)
      if (noActiveInstall && !stillRunning) {
        // 说明：后端确认已无活跃安装且对账后任务已结束，按真实结果轻提示而非重复报“取消失败”。
        if (!task.requesting) {
          if (!installedPackages.value.some((pack) => pack.packageKey === key)) {
            message.info('该模组更新已完成')
          } else if (current?.conflict) {
            message.warning('更新存在文件冲突，请点击修复按钮处理')
          } else if (current?.failureMessage) {
            message.error(`模组更新未完成：${current.failureMessage}`)
          } else {
            message.info('未检测到正在运行的更新任务，已刷新最新状态')
          }
        }
        return
      }
      message.error(`取消更新失败：${errorText}`)
    }
  }

  // 说明：调用安装器 fail 决策终止挂起的更新冲突并清理临时文件；后端以终止错误返回，需通过快照核实冲突是否已解除。
  const abandonPackageUpdate = async (key: string): Promise<void> => {
    const task = updateTasks[key]
    if (disposed || !task?.conflict || task.requesting) return
    const targetKey = task.targetKey
    task.requesting = true
    task.running = false
    task.status = '正在放弃更新'
    let terminateError: unknown = null
    try {
      await ContinueRemotePackageInstall(targetKey, 'fail')
    } catch (error) {
      terminateError = error
    }
    try {
      let snapshots: contract.InstallProgressSnapshot[] | null = null
      try {
        snapshots = await ListInstallProgressSnapshots()
      } catch {
        snapshots = null
      }
      const remainingConflict = snapshots?.find(
        (snapshot) => snapshot.packageKey === targetKey && snapshot.state === 'conflict',
      )
      const errorText = terminateError ? formatErrorMessage(terminateError) : ''
      const terminatedWithoutSnapshot = snapshots === null
        && (errorText.includes('用户选择终止安装') || errorText.includes('没有待处理的安装冲突') || errorText.includes('没有可继续处理的安装冲突'))
      if (remainingConflict || (snapshots === null && !terminatedWithoutSnapshot)) {
        if (!disposed) {
          if (remainingConflict) {
            applyProgress(remainingConflict as InstallProgressPayload)
          }
          if (active) {
            message.error(`放弃更新失败：${errorText || '冲突状态未能清理'}`)
          }
        }
        return
      }
      // 后端冲突已清理：移除本地冲突任务并解除全局 hasActiveOperation 锁定。
      delete updateTasks[key]
      if (!disposed) {
        await loadInstalledPackages()
        await onUpdated?.()
        if (active) message.info('已放弃本次模组更新')
      }
    } finally {
      if (updateTasks[key]) {
        updateTasks[key].requesting = false
      }
    }
  }

  // 说明：异常冲突提供覆盖继续、放弃更新与暂不处理三个明确决策，避免冲突态永久阻塞资源库操作。
  const repairPackageUpdate = (key: string): void => {
    const task = updateTasks[key]
    if (!task?.conflict || task.requesting) return
    let closeDialog: (() => void) | undefined
    const conflictDialog = dialog.warning({
      title: '处理模组更新冲突',
      content: task.conflict.message || '目标文件存在冲突，请选择覆盖并继续，或放弃本次更新以恢复其它模组操作。',
      action: () => [
        h(NButton, {
          size: 'small',
          type: 'primary',
          onClick: () => {
            closeDialog?.()
            void executeUpdate(key, true)
          },
        }, {default: () => '覆盖并继续'}),
        h(NButton, {
          size: 'small',
          type: 'error',
          secondary: true,
          onClick: () => {
            closeDialog?.()
            void abandonPackageUpdate(key)
          },
        }, {default: () => '放弃更新'}),
        h(NButton, {
          size: 'small',
          secondary: true,
          onClick: () => {
            closeDialog?.()
          },
        }, {default: () => '暂不处理'}),
      ],
    })
    closeDialog = () => {
      conflictDialog.destroy()
    }
  }

  // =============== 卸载与生命周期 ===============
  const uninstallInstalledPackage = async (key: string): Promise<void> => {
    if (hasActiveOperation.value) { message.warning('请等待当前模组操作完成'); return }
    uninstallingPackageKeys.value[key] = true
    try {
      const result = await UninstallRemotePackage(key)
      if (active && !disposed) message.success(result.message || '模组已卸载')
      if (selectedInstalledPackageKey.value === key) closeInstalledPackage()
      await loadInstalledPackages()
    } catch (error) {
      if (active && !disposed) message.error(`模组卸载失败：${formatErrorMessage(error)}`)
      throw error
    } finally { uninstallingPackageKeys.value[key] = false }
  }

  onMounted(() => { stopProgress = EventsOn('modDependence:installProgress', (payload: InstallProgressPayload) => applyProgress(payload)) })
  onActivated(() => { active = true })
  onDeactivated(() => { active = false })
  onBeforeUnmount(() => {
    disposed = true
    stopProgress?.()
    if (reloadTimer !== undefined) window.clearTimeout(reloadTimer)
  })

  return {
    installedPackages, isLoadingInstalledPackages, uninstallingPackageKeys, selectedInstalledPackage,
    packageUpdates, isCheckingUpdates, hasActiveOperation, updateTasks,
    loadInstalledPackages, openInstalledPackage, closeInstalledPackage, uninstallInstalledPackage,
    checkUpdates, updateInstalledPackage, cancelPackageUpdate, repairPackageUpdate, abandonPackageUpdate,
  }
}
