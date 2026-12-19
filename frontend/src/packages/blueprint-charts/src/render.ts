import {toPhysicalPoint} from './footprints'
import {spriteFrame} from './sprites'
import {summarizeBuildingInventory} from './inventory'
import {drawInventoryPanel, inventoryPanelSize} from './inventory-panel'
import {itemIconCoord, recipeProductIds} from './production'
import {chamferedRectPath, drawRegistrationTicks, ensureChartFonts, resolveFloorplanPalette, type ChartFonts, type FloorplanPalette} from './theme'
import type {BuildingInventory, ChartBuilding, ChartSegment, FloorplanArea, FloorplanLayer, FloorplanLayoutSummary, FloorplanScene, GridRect, RenderOptions, TiledRenderOptions} from './types'

// =============== 蓝图俯视图渲染器 ===============
// 说明：支持日间工程制图与夜间深空暗室两套配色，统一使用主应用自托管字体栈与右侧工程分析面板。
// 边界：图集保留零度朝向及每个模型相对于真实建筑原点的偏移（包括不对称模型）；自定义图层与图标的绘图状态各自隔离。

let atlasPromise: Promise<HTMLImageElement> | undefined
function loadAtlas() {
  if (!atlasPromise) {
    atlasPromise = new Promise<HTMLImageElement>((resolve, reject) => {
      const image = new Image()
      image.onload = () => resolve(image)
      image.onerror = () => reject(new Error('建筑俯视图集加载失败'))
      image.src = new URL('./assets/buildings.webp', import.meta.url).href
    }).catch((err: unknown) => { atlasPromise = undefined; throw err })
  }
  return atlasPromise
}

// 物品图鉴精灵图集为可选视觉增强；外部独立宿主未挂载该路径时静默降级为几何色标，不阻断出图。
let itemIconsPromise: Promise<HTMLImageElement | undefined> | undefined
function loadItemIcons() {
  if (!itemIconsPromise) {
    itemIconsPromise = new Promise<HTMLImageElement | undefined>(resolve => {
      const image = new Image()
      image.onload = () => resolve(image)
      image.onerror = () => resolve(undefined)
      image.src = './encyclopedia-icons/icons.webp'
    })
  }
  return itemIconsPromise
}

const ITEM_SPRITE_CELL = 64
/** 建筑俯视图集（buildings.webp）原生采样密度：每格 32 像素，原画材质模式下严格 1:1 无压缩绘制。 */
export const NATIVE_SPRITE_PIXELS_PER_GRID = 32
const DEFAULT_TILE_WIDTH = 2048
const DEFAULT_MAX_BAND_HEIGHT = 1024
const DEFAULT_MIN_BAND_HEIGHT = 128
const DEFAULT_MAX_BAND_RGB_BYTES = 24 * 1024 * 1024
const MAX_NATIVE_EDGE = 65536
const MAX_NATIVE_PIXELS = 1024 * 1024 * 1024
const DEFAULT_PREVIEW_EDGE = 3200
const DEFAULT_PREVIEW_PIXELS = 16 * 1024 * 1024

const heightBand = (height: number) => height < .45 ? 0 : height < 2.4 ? 1 : 2
export const defaultFloorplanLayers: Readonly<Record<FloorplanLayer, boolean>> = Object.freeze({
  grid: true, emptyRects: true, belts: true, sorters: true, buildings: true, stations: true,
  footprints: false, product: true, directions: false, recipeIcons: false,
})
type Project = (x: number, y: number) => {x: number; y: number}

function intersectsRect(a: GridRect, b: GridRect): boolean {
  return a.x < b.x + b.width && a.x + a.width > b.x && a.y < b.y + b.height && a.y + a.height > b.y
}

function defaultBandHeightFor(width: number, height: number): number {
  const byMem = Math.floor(DEFAULT_MAX_BAND_RGB_BYTES / Math.max(1, width * 3))
  return Math.max(1, Math.min(height, Math.max(DEFAULT_MIN_BAND_HEIGHT, Math.min(DEFAULT_MAX_BAND_HEIGHT, byMem))))
}

/** 解析建筑当前有效配方产物编号列表；兼容未携带 productItemIds 的旧缓存场景。 */
function resolvedBuildingProductIds(b: ChartBuilding): readonly number[] {
  if (b.productItemIds?.length) return b.productItemIds
  if (b.manufacturing && b.recipeId > 0) return recipeProductIds(b.recipeId, b.itemId)
  return []
}

/** 在指定矩形中心绘制单个物品图标（图鉴精灵未就绪时回退为几何菱标）。 */
function drawIconAtCenter(
  ctx: CanvasRenderingContext2D,
  itemIcons: HTMLImageElement | undefined,
  itemId: number,
  cx: number,
  cy: number,
  size: number,
  fallbackColor: string,
) {
  const coord = itemIconCoord(itemId)
  if (itemIcons && coord) {
    ctx.drawImage(
      itemIcons,
      coord[0], coord[1], ITEM_SPRITE_CELL, ITEM_SPRITE_CELL,
      cx - size / 2, cy - size / 2, size, size,
    )
    return
  }
  const r = size * 0.34
  ctx.fillStyle = fallbackColor
  ctx.beginPath()
  ctx.moveTo(cx, cy - r); ctx.lineTo(cx + r, cy); ctx.lineTo(cx, cy + r); ctx.lineTo(cx - r, cy)
  ctx.closePath()
  ctx.fill()
}

/**
 * 在生产设备真实视觉中心叠加同比缩放的正立产物图标（单产物独立徽标，多产物合并成组）。
 * 说明：
 * 1. 按建筑旋转及纬度投影后的长宽比自适应排布：2 产物在竖向精炼厂内采用 1×2 竖组，在横向化工厂/对撞机内采用 2×1 横组；3–4 产物采用 2×2 合组；
 * 2. 徽标、图标、切角与描边全部按建筑投影尺寸同比缩放；垂直堆叠的研究站按平面坐标去重，仅绘制顶层有效产物。
 */
