<script setup lang="ts">
import {
  Check,
  ChevronRight,
  FileCode2,
  Folder,
  FolderOpen,
  RefreshCw,
  Search,
  X,
} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {computed, nextTick, ref, watch} from 'vue'
import {
  GetBlueprintDetail,
  GetOverview,
  ListBlueprints,
} from '../../../wailsjs/go/environment/EnvironmentManagerService'
import type {environment} from '../../../wailsjs/go/models'
import {forumLimits} from '../../composables/forum/useForumLimits'
import {selectForumResourceFile} from '../../services/forum'
import type {ForumBlueprintDraft, ForumSelectedLocalFile} from '../../types/forum'
import {formatErrorMessage, formatFileSize} from '../../utils/format'
import {
  formatCompactDate,
  formatCompactDateTime,
  isAbsoluteNativePath,
  joinNativePath,
  normalizePathForCompare,
} from './forum-editor-types'
import ForumResourcePickerShell, {type ResourcePickerTabItem} from './forum-resource-picker-shell.vue'

// =============== 蓝图资源指令式选择器 ===============
// 说明：基于统一无壳层指令面板，以高密度单列文件浏览器呈现盒子「资源 -> 蓝图」托管目录与文件，同时支持粘贴蓝图编码与本地 .txt 选择。
// 交互：打开即聚焦检索框；支持方向键 ↑/↓ 浏览、回车进目录或插入正文、退格返回上级目录与双击快捷插入。
// 边界：不阻塞无法完成二进制结构解码的合法 .txt 蓝图（仍按原文件上传）；超限、空文件或不支持格式在列表中置灰禁选。

interface BlueprintDetailEntry {
  loading: boolean
  detail: environment.EnvironmentBlueprintDetail | null
  error: string
}

const props = defineProps<{
  show: boolean
  initial?: ForumBlueprintDraft | null
}>()

const emit = defineEmits<{
  (event: 'update:show', value: boolean): void
  (event: 'confirm', draft: ForumBlueprintDraft): void
}>()

const maxBlueprintBytes = computed(() => forumLimits.value.files.maxBlueprintBytes)
const message = useMessage()

const skeletonRows = [
  {isFolder: true, nameWidth: '46%', sizeWidth: '44px'},
  {isFolder: false, nameWidth: '64%', sizeWidth: '54px'},
  {isFolder: false, nameWidth: '52%', sizeWidth: '48px'},
  {isFolder: false, nameWidth: '72%', sizeWidth: '58px'},
  {isFolder: false, nameWidth: '58%', sizeWidth: '46px'},
  {isFolder: false, nameWidth: '62%', sizeWidth: '50px'},
] as const

// =============== 标签页与托管蓝图库状态 ===============
const activeTab = ref<'library' | 'inline'>('library')
const appDataRoot = ref('')
const currentParentId = ref('')
const breadcrumbs = ref<environment.EnvironmentBlueprintBreadcrumb[]>([])
const items = ref<environment.EnvironmentBlueprintItem[]>([])
const totalBlueprints = ref(0)
const totalFolders = ref(0)
const keyword = ref('')
const loading = ref(false)
const loadError = ref('')
const selectedId = ref('')
const highlightedId = ref('')
const confirming = ref(false)
const pickingLocal = ref(false)

const searchInputRef = ref<HTMLInputElement | null>(null)
const listViewportRef = ref<HTMLElement | null>(null)

const detailCache = ref<Record<string, BlueprintDetailEntry>>({})
let loadSequence = 0
let confirmSequence = 0

// =============== 内联蓝图编码表单状态 ===============
const inlineName = ref('')
const inlineCode = ref('')

const tabs = computed<readonly ResourcePickerTabItem[]>(() => [
  {key: 'library', label: '盒子蓝图库', count: totalBlueprints.value > 0 ? totalBlueprints.value : undefined},
  {key: 'inline', label: '粘贴编码'},
])

