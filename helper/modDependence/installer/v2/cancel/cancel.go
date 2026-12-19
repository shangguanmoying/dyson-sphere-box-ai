package cancel

// 文件职责：维护 V2 远端安装任务的进程内取消注册表与取消检查。
// 使用：安装主流程在开始时调用 Register，下载、解压、复制等长耗时步骤调用 Check，服务取消入口调用 Cancel。
// 边界：只管理当前进程内的 context 与 done 信号，不持久化数据库状态，也不发送 Wails 进度事件。

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	installConstant "DysonSphereBox/constant/modDependence/install"
	"DysonSphereBox/helper/modDependence/fileops"
	progressEvent "DysonSphereBox/helper/modDependence/installer/v2/progress/event"
	progressPayload "DysonSphereBox/helper/modDependence/installer/v2/progress/payload"
	progressSnapshot "DysonSphereBox/helper/modDependence/installer/v2/progress/snapshot"
)

// store 职责：保存当前进程内可取消安装任务的上下文。
// 使用：Register 写入，Cancel 根据 packageKey 读取并触发取消。
// 边界：不跨进程持久化；应用重启后的 running 记录由恢复流程处理。
var store = struct {
	sync.Mutex
	// items 职责：按 packageKey 保存当前进程内注册的安装任务；使用：Register 写入、Cancel 查询和 cleanup 删除；边界：不跨进程持久化。
	items map[string]registration
}{
	items: make(map[string]registration),
}

// registration 表示一个可取消安装任务的运行时句柄。
// 职责：聚合 context、取消函数和任务结束信号。
// 使用：安装开始时注册，取消或完成时释放。
// 边界：只在当前进程有效，不写入数据库或前端契约。
type registration struct {
	// ctx 职责：承载安装任务取消信号；使用：下载、复制等长耗时步骤检查；边界：不得跨任务复用。
	ctx context.Context
	// cancel 职责：触发安装任务取消；使用：Cancel 调用；边界：可多次调用但只生效一次。
	cancel context.CancelFunc
	// done 职责：通知安装任务已完成退出；使用：取消接口等待后台释放资源；边界：由安装任务结束时关闭。
	done chan struct{}
}

// Register 注册当前安装任务的取消句柄。
// 职责：为 packageKey 创建 context、cancel 函数、活跃操作标记和完成信号，并替换同包旧任务句柄。
// 使用：远端包安装或更新开始时调用，返回的 cleanup 必须在任务退出时执行。
// 边界：同一 packageKey 的旧任务会先被取消；释放函数幂等，退出时先注销活跃标记再关闭 done。
func Register(packageKey string) (context.Context, func()) {
	key := strings.TrimSpace(packageKey)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	releaseActive := progressSnapshot.BeginActive(key)
	store.Lock()
	if previous, ok := store.items[key]; ok {
		previous.cancel()
	}
	store.items[key] = registration{ctx: ctx, cancel: cancel, done: done}
	store.Unlock()

	var once sync.Once
	return ctx, func() {
		once.Do(func() {
			store.Lock()
			if current, ok := store.items[key]; ok && current.ctx == ctx {
				delete(store.items, key)
			}
			store.Unlock()
			releaseActive()
			close(done)
		})
	}
}

// IsActive 判断指定 packageKey 在当前进程内是否注册了可取消的安装任务。
// 职责：提供当前进程内安装取消注册表的只读存活查询。
// 使用：测试或上层排错需要核对安装任务是否仍处于取消注册表时调用。
// 边界：只反映当前进程内存注册状态，不包含卸载任务。
func IsActive(packageKey string) bool {
	key := strings.TrimSpace(packageKey)
	if key == "" {
		return false
	}
	store.Lock()
	_, ok := store.items[key]
	store.Unlock()
	return ok
}

// Check 检查安装上下文是否已经取消。
// 职责：把 context 取消统一转换成 fileops.ErrInstallCancelled。
// 使用：下载、复制、解压规划等长耗时步骤之间调用。
// 边界：ctx 为空时视为不可取消并返回 nil。
func Check(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	if ctx.Err() != nil {
		return fileops.ErrInstallCancelled
	}
	return nil
}

// Cancel 取消当前进程内注册的安装任务并等待其释放资源。
// 职责：根据 packageKey 触发 cancel，并等待安装协程执行 cleanup。
// 使用：服务层取消安装入口调用；timeoutCallback 可用于在超时时推送运行时进度。
// 边界：只能取消当前进程内仍注册的任务；超时前会二次核对 done 与活跃状态，避免在任务刚结束时误发清理中事件。
// 逻辑流：1. 规范化并查询当前任务句柄 => 2. 调用 cancel => 3. 等待 done 关闭 => 4. 超时且确认仍活跃时执行回调并返回。
func Cancel(packageKey string, timeoutCallback func(error)) error {
	key := strings.TrimSpace(packageKey)
	store.Lock()
	item, ok := store.items[key]
	store.Unlock()
	if !ok {
		return fmt.Errorf("当前没有正在安装的整合包")
	}

	item.cancel()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	select {
	case <-item.done:
	case <-timer.C:
		select {
		case <-item.done:
			return nil
		default:
		}
		if !progressSnapshot.IsActive(key) {
			return nil
		}
		err := fmt.Errorf("用户取消安装，后台清理仍在进行")
		if timeoutCallback != nil {
			timeoutCallback(err)
		}
	}
	return nil
}

// CancelRemotePackageInstall 取消当前进程内正在执行的 Mod 包安装。
// 职责：根据 packageKey 触发运行中安装任务的 cancel，并在后台清理超时时推送运行时进度。
// 使用：InstallerService.CancelRemotePackageInstall 在前端请求取消安装时调用。
// 边界：只能取消当前进程内仍注册的安装；应用重启后的遗留 running 由恢复流程处理。
// 逻辑流：1. 规范化 packageKey => 2. 调用 Cancel 触发取消并等待清理 => 3. 超时仍未退出时推送清理中进度并返回。
func CancelRemotePackageInstall(packageKey string) error {
	key := strings.TrimSpace(packageKey)
	return Cancel(key, func(err error) {
		progressEvent.RuntimeOnly(progressPayload.Payload{
			PackageKey:   key,
			Stage:        "cleanup",
			Status:       "正在清理取消安装",
			Percent:      99,
			Message:      err.Error(),
			State:        string(installConstant.StateRunning),
			ErrorMessage: err.Error(),
		})
	})
}
