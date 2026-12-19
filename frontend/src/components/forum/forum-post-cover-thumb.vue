<script setup lang="ts">
import {computed, nextTick, onActivated, onMounted, ref, watch} from 'vue'
import {buildForumMediaUrl} from '../../services/forum'

// =============== 论坛列表封面缩略图（同底图无缝三态） ===============
// 说明：底层常驻昼夜哑光压印底图（card-loading-*.webp），加载中仅叠加柔和扫光，
//       无封面或加载失败时静默保持同一静态底图，实图解码后平滑淡入，全程零换图闪烁。
// 交互：纯展示组件，不拦截父级列表行点击；页面由 KeepAlive 重新激活时自动重试此前失败的封面。
// 边界：不持有业务请求状态；遵循减弱动态偏好与页面动画开关。

const props = defineProps<{
  readonly resourceId?: number
}>()

const coverFailed = ref(false)
const coverLoaded = ref(false)
const coverAttempt = ref(0)
const imgRef = ref<HTMLImageElement | null>(null)

const rawCoverUrl = computed(() => (
  props.resourceId ? buildForumMediaUrl(props.resourceId) : ''
))

function syncCachedState(): void {
  const img = imgRef.value
  if (img && img.complete && img.naturalWidth > 0) {
    coverLoaded.value = true
  }
}

function retryFailedCover(): void {
  if (!coverFailed.value || !rawCoverUrl.value) {
    if (rawCoverUrl.value && !coverLoaded.value) {
      void nextTick(syncCachedState)
    }
    return
  }
  coverFailed.value = false
  coverLoaded.value = false
  coverAttempt.value += 1
  void nextTick(syncCachedState)
}

watch(imgRef, () => {
  syncCachedState()
})

watch(rawCoverUrl, () => {
  coverFailed.value = false
  coverLoaded.value = false
  coverAttempt.value = 0
  void nextTick(syncCachedState)
})

onMounted(() => {
  syncCachedState()
})

onActivated(() => {
  retryFailedCover()
})

const coverUrl = computed(() => (
  rawCoverUrl.value && !coverFailed.value ? rawCoverUrl.value : ''
))

const coverRenderKey = computed(() => (
  coverUrl.value ? `${coverUrl.value}#${coverAttempt.value}` : ''
))

const isCoverLoading = computed(() => Boolean(coverUrl.value && !coverLoaded.value))
</script>

<template>
  <!-- ~ 列表行三态封面缩略图 -->
  <!-- * 说明：统一以压印戴森环底图承接默认态与加载态，加载中附加扫光，实图就绪后平滑淡入 -->
  <!-- * 依赖：buildForumMediaUrl 与 community/card-loading-*.webp 资源 -->
  <!-- * 边界：始终填满父级 16:9 容器，不改变列表行几何尺寸 -->
  <div class="forum-cover-thumb" aria-hidden="true">
    <div class="thumb-base" :class="{'is-loading': isCoverLoading}" />
    <img
      v-if="coverUrl"
      :key="coverRenderKey"
      ref="imgRef"
      class="thumb-img"
      :class="{'is-loaded': coverLoaded}"
      :src="coverUrl"
      alt=""
      loading="lazy"
      decoding="async"
      @load="coverLoaded = true"
      @error="coverFailed = true"
    />
  </div>
</template>

<style scoped lang="scss">
.forum-cover-thumb {
  position: relative;
  width: 100%;
  height: 100%;
  overflow: hidden;
  background: var(--ds-bg-panel);
}

.thumb-base {
  position: absolute;
  inset: 0;
  overflow: hidden;
  background-color: var(--ds-bg-panel);
  background-image: url('../../assets/images/community/card-loading-light.webp');
  background-size: cover;
  background-position: center;
  background-repeat: no-repeat;

  &::after {
    content: '';
    position: absolute;
    inset: 0 -45%;
    opacity: 0;
    transform: translateX(-100%);
    background: linear-gradient(
      105deg,
      transparent 28%,
      rgb(255 255 255 / 0.36) 50%,
      transparent 72%
    );
    pointer-events: none;
    transition: opacity 180ms ease;
  }

  &.is-loading::after {
    opacity: 1;
    animation: thumb-cover-sheen 2.1s cubic-bezier(0.4, 0, 0.2, 1) infinite;
  }
}

:root[data-theme='dark'] .thumb-base {
  background-color: #080e1a;
  background-image: url('../../assets/images/community/card-loading-dark.webp');

  &::after {
    background: linear-gradient(
      105deg,
      transparent 28%,
      rgb(168 214 255 / 0.095) 50%,
      transparent 72%
    );
  }
}

@keyframes thumb-cover-sheen {
  100% {
    transform: translateX(100%);
  }
}

.thumb-img {
  position: relative;
  z-index: 1;
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
  opacity: 0;
  transition: opacity 220ms ease-out;

  &.is-loaded {
    opacity: 1;
  }
}

.ds-page-animations-off .thumb-base::after {
  display: none;
  animation: none;
}

.ds-page-animations-off .thumb-img {
  transition: none;
}

@media (prefers-reduced-motion: reduce) {
  .thumb-base::after {
    display: none;
    animation: none;
  }

  .thumb-img {
    transition: none;
  }
}
</style>
