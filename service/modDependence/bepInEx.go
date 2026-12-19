package modDependence

// 文件职责：提供 BepInEx 前置框架安装、卸载、更新和状态检测的 Wails 服务。
// 使用：设置页、Mod 页或开服准备流程需要维护 BepInEx 环境时调用。
// 边界：服务层只编排 helper 和审计日志；具体下载、解压、文件校验由 helper 子包负责。

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"DysonSphereBox/core"
	environmentHelper "DysonSphereBox/helper/environment"
	bepinexAudit "DysonSphereBox/helper/modDependence/audit/bepinex"
	bepinexContract "DysonSphereBox/helper/modDependence/bepinex/contract"
	bepinexInstall "DysonSphereBox/helper/modDependence/bepinex/install"
	"DysonSphereBox/helper/modDependence/bepinex/remote"
	bepinexStatus "DysonSphereBox/helper/modDependence/bepinex/status"
	bepinexUninstall "DysonSphereBox/helper/modDependence/bepinex/uninstall"
	"DysonSphereBox/helper/modDependence/fileops"
	"DysonSphereBox/helper/modDependence/gamepath"
	"DysonSphereBox/helper/modDependence/installer/v2/operationguard"
	v2ProgressSnapshot "DysonSphereBox/helper/modDependence/installer/v2/progress/snapshot"
	environmentModel "DysonSphereBox/model/environment"
	installedModel "DysonSphereBox/model/modDependence/installed"
	"gorm.io/gorm"
)

// BepInExService 提供前端可调用的 BepInEx 安装、卸载、检测和更新能力。
// 职责：编排 BepInEx 前置框架相关 Wails 服务方法、卸载后的数据库记录清理并记录操作日志。
// 使用：设置页、Mod 页或开服准备流程需要检测/安装/卸载 BepInEx 时调用。
// 边界：服务层负责记录操作日志与事务编排，具体文件下载、解压和状态检测由 helper 层完成。
type BepInExService struct {
}

// Install 安装 BepInEx 前置框架。
// 职责：触发 BepInEx 安装并记录安装结果。
// 使用：设置页或 Mod 页需要补齐前置环境时调用；失败会记录系统日志并返回错误。
// 边界：下载、解压、Doorstop 配置修复由 helper 处理，服务层不直接操作游戏目录。
func (service *BepInExService) Install() (*bepinexContract.BepInExInstallResult, error) {
	release, err := operationguard.Acquire()
	if err != nil {
		return nil, err
	}
	defer release()
	result, err := bepinexInstall.InstallBepInEx()
	if err != nil {
		bepinexAudit.RecordBepInExFailure("install", "BepInEx 安装失败", err)
		return nil, err
	}

	bepinexAudit.RecordBepInExInstallResult("install", result)
	return result, nil
}

// Uninstall 卸载当前游戏目录中的 BepInEx 前置框架。
// 职责：触发 BepInEx 文件卸载，并在实际移除后事务清理 V2 安装表与环境 Mod 同步记录，最后记录审计日志。
// 使用：设置页用户明确移除前置框架时调用。
// 边界：仅当 result.Removed 为真时清理数据库记录；跳过卸载或文件删除失败时不触碰安装记录与环境同步表。
// 逻辑流：1. 获取全局操作锁 => 2. 调用卸载 helper 删除 BepInEx 文件 => 3. 若实际移除则在事务内清理 V2 安装记录并重置环境 Mod 同步状态 => 4. 清空内存进度快照并记录审计。
func (service *BepInExService) Uninstall() (*bepinexContract.BepInExUninstallResult, error) {
	release, err := operationguard.Acquire()
	if err != nil {
		return nil, err
	}
	defer release()
	result, err := bepinexUninstall.UninstallBepInEx()
	if err != nil {
		bepinexAudit.RecordBepInExFailure("uninstall", "BepInEx 卸载失败", err)
		return nil, err
	}
	if result != nil && result.Removed {
		if err := service.cleanupRecordsAfterUninstall(result.GameDir); err != nil {
			bepinexAudit.RecordBepInExFailure("uninstall", "BepInEx 卸载后清理安装记录失败", err)
			return nil, err
		}
		v2ProgressSnapshot.Clear()
	}

	bepinexAudit.RecordBepInExUninstallSuccess(result)
	return result, nil
}