function drawMachineRecipeIcons(
  ctx: CanvasRenderingContext2D,
  area: FloorplanArea,
  scale: number,
  project: Project,
  layers: typeof defaultFloorplanLayers,
  palette: FloorplanPalette,
  fonts: ChartFonts,
  itemIcons?: HTMLImageElement,
  clipRect?: GridRect,
) {
  const topBySpot = new Map<string, {building: ChartBuilding; productIds: number[]; highlighted: boolean}>()
  const cullMargin = scale * 10
  for (const b of area.buildings) {
    const productIds = resolvedBuildingProductIds(b)
    if (!productIds.length) continue
    if (clipRect) {
      const p = project(b.position.x, b.position.y)
      if (p.x + cullMargin < clipRect.x || p.x - cullMargin > clipRect.x + clipRect.width
        || p.y + cullMargin < clipRect.y || p.y - cullMargin > clipRect.y + clipRect.height) {
        continue
      }
    }
    const key = `${Math.round(b.position.x * 4)},${Math.round(b.position.y * 4)}`
    const prev = topBySpot.get(key)
    const merged = prev ? [...prev.productIds] : []
    for (const id of productIds) {
      if (!merged.includes(id)) merged.push(id)
    }
    topBySpot.set(key, {
      building: b,
      productIds: merged,
      highlighted: Boolean(prev?.highlighted || b.highlighted),
    })
  }
  if (!topBySpot.size) return

  ctx.save()
  ctx.imageSmoothingEnabled = true
  ctx.imageSmoothingQuality = 'high'

  for (const {building: b, productIds, highlighted} of topBySpot.values()) {
    const p = project(b.position.x, b.position.y)
    const frame = spriteFrame(b.modelKey)
    const angle = b.yaw * Math.PI / 180
    const cos = Math.cos(angle)
    const sin = Math.sin(angle)
    const absCos = Math.abs(cos)
    const absSin = Math.abs(sin)
    const renderEast = area.projection ? 1 : b.eastScale
    const east = Math.abs(renderEast)

    let cx = p.x
    let cy = p.y
    let boxW = 0.9 * east * scale
    let boxH = 1.2 * scale
    let minorSpan = Math.min(boxW, boxH)
    if (frame) {
      const [, , , , ox, oy, gridW, gridH] = frame
      const localCx = ox + gridW / 2
      const localCy = oy + gridH / 2
      cx = p.x + renderEast * (localCx * cos - localCy * sin) * scale
      cy = p.y + (localCx * sin + localCy * cos) * scale
      const spanX = gridW * Math.hypot(renderEast * cos, sin) * scale
      const spanY = gridH * Math.hypot(-renderEast * sin, cos) * scale
      minorSpan = Math.min(spanX, spanY)
      boxW = east * (gridW * absCos + gridH * absSin) * scale
      boxH = (gridW * absSin + gridH * absCos) * scale
    }

    const isHighlighted = Boolean(layers.product && highlighted)
    const borderColor = isHighlighted ? palette.machineIconHighlightBorder : palette.machineIconBorder
    const fallbackColor = isHighlighted ? palette.machineIconHighlightBorder : palette.accentProduction

    if (productIds.length === 1) {
      const badgeSize = minorSpan * 0.58
      if (badgeSize < 4) continue
      const bx = cx - badgeSize / 2
      const by = cy - badgeSize / 2
      const chamfer = Math.max(1.2, badgeSize * 0.14)

      chamferedRectPath(ctx, bx, by, badgeSize, badgeSize, chamfer)
      ctx.fillStyle = palette.machineIconBg
      ctx.fill()
      ctx.strokeStyle = borderColor
      ctx.lineWidth = Math.max(0.8, badgeSize * (isHighlighted ? 0.044 : 0.03))
      ctx.stroke()

      const iconSize = badgeSize >= 9 ? badgeSize * 0.84 : badgeSize * 0.92
      drawIconAtCenter(ctx, itemIcons, productIds[0], cx, cy, iconSize, fallbackColor)
      continue
    }

    // 多产物合组渲染：按设备实际投影长宽自适应横组（2×1）、竖组（1×2）或四格组（2×2），合并入同一切角徽章。
    const count = productIds.length
    const isTwo = count === 2
    const isVertical = isTwo && boxH > boxW * 1.15
    const cols = isTwo ? (isVertical ? 1 : 2) : 2
    const rows = isTwo ? (isVertical ? 2 : 1) : 2
    const gapRatio = 0.14
    const padRatio = 0.14
    const widthFactor = cols + (cols - 1) * gapRatio + padRatio * 2
    const heightFactor = rows + (rows - 1) * gapRatio + padRatio * 2

    const cell = Math.min(
      minorSpan * (isTwo ? 0.50 : 0.36),
      (boxW * 0.80) / widthFactor,
      (boxH * 0.80) / heightFactor,
    )
    if (cell < 3.5) continue

    const gap = cell * gapRatio
    const pad = cell * padRatio
    const badgeW = cell * widthFactor
    const badgeH = cell * heightFactor
    const minBadgeEdge = Math.min(badgeW, badgeH)
    const bx = cx - badgeW / 2
    const by = cy - badgeH / 2
    const chamfer = Math.max(1.2, minBadgeEdge * 0.14)

    chamferedRectPath(ctx, bx, by, badgeW, badgeH, chamfer)
    ctx.fillStyle = palette.machineIconBg
    ctx.fill()
    ctx.strokeStyle = borderColor
    ctx.lineWidth = Math.max(0.8, minBadgeEdge * (isHighlighted ? 0.044 : 0.03))
    ctx.stroke()

    // 组内极细分割线（仅徽标足够清晰时绘制，强化“多产物同组”视觉识别）
    if (minBadgeEdge >= 14) {
      ctx.beginPath()
      if (isTwo) {
        if (isVertical) {
          ctx.moveTo(bx + pad, cy)
          ctx.lineTo(bx + badgeW - pad, cy)
        } else {
          ctx.moveTo(cx, by + pad)
          ctx.lineTo(cx, by + badgeH - pad)
        }
      } else {
        ctx.moveTo(bx + pad, cy)
        ctx.lineTo(bx + badgeW - pad, cy)
        ctx.moveTo(cx, by + pad)
        ctx.lineTo(cx, count === 3 ? cy : by + badgeH - pad)
      }
      ctx.strokeStyle = palette.machineIconBorder
      ctx.globalAlpha = 0.42
      ctx.lineWidth = Math.max(0.6, minBadgeEdge * 0.02)
      ctx.stroke()
      ctx.globalAlpha = 1
    }

    const iconSize = cell >= 8 ? cell * 0.88 : cell * 0.94
    const overflowCount = count > 4 ? count - 3 : 0
    const visibleIds = overflowCount > 0 ? productIds.slice(0, 3) : productIds.slice(0, 4)

    visibleIds.forEach((itemId, idx) => {
      let col = idx % cols
      let row = Math.floor(idx / cols)
      let cellCx = bx + pad + col * (cell + gap) + cell / 2
      const cellCy = by + pad + row * (cell + gap) + cell / 2
      // 恰好 3 产物时，第 3 项居中排布在底行，构图对称平衡。
      if (count === 3 && idx === 2) {
        cellCx = cx
      }
      drawIconAtCenter(ctx, itemIcons, itemId, cellCx, cellCy, iconSize, fallbackColor)
    })

    if (overflowCount > 0 && cell >= 8) {
      const cellCx = bx + pad + 1 * (cell + gap) + cell / 2
      const cellCy = by + pad + 1 * (cell + gap) + cell / 2
      ctx.fillStyle = palette.textSecondary
      ctx.font = `700 ${Math.max(7, Math.round(cell * 0.56))}px ${fonts.display}`
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.fillText(`+${overflowCount}`, cellCx, cellCy + 0.5)
    }
  }
  ctx.restore()
}

