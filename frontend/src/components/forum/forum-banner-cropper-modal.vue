<script setup lang="ts">
import {ImagePlus, RotateCcw} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {nextTick, onBeforeUnmount, ref, shallowRef, watch} from 'vue'
import {formatForumByteLimit, forumLimits} from '../../composables/forum/useForumLimits'
import {cropImageTypes} from '../../services/forum'

// =============== 个人主页封面裁剪弹窗 ===============
// 说明：接收用户选择或拖入的图片文件，在 5:1 宽幅画布（1280×256）上支持拖拽取景、滚轮/滑块缩放，
//       并叠加左下角头像遮挡参考线，确认后按服务端体积上限导出 JPEG Base64 交给上层上传。
// 边界：上传期间锁定弹窗关闭与重选；取消或卸载时自动清理对象 URL 与内存图像引用。

const OUTPUT_WIDTH = 1280
const OUTPUT_HEIGHT = 256

const props = defineProps<{
  readonly show: boolean
  readonly file: File | null
  readonly picking: boolean
  readonly uploading: boolean
}>()

const emit = defineEmits<{
  (event: 'update:show', value: boolean): void
  (event: 'confirm', payload: {fileName: string; contentBase64: string}): void
  (event: 'reselect'): void
}>()

const message = useMessage()
const canvasRef = ref<HTMLCanvasElement>()
const sourceImage = shallowRef<HTMLImageElement>()
const loadingImage = ref(false)
const loadError = ref('')
const zoom = ref(1)
const offsetX = ref(0.5)
const offsetY = ref(0.5)

let decodeSeq = 0
let dragState: {id: number; startX: number; startY: number; x: number; y: number} | undefined

// =============== 图片解码与画布渲染 ===============
function resetCropState(): void {
  zoom.value = 1
  offsetX.value = 0.5
  offsetY.value = 0.5
  dragState = undefined
}

function clearSource(): void {
  decodeSeq++
  sourceImage.value = undefined
  loadingImage.value = false
  loadError.value = ''
  dragState = undefined
}

async function decodeFile(file: File): Promise<void> {
  const currentSeq = ++decodeSeq
  if (!cropImageTypes.includes(file.type)) {
    loadError.value = '请选择 JPEG、PNG、WebP、GIF 或 BMP 格式的图片'
    loadingImage.value = false
    sourceImage.value = undefined
    return
  }
  loadingImage.value = true
  loadError.value = ''
  sourceImage.value = undefined
  resetCropState()

  const objectUrl = URL.createObjectURL(file)
  try {
    const img = new Image()
    img.src = objectUrl
    await img.decode()
    if (currentSeq !== decodeSeq) return
    sourceImage.value = img
    await nextTick()
    if (currentSeq === decodeSeq) drawCanvas()
  } catch {
    if (currentSeq === decodeSeq) {
      loadError.value = '无法读取该图片，请重新选择其他图片文件'
    }
  } finally {
    URL.revokeObjectURL(objectUrl)
    if (currentSeq === decodeSeq) {
      loadingImage.value = false
    }
  }
}

watch(
  () => [props.show, props.file] as const,
  ([visible, file]) => {
    if (!visible) {
      clearSource()
      return
    }
    if (file) {
      void decodeFile(file)
    }
  },
  {immediate: true},
)

onBeforeUnmount(clearSource)

function computeFrame(image: HTMLImageElement): {w: number; h: number} {
  const scale = Math.max(OUTPUT_WIDTH / image.naturalWidth, OUTPUT_HEIGHT / image.naturalHeight) * zoom.value
  return {w: image.naturalWidth * scale, h: image.naturalHeight * scale}
}

function drawCanvas(): void {
  const ctx = canvasRef.value?.getContext('2d')
  const img = sourceImage.value
  if (!ctx || !img) return
  const {w, h} = computeFrame(img)
  ctx.fillStyle = '#0f1624'
  ctx.fillRect(0, 0, OUTPUT_WIDTH, OUTPUT_HEIGHT)
  ctx.imageSmoothingEnabled = true
  ctx.imageSmoothingQuality = 'high'
  ctx.drawImage(img, (OUTPUT_WIDTH - w) * offsetX.value, (OUTPUT_HEIGHT - h) * offsetY.value, w, h)
}

watch([zoom, offsetX, offsetY], drawCanvas, {flush: 'sync'})

