<script setup lang="ts">
import {
  ArrowUp,
  ChevronDown,
  ChevronRight,
  FileText,
  ListTree,
  MessageSquare,
  Package,
  PenLine,
  X,
} from '@lucide/vue'
import {computed, ref, watch} from 'vue'
import type {DocOutlineHeading} from './forum-editor-types'

// =============== 帖子详情目录与页面导航组件 ===============
// 说明：统一承接正文 H1-H4 多级目录树、滚动进度与页面结构锚点；支持宽屏侧栏卡（sidebar）、窄屏正文前单行折叠条（inline）与窄屏侧滑抽屉（drawer）三种形态。
// 交互：点击标题或结构锚点平滑跳转；inline 形态默认收起且仅在正文存在分级标题时渲染，点击跳转后自动收起以释放阅读空间。
// 边界：短帖无可滚动距离时不展示“100%”进度提示；无分级标题时标题自动切换为“页面导航”，避免冗长解释文案。

export interface DetailResourceSummaryItem {
  readonly key: string
  readonly label: string
  readonly count: number
}

export type DetailSectionAnchor = 'top' | 'resources' | 'replies' | 'composer'
export type DetailTocVariant = 'sidebar' | 'inline' | 'drawer'

const props = withDefaults(
  defineProps<{
    readonly postId: number
    readonly isPrivate: boolean
    readonly headings: DocOutlineHeading[]
    readonly activeAnchorId: string
    readonly readingProgress: number
    readonly isScrollable: boolean
    readonly repliesTotal: number
    readonly resourceSummary: DetailResourceSummaryItem[]
    readonly variant?: DetailTocVariant
  }>(),
  {
    variant: 'sidebar',
  },
)

const emit = defineEmits<{
  (event: 'jump-heading', heading: DocOutlineHeading): void
  (event: 'jump-section', section: DetailSectionAnchor): void
  (event: 'close'): void
}>()

// =============== 折叠状态与派生视图数据 ===============
const collapsedIndexes = ref<Set<number>>(new Set())
// sidebar 模式默认展开，inline 窄屏条默认收起以免挤占首屏正文。
const expanded = ref(props.variant !== 'inline')

watch(
  () => [props.postId, props.variant] as const,
  ([, variant]) => {
    collapsedIndexes.value = new Set()
    expanded.value = variant !== 'inline'
  },
)

watch(
  () => props.headings.length,
  (len) => {
    if (collapsedIndexes.value.size === 0) return
    const next = new Set<number>()
    for (const idx of collapsedIndexes.value) {
      if (idx < len) next.add(idx)
    }
    collapsedIndexes.value = next
  },
)

function toggleHeadingFold(index: number): void {
  const next = new Set(collapsedIndexes.value)
  if (next.has(index)) {
    next.delete(index)
  } else {
    next.add(index)
  }
  collapsedIndexes.value = next
}

function isHiddenByAncestor(heading: DocOutlineHeading): boolean {
  let cursor = heading.parentIndex
  let guard = 0
  while (cursor !== null && guard < 16) {
    if (collapsedIndexes.value.has(cursor)) return true
    cursor = props.headings[cursor]?.parentIndex ?? null
    guard += 1
  }
  return false
}

const visibleHeadings = computed(() => props.headings.filter((item) => !isHiddenByAncestor(item)))

const totalResourceCount = computed(() => (
  props.resourceSummary.reduce((sum, item) => sum + item.count, 0)
))

const resourceSummaryText = computed(() => (
  props.resourceSummary.map((item) => `${item.label}${item.count > 1 ? ` ×${item.count}` : ''}`).join(' · ')
))

const clampedProgress = computed(() => Math.min(100, Math.max(0, Math.round(props.readingProgress))))

const panelTitle = computed(() => (props.headings.length > 0 ? '文章目录' : '页面导航'))

const activeHeadingLabel = computed(() => {
  if (props.headings.length === 0) return ''
  const matched = props.headings.find((item) => item.id === props.activeAnchorId)
  return matched?.text || props.headings[0]?.text || ''
})

function formatCount(count: number): string {
  return String(Math.max(0, count || 0)).padStart(2, '0')
}

function handleJumpHeading(heading: DocOutlineHeading): void {
  emit('jump-heading', heading)
  if (props.variant === 'inline') {
    expanded.value = false
  }
}

function handleJumpSection(section: DetailSectionAnchor): void {
  emit('jump-section', section)
  if (props.variant === 'inline') {
    expanded.value = false
  }
}
</script>

