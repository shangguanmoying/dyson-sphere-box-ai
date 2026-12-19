package system

// 文件职责：提供「星纪」主分支提交记录读取与在线同步的 Wails 服务。
// 使用：由 system.ServiceGroup 注册给前端，供「星纪」页双层机制读取本地缓存与刷新远端记录。
// 边界：注册时不发起网络请求或读写文件；串行保护并发同步调用。

import (
	"context"
	"sync"

	"DysonSphereBox/helper/system/chronicle"
)

// ChronicleService 暴露「星纪」主分支记录的缓存读取与远端同步能力。
// 职责：封装主分支拉取与本地持久化缓存逻辑，向前端提供稳定的 Wails 绑定方法。
// 使用：由系统服务组注册一次，前端组合式函数 useAboutChronicle 调用。
// 边界：不持有页面状态，不修改应用设置数据库。
type ChronicleService struct {
	// mu 职责：串行化同步请求；使用：SyncChronicle 持锁执行；边界：只保护同步调用。
	mu sync.Mutex
}

// GetCachedChronicle 读取本地已落盘的最近一次主分支同步快照。
// 职责：为前端提供零网络开销的本地同步缓存读取。
// 使用：星纪页挂载时优先读取，与打包内嵌快照比较取最新。
// 边界：不存在缓存时返回 (nil, nil)。
func (service *ChronicleService) GetCachedChronicle() (*chronicle.Snapshot, error) {
	return chronicle.GetCached()
}

// SyncChronicle 从配置的主分支同步最新提交与标签记录。
// 职责：在线拉取主分支记录并更新本地缓存，开发态支持读取本地 Git 引用。
// 使用：星纪页后台自动刷新（force=false）或用户手动点击同步按钮（force=true）时调用。
// 边界：网络不可达或限流时不抛硬错误，而是通过 SyncResult.Message 提示并降级保留缓存/内嵌快照。
func (service *ChronicleService) SyncChronicle(force bool) (*chronicle.SyncResult, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	return chronicle.Sync(context.Background(), force)
}
