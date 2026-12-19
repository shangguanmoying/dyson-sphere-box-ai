<script setup lang="ts">
import ForumWorkspace from '../../components/forum/forum-workspace.vue'

// =============== 社区个人入口页 ===============
// 说明：声明社区「个人」子页路由元信息，直接承载本人主页资料、帖子管理、本地草稿箱及关联阅读/编辑流。
definePage({meta: {layout: 'main', title: '个人', keepAlive: true}})
</script>

<template>
  <!-- ~ 社区个人页面 -->
  <!-- * 说明：社区侧边栏「个人」子页，默认呈现当前账号的个人主页与创作管理台 -->
  <!-- * 依赖：ForumWorkspace 与社区工作区保活容器 -->
  <ForumWorkspace entry="profile" />
</template>
