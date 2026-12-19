<script setup lang="ts">
import {Film, FolderOpen, RefreshCw, Trash2} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {computed, onBeforeUnmount, ref, watch} from 'vue'
import {buildForumMediaUrl, releaseForumLocalPreviews, selectForumVideo} from '../../services/forum'
import type {ForumResource, ForumSelectedLocalFile} from '../../types/forum'
import {formatErrorMessage, formatFileSize} from '../../utils/format'
import ForumResourcePickerShell from './forum-resource-picker-shell.vue'

// =============== 视频附件选择与预览指令面板 ===============
// 说明：统一承接工具栏与右侧检查栏的「视频 / 换视频」入口，展示 MP4 规格说明、已选或待替换视频的本地/远端预览、真实元信息与移除/更换操作。
// 交互：点击选择区或主按钮呼出系统 MP4 文件选择器，选中后立即加载预览与时长/分辨率；确认后绑定并插入正文。
// 边界：关闭弹窗或重新选择文件时主动释放未确认暂存视频的 previewToken，避免泄漏后端本地预览句柄。

const props = defineProps<{
  readonly show: boolean
  readonly currentLocal?: ForumSelectedLocalFile | null
  readonly currentRemote?: ForumResource | null
  readonly disabled?: boolean
}>()

const emit = defineEmits<{
  (event: 'update:show', value: boolean): void
  (event: 'confirm', file: ForumSelectedLocalFile): void
  (event: 'remove'): void
}>()

const message = useMessage()
const picking = ref(false)
const stagedFile = ref<ForumSelectedLocalFile | null>(null)
const previewError = ref(false)
const videoDuration = ref<number | null>(null)
const videoResolution = ref('')

let pickSequence = 0

const hasExistingVideo = computed(() => Boolean(props.currentLocal || props.currentRemote))

const activeSource = computed(() => {
  if (stagedFile.value) {
    return {
      kind: 'staged' as const,
      name: stagedFile.value.name,
      size: stagedFile.value.size,
      url: stagedFile.value.previewUrl || '',
    }
  }
  if (props.currentLocal) {
    return {
      kind: 'local' as const,
      name: props.currentLocal.name,
      size: props.currentLocal.size,
      url: props.currentLocal.previewUrl || '',
    }
  }
  if (props.currentRemote) {
    return {
      kind: 'remote' as const,
      name: props.currentRemote.name || `视频 #${props.currentRemote.id}`,
      size: props.currentRemote.size ?? 0,
      url: buildForumMediaUrl(props.currentRemote.id),
    }
  }
  return null
})

const modalTitle = computed(() => {
  if (stagedFile.value) return hasExistingVideo.value ? '替换视频' : '插入视频'
  return hasExistingVideo.value ? '视频附件' : '插入视频'
})

const formattedDuration = computed(() => {
  const sec = videoDuration.value
  if (sec === null || !Number.isFinite(sec) || sec <= 0) return ''
  const total = Math.round(sec)
  const mins = Math.floor(total / 60)
  const rem = total % 60
  return `${String(mins).padStart(2, '0')}:${String(rem).padStart(2, '0')}`
})

function resetMediaMetadata(): void {
  previewError.value = false
  videoDuration.value = null
  videoResolution.value = ''
}

function discardStagedPreview(): void {
  const token = stagedFile.value?.previewToken
  stagedFile.value = null
  if (token) {
    void releaseForumLocalPreviews([token])
  }
}

watch(() => activeSource.value?.url, () => {
  resetMediaMetadata()
})

watch(() => props.show, (open) => {
  pickSequence += 1
  if (!open) {
    discardStagedPreview()
    picking.value = false
    resetMediaMetadata()
    return
  }
  resetMediaMetadata()
})

onBeforeUnmount(() => {
  discardStagedPreview()
})

function handleLoadedMetadata(event: Event): void {
  const video = event.target as HTMLVideoElement | null
  if (!video) return
  if (Number.isFinite(video.duration) && video.duration > 0) {
    videoDuration.value = video.duration
  }
  if (video.videoWidth > 0 && video.videoHeight > 0) {
    videoResolution.value = `${video.videoWidth}×${video.videoHeight}`
  }
}

