<script setup lang="ts">
import {Calendar, ChevronRight, UserRound} from '@lucide/vue'
import {computed, ref, watch} from 'vue'
import UserTitleBadge from '../common/user-title-badge.vue'
import {defaultAvatarUrl, resolveAvatarUrl} from '../../pages/services/account'
import {serverAddressReady, serverEffectiveAddress} from '../../pages/services/server'
import {forumRepository, useForumAuthor} from '../../services/forum-repository'
import {useForumAuthorCover} from '../../composables/forum/useForumAuthorCover'
import type {ForumPostDetail} from '../../types/forum'

// =============== 帖子详情博主资料卡（双栏侧栏 + 窄屏文末横向卡） ===============
// 说明：订阅论坛仓库的博主资料与近期帖子，按 variant 渲染桌面侧栏竖卡或窄屏文末紧凑横卡。
// 交互：点击头像、名称或入口按钮打开博主主页；点击近期帖子直接切换阅读。
// 边界：在 compact 模式下，未关联账号档案的示例/历史帖不重复渲染冗余占位卡，避免与篇首作者行和阅读统计信息重复。

export type DetailAuthorCardVariant = 'sidebar' | 'compact'

const props = withDefaults(
  defineProps<{
    readonly post: ForumPostDetail
    readonly isOwnPost: boolean
    readonly wordCount: number
    readonly repliesTotal: number
    readonly totalResourceCount: number
    readonly variant?: DetailAuthorCardVariant
  }>(),
  {
    variant: 'sidebar',
  },
)

const emit = defineEmits<{
  (event: 'open-author', authorId: number): void
  (event: 'open-post', postId: number): void
}>()

const {profile: authorProfile, loading: authorProfileLoading} = useForumAuthor(() => props.post.authorId)
// 复用作者主页首屏查询，两种博主卡也共用同一份结果。
const recent = forumRepository.posts.use(() => props.post.authorId > 0
  ? [0, props.post.authorId, '', false, 'latest', 1, 20] : undefined)
const authorRecentPosts = computed(() => recent.data.value?.list ?? [])
const displayName = computed(() => authorProfile.value?.nickName?.trim() || props.post.authorName || '戴森球玩家')
const effectiveAuthorTitle = computed(() => authorProfile.value
  ? authorProfile.value.equippedTitle : props.post.authorTitle)
const {coverUrl: resolvedBanner, onError: handleBannerError} = useForumAuthorCover(
  () => props.post.authorId,
  () => authorProfile.value?.banner,
  () => effectiveAuthorTitle.value?.coverImage,
)

const avatarFailed = ref(false)
const avatarSource = computed(() => authorProfile.value?.avatar ?? props.post.authorAvatar ?? '')
watch(avatarSource, () => { avatarFailed.value = false })
const resolvedAvatar = computed(() => avatarFailed.value ? defaultAvatarUrl
  : resolveAvatarUrl(avatarSource.value, serverEffectiveAddress.value, serverAddressReady.value) || defaultAvatarUrl)

const joinDateLabel = computed(() => {
  const raw = authorProfile.value?.joinedAt
  if (!raw) return ''
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return ''
  return `${date.getFullYear()} 年 ${date.getMonth() + 1} 月加入`
})

const hasAuthorProfile = computed(() => props.post.authorId > 0)

const otherPosts = computed(() => (
  authorRecentPosts.value.filter((item) => item.id !== props.post.id).slice(0, 3)
))

// 窄屏文末横向卡仅在存在可访问博主档案时展示，避免对无主页的示例帖重复展示篇首已有的统计数字。
const shouldRender = computed(() => (
  props.variant === 'sidebar' || hasAuthorProfile.value
))
</script>

