package subscription

import (
	"local/puffpin/internal/domain/bfzy"
	"time"
)

type Resource struct {
	Name, Cover string
	UpdatedAt   time.Time
}
type Subscription struct {
	ID       int
	Resource Resource
	SyncedAt time.Time
	Episodes []bfzy.Episode
}

func (s Summary) HasUpdate() bool { return s.Resource.UpdatedAt.After(s.SyncedAt) }

type Summary struct {
	ID           int
	Resource     Resource
	SyncedAt     time.Time
	EpisodeCount int
}

func (s Subscription) Summary() Summary {
	return Summary{ID: s.ID, Resource: s.Resource, SyncedAt: s.SyncedAt, EpisodeCount: len(s.Episodes)}
}
func (s Summary) UpdateAvailableAt() *time.Time {
	if s.HasUpdate() {
		return &s.Resource.UpdatedAt
	}
	return nil
}
