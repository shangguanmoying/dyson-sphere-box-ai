<script setup lang="ts">
import {
  Eye,
  FileEdit,
  FileText,
  MoreHorizontal,
  Pencil,
  RefreshCw,
  Search,
  Trash2,
  X,
} from '@lucide/vue'
import type {DropdownOption} from 'naive-ui'
import {computed, h, onDeactivated, ref, type Component, type VNode} from 'vue'
import ForumFeaturedBadge from './forum-featured-badge.vue'
import ForumPostCoverThumb from './forum-post-cover-thumb.vue'
import ForumQuietPostList from './forum-quiet-post-list.vue'
import type {ForumMySection} from '../../composables/forum/useForumState'
import type {
  ForumLocalDraftSummary,
  ForumMyOverview,
  ForumMyPostFilterStatus,
  ForumMyPostSummary,
  ForumPostStatus,
} from '../../types/forum'
import {formatFileSize} from '../../utils/format'

// =============== 我的主页创作管理主列表（帖子全生命周期 + 本地草稿箱） ===============
// 说明：嵌入本人主页左栏，整合原「我的帖子」全部管理能力：帖子/草稿箱切换、状态筛选、关键词搜索、
//       审核/下架说明、编辑重提、预览、删帖与草稿恢复/删除确认弹窗。
// 交互：每行点击封面或标题直达详情或草稿，编辑、查看与删除统一收纳进右侧「···」扩展菜单；删帖和删草稿均经明确二次确认弹窗。
// 边界：已下架（hidden）帖子仅支持私读与删除，不提供编辑入口；所有帖子行保持统一 16:9 封面槽位对齐（无封面/裂图回退统一哑光底图）。

const props = defineProps<{
  readonly section: ForumMySection
  readonly status: ForumMyPostFilterStatus
  readonly search: string
  readonly posts: ForumMyPostSummary[]
  readonly postsTotal: number
  readonly postsPage: number
  readonly postsPageSize: number
  readonly postsLoading: boolean
  readonly animatePosts: boolean
  readonly postsError: string
  readonly overview: ForumMyOverview | null
  readonly deletingPostId: number
  readonly localDrafts: ForumLocalDraftSummary[]
  readonly localDraftsLoading: boolean
}>()

const emit = defineEmits<{
  (event: 'update:section', section: ForumMySection): void
  (event: 'update:status', status: ForumMyPostFilterStatus): void
  (event: 'update:search', keyword: string): void
  (event: 'change-page', page: number): void
  (event: 'refresh'): void
  (event: 'open-compose'): void
  (event: 'open-post', item: ForumMyPostSummary): void
  (event: 'edit-post', postId: number): void
  (event: 'delete-post', postId: number): void
  (event: 'open-draft', draftId: number): void
  (event: 'delete-draft', draftId: number): void
}>()

const deleteTarget = ref<ForumMyPostSummary | null>(null)
const deleteDraftTarget = ref<ForumLocalDraftSummary | null>(null)

const postSkeletonRows = [
  {titleWidth: '64%', hasStatus: false, catWidth: '52px', hasReplies: true, hasStorage: true},
  {titleWidth: '52%', hasStatus: true, catWidth: '60px', hasReplies: false, hasStorage: false},
  {titleWidth: '72%', hasStatus: false, catWidth: '48px', hasReplies: true, hasStorage: true},
  {titleWidth: '58%', hasStatus: false, catWidth: '56px', hasReplies: true, hasStorage: false},
] as const

const draftSkeletonRows = [
  {titleWidth: '54%', excerptWidths: ['90%', '64%'], hasExtra: true},
  {titleWidth: '68%', excerptWidths: ['84%', '52%'], hasExtra: false},
  {titleWidth: '46%', excerptWidths: ['88%', '70%'], hasExtra: true},
] as const

onDeactivated(() => {
  deleteTarget.value = null
  deleteDraftTarget.value = null
})

