<script setup lang="ts">
import {computed} from 'vue'

// =============== 论坛精华帖星环切角铭牌 ===============
// 说明：全站唯一精华帖标识组件，以戴森球「恒星与倾斜星环」几何徽标搭配对角切角金属铭牌呈现「精华」标记，
//       统一覆盖论坛广场列表、帖子详情、社区首页卡片、作者主页与本人创作管理列表。
// 交互：纯展示语义徽章，悬停通过原生 title 展示「官方精华推荐」及格式化设精时间。
// 边界：不持有外部请求或写状态；featuredAt 为空或非法时间时自动降级展示「官方精华推荐」，不显示无效时间串。

export type ForumFeaturedBadgeSize = 'xs' | 'sm' | 'md'

const props = withDefaults(defineProps<{
  readonly size?: ForumFeaturedBadgeSize
  readonly featuredAt?: string
}>(), {
  size: 'sm',
  featuredAt: '',
})

// =============== 设精时间与无障碍文案派生 ===============
// 说明：将服务端返回的 RFC3339 UTC 设精时间转为本地紧凑可读格式，供原生 title 悬停与无障碍朗读共用。
function formatFeaturedTime(raw?: string): string {
  const value = raw?.trim()
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime()) || date.getFullYear() <= 1) return ''
  const pad = (n: number): string => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

const formattedFeaturedAt = computed(() => formatFeaturedTime(props.featuredAt))

const badgeTitle = computed(() => (
  formattedFeaturedAt.value
    ? `官方精华推荐 · 设精于 ${formattedFeaturedAt.value}`
    : '官方精华推荐'
))

const badgeAriaLabel = computed(() => (
  formattedFeaturedAt.value
    ? `精华帖，官方精华推荐，设精于 ${formattedFeaturedAt.value}`
    : '精华帖，官方精华推荐'
))

const iconSize = computed(() => (props.size === 'xs' ? 11 : props.size === 'sm' ? 12 : 13.5))
</script>

<template>
  <!-- ~ 戴森星环切角精华铭牌 -->
  <!-- * 说明：采用对角 45° 精密切角金属外框 + 烟熏鎏金/古铜内芯，内嵌戴森球恒星轨道徽标与「精华」字样 -->
  <!-- * 交互：悬停展示官方精华推荐及设精时间，不拦截父级列表行与卡片的点击事件 -->
  <!-- * 依赖：size、featuredAt 与 style.scss 中定义的 --ds-featured-* 双主题变量 -->
  <!-- * 边界：保持 flex-shrink: 0 与单行不换行，确保在紧凑列表、卡片和吸顶阅读栏中形态锐利不变形 -->
  <span
    class="ds-featured-badge"
    :class="`is-${size}`"
    :title="badgeTitle"
    :aria-label="badgeAriaLabel"
  >
    <span class="badge-core">
      <svg
        class="featured-emblem"
        :width="iconSize"
        :height="iconSize"
        viewBox="0 0 14 14"
        fill="none"
        aria-hidden="true"
      >
        <ellipse
          cx="7"
          cy="7"
          rx="5.6"
          ry="2.35"
          transform="rotate(-28 7 7)"
          stroke="currentColor"
          stroke-width="1.15"
        />
        <circle cx="7" cy="7" r="2.15" fill="currentColor" />
        <circle cx="11.2" cy="4.7" r="0.9" fill="currentColor" />
      </svg>
      <span class="featured-label">精华</span>
    </span>
  </span>
</template>

<style scoped lang="scss">
// =============== 对角切角金属铭牌 ===============
// 说明：外层以 1px padding 承接定向金属光泽切边，内层 .badge-core 复刻同心切角作为深空烟熏/古铜拉丝底面，
//       彻底区别于常规圆角矩形标签，并在暗底、浅底和卡片表面均保持稳定对比度。
.ds-featured-badge {
  --badge-bevel: 4px;
  --badge-inner-bevel: 3.2px;

  position: relative;
  display: inline-flex;
  align-items: stretch;
  flex-shrink: 0;
  padding: 1px;
  background: var(--ds-featured-plaque-rim);
  clip-path: polygon(
    var(--badge-bevel) 0,
    100% 0,
    100% calc(100% - var(--badge-bevel)),
    calc(100% - var(--badge-bevel)) 100%,
    0 100%,
    0 var(--badge-bevel)
  );
  filter: drop-shadow(0 1px 2px rgb(0 0 0 / 0.14));
  vertical-align: middle;
  user-select: none;
  transition: filter 150ms ease, transform 150ms ease;

  &.is-xs {
    --badge-bevel: 3.5px;
    --badge-inner-bevel: 2.8px;
    height: 18px;

    .badge-core {
      padding: 0 5.5px 0 4.5px;
      gap: 3px;
      font-size: 10.5px;
    }
  }

  &.is-sm {
    --badge-bevel: 4.5px;
    --badge-inner-bevel: 3.6px;
    height: 20px;

    .badge-core {
      padding: 0 7px 0 5.5px;
      gap: 3.5px;
      font-size: 11px;
    }
  }

  &.is-md {
    --badge-bevel: 5.5px;
    --badge-inner-bevel: 4.6px;
    height: 24px;

    .badge-core {
      padding: 0 9px 0 7.5px;
      gap: 4.5px;
      font-size: 12px;
    }
  }
}

.badge-core {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  background: var(--ds-featured-plaque-core);
  color: var(--ds-featured-text);
  font-family: var(--ds-font-ui);
  font-weight: 600;
  letter-spacing: 0;
  line-height: 1;
  white-space: nowrap;
  clip-path: polygon(
    var(--badge-inner-bevel) 0,
    100% 0,
    100% calc(100% - var(--badge-inner-bevel)),
    calc(100% - var(--badge-inner-bevel)) 100%,
    0 100%,
    0 var(--badge-inner-bevel)
  );

  // 斜向极微金属拉丝高光，增强精密铭牌质感而不抢阅读焦点。
  &::before {
    content: '';
    position: absolute;
    inset: 0;
    background: var(--ds-featured-plaque-sheen);
    pointer-events: none;
  }
}

.featured-emblem {
  position: relative;
  z-index: 1;
  display: block;
  flex-shrink: 0;
  color: var(--ds-featured-accent);
}

.featured-label {
  position: relative;
  z-index: 1;
  display: inline-block;
  line-height: 1;
}

@media (prefers-reduced-motion: reduce) {
  .ds-featured-badge {
    transition: none;
  }
}
</style>
