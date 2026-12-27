//go:build darwin && cgo

package tray

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>

static bool puffpinWindowIsVisible(void *window) {
	return [(NSWindow *)window isVisible];
}
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

// Wails 的 IsVisible 会把被其他窗口遮挡的窗口也视为隐藏，这里只判断原生窗口是否已显示。
func windowIsVisible(window *application.WebviewWindow) bool {
	return application.InvokeSyncWithResult(func() bool {
		nsWindow := window.NativeWindow()
		if nsWindow == nil {
			return false
		}
		return bool(C.puffpinWindowIsVisible(nsWindow))
	})
}
