// Package subscriptions persists 暴风资源 subscriptions in one JSON file. It is
// the only place that knows the file format; the usecase sees subscriptions.
package subscriptions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"local/puffpin/internal/domain/bfzy"
	"local/puffpin/internal/usecase/subscription"
)

const fileVersion = 2

// Store loads and writes subscriptions.json. A failed load is sticky: every
// method returns that error and the file is never overwritten.
type Store struct {
	mu   sync.Mutex
	path string
	subs []subscription.Subscription
	err  error
	// raw 是最近一次读取或写入的文件内容；fileInfo 是那次读到的文件状态。
	// 读路径先 stat 比较它，未变就不再全量读盘；另一个实例的写是原子
	// rename，落盘后 inode 或 mtime 会变，下一次读自然重读。
	raw      []byte
	fileInfo os.FileInfo
}

var _ subscription.Store = (*Store)(nil)

// NewStore loads path, creating its directory when needed. A missing file is
// an empty list; a malformed file puts the store in a failed state.
func NewStore(path string) *Store {
	store := &Store{path: path}
	store.load()
	return store
}

// List returns copies of every subscription in display order.
func (s *Store) List() ([]subscription.Subscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshLocked(); err != nil {
		return nil, err
	}
	out := make([]subscription.Subscription, len(s.subs))
	for i, sub := range s.subs {
		out[i] = clone(sub)
	}
	return out, nil
}

// Get returns one subscription and whether it exists.
func (s *Store) Get(id string) (subscription.Subscription, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshLocked(); err != nil {
		return subscription.Subscription{}, false, err
	}
	for _, sub := range s.subs {
		if sub.ID == id {
			return clone(sub), true, nil
		}
	}
	return subscription.Subscription{}, false, nil
}

// Put inserts or replaces a subscription. The in-memory list changes only
// after the file was written.
func (s *Store) Put(sub subscription.Subscription) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	unlock, err := s.lockFile()
	if err != nil {
		return err
	}
	defer unlock()
	if err := s.refreshLocked(); err != nil {
		return err
	}

	next := make([]subscription.Subscription, len(s.subs))
	copy(next, s.subs)
	replaced := false
	for i := range next {
		if next[i].ID == sub.ID {
			next[i] = clone(sub)
			replaced = true
			break
		}
	}
	if !replaced {
		next = append([]subscription.Subscription{clone(sub)}, next...)
	}
	return s.commitLocked(next)
}

// Reorder replaces the display order with ids. The list must name every
// stored subscription exactly once; anything else leaves the store untouched.
func (s *Store) Reorder(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	unlock, err := s.lockFile()
	if err != nil {
		return err
	}
	defer unlock()
	if err := s.refreshLocked(); err != nil {
		return err
	}
	if len(ids) != len(s.subs) {
		return subscription.ErrBadOrder
	}

	byID := make(map[string]subscription.Subscription, len(s.subs))
	for _, sub := range s.subs {
		byID[sub.ID] = sub
	}
	next := make([]subscription.Subscription, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		sub, ok := byID[id]
		if !ok || seen[id] {
			return subscription.ErrBadOrder
		}
		seen[id] = true
		next = append(next, sub)
	}
	return s.commitLocked(next)
}

// Delete removes a subscription and reports whether it existed.
func (s *Store) Delete(id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return false, s.err
	}
	unlock, err := s.lockFile()
	if err != nil {
		return false, err
	}
	defer unlock()
	if err := s.refreshLocked(); err != nil {
		return false, err
	}

	next := make([]subscription.Subscription, 0, len(s.subs))
	found := false
	for _, sub := range s.subs {
		if sub.ID == id {
			found = true
			continue
		}
		next = append(next, sub)
	}
	if !found {
		return false, nil
	}
	if err := s.commitLocked(next); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) load() {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		s.err = fmt.Errorf("create subscription directory: %w", err)
		return
	}
	unlock, err := s.lockFile()
	if err != nil {
		s.err = err
		return
	}
	defer unlock()
	info, err := os.Stat(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		s.err = fmt.Errorf("read subscriptions: %w", err)
		return
	}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		s.err = fmt.Errorf("read subscriptions: %w", err)
		return
	}
	subs, err := decodeSubscriptions(data)
	if err != nil {
		s.err = err
		return
	}
	s.subs = subs
	s.raw = data
	s.fileInfo = info
}

func decodeSubscriptions(data []byte) ([]subscription.Subscription, error) {
	var stored file
	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, fmt.Errorf("decode subscriptions: %w", err)
	}
	if stored.Version != 0 && stored.Version != 1 && stored.Version != fileVersion {
		return nil, fmt.Errorf("unsupported subscriptions version %d", stored.Version)
	}
	subs := make([]subscription.Subscription, 0, len(stored.Subscriptions))
	for _, record := range stored.Subscriptions {
		subs = append(subs, record.subscription())
	}
	if stored.Version < fileVersion {
		// version 1 及更早的文件只记新增顺序，显示顺序是读取时按创建时间倒序算的。
		sort.SliceStable(subs, func(i, j int) bool {
			return subs[i].CreatedAt.After(subs[j].CreatedAt)
		})
	}
	return subs, nil
}

