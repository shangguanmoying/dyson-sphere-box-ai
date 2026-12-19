//go:build !windows

package deeplink

// 文件职责：为其他平台保留桌面启动入口；边界：这些平台无 Windows 注册表操作。

// RegisterWindowsProtocol 在非 Windows 平台直接返回。
func RegisterWindowsProtocol(string) error { return nil }
