package snapshot

// 文件职责：维护 V2 安装进度的进程内快照缓存和快照查询回退。
// 使用：event.Emit、event.RuntimeOnly 写入缓存，服务层 ListInstallProgressSnapshots 读取恢复页面临时状态。
// 边界：内存缓存只在当前进程有效；应用重启后的权威状态来自数据库 installed package 记录。

import (
	"sort"
	"strings"
	"sync"
	"time"

	installConstant "DysonSphereBox/constant/modDependence/install"
	"DysonSphereBox/helper/modDependence/installer/contract"
	"DysonSphereBox/helper/modDependence/installer/v2/progress/payload"
	v2Query "DysonSphereBox/helper/modDependence/installer/v2/query"
)

// store 职责：保存当前进程内最后一次安装进度快照。
// 使用：List 在合并持久化快照与运行时快照时读取，页面刷新后恢复运行时状态。
// 边界：仅进程内有效，应用重启后以数据库 installed package 记录为准。
var store = struct {
	sync.RWMutex
	// items 职责：按 packageKey 保存最后一次运行时进度快照；使用：Store 写入、Remove/Clear 清理、List 合并读取；边界：应用重启后丢失。
	items map[string]contract.InstallProgressSnapshot
}{
	items: make(map[string]contract.InstallProgressSnapshot),
}

// activeOps 职责：记录当前进程内正在执行安装、更新或卸载的 packageKey 引用计数。
// 使用：cancel.Register 与卸载入口通过 BeginActive 登记，退出时释放；List 据此过滤已退出却残留的 running 快照。
// 边界：仅当前进程内存有效，不持久化到数据库；同一 packageKey 允许重入计数，归零后视为无活跃任务。
var activeOps = struct {
	sync.RWMutex
	// counts 职责：按规范化 packageKey 维护当前活跃任务计数；使用：BeginActive 递增、释放函数递减、IsActive 查询；边界：不跨进程共享。
	counts map[string]int
}{
	counts: make(map[string]int),
}

// BeginActive 登记指定 packageKey 在当前进程内进入活跃操作状态。
// 职责：为安装、更新和卸载协程建立进程内活跃标记，避免运行期快照被误判为孤立记录。
// 使用：cancel.Register 和卸载入口在开始阶段调用，并在退出前通过 defer 调用返回的释放函数。
// 边界：返回的释放函数幂等，多次调用只递减一次；空 key 返回空操作函数。
func BeginActive(packageKey string) func() {
	key := strings.TrimSpace(packageKey)
	if key == "" {
		return func() {}
	}
	activeOps.Lock()
	activeOps.counts[key]++
	activeOps.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			activeOps.Lock()
			if count := activeOps.counts[key]; count <= 1 {
				delete(activeOps.counts, key)
			} else {
				activeOps.counts[key] = count - 1
			}
			activeOps.Unlock()
		})
	}
}

// IsActive 判断指定 packageKey 当前进程内是否仍有活跃的安装或卸载操作。
// 职责：为快照查询和取消超时回调提供当前进程内任务存活事实。
// 使用：List 识别孤立 running 快照，cancel 超时回调二次校验任务是否已结束。
// 边界：只反映当前进程内存状态，不查询数据库或磁盘文件。
func IsActive(packageKey string) bool {
	key := strings.TrimSpace(packageKey)
	if key == "" {
		return false
	}
	activeOps.RLock()
	active := activeOps.counts[key] > 0
	activeOps.RUnlock()
	return active
}

