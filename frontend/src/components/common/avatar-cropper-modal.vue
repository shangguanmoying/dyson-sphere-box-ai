<script setup lang="ts">
import {ImagePlus, RotateCcw} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {nextTick, onBeforeUnmount, ref, shallowRef, watch} from 'vue'
import {cropImageTypes} from '../../services/forum'

// =============== 头像 1:1 裁剪弹窗 ===============
// 说明：接收用户选择或拖入的图片，在 512×512 正方形画布上支持拖拽取景、滚轮与滑块缩放，
//       并同步预览主页圆角方形与快捷栏/列表圆形两种实际展示形态；确认后导出 ≤ 2 MiB 的合规图片文件。
// 边界：上传期间锁定弹窗关闭、重选与取景操作；取消或卸载时清理对象 URL 与内存图像引用。

const OUTPUT_SIZE = 512
const MAX_UPLOAD_BYTES = 2 * 1024 * 1024
const TRANSPARENT_SOURCE_TYPES = new Set(['image/png', 'image/webp'])

const props = defineProps<{
  readonly show: boolean
  readonly file: File | null
  readonly picking: boolean
  readonly uploading: boolean
}>()

const emit = defineEmits<{
  (event: 'update:show', value: boolean): void
  (event: 'confirm', file: File): void
  (event: 'reselect'): void
}>()

const message = useMessage()
const canvasRef = ref<HTMLCanvasElement>()
const squarePreviewRef = ref<HTMLCanvasElement>()
const circlePreviewRef = ref<HTMLCanvasElement>()
const sourceImage = shallowRef<HTMLImageElement>()
const loadingImage = ref(false)
const exporting = ref(false)
const loadError = ref('')
const zoom = ref(1)
const offsetX = ref(0.5)
const offsetY = ref(0.5)
const dragging = ref(false)

let decodeSeq = 0
let dragState: {id: number; startX: number; startY: number; x: number; y: number} | undefined

// =============== 图片解码与画布渲染 ===============
function resetCropState(): void {
  zoom.value = 1
  offsetX.value = 0.5
  offsetY.value = 0.5
  dragState = undefined
  dragging.value = false
}

function clearSource(): void {
  decodeSeq++
  sourceImage.value = undefined
  loadingImage.value = false
  loadError.value = ''
  dragState = undefined
  dragging.value = false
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
  const scale = Math.max(OUTPUT_SIZE / image.naturalWidth, OUTPUT_SIZE / image.naturalHeight) * zoom.value
  return {w: image.naturalWidth * scale, h: image.naturalHeight * scale}
}

function drawPreviewCanvas(target: HTMLCanvasElement | undefined, source: HTMLCanvasElement): void {
  const ctx = target?.getContext('2d')
  if (!ctx || !target) return
  ctx.clearRect(0, 0, target.width, target.height)
  ctx.imageSmoothingEnabled = true
  ctx.imageSmoothingQuality = 'high'
  ctx.drawImage(source, 0, 0, target.width, target.height)
}

function drawCanvas(): void {
  const mainCanvas = canvasRef.value
  const ctx = mainCanvas?.getContext('2d')
  const img = sourceImage.value
  if (!mainCanvas || !ctx || !img) return
  const {w, h} = computeFrame(img)
  ctx.clearRect(0, 0, OUTPUT_SIZE, OUTPUT_SIZE)
  if (!TRANSPARENT_SOURCE_TYPES.has(props.file?.type ?? '')) {
    ctx.fillStyle = '#0f1624'
    ctx.fillRect(0, 0, OUTPUT_SIZE, OUTPUT_SIZE)
  }
  ctx.imageSmoothingEnabled = true
  ctx.imageSmoothingQuality = 'high'
  ctx.drawImage(img, (OUTPUT_SIZE - w) * offsetX.value, (OUTPUT_SIZE - h) * offsetY.value, w, h)

  drawPreviewCanvas(squarePreviewRef.value, mainCanvas)
  drawPreviewCanvas(circlePreviewRef.value, mainCanvas)
}

