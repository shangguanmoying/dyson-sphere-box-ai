import {useMessage} from 'naive-ui'
import {computed, onActivated, onBeforeUnmount, onDeactivated, onMounted, ref} from 'vue'
import {prepareForumDroppedImages, releaseForumLocalPreviews, stageForumDroppedImages} from '../../services/forum'
import {
  claimDomFileDrop,
  hasDraggedFiles,
  retainWailsFileDrop,
  type ResolvedDroppedFiles,
} from '../../services/wails-file-drop'
import type {ForumSelectedLocalFile} from '../../types/forum'
import {formatErrorMessage} from '../../utils/format'
import {formatForumByteLimit, forumLimits} from './useForumLimits'

// =============== 论坛编辑器图片拖入与粘贴组合式逻辑 ===============
// 说明：统一承接发帖工作台与回复输入框的外部图片拖入与剪贴板粘贴交互、拖放高亮状态防闪烁、
//       Wails 真实路径优先校验、无路径及剪贴板二进制的统一暂存、非标准位图转 PNG，以及格式/体积/配额边界提示。
// 边界：仅响应外部文件拖放与纯图片粘贴，绝不拦截 TipTap 内部拖拽或 Excel/Word 富文本与 Markdown 表格粘贴；
//       失活/卸载时自动清理未决认领并释放中途完成的游离预览令牌。

const IMAGE_EXTENSION_RE = /\.(?:jpe?g|png|gif|webp)$/i
const CONVERTIBLE_IMAGE_EXTENSION_RE = /\.(?:bmp|dib|avif|ico|tiff?)$/i
const GENERIC_CLIPBOARD_IMAGE_NAME_RE = /^(?:image|blob|clipboard|pasted)(?:\.[a-z0-9]+)?$/i
const HTML_IMG_TAG_RE = /<img\b/i
const HTML_DATA_URI_IMG_RE = /<img\b[^>]*\bsrc\s*=\s*(?:"(data:image\/(?:jpeg|jpg|png|gif|webp);base64,[^"]+)"|'(data:image\/(?:jpeg|jpg|png|gif|webp);base64,[^']+)')/gi
const SUPPORTED_IMAGE_MIMES = new Set(['image/jpeg', 'image/png', 'image/gif', 'image/webp'])

const MIME_EXTENSION_MAP: Record<string, string> = {
  'image/jpeg': '.jpg',
  'image/jpg': '.jpg',
  'image/png': '.png',
  'image/gif': '.gif',
  'image/webp': '.webp',
}

export interface ForumImageInsertTarget {
  /** 可视化编辑器（TipTap）插入起点；缺省时按当前选区插入 */
  readonly pos?: number | null
  /** 可视化编辑器选区终点；文本选区替换时大于 pos，单点插入时等于 pos 或省略 */
  readonly to?: number | null
  /** Markdown 源码模式选区范围 */
  readonly sourceRange?: {start: number; end: number} | null
}

export interface UseForumImageDropOptions {
  /** 当前是否允许接收图片拖入与粘贴（禁用、提交中、纯文本模式、裁剪封面或弹窗打开时返回 false） */
  readonly enabled: () => boolean
  /** 返回当前剩余可绑定的空闲槽位列表（例如 ['image2', 'image3']） */
  readonly getFreeSlots: () => string[]
  /** 当前编辑器允许的最大图片总数（按服务端配置动态生效） */
  readonly getMaxImages: () => number
  /** 可选：当前单张图片体积上限（字节），缺省时读取全局动态限制配置 */
  readonly getMaxImageBytes?: () => number
  /** 校验通过后回调，负责写入 bindings.images 并向正文插入资源块节点 */
  readonly onInsertFiles: (files: ForumSelectedLocalFile[], target?: ForumImageInsertTarget | null) => void
  /** 可选：判断当前事件是否位于子级专属区域（如帖子封面区），命中时主动让出避免冲突 */
  readonly shouldIgnoreTarget?: (target: EventTarget | null) => boolean
  /** 可选：根据松手坐标计算编辑器正文插入位置 */
  readonly resolveDropPos?: (clientX: number, clientY: number) => number | null
}

