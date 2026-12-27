package chatfile

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	domain "local/puffpin/internal/domain/chatfile"
)

// sessionIDFor finds the staging upload for a record in tests that need to
// inspect raw bytes. It relies on the test being in the same package.
func sessionIDFor(t *testing.T, service *Service, recordID string) string {
	t.Helper()
	service.mu.Lock()
	defer service.mu.Unlock()
	rec, ok := service.records[recordID]
	if !ok || rec.session == nil {
		t.Fatalf("record %s has no upload session", recordID)
	}
	return rec.session.ID
}

func TestUploadChunkOrderingAndValidation(t *testing.T) {
	store := newMemStore()
	service := newService(t, store)
	first := bytes.Repeat([]byte{'a'}, int(ChunkSize))
	last := []byte("12345")
	content := append(append([]byte(nil), first...), last...)
	hash := sha256Hex(content)
	status, err := service.Create("big.bin", int64(len(content)), "", hash)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if status.Chunks != 2 || status.Mime != domain.DefaultMime {
		t.Fatalf("status = %+v", status)
	}
	id := status.ID

	if _, err := service.WriteChunk(id, -1, last); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("negative index = %v, want ErrBadRequest", err)
	}
	if _, err := service.WriteChunk(id, 2, last); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("index past end = %v, want ErrBadRequest", err)
	}
	if _, err := service.Complete(id); !errors.Is(err, ErrIncomplete) {
		t.Fatalf("incomplete Complete = %v, want ErrIncomplete", err)
	}

	// The last chunk may be written before the first one in concurrent uploads.
	written, err := service.WriteChunk(id, 1, last)
	if err != nil {
		t.Fatalf("WriteChunk last first: %v", err)
	}
	if len(written.ReceivedChunks) != 1 || written.ReceivedChunks[0] != 1 {
		t.Fatalf("received chunks = %v, want [1]", written.ReceivedChunks)
	}
	if _, err := service.WriteChunk(id, 0, first[:10]); !errors.Is(err, ErrChunkSize) {
		t.Fatalf("short first chunk = %v, want ErrChunkSize", err)
	}
	if _, err := service.WriteChunk(id, 0, first); err != nil {
		t.Fatalf("first chunk: %v", err)
	}
	current, err := service.Status(id)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(current.ReceivedChunks) != 2 || current.ReceivedChunks[0] != 0 || current.ReceivedChunks[1] != 1 {
		t.Fatalf("received chunks = %v, want [0 1]", current.ReceivedChunks)
	}
	if file, err := service.Complete(id); err != nil || file.State != StateReady {
		t.Fatalf("Complete = (%+v, %v)", file, err)
	}
	if got := readFile(t, service, id); got != string(content) {
		t.Fatalf("content length = %d, want %d", len(got), len(content))
	}
}

func TestConcurrentChunkWrites(t *testing.T) {
	service := newService(t, newMemStore())
	first := bytes.Repeat([]byte{'a'}, int(ChunkSize))
	last := []byte("tail")
	content := append(append([]byte(nil), first...), last...)
	status, err := service.Create("concurrent.bin", int64(len(content)), "", sha256Hex(content))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	chunks := [][]byte{first, last}
	var wg sync.WaitGroup
	errs := make(chan error, len(chunks))
	for index := range chunks {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			_, err := service.WriteChunk(status.ID, int64(index), chunks[index])
			errs <- err
		}(index)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent WriteChunk: %v", err)
		}
	}
	if _, err := service.Complete(status.ID); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if got := readFile(t, service, status.ID); got != string(content) {
		t.Fatalf("content mismatch")
	}
}

// maxReadReader 记录单次 Read 申请的最大块大小，用来证明分片是流式读取的。
type maxReadReader struct {
	reader io.Reader
	max    int
}

func (r *maxReadReader) Read(p []byte) (int, error) {
	if len(p) > r.max {
		r.max = len(p)
	}
	return r.reader.Read(p)
}

func TestWriteChunkFromStreamsWithBoundedReads(t *testing.T) {
	service := newService(t, newMemStore())
	content := bytes.Repeat([]byte{'s'}, int(ChunkSize))
	status, err := service.Create("streamed.bin", int64(len(content)), "", sha256Hex(content))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	reader := &maxReadReader{reader: bytes.NewReader(content)}
	if _, err := service.WriteChunkFrom(status.ID, 0, reader); err != nil {
		t.Fatalf("WriteChunkFrom: %v", err)
	}
	if reader.max > 1<<20 {
		t.Fatalf("单次 Read 申请了 %d 字节，分片应使用有界缓冲流式写入", reader.max)
	}
	file, err := service.Complete(status.ID)
	if err != nil || file.State != StateReady {
		t.Fatalf("Complete = (%+v, %v)", file, err)
	}
}

func TestWriteChunkFromWrongLengthLeavesChunkMissing(t *testing.T) {
	service := newService(t, newMemStore())
	content := []byte("0123456789")
	status, err := service.Create("len.bin", int64(len(content)), "", sha256Hex(content))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := service.WriteChunkFrom(status.ID, 0, strings.NewReader("short")); !errors.Is(err, ErrChunkSize) {
		t.Fatalf("short body = %v, want ErrChunkSize", err)
	}
	if _, err := service.WriteChunkFrom(status.ID, 0, strings.NewReader(string(content)+"extra")); !errors.Is(err, ErrChunkSize) {
		t.Fatalf("long body = %v, want ErrChunkSize", err)
	}
	current, err := service.Status(status.ID)
	if err != nil || len(current.ReceivedChunks) != 0 {
		t.Fatalf("Status after wrong lengths = (%+v, %v), want no received chunks", current, err)
	}
	if _, err := service.WriteChunkFrom(status.ID, 0, strings.NewReader(string(content))); err != nil {
		t.Fatalf("WriteChunkFrom after wrong lengths: %v", err)
	}
	if _, err := service.Complete(status.ID); err != nil {
		t.Fatalf("Complete: %v", err)
	}
}

