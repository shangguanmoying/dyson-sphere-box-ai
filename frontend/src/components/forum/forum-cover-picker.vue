<script setup lang="ts">
import {nextTick, onBeforeUnmount, onDeactivated, ref, shallowRef, watch} from 'vue'
import {useMessage} from 'naive-ui'
import {formatForumByteLimit, forumLimits} from '../../composables/forum/useForumLimits'
import {cropImageTypes, releaseForumLocalPreviews, selectForumCropImage} from '../../services/forum'
import {formatErrorMessage} from '../../utils/format'

// =============== 帖子封面选择与 16:9 裁剪器 ===============
// 说明：工具栏、标题区与发布设置共用选图和裁剪弹窗，确认后将 960×540 JPEG 交给草稿。
// 边界：取消、失活或销毁时丢弃未确认的裁剪结果。

const props = defineProps<{
  disabled: boolean
}>()

const emit = defineEmits<{
  (event: 'confirm', jpeg: string): void
  (event: 'editing', value: boolean): void
}>()

const message = useMessage()
const canvas = ref<HTMLCanvasElement>()
const source = shallowRef<HTMLImageElement>()
const editing = ref(false)
let picking = false
const zoom = ref(1)
const x = ref(0.5)
const y = ref(0.5)
let revision = 0
let drag: {id: number; left: number; top: number; x: number; y: number} | undefined
const width = 960
const height = 540

// 裁剪状态仅属于当前取景操作；取消、离开或清空草稿时丢弃未确认的结果。
function cancel(): void {
  revision++
  editing.value = false
  source.value = undefined
  drag = undefined
  emit('editing', false)
}
onBeforeUnmount(cancel)
onDeactivated(cancel)

// 通过桌面原生对话框选图，避免 WebView2 内置文件选择器触发异常焦点切换。
async function openFilePicker(): Promise<void> {
  if (props.disabled || picking || editing.value) return
  const current = revision
  picking = true
  let previewToken: string | undefined
  try {
    const file = await selectForumCropImage('postCover')
    previewToken = file?.previewToken
    if (file?.previewUrl && current === revision) await openCropSource(file.previewUrl)
  } catch (error) {
    if (current === revision) message.error(formatErrorMessage(error))
  } finally {
    picking = false
    if (previewToken) void releaseForumLocalPreviews([previewToken])
  }
}

// 将设封面入口收到的拖放文件交给裁剪器解码。
async function openCrop(file: File): Promise<void> {
  if (props.disabled || picking || editing.value) return
  if (!cropImageTypes.includes(file.type)) {
    message.warning('请选择 JPG、PNG、WebP、GIF 或 BMP 图片')
    return
  }
  const url = URL.createObjectURL(file)
  try {
    await openCropSource(url)
  } finally {
    URL.revokeObjectURL(url)
  }
}

// 统一解码原生选图的本地预览和拖入图片的对象地址。
async function openCropSource(url: string): Promise<void> {
  if (props.disabled || editing.value) return
  const current = ++revision
  editing.value = true
  emit('editing', true)
  try {
    const image = new Image()
    image.src = url
    await image.decode()
    if (current !== revision) return
    source.value = image
    zoom.value = 1
    x.value = y.value = 0.5
    await nextTick()
    if (current === revision) draw()
  } catch {
    if (current === revision) {
      cancel()
      message.error('无法读取图片，请选择其他文件')
    }
  }
}

function frame(image: HTMLImageElement): {w: number; h: number} {
  const scale = Math.max(width / image.naturalWidth, height / image.naturalHeight) * zoom.value
  return {w: image.naturalWidth * scale, h: image.naturalHeight * scale}
}

function draw(): void {
  const ctx = canvas.value?.getContext('2d')
  if (!ctx || !source.value) return
  const {w, h} = frame(source.value)
  ctx.fillStyle = '#fff'
  ctx.fillRect(0, 0, width, height)
  ctx.drawImage(source.value, (width - w) * x.value, (height - h) * y.value, w, h)
}
watch([zoom, x, y], draw, {flush: 'sync'})

