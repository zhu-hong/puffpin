package subscription

import (
	"context"
	"fmt"
	"local/puffpin/internal/domain/bfzy"
	model "local/puffpin/internal/domain/subscription"
	"strings"
	"time"
)

// Refresh 强制读取最新详情，失败不清除已有的更新提示。
func (s *Service) Refresh(ctx context.Context, id int) (model.Subscription, error) {
	sub, ok, err := s.store.Get(id)
	if err != nil {
		return model.Subscription{}, err
	}
	if !ok {
		return model.Subscription{}, ErrNotFound
	}
	page, err := s.detail(ctx, sub.ID)
	if err != nil {
		return model.Subscription{}, err
	}
	before := sub.SyncedAt
	if err := apply(&sub, page, true, time.Now()); err != nil {
		return model.Subscription{}, err
	}
	if err := s.store.Update(map[int]Change{id: {Before: before, Sub: sub}}); err != nil {
		return model.Subscription{}, err
	}
	return sub, nil
}

type Change struct {
	Before time.Time
	Sub    model.Subscription
}

func (s *Service) detail(ctx context.Context, id int) (bfzy.Resource, error) {
	if id == 0 {
		return bfzy.Resource{}, ErrBadURL
	}
	rows, err := s.source.Resources(ctx, []int{id}, true)
	if err != nil {
		return bfzy.Resource{}, err
	}
	row, ok := rows[id]
	if !ok {
		return bfzy.Resource{}, ErrInvalidPage
	}
	return row, nil
}

func apply(sub *model.Subscription, row bfzy.Resource, detail bool, now time.Time) error {
	official, err := row.UpdatedAt()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidPage, err)
	}
	if detail {
		episodes, err := row.Episodes()
		if err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidPage, err)
		}
		if name := strings.TrimSpace(row.Name); name != "" {
			sub.Resource.Name = name
		}
		sub.Episodes = episodes
		sub.SyncedAt = now
	}
	sub.Resource.Cover = row.Cover
	sub.Resource.UpdatedAt = official
	return nil
}

// SyncPending 检查和更新选择互斥的资源集合，已标记项不再检查。
func (s *Service) SyncPending(ctx context.Context, refresh bool) error {
	s.checkMu.Lock()
	defer s.checkMu.Unlock()
	subs, err := s.store.Summaries()
	if err != nil {
		return err
	}
	var ids []int
	for _, sub := range subs {
		if sub.HasUpdate() == refresh {
			ids = append(ids, sub.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.source.Resources(ctx, ids, refresh)
	if err != nil {
		return err
	}
	var failure error
	now := time.Now()
	changes := make(map[int]Change)
	for _, sub := range subs {
		if sub.HasUpdate() != refresh {
			continue
		}
		row, ok := rows[sub.ID]
		if !ok {
			failure = ErrInvalidPage
			continue
		}
		next := model.Subscription{ID: sub.ID, Resource: sub.Resource, SyncedAt: sub.SyncedAt}
		if err := apply(&next, row, refresh, now); err != nil {
			failure = err
			continue
		}
		if refresh || next.Resource != sub.Resource {
			changes[sub.ID] = Change{Before: sub.SyncedAt, Sub: next}
		}
	}
	if len(changes) > 0 {
		if err := s.store.Update(changes); err != nil {
			return err
		}
	}
	return failure
}
