package linespeed

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestMeasure(t *testing.T) {
	for _, tc := range []struct {
		samples [3]int
		want    int
	}{
		{[3]int{400, 50, 100}, 100}, {[3]int{0, 50, 100}, 75}, {[3]int{0, 50, 0}, 0},
	} {
		for id := 0; id <= 10; id++ {
			expected := fmt.Sprintf("http://bfzy%d.tv/", id)
			if id == 0 {
				expected = "https://bfzy.tv/"
			}
			calls := 0
			svc := New(func(_ context.Context, url string) (time.Duration, error) {
				if url != expected {
					t.Fatalf("线路 %d: %s", id, url)
				}
				v := tc.samples[calls]
				calls++
				if v == 0 {
					return 0, context.DeadlineExceeded
				}
				return time.Duration(v) * time.Millisecond, nil
			}, nil)
			got, err := svc.Measure(t.Context(), id)
			if calls != 3 || got != time.Duration(tc.want)*time.Millisecond || (err != nil) != (tc.want == 0) {
				t.Fatalf("%v: %v %v", tc.samples, got, err)
			}
		}
	}
}

func TestStopAndInvalidLine(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	svc := New(func(context.Context, string) (time.Duration, error) { calls++; cancel(); return 0, context.Canceled }, nil)
	for _, id := range []int{-1, 11} {
		if _, err := svc.Measure(ctx, id); !errors.Is(err, ErrInvalidLine) {
			t.Fatal(err)
		}
	}
	if _, err := svc.Measure(ctx, 0); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("%d: %v", calls, err)
	}
}
