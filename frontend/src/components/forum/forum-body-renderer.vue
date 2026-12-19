<script setup lang="ts">
import {AlertTriangle, FileArchive, FileCode2, Film, Image as ImageIcon, Package} from '@lucide/vue'
import {computed} from 'vue'
import {BrowserOpenURL} from '../../../wailsjs/runtime/runtime'
import type {ForumBodyBlock, ForumDraftBindings, ForumMentionUser, ForumResource} from '../../types/forum'
import {
  buildForumPreviewSegments,
  buildForumReadingSegments,
  isImageResourceSlot,
  isNumericResourceSlot,
} from '../../utils/forum-markdown'
import {formatFileSize} from '../../utils/format'
import ForumResourceCard from './forum-resource-card.vue'

const props = defineProps<{
  body: string
  bodyFormat?: string
  bodyBlocks?: ForumBodyBlock[]
  resources?: ForumResource[]
  mentions?: ForumMentionUser[]
  currentUserId?: number
  busyAction?: string
  allowTextStyle?: boolean
  previewBindings?: ForumDraftBindings
}>()

const emit = defineEmits<{
  (event: 'open-author', userId: number): void
  (event: 'copy-blueprint', resource: ForumResource): void
  (event: 'import-blueprint', resource: ForumResource): void
  (event: 'import-save', resource: ForumResource): void
  (event: 'import-mod', resource: ForumResource): void
  (event: 'open-thunderstore', resource: ForumResource): void
  (event: 'report-resource', resource: ForumResource): void
}>()

const isMarkdown = computed(() => props.bodyFormat === 'markdown')
const segments = computed(() => (
  isMarkdown.value
    ? props.previewBindings
      ? buildForumPreviewSegments(props.body, props.previewBindings, props.mentions, props.currentUserId, props.allowTextStyle)
      : buildForumReadingSegments(props.body, props.bodyBlocks, props.resources, props.mentions, props.currentUserId, props.allowTextStyle)
    : []
))

// 拦截正文中的 @ 提及胶囊与安全外链点击：提及跳转作者主页，外链改由桌面系统浏览器打开。
function handleMarkdownClick(event: MouseEvent): void {
  const target = event.target as HTMLElement | null
  const mentionEl = target?.closest('[data-forum-mention]') as HTMLElement | null
  if (mentionEl) {
    event.preventDefault()
    const userId = Number(mentionEl.getAttribute('data-forum-mention') || '0')
    if (Number.isSafeInteger(userId) && userId > 0) {
      emit('open-author', userId)
    }
    return
  }
  const anchor = target?.closest('a[data-forum-link]') as HTMLAnchorElement | null
  if (!anchor) return
  event.preventDefault()
  const href = anchor.getAttribute('data-forum-link') || anchor.getAttribute('href') || ''
  if (/^https?:\/\//i.test(href)) {
    BrowserOpenURL(href)
  }
}

interface PreviewSlotCard {
  readonly kind: 'blueprint' | 'mod' | 'save' | 'image' | 'video' | 'unbound'
  readonly kindLabel: string
  readonly title: string
  readonly parts: readonly {readonly text: string; readonly mono?: boolean}[]
  readonly unbound?: boolean
}

