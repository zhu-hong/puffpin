package bfzy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"local/puffpin/internal/usecase/bfsearch"
	"local/puffpin/internal/usecase/subscription"
)

const searchPageSize = 10

type searchResponse struct {
	Code      int         `json:"code"`
	PageCount int         `json:"pagecount"`
	List      []searchRow `json:"list"`
}

type searchRow struct {
	ID       int    `json:"vod_id"`
	Name     string `json:"vod_name"`
	Picture  string `json:"vod_pic"`
	Year     string `json:"vod_year"`
	Area     string `json:"vod_area"`
	Category string `json:"type_name"`
	Remarks  string `json:"vod_remarks"`
}

// Search 查询官方采集接口的一页关键词结果，主接口不可用时回退备用接口。
func (s *Client) Search(ctx context.Context, keyword string, page int) (bfsearch.Page, error) {
	query := "/api.php/provide/vod/?ac=detail&wd=" + url.QueryEscape(keyword) +
		"&pagesize=" + strconv.Itoa(searchPageSize) + "&pg=" + strconv.Itoa(page)
	var failure error
	for _, base := range catalogBases {
		if err := ctx.Err(); err != nil {
			return bfsearch.Page{}, fmt.Errorf("%w: %w", subscription.ErrUpstream, err)
		}
		body, _, err := s.source.Fetch(ctx, base+query)
		if err != nil {
			failure = fmt.Errorf("%w: %w", subscription.ErrUpstream, err)
			continue
		}
		result, err := parseSearch(body, keyword, page)
		if err != nil {
			failure = fmt.Errorf("%w: %w", subscription.ErrInvalidPage, err)
			continue
		}
		return result, nil
	}
	return bfsearch.Page{}, failure
}

func parseSearch(body []byte, keyword string, page int) (bfsearch.Page, error) {
	var response searchResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return bfsearch.Page{}, err
	}
	if response.Code != 1 {
		return bfsearch.Page{}, errors.New("采集接口响应异常")
	}
	items := make([]bfsearch.Item, 0, len(response.List))
	for _, row := range response.List {
		items = append(items, bfsearch.Item{
			ID:       row.ID,
			Name:     row.Name,
			Picture:  httpsPicture(row.Picture),
			Year:     yearValue(row.Year),
			Area:     row.Area,
			Category: row.Category,
			Remarks:  row.Remarks,
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].Name == keyword && items[j].Name != keyword
	})
	if len(items) > searchPageSize {
		items = items[:searchPageSize]
	}
	return bfsearch.Page{Items: items, HasMore: page < response.PageCount}, nil
}

func httpsPicture(raw string) string {
	raw = strings.TrimSpace(raw)
	parsed, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Host == "" {
		return ""
	}
	return raw
}

func yearValue(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "0" {
		return ""
	}
	return raw
}