interface ClipboardImageInspection {
  intercept: boolean
  files: File[]
}

function isSupportedImagePath(path: string): boolean {
  return IMAGE_EXTENSION_RE.test(path.trim())
}

function isSupportedImageFile(file: File): boolean {
  if (file.type && SUPPORTED_IMAGE_MIMES.has(file.type.toLowerCase())) {
    return true
  }
  return IMAGE_EXTENSION_RE.test(file.name.trim())
}

function isConvertibleImageFile(file: File): boolean {
  const mime = file.type.toLowerCase()
  if (mime.startsWith('image/') && mime !== 'image/svg+xml' && !SUPPORTED_IMAGE_MIMES.has(mime)) {
    return true
  }
  return CONVERTIBLE_IMAGE_EXTENSION_RE.test(file.name.trim())
}

function isImageLikeFile(file: File): boolean {
  return isSupportedImageFile(file) || isConvertibleImageFile(file)
}

function padTwo(value: number): string {
  return String(value).padStart(2, '0')
}

function formatPasteTimestamp(now: Date): string {
  return [
    now.getFullYear(),
    padTwo(now.getMonth() + 1),
    padTwo(now.getDate()),
    '-',
    padTwo(now.getHours()),
    padTwo(now.getMinutes()),
    padTwo(now.getSeconds()),
  ].join('')
}

function resolveImageExtension(file: File): string {
  const mimeExt = MIME_EXTENSION_MAP[file.type.toLowerCase()]
  if (mimeExt) return mimeExt
  const match = file.name.trim().match(IMAGE_EXTENSION_RE)
  if (match) return match[0].toLowerCase() === '.jpeg' ? '.jpg' : match[0].toLowerCase()
  return '.png'
}

// 为剪贴板匿名截图生成可读、可区分的文件名；从资源管理器复制的具名文件保留原文件名。
function buildImportFileName(
  file: File,
  source: 'drop' | 'paste',
  batchIndex: number,
  batchTotal: number,
  now: Date,
): string {
  const trimmed = file.name.trim()
  if (source === 'paste' && (!trimmed || GENERIC_CLIPBOARD_IMAGE_NAME_RE.test(trimmed))) {
    const suffix = batchTotal > 1 ? `-${batchIndex + 1}` : ''
    return `paste-${formatPasteTimestamp(now)}${suffix}${resolveImageExtension(file)}`
  }
  return trimmed || `image${resolveImageExtension(file)}`
}

function replaceExtensionWithPng(rawName: string): string {
  const trimmed = rawName.trim()
  if (!trimmed) return 'image.png'
  const dotIndex = trimmed.lastIndexOf('.')
  if (dotIndex > 0) {
    return `${trimmed.slice(0, dotIndex)}.png`
  }
  return `${trimmed}.png`
}

// 将浏览器可解码的非标准位图（如 Windows 画图 / 历史工具复制的 BMP）转换为标准 PNG。
async function convertImageFileToPng(file: File): Promise<File | null> {
  if (typeof document === 'undefined') return null
  let bitmap: ImageBitmap | null = null
  let objectUrl = ''
  try {
    let width = 0
    let height = 0
    let drawSource: CanvasImageSource | null = null

    if (typeof createImageBitmap === 'function') {
      bitmap = await createImageBitmap(file)
      width = bitmap.width
      height = bitmap.height
      drawSource = bitmap
    } else {
      objectUrl = URL.createObjectURL(file)
      const img = await new Promise<HTMLImageElement>((resolve, reject) => {
        const element = new Image()
        element.onload = () => resolve(element)
        element.onerror = () => reject(new Error('decode failed'))
        element.src = objectUrl
      })
      width = img.naturalWidth
      height = img.naturalHeight
      drawSource = img
    }

    if (!drawSource || width <= 0 || height <= 0) return null
    const canvas = document.createElement('canvas')
    canvas.width = width
    canvas.height = height
    const ctx = canvas.getContext('2d')
    if (!ctx) return null
    ctx.drawImage(drawSource, 0, 0)

    const blob = await new Promise<Blob | null>((resolve) => {
      canvas.toBlob((output) => resolve(output), 'image/png')
    })
    if (!blob || blob.size <= 0) return null
    return new File([blob], replaceExtensionWithPng(file.name), {type: 'image/png'})
  } catch {
    return null
  } finally {
    bitmap?.close()
    if (objectUrl) URL.revokeObjectURL(objectUrl)
  }
}

