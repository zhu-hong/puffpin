// Package filedownload implements the chatfile download ports: ranged HTTP
// GET requests and .part files with an atomic final rename.
package filedownload

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"local/puffpin/internal/usecase/chatfile"
)

// Source performs ranged GET requests with a client that has no total
// timeout. Large files may take longer than any fixed deadline.
type Source struct {
	client *http.Client
}

// NewSource builds the download HTTP client. The playlist client's 15-second
// timeout must not be reused here.
func NewSource() *Source {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 30 * time.Second
	transport.IdleConnTimeout = 90 * time.Second
	return &Source{client: &http.Client{Transport: transport}}
}

// Get issues a GET for rawURL, adding a Range header when offset is positive.
func (s *Source) Get(ctx context.Context, rawURL string, offset int64) (chatfile.RemoteFile, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return chatfile.RemoteFile{}, err
	}
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return chatfile.RemoteFile{}, err
	}

	out := chatfile.RemoteFile{
		Status: resp.StatusCode,
		Start:  -1,
		Total:  -1,
		Body:   resp.Body,
	}
	switch resp.StatusCode {
	case http.StatusOK:
		out.Start = 0
		if resp.ContentLength >= 0 {
			out.Total = resp.ContentLength
		}
	case http.StatusPartialContent:
		start, total, err := parseContentRange(resp.Header.Get("Content-Range"))
		if err != nil {
			if closeErr := resp.Body.Close(); closeErr != nil {
				return chatfile.RemoteFile{}, errors.Join(err, closeErr)
			}
			return chatfile.RemoteFile{}, err
		}
		if total < 0 && resp.ContentLength >= 0 && start <= math.MaxInt64-resp.ContentLength {
			total = start + resp.ContentLength
		}
		out.Start = start
		out.Total = total
	case http.StatusRequestedRangeNotSatisfiable:
		_, total, err := parseContentRange(resp.Header.Get("Content-Range"))
		if err != nil {
			if closeErr := resp.Body.Close(); closeErr != nil {
				return chatfile.RemoteFile{}, errors.Join(err, closeErr)
			}
			return chatfile.RemoteFile{}, err
		}
		out.Total = total
	}
	return out, nil
}

// parseContentRange reads "bytes start-end/total" or "bytes */total".
func parseContentRange(value string) (int64, int64, error) {
	rest, ok := strings.CutPrefix(value, "bytes ")
	if !ok {
		return 0, 0, fmt.Errorf("invalid Content-Range %q", value)
	}
	rangePart, totalPart, ok := strings.Cut(rest, "/")
	if !ok {
		return 0, 0, fmt.Errorf("invalid Content-Range %q", value)
	}
	total := int64(-1)
	if totalPart != "*" {
		parsed, err := strconv.ParseInt(totalPart, 10, 64)
		if err != nil || parsed < 0 {
			return 0, 0, fmt.Errorf("invalid Content-Range total %q", value)
		}
		total = parsed
	}
	if rangePart == "*" {
		return -1, total, nil
	}
	startPart, _, ok := strings.Cut(rangePart, "-")
	if !ok {
		return 0, 0, fmt.Errorf("invalid Content-Range %q", value)
	}
	start, err := strconv.ParseInt(startPart, 10, 64)
	if err != nil || start < 0 {
		return 0, 0, fmt.Errorf("invalid Content-Range start %q", value)
	}
	return start, total, nil
}

// Sink writes downloads next to their final path as "<path>.part".
type Sink struct{}

// NewSink builds a Sink.
func NewSink() *Sink {
	return &Sink{}
}

func partPath(savePath string) string {
	return savePath + ".part"
}

func metaPath(savePath string) string {
	return savePath + ".part.meta"
}

// 旧版断点仍按目标路径查找。该位置已被其他来源或无归属的文件占用时，
// 使用同目录的独立断点，原断点之后被移走也不影响续传。
func resolvePart(savePath, rawURL string) (base string, owned bool, err error) {
	key := sha256.Sum256([]byte(filepath.Base(savePath) + "\x00" + rawURL))
	alternate := filepath.Join(filepath.Dir(savePath), fmt.Sprintf(".puffpin-%x", key))
	for _, candidate := range []string{alternate, savePath} {
		meta, err := os.ReadFile(metaPath(candidate))
		if err == nil && string(meta) == rawURL {
			return candidate, true, nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", false, err
		}
		if candidate == alternate {
			continue
		}
		if err == nil {
			break
		}
		if _, err := os.Lstat(partPath(candidate)); errors.Is(err, os.ErrNotExist) {
			return candidate, false, nil
		} else if err != nil {
			return "", false, err
		}
	}
	return alternate, false, nil
}

func (s *Sink) PartSize(savePath, rawURL string) (int64, error) {
	base, owned, err := resolvePart(savePath, rawURL)
	if err != nil || !owned {
		return 0, err
	}
	info, err := os.Stat(partPath(base))
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// DiscardPart 取消时只清理来源匹配的断点。
func (s *Sink) DiscardPart(savePath, rawURL string) error {
	base, owned, err := resolvePart(savePath, rawURL)
	if err != nil || !owned {
		return err
	}
	if err := os.Remove(partPath(base)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Remove(metaPath(base))
}

func (s *Sink) OpenPart(savePath, rawURL string, appendMode bool) (chatfile.PartFile, error) {
	base, owned, err := resolvePart(savePath, rawURL)
	if err != nil {
		return nil, err
	}
	flags := os.O_WRONLY
	if appendMode {
		if !owned {
			return nil, errors.New("续传文件来源不匹配")
		}
		flags |= os.O_APPEND
	} else if owned {
		flags |= os.O_CREATE | os.O_TRUNC
	} else {
		flags |= os.O_CREATE | os.O_EXCL
	}
	file, err := os.OpenFile(partPath(base), flags, 0o644)
	if err != nil {
		return nil, err
	}
	if !owned {
		meta, err := os.OpenFile(metaPath(base), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return nil, errors.Join(err, file.Close(), os.Remove(partPath(base)))
		}
		_, writeErr := meta.WriteString(rawURL)
		if err := errors.Join(writeErr, meta.Close()); err != nil {
			return nil, errors.Join(err, file.Close(), os.Remove(partPath(base)), os.Remove(metaPath(base)))
		}
	}
	return &part{file: file, savePath: savePath, base: base}, nil
}

type part struct {
	file     *os.File
	savePath string
	base     string
}

func (p *part) Write(data []byte) (int, error) {
	return p.file.Write(data)
}

// Close abandons the part file but keeps its bytes so a later download resumes.
func (p *part) Close() error {
	return p.file.Close()
}

// Commit 在同一目录直接替换目标，不预删旧文件。
func (p *part) Commit() error {
	if err := p.file.Sync(); err != nil {
		return errors.Join(err, p.file.Close())
	}
	if err := p.file.Close(); err != nil {
		return err
	}
	if err := os.Rename(partPath(p.base), p.savePath); err != nil {
		return err
	}
	if err := os.Remove(metaPath(p.base)); err != nil && !errors.Is(err, os.ErrNotExist) {
		// 最终文件已经落盘，遗留的元数据不影响内容，只记录。
		slog.Warn("filedownload: remove part metadata", "path", p.savePath, "err", err)
	}
	return nil
}

var (
	_ chatfile.DownloadSource = (*Source)(nil)
	_ chatfile.DownloadSink   = (*Sink)(nil)
	_ chatfile.PartFile       = (*part)(nil)
)
