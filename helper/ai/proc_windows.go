//go:build windows

package ai

import (
	"os/exec"
	"syscall"
)

// hideCommandWindow 职责：Windows 下隐藏 llama-cli 子进程的控制台窗口；使用：GUI 应用内本地推理。
func hideCommandWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
