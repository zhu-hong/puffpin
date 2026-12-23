package chatfile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	domain "local/unfurl/internal/domain/chatfile"
)

// UploadStatus is the state of one upload record. ReceivedChunks lists the
// indexes already stored; chunks may arrive in any order.
type UploadStatus struct {
	File
	Chunks         int64
	ChunkSize      int64
	ReceivedChunks []int64
}

type uploadSession struct {
	// writeMu 允许多个分片并发写入（读锁），Complete 校验前取写锁。
	// 分片可以同时从网络流入，校验和 promote 又不会和在途写入重叠。
	writeMu sync.RWMutex
	// indexLocks 串行化同一分片索引的并发重传；不同索引各用各的锁，可以
	// 同时写。map 本身由 s.mu 保护。
	indexLocks map[int64]*sync.Mutex

	ID              string
	Hash            string
	Size            int64
	Received        []bool
	ReceivedCount   int64
	BlobDisplayName string
	Completing      bool
	Done            chan struct{}
	Records         map[string]*fileRecord
	LastActivity    time.Time
}

func allChunks(count int64) []int64 {
	out := make([]int64, 0, count)
	for i := int64(0); i < count; i++ {
		out = append(out, i)
	}
	return out
}

func receivedChunks(received []bool) []int64 {
	out := make([]int64, 0)
	for i, ok := range received {
		if ok {
			out = append(out, int64(i))
		}
	}
	return out
}

func statusOf(rec *fileRecord) UploadStatus {
	chunks := domain.ChunkCount(rec.Size)
	status := UploadStatus{
		File:           rec.File,
		Chunks:         chunks,
		ChunkSize:      ChunkSize,
		ReceivedChunks: make([]int64, 0),
	}
	if rec.State == StateReady {
		status.ReceivedChunks = allChunks(chunks)
		return status
	}
	if rec.session != nil {
		status.ReceivedChunks = receivedChunks(rec.session.Received)
	}
	return status
}

// Create registers a file record for content identified by SHA-256 + size.
// When completed content already exists it returns a ready record without
// copying bytes (秒传). When the same content is still uploading it attaches a
// new record to that upload session and reports the already received chunks.
func (s *Service) Create(rawName string, size int64, rawMime, hash string) (UploadStatus, error) {
	name, ok := domain.CleanName(rawName)
	if !ok {
		return UploadStatus{}, ErrBadRequest
	}
	if size < 0 {
		return UploadStatus{}, ErrBadRequest
	}
	mimeType, ok := domain.CleanMime(rawMime)
	if !ok {
		return UploadStatus{}, ErrBadRequest
	}
	if !domain.ValidHash(hash) {
		return UploadStatus{}, ErrBadRequest
	}

	key := contentKey{hash: hash, size: size}
	for {
		s.mu.Lock()
		now := s.now()
		s.sweepIdleLocked(now)
		if s.clearing {
			s.mu.Unlock()
			return UploadStatus{}, ErrCacheBusy
		}
		version := s.blobVersion
		s.mu.Unlock()

		// BlobSize 未命中时可能扫描整个 blobs 目录，FreeSpace 也是系统调用；
		// 两者都在锁外做，不能挡住其它上传和状态查询。
		blobSize, exists, err := s.store.BlobSize(hash)
		if err != nil {
			return UploadStatus{}, fmt.Errorf("%w: stat blob: %v", ErrStorage, err)
		}
		if exists && blobSize != size {
			return UploadStatus{}, fmt.Errorf("%w: cached blob %s is %d bytes, request is %d", ErrStorage, hash, blobSize, size)
		}
		free := int64(0)
		if !exists {
			free, err = s.store.FreeSpace()
			if err != nil {
				return UploadStatus{}, fmt.Errorf("%w: free space: %v", ErrStorage, err)
			}
		}

		s.mu.Lock()
		now = s.now()
		s.sweepIdleLocked(now)
		if s.clearing {
			s.mu.Unlock()
			return UploadStatus{}, ErrCacheBusy
		}
		if s.blobVersion != version {
			// 锁外做 I/O 期间 blob 集合变了（别的上传完成或缓存清空），
			// exists/free 快照已经过期，重新读一次。
			s.mu.Unlock()
			continue
		}
		if exists {
			rec, err := s.newReadyRecordLocked(name, mimeType, size, hash)
			if err != nil {
				s.mu.Unlock()
				return UploadStatus{}, err
			}
			status := statusOf(rec)
			s.mu.Unlock()
			return status, nil
		}
		if session, ok := s.sessionsByHash[key]; ok {
			session.LastActivity = now
			rec, err := s.newUploadRecordLocked(session, name, mimeType)
			if err != nil {
				s.mu.Unlock()
				return UploadStatus{}, err
			}
			status := statusOf(rec)
			s.mu.Unlock()
			return status, nil
		}
		if s.reservedBytes > free || size > free-s.reservedBytes {
			s.mu.Unlock()
			return UploadStatus{}, ErrDiskFull
		}

		sessionID, err := s.newSessionIDLocked()
		if err != nil {
			s.mu.Unlock()
			return UploadStatus{}, err
		}
		chunks := domain.ChunkCount(size)
		if err := s.store.CreateUpload(sessionID); err != nil {
			s.mu.Unlock()
			return UploadStatus{}, fmt.Errorf("%w: create upload: %v", ErrStorage, err)
		}
		session := &uploadSession{
			ID:              sessionID,
			Hash:            hash,
			Size:            size,
			Received:        make([]bool, int(chunks)),
			Records:         make(map[string]*fileRecord),
			BlobDisplayName: domain.BlobDisplayName(name),
			LastActivity:    now,
		}
		rec, err := s.newUploadRecordLocked(session, name, mimeType)
		if err != nil {
			if deleteErr := s.store.DeleteUpload(sessionID); deleteErr != nil {
				err = errors.Join(err, fmt.Errorf("%w: delete upload: %v", ErrStorage, deleteErr))
			}
			s.mu.Unlock()
			return UploadStatus{}, err
		}
		s.sessions[sessionID] = session
		s.sessionsByHash[key] = session
		s.reservedBytes += size
		status := statusOf(rec)
		s.mu.Unlock()
		return status, nil
	}
}

