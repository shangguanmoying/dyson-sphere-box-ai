<script setup lang="ts">
import {
  AlertTriangle,
  ChevronRight,
  ChevronsLeft,
  FileArchive,
  FileCode2,
  Film,
  Image as ImageIcon,
  LocateFixed,
  Package,
  Plus,
  Trash2,
} from '@lucide/vue'
import {computed, ref, watch} from 'vue'
import type {DocAttachmentItem, DocOutlineHeading, DocOutlineTab} from './forum-editor-types'
import ForumMediaImage from './forum-media-image.vue'

// =============== 编辑器左侧常驻目录与附件栏 ===============
// 说明：与右侧发布设置面板对称的扁平通高侧栏（#f3f3f3 / 深空面板底色 + 1px 右侧发丝分隔线），无浮窗重阴影与多层卡片堆叠。
// 交互：点击章节平滑定位正文，支持父级章节折叠；附件列表采用扁平分割线行，支持定位、插入与移除。
// 边界：所有一级文案统一对齐 16px 左轴线，叶子标题不预留空白折叠占位；底部保留 52px 安全间距避让左下角收起按钮。

const props = defineProps<{
  readonly headings: DocOutlineHeading[]
  readonly activeHeadingId: string
  readonly attachments: DocAttachmentItem[]
  readonly activeTab: DocOutlineTab
  readonly isPlainMode: boolean
  readonly disabled: boolean
  readonly imageCount: number
  readonly maxImages: number
}>()

const emit = defineEmits<{
  (event: 'update:activeTab', tab: DocOutlineTab): void
  (event: 'collapse'): void
  (event: 'jump-heading', heading: DocOutlineHeading): void
  (event: 'insert-heading'): void
  (event: 'locate-attachment', slot: string): void
  (event: 'remove-attachment', item: DocAttachmentItem): void
}>()

// =============== 目录折叠状态管理 ===============
// 说明：按标题索引记录已收起的父标题，大纲收缩时自动清理越界索引。
const collapsedIndexes = ref<Set<number>>(new Set())

watch(() => props.headings.length, (len) => {
  if (collapsedIndexes.value.size === 0) return
  const next = new Set<number>()
  for (const idx of collapsedIndexes.value) {
    if (idx < len) next.add(idx)
  }
  collapsedIndexes.value = next
})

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

const warningAttachmentCount = computed(() => (
  props.attachments.filter((item) => item.isTakenDown).length
))
</script>

