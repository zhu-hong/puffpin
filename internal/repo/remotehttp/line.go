package remotehttp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"regexp"
	"sync/atomic"
	"time"

	"local/puffpin/internal/domain/bfzy"
)

var homeTitle = regexp.MustCompile(`(?i)<title[^>]*>[^<]*暴风资源[^<]*</title>`)

type LineProbe struct{ client *http.Client }

func NewLineProbe() *LineProbe {
	client := NewClient(5 * time.Second)
	// 每次都建立新连接，避免后两次采样跳过握手。
	client.Transport = &http.Transport{Proxy: http.ProxyFromEnvironment, DisableKeepAlives: true, ForceAttemptHTTP2: true}
	client.CheckRedirect = checkLineRedirect
	return &LineProbe{client}
}

func checkLineRedirect(req *http.Request, via []*http.Request) error {
	u := req.URL
	if len(via) >= maxRedirects || u.User != nil || !bfzy.IsLineHost(u.Host) || (u.Scheme != "https" && u.Scheme != "http") || (via[len(via)-1].URL.Scheme == "https" && u.Scheme != "https") {
		return bfzy.ErrLineRedirect
	}
	return nil
}

func (p *LineProbe) Measure(ctx context.Context, target string) (time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", userAgent)
	// 重定向也会触发回调，以最终页面的首字节为准。
	var first atomic.Int64
	start := time.Now()
	trace := &httptrace.ClientTrace{GotFirstResponseByte: func() { first.Store(int64(time.Since(start))) }}
	resp, err := p.client.Do(req.WithContext(httptrace.WithClientTrace(ctx, trace)))
	if err != nil {
		return 0, err
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if err := errors.Join(readErr, resp.Body.Close()); err != nil {
		return 0, err
	}
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("%w: HTTP %d", bfzy.ErrLineDenied, resp.StatusCode)
	}
	if !homeTitle.Match(body) {
		return 0, bfzy.ErrLinePage
	}
	return time.Duration(first.Load()), nil
}
