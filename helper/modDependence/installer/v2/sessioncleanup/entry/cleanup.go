package entry

// 文件职责：编排 V2 远端包失败、中断或取消后的安装会话清理流程。
// 使用：安装主流程捕获失败、取消检查和启动恢复流程在需要清理未完成安装时调用。
// 边界：不直接实现文件删除、目录清理、缓存清理或日志写入；这些步骤分别委托 sessioncleanup 子包。

import (
	installConstant "DysonSphereBox/constant/modDependence/install"
	"DysonSphereBox/helper/modDependence/gamepath"
	"DysonSphereBox/helper/modDependence/installer/progresscalc"
	"DysonSphereBox/helper/modDependence/installer/shared"
	v2Buffer "DysonSphereBox/helper/modDependence/installer/v2/buffer"
	"DysonSphereBox/helper/modDependence/installer/v2/cancel"
	v2InstallError "DysonSphereBox/helper/modDependence/installer/v2/installerror"
	progressEvent "DysonSphereBox/helper/modDependence/installer/v2/progress/event"
	progressPayload "DysonSphereBox/helper/modDependence/installer/v2/progress/payload"
	progressSnapshot "DysonSphereBox/helper/modDependence/installer/v2/progress/snapshot"
	cleanupBuffer "DysonSphereBox/helper/modDependence/installer/v2/sessioncleanup/buffer"
	cleanupDirectory "DysonSphereBox/helper/modDependence/installer/v2/sessioncleanup/directory"
	cleanupFiles "DysonSphereBox/helper/modDependence/installer/v2/sessioncleanup/files"
	"DysonSphereBox/helper/modDependence/installer/v2/sessioncleanup/logging"
	cleanupManifest "DysonSphereBox/helper/modDependence/installer/v2/sessioncleanup/manifest"
	"DysonSphereBox/helper/modDependence/installer/v2/sessionsnapshot"
	"DysonSphereBox/helper/modDependence/installer/v2/sessionstate"
	v2Uninstall "DysonSphereBox/helper/modDependence/installer/v2/uninstall"
	installedModel "DysonSphereBox/model/modDependence/installed"
	"context"
	"encoding/json"
	"fmt"
	"gorm.io/gorm"
	"path/filepath"
	"strings"
	"time"
)

// CleanupInterrupted 清理中断、失败或取消的远端包安装会话。
// 职责：恢复/删除本次会话写入的文件和数据库记录，并同步收束内存进度快照与前端终态事件。
// 使用：启动恢复、重新安装或卸载前恢复未完成会话时调用。
// 边界：找不到安装记录时清理残留内存快照并返回 nil；无法获取游戏目录或缓存目录时记录跳过日志而不中断已完成的核心清理。
// 逻辑流：1. 读取安装记录与 manifest => 2. 补全清理证据 => 3. 清理文件和数据库记录 => 4. 标记 failed 并恢复旧包 => 5. 同步内存快照并推送终态事件 => 6. 清理目录缓存并记录结果。
func CleanupInterrupted(packageKey string, status string) error {
	return cleanupInterruptedWithMessage(packageKey, status, status)
}

