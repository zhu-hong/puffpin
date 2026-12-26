package localcert

import (
	"bytes"
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func mustAuthority(t *testing.T, dir string) *Authority {
	t.Helper()
	authority, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("LoadOrCreate(%q): %v", dir, err)
	}
	return authority
}

func parseCA(t *testing.T, pemBytes []byte) *x509.Certificate {
	t.Helper()
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		t.Fatalf("CA cert is not PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("parse CA cert: %v", err)
	}
	return cert
}

func parseLeaf(t *testing.T, certificate tls.Certificate) *x509.Certificate {
	t.Helper()
	if len(certificate.Certificate) == 0 {
		t.Fatal("tls.Certificate has no certificate")
	}
	leaf, err := x509.ParseCertificate(certificate.Certificate[0])
	if err != nil {
		t.Fatalf("parse server cert: %v", err)
	}
	return leaf
}

func requireMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("%s mode = %o, want %o", path, got, want)
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func testContainsIP(values []net.IP, want net.IP) bool {
	for _, value := range values {
		if value.Equal(want) {
			return true
		}
	}
	return false
}

func TestLoadOrCreateCreatesAPersistentCA(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Puffpin", "https")
	first := mustAuthority(t, dir)
	second := mustAuthority(t, dir)
	if !bytes.Equal(first.CACertPEM(), second.CACertPEM()) {
		t.Fatal("a second LoadOrCreate generated a different CA")
	}
	ca := parseCA(t, first.CACertPEM())
	if !ca.IsCA {
		t.Fatal("CA certificate is not marked as a CA")
	}
	if ca.KeyUsage&x509.KeyUsageCertSign == 0 {
		t.Fatal("CA certificate cannot sign certificates")
	}
	if lifetime := ca.NotAfter.Sub(ca.NotBefore); lifetime < 9*365*24*time.Hour {
		t.Fatalf("CA lifetime = %v, want about 10 years", lifetime)
	}
	requireMode(t, dir, 0o700)
	requireMode(t, filepath.Join(dir, "ca.key"), 0o600)
	requireMode(t, filepath.Join(dir, "ca.crt"), 0o644)
}

func TestServerCertificateIsSignedAndCoversHosts(t *testing.T) {
	dir := t.TempDir()
	authority := mustAuthority(t, dir)
	hosts := []string{"localhost", "127.0.0.1", "::1", "192.168.1.20"}
	certificate, err := authority.ServerCertificate(hosts)
	if err != nil {
		t.Fatalf("ServerCertificate: %v", err)
	}
	leaf := parseLeaf(t, certificate)
	if err := leaf.CheckSignatureFrom(parseCA(t, authority.CACertPEM())); err != nil {
		t.Fatalf("server certificate is not signed by the CA: %v", err)
	}
	if leaf.Subject.CommonName != "Puffpin" {
		t.Fatalf("server cert CN = %q, want Puffpin", leaf.Subject.CommonName)
	}
	if !containsString(leaf.DNSNames, "localhost") {
		t.Fatalf("DNSNames = %v, want localhost", leaf.DNSNames)
	}
	for _, raw := range []string{"127.0.0.1", "::1", "192.168.1.20"} {
		if !testContainsIP(leaf.IPAddresses, net.ParseIP(raw)) {
			t.Fatalf("IPAddresses = %v, missing %s", leaf.IPAddresses, raw)
		}
	}
	hasServerAuth := false
	for _, usage := range leaf.ExtKeyUsage {
		if usage == x509.ExtKeyUsageServerAuth {
			hasServerAuth = true
		}
	}
	if !hasServerAuth {
		t.Fatalf("ExtKeyUsage = %v, want ServerAuth", leaf.ExtKeyUsage)
	}
	remaining := leaf.NotAfter.Sub(time.Now())
	if remaining < 360*24*time.Hour || remaining > 366*24*time.Hour {
		t.Fatalf("server cert remaining lifetime = %v, want about 365 days", remaining)
	}
	signer, ok := certificate.PrivateKey.(crypto.Signer)
	if !ok {
		t.Fatalf("server PrivateKey is %T, want a crypto.Signer", certificate.PrivateKey)
	}
	fromCert, err := x509.MarshalPKIXPublicKey(signer.Public())
	if err != nil {
		t.Fatalf("marshal signer public key: %v", err)
	}
	fromLeaf, err := x509.MarshalPKIXPublicKey(leaf.PublicKey)
	if err != nil {
		t.Fatalf("marshal leaf public key: %v", err)
	}
	if !bytes.Equal(fromCert, fromLeaf) {
		t.Fatal("server private key does not match the certificate")
	}
	requireMode(t, filepath.Join(dir, "server.key"), 0o600)
	requireMode(t, filepath.Join(dir, "server.crt"), 0o644)
}

