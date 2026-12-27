package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	model "local/puffpin/internal/domain/subscription"
	catalogapi "local/puffpin/internal/repo/bfzy"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"local/puffpin/internal/domain/bfzy"
	"local/puffpin/internal/repo/remotehttp"
	"local/puffpin/internal/usecase/subscription"
)

type saveBody struct {
	Path string `json:"path"`
}

type subscriptionBody struct {
	ID                int        `json:"id"`
	Name              string     `json:"name"`
	Cover             string     `json:"cover"`
	EpisodeCount      int        `json:"episodeCount"`
	SyncedAt          time.Time  `json:"syncedAt"`
	UpdateAvailableAt *time.Time `json:"updateAvailableAt"`
}
type memoryStore struct {
	subs []model.Subscription
	err  error
}

func newMemoryStore(subs ...model.Subscription) *memoryStore {
	return &memoryStore{subs: append([]model.Subscription(nil), subs...)}
}

func (m *memoryStore) List() ([]model.Subscription, error) {
	if m.err != nil {
		return nil, m.err
	}
	return append([]model.Subscription(nil), m.subs...), nil
}

func (m *memoryStore) Get(id int) (model.Subscription, bool, error) {
	if m.err != nil {
		return model.Subscription{}, false, m.err
	}
	for _, sub := range m.subs {
		if sub.ID == id {
			return sub, true, nil
		}
	}
	return model.Subscription{}, false, nil
}

func (m *memoryStore) Put(sub model.Subscription) error {
	if m.err != nil {
		return m.err
	}
	for i := range m.subs {
		if m.subs[i].ID == sub.ID {
			m.subs[i] = sub
			return nil
		}
	}
	m.subs = append([]model.Subscription{sub}, m.subs...)
	return nil
}

