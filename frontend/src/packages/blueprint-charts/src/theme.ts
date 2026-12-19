import type {FloorplanTheme} from './types'

// =============== 蓝图图表日夜调色板与字体 ===============
// 说明：色值严格承接主应用 style.scss、量化分析 useAnalysisCharts.ts 与平面预览 algorithm-viz/palette.ts，
//       日间为中性工程制图白昼，夜间为深空星图暗室；Canvas 不解析 CSS 变量，统一在此维护。
// 边界：字体探测走非阻塞降级策略，在离线或无自托管字体的宿主中自动回退到系统字体。

export interface ChartFonts {
  readonly ui: string
  readonly display: string
  readonly mono: string
}

export interface FloorplanPalette {
  readonly theme: FloorplanTheme
  readonly dark: boolean
  /** 图幅外底色与头部栏 */
  readonly sheetBg: string
  readonly headerDivider: string
  /** 地图底板、框线与坐标网格 */
  readonly mapBg: string
  readonly mapFrame: string
  readonly mapTickAccent: string
  readonly gridLine: string
  readonly gridMajorLine: string
  readonly gridText: string
  /** 文本层级 */
  readonly textPrimary: string
  readonly textSecondary: string
  readonly textMuted: string
  readonly textFaint: string
  /** 右侧分析面板表面与结构线 */
  readonly panelBg: string
  readonly panelRecessed: string
  readonly panelHeaderBg: string
  readonly panelTotalBg: string
  readonly panelBorder: string
  readonly panelDivider: string
  readonly panelDividerSubtle: string
  readonly panelBracket: string
  readonly iconBayBg: string
  readonly iconBayBorder: string
  /** 量化四口径语义色（与 useAnalysisCharts.ts 对齐：建筑蓝、电力金、生产/发电青、空间紫） */
  readonly accentBuilding: string
  readonly accentPower: string
  readonly accentPowerText: string
  readonly accentProduction: string
  readonly accentProductionText: string
  readonly accentSpace: string
  readonly powerRamp: readonly string[]
  readonly spaceFixed: string
  readonly spaceTransport: string
  readonly spaceEmpty: string
  readonly trackBg: string
  /** 地图图层着色：三层高度 × 三级带速、四级分拣器、空框、物流塔、产物路线与朝向 */
  readonly beltColors: readonly (readonly [string, string, string])[]
  readonly sorterColors: readonly [string, string, string, string]
  readonly beltLegendColors: readonly [string, string, string]
  readonly emptyFillMain: string
  readonly emptyFillSub: string
  readonly emptyStrokeMain: string
  readonly emptyStrokeSub: string
  readonly emptyTagBg: string
  readonly emptyTagBorder: string
  readonly emptyTagText: string
  readonly stationRing: string
  readonly stationTagBg: string
  readonly stationTagBorder: string
  readonly stationTagText: string
  readonly transferDot: string
  readonly transferTagBg: string
  readonly transferTagBorder: string
  readonly transferTagText: string
  readonly productCasing: string
  readonly productCore: string
  readonly productSorter: string
  readonly productDiamondFill: string
  readonly productDiamondStroke: string
  readonly machineIconBg: string
  readonly machineIconBorder: string
  readonly machineIconHighlightBorder: string
  readonly footprintFill: string
  readonly footprintStroke: string
  readonly directionArrow: string
  readonly unknownFill: string
  readonly unknownTagBg: string
  readonly unknownTagBorder: string
  readonly unknownTagText: string
}

