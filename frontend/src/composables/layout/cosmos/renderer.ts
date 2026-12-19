import {
  COSMOS_SEED,
  type CosmosStar,
  type CosmosStarField,
  generateStarField,
  NEBULA_TEXTURE_HEIGHT,
  NEBULA_TEXTURE_WIDTH,
  type NebulaTextures,
  paintNebulaTextures,
} from './field'
import {clamp} from './noise'
import {COSMOS_PALETTES, type CosmosPalette, type CosmosTheme, toCssColor} from './palette'
import {createDotSprite, createGlowSprite} from './sprites'

// =============== 整窗宇宙背景渲染器 ===============
// 说明：Canvas 2D 分层绘制简洁深空：两团异周期漂移与呼吸的柔光星云
//       → 远 / 中 / 近三层视差星点（亚像素平滑巡航 + 轻量指针视差 + 缓速闪烁）→ 偶发流星。
// 使用：由 useCosmicBackdrop 创建并驱动；调用方负责尺寸、主题、减少动态、可见性与指针输入。
// 边界：空闲巡航限 30fps，流星划过或指针平滑跟随期间全帧率绘制；减少动态时只绘制一帧静态星空；
//       获取不到 2D 上下文时 create 返回 null，由 CSS 底色兜底。

const TAU = Math.PI * 2
// 星场最小尺寸：大于常见窗口，星点取模环绕时不易察觉重复。
const FIELD_MIN_WIDTH = 2560
const FIELD_MIN_HEIGHT = 1600
const STAR_PAD = 24
// 星云层四周预留的漂移余量（CSS px），需大于“最大漂移 + 最大指针视差”，确保永不露边。
const NEBULA_MARGIN = 48
const MAX_DPR = 2
// 巡航速度（最近层，px/s）：星空缓慢向左下流动，远层按深度比例放慢，呈沉静深空感。
const DRIFT_X = -4.2
const DRIFT_Y = 1.8
const POINTER_STAR_RANGE = 14
const POINTER_NEBULA_A_RANGE = 6
const POINTER_NEBULA_B_RANGE = 10
const POINTER_EASE = 2.4
const POINTER_SETTLE_EPS = 0.0015
const IDLE_FRAME_INTERVAL = 1000 / 30

interface Meteor {
  x: number
  y: number
  readonly dirX: number
  readonly dirY: number
  readonly speed: number
  readonly length: number
  readonly width: number
  readonly life: number
  age: number
}

// 纹理只与主题相关、与窗口尺寸无关，按主题缓存，重复切换主题时不再重算噪声。
const nebulaCache = new Map<CosmosTheme, NebulaTextures>()

const resolveNebulae = (theme: CosmosTheme, palette: CosmosPalette): NebulaTextures => {
  const cached = nebulaCache.get(theme)
  if (cached) return cached
  const textures = paintNebulaTextures(palette, COSMOS_SEED)
  nebulaCache.set(theme, textures)
  return textures
}

const wrap = (value: number, size: number): number => ((value % size) + size) % size

const randomBetween = (min: number, max: number): number => min + Math.random() * (max - min)

const twinkleOf = (star: CosmosStar, time: number): number =>
  star.twinkleAmp > 0 ? 1 - star.twinkleAmp * (0.5 + 0.5 * Math.sin(time * star.twinkleSpeed + star.phase)) : 1

export class CosmosRenderer {
  private readonly canvas: HTMLCanvasElement
  private readonly context: CanvasRenderingContext2D
  private theme: CosmosTheme
  private palette: CosmosPalette
  private nebulae: NebulaTextures = {nebulaA: null, nebulaB: null}
  private dotSprites: HTMLCanvasElement[] = []
  private glowSprites: HTMLCanvasElement[] = []
  private field: CosmosStarField | null = null
  private width = 0
  private height = 0
  private dpr = 1
  private elapsed = 0
  private pointerX = 0
  private pointerY = 0
  private pointerTargetX = 0
  private pointerTargetY = 0
  private readonly meteors: Meteor[] = []
  private nextMeteorIn = 0
  private frameId = 0
  private lastPaintTime = 0
  private running = false
  private reducedMotion: boolean

