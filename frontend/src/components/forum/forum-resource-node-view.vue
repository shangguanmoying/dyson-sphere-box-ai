<script setup lang="ts">
import {AlertTriangle, Crop, FileArchive, FileCode2, Film, Image as ImageIcon, Package, Trash2} from '@lucide/vue'
import {NodeViewWrapper, type NodeViewProps} from '@tiptap/vue-3'
import {computed, ref, watch} from 'vue'
import {buildForumMediaUrl} from '../../services/forum'
import type {ForumDraftBindings, ForumResource} from '../../types/forum'
import {isImageResourceSlot, isNumericResourceSlot} from '../../utils/forum-markdown'
import {formatFileSize} from '../../utils/format'
import ForumMediaImage from './forum-media-image.vue'

// =============== 编辑器内嵌资源块视图 ===============
// 说明：在所见即所得正文中原位预览新选本地文件、编辑态已有远端媒体/附件与已下架占位提示，
//       其中蓝图、模组与存档卡与阅读态 ForumResourceCard 严格对齐同一套工坊附件条视觉语言。
// 交互：提供克制单操作「移除」按钮；远端资源移除仅删除正文节点，支持编辑器撤销恢复。
// 边界：不暴露内部槽位标签语法；未绑定或已下架节点展示清晰中文警示。

interface NodeMetaPart {
  readonly text: string
  readonly mono?: boolean
}

interface NodeResourceSpec {
  readonly kind: 'blueprint' | 'mod' | 'save'
  readonly kindLabel: string
  readonly title: string
  readonly metaParts: readonly NodeMetaPart[]
  readonly removeTitle: string
  readonly isLocal: boolean
}

const props = defineProps<NodeViewProps>()

const slot = computed(() => String(props.node.attrs.slot || ''))
const bindings = computed<ForumDraftBindings>(() => {
  const getter = props.extension.options?.getBindings as (() => ForumDraftBindings) | undefined
  return getter ? getter() : {images: {}, video: null, blueprint: null, mod: null, save: null}
})

const imageFile = computed(() => (isImageResourceSlot(slot.value) ? bindings.value.images[slot.value] ?? null : null))
const videoFile = computed(() => (slot.value === 'video' ? bindings.value.video : null))
const blueprintDraft = computed(() => (slot.value === 'blueprint' ? bindings.value.blueprint : null))
const modDraft = computed(() => (slot.value === 'mod' ? bindings.value.mod : null))
const saveFile = computed(() => (slot.value === 'save' ? bindings.value.save : null))

const remoteResource = computed<ForumResource | null>(() => (
  isNumericResourceSlot(slot.value) ? bindings.value.remote?.[slot.value] ?? null : null
))
const takenDownInfo = computed(() => (
  isNumericResourceSlot(slot.value) ? bindings.value.takenDown?.[slot.value] ?? null : null
))

const isBound = computed(() => Boolean(
  imageFile.value || videoFile.value || blueprintDraft.value || modDraft.value || saveFile.value || remoteResource.value,
))

// 图片预览裂图兜底状态：仅当实际预览地址变更时重置，避免无效 URL 反复重绘。
const remoteImageUrl = computed(() => (
  remoteResource.value && remoteResource.value.type === 'image'
    ? buildForumMediaUrl(remoteResource.value.id)
    : ''
))
const activeImageUrl = computed(() => imageFile.value?.previewUrl || remoteImageUrl.value)
const imageFailed = ref(false)
const imageLoading = ref(Boolean(activeImageUrl.value))
watch(activeImageUrl, () => {
  imageFailed.value = false
  imageLoading.value = Boolean(activeImageUrl.value)
})

