<script lang="ts">
// 说明：事件与禁用属性直接透传给内部 Naive UI 按钮，外围 SVG 边框仅负责沿按钮周长渲染真实下载进度。
export default {inheritAttrs: false}
</script>

<script setup lang="ts">
import {computed, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import {useAppUpdateState} from '../../composables/system/useAppUpdateState'

const props = defineProps<{readonly secondary?: boolean; readonly disabled?: boolean}>()

// =============== 按钮边框进度状态 ===============
// 说明：沿按钮圆角四边按 pathLength="100" 渲染真实字节比例；准备中或总量未知时以匀速绕边游标指示，
//       下载满 100% 进入校验阶段后切为成功语义色柔和呼吸，直到后端返回待安装结果。
// 边界：100% 仅表示下载完毕，程序替换由退出安装阶段完成；更新失败或结束时自动复位。
const {
  isUpdatingApp,
  appUpdateProgress,
  appUpdatePercentage,
  appUpdateLabel,
  appUpdateDetail,
} = useAppUpdateState()

const rootRef = ref<HTMLSpanElement | null>(null)
const boxWidth = ref(0)
const boxHeight = ref(0)
let resizeObserver: ResizeObserver | null = null

const syncBoxSize = (): void => {
  const el = rootRef.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  boxWidth.value = Math.max(0, Math.round(rect.width))
  boxHeight.value = Math.max(0, Math.round(rect.height))
}

onMounted(() => {
  syncBoxSize()
  if (typeof ResizeObserver !== 'undefined' && rootRef.value) {
    resizeObserver = new ResizeObserver(() => syncBoxSize())
    resizeObserver.observe(rootRef.value)
  }
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  resizeObserver = null
})

watch(isUpdatingApp, () => {
  requestAnimationFrame(syncBoxSize)
})

const isVerifying = computed(() => isUpdatingApp.value && appUpdateProgress.value?.stage === 'verifying')
const isIndeterminate = computed(() => isUpdatingApp.value && !isVerifying.value && appUpdatePercentage.value === undefined)
const clampedPercentage = computed(() => {
  if (isVerifying.value) return 100
  const value = appUpdatePercentage.value
  if (value === undefined) return 0
  return Math.min(100, Math.max(0, value))
})

const labelParts = computed<{prefix: string; value: string}>(() => {
  if (!isUpdatingApp.value) return {prefix: '', value: ''}
  if (isVerifying.value) return {prefix: '校验更新包…', value: ''}
  if (!appUpdateProgress.value) return {prefix: '准备更新…', value: ''}
  if (appUpdatePercentage.value === undefined) {
    const raw = appUpdateLabel.value
    const matched = raw.match(/^(已下载\s+)(.+)$/)
    return matched ? {prefix: matched[1], value: matched[2]} : {prefix: raw, value: ''}
  }
  return {prefix: '下载 ', value: `${Math.floor(clampedPercentage.value)}%`}
})

const rectWidth = computed(() => Math.max(0, boxWidth.value - 2))
const rectHeight = computed(() => Math.max(0, boxHeight.value - 2))
const hasMeasuredRect = computed(() => rectWidth.value > 2 && rectHeight.value > 2)
</script>

<template>
  <!-- ~ 应用更新按钮（边框进度渲染） -->
  <!-- * 说明：下载进度沿按钮圆角四边顺时针渲染，不使用独立进度条；未知总大小或连接阶段显示绕边流动段 -->
  <!-- * 交互：更新期间禁止重复点击并保持高对比度可读；悬停提示展示详细字节进度 -->
  <!-- * 依赖：依赖 useAppUpdateState 共享进度快照与 Naive UI 按钮 -->
  <!-- * 边界：满圈仅代表下载完成并进入校验，退出安装入口仍由调用方在 prepared 后替换 -->
  <span
    ref="rootRef"
    class="app-update-button"
    :class="{
      'is-updating': isUpdatingApp,
      'is-indeterminate': isIndeterminate,
      'is-verifying': isVerifying,
    }"
    :title="isUpdatingApp ? appUpdateDetail : undefined"
  >
    <n-button
      v-bind="$attrs"
      type="primary"
      :secondary="props.secondary || isUpdatingApp"
      :disabled="props.disabled || isUpdatingApp"
      :aria-busy="isUpdatingApp"
    >
      <template #icon><slot name="icon" /></template>
      <span v-if="isUpdatingApp" class="app-update-button-label">
        <span>{{ labelParts.prefix }}</span>
        <span v-if="labelParts.value" class="app-update-button-metric">{{ labelParts.value }}</span>
      </span>
      <slot v-else />
    </n-button>

    <svg
      v-if="isUpdatingApp"
      class="app-update-button-border"
      :viewBox="hasMeasuredRect ? `0 0 ${boxWidth} ${boxHeight}` : undefined"
      role="progressbar"
      :aria-label="appUpdateLabel"
      :aria-valuenow="isIndeterminate ? undefined : Math.floor(clampedPercentage)"
      :aria-valuetext="`${appUpdateLabel}，${appUpdateDetail}`"
      aria-valuemin="0"
      aria-valuemax="100"
    >
      <rect
        class="app-update-button-track"
        x="1"
        y="1"
        rx="3"
        ry="3"
        :width="hasMeasuredRect ? rectWidth : undefined"
        :height="hasMeasuredRect ? rectHeight : undefined"
      />
      <rect
        class="app-update-button-fill"
        :class="{
          'is-indeterminate': isIndeterminate,
          'is-verifying': isVerifying,
          'is-empty': !isIndeterminate && clampedPercentage <= 0,
        }"
        x="1"
        y="1"
        rx="3"
        ry="3"
        :width="hasMeasuredRect ? rectWidth : undefined"
        :height="hasMeasuredRect ? rectHeight : undefined"
        pathLength="100"
        :stroke-dasharray="isIndeterminate ? '26 74' : '100 100'"
        :stroke-dashoffset="isIndeterminate ? undefined : 100 - clampedPercentage"
      />
    </svg>
  </span>
