package chatfile

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

type stalledReadBody struct{ ctx context.Context }

func (b *stalledReadBody) Read([]byte) (int, error) {
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}

func (b *stalledReadBody) Close() error { return nil }

type stalledReadSource struct {
	started chan struct{}
	once    sync.Once
}

func (s *stalledReadSource) Get(ctx context.Context, _ string, _ int64) (RemoteFile, error) {
	s.once.Do(func() { close(s.started) })
	return RemoteFile{Status: 200, Start: 0, Total: 10, Body: &stalledReadBody{ctx: ctx}}, nil
}

func TestDownloaderIdleTimeoutFailsAndReleasesPath(t *testing.T) {
	oldTimeout := downloadIdleTimeout
	downloadIdleTimeout = 50 * time.Millisecond
	t.Cleanup(func() { downloadIdleTimeout = oldTimeout })

	source := &stalledReadSource{started: make(chan struct{})}
	downloader := NewDownloader(source, newFakeSink())
	events := newDownloadEvents()
	downloader.SetListener(events.listen)
	defer downloader.Close()

	if _, err := downloader.Start("http://example.test/file", "/tmp/idle.bin"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	final := waitFinal(t, events)
	if final.State != DownloadStateFailed || !strings.Contains(final.Message, "下载超时") {
		t.Fatalf("final = %+v, want a timeout failure", final)
	}

	downloader.mu.Lock()
	_, busy := downloader.active["/tmp/idle.bin"]
	downloader.mu.Unlock()
	if busy {
		t.Fatal("save path is still busy after the timeout")
	}
}

var _ io.ReadCloser = (*stalledReadBody)(nil)

func TestDownloaderCancelStopsTaskAndReleasesPath(t *testing.T) {
	oldTimeout := downloadIdleTimeout
	downloadIdleTimeout = time.Hour
	t.Cleanup(func() { downloadIdleTimeout = oldTimeout })

	source := &stalledReadSource{started: make(chan struct{})}
	downloader := NewDownloader(source, newFakeSink())
	events := newDownloadEvents()
	downloader.SetListener(events.listen)
	defer downloader.Close()

	id, err := downloader.Start("http://example.test/file", "/tmp/cancel.bin")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	select {
	case <-source.started:
	case <-time.After(time.Second):
		t.Fatal("download never reached the source")
	}
	if !downloader.Cancel(id) {
		t.Fatal("Cancel returned false for an active task")
	}
	final := waitFinal(t, events)
	if final.State != DownloadStateFailed || final.Message != "下载已取消" {
		t.Fatalf("final = %+v, want a cancelled failure", final)
	}
	if downloader.Cancel(id) {
		t.Fatal("Cancel returned true after the task finished")
	}
	downloader.mu.Lock()
	_, busy := downloader.active["/tmp/cancel.bin"]
	downloader.mu.Unlock()
	if busy {
		t.Fatal("save path is still busy after Cancel")
	}
}
