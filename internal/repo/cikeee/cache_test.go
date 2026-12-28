package cikeee

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"local/puffpin/internal/usecase/daily"
)

func sampleMovie(date, title, imageURL string) daily.Movie {
	return daily.Movie{
		Date:     date,
		Title:    title,
		Quote:    "一句台词",
		Rating:   "9.1",
		Year:     "2024",
		Area:     "美国",
		Link:     "https://www.cikeee.cc/ov/1.html",
		ImageURL: imageURL,
		Genres:   []string{"剧情", "科幻"},
	}
}

func TestCacheMemoryOnly(t *testing.T) {
	cache := NewCache("")
	ctx := context.Background()
	if _, ok, err := cache.Load(ctx); err != nil || ok {
		t.Fatalf("empty Load = ok %v, err %v", ok, err)
	}
	movie := sampleMovie("2026-12-28", "内存影片", encodeDataURL("image/png", testPNG(t)))
	if err := cache.Save(ctx, movie); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, ok, err := cache.Load(ctx)
	if err != nil || !ok {
		t.Fatalf("Load = ok %v, err %v", ok, err)
	}
	if !reflect.DeepEqual(loaded, movie) {
		t.Fatalf("loaded = %+v, want %+v", loaded, movie)
	}

	next := sampleMovie("2026-12-29", "更新影片", "")
	if err := cache.Save(ctx, next); err != nil {
		t.Fatalf("Save overwrite: %v", err)
	}
	loaded, ok, err = cache.Load(ctx)
	if err != nil || !ok || !reflect.DeepEqual(loaded, next) {
		t.Fatalf("Load after overwrite = %+v, ok %v, err %v", loaded, ok, err)
	}
}

func TestCacheDiskPersistenceAndRestart(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "daily-cache")
	pngData := testPNG(t)
	jpegData := testJPEG(t)
	movie := sampleMovie("2026-12-28", "磁盘影片", encodeDataURL("image/png", pngData))

	cache := NewCache(dir)
	if err := cache.Save(ctx, movie); err != nil {
		t.Fatalf("Save: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %v, want metadata + image", entryNames(entries))
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".tmp") {
			t.Fatalf("leftover temp file: %s", entry.Name())
		}
	}

	record, ok, err := readMetadata(dir)
	if err != nil || !ok {
		t.Fatalf("readMetadata = ok %v, err %v", ok, err)
	}
	if record.ImageFile == "" || record.ImageMIME != "image/png" {
		t.Fatalf("metadata = %+v", record)
	}
	imageData, err := os.ReadFile(filepath.Join(dir, record.ImageFile))
	if err != nil {
		t.Fatalf("read image: %v", err)
	}
	if !bytes.Equal(imageData, pngData) {
		t.Fatalf("persisted image differs from original")
	}

	// 模拟重启：用同一目录新建实例读取。
	restarted := NewCache(dir)
	loaded, ok, err := restarted.Load(ctx)
	if err != nil || !ok {
		t.Fatalf("Load after restart = ok %v, err %v", ok, err)
	}
	if !reflect.DeepEqual(loaded, movie) {
		t.Fatalf("loaded = %+v, want %+v", loaded, movie)
	}

	// 跨天更新换成另一张图，旧图片应被清理。
	next := sampleMovie("2026-12-29", "新影片", encodeDataURL("image/jpeg", jpegData))
	if err := restarted.Save(ctx, next); err != nil {
		t.Fatalf("Save next: %v", err)
	}
	entries, err = os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir after update: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries after update = %v, want metadata + one image", entryNames(entries))
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".png") {
			t.Fatalf("old image not removed: %s", entry.Name())
		}
	}
	loaded, ok, err = NewCache(dir).Load(ctx)
	if err != nil || !ok || !reflect.DeepEqual(loaded, next) {
		t.Fatalf("Load after update = %+v, ok %v, err %v", loaded, ok, err)
	}

	// 没有配图时只保留元数据。
	withoutImage := sampleMovie("2026-12-30", "无配图影片", "")
	if err := restarted.Save(ctx, withoutImage); err != nil {
		t.Fatalf("Save without image: %v", err)
	}
	entries, err = os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir after no image: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != metadataName {
		t.Fatalf("entries = %v, want only %s", entryNames(entries), metadataName)
	}
	loaded, ok, err = NewCache(dir).Load(ctx)
	if err != nil || !ok || !reflect.DeepEqual(loaded, withoutImage) {
		t.Fatalf("Load without image = %+v, ok %v, err %v", loaded, ok, err)
	}
}

