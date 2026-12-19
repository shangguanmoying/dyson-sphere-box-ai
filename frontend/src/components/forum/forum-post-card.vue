<script setup lang="ts">
import {MessageSquare} from '@lucide/vue'
import {computed, nextTick, onActivated, onMounted, ref, watch} from 'vue'
import ForumFeaturedBadge from './forum-featured-badge.vue'
import ForumShareCopyButton from './forum-share-copy-button.vue'
import {defaultAvatarUrl, resolveAvatarUrl} from '../../pages/services/account'
import {buildForumMediaUrl} from '../../services/forum'
import type {ForumPostSummary} from '../../types/forum'
import {
  communityCategoryToneClass,
  formatCompactPostTime,
} from '../../utils/community'

// =============== 论坛广场通透网格帖子卡 ===============
// 说明：采用「上 16:9 封面画幅 + 下方画布直排排版」的无外框画廊结构，去除多余套框与贴纸胶囊。
// 交互：整卡点击或回车/空格打开帖子详情；点击底部作者区独立打开作者主页并阻断冒泡。
// 边界：底层常驻昼夜哑光压印底图（card-loading-*.webp），加载中仅开启扫光，无封面或加载失败时
//       静默停留在同一静态底图，杜绝换图闪烁；紧凑宽度下将宽幅称号徽章收进悬停提示以保障昵称可读。

const props = defineProps<{
  readonly post: ForumPostSummary
  readonly serverAddress: string
  readonly serverAddressReady: boolean
}>()

const emit = defineEmits<{
  (event: 'open', postId: number): void
  (event: 'open-author', authorId: number): void
}>()

// =============== 封面加载、缓存同步与激活重试 ===============
const coverFailed = ref(false)
const coverLoaded = ref(false)
const coverAttempt = ref(0)
const coverImgRef = ref<HTMLImageElement | null>(null)
const avatarFailed = ref(false)

const rawCoverUrl = computed(() => (
  props.post.coverResourceId ? buildForumMediaUrl(props.post.coverResourceId) : ''
))

function syncCachedCoverState(): void {
  const img = coverImgRef.value
  if (img && img.complete && img.naturalWidth > 0) {
    coverLoaded.value = true
  }
}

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

watch(coverImgRef, () => {
  syncCachedCoverState()
})

watch(rawCoverUrl, () => {
  coverFailed.value = false
  coverLoaded.value = false
  coverAttempt.value = 0
  void nextTick(syncCachedCoverState)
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
  !avatarFailed.value
    ? resolveAvatarUrl(props.post.authorAvatar, props.serverAddress, props.serverAddressReady) || defaultAvatarUrl
    : defaultAvatarUrl
))

// =============== 展示文案与精简元信息 ===============
const categoryName = computed(() => props.post.category?.name || '未分类')
const categoryTone = computed(() => communityCategoryToneClass(props.post.category))
const compactTime = computed(() => formatCompactPostTime(props.post.createdAt))

