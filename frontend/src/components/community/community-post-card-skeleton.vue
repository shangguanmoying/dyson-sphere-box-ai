<script setup lang="ts">
import {computed} from 'vue'

// =============== 社区首页通透帖子卡片骨架 ===============
// 说明：保持与 CommunityPostCard 一致的 16:9 封面画幅与底部元信息高度，避免数据返回时卡片网格跳动；
//       封面改用昼夜配对的哑光压印占位底图与错峰柔光扫掠，彻底去除网格底纹与多余角标线框。
// 使用：由社区首页首屏加载与横滑追加分页共用，通过 variantIndex 控制标题/作者长度与扫光波次。
// 边界：纯展示占位，不响应点击与键盘聚焦；遵循日夜主题、页面动画开关与 prefers-reduced-motion 降级。

const props = withDefaults(defineProps<{
  readonly variantIndex?: number
  readonly ariaLabel?: string
}>(), {
  variantIndex: 0,
  ariaLabel: '',
})

const titleWidths = ['84%', '70%', '90%', '66%', '80%', '74%', '86%', '72%']
const authorWidths = ['64px', '82px', '56px', '74px', '70px', '86px', '60px', '76px']

const slot = computed(() => Math.abs(props.variantIndex))
const titleWidth = computed(() => titleWidths[slot.value % titleWidths.length])
const authorWidth = computed(() => authorWidths[slot.value % authorWidths.length])
const waveDelay = computed(() => `${(slot.value % 6) * 90}ms`)
</script>

<template>
  <!-- ~ 社区帖子通透卡骨架 -->
  <!-- * 说明：16:9 哑光压印封面占位图配合下方简洁的单行标题与作者时间骨架条 -->
  <!-- * 依赖：日/夜卡片占位底图（card-loading-*.webp）与全局 .ds-skel 原语 -->
  <!-- * 边界：仅在首屏或追加分页加载态渲染，不参与交互 -->
  <article
    class="post-card-skeleton"
    :style="{'--skel-wave-delay': waveDelay}"
    :role="ariaLabel ? 'status' : undefined"
    :aria-label="ariaLabel || undefined"
    :aria-hidden="!ariaLabel || undefined"
  >
    <div class="post-cover-skel">
      <div class="cover-sheen" aria-hidden="true" />
    </div>

    <div class="post-meta">
      <div class="post-title-row">
        <span class="post-title-skel ds-skel ds-skel-strong" :style="{width: titleWidth}" />
      </div>
      <div class="post-foot">
        <span class="post-author">
          <span class="author-avatar-skel ds-skel ds-skel-circle" />
          <span class="author-name-skel ds-skel" :style="{width: authorWidth}" />
        </span>
        <span class="post-time-skel ds-skel ds-skel-soft" />
      </div>
    </div>
  </article>
</template>

<style scoped lang="scss">
.post-card-skeleton {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
}

// 16:9 哑光压印封面占位：日间为纯无彩色浅银浮雕，夜间为深空哑光压印；仅叠加一道柔和错峰扫光。
.post-cover-skel {
  position: relative;
  aspect-ratio: 16 / 9;
  border-radius: 4px;
  overflow: hidden;
  border: 1px solid var(--ds-border-subtle);
  background-color: var(--ds-bg-panel);
  background-image: url('../../assets/images/community/card-loading-light.webp');
  background-size: cover;
  background-position: center;
  background-repeat: no-repeat;

  // 内层细微上沿高光，增强哑光画幅层次感而不引入重阴影。
  &::after {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: inherit;
    box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.42);
    pointer-events: none;
  }
}

:root[data-theme='dark'] .post-cover-skel {
  background-color: #080e1a;
  background-image: url('../../assets/images/community/card-loading-dark.webp');

  &::after {
    box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.06);
  }
}

.cover-sheen {
  position: absolute;
  inset: 0;
  pointer-events: none;
  overflow: hidden;

  &::after {
    content: '';
    position: absolute;
    inset: 0 -40%;
    transform: translateX(-100%);
    background: linear-gradient(
      105deg,
      transparent 28%,
      rgb(255 255 255 / 0.34) 50%,
      transparent 72%
    );
    animation: card-cover-sheen 2.1s cubic-bezier(0.4, 0, 0.2, 1) infinite;
    animation-delay: var(--skel-wave-delay, 0ms);
  }
}

:root[data-theme='dark'] .cover-sheen::after {
  background: linear-gradient(
    105deg,
    transparent 28%,
    rgb(168 214 255 / 0.085) 50%,
    transparent 72%
  );
}

@keyframes card-cover-sheen {
  100% {
    transform: translateX(100%);
  }
}

.post-meta {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
  padding: 0 2px;
}

.post-title-row {
  display: flex;
  align-items: center;
  height: 18.5px;
}

.post-title-skel {
  height: 12px;
  border-radius: 3px;
}

.post-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-width: 0;
  height: 17px;
}

.post-author {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.author-avatar-skel {
  width: 17px;
  height: 17px;
}

.author-name-skel {
  height: 10px;
  border-radius: 2px;
}

.post-time-skel {
  width: 38px;
  height: 9px;
  border-radius: 2px;
}

.ds-page-animations-off .cover-sheen::after {
  display: none;
  animation: none;
}

@media (prefers-reduced-motion: reduce) {
  .cover-sheen::after {
    display: none;
    animation: none;
  }
}
</style>