// 将源码分屏预览里的资源槽位解析为与正文阅读态同源的工坊附件条，避免裸露 [[resource:...]] 内部键名。
function resolvePreviewSlot(slot: string, bound: boolean): PreviewSlotCard {
  const b = props.previewBindings
  if (b && slot === 'blueprint' && b.blueprint) {
    const bp = b.blueprint
    return {
      kind: 'blueprint',
      kindLabel: '蓝图',
      title: bp.name || '未命名蓝图',
      parts: bp.mode === 'file'
        ? [{text: 'TXT 文件'}, ...((bp.file?.size ?? 0) > 0 ? [{text: formatFileSize(bp.file?.size ?? 0), mono: true}] : [])]
        : [{text: '内联编码'}, {text: `${bp.blueprintCode?.length ?? 0} 字符`, mono: true}],
    }
  }
  if (b && slot === 'mod' && b.mod) {
    const mod = b.mod
    const coord = [mod.namespace, mod.packageName].filter(Boolean).join('/')
    return {
      kind: 'mod',
      kindLabel: '模组',
      title: mod.label || coord || '模组资源',
      parts: mod.mode === 'file'
        ? [{text: 'ZIP 压缩包'}, ...((mod.file?.size ?? 0) > 0 ? [{text: formatFileSize(mod.file?.size ?? 0), mono: true}] : [])]
        : [coord ? {text: coord, mono: true} : {text: 'Thunderstore'}, mod.version ? {text: `v${mod.version}`, mono: true} : {text: '最新版'}],
    }
  }
  if (b && slot === 'save' && b.save) {
    return {
      kind: 'save',
      kindLabel: '存档',
      title: b.save.name,
      parts: [{text: 'DSV 主存档'}, ...(b.save.size > 0 ? [{text: formatFileSize(b.save.size), mono: true}] : [])],
    }
  }
  if (b && slot === 'video' && b.video) {
    return {
      kind: 'video',
      kindLabel: '视频',
      title: b.video.name,
      parts: [{text: 'MP4 视频'}, ...(b.video.size > 0 ? [{text: formatFileSize(b.video.size), mono: true}] : [])],
    }
  }
  if (b && isImageResourceSlot(slot) && b.images[slot]) {
    const img = b.images[slot]
    return {
      kind: 'image',
      kindLabel: '图片',
      title: img.name,
      parts: img.size > 0 ? [{text: formatFileSize(img.size), mono: true}] : [],
    }
  }
  if (b && isNumericResourceSlot(slot) && b.remote?.[slot]) {
    const res = b.remote[slot]
    const size = res.size ?? 0
    if (res.type === 'blueprint') {
      return {
        kind: 'blueprint',
        kindLabel: '蓝图',
        title: res.name || '已附带蓝图',
        parts: res.source === 'inline' ? [{text: '内联编码'}] : [{text: 'TXT 文件'}, ...(size > 0 ? [{text: formatFileSize(size), mono: true}] : [])],
      }
    }
    if (res.type === 'mod') {
      const coord = [res.namespace, res.packageName].filter(Boolean).join('/')
      return {
        kind: 'mod',
        kindLabel: '模组',
        title: res.name || coord || '已附带模组',
        parts: res.source === 'thunderstore'
          ? [coord ? {text: coord, mono: true} : {text: 'Thunderstore'}, res.version ? {text: `v${res.version}`, mono: true} : {text: '最新版'}]
          : [{text: 'ZIP 压缩包'}, ...(size > 0 ? [{text: formatFileSize(size), mono: true}] : [])],
      }
    }
    if (res.type === 'save') {
      return {
        kind: 'save',
        kindLabel: '存档',
        title: res.name || '已附带存档',
        parts: [{text: 'DSV 主存档'}, ...(size > 0 ? [{text: formatFileSize(size), mono: true}] : [])],
      }
    }
    return {
      kind: res.type === 'video' ? 'video' : 'image',
      kindLabel: res.type === 'video' ? '视频' : '图片',
      title: res.name || '已附带媒体',
      parts: size > 0 ? [{text: formatFileSize(size), mono: true}] : [],
    }
  }
  return {
    kind: 'unbound',
    kindLabel: bound ? '资源' : '未绑定',
    title: bound ? `已绑定资源 (${slot})` : `未绑定资源槽位 (${slot})`,
    parts: [{text: slot, mono: true}],
    unbound: !bound,
  }
}

function columnGridStyle(leftRatio: number): Record<string, string> {
  const left = Math.min(75, Math.max(25, Math.round(leftRatio || 50)))
  return {
    '--forum-col-left': `${left}fr`,
    '--forum-col-right': `${100 - left}fr`,
  }
}

function handleMarkdownKeydown(event: KeyboardEvent): void {
  if (event.key !== 'Enter' && event.key !== ' ') return
  const target = event.target as HTMLElement | null
  const mentionEl = target?.closest('[data-forum-mention]') as HTMLElement | null
  if (!mentionEl) return
  event.preventDefault()
  const userId = Number(mentionEl.getAttribute('data-forum-mention') || '0')
  if (Number.isSafeInteger(userId) && userId > 0) {
    emit('open-author', userId)
  }
}
</script>

