<script setup lang="ts">
import {CornerDownRight, ShieldCheck} from '@lucide/vue'
import type {InputInst} from 'naive-ui'
import {computed, nextTick, ref, watch} from 'vue'

import {formatFeedbackTime, reviewLabels, type Entry, type EntryKind, type StarDetail} from '../../types/feedback'
import StarAvatar from './star-avatar.vue'

const props = withDefaults(defineProps<{
  detail: StarDetail
  busy: boolean
  highlighted: string
  /** 作者可编辑正文：开启后双击正文进入就地编辑。 */
  editable?: boolean
  editing?: boolean
  editBody?: string
  editInvalid?: boolean
  editDisabled?: boolean
}>(), {
  editable: false,
  editing: false,
  editBody: '',
  editInvalid: false,
  editDisabled: false,
})

const emit = defineEmits<{
  page: [value: number]
  edit: []
  text: [value: string]
  submit: []
  cancelEdit: []
}>()

// =============== 正文就地编辑 ===============
// 说明：作者双击（或聚焦后按 Enter）正文即把正文原位换成文本框，不再占用顶栏图标；提交条仍由底部输入栏承担。
// 交互：Ctrl/Cmd + Enter 提交，Escape 收起编辑并保留草稿（不关闭整张卡片）。
// 边界：只在 editable 时响应；双击时阻止浏览器选中单词，避免进入编辑前闪一下选区。
const editorRef = ref<InputInst>()

function onBodyMouseDown(event: MouseEvent): void {
  if (props.editable && event.detail > 1) event.preventDefault()
}

function onEditKeydown(event: KeyboardEvent): void {
  if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') {
    event.preventDefault()
    if (!props.editDisabled) emit('submit')
  } else if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    if (!props.editDisabled) emit('cancelEdit')
  }
}

watch(() => props.editing, async (on) => {
  if (!on) return
  await nextTick()
  editorRef.value?.focus()
})

// =============== 讨论分组与去重 ===============
// 说明：置顶分组有数量上限，翻页时把超出上限的同类条目合并到对应分组并按 ID 去重。
const allReplies = computed(() => props.detail.replies.list ?? [])
function groupedReplies(kind: EntryKind, pinned: Entry[] | null | undefined): Entry[] {
  const group = new Map((pinned ?? []).map((entry) => [entry.id, entry]))
  for (const entry of allReplies.value) if (entry.kind === kind) group.set(entry.id, entry)
  return [...group.values()]
}

const official = computed(() => groupedReplies('official', props.detail.officialReplies))
const supplements = computed(() => groupedReplies('supplement', props.detail.supplements).sort((left, right) =>
  left.createdAt.localeCompare(right.createdAt) || left.id.length - right.id.length || left.id.localeCompare(right.id)))
const comments = computed(() => groupedReplies('comment', []))
const lastPage = computed(() => Math.max(1, Math.ceil((props.detail.replies.total || 0) / Math.max(1, props.detail.replies.pageSize || 1))))

function isAnonymousName(name: string | undefined): boolean {
  const trimmed = name?.trim() ?? ''
  return !trimmed || trimmed === '匿名' || trimmed === '匿名玩家'
}

watch(() => props.highlighted, async (id) => {
  if (!id) return
  await nextTick()
  document.getElementById('feedback-entry-' + id)?.scrollIntoView({block: 'nearest'})
}, {immediate: true})
</script>

