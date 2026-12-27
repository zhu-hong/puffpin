package chatfile

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// hookStore 让测试在某个 store 调用上卡住，用来证明 Service 没有持着全局锁做 I/O。
type hookStore struct {
	*memStore
	blobSize      func()
	freeSpace     func()
	openBlob      func()
	clearBlobs    func()
	writeUploadAt func(uploadID string, offset int64, p []byte)
	deleteUpload  func()
	statPath      func()
}

func (s *hookStore) BlobSize(hash string) (int64, bool, error) {
	if s.blobSize != nil {
		s.blobSize()
	}
	return s.memStore.BlobSize(hash)
}

func (s *hookStore) FreeSpace() (int64, error) {
	if s.freeSpace != nil {
		s.freeSpace()
	}
	return s.memStore.FreeSpace()
}

func (s *hookStore) OpenBlob(hash string) (io.ReadSeekCloser, error) {
	if s.openBlob != nil {
		s.openBlob()
	}
	return s.memStore.OpenBlob(hash)
}

func (s *hookStore) ClearBlobs() (int64, error) {
	if s.clearBlobs != nil {
		s.clearBlobs()
	}
	return s.memStore.ClearBlobs()
}

func (s *hookStore) WriteUploadAt(uploadID string, offset int64, p []byte) error {
	if s.writeUploadAt != nil {
		s.writeUploadAt(uploadID, offset, p)
	}
	return s.memStore.WriteUploadAt(uploadID, offset, p)
}

func (s *hookStore) DeleteUpload(id string) error {
	if s.deleteUpload != nil {
		s.deleteUpload()
	}
	return s.memStore.DeleteUpload(id)
}

func (s *hookStore) StatPath(path string) (int64, time.Time, bool, error) {
	if s.statPath != nil {
		s.statPath()
	}
	return s.memStore.StatPath(path)
}

// blockOnce 返回一个只卡住第一次调用的 hook。测试结束前的 release 兜底
// 释放，避免失败路径留下永远阻塞的 goroutine。
func blockOnce(entered chan struct{}, release <-chan struct{}) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			close(entered)
			<-release
		})
	}
}

func makeReadyFile(t *testing.T, service *Service, content []byte) UploadStatus {
	t.Helper()
	status, err := service.Create("ready.bin", int64(len(content)), "", sha256Hex(content))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := service.WriteChunk(status.ID, 0, content); err != nil {
		t.Fatalf("WriteChunk: %v", err)
	}
	if _, err := service.Complete(status.ID); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	return status
}

func waitFor(t *testing.T, what string, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func mustFinishSoon(t *testing.T, what string, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("%s waited for another operation's store I/O: the service lock is still held", what)
	}
}

func TestOpenReleasesServiceLockDuringStoreIO(t *testing.T) {
	store := &hookStore{memStore: newMemStore()}
	service := newService(t, store)
	status := makeReadyFile(t, service, []byte("open lock"))

	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	store.openBlob = blockOnce(entered, release)

	opened := make(chan error, 1)
	go func() {
		file, err := service.Open(status.ID)
		if err == nil {
			err = file.Reader.Close()
		}
		opened <- err
	}()
	waitFor(t, "Open's OpenBlob", entered)

	statusDone := make(chan error, 1)
	go func() {
		_, err := service.Status(status.ID)
		statusDone <- err
	}()
	mustFinishSoon(t, "Status during Open", statusDone)

	unblock()
	select {
	case err := <-opened:
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Open did not finish after the store was released")
	}
}

func TestCreateReleasesServiceLockDuringBlobLookup(t *testing.T) {
	store := &hookStore{memStore: newMemStore()}
	service := newService(t, store)

	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	store.blobSize = blockOnce(entered, release)

	created := make(chan error, 1)
	go func() {
		_, err := service.Create("slow.bin", 5, "", sha256Hex([]byte("hello")))
		created <- err
	}()
	waitFor(t, "Create's BlobSize", entered)

	usageDone := make(chan error, 1)
	go func() {
		service.CacheUsage()
		usageDone <- nil
	}()
	mustFinishSoon(t, "CacheUsage during Create's BlobSize", usageDone)

	unblock()
	select {
	case err := <-created:
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Create did not finish after the store was released")
	}
}

func TestCreateReleasesServiceLockDuringFreeSpaceQuery(t *testing.T) {
	store := &hookStore{memStore: newMemStore()}
	service := newService(t, store)

	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	store.freeSpace = blockOnce(entered, release)

	created := make(chan error, 1)
	go func() {
		_, err := service.Create("slow.bin", 5, "", sha256Hex([]byte("hello")))
		created <- err
	}()
	waitFor(t, "Create's FreeSpace", entered)

	usageDone := make(chan error, 1)
	go func() {
		service.CacheUsage()
		usageDone <- nil
	}()
	mustFinishSoon(t, "CacheUsage during Create's FreeSpace", usageDone)

	unblock()
	select {
	case err := <-created:
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Create did not finish after the store was released")
	}
}

