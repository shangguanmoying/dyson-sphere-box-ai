<script setup lang="ts">
import {computed, ref, shallowRef, watch} from 'vue'
import AnalysisPage from './analysis-page.vue'
import ItemIcon from '../item-icon.vue'
import type {quant} from '../../../../../wailsjs/go/models'
import type {FactoryStatistics} from '../../../../types/factory-statistics'
import {rampAt, type AnalysisPalette} from '../../../../composables/dysonSphere/useAnalysisCharts'
import {ensureFactoryIcons} from '../../../../pages/services/dysonSphere/factory-icons'
import {buildLineRows, formatPercent, formatPower, formatValue, sprayModeLabel} from '../../../../pages/services/dysonSphere/factory-analysis'
import {formatExactDecimalDisplay, formatExactTooltip} from '../../../../pages/services/dysonSphere/factory-exact'

// =============== 产线负载 ===============
// 说明：纯 SVG 极坐标雷达图。每条产线一根辐条，半径 = 期望产量 ÷ 整数设备满载产能（0–100%）；产线按负载从高到低自 12 点顺时针排列，
//       图形向内收的那一段就是取整浪费最多的产线。琥珀虚线环为按设备台数加权的平均负载，雷达扫描线只作装饰。
// 交互：指针靠近哪根辐条就高亮哪条产线，浮层给出设备、需求台数、喷涂与功率；辐条末端是产物图标。
// 依赖：网格、面积、折线、数据点、平均环与高亮均在同一 SVG 坐标系内同步计算，无重型第三方渲染器依赖。
// 边界：负载是静态预测，逐线满载不代表全厂可同时满产；少于 3 条产线时雷达图围不出面积，改用列表。
const props = defineProps<{stats: FactoryStatistics; palette: AnalysisPalette; plan: quant.Result | null; itemName: (id: number) => string}>()
ensureFactoryIcons()

const rows = computed(() => buildLineRows(props.stats, props.plan, props.itemName).sort((a, b) => b.utilization - a.utilization || a.index - b.index))
const machines = computed(() => rows.value.reduce((total, row) => total + row.count, 0))
const average = computed(() => (machines.value > 0 ? rows.value.reduce((total, row) => total + row.utilization * row.count, 0) / machines.value : 0))
const asRadar = computed(() => rows.value.length >= 3)

// =============== 画幅 ===============
const plot = ref<HTMLElement | null>(null)
const size = shallowRef({width: 0, height: 0})
watch(plot, (element, _previous, onCleanup) => {
  if (!element) return
  const observer = new ResizeObserver(([entry]) => {
    if (!entry) return
    const width = Math.floor(entry.contentRect.width)
    const height = Math.floor(entry.contentRect.height)
    if (size.value.width !== width || size.value.height !== height) size.value = {width, height}
  })
  observer.observe(element)
  onCleanup(() => observer.disconnect())
}, {flush: 'post'})
/** 辐条末端图标：按外圈弧长均分，12–26px；图表四周留出图标的位置 */
const iconSize = computed(() => {
  const radius = Math.max(40, Math.min(size.value.width, size.value.height) / 2 - 40)
  return Math.round(Math.min(26, Math.max(12, 2 * Math.PI * (radius + 14) / Math.max(1, rows.value.length) * 0.62)))
})

// =============== 配色 ===============
// 说明：负载沿用建筑蓝明度梯：面积半透明、折线取亮色，数据点按负载取明度；平均环用全局强调色琥珀。网格与刻度只用低透明度的同色相。
const colors = computed(() => {
  const p = props.palette
  const ramp = p.shareRamps.building
  return {
    line: rampAt(ramp, p.dark ? 0.95 : 0.82),
    areaOpacity: p.dark ? 0.2 : 0.14,
    grid: p.dark ? 'rgba(134, 211, 255, 0.14)' : 'rgba(47, 98, 159, 0.16)',
    rim: p.dark ? 'rgba(134, 211, 255, 0.34)' : 'rgba(47, 98, 159, 0.34)',
    halo: p.dark ? '#0b111d' : '#f4f6fa',
    average: p.hero,
    point: (load: number): string => rampAt(ramp, 0.35 + 0.65 * load),
  }
})

