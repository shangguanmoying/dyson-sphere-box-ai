//go:build !dev && !bindings

package main

// 文件职责：在生产构建和常规 Go 编译时嵌入前端构建产物目录。
// 使用：由 main.go 构造 Wails AssetServer 配置时直接读取 assets 变量。
// 边界：仅用于非 dev、非 bindings 构建；不修改内嵌静态资源内容，开发态由 assets_dev.go 提供占位实现。

import "embed"

// assets 是打包进桌面程序的前端构建产物。
// 职责：提供生产模式 Wails asset server 读取的嵌入式前端静态资源。
// 使用：main 函数构造 assetserver.Options 时传入。
// 边界：由 Wails asset server 只读访问，不在运行时修改；要求构建前已生成 frontend/dist。
//
//go:embed all:frontend/dist
var assets embed.FS

// devWebviewUserDataPath 返回生产构建使用的 WebView2 用户数据目录配置。
// 职责：保持生产环境为空字符串，沿用 Wails 默认应用数据目录。
// 使用：main.go 构造 windows.Options 时调用。
// 边界：生产构建不读取开发期环境变量，不改变用户已有登录与缓存位置。
func devWebviewUserDataPath() string {
	return ""
}

// devSingleInstanceSuffix 职责：为常规桌面构建保留稳定的单实例标识。
// 使用：桌面启动与深链注册流程共用；边界：生产构建始终返回空后缀。
func devSingleInstanceSuffix() string {
	return ""
}
