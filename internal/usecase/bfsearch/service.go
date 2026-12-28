// Package bfsearch 编排暴风资源关键词搜索：校验输入并查询官方采集接口。
package bfsearch

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

// ErrInvalidQuery 表示关键词为空、超过 100 个字符或页码不在 1/2。
var ErrInvalidQuery = errors.New("invalid search query")

const maxKeywordRunes = 100

// Item 是搜索结果里展示的一条资源摘要。
type Item struct {
	ID       int
	Name     string
	Picture  string
	Year     string
	Area     string
	Category string
	Remarks  string
}

// Page 是一页搜索结果；HasMore 表示官网接口是否还有下一页。
type Page struct {
	Items   []Item
	HasMore bool
}

// Catalog 查询官方采集接口的一页关键词结果。
type Catalog interface {
	Search(ctx context.Context, keyword string, page int) (Page, error)
}

// Service 实现搜索用例。
type Service struct {
	catalog Catalog
}

// New 构建 Service。
func New(catalog Catalog) *Service {
	return &Service{catalog: catalog}
}

// Search 校验关键词与页码后查询一页结果。
func (s *Service) Search(ctx context.Context, keyword string, page int) (Page, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" || utf8.RuneCountInString(keyword) > maxKeywordRunes || (page != 1 && page != 2) {
		return Page{}, ErrInvalidQuery
	}
	return s.catalog.Search(ctx, keyword, page)
}
