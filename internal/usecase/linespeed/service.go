package linespeed

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"local/puffpin/internal/domain/bfzy"
)

var ErrInvalidLine = errors.New("无效线路")

type Probe func(context.Context, string) (time.Duration, error)

type Service struct {
	store Store
	mu    sync.Mutex
	runs  map[string]*batch
	probe Probe
	slots chan struct{}
}

func New(probe Probe, store Store) *Service {
	return &Service{probe: probe, slots: make(chan struct{}, 4), store: store, runs: make(map[string]*batch)}
}

func (s *Service) Measure(ctx context.Context, id int) (time.Duration, error) {
	target := bfzy.LineURL(id)
	if target == "" {
		return 0, ErrInvalidLine
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	var times [3]time.Duration
	n := 0
	var failures []error
	for range times {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		elapsed, err := s.probe(ctx, target)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		times[n] = elapsed
		n++
	}
	if n < 2 {
		return 0, errors.Join(failures...)
	}
	if n == 2 {
		return (times[0] + times[1]) / 2, nil
	}
	slices.Sort(times[:])
	return times[1], nil
}