// =============== 托管列表排序、过滤与可用性校验 ===============
function resolveBlueprintDisabledReason(item: environment.EnvironmentBlueprintItem): string {
  if (item.type !== 'blueprint') return ''
  const ext = (item.extension || '').toLowerCase()
  if (ext !== '.txt' && ext !== '.bp') {
    return `不支持 ${ext || '该格式'}`
  }
  if (!Number.isFinite(item.sizeBytes) || item.sizeBytes <= 0) {
    return '空文件'
  }
  if (item.sizeBytes > maxBlueprintBytes.value) {
    return '超出大小限制'
  }
  return ''
}

function resolveBlueprintStatusText(item: environment.EnvironmentBlueprintItem): string {
  if (item.state === 'enabled') return '已启用'
  if (item.state === 'disabled') return '已禁用'
  return '未启用'
}

function resolveFormatLabel(item: environment.EnvironmentBlueprintItem): string {
  const raw = (item.extension || '').replace(/^\./, '').toUpperCase()
  return raw || 'TXT'
}

function resolveBlueprintLibraryPath(item: environment.EnvironmentBlueprintItem): string {
  const cachedPath = detailCache.value[item.id]?.detail?.libraryPath
  if (cachedPath) {
    // GetBlueprintDetail 返回的 libraryPath 是相对 appDataRoot 的路径（如 blueprints/foo.txt），必须补齐根目录后再传给上传校验。
    return isAbsoluteNativePath(cachedPath)
      ? cachedPath
      : joinNativePath(appDataRoot.value, cachedPath)
  }
  return joinNativePath(appDataRoot.value, 'blueprints', item.relativePath)
}

function resolveParentFolderHint(relativePath: string): string {
  const clean = (relativePath || '').replace(/\\/g, '/')
  const lastSlash = clean.lastIndexOf('/')
  if (lastSlash <= 0) return ''
  return clean.slice(0, lastSlash)
}

const filteredItems = computed<environment.EnvironmentBlueprintItem[]>(() => {
  const q = keyword.value.trim().toLowerCase()
  const matched = q
    ? items.value.filter((item) => (
      item.name.toLowerCase().includes(q)
      || item.relativePath.toLowerCase().includes(q)
    ))
    : items.value
  // 目录优先排在前面，保持与盒子资源库一致的浏览直觉
  return [...matched].sort((a, b) => {
    if (a.type !== b.type) return a.type === 'folder' ? -1 : 1
    return a.name.localeCompare(b.name, 'zh-CN')
  })
})

const navigableItems = computed(() => filteredItems.value.filter((item) => (
  item.type === 'folder' || !resolveBlueprintDisabledReason(item)
)))

const selectedItem = computed<environment.EnvironmentBlueprintItem | null>(() => (
  items.value.find((item) => item.id === selectedId.value && item.type === 'blueprint') ?? null
))

const highlightedItem = computed<environment.EnvironmentBlueprintItem | null>(() => (
  filteredItems.value.find((item) => item.id === highlightedId.value) ?? null
))

const selectedDetailEntry = computed<BlueprintDetailEntry | null>(() => (
  selectedItem.value ? detailCache.value[selectedItem.value.id] ?? null : null
))

const selectedMetaMetrics = computed(() => {
  const parsed = selectedDetailEntry.value?.detail?.parsed
  if (!parsed) return null
  const buildings = parsed.summary?.buildingCount ?? 0
  const areas = parsed.summary?.areaCount ?? 0
  const boxX = parsed.binary?.dragBoxSize?.x ?? 0
  const boxY = parsed.binary?.dragBoxSize?.y ?? 0
  const version = (parsed.meta?.gameVersion || '').trim()
  const description = (parsed.meta?.description || '').trim()
  return {
    buildings,
    areas,
    footprint: boxX > 0 && boxY > 0 ? `${boxX}×${boxY}` : '',
    version,
    description,
  }
})

const inlineCodeBytes = computed(() => new TextEncoder().encode(inlineCode.value.trim()).length)
const isInlineTooLarge = computed(() => inlineCodeBytes.value > maxBlueprintBytes.value)

