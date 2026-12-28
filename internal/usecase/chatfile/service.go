package chatfile

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	domain "local/puffpin/internal/domain/chatfile"
)

// Re-exported domain rules for the HTTP and Wails boundaries.
const (
	ChunkSize      = domain.ChunkSize
	StateUploading = domain.StateUploading
	StateReady     = domain.StateReady
)

type (
	State = domain.State
	File  = domain.File
)

const (
	// uploadIdleTimeout releases abandoned upload sessions (and their staging)
	// after this much time without a create, status, chunk or complete call.
	uploadIdleTimeout = 30 * time.Minute
	// recordIdleTimeout bounds the in-memory record map for finished content.
	recordIdleTimeout = 24 * time.Hour
)

// ValidID exposes the file id rule to the HTTP and WS layers.
func ValidID(id string) bool { return domain.ValidID(id) }

var (
	// ErrBadRequest reports an invalid name, size, mime type, hash or chunk index.
	ErrBadRequest = errors.New("invalid file request")
	// ErrDiskFull reports a filesystem without room for the declared size.
	ErrDiskFull = errors.New("disk full")
	// ErrUploadNotFound reports an unknown or linked id for upload operations.
	ErrUploadNotFound = errors.New("upload not found")
	// ErrChunkSize reports a chunk body with the wrong length.
	ErrChunkSize = errors.New("chunk size mismatch")
	// ErrIncomplete reports a complete call whose file is not fully written.
	ErrIncomplete = errors.New("upload incomplete")
	// ErrHashMismatch reports content that does not match its claimed SHA-256.
	ErrHashMismatch = errors.New("file hash mismatch")
	// ErrStorage reports a filesystem failure.
	ErrStorage = errors.New("file storage failure")
	// ErrNotFound reports an unknown or not-ready file.
	ErrNotFound = errors.New("file not found")
	// ErrGone reports a linked source file that was moved or changed.
	ErrGone = errors.New("source file gone")
	// ErrSource reports a linked source file that cannot be registered.
	ErrSource = errors.New("source file unavailable")
	// ErrBadURL reports a download URL that is not http(s).
	ErrBadURL = errors.New("invalid download url")
	// ErrCacheBusy reports a cache clear while uploads are still in progress.
	ErrCacheBusy = errors.New("cache busy")
	// ErrPathBusy reports a second download targeting a save path that already
	// has an active task.
	ErrPathBusy     = errors.New("download path busy")
	ErrDownloadBusy = errors.New("download URL busy")
)

// BlobStore is the storage port implemented by the filestore repo. It keeps
// in-progress uploads in a staging area and completed content in a persistent
// content-addressed cache keyed by SHA-256.
type BlobStore interface {
	CreateUpload(uploadID string) error
	WriteUploadAt(uploadID string, offset int64, p []byte) error
	UploadSize(uploadID string) (int64, error)
	OpenUpload(uploadID string) (io.ReadSeekCloser, error)
	PromoteUpload(uploadID, hash, displayName string) (created bool, err error)
	DeleteUpload(uploadID string) error

	BlobSize(hash string) (int64, bool, error)
	OpenBlob(hash string) (io.ReadSeekCloser, error)
	BlobUsage() (int64, error)
	ClearBlobs() (int64, error)

	StatPath(path string) (int64, time.Time, bool, error)
	OpenPath(path string) (io.ReadSeekCloser, error)
	FreeSpace() (int64, error)
}

type fileRecord struct {
	File
	linked     bool
	source     string
	session    *uploadSession
	lastAccess time.Time
}

type contentKey struct {
	hash string
	size int64
}

// Service tracks uploading and ready files for the lifetime of the process.
// Completed blob bytes are kept by the store across restarts; records and
// upload sessions themselves are in memory.
type Service struct {
	mu             sync.Mutex
	store          BlobStore
	records        map[string]*fileRecord
	sessions       map[string]*uploadSession
	sessionsByHash map[contentKey]*uploadSession
	storedBytes    int64
	reservedBytes  int64
	// clearing 在 ClearCache 扫盘期间为 true，阻止新上传会话进来。
	clearing bool
	// blobVersion 在持久 blob 集合变化时递增（Complete 新增 blob、ClearCache
	// 清空）。Create 在锁外做 BlobSize/FreeSpace 前记下它，重新拿锁后值变了
	// 就说明快照过期，需要重读。
	blobVersion uint64
	now         func() time.Time
}

