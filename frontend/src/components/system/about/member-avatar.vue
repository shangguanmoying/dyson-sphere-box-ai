<script setup lang="ts">
import {computed, ref, watch} from 'vue'
import type {AboutAvatarPreset} from '../../../types/about'

// =============== 成员头像渲染器 ===============
// 说明：优先渲染成员配置的真实图片头像；未配置图片或加载失败时平滑回退为内置主题矢量肖像。
// 使用：由乘员名册组件调用，后续替换为 assets/images/about/ 静态图片时无需改动布局代码。
// 边界：SVG 渐变 ID 按 preset + uniqueKey 隔离，避免同页多个头像共享重复渐变定义。
interface MemberAvatarProps {
  readonly preset: AboutAvatarPreset
  readonly name: string
  readonly src?: string
  readonly objectPosition?: string
  readonly uniqueKey: string
}

const props = withDefaults(defineProps<MemberAvatarProps>(), {
  src: '',
  objectPosition: 'center',
})
const imageFailed = ref(false)

watch(() => props.src, () => {
  imageFailed.value = false
})

const showImage = computed(() => Boolean(props.src && !imageFailed.value))
const gradientId = computed(() => `dsb-about-avatar-${props.uniqueKey}`)

interface AvatarPalette {
  readonly bgStart: string
  readonly bgEnd: string
  readonly headFill: string
  readonly bodyFill: string
  readonly accent: string
}

const paletteMap: Record<AboutAvatarPreset, AvatarPalette> = {
  lead: {
    bgStart: '#0b1e38',
    bgEnd: '#241c3a',
    headFill: '#dceeff',
    bodyFill: '#c5ddf8',
    accent: '#ffc464',
  },
  rain: {
    bgStart: '#172846',
    bgEnd: '#372c56',
    headFill: '#ebf2ff',
    bodyFill: '#d6e2ff',
    accent: '#9fd8ff',
  },
  prism: {
    bgStart: '#2b2113',
    bgEnd: '#18283c',
    headFill: '#ffe6b5',
    bodyFill: '#f2d296',
    accent: '#ffc464',
  },
  firefly: {
    bgStart: '#0d2b2b',
    bgEnd: '#15233a',
    headFill: '#dcfff4',
    bodyFill: '#baf2e3',
    accent: '#3ee0b0',
  },
}

const palette = computed(() => paletteMap[props.preset])
</script>

<template>
  <!-- ~ 成员头像画幅 -->
  <!-- * 说明：在圆形肖像容器内渲染真实头像或定制星际矢量肖像 -->
  <!-- * 交互：纯视觉呈现；外链或静态图出错时静默切回矢量兜底，不暴露破图 -->
  <!-- * 依赖：依赖 src、preset 与 uniqueKey 属性 -->
  <!-- * 边界：严格填充父容器宽高，不自行决定外圈瞄准环或边距 -->
  <img
    v-if="showImage"
    :src="src"
    :alt="`${name} 的头像`"
    class="about-avatar-media"
    :style="{ objectPosition }"
    referrerpolicy="no-referrer"
    @error="imageFailed = true"
  />
  <svg
    v-else
    class="about-avatar-media"
    viewBox="0 0 64 64"
    role="img"
    :aria-label="`${name} 的头像`"
  >
    <defs>
      <linearGradient :id="gradientId" x1="0" y1="0" x2="1" y2="1">
        <stop offset="0%" :stop-color="palette.bgStart" />
        <stop offset="100%" :stop-color="palette.bgEnd" />
      </linearGradient>
    </defs>
    <rect width="64" height="64" :fill="`url(#${gradientId})`" />
    <ellipse
      v-if="preset === 'lead'"
      cx="32"
      cy="34"
      rx="25"
      ry="8"
      transform="rotate(-22 32 34)"
      fill="none"
      :stroke="palette.accent"
      stroke-opacity="0.72"
      stroke-width="1.2"
    />
    <path
      v-else-if="preset === 'rain'"
      d="M12 12l6 9M46 9l5 8M44 28l5 7"
      :stroke="palette.accent"
      stroke-opacity="0.52"
      stroke-width="1.3"
      stroke-linecap="round"
    />
    <polygon
      v-else-if="preset === 'prism'"
      points="32,7 51,18 51,40 32,51 13,40 13,18"
      fill="none"
      :stroke="palette.accent"
      stroke-opacity="0.6"
      stroke-width="1.2"
    />
    <g v-else>
      <circle cx="15" cy="16" r="2.2" :fill="palette.accent" />
      <circle cx="49" cy="21" r="1.6" :fill="palette.accent" fill-opacity="0.72" />
    </g>
    <circle cx="32" cy="25" r="9.5" :fill="palette.headFill" />
    <path d="M14 64C16 44 48 44 50 64" :fill="palette.bodyFill" />
  </svg>
</template>

<style scoped lang="scss">
.about-avatar-media {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}
</style>
