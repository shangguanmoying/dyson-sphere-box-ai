<script setup lang="ts">
// =============== 论坛静默增量过渡列表容器 ===============
// 说明：承接列表与网格两种布局下的静默刷新补位与退场过渡；仅同一查询键的静默增量提交启用动画。
// 边界：列表退场仅锁定纵向坐标，网格退场需同时锁定横纵坐标与尺寸以防跨列拉伸。
const props = withDefaults(defineProps<{
  readonly animate: boolean
  readonly layout?: 'list' | 'grid'
}>(), {
  layout: 'list',
})

function pinLeavingItem(element: Element): void {
  if (!(element instanceof HTMLElement)) return
  element.style.top = `${element.offsetTop}px`
  if (props.layout === 'grid') {
    element.style.left = `${element.offsetLeft}px`
    element.style.width = `${element.offsetWidth}px`
    element.style.height = `${element.offsetHeight}px`
  }
}

function clearLeavingPosition(element: Element): void {
  if (!(element instanceof HTMLElement)) return
  element.style.removeProperty('top')
  element.style.removeProperty('left')
  element.style.removeProperty('width')
  element.style.removeProperty('height')
}
</script>

<template>
  <!-- * 说明：仅同一查询键的静默增量提交启用退场和 FLIP 补位。 -->
  <TransitionGroup
    tag="ul"
    class="forum-quiet-list"
    :class="{'is-grid-layout': layout === 'grid'}"
    name="forum-quiet"
    :css="animate"
    :move-class="animate ? 'forum-quiet-move' : 'forum-quiet-static'"
    :on-before-leave="animate ? pinLeavingItem : undefined"
    @leave-cancelled="clearLeavingPosition"
  >
    <slot />
  </TransitionGroup>
</template>

<style scoped lang="scss">
.forum-quiet-list {
  position: relative;

  > :deep(.forum-quiet-move),
  > :deep(.forum-quiet-enter-active),
  > :deep(.forum-quiet-leave-active) {
    transition: transform 220ms cubic-bezier(0.23, 1, 0.32, 1), opacity 220ms cubic-bezier(0.23, 1, 0.32, 1);
  }

  > :deep(.forum-quiet-enter-from),
  > :deep(.forum-quiet-leave-to) {
    opacity: 0;
    transform: translateY(4px);
  }

  > :deep(.forum-quiet-leave-active) {
    position: absolute;
    left: 0;
    right: 0;
    pointer-events: none;
  }

  &.is-grid-layout > :deep(.forum-quiet-leave-active) {
    left: auto;
    right: auto;
  }

  > :deep(.forum-quiet-leave-active.ds-bracket-hover::after),
  > :deep(.forum-quiet-leave-active .ds-bracket-hover::after) {
    visibility: hidden;
    animation: none;
  }
}

@mixin disable-list-motion {
  > :deep(.forum-quiet-move),
  > :deep(.forum-quiet-enter-active),
  > :deep(.forum-quiet-leave-active) {
    transition: none;
  }

  > :deep(.forum-quiet-leave-active) {
    visibility: hidden;
  }
}

.ds-page-animations-off .forum-quiet-list {
  @include disable-list-motion;
}

@media (prefers-reduced-motion: reduce) {
  .forum-quiet-list {
    @include disable-list-motion;
  }
}
</style>
