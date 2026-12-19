// Package filestore keeps shared chat content. Completed blobs live in a
// persistent content-addressed directory; in-progress uploads live in a
// per-process staging directory that is cleaned when the process exits.
package filestore

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	blobsDirName   = "blobs"
	stagingDirName = "staging"
	blobNameLength = 64
)

// Store owns the persistent blob directory and one staging instance directory.
type Store struct {
	root        string
	blobsDir    string
	stagingRoot string
	dir         string
	instanceID  string

	// blobIndex caches hash → blob file name so OpenBlob/BlobSize/PromoteUpload
	// do not read the whole blobs directory every time. A lookup miss falls back
	// to a directory scan, which also picks up files added by another instance.
	blobMu    sync.RWMutex
	blobIndex map[string]string
	// blobDirModTime 是最近一次完整扫描 blobs 目录时的目录 mtime。未命中时
	// 目录没变就不用重新 ReadDir：同一个未知 hash 反复查询只多一次 stat。
	blobDirModTime time.Time

	// stageMu protects stageHandles, one reusable write handle per upload id.
	// The usecase serializes writes to one session; the handle's own mutex
	// keeps concurrent cancel/promote from racing with a write.
	stageMu      sync.Mutex
	stageHandles map[string]*stagingHandle
}

type stagingHandle struct {
	mu      sync.Mutex
	file    *os.File
	retired bool
}

// NewInstance prepares the persistent blob directory and a fresh staging
// directory for listenPort. Staging is scoped by port because another copy of
// the app (for example a dev copy using another port) shares the cache root but
// must not be able to delete this instance's in-progress uploads.
func NewInstance(root string, listenPort int) (*Store, error) {
	if listenPort <= 0 || listenPort > 65535 {
		return nil, fmt.Errorf("invalid staging port %d", listenPort)
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("create file store root: %w", err)
	}
	blobsDir := filepath.Join(root, blobsDirName)
	stagingRoot := filepath.Join(root, stagingDirName, strconv.Itoa(listenPort))
	if err := os.MkdirAll(blobsDir, 0o700); err != nil {
		return nil, fmt.Errorf("create blob dir: %w", err)
	}
	if err := os.MkdirAll(stagingRoot, 0o700); err != nil {
		return nil, fmt.Errorf("create staging root: %w", err)
	}
	id, err := newInstanceID()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(stagingRoot, id)
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create staging instance dir: %w", err)
	}
	return &Store{
		root:        root,
		blobsDir:    blobsDir,
		stagingRoot: stagingRoot,
		dir:         dir,
		instanceID:  id,
	}, nil
}

func newInstanceID() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("generate instance id: %w", err)
	}
	return hex.EncodeToString(buf[:]), nil
}

