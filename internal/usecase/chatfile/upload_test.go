package chatfile

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	domain "local/puffpin/internal/domain/chatfile"
)

func TestUploadFlow(t *testing.T) {
	store := newMemStore()
	service := newService(t, store)
	content := []byte("0123456789")
	hash := sha256Hex(content)

	status, err := service.Create(" 截图.png ", 10, "image/png", hash)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if !domain.ValidID(status.ID) {
		t.Fatalf("id = %q", status.ID)
	}
	if status.Name != "截图.png" || status.Size != 10 || status.State != StateUploading || status.Hash != hash {
		t.Fatalf("status = %+v", status)
	}
	if status.Chunks != 1 || status.ChunkSize != ChunkSize || len(status.ReceivedChunks) != 0 {
		t.Fatalf("chunk fields = %+v", status)
	}

	written, err := service.WriteChunk(status.ID, 0, content)
	if err != nil {
		t.Fatalf("WriteChunk: %v", err)
	}
	if len(written.ReceivedChunks) != 1 || written.ReceivedChunks[0] != 0 {
		t.Fatalf("received after write = %v", written.ReceivedChunks)
	}
	// A repeated chunk is a no-op; its bytes are not written again.
	dup, err := service.WriteChunk(status.ID, 0, []byte("XXXXXXXXXX"))
	if err != nil {
		t.Fatalf("duplicate WriteChunk: %v", err)
	}
	if len(dup.ReceivedChunks) != 1 {
		t.Fatalf("received after duplicate = %v", dup.ReceivedChunks)
	}
	if got := string(store.uploads[sessionIDFor(t, service, status.ID)]); got != string(content) {
		t.Fatalf("staging content = %q, want %q", got, content)
	}

	file, err := service.Complete(status.ID)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if file.State != StateReady || file.ModTime.IsZero() || file.Hash != hash {
		t.Fatalf("completed file = %+v", file)
	}
	if again, err := service.Complete(status.ID); err != nil || again.ID != file.ID {
		t.Fatalf("idempotent Complete = (%+v, %v)", again, err)
	}
	if got := readFile(t, service, status.ID); got != string(content) {
		t.Fatalf("content = %q", got)
	}
	ready, err := service.Status(status.ID)
	if err != nil || ready.State != StateReady || len(ready.ReceivedChunks) != 1 {
		t.Fatalf("ready status = (%+v, %v)", ready, err)
	}
	if _, err := service.WriteChunk(status.ID, 0, []byte("whatever")); err != nil {
		t.Fatalf("write to ready file should be an idempotent no-op: %v", err)
	}
	if _, err := service.ReadyFile(status.ID); err != nil {
		t.Fatalf("ReadyFile: %v", err)
	}

	// Removing the record leaves the persistent blob for future instant shares.
	if err := service.Cancel(status.ID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if _, err := service.ReadyFile(status.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ReadyFile after cancel = %v, want ErrNotFound", err)
	}
	if got := string(store.blobs[hash]); got != string(content) {
		t.Fatalf("persistent blob = %q", got)
	}
}

func TestZeroByteUpload(t *testing.T) {
	service := newService(t, newMemStore())
	status, err := service.Create("empty.txt", 0, "", sha256Hex(nil))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if status.Chunks != 0 || status.ChunkSize != ChunkSize {
		t.Fatalf("status = %+v", status)
	}
	if _, err := service.WriteChunk(status.ID, 0, []byte{}); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("WriteChunk on empty file = %v, want ErrBadRequest", err)
	}
	if _, err := service.Complete(status.ID); err != nil {
		t.Fatalf("Complete empty file: %v", err)
	}
	if got := readFile(t, service, status.ID); got != "" {
		t.Fatalf("empty file content = %q", got)
	}
}

func TestHashMismatchRejected(t *testing.T) {
	store := newMemStore()
	service := newService(t, store)
	content := []byte("actual content")
	status, err := service.Create("a.bin", int64(len(content)), "", sha256Hex([]byte("other content")))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := service.WriteChunk(status.ID, 0, content); err != nil {
		t.Fatalf("WriteChunk: %v", err)
	}
	if _, err := service.Complete(status.ID); !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("Complete = %v, want ErrHashMismatch", err)
	}
	if len(store.blobs) != 0 {
		t.Fatalf("mismatched content was promoted: %v", store.blobs)
	}
	current, err := service.Status(status.ID)
	if err != nil || current.State != StateUploading {
		t.Fatalf("status after mismatch = (%+v, %v)", current, err)
	}
	if err := service.Cancel(status.ID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if len(store.uploads) != 0 {
		t.Fatalf("staging upload left behind: %v", store.uploads)
	}
}