<template>
  <!-- ~ 纯净阅读正文与作者补充 -->
  <!-- * 说明：所有互动与管理图标已归位至顶栏工具区与底栏评论条，中部完全留给正文、官方回应与简洁评论，避免多层分隔线切割空间。 -->
  <!-- * 交互：消息提醒深链自动滚动并高亮对应条目；多页留言仅在超出单页时展示轻量分页器。 -->
  <!-- * 依赖：StarDetail 正文、官方回应、作者补充与分页留言。 -->
  <!-- * 边界：无留言时不占用多余空占位行，底部输入条自身即构成自然引导。 -->
  <article
    class="feedback-post"
    :id="'feedback-entry-' + detail.original.id"
    :class="{'entry-highlight': highlighted === detail.original.id}"
  >
    <n-input
      v-if="editing"
      ref="editorRef"
      class="post-editor"
      type="textarea"
      size="small"
      :value="editBody"
      :autosize="{minRows: 3, maxRows: 10}"
      :input-props="{'aria-label': '编辑正文', 'aria-describedby': 'star-composer-count'}"
      :status="editInvalid ? 'error' : undefined"
      :disabled="editDisabled"
      placeholder="修改反馈正文…（Ctrl+Enter 提交，Esc 收起）"
      @update:value="emit('text', $event)"
      @keydown="onEditKeydown"
    />
    <p
      v-else
      class="post-body"
      :class="{'is-editable': editable}"
      :tabindex="editable ? 0 : undefined"
      :title="editable ? '双击编辑正文' : undefined"
      :aria-keyshortcuts="editable ? 'Enter' : undefined"
      @mousedown="onBodyMouseDown"
      @dblclick="editable && emit('edit')"
      @keydown.enter.self.prevent="editable && emit('edit')"
    >{{ detail.original.body }}</p>
    <p v-if="detail.reviewReason" class="entry-reason">审核说明 · {{ detail.reviewReason }}</p>

    <div v-if="supplements.length" class="supplement-list">
      <div
        v-for="entry of supplements"
        :key="entry.id"
        :id="'feedback-entry-' + entry.id"
        class="supplement-item"
        :class="{'entry-highlight': highlighted === entry.id}"
      >
        <div class="supplement-meta">
          <CornerDownRight :size="12" class="supplement-icon" aria-hidden="true" />
          <span class="supplement-label">作者补充</span>
          <span class="meta-time">{{ formatFeedbackTime(entry.createdAt) }}</span>
          <span v-if="entry.reviewState !== 'approved'" class="state-chip">{{ reviewLabels[entry.reviewState] }}</span>
        </div>
        <p class="supplement-body">{{ entry.body }}</p>
        <p v-if="entry.reviewReason" class="entry-reason">审核说明 · {{ entry.reviewReason }}</p>
      </div>
    </div>
  </article>

  <!-- ~ 开发组官方回应（仅存在时呈现） -->
  <section v-if="official.length" class="official-section" aria-label="开发组回应">
    <article
      v-for="entry of official"
      :key="entry.id"
      :id="'feedback-entry-' + entry.id"
      class="official-item"
      :class="{'entry-highlight': highlighted === entry.id}"
    >
      <div class="official-meta">
        <span class="official-who">
          <ShieldCheck :size="13" class="official-icon" aria-hidden="true" />
          <strong>{{ entry.displayName || '开发组' }}</strong>
          <span class="official-tag">官方回应</span>
        </span>
        <span class="meta-time">{{ formatFeedbackTime(entry.createdAt) }}</span>
      </div>
      <p class="official-body">{{ entry.body }}</p>
      <p v-if="entry.reviewReason" class="entry-reason">审核说明 · {{ entry.reviewReason }}</p>
    </article>
  </section>

  <!-- ~ 简洁评论流（仅存在留言时呈现，去掉冗余标题行与空状态占位行） -->
  <section v-if="comments.length" class="comment-section" aria-label="玩家留言">
    <ul class="comment-list">
      <li
        v-for="entry of comments"
        :key="entry.id"
        :id="'feedback-entry-' + entry.id"
        class="comment-item"
        :class="{'entry-highlight': highlighted === entry.id}"
      >
        <span class="comment-avatar" aria-hidden="true">
          <StarAvatar
            :identity="entry.id"
            :anonymous="isAnonymousName(entry.displayName)"
            :source="entry.avatar || entry.headerImg || ''"
          />
        </span>
        <div class="comment-content">
          <div class="comment-meta">
            <span class="comment-author-wrap">
              <strong class="comment-author">{{ entry.displayName || '匿名玩家' }}</strong>
              <span v-if="entry.reviewState !== 'approved'" class="state-chip">{{ reviewLabels[entry.reviewState] }}</span>
            </span>
            <span class="meta-time">{{ formatFeedbackTime(entry.createdAt) }}</span>
          </div>
          <p class="comment-body">{{ entry.body }}</p>
          <p v-if="entry.reviewReason" class="entry-reason">审核说明 · {{ entry.reviewReason }}</p>
        </div>
      </li>
    </ul>

    <n-pagination
      v-if="lastPage > 1"
      size="small"
      class="comment-pages"
      :page="detail.replies.page"
      :page-count="lastPage"
      :page-slot="5"
      :disabled="busy"
      @update:page="emit('page', $event)"
    />
  </section>
