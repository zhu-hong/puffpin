//go:build !darwin || (production && !devtools)

package devtools

import "github.com/wailsapp/wails/v3/pkg/application"

// Enable 在不提供 WebKit 检查器的构建中跳过初始化。
func Enable(*application.WebviewWindow) {}
