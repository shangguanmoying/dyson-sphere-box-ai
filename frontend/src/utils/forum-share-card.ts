import appIconUrl from '../assets/images/appicon.png'
import {defaultAvatarUrl} from '../pages/services/account'
import {createQrCodeMatrix} from './qrcode'

// =============== 论坛帖子分享卡片（编辑刊物风海报）渲染器 ===============
// 说明：以 2× 高清 Canvas 2D 直接绘制全出血编辑海报（纸墨 / 深空双版），采用「留白纸面正文 + 曜石黑品牌底栏」对比构图，
//       融合官方盒子图标的曜石黑、钛银环与戴森金配色语言，预览直接复用实时 Canvas，仅在复制/保存时按需编码并缓存 PNG。
// 使用：由 ForumShareModal 并行预热静态资源与封面头像后调用，支持先绘正文底版再局部补绘短码与二维码、以及慢头像无阻塞热替换。
// 边界：远端头像/封面仅在同源或允许匿名跨域时绘制，跨域受限时安全回退内置资源并短时负缓存；二维码按整数物理像素严格对齐绘制。

export type ShareCardTheme = 'paper' | 'cosmos'

export interface ShareCardRect {
  readonly x: number
  readonly y: number
  readonly width: number
  readonly height: number
}

export interface ForumShareCardInput {
  readonly postId: number
  readonly title: string
  readonly categoryName: string
  readonly categoryCode?: string
  readonly isFeatured?: boolean
  readonly authorName: string
  readonly authorTitle?: string
  readonly authorAvatarUrl?: string
  readonly createdAtText: string
  readonly excerpt: string
  readonly replyCount: number
  readonly resourceLabels: readonly string[]
  readonly coverUrl?: string
  readonly shareUrl?: string
  readonly shareCode?: string
}

export interface RenderShareCardOptions {
  /** 远端头像超过首屏等待阈值后延迟就绪时的回调，调用方可原地局部补绘头像。 */
  readonly onAvatarReady?: (avatar: HTMLImageElement) => void
}

export interface RenderedShareCard {
  readonly canvas: HTMLCanvasElement
  readonly width: number
  readonly height: number
  readonly theme: ShareCardTheme
  readonly hasCover: boolean
  readonly hasShareInfo: boolean
  readonly qrRect: ShareCardRect
  readonly codeRect: ShareCardRect
  readonly avatarRect: ShareCardRect
  readonly footerY: number
  readonly replyCount: number
}

interface PosterPalette {
  readonly bodyBg: string
  readonly textPrimary: string
  readonly textBody: string
  readonly textMuted: string
  readonly accentRule: string
  readonly hairline: string
  readonly featuredInk: string
  readonly avatarRing: string
  readonly footerBg: string
  readonly footerSeam: string
  readonly footerTitle: string
  readonly footerSub: string
  readonly footerCode: string
  readonly footerMuted: string
  readonly qrPlateBorder: string
  readonly outerBorder: string
}

interface CachedCanvasExports {
  blobPromise?: Promise<Blob>
  base64Promise?: Promise<string>
}

const FONT_UI = '"Source Han Sans SC", "Microsoft YaHei", "PingFang SC", sans-serif'
const FONT_MONO = '"JetBrains Mono", "Source Han Sans SC", monospace'

export const SHARE_CARD_WIDTH = 380
export const SHARE_CARD_COVER_HEIGHT = 204
export const SHARE_CARD_FOOTER_HEIGHT = 116
export const SHARE_CARD_QR_SIZE = 78
export const SHARE_CARD_RADIUS = 8

const POSTER_W = SHARE_CARD_WIDTH
const POSTER_DPR = 2
const POSTER_RADIUS = SHARE_CARD_RADIUS
const PAD_X = 28
const CONTENT_W = POSTER_W - PAD_X * 2
const COVER_H = SHARE_CARD_COVER_HEIGHT
const FOOTER_H = SHARE_CARD_FOOTER_HEIGHT
const QR_PLATE_SIZE = SHARE_CARD_QR_SIZE

const DYNAMIC_IMAGE_CACHE_LIMIT = 24
const FAILED_URL_CACHE_LIMIT = 48
const FAILED_URL_TTL_MS = 60_000
const QR_CACHE_LIMIT = 24
const COVER_TIMEOUT_MS = 3000
const AVATAR_TIMEOUT_MS = 2500
const AVATAR_FIRST_PAINT_WAIT_MS = 280
const FONT_READY_WAIT_MS = 250