const statusTabs = computed<Array<{key: ForumMyPostFilterStatus; label: string; count: number; alert?: boolean}>>(() => {
  const counts = props.overview?.postCounts
  return [
    {key: 'all', label: '全部', count: counts?.all ?? 0},
    {key: 'published', label: '已发布', count: counts?.published ?? 0},
    {key: 'pending', label: '审核中', count: counts?.pending ?? 0},
    {key: 'rejected', label: '未通过', count: counts?.rejected ?? 0, alert: (counts?.rejected ?? 0) > 0},
    {key: 'hidden', label: '已下架', count: counts?.hidden ?? 0},
  ]
})

function statusBadgeMeta(status: ForumPostStatus | string): {label: string; toneClass: string} | null {
  switch (status) {
    case 'pending':
      return {label: '审核中', toneClass: 'is-pending'}
    case 'rejected':
      return {label: '未通过', toneClass: 'is-rejected'}
    case 'hidden':
      return {label: '已下架', toneClass: 'is-hidden'}
    default:
      return null
  }
}

// =============== 行内更多菜单选项 ===============
// 说明：将帖子编辑/重提、查看/预览与删除操作统一收进右侧「···」扩展菜单，草稿箱沿用同一交互结构。
function renderMenuIcon(icon: Component): () => VNode {
  return () => h(icon, {size: 14})
}

function buildRowMenuOptions(item: ForumMyPostSummary): DropdownOption[] {
  const options: DropdownOption[] = []
  if (item.status !== 'hidden' && item.canEdit) {
    const editLabel = item.status === 'rejected'
      ? '修改并重提'
      : item.status === 'pending'
        ? '修改重提'
        : '编辑帖子'
    options.push({
      label: editLabel,
      key: 'edit',
      icon: renderMenuIcon(Pencil),
    })
  }
  options.push({
    label: item.status === 'published' ? '查看帖子' : item.status === 'hidden' ? '查看原内容' : '预览内容',
    key: 'view',
    icon: renderMenuIcon(Eye),
  })
  if (item.canDelete) {
    options.push({type: 'divider', key: 'divider-delete'})
    options.push({
      label: '删除帖子',
      key: 'delete',
      icon: renderMenuIcon(Trash2),
      props: {style: 'color: var(--ds-error);'},
    })
  }
  return options
}

function handleRowMenuSelect(key: string | number, item: ForumMyPostSummary): void {
  if (key === 'edit') {
    emit('edit-post', item.id)
  } else if (key === 'view') {
    emit('open-post', item)
  } else if (key === 'delete') {
    deleteTarget.value = item
  }
}

function buildDraftMenuOptions(): DropdownOption[] {
  return [
    {
      label: '继续编辑',
      key: 'edit',
      icon: renderMenuIcon(Pencil),
    },
    {type: 'divider', key: 'divider-delete'},
    {
      label: '删除草稿',
      key: 'delete',
      icon: renderMenuIcon(Trash2),
      props: {style: 'color: var(--ds-error);'},
    },
  ]
}

function handleDraftMenuSelect(key: string | number, draft: ForumLocalDraftSummary): void {
  if (key === 'edit') {
    emit('open-draft', draft.id)
  } else if (key === 'delete') {
    deleteDraftTarget.value = draft
  }
}

function handleDeleteModalShow(visible: boolean): void {
  if (!visible) deleteTarget.value = null
}

function handleDeleteDraftModalShow(visible: boolean): void {
  if (!visible) deleteDraftTarget.value = null
}

function confirmDeletePost(): void {
  const target = deleteTarget.value
  if (!target) return
  emit('delete-post', target.id)
  deleteTarget.value = null
}

function confirmDeleteDraft(): void {
  const target = deleteDraftTarget.value
  if (!target) return
  emit('delete-draft', target.id)
  deleteDraftTarget.value = null
}

function formatDateTime(raw?: string): string {
  if (!raw) return '—'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return raw
  const now = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  const hm = `${pad(date.getHours())}:${pad(date.getMinutes())}`
  if (date.toDateString() === now.toDateString()) return `今天 ${hm}`
  if (date.getFullYear() === now.getFullYear()) return `${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${hm}`
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}

