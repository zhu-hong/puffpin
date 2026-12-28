package bfsearch_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"local/puffpin/internal/usecase/bfsearch"
)

type fakeCatalog struct {
	calls   int
	keyword string
	page    int
	result  bfsearch.Page
	err     error
}

func (f *fakeCatalog) Search(_ context.Context, keyword string, page int) (bfsearch.Page, error) {
	f.calls++
	f.keyword = keyword
	f.page = page
	if f.err != nil {
		return bfsearch.Page{}, f.err
	}
	return f.result, nil
}

func TestSearchRejectsInvalidQuery(t *testing.T) {
	cases := []struct {
		name    string
		keyword string
		page    int
	}{
		{"empty", "", 1},
		{"blank", " \t\n ", 1},
		{"too many runes", strings.Repeat("中", 101), 1},
		{"page zero", "三体", 0},
		{"page three", "三体", 3},
		{"negative page", "三体", -1},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			catalog := &fakeCatalog{}
			if _, err := bfsearch.New(catalog).Search(context.Background(), tt.keyword, tt.page); !errors.Is(err, bfsearch.ErrInvalidQuery) {
				t.Fatalf("err = %v, want ErrInvalidQuery", err)
			}
			if catalog.calls != 0 {
				t.Fatalf("catalog called %d times", catalog.calls)
			}
		})
	}
}

func TestSearchTrimsKeywordAndPassesPage(t *testing.T) {
	want := bfsearch.Page{
		Items:   []bfsearch.Item{{ID: 1, Name: "三体"}},
		HasMore: true,
	}
	catalog := &fakeCatalog{result: want}

	got, err := bfsearch.New(catalog).Search(context.Background(), "  三体  ", 2)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if catalog.keyword != "三体" || catalog.page != 2 {
		t.Fatalf("catalog got keyword %q page %d", catalog.keyword, catalog.page)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSearchAcceptsMaxKeywordLength(t *testing.T) {
	keyword := strings.Repeat("中", 100)
	catalog := &fakeCatalog{}

	if _, err := bfsearch.New(catalog).Search(context.Background(), keyword, 1); err != nil {
		t.Fatalf("Search: %v", err)
	}
	if catalog.keyword != keyword || catalog.page != 1 {
		t.Fatalf("catalog got keyword %q page %d", catalog.keyword, catalog.page)
	}
}

func TestSearchPropagatesCatalogError(t *testing.T) {
	boom := errors.New("boom")
	_, err := bfsearch.New(&fakeCatalog{err: boom}).Search(context.Background(), "三体", 1)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
}
