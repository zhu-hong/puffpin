package chatfile

import (
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"testing"
)

// blockingOpenStore pauses the first complete call inside hashUpload so a
// second Complete can exercise the session.Completing wait path.
type blockingOpenStore struct {
	*memStore
	started chan struct{}
	release chan struct{}
	opens   atomic.Int32
}

func (b *blockingOpenStore) OpenUpload(id string) (io.ReadSeekCloser, error) {
	b.opens.Add(1)
	select {
	case b.started <- struct{}{}:
	default:
	}
	<-b.release
	return b.memStore.OpenUpload(id)
}

func TestConcurrentCompleteWaitsForVerification(t *testing.T) {
	base := newMemStore()
	store := &blockingOpenStore{
		memStore: base,
		started:  make(chan struct{}, 1),
		release:  make(chan struct{}),
	}
	service := newService(t, store)
	content := []byte("concurrent complete")
	status, err := service.Create("a.bin", int64(len(content)), "", sha256Hex(content))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := service.WriteChunk(status.ID, 0, content); err != nil {
		t.Fatalf("WriteChunk: %v", err)
	}

	results := make(chan error, 2)
	go func() {
		file, err := service.Complete(status.ID)
		if err == nil && file.State != StateReady {
			err = fmt.Errorf("first Complete state = %s", file.State)
		}
		results <- err
	}()
	<-store.started

	go func() {
		file, err := service.Complete(status.ID)
		if err == nil && file.State != StateReady {
			err = fmt.Errorf("second Complete state = %s", file.State)
		}
		results <- err
	}()
	close(store.release)
	for i := 0; i < 2; i++ {
		if err := <-results; err != nil {
			t.Fatalf("concurrent Complete: %v", err)
		}
	}
	if count := store.opens.Load(); count != 1 {
		t.Fatalf("hashUpload opened staging %d times, want 1", count)
	}
	if got := readFile(t, service, status.ID); got != string(content) {
		t.Fatalf("content = %q", got)
	}
}

func TestCompleteReturnsNotFoundWhenRecordCanceledDuringVerification(t *testing.T) {
	base := newMemStore()
	store := &blockingOpenStore{
		memStore: base,
		started:  make(chan struct{}, 1),
		release:  make(chan struct{}),
	}
	service := newService(t, store)
	content := []byte("cancel during complete")
	status, err := service.Create("a.bin", int64(len(content)), "", sha256Hex(content))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := service.WriteChunk(status.ID, 0, content); err != nil {
		t.Fatalf("WriteChunk: %v", err)
	}

	result := make(chan error, 1)
	go func() {
		_, err := service.Complete(status.ID)
		result <- err
	}()
	<-store.started
	if err := service.Cancel(status.ID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	close(store.release)

	if err := <-result; !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("Complete error = %v, want ErrUploadNotFound", err)
	}
	if got := service.CacheUsage(); got != int64(len(content)) {
		t.Fatalf("CacheUsage = %d, want %d after a verified promotion", got, len(content))
	}
}