// =============== SVG 雷达几何 ===============
// 说明：以 12 点（-π/2）为起点顺时针均分辐条，统一产出多边形网格、数据面积、数据点、平均环与图标坐标。
const GRID_LEVELS = [0.25, 0.5, 0.75, 1] as const
interface Spoke { readonly angle: number; readonly ux: number; readonly uy: number }
interface RadarGeometry { readonly cx: number; readonly cy: number; readonly radius: number; readonly spokes: readonly Spoke[] }
const clamp01 = (value: number): number => Math.min(1, Math.max(0, Number.isFinite(value) ? value : 0))
const geometry = computed<RadarGeometry | null>(() => {
  if (!asRadar.value) return null
  const {width, height} = size.value
  const count = rows.value.length
  if (width < 120 || height < 120 || count < 3) return null
  const pad = iconSize.value + 20
  const radius = Math.min(width, height) / 2 - pad
  if (!(radius >= 28)) return null
  const cx = width / 2
  const cy = height / 2
  const spokes: Spoke[] = rows.value.map((_row, rank) => {
    const angle = -Math.PI / 2 + (rank * Math.PI * 2) / count
    return {angle, ux: Math.cos(angle), uy: Math.sin(angle)}
  })
  return {cx, cy, radius, spokes}
})
const radar = computed(() => {
  const g = geometry.value
  if (!g || g.spokes.length !== rows.value.length) return null
  const at = (spoke: Spoke, ratio: number): [number, number] => [g.cx + spoke.ux * g.radius * ratio, g.cy + spoke.uy * g.radius * ratio]
  const formatPts = (points: readonly [number, number][]): string => points.map(([x, y]) => `${x.toFixed(1)},${y.toFixed(1)}`).join(' ')
  const ring = (ratio: number): string => formatPts(g.spokes.map(spoke => at(spoke, ratio)))
  const reach = g.radius + iconSize.value / 2 + 8
  const points = g.spokes.map((spoke, rank) => {
    const load = clamp01(rows.value[rank].utilization)
    const [x, y] = at(spoke, load)
    return {rank, x, y, fill: colors.value.point(load)}
  })
  return {
    rings: GRID_LEVELS.map(level => ({
      level,
      outer: level === 1,
      points: ring(level),
      label: `${Math.round(level * 100)}%`,
      lx: g.cx - 6,
      ly: g.cy - g.radius * level + 3,
    })),
    spokes: g.spokes.map((spoke, rank) => {
      const [x2, y2] = at(spoke, 1)
      return {rank, x2, y2}
    }),
    dataPolygon: formatPts(points.map(point => [point.x, point.y])),
    points,
    icons: g.spokes.map((spoke, rank) => ({rank, name: rows.value[rank].name, x: g.cx + spoke.ux * reach, y: g.cy + spoke.uy * reach})),
    average: ring(clamp01(average.value)),
    averageLabel: {x: g.cx + 6, y: g.cy - g.radius * clamp01(average.value) - 4},
    at,
  }
})

// =============== 悬停与浮层 ===============
const hovered = ref<number | null>(null)
const tipEl = ref<HTMLElement | null>(null)
const tip = shallowRef<{x: number; y: number} | null>(null)
const focus = computed(() => {
  const g = geometry.value
  const layer = radar.value
  const rank = hovered.value
  if (!g || !layer || rank === null || !rows.value[rank]) return null
  const spoke = g.spokes[rank]
  const [px, py] = layer.at(spoke, clamp01(rows.value[rank].utilization))
  const [ex, ey] = layer.at(spoke, 1)
  return {rank, row: rows.value[rank], px, py, ex, ey}
})
watch(rows, () => { hovered.value = null })
// 指针按角度吸附到最近的辐条：只在雷达外圈与图标范围内响应，靠近圆心时不判定。
const onMove = (event: PointerEvent): void => {
  const g = geometry.value
  const element = plot.value
  if (!g || !element || !g.spokes.length) return
  const rect = element.getBoundingClientRect()
  const x = event.clientX - rect.left
  const y = event.clientY - rect.top
  const distance = Math.hypot(x - g.cx, y - g.cy)
  if (distance < 8 || distance > g.radius + iconSize.value + 16) { hovered.value = null; return }
  const angle = Math.atan2(y - g.cy, x - g.cx)
  let best = 0
  let closest = Infinity
  g.spokes.forEach((spoke, rank) => {
    const delta = Math.abs(Math.atan2(Math.sin(angle - spoke.angle), Math.cos(angle - spoke.angle)))
    if (delta < closest) { closest = delta; best = rank }
  })
  hovered.value = best
  tip.value = {x, y}
}
const onLeave = (): void => { hovered.value = null }
const tipStyle = computed(() => {
  const value = tip.value
  if (!value) return {}
  const {width, height} = size.value
  const pad = 8
  const tipW = tipEl.value?.offsetWidth || 260
  const tipH = tipEl.value?.offsetHeight || 156
  const rawLeft = value.x + 16 + tipW <= width - pad ? value.x + 16 : value.x - tipW - 16
  const rawTop = value.y + 16 + tipH <= height - pad ? value.y + 16 : value.y - tipH - 12
  const left = Math.max(pad, Math.min(Math.max(pad, width - tipW - pad), rawLeft))
  const top = Math.max(pad, Math.min(Math.max(pad, height - tipH - pad), rawTop))
  return {left: `${Math.round(left)}px`, top: `${Math.round(top)}px`}
})
const ariaLabel = computed(() => `产线负载雷达图：平均 ${formatPercent(average.value)}，${rows.value.map(row => `${row.name} ${formatPercent(row.utilization)}`).join('，')}`)
</script>