const LIGHT_PALETTE: FloorplanPalette = {
  theme: 'light',
  dark: false,
  sheetBg: '#eceff3',
  headerDivider: '#d2d8e1',
  mapBg: '#fafbfd',
  mapFrame: '#cfd6e0',
  mapTickAccent: '#2f629f',
  gridLine: '#e4e9f0',
  gridMajorLine: '#d5dde7',
  gridText: '#687484',
  textPrimary: '#18181a',
  textSecondary: '#47505c',
  textMuted: '#6f7782',
  textFaint: '#9aa2ad',
  panelBg: '#f8f9fb',
  panelRecessed: '#f1f3f7',
  panelHeaderBg: '#edf0f5',
  panelTotalBg: '#e8edf4',
  panelBorder: '#cbd2dc',
  panelDivider: '#d5dce6',
  panelDividerSubtle: '#e5e9f0',
  panelBracket: '#262930',
  iconBayBg: '#eef1f5',
  iconBayBorder: '#d8dfe8',
  accentBuilding: '#2f629f',
  accentPower: '#a47c39',
  accentPowerText: '#7c5512',
  accentProduction: '#02725b',
  accentProductionText: '#0a6552',
  accentSpace: '#5e54a0',
  powerRamp: ['#805801', '#a47c39', '#c29c5a', '#d7c199', '#cbd2dc'],
  spaceFixed: '#2f629f',
  spaceTransport: '#5e54a0',
  spaceEmpty: '#dde3ec',
  trackBg: 'rgba(24, 38, 64, 0.08)',
  beltColors: [
    ['#a7b4be', '#85a9a1', '#8baac0'],
    ['#8b9ca9', '#67968b', '#6d94b2'],
    ['#6e8292', '#4c8274', '#4d7a9c'],
  ],
  sorterColors: ['#ad946d', '#9e956f', '#8e887a', '#8c76a3'],
  beltLegendColors: ['#8b9ca9', '#67968b', '#6d94b2'],
  emptyFillMain: 'rgba(2, 114, 91, 0.13)',
  emptyFillSub: 'rgba(2, 114, 91, 0.055)',
  emptyStrokeMain: '#166e5c',
  emptyStrokeSub: '#6ca699',
  emptyTagBg: '#166e5c',
  emptyTagBorder: '#166e5c',
  emptyTagText: '#ffffff',
  stationRing: '#b46927',
  stationTagBg: '#824b1d',
  stationTagBorder: '#824b1d',
  stationTagText: '#ffffff',
  transferDot: '#26758c',
  transferTagBg: '#2e6374',
  transferTagBorder: '#2e6374',
  transferTagText: '#ffffff',
  productCasing: '#1b5575',
  productCore: '#ffffff',
  productSorter: '#235e4a',
  productDiamondFill: '#ffffff',
  productDiamondStroke: '#1b5575',
  machineIconBg: 'rgba(20, 27, 38, 0.80)',
  machineIconBorder: 'rgba(255, 255, 255, 0.78)',
  machineIconHighlightBorder: '#28a0dc',
  footprintFill: 'rgba(94, 84, 160, 0.18)',
  footprintStroke: '#5e54a0',
  directionArrow: '#22384c',
  unknownFill: '#647082',
  unknownTagBg: '#505c6d',
  unknownTagBorder: '#505c6d',
  unknownTagText: '#ffffff',
}