func isLowerHex(value string, length int) bool {
	if len(value) != length {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func isInstanceID(name string) bool {
	return isLowerHex(name, 32)
}

// blobHashFromName extracts the hash from either a legacy bare-hash blob
// name or a new "<hash>-<display name>" name.
func blobHashFromName(name string) (string, bool) {
	if isLowerHex(name, blobNameLength) {
		return name, true
	}
	if len(name) > blobNameLength+1 &&
		name[blobNameLength] == '-' &&
		isLowerHex(name[:blobNameLength], blobNameLength) {
		return name[:blobNameLength], true
	}
	return "", false
}

func isBlobName(name string) bool {
	_, ok := blobHashFromName(name)
	return ok
}

func (s *Store) uploadPath(uploadID string) string {
	return filepath.Join(s.dir, uploadID)
}

func (s *Store) blobPath(hash, displayName string) string {
	if displayName == "" {
		return filepath.Join(s.blobsDir, hash)
	}
	return filepath.Join(s.blobsDir, hash+"-"+displayName)
}

// findBlobPath locates the blob for hash regardless of whether it is stored
// under the legacy bare name or the named format. The in-memory index serves
// repeated lookups; a miss rescans only when the blobs directory changed since
// the last scan, so blobs written by another instance are still found without
// re-reading the directory for every unknown hash.
func (s *Store) findBlobPath(hash string) (string, error) {
	s.blobMu.RLock()
	name, ok := s.blobIndex[hash]
	s.blobMu.RUnlock()
	if ok {
		path := filepath.Join(s.blobsDir, name)
		if _, err := os.Stat(path); err == nil {
			return path, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			// 权限或 I/O 错误不是「blob 不存在」，不能让上层误以为可以重新上传。
			return "", err
		}
	}

	s.blobMu.Lock()
	defer s.blobMu.Unlock()
	info, err := os.Stat(s.blobsDir)
	if err != nil {
		return "", err
	}
	if info.ModTime().Equal(s.blobDirModTime) {
		return "", os.ErrNotExist
	}
	if err := s.rebuildBlobIndexLocked(); err != nil {
		return "", err
	}
	name, ok = s.blobIndex[hash]
	if !ok {
		return "", os.ErrNotExist
	}
	return filepath.Join(s.blobsDir, name), nil
}

// rebuildBlobIndexLocked rereads the blobs directory. Callers hold blobMu.
func (s *Store) rebuildBlobIndexLocked() error {
	info, err := os.Stat(s.blobsDir)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(s.blobsDir)
	if err != nil {
		return err
	}
	index := make(map[string]string, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		hash, ok := blobHashFromName(entry.Name())
		if !ok {
			continue
		}
		if _, exists := index[hash]; !exists {
			index[hash] = entry.Name()
		}
	}
	s.blobIndex = index
	s.blobDirModTime = info.ModTime()
	return nil
}

// getStagingHandle returns the reusable write handle for uploadID.
func (s *Store) getStagingHandle(uploadID string) *stagingHandle {
	s.stageMu.Lock()
	defer s.stageMu.Unlock()
	if handle, ok := s.stageHandles[uploadID]; ok {
		return handle
	}
	if s.stageHandles == nil {
		s.stageHandles = make(map[string]*stagingHandle)
	}
	handle := &stagingHandle{}
	s.stageHandles[uploadID] = handle
	return handle
}

// retireStagingHandle closes and forgets the cached handle before the staging
// file is removed or renamed. A write that already took the handle sees
// retired and does not reopen the file behind the remover's back.
func (s *Store) retireStagingHandle(uploadID string) {
	s.stageMu.Lock()
	handle := s.stageHandles[uploadID]
	delete(s.stageHandles, uploadID)
	s.stageMu.Unlock()
	if handle == nil {
		return
	}
	handle.mu.Lock()
	handle.retired = true
	if handle.file != nil {
		if err := handle.file.Close(); err != nil {
			slog.Warn("filestore: close staging handle", "upload", uploadID, "err", err)
		}
		handle.file = nil
	}
	handle.mu.Unlock()
}

// retireAllStagingHandles closes every cached write handle. RemoveInstance
// calls it so Windows can remove the staging directory.
func (s *Store) retireAllStagingHandles() {
	s.stageMu.Lock()
	handles := s.stageHandles
	s.stageHandles = nil
	s.stageMu.Unlock()
	for _, handle := range handles {
		handle.mu.Lock()
		handle.retired = true
		if handle.file != nil {
			if err := handle.file.Close(); err != nil {
				slog.Warn("filestore: close staging handle", "err", err)
			}
			handle.file = nil
		}
		handle.mu.Unlock()
	}
}

// CreateUpload makes an empty staging file for one upload session.
func (s *Store) CreateUpload(uploadID string) error {
	s.retireStagingHandle(uploadID)
	f, err := os.OpenFile(s.uploadPath(uploadID), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	return f.Close()
}

// WriteUploadAt writes p into the staging file at offset, growing it as needed.
// The write handle stays open for the upload session instead of reopening the
// file for every 16 MiB chunk.
func (s *Store) WriteUploadAt(uploadID string, offset int64, p []byte) error {
	if offset < 0 {
		return fmt.Errorf("negative write offset %d", offset)
	}
	handle := s.getStagingHandle(uploadID)
	handle.mu.Lock()
	defer handle.mu.Unlock()
	if handle.retired {
		return os.ErrNotExist
	}
	if handle.file == nil {
		f, err := os.OpenFile(s.uploadPath(uploadID), os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		handle.file = f
	}
	if _, err := handle.file.WriteAt(p, offset); err != nil {
		// Drop the possibly broken descriptor; a later write opens it again.
		if closeErr := handle.file.Close(); closeErr != nil {
			return errors.Join(err, closeErr)
		}
		handle.file = nil
		return err
	}
	return nil
}

// UploadSize returns the actual byte length of a staging upload.
func (s *Store) UploadSize(uploadID string) (int64, error) {
	info, err := os.Stat(s.uploadPath(uploadID))
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// OpenUpload opens a staging file for reading, used to verify its hash.
func (s *Store) OpenUpload(uploadID string) (io.ReadSeekCloser, error) {
	return os.Open(s.uploadPath(uploadID))
}

// DeleteUpload removes one staging file. A missing file is not an error.
func (s *Store) DeleteUpload(uploadID string) error {
	s.retireStagingHandle(uploadID)
	if err := os.Remove(s.uploadPath(uploadID)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// PromoteUpload moves a verified upload into the persistent blob directory.
// A new blob carries the display name from the first upload. When a blob
// already exists for hash under any name, it is kept and the staging file is
// discarded, so created reports whether a new blob appeared.
func (s *Store) PromoteUpload(uploadID, hash, displayName string) (bool, error) {
	if strings.ContainsAny(displayName, `/\`) || displayName == "." || displayName == ".." {
		return false, fmt.Errorf("invalid blob display name")
	}
	src := s.uploadPath(uploadID)
	if existing, err := s.findBlobPath(hash); err == nil {
		info, statErr := os.Stat(existing)
		if statErr != nil {
			return false, statErr
		}
		srcInfo, statErr := os.Stat(src)
		if statErr != nil {
			return false, statErr
		}
		if info.Size() != srcInfo.Size() {
			return false, fmt.Errorf("blob %s size %d does not match upload size %d", hash, info.Size(), srcInfo.Size())
		}
		if err := s.DeleteUpload(uploadID); err != nil {
			return false, err
		}
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	dst := s.blobPath(hash, displayName)
	// Windows cannot rename a file with an open handle; retire the cached
	// writer first, even though the usecase only promotes after writes stop.
	s.retireStagingHandle(uploadID)
	if err := os.Rename(src, dst); err != nil {
		return false, err
	}
	s.blobMu.Lock()
	if s.blobIndex == nil {
		s.blobIndex = make(map[string]string)
	}
	s.blobIndex[hash] = filepath.Base(dst)
	s.blobMu.Unlock()
	return true, nil
}

// BlobSize reports whether a completed blob exists and how large it is.
func (s *Store) BlobSize(hash string) (int64, bool, error) {
	path, err := s.findBlobPath(hash)
	if errors.Is(err, os.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if !info.Mode().IsRegular() {
		return 0, false, fmt.Errorf("blob %s is not a regular file", hash)
	}
	return info.Size(), true, nil
}

// OpenBlob opens a completed blob for reading.
func (s *Store) OpenBlob(hash string) (io.ReadSeekCloser, error) {
	path, err := s.findBlobPath(hash)
	if err != nil {
		return nil, err
	}
	return os.Open(path)
}

// BlobUsage sums the sizes of every completed blob, for the cache usage
// display at startup. Files that are not valid blob names are left alone and not counted.
func (s *Store) BlobUsage() (int64, error) {
	s.blobMu.Lock()
	defer s.blobMu.Unlock()
	info, err := os.Stat(s.blobsDir)
	if err != nil {
		return 0, err
	}
	entries, err := os.ReadDir(s.blobsDir)
	if err != nil {
		return 0, err
	}
	index := make(map[string]string, len(entries))
	var total int64
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		hash, ok := blobHashFromName(entry.Name())
		if !ok {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return 0, err
		}
		total += info.Size()
		if _, exists := index[hash]; !exists {
			index[hash] = entry.Name()
		}
	}
	s.blobIndex = index
	s.blobDirModTime = info.ModTime()
	return total, nil
}

// ClearBlobs deletes every completed blob and returns the freed byte count.
// Files that are not valid blob names are left alone.
func (s *Store) ClearBlobs() (int64, error) {
	s.blobMu.Lock()
	defer s.blobMu.Unlock()
	entries, err := os.ReadDir(s.blobsDir)
	if err != nil {
		return 0, err
	}
	var freed int64
	var errs []error
	for _, entry := range entries {
		if entry.IsDir() || !isBlobName(entry.Name()) {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil && !errors.Is(infoErr, os.ErrNotExist) {
			errs = append(errs, infoErr)
			continue
		}
		if err := os.Remove(filepath.Join(s.blobsDir, entry.Name())); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, err)
			}
			continue
		}
		if infoErr == nil {
			freed += info.Size()
		}
	}
	s.blobIndex = nil
	// 清空索引后目录 mtime 也要作废：清空失败（比如目录只读）时 mtime
	// 没变，若保留旧 mtime，下一次未命中会把仍存在的 blob 当成不存在。
	s.blobDirModTime = time.Time{}
	return freed, errors.Join(errs...)
}

// StatPath inspects a file outside the store, for Wails-linked source files.
func (s *Store) StatPath(path string) (int64, time.Time, bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, time.Time{}, false, err
	}
	return info.Size(), info.ModTime(), info.Mode().IsRegular(), nil
}

// OpenPath opens an external source file for reading.
func (s *Store) OpenPath(path string) (io.ReadSeekCloser, error) {
	return os.Open(path)
}

// FreeSpace reports the bytes available on the filesystem holding the store.
func (s *Store) FreeSpace() (int64, error) {
	return freeSpace(s.root)
}

// RemoveOtherInstances deletes stale staging directories of other instances
// for the same listening port. Persistent blobs and other port scopes are
// never touched. It should run only after this process owns the HTTP port.
func (s *Store) RemoveOtherInstances() error {
	var errs []error
	entries, err := os.ReadDir(s.stagingRoot)
	if err != nil {
		errs = append(errs, fmt.Errorf("read staging root: %w", err))
		return errors.Join(errs...)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() && name != s.instanceID && isInstanceID(name) {
			if err := os.RemoveAll(filepath.Join(s.stagingRoot, name)); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// RemoveInstance deletes this instance's staging directory. Completed blobs
// stay in the persistent cache. Calling it twice is fine.
func (s *Store) RemoveInstance() error {
	s.retireAllStagingHandles()
	if err := os.RemoveAll(s.dir); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
