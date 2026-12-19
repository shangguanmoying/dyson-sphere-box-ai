<template>
  <!-- ~ 空白布局 -->
  <!-- * 说明：用于无侧栏全页视图，背景与文字色跟随全局日夜主题 token -->
  <!-- * 交互：透传页面插槽内容 -->
  <!-- * 依赖：style.scss 定义的 --ds-bg-shell 与 --ds-text-primary -->
  <!-- * 边界：不硬编码深色色值，日间与夜间模式均保持清晰可读 -->
  <main class="blank-layout min-h-screen p-8">
    <slot />
  </main>
</template>

<style scoped lang="scss">
.blank-layout {
  background: var(--ds-bg-shell);
  color: var(--ds-text-primary);
}
</style>
