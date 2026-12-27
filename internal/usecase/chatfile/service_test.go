package chatfile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"sync"
	"testing"
	"time"
)

// memStore is an in-memory BlobStore for usecase tests.
type memStore struct {
	mu         sync.Mutex
	uploads    map[string][]byte
	blobs      map[string][]byte
	blobNames  map[string]string
	free       int64
	freeErr    error
	createErr  error
	writeErr   error
	promoteErr error
}

func newMemStore() *memStore {
	return &memStore{
		uploads:   make(map[string][]byte),
		blobs:     make(map[string][]byte),
		blobNames: make(map[string]string),
		free:      1 << 40,
	}
}

func (m *memStore) CreateUpload(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.createErr != nil {
		return m.createErr
	}
	m.uploads[id] = []byte{}
	return nil
}

func (m *memStore) WriteUploadAt(id string, offset int64, p []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.writeErr != nil {
		return m.writeErr
	}
	data, ok := m.uploads[id]
	if !ok {
		return os.ErrNotExist
	}
	need := int(offset) + len(p)
	if need > len(data) {
		grown := make([]byte, need)
		copy(grown, data)
		data = grown
	}
	copy(data[offset:], p)
	m.uploads[id] = data
	return nil
}

func (m *memStore) UploadSize(id string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.uploads[id]
	if !ok {
		return 0, os.ErrNotExist
	}
	return int64(len(data)), nil
}

type readSeekCloser struct {
	*bytes.Reader
}

func (readSeekCloser) Close() error { return nil }

func (m *memStore) OpenUpload(id string) (io.ReadSeekCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.uploads[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	return readSeekCloser{bytes.NewReader(data)}, nil
}

func (m *memStore) PromoteUpload(uploadID, hash, displayName string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.promoteErr != nil {
		return false, m.promoteErr
	}
	data, ok := m.uploads[uploadID]
	if !ok {
		return false, os.ErrNotExist
	}
	if existing, ok := m.blobs[hash]; ok {
		if len(existing) != len(data) {
			return false, errors.New("blob size mismatch")
		}
		delete(m.uploads, uploadID)
		return false, nil
	}
	m.blobs[hash] = append([]byte(nil), data...)
	m.blobNames[hash] = displayName
	delete(m.uploads, uploadID)
	return true, nil
}

func (m *memStore) DeleteUpload(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.uploads, id)
	return nil
}

func (m *memStore) BlobSize(hash string) (int64, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.blobs[hash]
	if !ok {
		return 0, false, nil
	}
	return int64(len(data)), true, nil
}

func (m *memStore) OpenBlob(hash string) (io.ReadSeekCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.blobs[hash]
	if !ok {
		return nil, os.ErrNotExist
	}
	return readSeekCloser{bytes.NewReader(data)}, nil
}

func (m *memStore) BlobUsage() (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var total int64
	for _, data := range m.blobs {
		total += int64(len(data))
	}
	return total, nil
}

func (m *memStore) ClearBlobs() (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var freed int64
	for hash, data := range m.blobs {
		freed += int64(len(data))
		delete(m.blobs, hash)
	}
	return freed, nil
}

func (m *memStore) StatPath(path string) (int64, time.Time, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	info, err := os.Stat(path)
	if err != nil {
		return 0, time.Time{}, false, err
	}
	return info.Size(), info.ModTime(), info.Mode().IsRegular(), nil
}

func (m *memStore) OpenPath(path string) (io.ReadSeekCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return os.Open(path)
}

func (m *memStore) FreeSpace() (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.free, m.freeErr
}

func newService(t *testing.T, store BlobStore) *Service {
	t.Helper()
	service, err := New(store)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return service
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func readFile(t *testing.T, service *Service, id string) string {
	t.Helper()
	opened, err := service.Open(id)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	data, err := io.ReadAll(opened.Reader)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if err := opened.Reader.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return string(data)
}
