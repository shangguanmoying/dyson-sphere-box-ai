<script setup lang="ts">
import PageAnimationSection from '../../components/system/settings/page-animation-section.vue'
import ServerSection from '../../components/system/settings/server-section.vue'
import UpdateSection from '../../components/system/settings/update-section.vue'

definePage({ meta: { layout: 'main', title: '全局设置' } })
</script>

<template>
  <!-- ~ 全局设置页面 -->
  <!-- * 说明：管理盒子的连接地址、页面动画和应用更新。 -->
  <!-- * 交互：各分区独立加载和保存，互不阻塞；页面标题由布局标题栏展示 -->
  <!-- * 依赖：各设置分区复用 style.scss 中的页面布局 Token。 -->
  <!-- * 边界：戴森球计划专属配置（游戏目录等）放在游戏设置页，不在此处展示 -->
  <section class="settings-page" aria-label="全局设置">
    <ServerSection />
    <PageAnimationSection />
    <UpdateSection />
  </section>
</template>

<style scoped lang="scss">
// 内容区宽于 --ds-page-max-width 时水平居中，窄于时铺满并保留页面内边距
.settings-page {
  width: 100%;
  max-width: var(--ds-page-max-width);
  margin-inline: auto;
  padding: var(--ds-page-padding-top) var(--ds-page-padding-x) var(--ds-page-padding-bottom);
  container: settings-page / inline-size;
}
</style>
