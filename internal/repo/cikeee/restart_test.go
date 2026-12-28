package cikeee_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"local/puffpin/internal/repo/cikeee"
	"local/puffpin/internal/usecase/daily"
)

type failingSource struct{}

func (failingSource) Fetch(context.Context) (daily.Movie, error) {
	return daily.Movie{}, errors.New("上游不可用")
}

func testImageDataURL(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buffer.Bytes())
}

func TestRestartFallsBackToPersistedCache(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "daily-cache")
	old := daily.Movie{
		Date:     "2000-01-01",
		Title:    "重启前的影片",
		Quote:    "重启前的台词",
		Rating:   "9.0",
		Year:     "1999",
		Area:     "美国",
		Link:     "https://www.cikeee.cc/ov/1.html",
		ImageURL: testImageDataURL(t),
		Genres:   []string{"剧情"},
	}
	if err := cikeee.NewCache(dir).Save(context.Background(), old); err != nil {
		t.Fatalf("seed cache: %v", err)
	}

	// 模拟重启：新服务实例、新缓存实例、来源请求失败。
	service := daily.New(failingSource{}, cikeee.NewCache(dir))
	got, err := service.Today(context.Background())
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	if !reflect.DeepEqual(got, old) {
		t.Fatalf("movie = %+v, want %+v", got, old)
	}
}

func TestRestartReusesSameDayPersistedCache(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "daily-cache")
	beijing := time.FixedZone("北京时间", 8*3600)
	cached := daily.Movie{
		Date:     time.Now().In(beijing).Format("2006-01-02"),
		Title:    "今日缓存",
		Quote:    "今日台词",
		Rating:   "8.5",
		Year:     "2024",
		Area:     "日本",
		Link:     "https://www.cikeee.cc/ov/2.html",
		ImageURL: testImageDataURL(t),
		Genres:   []string{"动画"},
	}
	if err := cikeee.NewCache(dir).Save(context.Background(), cached); err != nil {
		t.Fatalf("seed cache: %v", err)
	}
	service := daily.New(failingSource{}, cikeee.NewCache(dir))
	got, err := service.Today(context.Background())
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	if !reflect.DeepEqual(got, cached) {
		t.Fatalf("movie = %+v, want %+v", got, cached)
	}
}
