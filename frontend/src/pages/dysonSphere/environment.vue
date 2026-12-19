<script setup lang="ts">
import {AlertCircle, Archive, ChevronRight, FolderOpen, Layers, ListChecks, Package, RefreshCw, Search, Store} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {computed, onActivated, onBeforeUnmount, onDeactivated, onMounted, ref, watch} from 'vue'
import {useRouter} from 'vue-router'
import {consumeBlueprintLibraryRequest} from '../services/dysonSphere/blueprint-navigation'
import {contract, environment, type r2modman} from '../../../wailsjs/go/models'
import {subscribeWailsFileDrop} from '../../services/wails-file-drop'
import SpherePreviewPanel from '../../components/dysonSphere/blueprint/sphere-preview-panel.vue'
import OrbitalLoader from '../../components/common/orbital-loader.vue'
import BlueprintIconGroup from '../../components/dysonSphere/environment/blueprint-icon-group.vue'
import ResourceCard from '../../components/dysonSphere/environment/resource-card.vue'
import MarketResourceCard from '../../components/dysonSphere/environment/market-resource-card.vue'
import R2ModmanPanel from '../../components/dysonSphere/environment/r2modman-panel.vue'
import SelectionBar from '../../components/dysonSphere/environment/selection-bar.vue'
import PageTransition from '../../components/layout/page-transition.vue'
import type {ResourceCardTone} from '../../types/environment'
import {useEnvironmentContextMenu} from '../../composables/dysonSphere/useEnvironmentContextMenu'
import {useEnvironmentDialogs} from '../../composables/dysonSphere/useEnvironmentDialogs'
import {useEnvironmentState} from '../../composables/dysonSphere/useEnvironmentState'
import {useInstalledModState} from '../../composables/dysonSphere/useInstalledModState'
import {getBepInExStatus} from '../services/dysonSphere/game'
import {defineResilientAsyncComponent} from '../../utils/async-component'
import {formatDate, formatFileSize} from '../../utils/format'

definePage({ meta: { layout: 'main', title: '资源', keepAlive: true } })

const BlueprintReportModal = defineResilientAsyncComponent(() => import('../../components/dysonSphere/factory/blueprint-report-modal.vue'))
const blueprintReportMounted = ref(false)

const router = useRouter()
const message = useMessage()
const env = useEnvironmentState()
const installed = useInstalledModState(async () => { await Promise.all([env.loadMods(), env.loadOverview()]) })
const dialogs = useEnvironmentDialogs()
// =============== 外部 Profile 托管入口 ===============
// 说明：Profile 面板读取盒子持久快照，显式同步才扫描 R2；工具栏直接下拉切换，摘要单列 R2 数量。
const r2Panel = ref<{refresh: () => Promise<void>, syncProfiles: () => Promise<void>, selectProfile: (path: string) => Promise<void>, selectDirectory: () => Promise<void>} | null>(null)
const r2Busy = ref(false)
const r2Profiles = ref<r2modman.Profile[]>([])
const r2ProfilePath = ref('')
// 说明：未发现 Profile 且没有持久快照时不渲染 R2 控件；面板仍负责静默加载和显式同步发现。
const hasR2Profiles = computed(() => r2Profiles.value.length > 0 || Boolean(r2ProfilePath.value))
const r2Summary = ref({total: 0, enabled: 0, disabled: 0})
const r2ProfileOptions = computed(() => [
  ...r2Profiles.value.map((profile) => ({label: profile.name, value: profile.path})),
  {label: '手动定位 Profile 目录…', value: '__manual_profile__'},
])
// 说明：下拉选择直接切换持久快照，手动定位仅弹系统目录选择器。
const selectR2Profile = async (path: string): Promise<void> => {
  if (path === '__manual_profile__') await r2Panel.value?.selectDirectory()
  else await r2Panel.value?.selectProfile(path)
}
const openModSync = async (): Promise<void> => { await syncLocalMods() }

const {
  activeTab,
  overview,
  mods,
  selectedModDetail,
  selectedBlueprintDetail,
  loadingBlueprintItem,
  blueprintPage,
  saves,
  modSearch,
  blueprintSearch,
  saveSearch,
  currentBlueprintParentId,
  isLoadingMods,
  isLoadingModDetail,
  isLoadingBlueprintDetail,
  isLoadingBlueprints,
  isLoadingSaves,
  isRunningInitialSync,
  isRefreshingManagedState,
  operatingEnvResourceIds,
  isBatchDeleting,
  enabledModCount,
  disabledModCount,
  enabledBlueprintCount,
} = env
const {installedPackages, isLoadingInstalledPackages, uninstallingPackageKeys, selectedInstalledPackage} = installed
const {packageUpdates, updateTasks, isCheckingUpdates, hasActiveOperation} = installed
const {textDialog, confirmDialog, quickImportDialog} = dialogs

// =============== 标签与摘要 ===============
// 说明：顶部三标签与右侧摘要；模组摘要把市场安装的包计入启用与总计，和游戏内实际生效的模组一致。
const tabs = [
  {id: 'mods', label: '模组', icon: Package},
  {id: 'blueprints', label: '蓝图', icon: Layers},
  {id: 'saves', label: '存档', icon: Archive},
] as const

const blueprintItems = computed(() => blueprintPage.value?.items ?? [])
const blueprintFolders = computed(() => blueprintItems.value.filter((item) => item.type === 'folder'))
const blueprintFiles = computed(() => blueprintItems.value.filter((item) => item.type === 'blueprint'))

const filteredInstalledPackages = computed(() => {
  const keyword = modSearch.value.trim().toLowerCase()
  if (!keyword) {
    return installedPackages.value
  }
  return installedPackages.value.filter((pack) => (
    [pack.displayName, pack.name, pack.namespace, pack.author].some((field) => (field || '').toLowerCase().includes(keyword))
  ))
})
const hasThunderstorePackages = computed(() => installedPackages.value.some((pack) => pack.source === 'thunderstore'))

const activeTabSummary = computed(() => {
  if (activeTab.value === 'mods') {
    const enabled = enabledModCount.value + installedPackages.value.length
    const total = mods.value.length + installedPackages.value.length
    return `${enabled} 启用 · ${disabledModCount.value} 禁用 · ${total} 本机${r2Summary.value.total ? ` · R2 ${r2Summary.value.enabled}/${r2Summary.value.total} 启用` : ''}`
  }
  if (activeTab.value === 'blueprints') {
    const totalFolders = blueprintPage.value?.totalFolders ?? 0
    const totalBlueprints = blueprintPage.value?.totalBlueprints ?? 0
    const enabled = enabledBlueprintCount.value
    return `${enabled} 启用 · ${totalBlueprints - enabled} 未启用 · ${totalBlueprints} 蓝图 · ${totalFolders} 文件夹`
  }
  return `${saves.value.length} 个存档`
})

// =============== 前置条件提示 ===============
// 说明：资源库模组启用会写入游戏 BepInEx/plugins，游戏目录或 BepInEx 缺失时在模组标签顶部提示。
// 边界：只提示不拦截浏览；后端启用接口仍会独立校验目录。
const isBepInExReady = ref(true)
const hasGameDirectory = computed(() => Boolean(overview.value?.modRoot.path))
const modNotice = computed(() => {
  if (!overview.value) {
    return ''
  }
  if (!hasGameDirectory.value) {
    return '未配置有效的游戏目录，资源库模组暂时无法启用。'
  }
  if (!isBepInExReady.value) {
    return '未检测到 BepInEx，启用的模组不会被游戏加载。'
  }
  return ''
})

const refreshBepInExReady = async (): Promise<void> => {
  if (!hasGameDirectory.value) {
    isBepInExReady.value = false
    return
  }
  try {
    isBepInExReady.value = (await getBepInExStatus()).installed
  } catch {
    isBepInExReady.value = false
  }
}

// =============== 卡片状态 ===============
// 说明：把后端状态映射为卡片色调和状态文案。
const stateLabels: Record<string, string> = {
  enabled: '已启用',
  disabled: '已禁用',
  conflict: '冲突',
  missing: '不可用',
}
const stateLabel = (state: string): string => stateLabels[state] || '未启用'

const stateTone = (state: string): ResourceCardTone => {
  if (state === 'enabled' || state === 'disabled' || state === 'missing' || state === 'conflict') {
    return state
  }
  return 'default'
}

const isOperating = (resourceId: string): boolean => operatingEnvResourceIds.value.includes(resourceId)
const canToggleMod = (mod: environment.EnvironmentModItem): boolean => mod.supported && !mod.installerManaged && !isOperating(mod.id)
const modTone = (mod: environment.EnvironmentModItem): ResourceCardTone => {
  if (!mod.supported) {
    return 'unsupported'
  }
  return mod.installerManaged ? 'market' : stateTone(mod.state)
}
const modStatus = (mod: environment.EnvironmentModItem): string => {
  if (!mod.supported) {
    return '不支持'
  }
  return mod.installerManaged ? '市场管理' : stateLabel(mod.state)
}

const packTitle = (pack: contract.InstalledPackageSummary): string => pack.displayName || pack.name || pack.packageKey

