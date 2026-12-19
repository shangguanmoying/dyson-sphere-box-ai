<script setup lang="ts">
// =============== 社区主导航多星球图标 ===============
// 说明：以主环星与双伴星的星群剪影呼应上方「戴森球」单星图标，通过 CSS mask 承接侧栏 currentColor 日夜主题色。
// 边界：仅用于主快捷栏图标展示，尺寸由父级传入（默认 20px），不承载交互状态。
withDefaults(defineProps<{readonly size?: number}>(), {size: 20})
</script>

<template>
  <!-- ~ 社区多星球单色遮罩图标 -->
  <span class="community-planets-icon" :style="{width: `${size}px`, height: `${size}px`}" />
</template>

<style scoped>
.community-planets-icon {
  display: inline-block;
  flex-shrink: 0;
  background-color: currentColor;
  -webkit-mask: url('../assets/images/community-planets.png') center / contain no-repeat;
  mask: url('../assets/images/community-planets.png') center / contain no-repeat;
}
</style>
