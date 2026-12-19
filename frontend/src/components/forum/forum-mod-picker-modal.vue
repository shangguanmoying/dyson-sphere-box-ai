<script setup lang="ts">
import {Check, FolderOpen, Package, RefreshCw, Search, X} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {computed, nextTick, onBeforeUnmount, ref, watch} from 'vue'
import {GetRemotePackageList} from '../../../wailsjs/go/modDependence/MarketplaceService'
import type {modDependence} from '../../../wailsjs/go/models'
import {selectForumResourceFile} from '../../services/forum'
import type {ForumModDraft} from '../../types/forum'
import {formatErrorMessage, formatFileSize} from '../../utils/format'
import {buildThunderstorePackageUrl, isValidThunderstoreVersion, parseThunderstoreUrl} from '../../utils/forum-markdown'
import ForumResourcePickerShell, {type ResourcePickerTabItem} from './forum-resource-picker-shell.vue'

// =============== 模组资源指令式选择器 ===============
// 说明：统一承接工具栏与右侧检查栏的「模组 / 换模组」单击入口，整合 Thunderstore 市场检索、粘贴链接与本地 .zip 压缩包上传。
// 交互：打开自动聚焦检索框；输入后防抖检索或按回车立即检索；支持 ↑/↓ 选择、回车/双击插入正文与版本锁定开关。
// 边界：本地模组压缩包限 .zip 且遵循论坛文件大小校验；Thunderstore 链接校验严格对齐服务端包坐标与版本契约。

const props = defineProps<{
  show: boolean
  initial?: ForumModDraft | null
}>()

const emit = defineEmits<{
  (event: 'update:show', value: boolean): void
  (event: 'confirm', draft: ForumModDraft): void
}>()

const message = useMessage()
const activeTab = ref<'market' | 'url'>('market')
const keyword = ref('')
const lastLoadedKeyword = ref('')
const loading = ref(false)
const loadError = ref('')
const pickingLocal = ref(false)
const packages = ref<modDependence.RemoteModPackageDTO[]>([])
const selectedPack = ref<modDependence.RemoteModPackageDTO | null>(null)
const lockVersion = ref(true)

const urlInput = ref('')
const urlVersionOverride = ref('')

const searchInputRef = ref<HTMLInputElement | null>(null)
const listViewportRef = ref<HTMLElement | null>(null)

const marketSkeletonRows = [
  {titleWidth: '42%', coordWidth: '58%'},
  {titleWidth: '34%', coordWidth: '48%'},
  {titleWidth: '50%', coordWidth: '62%'},
  {titleWidth: '38%', coordWidth: '52%'},
  {titleWidth: '46%', coordWidth: '54%'},
  {titleWidth: '36%', coordWidth: '46%'},
] as const

const tabs = computed<readonly ResourcePickerTabItem[]>(() => [
  {key: 'market', label: '模组市场'},
  {key: 'url', label: '粘贴链接'},
])

const parsedUrl = computed(() => parseThunderstoreUrl(urlInput.value))
let loadSequence = 0
let pickSequence = 0
let searchDebounceTimer: ReturnType<typeof setTimeout> | null = null

function clearSearchDebounce(): void {
  if (searchDebounceTimer !== null) {
    clearTimeout(searchDebounceTimer)
    searchDebounceTimer = null
  }
}

async function loadMarketPackages(): Promise<void> {
  clearSearchDebounce()
  const query = keyword.value.trim()
  const seq = ++loadSequence
  loading.value = true
  loadError.value = ''
  try {
    const result = await GetRemotePackageList('thunderstore', 1, 24, query)
    if (seq !== loadSequence) return
    lastLoadedKeyword.value = query
    packages.value = result.list ?? []
    if (selectedPack.value && !packages.value.some((pack) => pack.key === selectedPack.value?.key)) {
      selectedPack.value = null
    }
  } catch {
    if (seq !== loadSequence) return
    loadError.value = '读取 Thunderstore 模组市场失败，请稍后重试或改用粘贴链接。'
  } finally {
    if (seq === loadSequence) {
      loading.value = false
    }
  }
}

watch(keyword, (next) => {
  if (!props.show || activeTab.value !== 'market') return
  clearSearchDebounce()
  if (next.trim() === lastLoadedKeyword.value) return
  searchDebounceTimer = setTimeout(() => {
    searchDebounceTimer = null
    void loadMarketPackages()
  }, 340)
})