// New builds a Service and loads the persistent blob usage for cache stats.
func New(store BlobStore) (*Service, error) {
	usage, err := store.BlobUsage()
	if err != nil {
		return nil, fmt.Errorf("read blob usage: %w", err)
	}
	return &Service{
		store:          store,
		records:        make(map[string]*fileRecord),
		sessions:       make(map[string]*uploadSession),
		sessionsByHash: make(map[contentKey]*uploadSession),
		storedBytes:    usage,
		now:            time.Now,
	}, nil
}

func newID() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("%w: generate id: %v", ErrStorage, err)
	}
	return hex.EncodeToString(buf[:]), nil
}

func (s *Service) newRecordIDLocked() (string, error) {
	for {
		id, err := newID()
		if err != nil {
			return "", err
		}
		if _, exists := s.records[id]; !exists {
			return id, nil
		}
	}
}

func (s *Service) newSessionIDLocked() (string, error) {
	for {
		id, err := newID()
		if err != nil {
			return "", err
		}
		if _, exists := s.sessions[id]; !exists {
			return id, nil
		}
	}
}

// releaseSessionLocked 只释放会话索引和预留空间。调用方负责文件记录和暂存文件。
func (s *Service) releaseSessionLocked(session *uploadSession) {
	delete(s.sessions, session.ID)
	key := contentKey{hash: session.Hash, size: session.Size}
	if s.sessionsByHash[key] == session {
		delete(s.sessionsByHash, key)
	}
	s.reservedBytes -= session.Size
}

// sweepIdleLocked 清理闲置上传及其暂存文件。已就绪的文件只清理内存记录，保留磁盘缓存。
func (s *Service) sweepIdleLocked(now time.Time) {
	for _, session := range s.sessions {
		if session.Completing || now.Sub(session.LastActivity) < uploadIdleTimeout {
			continue
		}
		for recordID := range session.Records {
			delete(s.records, recordID)
		}
		if err := s.store.DeleteUpload(session.ID); err != nil {
			slog.Warn("chat: delete idle upload failed", "upload", session.ID, "err", err)
		}
		s.releaseSessionLocked(session)
	}
	for id, rec := range s.records {
		if rec.session != nil || now.Sub(rec.lastAccess) < recordIdleTimeout {
			continue
		}
		delete(s.records, id)
	}
}

func (s *Service) newReadyRecordLocked(name, mimeType string, size int64, hash string) (*fileRecord, error) {
	id, err := s.newRecordIDLocked()
	if err != nil {
		return nil, err
	}
	rec := &fileRecord{
		File: File{
			ID:      id,
			Name:    name,
			Mime:    mimeType,
			Size:    size,
			Hash:    hash,
			State:   StateReady,
			ModTime: s.now(),
		},
		lastAccess: s.now(),
	}
	s.records[id] = rec
	return rec, nil
}

func (s *Service) newUploadRecordLocked(session *uploadSession, name, mimeType string) (*fileRecord, error) {
	id, err := s.newRecordIDLocked()
	if err != nil {
		return nil, err
	}
	rec := &fileRecord{
		File: File{
			ID:    id,
			Name:  name,
			Mime:  mimeType,
			Size:  session.Size,
			Hash:  session.Hash,
			State: StateUploading,
		},
		session:    session,
		lastAccess: s.now(),
	}
	s.records[id] = rec
	session.Records[id] = rec
	return rec, nil
}

// CacheUsage reports the bytes held by the persistent blob cache.
func (s *Service) CacheUsage() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepIdleLocked(s.now())
	return s.storedBytes
}

// ClearCache deletes every persistent blob. Ready records that referenced
// cached blobs stop being downloadable; callers must warn the user. It refuses
// while upload sessions are still active.
func (s *Service) ClearCache() (int64, error) {
	s.mu.Lock()
	s.sweepIdleLocked(s.now())
	if s.clearing || len(s.sessions) > 0 {
		s.mu.Unlock()
		return 0, ErrCacheBusy
	}
	// 清盘期间不再持 s.mu：新上传被 clearing 挡在 Create 入口，其它只读
	// 查询（Status/CacheUsage/Open 的记录查询）继续可用。
	s.clearing = true
	s.mu.Unlock()

	freed, err := s.store.ClearBlobs()
	usage, usageErr := s.store.BlobUsage()

	s.mu.Lock()
	s.blobVersion++
	if usageErr != nil {
		if err == nil {
			err = fmt.Errorf("read blob usage: %w", usageErr)
		}
	} else {
		s.storedBytes = usage
	}
	s.clearing = false
	s.mu.Unlock()

	if err != nil {
		return 0, fmt.Errorf("%w: clear cache: %v", ErrStorage, err)
	}
	return freed, nil
}