function startDrag(event: PointerEvent): void {
  if (!source.value || !canvas.value || event.button !== 0) return
  canvas.value.setPointerCapture(event.pointerId)
  drag = {id: event.pointerId, left: event.clientX, top: event.clientY, x: x.value, y: y.value}
}

function moveDrag(event: PointerEvent): void {
  if (!drag || drag.id !== event.pointerId || !source.value || !canvas.value) return
  const {w, h} = frame(source.value)
  const ratio = width / canvas.value.getBoundingClientRect().width
  if (w > width) x.value = Math.max(0, Math.min(1, drag.x - (event.clientX - drag.left) * ratio / (w - width)))
  if (h > height) y.value = Math.max(0, Math.min(1, drag.y - (event.clientY - drag.top) * ratio / (h - height)))
}

function confirm(): void {
  if (!canvas.value || !source.value || props.disabled) return
  const maxCoverBytes = forumLimits.value.files.maxCoverBytes
  for (const quality of [0.92, 0.82, 0.7, 0.55]) {
    const url = canvas.value.toDataURL('image/jpeg', quality)
    if (!url.startsWith('data:image/jpeg;base64,')) break
    const jpeg = url.slice('data:image/jpeg;base64,'.length)
    if (atob(jpeg).length > maxCoverBytes) continue
    emit('confirm', jpeg)
    cancel()
    return
  }
  message.error(`无法生成 ${formatForumByteLimit(maxCoverBytes)} 以内的 JPEG 封面`)
}

function handleCropModalShow(show: boolean): void {
  if (!show) cancel()
}

defineExpose({
  openFilePicker,
  openCropFile: openCrop,
})
</script>

<template>
  <!-- ~ 16:9 封面裁剪弹窗 -->
  <!-- * 交互：通过拖动画面和滑块调整取景，确认后更新草稿封面 -->
  <n-modal
    :show="editing"
    preset="card"
    title="调整封面取景"
    style="width: min(92vw, 620px);"
    :mask-closable="false"
    @update:show="handleCropModalShow"
  >
    <div class="crop-modal-body">
      <p class="crop-hint">拖动画面或使用滑块微调取景范围，确认后导出 960 × 540 横版封面。</p>
      <div class="crop-stage">
        <canvas
          v-show="source"
          ref="canvas"
          :width="width"
          :height="height"
          aria-label="封面取景预览"
          @pointerdown="startDrag"
          @pointermove="moveDrag"
          @lostpointercapture="drag = undefined"
        />
        <span v-if="!source" class="crop-loading">正在读取图片…</span>
      </div>
      <div v-if="source" class="crop-sliders">
        <label>
          <span>缩放</span>
          <input v-model.number="zoom" type="range" min="1" max="4" step=".01" />
          <em class="type-mono">{{ zoom.toFixed(2) }}×</em>
        </label>
        <label>
          <span>水平</span>
          <input v-model.number="x" type="range" min="0" max="1" step=".005" />
        </label>
        <label>
          <span>垂直</span>
          <input v-model.number="y" type="range" min="0" max="1" step=".005" />
        </label>
      </div>
    </div>

    <template #footer>
      <div class="crop-actions">
        <n-button size="small" secondary @click="cancel">取消</n-button>
        <n-button size="small" type="primary" :disabled="disabled || !source" @click="confirm">确认使用封面</n-button>
      </div>
    </template>
  </n-modal>
</template>

<style scoped lang="scss">
.crop-modal-body {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.crop-hint {
  margin: 0;
  font-size: 12.5px;
  color: var(--ds-text-muted);
}

.crop-stage {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 240px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
  overflow: hidden;

  canvas {
    display: block;
    width: 100%;
    height: auto;
    aspect-ratio: 16 / 9;
    cursor: grab;
    touch-action: none;

    &:active {
      cursor: grabbing;
    }
  }
}

.crop-loading {
  font-size: 13px;
  color: var(--ds-text-muted);
}

.crop-sliders {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;

  label {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 12px;
    color: var(--ds-text-secondary);

    input {
      flex: 1;
      min-width: 0;
    }

    em {
      font-style: normal;
      font-size: 11px;
      color: var(--ds-text-muted);
    }
  }
}

.crop-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
}
</style>
