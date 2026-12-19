<script setup lang="ts">
import {ArrowUpRight, MessageSquare} from '@lucide/vue'
import {computed, nextTick, onActivated, onMounted, ref, watch} from 'vue'
import ForumFeaturedBadge from '../forum/forum-featured-badge.vue'
import UserTitleBadge from '../common/user-title-badge.vue'
import {defaultAvatarUrl, resolveAvatarUrl} from '../../pages/services/account'
import {buildForumMediaUrl} from '../../services/forum'
import type {ForumPostSummary} from '../../types/forum'
import {
  communityCategoryToneClass,
  formatCompactPostTime,
  forumResourceBadgeMeta,
} from '../../utils/community'

// =============== 社区首页通透帖子卡片 ===============
// 说明：采用网易云无底框通透卡片风格：16:9 封面独立成帧并承载资源角标与回复热度，标题与作者直接浮于深空画布上。
// 边界：底层常驻昼夜压印戴森环底图（card-loading-*.webp），加载中仅叠加柔和扫光，无封面或加载失败时
//       静默保持同一静态底图避免换图闪烁；监听含会话代次的完整封面地址并在页面重新激活或显式刷新时重试失败封面。

const props = withDefaults(defineProps<{
  readonly post: ForumPostSummary
  readonly serverAddress: string
  readonly serverAddressReady: boolean
  readonly active?: boolean
  readonly retryEpoch?: number
}>(), {
  active: true,
  retryEpoch: 0,
})

const emit = defineEmits<{
  (event: 'open', postId: number): void
}>()

const coverFailed = ref(false)
const coverLoaded = ref(false)
const coverAttempt = ref(0)
const coverImgRef = ref<HTMLImageElement | null>(null)
const avatarFailed = ref(false)

const rawCoverUrl = computed(() => (
  props.post.coverResourceId ? buildForumMediaUrl(props.post.coverResourceId) : ''
))

/** 检查浏览器已缓存的封面图是否已解码完成，避免命中内存缓存时短暂滞留占位层。 */
function syncCachedCoverState(): void {
  const img = coverImgRef.value
  if (img && img.complete && img.naturalWidth > 0) {
    coverLoaded.value = true
  }
}

watch(coverImgRef, () => {
  syncCachedCoverState()
})

/** 仅对加载失败的封面触发重试，已正常显示的封面保持稳定不闪烁。 */
function retryFailedCover(): void {
  if (!coverFailed.value || !rawCoverUrl.value) {
    if (rawCoverUrl.value && !coverLoaded.value) {
      void nextTick(syncCachedCoverState)
    }
    return
  }
  coverFailed.value = false
  coverLoaded.value = false
  coverAttempt.value += 1
  void nextTick(syncCachedCoverState)
}

watch(rawCoverUrl, () => {
  coverFailed.value = false
  coverLoaded.value = false
  coverAttempt.value = 0
  void nextTick(syncCachedCoverState)
})
watch(() => props.active, (isActive) => {
  if (isActive) retryFailedCover()
})
watch(() => props.retryEpoch, (next, prev) => {
  if (next !== prev) retryFailedCover()
})
watch([() => props.post.authorAvatar, () => props.serverAddress], () => {
  avatarFailed.value = false
})