func TestSharedUploadSessionAndInstantShare(t *testing.T) {
	store := newMemStore()
	service := newService(t, store)
	content := []byte("shared content")
	hash := sha256Hex(content)

	first, err := service.Create("first.bin", int64(len(content)), "application/octet-stream", hash)
	if err != nil {
		t.Fatalf("first Create: %v", err)
	}
	second, err := service.Create("second.txt", int64(len(content)), "text/plain", hash)
	if err != nil {
		t.Fatalf("second Create: %v", err)
	}
	if second.ID == first.ID || second.State != StateUploading || second.Name != "second.txt" {
		t.Fatalf("second status = %+v", second)
	}

	// Uploading through one record updates the shared session for all records.
	if _, err := service.WriteChunk(second.ID, 0, content); err != nil {
		t.Fatalf("WriteChunk second: %v", err)
	}
	firstStatus, err := service.Status(first.ID)
	if err != nil || len(firstStatus.ReceivedChunks) != 1 {
		t.Fatalf("first status after shared chunk = (%+v, %v)", firstStatus, err)
	}
	if _, err := service.Complete(first.ID); err != nil {
		t.Fatalf("Complete first: %v", err)
	}
	secondReady, err := service.ReadyFile(second.ID)
	if err != nil || secondReady.Name != "second.txt" {
		t.Fatalf("second ReadyFile = (%+v, %v)", secondReady, err)
	}
	if got := readFile(t, service, second.ID); got != string(content) {
		t.Fatalf("second content = %q", got)
	}
	if len(store.blobs) != 1 {
		t.Fatalf("blob count = %d, want 1", len(store.blobs))
	}

	// Content already in the blob cache is an instant share: a fresh record
	// with the new request's name/mime, no upload session, no new bytes.
	third, err := service.Create("third.mp4", int64(len(content)), "video/mp4", hash)
	if err != nil {
		t.Fatalf("third Create: %v", err)
	}
	if third.State != StateReady || third.ID == first.ID || third.Name != "third.mp4" || third.Mime != "video/mp4" {
		t.Fatalf("instant share status = %+v", third)
	}
	if third.Chunks != 1 || len(third.ReceivedChunks) != 1 {
		t.Fatalf("instant share chunks = %+v", third)
	}
	if got := readFile(t, service, third.ID); got != string(content) {
		t.Fatalf("instant share content = %q", got)
	}
	if len(store.blobs) != 1 {
		t.Fatalf("blob count after instant share = %d, want 1", len(store.blobs))
	}
}

func TestBlobNameComesFromFirstUpload(t *testing.T) {
	store := newMemStore()
	service := newService(t, store)
	content := []byte("first upload wins")
	hash := sha256Hex(content)

	first, err := service.Create(
		"first?.pdf",
		int64(len(content)),
		"application/pdf",
		hash,
	)
	if err != nil {
		t.Fatalf("first Create: %v", err)
	}
	second, err := service.Create(
		"second.txt",
		int64(len(content)),
		"text/plain",
		hash,
	)
	if err != nil {
		t.Fatalf("second Create: %v", err)
	}
	if _, err := service.WriteChunk(second.ID, 0, content); err != nil {
		t.Fatalf("WriteChunk: %v", err)
	}
	// Complete through the second record; the first upload still names the blob.
	if _, err := service.Complete(second.ID); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if got := store.blobNames[hash]; got != "first_.pdf" {
		t.Fatalf("blob name = %q, want %q", got, "first_.pdf")
	}
	if first.Name != "first?.pdf" {
		t.Fatalf("original file name changed to %q", first.Name)
	}

	third, err := service.Create(
		"third.jpg",
		int64(len(content)),
		"image/jpeg",
		hash,
	)
	if err != nil {
		t.Fatalf("instant share Create: %v", err)
	}
	if third.State != StateReady {
		t.Fatalf("third state = %s, want ready", third.State)
	}
	if got := store.blobNames[hash]; got != "first_.pdf" {
		t.Fatalf("blob name after instant share = %q, want %q", got, "first_.pdf")
	}
}