<template>
  <!-- ~ 论坛正文阅读渲染器 -->
  <!-- * 说明：Markdown 帖全文解析并按 bodyBlocks 确认位置插入资源卡；旧版纯文本帖按原文+底部附件列表渲染 -->
  <!-- * 交互：点击外链由系统浏览器打开，点击资源卡触发复制/导入/市场/举报 -->
  <!-- * 边界：HTML 片段已经 DOMPurify 净化，禁用原始 HTML 与外部图片直连 -->
  <div class="forum-body-renderer" @click="handleMarkdownClick" @keydown="handleMarkdownKeydown">
    <template v-if="isMarkdown">
      <template v-for="(segment, index) in segments" :key="`${segment.kind}-${index}`">
        <!-- ~ 正文双栏排版块 -->
        <!-- * 说明：阅读态与源码预览态共享同一无框 CSS Grid 双栏布局，栏内可混排文字、列表、代码与图片/资源卡 -->
        <!-- * 边界：窄视口下自动折行成单列，避免栏宽过窄导致图片或表格挤压 -->
        <div
          v-if="segment.kind === 'columns'"
          class="forum-columns-block"
          :style="columnGridStyle(segment.leftRatio)"
        >
          <div
            v-for="(colItems, colIdx) in segment.columns"
            :key="colIdx"
            class="forum-column-cell"
          >
            <template v-for="(leaf, leafIdx) in colItems" :key="`${leaf.kind}-${leafIdx}`">
              <div v-if="leaf.kind === 'html'" class="forum-markdown-prose" v-html="leaf.html" />
              <div
                v-else-if="leaf.kind === 'slot'"
                class="forum-preview-resource"
                :class="{'is-unbound': !leaf.bound}"
              >
                <template v-for="card in [resolvePreviewSlot(leaf.slot, leaf.bound)]" :key="leaf.slot">
                  <span class="preview-res-glyph" aria-hidden="true">
                    <FileCode2 v-if="card.kind === 'blueprint'" :size="17" :stroke-width="1.65" />
                    <Package v-else-if="card.kind === 'mod'" :size="17" :stroke-width="1.65" />
                    <FileArchive v-else-if="card.kind === 'save'" :size="17" :stroke-width="1.65" />
                    <Film v-else-if="card.kind === 'video'" :size="17" :stroke-width="1.65" />
                    <ImageIcon v-else-if="card.kind === 'image'" :size="17" :stroke-width="1.65" />
                    <AlertTriangle v-else :size="16" :stroke-width="1.75" />
                  </span>
                  <div class="preview-res-body">
                    <div class="preview-res-title" :title="card.title">{{ card.title }}</div>
                    <div class="preview-res-meta">
                      <span class="preview-meta-kind">{{ card.kindLabel }}</span>
                      <template v-for="(part, pIdx) in card.parts" :key="pIdx">
                        <span class="preview-meta-dot" aria-hidden="true">·</span>
                        <span :class="{'type-mono': part.mono}">{{ part.text }}</span>
                      </template>
                    </div>
                  </div>
                </template>
              </div>
              <ForumResourceCard
                v-else
                :resource-id="leaf.resourceId"
                :state="leaf.state"
                :resource="leaf.resource"
                :busy-action="busyAction"
                @copy-blueprint="emit('copy-blueprint', $event)"
                @import-blueprint="emit('import-blueprint', $event)"
                @import-save="emit('import-save', $event)"
                @import-mod="emit('import-mod', $event)"
                @open-thunderstore="emit('open-thunderstore', $event)"
                @report-resource="emit('report-resource', $event)"
              />
            </template>
          </div>
        </div>
        <div v-else-if="segment.kind === 'html'" class="forum-markdown-prose" v-html="segment.html" />
        <div
          v-else-if="segment.kind === 'slot'"
          class="forum-preview-resource"
          :class="{'is-unbound': !segment.bound}"
        >
          <template v-for="card in [resolvePreviewSlot(segment.slot, segment.bound)]" :key="segment.slot">
            <span class="preview-res-glyph" aria-hidden="true">
              <FileCode2 v-if="card.kind === 'blueprint'" :size="17" :stroke-width="1.65" />
              <Package v-else-if="card.kind === 'mod'" :size="17" :stroke-width="1.65" />
              <FileArchive v-else-if="card.kind === 'save'" :size="17" :stroke-width="1.65" />
              <Film v-else-if="card.kind === 'video'" :size="17" :stroke-width="1.65" />
              <ImageIcon v-else-if="card.kind === 'image'" :size="17" :stroke-width="1.65" />
              <AlertTriangle v-else :size="16" :stroke-width="1.75" />
            </span>
            <div class="preview-res-body">
              <div class="preview-res-title" :title="card.title">{{ card.title }}</div>
              <div class="preview-res-meta">
                <span class="preview-meta-kind">{{ card.kindLabel }}</span>
                <template v-for="(part, pIdx) in card.parts" :key="pIdx">
                  <span class="preview-meta-dot" aria-hidden="true">·</span>
                  <span :class="{'type-mono': part.mono}">{{ part.text }}</span>
                </template>
              </div>
            </div>
          </template>
        </div>
        <ForumResourceCard
          v-else
          :resource-id="segment.resourceId"
          :state="segment.state"
          :resource="segment.resource"
          :busy-action="busyAction"
          @copy-blueprint="emit('copy-blueprint', $event)"
          @import-blueprint="emit('import-blueprint', $event)"
          @import-save="emit('import-save', $event)"
          @import-mod="emit('import-mod', $event)"
          @open-thunderstore="emit('open-thunderstore', $event)"
          @report-resource="emit('report-resource', $event)"
        />
      </template>
    </template>

    <template v-else>
      <div class="forum-plain-body">{{ body }}</div>
      <div v-if="resources && resources.length > 0" class="forum-legacy-attachments">
        <div class="legacy-title">附带资源</div>
        <ForumResourceCard
          v-for="item in resources"
          :key="item.id"
          :resource-id="item.id"
          state="visible"
          :resource="item"
          :busy-action="busyAction"
          @copy-blueprint="emit('copy-blueprint', $event)"
          @import-blueprint="emit('import-blueprint', $event)"
          @import-save="emit('import-save', $event)"
          @import-mod="emit('import-mod', $event)"
          @open-thunderstore="emit('open-thunderstore', $event)"
          @report-resource="emit('report-resource', $event)"
        />
      </div>
    </template>
  </div>