// =============== 市场更新冲突恢复入口 ===============
// 说明：当某个市场模组更新停留在冲突态且用户选择暂不处理时，在分区顶部与详情底部保留直接处理或放弃入口，避免全局操作长期锁定。
const conflictedUpdateTask = computed(() => (
  Object.values(updateTasks).find((task) => Boolean(task.conflict)) ?? null
))
const conflictedUpdateTitle = computed(() => {
  const task = conflictedUpdateTask.value
  if (!task) return ''
  const pack = installedPackages.value.find((item) => item.packageKey === task.packageKey)
  return pack ? packTitle(pack) : task.packageKey
})
const selectedPackageUpdateTask = computed(() => (
  selectedInstalledPackage.value ? updateTasks[selectedInstalledPackage.value.packageKey] ?? null : null
))

// =============== 多选与批量删除 ===============
// 说明：支持工具栏按钮、右键菜单及 Ctrl/Cmd+点击 进入多选，Shift+点击 连续框选；仅作用于当前可见列表。
// 边界：切换标签、切换蓝图目录或页面失活时自动退出多选；批量删除前统一经过二次确认弹窗。
const isSelectionMode = ref(false)
const selectedIds = ref<Set<string>>(new Set())
const lastSelectedId = ref('')

const selectableIdsForTab = (tab: 'mods' | 'blueprints' | 'saves'): string[] => {
  if (tab === 'mods') {
    return mods.value.map((item) => item.id)
  }
  if (tab === 'blueprints') {
    return [
      ...blueprintFolders.value.map((item) => item.id),
      ...blueprintFiles.value.map((item) => item.id),
    ]
  }
  return saves.value.map((item) => item.id)
}

const activeSelectableIds = computed(() => selectableIdsForTab(activeTab.value))
const selectedCount = computed(() => selectedIds.value.size)
const isCardSelected = (id: string): boolean => isSelectionMode.value && selectedIds.value.has(id)

const resetSelectionState = (): void => {
  isSelectionMode.value = false
  selectedIds.value = new Set()
  lastSelectedId.value = ''
}

const enterSelectionMode = (initialId?: string): void => {
  if (isBatchDeleting.value) {
    return
  }
  if (!initialId && activeSelectableIds.value.length === 0) {
    return
  }
  isSelectionMode.value = true
  if (initialId) {
    const next = new Set(selectedIds.value)
    next.add(initialId)
    selectedIds.value = next
    lastSelectedId.value = initialId
  }
}

const exitSelectionMode = (): void => {
  if (isBatchDeleting.value) {
    return
  }
  resetSelectionState()
}

const toggleSelectionMode = (): void => {
  if (isSelectionMode.value) {
    exitSelectionMode()
  } else {
    enterSelectionMode()
  }
}

const toggleSelectItem = (id: string, event?: MouseEvent): void => {
  if (isBatchDeleting.value) {
    return
  }
  const ordered = activeSelectableIds.value
  const next = new Set(selectedIds.value)
  if (event?.shiftKey && lastSelectedId.value) {
    const anchorIdx = ordered.indexOf(lastSelectedId.value)
    const targetIdx = ordered.indexOf(id)
    if (anchorIdx >= 0 && targetIdx >= 0) {
      const [start, end] = anchorIdx <= targetIdx ? [anchorIdx, targetIdx] : [targetIdx, anchorIdx]
      for (let idx = start; idx <= end; idx++) {
        next.add(ordered[idx])
      }
      selectedIds.value = next
      lastSelectedId.value = id
      return
    }
  }
  if (next.has(id)) {
    next.delete(id)
  } else {
    next.add(id)
  }
  selectedIds.value = next
  lastSelectedId.value = id
}

const toggleSelectAll = (checked: boolean): void => {
  if (isBatchDeleting.value) {
    return
  }
  selectedIds.value = checked ? new Set(activeSelectableIds.value) : new Set()
}

const invertSelection = (): void => {
  if (isBatchDeleting.value) {
    return
  }
  const current = selectedIds.value
  selectedIds.value = new Set(activeSelectableIds.value.filter((id) => !current.has(id)))
}

const selectionBarHint = computed(() => {
  if (activeTab.value === 'mods') {
    const hasManaged = mods.value.some((item) => selectedIds.value.has(item.id) && item.installerManaged)
    return hasManaged
      ? '市场托管项仅删除客户端资源库副本，不影响游戏侧插件'
      : '仅作用于上方资源库模组，支持 Shift 连续选择'
  }
  if (activeTab.value === 'blueprints') {
    const folderCount = blueprintFolders.value.filter((item) => selectedIds.value.has(item.id)).length
    const fileCount = blueprintFiles.value.filter((item) => selectedIds.value.has(item.id)).length
    if (folderCount > 0) {
      return `含 ${folderCount} 个文件夹${fileCount > 0 ? `、${fileCount} 个蓝图` : ''}（文件夹内蓝图将一并删除）`
    }
    return '支持 Shift 连续选择，已启用蓝图会先安全禁用'
  }
  return '删除后将连同同名联机附加数据移入应用快照目录'
})

const confirmBatchDelete = (): void => {
  const ids = activeSelectableIds.value.filter((id) => selectedIds.value.has(id))
  if (ids.length === 0 || isBatchDeleting.value) {
    return
  }
  const tab = activeTab.value
  let title = '批量删除'
  let content = ''

  if (tab === 'mods') {
    const managedCount = mods.value.filter((item) => selectedIds.value.has(item.id) && item.installerManaged).length
    title = `删除所选 ${ids.length} 个模组`
    content = managedCount > 0
      ? `确认删除所选的 ${ids.length} 个资源库模组？已启用模组会先安全禁用；其中 ${managedCount} 个由模组市场托管的项仅删除资源库副本，不影响游戏侧文件。`
      : `确认删除所选的 ${ids.length} 个资源库模组？已启用的模组会先安全禁用。`
  } else if (tab === 'blueprints') {
    const folderCount = blueprintFolders.value.filter((item) => selectedIds.value.has(item.id)).length
    const fileCount = blueprintFiles.value.filter((item) => selectedIds.value.has(item.id)).length
    const parts = [
      ...(folderCount > 0 ? [`${folderCount} 个文件夹`] : []),
      ...(fileCount > 0 ? [`${fileCount} 个蓝图`] : []),
    ]
    title = `删除所选 ${ids.length} 项蓝图资源`
    content = folderCount > 0
      ? `确认删除所选的 ${parts.join('和')}？文件夹内的全部子目录与蓝图会一并移除，已启用蓝图会先安全禁用。`
      : `确认删除所选的 ${fileCount} 个蓝图？已启用的蓝图会先安全禁用。`
  } else {
    title = `删除所选 ${ids.length} 个存档`
    content = `确认删除所选的 ${ids.length} 个存档？存档文件及同名联机附加数据会一起移入应用快照目录。`
  }

  dialogs.openConfirmDialog({
    title,
    content,
    positiveText: `删除 (${ids.length})`,
    isDanger: true,
    submit: async () => {
      const result = tab === 'mods'
        ? await env.batchDeleteMods(ids)
        : tab === 'blueprints'
          ? await env.batchDeleteBlueprints(ids)
          : await env.batchDeleteSaves(ids)
      if (!result) {
        return
      }
      if (result.failedCount === 0) {
        resetSelectionState()
      } else {
        selectedIds.value = new Set((result.failedItems ?? []).map((failure) => failure.itemId))
      }
    },
  })
}

watch(activeSelectableIds, (ids) => {
  if (!isSelectionMode.value || selectedIds.value.size === 0) {
    return
  }
  const available = new Set(ids)
  let changed = false
  const pruned = new Set<string>()
  for (const id of selectedIds.value) {
    if (available.has(id)) {
      pruned.add(id)
    } else {
      changed = true
    }
  }
  if (changed) {
    selectedIds.value = pruned
  }
})

watch(currentBlueprintParentId, () => {
  if (isSelectionMode.value) {
    resetSelectionState()
  }
})

const contextMenu = useEnvironmentContextMenu(env, dialogs, installed, openModSync, {
  enterSelection: enterSelectionMode,
  canEnterSelection: (tab) => selectableIdsForTab(tab).length > 0,
})
const {menu: envContextMenu, options: envContextMenuOptions} = contextMenu

// =============== 卡片点击 ===============
// 说明：普通模式下资源库模组和蓝图左键切换启用、文件夹进入目录、存档重命名；多选模式下左键勾选，Ctrl/Cmd+点击快捷进入多选。
// 边界：业务错误已由组合函数提示，这里只吞掉重复的 Promise 拒绝。
const ignoreReported = (): void => undefined

const handleModClick = (mod: environment.EnvironmentModItem, event: MouseEvent): void => {
  if (isSelectionMode.value) {
    toggleSelectItem(mod.id, event)
    return
  }
  if (event.ctrlKey || event.metaKey) {
    enterSelectionMode(mod.id)
    return
  }
  if (mod.installerManaged) {
    message.info('该模组的游戏侧文件由模组市场管理，请在下方“模组市场”分区卸载。')
    return
  }
  if (!canToggleMod(mod)) {
    return
  }
  void env.toggleMod(mod).catch(ignoreReported)
}

