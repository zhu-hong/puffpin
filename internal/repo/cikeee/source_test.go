package cikeee

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buffer.Bytes()
}

func testJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 0, G: 255, B: 0, A: 255})
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, img, nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buffer.Bytes()
}

func testGIF(t *testing.T) []byte {
	t.Helper()
	img := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.Black, color.White})
	var buffer bytes.Buffer
	if err := gif.Encode(&buffer, img, nil); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	return buffer.Bytes()
}

func testWebP() []byte {
	// 最小可识别的 WebP 容器：RIFF/WEBP + 一个 VP8X chunk。
	payload := make([]byte, 10)
	chunk := append([]byte("VP8X"), byte(len(payload)), 0, 0, 0)
	data := make([]byte, 0, 12+8+len(payload))
	data = append(data, "RIFF"...)
	data = append(data, 0, 0, 0, 0) // RIFF size，稍后填充
	data = append(data, "WEBP"...)
	data = append(data, chunk...)
	data = append(data, payload...)
	size := uint32(len(data) - 8)
	data[4] = byte(size)
	data[5] = byte(size >> 8)
	data[6] = byte(size >> 16)
	data[7] = byte(size >> 24)
	return data
}

func newTestSource(t *testing.T, handler http.Handler) *Source {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}
	return newSource(server.URL+"/api?app_key=pub_23020990025", parsed.Host, server.Client().Transport)
}

func writeAPIResponse(w http.ResponseWriter, payload map[string]any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = json.NewEncoder(w).Encode(payload)
}

func validPayload(host string) map[string]any {
	return map[string]any{
		"mov_title":  " 阿甘正传 ",
		"mov_text":   " 生活就像一盒巧克力 ",
		"mov_rating": " 9.5 ",
		"mov_year":   1994,
		"mov_area":   " 美国 ",
		"mov_link":   "https://" + host + "/ov/123.html",
		"mov_type":   []string{"剧情", "爱情"},
		"mov_pic":    "https://" + host + "/uploads/cover.png",
	}
}

func TestNewSourceUsesFixedEndpointAndOfficialSite(t *testing.T) {
	source := NewSource()
	if source.apiURL != "https://www.cikeee.com/api?app_key=pub_23020990025" {
		t.Fatalf("apiURL = %q", source.apiURL)
	}
	if source.siteHost != "www.cikeee.cc" || source.apiHost != "www.cikeee.com" {
		t.Fatalf("hosts = site %q api %q", source.siteHost, source.apiHost)
	}
}

func TestSourceFetchParsesMovieAndImage(t *testing.T) {
	pngData := testPNG(t)
	var apiCalls atomic.Int32
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api":
			apiCalls.Add(1)
			if got := r.URL.Query().Get("app_key"); got != "pub_23020990025" {
				t.Errorf("app_key = %q", got)
			}
			if r.Header.Get("User-Agent") == "" {
				t.Error("missing user agent")
			}
			if strings.Contains(r.Header.Get("Accept"), "application/json") {
				if err := json.NewEncoder(w).Encode(string(mustJSON(t, validPayload(r.Host)))); err != nil {
					t.Error(err)
				}
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			writeAPIResponse(w, validPayload(r.Host))
		case "/uploads/cover.png":
			// 故意返回 text/plain，验证按实际内容识别图片。
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write(pngData)
		default:
			http.NotFound(w, r)
		}
	})
	source := newTestSource(t, handler)

	movie, err := source.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if apiCalls.Load() != 1 {
		t.Fatalf("api calls = %d, want 1", apiCalls.Load())
	}
	if movie.Date != "" {
		t.Fatalf("Date = %q, want empty before usecase stamps it", movie.Date)
	}
	parsedAPI, err := url.Parse(source.apiURL)
	if err != nil {
		t.Fatalf("parse api url: %v", err)
	}
	wantLink := "https://" + parsedAPI.Host + "/ov/123.html"
	if movie.Title != "阿甘正传" || movie.Quote != "生活就像一盒巧克力" || movie.Rating != "9.5" ||
		movie.Year != "1994" || movie.Area != "美国" || movie.Link != wantLink {
		t.Fatalf("movie = %+v", movie)
	}
	if len(movie.Genres) != 2 || movie.Genres[0] != "剧情" || movie.Genres[1] != "爱情" {
		t.Fatalf("Genres = %v", movie.Genres)
	}
	mime, data, err := decodeDataURL(movie.ImageURL)
	if err != nil {
		t.Fatalf("decode image data URL: %v", err)
	}
	if mime != "image/png" || !bytes.Equal(data, pngData) {
		t.Fatalf("image = %s, %d bytes, want image/png %d bytes", mime, len(data), len(pngData))
	}
}

