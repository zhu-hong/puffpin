package linespeed_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"local/puffpin/internal/domain/bfzy"
	store "local/puffpin/internal/repo/linespeed"
	"local/puffpin/internal/usecase/linespeed"
)

func TestLatestCompleteRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Puffpin", "bf-speed.json")
	offline := false
	restart := func() *linespeed.Service {
		return linespeed.New(func(ctx context.Context, url string) (time.Duration, error) {
			if offline || url == bfzy.LineURL(0) {
				return 0, context.DeadlineExceeded
			}
			if url == bfzy.LineURL(7) {
				return 12 * time.Millisecond, nil
			}
			return 19 * time.Millisecond, nil
		}, store.Store{Path: path})
	}
	svc := restart()
	read := func() bfzy.SpeedReport {
		r, err := svc.Latest()
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	measure := func(run string, id int) {
		if _, err := svc.RunLine(t.Context(), run, id); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 10 {
		measure("a", i)
	}
	measure("a", 0)
	measure("b", 10)
	if !read().MeasuredAt.IsZero() {
		t.Fatal("重复或跨轮结果被保存")
	}
	measure("a", 10)
	first := read()
	if first.MeasuredAt.IsZero() || first.FastestURL() != bfzy.LineURL(7) || first.Ranked[1].ID != 1 || first.Ranked[10].Failure != "连接超时" {
		t.Fatal(first)
	}
	svc = restart()
	offline = true
	for i := range 10 {
		measure("c", i)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svc.RunLine(ctx, "c", 10); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, read()) {
		t.Fatal("重启或取消后记录改变")
	}
	measure("d", 10)
	for i := range 10 {
		measure("d", i)
	}
	if r := read(); r.FastestURL() != "" || len(r.Ranked) != 11 || r.MeasuredAt.Before(first.MeasuredAt) {
		t.Fatal(r)
	}
	if err := os.WriteFile(path, []byte(`{"ranked":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := restart().Latest(); err == nil {
		t.Fatal("损坏记录被视为有效结果")
	}
}
