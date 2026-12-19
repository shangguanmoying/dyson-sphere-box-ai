<script setup lang="ts">
import ForumWorkspace from '../../components/forum/forum-workspace.vue'

// =============== 社区论坛入口页 ===============
// 说明：声明社区论坛路由元信息，将广场列表、帖子详情、作者主页和发帖工作台交由共享工作区承载。
definePage({meta: {layout: 'main', title: '论坛', keepAlive: true}})
</script>

<template>
  <!-- ~ 社区论坛页面 -->
  <!-- * 说明：社区侧边栏「论坛」子页，默认呈现论坛广场列表 -->
  <!-- * 依赖：ForumWorkspace 与社区工作区保活容器 -->
  <ForumWorkspace entry="forum" />
</template>