// 将本地草稿与远端蓝图/模组/存档统一映射为与阅读态一致的规格描述（[类型] · [格式/坐标] · [体量/版本]）。
const gameResourceSpec = computed<NodeResourceSpec | null>(() => {
  if (blueprintDraft.value) {
    const bp = blueprintDraft.value
    const metaParts: NodeMetaPart[] = bp.mode === 'file'
      ? [
          {text: 'TXT 文件'},
          ...((bp.file?.size ?? 0) > 0 ? [{text: formatFileSize(bp.file?.size ?? 0), mono: true}] : []),
        ]
      : [
          {text: '内联编码'},
          {text: `${bp.blueprintCode?.length ?? 0} 字符`, mono: true},
        ]
    return {
      kind: 'blueprint',
      kindLabel: '蓝图',
      title: bp.name || '未命名蓝图',
      metaParts,
      removeTitle: '移除蓝图',
      isLocal: true,
    }
  }

  if (modDraft.value) {
    const mod = modDraft.value
    const coord = [mod.namespace, mod.packageName].filter(Boolean).join('/')
    const metaParts: NodeMetaPart[] = mod.mode === 'file'
      ? [
          {text: 'ZIP 压缩包'},
          ...((mod.file?.size ?? 0) > 0 ? [{text: formatFileSize(mod.file?.size ?? 0), mono: true}] : []),
        ]
      : [
          coord ? {text: coord, mono: true} : {text: 'Thunderstore'},
          mod.version ? {text: `v${mod.version}`, mono: true} : {text: '最新版'},
        ]
    return {
      kind: 'mod',
      kindLabel: '模组',
      title: mod.label || coord || '模组资源',
      metaParts,
      removeTitle: '移除模组',
      isLocal: true,
    }
  }

  if (saveFile.value) {
    return {
      kind: 'save',
      kindLabel: '存档',
      title: saveFile.value.name,
      metaParts: [
        {text: 'DSV 主存档'},
        ...(saveFile.value.size > 0 ? [{text: formatFileSize(saveFile.value.size), mono: true}] : []),
      ],
      removeTitle: '移除存档',
      isLocal: true,
    }
  }

  const res = remoteResource.value
  if (res && (res.type === 'blueprint' || res.type === 'mod' || res.type === 'save')) {
    const size = res.size ?? 0
    if (res.type === 'blueprint') {
      const metaParts: NodeMetaPart[] = res.source === 'inline'
        ? [{text: '内联编码'}]
        : [
            {text: 'TXT 文件'},
            ...(size > 0 ? [{text: formatFileSize(size), mono: true}] : []),
          ]
      return {
        kind: 'blueprint',
        kindLabel: '蓝图',
        title: res.name || '已附带蓝图',
        metaParts,
        removeTitle: '从正文移除此蓝图',
        isLocal: false,
      }
    }
    if (res.type === 'mod') {
      const coord = [res.namespace, res.packageName].filter(Boolean).join('/')
      const metaParts: NodeMetaPart[] = res.source === 'thunderstore'
        ? [
            coord ? {text: coord, mono: true} : {text: 'Thunderstore'},
            res.version ? {text: `v${res.version}`, mono: true} : {text: '最新版'},
          ]
        : [
            {text: 'ZIP 压缩包'},
            ...(size > 0 ? [{text: formatFileSize(size), mono: true}] : []),
          ]
      return {
        kind: 'mod',
        kindLabel: '模组',
        title: res.name || coord || '已附带模组',
        metaParts,
        removeTitle: '从正文移除此模组',
        isLocal: false,
      }
    }
    return {
      kind: 'save',
      kindLabel: '存档',
      title: res.name || '已附带存档',
      metaParts: [
        {text: 'DSV 主存档'},
        ...(size > 0 ? [{text: formatFileSize(size), mono: true}] : []),
      ],
      removeTitle: '从正文移除此存档',
      isLocal: false,
    }
  }

  return null
})

const isImageStageMode = computed(() => Boolean(
  (imageFile.value && imageFile.value.previewUrl && !imageFailed.value)
  || (remoteResource.value && remoteResource.value.type === 'image' && remoteImageUrl.value && !imageFailed.value),
))

const canCropLocalImage = computed(() => Boolean(
  imageFile.value
  && typeof props.extension.options?.onCropSlot === 'function',
))

function requestCropLocalImage(): void {
  const onCrop = props.extension.options?.onCropSlot as ((slot: string) => void) | undefined
  if (onCrop && slot.value) {
    onCrop(slot.value)
  }
}

function removeLocalAndNode(): void {
  const currentSlot = slot.value
  props.deleteNode()
  const onRemove = props.extension.options?.onRemoveSlot as ((slot: string) => void) | undefined
  if (onRemove && currentSlot) {
    onRemove(currentSlot)
  }
}

