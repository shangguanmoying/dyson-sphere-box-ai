<script setup lang="ts">
import {
  Crop,
  FolderOpen,
  Image as ImageIcon,
  ImagePlus,
  Plus,
  RefreshCw,
  RotateCcw,
  RotateCw,
  Undo2,
  X,
} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {computed, nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import {formatForumByteLimit, forumLimits} from '../../composables/forum/useForumLimits'
import {
  prepareForumDroppedImages,
  releaseForumLocalPreviews,
  selectForumImages,
  stageForumDroppedImages,
} from '../../services/forum'
import {claimDomFileDrop, hasDraggedFiles, retainWailsFileDrop, type ResolvedDroppedFiles} from '../../services/wails-file-drop'
import type {ForumSelectedLocalFile} from '../../types/forum'
import {formatErrorMessage, formatFileSize} from '../../utils/format'
import ForumResourcePickerShell from './forum-resource-picker-shell.vue'

// =============== 论坛正文图片选择与自由裁剪指令面板 ===============
// 说明：承接发帖工具栏、右侧检查栏、斜杠指令与回复框的「图片」上传入口，以及正文内嵌本地图片的二次裁剪；
//       支持原生多图选择、拖入、Ctrl+V 粘贴、自由/预设比例框选裁剪、90° 旋转、多图胶片条切换与无损原图直通。
// 交互：拖拽裁剪框八向手柄调整范围，拖动框内平移；未做裁剪或旋转的图片直接沿用原文件（保留 GIF 动效与零压缩损耗）。
// 边界：关闭弹窗或移除队列图片时主动释放本弹窗创建的未提交 previewToken；单图二次裁剪模式下取消绝不释放原槽位令牌。

type CropAspectPreset = 'free' | '16:9' | '4:3' | '3:2' | '1:1'
type DragHandle = 'move' | 'n' | 's' | 'e' | 'w' | 'nw' | 'ne' | 'sw' | 'se'

interface CropRect {
  x: number
  y: number
  w: number
  h: number
}

interface CropQueueItem {
  readonly id: string
  readonly sourceFile: ForumSelectedLocalFile
  /** 为 true 表示由本弹窗新登记，取消或移除时需释放其 previewToken；二次编辑已有槽位时为 false */
  readonly ownedToken: boolean
  readonly isGif: boolean
  naturalWidth: number
  naturalHeight: number
  loading: boolean
  loadFailed: boolean
  rotation: 0 | 90 | 180 | 270
  aspectPreset: CropAspectPreset
  crop: CropRect
}

const ASPECT_OPTIONS: readonly {readonly key: CropAspectPreset; readonly label: string; readonly ratio: number | null}[] = [
  {key: 'free', label: '自由', ratio: null},
  {key: '16:9', label: '16:9', ratio: 16 / 9},
  {key: '4:3', label: '4:3', ratio: 4 / 3},
  {key: '3:2', label: '3:2', ratio: 3 / 2},
  {key: '1:1', label: '1:1', ratio: 1},
]

const IMAGE_EXT_RE = /\.(?:jpe?g|png|gif|webp)$/i
const SUPPORTED_MIMES = new Set(['image/jpeg', 'image/png', 'image/gif', 'image/webp'])
const STAGE_MARGIN_PX = 18
const MIN_CROP_NATURAL_PX = 24

const props = withDefaults(defineProps<{
  readonly show: boolean
  readonly maxCount: number
  readonly maxImageBytes?: number
  readonly disabled?: boolean
  /** 传入已有本地图片时进入单图二次裁剪模式 */
  readonly editingFile?: ForumSelectedLocalFile | null
}>(), {
  maxImageBytes: undefined,
  disabled: false,
  editingFile: null,
})

const emit = defineEmits<{
  (event: 'update:show', value: boolean): void
  (event: 'confirm', files: ForumSelectedLocalFile[]): void
}>()

const message = useMessage()

// =============== 队列、解码图像缓存与舞台测量状态 ===============
const queue = ref<CropQueueItem[]>([])
const activeId = ref('')
const picking = ref(false)
const exporting = ref(false)
const isDragOver = ref(false)
const stageHostRef = ref<HTMLElement | null>(null)
const previewCanvasRef = ref<HTMLCanvasElement | null>(null)
const stageBounds = ref({width: 640, height: 340})
const draggingHandle = ref<DragHandle | null>(null)

// 缓存已解码的 HTMLImageElement，供预览画布与裁剪导出共用，避免重复网络/本地读取。
const decodedImages = new Map<string, HTMLImageElement>()
const imageRenderVersion = ref(0)

let itemSeq = 0
let pickSeq = 0
let dragDepth = 0
let stageObserver: ResizeObserver | null = null
let disposeWailsDrop: (() => void) | null = null
let cancelDropClaim: (() => void) | null = null

interface ActivePointerDrag {
  readonly pointerId: number
  readonly handle: DragHandle
  readonly startClientX: number
  readonly startClientY: number
  readonly startCrop: CropRect
  readonly dispW: number
  readonly dispH: number
  readonly rotW: number
  readonly rotH: number
  readonly lockedRatio: number | null
}
let activeDrag: ActivePointerDrag | null = null

const isEditMode = computed(() => Boolean(props.editingFile))
const effectiveMaxImageBytes = computed(() => props.maxImageBytes ?? forumLimits.value.files.maxImageBytes)
const maxImageSizeLabel = computed(() => formatForumByteLimit(effectiveMaxImageBytes.value))
const remainingSlots = computed(() => (isEditMode.value ? 0 : Math.max(0, props.maxCount - queue.value.length)))
const isBusy = computed(() => picking.value || exporting.value || props.disabled)

const activeItem = computed<CropQueueItem | null>(() => {
  if (!queue.value.length) return null
  return queue.value.find((item) => item.id === activeId.value) ?? queue.value[0]
})

const modalTitle = computed(() => (isEditMode.value ? '裁剪图片' : '插入与裁剪图片'))

function isItemModified(item: CropQueueItem): boolean {
  return (
    item.rotation !== 0
    || item.crop.x > 0.001
    || item.crop.y > 0.001
    || item.crop.w < 0.999
    || item.crop.h < 0.999
  )
}

function getRotatedSize(item: CropQueueItem): {w: number; h: number} {
  const swapped = item.rotation % 180 !== 0
  return {
    w: swapped ? item.naturalHeight : item.naturalWidth,
    h: swapped ? item.naturalWidth : item.naturalHeight,
  }
}

function getOutputDimensions(item: CropQueueItem): {w: number; h: number} {
  const {w: rotW, h: rotH} = getRotatedSize(item)
  if (rotW <= 0 || rotH <= 0) return {w: 0, h: 0}
  return {
    w: Math.max(1, Math.round(item.crop.w * rotW)),
    h: Math.max(1, Math.round(item.crop.h * rotH)),
  }
}

const activeModified = computed(() => Boolean(activeItem.value && isItemModified(activeItem.value)))
const anyModified = computed(() => queue.value.some(isItemModified))

const activeRotatedSize = computed(() => (activeItem.value ? getRotatedSize(activeItem.value) : {w: 0, h: 0}))
const activeOutputSize = computed(() => (activeItem.value ? getOutputDimensions(activeItem.value) : {w: 0, h: 0}))

// 根据当前舞台可用像素尺寸与旋转后原图比例计算等比贴合展示尺寸，四周预留手柄操作余量。
const fittedDisplaySize = computed(() => {
  const {w: rotW, h: rotH} = activeRotatedSize.value
  if (rotW <= 0 || rotH <= 0) return {w: 0, h: 0}
  const availW = Math.max(120, stageBounds.value.width - STAGE_MARGIN_PX * 2)
  const availH = Math.max(120, stageBounds.value.height - STAGE_MARGIN_PX * 2)
  const scale = Math.min(availW / rotW, availH / rotH)
  return {
    w: Math.max(1, Math.round(rotW * scale)),
    h: Math.max(1, Math.round(rotH * scale)),
  }
})

const selectionStyle = computed(() => {
  const item = activeItem.value
  const {w, h} = fittedDisplaySize.value
  if (!item || w <= 0 || h <= 0) return {}
  return {
    left: `${item.crop.x * w}px`,
    top: `${item.crop.y * h}px`,
    width: `${item.crop.w * w}px`,
    height: `${item.crop.h * h}px`,
  }
})

const confirmButtonLabel = computed(() => {
  if (exporting.value) return '处理中…'
  if (isEditMode.value) {
    if (activeModified.value) return '应用裁剪'
    return activeItem.value?.ownedToken ? '替换图片' : '保持原图'
  }
  if (queue.value.length <= 1) return activeModified.value ? '裁剪并插入' : '插入正文'
  return anyModified.value ? `应用并插入 (${queue.value.length} 张)` : `插入全部 (${queue.value.length} 张)`
})

// =============== 队列管理、图像解码与令牌回收 ===============
function isGifFile(file: ForumSelectedLocalFile): boolean {
  return file.contentType?.toLowerCase() === 'image/gif' || /\.gif$/i.test(file.name || '')
}

function createQueueItem(file: ForumSelectedLocalFile, ownedToken: boolean): CropQueueItem {
  const id = `crop-item-${++itemSeq}`
  return {
    id,
    sourceFile: file,
    ownedToken,
    isGif: isGifFile(file),
    naturalWidth: 0,
    naturalHeight: 0,
    loading: true,
    loadFailed: false,
    rotation: 0,
    aspectPreset: 'free',
    crop: {x: 0, y: 0, w: 1, h: 1},
  }
}

function decodeQueueItem(item: CropQueueItem): void {
  const url = item.sourceFile.previewUrl
  if (!url) {
    item.loading = false
    item.loadFailed = true
    return
  }
  const img = new Image()
  img.onload = () => {
    const current = queue.value.find((entry) => entry.id === item.id)
    if (!current) return
    decodedImages.set(item.id, img)
    current.naturalWidth = img.naturalWidth
    current.naturalHeight = img.naturalHeight
    current.loading = false
    current.loadFailed = img.naturalWidth <= 0 || img.naturalHeight <= 0
    imageRenderVersion.value += 1
  }
  img.onerror = () => {
    const current = queue.value.find((entry) => entry.id === item.id)
    if (!current) return
    current.loading = false
    current.loadFailed = true
  }
  img.src = url
}

function appendLocalFiles(files: ForumSelectedLocalFile[], ownedToken = true): void {
  if (!files.length) return
  const nextItems = files.map((file) => createQueueItem(file, ownedToken))
  queue.value.push(...nextItems)
  if (!activeId.value || !queue.value.some((entry) => entry.id === activeId.value)) {
    activeId.value = nextItems[0].id
  } else if (nextItems.length > 0) {
    activeId.value = nextItems[0].id
  }
  for (const item of nextItems) {
    decodeQueueItem(item)
  }
}

function releaseUncommittedTokens(skipIds?: Set<string>): void {
  const tokens: string[] = []
  for (const item of queue.value) {
    if (skipIds?.has(item.id)) continue
    if (item.ownedToken && item.sourceFile.previewToken) {
      tokens.push(item.sourceFile.previewToken)
    }
  }
  if (tokens.length) {
    void releaseForumLocalPreviews(tokens)
  }
}

function resetModalState(releaseOwned = true): void {
  pickSeq += 1
  dragDepth = 0
  isDragOver.value = false
  activeDrag = null
  draggingHandle.value = null
  cancelDropClaim?.()
  cancelDropClaim = null
  if (releaseOwned) {
    releaseUncommittedTokens()
  }
  queue.value = []
  activeId.value = ''
  decodedImages.clear()
  picking.value = false
  exporting.value = false
}

function removeQueueItem(id: string): void {
  if (isBusy.value || isEditMode.value) return
  const idx = queue.value.findIndex((item) => item.id === id)
  if (idx < 0) return
  const [removed] = queue.value.splice(idx, 1)
  decodedImages.delete(id)
  if (removed.ownedToken && removed.sourceFile.previewToken) {
    void releaseForumLocalPreviews([removed.sourceFile.previewToken])
  }
  if (activeId.value === id) {
    activeId.value = queue.value[Math.min(idx, queue.value.length - 1)]?.id ?? ''
  }
}

// =============== 预览画布渲染 ===============
function renderPreviewCanvas(): void {
  const canvas = previewCanvasRef.value
  const item = activeItem.value
  const {w: dispW, h: dispH} = fittedDisplaySize.value
  if (!canvas || !item || dispW <= 0 || dispH <= 0) return
  const img = decodedImages.get(item.id)
  if (!img) return

  const dpr = Math.min(2, window.devicePixelRatio || 1)
  const targetW = Math.max(1, Math.round(dispW * dpr))
  const targetH = Math.max(1, Math.round(dispH * dpr))
  if (canvas.width !== targetW || canvas.height !== targetH) {
    canvas.width = targetW
    canvas.height = targetH
  }
  const ctx = canvas.getContext('2d')
  if (!ctx) return

  ctx.save()
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  ctx.clearRect(0, 0, dispW, dispH)
  ctx.imageSmoothingEnabled = true
  ctx.imageSmoothingQuality = 'high'

  if (item.rotation === 90) {
    ctx.translate(dispW, 0)
    ctx.rotate(Math.PI / 2)
    ctx.drawImage(img, 0, 0, dispH, dispW)
  } else if (item.rotation === 180) {
    ctx.translate(dispW, dispH)
    ctx.rotate(Math.PI)
    ctx.drawImage(img, 0, 0, dispW, dispH)
  } else if (item.rotation === 270) {
    ctx.translate(0, dispH)
    ctx.rotate(-Math.PI / 2)
    ctx.drawImage(img, 0, 0, dispH, dispW)
  } else {
    ctx.drawImage(img, 0, 0, dispW, dispH)
  }
  ctx.restore()
}

watch(
  () => [
    previewCanvasRef.value,
    activeItem.value?.id,
    activeItem.value?.rotation,
    fittedDisplaySize.value.w,
    fittedDisplaySize.value.h,
    imageRenderVersion.value,
  ] as const,
  () => {
    void nextTick(renderPreviewCanvas)
  },
)

// =============== 裁剪比例、旋转与重置操作 ===============
function getPresetRatio(preset: CropAspectPreset): number | null {
  return ASPECT_OPTIONS.find((opt) => opt.key === preset)?.ratio ?? null
}

function applyAspectPreset(preset: CropAspectPreset): void {
  const item = activeItem.value
  if (!item || isBusy.value) return
  item.aspectPreset = preset
  const ratio = getPresetRatio(preset)
  if (!ratio) return

  const {w: rotW, h: rotH} = getRotatedSize(item)
  if (rotW <= 0 || rotH <= 0) return

  // 居中贴合当前选区（或全图）内可容纳的最大目标比例矩形。
  const cx = item.crop.x + item.crop.w / 2
  const cy = item.crop.y + item.crop.h / 2
  let targetPxW = item.crop.w * rotW
  let targetPxH = item.crop.h * rotH

  if (targetPxW / targetPxH > ratio) {
    targetPxW = targetPxH * ratio
  } else {
    targetPxH = targetPxW / ratio
  }

  // 若缩放后过小，回退为以全图尺寸为边界的最大居中框。
  if (targetPxW < Math.min(MIN_CROP_NATURAL_PX, rotW) || targetPxH < Math.min(MIN_CROP_NATURAL_PX, rotH)) {
    if (rotW / rotH > ratio) {
      targetPxH = rotH
      targetPxW = rotH * ratio
    } else {
      targetPxW = rotW
      targetPxH = rotW / ratio
    }
  }

  const nextW = Math.min(1, targetPxW / rotW)
  const nextH = Math.min(1, targetPxH / rotH)
  const nextX = Math.max(0, Math.min(1 - nextW, cx - nextW / 2))
  const nextY = Math.max(0, Math.min(1 - nextH, cy - nextH / 2))
  item.crop = {x: nextX, y: nextY, w: nextW, h: nextH}
}

function rotateActive(delta: 90 | -90): void {
  const item = activeItem.value
  if (!item || isBusy.value) return
  const nextRot = ((item.rotation + delta + 360) % 360) as 0 | 90 | 180 | 270
  item.rotation = nextRot
  item.crop = {x: 0, y: 0, w: 1, h: 1}
  if (item.aspectPreset !== 'free') {
    applyAspectPreset(item.aspectPreset)
  }
}

function resetActiveCrop(): void {
  const item = activeItem.value
  if (!item || isBusy.value) return
  item.rotation = 0
  item.aspectPreset = 'free'
  item.crop = {x: 0, y: 0, w: 1, h: 1}
}

// =============== 裁剪框八向拖拽与边界约束 ===============
function clamp(value: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, value))
}

