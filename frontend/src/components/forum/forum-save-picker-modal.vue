<script setup lang="ts">
import {
  Check,
  FileArchive,
  FolderOpen,
  RefreshCw,
  Search,
  X,
} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {computed, nextTick, ref, watch} from 'vue'
import {
  GetOverview,
  ListSaves,
  RefreshSaves,
} from '../../../wailsjs/go/environment/EnvironmentManagerService'
import type {environment} from '../../../wailsjs/go/models'
import {forumLimits} from '../../composables/forum/useForumLimits'
import {selectForumResourceFile} from '../../services/forum'
import type {ForumSelectedLocalFile} from '../../types/forum'
import {formatErrorMessage, formatFileSize} from '../../utils/format'
import {
  formatCompactDate,
  formatCompactDateTime,
  joinNativePath,
  normalizePathForCompare,
} from './forum-editor-types'
import ForumResourcePickerShell from './forum-resource-picker-shell.vue'

// =============== 存档资源指令式选择器 ===============
// 说明：基于统一无壳层指令面板，以高密度单列文件浏览器展示盒子识别到的 .dsv 主存档列表（名称、类型、体积、修改时间）与本地 .dsv 选择入口。
// 交互：打开自动聚焦检索框；支持方向键 ↑/↓ 选择、回车/双击插入正文与一键重新扫描存档目录。
// 边界：严格对齐论坛上传限制（仅 .dsv、非空且不超过当前大小限制）；超限或空文件在列表中置灰禁选。

const props = defineProps<{
  show: boolean
  initial?: ForumSelectedLocalFile | null
}>()

const emit = defineEmits<{
  (event: 'update:show', value: boolean): void
  (event: 'confirm', file: ForumSelectedLocalFile): void
}>()

const maxSaveBytes = computed(() => forumLimits.value.files.maxSaveBytes)
const message = useMessage()

const skeletonRows = [
  {nameWidth: '52%', sizeWidth: '56px'},
  {nameWidth: '64%', sizeWidth: '62px'},
  {nameWidth: '44%', sizeWidth: '50px'},
  {nameWidth: '58%', sizeWidth: '58px'},
  {nameWidth: '48%', sizeWidth: '54px'},
  {nameWidth: '60%', sizeWidth: '60px'},
] as const

// =============== 托管存档列表状态 ===============
const saveRootPath = ref('')
const saveRootExists = ref(true)
const saveRootMessage = ref('')
const saves = ref<environment.EnvironmentSaveItem[]>([])
const keyword = ref('')
const loading = ref(false)
const loadError = ref('')
const selectedId = ref('')
const pickingLocal = ref(false)

const searchInputRef = ref<HTMLInputElement | null>(null)
const listViewportRef = ref<HTMLElement | null>(null)

let loadSequence = 0
let pickSequence = 0

// =============== 存档校验与标签识别 ===============
function resolveSaveDisabledReason(item: environment.EnvironmentSaveItem): string {
  if (!Number.isFinite(item.sizeBytes) || item.sizeBytes <= 0) {
    return '空文件'
  }
  if (item.sizeBytes > maxSaveBytes.value) {
    return '超出大小限制'
  }
  return ''
}

function resolveSaveKindLabel(item: environment.EnvironmentSaveItem): string {
  const lower = (item.name || '').toLowerCase()
  if (lower === '_lastexit_') return '退出存档'
  if (lower.startsWith('_autosave')) return '自动存档'
  return ''
}

function resolveSavePath(item: environment.EnvironmentSaveItem): string {
  return joinNativePath(saveRootPath.value, item.relativePath || item.fileName)
}

function resolveSaveSubfolder(relativePath: string): string {
  const clean = (relativePath || '').replace(/\\/g, '/')
  const lastSlash = clean.lastIndexOf('/')
  if (lastSlash <= 0) return ''
  return clean.slice(0, lastSlash)
}

const filteredSaves = computed<environment.EnvironmentSaveItem[]>(() => {
  const q = keyword.value.trim().toLowerCase()
  if (!q) return saves.value
  return saves.value.filter((item) => (
    item.name.toLowerCase().includes(q)
    || item.fileName.toLowerCase().includes(q)
    || item.relativePath.toLowerCase().includes(q)
  ))
})

const selectableSaves = computed(() => filteredSaves.value.filter((item) => !resolveSaveDisabledReason(item)))

const selectedSave = computed<environment.EnvironmentSaveItem | null>(() => (
  saves.value.find((item) => item.id === selectedId.value) ?? null
))