function removeNodeOnly(): void {
  props.deleteNode()
}
</script>

<template>
  <!-- ~ 编辑器内嵌资源块 -->
  <!-- * 说明：图片节点与阅读态对齐为无多余留白的紧凑画框（仅辅助细边与悬浮操作胶囊），视频与工坊附件条保持统一结构 -->
  <!-- * 交互：支持拖拽排序、本地图片一键裁剪与克制「移除」操作；已下架或未关联资源提供明确警示与移除引导 -->
  <!-- * 边界：远端媒体统一经鉴权代理地址加载；图片裂图时原位退化为带文件名的卡片提示，不丢失移除入口 -->
  <NodeViewWrapper
    class="forum-node-wrapper"
    :class="{
      'is-image-stage': isImageStageMode,
      'is-image-loading': isImageStageMode && imageLoading,
      'is-selected': selected,
      'is-unbound': !isBound || Boolean(takenDownInfo),
    }"
    :data-slot="slot"
    contenteditable="false"
  >
    <!-- 新选本地图片 -->
    <template v-if="imageFile">
      <div v-if="imageFile.previewUrl && !imageFailed" class="node-image-stage" :class="{'is-loading': imageLoading}">
        <ForumMediaImage
          :src="imageFile.previewUrl"
          :alt="imageFile.name"
          mode="intrinsic"
          :draggable="false"
          @state-change="imageLoading = $event === 'loading'"
          @error="imageFailed = true"
        />
        <div class="node-image-overlay">
          <span class="node-image-chip type-mono" :title="`${imageFile.name} · ${formatFileSize(imageFile.size)}`">
            {{ imageFile.name }} · {{ formatFileSize(imageFile.size) }}
          </span>
          <div class="node-image-actions">
            <button
              v-if="canCropLocalImage"
              type="button"
              class="node-float-btn"
              title="裁剪图片"
              @click.stop="requestCropLocalImage"
            >
              <Crop :size="12.5" :stroke-width="1.9" />
              <span>裁剪</span>
            </button>
            <button
              type="button"
              class="node-float-btn is-danger"
              title="移除图片"
              @click.stop="removeLocalAndNode"
            >
              <Trash2 :size="12.5" :stroke-width="1.9" />
              <span>移除</span>
            </button>
          </div>
        </div>
      </div>
      <div v-else class="node-media-card">
        <div class="node-head">
          <ImageIcon :size="14" :stroke-width="1.75" class="node-head-icon" />
          <span class="node-meta" :title="imageFile.name">{{ imageFile.name }} · {{ formatFileSize(imageFile.size) }}</span>
          <button type="button" class="node-remove-btn" title="移除图片" @click="removeLocalAndNode">
            <Trash2 :size="13" />
            <span>移除</span>
          </button>
        </div>
        <div class="node-preview-fallback">
          {{ imageFailed ? `图片预览加载失败（${imageFile.name}）` : `图片已选择（${imageFile.name}）` }}
        </div>
      </div>
    </template>

    <!-- 已有远端图片 -->
    <template v-else-if="remoteResource && remoteResource.type === 'image'">
      <div v-if="remoteImageUrl && !imageFailed" class="node-image-stage" :class="{'is-loading': imageLoading}">
        <ForumMediaImage
          :src="remoteImageUrl"
          :alt="remoteResource.name || '图片'"
          mode="intrinsic"
          :draggable="false"
          @state-change="imageLoading = $event === 'loading'"
          @error="imageFailed = true"
        />
        <div class="node-image-overlay">
          <span class="node-image-chip type-mono" :title="remoteResource.name || '已上传图片'">
            {{ remoteResource.name || '已上传图片' }}<template v-if="(remoteResource.size ?? 0) > 0"> · {{ formatFileSize(remoteResource.size ?? 0) }}</template>
          </span>
          <div class="node-image-actions">
            <button
              type="button"
              class="node-float-btn is-danger"
              title="从正文移除此图片"
              @click.stop="removeNodeOnly"
            >
              <Trash2 :size="12.5" :stroke-width="1.9" />
              <span>移除</span>
            </button>
          </div>
        </div>
      </div>
      <div v-else class="node-media-card">
        <div class="node-head">
          <ImageIcon :size="14" :stroke-width="1.75" class="node-head-icon" />
          <span class="node-meta" :title="remoteResource.name || '已上传图片'">
            {{ remoteResource.name || '已上传图片' }}<template v-if="(remoteResource.size ?? 0) > 0"> · {{ formatFileSize(remoteResource.size ?? 0) }}</template>
          </span>
          <button type="button" class="node-remove-btn" title="从正文移除此图片" @click="removeNodeOnly">
            <Trash2 :size="13" />
            <span>移除</span>
          </button>
        </div>
        <div class="node-preview-fallback">
          图片加载失败（{{ remoteResource.name || `资源 #${remoteResource.id}` }}）
        </div>
      </div>
    </template>

    <!-- 新选本地视频 -->
    <template v-else-if="videoFile">
      <div class="node-media-card">
        <div class="node-head">
          <Film :size="14" :stroke-width="1.75" class="node-head-icon" />
          <span class="node-meta" :title="videoFile.name">{{ videoFile.name }} · {{ formatFileSize(videoFile.size) }}</span>
          <button type="button" class="node-remove-btn" title="移除视频" @click="removeLocalAndNode">
            <Trash2 :size="13" />
            <span>移除</span>
          </button>
        </div>
        <div class="node-video-frame">
          <video v-if="videoFile.previewUrl" :src="videoFile.previewUrl" controls preload="metadata" />
          <div v-else class="node-preview-fallback">视频已选择（{{ videoFile.name }}）</div>
        </div>
      </div>
    </template>

    <!-- 已有远端视频 -->
    <template v-else-if="remoteResource && remoteResource.type === 'video'">
      <div class="node-media-card">
        <div class="node-head">
          <Film :size="14" :stroke-width="1.75" class="node-head-icon" />
          <span class="node-meta" :title="remoteResource.name || '已上传视频'">
            {{ remoteResource.name || '已上传视频' }}<template v-if="(remoteResource.size ?? 0) > 0"> · {{ formatFileSize(remoteResource.size ?? 0) }}</template>
          </span>
          <button type="button" class="node-remove-btn" title="从正文移除此视频" @click="removeNodeOnly">
            <Trash2 :size="13" />
            <span>移除</span>
          </button>
        </div>
        <div class="node-video-frame">
          <video :src="buildForumMediaUrl(remoteResource.id)" controls preload="metadata" />
        </div>
      </div>
    </template>

    <!-- 统一游戏资源条（本地或远端：蓝图 / 模组 / 存档） -->
    <template v-else-if="gameResourceSpec">
      <div class="node-resource-strip">
        <span class="node-resource-glyph" aria-hidden="true">
          <FileCode2 v-if="gameResourceSpec.kind === 'blueprint'" :size="18" :stroke-width="1.65" />
          <Package v-else-if="gameResourceSpec.kind === 'mod'" :size="18" :stroke-width="1.65" />
          <FileArchive v-else :size="18" :stroke-width="1.65" />
        </span>

        <div class="node-resource-body">
          <div class="node-resource-title" :title="gameResourceSpec.title">{{ gameResourceSpec.title }}</div>
          <div class="node-resource-meta">
            <span class="meta-kind">{{ gameResourceSpec.kindLabel }}</span>
            <template v-for="(part, idx) in gameResourceSpec.metaParts" :key="idx">
              <span class="meta-dot" aria-hidden="true">·</span>
              <span class="meta-part" :class="{'type-mono': part.mono}">{{ part.text }}</span>
            </template>
          </div>
        </div>

        <span class="node-action-sep" aria-hidden="true" />

        <button
          type="button"
          class="node-remove-btn"
          :title="gameResourceSpec.removeTitle"
          @click="gameResourceSpec.isLocal ? removeLocalAndNode() : removeNodeOnly()"
        >
          <Trash2 :size="13" :stroke-width="1.85" />
          <span>移除</span>
        </button>
      </div>
    </template>

    <!-- 已下架远端资源占位 -->
    <template v-else-if="takenDownInfo">
      <div class="node-resource-strip is-warning">
        <span class="node-resource-glyph is-warning" aria-hidden="true">
          <AlertTriangle :size="17" :stroke-width="1.75" />
        </span>
        <div class="node-resource-body">
          <div class="node-resource-title">此资源已被下架</div>
          <div class="node-resource-meta">该附件当前不可用，请移除后再保存或重新提交。</div>
        </div>
        <button type="button" class="node-remove-btn is-warning-action" @click="removeNodeOnly">
          <Trash2 :size="13" :stroke-width="1.85" />
          <span>移除</span>
        </button>
      </div>
    </template>

    <!-- 未关联占位 -->
    <template v-else>
      <div class="node-resource-strip is-warning">
        <span class="node-resource-glyph is-warning" aria-hidden="true">
          <AlertTriangle :size="17" :stroke-width="1.75" />
        </span>
        <div class="node-resource-body">
          <div class="node-resource-title">附件尚未关联内容</div>
          <div class="node-resource-meta">请通过上方工具栏重新选择附件，或直接移除该占位。</div>
        </div>
        <button type="button" class="node-remove-btn is-warning-action" @click="removeNodeOnly">
          <Trash2 :size="13" :stroke-width="1.85" />
          <span>移除</span>
        </button>
      </div>
    </template>
  </NodeViewWrapper>