const handleBlueprintFolderClick = (folder: environment.EnvironmentBlueprintItem, event: MouseEvent): void => {
  if (isSelectionMode.value) {
    toggleSelectItem(folder.id, event)
    return
  }
  if (event.ctrlKey || event.metaKey) {
    enterSelectionMode(folder.id)
    return
  }
  void env.enterBlueprintFolder(folder.id)
}

const handleBlueprintClick = (blueprint: environment.EnvironmentBlueprintItem, event: MouseEvent): void => {
  if (isSelectionMode.value) {
    toggleSelectItem(blueprint.id, event)
    return
  }
  if (event.ctrlKey || event.metaKey) {
    enterSelectionMode(blueprint.id)
    return
  }
  if (isOperating(blueprint.id)) {
    return
  }
  void env.toggleBlueprint(blueprint).catch(ignoreReported)
}

const handleSaveClick = (save: environment.EnvironmentSaveItem, event: MouseEvent): void => {
  if (isSelectionMode.value) {
    toggleSelectItem(save.id, event)
    return
  }
  if (event.ctrlKey || event.metaKey) {
    enterSelectionMode(save.id)
    return
  }
  if (!isOperating(save.id)) {
    contextMenu.openSaveRename(save)
  }
}

const handleContextMenuSelect = (key: string | number): void => {
  void contextMenu.handleSelect(key).catch(ignoreReported)
}

// =============== 搜索 ===============
// 说明：资源库与蓝图、存档搜索走后端过滤；市场模组按本地列表过滤。
let searchTimer: number | undefined
const scheduleSearch = (loader: () => Promise<void>): void => {
  if (searchTimer !== undefined) {
    window.clearTimeout(searchTimer)
  }
  searchTimer = window.setTimeout(() => {
    void loader()
  }, 180)
}

// =============== 工具栏同步 ===============
// 说明：模组同步纳管游戏目录并更新 R2 持久快照；蓝图纳管真实目录，存档重新扫描。
// 边界：Profile 与本机资源分别操作，不向游戏目录复制 R2 模组。
const syncKindByTab = {mods: 'mod', blueprints: 'blueprint', saves: 'save'} as const
const syncLabelByTab = {mods: '同步模组 / r2modman Profile', blueprints: '同步本机蓝图', saves: '重新扫描存档'} as const
const isSyncingModSources = ref(false)

const isSyncingActiveTab = computed(() => (
  activeTab.value === 'saves'
    ? isLoadingSaves.value
    : isRunningInitialSync.value || isRefreshingManagedState.value || (activeTab.value === 'mods' && (r2Busy.value || isSyncingModSources.value || hasActiveOperation.value))
))
const syncButtonLabel = computed(() => syncLabelByTab[activeTab.value])

const syncActiveTab = async (): Promise<void> => {
  if (isSyncingActiveTab.value) {
    return
  }
  const tab = activeTab.value
  if (tab === 'mods') {
    await openModSync()
    return
  }
  await env.syncEnvironmentResources(syncKindByTab[tab])
}

// 说明：同一同步入口并行更新本机资源与 R2 快照，不把 Profile 作为游戏目录复制目标。
const syncLocalMods = async (): Promise<void> => {
  if (isSyncingModSources.value || isRunningInitialSync.value || isRefreshingManagedState.value || r2Busy.value || hasActiveOperation.value) return
  isSyncingModSources.value = true
  try {
    await Promise.all([env.syncEnvironmentResources('mod'), r2Panel.value?.syncProfiles()])
    await installed.loadInstalledPackages(false)
    await installed.checkUpdates(true)
  } finally { isSyncingModSources.value = false }
}

watch(modSearch, () => activeTab.value === 'mods' && scheduleSearch(env.loadMods))
watch(blueprintSearch, () => activeTab.value === 'blueprints' && scheduleSearch(env.loadBlueprints))
watch(saveSearch, () => activeTab.value === 'saves' && scheduleSearch(env.loadSaves))

// =============== 模组压缩包拖入 ===============
// 说明：拖入 zip 时显示蒙版，真实路径只信任 Wails OnFileDrop 回调，并复用后端 ImportMod 规则。
// 边界：页面被 KeepAlive 缓存或不在模组标签时忽略拖入，非 zip 路径不会提交给后端。
const isPageActive = ref(false)
const isModDragActive = ref(false)
const isImportingDroppedMod = ref(false)
let modDragDepth = 0

const hasDraggedFile = (event: DragEvent): boolean => Array.from(event.dataTransfer?.types ?? []).includes('Files')

const importDroppedModPaths = async (paths: string[]): Promise<void> => {
  if (!isPageActive.value || activeTab.value !== 'mods' || isImportingDroppedMod.value) {
    return
  }
  const zipPaths = paths.filter((path) => path.toLowerCase().endsWith('.zip'))
  if (zipPaths.length === 0) {
    message.warning('只支持拖入 zip 压缩包导入模组。')
    return
  }
  isImportingDroppedMod.value = true
  try {
    await env.importMod(zipPaths)
  } catch {
    // 导入失败已由 importMod 提示
  } finally {
    isImportingDroppedMod.value = false
  }
}

const handleModDragEnter = (event: DragEvent): void => {
  if (!hasDraggedFile(event)) {
    return
  }
  event.preventDefault()
  modDragDepth += 1
  isModDragActive.value = true
}

const handleModDragOver = (event: DragEvent): void => {
  if (!hasDraggedFile(event)) {
    return
  }
  event.preventDefault()
  if (event.dataTransfer) {
    event.dataTransfer.dropEffect = 'copy'
  }
}

const handleModDragLeave = (event: DragEvent): void => {
  if (!hasDraggedFile(event)) {
    return
  }
  modDragDepth = Math.max(0, modDragDepth - 1)
  isModDragActive.value = modDragDepth > 0
}

const handleModDrop = (event: DragEvent): void => {
  event.preventDefault()
  modDragDepth = 0
  isModDragActive.value = false
}

// =============== 蓝图拖拽移动 ===============
// 说明：卡片可拖入文件夹或面包屑，页面只传递资源 ID 和目标父级 ID。
// 边界：循环移动、启用迁移和文件失败由后端校验并返回错误。
const draggedBlueprintId = ref('')
const blueprintDropTargetId = ref<string | null>(null)
const isMovingBlueprint = ref(false)

const startBlueprintDrag = (event: DragEvent, item: environment.EnvironmentBlueprintItem): void => {
  draggedBlueprintId.value = item.id
  blueprintDropTargetId.value = null
  event.dataTransfer?.setData('text/plain', item.id)
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
  }
}

const clearBlueprintDrag = (): void => {
  draggedBlueprintId.value = ''
  blueprintDropTargetId.value = null
}

const markBlueprintDropTarget = (event: DragEvent, targetParentId: string): void => {
  if (!draggedBlueprintId.value || draggedBlueprintId.value === targetParentId) {
    return
  }
  event.preventDefault()
  event.stopPropagation()
  blueprintDropTargetId.value = targetParentId
  if (event.dataTransfer) {
    event.dataTransfer.dropEffect = 'move'
  }
}

const clearBlueprintDropTarget = (event: DragEvent): void => {
  event.stopPropagation()
  blueprintDropTargetId.value = null
}

const isBlueprintDropTarget = (targetParentId: string): boolean => (
  Boolean(draggedBlueprintId.value) && blueprintDropTargetId.value === targetParentId
)

const dropBlueprint = async (event: DragEvent, targetParentId: string): Promise<void> => {
  event.preventDefault()
  event.stopPropagation()
  const itemId = draggedBlueprintId.value
  clearBlueprintDrag()
  if (!itemId || isMovingBlueprint.value || itemId === targetParentId || targetParentId === currentBlueprintParentId.value) {
    return
  }
  isMovingBlueprint.value = true
  try {
    await env.moveBlueprint(itemId, targetParentId)
  } catch {
    // 移动失败已由 moveBlueprint 提示
  } finally {
    isMovingBlueprint.value = false
  }
}

// =============== 详情弹窗 ===============
const modDetailVisible = computed({
  get: () => selectedModDetail.value !== null,
  set: (visible: boolean) => {
    if (!visible) {
      env.closeModDetail()
    }
  },
})

const packDetailVisible = computed({
  get: () => selectedInstalledPackage.value !== null,
  set: (visible: boolean) => {
    if (!visible) {
      installed.closeInstalledPackage()
    }
  },
})

const isSphereBlueprintDetail = computed(
  () => selectedBlueprintDetail.value?.kind === 'sphere'
    || (isLoadingBlueprintDetail.value && loadingBlueprintItem.value?.blueprintKind === 'sphere'),
)

const sphereBlueprintDetailVisible = computed({
  get: () => isSphereBlueprintDetail.value && (selectedBlueprintDetail.value !== null || isLoadingBlueprintDetail.value),
  set: (visible: boolean) => {
    if (!visible) {
      env.closeBlueprintDetail()
    }
  },
})

