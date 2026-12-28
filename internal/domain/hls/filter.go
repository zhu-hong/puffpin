package hls

import (
	"net/url"
	"path"
	"slices"
	"strings"
)

// WarningRuleMismatch reports that the ad rule would have removed most of the
// playlist, which means the rule does not fit this source. Nothing is removed
// in that case: a wrong deletion costs more than a missed ad.
const WarningRuleMismatch = "rule_mismatch"

// FilterOptions tunes the ad rule.
type FilterOptions struct {
	// Keywords match segment URIs case-insensitively.
	Keywords []string
}

// Report summarises what Filter did.
type Report struct {
	Segments       int
	Kept           int
	Dropped        int
	SourceDuration float64
	KeptDuration   float64
	Warnings       []string
}

// Filter removes ad segments from a media playlist and reports what it
// removed. A segment is an ad when its directory differs from the playlist's
// own directory, or when its URI contains one of the configured keywords. When
// the rule would drop more than half the playlist it drops nothing and
// appends WarningRuleMismatch instead.
func Filter(m *Media, opts FilterOptions) (*Media, Report) {
	if m == nil {
		return nil, Report{}
	}

	playlistDir := ""
	if m.Base != nil {
		playlistDir = path.Dir(m.Base.Path)
	}
	keywords := make([]string, 0, len(opts.Keywords))
	for _, keyword := range opts.Keywords {
		if keyword = strings.ToLower(strings.TrimSpace(keyword)); keyword != "" {
			keywords = append(keywords, keyword)
		}
	}

	var dropped []bool
	var report Report
	for i, item := range m.Items {
		if item.Segment == nil {
			continue
		}
		report.Segments++
		report.SourceDuration += item.Segment.Duration
		if isAdSegment(item.Segment.URI, playlistDir, keywords) {
			if dropped == nil {
				dropped = make([]bool, len(m.Items))
			}
			dropped[i] = true
			report.Dropped++
		} else {
			report.KeptDuration += item.Segment.Duration
		}
	}
	report.Kept = report.Segments - report.Dropped

	if report.Dropped*2 > report.Segments {
		report.Dropped = 0
		report.Kept = report.Segments
		report.KeptDuration = report.SourceDuration
		report.Warnings = []string{WarningRuleMismatch}
	}

	kept := *m
	if report.Dropped == 0 {
		kept.Items = slices.Clone(m.Items)
		return &kept, report
	}

	// 每段标签只看前后两个片段，避免连续断点反复查找同一个邻居。
	kept.Items = make([]Item, 0, len(m.Items)-report.Dropped)
	start := 0
	previousAd := false
	for i, item := range m.Items {
		if item.Segment == nil {
			continue
		}
		kept.Items = appendTags(kept.Items, m.Items[start:i], previousAd || dropped[i])
		if !dropped[i] {
			kept.Items = append(kept.Items, item)
		}
		start, previousAd = i+1, dropped[i]
	}
	kept.Items = appendTags(kept.Items, m.Items[start:], previousAd)
	return &kept, report
}

func isAdSegment(uri, playlistDir string, keywords []string) bool {
	if len(keywords) > 0 {
		lower := strings.ToLower(uri)
		for _, keyword := range keywords {
			if strings.Contains(lower, keyword) {
				return true
			}
		}
	}
	if playlistDir == "" {
		return false
	}
	parsed, err := url.Parse(uri)
	if err != nil {
		return false
	}
	return path.Dir(parsed.Path) != playlistDir
}

func appendTags(dst, tags []Item, touchesAd bool) []Item {
	for _, tag := range tags {
		if !touchesAd || tag.Tag != "#EXT-X-DISCONTINUITY" {
			dst = append(dst, tag)
		}
	}
	return dst
}
