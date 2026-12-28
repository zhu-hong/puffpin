package subscriptions_test

import (
	"bytes"
	"errors"
	model "local/puffpin/internal/domain/subscription"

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

func testSubscription(id int, name string, created time.Time, episodes ...bfzy.Episode) model.Subscription {
	return model.Subscription{ID: id, Resource: model.Resource{Name: name, Cover: "https://img.example/p.jpg", UpdatedAt: created}, SyncedAt: created.Add(time.Minute), Episodes: episodes}
}

func TestEmptyFileBlocksWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "subscriptions.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	store := subscriptions.NewStore(path)
	if _, err := store.Summaries(); err == nil {
		t.Fatal("空文件不应当作缺失文件")
	}
	if err := store.Put(model.Subscription{ID: 1}); err == nil {
		t.Fatal("不能覆盖损坏的订阅文件")
	}
}

func TestStorePersistsAcrossInstances(t *testing.T) {
	store, path := newTestStore(t)
	first := testSubscription(1, "某剧", time.Now(), bfzy.Episode{Name: "第一集", URL: "https://cdn/1.m3u8"})
	second := testSubscription(2, "另一部", time.Now(), bfzy.Episode{Name: "第二集", URL: "https://cdn/2.m3u8"})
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
	byID := map[int]model.Subscription{}
	for _, sub := range got {
		byID[sub.ID] = sub
	}
	if byID[1].Resource.Name != "某剧" || byID[1].Episodes[0].Name != "第一集" {
		t.Fatalf("sub_1 = %+v", byID[1])
	}
	if byID[2].Resource.Cover != "https://img.example/p.jpg" {
		t.Fatalf("sub_2 url = %q", byID[2].Resource.Cover)
	}
}

func TestStorePrependsNewSubscription(t *testing.T) {
	store, _ := newTestStore(t)
	if err := store.Put(testSubscription(6, "新", time.Now())); err != nil {
		t.Fatalf("Put new: %v", err)
	}
	if err := store.Put(testSubscription(1, "旧", time.Now().Add(-time.Hour))); err != nil {
		t.Fatalf("Put old: %v", err)
	}

	got, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 2 || got[0].ID != 1 || got[1].ID != 6 {
		t.Fatalf("order = %+v", got)
	}
}

func TestStoreReorderPersistsAcrossInstances(t *testing.T) {
	store, path := newTestStore(t)
	for _, sub := range []model.Subscription{
		testSubscription(3, "A", time.Now().Add(-2*time.Hour)),
		testSubscription(4, "B", time.Now().Add(-time.Hour)),
		testSubscription(5, "C", time.Now()),
	} {
		if err := store.Put(sub); err != nil {
			t.Fatalf("Put %d: %v", sub.ID, err)
		}
	}
	if err := store.Reorder([]int{3, 5, 4}); err != nil {
		t.Fatalf("Reorder: %v", err)
	}

	reloaded := subscriptions.NewStore(path)
	got, err := reloaded.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []int{3, 5, 4}
	if len(got) != len(want) {
		t.Fatalf("subscriptions = %d, want %d", len(got), len(want))
	}
	for i, id := range want {
		if got[i].ID != id {
			t.Fatalf("order[%d] = %d, want %d", i, got[i].ID, id)
		}
	}
}

