package filestore

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

const (
	testUploadID   = "0123456789abcdef0123456789abcdef"
	testHashA      = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	testHashB      = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	testListenPort = 12138
)

func readAll(t *testing.T, reader io.ReadCloser) string {
	t.Helper()
	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return string(data)
}

func TestUploadStagingLifecycle(t *testing.T) {
	store, err := NewInstance(t.TempDir(), testListenPort)
	if err != nil {
		t.Fatalf("NewInstance: %v", err)
	}
	if err := store.CreateUpload(testUploadID); err != nil {
		t.Fatalf("CreateUpload: %v", err)
	}
	if err := store.CreateUpload(testUploadID); err == nil {
		t.Fatal("duplicate CreateUpload succeeded")
	}
	if err := store.WriteUploadAt(testUploadID, 0, []byte("hello")); err != nil {
		t.Fatalf("WriteUploadAt 0: %v", err)
	}
	// Out-of-order writes are allowed; WriteAt fills the gap sparsely.
	if err := store.WriteUploadAt(testUploadID, 10, []byte("world")); err != nil {
		t.Fatalf("WriteUploadAt 10: %v", err)
	}
	if err := store.WriteUploadAt(testUploadID, 0, []byte("HELLO")); err != nil {
		t.Fatalf("WriteUploadAt overwrite: %v", err)
	}
	size, err := store.UploadSize(testUploadID)
	if err != nil || size != 15 {
		t.Fatalf("UploadSize = (%d, %v), want 15", size, err)
	}
	reader, err := store.OpenUpload(testUploadID)
	if err != nil {
		t.Fatalf("OpenUpload: %v", err)
	}
	content := readAll(t, reader)
	if content[:5] != "HELLO" || content[10:] != "world" {
		t.Fatalf("content = %q", content)
	}

	if err := store.DeleteUpload(testUploadID); err != nil {
		t.Fatalf("DeleteUpload: %v", err)
	}
	if err := store.DeleteUpload(testUploadID); err != nil {
		t.Fatalf("DeleteUpload twice: %v", err)
	}
	if _, err := store.UploadSize(testUploadID); !os.IsNotExist(err) {
		t.Fatalf("UploadSize after delete = %v, want not exist", err)
	}
	if err := store.WriteUploadAt(testUploadID, -1, []byte("x")); err == nil {
		t.Fatal("negative offset accepted")
	}
}

func TestPromoteUploadPersistsBlob(t *testing.T) {
	root := t.TempDir()
	store, err := NewInstance(root, testListenPort)
	if err != nil {
		t.Fatalf("NewInstance: %v", err)
	}
	if err := store.CreateUpload(testUploadID); err != nil {
		t.Fatalf("CreateUpload: %v", err)
	}
	if err := store.WriteUploadAt(testUploadID, 0, []byte("persisted")); err != nil {
		t.Fatalf("WriteUploadAt: %v", err)
	}
	created, err := store.PromoteUpload(testUploadID, testHashA, "")
	if err != nil || !created {
		t.Fatalf("PromoteUpload = (%v, %v), want (true, nil)", created, err)
	}
	if _, err := store.UploadSize(testUploadID); !os.IsNotExist(err) {
		t.Fatalf("staging file still exists: %v", err)
	}
	size, exists, err := store.BlobSize(testHashA)
	if err != nil || !exists || size != 9 {
		t.Fatalf("BlobSize = (%d, %v, %v), want (9, true, nil)", size, exists, err)
	}
	blob, err := store.OpenBlob(testHashA)
	if err != nil {
		t.Fatalf("OpenBlob: %v", err)
	}
	if got := readAll(t, blob); got != "persisted" {
		t.Fatalf("blob content = %q", got)
	}
	if _, exists, err := store.BlobSize(testHashB); err != nil || exists {
		t.Fatalf("BlobSize missing = (%v, %v), want false", exists, err)
	}

	// Promoting the same content again discards the duplicate staging file.
	if err := store.CreateUpload(testUploadID); err != nil {
		t.Fatalf("second CreateUpload: %v", err)
	}
	if err := store.WriteUploadAt(testUploadID, 0, []byte("persisted")); err != nil {
		t.Fatalf("second WriteUploadAt: %v", err)
	}
	created, err = store.PromoteUpload(testUploadID, testHashA, "")
	if err != nil || created {
		t.Fatalf("duplicate PromoteUpload = (%v, %v), want (false, nil)", created, err)
	}
	if _, err := store.UploadSize(testUploadID); !os.IsNotExist(err) {
		t.Fatalf("duplicate staging file still exists: %v", err)
	}

	// A blob whose size differs from the upload is treated as corruption.
	if err := store.CreateUpload(testUploadID); err != nil {
		t.Fatalf("third CreateUpload: %v", err)
	}
	if err := store.WriteUploadAt(testUploadID, 0, []byte("short")); err != nil {
		t.Fatalf("third WriteUploadAt: %v", err)
	}
	if _, err := store.PromoteUpload(testUploadID, testHashA, ""); err == nil {
		t.Fatal("PromoteUpload accepted a size mismatch")
	}

	usage, err := store.BlobUsage()
	if err != nil || usage != 9 {
		t.Fatalf("BlobUsage = (%d, %v), want 9", usage, err)
	}
	if err := store.RemoveInstance(); err != nil {
		t.Fatalf("RemoveInstance: %v", err)
	}

	// A new process instance sees the completed blob without any staging data.
	next, err := NewInstance(root, testListenPort)
	if err != nil {
		t.Fatalf("second NewInstance: %v", err)
	}
	if size, exists, err := next.BlobSize(testHashA); err != nil || !exists || size != 9 {
		t.Fatalf("persisted BlobSize = (%d, %v, %v)", size, exists, err)
	}
	if usage, err := next.BlobUsage(); err != nil || usage != 9 {
		t.Fatalf("persisted BlobUsage = (%d, %v)", usage, err)
	}
}

