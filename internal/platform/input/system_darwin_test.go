//go:build darwin && cgo

package input

import (
	"testing"
	"time"
)

func TestActiveDisplayRectsCachesForOneSecond(t *testing.T) {
	displayRectCache.mu.Lock()
	displayRectCache.valid = false
	displayRectCache.mu.Unlock()

	first := activeDisplayRects()
	second := activeDisplayRects()
	if len(first) != len(second) {
		t.Fatalf("cached display count = %d, want %d", len(second), len(first))
	}
	if len(first) > 0 && &first[0] != &second[0] {
		t.Fatal("second call did not reuse the cached display rectangles")
	}

	displayRectCache.mu.Lock()
	displayRectCache.at = time.Now().Add(-2 * displayRectCacheTTL)
	displayRectCache.mu.Unlock()
	third := activeDisplayRects()
	if len(first) > 0 && len(third) > 0 && &first[0] == &third[0] {
		t.Fatal("expired display cache was not refreshed")
	}
}
