<script setup lang="ts">
import {
  AlertCircle,
  Camera,
  CheckCircle2,
  ChevronsRight,
  Circle,
  FileArchive,
  FileCode2,
  Film,
  Image as ImageIcon,
  ImagePlus,
  Package,
  RotateCcw,
  Save,
  Trash2,
  X,
} from '@lucide/vue'
import {computed, ref} from 'vue'
import type {
  DocPublishCheckItem,
  DocSelectableCategory,
  ForumPostDraftModel,
} from './forum-editor-types'
import {resolveForumCategoryTone} from './forum-editor-types'
import ForumMediaImage from './forum-media-image.vue'

// =============== 宽屏右侧发布设置与检查面板 ===============
// 说明：充分利用宽屏右侧空间，将发布板块、题图封面、正文资源槽位与发布前检查独立成平铺式检查器，不干扰居中写作画布。
// 交互：宽屏时固定停靠在右侧；中等/窄窗口时转为浮层抽屉；所有字段直接与 draft 状态双向联动。
// 边界：不捏造不存在的后端字段，每项配置和检查规则严格对齐 submitPost 校验逻辑。

const props = defineProps<{
  readonly draft: ForumPostDraftModel
  readonly selectableCategories: DocSelectableCategory[]
  readonly activeCoverUrl: string
  readonly canRestoreCover: boolean
  readonly imageCount: number
  readonly maxImages: number
  readonly videoLabel: string
  readonly blueprintLabel: string
  readonly modLabel: string
  readonly saveLabel: string
  readonly checks: DocPublishCheckItem[]
  readonly isEditing: boolean
  readonly isOverlay: boolean
}>()

const emit = defineEmits<{
  (event: 'close'): void
  (event: 'select-category', categoryId: number): void
  (event: 'pick-cover'): void
  (event: 'drop-cover-file', file: File): void
  (event: 'restore-cover'): void
  (event: 'remove-cover'): void
  (event: 'insert-images'): void
  (event: 'insert-video'): void
  (event: 'insert-blueprint'): void
  (event: 'insert-mod'): void
  (event: 'insert-save'): void
  (event: 'save-draft'): void
}>()

const coverDragOver = ref(false)

const categorySelectOptions = computed(() => props.selectableCategories.map((item) => ({
  label: item.name,
  value: item.id,
})))

const passedCount = computed(() => props.checks.filter((item) => item.status === 'ok').length)

function onCoverDragOver(event: DragEvent): void {
  const transfer = event.dataTransfer
  if (!transfer?.types.includes('Files')) return
  coverDragOver.value = !props.draft.submitting
  transfer.dropEffect = props.draft.submitting ? 'none' : 'copy'
}

function onCoverDrop(event: DragEvent): void {
  coverDragOver.value = false
  if (props.draft.submitting) return
  const file = event.dataTransfer?.files?.[0]
  if (file) emit('drop-cover-file', file)
}
</script>