// Status returns the current upload state of a recorded file.
func (s *Service) Status(id string) (UploadStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.sweepIdleLocked(now)
	rec, ok := s.records[id]
	if !ok || rec.linked {
		return UploadStatus{}, ErrUploadNotFound
	}
	rec.lastAccess = now
	return statusOf(rec), nil
}

// WriteChunk 从内存写入一个分片，是给已经持有字节的调用方用的
// WriteChunkFrom 包装。
func (s *Service) WriteChunk(id string, index int64, data []byte) (UploadStatus, error) {
	return s.WriteChunkFrom(id, index, bytes.NewReader(data))
}

// WriteChunkFrom 把 body 流式写到 staging 文件的固定偏移。请求体不会整片读进
// 内存，只复用一个有界缓冲。分片可以任意顺序到达；重复分片直接返回成功且
// 不读 body。已经就绪的记录再写入也是无操作，避免共享会话 promote 后的重试
// 报错。
func (s *Service) WriteChunkFrom(id string, index int64, body io.Reader) (UploadStatus, error) {
	s.mu.Lock()
	now := s.now()
	s.sweepIdleLocked(now)
	rec, ok := s.records[id]
	if !ok || rec.linked {
		s.mu.Unlock()
		return UploadStatus{}, ErrUploadNotFound
	}
	if rec.State == StateReady {
		rec.lastAccess = now
		status := statusOf(rec)
		s.mu.Unlock()
		return status, nil
	}
	session := rec.session
	if session == nil {
		s.mu.Unlock()
		return UploadStatus{}, fmt.Errorf("%w: missing upload session", ErrStorage)
	}
	if chunks := domain.ChunkCount(rec.Size); index < 0 || index >= chunks {
		s.mu.Unlock()
		return UploadStatus{}, ErrBadRequest
	}
	if session.Received[int(index)] {
		rec.lastAccess = now
		session.LastActivity = now
		status := statusOf(rec)
		s.mu.Unlock()
		return status, nil
	}
	s.mu.Unlock()

	// 同一会话的分片并发写用读锁，Complete 的写锁会等所有在途分片结束。
	// 读锁只拦 Complete，不挡其它会话和 Status/Open/Create 这些全局操作。
	session.writeMu.RLock()
	defer session.writeMu.RUnlock()

	s.mu.Lock()
	now = s.now()
	s.sweepIdleLocked(now)
	rec, ok = s.records[id]
	if !ok || rec.linked || rec.session != session {
		s.mu.Unlock()
		return UploadStatus{}, ErrUploadNotFound
	}
	chunks := domain.ChunkCount(rec.Size)
	if index < 0 || index >= chunks {
		s.mu.Unlock()
		return UploadStatus{}, ErrBadRequest
	}
	if rec.State == StateReady {
		rec.lastAccess = now
		status := statusOf(rec)
		s.mu.Unlock()
		return status, nil
	}
	if session.Received[int(index)] {
		rec.lastAccess = now
		session.LastActivity = now
		status := statusOf(rec)
		s.mu.Unlock()
		return status, nil
	}
	if session.indexLocks == nil {
		session.indexLocks = make(map[int64]*sync.Mutex)
	}
	indexLock := session.indexLocks[index]
	if indexLock == nil {
		indexLock = &sync.Mutex{}
		session.indexLocks[index] = indexLock
	}
	rec.lastAccess = now
	session.LastActivity = now
	s.mu.Unlock()

	// 同一索引的重传等前一个写完后再判断是不是重复分片；不同索引不互相等。
	indexLock.Lock()
	defer indexLock.Unlock()

	s.mu.Lock()
	now = s.now()
	s.sweepIdleLocked(now)
	rec, ok = s.records[id]
	if !ok || rec.linked || rec.session != session {
		s.mu.Unlock()
		return UploadStatus{}, ErrUploadNotFound
	}
	if rec.State == StateReady {
		rec.lastAccess = now
		status := statusOf(rec)
		s.mu.Unlock()
		return status, nil
	}
	if session.Received[int(index)] {
		rec.lastAccess = now
		session.LastActivity = now
		status := statusOf(rec)
		s.mu.Unlock()
		return status, nil
	}
	expected, ok := domain.ChunkLength(rec.Size, index)
	if !ok {
		s.mu.Unlock()
		return UploadStatus{}, ErrBadRequest
	}
	rec.lastAccess = now
	session.LastActivity = now
	s.mu.Unlock()

	if err := writeChunkFromReader(s.store, session.ID, index*ChunkSize, expected, body); err != nil {
		s.mu.Lock()
		_, stillThere := s.records[id]
		s.mu.Unlock()
		if !stillThere {
			return UploadStatus{}, ErrUploadNotFound
		}
		return UploadStatus{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok = s.records[id]
	if !ok || rec.linked || rec.session != session {
		return UploadStatus{}, ErrUploadNotFound
	}
	if rec.State == StateReady {
		return statusOf(rec), nil
	}
	if !session.Received[int(index)] {
		session.Received[int(index)] = true
		session.ReceivedCount++
	}
	rec.lastAccess = s.now()
	session.LastActivity = rec.lastAccess
	return statusOf(rec), nil
}

// chunkWriteBufferSize 限制流式写分片时的内存占用。一个分片是 16 MiB，
// 整片读进内存会让峰值堆内存乘以并发上传数。
const chunkWriteBufferSize = 64 << 10

// writeChunkFromReader 从 body 精确读 want 字节写到 staging 的 offset，再确认
// body 已经结束。长度不对返回 ErrChunkSize，读错误返回 ErrBadRequest，写盘失败
// 返回 ErrStorage。调用方只在本函数返回 nil 后才把分片标为已收到。
func writeChunkFromReader(store BlobStore, uploadID string, offset, want int64, body io.Reader) error {
	buf := make([]byte, chunkWriteBufferSize)
	remaining := want
	for remaining > 0 {
		size := int64(len(buf))
		if size > remaining {
			size = remaining
		}
		n, err := io.ReadFull(body, buf[:size])
		if n > 0 {
			if writeErr := store.WriteUploadAt(uploadID, offset, buf[:n]); writeErr != nil {
				return fmt.Errorf("%w: write chunk: %v", ErrStorage, writeErr)
			}
			offset += int64(n)
			remaining -= int64(n)
		}
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				return ErrChunkSize
			}
			return fmt.Errorf("%w: read chunk: %v", ErrBadRequest, err)
		}
	}
	// 读满之后多探一个字节，请求体比预期长同样是 ErrChunkSize。
	var extra [1]byte
	for {
		n, err := body.Read(extra[:])
		if n > 0 {
			return ErrChunkSize
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("%w: read chunk: %v", ErrBadRequest, err)
		}
	}
}

