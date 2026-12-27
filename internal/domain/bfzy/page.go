package bfzy

import (
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var detailPath = regexp.MustCompile(`^/(?:index\.php/)?vod/detail/id/([0-9]+)\.html$`)
var beijing = time.FixedZone("北京时间", 8*3600)

// ResourceID 将主站、镜像及带查询参数的同一详情页归为同一资源。
func ResourceID(raw string) int {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || !IsLineHost(strings.ToLower(u.Host)) {
		return 0
	}
	match := detailPath.FindStringSubmatch(u.Path)
	if match == nil {
		return 0
	}
	id, err := strconv.Atoi(match[1])
	if err != nil {
		return 0
	}
	return id
}

type Episode struct{ Name, URL string }

type Resource struct {
	ID      int    `json:"vod_id"`
	Name    string `json:"vod_name"`
	Cover   string `json:"vod_pic"`
	Time    string `json:"vod_time"`
	Sources string `json:"vod_play_from"`
	PlayURL string `json:"vod_play_url"`
}

func ParseResources(body []byte) ([]Resource, error) {
	var response struct {
		Code int        `json:"code"`
		List []Resource `json:"list"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	if response.Code != 1 || response.List == nil {
		return nil, errors.New("采集接口响应异常")
	}
	return response.List, nil
}

func (r Resource) UpdatedAt() (time.Time, error) {
	return time.ParseInLocation(time.DateTime, r.Time, beijing)
}

func (r Resource) Episodes() ([]Episode, error) {
	groups := strings.Split(r.PlayURL, "$$$")
	for i, source := range strings.Split(r.Sources, "$$$") {
		if source != "bfzym3u8" || i >= len(groups) {
			continue
		}
		var episodes []Episode
		for entry := range strings.SplitSeq(groups[i], "#") {
			name, raw, ok := strings.Cut(entry, "$")
			name, raw = strings.TrimSpace(name), strings.TrimSpace(raw)
			u, err := url.Parse(raw)
			if !ok || name == "" || err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
				continue
			}
			episodes = append(episodes, Episode{Name: name, URL: raw})
		}
		if len(episodes) > 0 {
			return episodes, nil
		}
	}
	return nil, errors.New("缺少有效的 bfzym3u8 播放列表")
}
