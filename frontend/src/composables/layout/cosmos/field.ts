import {type CosmosPalette, type CosmosRgb} from './palette'
import {clamp, createSeededRandom, fbm, type RandomSource, smoothstep} from './noise'

// =============== 宇宙背景的程序化星空生成 ===============
// 说明：生成三层深度的稀疏星点，以及两团独立漂移的柔光星云纹理。
// 使用：CosmosRenderer 在初始化、窗口超出星场范围或切换主题时调用；纹理与主题绑定并缓存在渲染器模块。
// 边界：只负责数据与离屏纹理绘制，不持有动画状态、不访问 Vue；纹理坐标为归一化 [0, 1]，按 cover 方式铺满窗口。
//       画面刻意克制：不绘制银河带、暗尘或十字星芒，避免背景抢夺内容区注意力。

// 固定种子：每次启动都是同一片天空。
export const COSMOS_SEED = 20261129

// 星云纹理尺寸（16:10），内容为极低频柔光，由 GPU 平滑插值放大，几乎不占显存。
export const NEBULA_TEXTURE_WIDTH = 180
export const NEBULA_TEXTURE_HEIGHT = 112
const NEBULA_ASPECT = NEBULA_TEXTURE_WIDTH / NEBULA_TEXTURE_HEIGHT

// 光谱型权重：偏蓝白的 A/F/G 型占多数，暖色星稀少，与 palette.starColors 一一对应。
const STAR_COLOR_WEIGHTS = [0.08, 0.24, 0.34, 0.19, 0.1, 0.05]

// 两团星云的构图中心：蓝云偏右上、紫云偏左下，避开左上导航并呼应首页场景。
const CLOUD_A_SHAPE = {x: 0.74, y: 0.36, spread: 0.24, freq: 1.35, offsetX: 0, offsetY: 0, seedOffset: 0}
const CLOUD_B_SHAPE = {x: 0.36, y: 0.78, spread: 0.22, freq: 1.45, offsetX: 6.7, offsetY: 2.3, seedOffset: 53}

export interface CosmosStar {
  // 星场内的绝对坐标（CSS px），渲染时按深度平移并取模环绕。
  readonly x: number
  readonly y: number
  readonly size: number
  readonly alpha: number
  // 视差深度：1 = 最近，移动最快。
  readonly depth: number
  readonly colorIndex: number
  readonly twinkleAmp: number
  readonly twinkleSpeed: number
  readonly phase: number
}

export interface CosmosStarField {
  readonly width: number
  readonly height: number
  readonly far: readonly CosmosStar[]
  readonly mid: readonly CosmosStar[]
  readonly near: readonly CosmosStar[]
}

export interface NebulaTextures {
  readonly nebulaA: HTMLCanvasElement | null
  readonly nebulaB: HTMLCanvasElement | null
}

const pickColorIndex = (random: RandomSource): number => {
  let roll = random()
  for (let index = 0; index < STAR_COLOR_WEIGHTS.length; index += 1) {
    roll -= STAR_COLOR_WEIGHTS[index]
    if (roll <= 0) return index
  }
  return STAR_COLOR_WEIGHTS.length - 1
}

