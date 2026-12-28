// Package adblock turns a source HLS playlist into an ad-free one. It owns the
// workflow; fetching a playlist and launching a player are interfaces
// implemented by outer layers. The filtered playlist is only cached in memory
// for a short TTL so back-to-back player requests do not refetch the upstream.
package adblock

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"local/puffpin/internal/domain/hls"
)

var (
	// ErrBadURL reports an input that is not an http(s) URL.
	ErrBadURL = errors.New("invalid url")
	// ErrUpstream reports a failed fetch of the source playlist.
	ErrUpstream = errors.New("upstream request failed")
	// ErrInvalidPlaylist reports content that is not a usable m3u8 playlist.
	ErrInvalidPlaylist = errors.New("invalid playlist")
	// ErrUnsupported reports playlists this tool refuses to rewrite, such as
	// live streams or masters with separate audio renditions.
	ErrUnsupported = errors.New("unsupported playlist")
	// ErrPlayerUnavailable reports that no external player can be launched.
	ErrPlayerUnavailable = errors.New("player unavailable")
)

// adKeywords are matched case-insensitively against segment URIs.
var adKeywords = []string{"adjump"}

// PlaylistSource fetches a playlist body and the URL it finally came from.
type PlaylistSource interface {
	Fetch(ctx context.Context, rawURL string) ([]byte, *url.URL, error)
}

// Launcher opens a URL in an external player.
type Launcher interface {
	Open(rawURL string) error
}

// Result is what the caller needs to start playback and to show statistics.
type Result struct {
	PlayURL string
	Stats   hls.Report
}

// maxCachedPlaylists bounds the in-memory playlist cache. Each body is at most
// a few MiB and the cache is only meant for the few URLs a player is using.
const maxCachedPlaylists = 32

// Service implements the filter usecase.
type Service struct {
	source   PlaylistSource
	launcher Launcher

	cacheTTL time.Duration
	now      func() time.Time

	mu       sync.Mutex
	cache    map[string]cacheEntry
	inflight map[string]*inflightCall
}

type cacheEntry struct {
	body    []byte
	report  hls.Report
	expires time.Time
}

type inflightCall struct {
	done   chan struct{}
	body   []byte
	report hls.Report
	err    error
}

// Option configures a Service.
type Option func(*Service)

// WithPlaylistCacheTTL enables the in-memory playlist cache for ttl. A zero
// ttl (the default) fetches on every request.
func WithPlaylistCacheTTL(ttl time.Duration) Option {
	return func(s *Service) { s.cacheTTL = ttl }
}

// New builds a Service.
func New(source PlaylistSource, launcher Launcher, opts ...Option) *Service {
	service := &Service{
		source:   source,
		launcher: launcher,
		now:      time.Now,
	}
	for _, opt := range opts {
		opt(service)
	}
	return service
}

// filterCached coalesces concurrent requests for the same playlist and keeps a
// successful body for the configured TTL. Errors are never cached.
func (s *Service) filterCached(ctx context.Context, rawURL string) ([]byte, hls.Report, error) {
	if s.cacheTTL <= 0 {
		return s.filter(ctx, rawURL)
	}

	now := s.now()
	s.mu.Lock()
	if entry, ok := s.cache[rawURL]; ok {
		if now.Before(entry.expires) {
			s.mu.Unlock()
			return entry.body, entry.report, nil
		}
		delete(s.cache, rawURL)
	}
	if call, ok := s.inflight[rawURL]; ok {
		s.mu.Unlock()
		select {
		case <-call.done:
			return call.body, call.report, call.err
		case <-ctx.Done():
			return nil, hls.Report{}, ctx.Err()
		}
	}
	call := &inflightCall{done: make(chan struct{})}
	if s.inflight == nil {
		s.inflight = make(map[string]*inflightCall)
	}
	s.inflight[rawURL] = call
	s.mu.Unlock()

	body, report, err := s.filter(ctx, rawURL)

	s.mu.Lock()
	call.body, call.report, call.err = body, report, err
	delete(s.inflight, rawURL)
	if err == nil {
		if s.cache == nil {
			s.cache = make(map[string]cacheEntry)
		}
		if len(s.cache) >= maxCachedPlaylists {
			for key, entry := range s.cache {
				if !now.Before(entry.expires) {
					delete(s.cache, key)
				}
			}
			for key := range s.cache {
				if len(s.cache) < maxCachedPlaylists {
					break
				}
				delete(s.cache, key)
			}
		}
		s.cache[rawURL] = cacheEntry{
			body:    body,
			report:  report,
			expires: s.now().Add(s.cacheTTL),
		}
	}
	close(call.done)
	s.mu.Unlock()
	return body, report, err
}