function arrow(ctx: CanvasRenderingContext2D, x: number, y: number, dx: number, dy: number, size: number) {
  const length = Math.hypot(dx, dy)
  if (length < 1e-6) return
  const u = dx / length * size, v = dy / length * size
  ctx.moveTo(x - u - .55 * v, y - v + .55 * u)
  ctx.lineTo(x, y)
  ctx.lineTo(x - u + .55 * v, y - v - .55 * u)
}

function links(ctx: CanvasRenderingContext2D, rows: readonly ChartSegment[], project: Project,
               accept: (s: ChartSegment) => boolean, color: string, width: number, arrows: boolean) {
  ctx.beginPath()
  for (const seg of rows) {
    if (!accept(seg)) continue
    const a = project(seg.from.x, seg.from.y), b = project(seg.to.x, seg.to.y)
    const dx = b.x - a.x, dy = b.y - a.y
    ctx.moveTo(a.x, a.y); ctx.lineTo(b.x, b.y)
    if (Math.hypot(dx, dy) < .1) {
      // 竖直升降的带段或零跨度分拣器在俯视投影中是一个点。
      ctx.moveTo(a.x - .55, a.y); ctx.lineTo(a.x + .55, a.y)
    } else if (arrows) {
      arrow(ctx, a.x + .72 * dx, a.y + .72 * dy, dx, dy, Math.min(3.7, Math.hypot(dx, dy) * .36))
    }
  }
  ctx.strokeStyle = color; ctx.lineWidth = width; ctx.stroke()
}

function tag(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  label: string,
  bg: string,
  border: string,
  textColor: string,
  box: GridRect,
  fonts: ChartFonts,
) {
  ctx.save()
  ctx.font = `600 10.5px ${fonts.ui}`
  const width = ctx.measureText(label).width + 10
  const height = 17
  x = Math.max(box.x + 2, Math.min(box.x + box.width - width - 2, x))
  y = Math.max(box.y + 2, Math.min(box.y + box.height - height - 2, y))
  ctx.fillStyle = bg
  ctx.fillRect(x, y, width, height)
  if (border !== bg) {
    ctx.strokeStyle = border
    ctx.lineWidth = 1
    ctx.strokeRect(x + 0.5, y + 0.5, width - 1, height - 1)
  }
  ctx.textBaseline = 'middle'
  ctx.textAlign = 'left'
  ctx.fillStyle = textColor
  ctx.fillText(label, x + 5, y + height / 2 + 0.5)
  ctx.restore()
}

/** 沿当前投影路径描绘单个网格矩形（无纬向投影时为正矩形，启用高纬保角投影时沿左右经线平滑收窄）。 */
function traceProjectedRect(
  ctx: CanvasRenderingContext2D,
  project: Project,
  x: number,
  y: number,
  width: number,
  height: number,
  curved: boolean,
) {
  const steps = curved ? Math.max(2, Math.ceil(height / 4)) : 1
  ctx.beginPath()
  const start = project(x, y)
  ctx.moveTo(start.x, start.y)
  for (let i = 1; i <= steps; i++) {
    const pt = project(x, y + (height * i) / steps)
    ctx.lineTo(pt.x, pt.y)
  }
  const topRight = project(x + width, y + height)
  ctx.lineTo(topRight.x, topRight.y)
  for (let i = steps - 1; i >= 0; i--) {
    const pt = project(x + width, y + (height * i) / steps)
    ctx.lineTo(pt.x, pt.y)
  }
  ctx.closePath()
}

function traceMeridian(ctx: CanvasRenderingContext2D, project: Project, x: number, height: number, curved: boolean) {
  const steps = curved ? Math.max(2, Math.ceil(height / 4)) : 1
  const a = project(x, 0)
  ctx.moveTo(a.x, a.y)
  for (let i = 1; i <= steps; i++) {
    const pt = project(x, (height * i) / steps)
    ctx.lineTo(pt.x, pt.y)
  }
}

function gridLines(
  ctx: CanvasRenderingContext2D,
  box: GridRect,
  area: FloorplanArea,
  scale: number,
  project: Project,
  palette: FloorplanPalette,
  fonts: ChartFonts,
) {
  const curved = Boolean(area.projection)
  const target = 52 / scale, base = 10 ** Math.floor(Math.log10(target))
  const step = Math.max(1, ([1, 2, 5, 10].find(v => v * base >= target) ?? 10) * base)
  const majorEvery = step * 5
  ctx.save()
  ctx.font = `500 10px ${fonts.display}`
  ctx.fillStyle = palette.gridText
  ctx.lineWidth = 1

  // 细网格线与主网格线分开描边，提升大跨度读数辨识度
  ctx.beginPath()
  for (let x = 0; x <= area.width; x += step) {
    if (x % majorEvery === 0) continue
    traceMeridian(ctx, project, x, area.height, curved)
  }
  for (let y = 0; y <= area.height; y += step) {
    if (y % majorEvery === 0) continue
    const a = project(0, y), b = project(area.width, y)
    ctx.moveTo(a.x, a.y); ctx.lineTo(b.x, b.y)
  }
  ctx.strokeStyle = palette.gridLine
  ctx.stroke()

  ctx.beginPath()
  for (let x = 0; x <= area.width; x += majorEvery) {
    traceMeridian(ctx, project, x, area.height, curved)
  }
  for (let y = 0; y <= area.height; y += majorEvery) {
    const a = project(0, y), b = project(area.width, y)
    ctx.moveTo(a.x, a.y); ctx.lineTo(b.x, b.y)
  }
  ctx.strokeStyle = palette.gridMajorLine
  ctx.stroke()

  // 坐标刻度使用 Oxanium 等宽数字
  ctx.textBaseline = 'top'
  ctx.textAlign = 'center'
  for (let x = 0; x <= area.width; x += step) {
    const a = project(x, 0)
    ctx.fillText(String(x), a.x, Math.min(box.y + box.height + 5, a.y + 5))
  }
  ctx.textBaseline = 'middle'
  ctx.textAlign = 'right'
  for (let y = 0; y <= area.height; y += step) {
    const a = project(0, y)
    ctx.fillText(String(y), a.x - 6, a.y)
  }
  ctx.restore()
}

