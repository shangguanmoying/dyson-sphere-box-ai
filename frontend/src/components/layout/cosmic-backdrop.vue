<script setup lang="ts">
import {ref} from 'vue'
import {useCosmicBackdrop} from '../../composables/layout/useCosmicBackdrop'

// =============== 宇宙背景画布 ===============
// 说明：持有画布引用，动画、主题与生命周期交给 useCosmicBackdrop。
const canvasRef = ref<HTMLCanvasElement | null>(null)
useCosmicBackdrop(canvasRef)
</script>

<template>
  <!-- ~ 整窗宇宙背景 -->
  <!-- * 说明：CSS 深空底色 + Canvas 双层柔光星云 / 三层视差星点 / 偶发流星 + CSS 暗角 -->
  <!-- * 交互：纯装饰层，不响应指针事件，不进入可访问性树；指针位置仅用于轻微视差 -->
  <!-- * 依赖：style.scss 中的 --ds-cosmos-base 与 --ds-cosmos-vignette；画布内容依赖 useCosmicBackdrop -->
  <!-- * 边界：Canvas 不可用时保留 CSS 底色；减少动态时只绘制静态星空 -->
  <div class="cosmic-backdrop" aria-hidden="true">
    <canvas ref="canvasRef" class="cosmic-backdrop-canvas" />
    <div class="cosmic-backdrop-vignette" />
  </div>
</template>

<style scoped lang="scss">
.cosmic-backdrop {
  position: absolute;
  z-index: 0;
  inset: 0;
  overflow: hidden;
  background: var(--ds-cosmos-base);
  pointer-events: none;
}

.cosmic-backdrop-canvas,
.cosmic-backdrop-vignette {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
}

.cosmic-backdrop-canvas {
  display: block;
}

.cosmic-backdrop-vignette {
  background: var(--ds-cosmos-vignette);
}
</style>
