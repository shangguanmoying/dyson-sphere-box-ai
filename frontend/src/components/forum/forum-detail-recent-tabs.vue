<script setup lang="ts">
import {ChevronDown, ChevronRight, History, X} from '@lucide/vue'
import {computed, ref, watch} from 'vue'
import type {ForumRecentPostTab} from '../../composables/forum/useForumRecentPosts'
import type {ForumPostStatus} from '../../types/forum'

// =============== 帖子详情最近打开标签面板 ===============
// 说明：以类似浏览器竖向标签页的形式展示当前账号最近打开的帖子记录，支持一键切换阅读、单条关闭、鼠标中键关闭与关闭其他标签。
// 交互：点击标签直接切换帖子，点击右侧关闭按钮或鼠标中键移除对应记录；切换帖子时自动将当前激活标签滚入可视范围。
// 边界：没有任何记录时不渲染面板；宽屏侧栏（sidebar）与窄屏目录抽屉（drawer）共用组件，不自行发起远端请求。

export type DetailRecentTabsVariant = 'sidebar' | 'drawer'

const props = withDefaults(
  defineProps<{
    readonly tabs: readonly ForumRecentPostTab[]
    readonly activePostId: number
    readonly variant?: DetailRecentTabsVariant
  }>(),
  {
    variant: 'sidebar',
  },
)

const emit = defineEmits<{
  (event: 'select-tab', tab: ForumRecentPostTab): void
  (event: 'close-tab', postId: number): void
  (event: 'close-others'): void
}>()

// =============== 展开状态与派生展示 ===============
const expanded = ref(true)
const listRef = ref<HTMLUListElement | null>(null)

const hasOtherTabs = computed(() => (
  props.tabs.length > 1 && props.tabs.some((item) => item.id !== props.activePostId)
))

function privateStatusLabel(status?: ForumPostStatus): string {
  if (status === 'pending') return '待审'
  if (status === 'rejected') return '驳回'
  if (status === 'hidden') return '隐藏'
  return '私有'
}

function privateStatusTone(status?: ForumPostStatus): string {
  if (status === 'pending') return 'is-pending'
  if (status === 'rejected') return 'is-rejected'
  return 'is-hidden'
}

function buildTabTooltip(tab: ForumRecentPostTab): string {
  const suffix = `${tab.categoryName} · ${tab.authorName}`
  return tab.isPrivate
    ? `${tab.title}（${privateStatusLabel(tab.privateStatus)} · ${suffix}）`
    : `${tab.title}（${suffix}）`
}

// 切换激活帖子或展开面板时，将激活标签滚入列表可视区域内。
watch(
  () => [props.activePostId, props.tabs.length, expanded.value] as const,
  ([activeId, , isOpen]) => {
    if (!isOpen || !activeId || !listRef.value) return
    const target = listRef.value.querySelector<HTMLElement>(`[data-recent-post-id="${activeId}"]`)
    target?.scrollIntoView({block: 'nearest'})
  },
  {flush: 'post'},
)
</script>

