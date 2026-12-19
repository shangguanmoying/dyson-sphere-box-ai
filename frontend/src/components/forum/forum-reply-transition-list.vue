<script setup lang="ts">
import {ref} from 'vue'

// =============== 论坛评论区受控列表过渡容器 ===============
// 说明：承接主楼回复流与楼层子回复流的进出与 FLIP 补位动效，适用于 30 秒静默轮询更新、
//       展开/收起子回复、发表与撤回评论；翻页、切帖和首屏加载时通过 animate=false 立即关闭过渡。
// 交互：单条新增即时淡入上浮；多条同批展开（如展开隐藏子回复）自动附加克制的 32ms 错峰，上限 5 阶。
// 边界：退场时锁定元素坐标与宽度并临时启用纵向裁切，避免收起尾部子回复时越界盖住底部按钮或下一主楼；
//       遵循 prefers-reduced-motion（降级为纯透明度淡入淡出）与全局 .ds-page-animations-off 开关。

withDefaults(defineProps<{
  readonly animate: boolean
  readonly stagger?: boolean
}>(), {
  stagger: false,
})

const leavingCount = ref(0)
let batchEnterCount = 0
let batchResetScheduled = false

function nextEnterDelayMs(): number {
  const index = batchEnterCount++
  if (!batchResetScheduled) {
    batchResetScheduled = true
    queueMicrotask(() => {
      batchEnterCount = 0
      batchResetScheduled = false
    })
  }
  return Math.min(index, 5) * 32
}

function handleBeforeEnter(element: Element): void {
  if (!(element instanceof HTMLElement)) return
  const delay = nextEnterDelayMs()
  if (delay > 0) {
    element.style.transitionDelay = `${delay}ms`
  }
}

function clearEnterStyle(element: Element): void {
  if (!(element instanceof HTMLElement)) return
  element.style.removeProperty('transition-delay')
}

function pinLeavingItem(element: Element): void {
  if (!(element instanceof HTMLElement)) return
  leavingCount.value += 1
  element.style.top = `${element.offsetTop}px`
  element.style.width = `${element.offsetWidth}px`
}

function clearLeavingItem(element: Element): void {
  if (leavingCount.value > 0) {
    leavingCount.value -= 1
  }
  if (!(element instanceof HTMLElement)) return
  element.style.removeProperty('top')
  element.style.removeProperty('width')
}
</script>

<template>
  <!-- ~ 评论区列表过渡组 -->
  <!-- * 说明：仅在同页增量更新或子回复展开/收起时启用 CSS 进出与 FLIP 补位过渡 -->
  <!-- * 依赖：animate 与 stagger 控制项，以及父级提供稳定的 :key="reply.id" -->
  <!-- * 边界：退场期间附加 is-leaving 避免绝对定位元素穿透容器下缘 -->
  <TransitionGroup
    tag="ul"
    class="forum-reply-transition-list"
    :class="{'is-leaving': leavingCount > 0}"
    name="forum-reply-motion"
    :css="animate"
    :move-class="animate ? 'forum-reply-motion-move' : 'forum-reply-motion-static'"
    :on-before-enter="animate && stagger ? handleBeforeEnter : undefined"
    @after-enter="clearEnterStyle"
    @enter-cancelled="clearEnterStyle"
    :on-before-leave="animate ? pinLeavingItem : undefined"
    @after-leave="clearLeavingItem"
    @leave-cancelled="clearLeavingItem"
  >
    <slot />
  </TransitionGroup>
</template>

<style scoped lang="scss">
.forum-reply-transition-list {
  position: relative;

  &.is-leaving {
    overflow-x: visible;
    overflow-y: clip;
  }

  > :deep(.forum-reply-motion-enter-active) {
    transition:
      opacity 220ms cubic-bezier(0.23, 1, 0.32, 1),
      transform 220ms cubic-bezier(0.23, 1, 0.32, 1);
  }

  > :deep(.forum-reply-motion-leave-active) {
    position: absolute;
    left: 0;
    pointer-events: none;
    transition:
      opacity 180ms cubic-bezier(0.23, 1, 0.32, 1),
      transform 180ms cubic-bezier(0.23, 1, 0.32, 1);
  }

  > :deep(.forum-reply-motion-move) {
    transition: transform 240ms cubic-bezier(0.23, 1, 0.32, 1);
  }

  > :deep(.forum-reply-motion-enter-from) {
    opacity: 0;
    transform: translateY(8px);
  }

  > :deep(.forum-reply-motion-leave-to) {
    opacity: 0;
    transform: translateY(-4px);
  }
}

// 减弱动态偏好：保留辅助理解的轻柔透明度淡入淡出，移除位移与错峰延迟。
@media (prefers-reduced-motion: reduce) {
  .forum-reply-transition-list {
    > :deep(.forum-reply-motion-enter-active),
    > :deep(.forum-reply-motion-leave-active) {
      transition: opacity 140ms ease;
      transition-delay: 0ms !important;
    }

    > :deep(.forum-reply-motion-move) {
      transition: none;
    }

    > :deep(.forum-reply-motion-enter-from),
    > :deep(.forum-reply-motion-leave-to) {
      opacity: 0;
      transform: none;
    }
  }
}

// 全局关闭页面动画时彻底禁用列表过渡。
.ds-page-animations-off .forum-reply-transition-list {
  > :deep(.forum-reply-motion-enter-active),
  > :deep(.forum-reply-motion-leave-active),
  > :deep(.forum-reply-motion-move) {
    transition: none;
    transition-delay: 0ms !important;
  }

  > :deep(.forum-reply-motion-leave-active) {
    visibility: hidden;
  }
}
</style>