// =============== 选择本地视频、确认与移除 ===============
async function handlePickVideo(): Promise<void> {
  if (picking.value || props.disabled) return
  const seq = ++pickSequence
  picking.value = true
  try {
    const result = await selectForumVideo()
    if (!props.show || seq !== pickSequence) {
      const strayToken = result.files?.[0]?.previewToken
      if (strayToken) void releaseForumLocalPreviews([strayToken])
      return
    }
    if (result.canceled || !result.files.length) return
    const nextFile = result.files[0]
    discardStagedPreview()
    stagedFile.value = nextFile
    resetMediaMetadata()
  } catch (error) {
    if (props.show && seq === pickSequence) {
      message.error(formatErrorMessage(error))
    }
  } finally {
    if (seq === pickSequence) {
      picking.value = false
    }
  }
}

function handleConfirm(): void {
  const file = stagedFile.value
  if (!file || picking.value) return
  // 所有权移交父组件，不再在此处释放 previewToken。
  stagedFile.value = null
  emit('confirm', file)
  emit('update:show', false)
}

function handleRemove(): void {
  if (picking.value) return
  discardStagedPreview()
  emit('remove')
  emit('update:show', false)
}
</script>

<template>
  <!-- ~ 视频选择与预览指令面板 -->
  <!-- * 说明：统一视频选择容器，未选时呈现 MP4 规格与选择入口，已选或暂存时支持原生视频预览、真实元信息及更换/移除 -->
  <!-- * 交互：选择本地文件后先展示预览再一键插入正文；已附带视频时支持直接移除或选择新文件替换 -->
  <!-- * 依赖：ForumResourcePickerShell、selectForumVideo、releaseForumLocalPreviews 与 buildForumMediaUrl -->
  <!-- * 边界：仅允许 .mp4 文件并由后端校验大小；预览地址不可用或解码失败时退化为简洁文件元信息展示 -->
  <ForumResourcePickerShell
    :show="show"
    :title="modalTitle"
    size="compact"
    :close-disabled="picking"
    @update:show="emit('update:show', $event)"
  >
    <template #icon>
      <Film :size="15" :stroke-width="1.9" />
    </template>

    <template #header-extra>
      <span class="video-spec-pill type-mono">MP4</span>
    </template>

    <!-- 视频预览态（已附带或刚选中的待插入文件） -->
    <div v-if="activeSource" class="video-stage-wrap">
      <div class="video-player-frame" :class="{'has-video': Boolean(activeSource.url && !previewError)}">
        <video
          v-if="activeSource.url && !previewError"
          :key="activeSource.url"
          class="video-player"
          :src="activeSource.url"
          controls
          preload="metadata"
          @loadedmetadata="handleLoadedMetadata"
          @error="previewError = true"
        />
        <div v-else class="video-fallback">
          <Film :size="20" :stroke-width="1.7" />
          <p class="video-fallback-title">
            {{ previewError ? '当前视频预览无法播放，仍可按原 MP4 文件提交' : '视频文件已就绪' }}
          </p>
          <span class="video-fallback-name type-mono">{{ activeSource.name }}</span>
        </div>
      </div>
    </div>

    <!-- 空选择态 -->
    <div v-else class="video-empty-wrap">
      <button
        type="button"
        class="video-pick-surface"
        :disabled="picking || disabled"
        @click="handlePickVideo"
      >
        <span class="pick-icon" aria-hidden="true">
          <Film :size="22" :stroke-width="1.65" />
        </span>
        <span class="pick-title">{{ picking ? '正在打开文件选择器…' : '选择本地 MP4 视频' }}</span>
        <span class="pick-sub">选择后将在此加载预览与时长信息，确认后插入正文光标处</span>
      </button>
    </div>

    <template #inspector>
      <div class="rp-inspector">
        <div v-if="activeSource" class="rp-inspector-main">
          <span class="rp-inspector-title type-mono" :title="activeSource.name">{{ activeSource.name }}</span>
          <span class="rp-micro-tag">{{ activeSource.kind === 'staged' ? '待插入' : '当前附带' }}</span>
          <span v-if="activeSource.size > 0" class="rp-inspector-muted type-mono">
            {{ formatFileSize(activeSource.size) }}
          </span>
          <template v-if="formattedDuration">
            <span class="rp-inspector-sep" aria-hidden="true">·</span>
            <span class="rp-inspector-muted type-mono">{{ formattedDuration }}</span>
          </template>
          <template v-if="videoResolution">
            <span class="rp-inspector-sep" aria-hidden="true">·</span>
            <span class="rp-inspector-muted type-mono">{{ videoResolution }}</span>
          </template>
        </div>
        <div v-else class="rp-inspector-main">
          <span class="rp-inspector-metric">容器 <strong class="type-mono">MP4 (.mp4)</strong></span>
          <span class="rp-inspector-sep" aria-hidden="true">·</span>
          <span class="rp-inspector-muted">单篇帖子限附带 1 个视频</span>
        </div>
      </div>
    </template>

    <template #footer-left>
      <button
        v-if="hasExistingVideo && !stagedFile"
        type="button"
        class="rp-footer-action is-danger"
        :disabled="picking || disabled"
        @click="handleRemove"
      >
        <Trash2 :size="13" />
        <span>移除视频</span>
      </button>
      <button
        v-else-if="stagedFile"
        type="button"
        class="rp-footer-action"
        :disabled="picking || disabled"
        @click="handlePickVideo"
      >
        <RefreshCw :size="13" :class="{'rp-spin': picking}" />
        <span>重新选择</span>
      </button>
    </template>

    <template #footer-right>
      <n-button size="small" secondary :disabled="picking" @click="emit('update:show', false)">
        {{ activeSource && !stagedFile ? '关闭' : '取消' }}
      </n-button>
      <n-button
        v-if="stagedFile"
        size="small"
        type="primary"
        :disabled="picking || disabled"
        @click="handleConfirm"
      >
        {{ hasExistingVideo ? '替换原视频' : '插入到正文' }}
      </n-button>
      <n-button
        v-else
        size="small"
        type="primary"
        :loading="picking"
        :disabled="disabled"
        @click="handlePickVideo"
      >
        <template #icon><FolderOpen :size="14" /></template>
        {{ hasExistingVideo ? '更换视频' : '选择本地视频' }}
      </n-button>
    </template>
  </ForumResourcePickerShell>
