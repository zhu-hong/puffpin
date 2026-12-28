// Package filedialog 统一桌面文件对话框。取消返回空选择，其他错误保留原始原因。
package filedialog

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Wails v3.1.0 在 macOS 返回空选择，在 Windows 返回内部包 cfd 的错误，无法直接引用该值。
func cancelled(err error) bool {
	// 只沿单一错误链解包，不能把同时包含读写失败的组合错误当作取消。
	for err != nil {
		if _, joined := err.(interface{ Unwrap() []error }); joined {
			return false
		}
		cause := errors.Unwrap(err)
		if cause == nil {
			return err.Error() == "cancelled by user"
		}
		err = cause
	}
	return false
}

func Pick(prompt func() ([]string, error)) ([]string, error) {
	paths, err := prompt()
	if cancelled(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("打开文件对话框失败：%w", err)
	}
	return paths, nil
}

func Save(prompt func() (string, error)) (string, error) {
	path, err := prompt()
	if cancelled(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("打开保存对话框失败：%w", err)
	}
	return path, nil
}

type Dialogs struct {
	app *application.App
}

func New(app *application.App) *Dialogs {
	return &Dialogs{app: app}
}

func (d *Dialogs) OpenFiles() ([]string, error) {
	return d.app.Dialog.OpenFile().SetTitle("选择文件").PromptForMultipleSelection()
}

func (d *Dialogs) Download(name string) (string, error) {
	return d.app.Dialog.SaveFile().SetFilename(name).PromptForSingleSelection()
}

func (d *Dialogs) Playlist(name string) (string, error) {
	return d.app.Dialog.SaveFile().SetFilename(name).
		AddFilter("M3U 播放列表", "*.m3u").PromptForSingleSelection()
}

func SavePlaylist(prompt func() (string, error), content []byte) error {
	path, err := Save(prompt)
	if err != nil || path == "" {
		return err
	}
	if err := writePlaylist(path, content); err != nil {
		return fmt.Errorf("保存订阅文件失败：%w", err)
	}
	return nil
}

// 先写同目录临时文件，失败时只清理临时文件，不截断用户已有的订阅。
func writePlaylist(path string, content []byte) (err error) {
	file, err := os.CreateTemp(filepath.Dir(path), ".puffpin-*.m3u")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			if removeErr := os.Remove(file.Name()); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
				err = errors.Join(err, removeErr)
			}
		}
	}()
	if _, err := file.Write(content); err != nil {
		return errors.Join(err, file.Close())
	}
	if err := file.Sync(); err != nil {
		return errors.Join(err, file.Close())
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