</template>

<style scoped lang="scss">
.forum-node-wrapper {
  margin: 14px 0;
  border-radius: 4px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel);
  overflow: hidden;
  transition: border-color 150ms ease, background-color 150ms ease;
  user-select: none;
  scroll-margin-top: 24px;

  &.is-image-stage {
    width: fit-content;
    max-width: 100%;
    border: none;
    background: transparent;
    overflow: visible;

    &.is-image-loading {
      width: min(360px, 100%);
    }

    &.is-selected .node-image-stage {
      box-shadow: 0 0 0 2px var(--ds-brand), 0 4px 14px rgb(0 0 0 / 0.1);

      .node-image-overlay {
        opacity: 1;
        transform: translateY(0);
        pointer-events: auto;
      }
    }

    &.is-outline-flash .node-image-stage {
      box-shadow: 0 0 0 2px var(--ds-brand), 0 0 0 5px var(--ds-active-bg);
    }
  }

  &:not(.is-image-stage).is-selected {
    border-color: var(--ds-brand);
    box-shadow: 0 0 0 1px var(--ds-brand);
  }

  &.is-unbound {
    border-color: var(--ds-warning-border);
    background: var(--ds-warning-bg);
  }

  &:not(.is-image-stage).is-outline-flash {
    border-color: var(--ds-brand);
    background: var(--ds-active-bg);
  }
}