onMounted(() => {
  syncCachedCoverState()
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
const hasVisibleCover = computed(() => Boolean(coverUrl.value && coverLoaded.value))
const avatarUrl = computed(() => (
  !avatarFailed.value ? resolveAvatarUrl(props.post.authorAvatar, props.serverAddress, props.serverAddressReady) : ''
))
const resourceBadges = computed(() => (
  (props.post.resourceTypes ?? [])
    .map((item) => forumResourceBadgeMeta(item))
    .filter((badge): badge is {label: string; toneClass: string} => badge !== null)
))
const toneClass = computed(() => communityCategoryToneClass(props.post.category))
const categoryName = computed(() => props.post.category?.name || '未分类')
const compactTime = computed(() => formatCompactPostTime(props.post.createdAt))

function openPost(): void {
  emit('open', props.post.id)
}
</script>

<template>
  <!-- ~ 社区帖子通透卡 -->
  <!-- * 说明：封面框内展示单行资源类型角标、累计回复数与分类竖标；下方展示单行省略标题及作者时间 -->
  <!-- * 交互：整卡点击或键盘回车打开对应帖子详情，悬停时封面平滑微放大并触发括角生长 -->
  <!-- * 依赖：ForumPostSummary、论坛鉴权媒体地址与账号头像解析工具 -->
  <!-- * 边界：加载态与无封面默认态共用昼夜压印戴森环底图（加载期仅开启扫光），避免换图闪烁并确保日夜对比清晰 -->
  <article
    class="post-card"
    :class="{'is-featured': Boolean(post.isFeatured)}"
    tabindex="0"
    :aria-label="`${post.isFeatured ? '精华帖，' : ''}${post.title}，${categoryName}，${post.replyCount} 条回复`"
    @click="openPost"
    @keydown.enter.prevent="openPost"
    @keydown.space.prevent="openPost"
  >
    <div class="post-cover ds-bracket-hover" :class="{'is-fallback': !hasVisibleCover}">
      <div
        class="cover-base"
        :class="{'is-loading': isCoverLoading}"
        aria-hidden="true"
      />
      <img
        v-if="coverUrl"
        :key="coverRenderKey"
        ref="coverImgRef"
        :src="coverUrl"
        :class="{'is-loaded': coverLoaded}"
        alt=""
        loading="lazy"
        decoding="async"
        @load="coverLoaded = true"
        @error="coverFailed = true"
      />

      <div class="cover-grad" aria-hidden="true" />

      <div v-if="resourceBadges.length" class="res-chips">
        <span
          v-for="badge in resourceBadges"
          :key="badge.label"
          class="res-chip"
          :class="badge.toneClass"
        >
          {{ badge.label }}
        </span>
      </div>

      <span class="reply-pill type-display" :aria-label="`${post.replyCount} 条回复`">
        <MessageSquare :size="11" aria-hidden="true" />
        <span>{{ post.replyCount }}</span>
      </span>

      <span class="cat-badge">
        <i class="cat-bar" :class="toneClass" aria-hidden="true" />
        <span>{{ categoryName }}</span>
      </span>

      <span class="hover-fab" aria-hidden="true">
        <ArrowUpRight :size="14" :stroke-width="2.2" />
      </span>
    </div>

    <div class="post-meta">
      <div class="post-title-line">
        <ForumFeaturedBadge
          v-if="post.isFeatured"
          size="xs"
          :featured-at="post.featuredAt"
        />
        <h3 class="post-title" :title="post.title">{{ post.title }}</h3>
      </div>
      <div class="post-foot">
        <span class="post-author" :title="post.authorName">
          <img
            class="author-avatar"
            :src="avatarUrl || defaultAvatarUrl"
            alt=""
            loading="lazy"
            decoding="async"
            referrerpolicy="no-referrer"
            @error="avatarFailed = true"
          />
          <span class="author-name">{{ post.authorName }}</span>
          <UserTitleBadge v-if="post.authorTitle" :title="post.authorTitle" size="xs" />
        </span>
        <time class="post-time type-mono" :datetime="post.createdAt">{{ compactTime }}</time>
      </div>
    </div>
  </article>
</template>

<style scoped lang="scss">
.post-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
  cursor: pointer;
  outline: none;

  &:hover .post-cover,
  &:focus-visible .post-cover {
    --cover-border-color: transparent;

    &::after {
      --bracket-len: var(--bracket-size);
    }
  }

  &:hover .post-cover img,
  &:hover .cover-base {
    transform: scale(1.04);
  }

  &:hover .hover-fab,
  &:focus-visible .hover-fab {
    opacity: 1;
    transform: translateY(0) scale(1);
  }

  &:hover .post-title,
  &:focus-visible .post-title {
    color: var(--ds-brand);
  }

  // 精华帖卡片（方案 A · 星环铭牌）：常驻贴合圆角的星金对角流光并在悬停延展，绝不遮挡封面角标与悬浮钮。
  &.is-featured {
    .post-cover {
      --cover-border-color: var(--ds-featured-border);
      --bracket-color: var(--ds-featured-accent);
      --bracket-size: 18px;

      &::after {
        --bracket-len: 10px;
      }
    }

    &:hover .post-cover,
    &:focus-visible .post-cover {
      --cover-border-color: transparent;

      &::after {
        --bracket-len: var(--bracket-size);
      }
    }
  }
}

.post-cover {
  --cover-border-color: var(--ds-border-subtle);
  position: relative;
  aspect-ratio: 16 / 9;
  border-radius: 4px;
  overflow: hidden;
  background: var(--ds-bg-panel);

  // 说明：封面容器需要 overflow: hidden 裁剪缩放图片，改用 ::before 内描边使 ::after 圆角流光与卡片外缘精确重合，避免双层叠框与悬停内缩。
  &::before {
    content: '';
    position: absolute;
    inset: 0;
    z-index: 3;
    border-radius: inherit;
    box-shadow: inset 0 0 0 1px var(--cover-border-color);
    pointer-events: none;
    transition: box-shadow 160ms ease;
  }

  &::after {
    z-index: 4;
  }

  img {
    position: relative;
    z-index: 0;
    display: block;
    width: 100%;
    height: 100%;
    object-fit: cover;
    opacity: 0;
    transition:
      opacity 220ms ease-out,
      transform 360ms cubic-bezier(0.22, 1, 0.36, 1);

    &.is-loaded {
      opacity: 1;
    }
  }
}

// 统一默认封面与下载中占位底图：昼夜压印戴森环，仅在加载期叠加柔和扫光，无封面或失败时静默静止无闪烁。
.cover-base {
  position: absolute;
  inset: 0;
  z-index: 0;
  overflow: hidden;
  background-color: var(--ds-bg-panel);
  background-image: url('../../assets/images/community/card-loading-light.webp');
  background-size: cover;
  background-position: center;
  background-repeat: no-repeat;
  transition: transform 360ms cubic-bezier(0.22, 1, 0.36, 1);

  &::after {
    content: '';
    position: absolute;
    inset: 0 -40%;
    opacity: 0;
    transform: translateX(-100%);
    background: linear-gradient(
      105deg,
      transparent 28%,
      rgb(255 255 255 / 0.32) 50%,
      transparent 72%
    );
    pointer-events: none;
    transition: opacity 180ms ease;
  }

  &.is-loading::after {
    opacity: 1;
    animation: post-cover-loading-sheen 2.1s cubic-bezier(0.4, 0, 0.2, 1) infinite;
  }
}

:root[data-theme='dark'] .cover-base {
  background-color: #080e1a;
  background-image: url('../../assets/images/community/card-loading-dark.webp');

  &::after {
    background: linear-gradient(
      105deg,
      transparent 28%,
      rgb(168 214 255 / 0.085) 50%,
      transparent 72%
    );
  }
}

@keyframes post-cover-loading-sheen {
  100% {
    transform: translateX(100%);
  }
}

.ds-page-animations-off .cover-base {
  transition: none;
  transform: none;
}

.ds-page-animations-off .cover-base::after {
  display: none;
  animation: none;
}

.cover-grad {
  position: absolute;
  inset: auto 0 0 0;
  z-index: 1;
  height: 48%;
  background: linear-gradient(to top, rgb(4 8 18 / 0.78), transparent);
  pointer-events: none;
}

.post-cover.is-fallback .cover-grad {
  background: linear-gradient(to top, color-mix(in srgb, var(--ds-bg-panel) 94%, transparent), transparent);
}

.res-chips {
  position: absolute;
  top: 7px;
  left: 7px;
  z-index: 2;
  display: flex;
  flex-wrap: nowrap;
  gap: 4px;
  max-width: calc(100% - 76px);
  overflow: hidden;
}

.res-chip {
  flex-shrink: 0;
  white-space: nowrap;
  padding: 2px 6px;
  border-radius: 3px;
  font-size: 10px;
  font-weight: 700;
  line-height: 1.3;
  background: rgb(5 10 22 / 0.82);
  border: 1px solid rgb(255 255 255 / 0.22);
  color: #eef2ff;

  &.is-blueprint {
    border-color: rgb(62 224 176 / 0.62);
    color: #8af5d5;
  }

  &.is-save {
    border-color: rgb(106 168 255 / 0.62);
    color: #b5d4ff;
  }

  &.is-mod {
    border-color: rgb(255 193 90 / 0.62);
    color: #ffe0a3;
  }
}

.reply-pill {
  position: absolute;
  top: 7px;
  right: 7px;
  z-index: 2;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  white-space: nowrap;
  padding: 2px 6px;
  border-radius: 3px;
  font-size: 10.5px;
  font-weight: 600;
  background: rgb(5 10 22 / 0.68);
  color: rgb(241 245 249 / 0.94);
}

.post-cover.is-fallback .reply-pill {
  background: var(--ds-hover-bg);
  border: 1px solid var(--ds-border-subtle);
  color: var(--ds-text-secondary);
}

.cat-badge {
  position: absolute;
  left: 8px;
  bottom: 7px;
  z-index: 2;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: calc(100% - 46px);
  font-size: 10.5px;
  font-weight: 600;
  color: rgb(241 245 249 / 0.92);

  span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

.post-cover.is-fallback .cat-badge {
  color: var(--ds-text-secondary);
}

.cat-bar {
  display: inline-block;
  width: 2px;
  height: 10px;
  border-radius: 1px;
  flex-shrink: 0;

  &.tone-brand { background: var(--ds-brand); }
  &.tone-emerald { background: var(--ds-res-on); }
  &.tone-gold { background: var(--ds-folder-accent); }
  &.tone-muted { background: var(--ds-text-muted); }
}

.hover-fab {
  position: absolute;
  right: 8px;
  bottom: 8px;
  z-index: 2;
  width: 26px;
  height: 26px;
  border-radius: 50%;
  background: var(--ds-brand);
  color: var(--ds-brand-contrast-text);
  display: grid;
  place-items: center;
  box-shadow: 0 4px 12px rgb(0 0 0 / 0.28);
  opacity: 0;
  transform: translateY(5px) scale(0.92);
  transition: opacity 180ms ease, transform 220ms cubic-bezier(0.22, 1, 0.36, 1);
}

.post-meta {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
  padding: 0 2px;
}

.post-title-line {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.post-title {
  flex: 1;
  min-width: 0;
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  line-height: 1.42;
  color: var(--ds-text-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  transition: color 140ms ease;
}

.post-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-width: 0;
  padding-top: 2px;
  font-size: 11px;
  color: var(--ds-text-muted);
}

.post-author {
  flex: 1;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.author-avatar {
  width: 17px;
  height: 17px;
  border-radius: 50%;
  flex: 0 0 17px;
  object-fit: cover;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
}

.author-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.post-time {
  flex-shrink: 0;
  white-space: nowrap;
  font-size: 10.5px;
}

@media (prefers-reduced-motion: reduce) {
  .post-cover img,
  .cover-base,
  .hover-fab {
    transition: none;
    transform: none;
  }

  .cover-base::after {
    display: none;
    animation: none;
  }
}
</style>