const canConfirm = computed(() => {
  if (confirming.value || pickingLocal.value) return false
  if (activeTab.value === 'inline') {
    return inlineName.value.trim().length > 0 && inlineCode.value.trim().length > 0 && !isInlineTooLarge.value
  }
  const item = selectedItem.value
  if (!item) return false
  if (resolveBlueprintDisabledReason(item)) return false
  const ext = (item.extension || '').toLowerCase()
  if (ext === '.txt' && !resolveBlueprintLibraryPath(item)) return false
  return true
})

// =============== 托管目录加载与异步蓝图结构解析 ===============
async function loadBlueprintDirectory(parentId: string, refreshOverview = false): Promise<void> {
  const seq = ++loadSequence
  loading.value = true
  loadError.value = ''
  if (refreshOverview) {
    detailCache.value = {}
  }
  try {
    if (refreshOverview || !appDataRoot.value) {
      const overview = await GetOverview()
      if (seq !== loadSequence) return
      appDataRoot.value = overview.appDataRoot || ''
    }
    const page = await ListBlueprints(parentId, '')
    if (seq !== loadSequence) return
    currentParentId.value = page.parentId || ''
    breadcrumbs.value = page.breadcrumbs ?? []
    items.value = page.items ?? []
    totalBlueprints.value = page.totalBlueprints ?? 0
    totalFolders.value = page.totalFolders ?? 0

    // 若当前目录存在与 initial 路径匹配的蓝图，自动回显选中态
    if (props.initial?.mode === 'file' && props.initial.file?.path) {
      const targetKey = normalizePathForCompare(props.initial.file.path)
      const matched = items.value.find((item) => (
        item.type === 'blueprint'
        && !resolveBlueprintDisabledReason(item)
        && normalizePathForCompare(resolveBlueprintLibraryPath(item)) === targetKey
      ))
      if (matched) {
        selectedId.value = matched.id
        highlightedId.value = matched.id
        void ensureBlueprintDetail(matched)
      } else if (!items.value.some((item) => item.id === selectedId.value)) {
        selectedId.value = ''
        highlightedId.value = ''
      }
    } else if (!items.value.some((item) => item.id === selectedId.value)) {
      selectedId.value = ''
      highlightedId.value = ''
    }
  } catch (error) {
    if (seq !== loadSequence) return
    loadError.value = `读取盒子蓝图库失败：${formatErrorMessage(error)}`
  } finally {
    if (seq === loadSequence) {
      loading.value = false
    }
  }
}

async function ensureBlueprintDetail(item: environment.EnvironmentBlueprintItem): Promise<environment.EnvironmentBlueprintDetail | null> {
  const existing = detailCache.value[item.id]
  if (existing && !existing.loading) {
    return existing.detail
  }
  detailCache.value = {
    ...detailCache.value,
    [item.id]: {loading: true, detail: null, error: ''},
  }
  try {
    const detail = await GetBlueprintDetail(item.id)
    detailCache.value = {
      ...detailCache.value,
      [item.id]: {loading: false, detail, error: ''},
    }
    return detail
  } catch (error) {
    detailCache.value = {
      ...detailCache.value,
      [item.id]: {loading: false, detail: null, error: formatErrorMessage(error)},
    }
    return null
  }
}

watch(() => props.show, (open) => {
  confirmSequence++
  confirming.value = false
  if (!open) {
    loadSequence++
    loading.value = false
    return
  }
  keyword.value = ''
  loadError.value = ''
  detailCache.value = {}
  if (props.initial?.mode === 'inline') {
    activeTab.value = 'inline'
    inlineName.value = props.initial.name
    inlineCode.value = props.initial.blueprintCode || ''
  } else {
    activeTab.value = 'library'
    inlineName.value = ''
    inlineCode.value = ''
  }
  void loadBlueprintDirectory('', true)
  if (activeTab.value === 'library') {
    void nextTick(() => {
      searchInputRef.value?.focus({preventScroll: true})
    })
  }
})