function startCropDrag(handle: DragHandle, event: PointerEvent): void {
  const item = activeItem.value
  if (!item || isBusy.value || event.button !== 0) return
  const {w: dispW, h: dispH} = fittedDisplaySize.value
  const {w: rotW, h: rotH} = getRotatedSize(item)
  if (dispW <= 0 || dispH <= 0 || rotW <= 0 || rotH <= 0) return

  const target = event.currentTarget as HTMLElement | null
  target?.setPointerCapture(event.pointerId)

  activeDrag = {
    pointerId: event.pointerId,
    handle,
    startClientX: event.clientX,
    startClientY: event.clientY,
    startCrop: {...item.crop},
    dispW,
    dispH,
    rotW,
    rotH,
    lockedRatio: getPresetRatio(item.aspectPreset),
  }
  draggingHandle.value = handle
}

function handleCropPointerMove(event: PointerEvent): void {
  const drag = activeDrag
  const item = activeItem.value
  if (!drag || !item || drag.pointerId !== event.pointerId) return

  const dx = (event.clientX - drag.startClientX) / drag.dispW
  const dy = (event.clientY - drag.startClientY) / drag.dispH
  const s = drag.startCrop
  const minW = Math.min(1, MIN_CROP_NATURAL_PX / drag.rotW)
  const minH = Math.min(1, MIN_CROP_NATURAL_PX / drag.rotH)

  if (drag.handle === 'move') {
    item.crop = {
      x: clamp(s.x + dx, 0, 1 - s.w),
      y: clamp(s.y + dy, 0, 1 - s.h),
      w: s.w,
      h: s.h,
    }
    return
  }

  // 自由比例模式：独立调整被拖拽的边界并限制最小裁剪像素。
  if (!drag.lockedRatio) {
    let left = s.x
    let top = s.y
    let right = s.x + s.w
    let bottom = s.y + s.h

    if (drag.handle.includes('w')) left = clamp(s.x + dx, 0, right - minW)
    if (drag.handle.includes('e')) right = clamp(s.x + s.w + dx, left + minW, 1)
    if (drag.handle.includes('n')) top = clamp(s.y + dy, 0, bottom - minH)
    if (drag.handle.includes('s')) bottom = clamp(s.y + s.h + dy, top + minH, 1)

    item.crop = {x: left, y: top, w: right - left, h: bottom - top}
    return
  }

  // 固定宽高比模式：在像素空间严格保持目标宽高比，确保对角或对边锚点完全不漂移。
  const ratio = drag.lockedRatio
  const sLeft = s.x * drag.rotW
  const sTop = s.y * drag.rotH
  const sRight = (s.x + s.w) * drag.rotW
  const sBottom = (s.y + s.h) * drag.rotH
  const dPxX = dx * drag.rotW
  const dPxY = dy * drag.rotH
  const minPxW = Math.min(drag.rotW, Math.max(MIN_CROP_NATURAL_PX, MIN_CROP_NATURAL_PX * ratio))
  const minPxH = minPxW / ratio

  let nextLeft = sLeft
  let nextTop = sTop
  let nextW = sRight - sLeft
  let nextH = sBottom - sTop

  if (drag.handle === 'nw' || drag.handle === 'ne' || drag.handle === 'sw' || drag.handle === 'se') {
    const anchorX = drag.handle.includes('w') ? sRight : sLeft
    const anchorY = drag.handle.includes('n') ? sBottom : sTop
    const rawW = drag.handle.includes('w') ? anchorX - (sLeft + dPxX) : (sRight + dPxX) - anchorX
    const rawH = drag.handle.includes('n') ? anchorY - (sTop + dPxY) : (sBottom + dPxY) - anchorY
    const maxW = drag.handle.includes('w') ? anchorX : drag.rotW - anchorX
    const maxH = drag.handle.includes('n') ? anchorY : drag.rotH - anchorY
    const maxWByBounds = Math.min(maxW, maxH * ratio)

    const candidateW = Math.abs(dPxX) >= Math.abs(dPxY * ratio) ? rawW : rawH * ratio
    nextW = clamp(candidateW, Math.min(minPxW, maxWByBounds), maxWByBounds)
    nextH = nextW / ratio
    nextLeft = drag.handle.includes('w') ? anchorX - nextW : anchorX
    nextTop = drag.handle.includes('n') ? anchorY - nextH : anchorY
  } else if (drag.handle === 'e' || drag.handle === 'w') {
    const anchorX = drag.handle === 'w' ? sRight : sLeft
    const centerY = (sTop + sBottom) / 2
    const rawW = drag.handle === 'w' ? anchorX - (sLeft + dPxX) : (sRight + dPxX) - anchorX
    const maxW = drag.handle === 'w' ? anchorX : drag.rotW - anchorX
    const maxHalfH = Math.min(centerY, drag.rotH - centerY)
    const maxWByBounds = Math.min(maxW, maxHalfH * 2 * ratio)

    nextW = clamp(rawW, Math.min(minPxW, maxWByBounds), maxWByBounds)
    nextH = nextW / ratio
    nextLeft = drag.handle === 'w' ? anchorX - nextW : anchorX
    nextTop = centerY - nextH / 2
  } else {
    const anchorY = drag.handle === 'n' ? sBottom : sTop
    const centerX = (sLeft + sRight) / 2
    const rawH = drag.handle === 'n' ? anchorY - (sTop + dPxY) : (sBottom + dPxY) - anchorY
    const maxH = drag.handle === 'n' ? anchorY : drag.rotH - anchorY
    const maxHalfW = Math.min(centerX, drag.rotW - centerX)
    const maxHByBounds = Math.min(maxH, (maxHalfW * 2) / ratio)

    nextH = clamp(rawH, Math.min(minPxH, maxHByBounds), maxHByBounds)
    nextW = nextH * ratio
    nextLeft = centerX - nextW / 2
    nextTop = drag.handle === 'n' ? anchorY - nextH : anchorY
  }

  item.crop = {
    x: clamp(nextLeft / drag.rotW, 0, 1),
    y: clamp(nextTop / drag.rotH, 0, 1),
    w: clamp(nextW / drag.rotW, 0, 1),
    h: clamp(nextH / drag.rotH, 0, 1),
  }
}

