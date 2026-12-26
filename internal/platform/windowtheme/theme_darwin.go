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

static void puffpinCenterWindowButtons(NSWindow *window) {
	if (window.styleMask & NSWindowStyleMaskFullScreen) return;

	// 与前端 48 点顶栏共用中线。按钮父视图可能翻转，以窗口坐标为准。
	NSPoint center = NSMakePoint(0, NSHeight(window.frame) - 24);
	const NSWindowButton buttons[] = {
		NSWindowCloseButton, NSWindowMiniaturizeButton, NSWindowZoomButton
	};
	for (size_t i = 0; i < sizeof(buttons) / sizeof(buttons[0]); i++) {
		NSButton *button = [window standardWindowButton:buttons[i]];
		NSView *parent = button.superview;
		if (!parent) continue;
		NSRect frame = button.frame;
		CGFloat y = [parent convertPoint:center fromView:nil].y - NSHeight(frame) / 2;
		if (frame.origin.y != y) {
			[button setFrameOrigin:NSMakePoint(frame.origin.x, y)];
		}
	}
}

static void puffpinConfigureWindowButtons(void *window) {
	NSWindow *nsWindow = (NSWindow *)window;
	puffpinCenterWindowButtons(nsWindow);
	// 主窗口关闭时只隐藏，观察者与应用同寿命，不在回调里持有窗口。
	for (NSNotificationName name in @[NSWindowDidResizeNotification,
			NSWindowDidEndLiveResizeNotification, NSWindowDidExitFullScreenNotification,
			NSWindowDidBecomeKeyNotification]) {
		[[NSNotificationCenter defaultCenter] addObserverForName:name object:nsWindow
			queue:nil usingBlock:^(NSNotification *note) {
				puffpinCenterWindowButtons(note.object);
			}];
	}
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

// ConfigureBackdrop 在主窗口启动时配置毛玻璃背板和原生窗口按钮。
func ConfigureBackdrop(window *application.WebviewWindow) {
	application.InvokeSync(func() {
		if nsWindow := window.NativeWindow(); nsWindow != nil {
			C.puffpinConfigureBackdrop(nsWindow)
			C.puffpinConfigureWindowButtons(nsWindow)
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