// cleanupRecordsAfterUninstall 在 BepInEx 卸载成功后同步清理 V2 安装记录和环境 Mod 同步状态。
// 职责：在单个事务内清空 V2 安装表，删除指向该游戏 BepInEx 目录的 Mod 同步记录，并将对应环境 Mod 重置为 disabled。
// 使用：BepInExService.Uninstall 在确认 result.Removed 为真且仍持有 operationguard 锁时调用。
// 边界：只清理 Mod 同步记录，不触碰蓝图记录与客户端资源库镜像文件；数据库未初始化时返回错误。
// 逻辑流：1. 清空 mod_installed_* 四张表 => 2. 筛选并删除指向该游戏 BepInEx 目录的 mod 同步文件记录 => 3. 将无剩余同步记录的受影响或遗留已启用 Mod 项重置为 disabled。
func (service *BepInExService) cleanupRecordsAfterUninstall(gameDir string) error {
	if core.GLOBAL.DB == nil {
		return fmt.Errorf("database is not initialized")
	}
	bepInExDir := strings.ToLower(filepath.Clean(filepath.Join(strings.TrimSpace(gameDir), "BepInEx")))
	now := time.Now()

	return core.GLOBAL.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("1 = 1").Delete(&installedModel.ModInstalledFile{}).Error; err != nil {
			return err
		}
		if err := tx.Where("1 = 1").Delete(&installedModel.ModInstalledPackageComponent{}).Error; err != nil {
			return err
		}
		if err := tx.Where("1 = 1").Delete(&installedModel.ModInstalledComponent{}).Error; err != nil {
			return err
		}
		if err := tx.Where("1 = 1").Delete(&installedModel.ModInstalledPackage{}).Error; err != nil {
			return err
		}

		syncedMods := make([]environmentModel.EnvSyncedFile, 0)
		if err := tx.Where("kind = ?", "mod").Find(&syncedMods).Error; err != nil {
			return err
		}
		matchedFileIDs := make([]uint, 0, len(syncedMods))
		affectedItemSet := make(map[string]struct{})
		remainingItemSet := make(map[string]struct{})
		for _, record := range syncedMods {
			if service.syncedFileBelongsToBepInExDir(bepInExDir, record) {
				matchedFileIDs = append(matchedFileIDs, record.ID)
				if record.ItemID != "" {
					affectedItemSet[record.ItemID] = struct{}{}
				}
			} else if record.ItemID != "" {
				remainingItemSet[record.ItemID] = struct{}{}
			}
		}

		if len(matchedFileIDs) > 0 {
			if err := tx.Where("id IN ?", matchedFileIDs).Delete(&environmentModel.EnvSyncedFile{}).Error; err != nil {
				return err
			}
		}

		resetItemIDs := make([]string, 0, len(affectedItemSet))
		for itemID := range affectedItemSet {
			if _, stillSynced := remainingItemSet[itemID]; !stillSynced {
				resetItemIDs = append(resetItemIDs, itemID)
			}
		}
		if len(resetItemIDs) > 0 {
			if err := tx.Model(&environmentModel.EnvItem{}).
				Where("id IN ? AND kind = ?", resetItemIDs, "mod").
				Updates(map[string]interface{}{
					"state":      environmentHelper.EnvironmentStateDisabled,
					"updated_at": now,
				}).Error; err != nil {
				return err
			}
		}

		// 若存在已标记为 enabled 但无其它有效同步记录的 Mod 项，一并复位为 disabled 避免残留假启用态。
		enabledMods := make([]environmentModel.EnvItem, 0)
		if err := tx.Where("kind = ? AND state = ?", "mod", environmentHelper.EnvironmentStateEnabled).Find(&enabledMods).Error; err != nil {
			return err
		}
		orphanEnabledIDs := make([]string, 0, len(enabledMods))
		for _, item := range enabledMods {
			if _, stillSynced := remainingItemSet[item.ID]; !stillSynced {
				orphanEnabledIDs = append(orphanEnabledIDs, item.ID)
			}
		}
		if len(orphanEnabledIDs) > 0 {
			if err := tx.Model(&environmentModel.EnvItem{}).
				Where("id IN ? AND kind = ?", orphanEnabledIDs, "mod").
				Updates(map[string]interface{}{
					"state":      environmentHelper.EnvironmentStateDisabled,
					"updated_at": now,
				}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// syncedFileBelongsToBepInExDir 判断一条环境 Mod 同步记录是否指向被卸载的 BepInEx 目录。
// 职责：按 Windows 大小写不敏感路径规则检查 TargetRootPath 与 TargetPath 是否位于目标 BepInEx 目录内。
// 使用：cleanupRecordsAfterUninstall 筛选待清理的 environment_synced_files 记录时调用。
// 边界：bepInExDir 必须是已清洗并转小写的绝对路径；仅做路径归属判断，不访问文件系统。
func (service *BepInExService) syncedFileBelongsToBepInExDir(lowerBepInExDir string, record environmentModel.EnvSyncedFile) bool {
	if lowerBepInExDir == "" {
		return false
	}
	if root := strings.TrimSpace(record.TargetRootPath); root != "" {
		if fileops.IsSubPath(lowerBepInExDir, strings.ToLower(filepath.Clean(root))) {
			return true
		}
	}
	if target := strings.TrimSpace(record.TargetPath); target != "" {
		if fileops.IsSubPath(lowerBepInExDir, strings.ToLower(filepath.Clean(target))) {
			return true
		}
	}
	return false
}

// Update 更新或补装 BepInEx 前置框架。
// 职责：在未安装时执行安装，在已安装时返回跳过结果。
// 使用：前端点击更新/修复 BepInEx 时调用。
// 边界：当前版本已安装时跳过重复安装，并返回可展示的跳过结果。
// 逻辑流：1. 读取当前状态 => 2. 已安装则返回跳过结果 => 3. 未安装则调用安装 helper => 4. 记录更新结果。
func (service *BepInExService) Update() (*bepinexContract.BepInExInstallResult, error) {
	release, err := operationguard.Acquire()
	if err != nil {
		return nil, err
	}
	defer release()
	status, err := service.GetStatus()
	if err != nil {
		return nil, err
	}
	if status.Installed {
		result := &bepinexContract.BepInExInstallResult{
			GameDir:   status.GameDir,
			Installed: false,
			Skipped:   true,
			Message:   "BepInEx 已安装，跳过重复安装",
			Status:    *status,
		}
		bepinexAudit.RecordBepInExInstallResult("update", result)
		return result, nil
	}

	result, err := bepinexInstall.InstallBepInEx()
	if err != nil {
		bepinexAudit.RecordBepInExFailure("update", "BepInEx 更新失败", err)
		return nil, err
	}

	bepinexAudit.RecordBepInExInstallResult("update", result)
	return result, nil
}

// GetLatestVersion 返回可用的最新 BepInEx 包信息。
// 职责：查询远端可用的最新 BepInEx 包元数据。
// 使用：前端展示可安装版本或更新提示时调用。
// 边界：读取前会先确认游戏目录配置有效，避免在未配置路径时做远端请求。
func (service *BepInExService) GetLatestVersion() (*bepinexContract.BepInExPackage, error) {
	if _, err := gamepath.GetConfiguredGameDir(); err != nil {
		return nil, err
	}

	return remote.ResolveLatestBepInExPackage()
}

// GetStatus 返回当前配置游戏目录下的 BepInEx 状态。
// 职责：读取当前游戏目录中的 BepInEx 文件和配置状态。
// 使用：设置页、Mod 页和开服页刷新前置框架状态时调用。
// 边界：未配置游戏目录时返回错误，不猜测默认路径。
func (service *BepInExService) GetStatus() (*bepinexContract.BepInExStatus, error) {
	gameDir, err := gamepath.GetConfiguredGameDir()
	if err != nil {
		return nil, err
	}

	status := bepinexStatus.CheckBepInExStatus(gameDir)
	return &status, nil
}

// SearchAndLoadBepInEx 检测用户指定路径或已配置路径中的 BepInEx 状态。
// 职责：根据用户选择路径或当前配置路径检测 BepInEx 状态。
// 使用：前端选择游戏目录后调用，用于立即刷新前置框架状态。
// 边界：指定路径不会在此处写入配置；空路径时回退到 GetStatus。
func (service *BepInExService) SearchAndLoadBepInEx(selectedPath string) (*bepinexContract.BepInExStatus, error) {
	if selectedPath != "" {
		return bepinexStatus.SearchAndLoadBepInEx(selectedPath)
	}

	return service.GetStatus()
}
