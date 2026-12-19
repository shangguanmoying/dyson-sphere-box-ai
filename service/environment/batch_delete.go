package environment

// 文件职责：提供环境管理页模组、蓝图和存档的批量删除 Wails 服务方法。
// 使用：前端资源页进入多选模式并确认批量删除后调用，统一登记操作日志并返回刷新后的列表。
// 边界：沿用单项安全删除约束（已启用先安全禁用、存档移入快照目录），单条失败仅跳过该项并继续其余项，不静默丢弃失败原因。

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	environmentHelper "DysonSphereBox/helper/environment"
	"DysonSphereBox/helper/modDependence/installer/v2/operationguard"
)

// BatchDeleteMods 批量删除客户端 Mod 资源库项目。
// 职责：在安装器串行保护内逐项安全禁用并移除客户端镜像和数据库记录，最后统一刷新 Mod 列表。
// 使用：资源页模组标签进入多选并确认批量删除时调用。
// 边界：由模组市场安装器托管的目录只删客户端副本与环境同步记录，不删除游戏侧文件；单项禁用失败时保留该项并记入 FailedItems。
// 逻辑流：1. 校验去重 ID 并启动 batch_delete 记录 => 2. 获取安装器串行锁 => 3. 逐项安全禁用与删除 => 4. 刷新列表并收尾操作记录。
func (service *EnvironmentManagerService) BatchDeleteMods(itemIds []string) (EnvironmentBatchDeleteResult, error) {
	ids := service.dedupeBatchIDs(itemIds)
	if len(ids) == 0 {
		return EnvironmentBatchDeleteResult{}, fmt.Errorf("请至少选择一个要删除的模组")
	}

	plan := map[string]interface{}{"itemIds": ids, "count": len(ids)}
	operationID, err := service.recordEnvironmentOperationStart("batch_delete", "mod", "", plan)
	if err != nil {
		return EnvironmentBatchDeleteResult{}, err
	}

	release, guardErr := operationguard.Acquire()
	if guardErr != nil {
		_ = service.finishEnvironmentOperation(operationID, envOperationStatusFailed, guardErr.Error(), operationDetailPayload{
			Plan:    plan,
			Failure: map[string]interface{}{"message": guardErr.Error()},
		})
		return EnvironmentBatchDeleteResult{}, guardErr
	}
	defer release()

	result, runErr := service.batchDeleteModsWithoutOperation(ids)
	return service.finalizeBatchDeleteOperation(operationID, plan, result, runErr)
}

// batchDeleteModsWithoutOperation 执行批量删除 Mod 的真实清理逻辑。
// 职责：复用单项安全禁用、目录安全删除与数据库记录清理，并汇总成功与失败明细。
// 使用：BatchDeleteMods 在持有安装器锁后调用。
// 边界：不创建或结束 operation 记录；单项失败不中断其余项。
func (service *EnvironmentManagerService) batchDeleteModsWithoutOperation(ids []string) (EnvironmentBatchDeleteResult, error) {
	resolver := environmentHelper.Resolver{}
	libraryRoot, err := resolver.LibraryRoot("plugins")
	if err != nil {
		return EnvironmentBatchDeleteResult{}, err
	}
	mods, err := environmentHelper.ScanMods(libraryRoot)
	if err != nil {
		return EnvironmentBatchDeleteResult{}, err
	}
	byID := make(map[string]environmentHelper.ModResource, len(mods))
	for _, mod := range mods {
		byID[mod.ID] = mod
	}
	states, err := service.loadItemStates("mod")
	if err != nil {
		return EnvironmentBatchDeleteResult{}, err
	}
	managedDirs, err := service.installerManagedModDirs()
	if err != nil {
		return EnvironmentBatchDeleteResult{}, err
	}

	deletedCount := 0
	failures := make([]EnvironmentBatchDeleteFailure, 0)
	for _, itemID := range ids {
		selected, exists := byID[itemID]
		if !exists {
			failures = append(failures, EnvironmentBatchDeleteFailure{
				ItemID: itemID,
				Name:   itemID,
				Reason: "未找到 Mod 资源",
			})
			continue
		}
		if environmentHelper.IsInstallerManagedDir(managedDirs, environmentHelper.ModLibraryDirName(selected.LibraryPath)) {
			if err := service.deleteEnvSyncedFiles(itemID, "mod"); err != nil {
				failures = append(failures, EnvironmentBatchDeleteFailure{
					ItemID: itemID,
					Name:   selected.Name,
					Reason: err.Error(),
				})
				continue
			}
		} else if states[itemID] == environmentHelper.EnvironmentStateEnabled {
			if err := service.disableSyncedItem(itemID, "mod"); err != nil {
				failures = append(failures, EnvironmentBatchDeleteFailure{
					ItemID: itemID,
					Name:   selected.Name,
					Reason: err.Error(),
				})
				continue
			}
		}

		targetPath := filepath.Join(filepath.Dir(libraryRoot), filepath.FromSlash(selected.LibraryPath))
		if err := environmentHelper.RemovePathWithinRootSafely(libraryRoot, targetPath); err != nil {
			failures = append(failures, EnvironmentBatchDeleteFailure{
				ItemID: itemID,
				Name:   selected.Name,
				Reason: err.Error(),
			})
			continue
		}
		if err := service.deleteEnvItemAndSyncedFiles(itemID, "mod"); err != nil {
			failures = append(failures, EnvironmentBatchDeleteFailure{
				ItemID: itemID,
				Name:   selected.Name,
				Reason: err.Error(),
			})
			continue
		}
		deletedCount++
	}

	items, err := service.ListMods("")
	if err != nil {
		return EnvironmentBatchDeleteResult{}, err
	}
	return EnvironmentBatchDeleteResult{
		Message:      service.formatBatchDeleteMessage("模组", deletedCount, len(failures)),
		DeletedCount: deletedCount,
		FailedCount:  len(failures),
		FailedItems:  failures,
		Mods:         items,
	}, nil
}

