package server

import (
	"crypto/tls"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

type recordingIssuer struct {
	mu    sync.Mutex
	calls int
	hosts [][]string
	err   error
}

func (i *recordingIssuer) ServerCertificate(hosts []string) (tls.Certificate, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.calls++
	i.hosts = append(i.hosts, append([]string(nil), hosts...))
	if i.err != nil {
		return tls.Certificate{}, i.err
	}
	return tls.Certificate{Certificate: [][]byte{[]byte(strings.Join(hosts, ","))}}, nil
}

func (i *recordingIssuer) callCount() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.calls
}

func TestRotatingCertificateReusesThenReissuesOnHostChange(t *testing.T) {
	issuer := &recordingIssuer{}
	hosts := []string{"127.0.0.1", "localhost"}
	rotating, err := NewRotatingCertificate(issuer, func() []string { return hosts })
	if err != nil {
		t.Fatalf("NewRotatingCertificate: %v", err)
	}
	first, err := rotating.GetCertificate(nil)
	if err != nil {
		t.Fatalf("GetCertificate: %v", err)
	}
	if issuer.callCount() != 1 {
		t.Fatalf("issuer calls = %d, want 1 after construction", issuer.callCount())
	}
	again, err := rotating.GetCertificate(nil)
	if err != nil {
		t.Fatalf("GetCertificate again: %v", err)
	}
	if again != first || issuer.callCount() != 1 {
		t.Fatalf("unchanged hosts within the interval reissued the certificate")
	}

	hosts = []string{"127.0.0.1", "localhost", "192.168.1.9"}
	now := rotating.now()
	rotating.now = func() time.Time { return now.Add(certificateRecheckInterval) }
	changed, err := rotating.GetCertificate(nil)
	if err != nil {
		t.Fatalf("GetCertificate after host change: %v", err)
	}
	if string(changed.Certificate[0]) != "127.0.0.1,localhost,192.168.1.9" {
		t.Fatalf("certificate hosts = %q", changed.Certificate[0])
	}
	if issuer.callCount() != 2 {
		t.Fatalf("issuer calls = %d, want 2 after host change", issuer.callCount())
	}
}

func TestRotatingCertificateSkipsHostLookupWithinInterval(t *testing.T) {
	issuer := &recordingIssuer{}
	hostCalls := 0
	rotating, err := NewRotatingCertificate(issuer, func() []string {
		hostCalls++
		return []string{"127.0.0.1"}
	})
	if err != nil {
		t.Fatalf("NewRotatingCertificate: %v", err)
	}
	for i := 0; i < 3; i++ {
		if _, err := rotating.GetCertificate(nil); err != nil {
			t.Fatalf("GetCertificate: %v", err)
		}
	}
	if hostCalls != 1 {
		t.Fatalf("hosts called %d times within the recheck interval, want 1", hostCalls)
	}
	if issuer.callCount() != 1 {
		t.Fatalf("issuer calls = %d, want 1 within the recheck interval", issuer.callCount())
	}
}

func TestRotatingCertificateRechecksHostsAfterInterval(t *testing.T) {
	issuer := &recordingIssuer{}
	hostCalls := 0
	rotating, err := NewRotatingCertificate(issuer, func() []string {
		hostCalls++
		return []string{"127.0.0.1"}
	})
	if err != nil {
		t.Fatalf("NewRotatingCertificate: %v", err)
	}
	now := rotating.now()
	rotating.now = func() time.Time { return now.Add(certificateRecheckInterval) }
	if _, err := rotating.GetCertificate(nil); err != nil {
		t.Fatalf("GetCertificate: %v", err)
	}
	if hostCalls != 2 {
		t.Fatalf("hosts called %d times, want 2 after the recheck interval", hostCalls)
	}
	if issuer.callCount() != 1 {
		t.Fatalf("issuer calls = %d, want 1 while the host list is unchanged", issuer.callCount())
	}
}

func TestRotatingCertificateRenewsAfterLongInterval(t *testing.T) {
	issuer := &recordingIssuer{}
	rotating, err := NewRotatingCertificate(issuer, func() []string { return []string{"127.0.0.1"} })
	if err != nil {
		t.Fatalf("NewRotatingCertificate: %v", err)
	}
	now := rotating.now()
	rotating.now = func() time.Time { return now.Add(certificateRenewCheckInterval) }
	if _, err := rotating.GetCertificate(nil); err != nil {
		t.Fatalf("GetCertificate: %v", err)
	}
	if issuer.callCount() != 2 {
		t.Fatalf("issuer calls = %d, want 2 after the renewal check interval", issuer.callCount())
	}
}