<template>
  <!-- ~ 博主资料卡 -->
  <!-- * 说明：宽屏侧栏以竖向名片呈现横幅、头像、创作统计与近期帖子；窄屏文末以紧凑横条呈现关于作者与延伸阅读 -->
  <!-- * 交互：点击头像、名称或主页按钮跳转作者主页；点击近期帖子直接切换阅读 -->
  <!-- * 依赖：ForumPostDetail 与论坛仓库 -->
  <!-- * 边界：窄屏下未绑定账号档案的帖子不渲染冗余占位；档案加载期间保持固定高度骨架不抖动 -->
  <section
    v-if="shouldRender"
    class="author-profile-card"
    :class="[`is-${variant}`]"
    aria-label="博主信息"
  >
    <!-- 宽屏竖向名片 -->
    <template v-if="variant === 'sidebar'">
      <div class="author-card-banner" :class="{'has-image': Boolean(resolvedBanner)}">
        <img
          v-if="resolvedBanner"
          :key="resolvedBanner"
          :src="resolvedBanner"
          alt=""
          loading="lazy"
          @error="handleBannerError"
        />
        <div v-if="resolvedBanner" class="banner-scrim" aria-hidden="true" />
      </div>

      <div class="author-card-body">
        <div class="author-card-identity">
          <button
            v-if="hasAuthorProfile"
            type="button"
            class="author-avatar-btn"
            :title="`查看 ${displayName} 的主页`"
            :aria-label="`查看 ${displayName} 的主页`"
            @click="emit('open-author', post.authorId)"
          >
            <img :src="resolvedAvatar" :alt="displayName" @error="avatarFailed = true" />
          </button>
          <div v-else class="author-avatar-static">
            <img :src="resolvedAvatar" :alt="displayName" @error="avatarFailed = true" />
          </div>

          <div class="author-identity-text">
            <div class="author-name-line">
              <button
                v-if="hasAuthorProfile"
                type="button"
                class="author-name-btn"
                :title="displayName"
                @click="emit('open-author', post.authorId)"
              >
                {{ displayName }}
              </button>
              <span v-else class="author-name-static" :title="displayName">{{ displayName }}</span>
              <UserTitleBadge v-if="effectiveAuthorTitle" :title="effectiveAuthorTitle" size="xs" />
              <span v-if="isOwnPost" class="author-self-tag">本人</span>
            </div>
            <div class="author-sub-line">
              <span
                v-if="authorProfileLoading && !authorProfile && hasAuthorProfile"
                class="author-sub-skel ds-skel ds-skel-soft"
                aria-hidden="true"
              />
              <template v-else-if="joinDateLabel">
                <Calendar :size="11.5" aria-hidden="true" />
                <span>{{ joinDateLabel }}</span>
              </template>
              <template v-else>
                <span>{{ hasAuthorProfile ? '社区创作者' : '社区作者' }}</span>
              </template>
            </div>
          </div>
        </div>

        <template v-if="hasAuthorProfile">
          <div class="author-stats-grid" aria-label="博主创作统计">
            <div class="stat-cell">
              <span v-if="authorProfileLoading && !authorProfile" class="stat-value-skel ds-skel ds-skel-strong" aria-hidden="true" />
              <strong v-else class="stat-value type-display">{{ authorProfile ? authorProfile.stats.postCount : '—' }}</strong>
              <span class="stat-label">帖子</span>
            </div>
            <div class="stat-cell">
              <span v-if="authorProfileLoading && !authorProfile" class="stat-value-skel ds-skel ds-skel-strong" aria-hidden="true" />
              <strong v-else class="stat-value type-display">{{ authorProfile ? authorProfile.stats.replyCount : '—' }}</strong>
              <span class="stat-label">回复</span>
            </div>
            <div class="stat-cell">
              <span v-if="authorProfileLoading && !authorProfile" class="stat-value-skel ds-skel ds-skel-strong" aria-hidden="true" />
              <strong v-else class="stat-value type-display">{{ authorProfile ? authorProfile.stats.resourceCount : '—' }}</strong>
              <span class="stat-label">资源</span>
            </div>
          </div>

          <button
            type="button"
            class="author-home-btn"
            @click="emit('open-author', post.authorId)"
          >
            <UserRound :size="13.5" aria-hidden="true" />
            <span>{{ isOwnPost ? '进入我的主页' : '查看博主主页' }}</span>
            <ChevronRight :size="13.5" class="btn-arrow" aria-hidden="true" />
          </button>
        </template>

        <div v-else class="author-stats-grid is-post-fallback" aria-label="本帖概览">
          <div class="stat-cell">
            <strong class="stat-value type-display">{{ repliesTotal }}</strong>
            <span class="stat-label">回复</span>
          </div>
          <div class="stat-cell">
            <strong class="stat-value type-display">{{ totalResourceCount }}</strong>
            <span class="stat-label">资源</span>
          </div>
          <div class="stat-cell">
            <strong class="stat-value type-display">{{ wordCount }}</strong>
            <span class="stat-label">字数</span>
          </div>
        </div>
      </div>

      <div v-if="otherPosts.length > 0" class="author-recent-section">
        <div class="recent-head">
          <span class="recent-title">TA 的近期帖子</span>
          <button
            type="button"
            class="recent-more-btn"
            @click="emit('open-author', post.authorId)"
          >
            全部
          </button>
        </div>
        <ul class="recent-post-list">
          <li v-for="item in otherPosts" :key="item.id">
            <button
              type="button"
              class="recent-post-link"
              :title="item.title"
              @click="emit('open-post', item.id)"
            >
              <span class="recent-post-title">{{ item.title }}</span>
              <span class="recent-post-meta">
                <span>{{ item.category?.name || '讨论' }}</span>
                <span class="meta-dot" aria-hidden="true">·</span>
                <span class="type-mono">{{ item.replyCount }} 回复</span>
              </span>
            </button>
          </li>
        </ul>
      </div>
    </template>

    <!-- 窄屏文末横向关于作者卡 -->
    <template v-else>
      <div class="compact-author-row" :class="{'has-title-cover': Boolean(resolvedBanner)}">
        <div v-if="resolvedBanner" class="compact-title-backdrop" aria-hidden="true">
          <img
            :key="resolvedBanner"
            :src="resolvedBanner"
            alt=""
            loading="lazy"
            @error="handleBannerError"
          />
        </div>

        <button
          type="button"
          class="compact-avatar-btn"
          :title="`查看 ${displayName} 的主页`"
          :aria-label="`查看 ${displayName} 的主页`"
          @click="emit('open-author', post.authorId)"
        >
          <img :src="resolvedAvatar" :alt="displayName" @error="avatarFailed = true" />
        </button>

        <div class="compact-author-info">
          <div class="author-name-line">
            <button
              type="button"
              class="author-name-btn"
              :title="displayName"
              @click="emit('open-author', post.authorId)"
            >
              {{ displayName }}
            </button>
            <UserTitleBadge v-if="effectiveAuthorTitle" :title="effectiveAuthorTitle" size="xs" />
            <span v-if="isOwnPost" class="author-self-tag">本人</span>
            <span
              v-if="authorProfileLoading && !authorProfile"
              class="compact-join-skel ds-skel ds-skel-soft"
              aria-hidden="true"
            />
            <span v-else-if="joinDateLabel" class="compact-join-date">
              <Calendar :size="11" aria-hidden="true" />
              <span>{{ joinDateLabel }}</span>
            </span>
          </div>

          <div class="compact-stats-line" aria-label="博主创作统计">
            <template v-if="authorProfileLoading && !authorProfile">
              <span class="compact-stat-item" aria-hidden="true">
                <span class="compact-stat-skel ds-skel ds-skel-strong ds-skel-inline" />
                <span>帖子</span>
              </span>
              <span class="meta-dot" aria-hidden="true">·</span>
              <span class="compact-stat-item" aria-hidden="true">
                <span class="compact-stat-skel ds-skel ds-skel-strong ds-skel-inline" />
                <span>回复</span>
              </span>
              <span class="meta-dot" aria-hidden="true">·</span>
              <span class="compact-stat-item" aria-hidden="true">
                <span class="compact-stat-skel ds-skel ds-skel-strong ds-skel-inline" />
                <span>资源</span>
              </span>
            </template>
            <template v-else>
              <span class="compact-stat-item">
                <strong class="type-display">{{ authorProfile ? authorProfile.stats.postCount : '—' }}</strong>
                <span>帖子</span>
              </span>
              <span class="meta-dot" aria-hidden="true">·</span>
              <span class="compact-stat-item">
                <strong class="type-display">{{ authorProfile ? authorProfile.stats.replyCount : '—' }}</strong>
                <span>回复</span>
              </span>
              <span class="meta-dot" aria-hidden="true">·</span>
              <span class="compact-stat-item">
                <strong class="type-display">{{ authorProfile ? authorProfile.stats.resourceCount : '—' }}</strong>
                <span>资源</span>
              </span>
            </template>
          </div>
        </div>

        <button
          type="button"
          class="author-home-btn is-compact"
          @click="emit('open-author', post.authorId)"
        >
          <UserRound :size="13" aria-hidden="true" />
          <span>{{ isOwnPost ? '我的主页' : '博主主页' }}</span>
          <ChevronRight :size="13" class="btn-arrow" aria-hidden="true" />
        </button>
      </div>

      <div v-if="otherPosts.length > 0" class="author-recent-section is-compact">
        <div class="recent-head">
          <span class="recent-title">TA 的近期帖子</span>
          <button
            type="button"
            class="recent-more-btn"
            @click="emit('open-author', post.authorId)"
          >
            全部
          </button>
        </div>
        <ul class="recent-post-list is-compact">
          <li v-for="item in otherPosts" :key="item.id">
            <button
              type="button"
              class="recent-post-link is-compact"
              :title="item.title"
              @click="emit('open-post', item.id)"
            >
              <span class="recent-post-title is-single-line">{{ item.title }}</span>
              <span class="recent-post-meta is-inline">
                <span>{{ item.category?.name || '讨论' }}</span>
                <span class="meta-dot" aria-hidden="true">·</span>
                <span class="type-mono">{{ item.replyCount }} 回复</span>
              </span>
            </button>
          </li>
        </ul>
      </div>
    </template>
  </section>
