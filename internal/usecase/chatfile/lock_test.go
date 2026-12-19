package chatfile

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// blockingWriteStore 在第一次 WriteUploadAt 时停住，用来证明全局锁没有
// 被一次磁盘写占住。
type blockingWriteStore struct {
	*memStore
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func newBlockingWriteStore() *blockingWriteStore {
	return &blockingWriteStore{
		memStore: newMemStore(),
		started:  make(chan struct{}),
		release:  make(chan struct{}),
	}
}

func (b *blockingWriteStore) WriteUploadAt(id string, offset int64, p []byte) error {
	b.once.Do(func() { close(b.started) })
	<-b.release
	return b.memStore.WriteUploadAt(id, offset, p)
}

func startBlockedWrite(t *testing.T) (*Service, *blockingWriteStore, string, chan error) {
	t.Helper()
	store := newBlockingWriteStore()
	service := newService(t, store)
	data := []byte(strings.Repeat("a", int(ChunkSize)))
	status, err := service.Create("a.bin", int64(len(data)), "application/octet-stream", sha256Hex(data))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	result := make(chan error, 1)
	go func() {
		_, err := service.WriteChunk(status.ID, 0, data)
		result <- err
	}()
	select {
	case <-store.started:
	case <-time.After(2 * time.Second):
		close(store.release)
		t.Fatal("WriteChunk never reached the store")
	}
	return service, store, status.ID, result
}

func TestWriteChunkDoesNotBlockStatus(t *testing.T) {
	service, store, id, result := startBlockedWrite(t)

	statusDone := make(chan error, 1)
	go func() {
		_, err := service.Status(id)
		statusDone <- err
	}()
	select {
	case err := <-statusDone:
		if err != nil {
			t.Fatalf("Status: %v", err)
		}
	case <-time.After(500 * time.Millisecond):
		close(store.release)
		<-result
		t.Fatal("Status was blocked while WriteChunk was writing a chunk")
	}

	close(store.release)
	if err := <-result; err != nil {
		t.Fatalf("WriteChunk: %v", err)
	}
}

func TestWriteChunkSurvivesConcurrentCancel(t *testing.T) {
	service, store, id, result := startBlockedWrite(t)

	if err := service.Cancel(id); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	close(store.release)
	if err := <-result; !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("WriteChunk error = %v, want ErrUploadNotFound", err)
	}
	if _, err := service.Status(id); !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("Status after cancel = %v, want ErrUploadNotFound", err)
	}
}
