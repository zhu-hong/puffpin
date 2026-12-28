//go:build !darwin || !cgo || production

package tray

import "github.com/wailsapp/wails/v3/pkg/application"

// 只有 macOS 原生开发构建采样托盘焦点。
func traceTrayFocus(*application.WebviewWindow) {}
