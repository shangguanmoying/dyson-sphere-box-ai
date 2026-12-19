<script setup lang="ts">
import {ListTree} from '@lucide/vue'
import {computed, onBeforeUnmount, ref, watch} from 'vue'
import type {ForumRecentPostTab} from '../../composables/forum/useForumRecentPosts'
import {usePageAnimations} from '../../composables/usePageAnimations'
import type {ForumPostDetail} from '../../types/forum'
import PageTransition from '../layout/page-transition.vue'
import ForumDetailAuthorCard from './forum-detail-author-card.vue'
import ForumDetailRecentTabs from './forum-detail-recent-tabs.vue'
import ForumDetailToc, {
  type DetailResourceSummaryItem,
  type DetailSectionAnchor,
} from './forum-detail-toc.vue'
import type {DocOutlineHeading} from './forum-editor-types'

// =============== 帖子详情宽屏左侧固定栏（博主卡 + 目录导航卡 + 最近打开标签卡） ===============
// 说明：在宽屏双栏阅读模式下保持左侧粘性轨道与「最近打开」标签卡常驻可操作；仅随帖子变化的博主资料卡与文章目录卡走 Nuxt 4 风格 PageTransition（ds-page / out-in）。
// 交互：向上转发作者主页、近期帖子、标题跳转、分区锚点与最近打开标签切换/关闭事件，不自行维护页面滚动。
// 边界：切帖退场与入场衔接帧通过临时锁定顶部槽位 min-height，防止下方「最近打开」卡片在 out-in 换帧瞬间上跳。

export type {DetailResourceSummaryItem, DetailSectionAnchor}

const props = defineProps<{
  readonly post: ForumPostDetail | null
  readonly loading: boolean
  readonly isOwnPost: boolean
  readonly isPrivate: boolean
  readonly headings: DocOutlineHeading[]
  readonly activeAnchorId: string
  readonly readingProgress: number
  readonly isScrollable: boolean
  readonly wordCount: number
  readonly repliesTotal: number
  readonly resourceSummary: DetailResourceSummaryItem[]
  readonly recentTabs: readonly ForumRecentPostTab[]
  readonly activePostId: number
}>()

const emit = defineEmits<{
  (event: 'open-author', authorId: number): void
  (event: 'open-post', postId: number): void
  (event: 'jump-heading', heading: DocOutlineHeading): void
  (event: 'jump-section', section: DetailSectionAnchor): void
  (event: 'select-recent-tab', tab: ForumRecentPostTab): void
  (event: 'close-recent-tab', postId: number): void
  (event: 'close-other-recent-tabs'): void
}>()

const detailTocSkeletonRows = [
  {depth: 0, width: '74%'},
  {depth: 1, width: '62%'},
  {depth: 1, width: '70%'},
  {depth: 0, width: '58%'},
  {depth: 1, width: '66%'},
] as const

const totalResourceCount = computed(() => (
  props.resourceSummary.reduce((sum, item) => sum + item.count, 0)
))

// =============== 切帖过渡纵向防抖锁定 ===============
// 说明：out-in 过渡在旧帖退场到新帖入场及目录/近期帖异步落稳期间存在高度差；切帖前短暂锁定上方区域高度，待新帖入场过渡结束后释放，避免底部「最近打开」卡片短促上跳。
const {pageAnimationsEnabled} = usePageAnimations()
const postSlotRef = ref<HTMLElement | null>(null)
const postGroupRef = ref<HTMLElement | null>(null)
const lockedSlotHeight = ref<number | null>(null)
let releaseHeightCleanup: (() => void) | null = null

function clearReleaseHeightWatcher(): void {
  if (releaseHeightCleanup) {
    releaseHeightCleanup()
    releaseHeightCleanup = null
  }
}

watch(
  () => props.activePostId,
  (nextId, prevId) => {
    if (!nextId || !prevId || nextId === prevId || !pageAnimationsEnabled.value) return
    clearReleaseHeightWatcher()
    const height = postSlotRef.value?.getBoundingClientRect().height ?? 0
    if (height > 0) {
      lockedSlotHeight.value = Math.ceil(height)
    }
  },
)

watch(
  postGroupRef,
  (groupEl) => {
    if (!groupEl || groupEl.closest('[inert]') || lockedSlotHeight.value === null) return
    clearReleaseHeightWatcher()
    let released = false
    const release = () => {
      if (released) return
      released = true
      clearReleaseHeightWatcher()
      lockedSlotHeight.value = null
    }
    const handleTransitionEnd = (event: TransitionEvent) => {
      if (event.target === groupEl && event.propertyName === 'opacity') {
        release()
      }
    }
    groupEl.addEventListener('transitionend', handleTransitionEnd)
    const timer = window.setTimeout(release, 480)
    releaseHeightCleanup = () => {
      groupEl.removeEventListener('transitionend', handleTransitionEnd)
      window.clearTimeout(timer)
    }
  },
  {flush: 'post'},
)