const factoryBlueprintReportVisible = computed({
  get: () => !isSphereBlueprintDetail.value && (selectedBlueprintDetail.value !== null || isLoadingBlueprintDetail.value),
  set: (visible: boolean) => {
    if (!visible) {
      env.closeBlueprintDetail()
    }
  },
})

const blueprintDetailVisible = computed(
  () => factoryBlueprintReportVisible.value || sphereBlueprintDetailVisible.value,
)

watch(factoryBlueprintReportVisible, visible => {
  if (visible) blueprintReportMounted.value = true
})

const factoryBlueprintReportCode = computed(() => {
  const detail = selectedBlueprintDetail.value
  if (!detail || detail.kind === 'sphere') return ''
  return detail.previewCode || detail.code
})

const factoryBlueprintReportTitle = computed(
  () => selectedBlueprintDetail.value?.item.name || loadingBlueprintItem.value?.name || '工厂蓝图',
)

const blueprintDetailSummary = computed(() => {
  const detail = selectedBlueprintDetail.value
  if (!detail) {
    return ''
  }
  if (detail.kind === 'sphere' && detail.sphere) {
    const layers = detail.sphere.layers ?? []
    const orbits = detail.sphere.orbits ?? []
    if (layers.length > 0) {
      const nodeCount = layers.reduce((sum, layer) => sum + (layer.nodes?.length ?? 0), 0)
      const shellCount = layers.reduce((sum, layer) => sum + (layer.shells?.length ?? 0), 0)
      const orbitSuffix = orbits.length > 0 ? ` · ${orbits.length} 轨道` : ''
      return `${detail.item.name} · 戴森球 ${layers.length} 层 · ${nodeCount} 节点 · ${shellCount} 壳面${orbitSuffix}`
    }
    return `${detail.item.name} · 戴森云 ${orbits.length} 条太阳帆轨道`
  }
  return `${detail.item.name} · ${detail.parsed.summary.buildingCount} 个建筑`
})

const uninstallSelectedPackage = (): void => {
  const pack = selectedInstalledPackage.value
  if (pack) {
    contextMenu.openMarketUninstall(pack)
  }
}

const handleSelectionKeydown = (event: KeyboardEvent): void => {
  if (!isPageActive.value || !isSelectionMode.value) {
    return
  }
  if (
    textDialog.value.visible ||
    confirmDialog.value.visible ||
    quickImportDialog.value.visible ||
    modDetailVisible.value ||
    packDetailVisible.value ||
    blueprintDetailVisible.value
  ) {
    return
  }
  const target = event.target as HTMLElement | null
  if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable)) {
    return
  }
  if (event.key === 'Escape') {
    event.preventDefault()
    exitSelectionMode()
    return
  }
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'a') {
    event.preventDefault()
    toggleSelectAll(true)
    return
  }
  if (event.key === 'Delete' && selectedCount.value > 0 && !isBatchDeleting.value) {
    event.preventDefault()
    confirmBatchDelete()
  }
}

// =============== 生命周期 ===============
// 说明：首次挂载恢复中断操作并加载模组；缓存页面重新激活时刷新概览与当前标签，
//       因为模组页安装、卸载或设置页修改游戏目录都可能改变资源状态。
const refreshCurrentView = async (): Promise<void> => {
  const modsTasks = activeTab.value === 'mods'
    ? [installed.loadInstalledPackages(), r2Panel.value?.refresh()]
    : []
  await Promise.all([env.refreshActiveTab(), ...modsTasks])
  await refreshBepInExReady()
}

const openBlueprintInGenerator = (): void => {
  const itemId = selectedBlueprintDetail.value?.item.id
  if (!itemId) return
  env.closeBlueprintDetail()
  void router.push({path: '/dysonSphere/blueprint-generator', query: {itemId}})
}
const acceptBlueprintNavigation = (): void => {
  if (consumeBlueprintLibraryRequest()) { activeTab.value = 'blueprints'; currentBlueprintParentId.value = '' }
}
let hasMounted = false
let disposeFileDrop: (() => void) | null = null
onMounted(async () => {
  acceptBlueprintNavigation()
  isPageActive.value = true
  window.addEventListener('keydown', handleSelectionKeydown)
  disposeFileDrop = subscribeWailsFileDrop((_x, _y, paths) => {
    void importDroppedModPaths(paths)
  })
  await env.recoverInterruptedOperations()
  // 进入页面后立即并发读取已安装市场模组并自动检测更新，不等待环境概览扫描完成。
  const installedReady = installed.loadInstalledPackages(activeTab.value === 'mods')
  await env.loadOverview()
  await Promise.all([env.loadMods(), installedReady])
  await refreshBepInExReady()
  if (activeTab.value === 'blueprints') await env.loadBlueprints()
  hasMounted = true
})

onActivated(() => {
  acceptBlueprintNavigation()
  isPageActive.value = true
  if (hasMounted) {
    void refreshCurrentView()
  }
})

onDeactivated(() => {
  env.closeBlueprintDetail()
  resetSelectionState()
  isPageActive.value = false
  isModDragActive.value = false
  modDragDepth = 0
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleSelectionKeydown)
  disposeFileDrop?.()
  disposeFileDrop = null
  if (searchTimer !== undefined) {
    window.clearTimeout(searchTimer)
  }
})

watch(activeTab, (tab) => {
  resetSelectionState()
  if (tab === 'mods') {
    void installed.loadInstalledPackages()
  }
})
</script>

