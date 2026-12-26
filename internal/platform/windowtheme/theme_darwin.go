//go:build darwin && cgo

// Package windowtheme 让原生窗口外观跟随应用主题，系统毛玻璃背板不会和页面亮暗相反。
package windowtheme

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>
#include <stdbool.h>

static void puffpinSetWindowAppearance(void *window, bool dark) {
	NSWindow *nsWindow = (NSWindow *)window;
	NSString *name = dark ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua;
	[nsWindow setAppearance:[NSAppearance appearanceNamed:name]];
}

// 把 Wails 添加的半透明背板换成系统推荐的全窗口毛玻璃材质，
// 默认的 appearance-based 材质在深色/浅色下都偏弱。
static void puffpinConfigureBackdrop(void *window) {
	NSWindow *nsWindow = (NSWindow *)window;
	if (@available(macOS 10.14, *)) {
		for (NSView *sub in [[nsWindow contentView] subviews]) {
			if ([sub isKindOfClass:[NSVisualEffectView class]]) {
				NSVisualEffectView *effect = (NSVisualEffectView *)sub;
				effect.material = NSVisualEffectMaterialUnderWindowBackground;
				effect.blendingMode = NSVisualEffectBlendingModeBehindWindow;
				effect.state = NSVisualEffectStateActive;
			}
		}
	}
}
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

// ConfigureBackdrop 设置窗口毛玻璃背板的材质，让模糊更明显。
func ConfigureBackdrop(window *application.WebviewWindow) {
	application.InvokeSync(func() {
		if nsWindow := window.NativeWindow(); nsWindow != nil {
			C.puffpinConfigureBackdrop(nsWindow)
		}
	})
}

// SetDark 设置原生窗口外观，NSVisualEffectView 背板会跟着切换明暗模糊。
func SetDark(window *application.WebviewWindow, dark bool) {
	application.InvokeSync(func() {
		if nsWindow := window.NativeWindow(); nsWindow != nil {
			C.puffpinSetWindowAppearance(nsWindow, C.bool(dark))
		}
	})
}