  private constructor(canvas: HTMLCanvasElement, context: CanvasRenderingContext2D, theme: CosmosTheme, reducedMotion: boolean) {
    this.canvas = canvas
    this.context = context
    this.theme = theme
    this.palette = COSMOS_PALETTES[theme]
    this.reducedMotion = reducedMotion
    this.applyTheme()
  }

  // 创建渲染器；浏览器拒绝 2D 上下文时返回 null。
  static create(canvas: HTMLCanvasElement, theme: CosmosTheme, reducedMotion: boolean): CosmosRenderer | null {
    const context = canvas.getContext('2d')
    return context ? new CosmosRenderer(canvas, context, theme, reducedMotion) : null
  }

  // =============== 外部输入 ===============
  // 说明：尺寸、主题、减少动态与指针位置由 Vue 层转发；每次变更后立即重绘一帧，避免画布空白。

  resize(width: number, height: number, devicePixelRatio: number): void {
    const dpr = clamp(devicePixelRatio, 1, MAX_DPR)
    if (width <= 0 || height <= 0) return
    if (width === this.width && height === this.height && dpr === this.dpr) return
    this.width = width
    this.height = height
    this.dpr = dpr
    this.canvas.width = Math.round(width * dpr)
    this.canvas.height = Math.round(height * dpr)
    const field = this.field
    if (!field || field.width < width + STAR_PAD * 2 || field.height < height + STAR_PAD * 2) {
      this.field = generateStarField(
        Math.max(FIELD_MIN_WIDTH, Math.ceil(width + STAR_PAD * 2)),
        Math.max(FIELD_MIN_HEIGHT, Math.ceil(height + STAR_PAD * 2)),
      )
    }
    this.paint()
  }

  setTheme(theme: CosmosTheme): void {
    if (theme === this.theme) return
    this.theme = theme
    this.palette = COSMOS_PALETTES[theme]
    this.applyTheme()
    this.paint()
  }

  setReducedMotion(reduced: boolean): void {
    if (reduced === this.reducedMotion) return
    this.reducedMotion = reduced
    if (reduced) {
      this.stop()
      this.meteors.length = 0
      this.pointerX = this.pointerY = this.pointerTargetX = this.pointerTargetY = 0
      this.paint()
    }
  }

  // 指针位置归一到 [-0.5, 0.5]，(0, 0) 为窗口中心。
  setPointer(x: number, y: number): void {
    if (this.reducedMotion) return
    this.pointerTargetX = clamp(x, -0.5, 0.5)
    this.pointerTargetY = clamp(y, -0.5, 0.5)
  }

  start(): void {
    if (this.running || this.reducedMotion) return
    this.running = true
    this.lastPaintTime = 0
    this.frameId = requestAnimationFrame(this.handleFrame)
  }

  stop(): void {
    this.running = false
    if (this.frameId) cancelAnimationFrame(this.frameId)
    this.frameId = 0
  }

  dispose(): void {
    this.stop()
    this.dotSprites = []
    this.glowSprites = []
    this.field = null
  }

  // =============== 主题资源 ===============
  // 说明：切换调色板后重建圆核 / 光晕精灵，并取缓存或生成该主题的双层星云纹理。
  private applyTheme(): void {
    const palette = this.palette
    const coreWhiten = this.theme === 'dark' ? 0.65 : 0.12
    this.nebulae = resolveNebulae(this.theme, palette)
    this.dotSprites = palette.starColors.map((rgb) => createDotSprite(rgb, coreWhiten))
    this.glowSprites = palette.starColors.map((rgb) => createGlowSprite(rgb, coreWhiten))
    this.nextMeteorIn = randomBetween(palette.meteorInterval[0], palette.meteorInterval[1]) * 0.55
  }