function endCropDrag(event: PointerEvent): void {
  if (!activeDrag || activeDrag.pointerId !== event.pointerId) return
  activeDrag = null
  draggingHandle.value = null
}

// =============== 选择、拖入与剪贴板粘贴添加图片 ===============
async function handlePickImages(): Promise<void> {
  if (isBusy.value) return
  const pickLimit = isEditMode.value ? 1 : remainingSlots.value
  if (pickLimit <= 0) {
    message.warning('已达到本次可插入图片数量上限')
    return
  }
  const seq = ++pickSeq
  picking.value = true
  try {
    const result = await selectForumImages(pickLimit)
    if (!props.show || seq !== pickSeq) {
      const stray = result.files.map((f) => f.previewToken).filter((t): t is string => Boolean(t))
      if (stray.length) void releaseForumLocalPreviews(stray)
      return
    }
    if (result.canceled || !result.files.length) return
    if (isEditMode.value) {
      // 单图二次裁剪模式允许重选替换当前待裁剪图，仅释放先前由本弹窗新选的令牌。
      releaseUncommittedTokens()
      queue.value = []
      decodedImages.clear()
      activeId.value = ''
      appendLocalFiles([result.files[0]], true)
    } else {
      appendLocalFiles(result.files, true)
    }
  } catch (error) {
    if (props.show && seq === pickSeq) {
      message.error(formatErrorMessage(error))
    }
  } finally {
    if (seq === pickSeq) {
      picking.value = false
    }
  }
}

function readFileAsBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => {
      const raw = typeof reader.result === 'string' ? reader.result : ''
      const idx = raw.indexOf(',')
      const encoded = idx >= 0 ? raw.slice(idx + 1).trim() : raw.trim()
      if (!encoded) {
        reject(new Error(`无法读取图片（${file.name || '未命名图片'}）`))
        return
      }
      resolve(encoded)
    }
    reader.onerror = () => reject(new Error(`无法读取图片（${file.name || '未命名图片'}）`))
    reader.readAsDataURL(file)
  })
}

async function importBrowserImageFiles(rawFiles: File[], source: 'drop' | 'paste'): Promise<void> {
  if (!props.show || isBusy.value) return
  const limit = isEditMode.value ? 1 : remainingSlots.value
  if (limit <= 0) {
    message.warning('已达到本次可插入图片数量上限')
    return
  }

  const maxBytes = effectiveMaxImageBytes.value
  const accepted: File[] = []
  let skippedInvalid = 0
  let skippedOversize = 0

  for (const file of rawFiles) {
    const validType = (file.type && SUPPORTED_MIMES.has(file.type.toLowerCase())) || IMAGE_EXT_RE.test(file.name.trim())
    if (!validType || file.size <= 0) {
      skippedInvalid += 1
      continue
    }
    if (file.size > maxBytes) {
      skippedOversize += 1
      continue
    }
    if (accepted.length >= limit) break
    accepted.push(file)
  }

  if (!accepted.length) {
    if (skippedOversize > 0 && skippedInvalid === 0) {
      message.warning(`单张图片不能超过 ${maxImageSizeLabel.value}`)
    } else {
      message.warning(`仅支持${source === 'paste' ? '粘贴' : '拖入'} JPEG、PNG、GIF、WebP 格式图片`)
    }
    return
  }

  const seq = ++pickSeq
  picking.value = true
  try {
    const now = new Date()
    const stamp = `${now.getFullYear()}${String(now.getMonth() + 1).padStart(2, '0')}${String(now.getDate()).padStart(2, '0')}-${String(now.getHours()).padStart(2, '0')}${String(now.getMinutes()).padStart(2, '0')}${String(now.getSeconds()).padStart(2, '0')}`
    const encoded = await Promise.all(
      accepted.map(async (file, index) => {
        const ext = file.type === 'image/jpeg' ? '.jpg' : file.type === 'image/webp' ? '.webp' : file.type === 'image/gif' ? '.gif' : '.png'
        const trimmed = file.name.trim()
        const name = trimmed && !/^(?:image|blob|clipboard)\.[a-z0-9]+$/i.test(trimmed)
          ? trimmed
          : `crop-${stamp}${accepted.length > 1 ? `-${index + 1}` : ''}${ext}`
        return {name, contentBase64: await readFileAsBase64(file)}
      }),
    )
    if (!props.show || seq !== pickSeq) return
    const result = await stageForumDroppedImages(encoded, limit)
    if (!props.show || seq !== pickSeq) {
      const stray = result.files.map((f) => f.previewToken).filter((t): t is string => Boolean(t))
      if (stray.length) void releaseForumLocalPreviews(stray)
      return
    }
    if (isEditMode.value && result.files.length > 0) {
      releaseUncommittedTokens()
      queue.value = []
      decodedImages.clear()
      activeId.value = ''
      appendLocalFiles([result.files[0]], true)
    } else {
      appendLocalFiles(result.files, true)
    }
  } catch (error) {
    if (props.show && seq === pickSeq) {
      message.error(formatErrorMessage(error))
    }
  } finally {
    if (seq === pickSeq) {
      picking.value = false
    }
  }
}

async function processDroppedPayload(payload: ResolvedDroppedFiles): Promise<void> {
  if (!props.show || isBusy.value) return
  const limit = isEditMode.value ? 1 : remainingSlots.value
  if (limit <= 0) {
    message.warning('已达到本次可插入图片数量上限')
    return
  }

  if (payload.paths.length > 0) {
    const validPaths = payload.paths.filter((p) => IMAGE_EXT_RE.test(p.trim())).slice(0, limit)
    if (!validPaths.length) {
      message.warning('仅支持拖入 JPEG、PNG、GIF、WebP 格式图片')
      return
    }
    const seq = ++pickSeq
    picking.value = true
    try {
      const result = await prepareForumDroppedImages(validPaths, limit)
      if (!props.show || seq !== pickSeq) {
        const stray = result.files.map((f) => f.previewToken).filter((t): t is string => Boolean(t))
        if (stray.length) void releaseForumLocalPreviews(stray)
        return
      }
      if (isEditMode.value && result.files.length > 0) {
        releaseUncommittedTokens()
        queue.value = []
        decodedImages.clear()
        activeId.value = ''
        appendLocalFiles([result.files[0]], true)
      } else {
        appendLocalFiles(result.files, true)
      }
    } catch (error) {
      if (props.show && seq === pickSeq) {
        message.error(formatErrorMessage(error))
      }
    } finally {
      if (seq === pickSeq) {
        picking.value = false
      }
    }
    return
  }

  if (payload.files.length > 0) {
    await importBrowserImageFiles(payload.files, 'drop')
  }
}

function handleModalDragEnter(event: DragEvent): void {
  if (!hasDraggedFiles(event) || isBusy.value) return
  event.preventDefault()
  dragDepth += 1
  isDragOver.value = true
}

function handleModalDragOver(event: DragEvent): void {
  if (!hasDraggedFiles(event) || isBusy.value) return
  event.preventDefault()
  if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy'
  isDragOver.value = true
}

function handleModalDragLeave(event: DragEvent): void {
  if (!hasDraggedFiles(event)) return
  const current = event.currentTarget as HTMLElement | null
  const related = event.relatedTarget as Node | null
  if (!related || (current && !current.contains(related))) {
    dragDepth = 0
    isDragOver.value = false
    return
  }
  dragDepth = Math.max(0, dragDepth - 1)
  if (dragDepth === 0) isDragOver.value = false
}

function handleModalDrop(event: DragEvent): void {
  dragDepth = 0
  isDragOver.value = false
  if (!hasDraggedFiles(event) || isBusy.value) return
  event.preventDefault()
  cancelDropClaim?.()
  cancelDropClaim = claimDomFileDrop(event, (payload) => {
    cancelDropClaim = null
    void processDroppedPayload(payload)
  })
}