</template>

<style scoped lang="scss">
// =============== 正文双栏排版块（阅读态与源码预览态） ===============
.forum-columns-block {
  display: grid;
  grid-template-columns: minmax(0, var(--forum-col-left, 50fr)) minmax(0, var(--forum-col-right, 50fr));
  gap: 20px;
  align-items: start;
  margin: 14px 0;
}

.forum-column-cell {
  min-width: 0;

  > :first-child {
    margin-top: 0;
  }

  > :last-child {
    margin-bottom: 0;
  }

  :deep(.forum-markdown-prose:first-child > *:first-child) {
    margin-top: 0;
  }

  :deep(.forum-markdown-prose:last-child > *:last-child) {
    margin-bottom: 0;
  }

  :deep(.forum-media-block) {
    margin: 10px 0;
  }

  > :deep(.forum-media-block:first-child) {
    margin-top: 0;
  }

  > :deep(.forum-media-block:last-child) {
    margin-bottom: 0;
  }
}

@media (max-width: 640px) {
  .forum-columns-block {
    grid-template-columns: minmax(0, 1fr);
    gap: 12px;
  }
}

.forum-preview-resource {
  display: flex;
  align-items: center;
  gap: 12px;
  margin: 12px 0;
  padding: 10px 14px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel);

  &.is-unbound {
    border-color: var(--ds-warning-border);
    background: var(--ds-warning-bg);

    .preview-res-glyph {
      color: var(--ds-warning);
    }
  }
}

.preview-res-glyph {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  color: var(--ds-text-secondary);
  flex-shrink: 0;
}

.preview-res-body {
  flex: 1;
  min-width: 0;
}