watch(activeTab, (tab) => {
  if (props.show && tab === 'library') {
    void nextTick(() => {
      searchInputRef.value?.focus({preventScroll: true})
    })
  }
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

function moveHighlight(delta: 1 | -1): void {
  const list = navigableItems.value
  if (!list.length) return
  const currentIdx = list.findIndex((item) => item.id === highlightedId.value)
  const nextIdx = currentIdx < 0
    ? (delta > 0 ? 0 : list.length - 1)
    : (currentIdx + delta + list.length) % list.length
  const nextItem = list[nextIdx]
  if (!nextItem) return
  highlightedId.value = nextItem.id
  if (nextItem.type === 'blueprint') {
    selectedId.value = nextItem.id
    void ensureBlueprintDetail(nextItem)
  }
  scrollRowIntoView(nextItem.id)
}

function handleCommandKeydown(event: KeyboardEvent): void {
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    moveHighlight(1)
    return
  }
  if (event.key === 'ArrowUp') {
    event.preventDefault()
    moveHighlight(-1)
    return
  }
  if (event.key === 'Enter') {
    const current = highlightedItem.value ?? selectedItem.value
    if (!current) return
    event.preventDefault()
    if (current.type === 'folder') {
      navigateToFolder(current.id)
      return
    }
    if (!resolveBlueprintDisabledReason(current)) {
      selectedId.value = current.id
      void confirmSelection()
    }
    return
  }
  if (event.key === 'Backspace' && !keyword.value && breadcrumbs.value.length > 0) {
    event.preventDefault()
    const parentCrumb = breadcrumbs.value[breadcrumbs.value.length - 2]
    navigateToFolder(parentCrumb?.id ?? '')
    return
  }
  if (event.key === 'Escape' && keyword.value) {
    event.preventDefault()
    event.stopPropagation()
    keyword.value = ''
  }
}

function handleRowClick(item: environment.EnvironmentBlueprintItem): void {
  if (item.type === 'folder') {
    keyword.value = ''
    selectedId.value = ''
    highlightedId.value = ''
    void loadBlueprintDirectory(item.id)
    return
  }
  if (resolveBlueprintDisabledReason(item)) return
  selectedId.value = item.id
  highlightedId.value = item.id
  void ensureBlueprintDetail(item)
}

function handleRowDoubleClick(item: environment.EnvironmentBlueprintItem): void {
  if (item.type !== 'blueprint' || resolveBlueprintDisabledReason(item)) return
  selectedId.value = item.id
  highlightedId.value = item.id
  void confirmSelection()
}

function navigateToFolder(parentId: string): void {
  if (parentId === currentParentId.value && !keyword.value) return
  keyword.value = ''
  selectedId.value = ''
  highlightedId.value = ''
  void loadBlueprintDirectory(parentId)
}

async function handlePickLocalFile(): Promise<void> {
  if (pickingLocal.value || confirming.value) return
  const seq = ++confirmSequence
  pickingLocal.value = true
  try {
    const result = await selectForumResourceFile('blueprint')
    if (!props.show || seq !== confirmSequence) return
    if (result.canceled || !result.files.length) return
    const file = result.files[0]
    emit('confirm', {
      mode: 'file',
      name: file.name,
      file,
    })
    emit('update:show', false)
  } catch (error) {
    if (props.show && seq === confirmSequence) {
      message.error(formatErrorMessage(error))
    }
  } finally {
    pickingLocal.value = false
  }
}

async function confirmSelection(): Promise<void> {
  if (!canConfirm.value) return

  if (activeTab.value === 'inline') {
    emit('confirm', {
      mode: 'inline',
      name: inlineName.value.trim(),
      blueprintCode: inlineCode.value.trim(),
    })
    emit('update:show', false)
    return
  }

  const item = selectedItem.value
  if (!item) return
  const ext = (item.extension || '').toLowerCase()

  if (ext === '.bp') {
    const seq = ++confirmSequence
    confirming.value = true
    try {
      const detail = await ensureBlueprintDetail(item)
      // 异步解析返回后确认弹窗仍打开且属于当前确认请求，避免用户中途关闭后静默插入。
      if (!props.show || seq !== confirmSequence) return
      const trimmedCode = detail?.code?.trim() || ''
      if (!trimmedCode) {
        message.error('无法读取该 .bp 蓝图编码，请改用 .txt 蓝图或手动粘贴编码。')
        return
      }
      if (new TextEncoder().encode(trimmedCode).length > maxBlueprintBytes.value) {
        message.error('该蓝图编码体积超出限制，无法插入。')
        return
      }
      emit('confirm', {
        mode: 'inline',
        name: item.name,
        blueprintCode: trimmedCode,
      })
      emit('update:show', false)
    } finally {
      if (seq === confirmSequence) {
        confirming.value = false
      }
    }
    return
  }

  const filePath = resolveBlueprintLibraryPath(item)
  if (!filePath) {
    message.error('未能解析盒子蓝图库路径，请刷新后重试或改用本地选择。')
    return
  }
  const fileName = item.relativePath.replace(/\\/g, '/').split('/').pop() || `${item.name}.txt`
  const file: ForumSelectedLocalFile = {
    path: filePath,
    name: fileName,
    size: item.sizeBytes,
    ext: '.txt',
    contentType: 'text/plain; charset=utf-8',
  }
  emit('confirm', {
    mode: 'file',
    name: item.name || fileName,
    file,
  })
  emit('update:show', false)
}
</script>

<template>
  <!-- ~ 选择蓝图指令面板（高密度文件浏览器 + 粘贴蓝图编码） -->
  <!-- * 说明：采用单一细线分层结构展示盒子托管蓝图目录与文件，去除冗余卡片网格与胶囊标签；支持粘贴编码及本地 .txt 选择 -->
  <!-- * 交互：打开自动聚焦检索框；方向键 ↑/↓ 选择、Enter 进目录或插入正文、Backspace 返回上级、双击直接插入 -->
  <!-- * 依赖：ForumResourcePickerShell、EnvironmentManagerService 与 selectForumResourceFile -->
  <!-- * 边界：二进制结构解析失败不阻塞合法 .txt 上传；超限、空文件与不支持格式置灰禁选 -->
  <ForumResourcePickerShell
    :show="show"
    title="选择蓝图"
    :tabs="tabs"
    :active-tab="activeTab"
    :close-disabled="confirming || pickingLocal"
    @update:show="emit('update:show', $event)"
    @update:active-tab="(key) => (activeTab = key as 'library' | 'inline')"
  >
    <template #icon>
      <FileCode2 :size="15" :stroke-width="1.9" />
    </template>

    <!-- 蓝图库模式：顶部无缝检索条 -->
    <template v-if="activeTab === 'library'" #command>
      <div class="rp-command-bar">
        <label class="rp-search-wrap">
          <Search :size="14" class="rp-search-icon" aria-hidden="true" />
          <input
            ref="searchInputRef"
            v-model="keyword"
            type="text"
            class="rp-search-input"
            placeholder="筛选当前目录的蓝图或文件夹…"
            aria-label="筛选蓝图或文件夹"
            @keydown="handleCommandKeydown"
          />
          <button
            v-if="keyword"
            type="button"
            class="rp-search-clear"
            aria-label="清空筛选"
            @mousedown.prevent
            @click="keyword = ''"
          >
            <X :size="12" />
          </button>
        </label>

        <span v-if="!loading && !loadError" class="rp-command-meta type-mono">
          {{ totalBlueprints }} 蓝图<template v-if="totalFolders > 0"> · {{ totalFolders }} 目录</template>
        </span>

        <button
          type="button"
          class="rp-command-btn"
          title="刷新盒子蓝图库"
          aria-label="刷新盒子蓝图库"
          :disabled="loading"
          @click="loadBlueprintDirectory(currentParentId, true)"
        >
          <RefreshCw :size="13" :class="{'rp-spin': loading}" />
        </button>
      </div>
    </template>

    <!-- 蓝图库模式：细线面包屑条 -->
    <template v-if="activeTab === 'library' && breadcrumbs.length > 0" #subbar>
      <nav class="rp-subbar bp-breadcrumbs" aria-label="蓝图目录路径">
        <button type="button" class="bp-crumb" @click="navigateToFolder('')">
          <FolderOpen :size="12" />
          <span>全部蓝图</span>
        </button>
        <template v-for="(crumb, idx) in breadcrumbs" :key="crumb.id">
          <ChevronRight :size="11" class="bp-crumb-sep" aria-hidden="true" />
          <button
            type="button"
            class="bp-crumb"
            :class="{'is-current': idx === breadcrumbs.length - 1}"
            @click="navigateToFolder(crumb.id)"
          >
            <span>{{ crumb.name }}</span>
          </button>
        </template>
      </nav>
    </template>

    <!-- 主内容区：盒子蓝图库单列文件浏览器 -->
    <template v-if="activeTab === 'library'">
      <div v-if="loadError" class="rp-empty is-error">
        <p class="rp-empty-title">读取蓝图库失败</p>
        <p class="rp-empty-desc">{{ loadError }}</p>
        <n-button size="tiny" secondary @click="loadBlueprintDirectory(currentParentId, true)">重试</n-button>
      </div>

      <div
        v-else-if="loading && !items.length"
        class="rp-list-viewport"
        role="status"
        aria-label="正在读取蓝图列表"
        aria-busy="true"
      >
        <div v-for="(row, idx) in skeletonRows" :key="idx" class="rp-row is-skeleton" aria-hidden="true">
          <span class="ds-skel ds-skel-soft ds-skel-round" style="width: 16px; height: 16px;" />
          <div class="rp-row-main">
            <span class="ds-skel ds-skel-strong" :style="{width: row.nameWidth, height: '13px'}" />
          </div>
          <div class="rp-row-cols">
            <span v-if="!row.isFolder" class="ds-skel ds-skel-soft" style="width: 24px; height: 11px;" />
            <span class="ds-skel ds-skel-soft" :style="{width: row.sizeWidth, height: '11px'}" />
            <span class="ds-skel ds-skel-soft" style="width: 38px; height: 11px;" />
          </div>
        </div>
      </div>

      <div v-else-if="!filteredItems.length" class="rp-empty">
        <template v-if="keyword.trim()">
          <p class="rp-empty-title">未找到匹配项</p>
          <p class="rp-empty-desc">当前目录下没有名称包含「{{ keyword.trim() }}」的蓝图或文件夹。</p>
          <n-button size="tiny" secondary @click="keyword = ''">清空筛选</n-button>
        </template>
        <template v-else>
          <p class="rp-empty-title">{{ currentParentId ? '该目录暂无蓝图' : '盒子蓝图库暂无托管蓝图' }}</p>
          <p class="rp-empty-desc">
            {{ currentParentId ? '可返回上级目录继续浏览，或从左下角选择本地 .txt 蓝图文件。' : '可先在「资源 → 蓝图」导入管理，或切换「粘贴编码」/ 左下角选择本地 .txt 文件。' }}
          </p>
          <n-button v-if="currentParentId" size="tiny" secondary @click="navigateToFolder('')">返回根目录</n-button>
        </template>
      </div>

      <div
        v-else
        ref="listViewportRef"
        class="rp-list-viewport"
        role="listbox"
        aria-label="盒子托管蓝图列表"
      >
        <button
          v-for="item in filteredItems"
          :key="item.id"
          type="button"
          role="option"
          :data-row-id="item.id"
          class="rp-row bp-row"
          :class="{
            'is-folder': item.type === 'folder',
            'is-enabled': item.type === 'blueprint' && item.state === 'enabled' && !resolveBlueprintDisabledReason(item),
            'is-selected': selectedId === item.id || highlightedId === item.id,
            'is-disabled': item.type === 'blueprint' && Boolean(resolveBlueprintDisabledReason(item)),
          }"
          :disabled="item.type === 'blueprint' && Boolean(resolveBlueprintDisabledReason(item))"
          :aria-selected="item.type === 'blueprint' ? selectedId === item.id : highlightedId === item.id"
          :title="resolveBlueprintDisabledReason(item) || `${item.name}${item.type === 'blueprint' ? `（${resolveBlueprintStatusText(item)}）` : ''}`"
          @click="handleRowClick(item)"
          @dblclick="handleRowDoubleClick(item)"
        >
          <span class="rp-row-icon bp-row-icon" aria-hidden="true">
            <Folder v-if="item.type === 'folder'" :size="15" :stroke-width="1.85" />
            <FileCode2 v-else :size="15" :stroke-width="1.85" />
          </span>

          <div class="rp-row-main">
            <span class="rp-row-name">{{ item.name }}</span>
            <span
              v-if="item.type === 'blueprint' && !resolveBlueprintDisabledReason(item) && item.state === 'enabled'"
              class="bp-enabled-dot"
              title="已在游戏目录启用"
              aria-label="已启用"
            />
            <span
              v-else-if="item.type === 'blueprint' && resolveBlueprintDisabledReason(item)"
              class="rp-micro-tag is-error"
            >
              {{ resolveBlueprintDisabledReason(item) }}
            </span>
          </div>

          <div class="rp-row-cols">
            <template v-if="item.type === 'folder'">
              <span class="rp-col-muted type-mono bp-col-ext">{{ item.childCount }} 项</span>
              <span class="rp-col-secondary type-mono bp-col-size">{{ item.sizeBytes > 0 ? formatFileSize(item.sizeBytes) : '—' }}</span>
              <span class="rp-col-muted type-mono bp-col-date">—</span>
            </template>
            <template v-else>
              <span class="rp-col-muted type-display bp-col-ext">{{ resolveFormatLabel(item) }}</span>
              <span class="rp-col-secondary type-mono bp-col-size">{{ formatFileSize(item.sizeBytes) }}</span>
              <span class="rp-col-muted type-mono bp-col-date">{{ formatCompactDate(item.updatedAt) }}</span>
            </template>

            <span
              class="rp-row-trail"
              :class="{'is-brand': item.type === 'blueprint' && selectedId === item.id}"
              aria-hidden="true"
            >
              <ChevronRight v-if="item.type === 'folder'" :size="14" />
              <Check v-else-if="selectedId === item.id" :size="14" :stroke-width="2.4" />
            </span>
          </div>
        </button>
      </div>
    </template>

    <!-- 主内容区：粘贴蓝图编码表单 -->
    <div v-else class="rp-form-pane">
      <div class="rp-field">
        <label class="rp-field-label" for="bp-inline-name">蓝图名称</label>
        <n-input
          id="bp-inline-name"
          v-model:value="inlineName"
          size="small"
          placeholder="例如：黑雾防线全自动产线"
          maxlength="120"
          clearable
        />
      </div>

      <div class="rp-field">
        <div class="rp-field-head">
          <label class="rp-field-label" for="bp-inline-code">蓝图编码</label>
          <span v-if="inlineCodeBytes > 0" class="rp-field-meta type-mono" :class="{'is-error': isInlineTooLarge}">
            {{ formatFileSize(inlineCodeBytes) }}
          </span>
        </div>
        <n-input
          id="bp-inline-code"
          v-model:value="inlineCode"
          type="textarea"
          class="type-mono"
          :autosize="{minRows: 6, maxRows: 10}"
          placeholder="粘贴游戏内复制的 BLUEPRINT:... 编码"
        />
      </div>

      <div v-if="isInlineTooLarge" class="rp-inline-status is-error" role="alert">
        蓝图编码体积超出限制，无法提交。
      </div>
    </div>

    <!-- 蓝图库模式：底部检视条 -->
    <template v-if="activeTab === 'library'" #inspector>
      <div class="rp-inspector">
        <div v-if="selectedItem" class="rp-inspector-main">
          <span class="rp-inspector-title" :title="selectedItem.name">{{ selectedItem.name }}</span>
          <span v-if="resolveParentFolderHint(selectedItem.relativePath)" class="bp-inspector-folder type-mono">
            {{ resolveParentFolderHint(selectedItem.relativePath) }}
          </span>
          <span class="rp-inspector-sep" aria-hidden="true">·</span>

          <template v-if="selectedDetailEntry?.loading">
            <span class="rp-inspector-metric" aria-hidden="true">
              建筑 <span class="ds-skel ds-skel-strong ds-skel-inline" style="width: 34px; height: 11px;" />
            </span>
            <span class="rp-inspector-metric" aria-hidden="true">
              尺寸 <span class="ds-skel ds-skel-soft ds-skel-inline" style="width: 42px; height: 11px;" />
            </span>
          </template>
          <template v-else-if="selectedMetaMetrics">
            <span class="rp-inspector-metric">
              建筑 <strong class="type-display">{{ selectedMetaMetrics.buildings.toLocaleString() }}</strong>
            </span>
            <span v-if="selectedMetaMetrics.footprint" class="rp-inspector-metric">
              尺寸 <strong class="type-mono">{{ selectedMetaMetrics.footprint }}</strong>
            </span>
            <span v-if="selectedMetaMetrics.areas > 1" class="rp-inspector-metric">
              区域 <strong class="type-display">{{ selectedMetaMetrics.areas }}</strong>
            </span>
            <span v-if="selectedMetaMetrics.version" class="rp-inspector-metric">
              版本 <strong class="type-mono">{{ selectedMetaMetrics.version }}</strong>
            </span>
          </template>
          <span v-else-if="selectedDetailEntry?.error" class="rp-inspector-muted">
            {{ selectedItem.extension.toLowerCase() === '.bp' ? '无法读取 .bp 编码，请改选 .txt' : '结构摘要暂不可用，仍按原 .txt 上传' }}
          </span>
          <span v-else class="rp-inspector-muted type-mono">
            {{ formatCompactDateTime(selectedItem.updatedAt) }}
          </span>
        </div>

        <div v-else class="rp-inspector-main">
          <span class="rp-inspector-muted">
            支持 .txt / .bp 蓝图，双击条目可快速插入
          </span>
        </div>

        <span v-if="selectedItem" class="rp-command-meta type-mono">
          {{ formatFileSize(selectedItem.sizeBytes) }}
        </span>
      </div>
    </template>

    <template #footer-left>
      <button
        type="button"
        class="rp-footer-action"
        :disabled="pickingLocal || confirming"
        @click="handlePickLocalFile"
      >
        <FolderOpen :size="13" />
        <span>{{ pickingLocal ? '正在选择…' : '本地 .txt 文件' }}</span>
      </button>
    </template>

    <template v-if="activeTab === 'library'" #footer-hint>
      <span class="rp-kbd-hints">
        <span><kbd>↑</kbd><kbd>↓</kbd>选择</span>
        <span><kbd>Enter</kbd>确认</span>
      </span>
    </template>

    <template #footer-right>
      <n-button size="small" secondary :disabled="confirming" @click="emit('update:show', false)">取消</n-button>
      <n-button size="small" type="primary" :loading="confirming" :disabled="!canConfirm" @click="confirmSelection">
        插入到正文
      </n-button>
    </template>
  </ForumResourcePickerShell>