function handleWindowPaste(event: ClipboardEvent): void {
  if (!props.show || isBusy.value || event.defaultPrevented) return
  const clip = event.clipboardData
  if (!clip) return
  const files: File[] = []
  if (clip.items?.length) {
    for (const item of Array.from(clip.items)) {
      if (item.kind !== 'file') continue
      const f = item.getAsFile()
      if (f) files.push(f)
    }
  } else if (clip.files?.length) {
    files.push(...Array.from(clip.files))
  }
  const imageFiles = files.filter((f) => SUPPORTED_MIMES.has(f.type.toLowerCase()) || IMAGE_EXT_RE.test(f.name.trim()))
  if (!imageFiles.length) return
  event.preventDefault()
  void importBrowserImageFiles(imageFiles, 'paste')
}

// =============== 裁剪导出与确认提交 ===============
function replaceFileExtension(rawName: string, ext: '.png' | '.jpg' | '.webp'): string {
  const trimmed = (rawName || 'image').trim()
  const dotIdx = trimmed.lastIndexOf('.')
  const base = dotIdx > 0 ? trimmed.slice(0, dotIdx) : trimmed
  return `${base || 'image'}${ext}`
}

function encodeCanvasToBoundedPayload(
  canvas: HTMLCanvasElement,
  source: ForumSelectedLocalFile,
  maxBytes: number,
  drawSource: (ctx: CanvasRenderingContext2D, opaqueBg: boolean) => void,
): {name: string; contentBase64: string} | null {
  const mime = (source.contentType || '').toLowerCase()
  const ext = (source.ext || '').toLowerCase()
  const preferJpeg = mime === 'image/jpeg' || ext === '.jpg' || ext === '.jpeg'
  const preferWebp = mime === 'image/webp' || ext === '.webp'

  const tryEncode = (targetMime: 'image/png' | 'image/jpeg' | 'image/webp', quality?: number): string | null => {
    const dataUrl = quality === undefined ? canvas.toDataURL(targetMime) : canvas.toDataURL(targetMime, quality)
    const prefix = `data:${targetMime};base64,`
    if (!dataUrl.startsWith(prefix)) return null
    const base64 = dataUrl.slice(prefix.length)
    const byteLength = Math.floor((base64.length * 3) / 4)
    if (byteLength <= 0 || byteLength > maxBytes) return null
    return base64
  }

  const ctx = canvas.getContext('2d')
  if (!ctx) return null

  if (!preferJpeg) {
    drawSource(ctx, false)
    if (preferWebp) {
      for (const q of [0.94, 0.86, 0.76]) {
        const encoded = tryEncode('image/webp', q)
        if (encoded) return {name: replaceFileExtension(source.name, '.webp'), contentBase64: encoded}
      }
    } else {
      const png = tryEncode('image/png')
      if (png) return {name: replaceFileExtension(source.name, '.png'), contentBase64: png}
      for (const q of [0.92, 0.82]) {
        const webp = tryEncode('image/webp', q)
        if (webp) return {name: replaceFileExtension(source.name, '.webp'), contentBase64: webp}
      }
    }
  }

  // 回退或原始 JPEG 场景：补纯白底避免透明像素在 JPEG 中变黑。
  drawSource(ctx, true)
  for (const q of [0.94, 0.86, 0.78, 0.68, 0.56]) {
    const jpg = tryEncode('image/jpeg', q)
    if (jpg) return {name: replaceFileExtension(source.name, '.jpg'), contentBase64: jpg}
  }
  return null
}

async function exportCroppedQueueItem(item: CropQueueItem): Promise<ForumSelectedLocalFile> {
  const img = decodedImages.get(item.id)
  if (!img) {
    throw new Error(`图片尚未加载完成（${item.sourceFile.name}）`)
  }
  const {w: rotW, h: rotH} = getRotatedSize(item)
  const cropPxX = Math.max(0, Math.min(rotW - 1, Math.round(item.crop.x * rotW)))
  const cropPxY = Math.max(0, Math.min(rotH - 1, Math.round(item.crop.y * rotH)))
  const outW = Math.max(1, Math.min(rotW - cropPxX, Math.round(item.crop.w * rotW)))
  const outH = Math.max(1, Math.min(rotH - cropPxY, Math.round(item.crop.h * rotH)))

  const canvas = document.createElement('canvas')
  canvas.width = outW
  canvas.height = outH

  const drawSource = (ctx: CanvasRenderingContext2D, opaqueBg: boolean): void => {
    ctx.save()
    ctx.setTransform(1, 0, 0, 1, 0, 0)
    if (opaqueBg) {
      ctx.fillStyle = '#ffffff'
      ctx.fillRect(0, 0, outW, outH)
    } else {
      ctx.clearRect(0, 0, outW, outH)
    }
    ctx.imageSmoothingEnabled = true
    ctx.imageSmoothingQuality = 'high'
    ctx.translate(-cropPxX, -cropPxY)
    if (item.rotation === 90) {
      ctx.translate(rotW, 0)
      ctx.rotate(Math.PI / 2)
    } else if (item.rotation === 180) {
      ctx.translate(rotW, rotH)
      ctx.rotate(Math.PI)
    } else if (item.rotation === 270) {
      ctx.translate(0, rotH)
      ctx.rotate(-Math.PI / 2)
    }
    ctx.drawImage(img, 0, 0, item.naturalWidth, item.naturalHeight)
    ctx.restore()
  }

  const encoded = encodeCanvasToBoundedPayload(canvas, item.sourceFile, effectiveMaxImageBytes.value, drawSource)
  if (!encoded) {
    throw new Error(`裁剪后的图片超过 ${maxImageSizeLabel.value} 限制，请适当缩小裁剪范围`)
  }
  const staged = await stageForumDroppedImages([encoded], 1)
  if (!staged.files.length) {
    throw new Error('暂存裁剪图片失败，请重试')
  }
  return staged.files[0]
}

async function handleConfirm(): Promise<void> {
  if (isBusy.value || !queue.value.length) return
  if (queue.value.some((item) => item.loading)) {
    message.info('图片正在解码，请稍候…')
    return
  }
  if (queue.value.some((item) => item.loadFailed)) {
    message.warning('存在无法预览的图片，请先移除后再插入')
    return
  }

  // 二次编辑模式且未做任何裁剪/旋转时直接关闭，不重复替换原槽位。
  if (isEditMode.value && queue.value.length === 1 && !isItemModified(queue.value[0]) && !queue.value[0].ownedToken) {
    emit('update:show', false)
    return
  }

  exporting.value = true
  const createdStagedTokens: string[] = []
  const transferredItemIds = new Set<string>()
  const outputFiles: ForumSelectedLocalFile[] = []

  try {
    for (const item of queue.value) {
      if (!isItemModified(item)) {
        outputFiles.push(item.sourceFile)
        transferredItemIds.add(item.id)
      } else {
        const cropped = await exportCroppedQueueItem(item)
        if (cropped.previewToken) createdStagedTokens.push(cropped.previewToken)
        outputFiles.push(cropped)
      }
    }

    // 所有权移交父级：仅释放被裁剪替换掉的本弹窗自建旧预览令牌。
    releaseUncommittedTokens(transferredItemIds)
    resetModalState(false)
    emit('confirm', outputFiles)
    emit('update:show', false)
  } catch (error) {
    if (createdStagedTokens.length) {
      void releaseForumLocalPreviews(createdStagedTokens)
    }
    message.error(formatErrorMessage(error))
  } finally {
    exporting.value = false
  }
}

// =============== 舞台尺寸监听与弹窗生命周期 ===============
function attachStageObserver(): void {
  stageObserver?.disconnect()
  stageObserver = null
  const host = stageHostRef.value
  if (!host || typeof ResizeObserver === 'undefined') return
  const update = () => {
    if (host.clientWidth > 0 && host.clientHeight > 0) {
      stageBounds.value = {width: host.clientWidth, height: host.clientHeight}
    }
  }
  update()
  stageObserver = new ResizeObserver(update)
  stageObserver.observe(host)
}