<template>
  <!-- ~ 最近打开的帖子标签面板 -->
  <!-- * 说明：在详情左侧栏目录卡下方或窄屏抽屉底部呈现浏览器标签页风格的最近浏览记录 -->
  <!-- * 交互：左键切换帖子，中键或右侧 × 关闭单条标签，点击「关闭其他」保留当前阅读标签 -->
  <!-- * 依赖：useForumRecentPosts 维护的 tabs 与当前 activePostId -->
  <!-- * 边界：记录为空时不渲染；标题与作者过长时单行省略并在 title 提示完整信息 -->
  <section
    v-if="tabs.length > 0"
    class="recent-tabs-panel"
    :class="[`is-${variant}`, {'is-collapsed': !expanded}]"
    aria-label="最近打开的帖子"
  >
    <header class="recent-tabs-header">
      <div class="recent-tabs-title-group">
        <History :size="14" class="recent-tabs-icon" aria-hidden="true" />
        <h2 class="recent-tabs-title">最近打开</h2>
        <span class="recent-tabs-count type-mono">{{ tabs.length }}</span>
      </div>

      <div class="recent-tabs-header-right">
        <button
          v-if="hasOtherTabs"
          type="button"
          class="recent-tabs-clear-btn"
          title="关闭除当前帖子外的其他标签"
          aria-label="关闭其他标签"
          @click="emit('close-others')"
        >
          关闭其他
        </button>

        <button
          type="button"
          class="recent-tabs-toggle-btn"
          :aria-expanded="expanded"
          :aria-label="expanded ? '收起最近打开' : '展开最近打开'"
          @click="expanded = !expanded"
        >
          <ChevronDown v-if="expanded" :size="14" />
          <ChevronRight v-else :size="14" />
        </button>
      </div>
    </header>

    <div v-show="expanded" class="recent-tabs-body">
      <ul
        ref="listRef"
        class="recent-tab-list"
        role="tablist"
        aria-orientation="vertical"
        aria-label="最近打开的帖子标签"
      >
        <li
          v-for="tab in tabs"
          :key="tab.id"
          class="recent-tab-item"
          :class="{'is-active': tab.id === activePostId}"
          :data-recent-post-id="tab.id"
          role="presentation"
        >
          <button
            type="button"
            role="tab"
            class="recent-tab-trigger"
            :aria-selected="tab.id === activePostId"
            :title="buildTabTooltip(tab)"
            @click="emit('select-tab', tab)"
            @auxclick.middle.prevent="emit('close-tab', tab.id)"
          >
            <span
              class="recent-tab-rail"
              :class="tab.id === activePostId ? 'is-active' : tab.categoryTone"
              aria-hidden="true"
            />
            <span class="recent-tab-content">
              <span class="recent-tab-title-row">
                <span class="recent-tab-title">{{ tab.title }}</span>
                <span
                  v-if="tab.isPrivate"
                  class="recent-tab-status"
                  :class="privateStatusTone(tab.privateStatus)"
                >
                  {{ privateStatusLabel(tab.privateStatus) }}
                </span>
              </span>
              <span class="recent-tab-meta">
                <span class="recent-tab-category">{{ tab.categoryName }}</span>
                <span class="recent-tab-dot" aria-hidden="true">·</span>
                <span class="recent-tab-author">{{ tab.authorName }}</span>
              </span>
            </span>
          </button>

          <button
            type="button"
            class="recent-tab-close"
            :title="`关闭「${tab.title}」`"
            :aria-label="`关闭「${tab.title}」`"
            @click.stop="emit('close-tab', tab.id)"
          >
            <X :size="12.5" aria-hidden="true" />
          </button>
        </li>
      </ul>
    </div>
  </section>
</template>

<style scoped lang="scss">
.recent-tabs-panel {
  display: flex;
  flex-direction: column;
  min-height: 0;
  overflow: hidden;

  &.is-sidebar {
    flex: 0 0 auto;
    border-radius: 4px;
    border: 1px solid var(--ds-border-subtle);
    background: var(--ds-bg-panel-elevated);

    .recent-tabs-body {
      max-height: 248px;
    }
  }

  &.is-drawer {
    flex: 0 0 auto;
    border-top: 1px solid var(--ds-border-subtle);
    background: var(--ds-bg-panel);

    .recent-tabs-header {
      padding: 10px 14px;
    }

    .recent-tabs-body {
      max-height: 184px;
      padding: 6px 10px 10px;
    }
  }
}

.recent-tabs-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 11px 14px;
  border-bottom: 1px solid var(--ds-border-subtle);
  flex-shrink: 0;

  .is-collapsed & {
    border-bottom-color: transparent;
  }
}

.recent-tabs-title-group {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}

.recent-tabs-icon {
  color: var(--ds-brand);
  flex-shrink: 0;
}

.recent-tabs-title {
  margin: 0;
  font-size: 13px;
  font-weight: 700;
  color: var(--ds-text-primary);
}

.recent-tabs-count {
  font-size: 11px;
  color: var(--ds-text-muted);
  font-variant-numeric: tabular-nums;
}