function reasonText(item: ForumMyPostSummary): string {
  if (item.status === 'rejected') {
    return item.reviewReason || item.review?.reason || '审核未通过，请修改内容后重新提交。'
  }
  if (item.status === 'hidden') {
    return item.moderationReason || '该帖子已被版务隐藏，目前仅你本人可见，不可继续编辑。'
  }
  return ''
}

function onSearchInput(event: Event): void {
  const target = event.target as HTMLInputElement
  emit('update:search', target.value)
}
</script>

<template>
  <!-- ~ 本人主页左栏：帖子管理与本地草稿箱 -->
  <!-- * 说明：在「我的主页」左栏直接承接全部帖子（含已发布/审核中/未通过/已下架）与本地草稿箱管理 -->
  <!-- * 交互：顶部切换「我的帖子 / 草稿箱」，支持状态筛选、关键词搜索、行内编辑重提与确认删除 -->
  <!-- * 边界：草稿箱仅存本机 SQLite，不计入云端配额；已下架帖不提供编辑入口 -->
  <section class="studio-feed" aria-label="我的帖子与草稿箱">
    <header class="studio-feed-head">
      <div class="section-tabs" role="tablist" aria-label="创作分区">
        <button
          type="button"
          role="tab"
          class="section-tab"
          :class="{'is-active': section === 'posts'}"
          :aria-selected="section === 'posts'"
          @click="emit('update:section', 'posts')"
        >
          <FileText :size="15" aria-hidden="true" />
          <span>我的帖子</span>
          <span class="tab-count type-display">{{ overview?.postCounts.all ?? 0 }}</span>
        </button>

        <button
          type="button"
          role="tab"
          class="section-tab"
          :class="{'is-active': section === 'drafts'}"
          :aria-selected="section === 'drafts'"
          @click="emit('update:section', 'drafts')"
        >
          <FileEdit :size="15" aria-hidden="true" />
          <span>草稿箱</span>
          <span class="tab-count type-display">{{ localDrafts.length }}</span>
        </button>
      </div>

      <div class="studio-head-controls">
        <div v-if="section === 'posts'" class="search-pill">
          <Search :size="14" class="search-icon" aria-hidden="true" />
          <input
            :value="search"
            type="text"
            maxlength="120"
            placeholder="搜索标题或正文…"
            aria-label="搜索我的帖子"
            @input="onSearchInput"
            @keydown.esc.prevent="search && emit('update:search', '')"
          />
          <button
            v-if="search"
            type="button"
            class="search-clear"
            aria-label="清空搜索"
            @click="emit('update:search', '')"
          >
            <X :size="13" />
          </button>
        </div>
        <span v-else class="draft-storage-hint">保存在本机，不占用云端空间</span>

        <n-tooltip>
          <template #trigger>
            <n-button
              class="refresh-icon-btn"
              quaternary
              size="small"
              :loading="section === 'posts' ? postsLoading : localDraftsLoading"
              aria-label="刷新列表"
              @click="emit('refresh')"
            >
              <template #icon><RefreshCw :size="14" /></template>
            </n-button>
          </template>
          刷新
        </n-tooltip>
      </div>
    </header>

    <!-- 分区一：全生命周期帖子管理 -->
    <template v-if="section === 'posts'">
      <div class="status-bar" role="tablist" aria-label="帖子状态筛选">
        <button
          v-for="tab in statusTabs"
          :key="tab.key"
          type="button"
          role="tab"
          class="status-pill"
          :class="{'is-active': status === tab.key}"
          :aria-selected="status === tab.key"
          @click="emit('update:status', tab.key)"
        >
          <span>{{ tab.label }}</span>
          <span class="pill-count type-display" :class="{'is-alert': tab.alert}">{{ tab.count }}</span>
        </button>
      </div>

      <div v-if="postsError" class="feed-state">
        <p class="state-desc">{{ postsError }}</p>
        <n-button size="small" secondary @click="emit('refresh')">重新加载</n-button>
      </div>

      <ul v-else-if="postsLoading && posts.length === 0" class="manage-list" role="status" aria-label="正在加载我的帖子">
        <li v-for="(row, idx) in postSkeletonRows" :key="idx" class="manage-row is-skeleton" aria-hidden="true">
          <div class="manage-row-main">
            <div class="row-thumb is-static">
              <span class="skel-fill ds-skel ds-skel-soft" />
            </div>
            <div class="row-body">
              <div class="row-title-line">
                <span class="ds-skel ds-skel-strong" :style="{width: row.titleWidth, height: '16px'}" />
                <span v-if="row.hasStatus" class="ds-skel ds-skel-soft" style="width: 48px; height: 20px;" />
              </div>
              <div class="row-meta">
                <span class="ds-skel ds-skel-soft" :style="{width: row.catWidth, height: '12px'}" />
                <span class="dot">·</span>
                <span class="ds-skel ds-skel-soft" style="width: 96px; height: 12px;" />
                <template v-if="row.hasReplies">
                  <span class="dot">·</span>
                  <span class="ds-skel ds-skel-soft" style="width: 52px; height: 12px;" />
                </template>
                <template v-if="row.hasStorage">
                  <span class="dot">·</span>
                  <span class="ds-skel ds-skel-soft" style="width: 68px; height: 12px;" />
                </template>
              </div>
            </div>
            <div class="row-actions">
              <span class="skel-more-btn ds-skel ds-skel-soft ds-skel-round" />
            </div>
          </div>
        </li>
      </ul>

      <ForumQuietPostList v-else class="manage-list" :animate="animatePosts">
        <li v-if="posts.length === 0" key="empty" class="feed-state">
          <template v-if="search.trim()">
            <p class="state-title">没有找到与「{{ search.trim() }}」相关的帖子</p>
            <p class="state-desc">尝试缩短关键词，或切换回「全部」状态查看。</p>
            <n-button size="small" secondary @click="emit('update:search', '')">清空搜索</n-button>
          </template>
          <template v-else-if="status !== 'all'">
            <p class="state-title">当前状态下没有帖子</p>
            <n-button size="small" secondary @click="emit('update:status', 'all')">查看全部帖子</n-button>
          </template>
          <template v-else>
            <p class="state-title">你还没有发布过帖子</p>
            <p class="state-desc">分享你的戴森球蓝图、产线设计或实用模组给社区伙伴。</p>
            <n-button size="small" type="primary" @click="emit('open-compose')">发布第一篇帖子</n-button>
          </template>
        </li>
        <li
          v-for="item in posts"
          :key="item.id"
          class="manage-row"
          :class="{'is-featured': Boolean(item.isFeatured), 'ds-bracket-hover': Boolean(item.isFeatured)}"
        >
          <div class="manage-row-main">
            <div
              class="row-thumb"
              @click="emit('open-post', item)"
            >
              <ForumPostCoverThumb :resource-id="item.coverResourceId" />
            </div>

            <div class="row-body">
              <div class="row-title-line">
                <ForumFeaturedBadge
                  v-if="item.isFeatured"
                  size="xs"
                  :featured-at="item.featuredAt"
                />
                <button type="button" class="row-title-btn" @click="emit('open-post', item)">
                  {{ item.title }}
                </button>
                <span
                  v-if="statusBadgeMeta(item.status)"
                  class="row-status-tag"
                  :class="statusBadgeMeta(item.status)!.toneClass"
                >
                  {{ statusBadgeMeta(item.status)!.label }}
                </span>
              </div>

              <div class="row-meta">
                <span class="meta-item">{{ item.category?.name || '未分类' }}</span>
                <span class="meta-item">更新于 {{ formatDateTime(item.updatedAt || item.createdAt) }}</span>
                <span v-if="item.status === 'published'" class="meta-item">{{ item.replyCount }} 条回复</span>
                <span v-if="item.storageBytes > 0" class="meta-item">占用 {{ formatFileSize(item.storageBytes) }}</span>
              </div>
            </div>

            <div class="row-actions">
              <n-dropdown
                trigger="click"
                placement="bottom-end"
                :options="buildRowMenuOptions(item)"
                @select="(key: string | number) => handleRowMenuSelect(key, item)"
              >
                <button
                  type="button"
                  class="row-more-btn"
                  :disabled="deletingPostId === item.id"
                  title="更多操作"
                  aria-label="更多操作"
                >
                  <MoreHorizontal :size="16" />
                </button>
              </n-dropdown>
            </div>
          </div>

          <div
            v-if="reasonText(item)"
            class="row-reason"
            :class="item.status === 'rejected' ? 'is-rejected' : 'is-hidden'"
          >
            <span class="reason-prefix">{{ item.status === 'rejected' ? '未通过原因：' : '下架说明：' }}</span>
            <span>{{ reasonText(item) }}</span>
          </div>
        </li>
      </ForumQuietPostList>

      <footer v-if="postsTotal > postsPageSize" class="feed-pager">
        <n-pagination
          :page="postsPage"
          :page-size="postsPageSize"
          :item-count="postsTotal"
          @update:page="emit('change-page', $event)"
        />
      </footer>
    </template>

    <!-- 分区二：本地草稿箱 -->
    <template v-else>
      <ul v-if="localDraftsLoading && localDrafts.length === 0" class="manage-list" role="status" aria-label="正在加载草稿箱">
        <li v-for="(row, idx) in draftSkeletonRows" :key="idx" class="manage-row is-draft is-skeleton" aria-hidden="true">
          <div class="manage-row-main">
            <div class="row-body">
              <div class="row-title-line">
                <span class="ds-skel ds-skel-strong" :style="{width: row.titleWidth, height: '16px'}" />
              </div>
              <div class="skel-draft-excerpt">
                <span
                  v-for="(lineWidth, lineIdx) in row.excerptWidths"
                  :key="lineIdx"
                  class="ds-skel ds-skel-soft"
                  :style="{width: lineWidth, height: '13px'}"
                />
              </div>
              <div class="row-meta">
                <span class="ds-skel ds-skel-soft" style="width: 104px; height: 12px;" />
                <template v-if="row.hasExtra">
                  <span class="dot">·</span>
                  <span class="ds-skel ds-skel-soft" style="width: 56px; height: 12px;" />
                </template>
              </div>
            </div>
            <div class="row-actions">
              <span class="skel-more-btn ds-skel ds-skel-soft ds-skel-round" />
            </div>
          </div>
        </li>
      </ul>

      <div v-else-if="localDrafts.length === 0" class="feed-state">
        <p class="state-title">草稿箱为空</p>
        <p class="state-desc">在写帖子时点击「存草稿」，可随时回来继续完善后再发布。</p>
        <n-button size="small" secondary @click="emit('open-compose')">去写一篇帖子</n-button>
      </div>

      <ul v-else class="manage-list">
        <li v-for="draft in localDrafts" :key="draft.id" class="manage-row is-draft">
          <div class="manage-row-main">
            <div class="row-body">
              <div class="row-title-line">
                <button type="button" class="row-title-btn" @click="emit('open-draft', draft.id)">
                  {{ draft.title || '无标题草稿' }}
                </button>
              </div>
              <p v-if="draft.excerpt" class="draft-excerpt">{{ draft.excerpt }}</p>
              <div class="row-meta">
                <span class="meta-item">保存于 {{ formatDateTime(draft.updatedAt) }}</span>
                <span v-if="draft.hasCover" class="meta-item">已选封面</span>
                <span v-if="draft.resourceSummary" class="meta-item">{{ draft.resourceSummary }}</span>
              </div>
            </div>

            <div class="row-actions">
              <n-dropdown
                trigger="click"
                placement="bottom-end"
                :options="buildDraftMenuOptions()"
                @select="(key: string | number) => handleDraftMenuSelect(key, draft)"
              >
                <button
                  type="button"
                  class="row-more-btn"
                  title="更多操作"
                  aria-label="更多操作"
                >
                  <MoreHorizontal :size="16" />
                </button>
              </n-dropdown>
            </div>
          </div>
        </li>
      </ul>
    </template>

    <!-- 删帖确认弹窗 -->
    <n-modal
      :show="Boolean(deleteTarget)"
      preset="card"
      title="确认删除帖子"
      style="width: min(92vw, 430px);"
      @update:show="handleDeleteModalShow"
    >
      <div v-if="deleteTarget" class="confirm-body">
        <p>确定要永久删除帖子<strong>「{{ deleteTarget.title }}」</strong>吗？</p>
        <p class="confirm-note">
          删除后内容无法恢复
          <template v-if="deleteTarget.replyCount > 0">，该帖下的 {{ deleteTarget.replyCount }} 条回复也会一并移除</template>
          <template v-if="deleteTarget.storageBytes > 0">，并立即释放 {{ formatFileSize(deleteTarget.storageBytes) }} 托管空间</template>
          。
        </p>
      </div>
      <template #footer>
        <div class="confirm-footer">
          <n-button secondary @click="deleteTarget = null">取消</n-button>
          <n-button type="error" @click="confirmDeletePost">确认删除</n-button>
        </div>
      </template>
    </n-modal>

    <!-- 删草稿确认弹窗 -->
    <n-modal
      :show="Boolean(deleteDraftTarget)"
      preset="card"
      title="删除本地草稿"
      style="width: min(92vw, 400px);"
      @update:show="handleDeleteDraftModalShow"
    >
      <div v-if="deleteDraftTarget" class="confirm-body">
        <p>确定要删除本地草稿<strong>「{{ deleteDraftTarget.title || '无标题草稿' }}」</strong>吗？</p>
        <p class="confirm-note">仅删除此草稿记录，不会影响硬盘上的原始本地文件。</p>
      </div>
      <template #footer>
        <div class="confirm-footer">
          <n-button secondary @click="deleteDraftTarget = null">取消</n-button>
          <n-button type="error" @click="confirmDeleteDraft">删除草稿</n-button>
        </div>
      </template>
    </n-modal>
  </section>
