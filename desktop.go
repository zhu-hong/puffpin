package main

import (
	"embed"
	"net/http"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"local/unfurl/internal/platform/appmenu"
	"local/unfurl/internal/platform/devtools"
	"local/unfurl/internal/platform/tray"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/trayicon.png
var trayIcon []byte

// macOS 使用单色模板图标，由系统适配菜单栏的明暗背景。
//
//go:embed build/trayicon-template.png
var trayTemplateIcon []byte

func newDesktop(web http.Handler) *application.App {
	app := application.New(application.Options{
		Name:        "Unfurl",
		Description: "桌面小工具集",
		Assets: application.AssetOptions{
			Handler: web,
		},
		Mac: application.MacOptions{
			// 普通应用：出现在 Dock、Cmd+Tab 和系统菜单栏里，托盘是第二个入口。
			ActivationPolicy: application.ActivationPolicyRegular,
			// 关闭窗口只隐藏，进程继续驻留托盘。
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
	})

	mainWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Unfurl",
		Width:     1000,
		Height:    618,
		MinWidth:  375,
		MinHeight: 667,
		// Windows 去掉系统标题栏，拖拽区和最小化/最大化/关闭按钮由前端标题栏
		// 提供；macOS 继续用 HiddenInset 的交通灯，不需要整窗无边框。
		Frameless: runtime.GOOS == "windows",
		Mac: application.MacWindow{
			// 标准 NSWindow：点击窗口会激活应用，交通灯和菜单栏都按普通应用走。
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(6, 7, 15),
		URL:              "/",
	})

	// 尽早打开 WebKit 的 inspector 开关。非 macOS，以及未带 devtools 标签的
	// 生产构建是空实现。
	devtools.Enable()

	// 注册 macOS 系统菜单栏。非 macOS 或 server 构建是空实现；Windows 没有全局菜单。
	appmenu.Setup(app)

	tray.Setup(app, mainWindow, trayIcon, trayTemplateIcon)
	return app
}
