package filedialog

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestWrappedCancellation(t *testing.T) {
	cancel := fmt.Errorf("打开文件：%w", errors.New("cancelled by user"))
	if paths, err := Pick(func() ([]string, error) { return nil, cancel }); err != nil || len(paths) != 0 {
		t.Fatalf("取消多选：%v, %v", paths, err)
	}
	if path, err := Save(func() (string, error) { return "", cancel }); err != nil || path != "" {
		t.Fatalf("取消保存：%q, %v", path, err)
	}
	failure := errors.New("cancelled by user: 写入失败")
	for _, cause := range []error{failure, errors.Join(cancel, failure)} {
		if _, err := Save(func() (string, error) { return "", cause }); !errors.Is(err, failure) {
			t.Fatalf("实际错误被当作取消：%v", err)
		}
	}
}

func TestPlaylistReplacement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "节目.m3u")
	if err := os.WriteFile(path, []byte("旧内容"), 0o600); err != nil {
		t.Fatal(err)
	}
	old, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := writePlaylist(path, []byte("新内容")); err != nil {
		t.Fatal(err)
	}
	current, err := os.Stat(path)
	if err != nil || os.SameFile(old, current) {
		t.Fatalf("原文件被直接改写：%v", err)
	}
	blocked := filepath.Join(dir, "已有目录")
	if err := os.Mkdir(blocked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writePlaylist(blocked, []byte("无效")); err == nil {
		t.Fatal("不应覆盖目录")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("替换失败后遗留临时文件：%v, %v", entries, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "新内容" {
		t.Fatalf("保存结果：%q, %v", data, err)
	}
}
