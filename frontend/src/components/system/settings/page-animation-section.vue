<script lang="ts">
// 说明：模块级计数器，为内联 SVG 渐变与滤镜生成唯一 ID，避免多实例引用冲突。
let bezierSvgSeed = 0;
</script>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue';
import { useMessage } from 'naive-ui';
import { usePageAnimations } from '../../../composables/usePageAnimations';
import { formatErrorMessage } from '../../../utils/format';
import SettingsSection from './section.vue';

// =============== 组件实例标识 ===============
const svgPrefix = `ds-page-anim-bezier-${++bezierSvgSeed}`;
const curveGradientId = `${svgPrefix}-grad`;
const curveBlurFilterId = `${svgPrefix}-blur`;

// =============== 状态与文案 ===============
const message = useMessage();
const {
  pageAnimationsEnabled,
  pageAnimationsReady,
  savingPageAnimations,
  setPageAnimations,
} = usePageAnimations();

const isBusy = computed(() => !pageAnimationsReady.value || savingPageAnimations.value);

const statusTitle = computed(() => {
  if (!pageAnimationsReady.value) {
    return '正在读取';
  }
  return pageAnimationsEnabled.value ? '柔焦过渡' : '即时直切';
});

const statusSubtitle = computed(() => {
  if (!pageAnimationsReady.value) {
    return '同步当前页面动画偏好';
  }
  return pageAnimationsEnabled.value
    ? '先出后进的轻柔失焦衔接'
    : '跳过过渡，切换即刻响应';
});

const statusCode = computed(() => {
  if (isBusy.value) {
    return 'SYNC';
  }
  return pageAnimationsEnabled.value ? 'ACTIVE' : 'DIRECT';
});

const hoverCueText = computed(() => (pageAnimationsEnabled.value ? '点击关闭' : '点击开启'));

const sectionDescription = computed(() => {
  if (!pageAnimationsReady.value) {
    return '正在读取页面动画偏好…';
  }
  return pageAnimationsEnabled.value
    ? '切换页面与最近打开帖子时播放柔焦淡入淡出过渡，点击整行可切换。'
    : '已关闭页面过渡动画，切换页面与帖子标签时立即替换内容，点击整行可开启。';
});

// =============== 光学微交互 ===============
const pointerX = ref('50%');
const pointerY = ref('50%');
const isPulseActive = ref(false);
let pulseTimer: number | null = null;

function clearPulseTimer(): void {
  if (pulseTimer !== null) {
    window.clearTimeout(pulseTimer);
    pulseTimer = null;
  }
}

// 说明：仅在用户主动由关闭切换为开启时播放一次横向扫光与文字回焦，呼应页面柔焦过渡语义。
function triggerEnablePulse(): void {
  clearPulseTimer();
  isPulseActive.value = false;
  window.requestAnimationFrame(() => {
    isPulseActive.value = true;
    pulseTimer = window.setTimeout(() => {
      isPulseActive.value = false;
      pulseTimer = null;
    }, 540);
  });
}

function handlePointerMove(event: PointerEvent): void {
  const target = event.currentTarget as HTMLElement | null;
  if (!target) {
    return;
  }
  const rect = target.getBoundingClientRect();
  pointerX.value = `${Math.round(event.clientX - rect.left)}px`;
  pointerY.value = `${Math.round(event.clientY - rect.top)}px`;
}

function handlePointerLeave(): void {
  pointerX.value = '50%';
  pointerY.value = '50%';
}

// =============== 偏好保存 ===============
// 说明：点击整行后翻转全局页面动画开关并立即持久化；保存失败时保留切换前状态并提示原因。
async function togglePageAnimations(): Promise<void> {
  if (isBusy.value) {
    return;
  }
  const nextEnabled = !pageAnimationsEnabled.value;
  try {
    await setPageAnimations(nextEnabled);
    if (nextEnabled) {
      triggerEnablePulse();
    } else {
      clearPulseTimer();
      isPulseActive.value = false;
    }
  } catch (error) {
    message.error(`页面动画设置保存失败。${formatErrorMessage(error)}`);
  }
}

onBeforeUnmount(() => {
  clearPulseTimer();
});
</script>

