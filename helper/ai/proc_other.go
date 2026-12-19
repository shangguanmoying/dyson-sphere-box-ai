//go:build !windows

package ai

import "os/exec"

// hideCommandWindow 职责：非 Windows 平台无需隐藏窗口；使用：保持跨平台编译。
func hideCommandWindow(_ *exec.Cmd) {}
