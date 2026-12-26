package subscriptions_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	"local/puffpin/internal/domain/bfzy"
	"local/puffpin/internal/repo/subscriptions"
	"local/puffpin/internal/usecase/subscription"
)

func newTestStore(t *testing.T) (*subscriptions.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "subscriptions.json")
	return subscriptions.NewStore(path), path
}

func testSubscription(id, name string, created time.Time, episodes ...bfzy.Episode) subscription.Subscription {
	return subscription.Subscription{
		ID:        id,
		Name:      name,
		URL:       "https://example.com/detail/" + id + ".html",
		Episodes:  episodes,
		CreatedAt: created,
		UpdatedAt: created.Add(time.Minute),
	}
}

func TestStorePersistsAcrossInstances(t *testing.T) {
	store, path := newTestStore(t)
	first := testSubscription("sub_1", "某剧", time.Now(), bfzy.Episode{Name: "第一集", URL: "https://cdn/1.m3u8"})
	second := testSubscription("sub_2", "另一部", time.Now(), bfzy.Episode{Name: "第二集", URL: "https://cdn/2.m3u8"})
	if err := store.Put(first); err != nil {
		t.Fatalf("Put first: %v", err)
	}
	if err := store.Put(second); err != nil {
		t.Fatalf("Put second: %v", err)
	}

	reloaded := subscriptions.NewStore(path)
	got, err := reloaded.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("subscriptions = %d, want 2", len(got))
	}
	byID := map[string]subscription.Subscription{}
	for _, sub := range got {
		byID[sub.ID] = sub
	}
	if byID["sub_1"].Name != "某剧" || byID["sub_1"].Episodes[0].Name != "第一集" {
		t.Fatalf("sub_1 = %+v", byID["sub_1"])
	}
	if byID["sub_2"].URL != "https://example.com/detail/sub_2.html" {
		t.Fatalf("sub_2 url = %q", byID["sub_2"].URL)
	}
}

func TestStorePrependsNewSubscription(t *testing.T) {
	store, _ := newTestStore(t)
	if err := store.Put(testSubscription("sub_new", "新", time.Now())); err != nil {
		t.Fatalf("Put new: %v", err)
	}
	if err := store.Put(testSubscription("sub_old", "旧", time.Now().Add(-time.Hour))); err != nil {
		t.Fatalf("Put old: %v", err)
	}

	got, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 2 || got[0].ID != "sub_old" || got[1].ID != "sub_new" {
		t.Fatalf("order = %+v", got)
	}
}

func TestStoreReorderPersistsAcrossInstances(t *testing.T) {
	store, path := newTestStore(t)
	for _, sub := range []subscription.Subscription{
		testSubscription("sub_a", "A", time.Now().Add(-2*time.Hour)),
		testSubscription("sub_b", "B", time.Now().Add(-time.Hour)),
		testSubscription("sub_c", "C", time.Now()),
	} {
		if err := store.Put(sub); err != nil {
			t.Fatalf("Put %s: %v", sub.ID, err)
		}
	}
	if err := store.Reorder([]string{"sub_a", "sub_c", "sub_b"}); err != nil {
		t.Fatalf("Reorder: %v", err)
	}

	reloaded := subscriptions.NewStore(path)
	got, err := reloaded.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []string{"sub_a", "sub_c", "sub_b"}
	if len(got) != len(want) {
		t.Fatalf("subscriptions = %d, want %d", len(got), len(want))
	}
	for i, id := range want {
		if got[i].ID != id {
			t.Fatalf("order[%d] = %q, want %q", i, got[i].ID, id)
		}
	}
}

func TestStoreReorderRejectsBadIDs(t *testing.T) {
	store, path := newTestStore(t)
	if err := store.Put(testSubscription("sub_a", "A", time.Now())); err != nil {
		t.Fatalf("Put a: %v", err)
	}
	if err := store.Put(testSubscription("sub_b", "B", time.Now())); err != nil {
		t.Fatalf("Put b: %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}

	for _, ids := range [][]string{
		{"sub_a"},
		{"sub_a", "missing"},
		{"sub_a", "sub_a"},
		nil,
	} {
		if err := store.Reorder(ids); !errors.Is(err, subscription.ErrBadOrder) {
			t.Fatalf("Reorder(%v) = %v, want ErrBadOrder", ids, err)
		}
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("file changed after a rejected reorder")
	}
	got, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 2 || got[0].ID != "sub_b" || got[1].ID != "sub_a" {
		t.Fatalf("order after rejected reorder = %+v", got)
	}
}

func TestStoreMigratesLegacyOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "subscriptions.json")
	legacy := []byte(`{
  "version": 1,
  "subscriptions": [
    {"id":"sub_old","name":"旧","url":"https://example.com/old","episodes":[],"createdAt":"2026-12-01T00:00:00Z","updatedAt":"2026-12-01T00:00:00Z"},
    {"id":"sub_new","name":"新","url":"https://example.com/new","episodes":[],"createdAt":"2026-12-02T00:00:00Z","updatedAt":"2026-12-02T00:00:00Z"}
  ]
}`)
	if err := os.WriteFile(path, legacy, 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}

	store := subscriptions.NewStore(path)
	got, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 2 || got[0].ID != "sub_new" || got[1].ID != "sub_old" {
		t.Fatalf("legacy order = %+v", got)
	}

	if err := store.Put(testSubscription("sub_latest", "最新", time.Now())); err != nil {
		t.Fatalf("Put: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	var stored struct {
		Version       int `json:"version"`
		Subscriptions []struct {
			ID string `json:"id"`
		} `json:"subscriptions"`
	}
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatalf("decode file: %v", err)
	}
	if stored.Version != 2 {
		t.Fatalf("version = %d, want 2", stored.Version)
	}
	want := []string{"sub_latest", "sub_new", "sub_old"}
	for i, id := range want {
		if stored.Subscriptions[i].ID != id {
			t.Fatalf("file order[%d] = %q, want %q", i, stored.Subscriptions[i].ID, id)
		}
	}
}

