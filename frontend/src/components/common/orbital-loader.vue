<script setup lang="ts">
import {computed} from 'vue'

// =============== 轨道建造环加载组件 ===============
// 说明：统一全站戴森球「建造风格」加载动效（外层坐标虚线轨 + 施工脉冲弧 + 反向内分段环 + 六角能量核 + 太阳帆粒子）。
// 使用：通过 size 在 xs / sm / md / lg 或自定义像素间切换；带 label 时自动渲染居中/行内状态容器，无 label 时作为纯图标嵌入。
// 边界：纯 SVG + CSS 动画，不启动 JS 定时器；自动遵循日夜主题 token 与 prefers-reduced-motion。

export type OrbitalLoaderSize = 'xs' | 'sm' | 'md' | 'lg' | number
export type OrbitalLoaderTone = 'brand' | 'inherit'

interface OrbitalLoaderProps {
  readonly size?: OrbitalLoaderSize
  readonly label?: string
  readonly inline?: boolean
  readonly tone?: OrbitalLoaderTone
}

const props = withDefaults(defineProps<OrbitalLoaderProps>(), {
  size: 'md',
  label: '',
  inline: false,
  tone: 'brand',
})

const SIZE_MAP: Record<'xs' | 'sm' | 'md' | 'lg', number> = {
  xs: 14,
  sm: 18,
  md: 38,
  lg: 56,
}

// =============== 尺寸分级与细节裁剪 ===============
// 说明：不同尺寸自动切换描边粗细与结构层数，保证 14px 锐利不糊、56px 层次精致。
const pixelSize = computed<number>(() => (typeof props.size === 'number' ? props.size : SIZE_MAP[props.size]))

const detailTier = computed<'micro' | 'compact' | 'full'>(() => {
  if (pixelSize.value <= 15) return 'micro'
  if (pixelSize.value <= 24) return 'compact'
  return 'full'
})

const svgStyle = computed(() => ({
  width: `${pixelSize.value}px`,
  height: `${pixelSize.value}px`,
}))
</script>

<template>
  <!-- ~ 轨道建造环 -->
  <!-- * 说明：多尺寸统一的戴森球建造加载指示器，可单独作为图标或配合说明文案使用 -->
  <!-- * 交互：纯状态反馈，不响应指针交互；有文案时以 role="status" 向读屏播报 -->
  <!-- * 依赖：依赖全局主题变量 --ds-brand、--ds-warning 与 --ds-text-secondary -->
  <!-- * 边界：系统开启减少动态时停止旋转与呼吸，保持静态施工环形态 -->
  <span
    class="orbital-loader"
    :class="[
      `is-${detailTier}`,
      `tone-${tone}`,
      {'has-label': Boolean(label), 'is-inline': inline},
    ]"
    :role="label ? 'status' : undefined"
  >
    <svg
      class="orbital-loader-svg"
      :style="svgStyle"
      viewBox="0 0 64 64"
      aria-hidden="true"
      focusable="false"
    >
      <!-- 外层轨道坐标刻度 -->
      <circle class="orbital-track" cx="32" cy="32" r="24" pathLength="100" />
      <!-- 外层主施工脉冲弧 -->
      <circle class="orbital-arc" cx="32" cy="32" r="24" pathLength="100" />

      <!-- 完整尺寸：反向内分段环与轨道太阳帆粒子 -->
      <template v-if="detailTier === 'full'">
        <circle class="orbital-inner" cx="32" cy="32" r="16" pathLength="100" />
        <polygon class="orbital-hex" points="32,24 38.93,28 38.93,36 32,40 25.07,36 25.07,28" />
        <g class="orbital-sail-orbit">
          <rect class="orbital-sail" x="30.2" y="6.2" width="3.6" height="3.6" transform="rotate(45 32 8)" />
        </g>
      </template>

      <!-- 紧凑尺寸：放大六角能量核保持辨识度 -->
      <polygon
        v-else-if="detailTier === 'compact'"
        class="orbital-hex"
        points="32,21 41.53,26.5 41.53,37.5 32,43 22.47,37.5 22.47,26.5"
      />

      <!-- 极小尺寸：中心稳定核点，避免细线粘连 -->
      <circle v-else class="orbital-dot" cx="32" cy="32" r="6" />
    </svg>

    <span v-if="label" class="orbital-loader-label">{{ label }}</span>
  </span>
</template>

