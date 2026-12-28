package hls

import (
	"math"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestFilterConsecutiveDiscontinuities(t *testing.T) {
	const marker = "#EXT-X-DISCONTINUITY\n"
	const clip = "#EXTINF:1,\nclip.ts\n"
	const ad = "#EXTINF:1,\nadjump.ts\n"
	const tag = "#EXT-X-VERSION:3\n"
	raw := "#EXTM3U\n" + marker + ad + marker + tag + marker + clip + marker + marker + clip + marker + ad + marker
	m, err := ParseMedia(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, report := Filter(m, FilterOptions{Keywords: []string{"adjump"}})
	want := "#EXTM3U\n" + tag + clip + marker + marker + clip
	if report.Dropped != 2 || got.String() != want {
		t.Fatalf("过滤结果：%+v\n%s", report, got)
	}
	clean, _ := Filter(m, FilterOptions{})
	clean.Items[0].Tag = "修改副本"
	if m.String() != raw {
		t.Fatal("过滤结果与输入共用了标签切片")
	}
}

func TestFilterRealPlaylist(t *testing.T) {
	raw, err := os.ReadFile("testdata/real_playlist.m3u8")
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	base, _ := url.Parse("https://v.fengbao14.com/video/JOJOdeqimiaomaoxianbiaomayelang/d097a2328f0a/index.m3u8")
	m, err := ParseMedia(string(raw), base)
	if err != nil {
		t.Fatalf("ParseMedia: %v", err)
	}
	out, rep := Filter(m, FilterOptions{Keywords: []string{"adjump"}})
	if rep.Segments != 485 || rep.Kept != 476 || rep.Dropped != 9 {
		t.Fatalf("report = %+v, want 485/476/9", rep)
	}
	if math.Abs(rep.SourceDuration-1452.68) > 0.05 || math.Abs(rep.KeptDuration-1426.92) > 0.05 {
		t.Fatalf("durations = %v/%v", rep.SourceDuration, rep.KeptDuration)
	}
	for _, it := range out.Items {
		if it.Segment != nil && strings.Contains(it.Segment.URI, "/adjump/") {
			t.Fatalf("ad segment survived: %s", it.Segment.URI)
		}
	}
	if strings.Count(out.String(), "#EXT-X-DISCONTINUITY") != 0 {
		t.Fatalf("orphan discontinuity left:\n%s", out.String())
	}
}

func TestFilterKeepsEverythingWhenMostSegmentsLookLikeAds(t *testing.T) {
	base, _ := url.Parse("https://example.com/a/index.m3u8")
	m, _ := ParseMedia("#EXTM3U\n#EXTINF:1,\n/cdn/0.ts\n#EXTINF:1,\n/cdn/1.ts\n#EXTINF:1,\n/cdn/2.ts\n#EXT-X-ENDLIST", base)
	out, rep := Filter(m, FilterOptions{Keywords: []string{"adjump"}})
	if rep.Dropped != 0 || len(rep.Warnings) != 1 || rep.Warnings[0] != WarningRuleMismatch {
		t.Fatalf("report = %+v, want nothing dropped with warning", rep)
	}
	if len(out.Items) != len(m.Items) {
		t.Fatalf("playlist changed: %d items, want %d", len(out.Items), len(m.Items))
	}
}

// A discontinuity that separates two real segments must survive: it marks a
// genuine encoding change, not the boundary of an ad block.
func TestFilterKeepsDiscontinuityBetweenKeptSegments(t *testing.T) {
	base, _ := url.Parse("https://example.com/a/index.m3u8")
	m, _ := ParseMedia("#EXTM3U\n#EXTINF:1,\n0000000.ts\n#EXT-X-DISCONTINUITY\n#EXTINF:1,\n0000001.ts\n#EXT-X-ENDLIST", base)
	out, rep := Filter(m, FilterOptions{Keywords: []string{"adjump"}})
	if rep.Dropped != 0 {
		t.Fatalf("dropped = %d, want 0", rep.Dropped)
	}
	if strings.Count(out.String(), "#EXT-X-DISCONTINUITY") != 1 {
		t.Fatalf("discontinuity lost:\n%s", out.String())
	}
}

// A keyword hit inside the playlist's own directory still counts as an ad.
func TestFilterDropsKeywordInsidePlaylistDirectory(t *testing.T) {
	base, _ := url.Parse("https://example.com/a/index.m3u8")
	m, _ := ParseMedia("#EXTM3U\n#EXTINF:1,\n0000000.ts\n#EXTINF:1,\nadjump-1.ts\n#EXTINF:1,\n0000001.ts\n#EXT-X-ENDLIST", base)
	_, rep := Filter(m, FilterOptions{Keywords: []string{"ADJUMP"}})
	if rep.Dropped != 1 || rep.Kept != 2 {
		t.Fatalf("report = %+v, want 1 dropped", rep)
	}
}