// PlayURL returns the address a player opens for the given source playlist.
// baseURL is how the current caller reaches this API: the Wails window passes
// its loopback address, a LAN client passes the address it used, so the URL
// works from where it was requested.
func (s *Service) PlayURL(rawURL, baseURL string) string {
	return strings.TrimSuffix(baseURL, "/") + "/api/bf/adblock/playlist?url=" + url.QueryEscape(rawURL)
}

// Analyse filters the playlist behind rawURL and reports what it removed,
// together with the address a player should open.
func (s *Service) Analyse(ctx context.Context, rawURL, baseURL string) (Result, error) {
	parsed, err := parseSourceURL(rawURL)
	if err != nil {
		return Result{}, err
	}
	_, report, err := s.filterCached(ctx, parsed)
	if err != nil {
		return Result{}, err
	}
	return Result{PlayURL: s.PlayURL(parsed, baseURL), Stats: report}, nil
}

// Playlist returns the filtered playlist of rawURL.
func (s *Service) Playlist(ctx context.Context, rawURL string) ([]byte, error) {
	parsed, err := parseSourceURL(rawURL)
	if err != nil {
		return nil, err
	}
	body, _, err := s.filterCached(ctx, parsed)
	return body, err
}

// Open hands an http(s) URL to the external player.
func (s *Service) Open(rawURL string) error {
	parsed, err := parseSourceURL(rawURL)
	if err != nil {
		return err
	}
	return s.launcher.Open(parsed)
}

// filter fetches, unfolds a master playlist, parses, drops ad segments and
// renders the result back to m3u8 text.
func (s *Service) filter(ctx context.Context, rawURL string) ([]byte, hls.Report, error) {
	body, final, err := s.source.Fetch(ctx, rawURL)
	if err != nil {
		return nil, hls.Report{}, fmt.Errorf("%w: %v", ErrUpstream, err)
	}

	text := string(body)
	if hls.IsMaster(text) {
		// A master that lists audio or subtitle renditions keeps their segments
		// in another playlist; filtering one variant would play without them.
		if hls.HasExternalRenditions(text) {
			return nil, hls.Report{}, fmt.Errorf("%w: the playlist uses separate audio or subtitle renditions", ErrUnsupported)
		}
		variants, err := hls.ParseMaster(text, final)
		if err != nil {
			return nil, hls.Report{}, fmt.Errorf("%w: %v", ErrInvalidPlaylist, err)
		}
		body, final, err = s.source.Fetch(ctx, hls.BestVariant(variants).URI)
		if err != nil {
			return nil, hls.Report{}, fmt.Errorf("%w: %v", ErrUpstream, err)
		}
		text = string(body)
	}

	media, err := hls.ParseMedia(text, final)
	if err != nil {
		return nil, hls.Report{}, fmt.Errorf("%w: %v", ErrInvalidPlaylist, err)
	}
	if !media.EndList {
		return nil, hls.Report{}, ErrUnsupported
	}

	filtered, report := hls.Filter(media, hls.FilterOptions{Keywords: adKeywords})
	return []byte(filtered.String()), report, nil
}

// parseSourceURL accepts only absolute http(s) URLs and returns their canonical
// form, so the advertised play URL matches what is fetched.
func parseSourceURL(rawURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", ErrBadURL
	}
	return parsed.String(), nil
}
