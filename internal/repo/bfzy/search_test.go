package bfzy_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"testing"

	"local/puffpin/internal/repo/bfzy"
	"local/puffpin/internal/usecase/bfsearch"
)

type stubSource struct {
	calls []string
	fetch func(rawURL string) ([]byte, error)
}

func (s *stubSource) Fetch(_ context.Context, rawURL string) ([]byte, *url.URL, error) {
	s.calls = append(s.calls, rawURL)
	body, err := s.fetch(rawURL)
	if err != nil {
		return nil, nil, err
	}
	final, err := url.Parse(rawURL)
	if err != nil {
		return nil, nil, err
	}
	return body, final, nil
}

func searchRowJSON(id int, name, pic, year, area, category, remarks string) map[string]any {
	return map[string]any{
		"vod_id":      id,
		"vod_name":    name,
		"vod_pic":     pic,
		"vod_year":    year,
		"vod_area":    area,
		"type_name":   category,
		"vod_remarks": remarks,
	}
}

func searchBody(t *testing.T, page, pageCount int, rows []map[string]any) []byte {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"code":      1,
		"page":      page,
		"pagecount": pageCount,
		"total":     len(rows),
		"limit":     10,
		"list":      rows,
	})
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}
	return body
}

func TestSearchRequestsOfficialEndpointAndMapsItems(t *testing.T) {
	keyword := "三体 第二季 & 特别篇"
	var rawURL string
	source := &stubSource{fetch: func(u string) ([]byte, error) {
		rawURL = u
		return searchBody(t, 1, 3, []map[string]any{
			searchRowJSON(101, "三体", "https://img.example/101.jpg", "0", "中国大陆", "科幻", "更新至30集"),
			searchRowJSON(102, "其他", "http://img.example/102.jpg", "2024", "美国", "剧情", "全10集"),
		}), nil
	}}

	got, err := bfzy.New(source).Search(context.Background(), keyword, 1)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(source.calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(source.calls))
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse request url: %v", err)
	}
	if parsed.Scheme != "https" || parsed.Host != "apibfzy.com" || parsed.Path != "/api.php/provide/vod/" {
		t.Fatalf("request url = %q", rawURL)
	}
	query := parsed.Query()
	for _, want := range [][2]string{{"ac", "detail"}, {"wd", keyword}, {"pagesize", "10"}, {"pg", "1"}} {
		if value := query.Get(want[0]); value != want[1] {
			t.Fatalf("query %s = %q, want %q", want[0], value, want[1])
		}
	}
	if !got.HasMore {
		t.Fatal("HasMore = false, want true")
	}
	if len(got.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(got.Items))
	}
	wantFirst := bfzyItem(101, "三体", "https://img.example/101.jpg", "", "中国大陆", "科幻", "更新至30集")
	if got.Items[0] != wantFirst {
		t.Fatalf("first item = %+v, want %+v", got.Items[0], wantFirst)
	}
	if got.Items[1].Picture != "" || got.Items[1].Year != "2024" {
		t.Fatalf("second item = %+v", got.Items[1])
	}
}

func TestSearchHasMoreOnPageTwoUsesOfficialPageCount(t *testing.T) {
	for _, tt := range []struct {
		pageCount int
		want      bool
	}{
		{2, false},
		{3, true},
	} {
		t.Run(fmt.Sprintf("pagecount_%d", tt.pageCount), func(t *testing.T) {
			var gotPage string
			source := &stubSource{fetch: func(rawURL string) ([]byte, error) {
				parsed, err := url.Parse(rawURL)
				if err != nil {
					return nil, err
				}
				gotPage = parsed.Query().Get("pg")
				return searchBody(t, 2, tt.pageCount, []map[string]any{
					searchRowJSON(1, "三体", "https://img.example/1.jpg", "2024", "中国大陆", "科幻", ""),
				}), nil
			}}

			got, err := bfzy.New(source).Search(context.Background(), "三体", 2)
			if err != nil {
				t.Fatalf("Search: %v", err)
			}
			if gotPage != "2" {
				t.Fatalf("requested page = %q, want 2", gotPage)
			}
			if got.HasMore != tt.want {
				t.Fatalf("HasMore = %v, want %v", got.HasMore, tt.want)
			}
		})
	}
}

func TestSearchEmptyResult(t *testing.T) {
	source := &stubSource{fetch: func(string) ([]byte, error) {
		return searchBody(t, 1, 0, []map[string]any{}), nil
	}}

	got, err := bfzy.New(source).Search(context.Background(), "不存在的片名", 1)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got.Items) != 0 || got.HasMore {
		t.Fatalf("got %+v, want no items and HasMore false", got)
	}
}