<template>
  <!-- ~ 文章目录 / 页面导航面板 -->
  <!-- * 说明：宽屏左侧栏展示完整目录卡；窄屏有标题帖子在正文前提供单行折叠条；窄屏侧滑抽屉提供随时可唤出的全量导航 -->
  <!-- * 交互：点击标题或页面锚点跳转对应区域；支持多级子标题折叠与实时阅读进度指示 -->
  <!-- * 依赖：正文提取的 headings 大纲树、activeAnchorId、readingProgress 与资源/回复统计 -->
  <!-- * 边界：inline 形态下若正文无分级标题则完全不渲染，避免干扰短帖首屏阅读 -->
  <section
    v-if="variant !== 'inline' || headings.length > 0"
    class="toc-panel"
    :class="[`is-${variant}`, {'is-collapsed': variant !== 'drawer' && !expanded}]"
    :aria-label="panelTitle"
  >
    <!-- 窄屏正文前单行折叠触发条（VitePress / Docs 风格） -->
    <button
      v-if="variant === 'inline'"
      type="button"
      class="toc-inline-trigger"
      :aria-expanded="expanded"
      @click="expanded = !expanded"
    >
      <span class="toc-inline-left">
        <ListTree :size="13.5" class="toc-icon" aria-hidden="true" />
        <span class="toc-inline-label">文章目录</span>
        <span class="toc-count type-mono">{{ headings.length }}</span>
        <span v-if="activeHeadingLabel" class="toc-inline-sep" aria-hidden="true">·</span>
        <span v-if="activeHeadingLabel" class="toc-inline-current">{{ activeHeadingLabel }}</span>
      </span>
      <span class="toc-inline-right">
        <span v-if="isScrollable" class="toc-progress-text type-mono">{{ clampedProgress }}%</span>
        <ChevronDown :size="14" class="toc-inline-chevron" :class="{'is-open': expanded}" aria-hidden="true" />
      </span>
    </button>

    <!-- 侧栏卡与抽屉标题栏 -->
    <header v-else class="toc-header">
      <div class="toc-title-group">
        <ListTree :size="14" class="toc-icon" aria-hidden="true" />
        <h2 class="toc-title">{{ panelTitle }}</h2>
        <span v-if="headings.length > 0" class="toc-count type-mono">{{ headings.length }}</span>
      </div>

      <div class="toc-header-right">
        <span
          v-if="isScrollable"
          class="toc-progress-text type-mono"
          :title="`已阅读 ${clampedProgress}%`"
        >
          {{ clampedProgress }}%
        </span>
        <button
          v-if="variant === 'drawer'"
          type="button"
          class="toc-toggle-btn"
          aria-label="关闭目录抽屉"
          @click="emit('close')"
        >
          <X :size="15" />
        </button>
        <button
          v-else
          type="button"
          class="toc-toggle-btn"
          :aria-expanded="expanded"
          :aria-label="expanded ? `收起${panelTitle}` : `展开${panelTitle}`"
          @click="expanded = !expanded"
        >
          <ChevronDown v-if="expanded" :size="14" />
          <ChevronRight v-else :size="14" />
        </button>
      </div>

      <span
        v-if="isScrollable"
        class="toc-progress-bar"
        :style="{width: `${clampedProgress}%`}"
        aria-hidden="true"
      />
    </header>

    <div v-show="variant === 'drawer' || expanded" class="toc-body">
      <template v-if="headings.length > 0">
        <nav class="toc-tree" aria-label="正文标题目录">
          <div
            v-for="item in visibleHeadings"
            :key="item.id"
            class="toc-row"
            :class="[`depth-${item.depth}`, {'is-active': activeAnchorId === item.id}]"
          >
            <button
              v-if="item.hasChildren"
              type="button"
              class="toc-fold-btn"
              :aria-label="collapsedIndexes.has(item.index) ? '展开子标题' : '收起子标题'"
              @click.stop="toggleHeadingFold(item.index)"
            >
              <ChevronRight v-if="collapsedIndexes.has(item.index)" :size="11.5" :stroke-width="2" />
              <ChevronDown v-else :size="11.5" :stroke-width="2" />
            </button>
            <span v-else class="toc-dot-slot" aria-hidden="true">
              <i class="toc-dot" />
            </span>

            <button
              type="button"
              class="toc-link"
              :title="item.text"
              @click="handleJumpHeading(item)"
            >
              <span class="toc-link-text">{{ item.text }}</span>
            </button>
          </div>
        </nav>

        <div v-if="variant !== 'inline'" class="toc-quick-anchors" aria-label="页面快捷锚点">
          <button
            type="button"
            class="toc-anchor-item"
            @click="handleJumpSection('top')"
          >
            <ArrowUp :size="12.5" class="anchor-icon" aria-hidden="true" />
            <span class="anchor-label">回到篇首</span>
          </button>

          <button
            v-if="totalResourceCount > 0"
            type="button"
            class="toc-anchor-item"
            :class="{'is-active': activeAnchorId === 'article-resources'}"
            @click="handleJumpSection('resources')"
          >
            <Package :size="12.5" class="anchor-icon" aria-hidden="true" />
            <span class="anchor-label">附带资源</span>
            <span class="anchor-badge type-mono">{{ totalResourceCount }}</span>
          </button>

          <button
            v-if="!isPrivate"
            type="button"
            class="toc-anchor-item"
            :class="{'is-active': activeAnchorId === 'article-replies'}"
            @click="handleJumpSection('replies')"
          >
            <MessageSquare :size="12.5" class="anchor-icon" aria-hidden="true" />
            <span class="anchor-label">全部回复</span>
            <span class="anchor-badge type-mono">{{ formatCount(repliesTotal) }}</span>
          </button>

          <button
            v-if="!isPrivate"
            type="button"
            class="toc-anchor-item"
            :class="{'is-active': activeAnchorId === 'article-composer'}"
            @click="handleJumpSection('composer')"
          >
            <PenLine :size="12.5" class="anchor-icon" aria-hidden="true" />
            <span class="anchor-label">发表回复</span>
          </button>
        </div>
      </template>

      <template v-else>
        <nav class="toc-structure-nav" aria-label="帖子结构导航">
          <button
            type="button"
            class="toc-anchor-item is-primary-section"
            :class="{'is-active': activeAnchorId === 'article-top'}"
            @click="handleJumpSection('top')"
          >
            <FileText :size="13" class="anchor-icon" aria-hidden="true" />
            <span class="anchor-label">帖子正文</span>
          </button>

          <button
            v-if="totalResourceCount > 0"
            type="button"
            class="toc-anchor-item"
            :class="{'is-active': activeAnchorId === 'article-resources'}"
            :title="resourceSummaryText"
            @click="handleJumpSection('resources')"
          >
            <Package :size="13" class="anchor-icon" aria-hidden="true" />
            <span class="anchor-label">{{ resourceSummaryText || '附带资源' }}</span>
            <span class="anchor-badge type-mono">{{ totalResourceCount }}</span>
          </button>

          <button
            v-if="!isPrivate"
            type="button"
            class="toc-anchor-item"
            :class="{'is-active': activeAnchorId === 'article-replies'}"
            @click="handleJumpSection('replies')"
          >
            <MessageSquare :size="13" class="anchor-icon" aria-hidden="true" />
            <span class="anchor-label">全部回复</span>
            <span class="anchor-badge type-mono">{{ formatCount(repliesTotal) }}</span>
          </button>

          <button
            v-if="!isPrivate"
            type="button"
            class="toc-anchor-item"
            :class="{'is-active': activeAnchorId === 'article-composer'}"
            @click="handleJumpSection('composer')"
          >
            <PenLine :size="13" class="anchor-icon" aria-hidden="true" />
            <span class="anchor-label">发表回复</span>
          </button>
        </nav>
      </template>
    </div>
  </section>
