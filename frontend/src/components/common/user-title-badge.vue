<script setup lang="ts">
import {computed, ref, watch} from 'vue'
import {serverAddressReady, serverEffectiveAddress} from '../../pages/services/server'
import type {
  ForumTitleBadge,
  ForumTitleIcon,
  ForumTitleOrnamentPosition,
  ForumTitleStyle,
} from '../../types/forum'
import {resolveBannerImageUrl} from '../../utils/community'

// =============== 专属用户头衔展示组件（全站统一外观与精密挂件排布） ===============
// 说明：全站唯一的用户头衔渲染入口，统一处理档位皮肤、内置徽标、精密镶嵌挂件（ornamentImage）、
// 服务端受控自定义样式钩子（.ds-title-badge[data-title-code]）以及悬停藏品浮卡。
// 使用：论坛列表、帖子详情署名条、回复列表、博主资料卡、作者主页、头衔陈列室及社区首页卡片均复用本组件；
// 所有尺寸（xs / sm / md）严格沿用一致的挂件方位与比例，常态沉稳静止，悬停时呈现克制的微机械响应。
// 边界：头衔为空或名称为空时不渲染；挂件或封面加载失败静默降级不破图；保持零特异性默认样式以便服务端自定义 CSS 覆盖。

export type UserTitleBadgeSize = 'xs' | 'sm' | 'md'

const props = withDefaults(defineProps<{
  readonly title?: ForumTitleBadge | null
  readonly size?: UserTitleBadgeSize
  readonly clickable?: boolean
  readonly tooltip?: string
  readonly richTooltip?: boolean
}>(), {
  title: null,
  size: 'sm',
  clickable: false,
  tooltip: '',
  richTooltip: true,
})

const emit = defineEmits<{
  (event: 'click', e: MouseEvent): void
}>()

// =============== 枚举校验与媒体回退状态 ===============
const allowedStyles = new Set<ForumTitleStyle>(['basic', 'advanced', 'rare', 'sponsor', 'official'])
const allowedIcons = new Set<ForumTitleIcon>(['none', 'star', 'shield', 'crown', 'spark', 'orbit'])
const allowedPositions = new Set<Exclude<ForumTitleOrnamentPosition, ''>>(['top-left', 'top-right', 'left', 'right'])

const ornamentFailed = ref(false)
const coverFailed = ref(false)

watch(() => props.title?.ornamentImage, () => {
  ornamentFailed.value = false
})

watch(() => props.title?.coverImage, () => {
  coverFailed.value = false
})

// =============== 头衔展示派生信息 ===============
const resolvedName = computed(() => props.title?.name?.trim() ?? '')
const resolvedCode = computed(() => props.title?.code?.trim() ?? '')
const resolvedCategory = computed(() => props.title?.category?.trim() ?? '')
const resolvedDescription = computed(() => props.title?.description?.trim() ?? '')

const resolvedStyle = computed<ForumTitleStyle>(() => {
  const raw = props.title?.style
  if (raw && allowedStyles.has(raw as ForumTitleStyle)) {
    return raw as ForumTitleStyle
  }
  return 'basic'
})

const resolvedOrnamentUrl = computed(() => {
  if (ornamentFailed.value) return ''
  return resolveBannerImageUrl(props.title?.ornamentImage, serverEffectiveAddress.value, serverAddressReady.value)
})

const resolvedCoverUrl = computed(() => {
  if (coverFailed.value) return ''
  return resolveBannerImageUrl(props.title?.coverImage, serverEffectiveAddress.value, serverAddressReady.value)
})

const resolvedOrnamentPosition = computed<Exclude<ForumTitleOrnamentPosition, ''>>(() => {
  const raw = props.title?.ornamentPosition?.trim() as Exclude<ForumTitleOrnamentPosition, ''> | undefined
  if (raw && allowedPositions.has(raw)) {
    return raw
  }
  return 'top-right'
})

// 仅当存在左侧/左上挂件时隐藏内置左侧图标，避免同侧叠加拥挤；右侧/右上挂件保留左侧图标，且所有尺寸保持一致。
const hasOrnament = computed(() => Boolean(resolvedOrnamentUrl.value))

