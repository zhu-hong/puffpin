//go:build darwin && cgo

package tray

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>

static bool puffpinWindowIsVisible(void *window) {
	return [(NSWindow *)window isVisible];
}

static void puffpinSetWindowAlpha(void *window, double alpha) {
	[(NSWindow *)window setAlphaValue:(CGFloat)alpha];
}

static void puffpinFadeWindowIn(void *window, double duration) {
	[NSAnimationContext beginGrouping];
	[[NSAnimationContext currentContext] setDuration:(NSTimeInterval)duration];
	[[(NSWindow *)window animator] setAlphaValue:1.0];
	[NSAnimationContext endGrouping];
}
*/
import "C"

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	// revealDelay gives WebKit time to present a frame while the window is
	// already ordered in but still fully transparent.
	revealDelay = 80 * time.Millisecond
	// revealFade softens the hand-off from desktop to rendered window.
	revealFade = 0.12
)

// windowIsVisible reports whether the window is ordered in. Wails'
// Window.IsVisible uses the occlusion state instead, which also goes false when
// another app covers the window; treating that as "hidden" made every rapid
// tray click fade the window out and back in.
func windowIsVisible(window *application.WebviewWindow) bool {
	return application.InvokeSyncWithResult(func() bool {
		nsWindow := window.NativeWindow()
		if nsWindow == nil {
			return false
		}
		return bool(C.puffpinWindowIsVisible(nsWindow))
	})
}

// startReveal makes the window invisible before it is ordered in. The native
// window and its traffic lights would otherwise appear one or two frames
// before the webview content does.
func startReveal(window *application.WebviewWindow) {
	application.InvokeSync(func() {
		if nsWindow := window.NativeWindow(); nsWindow != nil {
			C.puffpinSetWindowAlpha(nsWindow, 0)
		}
	})
}

// finishReveal fades the window in after the webview has had time to paint.
func finishReveal(window *application.WebviewWindow) {
	time.AfterFunc(revealDelay, func() {
		application.InvokeSync(func() {
			if nsWindow := window.NativeWindow(); nsWindow != nil {
				C.puffpinFadeWindowIn(nsWindow, C.double(revealFade))
			}
		})
	})
}