  // =============== 动画循环 ===============
  // 说明：平稳巡航期 30fps；流星划过或指针正在平滑过渡时不节流，兼顾流畅度与功耗。
  // 边界：dt 上限 0.1s，后台恢复或掉帧时不会出现画面跳跃。
  private readonly handleFrame = (now: number): void => {
    this.frameId = 0
    if (!this.running) return
    this.frameId = requestAnimationFrame(this.handleFrame)
    const pointerMoving =
      Math.abs(this.pointerTargetX - this.pointerX) > POINTER_SETTLE_EPS ||
      Math.abs(this.pointerTargetY - this.pointerY) > POINTER_SETTLE_EPS
    const interval = this.meteors.length > 0 || pointerMoving ? 0 : IDLE_FRAME_INTERVAL
    if (this.lastPaintTime && now - this.lastPaintTime < interval - 2) return
    const dt = this.lastPaintTime ? Math.min((now - this.lastPaintTime) / 1000, 0.1) : 0
    this.lastPaintTime = now
    this.advance(dt)
    this.paint()
  }

  private advance(dt: number): void {
    this.elapsed += dt
    const ease = 1 - Math.exp(-dt * POINTER_EASE)
    this.pointerX += (this.pointerTargetX - this.pointerX) * ease
    this.pointerY += (this.pointerTargetY - this.pointerY) * ease

    for (let index = this.meteors.length - 1; index >= 0; index -= 1) {
      const meteor = this.meteors[index]
      meteor.age += dt
      meteor.x += meteor.dirX * meteor.speed * dt
      meteor.y += meteor.dirY * meteor.speed * dt
      if (meteor.age >= meteor.life) this.meteors.splice(index, 1)
    }

    this.nextMeteorIn -= dt
    if (this.nextMeteorIn <= 0) {
      this.spawnMeteor()
      this.nextMeteorIn = randomBetween(this.palette.meteorInterval[0], this.palette.meteorInterval[1])
    }
  }

  // 流星从右上区域出发，沿深空巡航方向斜向左下轻快划过。
  private spawnMeteor(): void {
    const angle = randomBetween(0.34, 0.58)
    this.meteors.push({
      x: randomBetween(this.width * 0.4, this.width * 1.02),
      y: randomBetween(-this.height * 0.04, this.height * 0.42),
      dirX: -Math.cos(angle),
      dirY: Math.sin(angle),
      speed: randomBetween(640, 960),
      length: randomBetween(100, 210),
      width: randomBetween(0.95, 1.45),
      life: randomBetween(0.55, 0.95),
      age: 0,
    })
  }

  // =============== 分层绘制 ===============
  // 逻辑流：1. 清空画布 => 2. 叠放两层异周期星云 => 3. 逐深度绘制远/中/近星点 => 4. 绘制偶发流星。
  private paint(): void {
    const {context, width, height, palette} = this
    if (width <= 0 || height <= 0) return
    const time = this.elapsed
    context.setTransform(this.dpr, 0, 0, this.dpr, 0, 0)
    context.globalCompositeOperation = 'source-over'
    context.globalAlpha = 1
    context.clearRect(0, 0, width, height)
    context.globalCompositeOperation = palette.blend
    context.imageSmoothingEnabled = true

    if (this.nebulae.nebulaA) {
      context.globalAlpha = 0.88 + 0.12 * Math.sin((time * TAU) / 48)
      this.drawNebula(
        this.nebulae.nebulaA,
        Math.sin((time * TAU) / 56) * 20 - this.pointerX * POINTER_NEBULA_A_RANGE,
        Math.cos((time * TAU) / 71) * 14 - this.pointerY * POINTER_NEBULA_A_RANGE,
      )
    }

    if (this.nebulae.nebulaB) {
      context.globalAlpha = 0.84 + 0.16 * Math.sin((time * TAU) / 59 + 2.1)
      this.drawNebula(
        this.nebulae.nebulaB,
        Math.sin((time * TAU) / 74 + 1.8) * 22 - this.pointerX * POINTER_NEBULA_B_RANGE,
        Math.cos((time * TAU) / 61 + 0.7) * 16 - this.pointerY * POINTER_NEBULA_B_RANGE,
      )
    }

    const field = this.field
    if (field) {
      this.drawSpriteStars(field, field.far, this.dotSprites, 1.55, palette.starAlpha, time)
      this.drawSpriteStars(field, field.mid, this.dotSprites, 1.65, palette.starAlpha, time)
      this.drawSpriteStars(field, field.near, this.glowSprites, palette.glowScale, palette.glowAlpha, time)
    }
    this.drawMeteors()

    context.globalAlpha = 1
    context.globalCompositeOperation = 'source-over'
  }

