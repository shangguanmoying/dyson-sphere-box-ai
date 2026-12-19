package deeplink

// 文件职责：维护 Windows 当前用户的 dsbox URI 注册项。
// 使用：应用启动后异步刷新；边界：不写系统级注册表，不启动外部进程。

import (
	"fmt"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// RegisterWindowsProtocol 将协议绑定到当前可执行文件；支持便携目录移动后重新注册。
// 边界：仅接受无引号的绝对路径，写入失败由上层记录诊断。
func RegisterWindowsProtocol(exePath string) error {
	if !filepath.IsAbs(exePath) || strings.ContainsRune(exePath, '"') {
		return fmt.Errorf("协议处理程序路径无效")
	}
	const root = `Software\Classes\dsbox`
	for _, entry := range []struct{ key, name, value string }{
		{root, "", "URL:DysonSphereBox Protocol"},
		{root, "URL Protocol", ""},
		{root + `\DefaultIcon`, "", `"` + exePath + `",0`},
		{root + `\shell\open\command`, "", protocolCommand(exePath)},
	} {
		key, _, err := registry.CreateKey(registry.CURRENT_USER, entry.key, registry.SET_VALUE)
		if err != nil {
			return fmt.Errorf("打开协议注册项 %s: %w", entry.key, err)
		}
		err = key.SetStringValue(entry.name, entry.value)
		key.Close()
		if err != nil {
			return fmt.Errorf("写入协议注册项 %s: %w", entry.key, err)
		}
	}
	return nil
}
