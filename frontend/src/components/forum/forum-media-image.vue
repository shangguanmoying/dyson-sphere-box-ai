<script setup lang="ts">
import {computed, nextTick, onActivated, onMounted, ref, watch} from 'vue'

// =============== 论坛统一图片加载舞台 ===============
// 说明：统一承接论坛帖子正文图片、评论图片、封面缩略图、编辑器配图与大图灯箱的加载占位与淡入过渡。
//       底层复用全局 .ds-media-placeholder（昼夜压印戴森环底图 + 斜向扫光特效），图片解码完成后平滑淡入并隐去底图，
//       既保持全站一致的模态加载观感，又避免透明 PNG 出现底图透底。
// 使用：
//   - mode="cover"：填满固定尺寸/比例容器（封面横幅、作者主页/创作中心缩略图、编辑侧栏封面预览）。
//   - mode="intrinsic"：按图片自然比例贴合（正文配图、评论图片、编辑器内嵌图与灯箱原图）；加载期间撑出 16:9 占位盒，
//     加载完成后释放回自然宽高。
// 边界：不持有业务请求状态；已命中浏览器缓存的图片同步检测 complete/naturalWidth 避免多余闪烁；
//       页面经 KeepAlive 重新激活时自动重试此前失败的远端图片。

export type ForumMediaImageState = 'empty' | 'loading' | 'loaded' | 'error'

const props = withDefaults(defineProps<{
  readonly src: string
  readonly alt?: string
  readonly mode?: 'cover' | 'intrinsic'
  readonly fit?: 'cover' | 'contain'
  readonly loading?: 'lazy' | 'eager'
  readonly draggable?: boolean
  readonly retryOnActivate?: boolean
  readonly keepPlaceholderOnError?: boolean
  readonly imgClass?: string
}>(), {
  alt: '',
  mode: 'cover',
  loading: 'lazy',
  draggable: true,
  retryOnActivate: true,
  keepPlaceholderOnError: false,
  imgClass: '',
})

const emit = defineEmits<{
  (event: 'load'): void
  (event: 'error'): void
  (event: 'state-change', state: ForumMediaImageState): void
}>()

const loaded = ref(false)
const failed = ref(false)
const attempt = ref(0)
const imgRef = ref<HTMLImageElement | null>(null)

const activeSrc = computed(() => (props.src && !failed.value ? props.src : ''))
const renderKey = computed(() => (activeSrc.value ? `${activeSrc.value}#${attempt.value}` : ''))
const isLoading = computed(() => Boolean(activeSrc.value && !loaded.value))
const effectiveFit = computed<'cover' | 'contain'>(() => (
  props.fit ?? (props.mode === 'cover' ? 'cover' : 'contain')
))
const imageState = computed<ForumMediaImageState>(() => {
  if (!props.src) return 'empty'
  if (failed.value) return 'error'
  return loaded.value ? 'loaded' : 'loading'
})

function markLoaded(): void {
  if (loaded.value) return
  failed.value = false
  loaded.value = true
  emit('load')
}

function handleError(): void {
  if (failed.value) return
  failed.value = true
  loaded.value = false
  emit('error')
}

function syncCachedState(): void {
  const img = imgRef.value
  if (img && img.complete && img.naturalWidth > 0) {
    markLoaded()
  }
}

function retryFailedImage(): void {
  if (!props.retryOnActivate) return
  if (!failed.value || !props.src) {
    if (props.src && !loaded.value) {
      void nextTick(syncCachedState)
    }
    return
  }
  failed.value = false
  loaded.value = false
  attempt.value += 1
  void nextTick(syncCachedState)
}

watch(imageState, (next) => {
  emit('state-change', next)
}, {immediate: true})

watch(imgRef, () => {
  syncCachedState()
})

watch(() => props.src, () => {
  failed.value = false
  loaded.value = false
  attempt.value = 0
  void nextTick(syncCachedState)
})

onMounted(() => {
  syncCachedState()
})

onActivated(() => {
  retryFailedImage()
})
</script>

<template>
  <!-- ~ 统一图片占位与加载舞台 -->
  <!-- * 说明：加载期呈现昼夜压印戴森环底图与斜向扫光特效，解码完成后淡入实图并淡出底板 -->
  <!-- * 依赖：全局 .ds-media-placeholder 原语（style.scss） -->
  <!-- * 边界：intrinsic 模式加载期保留原生 <img> 盒模型以确保 loading="lazy" 正常触发下载 -->
  <div
    class="forum-media-image"
    :class="[
      `is-${mode}`,
      {
        'is-loading': isLoading,
        'is-loaded': loaded,
        'is-error': failed,
      },
    ]"
  >
    <span
      class="ds-media-placeholder"
      :class="{
        'is-loading': isLoading,
        'is-loaded': loaded && !(failed && keepPlaceholderOnError),
      }"
      aria-hidden="true"
    />
    <img
      v-if="activeSrc"
      :key="renderKey"
      ref="imgRef"
      class="media-img"
      :class="[
        `is-${mode}`,
        `is-fit-${effectiveFit}`,
        {
          'is-loaded': loaded,
          'is-intrinsic-pending': mode === 'intrinsic' && !loaded,
        },
        imgClass,
      ]"
      :src="activeSrc"
      :alt="alt"
      :loading="loading"
      decoding="async"
      :draggable="draggable"
      @load="markLoaded"
      @error="handleError"
    />
  </div>
</template>

<style scoped lang="scss">
.forum-media-image {
  position: relative;
  display: block;
  overflow: hidden;
  border-radius: inherit;
  background: var(--ds-bg-panel);

  &.is-cover {
    width: 100%;
    height: 100%;
  }

  &.is-intrinsic {
    display: inline-block;
    max-width: 100%;
    line-height: 0;
    vertical-align: top;

    &.is-loading,
    &.is-error {
      display: block;
      width: 100%;
      aspect-ratio: 16 / 9;
    }
  }
}

.media-img {
  position: relative;
  z-index: 1;
  display: block;
  opacity: 0;
  transition: opacity 220ms ease-out;

  &.is-loaded {
    opacity: 1;
  }

  &.is-cover {
    width: 100%;
    height: 100%;
  }

  &.is-fit-cover {
    object-fit: cover;
  }

  &.is-fit-contain {
    object-fit: contain;
  }

  &.is-intrinsic {
    width: auto;
    height: auto;
    max-width: 100%;
    max-height: var(--forum-image-max-height, min(560px, 72vh));
  }

  // 加载期间将未解码的原生图片叠置于占位盒内（不使用 display: none，避免阻断 loading="lazy"）。
  &.is-intrinsic-pending {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
}

.ds-page-animations-off .media-img {
  transition: none;
}

@media (prefers-reduced-motion: reduce) {
  .media-img {
    transition: none;
  }
}
</style>