<template>
  <!-- ~ 右侧发布设置与检查器 -->
  <!-- * 说明：平铺分区展示发布板块、16:9 封面预览、资源配额快捷入口、发布前实时检查与本地草稿状态 -->
  <!-- * 交互：可随时切换板块、拖拽封面、补充资源或收起面板进入沉浸写作模式 -->
  <!-- * 边界：窄窗口以浮层模式出现时提供关闭按钮；旧版纯文本帖隐藏 Markdown 资源槽位快捷操作 -->
  <aside
    class="doc-inspector-rail"
    :class="{'is-overlay': isOverlay}"
    aria-label="发布设置面板"
  >
    <header class="inspector-header">
      <span class="inspector-title">发布设置</span>
      <n-tooltip placement="left">
        <template #trigger>
          <button
            type="button"
            class="inspector-close-btn"
            :aria-label="isOverlay ? '关闭发布设置' : '收起发布设置栏'"
            @click="emit('close')"
          >
            <X v-if="isOverlay" :size="15" :stroke-width="1.9" />
            <ChevronsRight v-else :size="15" :stroke-width="1.9" />
          </button>
        </template>
        {{ isOverlay ? '关闭面板' : '收起发布设置' }}
      </n-tooltip>
    </header>

    <div class="inspector-scroll">
      <!-- 分区一：发布板块 -->
      <section class="inspector-section" aria-label="发布板块">
        <div class="section-head">
          <h3>发布板块</h3>
          <span class="section-req">必选</span>
        </div>

        <div
          v-if="selectableCategories.length <= 8"
          class="category-grid"
          role="radiogroup"
          aria-label="选择帖子发布板块"
        >
          <button
            v-for="cat in selectableCategories"
            :key="cat.id"
            type="button"
            role="radio"
            class="cat-option"
            :class="{
              'is-selected': draft.categoryId === cat.id,
              'is-disabled-orig': cat.disabledHint,
            }"
            :aria-checked="draft.categoryId === cat.id"
            :disabled="draft.submitting"
            @click="emit('select-category', cat.id)"
          >
            <i class="cat-dot" :class="resolveForumCategoryTone(cat)" aria-hidden="true" />
            <span class="cat-name">{{ cat.name }}</span>
          </button>
        </div>

        <n-select
          v-else
          :value="draft.categoryId"
          :options="categorySelectOptions"
          size="small"
          placeholder="选择发布板块"
          :disabled="draft.submitting"
          @update:value="(val: number) => emit('select-category', val)"
        />
      </section>

      <!-- 分区二：题图封面 -->
      <section class="inspector-section" aria-label="题图封面">
        <div class="section-head">
          <h3>题图封面</h3>
          <span class="section-hint type-mono">16:9</span>
        </div>

        <div
          v-if="activeCoverUrl"
          class="inspector-cover-preview"
          :class="{'is-over': coverDragOver}"
          @dragover.prevent.stop="onCoverDragOver"
          @dragleave="coverDragOver = false"
          @drop.prevent.stop="onCoverDrop"
        >
          <div class="inspector-cover-stage">
            <ForumMediaImage
              :src="activeCoverUrl"
              alt="帖子封面预览"
              mode="cover"
              loading="eager"
              :draggable="false"
              keep-placeholder-on-error
            />
          </div>
          <div class="cover-mini-bar">
            <button type="button" class="mini-cover-btn" :disabled="draft.submitting" @click="emit('pick-cover')">
              <Camera :size="12" />
              <span>更换</span>
            </button>
            <button
              v-if="canRestoreCover"
              type="button"
              class="mini-cover-btn"
              :disabled="draft.submitting"
              @click="emit('restore-cover')"
            >
              <RotateCcw :size="12" />
              <span>恢复</span>
            </button>
            <button
              type="button"
              class="mini-cover-btn is-danger"
              :disabled="draft.submitting"
              @click="emit('remove-cover')"
            >
              <Trash2 :size="12" />
              <span>移除</span>
            </button>
          </div>
        </div>

        <div v-else class="cover-empty-slot">
          <button
            type="button"
            class="inspector-cover-drop"
            :class="{'is-over': coverDragOver}"
            :disabled="draft.submitting"
            @click="emit('pick-cover')"
            @dragover.prevent.stop="onCoverDragOver"
            @dragleave="coverDragOver = false"
            @drop.prevent.stop="onCoverDrop"
          >
            <ImagePlus :size="18" :stroke-width="1.65" />
            <span>{{ coverDragOver ? '松开以裁剪封面' : '点击或拖入封面图' }}</span>
            <small>自动裁剪为 960 × 540 横版</small>
          </button>

          <button
            v-if="canRestoreCover"
            type="button"
            class="restore-cover-link"
            :disabled="draft.submitting"
            @click="emit('restore-cover')"
          >
            <RotateCcw :size="12" />
            <span>已标记移除，点此恢复原封面</span>
          </button>
        </div>
      </section>

      <!-- 分区三：正文资源快捷配额（仅 Markdown 帖子） -->
      <section v-if="draft.bodyFormat === 'markdown'" class="inspector-section" aria-label="正文附带资源">
        <div class="section-head">
          <h3>附带资源</h3>
          <span class="section-hint">插入光标处</span>
        </div>

        <div class="resource-ledger">
          <div class="ledger-row">
            <ImageIcon :size="14" class="ledger-icon" />
            <div class="ledger-text">
              <span class="ledger-label">图片</span>
              <span class="ledger-val type-mono">{{ imageCount }} / {{ maxImages }}</span>
            </div>
            <button
              type="button"
              class="ledger-btn"
              :disabled="draft.submitting || imageCount >= maxImages"
              @click="emit('insert-images')"
            >
              添加
            </button>
          </div>

          <div class="ledger-row">
            <Film :size="14" class="ledger-icon" />
            <div class="ledger-text">
              <span class="ledger-label">视频</span>
              <span class="ledger-val" :title="videoLabel || '未附带'">{{ videoLabel || '未附带' }}</span>
            </div>
            <button
              type="button"
              class="ledger-btn"
              :disabled="draft.submitting"
              @click="emit('insert-video')"
            >
              {{ videoLabel ? '替换' : '添加' }}
            </button>
          </div>

          <div class="ledger-row">
            <FileCode2 :size="14" class="ledger-icon" />
            <div class="ledger-text">
              <span class="ledger-label">蓝图</span>
              <span class="ledger-val" :title="blueprintLabel || '未附带'">{{ blueprintLabel || '未附带' }}</span>
            </div>
            <button
              type="button"
              class="ledger-btn"
              :disabled="draft.submitting"
              @click="emit('insert-blueprint')"
            >
              {{ blueprintLabel ? '替换' : '添加' }}
            </button>
          </div>

          <div class="ledger-row">
            <Package :size="14" class="ledger-icon" />
            <div class="ledger-text">
              <span class="ledger-label">模组</span>
              <span class="ledger-val" :title="modLabel || '未附带'">{{ modLabel || '未附带' }}</span>
            </div>
            <button
              type="button"
              class="ledger-btn"
              :disabled="draft.submitting"
              @click="emit('insert-mod')"
            >
              {{ modLabel ? '替换' : '添加' }}
            </button>
          </div>

          <div class="ledger-row">
            <FileArchive :size="14" class="ledger-icon" />
            <div class="ledger-text">
              <span class="ledger-label">存档</span>
              <span class="ledger-val" :title="saveLabel || '未附带'">{{ saveLabel || '未附带' }}</span>
            </div>
            <button
              type="button"
              class="ledger-btn"
              :disabled="draft.submitting"
              @click="emit('insert-save')"
            >
              {{ saveLabel ? '替换' : '添加' }}
            </button>
          </div>
        </div>
      </section>

      <!-- 分区四：发布前实时检查 -->
      <section class="inspector-section" aria-label="发布前检查">
        <div class="section-head">
          <h3>发布检查</h3>
          <span class="section-hint type-mono">{{ passedCount }}/{{ checks.length }}</span>
        </div>

        <ul class="check-list">
          <li
            v-for="item in checks"
            :key="item.key"
            class="check-item"
            :class="`is-${item.status}`"
          >
            <CheckCircle2 v-if="item.status === 'ok'" :size="14" class="check-icon" />
            <AlertCircle v-else-if="item.status === 'error'" :size="14" class="check-icon" />
            <Circle v-else :size="14" class="check-icon" />
            <div class="check-copy">
              <span class="check-label">{{ item.label }}</span>
              <span class="check-detail">{{ item.detail }}</span>
            </div>
          </li>
        </ul>
      </section>

      <!-- 分区五：本地草稿状态（新建模式） -->
      <section v-if="!isEditing" class="inspector-section" aria-label="本地草稿状态">
        <div class="section-head">
          <h3>本地草稿</h3>
          <span v-if="draft.localDraftId > 0" class="section-hint type-mono">#{{ draft.localDraftId }}</span>
        </div>
        <p class="draft-note">
          {{ draft.localDraftId > 0 ? '已关联本地草稿箱条目，按 Ctrl+S 可随时更新保存。' : '草稿仅保存在本机，不占用社区托管配额。' }}
        </p>
        <n-button
          size="small"
          secondary
          block
          :loading="draft.savingDraft"
          :disabled="draft.submitting || draft.croppingCover"
          @click="emit('save-draft')"
        >
          <template #icon><Save :size="13" /></template>
          {{ draft.localDraftId > 0 ? '更新本地草稿' : '保存到草稿箱' }}
        </n-button>
      </section>
    </div>
  </aside>
