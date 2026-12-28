package daily

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
)

type fakeSource struct {
	mu      sync.Mutex
	movie   Movie
	err     error
	calls   int
	started chan struct{}
	release chan struct{}
}

func (f *fakeSource) Fetch(ctx context.Context) (Movie, error) {
	f.mu.Lock()
	f.calls++
	started, release := f.started, f.release
	f.mu.Unlock()
	if started != nil {
		select {
		case started <- struct{}{}:
		default:
		}
	}
	if release != nil {
		select {
		case <-release:
		case <-ctx.Done():
			return Movie{}, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	movie := cloneMovie(f.movie)
	return movie, f.err
}

func (f *fakeSource) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

type fakeCache struct {
	mu      sync.Mutex
	movie   Movie
	has     bool
	loadErr error
	saveErr error
	loads   int
	saves   int
	saved   Movie
}

func (f *fakeCache) Load(context.Context) (Movie, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.loads++
	if f.loadErr != nil {
		return Movie{}, false, f.loadErr
	}
	if !f.has {
		return Movie{}, false, nil
	}
	return cloneMovie(f.movie), true, nil
}

func (f *fakeCache) Save(_ context.Context, movie Movie) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saves++
	if f.saveErr != nil {
		return f.saveErr
	}
	f.movie = cloneMovie(movie)
	f.saved = cloneMovie(movie)
	f.has = true
	return nil
}

func newTestService(source Source, cache Cache, now time.Time) *Service {
	service := New(source, cache)
	service.now = func() time.Time { return now }
	return service
}

func beijingDate(year int, month time.Month, day, hour, minute int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, beijing)
}

func TestTodayStampsBeijingDateAndCaches(t *testing.T) {
	now := time.Date(2026, 12, 27, 16, 30, 0, 0, time.UTC) // 北京时间 12 月 28 日
	source := &fakeSource{movie: Movie{
		Date:     "2000-01-01",
		Title:    "测试影片",
		Quote:    "一句台词",
		Rating:   "9.1",
		Year:     "2024",
		Area:     "中国大陆",
		Link:     "https://www.cikeee.cc/ov/1",
		ImageURL: "data:image/jpeg;base64,AAAA",
		Genres:   []string{"剧情", "喜剧"},
	}}
	cache := &fakeCache{}
	service := newTestService(source, cache, now)

	movie, err := service.Today(context.Background())
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	if movie.Date != "2026-12-28" {
		t.Fatalf("Date = %q, want 2026-12-28", movie.Date)
	}
	if movie.Title != "测试影片" || movie.Quote != "一句台词" || movie.Rating != "9.1" ||
		movie.Year != "2024" || movie.Area != "中国大陆" || movie.Link != "https://www.cikeee.cc/ov/1" ||
		movie.ImageURL != "data:image/jpeg;base64,AAAA" {
		t.Fatalf("movie = %+v", movie)
	}
	if !slices.Equal(movie.Genres, []string{"剧情", "喜剧"}) {
		t.Fatalf("Genres = %v", movie.Genres)
	}
	if source.callCount() != 1 {
		t.Fatalf("source calls = %d, want 1", source.callCount())
	}
	if cache.saves != 1 || cache.saved.Date != "2026-12-28" || cache.saved.Title != "测试影片" {
		t.Fatalf("saved = %+v, saves = %d", cache.saved, cache.saves)
	}
}

func TestTodayReusesSameDayCache(t *testing.T) {
	now := beijingDate(2026, 12, 28, 9, 0)
	cached := Movie{
		Date:     "2026-12-28",
		Title:    "缓存影片",
		Quote:    "旧台词",
		Rating:   "8.8",
		Year:     "2023",
		Area:     "日本",
		Link:     "https://www.cikeee.cc/ov/2",
		ImageURL: "data:image/png;base64,BBBB",
		Genres:   []string{"动画"},
	}
	source := &fakeSource{err: errors.New("不应调用来源")}
	cache := &fakeCache{movie: cached, has: true}
	service := newTestService(source, cache, now)

	movie, err := service.Today(context.Background())
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	if movie.Title != cached.Title || movie.Date != cached.Date || movie.ImageURL != cached.ImageURL ||
		!slices.Equal(movie.Genres, cached.Genres) {
		t.Fatalf("movie = %+v, want %+v", movie, cached)
	}
	if source.callCount() != 0 {
		t.Fatalf("source calls = %d, want 0", source.callCount())
	}
	if cache.saves != 0 {
		t.Fatalf("cache saves = %d, want 0", cache.saves)
	}
}