  // 低分辨率星云纹理按 cover 铺满“窗口 + 漂移余量”，再做缓慢偏移。
  private drawNebula(texture: HTMLCanvasElement, offsetX: number, offsetY: number): void {
    const coverWidth = this.width + NEBULA_MARGIN * 2
    const coverHeight = this.height + NEBULA_MARGIN * 2
    const fit = Math.max(coverWidth / NEBULA_TEXTURE_WIDTH, coverHeight / NEBULA_TEXTURE_HEIGHT)
    const drawWidth = NEBULA_TEXTURE_WIDTH * fit
    const drawHeight = NEBULA_TEXTURE_HEIGHT * fit
    this.context.drawImage(
      texture,
      -NEBULA_MARGIN + (coverWidth - drawWidth) / 2 + offsetX,
      -NEBULA_MARGIN + (coverHeight - drawHeight) / 2 + offsetY,
      drawWidth,
      drawHeight,
    )
  }

  // 统一星点精灵绘制：按深度平移并取模环绕，超出视口提前跳过。
  private drawSpriteStars(
    field: CosmosStarField,
    stars: readonly CosmosStar[],
    sprites: readonly HTMLCanvasElement[],
    radiusScale: number,
    alphaScale: number,
    time: number,
  ): void {
    const {context, width, height} = this
    const shiftX = time * DRIFT_X - this.pointerX * POINTER_STAR_RANGE
    const shiftY = time * DRIFT_Y - this.pointerY * POINTER_STAR_RANGE
    for (const star of stars) {
      const x = wrap(star.x + shiftX * star.depth, field.width) - STAR_PAD
      if (x > width + STAR_PAD) continue
      const y = wrap(star.y + shiftY * star.depth, field.height) - STAR_PAD
      if (y > height + STAR_PAD) continue
      const radius = star.size * radiusScale
      context.globalAlpha = star.alpha * twinkleOf(star, time) * alphaScale
      context.drawImage(sprites[star.colorIndex], x - radius, y - radius, radius * 2, radius * 2)
    }
  }

  // 流星：渐变尾迹由短变长，透明度按生命周期正弦淡入淡出，头部叠一颗细光点。
  private drawMeteors(): void {
    if (this.meteors.length === 0) return
    const {context, palette} = this
    context.lineCap = 'round'
    for (const meteor of this.meteors) {
      const progress = meteor.age / meteor.life
      const fade = Math.sin(Math.PI * clamp(progress, 0, 1))
      const tail = meteor.length * (0.35 + 0.65 * Math.min(1, progress * 2.5))
      const tailX = meteor.x - meteor.dirX * tail
      const tailY = meteor.y - meteor.dirY * tail
      const gradient = context.createLinearGradient(tailX, tailY, meteor.x, meteor.y)
      gradient.addColorStop(0, toCssColor(palette.meteor, 0))
      gradient.addColorStop(1, toCssColor(palette.meteor, palette.meteorAlpha * fade))
      context.globalAlpha = 1
      context.strokeStyle = gradient
      context.lineWidth = meteor.width
      context.beginPath()
      context.moveTo(tailX, tailY)
      context.lineTo(meteor.x, meteor.y)
      context.stroke()
      const head = 4.5 + meteor.width * 1.8
      context.globalAlpha = fade * palette.meteorAlpha
      context.drawImage(this.glowSprites[1], meteor.x - head, meteor.y - head, head * 2, head * 2)
    }
  }
}
