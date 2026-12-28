package main

import (
	"context"
	"log"
	"sync"
	"time"

	"local/puffpin/internal/server"
)

const shutdownTimeout = 5 * time.Second

// 第一次退出先让 Wails 继续运行，后台清理完成后再允许真正退出。
// 重复点击、OnShutdown 和 Run 返回都等待同一次清理，不重置预算。
type quitCoordinator struct {
	once    sync.Once
	done    chan struct{}
	cleanup func()
	quit    func()
}

func (q *quitCoordinator) shouldQuit() bool {
	select {
	case <-q.done:
		return true
	default:
		q.once.Do(func() {
			go func() {
				q.cleanup()
				close(q.done)
				q.quit()
			}()
		})
		return false
	}
}

func (q *quitCoordinator) wait() {
	q.once.Do(func() {
		q.cleanup()
		close(q.done)
	})
	<-q.done
}

func shutdown(svc services, httpServer *server.Server, budget time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	close(svc.closing)
	svc.downloader.Stop()

	finished := make(chan struct{})
	go func() {
		defer close(finished)
		var workers sync.WaitGroup
		workers.Go(svc.downloader.Close)
		workers.Go(svc.chat.Close)
		workers.Go(func() {
			if err := svc.trackpad.Close(); err != nil {
				log.Printf("关闭触摸板失败：%v", err)
			}
		})
		err := httpServer.Shutdown(ctx)
		workers.Wait()
		if err != nil {
			log.Printf("关闭服务失败，保留暂存目录：%v", err)
			return
		}
		if ctx.Err() == nil {
			if err := svc.fileStore.RemoveInstance(); err != nil {
				log.Printf("清理暂存目录失败：%v", err)
			}
		}
	}()
	select {
	case <-finished:
	case <-ctx.Done():
		httpServer.ForceClose()
		log.Printf("退出超时，未清理的暂存文件将在下次启动时移除：%v", ctx.Err())
	}
}
