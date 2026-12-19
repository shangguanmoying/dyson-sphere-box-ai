<script setup lang="ts">
import { CircleHelp } from '@lucide/vue';
import { usePageTutorial } from '../../composables/usePageTutorial';

// =============== 全局教程入口 ===============
// 说明：页面内容处于占位阶段时，只保留应用框架教程，避免教程指向已经移除的业务控件。
const { restartTutorial } = usePageTutorial('global');

// =============== 手动重看 ===============
// 说明：忽略数据库状态，直接重新启动应用框架教程。
const restartCurrentTutorial = async (): Promise<void> => {
  await restartTutorial();
};
</script>

<template>
  <!-- ~ 应用框架教程重看入口 -->
  <!-- * 说明：固定在左侧快捷栏底部的问号按钮，样式与快捷栏按钮保持一致 -->
  <!-- * 交互：点击后忽略本地完成/跳过记录，立即重新播放应用框架引导 -->
  <!-- * 依赖：usePageTutorial('global') 与 main-tutorial-launcher 引导目标选择器 -->
  <!-- * 边界：不拦截外部快捷键，窄屏同步缩小至 38px 匹配快捷栏节奏 -->
  <button
    type="button"
    class="tutorial-launcher-button"
    title="查看应用教程"
    aria-label="查看应用教程"
    data-tour="main-tutorial-launcher"
    @click="restartCurrentTutorial"
  >
    <CircleHelp :size="19" :stroke-width="1.8" aria-hidden="true" />
  </button>
</template>

<style scoped lang="scss">
.tutorial-launcher-button {
  display: grid;
  width: 46px;
  height: 46px;
  flex: 0 0 auto;
  place-items: center;
  border: 1px solid transparent;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-nav-text);
  cursor: pointer;
  transition:
    border-color 160ms ease,
    background-color 160ms ease,
    color 160ms ease;
  --wails-draggable: no-drag;
}

.tutorial-launcher-button:hover {
  border-color: var(--ds-border-strong);
  background: var(--ds-active-bg);
  color: var(--ds-brand);
}

.tutorial-launcher-button:focus-visible {
  outline: 2px solid var(--ds-brand);
  outline-offset: 2px;
}

@media (max-width: 640px) {
  .tutorial-launcher-button {
    width: 38px;
    height: 38px;
  }
}
</style>