</template>

<style scoped lang="scss">
.author-profile-card {
  flex-shrink: 0;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);
  overflow: hidden;
}

// =============== 宽屏竖向名片 ===============
.author-card-banner {
  position: relative;
  height: 54px;
  overflow: hidden;
  background:
    radial-gradient(ellipse 80% 120% at 85% 20%, var(--ds-active-bg), transparent 72%),
    linear-gradient(125deg, var(--ds-bg-panel) 0%, var(--ds-hover-bg) 55%, var(--ds-active-bg) 100%);
  border-bottom: 1px solid var(--ds-border-subtle);

  img {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }
}

.banner-scrim {
  position: absolute;
  inset: 0;
  background: linear-gradient(to top, rgb(8 12 20 / 0.36) 0%, transparent 65%);
  pointer-events: none;
}

.author-card-body {
  padding: 0 14px 14px;
}

.author-card-identity {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  margin-bottom: 13px;
}

.author-avatar-btn,
.author-avatar-static {
  position: relative;
  z-index: 1;
  width: 62px;
  height: 62px;
  margin-top: -20px;
  padding: 0;
  border-radius: 8px;
  border: 3px solid var(--ds-bg-panel-elevated);
  background: var(--ds-bg-panel);
  overflow: hidden;
  flex-shrink: 0;

  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }
}

