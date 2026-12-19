<script setup lang="ts">
import {BaseEdge, EdgeLabelRenderer, getBezierPath, Position} from '@vue-flow/core'
import {computed} from 'vue'
import {consumptionTierMeta} from '../../../pages/services/dysonSphere/factory-oil-cycle'

// 连线渲染为片段（路径 + 标签），Vue Flow 透传的属性不落到 DOM 上。
defineOptions({inheritAttrs: false})
const props = defineProps<{id: string; sourceX: number; sourceY: number; targetX: number; targetY: number; sourcePosition: Position; targetPosition: Position; data: {name: string; rate: number; cycle: boolean; label: string; width: number; highlighted: boolean; dimmed: boolean; consumptionTier?: number; consumptionOrder?: number}}>()
const path = computed(() => getBezierPath({sourceX: props.sourceX, sourceY: props.sourceY, targetX: props.targetX, targetY: props.targetY, sourcePosition: props.sourcePosition, targetPosition: props.targetPosition}))
const tierMeta = computed(() => consumptionTierMeta(props.data.consumptionTier, props.data.consumptionOrder))
</script>

<template>
  <!-- ~ 物料流连线 -->
  <!-- * 说明：线宽按速率对数缩放，标签显示物品与每分钟速率；循环回流使用虚线，多级优先消费边叠加 L2/L3/L4 层级标牌 -->
  <!-- * 边界：只展示，不允许手动改连；选中节点时相关连线高亮，其余变淡；普通非竞争边（consumptionTier=0）保持原样 -->
  <BaseEdge
    :id="id"
    :path="path[0]"
    class="flow-edge"
    :class="[
      {'is-cycle': data.cycle, 'is-highlighted': data.highlighted, 'is-dimmed': data.dimmed},
      tierMeta ? `is-tier-${tierMeta.tier}` : '',
    ]"
    :style="{strokeWidth: data.width}"
  />
  <EdgeLabelRenderer>
    <div class="flow-label nodrag nopan" :class="{'is-highlighted': data.highlighted, 'is-dimmed': data.dimmed, 'has-tier': Boolean(tierMeta)}" :style="{transform: `translate(-50%, -50%) translate(${path[1]}px, ${path[2]}px)`}">
      <span v-if="tierMeta" class="edge-tier type-display" :class="`is-${tierMeta.tone}`" :title="tierMeta.fullLabel">{{ tierMeta.shortLabel }}</span>
      <span>{{ data.label }}</span>
    </div>
  </EdgeLabelRenderer>
</template>

<style scoped>
.flow-edge { stroke: var(--ds-border-strong); fill: none; transition: stroke 150ms, opacity 150ms; }
.flow-edge.is-tier-1 { stroke: color-mix(in srgb, var(--ds-brand) 78%, var(--ds-border-strong)); }
.flow-edge.is-tier-2 { stroke: color-mix(in srgb, var(--ds-warning) 78%, var(--ds-border-strong)); }
.flow-edge.is-tier-3 { stroke: color-mix(in srgb, var(--ds-success) 78%, var(--ds-border-strong)); }
.flow-edge.is-cycle { stroke-dasharray: 6 4; }
.flow-edge.is-highlighted { stroke: var(--ds-brand); stroke-dasharray: 10 7; animation: flow-edge-pulse 900ms linear infinite; }
.flow-edge.is-dimmed { opacity: .25; }
.flow-label { position: absolute; display: inline-flex; align-items: center; gap: 4px; border-radius: 2px; padding: 0 5px; background: color-mix(in srgb, var(--ds-bg-shell) 88%, transparent); color: var(--ds-text-muted); font-family: var(--ds-font-display); font-size: 10px; line-height: 16px; white-space: nowrap; pointer-events: none; transition: opacity 160ms ease, color 160ms ease; }
.flow-label.has-tier { padding: 1px 5px 1px 3px; box-shadow: inset 0 0 0 1px var(--ds-border-subtle); }
.flow-label.is-highlighted { color: var(--ds-text-primary); }
.flow-label.is-dimmed { opacity: .2; }
.edge-tier { padding: 0 4px; border: 1px solid var(--ds-border-default); border-radius: 2px; font-size: 9.5px; font-weight: 600; line-height: 14px; }
.edge-tier.is-brand { border-color: color-mix(in srgb, var(--ds-brand) 52%, transparent); background: color-mix(in srgb, var(--ds-brand) 14%, transparent); color: var(--ds-brand); }
.edge-tier.is-warn { border-color: var(--ds-warning-border); background: var(--ds-warning-bg); color: var(--ds-warning); }
.edge-tier.is-success { border-color: var(--ds-success-border); background: var(--ds-success-bg); color: var(--ds-success); }

@keyframes flow-edge-pulse {
  to { stroke-dashoffset: -17; }
}

@media (prefers-reduced-motion: reduce) {
  .flow-edge.is-highlighted { animation: none; }
}
</style>