<template>
  <!-- ~ 左侧常驻编辑器目录与附件栏 -->
  <!-- * 说明：通高扁平贴靠左侧，顶部单层轻量切换条，正文大纲按统一 16px 左轴与缩进字阶排布 -->
  <!-- * 交互：点击章节定位并高亮正文，支持父级折叠与附件定位/插入/移除，点击顶栏收起图标可关闭 -->
  <!-- * 边界：无外框阴影与冗余双顶栏；超长仅内部滚动，底部预留左下角切换按钮呼吸区 -->
  <aside
    class="doc-outline-rail"
    role="region"
    aria-label="文档目录与附件导航"
  >
    <header class="pane-header">
      <div class="pane-tabs" role="tablist" aria-label="导航视图切换">
        <button
          type="button"
          role="tab"
          class="pane-tab"
          :class="{'is-active': activeTab === 'outline'}"
          :aria-selected="activeTab === 'outline'"
          @click="emit('update:activeTab', 'outline')"
        >
          <span>目录</span>
          <span v-if="headings.length > 0" class="tab-count type-mono">{{ headings.length }}</span>
        </button>

        <button
          type="button"
          role="tab"
          class="pane-tab"
          :class="{'is-active': activeTab === 'attachments'}"
          :aria-selected="activeTab === 'attachments'"
          @click="emit('update:activeTab', 'attachments')"
        >
          <span>附件</span>
          <span v-if="attachments.length > 0" class="tab-count type-mono">{{ attachments.length }}</span>
          <i v-if="warningAttachmentCount > 0" class="tab-warn-dot" aria-label="存在待处理附件" />
        </button>
      </div>

      <button
        type="button"
        class="pane-close-btn"
        title="收起目录"
        aria-label="收起目录"
        @click="emit('collapse')"
      >
        <ChevronsLeft :size="15" :stroke-width="1.85" />
      </button>
    </header>

    <!-- 目录视图 -->
    <div v-if="activeTab === 'outline'" class="pane-scroll">
      <div v-if="isPlainMode" class="pane-empty">
        <p class="empty-primary">纯文本帖子不含章节大纲</p>
        <p class="empty-secondary">可直接编辑正文，或切换至附件页管理资源。</p>
      </div>

      <div v-else-if="headings.length === 0" class="pane-empty">
        <p class="empty-primary">正文添加标题后自动生成目录</p>
        <p class="empty-secondary">键入 # 加空格，或从工具栏选择标题层级</p>
        <button
          type="button"
          class="empty-inline-link"
          :disabled="disabled"
          @click="emit('insert-heading')"
        >
          <Plus :size="13" :stroke-width="2" />
          <span>插入小节标题</span>
        </button>
      </div>

      <nav v-else class="outline-list" aria-label="正文标题目录">
        <div
          v-for="item in visibleHeadings"
          :key="item.id"
          class="outline-row"
          :class="[`depth-${item.depth}`, {'is-active': activeHeadingId === item.id, 'has-fold': item.hasChildren}]"
        >
          <button
            v-if="item.hasChildren"
            type="button"
            class="fold-toggle"
            :class="{'is-expanded': !collapsedIndexes.has(item.index)}"
            :aria-label="collapsedIndexes.has(item.index) ? '展开子章节' : '收起子章节'"
            @click.stop="toggleHeadingFold(item.index)"
          >
            <ChevronRight :size="12" :stroke-width="2" />
          </button>

          <button
            type="button"
            class="outline-anchor"
            :title="item.text"
            @click="emit('jump-heading', item)"
          >
            <span class="outline-label">{{ item.text }}</span>
            <span class="outline-level type-mono" aria-hidden="true">H{{ item.level }}</span>
          </button>
        </div>
      </nav>
    </div>

    <!-- 附件清单视图 -->
    <div v-else class="pane-scroll is-attachments">
      <div class="att-summary-bar">
        <span>图片 <strong class="type-mono">{{ imageCount }}/{{ maxImages }}</strong></span>
        <span>共 <strong class="type-mono">{{ attachments.length }}</strong> 项</span>
      </div>

      <div v-if="attachments.length === 0" class="pane-empty">
        <p class="empty-primary">当前尚未附带资源</p>
        <p class="empty-secondary">可直接拖入或粘贴图片，或通过工具栏添加视频、蓝图、模组与存档。</p>
      </div>

      <ul v-else class="att-list">
        <li
          v-for="item in attachments"
          :key="item.slot"
          class="att-row"
          :class="{'is-warning': item.isTakenDown}"
        >
          <div class="att-thumb">
            <ForumMediaImage
              v-if="item.kind === 'image' && item.previewUrl"
              :src="item.previewUrl"
              :alt="item.label"
              mode="cover"
              keep-placeholder-on-error
            />
            <AlertTriangle v-else-if="item.isTakenDown" :size="14" />
            <ImageIcon v-else-if="item.kind === 'image'" :size="14" />
            <Film v-else-if="item.kind === 'video'" :size="14" />
            <FileCode2 v-else-if="item.kind === 'blueprint'" :size="14" />
            <Package v-else-if="item.kind === 'mod'" :size="14" />
            <FileArchive v-else :size="14" />
          </div>

          <div class="att-meta-col">
            <div class="att-name" :title="item.label">{{ item.label }}</div>
            <div class="att-sub">
              <span v-if="item.isTakenDown" class="att-flag is-danger">已下架</span>
              <span v-else>{{ item.detail }}</span>
            </div>
          </div>

          <div class="att-ops">
            <button
              v-if="item.referenced"
              type="button"
              class="att-op-btn"
              title="定位到正文位置"
              aria-label="定位到正文位置"
              @click="emit('locate-attachment', item.slot)"
            >
              <LocateFixed :size="13" />
            </button>
            <button
              type="button"
              class="att-op-btn is-danger"
              title="移除此资源"
              aria-label="移除此资源"
              :disabled="disabled"
              @click="emit('remove-attachment', item)"
            >
              <Trash2 :size="13" />
            </button>
          </div>
        </li>
      </ul>
    </div>
  </aside>
</template>

<style scoped lang="scss">
.doc-outline-rail {
  display: flex;
  flex-direction: column;
  width: 236px;
  height: 100%;
  min-height: 0;
  border-right: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
  overflow: hidden;
  user-select: none;
}

.pane-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  height: 40px;
  padding: 0 10px 0 16px;
  border-bottom: 1px solid var(--ds-border-subtle);
  flex-shrink: 0;
}

.pane-tabs {
  display: flex;
  align-items: stretch;
  gap: 18px;
  height: 100%;
  min-width: 0;
}

.pane-tab {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 12.5px;
  font-weight: 500;
  cursor: pointer;
  transition: color 140ms ease;

  &:hover {
    color: var(--ds-text-primary);
  }

  &.is-active {
    color: var(--ds-text-primary);
    font-weight: 600;

    &::after {
      content: '';
      position: absolute;
      left: 0;
      right: 0;
      bottom: 0;
      height: 1.5px;
      background: var(--ds-text-primary);
    }
  }
}

.tab-count {
  font-size: 11px;
  line-height: 1;
  color: var(--ds-text-muted);
}

.tab-warn-dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--ds-warning);
}

.pane-close-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  padding: 0;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  flex-shrink: 0;
  transition: background-color 140ms ease, color 140ms ease;

  &:hover {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }
}

.pane-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 10px 0 56px;

  &.is-attachments {
    padding: 10px 16px 56px;
  }
}