</template>

<style scoped lang="scss">
// =============== 容器尺寸自适应声明 ===============
// 说明：按左栏实际可用宽度响应（兼顾侧边栏展开/收起与窗口缩放），避免视口断点失准。
.studio-feed {
  container-type: inline-size;
  container-name: studio-feed;
  min-width: 0;
}

.studio-feed-head {
  display: flex;
  align-items: stretch;
  justify-content: space-between;
  gap: 16px;
  padding: 0 20px;
  min-height: 52px;
  border-bottom: 1px solid var(--ds-border-subtle);
}

.section-tabs {
  display: inline-flex;
  align-items: stretch;
  gap: 4px;
  flex-shrink: 0;
  min-width: 0;
}

.section-tab {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 52px;
  padding: 0 10px;
  border: none;
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 14px;
  font-weight: 500;
  white-space: nowrap;
  flex-shrink: 0;
  cursor: pointer;
  transition: color 140ms ease;

  &:hover {
    color: var(--ds-text-primary);
  }

  &.is-active {
    color: var(--ds-text-primary);
    font-weight: 700;

    .tab-count {
      background: var(--ds-active-bg);
      color: var(--ds-brand);
    }

    &::after {
      content: '';
      position: absolute;
      left: 8px;
      right: 8px;
      bottom: -1px;
      height: 2px;
      background: var(--ds-brand);
      border-radius: 1px;
    }
  }
}

