<script setup lang="ts">
import {
  ArrowRight,
  ChevronLeft,
  ChevronRight,
  ExternalLink,
  Loader2,
  Megaphone,
  Newspaper,
  Sparkles,
} from '@lucide/vue'
import {computed, onBeforeUnmount, onMounted, reactive, ref, watch} from 'vue'
import type {CommunityBannerActionType, CommunityBannerItem} from '../../types/community'
import {
  bannerActionLabel,
  bannerKindLabel,
  formatBannerWindow,
  resolveBannerImageUrl,
} from '../../utils/community'

// =============== 社区首页 3D 景深层叠轮播 ===============
// 说明：支持 1 条全宽展示、2 条全宽平滑切换、3 条及以上 3D 景深左右翼展层叠轮播；
//       内置自动轮播进度条、键盘方向键与水平拖拽切屏、以及深空地平线哑光回退底图。
// 边界：不直接发请求或打开外链，所有点击动作经 select 事件交给组合式状态编排；
//       悬停、聚焦、切离页面或系统开启减少动态时自动暂停轮播推进。

const AUTO_PLAY_MS = 6000
const SWIPE_THRESHOLD_PX = 44

const props = defineProps<{
  readonly items: readonly CommunityBannerItem[]
  readonly activeIndex: number
  readonly busyBannerId: number
  readonly serverAddress: string
  readonly serverAddressReady: boolean
  readonly active: boolean
}>()

const emit = defineEmits<{
  (event: 'update:activeIndex', index: number): void
  (event: 'select', item: CommunityBannerItem): void
}>()

const hovered = ref(false)
const focusedWithin = ref(false)
const reducedMotion = ref(false)
const progressEpoch = ref(0)

let autoTimer: ReturnType<typeof setInterval> | undefined
let dragStartX: number | null = null
let dragPointerId: number | null = null
let suppressNextClick = false
let motionMediaQuery: MediaQueryList | null = null

const count = computed(() => props.items.length)
const normalizedIndex = computed(() => {
  if (!count.value) return 0
  return ((props.activeIndex % count.value) + count.value) % count.value
})
const prevIndex = computed(() => (normalizedIndex.value - 1 + count.value) % count.value)
const nextIndex = computed(() => (normalizedIndex.value + 1) % count.value)
const isAutoPaused = computed(() => (
  !props.active || count.value <= 1 || hovered.value || focusedWithin.value || reducedMotion.value
))
const stageModeClass = computed(() => {
  if (count.value <= 1) return 'is-single'
  if (count.value === 2) return 'is-pair'
  return 'is-depth'
})

// =============== 轮播封面状态 ===============
// 以条目 ID 和实际请求地址记录状态，排期检查或页面恢复重建列表时仍可复用已加载的封面。
const imageStates = reactive(new Map<string, 'loaded' | 'failed'>())
const slides = computed(() => props.items.map((item) => {
  const imageSrc = resolveBannerImageUrl(item.imageUrl, props.serverAddress, props.serverAddressReady)
  return {item, imageSrc, imageKey: `${item.id}:${imageSrc}`}
}))

watch(slides, (list) => {
  const imageKeys = new Set(list.map(({imageKey}) => imageKey))
  for (const [key, state] of imageStates) {
    // 移除离开列表的封面状态，并在刷新时允许失败的封面重试。
    if (!imageKeys.has(key) || state === 'failed') imageStates.delete(key)
  }
})

// 切换焦点条目时重置进度条周期，保证当前指示条从 0 重新推进。
watch(normalizedIndex, () => {
  progressEpoch.value++
})

function slidePositionClass(index: number): string {
  if (count.value <= 1) return 'pos-single'
  if (count.value === 2) {
    if (index === normalizedIndex.value) return 'pos-pair-active'
    return index > normalizedIndex.value ? 'pos-pair-next' : 'pos-pair-prev'
  }
  if (index === normalizedIndex.value) return 'pos-center'
  if (index === prevIndex.value) return 'pos-prev'
  if (index === nextIndex.value) return 'pos-next'
  return 'pos-hidden'
}