</template>

<style scoped lang="scss">
@use '../../styles/forum-resource-picker';

.bp-breadcrumbs {
  flex-wrap: wrap;
  gap: 3px;
}

.bp-crumb {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 1px 5px;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 11.5px;
  cursor: pointer;
  transition: background-color 120ms ease, color 120ms ease;

  &:hover {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &.is-current {
    color: var(--ds-text-primary);
    font-weight: 600;
  }
}

.bp-crumb-sep {
  color: var(--ds-text-muted);
  flex-shrink: 0;
}

.bp-row {
  &.is-folder .bp-row-icon {
    color: var(--ds-folder-accent);
  }

  &.is-enabled .bp-row-icon {
    color: var(--ds-res-on);
  }
}

.bp-enabled-dot {
  width: 6px;
  height: 6px;
  border-radius: 999px;
  background: var(--ds-res-on);
  flex-shrink: 0;
}

.bp-col-ext {
  width: 36px;
  font-size: 10.5px;
  font-weight: 600;
}

.bp-col-size {
  width: 64px;
}

.bp-col-date {
  width: 44px;
}

.bp-inspector-folder {
  font-size: 11px;
  color: var(--ds-folder-accent);
}

@media (max-width: 560px) {
  .bp-col-date {
    display: none;
  }
}
</style>