// =============== 编辑器紧凑图片画框（与阅读态保持一致） ===============
.node-image-stage {
  --forum-image-max-height: 400px;
  position: relative;
  display: inline-block;
  max-width: 100%;
  line-height: 0;
  border-radius: 4px;
  overflow: hidden;
  background: var(--ds-bg-panel);
  box-shadow: 0 1px 2px rgb(0 0 0 / 0.045), 0 4px 12px rgb(0 0 0 / 0.04);
  transition: box-shadow 160ms ease;

  &.is-loading {
    display: block;
    width: 100%;
  }

  &::before {
    content: '';
    position: absolute;
    inset: 0;
    z-index: 2;
    border-radius: inherit;
    box-shadow: inset 0 0 0 1px rgb(0 0 0 / 0.095);
    pointer-events: none;
    transition: box-shadow 160ms ease;
  }

  &:hover,
  &:focus-within {
    &::before {
      box-shadow: inset 0 0 0 1px rgb(0 0 0 / 0.16);
    }

    .node-image-overlay {
      opacity: 1;
      transform: translateY(0);
      pointer-events: auto;
    }
  }
}

:root[data-theme='dark'] .node-image-stage {
  box-shadow: 0 2px 10px rgb(0 0 0 / 0.34);

  &::before {
    box-shadow: inset 0 0 0 1px rgb(176 206 255 / 0.15);
  }

  &:hover::before,
  &:focus-within::before {
    box-shadow: inset 0 0 0 1px rgb(76 194 255 / 0.3);
  }
}

