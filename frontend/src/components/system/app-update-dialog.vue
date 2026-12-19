<script setup lang="ts">
import {CloudDownload, LogOut} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {computed} from 'vue'
import {useAppUpdateState} from '../../composables/system/useAppUpdateState'
import {formatErrorMessage} from '../../utils/format'
import ReleaseNotes from './release-notes.vue'
import AppUpdateButton from './app-update-button.vue'

const props = defineProps<{readonly show: boolean}>()
const emit = defineEmits<{(event: 'update:show', value: boolean): void}>()
const message = useMessage()
const {
  appUpdateInfo,
  hasAvailableAppUpdate,
  isUpdatingApp,
  isRestartingApp,
  autoRestartSeconds,
  appUpdateDetail,
  preparedTargetVersion,
  updateAppSelf,
  cancelAutoRestartCountdown,
  quitAndInstallUpdate,
} = useAppUpdateState()

// =============== 更新弹窗状态 ===============
const title = computed(() => `发现新版本 ${appUpdateInfo.value?.latestVersion || ''}`.trim())
const channelLabel = computed(() => {
  const channel = appUpdateInfo.value?.channel
  return channel === 'gitee' ? 'Gitee' : channel === 'github' ? 'GitHub' : ''
})
const isModalLocked = computed(() => isUpdatingApp.value || isRestartingApp.value)
const restartStatusText = computed(() => {
  const version = preparedTargetVersion.value
  if (!version) return ''
  if (isRestartingApp.value) return `正在退出并安装 ${version}，完成后将自动重新打开应用…`
  if (autoRestartSeconds.value !== null) {
    return `${version} 已下载并校验，${autoRestartSeconds.value} 秒后自动退出安装并重新打开应用…`
  }
  return `${version} 已下载并校验。退出后安装更新，完成后自动重新打开应用。`
})
const restartButtonText = computed(() => {
  if (isRestartingApp.value) return '正在退出并更新…'
  if (autoRestartSeconds.value !== null) return `立即退出并更新 (${autoRestartSeconds.value}s)`
  return '退出并更新'
})

// =============== 应用更新弹窗动作 ===============
// 说明：在标题栏版本提示打开后展示发布说明，并由弹窗底部按钮执行现有自更新流程。
// 边界：更新失败时保留弹窗和说明；准备完成后自动倒计时退出安装并重启，用户也可立即重启或取消倒计时。
const handleUpdate = async (): Promise<void> => {
  try {
    const result = await updateAppSelf()
    if (result.prepared) {
      message.success(result.message || '更新包已准备好，5 秒后将自动退出安装并重新打开应用。')
      return
    }

    message.info(result.message || '当前已是最新版本。')
  } catch (error) {
    message.error(`应用更新失败：${formatErrorMessage(error)}`)
  }
}
</script>

<template>
  <!-- ~ 应用更新内容弹窗 -->
  <!-- * 说明：展示新版本发布说明、稍后更新关闭入口与更新主操作，供启动首次自动提醒和标题栏版本提示打开 -->
  <!-- * 交互：更新与交接退出期间阻止关闭；下载校验完成后自动倒计时退出安装并重新打开，支持立即重启或取消倒计时 -->
  <!-- * 依赖：共享更新检查结果、useAppUpdateState 与 Wails Quit 运行时 -->
  <!-- * 边界：发布说明按 Markdown 渲染并清洗，链接只放行 https 且交给系统浏览器打开 -->
  <n-modal
    :show="props.show"
    preset="card"
    :title="title"
    :mask-closable="!isModalLocked"
    :close-on-esc="!isModalLocked"
    :closable="!isModalLocked"
    style="width: min(620px, calc(100vw - 32px));"
    @update:show="emit('update:show', $event)"
  >
    <section class="app-update-dialog-content" aria-label="更新内容">
      <!-- ~ 发布信息 -->
      <header class="app-update-dialog-release">
        <span class="app-update-dialog-release-name">{{ appUpdateInfo?.releaseName || '版本更新' }}</span>
        <span v-if="appUpdateInfo?.publishedAt" class="app-update-dialog-date">{{ appUpdateInfo.publishedAt }}</span>
        <span v-if="channelLabel" class="app-update-dialog-date">来源：{{ channelLabel }}</span>
      </header>
      <ReleaseNotes class="app-update-dialog-notes" :source="appUpdateInfo?.releaseNotes" empty-text="该版本没有附带更新说明。" />
      <p v-if="preparedTargetVersion" class="app-update-dialog-restart" role="status">
        {{ restartStatusText }}
      </p>
    </section>

    <template #footer>
      <div class="app-update-dialog-footer">
        <span v-if="isUpdatingApp" class="app-update-dialog-detail" role="status">{{ appUpdateDetail }}</span>
        <template v-if="preparedTargetVersion">
          <n-button
            v-if="autoRestartSeconds !== null && !isRestartingApp"
            secondary
            @click="cancelAutoRestartCountdown"
          >
            稍后退出
          </n-button>
          <n-button
            type="primary"
            :loading="isRestartingApp"
            :disabled="isRestartingApp"
            @click="quitAndInstallUpdate"
          >
            <template #icon>
              <LogOut :size="15" :stroke-width="1.8" />
            </template>
            <span class="app-update-dialog-restart-label">{{ restartButtonText }}</span>
          </n-button>
        </template>
        <template v-else>
          <n-button
            v-if="!isUpdatingApp"
            secondary
            @click="emit('update:show', false)"
          >
            稍后更新
          </n-button>
          <AppUpdateButton
            :disabled="!hasAvailableAppUpdate"
            @click="handleUpdate"
          >
            <template #icon>
              <CloudDownload :size="15" :stroke-width="1.8" />
            </template>
            立即更新
          </AppUpdateButton>
        </template>
      </div>
    </template>
  </n-modal>
</template>

<style scoped lang="scss">
.app-update-dialog-content {
  min-width: 0;
}

.app-update-dialog-release {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 8px;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--ds-border-subtle);
}

.app-update-dialog-release-name {
  color: var(--ds-text-primary);
  font-size: 13px;
  font-weight: 700;
}

.app-update-dialog-date {
  color: var(--ds-text-muted);
  font-size: 12px;
}

.app-update-dialog-notes {
  max-height: min(55vh, 480px);
  margin: 0;
  padding: 12px 0;
  overflow: auto;
  color: var(--ds-text-secondary);
  font-size: 13px;
  line-height: 1.75;
}

.app-update-dialog-restart {
  margin: 0;
  color: var(--ds-success);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.app-update-dialog-restart-label {
  font-variant-numeric: tabular-nums;
}

.app-update-dialog-footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 8px 16px;
}

.app-update-dialog-detail {
  color: var(--ds-text-secondary);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

</style>
