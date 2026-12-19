// =============== 宇宙背景的确定性随机与噪声 ===============
// 说明：为整窗宇宙背景提供可复现的伪随机数、二维值噪声与分形叠加（fbm）。
// 使用：只由 cosmos 目录内的星场 / 星云纹理生成调用；同一种子每次启动得到同一片星空。
// 边界：纯计算、无 DOM 依赖；精度只满足装饰画面，不用于业务随机或安全场景。

export type RandomSource = () => number

// 基于 mulberry32 的种子随机源，输出 [0, 1)。
export const createSeededRandom = (seed: number): RandomSource => {
  let state = seed >>> 0
  return () => {
    state = (state + 0x6d2b79f5) >>> 0
    let t = state
    t = Math.imul(t ^ (t >>> 15), t | 1)
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61)
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

// 整数格点哈希，输出 [0, 1)。
const hashLattice = (x: number, y: number, seed: number): number => {
  let h = Math.imul(x, 374761393) + Math.imul(y, 668265263) + Math.imul(seed, 982451653)
  h = Math.imul(h ^ (h >>> 13), 1274126177)
  h ^= h >>> 16
  return (h >>> 0) / 4294967296
}

// 平滑插值的二维值噪声，输出约 [0, 1)。
export const valueNoise = (x: number, y: number, seed: number): number => {
  const xi = Math.floor(x)
  const yi = Math.floor(y)
  const xf = x - xi
  const yf = y - yi
  const u = xf * xf * (3 - 2 * xf)
  const v = yf * yf * (3 - 2 * yf)
  const a = hashLattice(xi, yi, seed)
  const b = hashLattice(xi + 1, yi, seed)
  const c = hashLattice(xi, yi + 1, seed)
  const d = hashLattice(xi + 1, yi + 1, seed)
  return a + (b - a) * u + (c - a) * v + (a - b - c + d) * u * v
}

// 分形噪声：逐倍频叠加值噪声，结果归一到约 [0, 1)，集中在 0.5 附近。
export const fbm = (x: number, y: number, seed: number, octaves = 4): number => {
  let sum = 0
  let amplitude = 0.5
  let frequency = 1
  let norm = 0
  for (let octave = 0; octave < octaves; octave += 1) {
    sum += amplitude * valueNoise(x * frequency, y * frequency, seed + octave * 17)
    norm += amplitude
    amplitude *= 0.5
    frequency *= 2.03
  }
  return sum / norm
}

export const clamp = (value: number, min: number, max: number): number => Math.min(max, Math.max(min, value))

export const smoothstep = (edge0: number, edge1: number, value: number): number => {
  const t = clamp((value - edge0) / (edge1 - edge0), 0, 1)
  return t * t * (3 - 2 * t)
}