<template>
  <!-- ~ 页面动画设置 -->
  <!-- * 说明：采用贝塞尔星图制图风格的星轨光学整行开关，与上下设置行保持等宽对齐。 -->
  <!-- * 交互：点击整行立即保存开关状态；开启时展开缓动曲线与菱形控柄并触发单次回焦扫光，关闭时收平为地平线。 -->
  <!-- * 依赖：复用 SettingsSection 外壳、usePageAnimations 持久化偏好与全局 .ds-bracket-hover 激光括角。 -->
  <!-- * 边界：初始化或保存期间禁用点击并旋转准星环；遵循 prefers-reduced-motion 减弱动态偏好。 -->
  <SettingsSection
    id="settings-page-animation"
    title="页面动画"
    :description="sectionDescription"
  >
    <button
      type="button"
      class="bezier-switch ds-bracket-hover"
      :class="{
        'is-busy': isBusy,
        'is-pulsing': isPulseActive,
      }"
      :style="{ '--bezier-mx': pointerX, '--bezier-my': pointerY }"
      role="switch"
      :aria-checked="pageAnimationsEnabled"
      :aria-busy="isBusy"
      :disabled="isBusy"
      aria-labelledby="settings-page-animation-title"
      aria-describedby="settings-page-animation-hint"
      @click="togglePageAnimations"
      @pointermove="handlePointerMove"
      @pointerleave="handlePointerLeave"
    >
      <!-- 内部裁切画布：承载鼠标微光、开启扫光与无畸变贝塞尔星图 -->
      <span class="bezier-canvas" aria-hidden="true">
        <span class="bezier-sheen" />
        <span class="bezier-sweep" />
        <span class="bezier-stage">
          <svg
            class="bezier-svg"
            viewBox="0 0 380 48"
            preserveAspectRatio="xMaxYMid meet"
          >
            <defs>
              <linearGradient :id="curveGradientId" x1="0%" y1="0%" x2="100%" y2="0%">
                <stop offset="0%" stop-color="var(--ds-brand)" stop-opacity="0.22" />
                <stop offset="48%" stop-color="var(--ds-brand-hover)" stop-opacity="1" />
                <stop offset="100%" stop-color="var(--ds-brand)" stop-opacity="0.34" />
              </linearGradient>
              <filter :id="curveBlurFilterId" x="-10%" y="-60%" width="120%" height="220%">
                <feGaussianBlur stdDeviation="3.2" />
              </filter>
            </defs>

            <!-- 精密上下标线与水平基准轴 -->
            <line class="bezier-grid" x1="24" y1="36" x2="356" y2="36" stroke-dasharray="1 5" />
            <line class="bezier-grid" x1="24" y1="12" x2="356" y2="12" stroke-dasharray="1 5" />
            <line class="bezier-grid is-axis" x1="24" y1="24" x2="356" y2="24" />

            <!-- 底层柔焦光影重影（呼应 blur 过渡） -->
            <path class="bezier-curve-glow" :filter="`url(#${curveBlurFilterId})`" />

            <!-- 切线辅助虚线 -->
            <path class="bezier-tangent bezier-tangent-start" />
            <path class="bezier-tangent bezier-tangent-end" />

            <!-- 主缓动曲线与沿轨缓流微光 -->
            <path class="bezier-curve-main" :stroke="pageAnimationsEnabled ? `url(#${curveGradientId})` : undefined" />
            <path class="bezier-curve-shimmer" />

            <!-- 菱形贝塞尔控制点 P1 / P2 -->
            <g class="bezier-handle bezier-handle-start">
              <rect
                x="-2.4"
                y="-2.4"
                width="4.8"
                height="4.8"
                transform="rotate(45)"
                class="bezier-handle-diamond"
              />
            </g>
            <g class="bezier-handle bezier-handle-end">
              <rect
                x="-2.4"
                y="-2.4"
                width="4.8"
                height="4.8"
                transform="rotate(45)"
                class="bezier-handle-diamond"
              />
            </g>

            <!-- 曲线中点 (t=0.5) 光学准镜 -->
            <g class="bezier-lens">
              <circle cx="0" cy="0" r="6" class="bezier-lens-ring" />
              <circle cx="0" cy="0" r="2.1" class="bezier-lens-core" />
            </g>
          </svg>
        </span>
      </span>

      <!-- 左侧状态读数 -->
      <span class="bezier-left" :class="{ 'is-refocusing': isPulseActive }">
        <span class="bezier-mark" aria-hidden="true" />
        <span class="bezier-copy">
          <span class="bezier-title">{{ statusTitle }}</span>
          <span class="bezier-sub">{{ statusSubtitle }}</span>
        </span>
      </span>

      <!-- 右侧技术码与光学准星 -->
      <span class="bezier-right">
        <span v-if="!isBusy" class="bezier-hover-cue">{{ hoverCueText }}</span>
        <span class="bezier-status-group">
          <span class="bezier-code type-mono">{{ statusCode }}</span>
          <span class="bezier-reticle" aria-hidden="true">
            <span class="bezier-reticle-ring" />
            <span class="bezier-reticle-core" />
          </span>
        </span>
      </span>
    </button>
  </SettingsSection>