const resolvedIcon = computed<Exclude<ForumTitleIcon, ''>>(() => {
  if (hasOrnament.value && (resolvedOrnamentPosition.value === 'left' || resolvedOrnamentPosition.value === 'top-left')) {
    return 'none'
  }
  const raw = props.title?.icon?.trim() as ForumTitleIcon | undefined
  if (raw && allowedIcons.has(raw)) {
    return raw
  }
  if (resolvedStyle.value === 'sponsor') return 'star'
  if (resolvedStyle.value === 'official') return 'shield'
  return 'none'
})

const formattedGrantDate = computed(() => {
  const raw = props.title?.grantedAt?.trim()
  if (!raw) return ''
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}.${pad(date.getMonth() + 1)}.${pad(date.getDate())}`
})

const categoryLabel = computed(() => {
  switch (resolvedCategory.value) {
    case 'level':
      return '等级头衔'
    case 'achievement':
      return '成就头衔'
    case 'sponsor':
      return '永久赞助'
    case 'official':
      return '官方身份'
    case 'custom':
      return '限定头衔'
    default:
      return '社区头衔'
  }
})

const showRichPopover = computed(() => (
  props.richTooltip
  && Boolean(resolvedDescription.value || formattedGrantDate.value || resolvedCoverUrl.value)
))

const resolvedTooltip = computed(() => {
  if (showRichPopover.value) return undefined
  return props.tooltip.trim() || resolvedDescription.value || resolvedName.value
})

const iconSize = computed(() => (props.size === 'xs' ? 9.5 : props.size === 'sm' ? 10.5 : 11.5))

const badgeClasses = computed(() => [
  `is-${props.size}`,
  `style-${resolvedStyle.value}`,
  {'is-clickable': props.clickable, 'has-ornament': hasOrnament.value},
  hasOrnament.value ? `ornament-${resolvedOrnamentPosition.value}` : '',
])

function handleClick(event: MouseEvent): void {
  if (!props.clickable) return
  emit('click', event)
}
</script>

<template>
  <!-- ~ 专属用户头衔胶囊与可选悬停藏品浮卡 -->
  <!-- * 说明：全站统一渲染用户头衔胶囊、按方位等比缩放的悬浮挂件贴纸及服务端自定义 CSS 钩子 -->
  <!-- * 交互：clickable 为 true 时呈现按钮语义；开启 richTooltip 时悬停 220ms 展示含封面、描述与铭刻时间的藏品浮卡 -->
  <!-- * 依赖：ForumTitleBadge 数据契约、resolveBannerImageUrl 与全局 --ds-title-* Token -->
  <!-- * 边界：图片失效自动隐藏对应图层，不破坏头衔文本可读性；外层容器避免 overflow:hidden 裁切悬出挂件 -->
  <n-popover
    v-if="resolvedName && showRichPopover"
    trigger="hover"
    placement="top"
    :delay="220"
    :duration="120"
    :show-arrow="false"
    raw
  >
    <template #trigger>
      <component
        :is="clickable ? 'button' : 'span'"
        :type="clickable ? 'button' : undefined"
        class="ds-title-badge"
        :class="badgeClasses"
        :data-title-code="resolvedCode || undefined"
        :data-title-style="resolvedStyle"
        :data-title-category="resolvedCategory || undefined"
        :aria-label="clickable ? `${resolvedName}，点击管理头衔` : `头衔：${resolvedName}`"
        @click="handleClick"
      >
        <img
          v-if="hasOrnament"
          class="title-ornament"
          :class="`pos-${resolvedOrnamentPosition}`"
          :src="resolvedOrnamentUrl"
          alt=""
          loading="lazy"
          @error="ornamentFailed = true"
        />

        <svg v-if="resolvedIcon === 'star'" class="title-emblem" :width="iconSize" :height="iconSize" viewBox="0 0 12 12" fill="none" aria-hidden="true">
          <path d="M6 0.8L7.35 4.65L11.2 6L7.35 7.35L6 11.2L4.65 7.35L0.8 6L4.65 4.65L6 0.8Z" fill="currentColor" />
        </svg>
        <svg v-else-if="resolvedIcon === 'shield'" class="title-emblem" :width="iconSize" :height="iconSize" viewBox="0 0 12 12" fill="none" aria-hidden="true">
          <path d="M6 1L10.2 2.6V5.8C10.2 8.35 8.45 10.25 6 11C3.55 10.25 1.8 8.35 1.8 5.8V2.6L6 1Z" stroke="currentColor" stroke-width="1.25" stroke-linejoin="round" />
          <path d="M4.2 6.05L5.45 7.25L7.95 4.75" stroke="currentColor" stroke-width="1.25" stroke-linecap="round" stroke-linejoin="round" />
        </svg>
        <svg v-else-if="resolvedIcon === 'crown'" class="title-emblem" :width="iconSize" :height="iconSize" viewBox="0 0 12 12" fill="none" aria-hidden="true">
          <path d="M1.4 9.2L2.2 3.8L4.7 6L6 2.6L7.3 6L9.8 3.8L10.6 9.2H1.4Z" stroke="currentColor" stroke-width="1.15" stroke-linejoin="round" />
        </svg>
        <svg v-else-if="resolvedIcon === 'spark'" class="title-emblem" :width="iconSize" :height="iconSize" viewBox="0 0 12 12" fill="none" aria-hidden="true">
          <path d="M6.8 1L2.2 6.7H5.7L5.2 11L9.8 5.3H6.3L6.8 1Z" fill="currentColor" />
        </svg>
        <svg v-else-if="resolvedIcon === 'orbit'" class="title-emblem" :width="iconSize" :height="iconSize" viewBox="0 0 12 12" fill="none" aria-hidden="true">
          <circle cx="6" cy="6" r="1.9" fill="currentColor" />
          <ellipse cx="6" cy="6" rx="5" ry="2.2" transform="rotate(-24 6 6)" stroke="currentColor" stroke-width="1.15" />
        </svg>

        <span class="title-label">{{ resolvedName }}</span>
      </component>
    </template>

    <div class="title-hover-card">
      <div v-if="resolvedCoverUrl" class="hover-cover-wrap">
        <img
          class="hover-cover-img"
          :src="resolvedCoverUrl"
          alt=""
          loading="lazy"
          @error="coverFailed = true"
        />
        <div class="hover-cover-scrim" aria-hidden="true" />
      </div>
      <div class="hover-card-body">
        <div class="hover-card-head">
          <span class="hover-card-name">{{ resolvedName }}</span>
          <span class="hover-card-cat">{{ categoryLabel }}</span>
        </div>
        <p v-if="resolvedDescription" class="hover-card-desc">{{ resolvedDescription }}</p>
        <div v-if="formattedGrantDate" class="hover-card-date type-mono">铭刻于 {{ formattedGrantDate }}</div>
      </div>
    </div>
  </n-popover>

  <!-- 无浮卡直出模式（头衔陈列室已展开完整详情舞台，或无附加元数据） -->
  <component
    :is="clickable ? 'button' : 'span'"
    v-else-if="resolvedName"
    :type="clickable ? 'button' : undefined"
    class="ds-title-badge"
    :class="badgeClasses"
    :data-title-code="resolvedCode || undefined"
    :data-title-style="resolvedStyle"
    :data-title-category="resolvedCategory || undefined"
    :title="resolvedTooltip"
    :aria-label="clickable ? `${resolvedName}，点击管理头衔` : `头衔：${resolvedName}`"
    @click="handleClick"
  >
    <img
      v-if="hasOrnament"
      class="title-ornament"
      :class="`pos-${resolvedOrnamentPosition}`"
      :src="resolvedOrnamentUrl"
      alt=""
      loading="lazy"
      @error="ornamentFailed = true"
    />

    <svg v-if="resolvedIcon === 'star'" class="title-emblem" :width="iconSize" :height="iconSize" viewBox="0 0 12 12" fill="none" aria-hidden="true">
      <path d="M6 0.8L7.35 4.65L11.2 6L7.35 7.35L6 11.2L4.65 7.35L0.8 6L4.65 4.65L6 0.8Z" fill="currentColor" />
    </svg>
    <svg v-else-if="resolvedIcon === 'shield'" class="title-emblem" :width="iconSize" :height="iconSize" viewBox="0 0 12 12" fill="none" aria-hidden="true">
      <path d="M6 1L10.2 2.6V5.8C10.2 8.35 8.45 10.25 6 11C3.55 10.25 1.8 8.35 1.8 5.8V2.6L6 1Z" stroke="currentColor" stroke-width="1.25" stroke-linejoin="round" />
      <path d="M4.2 6.05L5.45 7.25L7.95 4.75" stroke="currentColor" stroke-width="1.25" stroke-linecap="round" stroke-linejoin="round" />
    </svg>
    <svg v-else-if="resolvedIcon === 'crown'" class="title-emblem" :width="iconSize" :height="iconSize" viewBox="0 0 12 12" fill="none" aria-hidden="true">
      <path d="M1.4 9.2L2.2 3.8L4.7 6L6 2.6L7.3 6L9.8 3.8L10.6 9.2H1.4Z" stroke="currentColor" stroke-width="1.15" stroke-linejoin="round" />
    </svg>
    <svg v-else-if="resolvedIcon === 'spark'" class="title-emblem" :width="iconSize" :height="iconSize" viewBox="0 0 12 12" fill="none" aria-hidden="true">
      <path d="M6.8 1L2.2 6.7H5.7L5.2 11L9.8 5.3H6.3L6.8 1Z" fill="currentColor" />
    </svg>
    <svg v-else-if="resolvedIcon === 'orbit'" class="title-emblem" :width="iconSize" :height="iconSize" viewBox="0 0 12 12" fill="none" aria-hidden="true">
      <circle cx="6" cy="6" r="1.9" fill="currentColor" />
      <ellipse cx="6" cy="6" rx="5" ry="2.2" transform="rotate(-24 6 6)" stroke="currentColor" stroke-width="1.15" />
    </svg>

    <span class="title-label">{{ resolvedName }}</span>
  </component>
</template>

<style lang="scss">
// =============== 头衔默认皮肤（零权重基线） ===============
// 说明：使用 :where() 保持 (0,0,0) 特异性，确保服务端受控编译的
// .ds-title-badge[data-title-code="..."]（0,2,0）及夜间规则在日夜双主题下均无条件覆盖默认档位外观。
:where(.ds-title-badge) {
  border-radius: 4px;
  border: 1px solid var(--ds-title-basic-border);
  background: var(--ds-title-basic-bg);
  color: var(--ds-title-basic-text);
  font-weight: 500;
  letter-spacing: 0;
}

:where(.ds-title-badge.style-basic) {
  background: var(--ds-title-basic-bg);
  border-color: var(--ds-title-basic-border);
  color: var(--ds-title-basic-text);
}

:where(.ds-title-badge.style-advanced) {
  background: var(--ds-title-advanced-bg);
  border-color: var(--ds-title-advanced-border);
  color: var(--ds-title-advanced-text);
}

:where(.ds-title-badge.style-rare) {
  background: var(--ds-title-rare-bg);
  border-color: var(--ds-title-rare-border);
  color: var(--ds-title-rare-text);
}

:where(.ds-title-badge.style-sponsor) {
  background: var(--ds-title-sponsor-bg);
  border-color: var(--ds-title-sponsor-border);
  color: var(--ds-title-sponsor-text);
  box-shadow: var(--ds-title-sponsor-glow);
  font-weight: 600;
}

:where(.ds-title-badge.style-official) {
  background: var(--ds-title-official-bg);
  border-color: var(--ds-title-official-border);
  color: var(--ds-title-official-text);
  font-weight: 600;
}
</style>

<style scoped lang="scss">
.ds-title-badge {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 3px;
  max-width: 100%;
  font-family: var(--ds-font-ui);
  line-height: 1;
  white-space: nowrap;
  vertical-align: middle;
  flex-shrink: 0;
  user-select: none;
  isolation: isolate;
  transition:
    border-color 180ms cubic-bezier(0.23, 1, 0.32, 1),
    box-shadow 200ms cubic-bezier(0.23, 1, 0.32, 1),
    filter 180ms ease,
    transform 140ms cubic-bezier(0.23, 1, 0.32, 1);

  // xs / sm / md 统一按等比缩放，同时在镶嵌挂件一侧预留安全间距，避免贴撞相邻标签或时间戳。
  &.is-xs {
    height: 19px;
    padding: 0 6px;
    font-size: 10.5px;
    gap: 3px;

    &.has-ornament.ornament-left,
    &.has-ornament.ornament-top-left {
      padding-left: 18px;
      margin-left: 4px;
    }

    &.has-ornament.ornament-right,
    &.has-ornament.ornament-top-right {
      padding-right: 18px;
      margin-right: 4px;
    }
  }

  &.is-sm {
    height: 21px;
    padding: 0 7px;
    font-size: 11px;
    gap: 3px;

    &.has-ornament.ornament-left,
    &.has-ornament.ornament-top-left {
      padding-left: 21px;
      margin-left: 4px;
    }

    &.has-ornament.ornament-right,
    &.has-ornament.ornament-top-right {
      padding-right: 21px;
      margin-right: 5px;
    }
  }

  &.is-md {
    height: 25px;
    padding: 0 9px;
    font-size: 11.5px;
    gap: 4px;

    &.has-ornament.ornament-left,
    &.has-ornament.ornament-top-left {
      padding-left: 26px;
      margin-left: 5px;
    }

    &.has-ornament.ornament-right,
    &.has-ornament.ornament-top-right {
      padding-right: 26px;
      margin-right: 6px;
    }
  }

  &.is-clickable {
    cursor: pointer;

    &:active {
      transform: scale(0.97);
    }

    &:focus-visible {
      outline: 2px solid var(--ds-focus-ring);
      outline-offset: 1px;
    }
  }
}

.title-emblem {
  position: relative;
  z-index: 1;
  flex-shrink: 0;
  display: block;
  transition: transform 200ms cubic-bezier(0.23, 1, 0.32, 1), opacity 180ms ease;
}

.title-label {
  position: relative;
  z-index: 1;
  overflow: hidden;
  text-overflow: ellipsis;
}

// =============== 精密镶嵌挂件（常态静谧，悬停呈现克制的微机械响应） ===============
// 说明：取消高频列表中的常驻上下弹跳，改为精密锚定；挂件以贴近铭牌的支点作 transform-origin，
// 仅在精准指针悬停或键盘聚焦时触发可中断的微抬升与金属光泽提亮，兼顾阅读静谧感与精致触感。
.title-ornament {
  position: absolute;
  pointer-events: none;
  object-fit: contain;
  display: block;
  flex-shrink: 0;
  z-index: 3;
  will-change: transform, filter;
  filter:
    drop-shadow(0 1px 1.5px rgb(0 0 0 / 0.24))
    drop-shadow(0 3px 6px rgb(0 0 0 / 0.14));
  transition:
    transform 220ms cubic-bezier(0.23, 1, 0.32, 1),
    filter 200ms ease;

  &.pos-top-left {
    transform-origin: 78% 82%;
    transform: translate3d(0, 0, 0) scale(1) rotate(0deg);
  }

  &.pos-top-right {
    transform-origin: 22% 82%;
    transform: translate3d(0, 0, 0) scale(1) rotate(0deg);
  }

  &.pos-left {
    transform-origin: 85% 50%;
    transform: translate3d(0, -50%, 0) scale(1);
  }

  &.pos-right {
    transform-origin: 15% 50%;
    transform: translate3d(0, -50%, 0) scale(1);
  }
}

:root[data-theme='dark'] .title-ornament {
  filter:
    drop-shadow(0 1px 2px rgb(0 0 0 / 0.64))
    drop-shadow(0 3px 7px rgb(0 0 0 / 0.34));
}

.ds-title-badge.is-xs .title-ornament {
  width: 19px;
  height: 19px;

  &.pos-top-left {
    left: -4px;
    top: -5px;
  }

  &.pos-top-right {
    right: -5px;
    top: -5px;
  }

  &.pos-left {
    left: -5px;
    top: 50%;
  }

  &.pos-right {
    right: -5px;
    top: 50%;
  }
}

.ds-title-badge.is-sm .title-ornament {
  width: 23px;
  height: 23px;

  &.pos-top-left {
    left: -5px;
    top: -7px;
  }

  &.pos-top-right {
    right: -6px;
    top: -7px;
  }

  &.pos-left {
    left: -6px;
    top: 50%;
  }

  &.pos-right {
    right: -6px;
    top: 50%;
  }
}

.ds-title-badge.is-md .title-ornament {
  width: 29px;
  height: 29px;

  &.pos-top-left {
    left: -7px;
    top: -10px;
  }

  &.pos-top-right {
    right: -8px;
    top: -10px;
  }

  &.pos-left {
    left: -7px;
    top: 50%;
  }

  &.pos-right {
    right: -8px;
    top: 50%;
  }
}

@media (hover: hover) and (pointer: fine) {
  .ds-title-badge:hover,
  .ds-title-badge:focus-visible {
    .title-emblem {
      transform: scale(1.07);
    }

    .title-ornament {
      filter:
        drop-shadow(0 2px 3px rgb(0 0 0 / 0.28))
        drop-shadow(0 5px 10px rgb(0 0 0 / 0.16))
        brightness(1.06)
        contrast(1.03);
    }

    .title-ornament.pos-top-left {
      transform: translate3d(-0.5px, -1.5px, 0) scale(1.08) rotate(3deg);
    }

    .title-ornament.pos-top-right {
      transform: translate3d(0.5px, -1.5px, 0) scale(1.08) rotate(-3deg);
    }

    .title-ornament.pos-left {
      transform: translate3d(-1px, -50%, 0) scale(1.08);
    }

    .title-ornament.pos-right {
      transform: translate3d(1px, -50%, 0) scale(1.08);
    }
  }

  :root[data-theme='dark'] .ds-title-badge:hover .title-ornament,
  :root[data-theme='dark'] .ds-title-badge:focus-visible .title-ornament {
    filter:
      drop-shadow(0 2px 4px rgb(0 0 0 / 0.72))
      drop-shadow(0 5px 12px rgb(0 0 0 / 0.42))
      brightness(1.08)
      contrast(1.04);
  }

  .ds-title-badge.is-clickable:hover {
    filter: brightness(1.05);
  }

  .ds-title-badge.is-clickable:active {
    .title-ornament.pos-top-left,
    .title-ornament.pos-top-right {
      transform: translate3d(0, 0, 0) scale(1.02) rotate(0deg);
    }

    .title-ornament.pos-left,
    .title-ornament.pos-right {
      transform: translate3d(0, -50%, 0) scale(1.02);
    }
  }
}

// =============== 悬停头衔藏品浮卡 ===============
.title-hover-card {
  width: 256px;
  border-radius: 6px;
  overflow: hidden;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-primary);
  box-shadow: 0 12px 32px rgb(0 0 0 / 0.26);
}

:root[data-theme='dark'] .title-hover-card {
  box-shadow:
    inset 0 1px 0 rgb(255 255 255 / 0.08),
    0 16px 40px rgb(0 0 0 / 0.56);
}

.hover-cover-wrap {
  position: relative;
  height: 82px;
  overflow: hidden;
  background: var(--ds-bg-panel);
}

.hover-cover-img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: center;
  display: block;
}

.hover-cover-scrim {
  position: absolute;
  inset: 0;
  background: linear-gradient(
    180deg,
    transparent 34%,
    color-mix(in srgb, var(--ds-bg-panel-elevated) 72%, transparent) 80%,
    var(--ds-bg-panel-elevated) 100%
  );
}

.hover-card-body {
  padding: 10px 12px 11px;
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.hover-card-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}

.hover-card-name {
  font-size: 13px;
  font-weight: 700;
  color: var(--ds-text-primary);
}

.hover-card-cat {
  font-size: 10.5px;
  color: var(--ds-text-muted);
  white-space: nowrap;
}

.hover-card-desc {
  margin: 0;
  font-size: 11.5px;
  line-height: 1.5;
  color: var(--ds-text-secondary);
}

.hover-card-date {
  font-size: 10.5px;
  color: var(--ds-text-muted);
  padding-top: 2px;
}

.ds-page-animations-off .ds-title-badge,
.ds-page-animations-off .title-emblem,
.ds-page-animations-off .title-ornament {
  transition: none !important;
  animation: none !important;
}

@media (prefers-reduced-motion: reduce) {
  .ds-title-badge,
  .title-emblem,
  .title-ornament {
    transition: opacity 150ms ease, filter 150ms ease !important;
    animation: none !important;
  }

  .ds-title-badge:hover .title-ornament.pos-top-left,
  .ds-title-badge:hover .title-ornament.pos-top-right,
  .ds-title-badge:focus-visible .title-ornament.pos-top-left,
  .ds-title-badge:focus-visible .title-ornament.pos-top-right {
    transform: translate3d(0, 0, 0) scale(1) rotate(0deg);
  }

  .ds-title-badge:hover .title-ornament.pos-left,
  .ds-title-badge:hover .title-ornament.pos-right,
  .ds-title-badge:focus-visible .title-ornament.pos-left,
  .ds-title-badge:focus-visible .title-ornament.pos-right {
    transform: translate3d(0, -50%, 0) scale(1);
  }
}
</style>
