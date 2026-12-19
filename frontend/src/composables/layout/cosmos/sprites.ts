import {type CosmosRgb, mixRgb, toCssColor} from './palette'

// =============== 星点精灵 ===============
// 说明：预渲染星点圆核精灵（远 / 中层）与亮星小光晕精灵（近层与流星头部），
//       逐帧只做 drawImage：既避免每帧创建渐变，又让慢速漂移的星点实现亚像素平滑移动、不产生锯齿跳格。
// 使用：CosmosRenderer 在切换主题时按 palette.starColors 重建两组精灵。
// 边界：精灵为离屏 Canvas，尺寸固定；获取 2D 上下文失败时返回空画布，绘制自然退化为不可见。

const DOT_SPRITE_SIZE = 16
const GLOW_SPRITE_SIZE = 64
const WHITE: CosmosRgb = [1, 1, 1]

// 远 / 中层星点圆核：边缘柔化以消除低速平移时的像素抖动，整体保持针尖般锐利。
export const createDotSprite = (rgb: CosmosRgb, coreWhiten: number): HTMLCanvasElement => {
  const canvas = document.createElement('canvas')
  canvas.width = DOT_SPRITE_SIZE
  canvas.height = DOT_SPRITE_SIZE
  const context = canvas.getContext('2d')
  if (!context) return canvas
  const center = DOT_SPRITE_SIZE / 2
  const gradient = context.createRadialGradient(center, center, 0, center, center, center)
  gradient.addColorStop(0, toCssColor(mixRgb(rgb, WHITE, coreWhiten * 0.7), 1))
  gradient.addColorStop(0.32, toCssColor(rgb, 0.92))
  gradient.addColorStop(0.62, toCssColor(rgb, 0.2))
  gradient.addColorStop(1, toCssColor(rgb, 0))
  context.fillStyle = gradient
  context.fillRect(0, 0, DOT_SPRITE_SIZE, DOT_SPRITE_SIZE)
  return canvas
}

// 近层亮星光晕：明亮星核 + 收紧的色温外晕，干净不发灰。
export const createGlowSprite = (rgb: CosmosRgb, coreWhiten: number): HTMLCanvasElement => {
  const canvas = document.createElement('canvas')
  canvas.width = GLOW_SPRITE_SIZE
  canvas.height = GLOW_SPRITE_SIZE
  const context = canvas.getContext('2d')
  if (!context) return canvas
  const center = GLOW_SPRITE_SIZE / 2
  const gradient = context.createRadialGradient(center, center, 0, center, center, center)
  gradient.addColorStop(0, toCssColor(mixRgb(rgb, WHITE, coreWhiten), 1))
  gradient.addColorStop(0.11, toCssColor(rgb, 0.88))
  gradient.addColorStop(0.26, toCssColor(rgb, 0.22))
  gradient.addColorStop(0.55, toCssColor(rgb, 0.04))
  gradient.addColorStop(1, toCssColor(rgb, 0))
  context.fillStyle = gradient
  context.fillRect(0, 0, GLOW_SPRITE_SIZE, GLOW_SPRITE_SIZE)
  return canvas
}