// =============== 统一 16px 左轴线的极简目录列表 ===============
.outline-list {
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.outline-row {
  position: relative;
  display: flex;
  align-items: center;
  min-height: 30px;
  padding-right: 12px;
  color: var(--ds-text-secondary);
  transition: background-color 130ms ease, color 130ms ease;

  &.depth-0 {
    padding-left: 16px;
    color: var(--ds-text-secondary);

    .fold-toggle {
      left: 1px;
    }

    .outline-label {
      font-size: 13px;
      font-weight: 500;
    }
  }

  &.depth-1 {
    padding-left: 28px;
    color: var(--ds-text-secondary);

    .fold-toggle {
      left: 12px;
    }

    .outline-label {
      font-size: 12.5px;
      font-weight: 400;
    }
  }

  &.depth-2 {
    padding-left: 40px;
    color: var(--ds-text-muted);

    .fold-toggle {
      left: 24px;
    }

    .outline-label {
      font-size: 12px;
      font-weight: 400;
    }
  }

  &.depth-3 {
    padding-left: 52px;
    color: var(--ds-text-muted);

    .fold-toggle {
      left: 36px;
    }

    .outline-label {
      font-size: 11.5px;
      font-weight: 400;
    }
  }

  &:hover {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);

    .fold-toggle {
      opacity: 1;
    }

    .outline-level {
      opacity: 0.5;
    }
  }

  &.is-active {
    background: var(--ds-active-bg);
    color: var(--ds-text-primary);

    &::before {
      content: '';
      position: absolute;
      left: 0;
      top: 6px;
      bottom: 6px;
      width: 2px;
      border-radius: 0 1px 1px 0;
      background: var(--ds-brand);
    }

    .outline-label {
      font-weight: 600;
    }
  }
}

.fold-toggle {
  position: absolute;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 15px;
  height: 18px;
  padding: 0;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-muted);
  opacity: 0.6;
  cursor: pointer;
  transition: transform 140ms ease, opacity 140ms ease, color 140ms ease;

  &.is-expanded {
    transform: rotate(90deg);
  }

  &:hover {
    color: var(--ds-text-primary);
  }
}

.outline-anchor {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  height: 30px;
  padding: 0;
  border: none;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.outline-label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  line-height: 1.4;
}

.outline-level {
  font-size: 10px;
  color: var(--ds-text-muted);
  opacity: 0;
  flex-shrink: 0;
  transition: opacity 130ms ease;
}

// =============== 克制空态 ===============
.pane-empty {
  padding: 10px 16px;
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.pane-scroll.is-attachments .pane-empty {
  padding: 12px 0;
}

.empty-primary {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.55;
  color: var(--ds-text-secondary);
}

.empty-secondary {
  margin: 0;
  font-size: 11.5px;
  line-height: 1.6;
  color: var(--ds-text-muted);
}

.empty-inline-link {
  margin-top: 6px;
  align-self: flex-start;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 6px 3px 0;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-primary);
  font: inherit;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  transition: color 140ms ease;

  &:hover:not(:disabled) {
    color: var(--ds-brand);
  }

  &:disabled {
    opacity: 0.4;
    cursor: not-allowed;
  }
}

// =============== 扁平附件清单 ===============
.att-summary-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 0 10px;
  margin-bottom: 4px;
  border-bottom: 1px solid var(--ds-border-subtle);
  font-size: 11.5px;
  color: var(--ds-text-muted);

  strong {
    color: var(--ds-text-primary);
    font-weight: 600;
  }
}

.att-list {
  list-style: none;
  margin: 0;
  padding: 0;
}

.att-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 0;
  border-bottom: 1px solid var(--ds-border-subtle);
  transition: background-color 140ms ease;

  &:last-child {
    border-bottom: none;
  }

  &:hover .att-ops {
    opacity: 1;
  }

  &.is-warning {
    .att-thumb {
      border-color: var(--ds-warning-border);
      color: var(--ds-warning);
    }

    .att-ops {
      opacity: 1;
    }
  }
}

.att-thumb {
  width: 28px;
  height: 28px;
  border-radius: 3px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-secondary);
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  flex-shrink: 0;

  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
}

.att-meta-col {
  flex: 1;
  min-width: 0;
}

.att-name {
  font-size: 12px;
  font-weight: 500;
  color: var(--ds-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.att-sub {
  margin-top: 1px;
  font-size: 11px;
  color: var(--ds-text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.att-flag.is-warn {
  color: var(--ds-warning);
  font-weight: 500;
}

.att-flag.is-danger {
  color: var(--ds-error);
  font-weight: 500;
}

.att-ops {
  display: inline-flex;
  align-items: center;
  gap: 1px;
  flex-shrink: 0;
  opacity: 0.48;
  transition: opacity 140ms ease;
}

.att-op-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  transition: background-color 140ms ease, color 140ms ease;

  &:hover:not(:disabled) {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &.is-accent {
    color: var(--ds-warning);
  }

  &.is-danger:hover:not(:disabled) {
    background: var(--ds-error-bg);
    color: var(--ds-error);
  }

  &:disabled {
    opacity: 0.4;
    cursor: not-allowed;
  }
}
</style>