func TestValidateImageSupportsSafeFormats(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		mime string
	}{
		{"jpeg", testJPEG(t), "image/jpeg"},
		{"png", testPNG(t), "image/png"},
		{"gif", testGIF(t), "image/gif"},
		{"webp", testWebP(), "image/webp"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mime, err := validateImage(tc.data)
			if err != nil {
				t.Fatalf("validateImage: %v", err)
			}
			if mime != tc.mime {
				t.Fatalf("mime = %q, want %q", mime, tc.mime)
			}
		})
	}
}

func TestSourceFetchImageFailureKeepsMovie(t *testing.T) {
	cases := []struct {
		name      string
		pic       func(host string) string
		imageCode int
		imageBody []byte
	}{
		{"缺少配图", func(string) string { return "" }, 0, nil},
		{"非 HTTPS 配图", func(host string) string { return "http://" + host + "/uploads/cover.png" }, 0, nil},
		{"非官方站配图", func(string) string { return "https://evil.example/uploads/cover.png" }, 0, nil},
		{"非 uploads 路径", func(host string) string { return "https://" + host + "/ov/cover.png" }, 0, nil},
		{"配图 404", func(host string) string { return "https://" + host + "/uploads/cover.png" }, http.StatusNotFound, []byte("not found")},
		{"伪装成图片的 HTML", func(host string) string { return "https://" + host + "/uploads/cover.png" }, http.StatusOK, []byte("<html><script>alert(1)</script></html>")},
		{"SVG 配图", func(host string) string { return "https://" + host + "/uploads/cover.png" }, http.StatusOK, []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`)},
		{"超限配图", func(host string) string { return "https://" + host + "/uploads/cover.png" }, http.StatusOK, bytes.Repeat([]byte("a"), maxImageBytes+1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api":
					payload := validPayload(r.Host)
					payload["mov_pic"] = tc.pic(r.Host)
					writeAPIResponse(w, payload)
				case "/uploads/cover.png":
					if tc.imageCode != 0 {
						w.WriteHeader(tc.imageCode)
					}
					_, _ = w.Write(tc.imageBody)
				default:
					http.NotFound(w, r)
				}
			})
			source := newTestSource(t, handler)
			movie, err := source.Fetch(context.Background())
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			if movie.Title != "阿甘正传" {
				t.Fatalf("movie title = %q", movie.Title)
			}
			if movie.ImageURL != "" {
				t.Fatalf("ImageURL = %q, want empty", movie.ImageURL)
			}
		})
	}
}

func TestSourceImageRedirectPolicy(t *testing.T) {
	pngData := testPNG(t)
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(pngData)
	}))
	defer other.Close()

	cases := []struct {
		name        string
		location    func(host string) string
		wantPicture bool
	}{
		{"同站 HTTPS 重定向", func(host string) string { return "https://" + host + "/uploads/cover.png" }, true},
		{"降级到 HTTP", func(host string) string { return "http://" + host + "/uploads/cover.png" }, false},
		{"跳转到其他站", func(string) string { return other.URL + "/uploads/cover.png" }, false},
		{"重定向循环", func(host string) string { return "https://" + host + "/uploads/redirect.png" }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api":
					payload := validPayload(r.Host)
					payload["mov_pic"] = "https://" + r.Host + "/uploads/redirect.png"
					writeAPIResponse(w, payload)
				case "/uploads/redirect.png":
					http.Redirect(w, r, tc.location(r.Host), http.StatusFound)
				case "/uploads/cover.png":
					w.Write(pngData)
				default:
					http.NotFound(w, r)
				}
			})
			source := newTestSource(t, handler)
			movie, err := source.Fetch(context.Background())
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			if movie.Title != "阿甘正传" {
				t.Fatalf("movie title = %q", movie.Title)
			}
			if tc.wantPicture && movie.ImageURL == "" {
				t.Fatal("expected image data URL")
			}
			if !tc.wantPicture && movie.ImageURL != "" {
				t.Fatalf("ImageURL = %q, want empty", movie.ImageURL)
			}
		})
	}
}

func TestParseMovieValidatesOfficialLinksAndFields(t *testing.T) {
	host := "www.cikeee.cc"
	valid := validPayload(host)
	movie, picture, err := parseMovie(mustJSON(t, valid), host)
	if err != nil {
		t.Fatalf("parseMovie: %v", err)
	}
	if movie.Title != "阿甘正传" || movie.Link != "https://www.cikeee.cc/ov/123.html" {
		t.Fatalf("movie = %+v", movie)
	}
	if picture == nil || picture.String() != "https://www.cikeee.cc/uploads/cover.png" {
		t.Fatalf("picture = %v", picture)
	}

	cases := []struct {
		name    string
		change  func(map[string]any)
		wantErr bool
	}{
		{"缺少片名", func(p map[string]any) { p["mov_title"] = "  " }, true},
		{"详情非 HTTPS", func(p map[string]any) { p["mov_link"] = "http://www.cikeee.cc/ov/1.html" }, true},
		{"详情非官方站", func(p map[string]any) { p["mov_link"] = "https://evil.example/ov/1.html" }, true},
		{"详情路径错误", func(p map[string]any) { p["mov_link"] = "https://www.cikeee.cc/other/1.html" }, true},
		{"详情路径穿越", func(p map[string]any) { p["mov_link"] = "https://www.cikeee.cc/ov/../other/1.html" }, true},
		{"详情带用户信息", func(p map[string]any) { p["mov_link"] = "https://user@www.cikeee.cc/ov/1.html" }, true},
		{"年份非数字", func(p map[string]any) { p["mov_year"] = "1994" }, true},
		{"年份缺失", func(p map[string]any) { delete(p, "mov_year") }, true},
		{"类型非数组", func(p map[string]any) { p["mov_type"] = "剧情" }, true},
		{"配图非官方站仍保留影片", func(p map[string]any) { p["mov_pic"] = "https://evil.example/uploads/a.png" }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payload := validPayload(host)
			tc.change(payload)
			movie, picture, err := parseMovie(mustJSON(t, payload), host)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseMovie succeeded: %+v", movie)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseMovie: %v", err)
			}
			if movie.Title != "阿甘正传" {
				t.Fatalf("movie = %+v", movie)
			}
			if tc.name == "配图非官方站仍保留影片" && picture != nil {
				t.Fatalf("picture = %v, want nil", picture)
			}
		})
	}
}

func TestParseMovieRejectsMalformedJSON(t *testing.T) {
	if _, _, err := parseMovie([]byte("{bad"), "www.cikeee.cc"); err == nil {
		t.Fatal("malformed JSON accepted")
	}
}

func TestParseYearNormalizesNumbers(t *testing.T) {
	cases := map[string]string{
		"1994":   "1994",
		"2024.0": "2024",
	}
	for raw, want := range cases {
		got, err := parseYear(json.Number(raw))
		if err != nil {
			t.Fatalf("parseYear(%q): %v", raw, err)
		}
		if got != want {
			t.Fatalf("parseYear(%q) = %q, want %q", raw, got, want)
		}
	}
	if _, err := parseYear(json.Number("2024.5")); err == nil {
		t.Fatal("fractional year accepted")
	}
}

func TestSourceAPIRedirectPolicyAndErrors(t *testing.T) {
	writeJSON := func(w http.ResponseWriter, r *http.Request) {
		payload := validPayload(r.Host)
		payload["mov_pic"] = ""
		writeAPIResponse(w, payload)
	}

	t.Run("同站 HTTPS 重定向成功", func(t *testing.T) {
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api":
				http.Redirect(w, r, "/api/v2", http.StatusFound)
			case "/api/v2":
				writeJSON(w, r)
			default:
				http.NotFound(w, r)
			}
		})
		source := newTestSource(t, handler)
		movie, err := source.Fetch(context.Background())
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		if movie.Title != "阿甘正传" {
			t.Fatalf("movie = %+v", movie)
		}
	})

	t.Run("重定向到 HTTP 被拒绝", func(t *testing.T) {
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api" {
				http.Redirect(w, r, "http://"+r.Host+"/api/v2", http.StatusFound)
				return
			}
			writeJSON(w, r)
		})
		source := newTestSource(t, handler)
		if _, err := source.Fetch(context.Background()); err == nil {
			t.Fatal("downgrade redirect accepted")
		}
	})

	t.Run("重定向上限", func(t *testing.T) {
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/api", http.StatusFound)
		})
		source := newTestSource(t, handler)
		if _, err := source.Fetch(context.Background()); err == nil {
			t.Fatal("redirect loop accepted")
		}
	})

	t.Run("重定向到其他站被拒绝", func(t *testing.T) {
		other := httptest.NewTLSServer(http.HandlerFunc(writeJSON))
		defer other.Close()
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other.URL+"/api", http.StatusFound)
		})
		source := newTestSource(t, handler)
		if _, err := source.Fetch(context.Background()); err == nil {
			t.Fatal("cross-host redirect accepted")
		}
	})

	t.Run("上游非 200", func(t *testing.T) {
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "boom", http.StatusInternalServerError)
		})
		source := newTestSource(t, handler)
		if _, err := source.Fetch(context.Background()); err == nil {
			t.Fatal("500 accepted")
		}
	})

	t.Run("响应超限", func(t *testing.T) {
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(bytes.Repeat([]byte("a"), maxAPIBodyBytes+1))
		})
		source := newTestSource(t, handler)
		if _, err := source.Fetch(context.Background()); err == nil {
			t.Fatal("oversized API response accepted")
		}
	})

	t.Run("无效 JSON", func(t *testing.T) {
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, "<html>not json</html>")
		})
		source := newTestSource(t, handler)
		if _, err := source.Fetch(context.Background()); err == nil {
			t.Fatal("invalid JSON accepted")
		}
	})
}

func TestSourceFetchImageFormats(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		mime string
	}{
		{"jpeg", testJPEG(t), "image/jpeg"},
		{"gif", testGIF(t), "image/gif"},
		{"webp", testWebP(), "image/webp"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api" {
					payload := validPayload(r.Host)
					payload["mov_pic"] = "https://" + r.Host + "/uploads/cover.img"
					writeAPIResponse(w, payload)
					return
				}
				if r.URL.Path == "/uploads/cover.img" {
					_, _ = w.Write(tc.data)
					return
				}
				http.NotFound(w, r)
			})
			source := newTestSource(t, handler)
			movie, err := source.Fetch(context.Background())
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			mime, data, err := decodeDataURL(movie.ImageURL)
			if err != nil {
				t.Fatalf("decode image: %v", err)
			}
			if mime != tc.mime || !bytes.Equal(data, tc.data) {
				t.Fatalf("image = %s, want %s", mime, tc.mime)
			}
		})
	}
}

func TestValidateImageRejectsUnsafeContent(t *testing.T) {
	cases := [][]byte{
		nil,
		[]byte("plain text"),
		[]byte("<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>"),
		[]byte("<html><body>hi</body></html>"),
		bytes.Repeat([]byte("a"), maxImageBytes+1),
		[]byte("RIFF\x00\x00\x00\x00WEBPxxxx"),
	}
	for i, data := range cases {
		if _, err := validateImage(data); err == nil {
			t.Fatalf("case %d accepted unsafe content", i)
		}
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return data
}