<template>
  <!-- ~ 资源页面 -->
  <!-- * 说明：三标签管理客户端模组资源库、蓝图镜像目录和真实存档目录 -->
  <!-- * 交互：左键执行卡片主操作，右键打开统一操作菜单；模组标签支持拖入 zip 导入 -->
  <!-- * 依赖：依赖 EnvironmentManagerService 与 InstallerService 的已安装包查询 / 卸载 -->
  <!-- * 边界：市场安装的模组只读展示并提供卸载，安装与冲突处理仍在模组页完成 -->
  <section class="environment-page" aria-label="资源">
    <div class="environment-tabs" role="tablist" aria-label="资源类型">
      <button
        v-for="tab in tabs"
        :key="tab.id"
        type="button"
        role="tab"
        class="environment-tab"
        :class="{'is-active': activeTab === tab.id}"
        :aria-selected="activeTab === tab.id"
        @click="activeTab = tab.id"
      >
        <component :is="tab.icon" :size="15" :stroke-width="1.8" />
        <span>{{ tab.label }}</span>
      </button>
      <span class="environment-summary">{{ activeTabSummary }}</span>
    </div>

    <!-- ~ 资源视图过渡 -->
    <!-- * 说明：三个资源视图依次退场与入场，标签栏始终可操作。 -->
    <PageTransition>
      <!-- ~ 模组标签 -->
      <!-- * 说明：上方为客户端资源库模组，下方为模组市场安装的包 -->
      <!-- * 交互：资源库卡片左键启用/禁用；市场卡片左键查看详情；空白处右键导入或同步 -->
      <!-- * 依赖：依赖 ListMods 的 installerManaged 标记识别与市场重名的目录 -->
      <!-- * 边界：市场管理的目录不允许在资源库启用/禁用，避免两套记录争夺同一批文件 -->
      <section v-if="activeTab === 'mods'" key="mods" class="environment-panel">
        <div class="environment-toolbar">
          <n-input
            v-model:value="modSearch"
            class="environment-search"
            size="small"
            clearable
            placeholder="搜索模组"
            :input-props="{spellcheck: false, autocomplete: 'off', 'aria-label': '搜索模组'}"
          >
            <template #prefix>
              <Search :size="14" :stroke-width="1.8" />
            </template>
          </n-input>

          <div class="environment-toolbar-actions">
            <n-select
              v-if="hasR2Profiles"
              size="small"
              class="w-48 max-w-full"
              :value="r2ProfilePath || null"
              :options="r2ProfileOptions"
              :disabled="isSyncingActiveTab"
              placeholder="选择 Profile"
              aria-label="切换 r2modman Profile"
              @update:value="selectR2Profile"
            />
            <button
              type="button"
              class="environment-toolbar-button"
              :class="{'is-active': isSelectionMode}"
              :disabled="isBatchDeleting || (!isSelectionMode && activeSelectableIds.length === 0)"
              :title="isSelectionMode ? '退出多选' : '批量多选'"
              :aria-label="isSelectionMode ? '退出多选' : '批量多选'"
              :aria-pressed="isSelectionMode"
              @click="toggleSelectionMode"
            >
              <ListChecks :size="15" :stroke-width="1.8" />
            </button>
            <button
              type="button"
              class="environment-sync-button"
              :disabled="isSyncingActiveTab"
              :title="syncButtonLabel"
              :aria-label="syncButtonLabel"
              :aria-busy="isSyncingActiveTab"
              @click="syncActiveTab"
            >
              <RefreshCw :size="15" :stroke-width="1.8" :class="{'is-spinning': isSyncingActiveTab}" />
            </button>
          </div>
        </div>

        <SelectionBar
          v-if="isSelectionMode"
          :selected-count="selectedCount"
          :total-count="activeSelectableIds.length"
          :hint="selectionBarHint"
          :deleting="isBatchDeleting"
          @toggle-all="toggleSelectAll"
          @invert="invertSelection"
          @exit="exitSelectionMode"
          @delete="confirmBatchDelete"
        />

        <div
          class="environment-scroll is-drop-zone"
          @dragenter="handleModDragEnter"
          @dragover="handleModDragOver"
          @dragleave="handleModDragLeave"
          @drop="handleModDrop"
          @contextmenu="contextMenu.open($event, {kind: 'mod-space'})"
        >
          <div v-if="isModDragActive" class="environment-drop-mask" aria-hidden="true">
            <Package :size="32" :stroke-width="1.7" />
            <strong>导入模组</strong>
            <span>松开后解析 zip 压缩包</span>
          </div>

          <div v-if="modNotice" class="environment-notice" role="status">
            <AlertCircle :size="15" :stroke-width="1.8" />
            <span>{{ modNotice }}</span>
            <n-button size="tiny" secondary @click="router.push('/dysonSphere/settings')">前往游戏设置</n-button>
          </div>

          <h2 class="environment-section-title">
            <span>资源库</span>
            <em>{{ mods.length }}</em>
          </h2>
          <div v-if="!isLoadingMods && mods.length === 0" class="environment-empty">
            <Package :size="26" :stroke-width="1.7" />
            <p v-if="modSearch.trim()">没有匹配的资源库模组。</p>
            <p v-else>
              资源库里还没有模组，可以拖入 zip 导入，或点击
              <button type="button" :disabled="isSyncingActiveTab" @click="openModSync">一键同步</button>
              纳管游戏目录或直接管理 r2modman Profile。
            </p>
          </div>
          <div v-else class="environment-grid">
            <ResourceCard
              v-for="mod in mods"
              :key="mod.id"
              :name="mod.name"
              :meta="mod.version || '未知版本'"
              :status="modStatus(mod)"
              :tone="modTone(mod)"
              :operating="isOperating(mod.id)"
              :selectable="isSelectionMode"
              :selected="isCardSelected(mod.id)"
              :title="mod.warning || mod.description || mod.name"
              :aria-disabled="isSelectionMode ? isOperating(mod.id) : !canToggleMod(mod)"
              @click="handleModClick(mod, $event)"
              @contextmenu="contextMenu.open($event, {kind: 'mod', mod})"
            >
              <Package :size="24" :stroke-width="1.7" />
            </ResourceCard>
          </div>

          <h2 class="environment-section-title">
            <span>模组市场</span>
            <em>{{ installedPackages.length }}</em>
            <span class="ml-auto flex items-center gap-3">
              <n-button
                v-if="hasThunderstorePackages"
                text size="tiny" :loading="isCheckingUpdates" :disabled="hasActiveOperation"
                title="检查已安装模组的可用更新" @click="installed.checkUpdates(true, true)"
              >
                <template #icon><RefreshCw :size="12" :stroke-width="1.8" /></template>
                {{ isCheckingUpdates ? '检查中…' : '检查更新' }}
              </n-button>
              <button type="button" class="environment-section-link" @click="router.push('/dysonSphere/mod')">浏览市场</button>
            </span>
          </h2>
          <!-- ~ 市场更新冲突提示条 -->
          <!-- * 说明：展示当前阻塞其它模组操作的冲突更新，并提供直接处理冲突或放弃更新入口 -->
          <!-- * 交互：点击处理冲突弹出决策窗口；点击放弃更新终止冲突并恢复其它模组操作 -->
          <!-- * 依赖：依赖 conflictedUpdateTask、installed.repairPackageUpdate 与 installed.abandonPackageUpdate -->
          <!-- * 边界：无冲突任务时不渲染；请求提交期间禁用按钮防重复提交 -->
          <div v-if="conflictedUpdateTask" class="environment-notice" role="status">
            <AlertCircle :size="15" :stroke-width="1.8" />
            <span>模组「{{ conflictedUpdateTitle }}」更新遇到文件冲突，处理或放弃后可继续其它模组操作。</span>
            <n-button
              size="tiny"
              type="primary"
              secondary
              :disabled="conflictedUpdateTask.requesting"
              @click="installed.repairPackageUpdate(conflictedUpdateTask.packageKey)"
            >
              处理冲突
            </n-button>
            <n-button
              size="tiny"
              type="error"
              secondary
              :loading="conflictedUpdateTask.requesting"
              @click="installed.abandonPackageUpdate(conflictedUpdateTask.packageKey)"
            >
              放弃更新
            </n-button>
          </div>
          <div v-if="!isLoadingInstalledPackages && filteredInstalledPackages.length === 0" class="environment-empty is-compact">
            <Store :size="22" :stroke-width="1.7" />
            <p>{{ modSearch.trim() ? '没有匹配的市场模组。' : '还没有从模组市场安装的模组。' }}</p>
          </div>
          <div v-else class="environment-grid">
            <!-- * 说明：升级徽标使用旧包到新版的检查结果，进度沿用安装器真实 targetKey 映射 -->
            <MarketResourceCard
              v-for="pack in filteredInstalledPackages"
              :key="pack.packageKey"
              :package-key="pack.packageKey"
              :title="packTitle(pack)"
              :version="pack.version || '未知版本'"
              :description="pack.description || ''"
              :update-version="packageUpdates[pack.packageKey]?.latestVersion || ''"
              :update-disabled="hasActiveOperation"
              :updating="Boolean(updateTasks[pack.packageKey]?.running || updateTasks[pack.packageKey]?.requesting)"
              :cancelling="Boolean(updateTasks[pack.packageKey]?.cancelRequested)"
              :uninstalling="uninstallingPackageKeys[pack.packageKey] || false"
              :progress="updateTasks[pack.packageKey]?.percent || 0"
              :progress-status="updateTasks[pack.packageKey]?.status || ''"
              :download-speed="updateTasks[pack.packageKey]?.downloadSpeed || ''"
              :failure-message="updateTasks[pack.packageKey]?.failureMessage || ''"
              :conflicted="Boolean(updateTasks[pack.packageKey]?.conflict)"
              @open="installed.openInstalledPackage"
              @update="installed.updateInstalledPackage"
              @cancel="installed.cancelPackageUpdate"
              @repair="installed.repairPackageUpdate"
              @contextmenu="contextMenu.open($event, {kind: 'market', pack})"
            />
          </div>

          <!-- ~ r2modman Profile -->
          <!-- * 说明：在模组市场下方展示盒子持久保存的所选 Profile；交互：卡片启停、详情与移除 -->
          <!-- * 依赖：R2ModmanService 持久快照；边界：普通页面进入不扫描 R2 目录 -->
          <R2ModmanPanel
            ref="r2Panel"
            :query="modSearch"
            @summary="r2Summary = $event"
            @busy="r2Busy = $event"
            @profiles="r2Profiles = $event"
            @profile-path="r2ProfilePath = $event"
          />
        </div>
      </section>

      <!-- ~ 蓝图标签 -->
      <!-- * 说明：展示客户端蓝图镜像目录树，文件夹优先，蓝图文件随后 -->
      <!-- * 交互：面包屑进入/返回目录、拖拽移动、左键启用禁用、右键操作菜单 -->
      <!-- * 依赖：依赖 ListBlueprints 与当前 parentId -->
      <!-- * 边界：移动冲突、复制失败或删除失败由后端阻止 -->
      <section v-else-if="activeTab === 'blueprints'" key="blueprints" class="environment-panel">
        <div class="environment-toolbar">
          <n-input
            v-model:value="blueprintSearch"
            class="environment-search"
            size="small"
            clearable
            placeholder="搜索蓝图"
            :input-props="{spellcheck: false, autocomplete: 'off', 'aria-label': '搜索蓝图'}"
          >
            <template #prefix>
              <Search :size="14" :stroke-width="1.8" />
            </template>
          </n-input>

          <!-- * 说明：蓝图路径放在同步按钮左侧，二者共同靠右对齐；路径过长时从左侧截断 -->
          <div class="environment-toolbar-actions">
            <nav class="environment-breadcrumb" aria-label="蓝图目录">
              <button
                type="button"
                :class="{'is-drop-target': isBlueprintDropTarget('')}"
                @dragover="markBlueprintDropTarget($event, '')"
                @dragleave="clearBlueprintDropTarget"
                @drop="dropBlueprint($event, '')"
                @click="env.backToBlueprintRoot()"
              >
                蓝图根目录
              </button>
              <template v-for="crumb in blueprintPage?.breadcrumbs || []" :key="crumb.id">
                <ChevronRight :size="13" :stroke-width="1.8" />
                <button
                  type="button"
                  :class="{'is-drop-target': isBlueprintDropTarget(crumb.id)}"
                  @dragover="markBlueprintDropTarget($event, crumb.id)"
                  @dragleave="clearBlueprintDropTarget"
                  @drop="dropBlueprint($event, crumb.id)"
                  @click="env.enterBlueprintFolder(crumb.id)"
                >
                  {{ crumb.name }}
                </button>
              </template>
            </nav>

            <span class="environment-toolbar-divider" aria-hidden="true"></span>
            <button
              type="button"
              class="environment-toolbar-button"
              :class="{'is-active': isSelectionMode}"
              :disabled="isBatchDeleting || (!isSelectionMode && activeSelectableIds.length === 0)"
              :title="isSelectionMode ? '退出多选' : '批量多选'"
              :aria-label="isSelectionMode ? '退出多选' : '批量多选'"
              :aria-pressed="isSelectionMode"
              @click="toggleSelectionMode"
            >
              <ListChecks :size="15" :stroke-width="1.8" />
            </button>
            <button
              type="button"
              class="environment-sync-button"
              :disabled="isSyncingActiveTab"
              :title="syncButtonLabel"
              :aria-label="syncButtonLabel"
              :aria-busy="isSyncingActiveTab"
              @click="syncActiveTab"
            >
              <RefreshCw :size="15" :stroke-width="1.8" :class="{'is-spinning': isSyncingActiveTab}" />
            </button>
          </div>
        </div>

        <SelectionBar
          v-if="isSelectionMode"
          :selected-count="selectedCount"
          :total-count="activeSelectableIds.length"
          :hint="selectionBarHint"
          :deleting="isBatchDeleting"
          @toggle-all="toggleSelectAll"
          @invert="invertSelection"
          @exit="exitSelectionMode"
          @delete="confirmBatchDelete"
        />

        <div class="environment-scroll" @contextmenu="contextMenu.open($event, {kind: 'blueprint-space'})">
          <div v-if="!isLoadingBlueprints && blueprintItems.length === 0" class="environment-empty">
            <Layers :size="26" :stroke-width="1.7" />
            <p v-if="blueprintSearch.trim()">没有匹配的蓝图。</p>
            <p v-else>
              这个文件夹是空的，点击
              <button type="button" :disabled="isRunningInitialSync" @click="env.runInitialSync('blueprint')">一键同步</button>
              纳管本机蓝图，或右键导入。
            </p>
          </div>
          <div v-else class="environment-grid">
            <ResourceCard
              v-for="folder in blueprintFolders"
              :key="folder.id"
              :name="folder.name"
              :meta="`${folder.childCount} 个项目`"
              tone="folder"
              :operating="isOperating(folder.id)"
              :selectable="isSelectionMode"
              :selected="isCardSelected(folder.id)"
              :class="{'is-dragging': draggedBlueprintId === folder.id, 'is-drop-target': isBlueprintDropTarget(folder.id)}"
              :draggable="!isSelectionMode"
              @dragstart="startBlueprintDrag($event, folder)"
              @dragend="clearBlueprintDrag"
              @dragover="markBlueprintDropTarget($event, folder.id)"
              @dragleave="clearBlueprintDropTarget"
              @drop="dropBlueprint($event, folder.id)"
              @click="handleBlueprintFolderClick(folder, $event)"
              @contextmenu="contextMenu.open($event, {kind: 'blueprint-folder', blueprint: folder})"
            >
              <FolderOpen :size="24" :stroke-width="1.7" />
            </ResourceCard>
            <ResourceCard
              v-for="blueprint in blueprintFiles"
              :key="blueprint.id"
              :name="blueprint.name"
              :meta="formatFileSize(blueprint.sizeBytes)"
              :status="stateLabel(blueprint.state)"
              :tone="stateTone(blueprint.state)"
              :operating="isOperating(blueprint.id)"
              :selectable="isSelectionMode"
              :selected="isCardSelected(blueprint.id)"
              :class="{'is-dragging': draggedBlueprintId === blueprint.id}"
              :aria-disabled="isOperating(blueprint.id)"
              :draggable="!isSelectionMode"
              @dragstart="startBlueprintDrag($event, blueprint)"
              @dragend="clearBlueprintDrag"
              @click="handleBlueprintClick(blueprint, $event)"
              @contextmenu="contextMenu.open($event, {kind: 'blueprint-file', blueprint})"
            >
              <BlueprintIconGroup
                :icons="blueprint.icons"
                :layout="blueprint.iconLayout"
                :blueprint-kind="blueprint.blueprintKind"
              />
            </ResourceCard>
          </div>
        </div>
      </section>

      <!-- ~ 存档标签 -->
      <!-- * 说明：直接展示真实存档目录扫描结果，按修改时间倒序 -->
      <!-- * 交互：左键重命名，右键导入、导出、删除 -->
      <!-- * 依赖：依赖 ListSaves 与存档目录解析结果 -->
      <!-- * 边界：存档不进入客户端资源库，页面以真实目录当前状态为准 -->
      <section v-else key="saves" class="environment-panel">
        <div class="environment-toolbar">
          <n-input
            v-model:value="saveSearch"
            class="environment-search"
            size="small"
            clearable
            placeholder="搜索存档"
            :input-props="{spellcheck: false, autocomplete: 'off', 'aria-label': '搜索存档'}"
          >
            <template #prefix>
              <Search :size="14" :stroke-width="1.8" />
            </template>
          </n-input>

          <div class="environment-toolbar-actions">
            <button
              type="button"
              class="environment-toolbar-button"
              :class="{'is-active': isSelectionMode}"
              :disabled="isBatchDeleting || (!isSelectionMode && activeSelectableIds.length === 0)"
              :title="isSelectionMode ? '退出多选' : '批量多选'"
              :aria-label="isSelectionMode ? '退出多选' : '批量多选'"
              :aria-pressed="isSelectionMode"
              @click="toggleSelectionMode"
            >
              <ListChecks :size="15" :stroke-width="1.8" />
            </button>
            <button
              type="button"
              class="environment-sync-button"
              :disabled="isSyncingActiveTab"
              :title="syncButtonLabel"
              :aria-label="syncButtonLabel"
              :aria-busy="isSyncingActiveTab"
              @click="syncActiveTab"
            >
              <RefreshCw :size="15" :stroke-width="1.8" :class="{'is-spinning': isSyncingActiveTab}" />
            </button>
          </div>
        </div>

        <SelectionBar
          v-if="isSelectionMode"
          :selected-count="selectedCount"
          :total-count="activeSelectableIds.length"
          :hint="selectionBarHint"
          :deleting="isBatchDeleting"
          @toggle-all="toggleSelectAll"
          @invert="invertSelection"
          @exit="exitSelectionMode"
          @delete="confirmBatchDelete"
        />

        <div class="environment-scroll" @contextmenu="contextMenu.open($event, {kind: 'save-space'})">
          <div v-if="!isLoadingSaves && saves.length === 0" class="environment-empty">
            <Archive :size="26" :stroke-width="1.7" />
            <p v-if="saveSearch.trim()">没有匹配的存档。</p>
            <p v-else-if="overview && !overview.saveRoot.exists">
              {{ overview.saveRoot.message || '未发现存档目录' }}，可以
              <button type="button" @click="env.selectAndSetEnvironmentRootDirectory('save')">手动选择存档目录</button>。
            </p>
            <p v-else>没有找到存档文件。</p>
          </div>
          <div v-else class="environment-grid">
            <ResourceCard
              v-for="save in saves"
              :key="save.id"
              :name="save.name"
              :meta="formatFileSize(save.sizeBytes)"
              :status="formatDate(save.lastModifiedAt)"
              tone="save"
              :operating="isOperating(save.id)"
              :selectable="isSelectionMode"
              :selected="isCardSelected(save.id)"
              :title="save.fileName"
              :aria-disabled="isOperating(save.id)"
              @click="handleSaveClick(save, $event)"
              @contextmenu="contextMenu.open($event, {kind: 'save', save})"
            >
              <Archive :size="24" :stroke-width="1.7" />
            </ResourceCard>
          </div>
        </div>
      </section>
    </PageTransition>

    <!-- ~ 右键菜单 -->
    <n-dropdown
      trigger="manual"
      placement="bottom-start"
      :show="envContextMenu.visible"
      :x="envContextMenu.x"
      :y="envContextMenu.y"
      :options="envContextMenuOptions"
      @clickoutside="contextMenu.close"
      @select="handleContextMenuSelect"
    />

    <!-- ~ 单字段输入弹窗 -->
    <!-- * 说明：复用蓝图新建文件夹、重命名和存档重命名 -->
    <!-- * 边界：非法字符与同名冲突由服务层校验 -->
    <n-modal
      v-model:show="textDialog.visible"
      preset="dialog"
      :title="textDialog.title"
      :positive-text="textDialog.positiveText"
      negative-text="取消"
      :positive-button-props="{type: 'primary', loading: textDialog.isSubmitting, disabled: textDialog.isSubmitting}"
      :negative-button-props="{disabled: textDialog.isSubmitting}"
      :mask-closable="!textDialog.isSubmitting"
      @positive-click="dialogs.submitTextDialog"
    >
      <label class="environment-field">
        <span>{{ textDialog.label }}</span>
        <n-input
          v-model:value="textDialog.value"
          :placeholder="textDialog.placeholder"
          clearable
          @keyup.enter="dialogs.submitTextDialog"
        />
      </label>
    </n-modal>

    <!-- ~ 蓝图快速导入弹窗 -->
    <n-modal
      v-model:show="quickImportDialog.visible"
      preset="dialog"
      title="快速导入"
      positive-text="导入"
      negative-text="取消"
      :positive-button-props="{type: 'primary', loading: quickImportDialog.isSubmitting, disabled: quickImportDialog.isSubmitting}"
      :negative-button-props="{disabled: quickImportDialog.isSubmitting}"
      :mask-closable="!quickImportDialog.isSubmitting"
      @positive-click="dialogs.submitQuickImportDialog"
    >
      <div class="environment-field-group">
        <label class="environment-field">
          <span>蓝图名称</span>
          <n-input v-model:value="quickImportDialog.name" placeholder="输入蓝图名称" clearable />
        </label>
        <label class="environment-field">
          <span>蓝图编码</span>
          <n-input
            v-model:value="quickImportDialog.code"
            class="type-mono"
            type="textarea"
            placeholder="粘贴蓝图编码"
            :autosize="{minRows: 5, maxRows: 9}"
          />
        </label>
      </div>
    </n-modal>

    <!-- ~ 确认弹窗 -->
    <!-- * 说明：删除、卸载、冲突修复等高风险动作统一二次确认 -->
    <n-modal
      v-model:show="confirmDialog.visible"
      preset="dialog"
      :title="confirmDialog.title"
      :positive-text="confirmDialog.positiveText"
      negative-text="取消"
      :positive-button-props="{
        type: confirmDialog.isDanger ? 'error' : 'primary',
        loading: confirmDialog.isSubmitting,
        disabled: confirmDialog.isSubmitting,
      }"
      :negative-button-props="{disabled: confirmDialog.isSubmitting}"
      :mask-closable="!confirmDialog.isSubmitting"
      @positive-click="dialogs.submitConfirmDialog"
    >
      <p class="environment-confirm-text">{{ confirmDialog.content }}</p>
    </n-modal>

    <!-- ~ 资源库模组详情 -->
    <!-- * 说明：展示资源库 manifest 解析信息、依赖和原始 JSON -->
    <n-modal v-model:show="modDetailVisible" preset="card" title="模组详情" class="environment-detail-modal">
      <n-spin :show="isLoadingModDetail" :size="38" :rotate="false">
        <template #icon><OrbitalLoader size="md" /></template>
        <div v-if="selectedModDetail" class="environment-detail">
          <dl class="environment-detail-grid">
            <dt>名称</dt>
            <dd>{{ selectedModDetail.name }}</dd>
            <dt>版本</dt>
            <dd class="type-mono">{{ selectedModDetail.version || '未知版本' }}</dd>
            <dt>作者</dt>
            <dd>{{ selectedModDetail.author || '未知作者' }}</dd>
            <dt>官网</dt>
            <dd class="type-mono">{{ selectedModDetail.websiteUrl || '未提供' }}</dd>
            <dt>路径</dt>
            <dd class="type-mono">{{ selectedModDetail.libraryPath || '未记录' }}</dd>
            <dt>说明</dt>
            <dd>{{ selectedModDetail.warning || selectedModDetail.description || '暂无说明' }}</dd>
          </dl>
          <div class="environment-detail-section">
            <span>依赖</span>
            <div v-if="selectedModDetail.dependencies.length > 0" class="environment-chip-list">
              <span v-for="dependency in selectedModDetail.dependencies" :key="`${dependency.name}-${dependency.version}`">
                {{ dependency.name }}<em v-if="dependency.version"> · {{ dependency.version }}</em>
              </span>
            </div>
            <p v-else>未声明依赖</p>
          </div>
          <div class="environment-detail-section">
            <span>原始 Manifest</span>
            <n-code class="environment-code type-mono" :code="selectedModDetail.rawManifest || '{}'" language="json" />
          </div>
        </div>
      </n-spin>
    </n-modal>

    <!-- ~ 市场模组详情 -->
    <!-- * 说明：展示安装记录中的版本、插件目录和组件明细，提供卸载入口 -->
    <!-- * 边界：卸载按安装记录清理未共享文件，与模组页卸载一致 -->
    <n-modal v-model:show="packDetailVisible" preset="card" title="市场模组详情" class="environment-detail-modal">
      <div v-if="selectedInstalledPackage" class="environment-detail">
        <dl class="environment-detail-grid">
          <dt>名称</dt>
          <dd>{{ packTitle(selectedInstalledPackage) }}</dd>
          <dt>版本</dt>
          <dd class="type-mono">{{ selectedInstalledPackage.version || '未知版本' }}</dd>
          <dt>作者</dt>
          <dd>{{ selectedInstalledPackage.author || selectedInstalledPackage.namespace || '未知作者' }}</dd>
          <dt>来源</dt>
          <dd>{{ selectedInstalledPackage.source === 'manual' ? '手动导入' : 'Thunderstore' }}</dd>
          <dt>安装时间</dt>
          <dd>{{ formatDate(selectedInstalledPackage.installedAt) }}</dd>
          <dt>文件</dt>
          <dd class="type-display">{{ selectedInstalledPackage.fileCount }} 个 · {{ formatFileSize(selectedInstalledPackage.sizeBytes) }}</dd>
          <dt>说明</dt>
          <dd>{{ selectedInstalledPackage.description || '暂无说明' }}</dd>
        </dl>
        <div class="environment-detail-section">
          <span>插件目录</span>
          <div v-if="selectedInstalledPackage.pluginDirs.length > 0" class="environment-chip-list">
            <span v-for="dir in selectedInstalledPackage.pluginDirs" :key="dir" class="type-mono">{{ dir }}</span>
          </div>
          <p v-else>没有写入 plugins 目录的文件</p>
        </div>
        <div class="environment-detail-section">
          <span>组件</span>
          <div v-if="selectedInstalledPackage.components.length > 0" class="environment-chip-list">
            <span v-for="component in selectedInstalledPackage.components" :key="component.componentKey">
              {{ component.displayName || component.name || component.componentKey }}<em v-if="component.version"> · {{ component.version }}</em>
            </span>
          </div>
          <p v-else>没有组件记录</p>
        </div>
      </div>
      <template #footer>
        <div class="environment-detail-actions">
          <template v-if="selectedInstalledPackage && selectedPackageUpdateTask?.conflict">
            <n-button
              type="primary"
              secondary
              :disabled="selectedPackageUpdateTask.requesting"
              @click="installed.repairPackageUpdate(selectedInstalledPackage.packageKey)"
            >
              处理冲突
            </n-button>
            <n-button
              type="error"
              secondary
              :loading="selectedPackageUpdateTask.requesting"
              @click="installed.abandonPackageUpdate(selectedInstalledPackage.packageKey)"
            >
              放弃更新
            </n-button>
          </template>
          <n-button
            type="error"
            secondary
            :disabled="hasActiveOperation"
            :loading="selectedInstalledPackage ? uninstallingPackageKeys[selectedInstalledPackage.packageKey] : false"
            @click="uninstallSelectedPackage"
          >
            卸载模组
          </n-button>
        </div>
      </template>
    </n-modal>

    <!-- ~ 工厂蓝图详情（基于蓝图工程报告视图） -->
    <!-- * 说明：工厂蓝图直接以工程报告审阅台打开，呈现俯视排线图、产能分析、分组建筑清单及无损 PNG 导出能力 -->
    <!-- * 边界：只读预览；优先使用后端归一化后的 previewCode 以兼容旧版 v1/-101 编码，不修改磁盘源文件 -->
    <BlueprintReportModal
      v-if="blueprintReportMounted"
      v-model:show="factoryBlueprintReportVisible"
      :code="factoryBlueprintReportCode"
      :title="factoryBlueprintReportTitle"
      :loading="isLoadingBlueprintDetail"
      :active="isPageActive"
      heading="蓝图详情"
    >
      <template #header-actions>
        <n-button
          v-if="selectedBlueprintDetail && !isSphereBlueprintDetail"
          size="tiny"
          secondary
          @click="openBlueprintInGenerator"
        >
          在生成器中打开
        </n-button>
      </template>
    </BlueprintReportModal>

    <!-- ~ 戴森球蓝图详情抽屉 -->
    <!-- * 说明：戴森球 / 戴森云 DYBP 蓝图保留三维戴森球预览 -->
    <n-drawer v-if="isPageActive" v-model:show="sphereBlueprintDetailVisible" width="50vw" placement="right" :trap-focus="false">
      <n-drawer-content closable body-content-style="padding: 0; height: 100%; overflow: hidden;">
        <template #header>
          <div class="blueprint-detail-header">
            <strong>蓝图详情</strong>
            <span v-if="selectedBlueprintDetail" class="blueprint-detail-meta">
              {{ blueprintDetailSummary }}
            </span>
          </div>
        </template>
        <n-spin :show="isLoadingBlueprintDetail" :size="38" :rotate="false" class="blueprint-detail-spin" content-style="height: 100%;">
          <template #icon><OrbitalLoader size="md" /></template>
          <div v-if="selectedBlueprintDetail?.sphere" class="blueprint-detail-body">
            <SpherePreviewPanel :blueprint="selectedBlueprintDetail.sphere" />
          </div>
        </n-spin>
      </n-drawer-content>
    </n-drawer>
  </section>
