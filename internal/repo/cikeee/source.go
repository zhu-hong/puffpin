// Package cikeee 实现每日推荐的抓取源与本地缓存。
package cikeee

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"local/puffpin/internal/usecase/daily"
)

const (
	// apiEndpoint 是固定的每日推荐接口。
	apiEndpoint = "https://www.cikeee.com/api?app_key=pub_23020990025"
	// siteHost 是允许的影片详情页和配图官方站。
	siteHost = "www.cikeee.cc"

	maxRedirects    = 5
	maxAPIBodyBytes = 1 << 20
	userAgent       = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	apiTimeout      = 15 * time.Second
	imageTimeout    = 20 * time.Second
)

var (
	_ daily.Source = (*Source)(nil)
)

// Source 从 cikeee 接口抓取当天推荐并下载校验配图。
type Source struct {
	apiURL      string
	siteHost    string
	apiHost     string
	apiClient   *http.Client
	imageClient *http.Client
}

// NewSource 构造使用固定接口和官方站限制的抓取源。
func NewSource() *Source {
	return newSource(apiEndpoint, siteHost, nil)
}

// newSource 允许测试替换接口地址、允许的官方站和传输层，重定向与安全限制不变。
func newSource(apiURL, allowedSiteHost string, transport http.RoundTripper) *Source {
	if transport == nil {
		transport = http.DefaultTransport
	}
	apiHost := ""
	if parsed, err := url.Parse(apiURL); err == nil {
		apiHost = parsed.Host
	}
	source := &Source{
		apiURL:   apiURL,
		siteHost: allowedSiteHost,
		apiHost:  apiHost,
	}
	source.apiClient = &http.Client{
		Timeout:   apiTimeout,
		Transport: transport,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("重定向次数超过 %d 次", maxRedirects)
			}
			if !strings.EqualFold(request.URL.Scheme, "https") {
				return errors.New("禁止重定向到非 HTTPS 地址")
			}
			if !strings.EqualFold(request.URL.Host, apiHost) && !strings.EqualFold(request.URL.Host, allowedSiteHost) {
				return fmt.Errorf("禁止重定向到未授权域名: %s", request.URL.Host)
			}
			return nil
		},
	}
	source.imageClient = &http.Client{
		Timeout:   imageTimeout,
		Transport: transport,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("重定向次数超过 %d 次", maxRedirects)
			}
			return validateAllowedHost(request.URL, allowedSiteHost)
		},
	}
	return source
}

// Fetch 调用推荐接口并校验字段与地址，再尝试下载配图；配图失败只清空
// ImageURL，不丢弃影片本身。
func (s *Source) Fetch(ctx context.Context) (daily.Movie, error) {
	body, err := s.fetchAPI(ctx)
	if err != nil {
		return daily.Movie{}, err
	}
	movie, picture, err := parseMovie(body, s.siteHost)
	if err != nil {
		return daily.Movie{}, err
	}
	if picture != nil {
		if imageURL, imageErr := s.fetchImage(ctx, picture); imageErr == nil {
			movie.ImageURL = imageURL
		}
	}
	return movie, nil
}

func (s *Source) fetchAPI(ctx context.Context) ([]byte, error) {
	request, err := s.newRequest(ctx, s.apiURL)
	if err != nil {
		return nil, fmt.Errorf("构造推荐请求: %w", err)
	}
	response, err := s.apiClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("请求每日推荐: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("请求每日推荐: 状态码 %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxAPIBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取每日推荐: %w", err)
	}
	if len(body) > maxAPIBodyBytes {
		return nil, fmt.Errorf("读取每日推荐: 响应超过 %d 字节", maxAPIBodyBytes)
	}
	return body, nil
}

func (s *Source) fetchImage(ctx context.Context, picture *url.URL) (string, error) {
	request, err := s.newRequest(ctx, picture.String())
	if err != nil {
		return "", fmt.Errorf("构造配图请求: %w", err)
	}
	response, err := s.imageClient.Do(request)
	if err != nil {
		return "", fmt.Errorf("请求配图: %w", err)
	}
	defer response.Body.Close()
	if response.Request != nil && response.Request.URL != nil {
		if err := validateAllowedHost(response.Request.URL, s.siteHost); err != nil {
			return "", fmt.Errorf("配图地址不受信任: %w", err)
		}
	}
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("请求配图: 状态码 %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxImageBytes+1))
	if err != nil {
		return "", fmt.Errorf("读取配图: %w", err)
	}
	if len(data) > maxImageBytes {
		return "", fmt.Errorf("配图超过 %d 字节", maxImageBytes)
	}
	mime, err := validateImage(data)
	if err != nil {
		return "", fmt.Errorf("校验配图: %w", err)
	}
	return encodeDataURL(mime, data), nil
}

func (s *Source) newRequest(ctx context.Context, rawURL string) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", userAgent)
	// 指定 application/json 会让此刻把整个对象再编码为字符串。
	request.Header.Set("Accept", "*/*")
	request.Header.Set("Referer", "https://"+s.siteHost+"/")
	return request, nil
}

