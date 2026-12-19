//go:build windows

package deeplink

// 文件职责：在应用进入 Wails 初始化和诊断会话前，向已运行的单实例主进程转发启动参数。
// 使用：由 main 函数入口优先调用，兼容开发态（dev 构建标签）与生产态的 dsbox:// 协议唤醒。
// 边界：只复用 Wails v2 单实例消息窗口契约发送 WM_COPYDATA，不创建互斥锁，也不替代主进程的单实例监听。

import (
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"unsafe"

	"github.com/wailsapp/wails/v2/pkg/options"
	"golang.org/x/sys/windows"
)

const (
	// hwndMessage 与 Win32 HWND_MESSAGE (-3) 一致，用于定位 Wails 单实例消息窗口。
	hwndMessage = ^uintptr(2)
	// wmCopyData 是 Win32 WM_COPYDATA 消息编号。
	wmCopyData = 0x004A
	// wmCopyDataSingleInstanceData 与 Wails v2 single_instance.go 中的消息标识一致。
	wmCopyDataSingleInstanceData = 1542
	// smtoNormal 与 smtoAbortIfHung 组合确保主窗口无响应时不会永久阻塞二次启动进程。
	smtoNormal      = 0x0000
	smtoAbortIfHung = 0x0002
	// forwardTimeoutMs 限制向主实例投递 WM_COPYDATA 的最长等待时长。
	forwardTimeoutMs = 3000
)

type copyDataStruct struct {
	dwData uintptr
	cbData uint32
	lpData uintptr
}

var (
	user32DLL                    = windows.NewLazySystemDLL("user32.dll")
	procFindWindowExW            = user32DLL.NewProc("FindWindowExW")
	procFindWindowW              = user32DLL.NewProc("FindWindowW")
	procGetWindowThreadProcessID = user32DLL.NewProc("GetWindowThreadProcessId")
	procAllowSetForegroundWindow = user32DLL.NewProc("AllowSetForegroundWindow")
	procSendMessageTimeoutW      = user32DLL.NewProc("SendMessageTimeoutW")
)

// ForwardToRunningInstance 检测并向已运行的单实例主进程转发命令行参数，同时移交前台激活权限。
// 使用：main 入口在初始化日志与调用 wails.Run 之前调用；返回 true 表示已完成转发，当前进程应立即正常退出。
// 边界：未找到运行中的其他实例或投递失败时返回 false，由常规启动流程继续处理。
func ForwardToRunningInstance(uniqueID string, args []string) bool {
	uniqueID = strings.TrimSpace(uniqueID)
	if uniqueID == "" {
		return false
	}

	hwnd := findSingleInstanceWindow(uniqueID)
	if hwnd == 0 {
		return false
	}

	var targetPID uint32
	_, _, _ = procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&targetPID)))
	if targetPID == 0 || targetPID == uint32(os.Getpid()) {
		return false
	}

	// 将浏览器触发协议时授予本进程的前台权限移交给主实例，避免 Windows 阻止主窗口置前。
	_, _, _ = procAllowSetForegroundWindow.Call(uintptr(targetPID))

	wd, err := os.Getwd()
	if err != nil {
		wd = ""
	}
	payload := options.SecondInstanceData{
		Args:             args,
		WorkingDirectory: wd,
	}
	serialized, err := json.Marshal(payload)
	if err != nil {
		return false
	}
	utf16Payload, err := windows.UTF16FromString(string(serialized))
	if err != nil || len(utf16Payload) == 0 {
		return false
	}

	copyData := copyDataStruct{
		dwData: wmCopyDataSingleInstanceData,
		cbData: uint32(len(utf16Payload) * 2),
		lpData: uintptr(unsafe.Pointer(&utf16Payload[0])),
	}
	var result uintptr
	ret, _, _ := procSendMessageTimeoutW.Call(
		hwnd,
		wmCopyData,
		0,
		uintptr(unsafe.Pointer(&copyData)),
		smtoNormal|smtoAbortIfHung,
		forwardTimeoutMs,
		uintptr(unsafe.Pointer(&result)),
	)
	runtime.KeepAlive(utf16Payload)
	runtime.KeepAlive(&copyData)
	return ret != 0
}

func findSingleInstanceWindow(uniqueID string) uintptr {
	id := "wails-app-" + uniqueID
	classPtr, err := windows.UTF16PtrFromString(id + "-sic")
	if err != nil {
		return 0
	}
	windowPtr, err := windows.UTF16PtrFromString(id + "-siw")
	if err != nil {
		return 0
	}

	hwnd, _, _ := procFindWindowExW.Call(
		hwndMessage,
		0,
		uintptr(unsafe.Pointer(classPtr)),
		uintptr(unsafe.Pointer(windowPtr)),
	)
	if hwnd == 0 {
		hwnd, _, _ = procFindWindowW.Call(
			uintptr(unsafe.Pointer(classPtr)),
			uintptr(unsafe.Pointer(windowPtr)),
		)
	}
	runtime.KeepAlive(classPtr)
	runtime.KeepAlive(windowPtr)
	return hwnd
}