</template>

<style scoped lang="scss">
.environment-page {
  display: flex;
  height: 100%;
  min-height: 0;
  flex-direction: column;
  overflow: hidden;
  color: var(--ds-text-primary);
}

// =============== 标签栏 ===============
.environment-tabs {
  display: flex;
  min-height: 42px;
  flex-shrink: 0;
  align-items: center;
  padding: 0 var(--ds-page-padding-x);
  border-bottom: 1px solid var(--ds-border-subtle);
}

.environment-tab {
  display: inline-flex;
  height: 42px;
  align-items: center;
  gap: 6px;
  padding: 0 14px;
  border-bottom: 2px solid transparent;
  color: var(--ds-text-muted);
  font-size: 13px;
  transition:
    color 160ms ease,
    border-color 160ms ease;

  &:hover {
    color: var(--ds-text-primary);
  }

  &.is-active {
    border-bottom-color: var(--ds-brand);
    color: var(--ds-text-primary);
  }

  &:focus-visible {
    outline: 2px solid var(--ds-focus-ring);
    outline-offset: -2px;
  }
}

.environment-summary {
  margin-left: auto;
  color: var(--ds-text-muted);
  font-size: 12px;
  font-family: var(--ds-font-display);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

// =============== 工具栏 ===============
.environment-panel {
  display: flex;
  min-height: 0;
  flex: 1;
  flex-direction: column;
}

.environment-toolbar {
  display: flex;
  min-height: 46px;
  flex-shrink: 0;
  align-items: center;
  gap: 8px;
  padding: 6px var(--ds-page-padding-x);
}

.environment-search {
  width: min(260px, 40vw);
  --n-border: none !important;
  --n-border-hover: none !important;
  --n-border-focus: none !important;
  --n-box-shadow-focus: none !important;
  --n-color: transparent !important;
  --n-color-focus: transparent !important;
  --n-text-color: var(--ds-text-secondary) !important;
  --n-placeholder-color: var(--ds-text-disabled) !important;
}

// 说明：搜索栏右侧操作区，蓝图路径与同步按钮共用；路径可收缩，按钮固定尺寸
.environment-toolbar-actions {
  display: flex;
  min-width: 0;
  flex: 1;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
}

.environment-toolbar-divider {
  width: 1px;
  height: 14px;
  flex-shrink: 0;
  background: var(--ds-border-default);
}

.environment-toolbar-button,
.environment-sync-button {
  display: inline-flex;
  width: 28px;
  height: 28px;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border-radius: 4px;
  color: var(--ds-text-muted);
  transition:
    background-color 160ms ease,
    color 160ms ease;

  &:hover:not(:disabled) {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &:focus-visible {
    outline: 2px solid var(--ds-focus-ring);
    outline-offset: 1px;
  }

  &.is-active {
    background: var(--ds-active-bg);
    color: var(--ds-brand);
  }

  &:disabled {
    cursor: not-allowed;
    opacity: 0.45;
  }
}

.environment-sync-button {
  &:disabled {
    cursor: progress;
    opacity: 1;
  }

  .is-spinning {
    animation: environment-spin 1s linear infinite;
  }
}

@keyframes environment-spin {
  to {
    transform: rotate(360deg);
  }
}

// 说明：路径靠右排列，层级过深时左侧被裁掉，始终保留当前所在文件夹
.environment-breadcrumb {
  display: flex;
  min-width: 0;
  overflow: hidden;
  align-items: center;
  justify-content: flex-end;
  gap: 4px;
  color: var(--ds-text-muted);
  font-size: 12px;

  > svg {
    flex-shrink: 0;
  }

  button {
    flex-shrink: 0;
    max-width: 14rem;
    overflow: hidden;
    padding: 2px 6px;
    border-radius: 4px;
    text-overflow: ellipsis;
    white-space: nowrap;

    &:hover {
      color: var(--ds-text-primary);
    }

    &.is-drop-target {
      background: color-mix(in srgb, var(--ds-info) 14%, transparent);
      color: var(--ds-info);
    }
  }
}

// =============== 内容区 ===============
.environment-scroll {
  position: relative;
  min-height: 0;
  flex: 1;
  overflow: auto;
  padding: 4px var(--ds-page-padding-x) var(--ds-page-padding-bottom);

  &.is-drop-zone {
    --wails-drop-target: drop;
  }
}

.environment-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(118px, 1fr));
  gap: 12px;
}