.tab-count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  border-radius: 3px;
  background: var(--ds-hover-bg);
  font-size: 11.5px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  line-height: 1;
  color: var(--ds-text-muted);
  transition: background-color 140ms ease, color 140ms ease;
}

.studio-head-controls {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  flex: 1;
  min-width: 0;
  padding: 10px 0;
}

.draft-storage-hint {
  font-size: 12px;
  color: var(--ds-text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  min-width: 0;
}

.search-pill {
  display: inline-flex;
  align-items: center;
  width: clamp(168px, 34cqi, 240px);
  max-width: 100%;
  height: 30px;
  padding: 0 8px 0 9px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: transparent;
  transition: border-color 140ms ease;

  &:focus-within {
    border-color: var(--ds-brand);

    .search-icon {
      color: var(--ds-brand);
    }
  }

  input {
    flex: 1;
    min-width: 0;
    border: none;
    outline: none;
    background: transparent;
    color: var(--ds-text-primary);
    font: inherit;
    font-size: 12.5px;
    padding: 0 6px;

    &::placeholder {
      color: var(--ds-text-muted);
    }
  }
}

.search-icon {
  color: var(--ds-text-muted);
  flex-shrink: 0;
  transition: color 140ms ease;
}

.search-clear {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-muted);
  flex-shrink: 0;
  cursor: pointer;

  &:hover {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }
}