// =============== 指针拖拽与滚轮缩放 ===============
function handlePointerDown(event: PointerEvent): void {
  if (!sourceImage.value || !canvasRef.value || props.uploading || event.button !== 0) return
  canvasRef.value.setPointerCapture(event.pointerId)
  dragState = {
    id: event.pointerId,
    startX: event.clientX,
    startY: event.clientY,
    x: offsetX.value,
    y: offsetY.value,
  }
}

function handlePointerMove(event: PointerEvent): void {
  if (!dragState || dragState.id !== event.pointerId || !sourceImage.value || !canvasRef.value) return
  const {w, h} = computeFrame(sourceImage.value)
  const rect = canvasRef.value.getBoundingClientRect()
  if (rect.width <= 0) return
  const ratio = OUTPUT_WIDTH / rect.width
  if (w > OUTPUT_WIDTH) {
    offsetX.value = Math.max(0, Math.min(1, dragState.x - ((event.clientX - dragState.startX) * ratio) / (w - OUTPUT_WIDTH)))
  }
  if (h > OUTPUT_HEIGHT) {
    offsetY.value = Math.max(0, Math.min(1, dragState.y - ((event.clientY - dragState.startY) * ratio) / (h - OUTPUT_HEIGHT)))
  }
}

function handleWheel(event: WheelEvent): void {
  if (!sourceImage.value || props.uploading) return
  const delta = event.deltaY < 0 ? 0.12 : -0.12
  zoom.value = Math.max(1, Math.min(4, Math.round((zoom.value + delta) * 100) / 100))
}

// =============== 导出并确认上传 ===============
function handleConfirm(): void {
  if (!canvasRef.value || !sourceImage.value || props.picking || props.uploading) return
  const maxBannerBytes = forumLimits.value.files.maxAuthorBannerBytes
  const prefix = 'data:image/jpeg;base64,'
  for (const quality of [0.92, 0.85, 0.76, 0.65, 0.52]) {
    const dataUrl = canvasRef.value.toDataURL('image/jpeg', quality)
    if (!dataUrl.startsWith(prefix)) break
    const base64 = dataUrl.slice(prefix.length)
    const byteLength = atob(base64).length
    if (byteLength > maxBannerBytes) continue
    const rawBase = (props.file?.name || 'profile-banner').replace(/\.[^.]+$/, '')
    emit('confirm', {
      fileName: `${rawBase || 'profile-banner'}.jpg`,
      contentBase64: base64,
    })
    return
  }
  message.error(`无法导出 ${formatForumByteLimit(maxBannerBytes)} 以内的封面图片，请尝试降低缩放或更换图片`)
}

function handleModalShowUpdate(visible: boolean): void {
  if (!visible && props.uploading) return
  emit('update:show', visible)
}
</script>

