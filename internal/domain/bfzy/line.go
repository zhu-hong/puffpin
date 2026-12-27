package bfzy

import (
	"errors"
	"strconv"
)

var (
	ErrLineRedirect = errors.New("线路跳转异常")
	ErrLinePage     = errors.New("未识别到暴风资源首页")
	ErrLineDenied   = errors.New("访问受限")
)

// LineURL 只返回公告中列出的首页，0 为主站。
func LineURL(id int) string {
	if id == 0 {
		return "https://bfzy.tv/"
	}
	if id < 1 || id > 10 {
		return ""
	}
	return "http://bfzy" + strconv.Itoa(id) + ".tv/"
}

func IsLineHost(host string) bool {
	if host == "bfzy.tv" {
		return true
	}
	for i := 1; i <= 10; i++ {
		if host == "bfzy"+strconv.Itoa(i)+".tv" {
			return true
		}
	}
	return false
}
