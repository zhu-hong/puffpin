package subscriptions

import (
	"local/puffpin/internal/domain/bfzy"
	model "local/puffpin/internal/domain/subscription"
	"time"
)

type file struct {
	Version       int      `json:"version"`
	Subscriptions []record `json:"subscriptions"`
}
type record struct {
	ID       int             `json:"id"`
	Resource resourceRecord  `json:"resource"`
	SyncedAt time.Time       `json:"syncedAt"`
	Episodes []episodeRecord `json:"episodes"`
}
type resourceRecord struct {
	Name      string    `json:"name"`
	Cover     string    `json:"cover"`
	UpdatedAt time.Time `json:"updatedAt"`
}
type episodeRecord struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func recordOf(s model.Subscription) record {
	r := record{ID: s.ID, Resource: resourceRecord(s.Resource), SyncedAt: s.SyncedAt, Episodes: make([]episodeRecord, len(s.Episodes))}
	for i, e := range s.Episodes {
		r.Episodes[i] = episodeRecord(e)
	}
	return r
}
func (r record) subscription() model.Subscription {
	s := model.Subscription{ID: r.ID, Resource: model.Resource(r.Resource), SyncedAt: r.SyncedAt, Episodes: make([]bfzy.Episode, len(r.Episodes))}
	for i, e := range r.Episodes {
		s.Episodes[i] = bfzy.Episode(e)
	}
	return s
}