const fullDateTime = computed(() => {
  const raw = props.post.createdAt
  if (!raw) return '—'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return raw
  return date.toLocaleString('zh-CN', {
    hour12: false,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
})

const resourceHintLabel = computed(() => {
  const labels: string[] = []
  for (const kind of props.post.resourceTypes ?? []) {
    if (kind === 'blueprint' && !labels.includes('蓝图')) labels.push('蓝图')
    else if (kind === 'save' && !labels.includes('存档')) labels.push('存档')
    else if (kind === 'mod' && !labels.includes('模组')) labels.push('模组')
  }
  return labels.length > 0 ? labels.join('/') : ''
})

const authorTooltip = computed(() => (
  props.post.authorTitle?.name
    ? `${props.post.authorName} · ${props.post.authorTitle.name}`
    : props.post.authorName
))

// =============== 卡片交互事件 ===============
function handleOpenPost(): void {
  emit('open', props.post.id)
}

function handleOpenAuthor(): void {
  if (props.post.authorId > 0) {
    emit('open-author', props.post.authorId)
  }
}
</script>

<template>
  <!-- ~ 论坛广场无外框画廊卡片 -->
  <!-- * 说明：16:9 封面独立成帧（无多余边框胶囊），下方直排 2 行可读标题与单行作者/时间，兼顾扫描效率与画幅呼吸感 -->
  <!-- * 交互：整卡点击或键盘回车/空格进入详情；点击作者署名直达作者主页 -->
  <!-- * 依赖：ForumPostSummary、ForumFeaturedBadge、压印戴森环底图与媒体/头像解析工具 -->
  <!-- * 边界：加载态与无封面默认态共用同一底图（加载期仅叠加扫光），确保零换图闪烁 -->
  <article
    class="forum-gallery-card"
    :class="{'is-featured': Boolean(post.isFeatured)}"
    role="button"
    tabindex="0"
    :aria-label="`${post.isFeatured ? '精华帖，' : ''}${post.title}，${categoryName}，${post.replyCount} 条回复`"
    @click="handleOpenPost"
    @keydown.enter.prevent="handleOpenPost"
    @keydown.space.prevent="handleOpenPost"
  >
    <div
      class="card-cover ds-bracket-hover"
      :class="{'is-soft-surface': !hasVisibleCover}"
    >
      <div
        class="cover-base"
        :class="{'is-loading': isCoverLoading}"
        aria-hidden="true"
      />
      <img
        v-if="coverUrl"
        :key="coverRenderKey"
        ref="coverImgRef"
        class="cover-img"
        :class="{'is-loaded': coverLoaded}"
        :src="coverUrl"
        :alt="post.title"
        loading="lazy"
        decoding="async"
        @load="coverLoaded = true"
        @error="coverFailed = true"
      />

      <div class="cover-veil" aria-hidden="true" />

      <div class="cover-caption">
        <span class="cover-meta-left" :title="resourceHintLabel ? `${categoryName} · 含${resourceHintLabel}` : categoryName">
          <i class="cat-bar-mark" :class="categoryTone" aria-hidden="true" />
          <span class="cover-cat-name">{{ categoryName }}</span>
          <span v-if="resourceHintLabel" class="cover-res-hint">· {{ resourceHintLabel }}</span>
        </span>

        <span
          class="cover-reply-stat"
          :class="{'is-zero': !post.replyCount}"
          :aria-label="`${post.replyCount} 条回复`"
          :title="`${post.replyCount} 条回复`"
        >
          <MessageSquare :size="11" :stroke-width="1.9" aria-hidden="true" />
          <span class="type-display">{{ post.replyCount }}</span>
        </span>
      </div>
    </div>

    <div class="card-body">
      <h2 class="card-title" :title="post.title">
        <ForumFeaturedBadge
          v-if="post.isFeatured"
          class="title-featured-badge"
          size="xs"
          :featured-at="post.featuredAt"
        />
        <span>{{ post.title }}</span>
      </h2>

      <div class="card-foot">
        <button
          type="button"
          class="card-author"
          :title="authorTooltip"
          @click.stop="handleOpenAuthor"
          @keydown.enter.stop
          @keydown.space.stop
        >
          <img
            class="card-author-avatar"
            :src="avatarUrl"
            alt=""
            loading="lazy"
            @error="avatarFailed = true"
          />
          <span class="card-author-name">{{ post.authorName }}</span>
        </button>

        <time class="card-time type-mono" :datetime="post.createdAt" :title="fullDateTime">
          {{ compactTime }}
        </time>
        <!-- ~ 广场公开帖一键复制分享 -->
        <ForumShareCopyButton :key="post.id" :post-id="post.id" />
      </div>
    </div>
  </article>
</template>

<style scoped lang="scss">
// =============== 无外框通透卡片容器 ===============
.forum-gallery-card {
  display: flex;
  flex-direction: column;
  gap: 9px;
  width: 100%;
  min-width: 0;
  text-align: left;
  cursor: pointer;
  outline: none;

  &:hover .card-cover,
  &:focus-visible .card-cover {
    --cover-border-color: transparent;

    &::after {
      --bracket-len: var(--bracket-size);
    }
  }

  &:hover .cover-img,
  &:hover .cover-base {
    transform: scale(1.035);
  }

  &:hover .card-title,
  &:focus-visible .card-title {
    color: var(--ds-brand);
  }

  // 精华帖：沿用全站星环铭牌体系，封面常驻克制星金对角流光并在悬停延展。
  &.is-featured {
    .card-cover {
      --cover-border-color: var(--ds-featured-border);
      --bracket-color: var(--ds-featured-accent);
      --bracket-size: 18px;

      &::after {
        --bracket-len: 10px;
      }
    }

    .card-cover:not(.is-soft-surface) .cover-reply-stat:not(.is-zero) {
      color: #ffe3a6;
    }

    .card-cover.is-soft-surface .cover-reply-stat:not(.is-zero) {
      color: var(--ds-featured-text);
    }

    &:hover .card-cover,
    &:focus-visible .card-cover {
      --cover-border-color: transparent;

      &::after {
        --bracket-len: var(--bracket-size);
      }
    }
  }
}

// =============== 16:9 独立封面画幅 ===============
.card-cover {
  --cover-border-color: var(--ds-border-subtle);
  position: relative;
  aspect-ratio: 16 / 9;
  width: 100%;
  overflow: hidden;
  border-radius: 4px;
  background: var(--ds-bg-panel);

  // 说明：封面容器需 overflow: hidden 裁剪微缩放画面，改用 ::before 内描边使 ::after 括角与外圆角完全贴合。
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
}

// 统一默认封面与加载占位底图：昼夜压印戴森环，仅在加载中启用柔光扫掠，无封面或失败时静默静止无闪烁。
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
  transition: transform 320ms cubic-bezier(0.22, 1, 0.36, 1);

  &::after {
    content: '';
    position: absolute;
    inset: 0 -40%;
    opacity: 0;
    transform: translateX(-100%);
    background: linear-gradient(
      105deg,
      transparent 28%,
      rgb(255 255 255 / 0.34) 50%,
      transparent 72%
    );
    pointer-events: none;
    transition: opacity 180ms ease;
  }

  &.is-loading::after {
    opacity: 1;
    animation: forum-cover-sheen 2.1s cubic-bezier(0.4, 0, 0.2, 1) infinite;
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

@keyframes forum-cover-sheen {
  100% {
    transform: translateX(100%);
  }
}

.cover-img {
  position: relative;
  z-index: 1;
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
  opacity: 0;
  transition:
    opacity 220ms ease-out,
    transform 320ms cubic-bezier(0.22, 1, 0.36, 1);

  &.is-loaded {
    opacity: 1;
  }
}

// 底部柔光渐隐与去胶囊化纯文字角标
.cover-veil {
  position: absolute;
  inset: auto 0 0 0;
  z-index: 1;
  height: 44px;
  background: linear-gradient(
    to top,
    rgb(4 8 18 / 0.72) 0%,
    rgb(4 8 18 / 0.28) 54%,
    transparent 100%
  );
  pointer-events: none;
}

.card-cover.is-soft-surface .cover-veil {
  height: 36px;
  background: linear-gradient(
    to top,
    color-mix(in srgb, var(--ds-bg-panel) 84%, transparent) 0%,
    transparent 100%
  );
}

.cover-caption {
  position: absolute;
  inset: auto 9px 7px 9px;
  z-index: 2;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  pointer-events: none;
  color: rgb(245 247 255 / 0.94);
  text-shadow: 0 1px 2px rgb(0 0 0 / 0.5);
  transition: color 180ms ease;
}

.card-cover.is-soft-surface .cover-caption {
  color: var(--ds-text-secondary);
  text-shadow: none;
}

.cover-meta-left {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  font-size: 11px;
  font-weight: 500;
  line-height: 1.2;
}

.cover-cat-name {
  flex-shrink: 0;
  font-weight: 600;
}

.cover-res-hint {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 10.5px;
  opacity: 0.84;
}

.cat-bar-mark {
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

// 日间模式下 --ds-brand 为深炭色，落在实际封面暗色渐隐层上会不可见，改用柔和浅银以保证清晰辨识。
.card-cover:not(.is-soft-surface) .cat-bar-mark.tone-brand {
  background: rgb(245 247 255 / 0.84);
}

:root[data-theme='dark'] .card-cover:not(.is-soft-surface) .cat-bar-mark.tone-brand {
  background: var(--ds-brand);
}

.cover-reply-stat {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
  font-size: 11.5px;
  font-weight: 600;
  line-height: 1;

  &.is-zero {
    opacity: 0.68;
    font-weight: 500;
  }
}

// =============== 下方画布直排信息区 ===============
.card-body {
  display: flex;
  flex: 1;
  flex-direction: column;
  justify-content: space-between;
  gap: 6px;
  min-width: 0;
  padding: 0 2px;
}

.card-title {
  margin: 0;
  font-size: 13.5px;
  font-weight: 600;
  line-height: 1.46;
  color: var(--ds-text-primary);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  transition: color 140ms ease;
}

.title-featured-badge {
  margin-right: 5px;
  transform: translateY(-1px);
}

.card-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-width: 0;
}

.card-author {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  max-width: 100%;
  padding: 1px 4px 1px 0;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 11.5px;
  line-height: 1.2;
  cursor: pointer;
  transition: color 140ms ease;

  &:hover,
  &:focus-visible {
    color: var(--ds-brand);
    outline: none;
  }
}

.card-author-avatar {
  width: 16px;
  height: 16px;
  border-radius: 4px;
  object-fit: cover;
  flex-shrink: 0;
  background: var(--ds-bg-panel);
}

.card-author-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.card-time {
  flex-shrink: 0;
  font-size: 11px;
  line-height: 1.2;
  color: var(--ds-text-muted);
  white-space: nowrap;
}

.ds-page-animations-off .cover-img,
.ds-page-animations-off .cover-base {
  transition: none;
  transform: none;
}

.ds-page-animations-off .cover-base::after {
  display: none;
  animation: none;
}

@media (prefers-reduced-motion: reduce) {
  .cover-img,
  .cover-base {
    transition: none;
    transform: none;
  }

  .cover-base::after {
    display: none;
    animation: none;
  }
}
</style>