watch(stageHostRef, () => {
  attachStageObserver()
})

watch(
  () => [props.show, props.editingFile] as const,
  ([visible, editFile]) => {
    if (!visible) {
      resetModalState(true)
      return
    }
    resetModalState(true)
    if (editFile) {
      appendLocalFiles([editFile], false)
    }
    void nextTick(attachStageObserver)
  },
  {immediate: true},
)

onMounted(() => {
  window.addEventListener('paste', handleWindowPaste)
  disposeWailsDrop = retainWailsFileDrop()
})

onBeforeUnmount(() => {
  window.removeEventListener('paste', handleWindowPaste)
  disposeWailsDrop?.()
  disposeWailsDrop = null
  stageObserver?.disconnect()
  stageObserver = null
  resetModalState(true)
})
</script>

<template>
  <!-- ~ 正文图片选择与自由裁剪指令面板 -->
  <!-- * 说明：承接点击上传、拖入与粘贴图片后的交互式裁剪流程，提供自由/预设比例框选、90° 旋转、多图胶片切换与无损原图直通 -->
  <!-- * 交互：拖动八向手柄裁剪或框内平移；未修改图片直接以原文件插入，修改后自动导出满足体积上限的高质量图片 -->
  <!-- * 依赖：ForumResourcePickerShell、selectForumImages、prepareForumDroppedImages、stageForumDroppedImages -->
  <!-- * 边界：单图二次裁剪模式下取消保留原槽位不变；导出或选图期间锁定弹窗关闭防止预览令牌泄漏 -->
  <ForumResourcePickerShell
    :show="show"
    :title="modalTitle"
    size="wide"
    :close-disabled="picking || exporting"
    @update:show="emit('update:show', $event)"
  >
    <template #icon>
      <Crop v-if="queue.length > 0" :size="15" :stroke-width="1.9" />
      <ImageIcon v-else :size="15" :stroke-width="1.9" />
    </template>

    <template #header-extra>
      <span class="img-spec-pill type-mono">
        <template v-if="isEditMode">单图编辑</template>
        <template v-else>{{ queue.length }} / {{ maxCount }}</template>
      </span>
    </template>

    <!-- 比例预设与旋转命令栏（仅已加载图片时显示） -->
    <template v-if="activeItem" #command>
      <div class="crop-toolbar">
        <div class="crop-ratio-group" role="radiogroup" aria-label="裁剪宽高比">
          <button
            v-for="opt in ASPECT_OPTIONS"
            :key="opt.key"
            type="button"
            role="radio"
            class="crop-ratio-btn"
            :class="{'is-active': activeItem.aspectPreset === opt.key}"
            :aria-checked="activeItem.aspectPreset === opt.key"
            :disabled="isBusy || activeItem.loading || activeItem.loadFailed"
            @click="applyAspectPreset(opt.key)"
          >
            {{ opt.label }}
          </button>
        </div>

        <div class="crop-action-group">
          <n-tooltip placement="bottom">
            <template #trigger>
              <button
                type="button"
                class="rp-command-btn"
                aria-label="向左旋转 90°"
                :disabled="isBusy || activeItem.loading || activeItem.loadFailed"
                @click="rotateActive(-90)"
              >
                <RotateCcw :size="14" :stroke-width="1.9" />
              </button>
            </template>
            左转 90°
          </n-tooltip>

          <n-tooltip placement="bottom">
            <template #trigger>
              <button
                type="button"
                class="rp-command-btn"
                aria-label="向右旋转 90°"
                :disabled="isBusy || activeItem.loading || activeItem.loadFailed"
                @click="rotateActive(90)"
              >
                <RotateCw :size="14" :stroke-width="1.9" />
              </button>
            </template>
            右转 90°
          </n-tooltip>

          <span class="crop-tool-sep" aria-hidden="true" />

          <button
            type="button"
            class="rp-command-btn"
            :disabled="isBusy || !activeModified"
            @click="resetActiveCrop"
          >
            <Undo2 :size="13.5" :stroke-width="1.9" />
            <span>还原全图</span>
          </button>
        </div>
      </div>
    </template>

    <!-- 主体：空选图面 或 交互式裁剪画布 + 多图胶片条 -->
    <div
      class="image-picker-body"
      :class="{'is-drag-over': isDragOver}"
      @dragenter="handleModalDragEnter"
      @dragover="handleModalDragOver"
      @dragleave="handleModalDragLeave"
      @drop="handleModalDrop"
    >
      <!-- 空态选图入口 -->
      <div v-if="!activeItem" class="image-empty-wrap">
        <button
          type="button"
          class="image-pick-surface"
          :class="{'is-over': isDragOver}"
          :disabled="isBusy"
          @click="handlePickImages"
        >
          <span class="pick-icon" aria-hidden="true">
            <ImagePlus :size="24" :stroke-width="1.6" />
          </span>
          <span class="pick-title">
            {{ picking ? '正在读取图片…' : isDragOver ? '松开添加图片至裁剪台' : '选择本地图片，或直接拖入 / Ctrl+V 粘贴' }}
          </span>
          <span class="pick-sub">
            支持 JPEG、PNG、GIF、WebP · 单张不超过 {{ maxImageSizeLabel }} · 选图后可自由裁剪与旋转
          </span>
        </button>
      </div>

      <!-- 交互式裁剪工作台 -->
      <template v-else>
        <div ref="stageHostRef" class="crop-stage-viewport">
          <div v-if="activeItem.loading" class="crop-stage-status">正在读取图片…</div>
          <div v-else-if="activeItem.loadFailed" class="crop-stage-status is-error">
            图片无法预览（{{ activeItem.sourceFile.name }}）
          </div>
          <div
            v-else
            class="crop-image-box"
            :style="{width: `${fittedDisplaySize.w}px`, height: `${fittedDisplaySize.h}px`}"
          >
            <canvas ref="previewCanvasRef" class="crop-preview-canvas" />

            <!-- 裁剪框与八向拖拽手柄 -->
            <div
              class="crop-selection"
              :class="{'is-dragging': Boolean(draggingHandle)}"
              :style="selectionStyle"
              @pointerdown.stop="startCropDrag('move', $event)"
              @pointermove="handleCropPointerMove"
              @pointerup="endCropDrag"
              @pointercancel="endCropDrag"
              @lostpointercapture="endCropDrag"
            >
              <!-- 三分构图参考线 -->
              <span class="crop-grid-v is-1" aria-hidden="true" />
              <span class="crop-grid-v is-2" aria-hidden="true" />
              <span class="crop-grid-h is-1" aria-hidden="true" />
              <span class="crop-grid-h is-2" aria-hidden="true" />

              <!-- 拖拽时实时输出像素尺寸浮标 -->
              <span v-if="draggingHandle" class="crop-size-badge type-mono" aria-hidden="true">
                {{ activeOutputSize.w }} × {{ activeOutputSize.h }}
              </span>

              <!-- 四角手柄 -->
              <span
                class="crop-handle is-corner is-nw"
                @pointerdown.stop="startCropDrag('nw', $event)"
                @pointermove="handleCropPointerMove"
                @pointerup="endCropDrag"
                @pointercancel="endCropDrag"
                @lostpointercapture="endCropDrag"
              />
              <span
                class="crop-handle is-corner is-ne"
                @pointerdown.stop="startCropDrag('ne', $event)"
                @pointermove="handleCropPointerMove"
                @pointerup="endCropDrag"
                @pointercancel="endCropDrag"
                @lostpointercapture="endCropDrag"
              />
              <span
                class="crop-handle is-corner is-sw"
                @pointerdown.stop="startCropDrag('sw', $event)"
                @pointermove="handleCropPointerMove"
                @pointerup="endCropDrag"
                @pointercancel="endCropDrag"
                @lostpointercapture="endCropDrag"
              />
              <span
                class="crop-handle is-corner is-se"
                @pointerdown.stop="startCropDrag('se', $event)"
                @pointermove="handleCropPointerMove"
                @pointerup="endCropDrag"
                @pointercancel="endCropDrag"
                @lostpointercapture="endCropDrag"
              />

              <!-- 四边中点手柄 -->
              <span
                class="crop-handle is-edge is-n"
                @pointerdown.stop="startCropDrag('n', $event)"
                @pointermove="handleCropPointerMove"
                @pointerup="endCropDrag"
                @pointercancel="endCropDrag"
                @lostpointercapture="endCropDrag"
              />
              <span
                class="crop-handle is-edge is-s"
                @pointerdown.stop="startCropDrag('s', $event)"
                @pointermove="handleCropPointerMove"
                @pointerup="endCropDrag"
                @pointercancel="endCropDrag"
                @lostpointercapture="endCropDrag"
              />
              <span
                class="crop-handle is-edge is-w"
                @pointerdown.stop="startCropDrag('w', $event)"
                @pointermove="handleCropPointerMove"
                @pointerup="endCropDrag"
                @pointercancel="endCropDrag"
                @lostpointercapture="endCropDrag"
              />
              <span
                class="crop-handle is-edge is-e"
                @pointerdown.stop="startCropDrag('e', $event)"
                @pointermove="handleCropPointerMove"
                @pointerup="endCropDrag"
                @pointercancel="endCropDrag"
                @lostpointercapture="endCropDrag"
              />
            </div>
          </div>

          <div v-if="isDragOver" class="crop-drop-hint" aria-hidden="true">
            <ImagePlus :size="16" />
            <span>{{ isEditMode ? '松开替换当前待裁剪图片' : '松开追加图片到待裁剪队列' }}</span>
          </div>
        </div>

        <!-- 多图待插入胶片条（非单图二次编辑模式下展示，方便切换裁剪或继续加图） -->
        <div v-if="!isEditMode" class="crop-filmstrip" aria-label="待插入图片队列">
          <div
            v-for="item in queue"
            :key="item.id"
            class="film-item"
            :class="{'is-active': item.id === activeItem.id}"
            @click="activeId = item.id"
          >
            <img :src="item.sourceFile.previewUrl" :alt="item.sourceFile.name" draggable="false" />
            <span v-if="isItemModified(item)" class="film-edited-dot" title="已裁剪或旋转" />
            <button
              type="button"
              class="film-remove-btn"
              title="从队列移除"
              aria-label="从队列移除"
              :disabled="isBusy"
              @click.stop="removeQueueItem(item.id)"
            >
              <X :size="11" :stroke-width="2.2" />
            </button>
          </div>

          <button
            v-if="remainingSlots > 0"
            type="button"
            class="film-add-btn"
            :title="`继续添加图片（还可添加 ${remainingSlots} 张）`"
            aria-label="继续添加图片"
            :disabled="isBusy"
            @click="handlePickImages"
          >
            <Plus :size="16" :stroke-width="1.9" />
          </button>
        </div>
      </template>
    </div>

    <!-- 底部检视条：尺寸、体积与状态 -->
    <template #inspector>
      <div class="rp-inspector">
        <div v-if="activeItem" class="rp-inspector-main">
          <span class="rp-inspector-title type-mono" :title="activeItem.sourceFile.name">
            {{ activeItem.sourceFile.name }}
          </span>
          <span v-if="activeModified" class="rp-micro-tag is-cropped">已裁剪</span>
          <span v-else class="rp-micro-tag">原图</span>
          <template v-if="activeItem.naturalWidth > 0">
            <span class="rp-inspector-muted type-mono">
              {{ activeItem.naturalWidth }}×{{ activeItem.naturalHeight }}
              <template v-if="activeModified">
                → <strong>{{ activeOutputSize.w }}×{{ activeOutputSize.h }}</strong>
              </template>
            </span>
          </template>
          <span v-if="activeItem.sourceFile.size > 0" class="rp-inspector-sep" aria-hidden="true">·</span>
          <span v-if="activeItem.sourceFile.size > 0" class="rp-inspector-muted type-mono">
            {{ formatFileSize(activeItem.sourceFile.size) }}
          </span>
          <template v-if="activeItem.isGif">
            <span class="rp-inspector-sep" aria-hidden="true">·</span>
            <span class="rp-inspector-muted">
              {{ activeModified ? 'GIF 裁剪后将导出静态图' : '保持原图可保留 GIF 动效' }}
            </span>
          </template>
        </div>
        <div v-else class="rp-inspector-main">
          <span class="rp-inspector-metric">格式 <strong class="type-mono">JPEG / PNG / GIF / WebP</strong></span>
          <span class="rp-inspector-sep" aria-hidden="true">·</span>
          <span class="rp-inspector-muted">还可添加 {{ maxCount }} 张，未裁剪图片按原图无损插入</span>
        </div>
      </div>
    </template>

    <template #footer-left>
      <button
        v-if="isEditMode"
        type="button"
        class="rp-footer-action"
        :disabled="isBusy"
        @click="handlePickImages"
      >
        <RefreshCw :size="13" :class="{'rp-spin': picking}" />
        <span>重选图片</span>
      </button>
      <button
        v-else-if="queue.length > 0 && remainingSlots > 0"
        type="button"
        class="rp-footer-action"
        :disabled="isBusy"
        @click="handlePickImages"
      >
        <ImagePlus :size="13.5" />
        <span>继续添加</span>
      </button>
    </template>

    <template #footer-right>
      <n-button size="small" secondary :disabled="picking || exporting" @click="emit('update:show', false)">
        取消
      </n-button>
      <n-button
        v-if="queue.length > 0"
        size="small"
        type="primary"
        :loading="exporting"
        :disabled="picking || disabled"
        @click="handleConfirm"
      >
        {{ confirmButtonLabel }}
      </n-button>
      <n-button
        v-else
        size="small"
        type="primary"
        :loading="picking"
        :disabled="disabled"
        @click="handlePickImages"
      >
        <template #icon><FolderOpen :size="14" /></template>
        选择本地图片
      </n-button>
    </template>
  </ForumResourcePickerShell>
