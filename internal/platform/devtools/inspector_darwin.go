//go:build darwin && (!production || devtools)

package devtools

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework WebKit

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>

// 只读取 Wails 主窗口自己的 webView，避免检查播放器或检查器内部的页面。
static void configureInspector(void *native, int toggle) {
	NSWindow *window = (NSWindow *)native;
	SEL viewSelector = NSSelectorFromString(@"webView");
	if (![window respondsToSelector:viewSelector]) return;
	WKWebView *view = [window performSelector:viewSelector];
	if (![view isKindOfClass:WKWebView.class]) return;

	// 仅设置 inspectable 不足以在本地打开 Web Inspector。
	if (@available(macOS 13.3, *)) {
		view.inspectable = YES;
	}
	WKPreferences *prefs = view.configuration.preferences;
	if ([prefs respondsToSelector:NSSelectorFromString(@"_setDeveloperExtrasEnabled:")]) {
		@try {
			[prefs setValue:@YES forKey:@"developerExtrasEnabled"];
		} @catch (NSException *e) {
			NSLog(@"启用 WebKit 开发者工具失败：%@", e);
		}
	}
	if (!toggle) return;

	// 重取 _inspector 可能返回另一个对象，导致 isVisible 失真。缓存随 WebView 释放。
	static char inspectorKey;
	id inspector = objc_getAssociatedObject(view, &inspectorKey);
	if (!inspector) {
		SEL selector = NSSelectorFromString(@"_inspector");
		if (![view respondsToSelector:selector]) return;
		inspector = [view performSelector:selector];
		if (!inspector) return;
		objc_setAssociatedObject(view, &inspectorKey, inspector, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
	}
	if (![inspector respondsToSelector:NSSelectorFromString(@"isVisible")]) return;
	@try {
		BOOL visible = [[inspector valueForKey:@"isVisible"] boolValue];
		SEL action = NSSelectorFromString(visible ? @"hide" : @"show");
		if ([inspector respondsToSelector:action]) [inspector performSelector:action];
	} @catch (NSException *e) {
		NSLog(@"切换 WebKit 检查器失败：%@", e);
	}
}
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

// Enable 在主窗口创建后打开检查权限。
func Enable(window *application.WebviewWindow) {
	configure(window, 0)
}

// Toggle 切换主窗口的检查器，不跟随当前焦点。
func Toggle(window *application.WebviewWindow) {
	configure(window, 1)
}

func configure(window *application.WebviewWindow, toggle C.int) {
	application.InvokeSync(func() {
		if native := window.NativeWindow(); native != nil {
			C.configureInspector(native, toggle)
		}
	})
}