func TestSearchPutsSameNameFirstAndKeepsTenItems(t *testing.T) {
	rows := make([]map[string]any, 0, 12)
	for id := 1; id <= 12; id++ {
		name := fmt.Sprintf("其他%d", id)
		if id == 3 || id == 11 {
			name = "三体"
		}
		rows = append(rows, searchRowJSON(id, name, "https://img.example/x.jpg", "2024", "中国大陆", "科幻", ""))
	}
	source := &stubSource{fetch: func(string) ([]byte, error) {
		return searchBody(t, 1, 5, rows), nil
	}}

	got, err := bfzy.New(source).Search(context.Background(), "三体", 1)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got.Items) != 10 {
		t.Fatalf("items = %d, want 10", len(got.Items))
	}
	ids := make([]int, len(got.Items))
	for i, item := range got.Items {
		ids[i] = item.ID
	}
	wantIDs := []int{3, 11, 1, 2, 4, 5, 6, 7, 8, 9}
	if !slices.Equal(ids, wantIDs) {
		t.Fatalf("ids = %v, want %v", ids, wantIDs)
	}
}

func TestSearchIgnoresNonHTTPSPicturesAndZeroYear(t *testing.T) {
	source := &stubSource{fetch: func(string) ([]byte, error) {
		return searchBody(t, 1, 1, []map[string]any{
			searchRowJSON(1, "甲", "https://img.example/1.jpg", "0", "", "", ""),
			searchRowJSON(2, "乙", "http://img.example/2.jpg", "2024", "", "", ""),
			searchRowJSON(3, "丙", "//img.example/3.jpg", " 0 ", "", "", ""),
			searchRowJSON(4, "丁", "data:image/png;base64,abc", "", "", "", ""),
			searchRowJSON(5, "戊", "https://img.example/5.jpg?x=1", "2025", "", "", ""),
			searchRowJSON(6, "己", "ftp://img.example/6.jpg", "", "", "", ""),
			searchRowJSON(7, "庚", "https:///missing-host.jpg", "", "", "", ""),
		}), nil
	}}

	got, err := bfzy.New(source).Search(context.Background(), "三体", 1)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got.Items) != 7 {
		t.Fatalf("items = %d, want 7", len(got.Items))
	}
	wantPictures := []string{"https://img.example/1.jpg", "", "", "", "https://img.example/5.jpg?x=1", "", ""}
	wantYears := []string{"", "2024", "", "", "2025", "", ""}
	for i, item := range got.Items {
		if item.Picture != wantPictures[i] {
			t.Fatalf("item %d picture = %q, want %q", i, item.Picture, wantPictures[i])
		}
		if item.Year != wantYears[i] {
			t.Fatalf("item %d year = %q, want %q", i, item.Year, wantYears[i])
		}
	}
}

func TestSearchFallsBackToBackup(t *testing.T) {
	cases := []struct {
		name    string
		primary func() ([]byte, error)
	}{
		{"fetch failure", func() ([]byte, error) { return nil, errors.New("down") }},
		{"invalid response", func() ([]byte, error) { return []byte(`{"code":0}`), nil }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var source *stubSource
			source = &stubSource{fetch: func(string) ([]byte, error) {
				if len(source.calls) == 1 {
					return tt.primary()
				}
				return searchBody(t, 1, 1, []map[string]any{
					searchRowJSON(9, "三体", "https://img.example/9.jpg", "2024", "中国大陆", "科幻", ""),
				}), nil
			}}

			got, err := bfzy.New(source).Search(context.Background(), "三体", 1)
			if err != nil {
				t.Fatalf("Search: %v", err)
			}
			if len(source.calls) != 2 {
				t.Fatalf("calls = %d, want 2", len(source.calls))
			}
			for i, wantHost := range []string{"apibfzy.com", "bfzyapi.com"} {
				parsed, err := url.Parse(source.calls[i])
				if err != nil {
					t.Fatalf("parse call %d: %v", i, err)
				}
				if parsed.Host != wantHost {
					t.Fatalf("call %d host = %q, want %q", i, parsed.Host, wantHost)
				}
				if parsed.Query().Get("wd") != "三体" || parsed.Query().Get("pg") != "1" {
					t.Fatalf("call %d url = %q", i, source.calls[i])
				}
			}
			if len(got.Items) != 1 || got.Items[0].ID != 9 {
				t.Fatalf("items = %+v", got.Items)
			}
		})
	}
}

func TestSearchReportsFailureWhenBothBasesFail(t *testing.T) {
	source := &stubSource{fetch: func(string) ([]byte, error) {
		return nil, errors.New("down")
	}}

	if _, err := bfzy.New(source).Search(context.Background(), "三体", 1); err == nil {
		t.Fatal("both bases failed but Search succeeded")
	}
	if len(source.calls) != 2 {
		t.Fatalf("calls = %d, want 2", len(source.calls))
	}
}

func bfzyItem(id int, name, picture, year, area, category, remarks string) bfsearch.Item {
	return bfsearch.Item{ID: id, Name: name, Picture: picture, Year: year, Area: area, Category: category, Remarks: remarks}
}
