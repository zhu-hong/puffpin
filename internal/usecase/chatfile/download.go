package chatfile

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// DownloadState is the lifecycle state of one receive task.
type DownloadState string

const (
	DownloadStateDownloading DownloadState = "downloading"
	DownloadStateDone        DownloadState = "done"
	DownloadStateFailed      DownloadState = "failed"
	DownloadStateCancelled   DownloadState = "cancelled"
)

// downloadProgressInterval throttles progress notifications. State changes
// (done and failed) are always emitted.
const downloadProgressInterval = 100 * time.Millisecond

// 只保留当前进程内最近的完成和失败记录，进行中的任务不占名额。
const recentDownloadLimit = 20

// downloadIdleTimeout bounds how long a task can go without receiving a byte.
// A peer that stays connected but stops sending would otherwise block the
// read forever and keep its save path busy until the app restarts.
var downloadIdleTimeout = 60 * time.Second

// Download is a snapshot of one receive task, delivered to the listener.
type Download struct {
	Sequence uint64
	Name     string
	URL      string
	TaskID   string
	State    DownloadState
	Received int64
	Total    int64
	Path     string
	Message  string
}

// RemoteFile is the response head from the download source. Start is the
// first byte offset of a 206 response; Total is -1 when the peer did not say.
type RemoteFile struct {
	Status int
	Start  int64
	Total  int64
	Body   io.ReadCloser
}

// DownloadSource issues ranged GET requests (implemented by repo).
type DownloadSource interface {
	Get(ctx context.Context, rawURL string, offset int64) (RemoteFile, error)
}

// PartFile is an open .part file. Close abandons it (keeping the bytes for a
// later resume); Commit syncs it and moves it to the final path.
type PartFile interface {
	io.Writer
	Close() error
	Commit() error
}

// DownloadSink manages .part files on disk (implemented by repo).
type DownloadSink interface {
	// PartSize returns the size of the .part file only when it belongs to
	// rawURL; a part from another source must not be resumed.
	PartSize(savePath, rawURL string) (int64, error)
	OpenPart(savePath, rawURL string, appendMode bool) (PartFile, error)
	// 只删除属于本次下载来源的断点。
	DiscardPart(savePath, rawURL string) error
}

// downloadTask is one active download; active is keyed by save path so two
// tasks can never write the same .part file.
type downloadTask struct {
	snapshot   Download // 由 Downloader.mu 保护，与路径登记同步更新。
	cancel     context.CancelFunc
	mu         sync.Mutex
	cancelled  bool
	committing bool
	finished   bool
}

// requestCancel accepts cancellation only while the task can still stop
// before its final rename. Once committing starts, the completed file wins.
func (t *downloadTask) requestCancel() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.finished || t.committing {
		return false
	}
	if !t.cancelled {
		t.cancelled = true
		t.cancel()
	}
	return true
}

func (t *downloadTask) beginCommit() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.cancelled || t.finished {
		return false
	}
	t.committing = true
	return true
}

// markFinished closes the cancellation window and reports whether the user
// cancelled before this terminal transition.
func (t *downloadTask) markFinished() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.finished = true
	return t.cancelled
}

// Downloader runs receive tasks in the background and reports their progress.
type Downloader struct {
	source   DownloadSource
	sink     DownloadSink
	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	mu       sync.Mutex
	listener func(Download)
	active   map[string]*downloadTask
	sequence uint64
	recent   []Download
}

// NewDownloader builds a Downloader. Close must be called on shutdown.
func NewDownloader(source DownloadSource, sink DownloadSink) *Downloader {
	ctx, cancel := context.WithCancel(context.Background())
	return &Downloader{
		source: source,
		sink:   sink,
		ctx:    ctx,
		cancel: cancel,
		active: make(map[string]*downloadTask),
	}
}

// SetListener registers the progress callback. Call it before Start.
func (d *Downloader) SetListener(listener func(Download)) {
	d.mu.Lock()
	d.listener = listener
	d.mu.Unlock()
}

// Snapshot 返回同一时刻的任务状态，调用方按 Sequence 合并随后送达的事件。
func (d *Downloader) Snapshot() []Download {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]Download, 0, len(d.active)+len(d.recent))
	for _, task := range d.active {
		out = append(out, task.snapshot)
	}
	return append(out, d.recent...)
}