</template>

<style scoped lang="scss">
// =============== 正文与作者补充 ===============
.feedback-post {
  padding: 0;
}

.post-body {
  margin: 0;
  color: var(--ds-text-primary);
  font-size: 14.5px;
  line-height: 1.76;
  white-space: pre-wrap;
  overflow-wrap: anywhere;

  // 可编辑：悬停给一层极浅底色提示「这里能双击」，不引入额外图标。
  &.is-editable {
    margin: -4px -8px;
    padding: 4px 8px;
    border-radius: 4px;
    cursor: text;
    transition: background-color 140ms ease;

    &:hover {
      background: var(--ds-hover-bg);
    }

    &:focus-visible {
      outline: 2px solid var(--ds-brand);
      outline-offset: 1px;
    }
  }
}

@media (prefers-reduced-motion: reduce) {
  .post-body.is-editable {
    transition: none;
  }
}

.entry-reason {
  margin: 8px 0 0;
  padding-left: 10px;
  border-left: 2px solid var(--ds-error);
  color: var(--ds-error);
  font-size: 12.5px;
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.supplement-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: 12px;
}

.supplement-item {
  padding: 2px 0 2px 10px;
  border-left: 2px solid var(--ds-border-default);
}

.supplement-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 2px;
  font-size: 11.5px;
}

.supplement-icon {
  color: var(--ds-text-muted);
}

.supplement-label {
  color: var(--ds-text-secondary);
  font-weight: 600;
}

.supplement-body {
  margin: 0;
  color: var(--ds-text-secondary);
  font-size: 13.5px;
  line-height: 1.64;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

// =============== 开发组官方回应 ===============
.official-section {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: 14px;
}

.official-item {
  padding: 10px 12px;
  border-left: 2px solid var(--ds-warning);
  border-radius: 0 4px 4px 0;
  background: var(--ds-warning-bg);
}

.official-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 4px;
  font-size: 12px;
}

.official-who {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--ds-text-primary);
  strong {
    font-weight: 600;
  }
}

.official-icon {
  color: var(--ds-warning);
}

.official-tag {
  padding: 0 5px;
  border-radius: 3px;
  background: color-mix(in srgb, var(--ds-warning) 18%, transparent);
  color: var(--ds-warning);
  font-size: 10.5px;
  font-weight: 600;
  line-height: 1.55;
}

.official-body {
  margin: 0;
  color: var(--ds-text-primary);
  font-size: 13.5px;
  line-height: 1.65;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

// =============== 简洁评论流 ===============
.comment-section {
  margin-top: 14px;
  padding-top: 6px;
  border-top: 1px solid var(--ds-border-subtle);
}

.comment-list {
  list-style: none;
  margin: 0;
  padding: 0;
}

.comment-item {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  padding: 8px 0;

  & + .comment-item {
    border-top: 1px solid var(--ds-border-subtle);
  }
}

.comment-avatar {
  flex: none;
  width: 24px;
  height: 24px;
  margin-top: 1px;
  overflow: hidden;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 50%;
  background: var(--ds-bg-panel-elevated);
}

.comment-content {
  flex: 1;
  min-width: 0;
}

.comment-meta {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 2px;
}

.comment-author-wrap {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  min-width: 0;
}

.comment-author {
  color: var(--ds-text-primary);
  font-size: 12.5px;
  font-weight: 600;
}

.meta-time {
  flex: none;
  color: var(--ds-text-muted);
  font-size: 11px;
}

.state-chip {
  padding: 0 5px;
  border-radius: 3px;
  background: var(--ds-hover-bg);
  color: var(--ds-text-muted);
  font-size: 10.5px;
  line-height: 1.5;
}

.comment-body {
  margin: 0;
  color: color-mix(in srgb, var(--ds-text-primary) 88%, transparent);
  font-size: 13px;
  line-height: 1.58;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.entry-highlight {
  padding-left: 10px;
  border-left: 2px solid var(--ds-warning);
  border-radius: 0 4px 4px 0;
  background: var(--ds-warning-bg);
}

.comment-pages {
  justify-content: center;
  margin-top: 8px;
}
</style>