func TestInstantShareAfterRestart(t *testing.T) {
	store := newMemStore()
	first := newService(t, store)
	content := []byte("survives restart")
	hash := sha256Hex(content)
	status, err := first.Create("a.bin", int64(len(content)), "", hash)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := first.WriteChunk(status.ID, 0, content); err != nil {
		t.Fatalf("WriteChunk: %v", err)
	}
	if _, err := first.Complete(status.ID); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	second := newService(t, store)
	result, err := second.Create("b.bin", int64(len(content)), "", hash)
	if err != nil {
		t.Fatalf("Create on restarted service: %v", err)
	}
	if result.State != StateReady {
		t.Fatalf("restarted instant share state = %s", result.State)
	}
	if got := readFile(t, second, result.ID); got != string(content) {
		t.Fatalf("restarted content = %q", got)
	}
}

func TestUploadValidationAndDiskWithoutTotalQuota(t *testing.T) {
	store := newMemStore()
	service := newService(t, store)
	hash := sha256Hex([]byte("x"))

	for _, tc := range []struct {
		name string
		size int64
		mime string
		hash string
		want error
	}{
		{"", 1, "", hash, ErrBadRequest},
		{"a/b", 1, "", hash, ErrBadRequest},
		{"a.bin", -1, "", hash, ErrBadRequest},
		{"a.bin", 1, "mime\x00bad", hash, ErrBadRequest},
		{"a.bin", 1, "", "not-a-hash", ErrBadRequest},
		{"a.bin", 1, "", strings.Repeat("A", 64), ErrBadRequest},
	} {
		if _, err := service.Create(tc.name, tc.size, tc.mime, tc.hash); !errors.Is(err, tc.want) {
			t.Errorf("Create(%q, %d, %q, %q) = %v, want %v", tc.name, tc.size, tc.mime, tc.hash, err, tc.want)
		}
	}

	store.free = 10
	if _, err := service.Create("big.bin", 11, "", sha256Hex([]byte("big"))); !errors.Is(err, ErrDiskFull) {
		t.Fatalf("Create with little disk = %v, want ErrDiskFull", err)
	}
	store.free = 1 << 40
	store.freeErr = errors.New("statfs failed")
	if _, err := service.Create("big.bin", 1, "", sha256Hex([]byte("y"))); !errors.Is(err, ErrStorage) {
		t.Fatalf("Create with statfs failure = %v, want ErrStorage", err)
	}
	store.freeErr = nil

	// There is no total cache quota or single-file limit: three distinct 8 GiB
	// uploads and one above the old 8 GiB limit succeed as long as disk allows.
	const eightGiB int64 = 8 << 30
	one, err := service.Create("one.bin", eightGiB, "", sha256Hex([]byte("one")))
	if err != nil {
		t.Fatalf("first 8 GiB: %v", err)
	}
	shared, err := service.Create("one-copy.bin", eightGiB, "", sha256Hex([]byte("one")))
	if err != nil {
		t.Fatalf("shared session: %v", err)
	}
	if shared.ID == one.ID {
		t.Fatal("shared session returned the same record id")
	}
	second, err := service.Create("two.bin", eightGiB, "", sha256Hex([]byte("two")))
	if err != nil {
		t.Fatalf("second 8 GiB: %v", err)
	}
	third, err := service.Create("three.bin", eightGiB, "", sha256Hex([]byte("three")))
	if err != nil {
		t.Fatalf("third 8 GiB without quota: %v", err)
	}
	overOldLimit, err := service.Create("over-old-limit.bin", eightGiB+1, "", sha256Hex([]byte("four")))
	if err != nil {
		t.Fatalf("above old 8 GiB limit: %v", err)
	}
	for _, id := range []string{one.ID, shared.ID, second.ID, third.ID, overOldLimit.ID} {
		if err := service.Cancel(id); err != nil {
			t.Fatalf("Cancel %s: %v", id, err)
		}
	}
	if len(store.uploads) != 0 {
		t.Fatalf("staging uploads left behind: %d", len(store.uploads))
	}
}

