package main

import (
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"local/puffpin/internal/platform/input"
	"local/puffpin/internal/repo/filestore"
	"local/puffpin/internal/server"
	"local/puffpin/internal/usecase/chat"
	"local/puffpin/internal/usecase/chatfile"
	"local/puffpin/internal/usecase/trackpad"
)

func TestQuitCoordinator(t *testing.T) {
	started, release, quit := make(chan struct{}), make(chan struct{}), make(chan struct{})
	q := &quitCoordinator{
		done:    make(chan struct{}),
		cleanup: func() { close(started); <-release },
		quit:    func() { close(quit) },
	}
	if q.shouldQuit() {
		t.Fatal("清理前不能退出")
	}
	<-started
	if q.shouldQuit() {
		t.Fatal("清理中重复退出不应放行")
	}
	close(release)
	select {
	case <-quit:
	case <-time.After(time.Second):
		t.Fatal("清理完成后未重新请求退出")
	}
	if !q.shouldQuit() {
		t.Fatal("清理后应允许退出")
	}
	q.wait()
}

func TestShutdownStaging(t *testing.T) {
	for _, stalled := range []bool{false, true} {
		name := "正常排空"
		if stalled {
			name = "超时断开并保留暂存"
		}
		t.Run(name, func(t *testing.T) {
			store, err := filestore.NewInstance(t.TempDir(), listenPort)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.CreateUpload("inflight"); err != nil {
				t.Fatal(err)
			}
			svc := services{closing: make(chan struct{}), fileStore: store, downloader: chatfile.NewDownloader(nil, nil), chat: chat.NewHub(1), trackpad: trackpad.New(input.New())}
			started := make(chan struct{})
			release := make(chan struct{})
			defer close(release)
			srv := server.New("127.0.0.1:0", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				close(started)
				if stalled {
					<-release
					return
				}
				<-svc.closing
				w.WriteHeader(http.StatusNoContent)
			}))
			if err := srv.Start(); err != nil {
				t.Fatal(err)
			}
			defer srv.ForceClose()
			conn, err := net.DialTimeout("tcp", srv.Addr(), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := conn.Close(); err != nil {
					t.Error(err)
				}
			}()
			if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(conn, "GET / HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n"); err != nil {
				t.Fatal(err)
			}
			<-started
			budget := time.Second
			if stalled {
				budget = 50 * time.Millisecond
			}
			shutdown(svc, srv, budget)
			data, err := io.ReadAll(conn)
			if err != nil || stalled != (len(data) == 0) {
				t.Fatalf("响应 = %q，错误 = %v", data, err)
			}
			_, err = store.UploadSize("inflight")
			if (stalled && err != nil) || (!stalled && !errors.Is(err, os.ErrNotExist)) {
				t.Fatalf("暂存文件状态错误：%v", err)
			}
		})
	}
}