function drawArea(
  ctx: CanvasRenderingContext2D,
  area: FloorplanArea,
  scene: FloorplanScene,
  box: GridRect,
  options: RenderOptions,
  layers: typeof defaultFloorplanLayers,
  palette: FloorplanPalette,
  fonts: ChartFonts,
  atlas?: HTMLImageElement,
  itemIcons?: HTMLImageElement,
  forcedScale?: number,
  clipRect?: GridRect,
) {
  const bounds = area.bounds
  const scale = forcedScale ?? Math.min(box.width / Math.max(1, bounds.width), box.height / Math.max(1, bounds.height))
  const left = box.x + (box.width - bounds.width * scale) / 2 - bounds.x * scale
  const bottom = box.y + (box.height + bounds.height * scale) / 2 + bounds.y * scale
  const curved = Boolean(area.projection)
  const project: Project = (x, y) => {
    const pt = toPhysicalPoint(x, y, area.projection)
    return {x: left + pt.x * scale, y: bottom - pt.y * scale}
  }
  const origin = project(0, area.height)
  const plateW = area.width * scale
  const plateH = area.height * scale

  // 分块渲染空间剔除：若当前分块与该 Area 含刻度的外接框完全不相交，直接跳过。
  if (clipRect && !intersectsRect(clipRect, {x: box.x - 42, y: box.y - 24, width: box.width + 64, height: box.height + 48})) {
    return
  }

  // 地图底板 + 工程网格（高纬蓝图沿真实纬圈保角收窄，消除建筑横向拉伸挤压）
  ctx.fillStyle = palette.mapBg
  if (curved) {
    traceProjectedRect(ctx, project, 0, 0, area.width, area.height, true)
    ctx.fill()
  } else {
    ctx.fillRect(origin.x, origin.y, plateW, plateH)
  }
  if (layers.grid) gridLines(ctx, box, area, scale, project, palette, fonts)

  const buildingMargin = scale * 12
  const inTile = (x: number, y: number, margin: number): boolean => !clipRect || (
    x + margin >= clipRect.x && x - margin <= clipRect.x + clipRect.width
    && y + margin >= clipRect.y && y - margin <= clipRect.y + clipRect.height
  )

  ctx.save()
  try {
    ctx.beginPath(); ctx.rect(box.x, box.y, box.width, box.height); ctx.clip()
    if (layers.emptyRects) {
      for (const [index, r] of area.emptyRects.entries()) {
        ctx.fillStyle = index ? palette.emptyFillSub : palette.emptyFillMain
        ctx.strokeStyle = index ? palette.emptyStrokeSub : palette.emptyStrokeMain
        ctx.lineWidth = index ? 1 : 1.6
        ctx.setLineDash(index ? [4, 3] : [])
        if (curved) {
          traceProjectedRect(ctx, project, r.x, r.y, r.width, r.height, true)
          ctx.fill()
          ctx.stroke()
        } else {
          const a = project(r.x, r.y + r.height)
          ctx.fillRect(a.x, a.y, r.width * scale, r.height * scale)
          ctx.strokeRect(a.x, a.y, r.width * scale, r.height * scale)
        }
      }
      ctx.setLineDash([])
    }
    const beltWidth = Math.max(1, Math.min(5, scale * .25))
    if (layers.belts) {
      for (const [height, colors] of palette.beltColors.entries()) {
        for (const [lv, color] of colors.entries()) {
          links(ctx, area.belts, project, s => s.itemId === 2001 + lv && heightBand(Math.max(s.from.z, s.to.z)) === height,
            color, beltWidth, layers.directions)
        }
      }
      for (const node of area.isolatedBelts) {
        const p = project(node.position.x, node.position.y), angle = node.yaw * Math.PI / 180
        ctx.save(); ctx.translate(p.x, p.y); ctx.rotate(angle)
        ctx.fillStyle = palette.beltColors[heightBand(node.position.z)][node.itemId - 2001]
        ctx.fillRect(-scale * .28, -scale * .44, scale * .56, scale * .88)
        if (layers.directions) {
          ctx.beginPath(); arrow(ctx, 0, -scale * .22, 0, -1, scale * .35)
          ctx.strokeStyle = palette.directionArrow; ctx.lineWidth = 1; ctx.stroke()
        }
        ctx.restore()
      }
      for (const link of area.transfers) {
        const p = project(link.position.x, link.position.y)
        ctx.fillStyle = palette.transferDot; ctx.beginPath(); ctx.arc(p.x, p.y, 3, 0, Math.PI * 2); ctx.fill()
        tag(ctx, p.x + 4, p.y - 14, `↔ ${link.otherArea}`, palette.transferTagBg, palette.transferTagBorder, palette.transferTagText, box, fonts)
      }
    }
    if (layers.sorters) {
      for (let lv = 0; lv < palette.sorterColors.length; lv++) {
        links(ctx, area.sorters, project, s => s.itemId === 2011 + lv, palette.sorterColors[lv], Math.max(1, beltWidth * .58),
          layers.directions || scale >= 10)
      }
    }
    if (layers.product && scene.product) {
      links(ctx, area.belts, project, s => s.highlighted, palette.productCasing, beltWidth + 2, false)
      links(ctx, area.belts, project, s => s.highlighted, palette.productCore, Math.max(.8, beltWidth * .52), layers.directions)
      links(ctx, area.sorters, project, s => s.highlighted, palette.productSorter, Math.max(1, beltWidth * .8), true)
      for (const node of area.isolatedBelts) {
        if (!node.highlighted) continue
        const p = project(node.position.x, node.position.y)
        ctx.save(); ctx.translate(p.x, p.y); ctx.rotate(node.yaw * Math.PI / 180)
        ctx.fillStyle = palette.productCore; ctx.strokeStyle = palette.productCasing; ctx.lineWidth = 1
        ctx.fillRect(-scale * .25, -scale * .4, scale * .5, scale * .8); ctx.strokeRect(-scale * .25, -scale * .4, scale * .5, scale * .8)
        ctx.restore()
      }
    }
    for (const b of area.buildings) {
      const p = project(b.position.x, b.position.y)
      if (!inTile(p.x, p.y, buildingMargin)) continue
      const frame = spriteFrame(b.modelKey)
      if (layers.buildings) {
        // 屏幕 Y 向下，建筑和偏离原点的模型图都随正 yaw 顺时针旋转；启用高纬保角投影时按 1:1 真实比例绘制。
        const spriteEast = curved ? 1 : b.eastScale
        ctx.save()
        let custom = false
        try {
          ctx.translate(p.x, p.y)
          ctx.scale(spriteEast, 1)
          ctx.rotate(b.yaw * Math.PI / 180)
          if (options.drawBuilding) {
            ctx.save()
            try { custom = options.drawBuilding(ctx, b, scale) } finally { ctx.restore() }
          }
          if (!custom && atlas && frame) {
            const [sx, sy, w, h, offsetX, offsetY, gridW, gridH] = frame
            ctx.drawImage(atlas, sx, sy, w, h, offsetX * scale, offsetY * scale, gridW * scale, gridH * scale)
          } else if (!custom) {
            ctx.fillStyle = palette.unknownFill; ctx.fillRect(-scale * .45, -scale * .6, scale * .9, scale * 1.2)
          }
        } finally { ctx.restore() }
        if (!frame && !custom && scale >= 9) {
          tag(ctx, p.x + 3, p.y, `#${b.itemId}`, palette.unknownTagBg, palette.unknownTagBorder, palette.unknownTagText, box, fonts)
        }
      }
      if (layers.footprints) {
        ctx.fillStyle = palette.footprintFill; ctx.strokeStyle = palette.footprintStroke; ctx.lineWidth = .8
        for (const polygon of b.polygons) {
          ctx.beginPath()
          for (let i = 0; i < polygon.length; i += 2) {
            const pt = project(polygon[i], polygon[i + 1])
            if (!i) ctx.moveTo(pt.x, pt.y); else ctx.lineTo(pt.x, pt.y)
          }
          ctx.closePath(); ctx.fill(); ctx.stroke()
        }
      }
      if (layers.product && b.highlighted && !(layers.recipeIcons && resolvedBuildingProductIds(b).length > 0)) {
        ctx.fillStyle = palette.productDiamondFill; ctx.strokeStyle = palette.productDiamondStroke; ctx.lineWidth = 1.1
        const s = Math.max(2, Math.min(7, scale * .42))
        ctx.beginPath(); ctx.moveTo(p.x, p.y - s); ctx.lineTo(p.x + s, p.y); ctx.lineTo(p.x, p.y + s); ctx.lineTo(p.x - s, p.y)
        ctx.closePath(); ctx.fill(); ctx.stroke()
      }
      if (layers.directions && layers.buildings) {
        const dirEast = curved ? 1 : b.eastScale
        const angle = b.yaw * Math.PI / 180, dx = dirEast * Math.sin(angle), dy = -Math.cos(angle)
        const size = Math.max(4, Math.min(16, scale * 1.2))
        ctx.beginPath(); ctx.moveTo(p.x, p.y); ctx.lineTo(p.x + size * dx, p.y + size * dy)
        arrow(ctx, p.x + size * dx, p.y + size * dy, dx, dy, size * .4)
        ctx.strokeStyle = palette.directionArrow; ctx.lineWidth = 1.5; ctx.stroke()
      }
    }
    if (layers.recipeIcons) {
      drawMachineRecipeIcons(ctx, area, scale, project, layers, palette, fonts, itemIcons, clipRect)
    }
    if (layers.stations) for (const b of area.buildings) {
      if (b.stationNumber === undefined) continue
      const p = project(b.position.x, b.position.y)
      const stationEast = curved ? 1 : Math.abs(b.eastScale)
      const rx = Math.max(3, scale * 2.8 * stationEast)
      const ry = Math.max(3, scale * 2.8)
      ctx.beginPath(); ctx.ellipse(p.x, p.y, rx, ry, 0, 0, Math.PI * 2)
      ctx.strokeStyle = palette.stationRing; ctx.lineWidth = 2; ctx.stroke()
      tag(ctx, p.x + scale * 2 * stationEast, p.y - ry, `塔 ${b.stationNumber}`, palette.stationTagBg, palette.stationTagBorder, palette.stationTagText, box, fonts)
    }
    const hole = area.emptyRects[0]
    if (layers.emptyRects && hole) {
      const a = project(hole.x, hole.y + hole.height)
      tag(ctx, a.x + 3, a.y + 3, `最大空框 ${hole.width} × ${hole.height} 格`, palette.emptyTagBg, palette.emptyTagBorder, palette.emptyTagText, box, fonts)
    }
    for (const overlay of options.overlays ?? []) {
      ctx.save()
      try { overlay.draw(ctx, area, scene, project, scale) } finally { ctx.restore() }
    }
  } finally { ctx.restore() }

  // 外框细线与工程四角定位标放在最上层，保持清晰边界
  if (plateW > 4 && plateH > 4) {
    ctx.save()
    ctx.strokeStyle = palette.mapFrame
    ctx.lineWidth = 1
    if (curved) {
      traceProjectedRect(ctx, project, 0, 0, area.width, area.height, true)
      ctx.stroke()
    } else {
      ctx.strokeRect(origin.x + 0.5, origin.y + 0.5, plateW - 1, plateH - 1)
      drawRegistrationTicks(ctx, origin.x, origin.y, plateW, plateH, 7, palette.mapTickAccent)
    }
    ctx.restore()
  }
}