func TestRotatingCertificateKeepsPreviousOnRefreshFailure(t *testing.T) {
	console := &recordingIssuer{}
	hosts := []string{"127.0.0.1"}
	rotating, err := NewRotatingCertificate(console, func() []string { return hosts })
	if err != nil {
		t.Fatalf("NewRotatingCertificate: %v", err)
	}
	first, err := rotating.GetCertificate(nil)
	if err != nil {
		t.Fatalf("GetCertificate: %v", err)
	}
	now := rotating.now()
	rotating.now = func() time.Time { return now.Add(certificateRecheckInterval) }
	hosts = []string{"127.0.0.1", "192.168.1.20"}
	console.err = errors.New("disk full")

	got, err := rotating.GetCertificate(nil)
	if err != nil {
		t.Fatalf("GetCertificate after refresh failure: %v", err)
	}
	if got != first {
		t.Fatal("refresh failure replaced the working certificate")
	}
	if console.callCount() != 2 {
		t.Fatalf("issuer calls = %d, want 2 after the failed refresh", console.callCount())
	}
	// 换网失败下一次窗口到期后重试，成功就换上新证书。
	console.err = nil
	rotating.now = func() time.Time { return now.Add(2 * certificateRecheckInterval) }
	next, err := rotating.GetCertificate(nil)
	if err != nil {
		t.Fatalf("GetCertificate after retry: %v", err)
	}
	if string(next.Certificate[0]) != "127.0.0.1,192.168.1.20" {
		t.Fatalf("certificate after retry = %q", next.Certificate[0])
	}
	if console.callCount() != 3 {
		t.Fatalf("issuer calls = %d, want 3 after the retry", console.callCount())
	}
}

type blockingRefreshIssuer struct {
	mu      sync.Mutex
	calls   int
	entered chan struct{}
	release chan struct{}
}

func (i *blockingRefreshIssuer) ServerCertificate(hosts []string) (tls.Certificate, error) {
	i.mu.Lock()
	i.calls++
	call := i.calls
	i.mu.Unlock()
	if call == 1 {
		return tls.Certificate{Certificate: [][]byte{[]byte("initial")}}, nil
	}
	select {
	case i.entered <- struct{}{}:
	default:
	}
	<-i.release
	return tls.Certificate{Certificate: [][]byte{[]byte("renewed")}}, nil
}

func (i *blockingRefreshIssuer) callCount() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.calls
}

func TestRotatingCertificateRefreshDoesNotBlockOtherHandshakes(t *testing.T) {
	issuer := &blockingRefreshIssuer{entered: make(chan struct{}, 1), release: make(chan struct{})}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(issuer.release) }) }
	defer release()
	hosts := []string{"127.0.0.1"}
	rotating, err := NewRotatingCertificate(issuer, func() []string { return hosts })
	if err != nil {
		t.Fatalf("NewRotatingCertificate: %v", err)
	}
	initial, err := rotating.GetCertificate(nil)
	if err != nil {
		t.Fatalf("GetCertificate: %v", err)
	}
	now := rotating.now()
	rotating.now = func() time.Time { return now.Add(certificateRecheckInterval) }
	hosts = []string{"127.0.0.1", "192.168.1.30"}

	type certResult struct {
		cert *tls.Certificate
		err  error
	}
	refresh := make(chan certResult, 1)
	go func() {
		cert, err := rotating.GetCertificate(nil)
		refresh <- certResult{cert: cert, err: err}
	}()
	select {
	case <-issuer.entered:
	case <-time.After(time.Second):
		t.Fatal("issuer was not called after the host list changed")
	}

	quick := make(chan certResult, 1)
	go func() {
		cert, err := rotating.GetCertificate(nil)
		quick <- certResult{cert: cert, err: err}
	}()
	select {
	case got := <-quick:
		if got.err != nil {
			t.Fatalf("GetCertificate during refresh: %v", got.err)
		}
		if got.cert != initial {
			t.Fatal("handshake during refresh did not reuse the cached certificate")
		}
	case <-time.After(time.Second):
		t.Fatal("another handshake waited for the certificate refresh")
	}

	release()
	updated := <-refresh
	if updated.err != nil {
		t.Fatalf("GetCertificate after refresh: %v", updated.err)
	}
	if string(updated.cert.Certificate[0]) != "renewed" {
		t.Fatalf("certificate after refresh = %q, want renewed", updated.cert.Certificate[0])
	}
	if issuer.callCount() != 2 {
		t.Fatalf("issuer calls = %d, want 2", issuer.callCount())
	}
}

func TestRotatingCertificateRenewFailureWaitsForNextRenewalCheck(t *testing.T) {
	issuer := &recordingIssuer{}
	rotating, err := NewRotatingCertificate(issuer, func() []string { return []string{"127.0.0.1"} })
	if err != nil {
		t.Fatalf("NewRotatingCertificate: %v", err)
	}
	first, err := rotating.GetCertificate(nil)
	if err != nil {
		t.Fatalf("GetCertificate: %v", err)
	}
	current := rotating.now().Add(certificateRenewCheckInterval)
	rotating.now = func() time.Time { return current }
	issuer.err = errors.New("disk full")
	got, err := rotating.GetCertificate(nil)
	if err != nil {
		t.Fatalf("GetCertificate after renewal failure: %v", err)
	}
	if got != first {
		t.Fatal("renewal failure replaced the working certificate")
	}
	if issuer.callCount() != 2 {
		t.Fatalf("issuer calls = %d, want 2 after the failed renewal check", issuer.callCount())
	}

	// 5 秒后只会重新枚举网卡；主机列表没变且离下次续期检查还有一个小时，
	// 不能再打签发器。
	current = current.Add(certificateRecheckInterval)
	if _, err := rotating.GetCertificate(nil); err != nil {
		t.Fatalf("GetCertificate after the recheck interval: %v", err)
	}
	if issuer.callCount() != 2 {
		t.Fatalf("issuer calls = %d, want 2 before the next renewal check", issuer.callCount())
	}
}
