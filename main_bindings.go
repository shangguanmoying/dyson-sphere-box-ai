//go:build bindings

package main

// 文件职责：提供独立的 Wails 绑定生成入口。
// 使用：由 Wails CLI 或开发脚本以 bindings 标签编译和运行。
// 边界：只向 Wails 提供供反射的绑定对象，生成失败时返回非零状态码。

import (
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
)

// main 职责：生成 Go 和 TypeScript 桥接文件；使用：bindings 构建入口。
// 边界：直接运行 Wails 生成器，跳过桌面单实例转发和诊断会话初始化。
func main() {
	if err := wails.Run(&options.App{Bind: new(App).bindings()}); err != nil {
		log.Fatalf("生成 Wails 绑定失败：%v", err)
	}
}