const DARK_PALETTE: FloorplanPalette = {
  theme: 'dark',
  dark: true,
  sheetBg: '#060a13',
  headerDivider: 'rgba(140, 170, 230, 0.16)',
  mapBg: '#0b1220',
  mapFrame: 'rgba(140, 170, 230, 0.22)',
  mapTickAccent: 'rgba(76, 194, 255, 0.72)',
  gridLine: 'rgba(116, 166, 232, 0.085)',
  gridMajorLine: 'rgba(116, 166, 232, 0.155)',
  gridText: 'rgba(170, 186, 218, 0.58)',
  textPrimary: '#eceef8',
  textSecondary: '#b9c2d9',
  textMuted: '#7f8ca8',
  textFaint: '#54607a',
  panelBg: '#0c1322',
  panelRecessed: '#090f1c',
  panelHeaderBg: '#10192b',
  panelTotalBg: '#111d32',
  panelBorder: 'rgba(140, 170, 230, 0.2)',
  panelDivider: 'rgba(140, 170, 230, 0.16)',
  panelDividerSubtle: 'rgba(140, 170, 230, 0.09)',
  panelBracket: '#64c8fa',
  iconBayBg: '#111a2d',
  iconBayBorder: 'rgba(140, 170, 230, 0.16)',
  accentBuilding: '#4cc2ff',
  accentPower: '#ffc15a',
  accentPowerText: '#f6c568',
  accentProduction: '#3ee0b0',
  accentProductionText: '#4ce0b4',
  accentSpace: '#9b91ea',
  powerRamp: ['#ffc15a', '#d79b34', '#9e701d', '#664a17', '#35425c'],
  spaceFixed: '#3c9fdc',
  spaceTransport: '#9187e4',
  spaceEmpty: '#1b263d',
  trackBg: 'rgba(140, 170, 230, 0.11)',
  beltColors: [
    ['#546273', '#396b67', '#386284'],
    ['#6e7f93', '#498b84', '#4b82ad'],
    ['#8fa2b8', '#5eab9f', '#60a2d4'],
  ],
  sorterColors: ['#ad8e5d', '#9b9162', '#8f847c', '#9c83ba'],
  beltLegendColors: ['#6e7f93', '#498b84', '#4b82ad'],
  emptyFillMain: 'rgba(62, 224, 176, 0.12)',
  emptyFillSub: 'rgba(62, 224, 176, 0.055)',
  emptyStrokeMain: '#36c99d',
  emptyStrokeSub: 'rgba(62, 224, 176, 0.45)',
  emptyTagBg: '#0b2d26',
  emptyTagBorder: '#36c99d',
  emptyTagText: '#8bf0d0',
  stationRing: '#f2b149',
  stationTagBg: '#271c0c',
  stationTagBorder: '#d99a38',
  stationTagText: '#ffd991',
  transferDot: '#4cc2ff',
  transferTagBg: '#0d2638',
  transferTagBorder: '#4cc2ff',
  transferTagText: '#a8e2ff',
  productCasing: '#3eaef0',
  productCore: '#f0faff',
  productSorter: '#3ee0b0',
  productDiamondFill: '#f0faff',
  productDiamondStroke: '#3eaef0',
  machineIconBg: 'rgba(7, 12, 22, 0.82)',
  machineIconBorder: 'rgba(150, 186, 238, 0.50)',
  machineIconHighlightBorder: '#4cc2ff',
  footprintFill: 'rgba(145, 135, 228, 0.2)',
  footprintStroke: '#9b91ea',
  directionArrow: '#8cd6ff',
  unknownFill: '#6d7b93',
  unknownTagBg: '#1c2638',
  unknownTagBorder: '#6d7b93',
  unknownTagText: '#d4dced',
}

export function resolveFloorplanPalette(theme: FloorplanTheme = 'light'): FloorplanPalette {
  return theme === 'dark' ? DARK_PALETTE : LIGHT_PALETTE
}

const DEFAULT_FONTS: ChartFonts = {
  ui: '"Source Han Sans SC", "Microsoft YaHei", "PingFang SC", system-ui, sans-serif',
  display: '"Oxanium", "Source Han Sans SC", "Microsoft YaHei", system-ui, sans-serif',
  mono: '"JetBrains Mono", "Source Han Sans SC", ui-monospace, monospace',
}

let fontWarmup: Promise<ChartFonts> | undefined

/** 确保主应用自托管字体在 Canvas 绘制前就绪；宿主未配置相关字体时快速回退，不阻塞渲染。 */
export function ensureChartFonts(): Promise<ChartFonts> {
  if (fontWarmup) return fontWarmup
  if (typeof document === 'undefined' || !document.fonts?.load) {
    fontWarmup = Promise.resolve(DEFAULT_FONTS)
    return fontWarmup
  }
  const loads = Promise.allSettled([
    document.fonts.load('400 14px "Source Han Sans SC"'),
    document.fonts.load('700 18px "Source Han Sans SC"'),
    document.fonts.load('600 16px "Oxanium"'),
    document.fonts.load('700 20px "Oxanium"'),
    document.fonts.load('500 12px "JetBrains Mono"'),
  ])
  const timeout = new Promise<void>(resolve => setTimeout(resolve, 650))
  fontWarmup = Promise.race([loads, timeout]).then(() => DEFAULT_FONTS, () => DEFAULT_FONTS)
  return fontWarmup
}

// =============== 几何绘制原语 ===============
// 说明：复用量化节点切角（右上 / 左下斜切）与全局括角线语义，保持工程图纸克制感，不使用泛光阴影。