</template>

<style scoped lang="scss">
.doc-inspector-rail {
  display: flex;
  flex-direction: column;
  width: 288px;
  flex: 0 0 288px;
  min-height: 0;
  border-left: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);

  &.is-overlay {
    position: absolute;
    top: 0;
    right: 0;
    bottom: 0;
    z-index: 25;
    width: min(310px, 86vw);
    box-shadow: -8px 0 24px rgb(0 0 0 / 0.14);
  }
}

.inspector-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 42px;
  padding: 0 12px 0 16px;
  border-bottom: 1px solid var(--ds-border-subtle);
  flex-shrink: 0;
}

.inspector-title {
  font-size: 13px;
  font-weight: 700;
  color: var(--ds-text-primary);
}

.inspector-close-btn {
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
  transition: background-color 140ms ease, color 140ms ease;

  &:hover {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }
}

.inspector-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}

.inspector-section {
  padding: 15px 16px;
  border-bottom: 1px solid var(--ds-border-subtle);

  &:last-child {
    border-bottom: none;
  }
}

.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 10px;

  h3 {
    margin: 0;
    font-size: 12.5px;
    font-weight: 700;
    color: var(--ds-text-primary);
  }
}

.section-req,
.section-hint {
  font-size: 11px;
  color: var(--ds-text-muted);
}