.environment-section-title {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 18px 0 10px;
  color: var(--ds-text-secondary);
  font-size: 12px;
  font-weight: 600;

  &:first-of-type {
    margin-top: 6px;
  }

  em {
    color: var(--ds-text-muted);
    font-style: normal;
    font-weight: 400;
    font-variant-numeric: tabular-nums;
    font-family: var(--ds-font-display);
  }
}

.environment-section-link {
  margin-left: auto;
  color: var(--ds-text-muted);
  font-size: 12px;
  font-weight: 400;

  &:hover {
    color: var(--ds-brand);
  }
}

.environment-notice {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 6px 0 4px;
  padding: 7px 8px 7px 12px;
  border: 1px solid var(--ds-warning-border);
  border-radius: 4px;
  background: var(--ds-warning-bg);
  color: var(--ds-warning);
  font-size: 12px;

  span {
    min-width: 0;
    flex: 1;
  }
}

.environment-empty {
  display: grid;
  min-height: 11rem;
  place-items: center;
  align-content: center;
  gap: 10px;
  border: 1px dashed var(--ds-border-default);
  border-radius: 4px;
  color: var(--ds-text-muted);
  font-size: 13px;

  &.is-compact {
    min-height: 6rem;
  }

  p {
    max-width: 30rem;
    margin: 0;
    padding: 0 16px;
    line-height: 1.7;
    text-align: center;
  }

  button {
    color: var(--ds-brand);
    font-weight: 600;
    text-decoration: underline;
    text-underline-offset: 3px;

    &:disabled {
      cursor: wait;
      opacity: 0.6;
    }
  }
}

