//go:build !darwin || !cgo

package tray

import "github.com/wailsapp/wails/v3/pkg/application"

// windowIsVisible falls back to the Wails check where there is no native
// window handle.
func windowIsVisible(window *application.WebviewWindow) bool {
	return window.IsVisible()
}