/** 绘制底部图形化图例（实际几何色标 + 说明文字，替代纯文字描述）。 */
function drawLegendBar(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  maxWidth: number,
  layers: typeof defaultFloorplanLayers,
  scene: FloorplanScene,
  palette: FloorplanPalette,
  fonts: ChartFonts,
) {
  type Swatch = 'empty' | 'station' | 'product' | 'recipeIcons' | 'direction'
  const items: {swatch: Swatch; label: string}[] = []
  const spaceLabel = scene.occupancy === 'production' ? '无生产设备或物流塔' : '无已识别固定建筑'
  if (layers.emptyRects) items.push({swatch: 'empty', label: spaceLabel})
  if (layers.stations) items.push({swatch: 'station', label: '物流塔'})
  if (layers.product && scene.product) items.push({swatch: 'product', label: `${scene.product.name}出料`})
  if (layers.recipeIcons) items.push({swatch: 'recipeIcons', label: '设备产物图标'})
  if (layers.directions) items.push({swatch: 'direction', label: '建筑朝向与物流方向'})
  if (!items.length) return

  ctx.save()
  ctx.font = `400 11px ${fonts.ui}`
  ctx.textBaseline = 'middle'
  ctx.textAlign = 'left'
  let cursor = x
  const limit = x + maxWidth

  for (const item of items) {
    const labelW = ctx.measureText(item.label).width
    const swatchW = item.swatch === 'product' || item.swatch === 'direction' ? 16 : 11
    const needW = swatchW + 6 + labelW
    if (cursor + needW > limit && cursor > x) break

    if (item.swatch === 'empty') {
      ctx.fillStyle = palette.emptyFillMain
      ctx.fillRect(cursor, y - 5, 10, 10)
      ctx.strokeStyle = palette.emptyStrokeMain
      ctx.lineWidth = 1.2
      ctx.strokeRect(cursor + 0.5, y - 4.5, 9, 9)
    } else if (item.swatch === 'station') {
      ctx.beginPath()
      ctx.arc(cursor + 5, y, 4.5, 0, Math.PI * 2)
      ctx.strokeStyle = palette.stationRing
      ctx.lineWidth = 1.8
      ctx.stroke()
    } else if (item.swatch === 'product') {
      ctx.beginPath(); ctx.moveTo(cursor, y); ctx.lineTo(cursor + 15, y)
      ctx.strokeStyle = palette.productCasing; ctx.lineWidth = 4; ctx.stroke()
      ctx.beginPath(); ctx.moveTo(cursor + 1, y); ctx.lineTo(cursor + 14, y)
      ctx.strokeStyle = palette.productCore; ctx.lineWidth = 1.5; ctx.stroke()
    } else if (item.swatch === 'recipeIcons') {
      chamferedRectPath(ctx, cursor, y - 5.5, 11, 11, 2)
      ctx.fillStyle = palette.machineIconBg
      ctx.fill()
      ctx.strokeStyle = palette.machineIconHighlightBorder
      ctx.lineWidth = 1
      ctx.stroke()
      ctx.fillStyle = palette.accentProduction
      ctx.beginPath()
      ctx.arc(cursor + 5.5, y, 2.2, 0, Math.PI * 2)
      ctx.fill()
    } else {
      ctx.beginPath(); ctx.moveTo(cursor, y); ctx.lineTo(cursor + 14, y)
      arrow(ctx, cursor + 14, y, 1, 0, 4.5)
      ctx.strokeStyle = palette.directionArrow; ctx.lineWidth = 1.4; ctx.stroke()
    }

    ctx.fillStyle = palette.textSecondary
    ctx.fillText(item.label, cursor + swatchW + 6, y + 0.5)
    cursor += needW + 18
  }
  ctx.restore()
}

