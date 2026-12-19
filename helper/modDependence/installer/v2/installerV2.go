package v2

// 文件职责：提供 V2 远端 Mod 包安装主入口。
// 使用：由 service/modDependence 的 InstallerService 发起普通安装或冲突继续后的安装流程时调用。
// 边界：只负责校验入口参数、注册取消句柄并串联安装阶段；准备、artifact 队列和完成记录由同包独立文件维护。

import (
	modDependenceResponse "DysonSphereBox/apiDefinition/modDependence"
	"DysonSphereBox/helper/modDependence/installer/contract"
	"DysonSphereBox/helper/modDependence/installer/v2/cancel"
	"DysonSphereBox/helper/modDependence/installer/v2/operationguard"
	cleanupEntry "DysonSphereBox/helper/modDependence/installer/v2/sessioncleanup/entry"
	"context"
	"fmt"
	"strings"
)

// InstallRemoteModPackage 安装统一来源 Mod 包。
// 职责：以默认重置会话模式启动 V2 远端包安装。
// 使用：支持 Thunderstore 与手动导入来源；Thunderstore 会先递归安装依赖。
// 边界：所有写入文件都会记录清单，便于卸载时精确清理 patchers、plugins 与 config。
func InstallRemoteModPackage(pack modDependenceResponse.RemoteModPackageDTO) (*contract.PackageInstallResult, error) {
	return InstallRemoteModPackageWithOptions(pack, contract.InstallRemotePackageOptions{ResetSession: true})
}

// InstallRemoteModPackageWithOptions 带用户冲突决策安装统一来源 Mod 包。
// 职责：编排 BepInEx 准备、依赖解析、artifact 下载/解压/复制、记录持久化和失败清理。
// 使用：首次安装不传决策；用户处理冲突后传入具体文件的覆盖、跳过或失败选择继续安装。
// 边界：遇到冲突时保存 manifest 并返回可恢复错误；取消或失败时按会话清理已写文件。
// 逻辑流：1. 获取目录写入锁 => 2. 注册取消句柄并初始化会话 => 3. 准备 BepInEx 和缓存目录 => 4. 解析主包与依赖 artifact => 5. 逐个处理文件并保存完成状态。
func InstallRemoteModPackageWithOptions(pack modDependenceResponse.RemoteModPackageDTO, options contract.InstallRemotePackageOptions) (*contract.PackageInstallResult, error) {
	release, err := operationguard.Acquire()
	if err != nil {
		return nil, err
	}
	defer release()
	return installRemoteModPackageWithOptions(pack, options)
}

// InstallResolvedRemoteModPackageWithOptions 在持有写入锁和取消句柄的前提下先解析目标包再执行安装。
// 职责：让更新流程在索引解析与旧会话清理阶段即可响应前端取消，避免请求刚发出时取消报错“当前没有正在安装的整合包”。
// 使用：InstallerService.UpdateRemotePackage 传入目标 key 与可取消的 resolve 回调时调用。
// 边界：resolve 返回的目标 key 必须与 targetPackageKey 一致；取消或解析失败时不写入安装记录。
// 逻辑流：1. 校验目标 key 并获取目录写入锁 => 2. 提前注册取消句柄 => 3. 调用 resolve 解析目标 DTO => 4. 校验目标 key 并复用主安装流程。
func InstallResolvedRemoteModPackageWithOptions(targetPackageKey string, options contract.InstallRemotePackageOptions, resolve func(ctx context.Context) (*modDependenceResponse.RemoteModPackageDTO, error)) (*modDependenceResponse.RemoteModPackageDTO, *contract.PackageInstallResult, error) {
	targetPackageKey = strings.TrimSpace(targetPackageKey)
	if targetPackageKey == "" {
		return nil, nil, fmt.Errorf("package key is required")
	}
	if resolve == nil {
		return nil, nil, fmt.Errorf("package resolver is required")
	}
	release, err := operationguard.Acquire()
	if err != nil {
		return nil, nil, err
	}
	defer release()

	installCtx, unregisterInstallCancellation := cancel.Register(targetPackageKey)
	defer unregisterInstallCancellation()

	remote, err := resolve(installCtx)
	if err != nil {
		if cancelled := cancel.Check(installCtx); cancelled != nil {
			return nil, nil, cancelled
		}
		return nil, nil, err
	}
	if remote == nil || strings.TrimSpace(remote.Key) == "" {
		return nil, nil, fmt.Errorf("resolved package is empty")
	}
	if strings.TrimSpace(remote.Key) != targetPackageKey {
		return nil, nil, fmt.Errorf("解析到的目标包 key 与请求不一致：%s != %s", remote.Key, targetPackageKey)
	}
	result, err := installRemoteModPackageWithOptionsAndContext(installCtx, *remote, options)
	return remote, result, err
}

// installRemoteModPackageWithOptions 执行已持有目录写入权限的安装。
// 职责：校验包 key、注册取消句柄并委托带上下文的主安装实现；使用：普通安装入口获取 operationguard 后调用；边界：不得脱离锁调用。
func installRemoteModPackageWithOptions(pack modDependenceResponse.RemoteModPackageDTO, options contract.InstallRemotePackageOptions) (*contract.PackageInstallResult, error) {
	if strings.TrimSpace(pack.Key) == "" {
		return nil, fmt.Errorf("package key is required")
	}
	installCtx, unregisterInstallCancellation := cancel.Register(pack.Key)
	defer unregisterInstallCancellation()
	return installRemoteModPackageWithOptionsAndContext(installCtx, pack, options)
}

// installRemoteModPackageWithOptionsAndContext 使用既定取消上下文执行已持有目录写入权限的安装。
// 职责：供普通安装、更新安装与冲突继续共享完整安装阶段，确保旧会话恢复与准备阶段全程可取消。
// 使用：由 installRemoteModPackageWithOptions、InstallResolvedRemoteModPackageWithOptions 和 ContinueRemoteModPackageInstall 调用。
// 边界：调用方必须已持有 operationguard 并注册与 pack.Key 对应的 cancel 上下文。
func installRemoteModPackageWithOptionsAndContext(installCtx context.Context, pack modDependenceResponse.RemoteModPackageDTO, options contract.InstallRemotePackageOptions) (*contract.PackageInstallResult, error) {
	if strings.TrimSpace(pack.Key) == "" {
		return nil, fmt.Errorf("package key is required")
	}
	if err := cancel.Check(installCtx); err != nil {
		if !options.ResetSession {
			return nil, cleanupEntry.CleanupFailed(pack.Key, err)
		}
		return nil, err
	}
	if options.ResetSession {
		if !options.ForceRootReinstall {
			if result, err := reuseInstalledRoot(pack); result != nil || err != nil {
				return result, err
			}
		}
		// 重试必须先完成旧会话恢复，不能重置掉仍需恢复的备份证据。
		if err := cleanupEntry.CleanupInterrupted(pack.Key, "重新安装前恢复旧会话"); err != nil {
			return nil, err
		}
		if err := cancel.Check(installCtx); err != nil {
			return nil, err
		}
	}

	preparation, err := prepareRemotePackageInstall(installCtx, pack, options)
	if err != nil {
		return nil, cleanupEntry.CleanupFailed(pack.Key, err)
	}

	results, err := installRemoteArtifacts(installCtx, pack, options, preparation)
	if err != nil {
		return nil, err
	}

	return completeRemotePackageInstall(installCtx, pack, preparation, results)
}