function extractVisibleTextFromHtml(html: string): string {
  if (!html) return ''
  return html
    .replace(/<!--[\s\S]*?-->/g, '')
    .replace(/<(?:style|script|head|title)\b[^>]*>[\s\S]*?<\/(?:style|script|head|title)>/gi, '')
    .replace(/<[^>]+>/g, ' ')
    .replace(/&nbsp;|&#160;/gi, ' ')
    .trim()
}

function isTrivialImagePlainText(plainText: string, files: File[], html: string): boolean {
  if (!plainText || /[\r\n]/.test(plainText)) return false
  const lower = plainText.toLowerCase()
  if (files.some((file) => file.name && file.name.trim().toLowerCase() === lower)) {
    return true
  }
  if (/^(?:file:\/\/\/|[a-z]:[\\/])/i.test(plainText) && (IMAGE_EXTENSION_RE.test(plainText) || CONVERTIBLE_IMAGE_EXTENSION_RE.test(plainText))) {
    return true
  }
  if (/^https?:\/\/\S+$/i.test(plainText) && HTML_IMG_TAG_RE.test(html)) {
    return true
  }
  return false
}

function decodeDataUriToFile(dataUri: string, index: number): File | null {
  const match = dataUri.match(/^data:(image\/(?:jpeg|jpg|png|gif|webp));base64,([A-Za-z0-9+/=\s]+)$/i)
  if (!match) return null
  const rawMime = match[1].toLowerCase()
  const mime = rawMime === 'image/jpg' ? 'image/jpeg' : rawMime
  const encoded = match[2].replace(/\s+/g, '')
  if (!encoded) return null
  try {
    const binary = atob(encoded)
    const bytes = new Uint8Array(binary.length)
    for (let i = 0; i < binary.length; i++) {
      bytes[i] = binary.charCodeAt(i)
    }
    const ext = MIME_EXTENSION_MAP[mime] ?? '.png'
    return new File([bytes], `image${index > 0 ? `-${index + 1}` : ''}${ext}`, {type: mime})
  } catch {
    return null
  }
}

function extractDataUriImagesFromHtml(html: string, limit: number): File[] {
  if (!html || !HTML_IMG_TAG_RE.test(html)) return []
  const files: File[] = []
  HTML_DATA_URI_IMG_RE.lastIndex = 0
  let match: RegExpExecArray | null = null
  while ((match = HTML_DATA_URI_IMG_RE.exec(html)) !== null && files.length < limit) {
    const uri = match[1] || match[2] || ''
    const file = decodeDataUriToFile(uri, files.length)
    if (file) files.push(file)
  }
  return files
}

function extractClipboardFiles(clipboardData: DataTransfer, html: string): File[] {
  const files: File[] = []
  if (clipboardData.items && clipboardData.items.length > 0) {
    for (const item of Array.from(clipboardData.items)) {
      if (item.kind !== 'file') continue
      const file = item.getAsFile()
      if (file) files.push(file)
    }
  }
  if (files.length === 0 && clipboardData.files && clipboardData.files.length > 0) {
    files.push(...Array.from(clipboardData.files))
  }
  // 微信/QQ 等桌面端复制单图时会同时写入 CF_HDROP 原文件、CF_DIB（Chromium 暴露为 image.png）与 <img> HTML；
  // 命中该组合时保留具名原文件并去除合成位图副本，避免粘贴一张图出现两份（同时保留动态 GIF）。
  if (files.length === 2 && HTML_IMG_TAG_RE.test(html)) {
    const isSyntheticClipboardPng = (file: File) => (
      file.name.trim().toLowerCase() === 'image.png'
      && file.type.toLowerCase() === 'image/png'
    )
    const namedImages = files.filter((file) => isImageLikeFile(file) && !isSyntheticClipboardPng(file))
    const syntheticPngs = files.filter(isSyntheticClipboardPng)
    if (namedImages.length === 1 && syntheticPngs.length === 1) {
      return namedImages
    }
  }
  return files
}

// 判定本次粘贴是否应由图片导入管线接管：
// - 截图、资源管理器复制图片/文件、浏览器与聊天软件「复制图片」均由本管线接管；
// - Excel / WPS / Word 复制表格或富文本时常附带预览 PNG，存在实质正文文本时主动放行给正常文本/表格粘贴。
function inspectClipboardForImagePaste(clipboardData: DataTransfer | null, maxCount: number): ClipboardImageInspection {
  if (!clipboardData) return {intercept: false, files: []}
  const plainText = (clipboardData.getData('text/plain') || '').trim()
  const html = (clipboardData.getData('text/html') || '').trim()
  const visibleHtmlText = extractVisibleTextFromHtml(html)
  const files = extractClipboardFiles(clipboardData, html)

  if (files.length === 0) {
    if (!plainText && !visibleHtmlText && html) {
      const dataUriFiles = extractDataUriImagesFromHtml(html, Math.max(1, maxCount))
      if (dataUriFiles.length > 0) {
        return {intercept: true, files: dataUriFiles}
      }
    }
    return {intercept: false, files: []}
  }

  if (!plainText && !visibleHtmlText) {
    return {intercept: true, files}
  }

  if (files.some(isImageLikeFile) && !visibleHtmlText && isTrivialImagePlainText(plainText, files, html)) {
    return {intercept: true, files}
  }

  return {intercept: false, files: []}
}

function readFileAsBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => {
      const raw = typeof reader.result === 'string' ? reader.result : ''
      const commaIndex = raw.indexOf(',')
      const encoded = commaIndex >= 0 ? raw.slice(commaIndex + 1).trim() : raw.trim()
      if (!encoded) {
        reject(new Error(`无法读取图片（${file.name || '未命名图片'}）`))
        return
      }
      resolve(encoded)
    }
    reader.onerror = () => {
      reject(new Error(`无法读取图片（${file.name || '未命名图片'}）`))
    }
    reader.readAsDataURL(file)
  })
}

