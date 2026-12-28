package main

import (
	"fmt"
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
	exit := &quitCoordinator{done: make(chan struct{})}
	app := newDesktop(web, exit.shouldQuit)
	// Wails 在创建应用时取得单实例锁，第二个进程不再读写证书和暂存目录。
	https, err := prepareHTTPS()
	if err != nil {
		return err
	}
	svc, err := registerServices(app)
	if err != nil {
		return err
	}
	httpServer := newHTTPServer(web, svc, https)
	// Start 失败时也要停掉已启动的业务服务，只移除本次创建的暂存目录。
	exit.cleanup = func() { shutdown(svc, httpServer, shutdownTimeout) }
	exit.quit = app.Quit
	defer exit.wait()

	if err := httpServer.Start(); err != nil {
		return fmt.Errorf("启动 HTTP 服务失败：%w", err)
	}
	// 成功占用端口后，才能确定旧实例不再使用暂存目录。
	if err := svc.fileStore.RemoveOtherInstances(); err != nil {
		log.Printf("failed to clean old file instances: %v", err)
	}

	app.OnShutdown(exit.wait)
	return app.Run()
}