func TestClearCacheReleasesServiceLockDuringStoreIO(t *testing.T) {
	store := &hookStore{memStore: newMemStore()}
	service := newService(t, store)
	status := makeReadyFile(t, service, []byte("clear lock"))

	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	store.clearBlobs = blockOnce(entered, release)

	cleared := make(chan error, 1)
	go func() {
		_, err := service.ClearCache()
		cleared <- err
	}()
	waitFor(t, "ClearCache's ClearBlobs", entered)

	// 清盘期间旧记录还能查状态，CacheUsage 也不会卡住。
	statusDone := make(chan error, 1)
	go func() {
		_, err := service.Status(status.ID)
		statusDone <- err
	}()
	mustFinishSoon(t, "Status during ClearCache", statusDone)

	usageDone := make(chan error, 1)
	go func() {
		service.CacheUsage()
		usageDone <- nil
	}()
	mustFinishSoon(t, "CacheUsage during ClearCache", usageDone)

	// 清盘期间新上传立刻被拒绝，而不是排队等锁。
	busy := make(chan error, 1)
	go func() {
		_, err := service.Create("new.bin", 1, "", sha256Hex([]byte("x")))
		busy <- err
	}()
	select {
	case err := <-busy:
		if !errors.Is(err, ErrCacheBusy) {
			t.Fatalf("Create during ClearCache = %v, want ErrCacheBusy", err)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Create waited for ClearCache's store I/O: the service lock is still held")
	}

	unblock()
	select {
	case err := <-cleared:
		if err != nil {
			t.Fatalf("ClearCache: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("ClearCache did not finish after the store was released")
	}
	if _, err := service.Create("new.bin", 1, "", sha256Hex([]byte("x"))); err != nil {
		t.Fatalf("Create after ClearCache: %v", err)
	}
}

// staleBlobSizeStore 在卡住调用方之前先取好 BlobSize 的结果，用来模拟 Create
// 拿到「blob 不存在」的旧快照后，另一个上传恰好完成了同内容。
type staleBlobSizeStore struct {
	*memStore
	armed   atomic.Bool
	once    sync.Once
	entered chan struct{}
	release chan struct{}
}

func (s *staleBlobSizeStore) BlobSize(hash string) (int64, bool, error) {
	size, exists, err := s.memStore.BlobSize(hash)
	if s.armed.Load() {
		s.once.Do(func() {
			close(s.entered)
			<-s.release
		})
	}
	return size, exists, err
}

func TestCreateRetriesWhenBlobAppearsDuringLookup(t *testing.T) {
	store := &staleBlobSizeStore{
		memStore: newMemStore(),
		entered:  make(chan struct{}),
		release:  make(chan struct{}),
	}
	service := newService(t, store)
	content := []byte("completed during lookup")
	hash := sha256Hex(content)

	first, err := service.Create("first.bin", int64(len(content)), "", hash)
	if err != nil {
		t.Fatalf("first Create: %v", err)
	}
	if _, err := service.WriteChunk(first.ID, 0, content); err != nil {
		t.Fatalf("WriteChunk: %v", err)
	}

	store.armed.Store(true)
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(store.release) }) }
	defer unblock()

	type created struct {
		status UploadStatus
		err    error
	}
	second := make(chan created, 1)
	go func() {
		status, err := service.Create("second.bin", int64(len(content)), "", hash)
		second <- created{status: status, err: err}
	}()
	waitFor(t, "second Create's BlobSize", store.entered)

	// 第二个 Create 拿着「blob 不存在」的旧快照时，第一个上传完成并新增了 blob。
	if _, err := service.Complete(first.ID); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	unblock()
	select {
	case got := <-second:
		if got.err != nil {
			t.Fatalf("second Create: %v", got.err)
		}
		if got.status.State != StateReady {
			t.Fatalf("second Create state = %q, want ready after the blob appeared", got.status.State)
		}
	case <-time.After(time.Second):
		t.Fatal("second Create did not finish after the blob appeared")
	}
}

func TestCancelReleasesServiceLockDuringDeleteUpload(t *testing.T) {
	store := &hookStore{memStore: newMemStore()}
	service := newService(t, store)
	status, err := service.Create("cancel.bin", 1, "", sha256Hex([]byte("a")))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	store.deleteUpload = blockOnce(entered, release)

	cancelled := make(chan error, 1)
	go func() {
		cancelled <- service.Cancel(status.ID)
	}()
	waitFor(t, "Cancel's DeleteUpload", entered)

	usageDone := make(chan error, 1)
	go func() {
		service.CacheUsage()
		usageDone <- nil
	}()
	mustFinishSoon(t, "CacheUsage during Cancel", usageDone)

	unblock()
	select {
	case err := <-cancelled:
		if err != nil {
			t.Fatalf("Cancel: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Cancel did not finish after the store was released")
	}
}

func TestOpenLinkedReleasesServiceLockDuringStat(t *testing.T) {
	store := &hookStore{memStore: newMemStore()}
	service := newService(t, store)
	path := filepath.Join(t.TempDir(), "linked.txt")
	if err := os.WriteFile(path, []byte("linked"), 0o644); err != nil {
		t.Fatalf("write linked source: %v", err)
	}
	file, err := service.RegisterLinked(path)
	if err != nil {
		t.Fatalf("RegisterLinked: %v", err)
	}

	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	store.statPath = blockOnce(entered, release)

	opened := make(chan error, 1)
	go func() {
		got, err := service.Open(file.ID)
		if err == nil {
			err = got.Reader.Close()
		}
		opened <- err
	}()
	waitFor(t, "linked Open's StatPath", entered)

	usageDone := make(chan error, 1)
	go func() {
		service.CacheUsage()
		usageDone <- nil
	}()
	mustFinishSoon(t, "CacheUsage during linked Open", usageDone)

	unblock()
	select {
	case err := <-opened:
		if err != nil {
			t.Fatalf("Open linked: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("linked Open did not finish after the store was released")
	}
}