func TestStoreReorderRejectsBadIDs(t *testing.T) {
	store, path := newTestStore(t)
	if err := store.Put(testSubscription(3, "A", time.Now())); err != nil {
		t.Fatalf("Put a: %v", err)
	}
	if err := store.Put(testSubscription(4, "B", time.Now())); err != nil {
		t.Fatalf("Put b: %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}

	for _, ids := range [][]int{
		{3},
		{3, 99},
		{3, 3},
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
	if len(got) != 2 || got[0].ID != 4 || got[1].ID != 3 {
		t.Fatalf("order after rejected reorder = %+v", got)
	}
}

func TestStorePutKeepsPositionWhenUpdating(t *testing.T) {
	store, _ := newTestStore(t)
	for _, sub := range []model.Subscription{
		testSubscription(3, "A", time.Now().Add(-2*time.Hour)),
		testSubscription(4, "B", time.Now().Add(-time.Hour)),
		testSubscription(5, "C", time.Now()),
	} {
		if err := store.Put(sub); err != nil {
			t.Fatalf("Put %d: %v", sub.ID, err)
		}
	}

	if err := store.Put(testSubscription(3, "A 改了名", time.Now())); err != nil {
		t.Fatalf("Put updated: %v", err)
	}
	got, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []int{5, 4, 3}
	for i, id := range want {
		if got[i].ID != id {
			t.Fatalf("order[%d] = %d, want %d", i, got[i].ID, id)
		}
	}
	if got[2].Resource.Name != "A 改了名" {
		t.Fatalf("updated name = %q", got[2].Resource.Name)
	}
}

func TestStoreDelete(t *testing.T) {
	store, _ := newTestStore(t)
	if err := store.Put(testSubscription(1, "某剧", time.Now())); err != nil {
		t.Fatalf("Put: %v", err)
	}

	deleted, err := store.Delete(1)
	if err != nil || !deleted {
		t.Fatalf("Delete = %v, %v", deleted, err)
	}
	if _, ok, err := store.Get(1); err != nil || ok {
		t.Fatalf("Get after delete = ok %v, err %v", ok, err)
	}
	deleted, err = store.Delete(1)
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
	if err := store.Put(testSubscription(1, "某剧", time.Now())); err == nil {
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
	if err := store.Put(testSubscription(1, "某剧", time.Now())); err != nil {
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
	if err := store.Put(testSubscription(1, "某剧", time.Now(), episode)); err != nil {
		t.Fatalf("Put: %v", err)
	}

	first, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	first[0].Resource.Name = "改坏了"
	first[0].Episodes[0].Name = "改坏了"

	second, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if second[0].Resource.Name != "某剧" || second[0].Episodes[0].Name != "第一集" {
		t.Fatalf("store was mutated through List: %+v", second[0])
	}
}

func TestTwoStoresDoNotLoseEachOthersUpdates(t *testing.T) {
	_, path := newTestStore(t)
	first := subscriptions.NewStore(path)
	second := subscriptions.NewStore(path)

	subA := testSubscription(3, "甲", time.Now())
	subB := testSubscription(4, "乙", time.Now())
	subC := testSubscription(5, "丙", time.Now())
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
	if ids := subscriptionIDs(list); !slices.Equal(ids, []int{4, 3}) {
		t.Fatalf("ids after two-store writes = %v, want [sub_b sub_a]", ids)
	}

	if err := first.Put(subC); err != nil {
		t.Fatalf("first Put sub_c: %v", err)
	}
	if _, err := second.Delete(3); err != nil {
		t.Fatalf("second Delete: %v", err)
	}
	list, err = first.List()
	if err != nil {
		t.Fatalf("first List after delete: %v", err)
	}
	if ids := subscriptionIDs(list); !slices.Equal(ids, []int{5, 4}) {
		t.Fatalf("ids after cross-instance delete = %v, want [sub_c sub_b]", ids)
	}
	if err := second.Reorder([]int{4, 5}); err != nil {
		t.Fatalf("second Reorder: %v", err)
	}
	list, err = first.List()
	if err != nil {
		t.Fatalf("first List after reorder: %v", err)
	}
	if ids := subscriptionIDs(list); !slices.Equal(ids, []int{4, 5}) {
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
			if err := first.Put(testSubscription(index+1, "甲", time.Now())); err != nil {
				errs <- err
			}
		}()
		go func() {
			defer wg.Done()
			if err := second.Put(testSubscription(index+1+perStore, "乙", time.Now())); err != nil {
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
	seen := make(map[int]bool, len(list))
	for _, sub := range list {
		seen[sub.ID] = true
	}
	if len(seen) != perStore*2 {
		t.Fatalf("stored subscriptions = %d, want %d; writes were lost", len(seen), perStore*2)
	}
}

func subscriptionIDs(list []model.Subscription) []int {
	ids := make([]int, 0, len(list))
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
	sub := testSubscription(1, "某剧", time.Now(), bfzy.Episode{Name: "第一集", URL: "https://cdn/1.m3u8"})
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
	if err := store.Put(testSubscription(1, "某剧", time.Now())); err != nil {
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
	if err := store.Put(testSubscription(2, "另一部", time.Now())); err == nil {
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