/** 构造右上与左下斜切的六边形轮廓路径，与 factory-node.vue 的切角卡片一致。 */
export function chamferedRectPath(ctx: CanvasRenderingContext2D, x: number, y: number, w: number, h: number, chamfer: number) {
  const c = Math.max(0, Math.min(chamfer, w / 3, h / 3))
  ctx.beginPath()
  ctx.moveTo(x, y)
  ctx.lineTo(x + w - c, y)
  ctx.lineTo(x + w, y + c)
  ctx.lineTo(x + w, y + h)
  ctx.lineTo(x + c, y + h)
  ctx.lineTo(x, y + h - c)
  ctx.closePath()
}

/** 在矩形左上与右下绘制精密括角刻线，呼应 style.scss 的 .ds-bracket 与 game-window.vue 转角边线。 */
export function drawCornerBrackets(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  w: number,
  h: number,
  size: number,
  color: string,
  lineWidth = 1.5,
) {
  const s = Math.max(4, Math.min(size, w / 3, h / 3))
  ctx.save()
  ctx.strokeStyle = color
  ctx.lineWidth = lineWidth
  ctx.lineCap = 'square'
  ctx.beginPath()
  // 左上角
  ctx.moveTo(x, y + s)
  ctx.lineTo(x, y)
  ctx.lineTo(x + s, y)
  // 右下角
  ctx.moveTo(x + w - s, y + h)
  ctx.lineTo(x + w, y + h)
  ctx.lineTo(x + w, y + h - s)
  ctx.stroke()
  ctx.restore()
}

/** 在地图四角绘制细微的工程对准角标（非封闭框），强化制图板坐标感。 */
export function drawRegistrationTicks(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  w: number,
  h: number,
  size: number,
  color: string,
) {
  const s = Math.max(4, Math.min(size, w / 8, h / 8))
  ctx.save()
  ctx.strokeStyle = color
  ctx.lineWidth = 1.25
  ctx.beginPath()
  // 左上
  ctx.moveTo(x, y + s); ctx.lineTo(x, y); ctx.lineTo(x + s, y)
  // 右上
  ctx.moveTo(x + w - s, y); ctx.lineTo(x + w, y); ctx.lineTo(x + w, y + s)
  // 右下
  ctx.moveTo(x + w, y + h - s); ctx.lineTo(x + w, y + h); ctx.lineTo(x + w - s, y + h)
  // 左下
  ctx.moveTo(x + s, y + h); ctx.lineTo(x, y + h); ctx.lineTo(x, y + h - s)
  ctx.stroke()
  ctx.restore()
}

/** 绘制等距三面小立方体标记，复用 share-ring.vue 的口径图标语言。 */
export function drawIsoCube(
  ctx: CanvasRenderingContext2D,
  cx: number,
  cy: number,
  radius: number,
  topColor: string,
  leftColor: string,
  rightColor: string,
) {
  const dx = radius * 0.866
  const dy = radius * 0.5
  ctx.save()
  // 顶面
  ctx.fillStyle = topColor
  ctx.beginPath()
  ctx.moveTo(cx, cy - radius)
  ctx.lineTo(cx + dx, cy - dy)
  ctx.lineTo(cx, cy)
  ctx.lineTo(cx - dx, cy - dy)
  ctx.closePath()
  ctx.fill()
  // 左侧面
  ctx.fillStyle = leftColor
  ctx.beginPath()
  ctx.moveTo(cx - dx, cy - dy)
  ctx.lineTo(cx, cy)
  ctx.lineTo(cx, cy + radius)
  ctx.lineTo(cx - dx, cy + dy)
  ctx.closePath()
  ctx.fill()
  // 右侧面
  ctx.fillStyle = rightColor
  ctx.beginPath()
  ctx.moveTo(cx + dx, cy - dy)
  ctx.lineTo(cx, cy)
  ctx.lineTo(cx, cy + radius)
  ctx.lineTo(cx + dx, cy + dy)
  ctx.closePath()
  ctx.fill()
  ctx.restore()
}