export function useForumImageDrop(options: UseForumImageDropOptions) {
  const message = useMessage()
  const isDragOver = ref(false)
  const isImporting = ref(false)
  const remainingSlots = computed(() => options.getFreeSlots().length)
  const isLimitReached = computed(() => remainingSlots.value <= 0)

  let dragDepth = 0
  let inactive = false
  let disposeRuntimeBridge: (() => void) | null = null
  let cancelPendingClaim: (() => void) | null = null

  function resetDragState(): void {
    dragDepth = 0
    isDragOver.value = false
  }

  function resolveMaxImageBytes(): number {
    return options.getMaxImageBytes?.() ?? forumLimits.value.files.maxImageBytes
  }

  function reportPartialSkip(
    insertedCount: number,
    skippedNonImages: number,
    skippedOversize: number,
    overflowCount: number,
  ): void {
    const parts: string[] = []
    if (skippedNonImages > 0) parts.push(`忽略 ${skippedNonImages} 个非图片文件`)
    if (skippedOversize > 0) parts.push(`跳过 ${skippedOversize} 张超过 ${formatForumByteLimit(resolveMaxImageBytes())} 的图片`)
    if (overflowCount > 0) parts.push(`${overflowCount} 张超出上限（最多 ${options.getMaxImages()} 张）`)
    if (!parts.length) return
    message.warning(`已插入 ${insertedCount} 张图片，${parts.join('，')}`)
  }

  function releaseLeakedPreviews(files: ForumSelectedLocalFile[]): void {
    const tokens = files.map((file) => file.previewToken).filter((token): token is string => Boolean(token))
    if (tokens.length) {
      void releaseForumLocalPreviews(tokens)
    }
  }

  async function importBrowserFiles(
    rawFiles: File[],
    source: 'drop' | 'paste',
    target: ForumImageInsertTarget | null,
  ): Promise<void> {
    if (inactive || !options.enabled() || !rawFiles.length) return
    if (isImporting.value) {
      if (source === 'paste') {
        message.info('正在导入上一批图片，请稍候…')
      }
      return
    }
    const freeSlots = options.getFreeSlots()
    if (!freeSlots.length) {
      message.warning(`最多只能插入 ${options.getMaxImages()} 张图片`)
      return
    }

    const actionVerb = source === 'paste' ? '粘贴' : '拖入'
    isImporting.value = true
    try {
      const maxImageBytes = resolveMaxImageBytes()
      const maxImageLabel = formatForumByteLimit(maxImageBytes)
      const acceptedFiles: File[] = []
      let skippedNonImages = 0
      let skippedOversize = 0
      let overflowCount = 0

      for (const file of rawFiles) {
        if (isSupportedImageFile(file)) {
          if (file.size <= 0) {
            skippedNonImages += 1
            continue
          }
          if (file.size > maxImageBytes) {
            skippedOversize += 1
            continue
          }
          if (acceptedFiles.length >= freeSlots.length) {
            overflowCount += 1
            continue
          }
          acceptedFiles.push(file)
          continue
        }

        if (isConvertibleImageFile(file)) {
          if (file.size <= 0) {
            skippedNonImages += 1
            continue
          }
          if (file.size > maxImageBytes * 4) {
            skippedOversize += 1
            continue
          }
          if (acceptedFiles.length >= freeSlots.length) {
            overflowCount += 1
            continue
          }
          const converted = await convertImageFileToPng(file)
          if (inactive) return
          if (!converted) {
            skippedNonImages += 1
            continue
          }
          if (converted.size <= 0 || converted.size > maxImageBytes) {
            skippedOversize += 1
            continue
          }
          acceptedFiles.push(converted)
          continue
        }

        skippedNonImages += 1
      }

      if (!acceptedFiles.length) {
        if (skippedOversize > 0 && skippedNonImages === 0) {
          message.warning(`单张图片不能超过 ${maxImageLabel}`)
        } else if (skippedOversize > 0) {
          message.warning(`${actionVerb}的图片超出 ${maxImageLabel} 上限或包含不支持的文件格式`)
        } else {
          message.warning(`正文仅支持${actionVerb} JPEG、PNG、GIF、WebP 格式的图片`)
        }
        return
      }

      const now = new Date()
      const encoded = await Promise.all(
        acceptedFiles.map(async (file, index) => ({
          name: buildImportFileName(file, source, index, acceptedFiles.length, now),
          contentBase64: await readFileAsBase64(file),
        })),
      )
      if (inactive) return

      const result = await stageForumDroppedImages(encoded, freeSlots.length)
      if (inactive) {
        releaseLeakedPreviews(result.files)
        return
      }
      if (!result.files.length) return
      options.onInsertFiles(result.files, target)
      reportPartialSkip(result.files.length, skippedNonImages, skippedOversize, overflowCount)
    } catch (error) {
      message.error(formatErrorMessage(error))
    } finally {
      isImporting.value = false
    }
  }

  async function processDroppedPayload(payload: ResolvedDroppedFiles, dropPos: number | null): Promise<void> {
    if (inactive || !options.enabled() || isImporting.value) return
    const target: ForumImageInsertTarget | null = dropPos !== null ? {pos: dropPos} : null

    // 优先走 Wails 原生解析的本机真实路径：零拷贝且与本地草稿箱无缝兼容。
    if (payload.paths.length > 0) {
      const freeSlots = options.getFreeSlots()
      if (!freeSlots.length) {
        message.warning(`最多只能插入 ${options.getMaxImages()} 张图片`)
        return
      }
      isImporting.value = true
      try {
        const imagePaths = payload.paths.filter(isSupportedImagePath)
        const skippedNonImages = payload.paths.length - imagePaths.length
        if (!imagePaths.length) {
          message.warning('正文仅支持拖入 JPEG、PNG、GIF、WebP 格式的图片')
          return
        }
        const acceptedPaths = imagePaths.slice(0, freeSlots.length)
        const overflowCount = imagePaths.length - acceptedPaths.length
        const result = await prepareForumDroppedImages(acceptedPaths, freeSlots.length)
        if (inactive) {
          releaseLeakedPreviews(result.files)
          return
        }
        if (!result.files.length) return
        options.onInsertFiles(result.files, target)
        reportPartialSkip(result.files.length, skippedNonImages, 0, overflowCount)
      } catch (error) {
        message.error(formatErrorMessage(error))
      } finally {
        isImporting.value = false
      }
      return
    }

    // 回退通道：拖入来源为浏览器内存图片或非桌面运行时，读取二进制交由 Go 校验暂存。
    if (payload.files.length > 0) {
      await importBrowserFiles(payload.files, 'drop', target)
    }
  }

  function handlePaste(event: ClipboardEvent, target?: ForumImageInsertTarget | null): boolean {
    if (inactive || event.defaultPrevented || !options.enabled()) return false
    if (options.shouldIgnoreTarget?.(event.target)) return false
    const inspection = inspectClipboardForImagePaste(event.clipboardData, options.getMaxImages())
    if (!inspection.intercept) return false
    event.preventDefault()
    void importBrowserFiles(inspection.files, 'paste', target ?? null)
    return true
  }

  function handleDragEnter(event: DragEvent): void {
    if (!options.enabled() || !hasDraggedFiles(event)) return
    if (options.shouldIgnoreTarget?.(event.target)) {
      resetDragState()
      return
    }
    event.preventDefault()
    dragDepth += 1
    isDragOver.value = true
  }

  function handleDragOver(event: DragEvent): void {
    if (!options.enabled() || !hasDraggedFiles(event)) return
    if (options.shouldIgnoreTarget?.(event.target)) {
      resetDragState()
      return
    }
    event.preventDefault()
    if (event.dataTransfer) {
      event.dataTransfer.dropEffect = 'copy'
    }
    isDragOver.value = true
  }

  function handleDragLeave(event: DragEvent): void {
    if (!hasDraggedFiles(event)) return
    if (options.shouldIgnoreTarget?.(event.target)) {
      resetDragState()
      return
    }
    const current = event.currentTarget as HTMLElement | null
    const related = event.relatedTarget as Node | null
    if (!related || (current && !current.contains(related))) {
      resetDragState()
      return
    }
    dragDepth = Math.max(0, dragDepth - 1)
    if (dragDepth === 0) {
      isDragOver.value = false
    }
  }

  function handleDrop(event: DragEvent): void {
    resetDragState()
    if (!hasDraggedFiles(event)) return
    if (options.shouldIgnoreTarget?.(event.target)) return
    event.preventDefault()
    if (!options.enabled() || isImporting.value) return

    const dropPos = options.resolveDropPos?.(event.clientX, event.clientY) ?? null
    cancelPendingClaim?.()
    cancelPendingClaim = claimDomFileDrop(event, (payload) => {
      cancelPendingClaim = null
      void processDroppedPayload(payload, dropPos)
    })
  }

  onMounted(() => {
    inactive = false
    disposeRuntimeBridge = retainWailsFileDrop()
    window.addEventListener('dragend', resetDragState)
    window.addEventListener('blur', resetDragState)
  })

  onActivated(() => {
    inactive = false
  })

  onDeactivated(() => {
    inactive = true
    resetDragState()
    cancelPendingClaim?.()
    cancelPendingClaim = null
  })

  onBeforeUnmount(() => {
    inactive = true
    resetDragState()
    cancelPendingClaim?.()
    cancelPendingClaim = null
    window.removeEventListener('dragend', resetDragState)
    window.removeEventListener('blur', resetDragState)
    disposeRuntimeBridge?.()
    disposeRuntimeBridge = null
  })

  return {
    isDragOver,
    isImporting,
    remainingSlots,
    isLimitReached,
    handleDragEnter,
    handleDragOver,
    handleDragLeave,
    handleDrop,
    handlePaste,
    resetDragState,
  }
}
