package service

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"local/puffpin/internal/platform/openfolder"
	"local/puffpin/internal/usecase/chatfile"
)

// FileService is the Wails boundary for file sharing: native file dialogs and
// the background downloader. None of these methods are exposed over HTTP.
type FileService struct {
	files     *chatfile.Service
	downloads *chatfile.Downloader
	app       *application.App
	cacheDir  string
}

// NewFile builds the Wails file boundary. cacheDir is the persistent upload
// cache root shown in settings and opened by OpenFileCacheDir.
func NewFile(files *chatfile.Service, downloads *chatfile.Downloader, app *application.App, cacheDir string) *FileService {
	return &FileService{files: files, downloads: downloads, app: app, cacheDir: cacheDir}
}

// PickedFile is the metadata of a file chosen in the native dialog.
type PickedFile struct {
	ID   string
	Name string
	Size int64
	Mime string
}

// PickFiles 打开多选对话框并登记所选路径，不复制文件内容。
// 用户取消时返回空列表和 nil 错误。
func (s *FileService) PickFiles() ([]PickedFile, error) {
	return s.pickFiles(func() ([]string, error) {
		return s.app.Dialog.OpenFile().SetTitle("选择文件").PromptForMultipleSelection()
	})
}

// pickFiles 执行对话框并把选择结果登记为 linked 文件。
// dialog 由调用方提供，测试无需打开原生对话框。
func (s *FileService) pickFiles(dialog func() ([]string, error)) ([]PickedFile, error) {
	paths, err := dialog()
	if err != nil {
		if wailsDialogCancelled(err) {
			return []PickedFile{}, nil
		}
		return nil, fmt.Errorf("打开文件对话框失败：%w", err)
	}
	picked := make([]PickedFile, 0, len(paths))
	for _, path := range paths {
		file, err := s.files.RegisterLinked(path)
		if err != nil {
			return nil, fileErrorMessage(err)
		}
		picked = append(picked, PickedFile{
			ID:   file.ID,
			Name: file.Name,
			Size: file.Size,
			Mime: file.Mime,
		})
	}
	return picked, nil
}

// wailsDialogCancelled 判断 Wails 文件对话框返回的错误是否表示用户取消。
// Wails v3.1.0 的 Windows 实现返回内部 cfd.ErrorCancelled（"cancelled by user"），
// macOS 则返回空选择；cfd 是 Wails 内部包，无法 errors.Is，只能按错误文本判断。
func wailsDialogCancelled(err error) bool {
	return err != nil && err.Error() == "cancelled by user"
}

// DownloadStart is returned after the save dialog confirmed a path and the
// download task started. An empty TaskID means the user cancelled.
type DownloadStart struct {
	TaskID string
	Path   string
}

// StartDownload asks for a save path, then starts a background download that
// resumes from an existing .part file. Progress arrives through the
// chat:download Wails event.
func (s *FileService) StartDownload(rawURL, name string) (DownloadStart, error) {
	if err := chatfile.ValidateDownloadURL(rawURL); err != nil {
		return DownloadStart{}, errors.New("文件地址不合法")
	}
	suggested := strings.TrimSpace(filepath.Base(strings.TrimSpace(name)))
	if suggested == "" || suggested == "." || suggested == string(filepath.Separator) {
		suggested = "download"
	}
	return s.startDownload(rawURL, func() (string, error) {
		return s.app.Dialog.SaveFile().SetFilename(suggested).PromptForSingleSelection()
	})
}

// startDownload 确认保存路径后启动后台下载；dialog 由调用方提供，测试无需打开原生对话框。
func (s *FileService) startDownload(rawURL string, dialog func() (string, error)) (DownloadStart, error) {
	path, err := dialog()
	if err != nil {
		if wailsDialogCancelled(err) {
			return DownloadStart{}, nil
		}
		return DownloadStart{}, fmt.Errorf("打开保存对话框失败：%w", err)
	}
	if path == "" {
		return DownloadStart{}, nil
	}
	taskID, err := s.downloads.Start(rawURL, path)
	if err != nil {
		return DownloadStart{}, fileErrorMessage(err)
	}
	return DownloadStart{TaskID: taskID, Path: path}, nil
}

// CancelDownload asks a running background download to stop and discard its
// partial file. It reports whether cancellation was accepted; unknown,
// finished, or already committing task ids are a no-op.
func (s *FileService) CancelDownload(taskID string) bool {
	return s.downloads.Cancel(taskID)
}

// FileCacheInfo reports persistent upload cache usage and its directory.
type FileCacheInfo struct {
	Used int64
	Dir  string
}

// FileCacheInfo returns the bytes kept by the upload cache and the cache
// directory shown in the Wails-only storage settings.
func (s *FileService) FileCacheInfo() FileCacheInfo {
	return FileCacheInfo{Used: s.files.CacheUsage(), Dir: s.cacheDir}
}

// OpenFileCacheDir reveals the upload cache directory in Finder or Explorer.
func (s *FileService) OpenFileCacheDir() error {
	if err := openfolder.Open(s.cacheDir); err != nil {
		return fmt.Errorf("打开缓存文件夹失败：%w", err)
	}
	return nil
}

// OpenFileLocation 打开已保存文件所在目录。
func (s *FileService) OpenFileLocation(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("缺少文件路径")
	}
	return openFileLocation(path, openfolder.Open)
}

// openFileLocation 打开 path 所在目录；open 由调用方提供，测试无需启动文件管理器。
func openFileLocation(path string, open func(string) error) error {
	if err := open(filepath.Dir(path)); err != nil {
		return fmt.Errorf("打开文件位置失败：%w", err)
	}
	return nil
}

// ClearFileCache deletes every cached completed upload. Existing message links
// to those files stop working; the settings UI asks for confirmation first.
func (s *FileService) ClearFileCache() (int64, error) {
	freed, err := s.files.ClearCache()
	if err != nil {
		return 0, fileErrorMessage(err)
	}
	return freed, nil
}

// DownloadEvent is the payload of the chat:download Wails event.
type DownloadEvent struct {
	URL      string `json:"url"`
	TaskID   string `json:"taskId"`
	State    string `json:"state"`
	Received int64  `json:"received"`
	Total    int64  `json:"total"`
	Path     string `json:"path,omitempty"`
	Message  string `json:"message,omitempty"`
}

// NewDownloadEvent converts a usecase snapshot into the event payload.
func NewDownloadEvent(download chatfile.Download) DownloadEvent {
	return DownloadEvent{
		URL:      download.URL,
		TaskID:   download.TaskID,
		State:    string(download.State),
		Received: download.Received,
		Total:    download.Total,
		Path:     download.Path,
		Message:  download.Message,
	}
}

func fileErrorMessage(err error) error {
	switch {
	case errors.Is(err, chatfile.ErrSource):
		return errors.New("无法读取所选文件")
	case errors.Is(err, chatfile.ErrBadRequest):
		return errors.New("文件名不合法")
	case errors.Is(err, chatfile.ErrBadURL):
		return errors.New("文件地址不合法")
	case errors.Is(err, chatfile.ErrPathBusy):
		return errors.New("这个保存位置正在下载，等它结束再试")
	case errors.Is(err, chatfile.ErrCacheBusy):
		return errors.New("还有上传任务在进行，稍后再清空缓存")
	case errors.Is(err, chatfile.ErrStorage):
		return errors.New("文件缓存读写失败")
	default:
		return err
	}
}