func TestStorePutKeepsPositionWhenUpdating(t *testing.T) {
	store, _ := newTestStore(t)
	for _, sub := range []subscription.Subscription{
		testSubscription("sub_a", "A", time.Now().Add(-2*time.Hour)),
		testSubscription("sub_b", "B", time.Now().Add(-time.Hour)),
		testSubscription("sub_c", "C", time.Now()),
	} {
		if err := store.Put(sub); err != nil {
			t.Fatalf("Put %s: %v", sub.ID, err)
		}
	}

	if err := store.Put(testSubscription("sub_a", "A 改了名", time.Now())); err != nil {
		t.Fatalf("Put updated: %v", err)
	}
	got, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []string{"sub_c", "sub_b", "sub_a"}
	for i, id := range want {
		if got[i].ID != id {
			t.Fatalf("order[%d] = %q, want %q", i, got[i].ID, id)
		}
	}
	if got[2].Name != "A 改了名" {
		t.Fatalf("updated name = %q", got[2].Name)
	}
}

func TestStoreDelete(t *testing.T) {
	store, _ := newTestStore(t)
	if err := store.Put(testSubscription("sub_1", "某剧", time.Now())); err != nil {
		t.Fatalf("Put: %v", err)
	}

	deleted, err := store.Delete("sub_1")
	if err != nil || !deleted {
		t.Fatalf("Delete = %v, %v", deleted, err)
	}
	if _, ok, err := store.Get("sub_1"); err != nil || ok {
		t.Fatalf("Get after delete = ok %v, err %v", ok, err)
	}
	deleted, err = store.Delete("sub_1")
	if err != nil || deleted {
		t.Fatalf("second Delete = %v, %v", deleted, err)
	}
}

func TestStoreMissingFileIsEmpty(t *testing.T) {
	store := subscriptions.NewStore(filepath.Join(t.TempDir(), "missing", "subscriptions.json"))
	got, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("subscriptions = %d, want 0", len(got))
	}
}

func TestStoreCorruptFileFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "subscriptions.json")
	corrupt := []byte(`{"version":1,"subscriptions":[`)
	if err := os.WriteFile(path, corrupt, 0o600); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}

	store := subscriptions.NewStore(path)
	if _, err := store.List(); err == nil {
		t.Fatal("List succeeded on a corrupt file")
	}
	if err := store.Put(testSubscription("sub_1", "某剧", time.Now())); err == nil {
		t.Fatal("Put succeeded on a corrupt file")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if string(after) != string(corrupt) {
		t.Fatalf("corrupt file was overwritten: %q", after)
	}
}

func TestStoreCreatesParentDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "one", "two", "subscriptions.json")
	store := subscriptions.NewStore(path)
	if err := store.Put(testSubscription("sub_1", "某剧", time.Now())); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("stat file: %v", err)
	}
}

func TestStoreRejectsUnknownVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "subscriptions.json")
	if err := os.WriteFile(path, []byte(`{"version":99,"subscriptions":[]}`), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	store := subscriptions.NewStore(path)
	if _, err := store.List(); err == nil {
		t.Fatal("List accepted an unknown version")
	}
}

func TestStoreListReturnsCopy(t *testing.T) {
	store, _ := newTestStore(t)
	episode := bfzy.Episode{Name: "第一集", URL: "https://cdn/1.m3u8"}
	if err := store.Put(testSubscription("sub_1", "某剧", time.Now(), episode)); err != nil {
		t.Fatalf("Put: %v", err)
	}

	first, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	first[0].Name = "改坏了"
	first[0].Episodes[0].Name = "改坏了"

	second, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if second[0].Name != "某剧" || second[0].Episodes[0].Name != "第一集" {
		t.Fatalf("store was mutated through List: %+v", second[0])
	}
}