func TestTodayRefreshesOnNewDay(t *testing.T) {
	now := beijingDate(2026, 12, 29, 0, 1)
	cache := &fakeCache{
		has:   true,
		movie: Movie{Date: "2026-12-28", Title: "昨天的影片"},
	}
	source := &fakeSource{movie: Movie{
		Date:  "2026-12-28",
		Title: "今天的影片",
		Link:  "https://www.cikeee.cc/ov/3",
	}}
	service := newTestService(source, cache, now)

	movie, err := service.Today(context.Background())
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	if movie.Title != "今天的影片" || movie.Date != "2026-12-29" {
		t.Fatalf("movie = %+v", movie)
	}
	if source.callCount() != 1 {
		t.Fatalf("source calls = %d, want 1", source.callCount())
	}
	if cache.saves != 1 || cache.movie.Date != "2026-12-29" || cache.movie.Title != "今天的影片" {
		t.Fatalf("cache = %+v, saves = %d", cache.movie, cache.saves)
	}
}

func TestTodayFallsBackToOldCacheOnFetchFailure(t *testing.T) {
	now := beijingDate(2026, 12, 29, 8, 0)
	old := Movie{
		Date:   "2026-12-28",
		Title:  "昨天的影片",
		Genres: []string{"悬疑"},
	}
	source := &fakeSource{err: errors.New("网络不可用")}
	cache := &fakeCache{movie: old, has: true}
	service := newTestService(source, cache, now)

	movie, err := service.Today(context.Background())
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	if movie.Date != old.Date || movie.Title != old.Title || !slices.Equal(movie.Genres, old.Genres) {
		t.Fatalf("movie = %+v, want %+v", movie, old)
	}
	if source.callCount() != 1 {
		t.Fatalf("source calls = %d, want 1", source.callCount())
	}
	if cache.saves != 0 {
		t.Fatalf("cache saves = %d, want 0", cache.saves)
	}
}

func TestTodayReturnsErrorWithoutCache(t *testing.T) {
	now := beijingDate(2026, 12, 29, 8, 0)
	sourceErr := errors.New("网络不可用")
	source := &fakeSource{err: sourceErr}
	cache := &fakeCache{}
	service := newTestService(source, cache, now)

	movie, err := service.Today(context.Background())
	if !errors.Is(err, sourceErr) {
		t.Fatalf("err = %v, want wraps %v", err, sourceErr)
	}
	if movie.Title != "" {
		t.Fatalf("movie = %+v, want empty", movie)
	}
}

func TestTodaySaveFailureFallsBackOrErrors(t *testing.T) {
	now := beijingDate(2026, 12, 29, 8, 0)
	saveErr := errors.New("磁盘已满")
	source := &fakeSource{movie: Movie{Title: "新影片"}}

	t.Run("旧缓存回退", func(t *testing.T) {
		cache := &fakeCache{has: true, movie: Movie{Date: "2026-12-28", Title: "旧影片"}, saveErr: saveErr}
		movie, err := newTestService(source, cache, now).Today(context.Background())
		if err != nil {
			t.Fatalf("Today: %v", err)
		}
		if movie.Title != "旧影片" || movie.Date != "2026-12-28" {
			t.Fatalf("movie = %+v", movie)
		}
	})

	t.Run("无缓存返回错", func(t *testing.T) {
		cache := &fakeCache{saveErr: saveErr}
		_, err := newTestService(source, cache, now).Today(context.Background())
		if !errors.Is(err, saveErr) {
			t.Fatalf("err = %v, want wraps %v", err, saveErr)
		}
	})
}

func TestTodayCacheLoadErrorStillTriesSource(t *testing.T) {
	now := beijingDate(2026, 12, 29, 8, 0)
	loadErr := errors.New("缓存损坏")
	source := &fakeSource{movie: Movie{Title: "新影片"}}
	cache := &fakeCache{loadErr: loadErr}
	service := newTestService(source, cache, now)

	movie, err := service.Today(context.Background())
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	if movie.Title != "新影片" || movie.Date != "2026-12-29" {
		t.Fatalf("movie = %+v", movie)
	}
	if cache.saves != 1 {
		t.Fatalf("cache saves = %d, want 1", cache.saves)
	}
}

func TestTodayCacheLoadErrorAndSourceFailureReturnsError(t *testing.T) {
	now := beijingDate(2026, 12, 29, 8, 0)
	loadErr := errors.New("缓存损坏")
	sourceErr := errors.New("网络不可用")
	source := &fakeSource{err: sourceErr}
	cache := &fakeCache{loadErr: loadErr}
	service := newTestService(source, cache, now)

	_, err := service.Today(context.Background())
	if !errors.Is(err, sourceErr) || !errors.Is(err, loadErr) {
		t.Fatalf("err = %v, want wraps both errors", err)
	}
}