func TestServerCertificateReusesThenReissues(t *testing.T) {
	authority := mustAuthority(t, t.TempDir())
	base := time.Now()
	authority.now = func() time.Time { return base }
	hosts := []string{"localhost", "127.0.0.1"}

	first, err := authority.ServerCertificate(hosts)
	if err != nil {
		t.Fatalf("first ServerCertificate: %v", err)
	}
	again, err := authority.ServerCertificate(hosts)
	if err != nil {
		t.Fatalf("second ServerCertificate: %v", err)
	}
	if !bytes.Equal(first.Certificate[0], again.Certificate[0]) {
		t.Fatal("valid server certificate was needlessly reissued")
	}

	changedHosts := append(append([]string{}, hosts...), "192.168.1.20")
	changed, err := authority.ServerCertificate(changedHosts)
	if err != nil {
		t.Fatalf("ServerCertificate with new host: %v", err)
	}
	if bytes.Equal(first.Certificate[0], changed.Certificate[0]) {
		t.Fatal("server certificate was reused although a new host is required")
	}
	if !testContainsIP(parseLeaf(t, changed).IPAddresses, net.ParseIP("192.168.1.20")) {
		t.Fatalf("reissued certificate does not cover the new host: %v", parseLeaf(t, changed).IPAddresses)
	}
	if err := parseLeaf(t, changed).CheckSignatureFrom(parseCA(t, authority.CACertPEM())); err != nil {
		t.Fatalf("reissued certificate uses a different CA: %v", err)
	}

	authority.now = func() time.Time { return base.Add(340 * 24 * time.Hour) }
	renewed, err := authority.ServerCertificate(changedHosts)
	if err != nil {
		t.Fatalf("ServerCertificate near expiry: %v", err)
	}
	if bytes.Equal(changed.Certificate[0], renewed.Certificate[0]) {
		t.Fatal("server certificate was not reissued inside the renewal window")
	}
	if err := parseLeaf(t, renewed).CheckSignatureFrom(parseCA(t, authority.CACertPEM())); err != nil {
		t.Fatalf("renewed certificate uses a different CA: %v", err)
	}
}

func TestServerCertificateRecoversFromBrokenFiles(t *testing.T) {
	dir := t.TempDir()
	authority := mustAuthority(t, dir)
	first, err := authority.ServerCertificate([]string{"localhost"})
	if err != nil {
		t.Fatalf("ServerCertificate: %v", err)
	}
	for _, name := range []string{"server.crt", "server.key"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("broken"), 0o600); err != nil {
			t.Fatalf("break %s: %v", name, err)
		}
	}
	rebuilt, err := authority.ServerCertificate([]string{"localhost"})
	if err != nil {
		t.Fatalf("ServerCertificate after broken files: %v", err)
	}
	if bytes.Equal(first.Certificate[0], rebuilt.Certificate[0]) {
		t.Fatal("broken server files were not replaced")
	}
	if err := parseLeaf(t, rebuilt).CheckSignatureFrom(parseCA(t, authority.CACertPEM())); err != nil {
		t.Fatalf("rebuilt certificate uses a different CA: %v", err)
	}
}

func TestLoadOrCreateRejectsBrokenOrPartialCA(t *testing.T) {
	validDir := t.TempDir()
	mustAuthority(t, validDir)
	otherDir := t.TempDir()
	mustAuthority(t, otherDir)
	validCertBytes, err := os.ReadFile(filepath.Join(validDir, "ca.crt"))
	if err != nil {
		t.Fatal(err)
	}
	otherKeyBytes, err := os.ReadFile(filepath.Join(otherDir, "ca.key"))
	if err != nil {
		t.Fatal(err)
	}
	validKeyBytes, err := os.ReadFile(filepath.Join(validDir, "ca.key"))
	if err != nil {
		t.Fatal(err)
	}

	cases := map[string]map[string][]byte{
		"only key":  {"ca.key": validKeyBytes},
		"only cert": {"ca.crt": validCertBytes},
		"garbage":   {"ca.crt": []byte("broken"), "ca.key": []byte("broken")},
		"mismatch":  {"ca.crt": validCertBytes, "ca.key": otherKeyBytes},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for file, content := range files {
				if err := os.WriteFile(filepath.Join(dir, file), content, 0o600); err != nil {
					t.Fatalf("write %s: %v", file, err)
				}
			}
			if _, err := LoadOrCreate(dir); err == nil {
				t.Fatal("LoadOrCreate accepted a broken CA")
			}
		})
	}
}