func TestStorePathAndFreeSpace(t *testing.T) {
	store, err := NewInstance(t.TempDir(), testListenPort)
	if err != nil {
		t.Fatalf("NewInstance: %v", err)
	}
	path := filepath.Join(t.TempDir(), "source.txt")
	if err := os.WriteFile(path, []byte("source"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	size, _, regular, err := store.StatPath(path)
	if err != nil || size != 6 || !regular {
		t.Fatalf("StatPath = (%d, %v, %v)", size, regular, err)
	}
	reader, err := store.OpenPath(path)
	if err != nil {
		t.Fatalf("OpenPath: %v", err)
	}
	if got := readAll(t, reader); got != "source" {
		t.Fatalf("OpenPath content = %q", got)
	}
	if _, _, _, err := store.StatPath(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("StatPath on missing file returned no error")
	}
	if _, err := store.FreeSpace(); err != nil {
		t.Fatalf("FreeSpace: %v", err)
	}
}

func TestPromoteUploadUsesFirstDisplayName(t *testing.T) {
	root := t.TempDir()
	store, err := NewInstance(root, testListenPort)
	if err != nil {
		t.Fatalf("NewInstance: %v", err)
	}
	content := []byte("named blob")
	if err := store.CreateUpload(testUploadID); err != nil {
		t.Fatalf("CreateUpload: %v", err)
	}
	if err := store.WriteUploadAt(testUploadID, 0, content); err != nil {
		t.Fatalf("WriteUploadAt: %v", err)
	}
	created, err := store.PromoteUpload(testUploadID, testHashA, "报告-最终.pdf")
	if err != nil || !created {
		t.Fatalf("PromoteUpload = (%v, %v), want (true, nil)", created, err)
	}

	wantName := testHashA + "-报告-最终.pdf"
	entries, err := os.ReadDir(store.blobsDir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != wantName {
		t.Fatalf("blob entries = %v, want only %q", blobEntryNames(entries), wantName)
	}
	if size, exists, err := store.BlobSize(testHashA); err != nil || !exists || size != int64(len(content)) {
		t.Fatalf("BlobSize = (%d, %v, %v)", size, exists, err)
	}
	blob, err := store.OpenBlob(testHashA)
	if err != nil {
		t.Fatalf("OpenBlob: %v", err)
	}
	if got := readAll(t, blob); got != string(content) {
		t.Fatalf("blob content = %q", got)
	}

	// A later upload of the same content may carry another name, but the
	// first display name stays and no second file is created.
	if err := store.CreateUpload(testUploadID); err != nil {
		t.Fatalf("second CreateUpload: %v", err)
	}
	if err := store.WriteUploadAt(testUploadID, 0, content); err != nil {
		t.Fatalf("second WriteUploadAt: %v", err)
	}
	created, err = store.PromoteUpload(testUploadID, testHashA, "别的名字.txt")
	if err != nil || created {
		t.Fatalf("duplicate PromoteUpload = (%v, %v), want (false, nil)", created, err)
	}
	entries, err = os.ReadDir(store.blobsDir)
	if err != nil {
		t.Fatalf("second ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != wantName {
		t.Fatalf("blob entries after duplicate = %v, want only %q", blobEntryNames(entries), wantName)
	}
}

func TestNamedAndLegacyBlobsShareLookupUsageAndClear(t *testing.T) {
	root := t.TempDir()
	store, err := NewInstance(root, testListenPort)
	if err != nil {
		t.Fatalf("NewInstance: %v", err)
	}
	legacyContent := []byte("legacy blob")
	if err := os.WriteFile(filepath.Join(store.blobsDir, testHashA), legacyContent, 0o600); err != nil {
		t.Fatalf("write legacy blob: %v", err)
	}
	namedContent := []byte("named blob")
	if err := store.CreateUpload(testUploadID); err != nil {
		t.Fatalf("CreateUpload: %v", err)
	}
	if err := store.WriteUploadAt(testUploadID, 0, namedContent); err != nil {
		t.Fatalf("WriteUploadAt: %v", err)
	}
	if _, err := store.PromoteUpload(testUploadID, testHashB, "notes.txt"); err != nil {
		t.Fatalf("PromoteUpload: %v", err)
	}

	for _, tc := range []struct {
		hash string
		want string
	}{
		{testHashA, string(legacyContent)},
		{testHashB, string(namedContent)},
	} {
		size, exists, err := store.BlobSize(tc.hash)
		if err != nil || !exists || size != int64(len(tc.want)) {
			t.Fatalf("BlobSize(%s) = (%d, %v, %v)", tc.hash, size, exists, err)
		}
		blob, err := store.OpenBlob(tc.hash)
		if err != nil {
			t.Fatalf("OpenBlob(%s): %v", tc.hash, err)
		}
		if got := readAll(t, blob); got != tc.want {
			t.Fatalf("OpenBlob(%s) = %q, want %q", tc.hash, got, tc.want)
		}
	}

	usage, err := store.BlobUsage()
	if err != nil {
		t.Fatalf("BlobUsage: %v", err)
	}
	if want := int64(len(legacyContent) + len(namedContent)); usage != want {
		t.Fatalf("BlobUsage = %d, want %d", usage, want)
	}

	// Promoting new content for a legacy bare-hash blob discards staging and
	// must not create a second file with a display name.
	if err := store.CreateUpload(testUploadID); err != nil {
		t.Fatalf("legacy reuse CreateUpload: %v", err)
	}
	if err := store.WriteUploadAt(testUploadID, 0, legacyContent); err != nil {
		t.Fatalf("legacy reuse WriteUploadAt: %v", err)
	}
	created, err := store.PromoteUpload(testUploadID, testHashA, "later.txt")
	if err != nil || created {
		t.Fatalf("legacy reuse PromoteUpload = (%v, %v), want (false, nil)", created, err)
	}
	entries, err := os.ReadDir(store.blobsDir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, entry := range entries {
		if entry.Name() == testHashA+"-later.txt" {
			t.Fatal("legacy blob gained a second named file")
		}
	}
	if _, exists, err := store.BlobSize(testHashA); err != nil || !exists {
		t.Fatalf("legacy blob missing after reuse: (%v, %v)", exists, err)
	}

	keepName := "keep.txt"
	if err := os.WriteFile(filepath.Join(store.blobsDir, keepName), []byte("keep"), 0o600); err != nil {
		t.Fatalf("write keep: %v", err)
	}
	freed, err := store.ClearBlobs()
	if err != nil {
		t.Fatalf("ClearBlobs: %v", err)
	}
	if want := int64(len(legacyContent) + len(namedContent)); freed != want {
		t.Fatalf("ClearBlobs freed = %d, want %d", freed, want)
	}
	entries, err = os.ReadDir(store.blobsDir)
	if err != nil {
		t.Fatalf("ReadDir after clear: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != keepName {
		t.Fatalf("entries after clear = %v, want only %q", blobEntryNames(entries), keepName)
	}
	if usage, err := store.BlobUsage(); err != nil || usage != 0 {
		t.Fatalf("BlobUsage after clear = (%d, %v), want 0", usage, err)
	}
}

func blobEntryNames(entries []os.DirEntry) []string {
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestRemoveOtherInstancesKeepsBlobs(t *testing.T) {
	root := t.TempDir()
	first, err := NewInstance(root, testListenPort)
	if err != nil {
		t.Fatalf("first NewInstance: %v", err)
	}
	second, err := NewInstance(root, testListenPort)
	if err != nil {
		t.Fatalf("second NewInstance: %v", err)
	}
	if first.instanceID == second.instanceID {
		t.Fatal("two instances share an id")
	}
	if err := first.CreateUpload(testUploadID); err != nil {
		t.Fatalf("first CreateUpload: %v", err)
	}
	if err := first.WriteUploadAt(testUploadID, 0, []byte("blob")); err != nil {
		t.Fatalf("first WriteUploadAt: %v", err)
	}
	if _, err := first.PromoteUpload(testUploadID, testHashA, ""); err != nil {
		t.Fatalf("first PromoteUpload: %v", err)
	}
	if err := first.CreateUpload(testUploadID); err != nil {
		t.Fatalf("first staging CreateUpload: %v", err)
	}

	if err := second.RemoveOtherInstances(); err != nil {
		t.Fatalf("RemoveOtherInstances: %v", err)
	}
	if _, err := os.Stat(first.dir); !os.IsNotExist(err) {
		t.Fatalf("first staging dir still exists: %v", err)
	}
	if _, err := os.Stat(second.dir); err != nil {
		t.Fatalf("second staging dir was removed: %v", err)
	}
	if _, exists, err := second.BlobSize(testHashA); err != nil || !exists {
		t.Fatalf("persistent blob was removed: (%v, %v)", exists, err)
	}

	if err := second.RemoveInstance(); err != nil {
		t.Fatalf("RemoveInstance: %v", err)
	}
	if err := second.RemoveInstance(); err != nil {
		t.Fatalf("RemoveInstance twice: %v", err)
	}
	if _, err := os.Stat(second.dir); !os.IsNotExist(err) {
		t.Fatalf("second staging dir still exists: %v", err)
	}
}

func TestRemoveOtherInstancesIsScopedToPort(t *testing.T) {
	root := t.TempDir()
	mainStore, err := NewInstance(root, 12138)
	if err != nil {
		t.Fatalf("main NewInstance: %v", err)
	}
	otherPort, err := NewInstance(root, 12151)
	if err != nil {
		t.Fatalf("other port NewInstance: %v", err)
	}
	if err := mainStore.CreateUpload(testUploadID); err != nil {
		t.Fatalf("main CreateUpload: %v", err)
	}
	if err := mainStore.WriteUploadAt(testUploadID, 0, []byte("live upload")); err != nil {
		t.Fatalf("main WriteUploadAt: %v", err)
	}

	// A copy on another port must not delete this port's live staging files.
	if err := otherPort.RemoveOtherInstances(); err != nil {
		t.Fatalf("other port RemoveOtherInstances: %v", err)
	}
	if _, err := os.Stat(mainStore.dir); err != nil {
		t.Fatalf("other port cleanup removed live staging: %v", err)
	}
	reader, err := mainStore.OpenUpload(testUploadID)
	if err != nil {
		t.Fatalf("live upload no longer readable: %v", err)
	}
	if got := readAll(t, reader); got != "live upload" {
		t.Fatalf("live upload content = %q", got)
	}

	// Same-port cleanup still removes stale sibling instances and keeps its own.
	sibling, err := NewInstance(root, 12138)
	if err != nil {
		t.Fatalf("sibling NewInstance: %v", err)
	}
	if err := mainStore.RemoveOtherInstances(); err != nil {
		t.Fatalf("main RemoveOtherInstances: %v", err)
	}
	if _, err := os.Stat(sibling.dir); !os.IsNotExist(err) {
		t.Fatalf("same-port sibling staging dir still exists: %v", err)
	}
	if _, err := os.Stat(mainStore.dir); err != nil {
		t.Fatalf("main staging dir was removed: %v", err)
	}
	if _, err := os.Stat(otherPort.dir); err != nil {
		t.Fatalf("other port staging was removed: %v", err)
	}
}

func TestBlobLookupUsesIndexAndPicksUpExternalFiles(t *testing.T) {
	root := t.TempDir()
	store, err := NewInstance(root, testListenPort)
	if err != nil {
		t.Fatalf("NewInstance: %v", err)
	}
	if err := store.CreateUpload(testUploadID); err != nil {
		t.Fatalf("CreateUpload: %v", err)
	}
	if err := store.WriteUploadAt(testUploadID, 0, []byte("one")); err != nil {
		t.Fatalf("WriteUploadAt: %v", err)
	}
	if _, err := store.PromoteUpload(testUploadID, testHashA, "one.txt"); err != nil {
		t.Fatalf("PromoteUpload: %v", err)
	}
	if size, exists, err := store.BlobSize(testHashA); err != nil || !exists || size != 3 {
		t.Fatalf("BlobSize(A) = (%d, %v, %v), want (3, true, nil)", size, exists, err)
	}

	// 另一个实例往共享缓存目录里写了 blob，当前实例的索引还没有它。
	external := filepath.Join(store.blobsDir, testHashB+"-other.txt")
	if err := os.WriteFile(external, []byte("two"), 0o600); err != nil {
		t.Fatalf("write external blob: %v", err)
	}
	if size, exists, err := store.BlobSize(testHashB); err != nil || !exists || size != 3 {
		t.Fatalf("BlobSize(B) = (%d, %v, %v), want (3, true, nil)", size, exists, err)
	}

	// 文件被别的进程删掉后，缓存不能留下命中。
	if err := os.Remove(external); err != nil {
		t.Fatalf("remove external blob: %v", err)
	}
	if _, exists, err := store.BlobSize(testHashB); err != nil || exists {
		t.Fatalf("BlobSize(B) after external delete = (exists %v, %v), want (false, nil)", exists, err)
	}

	if _, err := store.ClearBlobs(); err != nil {
		t.Fatalf("ClearBlobs: %v", err)
	}
	if _, exists, err := store.BlobSize(testHashA); err != nil || exists {
		t.Fatalf("BlobSize(A) after clear = (exists %v, %v), want (false, nil)", exists, err)
	}
}

func TestClearBlobsPartialFailureCountsOnlyDeletedBytes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod 不能阻止 Windows 删除文件")
	}
	store, err := NewInstance(t.TempDir(), testListenPort)
	if err != nil {
		t.Fatalf("NewInstance: %v", err)
	}
	first := filepath.Join(store.blobsDir, testHashA+"-a.txt")
	second := filepath.Join(store.blobsDir, testHashB+"-b.txt")
	if err := os.WriteFile(first, []byte("aaa"), 0o600); err != nil {
		t.Fatalf("write first blob: %v", err)
	}
	if err := os.WriteFile(second, []byte("bbbb"), 0o600); err != nil {
		t.Fatalf("write second blob: %v", err)
	}
	if err := os.Chmod(store.blobsDir, 0o500); err != nil {
		t.Fatalf("chmod blobs dir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(store.blobsDir, 0o700) })

	freed, clearErr := store.ClearBlobs()
	if clearErr == nil {
		t.Fatal("ClearBlobs succeeded on a read-only directory")
	}
	if freed != 0 {
		t.Fatalf("freed = %d, want 0 when every removal failed", freed)
	}

	if err := os.Chmod(store.blobsDir, 0o700); err != nil {
		t.Fatalf("restore blobs dir: %v", err)
	}
	freed, clearErr = store.ClearBlobs()
	if clearErr != nil || freed != 7 {
		t.Fatalf("ClearBlobs after restore = (%d, %v), want (7, nil)", freed, clearErr)
	}
}

func TestWriteUploadAtReusesStagingHandle(t *testing.T) {
	store, err := NewInstance(t.TempDir(), testListenPort)
	if err != nil {
		t.Fatalf("NewInstance: %v", err)
	}
	if err := store.CreateUpload(testUploadID); err != nil {
		t.Fatalf("CreateUpload: %v", err)
	}
	if err := store.WriteUploadAt(testUploadID, 0, []byte("a")); err != nil {
		t.Fatalf("WriteUploadAt first: %v", err)
	}
	handle := store.getStagingHandle(testUploadID)
	handle.mu.Lock()
	first := handle.file
	handle.mu.Unlock()
	if first == nil {
		t.Fatal("first write did not keep a staging handle open")
	}
	if err := store.WriteUploadAt(testUploadID, 1, []byte("b")); err != nil {
		t.Fatalf("WriteUploadAt second: %v", err)
	}
	handle.mu.Lock()
	same := handle.file == first
	handle.mu.Unlock()
	if !same {
		t.Fatal("second write reopened the staging file instead of reusing the handle")
	}

	if err := store.DeleteUpload(testUploadID); err != nil {
		t.Fatalf("DeleteUpload: %v", err)
	}
	handle.mu.Lock()
	closed := handle.file == nil
	retired := handle.retired
	handle.mu.Unlock()
	if !closed || !retired {
		t.Fatalf("DeleteUpload left the handle open (file nil=%v retired=%v)", closed, retired)
	}
	if err := store.WriteUploadAt(testUploadID, 0, []byte("x")); err == nil {
		t.Fatal("WriteUploadAt succeeded after the upload was deleted")
	}
	if _, err := os.Stat(store.uploadPath(testUploadID)); !os.IsNotExist(err) {
		t.Fatalf("staging file reappeared after delete: %v", err)
	}
}

func TestBlobLookupMissDoesNotRescanUnchangedDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod 不能阻止 Windows 读取目录")
	}
	store, err := NewInstance(t.TempDir(), testListenPort)
	if err != nil {
		t.Fatalf("NewInstance: %v", err)
	}
	// 第一次未命中会建好索引并记下目录 mtime。
	if _, exists, err := store.BlobSize(testHashA); err != nil || exists {
		t.Fatalf("first miss = (exists %v, %v), want (false, nil)", exists, err)
	}
	if err := os.Chmod(store.blobsDir, 0o000); err != nil {
		t.Fatalf("chmod blobs dir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(store.blobsDir, 0o700) })

	// 目录 mtime 没变，未命中只能多一次 stat，不能再 ReadDir（这里会失败）。
	if _, exists, err := store.BlobSize(testHashA); err != nil || exists {
		t.Fatalf("second miss = (exists %v, %v), want (false, nil) without rescanning", exists, err)
	}
}

func TestBlobLookupRecoversAfterFailedClear(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod 不能阻止 Windows 删除文件")
	}
	store, err := NewInstance(t.TempDir(), testListenPort)
	if err != nil {
		t.Fatalf("NewInstance: %v", err)
	}
	blob := filepath.Join(store.blobsDir, testHashA+"-a.txt")
	if err := os.WriteFile(blob, []byte("aaa"), 0o600); err != nil {
		t.Fatalf("write blob: %v", err)
	}
	if size, exists, err := store.BlobSize(testHashA); err != nil || !exists || size != 3 {
		t.Fatalf("BlobSize before clear = (%d, %v, %v), want (3, true, nil)", size, exists, err)
	}
	if err := os.Chmod(store.blobsDir, 0o500); err != nil {
		t.Fatalf("chmod blobs dir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(store.blobsDir, 0o700) })
	if _, err := store.ClearBlobs(); err == nil {
		t.Fatal("ClearBlobs succeeded on a read-only directory")
	}
	if err := os.Chmod(store.blobsDir, 0o700); err != nil {
		t.Fatalf("restore blobs dir: %v", err)
	}
	if size, exists, err := store.BlobSize(testHashA); err != nil || !exists || size != 3 {
		t.Fatalf("BlobSize after failed clear = (%d, %v, %v), want (3, true, nil)", size, exists, err)
	}
}

func TestBlobLookupSurfacesStatError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod 不能阻止 Windows 访问目录")
	}
	store, err := NewInstance(t.TempDir(), testListenPort)
	if err != nil {
		t.Fatalf("NewInstance: %v", err)
	}
	blob := filepath.Join(store.blobsDir, testHashA+"-a.txt")
	if err := os.WriteFile(blob, []byte("aaa"), 0o600); err != nil {
		t.Fatalf("write blob: %v", err)
	}
	// 第一次命中会把索引和目录 mtime 建好；后面 stat 会因目录不可进入而报错。
	if size, exists, err := store.BlobSize(testHashA); err != nil || !exists || size != 3 {
		t.Fatalf("BlobSize = (%d, %v, %v), want (3, true, nil)", size, exists, err)
	}
	if err := os.Chmod(store.blobsDir, 0o000); err != nil {
		t.Fatalf("chmod blobs dir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(store.blobsDir, 0o700) })
	if _, _, err := store.BlobSize(testHashA); err == nil {
		t.Fatal("BlobSize hid the stat error as a missing blob")
	}
}
