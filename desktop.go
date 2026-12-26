package main

import (
	"embed"
	"net/http"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/wailsapp/wails/v3/pkg/events"

	"local/puffpin/internal/platform/appmenu"
	"local/puffpin/internal/platform/devtools"
	"local/puffpin/internal/platform/tray"
	"local/puffpin/internal/platform/windowtheme"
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
		Name:        "Puffpin",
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
		Title:     "Puffpin",
		Width:     1000,
		Height:    618,
		MinWidth:  375,
		MinHeight: 667,
		// Windows 去掉系统标题栏，拖拽区和最小化/最大化/关闭按钮由前端标题栏
		// 提供；macOS 继续用 HiddenInset 的交通灯，不需要整窗无边框。
		Frameless: runtime.GOOS == "windows",
		// 网页透明背景 + 窗口半透明：WebView 不铺自己的底色，页面可以用透明或
		// 半透明背景、backdrop-filter 自己控制玻璃效果。macOS 的 WebView 透明
		// 依赖 private_mac_apis 构建标签（见 build/darwin/Taskfile.yml）。
		BackgroundType: application.BackgroundTypeTranslucent,
		Windows: application.WindowsWindow{
			BackdropType: application.Acrylic,
		},
		Mac: application.MacWindow{
			// 标准 NSWindow：点击窗口会激活应用，交通灯和菜单栏都按普通应用走。
			InvisibleTitleBarHeight: 48,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(6, 7, 15),
		URL:              "/",
	})

	// 使用系统推荐的全窗口毛玻璃材质，让透明窗口的模糊更明显、通透。
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		windowtheme.ConfigureBackdrop(mainWindow)
	})

	// 原生窗口外观跟随前端主题，避免应用浅色而系统毛玻璃仍是深色时，
	// 内容区四周露出的背板发黑。
	app.Event.On("puffpin:theme:dark", func(*application.CustomEvent) {
		windowtheme.SetDark(mainWindow, true)
	})
	app.Event.On("puffpin:theme:light", func(*application.CustomEvent) {
		windowtheme.SetDark(mainWindow, false)
	})

	// 尽早打开 WebKit 的 inspector 开关。非 macOS，以及未带 devtools 标签的
	// 生产构建是空实现。
	devtools.Enable()

	// 注册 macOS 系统菜单栏。非 macOS 或 server 构建是空实现；Windows 没有全局菜单。
	appmenu.Setup(app)

	tray.Setup(app, mainWindow, trayIcon, trayTemplateIcon)
	return app
}