// cleanupInterruptedWithMessage 执行带详细错误说明的会话清理与快照同步。
// 职责：统一承载 CleanupInterrupted 与 CleanupFailed 的清理事务、内存快照收束和终态事件推送。
// 使用：由 CleanupInterrupted 与 CleanupFailed 内部调用。
// 边界：恢复旧主包成功后清除内存快照并推送 installed 终态；未恢复旧主包时更新内存快照为 failed 并推送 failed 终态，绝不残留 running。
func cleanupInterruptedWithMessage(packageKey string, status string, errorMessage string) error {
	trimmedKey := strings.TrimSpace(packageKey)
	if strings.TrimSpace(errorMessage) == "" {
		errorMessage = status
	}
	db, err := shared.RequireDatabase()
	if err != nil {
		emitCleanupFailureSnapshot(trimmedKey, 0, status, errorMessage, err)
		return err
	}
	record := installedModel.ModInstalledPackage{}
	if err := db.Where("package_key = ?", trimmedKey).Take(&record).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			progressSnapshot.Remove(trimmedKey)
			return nil
		}
		emitCleanupFailureSnapshot(trimmedKey, 0, status, errorMessage, err)
		return err
	}
	// 已恢复的旧主包不再拥有待清理会话，重复调用必须保留成功安装的文件，同时清除残留的运行中内存快照。
	if record.InstallState == string(installConstant.StateInstalled) || record.InstallState == "" {
		progressSnapshot.Remove(record.PackageKey)
		return nil
	}
	manifest := sessionstate.Manifest{}
	if len(record.InstallManifest) > 0 {
		if err := json.Unmarshal(record.InstallManifest, &manifest); err != nil {
			emitCleanupFailureSnapshot(record.PackageKey, record.InstallProgress, status, errorMessage, err)
			return err
		}
	}
	manifest = cleanupManifest.Enrich(db, record, manifest)
	if strings.TrimSpace(manifest.CleanedAt) != "" {
		progressSnapshot.Remove(record.PackageKey)
		logging.RecordItem(packageKey, "session", "", "skip", "清理会话已完成，跳过重复清理", nil)
		return nil
	}
	if err := cleanupFiles.CleanupFiles(db, record.PackageKey, manifest); err != nil {
		logging.RecordDone(record.PackageKey, status, manifest, err)
		emitCleanupFailureSnapshot(record.PackageKey, record.InstallProgress, status, errorMessage, err)
		return err
	}
	manifest.CleanedAt = time.Now().Format(time.RFC3339Nano)
	// failed 标记与旧主包恢复必须一起提交，恢复失败不能留下已完成清理的标记。
	if err := db.Transaction(func(tx *gorm.DB) error {
		manifestJSON, err := json.Marshal(manifest)
		if err != nil {
			return err
		}
		if err := tx.Model(&installedModel.ModInstalledPackage{}).Where("package_key = ?", record.PackageKey).
			Updates(map[string]interface{}{"install_state": string(installConstant.StateFailed), "install_stage": "failed", "install_status": status, "install_progress": progresscalc.Clamp(record.InstallProgress), "error_message": errorMessage, "install_manifest": string(manifestJSON)}).Error; err != nil {
			return err
		}
		return sessionsnapshot.RestorePreviousPackage(tx, record.PackageKey, manifest)
	}); err != nil {
		logging.RecordDone(record.PackageKey, status, manifest, err)
		emitCleanupFailureSnapshot(record.PackageKey, record.InstallProgress, status, errorMessage, err)
		return err
	}
	syncCleanedProgressSnapshot(record.PackageKey, record.InstallProgress, status, errorMessage, manifest)
	cleanupBuffer.CleanupManifestBackups(manifest)
	gameDir, err := gamepath.GetConfiguredGameDir()
	if err == nil {
		cleanupDirectory.CleanupPlannedDirs(db, gameDir, record.PackageKey, manifest)
		v2Uninstall.CleanupEmptyManagedDirs(filepath.Join(gameDir, "BepInEx"))
	} else {
		logging.RecordItem(record.PackageKey, "gameDir", "", "skip", "未获取到游戏目录，跳过目录兜底清理", err)
	}
	if bufferDir, err := v2Buffer.Dir(); err == nil {
		cleanupBuffer.CleanupSessionBuffers(bufferDir, record.PackageKey, manifest)
	} else {
		logging.RecordItem(record.PackageKey, "buffer", "", "skip", "未获取到安装缓存目录，跳过缓存兜底清理", err)
	}
	logging.RecordDone(record.PackageKey, status, manifest, nil)
	return nil
}