function isPrimarySlide(index: number): boolean {
  return count.value <= 1 || index === normalizedIndex.value
}

function formatSlideCounter(index: number): string {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(index + 1)} / ${pad(count.value)}`
}

function goTo(index: number): void {
  if (count.value <= 1) return
  const next = ((index % count.value) + count.value) % count.value
  emit('update:activeIndex', next)
}

function step(delta: number): void {
  goTo(normalizedIndex.value + delta)
}

function isActionable(item: CommunityBannerItem): boolean {
  return item.action.type !== 'none'
}

function actionIconFor(type: CommunityBannerActionType) {
  switch (type) {
    case 'announcement':
      return Megaphone
    case 'post':
      return Newspaper
    case 'activity':
      return Sparkles
    case 'url':
      return ExternalLink
    default:
      return Sparkles
  }
}

function actionLabelFor(type: CommunityBannerActionType): string {
  if (type === 'activity') return '进入活动'
  return bannerActionLabel(type)
}

function handleSlideActivate(item: CommunityBannerItem, index: number): void {
  if (suppressNextClick) {
    suppressNextClick = false
    return
  }
  if (index !== normalizedIndex.value) {
    goTo(index)
    return
  }
  if (!isActionable(item) || props.busyBannerId) return
  emit('select', item)
}

// =============== 水平拖拽与键盘切屏 ===============
function handlePointerDown(event: PointerEvent): void {
  if (count.value <= 1 || event.button !== 0) return
  const target = event.target as HTMLElement | null
  if (target?.closest('button')) return
  dragStartX = event.clientX
  dragPointerId = event.pointerId
  suppressNextClick = false
}

function handlePointerUp(event: PointerEvent): void {
  if (dragStartX === null || dragPointerId !== event.pointerId) return
  const deltaX = event.clientX - dragStartX
  dragStartX = null
  dragPointerId = null
  if (Math.abs(deltaX) >= SWIPE_THRESHOLD_PX) {
    suppressNextClick = true
    step(deltaX < 0 ? 1 : -1)
    setTimeout(() => {
      suppressNextClick = false
    }, 0)
  }
}

function handlePointerCancel(): void {
  dragStartX = null
  dragPointerId = null
}

function handleKeydown(event: KeyboardEvent): void {
  if (count.value <= 1) return
  if (event.key === 'ArrowLeft') {
    event.preventDefault()
    step(-1)
  } else if (event.key === 'ArrowRight') {
    event.preventDefault()
    step(1)
  }
}

// =============== 自动轮播与减少动态监听 ===============
function syncReducedMotion(): void {
  reducedMotion.value = Boolean(motionMediaQuery?.matches)
}

function restartAutoPlay(): void {
  clearInterval(autoTimer)
  autoTimer = undefined
  if (isAutoPaused.value) return
  autoTimer = setInterval(() => {
    if (document.visibilityState === 'visible') {
      step(1)
    }
  }, AUTO_PLAY_MS)
}

watch([isAutoPaused, normalizedIndex], restartAutoPlay, {immediate: true})

onMounted(() => {
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    motionMediaQuery = window.matchMedia('(prefers-reduced-motion: reduce)')
    syncReducedMotion()
    motionMediaQuery.addEventListener?.('change', syncReducedMotion)
  }
  restartAutoPlay()
})

onBeforeUnmount(() => {
  clearInterval(autoTimer)
  motionMediaQuery?.removeEventListener?.('change', syncReducedMotion)
})
</script>

<template>
  <!-- ~ 社区焦点 3D 景深层叠轮播 -->
  <!-- * 说明：1 条静态全宽、2 条全宽平滑滑切、3 条及以上居中主图叠加左右 3D 景深翼展 -->
  <!-- * 交互：点击侧翼、边缘箭标、进度指示条、左右方向键或水平拖拽切屏；点击主图触发受控跳转 -->
  <!-- * 依赖：CommunityBannerItem 列表、服务器基址、页面活跃态与系统减少动态偏好 -->
  <!-- * 边界：空列表时不渲染；封面失败自动切换戴森球星轨几何底板；纯展示项不显示按钮与点击态 -->
  <section
    v-if="count > 0"
    class="banner-carousel"
    :class="{'is-paused': isAutoPaused}"
    aria-roledescription="carousel"
    aria-label="社区焦点轮播"
    @pointerenter="hovered = true"
    @pointerleave="hovered = false"
    @focusin="focusedWithin = true"
    @focusout="focusedWithin = false"
    @keydown="handleKeydown"
  >
    <div
      class="banner-stage"
      :class="stageModeClass"
      @pointerdown="handlePointerDown"
      @pointerup="handlePointerUp"
      @pointercancel="handlePointerCancel"
    >
      <article
        v-for="({item, imageSrc, imageKey}, index) in slides"
        :key="item.id"
        class="banner-slide"
        :class="[
          slidePositionClass(index),
          `kind-${item.kind}`,
          {
            'ds-bracket-hover': isPrimarySlide(index) && isActionable(item),
            'is-actionable': !isPrimarySlide(index) || isActionable(item),
            'is-busy': busyBannerId === item.id,
          },
        ]"
        :tabindex="isPrimarySlide(index) && isActionable(item) ? 0 : -1"
        :aria-hidden="!isPrimarySlide(index) && count <= 2"
        @click="handleSlideActivate(item, index)"
        @keydown.enter.prevent="handleSlideActivate(item, index)"
        @keydown.space.prevent="handleSlideActivate(item, index)"
      >
        <div class="banner-media" aria-hidden="true">
          <!-- ~ 深空地平线哑光回退底图 -->
          <!-- * 说明：封面下载中或无图/失败时展示戴森环地平线哑光底图与克制的条目氛围光，下载中叠加轻柔扫光 -->
          <div
            class="banner-fallback-art"
            :class="[
              `kind-${item.kind}`,
              {'is-image-loading': Boolean(imageSrc) && !imageStates.get(imageKey)},
            ]"
          />

          <img
            v-if="imageSrc && imageStates.get(imageKey) !== 'failed'"
            :key="imageKey"
            :src="imageSrc"
            :class="{'is-loaded': imageStates.get(imageKey) === 'loaded'}"
            alt=""
            draggable="false"
            referrerpolicy="no-referrer"
            @load="imageStates.set(imageKey, 'loaded')"
            @error="imageStates.set(imageKey, 'failed')"
          />
          <div class="banner-scrim" />
          <div class="banner-rim" />
        </div>

        <div class="banner-overlay">
          <div class="banner-top-bar">
            <div v-if="formatBannerWindow(item.publishedAt, item.startsAt, item.endsAt)" class="banner-window-pill">
              <span class="banner-kicker-dot" :class="`kind-${item.kind}`" aria-hidden="true" />
              <span class="type-mono">{{ formatBannerWindow(item.publishedAt, item.startsAt, item.endsAt) }}</span>
            </div>
            <span v-else class="banner-top-spacer" aria-hidden="true" />

            <span v-if="count > 1" class="banner-counter type-display" aria-hidden="true">
              {{ formatSlideCounter(index) }}
            </span>
          </div>

          <div class="banner-copy">
            <h2 class="banner-title" :title="item.title">{{ item.title }}</h2>
            <p v-if="item.subtitle" class="banner-subtitle">{{ item.subtitle }}</p>
          </div>

          <div class="banner-footer">
            <span v-if="isActionable(item)" class="banner-cta" :class="{'is-activity': item.action.type === 'activity'}">
              <Loader2 v-if="busyBannerId === item.id" :size="13" class="is-spin" aria-hidden="true" />
              <component :is="actionIconFor(item.action.type)" v-else :size="13" aria-hidden="true" />
              <span>{{ busyBannerId === item.id ? '正在打开…' : actionLabelFor(item.action.type) }}</span>
              <ArrowRight v-if="busyBannerId !== item.id && item.action.type !== 'url'" :size="13" class="cta-arrow" aria-hidden="true" />
            </span>
          </div>
        </div>

        <span class="banner-corner-tag" :class="`kind-${item.kind}`">
          {{ bannerKindLabel(item.kind) }}
        </span>
        <span
          v-if="count > 2"
          class="banner-corner-tag is-wing-left"
          :class="`kind-${item.kind}`"
          aria-hidden="true"
        >
          {{ bannerKindLabel(item.kind) }}
        </span>
      </article>

      <template v-if="count > 1">
        <button
          type="button"
          class="banner-nav-zone is-prev"
          aria-label="上一条轮播"
          @click.stop="step(-1)"
        >
          <span class="banner-nav-chevron" aria-hidden="true">
            <ChevronLeft :size="26" :stroke-width="1.5" />
          </span>
        </button>
        <button
          type="button"
          class="banner-nav-zone is-next"
          aria-label="下一条轮播"
          @click.stop="step(1)"
        >
          <span class="banner-nav-chevron" aria-hidden="true">
            <ChevronRight :size="26" :stroke-width="1.5" />
          </span>
        </button>
      </template>
    </div>

    <div v-if="count > 1" class="banner-controls">
      <div class="banner-dots" role="tablist" aria-label="轮播切换指示">
        <button
          v-for="(item, index) in items"
          :key="item.id"
          type="button"
          role="tab"
          class="banner-dot"
          :class="{'is-active': index === normalizedIndex}"
          :aria-selected="index === normalizedIndex"
          :aria-label="`切换到第 ${index + 1} 条：${item.title}`"
          @click="goTo(index)"
        >
          <span
            v-if="index === normalizedIndex"
            :key="progressEpoch"
            class="banner-dot-fill"
            :style="{'--banner-duration': `${AUTO_PLAY_MS}ms`}"
            aria-hidden="true"
          />
        </button>
      </div>
    </div>
  </section>
</template>

<style scoped lang="scss">
.banner-carousel {
  width: 100%;
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  gap: 10px;
  user-select: none;
}

// 响应式轮播舞台高度：小窗维持紧凑比例避免挤压讨论墙，大屏随容器宽与视口高协同增高并设上限。
.banner-stage {
  position: relative;
  height: var(--community-banner-stage-height, clamp(244px, min(26cqi, 35vh), 420px));
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  perspective: 1200px;

  &.is-single,
  &.is-pair {
    height: var(--community-banner-stage-height-flat, clamp(232px, min(24.5cqi, 33.5vh), 400px));
  }
}

.banner-slide {
  --slide-border-color: var(--ds-border-default);
  --bracket-color: rgb(255 255 255 / 0.88);
  --bracket-size: 16px;
  position: absolute;
  top: 0;
  height: 100%;
  width: 70%;
  border-radius: 4px;
  overflow: hidden;
  background: #070d1a;
  outline: none;
  backface-visibility: hidden;
  transition:
    transform 460ms cubic-bezier(0.22, 1, 0.36, 1),
    opacity 320ms ease,
    filter 320ms ease,
    box-shadow 320ms ease;

  // 说明：轮播卡片需 overflow: hidden 裁剪封面与角标，使用 ::before 内描边使 ::after 悬停圆角流光与外框精确贴合。
  &::before {
    content: '';
    position: absolute;
    inset: 0;
    z-index: 4;
    border-radius: inherit;
    box-shadow: inset 0 0 0 1px var(--slide-border-color);
    pointer-events: none;
    transition: box-shadow 180ms ease;
  }

  &.ds-bracket-hover::after {
    z-index: 5;
  }

  &.is-actionable {
    cursor: pointer;
  }

  &.pos-single {
    position: relative;
    width: 100%;
    z-index: 3;
    transform: none;
    opacity: 1;
    --slide-border-color: var(--ds-border-strong);
    box-shadow: 0 10px 28px rgb(0 0 0 / 0.16);
  }

  &.pos-pair-active {
    width: 100%;
    z-index: 3;
    transform: translate3d(0, 0, 0);
    opacity: 1;
    --slide-border-color: var(--ds-border-strong);
    box-shadow: 0 10px 28px rgb(0 0 0 / 0.16);
  }

  &.pos-pair-prev {
    width: 100%;
    z-index: 1;
    transform: translate3d(-12%, 0, 0) scale(0.96);
    opacity: 0;
    pointer-events: none;
  }

  &.pos-pair-next {
    width: 100%;
    z-index: 1;
    transform: translate3d(12%, 0, 0) scale(0.96);
    opacity: 0;
    pointer-events: none;
  }

  &.pos-center {
    z-index: 4;
    transform: translate3d(0, 0, 0) scale(1);
    opacity: 1;
    filter: none;
    --slide-border-color: var(--ds-border-strong);
    box-shadow: 0 12px 32px rgb(0 0 0 / 0.22);
  }

  &.pos-prev {
    z-index: 2;
    transform: translate3d(-30%, 0, -60px) scale(0.84) rotateY(4deg);
    opacity: 0.92;
    filter: saturate(0.86) brightness(0.82);

    &:hover {
      opacity: 1;
      filter: saturate(0.98) brightness(0.94);
      transform: translate3d(-29%, 0, -40px) scale(0.865) rotateY(2deg);
    }
  }

  &.pos-next {
    z-index: 2;
    transform: translate3d(30%, 0, -60px) scale(0.84) rotateY(-4deg);
    opacity: 0.92;
    filter: saturate(0.86) brightness(0.82);

    &:hover {
      opacity: 1;
      filter: saturate(0.98) brightness(0.94);
      transform: translate3d(29%, 0, -40px) scale(0.865) rotateY(-2deg);
    }
  }

  &.pos-hidden {
    z-index: 0;
    transform: translate3d(0, 0, -100px) scale(0.76);
    opacity: 0;
    pointer-events: none;
  }

  &.pos-center:hover .banner-media img,
  &.pos-single:hover .banner-media img,
  &.pos-pair-active:hover .banner-media img {
    transform: scale(1.028);
  }

  &.pos-center:hover .banner-cta,
  &.pos-single:hover .banner-cta,
  &.pos-pair-active:hover .banner-cta {
    background: rgb(255 255 255 / 0.22);
    border-color: rgb(255 255 255 / 0.54);
  }

  &.pos-center:hover .cta-arrow,
  &.pos-single:hover .cta-arrow,
  &.pos-pair-active:hover .cta-arrow {
    transform: translateX(3px);
  }
}

:root[data-theme='dark'] .banner-slide {
  --bracket-color: var(--ds-brand);

  &.pos-center,
  &.pos-single,
  &.pos-pair-active {
    box-shadow: 0 14px 38px rgb(0 0 0 / 0.52);
  }
}

.banner-media {
  position: absolute;
  inset: 0;

  img {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
    opacity: 0;
    transition:
      opacity 260ms ease,
      transform 540ms cubic-bezier(0.22, 1, 0.36, 1);

    &.is-loaded {
      opacity: 1;
    }
  }
}

.banner-fallback-art {
  --fallback-glow: rgb(76 194 255 / 0.14);
  position: absolute;
  inset: 0;
  overflow: hidden;
  background-color: #050a14;
  background-image:
    radial-gradient(ellipse 56% 74% at 84% 58%, var(--fallback-glow), transparent 72%),
    url('../../assets/images/community/banner-loading-dark.webp');
  background-size: cover;
  background-position: center;
  background-repeat: no-repeat;

  &.kind-event {
    --fallback-glow: rgb(255 193 90 / 0.16);
  }

  &.kind-promotion {
    --fallback-glow: rgb(62 224 176 / 0.14);
  }

  &.kind-featured {
    --fallback-glow: rgb(139 124 255 / 0.16);
  }

  // 说明：回退底图将戴森环主体与氛围光置于右侧以为居中主图文案预留左侧暗部留白；
  //       卡片退入左侧翼展位（pos-prev）时，仅左侧约四分之一露出，故通过静态水平镜像层平滑淡入，
  //       使左翼对称呈现星环、地平线与分类氛围光，同时避免直接翻转 scaleX 产生横向压扁动画。
  &::before {
    content: '';
    position: absolute;
    inset: 0;
    background-image:
      radial-gradient(ellipse 56% 74% at 84% 58%, var(--fallback-glow), transparent 72%),
      url('../../assets/images/community/banner-loading-dark.webp');
    background-size: cover;
    background-position: center;
    background-repeat: no-repeat;
    transform: scaleX(-1);
    opacity: 0;
    pointer-events: none;
    transition: opacity 340ms ease;
  }

  &.is-image-loading::after {
    content: '';
    position: absolute;
    inset: 0 -35%;
    z-index: 1;
    transform: translateX(-100%);
    background: linear-gradient(
      104deg,
      transparent 30%,
      rgb(168 214 255 / 0.1) 50%,
      transparent 70%
    );
    animation: banner-fallback-sheen 2.2s cubic-bezier(0.4, 0, 0.2, 1) infinite;
    pointer-events: none;
  }
}

.banner-slide.pos-prev .banner-fallback-art::before {
  opacity: 1;
}

@keyframes banner-fallback-sheen {
  100% {
    transform: translateX(100%);
  }
}

.ds-page-animations-off .banner-fallback-art.is-image-loading::after {
  display: none;
  animation: none;
}

.banner-scrim {
  position: absolute;
  inset: 0;
  background:
    linear-gradient(100deg, rgb(4 8 18 / 0.88) 0%, rgb(4 8 18 / 0.56) 48%, rgb(4 8 18 / 0.16) 80%, rgb(4 8 18 / 0.32) 100%),
    linear-gradient(to top, rgb(4 8 18 / 0.44) 0%, transparent 45%);
  transition: opacity 280ms ease;
}

// 侧翼预览卡已隐藏文字叠层，同步淡出左侧重压暗遮罩，保证上一张封面与下一张封面亮度观感一致。
.banner-slide:not(.pos-center):not(.pos-single):not(.pos-pair-active) .banner-scrim {
  opacity: 0;
}

.banner-rim {
  position: absolute;
  inset: 0;
  box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.14);
  pointer-events: none;
}

.banner-overlay {
  position: relative;
  z-index: 2;
  height: 100%;
  padding: 18px 24px 18px;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  color: #f1f5f9;
  transition: opacity 220ms ease;
}

.banner-slide:not(.pos-center):not(.pos-single):not(.pos-pair-active) .banner-overlay {
  opacity: 0;
  pointer-events: none;
}

.banner-top-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 22px;
}

.banner-window-pill {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 2px 9px;
  border-radius: 4px;
  border: 1px solid rgb(255 255 255 / 0.16);
  background: rgb(5 10 22 / 0.5);
  font-size: 11px;
  color: rgb(226 232 240 / 0.88);
  backdrop-filter: blur(6px);
}

.banner-top-spacer {
  display: inline-block;
}

.banner-kicker-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  flex-shrink: 0;
  background: #4cc2ff;

  &.kind-event { background: #ffc15a; }
  &.kind-promotion { background: #3ee0b0; }
  &.kind-featured { background: #a78bfa; }
}

.banner-counter {
  padding: 2px 8px;
  border-radius: 4px;
  background: rgb(5 10 22 / 0.48);
  border: 1px solid rgb(255 255 255 / 0.14);
  font-size: 11px;
  font-weight: 600;
  color: rgb(226 232 240 / 0.82);
}

.banner-copy {
  max-width: min(520px, 76%);
}

.banner-title {
  margin: 0 0 6px;
  font-size: 20px;
  font-weight: 700;
  line-height: 1.32;
  color: #ffffff;
  text-shadow: 0 1px 10px rgb(0 0 0 / 0.34);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.banner-subtitle {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.58;
  color: rgb(232 238 248 / 0.86);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.banner-footer {
  min-height: 30px;
  display: flex;
  align-items: center;
}

.banner-cta {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 12px;
  border-radius: 4px;
  font-size: 12px;
  font-weight: 600;
  color: #ffffff;
  border: 1px solid rgb(255 255 255 / 0.3);
  background: rgb(255 255 255 / 0.13);
  backdrop-filter: blur(6px);
  transition: background-color 150ms ease, border-color 150ms ease;

  &.is-activity {
    border-color: rgb(255 202 110 / 0.52);
    background: rgb(255 193 90 / 0.2);
    color: #fff6df;
  }
}

.cta-arrow {
  transition: transform 180ms cubic-bezier(0.22, 1, 0.36, 1);
}

.banner-corner-tag {
  position: absolute;
  right: 0;
  bottom: 0;
  z-index: 3;
  padding: 4px 11px 4px 13px;
  border-top-left-radius: 4px;
  font-size: 11px;
  font-weight: 700;
  color: #ffffff;
  background: rgb(14 140 206 / 0.92);
  pointer-events: none;
  transition: opacity 200ms ease;

  &.kind-event { background: rgb(196 112 18 / 0.94); }
  &.kind-promotion { background: rgb(14 148 130 / 0.92); }
  &.kind-featured { background: rgb(95 92 214 / 0.92); }

  // 说明：左侧翼展位（pos-prev）右下角标被居中主图遮挡，通过独立左下角标对称展示分类并在切位时平滑淡入淡出。
  &.is-wing-left {
    left: 0;
    right: auto;
    padding: 4px 13px 4px 11px;
    border-top-left-radius: 0;
    border-top-right-radius: 4px;
    opacity: 0;
    transition: opacity 120ms ease;
  }
}

.banner-slide.pos-prev .banner-corner-tag:not(.is-wing-left) {
  opacity: 0;
}

.banner-slide.pos-prev .banner-corner-tag.is-wing-left {
  opacity: 1;
  transition: opacity 220ms ease 190ms;
}

// 全高两侧边缘切换控制区：无边框方块，默认完全隐藏，仅在光标浮至对应边缘或键盘聚焦时展现柔光幕与细线箭标。
.banner-nav-zone {
  --nav-accent: rgb(255 255 255 / 0.85);
  position: absolute;
  top: 0;
  bottom: 0;
  z-index: 6;
  width: clamp(64px, 15%, 144px);
  padding: 0;
  border: none;
  border-radius: 0;
  background: transparent;
  color: rgb(255 255 255 / 0.94);
  display: flex;
  align-items: center;
  cursor: pointer;
  opacity: 0;
  outline: none;
  transition: opacity 240ms cubic-bezier(0.22, 1, 0.36, 1);

  &::before {
    position: absolute;
    top: 14%;
    bottom: 14%;
    width: 1.5px;
    background: linear-gradient(180deg, transparent 0%, var(--nav-accent) 50%, transparent 100%);
    opacity: 0;
    transform: scaleY(0.55);
    transition:
      opacity 260ms cubic-bezier(0.22, 1, 0.36, 1),
      transform 320ms cubic-bezier(0.22, 1, 0.36, 1);
    pointer-events: none;
    content: '';
  }

  &.is-prev {
    left: 0;
    justify-content: flex-start;
    padding-left: clamp(14px, 2.2vw, 26px);
    background: linear-gradient(90deg, rgb(4 8 18 / 0.62) 0%, rgb(4 8 18 / 0.24) 56%, transparent 100%);

    &::before {
      left: 0;
    }
  }

  &.is-next {
    right: 0;
    justify-content: flex-end;
    padding-right: clamp(14px, 2.2vw, 26px);
    background: linear-gradient(270deg, rgb(4 8 18 / 0.62) 0%, rgb(4 8 18 / 0.24) 56%, transparent 100%);

    &::before {
      right: 0;
    }
  }

  &:hover,
  &:focus-visible {
    opacity: 1;

    &::before {
      opacity: 0.9;
      transform: scaleY(1);
    }
  }

  &.is-prev:hover .banner-nav-chevron,
  &.is-prev:focus-visible .banner-nav-chevron {
    transform: translateX(-3px);
  }

  &.is-next:hover .banner-nav-chevron,
  &.is-next:focus-visible .banner-nav-chevron {
    transform: translateX(3px);
  }
}

.banner-stage.is-pair .banner-nav-zone {
  width: clamp(56px, 10%, 96px);
}

:root[data-theme='dark'] .banner-nav-zone {
  --nav-accent: var(--ds-brand);
}

.banner-nav-chevron {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  filter: drop-shadow(0 2px 10px rgb(0 0 0 / 0.55));
  transition: transform 240ms cubic-bezier(0.22, 1, 0.36, 1);
}

.banner-controls {
  display: flex;
  align-items: center;
  justify-content: center;
}

.banner-dots {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
}

.banner-dot {
  position: relative;
  width: 16px;
  height: 4px;
  border: none;
  padding: 0;
  border-radius: 2px;
  overflow: hidden;
  background: var(--ds-border-default);
  cursor: pointer;
  transition: width 240ms cubic-bezier(0.22, 1, 0.36, 1), background-color 200ms ease;

  &:hover {
    background: var(--ds-text-muted);
  }

  &.is-active {
    width: 36px;
    background: var(--ds-border-default);
  }
}

.banner-dot-fill {
  position: absolute;
  inset: 0;
  border-radius: inherit;
  background: var(--ds-brand);
  transform-origin: left center;
  animation: banner-dot-progress var(--banner-duration, 6000ms) linear forwards;
}

.banner-carousel.is-paused .banner-dot-fill {
  animation-play-state: paused;
}

@keyframes banner-dot-progress {
  from { transform: scaleX(0); }
  to { transform: scaleX(1); }
}

.is-spin {
  animation: banner-spin 0.9s linear infinite;
}

@keyframes banner-spin {
  to { transform: rotate(360deg); }
}

@media (min-width: 1440px) {
  .banner-overlay {
    padding: 24px 32px;
  }

  .banner-copy {
    max-width: min(600px, 74%);
  }

  .banner-title {
    margin-bottom: 8px;
    font-size: 24px;
  }

  .banner-subtitle {
    font-size: 13.5px;
  }

  .banner-cta {
    padding: 6px 14px;
    font-size: 12.5px;
  }
}

@media (min-width: 1800px) {
  .banner-overlay {
    padding: 28px 38px;
  }

  .banner-copy {
    max-width: min(660px, 70%);
  }

  .banner-title {
    margin-bottom: 10px;
    font-size: 26px;
  }

  .banner-subtitle {
    font-size: 14px;
  }
}

@media (max-width: 820px) {
  .banner-stage,
  .banner-stage.is-single,
  .banner-stage.is-pair {
    height: 204px;
  }

  .banner-slide {
    width: 100%;
  }

  .banner-nav-zone {
    width: 52px;
  }

  .banner-slide.pos-prev,
  .banner-slide.pos-next {
    opacity: 0;
    pointer-events: none;
  }

  .banner-copy {
    max-width: 90%;
  }

  .banner-title {
    font-size: 16.5px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .banner-slide,
  .banner-fallback-art::before,
  .banner-scrim,
  .banner-overlay,
  .banner-corner-tag,
  .banner-slide.pos-prev .banner-corner-tag.is-wing-left,
  .banner-dot,
  .banner-nav-zone,
  .banner-nav-zone::before,
  .banner-nav-chevron,
  .banner-media img,
  .cta-arrow {
    transition: none;
  }

  .banner-dot-fill {
    animation: none;
    transform: scaleX(1);
  }

  .banner-fallback-art.is-image-loading::after {
    display: none;
    animation: none;
  }
}
</style>