// BatchDeleteBlueprints 批量删除客户端蓝图资源（含蓝图文件与文件夹）。
// 职责：对选中节点去重并剔除已被父文件夹覆盖的子项，逐项先安全禁用已启用蓝图再删除镜像目录与记录。
// 使用：资源页蓝图标签进入多选并确认批量删除时调用。
// 边界：文件夹内任一已启用蓝图禁用失败时，中止该文件夹删除并记入 FailedItems，避免同时丢失游戏侧与资源库文件。
// 逻辑流：1. 校验去重 ID 并启动 batch_delete 记录 => 2. 过滤被父文件夹覆盖的子项 => 3. 逐项安全禁用与删除 => 4. 刷新当前目录并收尾操作记录。
func (service *EnvironmentManagerService) BatchDeleteBlueprints(parentId string, itemIds []string) (EnvironmentBatchDeleteResult, error) {
	ids := service.dedupeBatchIDs(itemIds)
	if len(ids) == 0 {
		return EnvironmentBatchDeleteResult{}, fmt.Errorf("请至少选择一个要删除的蓝图资源")
	}

	plan := map[string]interface{}{"parentId": parentId, "itemIds": ids, "count": len(ids)}
	operationID, err := service.recordEnvironmentOperationStart("batch_delete", "blueprint", parentId, plan)
	if err != nil {
		return EnvironmentBatchDeleteResult{}, err
	}

	result, runErr := service.batchDeleteBlueprintsWithoutOperation(parentId, ids)
	return service.finalizeBatchDeleteOperation(operationID, plan, result, runErr)
}

// batchDeleteBlueprintsWithoutOperation 执行批量删除蓝图的真实清理逻辑。
// 职责：先安全禁用每个目标（及文件夹下属文件）的已启用游戏侧副本，再清理客户端镜像和数据库记录。
// 使用：BatchDeleteBlueprints 调用。
// 边界：不创建或结束 operation 记录；单项失败不影响其余项继续执行。
func (service *EnvironmentManagerService) batchDeleteBlueprintsWithoutOperation(parentId string, ids []string) (EnvironmentBatchDeleteResult, error) {
	resolver := environmentHelper.Resolver{}
	libraryRoot, err := resolver.LibraryRoot("blueprints")
	if err != nil {
		return EnvironmentBatchDeleteResult{}, err
	}
	resources, err := environmentHelper.ScanBlueprints(libraryRoot)
	if err != nil {
		return EnvironmentBatchDeleteResult{}, err
	}
	topLevelIDs := environmentHelper.FilterTopLevelBlueprintIDs(resources, ids)
	states, err := service.loadItemStates("blueprint")
	if err != nil {
		return EnvironmentBatchDeleteResult{}, err
	}

	deletedCount := 0
	failures := make([]EnvironmentBatchDeleteFailure, 0)
	for _, itemID := range topLevelIDs {
		selected, ok := findBlueprintResource(resources, itemID)
		if !ok {
			failures = append(failures, EnvironmentBatchDeleteFailure{
				ItemID: itemID,
				Name:   itemID,
				Reason: "未找到蓝图资源",
			})
			continue
		}
		blueprintIDs := blueprintDescendantFileIDs(resources, itemID)
		if selected.Type == "blueprint" {
			blueprintIDs = []string{selected.ID}
		}

		var disableErr error
		for _, blueprintID := range blueprintIDs {
			if states[blueprintID] == environmentHelper.EnvironmentStateEnabled {
				if err := service.disableSyncedItem(blueprintID, "blueprint"); err != nil {
					disableErr = err
					break
				}
				states[blueprintID] = environmentHelper.EnvironmentStateDisabled
			}
		}
		if disableErr != nil {
			failures = append(failures, EnvironmentBatchDeleteFailure{
				ItemID: itemID,
				Name:   selected.Name,
				Reason: disableErr.Error(),
			})
			continue
		}

		targetPath := filepath.Join(libraryRoot, filepath.FromSlash(selected.RelativePath))
		if err := environmentHelper.RemovePathWithinRootSafely(libraryRoot, targetPath); err != nil {
			failures = append(failures, EnvironmentBatchDeleteFailure{
				ItemID: itemID,
				Name:   selected.Name,
				Reason: err.Error(),
			})
			continue
		}
		var dbErr error
		for _, blueprintID := range blueprintIDs {
			if err := service.deleteEnvItemAndSyncedFiles(blueprintID, "blueprint"); err != nil {
				dbErr = err
				break
			}
		}
		if dbErr != nil {
			failures = append(failures, EnvironmentBatchDeleteFailure{
				ItemID: itemID,
				Name:   selected.Name,
				Reason: dbErr.Error(),
			})
			continue
		}
		deletedCount++
	}

	page, err := service.ListBlueprints(parentId, "")
	if err != nil {
		return EnvironmentBatchDeleteResult{}, err
	}
	return EnvironmentBatchDeleteResult{
		Message:       service.formatBatchDeleteMessage("蓝图资源", deletedCount, len(failures)),
		DeletedCount:  deletedCount,
		FailedCount:   len(failures),
		FailedItems:   failures,
		BlueprintPage: &page,
	}, nil
}