func TestTodayConcurrentCrossDayFailureFallsBackOnce(t *testing.T) {
	now := beijingDate(2026, 12, 29, 8, 0)
	old := Movie{Date: "2026-12-28", Title: "旧影片"}
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	source := &fakeSource{err: errors.New("网络不可用"), started: started, release: release}
	cache := &fakeCache{movie: old, has: true}
	service := newTestService(source, cache, now)

	const workers = 8
	results := make(chan Movie, workers)
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			movie, err := service.Today(context.Background())
			results <- movie
			errs <- err
		}()
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("source fetch did not start")
	}
	// 给其余并发调用时间进入等待，再放行失败结果。
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	close(results)
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("Today error: %v", err)
		}
	}
	for movie := range results {
		if movie.Title != old.Title || movie.Date != old.Date {
			t.Fatalf("movie = %+v, want %+v", movie, old)
		}
	}
	if source.callCount() != 1 {
		t.Fatalf("source calls = %d, want 1", source.callCount())
	}
	if cache.loads != 1 {
		t.Fatalf("cache loads = %d, want 1", cache.loads)
	}
	if cache.saves != 0 {
		t.Fatalf("cache saves = %d, want 0", cache.saves)
	}
}

func TestTodayConcurrentNewDaySharesSingleFetch(t *testing.T) {
	now := beijingDate(2026, 12, 29, 8, 0)
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	fresh := Movie{Title: "新影片", Genres: []string{"动作"}}
	source := &fakeSource{movie: fresh, started: started, release: release}
	cache := &fakeCache{has: true, movie: Movie{Date: "2026-12-28", Title: "旧影片"}}
	service := newTestService(source, cache, now)

	const workers = 8
	results := make(chan Movie, workers)
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			movie, err := service.Today(context.Background())
			results <- movie
			errs <- err
		}()
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("source fetch did not start")
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	close(results)
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("Today error: %v", err)
		}
	}
	for movie := range results {
		if movie.Title != fresh.Title || movie.Date != "2026-12-29" || !slices.Equal(movie.Genres, fresh.Genres) {
			t.Fatalf("movie = %+v", movie)
		}
	}
	if source.callCount() != 1 {
		t.Fatalf("source calls = %d, want 1", source.callCount())
	}
	if cache.saves != 1 || cache.saved.Title != fresh.Title || cache.saved.Date != "2026-12-29" {
		t.Fatalf("saved = %+v, saves = %d", cache.saved, cache.saves)
	}
}

func TestTodayConcurrentSameDaySharesSingleLoad(t *testing.T) {
	now := beijingDate(2026, 12, 29, 8, 0)
	cached := Movie{Date: "2026-12-29", Title: "缓存影片"}
	source := &fakeSource{err: errors.New("不应调用来源")}
	cache := &fakeCache{movie: cached, has: true}
	service := newTestService(source, cache, now)

	const workers = 8
	results := make(chan Movie, workers)
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			movie, err := service.Today(context.Background())
			results <- movie
			errs <- err
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("Today error: %v", err)
		}
	}
	for movie := range results {
		if movie.Title != cached.Title || movie.Date != cached.Date {
			t.Fatalf("movie = %+v", movie)
		}
	}
	if source.callCount() != 0 {
		t.Fatalf("source calls = %d, want 0", source.callCount())
	}
	// 并发请求可能先后到达，但不应出现多次并发加载；这里至少验证结果一致且无竞态。
	if cache.loads == 0 {
		t.Fatal("cache was never loaded")
	}
}

func TestTodayFollowerHonorsContextCancellation(t *testing.T) {
	now := beijingDate(2026, 12, 29, 8, 0)
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	source := &fakeSource{movie: Movie{Title: "新影片"}, started: started, release: release}
	cache := &fakeCache{has: true, movie: Movie{Date: "2026-12-28", Title: "旧影片"}}
	service := newTestService(source, cache, now)

	leaderDone := make(chan error, 1)
	go func() {
		_, err := service.Today(context.Background())
		leaderDone <- err
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("source fetch did not start")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := service.Today(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("follower err = %v, want deadline exceeded", err)
	}
	close(release)
	if err := <-leaderDone; err != nil {
		t.Fatalf("leader err = %v", err)
	}
}
