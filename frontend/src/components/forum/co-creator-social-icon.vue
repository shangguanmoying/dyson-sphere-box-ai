<script setup lang="ts">
import type {CoCreatorSocialPlatform} from '../../types/cocreator'

// =============== 共创者视频与社交平台品牌图标 ===============
// 说明：为 8 类协议支持的视频与社交平台提供轻量、清晰辨识的单色矢量标志，避免引入额外第三方图标包。
// 边界：未知平台统一回退为地球站点图标；颜色继承父级 currentColor，自动适配日夜双主题。

withDefaults(defineProps<{
  readonly platform: CoCreatorSocialPlatform | string
  readonly size?: number
}>(), {
  size: 14,
})
</script>

<template>
  <!-- ~ 平台矢量图标分发 -->
  <!-- * 说明：按 platform 枚举渲染对应平台辨识符号（B站/YouTube/抖音/GitHub/Gitee/Thunderstore/网站/社区） -->
  <!-- * 边界：仅用于装饰与平台辨识，需由外层链接按钮提供 aria-label 与悬停域名提示 -->
  <svg
    v-if="platform === 'bilibili'"
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.85"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path d="M7.5 4.2 10 6.8" />
    <path d="M16.5 4.2 14 6.8" />
    <rect x="3.5" y="7" width="17" height="12.5" rx="3" />
    <path d="M9 11.8v2.4" />
    <path d="M15 11.8v2.4" />
  </svg>

  <svg
    v-else-if="platform === 'youtube'"
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.85"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <rect x="2.8" y="5.5" width="18.4" height="13" rx="3.4" />
    <path d="M10.2 9.4 15.4 12l-5.2 2.6V9.4Z" fill="currentColor" stroke="none" />
  </svg>

  <svg
    v-else-if="platform === 'douyin'"
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.95"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path d="M14.2 4v10.2a3.8 3.8 0 1 1-3-3.7" />
    <path d="M14.2 4c.8 2.4 2.7 4 5.2 4.3" />
  </svg>

  <svg
    v-else-if="platform === 'github'"
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.8"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path d="M9 19c-4.5 1.4-4.5-2.3-6.3-2.8" />
    <path d="M15.2 21v-3.5c0-1 .1-1.4-.5-2 2.7-.3 5.5-1.3 5.5-6a4.7 4.7 0 0 0-1.3-3.2 4.3 4.3 0 0 0-.1-3.2s-1-.3-3.3 1.2a11.3 11.3 0 0 0-6 0C7.2 2.8 6.2 3.1 6.2 3.1a4.3 4.3 0 0 0-.1 3.2A4.7 4.7 0 0 0 4.8 9.5c0 4.7 2.8 5.7 5.5 6-.6.6-.6 1.2-.5 2V21" />
  </svg>

  <svg
    v-else-if="platform === 'gitee'"
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.9"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <circle cx="12" cy="12" r="9" />
    <path d="M15.8 9.2h-4.6a2.8 2.8 0 0 0-2.8 2.8v1.2a2.6 2.6 0 0 0 2.6 2.6h2.8a2 2 0 0 0 2-2V12h-3.6" />
  </svg>

  <svg
    v-else-if="platform === 'thunderstore'"
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.85"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path d="M13.2 2.8 5.4 13h5.5l-1 8.2L18.6 11h-5.6l.2-8.2Z" />
  </svg>

  <svg
    v-else-if="platform === 'community'"
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.85"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <circle cx="12" cy="12" r="4.2" />
    <ellipse cx="12" cy="12" rx="9.5" ry="3.8" transform="rotate(-24 12 12)" />
  </svg>

  <svg
    v-else
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.8"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <circle cx="12" cy="12" r="9" />
    <path d="M3.4 9.2h17.2" />
    <path d="M3.4 14.8h17.2" />
    <path d="M12 3a13.5 13.5 0 0 0 0 18" />
    <path d="M12 3a13.5 13.5 0 0 1 0 18" />
  </svg>
</template>