interface InternalLayout {
  readonly summary: FloorplanLayoutSummary
  readonly areas: readonly FloorplanArea[]
  readonly title: string
  readonly pure: boolean
  readonly palette: FloorplanPalette
  readonly layers: typeof defaultFloorplanLayers
  readonly inventory?: BuildingInventory
  readonly panel?: {width: number; height: number}
  readonly width: number
  readonly height: number
  readonly mapWidth: number
  readonly columns: number
  readonly rows: number
  readonly cellWidth: number
  readonly cellHeight: number
  readonly headerBottom: number
  readonly stageTop: number
  readonly footerHeight: number
  readonly panelGap: number
  readonly rightMargin: number
  readonly forcedScale?: number
}

interface RenderResources {
  readonly fonts: ChartFonts
  readonly atlas?: HTMLImageElement
  readonly itemIcons?: HTMLImageElement
}

function computeFloorplanLayout(scene: FloorplanScene, options: RenderOptions = {}): InternalLayout {
  const areas = options.areaIndex === undefined ? scene.areas : scene.areas.filter(a => a.index === options.areaIndex)
  if (!areas.length && options.areaIndex !== undefined) throw new Error(`蓝图中没有 Area ${options.areaIndex}`)
  const palette = resolveFloorplanPalette(options.theme ?? 'light')
  const layers = {...defaultFloorplanLayers, ...options.layers}
  const pure = Boolean(options.pure)
  const inventory = !pure && options.buildingList ? summarizeBuildingInventory(areas) : undefined
  const headerBottom = pure ? 0 : 68
  const stageTop = pure ? 12 : 78
  const footerHeight = pure ? 12 : 32
  const panelGap = 16
  const rightMargin = 16
  const title = options.title ?? scene.title
  const multiAreaLabel = scene.areas.length > 1 ? 20 : 0

  if (options.nativeScale) {
    // 原画材质模式：严格锁定每格 32px（与 buildings.webp 原生采样 1:1），画幅按实际边界自然展开不压缩。
    const columns = Math.max(1, Math.ceil(Math.sqrt(areas.length)))
    const rows = Math.max(1, Math.ceil(areas.length / columns))
    let maxBoundW = 1
    let maxBoundH = 1
    for (const area of areas) {
      maxBoundW = Math.max(maxBoundW, Math.max(1, area.bounds.width))
      maxBoundH = Math.max(maxBoundH, Math.max(1, area.bounds.height))
    }
    const cellWidth = Math.ceil(maxBoundW * NATIVE_SPRITE_PIXELS_PER_GRID) + 50
    const cellHeight = Math.ceil(maxBoundH * NATIVE_SPRITE_PIXELS_PER_GRID) + multiAreaLabel + 20
    const mapWidth = columns * cellWidth
    // 右侧工程面板在原画模式下采用受控高分参考宽（1600–3600），保持清晰易读而不随巨幅图纸过度膨胀。
    const panelRefWidth = Math.min(3600, Math.max(1600, Math.round(mapWidth / 0.66)))
    const panel = inventory && inventoryPanelSize(panelRefWidth, inventory, areas, scene.product?.id)
    const width = Math.max(240, Math.ceil(panel ? mapWidth + panelGap + panel.width + rightMargin : mapWidth))
    const height = Math.max(
      360,
      Math.ceil(stageTop + rows * cellHeight + footerHeight),
      Math.ceil((panel?.height ?? 0) + stageTop + footerHeight),
    )
    if (![width, height].every(n => Number.isSafeInteger(n) && n >= 240 && n <= MAX_NATIVE_EDGE) || width * height > MAX_NATIVE_PIXELS) {
      throw new Error(`原画材质尺寸（${width} × ${height} px）超过安全拼接上限，请按分区（Area）分别导出`)
    }
    const tileWidth = Math.min(width, DEFAULT_TILE_WIDTH)
    const bandHeight = defaultBandHeightFor(width, height)
    const tileCount = Math.ceil(width / tileWidth) * Math.ceil(height / bandHeight)
    return {
      summary: {
        width,
        height,
        pixelsPerGrid: NATIVE_SPRITE_PIXELS_PER_GRID,
        nativeScale: true,
        tileWidth,
        bandHeight,
        tileCount,
      },
      areas,
      title,
      pure,
      palette,
      layers,
      inventory,
      panel,
      width,
      height,
      mapWidth,
      columns,
      rows,
      cellWidth,
      cellHeight: (height - stageTop - footerHeight) / rows,
      headerBottom,
      stageTop,
      footerHeight,
      panelGap,
      rightMargin,
      forcedScale: NATIVE_SPRITE_PIXELS_PER_GRID,
    }
  }

  const width = options.width ?? 1440
  const panel = inventory && inventoryPanelSize(width, inventory, areas, scene.product?.id)
  const mapWidth = panel ? width - panel.width - panelGap - rightMargin : width
  const columns = Math.max(1, Math.min(Math.floor(mapWidth / 320) || 1, Math.ceil(Math.sqrt(areas.length))))
  const rows = Math.max(1, Math.ceil(areas.length / columns))
  const natural = areas.length === 1
    ? mapWidth * Math.max(1, areas[0].bounds.height) / Math.max(1, areas[0].bounds.width)
    : rows * mapWidth / columns * .72
  const chromePadding = pure ? 44 : 126
  const height = options.height ?? Math.min(4096, Math.max(pure ? 280 : 360, Math.round(natural + chromePadding), Math.ceil((panel?.height ?? 0) + stageTop + footerHeight)))
  if (![width, height].every(n => Number.isSafeInteger(n) && n >= 240 && n <= 8192) || width * height > 32 * 1024 * 1024) {
    throw new Error('图表边长须在 240 到 8192 像素之间，总面积上限为 32 兆像素')
  }
  const cellWidth = mapWidth / columns
  const cellHeight = (height - stageTop - footerHeight) / rows
  if (cellWidth < 64 || cellHeight < 56) throw new Error('分区数量超出此画布可读范围，请增大画布或指定 areaIndex')

  const first = areas[0]
  const sampleScale = first
    ? Math.min((cellWidth - 50) / Math.max(1, first.bounds.width), (cellHeight - multiAreaLabel - 20) / Math.max(1, first.bounds.height))
    : 1
  const tileWidth = Math.min(width, DEFAULT_TILE_WIDTH)
  const bandHeight = defaultBandHeightFor(width, height)
  const tileCount = Math.ceil(width / tileWidth) * Math.ceil(height / bandHeight)
  return {
    summary: {
      width,
      height,
      pixelsPerGrid: Number(sampleScale.toFixed(2)),
      nativeScale: false,
      tileWidth,
      bandHeight,
      tileCount,
    },
    areas,
    title,
    pure,
    palette,
    layers,
    inventory,
    panel,
    width,
    height,
    mapWidth,
    columns,
    rows,
    cellWidth,
    cellHeight,
    headerBottom,
    stageTop,
    footerHeight,
    panelGap,
    rightMargin,
  }
}