const PALETTES: Record<ShareCardTheme, PosterPalette> = {
  paper: {
    bodyBg: '#FAFAF8',
    textPrimary: '#14161A',
    textBody: '#3E424A',
    textMuted: '#8B909B',
    accentRule: '#14161A',
    hairline: '#E4E5E9',
    featuredInk: '#B57B27',
    avatarRing: 'rgba(20, 22, 26, 0.12)',
    footerBg: '#11141B',
    footerSeam: '#E3A455',
    footerTitle: '#F4F6FA',
    footerSub: '#9EA8BA',
    footerCode: '#E3A455',
    footerMuted: '#838FA4',
    qrPlateBorder: 'rgba(255, 255, 255, 0.14)',
    outerBorder: 'rgba(20, 22, 26, 0.08)',
  },
  cosmos: {
    bodyBg: '#0D1422',
    textPrimary: '#F0F3FA',
    textBody: '#B3C0D4',
    textMuted: '#6E7F9B',
    accentRule: '#4CC2FF',
    hairline: '#1C2B45',
    featuredInk: '#F0BA63',
    avatarRing: 'rgba(255, 255, 255, 0.14)',
    footerBg: '#070B13',
    footerSeam: '#4CC2FF',
    footerTitle: '#EEF2FA',
    footerSub: '#92A3BE',
    footerCode: '#6AD0FF',
    footerMuted: '#7789A8',
    qrPlateBorder: 'rgba(76, 194, 255, 0.22)',
    outerBorder: 'rgba(140, 170, 230, 0.16)',
  },
}

// =============== 模块级轻量缓存（静态图标 / 动态图 / 负缓存 / QR 矩阵 / 导出结果） ===============
// 说明：复用已解码图片与二维码矩阵，避免重开弹窗、切换日夜主题或重复点击复制/保存时产生无谓的解码与 PNG 压缩开销。
// 边界：动态图片缓存与负缓存均设有严格上限，并在切换账号会话时由 clearShareCardAssetCache 统一清空。
const staticImageCache = new Map<string, HTMLImageElement>()
const dynamicImageCache = new Map<string, HTMLImageElement>()
const failedUrlCache = new Map<string, number>()
const inflightImageLoads = new Map<string, Promise<HTMLImageElement | null>>()
const qrMatrixCache = new Map<string, number[][]>()
const canvasExportCache = new WeakMap<HTMLCanvasElement, CachedCanvasExports>()

let fontsSettled = false
let fontsReadyPromise: Promise<void> | null = null
let sharedMeasureCtx: CanvasRenderingContext2D | null = null

function touchLru<K, V>(map: Map<K, V>, key: K, value: V, limit: number): void {
  if (map.has(key)) map.delete(key)
  map.set(key, value)
  while (map.size > limit) {
    const oldest = map.keys().next().value
    if (oldest === undefined) break
    map.delete(oldest)
  }
}

function getLru<K, V>(map: Map<K, V>, key: K): V | undefined {
  const value = map.get(key)
  if (value === undefined) return undefined
  map.delete(key)
  map.set(key, value)
  return value
}

function isStaticAssetUrl(url: string): boolean {
  return url === appIconUrl || url === defaultAvatarUrl
}

function getCachedImageSync(url: string | undefined): HTMLImageElement | null {
  const src = (url || '').trim()
  if (!src) return null
  return staticImageCache.get(src) ?? getLru(dynamicImageCache, src) ?? null
}

function isRecentlyFailed(src: string): boolean {
  const expiresAt = failedUrlCache.get(src)
  if (expiresAt === undefined) return false
  if (Date.now() < expiresAt) return true
  failedUrlCache.delete(src)
  return false
}

function markFailedUrl(src: string): void {
  if (isStaticAssetUrl(src)) return
  touchLru(failedUrlCache, src, Date.now() + FAILED_URL_TTL_MS, FAILED_URL_CACHE_LIMIT)
}

function getMeasureContext(): CanvasRenderingContext2D {
  if (!sharedMeasureCtx) {
    const canvas = document.createElement('canvas')
    const ctx = canvas.getContext('2d')
    if (!ctx) {
      throw new Error('当前环境无法创建分享卡片画布')
    }
    sharedMeasureCtx = ctx
  }
  return sharedMeasureCtx
}

/** 清理会话相关的动态图片与失败负缓存（静态应用图标与默认头像保留）。 */
export function clearShareCardAssetCache(): void {
  dynamicImageCache.clear()
  failedUrlCache.clear()
  qrMatrixCache.clear()
}