// refreshLocked reloads the file when another instance changed it. It keeps
// the initial-load error sticky but lets a changed file replace the in-memory
// snapshot. Callers hold s.mu.
func (s *Store) refreshLocked() error {
	if s.err != nil {
		return s.err
	}
	info, err := os.Stat(s.path)
	if errors.Is(err, os.ErrNotExist) {
		if len(s.raw) != 0 {
			s.subs = nil
			s.raw = nil
		}
		s.fileInfo = nil
		return nil
	}
	if err != nil {
		return fmt.Errorf("read subscriptions: %w", err)
	}
	if sameFileState(s.fileInfo, info) {
		return nil
	}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.subs = nil
		s.raw = nil
		s.fileInfo = nil
		return nil
	}
	if err != nil {
		return fmt.Errorf("read subscriptions: %w", err)
	}
	if bytes.Equal(data, s.raw) {
		s.fileInfo = info
		return nil
	}
	subs, err := decodeSubscriptions(data)
	if err != nil {
		// 解析失败不更新 fileInfo：下一次读还要再报同一个错，写方法也不
		// 能以为这份坏文件已经处理过而把它覆盖掉。
		return err
	}
	s.subs = subs
	s.raw = data
	// 记下 stat 到的状态（不是读之后的）：stat 之后文件若又被改写，这份
	// 状态会落后于内容，下一次 refresh 会再读一次，而不会把新内容当成已读。
	s.fileInfo = info
	return nil
}

// sameFileState 判断文件还是上次读到的那个文件，而且大小和 mtime 都没变。
func sameFileState(cached, current os.FileInfo) bool {
	if cached == nil || current == nil {
		return false
	}
	return os.SameFile(cached, current) &&
		cached.Size() == current.Size() &&
		cached.ModTime().Equal(current.ModTime())
}

const (
	subscriptionLockWait = 2 * time.Second
	subscriptionLockPoll = 10 * time.Millisecond
)

// lockFile takes the OS-level lock shared by every instance opening the same
// subscriptions file. The kernel releases it if the holder crashes; a lock is
// never reclaimed just because the holder has been quiet for a while.
func (s *Store) lockFile() (func(), error) {
	return acquireFileLock(s.path + ".lock")
}

// commitLocked writes next, then updates the in-memory snapshot and the raw
// bytes it came from. Callers hold s.mu and hold the file lock.
func (s *Store) commitLocked(next []subscription.Subscription) error {
	data, err := s.write(next)
	if err != nil {
		return err
	}
	s.subs = next
	s.raw = data
	if info, err := os.Stat(s.path); err == nil {
		s.fileInfo = info
	} else {
		// 写已经成功，拿不到文件状态就让下一次读重读，不能留旧状态。
		s.fileInfo = nil
	}
	return nil
}

// write marshals next and replaces the file atomically.
func (s *Store) write(next []subscription.Subscription) ([]byte, error) {
	stored := file{
		Version:       fileVersion,
		Subscriptions: make([]record, 0, len(next)),
	}
	for _, sub := range next {
		stored.Subscriptions = append(stored.Subscriptions, recordOf(sub))
	}
	data, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode subscriptions: %w", err)
	}

	temp := s.path + ".tmp"
	file, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, fmt.Errorf("write subscriptions: %w", err)
	}
	cleanup := func(cause error) error {
		if removeErr := os.Remove(temp); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			return errors.Join(cause, fmt.Errorf("remove subscriptions temp: %w", removeErr))
		}
		return cause
	}
	if _, err := file.Write(data); err != nil {
		return nil, cleanup(errors.Join(fmt.Errorf("write subscriptions: %w", err), file.Close()))
	}
	// rename 前先把内容落到磁盘，避免断电后留下空的或截断的 JSON。
	if err := file.Sync(); err != nil {
		return nil, cleanup(errors.Join(fmt.Errorf("sync subscriptions: %w", err), file.Close()))
	}
	if err := file.Close(); err != nil {
		return nil, cleanup(fmt.Errorf("write subscriptions: %w", err))
	}
	if err := os.Rename(temp, s.path); err != nil {
		return nil, cleanup(fmt.Errorf("replace subscriptions: %w", err))
	}
	return data, nil
}

func clone(sub subscription.Subscription) subscription.Subscription {
	copied := sub
	copied.Episodes = append([]bfzy.Episode(nil), sub.Episodes...)
	return copied
}

type file struct {
	Version       int      `json:"version"`
	Subscriptions []record `json:"subscriptions"`
}

type record struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	URL       string          `json:"url"`
	Episodes  []episodeRecord `json:"episodes"`
	CreatedAt time.Time       `json:"createdAt"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

type episodeRecord struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func recordOf(sub subscription.Subscription) record {
	episodes := make([]episodeRecord, 0, len(sub.Episodes))
	for _, episode := range sub.Episodes {
		episodes = append(episodes, episodeRecord{Name: episode.Name, URL: episode.URL})
	}
	return record{
		ID:        sub.ID,
		Name:      sub.Name,
		URL:       sub.URL,
		Episodes:  episodes,
		CreatedAt: sub.CreatedAt,
		UpdatedAt: sub.UpdatedAt,
	}
}

func (r record) subscription() subscription.Subscription {
	episodes := make([]bfzy.Episode, 0, len(r.Episodes))
	for _, episode := range r.Episodes {
		episodes = append(episodes, bfzy.Episode{Name: episode.Name, URL: episode.URL})
	}
	return subscription.Subscription{
		ID:        r.ID,
		Name:      r.Name,
		URL:       r.URL,
		Episodes:  episodes,
		CreatedAt: r.CreatedAt,
		UpdatedAt: r.UpdatedAt,
	}
}