<template>
  <!-- ~ 个人主页封面裁剪弹窗 -->
  <!-- * 说明：提供 5:1（1280×256）个人主页宽幅取景裁剪，附带头像区域遮挡参考线 -->
  <!-- * 交互：支持拖动取景、滚轮/滑块缩放、重置取景与重新选图，确认后触发上传 -->
  <!-- * 依赖：show、file 与 uploading 状态由父级作者主页控制 -->
  <!-- * 边界：上传中禁用关闭与重选；导出自动控制 JPEG 质量满足服务端 2 MiB 限制 -->
  <n-modal
    :show="show"
    preset="card"
    title="调整个人主页封面"
    :mask-closable="!uploading"
    :closable="!uploading"
    style="width: min(94vw, 760px);"
    @update:show="handleModalShowUpdate"
  >
    <div class="banner-cropper">
      <div class="cropper-tip">
        <span>拖动画面调整构图，滚动滚轮或调节滑块缩放 · 导出 1280 × 256（5:1）</span>
      </div>

      <div v-if="loadError" class="cropper-error">
        <p>{{ loadError }}</p>
        <n-button size="small" secondary :disabled="picking || uploading" @click="emit('reselect')">重新选择图片</n-button>
      </div>

      <div v-else class="cropper-stage">
        <div v-if="loadingImage" class="cropper-loading">
          <span>正在读取图片…</span>
        </div>

        <canvas
          v-show="sourceImage"
          ref="canvasRef"
          :width="OUTPUT_WIDTH"
          :height="OUTPUT_HEIGHT"
          class="cropper-canvas"
          aria-label="主页封面取景画布"
          @pointerdown="handlePointerDown"
          @pointermove="handlePointerMove"
          @lostpointercapture="dragState = undefined"
          @wheel.prevent="handleWheel"
        />

        <!-- 左下角头像叠压区域参考提示，避免关键主体被头像遮挡 -->
        <div v-if="sourceImage" class="avatar-safe-guide" aria-hidden="true">
          <span>头像区域</span>
        </div>
      </div>

      <div v-if="sourceImage" class="cropper-controls">
        <label class="slider-field">
          <span>缩放</span>
          <input v-model.number="zoom" type="range" min="1" max="4" step="0.01" :disabled="uploading" />
          <em class="type-display">{{ zoom.toFixed(2) }}×</em>
        </label>
        <label class="slider-field">
          <span>水平</span>
          <input v-model.number="offsetX" type="range" min="0" max="1" step="0.005" :disabled="uploading" />
        </label>
        <label class="slider-field">
          <span>垂直</span>
          <input v-model.number="offsetY" type="range" min="0" max="1" step="0.005" :disabled="uploading" />
        </label>
      </div>
    </div>

    <template #footer>
      <div class="cropper-footer">
        <div class="footer-left">
          <n-button size="small" quaternary :disabled="picking || uploading" @click="emit('reselect')">
            <template #icon><ImagePlus :size="14" /></template>
            重选图片
          </n-button>
          <n-button
            v-if="sourceImage"
            size="small"
            quaternary
            :disabled="uploading"
            @click="resetCropState"
          >
            <template #icon><RotateCcw :size="13" /></template>
            重置取景
          </n-button>
        </div>
        <div class="footer-right">
          <n-button size="small" secondary :disabled="uploading" @click="handleModalShowUpdate(false)">
            取消
          </n-button>
          <n-button
            size="small"
            type="primary"
            :loading="uploading"
            :disabled="picking || !sourceImage || loadingImage"
            @click="handleConfirm"
          >
            应用封面
          </n-button>
        </div>
      </div>
    </template>
  </n-modal>
</template>

<style scoped lang="scss">
.banner-cropper {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.cropper-tip {
  font-size: 12.5px;
  color: var(--ds-text-muted);
}

.cropper-error {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 36px 20px;
  border-radius: 4px;
  border: 1px dashed var(--ds-border-default);
  background: var(--ds-bg-panel);

  p {
    margin: 0;
    font-size: 13px;
    color: var(--ds-error);
  }
}

.cropper-stage {
  position: relative;
  width: 100%;
  aspect-ratio: 5 / 1;
  border-radius: 4px;
  overflow: hidden;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel);
}

.cropper-loading {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 12.5px;
  color: var(--ds-text-muted);
}

.cropper-canvas {
  display: block;
  width: 100%;
  height: 100%;
  cursor: grab;
  touch-action: none;

  &:active {
    cursor: grabbing;
  }
}

// 参照个人资料卡中 118px 头像在 1020px 宽横幅上向上叠压约 50px 的相对位置。
.avatar-safe-guide {
  position: absolute;
  left: 2.35%;
  bottom: 0;
  width: 11.6%;
  height: 27%;
  border: 1px dashed rgba(255, 255, 255, 0.72);
  border-bottom: none;
  border-radius: 6px 6px 0 0;
  background: rgba(10, 15, 26, 0.34);
  display: flex;
  align-items: center;
  justify-content: center;
  pointer-events: none;

  span {
    font-size: 10px;
    color: rgba(255, 255, 255, 0.85);
    text-shadow: 0 1px 2px rgba(0, 0, 0, 0.65);
    white-space: nowrap;
  }
}

.cropper-controls {
  display: grid;
  grid-template-columns: minmax(0, 1.25fr) minmax(0, 1fr) minmax(0, 1fr);
  gap: 10px 18px;
  padding: 10px 12px;
  border-radius: 4px;
  background: var(--ds-bg-panel);
  border: 1px solid var(--ds-border-subtle);
}

.slider-field {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: var(--ds-text-secondary);

  span {
    flex-shrink: 0;
  }

  input[type='range'] {
    flex: 1;
    min-width: 0;
    accent-color: var(--ds-brand);
  }

  em {
    font-style: normal;
    font-size: 11.5px;
    color: var(--ds-text-muted);
    min-width: 34px;
    text-align: right;
  }
}

.cropper-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.footer-left,
.footer-right {
  display: flex;
  align-items: center;
  gap: 8px;
}

@media (max-width: 640px) {
  .cropper-controls {
    grid-template-columns: 1fr;
  }
}
</style>