</template>

<style scoped lang="scss">
.toc-panel {
  display: flex;
  flex-direction: column;
  min-height: 0;
  overflow: hidden;

  &.is-sidebar {
    flex: 0 0 auto;
    border-radius: 4px;
    border: 1px solid var(--ds-border-subtle);
    background: var(--ds-bg-panel-elevated);

    .toc-body {
      max-height: 248px;
    }
  }

  &.is-inline {
    margin-top: 14px;
    border-radius: 4px;
    border: 1px solid var(--ds-border-subtle);
    background: var(--ds-bg-panel);

    .toc-body {
      max-height: 240px;
      border-top: 1px solid var(--ds-border-subtle);
      background: var(--ds-bg-panel-elevated);
      padding: 8px 10px 10px;
    }
  }

  &.is-drawer {
    flex: 1;
    min-height: 0;
    background: var(--ds-bg-panel-elevated);

    .toc-header {
      padding: 13px 14px;
    }

    .toc-body {
      flex: 1;
      padding: 10px 12px 16px;
    }
  }
}

.toc-inline-trigger {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  width: 100%;
  min-height: 36px;
  padding: 6px 12px;
  border: none;
  background: transparent;
  color: var(--ds-text-primary);
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: background-color 140ms ease;

  &:hover {
    background: var(--ds-hover-bg);
  }

  &:focus-visible {
    outline: 2px solid var(--ds-brand);
    outline-offset: -2px;
  }
}