.author-avatar-btn,
.compact-avatar-btn {
  cursor: pointer;
  transition: border-color 150ms ease, transform 150ms ease;

  &:hover {
    border-color: var(--ds-brand);
    transform: translateY(-1px);
  }

  &:focus-visible {
    outline: 2px solid var(--ds-brand);
    outline-offset: 2px;
  }
}

.author-identity-text {
  flex: 1;
  min-width: 0;
  padding-top: 6px;
}

.author-name-line {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  min-width: 0;
}

.author-name-btn,
.author-name-static {
  font-size: 14.5px;
  font-weight: 700;
  line-height: 1.3;
  color: var(--ds-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 100%;
}

.author-name-btn {
  border: none;
  background: transparent;
  padding: 0;
  font: inherit;
  font-size: 14.5px;
  font-weight: 700;
  line-height: 1.3;
  cursor: pointer;
  transition: color 140ms ease;

  &:hover {
    color: var(--ds-brand);
  }

  &:focus-visible {
    outline: 2px solid var(--ds-brand);
    outline-offset: 2px;
    border-radius: 2px;
  }
}

.author-self-tag {
  display: inline-flex;
  align-items: center;
  height: 18px;
  padding: 0 5px;
  border-radius: 3px;
  background: var(--ds-active-bg);
  color: var(--ds-brand);
  font-size: 11px;
  font-weight: 600;
  flex-shrink: 0;
}

.author-sub-line {
  margin-top: 3px;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11.5px;
  color: var(--ds-text-muted);
  white-space: nowrap;
}

.author-stats-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  padding: 10px 0;
  margin-bottom: 11px;
  border-top: 1px solid var(--ds-border-subtle);
  border-bottom: 1px solid var(--ds-border-subtle);

  &.is-post-fallback {
    margin-bottom: 0;
    padding-bottom: 2px;
    border-bottom: none;
  }
}

.stat-cell {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
  position: relative;

  &:not(:last-child)::after {
    content: '';
    position: absolute;
    right: 0;
    top: 4px;
    bottom: 4px;
    width: 1px;
    background: var(--ds-border-subtle);
  }
}

.stat-value {
  font-size: 16px;
  font-weight: 700;
  line-height: 1.2;
  color: var(--ds-text-primary);
  font-variant-numeric: tabular-nums;
}

.stat-value-skel {
  width: 28px;
  height: 19px;
}

.author-sub-skel {
  width: 82px;
  height: 12px;
}

.compact-join-skel {
  width: 78px;
  height: 12px;
}

.compact-stat-skel {
  width: 20px;
  height: 13px;
}

.stat-label {
  font-size: 11.5px;
  color: var(--ds-text-muted);
}

