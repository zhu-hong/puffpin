package bfzy_test

import (
	"local/puffpin/internal/domain/bfzy"
	"testing"
	"time"
)

func TestOfficialResource(t *testing.T) {
	rows, err := bfzy.ParseResources([]byte(`{"code":1,"list":[{"vod_id":161114,"vod_time":"2026-12-26 12:38:40","vod_play_from":"other$$$bfzym3u8","vod_play_url":"错$https://wrong.example/$$$坏$javascript:x#第1期$https://video.example/1.m3u8?a=b$c#第2期$https://video.example/2.m3u8"}]}`))
	if err != nil || len(rows) != 1 {
		t.Fatalf("解析失败：%v", err)
	}
	at, err := rows[0].UpdatedAt()
	if err != nil || !at.Equal(time.Date(2026, 12, 26, 4, 38, 40, 0, time.UTC)) {
		t.Fatalf("时间：%v %v", at, err)
	}
	eps, err := rows[0].Episodes()
	if err != nil || len(eps) != 2 || eps[0].URL != "https://video.example/1.m3u8?a=b$c" || eps[1].Name != "第2期" {
		t.Fatalf("分集：%v %v", eps, err)
	}
	for _, r := range []bfzy.Resource{{Sources: "other", PlayURL: "a$https://video.example"}, {Sources: "bfzym3u8", PlayURL: "bad$file:///etc"}} {
		if _, err := r.Episodes(); err == nil {
			t.Fatal("接受了错误线路或地址")
		}
	}
}

func TestResourceID(t *testing.T) {
	for _, s := range []string{"https://bfzy.tv/index.php/vod/detail/id/161114.html", "http://bfzy10.tv/vod/detail/id/161114.html?x=1"} {
		if bfzy.ResourceID(s) != 161114 {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"https://bfzy.tv.evil.test/index.php/vod/detail/id/1.html", "https://bfzy.tv/index.php/vod/detail/id/1,2.html", "https://bfzy.tv/", "https://bfzy11.tv/vod/detail/id/1.html"} {
		if bfzy.ResourceID(s) != 0 {
			t.Fatal(s)
		}
	}
}