watch([zoom, offsetX, offsetY], drawCanvas, {flush: 'sync'})

// =============== 指针拖拽与滚轮缩放 ===============
function handlePointerDown(event: PointerEvent): void {
  if (!sourceImage.value || !canvasRef.value || props.uploading || exporting.value || event.button !== 0) return
  canvasRef.value.setPointerCapture(event.pointerId)
  dragging.value = true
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
  const ratio = OUTPUT_SIZE / rect.width
  if (w > OUTPUT_SIZE) {
    offsetX.value = Math.max(0, Math.min(1, dragState.x - ((event.clientX - dragState.startX) * ratio) / (w - OUTPUT_SIZE)))
  }
  if (h > OUTPUT_SIZE) {
    offsetY.value = Math.max(0, Math.min(1, dragState.y - ((event.clientY - dragState.startY) * ratio) / (h - OUTPUT_SIZE)))
  }
}

function handlePointerEnd(): void {
  dragState = undefined
  dragging.value = false
}

function handleWheel(event: WheelEvent): void {
  if (!sourceImage.value || props.uploading || exporting.value) return
  const delta = event.deltaY < 0 ? 0.12 : -0.12
  zoom.value = Math.max(1, Math.min(4, Math.round((zoom.value + delta) * 100) / 100))
}

// =============== 导出合规头像文件 ===============
// 说明：PNG/WebP 优先保留透明通道导出，超出 2 MiB 时降级为 WebP/JPEG；其它格式直接以高质量 JPEG 导出。
function canvasToBlob(canvas: HTMLCanvasElement, mime: string, quality?: number): Promise<Blob | null> {
  return new Promise((resolve) => canvas.toBlob(resolve, mime, quality))
}

async function handleConfirm(): Promise<void> {
  const mainCanvas = canvasRef.value
  if (!mainCanvas || !sourceImage.value || props.picking || props.uploading || exporting.value) return
  const currentSeq = decodeSeq
  exporting.value = true
  try {
    const rawBase = (props.file?.name || 'avatar').replace(/\.[^.]+$/, '') || 'avatar'
    const keepAlpha = TRANSPARENT_SOURCE_TYPES.has(props.file?.type ?? '')

    if (keepAlpha) {
      const pngBlob = await canvasToBlob(mainCanvas, 'image/png')
      if (currentSeq !== decodeSeq) return
      if (pngBlob && pngBlob.size > 0 && pngBlob.size <= MAX_UPLOAD_BYTES) {
        emit('confirm', new File([pngBlob], `${rawBase}.png`, {type: 'image/png'}))
        return
      }
      for (const quality of [0.92, 0.84, 0.74]) {
        const webpBlob = await canvasToBlob(mainCanvas, 'image/webp', quality)
        if (currentSeq !== decodeSeq) return
        if (webpBlob && webpBlob.type === 'image/webp' && webpBlob.size > 0 && webpBlob.size <= MAX_UPLOAD_BYTES) {
          emit('confirm', new File([webpBlob], `${rawBase}.webp`, {type: 'image/webp'}))
          return
        }
      }
    }

    // 转为 JPEG 时补铺深色底，避免透明像素被编码为纯黑锯齿边。
    const exportCanvas = keepAlpha ? document.createElement('canvas') : mainCanvas
    if (keepAlpha) {
      exportCanvas.width = OUTPUT_SIZE
      exportCanvas.height = OUTPUT_SIZE
      const exportCtx = exportCanvas.getContext('2d')
      if (exportCtx) {
        exportCtx.fillStyle = '#0f1624'
        exportCtx.fillRect(0, 0, OUTPUT_SIZE, OUTPUT_SIZE)
        exportCtx.drawImage(mainCanvas, 0, 0)
      }
    }

    for (const quality of [0.92, 0.85, 0.76, 0.65, 0.52]) {
      const jpegBlob = await canvasToBlob(exportCanvas, 'image/jpeg', quality)
      if (currentSeq !== decodeSeq) return
      if (jpegBlob && jpegBlob.size > 0 && jpegBlob.size <= MAX_UPLOAD_BYTES) {
        emit('confirm', new File([jpegBlob], `${rawBase}.jpg`, {type: 'image/jpeg'}))
        return
      }
    }
    message.error('无法导出 2 MiB 以内的头像图片，请尝试更换图片')
  } finally {
    exporting.value = false
  }
}