.author-home-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  width: 100%;
  height: 32px;
  padding: 0 10px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel);
  color: var(--ds-text-primary);
  font: inherit;
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
  transition: background-color 140ms ease, border-color 140ms ease, color 140ms ease;

  &.is-compact {
    width: auto;
    height: 30px;
    padding: 0 11px;
    font-size: 12px;
    flex-shrink: 0;
  }

  .btn-arrow {
    color: var(--ds-text-muted);
    transition: transform 140ms ease, color 140ms ease;
  }

  &:hover {
    border-color: var(--ds-brand);
    background: var(--ds-active-bg);
    color: var(--ds-brand);

    .btn-arrow {
      color: var(--ds-brand);
      transform: translateX(2px);
    }
  }

  &:focus-visible {
    outline: 2px solid var(--ds-brand);
    outline-offset: 2px;
  }
}

// =============== 窄屏文末横向卡 ===============
.compact-author-row {
  position: relative;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px 12px;
  padding: 14px 18px;
}

.compact-title-backdrop {
  position: absolute;
  inset: 0;
  z-index: 0;
  overflow: hidden;
  pointer-events: none;

  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    object-position: center 45%;
    display: block;
    opacity: 0.22;
    -webkit-mask-image: linear-gradient(
      90deg,
      transparent 8%,
      rgb(0 0 0 / 0.2) 34%,
      rgb(0 0 0 / 0.72) 74%,
      rgb(0 0 0 / 0.92) 100%
    );
    mask-image: linear-gradient(
      90deg,
      transparent 8%,
      rgb(0 0 0 / 0.2) 34%,
      rgb(0 0 0 / 0.72) 74%,
      rgb(0 0 0 / 0.92) 100%
    );
  }

  &::after {
    content: '';
    position: absolute;
    inset: 0;
    background: linear-gradient(90deg, var(--ds-bg-panel-elevated) 10%, transparent 56%);
  }
}

:root[data-theme='dark'] .compact-title-backdrop img {
  opacity: 0.36;
}

.compact-author-row > :not(.compact-title-backdrop) {
  position: relative;
  z-index: 1;
}

.compact-avatar-btn {
  width: 42px;
  height: 42px;
  padding: 0;
  border-radius: 5px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel);
  overflow: hidden;
  flex-shrink: 0;

  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }
}

.compact-author-info {
  flex: 1;
  min-width: 160px;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.compact-join-date {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11.5px;
  color: var(--ds-text-muted);
  white-space: nowrap;
}

.compact-stats-line {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  font-size: 12px;
  color: var(--ds-text-muted);
}

.compact-stat-item {
  display: inline-flex;
  align-items: center;
  gap: 3px;

  strong {
    font-size: 13px;
    font-weight: 700;
    color: var(--ds-text-primary);
    font-variant-numeric: tabular-nums;
  }
}

// =============== 近期帖子 ===============
.author-recent-section {
  padding: 11px 14px 12px;
  border-top: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);

  &.is-compact {
    padding: 10px 18px 12px;
  }
}

.recent-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
}

.recent-title {
  font-size: 12px;
  font-weight: 700;
  color: var(--ds-text-secondary);
}

.recent-more-btn {
  border: none;
  background: transparent;
  padding: 1px 4px;
  border-radius: 3px;
  font: inherit;
  font-size: 11.5px;
  color: var(--ds-text-muted);
  cursor: pointer;
  transition: color 140ms ease, background-color 140ms ease;

  &:hover {
    color: var(--ds-brand);
    background: var(--ds-hover-bg);
  }
}

.recent-post-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.recent-post-link {
  display: flex;
  flex-direction: column;
  gap: 3px;
  width: calc(100% + 14px);
  padding: 6px 7px;
  margin: 0 -7px;
  border: none;
  border-radius: 4px;
  background: transparent;
  text-align: left;
  font: inherit;
  cursor: pointer;
  transition: background-color 140ms ease;

  &.is-compact {
    flex-direction: row;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 5px 7px;
  }

  &:hover {
    background: var(--ds-hover-bg);

    .recent-post-title {
      color: var(--ds-brand);
    }
  }

  &:focus-visible {
    outline: 2px solid var(--ds-brand);
    outline-offset: -1px;
  }
}

.recent-post-title {
  font-size: 12.5px;
  font-weight: 500;
  line-height: 1.45;
  color: var(--ds-text-primary);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  transition: color 140ms ease;

  &.is-single-line {
    flex: 1;
    min-width: 0;
    display: block;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

.recent-post-meta {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 11px;
  color: var(--ds-text-muted);

  &.is-inline {
    flex-shrink: 0;
  }
}

.meta-dot {
  opacity: 0.55;
}

@media (prefers-reduced-motion: reduce) {
  .author-avatar-btn,
  .compact-avatar-btn,
  .author-home-btn .btn-arrow {
    transition: none;
  }
}
</style>