watch(() => props.show, (open) => {
  pickSequence += 1
  clearSearchDebounce()
  if (!open) {
    loadSequence++
    loading.value = false
    pickingLocal.value = false
    return
  }
  selectedPack.value = null
  loadError.value = ''
  if (props.initial?.mode === 'thunderstore' && props.initial.url && !props.initial.namespace) {
    activeTab.value = 'url'
    urlInput.value = props.initial.url
    urlVersionOverride.value = props.initial.version || ''
  } else {
    activeTab.value = 'market'
    urlInput.value = props.initial?.mode === 'thunderstore' ? (props.initial.url || '') : ''
    urlVersionOverride.value = props.initial?.mode === 'thunderstore' ? (props.initial.version || '') : ''
  }
  if (!packages.value.length) {
    void loadMarketPackages()
  }
  if (activeTab.value === 'market') {
    void nextTick(() => {
      searchInputRef.value?.focus({preventScroll: true})
    })
  }
})

watch(activeTab, (tab) => {
  if (props.show && tab === 'market') {
    void nextTick(() => {
      searchInputRef.value?.focus({preventScroll: true})
    })
  }
})

onBeforeUnmount(() => {
  clearSearchDebounce()
})

const overrideVersionTrimmed = computed(() => urlVersionOverride.value.trim())
const versionConflict = computed(() => {
  if (!overrideVersionTrimmed.value) return false
  if (!isValidThunderstoreVersion(overrideVersionTrimmed.value)) return true
  if (parsedUrl.value.version && parsedUrl.value.version !== overrideVersionTrimmed.value) return true
  return false
})

const canConfirm = computed(() => {
  if (pickingLocal.value) return false
  if (activeTab.value === 'market') {
    return Boolean(selectedPack.value?.namespace && selectedPack.value?.name)
  }
  return parsedUrl.value.valid && !versionConflict.value
})

// =============== 列表键盘导航与本地压缩包选择 ===============
function scrollRowIntoView(key: string): void {
  void nextTick(() => {
    const host = listViewportRef.value
    if (!host) return
    const target = host.querySelector<HTMLElement>(`[data-row-id="${CSS.escape(key)}"]`)
    target?.scrollIntoView({block: 'nearest'})
  })
}

function moveSelection(delta: 1 | -1): void {
  const list = packages.value
  if (!list.length) return
  const currentIdx = list.findIndex((pack) => pack.key === selectedPack.value?.key)
  const nextIdx = currentIdx < 0
    ? (delta > 0 ? 0 : list.length - 1)
    : (currentIdx + delta + list.length) % list.length
  const nextPack = list[nextIdx]
  if (!nextPack) return
  selectedPack.value = nextPack
  scrollRowIntoView(nextPack.key)
}

function handleSearchKeydown(event: KeyboardEvent): void {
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
  if (event.key === 'Enter') {
    event.preventDefault()
    if (keyword.value.trim() !== lastLoadedKeyword.value) {
      void loadMarketPackages()
      return
    }
    if (selectedPack.value) {
      confirmSelection()
      return
    }
    void loadMarketPackages()
    return
  }
  if (event.key === 'Escape' && keyword.value) {
    event.preventDefault()
    event.stopPropagation()
    keyword.value = ''
  }
}

function handleClearSearch(): void {
  keyword.value = ''
  if (lastLoadedKeyword.value !== '') {
    void loadMarketPackages()
  }
}