watch(pageAnimationsEnabled, (enabled) => {
  if (!enabled) {
    clearReleaseHeightWatcher()
    lockedSlotHeight.value = null
  }
})

onBeforeUnmount(() => {
  clearReleaseHeightWatcher()
})

const postSlotStyle = computed(() => (
  lockedSlotHeight.value !== null ? {minHeight: `${lockedSlotHeight.value}px`} : undefined
))
</script>

<template>
  <!-- ~ 帖子详情宽屏左侧固定栏 -->
  <!-- * 说明：博主名片与文章目录卡按 activePostId 走 PageTransition，底部「最近打开」标签卡常驻可操作 -->
  <!-- * 交互：转发作者跳转、近期帖子切换、目录定位与浏览器标签页风格的最近记录切换/关闭事件 -->
  <!-- * 依赖：PageTransition、ForumDetailAuthorCard、ForumDetailToc 与 ForumDetailRecentTabs -->
  <!-- * 边界：仅在双栏宽屏下展示；加载失败无正文时仍保留底部最近打开标签便于直接切换 -->
  <aside class="detail-sidebar" aria-label="作者信息、文章目录与最近打开">
    <div ref="postSlotRef" class="detail-sidebar-post-slot" :style="postSlotStyle">
      <PageTransition>
        <div :key="activePostId" ref="postGroupRef" class="detail-sidebar-post-group">
          <template v-if="post">
            <ForumDetailAuthorCard
              variant="sidebar"
              :post="post"
              :is-own-post="isOwnPost"
              :word-count="wordCount"
              :replies-total="repliesTotal"
              :total-resource-count="totalResourceCount"
              @open-author="emit('open-author', $event)"
              @open-post="emit('open-post', $event)"
            />

            <ForumDetailToc
              variant="sidebar"
              :post-id="post.id"
              :is-private="isPrivate"
              :headings="headings"
              :active-anchor-id="activeAnchorId"
              :reading-progress="readingProgress"
              :is-scrollable="isScrollable"
              :replies-total="repliesTotal"
              :resource-summary="resourceSummary"
              @jump-heading="emit('jump-heading', $event)"
              @jump-section="emit('jump-section', $event)"
            />
          </template>

          <template v-else-if="loading">
            <section class="skeleton-panel" aria-hidden="true">
              <div class="skel-author-banner">
                <span class="skel-fill ds-skel ds-skel-soft" />
              </div>
              <div class="skel-author-body">
                <div class="skel-author-identity">
                  <span class="skel-author-avatar ds-skel" />
                  <div class="skel-author-id-text">
                    <span class="ds-skel ds-skel-strong" style="width: 96px; height: 15px;" />
                    <span class="ds-skel ds-skel-soft" style="width: 82px; height: 11px; margin-top: 6px;" />
                  </div>
                </div>
                <div class="skel-author-stats">
                  <div class="skel-stat-cell">
                    <span class="ds-skel ds-skel-strong" style="width: 26px; height: 16px;" />
                    <span class="skel-stat-label">帖子</span>
                  </div>
                  <div class="skel-stat-cell">
                    <span class="ds-skel ds-skel-strong" style="width: 26px; height: 16px;" />
                    <span class="skel-stat-label">回复</span>
                  </div>
                  <div class="skel-stat-cell">
                    <span class="ds-skel ds-skel-strong" style="width: 26px; height: 16px;" />
                    <span class="skel-stat-label">资源</span>
                  </div>
                </div>
                <div class="skel-author-home-btn">
                  <span class="ds-skel ds-skel-circle" style="width: 13px; height: 13px;" />
                  <span class="ds-skel" style="width: 72px; height: 12px;" />
                </div>
              </div>
              <div class="skel-author-recent">
                <div class="skel-recent-head">
                  <span>TA 的近期帖子</span>
                </div>
                <div class="skel-recent-item">
                  <span class="ds-skel" style="width: 86%; height: 13px;" />
                  <span class="ds-skel ds-skel-soft" style="width: 52%; height: 11px;" />
                </div>
                <div class="skel-recent-item">
                  <span class="ds-skel" style="width: 72%; height: 13px;" />
                  <span class="ds-skel ds-skel-soft" style="width: 46%; height: 11px;" />
                </div>
              </div>
            </section>

            <section class="skeleton-panel" aria-hidden="true">
              <header class="skel-toc-header">
                <div class="skel-toc-title-group">
                  <ListTree :size="14" class="skel-toc-icon" />
                  <span>文章目录</span>
                </div>
                <span class="ds-skel ds-skel-soft ds-skel-round" style="width: 20px; height: 20px;" />
              </header>
              <div class="skel-toc-body">
                <div
                  v-for="(item, idx) in detailTocSkeletonRows"
                  :key="idx"
                  class="skel-toc-row"
                  :class="`depth-${item.depth}`"
                >
                  <span class="skel-toc-dot" />
                  <span class="ds-skel" :style="{width: item.width, height: '12px'}" />
                </div>
                <div class="skel-toc-anchors">
                  <div class="skel-toc-anchor">
                    <span class="ds-skel ds-skel-soft ds-skel-circle" style="width: 12px; height: 12px;" />
                    <span class="ds-skel ds-skel-soft" style="width: 60px; height: 12px;" />
                  </div>
                  <div class="skel-toc-anchor">
                    <span class="ds-skel ds-skel-soft ds-skel-circle" style="width: 12px; height: 12px;" />
                    <span class="ds-skel ds-skel-soft" style="width: 56px; height: 12px;" />
                  </div>
                </div>
              </div>
            </section>
          </template>
        </div>
      </PageTransition>
    </div>

    <ForumDetailRecentTabs
      variant="sidebar"
      :tabs="recentTabs"
      :active-post-id="activePostId"
      @select-tab="emit('select-recent-tab', $event)"
      @close-tab="emit('close-recent-tab', $event)"
      @close-others="emit('close-other-recent-tabs')"
    />
  </aside>