</template>

<style scoped lang="scss">
// =============== 整行轨道容器 ===============
.bezier-switch {
  --bezier-mx: 50%;
  --bezier-my: 50%;
  --bezier-bg: var(--ds-bg-panel-elevated);
  --bezier-glow-opacity: 0.12;
  --bezier-sheen-color: var(--ds-hover-bg);
  --bracket-size: 10px;
  position: relative;
  display: flex;
  box-sizing: border-box;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  width: 100%;
  height: var(--ds-settings-control-height, 34px);
  padding: 0 12px;
  border: 1px solid var(--ds-border-default);
  border-radius: 4px;
  background-color: var(--bezier-bg);
  background-clip: padding-box;
  color: var(--ds-text-primary);
  font: inherit;
  text-align: left;
  appearance: none;
  cursor: pointer;
  isolation: isolate;
  transition:
    border-color 220ms ease,
    background-color 220ms ease,
    transform 120ms cubic-bezier(0.22, 1, 0.36, 1),
    opacity 180ms ease;

  --bracket-inset: -1px;

  &.ds-bracket-hover::after {
    z-index: 4;
  }

  &:hover:not(:disabled) {
    border-color: var(--ds-border-strong);
  }

  &:hover:not(:disabled) .bezier-sheen {
    opacity: 1;
  }

  &:hover:not(:disabled) .bezier-hover-cue {
    opacity: 0.85;
    transform: translateX(0);
  }

  &:active:not(:disabled) {
    transform: scale(0.996);
  }

  &:disabled {
    cursor: wait;
    opacity: 0.76;
  }

  &[aria-checked='true'] {
    border-color: color-mix(in srgb, var(--ds-brand) 30%, var(--ds-border-default));
    background-image: linear-gradient(
      90deg,
      var(--bezier-bg) 0%,
      color-mix(in srgb, var(--ds-brand) 3.5%, var(--bezier-bg)) 56%,
      color-mix(in srgb, var(--ds-brand) 8%, var(--bezier-bg)) 100%
    );
  }
}

:root[data-theme='dark'] .bezier-switch {
  --bezier-bg: var(--ds-bg-panel);
  --bezier-glow-opacity: 0.42;
  --bezier-sheen-color: color-mix(in srgb, var(--ds-brand) 9%, transparent);
}

// =============== 内部裁切光学画布 ===============
.bezier-canvas {
  position: absolute;
  inset: 0;
  z-index: 0;
  overflow: hidden;
  border-radius: inherit;
  pointer-events: none;
}

.bezier-sheen {
  position: absolute;
  inset: 0;
  opacity: 0;
  background: radial-gradient(
    240px circle at var(--bezier-mx) var(--bezier-my),
    var(--bezier-sheen-color),
    transparent 72%
  );
  transition: opacity 220ms ease;
}

.bezier-sweep {
  position: absolute;
  inset: 0;
  opacity: 0;
  background: linear-gradient(
    90deg,
    transparent 0%,
    color-mix(in srgb, var(--ds-brand) 15%, transparent) 50%,
    transparent 100%
  );
}

.bezier-switch.is-pulsing .bezier-sweep {
  animation: bezier-sweep-wave 520ms cubic-bezier(0.22, 1, 0.36, 1) both;
}

