//go:build (!darwin || !cgo) && !windows

// Package windowtheme 让原生窗口外观跟随应用主题；没有对应平台实现时是空操作。
package windowtheme

import "github.com/wailsapp/wails/v3/pkg/application"

// ConfigureBackdrop 在缺少原生实现的平台上不做任何事情。
func ConfigureBackdrop(*application.WebviewWindow) {}

// SetDark 在缺少原生实现的平台上不做任何事情。
func SetDark(*application.WebviewWindow, bool) {}