</template>

<style scoped lang="scss">
@use '../../styles/forum-resource-picker';

.video-spec-pill {
  font-size: 11px;
  color: var(--ds-text-muted);
  font-variant-numeric: tabular-nums;
}

.video-stage-wrap {
  padding: 14px 16px;
  background: var(--ds-bg-panel-elevated);
}

.video-player-frame {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  min-height: 196px;
  max-height: 276px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  background: var(--ds-bg-panel);
  overflow: hidden;

  &.has-video {
    background: #080b12;
  }
}

.video-player {
  display: block;
  width: 100%;
  max-height: 276px;
  object-fit: contain;
  background: #080b12;
}

.video-fallback {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 28px 18px;
  color: var(--ds-text-secondary);
  text-align: center;
}

.video-fallback-title {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--ds-text-primary);
}

.video-fallback-name {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11.5px;
  color: var(--ds-text-muted);
}

.video-empty-wrap {
  padding: 16px;
  background: var(--ds-bg-panel-elevated);
}

.video-pick-surface {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 7px;
  width: 100%;
  min-height: 176px;
  padding: 20px 18px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  background: var(--ds-bg-panel);
  color: var(--ds-text-primary);
  font: inherit;
  cursor: pointer;
  transition: border-color 140ms ease, background-color 140ms ease, color 140ms ease;

  &:hover:not(:disabled) {
    border-color: var(--ds-border-strong);
    background: var(--ds-hover-bg);

    .pick-icon {
      color: var(--ds-brand);
    }
  }

  &:focus-visible {
    outline: 1.5px solid var(--ds-brand);
    outline-offset: -1.5px;
  }

  &:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
}

.pick-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--ds-text-secondary);
  transition: color 140ms ease;
}

.pick-title {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--ds-text-primary);
}

.pick-sub {
  font-size: 12px;
  color: var(--ds-text-muted);
  text-align: center;
}
</style>