func (d *Downloader) emit(savePath string, download Download) {
	d.mu.Lock()
	d.sequence++
	download.Sequence = d.sequence
	if download.State == DownloadStateDownloading {
		d.active[savePath].snapshot = download
	} else {
		// 释放路径和记录终态不可分开，否则刷新时可能两个地方都找不到任务。
		delete(d.active, savePath)
		if download.State != DownloadStateCancelled {
			if len(d.recent) == recentDownloadLimit {
				d.recent = slices.Delete(d.recent, 0, 1)
			}
			d.recent = append(d.recent, download)
		}
	}
	listener := d.listener
	d.mu.Unlock()
	if listener != nil {
		listener(download)
	}
}

// ValidateDownloadURL reports whether raw is an absolute http(s) URL.
func ValidateDownloadURL(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ErrBadURL
	}
	return nil
}

// Start validates the URL, creates a task id and begins downloading in the
// background. Progress arrives through the listener.
func (d *Downloader) Start(rawURL, savePath string) (string, error) {
	if err := ValidateDownloadURL(rawURL); err != nil {
		return "", err
	}
	if strings.TrimSpace(savePath) == "" {
		return "", ErrBadRequest
	}
	id, err := newID()
	if err != nil {
		return "", err
	}
	// 同一保存路径同时只能有一个写入者，否则两个任务的 .part 会互相写坏。
	d.mu.Lock()
	if err := d.ctx.Err(); err != nil {
		d.mu.Unlock()
		return "", err
	}
	if _, busy := d.active[savePath]; busy {
		d.mu.Unlock()
		return "", ErrPathBusy
	}
	for _, active := range d.active {
		if active.snapshot.URL == rawURL {
			d.mu.Unlock()
			return "", ErrDownloadBusy
		}
	}
	taskCtx, taskCancel := context.WithCancel(d.ctx)
	// 聊天消息按 URL 共享状态，重试时不重复展示之前的失败记录。
	d.recent = slices.DeleteFunc(d.recent, func(item Download) bool { return item.URL == rawURL })
	d.sequence++
	task := &downloadTask{
		cancel: taskCancel,
		snapshot: Download{
			TaskID: id, URL: rawURL, Name: filepath.Base(savePath),
			Sequence: d.sequence, State: DownloadStateDownloading, Total: -1,
		},
	}
	d.active[savePath] = task
	d.wg.Add(1)
	d.mu.Unlock()
	go func() {
		defer d.wg.Done()
		defer taskCancel()
		d.run(taskCtx, task, rawURL, savePath)
	}()
	return id, nil
}

// Cancel asks the active task with taskID to stop and discard its partial
// file. It reports whether cancellation was accepted; tasks that already
// finished or started committing their final file are left untouched.
func (d *Downloader) Cancel(taskID string) bool {
	if taskID == "" {
		return false
	}
	d.mu.Lock()
	var task *downloadTask
	for _, candidate := range d.active {
		if candidate.snapshot.TaskID == taskID {
			task = candidate
			break
		}
	}
	if task == nil {
		d.mu.Unlock()
		return false
	}
	accepted := task.requestCancel()
	d.mu.Unlock()
	return accepted
}

// Stop 和 Start 共用登记锁。取消后不再有新的 Add，退出时可以安全等待。
func (d *Downloader) Stop() {
	d.mu.Lock()
	d.cancel()
	d.mu.Unlock()
}

// Close 等待已经登记的任务退出，保留可续传的 .part 文件。
func (d *Downloader) Close() {
	d.Stop()
	d.wg.Wait()
}

func (d *Downloader) run(parent context.Context, task *downloadTask, rawURL, savePath string) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	download := task.snapshot
	var lastEmit time.Time
	emit := func(force bool) {
		now := time.Now()
		if !force && now.Sub(lastEmit) < downloadProgressInterval {
			return
		}
		lastEmit = now
		d.emit(savePath, download)
	}
	finishCancelled := func() {
		download.State = DownloadStateCancelled
		download.Message = ""
		download.Path = ""
		if err := d.sink.DiscardPart(savePath, rawURL); err != nil {
			slog.Warn("chatfile download: discard part", "path", savePath, "err", err)
		}
		emit(true)
	}
	cancelPart := func(part PartFile) {
		task.markFinished()
		closePart(part)
		finishCancelled()
	}
	fail := func(message string) {
		if task.markFinished() {
			finishCancelled()
			return
		}
		download.State = DownloadStateFailed
		download.Message = message
		download.Path = ""
		emit(true)
	}

	partSize, err := d.sink.PartSize(savePath, rawURL)
	if err != nil {
		fail("无法读取临时文件：" + err.Error())
		return
	}
	offset := partSize
	var idleExpired atomic.Bool
	watchdog := time.AfterFunc(downloadIdleTimeout, func() {
		idleExpired.Store(true)
		cancel()
	})
	defer watchdog.Stop()
	cancelMessage := func() string {
		if idleExpired.Load() {
			return "下载超时：长时间没有收到数据"
		}
		return "下载已取消"
	}

	var resp RemoteFile
	restarted := false
