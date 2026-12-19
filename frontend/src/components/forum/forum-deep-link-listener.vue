<script setup lang="ts">
import {useForumDeepLink} from '../../composables/forum/useForumDeepLink'

// =============== 全局桌面深链订阅 ===============
// 说明：在应用消息提供器内挂载唯一订阅，路由切换期间保留登录续跳目标。
useForumDeepLink()
</script>

<template>
  <!-- ~ 论坛桌面深链监听，无可见节点 -->
</template>
