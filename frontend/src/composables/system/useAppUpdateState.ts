import {computed, ref} from 'vue'
import {updater} from '../../../wailsjs/go/models'
import {CheckAppUpdate, UpdateAppSelf} from '../../../wailsjs/go/system/UpdateService'
import {EventsOn, Quit} from '../../../wailsjs/runtime/runtime'
import {isDevAppVersion} from '../../utils/app-version'
import {formatErrorMessage, formatFileSize} from '../../utils/format'

// =============== 更新包下载进度 ===============
// 说明：与后端 system:appUpdateProgress 快照对应；大小未知时只展示已下载状态，不伪造百分比。
export interface AppUpdateProgress {
  readonly stage: 'downloading' | 'verifying'
  readonly downloadedBytes: number
  readonly totalBytes: number
}
const appUpdateProgress = ref<AppUpdateProgress | null>(null)

// 说明：所有更新入口共用字节比例和阶段文案；总量未知时仍展示实际已下载量，不用计时器模拟进度。
// 边界：满进度只表示下载结束，是否更新成功仍以后端调用结果为准。
const appUpdatePercentage = computed(() => {
  const progress = appUpdateProgress.value
  if (progress?.stage === 'verifying') return 100
  if (!progress || progress.totalBytes <= 0) return undefined
  return Math.min(100, Math.max(0, progress.downloadedBytes / progress.totalBytes * 100))
})
const appUpdateLabel = computed(() => {
  const progress = appUpdateProgress.value
  if (!progress) return '准备更新…'
  if (progress.stage === 'verifying') return '校验更新包…'
  return appUpdatePercentage.value === undefined
    ? `已下载 ${formatFileSize(progress.downloadedBytes)}`
    : `下载 ${Math.floor(appUpdatePercentage.value)}%`
})
const appUpdateDetail = computed(() => {
  const progress = appUpdateProgress.value
  if (!progress) return '正在检查版本并连接下载源…'
  const downloaded = formatFileSize(progress.downloadedBytes)
  if (progress.stage === 'verifying') return `已下载 ${downloaded}，正在校验，完成后等待退出安装…`
  return progress.totalBytes > 0
    ? `${downloaded} / ${formatFileSize(progress.totalBytes)}`
    : `已下载 ${downloaded}（总大小未知）`
})

interface AppUpdateCheckOptions {
  readonly force?: boolean
}

type AppUpdateAutoRetryTrigger = 'online' | 'focus'

interface AppUpdateCheckResult {
  readonly result: updater.CheckResult | null
  readonly skipped: boolean
}

const appUpdateInfo = ref<updater.CheckResult | null>(null)
// 说明：所有更新入口共用待安装版本，切换页面或关闭弹窗不会丢失退出安装状态。
const preparedTargetVersion = ref('')
// 最近一次成功取得检查结果的时间，与检查结果同属程序周期缓存
const appUpdateCheckedAt = ref<Date | null>(null)
const isCheckingAppUpdate = ref(false)
const isUpdatingApp = ref(false)
// 说明：统一判定当前是否存在匹配本机平台的可用更新包，供标题栏、弹窗与设置页共用。
const hasAvailableAppUpdate = computed(() => Boolean(appUpdateInfo.value?.hasUpdate && appUpdateInfo.value.assetName))
// 说明：单次运行周期内仅允许自动弹出一次更新弹窗；弹窗弹出、用户手动打开或在设置页直接看到更新后即置位。
const hasAutoPromptedAppUpdateInSession = ref(false)
// 说明：启动自动检查失败后允许在联网或窗口聚焦时低频补检；命中限流时延长冷却，避免反复触发渠道限流。
const AUTO_CHECK_ONLINE_MIN_INTERVAL_MS = 1_000
const AUTO_CHECK_FOCUS_BACKOFF_MS = [60_000, 180_000, 300_000] as const
const AUTO_CHECK_RATE_LIMIT_COOLDOWN_MS = 5 * 60_000
const AUTO_CHECK_MAX_FOCUS_RETRIES = 5
const RATE_LIMIT_ERROR_PATTERN = /rate limit|too many requests|\b429\b/i
// 下载校验完成后自动倒计时退出安装（默认 5 秒），用户可立即重启或点“稍后”取消自动退出。
const AUTO_RESTART_DELAY_SECONDS = 5
const autoRestartSeconds = ref<number | null>(null)
const isRestartingApp = ref(false)
let autoRestartTimer: ReturnType<typeof setInterval> | null = null
let hasCheckedAppUpdateInProgramSession = false
let hasFailedAutoAppUpdateCheck = false
let lastAppUpdateCheckFailedAt = 0
let lastAppUpdateCheckRateLimited = false
let focusAutoCheckRetryCount = 0
let appUpdateCheckPromise: Promise<updater.CheckResult> | null = null

