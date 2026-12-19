package main

// 文件职责：登记 Wails 暴露的应用根对象与业务服务。
// 使用：桌面和绑定生成入口共用此清单，开发脚本将 enter.go 纳入绑定指纹。
// 边界：只聚合绑定对象，运行时依赖由桌面入口初始化。

import "DysonSphereBox/service"

// bindings 职责：聚合 App 与业务服务，维持桌面端和绑定生成使用同一份绑定清单。
// 使用：由两种 Wails 入口填充 Bind；边界：此处仅登记对象，不初始化运行时或数据库。
func (a *App) bindings() []interface{} {
	return append([]interface{}{a}, service.RegisterServices()...)
}