// syncCleanedProgressSnapshot 在会话清理提交后同步内存快照并推送终态进度事件。
// 职责：防止内存 snapshot 残留 running 状态，并实时通知前端解除安装中或冲突中状态。
// 使用：cleanupInterruptedWithMessage 数据库事务提交成功后调用。
// 边界：只发 RuntimeOnly 事件与更新/移除内存快照，绝不再次回写数据库覆盖已恢复的旧包状态。
func syncCleanedProgressSnapshot(packageKey string, progress int, status string, errorMessage string, manifest sessionstate.Manifest) {
	restoredInstalled := manifest.PreviousPackage != nil &&
		(manifest.PreviousPackage.InstallState == string(installConstant.StateInstalled) || manifest.PreviousPackage.InstallState == "")
	if restoredInstalled {
		progressEvent.RuntimeOnly(progressPayload.Payload{
			PackageKey: packageKey,
			Stage:      "done",
			Status:     status,
			Percent:    100,
			Message:    status,
			State:      string(installConstant.StateInstalled),
		})
		progressSnapshot.Remove(packageKey)
		return
	}
	progressEvent.RuntimeOnly(progressPayload.Payload{
		PackageKey:   packageKey,
		Stage:        "failed",
		Status:       status,
		Percent:      progresscalc.Clamp(progress),
		Message:      errorMessage,
		State:        string(installConstant.StateFailed),
		ErrorMessage: errorMessage,
	})
}

// emitCleanupFailureSnapshot 在会话清理提前失败时推送仅运行时失败事件。
// 职责：确保清理失败时内存快照与前端立即退出 running 状态，展示真实清理错误信息。
// 使用：cleanupInterruptedWithMessage 在解析 manifest、清理文件或提交事务失败返回前，以及 CleanupFailed 兜底时调用。
// 边界：只写 RuntimeOnly 快照与事件，不覆盖数据库 install_state 或 manifest.CleanedAt，保留后续重试清理所需的恢复证据。
func emitCleanupFailureSnapshot(packageKey string, progress int, status string, errorMessage string, cleanupErr error) {
	trimmedKey := strings.TrimSpace(packageKey)
	if trimmedKey == "" {
		return
	}
	detail := strings.TrimSpace(errorMessage)
	if cleanupErr != nil && strings.TrimSpace(cleanupErr.Error()) != "" {
		if detail != "" {
			detail = fmt.Sprintf("%s；清理失败：%v", detail, cleanupErr)
		} else {
			detail = fmt.Sprintf("清理失败：%v", cleanupErr)
		}
	}
	if detail == "" {
		detail = status
	}
	progressEvent.RuntimeOnly(progressPayload.Payload{
		PackageKey:   trimmedKey,
		Stage:        "failed",
		Status:       status,
		Percent:      progresscalc.Clamp(progress),
		Message:      detail,
		State:        string(installConstant.StateFailed),
		ErrorMessage: detail,
	})
}

// CleanupFailed 在安装失败后执行会话清理并返回原错误。
// 职责：把普通失败和取消失败映射为对应状态，串联清理错误并同步更新内存快照与终态事件。
// 使用：安装主流程、冲突终止和 artifact 处理阶段捕获错误后调用。
// 边界：清理失败时仍确保推送仅运行时失败快照并返回包装错误；清理成功时保留原始错误供上层判断。
func CleanupFailed(packageKey string, err error) error {
	status := "安装失败"
	if v2InstallError.IsCancelled(err) {
		status = "安装已取消"
	}
	errorMessage := status
	if err != nil && strings.TrimSpace(err.Error()) != "" {
		errorMessage = err.Error()
	}
	if cleanupErr := cleanupInterruptedWithMessage(packageKey, status, errorMessage); cleanupErr != nil {
		return fmt.Errorf("%w；清理失败：%v", err, cleanupErr)
	}
	return err
}

// CheckCancelled 检查取消并在取消时触发会话清理。
// 职责：把取消检查和失败清理绑定，避免后续步骤继续写文件。
// 使用：安装主流程在每个长耗时阶段之间调用。
// 边界：未取消时返回 nil；取消时返回清理后的错误链。
func CheckCancelled(ctx context.Context, packageKey string) error {
	if err := cancel.Check(ctx); err != nil {
		return CleanupFailed(packageKey, err)
	}
	return nil
}