// hashStagedFile hashes the full file for small uploads, or only the sampled
// ranges for large uploads. Both sides use the same domain-separated preamble
// and range plan for the sampled digest.
func hashStagedFile(reader io.ReadSeeker, size int64) (string, error) {
	hasher := sha256.New()
	if domain.UsesSampledHash(size) {
		if _, err := hasher.Write(domain.SampledHashPreamble(size)); err != nil {
			return "", err
		}
		// 每个采样段只有几 KiB；复用同一块缓冲，避免每段分配一次 32 KiB。
		buf := make([]byte, domain.HashSampleSize)
		for _, span := range domain.SampleHashRanges(size) {
			if _, err := reader.Seek(span.Offset, io.SeekStart); err != nil {
				return "", err
			}
			n, err := io.CopyBuffer(hasher, io.LimitReader(reader, span.Length), buf)
			if err != nil {
				return "", err
			}
			if n != span.Length {
				return "", io.ErrUnexpectedEOF
			}
		}
	} else if _, err := io.Copy(hasher, reader); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// hashUpload verifies a staging file with the same digest rule the browser used
// (full SHA-256 at or below the threshold, sampled SHA-256 above it).
func (s *Service) hashUpload(uploadID string, size int64, expected string) error {
	reader, err := s.store.OpenUpload(uploadID)
	if err != nil {
		return fmt.Errorf("%w: open upload: %v", ErrStorage, err)
	}
	digest, hashErr := hashStagedFile(reader, size)
	closeErr := reader.Close()
	if hashErr != nil {
		if closeErr != nil {
			return errors.Join(fmt.Errorf("%w: read upload: %v", ErrStorage, hashErr), fmt.Errorf("%w: close upload: %v", ErrStorage, closeErr))
		}
		return fmt.Errorf("%w: read upload: %v", ErrStorage, hashErr)
	}
	if closeErr != nil {
		return fmt.Errorf("%w: close upload: %v", ErrStorage, closeErr)
	}
	if digest != expected {
		return ErrHashMismatch
	}
	return nil
}

// Complete verifies all chunks, checks the full or sampled SHA-256 on the
// server and promotes the staged bytes into the persistent blob cache. Every
// record sharing the upload session becomes ready together. Concurrent callers
// wait for the one verification in flight and then see the ready state.
func (s *Service) Complete(id string) (File, error) {
	for {
		s.mu.Lock()
		now := s.now()
		s.sweepIdleLocked(now)
		rec, ok := s.records[id]
		if !ok || rec.linked {
			s.mu.Unlock()
			return File{}, ErrUploadNotFound
		}
		if rec.State == StateReady {
			rec.lastAccess = now
			file := rec.File
			s.mu.Unlock()
			return file, nil
		}
		session := rec.session
		if session == nil {
			s.mu.Unlock()
			return File{}, fmt.Errorf("%w: missing upload session", ErrStorage)
		}
		if session.Completing {
			done := session.Done
			s.mu.Unlock()
			<-done
			continue
		}
		if session.ReceivedCount != int64(len(session.Received)) {
			s.mu.Unlock()
			return File{}, ErrIncomplete
		}
		actual, err := s.store.UploadSize(session.ID)
		if err != nil {
			s.mu.Unlock()
			return File{}, fmt.Errorf("%w: stat upload: %v", ErrStorage, err)
		}
		if actual != session.Size {
			s.mu.Unlock()
			return File{}, ErrIncomplete
		}
		expectedHash := session.Hash
		uploadID := session.ID
		size := session.Size
		blobDisplayName := session.BlobDisplayName
		done := make(chan struct{})
		session.Completing = true
		session.Done = done
		session.LastActivity = now
		s.mu.Unlock()

		// 等所有在途分片释放读锁后再校验，避免校验和 promote 期间还有分片写盘。
		session.writeMu.Lock()
		verifyErr := s.hashUpload(uploadID, size, expectedHash)
		created := false
		if verifyErr == nil {
			created, verifyErr = s.store.PromoteUpload(uploadID, expectedHash, blobDisplayName)
			if verifyErr != nil {
				verifyErr = fmt.Errorf("%w: promote upload: %v", ErrStorage, verifyErr)
			}
		}
		session.writeMu.Unlock()

		s.mu.Lock()
		current, ok := s.sessions[uploadID]
		if !ok {
			close(done)
			s.mu.Unlock()
			return File{}, fmt.Errorf("%w: upload session disappeared", ErrStorage)
		}
		current.Completing = false
		current.Done = nil
		current.LastActivity = s.now()
		if verifyErr != nil {
			if len(current.Records) == 0 {
				// 所有记录在校验期间被取消：清掉这个再也没人引用的上传会话。
				delete(s.sessions, uploadID)
				key := contentKey{hash: current.Hash, size: current.Size}
				if s.sessionsByHash[key] == current {
					delete(s.sessionsByHash, key)
				}
				s.reservedBytes -= current.Size
				if err := s.store.DeleteUpload(uploadID); err != nil {
					verifyErr = errors.Join(verifyErr, fmt.Errorf("%w: delete upload: %v", ErrStorage, err))
				}
			}
			close(done)
			s.mu.Unlock()
			return File{}, verifyErr
		}
		if created {
			s.storedBytes += current.Size
			s.blobVersion++
		}
		s.reservedBytes -= current.Size
		now = s.now()
		for _, shared := range current.Records {
			shared.State = StateReady
			shared.ModTime = now
			shared.Hash = current.Hash
			shared.session = nil
			shared.lastAccess = now
		}
		delete(s.sessions, uploadID)
		key := contentKey{hash: current.Hash, size: current.Size}
		if s.sessionsByHash[key] == current {
			delete(s.sessionsByHash, key)
		}
		// 校验期间调用方取消了这个记录：其它共享记录照常就绪，但这个 id
		// 已经不在 records 里，不能再返回一个随后查不到的成功结果。
		if s.records[id] != rec {
			close(done)
			s.mu.Unlock()
			return File{}, ErrUploadNotFound
		}
		result := rec.File
		result.State = StateReady
		result.ModTime = now
		result.Hash = current.Hash
		close(done)
		s.mu.Unlock()
		return result, nil
	}
}

// Cancel forgets one file record. Removing an in-progress record deletes its
// staging upload when no record still references it. Removing a ready record
// leaves the persistent blob cache for instant sharing.
func (s *Service) Cancel(id string) error {
	s.mu.Lock()
	now := s.now()
	s.sweepIdleLocked(now)
	rec, ok := s.records[id]
	if !ok {
		s.mu.Unlock()
		return ErrUploadNotFound
	}
	if rec.linked {
		delete(s.records, id)
		s.mu.Unlock()
		return nil
	}
	if rec.session != nil {
		session := rec.session
		delete(session.Records, rec.ID)
		delete(s.records, rec.ID)
		if len(session.Records) > 0 {
			session.LastActivity = now
		}
		var deleteUploadID string
		if len(session.Records) == 0 && !session.Completing {
			deleteUploadID = session.ID
			delete(s.sessions, session.ID)
			key := contentKey{hash: session.Hash, size: session.Size}
			if s.sessionsByHash[key] == session {
				delete(s.sessionsByHash, key)
			}
			s.reservedBytes -= session.Size
		}
		s.mu.Unlock()
		if deleteUploadID != "" {
			if err := s.store.DeleteUpload(deleteUploadID); err != nil {
				return fmt.Errorf("%w: delete upload: %v", ErrStorage, err)
			}
		}
		return nil
	}
	delete(s.records, id)
	s.mu.Unlock()
	return nil
}