resolve:
	for {
		if ctx.Err() != nil {
			fail(cancelMessage())
			return
		}
		current, err := d.source.Get(ctx, rawURL, offset)
		if err != nil {
			if ctx.Err() != nil {
				fail(cancelMessage())
				return
			}
			fail("无法连接发送方：" + err.Error())
			return
		}
		switch current.Status {
		case http.StatusOK:
			// The peer ignored Range (or none was sent): rewrite from zero.
			resp = current
			offset = 0
			break resolve
		case http.StatusPartialContent:
			if current.Start != offset || current.Total < 0 {
				closeRemote(current.Body)
				fail("发送方返回的范围不正确")
				return
			}
			resp = current
			break resolve
		case http.StatusRequestedRangeNotSatisfiable:
			closeRemote(current.Body)
			if offset > 0 && current.Total >= 0 && offset == current.Total {
				// Every byte was already in the .part file; finish it.
				download.Received = offset
				download.Total = offset
				part, err := d.sink.OpenPart(savePath, rawURL, true)
				if err != nil {
					fail("无法保存文件：" + err.Error())
					return
				}
				if !task.beginCommit() {
					cancelPart(part)
					return
				}
				if err := part.Commit(); err != nil {
					fail("保存文件失败：" + err.Error())
					return
				}
				download.State = DownloadStateDone
				download.Path = savePath
				task.markFinished()
				emit(true)
				return
			}
			if offset > 0 && !restarted {
				// The stale .part is longer than the remote file: start over.
				offset = 0
				restarted = true
				continue resolve
			}
			fail("下载失败（HTTP 416）")
			return
		default:
			closeRemote(current.Body)
			fail(downloadStatusMessage(current.Status))
			return
		}
	}

	watchdog.Reset(downloadIdleTimeout)
	download.Received = offset
	download.Total = resp.Total
	lastEmit = time.Time{}
	emit(true)

	part, err := d.sink.OpenPart(savePath, rawURL, resp.Status == http.StatusPartialContent)
	if err != nil {
		closeRemote(resp.Body)
		fail("无法写入临时文件：" + err.Error())
		return
	}

	buf := make([]byte, 32*1024)
	var copyErr error
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			watchdog.Reset(downloadIdleTimeout)
			if _, err := part.Write(buf[:n]); err != nil {
				copyErr = fmt.Errorf("写入临时文件失败：%w", err)
				break
			}
			download.Received += int64(n)
			if download.Total >= 0 && download.Received > download.Total {
				copyErr = errors.New("下载内容超出声明大小")
				break
			}
			emit(false)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			if ctx.Err() != nil {
				copyErr = errors.New(cancelMessage())
			} else {
				copyErr = fmt.Errorf("下载中断：%w", readErr)
			}
			break
		}
	}
	closeRemote(resp.Body)
	if copyErr != nil {
		closePart(part)
		fail(copyErr.Error())
		return
	}
	if download.Total >= 0 && download.Received != download.Total {
		closePart(part)
		fail("下载不完整")
		return
	}
	if !task.beginCommit() {
		cancelPart(part)
		return
	}
	if err := part.Commit(); err != nil {
		fail("保存文件失败：" + err.Error())
		return
	}
	download.State = DownloadStateDone
	download.Path = savePath
	download.Message = ""
	task.markFinished()
	emit(true)
}

func downloadStatusMessage(status int) string {
	switch status {
	case http.StatusNotFound:
		return "文件已不存在"
	case http.StatusGone:
		return "发送方文件已失效"
	default:
		return fmt.Sprintf("下载失败（HTTP %d）", status)
	}
}

func closeRemote(body io.ReadCloser) {
	if body == nil {
		return
	}
	if err := body.Close(); err != nil {
		slog.Warn("chatfile download: close response body", "err", err)
	}
}

func closePart(part PartFile) {
	if part == nil {
		return
	}
	if err := part.Close(); err != nil {
		slog.Warn("chatfile download: close part file", "err", err)
	}
}
