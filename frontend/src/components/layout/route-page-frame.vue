<script setup lang="ts">
// 说明：为 KeepAlive 提供稳定的组件名称，缓存身份由路由出口决定。
defineOptions({ name: 'RoutePageFrame' });
</script>

<template>
  <div>
    <slot />
  </div>
</template>