.preview-res-title {
  font-size: 13px;
  font-weight: 600;
  line-height: 1.4;
  color: var(--ds-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.preview-res-meta {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 2px;
  font-size: 11.5px;
  color: var(--ds-text-muted);
  overflow: hidden;
  white-space: nowrap;
}

.preview-meta-kind {
  color: var(--ds-text-secondary);
  font-weight: 500;
}

.preview-meta-dot {
  opacity: 0.45;
}
.forum-plain-body {
  white-space: pre-wrap;
  word-break: break-word;
  line-height: 1.75;
  font-size: 14px;
  color: var(--ds-text-primary);
}

.forum-legacy-attachments {
  margin-top: 16px;
  padding-top: 12px;
  border-top: 1px solid var(--ds-border-subtle);
}

.legacy-title {
  margin-bottom: 8px;
  font-size: 12px;
  font-weight: 600;
  color: var(--ds-text-muted);
}

.forum-markdown-prose {
  font-size: 14px;
  line-height: 1.75;
  color: var(--ds-text-primary);
  word-break: break-word;

  :deep(h1),
  :deep(h2),
  :deep(h3),
  :deep(h4) {
    margin: 18px 0 8px;
    font-weight: 700;
    line-height: 1.4;
    color: var(--ds-text-primary);
    scroll-margin-top: 72px;
  }

  :deep(h1) { font-size: 20px; }
  :deep(h2) { font-size: 17px; }
  :deep(h3) { font-size: 15px; }

  :deep(p) {
    margin: 0 0 10px;
  }

  :deep(p:last-child) {
    margin-bottom: 0;
  }

  :deep(ul),
  :deep(ol) {
    margin: 6px 0 10px;
    padding-left: 22px;
  }

  :deep(ul) { list-style: disc; }
  :deep(ol) { list-style: decimal; }

  :deep(blockquote) {
    margin: 10px 0;
    padding: 6px 12px;
    border-left: 3px solid var(--ds-border-strong);
    background: var(--ds-hover-bg);
    color: var(--ds-text-secondary);
  }

  :deep(code) {
    padding: 1px 5px;
    border-radius: 4px;
    background: var(--ds-active-bg);
    font-family: var(--ds-font-mono);
    font-size: 12.5px;
  }

  :deep(pre) {
    margin: 10px 0;
    padding: 12px 14px;
    border-radius: 6px;
    border: 1px solid var(--ds-border-subtle);
    background: var(--ds-bg-panel);
    overflow-x: auto;

    code {
      padding: 0;
      background: transparent;
      font-size: 12.5px;
      line-height: 1.6;
    }
  }

  :deep(hr) {
    margin: 14px 0;
    border: none;
    border-top: 1px solid var(--ds-border-subtle);
  }

  :deep(a) {
    color: var(--ds-brand);
    text-decoration: underline;
    text-underline-offset: 2px;
    cursor: pointer;

    &:hover {
      opacity: 0.82;
    }
  }

  :deep(.forum-mention) {
    display: inline-block;
    padding: 0 3px;
    margin: 0 1px 0 0;
    border-radius: 3px;
    background: transparent;
    color: var(--ds-mention-text);
    font-weight: 600;
    line-height: 1.45;
    white-space: nowrap;
    text-decoration: underline;
    text-decoration-color: var(--ds-mention-underline);
    text-underline-offset: 3px;
    text-decoration-thickness: 1px;
    cursor: pointer;
    transition: background-color 140ms ease, color 140ms ease, text-decoration-color 140ms ease;

    &:hover {
      background: var(--ds-mention-hover-bg);
      text-decoration-color: var(--ds-mention-underline-hover);
    }

    &:focus-visible {
      outline: 1.5px solid var(--ds-brand);
      outline-offset: 1px;
    }

    &.is-self {
      padding: 0 5px;
      background: var(--ds-mention-self-bg);
      text-decoration: none;
    }

    &.is-unavailable {
      padding: 0 1px;
      background: transparent;
      color: var(--ds-text-muted);
      font-weight: 400;
      text-decoration: none;
      cursor: default;

      &:hover {
        background: transparent;
        text-decoration: none;
      }
    }
  }

  :deep(.forum-emoji-only-line) {
    line-height: 1.3;
  }

  :deep(.forum-emoji) {
    display: inline-block;
    width: 24px;
    height: 24px;
    margin: 0 2px;
    vertical-align: -6px;
    object-fit: contain;
    user-select: none;

    &.is-large {
      width: 56px;
      height: 56px;
      margin: 2px 6px 2px 0;
      vertical-align: middle;
    }
  }

  :deep(.forum-emoji-fallback) {
    display: inline-block;
    padding: 0 3px;
    border-radius: 3px;
    background: var(--ds-hover-bg);
    color: var(--ds-text-muted);
    font-size: 12.5px;
    line-height: 1.45;
  }

  :deep(table) {
    width: 100%;
    border-collapse: collapse;
    table-layout: fixed;
    margin: 10px 0;
    font-size: 13px;

    @for $w from 40 through 99 {
      &[data-table-width='#{$w}'] {
        width: #{$w * 1%};
      }
    }

    th, td {
      padding: 7px 10px;
      border: 1px solid var(--ds-border-default);
      text-align: left;
      vertical-align: top;
      overflow-wrap: anywhere;

      &[data-cell-align='center'] {
        text-align: center;
      }

      &[data-cell-align='right'] {
        text-align: right;
      }

      &[data-cell-valign='middle'] {
        vertical-align: middle;
      }

      &[data-cell-valign='bottom'] {
        vertical-align: bottom;
      }
    }

    th {
      background: var(--ds-bg-panel);
      font-weight: 600;
    }

    :is(th, td)[data-cell-bg] {
      background: var(--forum-table-bg);
    }
  }
}
</style>
