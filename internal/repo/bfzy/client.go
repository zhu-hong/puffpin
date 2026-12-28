package bfzy

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"local/puffpin/internal/domain/bfzy"
	"local/puffpin/internal/usecase/subscription"
)

var catalogBases = [...]string{"https://apibfzy.com", "https://bfzyapi.com"}

type Source interface {
	Fetch(context.Context, string) ([]byte, *url.URL, error)
}

type Client struct{ source Source }

func New(source Source) *Client { return &Client{source: source} }

func (s *Client) Resources(ctx context.Context, ids []int, detail bool) (map[int]bfzy.Resource, error) {
	result := make(map[int]bfzy.Resource, len(ids))
	keys := make([]string, 0, min(len(ids), 100))
	for len(ids) > 0 {
		n := min(len(ids), 100)
		for _, id := range ids[:n] {
			keys = append(keys, strconv.Itoa(id))
		}
		rows, err := s.fetch(ctx, keys, detail)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			result[row.ID] = row
		}
		ids = ids[n:]
		keys = keys[:0]
	}
	return result, nil
}

func (s *Client) fetch(ctx context.Context, ids []string, detail bool) ([]bfzy.Resource, error) {
	action := "list"
	if detail {
		action = "detail"
	}
	query := "/api.php/provide/vod/?ac=" + action + "&ids=" + strings.Join(ids, ",") + "&pagesize=100"
	var failure error
	for _, base := range catalogBases {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("%w: %w", subscription.ErrUpstream, err)
		}
		body, _, err := s.source.Fetch(ctx, base+query)
		if err != nil {
			failure = fmt.Errorf("%w: %w", subscription.ErrUpstream, err)
			continue
		}
		rows, err := bfzy.ParseResources(body)
		if err != nil {
			failure = fmt.Errorf("%w: %w", subscription.ErrInvalidPage, err)
			continue
		}
		return rows, nil
	}
	return nil, failure
}