<template>
  <!-- ~ 产线负载 -->
  <!-- * 说明：SVG 极坐标雷达图，每条产线一根辐条，半径为负载；琥珀虚线为台数加权平均，辐条末端为产物图标 -->
  <!-- * 交互：指针靠近辐条高亮该产线并显示设备、需求台数、喷涂与功率 -->
  <!-- * 依赖：统计报告 lines；主产物名称取自同一量化方案 -->
  <!-- * 边界：静态预测，不代表游戏实测；少于 3 条产线或绘图区过小时改用列表 -->
  <AnalysisPage>
    <div class="radar" :class="{'is-dark': palette.dark}">
      <div ref="plot" class="radar-plot" :class="{'has-focus': focus}" @pointermove="onMove" @pointerleave="onLeave">
        <template v-if="geometry && radar">
          <!-- 雷达扫描：沿外接圆缓慢旋转的渐隐扇面，只作装饰 -->
          <div v-if="geometry" class="radar-sweep" :style="{left: `${geometry.cx}px`, top: `${geometry.cy}px`, width: `${geometry.radius * 2}px`, height: `${geometry.radius * 2}px`, '--sweep': colors.line}" aria-hidden="true" />
          <svg v-if="geometry && radar" class="radar-svg" :viewBox="`0 0 ${size.width} ${size.height}`" role="img" :aria-label="ariaLabel">
            <!-- 多边形网格与径向辐条 -->
            <g class="radar-grid" aria-hidden="true">
              <line v-for="spoke in radar.spokes" :key="`spoke-${spoke.rank}`" class="grid-spoke" :x1="geometry.cx" :y1="geometry.cy" :x2="spoke.x2" :y2="spoke.y2" :stroke="colors.grid" />
              <polygon v-for="ring in radar.rings" :key="`ring-${ring.level}`" class="grid-ring" :points="ring.points" :stroke="ring.outer ? colors.rim : colors.grid" />
              <text v-for="ring in radar.rings" :key="`tick-${ring.level}`" class="grid-tick type-display" :x="ring.lx" :y="ring.ly" :fill="palette.muted">{{ ring.label }}</text>
            </g>
            <!-- 负载面积、折线与数据点 -->
            <g class="radar-data" :style="{'--line-glow': colors.line}">
              <polygon class="radar-area" :points="radar.dataPolygon" :fill="colors.line" :fill-opacity="colors.areaOpacity" />
              <polygon class="radar-line" :points="radar.dataPolygon" :stroke="colors.line" />
              <polygon class="average-ring" :points="radar.average" :stroke="colors.average" />
              <text class="average-label type-display" :x="radar.averageLabel.x" :y="radar.averageLabel.y" :fill="colors.average">平均 {{ formatPercent(average) }}</text>
              <template v-if="focus">
                <line class="focus-spoke" :x1="geometry.cx" :y1="geometry.cy" :x2="focus.ex" :y2="focus.ey" :stroke="colors.line" />
                <circle class="focus-ring" :cx="focus.px" :cy="focus.py" r="7" :stroke="colors.line" />
              </template>
              <circle v-for="point in radar.points" :key="`pt-${point.rank}`" class="radar-point" :cx="point.x" :cy="point.y" :r="hovered === point.rank ? 4.4 : 3.2" :fill="point.fill" :stroke="colors.halo" />
            </g>
          </svg>
          <template v-if="radar">
            <span v-for="icon in radar.icons" :key="icon.rank" class="radar-icon" :class="{'is-active': hovered === icon.rank}" :style="{left: `${icon.x}px`, top: `${icon.y}px`}"><ItemIcon :name="icon.name" :size="iconSize" /></span>
          </template>
          <!-- 左上角摘要：台数加权平均负载与规模 -->
          <div class="radar-summary">
            <span>平均负载</span>
            <strong class="type-display">{{ formatPercent(average) }}</strong>
            <small>{{ rows.length }} 条产线 · {{ machines }} 台设备</small>
          </div>
        </template>
        <!-- 辐条不足或空间不足时，逐条列出负载 -->
        <ul v-else-if="rows.length" class="radar-list" tabindex="0" aria-label="产线负载列表">
          <li v-for="row in rows" :key="row.index">
            <ItemIcon :name="row.name" :size="22" />
            <span class="list-name">{{ row.name }}</span>
            <span class="list-bar"><i :style="{width: `${row.utilization * 100}%`, background: colors.line}" /></span>
            <b class="type-display">{{ formatPercent(row.utilization) }}</b>
            <small>{{ row.machineName }} × {{ row.count }}</small>
          </li>
        </ul>
        <p v-else class="radar-empty">当前方案没有产线</p>

        <!-- 浮层：产物 + 负载，下方为设备、需求台数、喷涂、功率与净输出 -->
        <div v-if="focus && tip" ref="tipEl" class="radar-tip" :style="tipStyle" role="tooltip">
          <header><ItemIcon :name="focus.row.name" :size="20" /><strong>{{ focus.row.name }}</strong><span class="type-display">{{ formatPercent(focus.row.utilization, 1) }}</span></header>
          <div class="tip-row"><span>设备</span><b><ItemIcon :name="focus.row.machineName" :size="16" />{{ focus.row.machineName }} × {{ focus.row.count }}</b></div>
          <div class="tip-row" :title="formatExactTooltip(focus.row.idleExact, ' 台')"><span>需求台数</span><b class="type-display">{{ formatExactDecimalDisplay(focus.row.exactExact, focus.row.exact, 3) }}（多出 {{ formatExactDecimalDisplay(focus.row.idleExact, focus.row.idle, 3) }}）</b></div>
          <div class="tip-row"><span>喷涂</span><b>{{ focus.row.mode > 0 ? `${sprayModeLabel(focus.row.mode)} · ${focus.row.points} 点` : '不喷涂' }}</b></div>
          <div class="tip-row"><span>{{ focus.row.expectedMw != null ? '预测 / 额定功率' : '额定功率' }}</span><b class="type-display">{{ focus.row.expectedMw != null ? `${formatPower(focus.row.expectedMw)} / ` : '' }}{{ formatPower(focus.row.configuredMw) }}</b></div>
          <div v-if="focus.row.line.netOutputs.length" class="tip-row is-muted"><span>净输出</span><b>{{ focus.row.line.netOutputs.slice(0, 3).map(rate => `${rate.name} ${formatValue(rate.ratePerMinute)}/min`).join(' · ') }}</b></div>
        </div>
      </div>

      <!-- 图例：负载面积、平均虚线与读法说明 -->
      <footer v-if="rows.length" class="radar-legend">
        <span class="legend-key"><i class="key-area" :style="{background: colors.line}" />产线负载</span>
        <span class="legend-key"><i class="key-dash" :style="{borderColor: colors.average}" />台数加权平均 {{ formatPercent(average) }}</span>
        <span class="legend-note">负载 = 期望产量 ÷ 整数设备满载产能，自 12 点起按负载从高到低顺时针排列</span>
      </footer>
    </div>
  </AnalysisPage>
