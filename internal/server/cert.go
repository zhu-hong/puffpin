package server

import (
	"crypto/tls"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// CertificateIssuer 为给定的主机列表复用或重签服务器证书。
// localcert.Authority 满足这个接口。
type CertificateIssuer interface {
	ServerCertificate(hosts []string) (tls.Certificate, error)
}

// certificateRecheckInterval 限制检查网络地址变化的频率。换网后最多这么久
// 就会重签一张覆盖新 IP 的证书，而不用重启。
const certificateRecheckInterval = 5 * time.Second

// RotatingCertificate 是 tls.Config.GetCertificate 的回调：主机列表在
// 服务运行期间变化（例如笔记本换 WiFi）时，用当前 CA 重签服务器证书。
type RotatingCertificate struct {
	issuer CertificateIssuer
	hosts  func() []string
	now    func() time.Time

	mu          sync.Mutex
	certificate *tls.Certificate
	hostsKey    string
	checkedAt   time.Time
}

// NewRotatingCertificate 先加载一次证书，确保启动阶段就能暴露签发错误。
func NewRotatingCertificate(issuer CertificateIssuer, hosts func() []string) (*RotatingCertificate, error) {
	r := &RotatingCertificate{issuer: issuer, hosts: hosts, now: time.Now}
	hostList := hosts()
	certificate, err := issuer.ServerCertificate(hostList)
	if err != nil {
		return nil, err
	}
	r.certificate = &certificate
	r.hostsKey = strings.Join(hostList, ",")
	r.checkedAt = r.now()
	return r, nil
}

// GetCertificate 提供给 tls.Config。每 certificateRecheckInterval 或主机列表
// 变化时调用一次签发器；其余握手直接复用内存里的证书。
func (r *RotatingCertificate) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	hostList := r.hosts()
	key := strings.Join(hostList, ",")
	now := r.now()
	if key == r.hostsKey && now.Sub(r.checkedAt) < certificateRecheckInterval {
		return r.certificate, nil
	}

	certificate, err := r.issuer.ServerCertificate(hostList)
	if err != nil {
		// 旧证书还能用时继续服务，下一次握手再试；启动阶段失败已在 New 返回。
		if r.certificate != nil {
			slog.Warn("refresh HTTPS certificate failed; keeping the previous certificate", "err", err)
			r.checkedAt = now
			return r.certificate, nil
		}
		return nil, err
	}
	r.certificate = &certificate
	r.hostsKey = key
	r.checkedAt = now
	return r.certificate, nil
}
