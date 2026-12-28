package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	catalog "local/puffpin/internal/repo/bfzy"
	"local/puffpin/internal/usecase/bfsearch"
	"local/puffpin/internal/usecase/daily"
)

type testDaily struct{ err error }

func (s testDaily) Today(context.Context) (daily.Movie, error) {
	return daily.Movie{Date: "2026-12-28", Title: "花束般的恋爱", Genres: []string{"剧情"}}, s.err
}

type failingSearch struct{}

func (failingSearch) Search(context.Context, string, int) (bfsearch.Page, error) {
	return bfsearch.Page{}, errors.New("offline")
}

func testSearchService() *bfsearch.Service {
	source := &fakePageSource{
		body: []byte(`{
			"code":1,"page":1,"limit":10,"pagecount":1,"total":1,
			"list":[{"vod_id":2,"vod_name":"三体","vod_pic":"https://example.com/2.jpg","type_name":"国产剧","vod_year":"2023"}]
		}`),
		final: mustParseURL(),
	}
	return bfsearch.New(catalog.New(source))
}

func TestSearchAndTemporaryPlaylist(t *testing.T) {
	svc := newTestSubscriptionService()
	engine := NewRouter(http.NotFoundHandler(), Deps{Subscriptions: svc, Search: testSearchService(), Daily: testDaily{}})
	for path, fragment := range map[string]string{
		"/api/bf/daily":                 `"title":"花束般的恋爱"`,
		"/api/bf/search?q=test":         `"category":"国产剧"`,
		"/api/bf/search/2/playlist.m3u": "#EXTINF:-1,第2集\nhttps://localhost/api/bf/adblock/playlist?url=https%3A%2F%2Fcdn.example.com%2F2.m3u8",
	} {
		rec := doJSON(t, engine, http.MethodGet, "https://localhost"+path, "")
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), fragment) {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
	}
	subs, err := svc.List()
	if err != nil || len(subs) != 1 || subs[0].ID != 1 {
		t.Fatalf("临时播放写入订阅：%v %v", subs, err)
	}
	for _, page := range []string{"0", "3", "invalid"} {
		if rec := doJSON(t, engine, http.MethodGet, "/api/bf/search?q=test&page="+page, ""); rec.Code != 400 {
			t.Errorf("页码 %s: %d", page, rec.Code)
		}
	}
}
