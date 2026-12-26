// Package localcert 负责 Puffpin 的本地 CA 与 HTTPS 服务器证书。
package localcert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	caCertFile     = "ca.crt"
	caKeyFile      = "ca.key"
	serverCertFile = "server.crt"
	serverKeyFile  = "server.key"

	serverLifetime = 365 * 24 * time.Hour
	renewBefore    = 30 * 24 * time.Hour
	clockSkew      = 5 * time.Minute
)

// Authority 持有已经加载或生成的本地 CA。
type Authority struct {
	dir    string
	caCert *x509.Certificate
	caKey  *ecdsa.PrivateKey
	caPEM  []byte
	now    func() time.Time
}

// LoadOrCreate 读取已有 CA。只有证书和私钥都不存在时才生成新 CA，
// 避免设备已经信任的 CA 因为单边文件损坏被悄悄换掉。
func LoadOrCreate(dir string) (*Authority, error) {
	certPath := filepath.Join(dir, caCertFile)
	keyPath := filepath.Join(dir, caKeyFile)
	certPEM, certErr := os.ReadFile(certPath)
	keyPEM, keyErr := os.ReadFile(keyPath)
	if errors.Is(certErr, fs.ErrNotExist) && errors.Is(keyErr, fs.ErrNotExist) {
		return createAuthority(dir)
	}
	if certErr != nil {
		return nil, fmt.Errorf("read CA certificate: %w", certErr)
	}
	if keyErr != nil {
		return nil, fmt.Errorf("read CA key: %w", keyErr)
	}
	caCert, err := parseCertificatePEM(certPEM)
	if err != nil {
		return nil, fmt.Errorf("parse CA certificate: %w", err)
	}
	if !caCert.IsCA || caCert.KeyUsage&x509.KeyUsageCertSign == 0 {
		return nil, errors.New("CA certificate cannot sign certificates")
	}
	caKey, err := parseECKeyPEM(keyPEM)
	if err != nil {
		return nil, fmt.Errorf("parse CA key: %w", err)
	}
	if !samePublicKey(&caKey.PublicKey, caCert.PublicKey) {
		return nil, errors.New("CA certificate and key do not match")
	}
	now := time.Now()
	if now.After(caCert.NotAfter) {
		return nil, errors.New("CA certificate has expired; delete the https directory and restart")
	}
	return &Authority{dir: dir, caCert: caCert, caKey: caKey, caPEM: certPEM, now: time.Now}, nil
}

// CACertPEM 返回可以给访问设备安装的 CA 证书 PEM。私钥不离开本机。
func (a *Authority) CACertPEM() []byte {
	return append([]byte(nil), a.caPEM...)
}

// ServerCertificate 在现有服务器证书仍然有效时复用它，否则用当前 CA 重签。
func (a *Authority) ServerCertificate(hosts []string) (tls.Certificate, error) {
	now := a.now()
	certPath := filepath.Join(a.dir, serverCertFile)
	keyPath := filepath.Join(a.dir, serverKeyFile)
	certPEM, certErr := os.ReadFile(certPath)
	keyPEM, keyErr := os.ReadFile(keyPath)
	if certErr == nil && keyErr == nil && a.serverCertValid(certPEM, keyPEM, hosts, now) {
		certificate, err := tls.X509KeyPair(certPEM, keyPEM)
		if err == nil {
			return certificate, nil
		}
	}
	return a.createServerCertificate(hosts, now)
}

func (a *Authority) serverCertValid(certPEM, keyPEM []byte, hosts []string, now time.Time) bool {
	leaf, err := parseCertificatePEM(certPEM)
	if err != nil {
		return false
	}
	key, err := parseECKeyPEM(keyPEM)
	if err != nil || !samePublicKey(&key.PublicKey, leaf.PublicKey) {
		return false
	}
	if err := leaf.CheckSignatureFrom(a.caCert); err != nil {
		return false
	}
	if now.Add(renewBefore).After(leaf.NotAfter) {
		return false
	}
	for _, host := range hosts {
		if ip := net.ParseIP(host); ip != nil {
			if !containsIP(leaf.IPAddresses, ip) {
				return false
			}
			continue
		}
		if !containsDNSName(leaf.DNSNames, host) {
			return false
		}
	}
	return true
}

func (a *Authority) createServerCertificate(hosts []string, now time.Time) (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generate server key: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return tls.Certificate{}, err
	}
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "Puffpin"},
		NotBefore:             now.Add(-clockSkew),
		NotAfter:              now.Add(serverLifetime),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	for _, host := range hosts {
		if ip := net.ParseIP(host); ip != nil {
			template.IPAddresses = append(template.IPAddresses, ip)
		} else if host != "" {
			template.DNSNames = append(template.DNSNames, host)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, a.caCert, &key.PublicKey, a.caKey)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("sign server certificate: %w", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("marshal server key: %w", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		return tls.Certificate{}, fmt.Errorf("create https directory: %w", err)
	}
	if err := writePrivateFile(filepath.Join(a.dir, serverKeyFile), keyPEM); err != nil {
		return tls.Certificate{}, fmt.Errorf("write server key: %w", err)
	}
	if err := writePublicFile(filepath.Join(a.dir, serverCertFile), certPEM); err != nil {
		return tls.Certificate{}, fmt.Errorf("write server certificate: %w", err)
	}
	certificate, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("build server TLS certificate: %w", err)
	}
	return certificate, nil
}

func createAuthority(dir string) (*Authority, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate CA key: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "Puffpin Local CA"},
		NotBefore:             now.Add(-clockSkew),
		NotAfter:              now.AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLenZero:        true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, fmt.Errorf("create CA certificate: %w", err)
	}
	caCert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, fmt.Errorf("parse new CA certificate: %w", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("marshal CA key: %w", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create https directory: %w", err)
	}
	if err := writePrivateFile(filepath.Join(dir, caKeyFile), keyPEM); err != nil {
		return nil, fmt.Errorf("write CA key: %w", err)
	}
	if err := writePublicFile(filepath.Join(dir, caCertFile), certPEM); err != nil {
		return nil, fmt.Errorf("write CA certificate: %w", err)
	}
	return &Authority{dir: dir, caCert: caCert, caKey: key, caPEM: certPEM, now: time.Now}, nil
}

func randomSerial() (*big.Int, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, fmt.Errorf("generate certificate serial: %w", err)
	}
	if serial.Sign() == 0 {
		serial = big.NewInt(1)
	}
	return serial, nil
}

func parseCertificatePEM(data []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, errors.New("no certificate PEM block")
	}
	return x509.ParseCertificate(block.Bytes)
}

func parseECKeyPEM(data []byte) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "EC PRIVATE KEY" {
		return nil, errors.New("no EC private key PEM block")
	}
	return x509.ParseECPrivateKey(block.Bytes)
}

func samePublicKey(private *ecdsa.PublicKey, public any) bool {
	other, ok := public.(*ecdsa.PublicKey)
	if !ok {
		return false
	}
	return private.Equal(other)
}

func containsIP(values []net.IP, want net.IP) bool {
	for _, value := range values {
		if value.Equal(want) {
			return true
		}
	}
	return false
}

func containsDNSName(values []string, want string) bool {
	for _, value := range values {
		if strings.EqualFold(value, want) {
			return true
		}
	}
	return false
}

func writePrivateFile(path string, data []byte) error {
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

func writePublicFile(path string, data []byte) error {
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	return os.Chmod(path, 0o644)
}
