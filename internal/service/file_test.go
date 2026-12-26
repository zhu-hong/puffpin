package service

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"local/puffpin/internal/repo/filestore"
	"local/puffpin/internal/usecase/chatfile"
)

func newPickFilesService(t *testing.T) *FileService {
	t.Helper()
	root := t.TempDir()
	store, err := filestore.NewInstance(filepath.Join(root, "store"), 12138)
	if err != nil {
		t.Fatalf("NewInstance: %v", err)
	}
	files, err := chatfile.New(store)
	if err != nil {
		t.Fatalf("chatfile.New: %v", err)
	}
	return NewFile(files, nil, nil, root)
}

func TestPickFiles(t *testing.T) {
	svc := newPickFilesService(t)
	root := t.TempDir()
	writePickFile := func(name, content string) string {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		return path
	}
	first := writePickFile("first.txt", "hello")
	second := writePickFile("second.bin", "world!")
	selectPaths := func(paths []string) func() ([]string, error) {
		return func() ([]string, error) {
			return paths, nil
		}
	}

	t.Run("registers every selected path in order", func(t *testing.T) {
		picked, err := svc.pickFiles(selectPaths([]string{first, second}))
		if err != nil {
			t.Fatalf("pickFiles: %v", err)
		}
		if len(picked) != 2 {
			t.Fatalf("len(picked) = %d, want 2", len(picked))
		}
		if picked[0].Name != "first.txt" || picked[0].Size != 5 || picked[0].Mime == "" {
			t.Errorf("picked[0] = %+v", picked[0])
		}
		if picked[1].Name != "second.bin" || picked[1].Size != 6 {
			t.Errorf("picked[1] = %+v", picked[1])
		}
		if picked[0].ID == "" || picked[1].ID == "" || picked[0].ID == picked[1].ID {
			t.Errorf("ids = %q, %q, want two distinct non-empty ids", picked[0].ID, picked[1].ID)
		}
	})

	t.Run("empty selection returns an empty slice", func(t *testing.T) {
		picked, err := svc.pickFiles(selectPaths(nil))
		if err != nil {
			t.Fatalf("pickFiles: %v", err)
		}
		if picked == nil || len(picked) != 0 {
			t.Errorf("picked = %#v, want non-nil empty slice", picked)
		}
	})

	t.Run("treats the Wails Windows cancel error as cancellation", func(t *testing.T) {
		picked, err := svc.pickFiles(func() ([]string, error) {
			return nil, errors.New("cancelled by user")
		})
		if err != nil {
			t.Fatalf("pickFiles: %v", err)
		}
		if picked == nil || len(picked) != 0 {
			t.Errorf("picked = %#v, want non-nil empty slice", picked)
		}
	})

	t.Run("wraps other dialog errors", func(t *testing.T) {
		boom := errors.New("dialog exploded")
		picked, err := svc.pickFiles(func() ([]string, error) {
			return nil, boom
		})
		if !errors.Is(err, boom) || picked != nil {
			t.Fatalf("pickFiles = (%#v, %v), want (nil, wrapped error)", picked, err)
		}
		if !strings.Contains(err.Error(), "打开文件对话框失败") {
			t.Errorf("error = %q, want dialog failure prefix", err)
		}
	})

	t.Run("registration failure rejects the whole batch", func(t *testing.T) {
		partial, err := svc.pickFiles(selectPaths([]string{first, filepath.Join(root, "missing.txt")}))
		if err == nil || partial != nil {
			t.Fatalf("pickFiles with missing file = (%#v, %v), want (nil, error)", partial, err)
		}
		if err.Error() != "无法读取所选文件" {
			t.Fatalf("error = %q, want %q", err, "无法读取所选文件")
		}
	})
}

func TestStartDownload(t *testing.T) {
	svc := newPickFilesService(t)

	t.Run("treats the Wails Windows cancel error as cancellation", func(t *testing.T) {
		called := false
		started, err := svc.startDownload("https://example.com/file", func() (string, error) {
			called = true
			return "", errors.New("cancelled by user")
		})
		if err != nil {
			t.Fatalf("startDownload: %v", err)
		}
		if started != (DownloadStart{}) {
			t.Errorf("started = %+v, want zero value", started)
		}
		if !called {
			t.Error("dialog was not called")
		}
	})

	t.Run("empty path is cancellation", func(t *testing.T) {
		started, err := svc.startDownload("https://example.com/file", func() (string, error) {
			return "", nil
		})
		if err != nil || started != (DownloadStart{}) {
			t.Fatalf("startDownload = (%+v, %v), want (zero, nil)", started, err)
		}
	})

	t.Run("wraps other dialog errors", func(t *testing.T) {
		boom := errors.New("dialog exploded")
		started, err := svc.startDownload("https://example.com/file", func() (string, error) {
			return "", boom
		})
		if !errors.Is(err, boom) || started != (DownloadStart{}) {
			t.Fatalf("startDownload = (%+v, %v), want (zero, wrapped error)", started, err)
		}
		if !strings.Contains(err.Error(), "打开保存对话框失败") {
			t.Errorf("error = %q, want dialog failure prefix", err)
		}
	})
}

func TestOpenFileLocation(t *testing.T) {
	svc := &FileService{}
	if err := svc.OpenFileLocation("  "); err == nil || err.Error() != "缺少文件路径" {
		t.Fatalf("OpenFileLocation empty = %v, want 缺少文件路径", err)
	}

	t.Run("opens the file's parent directory", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "downloads")
		var opened string
		err := openFileLocation(filepath.Join(dir, "a.bin"), func(path string) error {
			opened = path
			return nil
		})
		if err != nil {
			t.Fatalf("openFileLocation: %v", err)
		}
		if opened != dir {
			t.Errorf("opened = %q, want %q", opened, dir)
		}
	})

	t.Run("wraps opener errors", func(t *testing.T) {
		boom := errors.New("open failed")
		err := openFileLocation(filepath.Join("tmp", "dir", "a.bin"), func(string) error {
			return boom
		})
		if !errors.Is(err, boom) {
			t.Fatalf("error = %v, want wrapped %v", err, boom)
		}
		if !strings.Contains(err.Error(), "打开文件位置失败") {
			t.Errorf("error = %q, want location failure prefix", err)
		}
	})
}