// =============== 首次自动弹窗资格判定 ===============
// 说明：仅正式版本（排除 0.0.0 / dev 等开发版）在单次运行周期内首次检测到可用更新且尚未处理时允许自动弹窗。
// 边界：不隐藏标题栏手动更新入口；进入下载、待安装或重启交接状态后不再自动弹出。
const canAutoPromptAppUpdate = computed(() => {
  const info = appUpdateInfo.value
  if (!info || !hasAvailableAppUpdate.value) return false
  if (hasAutoPromptedAppUpdateInSession.value) return false
  if (preparedTargetVersion.value || isUpdatingApp.value || isRestartingApp.value) return false
  if (isDevAppVersion(info.currentVersion)) return false
  return true
})

const consumeAppUpdateAutoPrompt = (): void => {
  hasAutoPromptedAppUpdateInSession.value = true
}

// =============== 自动退出与重启交接 ===============
// 说明：下载并校验完成后自动倒计时调用 Wails Quit()，进入 App.beforeClose 交接更新助手完成替换并重启；
//       倒计时挂载在模块级，切换设置页或关闭弹窗后依然可靠执行，除非用户主动取消。
const cancelAutoRestartCountdown = (): void => {
  if (autoRestartTimer !== null) {
    clearInterval(autoRestartTimer)
    autoRestartTimer = null
  }
  autoRestartSeconds.value = null
}

const quitAndInstallUpdate = (): void => {
  if (isRestartingApp.value) return
  cancelAutoRestartCountdown()
  isRestartingApp.value = true
  try {
    Quit()
  } catch {
    isRestartingApp.value = false
  }
}

const startAutoRestartCountdown = (seconds = AUTO_RESTART_DELAY_SECONDS): void => {
  cancelAutoRestartCountdown()
  if (isRestartingApp.value) return
  const initial = Math.max(0, Math.floor(seconds))
  if (initial === 0) {
    quitAndInstallUpdate()
    return
  }
  autoRestartSeconds.value = initial
  autoRestartTimer = setInterval(() => {
    const remaining = (autoRestartSeconds.value ?? 1) - 1
    if (remaining <= 0) {
      quitAndInstallUpdate()
      return
    }
    autoRestartSeconds.value = remaining
  }, 1000)
}