const canConfirm = computed(() => {
  if (pickingLocal.value || !selectedSave.value) return false
  if (resolveSaveDisabledReason(selectedSave.value)) return false
  return Boolean(resolveSavePath(selectedSave.value))
})

// =============== 托管存档加载与刷新 ===============
async function loadSaveLibrary(forceRefresh = false): Promise<void> {
  const seq = ++loadSequence
  loading.value = true
  loadError.value = ''
  try {
    const [overview, list] = await Promise.all([
      GetOverview(),
      forceRefresh ? RefreshSaves() : ListSaves(''),
    ])
    if (seq !== loadSequence) return
    saveRootPath.value = overview.saveRoot?.path || ''
    saveRootExists.value = Boolean(overview.saveRoot?.exists)
    saveRootMessage.value = overview.saveRoot?.message || ''
    saves.value = list ?? []

    if (props.initial?.path) {
      const targetKey = normalizePathForCompare(props.initial.path)
      const matched = saves.value.find((item) => (
        !resolveSaveDisabledReason(item)
        && normalizePathForCompare(resolveSavePath(item)) === targetKey
      ))
      if (matched) {
        selectedId.value = matched.id
      } else if (!saves.value.some((item) => item.id === selectedId.value)) {
        selectedId.value = ''
      }
    } else if (!saves.value.some((item) => item.id === selectedId.value)) {
      selectedId.value = ''
    }
  } catch (error) {
    if (seq !== loadSequence) return
    loadError.value = `读取盒子存档列表失败：${formatErrorMessage(error)}`
  } finally {
    if (seq === loadSequence) {
      loading.value = false
    }
  }
}

watch(() => props.show, (open) => {
  pickSequence += 1
  if (!open) {
    loadSequence += 1
    loading.value = false
    pickingLocal.value = false
    return
  }
  keyword.value = ''
  loadError.value = ''
  void loadSaveLibrary(false)
  void nextTick(() => {
    searchInputRef.value?.focus({preventScroll: true})
  })
})

// =============== 列表键盘导航与行交互 ===============
function scrollRowIntoView(id: string): void {
  void nextTick(() => {
    const host = listViewportRef.value
    if (!host) return
    const target = host.querySelector<HTMLElement>(`[data-row-id="${CSS.escape(id)}"]`)
    target?.scrollIntoView({block: 'nearest'})
  })
}

function moveSelection(delta: 1 | -1): void {
  const list = selectableSaves.value
  if (!list.length) return
  const currentIdx = list.findIndex((item) => item.id === selectedId.value)
  const nextIdx = currentIdx < 0
    ? (delta > 0 ? 0 : list.length - 1)
    : (currentIdx + delta + list.length) % list.length
  const nextItem = list[nextIdx]
  if (!nextItem) return
  selectedId.value = nextItem.id
  scrollRowIntoView(nextItem.id)
}

function handleCommandKeydown(event: KeyboardEvent): void {
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    moveSelection(1)
    return
  }
  if (event.key === 'ArrowUp') {
    event.preventDefault()
    moveSelection(-1)
    return
  }
  if (event.key === 'Enter' && canConfirm.value) {
    event.preventDefault()
    confirmSelection()
    return
  }
  if (event.key === 'Escape' && keyword.value) {
    event.preventDefault()
    event.stopPropagation()
    keyword.value = ''
  }
}

function handleRowClick(item: environment.EnvironmentSaveItem): void {
  if (resolveSaveDisabledReason(item)) return
  selectedId.value = item.id
}

function handleRowDoubleClick(item: environment.EnvironmentSaveItem): void {
  if (resolveSaveDisabledReason(item)) return
  selectedId.value = item.id
  confirmSelection()
}

async function handlePickLocalFile(): Promise<void> {
  if (pickingLocal.value) return
  const seq = ++pickSequence
  pickingLocal.value = true
  try {
    const result = await selectForumResourceFile('save')
    if (!props.show || seq !== pickSequence) return
    if (result.canceled || !result.files.length) return
    emit('confirm', result.files[0])
    emit('update:show', false)
  } catch (error) {
    if (props.show && seq === pickSequence) {
      message.error(formatErrorMessage(error))
    }
  } finally {
    if (seq === pickSequence) {
      pickingLocal.value = false
    }
  }
}

function confirmSelection(): void {
  if (!canConfirm.value || !selectedSave.value) return
  const item = selectedSave.value
  const filePath = resolveSavePath(item)
  if (!filePath) {
    message.error('未能定位游戏存档目录，请刷新后重试或改用本地选择。')
    return
  }
  const file: ForumSelectedLocalFile = {
    path: filePath,
    name: item.fileName || `${item.name}.dsv`,
    size: item.sizeBytes,
    ext: '.dsv',
    contentType: 'application/octet-stream',
  }
  emit('confirm', file)
  emit('update:show', false)
}
</script>

