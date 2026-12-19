import {useMessage} from 'naive-ui'
import {computed, ref, watch} from 'vue'
import {environment} from '../../../wailsjs/go/models'
import {
  batchDeleteEnvironmentBlueprints,
  batchDeleteEnvironmentMods,
  batchDeleteEnvironmentSaves,
  confirmEnvironmentBlueprintMigration,
  createEnvironmentBlueprintFolder,
  deleteEnvironmentBlueprintItem,
  deleteEnvironmentMod,
  deleteEnvironmentSave,
  disableEnvironmentBlueprint,
  disableEnvironmentMod,
  enableEnvironmentBlueprint,
  enableEnvironmentMod,
  exportEnvironmentBlueprint,
  exportEnvironmentSave,
  getEnvironmentBlueprintDetail,
  getEnvironmentModDetail,
  getEnvironmentOverview,
  importEnvironmentBlueprintFiles,
  importEnvironmentMod,
  importEnvironmentSaves,
  listEnvironmentBlueprints,
  listEnvironmentMods,
  listEnvironmentSaves,
  moveEnvironmentBlueprintItem,
  openEnvironmentBlueprintLibraryDir,
  openEnvironmentBlueprintRealDir,
  openEnvironmentModLibraryDir,
  openEnvironmentModRealDir,
  openEnvironmentSaveLibraryDir,
  openEnvironmentSaveRealDir,
  previewEnvironmentInitialSync,
  quickImportEnvironmentBlueprint,
  recoverEnvironmentInterruptedOperations,
  refreshEnvironmentManagedState,
  refreshEnvironmentSaves,
  renameEnvironmentBlueprintItem,
  renameEnvironmentSave,
  restoreEnvironmentGameFromClientMirror,
  runEnvironmentInitialSync,
  selectEnvironmentBlueprintImportFiles,
  selectEnvironmentBlueprintRootDirectory,
  selectEnvironmentExportDirectory,
  selectEnvironmentModImportDirectory,
  selectEnvironmentModImportPaths,
  selectEnvironmentSaveImportFiles,
  selectEnvironmentSaveRootDirectory,
  setEnvironmentRootDirectory,
  unlinkEnvironmentSyncRecord,
  updateEnvironmentClientMirrorFromGame,
} from '../../pages/services/dysonSphere/environment'

export type EnvironmentTabId = 'mods' | 'blueprints' | 'saves'