type readCountingReader struct {
	reads int
}

func (r *readCountingReader) Read([]byte) (int, error) {
	r.reads++
	return 0, errors.New("duplicate chunk body must not be read")
}

func TestWriteChunkFromSkipsDuplicateBody(t *testing.T) {
	service := newService(t, newMemStore())
	content := []byte("duplicate")
	status, err := service.Create("dup.bin", int64(len(content)), "", sha256Hex(content))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := service.WriteChunk(status.ID, 0, content); err != nil {
		t.Fatalf("WriteChunk: %v", err)
	}
	probe := &readCountingReader{}
	if _, err := service.WriteChunkFrom(status.ID, 0, probe); err != nil {
		t.Fatalf("duplicate WriteChunkFrom: %v", err)
	}
	if probe.reads != 0 {
		t.Fatalf("duplicate chunk body read %d times, want 0", probe.reads)
	}
}

type errorAfterReader struct {
	data []byte
	err  error
}

func (r *errorAfterReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, r.err
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}

func TestWriteChunkFromReadErrorLeavesChunkMissing(t *testing.T) {
	service := newService(t, newMemStore())
	content := []byte("0123456789")
	status, err := service.Create("readerr.bin", int64(len(content)), "", sha256Hex(content))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	body := &errorAfterReader{data: []byte("01234"), err: errors.New("连接中断")}
	if _, err := service.WriteChunkFrom(status.ID, 0, body); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("read error = %v, want ErrBadRequest", err)
	}
	current, err := service.Status(status.ID)
	if err != nil || len(current.ReceivedChunks) != 0 {
		t.Fatalf("Status after read error = (%+v, %v), want no received chunks", current, err)
	}
	if _, err := service.WriteChunkFrom(status.ID, 0, bytes.NewReader(content)); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if _, err := service.Complete(status.ID); err != nil {
		t.Fatalf("Complete: %v", err)
	}
}

func TestWriteFailureKeepsChunkMissing(t *testing.T) {
	store := newMemStore()
	service := newService(t, store)
	content := []byte("abc")
	status, err := service.Create("a.bin", 3, "", sha256Hex(content))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	store.writeErr = errors.New("disk full")
	if _, err := service.WriteChunk(status.ID, 0, content); !errors.Is(err, ErrStorage) {
		t.Fatalf("WriteChunk = %v, want ErrStorage", err)
	}
	store.writeErr = nil
	current, err := service.Status(status.ID)
	if err != nil || len(current.ReceivedChunks) != 0 {
		t.Fatalf("Status after failed write = (%+v, %v)", current, err)
	}
	if _, err := service.WriteChunk(status.ID, 0, content); err != nil {
		t.Fatalf("retry WriteChunk: %v", err)
	}
	if _, err := service.Complete(status.ID); err != nil {
		t.Fatalf("Complete after retry: %v", err)
	}
}

func TestConcurrentDuplicateChunkDoesNotOverwrite(t *testing.T) {
	store := &hookStore{memStore: newMemStore()}
	service := newService(t, store)
	content := []byte("0123456789")
	status, err := service.Create("dup-race.bin", int64(len(content)), "", sha256Hex(content))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	firstEntered := make(chan struct{})
	firstRelease := make(chan struct{})
	secondEntered := make(chan struct{})
	secondRelease := make(chan struct{})
	var firstOnce, secondOnce sync.Once
	releaseFirst := func() { firstOnce.Do(func() { close(firstRelease) }) }
	releaseSecond := func() { secondOnce.Do(func() { close(secondRelease) }) }
	defer releaseFirst()
	defer releaseSecond()
	var calls atomic.Int32
	store.writeUploadAt = func(string, int64, []byte) {
		switch calls.Add(1) {
		case 1:
			close(firstEntered)
			<-firstRelease
		case 2:
			close(secondEntered)
			<-secondRelease
		}
	}

	firstDone := make(chan error, 1)
	go func() {
		_, err := service.WriteChunkFrom(status.ID, 0, bytes.NewReader(content))
		firstDone <- err
	}()
	waitFor(t, "first WriteUploadAt", firstEntered)

	// 第一个分片还在写时，第二个同索引请求带着不同内容到达。
	secondDone := make(chan error, 1)
	go func() {
		_, err := service.WriteChunkFrom(status.ID, 0, strings.NewReader("XXXXXXXXXX"))
		secondDone <- err
	}()
	select {
	case <-secondEntered:
		releaseFirst()
		<-firstDone
		releaseSecond()
		<-secondDone
		t.Fatal("same-index concurrent retry wrote to staging while the first write was in flight")
	case <-time.After(200 * time.Millisecond):
	}

	releaseFirst()
	if err := <-firstDone; err != nil {
		t.Fatalf("first WriteChunkFrom: %v", err)
	}
	select {
	case err := <-secondDone:
		if err != nil {
			t.Fatalf("duplicate WriteChunkFrom: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("duplicate WriteChunkFrom did not finish after the first write")
	}
	if got := string(store.uploads[sessionIDFor(t, service, status.ID)]); got != string(content) {
		t.Fatalf("staging content = %q, want first chunk %q", got, content)
	}
}