</template>

<style scoped lang="scss">
@use '../../styles/forum-resource-picker';

.img-spec-pill {
  font-size: 11px;
  color: var(--ds-text-muted);
  font-variant-numeric: tabular-nums;
}

// =============== 比例预设与旋转命令栏 ===============
.crop-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-height: 40px;
  padding: 5px 12px 5px 16px;
  border-bottom: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);
  user-select: none;
}

.crop-ratio-group {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  flex-wrap: wrap;
}

.crop-ratio-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 25px;
  padding: 0 9px;
  border: 1px solid transparent;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  transition: background-color 130ms ease, border-color 130ms ease, color 130ms ease;

  &:hover:not(:disabled) {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &.is-active {
    border-color: var(--ds-border-default);
    background: var(--ds-active-bg);
    color: var(--ds-text-primary);
    font-weight: 600;
  }

  &:disabled {
    opacity: 0.42;
    cursor: not-allowed;
  }
}

.crop-action-group {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  flex-shrink: 0;
}

.crop-tool-sep {
  width: 1px;
  height: 14px;
  margin: 0 4px;
  background: var(--ds-border-subtle);
}

// =============== 主体容器与空选图面 ===============
.image-picker-body {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  background: var(--ds-bg-panel-elevated);
}

.image-empty-wrap {
  padding: 16px;
}