async function handlePickLocalZip(): Promise<void> {
  if (pickingLocal.value) return
  const seq = ++pickSequence
  pickingLocal.value = true
  try {
    const result = await selectForumResourceFile('mod')
    if (!props.show || seq !== pickSequence) return
    if (result.canceled || !result.files.length) return
    const file = result.files[0]
    emit('confirm', {
      mode: 'file',
      label: file.name,
      file,
    })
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
  if (!canConfirm.value) return
  if (activeTab.value === 'market') {
    const pack = selectedPack.value
    if (!pack) return
    const version = lockVersion.value && isValidThunderstoreVersion(pack.version || '') ? pack.version : undefined
    // 服务端契约：有版本号时可直接传 {namespace, packageName, version}；未锁定版本（普通包页）则传规范化包页 url 且不带 namespace/packageName。
    emit('confirm', {
      mode: 'thunderstore',
      label: pack.displayName || `${pack.namespace}/${pack.name}`,
      namespace: pack.namespace,
      packageName: pack.name,
      version,
      url: version ? undefined : buildThunderstorePackageUrl(pack.namespace, pack.name),
    })
    emit('update:show', false)
    return
  }

  const parsed = parsedUrl.value
  if (!parsed.valid || versionConflict.value) return
  const version = overrideVersionTrimmed.value || parsed.version || undefined
  emit('confirm', {
    mode: 'thunderstore',
    label: parsed.namespace && parsed.packageName
      ? `${parsed.namespace}/${parsed.packageName}`
      : parsed.url,
    namespace: parsed.namespace,
    packageName: parsed.packageName,
    version,
    url: parsed.url,
  })
  emit('update:show', false)
}
</script>

<template>
  <!-- ~ 选择模组指令面板（Thunderstore 市场 + 粘贴链接 + 本地 .zip 上传） -->
  <!-- * 说明：整合原先的二段下拉与弹窗，以统一细线指令面板承载市场搜索、包链接粘贴与本地 .zip 选择 -->
  <!-- * 交互：输入防抖检索或回车即时搜索；↑/↓ 选择模组、双击/回车插入正文；选中项可在底条勾选是否锁定版本 -->
  <!-- * 依赖：ForumResourcePickerShell、MarketplaceService.GetRemotePackageList 与 selectForumResourceFile -->
  <!-- * 边界：本地压缩包限 .zip 并由后端校验大小；链接版本冲突时阻止提交并给出明确说明 -->
  <ForumResourcePickerShell
    :show="show"
    title="选择模组"
    :tabs="tabs"
    :active-tab="activeTab"
    :close-disabled="pickingLocal"
    @update:show="emit('update:show', $event)"
    @update:active-tab="(key) => (activeTab = key as 'market' | 'url')"
  >
    <template #icon>
      <Package :size="15" :stroke-width="1.9" />
    </template>

    <!-- 市场模式：顶部无缝搜索条 -->
    <template v-if="activeTab === 'market'" #command>
      <div class="rp-command-bar">
        <label class="rp-search-wrap">
          <Search :size="14" class="rp-search-icon" aria-hidden="true" />
          <input
            ref="searchInputRef"
            v-model="keyword"
            type="text"
            class="rp-search-input"
            placeholder="搜索 Thunderstore 模组名、作者或命名空间…"
            aria-label="搜索 Thunderstore 模组"
            @keydown="handleSearchKeydown"
          />
          <button
            v-if="keyword"
            type="button"
            class="rp-search-clear"
            aria-label="清空搜索"
            @mousedown.prevent
            @click="handleClearSearch"
          >
            <X :size="12" />
          </button>
        </label>

        <span v-if="!loading && !loadError && packages.length > 0" class="rp-command-meta type-mono">
          {{ packages.length }} 项
        </span>

        <button
          type="button"
          class="rp-command-btn"
          title="重新搜索模组市场"
          aria-label="重新搜索模组市场"
          :disabled="loading"
          @click="loadMarketPackages"
        >
          <RefreshCw :size="13" :class="{'rp-spin': loading}" />
        </button>
      </div>
    </template>

    <!-- 主内容区：模组市场单列列表 -->
    <template v-if="activeTab === 'market'">
      <div v-if="loadError" class="rp-empty is-error">
        <p class="rp-empty-title">读取模组市场失败</p>
        <p class="rp-empty-desc">{{ loadError }}</p>
        <n-button size="tiny" secondary @click="loadMarketPackages">重试</n-button>
      </div>

      <div
        v-else-if="loading && !packages.length"
        class="rp-list-viewport"
        role="status"
        aria-label="正在读取模组列表"
        aria-busy="true"
      >
        <div v-for="(row, idx) in marketSkeletonRows" :key="idx" class="rp-row mod-row is-skeleton" aria-hidden="true">
          <span class="ds-skel ds-skel-soft ds-skel-round" style="width: 16px; height: 16px;" />
          <div class="rp-row-stack">
            <span class="ds-skel ds-skel-strong" :style="{width: row.titleWidth, height: '13px'}" />
            <span class="ds-skel ds-skel-soft" :style="{width: row.coordWidth, height: '11px'}" />
          </div>
          <span class="ds-skel ds-skel-soft" style="width: 44px; height: 11px;" />
        </div>
      </div>

      <div v-else-if="!packages.length" class="rp-empty">
        <p class="rp-empty-title">没有找到匹配的 Thunderstore 模组</p>
        <p class="rp-empty-desc">可更换关键词重试、切换「粘贴链接」直接填包地址，或从左下角上传本地 .zip 压缩包。</p>
        <n-button v-if="keyword.trim()" size="tiny" secondary @click="handleClearSearch">清空搜索</n-button>
      </div>

      <div
        v-else
        ref="listViewportRef"
        class="rp-list-viewport"
        role="listbox"
        aria-label="Thunderstore 模组列表"
      >
        <button
          v-for="pack in packages"
          :key="pack.key"
          type="button"
          role="option"
          :data-row-id="pack.key"
          class="rp-row mod-row"
          :class="{'is-selected': selectedPack?.key === pack.key}"
          :aria-selected="selectedPack?.key === pack.key"
          @click="selectedPack = pack"
          @dblclick="selectedPack = pack; confirmSelection()"
        >
          <span class="rp-row-icon" aria-hidden="true">
            <Package :size="15" :stroke-width="1.85" />
          </span>

          <div class="rp-row-stack">
            <span class="rp-row-name">{{ pack.displayName || pack.name }}</span>
            <span class="rp-row-sub type-mono">{{ pack.namespace }} / {{ pack.name }}</span>
          </div>

          <div class="rp-row-cols">
            <span v-if="pack.version" class="rp-col-secondary type-mono mod-col-ver">v{{ pack.version }}</span>
            <span
              class="rp-row-trail"
              :class="{'is-brand': selectedPack?.key === pack.key}"
              aria-hidden="true"
            >
              <Check v-if="selectedPack?.key === pack.key" :size="14" :stroke-width="2.4" />
            </span>
          </div>
        </button>
      </div>
    </template>

    <!-- 主内容区：粘贴 Thunderstore 链接 -->
    <div v-else class="rp-form-pane">
      <div class="rp-field">
        <label class="rp-field-label" for="mod-url-input">Thunderstore 戴森球计划链接</label>
        <n-input
          id="mod-url-input"
          v-model:value="urlInput"
          size="small"
          class="type-mono"
          placeholder="https://thunderstore.io/c/dyson-sphere-program/p/命名空间/包名/"
          clearable
        />
      </div>

      <div class="rp-field">
        <label class="rp-field-label" for="mod-ver-input">指定版本号（可选）</label>
        <n-input
          id="mod-ver-input"
          v-model:value="urlVersionOverride"
          size="small"
          class="type-mono"
          placeholder="留空则跟随链接；若链接不含版本则指向普通包主页"
          clearable
        />
      </div>

      <div
        v-if="urlInput.trim()"
        class="rp-inline-status"
        :class="parsedUrl.valid && !versionConflict ? 'is-valid' : 'is-warn'"
        role="status"
      >
        <template v-if="parsedUrl.valid && !versionConflict">
          <span>已识别包坐标：</span>
          <strong class="type-mono">{{ parsedUrl.namespace }} / {{ parsedUrl.packageName }}</strong>
          <span class="type-mono">
            {{ overrideVersionTrimmed || parsedUrl.version ? `· v${overrideVersionTrimmed || parsedUrl.version}` : '· 普通包主页（不锁定版本）' }}
          </span>
        </template>
        <template v-else-if="parsedUrl.valid && versionConflict">
          版本号格式需为 x.y.z，且不能与链接中已包含的版本冲突。
        </template>
        <template v-else>
          请输入 https://thunderstore.io 的戴森球包页（/c/dyson-sphere-program/p/命名空间/包名/）、版本页或官方下载链接。
        </template>
      </div>
    </div>

    <!-- 市场模式：底部检视与版本锁定条 -->
    <template v-if="activeTab === 'market'" #inspector>
      <div class="rp-inspector">
        <div v-if="selectedPack" class="rp-inspector-main mod-inspector-selected">
          <span class="rp-inspector-title type-mono" :title="`${selectedPack.namespace}/${selectedPack.name}`">
            {{ selectedPack.namespace }} / {{ selectedPack.name }}
          </span>
          <span class="rp-inspector-sep" aria-hidden="true">·</span>
          <n-checkbox v-model:checked="lockVersion" size="small" class="mod-lock-checkbox">
            锁定 v{{ selectedPack.version }}（取消则指向包主页）
          </n-checkbox>
        </div>
        <div v-else class="rp-inspector-main">
          <span v-if="initial?.mode === 'file' && initial.file" class="rp-inspector-muted">
            当前已附带本地包 <strong class="type-mono">{{ initial.file.name }}</strong>（{{ formatFileSize(initial.file.size) }}）
          </span>
          <span v-else class="rp-inspector-muted">
            支持引用 Thunderstore 市场模组，或从左下角上传本地 .zip 压缩包
          </span>
        </div>
      </div>
    </template>

    <template #footer-left>
      <button
        type="button"
        class="rp-footer-action"
        title="上传本地模组压缩包 (.zip)"
        :disabled="pickingLocal"
        @click="handlePickLocalZip"
      >
        <FolderOpen :size="13" />
        <span>{{ pickingLocal ? '正在选择…' : '上传本地 .zip' }}</span>
      </button>
    </template>

    <template v-if="activeTab === 'market'" #footer-hint>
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

.mod-row {
  min-height: 46px;
  padding-top: 7px;
  padding-bottom: 7px;
}

.mod-col-ver {
  min-width: 52px;
}

.mod-inspector-selected {
  align-items: center;
}

.mod-lock-checkbox {
  font-size: 11.5px;
}
</style>
