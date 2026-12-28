package subscription

import (
	"context"
	"fmt"
	"local/puffpin/internal/domain/bfzy"
	"net/url"
	"strings"
)

// Export renders the cached episodes as an m3u. It never fetches anything.
// baseURL is how the current caller reaches this API, so every entry in the
// file works from where it was requested.
func (s *Service) Export(id int, baseURL string) ([]byte, string, error) {
	sub, ok, err := s.store.Get(id)
	if err != nil {
		return nil, "", err
	}
	if !ok {
		return nil, "", ErrNotFound
	}
	return []byte(s.renderM3U(sub.Episodes, baseURL)), sanitizeFileName(sub.Resource.Name) + ".m3u", nil
}

// Preview 只取当前播放的分集，不创建或修改订阅。
func (s *Service) Preview(ctx context.Context, id int, baseURL string) ([]byte, error) {
	row, err := s.detail(ctx, id)
	if err != nil {
		return nil, err
	}
	episodes, err := row.Episodes()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPage, err)
	}
	return []byte(s.renderM3U(episodes, baseURL)), nil
}

var episodeNameReplacer = strings.NewReplacer("\r", " ", "\n", " ")

func (s *Service) renderM3U(episodes []bfzy.Episode, baseURL string) string {
	var builder strings.Builder
	builder.WriteString("#EXTM3U\n")
	for _, episode := range episodes {
		name := episodeNameReplacer.Replace(episode.Name)
		builder.WriteString("#EXTINF:-1,")
		builder.WriteString(name)
		builder.WriteString("\n")
		builder.WriteString(s.playURL(episode.URL, baseURL))
		builder.WriteString("\n")
	}
	return builder.String()
}

func (s *Service) playURL(episodeURL, baseURL string) string {
	return strings.TrimSuffix(baseURL, "/") + "/api/bf/adblock/playlist?url=" + url.QueryEscape(episodeURL)
}

// sanitizeFileName makes a subscription name safe for both macOS and Windows.
func sanitizeFileName(name string) string {
	var builder strings.Builder
	for _, r := range name {
		if r < 0x20 || strings.ContainsRune(`\/:*?"<>|`, r) {
			builder.WriteRune('_')
			continue
		}
		builder.WriteRune(r)
	}
	cleaned := strings.Trim(builder.String(), " .")
	if cleaned == "" {
		cleaned = "暴风资源订阅"
	}
	runes := []rune(cleaned)
	if len(runes) > 100 {
		cleaned = string(runes[:100])
	}
	return cleaned
}
