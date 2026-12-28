package subscription_test

import (
	"context"
	"errors"
	model "local/puffpin/internal/domain/subscription"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"local/puffpin/internal/domain/bfzy"
	"local/puffpin/internal/repo/subscriptions"
	"local/puffpin/internal/usecase/subscription"
)

type catalog struct {
	calls []*url.URL
	fail  bool
}

func (c *catalog) Fetch(_ context.Context, raw string) ([]byte, *url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	c.calls = append(c.calls, u)
	if c.fail || u.Host == "apibfzy.com" {
		return nil, nil, errors.New("上游不可用")
	}
	if u.Query().Get("ac") == "list" {
		return []byte(`{"code":1,"list":[{"vod_id":1,"vod_pic":"https://img.example/1","vod_time":"2025-01-01 09:00:00"}]}`), u, nil
	}
	return resourceJSON("新标题", "正片$https://video.example/1.m3u8"), u, nil
}

func TestSkipPendingAcrossRestarts(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "subscriptions.json")
	store := subscriptions.NewStore(path)
	src := &catalog{}
	local := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	a := oldSubscription(1, "旧标题", bfzy.Episode{Name: "旧集", URL: "https://old.example/1"})
	a.SyncedAt = local
	a.Resource.UpdatedAt = local
	b := a
	b.ID = 2

	b.Resource.UpdatedAt = local.Add(time.Minute)
	for _, sub := range []model.Subscription{a, b} {
		if err := store.Put(sub); err != nil {
			t.Fatal(err)
		}
	}
	svc := newService(src, store)
	if err := svc.SyncPending(ctx, false); err != nil {
		t.Fatal(err)
	}
	if len(src.calls) != 2 || src.calls[1].Host != "bfzyapi.com" {
		t.Fatal(src.calls)
	}
	for _, u := range src.calls {
		if u.Query().Get("ids") != "1" || u.Query().Get("ac") != "list" {
			t.Fatalf("检查包含了已标记的资源：%s", u)
		}
	}
	svc = newService(src, subscriptions.NewStore(path))
	if err := svc.SyncPending(ctx, false); err != nil || len(src.calls) != 2 {
		t.Fatalf("重启后重复检查：%v %v", src.calls, err)
	}
	list, err := store.Summaries()
	if err != nil || len(list) != 2 || list[1].ID != 1 || !list[0].Resource.UpdatedAt.Equal(b.Resource.UpdatedAt) {
		t.Fatal(err, list)
	}
	got, ok, err := store.Get(1)
	if err != nil || !ok || got.Resource.Cover != "https://img.example/1" || !got.Resource.UpdatedAt.Equal(local.Add(time.Hour)) || !got.SyncedAt.Equal(local) || got.Episodes[0].Name != "旧集" {
		t.Fatal(err, got)
	}
	src.fail = true
	if _, err := svc.Refresh(ctx, 1); !errors.Is(err, subscription.ErrUpstream) {
		t.Fatal(err)
	}
	if err := svc.SyncPending(ctx, false); err != nil || len(src.calls) != 4 {
		t.Fatal(err, src.calls)
	}
	src.fail = false
	if err := svc.Delete(2); err != nil {
		t.Fatal(err)
	}
	if err := svc.SyncPending(ctx, true); err != nil {
		t.Fatal(err)
	}
	list, err = store.Summaries()
	if err != nil || len(list) != 1 || list[0].ID != 1 {
		t.Fatal(err, list)
	}
	got, ok, err = store.Get(1)
	if err != nil || !ok || got.Resource.UpdatedAt.After(got.SyncedAt) || got.Resource.Name != "新标题" || got.Episodes[0].Name != "正片" {
		t.Fatal(err, got)
	}
	if err := svc.SyncPending(ctx, true); err != nil || len(src.calls) != 6 {
		t.Fatal(err, src.calls)
	}
}