</template>

<style scoped lang="scss">
.app-update-button {
  position: relative;
  display: inline-flex;
  flex-shrink: 0;
  vertical-align: middle;

  :deep(.n-button) {
    width: 100%;
    min-width: 128px;
  }

  &.is-updating :deep(.n-button) {
    opacity: 1;
    color: var(--ds-text-primary);
    background: var(--ds-bg-panel-elevated);
    cursor: progress;
  }

  // 下载期间隐藏 Naive UI 原生描边，避免与外围 SVG 进度边框叠出双线。
  &.is-updating :deep(.n-button__border),
  &.is-updating :deep(.n-button__state-border) {
    opacity: 0;
  }
}

.app-update-button-label {
  display: inline-flex;
  align-items: baseline;
  white-space: nowrap;
}

.app-update-button-metric {
  margin-left: 2px;
  font-family: var(--ds-font-display);
  font-variant-numeric: tabular-nums;
}

.app-update-button-border {
  position: absolute;
  z-index: 2;
  inset: 0;
  width: 100%;
  height: 100%;
  overflow: visible;
  pointer-events: none;

  rect {
    width: calc(100% - 2px);
    height: calc(100% - 2px);
    fill: none;
  }
}

.app-update-button-track {
  stroke: var(--ds-border-default);
  stroke-width: 1.5px;
}

.app-update-button-fill {
  stroke: var(--ds-brand);
  stroke-width: 2px;
  stroke-linecap: round;
  transition:
    stroke-dashoffset 160ms linear,
    stroke 220ms ease,
    opacity 140ms ease;

  &.is-empty {
    opacity: 0;
  }

  &.is-indeterminate {
    animation: app-update-border-orbit 1150ms linear infinite;
  }

  &.is-verifying {
    stroke: var(--ds-success);
    animation: app-update-border-verify 1200ms ease-in-out infinite;
  }
}

:root[data-theme='dark'] .app-update-button.is-updating .app-update-button-fill:not(.is-verifying) {
  filter: drop-shadow(0 0 3px var(--ds-brand-glow));
}

:root[data-theme='dark'] .app-update-button.is-verifying .app-update-button-fill {
  filter: drop-shadow(0 0 3px rgb(62 224 176 / 0.48));
}

@keyframes app-update-border-orbit {
  from {
    stroke-dashoffset: 0;
  }
  to {
    stroke-dashoffset: -100;
  }
}

@keyframes app-update-border-verify {
  0%,
  100% {
    opacity: 0.72;
  }
  50% {
    opacity: 1;
  }
}

@media (prefers-reduced-motion: reduce) {
  .app-update-button-fill {
    transition: stroke 160ms ease, opacity 140ms ease;

    &.is-indeterminate,
    &.is-verifying {
      animation: none;
    }
  }
}

.ds-page-animations-off .app-update-button-fill {
  transition: none;

  &.is-indeterminate,
  &.is-verifying {
    animation: none;
  }
}
</style>