.category-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.cat-option {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  max-width: 100%;
  padding: 0 10px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 12.5px;
  cursor: pointer;
  transition: border-color 140ms ease, background-color 140ms ease, color 140ms ease;

  &:hover:not(:disabled) {
    border-color: var(--ds-border-default);
    color: var(--ds-text-primary);
  }

  &.is-selected {
    border-color: var(--ds-brand);
    background: var(--ds-active-bg);
    color: var(--ds-brand);
    font-weight: 600;
  }

  &.is-disabled-orig {
    border-style: dashed;
  }

  &:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }
}

.cat-dot {
  width: 3px;
  height: 11px;
  border-radius: 1px;
  flex-shrink: 0;

  &.tone-brand { background: var(--ds-brand); }
  &.tone-emerald { background: var(--ds-res-on); }
  &.tone-gold { background: var(--ds-folder-accent); }
  &.tone-muted { background: var(--ds-text-muted); }
}

.cat-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.inspector-cover-preview {
  display: flex;
  flex-direction: column;
  border-radius: 4px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel-elevated);
  overflow: hidden;

  &.is-over {
    border-color: var(--ds-brand);
  }
}

.inspector-cover-stage {
  width: 100%;
  aspect-ratio: 16 / 9;
  overflow: hidden;
}

.cover-mini-bar {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 4px;
  padding: 6px 8px;
  border-top: 1px solid var(--ds-border-subtle);
}

.mini-cover-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 24px;
  padding: 0 7px;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 11.5px;
  cursor: pointer;

  &:hover:not(:disabled) {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &.is-danger:hover:not(:disabled) {
    background: var(--ds-error-bg);
    color: var(--ds-error);
  }

  &:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }
}

.cover-empty-slot {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.inspector-cover-drop {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  width: 100%;
  min-height: 92px;
  padding: 12px;
  border: 1px dashed var(--ds-border-default);
  border-radius: 4px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 12.5px;
  cursor: pointer;
  transition: border-color 140ms ease, background-color 140ms ease, color 140ms ease;

  > * {
    pointer-events: none;
  }

  small {
    font-size: 11px;
    color: var(--ds-text-muted);
  }

  &:hover:not(:disabled),
  &.is-over {
    border-color: var(--ds-brand);
    background: var(--ds-active-bg);
    color: var(--ds-brand);
  }

  &:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }
}

.restore-cover-link {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  align-self: flex-start;
  padding: 2px 0;
  border: none;
  background: transparent;
  color: var(--ds-brand);
  font: inherit;
  font-size: 11.5px;
  cursor: pointer;

  &:hover:not(:disabled) {
    text-decoration: underline;
  }
}

.resource-ledger {
  display: flex;
  flex-direction: column;
}

.ledger-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 34px;
  padding: 5px 0;
  border-bottom: 1px solid var(--ds-border-subtle);

  &:last-child {
    border-bottom: none;
    padding-bottom: 0;
  }

  &:first-child {
    padding-top: 0;
  }
}

.ledger-icon {
  color: var(--ds-text-secondary);
  flex-shrink: 0;
}

.ledger-text {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
}

.ledger-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--ds-text-primary);
  flex-shrink: 0;
}

.ledger-val {
  flex: 1;
  min-width: 0;
  font-size: 11.5px;
  color: var(--ds-text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ledger-btn {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  height: 24px;
  padding: 0 7px;
  border: 1px solid transparent;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 11.5px;
  font-weight: 500;
  cursor: pointer;
  flex-shrink: 0;
  transition: border-color 140ms ease, background-color 140ms ease, color 140ms ease;

  &:hover:not(:disabled) {
    border-color: var(--ds-border-subtle);
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &:disabled {
    opacity: 0.4;
    cursor: not-allowed;
  }
}

.check-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.check-item {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  font-size: 12px;
  line-height: 1.5;

  &.is-ok {
    color: var(--ds-text-secondary);

    .check-icon {
      color: var(--ds-success);
    }
  }

  &.is-pending {
    color: var(--ds-text-muted);

    .check-icon {
      color: var(--ds-text-muted);
    }
  }

  &.is-error {
    color: var(--ds-error);

    .check-icon {
      color: var(--ds-error);
    }
  }
}

.check-icon {
  margin-top: 2px;
  flex-shrink: 0;
}

.check-copy {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.check-label {
  font-weight: 500;
  color: var(--ds-text-primary);
}

.check-item.is-error .check-label {
  color: var(--ds-error);
}

.check-detail {
  font-size: 11.5px;
  color: var(--ds-text-muted);
}

.check-item.is-error .check-detail {
  color: var(--ds-error);
}

.draft-note {
  margin: 0 0 10px;
  font-size: 12px;
  line-height: 1.6;
  color: var(--ds-text-muted);
}
</style>
