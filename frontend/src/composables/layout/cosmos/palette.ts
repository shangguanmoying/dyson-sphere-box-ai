// =============== 宇宙背景日夜调色板 ===============
// 说明：夜间为深空中的两团柔光星云（深蓝 / 洋红紫），色相与首页戴森球场景
//       （packages/dyson-sphere/src/internal/palette.ts 的 nebulaA / nebulaB）同源；日间为白灰黑无彩色白昼。
// 使用：CosmosRenderer 按当前主题选择调色板；Canvas 无法读取 CSS 变量，因此色值在此维护。
// 边界：底色与暗角由 style.scss 的 --ds-cosmos-base / --ds-cosmos-vignette 提供，修改基调时两处同步。

export type CosmosTheme = 'light' | 'dark'

// 0~1 线性分量的 RGB 三元组。
export type CosmosRgb = readonly [number, number, number]

export interface CosmosPalette {
  // 星云、星点叠到底色上的混合方式：夜间叠加发光，日间普通覆盖保持清淡。
  readonly blend: GlobalCompositeOperation
  readonly cloudA: CosmosRgb
  readonly cloudAAlpha: number
  readonly cloudB: CosmosRgb
  readonly cloudBAlpha: number
  // 按光谱型从热到冷排列（O/B → M），数量需与 field.ts 的 STAR_COLOR_WEIGHTS 一致。
  readonly starColors: readonly CosmosRgb[]
  readonly starAlpha: number
  readonly glowAlpha: number
  readonly glowScale: number
  readonly meteor: CosmosRgb
  readonly meteorAlpha: number
  // 流星出现间隔（秒）区间。
  readonly meteorInterval: readonly [number, number]
}

const DARK: CosmosPalette = {
  blend: 'lighter',
  cloudA: [0.13, 0.29, 0.64],
  cloudAAlpha: 0.26,
  cloudB: [0.42, 0.14, 0.46],
  cloudBAlpha: 0.22,
  starColors: [
    [0.66, 0.78, 1],
    [0.84, 0.9, 1],
    [0.96, 0.97, 1],
    [1, 0.96, 0.9],
    [1, 0.87, 0.7],
    [1, 0.79, 0.62],
  ],
  starAlpha: 1,
  glowAlpha: 0.82,
  glowScale: 3.4,
  meteor: [0.84, 0.94, 1],
  meteorAlpha: 0.72,
  meteorInterval: [14, 28],
}

const LIGHT: CosmosPalette = {
  blend: 'source-over',
  cloudA: [1, 1, 1],
  cloudAAlpha: 0.62,
  cloudB: [0.76, 0.76, 0.79],
  cloudBAlpha: 0.34,
  starColors: [
    [0.28, 0.28, 0.31],
    [0.32, 0.32, 0.35],
    [0.35, 0.35, 0.38],
    [0.38, 0.38, 0.4],
    [0.41, 0.41, 0.43],
    [0.44, 0.44, 0.46],
  ],
  starAlpha: 0.44,
  glowAlpha: 0.28,
  glowScale: 2.4,
  meteor: [0.32, 0.32, 0.35],
  meteorAlpha: 0.28,
  meteorInterval: [22, 42],
}

export const COSMOS_PALETTES: Record<CosmosTheme, CosmosPalette> = {dark: DARK, light: LIGHT}

// 将 0~1 分量转换为 Canvas 可用的 rgb / rgba 字符串。
export const toCssColor = (rgb: CosmosRgb, alpha = 1): string => {
  const [r, g, b] = rgb.map((channel) => Math.round(channel * 255))
  return alpha >= 1 ? `rgb(${r} ${g} ${b})` : `rgb(${r} ${g} ${b} / ${alpha})`
}

// 两色按比例混合，t = 0 返回 from。
export const mixRgb = (from: CosmosRgb, to: CosmosRgb, t: number): CosmosRgb => [
  from[0] + (to[0] - from[0]) * t,
  from[1] + (to[1] - from[1]) * t,
  from[2] + (to[2] - from[2]) * t,
]