.recent-tabs-header-right {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.recent-tabs-clear-btn {
  border: none;
  background: transparent;
  padding: 2px 6px;
  border-radius: 4px;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 11.5px;
  cursor: pointer;
  transition: background-color 140ms ease, color 140ms ease;

  &:hover {
    background: var(--ds-hover-bg);
    color: var(--ds-brand);
  }

  &:focus-visible {
    outline: 2px solid var(--ds-brand);
    outline-offset: -1px;
  }
}

.recent-tabs-toggle-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  transition: background-color 140ms ease, color 140ms ease;

  &:hover {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &:focus-visible {
    outline: 2px solid var(--ds-brand);
    outline-offset: -1px;
  }
}

.recent-tabs-body {
  display: flex;
  flex-direction: column;
  min-height: 0;
  overflow-y: auto;
  padding: 8px 8px 10px;
  scrollbar-width: none;
  -ms-overflow-style: none;

  &::-webkit-scrollbar {
    display: none;
  }
}

.recent-tab-list {
  display: flex;
  flex-direction: column;
  gap: 3px;
  list-style: none;
  margin: 0;
  padding: 0;
}

.recent-tab-item {
  position: relative;
  display: flex;
  align-items: center;
  border-radius: 4px;
  border: 1px solid transparent;
  background: transparent;
  transition: background-color 140ms ease, border-color 140ms ease;

  &:hover {
    background: var(--ds-hover-bg);

    .recent-tab-close {
      opacity: 0.78;
    }
  }

  &:focus-within .recent-tab-close {
    opacity: 1;
  }

  &.is-active {
    background: var(--ds-active-bg);
    border-color: var(--ds-border-subtle);

    .recent-tab-title {
      color: var(--ds-brand);
      font-weight: 600;
    }

    .recent-tab-close {
      opacity: 0.56;
    }

    &:hover .recent-tab-close {
      opacity: 0.92;
    }
  }
}

.recent-tab-trigger {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: stretch;
  gap: 8px;
  padding: 6px 4px 6px 8px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  text-align: left;
  cursor: pointer;

  &:focus-visible {
    outline: 2px solid var(--ds-brand);
    outline-offset: -2px;
  }
}

.recent-tab-rail {
  width: 2px;
  margin-block: 2px;
  border-radius: 1px;
  flex-shrink: 0;
  opacity: 0.45;
  transition: opacity 140ms ease, background-color 140ms ease;

  &.tone-brand { background: var(--ds-brand); }
  &.tone-emerald { background: var(--ds-res-on); }
  &.tone-gold { background: var(--ds-folder-accent); }
  &.tone-muted { background: var(--ds-text-muted); }

  &.is-active {
    background: var(--ds-brand);
    opacity: 1;
  }

  .recent-tab-item:hover & {
    opacity: 0.85;
  }
}

.recent-tab-content {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.recent-tab-title-row {
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
}

.recent-tab-title {
  flex: 1;
  min-width: 0;
  font-size: 12.5px;
  font-weight: 500;
  line-height: 1.38;
  color: var(--ds-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition: color 140ms ease;
}

.recent-tab-status {
  display: inline-flex;
  align-items: center;
  height: 16px;
  padding: 0 4px;
  border-radius: 3px;
  font-size: 10px;
  font-weight: 600;
  flex-shrink: 0;

  &.is-pending {
    background: var(--ds-warning-bg);
    color: var(--ds-warning);
  }

  &.is-rejected {
    background: var(--ds-error-bg);
    color: var(--ds-error);
  }

  &.is-hidden {
    background: var(--ds-hover-bg);
    color: var(--ds-text-muted);
  }
}

.recent-tab-meta {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  font-size: 11px;
  line-height: 1.3;
  color: var(--ds-text-muted);
}

.recent-tab-category {
  flex-shrink: 0;
  max-width: 48%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.recent-tab-dot {
  opacity: 0.45;
  flex-shrink: 0;
}

.recent-tab-author {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.recent-tab-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  margin-right: 4px;
  padding: 0;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  flex-shrink: 0;
  opacity: 0;
  transition: opacity 120ms ease, background-color 140ms ease, color 140ms ease;

  &:hover {
    opacity: 1 !important;
    background: var(--ds-pressed-bg);
    color: var(--ds-text-primary);
  }

  &:focus-visible {
    opacity: 1;
    outline: 2px solid var(--ds-brand);
    outline-offset: -1px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .recent-tab-item,
  .recent-tab-rail,
  .recent-tab-title,
  .recent-tab-close,
  .recent-tabs-clear-btn,
  .recent-tabs-toggle-btn {
    transition: none;
  }
}
</style>