// parseMovie 解析接口 JSON，并校验详情地址与字段类型。返回的配图地址可能为空
// （缺失或不安全），此时只是没有配图，不影响影片。
func parseMovie(body []byte, host string) (daily.Movie, *url.URL, error) {
	var response struct {
		Title  string          `json:"mov_title"`
		Quote  string          `json:"mov_text"`
		Rating string          `json:"mov_rating"`
		Year   json.RawMessage `json:"mov_year"`
		Area   string          `json:"mov_area"`
		Link   string          `json:"mov_link"`
		Genres []string        `json:"mov_type"`
		Pic    string          `json:"mov_pic"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return daily.Movie{}, nil, fmt.Errorf("解析每日推荐: %w", err)
	}
	title := strings.TrimSpace(response.Title)
	if title == "" {
		return daily.Movie{}, nil, errors.New("每日推荐缺少片名")
	}
	link, err := validateOfficialURL(strings.TrimSpace(response.Link), host, "/ov/")
	if err != nil {
		return daily.Movie{}, nil, fmt.Errorf("影片详情地址不受信任: %w", err)
	}
	year, err := parseYearField(response.Year)
	if err != nil {
		return daily.Movie{}, nil, err
	}
	genres := make([]string, len(response.Genres))
	copy(genres, response.Genres)
	movie := daily.Movie{
		Title:  title,
		Quote:  strings.TrimSpace(response.Quote),
		Rating: strings.TrimSpace(response.Rating),
		Year:   year,
		Area:   strings.TrimSpace(response.Area),
		Link:   link.String(),
		Genres: genres,
	}
	var picture *url.URL
	if rawPic := strings.TrimSpace(response.Pic); rawPic != "" {
		if parsed, err := validateOfficialURL(rawPic, host, "/uploads/"); err == nil {
			picture = parsed
		}
	}
	return movie, picture, nil
}

func parseYearField(raw json.RawMessage) (string, error) {
	text := strings.TrimSpace(string(raw))
	if text == "" || text == "null" {
		return "", errors.New("每日推荐缺少上映年份")
	}
	if text[0] == '"' {
		return "", fmt.Errorf("影片年份必须是数字: %s", text)
	}
	return parseYear(json.Number(text))
}

func parseYear(year json.Number) (string, error) {
	text := strings.TrimSpace(year.String())
	if text == "" {
		return "", errors.New("每日推荐缺少上映年份")
	}
	if value, err := strconv.ParseInt(text, 10, 64); err == nil {
		return strconv.FormatInt(value, 10), nil
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value != math.Trunc(value) {
		return "", fmt.Errorf("影片年份格式不正确: %q", text)
	}
	return strconv.FormatInt(int64(value), 10), nil
}

// validateOfficialURL 限制地址必须是指定官方站的 HTTPS 地址，且位于给定路径前缀下。
func validateOfficialURL(raw, host, prefix string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if err := validateAllowedHost(parsed, host); err != nil {
		return nil, err
	}
	if strings.Contains(parsed.Path, `\`) {
		return nil, fmt.Errorf("路径包含非法字符: %s", parsed.Path)
	}
	cleaned := path.Clean(parsed.Path)
	if !strings.HasPrefix(cleaned, prefix) || len(cleaned) <= len(prefix) {
		return nil, fmt.Errorf("路径不在 %s 下: %s", prefix, parsed.Path)
	}
	return parsed, nil
}

func validateAllowedHost(parsed *url.URL, host string) error {
	if parsed == nil {
		return errors.New("地址为空")
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return errors.New("必须使用 HTTPS")
	}
	if parsed.User != nil {
		return errors.New("地址不能包含用户信息")
	}
	if !strings.EqualFold(parsed.Host, host) {
		return fmt.Errorf("域名不受信任: %s", parsed.Host)
	}
	return nil
}
