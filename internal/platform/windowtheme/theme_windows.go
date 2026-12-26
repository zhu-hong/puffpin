//go:build windows

// Package windowtheme 让原生窗口外观跟随应用主题，系统毛玻璃背板不会和页面亮暗相反。
package windowtheme

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// SetDark 同步 DWM 窗户暗色标志，让 Acrylic 背板跟着应用主题切换。
func SetDark(window *application.WebviewWindow, dark bool) {
	application.InvokeSync(func() {
		if hwnd := window.NativeWindow(); hwnd != nil {
			w32.SetTheme(uintptr(hwnd), dark)
		}
	})
}
