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

func TestRotatingCertificateRechecksAfterInterval(t *testing.T) {
	issuer := &recordingIssuer{}
	rotating, err := NewRotatingCertificate(issuer, func() []string { return []string{"127.0.0.1"} })
	if err != nil {
		t.Fatalf("NewRotatingCertificate: %v", err)
	}
	now := rotating.now()
	rotating.now = func() time.Time { return now.Add(certificateRecheckInterval) }
	if _, err := rotating.GetCertificate(nil); err != nil {
		t.Fatalf("GetCertificate: %v", err)
	}
	if issuer.callCount() != 2 {
		t.Fatalf("issuer calls = %d, want 2 after the recheck interval", issuer.callCount())
	}
}

func TestRotatingCertificateKeepsPreviousOnRefreshFailure(t *testing.T) {
	console := &recordingIssuer{}
	rotating, err := NewRotatingCertificate(console, func() []string { return []string{"127.0.0.1"} })
	if err != nil {
		t.Fatalf("NewRotatingCertificate: %v", err)
	}
	first, err := rotating.GetCertificate(nil)
	if err != nil {
		t.Fatalf("GetCertificate: %v", err)
	}
	now := rotating.now()
	rotating.now = func() time.Time { return now.Add(certificateRecheckInterval) }
	console.err = errors.New("disk full")

	got, err := rotating.GetCertificate(nil)
	if err != nil {
		t.Fatalf("GetCertificate after refresh failure: %v", err)
	}
	if got != first {
		t.Fatal("refresh failure replaced the working certificate")
	}
}