.image-pick-surface {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  width: 100%;
  min-height: 248px;
  padding: 24px 20px;
  border: 1px dashed var(--ds-border-default);
  border-radius: 4px;
  background: var(--ds-bg-panel);
  color: var(--ds-text-primary);
  font: inherit;
  cursor: pointer;
  transition: border-color 140ms ease, background-color 140ms ease, color 140ms ease;

  &:hover:not(:disabled),
  &.is-over {
    border-color: var(--ds-brand);
    background: var(--ds-active-bg);

    .pick-icon {
      color: var(--ds-brand);
    }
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

// =============== 暗房裁剪画布视口 ===============
.crop-stage-viewport {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: clamp(270px, 46vh, 396px);
  background: #202125;
  overflow: hidden;
  user-select: none;
  touch-action: none;
}

:root[data-theme='dark'] .crop-stage-viewport {
  background: #070b14;
}

.crop-stage-status {
  font-size: 12.5px;
  color: rgb(235 238 248 / 0.72);

  &.is-error {
    color: var(--ds-error);
  }
}

.crop-image-box {
  position: relative;
  flex-shrink: 0;
  // 细棋盘底纹，便于透明 PNG 裁剪时分辨透明边界。
  background-color: #2a2c32;
  background-image:
    linear-gradient(45deg, rgb(255 255 255 / 0.05) 25%, transparent 25%),
    linear-gradient(-45deg, rgb(255 255 255 / 0.05) 25%, transparent 25%),
    linear-gradient(45deg, transparent 75%, rgb(255 255 255 / 0.05) 75%),
    linear-gradient(-45deg, transparent 75%, rgb(255 255 255 / 0.05) 75%);
  background-size: 16px 16px;
  background-position: 0 0, 0 8px, 8px -8px, -8px 0;
}

.crop-preview-canvas {
  display: block;
  width: 100%;
  height: 100%;
  pointer-events: none;
}

// =============== 裁剪选区与八向手柄 ===============
.crop-selection {
  position: absolute;
  box-sizing: border-box;
  border: 1px solid rgb(255 255 255 / 0.92);
  box-shadow: 0 0 0 9999px rgb(0 0 0 / 0.58);
  cursor: move;

  &.is-dragging {
    .crop-grid-v,
    .crop-grid-h {
      opacity: 0.56;
    }
  }
}

.crop-grid-v,
.crop-grid-h {
  position: absolute;
  pointer-events: none;
  background: rgb(255 255 255 / 0.75);
  opacity: 0.24;
  transition: opacity 140ms ease;
}

.crop-grid-v {
  top: 0;
  bottom: 0;
  width: 1px;

  &.is-1 { left: 33.3333%; }
  &.is-2 { left: 66.6667%; }
}

.crop-grid-h {
  left: 0;
  right: 0;
  height: 1px;

  &.is-1 { top: 33.3333%; }
  &.is-2 { top: 66.6667%; }
}

.crop-size-badge {
  position: absolute;
  left: 6px;
  top: 6px;
  z-index: 3;
  padding: 2px 6px;
  border-radius: 3px;
  background: rgb(6 10 18 / 0.76);
  color: #f4f6fb;
  font-size: 11px;
  line-height: 1.3;
  pointer-events: none;
  white-space: nowrap;
}

.crop-handle {
  position: absolute;
  z-index: 4;

  // 扩大隐形命中区，兼顾精致观感与精准抓握。
  &.is-corner {
    width: 18px;
    height: 18px;

    &::after {
      content: '';
      position: absolute;
      width: 11px;
      height: 11px;
      border-color: #ffffff;
      border-style: solid;
      filter: drop-shadow(0 1px 2px rgb(0 0 0 / 0.55));
    }
  }

  &.is-nw {
    left: -9px;
    top: -9px;
    cursor: nwse-resize;

    &::after {
      left: 7px;
      top: 7px;
      border-width: 2.5px 0 0 2.5px;
    }
  }

  &.is-ne {
    right: -9px;
    top: -9px;
    cursor: nesw-resize;

    &::after {
      right: 7px;
      top: 7px;
      border-width: 2.5px 2.5px 0 0;
    }
  }

  &.is-sw {
    left: -9px;
    bottom: -9px;
    cursor: nesw-resize;

    &::after {
      left: 7px;
      bottom: 7px;
      border-width: 0 0 2.5px 2.5px;
    }
  }

  &.is-se {
    right: -9px;
    bottom: -9px;
    cursor: nwse-resize;

    &::after {
      right: 7px;
      bottom: 7px;
      border-width: 0 2.5px 2.5px 0;
    }
  }

  &.is-edge {
    &::after {
      content: '';
      position: absolute;
      border-radius: 2px;
      background: #ffffff;
      box-shadow: 0 1px 2px rgb(0 0 0 / 0.55);
    }
  }

  &.is-n,
  &.is-s {
    left: 50%;
    width: 28px;
    height: 14px;
    transform: translateX(-50%);
    cursor: ns-resize;

    &::after {
      left: 5px;
      right: 5px;
      height: 2.5px;
    }
  }

  &.is-n {
    top: -7px;
    &::after { top: 5.5px; }
  }

  &.is-s {
    bottom: -7px;
    &::after { bottom: 5.5px; }
  }

  &.is-w,
  &.is-e {
    top: 50%;
    width: 14px;
    height: 28px;
    transform: translateY(-50%);
    cursor: ew-resize;

    &::after {
      top: 5px;
      bottom: 5px;
      width: 2.5px;
    }
  }

  &.is-w {
    left: -7px;
    &::after { left: 5.5px; }
  }

  &.is-e {
    right: -7px;
    &::after { right: 5.5px; }
  }
}

.crop-drop-hint {
  position: absolute;
  inset: 10px;
  z-index: 8;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  border-radius: 4px;
  border: 1.5px dashed rgb(255 255 255 / 0.72);
  background: rgb(10 14 24 / 0.72);
  color: #f4f6fb;
  font-size: 13px;
  font-weight: 500;
  backdrop-filter: blur(4px);
  pointer-events: none;
}

// =============== 多图待裁剪胶片条 ===============
.crop-filmstrip {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 14px;
  border-top: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
  overflow-x: auto;
  scrollbar-width: thin;
}

.film-item {
  position: relative;
  width: 48px;
  height: 48px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel-elevated);
  overflow: hidden;
  cursor: pointer;
  flex-shrink: 0;
  transition: border-color 140ms ease, box-shadow 140ms ease;

  img {
    display: block;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  &.is-active {
    border-color: var(--ds-brand);
    box-shadow: 0 0 0 1px var(--ds-brand);
  }

  &:hover .film-remove-btn {
    opacity: 1;
  }
}

.film-edited-dot {
  position: absolute;
  left: 3px;
  bottom: 3px;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--ds-brand);
  box-shadow: 0 0 0 1.5px rgb(0 0 0 / 0.6);
}

.film-remove-btn {
  position: absolute;
  top: 2px;
  right: 2px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  padding: 0;
  border: none;
  border-radius: 3px;
  background: rgb(10 14 24 / 0.78);
  color: #fff;
  cursor: pointer;
  opacity: 0;
  transition: opacity 130ms ease, background-color 130ms ease;

  &:hover {
    background: rgb(210 52 64 / 0.92);
  }
}

.film-add-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 48px;
  height: 48px;
  padding: 0;
  border: 1px dashed var(--ds-border-default);
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  flex-shrink: 0;
  transition: border-color 140ms ease, color 140ms ease, background-color 140ms ease;

  &:hover:not(:disabled) {
    border-color: var(--ds-brand);
    background: var(--ds-hover-bg);
    color: var(--ds-brand);
  }

  &:disabled {
    opacity: 0.4;
    cursor: not-allowed;
  }
}

.rp-micro-tag.is-cropped {
  border-color: var(--ds-border-strong);
  color: var(--ds-text-primary);
  font-weight: 600;
}

.rp-inspector-muted strong {
  color: var(--ds-text-primary);
  font-weight: 600;
}
</style>
