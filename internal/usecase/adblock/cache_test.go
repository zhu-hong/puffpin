package adblock_test

import (
	"context"
	"errors"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"local/puffpin/internal/usecase/adblock"
)

func playlistURL() string { return "https://example.com/v/index.m3u8" }

func TestPlaylistCacheReusesFilteredBody(t *testing.T) {
	src := &fakeSource{
		body:  []byte(adPlaylist),
		final: mustURL(t, playlistURL()),
	}
	svc := adblock.New(src, &fakeLauncher{}, adblock.WithPlaylistCacheTTL(time.Minute))

	for i := 0; i < 2; i++ {
		if _, err := svc.Playlist(context.Background(), playlistURL()); err != nil {
			t.Fatalf("Playlist #%d: %v", i, err)
		}
	}
	if src.calls != 1 {
		t.Fatalf("Fetch calls = %d, want 1 within the cache TTL", src.calls)
	}
}

func TestPlaylistCacheExpires(t *testing.T) {
	src := &fakeSource{
		body:  []byte(adPlaylist),
		final: mustURL(t, playlistURL()),
	}
	svc := adblock.New(src, &fakeLauncher{}, adblock.WithPlaylistCacheTTL(10*time.Millisecond))

	if _, err := svc.Playlist(context.Background(), playlistURL()); err != nil {
		t.Fatalf("first Playlist: %v", err)
	}
	time.Sleep(30 * time.Millisecond)
	if _, err := svc.Playlist(context.Background(), playlistURL()); err != nil {
		t.Fatalf("second Playlist: %v", err)
	}
	if src.calls != 2 {
		t.Fatalf("Fetch calls = %d, want 2 after the TTL", src.calls)
	}
}

func TestPlaylistCacheDoesNotKeepErrors(t *testing.T) {
	src := &fakeSource{err: errors.New("upstream down")}
	svc := adblock.New(src, &fakeLauncher{}, adblock.WithPlaylistCacheTTL(time.Minute))

	for i := 0; i < 2; i++ {
		if _, err := svc.Playlist(context.Background(), playlistURL()); err == nil {
			t.Fatal("Playlist succeeded, want an upstream error")
		}
	}
	if src.calls != 2 {
		t.Fatalf("Fetch calls = %d, want 2 when the first attempt fails", src.calls)
	}
}

type blockingSource struct {
	started chan struct{}
	once    sync.Once
	gate    chan struct{}
	calls   atomic.Int32
	body    []byte
	final   *url.URL
	err     error
}

func (b *blockingSource) Fetch(ctx context.Context, _ string) ([]byte, *url.URL, error) {
	b.calls.Add(1)
	b.once.Do(func() { close(b.started) })
	select {
	case <-b.gate:
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
	return b.body, b.final, b.err
}

func TestPlaylistConcurrentCallsShareOneFetch(t *testing.T) {
	src := &blockingSource{
		started: make(chan struct{}),
		gate:    make(chan struct{}),
		body:    []byte(adPlaylist),
		final:   mustURL(t, playlistURL()),
	}
	svc := adblock.New(src, &fakeLauncher{}, adblock.WithPlaylistCacheTTL(time.Minute))

	const callers = 2
	ready := make(chan struct{}, callers)
	errs := make(chan error, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ready <- struct{}{}
			_, err := svc.Playlist(context.Background(), playlistURL())
			errs <- err
		}()
	}
	for i := 0; i < callers; i++ {
		<-ready
	}
	select {
	case <-src.started:
	case <-time.After(time.Second):
		t.Fatal("Fetch never started")
	}
	// Give the second caller time to join the in-flight call before releasing it.
	time.Sleep(20 * time.Millisecond)
	close(src.gate)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("Playlist: %v", err)
		}
	}
	if got := src.calls.Load(); got != 1 {
		t.Fatalf("Fetch calls = %d, want 1 for concurrent callers", got)
	}
}