.refresh-icon-btn {
  width: 30px;
  height: 30px;
  padding: 0;
  flex-shrink: 0;
}

// =============== 状态软筛选栏 ===============
.status-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 6px;
  padding: 10px 20px;
  border-bottom: 1px solid var(--ds-border-subtle);
}

.status-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 28px;
  padding: 0 10px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 12.5px;
  white-space: nowrap;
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
  }
}

.pill-count {
  display: inline-flex;
  align-items: center;
  font-size: 11.5px;
  font-variant-numeric: tabular-nums;
  line-height: 1;
  color: var(--ds-text-muted);

  &.is-alert {
    color: var(--ds-error);
    font-weight: 700;
  }
}

// =============== 帖子管理行 ===============
.manage-list {
  list-style: none;
  margin: 0;
  padding: 0;
}

.manage-row {
  position: relative;
  display: flex;
  flex-direction: column;
  padding: 15px 20px;
  border-bottom: 1px solid var(--ds-border-subtle);
  transition: background-color 140ms ease;

  &:last-child {
    border-bottom: none;
  }

  &:hover {
    background: var(--ds-hover-bg);
  }

  // 精华帖行（方案 A · 星环铭牌）：克制星金底晕 + 复用全局圆角流光括角，与状态标签清晰共存且摒弃左侧竖线。
  &.is-featured {
    --bracket-color: var(--ds-featured-accent);
    --bracket-size: 18px;
    background: var(--ds-featured-surface-bg);

    &::after {
      --bracket-len: 9px;
      z-index: 2;
    }

    &:hover,
    &:focus-within {
      background: var(--ds-featured-surface-hover-bg);

      &::after {
        --bracket-len: var(--bracket-size);
      }
    }

    .row-thumb {
      border-color: var(--ds-featured-border);
      box-shadow: var(--ds-featured-glow);
    }
  }

  &.is-draft .manage-row-main {
    align-items: flex-start;
  }

  &.is-skeleton:hover {
    background: transparent;
  }
}

