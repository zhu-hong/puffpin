package main

import (
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// HTTP 和 HTTPS 共用一个监听端口。
const listenPort = 12138

func main() {
	if err := run(); err != nil {
		log.Fatalf("application exited with error: %v", err)
	}
}

func run() error {
	// 桌面窗口和浏览器共用前端资源，开发时都由 Vite 提供。
	web := application.AssetFileServerFS(assets)
	app := newDesktop(web)
	svc := registerServices(app)
	httpServer := newHTTPServer(web, svc)

	if err := httpServer.Start(); err != nil {
		log.Fatalf("failed to start http server: %v", err)
	}
	// 成功占用端口后，才能确定旧实例不再使用暂存目录。
	if err := svc.fileStore.RemoveOtherInstances(); err != nil {
		log.Printf("failed to clean old file instances: %v", err)
	}

	shutdown := newShutdown(svc, httpServer)
	app.OnShutdown(shutdown)
	defer shutdown()
	return app.Run()
}