// BatchDeleteSaves 批量将真实存档及其同名联机附加数据移入应用快照目录。
// 职责：为本次批量删除创建统一快照批次目录，逐个移动 .dsv 与 .server 文件组并刷新存档列表。
// 使用：资源页存档标签进入多选并确认批量删除时调用。
// 边界：不执行永久删除；单项移动失败时保留原文件并记入 FailedItems。
// 逻辑流：1. 校验去重 ID 并启动 batch_delete 记录 => 2. 扫描真实存档并建立批次快照目录 => 3. 逐项安全移入快照 => 4. 刷新存档列表并收尾操作记录。
func (service *EnvironmentManagerService) BatchDeleteSaves(saveIds []string) (EnvironmentBatchDeleteResult, error) {
	ids := service.dedupeBatchIDs(saveIds)
	if len(ids) == 0 {
		return EnvironmentBatchDeleteResult{}, fmt.Errorf("请至少选择一个要删除的存档")
	}

	plan := map[string]interface{}{"saveIds": ids, "count": len(ids)}
	operationID, err := service.recordEnvironmentOperationStart("batch_delete", "save", "", plan)
	if err != nil {
		return EnvironmentBatchDeleteResult{}, err
	}

	result, runErr := service.batchDeleteSavesWithoutOperation(ids)
	return service.finalizeBatchDeleteOperation(operationID, plan, result, runErr)
}

// batchDeleteSavesWithoutOperation 执行批量存档移入快照的真实文件操作。
// 职责：定位全部目标存档并移入同一次时间戳快照目录，再刷新存档索引。
// 使用：BatchDeleteSaves 调用。
// 边界：不创建或结束 operation 记录；单项失败不影响其余存档处理。
func (service *EnvironmentManagerService) batchDeleteSavesWithoutOperation(ids []string) (EnvironmentBatchDeleteResult, error) {
	resolver := environmentHelper.Resolver{}
	saveRoot := resolver.ResolveSaveRoot()
	if saveRoot.Path == "" || !saveRoot.Exists {
		return EnvironmentBatchDeleteResult{}, fmt.Errorf("未找到存档目录")
	}
	saves, err := environmentHelper.ScanSaves(saveRoot.Path)
	if err != nil {
		return EnvironmentBatchDeleteResult{}, err
	}
	byID := make(map[string]environmentHelper.SaveResource, len(saves))
	for _, save := range saves {
		byID[save.ID] = save
	}
	snapshotRoot, err := resolver.LibraryRoot("environment", "snapshots", "save", fmt.Sprintf("batch-%d", time.Now().UnixNano()))
	if err != nil {
		return EnvironmentBatchDeleteResult{}, err
	}

	deletedCount := 0
	failures := make([]EnvironmentBatchDeleteFailure, 0)
	for _, saveID := range ids {
		selected, exists := byID[saveID]
		if !exists {
			failures = append(failures, EnvironmentBatchDeleteFailure{
				ItemID: saveID,
				Name:   saveID,
				Reason: "未找到存档文件",
			})
			continue
		}
		sourcePath := filepath.Join(saveRoot.Path, filepath.FromSlash(selected.RelativePath))
		targetPath := filepath.Join(snapshotRoot, filepath.FromSlash(selected.RelativePath))
		if err := environmentHelper.MoveSaveBundleSafely(sourcePath, targetPath); err != nil {
			failures = append(failures, EnvironmentBatchDeleteFailure{
				ItemID: saveID,
				Name:   selected.Name,
				Reason: err.Error(),
			})
			continue
		}
		deletedCount++
	}

	items, err := service.RefreshSaves()
	if err != nil {
		return EnvironmentBatchDeleteResult{}, err
	}
	return EnvironmentBatchDeleteResult{
		Message:      service.formatBatchSaveDeleteMessage(deletedCount, len(failures)),
		DeletedCount: deletedCount,
		FailedCount:  len(failures),
		FailedItems:  failures,
		Saves:        items,
	}, nil
}