.manage-row-main {
  display: flex;
  align-items: center;
  gap: 16px;
  min-width: 0;
}

.row-thumb {
  position: relative;
  width: 108px;
  aspect-ratio: 16 / 9;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  overflow: hidden;
  background: var(--ds-bg-panel);
  flex-shrink: 0;
  cursor: pointer;

  &.is-static {
    cursor: default;
  }
}

.skel-fill {
  width: 100%;
  height: 100%;
  border-radius: 0;
}

.skel-draft-excerpt {
  margin-top: 8px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.skel-more-btn {
  width: 30px;
  height: 30px;
}

.row-body {
  flex: 1;
  min-width: 0;
}

.row-title-line {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  min-width: 0;
}

.row-title-btn {
  min-width: 0;
  border: none;
  padding: 0;
  background: transparent;
  color: var(--ds-text-primary);
  font: inherit;
  font-size: 15.5px;
  font-weight: 600;
  line-height: 1.45;
  text-align: left;
  word-break: break-word;
  cursor: pointer;
  transition: color 140ms ease;

  &:hover {
    color: var(--ds-brand);
  }
}

.row-status-tag {
  display: inline-flex;
  align-items: center;
  height: 20px;
  padding: 0 7px;
  border-radius: 3px;
  font-size: 11.5px;
  font-weight: 500;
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
    background: var(--ds-active-bg);
    color: var(--ds-text-muted);
  }
}

.row-meta {
  margin-top: 6px;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 3px 5px;
  font-size: 12px;
  color: var(--ds-text-muted);
}

.meta-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  white-space: nowrap;

  & + &::before {
    content: '·';
    opacity: 0.6;
  }
}

.dot {
  opacity: 0.6;
}