func TestTwoStoresDoNotLoseEachOthersUpdates(t *testing.T) {
	_, path := newTestStore(t)
	first := subscriptions.NewStore(path)
	second := subscriptions.NewStore(path)

	subA := testSubscription("sub_a", "甲", time.Now())
	subB := testSubscription("sub_b", "乙", time.Now())
	subC := testSubscription("sub_c", "丙", time.Now())
	if err := first.Put(subA); err != nil {
		t.Fatalf("first Put: %v", err)
	}
	// second 还停在启动时的空快照；写前重读后不能把 sub_a 覆盖掉。
	if err := second.Put(subB); err != nil {
		t.Fatalf("second Put: %v", err)
	}
	list, err := first.List()
	if err != nil {
		t.Fatalf("first List: %v", err)
	}
	if ids := subscriptionIDs(list); !slices.Equal(ids, []string{"sub_b", "sub_a"}) {
		t.Fatalf("ids after two-store writes = %v, want [sub_b sub_a]", ids)
	}

	if err := first.Put(subC); err != nil {
		t.Fatalf("first Put sub_c: %v", err)
	}
	if _, err := second.Delete("sub_a"); err != nil {
		t.Fatalf("second Delete: %v", err)
	}
	list, err = first.List()
	if err != nil {
		t.Fatalf("first List after delete: %v", err)
	}
	if ids := subscriptionIDs(list); !slices.Equal(ids, []string{"sub_c", "sub_b"}) {
		t.Fatalf("ids after cross-instance delete = %v, want [sub_c sub_b]", ids)
	}
	if err := second.Reorder([]string{"sub_b", "sub_c"}); err != nil {
		t.Fatalf("second Reorder: %v", err)
	}
	list, err = first.List()
	if err != nil {
		t.Fatalf("first List after reorder: %v", err)
	}
	if ids := subscriptionIDs(list); !slices.Equal(ids, []string{"sub_b", "sub_c"}) {
		t.Fatalf("ids after cross-instance reorder = %v, want [sub_b sub_c]", ids)
	}
}

func TestConcurrentWritesFromTwoStoresKeepAll(t *testing.T) {
	_, path := newTestStore(t)
	first := subscriptions.NewStore(path)
	second := subscriptions.NewStore(path)

	const perStore = 12
	var wg sync.WaitGroup
	errs := make(chan error, perStore*2)
	for i := 0; i < perStore; i++ {
		index := i
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err := first.Put(testSubscription(fmt.Sprintf("a%02d", index), "甲", time.Now())); err != nil {
				errs <- err
			}
		}()
		go func() {
			defer wg.Done()
			if err := second.Put(testSubscription(fmt.Sprintf("b%02d", index), "乙", time.Now())); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent Put: %v", err)
	}

	list, err := first.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	seen := make(map[string]bool, len(list))
	for _, sub := range list {
		seen[sub.ID] = true
	}
	if len(seen) != perStore*2 {
		t.Fatalf("stored subscriptions = %d, want %d; writes were lost", len(seen), perStore*2)
	}
}

func subscriptionIDs(list []subscription.Subscription) []string {
	ids := make([]string, 0, len(list))
	for _, sub := range list {
		ids = append(ids, sub.ID)
	}
	return ids
}

func TestStoreListSkipsReadWhenFileUnchanged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod 不能阻止 Windows 读取文件")
	}
	store, path := newTestStore(t)
	sub := testSubscription("sub_1", "某剧", time.Now(), bfzy.Episode{Name: "第一集", URL: "https://cdn/1.m3u8"})
	if err := store.Put(sub); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if err := os.Chmod(path, 0o000); err != nil {
		t.Fatalf("chmod subscriptions file: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o600) })

	got, err := store.List()
	if err != nil {
		t.Fatalf("List with unchanged file: %v", err)
	}
	if len(got) != 1 || got[0].ID != sub.ID {
		t.Fatalf("List = %+v, want the cached subscription", got)
	}
	if _, ok, err := store.Get(sub.ID); err != nil || !ok {
		t.Fatalf("Get with unchanged file = (%v, %v), want found", ok, err)
	}
}

func TestStoreRefreshSurfacesCorruptFileRepeatedly(t *testing.T) {
	store, path := newTestStore(t)
	if err := store.Put(testSubscription("sub_1", "某剧", time.Now())); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if _, err := store.List(); err != nil {
		t.Fatalf("List before corrupt: %v", err)
	}
	corrupt := []byte(`{"version":2,"subscriptions":[`)
	if err := os.WriteFile(path, corrupt, 0o600); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := store.List(); err == nil {
			t.Fatalf("List %d succeeded after the file became corrupt", i+1)
		}
	}
	if err := store.Put(testSubscription("sub_2", "另一部", time.Now())); err == nil {
		t.Fatal("Put succeeded after the file became corrupt")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read corrupt file: %v", err)
	}
	if !bytes.Equal(after, corrupt) {
		t.Fatal("corrupt file was overwritten")
	}
}