function handleModalShowUpdate(visible: boolean): void {
  if (!visible && (props.uploading || exporting.value)) return
  emit('update:show', visible)
}
</script>

<template>
  <!-- ~ 个人头像裁剪弹窗 -->
  <!-- * 说明：提供 1:1（512×512）头像取景裁剪，并实时对比主页圆角方形与列表圆形两种呈现效果 -->
  <!-- * 交互：支持拖动取景、滚轮/滑块缩放、重置取景与重新选图，确认后生成合规图片提交上传 -->
  <!-- * 依赖：show、file 与 uploading 状态由父组件控制 -->
  <!-- * 边界：上传或导出期间锁定关闭与重选；导出自动满足服务端 2 MiB 与格式限制 -->
  <n-modal
    :show="show"
    preset="card"
    title="裁剪个人头像"
    :mask-closable="!uploading && !exporting"
    :closable="!uploading && !exporting"
    style="width: min(94vw, 520px);"
    @update:show="handleModalShowUpdate"
  >
    <div class="avatar-cropper">
      <div class="cropper-tip">
        <span>拖动画面调整构图，滚动滚轮或调节滑块缩放 · 导出 512 × 512（1:1）</span>
      </div>

      <div v-if="loadError" class="cropper-error">
        <p>{{ loadError }}</p>
        <n-button size="small" secondary :disabled="picking || uploading || exporting" @click="emit('reselect')">重新选择图片</n-button>
      </div>

      <div v-else class="cropper-workspace">
        <div class="cropper-stage" :class="{'is-dragging': dragging}">
          <div v-if="loadingImage" class="cropper-loading">
            <span>正在读取图片…</span>
          </div>

          <canvas
            v-show="sourceImage"
            ref="canvasRef"
            :width="OUTPUT_SIZE"
            :height="OUTPUT_SIZE"
            class="cropper-canvas"
            aria-label="个人头像取景画布"
            @pointerdown="handlePointerDown"
            @pointermove="handlePointerMove"
            @pointerup="handlePointerEnd"
            @lostpointercapture="handlePointerEnd"
            @wheel.prevent="handleWheel"
          />

          <!-- 取景参考线：展示圆形安全区与三分线，帮助主体同时适配方形和圆形头像位 -->
          <div v-if="sourceImage" class="cropper-guide" aria-hidden="true">
            <span class="guide-grid" />
            <span class="guide-circle" />
          </div>
        </div>

        <aside v-if="sourceImage" class="cropper-previews" aria-label="头像实时预览">
          <div class="preview-item">
            <canvas ref="squarePreviewRef" width="152" height="152" class="preview-canvas is-square" />
            <span>主页头像</span>
          </div>
          <div class="preview-item">
            <canvas ref="circlePreviewRef" width="96" height="96" class="preview-canvas is-circle" />
            <span>快捷栏 / 列表</span>
          </div>
        </aside>
      </div>

      <div v-if="sourceImage" class="cropper-controls">
        <label class="slider-field">
          <span>缩放</span>
          <input v-model.number="zoom" type="range" min="1" max="4" step="0.01" :disabled="uploading || exporting" />
          <em class="type-display">{{ zoom.toFixed(2) }}×</em>
        </label>
        <div class="slider-pair">
          <label class="slider-field">
            <span>水平</span>
            <input v-model.number="offsetX" type="range" min="0" max="1" step="0.005" :disabled="uploading || exporting" />
          </label>
          <label class="slider-field">
            <span>垂直</span>
            <input v-model.number="offsetY" type="range" min="0" max="1" step="0.005" :disabled="uploading || exporting" />
          </label>
        </div>
      </div>
    </div>

    <template #footer>
      <div class="cropper-footer">
        <div class="footer-left">
          <n-button size="small" quaternary :disabled="picking || uploading || exporting" @click="emit('reselect')">
            <template #icon><ImagePlus :size="14" /></template>
            重选图片
          </n-button>
          <n-button
            v-if="sourceImage"
            size="small"
            quaternary
            :disabled="uploading || exporting"
            @click="resetCropState"
          >
            <template #icon><RotateCcw :size="13" /></template>
            重置取景
          </n-button>
        </div>
        <div class="footer-right">
          <n-button size="small" secondary :disabled="uploading || exporting" @click="handleModalShowUpdate(false)">
            取消
          </n-button>
          <n-button
            size="small"
            type="primary"
            :loading="uploading || exporting"
            :disabled="picking || !sourceImage || loadingImage"
            @click="handleConfirm"
          >
            应用头像
          </n-button>
        </div>
      </div>
    </template>
  </n-modal>