// =============== 环境页状态 ===============
// 说明：集中维护环境页三标签、搜索词、目录导航、加载态和 Wails 查询结果。
// 边界：写入操作只在后端真实成功后刷新状态；失败会保留当前列表并向调用弹窗抛出错误。
export function useEnvironmentState() {
  const message = useMessage()
  const activeTab = ref<EnvironmentTabId>('mods')
  const overview = ref<environment.EnvironmentOverview | null>(null)
  const mods = ref<environment.EnvironmentModItem[]>([])
  const selectedModDetail = ref<environment.EnvironmentModDetail | null>(null)
  const selectedBlueprintDetail = ref<environment.EnvironmentBlueprintDetail | null>(null)
  const loadingBlueprintItem = ref<environment.EnvironmentBlueprintItem | null>(null)
  // 关闭/失活后使晚到的详情请求失效，避免后台缓存页误弹或覆盖已关闭的详情窗口。
  let blueprintDetailVersion = 0
  const blueprintPage = ref<environment.EnvironmentBlueprintPage | null>(null)
  const saves = ref<environment.EnvironmentSaveItem[]>([])
  const modSearch = ref('')
  const blueprintSearch = ref('')
  const saveSearch = ref('')
  const currentBlueprintParentId = ref('')
  const isLoadingOverview = ref(false)
  const isLoadingMods = ref(false)
  const isLoadingModDetail = ref(false)
  const isLoadingBlueprintDetail = ref(false)
  const isLoadingBlueprints = ref(false)
  const isLoadingSaves = ref(false)
  const initialSyncPreview = ref<environment.EnvironmentInitialSyncPreview | null>(null)
  const operatingEnvResourceIds = ref<string[]>([])
  const isBatchDeleting = ref(false)
  const isRunningInitialSync = ref(false)
  const isRefreshingManagedState = ref(false)
  const managedStateSummary = ref<environment.EnvironmentManagedStateSummary | null>(null)
  const recoverySummary = ref<environment.EnvironmentRecoverySummary | null>(null)
  const isSelectingEnvironmentRoot = ref(false)

  const enabledModCount = computed(() => mods.value.filter((item) => item.state === 'enabled').length)
  const disabledModCount = computed(() => mods.value.filter((item) => item.state === 'disabled').length)
  // 说明：取后端整库统计，与 totalBlueprints 同口径；不能按当前目录 items 计数，否则分子只含当前文件夹
  const enabledBlueprintCount = computed(() => blueprintPage.value?.enabledBlueprints ?? 0)
  const saveCount = computed(() => saves.value.length)
  const hasInitialSyncCandidates = computed(() => {
    const preview = initialSyncPreview.value ?? overview.value?.initialSync
    return Boolean(preview && (preview.mods > 0 || preview.blueprints > 0 || preview.saves > 0))
  })

  // =============== 数据加载 ===============
  // 说明：按页面标签拆分加载流程，刷新概览不会强制覆盖当前蓝图目录位置。
  // 边界：单个标签加载失败只提示错误，不清空其它标签已经可用的数据。
  const loadOverview = async (): Promise<void> => {
    isLoadingOverview.value = true
    try {
      overview.value = await getEnvironmentOverview()
      initialSyncPreview.value = overview.value.initialSync
    } catch (error) {
      message.error(`读取环境概览失败：${formatEnvironmentError(error)}`)
    } finally {
      isLoadingOverview.value = false
    }
  }

  const recoverInterruptedOperations = async (): Promise<void> => {
    try {
      const summary = await recoverEnvironmentInterruptedOperations()
      recoverySummary.value = summary
      if (summary.recoveredOperations > 0) {
        message.success(`已恢复 ${summary.recoveredOperations} 个未完成的环境操作。`)
      }
      if (summary.failedOperations > 0) {
        message.warning(`有 ${summary.failedOperations} 个环境操作恢复失败，请复核状态。`)
      }
      if (summary.managedState) {
        managedStateSummary.value = summary.managedState
      }
    } catch (error) {
      message.error(`恢复环境操作失败：${formatEnvironmentError(error)}`)
    }
  }

  const loadMods = async (): Promise<void> => {
    isLoadingMods.value = true
    try {
      mods.value = await listEnvironmentMods(modSearch.value.trim())
    } catch (error) {
      message.error(`读取模组资源库失败：${formatEnvironmentError(error)}`)
    } finally {
      isLoadingMods.value = false
    }
  }

  const loadModDetail = async (itemId: string): Promise<void> => {
    isLoadingModDetail.value = true
    try {
      selectedModDetail.value = await getEnvironmentModDetail(itemId)
    } catch (error) {
      message.error(`读取模组详情失败：${formatEnvironmentError(error)}`)
    } finally {
      isLoadingModDetail.value = false
    }
  }

  const closeModDetail = (): void => {
    selectedModDetail.value = null
  }

  const loadBlueprintDetail = async (itemId: string, item?: environment.EnvironmentBlueprintItem): Promise<void> => {
    const version = ++blueprintDetailVersion
    selectedBlueprintDetail.value = null
    loadingBlueprintItem.value = item ?? null
    isLoadingBlueprintDetail.value = true
    try {
      const detail = await getEnvironmentBlueprintDetail(itemId)
      if (version === blueprintDetailVersion) selectedBlueprintDetail.value = detail
    } catch (error) {
      if (version === blueprintDetailVersion) message.error(`读取蓝图详情失败：${formatEnvironmentError(error)}`)
    } finally {
      if (version === blueprintDetailVersion) {
        isLoadingBlueprintDetail.value = false
        loadingBlueprintItem.value = null
      }
    }
  }

  const closeBlueprintDetail = (): void => {
    blueprintDetailVersion++
    isLoadingBlueprintDetail.value = false
    loadingBlueprintItem.value = null
    selectedBlueprintDetail.value = null
  }

  const loadBlueprints = async (): Promise<void> => {
    isLoadingBlueprints.value = true
    try {
      blueprintPage.value = await listEnvironmentBlueprints(
        currentBlueprintParentId.value,
        blueprintSearch.value.trim(),
      )
    } catch (error) {
      message.error(`读取蓝图资源库失败：${formatEnvironmentError(error)}`)
    } finally {
      isLoadingBlueprints.value = false
    }
  }

  const loadSaves = async (): Promise<void> => {
    isLoadingSaves.value = true
    try {
      saves.value = await listEnvironmentSaves(saveSearch.value.trim())
    } catch (error) {
      message.error(`读取存档目录失败：${formatEnvironmentError(error)}`)
    } finally {
      isLoadingSaves.value = false
    }
  }

  const refreshActiveTab = async (): Promise<void> => {
    await loadOverview()
    if (activeTab.value === 'mods') {
      await loadMods()
      return
    }
    if (activeTab.value === 'blueprints') {
      await loadBlueprints()
      return
    }
    await loadSaves()
  }

  // =============== 蓝图目录导航 ===============
  // 说明：按后端节点 ID 进入文件夹或面包屑目录，保持搜索条件不变。
  // 边界：文件夹不存在时后端会返回空列表，前端不自行猜路径。
  const enterBlueprintFolder = async (folderId: string): Promise<void> => {
    currentBlueprintParentId.value = folderId
    await loadBlueprints()
  }

  const backToBlueprintRoot = async (): Promise<void> => {
    currentBlueprintParentId.value = ''
    await loadBlueprints()
  }

  // =============== 目录与预览操作 ===============
  // 说明：暴露打开目录、同步预览和根目录手动兜底等环境级操作。
  // 边界：打开目录失败时保留当前页面状态，并提示用户配置路径。
  const refreshInitialSyncPreview = async (kind: string = 'all'): Promise<void> => {
    try {
      initialSyncPreview.value = await previewEnvironmentInitialSync(kind)
    } catch (error) {
      message.error(`同步预览失败：${formatEnvironmentError(error)}`)
    }
  }

  const openModLibraryDir = async (): Promise<void> => {
    try {
      await openEnvironmentModLibraryDir()
    } catch (error) {
      message.error(`打开模组资源库目录失败：${formatEnvironmentError(error)}`)
    }
  }

  const openModRealDir = async (): Promise<void> => {
    try {
      await openEnvironmentModRealDir()
    } catch (error) {
      message.error(`打开模组真实资源目录失败：${formatEnvironmentError(error)}`)
    }
  }

  const openBlueprintLibraryDir = async (): Promise<void> => {
    try {
      await openEnvironmentBlueprintLibraryDir()
    } catch (error) {
      message.error(`打开蓝图资源库目录失败：${formatEnvironmentError(error)}`)
    }
  }

  const openBlueprintRealDir = async (): Promise<void> => {
    try {
      await openEnvironmentBlueprintRealDir()
    } catch (error) {
      message.error(`打开蓝图真实资源目录失败：${formatEnvironmentError(error)}`)
    }
  }

  const openSaveLibraryDir = async (): Promise<void> => {
    try {
      await openEnvironmentSaveLibraryDir()
    } catch (error) {
      message.error(`打开存档资源库目录失败：${formatEnvironmentError(error)}`)
    }
  }

  const openSaveDir = async (): Promise<void> => {
    try {
      await openEnvironmentSaveRealDir()
    } catch (error) {
      message.error(`打开存档真实资源目录失败：${formatEnvironmentError(error)}`)
    }
  }

  const refreshSaveList = async (): Promise<void> => {
    isLoadingSaves.value = true
    try {
      saves.value = saveSearch.value.trim()
        ? await listEnvironmentSaves(saveSearch.value.trim())
        : await refreshEnvironmentSaves()
    } catch (error) {
      message.error(`同步存档失败：${formatEnvironmentError(error)}`)
    } finally {
      isLoadingSaves.value = false
    }
  }

  const refreshManagedState = async (kind: string = 'all', showToast = true): Promise<environment.EnvironmentManagedStateSummary | null> => {
    if (isRefreshingManagedState.value) {
      return null
    }
    isRefreshingManagedState.value = true
    try {
      const summary = await refreshEnvironmentManagedState(kind)
      managedStateSummary.value = summary
      if (showToast) {
        if (summary.changedItems > 0) {
          message.warning(`同步完成：${summary.changedItems} 个资源状态变化，${summary.conflictItems} 个冲突。`)
        } else {
          message.success(`同步完成：${summary.checkedItems} 个资源状态一致。`)
        }
      }
      await refreshActiveTab()
      return summary
    } catch (error) {
      message.error(`同步状态失败：${formatEnvironmentError(error)}`)
      return null
    } finally {
      isRefreshingManagedState.value = false
    }
  }

  const syncEnvironmentResources = async (kind: 'mod' | 'blueprint' | 'save'): Promise<void> => {
    if (kind === 'save') {
      await refreshSaveList()
      return
    }
    if (isRunningInitialSync.value || isRefreshingManagedState.value) {
      return
    }
    const initialResult = await runInitialSyncInternal(kind, false)
    if (!initialResult) {
      return
    }
    const stateSummary = await refreshManagedState(kind, false)
    if (!stateSummary) {
      return
    }
    const syncedCount = kind === 'mod'
      ? initialResult.syncedMods
      : initialResult.syncedBlueprints
    if (initialResult?.failures.length) {
      message.warning(`同步完成：已纳管 ${syncedCount} 个资源，${initialResult.failures.length} 个失败。`)
      return
    }
    if (stateSummary.changedItems > 0) {
      message.warning(`同步完成：已纳管 ${syncedCount} 个资源，${stateSummary.changedItems} 个状态变化，${stateSummary.conflictItems} 个冲突。`)
      return
    }
    message.success(`同步完成：已纳管 ${syncedCount} 个资源，${stateSummary.checkedItems} 个资源状态一致。`)
  }

  const selectAndSetEnvironmentRootDirectory = async (kind: 'blueprint' | 'save'): Promise<void> => {
    if (isSelectingEnvironmentRoot.value) {
      return
    }
    isSelectingEnvironmentRoot.value = true
    try {
      const selection = kind === 'blueprint'
        ? await selectEnvironmentBlueprintRootDirectory()
        : await selectEnvironmentSaveRootDirectory()
      if (selection.canceled || selection.paths.length === 0) {
        return
      }
      const result = await setEnvironmentRootDirectory(kind, selection.paths[0])
      overview.value = result.overview
      initialSyncPreview.value = result.overview.initialSync
      message.success(kind === 'blueprint' ? '蓝图目录已保存。' : '存档目录已保存。')
      if (kind === 'blueprint') {
        await loadBlueprints()
      } else {
        await loadSaves()
      }
    } catch (error) {
      message.error(`保存环境目录失败：${formatEnvironmentError(error)}`)
    } finally {
      isSelectingEnvironmentRoot.value = false
    }
  }

  // =============== 写入类资源操作 ===============
  // 说明：调用后端真实同步、禁用、重命名和首次纳管接口，并在成功后刷新对应视图。
  // 边界：不做前端伪成功；后端报错时保留原列表状态并显示错误。
  const reportAndThrowEnvironmentError = (messagePrefix: string, error: unknown): never => {
    message.error(`${messagePrefix}：${formatEnvironmentError(error)}`)
    throw markEnvironmentErrorReported(error)
  }

  const withEnvResourceOperation = async (resourceId: string, action: () => Promise<void>): Promise<void> => {
    if (operatingEnvResourceIds.value.includes(resourceId)) {
      return
    }
    operatingEnvResourceIds.value = [...operatingEnvResourceIds.value, resourceId]
    try {
      await action()
    } finally {
      operatingEnvResourceIds.value = operatingEnvResourceIds.value.filter((id) => id !== resourceId)
    }
  }

  const runInitialSyncInternal = async (
    kind: string = 'all',
    showToast = true,
  ): Promise<environment.EnvironmentInitialSyncResult | null> => {
    if (isRunningInitialSync.value) {
      return null
    }
    isRunningInitialSync.value = true
    try {
      const result = await runEnvironmentInitialSync(kind)
      overview.value = result.overview
      initialSyncPreview.value = result.overview.initialSync
      if (showToast) {
        message.success(`已纳管 ${result.syncedMods} 个模组、${result.syncedBlueprints} 个蓝图，索引 ${result.indexedSaves} 个存档。`)
        if (result.failures.length > 0) {
          message.warning(`部分资源同步失败：${result.failures.slice(0, 2).join('；')}`)
        }
      }
      await refreshActiveTab()
      return result
    } catch (error) {
      message.error(`同步本机内容失败：${formatEnvironmentError(error)}`)
      return null
    } finally {
      isRunningInitialSync.value = false
    }
  }

  const runInitialSync = async (kind: string = 'all'): Promise<void> => {
    await runInitialSyncInternal(kind, true)
  }

  // =============== 操作后列表同步 ===============
  // 说明：后端写入接口返回的列表均为无筛选全量数据；当搜索词非空时按当前搜索词回源重查，避免覆盖用户的筛选结果。
  // 边界：移动或迁移蓝图变更当前目录时，需先同步 currentBlueprintParentId 再按当前搜索词刷新。
  const applyModsAfterMutation = async (nextMods?: environment.EnvironmentModItem[]): Promise<void> => {
    if (modSearch.value.trim()) {
      await loadMods()
    } else if (nextMods) {
      mods.value = nextMods
    } else {
      await loadMods()
    }
  }

  const applyBlueprintsAfterMutation = async (
    nextPage?: environment.EnvironmentBlueprintPage,
    syncParentId = false,
  ): Promise<void> => {
    if (syncParentId && nextPage) {
      currentBlueprintParentId.value = nextPage.parentId
    }
    if (blueprintSearch.value.trim()) {
      await loadBlueprints()
    } else if (nextPage) {
      blueprintPage.value = nextPage
    } else {
      await loadBlueprints()
    }
  }

  const applySavesAfterMutation = async (nextSaves?: environment.EnvironmentSaveItem[]): Promise<void> => {
    if (saveSearch.value.trim()) {
      await loadSaves()
    } else if (nextSaves) {
      saves.value = nextSaves
    } else {
      await loadSaves()
    }
  }

  const toggleMod = async (mod: environment.EnvironmentModItem): Promise<void> => {
    await withEnvResourceOperation(mod.id, async () => {
      try {
        const result = mod.state === 'enabled'
          ? await disableEnvironmentMod(mod.id)
          : await enableEnvironmentMod(mod.id)
        message.success(result.message)
        await loadMods()
        await loadOverview()
      } catch (error) {
        message.error(`模组操作失败：${formatEnvironmentError(error)}`)
        throw error
      }
    })
  }

  const importMod = async (paths: string[]): Promise<void> => {
    try {
      const result = await importEnvironmentMod(paths)
      await applyModsAfterMutation(result.mods)
      message.success(result.message)
      await loadOverview()
    } catch (error) {
      reportAndThrowEnvironmentError('导入模组失败', error)
    }
  }

  const selectAndImportModFiles = async (): Promise<void> => {
    try {
      const selection = await selectEnvironmentModImportPaths()
      if (selection.canceled || selection.paths.length === 0) {
        return
      }
      await importMod(selection.paths)
    } catch (error) {
      if (!isEnvironmentErrorReported(error)) {
        message.error(`选择模组文件失败：${formatEnvironmentError(error)}`)
      }
    }
  }

  const selectAndImportModDirectory = async (): Promise<void> => {
    try {
      const selection = await selectEnvironmentModImportDirectory()
      if (selection.canceled || selection.paths.length === 0) {
        return
      }
      await importMod(selection.paths)
    } catch (error) {
      if (!isEnvironmentErrorReported(error)) {
        message.error(`选择模组目录失败：${formatEnvironmentError(error)}`)
      }
    }
  }

  const deleteMod = async (mod: environment.EnvironmentModItem): Promise<void> => {
    await withEnvResourceOperation(mod.id, async () => {
      try {
        const result = await deleteEnvironmentMod(mod.id)
        await applyModsAfterMutation(result.mods)
        message.success(result.message)
        await loadOverview()
      } catch (error) {
        reportAndThrowEnvironmentError('删除模组失败', error)
      }
    })
  }

  const toggleBlueprint = async (blueprint: environment.EnvironmentBlueprintItem): Promise<void> => {
    if (blueprint.type !== 'blueprint') {
      return
    }
    await withEnvResourceOperation(blueprint.id, async () => {
      try {
        const result = blueprint.state === 'enabled'
          ? await disableEnvironmentBlueprint(blueprint.id)
          : await enableEnvironmentBlueprint(blueprint.id)
        await applyBlueprintsAfterMutation(result.blueprintPage)
        message.success(result.message)
        await loadOverview()
      } catch (error) {
        message.error(`蓝图操作失败：${formatEnvironmentError(error)}`)
        throw error
      }
    })
  }

  const createBlueprintFolder = async (name = '新建文件夹'): Promise<void> => {
    try {
      const result = await createEnvironmentBlueprintFolder(currentBlueprintParentId.value, name)
      await applyBlueprintsAfterMutation(result.blueprintPage)
      message.success(result.message)
      await loadOverview()
    } catch (error) {
      reportAndThrowEnvironmentError('创建蓝图文件夹失败', error)
    }
  }

  const importBlueprintFiles = async (paths: string[]): Promise<void> => {
    try {
      const result = await importEnvironmentBlueprintFiles(currentBlueprintParentId.value, paths)
      await applyBlueprintsAfterMutation(result.blueprintPage)
      message.success(result.message)
      await loadOverview()
    } catch (error) {
      reportAndThrowEnvironmentError('导入蓝图失败', error)
    }
  }

  const selectAndImportBlueprintFiles = async (): Promise<void> => {
    try {
      const selection = await selectEnvironmentBlueprintImportFiles()
      if (selection.canceled || selection.paths.length === 0) {
        return
      }
      await importBlueprintFiles(selection.paths)
    } catch (error) {
      if (!isEnvironmentErrorReported(error)) {
        message.error(`选择蓝图文件失败：${formatEnvironmentError(error)}`)
      }
    }
  }

  const quickImportBlueprint = async (name: string, code: string): Promise<void> => {
    try {
      const result = await quickImportEnvironmentBlueprint(currentBlueprintParentId.value, name, code)
      await applyBlueprintsAfterMutation(result.blueprintPage)
      message.success(result.message)
      await loadOverview()
    } catch (error) {
      reportAndThrowEnvironmentError('快速导入蓝图失败', error)
    }
  }

  const renameBlueprint = async (itemId: string, name: string): Promise<void> => {
    await withEnvResourceOperation(itemId, async () => {
      try {
        const result = await renameEnvironmentBlueprintItem(itemId, name)
        await applyBlueprintsAfterMutation(result.blueprintPage)
        message.success(result.message)
        await loadOverview()
      } catch (error) {
        reportAndThrowEnvironmentError('重命名蓝图失败', error)
      }
    })
  }

  const moveBlueprint = async (itemId: string, targetParentId: string): Promise<void> => {
    await withEnvResourceOperation(itemId, async () => {
      try {
        const result = await moveEnvironmentBlueprintItem(itemId, targetParentId)
        await applyBlueprintsAfterMutation(result.blueprintPage, true)
        message.success(result.message)
        await loadOverview()
      } catch (error) {
        reportAndThrowEnvironmentError('移动蓝图失败', error)
      }
    })
  }

  const confirmBlueprintMigration = async (
    preview: environment.EnvironmentBlueprintMigrationPreview,
  ): Promise<void> => {
    await withEnvResourceOperation(preview.itemId, async () => {
      try {
        const result = await confirmEnvironmentBlueprintMigration(preview)
        await applyBlueprintsAfterMutation(result.blueprintPage, true)
        message.success(result.message)
        await loadOverview()
      } catch (error) {
        reportAndThrowEnvironmentError('迁移蓝图失败', error)
      }
    })
  }

  const deleteBlueprint = async (itemId: string): Promise<void> => {
    await withEnvResourceOperation(itemId, async () => {
      try {
        const result = await deleteEnvironmentBlueprintItem(itemId)
        await applyBlueprintsAfterMutation(result.blueprintPage)
        message.success(result.message)
        await loadOverview()
      } catch (error) {
        reportAndThrowEnvironmentError('删除蓝图失败', error)
      }
    })
  }

  const exportBlueprint = async (itemId: string, targetDir: string): Promise<void> => {
    await withEnvResourceOperation(itemId, async () => {
      try {
        const result = await exportEnvironmentBlueprint(itemId, targetDir)
        message.success(result.message)
      } catch (error) {
        reportAndThrowEnvironmentError('导出蓝图失败', error)
      }
    })
  }

  const selectAndExportBlueprint = async (itemId: string): Promise<void> => {
    await withEnvResourceOperation(itemId, async () => {
      try {
        const selection = await selectEnvironmentExportDirectory()
        if (selection.canceled || selection.paths.length === 0) {
          return
        }
        const result = await exportEnvironmentBlueprint(itemId, selection.paths[0])
        message.success(result.message)
      } catch (error) {
        reportAndThrowEnvironmentError('导出蓝图失败', error)
      }
    })
  }

  const renameSave = async (saveId: string, name: string): Promise<void> => {
    await withEnvResourceOperation(saveId, async () => {
      try {
        const result = await renameEnvironmentSave(saveId, name)
        await applySavesAfterMutation(result.saves)
        message.success(result.message)
        await loadOverview()
      } catch (error) {
        reportAndThrowEnvironmentError('重命名存档失败', error)
      }
    })
  }

  const importSaves = async (paths: string[]): Promise<void> => {
    try {
      const result = await importEnvironmentSaves(paths)
      await applySavesAfterMutation(result.saves)
      message.success(result.message)
      await loadOverview()
    } catch (error) {
      reportAndThrowEnvironmentError('导入存档失败', error)
    }
  }

  const selectAndImportSaves = async (): Promise<void> => {
    try {
      const selection = await selectEnvironmentSaveImportFiles()
      if (selection.canceled || selection.paths.length === 0) {
        return
      }
      await importSaves(selection.paths)
    } catch (error) {
      if (!isEnvironmentErrorReported(error)) {
        message.error(`选择存档文件失败：${formatEnvironmentError(error)}`)
      }
    }
  }

  const exportSave = async (saveId: string, targetDir: string): Promise<void> => {
    await withEnvResourceOperation(saveId, async () => {
      try {
        const result = await exportEnvironmentSave(saveId, targetDir)
        message.success(result.message)
      } catch (error) {
        reportAndThrowEnvironmentError('导出存档失败', error)
      }
    })
  }

  const selectAndExportSave = async (saveId: string): Promise<void> => {
    await withEnvResourceOperation(saveId, async () => {
      try {
        const selection = await selectEnvironmentExportDirectory()
        if (selection.canceled || selection.paths.length === 0) {
          return
        }
        const result = await exportEnvironmentSave(saveId, selection.paths[0])
        message.success(result.message)
      } catch (error) {
        reportAndThrowEnvironmentError('导出存档失败', error)
      }
    })
  }

  const deleteSave = async (saveId: string): Promise<void> => {
    await withEnvResourceOperation(saveId, async () => {
      try {
        const result = await deleteEnvironmentSave(saveId)
        await applySavesAfterMutation(result.saves)
        message.success(result.message)
        await loadOverview()
      } catch (error) {
        reportAndThrowEnvironmentError('删除存档失败', error)
      }
    })
  }

  // =============== 批量删除操作 ===============
  // 说明：统一锁定本次涉及的卡片 ID、执行后端批量删除、按搜索态刷新列表并汇报成功/部分失败结果。
  // 边界：不抛出部分失败作为异常，由调用方依据返回的 failures 决定保留哪些失败选中项。
  const runBatchDelete = async (
    targetIds: string[],
    errorPrefix: string,
    executor: () => Promise<environment.EnvironmentBatchDeleteResult>,
    refreshList: (result: environment.EnvironmentBatchDeleteResult) => Promise<void>,
  ): Promise<environment.EnvironmentBatchDeleteResult | null> => {
    const uniqueIds = Array.from(new Set(targetIds.map((id) => id.trim()).filter(Boolean)))
    if (uniqueIds.length === 0 || isBatchDeleting.value) {
      return null
    }
    isBatchDeleting.value = true
    const addedIds = uniqueIds.filter((id) => !operatingEnvResourceIds.value.includes(id))
    if (addedIds.length > 0) {
      operatingEnvResourceIds.value = [...operatingEnvResourceIds.value, ...addedIds]
    }
    try {
      const result = await executor()
      await refreshList(result)
      await loadOverview()
      const firstFailure = result.failedItems?.[0]
      const failureDetail = firstFailure
        ? `（例如“${firstFailure.name || firstFailure.itemId}”：${firstFailure.reason}）`
        : ''
      if (result.failedCount === 0) {
        message.success(result.message)
      } else if (result.deletedCount > 0) {
        message.warning(`${result.message}${failureDetail}`)
      } else {
        message.error(`${result.message}${failureDetail}`)
      }
      return result
    } catch (error) {
      reportAndThrowEnvironmentError(errorPrefix, error)
      return null
    } finally {
      isBatchDeleting.value = false
      if (addedIds.length > 0) {
        const addedSet = new Set(addedIds)
        operatingEnvResourceIds.value = operatingEnvResourceIds.value.filter((id) => !addedSet.has(id))
      }
    }
  }

  const batchDeleteMods = async (
    itemIds: string[],
  ): Promise<environment.EnvironmentBatchDeleteResult | null> => {
    return runBatchDelete(
      itemIds,
      '批量删除模组失败',
      () => batchDeleteEnvironmentMods(itemIds),
      async (result) => {
        await applyModsAfterMutation(result.mods)
      },
    )
  }

  const batchDeleteBlueprints = async (
    itemIds: string[],
  ): Promise<environment.EnvironmentBatchDeleteResult | null> => {
    return runBatchDelete(
      itemIds,
      '批量删除蓝图失败',
      () => batchDeleteEnvironmentBlueprints(currentBlueprintParentId.value, itemIds),
      async (result) => {
        await applyBlueprintsAfterMutation(result.blueprintPage)
      },
    )
  }

  const batchDeleteSaves = async (
    saveIds: string[],
  ): Promise<environment.EnvironmentBatchDeleteResult | null> => {
    return runBatchDelete(
      saveIds,
      '批量删除存档失败',
      () => batchDeleteEnvironmentSaves(saveIds),
      async (result) => {
        await applySavesAfterMutation(result.saves)
      },
    )
  }

  const updateClientMirrorFromGame = async (itemId: string, kind: 'mod' | 'blueprint'): Promise<void> => {
    await withEnvResourceOperation(itemId, async () => {
      try {
        const result = await updateEnvironmentClientMirrorFromGame(itemId, kind)
        await applyEnvironmentOperationResult(result, kind)
        message.success(result.message)
        await loadOverview()
      } catch (error) {
        reportAndThrowEnvironmentError('更新客户端镜像失败', error)
      }
    })
  }

  const restoreGameFromClientMirror = async (itemId: string, kind: 'mod' | 'blueprint'): Promise<void> => {
    await withEnvResourceOperation(itemId, async () => {
      try {
        const result = await restoreEnvironmentGameFromClientMirror(itemId, kind)
        await applyEnvironmentOperationResult(result, kind)
        message.success(result.message)
        await loadOverview()
      } catch (error) {
        reportAndThrowEnvironmentError('恢复游戏侧文件失败', error)
      }
    })
  }

  const unlinkSyncRecord = async (itemId: string, kind: 'mod' | 'blueprint'): Promise<void> => {
    await withEnvResourceOperation(itemId, async () => {
      try {
        const result = await unlinkEnvironmentSyncRecord(itemId, kind)
        await applyEnvironmentOperationResult(result, kind)
        message.success(result.message)
        await loadOverview()
      } catch (error) {
        reportAndThrowEnvironmentError('解除同步记录失败', error)
      }
    })
  }

  const applyEnvironmentOperationResult = async (
    result: environment.EnvironmentOperationResult,
    kind: 'mod' | 'blueprint',
  ): Promise<void> => {
    if (kind === 'mod') {
      if (modSearch.value.trim()) {
        await loadMods()
      } else if (result.mods) {
        mods.value = result.mods
      } else if (result.mod) {
        const updatedMod = result.mod
        mods.value = mods.value.map((modResource) => (modResource.id === updatedMod.id ? updatedMod : modResource))
      } else {
        await loadMods()
      }
      return
    }
    await applyBlueprintsAfterMutation(result.blueprintPage)
  }

  const notifyReadonlyStage = (action: string): void => {
    message.info(`${action} 将在环境管理后续阶段开放，当前版本先提供真实目录扫描。`)
  }

  watch(activeTab, async () => {
    if (activeTab.value === 'mods' && mods.value.length === 0) {
      await loadMods()
    } else if (activeTab.value === 'blueprints' && blueprintPage.value === null) {
      await loadBlueprints()
    } else if (activeTab.value === 'saves' && saves.value.length === 0) {
      await loadSaves()
    }
  })

  return {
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
    isLoadingOverview,
    isLoadingMods,
    isLoadingModDetail,
    isLoadingBlueprintDetail,
    isLoadingBlueprints,
    isLoadingSaves,
    initialSyncPreview,
    operatingEnvResourceIds,
    isBatchDeleting,
    isRunningInitialSync,
    isRefreshingManagedState,
    isSelectingEnvironmentRoot,
    managedStateSummary,
    recoverySummary,
    enabledModCount,
    disabledModCount,
    enabledBlueprintCount,
    saveCount,
    hasInitialSyncCandidates,
    loadOverview,
    recoverInterruptedOperations,
    loadMods,
    loadModDetail,
    closeModDetail,
    loadBlueprintDetail,
    closeBlueprintDetail,
    loadBlueprints,
    loadSaves,
    refreshActiveTab,
    enterBlueprintFolder,
    backToBlueprintRoot,
    refreshInitialSyncPreview,
    runInitialSync,
    toggleMod,
    importMod,
    selectAndImportModFiles,
    selectAndImportModDirectory,
    deleteMod,
    toggleBlueprint,
    createBlueprintFolder,
    importBlueprintFiles,
    selectAndImportBlueprintFiles,
    quickImportBlueprint,
    renameBlueprint,
    moveBlueprint,
    confirmBlueprintMigration,
    deleteBlueprint,
    exportBlueprint,
    selectAndExportBlueprint,
    renameSave,
    importSaves,
    selectAndImportSaves,
    exportSave,
    selectAndExportSave,
    deleteSave,
    batchDeleteMods,
    batchDeleteBlueprints,
    batchDeleteSaves,
    updateClientMirrorFromGame,
    restoreGameFromClientMirror,
    unlinkSyncRecord,
    openModLibraryDir,
    openModRealDir,
    openBlueprintLibraryDir,
    openBlueprintRealDir,
    openSaveLibraryDir,
    openSaveDir,
    refreshSaveList,
    refreshManagedState,
    syncEnvironmentResources,
    selectAndSetEnvironmentRootDirectory,
    notifyReadonlyStage,
  }
}