func TestCacheSaveRejectsInvalidImageWithoutTouchingCache(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "daily-cache")
	cache := NewCache(dir)
	original := sampleMovie("2026-12-28", "原影片", encodeDataURL("image/png", testPNG(t)))
	if err := cache.Save(ctx, original); err != nil {
		t.Fatalf("Save: %v", err)
	}
	metadataBefore, err := os.ReadFile(filepath.Join(dir, metadataName))
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	entriesBefore, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}

	invalid := sampleMovie("2026-12-29", "坏图片", "data:image/svg+xml;base64,PHN2Zy8+")
	if err := cache.Save(ctx, invalid); err == nil {
		t.Fatal("invalid image accepted")
	}

	loaded, ok, err := NewCache(dir).Load(ctx)
	if err != nil || !ok || !reflect.DeepEqual(loaded, original) {
		t.Fatalf("cache changed after failed save: %+v, ok %v, err %v", loaded, ok, err)
	}
	metadataAfter, err := os.ReadFile(filepath.Join(dir, metadataName))
	if err != nil {
		t.Fatalf("read metadata after: %v", err)
	}
	if !bytes.Equal(metadataBefore, metadataAfter) {
		t.Fatal("metadata changed after failed save")
	}
	entriesAfter, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir after: %v", err)
	}
	if len(entriesAfter) != len(entriesBefore) {
		t.Fatalf("entries after failed save = %v, before = %v", entryNames(entriesAfter), entryNames(entriesBefore))
	}
}

func TestCacheLoadErrors(t *testing.T) {
	ctx := context.Background()
	t.Run("没有缓存目录", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "missing")
		if _, ok, err := NewCache(dir).Load(ctx); err != nil || ok {
			t.Fatalf("Load = ok %v, err %v", ok, err)
		}
	})

	t.Run("元数据损坏", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, metadataName), []byte("{bad"), 0o600); err != nil {
			t.Fatalf("write metadata: %v", err)
		}
		if _, _, err := NewCache(dir).Load(ctx); err == nil {
			t.Fatal("corrupt metadata accepted")
		}
	})

	t.Run("元数据版本不支持", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, metadataName), []byte(`{"version":99}`), 0o600); err != nil {
			t.Fatalf("write metadata: %v", err)
		}
		if _, _, err := NewCache(dir).Load(ctx); err == nil {
			t.Fatal("unsupported version accepted")
		}
	})

	t.Run("图片文件缺失", func(t *testing.T) {
		dir := t.TempDir()
		record := metadataOf(sampleMovie("2026-12-28", "影片", ""), "image-missing.png", "image/png")
		data, err := json.Marshal(record)
		if err != nil {
			t.Fatalf("marshal metadata: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, metadataName), data, 0o600); err != nil {
			t.Fatalf("write metadata: %v", err)
		}
		if _, _, err := NewCache(dir).Load(ctx); err == nil {
			t.Fatal("missing image file accepted")
		}
	})

	t.Run("图片文件名越界", func(t *testing.T) {
		dir := t.TempDir()
		record := metadataOf(sampleMovie("2026-12-28", "影片", ""), "../secret.png", "image/png")
		data, err := json.Marshal(record)
		if err != nil {
			t.Fatalf("marshal metadata: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, metadataName), data, 0o600); err != nil {
			t.Fatalf("write metadata: %v", err)
		}
		if _, _, err := NewCache(dir).Load(ctx); err == nil {
			t.Fatal("unsafe image filename accepted")
		}
	})
}

func entryNames(entries []os.DirEntry) []string {
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}