func (m *memoryStore) Delete(id int) (bool, error) {
	if m.err != nil {
		return false, m.err
	}
	for i := range m.subs {
		if m.subs[i].ID == id {
			m.subs = append(m.subs[:i], m.subs[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}

func (m *memoryStore) Reorder(ids []int) error {
	if m.err != nil {
		return m.err
	}
	if len(ids) != len(m.subs) {
		return subscription.ErrBadOrder
	}
	byID := make(map[int]model.Subscription, len(m.subs))
	for _, sub := range m.subs {
		byID[sub.ID] = sub
	}
	next := make([]model.Subscription, 0, len(ids))
	for _, id := range ids {
		sub, ok := byID[id]
		if !ok {
			return subscription.ErrBadOrder
		}
		delete(byID, id)
		next = append(next, sub)
	}
	m.subs = next
	return nil
}

type fakeSaver struct {
	path      string
	cancelled bool
	err       error
}

func (f *fakeSaver) Save(string, []byte) (string, bool, error) {
	return f.path, f.cancelled, f.err
}

type fakePageSource struct {
	body  []byte
	final *url.URL
	err   error
}

func (f *fakePageSource) Fetch(context.Context, string) ([]byte, *url.URL, error) {
	return f.body, f.final, f.err
}

func subscriptionJSON(title string, episodes ...string) []byte {
	row := bfzy.Resource{ID: 1, Name: title, Time: "2026-01-01 08:00:00", Sources: "bfzym3u8", PlayURL: strings.Join(episodes, "#"), Cover: "https://img.example.com/1.jpg"}
	second := row
	second.ID = 2
	body, err := json.Marshal(map[string]any{"code": 1, "list": []bfzy.Resource{row, second}})
	if err != nil {
		panic(err)
	}
	return body
}

func (m *memoryStore) Update(changes map[int]subscription.Change) error {
	for i, sub := range m.subs {
		if c, ok := changes[sub.ID]; ok {
			m.subs[i] = c.Sub
		}
	}
	return m.err
}

func seedSubscription() model.Subscription {
	now := time.Now().Add(-time.Hour)
	return model.Subscription{
		ID:       1,
		Resource: model.Resource{Name: "某剧"},
		Episodes: []bfzy.Episode{
			{Name: "第1集", URL: "https://cdn.example.com/1.m3u8"},
			{Name: "第2集", URL: "https://cdn.example.com/2.m3u8"},
		},

		SyncedAt: now,
	}
}

func newTestSubscriptionService() *subscription.Service {
	return subscription.New(
		catalogapi.New(&fakePageSource{
			body:  subscriptionJSON("某剧", "第1集$https://cdn.example.com/1.m3u8", "第2集$https://cdn.example.com/2.m3u8"),
			final: mustParseURL(),
		}),
		newMemoryStore(seedSubscription()),
		&fakeSaver{path: "/tmp/某剧.m3u"},
	)
}

func mustParseURL() *url.URL {
	parsed, _ := url.Parse("https://bfzy.tv/index.php/vod/detail/id/1.html")
	return parsed
}

func newSubscriptionEngine(svc *subscription.Service) *gin.Engine {
	return NewRouter(http.NotFoundHandler(), Deps{Subscriptions: svc})
}

func doJSON(t *testing.T, engine *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := newTestRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func decodeSubscription(t *testing.T, rec *httptest.ResponseRecorder) subscriptionBody {
	t.Helper()
	var body subscriptionBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode subscription: %v (%s)", err, rec.Body.String())
	}
	return body
}

func TestListSubscriptions(t *testing.T) {
	engine := newSubscriptionEngine(newTestSubscriptionService())
	rec := doJSON(t, engine, http.MethodGet, "/api/bf/subscriptions", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var list []subscriptionBody
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list) != 1 || list[0].ID != 1 || list[0].EpisodeCount != 2 {
		t.Fatalf("list = %+v", list)
	}
	if strings.Contains(rec.Body.String(), "episodes") {
		t.Fatalf("list leaked episodes: %s", rec.Body.String())
	}
}

func TestCreateSubscription(t *testing.T) {
	svc := newTestSubscriptionService()
	engine := newSubscriptionEngine(svc)
	rec := doJSON(t, engine, http.MethodPost, "/api/bf/subscriptions", `{"url":"https://bfzy.tv/index.php/vod/detail/id/2.html"}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	got := decodeSubscription(t, rec)
	if got.Name != "某剧" || got.EpisodeCount != 2 || got.ID != 2 || got.Cover == "" || got.SyncedAt.IsZero() || got.UpdateAvailableAt != nil {
		t.Fatalf("body = %+v", got)
	}
	subs, err := svc.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(subs) != 2 {
		t.Fatalf("subscriptions = %d, want 2", len(subs))
	}
}

func TestCreateRejectsBadURL(t *testing.T) {
	engine := newSubscriptionEngine(newTestSubscriptionService())
	rec := doJSON(t, engine, http.MethodPost, "/api/bf/subscriptions", `{"url":"ftp://x"}`)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := decodeError(t, rec).Code; got != CodeSubscriptionBadURL {
		t.Fatalf("code = %q, want %q", got, CodeSubscriptionBadURL)
	}
}

func TestCreateRejectsDuplicate(t *testing.T) {
	engine := newSubscriptionEngine(newTestSubscriptionService())
	rec := doJSON(t, engine, http.MethodPost, "/api/bf/subscriptions", `{"url":"https://bfzy.tv/index.php/vod/detail/id/1.html"}`)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != CodeSubscriptionDuplicate {
		t.Fatalf("code = %q, want %q", got, CodeSubscriptionDuplicate)
	}
}

func TestCreateInvalidPage(t *testing.T) {
	svc := subscription.New(
		catalogapi.New(&fakePageSource{body: []byte(`<html><body>no playlist</body></html>`), final: mustParseURL()}),
		newMemoryStore(),
		&fakeSaver{},
	)
	rec := doJSON(t, newSubscriptionEngine(svc), http.MethodPost, "/api/bf/subscriptions", `{"url":"https://bfzy.tv/index.php/vod/detail/id/2.html"}`)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != CodeSubscriptionInvalidPage {
		t.Fatalf("code = %q, want %q", got, CodeSubscriptionInvalidPage)
	}
}

func TestCreateUpstreamError(t *testing.T) {
	svc := subscription.New(
		catalogapi.New(&fakePageSource{err: errors.New("boom")}),
		newMemoryStore(),
		&fakeSaver{},
	)
	rec := doJSON(t, newSubscriptionEngine(svc), http.MethodPost, "/api/bf/subscriptions", `{"url":"https://bfzy.tv/index.php/vod/detail/id/2.html"}`)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != CodeSubscriptionUpstream {
		t.Fatalf("code = %q, want %q", got, CodeSubscriptionUpstream)
	}
}

func TestCreateRejectsNonJSONBody(t *testing.T) {
	engine := newSubscriptionEngine(newTestSubscriptionService())
	rec := doJSON(t, engine, http.MethodPost, "/api/bf/subscriptions", "nope")

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := decodeError(t, rec).Code; got != CodeBadRequest {
		t.Fatalf("code = %q, want %q", got, CodeBadRequest)
	}
}

func TestDeleteSubscription(t *testing.T) {
	engine := newSubscriptionEngine(newTestSubscriptionService())
	rec := doJSON(t, engine, http.MethodDelete, "/api/bf/subscriptions/1", "")

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("body = %q, want empty", rec.Body.String())
	}

	second := doJSON(t, engine, http.MethodDelete, "/api/bf/subscriptions/1", "")
	if second.Code != http.StatusNotFound {
		t.Fatalf("second status = %d", second.Code)
	}
}

func TestRefreshSubscription(t *testing.T) {
	svc := subscription.New(
		catalogapi.New(&fakePageSource{
			body:  subscriptionJSON("某剧", "第1集$https://cdn.example.com/1.m3u8", "第2集$https://cdn.example.com/2.m3u8", "第3集$https://cdn.example.com/3.m3u8"),
			final: mustParseURL(),
		}),
		newMemoryStore(seedSubscription()),
		&fakeSaver{},
	)
	rec := doJSON(t, newSubscriptionEngine(svc), http.MethodPost, "/api/bf/subscriptions/1/refresh", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := decodeSubscription(t, rec); got.EpisodeCount != 3 {
		t.Fatalf("episodeCount = %d, want 3", got.EpisodeCount)
	}
}

func TestPlaylistFile(t *testing.T) {
	engine := newSubscriptionEngine(newTestSubscriptionService())
	rec := doJSON(t, engine, http.MethodGet, "/api/bf/subscriptions/1/playlist.m3u", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "audio/x-mpegurl" {
		t.Fatalf("content-type = %q, want audio/x-mpegurl", got)
	}
	disposition := rec.Header().Get("Content-Disposition")
	if !strings.Contains(disposition, "attachment") || !strings.Contains(disposition, "filename*=UTF-8''") {
		t.Fatalf("content-disposition = %q", disposition)
	}
	want := "#EXTM3U\n" +
		"#EXTINF:-1,第1集\n" +
		"http://127.0.0.1:12138/api/bf/adblock/playlist?url=https%3A%2F%2Fcdn.example.com%2F1.m3u8\n" +
		"#EXTINF:-1,第2集\n" +
		"http://127.0.0.1:12138/api/bf/adblock/playlist?url=https%3A%2F%2Fcdn.example.com%2F2.m3u8\n"
	if rec.Body.String() != want {
		t.Fatalf("body = %q, want %q", rec.Body.String(), want)
	}
}

func TestPlaylistMissing(t *testing.T) {
	engine := newSubscriptionEngine(newTestSubscriptionService())
	rec := doJSON(t, engine, http.MethodGet, "/api/bf/subscriptions/99/playlist.m3u", "")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != CodeSubscriptionNotFound {
		t.Fatalf("code = %q, want %q", got, CodeSubscriptionNotFound)
	}
}

func TestListStorageError(t *testing.T) {
	svc := subscription.New(
		catalogapi.New(&fakePageSource{body: subscriptionJSON("某剧", "第1集$https://cdn.example.com/1.m3u8"), final: mustParseURL()}),
		&memoryStore{err: errors.New("boom")},
		&fakeSaver{},
	)
	rec := doJSON(t, newSubscriptionEngine(svc), http.MethodGet, "/api/bf/subscriptions", "")

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	body := decodeError(t, rec)
	if body.Code != CodeInternal {
		t.Fatalf("code = %q, want %q", body.Code, CodeInternal)
	}
	if !strings.Contains(body.Message, "订阅") {
		t.Fatalf("message = %q, want a subscription storage hint", body.Message)
	}
}

// 真正的 HTTP 403 是上游抓取失败，按设计走 502；页面内容里的拦截页才是 422。
type forbiddenCatalog struct{}

func (forbiddenCatalog) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{Request: req, StatusCode: http.StatusForbidden, Body: http.NoBody}, nil
}

func TestCreateUpstream403(t *testing.T) {
	svc := subscription.New(catalogapi.New(remotehttp.New(&http.Client{Transport: forbiddenCatalog{}})), newMemoryStore(), &fakeSaver{})
	rec := doJSON(t, newSubscriptionEngine(svc), http.MethodPost, "/api/bf/subscriptions", `{"url":"https://bfzy.tv/vod/detail/id/1.html"}`)
	if rec.Code != http.StatusBadGateway || decodeError(t, rec).Code != CodeSubscriptionUpstream {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestSaveSubscription(t *testing.T) {
	engine := newSubscriptionEngine(newTestSubscriptionService())
	rec := doJSON(t, engine, http.MethodPost, "/api/bf/subscriptions/1/save", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body saveBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode save: %v", err)
	}
	if body.Path != "/tmp/某剧.m3u" {
		t.Fatalf("path = %q", body.Path)
	}
}

func TestSaveCancel(t *testing.T) {
	svc := subscription.New(
		catalogapi.New(&fakePageSource{body: subscriptionJSON("某剧", "第1集$https://cdn.example.com/1.m3u8"), final: mustParseURL()}),
		newMemoryStore(seedSubscription()),
		&fakeSaver{cancelled: true},
	)
	rec := doJSON(t, newSubscriptionEngine(svc), http.MethodPost, "/api/bf/subscriptions/1/save", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var body saveBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode save: %v", err)
	}
	if body.Path != "" {
		t.Fatalf("path = %q, want empty", body.Path)
	}
}

func TestSaveFailed(t *testing.T) {
	svc := subscription.New(
		catalogapi.New(&fakePageSource{body: subscriptionJSON("某剧", "第1集$https://cdn.example.com/1.m3u8"), final: mustParseURL()}),
		newMemoryStore(seedSubscription()),
		&fakeSaver{err: errors.New("disk full")},
	)
	rec := doJSON(t, newSubscriptionEngine(svc), http.MethodPost, "/api/bf/subscriptions/1/save", "")

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := decodeError(t, rec).Code; got != CodeSubscriptionSaveFailed {
		t.Fatalf("code = %q, want %q", got, CodeSubscriptionSaveFailed)
	}
}

func TestSaveMissing(t *testing.T) {
	engine := newSubscriptionEngine(newTestSubscriptionService())
	rec := doJSON(t, engine, http.MethodPost, "/api/bf/subscriptions/99/save", "")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := decodeError(t, rec).Code; got != CodeSubscriptionNotFound {
		t.Fatalf("code = %q, want %q", got, CodeSubscriptionNotFound)
	}
}

// 播放器拿到的地址不能带 attachment，否则可能被当成下载文件。
func TestPlaylistInline(t *testing.T) {
	engine := newSubscriptionEngine(newTestSubscriptionService())
	rec := doJSON(t, engine, http.MethodGet, "/api/bf/subscriptions/1/playlist.m3u?inline=1", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Disposition"); got != "" {
		t.Fatalf("content-disposition = %q, want empty", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "audio/x-mpegurl" {
		t.Fatalf("content-type = %q", got)
	}
}

// 导出的 m3u 里每条地址都要用调用方访问本服务的主机，局域网设备下载后才能直接播。
func TestSubscriptionPlaylistUsesRequestHost(t *testing.T) {
	engine := newSubscriptionEngine(newTestSubscriptionService())
	req := newTestRequest(http.MethodGet, "/api/bf/subscriptions/1/playlist.m3u", nil)
	req.Host = "192.168.1.7:12138"
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	want := "#EXTM3U\n" +
		"#EXTINF:-1,第1集\n" +
		"http://192.168.1.7:12138/api/bf/adblock/playlist?url=https%3A%2F%2Fcdn.example.com%2F1.m3u8\n" +
		"#EXTINF:-1,第2集\n" +
		"http://192.168.1.7:12138/api/bf/adblock/playlist?url=https%3A%2F%2Fcdn.example.com%2F2.m3u8\n"
	if rec.Body.String() != want {
		t.Fatalf("body = %q, want %q", rec.Body.String(), want)
	}
}

func TestReorderSubscriptions(t *testing.T) {
	second := seedSubscription()
	second.ID = 2
	second.Resource.Name = "另一部"

	svc := subscription.New(
		catalogapi.New(&fakePageSource{body: subscriptionJSON("某剧", "第1集$https://cdn.example.com/1.m3u8"), final: mustParseURL()}),
		newMemoryStore(seedSubscription(), second),
		&fakeSaver{},
	)
	engine := newSubscriptionEngine(svc)

	rec := doJSON(t, engine, http.MethodPut, "/api/bf/subscriptions/order", `{"ids":[2,1]}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, engine, http.MethodGet, "/api/bf/subscriptions", "")
	var list []subscriptionBody
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list) != 2 || list[0].ID != 2 || list[1].ID != 1 {
		t.Fatalf("order = %+v", list)
	}
}

func TestReorderSubscriptionsRejectsUnknownIDs(t *testing.T) {
	engine := newSubscriptionEngine(newTestSubscriptionService())
	rec := doJSON(t, engine, http.MethodPut, "/api/bf/subscriptions/order", `{"ids":[99]}`)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != CodeBadRequest {
		t.Fatalf("code = %q, want %q", got, CodeBadRequest)
	}
}

func TestReorderSubscriptionsRejectsMalformedBody(t *testing.T) {
	engine := newSubscriptionEngine(newTestSubscriptionService())
	rec := doJSON(t, engine, http.MethodPut, "/api/bf/subscriptions/order", "nope")

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != CodeBadRequest {
		t.Fatalf("code = %q, want %q", got, CodeBadRequest)
	}
}

func (m *memoryStore) Summaries() ([]model.Summary, error) {
	subs, err := m.List()
	if err != nil {
		return nil, err
	}
	out := make([]model.Summary, len(subs))
	for i, sub := range subs {
		out[i] = sub.Summary()
	}
	return out, nil
}
