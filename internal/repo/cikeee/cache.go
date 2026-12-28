package cikeee

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"local/puffpin/internal/usecase/daily"
)

const (
	cacheVersion    = 1
	metadataName    = "daily.json"
	maxMetadataSize = 1 << 20
)

var (
	_ daily.Cache = (*Cache)(nil)
)

// Cache 将最近一次推荐结果保存为专用目录下的元数据文件和图片文件。
// 元数据通过临时文件、fsync、rename 原子替换；图片按内容哈希命名，先落盘再
// 提交元数据，旧图片在提交后清理。dir 为空时只在内存中缓存。
type Cache struct {
	dir string

	mu  sync.Mutex
	mem *daily.Movie
}

// NewCache 构造缓存。dir 为专用子目录；空串表示仅内存缓存，不写磁盘。
func NewCache(dir string) *Cache {
	return &Cache{dir: dir}
}

type metadata struct {
	Version   int      `json:"version"`
	Date      string   `json:"date"`
	Title     string   `json:"title"`
	Quote     string   `json:"quote"`
	Rating    string   `json:"rating"`
	Year      string   `json:"year"`
	Area      string   `json:"area"`
	Link      string   `json:"link"`
	Genres    []string `json:"genres"`
	ImageFile string   `json:"imageFile,omitempty"`
	ImageMIME string   `json:"imageMime,omitempty"`
}

// Load 读取缓存；没有缓存时返回 ok=false，缓存损坏时返回错误。
func (c *Cache) Load(ctx context.Context) (daily.Movie, bool, error) {
	if err := ctx.Err(); err != nil {
		return daily.Movie{}, false, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dir == "" {
		if c.mem == nil {
			return daily.Movie{}, false, nil
		}
		return cloneMovie(*c.mem), true, nil
	}

	record, ok, err := readMetadata(c.dir)
	if err != nil {
		return daily.Movie{}, false, err
	}
	if !ok {
		return daily.Movie{}, false, nil
	}
	movie := record.movie()
	if record.ImageFile == "" && record.ImageMIME == "" {
		return movie, true, nil
	}
	if record.ImageFile == "" || record.ImageMIME == "" {
		return daily.Movie{}, false, errors.New("每日推荐缓存元数据缺少图片信息")
	}
	if err := validateBaseName(record.ImageFile); err != nil {
		return daily.Movie{}, false, err
	}
	data, err := readBoundedFile(filepath.Join(c.dir, record.ImageFile), maxImageBytes)
	if err != nil {
		return daily.Movie{}, false, fmt.Errorf("读取每日推荐缓存配图: %w", err)
	}
	mime, err := validateImage(data)
	if err != nil {
		return daily.Movie{}, false, fmt.Errorf("校验每日推荐缓存配图: %w", err)
	}
	if mime != record.ImageMIME {
		return daily.Movie{}, false, fmt.Errorf("每日推荐缓存配图类型不一致: 元数据 %s，实际 %s", record.ImageMIME, mime)
	}
	movie.ImageURL = encodeDataURL(mime, data)
	return movie, true, nil
}

// Save 原子保存影片元数据和配图。写入前先校验图片；失败时不会破坏已有缓存。
func (c *Cache) Save(ctx context.Context, movie daily.Movie) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dir == "" {
		stored := cloneMovie(movie)
		c.mem = &stored
		return nil
	}

	var mime string
	var image []byte
	if movie.ImageURL != "" {
		parsedMIME, data, err := decodeDataURL(movie.ImageURL)
		if err != nil {
			return fmt.Errorf("解析每日推荐配图: %w", err)
		}
		mime, image = parsedMIME, data
	}
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return fmt.Errorf("创建每日推荐缓存目录: %w", err)
	}

	old, hasOld, oldErr := readMetadata(c.dir)
	if oldErr != nil {
		// 旧元数据损坏不应阻止新缓存覆盖它。
		hasOld = false
	}

	var imageFile string
	if len(image) > 0 {
		sum := sha256.Sum256(image)
		imageFile = "image-" + hex.EncodeToString(sum[:8]) + imageExt(mime)
		if err := writeFileAtomic(c.dir, imageFile, image, 0o600); err != nil {
			return fmt.Errorf("保存每日推荐配图: %w", err)
		}
	}

	record := metadataOf(movie, imageFile, mime)
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return fmt.Errorf("编码每日推荐缓存: %w", err)
	}
	if err := writeFileAtomic(c.dir, metadataName, data, 0o600); err != nil {
		return fmt.Errorf("保存每日推荐缓存: %w", err)
	}

	if hasOld && old.ImageFile != "" && old.ImageFile != imageFile {
		if err := validateBaseName(old.ImageFile); err == nil {
			if err := os.Remove(filepath.Join(c.dir, old.ImageFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("清理旧每日推荐配图: %w", err)
			}
		}
	}
	return nil
}

