//go:build !bindings

package main

// 文件职责：维护 Wails 应用启动与服务绑定入口。
// 使用：由桌面应用启动流程调用，用于初始化后端并运行前端宿主。
// 边界：不实现具体业务流程，不定义数据库模型或前端组件。

import (
	"DysonSphereBox/constant/logging"
	systemConstant "DysonSphereBox/constant/system"
	"DysonSphereBox/core"
	"DysonSphereBox/core/diagnostics"
	forumHelper "DysonSphereBox/helper/forum"
	"DysonSphereBox/helper/system/deeplink"
	"DysonSphereBox/service"
	"fmt"
	"log"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

// main 启动 Wails 桌面应用。
// 职责：创建 App、聚合业务服务绑定并交给 Wails 运行桌面宿主。
// 使用：由 Go 程序入口自动调用。
// 边界：不执行业务初始化；数据库和恢复任务由 App.startup 生命周期处理。
func main() {
	singleInstanceID := systemConstant.SingleInstanceID + devSingleInstanceSuffix()
	// 若主实例已在运行，优先移交前台激活权限并转发 dsbox:// 等启动参数后退出；
	// 避免开发态（dev 构建标签）在进入 SingleInstanceLock 前因缺少 devserver 环境变量提前失败，
	// 同时避免二次唤醒过程残留未结束的诊断会话标记。
	if deeplink.ForwardToRunningInstance(singleInstanceID, os.Args[1:]) {
		return
	}
	if err := diagnostics.Initialize(core.Version); err != nil {
		fmt.Println("初始化日志失败:", err)
	}
	defer diagnostics.Default.Close()
	defer diagnostics.CapturePanic("backend.main")
	diagnostics.Default.BeginSession()
	log.SetOutput(diagnostics.StandardWriter{})
	app := NewApp()
	service.ServiceGroupApp.SystemServiceGroup.ConfigurationService.DatabaseReady = app.databaseReady
	service.ServiceGroupApp.SystemServiceGroup.AccountService.DatabaseReady = app.databaseReady
	service.ServiceGroupApp.SystemServiceGroup.TutorialService.DatabaseReady = app.databaseReady

	err := wails.Run(&options.App{
		Logger:    diagnostics.RuntimeLogger{},
		Title:     "戴森球盒子",
		Width:     1024,
		Height:    768,
		MinWidth:  1024,
		MinHeight: 768,
		Frameless: true,
		AssetServer: &assetserver.Options{
			Assets:     assets,
			Middleware: forumHelper.MediaProxyMiddleware,
		},
		Windows: &windows.Options{
			WebviewUserDataPath:  devWebviewUserDataPath(),
			IsZoomControlEnabled: false,
			ZoomFactor:           1,
			DisablePinchZoom:     true,
		},
		// Wails 2.12 在创建控制器前处理 DisableWebViewDrop，会触发空指针；
		// 保留文件拖入桥接，拖入文件或链接的默认导航由前端入口阻止。
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop: true,
		},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               singleInstanceID,
			OnSecondInstanceLaunch: app.onSecondInstanceLaunch,
		},
		OnStartup:     app.startup,
		OnShutdown:    app.shutdown,
		OnBeforeClose: app.beforeClose,
		Bind:          app.bindings(),
	})

	if err != nil {
		diagnostics.Default.Record(logging.Entry{Action: "启动桌面宿主失败", Level: logging.Fatal, Source: "backend.main", Reason: "Wails Run 返回错误", Namespace: "system.lifecycle.hostFailed", Handler: logging.System, Data: map[string]interface{}{"error": diagnostics.ErrorData(err), "result": "failed"}})
	}
}