</template>

<style scoped lang="scss">
.detail-sidebar {
  position: sticky;
  top: 8px;
  display: flex;
  flex-direction: column;
  min-width: 0;
  max-height: calc(100vh - 104px);
  overflow-y: auto;
  scrollbar-width: none;
  -ms-overflow-style: none;

  &::-webkit-scrollbar {
    display: none;
  }
}

.detail-sidebar-post-slot {
  display: flex;
  flex-direction: column;
  min-width: 0;
  flex-shrink: 0;
}

.detail-sidebar-post-group {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;

  &:not(:empty) {
    padding-bottom: 14px;
  }
}

.skeleton-panel {
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);
  overflow: hidden;
}

.skel-fill {
  width: 100%;
  height: 100%;
  border-radius: 0;
}

.skel-author-banner {
  height: 54px;
  overflow: hidden;
  border-bottom: 1px solid var(--ds-border-subtle);
  background:
    radial-gradient(ellipse 80% 120% at 85% 20%, var(--ds-active-bg), transparent 72%),
    linear-gradient(125deg, var(--ds-bg-panel) 0%, var(--ds-hover-bg) 55%, var(--ds-active-bg) 100%);
}

.skel-author-body {
  padding: 0 14px 14px;
}

.skel-author-identity {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  margin-bottom: 13px;
}

.skel-author-avatar {
  position: relative;
  z-index: 1;
  width: 62px;
  height: 62px;
  margin-top: -20px;
  border-radius: 8px;
  border: 3px solid var(--ds-bg-panel-elevated);
}

.skel-author-id-text {
  flex: 1;
  min-width: 0;
  padding-top: 6px;
}

.skel-author-stats {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  padding: 10px 0;
  margin-bottom: 11px;
  border-top: 1px solid var(--ds-border-subtle);
  border-bottom: 1px solid var(--ds-border-subtle);
}

.skel-stat-cell {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;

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

.skel-stat-label {
  font-size: 11.5px;
  color: var(--ds-text-muted);
}

.skel-author-home-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  width: 100%;
  height: 32px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
}

.skel-author-recent {
  padding: 11px 14px 12px;
  border-top: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.skel-recent-head {
  font-size: 12px;
  font-weight: 700;
  color: var(--ds-text-secondary);
}

.skel-recent-item {
  display: flex;
  flex-direction: column;
  gap: 5px;
  padding: 3px 0;
}

.skel-toc-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 11px 14px;
  border-bottom: 1px solid var(--ds-border-subtle);
}

.skel-toc-title-group {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  font-size: 13px;
  font-weight: 700;
  color: var(--ds-text-primary);
}

.skel-toc-icon {
  color: var(--ds-brand);
}

.skel-toc-body {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 10px 10px 12px;
}

.skel-toc-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 29px;
  padding-left: 6px;

  &.depth-1 {
    padding-left: 18px;
  }
}

.skel-toc-dot {
  width: 4px;
  height: 4px;
  border-radius: 50%;
  background: var(--ds-border-strong);
  opacity: 0.5;
  flex-shrink: 0;
}

.skel-toc-anchors {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-top: 10px;
  padding-top: 10px;
  border-top: 1px solid var(--ds-border-subtle);
}

.skel-toc-anchor {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 28px;
  padding-left: 8px;
}
</style>
