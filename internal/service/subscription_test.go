package service

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"local/puffpin/internal/domain/bfzy"
	model "local/puffpin/internal/domain/subscription"
	"local/puffpin/internal/repo/subscriptions"
	"local/puffpin/internal/usecase/subscription"
)

func TestSaveSubscription(t *testing.T) {
	dir := t.TempDir()
	store := subscriptions.NewStore(filepath.Join(dir, "subscriptions.json"))
	if err := store.Put(model.Subscription{ID: 1, Resource: model.Resource{Name: "某剧"}, Episodes: []bfzy.Episode{{Name: "第一集", URL: "https://example.org/video"}}}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "自选.m3u")
	var dialogErr error
	svc := NewSubscription(subscription.New(nil, store), "http://127.0.0.1:12345", func(name string) (string, error) {
		if name != "某剧.m3u" {
			t.Fatalf("建议文件名 = %q", name)
		}
		return path, dialogErr
	})
	if err := svc.SaveSubscription(99); !errors.Is(err, subscription.ErrNotFound) {
		t.Fatalf("缺失订阅：%v", err)
	}
	if err := svc.SaveSubscription(1); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "#EXTM3U\n#EXTINF:-1,第一集\nhttp://127.0.0.1:12345/api/bf/adblock/playlist?url=https%3A%2F%2Fexample.org%2Fvideo") {
		t.Fatalf("保存内容 = %q，错误 = %v", data, err)
	}
	path = ""
	for _, dialogErr = range []error{nil, errors.New("cancelled by user")} {
		if err := svc.SaveSubscription(1); err != nil {
			t.Fatalf("取消不应失败：%v", err)
		}
	}
	dialogErr = errors.New("无法打开对话框")
	if err := svc.SaveSubscription(1); !errors.Is(err, dialogErr) {
		t.Fatalf("对话框错误丢失：%v", err)
	}
	dialogErr, path = nil, dir
	if err := svc.SaveSubscription(1); err == nil {
		t.Fatal("写入目录应返回错误")
	}
}