// =============== 正文摘录清洗 ===============
// 说明：剥离 Markdown 标记、资源槽位与表情短码，保留纯净可读的摘录句子。
// 边界：若正文仅重复标题或仅有附件无文字，返回空串，由版式优雅省略摘录段。
export function extractShareCardExcerpt(body: string, fallbackExcerpt = '', title = ''): string {
  const source = (body || fallbackExcerpt || '').trim()
  if (!source) return ''
  const cleaned = source
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/\[\[resource:[^\]]+\]\]/g, ' ')
    .replace(/\[\[mention:\d+\|([^\]]+)\]\]/g, '@$1')
    .replace(/\[\[emoji:[a-z][a-z0-9_-]{0,23}:[a-z][a-z0-9_-]{0,31}\]\]/g, '[表情]')
    .replace(/!\[[^\]]*\]\([^)]*\)/g, ' ')
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/^#{1,6}\s+/gm, '')
    .replace(/^>\s?/gm, '')
    .replace(/^[-*+]\s+/gm, '')
    .replace(/^\d+\.\s+/gm, '')
    .replace(/[*_~`]+/g, '')
    .replace(/\r?\n+/g, ' ')
    .replace(/\s{2,}/g, ' ')
    .trim()

  if (!cleaned) return ''
  const normalizedTitle = title.trim()
  if (normalizedTitle && cleaned === normalizedTitle) return ''
  return cleaned
}

// =============== 安全图片加载与预热 ===============
function isSameOriginUrl(url: string): boolean {
  if (!url) return false
  if (url.startsWith('/') || url.startsWith('./') || url.startsWith('../') || url.startsWith('data:') || url.startsWith('blob:')) {
    return true
  }
  try {
    return new URL(url, window.location.href).origin === window.location.origin
  } catch {
    return false
  }
}

function loadSafeImage(url: string | undefined, timeoutMs = COVER_TIMEOUT_MS): Promise<HTMLImageElement | null> {
  const src = (url || '').trim()
  if (!src) return Promise.resolve(null)

  const cached = getCachedImageSync(src)
  if (cached) return Promise.resolve(cached)
  if (isRecentlyFailed(src)) return Promise.resolve(null)

  const inflight = inflightImageLoads.get(src)
  if (inflight) return inflight

  const task = new Promise<HTMLImageElement | null>((resolve) => {
    const img = new Image()
    img.decoding = 'async'
    let settled = false
    const finish = (result: HTMLImageElement | null) => {
      if (settled) return
      settled = true
      window.clearTimeout(timer)
      if (result) {
        failedUrlCache.delete(src)
        if (isStaticAssetUrl(src)) {
          staticImageCache.set(src, result)
        } else {
          touchLru(dynamicImageCache, src, result, DYNAMIC_IMAGE_CACHE_LIMIT)
        }
      } else {
        markFailedUrl(src)
      }
      resolve(result)
    }

    const timer = window.setTimeout(() => finish(null), timeoutMs)
    if (!isSameOriginUrl(src)) {
      img.crossOrigin = 'anonymous'
    }
    img.onload = () => {
      if (img.naturalWidth <= 0 || img.naturalHeight <= 0) {
        finish(null)
        return
      }
      if (typeof img.decode === 'function') {
        void img.decode().catch(() => undefined).finally(() => finish(img))
      } else {
        finish(img)
      }
    }
    img.onerror = () => finish(null)
    img.src = src
  }).finally(() => {
    inflightImageLoads.delete(src)
  })

  inflightImageLoads.set(src, task)
  return task
}

/** 预热本地打包的盒子图标与默认头像，避免首次打开分享弹窗时产生额外解码耗时。 */
export function warmShareCardStaticAssets(): void {
  void loadSafeImage(appIconUrl, COVER_TIMEOUT_MS)
  void loadSafeImage(defaultAvatarUrl, COVER_TIMEOUT_MS)
}

/** 打开分享弹窗时与短链请求并行预加载封面和作者头像，消除串行等待。 */
export function preloadShareCardAssets(coverUrl?: string, authorAvatarUrl?: string): void {
  warmShareCardStaticAssets()
  if (coverUrl) {
    void loadSafeImage(coverUrl, COVER_TIMEOUT_MS)
  }
  if (authorAvatarUrl && authorAvatarUrl !== defaultAvatarUrl) {
    void loadSafeImage(authorAvatarUrl, AVATAR_TIMEOUT_MS)
  }
}

async function ensureFontsReady(): Promise<void> {
  if (fontsSettled || typeof document === 'undefined' || !document.fonts) {
    fontsSettled = true
    return
  }
  try {
    if (document.fonts.check(`700 20px ${FONT_UI}`) && document.fonts.check(`400 14px ${FONT_UI}`)) {
      fontsSettled = true
      return
    }
  } catch {
    // 某些环境不支持 fonts.check 时回退 fonts.ready
  }
  if (!fontsReadyPromise) {
    fontsReadyPromise = Promise.race([
      document.fonts.ready.then(() => {
        fontsSettled = true
      }),
      new Promise<void>((resolve) => window.setTimeout(resolve, FONT_READY_WAIT_MS)),
    ]).catch(() => undefined).finally(() => {
      fontsReadyPromise = null
    })
  }
  await fontsReadyPromise
}

function getCachedQrMatrix(shareUrl: string): number[][] | null {
  const cached = getLru(qrMatrixCache, shareUrl)
  if (cached) return cached
  try {
    const matrix = createQrCodeMatrix(shareUrl)
    touchLru(qrMatrixCache, shareUrl, matrix, QR_CACHE_LIMIT)
    return matrix
  } catch {
    return null
  }
}

// =============== 排版测量与绘图基元 ===============
function wrapLines(
  ctx: CanvasRenderingContext2D,
  text: string,
  maxWidth: number,
  maxLines: number,
): string[] {
  const chars = Array.from(text.trim())
  if (!chars.length || maxLines <= 0) return []
  const lines: string[] = []
  let current = ''

  for (let i = 0; i < chars.length; i++) {
    const ch = chars[i]
    const candidate = current + ch
    if (ctx.measureText(candidate).width <= maxWidth) {
      current = candidate
      continue
    }
    if (!current) {
      lines.push(ch)
      if (lines.length >= maxLines) break
      continue
    }
    if (lines.length === maxLines - 1) {
      let clipped = current.trimEnd()
      while (clipped.length > 1 && ctx.measureText(`${clipped}…`).width > maxWidth) {
        clipped = Array.from(clipped).slice(0, -1).join('')
      }
      lines.push(`${clipped}…`)
      return lines
    }
    lines.push(current.trimEnd())
    current = ch === ' ' ? '' : ch
  }

  if (current.trim() && lines.length < maxLines) {
    lines.push(current.trimEnd())
  }
  return lines
}

function truncateLine(ctx: CanvasRenderingContext2D, text: string, maxWidth: number): string {
  const trimmed = text.trim()
  if (!trimmed || ctx.measureText(trimmed).width <= maxWidth) return trimmed
  const chars = Array.from(trimmed)
  let acc = ''
  for (const ch of chars) {
    if (ctx.measureText(`${acc}${ch}…`).width > maxWidth) break
    acc += ch
  }
  return `${acc}…`
}

function roundedRectPath(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  w: number,
  h: number,
  r: number,
): void {
  ctx.beginPath()
  ctx.moveTo(x + r, y)
  ctx.lineTo(x + w - r, y)
  ctx.quadraticCurveTo(x + w, y, x + w, y + r)
  ctx.lineTo(x + w, y + h - r)
  ctx.quadraticCurveTo(x + w, y + h, x + w - r, y + h)
  ctx.lineTo(x + r, y + h)
  ctx.quadraticCurveTo(x, y + h, x, y + h - r)
  ctx.lineTo(x, y + r)
  ctx.quadraticCurveTo(x, y, x + r, y)
  ctx.closePath()
}

function drawCoverCrop(
  ctx: CanvasRenderingContext2D,
  img: HTMLImageElement,
  x: number,
  y: number,
  w: number,
  h: number,
): void {
  const scale = Math.max(w / img.naturalWidth, h / img.naturalHeight)
  const drawW = img.naturalWidth * scale
  const drawH = img.naturalHeight * scale
  ctx.drawImage(img, x + (w - drawW) / 2, y + (h - drawH) / 2, drawW, drawH)
}

function drawCircularAvatar(
  ctx: CanvasRenderingContext2D,
  img: HTMLImageElement,
  x: number,
  y: number,
  size: number,
  ringColor: string,
): void {
  const cx = x + size / 2
  const cy = y + size / 2
  const r = size / 2
  ctx.save()
  ctx.beginPath()
  ctx.arc(cx, cy, r, 0, Math.PI * 2)
  ctx.closePath()
  ctx.clip()
  drawCoverCrop(ctx, img, x, y, size, size)
  ctx.restore()

  ctx.save()
  ctx.beginPath()
  ctx.arc(cx, cy, r - 0.5, 0, Math.PI * 2)
  ctx.strokeStyle = ringColor
  ctx.lineWidth = 1
  ctx.stroke()
  ctx.restore()
}

function drawAppIconMark(
  ctx: CanvasRenderingContext2D,
  img: HTMLImageElement,
  x: number,
  y: number,
  size: number,
): void {
  ctx.save()
  roundedRectPath(ctx, x, y, size, size, 7)
  ctx.clip()
  drawCoverCrop(ctx, img, x, y, size, size)
  ctx.restore()
}

// 在两段同行文字之间绘制左右对称的间隔中点，返回下一段文本的起点 X 坐标。
function drawInlineDot(
  ctx: CanvasRenderingContext2D,
  x: number,
  midY: number,
  color: string,
  gap = 7,
): number {
  ctx.save()
  ctx.fillStyle = color
  ctx.beginPath()
  ctx.arc(x + gap, midY, 1.35, 0, Math.PI * 2)
  ctx.fill()
  ctx.restore()
  return x + gap * 2
}

function drawQrCodePlate(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  size: number,
  shareUrl: string | undefined,
  borderColor: string,
): void {
  ctx.save()
  roundedRectPath(ctx, x, y, size, size, 5)
  ctx.fillStyle = shareUrl ? '#FFFFFF' : 'rgba(255, 255, 255, 0.1)'
  ctx.fill()
  ctx.strokeStyle = borderColor
  ctx.lineWidth = 1
  ctx.stroke()

  if (!shareUrl) {
    ctx.restore()
    return
  }

  const matrix = getCachedQrMatrix(shareUrl)
  if (!matrix) {
    ctx.fillStyle = '#6B707C'
    ctx.font = `500 10px ${FONT_UI}`
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    ctx.fillText('请复制短链', x + size / 2, y + size / 2)
    ctx.restore()
    return
  }

  // 在 2× 物理像素上按整数倍率落点，保证任意设备扫码锐利无糊边，保留 ≥ 4 模块白底静区。
  const modules = matrix.length
  const physicalPlate = size * POSTER_DPR
  const physicalCell = Math.max(1, Math.floor(physicalPlate / (modules + 8)))
  const physicalCode = physicalCell * modules
  const physicalOffset = Math.floor((physicalPlate - physicalCode) / 2)

  ctx.setTransform(1, 0, 0, 1, 0, 0)
  ctx.fillStyle = '#11141B'
  const originX = Math.round(x * POSTER_DPR) + physicalOffset
  const originY = Math.round(y * POSTER_DPR) + physicalOffset
  for (let row = 0; row < modules; row++) {
    const line = matrix[row]
    for (let col = 0; col < modules; col++) {
      if (line[col]) {
        ctx.fillRect(
          originX + col * physicalCell,
          originY + row * physicalCell,
          physicalCell,
          physicalCell,
        )
      }
    }
  }
  ctx.restore()
}

function drawFooterMetaLine(
  ctx: CanvasRenderingContext2D,
  palette: PosterPalette,
  metaMidY: number,
  leftMaxW: number,
  shareCode: string | undefined,
  replyCount: number,
): void {
  if (!shareCode) return
  ctx.save()
  ctx.textBaseline = 'middle'
  ctx.textAlign = 'left'
  ctx.font = `500 11px ${FONT_MONO}`
  ctx.fillStyle = palette.footerCode
  const codeText = `/${shareCode}`
  ctx.fillText(codeText, PAD_X, metaMidY)

  const codeEndX = PAD_X + ctx.measureText(codeText).width
  const replyText = `${replyCount} 条回复`
  if (codeEndX + 54 < PAD_X + leftMaxW) {
    const replyX = drawInlineDot(ctx, codeEndX, metaMidY, palette.footerMuted, 8)
    ctx.font = `400 11px ${FONT_UI}`
    ctx.fillStyle = palette.footerMuted
    ctx.fillText(truncateLine(ctx, replyText, PAD_X + leftMaxW - replyX), replyX, metaMidY)
  }
  ctx.restore()
}

function formatEditorialDate(raw: string): string {
  return (raw || '').replace(/\//g, '.')
}

async function resolveAvatarForFirstPaint(
  rawUrl: string | undefined,
  onAvatarReady?: (avatar: HTMLImageElement) => void,
): Promise<HTMLImageElement | null> {
  const src = (rawUrl || '').trim()
  if (!src || src === defaultAvatarUrl) {
    return loadSafeImage(defaultAvatarUrl, COVER_TIMEOUT_MS)
  }

  const cached = getCachedImageSync(src)
  if (cached) return cached

  if (isRecentlyFailed(src)) {
    return loadSafeImage(defaultAvatarUrl, COVER_TIMEOUT_MS)
  }

  const remoteTask = loadSafeImage(src, AVATAR_TIMEOUT_MS)
  const raced = await Promise.race<HTMLImageElement | null | 'pending'>([
    remoteTask,
    new Promise<'pending'>((resolve) => window.setTimeout(() => resolve('pending'), AVATAR_FIRST_PAINT_WAIT_MS)),
  ])

  if (raced !== 'pending') {
    return raced ?? loadSafeImage(defaultAvatarUrl, COVER_TIMEOUT_MS)
  }

  // 远端头像超过首屏预算：先用本地默认头像完成绘制，待远端成功后再局部补绘，杜绝 4.5s 阻塞。
  if (onAvatarReady) {
    void remoteTask.then((lateAvatar) => {
      if (lateAvatar) onAvatarReady(lateAvatar)
    })
  }
  return loadSafeImage(defaultAvatarUrl, COVER_TIMEOUT_MS)
}

// =============== 主海报绘制流程 ===============
// 逻辑流：1. 并行就绪字体与图片（远端慢头像限流不阻塞）=> 2. 预计算标题与摘录精确折行确定海报总高 =>
//         3. 绘制全出血纸面/深空正文与封面 => 4. 绘制曜石黑品牌底栏、官方盒子图标与二维码（支持缺短链时先绘占位框再局部补绘）。
export async function renderForumShareCard(
  input: ForumShareCardInput,
  theme: ShareCardTheme,
  options: RenderShareCardOptions = {},
): Promise<RenderedShareCard> {
  const [, coverImg, avatarImg, appIconImg] = await Promise.all([
    ensureFontsReady(),
    input.coverUrl ? loadSafeImage(input.coverUrl, COVER_TIMEOUT_MS) : Promise.resolve(null),
    resolveAvatarForFirstPaint(input.authorAvatarUrl, options.onAvatarReady),
    loadSafeImage(appIconUrl, COVER_TIMEOUT_MS),
  ])

  const palette = PALETTES[theme]
  const hasCover = Boolean(coverImg)
  const measureCtx = getMeasureContext()

  // 短标题用更沉稳大气的刊物字号，长标题自动收紧保持视觉平衡。
  const cleanTitle = (input.title || '无标题帖子').trim()
  const titleCharLen = Array.from(cleanTitle).length
  const titleSize = titleCharLen <= 12 ? 25 : 21
  const titleLineHeight = titleCharLen <= 12 ? 34 : 30
  const titleFont = `700 ${titleSize}px ${FONT_UI}`
  measureCtx.font = titleFont
  const titleLines = wrapLines(measureCtx, cleanTitle, CONTENT_W, 3)

  const excerptFont = `400 14px ${FONT_UI}`
  const excerptLineHeight = 24
  measureCtx.font = excerptFont
  const excerptLines = input.excerpt
    ? wrapLines(measureCtx, input.excerpt, CONTENT_W, hasCover ? 4 : 5)
    : []

  // 动态纵高：无封面时保持充裕呼吸留白，拒绝局促堆叠。
  const bodyTopStart = hasCover ? COVER_H : 0
  const folioTopPad = hasCover ? 22 : 28
  const folioRowH = 18
  const ruleGap = hasCover ? 14 : 16
  const titleTopGap = hasCover ? 18 : 24
  const titleBlockH = Math.max(1, titleLines.length) * titleLineHeight
  const excerptGap = excerptLines.length > 0 ? 16 : 0
  const excerptBlockH = excerptLines.length > 0 ? excerptLines.length * excerptLineHeight : 0
  const authorTopGap = excerptLines.length > 0 ? 24 : 26
  const authorRowH = 26
  const bodyBottomPad = 28

  const bodySectionH =
    bodyTopStart
    + folioTopPad
    + folioRowH
    + ruleGap
    + 1
    + titleTopGap
    + titleBlockH
    + excerptGap
    + excerptBlockH
    + authorTopGap
    + authorRowH
    + bodyBottomPad

  const totalH = bodySectionH + FOOTER_H

  const canvas = document.createElement('canvas')
  canvas.width = POSTER_W * POSTER_DPR
  canvas.height = totalH * POSTER_DPR
  const ctx = canvas.getContext('2d')
  if (!ctx) {
    throw new Error('当前环境无法初始化分享卡片绘制上下文')
  }
  ctx.scale(POSTER_DPR, POSTER_DPR)

  // 圆角裁切：使预览、复制与导出的 PNG 均带有透明圆角，与弹窗展示 1:1 一致。
  ctx.save()
  roundedRectPath(ctx, 0, 0, POSTER_W, totalH, POSTER_RADIUS)
  ctx.clip()

  // 1. 全出血主纸面 / 深空底色
  ctx.fillStyle = palette.bodyBg
  ctx.fillRect(0, 0, POSTER_W, bodySectionH)

  // 2. 顶部封面（无封面时保持纯净留白纸面）
  if (coverImg) {
    ctx.save()
    ctx.beginPath()
    ctx.rect(0, 0, POSTER_W, COVER_H)
    ctx.clip()
    drawCoverCrop(ctx, coverImg, 0, 0, POSTER_W, COVER_H)
    ctx.restore()

    // 封面底端极细边界线
    ctx.fillStyle = palette.hairline
    ctx.fillRect(0, COVER_H - 1, POSTER_W, 1)
  }

  // 3. 顶部刊物眉题行（分类 · 精华 · 资源类型）—— 留白克制，无右上角杂饰
  let y = bodyTopStart + folioTopPad
  const folioMidY = y + folioRowH / 2
  let fx = PAD_X
  const folioMaxX = POSTER_W - PAD_X

  const catText = input.categoryName || '社区讨论'
  ctx.font = `700 12px ${FONT_UI}`
  ctx.fillStyle = palette.textPrimary
  ctx.textBaseline = 'middle'
  ctx.fillText(catText, fx, folioMidY)
  fx += ctx.measureText(catText).width

  if (input.isFeatured && fx + 44 < folioMaxX) {
    fx = drawInlineDot(ctx, fx, folioMidY, palette.textMuted, 8)
    ctx.font = `600 11.5px ${FONT_UI}`
    ctx.fillStyle = palette.featuredInk
    ctx.fillText('精华', fx, folioMidY)
    fx += ctx.measureText('精华').width
  }

  if (input.resourceLabels.length > 0 && fx + 44 < folioMaxX) {
    fx = drawInlineDot(ctx, fx, folioMidY, palette.textMuted, 8)
    const cleanedKinds = input.resourceLabels
      .map((item) => item.replace(/^含/, ''))
      .slice(0, 3)
      .join(' / ')
    ctx.font = `400 11.5px ${FONT_UI}`
    ctx.fillStyle = palette.textMuted
    ctx.fillText(truncateLine(ctx, cleanedKinds, folioMaxX - fx), fx, folioMidY)
  }

  // 4. 刊物主分隔线（左侧 28px 强调短段 + 通栏发丝线）
  y += folioRowH + ruleGap
  ctx.fillStyle = palette.hairline
  ctx.fillRect(PAD_X, y, CONTENT_W, 1)
  ctx.fillStyle = palette.accentRule
  ctx.fillRect(PAD_X, y - 0.5, 28, 2)

  // 5. 标题区
  y += 1 + titleTopGap
  ctx.font = titleFont
  ctx.fillStyle = palette.textPrimary
  ctx.textBaseline = 'top'
  titleLines.forEach((line, idx) => {
    ctx.fillText(line, PAD_X, y + idx * titleLineHeight)
  })
  y += titleBlockH

  // 6. 正文摘录（干净无框、舒展行距）
  if (excerptLines.length > 0) {
    y += excerptGap
    ctx.font = excerptFont
    ctx.fillStyle = palette.textBody
    ctx.textBaseline = 'top'
    excerptLines.forEach((line, idx) => {
      ctx.fillText(line, PAD_X, y + idx * excerptLineHeight)
    })
    y += excerptBlockH
  }

  // 7. 作者署名与日期（克制无胶囊，右对齐等宽日期）
  y += authorTopGap
  const authorMidY = y + authorRowH / 2
  const avatarRect: ShareCardRect = {
    x: PAD_X,
    y: authorMidY - 12,
    width: 24,
    height: 24,
  }
  let ax = PAD_X
  if (avatarImg) {
    drawCircularAvatar(ctx, avatarImg, avatarRect.x, avatarRect.y, avatarRect.width, palette.avatarRing)
    ax += 32
  }

  const dateStr = formatEditorialDate(input.createdAtText)
  ctx.font = `400 11px ${FONT_MONO}`
  const dateW = dateStr ? ctx.measureText(dateStr).width + 12 : 0
  const authorRightLimit = POSTER_W - PAD_X - dateW

  ctx.font = `600 12.5px ${FONT_UI}`
  const authorTitle = (input.authorTitle || '').trim()
  const reserveTitleW = authorTitle ? Math.min(92, ctx.measureText(authorTitle).width + 14) : 0
  const authorNameText = truncateLine(ctx, input.authorName || '社区成员', Math.max(64, authorRightLimit - ax - reserveTitleW))
  ctx.fillStyle = palette.textPrimary
  ctx.textBaseline = 'middle'
  ctx.fillText(authorNameText, ax, authorMidY)
  ax += ctx.measureText(authorNameText).width

  if (authorTitle && ax + 24 < authorRightLimit) {
    ax = drawInlineDot(ctx, ax, authorMidY, palette.textMuted, 8)
    ctx.font = `400 11.5px ${FONT_UI}`
    ctx.fillStyle = palette.textMuted
    ctx.fillText(truncateLine(ctx, authorTitle, authorRightLimit - ax), ax, authorMidY)
  }

  if (dateStr) {
    ctx.font = `400 11px ${FONT_MONO}`
    ctx.fillStyle = palette.textMuted
    ctx.textAlign = 'right'
    ctx.fillText(dateStr, POSTER_W - PAD_X, authorMidY)
    ctx.textAlign = 'left'
  }

  // 8. 底部曜石黑品牌底栏（与官方 appicon.png 曜石底色无缝融合）
  const footerY = bodySectionH
  ctx.fillStyle = palette.footerBg
  ctx.fillRect(0, footerY, POSTER_W, FOOTER_H)

  // 底栏顶部 2px 品牌识别短线（纸墨版取自图标戴森金，深空版取自主题天青）
  ctx.fillStyle = palette.footerSeam
  ctx.fillRect(PAD_X, footerY, 32, 2)

  // 右侧高对比度白底二维码（未返回短链时先绘占位底板，短链就绪后原地局部补绘）
  const qrX = POSTER_W - PAD_X - QR_PLATE_SIZE
  const qrY = footerY + Math.round((FOOTER_H - QR_PLATE_SIZE) / 2)
  const shareUrl = (input.shareUrl || '').trim()
  const shareCode = (input.shareCode || '').trim()
  const hasShareInfo = Boolean(shareUrl && shareCode)
  drawQrCodePlate(ctx, qrX, qrY, QR_PLATE_SIZE, hasShareInfo ? shareUrl : undefined, palette.qrPlateBorder)

  // 左侧：官方盒子 ICON（仅在底栏出现一次，不重复）+ 品牌名 + 引导与短码
  const leftMaxW = qrX - PAD_X - 18
  const iconSize = 30
  const brandRowY = qrY + 4

  if (appIconImg) {
    drawAppIconMark(ctx, appIconImg, PAD_X, brandRowY, iconSize)
  }

  const brandTextX = PAD_X + (appIconImg ? iconSize + 10 : 0)
  ctx.textBaseline = 'top'
  ctx.font = `700 14px ${FONT_UI}`
  ctx.fillStyle = palette.footerTitle
  ctx.fillText('戴森球盒子', brandTextX, brandRowY + 1)

  ctx.font = `400 11px ${FONT_UI}`
  ctx.fillStyle = palette.footerSub
  ctx.fillText('社区分享 · 扫码阅读全文', brandTextX, brandRowY + 19)

  // 底行：短码与回复数（纯等宽排版，左右对称间距）
  const metaMidY = qrY + QR_PLATE_SIZE - 8
  if (hasShareInfo) {
    drawFooterMetaLine(ctx, palette, metaMidY, leftMaxW, shareCode, input.replyCount)
  }

  ctx.restore()

  // 9. 细微圆角外描边：确保浅色纸墨卡片粘贴到白底聊天窗口时圆角轮廓依然清晰利落。
  ctx.save()
  roundedRectPath(ctx, 0.5, 0.5, POSTER_W - 1, totalH - 1, POSTER_RADIUS - 0.5)
  ctx.strokeStyle = palette.outerBorder
  ctx.lineWidth = 1
  ctx.stroke()
  ctx.restore()

  return {
    canvas,
    width: POSTER_W,
    height: totalH,
    theme,
    hasCover,
    hasShareInfo,
    qrRect: {x: qrX, y: qrY, width: QR_PLATE_SIZE, height: QR_PLATE_SIZE},
    codeRect: {x: PAD_X, y: metaMidY - 6, width: Math.min(136, leftMaxW), height: 12},
    avatarRect,
    footerY,
    replyCount: input.replyCount,
  }
}

// =============== 原地局部补绘（短链就绪 / 慢头像热替换） ===============
// 说明：避免整张海报重绘与封面重裁切，仅覆写对应像素区域并同步失效已缓存的 PNG 导出结果。

/** 在已绘制的底版海报上原地补绘规范短码与锐利二维码，耗时 < 1ms。 */
export function patchShareCardFooterShare(
  card: RenderedShareCard,
  shareUrl: string,
  shareCode: string,
): RenderedShareCard {
  const ctx = card.canvas.getContext('2d')
  if (!ctx) return card
  const palette = PALETTES[card.theme]
  const {qrRect} = card
  const leftMaxW = qrRect.x - PAD_X - 18
  const metaMidY = qrRect.y + qrRect.height - 8

  ctx.save()
  ctx.setTransform(POSTER_DPR, 0, 0, POSTER_DPR, 0, 0)
  ctx.fillStyle = palette.footerBg
  ctx.fillRect(qrRect.x - 1, qrRect.y - 1, qrRect.width + 2, qrRect.height + 2)
  ctx.fillRect(PAD_X - 1, metaMidY - 11, leftMaxW + 2, 22)
  drawQrCodePlate(ctx, qrRect.x, qrRect.y, qrRect.width, shareUrl, palette.qrPlateBorder)
  drawFooterMetaLine(ctx, palette, metaMidY, leftMaxW, shareCode, card.replyCount)
  ctx.restore()

  canvasExportCache.delete(card.canvas)
  return {
    ...card,
    hasShareInfo: Boolean(shareUrl.trim() && shareCode.trim()),
  }
}

/** 远端作者头像延迟到达后原地补绘 24×24 圆形头像，避免重绘整张海报。 */
export function patchShareCardAvatar(card: RenderedShareCard, avatarImg: HTMLImageElement): void {
  const ctx = card.canvas.getContext('2d')
  if (!ctx) return
  const palette = PALETTES[card.theme]
  const {avatarRect} = card

  ctx.save()
  ctx.setTransform(POSTER_DPR, 0, 0, POSTER_DPR, 0, 0)
  ctx.fillStyle = palette.bodyBg
  ctx.fillRect(avatarRect.x - 1, avatarRect.y - 1, avatarRect.width + 2, avatarRect.height + 2)
  drawCircularAvatar(ctx, avatarImg, avatarRect.x, avatarRect.y, avatarRect.width, palette.avatarRing)
  ctx.restore()

  canvasExportCache.delete(card.canvas)
}

// =============== 按需 PNG 导出与结果缓存 ===============
// 说明：预览阶段直接渲染 Canvas 零编码开销；仅在点击「复制图片」或「保存图片」时异步编码并缓存结果，重复操作毫秒响应。

/** 将已渲染的分享卡片 Canvas 异步导出为 PNG Blob（同画布结果复用），用于一键写入剪贴板。 */
export function shareCardCanvasToBlob(canvas: HTMLCanvasElement): Promise<Blob> {
  const entry = canvasExportCache.get(canvas) ?? {}
  if (entry.blobPromise) return entry.blobPromise

  const promise = new Promise<Blob>((resolve, reject) => {
    canvas.toBlob((blob) => {
      if (blob) resolve(blob)
      else reject(new Error('生成分享卡片图片失败，请重试'))
    }, 'image/png')
  }).catch((err) => {
    const current = canvasExportCache.get(canvas)
    if (current?.blobPromise === promise) {
      delete current.blobPromise
    }
    throw err
  })

  entry.blobPromise = promise
  canvasExportCache.set(canvas, entry)
  return promise
}

/** 将已渲染的分享卡片 Canvas 异步导出为纯 PNG Base64 字符串（复用已编码 Blob，避免阻塞主线程），供 Go 保存对话框写盘。 */
export function shareCardCanvasToBase64(canvas: HTMLCanvasElement): Promise<string> {
  const entry = canvasExportCache.get(canvas) ?? {}
  if (entry.base64Promise) return entry.base64Promise

  const promise = shareCardCanvasToBlob(canvas).then(
    (blob) => new Promise<string>((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => {
        const result = typeof reader.result === 'string' ? reader.result : ''
        const prefix = 'data:image/png;base64,'
        if (result.startsWith(prefix)) {
          resolve(result.slice(prefix.length))
        } else {
          reject(new Error('生成分享卡片图片失败，请重试'))
        }
      }
      reader.onerror = () => reject(new Error('生成分享卡片图片失败，请重试'))
      reader.readAsDataURL(blob)
    }),
  ).catch((err) => {
    const current = canvasExportCache.get(canvas)
    if (current?.base64Promise === promise) {
      delete current.base64Promise
    }
    throw err
  })

  entry.base64Promise = promise
  canvasExportCache.set(canvas, entry)
  return promise
}
