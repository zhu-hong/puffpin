package main

import (
	"context"
	"log"
	"sync"
	"time"

	"local/puffpin/internal/server"
)

// Wails 退出钩子和 Run 返回后的兜底路径共用同一次清理。
func newShutdown(svc services, httpServer *server.Server) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			// 停止中的下载保留 .part，下次点下载可以续传。
			svc.downloader.Close()
			// WebSocket 连接是 hijack 的，http.Server.Shutdown 既不等也不关。
			// 先让 Hub 发关闭帧，留 100ms 给帧发出，再关 HTTP。
			if err := svc.trackpad.Close(); err != nil {
				log.Printf("failed to close trackpad service: %v", err)
			}
			svc.chat.Close()
			time.Sleep(100 * time.Millisecond)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := httpServer.Shutdown(ctx); err != nil {
				log.Printf("failed to shut down http server: %v", err)
			}
			if err := svc.fileStore.RemoveInstance(); err != nil {
				log.Printf("failed to remove file instance dir: %v", err)
			}
		})
	}
}
