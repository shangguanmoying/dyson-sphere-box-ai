//go:build !windows

package deeplink

// 文件职责：为非 Windows 平台提供单实例启动前转发的空实现占位。
// 使用：由 main 函数入口统一调用；边界：非 Windows 平台由 Wails SingleInstanceLock 自行处理。

// ForwardToRunningInstance 在非 Windows 平台直接返回 false，不拦截常规启动流程。
func ForwardToRunningInstance(string, []string) bool { return false }