func TestCompleteIncompleteAndUnknownIDs(t *testing.T) {
	service := newService(t, newMemStore())
	hash := sha256Hex([]byte("abc"))
	status, err := service.Create("a.bin", 3, "", hash)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := service.Complete(status.ID); !errors.Is(err, ErrIncomplete) {
		t.Fatalf("Complete before chunks = %v, want ErrIncomplete", err)
	}
	if _, err := service.Status("not-a-valid-id"); !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("Status unknown id = %v", err)
	}
	if _, err := service.WriteChunk("not-a-valid-id", 0, []byte("x")); !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("WriteChunk unknown id = %v", err)
	}
	if _, err := service.Complete("not-a-valid-id"); !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("Complete unknown id = %v", err)
	}
	if err := service.Cancel("not-a-valid-id"); !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("Cancel unknown id = %v", err)
	}
}

func TestDiskSpaceReservationCountsActiveUploads(t *testing.T) {
	store := newMemStore()
	store.free = 100
	service := newService(t, store)
	first, err := service.Create("first.bin", 60, "", sha256Hex([]byte("first")))
	if err != nil {
		t.Fatalf("first Create: %v", err)
	}
	if _, err := service.Create("second.bin", 50, "", sha256Hex([]byte("second"))); !errors.Is(err, ErrDiskFull) {
		t.Fatalf("overcommitted Create = %v, want ErrDiskFull", err)
	}
	if err := service.Cancel(first.ID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	second, err := service.Create("second.bin", 50, "", sha256Hex([]byte("second")))
	if err != nil {
		t.Fatalf("Create after releasing reservation: %v", err)
	}
	if err := service.Cancel(second.ID); err != nil {
		t.Fatalf("Cancel second: %v", err)
	}
}

func TestSampledHashLargeUpload(t *testing.T) {
	store := newMemStore()
	service := newService(t, store)
	size := domain.SampledHashThreshold + 1
	content := make([]byte, size)
	for i := range content {
		content[i] = byte(i % 251)
	}
	const sampled = "c948f51245f23797ce39a4e0f95a3b220c876c2e7092a7ed099d8ab02c87cf99"
	digest, err := hashStagedFile(bytes.NewReader(content), size)
	if err != nil || digest != sampled {
		t.Fatalf("hashStagedFile sampled digest = (%s, %v), want %s", digest, err, sampled)
	}

	status, err := service.Create("large.bin", size, "", sampled)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	chunks := domain.ChunkCount(size)
	for index := int64(0); index < chunks; index++ {
		start := index * ChunkSize
		end := start + ChunkSize
		if end > size {
			end = size
		}
		if _, err := service.WriteChunk(status.ID, index, content[start:end]); err != nil {
			t.Fatalf("WriteChunk %d: %v", index, err)
		}
	}
	file, err := service.Complete(status.ID)
	if err != nil {
		t.Fatalf("Complete large sampled hash: %v", err)
	}
	if file.State != StateReady || file.Hash != sampled {
		t.Fatalf("completed file = %+v", file)
	}
	if len(store.blobs[sampled]) != int(size) {
		t.Fatalf("stored blob size = %d, want %d", len(store.blobs[sampled]), size)
	}

	// A full SHA-256 of the same bytes is not the sampler's claimed hash and
	// must be treated as a mismatch rather than promoted.
	wrong, err := service.Create("large-wrong.bin", size, "", sha256Hex(content))
	if err != nil {
		t.Fatalf("Create wrong hash: %v", err)
	}
	for index := int64(0); index < chunks; index++ {
		start := index * ChunkSize
		end := start + ChunkSize
		if end > size {
			end = size
		}
		if _, err := service.WriteChunk(wrong.ID, index, content[start:end]); err != nil {
			t.Fatalf("WriteChunk wrong %d: %v", index, err)
		}
	}
	if _, err := service.Complete(wrong.ID); !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("Complete with full SHA-256 for large file = %v, want ErrHashMismatch", err)
	}
	if err := service.Cancel(wrong.ID); err != nil {
		t.Fatalf("Cancel wrong: %v", err)
	}
}