<style scoped lang="scss">
.orbital-loader {
  --ol-color: var(--ds-brand);
  --ol-sail: var(--ds-brand);
  --ol-glow: none;
  display: inline-flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  line-height: 1;
  vertical-align: middle;
}

.orbital-loader.tone-inherit {
  --ol-color: currentColor;
  --ol-sail: currentColor;
}

.orbital-loader.is-inline {
  flex-direction: row;
  gap: 7px;
}

.orbital-loader-svg {
  display: block;
  flex: 0 0 auto;
  overflow: visible;
  color: var(--ol-color);
}

.orbital-loader-label {
  color: var(--ds-text-secondary);
  font-size: 13px;
  line-height: 1.4;
}

.orbital-loader.is-inline .orbital-loader-label {
  color: inherit;
  font-size: inherit;
}

.orbital-track {
  fill: none;
  stroke: color-mix(in srgb, currentColor 28%, transparent);
  stroke-width: 1.2;
  stroke-dasharray: 1.8 3.2;
}

.orbital-arc {
  fill: none;
  stroke: currentColor;
  stroke-width: 2.4;
  stroke-linecap: butt;
  stroke-dasharray: 18 82;
  filter: var(--ol-glow);
  transform-origin: 32px 32px;
  animation: orbital-arc-sweep 2.1s cubic-bezier(0.45, 0.05, 0.55, 0.95) infinite;
}

.orbital-inner {
  fill: none;
  stroke: currentColor;
  stroke-width: 1.3;
  stroke-dasharray: 14 11;
  opacity: 0.62;
  transform-origin: 32px 32px;
  animation: orbital-counter-spin 3.8s linear infinite;
}

.orbital-hex {
  fill: color-mix(in srgb, currentColor 14%, transparent);
  stroke: currentColor;
  stroke-width: 1.4;
  stroke-linejoin: miter;
  transform-origin: 32px 32px;
  animation: orbital-core-breathe 2.1s ease-in-out infinite;
}

.orbital-dot {
  fill: currentColor;
  opacity: 0.85;
}

.orbital-sail-orbit {
  transform-origin: 32px 32px;
  animation: orbital-sail-spin 1.65s linear infinite;
}

.orbital-sail {
  fill: var(--ol-sail);
}

// 紧凑与极小尺寸按比例增粗描边，防止低像素网格发虚。
.orbital-loader.is-compact {
  .orbital-track {
    stroke-width: 3.4;
    stroke-dasharray: 2.5 3.75;
  }

  .orbital-arc {
    stroke-width: 5.4;
  }

  .orbital-hex {
    stroke-width: 3.6;
  }
}

.orbital-loader.is-micro {
  .orbital-track {
    stroke-width: 4.6;
    stroke-dasharray: none;
    opacity: 0.85;
  }

  .orbital-arc {
    stroke-width: 6.8;
    animation-duration: 1.45s;
  }
}

// 夜间深空模式：为完整尺寸补充克制的蓝光与暖金太阳帆粒子，日间保持无彩色蓝图线稿。
:root[data-theme='dark'] .orbital-loader.tone-brand {
  --ol-sail: var(--ds-warning);
  --ol-glow: drop-shadow(0 0 5px rgb(76 194 255 / 0.45));
}

:root[data-theme='dark'] .orbital-loader.is-micro,
:root[data-theme='dark'] .orbital-loader.is-compact {
  --ol-glow: none;
}

@keyframes orbital-arc-sweep {
  0% {
    transform: rotate(0deg);
    stroke-dasharray: 16 84;
  }

  50% {
    transform: rotate(200deg);
    stroke-dasharray: 48 52;
  }

  100% {
    transform: rotate(360deg);
    stroke-dasharray: 16 84;
  }
}

@keyframes orbital-counter-spin {
  to {
    transform: rotate(-360deg);
  }
}

@keyframes orbital-sail-spin {
  to {
    transform: rotate(360deg);
  }
}

@keyframes orbital-core-breathe {
  0%, 100% {
    transform: scale(0.9);
    opacity: 0.72;
  }

  50% {
    transform: scale(1.08);
    opacity: 1;
  }
}

@media (prefers-reduced-motion: reduce) {
  .orbital-arc,
  .orbital-inner,
  .orbital-hex,
  .orbital-sail-orbit {
    animation: none;
  }

  .orbital-arc {
    stroke-dasharray: 34 66;
  }
}
</style>