/** 预先计算蓝图俯视图的最终像素尺寸、每格采样密度与推荐拼接分块数（纯计算，不分配画布）。 */
export function planFloorplanLayout(scene: FloorplanScene, options: RenderOptions = {}): FloorplanLayoutSummary {
  return computeFloorplanLayout(scene, options).summary
}

async function loadRenderResources(layout: InternalLayout): Promise<RenderResources> {
  const [fonts, atlas, itemIcons] = await Promise.all([
    ensureChartFonts(),
    (layout.layers.buildings || layout.inventory) && layout.areas.some(a => a.buildings.length) ? loadAtlas() : Promise.resolve(undefined),
    layout.inventory || layout.layers.recipeIcons ? loadItemIcons() : Promise.resolve(undefined),
  ])
  return {fonts, atlas, itemIcons}
}

function paintFloorplan(
  ctx: CanvasRenderingContext2D,
  layout: InternalLayout,
  scene: FloorplanScene,
  options: RenderOptions,
  resources: RenderResources,
  clipRect?: GridRect,
) {
  const {width, height, mapWidth, columns, cellWidth, cellHeight, headerBottom, stageTop, footerHeight, rightMargin, palette, layers, inventory, panel, title, pure, areas, forcedScale} = layout
  const {fonts, atlas, itemIcons} = resources

  // 图纸底色与顶栏标题区（纯净画幅模式跳过顶栏与底部图例，最大化展示工程图本体）
  if (!clipRect) {
    ctx.fillStyle = palette.sheetBg
    ctx.fillRect(0, 0, width, height)
  }

  if (!pure && (!clipRect || clipRect.y <= headerBottom + 4)) {
    ctx.textBaseline = 'alphabetic'
    ctx.textAlign = 'left'
    ctx.font = `700 21px ${fonts.ui}`
    ctx.fillStyle = palette.textPrimary
    ctx.fillText(title, 18, 32, width - 36)

    const {product, stats} = scene
    const subtitle: string[] = []
    if (product?.baseProductionPerMinute != null) {
      subtitle.push(`${product.name}基础满载 ${Number(product.baseProductionPerMinute.toFixed(2))} 个/分`)
    }
    if (areas.length === 1) subtitle.push(`${areas[0].width} × ${areas[0].height} 格`)
    if (layout.summary.nativeScale) subtitle.push(`原画材质 ${NATIVE_SPRITE_PIXELS_PER_GRID}px/格`)
    subtitle.push(`全图 ${stats.stations} 座物流塔`, `${stats.machines} 台生产设备`)
    ctx.font = `400 12.5px ${fonts.ui}`
    ctx.fillStyle = palette.textSecondary
    ctx.fillText(subtitle.join('   ·   '), 18, 54, width - 36)

    ctx.fillStyle = palette.headerDivider
    ctx.fillRect(16, headerBottom, width - 32, 1)
  }

  // 左侧俯视图分区绘制
  const labelHeight = scene.areas.length > 1 ? 20 : 0
  areas.forEach((area, i) => {
    const left = i % columns * cellWidth
    const top = stageTop + Math.floor(i / columns) * cellHeight
    if (clipRect && !intersectsRect(clipRect, {x: left, y: top, width: cellWidth, height: cellHeight})) {
      return
    }
    if (labelHeight && (!clipRect || clipRect.y <= top + labelHeight + 4)) {
      ctx.textBaseline = 'alphabetic'
      ctx.textAlign = 'left'
      ctx.fillStyle = palette.textSecondary
      ctx.font = `600 11.5px ${fonts.display}`
      ctx.fillText(`Area ${area.index}  ·  ${area.width} × ${area.height} 格`, left + 18, top + 12)
    }
    drawArea(
      ctx, area, scene,
      {x: left + 38, y: top + labelHeight, width: cellWidth - 50, height: cellHeight - labelHeight - 20},
      options, layers, palette, fonts, atlas, itemIcons, forcedScale, clipRect,
    )
  })

  // 右侧蓝图工程分析面板
  if (inventory && panel) {
    const panelRect: GridRect = {x: width - panel.width - rightMargin, y: stageTop, width: panel.width, height: height - stageTop - footerHeight}
    if (!clipRect || intersectsRect(clipRect, panelRect)) {
      drawInventoryPanel(
        ctx,
        inventory,
        panelRect,
        {
          scene,
          areas,
          scope: options.areaIndex === undefined ? '全图' : `Area ${options.areaIndex}`,
          isFullScene: options.areaIndex === undefined,
        },
        palette,
        fonts,
        atlas,
        itemIcons,
      )
    }
  }

  // 底部图形化图例
  if (!pure && (!clipRect || clipRect.y + clipRect.height >= height - footerHeight - 4)) {
    drawLegendBar(ctx, 18, height - 15, mapWidth - 32, layers, scene, palette, fonts)
  }
}