.node-image-overlay {
  position: absolute;
  left: 8px;
  right: 8px;
  bottom: 8px;
  z-index: 3;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
  line-height: 1;
  opacity: 0;
  transform: translateY(3px);
  pointer-events: none;
  transition: opacity 150ms ease, transform 180ms cubic-bezier(0.22, 1, 0.36, 1);
}

.node-image-chip {
  margin-right: auto;
  max-width: min(260px, 55%);
  padding: 5px 8px;
  border-radius: 4px;
  border: 1px solid rgb(255 255 255 / 0.14);
  background: rgb(8 12 22 / 0.7);
  color: rgb(244 246 251 / 0.88);
  font-size: 11px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  backdrop-filter: blur(8px);
}

.node-image-actions {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 2px;
  border-radius: 4px;
  border: 1px solid rgb(255 255 255 / 0.18);
  background: rgb(8 12 22 / 0.74);
  backdrop-filter: blur(8px);
  box-shadow: 0 4px 12px rgb(0 0 0 / 0.24);
  flex-shrink: 0;
}

.node-float-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 24px;
  padding: 0 8px;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: #f4f6fb;
  font: inherit;
  font-size: 11.5px;
  font-weight: 500;
  line-height: 1;
  white-space: nowrap;
  cursor: pointer;
  transition: background-color 130ms ease, color 130ms ease;

  &:hover {
    background: rgb(255 255 255 / 0.16);
  }

  &.is-danger:hover {
    background: rgb(224 64 78 / 0.36);
    color: #ffd0d5;
  }
}

@media (prefers-reduced-motion: reduce) {
  .node-image-overlay {
    transition: opacity 150ms ease;
    transform: none;
  }
}

.node-media-card {
  display: flex;
  flex-direction: column;
}

.node-head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 12px;
  border-bottom: 1px solid var(--ds-border-subtle);
  font-size: 12px;
}

.node-head-icon {
  color: var(--ds-text-muted);
  flex-shrink: 0;
}

.node-meta {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--ds-text-secondary);
}

.node-action-sep {
  width: 1px;
  height: 14px;
  background: var(--ds-border-subtle);
  flex-shrink: 0;
}

.node-remove-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 28px;
  padding: 0 9px;
  border-radius: 4px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  flex-shrink: 0;
  transition: background-color 140ms ease, border-color 140ms ease, color 140ms ease;

  &:hover {
    border-color: var(--ds-error-border);
    background: var(--ds-error-bg);
    color: var(--ds-error);
  }

  &.is-warning-action {
    border-color: var(--ds-warning-border);
    color: var(--ds-warning);

    &:hover {
      border-color: var(--ds-error-border);
      background: var(--ds-error-bg);
      color: var(--ds-error);
    }
  }
}

.node-video-frame {
  padding: 12px;
  background: var(--ds-bg-panel);

  video {
    width: 100%;
    max-height: 320px;
    border-radius: 4px;
    background: #000;
  }
}

.node-preview-fallback {
  padding: 16px;
  font-size: 12.5px;
  color: var(--ds-text-muted);
}

// =============== 与阅读态对齐的工坊附件条 ===============
.node-resource-strip {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 11px 14px;
}

.node-resource-glyph {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  color: var(--ds-text-secondary);
  flex-shrink: 0;

  &.is-warning {
    color: var(--ds-warning);
  }
}

.node-resource-body {
  flex: 1;
  min-width: 0;
}

.node-resource-title {
  font-size: 13.5px;
  font-weight: 600;
  line-height: 1.4;
  color: var(--ds-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.node-resource-meta {
  display: flex;
  align-items: center;
  flex-wrap: nowrap;
  gap: 6px;
  margin-top: 2px;
  font-size: 11.5px;
  line-height: 1.4;
  color: var(--ds-text-muted);
  overflow: hidden;
}

.meta-kind {
  color: var(--ds-text-secondary);
  font-weight: 500;
  flex-shrink: 0;
}

.meta-dot {
  opacity: 0.45;
  flex-shrink: 0;
}

.meta-part {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
