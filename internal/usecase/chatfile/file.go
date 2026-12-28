package chatfile

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"

	domain "local/puffpin/internal/domain/chatfile"
)

// RegisterLinked exposes an existing local file (chosen in the Wails window)
// without copying its bytes.
func (s *Service) RegisterLinked(path string) (File, error) {
	files, err := s.RegisterLinkedBatch([]string{path})
	if err != nil {
		return File{}, err
	}
	return files[0], nil
}

// RegisterLinkedBatch 先在锁外校验整批路径，再按选择顺序一次发布所有记录。
func (s *Service) RegisterLinkedBatch(paths []string) ([]File, error) {
	files := make([]File, len(paths))
	if len(paths) == 0 {
		return files, nil
	}
	for i, path := range paths {
		file, err := s.linkedMetadata(path)
		if err != nil {
			return nil, err
		}
		files[i] = file
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.sweepIdleLocked(now)
	for i, path := range paths {
		id, err := s.newRecordIDLocked()
		if err != nil {
			for _, file := range files[:i] {
				delete(s.records, file.ID)
			}
			return nil, err
		}
		files[i].ID = id
		s.records[id] = &fileRecord{
			File: files[i], linked: true, source: path, lastAccess: now,
		}
	}
	return files, nil
}

func (s *Service) linkedMetadata(path string) (File, error) {
	size, modTime, regular, err := s.store.StatPath(path)
	if err != nil || !regular {
		return File{}, fmt.Errorf("%w: %s", ErrSource, path)
	}
	name, ok := domain.CleanName(filepath.Base(path))
	if !ok {
		return File{}, ErrBadRequest
	}
	mimeType, ok := domain.CleanMime(mime.TypeByExtension(strings.ToLower(filepath.Ext(path))))
	if !ok {
		mimeType = domain.DefaultMime
	}

	return File{
		Name: name, Mime: mimeType, Size: size, State: StateReady, ModTime: modTime,
	}, nil
}

// ReadyFile returns a ready file's metadata for the WS broadcast.
func (s *Service) ReadyFile(id string) (File, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.sweepIdleLocked(now)
	rec, ok := s.records[id]
	if !ok || rec.State != StateReady {
		return File{}, ErrNotFound
	}
	rec.lastAccess = now
	return rec.File, nil
}

// OpenedFile is a ready file opened for reading. The caller closes Reader.
type OpenedFile struct {
	File
	Reader io.ReadSeekCloser
}

// Open opens a ready file for download. Uploaded files read the persistent
// blob identified by hash; linked source files are checked against the size
// and modification time recorded at registration.
func (s *Service) Open(id string) (OpenedFile, error) {
	s.mu.Lock()
	now := s.now()
	s.sweepIdleLocked(now)
	rec, ok := s.records[id]
	if !ok || rec.State != StateReady {
		s.mu.Unlock()
		return OpenedFile{}, ErrNotFound
	}
	file := rec.File
	linked := rec.linked
	source := rec.source
	rec.lastAccess = now
	s.mu.Unlock()

	if linked {
		size, modTime, regular, err := s.store.StatPath(source)
		if err != nil || !regular || size != file.Size || !modTime.Equal(file.ModTime) {
			return OpenedFile{}, ErrGone
		}
		reader, err := s.store.OpenPath(source)
		if err != nil {
			return OpenedFile{}, ErrGone
		}
		return OpenedFile{File: file, Reader: reader}, nil
	}
	reader, err := s.store.OpenBlob(file.Hash)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return OpenedFile{}, ErrNotFound
		}
		return OpenedFile{}, fmt.Errorf("%w: open blob: %v", ErrStorage, err)
	}
	return OpenedFile{File: file, Reader: reader}, nil
}