func metadataOf(movie daily.Movie, imageFile, imageMIME string) metadata {
	return metadata{
		Version:   cacheVersion,
		Date:      movie.Date,
		Title:     movie.Title,
		Quote:     movie.Quote,
		Rating:    movie.Rating,
		Year:      movie.Year,
		Area:      movie.Area,
		Link:      movie.Link,
		Genres:    slices.Clone(movie.Genres),
		ImageFile: imageFile,
		ImageMIME: imageMIME,
	}
}

func (m metadata) movie() daily.Movie {
	return daily.Movie{
		Date:   m.Date,
		Title:  m.Title,
		Quote:  m.Quote,
		Rating: m.Rating,
		Year:   m.Year,
		Area:   m.Area,
		Link:   m.Link,
		Genres: slices.Clone(m.Genres),
	}
}

func readMetadata(dir string) (metadata, bool, error) {
	data, err := readBoundedFile(filepath.Join(dir, metadataName), maxMetadataSize)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return metadata{}, false, nil
		}
		return metadata{}, false, fmt.Errorf("读取每日推荐缓存: %w", err)
	}
	var record metadata
	if err := json.Unmarshal(data, &record); err != nil {
		return metadata{}, false, fmt.Errorf("解析每日推荐缓存: %w", err)
	}
	if record.Version != cacheVersion {
		return metadata{}, false, fmt.Errorf("不支持的每日推荐缓存版本: %d", record.Version)
	}
	return record, true, nil
}

func readBoundedFile(filePath string, limit int) ([]byte, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, fmt.Errorf("文件超过 %d 字节: %s", limit, filepath.Base(filePath))
	}
	return data, nil
}

func writeFileAtomic(dir, name string, data []byte, perm os.FileMode) error {
	temp, err := os.CreateTemp(dir, "."+name+".*.tmp")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	cleanup := func(cause error) error {
		if removeErr := os.Remove(tempName); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			return errors.Join(cause, fmt.Errorf("删除临时文件: %w", removeErr))
		}
		return cause
	}
	if err := temp.Chmod(perm); err != nil {
		return cleanup(errors.Join(fmt.Errorf("设置文件权限: %w", err), temp.Close()))
	}
	if _, err := temp.Write(data); err != nil {
		return cleanup(errors.Join(fmt.Errorf("写入文件: %w", err), temp.Close()))
	}
	if err := temp.Sync(); err != nil {
		return cleanup(errors.Join(fmt.Errorf("同步文件: %w", err), temp.Close()))
	}
	if err := temp.Close(); err != nil {
		return cleanup(fmt.Errorf("关闭文件: %w", err))
	}
	if err := os.Rename(tempName, filepath.Join(dir, name)); err != nil {
		return cleanup(fmt.Errorf("替换文件: %w", err))
	}
	return nil
}

func validateBaseName(name string) error {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("非法的缓存文件名: %q", name)
	}
	return nil
}

func cloneMovie(movie daily.Movie) daily.Movie {
	movie.Genres = slices.Clone(movie.Genres)
	return movie
}