</template>

<style scoped lang="scss">
.radar { position: absolute; inset: 0; display: flex; flex-direction: column; container-type: inline-size; }
.radar-plot { position: relative; min-height: 0; flex: 1; overflow: hidden; }

// 扫描扇面：亮边在前、尾迹渐隐，顺时针一圈 9 秒；透明度很低，不改变数据面积的读数。
.radar-sweep { position: absolute; z-index: 1; border-radius: 50%; background: conic-gradient(from 0deg, transparent 0deg 300deg, color-mix(in srgb, var(--sweep) 14%, transparent) 356deg, color-mix(in srgb, var(--sweep) 30%, transparent) 359.5deg, transparent 360deg); transform: translate(-50%, -50%); animation: radar-sweep 9s linear infinite; pointer-events: none; }
.radar-svg { position: absolute; inset: 0; z-index: 2; width: 100%; height: 100%; overflow: visible; pointer-events: none; }
.grid-spoke { stroke-width: 1; stroke-dasharray: 2 4; }
.grid-ring { fill: none; stroke-width: 1; }
.grid-tick { font-size: 9px; text-anchor: end; }
.radar-line { fill: none; stroke-width: 1.6; stroke-linejoin: round; }
.radar.is-dark .radar-line { filter: drop-shadow(0 0 5px color-mix(in srgb, var(--line-glow) 75%, transparent)); }
.radar-point { stroke-width: 1.1; transition: r 120ms; }
.average-ring { fill: none; stroke-width: 1.2; stroke-dasharray: 5 4; opacity: .9; }
.average-label { font-size: 10px; font-weight: 600; }
.focus-spoke { stroke-width: 1.2; opacity: .85; }
.focus-ring { fill: none; stroke-width: 1.5; }