// =============== 三层视差星场 ===============
// 说明：远层微暗静止、中层清透缓闪、近层稀疏明亮并带收紧小光晕；亮度服从幂律分布。
// 边界：坐标落在固定星场尺寸内，渲染器按窗口取模显示，普通窗口缩放无需重新生成。
export const generateStarField = (width: number, height: number, seed = COSMOS_SEED): CosmosStarField => {
  const random = createSeededRandom(seed)
  const area = width * height
  const createLayer = (count: number, build: (random: RandomSource) => CosmosStar): CosmosStar[] =>
    Array.from({length: Math.round(count)}, () => build(random))

  const far = createLayer(area / 6200, (r) => ({
    x: r() * width,
    y: r() * height,
    size: 0.65 + r() * 0.45,
    alpha: 0.18 + 0.38 * Math.pow(r(), 1.7),
    depth: 0.25,
    colorIndex: pickColorIndex(r),
    twinkleAmp: 0,
    twinkleSpeed: 0,
    phase: 0,
  }))

  const mid = createLayer(area / 18500, (r) => ({
    x: r() * width,
    y: r() * height,
    size: 0.95 + r() * 0.6,
    alpha: 0.34 + 0.44 * Math.pow(r(), 1.45),
    depth: 0.58,
    colorIndex: pickColorIndex(r),
    twinkleAmp: r() < 0.35 ? 0.14 + r() * 0.22 : 0,
    twinkleSpeed: 0.35 + r() * 0.65,
    phase: r() * Math.PI * 2,
  }))

  const near = createLayer(area / 75000, (r) => {
    const brightness = Math.pow(r(), 2.1)
    return {
      x: r() * width,
      y: r() * height,
      size: 1.15 + brightness * 1.0,
      alpha: 0.48 + brightness * 0.44,
      depth: 1,
      colorIndex: pickColorIndex(r),
      twinkleAmp: 0.14 + r() * 0.24,
      twinkleSpeed: 0.35 + r() * 0.75,
      phase: r() * Math.PI * 2,
    }
  })

  return {width, height, far, mid, near}
}

// =============== 单团柔光星云纹理 ===============
// 说明：用 3 倍频低频分形噪声调制大范围高斯柔光，形成丝滑云感而无杂乱丝缕或色带。
// 边界：返回独立离屏画布，供渲染器以不同周期与视差分别漂移；上下文不可用时返回 null。
const paintCloudTexture = (
  color: CosmosRgb,
  alpha: number,
  shape: typeof CLOUD_A_SHAPE,
  seed: number,
): HTMLCanvasElement | null => {
  const canvas = document.createElement('canvas')
  canvas.width = NEBULA_TEXTURE_WIDTH
  canvas.height = NEBULA_TEXTURE_HEIGHT
  const context = canvas.getContext('2d')
  if (!context) return null
  const image = context.createImageData(NEBULA_TEXTURE_WIDTH, NEBULA_TEXTURE_HEIGHT)
  const data = image.data
  const r = Math.round(clamp(color[0], 0, 1) * 255)
  const g = Math.round(clamp(color[1], 0, 1) * 255)
  const b = Math.round(clamp(color[2], 0, 1) * 255)

  for (let y = 0; y < NEBULA_TEXTURE_HEIGHT; y += 1) {
    const v = (y + 0.5) / NEBULA_TEXTURE_HEIGHT
    const dy = v - shape.y
    for (let x = 0; x < NEBULA_TEXTURE_WIDTH; x += 1) {
      const u = (x + 0.5) / NEBULA_TEXTURE_WIDTH
      const dx = (u - shape.x) * NEBULA_ASPECT
      const falloff = Math.exp(-(dx * dx + dy * dy) / shape.spread)
      const px = u * NEBULA_ASPECT * shape.freq + shape.offsetX
      const py = v * shape.freq + shape.offsetY
      const cloud = smoothstep(0.26, 0.78, fbm(px, py, seed + shape.seedOffset, 3))
      const weight = clamp(cloud * falloff * alpha, 0, 1)
      // 像素级微抖动：消除暗部低比特量化导致的同心渐变色带。
      const dither = ((((x * 73856093) ^ (y * 19349663) ^ (seed + shape.seedOffset)) >>> 0) % 256) / 256 - 0.5
      const offset = (y * NEBULA_TEXTURE_WIDTH + x) * 4
      data[offset] = r
      data[offset + 1] = g
      data[offset + 2] = b
      data[offset + 3] = Math.round(clamp(weight * 255 + dither, 0, 255))
    }
  }

  context.putImageData(image, 0, 0)
  return canvas
}

// =============== 星云双层纹理 ===============
// 说明：按当前主题调色板生成两张独立星云纹理，由调用方按主题缓存。
export const paintNebulaTextures = (palette: CosmosPalette, seed = COSMOS_SEED): NebulaTextures => ({
  nebulaA: paintCloudTexture(palette.cloudA, palette.cloudAAlpha, CLOUD_A_SHAPE, seed),
  nebulaB: paintCloudTexture(palette.cloudB, palette.cloudBAlpha, CLOUD_B_SHAPE, seed),
})