// =============== 错误格式化 ===============
// 说明：统一把 Wails/JS 错误转换为用户可读文本，并标记已经展示过的业务错误。
// 边界：不吞掉错误；选择器取消不进入错误流程，业务失败会继续向弹窗确认逻辑抛出。
const environmentErrorReportedKey = Symbol('environmentErrorReported')

type ReportedEnvironmentError = Error & {
  [environmentErrorReportedKey]?: boolean
}

// 说明：把已提示过的错误打上内部标记，避免选择器外层 catch 重复弹 toast。
const markEnvironmentErrorReported = (error: unknown): unknown => {
  if (error instanceof Error) {
    ;(error as ReportedEnvironmentError)[environmentErrorReportedKey] = true
    return error
  }

  const wrappedError = new Error(formatEnvironmentError(error)) as ReportedEnvironmentError
  wrappedError[environmentErrorReportedKey] = true
  return wrappedError
}

// 说明：判断错误是否已经由业务动作展示过，供选择器 catch 决定是否补充选择失败提示。
const isEnvironmentErrorReported = (error: unknown): boolean => {
  return error instanceof Error && Boolean((error as ReportedEnvironmentError)[environmentErrorReportedKey])
}

const formatEnvironmentError = (error: unknown): string => {
  if (error instanceof Error) {
    return error.message
  }

  return String(error || '未知错误')
}

