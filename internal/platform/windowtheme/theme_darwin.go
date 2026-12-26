//go:build darwin && cgo

// Package windowtheme 让原生窗口外观跟随应用主题，系统毛玻璃背板不会和页面亮暗相反。
package windowtheme

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>
#include <stdbool.h>

static void unfurlSetWindowAppearance(void *window, bool dark) {
	NSWindow *nsWindow = (NSWindow *)window;
	NSString *name = dark ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua;
	[nsWindow setAppearance:[NSAppearance appearanceNamed:name]];
}
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

// SetDark 设置原生窗口外观，NSVisualEffectView 背板会跟着切换明暗模糊。
func SetDark(window *application.WebviewWindow, dark bool) {
	application.InvokeSync(func() {
		if nsWindow := window.NativeWindow(); nsWindow != nil {
			C.unfurlSetWindowAppearance(nsWindow, C.bool(dark))
		}
	})
}