.draft-excerpt {
  margin: 6px 0 0;
  font-size: 13.5px;
  line-height: 1.6;
  color: var(--ds-text-secondary);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.row-reason {
  margin-top: 10px;
  padding: 8px 12px;
  border-radius: 3px;
  border-left: 3px solid var(--ds-border-default);
  background: var(--ds-bg-panel);
  font-size: 12.5px;
  line-height: 1.55;
  color: var(--ds-text-secondary);

  &.is-rejected {
    border-left-color: var(--ds-error);
    background: var(--ds-error-bg);
    color: var(--ds-error);
  }

  &.is-hidden {
    border-left-color: var(--ds-text-muted);
  }
}

.reason-prefix {
  font-weight: 600;
}

.row-actions {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
}

.row-more-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border: 1px solid transparent;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  transition: background-color 140ms ease, border-color 140ms ease, color 140ms ease;

  &:hover:enabled {
    border-color: var(--ds-border-subtle);
    background: var(--ds-bg-panel);
    color: var(--ds-text-primary);
  }

  &:disabled {
    opacity: 0.45;
    cursor: default;
  }
}

.feed-state {
  padding: 48px 24px;
  text-align: center;
}

.state-title {
  margin: 0 0 6px;
  font-size: 15px;
  font-weight: 600;
  color: var(--ds-text-primary);
}

.state-desc {
  margin: 0 0 14px;
  font-size: 13px;
  color: var(--ds-text-muted);
}

.feed-pager {
  display: flex;
  justify-content: center;
  padding: 16px 20px;
  border-top: 1px solid var(--ds-border-subtle);
}

.confirm-body {
  font-size: 13.5px;
  line-height: 1.65;
  color: var(--ds-text-primary);

  p {
    margin: 0;
  }
}

.confirm-note {
  margin-top: 8px !important;
  font-size: 12.5px;
  color: var(--ds-text-muted);
}

.confirm-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

// =============== 不同容器宽度下的头部与列表排版 ===============
// 说明：中窄宽度切换为两层平铺头部（上层分区标签带底边线、下层无框同底搜索行），去除多余背景层次与套框。
@container studio-feed (max-width: 540px) {
  .studio-feed-head {
    flex-direction: column;
    align-items: stretch;
    justify-content: flex-start;
    gap: 0;
    min-height: 0;
    padding: 0;
  }

  .section-tabs {
    width: 100%;
    padding: 0 16px;
    border-bottom: 1px solid var(--ds-border-subtle);
  }

  .section-tab {
    height: 46px;
    padding: 0 10px;
  }

  .studio-head-controls {
    width: 100%;
    justify-content: space-between;
    padding: 7px 16px;
    background: transparent;
    transition: box-shadow 140ms ease;

    &:focus-within {
      box-shadow: inset 0 -1px 0 var(--ds-brand);
    }
  }

  .search-pill {
    flex: 1;
    width: auto;
    height: 32px;
    padding: 0;
    border: none;
    border-radius: 0;
    background: transparent;
  }

  .draft-storage-hint {
    flex: 1;
  }

  .status-bar {
    padding: 9px 16px;
    gap: 4px;
  }

  .status-pill {
    height: 27px;
    padding: 0 9px;
  }

  .manage-row {
    padding: 14px 16px;
  }

  .manage-row-main {
    gap: 12px;
  }

  .row-thumb {
    width: 96px;
  }

  .feed-pager {
    padding-left: 16px;
    padding-right: 16px;
  }
}

@container studio-feed (max-width: 400px) {
  .section-tabs {
    padding: 0 12px;
    gap: 2px;
  }

  .section-tab {
    height: 44px;
    padding: 0 8px;
    gap: 5px;
    font-size: 13.5px;
  }

  .studio-head-controls {
    padding: 6px 12px;
  }

  .status-bar {
    padding: 8px 12px;
    flex-wrap: nowrap;
    overflow-x: auto;
    scrollbar-width: none;

    &::-webkit-scrollbar {
      display: none;
    }
  }

  .status-pill {
    flex-shrink: 0;
    padding: 0 8px;
  }

  .manage-row {
    padding: 12px;
  }

  .manage-row-main {
    gap: 10px;
  }

  .row-thumb {
    width: 80px;
  }

  .feed-pager {
    padding-left: 12px;
    padding-right: 12px;
  }
}
</style>