<template>
  <!-- ~ 选择存档指令面板（高密度单列游戏存档列表） -->
  <!-- * 说明：采用单一细线分层结构呈现盒子扫描到的 .dsv 主存档，附带存档目录、体积与修改时间；左下角保留本地 .dsv 选择 -->
  <!-- * 交互：打开自动聚焦检索框；支持方向键 ↑/↓ 选择、回车/双击插入正文与重新扫描目录 -->
  <!-- * 依赖：ForumResourcePickerShell、EnvironmentManagerService 与 selectForumResourceFile -->
  <!-- * 边界：仅允许非空且符合当前大小限制的 .dsv 主存档，超限存档置灰禁选 -->
  <ForumResourcePickerShell
    :show="show"
    title="选择存档"
    :close-disabled="pickingLocal"
    @update:show="emit('update:show', $event)"
  >
    <template #icon>
      <FileArchive :size="15" :stroke-width="1.9" />
    </template>

    <template #header-extra>
      <span class="save-spec-pill type-mono">.dsv</span>
    </template>

    <!-- 顶部无缝搜索条 -->
    <template #command>
      <div class="rp-command-bar">
        <label class="rp-search-wrap">
          <Search :size="14" class="rp-search-icon" aria-hidden="true" />
          <input
            ref="searchInputRef"
            v-model="keyword"
            type="text"
            class="rp-search-input"
            placeholder="搜索存档名称或文件名…"
            aria-label="搜索存档名称或文件名"
            @keydown="handleCommandKeydown"
          />
          <button
            v-if="keyword"
            type="button"
            class="rp-search-clear"
            aria-label="清空搜索"
            @mousedown.prevent
            @click="keyword = ''"
          >
            <X :size="12" />
          </button>
        </label>

        <span v-if="!loading && !loadError" class="rp-command-meta type-mono">
          {{ saves.length }} 存档
        </span>

        <button
          type="button"
          class="rp-command-btn"
          title="重新扫描游戏存档目录"
          aria-label="重新扫描游戏存档目录"
          :disabled="loading"
          @click="loadSaveLibrary(true)"
        >
          <RefreshCw :size="13" :class="{'rp-spin': loading}" />
        </button>
      </div>
    </template>

    <!-- 当前存档目录细条 -->
    <template v-if="saveRootPath" #subbar>
      <div class="rp-subbar" :class="{'is-warn': !saveRootExists}">
        <span class="rp-subbar-label">存档目录</span>
        <span class="rp-subbar-path type-mono" :title="saveRootPath">{{ saveRootPath }}</span>
      </div>
    </template>

    <!-- 错误 / 加载 / 空态 / 单列存档列表 -->
    <div v-if="loadError" class="rp-empty is-error">
      <p class="rp-empty-title">读取存档列表失败</p>
      <p class="rp-empty-desc">{{ loadError }}</p>
      <n-button size="tiny" secondary @click="loadSaveLibrary(true)">重试</n-button>
    </div>

    <div
      v-else-if="loading && !saves.length"
      class="rp-list-viewport"
      role="status"
      aria-label="正在读取存档列表"
      aria-busy="true"
    >
      <div v-for="(row, idx) in skeletonRows" :key="idx" class="rp-row is-skeleton" aria-hidden="true">
        <span class="ds-skel ds-skel-soft ds-skel-round" style="width: 16px; height: 16px;" />
        <div class="rp-row-main">
          <span class="ds-skel ds-skel-strong" :style="{width: row.nameWidth, height: '13px'}" />
        </div>
        <div class="rp-row-cols">
          <span class="ds-skel ds-skel-soft" :style="{width: row.sizeWidth, height: '11px'}" />
          <span class="ds-skel ds-skel-soft" style="width: 72px; height: 11px;" />
        </div>
      </div>
    </div>

    <div v-else-if="!filteredSaves.length" class="rp-empty">
      <template v-if="keyword.trim()">
        <p class="rp-empty-title">未找到匹配存档</p>
        <p class="rp-empty-desc">没有名称包含「{{ keyword.trim() }}」的 .dsv 存档文件。</p>
        <n-button size="tiny" secondary @click="keyword = ''">清空搜索</n-button>
      </template>
      <template v-else>
        <p class="rp-empty-title">未扫描到游戏主存档</p>
        <p class="rp-empty-desc">
          {{ saveRootMessage || '可在「资源 → 存档」确认游戏存档目录，或通过左下角直接选择本地 .dsv 文件。' }}
        </p>
      </template>
    </div>

    <div
      v-else
      ref="listViewportRef"
      class="rp-list-viewport"
      role="listbox"
      aria-label="游戏主存档列表"
    >
      <button
        v-for="item in filteredSaves"
        :key="item.id"
        type="button"
        role="option"
        :data-row-id="item.id"
        class="rp-row save-row"
        :class="{
          'is-selected': selectedId === item.id,
          'is-disabled': Boolean(resolveSaveDisabledReason(item)),
        }"
        :disabled="Boolean(resolveSaveDisabledReason(item))"
        :aria-selected="selectedId === item.id"
        :title="resolveSaveDisabledReason(item) || item.fileName"
        @click="handleRowClick(item)"
        @dblclick="handleRowDoubleClick(item)"
      >
        <span class="rp-row-icon save-row-icon" aria-hidden="true">
          <FileArchive :size="15" :stroke-width="1.85" />
        </span>

        <div class="rp-row-main">
          <span class="rp-row-name type-mono">{{ item.name }}</span>
          <span v-if="resolveSaveDisabledReason(item)" class="rp-micro-tag is-error">
            {{ resolveSaveDisabledReason(item) }}
          </span>
          <span v-else-if="resolveSaveKindLabel(item)" class="rp-micro-tag">
            {{ resolveSaveKindLabel(item) }}
          </span>
        </div>

        <div class="rp-row-cols">
          <span class="rp-col-secondary type-mono save-col-size">{{ formatFileSize(item.sizeBytes) }}</span>
          <span class="rp-col-muted type-mono save-col-date">{{ formatCompactDate(item.lastModifiedAt, true) }}</span>
          <span
            class="rp-row-trail"
            :class="{'is-brand': selectedId === item.id}"
            aria-hidden="true"
          >
            <Check v-if="selectedId === item.id" :size="14" :stroke-width="2.4" />
          </span>
        </div>
      </button>
    </div>

    <template #inspector>
      <div class="rp-inspector">
        <div v-if="selectedSave" class="rp-inspector-main">
          <span class="rp-inspector-title type-mono" :title="selectedSave.fileName">{{ selectedSave.fileName }}</span>
          <span v-if="resolveSaveSubfolder(selectedSave.relativePath)" class="save-inspector-folder type-mono">
            {{ resolveSaveSubfolder(selectedSave.relativePath) }}
          </span>
          <span class="rp-inspector-sep" aria-hidden="true">·</span>
          <span class="rp-inspector-muted type-mono">{{ formatCompactDateTime(selectedSave.lastModifiedAt) }}</span>
          <span class="rp-inspector-sep" aria-hidden="true">·</span>
          <span class="rp-inspector-muted">只读上传，不改动本地存档</span>
        </div>
        <div v-else class="rp-inspector-main">
          <span class="rp-inspector-muted">
            仅上传所选 .dsv 主存档，双击条目可快速插入正文
          </span>
        </div>

        <span v-if="selectedSave" class="rp-command-meta type-mono">
          {{ formatFileSize(selectedSave.sizeBytes) }}
        </span>
      </div>
    </template>

    <template #footer-left>
      <button
        type="button"
        class="rp-footer-action"
        :disabled="pickingLocal"
        @click="handlePickLocalFile"
      >
        <FolderOpen :size="13" />
        <span>{{ pickingLocal ? '正在选择…' : '本地 .dsv 文件' }}</span>
      </button>
    </template>

    <template #footer-hint>
      <span class="rp-kbd-hints">
        <span><kbd>↑</kbd><kbd>↓</kbd>选择</span>
        <span><kbd>Enter</kbd>确认</span>
      </span>
    </template>

    <template #footer-right>
      <n-button size="small" secondary :disabled="pickingLocal" @click="emit('update:show', false)">取消</n-button>
      <n-button size="small" type="primary" :disabled="!canConfirm" @click="confirmSelection">
        插入到正文
      </n-button>
    </template>
  </ForumResourcePickerShell>
</template>

<style scoped lang="scss">
@use '../../styles/forum-resource-picker';

.save-spec-pill {
  font-size: 11px;
  color: var(--ds-text-muted);
  font-variant-numeric: tabular-nums;
}

.save-row-icon {
  color: var(--ds-save-accent);
}

.save-col-size {
  width: 68px;
}

.save-col-date {
  width: 82px;
}

.save-inspector-folder {
  font-size: 11px;
  color: var(--ds-folder-accent);
}

@media (max-width: 560px) {
  .save-col-date {
    display: none;
  }
}
</style>