// finalizeBatchDeleteOperation 统一完成批量删除操作记录并写回审计详情。
// 职责：根据执行错误或部分失败状态收束 environment_operations 记录。
// 使用：BatchDeleteMods、BatchDeleteBlueprints 与 BatchDeleteSaves 统一收尾调用。
// 边界：全部目标都失败时标记操作为 failed 但仍返回含失败明细的结果，便于前端保留选中态提示用户。
func (service *EnvironmentManagerService) finalizeBatchDeleteOperation(
	operationID uint,
	plan map[string]interface{},
	result EnvironmentBatchDeleteResult,
	runErr error,
) (EnvironmentBatchDeleteResult, error) {
	if runErr != nil {
		_ = service.finishEnvironmentOperation(operationID, envOperationStatusFailed, runErr.Error(), operationDetailPayload{
			Plan:    plan,
			Failure: map[string]interface{}{"message": runErr.Error()},
		})
		return EnvironmentBatchDeleteResult{}, runErr
	}

	result.OperationID = operationID
	status := envOperationStatusSuccess
	if result.DeletedCount == 0 && result.FailedCount > 0 {
		status = envOperationStatusFailed
	}
	if err := service.finishEnvironmentOperation(operationID, status, result.Message, operationDetailPayload{
		Plan: plan,
		Result: map[string]interface{}{
			"deletedCount": result.DeletedCount,
			"failedCount":  result.FailedCount,
			"failedItems":  result.FailedItems,
		},
	}); err != nil {
		return EnvironmentBatchDeleteResult{}, err
	}
	return result, nil
}

// dedupeBatchIDs 清理空白并对批量删除传入的 ID 列表保序去重。
// 职责：避免前端重复传入同一资源 ID 触发重复删除或误报缺失。
// 使用：三个批量删除入口方法在记录计划前调用。
// 边界：不校验 ID 是否存在于磁盘或数据库。
func (service *EnvironmentManagerService) dedupeBatchIDs(rawIDs []string) []string {
	result := make([]string, 0, len(rawIDs))
	seen := make(map[string]struct{}, len(rawIDs))
	for _, raw := range rawIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

// formatBatchDeleteMessage 构造模组与蓝图批量删除的汇总提示文案。
// 职责：区分全部成功、部分失败和全部失败三种结果。
// 使用：batchDeleteModsWithoutOperation 与 batchDeleteBlueprintsWithoutOperation 调用。
// 边界：仅用于面向用户展示，不作为状态判断依据。
func (service *EnvironmentManagerService) formatBatchDeleteMessage(label string, deleted int, failed int) string {
	if failed == 0 {
		return fmt.Sprintf("已删除 %d 个%s", deleted, label)
	}
	if deleted == 0 {
		return fmt.Sprintf("%d 个%s删除失败", failed, label)
	}
	return fmt.Sprintf("已删除 %d 个%s，%d 个失败", deleted, label, failed)
}

// formatBatchSaveDeleteMessage 构造存档批量移入快照目录的汇总提示文案。
// 职责：明确告知用户存档被安全移入应用快照而非永久销毁。
// 使用：batchDeleteSavesWithoutOperation 调用。
// 边界：仅用于面向用户展示，不作为状态判断依据。
func (service *EnvironmentManagerService) formatBatchSaveDeleteMessage(deleted int, failed int) string {
	if failed == 0 {
		return fmt.Sprintf("已将 %d 个存档移入应用快照", deleted)
	}
	if deleted == 0 {
		return fmt.Sprintf("%d 个存档移入快照失败", failed)
	}
	return fmt.Sprintf("已将 %d 个存档移入应用快照，%d 个失败", deleted, failed)
}