.environment-drop-mask {
  position: absolute;
  z-index: 5;
  inset: 8px var(--ds-page-padding-x);
  display: grid;
  place-content: center;
  justify-items: center;
  gap: 6px;
  border: 1px dashed var(--ds-border-strong);
  border-radius: 4px;
  background: var(--ds-overlay-bg);
  color: var(--ds-text-primary);
  pointer-events: none;

  svg {
    color: var(--ds-brand);
  }

  strong {
    font-size: 14px;
  }

  span {
    color: var(--ds-text-muted);
    font-size: 12px;
  }
}

// =============== 弹窗内容 ===============
.environment-field-group {
  display: grid;
  gap: 14px;
  padding-top: 8px;
}

.environment-field {
  display: block;
  padding-top: 8px;
  font-size: 13px;

  > span {
    display: block;
    margin-bottom: 8px;
    color: var(--ds-text-primary);
    font-weight: 500;
  }
}

.environment-confirm-text {
  margin: 0;
  padding-top: 8px;
  color: var(--ds-text-secondary);
  font-size: 13px;
  line-height: 1.7;
}

.environment-detail {
  display: grid;
  gap: 16px;
  font-size: 13px;
}

.environment-detail-grid {
  display: grid;
  grid-template-columns: 5rem minmax(0, 1fr);
  gap: 8px 12px;
  margin: 0;

  dt {
    color: var(--ds-text-muted);
  }

  dd {
    min-width: 0;
    margin: 0;
    overflow-wrap: anywhere;
    color: var(--ds-text-primary);
  }
}

.environment-detail-section {
  display: grid;
  gap: 8px;

  > span {
    color: var(--ds-text-primary);
    font-weight: 500;
  }

  > p {
    margin: 0;
    color: var(--ds-text-muted);
  }
}

.environment-chip-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;

  span {
    padding: 2px 8px;
    border: 1px solid var(--ds-border-subtle);
    border-radius: 4px;
    color: var(--ds-text-primary);
  }

  em {
    color: var(--ds-text-muted);
    font-style: normal;
  }
}

.environment-code {
  display: block;
  max-height: 220px;
  overflow: auto;
  padding: 10px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  background: var(--ds-bg-panel-elevated);
}

.environment-detail-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.blueprint-detail-header {
  display: flex;
  min-width: 0;
  align-items: baseline;
  gap: 12px;

  strong {
    flex-shrink: 0;
    font-size: 15px;
  }
}

.blueprint-detail-meta {
  min-width: 0;
  overflow: hidden;
  color: var(--ds-text-muted);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.blueprint-detail-spin,
.blueprint-detail-spin :deep(.n-spin-container) {
  height: 100%;
}

.blueprint-detail-body {
  height: 100%;
  min-height: 360px;
}

@media (max-width: 760px) {
  .environment-toolbar {
    flex-wrap: wrap;
  }

  .environment-search {
    width: 100%;
  }
}
</style>

<style lang="scss">
// 详情弹窗由 n-modal 渲染到页面外部，scoped 样式无法命中
.environment-detail-modal {
  width: min(560px, calc(100vw - 48px));
}
</style>