// =============== 贝塞尔星图视口 ===============
.bezier-stage {
  position: absolute;
  top: 0;
  right: 94px;
  bottom: 0;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  width: min(360px, 56%);
  -webkit-mask-image: linear-gradient(90deg, transparent 0%, #000 18%, #000 90%, transparent 100%);
  mask-image: linear-gradient(90deg, transparent 0%, #000 18%, #000 90%, transparent 100%);
}

.bezier-svg {
  display: block;
  width: 100%;
  height: 100%;
  overflow: visible;
}

.bezier-grid {
  stroke: var(--ds-border-default);
  stroke-width: 0.75;
  opacity: 0.42;

  &.is-axis {
    opacity: 0.28;
  }
}

.bezier-curve-glow {
  fill: none;
  stroke: var(--ds-brand);
  stroke-width: 5.5;
  stroke-linecap: round;
  opacity: 0;
  d: path('M 24 24 C 120 24 260 24 356 24');
  transition:
    d 460ms cubic-bezier(0.22, 1, 0.36, 1),
    opacity 300ms ease;
}

.bezier-curve-main {
  fill: none;
  stroke: var(--ds-text-muted);
  stroke-width: 1.35;
  stroke-linecap: round;
  opacity: 0.44;
  d: path('M 24 24 C 120 24 260 24 356 24');
  transition:
    d 460ms cubic-bezier(0.22, 1, 0.36, 1),
    stroke 260ms ease,
    opacity 260ms ease;
}

.bezier-curve-shimmer {
  fill: none;
  stroke: var(--ds-brand-hover);
  stroke-width: 1.85;
  stroke-linecap: round;
  stroke-dasharray: 20 360;
  d: path('M 24 36 C 145 36 168 10 356 12');
  opacity: 0;
  transition: opacity 280ms ease;
}

.bezier-tangent {
  fill: none;
  stroke: var(--ds-brand);
  stroke-width: 0.8;
  stroke-dasharray: 2 3;
  opacity: 0;
  transition:
    d 460ms cubic-bezier(0.22, 1, 0.36, 1),
    opacity 280ms ease;
}

.bezier-tangent-start {
  d: path('M 24 24 L 104 24');
}

.bezier-tangent-end {
  d: path('M 356 24 L 276 24');
}

.bezier-handle,
.bezier-lens {
  transition:
    transform 460ms cubic-bezier(0.22, 1, 0.36, 1),
    opacity 280ms ease;
}

.bezier-handle-start {
  transform: translate(104px, 24px);
  opacity: 0;
}

.bezier-handle-end {
  transform: translate(276px, 24px);
  opacity: 0;
}

.bezier-handle-diamond {
  fill: var(--bezier-bg);
  stroke: var(--ds-brand);
  stroke-width: 1;
}

.bezier-lens {
  transform: translate(190px, 24px) scale(0.75);
  opacity: 0.52;
}

.bezier-lens-ring {
  fill: none;
  stroke: var(--ds-text-muted);
  stroke-width: 0.85;
  stroke-dasharray: 3 2.5;
  opacity: 0.72;
  transition: stroke 260ms ease;
}

.bezier-lens-core {
  fill: var(--ds-text-muted);
  transition: fill 260ms ease;
}

// 开启态展开曲线、切线、菱形控柄与沿轨缓流微光
.bezier-switch[aria-checked='true'] {
  .bezier-curve-glow {
    opacity: var(--bezier-glow-opacity);
    d: path('M 24 36 C 145 36 168 10 356 12');
  }

  .bezier-curve-main {
    opacity: 1;
    d: path('M 24 36 C 145 36 168 10 356 12');
  }

  .bezier-curve-shimmer {
    opacity: 0.9;
    animation: bezier-orbit-flow 4.2s cubic-bezier(0.35, 0, 0.25, 1) infinite;
  }

  .bezier-tangent-start {
    opacity: 0.44;
    d: path('M 24 36 L 145 36');
  }

  .bezier-tangent-end {
    opacity: 0.44;
    d: path('M 356 12 L 168 10');
  }

  .bezier-handle-start {
    transform: translate(145px, 36px);
    opacity: 0.86;
  }

  .bezier-handle-end {
    transform: translate(168px, 10px);
    opacity: 0.86;
  }

  .bezier-lens {
    transform: translate(165px, 23.25px) scale(1);
    opacity: 1;
  }

  .bezier-lens-ring {
    stroke: var(--ds-brand);
  }

  .bezier-lens-core {
    fill: var(--ds-brand);
  }
}

// =============== 左侧读数 ===============
.bezier-left {
  position: relative;
  z-index: 2;
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;

  &.is-refocusing {
    animation: bezier-text-refocus 360ms cubic-bezier(0.22, 1, 0.36, 1) both;
  }
}

.bezier-mark {
  flex-shrink: 0;
  width: 2px;
  height: 12px;
  border-radius: 2px;
  background: var(--ds-border-default);
  transition:
    height 240ms ease,
    background-color 240ms ease,
    box-shadow 240ms ease;
}

.bezier-switch[aria-checked='true'] .bezier-mark {
  height: 16px;
  background: var(--ds-brand);
  box-shadow: 0 0 8px var(--ds-brand-glow);
}

.bezier-copy {
  display: flex;
  align-items: baseline;
  gap: 8px;
  min-width: 0;
}

.bezier-title {
  color: var(--ds-text-primary);
  font-size: 13px;
  font-weight: 700;
  white-space: nowrap;
}

.bezier-sub {
  overflow: hidden;
  color: var(--ds-text-muted);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

// =============== 右侧技术码与光学准星 ===============
.bezier-right {
  position: relative;
  z-index: 2;
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  gap: 8px;
}

.bezier-hover-cue {
  color: var(--ds-text-muted);
  font-size: 11px;
  white-space: nowrap;
  opacity: 0;
  transform: translateX(4px);
  transition:
    opacity 180ms ease,
    transform 200ms ease;
}

.bezier-status-group {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding-left: 10px;
  border-left: 1px solid var(--ds-border-subtle);
}

.bezier-code {
  min-width: 44px;
  color: var(--ds-text-muted);
  font-size: 11px;
  font-weight: 600;
  text-align: right;
  transition: color 200ms ease;
}

.bezier-switch[aria-checked='true'] .bezier-code {
  color: var(--ds-brand);
}

.bezier-reticle {
  position: relative;
  display: grid;
  flex-shrink: 0;
  place-items: center;
  width: 16px;
  height: 16px;
}

.bezier-reticle-ring {
  position: absolute;
  inset: 1px;
  border: 1px solid var(--ds-border-default);
  border-radius: 50%;
  transition:
    border-color 240ms ease,
    transform 300ms cubic-bezier(0.22, 1, 0.36, 1);
}

.bezier-switch[aria-checked='true'] .bezier-reticle-ring {
  border-color: color-mix(in srgb, var(--ds-brand) 62%, transparent);
  transform: scale(1.08);
}

.bezier-switch.is-busy .bezier-reticle-ring {
  border-style: dashed;
  border-color: var(--ds-brand);
  animation: bezier-reticle-spin 1.1s linear infinite;
}

.bezier-reticle-core {
  width: 5px;
  height: 5px;
  border: 1.5px solid var(--ds-text-muted);
  border-radius: 50%;
  background: transparent;
  transition:
    width 240ms cubic-bezier(0.22, 1, 0.36, 1),
    height 240ms cubic-bezier(0.22, 1, 0.36, 1),
    border-color 240ms ease,
    background-color 240ms ease,
    box-shadow 240ms ease;
}

.bezier-switch[aria-checked='true'] .bezier-reticle-core {
  width: 6px;
  height: 6px;
  border-color: var(--ds-brand);
  background: var(--ds-brand);
  box-shadow: 0 0 8px var(--ds-brand-glow);
}

// =============== 窄视口响应 ===============
@container settings-page (max-width: 580px) {
  .bezier-sub,
  .bezier-hover-cue {
    display: none;
  }

  .bezier-stage {
    right: 92px;
    width: min(260px, 56%);
  }
}

// =============== 动效定义 ===============
@keyframes bezier-orbit-flow {
  from {
    stroke-dashoffset: 380;
  }

  to {
    stroke-dashoffset: 0;
  }
}

@keyframes bezier-sweep-wave {
  0% {
    opacity: 0;
    transform: translateX(-110%);
  }

  24% {
    opacity: 1;
  }

  100% {
    opacity: 0;
    transform: translateX(130%);
  }
}

@keyframes bezier-text-refocus {
  0% {
    opacity: 0.42;
    filter: blur(3px);
  }

  100% {
    opacity: 1;
    filter: blur(0);
  }
}

@keyframes bezier-reticle-spin {
  to {
    transform: rotate(360deg);
  }
}

@media (prefers-reduced-motion: reduce) {
  .bezier-curve-shimmer,
  .bezier-switch.is-pulsing .bezier-sweep,
  .bezier-left.is-refocusing,
  .bezier-switch.is-busy .bezier-reticle-ring {
    animation: none !important;
  }
}
</style>
