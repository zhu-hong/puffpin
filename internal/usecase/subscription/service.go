// Package subscription 管理暴风资源订阅、更新检查和本地播放列表导出。
package subscription

import (
	"context"
	model "local/puffpin/internal/domain/subscription"

	"errors"

	"strings"
	"sync"
	"time"

	"local/puffpin/internal/domain/bfzy"
)

var (
	// ErrBadURL reports an input that is not an http(s) page address.
	ErrBadURL = errors.New("invalid url")
	// ErrUpstream reports a failed fetch of the detail page.
	ErrUpstream = errors.New("upstream request failed")
	// ErrInvalidPage reports a page without a usable bfzym3u8 playlist.
	ErrInvalidPage = errors.New("invalid page")
	// ErrDuplicate reports a page that is already subscribed.
	ErrDuplicate = errors.New("duplicate subscription")
	// ErrNotFound reports an unknown subscription id.
	ErrNotFound = errors.New("subscription not found")
	// ErrBadOrder reports an id list that is not a permutation of the stored subscriptions.
	ErrBadOrder = errors.New("invalid subscription order")
	// ErrSaveFailed reports a failed write of the exported m3u.
	ErrSaveFailed = errors.New("save file failed")
)

type Catalog interface {
	Resources(context.Context, []int, bool) (map[int]bfzy.Resource, error)
}

// Store persists subscriptions.
type Store interface {
	Summaries() ([]model.Summary, error)
	Get(id int) (model.Subscription, bool, error)
	Put(model.Subscription) error
	Update(map[int]Change) error
	Delete(id int) (bool, error)
	Reorder(ids []int) error
}

// FileSaver asks the user where to write an exported playlist. It is only
// used from the Wails window; the browser path downloads the HTTP link.
type FileSaver interface {
	Save(suggestedName string, content []byte) (path string, cancelled bool, err error)
}

// Service implements the subscription workflow.
type Service struct {
	source Catalog
	store  Store
	saver  FileSaver

	// 查重、请求和落盘串行执行，避免不同镜像并发添加同一资源。
	addMu   sync.Mutex
	checkMu sync.Mutex
}

// New builds a Service.
func New(source Catalog, store Store, saver FileSaver) *Service {
	return &Service{
		source: source,
		store:  store,
		saver:  saver,
	}
}

// List returns every subscription in the order the store keeps.
func (s *Service) List() ([]model.Summary, error) {
	return s.store.Summaries()
}

// Reorder replaces the display order with ids, which must name every stored
// subscription exactly once.
func (s *Service) Reorder(ids []int) error {
	return s.store.Reorder(ids)
}

// Add 按资源编号去重，不保存原始链接。
func (s *Service) Add(ctx context.Context, pageURL string) (model.Subscription, error) {
	s.addMu.Lock()
	defer s.addMu.Unlock()

	pageURL = strings.TrimSpace(pageURL)
	resourceID := bfzy.ResourceID(pageURL)
	if resourceID == 0 {
		return model.Subscription{}, ErrBadURL
	}
	subs, err := s.store.Summaries()
	if err != nil {
		return model.Subscription{}, err
	}
	for _, sub := range subs {
		if sub.ID == resourceID {
			return model.Subscription{}, ErrDuplicate
		}
	}
	page, err := s.detail(ctx, resourceID)
	if err != nil {
		return model.Subscription{}, err
	}
	now := time.Now()
	sub := model.Subscription{ID: resourceID, Resource: model.Resource{Name: "暴风资源订阅"}}
	if err := apply(&sub, page, true, now); err != nil {
		return model.Subscription{}, err
	}
	if err := s.store.Put(sub); err != nil {
		return model.Subscription{}, err
	}
	return sub, nil
}

// Delete removes a subscription from local storage.
func (s *Service) Delete(id int) error {
	deleted, err := s.store.Delete(id)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrNotFound
	}
	return nil
}
