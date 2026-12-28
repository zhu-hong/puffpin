//go:build darwin && cgo && !production

package tray

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

static void logTrayFocus(NSWindow *window, NSUInteger click, NSString *stage) {
	NSRunningApplication *front = NSWorkspace.sharedWorkspace.frontmostApplication;
	NSLog(@"托盘 #%lu %@ 前台PID=%d 激活=%d 聚焦=%d 已显示=%d 未完全遮挡=%d 当前空间=%d 最小化=%d 层级=%ld",
		(unsigned long)click, stage, front.processIdentifier, NSApp.active, window.keyWindow,
		window.visible, !!(window.occlusionState & NSWindowOcclusionStateVisible),
		window.onActiveSpace, window.miniaturized, (long)window.level);
}

static void traceTrayClick(void *nativeWindow) {
	static NSUInteger clicks;
	NSUInteger click = ++clicks;
	NSWindow *window = (NSWindow *)nativeWindow;
	logTrayFocus(window, click, @"按下");
	// 只观察事件处理结束后的状态，不延迟或重复请求聚焦。
	dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 250 * NSEC_PER_MSEC), dispatch_get_main_queue(), ^{
		logTrayFocus(window, click, @"250ms");
	});
}
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

func traceTrayFocus(window *application.WebviewWindow) {
	application.InvokeSync(func() {
		if native := window.NativeWindow(); native != nil {
			C.traceTrayClick(native)
		}
	})
}
