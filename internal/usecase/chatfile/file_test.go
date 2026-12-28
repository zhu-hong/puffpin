package chatfile

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRegisterLinkedBatch(t *testing.T) {
	s := newService(t, newMemStore())
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	for _, path := range []string{a, b} {
		if err := os.WriteFile(path, []byte("内容"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files, err := s.RegisterLinkedBatch([]string{b, a})
	if err != nil || len(files) != 2 || files[0].Name != "b.txt" || files[1].Name != "a.txt" || files[0].ID == files[1].ID {
		t.Fatalf("多选顺序或文件标识错误：%+v, %v", files, err)
	}
	if _, err := s.RegisterLinkedBatch([]string{a, b, filepath.Join(dir, "missing")}); !errors.Is(err, ErrSource) {
		t.Fatalf("缺失文件应拒绝整批：%v", err)
	}
	if len(s.records) != 2 {
		t.Fatalf("失败后残留记录：%d", len(s.records))
	}
	for _, file := range files {
		if _, err := s.ReadyFile(file.ID); err != nil {
			t.Fatalf("之前已登记的文件不可用：%v", err)
		}
	}
}

func TestRegisterLinkedFile(t *testing.T) {
	service := newService(t, newMemStore())
	path := filepath.Join(t.TempDir(), "片段 1.mp4")
	if err := os.WriteFile(path, []byte("video"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	file, err := service.RegisterLinked(path)
	if err != nil {
		t.Fatalf("RegisterLinked: %v", err)
	}
	if file.Name != "片段 1.mp4" || file.Size != 5 || file.State != StateReady || file.Hash != "" {
		t.Fatalf("linked file = %+v", file)
	}
	if _, err := service.Status(file.ID); !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("Status linked = %v, want ErrUploadNotFound", err)
	}
	if _, err := service.WriteChunk(file.ID, 0, []byte("x")); !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("WriteChunk linked = %v, want ErrUploadNotFound", err)
	}
	if _, err := service.ReadyFile(file.ID); err != nil {
		t.Fatalf("ReadyFile linked: %v", err)
	}
	opened, err := service.Open(file.ID)
	if err != nil {
		t.Fatalf("Open linked: %v", err)
	}
	content, err := io.ReadAll(opened.Reader)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if err := opened.Reader.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if string(content) != "video" {
		t.Fatalf("content = %q", content)
	}

	changed := time.Now().Add(time.Hour)
	if err := os.WriteFile(path, []byte("VIDEO"), 0o644); err != nil {
		t.Fatalf("WriteFile change: %v", err)
	}
	if err := os.Chtimes(path, changed, changed); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
	if _, err := service.Open(file.ID); !errors.Is(err, ErrGone) {
		t.Fatalf("Open changed source = %v, want ErrGone", err)
	}
	if err := service.Cancel(file.ID); err != nil {
		t.Fatalf("Cancel linked: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("linked source was removed: %v", err)
	}
	if err := service.Cancel(file.ID); !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("Cancel linked twice = %v, want ErrUploadNotFound", err)
	}
}

func TestRegisterLinkedRejectsBadSources(t *testing.T) {
	service := newService(t, newMemStore())
	if _, err := service.RegisterLinked(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, ErrSource) {
		t.Fatalf("missing source = %v, want ErrSource", err)
	}
	if _, err := service.RegisterLinked(t.TempDir()); !errors.Is(err, ErrSource) {
		t.Fatalf("directory source = %v, want ErrSource", err)
	}
	path := filepath.Join(t.TempDir(), "huge.bin")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := f.Truncate(8<<30 + 1); err != nil {
		t.Fatalf("Truncate: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// There is no single-file limit for linked sources either.
	huge, err := service.RegisterLinked(path)
	if err != nil {
		t.Fatalf("RegisterLinked huge source: %v", err)
	}
	if huge.Size != 8<<30+1 {
		t.Fatalf("huge source size = %d", huge.Size)
	}
}

func TestCacheUsageAndClear(t *testing.T) {
	store := newMemStore()
	service := newService(t, store)
	content := []byte("cache me")
	hash := sha256Hex(content)
	status, err := service.Create("a.bin", int64(len(content)), "", hash)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if used := service.CacheUsage(); used != 0 {
		t.Fatalf("CacheUsage before upload = %d, want 0", used)
	}
	// An active upload forbids clearing the cache.
	if _, err := service.ClearCache(); !errors.Is(err, ErrCacheBusy) {
		t.Fatalf("ClearCache while uploading = %v, want ErrCacheBusy", err)
	}
	if _, err := service.WriteChunk(status.ID, 0, content); err != nil {
		t.Fatalf("WriteChunk: %v", err)
	}
	if _, err := service.Complete(status.ID); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if used := service.CacheUsage(); used != int64(len(content)) {
		t.Fatalf("CacheUsage after upload = %d, want %d", used, len(content))
	}
	freed, err := service.ClearCache()
	if err != nil || freed != int64(len(content)) {
		t.Fatalf("ClearCache = (%d, %v), want %d", freed, err, len(content))
	}
	if used := service.CacheUsage(); used != 0 {
		t.Fatalf("CacheUsage after clear = %d, want 0", used)
	}
	if _, err := service.Open(status.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Open after clear = %v, want ErrNotFound", err)
	}
	// The content is gone, so the next Create is a normal upload again.
	again, err := service.Create("a.bin", int64(len(content)), "", hash)
	if err != nil {
		t.Fatalf("Create after clear: %v", err)
	}
	if again.State != StateUploading {
		t.Fatalf("state after clear = %s, want uploading", again.State)
	}
}

func TestIdleUploadSessionsAreReleased(t *testing.T) {
	store := newMemStore()
	service := newService(t, store)
	now := time.Unix(1_800_000_000, 0)
	service.now = func() time.Time { return now }

	content := []byte("idle upload")
	hash := sha256Hex(content)
	first, err := service.Create("first.bin", int64(len(content)), "", hash)
	if err != nil {
		t.Fatalf("first Create: %v", err)
	}
	second, err := service.Create("second.bin", int64(len(content)), "", hash)
	if err != nil {
		t.Fatalf("second Create: %v", err)
	}
	if _, err := service.WriteChunk(first.ID, 0, content); err != nil {
		t.Fatalf("WriteChunk: %v", err)
	}

	now = now.Add(uploadIdleTimeout - time.Minute)
	otherContent := []byte("other upload")
	other, err := service.Create("other.bin", int64(len(otherContent)), "", sha256Hex(otherContent))
	if err != nil {
		t.Fatalf("Create other: %v", err)
	}
	if _, err := service.ClearCache(); !errors.Is(err, ErrCacheBusy) {
		t.Fatalf("ClearCache with active sessions = %v, want ErrCacheBusy", err)
	}

	now = now.Add(2 * time.Minute)
	if _, err := service.Status(first.ID); !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("Status expired first = %v, want ErrUploadNotFound", err)
	}
	if _, err := service.Status(second.ID); !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("Status expired second = %v, want ErrUploadNotFound", err)
	}
	if _, err := service.Status(other.ID); err != nil {
		t.Fatalf("recent session was cleaned: %v", err)
	}
	service.mu.Lock()
	sessions, uploads := len(service.sessions), len(store.uploads)
	reserved := service.reservedBytes
	service.mu.Unlock()
	if sessions != 1 || uploads != 1 || reserved != int64(len(otherContent)) {
		t.Fatalf("after sweep: sessions=%d uploads=%d reserved=%d, want 1/1/%d", sessions, uploads, reserved, len(otherContent))
	}
	if len(service.records) != 1 {
		t.Fatalf("records after sweep = %d, want 1 (the other upload)", len(service.records))
	}
	if err := service.Cancel(other.ID); err != nil {
		t.Fatalf("Cancel other: %v", err)
	}
	if freed, err := service.ClearCache(); err != nil || freed != 0 {
		t.Fatalf("ClearCache after cleanup = (%d, %v), want (0, nil)", freed, err)
	}
}

func TestFinishedRecordIdleExpiryKeepsBlob(t *testing.T) {
	store := newMemStore()
	service := newService(t, store)
	now := time.Unix(1_800_000_000, 0)
	service.now = func() time.Time { return now }

	content := []byte("finished record")
	hash := sha256Hex(content)
	status, err := service.Create("a.bin", int64(len(content)), "", hash)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := service.WriteChunk(status.ID, 0, content); err != nil {
		t.Fatalf("WriteChunk: %v", err)
	}
	if _, err := service.Complete(status.ID); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	now = now.Add(recordIdleTimeout - time.Hour)
	if _, err := service.ReadyFile(status.ID); err != nil {
		t.Fatalf("ReadyFile before idle timeout: %v", err)
	}
	now = now.Add(time.Hour + time.Second)
	if _, err := service.Status(status.ID); err != nil {
		t.Fatalf("Status after touch: %v", err)
	}
	now = now.Add(recordIdleTimeout + time.Second)
	if _, err := service.Status(status.ID); !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("Status expired ready record = %v, want ErrUploadNotFound", err)
	}
	if len(store.blobs[hash]) != len(content) {
		t.Fatalf("blob was removed with the record")
	}
	again, err := service.Create("a-copy.bin", int64(len(content)), "", hash)
	if err != nil {
		t.Fatalf("Create after record expiry: %v", err)
	}
	if again.State != StateReady || again.ID == status.ID {
		t.Fatalf("instant share after record expiry = %+v", again)
	}
}