.toc-inline-left {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  flex: 1;
}

.toc-inline-label {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ds-text-primary);
  flex-shrink: 0;
}

.toc-inline-sep {
  color: var(--ds-text-muted);
  opacity: 0.45;
  flex-shrink: 0;
}

.toc-inline-current {
  font-size: 12px;
  color: var(--ds-text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
}

.toc-inline-right {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.toc-inline-chevron {
  color: var(--ds-text-muted);
  transition: transform 160ms ease;

  &.is-open {
    transform: rotate(180deg);
  }
}

.toc-header {
  position: relative;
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

.toc-progress-bar {
  position: absolute;
  left: 0;
  bottom: -1px;
  height: 2px;
  background: var(--ds-brand);
  transition: width 120ms ease-out;
  pointer-events: none;
}

.toc-title-group {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}

.toc-icon {
  color: var(--ds-brand);
  flex-shrink: 0;
}

.toc-title {
  margin: 0;
  font-size: 13px;
  font-weight: 700;
  color: var(--ds-text-primary);
}

.toc-count {
  font-size: 11px;
  color: var(--ds-text-muted);
}

.toc-header-right {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.toc-progress-text {
  font-size: 11px;
  color: var(--ds-text-muted);
  font-variant-numeric: tabular-nums;
}

.toc-toggle-btn {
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

.toc-body {
  display: flex;
  flex-direction: column;
  min-height: 0;
  overflow-y: auto;
  padding: 10px 10px 12px;
  scrollbar-width: none;
  -ms-overflow-style: none;

  &::-webkit-scrollbar {
    display: none;
  }
}

.toc-tree {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.toc-row {
  display: flex;
  align-items: center;
  min-height: 29px;
  border-radius: 4px;
  color: var(--ds-text-secondary);
  transition: background-color 140ms ease, color 140ms ease;

  &.depth-0 {
    padding-left: 2px;
    font-weight: 500;
  }

  &.depth-1 {
    padding-left: 14px;
  }

  &.depth-2 {
    padding-left: 26px;
  }

  &.depth-3 {
    padding-left: 38px;
  }

  &:hover {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &.is-active {
    background: var(--ds-active-bg);
    color: var(--ds-brand);

    .toc-link-text {
      font-weight: 600;
    }

    .toc-dot {
      background: var(--ds-brand);
      transform: scale(1.25);
    }
  }
}

.toc-fold-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  padding: 0;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  flex-shrink: 0;

  &:hover {
    color: var(--ds-text-primary);
    background: var(--ds-hover-bg);
  }
}

.toc-dot-slot {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  flex-shrink: 0;
}

.toc-dot {
  width: 4px;
  height: 4px;
  border-radius: 50%;
  background: var(--ds-border-strong);
  opacity: 0.65;
  transition: background-color 140ms ease, transform 140ms ease;
}

.toc-link {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  min-height: 29px;
  padding: 3px 8px 3px 2px;
  border: none;
  background: transparent;
  color: inherit;
  font: inherit;
  font-size: 12.5px;
  line-height: 1.4;
  text-align: left;
  cursor: pointer;

  &:focus-visible {
    outline: 2px solid var(--ds-brand);
    outline-offset: -1px;
    border-radius: 3px;
  }
}

.toc-link-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.toc-quick-anchors {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin-top: 10px;
  padding-top: 10px;
  border-top: 1px solid var(--ds-border-subtle);
}

.toc-structure-nav {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.toc-anchor-item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: 30px;
  padding: 4px 8px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 12.5px;
  text-align: left;
  cursor: pointer;
  transition: background-color 140ms ease, color 140ms ease;

  &:hover {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &.is-active {
    background: var(--ds-active-bg);
    color: var(--ds-brand);
    font-weight: 600;

    .anchor-icon {
      color: var(--ds-brand);
    }

    .anchor-badge {
      color: var(--ds-brand);
    }
  }

  &:focus-visible {
    outline: 2px solid var(--ds-brand);
    outline-offset: -1px;
  }
}

.anchor-icon {
  color: var(--ds-text-muted);
  flex-shrink: 0;
  transition: color 140ms ease;
}

.anchor-label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.anchor-badge {
  font-size: 11px;
  color: var(--ds-text-muted);
  font-variant-numeric: tabular-nums;
  flex-shrink: 0;
}

@media (prefers-reduced-motion: reduce) {
  .toc-progress-bar,
  .toc-inline-chevron {
    transition: none;
  }
}
</style>