// List 返回本地表与当前进程内仍需前端展示的安装进度快照。
// 职责：合并数据库持久化快照与内存 RuntimeOnly 运行时快照，按 packageKey 去重并降级无活跃任务的残留 running 记录。
// 使用：前端重新进入 Mod 页或资源页恢复安装、卸载、失败或冲突卡片状态时调用。
// 边界：只返回 running、failed 与 conflict；当前进程无活跃任务支撑的 running 快照不会原样返回，避免卡片永久卡死且无法取消。
// 逻辑流：1. 读取数据库持久化快照 => 2. 合并内存快照并允许较新终态覆盖旧持久化项 => 3. 过滤或降级无活跃任务的残留 running 项 => 4. 按更新时间倒序返回。
func List() ([]contract.InstallProgressSnapshot, error) {
	persistedSnapshots, err := v2Query.ListPackageInstallProgressSnapshots()
	byKey := make(map[string]contract.InstallProgressSnapshot, len(persistedSnapshots))
	if err == nil {
		for _, item := range persistedSnapshots {
			if !isRestorableState(item.State) {
				continue
			}
			byKey[item.PackageKey] = item
		}
	}

	store.RLock()
	for key, item := range store.items {
		existing, exists := byKey[key]
		if !isRestorableState(item.State) {
			if exists && !item.UpdatedAt.Before(existing.UpdatedAt) {
				delete(byKey, key)
			}
			continue
		}
		if !exists || !item.UpdatedAt.Before(existing.UpdatedAt) {
			byKey[key] = item
		}
	}
	store.RUnlock()

	snapshots := make([]contract.InstallProgressSnapshot, 0, len(byKey))
	for key, item := range byKey {
		if item.State == string(installConstant.StateRunning) && !IsActive(key) {
			if item.Stage == "uninstall" {
				continue
			}
			item = downgradeStaleRunningSnapshot(item)
		}
		snapshots = append(snapshots, item)
	}
	sort.Slice(snapshots, func(i, j int) bool {
		return snapshots[i].UpdatedAt.After(snapshots[j].UpdatedAt)
	})
	return snapshots, err
}

// downgradeStaleRunningSnapshot 将当前进程已无活跃任务的残留 running 快照降级为 failed。
// 职责：避免清理失败、启动恢复失败或异常退出遗留的 running 记录让前端展示无法取消的假更新状态。
// 使用：List 检测到非卸载 running 快照对应 packageKey 不在活跃任务集合中时调用。
// 边界：只转换返回的快照副本，不改写数据库表或清理标志，保留后续重试清理所需证据。
func downgradeStaleRunningSnapshot(item contract.InstallProgressSnapshot) contract.InstallProgressSnapshot {
	errorMessage := strings.TrimSpace(item.ErrorMessage)
	if errorMessage == "" {
		errorMessage = "未检测到正在运行的安装任务，请检查游戏是否占用文件后重试"
	}
	item.State = string(installConstant.StateFailed)
	item.Stage = "failed"
	item.Status = "安装已中断"
	item.BytesPerSecond = 0
	item.ErrorMessage = errorMessage
	item.Message = errorMessage
	return item
}

// Store 保存当前进程内的最后一次安装进度快照。
// 职责：把运行时事件载荷转换为前端可查询的 InstallProgressSnapshot。
// 使用：event.Emit、event.RuntimeOnly 和中断恢复流程调用。
// 边界：只写内存 map，不持久化到 SQLite；应用重启后会丢失。
func Store(data payload.Payload) {
	store.Lock()
	defer store.Unlock()

	store.items[data.PackageKey] = contract.InstallProgressSnapshot{
		PackageKey:     data.PackageKey,
		Stage:          data.Stage,
		Status:         data.Status,
		Percent:        data.Percent,
		Current:        data.Current,
		Total:          data.Total,
		BytesPerSecond: data.BytesPerSecond,
		Message:        data.Message,
		State:          data.State,
		ErrorMessage:   data.ErrorMessage,
		Conflict:       data.Conflict,
		UpdatedAt:      time.Now(),
	}
}

// Remove 移除指定包在进程内的运行时进度快照。
// 职责：清理已恢复旧包或已终止会话的内存快照，避免 List 返回陈旧的 running 状态。
// 使用：会话失败清理恢复旧包后调用。
// 边界：只影响当前进程内存缓存，不修改数据库表。
func Remove(packageKey string) {
	packageKey = strings.TrimSpace(packageKey)
	if packageKey == "" {
		return
	}
	store.Lock()
	delete(store.items, packageKey)
	store.Unlock()
}

// Clear 清空当前进程内保存的全部安装进度快照。
// 职责：在 BepInEx 整体卸载并重置安装记录后同步释放残留的内存快照。
// 使用：BepInExService.Uninstall 完成安装表清理后调用。
// 边界：只清空内存 map，不修改数据库记录，不推送前端事件。
func Clear() {
	store.Lock()
	store.items = make(map[string]contract.InstallProgressSnapshot)
	store.Unlock()
}

// isRestorableState 判断快照状态是否需要返回给前端用于进度恢复。
// 职责：过滤掉 installed、uninstalled 等无需作为临时进度卡片恢复的终态。
// 使用：List 合并数据库快照与内存快照时调用。
// 边界：只判断已知可恢复状态常量，不校验状态迁移合法性。
func isRestorableState(state string) bool {
	return state == string(installConstant.StateRunning) ||
		state == string(installConstant.StateFailed) ||
		state == string(installConstant.StateConflict)
}
