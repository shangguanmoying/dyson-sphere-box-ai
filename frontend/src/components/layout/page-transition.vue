<script setup lang="ts">
import { usePageAnimations } from '../../composables/usePageAnimations';

defineProps<{ fadeOnly?: boolean }>();
const { pageAnimationsEnabled } = usePageAnimations();

// =============== 退场期间的交互 ===============
// 说明：退场节点会短暂留在 DOM。冻结其焦点和操作，缓存页重新入场时恢复。
function suspendInteraction(element: Element): void {
  element.setAttribute('inert', '');
}

function restoreInteraction(element: Element): void {
  element.removeAttribute('inert');
}
</script>

<template>
  <!-- ~ 页面过渡 -->
  <!-- * 说明：默认采用先出后进的失焦过渡，画布密集的页面可直接切换后淡入。 -->
  <!-- * 交互：用于路由正文、工作区子导航与独立子视图，插槽提供单个有独立身份的根节点。 -->
  <!-- * 依赖：依赖 usePageAnimations 提供的全局页面动画开关。 -->
  <!-- * 边界：关闭页面动画时跳过 CSS 过渡并直接替换视图；退场节点通过 inert 阻止误操作。 -->
  <Transition
    :css="pageAnimationsEnabled"
    :name="fadeOnly ? 'ds-page-fade' : 'ds-page'"
    :mode="pageAnimationsEnabled && !fadeOnly ? 'out-in' : undefined"
    @before-leave="suspendInteraction"
    @before-enter="restoreInteraction"
  >
    <slot />
  </Transition>
</template>

<style lang="scss">
.ds-page-enter-active {
  transition: opacity 420ms ease, filter 420ms ease;
}

.ds-page-leave-active {
  transition: opacity 280ms ease, filter 280ms ease;
}

.ds-page-enter-from,
.ds-page-leave-to {
  filter: blur(8px);
}

.ds-page-enter-from {
  opacity: 0.1;
}

.ds-page-leave-to {
  opacity: 0;
}

.ds-page-fade-enter-active {
  transition: opacity 140ms ease-out;
}

.ds-page-fade-leave-active {
  display: none;
}

.ds-page-fade-enter-from {
  opacity: 0.85;
}

// 关闭开关时清掉仍在播放的页面动画，后续切页由 Vue 直接替换视图。
.ds-page-animations-off :is(.ds-page-enter-active, .ds-page-leave-active, .ds-page-fade-enter-active) {
  opacity: 1;
  filter: none;
  transition: none;
}

.ds-page-animations-off .ds-page-leave-active {
  visibility: hidden;
}

@media (prefers-reduced-motion: reduce) {
  .ds-page-enter-active {
    transition-property: opacity;
  }

  .ds-page-leave-active,
  .ds-page-fade-enter-active {
    transition: none;
  }

  .ds-page-enter-from,
  .ds-page-leave-to {
    filter: none;
  }

  .ds-page-enter-from {
    opacity: 0.85;
  }
}
</style>