/** 将一个分析结果绘成新 Canvas。原画模式下超出安全预览尺寸时自动按等比安全预览画布呈现，完整无损原画请用 renderFloorplanTiled 分块拼接导出。 */
export async function renderFloorplan(scene: FloorplanScene, options: RenderOptions = {}): Promise<HTMLCanvasElement> {
  const layout = computeFloorplanLayout(scene, options)
  const resources = await loadRenderResources(layout)

  let canvasW = layout.width
  let canvasH = layout.height
  let previewScale = 1
  if (options.nativeScale) {
    const maxEdge = options.maxPreviewEdge ?? DEFAULT_PREVIEW_EDGE
    const edgeRatio = Math.min(1, maxEdge / Math.max(layout.width, layout.height))
    const areaRatio = layout.width * layout.height > DEFAULT_PREVIEW_PIXELS
      ? Math.sqrt(DEFAULT_PREVIEW_PIXELS / (layout.width * layout.height))
      : 1
    previewScale = Math.min(edgeRatio, areaRatio)
    if (previewScale < 1) {
      canvasW = Math.max(240, Math.round(layout.width * previewScale))
      canvasH = Math.max(240, Math.round(layout.height * previewScale))
    }
  }

  const canvas = document.createElement('canvas')
  canvas.width = canvasW
  canvas.height = canvasH
  canvas.setAttribute('role', 'img')
  canvas.setAttribute('aria-label', `${layout.title}俯视图，${scene.stats.entities} 个实体` + (layout.inventory ? `，附 ${layout.inventory.rows.length} 种建筑清单` : ''))
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('当前环境无法创建 Canvas 2D 上下文')

  if (previewScale < 1) {
    ctx.fillStyle = layout.palette.sheetBg
    ctx.fillRect(0, 0, canvasW, canvasH)
    ctx.save()
    ctx.scale(previewScale, previewScale)
    paintFloorplan(ctx, layout, scene, options, resources)
    ctx.restore()
  } else {
    paintFloorplan(ctx, layout, scene, options, resources)
  }
  return canvas
}

const canvasToLosslessPngBlob = (canvas: HTMLCanvasElement): Promise<Blob> =>
  new Promise((resolve, reject) => {
    canvas.toBlob(blob => {
      if (blob) resolve(blob)
      else reject(new Error('PNG 分块图像编码失败'))
    }, 'image/png')
  })

/**
 * 强制分块无损渲染：严格按行带自上而下、从左到右逐块绘制 1:1 原画贴图并编码为无损 PNG 分块。
 * 边界：仅复用单个小尺寸离屏画布，避免超大蓝图突破浏览器 Canvas 尺寸与内存上限；每块之间让出主线程保持界面可响应。
 */
export async function renderFloorplanTiled(scene: FloorplanScene, options: TiledRenderOptions): Promise<FloorplanLayoutSummary> {
  options.signal?.throwIfAborted()
  const layout = computeFloorplanLayout(scene, options)
  const resources = await loadRenderResources(layout)
  options.signal?.throwIfAborted()

  const tileWidth = Math.max(128, Math.min(layout.width, options.tileWidth ?? layout.summary.tileWidth))
  const bandHeight = Math.max(64, Math.min(layout.height, options.bandHeight ?? layout.summary.bandHeight))
  const cols = Math.ceil(layout.width / tileWidth)
  const rows = Math.ceil(layout.height / bandHeight)
  const total = cols * rows

  const tileCanvas = document.createElement('canvas')
  const ctx = tileCanvas.getContext('2d')
  if (!ctx) throw new Error('当前环境无法创建分块 Canvas 2D 上下文')

  let index = 0
  for (let ty = 0; ty < layout.height; ty += bandHeight) {
    const th = Math.min(bandHeight, layout.height - ty)
    for (let tx = 0; tx < layout.width; tx += tileWidth) {
      options.signal?.throwIfAborted()
      const tw = Math.min(tileWidth, layout.width - tx)
      if (tileCanvas.width !== tw) tileCanvas.width = tw
      if (tileCanvas.height !== th) tileCanvas.height = th

      ctx.setTransform(1, 0, 0, 1, 0, 0)
      ctx.fillStyle = layout.palette.sheetBg
      ctx.fillRect(0, 0, tw, th)
      ctx.save()
      ctx.translate(-tx, -ty)
      paintFloorplan(ctx, layout, scene, options, resources, {x: tx, y: ty, width: tw, height: th})
      ctx.restore()

      const blob = await canvasToLosslessPngBlob(tileCanvas)
      options.signal?.throwIfAborted()
      index++
      await options.onTile({x: tx, y: ty, width: tw, height: th, index, total, blob})
      // 让出一帧事件循环，确保导出进度条与取消操作实时响应
      await new Promise<void>(resolve => window.setTimeout(resolve, 0))
    }
  }
  return {...layout.summary, tileWidth, bandHeight, tileCount: total}
}
