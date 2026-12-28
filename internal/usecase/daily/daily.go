// Package daily 编排每日推荐：按北京时间跨天更新，同日复用缓存，并发请求合并，
// 更新失败时回退到旧缓存。
package daily

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

// Movie 是每日推荐的影片信息。Date 为北京时间实际推荐日（YYYY-MM-DD），
// ImageURL 为经过校验的安全图片 data URL，配图失败时为空。
type Movie struct {
	Date     string
	Title    string
	Quote    string
	Rating   string
	Year     string
	Area     string
	Link     string
	ImageURL string
	Genres   []string
}

// Source 获取当天的推荐影片，不负责缓存。
type Source interface {
	Fetch(ctx context.Context) (Movie, error)
}

// Cache 持久化最近一次推荐结果，包括影片元数据和图片。
type Cache interface {
	Load(ctx context.Context) (Movie, bool, error)
	Save(ctx context.Context, movie Movie) error
}

// Service 实现每日推荐用例。
type Service struct {
	source Source
	cache  Cache
	now    func() time.Time

	mu       sync.Mutex
	inflight *flight
}

type flight struct {
	date  string
	done  chan struct{}
	movie Movie
	err   error
}

// beijing 是推荐日使用的北京时间时区。用固定偏移，避免依赖系统 tzdata。
var beijing = time.FixedZone("北京时间", 8*60*60)

// New 构造每日推荐服务。
func New(source Source, cache Cache) *Service {
	return &Service{
		source: source,
		cache:  cache,
		now:    time.Now,
	}
}

// Today 返回北京时间当天的推荐影片。同一天的缓存直接复用；跨天后首次访问会
// 拉取新推荐，并发调用共享同一次拉取。拉取或保存失败时回退旧缓存；没有可用
// 缓存时返回错误。
func (s *Service) Today(ctx context.Context) (Movie, error) {
	date := s.today()
	for {
		s.mu.Lock()
		current := s.inflight
		if current != nil && current.date == date {
			s.mu.Unlock()
			select {
			case <-current.done:
				return cloneMovie(current.movie), current.err
			case <-ctx.Done():
				return Movie{}, ctx.Err()
			}
		}
		if current != nil {
			// 跨天边界上已有旧日期的请求在途，等它结束后再按新日期发起。
			done := current.done
			s.mu.Unlock()
			select {
			case <-done:
				continue
			case <-ctx.Done():
				return Movie{}, ctx.Err()
			}
		}
		current = &flight{date: date, done: make(chan struct{})}
		s.inflight = current
		s.mu.Unlock()

		movie, err := s.resolve(ctx, date)

		s.mu.Lock()
		current.movie, current.err = movie, err
		s.inflight = nil
		s.mu.Unlock()
		close(current.done)
		return cloneMovie(movie), err
	}
}

func (s *Service) today() string {
	return s.now().In(beijing).Format("2006-01-02")
}

func (s *Service) resolve(ctx context.Context, date string) (Movie, error) {
	cached, hasCached, cacheErr := s.cache.Load(ctx)
	if cacheErr == nil && hasCached && cached.Date == date {
		return cached, nil
	}

	fresh, fetchErr := s.source.Fetch(ctx)
	var updateErr error
	if fetchErr != nil {
		updateErr = fmt.Errorf("获取每日推荐: %w", fetchErr)
	} else {
		// 推荐日以本次实际返回的北京时间为准，不信任来源自带的日期。
		fresh.Date = date
		if saveErr := s.cache.Save(ctx, fresh); saveErr != nil {
			updateErr = fmt.Errorf("保存每日推荐: %w", saveErr)
		} else {
			return fresh, nil
		}
	}

	if cacheErr != nil {
		updateErr = errors.Join(updateErr, fmt.Errorf("读取每日推荐缓存: %w", cacheErr))
		return Movie{}, updateErr
	}
	if hasCached {
		// 更新失败时返回旧推荐日的内容，保留它自己的实际推荐日。
		return cached, nil
	}
	return Movie{}, updateErr
}

func cloneMovie(movie Movie) Movie {
	movie.Genres = slices.Clone(movie.Genres)
	return movie
}
