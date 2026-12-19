//go:build dev || bindings

package main

// 文件职责：在 wails dev 与 wails bindings 生成阶段提供轻量占位前端资源文件系统。
// 使用：替代全量嵌入 frontend/dist，避免开发编译、热重载与绑定生成反复打包大体积静态资源。
// 边界：仅用于 dev 与 bindings 构建标签；开发态前端资源由 Wails 反向代理到 Vite dev server 提供，不得用于生产发布。

import (
	"embed"
	"os"
	"strings"
)

// assets 是开发与绑定生成阶段的空嵌入式文件系统占位值。
// 职责：保持 AssetServer.Assets 非 nil 以通过 Wails 启动校验，随后由 Wails dev 宿主切换到 Vite dev server。
// 使用：main 函数构造 assetserver.Options 时传入。
// 边界：不包含任何构建产物；若人工禁用 Vite 开发服务器且未指定 -assetdir，将无法直接从该变量读取页面。
var assets embed.FS

// devWebviewUserDataPath 返回开发态可选的独立 WebView2 用户数据目录。
// 职责：在多 worktree 并行运行 wails dev 时隔离各自的 WebView2 浏览器进程，避免共享 %APPDATA%\DysonSphereBox-dev.exe 引发进程异常退出或资源锁定。
// 使用：main.go 构造 windows.Options 时调用；由 scripts/dev-launch.mjs 注入 DSBOX_WEBVIEW_DATA_DIR。
// 边界：环境变量为空时回退 Wails 默认路径；仅在 dev 与 bindings 构建标签下生效。
func devWebviewUserDataPath() string {
	return strings.TrimSpace(os.Getenv("DSBOX_WEBVIEW_DATA_DIR"))
}

// devSingleInstanceSuffix 职责：读取开发启动脚本按工作树分配的单实例标识后缀。
// 使用：桌面启动与深链注册流程共用；边界：未由脚本设置时沿用常规桌面实例标识。
func devSingleInstanceSuffix() string {
	return strings.TrimSpace(os.Getenv("DSBOX_DEV_INSTANCE_SUFFIX"))
}