// 辐条末端图标：悬停时放大并发光，其余淡化。
.radar-icon { position: absolute; z-index: 3; display: flex; transform: translate(-50%, -50%); pointer-events: none; transition: opacity 150ms, transform 150ms; filter: drop-shadow(0 1px 1px rgb(0 0 0 / 0.25)); }
.has-focus .radar-icon:not(.is-active) { opacity: .4; }
.radar-icon.is-active { transform: translate(-50%, -50%) scale(1.18); filter: drop-shadow(0 0 5px var(--ds-brand)); }

.radar-summary { position: absolute; top: 12px; left: 16px; z-index: 3; display: flex; flex-direction: column; gap: 1px; pointer-events: none; }
.radar-summary span { color: var(--ds-text-muted); font-size: 11px; }
.radar-summary strong { color: var(--ds-text-primary); font-size: 24px; font-weight: 600; line-height: 1.1; }
.radar-summary small { color: var(--ds-text-muted); font-size: 11px; }

.radar-list { display: flex; height: 100%; box-sizing: border-box; flex-direction: column; justify-content: safe center; gap: 10px; margin: 0; padding: 16px 24px; overflow: auto; list-style: none; }
.radar-list li { display: grid; flex: 0 0 auto; grid-template-columns: 22px minmax(80px, 160px) minmax(0, 1fr) 44px auto; align-items: center; gap: 10px; color: var(--ds-text-secondary); font-size: 12px; }
.list-name { overflow: hidden; color: var(--ds-text-primary); text-overflow: ellipsis; white-space: nowrap; }
.list-bar { height: 8px; overflow: hidden; border-radius: 4px; background: var(--ds-hover-bg); }
.list-bar i { display: block; height: 100%; border-radius: 4px; }
.radar-list b { color: var(--ds-text-primary); text-align: right; }
.radar-list small { color: var(--ds-text-muted); }
.radar-empty { position: absolute; inset: 0; display: grid; margin: 0; place-items: center; color: var(--ds-text-muted); font-size: 12px; pointer-events: none; }

// 浮层：与物料统计页同一套卡片样式。
.radar-tip { position: absolute; z-index: 5; min-width: 230px; max-width: 320px; border: 1px solid var(--ds-border-default); border-radius: 4px; padding: 10px 12px; background: var(--ds-bg-panel-elevated); color: var(--ds-text-secondary); font-size: 12px; box-shadow: 0 12px 30px rgb(0 0 0 / 0.3); pointer-events: none; }
.radar-tip header { display: flex; min-width: 0; align-items: center; gap: 7px; margin-bottom: 4px; }
.radar-tip header strong { overflow: hidden; color: var(--ds-text-primary); font-size: 13px; font-weight: 600; text-overflow: ellipsis; white-space: nowrap; }
.radar-tip header span { flex: 0 0 auto; margin-left: auto; padding-left: 12px; color: var(--ds-text-primary); font-size: 14px; font-weight: 600; }
.tip-row { display: flex; align-items: center; justify-content: space-between; gap: 16px; min-height: 22px; }
.tip-row > span { flex: 0 0 auto; }
.tip-row b { display: inline-flex; min-width: 0; align-items: center; gap: 5px; overflow: hidden; color: var(--ds-text-primary); font-weight: 600; text-align: right; text-overflow: ellipsis; white-space: nowrap; }
.tip-row.is-muted b { color: var(--ds-text-muted); font-weight: 400; }

.radar-legend { display: flex; flex: 0 0 auto; flex-wrap: wrap; align-items: center; gap: 4px 18px; padding: 6px 16px 12px; color: var(--ds-text-secondary); font-size: 12.5px; }
.legend-key { display: inline-flex; align-items: center; gap: 7px; }
.key-area { width: 11px; height: 11px; border-radius: 3px; opacity: .7; }
.key-dash { width: 16px; height: 0; border-top: 2px dashed; }
.legend-note { color: var(--ds-text-muted); font-size: 11px; }

@keyframes radar-sweep { to { transform: translate(-50%, -50%) rotate(360deg); } }
// 窄画幅：雷达贴近左缘，收起左上角摘要，平均值仍在图例与平均环标签上。
@container (max-width: 560px) {
  .radar-summary { display: none; }
}
@media (prefers-reduced-motion: reduce) {
  .radar-sweep { display: none; }
  .radar-icon, .radar-point { transition: none; }
}
</style>