</template>

<style scoped lang="scss">
.avatar-cropper {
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

.cropper-workspace {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 22px;
}

.cropper-stage {
  position: relative;
  width: 248px;
  height: 248px;
  flex-shrink: 0;
  border-radius: 6px;
  overflow: hidden;
  border: 1px solid var(--ds-border-default);
  background-color: var(--ds-bg-panel);
  background-image:
    linear-gradient(45deg, var(--ds-hover-bg) 25%, transparent 25%),
    linear-gradient(-45deg, var(--ds-hover-bg) 25%, transparent 25%),
    linear-gradient(45deg, transparent 75%, var(--ds-hover-bg) 75%),
    linear-gradient(-45deg, transparent 75%, var(--ds-hover-bg) 75%);
  background-size: 16px 16px;
  background-position: 0 0, 0 8px, 8px -8px, -8px 0;

  &:hover .guide-grid,
  &.is-dragging .guide-grid {
    opacity: 1;
  }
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

.cropper-guide {
  position: absolute;
  inset: 0;
  pointer-events: none;
}

.guide-grid {
  position: absolute;
  inset: 0;
  opacity: 0;
  transition: opacity 160ms ease;
  background:
    linear-gradient(to right, transparent calc(33.333% - 0.5px), rgba(255, 255, 255, 0.34) 33.333%, transparent calc(33.333% + 0.5px)),
    linear-gradient(to right, transparent calc(66.666% - 0.5px), rgba(255, 255, 255, 0.34) 66.666%, transparent calc(66.666% + 0.5px)),
    linear-gradient(to bottom, transparent calc(33.333% - 0.5px), rgba(255, 255, 255, 0.34) 33.333%, transparent calc(33.333% + 0.5px)),
    linear-gradient(to bottom, transparent calc(66.666% - 0.5px), rgba(255, 255, 255, 0.34) 66.666%, transparent calc(66.666% + 0.5px));
}

.guide-circle {
  position: absolute;
  inset: 2px;
  border-radius: 50%;
  border: 1px dashed rgba(255, 255, 255, 0.58);
  box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.16);
}

.cropper-previews {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 16px;
  padding: 12px 16px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
  min-width: 120px;
}

.preview-item {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;

  span {
    font-size: 11.5px;
    color: var(--ds-text-muted);
    white-space: nowrap;
  }
}

.preview-canvas {
  display: block;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel-elevated);

  &.is-square {
    width: 76px;
    height: 76px;
    border-radius: 8px;
  }

  &.is-circle {
    width: 48px;
    height: 48px;
    border-radius: 50%;
  }
}

.cropper-controls {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px;
  border-radius: 4px;
  background: var(--ds-bg-panel);
  border: 1px solid var(--ds-border-subtle);
}

.slider-pair {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px 16px;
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
    font-variant-numeric: tabular-nums;
    color: var(--ds-text-muted);
    min-width: 36px;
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

@media (max-width: 480px) {
  .cropper-workspace {
    flex-direction: column;
    gap: 14px;
  }

  .cropper-previews {
    flex-direction: row;
    justify-content: center;
    width: 100%;
    padding: 10px 12px;
  }

  .slider-pair {
    grid-template-columns: 1fr;
  }
}
</style>