// =============== 应用更新运行期状态 ===============
// 说明：缓存本次程序周期内的自动更新检查结果，并在启动检查失败时提供联网/聚焦补检能力。
// 边界：重启应用后模块状态会重新初始化；手动检查会强制刷新远端状态。
export const useAppUpdateState = () => {
  const checkAppUpdate = async (
    options: AppUpdateCheckOptions = {},
  ): Promise<AppUpdateCheckResult> => {
    if (preparedTargetVersion.value) {
      return {
        result: appUpdateInfo.value,
        skipped: true,
      }
    }

    if (!options.force && hasCheckedAppUpdateInProgramSession && !appUpdateCheckPromise) {
      return {
        result: appUpdateInfo.value,
        skipped: true,
      }
    }

    if (!appUpdateCheckPromise) {
      isCheckingAppUpdate.value = true
      appUpdateCheckPromise = CheckAppUpdate()
        .then((result) => {
          appUpdateInfo.value = result
          appUpdateCheckedAt.value = new Date()
          hasCheckedAppUpdateInProgramSession = true
          hasFailedAutoAppUpdateCheck = false
          lastAppUpdateCheckFailedAt = 0
          lastAppUpdateCheckRateLimited = false
          focusAutoCheckRetryCount = 0
          return result
        })
        .catch((error: unknown) => {
          hasCheckedAppUpdateInProgramSession = Boolean(appUpdateInfo.value)
          if (!appUpdateInfo.value) {
            hasFailedAutoAppUpdateCheck = true
          }
          lastAppUpdateCheckFailedAt = Date.now()
          lastAppUpdateCheckRateLimited = RATE_LIMIT_ERROR_PATTERN.test(formatErrorMessage(error))
          throw error
        })
        .finally(() => {
          isCheckingAppUpdate.value = false
          appUpdateCheckPromise = null
        })
    }

    const result = await appUpdateCheckPromise
    return {
      result,
      skipped: false,
    }
  }

  // 说明：仅在尚未取得有效检查结果且前次自动检查失败时补检；联网事件允许立即重试，聚焦事件按退避节流。
  // 边界：已取得过检查结果、离线状态、命中限流冷却或超过聚焦重试上限时静默跳过。
  const retryAppUpdateCheckIfNeeded = async (
    trigger: AppUpdateAutoRetryTrigger,
  ): Promise<AppUpdateCheckResult> => {
    if (
      preparedTargetVersion.value
      || isUpdatingApp.value
      || hasCheckedAppUpdateInProgramSession
      || appUpdateInfo.value
      || !hasFailedAutoAppUpdateCheck
      || appUpdateCheckPromise
    ) {
      return {
        result: appUpdateInfo.value,
        skipped: true,
      }
    }

    if (typeof navigator !== 'undefined' && navigator.onLine === false) {
      return {
        result: null,
        skipped: true,
      }
    }

    if (trigger === 'online') {
      focusAutoCheckRetryCount = 0
    } else if (focusAutoCheckRetryCount >= AUTO_CHECK_MAX_FOCUS_RETRIES) {
      return {
        result: null,
        skipped: true,
      }
    }

    const elapsed = Date.now() - lastAppUpdateCheckFailedAt
    const requiredCooldown = lastAppUpdateCheckRateLimited
      ? AUTO_CHECK_RATE_LIMIT_COOLDOWN_MS
      : trigger === 'online'
        ? AUTO_CHECK_ONLINE_MIN_INTERVAL_MS
        : AUTO_CHECK_FOCUS_BACKOFF_MS[Math.min(focusAutoCheckRetryCount, AUTO_CHECK_FOCUS_BACKOFF_MS.length - 1)]

    if (elapsed < requiredCooldown) {
      return {
        result: null,
        skipped: true,
      }
    }

    if (trigger === 'focus') {
      focusAutoCheckRetryCount += 1
    }

    return checkAppUpdate()
  }

  const updateAppSelf = async (): Promise<updater.UpdateResult> => {
    if (isUpdatingApp.value) {
      throw new Error('应用更新正在执行中，请稍候。')
    }

    const target = appUpdateInfo.value
    if (!target?.hasUpdate || !target.channel || !target.releaseId || !target.latestVersion) {
      throw new Error('请先检查并确认要下载的更新版本。')
    }

    consumeAppUpdateAutoPrompt()
    isUpdatingApp.value = true
    appUpdateProgress.value = null
    // 订阅覆盖整个更新调用，页面切换仍保留模块级进度；成功或失败均只清理本次监听。
    let stopProgress: (() => void) | undefined
    try {
      stopProgress = EventsOn('system:appUpdateProgress', (progress: AppUpdateProgress) => {
        if (!progress || !['downloading', 'verifying'].includes(progress.stage)
          || !Number.isFinite(progress.downloadedBytes) || progress.downloadedBytes < 0
          || !Number.isFinite(progress.totalBytes)) return
        appUpdateProgress.value = progress
      })
      const result = await UpdateAppSelf(target.channel, target.releaseId, target.latestVersion)
      // 说明：下载阶段无感切换至备用渠道时，若备用渠道走公开直链未携带发布说明或发布时间，保留原检查结果的同版本展示信息。
      if (result.check.latestVersion === target.latestVersion) {
        if (!result.check.releaseNotes && target.releaseNotes) {
          result.check.releaseNotes = target.releaseNotes
        }
        if (!result.check.publishedAt && target.publishedAt) {
          result.check.publishedAt = target.publishedAt
        }
        if (
          (!result.check.releaseName
            || result.check.releaseName === result.check.latestVersion
            || result.check.releaseName === `v${result.check.latestVersion}`)
          && target.releaseName
        ) {
          result.check.releaseName = target.releaseName
        }
      }
      appUpdateInfo.value = result.check
      if (result.prepared) {
        preparedTargetVersion.value = result.targetVersion || result.check.latestVersion
        startAutoRestartCountdown()
      }
      return result
    } finally {
      stopProgress?.()
      appUpdateProgress.value = null
      isUpdatingApp.value = false
    }
  }

  return {
    appUpdateInfo,
    hasAvailableAppUpdate,
    canAutoPromptAppUpdate,
    preparedTargetVersion,
    appUpdateCheckedAt,
    isCheckingAppUpdate,
    isUpdatingApp,
    isRestartingApp,
    autoRestartSeconds,
    appUpdateProgress,
    appUpdatePercentage,
    appUpdateLabel,
    appUpdateDetail,
    checkAppUpdate,
    retryAppUpdateCheckIfNeeded,
    consumeAppUpdateAutoPrompt,
    updateAppSelf,
    startAutoRestartCountdown,
    cancelAutoRestartCountdown,
    quitAndInstallUpdate,
  }
}

